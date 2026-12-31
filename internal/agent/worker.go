package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/eyelock/ynh/internal/vendor"
)

// lookWorkerCLI finds the CLI the named backend drives. The binary's name is
// the vendor adapter's CLIName, the one place each vendor's binary is spelled,
// so a worker runs the program `ynh run -v <backend>` launches. A copy kept
// here once drifted to "cursor", the Cursor editor's launcher (#524).
func lookWorkerCLI(backend string) (string, error) {
	adapter, err := vendor.Get(backend)
	if err != nil {
		return "", err
	}
	bin, err := exec.LookPath(adapter.CLIName())
	if err != nil {
		return "", fmt.Errorf("%s CLI %q not found on PATH: %w", backend, adapter.CLIName(), err)
	}
	return bin, nil
}

const (
	vendorClaude   = "claude"
	vendorCodex    = "codex"
	vendorCursor   = "cursor"
	vendorOpenCode = "opencode"
)

// workspaceArgs renders granted workspace folders as the vendor's own flag.
// The vendor package owns the flag; a vendor with none renders nothing here,
// and the caller that granted the folders has already said so.
func workspaceArgs(vendorName string, dirs []string) []string {
	args, _, err := vendor.WorkspaceArgs(vendorName, dirs)
	if err != nil {
		return nil
	}
	return args
}

// WorkerBackend abstracts over different vendor agent CLIs.
// All wire-format details (NDJSON protocol, message shapes) live inside
// each implementation — the loop driver never sees them.
type WorkerBackend interface {
	// Name returns the backend identifier ("claude", "codex", etc.).
	Name() string
	// Start spawns the worker subprocess and returns a live session.
	Start(ctx context.Context, opts StartOptions) (WorkerSession, error)
}

// WorkerSession is a running agent subprocess.
type WorkerSession interface {
	// Send delivers a user-turn message to the worker.
	Send(msg string) error
	// Next blocks until the worker completes the current assistant turn.
	// Returns io.EOF when the worker has exited cleanly.
	Next() (Turn, error)
	// ResumeToken returns the backend-native handle (claude session id,
	// cursor chatId, codex session id, opencode session id) that a later relaunch supplies via
	// StartOptions.ResumeToken to reconstruct this conversation. Returns an
	// empty string before the token is known (e.g. a backend that only learns
	// its session id after the first turn) or for backends that cannot resume.
	ResumeToken() string
	// Close terminates the worker process.
	Close() error
}

// StartOptions carries per-session configuration for the worker subprocess.
type StartOptions struct {
	// WorktreeDir is the git worktree for this session; the worker runs here.
	WorktreeDir string
	// Workspace are extra folders already granted by the operator's
	// allow-list or trust (cmd/ynh decides). A backend renders them as its
	// vendor's flag through vendor.WorkspaceArgs; one whose vendor has none
	// never receives any, because the decision reports it before this point.
	Workspace []string
	// ToolDenyArgs and ToolDenyEnv are the harness's tools.deny in the
	// backend vendor's own form, rendered by vendor.ToolDenyArgs, the one
	// function `ynh run` uses. A tool the vendor cannot deny is not here: the
	// loop has already named it on stderr.
	ToolDenyArgs []string
	ToolDenyEnv  []string
	// TrustedHooks is set when the operator's trust record accepts the
	// harness (cmd/ynh decides), so a backend that must be told to run its
	// hooks does. Only codex reads it: its worker runs in the worktree, so it
	// is handed the hooks ynh wrote to ConfigPath inline, already trusted.
	TrustedHooks bool
	// TrustedHarness is set when the harness passed the trust gate as
	// trusted (ynh #952). A backend pre-approves the MCP tools of the
	// harness's servers only then.
	TrustedHarness bool
	// HarnessName is the harness the run loaded, which names its MCP tools to
	// Claude Code (mcp__plugin_<harness>_<server>). Empty when none was loaded.
	HarnessName string
	// Instructions is the run's --instructions text, for a backend that
	// passes it inline: codex's worker runs in the worktree and so never reads
	// the instructions ynh composed into ConfigPath.
	Instructions string
	// InstructionsArgs are the vendor arguments the runtime instructions asked
	// of assembler.Build (claude's --append-system-prompt); other backends
	// carry the text in the assembled tree or in Instructions.
	InstructionsArgs []string
	// ConfigPath is the assembled harness directory (contains .claude/, CLAUDE.md, etc.).
	ConfigPath string
	// Sandbox is "srt" or "none".
	Sandbox string
	// SrtDenyRead is the read-deny list the worker runs under with --sandbox
	// srt, as the loop resolved it (SrtReadPolicy) and reported in the run's
	// result. Nil means the loop did not resolve one and srtCommand uses ynh's
	// defaults; an empty, non-nil slice is a deliberate "deny nothing".
	SrtDenyRead []string
	// SessionDir is the run's session directory (beside its trajectory),
	// or "" when the run has none. Under srt the sandbox's settings file is
	// written there.
	SessionDir string
	// AutoApprove is "", "edits" or "all": the --auto-approve level, already
	// validated for this backend. Empty passes no permission flag at all.
	AutoApprove string
	// ProjectArgs, when set, are the arguments that open the worker in the
	// project's own narrower permission mode (D5), passed in place of the
	// level's; ProjectMode is the --permission-mode Claude Code is expected to
	// report for it.
	ProjectArgs []string
	ProjectMode string
	// Model overrides the default model. Empty means backend default.
	Model string
	// Effort is "", "low", "medium" or "high": the reasoning effort to ask
	// for, already validated for this backend. Empty passes no effort setting.
	Effort string
	// ContextArgs and ContextEnv set where the vendor compacts (--context).
	ContextArgs []string
	ContextEnv  []string
	// ResumeToken, when non-empty, starts the worker in resume mode against a
	// prior conversation rather than a fresh one. The value is a backend-native
	// handle previously obtained from WorkerSession.ResumeToken (claude session
	// id, cursor chatId, codex session id, opencode session id).
	ResumeToken string
	// UsageBase is what the resumed conversation had already consumed, as
	// the checkpoint recorded it, or nil when that is unknown or nothing is
	// resumed. A backend whose vendor reports running totals per
	// conversation (codex) subtracts it so earlier turns are not counted
	// again; the others ignore it.
	UsageBase *Usage
	// IsolatedMCP restricts the worker to the MCP servers the harness composes
	// (its own and its included harnesses'), leaving out the operator's.
	// The claude, codex and opencode backends honour it; cursor cannot (L6).
	IsolatedMCP bool
	// MCPManualApproval leaves approval of the harness's MCP tools to the
	// vendor (mcp_manual_approval). Without it the claude and codex backends
	// approve them for a trusted harness, as a one-shot `ynh run` does. The
	// other backends do not read it.
	MCPManualApproval bool
	// Env holds additional environment variables to pass to the subprocess.
	Env []string
	// TelemetryEndpoint is the run's telemetry relay, or "" when there is
	// none. A backend ynh can configure (SupportsTelemetryRelay) points its
	// vendor CLI's telemetry there; its environment already carries the
	// settings, and this is for what has to go on the command line.
	TelemetryEndpoint string
	// TelemetryToolDetails is true when that relay keeps tool inputs and
	// error strings out, so Claude Code's tool details may be on.
	TelemetryToolDetails bool
	// Stderr captures subprocess stderr if non-nil.
	Stderr io.Writer
}

// Turn represents a completed assistant response.
type Turn struct {
	// Content is the assistant's response text.
	Content string
	// Usage tracks token consumption for budget enforcement.
	Usage Usage
	// UsageReported is true when the vendor output carried a usage record for
	// this turn, even one of all zeros. A zero Usage alone cannot tell "the
	// model consumed nothing" from "this backend does not report usage".
	UsageReported bool
	// CacheReported is true when that usage record carries a cache-read
	// count, so Usage.CacheTokens is a measurement rather than a default.
	CacheReported bool
	// CacheCreationReported is true when that usage record carries a
	// cache-write count, so Usage.CacheCreationTokens is a measurement.
	CacheCreationReported bool
	// CostUSD is what the vendor reported this turn cost, in US dollars.
	// It is meaningful only when CostReported: ynh never prices tokens itself,
	// and a zero for a backend that reports no cost would read as "free".
	CostUSD      float64
	CostReported bool
	// Effort is the reasoning effort the worker reported it runs with, once
	// the backend has said. Empty means the backend has not reported one,
	// not that the worker runs without one.
	Effort string
	// Model is the model the worker reported running, in the backend's own
	// words, once it has said. Empty means the backend has not reported one;
	// it is never the model that was asked for.
	Model string
}

// Usage tracks token consumption for a turn.
type Usage struct {
	InputTokens  int64
	OutputTokens int64
	CacheTokens  int64
	// CacheCreationTokens is what the turn wrote to the prompt cache. Like
	// CacheTokens it is carried beside the input and output, never in them.
	CacheCreationTokens int64
}

// WorkerError is a turn the worker could not complete: the vendor CLI said so
// in its own output (an error result, a failed turn, an authentication
// failure). It is a fault of the worker's environment, not agent output, so
// the loop ends the run as a worker error on that turn rather than feeding the
// message back and later calling the repetition stuck.
type WorkerError struct {
	// Backend names the worker backend ("claude", "codex", "cursor", "opencode").
	Backend string
	// Message is the vendor's own words for the failure.
	Message string
	// Auth marks a failure to authenticate with the model. The usual cause is
	// a harness whose env_passthrough does not pass the vendor's credentials,
	// which workerEnvFor then strips by design.
	Auth bool
}

func (e *WorkerError) Error() string {
	msg := e.Backend + ": " + e.Message
	if e.Auth {
		msg += " (authentication failed: does the harness env_passthrough pass the vendor's credentials?)"
	}
	return msg
}

// firstNonBlank returns the first of ss that is not blank, trimmed.
func firstNonBlank(ss ...string) string {
	for _, s := range ss {
		if t := strings.TrimSpace(s); t != "" {
			return t
		}
	}
	return ""
}

// unmeteredTurn reports a turn that has a response but consumed no tokens.
// A model cannot answer without consuming tokens, so such a response was
// written by the vendor CLI itself (a login prompt, an API error banner), not
// by the model. It applies only when the backend reported usage for the turn:
// for a backend that reports none, zero is the absence of a measurement, not
// a measurement of zero.
func unmeteredTurn(backend string, t Turn) error {
	if !t.UsageReported || t.Usage != (Usage{}) {
		return nil
	}
	content := strings.TrimSpace(t.Content)
	if content == "" {
		return nil
	}
	if line, _, cut := strings.Cut(content, "\n"); cut {
		content = line
	}
	const maxLen = 200
	if r := []rune(content); len(r) > maxLen {
		content = string(r[:maxLen]) + "..."
	}
	return &WorkerError{
		Backend: backend,
		Message: fmt.Sprintf("the response consumed no tokens, so the model did not write it: %q", content),
	}
}

// stderrTail keeps the last part of a worker's stderr while it is also passed
// through to the operator. A vendor CLI that refuses to start (bypass
// permissions as root, a mode disabled by managed policy) says why on stderr
// and exits; without the tail the run would end as "worker exited" with the
// reason scrolled past.
type stderrTail struct {
	mu  sync.Mutex
	buf []byte
}

const stderrTailMax = 4096

func (t *stderrTail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - stderrTailMax; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	return len(p), nil
}

// String returns the retained stderr, trimmed, starting at a line boundary
// when the start was cut off.
func (t *stderrTail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := string(t.buf)
	if len(t.buf) == stderrTailMax {
		if _, rest, ok := strings.Cut(s, "\n"); ok {
			s = rest
		}
	}
	return strings.TrimSpace(s)
}

// stderrSink returns the writer a worker subprocess's stderr goes to: the
// operator's stream, if any, and the tail.
func stderrSink(operator io.Writer, tail *stderrTail) io.Writer {
	if operator == nil {
		return tail
	}
	return io.MultiWriter(operator, tail)
}

// exitedWorkerError classifies a worker process that ended. A clean exit is
// io.EOF, as before. A non-zero exit is the vendor refusing or failing, and
// its own words on stderr are the reason.
func exitedWorkerError(backend string, waitErr error, tail *stderrTail) error {
	if waitErr == nil {
		return io.EOF
	}
	var exitErr *exec.ExitError
	if !errors.As(waitErr, &exitErr) {
		return fmt.Errorf("%s: waiting for worker: %w", backend, waitErr)
	}
	var stderr string
	if tail != nil {
		stderr = tail.String()
	}
	return &WorkerError{
		Backend: backend,
		Message: firstNonBlank(stderr, "exited with "+exitErr.String()+" and no message"),
	}
}

// How long a worker that was asked to stop gets before the next, harder
// stop. Variables so tests can shorten them.
var (
	// workerExitGrace is the wait for a worker to exit on its own after its
	// stdin closed.
	workerExitGrace = 10 * time.Second
	// workerTermGrace is the wait after SIGTERM before the worker is killed.
	workerTermGrace = 3 * time.Second
)

// confineWorker puts the worker in its own process group and makes a
// cancelled context stop the whole group the way Close does: SIGTERM, then
// SIGKILL after workerTermGrace. A worker is often a wrapper (srt around
// claude), and killing only the process ynh started would leave its child
// running. The group is the worker's alone, never ynh's or the relay's, which
// has its own.
func confineWorker(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		stopGroup(cmd)
		return nil
	}
	// Bounds the wait if a grandchild still holds the output pipes.
	cmd.WaitDelay = workerTermGrace + time.Second
}

// startWorker starts a worker confined by confineWorker. Setting the process
// attributes costs os/exec its check of the working directory, which names the
// missing directory instead of the program, so it is made here.
func startWorker(cmd *exec.Cmd) error {
	if cmd.Dir != "" {
		if _, err := os.Stat(cmd.Dir); err != nil {
			var pe *fs.PathError
			if errors.As(err, &pe) {
				pe.Op = "chdir"
			}
			return err
		}
	}
	return cmd.Start()
}

// signalGroup sends sig to the worker's process group. It refuses any group
// that is not one the worker was started as the leader of: a process that was
// never started, or one in ynh's own group.
func signalGroup(cmd *exec.Cmd, sig syscall.Signal) {
	if cmd == nil || cmd.Process == nil || cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		return
	}
	pid := cmd.Process.Pid
	if pid <= 1 || pid == syscall.Getpgrp() {
		return
	}
	_ = syscall.Kill(-pid, sig)
}

// stopGroup asks the group to stop and, if any member is still there after
// workerTermGrace, kills it.
func stopGroup(cmd *exec.Cmd) {
	signalGroup(cmd, syscall.SIGTERM)
	time.AfterFunc(workerTermGrace, func() { signalGroup(cmd, syscall.SIGKILL) })
}

// reapWorker waits for the worker's process to exit, stopping it if it does
// not. With graceful set it first gives the process workerExitGrace to leave
// on its own; otherwise, and when that grace runs out, it sends SIGTERM to the
// worker's group and, after workerTermGrace, kills the group. Whatever the
// worker left behind in the group is killed once it has exited. wait must be
// the session's own reaper, so the process is waited on once.
func reapWorker(cmd *exec.Cmd, wait func() error, graceful bool) error {
	if cmd == nil || cmd.Process == nil {
		return wait()
	}
	done := make(chan error, 1)
	go func() { done <- wait() }()
	err := func() error {
		if graceful {
			select {
			case err := <-done:
				return err
			case <-time.After(workerExitGrace):
			}
		}
		signalGroup(cmd, syscall.SIGTERM)
		select {
		case err := <-done:
			return err
		case <-time.After(workerTermGrace):
		}
		signalGroup(cmd, syscall.SIGKILL)
		return <-done
	}()
	signalGroup(cmd, syscall.SIGKILL)
	return err
}
