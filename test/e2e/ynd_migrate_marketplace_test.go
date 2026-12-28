//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestYnd_Migrate verifies `ynd migrate <dir>` runs the format migration
// chain over a directory tree containing a legacy `.harness.json`,
// converting it to the modern `.agents/harness/plugin.json` layout.
//
// It is the only command that converts one: read commands refuse the tree
// and name this command instead (#406).
func TestYnd_Migrate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "legacy-tree", "harness-1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"$schema":"https://eyelock.github.io/ynh/schema/harness.schema.json","name":"legacy-1","version":"0.1.0"}`
	if err := os.WriteFile(filepath.Join(dir, ".harness.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	// -y explicitly. `ynd migrate` asks before it deletes, and promptAction
	// returns its refusing default on a pipe, so without this the command
	// declines and the test asserts against a tree nothing touched. It passed
	// in CI only because GitHub Actions exports CI=true, which migrate honours
	// as a skip-confirm; the same test failed for anyone running `make e2e`
	// locally. A test whose result depends on an ambient variable it never
	// sets is not testing the thing it names.
	mustRunYnd(t, "migrate", "-y", filepath.Dir(dir))

	if _, err := os.Stat(filepath.Join(dir, ".harness.json")); !os.IsNotExist(err) {
		t.Errorf(".harness.json should be removed after migrate, err=%v", err)
	}
	assertFileExists(t, filepath.Join(dir, ".agents/harness", "plugin.json"))
}

// TestYnd_Marketplace_Build asserts `ynd marketplace build` writes each
// vendor's marketplace index in place from the registry index, and refuses a
// build config (ynh #1067).
func TestYnd_Marketplace_Build(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, ".agents", "harness", "marketplace.json")
	if err := os.MkdirAll(filepath.Dir(index), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"name":"acme","owner":{"name":"e2e"},"plugins":[{"name":"demo","source":"./plugins/demo"}]}`
	if err := os.WriteFile(index, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	mustRunYnd(t, "marketplace", "build", index)
	for _, vendorDir := range []string{".claude-plugin", ".cursor-plugin", ".agents/plugins", ".github/plugin"} {
		assertFileExists(t, filepath.Join(root, vendorDir, "marketplace.json"))
	}

	config := filepath.Join(t.TempDir(), "marketplace.json")
	cfg := `{"name":"m","owner":{"name":"e2e"},"harnesses":[{"type":"plugin","source":"./p"}]}`
	if err := os.WriteFile(config, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := runYnd(t, "marketplace", "build", config)
	if err == nil || !strings.Contains(stderr, "ynd migrate") {
		t.Errorf("a build config must be refused naming ynd migrate, err=%v stderr=%s", err, stderr)
	}
}
