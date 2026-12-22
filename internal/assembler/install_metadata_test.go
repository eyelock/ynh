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
