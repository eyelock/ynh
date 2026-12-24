package assembler

import (
	"errors"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/vendor"
)

// A tree with no MCP server is not written to or removed from, so an image
// run works on a read-only filesystem.
func TestComposeMCP_NoServersRemovesNothing(t *testing.T) {
	orig := removeFile
	t.Cleanup(func() { removeFile = orig })
	removeFile = func(path string) error {
		t.Errorf("removed %s", path)
		return errors.New("read-only file system")
	}

	for _, name := range []string{"claude", "codex", "cursor", "copilot", "opencode"} {
		t.Run(name, func(t *testing.T) {
			adapter, err := vendor.Get(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ComposeMCP(BuildOptions{
				Dir:     t.TempDir(),
				Adapter: adapter,
				Harness: &harness.Harness{Name: "h", Dir: t.TempDir()},
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}
