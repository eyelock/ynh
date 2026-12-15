package assembler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

type mockAdapter struct{}

func (m *mockAdapter) Name() string                  { return "mock" }
func (m *mockAdapter) DisplayName() string           { return "Mock" }
func (m *mockAdapter) CLIName() string               { return "mock" }
func (m *mockAdapter) ModelTiers() map[string]string { return nil }
func (m *mockAdapter) ConfigDir() string             { return ".mock" }
func (m *mockAdapter) InstructionsFile() string      { return "MOCK.md" }
func (m *mockAdapter) ArtifactDirs() map[string]string {
	return map[string]string{
		"skills":   "skills",
		"agents":   "agents",
		"rules":    "rules",
		"commands": "commands",
	}
}
func (m *mockAdapter) NeedsSymlinks() bool { return false }
func (m *mockAdapter) Install(stagingDir string, projectDir string) ([]vendor.SymlinkEntry, error) {
	return nil, nil
}
func (m *mockAdapter) Clean(entries []vendor.SymlinkEntry) error                     { return nil }
func (m *mockAdapter) LaunchInteractive(configPath string, extraArgs []string) error { return nil }
func (m *mockAdapter) LaunchWithInitialPrompt(configPath, prompt string, extraArgs []string) error {
	return nil
}
func (m *mockAdapter) LaunchNonInteractive(configPath string, prompt string, extraArgs []string) error {
	return nil
}
func (m *mockAdapter) SupportsResume() bool { return false }
func (m *mockAdapter) ResolveLastSession(cwd string, notBefore time.Time) (string, error) {
	return "", vendor.ErrSessionLookupUnavailable
}
func (m *mockAdapter) LaunchResume(configPath, sessionID, prompt string, interactive bool, extraArgs []string) error {
	return nil
}
func (m *mockAdapter) GenerateSystemPrompt(content []byte) map[string][]byte {
	return map[string][]byte{"AGENTS.md": content}
}
func (m *mockAdapter) GenerateHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error) {
	return nil, nil
}

func (m *mockAdapter) GenerateMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error) {
	return nil, nil
}
func (m *mockAdapter) GeneratePluginManifest(hj *plugin.HarnessJSON, outputDir string) (map[string][]byte, error) {
	return nil, nil
}
func (m *mockAdapter) ExportArtifactDirs() map[string]string { return nil }
func (m *mockAdapter) SupportsExportDelegates() bool         { return true }
func (m *mockAdapter) SupportsNativeSubagents() bool         { return true }
func (m *mockAdapter) PluginManifestDir() string             { return ".mock-plugin" }
func (m *mockAdapter) MarketplaceManifestDir() string        { return ".mock-plugin" }
func (m *mockAdapter) GenerateMarketplaceIndex(cfg vendor.MarketplaceIndexConfig, plugins []vendor.MarketplacePluginInfo) ([]byte, error) {
	return nil, nil
}
func (m *mockAdapter) IsolateMCP(configPath string) ([]string, []warn.Warning) {
	return nil, nil
}
func (m *mockAdapter) ApplyRuntimeInstructions(runDir, text string) ([]string, error) {
	return nil, nil
}

func TestAssembleWithPick(t *testing.T) {
	// Create a fake repo with skills and agents
	repoDir := t.TempDir()
	for _, dir := range []string{"skills/commit", "agents"} {
		if err := os.MkdirAll(filepath.Join(repoDir, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"skills/commit/SKILL.md": "commit skill",
		"agents/reviewer.md":     "reviewer agent",
	} {
		if err := os.WriteFile(filepath.Join(repoDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	content := []resolver.ResolvedContent{
		{
			BasePath: repoDir,
			Paths:    []string{"skills/commit", "agents/reviewer.md"},
		},
	}

	adapter := &mockAdapter{}
	workDir, err := Assemble(adapter, content)
	if err != nil {
		t.Fatalf("Assemble failed: %v", err)
	}
	defer Cleanup(workDir)

	// Verify skill was copied
	skillPath := filepath.Join(workDir, ".mock", "skills", "commit", "SKILL.md")
	data, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatalf("skill not found: %v", err)
	}
	if string(data) != "commit skill" {
		t.Errorf("skill content = %q", string(data))
	}

	// Verify agent was copied
	agentPath := filepath.Join(workDir, ".mock", "agents", "reviewer.md")
	data, err = os.ReadFile(agentPath)
	if err != nil {
		t.Fatalf("agent not found: %v", err)
	}
	if string(data) != "reviewer agent" {
		t.Errorf("agent content = %q", string(data))
	}
}

// transformMockAdapter wraps mockAdapter and rewrites rule files as .mdc,
// verifying the assembler wires TransformArtifact through ArtifactTransformer.
type transformMockAdapter struct {
	mockAdapter
}

func (m *transformMockAdapter) TransformArtifact(artifactType, name string, data []byte) (string, []byte, error) {
	if artifactType != "rules" {
		return name, data, nil
	}
	return name + "c", append([]byte("transformed: "), data...), nil
}

func TestAssembleAllArtifacts_WithTransform(t *testing.T) {
	repoDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoDir, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "rules", "be-nice.md"), []byte("be nice"), 0o644); err != nil {
		t.Fatal(err)
	}

	content := []resolver.ResolvedContent{{BasePath: repoDir}}
	adapter := &transformMockAdapter{}
	workDir, err := Assemble(adapter, content)
	if err != nil {
		t.Fatalf("Assemble failed: %v", err)
	}
	defer Cleanup(workDir)

	if _, err := os.Stat(filepath.Join(workDir, ".mock", "rules", "be-nice.md")); !os.IsNotExist(err) {
		t.Error("expected original be-nice.md to be absent after transform")
	}
	data, err := os.ReadFile(filepath.Join(workDir, ".mock", "rules", "be-nice.mdc"))
	if err != nil {
		t.Fatalf("transformed rule not found: %v", err)
	}
	if string(data) != "transformed: be nice" {
		t.Errorf("transformed content = %q", string(data))
	}
}

func TestAssembleWithPick_WithTransform(t *testing.T) {
	repoDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoDir, "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "rules", "be-nice.md"), []byte("be nice"), 0o644); err != nil {
		t.Fatal(err)
	}

	content := []resolver.ResolvedContent{{BasePath: repoDir, Paths: []string{"rules/be-nice.md"}}}
	adapter := &transformMockAdapter{}
	workDir, err := Assemble(adapter, content)
	if err != nil {
		t.Fatalf("Assemble failed: %v", err)
	}
	defer Cleanup(workDir)

	data, err := os.ReadFile(filepath.Join(workDir, ".mock", "rules", "be-nice.mdc"))
	if err != nil {
		t.Fatalf("transformed rule not found: %v", err)
	}
	if string(data) != "transformed: be nice" {
		t.Errorf("transformed content = %q", string(data))
	}
}

func TestAssembleAllArtifacts(t *testing.T) {
	repoDir := t.TempDir()
	for _, dir := range []string{"skills/tdd", "rules"} {
		if err := os.MkdirAll(filepath.Join(repoDir, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"skills/tdd/SKILL.md": "tdd",
		"rules/be-nice.md":    "be nice",
	} {
		if err := os.WriteFile(filepath.Join(repoDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	content := []resolver.ResolvedContent{
		{BasePath: repoDir}, // No pick = include all
	}

	adapter := &mockAdapter{}
	workDir, err := Assemble(adapter, content)
	if err != nil {
		t.Fatalf("Assemble failed: %v", err)
	}
	defer Cleanup(workDir)

	// Both should be present
	if _, err := os.Stat(filepath.Join(workDir, ".mock", "skills", "tdd", "SKILL.md")); err != nil {
		t.Error("tdd skill not found")
	}
	if _, err := os.Stat(filepath.Join(workDir, ".mock", "rules", "be-nice.md")); err != nil {
		t.Error("be-nice rule not found")
	}
}

func TestAssembleTo_CleansAndPopulates(t *testing.T) {
	repoDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoDir, "skills", "hello"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "skills", "hello", "SKILL.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	content := []resolver.ResolvedContent{
		{BasePath: repoDir},
	}

	adapter := &mockAdapter{}
	destDir := filepath.Join(t.TempDir(), "run", "test")

	// First assembly
	if err := AssembleTo(destDir, adapter, content); err != nil {
		t.Fatalf("AssembleTo failed: %v", err)
	}

	skillPath := filepath.Join(destDir, ".mock", "skills", "hello", "SKILL.md")
	if _, err := os.Stat(skillPath); err != nil {
		t.Fatal("skill not found after first assembly")
	}

	// Add a stale file that should be cleaned on second run
	staleFile := filepath.Join(destDir, "stale.txt")
	if err := os.WriteFile(staleFile, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Second assembly should clean and repopulate
	if err := AssembleTo(destDir, adapter, content); err != nil {
		t.Fatalf("AssembleTo (second) failed: %v", err)
	}

	// Skill should still exist
	if _, err := os.Stat(skillPath); err != nil {
		t.Fatal("skill not found after second assembly")
	}

	// Stale file should be gone
	if _, err := os.Stat(staleFile); !os.IsNotExist(err) {
		t.Error("stale file should have been cleaned")
	}
}

func TestCopyFilePreservesPermissions(t *testing.T) {
	srcDir := t.TempDir()
	dstDir := t.TempDir()

	// Create an executable script
	scriptPath := filepath.Join(srcDir, "run.sh")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/bash\necho hi"), 0o755); err != nil {
		t.Fatal(err)
	}

	dstPath := filepath.Join(dstDir, "run.sh")
	if err := CopyFile(scriptPath, dstPath); err != nil {
		t.Fatalf("CopyFile failed: %v", err)
	}

	info, err := os.Stat(dstPath)
	if err != nil {
		t.Fatal(err)
	}

	// Check that execute bit is preserved
	if info.Mode()&0o111 == 0 {
		t.Errorf("execute permission not preserved: got %o", info.Mode())
	}
}

func TestAssembleInstructionsFile(t *testing.T) {
	// Create a repo with instructions.md
	repoDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repoDir, "skills", "hello"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "skills", "hello", "SKILL.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "instructions.md"), []byte("You are a helpful assistant."), 0o644); err != nil {
		t.Fatal(err)
	}

	content := []resolver.ResolvedContent{
		{BasePath: repoDir},
	}

	adapter := &mockAdapter{}
	workDir, err := Assemble(adapter, content)
	if err != nil {
		t.Fatalf("Assemble failed: %v", err)
	}
	defer Cleanup(workDir)

	// instructions.md should be copied as MOCK.md at the project root
	instructionsPath := filepath.Join(workDir, "MOCK.md")
	data, err := os.ReadFile(instructionsPath)
	if err != nil {
		t.Fatalf("instructions file not created: %v", err)
	}
	if string(data) != "You are a helpful assistant." {
		t.Errorf("instructions content = %q", string(data))
	}
}

func TestAssembleInstructionsFile_NoInstructions(t *testing.T) {
	// Create a repo without instructions.md
	repoDir := t.TempDir()

	content := []resolver.ResolvedContent{
		{BasePath: repoDir},
	}

	adapter := &mockAdapter{}
	workDir, err := Assemble(adapter, content)
	if err != nil {
		t.Fatalf("Assemble failed: %v", err)
	}
	defer Cleanup(workDir)

	// No instructions file should be created
	if _, err := os.Stat(filepath.Join(workDir, "MOCK.md")); !os.IsNotExist(err) {
		t.Error("instructions file should not exist when no instructions.md in source")
	}
}

func TestFindInstructionsFile_InstructionsMD(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "instructions.md"), []byte("instr"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FindInstructionsFile(dir)
	if filepath.Base(got) != "instructions.md" {
		t.Errorf("FindInstructionsFile = %q, want instructions.md", got)
	}
}

func TestFindInstructionsFile_AgentsMD(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("agents"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FindInstructionsFile(dir)
	if filepath.Base(got) != "AGENTS.md" {
		t.Errorf("FindInstructionsFile = %q, want AGENTS.md", got)
	}
}

func TestFindInstructionsFile_InstructionsTakesPrecedence(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "instructions.md"), []byte("instr"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("agents"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := FindInstructionsFile(dir)
	if filepath.Base(got) != "instructions.md" {
		t.Errorf("FindInstructionsFile = %q, want instructions.md (takes precedence)", got)
	}
}

func TestFindInstructionsFile_None(t *testing.T) {
	dir := t.TempDir()
	got := FindInstructionsFile(dir)
	if got != "" {
		t.Errorf("FindInstructionsFile = %q, want empty", got)
	}
}

func TestAssembleWithAgentsMD(t *testing.T) {
	repoDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(repoDir, "AGENTS.md"), []byte("agents instructions"), 0o644); err != nil {
		t.Fatal(err)
	}

	content := []resolver.ResolvedContent{{BasePath: repoDir}}
	adapter := &mockAdapter{}
	workDir, err := Assemble(adapter, content)
	if err != nil {
		t.Fatalf("Assemble failed: %v", err)
	}
	defer Cleanup(workDir)

	data, err := os.ReadFile(filepath.Join(workDir, "MOCK.md"))
	if err != nil {
		t.Fatalf("instructions not found: %v", err)
	}
	if string(data) != "agents instructions" {
		t.Errorf("instructions content = %q, want %q", string(data), "agents instructions")
	}
}

// Ensure the vendor package is imported for side effects
func (m *mockAdapter) AgentPluginLayout() vendor.AgentPluginLayout { return vendor.AgentPluginLayout{} }

var _ vendor.Adapter = &mockAdapter{}

// A vendor that refuses an artifact stops assembly, and the error names the
// artifact. OpenCode refuses an agent whose inline permissions would leave
// its tools: list unenforced, rather than writing one that runs every tool.
func TestAssemble_TransformRefusalStopsAssembly(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	agent := "---\ndescription: d\ntools: Read\npermissions: [{action: edit, resource: \"*\", effect: ask}]\n---\nB\n"
	if err := os.WriteFile(filepath.Join(src, "agents", "locked.md"), []byte(agent), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string][]resolver.ResolvedContent{
		"all":    {{BasePath: src}},
		"picked": {{BasePath: src, Paths: []string{"agents/locked.md"}}},
	} {
		t.Run(name, func(t *testing.T) {
			out := t.TempDir()
			err := AssembleTo(out, &vendor.OpenCode{}, content)
			if err == nil {
				t.Fatal("assembly succeeded; want the agent refused")
			}
			if !strings.Contains(err.Error(), "agents/locked.md") || !strings.Contains(err.Error(), "inline") {
				t.Errorf("err = %v, want the refusal naming agents/locked.md", err)
			}
			if _, statErr := os.Stat(filepath.Join(out, ".opencode", "agents", "locked.md")); !os.IsNotExist(statErr) {
				t.Errorf("refused agent was written (stat err %v)", statErr)
			}
		})
	}
}
