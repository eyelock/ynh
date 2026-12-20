package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// agentsLayoutHarness keeps its one skill under .agents/, not at the root.
func agentsLayoutHarness(t *testing.T, skillBody string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".agents", "skills", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "guide.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLintDeclaredReads_AgentsLayout(t *testing.T) {
	root := agentsLayoutHarness(t, "---\nname: demo\ndescription: d\n---\n")
	manifest := filepath.Join(root, ".agents", "harness")
	if err := os.MkdirAll(manifest, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(manifest, "plugin.json")
	body := `{"name":"demo","version":"1.0.0","reads":{"skills/demo":["skills/demo/guide.md"]}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := lintDeclaredReads(path); len(got) != 0 {
		t.Fatalf("a read inside .agents/skills was refused: %s", messages(got))
	}
}

func TestDiscoverExistingSkills_AgentsLayout(t *testing.T) {
	root := agentsLayoutHarness(t, "---\nname: demo\ndescription: d\n---\n")
	if got := discoverExistingSkills(root); len(got) != 1 {
		t.Fatalf("want the skill under .agents/, got %v", got)
	}
}

func TestValidateOutput_AgentsLayoutNamesFolder(t *testing.T) {
	root := agentsLayoutHarness(t, "no frontmatter\n")
	var err error
	stdout, stderr := captureStreams(t, func() { err = validateHarness(root) })
	if err == nil {
		t.Fatal("want validation to fail")
	}
	if out := stdout + stderr; !strings.Contains(out, ".agents/skills/demo/SKILL.md missing frontmatter") {
		t.Fatalf("message should name .agents/: %s", out)
	}
}

func TestValidateIncludes_PickHint(t *testing.T) {
	issues := validateHarnessIncludes(map[string]any{"includes": []any{
		map[string]any{"local": "../x", "pick": []any{".agents/skills/x"}},
	}})
	if len(issues) == 0 || !strings.Contains(strings.Join(issues, "\n"), `write "skills/x"`) {
		t.Fatalf("want the pick hint, got %v", issues)
	}
}
