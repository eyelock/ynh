package main

import (
	"os"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/delegation/delegationtest"
	"github.com/eyelock/ynh/internal/presence"
	"github.com/eyelock/ynh/internal/pslist"
)

// Two live sessions (s2 sorts as the newer: sessions that start together order by id) of one harness in one folder: the record names which of
// them started the delegate, and the newest-session guess applies only to a
// record that names none.
func TestOwnerSessionUsesTheRecordedOwner(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("YNH_TEST_SUPERVISE", "1")
	cwd, _ := os.Getwd()
	for _, id := range []string{"s1", "s2"} {
		s, err := presence.Start(presence.Record{SessionID: id, Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive, Cwd: cwd})
		if err != nil {
			t.Fatal(err)
		}
		defer s.End()
	}
	t.Cleanup(func() { delegationtest.StopAll(t) })
	start := func(owner string) string {
		rec, _, err := delegation.Start(delegation.StartOptions{Parent: "local/seat", Delegate: "local/reviewer", Task: "sleep 30", Folder: cwd, OwnerSession: owner, Supervisor: []string{os.Args[0]}})
		if err != nil {
			t.Fatal(err)
		}
		return delegation.RecordPath("local/seat", cwd, rec.Handle)
	}
	if got := ownerSession(start("s1")); got != "s1" {
		t.Errorf("recorded owner: got %q, want s1", got)
	}
	// A record from before the owner was recorded falls back to the newest session.
	if got := ownerSession(start("")); got != "s2" {
		t.Errorf("old record: got %q, want s2", got)
	}
}

// The open question of a delegate goes to the session its record names, not to
// the newest session of the harness.
func TestPsQuestionGoesToTheRecordedOwner(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	t.Setenv("YNH_TEST_SUPERVISE", "1")
	cwd, _ := os.Getwd()
	for _, id := range []string{"s1", "s2"} {
		s, err := presence.Start(presence.Record{SessionID: id, Harness: "seat", Vendor: "claude", Mode: presence.ModeInteractive, Cwd: cwd})
		if err != nil {
			t.Fatal(err)
		}
		defer s.End()
	}
	t.Cleanup(func() { delegationtest.StopAll(t) })
	rec, _, err := delegation.Start(delegation.StartOptions{Parent: "local/seat", Delegate: "local/reviewer", Task: "sleep 30", Folder: cwd, OwnerSession: "s1", Supervisor: []string{os.Args[0]}})
	if err != nil {
		t.Fatal(err)
	}
	path := delegation.RecordPath("local/seat", cwd, rec.Handle)
	if _, err := delegation.Update(path, func(r *delegation.Record) {
		r.Questions = []delegation.Question{{ID: "q1", Text: "which?", AskedAt: time.Now().UTC()}}
	}); err != nil {
		t.Fatal(err)
	}
	res, err := pslist.List(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range res.Sessions {
		n := len(s.OpenQuestions)
		if (s.SessionID == "s1" && n != 1) || (s.SessionID == "s2" && n != 0) {
			t.Errorf("%s has %d questions", s.SessionID, n)
		}
	}
}
