package harness

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

func ptr[T any](v T) *T { return &v }

// ---- AddMCP (harness-level) -----------------------------------------

func TestAddMCP_Command(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")

	opts := MCPAddOptions{
		Command: "gh-mcp",
		Args:    []string{"serve"},
		Env:     map[string]string{"K": "V"},
	}
	if err := AddMCP(dir, "github", opts); err != nil {
		t.Fatalf("AddMCP: %v", err)
	}
	hj, _ := plugin.LoadPluginJSON(dir)
	srv := hj.MCPServers["github"]
	if srv.Command != "gh-mcp" || len(srv.Args) != 1 || srv.Args[0] != "serve" || srv.Env["K"] != "V" {
		t.Errorf("unexpected server: %+v", srv)
	}
}

func TestAddMCP_URL(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddMCP(dir, "remote", MCPAddOptions{URL: "https://x", Headers: map[string]string{"H": "1"}}); err != nil {
		t.Fatalf("AddMCP: %v", err)
	}
	hj, _ := plugin.LoadPluginJSON(dir)
	if hj.MCPServers["remote"].URL != "https://x" {
		t.Errorf("URL not persisted: %+v", hj.MCPServers["remote"])
	}
}

func TestAddMCP_EmptyName(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	err := AddMCP(dir, "", MCPAddOptions{Command: "x"})
	if err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("want name error, got %v", err)
	}
}

func TestAddMCP_NeitherCommandNorURL(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	err := AddMCP(dir, "s", MCPAddOptions{})
	if err == nil || !strings.Contains(err.Error(), "command") {
		t.Errorf("want missing command/url, got %v", err)
	}
}

func TestAddMCP_BothCommandAndURL(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	err := AddMCP(dir, "s", MCPAddOptions{Command: "x", URL: "y"})
	if err == nil || !strings.Contains(err.Error(), "both") {
		t.Errorf("want both error, got %v", err)
	}
}

func TestAddMCP_Duplicate(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddMCP(dir, "s", MCPAddOptions{Command: "x"}); err != nil {
		t.Fatal(err)
	}
	err := AddMCP(dir, "s", MCPAddOptions{Command: "y"})
	if err == nil || !strings.Contains(err.Error(), "already present") {
		t.Errorf("want duplicate error, got %v", err)
	}
}

// ---- RemoveMCP ------------------------------------------------------

func TestRemoveMCP_Removes(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddMCP(dir, "s", MCPAddOptions{Command: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := RemoveMCP(dir, "s"); err != nil {
		t.Fatalf("RemoveMCP: %v", err)
	}
	hj, _ := plugin.LoadPluginJSON(dir)
	if len(hj.MCPServers) != 0 {
		t.Errorf("expected mcp_servers cleared, got %v", hj.MCPServers)
	}
}

func TestRemoveMCP_NotFound(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	err := RemoveMCP(dir, "ghost")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("want not-found, got %v", err)
	}
}

// ---- UpdateMCP ------------------------------------------------------

func TestUpdateMCP_Command(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddMCP(dir, "s", MCPAddOptions{Command: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateMCP(dir, "s", MCPUpdateOptions{Command: ptr("new")}); err != nil {
		t.Fatalf("UpdateMCP: %v", err)
	}
	hj, _ := plugin.LoadPluginJSON(dir)
	if hj.MCPServers["s"].Command != "new" {
		t.Errorf("command = %q, want new", hj.MCPServers["s"].Command)
	}
}

func TestUpdateMCP_ClearArgs(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddMCP(dir, "s", MCPAddOptions{Command: "x", Args: []string{"a", "b"}}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateMCP(dir, "s", MCPUpdateOptions{SetArgs: true, Args: nil}); err != nil {
		t.Fatalf("UpdateMCP: %v", err)
	}
	hj, _ := plugin.LoadPluginJSON(dir)
	if len(hj.MCPServers["s"].Args) != 0 {
		t.Errorf("expected args cleared, got %v", hj.MCPServers["s"].Args)
	}
}

func TestUpdateMCP_NoFlags(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddMCP(dir, "s", MCPAddOptions{Command: "x"}); err != nil {
		t.Fatal(err)
	}
	err := UpdateMCP(dir, "s", MCPUpdateOptions{})
	if err == nil || !strings.Contains(err.Error(), "at least one flag") {
		t.Errorf("want no-flags error, got %v", err)
	}
}

func TestUpdateMCP_NotFound(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	err := UpdateMCP(dir, "ghost", MCPUpdateOptions{Command: ptr("x")})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("want not-found, got %v", err)
	}
}

func TestUpdateMCP_LeavesNeitherCommandNorURL(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddMCP(dir, "s", MCPAddOptions{Command: "x"}); err != nil {
		t.Fatal(err)
	}
	err := UpdateMCP(dir, "s", MCPUpdateOptions{Command: ptr("")})
	if err == nil || !strings.Contains(err.Error(), "either command or url") {
		t.Errorf("want command-or-url error, got %v", err)
	}
}

func TestUpdateMCP_SetsBothCommandAndURL(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddMCP(dir, "s", MCPAddOptions{Command: "x"}); err != nil {
		t.Fatal(err)
	}
	err := UpdateMCP(dir, "s", MCPUpdateOptions{URL: ptr("https://y")})
	if err == nil || !strings.Contains(err.Error(), "not both") {
		t.Errorf("want both-set error, got %v", err)
	}
}

// ---- AddProfileMCP / RemoveProfileMCP / UpdateProfileMCP -----------

func TestAddProfileMCP_Command(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	if err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Command: "cmd"}); err != nil {
		t.Fatalf("AddProfileMCP: %v", err)
	}
	hj, _ := plugin.LoadPluginJSON(dir)
	p := hj.Profiles["ci"]
	if p.MCPServers["s"] == nil || p.MCPServers["s"].Command != "cmd" {
		t.Errorf("unexpected: %+v", p.MCPServers)
	}
}

func TestAddProfileMCP_Null(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	if err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Null: true}); err != nil {
		t.Fatalf("AddProfileMCP null: %v", err)
	}
	hj, _ := plugin.LoadPluginJSON(dir)
	p := hj.Profiles["ci"]
	srv, ok := p.MCPServers["s"]
	if !ok {
		t.Fatal("null entry not present")
	}
	if srv != nil {
		t.Errorf("expected nil entry (null), got %+v", srv)
	}
}

func TestAddProfileMCP_NullRejectsCommand(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Null: true, Command: "x"})
	if err == nil || !strings.Contains(err.Error(), "--null") {
		t.Errorf("want null+command error, got %v", err)
	}
}

func TestAddProfileMCP_RequiresOne(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{})
	if err == nil || !strings.Contains(err.Error(), "command") {
		t.Errorf("want missing-one error, got %v", err)
	}
}

func TestAddProfileMCP_BothCommandAndURL(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Command: "x", URL: "y"})
	if err == nil || !strings.Contains(err.Error(), "both") {
		t.Errorf("want both error, got %v", err)
	}
}

func TestAddProfileMCP_EmptyName(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	err := AddProfileMCP(dir, "ci", "", ProfileMCPAddOptions{Command: "x"})
	if err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("want name error, got %v", err)
	}
}

func TestAddProfileMCP_UnknownProfile(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	err := AddProfileMCP(dir, "ghost", "s", ProfileMCPAddOptions{Command: "x"})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("want not-found, got %v", err)
	}
}

func TestAddProfileMCP_Duplicate(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	if err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Command: "x"}); err != nil {
		t.Fatal(err)
	}
	err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Command: "y"})
	if err == nil || !strings.Contains(err.Error(), "already present") {
		t.Errorf("want duplicate, got %v", err)
	}
}

func TestRemoveProfileMCP_Removes(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	if err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Command: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := RemoveProfileMCP(dir, "ci", "s"); err != nil {
		t.Fatalf("RemoveProfileMCP: %v", err)
	}
	hj, _ := plugin.LoadPluginJSON(dir)
	p := hj.Profiles["ci"]
	if len(p.MCPServers) != 0 {
		t.Errorf("expected cleared, got %v", p.MCPServers)
	}
}

func TestRemoveProfileMCP_UnknownProfile(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	err := RemoveProfileMCP(dir, "ghost", "s")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("want not-found, got %v", err)
	}
}

func TestRemoveProfileMCP_NotFound(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	err := RemoveProfileMCP(dir, "ci", "ghost")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("want not-found, got %v", err)
	}
}

func TestUpdateProfileMCP_Command(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	if err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Command: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := UpdateProfileMCP(dir, "ci", "s", MCPUpdateOptions{Command: ptr("new")}); err != nil {
		t.Fatalf("UpdateProfileMCP: %v", err)
	}
	hj, _ := plugin.LoadPluginJSON(dir)
	p := hj.Profiles["ci"]
	if p.MCPServers["s"].Command != "new" {
		t.Errorf("command = %q, want new", p.MCPServers["s"].Command)
	}
}

func TestUpdateProfileMCP_NoFlags(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	if err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Command: "x"}); err != nil {
		t.Fatal(err)
	}
	err := UpdateProfileMCP(dir, "ci", "s", MCPUpdateOptions{})
	if err == nil || !strings.Contains(err.Error(), "at least one flag") {
		t.Errorf("want no-flags, got %v", err)
	}
}

func TestUpdateProfileMCP_UnknownProfile(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	err := UpdateProfileMCP(dir, "ghost", "s", MCPUpdateOptions{Command: ptr("x")})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("want not-found, got %v", err)
	}
}

func TestUpdateProfileMCP_NotFound(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	err := UpdateProfileMCP(dir, "ci", "ghost", MCPUpdateOptions{Command: ptr("x")})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("want not-found, got %v", err)
	}
}

func TestUpdateProfileMCP_NullEntryRejected(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	if err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Null: true}); err != nil {
		t.Fatal(err)
	}
	err := UpdateProfileMCP(dir, "ci", "s", MCPUpdateOptions{Command: ptr("x")})
	if err == nil || !strings.Contains(err.Error(), "null entry") {
		t.Errorf("want null-entry error, got %v", err)
	}
}

func TestUpdateProfileMCP_PartialOverlay(t *testing.T) {
	// The profile block for "declared" overlays the harness's server; the one
	// for "other" names a server the harness does not declare.
	const manifest = `{
  "name": "h",
  "version": "0.1.0",
  "mcp_servers": {"declared": {"command": "probe"}},
  "profiles": {"ci": {"mcp_servers": {
    "declared": {"tools": {"deny": ["rm"]}},
    "other": {"env": {"A": "1"}}
  }}}
}`
	tests := []struct {
		name    string
		server  string
		opts    MCPUpdateOptions
		wantErr string
	}{
		{name: "env", server: "declared", opts: MCPUpdateOptions{Env: map[string]string{"A": "1"}, SetEnv: true}},
		{name: "args", server: "declared", opts: MCPUpdateOptions{Args: []string{"serve"}, SetArgs: true}},
		{name: "type agreeing with the declared server", server: "declared", opts: MCPUpdateOptions{Type: ptr("stdio")}},
		{name: "type disagreeing with the declared server", server: "declared", opts: MCPUpdateOptions{Type: ptr("sse")}, wantErr: "type sse requires url"},
		{name: "unknown type", server: "declared", opts: MCPUpdateOptions{Type: ptr("pigeon")}, wantErr: "unknown type"},
		{name: "server the harness does not declare", server: "other", opts: MCPUpdateOptions{Env: map[string]string{"A": "2"}, SetEnv: true}, wantErr: "either command or url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, plugin.PluginDir), 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, plugin.PluginDir, plugin.PluginFile)
			if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}

			err := UpdateProfileMCP(dir, "ci", tt.server, tt.opts)

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("UpdateProfileMCP: %v", err)
				}
				hj, err := loadManifest(dir)
				if err != nil {
					t.Fatal(err)
				}
				got := hj.Profiles["ci"].MCPServers[tt.server]
				if got.Command != "" || got.URL != "" {
					t.Errorf("overlay gained command %q or url %q", got.Command, got.URL)
				}
				if got.Tools == nil || !slices.Equal(got.Tools.Deny, []string{"rm"}) {
					t.Errorf("tools = %+v, want deny rm kept", got.Tools)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != manifest {
				t.Errorf("refused update changed the manifest:\n%s", after)
			}
		})
	}
}

// An update is judged by the server the block resolves to, as ynd validate
// judges it, and a refused one writes nothing.
func TestUpdateProfileMCP_RefusesWhatValidateRefuses(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "h")
	if err := AddMCP(dir, "s", MCPAddOptions{Command: "srv"}); err != nil {
		t.Fatal(err)
	}
	if err := AddProfile(dir, "ci"); err != nil {
		t.Fatal(err)
	}
	if err := AddProfileMCP(dir, "ci", "s", ProfileMCPAddOptions{Command: "other"}); err != nil {
		t.Fatal(err)
	}
	hj, err := plugin.LoadPluginJSON(dir)
	if err != nil {
		t.Fatal(err)
	}
	hj.EnvPassthrough = []string{"ALLOWED"}
	p := hj.Profiles["ci"]
	p.MCPServers["overlap"] = &plugin.MCPServer{Command: "x", Tools: &plugin.MCPToolFilter{Allow: []string{"a"}, Deny: []string{"a"}}}
	hj.Profiles["ci"] = p
	if err := plugin.SavePluginJSON(dir, hj); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, plugin.PluginDir, plugin.PluginFile)
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, server, want string
		opts               MCPUpdateOptions
	}{
		{"url over the harness's command", "s", "not both", MCPUpdateOptions{Command: ptr(""), URL: ptr("https://x")}},
		{"disagreeing type", "s", "requires url", MCPUpdateOptions{Type: ptr(plugin.MCPTypeSSE)}},
		{"undeclared env reference", "s", "env_passthrough", MCPUpdateOptions{Env: map[string]string{"A": "${NOPE}"}, SetEnv: true}},
		{"tool both allowed and denied", "overlap", "allow", MCPUpdateOptions{Command: ptr("y")}},
	} {
		err := UpdateProfileMCP(dir, "ci", tc.server, tc.opts)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want an error holding %q, got %v", tc.name, tc.want, err)
		}
		after, readErr := os.ReadFile(manifest)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if !slices.Equal(after, before) {
			t.Errorf("%s: refused update changed the manifest", tc.name)
		}
	}
}
