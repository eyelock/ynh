# Manage a Running Delegation

Your parent harness has handed work to an `a2a` delegate (the default transport), and you want to see how it is
doing, answer its question or stop it. These steps do each, from the parent's session or from a terminal.

A `native` delegate has no session of its own, so none of this applies to it: you see and stop it in the vendor's
own session.

## Before you start

The parent can call its delegate tools. If it runs headless at a [permission level](../permission-levels.md) below `all`,
[allow it first](allow-a-headless-parent.md). If the parent has ended since, start it again as [Find a delegation after a restart](find-a-delegation-after-a-restart.md)
says, then come back.

## List what is running

From the parent's session, ask for it in words:

```
List your delegations and their states.
```

The parent calls `delegate_list`, which returns every unfinished delegation of this harness in this folder and,
from v0.20.0, the 20 that finished most recently
([older ones](find-a-delegation-after-a-restart.md#steps)). Each has a handle: `dlg-` and 16 hex digits.

From a terminal, list every ynh session on the machine:

```bash
ynh ps
```

A running delegate has `delegate` under `MODE`, and its parent's address under `PARENT`. `orphaned` under `STATUS`
means that the session that owns it has ended; the delegate itself is still working. A new session of the parent in
the same folder takes it over when it
[lists its delegations](find-a-delegation-after-a-restart.md#steps). To read what it has written so far, take its address from the first column:

```bash
ynh logs ynh:<id>
```

## Answer a question

A delegate that has asked something is in the state `input-required`, and waits. Give the parent the answer:

```
The asker delegate is waiting on a question. Show me the question, then answer it: PINEAPPLE.
```

The parent reads the question with `delegate_status` and answers with `delegate_reply` on the same handle. The
delegate then carries on. In an interactive parent you do not have to look for the question: ynh
[puts a notice in the session](../delegate-sessions.md#notices-to-the-owning-session).

> **Watch out.** A parent may answer from its own judgement and not ask you
> ([known limit](../vendor-parity.md#l39-a-parent-s-model-answers-a-delegate-s-question-not-a-person)). To decide
> yourself, say so in the parent's instructions or prompt: "Show me every question from a delegate and wait for my
> answer."

## Stop one

From the parent's session:

```
Cancel the slow delegate's task. Give it 60 seconds to finish.
```

The parent calls `delegate_cancel` with `grace` 60. From a terminal, use the address `ynh ps` shows:

```bash
ynh stop --grace 60 ynh:<id>
```

```
Stopped ynh:<id> (local--slow, delegate): finished on request
```

Either way the delegate is told to finish its step and hand back. It is killed only when the grace period ends first;
without a `grace`, that is five minutes. [Stopping a delegate](../delegate-sessions.md#stopping-a-delegate) says how.

> **Watch out.** A delegate that stops when asked ends as `completed`, not `canceled`, with `ended` set to
> `finished_on_request`. Read its result to see how much of the work it did. One that is killed ends as `canceled`,
> with `ended` set to `killed_after_grace`, and hands back no result.

> **Danger.** `ynh reap` stops **every** orphaned delegate in your ynh home, and gives none of them a grace period. A
> delegate is orphaned from the moment the session that owns it ends, until a new session of the parent lists its
> delegations. Run `ynh reap --dry-run` first: it names what would be stopped.

## When a delegation fails

Ask the parent for the delegation's result. `delegate_result` returns the error, the exit code and the end of the log.

If `reason` is `usage_limit`, the vendor refused the run because the account has used up its allowance. Every new
delegate on that account fails the same way until the limit lifts, so wait until `resets_at`, when the vendor gave
one. ynh does not retry. Which vendors ynh can tell this for is in
[A delegate stopped on a usage limit](../delegates-reference.md#a-delegate-stopped-on-a-usage-limit-v0-19-0).

If the error starts `asked for --permission-mode`, ynh stopped the session because Claude Code did not open in the mode
ynh chose ([The mode a session opened in](../permission-levels.md#the-mode-a-session-opened-in)). Look at the
delegate's work before you send the task again: before v0.19.0 this error could also appear for a delegate that had
finished its work ([ynh #1140](https://github.com/eyelock/ynh/issues/1140)).

## If the parent uses the a2a CLI

The same three tasks are `a2a task get`, `a2a send --task-id` and `a2a task cancel`:
[Reach delegates with the a2a CLI](reach-delegates-with-the-a2a-cli.md).

## Checked against

ynh `develop` [aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c), 2026-12-31, macOS, with Claude Code as the
parent and the delegate, both headless. Run live: listing and answering from a new parent session, a cancel with a
60-second grace, `ynh ps`, `ynh logs`, `ynh stop --grace 60`, and `ynh reap` with and without `--dry-run` while a new
parent was running. Run on 2027-01-01 on `develop` [b3c1afc8](https://github.com/eyelock/ynh/commit/b3c1afc8): `ynh stop --grace 5` and a cancel with a 5-second grace on a
delegate in one long step, which killed it; and a Codex parent (codex-cli 0.180.0) that started a Codex delegate and
collected its result. The usage limit was run with a stand-in `codex` that printed Codex's message: the parent was given
`usage_limit` and `resets_at`. Not run: a real usage limit, which cannot be caused on demand; the notice in an
interactive parent; and any other vendor. OpenCode was left out for the reason in
[Add a delegate](add-a-delegate.md#checked-against). The limit on finished delegations in
`delegate_list` came after that run: it is checked by the tests in `internal/delegatemcp`, not by a live parent.
