package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// The warning is the same for every vendor, so diff says it once.
func TestDiffEmptyIncludeWarnsOnce(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pkgs/dev/skills/sec/SKILL.md"), []byte("skill"))
	manifest := `{"name":"h","version":"0.1.0","includes":[{"local":"pkgs/dev/skills/sec"}]}`
	if err := writePluginJSONFile(dir, []byte(manifest)); err != nil {
		t.Fatal(err)
	}

	var err error
	_, stderr := captureStreams(t, func() { err = cmdDiff([]string{dir}) })
	if err != nil {
		t.Fatalf("diff: %v\n%s", err, stderr)
	}
	if n := strings.Count(stderr, "loads no skill"); n != 1 {
		t.Errorf("warning printed %d times, want 1:\n%s", n, stderr)
	}
}
