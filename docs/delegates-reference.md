# Delegates reference

Facts about how a delegate runs under `ynh run`, as of v0.19.0. The model and effort choices ([Model and effort](#model-and-effort)) arrived in v0.18.1 and the permission level ([Permission level](#permission-level)) in v0.18.2; a section or sentence that names a later version says what arrived in it. For why it is built this way, see
[Delegate sessions](delegate-sessions.md). The manifest fields are in
[delegates_to](harnesses.md#delegates-to-optional) and [Transport](harnesses.md#transport). What was shown
live, and what was not, is under limit
[A2A delegates, not shown live](vendor-parity.md#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live)
on the [parity page](vendor-parity.md).

This page is reference: facts only. Steps are in the how-tos (such as
[Manage a running delegation](how-to/manage-a-running-delegation.md)) and reasons are in
[Delegate sessions](delegate-sessions.md); a fact that needs a reason or a step goes there, not here. A
"limit" is a numbered known gap on the parity page, linked by what it says.

## Transport

| | `a2a` (default) | `native` |
|---|---|---|
| What the delegate is | its own detached ynh session, started on the endpoint's first message | a vendor subagent inside the parent's session |
| Endpoint, `ynh-delegates` server | yes | no |
| Installed harness matched | yes, by source | no: built from the entry's source |
| Carries its own MCP servers, hooks, workspace folders | yes, as its own run | instructions on every vendor, MCP servers only on Claude Code, hooks and workspace nowhere ([delegates carry only part of a harness](vendor-parity.md#l12-delegates-carry-only-part-of-a-harness)) |
| Ends with the parent's session | no | yes |
| `ynd export` | left out, with one warning | exported |

`transport` takes `a2a` or `native`, on a `delegates_to` entry or as a harness-level default. An entry's
value wins; `a2a` applies when neither says. `ynh info` prints each delegate's resolved transport and its
source: `transport=a2a (default)`, `transport=native (entry)` or `(harness)`.

A `native` delegate on a vendor with no native subagents is refused by `ynh install`, `ynh run`, `ynh agent run` and
`ynd validate`, with no fallback to `a2a`:

```
<harness>: delegates_to[0] (<entry>) has transport native, and cursor has no native subagents
  Fix: set transport: a2a on this delegate, or run on a vendor with subagents
```

Only Cursor declares none today (its subagents are unverified,
[Cursor under `ynh run`, not shown live](vendor-parity.md#l35-cursor-under-ynh-run-not-shown-live)). Claude Code, Codex, Copilot CLI and
OpenCode declare native subagents.

### Allow rules for a native delegate's MCP servers

A `native` delegate on Claude Code carries its MCP servers into the parent's session as the subagent's
own servers. A headless (one-shot) Claude Code parent at [level `all`](permission-levels.md), the default, calls
their tools with no rule. Below `all` it needs an allow rule for each of them, named after the server as the
delegate's manifest declares it: `mcp__<server>`. Without one the server starts and no tool is called. ynh adds no
such rule.

| Delegate's server | Allow rule |
|---|---|
| `probe` | `--allowedTools=mcp__probe` |
| `probe` and `tickets` | `--allowedTools=mcp__probe,mcp__tickets` |

The rule is not the `mcp__plugin_<harness>_<server>` form of a harness's own servers, and not the
`ynh-delegates` rule in [Allow rules for the tools](#allow-rules-for-the-tools). A `native` delegate on
Codex, Copilot CLI or OpenCode carries no MCP servers, so there is no rule to add. `ynh doctor` does not
check this rule.

The same rule may go in `permissions.allow` in your user settings, `~/.claude/settings.json`. A project
`.claude/settings.json` or `.claude/settings.local.json` is not a dependable place for it: Claude Code
ignores a project allow rule while the workspace is untrusted, which is the usual case for a headless
parent in a fresh folder ([Approval on a delegate's one-shot run](mcp.md#claude-code-format),
[ynh #858](https://github.com/eyelock/ynh/issues/858)).

Shown live with `--allowedTools` on Claude Code, in the v0.18.0 acceptance, 2026-11-26
([delegates carry only part of a harness](vendor-parity.md#l12-delegates-carry-only-part-of-a-harness)).
The level was shown live on 2026-12-31, at `develop` [aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c): with no rule the tool was
called at `all` and refused at `edits`; with the rule it was called at `edits`.
Not run for this: the `permissions.allow` form in `~/.claude/settings.json`, and a project settings file in a
workspace Claude Code trusts.

## Model and effort

New in v0.18.1: v0.18.0 has none of this. A parent chooses the model and the reasoning effort a delegate opens with, at call time, from the task's
size, cost or urgency. Model and effort each resolve on their own, from the highest layer that names one:

| Layer | Where it is set | Applies to |
|---|---|---|
| 1. The call | optional `model` and `effort` arguments of the `delegate_to_<name>` tool | that delegation only |
| 2. The parent's entry | `model` and `effort` on the `delegates_to` entry in the parent's manifest | every call that names none, except a task queued at a live session, which runs with its own |
| 3. The delegate's own default | `default_model` and `default_effort` in the delegate harness's manifest | a delegate session of its own (not a task queued at a live session), when layers 1 and 2 name none |
| 4. The vendor's default | nothing is passed | the vendor's own model and effort |

A live interactive session of the delegate is the exception. It keeps its own model and effort, so layers 2 and 3 are not applied to a task queued at it, and a call that names a `model` or `effort` while one is live is refused before it is queued (resend with `on_live: headless`, which runs a session of its own with them, or without them). A task queued at a live session reports `model_from` and `effort_from` as `live_session`, with no value, since ynh does not know the session's own. If that session ends before it takes the task, the task falls back to a headless session of its own, which opens with what layers 2 to 4 resolve to (the entry's, else the delegate's default, else the vendor's, which is no value), and the record then reports that layer in `model_from` and `effort_from`, never blank. Those values are checked when the task is queued, as a headless start checks them, so a fallback cannot fail later for a model or effort that was never valid.

`effort` is `low`, `medium` or `high`, the same three levels as `ynh agent run --effort`. A `model` is a
vendor's model name, passed as `--model=<name>`, or a [model tier word](#model-tiers) (`fast`, `balanced`
or `deep`) that ynh swaps for the vendor's model of that tier first; one that is empty, starts with `-` or holds white space is
refused, so a model is never read by the vendor as a flag.

On `a2a`, the delegate's `ynh run` passes the resolved values to its vendor CLI: Claude Code gets `--model` and
`--effort`; Codex gets `--model` and `-c model_reasoning_effort="<level>"`; from v0.20.0 Copilot CLI gets `--model`
and `--reasoning-effort <level>`. Which levels a model supports is the model's own, and Copilot CLI's `auto` model takes none (1.0.129), so such a delegation ends `failed`: name a `model` with the effort. A delegate on a vendor with no
effort setting (Cursor, OpenCode) is refused an effort from any layer, with the delegation
`failed` and the reason in its message; an effort is never dropped quietly. A model is passed to every vendor, after any model tier word in it is resolved, and a tier word the vendor has no model for is refused.
`default_model` and `default_effort` apply to a delegate session and, from v0.20.0, to
[`ynh agent run`](agent.md#choosing-the-vendor-model-and-effort), not to a plain `ynh run` of that harness.

On `native` there is no call layer: the parent's own vendor starts the subagent. Layers 2 to 4 are written into
the subagent's definition: on Claude Code its `model` and `effort` frontmatter (or the same keys in the
`--agents` JSON, for a subagent that declares MCP servers), on Codex `model` and `model_reasoning_effort` in its
custom agent file. On Copilot CLI and OpenCode ynh writes neither, and warns that the subagent runs on the
session's own ([the parity record](vendor-parity.md#l42-a-delegate-s-model-and-effort)).

What a delegation used is recorded, and shown:

- `delegate_to_<name>`, `delegate_status`, `delegate_result` and `delegate_list` carry `model`, `model_from`,
  `model_tier`, `model_table_from`, `effort` and `effort_from`. `model` is always the vendor model; when the delegation
  named a [model tier word](harnesses.md#model-tiers-optional) (`fast`, `balanced` or `deep`), `model_tier` is that word
  and `model_table_from` is the layer of the model tier table whose cell set it (`builtin`, the vendor adapter's row;
  `harness`, the delegate harness's `model_tiers`; or `user`, the config's), and both are absent for a direct value
  (from capabilities 0.12.0). A `_from` is `call`, `entry`, `delegate_default`, `vendor_default` or `live_session`; with
  `vendor_default` the value is absent, as nothing was passed, and with `live_session` it is absent too: the task was queued at a live session, which runs with its own.
- `ynh info` shows what each delegate opens with when a call names none: `model=haiku (entry)`,
  `effort=low (delegate default)` or `model=(vendor default)` in text, and `model`, `model_from`, `model_tier`,
  `model_table_from`, `effort` and `effort_from` in JSON. A model tier word is shown as the vendor model it resolves to on
  the delegate's own vendor, `model=haiku (entry; tier fast, builtin table)`, with the tier and the layer in `model_tier`
  and `model_table_from`; a tier with no cell on that vendor is shown as named. The harness's own `default_model` is
  shown the same way, as `Model:` in text and `default_model`, `default_model_tier` and `default_model_table_from` in JSON. It reads the delegate harness's own default; for a delegate it cannot read it shows
  only what the entry says, never a guess. A call's own choice is made per call, so is never there.
  `ynh ls --format json` carries the entry's own `model` and `effort`, with `_from` of `entry`.
- The delegation record holds the same six fields (`model`, `model_from`, `model_tier`, `model_table_from`, `effort`, `effort_from`) and the delegate's `vendor`. A task queued at a live session also carries `fallback_model`, `fallback_model_from`, `fallback_model_tier`, `fallback_model_table_from`, `fallback_effort` and `fallback_effort_from`.

```
delegate_to_reviewer {"task": "...", "model": "opus", "effort": "high"}
-> {"state": "completed", ..., "model": "opus", "model_from": "call", "effort": "high", "effort_from": "call"}
```

The trust gate does not cover model or effort: changing them moves no digest.

## Context level

A delegate takes a [context level](levers.md#context) (`small`, `medium` or `large`): where its session
compacts. It comes from the highest layer that names one:

| Layer | Where it is set |
|---|---|
| 1. The call | optional `context` argument of the `delegate_to_<name>` tool |
| 2. The parent's entry | `context` on the `delegates_to` entry in the parent's manifest |
| 3. The delegate's own default | `default_context` in the delegate harness's manifest |

With none, ynh passes nothing. The parent's own level is never handed down.

On `a2a`, the delegate's `ynh run` gets `--context <level>`, and `YNH_CONTEXT_FROM` says which layer it came
from. A level from the call or the entry that the delegate's vendor cannot take (Copilot CLI, or OpenCode with
no model named) ends the delegation `failed` before a session starts. The delegate's `default_context` never
does: the session starts without it.

A live interactive session of the delegate keeps its own level. A call that names `context` while one is live
is refused, as for `model` and `effort`. An entry's or default's level is kept for the headless fallback, and
is checked when the task is queued.

`delegate_to_<name>`, `delegate_status`, `delegate_result`, `delegate_list` and the delegation record carry:

- `context`: the level, absent when no layer named one.
- `context_from`: `call`, `entry`, `delegate_default`, `vendor_default` (none named) or `live_session`.
- `context_applied`: whether the delegate's vendor takes the level, absent with `context`.

A task queued at a live session also records `fallback_context` and `fallback_context_from`.

On `native`, an entry's `context` is not honoured: the subagent runs inside the parent's session. `ynh run`,
`ynd export` and `ynd validate` each say so. What the parent's own level does to its subagents is the vendor's:
on Claude Code it reaches them ([Context](levers.md#context)); on the other vendors it has not been checked.

## Model tiers

New in v0.19.0. `fast`, `balanced` and `deep` are reserved words, the three **model tiers**, accepted wherever a model is named: the `model` argument of `delegate_to_<name>`, a `delegates_to` entry's `model`, a harness's `default_model`, and `--model` on `ynh run` and `ynh agent run`. A model tier word stands for "a model of that tier" on whichever vendor runs, so a parent need not know the delegate's vendor or its model names. Any other value is a direct vendor model, passed unchanged under the checks above, and there is no escape form: a vendor model that is literally named `fast` cannot be named directly.

A model tier word is looked up in the model tier table, `model_tiers`: vendor, then model tier, then the vendor's model. The table has three layers, and a later layer wins for the one cell it sets (a layer may set a single cell):

| Layer | Where it is set |
|---|---|
| 1. The adapter's built-in row | each vendor adapter owns its own row (`ModelTiers` in `internal/vendor`); there is no central table |
| 2. The harness's `model_tiers` | the harness manifest: the delegate harness's own for a delegation, the parent's own for a native delegate and for `ynh run` and `ynh agent run` of that harness |
| 3. The user's config | `model_tiers` in `config.json` in the ynh home (`~/.ynh`): the user wins, as they pay for the models and know which their account reaches |

```json
{ "model_tiers": { "claude": { "fast": "haiku" }, "codex": { "deep": "gpt-5.6-terra" } } }
```

To see which model a tier word became and which layer set it, read `ynh info` (`model`, `model_tier` and `model_table_from`, `builtin`, `harness` or `user`, for each delegate; `default_model_tier` and `default_model_table_from` for the harness's own default) or, for a delegation that ran, the same `model_tier` and `model_table_from` in its delegation record (see [The delegation record](#the-delegation-record)).

A model tier with no cell for the vendor after all three layers is refused with a reason, never dropped and never guessed: a delegation fails with the reason in its message, and `ynh run` and `ynh agent run` stop with an error before the vendor starts. The reason names the vendor and the tier and the key that would set it.

On `a2a` the resolved vendor model is what the delegate's vendor CLI gets as `--model`; on `native` it is the model written into the subagent definition. The model tier word never reaches a vendor. Where ynh writes no model on native (Copilot CLI, OpenCode), nothing changes. The trust digest does not cover `model_tiers`, as it covers neither model nor effort, and effort is unchanged.

The built-in rows, one for each adapter (kept in step with the adapters by a test):

| Vendor | `fast` | `balanced` | `deep` |
|---|---|---|---|
| `claude` | `haiku` | `sonnet` | `opus` |
| `codex` | `gpt-6-luna` | `gpt-5.6-terra` | none |
| `copilot` | none | none | none |
| `cursor` | none | none | none |
| `opencode` | none | none | none |

Claude Code's names are aliases, not dated ids. Codex's are held to the vendor's own descriptions in the model list of codex-cli 0.177.1 (`codex debug models`): `gpt-6-luna` is "Fast and affordable model for easier tasks" and `gpt-5.6-terra` is "Legacy balanced model for agentic coding" (hidden from the list, but accepted by `codex exec -m`). No model in that list is described as a deep one (`gpt-reserve` is "Fast and affordable agentic coding model"), so `deep` is unset on Codex and refused with a reason until a harness's `model_tiers` or the config's sets `codex.deep`. What a vendor's account reaches varies, so the user's layer is the place to choose a deep Codex model. A vendor with no row refuses a model tier word until the harness or the config sets the cell.

## Permission level

<!-- Section added 2026-11-28 for ynh #1058, checked against a build of develop at 960ecb6f (P0 to P4 merged) with a stand-in vendor CLI. Lines marked TODO(live) need a vendor session; they are checked in the release's live check. -->

An `a2a` delegate runs as a one-shot session, with nobody to approve, so it opens at a
[permission level](permission-levels.md): `none`, `edits` or `all`.

| | Level |
|---|---|
| The delegate declares none | `all`, once accepted (`auto_approve_from: default`) |
| The delegate's manifest sets `auto_approve` | that level, its ceiling |
| The parent's `delegates_to` entry sets `auto_approve` | the narrower of it and the ceiling (`entry`) |
| The `delegate_to_<name>` call passes `auto_approve` | the narrower again (`call`) |
| The parent runs one-shot, or interactive with `--auto-approve` | never wider than the parent's level (`caller_cap`) |
| The working folder's project settings set a narrower mode | the project's mode, with a line naming the file (`project`) |

A request wider than the ceiling, from the entry, the call or a flag, is refused before the delegate's
session starts. A level the delegate's vendor cannot hold exactly is refused at start; see
[what each vendor is passed](permission-levels.md#what-each-vendor-is-passed).

A delegate that runs in a session of its own (`route: headless`) never opens a permission prompt
([ynh #1227](https://github.com/eyelock/ynh/issues/1227)). Its session is started with each vendor's
own non-interactive setting for its level, so an action outside the level is refused at once, not put
to anyone, in its parent's window or any other. A task queued at a live session of the delegate
(`route: live`) is the exception: that session keeps its own permissions, so a person approves each
prompt in its window, as in [any interactive run](permission-levels.md), and ynh adds no refusal line
for it.

For a headless delegate at `none` or `edits`, the refusal is in the delegate's result: one line after
the answer for each refused tool call, naming the action, the level the run opened at and the level that
would allow it, on every core vendor (Claude Code, Codex, Copilot CLI and OpenCode):

```
Permission denied: Write (notes.txt) was refused at permission level "none"; level "edits" would allow it.
```

A file edit needs `edits`; a command, or any other tool, needs `all`. At `all` nothing is refused, and no
line is added. The line names the vendor's own tool (`Bash`, `file_change`, `bash`, `shell`).

For that, ynh makes each vendor offer a denied tool and then refuse the call where it can, since a vendor
that leaves the tool out has nothing to report: Claude Code gets `--disallowedTools 'Bash(**)'` where `Bash` alone
would remove the tool; Codex at `none` gets an approval policy that asks about everything, which
`codex exec` rejects, so a file change gets its line (Codex's shell tool is left out instead, since its
read-only sandbox runs some commands without asking, so a command there gets no line: see
[Codex at `none`](permission-levels.md#codex-at-none)); OpenCode gets `"ask"` where `"deny"` would remove the tool, which `opencode run`
rejects. A line is added only for a call the model makes: a model that never tries a command, and says it
cannot, is refused nothing, and only its own answer says so. A Codex run narrowed by the project's own
mode keeps the project's words, and a file change there may get no line (not run live). How each vendor reports a refusal,
read by ynh from the vendor's JSON event stream (so a caller's own output-format flag is refused, as on
Claude Code):

| Vendor | Read from | A refusal is |
|---|---|---|
| Claude Code | `--output-format stream-json` | a `permission_denied` event |
| Codex | `codex exec --json` | a command or file change that ended `failed` with no exit code (the approval it needed was rejected) |
| Copilot CLI | `--output-format json` | a tool call that ended with the code `denied` |
| OpenCode | `--format json` | a tool call that ended in the error "This non-interactive run cannot ask the user for permission, so the request was rejected", or a result that starts `Permission denied: <tool>` |

Shown live on each vendor ([permission levels](permission-levels.md#a-refusal-on-each-vendor)).

A `native` delegate runs inside the parent's session, so it works under that session's permissions. An
`auto_approve` on a native entry is refused when the harness is loaded, by every command that loads it
([ynh #1091](https://github.com/eyelock/ynh/pull/1091)). From `ynh install` of a harness named `parent`:

```
Error: parent: delegates_to[0] (github.com/eyelock/assistants//x): auto_approve is not accepted on a native delegate: it runs in the parent's session at the parent's level, so the level cannot be applied
  Fix: narrow the parent with its own auto_approve, or set transport: a2a on this entry
```

The message names the harness, then the entry by its index and source.

`ynh info <parent>` prints an entry's level beside the delegate:
`transport=a2a (default)  auto_approve=edits (entry)`. `ynh trust show <parent>` lists each a2a delegate
with the level it opens at and its source.

<!-- TODO(live): the argument and the two fields are internal/delegatemcp/server.go's at develop 960ecb6f; check them in a live session. -->

`delegate_to_<name>` takes an optional `auto_approve` (`none`, `edits` or `all`), carried to the
delegate as the A2A metadata `ynh.auto_approve`. `delegate_status` and the delegation's result carry
`auto_approve` (the level the session opened at) and `auto_approve_from` (where it came from).
The delegate's own run records both, and a `ynh run` started later from inside its session does not
change them. A ynh from v0.19.3 or earlier, run there, can still rewrite them.

## Refusals when a delegate cannot be matched

For an `a2a` entry, `ynh run` of the parent matches the entry to the installed harness whose source
matches (the Git URL and path, or the local folder), before it opens the endpoints. An unmatched delegate
refuses the parent's whole run, before the vendor starts. A delegate is *trusted* once `ynh trust accept <id>`
has recorded that you read what it will run ([what that covers](sensors.md#what-a-command-sensor-can-reach)):

```
delegate <source> of <parent> is not installed
  Run: ynh install <source>, then ynh trust accept <the installed id>
delegate <source> of <parent> is installed as <id> but not trusted
  Review with 'ynh trust show <id>', then run: ynh trust accept <id>
delegate <source> of <parent> is installed as <id> but its commands changed since you accepted them
  Review with 'ynh trust show <id>', then run: ynh trust accept <id>
delegate <source> of <parent> is installed as <id> but cannot be read in full: <what is missing>
  Run: ynh update <id>
```

Accepting the parent (`ynh trust accept <parent>`, `ynh install --trust`, `ynh run <folder> --trust`)
accepts the whole tree of its a2a delegates, nested ones included, each with its own record and level,
all or nothing, after showing what each runs; a refusal above also names the parent's command. A delegate
that executes nothing (no sensors, hooks or MCP servers) is matched without a `ynh trust accept`,
but its session is a one-shot run, which is refused until the delegate is accepted: acceptance covers the
level (`auto_approve`) it opens at. `auto_approve` is for an `a2a` entry only: a `native` delegate is a subagent in the parent's own session and runs at the parent's level, so a native entry that declares one is refused at load, with the fix (narrow the parent, or make the entry `a2a`). When several installs match one entry, the trusted match with the smallest id wins.

> **Intended, not run.** A delegate installed from a registry entry, then started by its parent. One installed from a
> remote git URL was run ([Add a delegate](how-to/add-a-delegate.md#checked-against)).

## Where a Codex delegate works (v0.18.2)

A Codex delegate session starts in its parent's folder, the folder the delegate was asked to work in, so a file
it writes by a relative path lands there, and its sandbox (`workspace-write`, as the permission level maps)
covers that folder. Before v0.18.2 it started in ynh's sealed snapshot of the harness, so what it wrote went
into the snapshot, where a later run of the same harness found it, and the parent's project was unchanged.

The harness is read from the snapshot, which stays sealed and locked for the session, through inline `-c`
overrides, the way `ynh agent run --backend codex` does it:

- the harness's instructions as `developer_instructions`. Codex reads the project's own `AGENTS.md` from the
  parent's folder itself, so ynh appends nothing to the harness's;
- its agents, delegates and MCP servers, inline;
- its hooks, only when the harness is accepted and current in `ynh trust`, each trusted by hash. ynh never
  marks the parent's folder a trusted project in Codex, so the folder's own `.codex/` layer is not loaded on the
  strength of the delegate harness's acceptance.

Nothing is written into the parent's folder: no project symlinks and no consent step. A person's own `ynh run`
works the same way, in the project, with the same inline overrides. A harness that carries skills also gets a
session Codex home ([below](#a-codex-delegate-carries-its-skills-v0-19-0)).

## A Codex delegate carries its skills (v0.19.0)

A delegate session runs in its parent's folder, and Codex loads skills only from its own home
(`$CODEX_HOME/skills`, `~/.codex/skills` by default), `~/.agents/skills` and `<folder>/.codex/skills`. v0.18.2
refused a Codex delegate whose harness carries skills (its own, or from an include), because the links in the
folder would have needed consent at a terminal and written into the parent's folder. From v0.19.0
([ynh #1098](https://github.com/eyelock/ynh/issues/1098)) such a delegate starts and uses its skills, and ynh
still writes nothing into the parent's folder: the session runs with `CODEX_HOME` set to a session home.

A person's own `ynh run` of a harness with skills works the same way, in the project.

The session home is a new folder under `$YNH_HOME/codex-homes/`, made for the session and emptied when it ends.
Only the links to your `sessions/` and `archived_sessions/` stay: Codex records each session's file as
`<session home>/sessions/...` in its state database, so without them `codex resume`, yours or ynh's, would
fail with `no rollout found`. A harness with no skills gets none and runs as before.

- Everything in your own Codex home (`$CODEX_HOME` if you set it, else `~/.codex`) is linked into it except
  `skills/`: `auth.json`, `config.toml`, `hooks.json`, `sessions/`, the databases, `history.jsonl`, `plugins/`,
  `AGENTS.md`. Codex's own writes (a token refresh, a session, a config change) go through the links to your
  files, as in a plain run. A removal of a link removes only the link, with one exception: if Codex removes
  `auth.json` (`/logout`), ynh removes yours when the session home is emptied, so you are signed out. A crashed
  session's sign-out is passed on when the next such session starts, unless you have signed in again since.
  `auth.json`, `config.toml` and `history.jsonl` are linked even if you do not have them
  yet, so a first sign-in, a folder-trust answer and the history are written into your home. Anything else your home
  does not have yet and Codex creates during the session, such as its databases on a home only ever used through
  ynh, is removed with the session home. `auth.lock` and `auth.json.lock` are linked too, so two sessions refreshing a token
  share one lock, and your `sessions/` and `archived_sessions/` are made if they are missing.
- `skills/` is a real folder holding your own skills and the harness's, each linked: the harness's from its
  sealed snapshot. On a name clash the harness's skill wins in that session and ynh prints one line naming it.
  `~/.agents/skills` and the folder's own `.codex/skills` load as they do in any Codex run.
- Codex keys a trusted hook by the path of its `hooks.json`, so ynh repeats each hook trusted in your
  `config.toml` under the session home's path, with the same hash, in the one `hooks.state` override it already
  passes. A hook you had not trusted gets no entry.
- Nothing else changes: the harness's instructions, agents, MCP servers and hooks are still inline `-c`
  overrides, the harness's hooks only when it is accepted and current in `ynh trust`, the folder is never marked
  a trusted project, and the permission level and its sandbox arguments are the same. Skills come only from the
  accepted harness's snapshot, so Codex may run nothing it could not run before.

A session that crashes leaves only links and Codex's own `skills/.system`; the next Codex session ynh starts
empties, in the same way, the homes whose process has gone.

The session home is in the environment of that Codex process only, never ynh's own, so a delegate started from
the session does not inherit it. The process also gets `YNH_CODEX_USER_HOME`, your real Codex home: a `ynh run`
from the agent's shell reads it, and starts Codex on your home or on a session home of its own, not this one.

Two delegates of different harnesses in one folder each see only their own harness's skills plus yours.

## Where a Cursor delegate works (v0.20.0)

A Cursor delegate starts in its parent's folder and gets its own harness the way a person's own run does: a
plugin ynh builds in the sealed snapshot and passes with `--plugin-dir`, with the instructions delivered by a
`sessionStart` hook ([Vendor Notes](vendors.md#vendor-notes)). ynh writes nothing into the folder. Two delegates of
different harnesses in one folder each get only their own plugin. Cursor still reads what is the folder's and
yours (the project's `AGENTS.md` and `.cursor/`, your `~/.cursor/`), as it does for any run. A delegate's chat is
not noted, so your own `ynh run -v cursor --resume` does not pick it.

**The folder must be one Cursor already trusts.** A delegate is a one-shot run, so it is passed `--force`, and ynh
asks Cursor first ([Cursor Workspace Trust](vendors.md#cursor-workspace-trust)). In a folder Cursor does not
trust, `cursor-agent` is never given the task and the delegation ends `failed`, with a message that names the
folder. To fix it, run `agent` in that folder once and accept its trust prompt, or trust a parent folder. A new git
worktree of a trusted repository is not trusted: it needs the same. ynh never passes `--trust` or
`--approve-mcps` for a delegate.

The levels `none` and `edits` are refused on Cursor, as for any run ([Permission levels](permission-levels.md)).
How much of this was shown live is [L50](vendor-parity.md#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live).
Before v0.20.0 a Cursor delegate was refused.

## A delegate stopped on a usage limit (v0.19.0)

When a delegate's vendor stops a run on a usage limit, ynh marks the delegation `failed` with `reason: usage_limit`, and `resets_at` (RFC 3339, UTC) when the vendor said when the limit lifts. `resets_at` is absent when the vendor gave no time ynh can read; it is never guessed. ynh does not retry, and never changes the model or its tier: the caller decides what next.

`reason` and `resets_at` are in the delegation record, in the `ynh-delegates` results (`delegate_status`, `delegate_result`, `delegate_list`, beside `message`), and on a task over A2A, in the failure message's text (`reason: usage_limit, resets_at: ...`, then the rest) and its metadata (`ynh.reason`, `ynh.resets_at`). They are optional fields, so a consumer that does not read them sees the same failure as before. Only delegations carry them: `ynh agent run`'s result is unchanged.

The vendor's adapter reads its own output, and only when the run exited non-zero: the end of what it wrote to standard output and error. A reset time with no zone (Codex) is read in the zone of the machine ynh runs on; a clock time with no date is the next time the clock reads that.

| Vendor | Reports `usage_limit` | Matched from |
|---|---|---|
| Claude Code | yes, with `resets_at` | A recorded delegate that exited 1 with `You've hit your 5-hour limit · resets 8:20pm (Europe/London)`; the weekly and per-model forms (`limit · resets Dec 20, 2pm (...)`) follow the same line |
| Codex | yes, with `resets_at` when it says `try again at` | The message strings of codex-cli 0.177.1 (`You've hit your usage limit. ... or try again at 3:45 PM.`), not a live run |
| Copilot CLI, Cursor, OpenCode | not yet: a plain failure | Their usage-limit output is not known to ynh |

## The A2A endpoints

`ynh run` opens one endpoint for each `delegates_to` entry whose transport is `a2a`, and closes them when
the run ends. A delegation already running is a detached session and goes on.

- Listens on `127.0.0.1`, a free port; JSON-RPC served with [a2a-go](https://github.com/a2aproject/a2a-go)
  v2 (v2.8.0); its own random bearer token.
- Every request but the agent card needs `Authorization: Bearer <token>`. A wrong or missing token is HTTP
  401 and starts nothing. The card is served without a token.
- A first message starts a session of the delegate, or queues the task at a live one that accepts tasks ([Delegating to a live session](delegate-sessions.md#delegating-to-a-live-session)). A card fetch or a refused call starts nothing.

| A2A task state | Delegation |
|---|---|
| `submitted` | queued at a live session of the delegate (`route: live`); nothing is started and no session has taken it yet |
| `working` | running: a session of its own (`route: headless`), or a live session that has taken the task |
| `input-required` | the delegate has asked a question; answered by a message on the same task |
| `completed` | finished; the result is an artifact |
| `canceled` | cancelled, killed after the grace period of a stop, or ended because the run's folder was removed (a deleted worktree, say); the run's process group is stopped. For a removed folder `error` reads `canceled: the run's folder was removed`, and `ended` and `stop_outcome` are unset. A delegate that ends itself on a stop message ends `completed` or `failed` instead (`ended: finished_on_request`) |
| `failed` | the error, the exit code and the last 40 lines of the run's log |
| `rejected` | the live session declined the task, with a reason; the sender may resend it with `on_live: headless` |

Every result carries the task and context ids. A non-blocking send returns at once and the task goes on.

### Environment of the parent

| Variable | Value |
|---|---|
| `YNH_DELEGATES` | the A2A delegates' names, comma-separated |
| `YNH_DELEGATE_<NAME>_CARD` | the agent card URL |
| `YNH_DELEGATE_<NAME>_AUTH` | `Bearer <token>` |
| `A2ACLI_AGENT_CARD`, `A2ACLI_AUTH` | the same values, set only with exactly one A2A delegate |
| `A2ACLI_CREDENTIAL_HELPER` | a helper that answers with each endpoint's own token; always set |

`<NAME>` is the delegate's harness name upper-cased, every character outside A-Z and 0-9 turned into `_`.
Two entries that map to the same `<NAME>` are refused at run, naming both. A delegate session does not
inherit its parent's `YNH_DELEGATE*`, `A2ACLI_*` or [`AGENT_MEMORY_SIZE`](harnesses.md#default-memory-optional);
it gets `YNH_DELEGATION_RECORD`, which marks it as a delegate's session. `YNH_DELEGATE_MAX_WAIT` and `YNH_PARENT_ASK_MAX_WAIT` are below. Also in the
[CLI reference](reference.md).

## The `ynh-delegates` MCP server

`ynh run` adds `ynh delegate-mcp` over stdio to the parent's MCP config on every vendor, under the name
`ynh-delegates`. A harness that declares an MCP server of that name is refused at run. The entry carries the
endpoints (the `YNH_DELEGATE*` values, and `YNH_HOME`, since Codex hands its MCP servers a trimmed
environment). A run from a baked image has no such server: its config was written at build time.

A live `ynh run` of a parent with A2A delegates gives both routes to the same endpoints. A run from a baked
image opens the endpoints and sets the variables above, but the image holds neither the `ynh-delegates`
server nor either [a2a skill](#the-a2a-cli-route), and ynh's base image has no `a2a` binary. So there is no
supported way for a parent in an image to be told how to reach an A2A delegate ([ynh #1299](https://github.com/eyelock/ynh/issues/1299)).

| | MCP tools | `a2a` CLI |
|---|---|---|
| Needs, one-shot parent at [level `all`](permission-levels.md) | no allow rule (Cursor not run) | the `a2a` binary (0.4.0 or newer); no allow rule |
| Needs, one-shot parent below `all` | the [allow rule](#allow-rules-for-the-tools) for `ynh-delegates` (none on OpenCode; Codex is approved by ynh) | not available: ynh refuses every shell command, [with a rule or without](#the-a2a-cli-route) |
| Results | structured, with a declared schema | the CLI's own output |
| Handle | `task_id`, `dlg-` and 16 hex digits | the A2A task id the CLI prints |
| Waiting | a bounded `wait` on the call, or poll | `send --async` and `task get` |

Both reach the one delegation record, so `delegate_list` shows a task started with the CLI, but its id
there is the handle, not the A2A task id the CLI used. A task started with the CLI can be answered with
`delegate_reply`; one started with a tool can be inspected with `delegate_status`.

### Tools

Every tool returns `structuredContent` with a declared `outputSchema`, and the same JSON as text. A
delegation's fields: `task_id`, `context_id`, `delegate`, `state` (`submitted`, `working`, `input-required`, `completed`,
`failed`, `canceled` or `rejected`), `route` (`live` or `headless`), `route_reason` (why the task went headless although a live session of the delegate was open: that session takes no tasks, and why), `session` and `cwd` (the live session that got the task, or the one started for it), `message`, `reason` and `resets_at` when a delegate [stopped on a usage limit](#a-delegate-stopped-on-a-usage-limit-v0-19-0), and `result` once completed or `log_tail` once failed; `asked_at` and
`waiting_seconds` while `input-required`; `needs_human` once finished, when the delegate raised [questions for a person](#questions-from-a-delegate); `model`, `model_from`, `model_tier`, `model_table_from`, `effort` and `effort_from` ([Model and effort](#model-and-effort), from v0.18.1; the tier fields from capabilities 0.12.0); `auto_approve` and `auto_approve_from` ([Permission level](#permission-level)); from v0.20.0 `context`, `context_from` and `context_applied` ([Context level](#context-level)). `delegate_list` returns them as a list under `delegations` with, from v0.20.0, `finished_total` and `finished_omitted`; it leaves `result` and `log_tail` out of a finished one. `ynh_ps` returns `sessions`.

| Tool | Does |
|---|---|
| `delegate_to_<name>` (`task`, optional `wait`, optional `on_live`, optional `bead` (the work item the task is for, shown by `ynh ps`), from v0.18.1 `model`, `effort`, from v0.18.2 `auto_approve`, [Permission level](#permission-level), and from v0.20.0 `context`, [Context level](#context-level)) | Sends the task through the delegate's A2A endpoint, with its token. When a live interactive session of the delegate accepts tasks it is queued there (state `submitted`, `route: live`) and nothing starts; otherwise a headless session starts, opened with the model and effort the call, the parent's entry or the delegate's default chose (state `working`, `route: headless`). A live session keeps its own model, effort and context level, so a call that names a `model`, `effort` or `context` while one is live is refused before it is queued (the task fails, naming what was asked for and the live session, and the fix: resend with `on_live: headless` to run it in a session of its own with them, or without them to queue it); a call that names neither is queued as before. The parent's entry and the delegate's default model and effort are not applied to a queued task: the live session runs with its own, and ynh does not know them, so the task still queues and its record, `delegate_status` and `delegate_result` report `model_from` and `effort_from` as `live_session` with no `model` or `effort` value. `on_live` is `queue` (the default) or `headless`, and `headless` always starts a session of its own. It returns the handle: at once with no `wait`, or after up to `wait` seconds (at most the wait limit) when the delegate finishes or asks something first. A client that offers MCP Tasks (Claude Code interactive) is the exception: it gets a task at once and `wait` is not used, so a parent there holds with `delegate_status` and a `wait` ([MCP Tasks, below](#tools), [ynh #902](https://github.com/eyelock/ynh/issues/902)). A wrong or missing token's 401 comes back as a tool error. |
| `delegate_list` (from v0.20.0 optional `limit`, optional `offset`) | The delegations of this parent harness in this working folder, with their state, including those from earlier sessions and the `a2a` CLI, oldest first. Every unfinished one is listed. From v0.20.0 only the `limit` finished ones that ended most recently are (default 20, at most 50, 0 for none), after skipping the `offset` most recent; each is without `result` and `log_tail`, which `delegate_result` returns. A listing also makes this session the owner of each unfinished delegation whose owner is gone ([Outliving the parent](delegate-sessions.md#outliving-the-parent)). `finished_total` counts the finished delegations and `finished_omitted` those left out, so the reply stays within a client's size limit ([ynh #1532](https://github.com/eyelock/ynh/issues/1532)). |
| `ynh_ps` (optional `all`) | The sessions ynh has launched that are live, orphaned or unreachable, plus the delegates only an A2A endpoint knows (`source` `endpoint`: idle, or live while a task of it runs), the same listing as `ynh ps --json` ([presence](presence.md)); `all: true` adds ended and dead sessions, as `--all` does. |
| `delegate_status` (`task_id`, optional `wait`) | The state. When `input-required`, `message` is `<delegate> asks: <question>`. |
| `delegate_result` (`task_id`, optional `wait`) | The result once completed; the state for one still going. |
| `delegate_cancel` (`task_id`, optional `grace`, optional `wait`) | Stops a delegation in two steps ([Stopping a delegate](delegate-sessions.md#stopping-a-delegate)): a stop message first (finish the current step, record where it got to, hand back), then a kill only if the delegate has not ended when the grace period is over. `grace` is the period in seconds (default 300, or `YNH_STOP_GRACE`); `wait` is how long the call holds (at most the wait limit). The result carries `ended`: `finished_on_request` when the delegate ended itself (the state is then `completed` or `failed`, with the delegate's own hand-back as `result`), or `killed_after_grace` (state `canceled`). A delegate still finishing when the call returns has state `working` and `stop_deadline`; it is killed at the deadline even if nobody asks again and the parent session has ended, because the delegate's own supervisor process (`ynh delegate-run`) holds the deadline. A delegation with nothing running yet (queued at a live session, or not started) is cancelled at once. |
| `delegate_reply` (`task_id`, `message`, optional `wait`) | A message on the same task: the answer to a question. A reply when no question is open (already answered, withdrawn, raised for a person with `needs_human`, or the task finished) is a tool error; a withdrawn question counts, where the reply used to be dropped without an error. |

**A refused delegation.** When the delegate's session is refused before it starts (a loop, the depth limit,
a bad `YNH_DELEGATION_MAX_DEPTH`), `delegate_to_<name>` is not a tool error. It returns state `failed`, the
reason and its fix in `message`, and no `log_tail`. Its `task_id` is the A2A task id the endpoint made (a
UUID such as `01a21da2-ff4a-7309-b2fb-9c806391c1f0`), not a `dlg-` handle, because no delegation was
recorded: `delegate_list` does not show it, and `delegate_status`, `delegate_result`, `delegate_cancel`
and `delegate_reply` given it are tool errors (`"<task_id>" is not a delegation handle`). A `task_id`
that does not start with `dlg-` is therefore always a refusal. For a loop:

```json
{
 "task_id": "01a21da2-ff4a-7309-b2fb-9c806391c1f0",
 "context_id": "01a21da2-ff4a-73a5-9b0f-aaab1b59adf1",
 "delegate": "reviewer",
 "state": "failed",
 "message": "delegation refused: this is a loop. local/reviewer -> local/reviewer returns to local/reviewer, which is already in the chain.\n  Fix: remove the delegates_to entry that closes the loop, or do this work in local/reviewer itself instead of delegating it back"
}
```

Shown live, 2026-11-27, on a build of `develop` at
[cbe06cbc](https://github.com/eyelock/ynh/commit/cbe06cbc): `ynh run` of a parent whose vendor was a stand-in
that called the `ynh-delegates` server ynh configured, with no model, for a self-loop and for
`YNH_DELEGATION_MAX_DEPTH=0`.

`<name>` is the delegate's harness name, lower-cased, each character outside a-z and 0-9 turned into `_`.
The server has no tool that takes a harness name or a path: a handle is checked against `dlg-` and 16 hex
digits, and must belong to this parent.

`wait` (seconds) holds a call until the delegate finishes or asks a question; past it the call returns the
handle with state `working`. `YNH_DELEGATE_MAX_WAIT` (seconds, 30 when unset) is the longest wait; a larger
`wait` is cut to it. 30 sits under the shortest known default tool-call timeout, Codex's 60 seconds
(`tool_timeout_sec`). A parent that sets its own timeout lower than a wait it asks for loses the call, not
the delegate: the handle is in the record, and `delegate_list` finds it again (shown live, 2026-11-13, on a
build of [ynh #832](https://github.com/eyelock/ynh/pull/832): Claude Code with `MCP_TOOL_TIMEOUT=5000`, Codex
with `tool_timeout_sec=5`).

**MCP Tasks.** Under [`delegate_questions: client`](harnesses.md#delegate-questions-optional), a client that
offers the Tasks extension (`io.modelcontextprotocol/tasks`) gets a task at once from a delegate's tool, and `tasks/get`, `tasks/update` and `tasks/cancel` map onto the delegation; the
task id is the handle. Of the five vendors, only Claude Code's interactive mode offered Tasks in the spike of
2026-11-03. The Go MCP SDK has no Tasks extension ([go-sdk #626](https://github.com/modelcontextprotocol/go-sdk/issues/626)),
so ynh writes this server's JSON-RPC itself.

> **Known issue.** OpenCode (2.2.3) exposes MCP tools through Code Mode: the model sees one `execute` tool and calls
> `tools["ynh-delegates"].delegate_to_<name>({...})` inside it. In a check of 2026-11-13 a parent did not find
> the tools until its prompt named Code Mode.

### Allow rules for the tools

Below [level `all`](permission-levels.md), a headless vendor denies MCP tools until they are allowed. At `all`, the
default for a one-shot `ynh run`, Claude Code and Copilot CLI need no rule (live, 2026-12-31, at `develop`
[aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c): called at `all`, refused at `edits`). These rules are for an `a2a` delegate's
`ynh-delegates` server; a `native` delegate's own servers need the rules in
[Allow rules for a native delegate's MCP servers](#allow-rules-for-a-native-delegate-s-mcp-servers).

| Parent | Allow rule |
|---|---|
| Claude Code | `--allowedTools mcp__plugin_<harness>_ynh-delegates` (so `mcp__plugin_boss_ynh-delegates__delegate_to_reviewer` for the harness `boss`), or an `allow` entry in your user settings, `~/.claude/settings.json`. A project `.claude/settings.json` or `.claude/settings.local.json` counts only in a workspace Claude Code trusts ([Approval on a one-shot run](mcp.md#claude-code-format), [ynh #858](https://github.com/eyelock/ynh/issues/858)) |
| Codex | none: ynh sets `mcp_servers.ynh-delegates.default_tools_approval_mode="approve"` for a one-shot run, unless your config or `-c` sets it |
| Copilot CLI | `--allow-tool=ynh-delegates` |
| OpenCode | none |
| Cursor | not known: the route has not been run on Cursor |

The MCP server runs outside Codex's sandbox, so this route needs no sandbox network.

`ynh doctor` checks these for a harness with A2A delegates (none for one with only `native` delegates), as
warnings that never fail a run. It reads the vendor's settings on disk, not the parent's permission level, and cannot confirm a rule given on
a command line (`--allowedTools`, `--allow-tool`, `-c`), so it warns in both cases. For Claude Code it reads the three
settings files as JSON, `permissions.allow` and `permissions.deny` apart (a rule only in a project file
counts only when Claude Code trusts the workspace, read from `~/.claude.json`, with symlinks resolved on both sides),
and warns when a deny rule names
the server or one of its tools even if an allow rule is also there. For Copilot CLI it only looks for the
allow entry's text; a denied entry is not seen.

| Finding | Fix |
|---|---|
| Claude Code: a `permissions.deny` rule for `mcp__plugin_<harness>_ynh-delegates` (or one of its tools), or no allow rule for it in `~/.claude/settings.json`, `.claude/settings.json` or `.claude/settings.local.json` | remove the deny rule; add the allow rule to `permissions.allow` in `~/.claude/settings.json`, or pass `--allowedTools` |
| Claude Code: the allow rule is only in `.claude/settings.json` or `.claude/settings.local.json`, and `~/.claude.json` records no trust for the folder or a parent (or cannot be read, which is said separately) | add the rule to `~/.claude/settings.json`, trust the workspace in Claude Code, or pass `--allowedTools`; fix `~/.claude.json` if it is unreadable. Trust is read only from `~/.claude.json` |
| Copilot CLI: no `ynh-delegates` entry in `~/.copilot/config.json`, `~/.copilot/settings.json` or `.copilot/settings.json` | add it to the allowed tools, or pass `--allow-tool=ynh-delegates` |
| Codex: `~/.codex/config.toml` sets `mcp_servers.ynh-delegates.default_tools_approval_mode` to something other than `approve`, or the harness sets `mcp_manual_approval` and the config does not approve it. The second matters only to a run below [level `all`](permission-levels.md): at `all`, the default, Codex calls the tools with the setting on ([what was run](mcp.md#mcp-manual-approval-at-each-level)), and `ynh doctor`, which does not read the level, warns anyway | remove the line or set it to `"approve"`; drop `mcp_manual_approval` |
| Cursor | not checked, and said so |
| OpenCode | nothing to check |

## The a2a CLI route

When a harness has an A2A delegate, `ynh run` writes two skills into the parent's vendor skill folder:

- `a2a-cli`, the official skill, vendored unchanged from a2a-cli commit
  `5c95123d1c8d50a1cd6dfc2f28a14f5533a383ae` (skill version 2026.09.22), Apache-2.0, in
  `internal/a2acli/vendored/a2a-cli/`.
- `ynh-a2a-delegates`, ynh's companion (`internal/a2acli/companion.md`), written again for each launch with
  each delegate's card address, which a command passes with `-a`.

Commands: `a2a send -a <card address> --async "<task>"`, then `a2a task get -a <address> <id>` until
`input-required` (answer with `a2a send --task-id <id> "<answer>"`) or `completed`; `a2a task cancel <id>`
stops it in two steps ([Stopping a delegate](delegate-sessions.md#stopping-a-delegate)): the request holds for the grace period (five minutes by default) while the delegate is asked to finish and hand back, so it may end `completed` or `failed` with `finished_on_request`, or `canceled` with `killed_after_grace`. The CLI's own request timeout is 30 seconds by default, so a cancel of a delegate that is still finishing can time out on the CLI while the stop goes on; pass `--timeout` as long as the grace period (`--timeout 330s`) to wait for the end, or read the state with `a2a task get`. The kill at the deadline does not depend on the CLI waiting. A command carries no variable: Claude Code refuses one under `Bash(a2a:*)`
([ynh #849](https://github.com/eyelock/ynh/issues/849)). The token comes from the credential helper: for every
run with A2A delegates ynh writes a private script (mode 0700, in its own temporary folder), scoped to
`127.0.0.1`, and sets `A2ACLI_CREDENTIAL_HELPER` to it. The folder is removed when the session ends, normally
or on SIGINT, SIGTERM or SIGHUP once the vendor is running; it is left behind on SIGKILL, and the next launch
with A2A delegates removes any such folder older than seven days. A run from a baked image writes neither skill
([The `ynh-delegates` MCP server](#the-ynh-delegates-mcp-server)).

ynh does not install the `a2a` binary. `ynh doctor` warns (never fails) when this route would not work:

| Finding | Fix |
|---|---|
| `a2a` is not on PATH, or older than 0.4.0 | `curl -fsSL https://raw.githubusercontent.com/a2aproject/a2a-cli/main/install.sh \| A2A_VERSION=0.4.0 sh`, or `brew tap a2aproject/a2a-cli https://github.com/a2aproject/a2a-cli && brew install a2a` |
| the vendored skill is missing from the run dir's skill folder or differs from the pin | `ynh run <harness>` writes the pinned copy |
| Codex: the sandbox is not `workspace-write` with `network_access = true` | in `~/.codex/config.toml`, `sandbox_mode = "workspace-write"` and `[sandbox_workspace_write]` `network_access = true` |
| Claude Code: no `Bash(a2a:*)` allow rule | add it to `permissions.allow`, or pass `--allowedTools 'Bash(a2a:*)'`. One rule covers every command, for any number of delegates |
| Copilot CLI: no `shell(a2a:*)` allow rule | add it to the allowed tools, or pass `--allow-tool 'shell(a2a:*)'` |

> **Watch out.** With Codex's default sandbox the CLI cannot reach `127.0.0.1` (`connect: operation not permitted`);
> turning `network_access` on fixes it and means the shell is no longer sandboxed from localhost generally.

The CLI is a shell command, so the parent's [permission level](permission-levels.md#what-each-vendor-is-passed) decides
whether a one-shot `ynh run` can use it:

| Parent | At `all`, the default | At `edits` or `none` |
|---|---|---|
| Claude Code | runs, with no allow rule | refused, also with `--allowedTools='Bash(a2a:*)'`: ynh passes `--disallowedTools 'Bash(**)'` |
| Copilot CLI | runs, with no allow rule | refused, also with `--allow-tool='shell(a2a:*)'`: ynh passes `--deny-tool shell` |
| Codex | runs, and reaches `127.0.0.1` with no `config.toml` change: ynh passes `--dangerously-bypass-approvals-and-sandbox` | `none`: no shell tool; `edits`: ynh refuses to start |
| OpenCode | runs, with no allow rule | refused: ynh sets `bash` to `ask`, which a one-shot run rejects |
| Cursor | not run | ynh refuses to start |

The allow rules and the Codex sandbox setting are for an interactive parent, where the vendor otherwise asks a person or
uses its own sandbox. `ynh doctor` reads settings files, not the level, so it warns about them at `all` too.

The Claude Code, Copilot CLI and Codex cells at `all`, Claude Code at `edits` and `none`, and Copilot CLI at `edits` were
run live on 2026-12-31 at `develop` [aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c), with a stand-in `a2a`
command that fetched a page from `127.0.0.1` (Claude Code 2.1.358, Copilot CLI 1.0.129, codex-cli 0.180.0). The other
cells are from `internal/permission/vendor.go`.

## Questions from a delegate

A delegate's session gets `ask_parent` from an MCP server named `ynh-parent` (`ynh parent-mcp`), added by
`ynh run` on every vendor, only when `YNH_DELEGATION_RECORD` is set. A harness that declares an MCP server of
that name is refused at run.

`ask_parent` (`question`, optional `wait`, optional `needs_human`) writes the question to the delegation record and waits, at most 45
seconds (`YNH_PARENT_ASK_MAX_WAIT`, in seconds). The record puts the delegate's A2A task into
`input-required`, with the bare question as its A2A status message (what `a2a task get` shows); ynh's `delegate_status` reports it as `<delegate> asks: <question>`. The parent sees it by its route. By default
([`delegate_questions`](harnesses.md#delegate-questions-optional) absent) it is the result route in every
session, and an interactive session is told of the question, and of the run's end, in its
[ynh inbox](delegate-sessions.md#notices-to-the-owning-session). A harness that sets `delegate_questions` to
`client` gets the two client routes below, where its client offers them, in a headless parent too, where the
client answers them:

| Route | What the parent sees | How it answers |
|---|---|---|
| MCP, with Tasks (Claude Code interactive) | the task moves to `input_required` with an `elicitation/create` in `inputRequests` | `tasks/update`; a declined elicitation is recorded as `(the parent declined to answer)` and the delegate's tool says `declined` |
| MCP, elicitation but no Tasks (interactive Codex, Copilot CLI, OpenCode) | during a call that waits, a server-initiated `elicitation/create`, once per question | the elicitation, or `delegate_reply` (then the elicitation's answer is dropped). A client that refuses, declines or cancels has not answered: Cursor's CLI refuses without asking, Copilot CLI's `-p` declines at once, and interactive Codex (codex-cli 0.177.1) cancels without showing the question, which leaves its model to ask the person itself or answer in their place ([ynh #1297](https://github.com/eyelock/ynh/issues/1297)) |
| MCP, `delegate_questions` `model` (the default), any parent | state `input-required`, `message` is `<delegate> asks: <question>`, with `asked_at` and `waiting_seconds`; in an interactive session, a line in its inbox | `delegate_reply` on the same task: the model answers, not a person, unless it puts the question to one ([a parent's model answers a delegate's question](vendor-parity.md#l39-a-parent-s-model-answers-a-delegate-s-question-not-a-person)) |
| `a2a` CLI | `a2a task get` shows `input-required` with the question as the status message | `a2a send --task-id <id> "<answer>"` |

With `needs_human: true` the call records a question only a person can answer and returns at once with state
`needs_human`; it takes no `question_id` or `withdraw`, and `wait` is not used. The question never puts the
task into `input-required`, so none of the routes above applies, and `ynh ps` does not list it as open. When
the delegation ends, the result's `needs_human` lists each one (`question_id`, `question`, `asked_at`) and
`message` tells the parent's model to put them to the person and not answer in their place (advisory: ynh
cannot enforce it). A `completed` or `canceled` A2A task carries the same words as its status message, and a
`failed` one after its failure text. `delegate_reply` refuses an answer while the task
runs and after it ends, and `a2a send --task-id` refuses one while it runs; a task left `input-required` by a withdrawn
question instead drops the message and follows the run. In every case the person's answer starts a new task.

`ask_parent` returns `needs_human`, `answered`, `declined`, `unanswered`, `withdrawn`, `ended` (the delegation was
cancelled while it waited) or `stop` (the parent asked the delegate to stop: the question is left as it is, and
the message says to finish the current step, write down where it got to and end), with `question_id`, the `answer` when answered, and a `message` on what to do
next. When the wait runs out it returns `unanswered` and the question stays open; the delegate may call
`ask_parent` again with `question_id` to keep waiting, with `question_id` and `withdraw` to close it, or
carry on. A delegation that has ended shows its final state, whatever it left open. A task on the CLI route
left `input-required` stays so until it is next spoken to. Each answer is recorded against the question it was
given for; a late elicited answer for a question already answered is dropped. `delegate_reply` refuses a reply once no question is open, a withdrawn one included. `a2a send --task-id` is not checked against the record this way: on a withdrawn question the endpoint drops the message and returns the run's state, with no error, also when the delegate has since raised a question for a person.

**Allowing `ask_parent`.** Codex's `ynh run` approves it with the harness's own servers; Copilot CLI's
`--allow-all-tools` and OpenCode need nothing. For Claude Code, `ynh run` adds
`--allowedTools=mcp__plugin_<delegate>_ynh-parent` to a delegate's one-shot session, and the same kind of
rule for the delegate's own declared MCP servers, only on a delegate's one-shot Claude Code session whose
delegation record names that harness: not on a harness run directly, not on a harness a delegate's model runs
from its shell, not an interactive session, and not with `mcp_manual_approval`
([MCP servers](mcp.md#claude-code-format), [ynh #858](https://github.com/eyelock/ynh/issues/858)).

## The delegation record

One record per delegation under `$YNH_HOME/delegations/`, keyed by the parent harness and its working folder.
It holds the handle, the delegate, the task, its status and each change with a timestamp, the questions and
answers, the exit code and the result, and for a delegate that stopped on a usage limit its `reason` and `resets_at`. The delegate runs detached: a ynh process in its own process group, with
the vendor CLI as its child.

- If the session process is killed outright, the next status or cancel notices that the recorded process (its
  id and start time) is gone, marks the delegation `failed` with an error saying so, and stops the run if it is
  still the recorded process. Cancel signals the process group only while its leader is the process the record
  names.
- The start time is read from `/proc/<pid>/stat` where there is a `/proc` (Linux, including BusyBox images such
  as ynh's own) and from `ps -o lstart=` on macOS. When it cannot be read, a process that still exists is treated
  as alive, and nothing is signalled unless the run, or its parent session process, is verifiably the recorded
  process. Otherwise cancel marks the delegation `cancelled`, records in `error` that the run was not signalled
  and may still be running, and leaves the process alone.
- The handle tools take a handle, never a path.

## Run dir snapshots

1. Under the assembly lock, a run assembles into a staging folder, including every per-launch file, and hashes
   the tree (paths, modes, contents).
2. If a snapshot with that hash exists, it is hashed again before it is used, because a vendor may have written
   into it. Equal: the run uses it and discards the staging folder. Different and held by no session: the
   snapshot is replaced in place. Different and held by a session: it is left alone and a sibling
   `<hash>.<n>` is sealed (and reused by later runs). A snapshot that cannot be removed is passed over the same
   way. Each written-into snapshot prints one line on stderr: `ynh: snapshot <key> of <name> had been written
   into; rebuilt it` when it was replaced, or `ynh: snapshot <key> of <name> had been written into and could
   not be removed (<err>); using a new one` when it could not be removed. With no snapshot at that hash, the folder is renamed to
   `$YNH_HOME/run/.snapshots/<name>/<hash>`.
3. `$YNH_HOME/run/<name>` is a symlink, swapped to the snapshot atomically. The legacy bare-name alias keeps
   resolving, and so do project symlinks planted before the pins below.
4. The run takes a shared lock on its snapshot's lock file (under `cache/run-locks/`), and holds it until the
   vendor exits ([ynh #745](https://github.com/eyelock/ynh/issues/745)).
5. The run launches the vendor on the snapshot's real path, never the stable link.
6. The run deletes each snapshot that is not current, pinned or locked. A pin is the link
   `$YNH_HOME/run/.pins/<name>/<vendor>`: `--install` makes it, and each later run of that vendor moves it on. `ynh uninstall` removes a
   harness's pins, and `ynh prune` those of a harness no longer installed.

A baked image's pre-assembled run dir is not assembled again: the run uses it, writing only what is composed at launch
([Docker](docker.md#hooks-and-mcp-servers-in-the-image)). Limit: Codex project symlinks (planted by `--install`) point through
the Codex pin, so they show the newest snapshot made for Codex, not the session's. A person's own Codex run starts in the
project, not a snapshot, so its `--resume` looks for the harness's marker line in sessions that started in that
folder ([Vendor Notes](vendors.md#vendor-notes)). A person's own Cursor run never starts in a snapshot: from v0.19.0 it starts
in the project, never gets `--trust` (interactive, Cursor asks for Workspace Trust itself; one-shot, [the folder, and each added one, must already be trusted](vendors.md#cursor-workspace-trust)), and `--resume` finds the newest
chat ynh launched there by a launch log ynh keeps. ([Vendors](vendors.md#vendor-notes),
[Cursor resume and interactive trust, not shown live](vendor-parity.md#l38-cursor-resume-and-interactive-trust-not-shown-live)).
