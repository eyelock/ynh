package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

// ynd migrate folds a root build config into the registry index (ynh #395,
// M3). Every target is under t.TempDir().

// foldFixture is a repository root holding a build config with one harness
// (named export-test by its manifest) and one plugin (my-tool).
func foldFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	src, _ := filepath.Abs(filepath.Join("..", "..", "testdata", "export-harness"))
	if err := os.MkdirAll(filepath.Join(root, "harnesses"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(src, filepath.Join(root, "harnesses", "david")); err != nil {
		t.Fatal(err)
	}
	pm := filepath.Join(root, "plugins", "my-tool", ".claude-plugin")
	if err := os.MkdirAll(pm, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestJSON(t, filepath.Join(pm, "plugin.json"), map[string]any{"name": "my-tool", "version": "0.2.0"})
	writeTestJSON(t, filepath.Join(root, "marketplace.json"), map[string]any{
		"name":        "cfg-market",
		"owner":       map[string]string{"name": "tester"},
		"description": "from the build config",
		"harnesses": []map[string]string{
			{"type": "harness", "source": "./harnesses/david", "description": "overridden", "version": "9.9.9"},
			{"type": "plugin", "source": "./plugins/my-tool"},
			{"type": "plugin", "source": "github.com/acme/tools", "path": "packages/remote-tool"},
		},
	})
	return root
}

func runMigrate(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	var err error
	withStdout(t, &out, func() { err = cmdMigrate(args) })
	return out.String(), err
}

func TestMigrate_BuildConfig_CreatesTheIndexWhenThereIsNone(t *testing.T) {
	root := foldFixture(t)
	if out, err := runMigrate(t, "-y", root); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "marketplace.json")); !os.IsNotExist(err) {
		t.Errorf("the build config was not removed: %v", err)
	}
	mj, err := plugin.LoadMarketplaceJSON(root)
	if err != nil {
		t.Fatal(err)
	}
	if mj.Name != "cfg-market" || mj.Owner == nil || mj.Owner.Name != "tester" || mj.Metadata == nil || mj.Metadata.Description != "from the build config" {
		t.Errorf("index header: %+v", mj)
	}
	if len(mj.Harnesses) != 1 || mj.Harnesses[0].Name != "export-test" || mj.Harnesses[0].Description != "overridden" || mj.Harnesses[0].Version != "9.9.9" {
		t.Errorf("harnesses: %+v", mj.Harnesses)
	}
	if p, _ := mj.Harnesses[0].SourcePath(); p != "./harnesses/david" {
		t.Errorf("harness source = %q", p)
	}
	if len(mj.Plugins) != 2 || mj.Plugins[0].Name != "my-tool" {
		t.Fatalf("plugins: %+v", mj.Plugins)
	}
	r, ok := mj.Plugins[1].SourceRemote()
	if !ok || mj.Plugins[1].Name != "remote-tool" || r.Type != "git-subdir" || r.URL != "https://github.com/acme/tools" || r.Path != "packages/remote-tool" {
		t.Errorf("remote plugin: %+v %+v", mj.Plugins[1], r)
	}
	if issues := lintMarketplaceFile(plugin.MarketplacePath(root)); len(issues) != 0 {
		t.Errorf("the folded index does not validate: %+v", issues)
	}
}

func TestMigrate_BuildConfig_FoldsIntoAnExistingIndex(t *testing.T) {
	root := foldFixture(t)
	existing := map[string]any{
		"name":  "existing",
		"owner": map[string]string{"name": "keeper"},
		"harnesses": []map[string]any{
			{"name": "export-test", "source": "./harnesses/david", "description": "kept"},
			{"name": "other", "source": map[string]string{"type": "github", "repo": "acme/other"}},
		},
	}
	writeTestJSON(t, plugin.MarketplacePath(root), existing)

	if out, err := runMigrate(t, "-y", root); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
	mj, err := plugin.LoadMarketplaceJSON(root)
	if err != nil {
		t.Fatal(err)
	}
	if mj.Name != "existing" || mj.Owner.Name != "keeper" {
		t.Errorf("the existing header was replaced: %+v", mj)
	}
	if len(mj.Harnesses) != 2 || mj.Harnesses[0].Description != "kept" {
		t.Errorf("an entry already listed with the same source was changed or duplicated: %+v", mj.Harnesses)
	}
	if len(mj.Plugins) != 2 {
		t.Errorf("plugins: %+v", mj.Plugins)
	}
	// Run again: nothing left to fold.
	out, err := runMigrate(t, "-y", root)
	if err != nil || !strings.Contains(out, "Nothing to migrate.") {
		t.Errorf("second run: %v\n%s", err, out)
	}
}

func TestMigrate_BuildConfig_ConflictingNameRefusesAndChangesNothing(t *testing.T) {
	root := foldFixture(t)
	writeTestJSON(t, plugin.MarketplacePath(root), map[string]any{
		"name":  "existing",
		"owner": map[string]string{"name": "keeper"},
		"harnesses": []map[string]any{
			{"name": "export-test", "source": "./somewhere/else"},
		},
	})
	before, _ := os.ReadFile(plugin.MarketplacePath(root))

	out, err := runMigrate(t, "-y", root)
	if err == nil || !strings.Contains(err.Error(), `"export-test"`) || !strings.Contains(err.Error(), "refusing to fold") {
		t.Fatalf("want a refusal naming export-test, got %v\n%s", err, out)
	}
	after, _ := os.ReadFile(plugin.MarketplacePath(root))
	if string(before) != string(after) {
		t.Errorf("the index changed on a refusal")
	}
	if _, err := os.Stat(filepath.Join(root, "marketplace.json")); err != nil {
		t.Errorf("the build config was removed on a refusal: %v", err)
	}
}

func TestMigrate_BuildConfig_DryRunChangesNothing(t *testing.T) {
	root := foldFixture(t)
	out, err := runMigrate(t, "--dry-run", root)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	for _, want := range []string{"would be folded", "3 added", "Dry run: nothing was changed."} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run output missing %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "marketplace.json")); err != nil {
		t.Errorf("dry run removed the build config: %v", err)
	}
	if plugin.IsRegistryDir(root) {
		t.Errorf("dry run wrote an index")
	}
}

func TestMigrate_BuildConfig_HarnessOutsideHarnessRootRefuses(t *testing.T) {
	root := foldFixture(t)
	writeTestJSON(t, plugin.MarketplacePath(root), map[string]any{
		"name":      "existing",
		"owner":     map[string]string{"name": "keeper"},
		"metadata":  map[string]string{"harnessRoot": "./ynh"},
		"harnesses": []map[string]any{{"name": "a", "source": "./a"}},
	})
	_, err := runMigrate(t, "-y", root)
	if err == nil || !strings.Contains(err.Error(), "harnessRoot") {
		t.Errorf("want a harnessRoot refusal, got %v", err)
	}
}

func TestMarketplaceBuild_BuildConfigWarnsAndStillBuilds(t *testing.T) {
	configFile := setupMarketplaceTest(t)
	outputDir := t.TempDir()
	var stderr bytes.Buffer
	if err := cmdMarketplaceBuild([]string{configFile, "-o", outputDir}, &stderr); err != nil {
		t.Fatalf("build: %v", err)
	}
	for _, want := range []string{"warning:", "ynd migrate", "this release only"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("warning missing %q:\n%s", want, stderr.String())
		}
	}
	assertExists(t, filepath.Join(outputDir, "plugins", "export-test"))
}

func TestMarketplaceBuild_RegistryIndexDoesNotWarn(t *testing.T) {
	root := foldFixture(t)
	if _, err := runMigrate(t, "-y", root); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	_ = cmdMarketplaceBuild([]string{plugin.MarketplacePath(root), "-v", "claude"}, &stderr)
	if strings.Contains(stderr.String(), "ynd migrate") {
		t.Errorf("a registry index build warned about the build config:\n%s", stderr.String())
	}
}

// A legacy registry.json beside a build config, with no index yet: the chain
// converts registry.json (and deletes it), so the fold must be planned
// against the converted index. Planned against the empty disk it overwrote the
// converted index and lost every legacy entry, exiting 0 (ynw-xx6ia).
func writeLegacyRegistry(t *testing.T, root string, entries ...map[string]string) {
	t.Helper()
	writeTestJSON(t, filepath.Join(root, "registry.json"), map[string]any{
		"name":    "eyelock",
		"entries": entries,
	})
}

func TestMigrate_BuildConfig_KeepsALegacyRegistrysEntries(t *testing.T) {
	root := foldFixture(t)
	writeLegacyRegistry(t, root, map[string]string{"name": "legacy-one", "repo": "github.com/eyelock/legacy-one"})

	if out, err := runMigrate(t, "-y", root); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "registry.json")); !os.IsNotExist(err) {
		t.Errorf("registry.json was not converted away: %v", err)
	}
	mj, err := plugin.LoadMarketplaceJSON(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range mj.Harnesses {
		names = append(names, e.Name)
	}
	for _, e := range mj.Plugins {
		names = append(names, e.Name)
	}
	got := strings.Join(names, ",")
	for _, want := range []string{"legacy-one", "export-test", "my-tool", "remote-tool"} {
		if !strings.Contains(got, want) {
			t.Errorf("index lost %q: has %s", want, got)
		}
	}
	if mj.Name != "eyelock" {
		t.Errorf("the legacy registry's name was replaced: %q", mj.Name)
	}
}

func TestMigrate_BuildConfig_ChecksNamesAgainstALegacyRegistrysEntries(t *testing.T) {
	root := foldFixture(t)
	// my-tool is also in the legacy registry, from a different source.
	writeLegacyRegistry(t, root, map[string]string{"name": "my-tool", "repo": "github.com/eyelock/other-tool"})
	before, err := os.ReadFile(filepath.Join(root, "registry.json"))
	if err != nil {
		t.Fatal(err)
	}

	out, err := runMigrate(t, "-y", root)
	if err == nil || !strings.Contains(err.Error(), "my-tool") {
		t.Fatalf("a name clash with a legacy entry must refuse, got err=%v\n%s", err, out)
	}
	after, rerr := os.ReadFile(filepath.Join(root, "registry.json"))
	if rerr != nil || string(after) != string(before) {
		t.Errorf("registry.json was changed or removed by a refused migrate: %v", rerr)
	}
	if _, err := os.Stat(filepath.Join(root, "marketplace.json")); err != nil {
		t.Errorf("the build config was removed by a refused migrate: %v", err)
	}
	if plugin.IsRegistryDir(root) {
		t.Error("a refused migrate wrote an index")
	}
}

func TestMigrate_BuildConfig_DryRunShowsTheLegacyEntriesAndChangesNothing(t *testing.T) {
	root := foldFixture(t)
	writeLegacyRegistry(t, root, map[string]string{"name": "legacy-one", "repo": "github.com/eyelock/legacy-one"})
	out, err := runMigrate(t, "--dry-run", root)
	if err != nil {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	// The fold lands in the converted index, not in a new one.
	if !strings.Contains(out, "into the registry index") || strings.Contains(out, "a new registry index") {
		t.Errorf("the dry run plans a new index over the converted one:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, "registry.json")); err != nil {
		t.Errorf("dry run removed registry.json: %v", err)
	}
	if plugin.IsRegistryDir(root) {
		t.Error("dry run wrote an index")
	}
}

// The fold's own guard: a fold planned as a new index never overwrites one
// that is there when it is applied, and keeps the build config.
func TestBuildConfigFold_ApplyNeverOverwritesAnIndexItDidNotPlanFor(t *testing.T) {
	root := foldFixture(t)
	fold, err := planBuildConfigFold(root)
	if err != nil || fold == nil || !fold.result.Created {
		t.Fatalf("plan: %v %+v", err, fold)
	}
	// An index appears between planning and applying.
	writeTestJSON(t, filepath.Join(root, ".agents", "harness", "marketplace.json"), map[string]any{
		"name": "someone-elses", "owner": map[string]string{"name": "x"}, "harnesses": []any{},
	})
	before, _ := os.ReadFile(plugin.MarketplacePath(root))

	if err := fold.apply(); err == nil {
		t.Fatal("apply overwrote an index it did not plan for")
	}
	after, _ := os.ReadFile(plugin.MarketplacePath(root))
	if string(after) != string(before) {
		t.Error("the index was changed")
	}
	if _, err := os.Stat(filepath.Join(root, "marketplace.json")); err != nil {
		t.Errorf("the build config was removed: %v", err)
	}
}

// With no config there is nothing to deprecate: only the error (ynh #1316).
func TestMarketplaceBuild_NoConfigDoesNotWarn(t *testing.T) {
	t.Chdir(t.TempDir())
	var stderr bytes.Buffer
	err := cmdMarketplaceBuild(nil, &stderr)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want a missing marketplace.json", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want nothing", stderr.String())
	}
}
