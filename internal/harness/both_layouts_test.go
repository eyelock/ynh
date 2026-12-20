package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeArtifact(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBothLayoutsWarnings(t *testing.T) {
	dir := t.TempDir()
	if got := BothLayoutsWarnings(dir); got != nil {
		t.Fatalf("empty tree: %v", got)
	}
	writeArtifact(t, filepath.Join(dir, "skills", "a", "SKILL.md"))
	if got := BothLayoutsWarnings(dir); got != nil {
		t.Fatalf("root folders only: %v", got)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".agents", "rules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := BothLayoutsWarnings(dir); got != nil {
		t.Fatalf("empty .agents/rules: %v", got)
	}
	writeArtifact(t, filepath.Join(dir, ".agents", "skills", "x", "SKILL.md"))
	got := BothLayoutsWarnings(dir)
	if len(got) != 1 {
		t.Fatalf("want 1 warning, got %v", got)
	}
	for _, want := range []string{"both the root folders and .agents/", "next release will refuse", "#1240"} {
		if !strings.Contains(got[0].Message, want) {
			t.Errorf("message %q missing %q", got[0].Message, want)
		}
	}

	only := t.TempDir()
	writeArtifact(t, filepath.Join(only, ".agents", "skills", "x", "SKILL.md"))
	if got := BothLayoutsWarnings(only); got != nil {
		t.Fatalf(".agents only must not warn: %v", got)
	}
}
