package main

import (
	"bytes"
	"strings"
	"testing"
)

func runVendorStream(t *testing.T, vendorName, level string, events ...string) string {
	t.Helper()
	var buf bytes.Buffer
	if err := vendorStreamFilter(vendorName, level, &buf)(strings.NewReader(strings.Join(events, "\n")+"\n"), func() {}); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// Events recorded from codex-cli 0.177.1 at --sandbox read-only (ynh #1227).
func TestVendorStream_CodexNamesWhatItRefused(t *testing.T) {
	got := runVendorStream(t, "codex", "none",
		`{"type":"thread.started","thread_id":"t"}`,
		`{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"I will try.","phase":"commentary"}}`,
		`{"type":"item.started","item":{"id":"item_1","type":"command_execution","command":"/bin/zsh -lc \"printf 'hi' > made.txt\"","exit_code":null,"status":"in_progress"}}`,
		`{"type":"item.completed","item":{"id":"item_1","type":"command_execution","command":"/bin/zsh -lc \"printf 'hi' > made.txt\"","exit_code":null,"status":"failed"}}`,
		`{"type":"item.completed","item":{"id":"item_2","type":"file_change","changes":[{"path":"a.txt","kind":"add"}],"status":"failed"}}`,
		`{"type":"item.completed","item":{"id":"item_3","type":"agent_message","text":"It was refused.","phase":"final_answer"}}`,
		`{"type":"turn.completed"}`)
	want := "It was refused.\n" +
		"Permission denied: Bash (/bin/zsh -lc \"printf 'hi' > made.txt\") was refused at permission level \"none\"; level \"all\" would allow it.\n" +
		"Permission denied: file_change (a.txt) was refused at permission level \"none\"; level \"edits\" would allow it.\n"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

// A command that ran and failed (it has an exit code) is not a refusal.
func TestVendorStream_CodexACommandThatFailedIsNotARefusal(t *testing.T) {
	got := runVendorStream(t, "codex", "none",
		`{"type":"item.completed","item":{"id":"i","type":"command_execution","command":"false","exit_code":1,"status":"failed"}}`,
		`{"type":"item.completed","item":{"id":"j","type":"agent_message","text":"done"}}`)
	if got != "done\n" {
		t.Errorf("got %q", got)
	}
}

// Events recorded from GitHub Copilot CLI 1.0.125 with --deny-tool shell --deny-tool write.
func TestVendorStream_CopilotNamesWhatItRefused(t *testing.T) {
	got := runVendorStream(t, "copilot", "none",
		`{"type":"tool.execution_start","data":{"toolCallId":"c1","toolName":"bash","arguments":{"command":"printf 'hi' > made.txt"}}}`,
		`{"type":"tool.execution_complete","data":{"toolCallId":"c1","success":false,"result":{"content":"Permission to run this tool was denied due to the following rules: `+"`shell`"+`"}}}`,
		`{"type":"tool.execution_start","data":{"toolCallId":"c2","toolName":"apply_patch","arguments":"*** Begin Patch\n*** Add File: made.txt\n+hi\n*** End Patch\n"}}`,
		`{"type":"tool.execution_complete","data":{"toolCallId":"c2","success":false,"error":{"message":"Permission to run this tool was denied","code":"denied"}}}`,
		`{"type":"tool.execution_start","data":{"toolCallId":"c3","toolName":"bash","arguments":{"command":"false"}}}`,
		`{"type":"tool.execution_complete","data":{"toolCallId":"c3","success":false,"error":{"message":"exit 1","code":"failure"}}}`,
		`{"type":"assistant.message","data":{"content":"Refused.","phase":"final_answer","toolRequests":[]}}`)
	want := "Refused.\n" +
		"Permission denied: bash (printf 'hi' > made.txt) was refused at permission level \"none\"; level \"all\" would allow it.\n" +
		"Permission denied: apply_patch (made.txt) was refused at permission level \"none\"; level \"edits\" would allow it.\n"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

// Events recorded from opencode v2.5.1 with permission edit and bash denied.
func TestVendorStream_OpenCodeNamesWhatItRefused(t *testing.T) {
	got := runVendorStream(t, "opencode", "edits",
		`{"type":"step_start","part":{}}`,
		`{"type":"text","part":{"text":"Trying."}}`,
		`{"type":"tool_use","part":{"id":"p1","tool":"execute","state":{"status":"completed","input":{"code":"x"},"output":"Error: Permission denied: shell\n    at <program>:1:14"}}}`,
		`{"type":"tool_use","part":{"id":"p2","tool":"read","state":{"status":"completed","input":{"path":"o.txt"},"output":"Read file o.txt\n1: Error: Permission denied: shell"}}}`,
		`{"type":"step_finish","part":{}}`,
		`{"type":"step_start","part":{}}`,
		`{"type":"text","part":{"text":"It was refused."}}`,
		`{"type":"step_finish","part":{}}`)
	want := "It was refused.\nPermission denied: shell was refused at permission level \"edits\"; level \"all\" would allow it.\n"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

// A run with nothing refused reads as its answer alone, and a line that is
// not an event is passed through.
// Events recorded from opencode v2.5.1 with permission edit and bash set to
// "ask", which a one-shot run rejects at once.
func TestVendorStream_OpenCodeNamesAnAskItRejected(t *testing.T) {
	got := runVendorStream(t, "opencode", "none",
		`{"type":"step_start","part":{}}`,
		`{"type":"tool_use","part":{"id":"p1","tool":"write","state":{"status":"error","input":{"path":"a.txt","content":"hi"},"error":"This non-interactive run cannot ask the user for permission, so the request was rejected. Continue without this action."}}}`,
		`{"type":"tool_use","part":{"id":"p2","tool":"shell","state":{"status":"error","input":{"command":"ls ."},"error":"This non-interactive run cannot ask the user for permission, so the request was rejected. Continue without this action."}}}`,
		`{"type":"text","part":{"text":"Both were rejected."}}`,
		`{"type":"step_finish","part":{}}`)
	want := "Both were rejected.\n" +
		"Permission denied: write (a.txt) was refused at permission level \"none\"; level \"edits\" would allow it.\n" +
		"Permission denied: shell (ls .) was refused at permission level \"none\"; level \"all\" would allow it.\n"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestVendorStream_NoRefusalIsTheAnswerAlone(t *testing.T) {
	got := runVendorStream(t, "copilot", "none", `not json`,
		`{"type":"assistant.message","data":{"content":"ok","phase":"final_answer"}}`)
	if got != "not json\nok\n" {
		t.Errorf("got %q", got)
	}
}

func TestWithVendorStream(t *testing.T) {
	got, err := withVendorStream("codex", []string{"--sandbox", "read-only"})
	if err != nil || strings.Join(got, " ") != "--json --sandbox read-only" {
		t.Errorf("got %v %v", got, err)
	}
	if _, err := withVendorStream("opencode", []string{"--format=default"}); err == nil {
		t.Error("a caller's --format is refused")
	}
	if got, _ := withVendorStream("cursor", []string{"x"}); len(got) != 1 {
		t.Errorf("a vendor with no stream is unchanged: %v", got)
	}
}
