package vendor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckCursorWorkspaceName(t *testing.T) {
	const saved = `{"team":{"directories":["/elsewhere"]},"/work/p":{"directories":[]}}`
	for _, tc := range []struct {
		name, file, value string
		refused           bool
	}{
		{"no file", "", "team", false},
		{"saved name", saved, "team", true},
		{"trimmed as cursor trims it", saved, "\uFEFF team\n", true},
		{"saved name that looks like a path", saved, "/work/p", true},
		{"path of the same name", saved, "./team", false},
		{"another folder", saved, "other", false},
		{"no saved workspaces", `{}`, "team", false},
		{"file that is not JSON", `{`, "team", true},
		{"file that is not an object", `[]`, "team", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			if tc.file != "" {
				writeCursorWorkspaces(t, home, tc.file)
			}
			if err := CheckCursorWorkspaceName(tc.value); (err != nil) != tc.refused {
				t.Errorf("CheckCursorWorkspaceName(%q) = %v, want refused %v", tc.value, err, tc.refused)
			}
		})
	}
}

func writeCursorWorkspaces(t *testing.T, home, content string) {
	t.Helper()
	dir := filepath.Join(home, ".cursor")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cli-workspaces.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
