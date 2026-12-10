package vendor

import (
	"os"
	"path/filepath"
	"strings"
)

// CodexInlineArgs is the part of a Codex session's configuration that is
// carried as -c overrides rather than as files in Codex's working folder: the
// harness's instructions (as developer_instructions, so they add to the
// project's own AGENTS.md instead of replacing it, ynh #987) and, when
// hooksTrusted, its hooks as session-flag overrides trusted by hash.
//
// It is what a Codex session needs when it does not run in runDir: a worker
// (`ynh agent run`) in the task's worktree, and a delegate session (`ynh run`)
// in its parent's folder (ynh #1110). Both read the harness from runDir
// through this one function, so they cannot drift. The agents and delegates
// (CodexAgentArgs) and MCP servers (CodexMCP) are inline too and come from
// their own functions.
//
// It never marks a folder a trusted project: the only trust it grants is
// per-hook, by hash, and only when hooksTrusted (the harness is accepted).
// extraInstructions, when set, goes after the harness's text in the same
// override, since a second developer_instructions would replace the first.
func CodexInlineArgs(runDir string, hooksTrusted bool, extraInstructions string) []string {
	var args []string
	text := ""
	if runDir != "" {
		if data, err := os.ReadFile(filepath.Join(runDir, (&Codex{}).InstructionsFile())); err == nil {
			text = string(data)
		}
	}
	if strings.TrimSpace(text) != "" && strings.TrimSpace(extraInstructions) != "" {
		text = strings.TrimRight(text, "\n") + "\n\n" + extraInstructions
	} else if strings.TrimSpace(text) == "" {
		text = extraInstructions
	}
	if strings.TrimSpace(text) != "" {
		extra, _ := (&Codex{}).ApplyRuntimeInstructions(runDir, text)
		args = append(args, extra...)
	}
	if hooksTrusted {
		args = append(args, CodexSessionHookArgs(runDir)...)
	}
	return args
}
