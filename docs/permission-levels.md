<!-- Reference. 'Codex at none' rewritten 2026-12-27 for ynh #1284 (codex-cli 0.180.0). First added 2026-12-21 against develop 178b6b40 and ynh #1233's live record (codex-cli 0.177.1, 2026-12-15). Written 2026-11-28 against a build of ynh develop at 960ecb6f (P0 to P4 of ynh #1058 merged) plus this pull request, in scratch YNH_HOMEs with a stand-in vendor CLI on PATH; the per-vendor cells from internal/permission/vendor.go, settled by the P0 spike (ynh #1059). Lines marked TODO(live) need a vendor session, which the stand-in cannot give; they are checked in the release's live check on all five vendors. -->

# Permission Levels

What a session of a harness may do when nobody is there to approve: its permission level. A level
is one of three words, the same for `ynh run`, delegates and `ynh agent run`
([ynh #1058](https://github.com/eyelock/ynh/issues/1058)).

| Level | Approves |
|---|---|
| `none` | nothing: no file edits and no commands (on Codex this also means no file can be read: see [Codex at `none`](#codex-at-none)) |
| `edits` | file edits; commands are refused |
| `all` | everything the session asks to do |

The order is `all` > `edits` > `none`. Finer control, such as which commands, is
[ynh #900](https://github.com/eyelock/ynh/issues/900) and is not part of the level.

## Where the level applies

| Launch | Level applies |
|---|---|
| A delegate session (`transport: a2a`), started by its parent | yes |
| `ynh run <id> -- "<task>"`, a one-shot run | yes |
| `ynh agent run --harness <id>`, its worker | yes. At `all`, a worker is not always passed a flag for it: see [Permissions](agent.md#permissions-and-auto-approve) |
| `ynh run <id>`, an interactive session | no: a person approves each prompt. `--auto-approve <level>` on it caps the delegates it starts |
| `ynh agent run` with no `--harness` | `--auto-approve` is the caller's own grant; there is no harness level |

## Where a level comes from

| Field or flag | Where | Can it widen? |
|---|---|---|
| `auto_approve` | top level of the harness manifest (`.agents/harness/plugin.json`). A profile cannot change it | it sets the harness's ceiling |
| `auto_approve` | on an `a2a` `delegates_to` entry of the parent | no: narrows the delegate only. On a `native` entry it is refused at load ([ynh #1091](https://github.com/eyelock/ynh/pull/1091)): a native delegate runs inside its parent's session, at the parent's level |
| `auto_approve` | the per-call argument of `delegate_to_<name>` (A2A metadata `ynh.auto_approve`; the native bridge's `--auto-approve`) | no |
| `--auto-approve none\|edits\|all` | `ynh run`, one-shot or interactive | no |
| `--auto-approve none\|edits\|all` | `ynh agent run` | no, with `--harness`; without it, it is the grant |
| the caller's level | a delegate started by a one-shot session | no: a delegate never opens wider than the session that called it |
| the project's own mode | the working folder's settings (below) | no: a narrower project mode wins; a wider one loses |

A harness that declares no level opens at `all` once accepted, on every vendor. A harness that is
not accepted does not run unattended at all: a one-shot run is refused, one with no commands
included.

A request wider than the ceiling is refused before any session starts:

```
$ ynh run local/writer --auto-approve all -- "<task>"
Error: --auto-approve: flag: auto-approve all is wider than the ceiling edits; a request may only narrow (all > edits > none)
```

The word after `--auto-approve:` names where the wider request came from: `flag`, `entry` or `call`.

A level that is not one of the three words is refused when the harness is installed or loaded:

```
Error: bad: auto_approve: unknown auto-approve level "some" (supported: none, edits, all)
```

A level on a `native` `delegates_to` entry, set on the entry or inherited from the harness's
`transport`, is refused the same way, by every command that loads the harness
([ynh #1091](https://github.com/eyelock/ynh/pull/1091)):

```
Error: parent: delegates_to[0] (github.com/eyelock/assistants//x): auto_approve is not accepted on a native delegate: it runs in the parent's session at the parent's level, so the level cannot be applied
  Fix: narrow the parent with its own auto_approve, or set transport: a2a on this entry
```

### Where the level is shown

| Command | Shows |
|---|---|
| `ynh trust show <id>` | `opens at <level> when run unattended`, `(declared by the harness)` or `(not declared; the default for an accepted harness)`; each declaring `delegates_to` entry as `delegate <source>: <level>`; each a2a delegate with its own level and source; at `all`, one more line: "As root, Claude Code opens 'all' only when IS_SANDBOX=1 or CLAUDE_CODE_BUBBLEWRAP is set; otherwise ynh refuses a Claude Code run at 'all' as root. Other vendors are unaffected." ([ynh #1066](https://github.com/eyelock/ynh/pull/1066)) |
| `ynh trust accept <id>` | the same level lines, and the same root line at `all`, under the accepted harness |
| `ynh info <id>` | `Auto-approve: <level> (harness)` or `(default)`; `auto_approve=<level> (entry)` beside a delegate whose entry declares one |
| `ynh ls --format json`, `ynh info --format json` | `auto_approve` and `auto_approve_from` on each harness and on each declaring `delegates_to` entry |
| `delegate_status`, the delegate's result | `auto_approve` and `auto_approve_from` |
| `ynh run` of a harness with `a2a` delegates | `Opened N A2A delegate endpoint(s): <name> (opens at <level>), ...`, the level each delegate opens at when this run starts it ([ynh #1088](https://github.com/eyelock/ynh/pull/1088)) |
| a one-shot `ynh run` and `ynh agent run` | `auto-approve: <level> (<source>)` on stderr before the vendor starts, and, when the project narrowed it, a line naming the file and setting |

<!-- TODO(live): delegate_status and the result carry auto_approve and auto_approve_from in internal/delegatemcp/server.go at develop 960ecb6f; not seen in a live session here (the stand-in vendor calls no tool). -->

`auto_approve_from` is one of:

| Value | The level came from |
|---|---|
| `default` | nothing was declared: `all` |
| `harness` | the harness's own `auto_approve`, on any run of it |
| `delegate_default` | the delegate harness's own `auto_approve`, as the ceiling its delegate session opens under |
| `entry` | the parent's `delegates_to` entry |
| `call` | the per-call argument of `delegate_to_<name>` |
| `flag` | `--auto-approve` |
| `caller_cap` | the level of the session that started the delegate |
| `project` | the working folder's own permission mode |
| `interactive` | a task queued to a live interactive session of the delegate, where a person approves each action; no level is recorded |
| `content` | the harness's instructions, skills, agents, rules or commands changed since you accepted it, so it opens at `none` until `ynh trust accept` (ynh #1026) |

## What each vendor is passed

A level is held exactly with each vendor's own restricting setting, so a user's config cannot widen
it. A level a vendor cannot hold exactly is refused at start, never widened.

A content change is the one case that narrows a run to `none` whatever the vendor. On Cursor, which cannot hold `none`, the run is refused instead of started, with an error that names the content change (it does not mention `--auto-approve`, which you did not pass): `ynh trust accept` after reading the change clears it. This is the single exception to the rule that a content-only change never refuses a run (design D5); it fails closed because Cursor has no level below `all` to open at (ynh #1026).

| Level | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| `none` | `--permission-mode default --disallowedTools 'Bash(**)'` | `--sandbox read-only -c approval_policy={granular={...}} --disable shell_tool` ([Codex at `none`](#codex-at-none)) | `--no-ask-user --deny-tool shell --deny-tool write` | refused | `--standalone`, project config off, and the rules in [OpenCode below `all`](#opencode-below-all) with `edit` asked |
| `edits` | `--permission-mode acceptEdits --disallowedTools 'Bash(**)'` | refused | `--no-ask-user --allow-tool write --deny-tool shell` | refused | `--standalone`, project config off, and the rules in [OpenCode below `all`](#opencode-below-all) with `edit` approved inside the project |
| `all` | `--permission-mode bypassPermissions` | `--dangerously-bypass-approvals-and-sandbox` | `--no-ask-user --allow-all-tools` | `--force` | `--auto` |

### OpenCode below `all`

At `none` and `edits`, `ynh run`, delegates and `ynh agent run` pass OpenCode these rules in
`OPENCODE_CONFIG_CONTENT`, merged into any content already there:

| Rule | Effect |
|---|---|
| `bash`: `ask` | no command runs |
| `edit`: `ask` at `none` | no file is written |
| `edit` at `edits` | a file in the project is written; one outside it, under a `.opencode` folder, or named `opencode.json*` is refused. A granted [workspace folder](workspace.md) is written, except a file under a `.opencode` folder, one named `opencode.json*`, and one in your global OpenCode config folder or `OPENCODE_CONFIG_DIR`. Case is not significant |
| `webfetch`: `ask` | no `webfetch`, and no `fetch` inside `execute`: `fetch` can read the background server's password and drive its API |
| `automation*`, `console_watch*`: `deny` | no work is queued to run later, where no level applies |
| `opencode_session_move`, `cd`: `deny` | the session cannot move to another folder, where the rules are not applied |
| `opencode_worktree_create`, `machine*`: `deny` | no git worktree is made (which runs the repository's git hooks), and no file is moved on another machine |

The harness's own agents are given the same refusals, so an agent whose `tools:` list names `Bash`
has no shell below `all`. It gains no tool this way.

**Project config is off.** ynh also sets `OPENCODE_DISABLE_PROJECT_CONFIG=1`, so the session reads
no `opencode.json` and no `.opencode` folder of the project: its MCP servers, plugins, agents,
commands, skills, model and permission rules do not apply, a narrower rule of its own included.
They ran or applied without regard to the level. ynh names the `AGENTS.md` files from the
repository root down to the working folder in `instructions`, so they are still read; one in a
folder below is not.

**Limits.** An agent in your own OpenCode config that allows a tool is applied after these rules.
`ynh run` does not read your global config, but `ynh agent run` without `--harness` does. A symlink
already in the project or a granted folder that points outside it is written through at `edits`.
A file under `.git` is written at `edits` too, a hook included, and git runs a hook on a later
command. `websearch` and the
harness's own MCP servers are not changed by the level.

**Evidence.** Live, 2026-12-29, OpenCode 2.5.1, through `ynh run` and `ynh agent run` of this build
in scratch homes, with a stand-in giving the model's replies and the OpenCode session real, judged
by what was left on disk and the tool results. At `none` and `edits`: a project plugin and MCP
command did not run; `automation.create`, `worktree_create` and `session.move` were not offered;
`fetch` and `webfetch` were refused; `shell` was refused, a harness agent listing `Bash` included;
writes outside the project and to `.opencode` were refused; a granted folder took a write at
`edits`. A second run of each at `edits`, on a case-insensitive disk, asked for writes to
`.OpenCode`, `OpenCode.JSON`, and to `.opencode`, `opencode.json*` and the global config folder
inside granted folders: all were refused, and `.git/hooks/post-checkout` was written.
`console_watch`, `cd` and `machine` were not offered in these runs, so their rules are not
shown. ynh v0.18.2 and v0.19.4 let the same probes through at `none`.

Why a cell is refused:

| Cell | Reason |
|---|---|
| Codex `edits` | Codex has no mode that approves file edits while still withholding commands: `workspace-write` lets the shell write |
| Cursor `edits` | the same: Cursor has no such mode |
| Cursor `none` | print mode without `--force` still writes files, and a project's `.cursor/cli.json` allow list widens it |

The refusal reads:

```
codex cannot hold auto-approve edits exactly: it has no mode that approves file edits while still withholding commands; use all, or a different vendor
```

On Codex use `all`, or `none` for a session that [needs to read no file](#codex-at-none); on Cursor use `all`; or run the harness on another vendor.

### Codex at `none`

On Codex, `none` is held by taking the shell tool away (`--disable shell_tool`). Codex's read-only
sandbox (`--sandbox read-only`) runs a command that only reads without asking, and no approval setting
refuses it, so with the tool there `none` cannot be held. File edits are still offered: the sandbox
refuses them, ynh's approval policy turns that into an ask, and `codex exec` rejects every ask.

| On Codex at `none` | What happens |
|---|---|
| A file edit (`file_change`) | refused, with a [refusal line](#a-refusal-on-each-vendor) |
| A command, such as `ls -a` or `touch new.txt` | does not run: the model has no shell tool, and there is no refusal line |
| Reading a file | not possible: Codex reads files through the shell |
| A skill | its name and description are listed; its body is loaded only when the prompt or task names it, as `$<harness>:<skill>` |

Instructions (the harness's and the project's `AGENTS.md`) reach the model as at any level. Because a
Codex session at `none` can read nothing else, put what it must work from in the task, or name the
skill. A session that has to read the repository, such as a reviewer, needs `all` on Codex, or `none`
on Claude Code, Copilot CLI or OpenCode. MCP tools are not commands and are not changed by this.

A [project's own mode](#the-project-s-own-mode) that places a Codex run at `none`
(`sandbox_mode = "read-only"`, or `approval_policy = "untrusted"`) takes the shell tool away too.

The mapping is pinned by `TestFor_Golden` in `internal/permission/permission_test.go`. Shown live on
2026-12-27, codex-cli 0.180.0:

- A headless A2A delegate at `none` (`delegate_default`), from a Codex parent run by `ynh run`, asked to
  run `ls -a` answered that it had no shell or command execution tool; a file edit was refused with its
  line.
- `ynh run` one-shot at `none` loaded a skill's body when the prompt named it `$<harness>:<skill>`, and
  could not read it when the prompt left out the harness's name.
- `codex exec` run directly with the same arguments had no shell tool on `gpt-6-luna` and
  `gpt-5.6-terra`, with `shell_tool = true` in the user's and the project's `config.toml`, in a spawned
  subagent, in a custom agent that sets `shell_tool = true`, and on `codex exec resume`.

`codex exec resume` takes no `--sandbox` flag, so a resumed turn (`ynh run --resume` with a prompt, and each turn
of `ynh agent run` after the first) gets the sandbox as `-c sandbox_mode="..."`. Live on codex-cli 0.180.0, a two-turn
`ynh agent run --backend codex --auto-approve none` recorded a read-only sandbox on both turns, and a
`ynh run --resume` at `none` refused to create a file ([ynh #1440](https://github.com/eyelock/ynh/issues/1440)).

### A refusal on each vendor

A vendor that leaves a denied tool out of what it offers the model has nothing to refuse, and so nothing
to report. So at `none` and `edits` ynh passes each vendor the setting that makes it offer the tool and
then refuse the call, and reads the refusal:

| Vendor | What ynh passes so the tool is offered and refused | How ynh sees a refusal |
|---|---|---|
| Claude Code | `--disallowedTools 'Bash(**)'`: a deny rule that matches every command. `--disallowedTools Bash` would remove the tool | `permission_denied` event |
| Codex | at `none`, `-c approval_policy={granular={sandbox_approval=true,rules=true,mcp_elicitations=true,request_permissions=true}}` with `--sandbox read-only`: Codex asks about a file change, and `codex exec` rejects every ask. The shell tool is left out (`--disable shell_tool`), so there is no command to refuse ([Codex at `none`](#codex-at-none)) | a command or file change that ended `failed` with no exit code |
| Copilot CLI | `--deny-tool`, which already offers the tool and refuses the call | a tool call that ended with the code `denied` |
| OpenCode | `"ask"` for `bash` and `webfetch` (and `edit` at `none`), where `"deny"` leaves the tool out; `opencode run` rejects every ask | a tool call that ended in the error "This non-interactive run cannot ask the user for permission, so the request was rejected" (or a result that starts `Permission denied: <tool>`) |

A one-shot run at `none` or `edits` on Codex, Copilot CLI or OpenCode is read as the vendor's JSON event
stream (`--json`, `--output-format json`, `--format json`), and ynh prints the answer as text followed by
the same line Claude Code's has, one for each tool call the vendor refused. A caller's own flag for that
output is refused, exit 1. A run at `all` is left as it is, since nothing is refused.

What a refusal is called differs by vendor, because the line names the vendor's own tool: Claude Code's
`Bash` or `Write`, Codex's `Bash` (a command) or `file_change`, Copilot CLI's `bash` or `apply_patch`, and
OpenCode's `shell`, `write` or `webfetch`.

| Vendor | At `none` | At `edits` |
|---|---|---|
| Claude Code | a command, file edit, URL or other tool gets a line | the same |
| Codex | a file change gets a line; there is no shell tool, so no command is attempted | refused at start |
| Copilot CLI | a command or file edit gets a line | a command gets a line |
| OpenCode | a command or file edit gets a line | a command gets a line |

Three cases get no line. On Codex at `none` there is no shell tool, so a command is never attempted; only
the model's answer says it could not run one. A Codex run narrowed by the [project's own
mode](#the-project-s-own-mode) passes the project's own words, not ynh's policy, so a file change there is
blocked by the sandbox and the stream may hold no item for it (not run live). And a model that never calls the tool, and
says it cannot, is refused nothing: only its own answer says so.

Shown live, one session per vendor, a command at `none` and at `edits` (Codex at `none` only) and a file
edit at `none` (Codex, OpenCode), on Claude Code 2.1.347, codex-cli 0.177.1, GitHub Copilot CLI 1.0.125 and
opencode v2.5.1, 2026-12-15.

### Claude Code as root

Claude Code refuses `bypassPermissions` as root. ynh refuses a Claude Code one-shot run, delegate
session or agent worker at `all` as root itself, before Claude starts, exit 1:

```
claude code refuses auto-approve all as root (--permission-mode bypassPermissions). Fix one of:
  - run as a non-root user
  - use ynh's agent image, which runs as uid 1001
  - narrow the run with --auto-approve edits
  - in a container that is the sandbox, set IS_SANDBOX=1 (or CLAUDE_CODE_BUBBLEWRAP), which Claude Code honours
```

The text is from `internal/permission/root.go` at develop 960ecb6f; it was not run as root.

It does not refuse when `IS_SANDBOX=1` or `CLAUDE_CODE_BUBBLEWRAP` is set, the two settings under
which Claude Code itself allows `bypassPermissions` as root.

### The mode a session opened in

ynh checks the mode a one-shot Claude Code session opened in, before it does anything:

- **It reads the run as a stream.** A one-shot Claude Code run is passed `--output-format stream-json
  --verbose --include-hook-events`, and a `UserPromptSubmit` and `PreToolUse` hook
  (`ynh permission-check --expect <mode>`) in `--settings`. ynh renders the answer itself, so the
  output still reads as text.
- **A refusal is reported after the answer.** Every one-shot Claude Code run does this, not only a
  delegate's reply, and so does a one-shot Codex, Copilot CLI or OpenCode run at `none` or `edits`
  (see [a refusal on each vendor](#a-refusal-on-each-vendor)). When Claude Code refuses a tool call,
  ynh prints one plain line for each refusal after the answer: what was refused and the permission level
  (`none`, `edits` or `all`) the run opened at. A file, URL or other tool is shown when Claude Code
  reports it:

  ```
  Permission denied: Write (made-by-write.txt) was refused at permission level "none"; level "edits" would allow it.
  ```

  The line names the narrowest level that would allow the action: `edits` for a file edit, `all` for
  anything else, and none when the run is already at the widest. A command at `none` or `edits` is
  offered to the model and refused: both levels pass `--disallowedTools 'Bash(**)'`, a deny rule that
  matches every command, so Claude Code reports each as refused. A delegate in a session of its own never
  opens a prompt, so this is how an out-of-level action is reported
  ([ynh #1227](https://github.com/eyelock/ynh/issues/1227)).

  The line carries no event JSON and no session id. Claude's own `--permission-mode` word is not
  named in it.
- **A caller's own `--output-format` or `--input-format` is refused**, exit 1, because ynh needs the
  stream. A script that passed `--output-format json` to `ynh run` stops working:

  ```
  refusing to run: --output-format is passed, but ynh reads a one-shot Claude Code run as a stream to check the mode it opened in and renders the answer itself; remove it
  ```

- **A mismatch stops the run.** If a managed or user setting (such as
  `permissions.disableBypassPermissionsMode`) made the session open in another mode than ynh chose:

  ```
  asked for --permission-mode bypassPermissions but the session started in "default"; a managed or user setting (such as permissions.disableBypassPermissionsMode) overrides it, so --auto-approve does not apply
  ```

- **A session whose hooks are off is stopped.** If the check's hook never answered before the session
  used a tool or finished (hooks switched off by `disableAllHooks` or by policy):

  ```
  the opened-mode check did not run: no successful UserPromptSubmit hook response was seen before the session used a tool or finished (hooks may be switched off by disableAllHooks or by policy), so the session was stopped
  ```

A run the check stops exits nonzero. The texts are from `cmd/ynh/claude_stream.go` and
`internal/permission/root.go` at develop; the mismatch and the hooks-off cases were not run here.

## The project's own mode

When the working folder's project settings set a mode narrower than the run's level, the run opens at
the project's mode, ynh passes the vendor that mode explicitly (so a user setting cannot widen it), and
the run prints a line naming the file and setting. A wider project mode loses to ynh's level. A project mode never refuses a run.
On Claude Code, a project mode placed at `none` is passed as `--permission-mode <the project's own word>
--disallowedTools 'Bash(**)'`: `default`, `plan` and `dontAsk` still run read-only commands on their own, so Bash
is withheld as it is for a level of `none`. A mode ynh cannot place (such as `auto`) opens as
`--permission-mode default --disallowedTools 'Bash(**)'`. `acceptEdits` is passed as the `edits` mapping, which
also withholds Bash.
User-level settings are not read: ynh's flags override them.

```
$ ynh run local/team -- "<task>"
auto-approve: none (project)
auto-approve: opening at the project's mode (none) rather than all: /work/repo/.claude/settings.json sets permissions.defaultMode "default"
```

| Vendor | File | Setting | Level |
|---|---|---|---|
| Claude Code | `.claude/settings.json`, then `.claude/settings.local.json` | `permissions.defaultMode`: `default`, `plan`, `dontAsk` | `none` |
| | | `acceptEdits` | `edits` |
| | | `bypassPermissions` | `all` |
| Codex | `.codex/config.toml`, top-level keys only | `sandbox_mode`: `read-only` / `workspace-write` / `danger-full-access` | `none` / `edits` / `all` |
| | | `approval_policy` alone, any value but `never` | `none`: ynh always passes a sandbox, and with no `sandbox_mode` it passes `--sandbox read-only` |
| | | `approval_policy = "untrusted"` with a `sandbox_mode` | `none`, or the sandbox's level if narrower |
| | | `approval_policy = "on-request"` or `"on-failure"` with a `sandbox_mode` | the sandbox's level, at most `edits` |
| | | `approval_policy = "never"` | sets no bound |
| Cursor, OpenCode, Copilot CLI | none | they have no project approval mode (below `all`, OpenCode's project config is [not read](#opencode-below-all)) | |

Only `sandbox_mode = "workspace-write"` gives `edits` on Codex. When both keys are set, ynh passes both
and the run opens at the narrower.

A value ynh cannot place counts as `none`, so it never widens a run.

## Trust

A declared level is part of what `ynh trust accept` reviews: declaring or changing `auto_approve`, on
the harness or on a `delegates_to` entry, changes the digest, and the harness must be accepted again.
An undeclared level is not part of the digest, so an acceptance made before levels existed still
holds, and that harness opens at `all` on its next one-shot run.

## Related

- [The Agent Loop: permissions](agent.md#permissions-and-auto-approve)
- [Delegates reference](delegates-reference.md)
- [ynh trust commands](trust-commands.md)
- [Vendor feature parity](vendor-parity.md)
