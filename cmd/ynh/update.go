// `ynh update` — refresh the cached Git repositories a harness resolves from.

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/eyelock/ynh/internal/assembler"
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
	if len(p.Includes) == 0 && len(p.DelegatesTo) == 0 && !hasHarnessSource {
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
			fmt.Fprintf(os.Stderr, "  Warning: %v\n", err)
		} else {
			checked++
			harnessSHA = result.SHA
			harnessResolvedRef = result.ResolvedRef
			shaAdvanced := harnessSHA != "" && p.InstalledFrom != nil && harnessSHA != p.InstalledFrom.SHA
			// An update that was refused leaves the record behind the cache,
			// so the next one must take the source again, and refuse it again.
			if result.Changed || shaAdvanced {
				updated++
				// Sync the installed harness directory with the new content.
				// Skip when source path is empty (whole-repo install) or path
				// doesn't exist in the new tree.
				newSrcDir := result.Path
				if p.InstalledFrom.Path != "" {
					newSrcDir = filepath.Join(result.Path, p.InstalledFrom.Path)
				}
				if _, statErr := os.Stat(newSrcDir); statErr == nil {
					// Checked before anything is written: a source that is
					// refused leaves the installed copy and its record.
					if err := checkRefreshedSource(newSrcDir); err != nil {
						return fmt.Errorf("updating %q, so the installed copy is unchanged: %w", name, err)
					}
					fmt.Printf("  Updated.\n")
					ins, err := harness.LoadInstalledRecord(name, p)
					if err != nil {
						return fmt.Errorf("reading install record: %w", err)
					}
					if ins != nil {
						recordFetched(ins, harnessSHA, harnessResolvedRef)
						if err := harness.SaveInstalledRecord(name, p, ins); err != nil {
							return fmt.Errorf("updating install record: %w", err)
						}
					}
					if err := assembler.CopyInstall(newSrcDir, p.Dir); err != nil {
						fmt.Fprintf(os.Stderr, "  Warning: copying refreshed harness: %v\n", err)
					} else if err := migration.AdoptRefreshedManifest(newSrcDir, p.Dir); err != nil {
						// An install already moved to .agents/harness must not keep
						// serving its old plugin.json under the fresh one.
						fmt.Fprintf(os.Stderr, "  Warning: %v\n", err)
					}
					// Reload after content refresh so include/delegate slices
					// reflect any newly-added entries from upstream.
					if reloaded, reloadErr := harness.LoadDir(p.Dir); reloadErr == nil {
						p = reloaded
					}
				} else {
					fmt.Printf("  Updated.\n")
				}
			} else if replaced {
				// The installed copy was just replaced. The SHA is being written
				// below; count it as updated so callers know ref_installed
				// changed.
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
	for _, inc := range p.Includes {
		// Local-path includes have no cache entry to refresh.
		if inc.IsLocal() {
			continue
		}
		if err := cfg.CheckSource(inc.Git, p.Dir); err != nil {
			return fmt.Errorf("include %q: %w", inc.Git, err)
		}
		fmt.Printf("Checking %s...\n", inc.Git)
		result, err := resolver.EnsureRepo(delegateRepoURL(inc.GitSource, p.Dir), inc.Ref)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  Warning: %v\n", err)
			continue
		}
		checked++
		resolvedSources = append(resolvedSources, plugin.ResolvedSourceJSON{
			Git:  inc.Git,
			Ref:  result.ResolvedRef,
			Path: inc.Path,
			SHA:  result.SHA,
		})
		if result.Changed || result.SHA != inc.SHA {
			updated++
			fmt.Printf("  Updated.\n")
		} else {
			fmt.Printf("  Already up to date.\n")
		}
	}
	for _, del := range p.DelegatesTo {
		if err := cfg.CheckSource(del.Git, p.Dir); err != nil {
			return fmt.Errorf("delegate %q: %w", del.Git, err)
		}
		fmt.Printf("Checking delegate %s...\n", del.Git)
		result, err := resolver.EnsureRepo(delegateRepoURL(del.GitSource, p.Dir), del.Ref)
		if err != nil {
			fmt.Fprintf(os.Stderr, "  Warning: %v\n", err)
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
	// level fetched above (ynh #1214).
	if len(p.Includes) > 0 {
		if _, err := resolver.Resolve(p, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "  Warning: fetching nested includes: %v\n", err)
		}
	}
	// Delegates of delegates run too: refresh them with the rest.
	nested, nerr := fetchNestedDelegates(p, cfg)
	if nerr != nil {
		if isNestedRefusal(nerr) {
			return fmt.Errorf("nested delegate: %w", nerr)
		}
		fmt.Fprintf(os.Stderr, "  Warning: nested delegates: %v\n", nerr)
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

// checkRefreshedSource holds the harness at dir, a fetched source about to be
// copied over an install, to what an install of it is held to. A folder with no
// manifest names no sources.
func checkRefreshedSource(dir string) error {
	if _, err := migration.FormatChain().Run(dir); err != nil {
		return err
	}
	if !harness.IsHarnessDir(dir) {
		return nil
	}
	fresh, err := harness.LoadDir(dir)
	if err != nil {
		return fmt.Errorf("the new source does not load: %w", err)
	}
	return checkFetchedSources(fresh)
}
