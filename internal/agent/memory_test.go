package agent

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// The worker starts from a restricted environment, so the memory size is put
// there on purpose: the run's own, else the harness's default_memory, else
// none, whatever the caller's environment holds (ynh #1348).
func TestRunLoop_MemorySize(t *testing.T) {
	cases := []struct {
		name, run, manifest, want string
	}{
		{name: "nothing chosen"},
		{name: "run", run: "large", want: "large"},
		{name: "harness default", manifest: `,"default_memory":"small"`, want: "small"},
		{name: "run over default", run: "medium", manifest: `,"default_memory":"small"`, want: "medium"},
		{name: "passthrough of the caller's", manifest: `,"env_passthrough":["AGENT_MEMORY_SIZE"]`, want: "caller"},
		{name: "run over passthrough", run: "small", manifest: `,"env_passthrough":["AGENT_MEMORY_SIZE"]`, want: "small"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := installEffortHarness(t, "")
			manifest := `{"name":"effort-test","version":"0.1.0","default_vendor":"claude"` + tc.manifest + `}`
			path := filepath.Join(harness.InstalledDirByID(id), plugin.PluginDir, plugin.PluginFile)
			if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv(harness.MemorySizeEnv, "caller")

			var env []string
			mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
			mb.onStart = func(o StartOptions) { env = workerEnvFor(o.Env) }
			opts := baseOpts(mb, io.Discard, io.Discard, strings.NewReader(""))
			opts.HarnessName = id
			opts.Memory = tc.run
			opts.WorktreeDir = t.TempDir()
			opts.YNHBinary = filepath.Join(t.TempDir(), "no-such-ynh")
			// Whether the run converges is no matter: the worker has started.
			_, _ = RunLoop(opts)

			if env == nil {
				t.Fatal("the worker never started")
			}
			var got string
			for _, kv := range env {
				if v, ok := strings.CutPrefix(kv, harness.MemorySizeEnv+"="); ok {
					got = v // the last one wins, as exec reads it
				}
			}
			if got != tc.want {
				t.Errorf("%s = %q, want %q", harness.MemorySizeEnv, got, tc.want)
			}
		})
	}
}
