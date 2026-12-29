// `ynh prune` — remove orphaned symlink installations, stale run directories
// and stale run pins.
//
// This deletes. It is kept apart from status.go, which only reads, so the two
// are not edited as though they carry the same risk.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/namespace"
	"github.com/eyelock/ynh/internal/runsnap"
	"github.com/eyelock/ynh/internal/symlink"
	"github.com/eyelock/ynh/internal/warn"
)

func cmdPrune() error {
	log, err := symlink.LoadLog()
	if err != nil {
		return err
	}

	// Report the orphans only once the log no longer records them, so a
	// failed save does not leave behind a line claiming they were removed.
	orphans := log.Prune()
	if len(orphans) > 0 {
		log.RemoveOrphans(orphans)
		if err := log.Save(); err != nil {
			return err
		}
	}
	for _, inst := range orphans {
		fmt.Printf("Removed orphaned installation: %s (%s) in %s\n", inst.Harness, inst.Vendor, inst.Project)
	}

	// Scan for orphan pointer files: pointer exists but its source tree is
	// gone. The user owned the source — they likely deleted it without
	// uninstalling first. Removing the pointer is a metadata operation, so
	// we can do it without consent prompts.
	orphanPointers := 0
	// unremoved counts what prune found but could not remove, so the final
	// "nothing found" line is not printed over a warning that says otherwise.
	unremoved := 0
	if pointers, err := harness.ListPointers(); err == nil {
		for _, e := range pointers {
			if _, err := os.Stat(e.Dir); err == nil {
				continue
			} else if !os.IsNotExist(err) {
				continue
			}
			if err := harness.RemovePointer(e.Name); err != nil {
				// No Fix: the pointer is what prune could not remove, and no other ynh command removes it.
				warn.Print(os.Stderr, warn.Warning{Message: fmt.Sprintf("removing pointer %q: %v", e.Name, err)})
				unremoved++
				continue
			}
			fmt.Printf("Removed orphan pointer: %s (source missing: %s)\n", e.Name, e.Dir)
			orphanPointers++
		}
	}

	// Build a set of installed harness names so the launcher / run-dir
	// scanners can decide "stale" by membership rather than per-entry
	// Load lookups. Schema 2's id-keyed install layout means
	// harness.Load(<bare-name>) no longer resolves an install whose
	// canonical id is e.g. "local/<name>" — using ListAll names directly
	// is both correct under schema 2 and faster than N Load calls.
	//
	// Membership covers both name forms: bare names (launchers, legacy run
	// dirs, and the bare-name run alias — load-bearing for project symlinks
	// planted before the id-keyed re-key) and id fs-names (run dirs keyed
	// by canonical id, e.g. "local--foo").
	installedNames := map[string]bool{}
	if installs, err := harness.ListAll(); err == nil {
		for _, e := range installs {
			installedNames[e.Name] = true
			installedNames[namespace.IDToFSName(canonicalIDForEntry(e))] = true
		}
	}

	// Scan for stale launcher scripts in ~/.ynh/bin/
	staleLaunchers := 0
	binDir := config.BinDir()
	entries, err := os.ReadDir(binDir)
	if err == nil {
		for _, entry := range entries {
			name := entry.Name()
			if name == "ynh" || name == "ynd" {
				continue
			}
			if installedNames[name] {
				continue
			}
			launcherPath := filepath.Join(binDir, name)
			data, err := os.ReadFile(launcherPath)
			if err != nil {
				continue
			}
			if !strings.Contains(string(data), "exec ynh run") {
				continue
			}
			if err := os.Remove(launcherPath); err != nil {
				warn.Print(os.Stderr, warn.Warning{
					Message: fmt.Sprintf("removing stale launcher %s: %v", launcherPath, err),
					Fix:     fmt.Sprintf("rm %q, then run 'ynh prune' again", launcherPath),
				})
				unremoved++
				continue
			}
			fmt.Printf("Removed stale launcher: %s\n", launcherPath)
			staleLaunchers++
		}
	}

	// Scan for stale run directories in ~/.ynh/run/
	staleRuns := 0
	stalePins := 0
	runDir := config.RunDir()
	runEntries, err := os.ReadDir(runDir)
	if err == nil {
		for _, entry := range runEntries {
			name := entry.Name()
			if runsnap.IsSnapshotsDir(name) || installedNames[name] {
				continue
			}
			staleRun := filepath.Join(runDir, name)
			if err := os.RemoveAll(staleRun); err != nil {
				warn.Print(os.Stderr, warn.Warning{
					Message: fmt.Sprintf("removing stale run dir %s: %v", staleRun, err),
					Fix:     fmt.Sprintf("rm -rf %q, then run 'ynh prune' again", staleRun),
				})
				unremoved++
				continue
			}
			fmt.Printf("Removed stale run dir: %s\n", staleRun)
			staleRuns++
		}
	}

	// The pins of an install that is gone would keep its project links
	// resolving.
	for _, name := range runsnap.PinnedNames(runDir) {
		if installedNames[name] {
			continue
		}
		if err := runsnap.RemovePins(runDir, name); err != nil {
			warn.Print(os.Stderr, warn.Warning{
				Message: fmt.Sprintf("removing stale run pins of %s: %v", name, err),
				Fix:     "Check that the run directory is writable, then run 'ynh prune' again",
			})
			unremoved++
			continue
		}
		fmt.Printf("Removed stale run pins: %s\n", runsnap.PinsDir(runDir, name))
		stalePins++
	}

	if len(orphans) == 0 && orphanPointers == 0 && staleLaunchers == 0 && staleRuns == 0 && stalePins == 0 && unremoved == 0 {
		fmt.Println("No orphaned installations found.")
	}

	return nil
}
