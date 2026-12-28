package exporter

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

// A merged export is one plugin root that every vendor reads. Each vendor's manifest names its own hooks file in its own format,
// and there is no shared hooks/hooks.json for one vendor to read another's
// format from (#468, #469).
func TestExportMerged_EachVendorNamesItsOwnHooksFile(t *testing.T) {
	dir := t.TempDir()
	harnessDir := filepath.Join(dir, "harnesses", "hooked")
	if err := os.MkdirAll(filepath.Join(harnessDir, plugin.PluginDir), 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, filepath.Join(harnessDir, plugin.PluginDir, plugin.PluginFile), map[string]any{
		"name":    "hooked",
		"version": "0.1.0",
		"hooks": map[string]any{
			"before_tool": []any{map[string]string{"matcher": "Bash", "command": "echo before"}},
		},
	})
	pkg := t.TempDir()
	if _, err := Export(ExportOptions{SourceDir: harnessDir, OutputDir: pkg, Vendors: []string{"claude", "codex", "cursor"}, Mode: ModeMerged}); err != nil {
		t.Fatalf("export: %v", err)
	}

	assertFileNotExists(t, filepath.Join(pkg, "hooks", "hooks.json"))
	assertFileNotExists(t, filepath.Join(pkg, ".claude", "hooks", "hooks.json"))
	assertFileNotExists(t, filepath.Join(pkg, ".codex", "hooks.json"))
	assertFileNotExists(t, filepath.Join(pkg, ".cursor", "hooks.json"))

	for _, tt := range []struct {
		manifest, hookFile, event string
	}{
		{".claude-plugin/plugin.json", "hooks/claude.json", "PreToolUse"},
		{".codex-plugin/plugin.json", "hooks/codex.json", "PreToolUse"},
		{".cursor-plugin/plugin.json", "hooks/cursor.json", "preToolUse"},
	} {
		var m struct {
			Hooks string `json:"hooks"`
		}
		readJSON(t, filepath.Join(pkg, tt.manifest), &m)
		if m.Hooks != "./"+tt.hookFile {
			t.Errorf("%s hooks = %q, want %q", tt.manifest, m.Hooks, "./"+tt.hookFile)
		}
		var doc struct {
			Hooks map[string]json.RawMessage `json:"hooks"`
		}
		readJSON(t, filepath.Join(pkg, tt.hookFile), &doc)
		if _, ok := doc.Hooks[tt.event]; !ok || len(doc.Hooks) != 1 {
			t.Errorf("%s events = %v, want only %s", tt.hookFile, doc.Hooks, tt.event)
		}
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("parsing %s: %v", path, err)
	}
}
