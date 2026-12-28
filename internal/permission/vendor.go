package permission

import (
	"fmt"
	"strings"
)

// The vendors this package maps, by their adapter names.
const (
	Claude   = "claude"
	Codex    = "codex"
	Cursor   = "cursor"
	OpenCode = "opencode"
	Copilot  = "copilot"
)

// Mapping is what one level means on one vendor: arguments for its command
// line and variables for its environment. Both empty means the vendor is
// passed nothing for this level.
type Mapping struct {
	Args []string
	Env  []string
	// Provisional marks a cell not yet shown live (ynh #1058, P0). A caller
	// may print it; a golden test pins it so P0's findings are one edit here.
	Provisional bool
}

// RefusedError is a level a vendor cannot hold exactly. It is refused at
// start, never widened (D4).
type RefusedError struct {
	Vendor string
	Level  Level
	Why    string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("%s cannot hold auto-approve %s exactly: %s", e.Vendor, e.Level, e.Why)
}

// codexAskPolicy is the approval policy a Codex run at none is passed: it asks
// for everything it can, which `codex exec` rejects at once.
const codexAskPolicy = `approval_policy={granular={sandbox_approval=true,rules=true,mcp_elicitations=true,request_permissions=true}}`

// codexNoShell takes the shell tool away from a Codex run at none. Codex's
// read-only sandbox runs commands that only read without asking, and no
// approval setting refuses them, so the tool is withheld (ynh #1284).
var codexNoShell = []string{"--disable", "shell_tool"}

const noEditsOnly = "it has no mode that approves file edits while still withholding commands; use all, or a different vendor"

// opencodePermission is OpenCode's permission block, passed in
// OPENCODE_CONFIG_CONTENT. Without --standalone, `opencode run` goes through a
// background service that ignores it (P0, ynh #1059), so the mapping carries
// --standalone beside it.
//
// A denied tool is "ask", not "deny": a deny leaves the tool out of what
// OpenCode offers the model, so nothing is refused and nothing can be reported
// (ynh #1227), while an ask offers it, and `opencode run` rejects every ask
// at once ("This non-interactive run cannot ask the user for permission").
func opencodePermission(edit, bash string) string {
	return fmt.Sprintf(`OPENCODE_CONFIG_CONTENT={"permission":{"edit":%q,"bash":%q}}`, edit, bash)
}

// For returns the mapping of level on vendor, or a *RefusedError when the
// vendor cannot hold it. It is the only place per-vendor permission arguments
// are written. Cells marked Provisional follow the design's table and wait on
// ynh #1058 P0 to be shown live.
func For(vendor string, level Level) (Mapping, error) {
	if !level.Valid() {
		return Mapping{}, fmt.Errorf("unknown auto-approve level %q (supported: %s)", string(level), Words)
	}
	switch vendor {
	case Claude:
		// none and edits hold (ynh #1059, ynw-sg5jw, ynw-22war, ynw-mpnjz):
		// sh -c, touch and mkdir are refused at edits, Write works. none also
		// disallows Bash (ynh #1099): in default mode Claude Code runs read-only
		// commands such as ls without asking, and none means no commands. The
		// deny is the pattern Bash(**), not Bash: a whole-tool deny leaves Bash
		// out of the model's tools, so nothing is refused and nothing can be
		// reported (ynh #1227); the pattern offers Bash and refuses every command,
		// and Claude Code reports each as a permission_denied event.
		switch level {
		case None:
			return Mapping{Args: []string{"--permission-mode", "default", "--disallowedTools", "Bash(**)"}}, nil
		case Edits:
			return Mapping{Args: []string{"--permission-mode", "acceptEdits", "--disallowedTools", "Bash(**)"}}, nil
		}
		return Mapping{Args: []string{"--permission-mode", "bypassPermissions"}}, nil
	case Codex:
		switch level {
		case None:
			// No shell tool, so no command runs; it also means the model reads
			// no file, since Codex reads files through the shell. File edits
			// are still offered: the sandbox refuses them, and the granular
			// policy makes that an ask, which a one-shot run rejects, so the
			// refusal is reported (ynh #1227).
			return Mapping{Args: append([]string{"--sandbox", "read-only", "-c", codexAskPolicy}, codexNoShell...)}, nil
		case Edits:
			return Mapping{}, &RefusedError{vendor, level, noEditsOnly}
		}
		return Mapping{Args: []string{"--dangerously-bypass-approvals-and-sandbox"}}, nil
	case Cursor:
		switch level {
		case None:
			// Final (ynh #1059): --mode plan is the only setting that held none,
			// and a project allow list widened even that; --mode ask allowed the
			// edit. Print mode without --force still writes files.
			return Mapping{}, &RefusedError{vendor, level, "print mode without --force still writes files and a project allow list widens it; use all, or a different vendor"}
		case Edits:
			return Mapping{}, &RefusedError{vendor, level, noEditsOnly}
		}
		return Mapping{Args: []string{"--force"}}, nil
	case OpenCode:
		switch level {
		case None:
			return Mapping{Args: []string{"--standalone"}, Env: []string{opencodePermission("ask", "ask")}}, nil
		case Edits:
			return Mapping{Args: []string{"--standalone"}, Env: []string{opencodePermission("allow", "ask")}}, nil
		}
		return Mapping{Args: []string{"--auto"}}, nil
	case Copilot:
		switch level {
		case None:
			return Mapping{Args: []string{"--no-ask-user", "--deny-tool", "shell", "--deny-tool", "write"}}, nil
		case Edits:
			return Mapping{Args: []string{"--no-ask-user", "--allow-tool", "write", "--deny-tool", "shell"}}, nil
		}
		return Mapping{Args: []string{"--no-ask-user", "--allow-all-tools"}}, nil
	}
	return Mapping{}, fmt.Errorf("auto-approve is not supported by the %s vendor (supported: %s)",
		vendor, strings.Join([]string{Claude, Codex, Cursor, OpenCode, Copilot}, ", "))
}

// ClaudeMode returns the --permission-mode Claude Code is passed for level,
// and is what the opened-mode check compares against. "" for an invalid level.
func ClaudeMode(level Level) string {
	m, err := For(Claude, level)
	if err != nil || len(m.Args) < 2 {
		return ""
	}
	return m.Args[1]
}
