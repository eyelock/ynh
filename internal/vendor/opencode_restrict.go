package vendor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// What a restricted OpenCode session (a level below all, or a tools.deny) is
// held to beyond the edit and shell rules. Shown on OpenCode 2.5.1.

// OpenCodeProjectOff is set on every restricted session, so OpenCode reads no
// project config. A project's opencode.json and .opencode folder start MCP
// server commands and plugins with no permission check, and its agent files
// add rules that are applied after ynh's, so either widens the session,
// including from a file the session wrote itself. OpenCode reads the first of
// the two names that is set, so both are.
var OpenCodeProjectOff = []string{"OPENCODE_CONFIG_PROJECT_DISABLE=1", "OPENCODE_DISABLE_PROJECT_CONFIG=1"}

// OpenCodeEscapeActions get out from under the session's rules: an automation
// or a watch runs later, on an ordinary OpenCode server, with no level; a
// session moved to another folder (or "cd", with remote machines) goes on
// without them. Only "deny" holds these: OpenCode never asks about them.
var OpenCodeEscapeActions = []string{"automation*", "console_watch*", "opencode_session_move", "cd"}

// OpenCodeReachActions write files and run git hooks outside what was
// approved. As above, only "deny" holds them. "machine*" exists only with
// OpenCode's remote machines.
var OpenCodeReachActions = []string{"opencode_worktree_create", "machine*"}

// OpenCodeAgentNames lists the agents of the harness assembled at configPath.
func OpenCodeAgentNames(configPath string) ([]string, error) {
	dir := filepath.Join(configPath, ".opencode", "agents")
	files, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	var names []string
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".md"); ok && !f.IsDir() {
			names = append(names, name)
		}
	}
	return names, nil
}
