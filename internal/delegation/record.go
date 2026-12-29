// Package delegation runs a delegate as its own detached ynh session and keeps
// the delegation record that says what became of it.
//
// A record lives at
// $YNH_HOME/delegations/<parent-harness-fs>/<folder-key>/<handle>.json, keyed
// by the parent harness and the working folder the delegate runs in. The
// session writes it as it goes, so a parent that went away and came back, or a
// server that holds no state of its own, learns everything from the file
// (docs/delegate-sessions.md, "Outliving the parent").
package delegation

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/namespace"
)

// Status is where a delegation is. Started, running and any question waiting
// for an answer are live; succeeded, failed and cancelled are final.
type Status string

const (
	// StatusStarted: the record exists and the session process was launched,
	// but the delegate's ynh run has not begun.
	StatusStarted Status = "started"
	// StatusRunning: the delegate's ynh run is going.
	StatusRunning Status = "running"
	// StatusSucceeded: the run ended with exit code 0.
	StatusSucceeded Status = "succeeded"
	// StatusFailed: the run ended with any other exit code, or could not start.
	StatusFailed Status = "failed"
	// StatusCancelled: the delegation was cancelled. Final, whatever the
	// run did next.
	StatusCancelled Status = "cancelled"
	// StatusQueued: the task sits in the mailbox of a live interactive session
	// of the delegate harness, which has not taken it yet (RouteLive). Not
	// final: a session takes it (running), or it falls back to a headless
	// session when no live session is left.
	StatusQueued Status = "queued"
	// StatusRejected: the live session declined the task, so it never ran.
	// Final; the sender may resend it headless.
	StatusRejected Status = "rejected"
)

// How a delegation that was asked to stop ended (Record.StopOutcome).
const (
	// StopFinished: the delegate ended itself within the grace period.
	StopFinished = "finished_on_request"
	// StopKilled: the delegate was still running when the grace period ended,
	// and was killed.
	StopKilled = "killed_after_grace"
)

// ReasonUsageLimit is Record.Reason of a delegation whose vendor stopped on a
// usage limit.
const ReasonUsageLimit = "usage_limit"

// Where a task went (Record.Route).
const (
	// RouteHeadless: a detached session of its own, started for the task.
	RouteHeadless = "headless"
	// RouteLive: the mailbox of a live interactive session of the harness.
	RouteLive = "live"
)

// Final reports whether s is a state a delegation never leaves.
func (s Status) Final() bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusCancelled || s == StatusRejected
}

// Change is one move of the status, with when it happened.
type Change struct {
	Status Status    `json:"status"`
	At     time.Time `json:"at"`
}

// Question is something the delegate asked its parent, and the answer once
// there is one. A question asked while the parent is away waits here.
type Question struct {
	ID         string     `json:"id"`
	Text       string     `json:"text"`
	AskedAt    time.Time  `json:"asked_at"`
	Answer     *string    `json:"answer,omitempty"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
	// LapsedAt is set when the delegate withdrew the question, having gone on
	// without an answer. A lapsed question is no longer open: the delegation
	// is back to working.
	LapsedAt *time.Time `json:"lapsed_at,omitempty"`
	// NeedsHuman marks a question only a person can answer. Nobody waits for
	// it, so it is never open: the run goes on, the final result lists it, and
	// the person's answer goes to a new task.
	NeedsHuman bool `json:"needs_human,omitempty"`
}

// DeclinedAnswer is the answer recorded when the parent (or the human behind
// it) declined to answer a question. The delegate's tool reports it as a
// decline, so the delegate goes on with its own default or fails plainly.
const DeclinedAnswer = "(the parent declined to answer)"

// Open reports whether the question still waits for an answer.
func (q Question) Open() bool { return !q.NeedsHuman && q.Answer == nil && q.LapsedAt == nil }

// HumanQuestions are the questions the delegate raised for a person.
func (r *Record) HumanQuestions() []Question {
	var out []Question
	for _, q := range r.Questions {
		if q.NeedsHuman {
			out = append(out, q)
		}
	}
	return out
}

// HumanNote tells whoever reads a run's final result which questions need a
// person, "" when there are none. ynh cannot enforce what it asks of the
// parent's model.
func (r *Record) HumanNote() string {
	qs := r.HumanQuestions()
	if len(qs) == 0 {
		return ""
	}
	parts := make([]string, len(qs))
	for i, q := range qs {
		parts[i] = fmt.Sprintf("%s: %q", q.ID, q.Text)
	}
	return "The delegate has questions that need a person (" + strings.Join(parts, "; ") + "). " +
		"Do not answer them in the person's place: put them to the person. They cannot be answered on this task; start a new task with the person's answer."
}

// Record is the delegation record. Every field is written by this package
// except Questions, which the delegate's ask tool fills (package parentmcp) and the parent's side answers.
type Record struct {
	Handle string `json:"handle"`
	// Parent is the canonical id of the harness whose delegates_to named the
	// delegate; Delegate is the id of the installed harness it ran as.
	Parent   string `json:"parent"`
	Delegate string `json:"delegate"`
	// Folder is the parent's working folder, the delegate's too.
	Folder string `json:"folder"`
	Task   string `json:"task"`
	// Bead is the work item the task was sent for, when the call named one
	// (the delegate call's bead argument); empty otherwise.
	Bead string `json:"bead,omitempty"`
	// OwnerSession is the id of the live session that asked for the task,
	// recorded when the delegation starts or queues. Absent on a record made
	// before it was recorded, where the owner is guessed from the folder.
	OwnerSession string `json:"owner_session,omitempty"`
	// Model and Effort are what the delegate was started with, and ModelFrom
	// and EffortFrom where each came from (call, entry, delegate_default; a
	// vendor_default is no value, so the vendor's own applies; nor is a
	// live_session, a task queued at a live session, which runs with its own). Vendor is the
	// delegate's vendor, which Effort was mapped onto.
	Model     string `json:"model,omitempty"`
	ModelFrom string `json:"model_from,omitempty"`
	// ModelTier is the model tier word (fast, balanced or deep) that Model was
	// resolved from, and ModelTableFrom the layer of the model tier table that
	// set its cell: builtin, harness or user. Both absent for a direct value.
	ModelTier      string `json:"model_tier,omitempty"`
	ModelTableFrom string `json:"model_table_from,omitempty"`
	Effort         string `json:"effort,omitempty"`
	EffortFrom     string `json:"effort_from,omitempty"`
	// Context is the level the delegate is given for where its session
	// compacts, ContextFrom where it came from (the words of ModelFrom) and
	// ContextApplied whether its vendor takes it; Context and ContextApplied
	// are absent when no layer named a level.
	Context        string `json:"context,omitempty"`
	ContextFrom    string `json:"context_from,omitempty"`
	ContextApplied *bool  `json:"context_applied,omitempty"`
	Vendor         string `json:"vendor,omitempty"`
	Profile        string `json:"profile,omitempty"`
	Focus          string `json:"focus,omitempty"`
	// AutoApprove is the permission level the delegate opens at, and
	// AutoApproveFrom where it came from, one of permission.Sources (call,
	// entry, harness, flag, delegate_default, caller_cap, project, default; or
	// interactive for a task queued to a live session) (ynh #1058).
	AutoApprove string `json:"auto_approve,omitempty"`
	// FallbackAutoApprove and FallbackAutoApproveFrom hold the level a task
	// queued to a live interactive session would open at if it fell back to a
	// headless session; until then the record shows AutoApproveFrom
	// "interactive" and no level, because a person approves there.
	// FallbackModel, FallbackEffort and their _from words are what such a task
	// opens with if it falls back to headless: the entry's, else the
	// delegate's default, else the vendor's (the value empty). Until then the
	// record's ModelFrom and EffortFrom are live_session.
	FallbackModel           string `json:"fallback_model,omitempty"`
	FallbackModelFrom       string `json:"fallback_model_from,omitempty"`
	FallbackModelTier       string `json:"fallback_model_tier,omitempty"`
	FallbackModelTableFrom  string `json:"fallback_model_table_from,omitempty"`
	FallbackEffort          string `json:"fallback_effort,omitempty"`
	FallbackEffortFrom      string `json:"fallback_effort_from,omitempty"`
	FallbackContext         string `json:"fallback_context,omitempty"`
	FallbackContextFrom     string `json:"fallback_context_from,omitempty"`
	FallbackAutoApprove     string `json:"fallback_auto_approve,omitempty"`
	FallbackAutoApproveFrom string `json:"fallback_auto_approve_from,omitempty"`
	AutoApproveFrom         string `json:"auto_approve_from,omitempty"`
	// Opened is set once the delegate's own run has recorded the level it
	// opened at; no later run rewrites it (ynh #1404).
	Opened bool `json:"opened,omitempty"`
	// Chain is the ancestry of the delegate: the canonical ids of the
	// harnesses above it, root first, ending with Parent (Guard).
	Chain []string `json:"chain,omitempty"`

	Status  Status   `json:"status"`
	History []Change `json:"history"`

	// Route says where the task went: RouteLive or RouteHeadless. Session is
	// the live interactive session it was queued at (and, once taken, the one
	// that took it) and SessionCwd that session's working folder; all three
	// are in every result so the sender knows which session it talks to.
	Route string `json:"route,omitempty"`
	// RouteReason says why a task went headless although a live session of
	// the delegate was open: that session takes no tasks, and why.
	RouteReason string `json:"route_reason,omitempty"`
	Session     string `json:"session,omitempty"`
	SessionCwd  string `json:"session_cwd,omitempty"`
	// QueuedAt and TakeBy: when the task was queued, and the time after which
	// the sender is told it is still waiting and may choose (cancel and resend
	// with on_live headless). Nothing switches to headless by itself while the
	// live session is alive.
	QueuedAt *time.Time `json:"queued_at,omitempty"`
	TakeBy   *time.Time `json:"take_by,omitempty"`
	// Supervisor is the command that starts a headless session on this
	// record, kept so that a queued task whose live session is gone can fall
	// back to headless wherever its status is read.
	Supervisor []string `json:"supervisor,omitempty"`

	Questions []Question `json:"questions,omitempty"`

	// StopRequestedAt is when a stop message was sent to the delegate (finish
	// the current step, record where you got to, hand back), and StopGraceUntil
	// when the grace period for it ends: past it, a delegate still running is
	// killed. StopOutcome says how a stopped delegation ended (StopFinished or
	// StopKilled); absent when it was never asked to stop.
	StopRequestedAt *time.Time `json:"stop_requested_at,omitempty"`
	StopGraceUntil  *time.Time `json:"stop_grace_until,omitempty"`
	StopOutcome     string     `json:"stop_outcome,omitempty"`

	// ExitCode is the exit code of the delegate's ynh run, which is the vendor
	// CLI's own, passed through exactly. It is absent until the run ends, and
	// when the run was ended by a signal. Error then says so, except on a
	// record already final with an Error of its own, which is kept.
	ExitCode *int `json:"exit_code,omitempty"`
	// Result is the delegate's output (its standard output, the last part of
	// it when long) once the run has ended.
	Result string `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
	// Reason says why a failed delegation failed, when ynh can tell:
	// ReasonUsageLimit, when the delegate's vendor stopped on a usage limit
	// (detected by the vendor's adapter from its own output). Absent for any
	// other failure. ResetsAt (RFC 3339, UTC) is when the vendor said the limit
	// lifts, and is absent when it gave no time ynh could read: never guessed.
	// ynh does not retry, nor change the model, on a usage limit.
	Reason   string `json:"reason,omitempty"`
	ResetsAt string `json:"resets_at,omitempty"`
	// Log is the file holding the session's standard output and error.
	Log string `json:"log"`

	// Pid is the session process (the supervisor); Pgid is the process group
	// the delegate's ynh run and its vendor CLI run in, the group cancel stops.
	Pid  int `json:"pid,omitempty"`
	Pgid int `json:"pgid,omitempty"`
	// PidStart and PgidStart are when those two processes started. A pid alone
	// may be reused once its process is gone, so nothing is signalled or
	// reported alive unless the process at the pid started when this says.
	PidStart  string `json:"pid_start,omitempty"`
	PgidStart string `json:"pgid_start,omitempty"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Dir is the root of all delegation records.
func Dir() string { return filepath.Join(config.HomeDir(), "delegations") }

// FolderKey is the folder's component of a record's path: a short hash of the
// absolute folder, so any path is a safe directory name.
func FolderKey(folder string) string {
	sum := sha256.Sum256([]byte(folder))
	return hex.EncodeToString(sum[:8])
}

// RecordPath is where the record for handle lives.
func RecordPath(parent, folder, handle string) string {
	return filepath.Join(Dir(), namespace.IDToFSName(parent), FolderKey(folder), handle+".json")
}

// NewHandle returns a fresh random handle.
func NewHandle() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("creating a delegation handle: %w", err)
	}
	return "dlg-" + hex.EncodeToString(b[:]), nil
}

// Load reads the record at path.
func Load(path string) (*Record, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading delegation record: %w", err)
	}
	var r Record
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("parsing delegation record %s: %w", path, err)
	}
	return &r, nil
}

// write saves r at path atomically: a temp file in the same folder, then a
// rename, so a reader never sees half a record.
func write(path string, r *Record) error {
	r.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding delegation record: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("writing delegation record: %w", err)
	}
	_, werr := tmp.Write(append(data, '\n'))
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("writing delegation record: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("writing delegation record: %w", err)
	}
	return nil
}

// Update reads the record at path, applies fn and writes it back atomically,
// all under an exclusive lock, so the session, a cancel and the delegate server
// never overwrite one another's changes. A status fn leaves different from the
// one it found is recorded in History with the time.
func Update(path string, fn func(*Record)) (*Record, error) {
	unlock, err := lockFile(path + ".lock")
	if err != nil {
		return nil, err
	}
	defer unlock()
	r, err := Load(path)
	if err != nil {
		return nil, err
	}
	before, asked := r.Status, len(r.Questions)
	fn(r)
	if r.Status != before {
		r.History = append(r.History, Change{Status: r.Status, At: time.Now().UTC()})
	}
	postNotices(path, r, before, asked)
	if err := write(path, r); err != nil {
		return nil, err
	}
	trackLive(path, r)
	trackOpen(path, r)
	return r, nil
}

// create writes a new record in the started state.
func create(path string, r *Record) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating delegation folder: %w", err)
	}
	now := time.Now().UTC()
	r.Status = StatusStarted
	r.History = []Change{{Status: StatusStarted, At: now}}
	r.CreatedAt = now
	if err := write(path, r); err != nil {
		return err
	}
	trackLive(path, r)
	trackOpen(path, r)
	return nil
}
