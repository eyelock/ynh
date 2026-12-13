# Tool Deny

A harness can name tools its session must not have. The motivating case is a dispatcher that must wake workers only through `delegate_to_<worker>` (A2A, with a pinned permission level), but whose vendor session also has a native `Agent` tool that would start a subagent and bypass that level.

## The manifest

```json
{
  "name": "dispatcher",
  "version": "0.1.0",
  "tools": { "deny": ["Agent"] }
}
```

Names are Claude Code's spelling: `Agent` (and its older name `Task`), `Bash`, `Read`, `Write`, `Edit`, `MultiEdit`, `NotebookEdit`, `Glob`, `Grep`, `WebFetch`, `WebSearch`, `Skill`, or an MCP tool as `mcp__server__tool`. `Bash(git push:*)` is a scoped form. A deny only narrows what the session can do, so it needs no `ynh trust accept`, and it is not carried into exports.

`tools` is an object so that more can sit beside `deny` later.

## What each vendor is passed

`ynh run` passes the deny in the form the vendor documents. See [Vendor Feature Parity](vendor-parity.md) for each vendor's mark.

| Vendor | Form | Names it can deny |
|---|---|---|
| Claude Code | `--disallowedTools=<names>` | all |
| Copilot CLI | `--deny-tool <rule>` | `Bash`, `Write`/`Edit`/`MultiEdit`/`NotebookEdit`, `Read`, MCP tools; not `Agent` ([L45](vendor-parity.md#l45-copilot-cannot-deny-a-subagent-tool)) |
| OpenCode | `permission` block in `OPENCODE_CONFIG_CONTENT`, with `--standalone` | the names with a permission key, including `Agent`; not shown live ([L46](vendor-parity.md#l46-opencode-tool-deny-not-shown-live)) |
| Codex | `--disable shell_tool` | `Bash` only; not `Agent` ([L44](vendor-parity.md#l44-codex-denies-only-the-shell-tool-cursor-denies-none)) |
| Cursor | none | none ([L44](vendor-parity.md#l44-codex-denies-only-the-shell-tool-cursor-denies-none)) |

A tool a vendor cannot deny is never dropped silently: it stays available and `ynh run` prints one line on stderr naming the tool and the vendor.

`ynh agent run` passes the same deny through the same function (`vendor.ToolDenyArgs`), for each worker backend (Claude Code, Codex, Cursor and OpenCode; there is no Copilot backend), and names a tool the vendor cannot deny on stderr in the same line as `ynh run`. A worker started with a deny is passed the vendor's flag on every turn, and on OpenCode the deny is merged after the `--auto-approve` level, so the level never widens it. A tool the vendor cannot deny stays available to the worker: on Codex every tool but `Bash`, and on Cursor every tool, as the table above shows.
