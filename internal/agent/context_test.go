package agent

import (
	"encoding/json"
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

// A resume takes --context, else the checkpoint's level, else default_context,
// memory follows a chosen one, and the result and trajectory say which level,
// from where and whether it was applied (ynh #1352).
func TestRunLoop_ContextResume(t *testing.T) {
	cases := []struct {
		name, first, resume, then string // then is default_context on the resume
		level, from, memory       string
	}{
		{name: "chosen is kept", first: "large", then: "small", level: "large", from: "checkpoint", memory: "large"},
		{name: "default is kept", then: "small", level: "medium", from: "checkpoint", memory: "small"},
		{name: "flag over checkpoint", first: "large", resume: "small", then: "medium", level: "small", from: "flag", memory: "small"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id := installEffortHarness(t, "")
			path := filepath.Join(harness.InstalledDirByID(id), plugin.PluginDir, plugin.PluginFile)
			setDefault := func(level string) {
				manifest := `{"name":"effort-test","version":"0.1.0","default_vendor":"claude","default_context":"` + level + `"}`
				if err := os.WriteFile(path, []byte(manifest), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			setDefault("medium")
			dir := t.TempDir()
			work := t.TempDir()
			run := func(context, resume string) (*RunResult, map[string]string, string) {
				var env []string
				mb := &mockBackend{name: "mock", turns: []Turn{{Content: "done"}}}
				mb.onStart = func(o StartOptions) { env = workerEnvFor(o.Env) }
				var out strings.Builder
				opts := baseOpts(mb, &out, io.Discard, strings.NewReader(""))
				opts.HarnessName = id
				opts.Context = context
				opts.Resume = resume
				if resume == "" {
					opts.EmitJSONL = filepath.Join(dir, "trajectory.jsonl")
				}
				opts.WorktreeDir = work
				opts.YNHBinary = filepath.Join(t.TempDir(), "no-such-ynh")
				result, _ := RunLoop(opts)
				vars := map[string]string{}
				for _, kv := range env {
					k, v, _ := strings.Cut(kv, "=")
					vars[k] = v
				}
				data, err := os.ReadFile(filepath.Join(dir, "trajectory.jsonl"))
				if err != nil {
					t.Fatal(err)
				}
				return result, vars, string(data)
			}
			run(tc.first, "")
			setDefault(tc.then)
			result, env, trajectory := run(tc.resume, dir)

			if result.Context != tc.level || result.ContextFrom != tc.from || result.ContextApplied == nil || !*result.ContextApplied {
				got, _ := json.Marshal(result)
				t.Errorf("result = %s, want %s from %s, applied", got, tc.level, tc.from)
			}
			if got := env[harness.MemorySizeEnv]; got != tc.memory {
				t.Errorf("%s = %q, want %q", harness.MemorySizeEnv, got, tc.memory)
			}
			want := `{"context":"` + tc.level + `","context_from":"` + tc.from + `","context_applied":true}`
			if !strings.Contains(trajectory, want) {
				t.Errorf("trajectory lacks %s:\n%s", want, trajectory)
			}
		})
	}
}

// A default the backend cannot take is recorded as asked for and not applied.
func TestRunLoop_ContextNotApplied(t *testing.T) {
	id := installEffortHarness(t, "")
	path := filepath.Join(harness.InstalledDirByID(id), plugin.PluginDir, plugin.PluginFile)
	if err := os.WriteFile(path, []byte(`{"name":"effort-test","version":"0.1.0","default_context":"small"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := baseOpts(&mockBackend{name: "cursor", turns: []Turn{{Content: "done"}}}, io.Discard, io.Discard, strings.NewReader(""))
	opts.HarnessName = id
	opts.Backend = "cursor"
	opts.WorktreeDir = t.TempDir()
	opts.YNHBinary = filepath.Join(t.TempDir(), "no-such-ynh")
	result, _ := RunLoop(opts)
	if result.Context != "small" || result.ContextFrom != "delegate_default" || result.ContextApplied == nil || *result.ContextApplied {
		got, _ := json.Marshal(result)
		t.Errorf("result = %s, want small from delegate_default, not applied", got)
	}
}
