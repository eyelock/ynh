package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/gate"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/vendor"
)

func TestWorkerArgsRenderWorkspace(t *testing.T) {
	dirs := []string{"/w/one", "/w/two"}
	want := []string{"--add-dir", "/w/one", "--add-dir", "/w/two"}

	t.Run("claude", func(t *testing.T) {
		args := buildClaudeStreamArgs(StartOptions{Workspace: dirs})
		if !containsRun(args, want) {
			t.Errorf("args %v lack %v", args, want)
		}
	})
	t.Run("codex", func(t *testing.T) {
		args := buildCodexArgs(StartOptions{Workspace: dirs}, "")
		if !containsRun(args, want) {
			t.Errorf("args %v lack %v", args, want)
		}
		if args[len(args)-1] != "-" {
			t.Errorf("stdin marker must stay last: %v", args)
		}
	})
	t.Run("cursor", func(t *testing.T) {
		args := buildCursorArgs(StartOptions{Workspace: dirs}, "", "msg")
		if !containsRun(args, want) {
			t.Errorf("args %v lack %v", args, want)
		}
		if args[len(args)-1] != "msg" {
			t.Errorf("the message must stay last: %v", args)
		}
	})
	t.Run("opencode carries none, it allows folders by default", func(t *testing.T) {
		args := buildOpenCodeArgs(StartOptions{Workspace: dirs}, "", "msg")
		if slices.Contains(args, "--add-dir") || slices.Contains(args, "/w/one") {
			t.Errorf("opencode has no such flag, got %v", args)
		}
		if args[len(args)-2] != "--" || args[len(args)-1] != "msg" {
			t.Errorf("the message must stay last, after --: %v", args)
		}
	})
	t.Run("none requested adds nothing", func(t *testing.T) {
		if slices.Contains(buildCodexArgs(StartOptions{}, ""), "--add-dir") {
			t.Error("--add-dir without a grant")
		}
	})
	t.Run("claude reads the staging dir by rule, not --add-dir, beside the grant", func(t *testing.T) {
		args := buildClaudeStreamArgs(StartOptions{ConfigPath: "/cfg", Workspace: dirs})
		if containsRun(args, []string{"--add-dir", "/cfg"}) || !slices.Contains(args, "--allowedTools=Read(//cfg/**)") || !containsRun(args, want) {
			t.Errorf("args %v", args)
		}
	})
}

// containsRun reports whether run appears as consecutive elements of args.
func containsRun(args, run []string) bool {
	for i := 0; i+len(run) <= len(args); i++ {
		if reflect.DeepEqual(args[i:i+len(run)], run) {
			return true
		}
	}
	return false
}

// The worker is started with the folders WorkspaceGrant returned, and the hook
// sees the harness as loaded. With no hook nothing is granted: a request alone
// grants nothing.
func TestRunLoop_WorkspaceGrantReachesWorker(t *testing.T) {
	setup := func(t *testing.T) (string, string) {
		t.Setenv("YNH_HOME", t.TempDir())
		dir := filepath.Join(t.TempDir(), "seat")
		writePathHarness(t, dir)
		manifest := filepath.Join(dir, plugin.PluginDir, plugin.PluginFile)
		if err := os.WriteFile(manifest, []byte(`{"name":"seat","version":"0.1.0","default_vendor":"claude","workspace":["../ynh"]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		recordCheck(t, gate.StatusPass)
		return dir, t.TempDir()
	}

	t.Run("hook grants", func(t *testing.T) {
		dir, session := setup(t)
		mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
		opts := resumeOpts(mb, session)
		opts.HarnessName = dir
		var gotID, gotBackend string
		var gotReq []string
		opts.WorkspaceGrant = func(h *harness.Harness, id, backend, worktree string) []string {
			gotID, gotBackend, gotReq = id, backend, h.Workspace
			return []string{"/granted/dir"}
		}
		if _, err := RunLoop(opts); err != nil {
			t.Fatal(err)
		}
		if len(mb.startOpts) != 1 || !reflect.DeepEqual(mb.startOpts[0].Workspace, []string{"/granted/dir"}) {
			t.Fatalf("worker start options: %+v", mb.startOpts)
		}
		if gotID != "" || gotBackend != "claude" || !reflect.DeepEqual(gotReq, []string{"../ynh"}) {
			t.Errorf("hook saw id %q backend %q request %v", gotID, gotBackend, gotReq)
		}
	})

	t.Run("no hook grants nothing", func(t *testing.T) {
		dir, session := setup(t)
		mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
		opts := resumeOpts(mb, session)
		opts.HarnessName = dir
		if _, err := RunLoop(opts); err != nil {
			t.Fatal(err)
		}
		if len(mb.startOpts) != 1 || len(mb.startOpts[0].Workspace) != 0 {
			t.Fatalf("a request alone granted %+v", mb.startOpts)
		}
	})
}

func TestRunLoop_HookTrustReachesWorker(t *testing.T) {
	setup := func(t *testing.T) (string, string) {
		t.Setenv("YNH_HOME", t.TempDir())
		dir := filepath.Join(t.TempDir(), "seat")
		writePathHarness(t, dir)
		recordCheck(t, gate.StatusPass)
		return dir, t.TempDir()
	}

	for _, trusted := range []bool{true, false} {
		name := "hook declines"
		if trusted {
			name = "hook trusts"
		}
		t.Run(name, func(t *testing.T) {
			dir, session := setup(t)
			mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
			opts := resumeOpts(mb, session)
			opts.HarnessName = dir
			var gotName, gotID, gotBackend, gotConfig string
			opts.HookTrust = func(h *harness.Harness, id, backend, configDir string) bool {
				gotName, gotID, gotBackend, gotConfig = h.Name, id, backend, configDir
				return trusted
			}
			if _, err := RunLoop(opts); err != nil {
				t.Fatal(err)
			}
			if len(mb.startOpts) != 1 || mb.startOpts[0].TrustedHooks != trusted {
				t.Fatalf("worker start options: %+v, want TrustedHooks %v", mb.startOpts, trusted)
			}
			if gotName != "authoring" || gotID != "" || gotBackend != "mock" || gotConfig == "" || gotConfig != mb.startOpts[0].ConfigPath {
				t.Errorf("hook saw harness %q id %q backend %q config %q (worker config %q)", gotName, gotID, gotBackend, gotConfig, mb.startOpts[0].ConfigPath)
			}
		})
	}

	t.Run("no hook trusts nothing", func(t *testing.T) {
		dir, session := setup(t)
		mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
		opts := resumeOpts(mb, session)
		opts.HarnessName = dir
		if _, err := RunLoop(opts); err != nil {
			t.Fatal(err)
		}
		if len(mb.startOpts) != 1 || mb.startOpts[0].TrustedHooks {
			t.Fatalf("no hook trusted hooks: %+v", mb.startOpts)
		}
	})
}

// Pre-approval follows trust (ynh #952): the worker is told the harness is
// trusted only when the Trusted hook says so, and --auto-approve is refused
// for a harness that is not.
func TestRunLoop_PreApprovalFollowsTrust(t *testing.T) {
	setup := func(t *testing.T) (string, string) {
		t.Setenv("YNH_HOME", t.TempDir())
		dir := filepath.Join(t.TempDir(), "seat")
		writePathHarness(t, dir)
		recordCheck(t, gate.StatusPass)
		return dir, t.TempDir()
	}
	gated := func(opts *RunOptions, trusted bool) {
		opts.Admit = func(*harness.Harness, string, string) Admission {
			return Admission{MCPApprove: trusted, AutoApprove: trusted}
		}
	}

	for _, trusted := range []bool{true, false} {
		t.Run(fmt.Sprintf("worker sees trusted=%v", trusted), func(t *testing.T) {
			dir, session := setup(t)
			mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
			opts := resumeOpts(mb, session)
			opts.HarnessName = dir
			gated(&opts, trusted)
			if _, err := RunLoop(opts); err != nil {
				t.Fatal(err)
			}
			if len(mb.startOpts) != 1 || mb.startOpts[0].TrustedHarness != trusted {
				t.Fatalf("worker start options: %+v, want TrustedHarness %v", mb.startOpts, trusted)
			}
		})
	}

	t.Run("no Trusted hook trusts nothing", func(t *testing.T) {
		dir, session := setup(t)
		mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
		opts := resumeOpts(mb, session)
		opts.HarnessName = dir
		opts.Admit = func(*harness.Harness, string, string) Admission { return Admission{} }
		if _, err := RunLoop(opts); err != nil {
			t.Fatal(err)
		}
		if mb.startOpts[0].TrustedHarness {
			t.Fatal("a run with no Trusted hook was trusted")
		}
	})

	for _, level := range []string{AutoApproveEdits, AutoApproveAll} {
		t.Run("auto-approve "+level+" refused for an untrusted harness", func(t *testing.T) {
			dir, session := setup(t)
			mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
			opts := resumeOpts(mb, session)
			opts.Backend = "claude"
			opts.HarnessName = dir
			opts.AutoApprove = level
			gated(&opts, false)
			_, err := RunLoop(opts)
			var ee *ExitError
			if !errors.As(err, &ee) || ee.Code != ExitRefused || ee.ErrorCode != untrustedCode {
				t.Fatalf("err = %v, want an untrusted refusal", err)
			}
			if len(mb.startOpts) != 0 {
				t.Error("a worker started")
			}
		})
	}

	t.Run("auto-approve accepted for a trusted harness", func(t *testing.T) {
		dir, session := setup(t)
		mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
		opts := resumeOpts(mb, session)
		opts.Backend = "claude"
		opts.HarnessName = dir
		opts.AutoApprove = AutoApproveEdits
		gated(&opts, true)
		if _, err := RunLoop(opts); err != nil {
			t.Fatal(err)
		}
		if len(mb.startOpts) != 1 || mb.startOpts[0].AutoApprove != AutoApproveEdits {
			t.Fatalf("worker start options: %+v", mb.startOpts)
		}
	})
}

// A tool the backend's vendor cannot deny is named on stderr, once, and no
// tools.deny means no line and no arguments.
func TestResolveToolsDeny(t *testing.T) {
	var buf bytes.Buffer
	d, err := resolveToolsDeny(&buf, "codex", []string{"Agent", "Bash(git push:*)"})
	if err != nil {
		t.Fatal(err)
	}
	want := `ynh: tools.deny "Bash(git push:*)" is widened on codex: the whole shell tool is denied`
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"Agent"`) || !strings.Contains(lines[0], "not enforced on codex") || lines[1] != want {
		t.Fatalf("want one line naming Agent and one for the widened Bash, got %q", buf.String())
	}
	buf.Reset()
	if _, err = resolveToolsDeny(&buf, "opencode", []string{"Bash(git push:*)"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(buf.String()); got != `ynh: tools.deny "Bash(git push:*)" is widened on opencode: the whole bash action is denied` {
		t.Errorf("opencode line = %q", got)
	}
	if strings.Join(d.Args, " ") != "--disable shell_tool" {
		t.Errorf("args = %v", d.Args)
	}
	buf.Reset()
	d, err = resolveToolsDeny(&buf, "claude", nil)
	if err != nil || buf.Len() != 0 || len(d.Args) != 0 {
		t.Errorf("no deny must print and pass nothing: %q %v %v", buf.String(), d.Args, err)
	}
}

// A denied tool reaches the worker the loop starts, in the vendor's own form
// from vendor.ToolDenyArgs, the function `ynh run` uses.
func TestRunLoop_ToolsDenyReachesWorker(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "seat")
	writePathHarness(t, dir)
	manifest := filepath.Join(dir, plugin.PluginDir, plugin.PluginFile)
	if err := os.WriteFile(manifest, []byte(`{"name":"seat","version":"0.1.0","default_vendor":"claude","tools":{"deny":["Agent"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	recordCheck(t, gate.StatusPass)
	mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
	opts := resumeOpts(mb, t.TempDir())
	opts.Backend = "claude"
	opts.HarnessName = dir
	if _, err := RunLoop(opts); err != nil {
		t.Fatal(err)
	}
	if len(mb.startOpts) != 1 || strings.Join(mb.startOpts[0].ToolDenyArgs, " ") != "--disallowedTools=Agent" {
		t.Fatalf("worker start options: %+v", mb.startOpts)
	}
}

// An isolated Claude worker names the harness's server tools
// mcp__<server>__<tool>, so a plugin-form deny reaches it under that name too
// (GHSA-ghpx-6wgq-f88h).
func TestRunLoop_ToolsDenyHoldsUnderMCPIsolation(t *testing.T) {
	for _, isolated := range []bool{true, false} {
		t.Run(fmt.Sprint(isolated), func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			dir := filepath.Join(t.TempDir(), "seat")
			writePathHarness(t, dir)
			manifest := filepath.Join(dir, plugin.PluginDir, plugin.PluginFile)
			body := fmt.Sprintf(`{"name":"seat","version":"0.1.0","default_vendor":"claude","mcp_isolation":%v,"mcp_servers":{"probe":{"command":"probe-mcp"}},"tools":{"deny":["mcp__plugin_seat_probe__merge"]}}`, isolated)
			if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			recordCheck(t, gate.StatusPass)
			mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
			opts := resumeOpts(mb, t.TempDir())
			opts.Backend = "claude"
			opts.HarnessName = dir
			if _, err := RunLoop(opts); err != nil {
				t.Fatal(err)
			}
			want := "--disallowedTools=mcp__plugin_seat_probe__merge"
			if isolated {
				want += ",mcp__probe__merge"
			}
			if len(mb.startOpts) != 1 || strings.Join(mb.startOpts[0].ToolDenyArgs, " ") != want {
				t.Fatalf("want %s, worker start options: %+v", want, mb.startOpts)
			}
		})
	}
}

// A plugin-form deny naming one of ynh's own servers gets the isolated name on
// an agent run too, the harness's own server of that name included.
func TestRunLoop_ToolsDenyOfYnhServersHoldsUnderMCPIsolation(t *testing.T) {
	for _, server := range []string{"ynh-delegates", "ynh-inbox", "ynh-parent"} {
		t.Run(server, func(t *testing.T) {
			t.Setenv("YNH_HOME", t.TempDir())
			dir := filepath.Join(t.TempDir(), "seat")
			writePathHarness(t, dir)
			manifest := filepath.Join(dir, plugin.PluginDir, plugin.PluginFile)
			body := fmt.Sprintf(`{"name":"seat","version":"0.1.0","default_vendor":"claude","mcp_isolation":true,"mcp_servers":{%q:{"command":"own-mcp"}},"tools":{"deny":["mcp__plugin_seat_%s__merge"]}}`, server, server)
			if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			recordCheck(t, gate.StatusPass)
			mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
			opts := resumeOpts(mb, t.TempDir())
			opts.Backend = "claude"
			opts.HarnessName = dir
			if _, err := RunLoop(opts); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("--disallowedTools=mcp__plugin_seat_%s__merge,mcp__%s__merge", server, server)
			if len(mb.startOpts) != 1 || strings.Join(mb.startOpts[0].ToolDenyArgs, " ") != want {
				t.Fatalf("want %s, worker start options: %+v", want, mb.startOpts)
			}
		})
	}
}

// The denied tool is on the vendor command line of an agent run session.
func TestBuildClaudeStreamArgs_ToolDeny(t *testing.T) {
	d, err := vendor.ToolDenyArgs("claude", []string{"Agent", "Bash(git push:*)"})
	if err != nil {
		t.Fatal(err)
	}
	args := buildClaudeStreamArgs(StartOptions{ToolDenyArgs: d.Args})
	if !slices.Contains(args, "--disallowedTools=Agent,Bash(git push:*)") {
		t.Fatalf("denied tools absent from vendor arguments: %v", args)
	}
	if slices.ContainsFunc(buildClaudeStreamArgs(StartOptions{}), func(a string) bool { return strings.HasPrefix(a, "--disallowedTools") }) {
		t.Error("no deny must pass no flag")
	}
}

func TestBuildCodexArgs_ToolDeny(t *testing.T) {
	d, _ := vendor.ToolDenyArgs("codex", []string{"Bash"})
	args := buildCodexArgs(StartOptions{ToolDenyArgs: d.Args}, "")
	if !slices.Contains(args, "shell_tool") || !slices.Contains(args, "--disable") {
		t.Fatalf("shell deny absent: %v", args)
	}
}

func TestOpenCodeEnv_ToolsDeny(t *testing.T) {
	d, _ := vendor.ToolDenyArgs("opencode", []string{"Agent"})
	env, err := openCodeEnv(StartOptions{ToolDenyEnv: d.Env}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got string
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "OPENCODE_CONFIG_CONTENT="); ok {
			got = v
		}
	}
	if !strings.Contains(got, `"task":"deny"`) {
		t.Fatalf("task deny absent from %q", got)
	}
}

func TestOpenCodeEnv_DenyWinsOverAutoApprove(t *testing.T) {
	d, _ := vendor.ToolDenyArgs("opencode", []string{"Edit"})
	env, err := openCodeEnv(StartOptions{ToolDenyEnv: d.Env, AutoApprove: "edits"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got string
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "OPENCODE_CONFIG_CONTENT="); ok {
			got = v
		}
	}
	var cfg struct {
		Permission map[string]any `json:"permission"`
	}
	if err := json.Unmarshal([]byte(got), &cfg); err != nil {
		t.Fatalf("%q: %v", got, err)
	}
	if cfg.Permission["edit"] != "deny" {
		t.Fatalf("edit should stay denied at --auto-approve edits, got %q", got)
	}
}

// A per-server tools.deny, and a server with a tools.allow, of the composed
// servers are named on stderr under agent run, since agent run applies neither.
func TestWarnMCPToolsNotApplied(t *testing.T) {
	servers := map[string]plugin.MCPServer{
		"github": {Command: "gh-mcp", Tools: &plugin.MCPToolFilter{Deny: []string{"merge_pull_request", "delete_branch"}}},
		"docs":   {Command: "docs-mcp", Tools: &plugin.MCPToolFilter{Allow: []string{"search"}}},
		"plain":  {Command: "plain-mcp"},
	}
	var buf bytes.Buffer
	warnMCPToolsNotApplied(&buf, "claude", servers)
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("want 3 lines, got %q", buf.String())
	}
	for i, want := range []string{`mcp_servers.docs tools.allow`, `mcp_servers.github tools.deny "merge_pull_request"`, `mcp_servers.github tools.deny "delete_branch"`} {
		if !strings.Contains(lines[i], want) || !strings.Contains(lines[i], "not enforced under agent run on claude") {
			t.Errorf("line %d = %q, want %q", i, lines[i], want)
		}
	}
	buf.Reset()
	warnMCPToolsNotApplied(&buf, "claude", map[string]plugin.MCPServer{"plain": {Command: "x"}})
	if buf.Len() != 0 {
		t.Errorf("no filter must print nothing, got %q", buf.String())
	}
}

// A granted folder takes edits at edits; with edit denied it takes none.
func TestOpenCodeEnv_GrantsWorkspaceEdits(t *testing.T) {
	denial, err := vendor.ToolDenyArgs("opencode", []string{"Edit"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		deny []string
		want bool
	}{{nil, true}, {denial.Env, false}} {
		env, err := openCodeEnv(StartOptions{AutoApprove: "edits", Workspace: []string{"/work/notes"}, ToolDenyEnv: c.deny}, nil)
		if err != nil {
			t.Fatal(err)
		}
		content := envEntry(env, "OPENCODE_CONFIG_CONTENT")
		if got := strings.Contains(content, `"/work/notes/*":"allow"`); got != c.want {
			t.Errorf("grant = %v, want %v: %s", got, c.want, content)
		}
	}
}
