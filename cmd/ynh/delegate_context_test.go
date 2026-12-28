package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/delegation"
)

// The level goes to the child's ynh run as --context, before the task, with
// the variable that says where it came from; the parent's own never does.
func TestDelegateLauncherPassesTheContextAndItsSource(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv(delegation.ContextFromEnv, "entry")
	rec := &delegation.Record{Handle: "dlg-1", Parent: "local/p", Delegate: "local/d", Folder: "/x", Task: "t"}
	for _, kv := range delegateLauncher(rec).Env {
		if strings.HasPrefix(kv, delegation.ContextFromEnv+"=") {
			t.Errorf("the delegate inherits %s", kv)
		}
	}
	rec.Context, rec.ContextFrom = "small", delegation.FromDelegateDefault
	if env := delegateLauncher(rec).Env; !contains(env, delegation.ContextFromEnv+"=delegate_default") {
		t.Errorf("env lacks the source: %v", env)
	}
	args := delegateRunArgs(rec)
	want := []string{"run", "local/d", "--context", "small", "--", "t"}
	if !slices.Equal(args, want) {
		t.Errorf("args = %q, want %q", args, want)
	}
}

// A delegate's default_context handed down as --context stays a default: a
// vendor that cannot take it still starts. A level the call or entry chose
// refuses (ynh #1353).
func TestDelegateRunContextSource(t *testing.T) {
	for _, tc := range []struct {
		from    string
		refused bool
	}{{delegation.FromDelegateDefault, false}, {delegation.FromEntry, true}, {delegation.FromCall, true}} {
		t.Run(tc.from, func(t *testing.T) {
			isolateRun(t)
			dir := writeContextHarness(t, "small")
			t.Setenv(delegationHandleEnv, "dlg-test")
			t.Setenv(delegation.ContextFromEnv, tc.from)
			launched := false
			stubLaunchArgs(t, func([]string) error { launched = true; return nil })
			err := cmdRun([]string{dir, "-v", "cursor", "--context", "small"})
			if (err != nil) != tc.refused || launched == tc.refused {
				t.Fatalf("launched %v, err = %v, want refused %v", launched, err, tc.refused)
			}
			if _, ok := os.LookupEnv(delegation.ContextFromEnv); ok {
				t.Errorf("%s is left for the session to inherit", delegation.ContextFromEnv)
			}
		})
	}
}

// The window ynh removes for its own Claude session comes back for a delegate
// started from inside it.
func TestClaudeWindowRestoredForDelegates(t *testing.T) {
	t.Setenv(delegation.ClaudeCompactWindowEnv, "123456")
	t.Setenv(claudeWindowEnv, "")
	t.Setenv(contextLimitEnv, "")
	if err := os.Unsetenv(claudeWindowEnv); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv(contextLimitEnv); err != nil {
		t.Fatal(err)
	}
	if _, err := applyContext(delegation.ContextRequest{Vendor: "claude", Chosen: "small"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := os.LookupEnv(delegation.ClaudeCompactWindowEnv); ok {
		t.Fatal("the window is still set for the vendor")
	}
	if err := dropInheritedContext(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv(delegation.ClaudeCompactWindowEnv); got != "123456" {
		t.Errorf("window = %q, want it restored", got)
	}
}
