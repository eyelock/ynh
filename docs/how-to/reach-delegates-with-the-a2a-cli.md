# Reach delegates with the a2a CLI

Your parent would rather use a shell command than MCP tools. After these steps it starts, follows and
answers a delegate with the `a2a` CLI.

The CLI route and the MCP route reach the same endpoints. Why there are two is in
[Delegate sessions](../delegate-sessions.md#the-a2a-cli-route); the facts are in the
[reference](../delegates-reference.md#the-a2a-cli-route).

## Before you start

- The parent has an installed, trusted `a2a` delegate ([Add a delegate](add-a-delegate.md)).
- The parent is interactive, or a one-shot run at [level `all`](../permission-levels.md), the default. Below `all` ynh
  refuses every shell command, `a2a` included, so use the MCP tools there
  ([Allow a headless parent](allow-a-headless-parent.md)).
- You run the parent with `ynh run` outside a baked image. An image holds no `ynh-delegates` MCP server,
  neither a2a skill and no `a2a` binary, so there is no supported way for a parent in it to be told how to
  reach a delegate ([ynh #1299](https://github.com/eyelock/ynh/issues/1299)).

## Steps

1. Install the `a2a` binary, version 0.4.0 or newer. ynh does not install it:

   ```
   curl -fsSL https://raw.githubusercontent.com/a2aproject/a2a-cli/main/install.sh | A2A_VERSION=0.4.0 sh
   ```

   or `brew tap a2aproject/a2a-cli https://github.com/a2aproject/a2a-cli && brew install a2a`.

2. For an interactive parent, allow the shell command. A one-shot run at `all` needs none of this.

   | Parent | What to do |
   |---|---|
   | Claude Code | `Bash(a2a:*)` in `permissions.allow` in `~/.claude/settings.json`, or `--allowedTools='Bash(a2a:*)'` |
   | Copilot CLI | `--allow-tool='shell(a2a:*)'` |
   | Codex | in `~/.codex/config.toml`, `sandbox_mode = "workspace-write"` and, under `[sandbox_workspace_write]`, `network_access = true` |
   | OpenCode | nothing |

   One rule covers every command, for any number of delegates.

   > **Watch out.** On Codex the default sandbox cannot reach `127.0.0.1`: the command fails with `connect:
   > operation not permitted`. Turning `network_access` on fixes it, and means the shell is then no longer
   > sandboxed from localhost generally.

3. Check:

   ```
   ynh doctor
   ```

   It warns when `a2a` is missing or older than 0.4.0, when the vendored skill is missing from the run dir,
   and when an allow rule is missing. It reads settings files, not the parent's level, so it gives the last
   warning for a one-shot run at `all` too, which needs no rule.

   > **Watch out.** For `Bash(a2a:*)`, `ynh doctor` counts a rule in the project's `.claude/settings.json` or
   > `.claude/settings.local.json` whether or not Claude Code trusts the workspace. Claude Code ignores that rule in
   > an untrusted one, so put it in `~/.claude/settings.json`.

4. Run the parent: `ynh run <parent>`. It writes two skills into the parent's vendor skill folder,
   `a2a-cli` and `ynh-a2a-delegates`; the second lists each delegate's card address.

5. The parent's commands, which it takes from those skills:

   ```
   a2a send -a <card address> --async "<task>"
   a2a task get -a <address> <id>
   a2a send --task-id <id> "<answer>"
   a2a task cancel --timeout 330s <id>
   ```

   `task get` repeats until the state is `completed`, or `input-required`, which `a2a send --task-id` answers.
   A cancel holds for the delegate's grace period (five minutes by default) while the delegate is asked to
   finish and hand back, and the CLI's own timeout is 30 seconds, so the command passes `--timeout 330s`. If
   a cancel still times out, that is not a failure: the stop goes on, and `a2a task get` shows when the task
   ends (see [the delegates reference](../delegates-reference.md)).
   The token comes from the credential helper ynh sets in `A2ACLI_CREDENTIAL_HELPER`, so a command carries
   no variable.

## Checked against

[The a2a CLI route](../delegates-reference.md#the-a2a-cli-route), v0.18.0 (develop `4c05c4b5`), 2026-11-15.
The route was shown live with `a2a` 0.4.0 in the v0.18.0 acceptance, 2026-11-26
([the evidence](../vendor-parity.md#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live)). These
steps have not been run with the real binary since, so not on a build with the v0.19.0 trust changes: the machine these pages are
checked on does not have it. Cursor's shell route has not been run at all.
The level, 2026-12-31, live at `develop` [aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c) with a stand-in
`a2a` command: a one-shot parent on Claude Code, Copilot CLI and Codex ran it at `all` with no rule, and Claude Code and
Copilot CLI refused it at `edits`, with the rule and without. The interactive rules in step 2 were not run.
The `ynh doctor` panel, 2026-12-22, against develop `79325827`, with the rule in a project settings file of an
untrusted folder.
