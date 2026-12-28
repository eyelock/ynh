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

// An included harness's own includes, its profiles' too, are looked at, and
// named as a run names them.
func TestEmptyIncludesNested(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "child/pkgs/skills/sec/SKILL.md"), []byte("skill"))
	writeFile(t, filepath.Join(dir, "child/other/skills/x/SKILL.md"), []byte("skill"))
	writeFile(t, filepath.Join(dir, "child/.agents/harness/plugin.json"), []byte(`{
  "name": "child", "version": "0.1.0",
  "includes": [{"local": "pkgs/skills/sec"}, {"git": "https://example.invalid/o/uncached"}],
  "profiles": {"p": {"includes": [{"local": "other/skills/x"}]}}
}`))

	warnings, notes := emptyIncludes(dir, []byte(`{"name":"h","version":"0.1.0","includes":[{"local":"child"}]}`))
	if len(warnings) != 2 {
		t.Fatalf("got %d warnings, want 2: %+v", len(warnings), warnings)
	}
	if !strings.Contains(warnings[0].Message, `"child > pkgs/skills/sec"`) || !strings.Contains(warnings[1].Message, `"child > other/skills/x"`) {
		t.Errorf("warnings do not name the includes: %+v", warnings)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "child > ") || !strings.Contains(notes[0], "uncached") {
		t.Errorf("notes = %v, want one naming the nested include that could not be read", notes)
	}
}

// A picked harness's own includes are not followed, as at run time.
func TestEmptyIncludesPickedHarness(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "child/skills/x/SKILL.md"), []byte("skill"))
	writeFile(t, filepath.Join(dir, "child/pkgs/skills/sec/SKILL.md"), []byte("skill"))
	writeFile(t, filepath.Join(dir, "child/.agents/harness/plugin.json"),
		[]byte(`{"name":"child","version":"0.1.0","includes":[{"local":"pkgs/skills/sec"}]}`))

	warnings, notes := emptyIncludes(dir, []byte(`{"name":"h","version":"0.1.0","includes":[{"local":"child","pick":["skills/x"]}]}`))
	if len(warnings) != 0 || len(notes) != 0 {
		t.Errorf("warnings = %+v, notes = %v, want none", warnings, notes)
	}
}
