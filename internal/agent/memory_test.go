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

// OpenCode runs a harness's session-start hooks from ynh while the harness is
// assembled, not in the worker's environment, so the size must be there too,
// and ynh's own environment is put back after (ynh #1348).
func TestRunLoop_MemorySizeOpenCodeSessionStart(t *testing.T) {
	id := installEffortHarness(t, "")
	seen := filepath.Join(t.TempDir(), "seen")
	manifest := `{"name":"effort-test","version":"0.1.0","default_memory":"medium",` +
		`"hooks":{"on_session_start":[{"command":"printf %s \"$AGENT_MEMORY_SIZE\" > '` + seen + `'"}]}}`
	path := filepath.Join(harness.InstalledDirByID(id), plugin.PluginDir, plugin.PluginFile)
	if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(harness.MemorySizeEnv, "caller")

	opts := baseOpts(&mockBackend{name: "opencode", turns: []Turn{{Content: "done"}}}, io.Discard, io.Discard, strings.NewReader(""))
	opts.HarnessName = id
	opts.Backend = "opencode"
	opts.WorktreeDir = t.TempDir()
	opts.YNHBinary = filepath.Join(t.TempDir(), "no-such-ynh")
	_, runErr := RunLoop(opts)

	got, err := os.ReadFile(seen)
	if err != nil {
		t.Fatalf("the session-start hook did not run: %v (run: %v)", err, runErr)
	}
	if string(got) != "medium" {
		t.Errorf("the hook saw %q, want medium", got)
	}
	if v := os.Getenv(harness.MemorySizeEnv); v != "caller" {
		t.Errorf("%s after the run = %q, want caller", harness.MemorySizeEnv, v)
	}
}

// Cursor's worker runs no hook of the harness, so a chosen size says so.
func TestRunLoop_MemorySizeCursorWarns(t *testing.T) {
	for _, tc := range []struct {
		backend, size string
		want          bool
	}{{"cursor", "small", true}, {"cursor", "", false}, {"claude", "small", false}} {
		var stderr strings.Builder
		opts := baseOpts(&mockBackend{name: tc.backend, turns: []Turn{{Content: "done"}}}, io.Discard, &stderr, strings.NewReader(""))
		opts.Memory = tc.size
		opts.WorktreeDir = t.TempDir()
		opts.YNHBinary = filepath.Join(t.TempDir(), "no-such-ynh")
		_, _ = RunLoop(opts)
		const warning = "warning: memory size small: the Cursor worker does not run a harness's hooks, so none of them reads AGENT_MEMORY_SIZE\n" +
			"  Fix: read it from a sessionStart hook in the project's .cursor/hooks.json, or use another backend\n"
		if got := strings.Contains(stderr.String(), warning); got != tc.want {
			t.Errorf("%s %q: warned = %v, want %v:\n%s", tc.backend, tc.size, got, tc.want, stderr.String())
		}
	}
}
