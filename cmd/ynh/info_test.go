package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/clischema"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/resolver"
)

func TestCmdInfoTextSuccess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	installListTestHarness(t, home, "demo", `{
		"name": "demo",
		"version": "1.0.0",
		"description": "Demo harness",
		"default_vendor": "claude"
	}`)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/demo"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "demo") {
		t.Errorf("expected name in output, got: %s", out)
	}
	if !strings.Contains(out, "claude") {
		t.Errorf("expected vendor in output, got: %s", out)
	}
}

func TestCmdInfoTextExplicit(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	installListTestHarness(t, home, "demo", `{"name": "demo", "version": "0.1.0"}`)

	var defaultBuf, explicitBuf bytes.Buffer
	if err := cmdInfoTo([]string{"local/demo"}, &defaultBuf, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := cmdInfoTo([]string{"local/demo", "--format", "text"}, &explicitBuf, io.Discard); err != nil {
		t.Fatal(err)
	}
	if defaultBuf.String() != explicitBuf.String() {
		t.Errorf("default and --format text outputs differ")
	}
}

func TestCmdInfoJSONBasic(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	installListTestHarness(t, home, "test-harness", `{
		"name": "test-harness",
		"version": "2.0.0",
		"description": "A test harness",
		"default_vendor": "claude",
		"installed_from": {
			"source_type": "local",
			"source": "/tmp/test",
			"installed_at": "2026-04-16T10:00:00Z"
		}
	}`)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/test-harness", "--format", "json"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}

	var env infoEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}
	got := env.Harness

	if env.Capabilities == "" {
		t.Errorf("envelope missing capabilities; output: %s", stdout.String())
	}
	if got.Name != "test-harness" {
		t.Errorf("name = %q, want test-harness", got.Name)
	}
	if got.VersionInstalled != "2.0.0" {
		t.Errorf("version_installed = %q, want 2.0.0", got.VersionInstalled)
	}
	if got.Description != "A test harness" {
		t.Errorf("description = %q, want 'A test harness'", got.Description)
	}
	if got.DefaultVendor != "claude" {
		t.Errorf("default_vendor = %q, want claude", got.DefaultVendor)
	}
	if got.Path != filepath.Join(home, "harnesses", "local--test-harness") {
		t.Errorf("path = %q, want %s", got.Path, filepath.Join(home, "harnesses", "local--test-harness"))
	}

	// Provenance
	if got.InstalledFrom == nil {
		t.Fatal("installed_from is nil")
	}
	if got.InstalledFrom.SourceType != "local" {
		t.Errorf("source_type = %q, want local", got.InstalledFrom.SourceType)
	}
	if got.InstalledFrom.Source != "/tmp/test" {
		t.Errorf("source = %q, want /tmp/test", got.InstalledFrom.Source)
	}

	// Manifest must be present and valid JSON
	if got.Manifest == nil {
		t.Fatal("manifest is nil")
	}
	var manifest map[string]interface{}
	if err := json.Unmarshal(got.Manifest, &manifest); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if manifest["name"] != "test-harness" {
		t.Errorf("manifest.name = %v, want test-harness", manifest["name"])
	}

	// Output must end with a newline
	if !strings.HasSuffix(stdout.String(), "\n") {
		t.Error("JSON output does not end with a newline")
	}
}

func TestCmdInfoJSONNoDescription(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	installListTestHarness(t, home, "bare", `{"name": "bare", "version": "0.1.0"}`)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/bare", "--format", "json"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}

	// description should be omitted entirely
	if strings.Contains(stdout.String(), `"description"`) {
		t.Errorf("empty description should be omitted, got: %s", stdout.String())
	}
}

func TestCmdInfoJSONFormatBeforeName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	installListTestHarness(t, home, "demo", `{"name": "demo", "version": "0.1.0", "default_vendor": "claude"}`)

	// --format json before the harness name
	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"--format", "json", "local/demo"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}

	var env infoEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}
	if env.Harness.Name != "demo" {
		t.Errorf("name = %q, want demo", env.Harness.Name)
	}
}

func TestCmdInfoJSONNotFound(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "harnesses"), 0o755); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	err := cmdInfoTo([]string{"local/nonexistent", "--format", "json"}, &stdout, &stderr)
	if !errors.Is(err, errStructuredReported) {
		t.Fatalf("expected errStructuredReported, got: %v", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout must be empty on error, got: %s", stdout.String())
	}

	var env struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stderr.Bytes(), &env); err != nil {
		t.Fatalf("stderr is not valid JSON: %v\nraw: %s", err, stderr.String())
	}
	if env.Error.Code != errCodeNotFound {
		t.Errorf("expected code %q, got %q", errCodeNotFound, env.Error.Code)
	}
}

func TestCmdInfoNoArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := cmdInfoTo(nil, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for no args")
	}
	if !strings.Contains(err.Error(), "usage") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestCmdInfoUnknownFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := cmdInfoTo([]string{"local/demo", "--nope"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for unknown flag")
	}
}

func TestCmdInfoInvalidFormat(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	var stdout, stderr bytes.Buffer
	err := cmdInfoTo([]string{"local/demo", "--format", "yaml"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for invalid format")
	}
	if !strings.Contains(err.Error(), "yaml") {
		t.Errorf("error should mention the invalid value, got: %v", err)
	}
}

func TestCmdInfoJSONErrorEnvelope(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	var stdout, stderr bytes.Buffer
	err := cmdInfoTo([]string{"--format", "json", "local/demo", "extra"}, &stdout, &stderr)
	if !errors.Is(err, errStructuredReported) {
		t.Fatalf("expected errStructuredReported, got: %v", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout must be empty on structured error, got: %s", stdout.String())
	}

	var env struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stderr.Bytes(), &env); err != nil {
		t.Fatalf("stderr is not valid JSON: %v\nraw: %s", err, stderr.String())
	}
	if env.Error.Code != errCodeInvalidInput {
		t.Errorf("expected code %q, got %q", errCodeInvalidInput, env.Error.Code)
	}
}

func TestCmdInfoManifestPreservesAllFields(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	// Manifest with fields beyond what ynh normally parses
	hj := `{
		"name": "rich",
		"version": "3.0.0",
		"description": "Rich harness",
		"default_vendor": "claude",
		"includes": [
			{"git": "github.com/eyelock/assistants", "path": "skills/dev"}
		],
		"delegates_to": [
			{"git": "github.com/eyelock/delegate"}
		],
		"hooks": {
			"before_tool": [{"command": "echo hi"}]
		},
		"mcp_servers": {
			"test-server": {"command": "test-cmd"}
		}
	}`
	installListTestHarness(t, home, "rich", hj)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/rich", "--format", "json"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}

	var env infoEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got := env.Harness

	// The manifest field should contain all the raw fields
	var manifest map[string]interface{}
	if err := json.Unmarshal(got.Manifest, &manifest); err != nil {
		t.Fatalf("manifest unmarshal: %v", err)
	}

	if _, ok := manifest["includes"]; !ok {
		t.Error("manifest should contain includes")
	}
	if _, ok := manifest["delegates_to"]; !ok {
		t.Error("manifest should contain delegates_to")
	}
	if _, ok := manifest["hooks"]; !ok {
		t.Error("manifest should contain hooks")
	}
	if _, ok := manifest["mcp_servers"]; !ok {
		t.Error("manifest should contain mcp_servers")
	}
}

func TestCmdInfoTextRichHarness(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	hj := `{
		"name": "rich",
		"version": "2.0.0",
		"description": "Rich harness",
		"default_vendor": "claude",
		"includes": [
			{"git": "github.com/eyelock/assistants", "path": "skills/dev", "ref": "v2"}
		],
		"delegates_to": [
			{"git": "github.com/eyelock/delegate", "path": "harnesses/helper", "ref": "main"}
		],
		"hooks": {
			"before_tool": [{"command": "echo before", "matcher": "Write"}],
			"after_tool": [{"command": "echo after"}]
		},
		"mcp_servers": {
			"db-server": {"command": "db-mcp", "args": ["--port", "5432"]},
			"remote-api": {"url": "https://api.example.com/mcp"}
		},
		"profiles": {
			"staging": {
				"hooks": {"before_tool": [{"command": "echo staging"}]},
				"mcp_servers": {"staging-db": {"command": "staging-mcp"}}
			}
		},
		"focuses": {
			"quick": {"prompt": "Be concise"},
			"review": {"profile": "staging", "prompt": "Review mode"}
		},
		"installed_from": {
			"source_type": "git",
			"source": "github.com/eyelock/rich",
			"path": "harnesses/rich",
			"registry_name": "eyelock",
			"installed_at": "2026-04-16T10:00:00Z"
		}
	}`
	installListTestHarness(t, home, "rich", hj)

	// Add artifacts
	skillDir := filepath.Join(home, "harnesses", "local--rich", "skills", "greet")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: greet\n---\nHello"), 0o644); err != nil {
		t.Fatal(err)
	}
	agentDir := filepath.Join(home, "harnesses", "local--rich", "agents")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "reviewer.md"), []byte("Review agent"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/rich"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}

	out := stdout.String()

	// Identity
	if !strings.Contains(out, "rich") {
		t.Error("expected harness name")
	}
	if !strings.Contains(out, "claude") {
		t.Error("expected vendor")
	}

	// Provenance
	if !strings.Contains(out, "github.com/eyelock/rich") {
		t.Error("expected source in provenance")
	}
	if !strings.Contains(out, "harnesses/rich") {
		t.Error("expected path in provenance")
	}
	if !strings.Contains(out, "eyelock") {
		t.Error("expected registry name in provenance")
	}

	// Artifacts
	if !strings.Contains(out, "greet") {
		t.Error("expected skill name in artifacts")
	}
	if !strings.Contains(out, "reviewer") {
		t.Error("expected agent name in artifacts")
	}

	// Includes
	if !strings.Contains(out, "github.com/eyelock/assistants") {
		t.Error("expected include git URL")
	}
	if !strings.Contains(out, "path=skills/dev") {
		t.Error("expected include path")
	}
	if !strings.Contains(out, "ref=v2") {
		t.Error("expected include ref")
	}

	// Delegates
	if !strings.Contains(out, "github.com/eyelock/delegate") {
		t.Error("expected delegate git URL")
	}
	if !strings.Contains(out, "path=harnesses/helper") {
		t.Error("expected delegate path")
	}

	// Hooks
	if !strings.Contains(out, "before_tool") {
		t.Error("expected before_tool hook event")
	}
	if !strings.Contains(out, "echo before") {
		t.Error("expected hook command")
	}
	if !strings.Contains(out, "matcher=Write") {
		t.Error("expected hook matcher")
	}
	if !strings.Contains(out, "after_tool") {
		t.Error("expected after_tool hook event")
	}

	// MCP Servers
	if !strings.Contains(out, "db-server") {
		t.Error("expected MCP server name (command)")
	}
	if !strings.Contains(out, "db-mcp") {
		t.Error("expected MCP server command")
	}
	if !strings.Contains(out, "remote-api") {
		t.Error("expected MCP server name (URL)")
	}
	if !strings.Contains(out, "https://api.example.com/mcp") {
		t.Error("expected MCP server URL")
	}

	// Profiles
	if !strings.Contains(out, "staging") {
		t.Error("expected profile name")
	}

	// Focuses
	if !strings.Contains(out, "quick") {
		t.Error("expected focus name")
	}
	if !strings.Contains(out, "Be concise") {
		t.Error("expected focus prompt")
	}
	if !strings.Contains(out, "review") {
		t.Error("expected focus name review")
	}
	if !strings.Contains(out, "profile=staging") {
		t.Error("expected focus profile")
	}
}

// TestCmdInfoTextProfilesSorted pins the order of the Profiles section: the
// profile names, and the hook events and MCP servers listed against each, all
// come from maps, so unsorted they changed order between runs (#520).
func TestCmdInfoTextProfilesSorted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	hj := `{
		"name": "ordered",
		"version": "1.0.0",
		"default_vendor": "claude",
		"profiles": {
			"zulu": {},
			"mike": {
				"hooks": {
					"on_stop": [{"command": "echo stop"}],
					"after_tool": [{"command": "echo after"}],
					"before_tool": [{"command": "echo before"}],
					"before_prompt": [{"command": "echo prompt"}]
				},
				"mcp_servers": {
					"yak": {"command": "yak"},
					"bee": {"command": "bee"},
					"mole": {"command": "mole"},
					"ant": {"command": "ant"}
				}
			},
			"alpha": {},
			"kilo": {}
		}
	}`
	installListTestHarness(t, home, "ordered", hj)

	want := "Profiles:\n" +
		"  alpha\n" +
		"  kilo\n" +
		"  mike    hooks: after_tool, before_prompt, before_tool, on_stop    mcp_servers: ant, bee, mole, yak\n" +
		"  zulu\n"
	for range 20 {
		var stdout bytes.Buffer
		if err := cmdInfoTo([]string{"local/ordered"}, &stdout, io.Discard); err != nil {
			t.Fatalf("cmdInfoTo: %v", err)
		}
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("info output:\n%s\nwant it to contain:\n%s", stdout.String(), want)
		}
	}
}

func TestCmdInfoTextNoProvenance(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	installListTestHarness(t, home, "bare", `{"name": "bare", "version": "0.1.0"}`)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/bare"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}

	out := stdout.String()
	// Should show dashes for missing provenance
	if !strings.Contains(out, "Installed:    -") {
		t.Error("expected dash for missing install date")
	}
	if !strings.Contains(out, "Source:       -") {
		t.Error("expected dash for missing source")
	}
	// Should show (none) for empty sections
	if !strings.Contains(out, "(none)") {
		t.Error("expected (none) for empty sections")
	}
}

func TestCmdInfoJSONNamespacedPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	installListTestHarnessNS(t, home, "eyelock/assistants", "planner",
		`{"name":"planner","version":"1.0.0","default_vendor":"claude"}`)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"eyelock/assistants/planner", "--format", "json"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}

	var env infoEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}

	wantPath := filepath.Join(home, "harnesses", "eyelock--assistants--planner")
	if env.Harness.Path != wantPath {
		t.Errorf("path = %q, want %q", env.Harness.Path, wantPath)
	}
	if env.Harness.Manifest == nil {
		t.Fatal("manifest is nil")
	}
}

func TestCmdInfoTextNoVendor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	installListTestHarness(t, home, "no-vendor", `{"name": "no-vendor", "version": "0.1.0"}`)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/no-vendor"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}

	if !strings.Contains(stdout.String(), "Vendor:       -") {
		t.Error("expected dash for missing vendor")
	}
}

// TestCmdInfoJSON_SchemaRoundTrip validates real ynh info output against
// the published info schema.
func TestCmdInfoJSON_SchemaRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installListTestHarness(t, home, "rt", `{
		"name": "rt",
		"version": "0.1.0",
		"default_vendor": "claude",
		"installed_from": {
			"source_type": "local",
			"source": "/tmp/rt",
			"installed_at": "2026-05-13T12:00:00Z"
		}
	}`)
	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"--format", "json", "local/rt"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}
	var v any
	if err := json.Unmarshal(stdout.Bytes(), &v); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}
	schema, err := clischema.Get("info")
	if err != nil {
		t.Fatalf("Get info schema: %v", err)
	}
	if err := schema.Validate(v); err != nil {
		t.Errorf("info JSON does not validate: %v\noutput: %s", err, stdout.String())
	}
}

// infoSection returns the indented lines under a "<header>:" line of
// ynh info's text output, up to the blank line that ends the section.
func infoSection(out, header string) []string {
	var lines []string
	in := false
	for _, l := range strings.Split(out, "\n") {
		if l == header+":" {
			in = true
			continue
		}
		if in {
			if l == "" {
				break
			}
			lines = append(lines, l)
		}
	}
	return lines
}

func TestCmdInfoText_LocalIncludes(t *testing.T) {
	tests := []struct {
		name     string
		includes string
		want     []string
	}{
		{
			name:     "local include",
			includes: `[{"local": "extras"}]`,
			want:     []string{"  extras"},
		},
		{
			name:     "local include with path and pick",
			includes: `[{"local": "../shared", "path": "skills", "pick": ["skills/a", "skills/b"]}]`,
			want:     []string{"  ../shared  path=skills  pick=[skills/a, skills/b]"},
		},
		{
			name: "local plus git",
			includes: `[
				{"local": "extras"},
				{"git": "github.com/eyelock/assistants", "path": "skills/dev", "ref": "v2"}
			]`,
			want: []string{
				"  extras",
				"  github.com/eyelock/assistants  path=skills/dev  ref=v2  (floating)",
			},
		},
		{
			name: "pinned, floating and short SHA",
			includes: `[
				{"git": "github.com/example/a", "ref": "abc1234567890abcdef1234567890abcdef12345"},
				{"git": "github.com/example/b"},
				{"git": "github.com/example/c", "ref": "abc1234"}
			]`,
			want: []string{
				"  github.com/example/a  ref=abc1234567890abcdef1234567890abcdef12345  (pinned)",
				"  github.com/example/b  (floating)",
				"  github.com/example/c  ref=abc1234  (floating: short SHA is not pinned, use the full 40 characters)",
			},
		},
		{
			name:     "no includes",
			includes: `[]`,
			want:     []string{"  (none)"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			installListTestHarness(t, home, "inc", `{"name": "inc", "version": "0.1.0", "includes": `+tt.includes+`}`)

			var stdout bytes.Buffer
			if err := cmdInfoTo([]string{"local/inc"}, &stdout, io.Discard); err != nil {
				t.Fatalf("cmdInfoTo: %v", err)
			}
			got := infoSection(stdout.String(), "Includes")
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Errorf("Includes section:\ngot  %q\nwant %q\nfull output:\n%s", got, tt.want, stdout.String())
			}
		})
	}
}

// installInfoIncludeChain installs local/root, which includes harness mid,
// which includes harness leaf, each declaring an MCP server of its own. root
// also replaces a server mid declares and removes one leaf declares.
func installInfoIncludeChain(t *testing.T, home string) {
	t.Helper()
	src := t.TempDir()
	leaf := filepath.Join(src, "leaf")
	mid := filepath.Join(src, "mid")
	for dir, body := range map[string]string{
		leaf: `{"name": "leaf", "version": "0.1.0", "mcp_servers": {
			"leaf-db": {"command": "leaf-mcp"},
			"dropped": {"command": "dropped-mcp"}
		}}`,
		mid: `{"name": "mid", "version": "0.1.0", "includes": [{"local": "` + leaf + `"}],
			"mcp_servers": {
				"mid-api": {"url": "https://mid.example.com/mcp"},
				"shadowed": {"command": "mid-shadowed"}
			}}`,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writePluginJSONFile(dir, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	installListTestHarness(t, home, "root", `{"name": "root", "version": "0.1.0",
		"includes": [{"local": "`+mid+`"}],
		"mcp_servers": {
			"own": {"command": "own-mcp"},
			"shadowed": {"command": "root-shadowed"},
			"dropped": null
		}}`)
}

// #548 item 3: info lists the servers a run carries, from every harness the
// includes reach, with where each came from.
func TestCmdInfoText_IncludedMCPServersWithProvenance(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installInfoIncludeChain(t, home)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/root"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}
	got := infoSection(stdout.String(), "MCP Servers")
	want := []string{
		"  leaf-db: leaf-mcp  (from mid > leaf)",
		"  mid-api: https://mid.example.com/mcp  (from mid)",
		"  own: own-mcp  (own)",
		"  shadowed: root-shadowed  (own)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("MCP Servers section:\ngot  %q\nwant %q\nfull output:\n%s", got, want, stdout.String())
	}
}

func TestCmdInfoJSON_IncludedMCPServersWithProvenance(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installInfoIncludeChain(t, home)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/root", "--format", "json"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}
	var env infoEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	want := []infoMCPServer{
		{Name: "leaf-db", Source: "mid > leaf", Command: "leaf-mcp"},
		{Name: "mid-api", Source: "mid", URL: "https://mid.example.com/mcp"},
		{Name: "own", Source: "root", Command: "own-mcp"},
		{Name: "shadowed", Source: "root", Command: "root-shadowed"},
	}
	if !slices.Equal(env.Harness.MCPServers, want) {
		t.Errorf("mcp_servers:\ngot  %+v\nwant %+v", env.Harness.MCPServers, want)
	}
	if env.Harness.MCPServersError != "" {
		t.Errorf("mcp_servers_error = %q, want none", env.Harness.MCPServersError)
	}

	var v any
	if err := json.Unmarshal(stdout.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	schema, err := clischema.Get("info")
	if err != nil {
		t.Fatalf("Get info schema: %v", err)
	}
	if err := schema.Validate(v); err != nil {
		t.Errorf("info JSON does not validate: %v\noutput: %s", err, stdout.String())
	}
}

// An include that is not in the cache is not fetched: info lists the
// harness's own servers and says the included ones are missing, rather than
// presenting a partial list as complete.
func TestCmdInfo_UncachedIncludeIsReportedNotFetched(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installListTestHarness(t, home, "remote", `{"name": "remote", "version": "0.1.0",
		"includes": [{"git": "github.com/eyelock/does-not-exist-ynh-test"}],
		"mcp_servers": {"own": {"command": "own-mcp"}}}`)

	var text bytes.Buffer
	if err := cmdInfoTo([]string{"local/remote"}, &text, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}
	got := infoSection(text.String(), "MCP Servers")
	if len(got) != 2 || got[0] != "  own: own-mcp  (own)" ||
		!strings.HasPrefix(got[1], "  servers from includes not shown: ") {
		t.Errorf("MCP Servers section: %q", got)
	}

	var js bytes.Buffer
	if err := cmdInfoTo([]string{"local/remote", "--format", "json"}, &js, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo json: %v", err)
	}
	var env infoEnvelope
	if err := json.Unmarshal(js.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if len(env.Harness.MCPServers) != 1 || env.Harness.MCPServersError == "" {
		t.Errorf("mcp_servers %+v, error %q: want own server and an error", env.Harness.MCPServers, env.Harness.MCPServersError)
	}
	var v any
	_ = json.Unmarshal(js.Bytes(), &v)
	schema, _ := clischema.Get("info")
	if err := schema.Validate(v); err != nil {
		t.Errorf("info JSON does not validate: %v", err)
	}
}

// installInfoProfileChain installs local/root, which includes harness mid.
// root's profile "work" adds a server, drops one and replaces a hook; its
// focus "triage" selects "work". mid's profile "ci" adds a server, and its
// focus "review" selects "ci".
func installInfoProfileChain(t *testing.T, home string) {
	t.Helper()
	mid := filepath.Join(t.TempDir(), "mid")
	if err := os.MkdirAll(mid, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writePluginJSONFile(mid, []byte(`{"name": "mid", "version": "0.1.0",
		"mcp_servers": {"mid-api": {"command": "mid-mcp"}},
		"profiles": {"ci": {"mcp_servers": {"ci-runner": {"command": "ci-mcp"}}}},
		"focuses": {"review": {"profile": "ci", "prompt": "Review it"}}}`)); err != nil {
		t.Fatal(err)
	}
	installListTestHarness(t, home, "root", `{"name": "root", "version": "0.1.0",
		"includes": [{"local": "`+mid+`"}],
		"hooks": {"before_tool": [{"command": "echo base"}]},
		"mcp_servers": {"own": {"command": "own-mcp"}, "gone": {"command": "gone-mcp"}},
		"profiles": {"work": {
			"hooks": {"before_tool": [{"command": "echo work"}]},
			"mcp_servers": {"work-db": {"command": "work-mcp"}, "gone": null}
		}},
		"focuses": {
			"triage": {"profile": "work", "prompt": "Triage it"},
			"plain": {"prompt": "Just look"}
		}}`)
}

// ynw-9cc.10: --profile and --focus show what a run with that selection
// carries, not only the servers of a run with no profile.
func TestCmdInfoText_SelectionShowsWhatARunCarries(t *testing.T) {
	base := []string{
		"  gone: gone-mcp  (own)",
		"  mid-api: mid-mcp  (from mid)",
		"  own: own-mcp  (own)",
	}
	work := []string{
		"  mid-api: mid-mcp  (from mid)",
		"  own: own-mcp  (own)",
		"  work-db: work-mcp  (own)",
	}
	tests := []struct {
		name     string
		args     []string
		selected string
		servers  []string
		hook     string
	}{
		{"no selection", nil, "", base, "  before_tool: echo base"},
		{"root profile", []string{"--profile", "work"}, "profile work", work, "  before_tool: echo work"},
		{"root focus selects its profile", []string{"--focus", "triage"}, "focus triage, profile work", work, "  before_tool: echo work"},
		{"root focus without a profile", []string{"--focus", "plain"}, "focus plain", base, "  before_tool: echo base"},
		{"included harness's profile", []string{"--profile", "mid:ci"}, "profile mid:ci", []string{
			"  ci-runner: ci-mcp  (from mid)",
			"  gone: gone-mcp  (own)",
			"  mid-api: mid-mcp  (from mid)",
			"  own: own-mcp  (own)",
		}, "  before_tool: echo base"},
		{"both kinds of profile", []string{"--profile", "work", "--profile", "mid:ci"}, "profile work, mid:ci", []string{
			"  ci-runner: ci-mcp  (from mid)",
			"  mid-api: mid-mcp  (from mid)",
			"  own: own-mcp  (own)",
			"  work-db: work-mcp  (own)",
		}, "  before_tool: echo work"},
		{"included harness's focus", []string{"--focus", "mid:review"}, "focus mid:review, profile mid:ci", []string{
			"  ci-runner: ci-mcp  (from mid)",
			"  gone: gone-mcp  (own)",
			"  mid-api: mid-mcp  (from mid)",
			"  own: own-mcp  (own)",
		}, "  before_tool: echo base"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			installInfoProfileChain(t, home)

			var stdout bytes.Buffer
			if err := cmdInfoTo(append([]string{"local/root"}, tt.args...), &stdout, io.Discard); err != nil {
				t.Fatalf("cmdInfoTo: %v", err)
			}
			out := stdout.String()
			if got := infoSection(out, "MCP Servers"); strings.Join(got, "\n") != strings.Join(tt.servers, "\n") {
				t.Errorf("MCP Servers section:\ngot  %q\nwant %q\nfull output:\n%s", got, tt.servers, out)
			}
			if got := infoSection(out, "Hooks"); len(got) != 1 || got[0] != tt.hook {
				t.Errorf("Hooks section: got %q, want [%q]", got, tt.hook)
			}
			wantLine := "Selected:     " + tt.selected + "\n"
			if tt.selected == "" {
				if strings.Contains(out, "Selected:") {
					t.Errorf("no selection, yet output has a Selected line:\n%s", out)
				}
			} else if !strings.Contains(out, wantLine) {
				t.Errorf("want %q in output:\n%s", wantLine, out)
			}
			// Profiles and focuses are listed as declared, whatever is selected.
			if got := infoSection(out, "Profiles"); len(got) != 1 || !strings.HasPrefix(got[0], "  work    hooks: before_tool    mcp_servers: gone, work-db") {
				t.Errorf("Profiles section: %q", got)
			}
		})
	}
}

func TestCmdInfoJSON_Selection(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    *infoSelection
		servers []string
	}{
		{"none", nil, nil, []string{"gone", "mid-api", "own"}},
		{"root profile", []string{"--profile", "work"}, &infoSelection{Profiles: []string{"work"}}, []string{"mid-api", "own", "work-db"}},
		{"root focus", []string{"--focus", "triage"}, &infoSelection{Focus: "triage", Profiles: []string{"work"}}, []string{"mid-api", "own", "work-db"}},
		{"root focus without a profile", []string{"--focus", "plain"}, &infoSelection{Focus: "plain"}, []string{"gone", "mid-api", "own"}},
		{"included focus", []string{"--focus", "mid:review"}, &infoSelection{Focus: "mid:review", Profiles: []string{"mid:ci"}}, []string{"ci-runner", "gone", "mid-api", "own"}},
	}
	schema, err := clischema.Get("info")
	if err != nil {
		t.Fatalf("Get info schema: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			installInfoProfileChain(t, home)

			var stdout bytes.Buffer
			args := append([]string{"local/root", "--format", "json"}, tt.args...)
			if err := cmdInfoTo(args, &stdout, io.Discard); err != nil {
				t.Fatalf("cmdInfoTo: %v", err)
			}
			var env infoEnvelope
			if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
				t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
			}
			var names []string
			for _, s := range env.Harness.MCPServers {
				names = append(names, s.Name)
			}
			if !slices.Equal(names, tt.servers) {
				t.Errorf("mcp_servers = %v, want %v", names, tt.servers)
			}
			got := env.Harness.Selection
			if (got == nil) != (tt.want == nil) || got != nil && (got.Focus != tt.want.Focus || !slices.Equal(got.Profiles, tt.want.Profiles)) {
				t.Errorf("selection = %+v, want %+v", got, tt.want)
			}
			if tt.want == nil && strings.Contains(stdout.String(), `"selection"`) {
				t.Errorf("selection emitted with no flag:\n%s", stdout.String())
			}
			var v any
			if err := json.Unmarshal(stdout.Bytes(), &v); err != nil {
				t.Fatal(err)
			}
			if err := schema.Validate(v); err != nil {
				t.Errorf("info JSON does not validate: %v\noutput: %s", err, stdout.String())
			}
		})
	}
}

func TestCmdInfo_SelectionErrors(t *testing.T) {
	tests := []struct {
		name    string
		harness string
		args    []string
		want    string
	}{
		{"focus and profile", "root", []string{"--focus", "triage", "--profile", "work"}, "cannot use --focus and --profile together"},
		{"profile without value", "root", []string{"--profile"}, "--profile requires a value"},
		{"focus without value", "root", []string{"--focus"}, "--focus requires a value"},
		{"focus twice", "root", []string{"--focus", "triage", "--focus", "plain"}, "--focus given twice"},
		{"profile twice for the root", "root", []string{"--profile", "work", "--profile", "other"}, "--profile given twice"},
		{"unknown profile", "root", []string{"--profile", "nope"}, `profile "nope" not defined`},
		{"unknown focus", "root", []string{"--focus", "nope"}, `focus "nope" not defined in harness (available: [plain triage])`},
		{"unknown namespace", "root", []string{"--profile", "nah:ci"}, `no included harness has namespace "nah"`},
		{"unknown included profile", "root", []string{"--profile", "mid:nope"}, `"nope"`},
		{"unknown included focus", "root", []string{"--focus", "mid:nope"}, `focus "nope" not defined in included harness "mid"`},
		{"namespace with no includes", "solo", []string{"--focus", "mid:review"}, `no included harness has namespace "mid" (the harness includes no other harnesses)`},
		{"focus on a harness without focuses", "solo", []string{"--focus", "x"}, "the harness declares no focuses"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			installInfoProfileChain(t, home)
			installListTestHarness(t, home, "solo", `{"name": "solo", "version": "0.1.0"}`)

			err := cmdInfoTo(append([]string{"local/" + tt.harness}, tt.args...), io.Discard, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("text: err = %v, want it to contain %q", err, tt.want)
			}

			var stderr bytes.Buffer
			args := append([]string{"local/" + tt.harness, "--format", "json"}, tt.args...)
			if err := cmdInfoTo(args, io.Discard, &stderr); err == nil {
				t.Fatal("json: want an error")
			}
			var env struct {
				Error struct{ Code, Message string } `json:"error"`
			}
			if err := json.Unmarshal(stderr.Bytes(), &env); err != nil {
				t.Fatalf("json error envelope: %v\n%s", err, stderr.String())
			}
			if env.Error.Code != errCodeInvalidInput || !strings.Contains(env.Error.Message, tt.want) {
				t.Errorf("json error = %+v, want code %s and %q", env.Error, errCodeInvalidInput, tt.want)
			}
		})
	}
}

// A namespaced selection cannot be shown when its include is not in the
// cache, so it is an error; with no selection the same harness still shows
// its own servers and says why the included ones are missing.
func TestCmdInfo_NamespacedSelectionNeedsTheIncludeCached(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installListTestHarness(t, home, "remote", `{"name": "remote", "version": "0.1.0",
		"includes": [{"git": "github.com/eyelock/does-not-exist-ynh-test"}],
		"mcp_servers": {"own": {"command": "own-mcp"}}}`)

	if err := cmdInfoTo([]string{"local/remote", "--profile", "x:y"}, io.Discard, io.Discard); err == nil {
		t.Error("want an error for a namespaced profile whose include is not cached")
	}
	if err := cmdInfoTo([]string{"local/remote"}, io.Discard, io.Discard); err != nil {
		t.Errorf("no selection: %v", err)
	}
}

// A bad selection fails before --check-updates probes anything over the
// network.
func TestCmdInfoJSON_BadSelectionFailsBeforeCheckUpdates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installListTestHarness(t, home, "probed", `{
		"name": "probed",
		"version": "0.1.0",
		"includes": [{"git": "github.com/example/repo", "ref": "main"}]
	}`)

	probed := false
	original := resolver.LsRemoteFunc
	resolver.LsRemoteFunc = func(string, string) (string, error) {
		probed = true
		return "", errors.New("stubbed")
	}
	t.Cleanup(func() { resolver.LsRemoteFunc = original })

	args := []string{"local/probed", "--format", "json", "--check-updates", "--focus", "nope"}
	if err := cmdInfoTo(args, io.Discard, io.Discard); err == nil {
		t.Fatal("want an error for an unknown focus")
	}
	if probed {
		t.Error("--check-updates probed the network before the selection was checked")
	}

	// The probe does run for a valid request, so the check above means something.
	if err := cmdInfoTo([]string{"local/probed", "--format", "json", "--check-updates"}, io.Discard, io.Discard); err != nil {
		t.Fatalf("valid request: %v", err)
	}
	if !probed {
		t.Error("--check-updates did not probe the include on a valid request")
	}
}

// installInfoHookChain installs local/root, which includes harness on with
// "hooks": true and harness off without it. on declares a "./" script hook
// and a profile "ci" that adds a hook; off declares a hook a run does not
// carry. root declares hooks of its own on two events.
func installInfoHookChain(t *testing.T, home string) {
	t.Helper()
	src := t.TempDir()
	on := filepath.Join(src, "on")
	off := filepath.Join(src, "off")
	for dir, body := range map[string]string{
		on: `{"name": "on", "version": "0.1.0",
			"hooks": {
				"before_tool": [{"command": "./check.sh --strict", "matcher": "Bash"}],
				"on_stop": [{"command": "echo on-stop"}]
			},
			"profiles": {"ci": {"hooks": {"after_tool": [{"command": "echo ci"}]}}}}`,
		off: `{"name": "off", "version": "0.1.0",
			"hooks": {"before_prompt": [{"command": "echo off"}]}}`,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writePluginJSONFile(dir, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	installListTestHarness(t, home, "root", `{"name": "root", "version": "0.1.0",
		"includes": [{"local": "`+on+`", "hooks": true}, {"local": "`+off+`"}],
		"hooks": {
			"before_tool": [{"command": "echo base"}],
			"after_tool": [{"command": "echo root-after"}]
		}}`)
}

// ynw-9cc.14: the Hooks section shows every hook a run carries, sorted by
// event: included harnesses' with their source, those of an include without
// consent marked not active, and with a selection what that run carries.
func TestCmdInfoText_HooksARunCarries(t *testing.T) {
	notActive := `  before_prompt: not active, from off (add "hooks": true to the include)`
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"no selection", nil, []string{
			"  after_tool: echo root-after",
			"  before_tool: ./scripts/_include/on/check.sh --strict  (matcher=Bash)  (from on)",
			"  before_tool: echo base",
			"  on_stop: echo on-stop  (from on)",
			notActive,
		}},
		{"included harness's profile", []string{"--profile", "on:ci"}, []string{
			"  after_tool: echo ci  (from on)",
			"  after_tool: echo root-after",
			"  before_tool: ./scripts/_include/on/check.sh --strict  (matcher=Bash)  (from on)",
			"  before_tool: echo base",
			"  on_stop: echo on-stop  (from on)",
			notActive,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			installInfoHookChain(t, home)
			// Event order comes from a map: run a few times so an unsorted
			// listing is caught.
			for range 5 {
				var stdout bytes.Buffer
				if err := cmdInfoTo(append([]string{"local/root"}, tt.args...), &stdout, io.Discard); err != nil {
					t.Fatalf("cmdInfoTo: %v", err)
				}
				if got := infoSection(stdout.String(), "Hooks"); strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
					t.Fatalf("Hooks section:\ngot  %q\nwant %q\nfull output:\n%s", got, tt.want, stdout.String())
				}
			}
		})
	}
}

func TestCmdInfoJSON_HooksARunCarries(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installInfoHookChain(t, home)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/root", "--format", "json", "--profile", "on:ci"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}
	var env infoEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	want := []infoHook{
		{Event: "after_tool", Source: "on", Command: "echo ci"},
		{Event: "after_tool", Source: "root", Command: "echo root-after"},
		{Event: "before_tool", Source: "on", Command: "./scripts/_include/on/check.sh --strict", Matcher: "Bash"},
		{Event: "before_tool", Source: "root", Command: "echo base"},
		{Event: "on_stop", Source: "on", Command: "echo on-stop"},
	}
	if !slices.Equal(env.Harness.Hooks, want) {
		t.Errorf("hooks:\ngot  %+v\nwant %+v", env.Harness.Hooks, want)
	}
	if wantNA := []infoHookOrigin{{Event: "before_prompt", Source: "off"}}; !slices.Equal(env.Harness.HooksNotActive, wantNA) {
		t.Errorf("hooks_not_active = %+v, want %+v", env.Harness.HooksNotActive, wantNA)
	}
	if env.Harness.HooksError != "" {
		t.Errorf("hooks_error = %q, want none", env.Harness.HooksError)
	}

	var v any
	if err := json.Unmarshal(stdout.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	schema, err := clischema.Get("info")
	if err != nil {
		t.Fatalf("Get info schema: %v", err)
	}
	if err := schema.Validate(v); err != nil {
		t.Errorf("info JSON does not validate: %v\noutput: %s", err, stdout.String())
	}
}

// A harness with no hooks emits an empty hooks array, and an include that is
// not cached leaves the harness's own hooks with the reason the rest are
// missing.
func TestCmdInfo_HooksWithoutIncludes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installListTestHarness(t, home, "bare", `{"name": "bare", "version": "0.1.0"}`)
	installListTestHarness(t, home, "remote", `{"name": "remote", "version": "0.1.0",
		"includes": [{"git": "github.com/eyelock/does-not-exist-ynh-test", "hooks": true}],
		"hooks": {"on_stop": [{"command": "echo own"}]}}`)

	var bare bytes.Buffer
	if err := cmdInfoTo([]string{"local/bare", "--format", "json"}, &bare, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}
	if !strings.Contains(bare.String(), `"hooks": []`) {
		t.Errorf("want an empty hooks array:\n%s", bare.String())
	}

	var text bytes.Buffer
	if err := cmdInfoTo([]string{"local/remote"}, &text, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}
	got := infoSection(text.String(), "Hooks")
	if len(got) != 2 || got[0] != "  on_stop: echo own" ||
		!strings.HasPrefix(got[1], "  hooks from includes not shown: ") {
		t.Errorf("Hooks section: %q", got)
	}

	var js bytes.Buffer
	if err := cmdInfoTo([]string{"local/remote", "--format", "json"}, &js, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo json: %v", err)
	}
	var env infoEnvelope
	if err := json.Unmarshal(js.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if len(env.Harness.Hooks) != 1 || env.Harness.HooksError == "" {
		t.Errorf("hooks %+v, error %q: want own hook and an error", env.Harness.Hooks, env.Harness.HooksError)
	}
}

// #547: info resolves an include cycle and shows the include that closes it,
// as a note under Includes in text and in include_notes in JSON.
func TestCmdInfo_IncludeCycleIsANote(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	src := t.TempDir()
	a, b := filepath.Join(src, "a"), filepath.Join(src, "b")
	for dir, body := range map[string]string{
		a: `{"name": "a", "version": "0.1.0", "includes": [{"local": "` + b + `"}], "mcp_servers": {"a-db": {"command": "a-mcp"}}}`,
		b: `{"name": "b", "version": "0.1.0", "includes": [{"local": "` + a + `"}]}`,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writePluginJSONFile(dir, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	installListTestHarness(t, home, "root", `{"name": "root", "version": "0.1.0", "includes": [{"local": "`+a+`"}]}`)
	note := "include cycle: root -> a -> b -> a; a is already included, so this include adds nothing"

	var text bytes.Buffer
	if err := cmdInfoTo([]string{"local/root"}, &text, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}
	if got := infoSection(text.String(), "Includes"); !slices.Contains(got, "  note: "+note) {
		t.Errorf("Includes section = %q, want the note %q", got, note)
	}
	if got := infoSection(text.String(), "MCP Servers"); !slices.Contains(got, "  a-db: a-mcp  (from a)") {
		t.Errorf("MCP Servers = %q; the cycle's harnesses must still be composed", got)
	}

	var js bytes.Buffer
	if err := cmdInfoTo([]string{"local/root", "--format", "json"}, &js, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo json: %v", err)
	}
	var env infoEnvelope
	if err := json.Unmarshal(js.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(env.Harness.IncludeNotes, []string{note}) {
		t.Errorf("include_notes = %q, want %q", env.Harness.IncludeNotes, note)
	}
	var v any
	if err := json.Unmarshal(js.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	schema, err := clischema.Get("info")
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate(v); err != nil {
		t.Errorf("info JSON does not validate: %v", err)
	}
}

// A delegates_to entry's profile or focus is shown by ynh info, in text and
// in JSON (optional fields, present only when the entry names one), and the
// JSON still validates; ynh ls --format json carries the same fields.
func TestCmdInfo_DelegateSelection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installListTestHarness(t, home, "sel", `{"name": "sel", "version": "0.1.0", "delegates_to": [
		{"git": "github.com/eyelock/reviewer", "profile": "strict"},
		{"git": "github.com/eyelock/triager", "path": "h", "focus": "ci-failures"},
		{"git": "github.com/eyelock/helper"}
	]}`)

	var stdout bytes.Buffer
	if err := cmdInfoTo([]string{"local/sel"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdInfoTo: %v", err)
	}
	want := []string{
		"  github.com/eyelock/reviewer  profile=strict  transport=a2a (default)",
		"  github.com/eyelock/triager  path=h  focus=ci-failures  transport=a2a (default)",
		"  github.com/eyelock/helper  transport=a2a (default)",
	}
	if got := infoSection(stdout.String(), "Delegates to"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Delegates to section:\ngot  %q\nwant %q", got, want)
	}

	for _, cmd := range []struct {
		name string
		run  func([]string, io.Writer, io.Writer) error
		args []string
		path func(map[string]any) []any
	}{
		{"info", cmdInfoTo, []string{"local/sel", "--format", "json"}, func(v map[string]any) []any {
			return v["harness"].(map[string]any)["delegates_to"].([]any)
		}},
		{"list", cmdListTo, []string{"--format", "json"}, func(v map[string]any) []any {
			return v["harnesses"].([]any)[0].(map[string]any)["delegates_to"].([]any)
		}},
	} {
		t.Run(cmd.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := cmd.run(cmd.args, &out, io.Discard); err != nil {
				t.Fatalf("%v", err)
			}
			var v map[string]any
			if err := json.Unmarshal(out.Bytes(), &v); err != nil {
				t.Fatal(err)
			}
			schema, err := clischema.Get(cmd.name)
			if err != nil {
				t.Fatal(err)
			}
			if err := schema.Validate(any(v)); err != nil {
				t.Errorf("does not validate: %v\n%s", err, out.String())
			}
			dels := cmd.path(v)
			if len(dels) != 3 {
				t.Fatalf("delegates_to = %v", dels)
			}
			d0, d1, d2 := dels[0].(map[string]any), dels[1].(map[string]any), dels[2].(map[string]any)
			if d0["profile"] != "strict" || d0["focus"] != nil || d1["focus"] != "ci-failures" || d1["profile"] != nil {
				t.Errorf("selection not carried: %v, %v", d0, d1)
			}
			if _, ok := d2["profile"]; ok {
				t.Errorf("an entry with no selection must omit the fields: %v", d2)
			}
			if _, ok := d2["focus"]; ok {
				t.Errorf("an entry with no selection must omit the fields: %v", d2)
			}
		})
	}
}

// ynh info and ynh ls show each delegate's resolved transport and where it came
// from: the entry, the harness's default, or the built-in default.
func TestCmdInfo_DelegateTransport(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	installListTestHarness(t, home, "tr", `{"name": "tr", "version": "0.1.0", "transport": "native", "delegates_to": [
		{"git": "github.com/eyelock/a", "transport": "a2a"},
		{"git": "github.com/eyelock/b"},
		{"git": "github.com/eyelock/c", "transport": "native"}
	]}`)
	installListTestHarness(t, home, "plain", `{"name": "plain", "version": "0.1.0", "delegates_to": [{"git": "github.com/eyelock/d"}]}`)

	var out bytes.Buffer
	if err := cmdInfoTo([]string{"local/tr"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"  github.com/eyelock/a  transport=a2a (entry)",
		"  github.com/eyelock/b  transport=native (harness)",
		"  github.com/eyelock/c  transport=native (entry)",
	}
	if got := infoSection(out.String(), "Delegates to"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("text:\ngot  %q\nwant %q", got, want)
	}

	for id, wantPairs := range map[string][][2]string{
		"local/tr":    {{"a2a", "entry"}, {"native", "harness"}, {"native", "entry"}},
		"local/plain": {{"a2a", "default"}},
	} {
		out.Reset()
		if err := cmdInfoTo([]string{id, "--format", "json"}, &out, io.Discard); err != nil {
			t.Fatal(err)
		}
		var v map[string]any
		if err := json.Unmarshal(out.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		schema, err := clischema.Get("info")
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(any(v)); err != nil {
			t.Errorf("%s does not validate: %v", id, err)
		}
		dels := v["harness"].(map[string]any)["delegates_to"].([]any)
		if len(dels) != len(wantPairs) {
			t.Fatalf("%s: delegates_to = %v", id, dels)
		}
		for i, w := range wantPairs {
			d := dels[i].(map[string]any)
			if d["transport"] != w[0] || d["transport_from"] != w[1] {
				t.Errorf("%s delegate %d: transport %v from %v, want %s from %s", id, i, d["transport"], d["transport_from"], w[0], w[1])
			}
		}
	}
}

// info takes the same forms for a harness as delegate add, run and check: an
// installed id, or a path to a harness folder, "." included.
func TestCmdInfoAcceptsPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)

	dir := t.TempDir()
	if err := writePluginJSONFile(dir, []byte(`{"name": "pathy", "version": "1.0.0", "default_vendor": "claude"}`)); err != nil {
		t.Fatal(err)
	}

	for _, ref := range []string{dir, "."} {
		if ref == "." {
			t.Chdir(dir)
		}
		var stdout bytes.Buffer
		if err := cmdInfoTo([]string{ref}, &stdout, io.Discard); err != nil {
			t.Fatalf("info %q (text): %v", ref, err)
		}
		if !strings.Contains(stdout.String(), "pathy") {
			t.Errorf("info %q (text) lacks the harness name:\n%s", ref, stdout.String())
		}

		var js, errBuf bytes.Buffer
		if err := cmdInfoTo([]string{ref, "--format", "json"}, &js, &errBuf); err != nil {
			t.Fatalf("info %q (json): %v\n%s", ref, err, errBuf.String())
		}
		if !strings.Contains(js.String(), `"name": "pathy"`) {
			t.Errorf("info %q (json) lacks the harness name:\n%s", ref, js.String())
		}
	}
}

func TestCmdInfoMissingPathIsNotFound(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	err := cmdInfoTo([]string{filepath.Join(t.TempDir(), "nope"), "--format", "json"}, &stdout, &stderr)
	if !errors.Is(err, errStructuredReported) {
		t.Fatalf("expected errStructuredReported, got: %v", err)
	}
	if !strings.Contains(stderr.String(), errCodeNotFound) {
		t.Errorf("expected code %q: %s", errCodeNotFound, stderr.String())
	}
}

// #1401: info reads the harness's own repo at its committed content without
// writing in the cache, whether the cache holds that commit or an older one.
func TestCmdInfo_OwnRepoIncludeLeavesCacheUnchanged(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	// The temporary clone goes under TMPDIR, checked empty below.
	repo := t.TempDir()
	writeManifest := func(dir, body string) {
		t.Helper()
		d := filepath.Join(repo, dir)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writePluginJSONFile(d, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(msg string) {
		t.Helper()
		runGitInDir(t, repo, "add", "-A")
		runGitInDir(t, repo, "commit", "-qm", msg)
	}
	writeManifest("h", `{"name": "h", "version": "0.1.0", "default_vendor": "claude",
		"includes": [{"git": "..", "path": "inc"}]}`)
	writeManifest("inc", `{"name": "inc", "version": "0.1.0", "mcp_servers": {"one": {"command": "true"}}}`)
	initGitRepo(t, repo)
	commit("one")
	if err := cmdInstall([]string{filepath.Join(repo, "h")}); err != nil {
		t.Fatalf("install: %v", err)
	}

	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	cacheState := func() string {
		t.Helper()
		var b strings.Builder
		err := filepath.WalkDir(config.CacheDir(), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			fmt.Fprintln(&b, path, info.Size(), info.ModTime().UnixNano())
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	check := func(want ...string) {
		t.Helper()
		before := cacheState()
		var stdout bytes.Buffer
		if err := cmdInfoTo([]string{"local/h"}, &stdout, io.Discard); err != nil {
			t.Fatalf("info: %v", err)
		}
		if got := infoSection(stdout.String(), "MCP Servers"); !slices.Equal(got, want) {
			t.Errorf("MCP servers: got %q, want %q", got, want)
		}
		if after := cacheState(); after != before {
			t.Errorf("info changed the cache:\nbefore\n%s\nafter\n%s", before, after)
		}
		if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
			t.Errorf("temporary files left behind: %v %v", left, err)
		}
	}

	check("  one: true  (from ..//inc)")

	writeManifest("inc", `{"name": "inc", "version": "0.1.0", "mcp_servers": {
		"one": {"command": "true"}, "two": {"command": "true"}}}`)
	commit("two")
	check("  one: true  (from ..//inc)", "  two: true  (from ..//inc)")
}
