package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/eyelock/ynh/internal/marketplace"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/plugin"
)

// buildConfigFold is a root build config ynd migrate will fold into the
// registry index (ynh #395, M3): planned before anything changes, so a
// conflicting name refuses with nothing touched.
type buildConfigFold struct {
	root   string // the directory holding ./marketplace.json
	config string // path of the build config, deleted once folded
	result *marketplace.FoldResult
}

// planBuildConfigFold returns nil when root has no build config. It reads
// only.
func planBuildConfigFold(root string) (*buildConfigFold, error) {
	cfgPath := filepath.Join(root, "marketplace.json")
	if _, err := os.Stat(cfgPath); err != nil || classifyMarketplace(cfgPath) != shapeBuildConfig {
		return nil, nil
	}
	cfg, err := marketplace.LoadConfig(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cfgPath, err)
	}
	existing, err := indexAfterChain(root)
	if err != nil {
		return nil, err
	}
	res, err := marketplace.FoldBuildConfig(cfg, root, existing)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cfgPath, err)
	}
	return &buildConfigFold{root: root, config: cfgPath, result: res}, nil
}

// indexAfterChain is the registry index at root as it will stand once the
// migration chain has run: the index there now, or, when root holds only a
// legacy registry.json, what RegistryFormatMigrator will convert it to. nil
// when root will have no index. Planning the fold against this, not the
// pre-chain disk, keeps the converted entries in the index and in the
// conflict check; planning against the disk made the fold overwrite the
// converted index, and registry.json was already gone (ynw-xx6ia).
//
// It reads only: the conversion is run on a copy of registry.json in a
// scratch directory.
func indexAfterChain(root string) (*plugin.MarketplaceJSON, error) {
	if plugin.IsRegistryDir(root) {
		return plugin.LoadMarketplaceJSON(root)
	}
	m := migration.RegistryFormatMigrator{SourceTrees: true}
	if !m.Applies(root) {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(root, "registry.json"))
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "ynd-migrate-plan-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	if err := os.WriteFile(filepath.Join(scratch, "registry.json"), data, 0o600); err != nil {
		return nil, err
	}
	if err := m.Run(scratch); err != nil {
		return nil, fmt.Errorf("converting %s to plan the fold: %w", filepath.Join(root, "registry.json"), err)
	}
	return plugin.LoadMarketplaceJSON(scratch)
}

func (f *buildConfigFold) describe() string {
	where := "the registry index"
	if f.result.Created {
		where = "a new registry index"
	}
	return fmt.Sprintf("%s: fold into %s (%d added, %d already listed), then remove it", f.config, where, len(f.result.Added), len(f.result.Already))
}

// apply writes the index, then removes the build config. The index goes
// first: a failure between the two leaves both, and running ynd migrate again
// finds every entry already listed.
//
// It refuses, changing nothing, when the index is not what the plan saw: a
// planned-new index never overwrites one that has appeared since, and the
// build config is left in place. Planned against an existing index, the fold
// is a superset of what is on disk, so writing it loses nothing.
func (f *buildConfigFold) apply() error {
	if f.result.Created && plugin.IsRegistryDir(f.root) {
		return fmt.Errorf("a registry index appeared at %s after the fold was planned; not overwriting it, and %s is kept: run ynd migrate again", f.root, f.config)
	}
	if err := plugin.SaveMarketplaceJSON(f.root, f.result.Index); err != nil {
		return err
	}
	return os.Remove(f.config)
}
