package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const (
	evHookOK  = `{"type":"system","subtype":"hook_response","hook_event":"UserPromptSubmit","outcome":"success","exit_code":0}`
	evHookBad = `{"type":"system","subtype":"hook_response","hook_event":"UserPromptSubmit","outcome":"error","exit_code":2}`
	evInit    = `{"type":"system","subtype":"init","permissionMode":"acceptEdits"}`
	evTool    = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Write","input":{}}]}}`
	evText    = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"hi"}]}}`
	evResult  = `{"type":"result","subtype":"success","is_error":false,"result":"the answer"}`
)

func runStream(t *testing.T, expected string, events ...string) (out string, killed bool, err error) {
	t.Helper()
	var buf bytes.Buffer
	err = claudeStreamFilter(expected, "edits", &buf)(strings.NewReader(strings.Join(events, "\n")+"\n"), func() { killed = true })
	return buf.String(), killed, err
}

// A normal run reads as text: the answer, as `claude -p` prints it.
func TestClaudeStream_NormalRunRendersTheAnswer(t *testing.T) {
	out, killed, err := runStream(t, "acceptEdits", evHookOK, evInit, evText, evTool, evResult)
	if err != nil || killed || out != "the answer\n" {
		t.Errorf("out %q killed %v err %v", out, killed, err)
	}
}

// With no UserPromptSubmit hook response (hooks switched off) the session is
// refused before its first tool runs, and prints no answer.
func TestClaudeStream_NoHookResponseIsRefusedBeforeAnyTool(t *testing.T) {
	out, killed, err := runStream(t, "acceptEdits", evInit, evTool, evResult)
	if !errors.Is(err, errNoHookResponse) || !killed || out != "" {
		t.Errorf("out %q killed %v err %v", out, killed, err)
	}
	// A hook that did not succeed counts as no response.
	if _, killed, err := runStream(t, "acceptEdits", evHookBad, evInit, evTool); !errors.Is(err, errNoHookResponse) || !killed {
		t.Errorf("a failed hook: killed %v err %v", killed, err)
	}
	// A session that finishes without using a tool is refused too: the check never ran.
	out, killed, err = runStream(t, "acceptEdits", evInit, evText, evResult)
	if !errors.Is(err, errNoHookResponse) || out != "" {
		t.Errorf("no tools: out %q killed %v err %v", out, killed, err)
	}
}

// An init that reports another mode is refused and the session killed.
func TestClaudeStream_MismatchedInitIsRefused(t *testing.T) {
	out, killed, err := runStream(t, "plan", evHookOK, evInit, evTool, evResult)
	if err == nil || !strings.Contains(err.Error(), `started in "acceptEdits"`) || !killed || out != "" {
		t.Errorf("out %q killed %v err %v", out, killed, err)
	}
}

func TestWithClaudeStream(t *testing.T) {
	got, err := withClaudeStream([]string{"-p", "hi"})
	if err != nil || strings.Join(got, " ") != "--output-format stream-json --verbose --include-hook-events -p hi" {
		t.Errorf("%q %v", got, err)
	}
	for _, own := range []string{"--output-format", "--output-format=json", "--input-format=stream-json"} {
		if _, err := withClaudeStream([]string{own}); err == nil || !strings.Contains(err.Error(), "refusing to run") {
			t.Errorf("%s accepted", own)
		}
	}
}

// A plain question-and-answer run that had a successful UserPromptSubmit hook
// response but used no tool is not refused: only a run with no successful hook
// response is.
func TestClaudeStream_AnswerWithoutAToolIsRenderedWhenTheHookRan(t *testing.T) {
	out, killed, err := runStream(t, "acceptEdits", evHookOK, evInit, evText, evResult)
	if err != nil || killed || out != "the answer\n" {
		t.Errorf("out %q killed %v err %v", out, killed, err)
	}
}

// A permission_denied event, and the result's permission_denials, are one
// plain line for one denial (matched on tool_use_id): the answer stays the
// delegate's own, with no raw event JSON and no session id. The event has the
// live shape (Claude Code 2.1.341): tool_use_id and message, no tool_input.
func TestClaudeStream_PermissionDeniedIsOnePlainLine(t *testing.T) {
	denied := `{"type":"system","subtype":"permission_denied","session_id":"b14c1ec8-2372-413d-ab7f-c481cd77c9c9","tool_name":"WebFetch","tool_use_id":"toolu_01A","message":"fetching example.com needs approval."}`
	result := `{"type":"result","subtype":"success","is_error":false,"result":"I could not fetch it.","session_id":"b14c1ec8-2372-413d-ab7f-c481cd77c9c9","permission_denials":[{"tool_name":"WebFetch","tool_use_id":"toolu_01A","tool_input":{"url":"https://example.com/a"}}]}`
	out, killed, err := runStream(t, "acceptEdits", evHookOK, evInit, evTool, denied, result)
	want := "I could not fetch it.\nPermission denied: WebFetch (https://example.com/a) was refused at permission level \"edits\"; level \"all\" would allow it.\n"
	if err != nil || killed || out != want {
		t.Errorf("out %q want %q killed %v err %v", out, want, killed, err)
	}
	if strings.Contains(out, "session_id") || strings.Contains(out, "b14c1ec8") || strings.Contains(out, "{") || strings.Contains(out, "acceptEdits") {
		t.Errorf("reply leaks event JSON, a session id or Claude's mode word: %q", out)
	}
	// Two refusals with different ids are two lines.
	d2 := strings.Replace(denied, "toolu_01A", "toolu_01B", 1)
	out, _, _ = runStream(t, "acceptEdits", evHookOK, evInit, evTool, denied, d2, evResult)
	if strings.Count(out, "Permission denied:") != 2 {
		t.Errorf("two denials: %q", out)
	}
}

// The line names the narrowest level that would allow the refused action: a
// file edit needs edits, a command needs all, and nothing is named at all.
func TestDenialLine_NamesTheAllowingLevel(t *testing.T) {
	in := json.RawMessage(`{"file_path":"a.txt"}`)
	for _, c := range []struct{ tool, level, want string }{
		{"Write", "none", `Permission denied: Write (a.txt) was refused at permission level "none"; level "edits" would allow it.`},
		// Claude Code is never offered Bash at none or edits (--disallowedTools
		// Bash), so this case is reached only by the other vendors' commands,
		// which share this classification.
		{"Bash", "none", `Permission denied: Bash (a.txt) was refused at permission level "none"; level "all" would allow it.`},
		{"Write", "edits", `Permission denied: Write (a.txt) was refused at permission level "edits".`},
		{"Bash", "all", `Permission denied: Bash (a.txt) was refused at permission level "all".`},
	} {
		if got := denialLine(c.tool, in, c.level); got != c.want {
			t.Errorf("%s at %s: %q want %q", c.tool, c.level, got, c.want)
		}
	}
}
