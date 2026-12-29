package assembler

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/warn"
)

func TestCopyInstall_WarnsOfALinkThatLeavesTheHarness(t *testing.T) {
	src, outside, dst := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(src, "out")); err != nil {
		t.Fatal(err)
	}
	defer warn.Record()()
	if err := CopyInstall(src, dst); err != nil {
		t.Fatal(err)
	}
	want := warn.Warning{
		Message: "not copying out: it links outside the harness folder",
		Fix:     "put the file itself in the harness folder in place of the link, or remove the link",
	}
	if got := warn.Recorded(); len(got) != 1 || got[0] != want {
		t.Errorf("warnings = %+v", got)
	}
}
