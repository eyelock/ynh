# Allow a headless parent to reach its delegates

Your parent runs headless (`claude -p`, `codex exec`, `copilot -p`, `opencode run`) at a
[permission level](../permission-levels.md) below `all`, and its model cannot call a delegate, or a delegate's MCP tools
are never called: the vendor denies a tool until it is allowed. After these steps it can.

> **Note.** `ynh run` opens a one-shot run at `all` unless the harness, `--auto-approve` or the project's
> own settings say less. At `all`, Claude Code and Copilot CLI call these tools with no rule, and you need
> none of this page. `ynh run` prints the level before the vendor starts: `auto-approve: all (default)`.

Which route the parent uses is its choice; this page covers both. For the tools and the route, see
[Delegates reference](../delegates-reference.md#the-ynh-delegates-mcp-server).

## Before you start

The parent has an `a2a` delegate that is installed and trusted ([Add a delegate](add-a-delegate.md)). For a
`native` delegate, go to [A native delegate on Claude Code](#a-native-delegate-on-claude-code).

## Steps

1. Run the check. Its warnings say which rule is missing for your vendor, with the fix:

   ```
   ynh doctor
   ```

   It reads the vendor's settings files, not the level the parent opens at or a rule you pass on a command line, so
   it warns in those cases too.

2. Allow the MCP tools (route 1), for the vendor your parent runs on. A flag goes after the harness and ynh
   passes it to the vendor, so for Claude Code `ynh run <parent> --allowedTools=mcp__plugin_<harness>_ynh-delegates "<prompt>"`
   works as an alternative to the settings entry:

   | Parent | What to do |
   |---|---|
   | Claude Code | add `mcp__plugin_<harness>_ynh-delegates` to `permissions.allow` in your user settings, `~/.claude/settings.json`; for the harness `boss` that is `mcp__plugin_boss_ynh-delegates`. Or pass `--allowedTools mcp__plugin_<harness>_ynh-delegates`. A project `.claude/settings.json` or `.claude/settings.local.json` counts only in a workspace Claude Code trusts: it ignores a project allow rule while the workspace is untrusted, the usual case for a headless parent in a fresh folder ([ynh #858](https://github.com/eyelock/ynh/issues/858)) |
   | Codex | nothing: ynh sets `mcp_servers.ynh-delegates.default_tools_approval_mode="approve"` for a one-shot run, unless your config or `-c` already sets it |
   | Copilot CLI | allow the tool in `~/.copilot/config.json`, `~/.copilot/settings.json` or `.copilot/settings.json`, or pass `--allow-tool=ynh-delegates` |
   | OpenCode | nothing |
   | Cursor | not known: the route has not been run on Cursor |

3. Allow the shell route instead (route 2) if the parent uses the `a2a` CLI:

   | Parent | What to do |
   |---|---|
   | Claude Code | `Bash(a2a:*)` in `permissions.allow`, or `--allowedTools 'Bash(a2a:*)'` |
   | Copilot CLI | `--allow-tool 'shell(a2a:*)'` |
   | Codex | in `~/.codex/config.toml`, `sandbox_mode = "workspace-write"` and, under `[sandbox_workspace_write]`, `network_access = true` |
   | OpenCode | nothing |

   One rule covers every command, for any number of delegates. For the `a2a` binary itself and the Codex
   cost, see [Reach delegates with the a2a CLI](reach-delegates-with-the-a2a-cli.md).

4. Run `ynh doctor` again. A rule given on a command line is still warned about; the check is only for
   settings files.

   > **Watch out**: for the shell route's `Bash(a2a:*)` rule, `ynh doctor` counts the project's
   > `.claude/settings.json` or `.claude/settings.local.json` whether or not Claude Code trusts the workspace,
   > so it can pass while the parent's calls are still denied. Put the rule in `~/.claude/settings.json` or
   > pass `--allowedTools`. For the `ynh-delegates` rule it warns when the only rule is in a project file of
   > an untrusted workspace.

> **Known issue.** A headless parent answers a delegate's question with its model, not a person
> ([known limit](../vendor-parity.md#l39-a-parent-s-model-answers-a-delegate-s-question-not-a-person)).
> If the delegate's questions need a person, set `delegate_questions: client` and run the parent
> interactively in Claude Code, Copilot CLI or OpenCode, not in Codex: codex-cli 0.177.1 cancels ynh's
> question prompt, and its model may then ask the person or answer in their place
> ([ynh #1297](https://github.com/eyelock/ynh/issues/1297)). A delegate can also mark such a question itself
> ([`needs_human`](../delegate-sessions.md#a-question-only-a-person-can-answer)): it is not answered on the
> task, and the finished delegation asks the parent's model to put it to a person, which ynh cannot enforce.

## A native delegate on Claude Code

A `native` delegate runs as a subagent inside a Claude Code parent and brings its own MCP servers. A
headless parent below `all` calls their tools only with an allow rule for each server, by the name the delegate's
manifest gives it. `ynh doctor` does not check this one.

1. Find the delegate's server names: the keys of `mcp_servers` in its `.agents/harness/plugin.json`.

2. Allow each server as `mcp__<server>`. For a delegate with a server named `probe`, with the flag (ynh
   passes it to Claude Code; write it with `=` so the prompt is not read as its value):

   ```
   ynh run <parent> --allowedTools=mcp__probe "<prompt>"
   ```

   For several servers, separate them with commas: `--allowedTools=mcp__probe,mcp__tickets`. Or add
   `mcp__probe` to `permissions.allow` in your user settings, `~/.claude/settings.json` (not run for
   this page). Do not rely on a project `.claude/settings.json` or `.claude/settings.local.json`: Claude
   Code ignores a project allow rule while the workspace is untrusted, the usual case for a headless
   parent in a fresh folder ([ynh #858](https://github.com/eyelock/ynh/issues/858)). It is not the
   `mcp__plugin_<harness>_<server>` form, and it is not the `ynh-delegates` rule from step 2 above.

Without the rule, below `all`, the delegate's server starts and none of its tools is called. Codex, Copilot CLI and
OpenCode carry no MCP servers into a native delegate, so on them there is nothing to allow
([delegates carry only part of a harness](../vendor-parity.md#l12-delegates-carry-only-part-of-a-harness)).

## Checked against

[Allow rules for the tools](../delegates-reference.md#allow-rules-for-the-tools) and
[The a2a CLI route](../delegates-reference.md#the-a2a-cli-route) at v0.18.0 (develop `4c05c4b5`),
2026-11-15, and `ynh run --help` for how a flag reaches the vendor. Not run on any vendor. The native
delegate section, against
[Allow rules for a native delegate's MCP servers](../delegates-reference.md#allow-rules-for-a-native-delegate-s-mcp-servers)
and limit L12 on develop `31909df7`, 2026-11-27; the `--allowedTools mcp__<server>` rule was shown live
on Claude Code in the v0.18.0 acceptance, 2026-11-26; the `permissions.allow` form was not run, and the
rule that Claude Code ignores a project allow rule in an untrusted workspace is from
[Approval on a delegate's one-shot run](../mcp.md#claude-code-format) ([ynh #858](https://github.com/eyelock/ynh/issues/858)).
Step 2's Claude Code row and the `ynh doctor` panel in step 4, 2026-12-12, against develop `d6b5a3b4`:
the places from the same [ynh #858](https://github.com/eyelock/ynh/issues/858) rule, and what `ynh doctor` reads from
`a2aAllowSources` in `cmd/ynh/doctor_a2acli.go`. Not run on any vendor.
Step 4's panel, 2026-12-22: `ynh doctor` run against develop `79325827` with both rules in a project settings
file of an untrusted folder.
The level, 2026-12-31, live on `develop` [aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c), macOS, with no rule in any
settings file. A parent on Claude Code and one on Copilot CLI each reached an `a2a` delegate at `all` and were refused at
`edits`. A Claude Code parent's `native` delegate called its `probe` server's tool at `all`, was refused at `edits`, and
called it at `edits` with `--allowedTools=mcp__probe`. The `a2a` parent on Claude Code reached its delegate at `edits`
with `--allowedTools=mcp__plugin_<harness>_ynh-delegates`, and the one on Copilot CLI with `--allow-tool=ynh-delegates`.
The Codex exception in the known-issue panel, 2026-12-21: from the live runs on codex-cli 0.177.1 recorded in
[limit L39](../vendor-parity.md#l39-a-parent-s-model-answers-a-delegate-s-question-not-a-person), not
repeated for this page.
