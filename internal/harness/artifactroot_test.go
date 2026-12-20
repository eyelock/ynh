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
		{"both: root keeps winning until the refusal lands", []string{"skills/x/SKILL.md", ".agents/skills/z/SKILL.md"}, "", LayoutRoot},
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
