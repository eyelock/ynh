package assembler

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCopyInstall_LeavesTheInstallRecord(t *testing.T) {
	const record = ".agents/harness/installed.json"
	write := func(dir, rel, content string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := t.TempDir()
	write(src, record, "source")
	write(src, "a/installed.json", "source")

	fresh := t.TempDir()
	if err := CopyInstall(src, fresh); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(fresh, record)); !os.IsNotExist(err) {
		t.Errorf("record copied: %v", err)
	}

	dst := t.TempDir()
	write(dst, record, "kept")
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.FromSlash(".agents/harness"), filepath.Join(dst, "a")); err != nil {
			t.Fatal(err)
		}
	}
	if err := CopyInstall(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dst, record))
	if err != nil || string(got) != "kept" {
		t.Errorf("record = %q, %v, want kept", got, err)
	}
}
