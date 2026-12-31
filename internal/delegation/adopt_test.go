package delegation

import (
	"os"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/presence"
)

// startSession records a live session whose wrapper is this test process.
func startSession(t *testing.T, r presence.Record) *presence.Session {
	t.Helper()
	r.Harness, r.Vendor = "seat", "claude"
	s, err := presence.Start(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.End)
	return s
}

func openRecord(t *testing.T, handle, owner string, pgid int) (string, *Record) {
	t.Helper()
	path := RecordPath("local/seat", "/w", handle)
	r := &Record{Handle: handle, Parent: "local/seat", Folder: "/w", OwnerSession: owner, Pgid: pgid}
	if err := create(path, r); err != nil {
		t.Fatal(err)
	}
	return path, r
}

func entry(t *testing.T, id string) presence.Entry {
	t.Helper()
	e, err := presence.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestAdoptTakesADelegateWhoseOwnerIsGone(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	startSession(t, presence.Record{SessionID: "new", Mode: presence.ModeInteractive})
	// Not startSession: the test ends it itself.
	del, err := presence.Start(presence.Record{SessionID: "del", Harness: "seat", Mode: presence.ModeDelegate, OwnerSession: "gone"})
	if err != nil {
		t.Fatal(err)
	}
	path, rec := openRecord(t, "dlg-0000000000000001", "gone", os.Getpid())
	if got := entry(t, "del").Status; got != presence.StatusOrphaned {
		t.Fatalf("before: %s", got)
	}

	recs := []*Record{rec}
	Adopt(recs, "new")

	stored, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if recs[0].OwnerSession != "new" || stored.OwnerSession != "new" {
		t.Errorf("owner = %q, stored %q", recs[0].OwnerSession, stored.OwnerSession)
	}
	if e := entry(t, "del"); e.Status != presence.StatusLive || e.OwnerSession != "new" {
		t.Errorf("after: %s owned by %q", e.Status, e.OwnerSession)
	}
	// The delegate's own wrapper rewrites its record with the first owner, at
	// each heartbeat and when it ends.
	del.SetVendorPID(os.Getpid())
	if got := entry(t, "del").OwnerSession; got != "new" {
		t.Errorf("after the delegate rewrote its record: %q", got)
	}
	del.End()
	if got := entry(t, "del").OwnerSession; got != "new" {
		t.Errorf("after it ended: %q", got)
	}
}

func TestAdoptLeavesALiveOwnersDelegate(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	startSession(t, presence.Record{SessionID: "first", Mode: presence.ModeInteractive})
	startSession(t, presence.Record{SessionID: "second", Mode: presence.ModeInteractive})
	startSession(t, presence.Record{SessionID: "del", Mode: presence.ModeDelegate, OwnerSession: "first"})
	path, rec := openRecord(t, "dlg-0000000000000002", "first", os.Getpid())

	Adopt([]*Record{rec}, "second")

	if stored, _ := Load(path); stored.OwnerSession != "first" {
		t.Errorf("owner = %q", stored.OwnerSession)
	}
	if got := entry(t, "del").OwnerSession; got != "first" {
		t.Errorf("delegate session's owner = %q", got)
	}
}

func TestAdoptNeedsALiveSession(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	path, rec := openRecord(t, "dlg-0000000000000003", "gone", 0)

	Adopt([]*Record{rec}, "unrecorded")

	if stored, _ := Load(path); stored.OwnerSession != "gone" {
		t.Errorf("owner = %q", stored.OwnerSession)
	}
}

func TestLiveLimitRefusalCountsOrphans(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	startSession(t, presence.Record{SessionID: "seat", Mode: presence.ModeInteractive})
	startSession(t, presence.Record{SessionID: "del", Mode: presence.ModeDelegate, OwnerSession: "gone"})

	_, err := Guard("local/seat", "local/reviewer", nil, func(k string) string {
		if k == MaxLiveEnv {
			return "2"
		}
		return ""
	})

	if err == nil || !strings.Contains(err.Error(), "2 sessions are already live under this YNH_HOME, 1 of them orphaned") || !strings.Contains(err.Error(), "ynh reap") {
		t.Errorf("refusal = %v", err)
	}
}
