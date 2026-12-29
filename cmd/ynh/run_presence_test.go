//go:build unix

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/presence"
)

// A run is listed by `ynh ps` while its vendor session runs, and marked ended
// once it exits.
func TestRunRecordsPresenceForTheLifeOfTheSession(t *testing.T) {
	isolateRun(t)
	work := t.TempDir()
	harnessDir := filepath.Join(work, "h")
	writeSkillHarness(t, harnessDir, "h")
	t.Chdir(work)

	var during []presence.Entry
	stubLaunch(t, func(string, runArgs) error {
		var err error
		during, err = presence.List(false)
		return err
	})
	if err := cmdRun([]string{harnessDir, "-v", "claude"}); err != nil {
		t.Fatal(err)
	}
	if len(during) != 1 || during[0].Status != presence.StatusLive || during[0].Vendor != "claude" || during[0].Mode != presence.ModeInteractive {
		t.Fatalf("during the run: %+v", during)
	}
	if live, _ := presence.List(false); len(live) != 0 {
		t.Errorf("a finished run is still listed: %+v", live)
	}
	all, _ := presence.List(true)
	if len(all) != 1 || all[0].Status != presence.StatusEnded {
		t.Errorf("history: %+v", all)
	}
}

// Every run's YNH_SESSION_ID is its own presence id, never the id of the run
// that started it: interactive, one-shot, a delegate's run (a delegation
// record naming the harness) and the vendors that were never inbox-wired
// (OpenCode, Cursor) started from another run's shell (ynh #1222).
func TestRunSetsItsOwnSessionID(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		delegate bool
	}{
		{"claude interactive", []string{"-v", "claude"}, false},
		{"claude one-shot", []string{"-v", "claude", "--trust", "--", "do a thing"}, false},
		{"claude delegate", []string{"-v", "claude"}, true},
		{"opencode", []string{"-v", "opencode"}, false},
		{"opencode one-shot", []string{"-v", "opencode", "--trust", "--", "do a thing"}, false},
		{"cursor", []string{"-v", "cursor"}, false},
		{"cursor one-shot", []string{"-v", "cursor", "--trust", "--", "do a thing"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateRun(t)
			work := t.TempDir()
			harnessDir := filepath.Join(work, "h")
			writeSkillHarness(t, harnessDir, "h")
			t.Chdir(work)
			t.Setenv(inboxSessionEnv, "outer-session")
			t.Setenv(delegationRecordEnv, "")
			if tc.delegate {
				rec := filepath.Join(work, "dlg-1.json")
				body := `{"handle":"dlg-1","parent":"local/p","delegate":"` + inlineRunDirName(harnessDir) + `","folder":"` + work + `"}`
				if err := os.WriteFile(rec, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
				t.Setenv(delegationRecordEnv, rec)
			}

			var env string
			var during []presence.Entry
			stubCursorTrust(t, nil)
			stubLaunch(t, func(string, runArgs) error {
				env = os.Getenv(inboxSessionEnv)
				var err error
				during, err = presence.List(false)
				return err
			})
			if err := cmdRun(append([]string{harnessDir}, tc.args...)); err != nil {
				t.Fatal(err)
			}
			if env == "" || env == "outer-session" {
				t.Fatalf("YNH_SESSION_ID = %q, want this run's own id", env)
			}
			if len(during) != 1 || during[0].SessionID != env {
				t.Errorf("ynh ps lists %+v, want the run's id %q", during, env)
			}
			if tc.delegate && during[0].Mode == presence.ModeInteractive {
				t.Errorf("a delegate run was recorded as interactive: %+v", during[0])
			}
		})
	}
}

// inlineRunDirName is the run directory name `ynh run <dir>` gives a harness
// with no canonical id, which a delegation record names to make it a
// delegate's own run.
func inlineRunDirName(harnessDir string) string {
	return "_inline-" + fmt.Sprintf("%x", hashString(harnessDir))[:8]
}
