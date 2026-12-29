package vendor

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Each vendor's answer to "how do I take a tool away from the session": a
// declaration in this file, so a new adapter cannot forget the question.
// Names in a manifest's tools.deny are Claude Code's spelling.
const (
	// Claude Code removes a denied tool from the model's context
	// (CLI reference: --disallowedTools, "Comma or space-separated list of
	// tool names to deny"; `claude --help`, 2.1.x).
	claudeToolDenyFlag = "--disallowedTools"
	// Copilot CLI has --deny-tool, rules of the form kind(argument) where kind
	// is shell, write, read, url, memory or an MCP server name (`copilot help
	// permissions`). It documents no kind for a subagent, so Agent and Task
	// have no deny there.
	copilotToolDenyFlag = "--deny-tool"
	// OpenCode takes a permission block in OPENCODE_CONFIG_CONTENT, set to
	// "deny" per action (opencode.ai/docs/permissions). Shown live on
	// OpenCode 2.5.1 (ynh #1421): it reads "bash" as its shell action and
	// "task" as subagent, offers no denied tool and refuses a call to one.
	opencodeToolDenyKey = "permission"

	// Codex has --disable <FEATURE> (`codex exec --help`, codex-cli 0.177.1).
	// `--disable shell_tool` removed the shell tool live (the model listed no
	// exec_command and could not run echo, twice). `--disable multi_agent` and
	// `--disable multi_agent_v2` did not reliably remove spawn_agent, so Agent
	// has no deny there.
	codexShellToolFeature = "shell_tool"

	codexToolDenyUnsupported  = "codex has no tool deny for it: `codex exec --help` lists no deny flag, `--disable` removed the shell tool but not the subagent tool (spawn_agent stayed under multi_agent and multi_agent_v2, codex-cli 0.177.1), and its custom agents cannot restrict tools"
	cursorToolDenyUnsupported = "cursor-agent has no tool deny flag (`agent --help` lists none); whether its cli.json permissions can deny a tool is not verified"
)

// ToolDenial is what a vendor does with a manifest's tools.deny.
type ToolDenial struct {
	Args []string
	// Env is "NAME=value" pairs; OPENCODE_CONFIG_CONTENT is to be merged, not set.
	Env []string
	// Unsupported lists each denied tool the vendor cannot deny, with why. The
	// tool stays available, so the caller says so.
	Unsupported []ToolDenyGap
	// Widened lists each scoped entry the vendor denies more broadly than it
	// was written, so the caller says so.
	Widened []ToolDenyWiden
}

// ToolDenyWiden is one scoped entry a vendor widens; Denied is what is denied
// in its place.
type ToolDenyWiden struct{ Tool, Denied string }

// ToolDenyGap is one tool a vendor cannot deny.
type ToolDenyGap struct{ Tool, Why string }

var copilotToolKinds = map[string]string{
	"Bash": "shell", "Write": "write", "Edit": "write", "MultiEdit": "write",
	"NotebookEdit": "write", "Read": "read",
}

var opencodeToolKeys = map[string]string{
	"Read": "read", "Write": "edit", "Edit": "edit", "MultiEdit": "edit",
	"NotebookEdit": "edit", "Bash": "bash", "Glob": "glob", "Grep": "grep",
	"WebFetch": "webfetch", "WebSearch": "websearch", "Task": "task",
	"Agent": "task", "Skill": "skill",
}

// ToolDenyArgs renders tools.deny for vendorName. An unknown vendor is an
// error; a vendor, or a tool, that cannot be denied is reported, never dropped
// silently.
func ToolDenyArgs(vendorName string, deny []string) (ToolDenial, error) {
	var d ToolDenial
	if len(deny) == 0 {
		return d, nil
	}
	switch vendorName {
	case "claude":
		d.Args = []string{claudeToolDenyFlag + "=" + strings.Join(deny, ",")}
	case "copilot":
		for _, t := range deny {
			name, scope, scoped := splitToolSpec(t)
			rule, widened := "", ""
			if kind, ok := copilotToolKinds[name]; ok {
				rule = kind
				switch {
				case scoped && kind == "shell":
					rule += "(" + scope + ")"
				case scoped:
					widened = "every " + kind
				}
			} else if mcp, ok := copilotMCPRule(name); ok {
				rule = mcp
				if scoped {
					widened = "every call of " + mcp
				}
			}
			if rule == "" {
				d.Unsupported = append(d.Unsupported, ToolDenyGap{t, "Copilot CLI documents no deny rule for it"})
				continue
			}
			d.Args = append(d.Args, copilotToolDenyFlag, rule)
			if widened != "" {
				d.Widened = append(d.Widened, ToolDenyWiden{t, widened})
			}
		}
	case "opencode":
		keys := map[string]string{}
		for _, t := range deny {
			name, _, scoped := splitToolSpec(t)
			key, ok := opencodeToolKeys[name]
			if !ok {
				d.Unsupported = append(d.Unsupported, ToolDenyGap{t, "OpenCode has no permission key for it"})
				continue
			}
			keys[key] = "deny" // a scoped name denies the whole action: over-restricting is safe
			if scoped {
				d.Widened = append(d.Widened, ToolDenyWiden{t, "the whole " + key + " action"})
			}
		}
		if len(keys) > 0 {
			opencodeDenyBeyond(keys)
			b, err := json.Marshal(map[string]any{opencodeToolDenyKey: keys})
			if err != nil {
				return d, err
			}
			// --standalone: without it `opencode run` ignores the block (ynh #1059).
			d.Args = []string{"--standalone"}
			d.Env = append([]string{"OPENCODE_CONFIG_CONTENT=" + string(b)}, OpenCodeProjectOff...)
		}
	case "codex":
		shellDenied := false
		for _, t := range deny {
			// A scoped name (Bash(git push:*)) denies the whole shell tool:
			// over-restricting is safe.
			if name, _, scoped := splitToolSpec(t); name == "Bash" {
				if scoped {
					d.Widened = append(d.Widened, ToolDenyWiden{t, "the whole shell tool"})
				}
				if !shellDenied {
					d.Args = append(d.Args, "--disable", codexShellToolFeature)
					shellDenied = true
				}
				continue
			}
			d.Unsupported = append(d.Unsupported, ToolDenyGap{t, codexToolDenyUnsupported})
		}
	case "cursor":
		for _, t := range deny {
			d.Unsupported = append(d.Unsupported, ToolDenyGap{t, cursorToolDenyUnsupported})
		}
	default:
		return d, fmt.Errorf("%w %q: no tool deny declaration", ErrUnknownVendor, vendorName)
	}
	return d, nil
}

// opencodeDenyBeyond adds to a deny what would otherwise get round it: the
// ways out from under the session's rules; with bash or edit denied, the tools
// that write outside them; and with bash denied, fetch, which reaches
// OpenCode's own server API and so its shell.
func opencodeDenyBeyond(keys map[string]string) {
	actions := OpenCodeEscapeActions
	if keys["bash"] != "" || keys["edit"] != "" {
		actions = slices.Concat(actions, OpenCodeReachActions)
	}
	if keys["bash"] != "" {
		actions = slices.Concat(actions, []string{"webfetch"})
	}
	for _, a := range actions {
		keys[a] = "deny"
	}
}

// copilotMCPRule maps "mcp__server__tool" to Copilot's "server(tool)", and
// "mcp__server" to "server".
func copilotMCPRule(name string) (string, bool) {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok || rest == "" {
		return "", false
	}
	server, tool, has := strings.Cut(rest, "__")
	if has && tool != "" {
		return server + "(" + tool + ")", true
	}
	return server, true
}
