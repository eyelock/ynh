package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// writeIncludeTestHarness creates a minimal plugin.json in dir.
func writeIncludeTestHarness(t *testing.T, dir, name string) {
	t.Helper()
	hj := &plugin.HarnessJSON{Name: name, Version: "0.1.0"}
	if err := plugin.SavePluginJSON(dir, hj); err != nil {
		t.Fatal(err)
	}
}

func loadTestIncludes(t *testing.T, dir string) []plugin.IncludeMeta {
	t.Helper()
	hj, err := plugin.LoadPluginJSON(dir)
	if err != nil {
		t.Fatalf("LoadPluginJSON: %v", err)
	}
	return hj.Includes
}

// ---- routing -------------------------------------------------------

func TestCmdInclude_NoArgs(t *testing.T) {
	err := cmdInclude([]string{})
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("expected usage error, got: %v", err)
	}
}

func TestCmdInclude_UnknownSubcommand(t *testing.T) {
	err := cmdInclude([]string{"bogus"})
	if err == nil || !strings.Contains(err.Error(), "unknown include subcommand") {
		t.Errorf("expected unknown subcommand error, got: %v", err)
	}
}

// ---- add -------------------------------------------------------

func TestCmdIncludeAdd_MissingArgs(t *testing.T) {
	var buf bytes.Buffer
	err := cmdIncludeTo([]string{"add"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("expected usage error, got: %v", err)
	}
}

func TestCmdIncludeAdd_UnknownFlag(t *testing.T) {
	var buf bytes.Buffer
	err := cmdIncludeTo([]string{"add", "--bogus"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Errorf("expected unknown flag error, got: %v", err)
	}
}

func TestCmdIncludeAdd_PathBased(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	incs := loadTestIncludes(t, dir)
	if len(incs) != 1 || incs[0].Git != "github.com/example-org/tools" {
		t.Errorf("expected 1 include, got %+v", incs)
	}
	if !strings.Contains(buf.String(), "Added") {
		t.Errorf("expected 'Added' in output, got: %q", buf.String())
	}
}

func TestCmdIncludeAdd_WithFlags(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools",
		"--path", "plugins/search",
		"--ref", "v2",
	}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	incs := loadTestIncludes(t, dir)
	if len(incs) != 1 {
		t.Fatalf("expected 1 include, got %d", len(incs))
	}
	if incs[0].Path != "plugins/search" || incs[0].Ref != "v2" {
		t.Errorf("unexpected include: %+v", incs[0])
	}
}

func TestCmdIncludeAdd_Duplicate(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools"}, &buf); err != nil {
		t.Fatal(err)
	}

	err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "already present") {
		t.Errorf("expected already-present error, got: %v", err)
	}
}

func TestCmdIncludeAdd_Replace(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools", "--ref", "v1"}, &buf); err != nil {
		t.Fatal(err)
	}

	buf.Reset()
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools", "--ref", "v2", "--replace"}, &buf); err != nil {
		t.Fatalf("replace failed: %v", err)
	}

	incs := loadTestIncludes(t, dir)
	if len(incs) != 1 || incs[0].Ref != "v2" {
		t.Errorf("expected ref v2 after replace, got %+v", incs)
	}
	if !strings.Contains(buf.String(), "Replaced") {
		t.Errorf("expected 'Replaced' in output, got: %q", buf.String())
	}
}

// ---- remove -------------------------------------------------------

func TestCmdIncludeRemove_MissingArgs(t *testing.T) {
	var buf bytes.Buffer
	err := cmdIncludeTo([]string{"remove"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("expected usage error, got: %v", err)
	}
}

func TestCmdIncludeRemove_PathBased(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools"}, &buf); err != nil {
		t.Fatal(err)
	}

	buf.Reset()
	if err := cmdIncludeTo([]string{"remove", dir, "github.com/example-org/tools"}, &buf); err != nil {
		t.Fatalf("remove: %v", err)
	}

	incs := loadTestIncludes(t, dir)
	if len(incs) != 0 {
		t.Errorf("expected 0 includes after remove, got %d", len(incs))
	}
	if !strings.Contains(buf.String(), "Removed") {
		t.Errorf("expected 'Removed' in output, got: %q", buf.String())
	}
}

func TestCmdIncludeRemove_NotFound(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	err := cmdIncludeTo([]string{"remove", dir, "github.com/example-org/tools"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected not-found error, got: %v", err)
	}
}

func TestCmdIncludeRemove_Ambiguous(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools", "--path", "a"}, &buf); err != nil {
		t.Fatal(err)
	}
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools", "--path", "b"}, &buf); err != nil {
		t.Fatal(err)
	}

	err := cmdIncludeTo([]string{"remove", dir, "github.com/example-org/tools"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "disambiguate") {
		t.Errorf("expected disambiguate error, got: %v", err)
	}
}

// ---- update -------------------------------------------------------

func TestCmdIncludeUpdate_MissingArgs(t *testing.T) {
	var buf bytes.Buffer
	err := cmdIncludeTo([]string{"update"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Errorf("expected usage error, got: %v", err)
	}
}

func TestCmdIncludeUpdate_NoChangeFlags(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	err := cmdIncludeTo([]string{"update", dir, "github.com/example-org/tools"}, &buf)
	if err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Errorf("expected at-least-one error, got: %v", err)
	}
}

func TestCmdIncludeUpdate_Ref(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools", "--ref", "v1"}, &buf); err != nil {
		t.Fatal(err)
	}

	buf.Reset()
	if err := cmdIncludeTo([]string{"update", dir, "github.com/example-org/tools", "--ref", "v2"}, &buf); err != nil {
		t.Fatalf("update: %v", err)
	}

	incs := loadTestIncludes(t, dir)
	if incs[0].Ref != "v2" {
		t.Errorf("expected ref v2, got %q", incs[0].Ref)
	}
	if !strings.Contains(buf.String(), "Updated") {
		t.Errorf("expected 'Updated' in output, got: %q", buf.String())
	}
}

func TestCmdIncludeUpdate_Path(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools", "--path", "old"}, &buf); err != nil {
		t.Fatal(err)
	}
	if err := cmdIncludeTo([]string{"update", dir, "github.com/example-org/tools", "--path", "new"}, &buf); err != nil {
		t.Fatalf("update: %v", err)
	}

	incs := loadTestIncludes(t, dir)
	if incs[0].Path != "new" {
		t.Errorf("expected path=new, got %q", incs[0].Path)
	}
}

func TestCmdIncludeUpdate_FromPath(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools", "--path", "a", "--ref", "v1"}, &buf); err != nil {
		t.Fatal(err)
	}
	if err := cmdIncludeTo([]string{"add", dir, "github.com/example-org/tools", "--path", "b", "--ref", "v1"}, &buf); err != nil {
		t.Fatal(err)
	}
	if err := cmdIncludeTo([]string{"update", dir, "github.com/example-org/tools", "--from-path", "a", "--ref", "v2"}, &buf); err != nil {
		t.Fatalf("update with from-path: %v", err)
	}

	incs := loadTestIncludes(t, dir)
	refByPath := map[string]string{}
	for _, inc := range incs {
		refByPath[inc.Path] = inc.Ref
	}
	if refByPath["a"] != "v2" || refByPath["b"] != "v1" {
		t.Errorf("unexpected includes after from-path update: %+v", incs)
	}
}

// ---- read/write symmetry regression ----------------------------------

// TestLocalInstall_IncludeAddVisibleToLoadByID locks in the schema-3
// contract: after ynh install /path, an include added to the install's
// canonical id must be visible to harness.LoadByID (which is what
// ynh run / info / agent all use). The bug this guards against is the
// v0.3.1 read/write split where edits landed in the source tree but
// reads came from the install copy under HarnessesDir — at this layer
// we go straight through ResolveEditTarget / AddInclude / LoadByID to
// pin the symmetry without touching the network (the CLI add path
// pre-fetches remote includes, which we cover via the e2e test).
func TestLocalInstall_IncludeAddVisibleToLoadByID(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("YNH_HOME", "")

	srcDir := t.TempDir()
	writeIncludeTestHarness(t, srcDir, "demo")

	if err := cmdInstall([]string{srcDir}); err != nil {
		t.Fatalf("cmdInstall: %v", err)
	}

	editDir, _, err := harness.ResolveEditTarget("local/demo")
	if err != nil {
		t.Fatalf("ResolveEditTarget: %v", err)
	}
	includeURL := "https://github.com/example/inc"
	if err := harness.AddInclude(editDir, includeURL, harness.AddOptions{Path: "x"}); err != nil {
		t.Fatalf("AddInclude: %v", err)
	}

	h, err := harness.LoadByID("local/demo")
	if err != nil {
		t.Fatalf("LoadByID: %v", err)
	}
	if len(h.Includes) != 1 {
		t.Fatalf("expected 1 include after add, got %d: %+v", len(h.Includes), h.Includes)
	}
	if h.Includes[0].Git != includeURL {
		t.Errorf("loaded include git = %q, want %q", h.Includes[0].Git, includeURL)
	}
}

// TestLocalInstall_DelegateAddVisibleToLoadByID mirrors the include test
// for the delegate path — both routed through ResolveEditTarget /
// LoadByID and so both must respect the same symmetry.
func TestLocalInstall_DelegateAddVisibleToLoadByID(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("YNH_HOME", "")

	srcDir := t.TempDir()
	writeIncludeTestHarness(t, srcDir, "demo")

	if err := cmdInstall([]string{srcDir}); err != nil {
		t.Fatalf("cmdInstall: %v", err)
	}

	editDir, _, err := harness.ResolveEditTarget("local/demo")
	if err != nil {
		t.Fatalf("ResolveEditTarget: %v", err)
	}
	delegateURL := "https://github.com/example/del"
	if err := harness.AddDelegate(editDir, delegateURL, harness.DelegateAddOptions{Path: "y"}); err != nil {
		t.Fatalf("AddDelegate: %v", err)
	}

	h, err := harness.LoadByID("local/demo")
	if err != nil {
		t.Fatalf("LoadByID: %v", err)
	}
	if len(h.DelegatesTo) != 1 {
		t.Fatalf("expected 1 delegate after add, got %d: %+v", len(h.DelegatesTo), h.DelegatesTo)
	}
	if h.DelegatesTo[0].Git != delegateURL {
		t.Errorf("loaded delegate git = %q, want %q", h.DelegatesTo[0].Git, delegateURL)
	}
}

// ---- splitPick -------------------------------------------------------

func TestSplitPick(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"a,b,c", []string{"a", "b", "c"}},
		{"a, b , c", []string{"a", "b", "c"}},
		{"single", []string{"single"}},
		{"", []string{}},
		{" , , ", []string{}},
	}
	for _, tc := range cases {
		got := splitPick(tc.in)
		if len(got) != len(tc.want) {
			t.Errorf("splitPick(%q) = %v, want %v", tc.in, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("splitPick(%q)[%d] = %q, want %q", tc.in, i, got[i], tc.want[i])
			}
		}
	}
}

func TestCmdIncludeAdd_As(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/acme/tools", "--as", "gh-work"}, &buf); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	incs := loadTestIncludes(t, dir)
	if len(incs) != 1 || incs[0].As != "gh-work" {
		t.Fatalf("includes = %+v, want one with as gh-work", incs)
	}
	if !strings.Contains(buf.String(), `as "gh-work"`) {
		t.Errorf("output = %q, want the alias named", buf.String())
	}
}

func TestCmdIncludeAdd_AsRejected(t *testing.T) {
	for name, args := range map[string][]string{
		"colon":    {"--as", "a:b"},
		"bad name": {"--as", "-x"},
		"no value": {"--as"},
		"space":    {"--as", "has space"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeIncludeTestHarness(t, dir, "h")
			var buf bytes.Buffer
			err := cmdIncludeTo(append([]string{"add", dir, "github.com/acme/tools"}, args...), &buf)
			if err == nil {
				t.Fatal("expected an error")
			}
			if incs := loadTestIncludes(t, dir); len(incs) != 0 {
				t.Errorf("nothing should be written, got %+v", incs)
			}
		})
	}
}

func TestCmdIncludeAdd_Hooks(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/acme/tools", "--hooks"}, &buf); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	incs := loadTestIncludes(t, dir)
	if len(incs) != 1 || incs[0].Hooks == nil || !*incs[0].Hooks {
		t.Fatalf("includes = %+v, want one with hooks true", incs)
	}
	if !strings.Contains(buf.String(), "hooks active") {
		t.Errorf("output = %q, want the consent named", buf.String())
	}
}

func TestCmdIncludeAdd_HooksDefaultsOff(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")
	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, "github.com/acme/tools"}, &buf); err != nil {
		t.Fatal(err)
	}
	if incs := loadTestIncludes(t, dir); len(incs) != 1 || incs[0].Hooks != nil {
		t.Fatalf("includes = %+v, want hooks unset", incs)
	}
	data, err := os.ReadFile(filepath.Join(dir, plugin.PluginDir, plugin.PluginFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"hooks"`) {
		t.Errorf("manifest should not mention hooks when off:\n%s", data)
	}
}

// ---- local paths -----------------------------------------------

func mkIncludeSource(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "skills", "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skills", "s", "SKILL.md"), []byte("---\nname: s\ndescription: d\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLooksLikeLocalPath(t *testing.T) {
	harnessDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(harnessDir, "vendored", "up"), 0o755); err != nil {
		t.Fatal(err)
	}
	for arg, want := range map[string]bool{
		"/abs/path":                     true,
		"./x":                           true,
		"../x":                          true,
		"~/x":                           true,
		".":                             true,
		"vendored/up":                   true, // exists under the harness
		"github.com/eyelock/assistants": false,
		"https://github.com/eyelock/a":  false,
		"git@github.com:eyelock/a.git":  false,
		"file:///tmp/repo":              false,
		"not/a/dir/anywhere":            false,
	} {
		if got := looksLikeLocalPath(arg, harnessDir); got != want {
			t.Errorf("looksLikeLocalPath(%q) = %v, want %v", arg, got, want)
		}
	}
}

// A path is recorded as a local include, so --as and the rest apply to it and
// nothing tries to clone it.
func TestCmdIncludeAdd_LocalPathWritesLocal(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")
	mkIncludeSource(t, filepath.Join(dir, "vendored", "up"))

	var buf bytes.Buffer
	if err := cmdIncludeTo([]string{"add", dir, filepath.Join(dir, "vendored", "up"), "--as", "up", "--pick", "skills/s"}, &buf); err != nil {
		t.Fatal(err)
	}
	incs := loadTestIncludes(t, dir)
	if len(incs) != 1 || incs[0].Local != "vendored/up" || incs[0].Git != "" || incs[0].As != "up" {
		t.Fatalf("includes = %+v, want one local vendored/up as up", incs)
	}

	// Remove and update find it by the path as typed.
	if err := cmdIncludeTo([]string{"update", dir, filepath.Join(dir, "vendored", "up"), "--pick", "skills/s"}, &buf); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := cmdIncludeTo([]string{"remove", dir, "vendored/up"}, &buf); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if incs := loadTestIncludes(t, dir); len(incs) != 0 {
		t.Errorf("not removed: %+v", incs)
	}
}

// Outside the harness the path is recorded absolute, for the allow-list.
func TestCmdIncludeAdd_LocalPathOutsideHarnessIsAbsolute(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")
	other := t.TempDir()
	mkIncludeSource(t, other)

	if err := cmdIncludeTo([]string{"add", dir, other}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	// As typed, not symlink-resolved, so the same spelling finds it again.
	if incs := loadTestIncludes(t, dir); len(incs) != 1 || incs[0].Local != other {
		t.Errorf("includes = %+v, want local %q", incs, other)
	}
	if err := cmdIncludeTo([]string{"add", dir, other, "--as", "o", "--replace"}, &bytes.Buffer{}); err != nil {
		t.Fatalf("--replace did not find the include by its typed path: %v", err)
	}
	if incs := loadTestIncludes(t, dir); len(incs) != 1 || incs[0].As != "o" {
		t.Errorf("after --replace: %+v", incs)
	}
}

func TestCmdIncludeAdd_LocalPathErrors(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")
	if err := cmdIncludeTo([]string{"add", dir, "./nope"}, &bytes.Buffer{}); err == nil {
		t.Error("a path that is not a directory must be refused")
	}
	mkIncludeSource(t, filepath.Join(dir, "up"))
	err := cmdIncludeTo([]string{"add", dir, filepath.Join(dir, "up"), "--ref", "v1"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--ref") {
		t.Errorf("--ref on a local include: %v", err)
	}
	if incs := loadTestIncludes(t, dir); len(incs) != 0 {
		t.Errorf("a refused add wrote %+v", incs)
	}
}

// ---- URL scheme (ynh #1179) ----------------------------------------

func TestCmdIncludeAdd_RefusesUnacceptedSchemes(t *testing.T) {
	dir := t.TempDir()
	writeIncludeTestHarness(t, dir, "h")

	for _, src := range []string{
		"http://example.com/org/repo.git",
		"HTTP://example.com/org/repo.git",
		"git://example.com/org/repo.git",
		"ftp://example.com/org/repo.git",
	} {
		var buf bytes.Buffer
		err := cmdIncludeTo([]string{"add", dir, src}, &buf)
		if err == nil || !strings.Contains(err.Error(), "not accepted") ||
			!strings.Contains(err.Error(), "https://") || !strings.Contains(err.Error(), "git@host:owner/repo.git") || !strings.Contains(err.Error(), "ssh://") {
			t.Errorf("%q: expected refusal naming the accepted forms, got: %v", src, err)
		}
	}
	if incs := loadTestIncludes(t, dir); len(incs) != 0 {
		t.Errorf("expected no includes written, got %+v", incs)
	}
}

func TestCmdIncludeAdd_AcceptsHTTPSAndSSHForms(t *testing.T) {
	for _, src := range []string{
		"https://example.com/org/repo.git",
		"HTTPS://example.com/org/repo.git",
		"git@example.com:org/repo.git",
		"ssh://git@example.com/org/repo.git",
		"example.com/org/repo",
	} {
		dir := t.TempDir()
		writeIncludeTestHarness(t, dir, "h")
		var buf bytes.Buffer
		if err := cmdIncludeTo([]string{"add", dir, src}, &buf); err != nil {
			t.Errorf("%q: expected accepted, got: %v", src, err)
			continue
		}
		if incs := loadTestIncludes(t, dir); len(incs) != 1 {
			t.Errorf("%q: expected 1 include, got %+v", src, incs)
		}
	}
}
