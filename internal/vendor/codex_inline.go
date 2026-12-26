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
// (`ynh agent run`) in the task's worktree, a delegate session (`ynh run`) in
// its parent's folder (ynh #1110), and a person's own run of a harness with no
// skills in the project (ynh #1116). All read the harness from runDir through
// this one function, so they cannot drift; a hook's `./` command is anchored to
// runDir there (CodexSessionHookArgs). The agents and delegates
// (CodexAgentArgs) and MCP servers (CodexMCP) are inline too and come from
// their own functions.
//
// It never marks a folder a trusted project: the only trust it grants is
// per-hook, by hash, and only when hooksTrusted (the harness is accepted).
// extraInstructions, when set, goes after the harness's text in the same
// override, since a second developer_instructions would replace the first.
func CodexInlineArgs(runDir string, hooksTrusted bool, extraInstructions string) []string {
	return CodexInlineArgsWith(runDir, hooksTrusted, extraInstructions, nil)
}

// CodexInlineArgsWith is CodexInlineArgs for a session that runs with a
// per-session Codex home: hookState (CodexHomeHookState) keeps the user's
// trusted hooks firing there and goes in the same hooks.state override as the
// harness's own hooks. The user's own hooks are carried whether or not the
// harness is accepted: they were the user's before ynh.
func CodexInlineArgsWith(runDir string, hooksTrusted bool, extraInstructions string, hookState []string) []string {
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
		args = append(args, CodexSessionHookArgsWith(runDir, hookState)...)
	} else {
		args = append(args, CodexHomeHookStateArgs(hookState)...)
	}
	return args
}

// codexMarkerPrefix opens the marker line of a person's own Codex run in the
// project. Codex records the -c developer_instructions text in the session's
// rollout (checked live, codex-cli 0.175.0), so the line can be read back to
// find this harness's sessions on --resume (ynh #1116).
const codexMarkerPrefix = "(ynh-harness: "

// CodexHarnessMarker is the marker line for the harness whose run directory
// name is runName.
func CodexHarnessMarker(runName string) string {
	return codexMarkerPrefix + runName + ")"
}

// ResolveProjectSession returns the newest Codex session that started in
// folder and carries this run's marker: a session the person started in the
// same folder without ynh, or one of another harness, is never picked.
func (c *Codex) ResolveProjectSession(folder string) (string, error) {
	return resolveCodexSessionByMarker(folder, c.Marker)
}
