// `ynh install` and the launcher plumbing it writes.

package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/agentplugin"
	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/namespace"
	"github.com/eyelock/ynh/internal/pathutil"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/sources"
	"github.com/eyelock/ynh/internal/warn"
)

func cmdInstall(args []string) error {
	return installHarness(args, false)
}

// installHarness is `ynh install`. asDelegate marks an install made for a
// delegates_to entry, which takes nothing from an existing install
// (delegate_install.go).
func installHarness(args []string, asDelegate bool) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ynh install <git-url|local-path> [--path <subdir>] [--ref <commit|tag|branch>] [--allow-shadow] [--trust]")
	}

	if err := config.EnsureDirs(); err != nil {
		return err
	}

	// Parse --path and --ref flags from args
	var pathFlag, refFlag string
	var allowShadow, trustFlag bool
	var remaining []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--allow-shadow" {
			allowShadow = true
		} else if args[i] == "--trust" {
			trustFlag = true
		} else if args[i] == "--path" && i+1 < len(args) {
			pathFlag = args[i+1]
			i++ // skip value
		} else if args[i] == "--ref" && i+1 < len(args) {
			refFlag = args[i+1]
			i++ // skip value
		} else {
			remaining = append(remaining, args[i])
		}
	}
	if len(remaining) < 1 {
		return fmt.Errorf("usage: ynh install <git-url|local-path> [--path <subdir>] [--ref <commit|tag|branch>] [--allow-shadow] [--trust]")
	}

	source := remaining[0]
	// A credential in the URL is dropped before anything reads it, so none
	// reaches a clone, a record, an id or a message.
	if !isLocalPath(source) {
		source = dropSourceCredentials(source)
	}
	originalSource := source

	// Determine source type using disambiguation rules:
	// 1. Starts with . or /, or is an existing relative path such as
	//    harnesses/x (isLocalPath stats it) → local path
	// 2. Starts with git@ or ssh:// → Git SSH URL
	// 3. Starts with https:// or file:// → Git URL (http://, git:// and other
	//    schemes are refused by resolver.CheckGitURLScheme)
	// 4. Contains @ (not matching 2/3) → registry lookup name@registry-name
	// 5. Contains / → Git URL shorthand when host-qualified; a host-less
	//    shorthand that isn't on disk is reported as a missing local path
	//    (use ./ or a host-qualified form, or git@alias:org/repo.git for an
	//    SSH alias)
	// 6. Plain word → registry search
	var srcDir string

	// Captured from EnsureRepo when the install resolves to a git/registry
	// source. Used to record harness-level provenance into installed.json so
	// --check-updates can detect drift between the installed harness and
	// upstream (symmetric to per-include resolved tracking).
	var harnessSHA, harnessResolvedRef string

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	resolved, err := resolveInstallSource(source, pathFlag, cfg)
	if err != nil {
		return err
	}
	if resolved.gitURL != "" {
		resolved.gitURL = dropSourceCredentials(resolved.gitURL)
		source = resolved.gitURL
		if resolved.path != "" {
			pathFlag = resolved.path
		}
	}
	// --ref overrides any registry-resolved ref. Allowed only when a git
	// fetch will actually happen; noisily refused for local installs to
	// avoid silent confusion.
	if refFlag != "" {
		if resolved.sourceType == "local" || resolved.localPath != "" {
			return fmt.Errorf("--ref is not valid for local-path installs")
		}
		resolved.ref = refFlag
		resolved.sha = "" // user-provided ref takes precedence; don't verify against a stale registry SHA
	}

	if resolved.localPath != "" {
		srcDir = resolved.localPath
	} else if isLocalPath(source) {
		absPath, err := filepath.Abs(source)
		if err != nil {
			return fmt.Errorf("resolving absolute path for %s: %w", source, err)
		}
		srcDir = absPath
	} else {
		// Clone-URL precedence: when resolveInstallSource synthesised a
		// gitURL (registry lookup OR canonical-id normalisation), use that
		// — it's the real repo URL, not the user-typed shape. Fall back
		// to the original source for direct Git URLs (https://, git@).
		cloneURL := source
		if resolved.gitURL != "" {
			cloneURL = resolved.gitURL
		}

		// Check remote source against allow-list
		if err := cfg.CheckSource(cloneURL, ""); err != nil {
			return err
		}

		// --trust needs a full-SHA ref, and that is known without fetching:
		// refuse before the clone, so nothing is fetched or written (ynh #1002).
		if trustFlag {
			if err := checkInstallRefTrust(false, resolved.ref); err != nil {
				return err
			}
		}

		// Resolve from Git via cache. When the source came from a registry
		// entry that pinned a ref, honor it so the on-disk checkout matches
		// what the marketplace declared. If a sha is also declared, verify
		// it against the fetched HEAD.
		// A bare repository (no harness name, no --path) whose root is not a
		// harness is never synthesized from; list what it holds instead. The
		// check runs while the cache lock is held, and a clone this install
		// made is removed there, so a refusal never deletes what a concurrent
		// install of the same URL is using.
		var check func(resolver.RepoResult) error
		if resolved.sourceType == "git" && pathFlag == "" && resolved.nameHint == "" {
			check = func(r resolver.RepoResult) error { return refuseBareRepoRoot(source, r.Path) }
		}
		result, err := resolver.EnsureRepoChecked(cloneURL, resolved.ref, check)
		var ce *resolver.CheckError
		if errors.As(err, &ce) {
			return ce.Err
		}
		if err != nil {
			return fmt.Errorf("resolving %s: %w", cloneURL, err)
		}
		if err := verifyResolvedSHA(result.Path, resolved.sha); err != nil {
			return err
		}
		srcDir = result.Path
		// Capture the resolved harness-source SHA and ref so installed.json
		// can record them. Empty for local installs (set in the local branch).
		harnessSHA = result.SHA
		harnessResolvedRef = result.ResolvedRef
	}

	// Canonical-id installs with a name-hint (e.g.
	// github.com/eyelock/assistants/researcher) don't know where in the
	// cloned repo the harness lives — the trailing "researcher" segment
	// is a name to find, not a path. Discover the matching harness by name
	// and use its directory as the source. The user's explicit --path
	// takes precedence; we only run discovery when --path is absent.
	if pathFlag == "" && resolved.nameHint != "" {
		discovered, derr := sources.Discover(srcDir, 4)
		if derr == nil {
			for _, h := range discovered {
				if h.Name == resolved.nameHint {
					rel, relErr := filepath.Rel(srcDir, h.Path)
					if relErr == nil && rel != "." {
						pathFlag = rel
					}
					break
				}
			}
		}
		if pathFlag == "" {
			// Last resort: see if there's a harness at the repo root with
			// the right name. loadOrSynthesizeHarness below handles that
			// implicitly, but only when the manifest's name matches the
			// hint. If discovery didn't find anything and the root manifest
			// (if any) doesn't match, error out with a clear hint instead
			// of silently installing a different harness.
			// A root manifest ynh no longer reads gets the fix, not a
			// "no harness named" that hides it.
			if err := migration.LegacyHarnessManifest(srcDir); err != nil {
				return err
			}
			rootMatches := false
			if plugin.IsPluginDir(srcDir) {
				if hj, perr := plugin.LoadPluginJSON(srcDir); perr == nil && hj != nil && hj.Name == resolved.nameHint {
					rootMatches = true
				}
			}
			if !rootMatches && agentplugin.IsPluginRoot(srcDir) {
				if m, _, perr := agentplugin.ReadManifest(srcDir); perr == nil && m.Name == resolved.nameHint {
					rootMatches = true
				}
			}
			if !rootMatches {
				return fmt.Errorf(
					"no harness named %q found in %s; the canonical id ends in %q but the cloned repo has no matching manifest. "+
						"Pass --path <subdir> if the harness lives at a non-default location",
					resolved.nameHint, source, resolved.nameHint)
			}
		}
	}

	// Scope to subdirectory if --path was specified
	if pathFlag != "" {
		if resolved.sourceType == "git" || resolved.sourceType == "registry" {
			dir, err := fetchedSubdir(srcDir, pathFlag)
			if err != nil {
				return err
			}
			srcDir = dir
		} else {
			// The user's own folder: a link in it is theirs to follow.
			if err := pathutil.CheckSubpath(pathFlag); err != nil {
				return fmt.Errorf("invalid --path: %w", err)
			}
			srcDir = filepath.Join(srcDir, pathFlag)
			if _, err := os.Stat(srcDir); os.IsNotExist(err) {
				return fmt.Errorf("path %q not found in source", pathFlag)
			}
		}
	}

	// Load harness: try plugin format first, then bare AGENTS.md directory
	p, err := loadOrSynthesizeHarness(srcDir)
	if err != nil {
		return err
	}
	// A derived harness reports what its package's loader had to skip or
	// ignore, once, here, rather than on every later load.
	for _, d := range p.Diagnostics {
		fmt.Printf("  note: %s\n", d)
	}

	// Refused before anything is removed or written: a fetched harness may
	// not name a directory on this machine.
	if err := checkFetchedSources(p); err != nil {
		return err
	}

	// --trust records the acceptance as well as installing, so it refuses, with
	// nothing written, unless what runs is pinned: a git or registry install at
	// a full SHA, and every remote include that brings commands at one too
	// (decisions 4b and 4c).
	if trustFlag {
		isLocalInstall := resolved.sourceType == "local" || resolved.sourceType == "source"
		if err := checkInstallTrust(p, cfg, isLocalInstall, resolved.ref); err != nil {
			return err
		}
	}

	// Refused here, before anything is removed or written, as the transport
	// check below is. Only install and `ynd validate` refuse: an install made
	// by an earlier ynh still loads.
	if issues := plugin.ToolFilterIssues(p.ToolsDeny, p.MCPServers, p.Profiles); len(issues) > 0 {
		return fmt.Errorf("invalid tool filter: %s", strings.Join(issues, "; "))
	}

	// A delegate set to transport: native needs a vendor with subagents; the
	// vendor checked is the one a plain run would use. This runs before
	// anything is removed or written, so a refused install leaves an existing
	// install exactly as it was and a fresh one not installed.
	installVendor := p.DefaultVendor
	if installVendor == "" {
		installVendor = cfg.DefaultVendor
	}
	if err := p.CheckDelegateTransports(installVendor); err != nil {
		return err
	}

	// Reserved name: "ynh" can be installed but gets no launcher script
	// (it would overwrite the ynh binary in ~/.ynh/bin/).
	// Users invoke it with: ynh run ynh
	reservedName := p.Name == "ynh"

	// A launcher goes into ~/.ynh/bin, which the getting-started guide puts first on PATH, so a
	// harness named like a command already there would silently replace that command in every
	// shell. Refuse unless --allow-shadow says that is meant.
	if !reservedName && !allowShadow {
		if shadowed := findShadowedCommand(p.Name, config.BinDir()); shadowed != "" {
			return fmt.Errorf("harness %q would shadow the command %s on your PATH: its launcher in %s would replace it in any shell that puts that directory first; rename the harness, or pass --allow-shadow to install it anyway", p.Name, shadowed, config.BinDir())
		}
	}

	// Install dir: schema 2 — id-keyed flat layout under HarnessesDir.
	// The canonical id is derived from the recorded source URL plus the
	// harness name. Source URL precedence:
	//  1. Registry-resolved gitURL (registry installs)
	//  2. The original `source` arg if it's a remote URL (direct git installs)
	//  3. Empty (local installs → "local/<name>")
	sourceForID := resolved.gitURL
	if sourceForID == "" && resolved.sourceType == "git" {
		sourceForID = source
	}
	canonID := namespace.CanonicalID(sourceForID, p.Name)
	installDir := harness.InstalledDirByID(canonID)

	// Topology branch (see internal/harness/topology.go). Pointer-form
	// installs (local path, sources: lookup) leave content in the user's
	// source tree — no copy. Tree-form installs (git, registry) copy
	// content into installDir as before.
	isLocal := resolved.sourceType == "local" || resolved.sourceType == "source"

	// Write install provenance to .agents/harness/installed.json (separate from plugin.json)
	// For canonical-id installs (e.g. `ynh install github.com/org/repo/name`),
	// resolved.gitURL holds the synthesized clone URL — record THAT as the
	// provenance source, not the canonical id, so re-cloning works.
	provSource := source
	if resolved.gitURL != "" {
		provSource = resolved.gitURL
	}
	if resolved.sourceType == "local" {
		// Resolve to absolute path so the pointer record stays valid
		// regardless of the cwd of the consumer (CLI, daemon, embedding
		// host) that later loads it. Relative paths persisted here
		// silently break with a misleading "manifest not found" error.
		absSource, absErr := filepath.Abs(originalSource)
		if absErr != nil {
			return fmt.Errorf("resolving absolute path for %s: %w", originalSource, absErr)
		}
		provSource = absSource
	} else if resolved.localPath != "" {
		provSource = resolved.localPath
	}

	// Carry forward forked_from when installing from a previously forked
	// local directory. Two sources to check:
	//  - Schema-3+: an existing pointer at this canonical id (ynh fork
	//    writes forked_from onto the pointer, nothing into the source tree).
	//  - Pre-schema-3: a leftover <srcDir>/.agents/harness/installed.json
	//    written by an older ynh fork — the schema-3 migration absorbs
	//    these but a freshly-built source tree may still have one.
	var forkedFrom *plugin.ForkedFromJSON
	if existing, loadErr := harness.LoadPointerByID(canonID); loadErr == nil && existing != nil && existing.ForkedFrom != nil {
		forkedFrom = existing.ForkedFrom
	}
	if forkedFrom == nil {
		if srcIns, loadErr := plugin.LoadInstalledJSON(srcDir); loadErr == nil && srcIns.ForkedFrom != nil {
			forkedFrom = srcIns.ForkedFrom
		}
	}

	ins := &plugin.InstalledJSON{
		SourceType:   resolved.sourceType,
		Source:       provSource,
		Ref:          harnessResolvedRef,
		SHA:          harnessSHA,
		Path:         pathFlag,
		Namespace:    resolved.namespace,
		RegistryName: resolved.registryName,
		InstalledAt:  time.Now().UTC().Format(time.RFC3339),
		ForkedFrom:   forkedFrom,
		Format:       p.Format,
	}

	// Pre-fetch includes and delegates so ynh run works offline.
	// Capture each resolved SHA into ins.Resolved so floating-ref entries
	// have a recorded commit for later update detection.
	includes := declaredIncludes(p)
	if len(includes) > 0 || len(p.DelegatesTo) > 0 {
		fmt.Printf("Fetching %d include(s) and %d delegate(s)...\n", len(includes), len(p.DelegatesTo))
	}
	// Profile includes are fetched too, so the sensor check below can read
	// them: an include left out of the cache would be skipped and its
	// collision found only at `ynh run --profile`.
	fetchInclude := func(inc harness.Include) error {
		// Local-path includes are resolved on-demand from the harness dir
		// at run time, so there is nothing to pre-fetch. One outside the
		// harness is still a source the allow-list governs.
		if inc.IsLocal() {
			if err := resolver.CheckLocalInclude(cfg, inc, p.Dir); err != nil {
				return err
			}
			fmt.Printf("  Local  %s\n", inc.Local)
			return nil
		}
		// Every git source is governed, a local path included, so install
		// refuses exactly what ynh run would refuse.
		if err := cfg.CheckSource(inc.Git, p.Dir); err != nil {
			return fmt.Errorf("include %q: %w", inc.Git, err)
		}
		// A relative source resolves against the harness, as the check
		// above did, not against wherever ynh install was run from.
		gitURL, _ := resolver.GitSourceRoot(inc.GitSource, p.Dir)
		fetch := resolver.EnsureRepo
		if resolver.IsOwnRepoSource(inc.GitSource, p.Dir) {
			fetch = resolver.RefreshOwnRepo
		}
		res, err := fetch(gitURL, inc.Ref)
		if err != nil {
			return fmt.Errorf("fetching include %s: %w", inc.Git, err)
		}
		ins.Resolved = append(ins.Resolved, plugin.ResolvedSourceJSON{
			Git:  inc.Git,
			Ref:  res.ResolvedRef,
			Path: inc.Path,
			SHA:  res.SHA,
		})
		fmt.Printf("  Fetched %s\n", resolver.ShortGitURL(gitURL))
		return nil
	}
	for _, d := range includes {
		if err := fetchInclude(d.inc); err != nil {
			if d.profile != "" {
				return fmt.Errorf("profile %s: %w", d.profile, err)
			}
			return err
		}
	}
	if err := checkIncludeSensors(p); err != nil {
		return err
	}
	for _, del := range p.DelegatesTo {
		if err := cfg.CheckSource(del.Git, p.Dir); err != nil {
			return fmt.Errorf("delegate %q: %w", del.Git, err)
		}
		gitURL, _ := resolver.GitSourceRoot(del.GitSource, p.Dir)
		res, err := resolver.EnsureRepo(gitURL, del.Ref)
		if err != nil {
			return fmt.Errorf("fetching delegate %s: %w", del.Git, err)
		}
		ins.Resolved = append(ins.Resolved, plugin.ResolvedSourceJSON{
			Git:  del.Git,
			Ref:  res.ResolvedRef,
			Path: del.Path,
			SHA:  res.SHA,
		})
		fmt.Printf("  Fetched %s\n", resolver.ShortGitURL(gitURL))
	}
	// Delegates of delegates run too, so they are fetched now, and `ynh
	// trust` can show their servers before the first run.
	nested, err := fetchNestedDelegates(p, cfg)
	if err != nil {
		return fmt.Errorf("fetching nested delegates: %w", err)
	}
	for _, n := range nested {
		ins.Resolved = append(ins.Resolved, n)
		fmt.Printf("  Fetched nested delegate %s\n", resolver.ShortGitURL(n.Git))
	}

	if asDelegate {
		if err := refuseReplacement(canonID, ins); err != nil {
			return err
		}
	}

	// Everything that can refuse the install has run, so only now is an
	// existing install touched.
	absSrc, srcErr := filepath.Abs(srcDir)
	absInstall, instErr := filepath.Abs(installDir)
	alreadyInstalled := srcErr == nil && instErr == nil && absSrc == absInstall
	replaced := false
	switch {
	case isLocal:
		// Pre-schema-3 binaries left a copy dir at installDir for the
		// same canonical id; remove it so reads land on the source tree.
		// Skip when the user pointed install at the install dir itself
		// (rare but possible, e.g. browsing an already-installed copy)
		// since removing it would delete the source we're about to use.
		if srcErr == nil && instErr == nil && !alreadyInstalled {
			if err := os.RemoveAll(installDir); err != nil {
				return fmt.Errorf("cleaning stale install copy: %w", err)
			}
		}
	case !alreadyInstalled && refuseToReplace(config.HarnessesDir(), installDir) == "":
		// A reinstall: the new copy is built beside the old and swapped in,
		// with its record, so a failed copy leaves the old one working.
		if err := replaceInstalledCopy(installDir, srcDir, ins); err != nil {
			return err
		}
		replaced = true
	default:
		// If source == install dir, the content is already in place.
		if !alreadyInstalled {
			if err := os.RemoveAll(installDir); err != nil {
				return fmt.Errorf("cleaning install dir: %w", err)
			}
			if err := os.MkdirAll(installDir, 0o755); err != nil {
				return fmt.Errorf("creating install directory: %w", err)
			}
			if err := assembler.CopyInstall(srcDir, installDir); err != nil {
				_ = os.RemoveAll(installDir)
				return fmt.Errorf("copying harness to install directory: %w", err)
			}
		}
		if _, err := migration.FormatChain().Run(installDir); err != nil {
			return fmt.Errorf("migrating installed harness format: %w", err)
		}
	}

	if isLocal {
		// Pointer-form: the install record lives in PointersDir, never in
		// the user's source tree — the source stays free of ynh metadata.
		// Drop any stale id-keyed pointer from a prior install of the same
		// canonical id pointing at a different path.
		if err := harness.RemovePointerByID(canonID); err != nil {
			return fmt.Errorf("removing stale pointer: %w", err)
		}
		ptr := &harness.Pointer{
			ID:            canonID,
			Name:          p.Name,
			InstalledJSON: *ins,
		}
		if err := harness.SavePointerByID(ptr); err != nil {
			return fmt.Errorf("saving pointer: %w", err)
		}
	} else if !replaced {
		if err := plugin.SaveInstalledJSON(installDir, ins); err != nil {
			return fmt.Errorf("saving provenance: %w", err)
		}
	}

	// Generate launcher script (skip for reserved names that conflict with the binary)
	keepLauncher := asDelegate && !reservedName && launcherTaken(p.Name, canonID)
	if !reservedName && !keepLauncher {
		if err := generateLauncher(p.Name, canonID); err != nil {
			return err
		}
	}

	// Stamp the home as schema 2 if absent. Fresh installs always produce
	// canonical-id layout, so the auto-migration gate has nothing to do
	// and shouldn't re-walk the install dir on the next command.
	if migration.ReadSchemaVersion(config.HomeDir()) < migration.CurrentSchemaVersion {
		if err := migration.WriteSchemaVersion(config.HomeDir(), migration.CurrentSchemaVersion); err != nil {
			return fmt.Errorf("stamping schema version: %w", err)
		}
	}

	fmt.Printf("Installed harness %q\n", p.Name)
	locationDir := installDir
	if isLocal {
		// Pointer-form: report the user's source tree, which is where
		// edits and ynh run both land.
		locationDir = srcDir
	}
	fmt.Printf("  Location: %s\n", locationDir)
	if reservedName {
		fmt.Printf("  Launcher: (skipped — conflicts with ynh binary, use \"ynh run %s\")\n", p.Name)
	} else if keepLauncher {
		fmt.Printf("  Launcher: (skipped — %s/%s already runs something else, use \"ynh run %s\")\n", config.BinDir(), p.Name, canonID)
	} else {
		fmt.Printf("  Launcher: %s/%s\n", config.BinDir(), p.Name)
	}

	if p.DefaultVendor != "" {
		fmt.Printf("  Vendor:   %s\n", p.DefaultVendor)
	}

	if trustFlag {
		if err := acceptInstalled(canonID, os.Stdout); err != nil {
			return fmt.Errorf("installed %q, but --trust could not record its acceptance: %w", p.Name, err)
		}
	}

	return nil
}

// declaredInclude is one include a manifest names; profile is empty for a
// top-level one.
type declaredInclude struct {
	inc     harness.Include
	profile string
}

// declaredIncludes lists the includes install and update fetch and record:
// the top level's, then each profile's in name order. The same git, ref and
// path reached twice is listed once, at its first place.
func declaredIncludes(p *harness.Harness) []declaredInclude {
	var all []declaredInclude
	seen := map[harness.GitSource]bool{}
	add := func(inc harness.Include, profile string) {
		if !inc.IsLocal() {
			if seen[inc.GitSource] {
				return
			}
			seen[inc.GitSource] = true
		}
		all = append(all, declaredInclude{inc: inc, profile: profile})
	}
	for _, inc := range p.Includes {
		add(inc, "")
	}
	for _, name := range slices.Sorted(maps.Keys(p.Profiles)) {
		for _, inc := range p.Profiles[name].Includes {
			add(harness.Include{GitSource: harness.GitSource{
				Git: inc.Git, Local: inc.Local, Ref: inc.Ref, Path: inc.Path,
			}}, name)
		}
	}
	return all
}

// bareNameSurvivors returns the canonical ids of installed harnesses that
// still claim bareName after an uninstall. Runs post-removal, so the removed
// install is already absent from ListAll; uninstalledIDs additionally drops
// stale duplicate registrations of the just-removed canonical id (e.g. an
// unmigrated schema-1 flat tree shadowing the schema-2 dir that was removed).
// Results keep ListAll order (namespace, then name) so callers that pick one
// get a deterministic choice.
func bareNameSurvivors(bareName string, uninstalledIDs map[string]bool) ([]string, error) {
	entries, err := harness.ListAll()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.Name != bareName {
			continue
		}
		if id := canonicalIDForEntry(e); !uninstalledIDs[id] {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// findShadowedCommand returns the path of an executable called name in a PATH directory other
// than binDir (ynh's own launcher directory), or "" when the name shadows nothing.
func findShadowedCommand(name, binDir string) string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || filepath.Clean(dir) == filepath.Clean(binDir) {
			continue
		}
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			return candidate
		}
	}
	return ""
}

// repointLauncher keeps the bare-name launcher usable for the installs that
// still claim the name after an uninstall. If the launcher already targets
// one of the survivors it is left untouched; otherwise it is regenerated for
// the first survivor. Returns a user-facing note for the uninstall summary,
// or "" when there is nothing to report (reserved names never get a
// launcher — see cmdInstall).
func repointLauncher(bareName string, survivors []string) string {
	if bareName == "ynh" {
		return ""
	}
	launcherPath := filepath.Join(config.BinDir(), bareName)
	if body, err := os.ReadFile(launcherPath); err == nil {
		for _, id := range survivors {
			if strings.Contains(string(body), fmt.Sprintf("ynh run %q", id)) {
				return fmt.Sprintf("Launcher kept: targets surviving install %s", id)
			}
		}
	}
	if err := generateLauncher(bareName, survivors[0]); err != nil {
		// No Fix: the cause is the filesystem error, and no ynh command regenerates a launcher alone.
		warn.Print(os.Stderr, warn.Warning{Message: fmt.Sprintf("could not regenerate launcher for %s: %v", survivors[0], err)})
		return ""
	}
	return fmt.Sprintf("Launcher repointed to surviving install %s", survivors[0])
}

// repointLegacyRunAlias keeps the legacy bare-name run path (run/<name>,
// a symlink to an id-keyed run dir — see updateLegacyRunAlias) coherent
// after an uninstall with survivors. An alias targeting a removed install's
// run dir is repointed to the sole survivor, or removed when several
// survivors make the bare name ambiguous. A real directory (stale
// pre-re-key assembly) or an alias already targeting a survivor is left
// alone. Best-effort: failures leave a dangling alias, which run repairs.
func repointLegacyRunAlias(bareName string, uninstalledIDs map[string]bool, survivors []string) {
	alias := filepath.Join(config.RunDir(), bareName)
	target, err := os.Readlink(alias)
	if err != nil {
		return // no alias (or a real dir) — nothing to repoint
	}
	removed := false
	for id := range uninstalledIDs {
		if target == namespace.IDToFSName(id) {
			removed = true
			break
		}
	}
	if !removed {
		return
	}
	_ = os.Remove(alias)
	if len(survivors) == 1 {
		_ = os.Symlink(namespace.IDToFSName(survivors[0]), alias)
	}
}

// harnessHasRemoteSource reports whether the harness was installed from a
// git or registry source we can re-pull. Local installs and forks are
// excluded — those have no upstream to track.
func harnessHasRemoteSource(p *harness.Harness) bool {
	if p.InstalledFrom == nil {
		return false
	}
	if p.InstalledFrom.ForkedFrom != nil {
		return false
	}
	switch p.InstalledFrom.SourceType {
	case "git", "registry":
		return p.InstalledFrom.Source != ""
	}
	return false
}

// hashString returns a stable hash of s for use in directory names.
func hashString(s string) uint64 {
	var h uint64 = 14695981039346656037 // FNV-1a offset basis
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211 // FNV-1a prime
	}
	return h
}

// checkFetchedSources holds every source p's manifest names, its profiles'
// included, to resolver.CheckFetchedSource.
func checkFetchedSources(p *harness.Harness) error {
	for _, gs := range manifestSources(p) {
		if err := resolver.CheckFetchedSource(gs, p.Dir); err != nil {
			return err
		}
	}
	return nil
}

// manifestSources lists every source p's manifest names, its profiles'
// included.
func manifestSources(p *harness.Harness) []harness.GitSource {
	var sources []harness.GitSource
	for _, inc := range p.Includes {
		sources = append(sources, inc.GitSource)
	}
	for _, del := range p.DelegatesTo {
		sources = append(sources, del.GitSource)
	}
	for _, name := range slices.Sorted(maps.Keys(p.Profiles)) {
		for _, inc := range p.Profiles[name].Includes {
			sources = append(sources, harness.GitSource{Git: inc.Git, Local: inc.Local})
		}
	}
	return sources
}

// generateLauncher writes the per-harness launcher at ~/.ynh/bin/<name>.
// The launcher delegates to `ynh run <canonical-id>` rather than the bare
// name — schema 2 rejects bare names at the resolver, so the launcher must
// pass the same canonical id form a CLI user would type.
func generateLauncher(name, canonicalID string) error {
	binDir := config.BinDir()
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}

	// Filename stays the bare name so users invoke the harness as
	// `~/.ynh/bin/<name>` (and bare on PATH). Only the embedded `ynh run`
	// arg is the canonical id.
	launcherPath := filepath.Join(binDir, name)
	script := fmt.Sprintf(`#!/bin/bash
# Generated by ynh - do not edit
exec ynh run %q "$@"
`, canonicalID)

	if err := os.WriteFile(launcherPath, []byte(script), 0o755); err != nil {
		return err
	}

	return nil
}

// checkIncludeSensors refuses at install what would make the harness
// unavailable at run: a sensor declared by two includes, at the top level or
// in any profile, including one that reaches the same git and path at another
// ref. Every include, profile ones too, is fetched before this runs, so each
// is read; one still missing from the cache is skipped, as it cannot be read.
func checkIncludeSensors(p *harness.Harness) error {
	check := func(label string, h *harness.Harness) error {
		c := *h
		if _, err := resolver.WithIncludedSensors(&c); err != nil && errors.Is(err, resolver.ErrSensorCollision) {
			return fmt.Errorf("%s: %w", label, err)
		}
		return nil
	}
	if err := check("the harness", p); err != nil {
		return err
	}
	names := make([]string, 0, len(p.Profiles))
	for n := range p.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		rp, err := harness.ResolveProfile(p, n)
		if err != nil {
			continue
		}
		if err := check("profile "+n, rp); err != nil {
			return err
		}
	}
	return nil
}
