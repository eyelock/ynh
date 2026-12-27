package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/marketplace"
)

// writeBuildConfig creates an old build config and its one source in a temp
// dir.
func writeBuildConfig(t *testing.T) (configFile string) {
	t.Helper()
	tmp := t.TempDir()
	manifestDir := filepath.Join(tmp, "harnesses", "demo", ".agents", "harness")
	if err := os.MkdirAll(manifestDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestJSON(t, filepath.Join(manifestDir, "plugin.json"), map[string]any{"name": "demo", "version": "0.1.0"})
	configFile = filepath.Join(tmp, "marketplace.json")
	writeTestJSON(t, configFile, map[string]any{
		"name":      "test-marketplace",
		"owner":     map[string]string{"name": "test"},
		"harnesses": []map[string]string{{"type": "harness", "source": "./harnesses/demo"}},
	})
	return configFile
}

// A build config, given or found at the root, is refused with the line that
// names `ynd migrate`, and nothing is built (ynh #1067).
func TestCmdMarketplaceBuild_RefusesABuildConfig(t *testing.T) {
	tests := []struct {
		name  string
		given bool
		flags []string
	}{
		{name: "given", given: true},
		{name: "found at the root"},
		{name: "with the old flags", given: true, flags: []string{"--clean", "-y", "--format", "agent-plugin"}},
		{name: "with a vendor", flags: []string{"-v", "claude"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configFile := writeBuildConfig(t)
			root := filepath.Dir(configFile)
			t.Chdir(root)
			out := filepath.Join(root, "dist")
			if err := os.MkdirAll(out, 0o755); err != nil {
				t.Fatal(err)
			}
			keep := filepath.Join(out, "keep.txt")
			if err := os.WriteFile(keep, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}

			args := append([]string{"-o", out}, tt.flags...)
			if tt.given {
				args = append(args, configFile)
			}
			var stderr bytes.Buffer
			err := cmdMarketplaceBuild(args, &stderr)
			if err == nil || !strings.Contains(err.Error(), marketplace.BuildConfigRefusal) || !strings.Contains(err.Error(), "ynd migrate") {
				t.Fatalf("err = %v, want the build config refusal", err)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want nothing", stderr.String())
			}
			entries, err := os.ReadDir(out)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 {
				t.Errorf("a refused build wrote to or emptied -o: %v", entries)
			}
			for _, rel := range []string{".claude-plugin", ".cursor-plugin", ".github", ".agents", "plugins"} {
				if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
					t.Errorf("%s was built", rel)
				}
			}
		})
	}
}

// A build config left at the repository root is refused even when a registry
// index is there to build from.
func TestCmdMarketplaceBuild_RefusesABuildConfigBesideAnIndex(t *testing.T) {
	for _, given := range []bool{false, true} {
		t.Run(fmt.Sprintf("index given=%v", given), func(t *testing.T) {
			root := filepath.Dir(writeBuildConfig(t))
			t.Chdir(root)
			index := filepath.Join(".agents", "harness", "marketplace.json")
			if err := os.MkdirAll(filepath.Dir(index), 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestJSON(t, index, map[string]any{"name": "x", "owner": map[string]string{"name": "o"}})

			var args []string
			if given {
				args = []string{index}
			}
			var stderr bytes.Buffer
			err := cmdMarketplaceBuild(args, &stderr)
			if err == nil || !strings.Contains(err.Error(), marketplace.BuildConfigRefusal) {
				t.Fatalf("err = %v, want the build config refusal", err)
			}
			if _, err := os.Stat(".claude-plugin"); err == nil {
				t.Error("an index was built")
			}
		})
	}
}

// With neither an index nor a build config there is only the missing-file
// error: nothing about a build config (ynh #1316).
func TestCmdMarketplaceBuild_NothingToRead(t *testing.T) {
	t.Chdir(t.TempDir())
	var stderr bytes.Buffer
	err := cmdMarketplaceBuild(nil, &stderr)
	if err == nil || !strings.Contains(err.Error(), "no registry index") || strings.Contains(err.Error(), "ynd migrate") {
		t.Errorf("err = %v, want a missing registry index", err)
	}
	err = cmdMarketplaceBuild([]string{"nope.json"}, &stderr)
	if !errors.Is(err, fs.ErrNotExist) || strings.Contains(err.Error(), "ynd migrate") {
		t.Errorf("err = %v, want a missing file", err)
	}
}

// A file that is neither a registry index in its manifest directory nor a
// build config is refused without building.
func TestCmdMarketplaceBuild_NotARegistryIndex(t *testing.T) {
	t.Chdir(t.TempDir())
	writeTestJSON(t, "other.json", map[string]any{"name": "x"})
	err := cmdMarketplaceBuild([]string{"other.json"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "not a registry index") {
		t.Errorf("err = %v", err)
	}
}

func TestCmdMarketplaceMissingSubcommand(t *testing.T) {
	err := cmdMarketplace([]string{})
	if err == nil {
		t.Fatal("expected error for missing subcommand")
	}
}

func TestCmdMarketplaceUnknownSubcommand(t *testing.T) {
	err := cmdMarketplace([]string{"destroy"})
	if err == nil {
		t.Fatal("expected error for unknown subcommand")
	}
	if !strings.Contains(err.Error(), "unknown marketplace subcommand") {
		t.Errorf("error = %q", err.Error())
	}
}

func writeTestJSON(t *testing.T, path string, v any) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// The guard at marketplace.go skipped only vendor.Get validation — which would
// have passed, since codex is a registered adapter — while codex stayed in
// vendorList and reached Build regardless. Codex's manifest dir is
// .agents/plugins, so it genuinely got an index all along.
//
// The code said one thing, did another, and docs/ynd.md said a third. This
// asserts what actually happens.
// --clean and --format belonged to the content build; a registry index refuses
// them and writes nothing.
func TestCmdMarketplaceBuild_RegistryIndexRefusesContentFlags(t *testing.T) {
	root := t.TempDir()
	idxDir := filepath.Join(root, ".agents", "harness")
	if err := os.MkdirAll(idxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestJSON(t, filepath.Join(idxDir, "marketplace.json"), map[string]any{
		"name":    "acme",
		"owner":   map[string]string{"name": "Acme"},
		"plugins": []map[string]string{{"name": "formatter", "source": "./plugins/formatter"}},
	})
	t.Chdir(root)
	for _, args := range [][]string{{"--clean"}, {"--format", "vendor"}} {
		err := cmdMarketplaceBuild(args, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "not supported") {
			t.Errorf("%v: err = %v", args, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".claude-plugin")); err == nil {
		t.Error("a refused build wrote an index")
	}
	err := cmdMarketplaceBuild([]string{"-v", "bogus"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("unknown vendor: err = %v", err)
	}
}

// With no argument, `ynd marketplace build` reads the manifest directory's
// registry index and writes each vendor's index in place, beside it at the
// repository root, building no content (ynh #395, M1, D3).
func TestCmdMarketplaceBuild_NoArgumentReadsTheRegistryIndex(t *testing.T) {
	root := t.TempDir()
	idxDir := filepath.Join(root, ".agents", "harness")
	if err := os.MkdirAll(idxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"$schema":"https://eyelock.github.io/ynh/schema/marketplace.schema.json","name":"acme","owner":{"name":"Acme"},
	"harnesses":[{"name":"reviewer","source":"./harnesses/reviewer"},{"name":"remote-reviewer","source":{"type":"github","repo":"github.com/acme/harnesses","path":"reviewer"}}],
	"plugins":[{"name":"formatter","source":{"type":"github","repo":"github.com/acme/formatter"}}]}`
	if err := os.WriteFile(filepath.Join(idxDir, "marketplace.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	t.Setenv("YNH_HOME", t.TempDir())

	// Codex lists local plugins only, so the formatter is refused there: name
	// the vendors that carry both.
	if err := cmdMarketplace([]string{"build", "-v", "claude,cursor,copilot"}); err != nil {
		t.Fatalf("build: %v", err)
	}
	for _, rel := range []string{".claude-plugin", ".cursor-plugin", ".github/plugin"} {
		assertExists(t, filepath.Join(root, rel, "marketplace.json"))
	}
	for _, rel := range []string{"plugins", "dist", "README.md", ".git"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			t.Errorf("%s was built: a registry index builds no content", rel)
		}
	}
	claude, _ := os.ReadFile(filepath.Join(root, ".claude-plugin", "marketplace.json"))
	if !strings.Contains(string(claude), `"repo": "acme/formatter"`) || strings.Contains(string(claude), "reviewer") {
		t.Errorf("claude index:\n%s", claude)
	}

	// All vendors by default: Codex refuses the remote plugin, naming it.
	err := cmdMarketplace([]string{"build"})
	if err == nil || !strings.Contains(err.Error(), `"formatter"`) || !strings.Contains(err.Error(), "codex") {
		t.Errorf("err = %v, want a refusal naming the entry and the vendor", err)
	}
}
