package delegatemcp

import (
	"slices"
	"time"

	"github.com/eyelock/ynh/internal/a2aserve"
	"github.com/eyelock/ynh/internal/delegation"
)

// delegate_list shows every unfinished delegation and a page of the finished
// ones, without their output, so that its reply stays within a client's size
// limit however long the parent has lived (ynh #1532).
const (
	defaultListLimit = 20
	maxListLimit     = 50
)

// list is delegate_list's result for recs, which are oldest first: that order
// is kept. The page holds limit finished delegations after skipping the offset
// that finished most recently.
func (s *Server) list(recs []*delegation.Record, limit, offset int) ListResult {
	var finished []*delegation.Record
	for _, r := range recs {
		if r.Status.Final() {
			finished = append(finished, r)
		}
	}
	slices.SortStableFunc(finished, func(a, b *delegation.Record) int { return lastChange(b).Compare(lastChange(a)) })
	page := finished[min(offset, len(finished)):]
	page = page[:min(limit, len(page))]
	shown := map[*delegation.Record]bool{}
	for _, r := range page {
		shown[r] = true
	}
	out := ListResult{Delegations: []Result{}, FinishedTotal: len(finished), FinishedOmitted: len(finished) - len(page)}
	for _, r := range recs {
		switch {
		case !r.Status.Final():
			out.Delegations = append(out.Delegations, s.resultOf(r))
		case shown[r]:
			out.Delegations = append(out.Delegations, s.listedFinished(r))
		}
	}
	return out
}

// lastChange is when rec last changed state: for a finished one, when it ended.
func lastChange(rec *delegation.Record) time.Time {
	if n := len(rec.History); n > 0 {
		return rec.History[n-1].At
	}
	return rec.CreatedAt
}

// listedFinished is resultOf without the delegate's output and log tail.
func (s *Server) listedFinished(rec *delegation.Record) Result {
	r := s.resultOf(rec)
	switch r.State {
	case "completed":
		r.Result = ""
		r.Message = "the delegate finished: call delegate_result with this task_id for its output"
	case "failed":
		r.LogTail = ""
		r.Message = "the delegate failed: call delegate_result with this task_id for the error and log tail"
		if rec.Reason != "" {
			r.Message += "\n" + a2aserve.ReasonText(rec)
		}
	default:
		return r
	}
	if rec.StopOutcome == delegation.StopFinished {
		r.Message = "finished on request, after a stop message. " + r.Message
	}
	if note := rec.HumanNote(); note != "" {
		r.Message += "\n" + note
	}
	return r
}
