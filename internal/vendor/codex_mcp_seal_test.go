package vendor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/runsnap"
)

// A Codex launch with MCP servers that hold secrets writes nothing into the
// sealed snapshot (ynh #1150): its tree still hashes to its name, and a second
// run of the same harness reuses it without the "written into" line.
func TestCodexMCP_WritesNothingIntoSealedSnapshot(t *testing.T) {
	root := t.TempDir()
	var out bytes.Buffer
	prev := runsnap.Stderr
	runsnap.Stderr = &out
	t.Cleanup(func() { runsnap.Stderr = prev })
	lock := func(key string) string { return filepath.Join(root, "locks", key+".lock") }

	doc := `{"mcpServers":{
"local":{"command":"py","env":{"K":"s3cret"}},
"remote":{"type":"http","url":"https://x/mcp","headers":{"Authorization":"Bearer t0ken"}}}}`
	seal := func() *runsnap.Snapshot {
		t.Helper()
		staging, err := runsnap.Stage(root, "h")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(staging, ".mcp.json"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		snap, err := runsnap.Seal(root, "h", staging, lock)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(snap.Release)
		return snap
	}

	first := seal()
	launch := CodexMCP(first.Dir)
	if len(launch.Servers) != 2 {
		t.Fatalf("servers = %v, want both loaded", launch.Servers)
	}
	got, err := runsnap.HashTree(first.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != first.Hash || filepath.Base(first.Dir) != got {
		t.Fatalf("snapshot hashes to %s after the launch, want its name %s", got, filepath.Base(first.Dir))
	}
	if _, err := os.Stat(filepath.Join(first.Dir, ".env.ynh")); err == nil {
		t.Error(".env.ynh was written into the snapshot")
	}
	// The secrets file is outside the snapshot, and the launch still points at it.
	file := CodexMCPEnvFile(first.Dir)
	if strings.HasPrefix(file, first.Dir+string(filepath.Separator)) {
		t.Errorf("env file %s is inside the snapshot", file)
	}
	if data, err := os.ReadFile(file); err != nil || !strings.Contains(string(data), "s3cret") {
		t.Errorf("env file = %q, %v", data, err)
	}
	if !strings.Contains(strings.Join(launch.Args, "\n"), file) {
		t.Errorf("args do not name %s:\n%v", file, launch.Args)
	}
	if fi, err := os.Stat(filepath.Dir(file)); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("env dir = %v, %v, want 0700", fi, err)
	}

	second := seal()
	if !second.Reused || second.Dir != first.Dir {
		t.Errorf("second run: reused=%v dir=%s, want the first snapshot %s", second.Reused, second.Dir, first.Dir)
	}
	if out.Len() != 0 {
		t.Errorf("second run printed %q, want nothing", out.String())
	}
}
