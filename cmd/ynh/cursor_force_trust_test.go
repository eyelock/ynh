package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/vendor"
)

// stubCursorTrust answers ynh's trust question with answer and returns the
// folders it was asked about.
func stubCursorTrust(t *testing.T, answer error) *[]string {
	t.Helper()
	asked := &[]string{}
	old := checkCursorTrustFn
	t.Cleanup(func() { checkCursorTrustFn = old })
	checkCursorTrustFn = func(folder string) error {
		*asked = append(*asked, folder)
		return answer
	}
	return asked
}

// Every Cursor launch that is passed --force asks about the folder first, and a
// refusal starts nothing. An interactive launch is not passed it and is not
// asked about.
func TestCursorForceNeedsTrust(t *testing.T) {
	refusal := errors.New("not trusted")
	for _, tc := range []struct {
		name  string
		flags []string
		asks  bool
	}{
		{"one-shot", []string{"--", "hi"}, true},
		{"one-shot resume", []string{"--resume=abc", "--", "hi"}, true},
		{"resume with a focus", []string{"--resume=abc", "--focus", "f"}, true},
		{"interactive", nil, false},
		{"interactive with a prompt", []string{"--interactive", "--", "hi"}, false},
		{"interactive resume", []string{"--resume=abc"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateRun(t)
			project := t.TempDir()
			t.Chdir(project)
			dir := filepath.Join(t.TempDir(), "h")
			writeSkillHarness(t, dir, "h")
			manifest := `{"name":"h","version":"0.1.0","focuses":{"f":{"prompt":"go"}}}`
			if err := os.WriteFile(filepath.Join(dir, ".agents/harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			asked := stubCursorTrust(t, refusal)
			launched := false
			old := launchSessionFn
			t.Cleanup(func() { launchSessionFn = old })
			launchSessionFn = func(_ vendor.Adapter, _, _ string, _ runArgs, _, _ string, args []string, _ io.Writer) error {
				launched = true
				if slices.Contains(args, "--force") {
					t.Errorf("--force passed with no trust question: %q", args)
				}
				return nil
			}

			err := cmdRun(append([]string{dir, "-v", "cursor", "--trust"}, tc.flags...))

			if tc.asks {
				if !errors.Is(err, refusal) || launched {
					t.Fatalf("err = %v, launched = %v; want the refusal and no launch", err, launched)
				}
				if len(*asked) != 1 || mustEval(t, (*asked)[0]) != mustEval(t, project) {
					t.Errorf("asked about %q, want the project", *asked)
				}
				return
			}
			if err != nil || !launched || len(*asked) != 0 {
				t.Fatalf("err = %v, launched = %v, asked = %q; want a launch with no question", err, launched, *asked)
			}
		})
	}
}

func TestCursorWorkFolder(t *testing.T) {
	cwd := filepath.FromSlash("/work/p")
	other := filepath.FromSlash("/work/other")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, cwd},
		{[]string{"--force"}, cwd},
		{[]string{"--workspace", other}, other},
		{[]string{"--workspace=" + other}, other},
		{[]string{"--workspace", "../other"}, other},
		{[]string{"--workspace", "a", "--workspace", other}, other},
		{[]string{"--workspace"}, cwd},
	} {
		if got := cursorWorkFolder(cwd, tc.args); got != tc.want {
			t.Errorf("cursorWorkFolder(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestCursorRoots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cwd := filepath.FromSlash("/work/p")
	a := filepath.FromSlash("/work/a")
	b := filepath.FromSlash("/work/b")
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{nil, []string{cwd}},
		{[]string{"--add-dir", a}, []string{cwd, a}},
		{[]string{"--add-dir=" + a}, []string{cwd, a}},
		{[]string{"--add-dir", a, "--add-dir=" + b, "--add-dir", a}, []string{cwd, a, b}},
		{[]string{"--add-dir", "../a"}, []string{cwd, a}},
		{[]string{"--workspace", b, "--add-dir", "../a"}, []string{b, a}},
		{[]string{"--add-dir= " + a + " "}, []string{cwd, a}},
		{[]string{"--add-dir=~/x"}, []string{cwd, filepath.Join(home, "x")}},
		{[]string{"--add-dir", "~"}, []string{cwd, home}},
		{[]string{"--add-dir="}, []string{cwd}},
		{[]string{"--add-dir"}, []string{cwd}},
	} {
		if got := cursorRoots(cwd, tc.args); !slices.Equal(got, tc.want) {
			t.Errorf("cursorRoots(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

// One untrusted added root refuses the run, though the project is trusted.
func TestCursorForceNeedsTrustOfAddedRoots(t *testing.T) {
	for _, joined := range []bool{false, true} {
		t.Run(fmt.Sprintf("joined=%v", joined), func(t *testing.T) {
			isolateRun(t)
			project := t.TempDir()
			t.Chdir(project)
			added := t.TempDir()
			dir := filepath.Join(t.TempDir(), "h")
			writeSkillHarness(t, dir, "h")
			refusal := errors.New("not trusted")
			old := checkCursorTrustFn
			t.Cleanup(func() { checkCursorTrustFn = old })
			checkCursorTrustFn = func(folder string) error {
				if folder == added {
					return refusal
				}
				return nil
			}
			launched := false
			oldLaunch := launchSessionFn
			t.Cleanup(func() { launchSessionFn = oldLaunch })
			launchSessionFn = func(vendor.Adapter, string, string, runArgs, string, string, []string, io.Writer) error {
				launched = true
				return nil
			}
			args := []string{dir, "-v", "cursor", "--trust", "--add-dir", added}
			if joined {
				args = []string{dir, "-v", "cursor", "--trust", "--add-dir=" + added}
			}

			err := cmdRun(append(args, "--", "hi"))

			if !errors.Is(err, refusal) || launched {
				t.Fatalf("err = %v, launched = %v; want the refusal and no launch", err, launched)
			}
		})
	}
}

// A saved workspace's name opens other folders than the path ynh would ask
// about, so a one-shot run refuses it though that path is trusted.
func TestCursorForceRefusesSavedWorkspaceName(t *testing.T) {
	for _, joined := range []bool{false, true} {
		t.Run(fmt.Sprintf("joined=%v", joined), func(t *testing.T) {
			isolateRun(t)
			home := t.TempDir()
			t.Setenv("HOME", home)
			if err := os.MkdirAll(filepath.Join(home, ".cursor"), 0o755); err != nil {
				t.Fatal(err)
			}
			saved := fmt.Sprintf(`{"team":{"directories":[%q]}}`, t.TempDir())
			if err := os.WriteFile(filepath.Join(home, ".cursor", "cli-workspaces.json"), []byte(saved), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(t.TempDir())
			dir := filepath.Join(t.TempDir(), "h")
			writeSkillHarness(t, dir, "h")
			stubCursorTrust(t, nil)
			launched := false
			old := launchSessionFn
			t.Cleanup(func() { launchSessionFn = old })
			launchSessionFn = func(vendor.Adapter, string, string, runArgs, string, string, []string, io.Writer) error {
				launched = true
				return nil
			}
			args := []string{dir, "-v", "cursor", "--trust", "--workspace", "team"}
			if joined {
				args = []string{dir, "-v", "cursor", "--trust", "--workspace=team"}
			}

			err := cmdRun(append(args, "--", "hi"))

			if err == nil || !strings.Contains(err.Error(), "saved Cursor workspace") || launched {
				t.Fatalf("err = %v, launched = %v; want the refusal and no launch", err, launched)
			}
		})
	}
}

// A workspace folder ynh grants is passed as --add-dir, so it is asked about.
func TestCursorForceNeedsTrustOfGrantedFolders(t *testing.T) {
	isolateRun(t)
	root := mustEval(t, t.TempDir())
	project := filepath.Join(root, "p")
	granted := filepath.Join(root, "g")
	for _, d := range []string{project, granted} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(project)
	t.Setenv("YNH_WORKSPACE_ROOTS", root)
	dir := filepath.Join(t.TempDir(), "h")
	writeSkillHarness(t, dir, "h")
	manifest := fmt.Sprintf(`{"name":"h","version":"0.1.0","workspace":[%q]}`, granted)
	if err := os.WriteFile(filepath.Join(dir, ".agents/harness", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	refusal := errors.New("not trusted")
	var asked []string
	old := checkCursorTrustFn
	t.Cleanup(func() { checkCursorTrustFn = old })
	checkCursorTrustFn = func(folder string) error {
		asked = append(asked, folder)
		if folder == granted {
			return refusal
		}
		return nil
	}
	launched := false
	oldLaunch := launchSessionFn
	t.Cleanup(func() { launchSessionFn = oldLaunch })
	launchSessionFn = func(vendor.Adapter, string, string, runArgs, string, string, []string, io.Writer) error {
		launched = true
		return nil
	}

	err := cmdRun([]string{dir, "-v", "cursor", "--trust", "--", "hi"})

	if !errors.Is(err, refusal) || launched {
		t.Fatalf("err = %v, launched = %v, asked = %q; want the refusal and no launch", err, launched, asked)
	}
}
