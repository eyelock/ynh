<!-- Reference. The Copilot row's folder column run again 2026-12-29 on a build of develop at b6d1c3a2 with a stand-in copilot: refused without --trust; with it, --allow-all-tools at all and not at edits or none. The Claude Code row's folder column run again 2026-12-29 on a build of develop at 2d64a52b with a stand-in claude, at all three levels. Each row was run on a build of ynh v0.18.0 (develop), 2026-11-27, with stand-in vendor CLIs on PATH that print the arguments ynh passes them, comparing an installed, accepted harness with the same harness run from its folder. The Claude Code row was run again on 2026-12-12, on a build of this branch over develop 678c2259, with a stand-in claude: a one-shot run of an installed, accepted harness declaring one MCP server got `--allowedTools=mcp__plugin_<harness>_<server>`, and the same harness run from its folder (with `--trust`) got none. The content-change paragraph and the Copilot level checked 2026-12-22 on develop at 79325827 with stand-ins for claude, codex, copilot and cursor; OpenCode's not reached a launch. -->

# What an Accepted Harness Gets, by Vendor

Some approvals let a run act without asking you. ynh gives them only to a harness that is **trusted**:
installed, and accepted (or with nothing to accept). A run from a folder is never trusted, because ynh
does not check its own commands.

## On every vendor

| What | Accepted, installed harness | Run from a folder |
|---|---|---|
| Runs at all | yes | interactive: yes. A one-shot `ynh run` or `ynh agent run` needs `--trust`, and is refused without it, exit 1: `Error: refusing to run <name> one-shot from a folder: it opens at <level> with nobody to approve, and a folder is not trust-checked.` Either way ynh prints `<name> runs from a folder, so its own commands are not trust-checked; the commands it brings from other repositories are.` |
| The workspace folders it asks for, when no workspace allow-list is set | granted: `workspace: granted <folder> (harness trust-accepted)` | not granted: `warning: workspace: "<folder>" not granted: ... a harness run from a path has no trust record` |
| `ynh agent run --harness <harness> --auto-approve edits` or `all` | runs | with `--trust`, refused, exit 1: `Error: refusing --auto-approve edits: <name> runs from a folder, which is not trust-checked, so nothing it executes is vouched for.` Without `--trust`, refused first as a one-shot run (the row above) |

## By vendor

| Vendor | What an accepted, installed harness gets on a one-shot run | A run from a folder |
|---|---|---|
| Claude Code | its own MCP servers' tools allowed (`--allowedTools=mcp__plugin_<harness>_<server>` for each server it declares), on a run you start directly as well as on a delegate's, unless the manifest sets `mcp_manual_approval`, which matters only below level `all` ([at each level](mcp.md#mcp-manual-approval-at-each-level)) | no `--allowedTools` for its MCP tools. With `--trust` at `all`, the default, `--permission-mode bypassPermissions` approves everything; at `edits` or `none`, allow the tools yourself with `-- --allowedTools=mcp__plugin_<harness>_<server>` or in your Claude settings |
| Codex | its own MCP servers' tools approved (`-c mcp_servers.<server>.default_tools_approval_mode="approve"`), unless the manifest sets `mcp_manual_approval`, which matters only below level `all` ([at each level](mcp.md#mcp-manual-approval-at-each-level)); its hooks trusted (`-c hooks.state=...`) | neither: `MCP tools are not pre-approved for <name>`, and `warning: codex: hooks not trusted, so Codex will skip them` |
| Copilot CLI | the run at level `all` (the default), with `--allow-all-tools`, which approves every tool | refused without `--trust`, as on every vendor ([above](#on-every-vendor)). With it, the run opens at its level: at `all`, the default, with `--allow-all-tools`; `--auto-approve edits` or `none` narrows it |
| Cursor | nothing: a person's own run starts in the project and never passes `--trust`: interactive, Cursor asks for Workspace Trust itself; one-shot, ynh refuses a folder, added ones included, that Cursor does not already trust (the harness goes as a plugin from outside the project) | the same |
| OpenCode | nothing beyond every vendor's | the same |

The rows say the same as [What follows trust](trust.md#what-follows-trust) and [MCP Servers](mcp.md#claude-code-format): the rule is decided by one table in the code (`grantsFor`), by trust and not by whether the session is a delegate's. A delegate's session gets one more rule of its own, for `ask_parent`, because it is a delegate.

When the harness's instructions, skills, agents, rules or commands have changed since you accepted
it, a one-shot run opens at `none` with no MCP pre-approval on every vendor, and Cursor, which cannot
hold `none`, refuses it. Workspace folders and Codex hook trust are unchanged. See
[Content digests](trust.md#content-digests).

The vendor is not part of what you accept: one acceptance holds on every vendor, and what it unlocks
is the row for the vendor the run uses.

## Related

- [Why ynh asks you to trust a harness](why-trust.md#runs-from-a-folder): why a folder run is never trusted.
- [MCP Servers](mcp.md), [Hooks: Codex hook trust](hooks.md#codex-hook-trust), [Workspace Folders](workspace.md) and [Agent Loop](agent.md).
