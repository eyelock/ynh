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

func TestBuild_SkipDataDirAndSessionPlugin(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	p := &harness.Harness{Name: "h", Dir: t.TempDir()}
	extra := []ExtraServer{{Name: "x", Entry: &plugin.MCPServer{Command: "x"}, Collision: "dup"}}
	build := func(skip bool) string {
		dir := filepath.Join(t.TempDir(), "stage")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := Build(BuildOptions{
			Dir: dir, Adapter: &vendor.Claude{}, Harness: p, ExtraServers: extra,
			SkipDataDir: skip, SkipSessionPlugin: skip, SkipPrepareLaunch: skip,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.SecretFiles) == 0 {
			t.Error("SecretFiles should name the MCP config written")
		}
		return dir
	}
	full := build(false)
	if _, err := os.Stat(harness.PluginDataDir(p)); err != nil {
		t.Fatalf("data dir should be created by default: %v", err)
	}
	if err := os.RemoveAll(harness.PluginDataDir(p)); err != nil {
		t.Fatal(err)
	}
	skipped := build(true)
	if _, err := os.Stat(harness.PluginDataDir(p)); !os.IsNotExist(err) {
		t.Errorf("SkipDataDir should leave the data dir uncreated, stat err = %v", err)
	}
	count := func(d string) int {
		n := 0
		_ = filepath.WalkDir(d, func(_ string, e os.DirEntry, _ error) error {
			if !e.IsDir() {
				n++
			}
			return nil
		})
		return n
	}
	if count(skipped) >= count(full) {
		t.Errorf("SkipSessionPlugin should write fewer files: %d vs %d", count(skipped), count(full))
	}
}
