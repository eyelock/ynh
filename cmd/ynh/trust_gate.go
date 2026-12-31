package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/namespace"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/workspace"
)

// errCodeUntrusted is the structured error code of a trust-gate refusal
// (design decision 12, ynh #950). It is also the "error_code" of an
// `ynh agent run` result that was refused.
const errCodeUntrusted = "untrusted"

// untrustedError is a refusal by the trust gate: a harness, or a remote
// include of a folder run, whose executables the operator has not accepted.
type untrustedError struct{ msg string }

func (e *untrustedError) Error() string { return e.msg }

func untrustedf(format string, a ...any) error {
	return &untrustedError{msg: fmt.Sprintf(format, a...)}
}

// isUntrusted reports whether err is a trust-gate refusal.
func isUntrusted(err error) bool {
	var u *untrustedError
	return errors.As(err, &u)
}

// includeRecordPrefix keys a trust record for a remote include of a folder
// run (a native delegate's record is keyed by delegateRecordPrefix), so it can never collide with an installed harness id.
const includeRecordPrefix = "include:"

// checkTrustGate is the decision `ynh check` asks for. A variable so the tests
// of check's own refusals, which use harnesses a trust record cannot cover (an
// invalid profile makes a harness unreviewable), can stand it aside.
var checkTrustGate = func(id string, p *harness.Harness, stderr io.Writer) error {
	return decideTrust(id, p, purposeCheck, stderr).err()
}

// maxListed caps how many executables a refusal lists before pointing at
// `ynh trust show`, which lists them all.
const maxListed = 8

// oneShotAcceptanceRefusal is the extra check of a one-shot run (a delegate
// session, `ynh run <id> -- "<task>"`, `ynh agent run`) of an installed
// harness, made on the Admission: the level it opens at is part of what
// acceptance covers, so a harness that executes nothing, which an interactive
// run lets through unaccepted, is refused until accepted (ynh #1058, N2). One
// that executes something is already decided by decideTrust. A folder run has
// no record to check and is left to the folder route.
func oneShotAcceptanceRefusal(adm Admission) error {
	if err := adm.err(); err != nil {
		return err
	}
	if adm.ID == "" || adm.Harness == nil || adm.Status.State != trustNoCommands {
		return nil
	}
	p := adm.Harness
	return untrustedf("refusing to run %s one-shot: you have not accepted it. It executes no commands, but a one-shot run opens at %s with nobody to approve (%s).\n"+
		"Review it: ynh trust show %s\nThen accept:  ynh trust accept %s", adm.ID, p.AutoApproveOf(), p.AutoApproveOrigin(), adm.ID, adm.ID)
}

// oneShotRefusal is what a one-shot launch must pass on top of the gate, the
// one answer for `ynh run` with a prompt, a delegate session and `ynh agent
// run`'s worker, which is always one-shot: the harness's acceptance, or for a
// folder run, which has no record, --trust (folderTrusted).
func oneShotRefusal(adm Admission, folderTrusted bool) error {
	if err := oneShotAcceptanceRefusal(adm); err != nil {
		return err
	}
	if !adm.Trusted && (adm.ID != "" || !folderTrusted) {
		return oneShotFolderRefusal(adm.ID, adm.Harness)
	}
	return nil
}

// oneShotFolderRefusal refuses a one-shot run of a harness from a folder
// that was not accepted with --trust: a one-shot run opens at its level with
// nobody to approve, and a folder has no record to vouch for it (S8, N2).
func oneShotFolderRefusal(id string, p *harness.Harness) error {
	if id == "" {
		return untrustedf("refusing to run %s one-shot from a folder: it opens at %s with nobody to approve, and a folder is not trust-checked.\n"+
			"Run it with --trust (its remote includes, a2a delegates and native delegates from other repositories must be pinned at a full SHA), or install it and accept it (ynh install <folder>, then ynh trust accept local/%s).", p.Name, p.AutoApproveOf(), p.Name)
	}
	return untrustedf("refusing to run %s one-shot: you have not accepted what %s executes.\n"+
		"Accept it: ynh trust accept %s", id, id, id)
}

func gateName(id string, p *harness.Harness) string {
	if id != "" {
		return id
	}
	return p.Name
}

// installedGate refuses an installed harness whose current executables do
// not match an accepted record.
func installedGate(id string, p *harness.Harness, store trustStore) error {
	st := trustStatusFor(id, p, store, nil)
	if st.State == trustUnavailable {
		return untrustedf("refusing to run %s: %s", id, unavailableMessage(id, st.Problems))
	}
	// A script the digest could not fully read blocks the run, accepted or
	// not: accepting cannot make it reviewable.
	if blockers := scriptBlockers(st.Executables, st.Hooks, st.MCPServers); len(blockers) > 0 {
		return unreadableScriptsError(id, blockers)
	}
	if st.State == trustAccepted || st.State == trustNoCommands {
		return nil
	}
	if st.State == trustNewerScheme {
		return untrustedf("refusing to run %s: %s", id, st.NewerSchemeNote)
	}
	var b strings.Builder
	reasons := st.toolReasons()
	if st.State == trustChanged && len(reasons) > 0 && !st.executesDiffers() {
		fmt.Fprintf(&b, "refusing to run %s: %s.\n", id, strings.Join(reasons, ".\n"))
		fmt.Fprintf(&b, "Review it: ynh trust show %s\nThen accept:  ynh trust accept %s", id, id)
		return &untrustedError{msg: b.String()}
	}
	if st.State == trustChanged && st.Moved != "" {
		fmt.Fprintf(&b, "refusing to run %s: your acceptance on %s does not cover it: %s.\n", id, st.AcceptedAt, st.Moved)
	} else if st.State == trustChanged {
		fmt.Fprintf(&b, "refusing to run %s: what it executes or its settings differ from what you accepted on %s.\n", id, st.AcceptedAt)
		if st.LegacyDigest {
			b.WriteString(legacyNote(st.acceptedScheme, kindsOf(len(st.Executables), len(st.Hooks), len(st.MCPServers))) + "\n")
		}
	} else if len(st.Executables)+len(st.Hooks)+len(st.MCPServers) == 0 && len(p.Workspace) > 0 {
		// Only workspace folders: nothing executes, but granting folders is
		// a permission the operator has not given (ynh #978).
		fmt.Fprintf(&b, "refusing to run %s: you have not accepted what it asks for.\n", id)
	} else {
		fmt.Fprintf(&b, "refusing to run %s: you have not accepted what it executes.\n", id)
	}
	for _, r := range reasons {
		fmt.Fprintf(&b, "Also, %s.\n", r)
	}
	b.WriteString(listExecutables(st.Executables, st.Hooks, st.MCPServers))
	if list := listSettings(st.Settings, st.DefaultVendor); list != "" {
		b.WriteString("Its settings that widen what runs, or what runs without asking:\n" + list + "\n")
	}
	b.WriteString(listWorkspace(p))
	fmt.Fprintf(&b, "Review them: ynh trust show %s\nThen accept:  ynh trust accept %s", id, id)
	return &untrustedError{msg: b.String()}
}

// listExecutables names what a refusal asks the operator to review, as `ynh
// trust show` does, at most maxListed lines of it.
func listExecutables(sensors []executable, hooks []hookExec, servers []mcpExec) string {
	var lines []string
	for _, h := range hooks {
		lines = append(lines, fmt.Sprintf("  hook %s: %s", h.Event, h.Command)+fromSuffix(h.Source)+scopeSuffix(h.Profile))
	}
	for _, m := range servers {
		what := m.Command
		if what == "" {
			what = m.URL
		}
		lines = append(lines, fmt.Sprintf("  MCP server %s: %s", m.Name, what)+fromSuffix(m.Source)+delegateSuffix(m.Delegate)+scopeSuffix(m.Profile))
	}
	for _, e := range sensors {
		lines = append(lines, fmt.Sprintf("  sensor %s (%s): %s", e.Sensor, e.Field, e.Value)+fromSuffix(e.Source)+scopeSuffix(e.Profile))
	}
	if len(lines) == 0 {
		return ""
	}
	more := len(lines) - maxListed
	if more > 0 {
		lines = append(lines[:maxListed], fmt.Sprintf("  ... and %d more", more))
	}
	return "It executes:\n" + strings.Join(lines, "\n") + "\n"
}

// listWorkspace names the workspace folders p requests, as written and as
// they resolve, for a refusal to show beside what the harness executes. They
// are covered by the digest, so accepting grants them.
func listWorkspace(p *harness.Harness) string {
	if len(p.Workspace) == 0 {
		return ""
	}
	home, _ := os.UserHomeDir()
	var b strings.Builder
	b.WriteString("It requests workspace folders:\n")
	for _, e := range p.Workspace {
		resolved := workspace.Resolve(e, p.Dir, home)
		if resolved == e {
			fmt.Fprintf(&b, "  %s\n", e)
		} else {
			fmt.Fprintf(&b, "  %s (resolves to %s)\n", e, resolved)
		}
	}
	return b.String()
}

// folderGate says a folder run is not trust-checked, then refuses it when it
// brings commands from another repository that are not accepted: through a
// remote include, under any profile, or through a native delegate, itself or
// through what it includes. A remote include is a git include of another
// repository, at any depth; a local include and a git include of the harness's
// own repository are the harness's own files.
func folderGate(p *harness.Harness, store trustStore, stderr io.Writer) error {
	if stderr != nil {
		_, _ = fmt.Fprintf(stderr, "ynh: %s runs from a folder, so its own commands are not trust-checked; the commands it brings from other repositories are.\n", p.Name)
	}
	remote, err := folderSources(p, "run", folderFetchFix)
	if err != nil {
		return err
	}
	var unaccepted []remoteInclude
	for _, r := range remote {
		if blockers := scriptBlockers(r.Set.Sensors, r.Set.Hooks, r.Set.MCPServers); len(blockers) > 0 {
			return unreadableScriptsError(p.Name, blockers)
		}
		state := includeState(store, r)
		if state == trustNewerScheme {
			return untrustedf("refusing to run %s: it brings commands from %s, and %s", p.Name, r.Key, newerSchemeNote(store.Harnesses[r.record()].Scheme))
		}
		if state != trustAccepted {
			unaccepted = append(unaccepted, r)
		}
	}
	if len(unaccepted) == 0 {
		return nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "refusing to run %s: it brings commands from other repositories that you have not accepted:\n", p.Name)
	for _, r := range unaccepted {
		fmt.Fprintf(&b, "  %s\n", r.Key)
		if rec, ok := store.Harnesses[r.record()]; ok {
			removed, widened := toolChanges(rec, r.Set.Tools)
			for _, reason := range toolReasons(rec.AcceptedAt, removed, widened) {
				fmt.Fprintf(&b, "  Changed: %s.\n", reason)
			}
		}
		b.WriteString(listExecutables(r.Set.Sensors, r.Set.Hooks, r.Set.MCPServers))
		if list := listSettings(r.Set.Settings, ""); list != "" {
			b.WriteString("  Its settings:\n" + list + "\n")
		}
	}
	if p.Dir == "" {
		// A --harness-file names no folder that trust accept could read.
		b.WriteString("Accept them by running it again with --trust, once each is pinned to a full 40-character commit SHA.")
	} else {
		fmt.Fprintf(&b, "Accept them for this folder: ynh trust accept %s", p.Dir)
	}
	return &untrustedError{msg: b.String()}
}

// includeState is where a remote include stands against the store: accepted
// when its record matches what it brings now, changed when a record exists but
// does not match (or was made under an older digest scheme), newer-scheme
// when it was made under a newer one, unreviewed when there is none.
func includeState(store trustStore, r remoteInclude) string {
	rec, ok := store.Harnesses[r.record()]
	removed, widened := toolChanges(rec, r.Set.Tools)
	switch {
	case !ok:
		return trustUnreviewed
	case rec.Scheme > trustScheme:
		return trustNewerScheme
	case rec.Digest != executablesDigest(r.Set) || rec.Scheme != trustScheme || len(removed)+len(widened) > 0:
		return trustChanged
	}
	return trustAccepted
}

// includeShow is one remote include, or native delegate, in `ynh trust show
// <folder>`.
type includeShow struct {
	Key      string `json:"key"`
	Ref      string `json:"ref"`
	SHA      string `json:"sha,omitempty"`
	State    string `json:"state"`
	Commands int    `json:"commands"`
}

// showFolderIncludes is `ynh trust show <folder>`: it lists each remote include
// and native delegate that brings commands from another repository to a run of
// the folder, with its key, commit SHA (when pinned to one) and trust state, so they can be reviewed before `ynh trust accept
// <folder>`. The text form also lists each one's tool lists and why they no
// longer match what was accepted. It changes nothing.
func showFolderIncludes(path, format string, structured bool, stdout, stderr io.Writer) error {
	p, err := harness.LoadIDOrPath(path)
	if err != nil {
		return cliError(stderr, structured, errCodeNotFound, err.Error())
	}
	store, err := loadTrustStore()
	if err != nil {
		return cliError(stderr, structured, errCodeIOError, err.Error())
	}
	remote, err := folderSources(p, "show", folderFetchFix)
	if err != nil {
		return cliError(stderr, structured, errCodeConfigError, err.Error())
	}
	shown := []includeShow{}
	for _, r := range remote {
		ref := r.Ref
		sha := ""
		if isFullSHA(ref) {
			sha = ref
		}
		shown = append(shown, includeShow{Key: r.Key, Ref: ref, SHA: sha, State: includeState(store, r), Commands: r.Set.count()})
	}
	if format == "json" {
		return writeJSON(stdout, map[string]any{"harness": p.Dir, "includes": shown})
	}
	if len(remote) == 0 {
		_, err = fmt.Fprintf(stdout, "%s brings no commands from another repository.\n", p.Dir)
		return err
	}
	_, _ = fmt.Fprintf(stdout, "%s runs from a folder: its own commands are not trust-checked; what it brings from other repositories is.\n", p.Dir)
	for i, r := range remote {
		sh := shown[i]
		_, _ = fmt.Fprintf(stdout, "\n%s\n  state:    %s\n  ref:      %s\n", sh.Key, sh.State, sh.Ref)
		if sh.SHA != "" {
			_, _ = fmt.Fprintf(stdout, "  commit:   %s\n", sh.SHA)
		} else {
			_, _ = fmt.Fprintf(stdout, "  commit:   (not pinned to a full SHA)\n")
		}
		_, _ = fmt.Fprint(stdout, listExecutables(r.Set.Sensors, r.Set.Hooks, r.Set.MCPServers))
		printToolLists(stdout, denyViews(r.Set.Tools), allowViews(r.Set.Tools))
		rec, ok := store.Harnesses[r.record()]
		if !ok {
			continue
		}
		if sh.State == trustNewerScheme {
			_, _ = fmt.Fprintf(stdout, "\n%s: %s\n", sh.Key, newerSchemeNote(rec.Scheme))
			continue
		}
		removed, widened := toolChanges(rec, r.Set.Tools)
		for _, reason := range toolReasons(rec.AcceptedAt, removed, widened) {
			_, _ = fmt.Fprintf(stdout, "\nChanged since you accepted it: %s.\n", reason)
		}
		if listsUnrecorded(rec, r.Set.Tools) {
			_, _ = fmt.Fprintf(stdout, "\n%s\n", unrecordedListsNote)
		}
	}
	_, err = fmt.Fprintf(stdout, "\nAccept them for this folder: ynh trust accept %s\n", p.Dir)
	return err
}

// remoteInclude is one remote include a folder run reaches and the commands
// that include brings by itself: its own sensors, hooks and MCP servers, and
// those of its own local includes, never those of the folder or of another
// include, so the record for it means the same to every folder that includes it.
// A native delegate from another repository is one too (see folderSources),
// with the MCP servers it carries.
type remoteInclude struct {
	// Key is the include's repository, subpath and ref (RemoteKey), or
	// delegateRecordPrefix and the delegate's.
	Key string
	// Ref is the ref it is pinned to, "" when it names none.
	Ref string
	// Delegate marks a native delegate; Nested one that a delegate declares.
	Delegate, Nested bool
	Set              trustSet
	// Commit is the commit the include was read at, "" when none is known.
	Commit string
}

// remoteIncludes returns the remote includes of p that bring commands, each
// with its own commands, sorted by key. An include whose commands cannot be
// read is refused, naming `ynh update` (decision 15); verb is the act refused,
// "run" for the gate and "accept" for an acceptance, so a refused acceptance
// does not say it refuses to run. Hooks are counted
// whether or not the include is consented to, so the record never covers less
// than the include could run.
//
// For a harness installed from a folder it is everything a run of the folder
// brings (folderSources), whose records it shares.
func remoteIncludes(p *harness.Harness, verb string) ([]remoteInclude, error) {
	if isFolderInstall(p) {
		return folderSources(p, verb, updateFetchFix)
	}
	return remoteIncludesFor(p, verb, updateFetchFix)
}

// record is the key of r's record in the trust store.
func (r remoteInclude) record() string {
	if r.Delegate {
		return r.Key
	}
	return includeRecordPrefix + r.Key
}

// What a refusal tells the operator to do about an include that is not in the
// cache. `ynh update` takes installed ids only, so a folder run is pointed at
// --trust, which fetches an include pinned to a full SHA (ynh #993).
const (
	updateFetchFix = "Fetch them with 'ynh update', then run it again."
	folderFetchFix = "Fetch them by running it with --trust, once each remote include and native delegate is pinned to a full 40-character commit SHA " +
		"(ynh run <folder> --trust, ynh check <folder> --trust, or ynh agent run --harness <folder> --trust). ynh update takes installed harnesses only."
)

// remoteIncludesFor is remoteIncludes with the Fix line of its refusals named
// by the caller.
func remoteIncludesFor(p *harness.Harness, verb, fix string) ([]remoteInclude, error) {
	if set := harnessExecutables(p); len(set.Problems) > 0 {
		return nil, untrustedf("refusing to %s %s: %s", verb, p.Name, includesUnreadable(p, set.Problems, fix))
	}
	resolved, err := resolver.ResolveIncludesLocal(p, harness.Selection{})
	if err != nil {
		return nil, untrustedf("refusing to %s %s: %s", verb, p.Name, includesUnreadable(p, []string{err.Error()}, fix))
	}
	return includeRecords(p, resolved, verb, fix)
}

// includeRecords is the remote includes among resolved that bring commands,
// once each, sorted by key.
func includeRecords(p *harness.Harness, resolved []resolver.ResolveResult, verb, fix string) ([]remoteInclude, error) {
	seen := map[string]bool{}
	var out []remoteInclude
	for _, r := range resolved {
		if !r.Remote || r.Harness == nil || seen[r.RemoteKey] {
			continue
		}
		seen[r.RemoteKey] = true
		own := harnessExecutables(r.Harness)
		if len(own.Problems) > 0 {
			return nil, untrustedf("refusing to %s %s: %s", verb, p.Name, includesUnreadable(p, own.Problems, fix))
		}
		set := trustSet{Sensors: own.Sensors, Hooks: own.Hooks, MCPServers: own.MCPServers, Settings: own.Settings}
		// A run applies an include's servers' lists, not its top-level deny.
		for _, v := range own.Tools {
			v.Session = nil
			set.Tools = append(set.Tools, v)
		}
		if set.count() == 0 {
			// An include that brings no commands gets no record, so a
			// skills-only include has no content tier (decided for K1).
			continue
		}
		// The include's content is digested within the folder's picks for it,
		// as harnessContent does for an installed harness's include, so a
		// change outside the picks leaves it unchanged.
		// A file that cannot be read stays out of the refusal (ynw-s5jwj,
		// docs/trust-commands.md): the include keeps its command record with
		// no content digest, which reads as changed.
		if d, err := digestContent(contentSrc{name: "include " + r.Chain, base: r.Content.BasePath, picks: r.Content.Paths, noInstructions: r.Content.NoInstructions}); err == nil {
			set.Content = []contentDigest{{Source: "include " + r.Chain, Digest: d}}
		}
		out = append(out, remoteInclude{Key: r.RemoteKey, Ref: includeRef(r.RemoteKey), Set: set, Commit: r.Commit})
	}
	slices.SortFunc(out, func(a, b remoteInclude) int { return strings.Compare(a.Key, b.Key) })
	return out, nil
}

func includesUnreadable(p *harness.Harness, problems []string, fix string) string {
	// The resolver's own hint names ynh update; the Fix line below names the
	// right route for this run, and two routes would contradict.
	problems = slices.Clone(problems)
	for i, pr := range problems {
		problems[i] = strings.ReplaceAll(pr, "\nrun `ynh update` (checking a gate must not reach the network)", "")
	}
	return fmt.Sprintf("what its includes execute could not be read in full.\n  %s\n%s",
		strings.Join(problems, "\n  "), fix)
}

// gateRef is the install id of a harness argument, "" when it is a path.
func gateRef(ref string) string {
	if namespace.Classify(ref) == namespace.RefID {
		return ref
	}
	return ""
}

// acceptFolderIncludes records the commands the folder harness at path brings
// from other repositories, one record per remote include and native delegate
// (its repository, subpath and ref) over its own commands. A record is shared by every folder
// that includes the same repository at the same ref, and accepting one folder
// never changes another's.
func acceptFolderIncludes(path, format string, structured bool, stdout, stderr io.Writer) error {
	p, err := harness.LoadIDOrPath(path)
	if err != nil {
		return cliError(stderr, structured, errCodeNotFound, err.Error())
	}
	store, err := loadTrustStore()
	if err != nil {
		return cliError(stderr, structured, errCodeIOError, err.Error())
	}
	remote, err := folderSources(p, "accept", folderFetchFix)
	if err != nil {
		return cliError(stderr, structured, errCodeConfigError, err.Error())
	}
	// Acceptance covers what is read now: a floating include or native
	// delegate entry is accepted at its current commit, not refused (ynh #1002).
	floating := floatingPins(p, remote)
	if len(remote) == 0 {
		if format == "json" {
			return writeJSON(stdout, map[string]any{"harness": p.Dir, "accepted": []string{}, "floating": floating})
		}
		_, err = fmt.Fprintf(stdout, "Nothing to accept: %s brings no commands from another repository.\n", p.Dir)
		if err == nil {
			err = printFloating(stdout, floating)
		}
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var keys []string
	commands, delegates := 0, 0
	for _, r := range remote {
		if r.Delegate {
			delegates++
		}
		rec := trustRecord{
			Digest:     executablesDigest(r.Set),
			Content:    r.Set.Content,
			Commands:   r.Set.count(),
			Scheme:     trustScheme,
			Via:        viaAccept,
			AcceptedAt: now,
			SHA:        r.Commit,
			Floating:   recordedFloating(floating, r),
		}
		rec.recordTools(r.Set)
		store.Harnesses[r.record()] = rec
		keys = append(keys, r.Key)
		commands += r.Set.count()
	}
	if err := saveTrustStore(store); err != nil {
		return cliError(stderr, structured, errCodeIOError, err.Error())
	}
	if format == "json" {
		return writeJSON(stdout, map[string]any{"harness": p.Dir, "accepted": keys, "commands": commands, "floating": floating})
	}
	what := fmt.Sprintf("%d remote include(s)", len(keys)-delegates)
	switch {
	case delegates == len(keys):
		what = fmt.Sprintf("%d native delegate(s)", delegates)
	case delegates > 0:
		what += fmt.Sprintf(" and %d native delegate(s)", delegates)
	}
	_, err = fmt.Fprintf(stdout, "Accepted %s of %s: %d command(s)\n", what, p.Dir, commands)
	if err == nil {
		err = printFloating(stdout, floating)
	}
	if err == nil {
		printNoUnlocks(stdout)
	}
	return err
}

// scriptBlockers lists, one line each, what the digest could not fully read of
// the scripts the commands run: a file it skipped or refused (a link out of
// the harness, a device, a dangling or looping link, a link to a folder), and
// a covered script whose folder is missing or unreadable. Such a command
// cannot be reviewed whole, so it blocks a run (human's decision on
// ynw-pz9kv, 2026-11-26). A script outside what the digest covers (project
// code) is not listed: it was never reviewable.
func scriptBlockers(sensors []executable, hooks []hookExec, servers []mcpExec) []string {
	var out []string
	add := func(what string, s *scriptRef) {
		if s == nil {
			return
		}
		for _, k := range s.Skipped {
			out = append(out, fmt.Sprintf("%s: script %s: %s", what, s.Path, k))
		}
		if s.Covered && (s.Digest == "missing" || s.Digest == "unreadable") {
			out = append(out, fmt.Sprintf("%s: script %s: its folder %s is %s", what, s.Path, s.Folder, s.Digest))
		}
	}
	for _, h := range hooks {
		add("hook "+h.Event, h.Script)
	}
	for _, m := range servers {
		add("MCP server "+m.Name, m.Script)
	}
	for _, e := range sensors {
		add(fmt.Sprintf("sensor %s (%s)", e.Sensor, e.Field), e.Script)
	}
	return out
}

// unreadableScriptsError is the refusal for a harness with such scripts. It
// has the gate's exit 1 and error code untrusted: the design names no other.
func unreadableScriptsError(name string, blockers []string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "refusing to run %s: a script its commands run cannot be read in full, so what runs cannot be reviewed:\n", name)
	for _, l := range blockers {
		fmt.Fprintf(&b, "  %s\n", l)
	}
	b.WriteString("Fix: make each listed file a regular file inside the harness (no link out of it, to a device, or in a loop), " +
		"or add the missing script, then run 'ynh trust show' to see it covered.")
	return &untrustedError{msg: b.String()}
}
