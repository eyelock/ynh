package assembler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCopyInstall_StaysInsideTheDestination(t *testing.T) {
	for _, mode := range []string{"plain", "git"} {
		t.Run(mode, func(t *testing.T) {
			src, dst, outside := t.TempDir(), t.TempDir(), t.TempDir()
			files := []string{"top/file", "nest/a/b/file"}
			for _, rel := range files {
				path := filepath.Join(src, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("new"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "git" {
				if out, err := exec.Command("git", "init", "-q", src).CombinedOutput(); err != nil {
					t.Fatalf("git init: %v: %s", err, out)
				}
			}
			if err := os.Mkdir(filepath.Join(dst, "nest"), 0o755); err != nil {
				t.Fatal(err)
			}
			for _, link := range []string{"top", "nest/a"} {
				if err := os.Symlink(outside, filepath.Join(dst, filepath.FromSlash(link))); err != nil {
					t.Skipf("symlinks not supported: %v", err)
				}
			}

			if err := CopyInstall(src, dst); err != nil {
				t.Fatal(err)
			}

			entries, err := os.ReadDir(outside)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("written outside the destination: %v", entries)
			}
			for _, rel := range files {
				got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
				if err != nil || string(got) != "new" {
					t.Errorf("%s = %q, %v, want new", rel, got, err)
				}
			}
		})
	}
}
