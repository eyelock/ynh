package pslist

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/presence"
)

func parentWith(eps ...presence.Endpoint) Result {
	return Result{Sessions: []Session{{Entry: presence.Entry{Record: presence.Record{
		SessionID: "p1", Harness: "local/seat", Mode: presence.ModeInteractive, Cwd: "/w", Endpoints: eps,
	}, Status: presence.StatusLive}}}}
}

var reviewer = presence.Endpoint{Name: "reviewer", Delegate: "local/reviewer", Card: "http://x"}

func yes(string, string) bool { return true }

// An endpoint that answers with no task running shows as idle, not live.
func TestMergeEndpointOnlyDelegateIsIdleWithNoTask(t *testing.T) {
	res := parentWith(reviewer)
	merge(&res, yes, nil)
	if len(res.Sessions) != 2 {
		t.Fatalf("sessions = %+v", res.Sessions)
	}
	d := res.Sessions[1]
	if d.Status != StatusIdle || d.State != presence.StateIdle || d.Source != SourceEndpoint {
		t.Errorf("delegate = status %q state %q source %q, want idle", d.Status, d.State, d.Source)
	}
}

// A task of it still running in the session's folder makes it live and busy;
// a finished one, or one elsewhere, does not.
func TestMergeEndpointOnlyDelegateIsLiveWhileATaskRuns(t *testing.T) {
	cases := []struct {
		name string
		rec  delegation.Record
		want string
	}{
		{"running", delegation.Record{Parent: "local/seat", Delegate: "local/reviewer", Folder: "/w", Status: delegation.StatusRunning}, presence.StatusLive},
		{"finished", delegation.Record{Parent: "local/seat", Delegate: "local/reviewer", Folder: "/w", Status: delegation.StatusSucceeded}, StatusIdle},
		{"other folder", delegation.Record{Parent: "local/seat", Delegate: "local/reviewer", Folder: "/elsewhere", Status: delegation.StatusRunning}, StatusIdle},
		{"other delegate", delegation.Record{Parent: "local/seat", Delegate: "local/builder", Folder: "/w", Status: delegation.StatusRunning}, StatusIdle},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := parentWith(reviewer)
			rec := c.rec
			merge(&res, yes, []*delegation.Record{&rec})
			if got := res.Sessions[1].Status; got != c.want {
				t.Errorf("status = %q, want %q", got, c.want)
			}
		})
	}
}

// An endpoint that does not answer adds nothing.
func TestMergeSilentEndpointAddsNothing(t *testing.T) {
	res := parentWith(reviewer)
	merge(&res, func(string, string) bool { return false }, nil)
	if len(res.Sessions) != 1 {
		t.Errorf("sessions = %+v", res.Sessions)
	}
}

// A live interactive session that took a queued task shows that task's bead;
// a final task, a task of another session, and a session with its own bead do not.
func TestLiveSessionShowsTheBeadOfTheQueuedTaskItTook(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	for _, id := range []string{"eno-1", "eno-2"} {
		s, err := presence.Start(presence.Record{SessionID: id, Harness: "local--eno", Vendor: "claude", Cwd: "/w", Mode: presence.ModeInteractive, AcceptsTasks: true})
		if err != nil {
			t.Fatal(err)
		}
		defer s.End()
	}
	write := func(handle, status, route, session, bead string) {
		path := delegation.RecordPath("local/parent", "/w", handle)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf(`{"handle":%q,"parent":"local/parent","delegate":"local/eno","folder":"/w","status":%q,"route":%q,"session":%q,"bead":%q}`, handle, status, route, session, bead)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("dlg-a", "running", "live", "eno-1", "ynw-42")
	write("dlg-b", "succeeded", "live", "eno-2", "ynw-done")
	res, err := List(false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range res.Sessions {
		got[s.SessionID] = s.Bead
	}
	if got["eno-1"] != "ynw-42" {
		t.Errorf("eno-1 bead = %q, want ynw-42", got["eno-1"])
	}
	if got["eno-2"] != "" {
		t.Errorf("eno-2 bead = %q, want none (its task is final)", got["eno-2"])
	}
}

func TestHarnessMatchesFolderSafe(t *testing.T) {
	cases := []struct {
		recorded, parent string
		want             bool
	}{
		{"local--marr", "local/marr", true},
		{"local/marr", "local--marr", true},
		{"marr", "local/marr", true},
		{"local--marr", "local/other", false},
		{"", "local/marr", false},
	}
	for _, c := range cases {
		if got := HarnessMatches(c.recorded, c.parent); got != c.want {
			t.Errorf("HarnessMatches(%q, %q) = %v, want %v", c.recorded, c.parent, got, c.want)
		}
	}
}

// Two sessions of one harness in one folder: an endpoint's running task counts
// as the one the record names, never the other session's.
func TestRunningUsesTheRecordedOwner(t *testing.T) {
	mk := func(owner string) []*delegation.Record {
		return []*delegation.Record{{Parent: "local/seat", Delegate: "local/reviewer", Folder: "/w", OwnerSession: owner, Status: delegation.StatusRunning}}
	}
	p1 := Session{Entry: presence.Entry{Record: presence.Record{SessionID: "p1", Harness: "local/seat", Cwd: "/w"}}}
	p2 := Session{Entry: presence.Entry{Record: presence.Record{SessionID: "p2", Harness: "local/seat", Cwd: "/w"}}}
	if !running(mk("p1"), p1, reviewer) || running(mk("p1"), p2, reviewer) {
		t.Error("a record naming p1 must count for p1 only")
	}
	if !running(mk(""), p1, reviewer) || !running(mk(""), p2, reviewer) {
		t.Error("an old record, naming no owner, falls back to folder and harness")
	}
}
