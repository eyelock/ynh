# Hooks

Hooks are shell commands that vendors execute at specific lifecycle events during an agent session. They bridge the **guide layer** (what ynh manages) to the **sensor layer** (linters, tests, validators) by declaring *when* a command should run, without embedding the tool itself.

A harness declares hooks in `.agents/harness/plugin.json` at the top level. A harness it includes can contribute its own hooks too, if the include opts in; see [Hooks from Included Harnesses](#hooks-from-included-harnesses). At assembly time, ynh translates them into the vendor-native config format. A hook command is a regular shell command: a tool on the host machine, a script in the project, or a script the harness ships in its own tree. A command that starts with `./` names a script the harness ships; ynh carries it with the hooks and rewrites the path to reach it, in a session and in a plugin alike. See [Hook script paths](#hook-script-paths).

> **Note:** Hooks can vary by [profile](harnesses.md#profiles). When a profile is selected, its `hooks` field is merged per event: an event the profile declares replaces the default for that event, and events it does not declare are inherited. See [Profiles](profiles.md#merge-semantics).

## Why Hooks Matter

Martin Fowler's harness engineering framework distinguishes feedforward controls (guides) from feedback controls (sensors). Hooks are the connection point: a harness declares "run this linter before every tool use" and the vendor runtime enforces it. The harness author defines the *intent*; the hook script provides the *mechanism*.

OpenAI's harness engineering guidance emphasizes that hook blocking messages should contain **agent-legible remediation instructions** — when a hook blocks an action, the error output should tell the agent *what to do differently*, not just *what went wrong*.

A session that takes delegated tasks gets two hooks of ynh's own, `before_prompt` and `on_stop`, each running `ynh inbox-hook`, added to its assembled hook config beside the harness's own. They tell the session a task is waiting in its inbox, so a reader of the generated config will find entries the harness never declared. See [Telling the session a task is waiting](delegate-sessions.md#telling-the-session-a-task-is-waiting). On OpenCode those two tell the model nothing, and the generated plugin tells the session itself ([Telling the session a task is waiting](delegate-sessions.md#telling-the-session-a-task-is-waiting)).

A delegate's session (one `ynh run` starts with a delegation record) also gets ynh's own stop hooks, `after_tool` and `before_prompt`, each running `ynh stop-hook` (on Cursor `after_tool` only: its print mode [does not run `before_prompt`](#hooks-cursor-s-cli-does-not-run)). They print the stop message to the model when the parent has asked the delegate to stop, and are silent otherwise. They are written by `ynh run` only, not by `ynh agent run` or `ynd preview` (the drift table in `test/assembly` records it). See [Stopping a delegate](delegate-sessions.md#stopping-a-delegate).

## Canonical Events

ynh defines six canonical hook events. Each vendor translates these to its native event names.

| Canonical Event | Description |
|----------------|-------------|
| `before_tool` | Runs before a tool/command is invoked. Can block execution. |
| `after_tool` | Runs after a tool/command completes. Can reject the result. |
| `before_prompt` | Runs before a user prompt is submitted to the model. |
| `on_stop` | Runs when the agent finishes responding, at the end of **every turn**, not once per session. For once-per-session work use `on_session_end`. See [on_stop output semantics](#on-stop-output-semantics-claude). |
| `on_session_start` | Runs when a session starts **and when it resumes** (and, on Claude Code, on `/clear` and after compaction too), so the script must be idempotent. Claude Code and Codex filter on the source (`startup`, `resume`, `clear`, `compact`, ...) through the hook entry's existing `matcher` field. |
| `on_session_end` | Runs when a session ends. Best-effort and time-boxed; see [on_session_end semantics](#on-session-end-semantics). |

`on_stop` and `on_session_end` are different events: a session of ten turns runs `on_stop` ten times and `on_session_end` once, if the vendor gets to run it at all.

### on_session_start output becomes model context

What an `on_session_start` hook prints reaches the model on every vendor (on OpenCode, when ynh launches it: an `ynd export -v opencode` package carries `ynh-session-start.json`, but nothing runs it). **Write plain text to stdout**; ynh does the rest. A hook that prints a line of orientation, today's tasks or a wake block works the same on Claude Code, Codex, Copilot, Cursor and OpenCode.

The vendors do not agree on how the output is read. Verified live with a token test ([ynh #627](https://github.com/eyelock/ynh/pull/627), 2026-10-30; Codex [ynh #701](https://github.com/eyelock/ynh/pull/701), OpenCode [ynh #706](https://github.com/eyelock/ynh/pull/706)):

| Vendor | Plain stdout reaches the model? | The field that does | ynh |
|--------|---------------------------------|---------------------|-----|
| Claude Code | Yes | also `hookSpecificOutput.additionalContext` | writes the command as declared |
| Codex | Yes (CONFIRMED live, codex-cli 0.166.0, once the hook is trusted; see [Codex hook trust](#codex-hook-trust)) | also `hookSpecificOutput.additionalContext` | writes the command as declared |
| Copilot CLI 1.0.105 | No | `{"additionalContext": "..."}` | wraps the command |
| Cursor (cursor-agent 2026.10.01) | No | `{"additional_context": "..."}` | wraps the command |
| OpenCode 2 | Yes | none: ynh runs the hook itself before launching OpenCode (the event stream's `session.created` cannot add context) and appends its stdout to the generated `AGENTS.md`; only the output of a hook that exits 0 is kept | declares `plain` |

On OpenCode the hook's stdin is the `SessionStart` payload (`hook_event_name`, `cwd`), its working directory is the project, and a hook that fails or times out is reported on stderr without stopping the launch. The hook runs once per launch, from ynh. The generated plugin does not subscribe to `session.created`: observed live (OpenCode 2.2.3, `opencode run`), that event did not fire the hook, and it cannot add context, so a subscription would at best run the hook twice.

On Copilot and Cursor ynh writes the hook as `sh <root>/hooks/ynh-session-context.sh <field> '<your command>'`. The wrapper is a small generated POSIX `sh` and `awk` script shipped inside the session layout and inside every exported package (`hooks/ynh-session-context.sh`), so it works on a machine where ynh is not installed, with no python or jq. It:

- passes the hook payload on stdin to your command, keeps its stderr, and exits with its exit status;
- turns your stdout into `{"<field>": "<stdout>"}`, escaping quotes, backslashes, newlines, tabs and control characters (UTF-8 passes through);
- passes stdout through unchanged when it is already a JSON object, so a hook can still choose its own output;
- emits nothing when your command prints nothing.

In a package that Claude Code and Copilot share one hook file for, the wrapper emits both shapes at once. Other events are untouched.

Each vendor declares how it delivers this as `<vendor>SessionStartContext` in its adapter (`plain`, `json-field:<name>` or `unsupported:<reason>`), and `make check-vendor-parity` requires it. A vendor that declares `unsupported` makes `ynd validate`, `ynd lint` and assembly warn that the hook's output does not reach the model there.

### Codex hook trust

Codex runs a hook only when it trusts both the project layer holding it and the hook itself, and it records neither for ynh's run directory, so before this was handled a harness's hooks (and its `on_session_start` context) were written to `.codex/hooks.json` and never ran. A project's `.codex/` layer loads only for a trusted project, and a non-managed hook runs only when `hooks.state."<key>".trusted_hash` holds the hash Codex computes for its current definition ([learn.chatgpt.com/docs/hooks](https://learn.chatgpt.com/docs/hooks)).

`ynh run` passes both for the one invocation, as `-c` overrides: the run directory as a trusted project, and the hash of each hook ynh wrote. It does so only when the installed harness is accepted and current in `ynh trust` (the rule that gates [workspace folders](workspace.md)):

| Harness | Hooks under Codex |
|---------|-------------------|
| Installed and accepted, unchanged since | Trusted for that run; they run |
| Installed, `unreviewed` | Not trusted; Codex skips them |
| Installed, `changed` since you accepted it | Not trusted; Codex skips them |
| Run from a path (`ynh run ./dir`), which has no trust record | Not trusted; Codex skips them |

When the grant is withheld, ynh prints one line on stderr saying Codex will skip the hooks, and what to run: `ynh trust accept local/<name>` (for a path run, install the harness first). A harness with no hooks needs no grant and prints nothing. An installed harness that is `unreviewed` or `changed` is refused outright by `ynh run`, before the grant is considered (see [the trust gate](trust.md#the-gate)); only a folder run still launches, with the hooks withheld.

Nothing is written to your `~/.codex/config.toml`. The overrides are table-form, and they merge with the entries you persisted there rather than replacing them: your own Codex hooks stay trusted and other trusted projects still load during an `ynh run`. This was checked on codex-cli 0.166.0 with a separate Codex home (`hooks/list` through `codex app-server`), and `config.toml` was byte-identical afterwards. It has not been re-checked on other Codex versions. Trusting the run directory as a project also lets Codex load the rest of what ynh wrote under its `.codex/` (for example the agent files), and ynh is the only writer there. The hash is Codex's own and undocumented; ynh reproduces it and a test pins it against values Codex reported. If a Codex release changes it, hooks go back to being skipped rather than run untrusted.

`ynh agent run --backend codex` follows the same rule, passing the hooks a different way. Its worker runs in the task's worktree, so Codex never reads the run directory's `.codex/hooks.json`; for an accepted harness ynh declares each hook inline (`-c hooks.<Event>=[...]`) with its hash trusted (`hooks.state`), on every turn including resumed ones, and trusts no project. A `./` command is anchored to the run directory, as for any inline hook ([Hook script paths](#hook-script-paths)). A harness that is not accepted gets the same stderr line and no hooks. A package from `ynd export` is a plugin: Codex reads its hooks only after you trust them with `/hooks`.

#### Codex logs `hook: SessionStart Failed` or `hook: Stop Failed`

Codex runs every hook it finds, not only the harness's: the user's own `~/.codex/hooks.json` runs beside the harness's `.codex/hooks.json`, each reported on its own line. When a one-shot run logs `hook: SessionStart` twice, once `Failed` and once `Completed`, the failed one is almost always a global hook whose command no longer exists or exits non-zero, not the harness's hook ([ynh #1101](https://github.com/eyelock/ynh/issues/1101)). To tell which, run once with `CODEX_HOME` pointing at a copy of `~/.codex` without `hooks.json`: a harness whose hooks are accepted logs only `Completed`. Fix or remove the failing entry in `~/.codex/hooks.json`; ynh does not touch it.

### on_session_end semantics

`on_session_end` is for cleanup and bookkeeping that is worth doing and safe to lose: flush a log, write a summary, remove a scratch file. Do not put anything on it that must happen.

- **Best-effort and time-boxed.** The vendor gives it a short budget and then moves on. Claude Code gives every `SessionEnd` hook a shared budget of **1.5 seconds** by default; a hook that sets a longer `timeout` raises the shared budget to match, up to **60 seconds** ([code.claude.com/docs/en/hooks](https://code.claude.com/docs/en/hooks)). Codex defaults to **1 second** and allows at most 3 ([learn.chatgpt.com/docs/hooks](https://learn.chatgpt.com/docs/hooks)). **Without a `timeout`** on the hook, every vendor's default applies, so on Claude Code `on_session_end` work must finish within about 1.5 seconds or it is cancelled (CONFIRMED live: a 3 s hook was cancelled). A plugin hook's own `timeout` does **not** raise that budget (code.claude.com/docs/en/hooks, SessionEnd: "Timeouts set on plugin-provided hooks don't raise the budget."; CONFIRMED live, Claude Code, 2026-10-30: `"timeout": 10` on a 3 s hook was still "Hook cancelled" at about 1.5 s). The override is the environment variable `CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS` (milliseconds), which sets the budget and the timeout of each hook without its own `timeout` (Claude Code 2.1.268 and later). See [Claude SessionEnd budget](#claude-sessionend-budget).
- **It cannot block.** There is no decision control. Exit code 2 only shows stderr to the user; output is advisory on every vendor. A `SessionEnd` hook cannot keep a session open.
- **It fires on more than quitting.** On Claude Code it also runs on `/clear`, on `/resume` into another session, on logout and on exit from the prompt (the matcher takes `clear`, `resume`, `logout`, `prompt_input_exit` or `other`). Codex also runs it when a conversation is archived or deleted, and when one has been idle for 30 minutes and no connected client holds it open.
- **It may not fire at all** on a crash, a `kill -9`, a lost connection, or in a cloud agent. Anything that depends on it needs a fallback.
- **Keep scripts fast and idempotent.** The budget is short, and a session that is cleared, resumed and ended can run the same hook several times.

Per vendor:

| Vendor | Native event | Notes |
|--------|--------------|-------|
| Claude Code | `SessionEnd` | 1.5 s shared budget, raised only by `CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS`, up to 60 s (a plugin hook's `timeout` does not raise it); cannot block. CONFIRMED live: fires at the end of a `-p` run, after `Stop`, and a 3 s hook was cancelled ("Hook cancelled") (Claude Code, 2026-10-30) |
| Codex | `SessionEnd` | **Main thread only**, not subagents. 1 s default, 3 s maximum. Always runs synchronously, even with `async`. Its matcher filters `reason`, which is currently always `other` |
| Cursor | `sessionEnd` | Tied to the **IDE session**: cloud agents do not run it. CONFIRMED live to fire from the **CLI** in print mode (cursor-agent 2026.10.01-e373342, 2026-10-30); the IDE is untested. Fire-and-forget; the response is logged and not used |
| Copilot | `SessionEnd` | `reason` is one of complete, error, abort, timeout, user_exit; CONFIRMED live to fire at the end of a `-p` run with `reason: "complete"` (Copilot CLI 1.0.105, 2026-10-30) |
| OpenCode | none | Not supported: OpenCode 2 has no session-end hook, and its event stream has no session-end event (a session persists so it can be resumed; `session.deleted` and `session.archived` are not the end of a run). The hook is not written, and assembly warns |

## Hooks Cursor's CLI does not run

Cursor's docs do not say which hooks the CLI runs. Tested live in print mode (`ynh run -v cursor --trust -- "<prompt>"`, recorded when a person's run started in the run directory and before `ynh run --trust` became ynh's own flag for a folder run's remote includes; cursor-agent 2026.10.01-e373342, 2026-10-30, [ynh #621](https://github.com/eyelock/ynh/pull/621)) with all six events in `.cursor/hooks.json`:

| Canonical event | Cursor event | Print mode |
|-----------------|--------------|------------|
| `before_tool` | `preToolUse` | fires for every tool type seen (Grep, Read, Shell) |
| `after_tool` | `postToolUse` | fires |
| `on_session_start` | `sessionStart` | fires |
| `on_session_end` | `sessionEnd` | fires |
| `before_prompt` | `beforeSubmitPrompt` | **does not fire** |
| `on_stop` | `stop` | **does not fire** |

This is Cursor's behaviour, not ynh's: `cursor-agent -p` run directly, without ynh, skips `beforeSubmitPrompt` and `stop` too (cursor-agent 2026.10.22-27dcf5f, 2026-11-05), and Cursor's [hooks page](https://cursor.com/docs/hooks) and [CLI parameters page](https://cursor.com/docs/cli/reference/parameters) do not say which hooks the CLI runs ([ynh #710](https://github.com/eyelock/ynh/pull/710)).

Also CONFIRMED there: a `Shell` matcher fires only for shell calls, a `Bash` matcher never fires, and a hook script runs with the run directory as its working directory, so a bare `./scripts/x.sh` works. Interactive CLI and IDE behaviour is untested.

So when ynh launches Cursor non-interactively (`ynh run` with a prompt and no `--interactive`) and the assembled hooks include `before_prompt` or `on_stop`, it prints a warning naming each event. A person's own `ynh run -v cursor` gives Cursor the hooks in the plugin it passes ([Hook script paths](#hook-script-paths)); which events print mode runs from a plugin has not been checked, and the same warnings print. The `ynh agent run` worker starts in the task's worktree and is not given the harness's hooks, so before its first turn ynh warns for every event the harness hooks, `before_tool` included. Its `on_session_start` and `before_tool` hooks were seen not to run ([L36](vendor-parity.md#l36-the-cursor-backend-not-shown-live)); the other events were not run live.

```
warning: hook event before_tool: ynh does not give Cursor's worker the harness's hooks, so they will not run this session; the tools they guard run unchecked by them
  Fix: use another backend if the run depends on these hooks
```

A non-interactive `ynh run` warning reads:

```
warning: hook event on_stop: Cursor's CLI does not run stop hooks in print mode (confirmed live), so those hooks will not fire this session
```

## Events a vendor cannot express

ynh never drops a hook silently. If a vendor has no equivalent for a canonical event, assembly and export print a warning naming the event and the vendor, and leave that hook out of that vendor's file; every other vendor still gets it:

```
warning: hook event on_session_end has no equivalent on cursor, so it is not written
```

`ynd validate` and `ynd lint` report the same thing as a **warning**, not an error, for the vendors the harness targets (its `default_vendor`, or every vendor when it sets none). Today all six events map on Claude Code, Codex, Cursor and Copilot; OpenCode maps five and declares `on_session_end` unsupported, so this fires for an `on_session_end` hook on OpenCode and for a matcher the vendor cannot honour (see [Matchers](#matchers)). `make check-vendor-parity` requires every canonical event to be either mapped or declared unsupported, with a reason, for every vendor, so a new event cannot be forgotten on one of them.

### How `ynh run` prints these warnings

The samples above show a warning on its own, as `ynd preview`, `ynd export` and `ynh agent run` print it. `ynh run` holds every warning its setup raises (assembly, workspace folders, hooks, isolation and the vendor adapter's own launch) and prints them together, numbered, after the `Launching ...` line (which names the vendor's CLI, so `agent` for Cursor) and just before the vendor starts, so none scrolls away behind the vendor's own output:

```
Launching agent...
warning 1 of 2: hook matcher "Bash" on before_tool is written to Cursor as-is, but Cursor matches tool types such as Shell, Read and Write, so a Claude tool name like Bash will not match
  Fix: use Cursor's tool types in the matcher on before_tool, such as Shell for Bash and Write for Edit
warning 2 of 2: hook event on_stop: Cursor's CLI does not run stop hooks in print mode (confirmed live), so those hooks will not fire this session
```

Cursor's print-mode hooks above are one adapter launch warning. The ones that are not in the batch: a warning raised after the vendor's process has started, and the plain notes ynh prints as it goes ("ynh: ... runs from a folder", "auto-approve: ...", the `session:` notes, a tool a vendor cannot deny, the telemetry relay's own notes), which are not warnings and print where they happen. The telemetry notices, and the notice about a relay setting that is neither on nor off, are warnings: `ynh run` raises them during setup, so it holds them and they join the numbered batch. Under `ynh agent run` they are not held: each prints as it is raised and is also listed in the result's `warnings` (see [Agent](agent.md)). A run that stops before it launches prints what it held, still numbered, as it ends.

## Manifest Format

Hooks are declared under the top-level `hooks` key in `.agents/harness/plugin.json`. Each event maps to an array of hook entries:

```json
{
  "name": "my-harness",
  "version": "0.1.0",
  "hooks": {
    "before_tool": [
      {
        "matcher": "Bash",
        "command": "/usr/local/bin/check-dangerous-commands.sh"
      }
    ],
    "after_tool": [
      {
        "command": "/usr/local/bin/run-linter.sh"
      }
    ],
    "on_stop": [
      {
        "command": "/usr/local/bin/cleanup.sh"
      }
    ]
  }
}
```

Each hook entry has:

| Field | Required | Description |
|-------|----------|-------------|
| `command` | Yes | Shell command to execute |
| `matcher` | No | Pattern to scope the hook. Tool name for `before_tool` and `after_tool`; on Claude Code and Codex it also filters the `on_session_start` source and the `on_session_end` reason. See [Matchers](#matchers) |
| `timeout` | No | Most seconds the vendor lets the command run: a whole number from 1 to 3600. See [Timeout](#timeout) |

### Timeout

`timeout` is written to the vendor's own field when it has one. Left out, the vendor's default applies (Claude 600 s for a command hook and a shared 1.5 s for `SessionEnd`, Codex 600 s and 1 s for `SessionEnd`, Copilot 30 s, Cursor platform-dependent, OpenCode 60 s).

| Vendor | Field written | Cap ynd applies | Source |
|--------|---------------|-----------------|--------|
| Claude Code | `timeout` (seconds) | `on_session_end`: 60 | [code.claude.com/docs/en/hooks](https://code.claude.com/docs/en/hooks): "Seconds before canceling". It bounds the one hook but, for a plugin's `SessionEnd` hook, does not raise the shared budget; see [Claude SessionEnd budget](#claude-sessionend-budget) |
| Codex | `timeout` (seconds) | `on_session_end`: 3 | [learn.chatgpt.com/docs/hooks](https://learn.chatgpt.com/docs/hooks): "The `timeout` field is in seconds"; `SessionEnd` defaults to 1 and supports up to 3 |
| Cursor | `timeout` (seconds) | none documented | [cursor.com/docs/hooks](https://cursor.com/docs/hooks), "Command format": per-script `timeout` in seconds |
| OpenCode | `timeout` (seconds), in the generated plugin's hook table | none | OpenCode has no hook config; the generated plugin runs each command with that many seconds, 60 when none is set, and a hook that times out lets the call proceed. The plugin reports it on stderr, which `opencode run` shows only with both `--standalone` and `--print-logs`; ynh already passes `--standalone`, so add `--print-logs` (see [OpenCode hooks are a generated plugin](#opencode-hooks-are-a-generated-plugin)) |
| Copilot | `timeoutSec` (seconds) | none documented | [docs.github.com: hooks configuration](https://docs.github.com/en/copilot/reference/hooks-configuration): "Timeout in seconds. Default: 30". CONFIRMED live (Copilot CLI 1.0.105, 2026-10-30): of two 3 s `SessionStart` hooks, `timeoutSec: 1` was killed before finishing and `timeoutSec: 10` completed |

The 3600-second schema maximum is ynh's own bound; no vendor documents a general one. Where a vendor caps an event below the request, ynd writes the cap and prints a warning naming the event, the vendor, the requested value and the cap, rather than refuse: the hook still runs, with the longest budget the vendor allows, and the other vendors get the value as asked. If a vendor has **no** timeout field, ynd writes none and warns that the vendor's default applies instead; `ynd validate` and `ynd lint` report the same warning for the vendors the harness targets. All five vendors have a field today, and `make check-vendor-parity` requires every vendor to declare whether it does.

```
warning: hook timeout 120s on on_session_end exceeds the 60s claude allows for it, so 60s is written
  Fix: set the hook's timeout to 60 or less
```

The vendors' own timeouts and `SessionEnd` budgets are described under [on_session_end semantics](#on-session-end-semantics).

#### Claude SessionEnd budget

Claude Code ignores the `timeout` of a plugin-provided `SessionEnd` hook when it sets the budget, so writing `timeout` alone does not let an `on_session_end` hook run past about 1.5 s. The override is `CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS`, in milliseconds (it sets the budget and the timeout of each hook without its own, since Claude Code 2.1.268). ynh handles the two cases differently:

- **Sessions ynh launches** (`ynh run`, `ynd preview`'s launch, and the Claude worker of `ynh agent run`): when any assembled `on_session_end` hook has a `timeout`, ynh sets the variable in Claude's environment to the largest such timeout times 1000, capped at 60000 (CONFIRMED live, Claude Code, 2026-10-30: a 3 s `on_session_end` hook with `timeout: 10` is cancelled at about 1.5 s with the per-hook timeout alone, and runs to completion once ynh sets the variable). The per-hook `timeout` is still written, since it bounds that hook. A value you already set is never overridden; if it is lower than the hooks ask for, ynh warns. (The agent worker's environment is an allowlist, so your value counts there only if you passed it through with `env_passthrough`.)
- **Exports**: ynh cannot set an environment, so the export warns when an `on_session_end` hook has a `timeout` above 1.5 s: `claude ignores a plugin hook's timeout for SessionEnd, so on_session_end will be cancelled after about 1.5 s`, with the fix `set CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS=10000 in the environment that launches Claude Code`. Set it yourself.

### Matchers

A matcher is written exactly as declared. Claude Code and Codex take it on every event; the others scope it more narrowly:

| Vendor | Where the matcher is written | Matched against |
|--------|------------------------------|-----------------|
| Claude Code | every event | tool name (`Bash`, `Edit\|Write`), session source or end reason |
| Codex | every event (ignored by `UserPromptSubmit` and `Stop`) | tool name, session source, end reason |
| Cursor | `preToolUse` and `postToolUse` only | Cursor's tool type as a regex: `Shell`, `Read`, `Write`, `Grep`, `Delete`, `Task`, `MCP:<tool>` |
| Copilot | `PreToolUse` and `PostToolUse` only | the tool name; `PreToolUse` takes Claude-style names (`Bash`, `Edit\|Write`) |
| OpenCode | `before_tool` and `after_tool` only (ynh warns when a matcher is set on another event) | an anchored regex tested against OpenCode's tool id and the Claude names that map to it (`Bash` matches `shell`); see [OpenCode hooks are a generated plugin](#opencode-hooks-are-a-generated-plugin) |

On a Cursor event with no documented matcher the matcher is left out and a warning says the hook runs unfiltered. On Cursor `preToolUse`, a Claude tool name such as `Bash` will not match (Cursor calls it `Shell`); ynd writes the matcher as-is and warns when it sees `Bash`, `Edit` or `MultiEdit`.

#### Codex matcher syntax

Codex reads a matcher in one of three ways:

- `""` or `*` matches everything.
- ASCII letters, digits, `_` and `|` only, such as `Bash` or `Edit|Write`, are exact names.
- Anything else is a [Rust regex](https://docs.rs/regex/1.12.3/regex/#syntax). It has no look-around (`(?=…)`, `(?!…)`, `(?<=…)`, `(?<!…)`) and no backreferences (`\1`), and a literal `{` must be written `\{`.

Codex only warns about a matcher it cannot parse, drops that hook and carries on, so a guard would not be enforced. ynh instead refuses to run or export such a harness for Codex, naming the matcher and its event. `ynd validate` and `ynd lint` report the same matcher as a warning when the harness targets Codex. This applies to `before_tool`, `after_tool`, `on_session_start` and `on_session_end`; Codex ignores a matcher on `before_prompt` and `on_stop`.

Two limits of the check: a `\p{…}` class must name a Unicode general category or script (ynh refuses other property names, including ones Codex knows), and the Rust crate's compiled-size limit is not checked.

## Vendor Translation

Each vendor uses different event names and config file formats. GitHub Copilot CLI's hooks are generated too and were verified live (Copilot CLI 1.0.105); read [Copilot format and trust](#copilot-format-and-trust) for what was and was not tested.

### Event Name Mapping

| Canonical | Claude Code | Cursor | Codex | Copilot | OpenCode |
|-----------|-------------|--------|-------|---------|----------|
| `before_tool` | `PreToolUse` | `preToolUse` | `PreToolUse` | `PreToolUse` | `tool` hook `execute.before` |
| `after_tool` | `PostToolUse` | `postToolUse` | `PostToolUse` | `PostToolUse` | `tool` hook `execute.after` |
| `before_prompt` | `UserPromptSubmit` | `beforeSubmitPrompt` | `UserPromptSubmit` | `UserPromptSubmit` | `session` hook `prompt` |
| `on_stop` | `Stop` | `stop` | `Stop` | `Stop` | event `session.execution.succeeded` / `session.execution.failed` |
| `on_session_start` | `SessionStart` | `sessionStart` | `SessionStart` | `SessionStart` | run by ynh before launch |
| `on_session_end` | `SessionEnd` | `sessionEnd` | `SessionEnd` | `SessionEnd` | *none*: no session-end hook or event |

Sources: [Claude Code](https://code.claude.com/docs/en/hooks), [Codex](https://learn.chatgpt.com/docs/hooks) (12 events; `developers.openai.com/codex/hooks` redirects there), [Cursor](https://cursor.com/docs/hooks), [Copilot](https://docs.github.com/en/copilot/reference/hooks-configuration).

Cursor's `before_tool` and `after_tool` used to map to `beforeShellExecution` and `afterFileEdit`, which cover shell commands and file edits only. They now map to `preToolUse` and `postToolUse`, which fire for any tool (Shell, Read, Write, Grep, Delete, Task, MCP), so the two events mean the same on Cursor as on Claude Code and Codex. A harness whose Cursor hooks relied on the narrower scope will now see them run on more tools; scope them with a `matcher` (`Shell`, `Write`).

Copilot accepts the same events in camelCase (`preToolUse`, `agentStop`, `userPromptSubmitted`, ...) with camelCase payload fields, or in PascalCase with the VS Code compatible, Claude-shaped snake_case payload. ynd writes **PascalCase**, so a hook script reads the same payload fields as on Claude Code and a canonical matcher keeps its Claude tool names.

OpenCode's entries are hooks and events of a generated plugin, not config keys; see [OpenCode hooks are a generated plugin](#opencode-hooks-are-a-generated-plugin). OpenCode has nothing that fires when a session ends, so an `on_session_end` hook is not written for it and ynh warns.

### Config File Locations

| Vendor | Format |
|--------|--------|
| Claude Code | Three-level nesting: event > matcher group > hook array |
| Cursor | Flat: event > hook array (with `"version": 1` required) |
| Codex | Three-level nesting: event > matcher group > hook array (same structure as Claude) |
| Copilot | Flat: event > array of `{"type": "command", "command": ..., "cwd": ".", "matcher": ...}` entries, with `"version": 1` |
| OpenCode | No config format: a generated TypeScript plugin that runs each hook command |

Each vendor reads hooks from a different file depending on how the harness reaches it: a session in a project directory, or an installed plugin. ynh writes each file only where that vendor reads it:

| Vendor | Session (`ynh run`, `ynd preview`, `ynh agent`) | Plugin (`ynd export`) |
|--------|--------------------------------------------------|-----------------------------------------------|
| Claude Code | `.claude/hooks/hooks.json`: `ynh run` passes `.claude/` as `--plugin-dir`, so this is `hooks/hooks.json` at that plugin's root | `hooks/claude.json`, named by `"hooks"` in `.claude-plugin/plugin.json` |
| Cursor | `.cursor/hooks.json`, the only project-level path Cursor reads ([cursor.com/docs/hooks](https://cursor.com/docs/hooks)) | `hooks/cursor.json`, named by `"hooks"` in `.cursor-plugin/plugin.json` |
| Codex | `.codex/hooks.json`, read from a trusted project's `.codex/` layer ([developers.openai.com/codex/hooks](https://developers.openai.com/codex/hooks)) | `hooks/codex.json`, named by `"hooks"` in `.codex-plugin/plugin.json` |
| Copilot | `.copilot/hooks/hooks.json`: the `hooks/hooks.json` of the `.copilot/` plugin directory `ynh run` passes as `--plugin-dir`. CONFIRMED, all six events | `hooks.json` at the plugin root for a Copilot-only export (CONFIRMED). In a merged package with Claude, none: Copilot reads `hooks/claude.json` |
| OpenCode | `.opencode/plugins/ynh-hooks.ts`, auto-discovered from the `OPENCODE_CONFIG_DIR` bundle `ynh run` launches with | none: OpenCode has no plugin manifest, so an export carries the same generated file but nothing loads it as a plugin |

The document is the same in a vendor's session file and its plugin file except, on Cursor, Codex and Copilot, for commands that start with `./`, which reach the harness's script from a different root in each (see [Hook script paths](#hook-script-paths)). A plugin never reads a session path, so an export does not carry `.claude/hooks/`, `.cursor/hooks.json`, `.codex/hooks.json` or `.copilot/hooks/`, and a session assembly does not carry `hooks/<vendor>.json` or a root `hooks.json`.

#### Why a plugin's hooks are not in `hooks/hooks.json`

Every vendor's plugin loader has a default hooks file, `hooks/hooks.json` at the plugin root, and a manifest `"hooks"` field that can name another file. They differ in how the two combine:

| Vendor | Default plugin hooks file | Manifest `"hooks"` field | Source |
|--------|---------------------------|--------------------------|--------|
| Claude Code | `hooks/hooks.json` | Path, inline object or array. **Merged with** `hooks/hooks.json`, which loads whenever it exists | [code.claude.com/docs/en/plugins-reference](https://code.claude.com/docs/en/plugins-reference) |
| Cursor | `hooks/hooks.json` | Path or inline object. **Replaces** folder discovery: the default file is not also read | [cursor.com/docs/reference/plugins](https://cursor.com/docs/reference/plugins) |
| Codex | `hooks/hooks.json` | Path, inline object or array, in `.codex-plugin/plugin.json` for a legacy package. **Replaces** default-file discovery | [developers.openai.com/codex/plugins/build](https://developers.openai.com/codex/plugins/build) |
| Copilot CLI | `hooks.json` or `hooks/hooks.json` | Path or inline object. The docs do not say whether it replaces or adds to the defaults | [docs.github.com: CLI plugin reference](https://docs.github.com/en/copilot/reference/cli-plugin-reference) |

A merged export puts every vendor's manifest in one plugin root, and the vendors' formats differ (Cursor's flat `preToolUse` against Claude's nested `PreToolUse`). A shared `hooks/hooks.json` could therefore serve at most one of them, and because Claude Code loads that file even when its manifest names another, no other vendor's format could ever go there. So ynh writes no `hooks/hooks.json` into a plugin. Each vendor gets its own file, `hooks/<vendor>.json`, and its manifest names it in `"hooks"`; Cursor and Codex then read that file instead of the default, and Claude Code reads it alongside a default that is not there. No vendor reads another's format. Copilot is the exception to the rule: its hooks go in a root `hooks.json`, a default name that Claude Code, Cursor and Codex do not read, because its manifest is Claude's and cannot name a second file (see [Copilot format and trust](#copilot-format-and-trust)).

A single-vendor export uses the same layout, so every plugin ynh writes follows one rule and a per-vendor export can be combined with another by hand without a clash. A manifest names a hooks file only when the harness has hooks for that vendor, because a plugin loader rejects a `"hooks"` path that does not exist.

Copilot has no manifest of its own: it reads `.claude-plugin/plugin.json`, the file Claude writes, which names `hooks/claude.json` when the package carries Claude's hooks. Which file Copilot loads depends on the layout (CONFIRMED live, Copilot CLI 1.0.105, 2026-10-30; each hook fired exactly once in all three):

| Layout | Copilot loads | Why |
|--------|---------------|-----|
| Copilot-only export | root `hooks.json` | the manifest names no hooks file, so the default is read |
| Merged package that includes Claude | `hooks/claude.json`, the file the manifest's `hooks` field names; it **ignores** a root `hooks.json` | an explicit path replaces the default. ynd therefore writes no root `hooks.json` there |
| Merged package without Claude | root `hooks.json` | as for a Copilot-only export |
| Agent Plugins export | `com.github.copilot/hooks/hooks.json` | the namespace path |

### OpenCode hooks are a generated plugin

OpenCode 2 has no declarative hook config, so ynh generates `.opencode/plugins/ynh-hooks.ts` in the run directory and OpenCode discovers it. The plugin runs each hook command with Claude-shaped JSON on stdin; edits to it are overwritten on the next run. The mapping:

| ynh event | Behaviour on OpenCode |
|-----------|-----------------------|
| `before_tool` | Exit code 2 throws, which blocks the call; the hook's stderr is the tool error the model sees. The tool does not run |
| `after_tool` | Runs after the call and cannot reject the result. The payload carries Claude's `file_path`, `old_string` and `new_string` beside OpenCode's own input keys |
| `before_prompt` | Exit code 2 does block, before the model is called, but OpenCode surfaces only an opaque `UnexpectedStatus: 500`, not the hook's message. Prefer logging in a prompt hook over blocking |
| `on_session_start` | Run by ynh once before it launches OpenCode, not by the plugin. Cannot block; a matcher is ignored; its output reaches the model through `AGENTS.md` (see [on_session_start output becomes model context](#on-session-start-output-becomes-model-context)) |
| `on_stop` | Comes from the event stream (`session.execution.succeeded` / `.failed`), once per turn. Cannot block; a matcher is ignored |
| `on_session_end` | Not supported: nothing in OpenCode 2 fires when a session ends. Not written; assembly warns |

Matchers on `before_tool` and `after_tool` are written with Claude's tool names and mapped to OpenCode's ids, so `Bash` fires on OpenCode's `shell`, `Edit` on `edit`, and a native id such as `shell` works too. A matcher is an anchored regex tested against the OpenCode id and every Claude name that maps to it. The plugin tests it as a JavaScript regex, so ynh refuses at generate time any matcher JavaScript would reject or read differently from the other vendors' RE2: inline flags and named groups such as `(?i)` and `(?P<name>...)` (only `(?:...)` is allowed), POSIX classes such as `[[:alpha:]]`, escapes such as `\A`, `\z`, `\Q...\E`, `\pL` and `\x{41}` (`\d`, `\s`, `\w`, `\b`, `\x41` and escaped punctuation are fine), and a `]` first in a class (write `\]`).

A hook that cannot run (it times out, is killed or fails to start) lets the call proceed, as does one that exits with anything but 0 or 2, and a matcher JavaScript cannot compile makes its hook never run. The plugin reports each of these on stderr as a `[ynh hook]` line naming the command, but OpenCode does not pass a plugin's stderr through by default: `opencode run` shows it only with **both** `--standalone` and `--print-logs` (CONFIRMED live for a timeout, OpenCode 2.2.3, 2026-10-30: `[ynh hook] ...: did not run to completion (spawnSync sh ETIMEDOUT)` appeared with both flags, and with neither, only `--standalone` or only `--print-logs` nothing was shown although the hook ran and was killed). OpenCode's own `--help` gives the reason: `--print-logs` prints logs to stderr, but "server logs require --standalone".

ynh launches every OpenCode session with `--standalone` already, so through ynh the one flag to add is `--print-logs`, passed through to OpenCode like any other vendor flag:

```bash
ynh run <harness> --print-logs -- "<prompt>"
```

(or `<launcher> --print-logs -- "<prompt>"`). It takes no value, so it needs no `=` form. CONFIRMED live, OpenCode 2.2.3, 2026-10-30: with a prompt, which ynh runs as `opencode run --standalone`, the `[ynh hook]` timeout report appeared with `--print-logs` and not without it, though the hook ran and was killed both times. Only that one-shot `opencode run` was checked; the interactive TUI that `ynh run <harness>` opens without a prompt was not, so whether it shows the report there is unconfirmed.

`on_stop` rides OpenCode's event stream rather than a documented hook, so it is the most likely to change in a later OpenCode release. Each MCP tool call fires the tool hooks under OpenCode's id `<server>_<tool>`, and a matcher written as on Claude Code, `mcp__<server>__<tool>`, matches it: exit code 2 blocks the call before the server sees it. What else fires depends on whether the agent may use OpenCode's `execute` tool. By default it may, and OpenCode's Code Mode is on: the model writes code in one `execute` tool that calls the server's tools, and the tool hooks fire for that `execute` call as well as for each MCP tool it calls. A block then also stops the rest of the `execute` call's code, so other tools it would have called in the same call do not run. A hook with no matcher runs for each MCP tool but not for the `execute` call, so it does not run twice for one MCP call; a matcher that names `execute` does run for it. An agent with a Claude `tools:` list may not use `execute` (ynh denies every tool the list does not name), so Code Mode is off for it: its granted MCP tools are ordinary tools, there is no `execute` call to fire hooks or to stop, and a block stops only the MCP call itself. Blocking with an `mcp__` matcher was confirmed live in both cases. The payload's `tool_name` is Claude's form on OpenCode too, so one hook script works on every vendor: `Bash` for a shell call, and `mcp__echo__ynh_ping` for the MCP tool OpenCode calls `echo_ynh_ping`. ynh gives the generated plugin the names of every MCP server in the session (the harness's own, its includes' and its delegates') and splits OpenCode's id on the longest server name that prefixes it, so a server whose name contains an underscore maps exactly. An id that no known server prefixes, such as OpenCode's own `opencode_list_mcp_resources`, keeps OpenCode's id as its `tool_name`.

### Hook script paths

A command such as `./scripts/guard.sh` names a script relative to the harness that declares it: `scripts/guard.sh` in the harness's own tree. Wherever the hooks end up, in a session's run directory or an installed plugin, the harness tree is not there, so ynh copies the script alongside the hooks and makes the command reach the copy. It does this for a command whose first characters are `./`, and only those; an absolute path (`/usr/local/bin/lint.sh`), a command already anchored to a variable (`$CLAUDE_PROJECT_DIR/x.sh`) and a PATH-style command (`make check`) are written exactly as declared.

| Vendor | Session (`ynh run`, `ynd preview`, `ynh agent`) | Plugin (`ynd export`) |
|--------|--------------------------------------------------|-----------------------------------------------|
| Claude Code | `"${CLAUDE_PLUGIN_ROOT}"/scripts/guard.sh`, script copied to `.claude/scripts/guard.sh`: the `--plugin-dir` plugin root | `"${CLAUDE_PLUGIN_ROOT}"/scripts/guard.sh`: the installed plugin ([code.claude.com/docs/en/plugins-reference](https://code.claude.com/docs/en/plugins-reference)) |
| Cursor | `./scripts/guard.sh`, unchanged, script copied to `scripts/guard.sh` in the run directory | `"${CURSOR_PLUGIN_ROOT}"/scripts/guard.sh`, which Cursor expands in a plugin hook command ([cursor.com/docs/reference/plugins](https://cursor.com/docs/reference/plugins)) |
| Codex | script copied to `scripts/guard.sh` in the run directory; in a session the hook is declared inline, with the command anchored to the run directory's absolute path (`'/path/to/run-dir'/scripts/guard.sh`), because Codex starts elsewhere | `"${PLUGIN_ROOT}"/scripts/guard.sh`; Codex exports `PLUGIN_ROOT` to plugin hook commands ([developers.openai.com/codex/plugins/build](https://developers.openai.com/codex/plugins/build)) |
| Copilot | `"${PLUGIN_ROOT}"/scripts/guard.sh`, script copied to `.copilot/scripts/guard.sh`: the `--plugin-dir` plugin root (CONFIRMED to expand) | `"${PLUGIN_ROOT}"/scripts/guard.sh`; in a merged package with Claude it reads `hooks/claude.json`, with Claude's `${CLAUDE_PLUGIN_ROOT}`, which Copilot also sets |
| OpenCode | `./scripts/guard.sh`, script copied to `.opencode/scripts/guard.sh`; the generated plugin anchors the command to its own location (`YNH_HOOK_ROOT`), not the working directory | none: no OpenCode plugin export |

The variable is quoted so an install path with spaces stays one word, as Claude Code's reference recommends.

**In a plugin, a `./` script is part of the plugin.** The plugin is installed somewhere else, away from the harness and from any project, so the only script its hooks can rely on is one that ships inside it. The export therefore copies each `./` script a hook runs from the harness directory to the same path in the plugin, keeping its mode: a harness with `scripts/guard.sh` and the hook `./scripts/guard.sh --strict` exports a plugin carrying `scripts/guard.sh`. Only the command's first word is taken as the script. A `./` script that is not a file in the harness, or that climbs out of it (`./../x.sh`), is not copied, and the export prints a warning naming it:

```
warning: hook script ./scripts/missing.sh is not a file in the harness, so the plugin does not carry it
  Fix: add the script at ./scripts/missing.sh in the harness, or change the hook's command
```

The hook is still written, anchored to the plugin root, so it will not find the script. To run a script that belongs to the project rather than to the plugin, anchor it yourself (`$CLAUDE_PROJECT_DIR/scripts/x.sh` on Claude Code) and it is left alone.

Copilot's documentation does not say whether a plugin-root variable reaches a hook command, but it does: `PLUGIN_ROOT`, `CLAUDE_PLUGIN_ROOT` and `COPILOT_PLUGIN_ROOT` are all set to the plugin directory, and `"${PLUGIN_ROOT}"/...` expands (live, Copilot CLI 1.0.105, [ynh #621](https://github.com/eyelock/ynh/pull/621)). ynd anchors Copilot's `./` scripts to `${PLUGIN_ROOT}`.

**In a session, a `./` script is part of the run directory.** `ynh run`, `ynd preview` and the agent loop copy each `./` script a hook runs into the run directory, by the same rules as an export (first word only, a regular file inside the harness, mode kept), and warn about any they cannot carry:

```
warning: hook script ./scripts/missing.sh is not a file in the harness, so the session does not carry it
  Fix: add the script at ./scripts/missing.sh in the harness, or change the hook's command
```

Where the copy goes follows where each vendor runs session hooks from:

- **Claude Code** reads the session hooks from the `.claude/` directory `ynh run` passes as `--plugin-dir`. Claude loads a `--plugin-dir` plugin in place and sets `${CLAUDE_PLUGIN_ROOT}` to it for that plugin's hook commands ([code.claude.com/docs/en/plugins/loading](https://code.claude.com/docs/en/plugins/loading)), so the script is copied to `.claude/scripts/guard.sh` and the command is anchored there. `ynh run` still starts Claude in your project, so the command no longer depends on the agent's working directory.
- **Copilot** reads the session hooks from the same `.copilot/` plugin directory, so the script is copied to `.copilot/scripts/guard.sh` and anchored with `${PLUGIN_ROOT}` (CONFIRMED to expand).
- **Cursor** runs project hooks from the project root ([cursor.com/docs/hooks](https://cursor.com/docs/hooks)), and **Codex** runs hooks in the session's working directory ([developers.openai.com/codex/hooks](https://developers.openai.com/codex/hooks)). A person's own `ynh run` on Cursor starts in your project and gets the hooks in a plugin in the snapshot: Cursor runs a plugin hook in the plugin's folder, so ynh puts `cd "$CURSOR_PROJECT_DIR" && ` before each, and a `./` script stays at `"${CURSOR_PLUGIN_ROOT}"/`. For a Cursor session that starts in a run directory the script is copied to the run directory's root, so the bare `./scripts/guard.sh` reaches it (an `ynh agent run` worker starts in the task's worktree instead: [what was seen](levers.md#what-a-session-start-hook-saw)). Every Codex session starts elsewhere: a person's `ynh run` in your project, a delegate session in its parent's folder, and each turn of `ynh agent run --backend codex` in the task's worktree. There the hooks are declared inline, and a bare `./scripts/guard.sh` would name a file in that folder, not the harness's copy, which could be a script of the project's own run under the harness's acceptance. So ynh anchors a `./` command to the run directory's absolute path, quoted as one word, and the hash Codex is told to trust is the hash of that anchored text. An absolute command, or one already anchored, is left as declared. Only a command that begins with `./` is anchored: a script named after another word (`bash ./scripts/guard.sh`) is not, so write the harness's own script as the command's first word.

A `./` command therefore means the harness's script in a session too, not a file in your project. To run a script that belongs to the project, anchor it yourself (`$CLAUDE_PROJECT_DIR/scripts/x.sh` on Claude Code) or give an absolute path, and it is left alone. `ynh hook export`, which writes your project's own `.claude/settings.json`, is the exception: there the hooks belong to the project, and a `./` command is anchored to `$CLAUDE_PROJECT_DIR` (see [Running hooks in a plain Claude session](#running-hooks-in-a-plain-claude-session)).

### Running hooks in a plain Claude session

`ynh run` activates the harness's hooks through `--plugin-dir`, but that only covers sessions started by `ynh run`. To make hooks, and the sensors that depend on them, fire when you simply open the repo in Claude Code, declare them in the project's own `.claude/settings.json`, the file Claude auto-loads for every session in that directory. This is a separate deployment mode from `ynh run`:

| Mode | Hooks come from | When hooks fire |
|------|-----------------|-----------------|
| `ynh run` (staging dir + `--plugin-dir`) | assembled `.claude/hooks/hooks.json` | every `ynh run` session, no install step |
| Plain `claude` in the project | project `.claude/settings.json` | every session, automatically |

For an always-on, sensor-driven repo, declare the hooks once in `.agents/harness/plugin.json` (canonical names) and let ynh write them into the settings file:

```bash
ynh hook export <harness> --target settings   # → .claude/settings.json (committed, team-wide)
ynh hook export <harness> --target local      # → .claude/settings.local.json (gitignored, personal)
ynh hook export <harness> --target settings --dry-run   # preview, write nothing
```

`hook export` translates canonical events to Claude-native names, applies the nested shape, and anchors relative command paths to `$CLAUDE_PROJECT_DIR` (see rules below). It **merges** — non-hook keys (`permissions`, `env`, …) and your own existing hooks are preserved, and re-running adds nothing already present, so it's safe to run repeatedly. `--target` is required; there is no default, so you always choose committed vs. personal explicitly.

Then confirm the wiring:

```bash
ynh doctor   # among its checks: .claude/settings.json + settings.local.json for the traps below
```

`ynh doctor`'s hook-wiring check flags canonical names that leaked into a settings file (where Claude ignores them), cwd-relative hook commands, and a project with no settings file at all (hooks declared but not wired).

If you hand-author the settings file instead, three rules:

1. **Use Claude-native event names and the nested shape** — `PreToolUse`, `PostToolUse`, `UserPromptSubmit`, `Stop`, each `{ "matcher": …, "hooks": [ { "type": "command", "command": … } ] }`. The canonical names (`before_tool`, `on_stop`, …) are valid **only** in `.agents/harness/plugin.json`; Claude silently ignores them in `settings.json`. Don't copy the `plugin.json` shape into `settings.json`.
2. **Anchor command paths to `$CLAUDE_PROJECT_DIR`** — `$CLAUDE_PROJECT_DIR/tools/hooks/foo.sh`. Claude runs each hook via `/bin/sh` in the **agent's current working directory**, not the project root, so a relative path like `./tools/hooks/foo.sh` silently breaks the moment the agent does `cd` into a subdirectory — and a *blocking* guard hook then fails open (stops guarding) without erroring. `$CLAUDE_PROJECT_DIR` is cwd-independent; it's also more portable than an absolute path, since `settings.json` is checked in and shared across machines.
3. **Keep the canonical declarations in `plugin.json` too** if you also use `ynh run` or `ynd export`, since they activate there through `--plugin-dir` for Claude, and for Codex and Cursor.

Example `.claude/settings.json` (what `hook export` produces):

```json
{
  "hooks": {
    "PostToolUse": [
      { "matcher": "Edit|Write", "hooks": [ { "type": "command", "command": "$CLAUDE_PROJECT_DIR/tools/hooks/after-edit-sensor.sh" } ] }
    ],
    "Stop": [
      { "hooks": [ { "type": "command", "command": "$CLAUDE_PROJECT_DIR/tools/hooks/on-stop-sensors.sh" } ] }
    ]
  }
}
```

The `Stop` entry above needs the loop-guard and output-routing discipline described in [on_stop output semantics](#on-stop-output-semantics-claude).

### Claude Code Format

Claude uses a three-level structure. Hook entries are grouped by matcher, and each group contains an array of inner hooks:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          { "type": "command", "command": "/usr/local/bin/check-dangerous-commands.sh" }
        ]
      }
    ]
  }
}
```

### Cursor Format

Cursor uses a flat structure with a required `"version": 1` field. A matcher is written only on `preToolUse` and `postToolUse`, where Cursor matches it against its tool type (`Shell`, `Read`, `Write`, ...); on other events all hooks fire unconditionally:

```json
{
  "version": 1,
  "hooks": {
    "preToolUse": [
      { "command": "/usr/local/bin/check-dangerous-commands.sh", "matcher": "Shell" }
    ]
  }
}
```

### Codex Format

Codex uses the same three-level nesting structure as Claude. Hook entries are grouped by matcher, and each group contains an array of inner hooks:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          { "type": "command", "command": "/usr/local/bin/check-dangerous-commands.sh" }
        ]
      }
    ]
  }
}
```

### Copilot Format and Trust

Copilot uses a flat structure with `"version": 1`, like Cursor, and PascalCase event names ([docs.github.com: hooks configuration](https://docs.github.com/en/copilot/reference/hooks-configuration)):

```json
{
  "version": 1,
  "hooks": {
    "PreToolUse": [
      { "type": "command", "command": "/usr/local/bin/check-dangerous-commands.sh", "matcher": "Bash" }
    ]
  }
}
```

`command` is the cross-platform field; Copilot copies it to `bash` and `powershell` when those are absent. ynd writes `timeoutSec` only when the hook declares a `timeout` (CONFIRMED live that Copilot honours it, Copilot CLI 1.0.105), otherwise Copilot's default of 30 seconds applies, and it writes a matcher only on `PreToolUse` and `PostToolUse`.

**Where Copilot reads hooks.** Copilot combines hooks from several places: policy files, `.github/hooks/*.json` in the repository, a `hooks` field in `.github/copilot/settings.json` (and `.claude/settings.json`), `~/.copilot/hooks/*.json`, and the `hooks.json` or `hooks/hooks.json` of an installed plugin. ynd generates the **plugin** route only: `.copilot/hooks/hooks.json` for a session (the `--plugin-dir` directory) and `hooks.json` at the root of an export. It does not write into your repository's `.github/hooks/`, because that is the route the docs gate behind trust (below), and a hook written there would run for everyone who clones the repository. Copilot's Agent Plugins export (`ynd export --format agent-plugin`) carries the same file at `com.github.copilot/hooks/hooks.json`, the path the specification and Copilot's reference give.

**Verified live (Copilot CLI 1.0.105, 2026-10-30, [ynh #621](https://github.com/eyelock/ynh/pull/621)).** Run with `ynh run -v copilot` in a scratch folder:

- All six events fire from `.copilot/hooks/hooks.json` loaded by `--plugin-dir`, **in an untrusted folder**. Plugin hooks do not need folder trust.
- `PLUGIN_ROOT`, `CLAUDE_PLUGIN_ROOT` and `COPILOT_PLUGIN_ROOT` are all set to the plugin directory, so `"${PLUGIN_ROOT}"/...` expands (#497).
- **Without `cwd`, a hook runs in the plugin directory**, not the project. ynh writes `"cwd": "."` on every Copilot hook entry, which Copilot resolves against the repository root ([Copilot hooks reference](https://docs.github.com/en/copilot/reference/hooks-configuration): "Working directory for the command (relative to repository root or absolute)"). So Copilot hooks run from the repository root, like the other vendors, and a relative command such as `bash scripts/wake.sh` finds the project's script (CONFIRMED live, Copilot CLI 1.0.105, 2026-10-30). For a session started in a repository subfolder the root is the repository root, whereas Claude Code runs a hook in the agent's current working directory. ynh's own `./` scripts are anchored with `"${PLUGIN_ROOT}"` and are unaffected.
- **A merged package with Claude** is covered too. Copilot loads Claude's `hooks/claude.json` there, so ynh writes `"cwd": "."` on those handlers as well, only when the package also targets Copilot. Claude Code tolerates the extra field and runs hooks in its current directory regardless, so it is a no-op for Claude (CONFIRMED live, Claude Code, 2026-10-30). A Claude-only export is unchanged.
- The payload is Claude-shaped: `tool_name` is `Bash` for a shell call, and `SessionEnd` carries `reason: "complete"` in a `-p` run.
- A `Bash` matcher fires on both `PreToolUse` and `PostToolUse`; an `Edit` matcher did not fire for a shell call.
- Each export layout fires each hook exactly once when loaded with `--plugin-dir`: the Copilot-only export, the merged package and the Agent Plugins export (table above). In a merged package Copilot loads `hooks/claude.json` and ignores the root `hooks.json`.

**Trust, for the repository route only.** Copilot's docs say "Repository and inherited-agent hooks require workspace admission", and a v1.0.75 hand test saw a `.github/hooks/` hook never fire in an untrusted folder; `--add-dir` and `--allow-all-paths` did not help, and adding the folder to `trustedFolders` did. ynd does not use that route. If you copy the generated file to `.github/hooks/<name>.json` yourself, that route is the one that may need the folder trusted; it was not tested in 1.0.105.

#### Not yet tested

- Hooks from a plugin installed with `copilot plugin install` (the runs above used `--plugin-dir`).
- The repository `.github/hooks/` route.
- Whether the merged package's installed form loads hooks the same way (the installed MCP result is in [MCP](mcp.md)).

## Blocking Hooks

A hook can block an action by using exit code 2. To provide the agent with context about why the action was blocked, the hook script should output a JSON object or a text message to stdout.

### Portable Hook Script Pattern

To write a hook that works across all vendors, output remediation instructions and exit with code 2:

```bash
#!/bin/bash
# check-dangerous-commands.sh — block destructive git operations
if echo "$@" | grep -qE 'git (push --force|reset --hard|clean -fd)'; then
  echo '{"error": "Destructive git operation blocked. Use --no-force or create a backup branch first."}' >&2
  exit 2
fi
exit 0
```

The blocking message should be **agent-legible**: tell the agent what to do instead, not just what failed. For example, "Use git push without --force" rather than "Force push not allowed."

## on_stop Output Semantics (Claude)

The `Stop` hook is the subtlest event, and it behaves differently from the other three in ways that matter for sensor sweeps.

**It fires every turn, not once per session.** On Claude Code, `Stop` runs each time the agent finishes responding — not at session end. An on-stop sensor sweep therefore runs *per turn*, so it must be cheap and idempotent.

**Its stdout does not reach the model.** For a `Stop` hook, `stdout` + `exit 0` goes to the transcript (user-visible), **not** into the model's context. A sweep that prints its verdict to stdout and exits 0 runs every turn but the agent never sees the result. To surface a verdict to the model you must either:

- write the message to **stderr** and `exit 2` — Claude feeds stderr to the model and blocks the stop, or
- print JSON `{"decision": "block", "reason": "…"}` to stdout.

This is why a `PostToolUse` sensor that exits 2 + stderr reaches the model, while an on-stop one that prints to stdout appears dead.

**A naive `exit 2` infinite-loops.** Blocking the stop makes the agent continue; at the next stop the hook fires and blocks again, forever. Claude passes `stop_hook_active: true` in the hook's stdin JSON when the current continuation was itself caused by a stop-hook block. The script must read it and **not block again**.

### Canonical on_stop sensor-sweep template

```bash
#!/usr/bin/env bash
set -uo pipefail
# Claude passes the hook payload as JSON on stdin. stop_hook_active=true means we are
# already continuing because of a prior block — blocking again would loop forever.
# Absent (and stdin is a tty) when the script is run manually.
if [ -t 0 ]; then HOOK_INPUT=""; else HOOK_INPUT=$(cat 2>/dev/null || true); fi
STOP_ACTIVE=$(printf '%s' "$HOOK_INPUT" | python3 -c 'import json,sys
try:    print(str(json.load(sys.stdin).get("stop_hook_active", False)).lower())
except: print("false")' 2>/dev/null || echo false)

# … run sensors, compute fail_count and fail_detail, print a human summary to stdout …

if [ "$fail_count" -gt 0 ] && [ "$STOP_ACTIVE" != "true" ]; then
  { echo "sensor sweep: $fail_count FAILING — fix before ending the turn:"; printf '%s' "$fail_detail"; } >&2
  exit 2   # surfaces to the model AND blocks the stop, exactly once
fi
exit 0     # green → quiet, end normally
```

Cursor's `stop` and Codex's `Stop` route output and guard against loops differently; verify per vendor before relying on this exact pattern elsewhere.

## Hooks from Included Harnesses

An included harness's hooks are **opt-in, per include**. A hook is command execution on every lifecycle event, so an include that could contribute one silently would turn composed content into an execution surface the root author never declared. The root author says yes, include by include, with `"hooks": true`:

```json
{
  "includes": [
    { "local": "../guard", "hooks": true },
    { "git": "github.com/acme/linters", "ref": "v1.2.0" }
  ]
}
```

```bash
ynh include add <harness> <url> --hooks     # sets "hooks": true
ynh profile include add <harness> <profile> <url> --hooks
```

`hooks` is tri-state. Absent and `false` both keep the included harness's hooks off; `true` runs them. They differ in one way: an include that says nothing gets a [warning](#warning-when-an-include-says-nothing), and `"hooks": false` is the author's choice and gets none. `ynh include add --replace --hooks` changes an existing include; write `"hooks": false` into the manifest by hand.

### What is carried

- **Only with consent.** An included harness's `hooks` reach the session only when the include entry that brought it in says `"hooks": true`. A picked include (`pick`) brings its hooks too when it consents.
- **At every link.** For a harness reached through another, consent must hold along the whole chain: the root's include of B says `"hooks": true`, and B's include of C says `"hooks": true`. If either link is missing, C's hooks are not carried.
- **On every route, unless the root includes it directly.** A harness reached by more than one route carries its hooks only if every route consents at every link. A direct include of it by the root is the root's final word: with `"hooks": true` its hooks are carried even if B's include of it does not consent, and without it they are not carried even if B's does. The order of the includes makes no difference (see [When routes disagree](harnesses.md#when-routes-disagree)).
- **After its profile.** If a namespaced profile was selected for the included harness (`--profile guard:strict`), its hooks are the result of that profile: an event the profile declares replaces the harness's own entries for that event, and events it does not declare are inherited (see [Profiles](profiles.md#merge-semantics)). That result is what is carried.
- **Merge order.** Per event, entries are appended: included harnesses first, in content order (dependencies before the harness that includes them), the root's own entries last. Nothing is de-duplicated: an identical entry from two sources runs twice.
- **Delegates are not carried, and sensors are not governed by this flag.** An included harness's sensors travel unless its include says `"sensors": false`; see [sensors](sensors.md#sensors-from-an-include).

### Warning when an include says nothing

When an included harness declares hooks and its include has no `hooks` key, ynh does not fail. It prints one warning per such harness on stderr, every time the harness is assembled (`ynh run`, `ynh agent run`, `ynd preview`, `ynd export`):

```
warning: included harness guard declares hooks (before_tool, on_stop) that are not active
  Fix: add "hooks": true to its include to run them, or "hooks": false to keep them off
```

An explicit `"hooks": false` prints no warning. Where routes disagree, a `"hooks": false` on the link that decides (the root's direct include, or a link above the harness) silences it. The hooks are still listed as not active by `ynd preview`, `ynd compose` and `ynh info`.

The events are listed sorted. The source is the include's name as shown elsewhere, with the chain (`eyelock/a > eyelock/b`) for a harness reached through another. `ynd preview` also lists them after the assembled tree, under "Hooks from included harnesses:" (active) and "Hooks from included harnesses, not active" (declined), each with the event and its source. `ynd compose` shows the same: its hooks are those a run carries, an included one marked with its source (`source` in JSON, `(from ...)` in text), and the declined ones are in `hooks_not_active`. `ynh info` lists them the same way, for a run with no profile or, with `--profile` or `--focus`, for a run with that selection.

### Script placement

A `./` command from an included harness names a script inside **that harness's** directory. ynh copies each such script into the run or plugin under a per-include subdirectory, `scripts/_include/<namespace>/`, keeping the script's path inside its harness, and rewrites the command to `./scripts/_include/<namespace>/<path>`. The vendor then anchors that command exactly as it does a root script (see [Hook script paths](#hook-script-paths)), so an included `./scripts/mark.sh` on Claude Code becomes `"${CLAUDE_PLUGIN_ROOT}"/scripts/_include/guard/scripts/mark.sh`, with the script at `.claude/scripts/_include/guard/scripts/mark.sh` in a session.

- `<namespace>` is the one [selection](profiles.md#profiles-and-focuses-of-included-harnesses) uses: the include's `as` alias, or the harness's name. When two harnesses that carry hooks share a namespace, each directory also carries a short hash of the include's chain, so `scripts/_include/guard-3fa9c01d/`; the hash depends only on where the harness came from, so it is the same on every run.
- The root's own scripts are unaffected, so a root `scripts/mark.sh` and an included `scripts/mark.sh` never collide.
- Only the command's first word is the script, and only a command starting with `./`. Absolute, variable-anchored (`$CLAUDE_PROJECT_DIR/x.sh`) and PATH-style commands are left exactly as declared.
- A script that climbs out of the included harness (`./../x.sh`) is an error naming the include, and nothing is written. A script the include names but does not ship as a regular file gets the same warning as a root script, naming the include: `hook script ./scripts/gone.sh is not a file in included harness guard, so the session does not carry it`.

### Export

`ynd export` carries consented include hooks the same way: they are merged into the vendor's plugin hook file (`hooks/<vendor>.json`), ahead of the root's, and each script is copied to `scripts/_include/<namespace>/...` in the plugin, where the vendor's plugin-root variable reaches it. An include without consent adds nothing to the plugin, and the warning above is printed once for the export.

### `ynh hook export`

`ynh hook export` writes the project's own `.claude/settings.json`, where a `./` command is anchored to `$CLAUDE_PROJECT_DIR`, the project. An included harness's script is not in the project and a settings file cannot reach into the include's directory, so the export includes consented include hooks that are plain commands (absolute, `$CLAUDE_PROJECT_DIR`-anchored or PATH-style) and refuses, naming the include and the script, when one runs a `./` script. Either anchor the command in the included harness, or run the harness with `ynh run`, which does carry the script. Includes are resolved only when one of them says `"hooks": true`, so exporting a harness's own hooks still needs no network. An include that says nothing is warned about, as above.

## Portable Hook Script Advice

When writing hook scripts for use across vendors:

1. **Output correct JSON for the event type** — Claude expects `{"type": "command"}` wrapper; Cursor and Codex do not. Your *script output* (blocking messages) should be plain text or simple JSON that any vendor can display.
2. **Use exit code 2 for blocking**: Claude Code, Codex, Cursor and OpenCode (on `before_tool` and `before_prompt`) treat exit code 2 as "block this action" on the events that can block. Copilot CLI does so only for `preToolUse` and `permissionRequest`; on its other events exit 2 is a warning, and a hook blocks through its JSON output instead. `on_session_end` cannot block on any vendor.
3. **Include remediation instructions** — tell the agent how to fix the problem, not just that there is one.
4. **Keep scripts idempotent**: hooks may fire multiple times per session: `on_stop` runs at the end of every turn, `on_session_start` on start and on resume (and, on Claude Code, on `/clear` and compaction), and `on_session_end` may run on `/clear` as well as at the end. Use `on_session_end` for once-per-session work, and expect it might not run.
5. **Make command paths cwd-independent**: hooks run in the agent's current working directory, not the project root, and that cwd changes as the agent navigates. A relative command (`./tools/hooks/foo.sh`) breaks after any `cd`. Anchor to the vendor's project-root variable (`$CLAUDE_PROJECT_DIR` on Claude Code) or use an absolute path. For a session or a plugin export, ynh anchors a `./` script for you and ships the script alongside the hooks; see [Hook script paths](#hook-script-paths).

## Pairing with Sensors

Hooks fire mid-session (push) and can produce artifacts that [sensors](sensors.md) declare a contract over (pull). The most common production pattern is `after_tool` writing a results file that a `files`-sourced sensor reads — implicit coupling by shared file path. See [Sensors §"Relationship to hooks"](sensors.md#relationship-to-hooks) for the full push/pull comparison and the canonical pairing pattern.

## CLI Editing

Hooks can be added and removed from the command line as well as authored directly in the manifest. The CLI distinguishes harness-level (default) hooks from profile-level overrides:

```bash
# Top-level harness hooks
ynh hook add <harness> <event> "<command>" [--matcher <pattern>] [--timeout <seconds>]
ynh hook remove <harness> <event> <index>

# Profile-level hooks (override the harness-level set when the profile is active)
ynh profile hook add <harness> <profile> <event> "<command>" [--matcher <pattern>] [--timeout <seconds>]
ynh profile hook remove <harness> <profile> <event> <index>
```

`<event>` is validated against the canonical set: `before_tool`, `after_tool`, `before_prompt`, `on_stop` (end of every turn), `on_session_start` (start and resume) and `on_session_end` (best-effort, once per session). `<index>` is zero-based. When the last entry for an event is removed, the event key is dropped from the manifest entirely.

To translate a harness's declared hooks into a Claude settings file (so they fire in a plain session — see [Running hooks in a plain Claude session](#running-hooks-in-a-plain-claude-session)):

```bash
ynh hook export <harness> --target <settings|local> [-v claude] [--dry-run]
```

And to check that the project's settings files are correctly wired:

```bash
ynh doctor
```

See [reference.md](reference.md) for the complete flag matrix and [profiles.md](profiles.md#cli-editing) for the surrounding profile-editor surface.

## See Also

- [Hooks](tutorial/hooks.md) — step-by-step walkthrough
- [Sensors](sensors.md) — observation surfaces a loop driver consumes
- [Harness Engineering](harness-engineering.md) — how hooks bridge guides to sensors
- [Vendor Support](vendors.md) — vendor capabilities and differences
