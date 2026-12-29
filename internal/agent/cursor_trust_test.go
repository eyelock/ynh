package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// stubCursorTrust answers ynh's trust question with refuse's verdict and
// returns the folders asked about.
func stubCursorTrust(t *testing.T, refuse func(folder string) error) *[]string {
	t.Helper()
	asked := &[]string{}
	old := checkCursorTrust
	t.Cleanup(func() { checkCursorTrust = old })
	checkCursorTrust = func(folder string) error {
		*asked = append(*asked, folder)
		return refuse(folder)
	}
	return asked
}

func trustEveryFolder(string) error { return nil }

// ynh never answers Cursor's Workspace Trust question for the person, at any
// level and on any turn.
func TestBuildCursorArgs_NeverPassesTrust(t *testing.T) {
	for _, opts := range []StartOptions{
		{},
		{AutoApprove: AutoApproveAll, TrustedHarness: true, WorktreeDir: "/w", Workspace: []string{"/x"}},
	} {
		for _, first := range []bool{true, false} {
			if args := buildCursorArgs(opts, "chat", first, "msg"); slices.Contains(args, "--trust") {
				t.Errorf("args = %q, want no --trust", args)
			}
		}
	}
}

// A worker does not start unless Cursor trusts the work folder and every
// workspace folder, with or without --force.
func TestCursorBackend_StartRefusesAnUntrustedFolder(t *testing.T) {
	work, added := t.TempDir(), t.TempDir()
	refusal := errors.New("not trusted")
	for _, level := range []string{"", AutoApproveAll} {
		for name, untrusted := range map[string]string{"work folder": work, "workspace folder": added} {
			t.Run(name+"/"+level, func(t *testing.T) {
				onlyStubOnPath(t, "agent", "exit 0\n")
				stubCursorTrust(t, func(folder string) error {
					if folder == untrusted {
						return refusal
					}
					return nil
				})
				sess, err := (&CursorBackend{}).Start(context.Background(),
					StartOptions{WorktreeDir: work, Workspace: []string{added}, AutoApprove: level})
				if !errors.Is(err, refusal) || sess != nil {
					t.Errorf("Start = %v, %v, want the refusal and no session", sess, err)
				}
			})
		}
	}
}

// The folder asked about is the one Cursor is given, also when --worktree was
// relative: cursor-agent runs inside it and would read the path again.
func TestCursorBackend_StartAsksAboutTheFolderCursorOpens(t *testing.T) {
	parent := t.TempDir()
	if err := os.Mkdir(filepath.Join(parent, "wt"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parent)
	want, err := filepath.Abs("wt")
	if err != nil {
		t.Fatal(err)
	}
	onlyStubOnPath(t, "agent", "exit 0\n")
	asked := stubCursorTrust(t, trustEveryFolder)
	sess, err := (&CursorBackend{}).Start(context.Background(), StartOptions{WorktreeDir: "wt"})
	if err != nil {
		t.Fatal(err)
	}
	args := buildCursorArgs(sess.(*cursorSession).opts, "chat", true, "msg")
	if i := slices.Index(args, "--workspace"); i < 0 || args[i+1] != want {
		t.Errorf("args = %q, want --workspace %s", args, want)
	}
	if !slices.Equal(*asked, []string{want}) {
		t.Errorf("asked about %q, want %q", *asked, want)
	}
}
