package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
)

// The size a session's hooks see: --memory, else the harness's default_memory,
// else whatever the caller's environment already held (ynh #1348).
func TestRunMemorySize(t *testing.T) {
	cases := []struct {
		name, def, caller, want string
		args                    []string
	}{
		{name: "nothing chosen"},
		{name: "nothing chosen keeps the caller's", caller: "medium", want: "medium"},
		{name: "harness default", def: "small", caller: "large", want: "small"},
		{name: "follows --context", def: "small", args: []string{"--context", "large"}, want: "large"},
		{name: "--memory over --context", args: []string{"--context=large", "--memory", "small"}, want: "small"},
		{name: "resume follows --context", def: "small", args: []string{"--resume", "--context", "medium"}, want: "medium"},
		{name: "flag over default", def: "small", args: []string{"--memory", "large"}, want: "large"},
		{name: "flag with =", args: []string{"--memory=medium"}, caller: "large", want: "medium"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateRun(t)
			dir := writeMemoryHarness(t, tc.def)
			t.Setenv(harness.MemorySizeEnv, tc.caller)

			var got string
			var forwarded []string
			stubLaunch(t, func(_ string, ra runArgs) error {
				got = os.Getenv(harness.MemorySizeEnv)
				forwarded = ra.VendorArgs
				return nil
			})
			if err := cmdRun(append([]string{dir, "-v", "claude"}, tc.args...)); err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("%s = %q, want %q", harness.MemorySizeEnv, got, tc.want)
			}
			if slices.ContainsFunc(forwarded, func(a string) bool { return strings.Contains(a, "memory") }) {
				t.Errorf("--memory was forwarded to the vendor: %q", forwarded)
			}
		})
	}
}

func TestRunMemorySizeRefused(t *testing.T) {
	cases := []struct {
		name, def, want string
		args            []string
	}{
		{name: "flag", args: []string{"--memory", "huge"}, want: `--memory: "huge" is not a memory size`},
		{name: "no value", args: []string{"--memory"}, want: "--memory requires a value"},
		{name: "empty value", args: []string{"--memory="}, want: "--memory requires a value"},
		{name: "harness default", def: "huge", want: `default_memory: "huge" is not a memory size`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateRun(t)
			dir := writeMemoryHarness(t, tc.def)
			stubLaunch(t, func(string, runArgs) error {
				t.Error("the vendor was launched")
				return nil
			})
			err := cmdRun(append([]string{dir, "-v", "claude"}, tc.args...))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestAgentRunMemoryRefused(t *testing.T) {
	for _, args := range [][]string{{"--memory", "huge"}, {"--memory", ""}, {"--memory"}} {
		err := cmdAgentRun(append([]string{"--task", "x"}, args...), io.Discard, io.Discard, strings.NewReader(""))
		if err == nil || !strings.Contains(err.Error(), "--memory") {
			t.Errorf("%q: err = %v, want a --memory refusal", args, err)
		}
	}
}

// writeMemoryHarness writes a harness declaring default_memory def (none when
// empty) and returns its directory, with the test run from its parent.
func writeMemoryHarness(t *testing.T, def string) string {
	t.Helper()
	work := t.TempDir()
	t.Chdir(work)
	dir := filepath.Join(work, "h")
	writeSkillHarness(t, dir, "h")
	if def != "" {
		manifest := `{"name":"h","version":"0.1.0","default_memory":"` + def + `"}`
		if err := os.WriteFile(filepath.Join(dir, ".agents/harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
