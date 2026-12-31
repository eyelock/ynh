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

Names are Claude Code's spelling: `Agent` (and its older name `Task`), `Bash`, `Read`, `Write`, `Edit`, `MultiEdit`, `NotebookEdit`, `Glob`, `Grep`, `WebFetch`, `WebSearch`, `Skill`, or an MCP tool as `mcp__server__tool`. `Bash(git push:*)` is a scoped form. Adding a deny only narrows what the session can do, so it needs no `ynh trust accept`. Removing or replacing one needs a new accept ([Tool lists](trust.md#tool-lists)). A deny is not carried into exports.

`tools` is an object so that more can sit beside `deny` later.

## What each vendor is passed

`ynh run` passes the deny in the form the vendor documents. See [Vendor Feature Parity](vendor-parity.md) for each vendor's mark.

| Vendor | Form | Names it can deny |
|---|---|---|
| Claude Code | `--disallowedTools=<names>` | all |
| Copilot CLI | `--deny-tool <rule>` | `Bash`, `Write`/`Edit`/`MultiEdit`/`NotebookEdit`, `Read`, MCP tools; not `Agent` ([L45](vendor-parity.md#l45-copilot-cannot-deny-a-subagent-tool)) |
| OpenCode | `permission` block in `OPENCODE_CONFIG_CONTENT`, with `--standalone` | the names with a permission key, including `Agent` ([L46](vendor-parity.md#l46-what-a-tool-deny-covers-on-opencode)) |
| Codex | `--disable shell_tool` | `Bash` only; not `Agent` ([L44](vendor-parity.md#l44-codex-denies-only-the-shell-tool-cursor-denies-none)) |
| Cursor | none | none ([L44](vendor-parity.md#l44-codex-denies-only-the-shell-tool-cursor-denies-none)) |

On OpenCode a deny also closes the ways round it:

| With | ynh also denies | Because |
|---|---|---|
| any name OpenCode can deny | `automation*`, `console_watch*`, `opencode_session_move`, `cd` | queued work runs later without the deny, and a moved session goes on without it |
| `Bash` or a file-writing name | `opencode_worktree_create`, `machine*` | they write files, and a new worktree runs git hooks |
| `Bash` | `webfetch` (so `fetch` too) | it reaches OpenCode's own server API, which runs commands |

The session also reads no project config (`opencode.json`, `.opencode/`), as
[below `all`](permission-levels.md#opencode-below-all), so a project's agent or plugin cannot give a
denied tool back; its `AGENTS.md` files are still read.

A tool a vendor cannot deny is never dropped silently: it stays available and `ynh run` prints one line on stderr naming the tool and the vendor.

`ynh agent run` passes the same deny through the same function (`vendor.ToolDenyArgs`), for each worker backend (Claude Code, Codex, Cursor and OpenCode; there is no Copilot backend), and names a tool the vendor cannot deny on stderr in the same line as `ynh run`. A worker started with a deny is passed the vendor's flag on every turn, and on OpenCode the deny is merged after the `--auto-approve` level, so the level never widens it. A tool the vendor cannot deny stays available to the worker: on Codex every tool but `Bash`, and on Cursor every tool, as the table above shows. A per-server `tools` block of a composed server is not applied by `ynh agent run` yet: it prints one stderr line per denied tool, and per server `allow`, saying so.

## OpenCode: live check

Shown live on 2026-12-29 with OpenCode 2.5.1 and a build of `develop` at 66d5e9c2, in a scratch home with autoupdate off and a local Ollama model (`qwen3`). The evidence is the tool list each model request carried and what was left on disk, not the model's reply. To force a call the model had not been offered, a stand-in gave the model's replies; the OpenCode session was real.

- With `tools.deny` of `Agent`, `Bash`, `Edit`, `Read`, `Glob`, `Grep`, `WebFetch`, `WebSearch` and `Skill`, the session was offered `question` and `execute` only. Calls to `shell`, `write`, `subagent` and `read` were each refused (`No tool named ... is currently available`), and no file was written. Inside `execute`, `fetch` was refused (`Permission denied: webfetch`), as were an automation running a shell command (`Permission denied: shell`) and one starting a subagent (`Permission denied: subagent`). The results were the same under `ynh run` and `ynh agent run`.
- Without a deny, the same calls wrote both files, started a subagent, read the file, fetched the URL and created both automations.
- With `tools.deny: ["Agent"]` alone, the model was offered no `subagent` tool and kept the others.

That check predates the added denies above. Shown live on 2026-12-29 with OpenCode 2.5.1 on this build: with `Bash`, `Edit` and `Write` denied, `shell`, `write` and `webfetch` were not offered, `fetch` was refused (`Permission denied: webfetch`), `automation.create`, `worktree_create` and `session.move` were not offered, and nothing was left on disk, under `ynh run` and `ynh agent run`. With `Agent` alone under `ynh run`, `session.move` was not offered and no subagent started; on ynh v0.19.4 the move succeeded and a subagent started after it.

OpenCode reads the keys ynh writes as its own rules: `bash` as `shell` and `task` as `subagent` (`opencode debug agents` lists them).

## Scoped entries

A scoped entry, such as `Bash(git push:*)` or `Read(.env)`, names part of a tool. Only Claude Code is passed every scope as written. Where a vendor can deny the tool but cannot express the scope, it denies more than was asked:

| Vendor | What happens to a scoped entry |
|---|---|
| Claude Code | passed as written |
| Copilot CLI | the scope is kept for `Bash`. It is dropped for `Read` (every read is denied), for `Write`, `Edit`, `MultiEdit` and `NotebookEdit` (every write is denied) and for an MCP tool (every call of the tool is denied) |
| OpenCode | the scope is dropped from every entry it can deny, so the whole action is denied: `Bash(git push:*)` denies all of `bash` |
| Codex | a scoped `Bash` denies the whole shell tool. Other names, scoped or not, cannot be denied |
| Cursor | nothing can be denied, scoped or not |

For each scoped entry a vendor widens, `ynh run` and `ynh agent run` print one line on stderr naming the entry, the vendor and what is denied instead:

```
ynh: tools.deny "Bash(git push:*)" is widened on codex: the whole shell tool is denied
```

## Narrowing one MCP server

`tools.deny` names a tool for the whole session. To narrow one MCP server, put a `tools` block on its entry in `mcp_servers` (names are the server's own, with no `mcp__` prefix):

```json
{
  "mcp_servers": {
    "github": {
      "url": "https://api.githubcopilot.com/mcp/",
      "tools": { "deny": ["merge_pull_request", "push_files"] }
    }
  }
}
```

- `deny` is joined to `tools.deny` as `mcp__github__merge_pull_request` (on Claude Code, in that vendor's own name for a harness's server, `mcp__plugin_<harness>_github__merge_pull_request`, and under [MCP isolation](mcp.md#running-with-only-the-harness-s-servers) also as `mcp__github__merge_pull_request`; a `tools.deny` entry written in the plugin form gets the isolated name too, whether it names one of the harness's servers or one ynh adds: `ynh-delegates`, `ynh-inbox` or `ynh-parent`), so it reaches each vendor in the forms in the table above: Claude Code (`--disallowedTools`) and Copilot CLI (`--deny-tool github(merge_pull_request)`). OpenCode, Codex and Cursor name each tool on stderr as not enforced.
- `allow` keeps only the named tools. Only Copilot CLI has a field for it (the server's `tools` in its MCP document); on every other vendor `ynh run` prints one stderr line per server saying it is not enforced. To keep a server's read tools elsewhere, list the tools to remove under `deny`.
- `ynd validate` and `ynh install` refuse a tool named in both lists, and an empty name in either list or in the top-level `tools.deny`. They check the harness's own manifest, profiles included, not the servers an included harness declares. A harness installed by an earlier ynh keeps running.
- Adding a `deny` entry, or narrowing `allow`, needs no `ynh trust accept`. Removing a `deny` entry, or widening or removing `allow`, needs a new accept ([Tool lists](trust.md#tool-lists)).
- A [profile](profiles.md#merge-semantics)'s `tools` block on a server the harness declares replaces that server's whole block, so it also drops the base `deny` and `allow` entries it does not repeat.
- Neither is applied by `ynh agent run` yet: it names each denied tool, and each server with an `allow`, on stderr as not enforced.
- The filter on a server an included harness declares counts the same as one on the root's own: both `ynh run` and `ynh agent run` read the composed servers.

Evidence (live, 2026-12-13, through `ynh run --trust` of a folder harness whose one stdio server `probe` has the tools `keep_me` and `deny_me`; the session was asked for the names of its `probe` tools, or to call both):

- Claude Code 2.1.346, `tools.deny: ["deny_me"]`: the session listed `mcp__plugin_probe_probe__keep_me` and not `deny_me`. Before the fix in this change the same run listed both, because the deny was written `mcp__probe__deny_me`, and Claude Code names a harness's server tools `mcp__plugin_<harness>_<server>__<tool>`.
- Copilot CLI 1.0.117, `tools.deny: ["deny_me"]`: the session still listed `probe-deny_me` beside `probe-keep_me`, and calling it was refused (`Permission to run this tool was denied due to the following rules: probe(deny_me)`) while `keep_me` returned its result. So Copilot denies at call time and does not remove the tool from its list.
- Copilot CLI 1.0.117, `tools.allow: ["keep_me"]` (the server's `tools` field in its MCP document): the session listed `probe-keep_me` only.
- Not run live: Codex, Cursor and OpenCode, which have no way to name an MCP tool and print it as not enforced. The tests show the launch arguments (`TestRun_ToolsDenyReachesVendor`, `TestRun_MCPServerToolDenyReachesVendor`, `TestRun_IncludedServerToolsDenyReachesVendor`).
