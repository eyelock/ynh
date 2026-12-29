package marketplace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/vendor"
)

// The registry index (.agents/harness/marketplace.json) is also the build
// input (ynh #395, M1): `ynd marketplace build` writes each vendor's marketplace
// index from it, in place, with each entry's source mapped to that vendor's
// form and no content built. Harnesses and plugins both are listed in it; ynh search
// and ynh install read the harnesses only (M2), and the build writes the
// plugins only (ynh #1218), so one name may be in both lists (ynh #1456).

// RegistryBuildOptions configures BuildFromRegistryIndex.
type RegistryBuildOptions struct {
	// OutputDir is the repository root the vendor indexes are written under
	// (.claude-plugin/, .cursor-plugin/, .github/plugin/, .agents/plugins/).
	OutputDir string
	// Vendors lists target vendors (default: every registered vendor).
	Vendors []string
}

// RegistryIndex is a registry index read for a build.
type RegistryIndex struct {
	Name, Description, OwnerName, OwnerEmail string
	Entries                                  []vendor.MarketplacePluginInfo
	// Excluded maps a plugin's name to the vendors whose index leaves it out.
	Excluded map[string][]string
}

// LoadRegistryIndex reads and checks the registry index at path.
func LoadRegistryIndex(path string) (*RegistryIndex, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading registry index: %w", err)
	}
	var mj plugin.MarketplaceJSON
	if err := json.Unmarshal(data, &mj); err != nil {
		return nil, fmt.Errorf("parsing registry index %s: %w", path, err)
	}
	if mj.Name == "" {
		return nil, fmt.Errorf("registry index %s: name is required", path)
	}
	if mj.Owner == nil || mj.Owner.Name == "" {
		return nil, fmt.Errorf("registry index %s: owner.name is required", path)
	}
	idx := &RegistryIndex{Name: mj.Name, OwnerName: mj.Owner.Name, OwnerEmail: mj.Owner.Email, Excluded: map[string][]string{}}
	if mj.Metadata != nil {
		idx.Description = mj.Metadata.Description
	}
	harnesses := 0
	for _, list := range []struct {
		kind    string
		entries []plugin.HarnessEntry
	}{{"harnesses", mj.Harnesses}, {"plugins", mj.Plugins}} {
		seen := map[string]bool{}
		for i := range list.entries {
			e := &list.entries[i]
			if e.Name == "" {
				return nil, fmt.Errorf("registry index %s: %s[%d]: name is required", path, list.kind, i)
			}
			if seen[e.Name] {
				return nil, fmt.Errorf("registry index %s: %q is listed twice in %s", path, e.Name, list.kind)
			}
			seen[e.Name] = true
			if list.kind == "harnesses" {
				// A harness is not a vendor plugin: it stays in the registry
				// index for ynh and reaches no vendor index (ynh #1218). Its
				// source is ynh's to read, so any form is accepted here.
				harnesses++
				continue
			}
			src, err := indexEntrySource(e)
			if err != nil {
				return nil, fmt.Errorf("registry index %s: %s entry %q: %w", path, list.kind, e.Name, err)
			}
			for _, v := range e.ExcludeVendors {
				// A misspelt vendor would leave the plugin in, so it is refused.
				if adapter, err := vendor.Get(v); err != nil || adapter.MarketplaceManifestDir() == "" {
					return nil, fmt.Errorf("registry index %s: %s entry %q: excludeVendors: %q is not a vendor with a marketplace index", path, list.kind, e.Name, v)
				}
			}
			idx.Excluded[e.Name] = e.ExcludeVendors
			idx.Entries = append(idx.Entries, vendor.MarketplacePluginInfo{
				Name: e.Name, Description: e.Description, Version: e.Version, Source: src,
			})
		}
	}
	if len(idx.Entries) == 0 && harnesses == 0 {
		return nil, fmt.Errorf("registry index %s: at least one harness or plugin is required", path)
	}
	return idx, nil
}

// indexEntrySource maps a registry source onto the vendor-neutral source.
//
// Only plugins are mapped (harnesses reach no vendor index, ynh #1218), and a
// plugin's relative path is relative to the repository root: metadata.harnessRoot
// does not apply to it (ynh #395, ruled 2026-11-28).
func indexEntrySource(e *plugin.HarnessEntry) (*vendor.MarketplaceSource, error) {
	if p, ok := e.SourcePath(); ok {
		if !strings.HasPrefix(p, "./") {
			return nil, fmt.Errorf("source %q: a relative path must start with ./", p)
		}
		return &vendor.MarketplaceSource{Type: "local", Path: p}, nil
	}
	r, ok := e.SourceRemote()
	if !ok {
		return nil, fmt.Errorf("source must be a ./ path or a github, url or git-subdir object")
	}
	switch r.Type {
	case "github":
		if r.Repo == "" {
			return nil, fmt.Errorf("a github source needs repo")
		}
	case "url":
		if r.URL == "" {
			return nil, fmt.Errorf("a url source needs url")
		}
	case "git-subdir":
		if r.URL == "" || r.Path == "" {
			return nil, fmt.Errorf("a git-subdir source needs url and path")
		}
	default:
		return nil, fmt.Errorf("source type %q is not github, url or git-subdir", r.Type)
	}
	return &vendor.MarketplaceSource{Type: r.Type, Repo: r.Repo, URL: r.URL, Path: r.Path, Ref: r.Ref, SHA: r.SHA}, nil
}

// BuildFromRegistryIndex writes each vendor's marketplace index from idx under
// opts.OutputDir. An index with no plugins is refused and nothing is written. Every index is generated before any is written, so an entry a
// vendor cannot carry (a *vendor.UnsupportedSourceError, naming the entry and
// the vendor) leaves the directory as it was. It returns the files written,
// relative to OutputDir.
func BuildFromRegistryIndex(idx *RegistryIndex, opts RegistryBuildOptions) ([]string, error) {
	// A harnesses-only index has no plugins to write. Writing the vendor indexes
	// anyway would emit "plugins": null and overwrite any hand-kept index (ynh #1255).
	if len(idx.Entries) == 0 {
		return nil, fmt.Errorf("the registry index lists no plugins, so there is nothing to write into a vendor index (its harnesses reach no vendor index)\n  Fix: add a plugins entry, or leave the vendor indexes as they are")
	}
	vendors := opts.Vendors
	if len(vendors) == 0 {
		vendors = vendor.Available()
	}
	cfg := vendor.MarketplaceIndexConfig{Name: idx.Name, Description: idx.Description, OwnerName: idx.OwnerName, OwnerEmail: idx.OwnerEmail}
	type out struct {
		rel  string
		data []byte
	}
	var files []out
	for _, v := range vendors {
		adapter, err := vendor.Get(v)
		if err != nil {
			return nil, err
		}
		if adapter.MarketplaceManifestDir() == "" {
			continue
		}
		var entries []vendor.MarketplacePluginInfo
		for _, e := range idx.Entries {
			if !slices.Contains(idx.Excluded[e.Name], v) {
				entries = append(entries, e)
			}
		}
		// An index with no plugins is invalid, and leaving the old file would
		// keep listing the excluded ones.
		if len(entries) == 0 {
			return nil, fmt.Errorf("%s: every plugin lists it in excludeVendors, so there is nothing to write into its index\n  Fix: build the other vendors with -v", v)
		}
		data, err := adapter.GenerateMarketplaceIndex(cfg, entries)
		if err != nil {
			return nil, fmt.Errorf("%s: %w\n  Fix: build the other vendors with -v, give the entry a source %s can carry, or add %q to its excludeVendors", v, err, v, v)
		}
		if data == nil {
			continue
		}
		files = append(files, out{filepath.Join(adapter.MarketplaceManifestDir(), "marketplace.json"), data})
	}
	var written []string
	for _, f := range files {
		abs := filepath.Join(opts.OutputDir, f.rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return written, err
		}
		if err := os.WriteFile(abs, f.data, 0o644); err != nil {
			return written, err
		}
		written = append(written, f.rel)
	}
	return written, nil
}
