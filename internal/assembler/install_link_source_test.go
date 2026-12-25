package assembler

import (
	"os"
	"path/filepath"
	"testing"
)

// A source that is itself a link is copied as the folder it leads to: copied
// as a link, the install would be that folder.
func TestCopyInstall_SourceIsALink(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"real/.agents/harness/plugin.json": `{}`})
	link := filepath.Join(root, "link")
	if err := os.Symlink("real", link); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "install")
	if err := CopyInstall(link, dst); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(dst)
	if err != nil || !info.IsDir() {
		t.Fatalf("install is not a directory of its own: %v %v", info, err)
	}
}
