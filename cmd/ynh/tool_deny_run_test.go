package main

import (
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
