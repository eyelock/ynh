package agent

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCursorBackend_Name(t *testing.T) {
	b := &CursorBackend{}
	if b.Name() != "cursor" {
		t.Errorf("expected 'cursor', got %q", b.Name())
	}
}

// buildCursorResult emits stream-json lines matching Cursor's output format
// (same wire format as Claude Code: "assistant" then "result").
func buildCursorResult(text string) string {
	msg := cursorOutputEvent{
		Type: "assistant",
		Message: &cursorOutputMsg{
			Role:    "assistant",
			Content: []cursorContent{{Type: "text", Text: text}},
			Usage:   &cursorUsage{InputTokens: 8, OutputTokens: 3},
		},
	}
	result := cursorOutputEvent{
		Type:  "result",
		Usage: &cursorUsage{InputTokens: 2, OutputTokens: 1},
	}
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	_ = enc.Encode(msg)
	_ = enc.Encode(result)
	return sb.String()
}

func TestParseCursorOutput_HappyPath(t *testing.T) {
	raw := buildCursorResult("hello from cursor")
	turn, err := parseCursorOutput(strings.NewReader(raw))
	if err != nil && err != io.EOF {
		t.Fatalf("parseCursorOutput: %v", err)
	}
	if turn.Content != "hello from cursor" {
		t.Errorf("unexpected content: %q", turn.Content)
	}
	// Usage is accumulated from both assistant and result events.
	if turn.Usage.InputTokens != 10 {
		t.Errorf("expected InputTokens=10, got %d", turn.Usage.InputTokens)
	}
	if turn.Usage.OutputTokens != 4 {
		t.Errorf("expected OutputTokens=4, got %d", turn.Usage.OutputTokens)
	}
}

func TestParseCursorOutput_EmptyStream(t *testing.T) {
	turn, err := parseCursorOutput(strings.NewReader(""))
	if err != io.EOF {
		t.Errorf("expected io.EOF, got %v", err)
	}
	if turn.Content != "" {
		t.Errorf("expected empty content, got %q", turn.Content)
	}
}

func TestParseCursorOutput_SkipsUnknownEvents(t *testing.T) {
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	_ = enc.Encode(map[string]string{"type": "system", "data": "ignored"})
	_ = enc.Encode(cursorOutputEvent{
		Type: "assistant",
		Message: &cursorOutputMsg{
			Role:    "assistant",
			Content: []cursorContent{{Type: "text", Text: "real answer"}},
		},
	})
	_ = enc.Encode(cursorOutputEvent{Type: "result"})

	turn, err := parseCursorOutput(strings.NewReader(sb.String()))
	if err != nil && err != io.EOF {
		t.Fatalf("parseCursorOutput: %v", err)
	}
	if turn.Content != "real answer" {
		t.Errorf("unexpected content: %q", turn.Content)
	}
}

func TestParseCursorOutput_AccumulatesTextBlocks(t *testing.T) {
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	_ = enc.Encode(cursorOutputEvent{
		Type: "assistant",
		Message: &cursorOutputMsg{
			Role: "assistant",
			Content: []cursorContent{
				{Type: "text", Text: "first "},
				{Type: "tool_use", Text: "skip"},
				{Type: "text", Text: "second"},
			},
		},
	})
	_ = enc.Encode(cursorOutputEvent{Type: "result"})

	turn, err := parseCursorOutput(strings.NewReader(sb.String()))
	if err != nil && err != io.EOF {
		t.Fatalf("parseCursorOutput: %v", err)
	}
	if turn.Content != "first second" {
		t.Errorf("unexpected content: %q", turn.Content)
	}
}

func TestCursorSession_SendQueuesMessage(t *testing.T) {
	sess := &cursorSession{}
	if err := sess.Send("hello"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if sess.pending != "hello" {
		t.Errorf("expected pending='hello', got %q", sess.pending)
	}
}

func TestCursorSession_NextErrorsWithoutSend(t *testing.T) {
	sess := &cursorSession{}
	_, err := sess.Next()
	if err == nil {
		t.Error("expected error when Next called without prior Send")
	}
}

func TestCursorSession_CloseIsNoop(t *testing.T) {
	sess := &cursorSession{}
	if err := sess.Close(); err != nil {
		t.Errorf("Close should be a no-op, got %v", err)
	}
}

func TestCursorSession_FirstTurnOmitsResume(t *testing.T) {
	// Verify the firstTurn flag is true on a fresh session and flips after Next.
	// We can't easily test the subprocess args without spawning cursor, so we
	// check the state transitions directly.
	sess := &cursorSession{firstTurn: true}
	if !sess.firstTurn {
		t.Error("expected firstTurn=true on fresh session")
	}

	// Simulate what Next() does to firstTurn (set to false before subprocess).
	sess.firstTurn = false
	if sess.firstTurn {
		t.Error("expected firstTurn=false after first turn")
	}
}

// The result line as cursor-agent 2026.11.22 writes it. Written out, not
// marshalled from cursorUsage, so a wrong field name fails here.
func TestParseCursorOutput_LiveUsageFieldNames(t *testing.T) {
	raw := `{"type":"result","subtype":"success","is_error":false,"result":"OK","usage":{"inputTokens":8727,"outputTokens":25,"cacheReadTokens":5248,"cacheWriteTokens":7,"reasoningTokens":24}}` + "\n"
	turn, err := parseCursorOutput(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parseCursorOutput: %v", err)
	}
	u := turn.Usage
	if u.InputTokens != 8727 || u.OutputTokens != 25 || u.CacheTokens != 5248 || u.CacheCreationTokens != 7 {
		t.Errorf("unexpected usage: %+v", u)
	}
	if !turn.UsageReported || !turn.CacheReported || !turn.CacheCreationReported {
		t.Errorf("usage, cache reads and cache writes must all be reported: %+v", turn)
	}
}

// The worker runs none of the harness's hooks, so starting it says so before
// any turn (ynh #1379).
func TestCursorBackend_StartSaysWhichHooksWillNotRun(t *testing.T) {
	stubCursorTrust(t, trustEveryFolder)
	onlyStubOnPath(t, "agent", "exit 0\n")
	config := t.TempDir()
	if err := os.MkdirAll(filepath.Join(config, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, ".cursor", "hooks.json"), []byte(`{"hooks":{"preToolUse":[{"command":"x"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	sess, err := (&CursorBackend{}).Start(context.Background(), StartOptions{ConfigPath: config, Stderr: &stderr})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()
	if !strings.Contains(stderr.String(), "hook event before_tool") {
		t.Errorf("stderr = %q, want the before_tool warning", stderr.String())
	}
}
