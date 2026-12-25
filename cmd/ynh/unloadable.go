// Installed harnesses that no longer load (ynh #1328). An upgrade can refuse a
// tree an earlier ynh accepted, and such an install must still be listed,
// updated and uninstalled.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/pathutil"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
)

// installedTree finds the tree-form install listed under id, loadable or not.
// Only a directory inside HarnessesDir counts, so a caller that deletes or
// replaces it can never reach a user's own source tree.
func installedTree(id string) (harness.ListEntry, bool) {
	entries, err := harness.ListAll()
	if err != nil {
		return harness.ListEntry{}, false
	}
	for _, e := range entries {
		if canonicalIDForEntry(e) != id {
			continue
		}
		rel, err := filepath.Rel(config.HarnessesDir(), e.Dir)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		return e, true
	}
	return harness.ListEntry{}, false
}

// unloadableStatus is the trust ls row of an install that does not load: what
// it would execute cannot be read, so it is unavailable, with loadErr as why.
func unloadableStatus(id string, e harness.ListEntry, loadErr error) trustStatus {
	st := trustStatus{
		Harness:     id,
		Executables: []executable{},
		State:       trustUnavailable,
		Problems:    []string{loadErr.Error()},
	}
	ins, err := plugin.LoadInstalledJSON(e.Dir)
	if ptr, perr := harness.LoadPointerByID(id); perr == nil && ptr != nil {
		ins, err = &ptr.InstalledJSON, nil
	}
	if err == nil {
		st.Source, st.SourceType, st.Ref, st.SHA = ins.Source, ins.SourceType, ins.Ref, ins.SHA
	}
	return st
}

// replaceUnloadable replaces the installed copy of a Git or registry harness
// that does not load with its source as it is now, and returns it loaded. An
// overlay, as a normal update makes, would keep the files that stop it loading.
// The install is left as it was unless the source loads. loadErr is returned
// for an install there is no source to fetch for.
func replaceUnloadable(id string, loadErr error) (*harness.Harness, error) {
	e, ok := installedTree(id)
	if !ok {
		return nil, loadErr
	}
	ins, err := plugin.LoadInstalledJSON(e.Dir)
	if err != nil || ins.Source == "" || ins.ForkedFrom != nil ||
		(ins.SourceType != "git" && ins.SourceType != "registry") {
		return nil, loadErr
	}
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	if err := cfg.CheckSource(ins.Source, ""); err != nil {
		return nil, fmt.Errorf("harness source %q: %w", ins.Source, err)
	}
	fmt.Printf("Harness %q does not load; fetching %s to replace the installed copy...\n", id, ins.Source)
	result, err := resolver.EnsureRepo(ins.Source, ins.Ref)
	if err != nil {
		return nil, fmt.Errorf("%w\n  and its source could not be fetched: %w", loadErr, err)
	}
	src := result.Path
	if ins.Path != "" {
		if err := pathutil.CheckSubpath(ins.Path); err != nil {
			return nil, fmt.Errorf("invalid recorded path: %w", err)
		}
		src = filepath.Join(src, ins.Path)
	}
	p, err := loadOrSynthesizeHarness(src)
	if err != nil {
		return nil, fmt.Errorf("harness %q does not load, and neither does its source: %w", id, err)
	}
	if err := checkFetchedSources(p); err != nil {
		return nil, fmt.Errorf("updating %q, so the installed copy is unchanged: %w", id, err)
	}
	if p.Name != e.Name {
		return nil, fmt.Errorf("harness %q does not load, and its source is now named %q: run 'ynh uninstall %s', then 'ynh install'", id, p.Name, id)
	}

	// Built beside the install and swapped in, so a failed copy loses nothing.
	// The "." name without "--" is never listed as a harness.
	stage, err := os.MkdirTemp(config.HarnessesDir(), ".update-")
	if err != nil {
		return nil, fmt.Errorf("creating staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()
	fresh, old := filepath.Join(stage, "new"), filepath.Join(stage, "old")
	if err := assembler.CopyInstall(src, fresh); err != nil {
		return nil, fmt.Errorf("copying harness: %w", err)
	}
	if _, err := migration.FormatChain().Run(fresh); err != nil {
		return nil, fmt.Errorf("migrating installed harness format: %w", err)
	}
	recordFetched(ins, result.SHA, result.ResolvedRef)
	if err := plugin.SaveInstalledJSON(fresh, ins); err != nil {
		return nil, err
	}
	if err := os.Rename(e.Dir, old); err != nil {
		return nil, fmt.Errorf("moving the old copy aside: %w", err)
	}
	if err := os.Rename(fresh, e.Dir); err != nil {
		if back := os.Rename(old, e.Dir); back != nil {
			return nil, fmt.Errorf("installing the new copy: %w (and restoring the old one: %w)", err, back)
		}
		return nil, fmt.Errorf("installing the new copy: %w", err)
	}
	fmt.Println("Installed copy replaced.")
	return harness.LoadQualified(id)
}

// recordFetched sets the commit and ref an install record names to those just
// fetched. The record is saved no later than the content it describes, so that
// an update which does not finish leaves the two in step.
func recordFetched(ins *plugin.InstalledJSON, sha, ref string) {
	if sha != "" {
		ins.SHA = sha
	}
	if ref != "" {
		ins.Ref = ref
	}
}
