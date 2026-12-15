package assembler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/vendor"
)

func TestBuild_RemovesStagingOnError(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	dir := filepath.Join(t.TempDir(), "stage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := &harness.Harness{Name: "h", Dir: t.TempDir()}
	_, err := Build(BuildOptions{
		Dir:     dir,
		Adapter: &vendor.Claude{},
		Harness: p,
		ExtraServers: []ExtraServer{
			{Name: "a", Entry: &plugin.MCPServer{Command: "x"}, Collision: "dup"},
			{Name: "a", Entry: &plugin.MCPServer{Command: "y"}, Collision: "the harness declares a"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "the harness declares a") {
		t.Fatalf("want collision error, got %v", err)
	}
	if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
		t.Errorf("staging folder should be removed on error, stat err = %v", statErr)
	}
}
