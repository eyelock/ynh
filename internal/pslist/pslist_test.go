package pslist

import (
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
