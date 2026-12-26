package marketplace

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/eyelock/ynh/internal/agentplugin"
	"github.com/eyelock/ynh/internal/pathutil"
	"github.com/eyelock/ynh/internal/plugin"
)

// BuildConfigDeprecation is the line `ynd marketplace build` prints when it
// reads a build config, and the one the release after refuses with (ynh #395,
// M3; the refusal is ynh #1067).
const BuildConfigDeprecation = "the build config (a marketplace.json that lists \"harnesses\" with typed entries) is read for this release only: run `ynd migrate` to fold it into the registry index (.agents/harness/marketplace.json); the next release refuses it"

// FoldResult says what folding a build config into a registry index did.
type FoldResult struct {
	// Index is the registry index after the fold.
	Index *plugin.MarketplaceJSON
	// Created is true when there was no registry index and Index is new.
	Created bool
	// Added and Already name the entries the fold put in and the ones the
	// index already listed, with the same source.
	Added, Already []string
}

// FoldBuildConfig folds cfg (read from configDir) into existing, the registry
// index there, or into a new index when existing is nil. A "harness" entry
// goes in harnesses and a "plugin" entry in plugins. It does not write.
//
// An entry's name is read from its manifest when its source is a local path,
// and taken from the last element of its path or repository otherwise (ynd
// does not clone to migrate). A name already listed with a different source,
// or listed in the other list, refuses the whole fold and changes nothing
// (ynh #395, M3). The entry's description and version overrides become the
// entry's own fields (D1).
func FoldBuildConfig(cfg *MarketplaceConfig, configDir string, existing *plugin.MarketplaceJSON) (*FoldResult, error) {
	res := &FoldResult{}
	var mj plugin.MarketplaceJSON
	if existing != nil {
		// A copy, so a refused fold leaves the caller's index as it was.
		data, err := json.Marshal(existing)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &mj); err != nil {
			return nil, err
		}
	} else {
		res.Created = true
		mj = plugin.MarketplaceJSON{
			Schema: "https://raw.githubusercontent.com/eyelock/ynh/main/docs/schema/marketplace.schema.json",
			Name:   cfg.Name,
			Owner:  &plugin.OwnerInfo{Name: cfg.Owner.Name, Email: cfg.Owner.Email},
		}
		if cfg.Description != "" {
			mj.Metadata = &plugin.MarketplaceMeta{Description: cfg.Description}
		}
	}
	harnessRoot := ""
	if mj.Metadata != nil {
		harnessRoot = strings.TrimSuffix(mj.Metadata.HarnessRoot, "/")
	}

	listed := map[string]struct {
		kind string
		e    plugin.HarnessEntry
	}{}
	for _, e := range mj.Harnesses {
		listed[e.Name] = struct {
			kind string
			e    plugin.HarnessEntry
		}{"harnesses", e}
	}
	for _, e := range mj.Plugins {
		listed[e.Name] = struct {
			kind string
			e    plugin.HarnessEntry
		}{"plugins", e}
	}

	for i, entry := range cfg.Harnesses {
		name, err := foldEntryName(entry, configDir)
		if err != nil {
			return nil, fmt.Errorf("build config entry %d (%s): %w", i, entry.Source, err)
		}
		src, err := foldEntrySource(entry)
		if err != nil {
			return nil, fmt.Errorf("build config entry %q: %w", name, err)
		}
		kind := "plugins"
		if entry.Type == "harness" {
			kind = "harnesses"
			// A harness's relative path is read under harnessRoot, so a path
			// outside it would mean something else in the index.
			if p, ok := localPath(entry); ok && harnessRoot != "" && !strings.HasPrefix(p, harnessRoot+"/") {
				return nil, fmt.Errorf("build config entry %q: source %s is outside the index's metadata.harnessRoot %s, so it cannot be listed as a harness without changing what it points at; move it under harnessRoot or list it by hand", name, p, harnessRoot)
			}
		}
		ne := plugin.HarnessEntry{Name: name, Source: src, Description: entry.Description, Version: entry.Version}

		if prev, ok := listed[name]; ok {
			if prev.kind != kind || !sameSource(prev.e.Source, src) {
				return nil, fmt.Errorf("refusing to fold: %q is listed in the registry index under %s with source %s, and the build config lists it under %s with source %s; rename one, or remove one by hand", name, prev.kind, prev.e.Source, kind, src)
			}
			res.Already = append(res.Already, name)
			continue
		}
		listed[name] = struct {
			kind string
			e    plugin.HarnessEntry
		}{kind, ne}
		if kind == "harnesses" {
			mj.Harnesses = append(mj.Harnesses, ne)
		} else {
			mj.Plugins = append(mj.Plugins, ne)
		}
		res.Added = append(res.Added, name)
	}
	if mj.Harnesses == nil {
		mj.Harnesses = []plugin.HarnessEntry{}
	}
	res.Index = &mj
	return res, nil
}

func sameSource(a, b json.RawMessage) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return string(a) == string(b)
	}
	xa, _ := json.Marshal(x)
	ya, _ := json.Marshal(y)
	return string(xa) == string(ya)
}

// localPath is the entry's source as a "./" path in the index when it is a
// local one (the path field, a monorepo subdir, is joined on).
func localPath(e MarketplaceEntry) (string, bool) {
	if !isLocalSource(e.Source) {
		return "", false
	}
	p := e.Source
	if e.Path != "" {
		p = path.Join(p, e.Path)
	}
	if filepath.IsAbs(p) {
		return p, true
	}
	p = path.Clean(filepath.ToSlash(p))
	if !strings.HasPrefix(p, "./") && !strings.HasPrefix(p, "../") && p != "." {
		p = "./" + p
	}
	return p, true
}

// foldEntrySource maps a build config entry's source onto the registry's
// source shapes (D1): a local path stays a "./" path; a git URL is a url
// source, a github.com repository a github source, and either with a path a
// git-subdir source.
func foldEntrySource(e MarketplaceEntry) (json.RawMessage, error) {
	if e.Path != "" {
		if err := pathutil.CheckSubpath(e.Path); err != nil {
			return nil, fmt.Errorf("invalid path: %w", err)
		}
	}
	if p, ok := localPath(e); ok {
		if filepath.IsAbs(p) || strings.HasPrefix(p, "../") {
			return nil, fmt.Errorf("source %s is not under the repository root, and a registry source must be a ./ path; list it by hand", p)
		}
		return json.Marshal(p)
	}
	url := e.Source
	if !strings.Contains(url, "://") && !strings.HasPrefix(url, "git@") {
		url = "https://" + url
	}
	rs := plugin.RemoteSource{Type: "url", URL: url}
	switch {
	case e.Path != "":
		rs = plugin.RemoteSource{Type: "git-subdir", URL: url, Path: e.Path}
	case strings.HasPrefix(url, "https://github.com/"):
		repo := strings.TrimSuffix(strings.TrimPrefix(url, "https://github.com/"), ".git")
		if strings.Count(repo, "/") == 1 {
			rs = plugin.RemoteSource{Type: "github", Repo: repo}
		}
	}
	return json.Marshal(rs)
}

// foldEntryName names an entry: from its manifest when local, else from the
// last element of its path, or of its repository.
func foldEntryName(e MarketplaceEntry, configDir string) (string, error) {
	if isLocalSource(e.Source) {
		dir, err := resolveEntrySource(e.Source, configDir)
		if err != nil {
			return "", err
		}
		if e.Path != "" {
			if err := pathutil.CheckSubpath(e.Path); err != nil {
				return "", fmt.Errorf("invalid path: %w", err)
			}
			dir = filepath.Join(dir, e.Path)
		}
		if _, err := os.Stat(dir); err != nil {
			return "", fmt.Errorf("reading its name: %w", err)
		}
		if e.Type == "harness" {
			// Read-only: harness.LoadDir would run the migration chain on
			// the source, and a dry run changes nothing.
			if plugin.IsPluginDir(dir) {
				hj, err := plugin.LoadPluginJSON(dir)
				if err != nil {
					return "", err
				}
				return hj.Name, nil
			}
			if !agentplugin.IsPluginRoot(dir) {
				return "", fmt.Errorf("no harness manifest found in %s (an older layout? run `ynd migrate` on it first)", dir)
			}
			pi, err := loadPluginManifest(dir)
			if err != nil {
				return "", err
			}
			return pi.Name, nil
		}
		pi, err := loadPluginManifest(dir)
		if err != nil {
			return "", err
		}
		return pi.Name, nil
	}
	base := e.Path
	if base == "" {
		base = strings.TrimSuffix(e.Source, ".git")
	}
	base = path.Base(strings.TrimRight(filepath.ToSlash(base), "/"))
	if base == "" || base == "." || base == "/" {
		return "", fmt.Errorf("cannot derive a name from the source")
	}
	return base, nil
}
