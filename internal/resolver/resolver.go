package resolver

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/pathutil"
	"github.com/eyelock/ynh/internal/plugin"
)

// ResolvedContent represents files extracted from a Git source.
type ResolvedContent struct {
	// BasePath is the root of the cloned/cached repo.
	BasePath string
	// Paths are the specific files/dirs requested via pick.
	// If empty, the entire repo is included.
	Paths []string
	// Label names the include for the heading of its section in the composed
	// instructions. Empty marks the harness's own content, which comes first
	// and carries no heading.
	Label string
	// NoInstructions leaves this content's instructions file out of the
	// composed instructions ("instructions": false on the include).
	NoInstructions bool
}

// ResolveResult pairs a ResolvedContent with metadata about how it was resolved.
type ResolveResult struct {
	Content ResolvedContent
	Source  string // short display name (e.g., "eyelock/assistants")
	Path    string // subpath within repo, if any
	Cloned  bool   // true if freshly cloned (first time)
	Cached  bool   // true if already in cache (not first time)

	// Harness is the harness the include resolved to, when its directory
	// holds a manifest, and nil for a plain artifact package. Its MCP servers
	// reach a run through harness.ComposeMCPServers.
	Harness *harness.Harness
	// Chain is where the include came from, for provenance: Source plus
	// "//Path", and for an include reached through another harness the chain
	// of includes that led to it, "eyelock/a > eyelock/b".
	Chain string
	// Namespace is what the harness's focuses and profiles are selected
	// under: the "as" alias of the include, or the harness's own name. Empty
	// for a plain artifact package.
	Namespace string
	// HooksActive is whether the harness's hooks may run: every route to it
	// says "hooks": true at every link, or the root includes it directly
	// with "hooks": true (see includeResolver.hooksConsent). Without it the
	// hooks are declared but not carried.
	HooksActive bool
	// HooksDeclined is whether the root's own side said "hooks": false, on
	// this include or on one it was reached through: the hooks are off by
	// choice. It is false when they are off only because nothing consented.
	HooksDeclined bool
	// Notes are remarks about the include graph that concern this include:
	// an include cycle its harness closes (see includeResolver.resolve). A
	// cycle is not an error; ynh info and ynd preview show the note.
	Notes []string

	// Remote is true for a git include of another repository, at any depth.
	// A local include, and a git include of the harness's own repository
	// (IsOwnRepoSource), are the harness's own files and are not remote.
	Remote bool
	// RemoteKey names a remote include for a trust record: its repository and
	// subpath, then "@" and the ref as written ("" when it floats). Empty
	// unless Remote.
	RemoteKey string
	// Commit is the commit a git include resolved to, the one it was read at,
	// "" when none is known (a local include). A trust record keeps it for a
	// remote include whose ref floats (ynh #1002).
	Commit string

	// node is the include's identity in the include graph (see
	// includeResolver.parents), empty for a plain artifact package.
	node string
	// id is the identity of the harness the include holds, the same for a
	// picked include and a whole one, empty for a plain artifact package.
	id string
	// sourceKey is a git include's repository and subpath, and version the
	// commit it resolved to (or its ref, when none is known); both empty for
	// a local include.
	sourceKey, version string
}

// repoFunc is a function that fetches or looks up a Git repo.
type repoFunc func(gitURL, ref string) (RepoResult, error)

// GitSourceURL returns the URL a git source is fetched from. A relative local
// path ("./inc", "../inc") belongs to the harness that names it, so it is
// joined to harnessDir, the directory the harness was loaded from, and made
// absolute. The same harness then fetches the same repo wherever ynh runs,
// the fetch agrees with the allow-list (config.CheckSource joins the same
// directory), and the absolute path is the cache key, so two harnesses that
// each name "./inc" never share a cache entry. With no harnessDir the path
// is taken from the working directory. Any other source is returned as is.
func GitSourceURL(gitURL, harnessDir string) string {
	if !strings.HasPrefix(gitURL, ".") {
		return gitURL
	}
	joined := filepath.Join(harnessDir, gitURL)
	abs, err := filepath.Abs(joined)
	if err != nil {
		return joined
	}
	return abs
}

// GitSourceRoot is what to fetch for a git source, and the subfolder of it to
// join before the source's own path. For a source that names another place it
// is GitSourceURL and the source's path. For a relative source ("." or
// "./sub") of a harness that sits in a subfolder of a git working tree, the
// harness's own repository, it is that repository's root and the harness's
// folder within it: the relative source means the repository the harness
// came from, and a subfolder is not a repository root to clone (ynh #1068).
func GitSourceRoot(gs harness.GitSource, harnessDir string) (url, sub string) {
	top := ""
	if strings.HasPrefix(gs.Git, ".") && harnessDir != "" {
		top = gitToplevel(harnessDir)
	}
	return GitSourceRootIn(gs, harnessDir, top)
}

// GitSourceRootIn is GitSourceRoot for a harness directory whose git working
// tree is already known: top is its root, "" when the directory is in none. It
// is for a directory that does not exist on this machine, such as one inside an
// image being built.
func GitSourceRootIn(gs harness.GitSource, harnessDir, top string) (url, sub string) {
	url, sub = GitSourceURL(gs.Git, harnessDir), gs.Path
	if !strings.HasPrefix(gs.Git, ".") || top == "" {
		return url, sub
	}
	real := url
	if r, err := filepath.EvalSymlinks(url); err == nil {
		real = r
	}
	rel, err := filepath.Rel(top, real)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return url, sub
	}
	return top, filepath.Join(rel, gs.Path)
}

// checkFetchedLinks refuses a fetched repository holding a symlink that leads
// out of it (pathutil.CheckLinks). A repository named by a directory on this
// machine is the user's own and is not checked, unless it lies in ynh's home,
// where the content came from somewhere else.
func checkFetchedLinks(url, repoDir string) error {
	if filepath.IsAbs(url) && !within(config.HomeDir(), url) {
		return nil
	}
	return pathutil.CheckLinks(repoDir)
}

// checkInstalledLinks is CheckLinks for a harness that ynh copied into its
// home from elsewhere: a copy made by an earlier ynh may hold a link out. It
// is for the entry points that assemble. The trust review, which goes through
// Resolve, reads an installed harness's scripts itself and names each one it
// cannot.
func checkInstalledLinks(dir string) error {
	if dir == "" || !within(config.HarnessesDir(), dir) {
		return nil
	}
	if err := pathutil.CheckLinks(dir); err != nil {
		return fmt.Errorf("installed harness: %w", err)
	}
	return nil
}

// within reports whether path is inside dir, symlinks resolved.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dirIdentity(dir), dirIdentity(path))
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolveGitSourceWith resolves a GitSource using the given repo function. A
// relative source is resolved against harnessDir (see GitSourceURL).
func resolveGitSourceWith(gs harness.GitSource, harnessDir string, fetch repoFunc) (string, *RepoResult, error) {
	if err := CheckFetchedSource(gs, harnessDir); err != nil {
		return "", nil, err
	}
	if dir, ok := InstalledFolder(gs, harnessDir); ok {
		return resolveInstalledFolder(gs, harnessDir, dir)
	}
	url, sub := GitSourceRoot(gs, harnessDir)
	result, err := fetch(url, gs.Ref)
	if err != nil {
		return "", nil, fmt.Errorf("resolving %s: %w", gs.Git, err)
	}

	// Checked here as well as in EnsureRepo, since a cache hit does not fetch.
	if err := checkFetchedLinks(url, result.Path); err != nil {
		return "", nil, fmt.Errorf("resolving %s: %w", gs.Git, err)
	}

	basePath := result.Path
	if gs.Path != "" || sub != "" {
		if err := pathutil.CheckSubpath(gs.Path); err != nil {
			return "", nil, fmt.Errorf("include path: %w", err)
		}
		basePath = filepath.Join(result.Path, sub)
		if _, err := os.Stat(basePath); os.IsNotExist(err) {
			return "", nil, &missingPathError{path: gs.Path, git: gs.Git}
		}
	}

	return basePath, &result, nil
}

// resolveInstalledFolder is resolveGitSourceWith for a source InstalledFolder
// answers: nothing is fetched, and no commit is known.
func resolveInstalledFolder(gs harness.GitSource, harnessDir, dir string) (string, *RepoResult, error) {
	if err := checkInstalledLinks(harnessDir); err != nil {
		return "", nil, fmt.Errorf("resolving %s: %w", gs.Git, err)
	}
	if gs.Path != "" {
		if err := pathutil.CheckSubpath(gs.Path); err != nil {
			return "", nil, fmt.Errorf("include path: %w", err)
		}
	}
	return filepath.Join(dir, gs.Path), &RepoResult{Path: dir}, nil
}

// resolveLocalSource resolves a local filesystem include against the harness
// root. Absolute paths are used as-is; relative paths are joined to harnessDir.
// Subpath (gs.Path) is applied on top if set.
func resolveLocalSource(gs harness.GitSource, harnessDir string) (string, error) {
	if err := CheckFetchedSource(gs, harnessDir); err != nil {
		return "", err
	}
	local := gs.Local
	if !filepath.IsAbs(local) {
		if err := pathutil.CheckSubpath(local); err != nil {
			return "", fmt.Errorf("local include: %w", err)
		}
		if harnessDir == "" {
			return "", fmt.Errorf("local include %q: harness directory not known, cannot resolve relative path", local)
		}
		local = filepath.Join(harnessDir, local)
	}
	if _, err := os.Stat(local); os.IsNotExist(err) {
		return "", fmt.Errorf("local include %q: path not found", gs.Local)
	}

	basePath := local
	if gs.Path != "" {
		if err := pathutil.CheckSubpath(gs.Path); err != nil {
			return "", fmt.Errorf("local include path: %w", err)
		}
		basePath = filepath.Join(local, gs.Path)
		if _, err := os.Stat(basePath); os.IsNotExist(err) {
			return "", fmt.Errorf("path %q not found in local source %q", gs.Path, gs.Local)
		}
	}
	return basePath, nil
}

// CheckLocalInclude checks a "local" include against the allow-list. A
// relative one is confined to the harness directory (resolveLocalSource
// refuses an escape), so it is part of the harness and not a source. An
// absolute one can point anywhere and is read on every run, so it is
// governed like any other source. A nil cfg allows everything.
func CheckLocalInclude(cfg *config.Config, inc harness.Include, harnessDir string) error {
	if cfg == nil || !filepath.IsAbs(inc.Local) {
		return nil
	}
	if err := cfg.CheckSource(inc.Local, harnessDir); err != nil {
		return fmt.Errorf("include %q: %w", inc.Local, err)
	}
	return nil
}

// chainLink is one step on the include chain being resolved, kept to catch a
// harness that includes itself, directly or through others.
type chainLink struct {
	id    string // identity, see includeIdentity
	label string // display name for the error message
}

// includeResolver carries what resolving one harness's includes shares across
// the recursion into included harnesses.
type includeResolver struct {
	cfg    *config.Config
	source sourceResolver
	// done holds the identity of every harness include already resolved, so a
	// harness reached by two routes (a diamond) contributes once.
	done map[string]bool
	// selected holds the namespaces a --profile or --focus named: the value
	// is the profile applied to that included harness, empty when the
	// namespace is only used for its focus.
	selected map[string]string
	// seen records every harness include met, by namespace, with the
	// identity and display chain of each distinct harness, so a namespace
	// two harnesses share is caught when something uses it.
	seen map[string][]seenHarness
	// profileErr holds a failed profile lookup per namespace. It is raised
	// by check, after ambiguity, since a namespace two harnesses share fails
	// as ambiguous whichever of them lacked the profile.
	profileErr map[string]error
	// parents records, for every harness include met, the identity of the
	// harness that includes it, once per route, including the routes the
	// walk skips because the harness was already resolved. The root is
	// rootID.
	parents map[string][]string
	// removals holds the MCP servers each walked harness sets to null, by
	// identity.
	removals map[string][]string
	// hookLinks records, for every harness include met, each include of it
	// (once per route, picked or not, including the routes the walk skips):
	// the harness that includes it and whether that include says
	// "hooks": true. It is keyed by the harness's identity, not by its node,
	// so a picked include and a whole one of the same harness agree.
	hookLinks map[string][]hookLink
	rootID    string
	// notes holds, by the identity of the harness that declares it, a note
	// for each include of that harness that closes a cycle.
	notes map[string][]string
	// versions records, for every git source met (its repository and
	// subpath), the identity it resolved to, with its version, and the chain
	// it was first reached by, so the same source at two versions is caught.
	versions map[string]sourceVersion
}

// IsLocal reports whether the result came from a "local" include.
func (r ResolveResult) IsLocal() bool { return r.sourceKey == "" }

// sourceVersion is the version a git source resolved to, and where.
type sourceVersion struct {
	id      string
	version string
	chain   string
}

// hookLink is one include of a harness: who includes it, and whether that
// include consents to its hooks.
type hookLink struct {
	parent string
	hooks  *bool
}

// seenHarness is one harness met under a namespace.
type seenHarness struct {
	id      string
	chain   string
	harness *harness.Harness
}

// sourceResolver resolves one git source to a directory on disk.
type sourceResolver func(gs harness.GitSource, harnessDir string) (string, *RepoResult, error)

// sectionLabel names an include in the heading of its instructions section:
// its source, with the subpath appended when the include is scoped to one.
func sectionLabel(source, path string) string {
	if path == "" {
		return source
	}
	return source + "/" + strings.Trim(path, "/")
}

// localLabel names a local include. The heading ends up in assembled
// instructions and exports that get published, so it never
// carries a filesystem path from the build machine. An include with a manifest
// is named by its harness name; otherwise a relative path is kept as written
// and an absolute one is reduced to its base directory name.
func localLabel(local, path, basePath string) string {
	if hj, err := plugin.LoadPluginJSON(basePath); err == nil {
		return hj.Name
	}
	return sectionLabel(portableSource(local), path)
}

// gitLabel names a git include: owner/repo, plus the subpath when scoped. A
// source that is really a filesystem path (a file:// or absolute URL) is
// reduced to its base directory name.
func gitLabel(url, path string) string {
	return sectionLabel(portableSource(ShortGitURL(url)), path)
}

// portableSource keeps a relative source as written and reduces an absolute
// one to its base directory name.
func portableSource(source string) string {
	if filepath.IsAbs(source) {
		return filepath.Base(filepath.Clean(source))
	}
	return source
}

// resolveWith resolves all includes using the given source resolver, at every
// depth: an included harness's own includes follow the same own-repo and cache
// rules as the root's.
//
// An include whose directory holds a harness manifest is loaded, and its own
// includes are resolved in turn unless the include picks artifacts. The
// result lists dependencies before the harness that includes them, and p's
// own includes in order, so that later content keeps overriding earlier.
func resolveWith(p *harness.Harness, cfg *config.Config, resolve sourceResolver) ([]ResolveResult, error) {
	results, _, err := resolveSelected(p, cfg, resolve, harness.Selection{})
	return results, err
}

// resolveSelected is resolveWith with the profiles and focus of sel applied
// to the included harnesses they name. A namespaced focus is returned: its
// profile, if it has one, is applied to its harness, which is only known
// once the graph has been walked, so the walk runs again with the profile.
func resolveSelected(p *harness.Harness, cfg *config.Config, resolve sourceResolver, sel harness.Selection) ([]ResolveResult, *plugin.Focus, error) {
	selected := make(map[string]string, len(sel.Included)+1)
	for ns, profile := range sel.Included {
		selected[ns] = profile
	}
	if sel.FocusNS != "" {
		if _, ok := selected[sel.FocusNS]; !ok {
			selected[sel.FocusNS] = ""
		}
	}

	results, r, err := walkIncludes(p, cfg, resolve, selected)
	if err != nil {
		return nil, nil, err
	}
	if sel.FocusNS == "" {
		return results, nil, nil
	}

	inner := r.seen[sel.FocusNS][0].harness
	focus, ok := inner.Focuses[sel.FocusName]
	if !ok {
		return nil, nil, fmt.Errorf("focus %q not defined in included harness %q (%s)", sel.FocusName, sel.FocusNS, availableNames(inner.Focuses, "focuses"))
	}
	if focus.Profile != "" && selected[sel.FocusNS] != focus.Profile {
		selected[sel.FocusNS] = focus.Profile
		if results, _, err = walkIncludes(p, cfg, resolve, selected); err != nil {
			return nil, nil, err
		}
	}
	return results, &focus, nil
}

func walkIncludes(p *harness.Harness, cfg *config.Config, resolve sourceResolver, selected map[string]string) ([]ResolveResult, *includeResolver, error) {
	r := &includeResolver{
		cfg: cfg, source: resolve, done: map[string]bool{},
		selected: selected, seen: map[string][]seenHarness{}, profileErr: map[string]error{},
		parents: map[string][]string{}, removals: map[string][]string{},
		hookLinks: map[string][]hookLink{}, rootID: dirIdentity(p.Dir),
		notes: map[string][]string{}, versions: map[string]sourceVersion{},
	}
	chain := []chainLink{{id: r.rootID, label: "root"}}
	results, err := r.resolve(p, chain, "")
	if err != nil {
		return nil, nil, err
	}
	r.applyRemovals(results)
	r.applyHooksConsent(results)
	if err := r.check(); err != nil {
		return nil, nil, err
	}
	return results, r, nil
}

// AmbiguousNamespaceError is returned when a selection names a namespace that
// more than one included harness answers to.
type AmbiguousNamespaceError struct {
	Namespace string
	msg       string
}

func (e *AmbiguousNamespaceError) Error() string { return e.msg }

// availableNames words the names a map declares for an error message.
func availableNames[V any](m map[string]V, what string) string {
	if len(m) == 0 {
		return "the harness declares no " + what
	}
	return fmt.Sprintf("available: %v", slices.Sorted(maps.Keys(m)))
}

// register records a harness met under namespace ns. A harness reached twice
// is the same harness and is recorded once.
func (r *includeResolver) register(ns, id, chain string, h *harness.Harness) {
	if slices.ContainsFunc(r.seen[ns], func(s seenHarness) bool { return s.id == id }) {
		return
	}
	r.seen[ns] = append(r.seen[ns], seenHarness{id: id, chain: chain, harness: h})
}

// applyProfile resolves the profile selected for namespace ns on an included
// harness. An undefined profile is held in profileErr, not returned: see
// check.
func (r *includeResolver) applyProfile(ns string, inner *harness.Harness) *harness.Harness {
	profile := r.selected[ns]
	if profile == "" {
		return inner
	}
	if _, ok := inner.Profiles[profile]; !ok {
		if _, held := r.profileErr[ns]; !held {
			r.profileErr[ns] = fmt.Errorf("profile %q not defined in included harness %q (%s)", profile, ns, availableNames(inner.Profiles, "profiles"))
		}
		return inner
	}
	resolved, err := harness.ResolveProfile(inner, profile)
	if err != nil {
		if _, held := r.profileErr[ns]; !held {
			r.profileErr[ns] = fmt.Errorf("profile %q of included harness %q: %w", profile, ns, err)
		}
		return inner
	}
	return resolved
}

// check reports what a namespaced --profile or --focus got wrong once the
// whole graph is known: a namespace no harness answers to, one that more
// than one does, or a profile its harness does not define. A namespace that
// nothing selected is never an error, however many harnesses share it.
func (r *includeResolver) check() error {
	for _, ns := range slices.Sorted(maps.Keys(r.selected)) {
		switch found := r.seen[ns]; {
		case len(found) == 0:
			if len(r.seen) == 0 {
				return fmt.Errorf("no included harness has namespace %q (the harness includes no other harnesses)", ns)
			}
			return fmt.Errorf("no included harness has namespace %q (available: %s)", ns, strings.Join(slices.Sorted(maps.Keys(r.seen)), ", "))
		case len(found) > 1:
			chains := make([]string, len(found))
			for i, f := range found {
				chains[i] = f.chain
			}
			return &AmbiguousNamespaceError{Namespace: ns, msg: fmt.Sprintf("namespace %q is ambiguous: %s; give one include an \"as\" alias", ns, strings.Join(chains, " and "))}
		}
		if err := r.profileErr[ns]; err != nil {
			return err
		}
	}
	return nil
}

// removedFrom returns the servers that included harnesses' nulls remove
// from the include with identity id. A null in an included harness drops the
// server from what reaches the root through that harness, so a route removes
// what any harness along it sets to null. An include reached by more than one
// route loses a server only when every route removes it: a route that keeps
// it, such as a direct include by the root, wins. The outcome does not depend
// on the order the includes are listed in. The root's own nulls are applied
// later, by harness.ComposeMCPServers, and are not counted here.
func (r *includeResolver) removedFrom(id string, memo map[string][]string) []string {
	if id == r.rootID {
		return nil
	}
	if got, ok := memo[id]; ok {
		return got
	}
	memo[id] = nil // the walk skips the include that closes a cycle; this only guards the recursion
	var common []string
	for i, parent := range r.parents[id] {
		route := slices.Clone(r.removedFrom(parent, memo))
		if parent != r.rootID {
			route = append(route, r.removals[parent]...)
		}
		if i == 0 {
			common = route
			continue
		}
		common = slices.DeleteFunc(common, func(name string) bool { return !slices.Contains(route, name) })
	}
	slices.Sort(common)
	common = slices.Compact(common)
	memo[id] = common
	return common
}

// applyRemovals drops from each included harness the servers that every
// route to it removes (see removedFrom).
func (r *includeResolver) applyRemovals(results []ResolveResult) {
	memo := map[string][]string{}
	for i := range results {
		h := results[i].Harness
		if h == nil {
			continue
		}
		removals := r.removedFrom(results[i].node, memo)
		if len(removals) == 0 {
			continue
		}
		view := *h
		view.MCPServers = make(map[string]plugin.MCPServer, len(h.MCPServers))
		for name, s := range h.MCPServers {
			if !slices.Contains(removals, name) {
				view.MCPServers[name] = s
			}
		}
		results[i].Harness = &view
	}
}

// hooksConsent reports whether the hooks of the harness with identity id may
// run. Hooks are off unless consented to, and when the routes to a harness
// disagree that default holds, with the root's own direct include as its
// final word: if the root includes the harness directly, that include
// decides, with "hooks": true or without it, whatever other routes say.
// Otherwise every route must say "hooks": true at every link. The outcome does
// not depend on the order the includes are listed in.
func (r *includeResolver) hooksConsent(id string, memo map[string]bool) bool {
	if id == r.rootID {
		return true
	}
	if got, ok := memo[id]; ok {
		return got
	}
	memo[id] = false // the walk skips the include that closes a cycle; this only guards the recursion
	links := r.hookLinks[id]
	direct := slices.DeleteFunc(slices.Clone(links), func(l hookLink) bool { return l.parent != r.rootID })
	if len(direct) > 0 {
		links = direct
	}
	consent := len(links) > 0
	for _, l := range links {
		if l.hooks == nil || !*l.hooks || !r.hooksConsent(l.parent, memo) {
			consent = false
			break
		}
	}
	memo[id] = consent
	return consent
}

// hooksDeclined reports whether the routes that decide the hooks of the
// harness with identity id (the same ones hooksConsent weighs) include an
// explicit "hooks": false, at the include itself or at a link above it.
func (r *includeResolver) hooksDeclined(id string, seen map[string]bool) bool {
	if id == r.rootID || seen[id] {
		return false
	}
	seen[id] = true
	links := r.hookLinks[id]
	direct := slices.DeleteFunc(slices.Clone(links), func(l hookLink) bool { return l.parent != r.rootID })
	if len(direct) > 0 {
		links = direct
	}
	for _, l := range links {
		if l.hooks != nil && !*l.hooks || r.hooksDeclined(l.parent, seen) {
			return true
		}
	}
	return false
}

// applyHooksConsent sets HooksActive on each included harness (see
// hooksConsent).
func (r *includeResolver) applyHooksConsent(results []ResolveResult) {
	memo := map[string]bool{}
	for i := range results {
		if results[i].id != "" {
			results[i].HooksActive = r.hooksConsent(results[i].id, memo)
			results[i].HooksDeclined = !results[i].HooksActive && r.hooksDeclined(results[i].id, map[string]bool{})
		}
	}
}

// resolve resolves p's includes. via is the display chain of the harness p was
// reached through, empty for the root.
func (r *includeResolver) resolve(p *harness.Harness, chain []chainLink, via string) ([]ResolveResult, error) {
	var results []ResolveResult
	parent := chain[len(chain)-1].id

	for _, inc := range p.Includes {
		res, id, err := r.resolveOne(p, inc)
		if err != nil {
			return nil, err
		}
		res.Chain = res.Source
		if res.Path != "" {
			res.Chain += "//" + res.Path
		}
		label := res.Chain
		if via != "" {
			res.Chain = via + " > " + res.Chain
		}
		if err := r.checkVersion(res, id); err != nil {
			return nil, err
		}

		if !harness.IsHarnessDir(res.Content.BasePath) {
			results = append(results, res)
			continue
		}

		inner, err := harness.LoadDir(res.Content.BasePath)
		if err != nil {
			return nil, fmt.Errorf("loading included harness %s: %w", res.Chain, err)
		}

		// An include of a harness already on the chain closes a cycle. The
		// harness it names is already being included, so the edge adds
		// nothing: it is skipped, and noted on the harness that declares it.
		// It counts as no route to that harness, so it neither narrows its
		// MCP servers nor withholds consent to its hooks. A harness that
		// includes itself directly is refused.
		if len(inc.Pick) == 0 {
			if at := slices.IndexFunc(chain, func(l chainLink) bool { return l.id == id }); at >= 0 {
				if at == len(chain)-1 {
					return nil, fmt.Errorf("harness %s includes itself", chain[at].label)
				}
				r.notes[parent] = append(r.notes[parent], fmt.Sprintf(
					"include cycle: %s -> %s; %s is already included, so this include adds nothing",
					chainLabels(chain), chain[at].label, chain[at].label))
				continue
			}
		}

		ns := inc.As
		if ns == "" {
			ns = inner.Name
		}
		res.Namespace = ns
		res.id = id
		r.hookLinks[id] = append(r.hookLinks[id], hookLink{parent: parent, hooks: inc.Hooks})
		r.register(ns, id, res.Chain, inner)
		inner = r.applyProfile(ns, inner)
		res.Harness = inner

		// A local include is known by the harness it holds, as a Git one is by
		// its repository, rather than by a path that differs per machine.
		if inc.IsLocal() && inner.Name != "" {
			label = inner.Name
			if res.Path != "" {
				label += "//" + res.Path
			}
			res.Chain = label
			if via != "" {
				res.Chain = via + " > " + label
			}
		}

		if len(inc.Pick) > 0 {
			// A picked include contributes its picked artifacts and its MCP
			// servers; its own includes are not followed.
			key := id + pickKey(inc.Pick)
			r.parents[key] = append(r.parents[key], parent)
			if !r.done[key] {
				r.done[key] = true
				res.node = key
				results = append(results, res)
			}
			continue
		}

		r.parents[id] = append(r.parents[id], parent)
		if r.done[id] {
			continue
		}
		r.removals[id] = inner.MCPRemovals
		res.node = id
		deps, err := r.resolve(inner, append(chain[:len(chain):len(chain)], chainLink{id: id, label: label}), res.Chain)
		if err != nil {
			return nil, err
		}
		r.done[id] = true
		res.Notes = r.notes[id]
		results = append(results, deps...)
		results = append(results, res)
	}

	return results, nil
}

func chainLabels(chain []chainLink) string {
	labels := make([]string, len(chain))
	for i, l := range chain {
		labels[i] = l.label
	}
	return strings.Join(labels, " -> ")
}

func pickKey(pick []string) string {
	sorted := slices.Sorted(slices.Values(pick))
	return "|" + strings.Join(sorted, ",")
}

// dirIdentity is the identity of a local directory: its absolute path with
// symlinks resolved where the path exists.
func dirIdentity(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = filepath.Clean(dir)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

// checkVersion refuses a git source reached at two versions: one repository
// and subpath whose includes resolve to different commits (or, with no
// commit known, name different refs). The graph would otherwise hold two
// copies of one harness, so the error names both chains. A source reached
// again at the same version is one harness, which the walk includes once.
func (r *includeResolver) checkVersion(res ResolveResult, id string) error {
	if res.sourceKey == "" {
		return nil
	}
	first, ok := r.versions[res.sourceKey]
	if !ok {
		r.versions[res.sourceKey] = sourceVersion{id: id, version: res.version, chain: res.Chain}
		return nil
	}
	if first.id == id {
		return nil
	}
	return fmt.Errorf("include %s is reached at two versions: %s by %s, and %s by %s; include it at one version",
		res.sourceKey, displayVersion(first.version), first.chain, displayVersion(res.version), res.Chain)
}

// displayVersion words a version for an error: the commit or ref, or the
// default branch when the include names no ref.
func displayVersion(v string) string {
	if v == "" {
		return "the default branch"
	}
	return v
}

// resolveOne resolves a single include of p to a ResolveResult, applying the
// allow-list, and returns the include's identity for cycle detection.
func (r *includeResolver) resolveOne(p *harness.Harness, inc harness.Include) (ResolveResult, string, error) {
	if inc.IsLocal() {
		if err := CheckLocalInclude(r.cfg, inc, p.Dir); err != nil {
			return ResolveResult{}, "", err
		}
		basePath, err := resolveLocalSource(inc.GitSource, p.Dir)
		if err != nil {
			return ResolveResult{}, "", err
		}
		return ResolveResult{
			Content: ResolvedContent{
				BasePath:       basePath,
				Paths:          inc.Pick,
				Label:          localLabel(inc.Local, inc.Path, basePath),
				NoInstructions: !inc.InstructionsEnabled(),
			},
			Source: inc.Local,
			Path:   inc.Path,
			Cloned: false,
			Cached: true,
		}, dirIdentity(basePath), nil
	}

	if r.cfg != nil {
		if err := r.cfg.CheckSource(inc.Git, p.Dir); err != nil {
			return ResolveResult{}, "", fmt.Errorf("include %q: %w", inc.Git, err)
		}
	}

	basePath, repoResult, err := r.source(inc.GitSource, p.Dir)
	if err != nil {
		return ResolveResult{}, "", err
	}

	// A git include is known by its repository, subpath and the commit it
	// resolved to, so two refs naming one commit are one harness. Without a
	// resolved commit, the ref stands in.
	version := inc.Ref
	if repoResult != nil && repoResult.SHA != "" {
		version = repoResult.SHA
	}
	sourceKey := ShortGitURL(GitSourceURL(inc.Git, p.Dir)) + "//" + inc.Path
	id := sourceKey + "@" + version
	remote := !IsOwnRepoSource(inc.GitSource, p.Dir)
	remoteKey := ""
	if remote {
		remoteKey = sourceKey + "@" + inc.Ref
	}
	return ResolveResult{
		sourceKey: sourceKey,
		version:   version,
		Remote:    remote,
		RemoteKey: remoteKey,
		Commit:    repoResult.SHA,
		Content: ResolvedContent{
			BasePath:       basePath,
			Paths:          inc.Pick,
			Label:          gitLabel(inc.Git, inc.Path),
			NoInstructions: !inc.InstructionsEnabled(),
		},
		Source: ShortGitURL(inc.Git),
		Path:   inc.Path,
		Cloned: repoResult.Cloned,
		Cached: !repoResult.Cloned,
	}, id, nil
}

// IncludeNotes returns the notes about the include graph among resolved, in
// content order: an include cycle, and the include that closes it.
func IncludeNotes(resolved []ResolveResult) []string {
	var out []string
	for _, r := range resolved {
		out = append(out, r.Notes...)
	}
	return out
}

// IncludedHarnesses lists the harnesses among resolved, in content order, for
// harness.ComposeMCPServers and harness.ComposeMCPServersForExport.
func IncludedHarnesses(resolved []ResolveResult) []harness.IncludedHarness {
	var out []harness.IncludedHarness
	for _, r := range resolved {
		if r.Harness != nil {
			out = append(out, harness.IncludedHarness{Harness: r.Harness, Source: r.Chain})
		}
	}
	return out
}

// ResolveGitSource clones/updates a GitSource and returns the resolved base path,
// scoped to the optional sub-path within the repo. harnessDir is the directory
// of the harness that names the source; a relative source resolves against it.
func ResolveGitSource(gs harness.GitSource, harnessDir string) (string, *RepoResult, error) {
	return resolveGitSourceWith(gs, harnessDir, EnsureRepo)
}

// Resolve fetches all includes for a harness and returns resolved content
// with resolution metadata (cloned vs cached).
// If cfg is non-nil, remote sources are checked against the allowed sources list.
func Resolve(p *harness.Harness, cfg *config.Config) ([]ResolveResult, error) {
	return resolveWith(p, cfg, ResolveGitSource)
}

// ShortGitURL abbreviates a git URL for display: the host, scheme, user and
// port are dropped, along with a trailing ".git", so every spelling of one
// repo reads the same.
//
//	"github.com/eyelock/assistants"              -> "eyelock/assistants"
//	"https://github.com/eyelock/assistants.git"  -> "eyelock/assistants"
//	"git@github.com:eyelock/assistants.git"      -> "eyelock/assistants"
//	"ssh://git@github.com/eyelock/assistants"    -> "eyelock/assistants"
//	"file:///tmp/repos/inc"                      -> "/tmp/repos/inc"
//
// Local paths are kept as written.
func ShortGitURL(url string) string {
	if strings.HasPrefix(url, "/") || strings.HasPrefix(url, ".") {
		return url
	}
	if p, ok := strings.CutPrefix(url, "file://"); ok {
		return p
	}

	var repoPath string
	if _, rest, ok := strings.Cut(url, "://"); ok {
		// scheme://[user@]host[:port]/org/repo
		_, repoPath, ok = strings.Cut(rest, "/")
		if !ok {
			return rest
		}
	} else if colon, slash := strings.Index(url, ":"), strings.Index(url, "/"); colon >= 0 && (slash < 0 || colon < slash) {
		// scp-like ssh: [user@]host:org/repo
		repoPath = url[colon+1:]
	} else if slash >= 0 {
		// shorthand: host/org/repo
		repoPath = url[slash+1:]
	} else {
		return url
	}

	repoPath = strings.Trim(repoPath, "/")
	repoPath = strings.TrimSuffix(repoPath, ".git")
	if repoPath == "" {
		return url
	}
	return repoPath
}

// RepoResult describes the outcome of EnsureRepo.
type RepoResult struct {
	Path string // path to the cached repo on disk
	SHA  string // resolved commit SHA at HEAD after fetch/checkout
	// ResolvedRef is the branch name actually tracked by this clone.
	// For non-empty input refs it equals the input ref. For empty input
	// refs it is read from the cache's origin/HEAD symref, the remote's
	// default branch as of the last clone or update (an update with no ref
	// follows the remote's HEAD and re-points the symref to match; it is
	// empty when the remote's HEAD names no branch). Used by --check-updates
	// to probe the same ref that ynh update tracks, so the two stay
	// consistent.
	ResolvedRef string
	Cloned      bool // true if freshly cloned (not previously cached)
	Changed     bool // true if HEAD moved during update
}

// EnsureRepo clones or updates a Git repo in the cache directory.
func EnsureRepo(gitURL string, ref string) (RepoResult, error) {
	return EnsureRepoChecked(gitURL, ref, nil)
}

// EnsureRepoChecked is EnsureRepo with a check run on the repo while the
// cache entry's lock is still held. If check returns an error and this call
// made the clone (Cloned), the clone is removed before the lock is released,
// so a refusal leaves the cache as it found it and no other ynh process using
// the same entry can see it vanish. The lock file is never removed: peers may
// already hold or wait on it. A nil check is plain EnsureRepo. The result is
// returned with the check's error, wrapped in a *CheckError.
func EnsureRepoChecked(gitURL string, ref string, check func(RepoResult) error) (RepoResult, error) {
	// The one scheme check inside the fetch path (ynh #1185): every route that
	// clones, including profile include add and URLs read from harness
	// manifests and registry entries, refuses http:// and git:// here, before
	// the cache is touched.
	if err := CheckGitURLScheme(gitURL); err != nil {
		return RepoResult{}, err
	}
	cacheDir := config.CacheDir()
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return RepoResult{}, err
	}

	repoDir := filepath.Join(cacheDir, repoDirName(gitURL, ref))
	fullURL := NormalizeGitURL(gitURL)

	// Serialize concurrent ynh processes against this same cache entry —
	// without this, racing RemoveAll/clone calls produced "directory not
	// empty" and "could not lock config file" errors when e.g. a TUI fired
	// multiple ynh invocations in parallel.
	var result RepoResult
	lockErr := withRepoLock(repoDir+".lock", func() error {
		r, fetched := fetchedAlready(repoDir)
		if !fetched {
			var err error
			r, err = ensureRepoLocked(repoDir, fullURL, ref)
			if err != nil {
				result = r
				return err
			}
		}
		result = r
		if lerr := checkFetchedLinks(gitURL, r.Path); lerr != nil {
			if r.Cloned {
				_ = os.RemoveAll(repoDir)
			}
			return lerr
		}
		if check == nil {
			rememberFetched(repoDir, r)
			return nil
		}
		if cerr := check(r); cerr != nil {
			if r.Cloned {
				_ = os.RemoveAll(repoDir)
			}
			return &CheckError{Err: cerr}
		}
		rememberFetched(repoDir, r)
		return nil
	})

	return result, lockErr
}

// fetchOnce remembers which cache entries have been fetched since
// FetchEachRemoteOnce turned it on. Nil when off.
var fetchOnce struct {
	mu   sync.Mutex
	done map[string]RepoResult
}

// FetchEachRemoteOnce makes EnsureRepo fetch each cache entry, one repository
// at one ref, at most once until stop is called: a later call returns the
// first one's result, as neither cloned nor changed, without reaching the
// remote. A failed fetch is not remembered, so the next call tries again.
// `ynh update` walks the same sources several times (the include list, the
// whole include graph, the delegate graph) and fetched them on every pass
// (ynh #1398).
func FetchEachRemoteOnce() (stop func()) {
	fetchOnce.mu.Lock()
	defer fetchOnce.mu.Unlock()
	fetchOnce.done = map[string]RepoResult{}
	return func() {
		fetchOnce.mu.Lock()
		defer fetchOnce.mu.Unlock()
		fetchOnce.done = nil
	}
}

func fetchedAlready(repoDir string) (RepoResult, bool) {
	fetchOnce.mu.Lock()
	defer fetchOnce.mu.Unlock()
	r, ok := fetchOnce.done[repoDir]
	if !ok {
		return RepoResult{}, false
	}
	// A clone removed since, as by a refusal, is fetched again.
	if _, err := os.Stat(filepath.Join(repoDir, ".git")); err != nil {
		return RepoResult{}, false
	}
	r.Cloned, r.Changed = false, false
	return r, true
}

func rememberFetched(repoDir string, r RepoResult) {
	fetchOnce.mu.Lock()
	defer fetchOnce.mu.Unlock()
	if fetchOnce.done == nil {
		return
	}
	if _, ok := fetchOnce.done[repoDir]; !ok {
		fetchOnce.done[repoDir] = r
	}
}

func ensureRepoLocked(repoDir, fullURL, ref string) (RepoResult, error) {
	if _, err := os.Stat(filepath.Join(repoDir, ".git")); os.IsNotExist(err) {
		// No .git dir — remove any partial/pre-existing directory before cloning.
		if err := os.RemoveAll(repoDir); err != nil {
			return RepoResult{}, fmt.Errorf("removing incomplete cache dir: %w", err)
		}
		// SHA refs can't go through `clone --branch <sha>` — git rejects them.
		// Use init+fetch+checkout, which works against any server that allows
		// fetch-by-SHA (GitHub does, default uploadpack.allowReachableSHA1InWant).
		if isShaLike(ref) {
			if err := cloneAtSHA(repoDir, fullURL, ref); err != nil {
				return RepoResult{}, err
			}
			return RepoResult{Path: repoDir, SHA: gitHead(repoDir), ResolvedRef: ref, Cloned: true, Changed: true}, nil
		}
		// Branch/tag: use clone --branch for the depth-1 shortcut.
		if err := shallowCloneWithRetry(fullURL, ref, repoDir); err != nil {
			if harness.IsShortSHARef(ref) {
				return RepoResult{}, shortSHAError(fullURL, ref, err)
			}
			return RepoResult{}, fmt.Errorf("git clone %s: %w", fullURL, err)
		}
		return RepoResult{Path: repoDir, SHA: gitHead(repoDir), ResolvedRef: effectiveRef(repoDir, ref), Cloned: true, Changed: true}, nil
	}

	// Update existing clone — capture HEAD before and after
	before := gitHead(repoDir)

	// A full SHA names one commit, so a clone already on it has nothing to ask
	// the remote: only the working tree is put back.
	target := "FETCH_HEAD"
	if IsFullSHA(ref) && strings.EqualFold(before, ref) {
		target = before
	} else {
		// With no ref, fetch the remote's HEAD by name. A source checkout on a
		// detached HEAD has no default branch for a clone to track (no
		// origin/HEAD symref, or one that names an unrelated branch), so
		// "origin/HEAD" cannot be reset to; the remote's own HEAD always can.
		fetchRef := ref
		if fetchRef == "" {
			fetchRef = "HEAD"
		}
		fetchErr := gitCmd("-C", repoDir, "fetch", "--depth", "1", "origin", fetchRef)

		if fetchErr != nil {
			// Stale lock file from an interrupted fetch — remove it and retry once
			// before falling through to the full re-clone path.
			if strings.Contains(fetchErr.Error(), ".lock") {
				_ = os.Remove(filepath.Join(repoDir, ".git", "shallow.lock"))
				_ = os.Remove(filepath.Join(repoDir, ".git", "index.lock"))
				fetchErr = gitCmd("-C", repoDir, "fetch", "--depth", "1", "origin", fetchRef)
			}
		}

		if fetchErr != nil {
			// Any fetch failure on a shallow clone is unrecoverable: the shallow
			// graft history may be inconsistent with what the remote sends (stale
			// grafts, missing objects, changed history). Nuke the cache and
			// re-clone clean — the cache is disposable.
			if err := os.RemoveAll(repoDir); err != nil {
				return RepoResult{}, fmt.Errorf("removing stale registry cache: %w", err)
			}
			if err := shallowCloneWithRetry(fullURL, ref, repoDir); err != nil {
				if harness.IsShortSHARef(ref) {
					return RepoResult{}, shortSHAError(fullURL, ref, err)
				}
				return RepoResult{}, fmt.Errorf("git clone %s: %w", fullURL, err)
			}
			return RepoResult{Path: repoDir, SHA: gitHead(repoDir), ResolvedRef: effectiveRef(repoDir, ref), Cloned: true, Changed: true}, nil
		}
	}

	// ynh renames a clone's .ynh-plugin/ to .agents/harness/ when it loads
	// one (see migration.ManifestDirMigrator), so the working tree may differ
	// from HEAD in ways git would refuse to check out over. The cache is
	// disposable and nothing else writes to it: put the tree back to exactly
	// what upstream has, and the next load migrates it again.
	if reason := refuseToResetClone(config.CacheDir(), repoDir); reason != "" {
		return RepoResult{}, fmt.Errorf("refusing to reset %s: %s", repoDir, reason)
	}
	if ref != "" {
		if err := gitCmd("-C", repoDir, "checkout", "--force", target); err != nil {
			return RepoResult{}, fmt.Errorf("git checkout %s in %s: %w", target, repoDir, err)
		}
	} else {
		if err := gitCmd("-C", repoDir, "reset", "--hard", "FETCH_HEAD"); err != nil {
			return RepoResult{}, fmt.Errorf("git reset in %s: %w", repoDir, err)
		}
	}
	if err := gitCmd("-C", repoDir, "clean", "-fdq"); err != nil {
		return RepoResult{}, fmt.Errorf("git clean in %s: %w", repoDir, err)
	}

	if ref == "" {
		syncOriginHead(repoDir)
	}

	after := before
	if target != before {
		after = gitHead(repoDir)
	}
	return RepoResult{Path: repoDir, SHA: after, ResolvedRef: effectiveRef(repoDir, ref), Changed: before != after}, nil
}

// syncOriginHead points the clone's origin/HEAD symref at the branch the
// remote's HEAD names now, or removes it when the remote's HEAD names none (a
// source on a detached HEAD). An update with no ref resets to the remote's
// live HEAD, so the symref ResolvedRef is read from has to follow it:
// otherwise installed.json records the clone-time branch while the cache holds
// another, and --check-updates reports drift that an update cannot clear. Best
// effort: with the remote unreachable the fetch before it would have failed.
func syncOriginHead(repoDir string) {
	out, err := exec.Command(gitBin, "-C", repoDir, "ls-remote", "--symref", "origin", "HEAD").Output()
	if err != nil {
		return
	}
	// "ref: refs/heads/<branch>\tHEAD" names the branch; a detached HEAD
	// prints only the commit line.
	for _, line := range strings.Split(string(out), "\n") {
		if name, ok := strings.CutPrefix(line, "ref: refs/heads/"); ok {
			if branch, _, ok := strings.Cut(name, "\t"); ok {
				_ = gitCmd("-C", repoDir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+branch)
				return
			}
		}
	}
	_ = gitCmd("-C", repoDir, "remote", "set-head", "origin", "--delete")
}

// refuseToResetClone reports why repoDir must not be handed to the commands
// that discard working-tree changes (checkout --force, clean), or "" when it
// may be. A pure predicate: it only stats and resolves symlinks, per
// .agents/rules/destructive-operations.md. repoDir must be strictly inside
// cacheRoot after symlinks are resolved, so the root itself, a sibling, a
// parent, or a link that escapes the cache is refused.
func refuseToResetClone(cacheRoot, repoDir string) string {
	root, err := filepath.EvalSymlinks(cacheRoot)
	if err != nil {
		return "cannot resolve the cache directory"
	}
	dir, err := filepath.EvalSymlinks(repoDir)
	if err != nil {
		return "cannot resolve the clone directory"
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "it is not strictly inside the cache directory"
	}
	return ""
}

// CacheOnlyRepo returns a cached repo without hitting the network.
// If the cache entry exists, it is returned as-is. If not, it falls back to
// EnsureRepo (which clones from the network) and prints a warning to stderr.
func CacheOnlyRepo(gitURL string, ref string) (RepoResult, error) {
	if res, ok := LookupCache(gitURL, ref); ok {
		return res, nil
	}
	// Cache miss — fall back to network fetch.
	// Caller can detect this via RepoResult.Cloned.
	return EnsureRepo(gitURL, ref)
}

// LookupCache returns the cached repo state for (gitURL, ref) without hitting
// the network. ok=false if no cache entry exists. Used to backfill harness
// provenance for pre-migration installs whose installed.json predates SHA/ref
// recording — we can still recover the install ref from the cache's pinned
// origin/HEAD symref.
func LookupCache(gitURL string, ref string) (RepoResult, bool) {
	cacheDir := config.CacheDir()
	repoDir := filepath.Join(cacheDir, repoDirName(gitURL, ref))
	if _, err := os.Stat(filepath.Join(repoDir, ".git")); err != nil {
		return RepoResult{}, false
	}
	return RepoResult{Path: repoDir, SHA: gitHead(repoDir), ResolvedRef: effectiveRef(repoDir, ref)}, true
}

// ResolveGitSourceFromCache is like ResolveGitSource but uses CacheOnlyRepo
// to avoid network access when the cache is warm.
func ResolveGitSourceFromCache(gs harness.GitSource, harnessDir string) (string, *RepoResult, error) {
	return resolveGitSourceWith(gs, harnessDir, CacheOnlyRepo)
}

// ErrNotCached is what ResolveGitSourceCacheOnly returns for a repository that
// is not in the cache.
var ErrNotCached = errors.New("not in the cache")

// ResolveGitSourceCacheOnly resolves a GitSource from the cache and never
// reaches the network: a repository that is not cached is ErrNotCached. It is
// for a caller that must decide whether, and under which rules, to fetch.
func ResolveGitSourceCacheOnly(gs harness.GitSource, harnessDir string) (string, *RepoResult, error) {
	return resolveGitSourceWith(gs, harnessDir, func(url, ref string) (RepoResult, error) {
		if res, ok := LookupCache(url, ref); ok {
			return res, nil
		}
		return RepoResult{}, ErrNotCached
	})
}

// ResolveFromCache is like Resolve but uses CacheOnlyRepo to avoid network
// access when the cache is warm. Falls back to a network fetch on cache miss.
// The harness's own repo is the exception: it is refreshed (see
// ResolveSourceForRun).
func ResolveFromCache(p *harness.Harness, cfg *config.Config) ([]ResolveResult, error) {
	return resolveWith(p, cfg, ResolveSourceForRun)
}

// ResolveSelected is Resolve with the selections of sel applied to the
// included harnesses: each namespaced profile to the harness it names, and a
// namespaced focus's profile likewise. The focus itself comes back as well,
// nil when sel names none.
func ResolveSelected(p *harness.Harness, cfg *config.Config, sel harness.Selection) ([]ResolveResult, *plugin.Focus, error) {
	if err := checkInstalledLinks(p.Dir); err != nil {
		return nil, nil, err
	}
	return resolveSelected(p, cfg, ResolveGitSource, sel)
}

// ResolveSelectedFromCache is ResolveSelected over the cache, as
// ResolveFromCache is to Resolve.
func ResolveSelectedFromCache(p *harness.Harness, cfg *config.Config, sel harness.Selection) ([]ResolveResult, *plugin.Focus, error) {
	if err := checkInstalledLinks(p.Dir); err != nil {
		return nil, nil, err
	}
	return resolveSelected(p, cfg, ResolveSourceForRun, sel)
}

// gitHead returns the short HEAD SHA for a repo, or empty string on error.
// gitBin is the resolved path to the git binary. Resolved once at startup so
// that callers invoked from GUI apps (which have a minimal PATH) can still
// find git even when PATH doesn't include Homebrew or developer tool dirs.
var gitBin = resolveGitBin()

func resolveGitBin() string {
	if path, err := exec.LookPath("git"); err == nil {
		return path
	}
	// Common macOS locations not always on GUI app PATH
	for _, candidate := range []string{
		"/usr/bin/git",
		"/opt/homebrew/bin/git",
		"/usr/local/bin/git",
	} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "git" // last resort — let exec fail with a clear error
}

// resolvedBranchName returns the bare branch name that origin/HEAD points to
// in the local cache (e.g. "main" or "develop"). Empty if the symref is not
// set or doesn't point at a remote-tracking branch under origin/.
//
// We capture this so --check-updates probes the same ref that ynh update
// tracks. Git pins this symref at clone time and does not auto-update it
// when upstream changes its default branch, so an update with no ref
// re-points it (syncOriginHead) after following the remote's HEAD.
func resolvedBranchName(repoDir string) string {
	ref, err := askGit(repoDir, []string{"refs/remotes/origin/HEAD"}, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err != nil {
		return ""
	}
	const prefix = "refs/remotes/origin/"
	if !strings.HasPrefix(ref, prefix) {
		return ""
	}
	return strings.TrimPrefix(ref, prefix)
}

// effectiveRef returns the ref to record alongside this clone. If the caller
// supplied an explicit ref it is echoed; otherwise the cache's resolved
// branch name is returned (empty string if it cannot be determined).
func effectiveRef(repoDir, inputRef string) string {
	if inputRef != "" {
		return inputRef
	}
	return resolvedBranchName(repoDir)
}

func gitHead(repoDir string) string {
	// HEAD is rewritten by a checkout and the index by a reset or a commit.
	out, err := askGit(repoDir, []string{"HEAD", "index"}, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

// gitCmd runs a git command, suppressing output unless it fails.
// Replaceable in tests via gitCmdFunc.
var gitCmdFunc = func(args ...string) error {
	cmd := exec.Command(gitBin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	return nil
}

func gitCmd(args ...string) error {
	defer forgetGitAnswers(args)
	return gitCmdFunc(args...)
}

// LsRemote queries the upstream SHA for ref on gitURL via `git ls-remote`,
// without cloning. Empty ref resolves to HEAD. Returns the resolved SHA or
// an error if the network probe fails or the ref is not present upstream.
//
// Replaceable in tests via LsRemoteFunc.
func LsRemote(gitURL, ref string) (string, error) {
	return LsRemoteFunc(gitURL, ref)
}

// LsRemoteFunc is the implementation behind LsRemote, broken out so tests
// can stub network behaviour without shelling out to git.
var LsRemoteFunc = func(gitURL, ref string) (string, error) {
	fullURL := NormalizeGitURL(gitURL)
	// A ref beginning with "-" is read by git as an option, not a ref:
	// "--upload-pack=..." would run a command of the caller's choosing.
	// NormalizeGitURL already forces a scheme on the URL, closing the same
	// hole for that argument; the ref had no equivalent guard.
	if strings.HasPrefix(ref, "-") {
		return "", fmt.Errorf("git ref %q may not begin with %q", ref, "-")
	}
	args := []string{"ls-remote", "--exit-code"}
	// Everything after this is positional, whatever it looks like.
	args = append(args, "--end-of-options", fullURL)
	if ref != "" {
		args = append(args, ref)
	} else {
		args = append(args, "HEAD")
	}
	cmd := exec.Command(gitBin, args...)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git ls-remote %s: %w", fullURL, err)
	}

	// git ls-remote does suffix pattern matching: passing "main" also matches
	// branches like "daisy/caffeinate/main". Parse all lines and return the
	// SHA whose refname is an exact match on the intended canonical name.
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sha, refName := fields[0], fields[1]
		if ref == "" {
			// HEAD probe: accept "HEAD" or any refs/heads/<branch>.
			if refName == "HEAD" || strings.HasPrefix(refName, "refs/heads/") {
				return sha, nil
			}
			continue
		}
		// Named ref: accept an already-qualified ref as-is; otherwise require
		// an exact refs/heads/<ref> or refs/tags/<ref> match so partial-name
		// branches (e.g. foo/main) don't shadow the intended target.
		if strings.HasPrefix(ref, "refs/") {
			if refName == ref {
				return sha, nil
			}
		} else if refName == "refs/heads/"+ref || refName == "refs/tags/"+ref {
			return sha, nil
		}
	}
	return "", fmt.Errorf("git ls-remote %s: ref %q not found in remote", fullURL, ref)
}

// PurgeCacheDirsForURL removes all cache directories associated with the given
// Git URL (all refs). It derives the org--repo name prefix from the URL and
// deletes every subdirectory of the cache that starts with that prefix.
func PurgeCacheDirsForURL(gitURL string) error {
	cacheDir := config.CacheDir()
	prefix := repoDirPrefix(gitURL)

	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("reading cache dir: %w", err)
	}

	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix+"--") {
			if err := os.RemoveAll(filepath.Join(cacheDir, e.Name())); err != nil {
				return fmt.Errorf("removing cache dir %s: %w", e.Name(), err)
			}
		}
	}
	return nil
}

// repoDirPrefix returns the org--repo portion of the cache dir name (without the hash suffix).
func repoDirPrefix(url string) string {
	cleaned := strings.TrimSuffix(url, ".git")
	if strings.HasPrefix(cleaned, "git@") {
		if idx := strings.Index(cleaned, ":"); idx > 0 {
			cleaned = cleaned[idx+1:]
		}
	}
	cleaned = strings.TrimPrefix(cleaned, "https://")
	cleaned = strings.TrimPrefix(cleaned, "http://")
	parts := strings.Split(cleaned, "/")
	if len(parts) >= 2 {
		return fmt.Sprintf("%s--%s", parts[len(parts)-2], parts[len(parts)-1])
	}
	return parts[len(parts)-1]
}

// shaLike matches a 40-character hex commit SHA. Git refuses to take a
// SHA via `clone --branch`, so SHA pinning has to go through init+fetch.
var shaLike = regexp.MustCompile(`^[0-9a-f]{40}$`)

// shortSHAError explains a failed clone of a ref that looks like an
// abbreviated SHA. git cannot clone one, so the ref must be the full
// 40-character SHA, or a branch or tag name.
func shortSHAError(url, ref string, cause error) error {
	return fmt.Errorf("git clone %s: ref %q looks like a short commit SHA, which ynh cannot fetch; "+
		"use the full 40-character SHA (git rev-parse %s) or a branch or tag name: %w", url, ref, ref, cause)
}

func isShaLike(ref string) bool {
	return shaLike.MatchString(ref)
}

// isTransientShallowErr reports whether err looks like a known transient
// git shallow-clone failure that a clean retry can resolve. Git can
// intermittently produce these on `clone --depth 1` when its own internal
// state races against the just-written shallow file or a stale lock from
// an interrupted prior run.
func isTransientShallowErr(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "shallow file has changed") ||
		strings.Contains(s, "shallow.lock") ||
		strings.Contains(s, "index.lock")
}

// shallowCloneWithRetry runs `git clone --depth 1 [--branch ref] url dir`,
// retrying once on transient shallow-clone errors. dir is removed between
// attempts so the retry sees a clean slate.
func shallowCloneWithRetry(url, ref, dir string) error {
	args := []string{"clone", "--depth", "1"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	args = append(args, url, dir)

	err := gitCmd(args...)
	if err == nil || !isTransientShallowErr(err) {
		return err
	}
	if rmErr := os.RemoveAll(dir); rmErr != nil {
		return fmt.Errorf("removing partial clone before retry: %w", rmErr)
	}
	return gitCmd(args...)
}

// cloneAtSHA materialises a shallow checkout of url at sha into dir.
// dir must not yet exist.
func cloneAtSHA(dir, url, sha string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating cache dir: %w", err)
	}
	if err := gitCmd("-C", dir, "init", "--quiet"); err != nil {
		return fmt.Errorf("git init in %s: %w", dir, err)
	}
	if err := gitCmd("-C", dir, "remote", "add", "origin", url); err != nil {
		return fmt.Errorf("git remote add: %w", err)
	}
	if err := gitCmd("-C", dir, "fetch", "--depth", "1", "origin", sha); err != nil {
		return fmt.Errorf("git fetch %s %s: %w", url, sha, err)
	}
	if err := gitCmd("-C", dir, "checkout", "--quiet", sha); err != nil {
		return fmt.Errorf("git checkout %s: %w", sha, err)
	}
	return nil
}

// DescendsFrom reports whether commit on gitURL has ancestor in its history.
// The cache clones are shallow, so it asks a temporary repository that fetches
// commit's whole history, commits only where the remote can filter. An error
// means the history could not be fetched.
func DescendsFrom(gitURL, commit, ancestor string) (bool, error) {
	if err := CheckGitURLScheme(gitURL); err != nil {
		return false, err
	}
	// Either one read as an option would not be a commit.
	if !IsFullSHA(commit) || !IsFullSHA(ancestor) {
		return false, fmt.Errorf("%q and %q must both be full commit SHAs", commit, ancestor)
	}
	dir, err := os.MkdirTemp("", "ynh-history-*")
	if err != nil {
		return false, fmt.Errorf("creating a folder for the history: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	url := NormalizeGitURL(gitURL)
	for _, args := range [][]string{
		{"init", "--quiet", "--bare"},
		{"remote", "add", "origin", url},
		{"fetch", "--quiet", "--filter=tree:0", "origin", commit},
	} {
		if err := gitCmd(append([]string{"-C", dir}, args...)...); err != nil {
			return false, fmt.Errorf("git %s for %s: %w", args[0], url, err)
		}
	}
	// Any failure here, an ancestor the history does not hold included, is
	// "not an ancestor".
	return gitCmd("-C", dir, "merge-base", "--is-ancestor", ancestor, commit) == nil, nil
}

// CheckGitURLScheme is the one scheme check for every command that takes a Git
// URL: delegate add, delegate update, install and include add (ynh #1175, #1179).
// It refuses a URL with a scheme other than https://, ssh:// or file://, before
// anything is fetched or stored: http:// and git:// are unencrypted,
// unauthenticated transports for code that runs with the parent's tools, and
// NormalizeGitURL would mangle them into an unusable git@http:: form. The scheme
// is matched without regard to case. A value with no "://" (git@host:owner/repo.git,
// the host/owner/repo shorthand, a local path) is not judged here, and file://
// passes because each command already handles it (a delegate refuses it as a
// local path; install and include add treat it as a Git source). Callers check
// local paths before calling it, so a path is never refused by this function.
func CheckGitURLScheme(url string) error {
	i := strings.Index(url, "://")
	if i < 0 {
		return nil
	}
	switch scheme := strings.ToLower(url[:i]); scheme {
	case "https", "ssh", "file":
		return nil
	default:
		return fmt.Errorf("%q uses %s://, which is not accepted: use https://, an SSH form (git@host:owner/repo.git or ssh://host/owner/repo.git) or the host/owner/repo shorthand", url, scheme)
	}
}

// NormalizeGitURL ensures a full Git URL from shorthand.
// Local paths (starting with / or .) are returned as-is.
// Shorthand like "github.com/user/repo" becomes "git@github.com:user/repo.git" (SSH).
// SSH URLs (git@... and ssh://...), HTTPS URLs, and file:// URLs are passed through unchanged.
// (file:// is a valid git transport for local bare repos and lets the E2E suite
// exercise the cloner against controlled fixtures without going to the network.)
func NormalizeGitURL(url string) string {
	// The scheme is case-insensitive (CheckGitURLScheme accepts HTTPS://).
	lower := strings.ToLower(url)
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(url, "git@") || strings.HasPrefix(lower, "ssh://") || strings.HasPrefix(lower, "file://") {
		return url
	}
	if strings.HasPrefix(url, "/") || strings.HasPrefix(url, ".") {
		return url
	}
	// Shorthand like "github.com/user/repo" -> SSH URL.
	// SSH works for both public and private repos and is the common dev setup.
	parts := strings.SplitN(url, "/", 2)
	if len(parts) == 2 {
		host := parts[0]
		path := strings.TrimSuffix(parts[1], ".git")
		return fmt.Sprintf("git@%s:%s.git", host, path)
	}
	// Fallback: treat as HTTPS
	return "https://" + url + ".git"
}

// ReplaceCachedOrigin points every cached clone of one URL at another, without
// fetching. It is how a credential an earlier ynh cloned with leaves the cache.
func ReplaceCachedOrigin(from, to string) error {
	entries, err := os.ReadDir(config.CacheDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		dir := filepath.Join(config.CacheDir(), e.Name())
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			continue
		}
		out, err := exec.Command(gitBin, "config", "--file", filepath.Join(dir, ".git", "config"), "--get", "remote.origin.url").Output()
		if err != nil || strings.TrimSpace(string(out)) != NormalizeGitURL(from) {
			continue
		}
		// git's output can quote the old URL, so it is not passed on.
		if err := gitCmd("-C", dir, "remote", "set-url", "origin", NormalizeGitURL(to)); err != nil {
			return fmt.Errorf("could not rewrite the origin of the cached clone %s", dir)
		}
	}
	return nil
}

// CacheEntryName returns the name of the cache directory for (gitURL, ref),
// the key LookupCache computes. gitURL is the URL after GitSourceURL has made a
// relative source absolute. Exported so `ynh image` can bake a cache entry under
// the name the image's own lookup will compute.
func CacheEntryName(gitURL, ref string) string { return repoDirName(gitURL, ref) }

// repoDirName creates a deterministic cache directory name from a Git URL and ref.
// Format: org--repo--<hash> with double hyphens for parsibility.
// Including the ref ensures that the same repo at different versions gets separate cache entries.
func repoDirName(url string, ref string) string {
	key := url + "\x00" + ref
	h := sha256.Sum256([]byte(key))
	hash := fmt.Sprintf("%x", h[:4])

	// Strip .git suffix and extract path segments
	cleaned := strings.TrimSuffix(url, ".git")

	// Handle SSH URLs: git@host:org/repo
	if strings.HasPrefix(cleaned, "git@") {
		if idx := strings.Index(cleaned, ":"); idx > 0 {
			cleaned = cleaned[idx+1:]
		}
	}

	// Handle HTTPS URLs: https://host/org/repo
	cleaned = strings.TrimPrefix(cleaned, "https://")
	cleaned = strings.TrimPrefix(cleaned, "http://")

	parts := strings.Split(cleaned, "/")

	// Use last two segments as org--repo when available
	if len(parts) >= 2 {
		org := parts[len(parts)-2]
		repo := parts[len(parts)-1]
		return fmt.Sprintf("%s--%s--%s", org, repo, hash)
	}

	// Fallback: single segment
	return fmt.Sprintf("%s--%s", parts[len(parts)-1], hash)
}

// CheckError wraps an error from an EnsureRepoChecked check so the caller can
// tell it from a clone or lock failure.
type CheckError struct{ Err error }

func (e *CheckError) Error() string { return e.Err.Error() }
func (e *CheckError) Unwrap() error { return e.Err }
