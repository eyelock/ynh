package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A per-server tools.deny reaches the vendor as mcp__server__tool, and a
// per-server tools.allow is Copilot's "tools" field and named on stderr
// elsewhere (docs/tool-deny.md).
func TestRun_MCPServerToolDenyReachesVendor(t *testing.T) {
	manifest := `{"name":"h","version":"0.1.0","mcp_servers":{"github":{"url":"https://example.invalid/mcp","tools":{"deny":["merge_pull_request","push_files"]}}}}`
	cases := []struct {
		vendor string
		args   []string
	}{
		{"claude", []string{"--disallowedTools=mcp__plugin_h_github__merge_pull_request,mcp__plugin_h_github__push_files"}},
		{"copilot", []string{"--deny-tool", "github(merge_pull_request)", "github(push_files)"}},
	}
	for _, c := range cases {
		t.Run(c.vendor, func(t *testing.T) {
			isolateRun(t)
			work := t.TempDir()
			dir := filepath.Join(work, "h")
			if err := os.MkdirAll(filepath.Join(dir, ".agents/harness"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, ".agents/harness/plugin.json"), []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(work)
			args := captureLaunch(t)
			if err := cmdRun([]string{dir, "-v", c.vendor}); err != nil {
				t.Fatal(err)
			}
			joined := strings.Join(*args, " ")
			for _, a := range c.args {
				if !slices.Contains(*args, a) && !strings.Contains(joined, a) {
					t.Errorf("%s: %q missing from %q", c.vendor, a, *args)
				}
			}
		})
	}
}
