package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

// The stop hook tells a delegate session that its parent asked it to stop
// (docs/delegate-sessions.md, "Stopping a delegate"). ynh adds an after_tool
// and a before_prompt hook to a delegate's session (after_tool only on
// Cursor); each runs `ynh stop-hook`, which prints the stop message when the delegation record
// carries a stop request and nothing otherwise. The delegate also learns it
// from its ask_parent tool.

const (
	stopEventAfterTool    = "after_tool"
	stopEventBeforePrompt = "before_prompt"
)

// withStopHooks returns a copy of p whose hooks include the stop hooks, after
// the harness's own. p is not changed.
func withStopHooks(p *harness.Harness, exe, vendorName string) *harness.Harness {
	events := []string{stopEventAfterTool, stopEventBeforePrompt}
	// Cursor's CLI does not run beforeSubmitPrompt in print mode, and ynh
	// would warn about its own hook on every delegate (ynh #1528).
	if vendorName == "cursor" {
		events = []string{stopEventAfterTool}
	}
	cp := *p
	cp.Hooks = make(map[string][]plugin.HookEntry, len(p.Hooks)+2)
	for k, v := range p.Hooks {
		cp.Hooks[k] = slices.Clone(v)
	}
	for _, ev := range events {
		cp.Hooks[ev] = append(cp.Hooks[ev], plugin.HookEntry{Command: shellQuote(exe) + " stop-hook --vendor " + vendorName + " --event " + ev, Timeout: 10})
	}
	return &cp
}

// stopHookOutput is what the hook prints for vendorName and event, in the form
// that vendor passes to the model: Claude Code and Codex take
// hookSpecificOutput.additionalContext after a tool and plain stdout before a
// prompt; Copilot CLI takes {"additionalContext"}; Cursor takes
// {"additional_context"}; others get plain stdout.
func stopHookOutput(vendorName, event, msg string) string {
	switch {
	case vendorName == "copilot":
		b, _ := json.Marshal(map[string]string{"additionalContext": msg})
		return string(b)
	case vendorName == "cursor":
		b, _ := json.Marshal(map[string]string{"additional_context": msg})
		return string(b)
	case event == stopEventAfterTool && (vendorName == "claude" || vendorName == "codex"):
		b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": "PostToolUse", "additionalContext": msg}})
		return string(b)
	}
	return msg
}

// cmdStopHook is `ynh stop-hook --vendor <vendor> --event <after_tool|before_prompt>`.
// It never fails the session: a record it cannot read prints nothing.
func cmdStopHook(args []string, stdout io.Writer) error {
	var vendorName, event string
	for i := 0; i+1 < len(args); i += 2 {
		switch args[i] {
		case "--vendor":
			vendorName = args[i+1]
		case "--event":
			event = args[i+1]
		default:
			return fmt.Errorf("unknown flag %s\nusage: ynh stop-hook --vendor <vendor> --event <after_tool|before_prompt>", args[i])
		}
	}
	if vendorName == "" || (event != stopEventAfterTool && event != stopEventBeforePrompt) {
		return fmt.Errorf("usage: ynh stop-hook --vendor <vendor> --event <after_tool|before_prompt>")
	}
	record := os.Getenv(delegationRecordEnv)
	if record == "" {
		return nil
	}
	rec, err := delegation.Load(record)
	if err != nil || !delegation.StopRequested(rec) {
		return nil
	}
	_, err = fmt.Fprintln(stdout, stopHookOutput(vendorName, event, delegation.StopMessage))
	return err
}
