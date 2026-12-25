package assembler

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

func TestCopyInstallKeepsItsOwnManifestDirectory(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(src, plugin.AgentsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(src, filepath.FromSlash(plugin.PluginDir))); err != nil {
		t.Skipf("symlinks not supported: %v", err)
	}
	if err := CopyInstall(src, dst); err == nil {
		t.Error("copy accepted")
	}
}

// A link that leads out of the installed folder, here to a folder beside it,
// would point somewhere else from the copy.
func TestCopyInstallLeavesBehindALinkOut(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "in"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"out": "../sibling", "alias": "in"} {
		if err := os.Symlink(target, filepath.Join(src, name)); err != nil {
			t.Skipf("symlinks not supported: %v", err)
		}
	}
	if err := CopyInstall(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dst, "out")); !os.IsNotExist(err) {
		t.Errorf("out was copied: %v", err)
	}
	if _, err := os.ReadFile(filepath.Join(dst, "alias")); err != nil {
		t.Errorf("a link inside the folder was lost: %v", err)
	}
}
