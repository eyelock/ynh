//go:build unix

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A launch whose setup raises two warnings prints both, numbered, after the
// rest of the setup output and before the vendor starts (ynh #807, ynw-1uwn).
func TestCmdRun_SetupWarningsPrintNumberedLastBeforeLaunch(t *testing.T) {
	isolateRun(t)
	t.Chdir(t.TempDir())
	harnessDir := filepath.Join(t.TempDir(), "h")
	writeSkillHarness(t, harnessDir, "h")
	// Two hook warnings on OpenCode: an event it cannot express, and a matcher
	// on an event with no tool to test it against.
	manifest := `{"name":"h","version":"0.1.0","default_vendor":"opencode","hooks":{` +
		`"on_session_end":[{"command":"true"}],` +
		`"on_stop":[{"command":"true","matcher":"Bash"}]}}`
	if err := os.WriteFile(filepath.Join(harnessDir, ".agents/harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldErr := os.Stderr
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = oldErr })

	stubLaunch(t, func(_ string, _ runArgs) error {
		_, _ = os.Stderr.WriteString("<<vendor starts>>\n")
		return nil
	})
	runErr := cmdRun([]string{harnessDir, "-v", "opencode"})
	os.Stderr = oldErr
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if runErr != nil {
		t.Fatalf("cmdRun: %v\n%s", runErr, out)
	}
	got := string(out)

	one, two := strings.Index(got, "warning 1 of 2"), strings.Index(got, "warning 2 of 2")
	launching, vendor := strings.Index(got, "Launching "), strings.Index(got, "<<vendor starts>>")
	if one < 0 || two < 0 || strings.Contains(got, "warning:") {
		t.Fatalf("want two numbered warnings and no unnumbered one:\n%s", got)
	}
	if launching < 0 || launching >= one || one >= two || two >= vendor {
		t.Errorf("order wrong, want Launching < warning 1 < warning 2 < vendor start:\n%s", got)
	}
}
