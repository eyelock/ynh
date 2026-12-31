package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/permission"
)

func writeContextHarness(t *testing.T, def string) string {
	t.Helper()
	dir := writeMemoryHarness(t, "")
	if def != "" {
		manifest := `{"name":"h","version":"0.1.0","default_context":"` + def + `"}`
		if err := os.WriteFile(filepath.Join(dir, ".agents/harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// What ynh run hands the vendor for --context and default_context (ynh #1352).
func TestRunContext(t *testing.T) {
	cases := []struct {
		name, vendor, def string
		args, want        []string
		refused           string
	}{
		{name: "nothing chosen", vendor: "claude"},
		{name: "flag", vendor: "claude", args: []string{"--context", "small"}, want: []string{"--autocompact", "300000"}},
		{name: "flag with =", vendor: "codex", args: []string{"--context=large"}, want: []string{"-c", "model_auto_compact_token_limit=700000"}},
		{name: "harness default", vendor: "claude", def: "medium", want: []string{"--autocompact", "500000"}},
		{name: "another value is the vendor's", vendor: "copilot", args: []string{"--context=long_context"}, want: []string{"--context=long_context"}},
		{name: "copilot refuses a chosen level", vendor: "copilot", args: []string{"--context", "small"}, refused: "Copilot CLI"},
		{name: "cursor refuses a chosen level", vendor: "cursor", args: []string{"--context", "small"}, refused: "cursor has no setting"},
		{name: "cursor starts on a default", vendor: "cursor", def: "small"},
		{name: "by hand beside a level", vendor: "claude", args: []string{"--context", "small", "--autocompact=150000"}, refused: "give one of them"},
		{name: "by hand beats a default", vendor: "claude", def: "small", args: []string{"--autocompact=150000"}, want: []string{"--autocompact=150000"}},
		{name: "resume takes the flag", vendor: "claude", def: "small", args: []string{"--resume", "--context", "large"}, want: []string{"--autocompact", "700000"}},
		{name: "resume takes the default", vendor: "claude", def: "medium", args: []string{"--resume"}, want: []string{"--autocompact", "500000"}},
		{name: "opencode refuses an interactive resume", vendor: "opencode", args: []string{"--context", "small", "--resume=ses_1"}, refused: "resume one-shot with --model"},
		{name: "opencode refuses it with a model too", vendor: "opencode", args: []string{"--context", "small", "--resume", "--model=p/m"}, refused: "resume one-shot with --model"},
		{name: "opencode refuses it with a prompt and --interactive", vendor: "opencode", args: []string{"--context", "small", "--resume", "--interactive", "--model=p/m", "--", "go"}, refused: "resume one-shot with --model"},
		{name: "opencode refuses a passed-through -c", vendor: "opencode", args: []string{"--context", "small", "-c"}, refused: "resume one-shot with --model"},
		{name: "opencode takes a one-shot resume", vendor: "opencode", args: []string{"--trust", "--context", "small", "--resume=ses_1", "--model=p/m", "--", "go"}},
		{name: "opencode starts an interactive resume on a default", vendor: "opencode", def: "small", args: []string{"--resume"}},
		{name: "bad default", vendor: "claude", def: "huge", refused: `default_context: "huge"`},
	}
	real := opencodeModelLimit
	t.Cleanup(func() { opencodeModelLimit = real })
	opencodeModelLimit = func([]string, string, string) (int, error) { return 0, nil }
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateRun(t)
			dir := writeContextHarness(t, tc.def)
			t.Setenv(delegation.ClaudeCompactWindowEnv, "1")
			t.Setenv("OPENCODE_CONFIG_CONTENT", "")
			t.Setenv(contextLimitEnv, "")
			launched := false
			var got []string
			stubLaunchArgs(t, func(args []string) error {
				launched, got = true, args
				return nil
			})
			err := cmdRun(append([]string{dir, "-v", tc.vendor}, tc.args...))
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refused) || launched {
					t.Fatalf("launched %v, err = %v, want %q", launched, err, tc.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !slices.Contains(got, w) {
					t.Errorf("vendor args %q, want %q", got, tc.want)
				}
			}
			if len(tc.want) == 0 && slices.ContainsFunc(got, func(a string) bool { return strings.Contains(a, "compact") }) {
				t.Errorf("vendor args %q, want no compaction setting", got)
			}
			_, windowKept := os.LookupEnv(delegation.ClaudeCompactWindowEnv)
			applied := tc.vendor == "claude" && slices.Contains(got, "--autocompact")
			if windowKept != !applied {
				t.Errorf("%s kept = %v with a level applied = %v", delegation.ClaudeCompactWindowEnv, windowKept, applied)
			}
		})
	}
}

// The OpenCode limit is merged into the caller's config, and a ynh run started
// from inside the session takes it out again.
func TestApplyContextOpencodeNotInherited(t *testing.T) {
	real := opencodeModelLimit
	t.Cleanup(func() { opencodeModelLimit = real })
	opencodeModelLimit = func([]string, string, string) (int, error) { return 0, nil }
	for _, before := range []string{`{"theme":"t"}`, `{"providers":{"p":{"models":{"m":{"limit":{"input":900000}}}}}}`} {
		t.Setenv("OPENCODE_CONFIG_CONTENT", before)
		t.Setenv(contextLimitEnv, "")
		if _, err := applyContext(delegation.ContextRequest{Vendor: "opencode", Chosen: "small", Args: []string{"--model=p/m"}}); err != nil {
			t.Fatal(err)
		}
		if got := os.Getenv("OPENCODE_CONFIG_CONTENT"); !strings.Contains(got, `"input":352942`) {
			t.Fatalf("config %s has no limit", got)
		}
		if err := dropInheritedContext(); err != nil {
			t.Fatal(err)
		}
		got := os.Getenv("OPENCODE_CONFIG_CONTENT")
		if strings.Contains(got, "352942") || strings.Contains(before, "900000") != strings.Contains(got, "900000") {
			t.Errorf("after the drop, config %s; before the run, %s", got, before)
		}
	}
}

func TestAgentRunContextRefused(t *testing.T) {
	for _, args := range [][]string{{"--context", "long_context"}, {"--context", ""}, {"--context"}} {
		err := cmdAgentRun(append([]string{"--task", "x"}, args...), io.Discard, io.Discard, strings.NewReader(""))
		if err == nil || !strings.Contains(err.Error(), "--context") {
			t.Errorf("%q: err = %v, want a --context refusal", args, err)
		}
	}
}

// A restricted OpenCode session has project config off before ynh runs any
// OpenCode command; an unrestricted one keeps it.
func TestCloseOpenCodeProject(t *testing.T) {
	for name, c := range map[string]struct {
		level   string
		deny    []string
		oneShot bool
		closed  bool
	}{
		"one-shot at none":        {level: "none", oneShot: true, closed: true},
		"one-shot at edits":       {level: "edits", oneShot: true, closed: true},
		"one-shot at all":         {level: "all", oneShot: true},
		"interactive":             {level: "none"},
		"interactive with a deny": {level: "all", deny: []string{"Agent"}, closed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("OPENCODE_DISABLE_PROJECT_CONFIG", "")
			t.Setenv("OPENCODE_CONFIG_PROJECT_DISABLE", "")
			t.Setenv("OPENCODE_CONFIG_CONTENT", "")
			t.Setenv(permission.CapEnv, "")
			h := &harness.Harness{Name: "h", AutoApprove: c.level}
			if err := closeOpenCodeProject(h, c.deny, Admission{}, "", c.oneShot); err != nil {
				t.Fatal(err)
			}
			if got := os.Getenv("OPENCODE_DISABLE_PROJECT_CONFIG") == "1"; got != c.closed {
				t.Errorf("project config off = %v, want %v", got, c.closed)
			}
		})
	}
}
