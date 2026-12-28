package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmptyIncludes(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pkgs/dev/skills/sec/SKILL.md"), []byte("skill"))

	manifest := map[string]any{
		"name": "h", "version": "0.1.0",
		"includes": []map[string]any{
			{"local": "pkgs/dev", "pick": []string{"skills/sec"}},
			{"local": "pkgs/dev/skills/sec"},
			{"git": "https://example.invalid/o/uncached"},
		},
		"profiles": map[string]any{"p": map[string]any{"includes": []map[string]any{
			{"local": "pkgs/dev/skills/sec"}, // the same include again warns once
			{"local": "pkgs/dev", "path": "skills"},
		}}},
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}

	warnings, notes := emptyIncludes(dir, data)
	if len(warnings) != 2 {
		t.Fatalf("got %d warnings, want 2: %+v", len(warnings), warnings)
	}
	if !strings.Contains(warnings[0].Message, `"pkgs/dev/skills/sec"`) || !strings.Contains(warnings[1].Message, `"pkgs/dev//skills"`) {
		t.Errorf("warnings do not name the includes: %+v", warnings)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "uncached") {
		t.Errorf("notes = %v, want one naming the include that could not be read", notes)
	}
}
