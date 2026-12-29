package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/permission"
)

// ynh #1026, K2: a content change narrows what a run is granted. The run still
// starts; it opens at none with no MCP pre-approval, and says so in one line.

// acceptedClaudeHarness installs and accepts the Claude MCP harness, then
// returns its id and a function that changes its content.
func acceptedClaudeHarness(t *testing.T) (id string, change func()) {
	t.Helper()
	isolateRun(t)
	t.Chdir(t.TempDir())
	id = installTrustedTestHarness(t, os.Getenv("YNH_HOME"), "cl", mcpClaudeHarness)
	p := loadInstalled(t, id)
	return id, func() {
		t.Helper()
		if err := os.WriteFile(filepath.Join(p.Dir, "AGENTS.md"), []byte("rewritten after acceptance"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// runCapturing runs cmdRun with the vendor launch stubbed, and returns the
// vendor's arguments and what ynh printed to stderr.
func runCapturing(t *testing.T, argv ...string) (args []string, stderr string) {
	t.Helper()
	got := captureLaunch(t)
	// A one-shot run sets the cap its own delegates inherit; do not carry it
	// from one run of this test to the next.
	t.Setenv(permission.CapEnv, "")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	runErr := cmdRun(argv)
	os.Stderr = old
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if runErr != nil {
		t.Fatalf("a content change must not refuse the run: %v", runErr)
	}
	return *got, string(out)
}

func joined(args []string) string { return strings.Join(args, "\n") }

func TestContentChangedOneShotRunOpensAtNoneWithNoMCPApproval(t *testing.T) {
	id, change := acceptedClaudeHarness(t)

	args, out := runCapturing(t, id, "--", "hi")
	if !strings.Contains(joined(args), wantClaudeRule) || !strings.Contains(joined(args), "bypassPermissions") {
		t.Fatalf("an unchanged accepted run should be pre-approved at all: %q", args)
	}
	if strings.Contains(out, "its content changed") {
		t.Errorf("an unchanged harness printed the line: %q", out)
	}

	change()
	args, out = runCapturing(t, id, "--", "hi")
	if strings.Contains(joined(args), wantClaudeRule) {
		t.Errorf("a changed harness kept MCP pre-approval: %q", args)
	}
	if strings.Contains(joined(args), "bypassPermissions") {
		t.Errorf("a changed harness kept its level: %q", args)
	}
	for _, want := range []string{id + ": its content changed since you accepted it on ", "(harness)", "opens at none, with no MCP pre-approval", "ynh trust accept " + id + " restores it", "auto-approve: none (content)"} {
		if !strings.Contains(out, want) {
			t.Errorf("stderr lacks %q:\n%s", want, out)
		}
	}

	// A wider --auto-approve is narrowed, not refused, and the line says so.
	_, out = runCapturing(t, id, "--auto-approve", "edits", "--", "hi")
	if !strings.Contains(out, "(--auto-approve edits is narrowed to none)") {
		t.Errorf("the line does not say the flag was narrowed:\n%s", out)
	}

	// Accepting again restores both.
	if err := cmdTrustTo([]string{"accept", id}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	args, out = runCapturing(t, id, "--", "hi")
	if !strings.Contains(joined(args), wantClaudeRule) || !strings.Contains(joined(args), "bypassPermissions") || strings.Contains(out, "its content changed") {
		t.Errorf("trust accept did not restore the grants: %q\n%s", args, out)
	}
}

// A record written before v0.20.0 has no content digests and reads as changed
// (C3): it runs at none until accepted once.
func TestPreContentRecordRunsAtNoneUntilAccepted(t *testing.T) {
	id, _ := acceptedClaudeHarness(t)
	store, err := loadTrustStore()
	if err != nil {
		t.Fatal(err)
	}
	rec := store.Harnesses[id]
	rec.Content = nil
	store.Harnesses[id] = rec
	if err := saveTrustStore(store); err != nil {
		t.Fatal(err)
	}
	args, out := runCapturing(t, id, "--", "hi")
	if strings.Contains(joined(args), wantClaudeRule) || strings.Contains(joined(args), "bypassPermissions") {
		t.Errorf("a record with no content digests kept its grants: %q", args)
	}
	if !strings.Contains(out, "accepted before content digests existed") || !strings.Contains(out, "ynh trust accept "+id) {
		t.Errorf("no line naming why:\n%s", out)
	}
}

// An interactive run has no level: it loses only pre-approval and prints the
// line, and still starts.
func TestContentChangedInteractiveRunPrintsTheLine(t *testing.T) {
	id, change := acceptedClaudeHarness(t)
	change()
	_, out := runCapturing(t, id)
	if !strings.Contains(out, "its content changed") || !strings.Contains(out, "so it runs without auto-approval") {
		t.Errorf("interactive line:\n%s", out)
	}
	if strings.Contains(out, "auto-approve: none (content)") {
		t.Errorf("an interactive run has no level to narrow:\n%s", out)
	}
}

// A delegate session is a one-shot ynh run with the delegation handle set;
// both transports end there, so it is narrowed the same way.
func TestContentChangedResolvesNoneForADelegate(t *testing.T) {
	p := &harness.Harness{Name: "h", AutoApprove: "all"}
	rp, err := resolveRunPermission(p, "claude", "", t.TempDir(), true, func(string) string { return "" }, 1000, true)
	if err != nil {
		t.Fatal(err)
	}
	if rp.Level != permission.None || rp.From != permission.SourceContent {
		t.Errorf("level %s from %s, want none from content", rp.Level, rp.From)
	}
	// Already narrower than none is impossible; an equal level keeps its source.
	p.AutoApprove = "none"
	rp, _ = resolveRunPermission(p, "claude", "", t.TempDir(), true, func(string) string { return "" }, 1000, true)
	if rp.Level != permission.None || rp.From != permission.SourceDelegateDefault {
		t.Errorf("a level already none changed source: %s from %s", rp.Level, rp.From)
	}
}

func TestAgentAdmissionCarriesTheContentNarrowing(t *testing.T) {
	adm := Admission{minted: true, Trusted: true, ID: "local/x", ContentChanged: []string{"harness"}}
	for _, v := range grantVendors {
		a := agentAdmission(adm, v.name, false, "all", false)
		if a.Refusal != nil || a.MCPApprove || !a.ContentNarrowed || !strings.Contains(a.ContentLine, "(--auto-approve all is narrowed to none)") {
			t.Errorf("%s: %+v", v.name, a)
		}
	}
	if grantsFor(adm, "claude", true, false).MCPApprove {
		t.Error("a content change kept the MCP grant")
	}
	if !grantsFor(adm, "claude", true, false).Workspace {
		t.Error("a content change is documented to withhold only the level and MCP pre-approval")
	}
}

// ynh check reports a content-only change as a notice and passes (D5).
func TestCheckReportsAContentChangeAsANotice(t *testing.T) {
	id, change := acceptedClaudeHarness(t)
	var stdout, stderr strings.Builder
	if err := cmdCheck([]string{id}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stderr.String(), "notice") {
		t.Errorf("an unchanged harness got a notice: %q", stderr.String())
	}
	change()
	stdout.Reset()
	stderr.Reset()
	if err := cmdCheck([]string{id}, &stdout, &stderr); err != nil {
		t.Fatalf("a content-only change failed the check: %v", err)
	}
	if !strings.Contains(stderr.String(), "ynh: notice: "+id+": its content changed") {
		t.Errorf("no notice: %q", stderr.String())
	}
}

// Cursor cannot hold none, so a content change fails closed there, naming the
// content change and not an --auto-approve the caller never passed (decision A,
// an exception to design D5).
func TestContentChangedFailsClosedOnCursor(t *testing.T) {
	p := &harness.Harness{Name: "h", AutoApprove: "all"}
	env := func(string) string { return "" }
	_, err := resolveRunPermission(p, "cursor", "", t.TempDir(), false, env, 1000, true)
	if err == nil || !strings.Contains(err.Error(), "content changed") || strings.HasPrefix(err.Error(), "--auto-approve") {
		t.Fatalf("a content change on Cursor: %v", err)
	}
	// Unchanged, the same harness still runs on Cursor at all.
	if _, err := resolveRunPermission(p, "cursor", "", t.TempDir(), false, env, 1000, false); err != nil {
		t.Fatalf("an unchanged harness on Cursor: %v", err)
	}
}
