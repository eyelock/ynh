package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIgnoredArtifactWarnings(t *testing.T) {
	dir := t.TempDir()
	if got := IgnoredArtifactWarnings(dir); got != nil {
		t.Fatalf("empty tree: %v", got)
	}
	if err := os.MkdirAll(filepath.Join(dir, "skills", "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := IgnoredArtifactWarnings(dir); got != nil {
		t.Fatalf("root folders only: %v", got)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".agents", "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := IgnoredArtifactWarnings(dir); got != nil {
		t.Fatalf("empty .agents/rules: %v", got)
	}
	for _, p := range []string{".agents/skills/x/SKILL.md", ".agents/agents/y.md"} {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := IgnoredArtifactWarnings(dir)
	if len(got) != 1 {
		t.Fatalf("want 1 warning, got %v", got)
	}
	m := got[0].Message
	for _, want := range []string{".agents/skills (1 skill)", ".agents/agents (1 agent)", "#1201"} {
		if !strings.Contains(m, want) {
			t.Errorf("message %q missing %q", m, want)
		}
	}
	if strings.Contains(m, ".agents/rules") {
		t.Errorf("empty rules named: %q", m)
	}
}
