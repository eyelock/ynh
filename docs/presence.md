# Session presence

Reference for the record `ynh run` keeps for every session it launches, and for `ynh ps`, which lists them ([ynh #894](https://github.com/eyelock/ynh/issues/894)). Built for v0.18.0.

## What it is

Each `ynh run` writes one record while its session lives. `ynh ps` reads the records and checks each against the live process table, so the listing says which sessions are running, on every OS and for every vendor (claude, codex, copilot, cursor, opencode). Read presence through `ynh ps` or its MCP tool, never by opening the files: the layout is not a contract.

## `ynh ps`

```
ynh ps [--all] [--owner <session>] [--format text|json | --json] [<session>]
```

| Flag | Meaning |
|---|---|
| `--all` | Include ended and dead sessions (history). Without it, only live, orphaned, unreachable and idle sessions are listed. |
| `--owner <session>` | List only the sessions that session started: its delegates (a record's `owner_session`), the recorded ones are what `ynh stop --owner` stops. It also lists delegates known only from an A2A endpoint (`source` `endpoint`, idle or busy): they have no record, so `ynh stop --owner` does not stop them. The session is named by its `session_id` or `address`; one `ynh` does not know is an error (in the standard error envelope under `--format json`); a known session that started none gives an empty list (`{"sessions": []}`, or `<address> owns no live session.` in text, or `<address> owns no session.` with `--all`). Combines with `--all`. |
| `<session>` | List only that session, by `session_id` or `address` (`ynh:<id>`), whatever its status (a finished one too, so no `--all`). An unknown session is an error, in the envelope under `--format json`. It takes no `--all` or `--owner`. |
| `--format text\|json` | Output format, text by default. |
| `--json` | Same as `--format json`. |

JSON output is `{"sessions": [...]}`, oldest first; an empty listing is `{"sessions": []}`. Each session has the fields of the record below plus `status`. `--owner` and `<session>` only choose which rows are listed; the rows and the schema are unchanged.

The text listing has a `BEAD` and a `PARENT` column. `parent` is the address of the session that woke this one (a delegate's `owner_session`), and `bead` the bead a delegate session was started for (the `bead` argument of the delegate call, see [Delegate sessions](delegate-sessions.md#naming-the-bead-a-task-is-for)); each is `-` in the table and absent in JSON where there is none. A live interactive session that took a queued task shows that task's bead.

A session whose delegates have asked it a question nobody has answered also has `open_questions` in JSON (the delegate, its handle, the question, `asked_at` and `waiting_seconds`), and the text listing prints one line under the table for each: `ynh:<id>: reviewer asks (waiting 3m0s): which branch?`. The question belongs to the session the delegation record names as its owner (recorded at start); only a record made before that was recorded falls back to the newest live, non-delegate session of the parent harness in the folder the delegation ran in. See [Questions from a delegate](delegate-sessions.md#questions-from-a-delegate).

### A2A endpoints, the second source

A session that opens A2A delegate endpoints records their card addresses (`endpoints` in its record; never the token). `ynh ps` asks each endpoint of a live session for its agent card, all at once, giving up on any one after 500 ms, so a dead endpoint costs a listing half a second at most. The answer is merged with the local records:

- An endpoint that answers, for a delegate with no local record, lists as a delegate of its own: `status` is `idle` while no task of it is running (`live` while one is), `source` is `endpoint`, `address` is `a2a:<card URL>`, `owner_session` is the session that opened it, and it has no start time (`-` in the table).
- A local delegate record whose endpoint does not answer reads as `unreachable`.
- A local delegate record whose endpoint answers is listed as before, with `endpoint` set.

### Status

| `status` | Meaning |
|---|---|
| `live` | The wrapper process is running. |
| `orphaned` | A delegate that is running while the session that owns it (`owner_session`) is not. A new session of the same parent in the same folder takes it over when it calls `delegate_list` ([Outliving the parent](delegate-sessions.md#outliving-the-parent)). |
| `idle` | A delegate known only from its A2A endpoint, which answers, while no task of it is running. It has no local record, so it has no process to check. |
| `unreachable` | A delegate whose record says it runs, but whose A2A endpoint (opened by the session that started it) no longer answers. It does not read as alive. |
| `dead` | The wrapper process is gone and the record has no clean-exit marker: a crash or a kill. |
| `ended` | The session exited cleanly (`ended` is true). |

## The record

| Field | Meaning |
|---|---|
| `session_id` | ynh's own id for the session, a random UUID. Not the vendor's session id. |
| `telemetry_session_id` | The launch's `ynh.session.id`, the id ynr records for it ([Telemetry](telemetry.md)), so a client can join what `ynh ps` shows to what ynr recorded. Omitted when the launch writes no telemetry record when it starts (no destination, or `OTEL_SDK_DISABLED=true`). |
| `harness` | The harness's run name. |
| `vendor` | `claude`, `codex`, `copilot`, `cursor` or `opencode`. |
| `vendor_pid` | The vendor CLI's process id; absent until it has started. |
| `vendor_start` | The vendor's start as the OS reports it, like `start_time`; `ynh stop` signals the vendor only while the process at `vendor_pid` started then, and otherwise stops the session through its wrapper. |
| `wrapper_pid` | The `ynh run` process id. ynh stays the vendor's parent for the whole session. |
| `start_time` | The wrapper's start as the OS reports it (see below). Opaque: compare, do not interpret. |
| `started_at` | Wall-clock start, for people. |
| `cwd` | The folder the session was launched from. |
| `mode` | `interactive`, `one-shot` (a prompt and no interactive session) or `delegate` (a run started for a parent's `delegates_to`). |
| `bead` | For a delegate, the bead its task was sent for; omitted when the call named none. An interactive session that took a queued task shows that task's bead in `ynh ps` (not in its own record). |
| `log` | For a delegate, the file holding its output, which `ynh logs` prints; omitted for any other session. |
| `owner_session` | For a delegate, the session that owns it: the one that started it, or the one that [took it over](delegate-sessions.md#outliving-the-parent) after that one ended. The first owner is recorded when the delegation starts (the `YNH_SESSION_ID` of the run that asked for it), so two sessions of one harness in one folder are told apart. Only a delegation record made before the owner was recorded falls back to a guess: the newest live session of the parent harness in the same folder. Empty when it cannot be found. |
| `accepts_tasks` | True for an interactive session that can take a task a parent delegated to its harness: it was given the `ynh-inbox` MCP server and its allow rule, on Claude Code, Codex, Copilot CLI or OpenCode, the harness is installed (a run from a folder or an inline manifest has no installed id for a delegation to name), the harness does not set `mcp_manual_approval`, and, on Codex, the harness is accepted (Codex runs a harness's hooks only once it is, and the inbox hooks are how the session is told a task is waiting). False for everything else, so a delegation to such a harness starts a headless session ([Delegating to a live session](delegate-sessions.md#delegating-to-a-live-session)). |
| `no_tasks_reason` | Why an interactive session takes no task, when it does not: its vendor has not been shown to be told a task is waiting (Cursor), the harness sets `mcp_manual_approval`, the run is from a folder, or a Codex harness is not accepted. A task for its harness then goes headless and its result carries `route_reason`. Absent when the session takes tasks. |
| `address` | How the session is named: `ynh:<session_id>`. |
| `state` | `alive`, `busy`, `idle` or `unknown`. A session reports `alive`; `busy` and `idle` are reserved for vendors whose hooks can say so, and none do yet. |
| `last_beat` | When the wrapper last refreshed the record, every 15 seconds. |
| `ended` | True once the session exited cleanly. |

## How a dead session is told from a live one

A record is live only if the wrapper pid exists and its start time equals `start_time`. A pid that has been reused by another process started at a different time, so it does not read as alive. The start time comes from one function per OS:

| OS | Source |
|---|---|
| Linux | `starttime` in `/proc/<pid>/stat` |
| macOS | `sysctl kern.proc.pid`, with no `ps` process |
| the BSDs | `ps -o lstart=` |
| Windows | `GetProcessTimes` creation time, and the process must still be active |

`last_beat` is a courtesy for people; liveness never depends on it.

## MCP tool

A session whose harness has A2A delegates gets ynh's delegate MCP server (see [Delegate sessions](delegate-sessions.md)). It carries the tool `ynh_ps`, which returns the same listing as `ynh ps --json`, whose shape is published as [`ps.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/ps.schema.json) (`ynh schema ps`); its `all` argument is `--all`.

## Where the files are, and history

Records live in `$YNH_HOME/presence/<session_id>.json`, and move to `presence/ended/` when the session ends. Ended and dead records stay as history and are shown only by `--all`. They are not removed automatically yet, and the older `$YNH_HOME/sessions` files (which bind a `--session-name` to a vendor session) are a separate thing and are untouched.

A listing without `--all` does not open ended records, so they add nothing to its cost. For delegations, `$YNH_HOME/delegations-open/` names the records not yet final, and a listing reads those alone; the first listing builds it from every record. The records themselves stay where they are. A dead presence record stays where it is and is checked on each listing until `ynh reap --history` removes it.

Upgrading: a record an earlier ynh ended is moved by the first listing that meets it. An earlier ynh does not look in `presence/ended/`, so its `ps --all` and `reap --history` miss the records there.

The delegation index has a limit too. Once it is built, a record that an earlier ynh writes (such as one it queues to a live session, from a long-running older server, or after a downgrade and upgrade again) is not in it until this ynh writes that record. Until then `ynh ps`, the live-session limit and `ynh stop` do not see that delegation.

## When a session of the harness is already live

`ynh run` looks for a live session of the same harness before it assembles anything ([ynh #896](https://github.com/eyelock/ynh/issues/896)), in the same `YNH_HOME`, whatever folder it is in. What it does is the harness's choice, with a flag to override it for one run:

| `on_live` in `plugin.json`, or `--on-live` | A live session exists |
|---|---|
| unset (default) | Warns on stderr, naming the live session's `address`, and starts the run. Parallel sessions stay normal. |
| `refuse` | Refuses, naming the address and a Fix line. Nothing is assembled or started. |
| `allow` | Starts the run with no warning. |

`ynh run --on-live=refuse|allow` (or `--on-live refuse`) wins over the harness's `on_live`: `--on-live=allow` starts a run that the harness would refuse. A harness that is only dead (a crashed wrapper) or ended is not live, so it never blocks a new run. A Wheelhouse sets `on_live: "refuse"` on every seat without ynh knowing what a seat is. The check is skipped for the run of a delegate (a parent started it for this harness on purpose) and for `--install` and `--clean`. See [`on_live`](harnesses.md#on-live-optional).

## Stopping sessions

```
ynh stop [--grace <seconds>] <session>
ynh stop [--grace <seconds>] --owner <session>
ynh reap [--history] [--dry-run]
```

A session is named by its `session_id` or its `address` (`ynh:<id>`), as `ynh ps` shows them. [ynh #895](https://github.com/eyelock/ynh/issues/895).

- `ynh stop <session>` stops one live session. A delegate's session is stopped in the two steps of [Stopping a delegate](delegate-sessions.md#stopping-a-delegate): it is told to finish its step and hand back, and killed only if it has not ended when the grace period (`--grace`, default five minutes, or `YNH_STOP_GRACE`) is over; the line printed says `finished on request` or `killed after the grace period`. Any other session (an interactive one, a one-shot run) has no channel for a message, so the rest of this item applies as it always did. The record is checked against the process table first, so a pid that now belongs to another process is never signalled. ynh asks the vendor process to terminate (the wrapper, its parent, then ends the record cleanly), but only while the process at the recorded pid still started when the record says; otherwise it signals the wrapper, whose identity was just checked, and kills it if it has not gone within five seconds. A session that is not live is refused, with a Fix line.
- `ynh stop --owner <session>` stops every live session that session started: its delegates (a record's `owner_session`). `ynh ps --owner <session>` lists them first, and also any endpoint-only delegates (`source` `endpoint`), which have no record and are not stopped.
- `ynh reap` stops every `orphaned` session: a delegate keeps running when its owner exits, `ynh ps` lists it as orphaned, and reap clears it. Reap stops the whole process group the delegate's `ynh run` leads (SIGTERM, then SIGKILL to what is left after five seconds), so a background child of the vendor in that group cannot keep the run alive; on Windows, and for a run that leads no group of its own, it stops the session as `ynh stop` stops one that is not a delegate's. `--history` also deletes the records of ended and dead sessions, which `ynh ps --all` otherwise keeps; `--dry-run` says what would be done and does nothing. A live session is never removed.

## Reading a delegate's output

```
ynh logs <address> [--follow]
```

`ynh logs` prints what a running delegate session has written to its output log (the log its delegation record names), and `--follow` (or `-f`) keeps printing until the session ends. `<address>` is `ynh:<id>` or the id, as `ynh ps` shows it. An address ynh does not know, a session that is not a delegate (it has no log), and a session that has finished are each refused with a Fix line; a finished delegate's output stays in its log file, which the Fix line names.

## Not covered

Reuse of a live delegate by name is not built ([ynh #895](https://github.com/eyelock/ynh/issues/895)). Presence is per machine and per `YNH_HOME`.
