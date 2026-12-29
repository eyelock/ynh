package vendor

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/eyelock/ynh/internal/warn"
)

// CursorPrintModeWarnings returns a warning naming each assembled Cursor hook
// event that the Cursor CLI does not run in print mode (-p / --print), the mode
// ynh uses for a non-interactive launch and for the agent loop's Cursor worker.
// CONFIRMED live (cursor-agent 2026.10.01-e373342, 2026-10-30): with all six
// events in .cursor/hooks.json, sessionStart, sessionEnd, preToolUse and
// postToolUse fired and beforeSubmitPrompt and stop did not. Cursor's docs do
// not say which hooks the CLI runs. Re-confirmed 2026-11-05 on cursor-agent
// 2026.10.22 run directly, without ynh, from a hand-written hooks.json, with a prompt
// that called no tool: only sessionStart and sessionEnd fired (preToolUse and
// postToolUse were not exercised outside ynh), so this is Cursor's limit, not ynh's; interactive CLI and IDE behaviour is
// UNVERIFIED. configPath is the assembled directory holding the hooks file.
func CursorPrintModeWarnings(configPath string) []warn.Warning {
	hooks := assembledCursorHooks(configPath)
	var warnings []warn.Warning
	for _, ev := range []struct{ native, canonical string }{
		{cursorHookEventMap["before_prompt"], "before_prompt"},
		{cursorHookEventMap["on_stop"], "on_stop"},
	} {
		if _, ok := hooks[ev.native]; ok {
			// No fix: print mode is Cursor's limit. The hooks do run in an interactive session.
			warnings = append(warnings, warn.Warning{Message: fmt.Sprintf("hook event %s: Cursor's CLI does not run %s hooks in print mode (confirmed live), so those hooks will not fire this session", ev.canonical, ev.native)})
		}
	}
	slices.SortFunc(warnings, func(a, b warn.Warning) int { return strings.Compare(a.Message, b.Message) })
	return warnings
}

// CursorWorkerHookWarnings returns a warning naming each hook event of the
// harness assembled at configPath. The agent loop's Cursor worker starts in the
// task's worktree and is not given that directory's .cursor/hooks.json, so none
// of them runs there (ynh #1379). Seen live for on_session_start and
// before_tool (cursor-agent 2026.11.22-e9042b2, 2026-12-23); the other events
// follow from the file not reaching the worker and were not run live.
func CursorWorkerHookWarnings(configPath string) []warn.Warning {
	hooks := assembledCursorHooks(configPath)
	var warnings []warn.Warning
	for _, canonical := range slices.Sorted(maps.Keys(cursorHookEventMap)) {
		if _, ok := hooks[cursorHookEventMap[canonical]]; !ok {
			continue
		}
		msg := fmt.Sprintf("hook event %s: ynh does not give Cursor's worker the harness's hooks, so they will not run this session", canonical)
		if canonical == "before_tool" {
			msg += "; the tools they guard run unchecked by them"
		}
		warnings = append(warnings, warn.Warning{Message: msg, Fix: "use another backend if the run depends on these hooks"})
	}
	return warnings
}

// assembledCursorHooks reads the events in configPath's .cursor/hooks.json, or
// in the plugin hook file a plugin session has instead, keyed by Cursor's
// names; nil when there is no readable file.
func assembledCursorHooks(configPath string) map[string]json.RawMessage {
	data, err := os.ReadFile(filepath.Join(configPath, ".cursor", "hooks.json"))
	if errors.Is(err, fs.ErrNotExist) {
		data, err = os.ReadFile(filepath.Join(configPath, ".cursor", pluginHookFile("cursor")))
	}
	if err != nil {
		return nil
	}
	var doc struct {
		Hooks map[string]json.RawMessage `json:"hooks"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return nil
	}
	return doc.Hooks
}
