package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/vendor"
)

// runCursorCapturing runs dir on Cursor from the folder project and returns
// the adapter and vendor args the launch got, and what ynh printed.
func runCursorCapturing(t *testing.T, dir, project string, flags ...string) (vendor.Adapter, []string, string) {
	t.Helper()
	t.Chdir(project)
	stubCursorTrust(t, nil)
	var ad vendor.Adapter
	var args []string
	old := launchSessionFn
	t.Cleanup(func() { launchSessionFn = old })
	launchSessionFn = func(a vendor.Adapter, _, _ string, _ runArgs, _, _ string, vendorArgs []string, _ io.Writer) error {
		ad, args = a, vendorArgs
		return nil
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldErr := os.Stderr
	os.Stderr = w
	argv := append([]string{dir, "-v", "cursor"}, flags...)
	runErr := cmdRun(append(argv, "--", "hi"))
	os.Stderr = oldErr
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if runErr != nil {
		t.Fatal(runErr)
	}
	return ad, args, string(out)
}

// A person's own Cursor run starts in the project, never passes --trust (not
// even for a harness the person trusted), prints the launch line once, and
// writes nothing into the project (ynh #1116 C).
func TestCursorOwnRunStartsInProjectWithoutTrust(t *testing.T) {
	isolateRun(t)
	project := t.TempDir()
	dir := filepath.Join(t.TempDir(), "withskills")
	writeSkillHarness(t, dir, "withskills")

	ad, args, out := runCursorCapturing(t, dir, project, "--trust")

	cu, ok := ad.(*vendor.Cursor)
	if !ok || cu.WorkDir == "" {
		t.Fatalf("adapter = %#v, want a Cursor that starts in the project", ad)
	}
	if mustEval(t, cu.WorkDir) != mustEval(t, project) {
		t.Errorf("WorkDir = %q, want the project %q", cu.WorkDir, project)
	}
	for _, a := range args {
		if a == "--trust" {
			t.Errorf("--trust was passed: %q", args)
		}
	}
	want := vendor.CursorProjectLaunchLine(cu.WorkDir)
	if n := strings.Count(out, want); n != 1 {
		t.Errorf("launch line appeared %d times in %q, want once: %s", n, out, want)
	}
	if entries, _ := os.ReadDir(project); len(entries) != 0 {
		t.Errorf("the run wrote into the project: %v", entries)
	}
	if cu.LaunchLog == "" {
		t.Error("no launch log is set, so --resume could not find the session")
	}
	launches, err := vendor.ReadCursorLaunches(cu.LaunchLog)
	if err != nil || len(launches) != 1 || mustEval(t, launches[0].Folder) != mustEval(t, project) {
		t.Errorf("launches = %v, %v; want one in the project", launches, err)
	}
}

// --resume of a person's own Cursor run stops with a clear error when ynh has
// launched nothing in the folder, however many chats Cursor holds there.
func TestCursorOwnRunResumeStopsWithoutAMatch(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	project := t.TempDir()
	cu := &vendor.Cursor{WorkDir: project, LaunchLog: filepath.Join(t.TempDir(), "l.json")}
	err := launchSession(cu, t.TempDir(), "local--plain", runArgs{Resume: true}, "", "", nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "no cursor session to resume for local--plain") || !strings.Contains(err.Error(), project) {
		t.Fatalf("err = %v, want a clear no-session error naming the harness and folder", err)
	}
}

// Cursor runs none of the harness's hooks in a person's own session, so a
// chosen memory size says so rather than going unread in silence (ynh #1348).
func TestCursorOwnRunMemorySizeWarns(t *testing.T) {
	for _, chosen := range []bool{true, false} {
		isolateRun(t)
		t.Setenv(harness.MemorySizeEnv, "")
		dir := filepath.Join(t.TempDir(), "withskills")
		writeSkillHarness(t, dir, "withskills")
		args := []string{"--trust"}
		if chosen {
			args = append(args, "--memory", "small")
		}

		_, _, out := runCursorCapturing(t, dir, t.TempDir(), args...)

		if got := strings.Contains(out, "memory size small: Cursor does not run"); got != chosen {
			t.Errorf("chosen = %v: warned = %v: %s", chosen, got, out)
		}
	}
}
