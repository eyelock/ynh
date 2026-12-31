package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

func TestDetectFormat_Plugin(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "x")
	if got, err := DetectFormat(dir); err != nil || got != "plugin" {
		t.Errorf("DetectFormat = %q, %v, want %q", got, err, "plugin")
	}
}

// A source tree whose only manifest is .harness.json is refused with the fix
// and left exactly as it was (#406).
func TestDetectFormat_LegacyHarnessJSONRefused(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := t.TempDir()
	legacy := filepath.Join(dir, ".harness.json")
	if err := os.WriteFile(legacy, []byte(`{"name":"x","version":"0.1.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := DetectFormat(dir)
	if err == nil || !strings.Contains(err.Error(), "ynd migrate "+dir) {
		t.Fatalf("DetectFormat = %q, %v; want an error naming ynd migrate %s", got, err, dir)
	}
	if _, statErr := os.Stat(legacy); statErr != nil {
		t.Errorf(".harness.json must be left in place: %v", statErr)
	}
	if plugin.IsPluginDir(dir) {
		t.Error("a read must not write plugin.json into the source tree")
	}
	if _, err := LoadDir(dir); err == nil || !strings.Contains(err.Error(), "ynd migrate") {
		t.Errorf("LoadDir must refuse the legacy tree with the fix, got %v", err)
	}
}

func TestDetectFormat_Legacy(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, ".claude-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(`{"name":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := DetectFormat(dir); err != nil || got != "legacy" {
		t.Errorf("DetectFormat = %q, %v, want %q", got, err, "legacy")
	}
}

func TestDetectFormat_None(t *testing.T) {
	dir := t.TempDir()
	if got, err := DetectFormat(dir); err != nil || got != "" {
		t.Errorf("DetectFormat = %q, %v, want empty", got, err)
	}
}

func TestLoadDir_FullMetadata(t *testing.T) {
	dir := t.TempDir()
	hj := `{
		"name": "full",
		"version": "0.1.0",
		"default_vendor": "claude",
		"includes": [
			{"git": "github.com/example/skills", "ref": "v1.0.0", "pick": ["skills/commit", "agents/reviewer"]},
			{"git": "github.com/company/monorepo", "path": "packages/ai-config", "pick": ["skills/deploy"]}
		],
		"delegates_to": [
			{"git": "github.com/example/team-harness"},
			{"git": "github.com/company/monorepo", "path": "harnesses/team-ops", "focus": "triage"},
			{"git": "github.com/example/ci-harness", "profile": "ci"}
		]
	}`
	if err := writePluginJSONFile(dir, []byte(hj)); err != nil {
		t.Fatal(err)
	}

	p, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}

	if p.Name != "full" {
		t.Errorf("Name = %q, want %q", p.Name, "full")
	}
	if p.DefaultVendor != "claude" {
		t.Errorf("DefaultVendor = %q, want %q", p.DefaultVendor, "claude")
	}
	if len(p.Includes) != 2 {
		t.Fatalf("Includes length = %d, want 2", len(p.Includes))
	}
	if p.Includes[0].Git != "github.com/example/skills" {
		t.Errorf("Include[0] git = %q", p.Includes[0].Git)
	}
	if p.Includes[0].Ref != "v1.0.0" {
		t.Errorf("Include[0] ref = %q", p.Includes[0].Ref)
	}
	if len(p.Includes[0].Pick) != 2 {
		t.Errorf("Include[0] Pick length = %d, want 2", len(p.Includes[0].Pick))
	}
	if p.Includes[1].Path != "packages/ai-config" {
		t.Errorf("Include[1] path = %q", p.Includes[1].Path)
	}
	if len(p.DelegatesTo) != 3 {
		t.Fatalf("DelegatesTo length = %d, want 3", len(p.DelegatesTo))
	}
	if p.DelegatesTo[1].Focus != "triage" || p.DelegatesTo[1].Profile != "" {
		t.Errorf("Delegate[1] selection = profile %q, focus %q", p.DelegatesTo[1].Profile, p.DelegatesTo[1].Focus)
	}
	if p.DelegatesTo[2].Profile != "ci" || p.DelegatesTo[2].Focus != "" {
		t.Errorf("Delegate[2] selection = profile %q, focus %q", p.DelegatesTo[2].Profile, p.DelegatesTo[2].Focus)
	}
	if p.DelegatesTo[0].Git != "github.com/example/team-harness" {
		t.Errorf("Delegate[0] git = %q", p.DelegatesTo[0].Git)
	}
	if p.DelegatesTo[1].Path != "harnesses/team-ops" {
		t.Errorf("Delegate[1] path = %q", p.DelegatesTo[1].Path)
	}
}

func TestLoadDir_Minimal(t *testing.T) {
	dir := t.TempDir()
	writeTestHarnessMinimal(t, dir, "minimal")

	p, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}
	if p.Name != "minimal" {
		t.Errorf("Name = %q, want %q", p.Name, "minimal")
	}
	if p.DefaultVendor != "" {
		t.Errorf("DefaultVendor = %q, want empty", p.DefaultVendor)
	}
}

func TestLoadDir_InvalidName(t *testing.T) {
	badNames := []string{
		"../../../etc/cron.d/evil",
		"foo; rm -rf /",
		".hidden",
		"-flag",
		"name with spaces",
		"name\tnewline",
		"/absolute/path",
	}

	for _, name := range badNames {
		dir := t.TempDir()
		hj := fmt.Sprintf(`{"name":%q,"version":"0.1.0"}`, name)
		if err := writePluginJSONFile(dir, []byte(hj)); err != nil {
			t.Fatal(err)
		}

		_, err := LoadDir(dir)
		if err == nil {
			t.Errorf("expected error for invalid name %q", name)
		}
	}
}

func TestLoadDir_ValidNames(t *testing.T) {
	validNames := []string{
		"david",
		"team-dev",
		"my_harness",
		"v2.0",
		"CamelCase",
		"a",
	}

	for _, name := range validNames {
		dir := t.TempDir()
		writeTestHarnessMinimal(t, dir, name)

		p, err := LoadDir(dir)
		if err != nil {
			t.Errorf("unexpected error for valid name %q: %v", name, err)
			continue
		}
		if p.Name != name {
			t.Errorf("Name = %q, want %q", p.Name, name)
		}
	}
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("YNH_HOME", "")

	harnessesDir := filepath.Join(dir, ".ynh", "harnesses")
	writeTestHarness(t, filepath.Join(harnessesDir, "alpha"), "alpha")
	writeTestHarness(t, filepath.Join(harnessesDir, "beta"), "beta")

	// Empty dir (no manifest)
	if err := os.MkdirAll(filepath.Join(harnessesDir, "no-manifest"), 0o755); err != nil {
		t.Fatal(err)
	}

	names, err := List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("List returned %d names, want 2: %v", len(names), names)
	}

	found := map[string]bool{}
	for _, n := range names {
		found[n] = true
	}
	if !found["alpha"] {
		t.Error("List missing 'alpha'")
	}
	if !found["beta"] {
		t.Error("List missing 'beta'")
	}
	if found["no-manifest"] {
		t.Error("List should not include dir without plugin.json")
	}
}

func TestList_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("YNH_HOME", "")

	names, err := List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if names != nil {
		t.Errorf("List returned %v, want nil", names)
	}
}

func TestInstalledDir(t *testing.T) {
	dir := InstalledDir("david")
	if dir == "" {
		t.Fatal("InstalledDir returned empty")
	}
	if filepath.Base(dir) != "david" {
		t.Errorf("InstalledDir base = %q, want %q", filepath.Base(dir), "david")
	}
}

func TestLoadDir_WithProvenance(t *testing.T) {
	dir := t.TempDir()
	hj := `{
		"name": "prov",
		"version": "0.1.0",
		"default_vendor": "claude",
		"installed_from": {
			"source_type": "git",
			"source": "github.com/example/repo",
			"path": "harnesses/prov",
			"installed_at": "2026-03-22T10:30:00Z"
		}
	}`
	if err := writePluginJSONFile(dir, []byte(hj)); err != nil {
		t.Fatal(err)
	}

	p, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}
	if p.InstalledFrom == nil {
		t.Fatal("InstalledFrom is nil")
	}
	if p.InstalledFrom.SourceType != "git" {
		t.Errorf("SourceType = %q, want %q", p.InstalledFrom.SourceType, "git")
	}
	if p.InstalledFrom.Source != "github.com/example/repo" {
		t.Errorf("Source = %q, want %q", p.InstalledFrom.Source, "github.com/example/repo")
	}
	if p.InstalledFrom.Path != "harnesses/prov" {
		t.Errorf("Path = %q, want %q", p.InstalledFrom.Path, "harnesses/prov")
	}
	if p.InstalledFrom.InstalledAt != "2026-03-22T10:30:00Z" {
		t.Errorf("InstalledAt = %q", p.InstalledFrom.InstalledAt)
	}
}

func TestLoadDir_WithoutProvenance(t *testing.T) {
	dir := t.TempDir()
	writeTestHarness(t, dir, "noprov")

	p, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}
	if p.InstalledFrom != nil {
		t.Errorf("InstalledFrom should be nil, got %+v", p.InstalledFrom)
	}
}

func TestLoadDir_BackfillsResolvedSHAs(t *testing.T) {
	dir := t.TempDir()
	hj := `{
		"name": "withincludes",
		"version": "0.1.0",
		"default_vendor": "claude",
		"includes": [
			{"git": "github.com/org/floating", "path": "skills"},
			{"git": "github.com/org/pinned", "ref": "v1.0.0", "path": "rules"},
			{"git": "github.com/org/missing", "path": "agents"},
			{"local": "./local-include"}
		],
		"delegates_to": [
			{"git": "github.com/org/del-floating", "path": "x"}
		]
	}`
	if err := writePluginJSONFile(dir, []byte(hj)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, plugin.PluginDir), 0o755); err != nil {
		t.Fatal(err)
	}
	installed := `{
		"source_type": "git",
		"source": "github.com/example/withincludes",
		"installed_at": "2026-04-30T12:00:00Z",
		"resolved": [
			{"git": "github.com/org/floating", "path": "skills", "sha": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			{"git": "github.com/org/pinned", "ref": "v1.0.0", "path": "rules", "sha": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
			{"git": "github.com/org/del-floating", "path": "x", "sha": "cccccccccccccccccccccccccccccccccccccccc"}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, plugin.PluginDir, plugin.InstalledFile), []byte(installed), 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}

	if len(p.Includes) != 4 {
		t.Fatalf("expected 4 includes, got %d", len(p.Includes))
	}
	wantSHAs := []string{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", // floating, matched
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", // pinned, matched
		"", // missing from resolved, fallback to empty
		"", // local-only, no Git URL → skipped
	}
	for i, want := range wantSHAs {
		if p.Includes[i].SHA != want {
			t.Errorf("include[%d].SHA = %q, want %q", i, p.Includes[i].SHA, want)
		}
	}

	if len(p.DelegatesTo) != 1 {
		t.Fatalf("expected 1 delegate, got %d", len(p.DelegatesTo))
	}
	if got, want := p.DelegatesTo[0].SHA, "cccccccccccccccccccccccccccccccccccccccc"; got != want {
		t.Errorf("delegate[0].SHA = %q, want %q", got, want)
	}
}

func TestLoadDir_NoInstalledJSON_LeavesSHAsEmpty(t *testing.T) {
	dir := t.TempDir()
	hj := `{
		"name": "noinst",
		"version": "0.1.0",
		"default_vendor": "claude",
		"includes": [{"git": "github.com/org/foo", "path": "x"}]
	}`
	if err := writePluginJSONFile(dir, []byte(hj)); err != nil {
		t.Fatal(err)
	}

	p, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}
	if p.Includes[0].SHA != "" {
		t.Errorf("include SHA = %q, want empty (no installed.json present)", p.Includes[0].SHA)
	}
}

func TestLoadDir_RegistryProvenance(t *testing.T) {
	dir := t.TempDir()
	hj := `{
		"name": "regprov",
		"version": "0.1.0",
		"default_vendor": "claude",
		"installed_from": {
			"source_type": "registry",
			"source": "github.com/example/repo",
			"registry_name": "my-registry",
			"installed_at": "2026-03-22T10:30:00Z"
		}
	}`
	if err := writePluginJSONFile(dir, []byte(hj)); err != nil {
		t.Fatal(err)
	}

	p, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir failed: %v", err)
	}
	if p.InstalledFrom == nil {
		t.Fatal("InstalledFrom is nil")
	}
	if p.InstalledFrom.RegistryName != "my-registry" {
		t.Errorf("RegistryName = %q, want %q", p.InstalledFrom.RegistryName, "my-registry")
	}
}

func TestResolveProfile_MergesMCPServers(t *testing.T) {
	h := &Harness{
		Name: "test",
		MCPServers: map[string]plugin.MCPServer{
			"github": {Command: "gh-cmd", Env: map[string]string{"TOKEN": "abc"}},
			"slack":  {Command: "slack-cmd"},
		},
		Profiles: map[string]plugin.Profile{
			"ci": {
				MCPServers: map[string]*plugin.MCPServer{
					"ci-server": {Command: "ci-cmd"},
				},
			},
		},
	}

	resolved, err := ResolveProfile(h, "ci")
	if err != nil {
		t.Fatal(err)
	}

	// Profile adds server, inherits others
	if _, ok := resolved.MCPServers["github"]; !ok {
		t.Error("expected inherited github server")
	}
	if _, ok := resolved.MCPServers["slack"]; !ok {
		t.Error("expected inherited slack server")
	}
	if _, ok := resolved.MCPServers["ci-server"]; !ok {
		t.Error("expected ci-server from profile")
	}
	if resolved.Name != "test" {
		t.Errorf("Name = %q, want test", resolved.Name)
	}
}

func TestResolveProfile_MCPServerTools(t *testing.T) {
	base := &plugin.MCPToolFilter{Allow: []string{"keep_me"}, Deny: []string{"base_deny"}}
	tests := []struct {
		name    string
		profile *plugin.MCPToolFilter
		want    *plugin.MCPToolFilter
	}{
		{"no block keeps the server's", nil, base},
		{"block replaces both lists", &plugin.MCPToolFilter{Deny: []string{"deny_me"}}, &plugin.MCPToolFilter{Deny: []string{"deny_me"}}},
		{"empty block clears both lists", &plugin.MCPToolFilter{}, &plugin.MCPToolFilter{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &Harness{
				MCPServers: map[string]plugin.MCPServer{"probe": {Command: "probe-cmd", Tools: base}},
				Profiles: map[string]plugin.Profile{
					"tight": {MCPServers: map[string]*plugin.MCPServer{"probe": {Tools: tt.profile}}},
				},
			}

			resolved, err := ResolveProfile(h, "tight")
			if err != nil {
				t.Fatal(err)
			}

			got := resolved.MCPServers["probe"]
			if got.Command != "probe-cmd" {
				t.Errorf("Command = %q, want the inherited probe-cmd", got.Command)
			}
			if !reflect.DeepEqual(got.Tools, tt.want) {
				t.Errorf("Tools = %+v, want %+v", got.Tools, tt.want)
			}
		})
	}
}

func TestResolveProfile_NullRemovesServer(t *testing.T) {
	h := &Harness{
		Name: "test",
		MCPServers: map[string]plugin.MCPServer{
			"postgres": {Command: "pg-cmd"},
			"github":   {Command: "gh-cmd"},
		},
		Profiles: map[string]plugin.Profile{
			"ci": {
				MCPServers: map[string]*plugin.MCPServer{
					"postgres": nil, // remove
				},
			},
		},
	}

	resolved, err := ResolveProfile(h, "ci")
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := resolved.MCPServers["postgres"]; ok {
		t.Error("expected postgres to be removed by null")
	}
	if _, ok := resolved.MCPServers["github"]; !ok {
		t.Error("expected github to be inherited")
	}
}

func TestResolveProfile_HooksPerEventReplace(t *testing.T) {
	h := &Harness{
		Name: "test",
		Hooks: map[string][]plugin.HookEntry{
			"before_tool": {{Command: "echo default-before"}},
			"on_stop":     {{Command: "echo default-stop"}},
		},
		Profiles: map[string]plugin.Profile{
			"ci": {
				Hooks: map[string][]plugin.HookEntry{
					"on_stop": {{Command: "echo ci-stop"}},
				},
			},
		},
	}

	resolved, err := ResolveProfile(h, "ci")
	if err != nil {
		t.Fatal(err)
	}

	// before_tool inherited (profile didn't declare it)
	if _, ok := resolved.Hooks["before_tool"]; !ok {
		t.Error("expected before_tool to be inherited")
	}
	// on_stop replaced by profile
	entries := resolved.Hooks["on_stop"]
	if len(entries) != 1 || entries[0].Command != "echo ci-stop" {
		t.Errorf("on_stop = %v, want ci-stop", entries)
	}
}

func TestResolveProfile_EmptyProfile(t *testing.T) {
	h := &Harness{
		Name: "test",
		Hooks: map[string][]plugin.HookEntry{
			"before_tool": {{Command: "echo default"}},
		},
		MCPServers: map[string]plugin.MCPServer{
			"github": {Command: "gh-cmd"},
		},
		Profiles: map[string]plugin.Profile{
			"empty": {},
		},
	}

	resolved, err := ResolveProfile(h, "empty")
	if err != nil {
		t.Fatal(err)
	}

	// Empty profile inherits everything unchanged
	if _, ok := resolved.Hooks["before_tool"]; !ok {
		t.Error("expected hooks inherited from empty profile")
	}
	if _, ok := resolved.MCPServers["github"]; !ok {
		t.Error("expected mcp_servers inherited from empty profile")
	}
}

func TestResolveProfile_FullOverride(t *testing.T) {
	h := &Harness{
		Name: "test",
		Hooks: map[string][]plugin.HookEntry{
			"before_tool": {{Command: "echo default"}},
		},
		MCPServers: map[string]plugin.MCPServer{
			"default-server": {Command: "default-cmd"},
		},
		Profiles: map[string]plugin.Profile{
			"ci": {
				Hooks: map[string][]plugin.HookEntry{
					"before_tool": {{Command: "echo ci"}},
					"on_stop":     {{Command: "echo ci-stop"}},
				},
				MCPServers: map[string]*plugin.MCPServer{
					"default-server": nil,
					"ci-server":      {Command: "ci-cmd"},
				},
			},
		},
	}

	resolved, err := ResolveProfile(h, "ci")
	if err != nil {
		t.Fatal(err)
	}

	// before_tool replaced by profile
	entries := resolved.Hooks["before_tool"]
	if len(entries) != 1 || entries[0].Command != "echo ci" {
		t.Errorf("before_tool = %v, want ci", entries)
	}
	// on_stop added by profile
	if _, ok := resolved.Hooks["on_stop"]; !ok {
		t.Error("expected on_stop from profile")
	}
	// default-server removed, ci-server added
	if _, ok := resolved.MCPServers["default-server"]; ok {
		t.Error("expected default-server removed by null")
	}
	if _, ok := resolved.MCPServers["ci-server"]; !ok {
		t.Error("expected ci-server from profile")
	}
}

func TestResolveProfile_MCPServerEnvMerge(t *testing.T) {
	h := &Harness{
		Name: "test",
		MCPServers: map[string]plugin.MCPServer{
			"github": {
				Command: "gh-cmd",
				Env:     map[string]string{"TOKEN": "abc", "ORG": "myorg"},
			},
		},
		Profiles: map[string]plugin.Profile{
			"ci": {
				MCPServers: map[string]*plugin.MCPServer{
					"github": {Env: map[string]string{"TOKEN": "ci-token"}},
				},
			},
		},
	}

	resolved, err := ResolveProfile(h, "ci")
	if err != nil {
		t.Fatal(err)
	}

	gh := resolved.MCPServers["github"]
	// Command inherited (profile didn't set it)
	if gh.Command != "gh-cmd" {
		t.Errorf("Command = %q, want gh-cmd", gh.Command)
	}
	// TOKEN overridden by profile
	if gh.Env["TOKEN"] != "ci-token" {
		t.Errorf("TOKEN = %q, want ci-token", gh.Env["TOKEN"])
	}
	// ORG inherited
	if gh.Env["ORG"] != "myorg" {
		t.Errorf("ORG = %q, want myorg", gh.Env["ORG"])
	}
}

func TestResolveProfile_MissingProfile(t *testing.T) {
	h := &Harness{Name: "test"}

	_, err := ResolveProfile(h, "nonexistent")
	if err == nil {
		t.Fatal("expected error for missing profile")
	}
	if !strings.Contains(err.Error(), `profile "nonexistent" not defined`) {
		t.Errorf("error = %q", err)
	}
}

// TestResolveProfile_MissingProfileListsAvailable pins the unknown-profile
// error: it names the profiles the harness does declare, sorted, so the
// order does not change between calls (#520), and says so when there are none.
func TestResolveProfile_MissingProfileListsAvailable(t *testing.T) {
	tests := []struct {
		name     string
		profiles map[string]plugin.Profile
		want     string
	}{
		{
			name: "several profiles",
			profiles: map[string]plugin.Profile{
				"staging": {}, "ci": {}, "local": {}, "prod": {}, "dev": {},
			},
			want: `profile "nonexistent" not defined in harness manifest (available: [ci dev local prod staging])`,
		},
		{
			name: "no profiles",
			want: `profile "nonexistent" not defined in harness manifest (the harness declares no profiles)`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &Harness{Name: "test", Profiles: tt.profiles}
			for range 50 {
				_, err := ResolveProfile(h, "nonexistent")
				if err == nil {
					t.Fatal("expected error for missing profile")
				}
				if err.Error() != tt.want {
					t.Fatalf("error = %q, want %q", err.Error(), tt.want)
				}
			}
		})
	}
}

func TestResolveProfile_EmptyName(t *testing.T) {
	h := &Harness{Name: "test"}

	resolved, err := ResolveProfile(h, "")
	if err != nil {
		t.Fatal(err)
	}
	if resolved != h {
		t.Error("empty profile name should return original harness")
	}
}

func TestScanArtifacts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("YNH_HOME", "")

	harnessDir := filepath.Join(dir, ".ynh", "harnesses", "arttest")
	writeTestHarness(t, harnessDir, "arttest")

	// Create skills (directories with SKILL.md)
	for _, skill := range []string{"greet", "review"} {
		skillDir := filepath.Join(harnessDir, "skills", skill)
		if err := os.MkdirAll(skillDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# "+skill), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Create agents, rules, commands (.md files)
	for _, artType := range []string{"agents", "rules", "commands"} {
		artDir := filepath.Join(harnessDir, artType)
		if err := os.MkdirAll(artDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(artDir, "test-one.md"), []byte("# test"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	arts, err := ScanArtifactsDir(harnessDir)
	if err != nil {
		t.Fatal(err)
	}

	if len(arts.Skills) != 2 {
		t.Errorf("Skills = %v, want 2", arts.Skills)
	}
	if arts.Skills[0] != "greet" || arts.Skills[1] != "review" {
		t.Errorf("Skills = %v, want [greet review]", arts.Skills)
	}
	if len(arts.Agents) != 1 || arts.Agents[0] != "test-one" {
		t.Errorf("Agents = %v, want [test-one]", arts.Agents)
	}
	if len(arts.Rules) != 1 {
		t.Errorf("Rules = %v, want 1", arts.Rules)
	}
	if len(arts.Commands) != 1 {
		t.Errorf("Commands = %v, want 1", arts.Commands)
	}
	if arts.Total() != 5 {
		t.Errorf("Total() = %d, want 5", arts.Total())
	}
}

func TestScanArtifacts_Empty(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("YNH_HOME", "")

	harnessDir := filepath.Join(dir, ".ynh", "harnesses", "empty")
	writeTestHarness(t, harnessDir, "empty")

	arts, err := ScanArtifactsDir(harnessDir)
	if err != nil {
		t.Fatal(err)
	}
	if arts.Total() != 0 {
		t.Errorf("Total() = %d, want 0", arts.Total())
	}
}

func TestScanArtifacts_SkillWithoutManifest(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("YNH_HOME", "")

	harnessDir := filepath.Join(dir, ".ynh", "harnesses", "nosk")
	writeTestHarness(t, harnessDir, "nosk")

	// Create a directory in skills/ but without SKILL.md — should not be counted
	badSkill := filepath.Join(harnessDir, "skills", "bad")
	if err := os.MkdirAll(badSkill, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badSkill, "README.md"), []byte("not a skill"), 0o644); err != nil {
		t.Fatal(err)
	}

	arts, err := ScanArtifactsDir(harnessDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(arts.Skills) != 0 {
		t.Errorf("Skills = %v, want empty (no SKILL.md)", arts.Skills)
	}
}

// writeTestHarness creates a minimal plugin.json with default_vendor in dir.
func writeTestHarness(t *testing.T, dir, name string) {
	t.Helper()
	hj := &plugin.HarnessJSON{Name: name, Version: "0.1.0", DefaultVendor: "claude"}
	if err := plugin.SavePluginJSON(dir, hj); err != nil {
		t.Fatal(err)
	}
}

// writeTestHarnessMinimal creates a minimal plugin.json without default_vendor.
func writeTestHarnessMinimal(t *testing.T, dir, name string) {
	t.Helper()
	hj := &plugin.HarnessJSON{Name: name, Version: "0.1.0"}
	if err := plugin.SavePluginJSON(dir, hj); err != nil {
		t.Fatal(err)
	}
}

func TestResolveProfile_AppendsIncludes(t *testing.T) {
	h := &Harness{
		Name: "x",
		Includes: []Include{
			{GitSource: GitSource{Git: "github.com/base/repo"}},
		},
		Profiles: map[string]plugin.Profile{
			"ci": {
				Includes: []plugin.IncludeMeta{
					{Local: ".ci-scripts"},
					{Git: "github.com/ci/extras", Ref: "main"},
				},
			},
		},
	}

	resolved, err := ResolveProfile(h, "ci")
	if err != nil {
		t.Fatalf("ResolveProfile: %v", err)
	}
	if len(resolved.Includes) != 3 {
		t.Fatalf("expected 3 includes (1 base + 2 profile), got %d", len(resolved.Includes))
	}
	// Base preserved first
	if resolved.Includes[0].Git != "github.com/base/repo" {
		t.Errorf("first include = %q, want base git URL", resolved.Includes[0].Git)
	}
	// Profile entries appended
	if !resolved.Includes[1].IsLocal() || resolved.Includes[1].Local != ".ci-scripts" {
		t.Errorf("second include should be local include %q, got %+v", ".ci-scripts", resolved.Includes[1])
	}
	if resolved.Includes[2].Git != "github.com/ci/extras" {
		t.Errorf("third include git = %q, want github.com/ci/extras", resolved.Includes[2].Git)
	}

	// Original harness untouched
	if len(h.Includes) != 1 {
		t.Errorf("base harness mutated: includes = %d, want 1", len(h.Includes))
	}
}

func TestIsShortSHARef(t *testing.T) {
	cases := map[string]bool{
		"":        false,
		"main":    false,
		"abc123":  false, // 6 chars
		"abc1234": true,
		"abc1234567890abcdef1234567890abcdef1234":  true,  // 39 chars
		"abc1234567890abcdef1234567890abcdef12345": false, // 40 chars: full
		"ABC1234": false,
	}
	for ref, want := range cases {
		if got := IsShortSHARef(ref); got != want {
			t.Errorf("IsShortSHARef(%q) = %v, want %v", ref, got, want)
		}
	}
}

func TestIsPinnedRef(t *testing.T) {
	cases := []struct {
		ref  string
		want bool
	}{
		{"", false},
		{"main", false},
		{"HEAD", false},
		{"v1.2.3", false},
		{"release-1.0", false},
		{"abc1234", false}, // 7-char short SHA: not fetchable, so not pinned
		{"abc1234567890abcdef1234567890abcdef12345", true}, // 40-char full SHA
		{"abc123", false},  // 6 chars — too short
		{"ABC1234", false}, // uppercase rejected (git emits lowercase)
		{"feature/branch", false},
		{"abc1234x", false}, // non-hex
	}
	for _, tc := range cases {
		if got := IsPinnedRef(tc.ref); got != tc.want {
			t.Errorf("IsPinnedRef(%q) = %v, want %v", tc.ref, got, tc.want)
		}
	}
}

// env_passthrough and agent are not MCP settings, and were loaded inside the
// `if len(hj.MCPServers) > 0` branch.
//
// A harness declaring either but no MCP server silently lost both: the worker
// env allowlist had nothing to admit, so a declared credential never reached
// the agent, and manifest budget defaults were ignored in favour of the
// built-in ones. Found by spot-checking a real run, not by any test.
func TestLoadDir_EnvPassthroughAndAgentDoNotRequireMCPServers(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, plugin.PluginDir)
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	const manifest = `{
	  "name": "no-mcp",
	  "version": "0.1.0",
	  "default_vendor": "claude",
	  "env_passthrough": ["ANTHROPIC_API_KEY", "DECLARED_VAR"],
	  "agent": {"max_turns": 7}
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, plugin.PluginFile), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	h, err := LoadDir(dir)
	if err != nil {
		t.Fatalf("LoadDir: %v", err)
	}
	if len(h.EnvPassthrough) != 2 {
		t.Errorf("env_passthrough = %v, want both entries — a harness with no MCP server still declares what its worker may see", h.EnvPassthrough)
	}
	if h.Agent == nil {
		t.Fatal("agent config dropped — manifest budgets would be silently replaced by built-in defaults")
	}
	if h.Agent.MaxTurns != 7 {
		t.Errorf("agent.max_turns = %d, want 7", h.Agent.MaxTurns)
	}
}

func TestLoadDir_MCPIsolation(t *testing.T) {
	for _, declared := range []bool{false, true} {
		dir := t.TempDir()
		hj := &plugin.HarnessJSON{Name: "iso", Version: "0.1.0", MCPIsolation: declared}
		if err := plugin.SavePluginJSON(dir, hj); err != nil {
			t.Fatal(err)
		}
		p, err := LoadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if p.MCPIsolation != declared {
			t.Errorf("MCPIsolation = %v, want %v", p.MCPIsolation, declared)
		}
	}
}

func TestResolveProfile_MCPIsolation(t *testing.T) {
	yes, no := true, false
	tests := []struct {
		name    string
		base    bool
		profile *bool
		want    bool
	}{
		{"profile sets true over false", false, &yes, true},
		{"profile sets false over true", true, &no, false},
		{"profile unset inherits false", false, nil, false},
		{"profile unset inherits true", true, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &Harness{
				Name:         "x",
				MCPIsolation: tt.base,
				Profiles:     map[string]plugin.Profile{"p": {MCPIsolation: tt.profile}},
			}
			resolved, err := ResolveProfile(h, "p")
			if err != nil {
				t.Fatal(err)
			}
			if resolved.MCPIsolation != tt.want {
				t.Errorf("MCPIsolation = %v, want %v", resolved.MCPIsolation, tt.want)
			}
		})
	}
}

func TestLoadDir_MCPManualApproval(t *testing.T) {
	for _, declared := range []bool{false, true} {
		dir := t.TempDir()
		hj := &plugin.HarnessJSON{Name: "ma", Version: "0.1.0", MCPManualApproval: declared}
		if err := plugin.SavePluginJSON(dir, hj); err != nil {
			t.Fatal(err)
		}
		p, err := LoadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if p.MCPManualApproval != declared {
			t.Errorf("MCPManualApproval = %v, want %v", p.MCPManualApproval, declared)
		}
	}
}

func TestLoadDir_OnLive(t *testing.T) {
	for _, declared := range []string{"", "refuse", "allow"} {
		dir := t.TempDir()
		if err := plugin.SavePluginJSON(dir, &plugin.HarnessJSON{Name: "ol", Version: "0.1.0", OnLive: declared}); err != nil {
			t.Fatal(err)
		}
		p, err := LoadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if p.OnLive != declared {
			t.Errorf("OnLive = %q, want %q", p.OnLive, declared)
		}
	}
}

func TestResolveProfile_MCPManualApproval(t *testing.T) {
	yes, no := true, false
	for _, tt := range []struct {
		base    bool
		profile *bool
		want    bool
	}{{false, &yes, true}, {true, &no, false}, {true, nil, true}, {false, nil, false}} {
		h := &Harness{Name: "x", MCPManualApproval: tt.base, Profiles: map[string]plugin.Profile{"p": {MCPManualApproval: tt.profile}}}
		resolved, err := ResolveProfile(h, "p")
		if err != nil {
			t.Fatal(err)
		}
		if resolved.MCPManualApproval != tt.want {
			t.Errorf("base %v profile %v: got %v, want %v", tt.base, tt.profile, resolved.MCPManualApproval, tt.want)
		}
	}
}
