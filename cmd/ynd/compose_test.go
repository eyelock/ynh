package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func createComposeHarness(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	hj := map[string]any{
		"name":           "compose-test",
		"version":        "1.0.0",
		"description":    "Test harness for compose",
		"default_vendor": "claude",
		"hooks": map[string]any{
			"before_tool": []map[string]any{
				{"command": "echo before", "matcher": "Write"},
			},
		},
		"mcp_servers": map[string]any{
			"test-server": map[string]any{
				"command": "node",
				"args":    []string{"server.js"},
			},
		},
		"profiles": map[string]any{
			"staging": map[string]any{
				"hooks": map[string]any{
					"before_tool": []map[string]any{
						{"command": "echo staging"},
					},
				},
			},
		},
		"focuses": map[string]any{
			"quick": map[string]any{
				"prompt": "Be concise",
			},
			"review": map[string]any{
				"profile": "staging",
				"prompt":  "Review mode",
			},
		},
	}
	data, _ := json.MarshalIndent(hj, "", "  ")
	if err := writePluginJSONFile(dir, data); err != nil {
		t.Fatal(err)
	}

	// Create skills
	for _, name := range []string{"greet", "deploy"} {
		skillDir := filepath.Join(dir, "skills", name)
		if err := os.MkdirAll(skillDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"),
			[]byte("---\nname: "+name+"\n---\n"+name+" skill.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Create an agent
	agentDir := filepath.Join(dir, "agents")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "reviewer.md"),
		[]byte("---\nname: reviewer\n---\nReview code.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a rule
	ruleDir := filepath.Join(dir, "rules")
	if err := os.MkdirAll(ruleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ruleDir, "no-debug.md"),
		[]byte("No debug logging in production.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestCmdComposeJSONBasic(t *testing.T) {
	srcDir := createComposeHarness(t)

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{srcDir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}

	if got.Name != "compose-test" {
		t.Errorf("name = %q, want compose-test", got.Name)
	}
	if got.Version != "1.0.0" {
		t.Errorf("version = %q, want 1.0.0", got.Version)
	}
	if got.Description != "Test harness for compose" {
		t.Errorf("description = %q", got.Description)
	}
	if got.DefaultVendor != "claude" {
		t.Errorf("default_vendor = %q, want claude", got.DefaultVendor)
	}

	// Artifacts
	if got.Counts.Skills != 2 {
		t.Errorf("counts.skills = %d, want 2", got.Counts.Skills)
	}
	if got.Counts.Agents != 1 {
		t.Errorf("counts.agents = %d, want 1", got.Counts.Agents)
	}
	if got.Counts.Rules != 1 {
		t.Errorf("counts.rules = %d, want 1", got.Counts.Rules)
	}
	if got.Counts.Commands != 0 {
		t.Errorf("counts.commands = %d, want 0", got.Counts.Commands)
	}

	// Verify artifact details
	if len(got.Artifacts.Skills) != 2 {
		t.Fatalf("artifacts.skills = %d, want 2", len(got.Artifacts.Skills))
	}
	// Skills should be named and sourced from the harness
	for _, s := range got.Artifacts.Skills {
		if s.Source != "compose-test" {
			t.Errorf("skill %q source = %q, want compose-test", s.Name, s.Source)
		}
	}

	// Hooks
	if got.Hooks == nil {
		t.Fatal("hooks is nil")
	}
	bt, ok := got.Hooks["before_tool"]
	if !ok {
		t.Fatal("hooks missing before_tool")
	}
	if len(bt) != 1 || bt[0].Command != "echo before" {
		t.Errorf("hooks before_tool = %+v", bt)
	}
	if bt[0].Matcher != "Write" {
		t.Errorf("hooks before_tool matcher = %q, want Write", bt[0].Matcher)
	}

	// MCP Servers
	if got.MCPServers == nil {
		t.Fatal("mcp_servers is nil")
	}
	srv, ok := got.MCPServers["test-server"]
	if !ok {
		t.Fatal("mcp_servers missing test-server")
	}
	if srv.Command != "node" {
		t.Errorf("mcp command = %q, want node", srv.Command)
	}
	if srv.Type != "stdio" {
		t.Errorf("mcp type = %q, want the effective transport stdio", srv.Type)
	}

	// Profiles
	if len(got.Profiles) != 1 {
		t.Errorf("profiles = %v, want 1 entry", got.Profiles)
	}
	if _, ok := got.Profiles["staging"]; !ok {
		t.Errorf("profiles missing staging key, got %v", got.Profiles)
	}

	// Focuses
	if got.Focuses == nil {
		t.Fatal("focuses is nil")
	}
	if f, ok := got.Focuses["quick"]; !ok || f.Prompt != "Be concise" {
		t.Errorf("focus quick = %+v", got.Focuses["quick"])
	}
	if f, ok := got.Focuses["review"]; !ok || f.Profile != "staging" {
		t.Errorf("focus review = %+v", got.Focuses["review"])
	}

	// Includes and delegates should be empty arrays
	if len(got.Includes) != 0 {
		t.Errorf("includes should be empty, got %d", len(got.Includes))
	}
	if len(got.DelegatesTo) != 0 {
		t.Errorf("delegates_to should be empty, got %d", len(got.DelegatesTo))
	}

	// Output must end with a newline
	if !strings.HasSuffix(stdout.String(), "\n") {
		t.Error("JSON output does not end with a newline")
	}
}

func TestCmdComposeJSONEmptyArrays(t *testing.T) {
	dir := t.TempDir()

	hj := `{"name": "bare", "version": "0.1.0", "default_vendor": "claude"}`
	if err := writePluginJSONFile(dir, []byte(hj)); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{dir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	out := stdout.String()
	// Artifacts arrays should be []
	if !strings.Contains(out, `"skills": []`) {
		t.Errorf("expected skills: [], got: %s", out)
	}
	if !strings.Contains(out, `"agents": []`) {
		t.Errorf("expected agents: [], got: %s", out)
	}
	// Includes and delegates should be []
	if !strings.Contains(out, `"includes": []`) {
		t.Errorf("expected includes: [], got: %s", out)
	}
	if !strings.Contains(out, `"delegates_to": []`) {
		t.Errorf("expected delegates_to: [], got: %s", out)
	}
	// Profiles should be {} (empty object, not null)
	if !strings.Contains(out, `"profiles": {}`) {
		t.Errorf("expected profiles: {}, got: %s", out)
	}
}

func TestCmdComposeTextFormat(t *testing.T) {
	srcDir := createComposeHarness(t)

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{srcDir, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	out := stdout.String()
	if !strings.Contains(out, "compose-test") {
		t.Errorf("expected harness name in output")
	}
	if !strings.Contains(out, "Artifacts") {
		t.Errorf("expected Artifacts section")
	}
	if !strings.Contains(out, "greet") {
		t.Errorf("expected skill name in output")
	}
}

func TestCmdComposeNoArgs(t *testing.T) {
	// compose defaults to JSON, so the usage error is the envelope.
	var errb bytes.Buffer
	err := cmdComposeTo(nil, io.Discard, &errb)
	if !errors.Is(err, errStructuredReported) {
		t.Fatalf("expected the error envelope for no args, got %v", err)
	}
	if !strings.Contains(errb.String(), "usage") {
		t.Errorf("unexpected error: %s", errb.String())
	}
}

func TestCmdComposeUnknownFlag(t *testing.T) {
	err := cmdComposeTo([]string{"--nope"}, io.Discard, io.Discard)
	if err == nil {
		t.Fatal("expected error for unknown flag")
	}
}

func TestCmdComposeInvalidFormat(t *testing.T) {
	dir := t.TempDir()
	if err := writePluginJSONFile(dir, []byte(`{"name":"test","version":"0.1.0"}`)); err != nil {
		t.Fatal(err)
	}

	err := cmdComposeTo([]string{dir, "--format", "yaml"}, io.Discard, io.Discard)
	if err == nil {
		t.Fatal("expected error for invalid format")
	}
	if !strings.Contains(err.Error(), "yaml") {
		t.Errorf("error should mention yaml, got: %v", err)
	}
}

func TestCmdComposeNoDescription(t *testing.T) {
	dir := t.TempDir()
	if err := writePluginJSONFile(dir, []byte(`{"name":"bare","version":"0.1.0","default_vendor":"claude"}`)); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{dir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	if strings.Contains(stdout.String(), `"description"`) {
		t.Errorf("empty description should be omitted, got: %s", stdout.String())
	}
}

func TestCmdComposeWithDelegates(t *testing.T) {
	dir := t.TempDir()

	hj := map[string]any{
		"name":           "with-delegates",
		"version":        "1.0.0",
		"default_vendor": "claude",
		"delegates_to": []map[string]any{
			{"git": "github.com/eyelock/helper", "path": "harnesses/helper"},
		},
	}
	data, _ := json.MarshalIndent(hj, "", "  ")
	if err := writePluginJSONFile(dir, data); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{dir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(got.DelegatesTo) != 1 {
		t.Fatalf("delegates_to = %d, want 1", len(got.DelegatesTo))
	}
	if got.DelegatesTo[0].Git != "github.com/eyelock/helper" {
		t.Errorf("delegate git = %q", got.DelegatesTo[0].Git)
	}
	if got.DelegatesTo[0].Path != "harnesses/helper" {
		t.Errorf("delegate path = %q", got.DelegatesTo[0].Path)
	}
}

func TestCmdComposeWithProfile(t *testing.T) {
	srcDir := createComposeHarness(t)

	// With --profile staging, hooks should be replaced by the profile's hooks
	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{srcDir, "--profile", "staging"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// Profile merges hooks: staging replaces before_tool
	bt, ok := got.Hooks["before_tool"]
	if !ok {
		t.Fatal("hooks missing before_tool after profile merge")
	}
	if len(bt) != 1 || bt[0].Command != "echo staging" {
		t.Errorf("profile should replace before_tool hook, got: %+v", bt)
	}
}

func TestCmdComposeProfileEnvVar(t *testing.T) {
	srcDir := createComposeHarness(t)
	t.Setenv("YNH_PROFILE", "staging")

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{srcDir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// Should resolve profile from env var
	bt, ok := got.Hooks["before_tool"]
	if !ok {
		t.Fatal("hooks missing before_tool after env-var profile")
	}
	if len(bt) != 1 || bt[0].Command != "echo staging" {
		t.Errorf("env-var profile should replace before_tool hook, got: %+v", bt)
	}
}

func TestCmdComposeHarnessEnvVar(t *testing.T) {
	srcDir := createComposeHarness(t)
	t.Setenv("YNH_HARNESS", srcDir)

	var stdout bytes.Buffer
	// No positional arg — should resolve from env var
	if err := cmdComposeTo(nil, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Name != "compose-test" {
		t.Errorf("name = %q, want compose-test", got.Name)
	}
}

func TestCmdComposeTextRich(t *testing.T) {
	srcDir := createComposeHarness(t)

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{srcDir, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	out := stdout.String()

	// Identity
	if !strings.Contains(out, "compose-test") {
		t.Error("expected harness name")
	}
	if !strings.Contains(out, "1.0.0") {
		t.Error("expected version")
	}
	if !strings.Contains(out, "Test harness for compose") {
		t.Error("expected description")
	}
	if !strings.Contains(out, "claude") {
		t.Error("expected vendor")
	}

	// Artifacts
	if !strings.Contains(out, "greet") {
		t.Error("expected skill greet")
	}
	if !strings.Contains(out, "deploy") {
		t.Error("expected skill deploy")
	}
	if !strings.Contains(out, "reviewer") {
		t.Error("expected agent reviewer")
	}
	if !strings.Contains(out, "no-debug") {
		t.Error("expected rule no-debug")
	}

	// Hooks
	if !strings.Contains(out, "before_tool") {
		t.Error("expected hook event")
	}
	if !strings.Contains(out, "echo before") {
		t.Error("expected hook command")
	}
	if !strings.Contains(out, "matcher=Write") {
		t.Error("expected hook matcher")
	}

	// MCP Servers
	if !strings.Contains(out, "test-server") {
		t.Error("expected MCP server name")
	}
	if !strings.Contains(out, "node") {
		t.Error("expected MCP server command")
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

func TestCmdComposeMissingFormatValue(t *testing.T) {
	err := cmdComposeTo([]string{".", "--format"}, io.Discard, io.Discard)
	if err == nil {
		t.Fatal("expected error for missing --format value")
	}
}

func TestCmdComposeMissingHarnessValue(t *testing.T) {
	err := cmdComposeTo([]string{"--harness"}, io.Discard, io.Discard)
	if err == nil {
		t.Fatal("expected error for missing --harness value")
	}
}

func TestCmdComposeMissingProfileValue(t *testing.T) {
	err := cmdComposeTo([]string{".", "--profile"}, io.Discard, io.Discard)
	if err == nil {
		t.Fatal("expected error for missing --profile value")
	}
}

func TestCmdComposeHarnessFlag(t *testing.T) {
	srcDir := createComposeHarness(t)

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{"--harness", srcDir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Name != "compose-test" {
		t.Errorf("name = %q, want compose-test", got.Name)
	}
}

func TestCmdComposeExtraArg(t *testing.T) {
	srcDir := createComposeHarness(t)
	err := cmdComposeTo([]string{srcDir, "extra", "--format", "text"}, io.Discard, io.Discard)
	if err == nil {
		t.Fatal("expected error for extra argument")
	}
	if !strings.Contains(err.Error(), "unexpected") {
		t.Errorf("error should mention unexpected, got: %v", err)
	}
}

func TestCmdComposeHelp(t *testing.T) {
	err := cmdComposeTo([]string{"--help"}, io.Discard, io.Discard)
	if err != errHelp {
		t.Fatalf("expected errHelp, got: %v", err)
	}
}

func TestCmdComposePickFilterWithLocalInclude(t *testing.T) {
	// Regression: pickSet was built from "skills/name" paths but compared
	// against bare "name" values returned by ScanArtifactsDir, so picked
	// skills were always dropped.
	dir := t.TempDir()

	// Create include harness with two skills
	incDir := filepath.Join(dir, "include-harness")
	for _, name := range []string{"swift-lang", "go-lang"} {
		skillDir := filepath.Join(incDir, "skills", name)
		if err := os.MkdirAll(skillDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"),
			[]byte("---\nname: "+name+"\n---\n"+name+" skill.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := writePluginJSONFile(incDir, []byte(`{"name":"inc","version":"0.1.0","default_vendor":"claude"}`)); err != nil {
		t.Fatal(err)
	}

	// Main harness picks only swift-lang from the include
	hj := map[string]any{
		"name":           "main",
		"version":        "1.0.0",
		"default_vendor": "claude",
		"includes": []map[string]any{
			{"local": incDir, "pick": []string{"skills/swift-lang"}},
		},
	}
	data, _ := json.MarshalIndent(hj, "", "  ")
	if err := writePluginJSONFile(dir, data); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{dir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(got.Artifacts.Skills) != 1 {
		t.Fatalf("skills = %v, want exactly [swift-lang]", got.Artifacts.Skills)
	}
	if got.Artifacts.Skills[0].Name != "swift-lang" {
		t.Errorf("skill name = %q, want swift-lang", got.Artifacts.Skills[0].Name)
	}
}

func TestCmdComposeTextWithMCPURL(t *testing.T) {
	dir := t.TempDir()

	hj := map[string]any{
		"name":           "mcp-url-test",
		"version":        "1.0.0",
		"default_vendor": "claude",
		"mcp_servers": map[string]any{
			"remote": map[string]any{
				"url": "https://api.example.com/mcp",
			},
		},
	}
	data, _ := json.MarshalIndent(hj, "", "  ")
	if err := writePluginJSONFile(dir, data); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{dir, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}

	if !strings.Contains(stdout.String(), "https://api.example.com/mcp") {
		t.Error("expected URL MCP server in text output")
	}
}

func TestCompose_Sensors(t *testing.T) {
	dir := t.TempDir()
	hj := map[string]any{
		"name":    "sensor-h",
		"version": "0.1.0",
		"focuses": map[string]any{
			"audit": map[string]any{"prompt": "audit the diff"},
		},
		"sensors": map[string]any{
			"build": map[string]any{
				"category": "maintainability",
				"source":   map[string]any{"command": "make check"},
				"output":   map[string]any{"format": "text"},
			},
			"sec": map[string]any{
				"source": map[string]any{"focus": "audit"},
				"output": map[string]any{"format": "markdown"},
			},
			"inline-judge": map[string]any{
				"source": map[string]any{
					"focus": map[string]any{"prompt": "judge coverage"},
				},
				"output": map[string]any{"format": "markdown"},
			},
		},
	}
	data, _ := json.MarshalIndent(hj, "", "  ")
	if err := writePluginJSONFile(dir, data); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{dir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\noutput: %s", err, stdout.String())
	}
	if len(got.Sensors) != 3 {
		t.Fatalf("expected 3 sensors, got %d: %+v", len(got.Sensors), got.Sensors)
	}
	if got.Sensors["build"].Source.Command != "make check" {
		t.Errorf("build sensor command = %q", got.Sensors["build"].Source.Command)
	}
	if got.Sensors["sec"].Source.Focus == nil || got.Sensors["sec"].Source.Focus.Name != "audit" {
		t.Errorf("sec sensor focus = %+v", got.Sensors["sec"].Source.Focus)
	}
	inline := got.Sensors["inline-judge"].Source.Focus
	if inline == nil || !inline.Inline || inline.Prompt != "judge coverage" {
		t.Errorf("inline-judge focus = %+v", inline)
	}
}

// `ynd compose` exists to answer "where did this artifact come from". For a
// local include it answered nothing: the artifact's source and the include's
// identity both came back empty, because attribution read only the Git URL and
// `composeInclude` had no field for the local path at all.
//
// `local` is the low-friction adoption path the shipped ynh-guide skill (references/adopt.md)
// teaches, so this is the attribution a new adopter hits first.
func TestCompose_AttributesLocalInclude(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".agents/harness", "plugin.json"), []byte(`{
  "name": "app",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [{"local": "shared"}]
}`))
	writeFile(t, filepath.Join(dir, "skills", "deploy", "SKILL.md"),
		[]byte("---\nname: deploy\ndescription: Deploy it\n---\n\nBody.\n"))
	writeFile(t, filepath.Join(dir, "shared", "skills", "commit", "SKILL.md"),
		[]byte("---\nname: commit\ndescription: Commit it\n---\n\nBody.\n"))

	var stdout bytes.Buffer
	withStdout(t, &stdout, func() {
		if err := cmdCompose([]string{dir, "--format", "json"}); err != nil {
			t.Fatalf("cmdCompose: %v", err)
		}
	})

	var out struct {
		Includes []struct {
			Git   string `json:"git"`
			Local string `json:"local"`
		} `json:"includes"`
		Artifacts struct {
			Skills []struct {
				Name   string `json:"name"`
				Source string `json:"source"`
			} `json:"skills"`
		} `json:"artifacts"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("decoding compose output: %v\n%s", err, stdout.String())
	}

	if len(out.Includes) != 1 || out.Includes[0].Local != "shared" {
		t.Errorf("include lost its local path: %+v", out.Includes)
	}
	var found bool
	for _, s := range out.Artifacts.Skills {
		if s.Name == "commit" {
			found = true
			if s.Source != "shared" {
				t.Errorf("commit attributed to %q, want %q", s.Source, "shared")
			}
		}
	}
	if !found {
		t.Errorf("the included skill is missing: %+v", out.Artifacts.Skills)
	}
}

// writeComposeHarnesses writes each manifest into its directory.
func writeComposeHarnesses(t *testing.T, manifests map[string]map[string]any) {
	t.Helper()
	for dir, hj := range manifests {
		data, err := json.Marshal(hj)
		if err != nil {
			t.Fatal(err)
		}
		if err := writePluginJSONFile(dir, data); err != nil {
			t.Fatal(err)
		}
	}
}

// `ynd compose` is documented as the composed harness, and the troubleshoot
// skill sends users to it for "what resolved, and from where". It listed only
// the root's own MCP servers, so a server an include carries into every run,
// or one the root removed with null, was reported wrongly.
func TestCompose_MCPServersOfIncludesWithSource(t *testing.T) {
	root := t.TempDir()
	inc := filepath.Join(root, "inc")
	deep := filepath.Join(inc, "deep")
	writeComposeHarnesses(t, map[string]map[string]any{
		root: {
			"name": "root", "version": "1.0.0",
			"includes": []map[string]any{{"local": "inc"}},
			"mcp_servers": map[string]any{
				"own":     map[string]any{"command": "node"},
				"dropped": nil,
			},
		},
		inc: {
			"name": "inc", "version": "1.0.0",
			"includes": []map[string]any{{"local": "deep"}},
			"mcp_servers": map[string]any{
				"db":      map[string]any{"command": "./bin/db"},
				"dropped": map[string]any{"command": "gone"},
			},
		},
		deep: {
			"name": "deep", "version": "1.0.0",
			"mcp_servers": map[string]any{"web": map[string]any{"url": "https://example.com/mcp"}},
		},
	})

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{root}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if got.MCPServersError != "" {
		t.Fatalf("mcp_servers_error = %q", got.MCPServersError)
	}
	if len(got.MCPServers) != 3 {
		t.Fatalf("want own, db and web, got %+v", got.MCPServers)
	}
	if s := got.MCPServers["own"]; s.Source != "root" {
		t.Errorf("own source = %q, want root", s.Source)
	}
	if s := got.MCPServers["db"]; s.Source != "inc" || s.Command != "./bin/db" {
		t.Errorf("db = %+v, want from inc, as written", s)
	}
	if s := got.MCPServers["web"]; s.Source != "inc > deep" || s.URL != "https://example.com/mcp" {
		t.Errorf("web = %+v, want from inc > deep", s)
	}
	if _, ok := got.MCPServers["dropped"]; ok {
		t.Error("a server the root removes with null is listed")
	}

	stdout.Reset()
	if err := cmdComposeTo([]string{root, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo text: %v", err)
	}
	for _, want := range []string{"db: ./bin/db  (from inc)", "own: node  (own)", "web: https://example.com/mcp  (from inc > deep)"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("text output lacks %q:\n%s", want, stdout.String())
		}
	}
}

// Two includes defining one server differently is an error for a run; compose
// still answers, showing the root's own and saying why the rest are missing.
func TestCompose_MCPServerConflictIsReported(t *testing.T) {
	root := t.TempDir()
	writeComposeHarnesses(t, map[string]map[string]any{
		root: {
			"name": "root", "version": "1.0.0",
			"includes":    []map[string]any{{"local": "a"}, {"local": "b"}},
			"mcp_servers": map[string]any{"own": map[string]any{"command": "node"}},
		},
		filepath.Join(root, "a"): {
			"name": "a", "version": "1.0.0",
			"mcp_servers": map[string]any{"db": map[string]any{"command": "one"}},
		},
		filepath.Join(root, "b"): {
			"name": "b", "version": "1.0.0",
			"mcp_servers": map[string]any{"db": map[string]any{"command": "two"}},
		},
	})

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{root}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !strings.Contains(got.MCPServersError, `"db"`) {
		t.Errorf("mcp_servers_error = %q, want the conflict on db", got.MCPServersError)
	}
	if len(got.MCPServers) != 1 || got.MCPServers["own"].Source != "root" {
		t.Errorf("want only the root's own server, got %+v", got.MCPServers)
	}
}

// Sensors from direct includes travel (#595); compose said they were dropped
// by design, and showed only the root's own.
func TestCompose_SensorsOfIncludes(t *testing.T) {
	root := t.TempDir()
	writeComposeHarnesses(t, map[string]map[string]any{
		root: {
			"name": "root", "version": "1.0.0",
			"includes": []map[string]any{{"local": "set"}},
			"sensors": map[string]any{
				"build": map[string]any{
					"source": map[string]any{"command": "make check"},
					"output": map[string]any{"format": "text"},
				},
			},
		},
		filepath.Join(root, "set"): {
			"name": "set", "version": "1.0.0",
			"sensors": map[string]any{
				"lint": map[string]any{
					"source": map[string]any{"command": "make lint"},
					"output": map[string]any{"format": "text"},
				},
			},
		},
	})

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{root}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if got.SensorsError != "" {
		t.Fatalf("sensors_error = %q", got.SensorsError)
	}
	if s, ok := got.Sensors["build"]; !ok || s.Origin != "" {
		t.Errorf("build = %+v, want the root's own", s)
	}
	if s, ok := got.Sensors["lint"]; !ok || s.Origin != "include set" || s.Source.Command != "make lint" {
		t.Errorf("lint = %+v, want from include set", s)
	}

	stdout.Reset()
	if err := cmdComposeTo([]string{root, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo text: %v", err)
	}
	for _, want := range []string{"build  (own)", "lint  (from include set)"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("text output lacks %q:\n%s", want, stdout.String())
		}
	}
}

// A sensor name declared by both the root and an include fails `ynh check`;
// compose still answers, with the root's own and the reason.
func TestCompose_SensorCollisionIsReported(t *testing.T) {
	root := t.TempDir()
	sensor := map[string]any{
		"source": map[string]any{"command": "make check"},
		"output": map[string]any{"format": "text"},
	}
	writeComposeHarnesses(t, map[string]map[string]any{
		root: {
			"name": "root", "version": "1.0.0",
			"includes": []map[string]any{{"local": "set"}},
			"sensors":  map[string]any{"build": sensor},
		},
		filepath.Join(root, "set"): {
			"name": "set", "version": "1.0.0",
			"sensors": map[string]any{"build": sensor},
		},
	})

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{root}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !strings.Contains(got.SensorsError, `"build"`) {
		t.Errorf("sensors_error = %q, want the collision on build", got.SensorsError)
	}
	if len(got.Sensors) != 1 || got.Sensors["build"].Origin != "" {
		t.Errorf("want only the root's own sensor, got %+v", got.Sensors)
	}
}

// Since an include can carry hooks with "hooks": true, compose reported only
// the root's own. It now shows the consented hooks with their source, and
// names the included harnesses whose hooks are not active.
func TestCompose_HooksOfIncludes(t *testing.T) {
	root := t.TempDir()
	hook := func(cmd string) map[string]any {
		return map[string]any{"before_tool": []map[string]any{{"command": cmd}}}
	}
	writeComposeHarnesses(t, map[string]map[string]any{
		root: {
			"name": "root", "version": "1.0.0",
			"includes": []map[string]any{
				{"local": "guard", "hooks": true},
				{"local": "quiet"},
			},
			"hooks": hook("echo own"),
		},
		filepath.Join(root, "guard"): {
			"name": "guard", "version": "1.0.0",
			"hooks": hook("echo guard"),
		},
		filepath.Join(root, "quiet"): {
			"name": "quiet", "version": "1.0.0",
			"hooks": hook("echo quiet"),
		},
	})

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{root}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if got.HooksError != "" {
		t.Fatalf("hooks_error = %q", got.HooksError)
	}
	entries := got.Hooks["before_tool"]
	if len(entries) != 2 {
		t.Fatalf("want the guard's hook and the root's, got %+v", entries)
	}
	if entries[0].Command != "echo guard" || entries[0].Source != "guard" {
		t.Errorf("first hook = %+v, want echo guard from guard", entries[0])
	}
	if entries[1].Command != "echo own" || entries[1].Source != "" {
		t.Errorf("second hook = %+v, want the root's own", entries[1])
	}
	if len(got.HooksNotActive) != 1 || got.HooksNotActive[0] != (composeHookOrigin{Event: "before_tool", Source: "quiet"}) {
		t.Errorf("hooks_not_active = %+v, want before_tool from quiet", got.HooksNotActive)
	}

	stdout.Reset()
	if err := cmdComposeTo([]string{root, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo text: %v", err)
	}
	for _, want := range []string{
		"before_tool: echo guard  (from guard)",
		"before_tool: echo own\n",
		`before_tool: not active, from quiet (add "hooks": true to the include)`,
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("text output lacks %q:\n%s", want, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "echo quiet") {
		t.Errorf("a hook without consent is listed as carried:\n%s", stdout.String())
	}
}

// A delegate carries its own MCP servers for its subagent (#573). Compose
// lists them under the delegate, not with the session's, each with where the
// delegate got it.
func TestCompose_DelegateMCPServers(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	repo := gitRepo(t, "")
	del := filepath.Join(repo, "harnesses", "del")
	writeComposeHarnesses(t, map[string]map[string]any{
		repo: {
			"name": "root", "version": "1.0.0",
			"delegates_to": []map[string]any{{"git": ".", "path": "harnesses/del"}},
			"mcp_servers":  map[string]any{"session": map[string]any{"command": "node"}},
		},
		del: {
			"name": "del", "version": "1.0.0",
			"includes":    []map[string]any{{"local": "inc"}},
			"mcp_servers": map[string]any{"probe": map[string]any{"command": "probe-srv"}},
		},
		filepath.Join(del, "inc"): {
			"name": "inc", "version": "1.0.0",
			"mcp_servers": map[string]any{"db": map[string]any{"url": "https://example.com/mcp"}},
		},
	})
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "c"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{repo}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if len(got.MCPServers) != 1 || got.MCPServers["session"].Source != "root" {
		t.Errorf("session servers = %+v, want only the root's own", got.MCPServers)
	}
	if len(got.DelegatesTo) != 1 {
		t.Fatalf("delegates_to = %+v", got.DelegatesTo)
	}
	d := got.DelegatesTo[0]
	if d.MCPServersError != "" {
		t.Fatalf("delegate mcp_servers_error = %q", d.MCPServersError)
	}
	if s := d.MCPServers["probe"]; s.Source != "root" || s.Command != "probe-srv" {
		t.Errorf("probe = %+v, want the delegate's own", s)
	}
	if s := d.MCPServers["db"]; s.Source != "inc" || s.URL != "https://example.com/mcp" {
		t.Errorf("db = %+v, want from inc", s)
	}
	if len(d.MCPServers) != 2 {
		t.Errorf("delegate servers = %+v, want probe and db", d.MCPServers)
	}

	stdout.Reset()
	if err := cmdComposeTo([]string{repo, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo text: %v", err)
	}
	for _, want := range []string{
		"    MCP server db: https://example.com/mcp  (from inc)",
		"    MCP server probe: probe-srv  (its own)",
		"  session: node  (own)",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("text output lacks %q:\n%s", want, stdout.String())
		}
	}
}

// A delegate compose cannot read (here, not cached) does not fail compose:
// the delegate is listed and says why its servers are missing.
func TestCompose_UnreadableDelegateMCPIsReported(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := t.TempDir()
	writeComposeHarnesses(t, map[string]map[string]any{
		dir: {
			"name": "root", "version": "1.0.0",
			"delegates_to": []map[string]any{{"git": "https://example.invalid/del.git"}},
		},
	})

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{dir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if len(got.DelegatesTo) != 1 || got.DelegatesTo[0].MCPServersError == "" || got.DelegatesTo[0].MCPServers != nil {
		t.Errorf("delegate = %+v, want an mcp_servers_error and no servers", got.DelegatesTo)
	}

	stdout.Reset()
	if err := cmdComposeTo([]string{dir, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo text: %v", err)
	}
	if !strings.Contains(stdout.String(), "    MCP servers not shown: ") {
		t.Errorf("text output does not say why:\n%s", stdout.String())
	}
}

// A delegates_to entry's profile (or a focus's) decides the servers compose
// shows for the delegate, and the selection is shown with it.
func TestCompose_DelegateSelection(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	repo := gitRepo(t, "")
	del := filepath.Join(repo, "harnesses", "del")
	writeComposeHarnesses(t, map[string]map[string]any{
		repo: {
			"name": "root", "version": "1.0.0",
			"delegates_to": []map[string]any{
				{"git": ".", "path": "harnesses/del", "profile": "ci"},
				{"git": ".", "path": "harnesses/del", "focus": "triage"},
			},
		},
		del: {
			"name": "del", "version": "1.0.0",
			"mcp_servers": map[string]any{"base": map[string]any{"command": "base-srv"}},
			"profiles": map[string]any{"ci": map[string]any{"mcp_servers": map[string]any{
				"base": nil, "ci": map[string]any{"command": "ci-srv"},
			}}},
			"focuses": map[string]any{"triage": map[string]any{"profile": "ci", "prompt": "Triage."}},
		},
	})
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "c"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{repo}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if len(got.DelegatesTo) != 2 {
		t.Fatalf("delegates_to = %+v", got.DelegatesTo)
	}
	for i, d := range got.DelegatesTo {
		if d.MCPServersError != "" {
			t.Fatalf("delegate %d: mcp_servers_error = %q", i, d.MCPServersError)
		}
		if _, ok := d.MCPServers["ci"]; !ok || len(d.MCPServers) != 1 {
			t.Errorf("delegate %d servers = %+v, want only the ci profile's", i, d.MCPServers)
		}
	}
	if got.DelegatesTo[0].Profile != "ci" || got.DelegatesTo[1].Focus != "triage" {
		t.Errorf("selection not shown: %+v", got.DelegatesTo)
	}

	stdout.Reset()
	if err := cmdComposeTo([]string{repo, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo text: %v", err)
	}
	for _, want := range []string{"  path=harnesses/del  profile=ci", "  path=harnesses/del  focus=triage"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("text output lacks %q:\n%s", want, stdout.String())
		}
	}
}

// An include of a repository shaped like Mindrally/skills (top-level skill
// folders, no skills/ directory) picks a skill by its folder name, and compose
// lists it with the include as its source.
func TestCmdComposePicksTopLevelSkillFolder(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "community-skills")
	for p, body := range map[string]string{
		"README.md":               "# skills\n",
		"bash-scripting/SKILL.md": "---\nname: bash-scripting\n---\nWrite safe bash.\n",
		"python/SKILL.md":         "---\nname: python\n---\nWrite Python.\n",
	} {
		full := filepath.Join(repo, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hj := map[string]any{
		"name": "main", "version": "1.0.0", "default_vendor": "claude",
		"includes": []map[string]any{{"local": repo, "pick": []string{"bash-scripting"}}},
	}
	data, _ := json.MarshalIndent(hj, "", "  ")
	if err := writePluginJSONFile(dir, data); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{dir}, &stdout, io.Discard); err != nil {
		t.Fatalf("cmdComposeTo: %v", err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Artifacts.Skills) != 1 || got.Artifacts.Skills[0].Name != "bash-scripting" {
		t.Fatalf("skills = %+v, want exactly [bash-scripting]", got.Artifacts.Skills)
	}
	if got.Counts.Skills != 1 {
		t.Errorf("counts.skills = %d, want 1", got.Counts.Skills)
	}
}

// ynd compose shows each delegate's resolved transport and where it came from.
func TestCompose_DelegateTransport(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	repo := gitRepo(t, "")
	del := filepath.Join(repo, "harnesses", "del")
	writeComposeHarnesses(t, map[string]map[string]any{
		repo: {
			"name": "root", "version": "1.0.0", "transport": "native",
			"delegates_to": []map[string]any{
				{"git": ".", "path": "harnesses/del", "transport": "a2a"},
				{"git": ".", "path": "harnesses/del"},
			},
		},
		del: {"name": "del", "version": "1.0.0"},
	})
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "c"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	var stdout bytes.Buffer
	if err := cmdComposeTo([]string{repo}, &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	var got composeOutput
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.DelegatesTo) != 2 ||
		got.DelegatesTo[0].Transport != "a2a" || got.DelegatesTo[0].TransportFrom != "entry" ||
		got.DelegatesTo[1].Transport != "native" || got.DelegatesTo[1].TransportFrom != "harness" {
		t.Fatalf("delegates_to = %+v", got.DelegatesTo)
	}
	stdout.Reset()
	if err := cmdComposeTo([]string{repo, "--format", "text"}, &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"transport=a2a (entry)", "transport=native (harness)"} {
		if !strings.Contains(stdout.String(), w) {
			t.Errorf("text output lacks %q:\n%s", w, stdout.String())
		}
	}
}
