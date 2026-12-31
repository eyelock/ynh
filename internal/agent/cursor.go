package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

// CursorBackend implements WorkerBackend for Cursor's headless agent CLI.
// Cursor spawns a new subprocess per turn, resuming conversation state via
// --resume <chatId>. Cursor makes the chat ID, a UUID, and reports it as
// session_id on its stream-json events; ynh keeps that one and never makes
// its own.
type CursorBackend struct{}

func (b *CursorBackend) Name() string { return "cursor" }

// checkCursorTrust is vendor.CheckCursorTrust; a variable so tests that stand
// in for cursor-agent need not answer its question.
var checkCursorTrust = vendor.CheckCursorTrust

// cursorChatID is the form cursor-agent gives a chat ID, and the only one its
// --resume accepts.
var cursorChatID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Start allocates a session, resuming the chat in opts.ResumeToken if set.
// It refuses unless Cursor already trusts the work folder and every workspace
// folder, since the worker runs with nobody to answer Cursor's trust prompt.
// The first subprocess is not spawned until Send+Next are called.
func (b *CursorBackend) Start(ctx context.Context, opts StartOptions) (WorkerSession, error) {
	cursorBin, err := lookWorkerCLI(b.Name())
	if err != nil {
		return nil, err
	}
	// Absolute, so the folder asked about is the one Cursor opens: a relative
	// --workspace would be read again from inside it.
	if opts.WorktreeDir != "" {
		if opts.WorktreeDir, err = filepath.Abs(opts.WorktreeDir); err != nil {
			return nil, fmt.Errorf("resolving working directory: %w", err)
		}
	}
	// A saved workspace keyed by that path would open its folders instead.
	if opts.WorktreeDir != "" {
		if err := vendor.CheckCursorWorkspaceName(opts.WorktreeDir); err != nil {
			return nil, err
		}
	}
	// ynh never passes --trust, and --force (--auto-approve all) is taken by
	// cursor-agent as trust for the run, so ask first, about every root.
	for _, root := range append([]string{opts.WorktreeDir}, opts.Workspace...) {
		if err := checkCursorTrust(root); err != nil {
			return nil, err
		}
	}
	// The worker runs none of the harness's hooks: say so before the first turn.
	if opts.ConfigPath != "" {
		out := opts.Stderr
		if out == nil {
			out = os.Stderr
		}
		warn.Print(out, vendor.CursorWorkerHookWarnings(opts.ConfigPath)...)
	}

	// The resume token is the chat ID Cursor reported; a fresh run has none
	// until its first turn. An earlier ynh saved an ID of its own making,
	// which Cursor refuses, so there is no chat to go back to.
	chatID := opts.ResumeToken
	if chatID != "" && !cursorChatID.MatchString(chatID) {
		out := opts.Stderr
		if out == nil {
			out = os.Stderr
		}
		warn.Print(out, warn.Warning{Message: fmt.Sprintf("the saved Cursor chat ID %q is not one Cursor can resume, so this run starts a new chat", chatID)})
		chatID = ""
	}

	return &cursorSession{
		ctx:       ctx,
		cursorBin: cursorBin,
		chatID:    chatID,
		opts:      opts,
	}, nil
}

// cursorSession holds the resumable chat state across per-turn subprocesses.
type cursorSession struct {
	// ctx ends the run: cancelling it stops the turn in flight.
	ctx       context.Context
	cursorBin string
	chatID    string
	opts      StartOptions
	pending   string // message queued for the next Next() call
}

// ResumeToken returns the cursor chat ID once known: the one resumed, or the
// one the first turn's events reported.
func (s *cursorSession) ResumeToken() string { return s.chatID }

// Send queues the user message for the next subprocess invocation.
func (s *cursorSession) Send(msg string) error {
	s.pending = msg
	return nil
}

// Next spawns a cursor subprocess for the pending message, collects its output,
// and returns the completed assistant turn. Returns io.EOF if cursor exits with
// no output (should not happen in normal flow).
func (s *cursorSession) Next() (Turn, error) {
	if s.pending == "" {
		return Turn{}, fmt.Errorf("cursor: Next called without a prior Send")
	}
	msg := s.pending
	s.pending = ""

	args := buildCursorArgs(s.opts, s.chatID, msg)

	cmd, cleanup, err := workerCommand(s.ctx, s.opts, cursorSrtPolicy, s.cursorBin, args)
	if err != nil {
		return Turn{}, err
	}
	defer cleanup()
	confineWorker(cmd)
	if s.opts.WorktreeDir != "" {
		cmd.Dir = s.opts.WorktreeDir
	}
	cmd.Env = workerEnvFor(s.opts.Env)
	tail := &stderrTail{}
	cmd.Stderr = stderrSink(s.opts.Stderr, tail)

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return Turn{}, fmt.Errorf("cursor stdout pipe: %w", err)
	}
	if err := startWorker(cmd); err != nil {
		return Turn{}, fmt.Errorf("starting cursor: %w", err)
	}

	turn, chatID, parseErr := parseCursorOutput(stdoutPipe)
	waitErr := cmd.Wait()

	// Kept from a failed turn too: the chat exists, and a resume goes back to it.
	if chatID != "" {
		s.chatID = chatID
	}

	if parseErr != nil && parseErr != io.EOF {
		return Turn{}, parseErr
	}
	if turn.Content == "" {
		// No answer. A non-zero exit is cursor refusing or failing, and its
		// stderr says why; a clean one is io.EOF.
		return Turn{}, exitedWorkerError("cursor", waitErr, tail)
	}
	return turn, nil
}

// buildCursorArgs constructs the arguments for one turn of Cursor's CLI, in
// its documented headless form (cursor.com/docs/cli/headless and
// cursor.com/docs/cli/reference/parameters). The binary is the CLI itself, so
// there is no leading "agent" subcommand: that is the editor launcher's
// "cursor agent" form.
func buildCursorArgs(opts StartOptions, chatID, msg string) []string {
	args := []string{
		"--print",
		"--output-format", "stream-json",
	}
	if opts.WorktreeDir != "" {
		args = append(args, "--workspace", opts.WorktreeDir)
	}
	args = append(args, workspaceArgs(vendorCursor, opts.Workspace)...)
	args = append(args, opts.ToolDenyArgs...)
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	// cursor has no edits-only mode, so validateAutoApprove admits only "all"
	// here. --force allows commands "unless explicitly denied", so a deny list
	// in the project's .cursor/cli.json still applies.
	args = append(args, permissionArgs(vendorCursor, opts, args)...)
	if chatID != "" {
		args = append(args, "--resume", chatID)
	}
	// Pass the user message as the final positional argument.
	return append(args, msg)
}

// Close is a no-op for Cursor — subprocesses are short-lived per-turn.
func (s *cursorSession) Close() error { return nil }

// cursor stream-json output shapes (same wire format as Claude Code).
// IsError and Result mark a turn cursor itself reports as failed; Result is
// held raw so a field of an unexpected type cannot drop the result event.
//
// Model is on the system init event, the only one that names the model:
// cursor's documented stream-json output gives a display name there, such as
// "Claude 4 Sonnet", and neither assistant messages nor the result carry one.
type cursorOutputEvent struct {
	Type      string           `json:"type"`
	Subtype   string           `json:"subtype,omitempty"`
	SessionID string           `json:"session_id,omitempty"`
	Model     string           `json:"model,omitempty"`
	Message   *cursorOutputMsg `json:"message,omitempty"`
	Usage     *cursorUsage     `json:"usage,omitempty"`
	IsError   bool             `json:"is_error,omitempty"`
	Result    json.RawMessage  `json:"result,omitempty"`
}

type cursorOutputMsg struct {
	Role    string          `json:"role"`
	Content []cursorContent `json:"content"`
	Usage   *cursorUsage    `json:"usage,omitempty"`
}

type cursorContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// cursorUsage is the result event's usage, in cursor-agent's camelCase names
// (live on 2026.11.22). Its reasoningTokens is not decoded.
type cursorUsage struct {
	InputTokens  int64 `json:"inputTokens"`
	OutputTokens int64 `json:"outputTokens"`
	CacheTokens  int64 `json:"cacheReadTokens,omitempty"`
	// The cache-write total. A pointer, so its absence is not a zero.
	CacheCreationTokens *int64 `json:"cacheWriteTokens,omitempty"`
}

// add sums the record into turn's usage.
func (u *cursorUsage) add(turn *Turn) {
	turn.UsageReported = true
	turn.Usage.InputTokens += u.InputTokens
	turn.Usage.OutputTokens += u.OutputTokens
	turn.Usage.CacheTokens += u.CacheTokens
	if u.CacheCreationTokens != nil {
		turn.CacheCreationReported = true
		turn.Usage.CacheCreationTokens += *u.CacheCreationTokens
	}
}

// parseCursorOutput reads stream-json events from a single Cursor subprocess
// run, and returns the chat ID they name, "" if they name none.
func parseCursorOutput(r io.Reader) (Turn, string, error) {
	var turn Turn
	var chatID string
	var contentBuf bytes.Buffer

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 2<<20), 2<<20)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var ev cursorOutputEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		if ev.SessionID != "" {
			chatID = ev.SessionID
		}

		switch ev.Type {
		case "system":
			// One process per turn, so the model is this turn's process's.
			if m := strings.TrimSpace(ev.Model); ev.Subtype == "init" && m != "" {
				turn.Model = m
			}

		case "assistant":
			if ev.Message != nil {
				for _, block := range ev.Message.Content {
					if block.Type == "text" {
						contentBuf.WriteString(block.Text)
					}
				}
				if ev.Message.Usage != nil {
					ev.Message.Usage.add(&turn)
				}
			}

		case "result":
			if ev.Usage != nil {
				ev.Usage.add(&turn)
			}
			turn.Content = contentBuf.String()
			if ev.IsError {
				return Turn{}, chatID, &WorkerError{
					Backend: "cursor",
					Message: firstNonBlank(rawString(ev.Result), turn.Content, "turn failed"),
				}
			}
			// cursor's usage, when it reports any, carries cacheReadTokens.
			// It reports no cost.
			turn.CacheReported = turn.UsageReported
			return turn, chatID, nil
		}
	}

	if err := scanner.Err(); err != nil {
		return Turn{}, chatID, fmt.Errorf("reading cursor output: %w", err)
	}
	turn.Content = contentBuf.String()
	return turn, chatID, io.EOF
}
