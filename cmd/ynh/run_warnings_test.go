//go:build unix

package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/permission"
)

// A launch's setup warnings, and any the vendor adapter raises inside its own
// launch call, print together in one numbered batch after "Launching", ahead of
// the vendor's process
// (ynh #807, ynw-m08qq). Cursor's print-mode warnings come from
// LaunchNonInteractive, a shim stands in for the vendor's binary, and
// ynh's real child-start hook is what prints the batch.
func TestCmdRun_AdapterLaunchWarningsAreNumberedWithTheSetupOnes(t *testing.T) {
	isolateRun(t)
	// Earlier tests in the package leave the permission env behind (cmdRun sets it).
	t.Setenv(permission.CapEnv, "")
	t.Setenv(permission.SourceEnv, "")
	t.Chdir(t.TempDir())
	shims := t.TempDir()
	// ynh's trust question (-p with an empty prompt) gets the trusted answer.
	if err := os.WriteFile(filepath.Join(shims, "agent"), []byte("#!/bin/sh\nif [ \"$1\" = -p ] && [ -z \"$2\" ]; then echo 'No prompt provided for print mode'; exit 1; fi\necho '<<vendor starts>>' >&2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))

	harnessDir := filepath.Join(t.TempDir(), "h")
	writeSkillHarness(t, harnessDir, "h")
	// on_session_end Cursor cannot express (a setup warning); on_stop does not
	// fire in Cursor's print mode (raised by the launch).
	manifest := `{"name":"h","version":"0.1.0","default_vendor":"cursor","hooks":{` +
		`"before_tool":[{"command":"true","matcher":"Bash","timeout":5}],` +
		`"on_stop":[{"command":"true"}]}}`
	if err := os.WriteFile(filepath.Join(harnessDir, ".agents/harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	// Cursor links skills into the project: record the consent once, as the
	// refusal says, so the run below goes ahead with no terminal.
	if err := cmdRun([]string{harnessDir, "-v", "cursor", "--trust", "--install"}); err != nil {
		t.Fatalf("install: %v", err)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldErr := os.Stderr
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = oldErr })

	runErr := cmdRun([]string{harnessDir, "-v", "cursor", "--trust", "--", "do the thing"})
	os.Stderr = oldErr
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if runErr != nil {
		t.Fatalf("cmdRun: %v\n%s", runErr, out)
	}
	got := string(out)

	if strings.Contains(got, "warning:") {
		t.Errorf("an unnumbered warning printed:\n%s", got)
	}
	vendorAt := strings.Index(got, "<<vendor starts>>")
	setup, adapter := strings.Index(got, "hook "), strings.Index(got, "print mode")
	n := strings.Count(got, " of 2:")
	if n != 2 || setup < 0 || adapter < 0 || vendorAt < 0 {
		t.Fatalf("want a setup warning and an adapter warning numbered of 2, and the vendor's output:\n%s", got)
	}
	if setup >= vendorAt || adapter >= vendorAt {
		t.Errorf("a warning printed after the vendor started:\n%s", got)
	}
}

// The telemetry setup notices are warnings too: ynh run raises them during
// setup (startLaunchRecord), so they are held and numbered after "Launching",
// not printed as they are raised.
func TestCmdRun_TelemetryNoticeIsNumberedAfterLaunching(t *testing.T) {
	isolateRun(t)
	t.Setenv(permission.CapEnv, "")
	t.Setenv(permission.SourceEnv, "")
	t.Chdir(t.TempDir())
	shims := t.TempDir()
	if err := os.WriteFile(filepath.Join(shims, "claude"), []byte("#!/bin/sh\necho '<<vendor starts>>' >&2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	// An OTLP destination whose protocol ynh cannot speak: it writes to the spool
	// and says so.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "grpc")
	t.Setenv("YNR_SPOOL", t.TempDir())

	harnessDir := filepath.Join(t.TempDir(), "h")
	writeSkillHarness(t, harnessDir, "h")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldErr := os.Stderr
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = oldErr })

	runErr := cmdRun([]string{harnessDir, "-v", "claude", "--trust", "--", "do the thing"})
	os.Stderr = oldErr
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if runErr != nil {
		t.Fatalf("cmdRun: %v\n%s", runErr, out)
	}
	got := string(out)

	launching := strings.Index(got, "Launching")
	notice := strings.Index(got, "warning 1 of 1: OTEL_EXPORTER_OTLP_PROTOCOL is not http/json")
	if launching < 0 || notice < 0 {
		t.Fatalf("want the telemetry notice numbered `warning 1 of 1`:\n%s", got)
	}
	if notice < launching {
		t.Errorf("the telemetry notice printed before Launching:\n%s", got)
	}
	if !strings.Contains(got, "  Fix: set OTEL_EXPORTER_OTLP_PROTOCOL to http/json or http/protobuf") {
		t.Errorf("the notice has no Fix line:\n%s", got)
	}
}
