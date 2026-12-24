package agent

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// The worker is given where to compact: --context, else default_context, else
// nothing (ynh #1352).
func TestRunLoop_Context(t *testing.T) {
	cases := []struct {
		name, run, manifest string
		want                []string
	}{
		{name: "nothing chosen"},
		{name: "run", run: "large", want: []string{"--autocompact", "400000"}},
		{name: "harness default", manifest: `,"default_context":"small"`, want: []string{"--autocompact", "100000"}},
		{name: "run over default", run: "medium", manifest: `,"default_context":"small"`, want: []string{"--autocompact", "200000"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := installEffortHarness(t, "")
			manifest := `{"name":"effort-test","version":"0.1.0","default_vendor":"claude","env_passthrough":["CLAUDE_CODE_AUTO_COMPACT_WINDOW"]` + tc.manifest + `}`
			path := filepath.Join(harness.InstalledDirByID(id), plugin.PluginDir, plugin.PluginFile)
			if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("CLAUDE_CODE_AUTO_COMPACT_WINDOW", "1")

			var got *StartOptions
			mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
			mb.onStart = func(o StartOptions) { got = &o }
			opts := baseOpts(mb, io.Discard, io.Discard, strings.NewReader(""))
			opts.HarnessName = id
			opts.Context = tc.run
			opts.WorktreeDir = t.TempDir()
			opts.YNHBinary = filepath.Join(t.TempDir(), "no-such-ynh")
			// Whether the run converges is no matter: the worker has started.
			_, _ = RunLoop(opts)

			if got == nil {
				t.Fatal("the worker never started")
			}
			if !slices.Equal(got.ContextArgs, tc.want) {
				t.Errorf("ContextArgs = %q, want %q", got.ContextArgs, tc.want)
			}
			kept := slices.Contains(workerEnvFor(got.Env), "CLAUDE_CODE_AUTO_COMPACT_WINDOW=1")
			if kept != (tc.want == nil) {
				t.Errorf("window variable kept = %v", kept)
			}
		})
	}
}
