package main

import (
	"os"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/permission"
)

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
