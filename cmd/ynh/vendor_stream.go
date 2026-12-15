package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

// A one-shot Codex, Copilot CLI or OpenCode run at none or edits is read as
// the vendor's own JSON event stream, so that ynh can report what the vendor
// refused, as it does for Claude Code (ynh #1227). Their plain text output
// carries no refusal: Codex says only that "approval request failed" on
// stderr, and Copilot and OpenCode leave it to the model's own words. ynh
// renders the answer itself, so the output still reads as text, followed by one
// line for each refusal, the same line Claude Code's has.
//
// At all nothing is refused, so those runs are left as they are.

// vendorStreamArgs is what puts a vendor's one-shot run on its JSON stream, by
// adapter name, and the flag a caller may not pass in its place.
var vendorStreamArgs = map[string]struct {
	args    []string
	refused []string
}{
	"codex":    {[]string{"--json"}, []string{"--json", "--output-schema", "-o", "--output-last-message"}},
	"copilot":  {[]string{"--output-format", "json"}, []string{"--output-format", "--stream"}},
	"opencode": {[]string{"--format", "json"}, []string{"--format"}},
}

// hasVendorStream reports whether the vendor's refusals are read from a stream.
func hasVendorStream(vendorName string) bool {
	_, ok := vendorStreamArgs[vendorName]
	return ok
}

// withVendorStream returns vendorArgs with the vendor's JSON stream flags
// added. A caller who passed its own output flag is refused: ynh needs the
// stream.
func withVendorStream(vendorName string, vendorArgs []string) ([]string, error) {
	v, ok := vendorStreamArgs[vendorName]
	if !ok {
		return vendorArgs, nil
	}
	for _, a := range vendorArgs {
		for _, f := range v.refused {
			if a == f || strings.HasPrefix(a, f+"=") {
				return nil, fmt.Errorf("refusing to run: %s is passed, but ynh reads a one-shot %s run as a stream to report what it refused and renders the answer itself; remove it", a, vendorName)
			}
		}
	}
	return append(slices.Clone(v.args), vendorArgs...), nil
}

// vendorStreamFilter returns the reader of a vendor's JSON stream for a run at
// level: it writes the answer as text and one refusal line after it for each
// refused tool call.
func vendorStreamFilter(vendorName, level string, out io.Writer) func(io.Reader, func()) error {
	return func(r io.Reader, _ func()) error {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 1<<20), 1<<26)
		var s vendorRun
		for sc.Scan() {
			line := sc.Bytes()
			if !json.Valid(line) {
				// Not an event: pass it through, so nothing is lost.
				_, _ = fmt.Fprintln(out, string(line))
				continue
			}
			switch vendorName {
			case "codex":
				s.codex(line, level)
			case "copilot":
				s.copilot(line, level)
			case "opencode":
				s.opencode(line, level)
			}
		}
		if err := sc.Err(); err != nil {
			return err
		}
		return s.render(out)
	}
}

// vendorRun is what one vendor stream has said so far.
type vendorRun struct {
	answer string
	// fallback is the last message of another phase, used when none is the answer.
	fallback string
	errs     []string
	denials  []string
	seen     map[string]bool // refusal lines already added (a tool call is one refusal)
	// opencode's answer is the text of its last step.
	stepText []string
	// copilot's tool calls by id, kept from start to end for the input.
	tools map[string]toolCall
}

// opencodeDenied is how OpenCode words a refused tool call: the whole output
// or error starts with it, so a file a tool read that holds those words is not one.
var opencodeDenied = regexp.MustCompile(`(?i)^\s*(?:error: )?permission denied: ([A-Za-z_][\w.-]*)`)

// opencodeAskRejected is how OpenCode words an ask that a one-shot run rejects
// at once: the none and edits mappings set the denied tools to "ask" so that
// OpenCode offers them and then refuses them.
var opencodeAskRejected = regexp.MustCompile(`(?i)cannot ask the user for permission`)

func (s *vendorRun) deny(id, tool string, input json.RawMessage, level string) {
	line := denialLine(tool, input, level)
	if id == "" {
		id = line
	}
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	if s.seen[id] {
		return
	}
	s.seen[id] = true
	s.denials = append(s.denials, line)
}

func (s *vendorRun) render(out io.Writer) error {
	if s.answer == "" && len(s.stepText) == 0 {
		s.answer = s.fallback
	}
	if len(s.stepText) > 0 {
		s.answer = strings.Join(s.stepText, "\n")
	}
	if s.answer != "" {
		if _, err := fmt.Fprintln(out, s.answer); err != nil {
			return err
		}
	}
	for _, e := range s.errs {
		if _, err := fmt.Fprintln(out, e); err != nil {
			return err
		}
	}
	for _, d := range s.denials {
		if _, err := fmt.Fprintln(out, d); err != nil {
			return err
		}
	}
	return nil
}

// jsonInput makes {"key": value} of a string, as the tool input denialLine reads.
func jsonInput(key, value string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{key: value})
	return b
}

// codex reads one `codex exec --json` event. A command or a file change that
// ends "failed" with no exit code never ran: the approval request it needed was
// rejected, because a one-shot run asks no one.
func (s *vendorRun) codex(line []byte, level string) {
	var ev struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
		Item struct {
			ID       string `json:"id"`
			Type     string `json:"type"`
			Text     string `json:"text"`
			Phase    string `json:"phase"`
			Command  string `json:"command"`
			Status   string `json:"status"`
			ExitCode *int   `json:"exit_code"`
			Changes  []struct {
				Path string `json:"path"`
			} `json:"changes"`
		} `json:"item"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	switch ev.Type {
	case "error":
		s.errs = append(s.errs, "Error: "+ev.Message)
	case "turn.failed":
		if ev.Error.Message != "" {
			s.errs = append(s.errs, "Error: "+ev.Error.Message)
		}
	case "item.completed":
		it := ev.Item
		switch {
		case it.Type == "agent_message":
			// The final answer is the last message; commentary before a tool call
			// is not printed by `codex exec` either.
			if it.Phase == "" || it.Phase == "final_answer" {
				s.answer = it.Text
			} else if s.answer == "" {
				s.fallback = it.Text
			}
		case it.Type == "command_execution" && it.Status == "failed" && it.ExitCode == nil:
			s.deny(it.ID, "Bash", jsonInput("command", it.Command), level)
		case it.Type == "file_change" && it.Status == "failed":
			path := ""
			if len(it.Changes) > 0 {
				path = it.Changes[0].Path
			}
			s.deny(it.ID, "file_change", jsonInput("path", path), level)
		}
	}
}

// copilot reads one `copilot --output-format json` event. A tool that ends
// unsuccessful with the code "denied", or the words "Permission to run this
// tool was denied", was refused by a --deny-tool rule.
func (s *vendorRun) copilot(line []byte, level string) {
	var ev struct {
		Type string `json:"type"`
		Data struct {
			ToolCallID string          `json:"toolCallId"`
			ToolName   string          `json:"toolName"`
			Arguments  json.RawMessage `json:"arguments"`
			Success    *bool           `json:"success"`
			Content    string          `json:"content"`
			Phase      string          `json:"phase"`
			Error      struct {
				Message string `json:"message"`
				Code    string `json:"code"`
			} `json:"error"`
			Result struct {
				Content string `json:"content"`
			} `json:"result"`
		} `json:"data"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	d := ev.Data
	switch ev.Type {
	case "assistant.message":
		if d.Phase == "final_answer" || (d.Phase == "" && d.Content != "") {
			s.answer = d.Content
		}
	case "tool.execution_start":
		if s.tools == nil {
			s.tools = map[string]toolCall{}
		}
		s.tools[d.ToolCallID] = toolCall{d.ToolName, d.Arguments}
	case "tool.execution_complete":
		if d.Success != nil && *d.Success {
			return
		}
		msg := d.Error.Message + " " + d.Result.Content
		if d.Error.Code != "denied" && !strings.Contains(msg, "denied") {
			return
		}
		t := s.tools[d.ToolCallID]
		s.deny(d.ToolCallID, copilotToolName(t.name), copilotInput(t.args), level)
	}
}

// toolCall is a tool's name and arguments, kept from its start to its end.
type toolCall struct {
	name string
	args json.RawMessage
}

// copilotToolName is the tool a refusal names: Copilot calls its shell tool
// bash and a file edit apply_patch, create or edit.
func copilotToolName(n string) string {
	if n == "" {
		return "a tool call"
	}
	return n
}

// copilotInput reads Copilot's arguments, which are an object for most tools
// and a patch text for apply_patch, as the input denialLine shows.
func copilotInput(args json.RawMessage) json.RawMessage {
	var text string
	if json.Unmarshal(args, &text) == nil {
		for _, l := range strings.Split(text, "\n") {
			for _, p := range []string{"*** Add File: ", "*** Update File: ", "*** Delete File: "} {
				if rest, ok := strings.CutPrefix(l, p); ok {
					return jsonInput("path", strings.TrimSpace(rest))
				}
			}
		}
		return nil
	}
	return args
}

// opencode reads one `opencode run --format json` event. A tool call that
// ends in an error or output of "Permission denied: <tool>", or in the error
// "This non-interactive run cannot ask the user for permission, so the request
// was rejected", was refused by the run's permission block. The answer is the text of the last step.
func (s *vendorRun) opencode(line []byte, level string) {
	var ev struct {
		Type string `json:"type"`
		Part struct {
			ID    string `json:"id"`
			Text  string `json:"text"`
			Tool  string `json:"tool"`
			State struct {
				Status string          `json:"status"`
				Input  json.RawMessage `json:"input"`
				Output json.RawMessage `json:"output"`
				Error  json.RawMessage `json:"error"`
			} `json:"state"`
		} `json:"part"`
	}
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	switch ev.Type {
	case "step_start":
		if len(s.stepText) > 0 {
			s.answer = strings.Join(s.stepText, "\n")
		}
		s.stepText = nil
	case "text":
		if t := strings.TrimSpace(ev.Part.Text); t != "" {
			s.stepText = append(s.stepText, t)
		}
	case "tool_use":
		st := ev.Part.State
		for _, raw := range []json.RawMessage{st.Error, st.Output} {
			var text string
			if json.Unmarshal(raw, &text) != nil {
				continue
			}
			if m := opencodeDenied.FindStringSubmatch(text); m != nil {
				tool := m[1]
				s.deny(ev.Part.ID, tool, st.Input, level)
				return
			}
			if opencodeAskRejected.MatchString(text) && ev.Part.Tool != "" {
				s.deny(ev.Part.ID, ev.Part.Tool, st.Input, level)
				return
			}
		}
	}
}
