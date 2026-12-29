package main

import (
	"os"
	"strings"
	"testing"
)

// TestMain clears the caller's ynh environment for the whole package.
//
// Every YNH_ and YND_ variable goes: `ynh agent run` exports them to everything
// it starts, and an inherited YNH_VENDOR or YNH_HOME changes what ynd does.
//
// skipConfirmEnv() honours YNH_YES and CI, so any test that drives a
// confirmation prompt behaves differently depending on where it runs. Of the
// 23 prompt-driven inspect tests, exactly one cleared CI for itself; the rest
// inherited whatever the machine had. Three of them passed locally and failed
// on GitHub Actions, which exports CI=true, because under skip-confirm the
// prompt they stub is never reached at all.
//
// The same ambient dependency put TestYnd_Migrate in the opposite position:
// green in CI, red on a developer machine.
//
// Clearing it once here means a test that wants skip-confirm has to ask for it
// with t.Setenv, which is visible in the test, rather than inheriting it from
// the environment, which is not. A test's result should not depend on who ran
// it.
func TestMain(m *testing.M) {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if name == "CI" || strings.HasPrefix(name, "YNH_") || strings.HasPrefix(name, "YND_") {
			if err := os.Unsetenv(name); err != nil {
				panic(err)
			}
		}
	}
	os.Exit(m.Run())
}
