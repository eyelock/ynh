package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/labels"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/namespace"
	"github.com/eyelock/ynh/internal/permission"
	"github.com/eyelock/ynh/internal/resolver"
)

// listEnvelope wraps the array of harnesses with the wire-contract version
// (capabilities) and the ynh release version. Every structured response from
// ls and info follows this envelope shape so consumers can gate behaviour
// without re-parsing the per-command body.
type listEnvelope struct {
	Capabilities string `json:"capabilities"`
	// SchemaVersion is the on-disk format version of ~/.ynh that this
	// binary expects. Distinct from Capabilities (the wire-contract
	// version): consumers gate format-level decisions (e.g. "is migration
	// required before I can trust id?") on schema_version, and gate
	// shape-level decisions (e.g. "does this binary emit field X?") on
	// capabilities. See internal/config.SchemaVersion.
	SchemaVersion int         `json:"schema_version"`
	YnhVersion    string      `json:"ynh_version"`
	Harnesses     []listEntry `json:"harnesses"`
}

// listEntry is the JSON shape for a single harness in the `ynh ls` output.
// Field order drives JSON key order via MarshalIndent.
type listEntry struct {
	// ID is the canonical, host-prefixed harness id —
	// "<host>/<org>/<repo>/<name>" for remote-sourced installs, or
	// "local/<name>" for local/forked/aliased installs. This is the single
	// identity form consumers should pass back to ynh at the CLI boundary
	// for any harness-targeting command (info, remove, update, uninstall).
	//
	// Derived on-read from installed_from.source + name in schema 1; will
	// be stored explicitly in installed.json under schema 2.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Namespace is the URL-derived "<org>/<repo>" for namespaced installs
	// (registry installs, or any install that landed under
	// ~/.ynh/harnesses/<ns>/<name>/). Empty for flat/local installs.
	// Retained for back-compat with schema-1 consumers; new consumers
	// should prefer ID, which is host-prefixed and self-describing.
	Namespace string `json:"namespace,omitempty"`
	// Kind classifies the install: "local-fork" (pointer-shaped, forked
	// from an upstream), "local" (local path, no upstream), "registry",
	// "git", or "-" for pre-migration entries with no recorded source.
	Kind             string `json:"kind"`
	VersionInstalled string `json:"version_installed"`
	VersionAvailable string `json:"version_available,omitempty"`
	Description      string `json:"description,omitempty"`
	DefaultVendor    string `json:"default_vendor"`
	// AutoApprove is the level the harness opens at when run unattended: its
	// declared one, else "all". AutoApproveFrom is "harness" or "default".
	AutoApprove     string `json:"auto_approve"`
	AutoApproveFrom string `json:"auto_approve_from"`
	Path            string `json:"path"`
	RefInstalled    string `json:"ref_installed,omitempty"`
	RefAvailable    string `json:"ref_available,omitempty"`
	// SHAAvailable is the live upstream SHA for the harness source itself
	// (probed via ls-remote against the recorded install ref). Distinct from
	// RefAvailable, which for registry harnesses comes from the registry
	// entry's recorded SHA. Both can be present — answers different
	// questions: "has the source moved?" vs "has the registry entry moved?".
	SHAAvailable  string             `json:"sha_available,omitempty"`
	IsPinned      bool               `json:"is_pinned"`
	InstalledFrom *listInstalledFrom `json:"installed_from,omitempty"`
	Artifacts     listArtifacts      `json:"artifacts"`
	// BrokenReason is non-empty when the harness registration exists but the
	// source could not be loaded (e.g. plugin.json missing, source path gone).
	// Kind is "local-fork-broken" in this case. Absent for healthy entries.
	BrokenReason string         `json:"broken_reason,omitempty"`
	Includes     []listInclude  `json:"includes"`
	DelegatesTo  []listDelegate `json:"delegates_to"`
	// Labels are the harness's own run labels, from its manifest (key to
	// value). Absent when it declares none. Labels from config.json,
	// YNH_LABELS and --label are per run, not the harness's.
	Labels map[string]string `json:"labels,omitempty"`
}

type listInstalledFrom struct {
	SourceType string `json:"source_type"`
	Source     string `json:"source"`
	// Ref is the branch/tag/SHA recorded at install time — the ref this
	// harness actually tracks. Used by --check-updates to probe the same ref
	// ynh update tracks. Empty for pre-migration installs.
	Ref          string          `json:"ref,omitempty"`
	SHA          string          `json:"sha,omitempty"`
	Path         string          `json:"path,omitempty"`
	RegistryName string          `json:"registry_name,omitempty"`
	InstalledAt  string          `json:"installed_at"`
	ForkedFrom   *listForkedFrom `json:"forked_from,omitempty"`
	// Format is "agent-plugin" when the installed content is an Agent
	// Plugins package that ynh derives a harness from at load time.
	Format string `json:"format,omitempty"`
}

// listForkedFrom is the JSON shape of installed_from.forked_from — the
// upstream a local harness was forked from. Populated by `ynh fork`; absent
// otherwise.
type listForkedFrom struct {
	SourceType   string `json:"source_type"`
	Source       string `json:"source"`
	Ref          string `json:"ref,omitempty"`
	SHA          string `json:"sha,omitempty"`
	Path         string `json:"path,omitempty"`
	RegistryName string `json:"registry_name,omitempty"`
	Version      string `json:"version,omitempty"`
}

type listArtifacts struct {
	Skills   int `json:"skills"`
	Agents   int `json:"agents"`
	Rules    int `json:"rules"`
	Commands int `json:"commands"`
}

type listInclude struct {
	Git string `json:"git"`
	// Local is the filesystem path of a `local` include, as declared in the
	// manifest. Git is empty for such an include.
	Local string `json:"local,omitempty"`
	// Ref is the ref this include actually tracks — equal to the manifest
	// pin if non-empty, otherwise the resolved branch name recorded in
	// installed.json (e.g. "main" for an empty manifest ref where the
	// cache resolved to main at clone time). Internal field, not emitted
	// in JSON output. Used by --check-updates to probe the same ref that
	// ynh update tracks, so the two stay consistent across upstream
	// default-branch changes.
	Ref          string   `json:"-"`
	RefInstalled string   `json:"ref_installed,omitempty"`
	RefAvailable string   `json:"ref_available,omitempty"`
	IsPinned     bool     `json:"is_pinned"`
	Path         string   `json:"path,omitempty"`
	Pick         []string `json:"pick,omitempty"`
}

type listDelegate struct {
	Git string `json:"git"`
	// Ref — see listInclude.Ref.
	Ref          string `json:"-"`
	RefInstalled string `json:"ref_installed,omitempty"`
	RefAvailable string `json:"ref_available,omitempty"`
	IsPinned     bool   `json:"is_pinned"`
	Path         string `json:"path,omitempty"`
	// Profile and Focus are the entry's selection of the delegate's own
	// profile or focus, when it names one (at most one of the two).
	Profile string `json:"profile,omitempty"`
	Focus   string `json:"focus,omitempty"`
	// Transport is how the parent reaches the delegate (a2a or native), as
	// resolved; TransportFrom is where it came from: the entry, the harness's
	// default, or the built-in default.
	Transport     string `json:"transport"`
	TransportFrom string `json:"transport_from"`
	// Model and Effort are the model and reasoning effort the delegate opens
	// with when the call names none, and ModelFrom and EffortFrom where each
	// comes from (delegation.FromEntry, FromDelegateDefault or
	// FromVendorDefault; a call's own choice is made per call, so is never
	// here). ynh list knows only the entry's own; ynh info also reads the
	// delegate harness's default, and says nothing of one it cannot read.
	Model     string `json:"model,omitempty"`
	ModelFrom string `json:"model_from,omitempty"`
	// ModelTier is the model tier word (fast, balanced or deep) Model was
	// resolved from, and ModelTableFrom the layer of the model tier table that
	// set its cell (builtin, harness or user). Both absent for a direct value;
	// only ynh info resolves, so ynh list never has them.
	ModelTier      string `json:"model_tier,omitempty"`
	ModelTableFrom string `json:"model_table_from,omitempty"`
	Effort         string `json:"effort,omitempty"`
	EffortFrom     string `json:"effort_from,omitempty"`
	// AutoApprove is the level the entry declares for the delegate's
	// unattended runs; AutoApproveFrom is "entry". Both absent when the entry
	// declares none (the delegate's own level then applies).
	AutoApprove     string `json:"auto_approve,omitempty"`
	AutoApproveFrom string `json:"auto_approve_from,omitempty"`
}

func cmdList(args []string) error {
	return cmdListTo(args, os.Stdout, os.Stderr)
}

func cmdListTo(args []string, stdout, stderr io.Writer) error {
	structured := detectJSONFormat(args)

	format := "text"
	checkUpdates := false
	want := labels.Set{}
	filter := listFilter{labels: want}
	var columnNames []string
	i := 0
	for i < len(args) {
		switch args[i] {
		case "--format":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--format requires a value")
			}
			i++
			format = args[i]
		case "--check-updates":
			checkUpdates = true
		case "--label":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--label requires a value (key:value)")
			}
			i++
			op, err := labels.ParseOp(args[i])
			if err != nil || op.Remove {
				return cliError(stderr, structured, errCodeInvalidInput,
					fmt.Sprintf("--label %q is not key:value", args[i]))
			}
			if err := labels.ValidateKey(op.Key); err != nil {
				return cliError(stderr, structured, errCodeInvalidInput, "--label: "+err.Error())
			}
			// Repeated: every one must match. The same key twice with two
			// values can match nothing.
			if prev, dup := want[op.Key]; dup && prev != op.Value {
				want[op.Key] = "\x00"
			} else {
				want[op.Key] = op.Value
			}
		case "--source", "--includes":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput,
					args[i]+" requires a repository (owner/repo, a URL or a path)")
			}
			flag := args[i]
			i++
			if err := filter.add(flag, args[i]); err != nil {
				return cliError(stderr, structured, errCodeInvalidInput, err.Error())
			}
		case "--columns":
			if i+1 >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--columns requires a value (for example id,vendor,source)")
			}
			i++
			columnNames = append(columnNames, strings.Split(args[i], ",")...)
		default:
			if strings.HasPrefix(args[i], "-") {
				return cliError(stderr, structured, errCodeInvalidInput,
					fmt.Sprintf("unknown flag: %s", args[i]))
			}
			return cliError(stderr, structured, errCodeInvalidInput,
				fmt.Sprintf("unexpected argument: %s", args[i]))
		}
		i++
	}

	cols := listColumns
	if columnNames != nil {
		var err error
		if cols, err = parseListColumns(columnNames); err != nil {
			return cliError(stderr, structured, errCodeInvalidInput, err.Error())
		}
	}

	switch format {
	case "text":
		if checkUpdates {
			return cliError(stderr, structured, errCodeInvalidInput,
				"--check-updates requires --format json")
		}
		return printListText(stdout, filter, cols, terminalWidth(stdout))
	case "json":
		return printListJSON(stdout, checkUpdates, filter)
	default:
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("invalid --format value %q (want text or json)", format))
	}
}

// printListText prints the table. width is the terminal's width, or 0 to
// print every column in full.
func printListText(w io.Writer, filter listFilter, cols []listColumn, width int) error {
	entries, err := harness.ListAll()
	if err != nil {
		return err
	}

	if len(entries) == 0 {
		_, _ = fmt.Fprintln(w, "No harnesses installed.")
		_, _ = fmt.Fprintln(w, "Install one with: ynh install <git-url|path>")
		return nil
	}

	var rows []listRow
	// The ID column carries the canonical id — `local/<name>` or
	// `<host>/<org>/<repo>/<name>` — because that's what every harness-
	// targeting command (info, run, installed, uninstall, update) accepts.
	// Showing the bare name here invited users to copy it and hit "not
	// installed" errors; eradicated in the structured-output overhaul and
	// kept out here.
	for _, e := range entries {
		id := canonicalIDForEntry(e)
		// For pointer-form installs (local harnesses), load via the pointer first
		// so provenance is included. Fall back to LoadDir for tree-form installs.
		p, err := harness.LoadByID(id)
		if err != nil {
			// Not a pointer-form install; try loading as a tree-form install
			p, err = harness.LoadDir(e.Dir)
		}
		if err != nil {
			// A harness that cannot load has no labels, source or includes,
			// so no filter matches it.
			if !filter.active() {
				rows = append(rows, listRow{
					"id":   {text: id},
					"kind": {text: fmt.Sprintf("(error: %v)", err)},
				})
			}
			continue
		}
		if !filter.matches(p) {
			continue
		}

		vendorName := p.DefaultVendor
		if vendorName == "" {
			vendorName = "-"
		}
		lbl := "-"
		if len(p.Labels) > 0 {
			lbl = labels.Encode(p.Labels)
		}
		incItems := includeItems(p.Includes)
		delItems := delegateItems(p.DelegatesTo)
		rows = append(rows, listRow{
			"id":        {text: id},
			"kind":      {text: classifyKind(p.InstalledFrom)},
			"vendor":    {text: vendorName},
			"source":    {text: formatProvenance(p.InstalledFrom)},
			"artifacts": {text: formatArtifactSummaryDir(e.Dir)},
			"includes":  {text: formatIncludes(p.Includes), items: incItems},
			"delegates": {text: formatDelegates(p.DelegatesTo), items: delItems},
			"labels":    {text: lbl},
		})
	}

	if len(rows) == 0 {
		if len(filter.sources) == 0 && len(filter.includes) == 0 && len(filter.labels) > 0 {
			_, _ = fmt.Fprintln(w, "No harnesses carry every label given.")
		} else if filter.active() {
			_, _ = fmt.Fprintln(w, "No harnesses match every filter given.")
		} else {
			_, _ = fmt.Fprintln(w, "No harnesses installed.")
		}
		return nil
	}
	return writeListTable(w, cols, rows, width)
}

func printListJSON(w io.Writer, checkUpdates bool, filter listFilter) error {
	all, err := harness.ListAll()
	if err != nil {
		return err
	}

	entries := make([]listEntry, 0, len(all))
	for _, e := range all {
		// For pointer-form installs (local harnesses), load via the pointer first
		// so provenance is included. Fall back to LoadDir for tree-form installs.
		p, loadErr := harness.LoadByID(canonicalIDForEntry(e))
		if loadErr != nil {
			// Not a pointer-form install; try loading as a tree-form install
			p, loadErr = harness.LoadDir(e.Dir)
		}

		if loadErr != nil {
			// Load failed; check if there's a broken pointer for error details.
			// Surface broken pointer entries with kind "local-fork-broken" and
			// a broken_reason so JSON consumers (for example) can route them to
			// a QUARANTINED group rather than displaying them as empty-field
			// healthy harnesses.
			//
			// Pointer lookup: try schema-1 (name-keyed) then schema-2 (id-keyed)
			// so entries written by both fork generations are covered.
			ptr, _ := harness.LoadPointer(e.Name)
			if ptr == nil {
				ptr, _ = harness.LoadPointerByID(canonicalIDForEntry(e))
			}
			// A harness that cannot load has no labels, so none matches.
			if ptr != nil && !filter.active() {
				id := namespace.CanonicalID(ptr.Source, ptr.Name)
				ns, _ := namespace.SplitID(id)
				entries = append(entries, listEntry{
					ID:           id,
					Name:         ptr.Name,
					Namespace:    ns,
					Kind:         "local-fork-broken",
					Path:         ptr.Source,
					BrokenReason: loadErr.Error(),
					InstalledFrom: &listInstalledFrom{
						SourceType:  ptr.SourceType,
						Source:      ptr.Source,
						InstalledAt: ptr.InstalledAt,
					},
					Includes:    []listInclude{},
					DelegatesTo: []listDelegate{},
				})
			}
			continue
		}
		if !filter.matches(p) {
			continue
		}
		entries = append(entries, withInstalledID(buildListEntry(p), canonicalIDForEntry(e)))
	}

	if checkUpdates {
		fillUpdates(entries, defaultProbe())
	}

	envelope := listEnvelope{
		Capabilities:  config.CapabilitiesVersion,
		SchemaVersion: migration.ReadSchemaVersion(config.HomeDir()),
		YnhVersion:    config.Version,
		Harnesses:     entries,
	}

	data, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding list: %w", err)
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}

func backfillProvenanceFromCache(prov *harness.Provenance) {
	if prov == nil {
		return
	}
	if prov.SHA != "" && prov.Ref != "" {
		return
	}
	switch prov.SourceType {
	case "git", "registry":
		// continue
	default:
		return
	}
	if prov.Source == "" {
		return
	}
	res, ok := resolver.LookupCache(prov.Source, prov.Ref)
	if !ok {
		return
	}
	if prov.SHA == "" {
		prov.SHA = res.SHA
	}
	if prov.Ref == "" {
		prov.Ref = res.ResolvedRef
	}
}

// canonicalIDForHarness returns the canonical id for a loaded harness.
// Derived on-read from the recorded source URL. Under schema 2 the id is
// also stamped into installed.json by the migration routine; this helper
// remains the source of truth for what gets emitted in JSON envelopes
// because the derive logic is uniform across pre- and post-migration
// installs.
func canonicalIDForHarness(p *harness.Harness) string {
	var sourceURL string
	if p.InstalledFrom != nil {
		sourceURL = p.InstalledFrom.Source
	}
	return namespace.CanonicalID(sourceURL, p.Name)
}

// canonicalNamespaceForHarness returns the host-prefixed namespace portion
// of a harness's canonical id — everything before the last "/". Replaces
// the legacy host-stripped namespace ("eyelock/assistants") with the full
// canonical prefix ("github.com/eyelock/assistants" or "local"), so the
// invariant id == namespace + "/" + name holds in schema 2.
func canonicalNamespaceForHarness(p *harness.Harness) string {
	id := canonicalIDForHarness(p)
	ns, _ := namespace.SplitID(id)
	// "local" is an internal sentinel; consumers expect empty for flat
	// (non-namespaced) installs. Keep the canonical id self-describing
	// while preserving the schema-1 promise that `namespace` is empty
	// for local harnesses.
	if ns == "local" {
		return ""
	}
	return ns
}

// canonicalIDForEntry reconstructs the canonical id for a ListAll result.
// Pointer-form entries arrive with empty Namespace and are conventionally
// addressed as "local/<name>" (see topology.go). Tree-form entries carry
// their full namespace (e.g. "github.com/eyelock/assistants").
func canonicalIDForEntry(e harness.ListEntry) string {
	if e.Namespace == "" {
		return "local/" + e.Name
	}
	return e.Namespace + "/" + e.Name
}

// withInstalledID gives entry the id the harness is installed under, and the
// namespace of that id. buildListEntry derives both from the recorded source,
// which is the id a harness installed from that source has; inside an image the
// same harness sits at local/<name> whatever it was built from (ynh #1040), and
// an id a consumer cannot hand back to info, trust show or run is no id.
func withInstalledID(entry listEntry, id string) listEntry {
	// Only a local/<name> install is renamed. Any other id is what the
	// source gives, and a legacy host-stripped layout is not this function's
	// to reshape.
	if !strings.HasPrefix(id, "local/") {
		return entry
	}
	entry.ID = id
	ns, _ := namespace.SplitID(id)
	if ns == "local" {
		ns = ""
	}
	entry.Namespace = ns
	return entry
}

// buildListEntry assembles the structured-output entry for a loaded harness.
// Shared by cmdListTo and cmdInfoTo so the per-harness shape stays uniform
// between the two commands.
func buildListEntry(p *harness.Harness) listEntry {
	// Best-effort backfill of pre-migration provenance from the cache so
	// downstream consumers see a populated installed_from.{sha,ref} without
	// requiring a manual `ynh update`.
	backfillProvenanceFromCache(p.InstalledFrom)

	entry := listEntry{
		ID:               canonicalIDForHarness(p),
		Name:             p.Name,
		Namespace:        canonicalNamespaceForHarness(p),
		Kind:             classifyKind(p.InstalledFrom),
		VersionInstalled: p.Version,
		Description:      p.Description,
		DefaultVendor:    p.DefaultVendor,
		AutoApprove:      string(p.AutoApproveOf()),
		AutoApproveFrom:  string(p.AutoApproveOrigin()),
		Path:             p.Dir,
		Artifacts:        scanArtifactCounts(p.Dir),
		Includes:         buildIncludes(p.Includes),
		DelegatesTo:      buildDelegates(p),
		Labels:           p.Labels,
	}

	if p.InstalledFrom != nil {
		entry.RefInstalled = p.InstalledFrom.SHA
		if entry.RefInstalled == "" {
			entry.RefInstalled = p.InstalledFrom.Ref
		}
		entry.IsPinned = harness.IsPinnedRef(entry.RefInstalled)
		entry.InstalledFrom = &listInstalledFrom{
			SourceType:   p.InstalledFrom.SourceType,
			Source:       p.InstalledFrom.Source,
			Ref:          p.InstalledFrom.Ref,
			SHA:          p.InstalledFrom.SHA,
			Path:         p.InstalledFrom.Path,
			RegistryName: p.InstalledFrom.RegistryName,
			InstalledAt:  p.InstalledFrom.InstalledAt,
			Format:       p.InstalledFrom.Format,
		}
		if p.InstalledFrom.ForkedFrom != nil {
			ff := p.InstalledFrom.ForkedFrom
			entry.InstalledFrom.ForkedFrom = &listForkedFrom{
				SourceType:   ff.SourceType,
				Source:       ff.Source,
				Ref:          ff.Ref,
				SHA:          ff.SHA,
				Path:         ff.Path,
				RegistryName: ff.RegistryName,
				Version:      ff.Version,
			}
		}
	}

	return entry
}

func scanArtifactCounts(dir string) listArtifacts {
	arts, _ := harness.ScanArtifactsDir(dir)
	return listArtifacts{
		Skills:   len(arts.Skills),
		Agents:   len(arts.Agents),
		Rules:    len(arts.Rules),
		Commands: len(arts.Commands),
	}
}

func buildIncludes(includes []harness.Include) []listInclude {
	result := make([]listInclude, 0, len(includes))
	for _, inc := range includes {
		// Prefer the resolved SHA recorded at install/update time. Fall back
		// to the manifest ref so pre-migration installs still report something.
		refInstalled := inc.SHA
		if refInstalled == "" {
			refInstalled = inc.Ref
		}
		// Probe target: prefer the ref recorded in installed.json (the actual
		// tracked branch) over the manifest ref, so default-branch changes
		// upstream don't produce phantom drift against ynh update.
		probeRef := inc.ResolvedRef
		if probeRef == "" {
			probeRef = inc.Ref
		}
		li := listInclude{
			Git:          inc.Git,
			Local:        inc.Local,
			Ref:          probeRef,
			RefInstalled: refInstalled,
			IsPinned:     harness.IsPinnedRef(inc.Ref),
			Path:         inc.Path,
		}
		if len(inc.Pick) > 0 {
			li.Pick = inc.Pick
		}
		result = append(result, li)
	}
	return result
}

func buildDelegates(p *harness.Harness) []listDelegate {
	result := make([]listDelegate, 0, len(p.DelegatesTo))
	for _, del := range p.DelegatesTo {
		refInstalled := del.SHA
		if refInstalled == "" {
			refInstalled = del.Ref
		}
		probeRef := del.ResolvedRef
		if probeRef == "" {
			probeRef = del.Ref
		}
		entryLevel, entryFrom := del.AutoApprove, ""
		if entryLevel != "" {
			entryFrom = string(permission.SourceEntry)
		}
		result = append(result, listDelegate{
			AutoApprove:     entryLevel,
			AutoApproveFrom: entryFrom,
			Git:             del.Git,
			Ref:             probeRef,
			RefInstalled:    refInstalled,
			IsPinned:        harness.IsPinnedRef(del.Ref),
			Path:            del.Path,
			Profile:         del.Profile,
			Focus:           del.Focus,
			Transport:       p.TransportOf(del),
			TransportFrom:   p.TransportOrigin(del),
			Model:           del.Model,
			Effort:          del.Effort,
		})
		last := &result[len(result)-1]
		if del.Model != "" {
			last.ModelFrom = delegation.FromEntry
		}
		if del.Effort != "" {
			last.EffortFrom = delegation.FromEntry
		}
	}
	return result
}

// formatArtifactSummaryDir formats the ARTIFACTS column for ynh ls from an explicit directory.
func formatArtifactSummaryDir(dir string) string {
	arts, _ := harness.ScanArtifactsDir(dir)
	if arts.Total() == 0 {
		return "0"
	}
	var parts []string
	if len(arts.Skills) > 0 {
		parts = append(parts, fmt.Sprintf("%ds", len(arts.Skills)))
	}
	if len(arts.Agents) > 0 {
		parts = append(parts, fmt.Sprintf("%da", len(arts.Agents)))
	}
	if len(arts.Rules) > 0 {
		parts = append(parts, fmt.Sprintf("%dr", len(arts.Rules)))
	}
	if len(arts.Commands) > 0 {
		parts = append(parts, fmt.Sprintf("%dc", len(arts.Commands)))
	}
	return strings.Join(parts, " ")
}

// classifyKind returns the KIND label for ynh ls.
//   - local-fork: a fork registered via pointer (forked_from is set)
//   - local: installed from a local path, no upstream
//   - registry: installed via a registry reference
//   - git: installed from a remote git URL
//   - "-": unknown / pre-migration
func classifyKind(prov *harness.Provenance) string {
	if prov == nil {
		return "-"
	}
	if prov.ForkedFrom != nil {
		return "local-fork"
	}
	if prov.SourceType == "" {
		return "-"
	}
	return prov.SourceType
}

// formatProvenance formats the SOURCE column for ynh ls.
func formatProvenance(prov *harness.Provenance) string {
	if prov == nil {
		return "-"
	}
	short := resolver.ShortGitURL(prov.Source)
	if prov.Path != "" {
		short += "/" + prov.Path
	}
	if prov.RegistryName != "" {
		short += " (" + prov.RegistryName + ")"
	}
	return short
}

// includeItems is each include of the INCLUDES column as it is printed.
func includeItems(includes []harness.Include) []string {
	parts := make([]string, 0, len(includes))
	for _, inc := range includes {
		s := resolver.ShortGitURL(inc.Git)
		if inc.IsLocal() {
			s = inc.Local
		}
		if inc.Path != "" {
			s += "/" + inc.Path
		}
		if inc.Ref != "" && inc.Ref != "main" && inc.Ref != "HEAD" {
			s += "@" + inc.Ref
		}
		if len(inc.Pick) > 0 {
			s += fmt.Sprintf(" [%d]", len(inc.Pick))
		}
		parts = append(parts, s)
	}
	return parts
}

// formatIncludes formats the INCLUDES column for ynh ls: "-" when empty.
func formatIncludes(includes []harness.Include) string {
	if len(includes) == 0 {
		return "-"
	}
	return strings.Join(includeItems(includes), ", ")
}

// delegateItems is each delegate of the DELEGATES TO column as it is printed.
func delegateItems(delegates []harness.Delegate) []string {
	parts := make([]string, 0, len(delegates))
	for _, del := range delegates {
		s := resolver.ShortGitURL(del.Git)
		if del.Path != "" {
			s += "/" + del.Path
		}
		if del.Ref != "" && del.Ref != "main" && del.Ref != "HEAD" {
			s += "@" + del.Ref
		}
		if del.Profile != "" {
			s += " (profile " + del.Profile + ")"
		}
		if del.Focus != "" {
			s += " (focus " + del.Focus + ")"
		}
		parts = append(parts, s)
	}
	return parts
}

// formatDelegates formats the DELEGATES TO column for ynh ls: "-" when empty.
func formatDelegates(delegates []harness.Delegate) string {
	if len(delegates) == 0 {
		return "-"
	}
	return strings.Join(delegateItems(delegates), ", ")
}
