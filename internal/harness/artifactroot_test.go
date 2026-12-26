package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTree(t *testing.T, base string, files ...string) {
	t.Helper()
	for _, f := range files {
		p := filepath.Join(base, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("---\nname: x\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestArtifactRoot(t *testing.T) {
	tests := []struct {
		name       string
		files      []string
		wantSuffix string
		want       ArtifactLayout
	}{
		{"empty tree", nil, "", LayoutRoot},
		{"root folders", []string{"skills/x/SKILL.md", "agents/y.md"}, "", LayoutRoot},
		{"agents folders", []string{".agents/skills/x/SKILL.md", ".agents/agents/y.md"}, ".agents", LayoutAgents},
		{"agents rules only", []string{".agents/rules/r.md"}, ".agents", LayoutAgents},
		{"empty agents folders", []string{".agents/skills/.keep", ".agents/agents/.keep"}, "", LayoutRoot},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			writeTree(t, base, tc.files...)
			root, layout, err := ArtifactRoot(base)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(base, tc.wantSuffix); root != want {
				t.Errorf("root = %q, want %q", root, want)
			}
			if layout != tc.want {
				t.Errorf("layout = %q, want %q", layout, tc.want)
			}
			if got, want := ArtifactDir(base, "skills"), filepath.Join(root, "skills"); got != want {
				t.Errorf("ArtifactDir = %q, want %q", got, want)
			}
		})
	}
}

func TestPickLayoutHint(t *testing.T) {
	if got := PickLayoutHint("skills/x"); got != "" {
		t.Errorf("logical pick got hint %q", got)
	}
	got := PickLayoutHint(".agents/skills/x")
	if !strings.Contains(got, `write "skills/x"`) {
		t.Errorf("hint = %q", got)
	}
}

func TestValidatePicks_FollowsArtifactRoot(t *testing.T) {
	base := t.TempDir()
	writeTree(t, base, ".agents/skills/x/SKILL.md")
	if err := ValidatePicks(base, []string{"skills/x"}); err != nil {
		t.Errorf("logical pick in .agents layout: %v", err)
	}
	err := ValidatePicks(base, []string{".agents/skills/x"})
	if err == nil || !strings.Contains(err.Error(), `write "skills/x"`) {
		t.Errorf("physical pick: err = %v", err)
	}
}

func TestArtifactRoot_BothLayoutsRefused(t *testing.T) {
	base := t.TempDir()
	writeTree(t, base, "skills/a/SKILL.md", ".agents/skills/b/SKILL.md", ".agents/rules/r.md")
	_, _, err := ArtifactRoot(base)
	if err == nil {
		t.Fatal("want a refusal for artifacts in both places")
	}
	for _, want := range []string{base, "root folders (skills/)", ".agents/ (skills/, rules/)"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestLoadDir_BothLayoutsRefused(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	base := t.TempDir()
	writeTree(t, base, ".agents/harness/plugin.json", "skills/a/SKILL.md", ".agents/skills/b/SKILL.md")
	if err := os.WriteFile(filepath.Join(base, ".agents/harness/plugin.json"), []byte(`{"name":"h","version":"0.1.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadDir(base)
	if err == nil || !strings.Contains(err.Error(), "both the root folders") {
		t.Fatalf("LoadDir err = %v", err)
	}
	if err := ValidatePicks(base, []string{"skills/a"}); err == nil {
		t.Error("ValidatePicks should refuse too")
	}
}
