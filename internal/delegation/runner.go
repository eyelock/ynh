package delegation

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/eyelock/ynh/internal/vendor"
)

// Grace periods: how long a cancelled session gets after SIGTERM before its
// group is killed. Variables so tests can shorten them.
var termGrace = 5 * time.Second

// resultLimit bounds the result text kept in the record. The whole output is
// in the log.
const resultLimit = 256 << 10

// StartOptions describe one delegation.
type StartOptions struct {
	// Parent is the canonical id of the harness whose delegates_to named the
	// delegate. Delegate is the canonical id of the installed harness the
	// entry resolved to, the one that runs.
	Parent   string
	Delegate string
	// Task is the prompt, Model an optional model, Profile and Focus the
	// entry's selection (at most one).
	Task string
	// Bead is the work item the call named, kept on the record.
	Bead string
	// OwnerSession is the id of the live session that asked for the task
	// (its YNH_SESSION_ID), kept on the record.
	OwnerSession string
	Model        string
	Profile      string
	Focus        string
	// Effort is an optional reasoning effort (low, medium or high). ModelFrom
	// and EffortFrom say where Model and Effort came from (Resolve). Vendor is
	// the delegate's vendor, which the effort is mapped onto: a vendor with no
	// effort setting refuses the delegation here, before anything starts.
	Effort    string
	ModelFrom string
	// ModelTier and ModelTableFrom say, when Model was resolved from a model
	// tier word, the word and the layer of the table that set its cell.
	ModelTier, ModelTableFrom string
	EffortFrom                string
	Vendor                    string
	// Context is an optional context level and ContextFrom where it came from
	// (Resolve). A chosen level Vendor cannot take refuses the delegation here.
	Context, ContextFrom string
	// AutoApprove and AutoApproveFrom are the resolved level the delegate
	// opens at and its source.
	AutoApprove, AutoApproveFrom string
	// Folder is the working folder: the parent's, and the delegate's.
	Folder string
	// Supervisor is the command that starts the session process. The record's
	// path is appended to it as its last argument. For ynh itself it is
	// {<ynh>, "delegate-run", "supervise"}.
	Supervisor []string
	// RouteReason is why this headless task did not go to a live session of
	// the delegate, when one was open and takes no task.
	RouteReason string
}

// Start writes a new record and launches the session that runs the delegate,
// detached: in its own session and process group, with no terminal and no
// standard streams, so it outlives the process that called Start, and that
// process's MCP server. Start returns as soon as the session is launched; the
// record then moves on its own.
func Start(o StartOptions) (*Record, string, error) {
	if len(o.Supervisor) == 0 {
		return nil, "", errors.New("starting a delegation: no supervisor command")
	}
	if o.Profile != "" && o.Focus != "" {
		return nil, "", errors.New("starting a delegation: an entry names a profile or a focus, not both")
	}
	if err := CheckModel(o.Model); err != nil {
		return nil, "", fmt.Errorf("starting a delegation: %w", err)
	}
	if err := CheckEffort(o.Effort); err != nil {
		return nil, "", fmt.Errorf("starting a delegation: %w", err)
	}
	if _, err := VendorEffortArgs(o.Vendor, o.Effort); err != nil {
		return nil, "", fmt.Errorf("starting a delegation: %w", err)
	}
	applied, err := DelegateContext(o.Vendor, o.Context, o.ContextFrom, o.Model)
	if err != nil {
		return nil, "", fmt.Errorf("starting a delegation: %w", err)
	}
	anc, err := Guard(o.Parent, o.Delegate, Chain(os.Getenv), os.Getenv)
	if err != nil {
		return nil, "", err
	}
	folder, err := filepath.Abs(o.Folder)
	if err != nil {
		return nil, "", fmt.Errorf("starting a delegation: %w", err)
	}
	handle, err := NewHandle()
	if err != nil {
		return nil, "", err
	}
	path := RecordPath(o.Parent, folder, handle)
	rec := &Record{
		Handle: handle, Parent: o.Parent, Delegate: o.Delegate, Folder: folder,
		Task: o.Task, Bead: o.Bead, OwnerSession: o.OwnerSession, Model: o.Model, ModelFrom: o.ModelFrom, ModelTier: o.ModelTier, ModelTableFrom: o.ModelTableFrom, Effort: o.Effort, EffortFrom: o.EffortFrom, Vendor: o.Vendor, Profile: o.Profile, Focus: o.Focus, Chain: anc, Route: RouteHeadless, RouteReason: o.RouteReason,
		AutoApprove: o.AutoApprove, AutoApproveFrom: o.AutoApproveFrom,
		Log:     strings.TrimSuffix(path, ".json") + ".log",
		Context: o.Context, ContextFrom: o.ContextFrom,
	}
	if o.Context != "" {
		rec.ContextApplied = &applied
	}
	if err := create(path, rec); err != nil {
		return nil, "", err
	}
	return launchSession(path, folder, o.Supervisor, anc)
}

// launchSession starts the detached session process for the record at path
// and records its pid. Start calls it for a new record; a queued task that
// falls back to headless calls it for the record it already has.
func launchSession(path, folder string, supervisor, anc []string) (*Record, string, error) {
	argv := append(append([]string{}, supervisor...), path)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = folder
	// The session never inherits its parent's A2A endpoints or their tokens:
	// those are the parent's, and a delegate with delegates of its own gets its own.
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); !ParentOnlyEnv(kv) && k != ChainEnv {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	// The session carries its ancestry, so a delegation it starts is checked
	// against the whole chain (Guard).
	cmd.Env = append(cmd.Env, chainEnvEntry(anc))
	// Setsid makes the session its own session and process group leader, so a
	// signal to the caller's group, or the caller's terminal closing, never
	// reaches it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		msg := fmt.Sprintf("starting the session process: %v", err)
		_, _ = Update(path, func(r *Record) { r.Status, r.Error = StatusFailed, msg })
		return nil, path, errors.New(msg)
	}
	pid := cmd.Process.Pid
	// Reap the session if this process outlives it.
	go func() { _ = cmd.Wait() }()
	r, err := Update(path, func(r *Record) {
		if r.Pid == 0 {
			r.Pid, r.PidStart = pid, procStart(pid)
		}
	})
	if err != nil {
		return nil, path, err
	}
	return r, path, nil
}

// Launcher builds the command that is the delegate's ynh run for rec. Supervise
// runs it in rec's folder, in a process group of its own.
type Launcher func(rec *Record) *exec.Cmd

// graceCheckEvery is how often the supervisor looks for a passed stop deadline.
var graceCheckEvery = 500 * time.Millisecond

// Supervise is the session process: it runs the delegate's ynh run as its
// child, moves the record from started to running, and records how the run
// ended.
// FolderGoneMsg is the reason a run's record carries when its supervisor ended it
// because the run's folder was removed.
const FolderGoneMsg = "canceled: the run's folder was removed"

func Supervise(path string, launch Launcher) error {
	// A cancel signals the delegate's group, not this process; a stray signal
	// to this one is a cancel too.
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)
	// A hangup (the starter's terminal closing) is not a cancel: the session
	// is meant to outlive it. Taking it on a channel, rather than ignoring it,
	// keeps the run from inheriting an ignored SIGHUP.
	hups := make(chan os.Signal, 1)
	signal.Notify(hups, syscall.SIGHUP)
	defer signal.Stop(sigs)
	defer signal.Stop(hups)

	rec, err := Load(path)
	if err != nil {
		return err
	}
	if rec.Status.Final() {
		return nil // cancelled before it began
	}

	logf, err := os.OpenFile(rec.Log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fail(path, fmt.Sprintf("opening the output log: %v", err))
	}
	defer func() { _ = logf.Close() }()

	cmd := launch(rec)
	cmd.Dir = rec.Folder
	cmd.Stdin = nil
	tail := &tailBuffer{limit: resultLimit}
	cmd.Stdout = io.MultiWriter(logf, tail)
	errTail := &tailBuffer{limit: 16 << 10}
	cmd.Stderr = io.MultiWriter(logf, errTail)
	// The run is the leader of a process group of its own, which holds the
	// vendor CLI and everything it starts: cancel stops that group.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// A vendor's grandchild can hold the output pipe after the run is gone;
	// do not wait on it for ever.
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return fail(path, fmt.Sprintf("starting ynh run: %v", err))
	}
	pgid := cmd.Process.Pid

	var cancelledEarly bool
	if _, err := Update(path, func(r *Record) {
		r.Pid, r.PidStart = os.Getpid(), procStart(os.Getpid())
		r.Pgid, r.PgidStart = pgid, procStart(pgid)
		if r.Status.Final() { // cancelled between the check above and now
			cancelledEarly = true
			return
		}
		r.Status = StatusRunning
	}); err != nil {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		_ = cmd.Wait()
		return err
	}
	// Wait for the run from here on, before stopping it: stopGroup judges the
	// group gone only once the run is reaped, and a run that has exited but
	// not been waited for is a zombie that still counts as alive.
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	var stoppedEarly chan struct{}
	if cancelledEarly {
		stoppedEarly = make(chan struct{})
		go func() { stopGroup(pgid); close(stoppedEarly) }()
	}
	// The supervisor is the one process that lives as long as the run, so it
	// holds the stop deadline: a delegate asked to stop that has not ended by
	// StopGraceUntil is killed here, whether or not the parent's MCP server or
	// anyone reading the record is still around.
	graceTick := time.NewTicker(graceCheckEvery)
	defer graceTick.Stop()
	var werr error
	cancelled := false
	folderGone := false
loop:
	for {
		select {
		case werr = <-waited:
			break loop
		case <-graceTick.C:
			// The folder the run works in is gone (a test's temporary folder, a deleted
			// worktree): nothing is left to run for, so stop rather than live on.
			if _, err := os.Stat(rec.Folder); errors.Is(err, fs.ErrNotExist) && !cancelled {
				cancelled = true
				_, _ = Update(path, func(r *Record) {
					if !r.Status.Final() {
						r.Status = StatusCancelled
						r.Error = FolderGoneMsg
					}
				})
				folderGone = true
				go stopGroup(pgid)
			}
			if r, err := Load(path); err == nil && !r.Status.Final() && graceOver(r) {
				_, _ = killAfterGrace(path)
			}
		case <-hups:
		case <-sigs:
			// Mark it cancelled first, so the exit below cannot be read as a
			// failure, then stop the group.
			_, _ = Update(path, func(r *Record) {
				if !r.Status.Final() {
					r.Status = StatusCancelled
				}
			})
			go stopGroup(pgid)
		}
	}
	if stoppedEarly != nil {
		<-stoppedEarly // it ends as soon as the run is reaped
	}
	// Whatever the vendor left behind in the group goes with it.
	_ = syscall.Kill(-pgid, syscall.SIGKILL)

	code, sigMsg := exitOf(werr)
	_, err = Update(path, func(r *Record) {
		r.Result = tail.String()
		r.ExitCode = code
		r.Error = sigMsg
		if r.Status.Final() { // a cancel got there first and stays
			if folderGone && r.Status == StatusCancelled {
				r.Error = FolderGoneMsg // the signal text of the group stop would hide why
			}
			return
		}
		if r.StopRequestedAt != nil { // it ended itself after the stop message
			r.StopOutcome = StopFinished
		}
		if code != nil && *code == 0 {
			r.Status = StatusSucceeded
		} else {
			r.Status = StatusFailed
			// A vendor that stopped on a usage limit says so in its own
			// output; the adapter reads it. Nothing is retried or changed.
			if code != nil {
				// Each stream is read on its own: joined, whichever came
				// second would push the other's last lines out of the
				// detector's window (ynh's own startup lines on stderr
				// would hide Claude's limit line on stdout).
				ul, ok := vendor.DetectUsageLimit(r.Vendor, *code, r.Result, time.Now())
				if !ok {
					ul, ok = vendor.DetectUsageLimit(r.Vendor, *code, errTail.String(), time.Now())
				}
				if ok {
					r.Reason = ReasonUsageLimit
					if !ul.ResetsAt.IsZero() {
						r.ResetsAt = ul.ResetsAt.UTC().Format(time.RFC3339)
					}
				}
			}
		}
	})
	return err
}

// fail records a delegation that could not run.
func fail(path, msg string) error {
	_, err := Update(path, func(r *Record) {
		r.Error = msg
		if !r.Status.Final() {
			r.Status = StatusFailed
		}
	})
	return err
}

// exitOf turns what cmd.Wait returned into the exit code to record, passed
// through exactly, or no code and a message when a signal ended the run.
func exitOf(err error) (*int, string) {
	if err == nil {
		zero := 0
		return &zero, ""
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if c := ee.ExitCode(); c >= 0 {
			return &c, ""
		}
		return nil, "ynh run ended by a signal: " + ee.String()
	}
	return nil, "waiting for ynh run: " + err.Error()
}

// stopGroup asks the group to stop and kills what is left after termGrace.
func stopGroup(pgid int) {
	if pgid <= 1 {
		return
	}
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	deadline := time.Now().Add(termGrace)
	for time.Now().Before(deadline) {
		if !groupAlive(pgid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
}

func groupAlive(pgid int) bool {
	return syscall.Kill(-pgid, 0) == nil
}

// Cancel stops the delegation at path: it records cancelled, then stops the
// delegate's process group (SIGTERM, then SIGKILL after a grace). The record is
// final from the moment Cancel marks it, so a session that ends a moment later
// cannot turn it into a failure. A delegation already final is left as it is.
func Cancel(path string) (*Record, error) {
	return cancel(path, nil)
}

// cancel is Cancel with mark, when given, run in the same update that records
// cancelled, so no reader sees the record final before mark has been applied.
func cancel(path string, mark func(*Record)) (*Record, error) {
	var pgid int
	var already, safe bool
	rec, err := Update(path, func(r *Record) {
		if r.Status.Final() {
			already = true
			return
		}
		// The group is signalled only while its leader is still the run this
		// record was written for; after that the id may be anyone's.
		pgid, safe = r.Pgid, runAlive(r)
		if runUnverified(r) {
			r.Error = "cancelled, but the run was not signalled: its process could not be verified as the one recorded (no start time to compare), so it may still be running"
		}
		r.Status = StatusCancelled
		if mark != nil {
			mark(r)
		}
	})
	if err != nil || already {
		return rec, err
	}
	// With no group yet, the session has not started the run; it sees the final
	// status when it does and stops the run itself.
	if pgid > 1 && safe {
		stopGroup(pgid)
	}
	return rec, nil
}

// tailBuffer keeps the last limit bytes written to it.
type tailBuffer struct {
	mu    sync.Mutex
	limit int
	buf   bytes.Buffer
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.Write(p)
	if over := t.buf.Len() - t.limit; over > 0 {
		t.buf.Next(over)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}

// ParentOnlyEnv reports whether the environment entry kv belongs to the parent
// session: its A2A delegate endpoints (YNH_DELEGATES, YNH_DELEGATE_*) and the
// a2a CLI's own settings (A2ACLI_*).
func ParentOnlyEnv(kv string) bool {
	k, _, _ := strings.Cut(kv, "=")
	return k == "YNH_DELEGATES" || strings.HasPrefix(k, "YNH_DELEGATE_") || strings.HasPrefix(k, "A2ACLI_")
}
