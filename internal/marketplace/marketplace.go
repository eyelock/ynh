package marketplace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/agentplugin"
	"github.com/eyelock/ynh/internal/vendor"
)

// pluginInfo holds the metadata read from a plugin entry's manifest.
type pluginInfo struct {
	Name        string
	Description string
	Version     string
}

// MarketplaceConfig is the old build config. `ynd marketplace build` no longer
// builds from it (ynh #1067); it is read so `ynd migrate` can fold it into the
// registry index.
type MarketplaceConfig struct {
	Name        string             `json:"name"`
	Owner       MarketplaceOwner   `json:"owner"`
	Description string             `json:"description,omitempty"`
	Harnesses   []MarketplaceEntry `json:"harnesses"`
}

// MarketplaceOwner identifies the marketplace publisher.
type MarketplaceOwner struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

// MarketplaceEntry describes one harness or plugin in the marketplace.
type MarketplaceEntry struct {
	Type        string `json:"type"`                  // "harness" or "plugin"
	Source      string `json:"source"`                // local path or git URL
	Description string `json:"description,omitempty"` // override plugin.json description
	Version     string `json:"version,omitempty"`     // override plugin.json version
	Path        string `json:"path,omitempty"`        // monorepo subdir
}

// isLocalSource reports whether a source string refers to a local filesystem path.
func isLocalSource(source string) bool {
	return strings.HasPrefix(source, "/") || strings.HasPrefix(source, ".")
}

// validateRemoteSource checks that a non-local source looks like a valid Git URL.
// Accepts HTTPS/HTTP/SSH URLs and host/org/repo shorthand (e.g. github.com/org/repo).
func validateRemoteSource(source string) error {
	if strings.HasPrefix(source, "https://") || strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "git@") {
		return nil
	}
	// Shorthand must include at least host/org/repo (3 slash-separated components).
	parts := strings.SplitN(source, "/", 3)
	if len(parts) < 3 || parts[1] == "" || parts[2] == "" {
		return fmt.Errorf("remote source %q must be a full URL (https://...) or host/org/repo shorthand (e.g. github.com/org/repo)", source)
	}
	return nil
}

// LoadConfig reads and parses a marketplace.json file.
func LoadConfig(path string) (*MarketplaceConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading marketplace config: %w", err)
	}

	var cfg MarketplaceConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing marketplace config: %w", err)
	}

	if cfg.Name == "" {
		return nil, fmt.Errorf("marketplace config: name is required")
	}
	if cfg.Owner.Name == "" {
		return nil, fmt.Errorf("marketplace config: owner.name is required")
	}
	if len(cfg.Harnesses) == 0 {
		return nil, fmt.Errorf("marketplace config: at least one harness is required")
	}

	for i, e := range cfg.Harnesses {
		if e.Type != "harness" && e.Type != "plugin" {
			return nil, fmt.Errorf("marketplace config: entry %d: type must be \"harness\" or \"plugin\", got %q", i, e.Type)
		}
		if e.Source == "" {
			return nil, fmt.Errorf("marketplace config: entry %d: source is required", i)
		}
		if !isLocalSource(e.Source) {
			if err := validateRemoteSource(e.Source); err != nil {
				return nil, fmt.Errorf("marketplace config: entry %d: %w", i, err)
			}
		}
	}

	return &cfg, nil
}

// loadPluginManifest reads name, description, and version from a plugin
// entry that has no ynh manifest: an Agent Plugins root plugin.json, or a
// vendor-native .claude-plugin/plugin.json.
func loadPluginManifest(dir string) (pluginInfo, error) {
	if agentplugin.IsPluginRoot(dir) {
		m, _, err := agentplugin.ReadManifest(dir)
		if err != nil {
			return pluginInfo{}, err
		}
		return pluginInfo{Name: m.Name, Description: m.Description, Version: m.Version}, nil
	}
	path := filepath.Join(dir, (&vendor.Claude{}).PluginManifestDir(), "plugin.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return pluginInfo{}, fmt.Errorf("reading %s: %w", path, err)
	}
	var manifest struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Version     string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return pluginInfo{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	if manifest.Name == "" {
		return pluginInfo{}, fmt.Errorf("%s: name is required", path)
	}
	return pluginInfo{
		Name:        manifest.Name,
		Description: manifest.Description,
		Version:     manifest.Version,
	}, nil
}
