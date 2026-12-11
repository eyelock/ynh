package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/eyelock/ynh/internal/marketplace"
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
	var existing *plugin.MarketplaceJSON
	if plugin.IsRegistryDir(root) {
		if existing, err = plugin.LoadMarketplaceJSON(root); err != nil {
			return nil, err
		}
	}
	res, err := marketplace.FoldBuildConfig(cfg, root, existing)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cfgPath, err)
	}
	return &buildConfigFold{root: root, config: cfgPath, result: res}, nil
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
func (f *buildConfigFold) apply() error {
	if err := plugin.SaveMarketplaceJSON(f.root, f.result.Index); err != nil {
		return err
	}
	return os.Remove(f.config)
}
