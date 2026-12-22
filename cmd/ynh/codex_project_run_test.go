package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/vendor"
)

// runCodexCapturing runs dir on Codex from the folder project with --trust and
// returns the adapter and vendor args the launch got, and what ynh printed.
func runCodexCapturing(t *testing.T, dir, project string) (vendor.Adapter, []string, string) {
	t.Helper()
	t.Chdir(project)
	t.Setenv("CODEX_HOME", t.TempDir())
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
	runErr := cmdRun([]string{dir, "-v", "codex", "--trust", "--", "hi"})
	os.Stderr = oldErr
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if runErr != nil {
		t.Fatal(runErr)
	}
	return ad, args, string(out)
}

func writeNoSkillsHarness(t *testing.T, dir, name string) {
	t.Helper()
	writeSkillHarness(t, dir, name)
	if err := os.RemoveAll(filepath.Join(dir, "skills")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("harness codeword HARN-PLUM\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A person's own Codex run of a harness with no skills starts in the project,
// reads the harness inline, writes nothing into the project and never marks
// the project a trusted one (ynh #1116).
func TestCodexOwnRunStartsInProjectWithoutSkills(t *testing.T) {
	isolateRun(t)
	project := t.TempDir()
	dir := filepath.Join(t.TempDir(), "plain")
	writeNoSkillsHarness(t, dir, "plain")

	ad, args, out := runCodexCapturing(t, dir, project)

	cx, ok := ad.(*vendor.Codex)
	if !ok || cx.WorkDir == "" {
		t.Fatalf("adapter = %#v, want a Codex that starts in the project", ad)
	}
	if got, _ := filepath.EvalSymlinks(cx.WorkDir); got != mustEval(t, project) {
		t.Errorf("WorkDir = %q, want the project %q", cx.WorkDir, project)
	}
	if cx.Marker == "" || !strings.Contains(strings.Join(args, "\n"), cx.Marker) {
		t.Errorf("marker %q is not in the developer instructions: %q", cx.Marker, args)
	}
	if !strings.Contains(strings.Join(args, "\n"), "HARN-PLUM") {
		t.Errorf("harness instructions are not inline: %q", args)
	}
	for _, a := range args {
		if strings.Contains(a, "projects.") {
			t.Errorf("arg %q marks a project trusted", a)
		}
	}
	entries, _ := os.ReadDir(project)
	if len(entries) != 0 {
		t.Errorf("the run wrote into the project: %v", entries)
	}
	if strings.Contains(out, "runs in its snapshot") {
		t.Errorf("the skills line was printed for a harness without skills: %q", out)
	}
}

// A harness with skills starts in the project too: its skills go in a session
// Codex home, nothing is written into the project, and the marker lets
// --resume find the session (ynh #1098).
func TestCodexOwnRunStartsInProjectWithSkills(t *testing.T) {
	isolateRun(t)
	project := t.TempDir()
	dir := filepath.Join(t.TempDir(), "withskills")
	writeSkillHarness(t, dir, "withskills")

	ad, args, out := runCodexCapturing(t, dir, project)

	cx, ok := ad.(*vendor.Codex)
	if !ok || cx.WorkDir == "" {
		t.Fatalf("adapter = %#v, want a Codex that starts in the project", ad)
	}
	if got := mustEval(t, cx.WorkDir); got != mustEval(t, project) {
		t.Errorf("WorkDir = %q, want the project %q", cx.WorkDir, project)
	}
	if cx.SessionHome == "" || cx.UserHome == "" {
		t.Errorf("adapter = %#v, want a session Codex home for the skills", cx)
	}
	if cx.Marker == "" || !strings.Contains(strings.Join(args, "\n"), cx.Marker) {
		t.Errorf("marker %q is not in the developer instructions: %q", cx.Marker, args)
	}
	if entries, _ := os.ReadDir(project); len(entries) != 0 {
		t.Errorf("the run wrote into the project: %v", entries)
	}
	if strings.Contains(out, "snapshot") {
		t.Errorf("the run says it stays in a snapshot: %q", out)
	}
}

func TestCodexInstructionsWithMarker(t *testing.T) {
	if got := codexInstructionsWithMarker("be brief", ""); got != "be brief" {
		t.Errorf("no marker: %q", got)
	}
	if got := codexInstructionsWithMarker("", "(m)"); got != "(m)" {
		t.Errorf("only marker: %q", got)
	}
	if got := codexInstructionsWithMarker("be brief\n", "(m)"); got != "be brief\n\n(m)" {
		t.Errorf("both: %q", got)
	}
}

func mustEval(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// --resume of a person's own Codex run in the project finds only this
// harness's session in this folder, and stops with a clear error when there is
// none (no fall back to Codex's own "last session").
func TestCodexOwnRunResumeStopsWithoutAMatch(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	cx := &vendor.Codex{WorkDir: t.TempDir(), Marker: vendor.CodexHarnessMarker("local--plain")}
	err := launchSession(cx, t.TempDir(), "local--plain", runArgs{Resume: true}, "", "", nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "no codex session to resume for local--plain") || !strings.Contains(err.Error(), cx.WorkDir) {
		t.Fatalf("err = %v, want a clear no-session error naming the harness and folder", err)
	}
}
