package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/plugin"
)

func writeDelegateTestHarness(t *testing.T, dir, name string) {
	t.Helper()
	hj := &plugin.HarnessJSON{Name: name, Version: "0.1.0"}
	if err := plugin.SavePluginJSON(dir, hj); err != nil {
		t.Fatal(err)
	}
}

func loadTestDelegates(t *testing.T, dir string) []plugin.DelegateMeta {
	t.Helper()
	hj, err := plugin.LoadPluginJSON(dir)
	if err != nil {
		t.Fatalf("LoadPluginJSON: %v", err)
	}
	return hj.DelegatesTo
}

// ---- routing -------------------------------------------------------

func TestCmdDelegate_NoArgs(t *testing.T) {
	err := cmdDelegate([]string{})
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("expected usage error, got: %v", err)
	}
}

func TestCmdDelegate_UnknownSubcommand(t *testing.T) {
	err := cmdDelegate([]string{"bogus"})
	if err == nil || !strings.Contains(err.Error(), "unknown delegate subcommand") {
		t.Errorf("expected unknown subcommand error, got: %v", err)
	}
}

// ---- add -------------------------------------------------------

func TestCmdDelegateAdd_MissingArgs(t *testing.T) {
	var buf bytes.Buffer
	err := cmdDelegateTo([]string{"add"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("expected usage error, got: %v", err)
	}
}

func TestCmdDelegateAdd_UnknownFlag(t *testing.T) {
	var buf bytes.Buffer
	err := cmdDelegateTo([]string{"add", "--bogus"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Errorf("expected unknown flag error, got: %v", err)
	}
}

func TestCmdDelegateAdd_PathBased(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/agent"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	dels := loadTestDelegates(t, dir)
	if len(dels) != 1 || dels[0].Git != "github.com/example-org/agent" {
		t.Errorf("expected 1 delegate, got %+v", dels)
	}
	if !strings.Contains(buf.String(), "Added") {
		t.Errorf("expected 'Added' in output, got: %q", buf.String())
	}
}

func TestCmdDelegateAdd_RefusesLocalPath(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")
	other := t.TempDir()

	for _, src := range []string{other, "./sibling", "../sibling", "~/delegate", "file://" + other} {
		var buf bytes.Buffer
		err := cmdDelegateTo([]string{"add", dir, src}, &buf)
		if err == nil || !strings.Contains(err.Error(), "delegates are remote") {
			t.Errorf("%q: expected remote-only refusal, got: %v", src, err)
		}
	}
	if dels := loadTestDelegates(t, dir); len(dels) != 0 {
		t.Errorf("expected no delegates written, got %+v", dels)
	}
}

func TestCmdDelegateAdd_WithFlags(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/agent",
		"--path", "agents/coder",
		"--ref", "v2",
	}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	dels := loadTestDelegates(t, dir)
	if len(dels) != 1 {
		t.Fatalf("expected 1 delegate, got %d", len(dels))
	}
	if dels[0].Path != "agents/coder" || dels[0].Ref != "v2" {
		t.Errorf("unexpected delegate: %+v", dels[0])
	}
}

func TestCmdDelegateAdd_Duplicate(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/agent"}, &buf); err != nil {
		t.Fatal(err)
	}

	err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/agent"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "already present") {
		t.Errorf("expected already-present error, got: %v", err)
	}
}

// ---- remove -------------------------------------------------------

func TestCmdDelegateRemove_MissingArgs(t *testing.T) {
	var buf bytes.Buffer
	err := cmdDelegateTo([]string{"remove"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("expected usage error, got: %v", err)
	}
}

func TestCmdDelegateRemove_PathBased(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/agent"}, &buf); err != nil {
		t.Fatal(err)
	}

	buf.Reset()
	if err := cmdDelegateTo([]string{"remove", dir, "github.com/example-org/agent"}, &buf); err != nil {
		t.Fatalf("remove: %v", err)
	}

	dels := loadTestDelegates(t, dir)
	if len(dels) != 0 {
		t.Errorf("expected 0 delegates after remove, got %d", len(dels))
	}
	if !strings.Contains(buf.String(), "Removed") {
		t.Errorf("expected 'Removed' in output, got: %q", buf.String())
	}
}

func TestCmdDelegateRemove_NotFound(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	err := cmdDelegateTo([]string{"remove", dir, "github.com/example-org/agent"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected not-found error, got: %v", err)
	}
}

func TestCmdDelegateRemove_Ambiguous(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/mono", "--path", "a"}, &buf); err != nil {
		t.Fatal(err)
	}
	if err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/mono", "--path", "b"}, &buf); err != nil {
		t.Fatal(err)
	}

	err := cmdDelegateTo([]string{"remove", dir, "github.com/example-org/mono"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "disambiguate") {
		t.Errorf("expected disambiguate error, got: %v", err)
	}
}

// ---- update -------------------------------------------------------

func TestCmdDelegateUpdate_MissingArgs(t *testing.T) {
	var buf bytes.Buffer
	err := cmdDelegateTo([]string{"update"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("expected usage error, got: %v", err)
	}
}

func TestCmdDelegateUpdate_NoChangeFlags(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	err := cmdDelegateTo([]string{"update", dir, "github.com/example-org/agent"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Errorf("expected at-least-one error, got: %v", err)
	}
}

func TestCmdDelegateUpdate_Ref(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/agent", "--ref", "v1"}, &buf); err != nil {
		t.Fatal(err)
	}

	buf.Reset()
	if err := cmdDelegateTo([]string{"update", dir, "github.com/example-org/agent", "--ref", "v2"}, &buf); err != nil {
		t.Fatalf("update: %v", err)
	}

	dels := loadTestDelegates(t, dir)
	if dels[0].Ref != "v2" {
		t.Errorf("expected ref v2, got %q", dels[0].Ref)
	}
	if !strings.Contains(buf.String(), "Updated") {
		t.Errorf("expected 'Updated' in output, got: %q", buf.String())
	}
}

func TestCmdDelegateUpdate_Path(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/agent", "--path", "old"}, &buf); err != nil {
		t.Fatal(err)
	}
	if err := cmdDelegateTo([]string{"update", dir, "github.com/example-org/agent", "--path", "new"}, &buf); err != nil {
		t.Fatalf("update: %v", err)
	}

	dels := loadTestDelegates(t, dir)
	if dels[0].Path != "new" {
		t.Errorf("expected path=new, got %q", dels[0].Path)
	}
}

// ---- validateDelegateTarget -----------------------------------------

func writePluginManifest(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, plugin.PluginDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, plugin.PluginDir, plugin.PluginFile),
		[]byte(`{"name":"x","version":"0.1.0"}`), 0o644,
	); err != nil {
		t.Fatal(err)
	}
}

func TestValidateDelegateTarget_RootIsHarness(t *testing.T) {
	dir := t.TempDir()
	writePluginManifest(t, dir)

	got, err := validateDelegateTarget(dir, "github.com/example-org/r", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "" {
		t.Errorf("expected empty auto-path, got %q", got)
	}
}

func TestValidateDelegateTarget_SingleSubdir(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "vendor-harness")
	writePluginManifest(t, sub)

	got, err := validateDelegateTarget(dir, "github.com/example-org/r", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "vendor-harness" {
		t.Errorf("expected auto-path %q, got %q", "vendor-harness", got)
	}
}

func TestValidateDelegateTarget_Ambiguous(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"planner", "vendor-harness", "media"} {
		writePluginManifest(t, filepath.Join(dir, name))
	}

	_, err := validateDelegateTarget(dir, "github.com/example-org/r", "")
	if err == nil {
		t.Fatal("expected ambiguous error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "ambiguous") || !strings.Contains(msg, "--path") {
		t.Errorf("expected ambiguous + --path hint, got: %q", msg)
	}
	for _, name := range []string{"planner", "vendor-harness", "media"} {
		if !strings.Contains(msg, name) {
			t.Errorf("expected %q in error, got: %q", name, msg)
		}
	}
}

func TestValidateDelegateTarget_NoManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := validateDelegateTarget(dir, "github.com/example-org/r", "")
	if err == nil {
		t.Fatal("expected no-manifest error")
	}
	if !strings.Contains(err.Error(), "no harness manifest") {
		t.Errorf("expected no-manifest error, got: %v", err)
	}
}

func TestValidateDelegateTarget_GivenPathMissing(t *testing.T) {
	dir := t.TempDir()
	// basePath has no manifest; givenPath was non-empty so basePath is the
	// already-resolved subdir → must not auto-resolve.
	_, err := validateDelegateTarget(dir, "github.com/example-org/r", "subdir")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "github.com/example-org/r/subdir") {
		t.Errorf("expected resolved path in error, got: %v", err)
	}
}

func TestCmdDelegateUpdate_FromPath(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/mono", "--path", "a", "--ref", "v1"}, &buf); err != nil {
		t.Fatal(err)
	}
	if err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/mono", "--path", "b", "--ref", "v1"}, &buf); err != nil {
		t.Fatal(err)
	}
	if err := cmdDelegateTo([]string{"update", dir, "github.com/example-org/mono", "--from-path", "a", "--ref", "v2"}, &buf); err != nil {
		t.Fatalf("update with from-path: %v", err)
	}

	dels := loadTestDelegates(t, dir)
	refByPath := map[string]string{}
	for _, del := range dels {
		refByPath[del.Path] = del.Ref
	}
	if refByPath["a"] != "v2" || refByPath["b"] != "v1" {
		t.Errorf("unexpected delegates after from-path update: %+v", dels)
	}
}

func TestCmdDelegateAdd_ProfileAndFocus(t *testing.T) {
	for _, tc := range []struct {
		flag string
		get  func(plugin.DelegateMeta) string
	}{
		{"--profile", func(d plugin.DelegateMeta) string { return d.Profile }},
		{"--focus", func(d plugin.DelegateMeta) string { return d.Focus }},
	} {
		dir := t.TempDir()
		writeDelegateTestHarness(t, dir, "h")
		var buf bytes.Buffer
		if err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/agent", tc.flag, "x"}, &buf); err != nil {
			t.Fatalf("%s: %v", tc.flag, err)
		}
		dels := loadTestDelegates(t, dir)
		if len(dels) != 1 || tc.get(dels[0]) != "x" {
			t.Errorf("%s: got %+v", tc.flag, dels)
		}
		if !strings.Contains(buf.String(), `"x"`) {
			t.Errorf("%s: output should name the selection, got %q", tc.flag, buf.String())
		}
	}
}

func TestCmdDelegateAdd_BothProfileAndFocus(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")
	var buf bytes.Buffer
	err := cmdDelegateTo([]string{"add", dir, "github.com/example-org/agent", "--profile", "p", "--focus", "f"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "names both profile") {
		t.Fatalf("expected both-named error, got: %v", err)
	}
	if got := loadTestDelegates(t, dir); len(got) != 0 {
		t.Errorf("nothing should be written, got %+v", got)
	}
}

func TestCmdDelegateAdd_SelectionFlagNeedsValue(t *testing.T) {
	for _, f := range []string{"--profile", "--focus"} {
		var buf bytes.Buffer
		err := cmdDelegateTo([]string{"add", "h", "u", f}, &buf)
		if err == nil || !strings.Contains(err.Error(), f+" requires a value") {
			t.Errorf("%s: got %v", f, err)
		}
	}
}

// "." names the current harness folder, the same form ynh info takes.
func TestCmdDelegateAdd_DotPath(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")
	t.Chdir(dir)

	var buf bytes.Buffer
	if err := cmdDelegateTo([]string{"add", ".", "github.com/example-org/agent"}, &buf); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if dels := loadTestDelegates(t, dir); len(dels) != 1 {
		t.Errorf("expected 1 delegate, got %+v", dels)
	}
}

// ---- URL scheme (ynh #1175) -----------------------------------------

func TestCmdDelegateAdd_RefusesUnacceptedSchemes(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	for _, src := range []string{
		"http://example.com/org/agent.git",
		"HTTP://example.com/org/agent.git",
		"git://example.com/org/agent.git",
		"ftp://example.com/org/agent.git",
	} {
		var buf bytes.Buffer
		err := cmdDelegateTo([]string{"add", dir, src}, &buf)
		if err == nil || !strings.Contains(err.Error(), "not accepted") ||
			!strings.Contains(err.Error(), "https://") || !strings.Contains(err.Error(), "git@host:owner/repo.git") || !strings.Contains(err.Error(), "ssh://") {
			t.Errorf("%q: expected refusal naming the accepted forms, got: %v", src, err)
		}
	}
	if dels := loadTestDelegates(t, dir); len(dels) != 0 {
		t.Errorf("expected no delegates written, got %+v", dels)
	}
}

func TestCmdDelegateUpdate_RefusesUnacceptedSchemes(t *testing.T) {
	dir := t.TempDir()
	writeDelegateTestHarness(t, dir, "h")

	for _, src := range []string{"http://example.com/org/agent.git", "git://example.com/org/agent.git"} {
		var buf bytes.Buffer
		err := cmdDelegateTo([]string{"update", dir, src, "--ref", "v2"}, &buf)
		if err == nil || !strings.Contains(err.Error(), "not accepted") {
			t.Errorf("%q: expected refusal, got: %v", src, err)
		}
	}
}

func TestCmdDelegateAdd_AcceptsHTTPSAndSSHForms(t *testing.T) {
	for _, src := range []string{
		"https://example.com/org/agent.git",
		"HTTPS://example.com/org/agent.git",
		"git@example.com:org/agent.git",
		"ssh://git@example.com/org/agent.git",
		"example.com/org/agent",
	} {
		dir := t.TempDir()
		writeDelegateTestHarness(t, dir, "h")
		var buf bytes.Buffer
		if err := cmdDelegateTo([]string{"add", dir, src}, &buf); err != nil {
			t.Errorf("%q: expected accepted, got: %v", src, err)
			continue
		}
		if dels := loadTestDelegates(t, dir); len(dels) != 1 {
			t.Errorf("%q: expected one delegate written, got %+v", src, dels)
		}
	}
}
