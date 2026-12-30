package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A harness's tools.deny reaches each vendor's launch in the form that vendor
// supports (docs/tool-deny.md): the vendor CLI is stood in by captureLaunch,
// which records the arguments the vendor would be started with.
func TestRun_ToolsDenyReachesVendor(t *testing.T) {
	cases := []struct {
		vendor  string
		args    []string // must appear, in order, in the launch
		openEnv string   // OPENCODE_CONFIG_CONTENT must hold this
		absent  bool     // no deny argument at all
		deny    string   // tools.deny entries as JSON; default ["Agent"]
	}{
		{vendor: "claude", args: []string{"--disallowedTools=Agent"}},
		{vendor: "opencode", args: []string{"--standalone"}, openEnv: `"task":"deny"`},
		{vendor: "codex", absent: true},
		{vendor: "codex", deny: `["Bash"]`, args: []string{"--disable", "shell_tool"}},
		{vendor: "cursor", absent: true},
		{vendor: "copilot", absent: true}, // Copilot documents no deny for a subagent
	}
	for _, c := range cases {
		deny := c.deny
		if deny == "" {
			deny = `["Agent"]`
		}
		manifest := `{"name":"h","version":"0.1.0","tools":{"deny":` + deny + `}}`
		t.Run(c.vendor+deny, func(t *testing.T) {
			isolateRun(t)
			t.Setenv("OPENCODE_CONFIG_CONTENT", "")
			_ = os.Unsetenv("OPENCODE_CONFIG_CONTENT")
			work := t.TempDir()
			dir := filepath.Join(work, "h")
			if err := os.MkdirAll(filepath.Join(dir, ".agents/harness"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, ".agents/harness/plugin.json"), []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(work)
			if c.vendor == "codex" || c.vendor == "cursor" {
				if err := cmdRun([]string{dir, "-v", c.vendor, "--install"}); err != nil {
					t.Fatalf("--install: %v", err)
				}
			}
			args := captureLaunch(t)
			if err := cmdRun([]string{dir, "-v", c.vendor}); err != nil {
				t.Fatal(err)
			}
			joined := strings.Join(*args, " ")
			if c.absent {
				if strings.Contains(joined, "Agent") || strings.Contains(joined, "isallowed") || strings.Contains(joined, "deny-tool") {
					t.Errorf("%s must be passed no deny, got %q", c.vendor, *args)
				}
				return
			}
			for _, a := range c.args {
				if !slices.Contains(*args, a) {
					t.Errorf("%s: %q missing from %q", c.vendor, a, *args)
				}
			}
			if c.openEnv != "" && !strings.Contains(os.Getenv("OPENCODE_CONFIG_CONTENT"), c.openEnv) {
				t.Errorf("OPENCODE_CONFIG_CONTENT = %q, want %s", os.Getenv("OPENCODE_CONFIG_CONTENT"), c.openEnv)
			}
		})
	}
}

// Each scoped entry a vendor widens gets one stderr line from `ynh run`.
func TestRun_ToolsDenyWidenedIsNamed(t *testing.T) {
	for vendorName, want := range map[string]string{
		"codex":    `ynh: tools.deny "Read(.env)" is not enforced on codex`,
		"opencode": `ynh: tools.deny "Read(.env)" is widened on opencode: the whole read action is denied`,
		"copilot":  `ynh: tools.deny "Read(.env)" is widened on copilot: every read is denied`,
	} {
		t.Run(vendorName, func(t *testing.T) {
			isolateRun(t)
			t.Setenv("OPENCODE_CONFIG_CONTENT", "")
			_ = os.Unsetenv("OPENCODE_CONFIG_CONTENT")
			work := t.TempDir()
			dir := filepath.Join(work, "h")
			if err := os.MkdirAll(filepath.Join(dir, ".agents/harness"), 0o755); err != nil {
				t.Fatal(err)
			}
			manifest := `{"name":"h","version":"0.1.0","tools":{"deny":["Bash(git push:*)","Read(.env)"]}}`
			if err := os.WriteFile(filepath.Join(dir, ".agents/harness/plugin.json"), []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(work)
			if vendorName == "codex" {
				if err := cmdRun([]string{dir, "-v", vendorName, "--install"}); err != nil {
					t.Fatalf("--install: %v", err)
				}
			}
			captureLaunch(t)
			stderr := captureStderr(t, func() {
				if err := cmdRun([]string{dir, "-v", vendorName}); err != nil {
					t.Error(err)
				}
			})
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr missing %q:\n%s", want, stderr)
			}
			widenedBash := strings.Count(stderr, `tools.deny "Bash(git push:*)" is widened on `+vendorName)
			if wantBash := map[string]int{"codex": 1, "opencode": 1, "copilot": 0}[vendorName]; widenedBash != wantBash {
				t.Errorf("Bash widened lines = %d, want %d:\n%s", widenedBash, wantBash, stderr)
			}
		})
	}
}

// A per-server tools.deny on a server an included harness declares reaches
// the launch, since the denies are read from the composed servers the run
// launches and not from the root's own.
func TestRun_IncludedServerToolsDenyReachesVendor(t *testing.T) {
	isolateRun(t)
	work := t.TempDir()
	inc := filepath.Join(work, "inc")
	root := filepath.Join(work, "root")
	for dir, manifest := range map[string]string{
		inc:  `{"name":"inc","version":"0.1.0","mcp_servers":{"gh":{"command":"gh-mcp","tools":{"deny":["merge_pull_request"]}}}}`,
		root: `{"name":"root","version":"0.1.0","includes":[{"local":"` + inc + `"}]}`,
	} {
		if err := os.MkdirAll(filepath.Join(dir, ".agents/harness"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".agents/harness/plugin.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(work)
	args := captureLaunch(t)
	if err := cmdRun([]string{root, "-v", "claude"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(*args, "--disallowedTools=mcp__plugin_root_gh__merge_pull_request") {
		t.Errorf("the included server's deny is missing from %q", *args)
	}
}

// Under MCP isolation Claude Code names the harness's server tools
// mcp__<server>__<tool>, so a deny must carry that name, or the denied tool
// stays available (GHSA-ghpx-6wgq-f88h). Without isolation it must not: that
// name is then the user's own server.
func TestRun_ToolsDenyHoldsUnderMCPIsolation(t *testing.T) {
	const server = `"command":"gh-mcp"`
	const filtered = `"mcp_servers":{"git.hub":{` + server + `,"tools":{"deny":["merge"]}}}`
	const topLevel = `"mcp_servers":{"git.hub":{` + server + `}},"tools":{"deny":["mcp__plugin_h_git_hub__merge"]}`
	const plain = "mcp__git_hub__merge"
	tests := []struct {
		name, manifest string
		args           []string
		isolated       bool
	}{
		{"flag", filtered, []string{"--isolated-mcp"}, true},
		{"mcp_isolation", filtered + `,"mcp_isolation":true`, nil, true},
		{"profile mcp_isolation", filtered + `,"profiles":{"p":{"mcp_isolation":true}}`, []string{"--profile", "p"}, true},
		{"top-level deny, flag", topLevel, []string{"--isolated-mcp"}, true},
		{"top-level deny, mcp_isolation", topLevel + `,"mcp_isolation":true`, nil, true},
		{"not isolated", filtered, nil, false},
		{"top-level deny, not isolated", topLevel, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateRun(t)
			dir := filepath.Join(t.TempDir(), "h")
			if err := os.MkdirAll(filepath.Join(dir, ".agents/harness"), 0o755); err != nil {
				t.Fatal(err)
			}
			manifest := `{"name":"h","version":"0.1.0",` + tt.manifest + `}`
			if err := os.WriteFile(filepath.Join(dir, ".agents/harness/plugin.json"), []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(t.TempDir())
			args := captureLaunch(t)
			if err := cmdRun(append([]string{dir, "-v", "claude"}, tt.args...)); err != nil {
				t.Fatal(err)
			}
			var denied []string
			for _, a := range *args {
				if rules, ok := strings.CutPrefix(a, "--disallowedTools="); ok {
					denied = append(denied, strings.Split(rules, ",")...)
				}
			}
			if !slices.Contains(denied, "mcp__plugin_h_git_hub__merge") {
				t.Errorf("the plugin-form deny is missing from %q", *args)
			}
			if got := slices.Contains(denied, plain); got != tt.isolated {
				t.Errorf("%s denied = %v, want %v: %q", plain, got, tt.isolated, *args)
			}
		})
	}
}

// The servers ynh adds itself are in the same isolated config, so a plugin-form
// deny of one of their tools needs the isolated name too.
func TestRun_ToolsDenyOfYnhServersHoldsUnderMCPIsolation(t *testing.T) {
	for server, tool := range map[string]string{
		"ynh-delegates": "delegate_cancel",
		"ynh-inbox":     "inbox_take",
		"ynh-parent":    "ask_parent",
	} {
		for _, isolated := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s isolated=%v", server, isolated), func(t *testing.T) {
				isolateRun(t)
				dir := filepath.Join(t.TempDir(), "h")
				if err := os.MkdirAll(filepath.Join(dir, ".agents/harness"), 0o755); err != nil {
					t.Fatal(err)
				}
				pluginForm := "mcp__plugin_h_" + server + "__" + tool
				manifest := `{"name":"h","version":"0.1.0","tools":{"deny":["` + pluginForm + `"]}}`
				if err := os.WriteFile(filepath.Join(dir, ".agents/harness/plugin.json"), []byte(manifest), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Chdir(t.TempDir())
				args := captureLaunch(t)
				run := []string{dir, "-v", "claude"}
				want := "--disallowedTools=" + pluginForm
				if isolated {
					run = append(run, "--isolated-mcp")
					want += ",mcp__" + server + "__" + tool
				}
				if err := cmdRun(run); err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(*args, want) {
					t.Errorf("want %s in %q", want, *args)
				}
			})
		}
	}
}

// captureStderr returns what f writes to os.Stderr.
func captureStderr(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = old })
	out := make(chan []byte)
	go func() {
		b, _ := io.ReadAll(r)
		out <- b
	}()
	f()
	os.Stderr = old
	_ = w.Close()
	return string(<-out)
}
