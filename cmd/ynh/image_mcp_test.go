package main

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/assembler"
)

const imageMCPHarness = `{"name":"baked","version":"0.1.0","default_vendor":"claude",` +
	`"hooks":{"on_stop":[{"command":"echo done"}]},` +
	`"env_passthrough":["BAKED_TOKEN"],` +
	`"mcp_servers":{"web":{"url":"https://example.invalid/mcp","headers":{"Authorization":"Bearer ${BAKED_TOKEN}"}}}}`

// filesUnder returns the contents of every file below dir, by relative path.
func filesUnder(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// An image layer holds hooks and the manifest but no MCP file and no expanded
// value; the run in the container composes MCP from its own environment
// (ynh #958). The build context is everything the Dockerfile copies.
func TestImageBakesHooksAndComposesMCPAtRunTime(t *testing.T) {
	isolateRun(t)
	t.Chdir(t.TempDir())
	id := installTrustedTestHarness(t, os.Getenv("YNH_HOME"), "baked", imageMCPHarness)
	t.Setenv("BAKED_TOKEN", "build-secret")

	image := t.TempDir()
	imageContextHook = func(ctx string) {
		for path, content := range filesUnder(t, ctx) {
			switch base := filepath.Base(path); base {
			case ".mcp.json", "mcp.json", "opencode.json":
				t.Errorf("the image bakes an MCP file: %s", path)
			}
			if strings.Contains(content, "build-secret") {
				t.Errorf("the image bakes the value of BAKED_TOKEN in %s", path)
			}
		}
		for _, c := range []struct{ from, to string }{
			{"harness", "harnesses/local--baked"},
			{"home", "."},
			{"vendors", "run/local--baked"},
		} {
			if err := assembler.CopyTree(filepath.Join(ctx, c.from), filepath.Join(image, c.to)); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(func() { imageContextHook = nil })
	if err := cmdImageTo([]string{id, "--dry-run"}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}

	claude := filepath.Join(image, "run", "local--baked", "claude", ".claude")
	baked := filesUnder(t, claude)
	if !strings.Contains(baked["hooks/hooks.json"], "echo done") {
		t.Errorf("no baked hook: %q", baked["hooks/hooks.json"])
	}
	if m := baked[".claude-plugin/plugin.json"]; m == "" || strings.Contains(m, "mcp") {
		t.Errorf("baked manifest = %q, want one with no MCP pointer", m)
	}

	t.Setenv("YNH_HOME", image)
	t.Setenv("BAKED_TOKEN", "run-secret")
	args := captureLaunch(t)
	if err := cmdRun([]string{id, "--", "hi"}); err != nil {
		t.Fatal(err)
	}
	ran := filesUnder(t, claude)
	if !strings.Contains(ran[".mcp.json"], "Bearer run-secret") {
		t.Errorf("MCP not composed from the run's environment: %q", ran[".mcp.json"])
	}
	if !strings.Contains(strings.Join(*args, "\n"), "web") {
		t.Errorf("the composed server is not pre-approved: %q", *args)
	}

	// Codex's manifest names the MCP file, so it is written again with it.
	t.Setenv("CODEX_HOME", t.TempDir())
	if err := cmdRun([]string{id, "-v", "codex", "--", "hi"}); err != nil {
		t.Fatal(err)
	}
	codex := filesUnder(t, filepath.Join(image, "run", "local--baked", "codex"))
	if !strings.Contains(codex[".codex-plugin/plugin.json"], ".mcp.json") {
		t.Errorf("manifest does not name the MCP file: %q", codex[".codex-plugin/plugin.json"])
	}
}
