package delegation

import (
	"context"
	"os"
	"strconv"
	"time"
)

// DefaultStopGrace is how long a delegate asked to stop has to finish before it
// is killed. StopGraceEnv (seconds) changes it for a process; a caller's own
// value beats both.
const DefaultStopGrace = 5 * time.Minute

// StopGraceEnv is the environment variable that sets the grace period, in
// whole seconds.
const StopGraceEnv = "YNH_STOP_GRACE"

// StopMessage is what a delegate is told when it is asked to stop.
const StopMessage = "ynh: your parent asked you to stop. Finish the step you are on, do not start another, write down where you got to (what is done, what is left, and anything half-done) as your final answer, and end now."

// StopGrace is the grace period in force: StopGraceEnv when it holds a whole
// number of seconds above 0, else DefaultStopGrace.
func StopGrace() time.Duration {
	if n, err := strconv.Atoi(os.Getenv(StopGraceEnv)); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return DefaultStopGrace
}

// StopRequested reports whether the delegation has been asked to stop and is
// still running: the delegate's own tools and hooks read it.
func StopRequested(r *Record) bool {
	return r.StopRequestedAt != nil && !r.Status.Final()
}

func graceOver(r *Record) bool {
	return r.StopGraceUntil != nil && time.Now().After(*r.StopGraceUntil)
}

// killAfterGrace cancels a delegation whose grace period has ended and records
// that it was killed.
func killAfterGrace(path string) (*Record, error) {
	// The outcome is written in the update that cancels, so a concurrent reader
	// never sees the delegation final with no outcome (the Stop that reads it
	// would report a kill as a plain cancel).
	rec, err := cancel(path, func(r *Record) {
		if r.StopOutcome == "" {
			r.StopOutcome = StopKilled
		}
	})
	if err != nil {
		return rec, err
	}
	if rec.Status != StatusCancelled || rec.StopOutcome != "" {
		return rec, nil
	}
	return Update(path, func(r *Record) {
		if r.Status == StatusCancelled && r.StopOutcome == "" {
			r.StopOutcome = StopKilled
		}
	})
}

// Stop ends the delegation at path in two steps. It records a stop request,
// which the delegate reads through its hooks and its ask_parent tool (finish
// the current step, record where it got to, hand back), and waits up to wait
// for it to end itself; past grace from the request, it kills the run as
// Cancel does. The record's StopOutcome says which way it ended
// (StopFinished or StopKilled). A delegation that is already final is returned
// as it is, and one with no run to message (still queued) is cancelled at once.
//
// wait is how long this call holds (at most grace). When it is shorter than
// the grace period and the delegate has not ended, the record comes back still
// running with its deadline set. The delegate's own supervisor process holds
// the deadline and kills the run when it passes, so it holds with the parent's
// MCP server gone; a Reconcile (any status or result call) and the parent's
// timer make the same kill sooner if they get there first.
func Stop(ctx context.Context, path string, grace, wait time.Duration) (*Record, error) {
	if grace <= 0 {
		grace = StopGrace()
	}
	if wait < 0 || wait > grace {
		wait = grace
	}
	var skip bool
	rec, err := Update(path, func(r *Record) {
		if r.Status.Final() || r.Status == StatusQueued || !runAlive(r) {
			skip = true
			return
		}
		if r.StopRequestedAt == nil {
			now := time.Now().UTC()
			until := now.Add(grace)
			r.StopRequestedAt, r.StopGraceUntil = &now, &until
		}
	})
	if err != nil {
		return rec, err
	}
	if skip {
		if rec.Status.Final() {
			return rec, nil
		}
		return Cancel(path)
	}
	hold := time.Now().Add(wait)
	if wait >= grace && rec.StopGraceUntil != nil {
		// A hold of the whole grace period lasts until the kill has been made.
		hold = rec.StopGraceUntil.Add(250 * time.Millisecond)
	}
	for {
		rec, err = Reconcile(path)
		if err != nil || rec.Status.Final() {
			return rec, err
		}
		if !time.Now().Before(hold) {
			return rec, nil
		}
		select {
		case <-ctx.Done():
			return rec, nil
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// FindRunning is the delegation whose run is the process group led by pid, and
// is not yet final, or nil. It is how `ynh stop` finds the record of a
// delegate's session.
func FindRunning(pid int) (string, *Record) {
	all, err := ListOpen()
	if err != nil {
		return "", nil
	}
	for _, r := range all {
		if r.Pgid == pid && pid > 1 && !r.Status.Final() {
			return RecordPath(r.Parent, r.Folder, r.Handle), r
		}
	}
	return "", nil
}
