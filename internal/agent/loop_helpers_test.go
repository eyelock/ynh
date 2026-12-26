package agent

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/vendor"
)

func TestDirOf(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"/abs/path/file.txt", "/abs/path"},
		{"rel/path/file", "rel/path"},
		{"file", "."},
		{"", "."},
		{`win\path\file`, `win\path`},
	}
	for _, c := range cases {
		if got := dirOf(c.in); got != c.want {
			t.Errorf("dirOf(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestResolveYNHBinary_OverrideWins(t *testing.T) {
	got, err := resolveYNHBinary("/custom/ynh")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/custom/ynh" {
		t.Errorf("expected /custom/ynh, got %q", got)
	}
}

func TestResolveYNHBinary_FallsBackToExecutable(t *testing.T) {
	got, err := resolveYNHBinary("")
	if err != nil {
		t.Fatal(err)
	}
	if got == "" {
		t.Error("expected non-empty path")
	}
}

func TestOpenTrajectory_Stdout(t *testing.T) {
	var buf bytes.Buffer
	w, cleanup, err := openTrajectory("-", &buf, false)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if w == nil {
		t.Fatal("expected non-nil writer")
	}
}

func TestOpenTrajectory_File(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "traj.jsonl")
	w, cleanup, err := openTrajectory(path, io.Discard, false)
	if err != nil {
		t.Fatalf("openTrajectory: %v", err)
	}
	defer cleanup()
	if w == nil {
		t.Fatal("expected non-nil writer")
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("expected file created: %v", err)
	}
}

func TestOpenTrajectory_BadPath(t *testing.T) {
	_, _, err := openTrajectory("/no/such/dir/traj.jsonl", io.Discard, false)
	if err == nil {
		t.Error("expected error opening file in nonexistent dir")
	}
}

func TestNewSessionID_NonEmptyAndUnique(t *testing.T) {
	a := newSessionID()
	b := newSessionID()
	if a == "" || b == "" {
		t.Fatal("session id should be non-empty")
	}
	if a == b {
		t.Errorf("session ids should be unique, got %q twice", a)
	}
	if len(a) != 16 {
		t.Errorf("expected 16-char hex, got %d chars: %q", len(a), a)
	}
}

func TestAssembleHarness_UnknownBackend(t *testing.T) {
	h := &harness.Harness{Name: "x", Dir: t.TempDir()}
	_, _, _, _, err := assembleHarness(h, "no-such-vendor", harness.Selection{}, nil, "", nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "vendor") {
		t.Errorf("error should mention vendor: %v", err)
	}
}

// gitAutoCommit is FS- and exec-heavy but cheap to exercise end-to-end.
func TestGitAutoCommit_NothingToCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	// Configure committer to avoid `commit` failing in CI environments.
	_ = exec.Command("git", "-C", dir, "config", "user.email", "x@example.com").Run()
	_ = exec.Command("git", "-C", dir, "config", "user.name", "x").Run()

	// First call: nothing to commit → silently succeeds.
	if err := gitAutoCommit(dir, 1); err != nil {
		t.Errorf("expected nil on empty repo, got %v", err)
	}
}

func TestGitAutoCommit_CommitsChanges(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "x@example.com"},
		{"config", "user.name", "x"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := gitAutoCommit(dir, 2); err != nil {
		t.Fatalf("gitAutoCommit: %v", err)
	}
	// Verify a commit landed.
	out, err := exec.Command("git", "-C", dir, "log", "--oneline").CombinedOutput()
	if err != nil {
		t.Fatalf("git log: %v: %s", err, out)
	}
	if !strings.Contains(string(out), "turn 2") {
		t.Errorf("expected 'turn 2' in log, got: %s", out)
	}
}

// The loop assembles a harness's delegates the way `ynh run` does: an agent
// file for each, carrying the delegate's own MCP servers.
func TestAssembleHarness_AssemblesDelegates(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("PROBE_TOKEN", "loop-s3cret")

	del := t.TempDir()
	if err := os.MkdirAll(filepath.Join(del, ".agents", "harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"probe","version":"0.1.0","env_passthrough":["PROBE_TOKEN"],"mcp_servers":{"probe-srv":{"command":"/bin/probe","env":{"PROBE_TOKEN":"${PROBE_TOKEN}"}}}}`
	if err := os.WriteFile(filepath.Join(del, ".agents", "harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init"}, {"config", "user.email", "t@t"}, {"config", "user.name", "t"}, {"add", "."}, {"commit", "-m", "init"}} {
		if out, err := exec.Command("git", append([]string{"-C", del}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	h := &harness.Harness{
		Name:        "root",
		Dir:         t.TempDir(),
		DelegatesTo: []harness.Delegate{{Transport: harness.TransportNative, GitSource: harness.GitSource{Git: del}}},
	}
	dir, _, _, _, err := assembleHarness(h, "claude", harness.Selection{}, nil, "", nil)
	if err != nil {
		t.Fatalf("assembleHarness: %v", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	// The delegate is offered once, through the launch file below: a plugin
	// agent copy would be offered as well, without its servers (ynh #1022).
	if _, err := os.Stat(filepath.Join(dir, ".claude", "agents", "probe.md")); err == nil {
		t.Error("a delegate in the launch file must not also be a plugin agent")
	}

	// The run directory is the loop's config path: the launch file is read
	// from it, and the secret is in the env file beside it, never in the
	// --agents argument.
	args := vendor.ClaudeDelegateAgentArgs(dir)
	if len(args) != 2 || strings.Contains(args[1], "loop-s3cret") || !strings.Contains(args[1], "mcp-exec") {
		t.Errorf("--agents should go through the launcher without the secret: %v", args)
	}
	env, err := os.ReadFile(filepath.Join(dir, "delegates", "probe", ".env.ynh"))
	if err != nil || string(env) != "PROBE_TOKEN=\"loop-s3cret\"\n" {
		t.Errorf("env file = %q, %v", env, err)
	}
}

// The worker loads <config>/.claude as its plugin. Without a manifest inside
// it Claude Code names the plugin after the directory, and the harness's MCP
// tools come out as plugin:.claude:<server>, not plugin:<harness>:<server>.
func TestAssembleHarness_ClaudeWritesSessionPluginManifest(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	h := &harness.Harness{
		Name:       "myharness",
		Version:    "1.2.3",
		Dir:        t.TempDir(),
		MCPServers: map[string]plugin.MCPServer{"docs": {Command: "docs-mcp"}},
	}
	dir, _, _, _, err := assembleHarness(h, "claude", harness.Selection{}, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	// The same folder buildClaudeStreamArgs hands to --plugin-dir.
	pluginDir := filepath.Join(dir, (&vendor.Claude{}).ConfigDir())
	data, err := os.ReadFile(filepath.Join(pluginDir, ".claude-plugin", "plugin.json"))
	if err != nil {
		t.Fatalf("no session plugin manifest: %v", err)
	}
	var got struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "myharness" || got.Version != "1.2.3" {
		t.Errorf("manifest = %+v, want name myharness, version 1.2.3", got)
	}
}

func TestAssembleHarness_NonClaudeWritesNoSessionPluginManifest(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	h := &harness.Harness{Name: "myharness", Dir: t.TempDir()}
	dir, _, _, _, err := assembleHarness(h, "codex", harness.Selection{}, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if _, err := os.Stat(filepath.Join(dir, ".claude", ".claude-plugin", "plugin.json")); !os.IsNotExist(err) {
		t.Errorf("codex worker got a Claude session manifest (stat err %v)", err)
	}
}

// An included harness's env_passthrough reaches the assembly's composed list,
// the one the worker environment and its worker_env record are built from, not
// only the root's (ynh #918).
func TestAssembleHarness_ComposesIncludedEnvPassthrough(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	t.Setenv("YNH_HOME", t.TempDir())

	inc := t.TempDir()
	if err := os.MkdirAll(filepath.Join(inc, ".agents", "harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"inc","version":"0.1.0","env_passthrough":["INC_TOKEN"]}`
	if err := os.WriteFile(filepath.Join(inc, ".agents", "harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init"}, {"config", "user.email", "t@t"}, {"config", "user.name", "t"}, {"add", "."}, {"commit", "-m", "init"}} {
		if out, err := exec.Command("git", append([]string{"-C", inc}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	h := &harness.Harness{
		Name:           "root",
		Dir:            t.TempDir(),
		EnvPassthrough: []string{"ROOT_TOKEN"},
		Includes:       []harness.Include{{GitSource: harness.GitSource{Git: inc}}},
	}
	if err := fetchIncludes(h); err != nil {
		t.Fatalf("fetchIncludes: %v", err)
	}
	dir, _, env, _, err := assembleHarness(h, "claude", harness.Selection{}, nil, "", nil)
	if err != nil {
		t.Fatalf("assembleHarness: %v", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	if want := []string{"INC_TOKEN", "ROOT_TOKEN"}; !slices.Equal(env, want) {
		t.Errorf("composed env_passthrough = %v, want %v", env, want)
	}
}
