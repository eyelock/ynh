package resolver

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
)

func TestInstalledFolder(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	copyDir := filepath.Join(config.HarnessesDir(), "local--h")
	outside := t.TempDir()
	for _, dir := range []string{filepath.Join(copyDir, "sub"), filepath.Join(config.HarnessesDir(), "other"), filepath.Join(outside, "sub")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(copyDir, "link")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, git, path, ref, dir string
		want                      bool
	}{
		{"a folder of the copy", "./sub", "", "", copyDir, true},
		{"dot with a path", ".", "sub", "", copyDir, true},
		{"the copy itself", ".", "", "", copyDir, false},
		{"with a ref", "./sub", "", "main", copyDir, false},
		{"no such folder", "./none", "", "", copyDir, false},
		{"no such path", ".", "none", "", copyDir, false},
		{"another copy", "../other", "", "", copyDir, false},
		{"a link out of the copy", "./link", "", "", copyDir, false},
		{"a remote source", "github.com/o/r", "", "", copyDir, false},
		{"not an installed copy", "./sub", "", "", outside, false},
	} {
		got, ok := InstalledFolder(harness.GitSource{Git: tc.git, Path: tc.path, Ref: tc.ref}, tc.dir)
		if ok != tc.want {
			t.Errorf("%s: InstalledFolder = %q, %v, want %v", tc.name, got, ok, tc.want)
		}
	}
}
