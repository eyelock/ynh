package agent

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/mcpexec"
	"github.com/eyelock/ynh/internal/vendor"
)

// secretFiles lists every .env.ynh under the cache's mcp-env folder.
func secretFiles(t *testing.T) []string {
	t.Helper()
	var found []string
	root := filepath.Join(config.CacheDir(), "mcp-env")
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == mcpexec.EnvFileName {
			found = append(found, path)
		}
		return nil
	})
	return found
}

// ynh agent run with Codex keeps the MCP secrets in <ynh home>/cache/mcp-env,
// outside the loop's temporary config dir. The file must exist while the
// worker runs and be gone once the run ends, or every run leaves one more.
func TestRunLoop_CodexMCPSecretsRemovedWhenRunEnds(t *testing.T) {
	id := installEffortHarness(t, "")
	doc := `{"mcpServers":{"local":{"command":"py","env":{"K":"s3cret-value"}}}}`
	if err := os.WriteFile(filepath.Join(harness.InstalledDirByID(id), ".mcp.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}

	var during []string
	mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
	mb.onStart = func(o StartOptions) {
		vendor.CodexMCP(o.ConfigPath) // what the Codex worker does on each turn
		during = secretFiles(t)
	}
	opts := baseOpts(mb, io.Discard, io.Discard, strings.NewReader(""))
	opts.HarnessName = id
	opts.Backend = "codex"
	opts.WorktreeDir = t.TempDir()
	opts.YNHBinary = filepath.Join(t.TempDir(), "no-such-ynh")

	// The run's own outcome is not under test; the worker must have started.
	_, err := RunLoop(opts)
	if len(mb.startOpts) != 1 {
		t.Fatalf("worker started %d times, want 1; err: %v", len(mb.startOpts), err)
	}
	if len(during) != 1 {
		t.Fatalf("while the worker ran, secret files = %v, want exactly one (the test has no teeth otherwise)", during)
	}
	if after := secretFiles(t); len(after) != 0 {
		t.Errorf("secret files left after the run ended: %v", after)
	}
	if _, err := os.Stat(filepath.Join(config.CacheDir(), "mcp-env", filepath.Base(filepath.Dir(during[0])))); !os.IsNotExist(err) {
		t.Errorf("the mcp-env/<hash> folder is still there: %v", err)
	}
}
