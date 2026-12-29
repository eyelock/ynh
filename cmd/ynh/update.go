// `ynh update` — refresh the cached Git repositories a harness resolves from.

package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/pathutil"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/warn"
)

func cmdUpdate(args []string) error {
	args, trustFlag := takeTrustFlag(args)
	if len(args) < 1 {
		return fmt.Errorf("usage: ynh update <harness-name> [--trust]")
	}
	if trustFlag {
		// --trust accepts the harness as it is after the update, so it refuses,
		// before anything is fetched, one that is not pinned to full SHAs.
		if gateRef(args[0]) == "" {
			return fmt.Errorf("--trust is for an installed harness id, not a path")
		}
		p, err := harness.LoadQualified(args[0])
		if err != nil {
			return err
		}
		bad, err := pinProblems(p)
		if err != nil {
			return err
		}
		if len(bad) > 0 {
			return refuseUnpinned(args[0], "--trust", bad)
		}
	}
	// The sources are walked more than once below; each is fetched once.
	defer resolver.FetchEachRemoteOnce()()
	if err := updateHarness(args, trustFlag); err != nil {
		return err
	}
	if trustFlag {
		return acceptAfterChange(args[0], viaUpdateTrust, os.Stdout)
	}
	return nil
}

// updateHarness refreshes the harness; quiet leaves out the "no longer
// trusted" note, for --trust, which accepts it again straight after.
func updateHarness(args []string, quiet bool) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ynh update <harness-name>")
	}

	name := args[0]

	p, err := harness.LoadQualified(name)
	// An update can move what the harness executes; if it was accepted and now
	// differs, it is refused until accepted again, and the update says so.
	before := trustStateOf(name)
	replaced := false
	if err != nil {
		if p, err = replaceUnloadable(name, err); err != nil {
			return err
		}
		// Its state could not be read before; an acceptance on record that no
		// longer covers it is worth the same note.
		before = trustAccepted
		replaced = true
	}

	if p.InstalledFrom != nil && p.InstalledFrom.ForkedFrom != nil {
		return fmt.Errorf("harness %q is a fork — ynh update cannot pull upstream changes for a fork\n"+
			"  To update includes within the fork, edit .agents/harness/plugin.json directly\n"+
			"  To incorporate upstream changes, fork again from the re-installed original", name)
	}

	// A harness is updateable if it has a remote source (git/registry) OR
	// any remote includes/delegates. Pointer-form installs (local source
	// or sources: entry) have no upstream to fetch for the harness body
	// itself — the user's source tree is authoritative; edits are live to
	// ynh run without any sync step. Any remote includes/delegates the
	// harness references still get refreshed below.
	hasHarnessSource := harnessHasRemoteSource(p)
	isLocalBody := p.InstalledFrom != nil && (p.InstalledFrom.SourceType == "local" || p.InstalledFrom.SourceType == "source")
	if len(declaredIncludes(p)) == 0 && len(p.DelegatesTo) == 0 && !hasHarnessSource {
		if isLocalBody {
			fmt.Printf("Harness %q is local — edits at %s are live; nothing to fetch.\n", name, p.Dir)
		} else {
			fmt.Printf("Harness %q has no Git sources to update.\n", name)
		}
		return nil
	}
	if isLocalBody {
		fmt.Printf("Harness %q is local at %s — refreshing remote includes/delegates only.\n", name, p.Dir)
	}

	// Load config for remote source checking
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	checked := 0
	updated := 0
	// Re-pull the harness source itself first so any newly-added includes
	// or delegates upstream are visible to the include walk below.
	var harnessSHA, harnessResolvedRef string
	if hasHarnessSource {
		gitURL := p.InstalledFrom.Source
		if err := cfg.CheckSource(gitURL, ""); err != nil {
			return fmt.Errorf("harness source %q: %w", gitURL, err)
		}
		fmt.Printf("Checking harness source %s...\n", gitURL)
		ref := p.InstalledFrom.Ref
		result, err := resolver.EnsureRepo(gitURL, ref)
		// A source that is refused fails the update; one that could not be
		// fetched is only a warning.
		if errors.Is(err, pathutil.ErrLinkLeaves) {
			return fmt.Errorf("updating %q, so the installed copy is unchanged: %w", name, err)
		}
		if err != nil {
			warn.Print(os.Stderr, fetchWarning(name, err.Error()))
		} else {
			checked++
			harnessSHA = result.SHA
			harnessResolvedRef = result.ResolvedRef
			shaAdvanced := harnessSHA != "" && p.InstalledFrom != nil && harnessSHA != p.InstalledFrom.SHA
			// The cache can already be at a commit this install is not, when
			// another harness from the same repository fetched it first.
			if result.Changed || shaAdvanced {
				updated++
				// Replace the installed harness directory with the new content:
				// the whole repository, or the --path recorded at install. A
				// source that cannot be installed leaves the old copy and its
				// record, and fails the update.
				unchanged := func(err error) error {
					return fmt.Errorf("updating %q, so the installed copy is unchanged: %w", name, err)
				}
				newSrcDir := result.Path
				if p.InstalledFrom.Path != "" {
					if newSrcDir, err = fetchedSubdir(result.Path, p.InstalledFrom.Path); err != nil {
						return unchanged(err)
					}
				}
				ins, err := harness.LoadInstalledRecord(name, p)
				if err != nil {
					return fmt.Errorf("reading install record: %w", err)
				}
				if ins == nil {
					return fmt.Errorf("harness %q has no install record", name)
				}
				recordFetched(ins, harnessSHA, harnessResolvedRef)
				// A repository root with no manifest is not a harness, as
				// install holds, unless this install was made from one.
				fallback := synthesizedName(p.Name)
				if p.InstalledFrom.Path == "" && fallback == "" {
					if _, err := migration.FormatChain().Run(newSrcDir); err != nil {
						return unchanged(err)
					}
					if !harness.IsHarnessDir(newSrcDir) {
						return unchanged(fmt.Errorf("its source no longer has a harness manifest: run 'ynh uninstall %s', then 'ynh install'", name))
					}
				}
				// Loading first also gives a source with no manifest one.
				fresh, err := loadOrSynthesizeHarnessAs(newSrcDir, fallback)
				if err != nil {
					return unchanged(fmt.Errorf("the new source does not load: %w", err))
				}
				if fresh.Name != p.Name {
					return unchanged(renamedError(name, fresh.Name))
				}
				if err := checkFetchedSources(fresh); err != nil {
					return unchanged(err)
				}
				if err := replaceInstalledCopy(p.Dir, newSrcDir, ins); err != nil {
					return fmt.Errorf("updating %q: %w", name, err)
				}
				// Reload after content refresh so include/delegate slices
				// reflect any newly-added entries from upstream.
				if reloaded, reloadErr := harness.LoadDir(p.Dir); reloadErr == nil {
					p = reloaded
				}
				fmt.Printf("  Updated.\n")
			} else if replaced {
				// The installed copy was just replaced; count it as updated so
				// callers know ref_installed changed.
				updated++
				fmt.Printf("  Updated.\n")
			} else {
				fmt.Printf("  Already up to date.\n")
			}
		}
	}
	// What upstream declares now, profiles included.
	if err := checkFetchedSources(p); err != nil {
		return err
	}
	resolvedSources := make([]plugin.ResolvedSourceJSON, 0, len(p.Includes)+len(p.DelegatesTo))
	// Each include is compared with what the record held before this update,
	// under the ref it tracks now.
	var recorded []plugin.ResolvedSourceJSON
	if ins, loadErr := harness.LoadInstalledRecord(name, p); loadErr == nil && ins != nil {
		recorded = ins.Resolved
	}
	for _, d := range declaredIncludes(p) {
		inc := d.inc
		// Local-path includes have no cache entry to refresh.
		if inc.IsLocal() {
			continue
		}
		// Nor does a folder of the installed copy, updated with the harness.
		if _, ok := resolver.InstalledFolder(inc.GitSource, p.Dir); ok {
			continue
		}
		if err := cfg.CheckSource(inc.Git, p.Dir); err != nil {
			return fmt.Errorf("include %q: %w", inc.Git, err)
		}
		fmt.Printf("Checking %s...\n", inc.Git)
		result, err := resolver.EnsureRepo(delegateRepoURL(inc.GitSource, p.Dir), inc.Ref)
		if err != nil {
			warn.Print(os.Stderr, fetchWarning(name, err.Error()))
			continue
		}
		checked++
		resolvedSources = append(resolvedSources, plugin.ResolvedSourceJSON{
			Git:  inc.Git,
			Ref:  result.ResolvedRef,
			Path: inc.Path,
			SHA:  result.SHA,
		})
		if result.Changed || result.SHA != recordedSHA(recorded, inc.Git, result.ResolvedRef, inc.Path) {
			updated++
			fmt.Printf("  Updated.\n")
		} else {
			fmt.Printf("  Already up to date.\n")
		}
	}
	for _, del := range p.DelegatesTo {
		if _, ok := resolver.InstalledFolder(del.GitSource, p.Dir); ok {
			continue
		}
		if err := cfg.CheckSource(del.Git, p.Dir); err != nil {
			return fmt.Errorf("delegate %q: %w", del.Git, err)
		}
		fmt.Printf("Checking delegate %s...\n", del.Git)
		result, err := resolver.EnsureRepo(delegateRepoURL(del.GitSource, p.Dir), del.Ref)
		if err != nil {
			warn.Print(os.Stderr, fetchWarning(name, err.Error()))
			continue
		}
		checked++
		resolvedSources = append(resolvedSources, plugin.ResolvedSourceJSON{
			Git:  del.Git,
			Ref:  result.ResolvedRef,
			Path: del.Path,
			SHA:  result.SHA,
		})
		if result.Changed || result.SHA != del.SHA {
			updated++
			fmt.Printf("  Updated.\n")
		} else {
			fmt.Printf("  Already up to date.\n")
		}
	}
	// An include's own remote includes are read from the cache by the trust
	// gate at any depth, so fetch the whole include graph, not only the top
	// level fetched above (ynh #1214), those a profile adds at any depth too
	// (ynh #1489).
	if len(declaredIncludes(p)) > 0 {
		if err := resolver.FetchEveryProfile(p, cfg); err != nil {
			warn.Print(os.Stderr, fetchWarning(name, fmt.Sprintf("fetching nested includes: %v", err)))
		}
	}
	// Delegates of delegates run too: refresh them with the rest.
	nested, nerr := fetchNestedDelegates(p, cfg)
	if nerr != nil {
		if isNestedRefusal(nerr) {
			return fmt.Errorf("nested delegate: %w", nerr)
		}
		warn.Print(os.Stderr, fetchWarning(name, fmt.Sprintf("nested delegates: %v", nerr)))
	}
	if err := fetchDelegateProfileIncludes(p, cfg); err != nil {
		warn.Print(os.Stderr, fetchWarning(name, fmt.Sprintf("fetching delegates' profile includes: %v", err)))
	}
	for _, n := range nested {
		checked++
		resolvedSources = append(resolvedSources, n)
		fmt.Printf("Checked nested delegate %s\n", n.Git)
	}

	// Persist resolved SHAs back to the install record so subsequent
	// --check-updates queries can compare against the recorded SHA without
	// re-fetching. Also refresh the harness-level SHA/Ref when re-pulled
	// so the harness's own drift signal stays accurate.
	//
	// LoadInstalledRecord / SaveInstalledRecord are topology-aware (see
	// internal/harness/topology.go): pointer-form installs route to the
	// pointer file, tree-form to <p.Dir>/.agents/harness/installed.json.
	if ins, loadErr := harness.LoadInstalledRecord(name, p); loadErr == nil && ins != nil {
		ins.Resolved = resolvedSources
		if hasHarnessSource && harnessSHA != "" {
			recordFetched(ins, harnessSHA, harnessResolvedRef)
		}
		if err := harness.SaveInstalledRecord(name, p, ins); err != nil {
			// No Fix: the cause is the filesystem error writing the record.
			warn.Print(os.Stderr, warn.Warning{Message: fmt.Sprintf("could not update install record: %v", err)})
		}
	}

	fmt.Printf("Checked %d source(s) for harness %q, %d updated.\n", checked, name, updated)
	if !quiet {
		noteUntrustedAfterChange(name, before, os.Stdout)
	}
	return nil
}

// fetchWarning is a source `ynh update` could not fetch. The update goes on
// with what it has, so running it again is what clears the warning.
func fetchWarning(name, message string) warn.Warning {
	return warn.Warning{
		Message: message,
		Fix:     fmt.Sprintf("check that the source is reachable, then run 'ynh update %s' again", name),
	}
}

// recordedSHA is the commit resolved holds for an include, or "" for none. ref
// is the one the include tracks, which for an include with no ref is a branch.
func recordedSHA(resolved []plugin.ResolvedSourceJSON, git, ref, path string) string {
	for _, r := range resolved {
		if r.Git == git && r.Ref == ref && r.Path == path {
			return r.SHA
		}
	}
	return ""
}
