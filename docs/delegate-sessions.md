# Delegate sessions

When you ask your parent harness to hand a piece of work to another harness, the other harness, its
**delegate**, does not become a part of your parent's session. It runs as its own ynh session, with its
own vendor, instructions, MCP servers, hooks and workspace folders. Your parent asks, the delegate works
on its own, and you see its answer, through your parent. If the delegate has a question, it goes back to
your parent, which answers it or hands it to you.

This page explains why delegates work this way and how the pieces fit. It is explanation: it says why,
and does not list every field, tool and message. For those, see the [delegates reference](delegates-reference.md);
the manifest fields themselves are in [delegates_to](harnesses.md#delegates-to-optional) and
[Transport](harnesses.md#transport). For tasks, see the how-tos: [add a delegate](how-to/add-a-delegate.md),
[allow a headless parent](how-to/allow-a-headless-parent.md),
[reach delegates with the a2a CLI](how-to/reach-delegates-with-the-a2a-cli.md),
[make a delegate native](how-to/make-a-delegate-native.md),
[manage a running delegation](how-to/manage-a-running-delegation.md) and
[find a delegation after a restart](how-to/find-a-delegation-after-a-restart.md).

> **Note.** Status, and what was and was not shown live, is on the [parity page](vendor-parity.md), which
> lists each known gap in what a vendor receives as a numbered **limit** with its evidence. This page claims
> only what those limits show. The ones that apply sit beside the text they qualify, below.

## Why

**A subagent is only part of a harness.** A `native` delegate is a vendor subagent definition inside the
parent's session. On every vendor it carries its instructions; only on Claude Code its MCP servers; on
no vendor its hooks or workspace folders ([known limit L12, delegates carry only part of a harness](vendor-parity.md#l12-delegates-carry-only-part-of-a-harness)).
It also ends with the parent's session. A delegate that is its own ynh session is assembled like any
other run, and it can outlive whoever started it.

> **Known issue.** On OpenCode a workspace grant shuts nothing out: with no restricted agent, OpenCode reads
> folders outside its own whether or not the delegate's harness grants them
> ([known limit: OpenCode reads outside folders without a workspace grant](vendor-parity.md#l41-opencode-reads-outside-folders-without-a-workspace-grant)).
> ynh still writes the grant. Cursor is waived for v0.18.0: not required for the release, and not claimed
> verified.

**No vendor CLI speaks A2A, so ynh bridges it.** The five vendor CLIs are not A2A clients (when this
was designed, each had at most an open request, for example
[anthropics/claude-code #104852](https://github.com/anthropics/claude-code/issues/104852)). So a parent
reaches a delegate through a bridge, and ynh gives it two, both reaching the same endpoints: ynh's own
MCP server, which every vendor CLI can call, and the [official a2a CLI](https://github.com/a2aproject/a2a-cli)
as a shell route.

**A2A on the wire, not MCP alone.** [A2A](https://a2a-protocol.org/latest/specification/) (Agent2Agent)
is built for one agent handing a task to another: a durable task id, a cancel, and a state,
`input-required`, for a question back to the sender, answered by a new message on the same task. MCP has
these only through its Tasks extension, which only Claude Code's interactive mode offered when the
design was made. A2A is also what other agent tools speak. The cost is local plumbing: one HTTP endpoint,
one port and one token per delegate.

**The token, not the bridge, keeps a parent to its own delegates.** The `a2a` CLI can message any URL, so
a rule like "a parent starts only the delegates it names" cannot live in the bridge. It lives on the
delegate's side: each endpoint has its own bearer token, and only the parent's run holds it.

**Why `native` stays.** Native is a setting, per entry or for the whole harness, for a parent that wants
its delegate inside its own session and accepts what that costs: the delegate keeps its instructions but
loses its hooks and workspace folders, and its MCP servers on every vendor but Claude Code ([known limit L12, delegates carry only part of a harness](vendor-parity.md#l12-delegates-carry-only-part-of-a-harness)).

## The shape

```
                      ┌── MCP (stdio) ──> ynh-delegates ──┐
parent vendor CLI ────┤                (ynh delegate-mcp) ├── A2A over HTTP, ──> localhost endpoint ──first message──> delegate's ynh session
 (ynh run of parent)  └── shell ──> a2a CLI ──────────────┘   bearer token        (one per a2a delegate,              (detached, own run dir,
                                                                                   opened by ynh run)                  own vendor and harness)
                                                     │                                                                         │
                                                     └──────────────────── delegation record on disk ─────────────────────────┘
```

- `ynh run` of a parent opens one localhost A2A endpoint for each `a2a` delegate, and puts each
  endpoint's card URL and token in the parent's environment and in the `ynh-delegates` MCP server's entry.
- The delegate's task is sent on its endpoint's first message, never before: a session of the delegate starts, or a live one that accepts tasks takes it ([Delegating to a live session](#delegating-to-a-live-session)).
- The parent never holds the delegate's tools. It sees the delegate's state, its questions and its result.
- Everything about a delegation is written to a record on disk, so either route, or a parent that
  restarted, reads the same state.

## Which harness a delegate runs as

A `delegates_to` entry is a source, not an installed harness. For an `a2a` entry, ynh finds the installed
harness whose recorded source matches and runs the delegate as that harness. So the delegate must be
installed (`ynh install <source>`) and **trusted** first: `ynh trust accept <id>` records that you have read
what the harness will run (its commands, hooks and MCP servers), which is explained under
[What a command sensor can reach](sensors.md#what-a-command-sensor-can-reach). A delegate that runs
nothing is matched without accepting, but its session is a one-shot run, which is refused until it is
accepted; accepting the parent accepts it too.

> **Watch out.** A delegate that is not installed, not trusted, changed since it was trusted, or unreadable
> refuses the parent's whole run, before the vendor starts, with the command that fixes it. A parent must
> not start believing it has a delegate it cannot reach, and ynh never installs or trusts anything on a
> parent's behalf. The messages are in the
> [reference](delegates-reference.md#refusals-when-a-delegate-cannot-be-matched); the steps to add one are
> in [Add a delegate](how-to/add-a-delegate.md).

> **Intended, not run.** A delegate installed from a registry entry, then trusted and started by its parent. One
> installed from a remote git URL was run on Claude Code on 2026-12-31
> ([Add a delegate](how-to/add-a-delegate.md#checked-against)).

## Trust

- A parent can start only its own `a2a` delegates: each endpoint refuses any request without its token,
  and only the parent's run holds it.
- An `a2a` delegate runs under its own trust grant: its MCP servers, hooks and focus prompt are reviewed
  there, not in the parent's digest. A `native` delegate is part of the parent's session, so its servers
  and focus prompt are in the parent's digest.
- The parent's digest covers every entry as written (source, profile or focus, and its settled
  transport), so repointing an entry or flipping it between `a2a` and `native` asks for review again.
- A delegate's own `delegates_to` applies only inside its own session.

## Reaching a delegate

Every run, a delegate's included, sets `YNH_SESSION_ID` to its own session id, the id `ynh ps` lists for it, and
never leaves the id of the run that started it in place. A tool that reads it from a delegate's shell, or from a
nested `ynh run`, gets that run's id; to tell whether a session is live, look the id up in `ynh ps`.

`ynh run` opens the endpoints and closes them when the run ends; a delegation already running is a
detached session and goes on. An endpoint's address and token reach the parent through its environment
and the MCP server's entry, never through a command. The variables and the task states are in the
[reference](delegates-reference.md#the-a2a-endpoints).

## Reaching a delegate over MCP

`ynh run` adds one MCP server, ynh itself, to the parent's MCP config on every vendor, under the name
`ynh-delegates`. It has one tool per delegate and six more for every parent, and it returns structured
results with a declared schema, because in a spike an OpenCode parent given plain text tried to read the
task id off a string and started a stray task. Calls return at once, because the vendors' own MCP
tool-call timeouts must never be held open by a long delegate: the parent is
[told](#notices-to-the-owning-session) when the delegate asks or finishes, or, where it gets no
notices, polls. The server keeps no
state of its own: it reads the delegation record by handle. The tools, the wait limit, the allow rules
and OpenCode's Code Mode are in the [reference](delegates-reference.md#the-ynh-delegates-mcp-server).

## The a2a CLI route

The other route is the official `a2a` CLI with its skill. `ynh run` writes two skills into the parent's
vendor skill folder: the official `a2a-cli`, vendored unchanged, and `ynh-a2a-delegates`, ynh's own short
companion that lists each delegate's card address and how to use the CLI. A command carries no variable
and no credential: Claude Code refuses a command with a variable under the rule `Bash(a2a:*)`
([ynh #849](https://github.com/eyelock/ynh/issues/849)), so the address is written into the skill and the
token comes from a small credential helper that ynh writes for the run. ynh does not install the `a2a`
binary. Which route the parent uses is its choice: ynh states no preference. A one-shot parent has that choice only at
[level `all`](permission-levels.md): below it ynh refuses every shell command, this CLI included. The commands, the doctor's
checks and the Codex sandbox cost are in the [reference](delegates-reference.md#the-a2a-cli-route).

## Delegating to a live session

`delegate_to_<name>` first asks presence ([Session presence](presence.md)) whether an **interactive session of the delegate's installed harness is live and accepts tasks** (`accepts_tasks`), in any folder of the same `YNH_HOME`. A seat is the same seat wherever it sits.

- **A live session accepts:** the task goes into that harness's **mailbox** and nothing is started. The result says `route: live`, the `session` and its `cwd`.
- **None does:** a headless session starts as before, `route: headless`.
- **Choose per call:** `on_live` on `delegate_to_<name>` is `queue` (the default) or `headless`, for work that must not land in a person's window. The a2a CLI sends it as the message metadata `ynh.on_live`.

The mailbox is a delegation record in state `queued` (A2A `submitted`) under `$YNH_HOME/inbox/<harness>/`. Nothing listens in the session: the live session takes the task through the **`ynh-inbox`** MCP server that `ynh run` adds to an interactive session on Claude Code, Codex, Copilot CLI and OpenCode:

| Tool | What it does |
|---|---|
| `inbox_list` | The tasks waiting for this harness. |
| `inbox_take` | Take one (the oldest with no `task_id`). **Atomic:** the first live session of the harness to take a task owns it; it is then `working`. |
| `inbox_ask` | Ask the sender a question about a task taken; the task goes `input-required`, answered with `delegate_reply`. |
| `inbox_done` | Report the result and complete the task. |
| `inbox_decline` | Refuse it with a reason: state `rejected`, and the sender may resend it headless. |

Codex (0.177.1) speaks MCP 2026-07-28 to these servers and loads no tools from a reply that lacks that revision's `resultType`, `ttlMs` and `cacheScope`; `ynh-delegates`, `ynh-inbox` and `ynh-parent` send them to a client that names that revision ([ynh #1292](https://github.com/eyelock/ynh/issues/1292)).

`ynh run` allows these tools at launch, so there is no approval prompt: Claude Code `--allowedTools=mcp__plugin_<harness>_ynh-inbox`, Codex `-c mcp_servers.ynh-inbox.default_tools_approval_mode="approve"`, Copilot CLI `--allow-tool=ynh-inbox`; OpenCode needs no rule. A harness that sets `mcp_manual_approval` takes no tasks (its sessions have `accepts_tasks: false`), and neither does Cursor, which has not been run this way, nor a Codex session of a harness that is not accepted (Codex runs a harness's hooks only once it is accepted). A delegation to a harness whose live session takes no task starts a headless session, as before, and its result carries `route_reason`, the reason the session recorded (`no_tasks_reason` in `ynh ps --json`).

#### Telling the session a task is waiting

A session that takes tasks also gets two hooks of ynh's own, `before_prompt` and `on_stop`, added after the harness's own. Each runs `ynh inbox-hook`, which prints one line when the mailbox is not empty and nothing otherwise:

> ynh inbox: 1 task waiting in your inbox from local/ynw. Finish what the person asked first, tell them a task is waiting and from whom, then call inbox_take.

The model finishes the person's request first, says a task is waiting and from whom, then takes it. How the line reaches the model differs by vendor, and the hook prints the form each one passes on:

| Vendor | `before_prompt` | `on_stop` |
|--------|-----------------|-----------|
| Claude Code | plain stdout | `{"decision":"block","reason":"..."}`, which makes the model continue into `inbox_take` |
| Codex | plain stdout | the same block JSON |
| Copilot CLI | `{"additionalContext":"..."}` | the same block JSON |

An `on_stop` hook wakes the model for a task once per session, and not at all on the stop that a block itself caused (`stop_hook_active`), so a model that declines a task is not woken again in a loop. `before_prompt` repeats while the task waits: the person's next prompt is the cue. The hook behaviour, and that a session left idle at its prompt runs no hook (so a person presses Enter on any prompt), was measured live on Claude Code 2.1.326, Codex 0.166.0 and Copilot CLI 1.0.113 ([ynh #907](https://github.com/eyelock/ynh/issues/907)).

On OpenCode the two hooks tell the model nothing, because the generated plugin drops hook output; they only record when a turn starts and ends. The plugin tells the session instead: while it is open it runs `ynh inbox-hook --event deliver` once a second and adds what that prints to the session as a synthetic message (`session.synthetic`). `ynh run` hands the plugin that command in `YNH_INBOX_DELIVER`, for a session that takes tasks only.

- An idle session starts a turn. A session in the middle of a turn gets the line into that turn.
- Text typed and not sent stays in the input box, and an open dialog is left alone. Nothing is typed.
- The line goes to the session of the person's latest prompt, never to a subagent's child session. Before the first prompt there is no session to tell, so a task waits until the person's first turn.
- Each task and notice is told once. A model that declines a task is not reminded by the person's next prompt, as it is on the other vendors.

Checked live on OpenCode 2.5.1 ([ynh #1320](https://github.com/eyelock/ynh/issues/1320)); other versions, Linux and resumed sessions have not been run.

#### The idle notice

To tell a person at an idle prompt, `ynh run`, which stays alive as the vendor's parent, watches the harness's inbox and the session's [delegate notices](#notices-to-the-owning-session) and, when a task is queued for an idle session or a notice waits, rings the terminal bell, sets the window title (`<harness>: N task(s) from <sender>`, and `<delegate> asks` or `<delegate> finished` for each notice, comma-separated) and posts an OS notification: through `osascript` on macOS and `notify-send` on Linux when it is installed. The bell and title go to the terminal (`/dev/tty`), not the vendor's output, so a pipe never sees them. A session in the middle of a turn is left alone until the turn ends: the inbox hooks record when a turn starts (`before_prompt`) and ends (`on_stop`), an `on_stop` that delivers a task leaves the session busy because the block starts a turn, and a session no hook has reported on yet counts as idle. Each task and notice is announced once, and the title is handed back when no task or notice is left, or when the session ends with the notice still up. Handing it back uses xterm's title stack: `ynh run` saves the title (`CSI 22;0t`) before the first notice and restores it (`CSI 23;0t`) afterwards, so it returns as it was when the notice went up, even if the vendor wrote another since. On a terminal without the title stack the title is cleared instead, and stays blank until something writes one. The typed nudge is separate.

What is checked: the notice's logic is unit-tested (`cmd/ynh/idle_notice_test.go`). It has not been measured live on a vendor's TUI: that the notification appears, that no vendor TUI redraws over the title and which terminals restore it are release-gate checks, not yet done.

### The typed nudge

A session left idle at its prompt runs no hook, so a task or a delegate's notice waits until a person presses Enter. With the nudge on ([`idle_nudge`](harnesses.md#idle-nudge-optional): on by default for a harness with A2A delegates), `ynh run` runs the vendor in a pty it owns and types the waiting line, plus Enter, into the idle session. Only a session on Claude Code, Codex or Copilot CLI that takes tasks is nudged, on macOS and Linux. An OpenCode session is [told by ynh's plugin](#telling-the-session-a-task-is-waiting) and nothing is typed into it: a typed line could land in a dialog ynh cannot see, such as the command palette. A harness that sets `idle_nudge: true` is told so. When no nudge is typed because the session takes no tasks, `ynh run` says why to a harness that sets `idle_nudge: true`, and says nothing under the default; a one-shot run, a run whose stdin or stdout is not a terminal and a run with filtered output fall back to the vendor keeping the terminal, silently.

What makes a nudge safe, from spike [ynh #908](https://github.com/eyelock/ynh/issues/908):

- **The vendor says it is idle.** ynh's `on_stop` hook marks the session idle and `before_prompt` marks it busy again. Output silence alone is not enough: a nudge typed into a trust, update or permission dialog would answer the dialog.
- **A person is never glued onto.** Nothing is typed while the person has unsent text, has typed in the last 3 seconds, or the vendor's output has moved in the last 2 seconds. What is typed while the line is going in is held and passed to the vendor after its Enter, so it is neither submitted with the line nor lost. Terminal replies on stdin are not counted as typing.
- **A permission prompt is never typed into.** A vendor raises a permission prompt inside a turn, and the session is marked idle only by the stop hook that ends one. A prompt raised after the turn ended (a background subagent's) is not detected.
- **Under `delegate_questions: client`, a delegate's question is never typed into.** Nothing is typed while a delegate of the session (a delegation of this harness started from the session's folder, not yet finished) has a question open. The idle marker is still set then, and the question may be on screen as a client dialog (an elicitation put to this session's client): a typed line could land in it or answer it. The nudge goes once the question is answered or lapses, or the delegation ends. Under `model`, the default, there is no dialog, so a question does not hold the nudge.
- **A single-key answer counts as typing.** ynh cannot see the composer, so a key a dialog takes without Enter (`2` on a Codex approval, say) is treated as unsent text until the next Enter, Ctrl-C or Ctrl-U. That errs on the safe side: the line waits.
- **One line, sent apart.** The text goes first and Enter 400 ms later, and held keystrokes follow 400 ms after that. The text goes as a [bracketed paste](https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h2-Bracketed-Paste-Mode) when the vendor has turned that mode on: Codex 0.177.1 otherwise often takes the Enter as part of the line and leaves it unsent.
- **Once.** A task or a notice already announced to the model is not typed again.

**Job control changes with the setting on.** With the nudge on, the vendor runs in its own session (`Setsid`, in `internal/vendor/nudge_unix.go`) so ynh can own its terminal. Its process group is then orphaned and the kernel discards `SIGTSTP`, so Ctrl-Z in the session prints the vendor's "suspended" message (Claude Code prints "run fg") and nothing stops. Found in a live run ([ynh #1133 comment](https://github.com/eyelock/ynh/pull/1133#issuecomment-7631841642)). Terminal resize was checked on macOS, inside tmux, with Claude Code 2.1.356. Not yet checked at an interactive terminal: Ctrl-Z itself and Linux. Set `"idle_nudge": false` where Ctrl-Z matters.

### When it goes wrong

- **Queued, not taken within take-by (5 minutes):** the task stays `submitted` and the result says `queued at live session <id>, ... not taken yet`. Nothing switches to headless by itself while that session is alive: the sender may wait, or cancel and resend with `on_live: headless`.
- **Queued, then the live session exits:** the next status call finds no live session and starts a headless session with the same task. Nothing is lost.
- **Taken, then the session dies:** `failed`, "the live session ended; resend". It is never re-run by itself, since the work may be half done.
- **Two parents, one seat:** the mailbox is per harness and the take is atomic, so each task is taken once, by one session.

## Questions from a delegate

A delegate session gets one extra tool, `ask_parent`, from an MCP server named `ynh-parent`. A question
travels as an A2A task in state `input-required`. By default it goes to the parent's model, in every session,
interactive and headless: the parent reads it with `delegate_status` and answers with `delegate_reply`, and
may answer it itself, ask another delegate, or put it to the person in its chat first. No dialog is raised. A
harness that sets [`delegate_questions`](harnesses.md#delegate-questions-optional) to `client` gets the
client's own question prompts instead (elicitation, and Claude Code's Tasks), where the client has them; one
that has none, declines or cancels falls back to the result. While a question is open, `ynh ps` lists it under
the session it belongs to, with its age, and `delegate_list` shows `asked_at` and `waiting_seconds` on the
delegation.

### A question only a person can answer

A delegate calls `ask_parent` with `needs_human: true` for a question only a person may decide. The call
records it and returns at once: the delegate is told not to guess, to do what does not depend on the answer,
then to end and name the question. Nobody waits and nothing is asked twice. The delegation is never
`input-required` for it, so there is no question notice, elicitation or dialog.

The finished delegation lists these questions in `needs_human`, and its `message` tells the parent's model to
put them to the person and not to answer in their place. **That instruction is advisory: ynh cannot enforce
what a model does with it.** `delegate_reply` refuses an answer to one; give the person's answer to a new task.

A task queued at a live session asks with `inbox_ask`, which has no `needs_human`: a person is in that
session.

> **Known issue.** In an interactive Codex parent (codex-cli 0.177.1) under `delegate_questions: client`,
> Codex cancels ynh's own question prompt without showing it, and ynh's result then tells the parent's model
> to answer with `delegate_reply`. The model may ask the person first, or answer in their place
> ([ynh #1297](https://github.com/eyelock/ynh/issues/1297), planned for v0.21.0;
> [known limit](vendor-parity.md#l39-a-parent-s-model-answers-a-delegate-s-question-not-a-person)).

### Notices to the owning session

An interactive parent does not have to hold a call or poll to hear from a delegate. When a delegate asks a
question, and when its run ends in any state (completed, failed, canceled or rejected), ynh puts a notice in
the inbox of the session that owns the delegation (`owner_session`), not of any session of the harness. The
two are separate, so a question nobody answers, or that lapses, cannot hold or lose the notice that the run
ended. It is delivered as a waiting task is: by the `before_prompt` and `on_stop` hooks, and, for an idle
session, by the [typed nudge](#the-typed-nudge) or the [idle notice](#the-idle-notice); on OpenCode by
ynh's plugin in place of the hooks and the nudge. The line names the
delegate and the handle and says whether it asks or has finished, and carries none of the delegate's words:

> ynh delegates: painter (dlg-23363d4a24b51165) asks a question. Finish what the person asked first, then call delegate_status with each task_id; answer a question with delegate_reply.

Each notice is told once, and reading the state first (`delegate_status`, `delegate_result`,
`delegate_list`, or a call that returns it) clears it. A question answered or lapsed before the session was
told is not announced.

A call the client cancels (`notifications/cancelled`, as when a person interrupts a wait) clears nothing,
since nobody reads its answer. A client that gives up on a call without sending that, or sends it after the
answer has gone out, looks to ynh like one that read it: that notice is lost, and `delegate_list` still shows
the state.

A session that ends before reading its notices loses the notices, not the state: it is
on the delegation records, where `delegate_list` shows it to a later session (for an older finished one, with
its `offset`). They are not pushed to another
session. While the session lives, `ynh run` also settles its unfinished delegations, so a run whose own
process died without recording an end is still reported.

Notices go to a session that takes tasks ([Delegating to a live session](#delegating-to-a-live-session)), of a
harness with A2A delegates, on the default route. Limits:

- **OpenCode** is told by ynh's plugin, not by the hooks or the typed nudge
  ([Telling the session a task is waiting](#telling-the-session-a-task-is-waiting)). Before the person's
  first prompt it cannot be told.
- **Cursor** has not been run this way, so its session polls.
- A **headless parent** (`claude -p` and the like) has no one to notify: it waits in its calls or polls.
- A session that takes no tasks for another reason (a run from a folder, `mcp_manual_approval`, a Codex
  harness that is not accepted) gets no notices and polls.
- Under `delegate_questions: client` there are no notices: questions and finishes go the client's way, by
  elicitation and Claude Code's Tasks.

### Naming the session that owns a delegate

When a delegation starts or is queued, ynh records the id of the session that asked for it (that run's `YNH_SESSION_ID`) as `owner_session` on the delegation record. `ynh ps` shows it as `owner_session` and `parent`, a question goes to that session, `ynh ps --owner <session>` lists what it started, and `ynh stop --owner` stops it, so two sessions of one harness in one folder are never confused. Only a record made before the owner was recorded has none, and for it ynh still guesses the newest live session of the parent harness in the same folder.

### Naming the bead a task is for

A delegate call may carry an optional `bead` argument, the work item the task is for. ynh has no other way to learn it: a delegated task is only a prompt. The argument travels as the A2A message metadata key `ynh.bead`, is kept as `bead` on the delegation record, and is copied to the delegate session's presence record, so `ynh ps` shows it in its `BEAD` column and `bead` field; `parent` is the session that woke the delegate. A call with no `bead` leaves both empty. To watch a delegate, run `ynh logs <address> --follow` ([Reading a delegate's output](presence.md#reading-a-delegate-s-output)).

A question outlives the delegate's wait: if no answer comes, the delegate is told `unanswered`, the
question stays open in the record, and the delegate chooses whether to keep waiting, withdraw it or carry
on. That keeps the delegate's tool call inside its vendor's timeout without losing the question. Each
answer belongs to one question. The routes, results and limits are in the
[reference](delegates-reference.md#questions-from-a-delegate).

## Stopping a delegate

Cancelling a delegate used to kill it: work in progress was lost. `delegate_cancel` (and `a2a task cancel`, and `ynh stop` on a delegate's session) now stop in two steps, so the delegate can hand back:

1. **A stop message.** ynh records a stop request on the delegation. The delegate learns of it two ways: an `after_tool` and a `before_prompt` hook of ynh's own (`ynh stop-hook`, added to every delegate's session beside the harness's own) print the message to the model at its next tool result or prompt, in the form the vendor passes to the model (a Cursor delegate gets the `after_tool` hook only), and a pending `ask_parent` call returns with state `stop`. The message says: finish the current step, do not start another, write down where you got to, end now.
2. **A grace period, then a kill.** The delegate has five minutes (`grace` on the call, `--grace` on `ynh stop`, or `YNH_STOP_GRACE` in seconds). If it has not ended by then, ynh kills its process group, as cancel always did. The deadline is held by the delegate's own supervisor process (`ynh delegate-run`, the one that started the run and lives as long as it), which checks it every half second and kills the group when it passes. It does not depend on the parent: the kill is made at the deadline even when the parent's MCP server has gone because the parent session ended inside the grace period. A status or result read, or the parent's MCP server timer, makes the same kill if it gets there first.

The supervisor makes one more check on the same half-second tick: if the folder the run works in no longer exists (a deleted worktree, say), nothing is left to run for, so it marks the run `canceled`, stops its process group and exits. No stop message or grace period is involved. The record's `error` then reads `canceled: the run's folder was removed`, which tells this ending apart from a `delegate_cancel`. A run already cancelled when its folder goes keeps what the cancel left: the `error` already on the record, else the signal that ended the run, if one did.

A stop is not a message over A2A: A2A has no channel into a run that is already going, so the `a2a task cancel` (or `tasks/cancel`) call is the trigger and the message travels on the delegation record, read by the delegate's hooks and `ask_parent` tool. The cancel request is held for the grace period, so the `a2a` CLI's own 30 second request timeout can end the call before the stop does; the stop goes on, and `a2a task get` shows its end.

The result says which way it ended. A delegate that ended itself is `completed` (or `failed`, if its exit was non-zero) with `ended: finished_on_request`, and its own hand-back is the `result`; one that was killed is `canceled` with `ended: killed_after_grace`. The delegation record keeps this as `stop_outcome`.

What is not covered: a stop is read at the delegate's next tool result or prompt, so a model that is in one long step does not see it until that step ends, and one that never does is killed at the deadline. The hooks' output reaches the model on Claude Code (checked live, [ynh #1226](https://github.com/eyelock/ynh/issues/1226)); on the other vendors ynh writes the hooks, in the form each documents where it has one for context, and it has not been checked live there ([L47](vendor-parity.md#l47-the-stop-hooks-are-shown-live-on-claude-code-only)), but `ask_parent` and the kill after the grace period do not depend on it. A task queued at a live session has no run of its own to message, so cancelling it is immediate.

## Limits on delegation

An A2A delegate is an ordinary new session: nothing in its own harness says who started it, and a
delegate's own `delegates_to` applies inside its own session. So a loop in `delegates_to` (A
delegates to B, which delegates back to A) is not ended by anything in the harnesses. The
[flattening](harnesses.md#cycles-and-shared-delegates) of the agent list is for `native` delegates
and for `ynh doctor`; it is not a runtime guard. ynh guards the runtime itself
([ynh #892](https://github.com/eyelock/ynh/issues/892)), where every delegation starts, so the same
rule holds whichever vendor the parent runs on.

- **Ancestry.** Each delegate session carries the chain of harness ids above it, root first, in
  `YNH_DELEGATION_CHAIN` and in its delegation record (`chain`). A delegation that would return to a
  harness already in the chain, or start a harness delegating to itself, is refused at once.
- **Depth.** A delegation is refused when it would put the delegate more than 4 levels below the
  harness that was run (the root's own delegate is level 1). Set `YNH_DELEGATION_MAX_DEPTH` to a
  whole number above 0 to change it.
- **Live sessions.** A delegation is refused while 16 sessions are live under the same `YNH_HOME`,
  which bounds a chain that is wide rather than deep. The count is the live local session records, which are
  the sessions `ynh ps` lists except the delegates only an A2A endpoint knows (source `endpoint`, idle or live), which have
  no record and are not counted, while a record `ynh ps` reads as unreachable still is, whatever its launch mode (an interactive or one-shot `ynh run` counts, not only delegates), or the
  delegations started and not yet final when there are more of those. Set `YNH_DELEGATION_MAX_LIVE`
  to a whole number above 0 to change it. A session whose process is gone is settled first and does
  not count. The refusal says how many of the counted sessions are orphaned, and its Fix line names `ynh ps`, `ynh reap` and `ynh stop`
  ([Stopping sessions](presence.md#stopping-sessions)). The cap limits delegations only: a delegation past it
  is refused with a Fix line, and a plain `ynh run` is never refused. The cap counts every live session,
  interactive ones included, but only a delegation past it is refused.

A refusal is the delegate tool's result to the parent (the failed task over A2A, so the parent's
model reads it and can change course), never a crash, and no session or record is started. It names
the chain and ends in a Fix line:

```
delegation refused: this is a loop. local/loopa -> local/loopb -> local/loopa returns to local/loopa, which is already in the chain.
  Fix: remove the delegates_to entry that closes the loop, or do this work in local/loopb itself instead of delegating it back
```

The limits are set in the environment of the `ynh run` of the harness that is run (a delegate
session inherits it), and a value that is not a whole number above 0 is refused with a Fix line.
They count `a2a` delegations, started through ynh. A `native` delegate is a subagent inside the
parent's session, and the vendor's own limits apply to it.

## Outliving the parent

A delegate session must survive its parent going away (a restart, a handoff or a crash) and coming back.
So the delegate runs **detached**, in its own process group, and every delegation has a **record on
disk** under `$YNH_HOME/delegations/`, keyed by the parent harness and its working folder. The server
keeps no state, so a returning parent's new server answers for old handles from the record, and the
record says what happened while the parent was away. If the session process is killed outright, the
next status or cancel notices and marks the delegation `failed`. When ynh cannot verify that a process is
the recorded one, it signals nothing, because an id that merely exists may belong to something unrelated.
The record's contents, and how liveness is decided, are in the
[reference](delegates-reference.md#the-delegation-record).

**A returning parent takes its delegates back.** The delegate's `owner_session` is the session that started
it, so once that session ends `ynh ps` lists the delegate as `orphaned` and `ynh reap` would stop it. When a
new session of the same parent in the same folder calls `delegate_list`, it becomes the owner of each
unfinished delegation whose owner is gone: `ynh ps` shows the delegate live under it, `ynh stop --owner`
reaches it, `ynh reap` leaves it, and it gets the [notices](#notices-to-the-owning-session) from then on. A
delegation whose owner is still live is never taken over. Only `delegate_list` does this, so a delegate stays
`orphaned` until the new parent has listed
([ynh #1541](https://github.com/eyelock/ynh/issues/1541)).

## Native subagents

With `transport: native`, ynh assembles the delegate as a subagent definition in the parent's run dir,
and the parent's vendor runs it inside the parent's session. No endpoint is opened and no installed
harness is matched.

> **Watch out.** A `native` delegate carries only part of its harness: its instructions on every vendor, its
> MCP servers only on Claude Code, and its hooks and workspace folders on none
> ([known limit: delegates carry only part of a harness](vendor-parity.md#l12-delegates-carry-only-part-of-a-harness)).
> That is the price of choosing native.

`ynd export` exports native delegates and leaves `a2a` ones out with one warning,
since they need ynh at runtime.

## Why a run dir is a snapshot

Several live sessions of one harness are the normal case once delegates are sessions: two reviews by the
same delegate, say. A later `ynh run` must not empty and rebuild the run dir under a live session
([ynh #765](https://github.com/eyelock/ynh/issues/765)). So a run dir is a content-addressed snapshot
behind a stable link: each run assembles into a staging folder, reuses an identical snapshot (after checking no vendor has written into it) or adds a
new one, swaps the link atomically, and launches the vendor on the snapshot's real path, so the session
reads its own snapshot to the end. The next run deletes a snapshot that nobody holds and no vendor's pin (the link behind its `--install` symlinks) points at. The steps and the
Codex and Cursor limit are in the [reference](delegates-reference.md#run-dir-snapshots).

## Upgrading from v0.17.0

v0.17.0 turned every delegate into a vendor subagent. From v0.18.0 the default is `a2a`, and `native` is
the old behaviour, chosen with `"transport": "native"` on an entry or as the harness default.

- A parent accepted before v0.18.0 that has delegates reads `changed` once: review it with
  `ynh trust show <id>` and run `ynh trust accept <id>`.
- Each `a2a` delegate must be installed and trusted, or the parent's run is refused; `ynh install <source>`
  then `ynh trust accept <id>`.
- `ynh info` shows each delegate's transport and where it came from.

## Status and evidence

> **Known issue.** Not built: remote delegates, and continuing a delegate's session after it completes. Not shown
> live: see [A2A delegates, not shown live](vendor-parity.md#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live)
> and [who answers a delegate's question](vendor-parity.md#l39-a-parent-s-model-answers-a-delegate-s-question-not-a-person)
> on the parity page, which hold the evidence runs.

* **Why**
  * [Harness Engineering](/harness-engineering.md)
  * [The Factory Pattern](/factory-pattern.md)
