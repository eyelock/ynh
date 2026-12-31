package delegatemcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyelock/ynh/internal/delegation"
)

// A parent with hundreds of finished delegations lists every unfinished one and
// a page of the finished, without their output (ynh #1532).
func TestListStaysSmallOnALongLivedParent(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(log, []byte(strings.Repeat("log line\n", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rec := func(i int, status delegation.Status, ended time.Duration) *delegation.Record {
		return &delegation.Record{Handle: fmt.Sprintf("dlg-%d", i), Delegate: "local/reviewer", Status: status, CreatedAt: start.Add(time.Duration(i) * time.Minute),
			History: []delegation.Change{{Status: status, At: start.Add(ended)}}, Result: strings.Repeat("x", 3000), Log: log}
	}
	// The oldest delegation is still running; the second oldest finished last.
	recs := []*delegation.Record{rec(0, delegation.StatusRunning, 0), rec(1, delegation.StatusFailed, 1000*time.Hour)}
	recs[1].Reason, recs[1].ResetsAt = delegation.ReasonUsageLimit, "2026-01-02T00:00:00Z"
	for i := 2; i < 300; i++ {
		recs = append(recs, rec(i, delegation.StatusSucceeded, time.Duration(i)*time.Hour))
	}
	recs = append(recs, rec(300, delegation.StatusQueued, 0))
	s := New(Config{})

	ids := func(l ListResult) []string {
		var out []string
		for _, r := range l.Delegations {
			out = append(out, r.TaskID)
		}
		return out
	}
	l := s.list(recs, defaultListLimit, 0)
	got := ids(l)
	if len(got) != defaultListLimit+2 || got[0] != "dlg-0" || got[1] != "dlg-1" || got[2] != "dlg-281" || got[len(got)-1] != "dlg-300" {
		t.Errorf("ids = %v", got)
	}
	if l.FinishedTotal != 299 || l.FinishedOmitted != 279 {
		t.Errorf("total %d, omitted %d", l.FinishedTotal, l.FinishedOmitted)
	}
	b, _ := json.Marshal(toolResult(l, false))
	if len(b) > 40_000 || strings.Contains(string(b), "xxx") || strings.Contains(string(b), "log line") {
		t.Errorf("reply is %d bytes: %.600s", len(b), b)
	}
	if f := l.Delegations[1]; !strings.Contains(f.Message, "delegate_result") || !strings.Contains(f.Message, "reason: usage_limit") {
		t.Errorf("failed = %+v", f)
	}

	if got := ids(s.list(recs, 2, 1)); strings.Join(got, " ") != "dlg-0 dlg-298 dlg-299 dlg-300" {
		t.Errorf("offset page = %v", got)
	}
	if got := ids(s.list(recs, 20, 1000)); strings.Join(got, " ") != "dlg-0 dlg-300" {
		t.Errorf("past the end = %v", got)
	}
}
