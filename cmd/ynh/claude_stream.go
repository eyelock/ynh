package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/permission"
)

// A one-shot Claude Code run is read as a stream (--output-format stream-json
// --verbose --include-hook-events) so that ynh itself can see that the
// opened-mode check ran: with hooks switched off (disableAllHooks, or by
// policy) a hook never runs and a hook-only check would pass silently. ynh
// requires a successful UserPromptSubmit hook response before the first tool
// use, checks the mode init reports, and renders the answer itself, so normal
// output still reads as text (ynh #1058, ynw-yy4id).

// claudeStreamArgs are the flags that put a one-shot run on the stream.
var claudeStreamArgs = []string{"--output-format", "stream-json", "--verbose", "--include-hook-events"}

// withClaudeStream returns vendorArgs with the stream flags added. A caller
// who passed its own --output-format is refused: ynh needs the stream.
func withClaudeStream(vendorArgs []string) ([]string, error) {
	for _, a := range vendorArgs {
		if a == "--output-format" || strings.HasPrefix(a, "--output-format=") || a == "--input-format" || strings.HasPrefix(a, "--input-format=") {
			return nil, fmt.Errorf("refusing to run: %s is passed, but ynh reads a one-shot Claude Code run as a stream to check the mode it opened in and renders the answer itself; remove it", a)
		}
	}
	return append(slices.Clone(claudeStreamArgs), vendorArgs...), nil
}

// errNoHookResponse is why a session was refused: the opened-mode hook did not
// run, so nothing checked the mode it opened in.
var errNoHookResponse = errors.New("the opened-mode check did not run: no successful UserPromptSubmit hook response was seen before the session used a tool or finished (hooks may be switched off by disableAllHooks or by policy), so the session was stopped")

// claudeStreamEvent is the part of a stream event ynh reads.
type claudeStreamEvent struct {
	Type           string `json:"type"`
	Subtype        string `json:"subtype"`
	HookEvent      string `json:"hook_event"`
	Outcome        string `json:"outcome"`
	PermissionMode string `json:"permissionMode"`
	IsError        bool   `json:"is_error"`
	Result         string `json:"result"`
	Message        struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	// ToolName and ToolInput are on a permission_denied event: what was refused.
	// The live event carries tool_use_id and message but no tool_input; the
	// result's permission_denials carries the input, under the same tool_use_id.
	ToolName  string          `json:"tool_name"`
	ToolUseID string          `json:"tool_use_id"`
	ToolInput json.RawMessage `json:"tool_input"`
	// Denials is the result event's permission_denials.
	Denials []struct {
		ToolName  string          `json:"tool_name"`
		ToolUseID string          `json:"tool_use_id"`
		ToolInput json.RawMessage `json:"tool_input"`
	} `json:"permission_denials"`
}

// isDenial reports whether the event is a permission_denied one (as a type,
// a subtype or a hook event name).
func (e claudeStreamEvent) isDenial() bool {
	for _, v := range []string{e.Type, e.Subtype, e.HookEvent} {
		if strings.EqualFold(strings.ReplaceAll(v, "_", ""), "permissiondenied") {
			return true
		}
	}
	return false
}

// denialLine is the one plain line that reports a refusal: what was refused
// and at which ynh permission level (none, edits or all). It carries nothing else of the event, so no
// vendor JSON and no session id reach the reply.
func denialLine(tool string, input json.RawMessage, level string) string {
	what := strings.TrimSpace(tool)
	if what == "" {
		what = "a tool call"
	}
	var in map[string]any
	if json.Unmarshal(input, &in) == nil {
		for _, k := range []string{"command", "file_path", "path", "url", "pattern"} {
			if v, ok := in[k].(string); ok && strings.TrimSpace(v) != "" {
				what += " (" + strings.Join(strings.Fields(v), " ") + ")"
				break
			}
		}
	}
	if level == "" {
		return "Permission denied: " + what + " was refused."
	}
	return fmt.Sprintf("Permission denied: %s was refused at permission level %q%s.", what, level, allowingLevel(tool, level))
}

// allowingLevel names the narrowest permission level that would allow the
// refused tool call, as "; level \"edits\" would allow it", or "" when the
// run's level is unknown or already the widest. A file edit needs edits, and
// anything else (a command, a fetch, an unknown tool) needs all.
func allowingLevel(tool, level string) string {
	cur, err := permission.Parse(level)
	if err != nil {
		return ""
	}
	need := permission.All
	if isEditTool(tool) {
		need = permission.Edits
	}
	if !cur.Narrower(need) {
		return ""
	}
	return fmt.Sprintf("; level %q would allow it", string(need))
}

// isEditTool reports whether a vendor's tool name is a file edit, which the
// edits level allows: Claude Code's Write and Edit, Codex's file_change,
// Copilot CLI's apply_patch and create, OpenCode's write and patch.
func isEditTool(tool string) bool {
	switch strings.ToLower(strings.TrimSpace(tool)) {
	case "write", "edit", "multiedit", "notebookedit", "file_change", "apply_patch", "patch", "create", "str_replace", "str_replace_editor", "insert":
		return true
	}
	return false
}

// usesTool reports whether an assistant event asks to run a tool.
func (e claudeStreamEvent) usesTool() bool {
	if e.Type != "assistant" {
		return false
	}
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(e.Message.Content, &blocks) != nil {
		return false
	}
	for _, b := range blocks {
		if b.Type == "tool_use" {
			return true
		}
	}
	return false
}

// claudeStreamFilter reads a one-shot Claude Code session's stream and writes
// its answer to out as text, as `claude -p` does. It stops the session (kill)
// and returns an error when the session's init reports a mode other than
// expected, or when a tool is about to be used, or the session ends, without a
// successful UserPromptSubmit hook response. The answer is written only once
// the session has been verified, so a refused session prints none.
//
// expected is Claude's --permission-mode word, checked against the init; level
// is ynh's permission level (none, edits or all), named in a denial line.
func claudeStreamFilter(expected, level string, out io.Writer) func(io.Reader, func()) error {
	return func(r io.Reader, kill func()) error {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 1<<20), 1<<26)
		hookOK := false
		var answer *claudeStreamEvent
		// One refusal is one line: the event and the result's entry for the
		// same tool_use_id are one denial, and the later one (the result's,
		// which carries the input) names it more fully.
		type denial struct{ id, line string }
		var denials []denial
		addDenial := func(id, l string) {
			for i, d := range denials {
				if (id != "" && d.id == id) || (id == "" && d.id == "" && d.line == l) {
					denials[i].line = l
					return
				}
			}
			denials = append(denials, denial{id, l})
		}
		for sc.Scan() {
			line := sc.Bytes()
			var ev claudeStreamEvent
			if !json.Valid(line) {
				// Not an event: pass it through, so nothing is lost.
				_, _ = fmt.Fprintln(out, string(line))
				continue
			}
			// A field of an unexpected shape (a message that is a string, say)
			// leaves the rest of the event filled in; an event is never
			// echoed as raw JSON.
			var typeErr *json.UnmarshalTypeError
			if err := json.Unmarshal(line, &ev); err != nil && !errors.As(err, &typeErr) {
				continue
			}
			switch {
			case ev.isDenial():
				addDenial(ev.ToolUseID, denialLine(ev.ToolName, ev.ToolInput, level))
			case ev.Type == "system" && ev.Subtype == "hook_response" && ev.HookEvent == "UserPromptSubmit" && ev.Outcome == "success":
				hookOK = true
			case ev.Type == "system" && ev.Subtype == "init":
				if err := permission.OpenedMismatch(expected, ev.PermissionMode); err != nil {
					kill()
					return err
				}
			case ev.usesTool():
				if !hookOK {
					kill()
					return errNoHookResponse
				}
			case ev.Type == "result":
				e := ev
				answer = &e
				for _, d := range ev.Denials {
					addDenial(d.ToolUseID, denialLine(d.ToolName, d.ToolInput, level))
				}
			}
		}
		if err := sc.Err(); err != nil {
			return err
		}
		if answer == nil {
			return nil // no answer to render; the child's own exit status stands
		}
		if !hookOK {
			return errNoHookResponse
		}
		if _, err := fmt.Fprintln(out, answer.Result); err != nil {
			return err
		}
		for _, d := range denials {
			if _, err := fmt.Fprintln(out, d.line); err != nil {
				return err
			}
		}
		return nil
	}
}
