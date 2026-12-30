# Telemetry

The normative contract for everything here is [Spec 8: Telemetry](spec/telemetry.md); this page is the guide.

`ynh agent run` emits OpenTelemetry: one span per run with a child span for
each sensor check, and an event when the run starts and when it ends. A factory
can then follow a run from the step that started it, through the run, into the
vendor CLI and the sensors.

`ynh run` writes a record of its own too, for every launch and every vendor:
a `ynh.session` span with a started and a finished event ([What a launch
emits](#what-a-launch-emits)). It carries no tokens, cost, paths or content;
a vendor's own telemetry is a separate matter ([Vendor telemetry through the
relay](#vendor-telemetry-through-the-relay), `ynh agent run`, and `ynh run` for Claude Code, Codex, Copilot CLI and OpenCode).
The other commands that launch a vendor CLI emit nothing.

ynh stays the parent process while the vendor CLI runs as its child, on every
vendor, and exits with the child's exit code ([Supervision](vendors.md#supervision)).

Telemetry is off unless something gives it a destination, and it never changes
a run: the result, the output and the exit code are the same with it and
without it.

## Where it goes

ynh chooses when the run starts, in this order:

1. **`OTEL_EXPORTER_OTLP_*`.** An OTLP endpoint (`OTEL_EXPORTER_OTLP_ENDPOINT`
   or a per-signal one), or a setting ynh cannot honour (below), means the
   operator chose, and that choice wins. ynh posts its spans and logs to the
   endpoint over OTLP/HTTP, with JSON or protobuf bodies as
   `OTEL_EXPORTER_OTLP_PROTOCOL` asks, in the same batches, with the same
   resource and the same 2-second bound on every flush as the spool, and writes
   nothing to the spool. Settings that name no endpoint, such as a lone
   `OTEL_EXPORTER_OTLP_TIMEOUT`, ask for nothing, and the order goes on.
   The endpoints ynh itself set to point a vendor at a
   [relay](#vendor-telemetry-through-the-relay) are not the operator's. `ynh run`
   sets them in its own environment, and that same process starts the sessions
   of its A2A delegates, so a delegate's `ynh run` inherits them, whether or not
   the vendor passes them on to the processes it starts. ynh sets
   `YNH_TELEMETRY_RELAY_WIRED` to the relay beside them, and a ynh process that
   inherits both reads each endpoint that still points there as unset, so it
   records where a launch from your own shell would. An endpoint you set to
   anything else is still yours.
2. **The spool.** `YNR_SPOOL` names a spool folder, or the laptop default
   `$XDG_STATE_HOME/ynr/spool/local` exists (`~/.local/state/ynr/spool/local`
   when `XDG_STATE_HOME` is unset). ynh writes OTLP JSON lines into it.
3. **Nothing.** With neither, ynh uses OpenTelemetry's no-op providers: nothing
   is written, nothing is printed, and the vendor CLI's environment is exactly
   what it was before telemetry existed, except that `ynh run` removes an
   [enclosing run's per-launch relay](#under-an-enclosing-relay) settings and an
   inherited [`YNR_RESOURCE_ATTRIBUTES`](#the-session-resource-variable).

### Turning telemetry off

`OTEL_SDK_DISABLED=true`, the OpenTelemetry standard switch, turns ynh's
telemetry off whatever else is set, a spool included. ynh then writes no
record, starts no relay (a standing relay endpoint included, so the vendor is
not pointed at one) and leaves the vendor's environment exactly as it found it,
except that it removes an inherited
[`YNR_RESOURCE_ATTRIBUTES`](#the-session-resource-variable).
It does not look for the spool either. Any other value, or none, leaves the
order above as it was.

A run that found nothing looks again for the spool folder once a minute, in
the background, as a long-lived process should (ynr ADR-004): an agent run can
last an hour, and a `ynr serve` started after it should still receive it. When
the folder appears, ynh starts writing, and records the run from its real start
time: the started event and the span carry the time the run began, not the time
the spool appeared. A worker already running keeps the environment it started
with; every process started after that gets the trace and the spool. An
operator's `OTEL_EXPORTER_OTLP_*` stops the search, since that choice is theirs.

### Exporting to an OTLP endpoint

ynh uses a small OTLP/HTTP exporter from ynr's `spoolexporter`, with JSON or
protobuf bodies as `OTEL_EXPORTER_OTLP_PROTOCOL` asks, not the standard
OpenTelemetry exporters, which would bring in gRPC and about sixty-five more
modules. The protobuf bodies come from a small encoder inside `spoolexporter`. It reads these variables:

| Variable | Used |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | the base URL; `/v1/traces` and `/v1/logs` are appended |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` | each signal's full URL, as given |
| `OTEL_EXPORTER_OTLP_HEADERS` and the per-signal `_HEADERS` | sent with each request; the per-signal list wins by name |
| `OTEL_EXPORTER_OTLP_TIMEOUT` and the per-signal `_TIMEOUT` | milliseconds, but each export is bounded by at least 2 seconds regardless |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/json` (or unset) or `http/protobuf`; another protocol (`grpc`) sends the run to the spool, see below |

`OTEL_EXPORTER_OTLP_PROTOCOL` (or a per-signal one) set to `http/protobuf` sends protobuf
bodies (`application/x-protobuf`) that a standard OTLP/HTTP receiver accepts; `http/json`
or unset sends JSON. The ynr how-to for Claude Code exports `http/protobuf`, and ynh's own
relay sets it in the environment of the worker it starts, so this is a common setting.

`grpc`, or any other value, is not spoken. ynh does not drop the run for it: it prints one note
on stderr naming the setting (never a header value) and writes the run to the spool, `YNR_SPOOL`
or the standing spool, as if the endpoint had not been set. With no spool, the note says so,
`nothing was recorded for this run`, and nothing is written. Nothing is sent to the endpoint
either way. To export to the endpoint, set the protocol to `http/json` or `http/protobuf`.

These other settings are not supported. When one is set, ynh prints one note on stderr naming
the setting, never a header value, and writes nothing for the run: not to the endpoint, and not
to the spool.

- `OTEL_EXPORTER_OTLP_CERTIFICATE`, `_CLIENT_CERTIFICATE` and `_CLIENT_KEY`
  (and the per-signal forms): custom certificates.
- `OTEL_EXPORTER_OTLP_COMPRESSION` (and the per-signal forms), other than `none`.

An export that fails or times out is counted and dropped, never retried, and
never reaches the run.

ynh never creates the laptop default folder, and never starts anything because
it found [ynr](https://github.com/eyelock/ynr). It creates a folder named by
`YNR_SPOOL` if it is missing, since whoever set the variable asked for it.

To turn recording on, create the laptop default once: run `ynr init`, or, where
ynr is not installed:

```bash
mkdir -p -m 700 "${XDG_STATE_HOME:-$HOME/.local/state}/ynr/spool/local"
```

Keep the mode: without it, other accounts on the machine could read the folder.
No `ynr serve` is needed: ynh keeps its own files within
[a limit](#the-folder-limit).

## The spool

A spool folder holds OpenTelemetry's JSON-lines format: each line is one OTLP
export request (`resourceSpans` or `resourceLogs`) in the OTLP/JSON encoding.
Each ynh process writes its own files, so parallel runs never share one:

```text
ynh-<instance id>-000001.open.jsonl   being written
ynh-<instance id>-000001.jsonl        closed
```

- Records are written in batches at least every second, and the started event
  at once.
- A file is closed and renamed at 8 MB, and when the run ends.
- One run's files are capped at 64 MB. Past the cap, records are dropped and
  counted. In a folder ynh trims (below), the run first removes its own oldest
  closed file, counted as the folder limit's removals are, and drops records
  only when it has none left to remove.
- The file is flushed to disk when the run starts and when it ends. Each flush
  is abandoned after 2 seconds, so a slow network filesystem never holds up a
  run or its exit. One abandoned flush abandons every later one, so a stuck
  destination costs a run 2 seconds in all. The price: a run whose first flush
  is slow loses the span and finished event it would have flushed on exit,
  although the batchers keep sending in between.
- Every telemetry error is swallowed and counted. None reaches stderr, the run
  result or the exit code.

A run killed with `kill -9` leaves its started event and every batch already
written; a started event with no finished event and no span is how a crash
shows up.

The writer is ynr's spool exporter, the Go module
`github.com/eyelock/ynr/spoolexporter`, which every tool that writes to the
spool shares. Besides the rules above, it drops an export request over 4 MB
rather than write a line the reader would skip, and never follows a link
planted where it creates a file.

### The folder limit

In a spool folder named `local` or `factory`, and not inside `runs` or
`services`, ynh keeps its own files (`ynh-*`) within **256 MiB and 50,000
files**, with or without a `ynr serve`. Over either, it removes its oldest files
until it is back under nine tenths of both. No other folder is trimmed, and no
other tool's files are touched.

- A pass runs after ynh writes a record or closes a spool file, at most once an
  hour for the folder, or sooner while a pass that removed files is still
  catching up.
- It removes closed files, and open ones not written to for 7 days, which a
  killed run left behind. Younger open files count towards the limit but stay,
  so many killed runs can pass it for a while.
- So can up to an hour's writing. A pass is also bounded in time, so on a slow
  disk it may take several to get back under, and the byte limit may not hold.
- Every removal is counted in `.ynh.trim` in the folder, which `ynr doctor` and
  `ynr query` (0.7.0 or later) read to say how far back the spool reaches. A
  removed record may be one `ynr serve` had already shipped.
- The run whose pass finds files to remove pays for it, usually with under half
  a second.

## Joining a trace

A run joins the trace in `TRACEPARENT` and `TRACESTATE` (W3C trace context), so
under a factory step it is the step's child. Run by hand, it starts its own
trace.

When telemetry is on, every process the run starts gets the run's trace and
its spool folder:

| Process | Gets |
|---|---|
| the vendor CLI (the worker) | `TRACEPARENT` (and `TRACESTATE`, if any) naming the run's span, and `YNR_SPOOL` |
| the vendor CLI, with the [relay](#vendor-telemetry-through-the-relay) on | also its telemetry settings, pointing at the relay |
| each `ynh check` between turns and the one that runs the convergence verifiers, and every sensor command they run | `TRACEPARENT` naming a `ynh.check` span, a child of the run, and `YNR_SPOOL` |

`YNR_SPOOL` is the folder ynh resolved, absolute, including the laptop default,
so whatever those processes start that follows the same contract, such as an MCP
server the vendor launches, writes beside the run.

These variables are ynh's own, like `YNH_AGENT_SESSION`: the worker still
receives none of the operator's environment beyond `env_passthrough`. They come
after `env_passthrough`, so a harness that passes the caller's `TRACEPARENT`
through still gets the run as the parent. Hooks run inside the vendor CLI and
inherit its environment. The local `git` commands the run uses (to find the base
commit, the changed files, and for `--auto-commit`) get nothing added: they make
no network calls and emit nothing.

When telemetry is off, the worker gets no trace context and no `YNR_SPOOL`, and
`ynh check` inherits ynh's environment exactly as it
always have, with nothing added or removed.

## What a run emits

| Name | Kind | When |
|---|---|---|
| `ynh.run.started` | event (log record) | the run begins, before any worker starts |
| `ynh.run` | span | the run, from start to end |
| `ynh.check` | span, child of `ynh.run` | each `ynh check` between turns, and each one that runs the convergence verifiers |
| `ynh.run.turn.ended` | event (log record) | each worker turn ends, before the gate runs |
| `ynh.sensor.checked` | event (log record) | the gate's verdict on one sensor, after each turn |
| `ynh.budget.spent` | event (log record) | a budget (the turn cap, the token budget or the wall clock) is spent and ends the run |
| `ynh.item.claimed`, `ynh.item.released`, `ynh.item.closed` | event (log record) | declared in the registry for a seat that takes, gives up or finishes a work item; ynh itself does not emit them, any tool that holds the run's `ynh.session.id` may. Each carries `ynh.item.key`, `ynh.session.id` and `ynh.harness.name`, and `user.name` when known. ynr reads them |
| `ynh.run.finished` | event (log record) | the run ends |

A run refused before any worker starts still emits `ynh.run.started`, the
`ynh.run` span and `ynh.run.finished`, with the outcome `refused`. An argument error is not a run and emits nothing.

Every record carries the resource `service.name=ynh`, `service.version`, and
`service.instance.id`, a random id per process. `OTEL_RESOURCE_ATTRIBUTES` adds
to the resource, for example `deployment.environment.name`, but cannot replace
those three: they say which registry describes the records. An inherited
[`YNR_RESOURCE_ATTRIBUTES`](#the-session-resource-variable) adds to it too.

Each [run label](#run-labels) is a resource attribute too, `ynh.label.<key>`,
on every record.

### Metrics

Three counters, written to the same destination as the spans and events. Each
has only enum attributes, so each has a fixed number of series.

| Metric | Unit | Attributes | Counts |
|---|---|---|---|
| `ynh.run.turn.count` | `{turn}` | none | worker turns, as each ends |
| `ynh.sensor.verdict.count` | `{verdict}` | `ynh.sensor.verdict` | sensor verdicts, one per sensor that ran on each turn |
| `ynh.budget.spent.count` | `{budget}` | `ynh.run.bound_by` | budgets spent |

A sensor the gate skipped gives no verdict. A turn's events and counts are
written when it ends, so a run killed mid-turn shows the turns before it.

### Attributes

The started event and the span carry what the run was asked for. The span and
the finished event carry how it ended. An attribute is absent when there is
nothing to say: tokens and cost the backend did not report are absent, never
zero.

| Attribute | On | Meaning |
|---|---|---|
| `ynh.run.outcome` | span, finished | the outcome word for the exit code, below |
| `process.exit.code` | span, finished | the exit code, as in the run result |
| `ynh.run.bound_by` | span, finished | the cap that ended the run: `turns`, `tokens` or `wall_clock` |
| `ynh.run.turns` | span, finished | turns taken |
| `ynh.run.session_id` | span, finished | the run's session id, as in the run result |
| `ynh.run.vendor` | all | the backend: `claude`, `codex`, `cursor` or `opencode` |
| `gen_ai.request.model` | all | the model asked for with `--model` |
| `gen_ai.response.model` | span, finished | the model the backend reported running |
| `ynh.run.effort.requested` | all | the effort asked for |
| `ynh.run.effort` | span, finished | the effort the backend reported |
| `gen_ai.usage.input_tokens` | span, finished | input tokens, including cache reads and writes |
| `gen_ai.usage.output_tokens` | span, finished | output tokens |
| `gen_ai.usage.cache_read.input_tokens` | span, finished | tokens read from the prompt cache |
| `gen_ai.usage.cache_creation.input_tokens` | span, finished | tokens written to the prompt cache |
| `ynh.run.cost_usd` | span, finished | cost in US dollars, as the backend reported it; ynh never prices tokens |
| `ynh.harness.name` | all | the harness's canonical id |
| `ynh.harness.version` | span, finished | the harness's declared version |
| `ynh.harness.commit` | span, finished | the commit the harness was installed from |
| `ynh.run.focus` | all | the `--focus` given |
| `ynh.run.profile` | all | the `--profile` given |
| `ynh.run.resumed` | all | `true` for a `--resume` |
| `ynh.run.turn` | call spans, `ynh.run.turn.ended`, `ynh.sensor.checked`, `ynh.budget.spent` | the turn the record follows or ends |
| `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens` | also `ynh.run.turn.ended` | that turn's own tokens, absent when the backend reported none |
| `ynh.sensor.name` | `ynh.sensor.checked` | the sensor's name, as the harness declares it |
| `ynh.sensor.verdict` | `ynh.sensor.checked` | the status the gate gave the sensor: `pass`, `fail`, `known`, `reported` or `deferred` |
| `ynh.run.bound_by` | also `ynh.budget.spent` | the budget that was spent |
| `ynh.call.outcome` | call spans | the gate's verdict (`pass`, `blocked`), the sensor's status word, or `error` when the call could not run; an `error` call has an error status |

On a `--resume`, the harness, focus and profile are the ones the checkpoint
restores where the command line gave none, by the same rule the run itself
applies.

`gen_ai.usage.input_tokens` follows the semantic conventions and includes cached
tokens, so it is the run result's `input_tokens` plus `cache_read_tokens` and
`cache_creation_tokens`.

Outcomes, one per [exit code](agent.md#exit-codes): `converged`, `refused`,
`turn_cap`, `token_budget`, `wall_clock`, `stuck`, `tamper`,
`plan_iteration_cap`, `worker_error`, `resume_error`, `gate_error`,
`user_aborted`, `interrupted`. The span's status is ok for `converged` and an
error otherwise, described by the outcome word alone.

## What a launch emits

`ynh run` records each launch of a vendor CLI, whichever of the five vendors
runs (`claude`, `codex`, `cursor`, `copilot`, `opencode`) and whether or not
the vendor has telemetry of its own. It uses the same machinery as `ynh agent
run`: the [destination order](#where-it-goes), the [spool](#the-spool) writer,
the once-a-minute look for the spool, the resource and the [run
labels](#run-labels). `ynh.run` stays `ynh agent run`'s alone.

| Name | Kind | When |
|---|---|---|
| `ynh.session.started` | event (log record) | the launch begins, before the vendor CLI starts, written at once |
| `ynh.session` | span | the launch, from start to end |
| `ynh.session.finished` | event (log record) | the vendor CLI has ended |

A `ynh run` that is not a launch (`--install`, `--clean`) and an argument or
harness error before the vendor is known emit nothing. After that, a launch
ynh refuses still emits all three, with the outcome `refused`.

| Attribute | On | Meaning |
|---|---|---|
| `ynh.session.id` | all, and the launch's own resource | a new random id for each launch (32 hex digits). The launch's resource carries its own id, replacing one inherited from an enclosing launch (which is kept only as `ynh.session.parent_id`); an `ynh agent run` is not a launch, so its resource keeps the id it inherited, if any |
| `ynh.session.parent_id` | launches that inherit an id | the `ynh.session.id` the launch inherited in `OTEL_RESOURCE_ATTRIBUTES`, else `YNR_RESOURCE_ATTRIBUTES` (an enclosing ynh launch: a delegate's or a nested run's parent), on the span, `ynh.session.started` and `ynh.session.finished`; absent when none was inherited |
| `ynh.session.outcome` | span, finished | `exited` (the vendor exited 0), `failed` (it exited non-zero), `signalled` (a signal ended it) or `refused` (ynh did not start it) |
| `process.exit.code` | span, finished | the code `ynh run` exits with: the vendor's, `128+n` for a signal as a shell reports it, `1` for `refused` |
| `ynh.session.signal` | span, finished | the signal's name, such as `SIGTERM`, when `signalled` |
| `ynh.session.vendor` | all | the vendor CLI |
| `ynh.harness.name` | all | the harness's canonical id, absent for a harness given by path |
| `ynh.harness.version`, `ynh.harness.commit` | all | the declared version, and the commit it was installed from |
| `ynh.run.focus`, `ynh.run.profile` | all | the focus and profile given |
| `ynh.run.resumed` | all | `true` for a `--resume` |

The span is ok for `exited` and an error otherwise, described by the outcome
word alone. There are no tokens or cost, because an interactive vendor reports
none to ynh, and no paths or content (ADR-006): those come from the vendor's
own records.

When telemetry is on, every process `ynh run` starts, the vendor CLI and what
it launches, gets:

- `TRACEPARENT` (and `TRACESTATE`, if any) naming the `ynh.session` span. A
  launch under a factory step or another session joins the trace in the
  `TRACEPARENT` it was given. Whether a vendor honours it differs: Codex does,
  interactive Claude Code ignores it.
- `ynh.session.id` appended to `OTEL_RESOURCE_ATTRIBUTES`, percent-encoded,
  with an operator's value kept (an earlier `ynh.session.id`, from a session
  that launched this one, is replaced), so a vendor's own records name the
  launch they belong to.

- `YNR_RESOURCE_ATTRIBUTES`, [below](#the-session-resource-variable).

ynh sets these in its own environment before the launch, so they reach the
vendor on every vendor. `YNR_SPOOL` is not set. When there is no destination,
the vendor's environment is exactly what it was (except that an inherited
`YNR_RESOURCE_ATTRIBUTES` is removed and an
[enclosing run's per-launch relay](#under-an-enclosing-relay) settings are removed), an operator's `ynh.label.*` in
`OTEL_RESOURCE_ATTRIBUTES` included (it is removed only once telemetry has a
destination, [below](#where-they-go)). A spool that appears mid-launch does not
reach a vendor already running, as for `ynh agent run`; when it appears, ynh
removes the operator's `ynh.label.*` before it writes the first record.

### The session resource variable

Some vendors do not pass `OTEL_RESOURCE_ATTRIBUTES` to the processes they start,
so ynh also sets `YNR_RESOURCE_ATTRIBUTES`
([ynr ADR-006](https://github.com/eyelock/ynr/blob/develop/docs/adr/006-sibling-instrumentation-contract.md#the-session-resource-variable)):
this launch's `ynh.session.id` and its run labels, in the same format. It
replaces what was inherited, and with telemetry off ynh removes it. A nested
launch takes its `ynh.session.parent_id` from `OTEL_RESOURCE_ATTRIBUTES`, else
from this variable. `ynh agent run` passes it on unchanged.

Claude Code and Copilot CLI pass it on by themselves. For the MCP servers of a
session, ynh names it in Codex's `env_vars` and in the `env` of the Cursor
project's `mcp.json`; an exported plugin's files are left alone.

ynh's own records carry what the variable held when ynh started, for `ynh run`
and `ynh agent run` alike. `OTEL_RESOURCE_ATTRIBUTES` wins for a key both
carry, and ynh's own values (`service.*`, and a launch's `ynh.session.id`) win
over both. A pair ynh cannot parse is skipped. `ynh.label.*` is not taken from
it: the records carry the [labels](#run-labels) this run resolved.

## Run labels

A label is a short `key:value` id the user chooses for a run, such as
`wheelhouse:ynw`, so ynr can group runs and cost by Wheelhouse, project or
batch. It belongs to the run, not to a vendor: it holds for every vendor ynh
runs. The rules are ynr's, [ADR-006](https://github.com/eyelock/ynr/blob/develop/docs/adr/006-sibling-instrumentation-contract.md)
rule 10.

### Where they come from

Four sources, merged per key, later winning, in this order for a top-level launch:

1. `"labels": {"wheelhouse": "ynw"}` in `~/.ynh/config.json`
   (`$YNH_HOME/config.json`), for every run
2. `"labels"` in the **root** harness's manifest
   ([`plugin.json`](harnesses.md#labels-optional)). The labels of harnesses it
   includes or delegates to are ignored; this is not `keywords`
3. `YNH_LABELS`, comma-separated: `YNH_LABELS=wheelhouse:ynw,batch:7`
4. `--label key:value`, repeatable. `--label key:` removes `key`, whatever
   set it

A launch has a parent when it has `YNH_DELEGATION_RECORD` set, or inherited a
`ynh.session.id` in `OTEL_RESOURCE_ATTRIBUTES` or
[`YNR_RESOURCE_ATTRIBUTES`](#the-session-resource-variable). ynh sets the record on a
delegate, and a run started from inside a delegate's session inherits it. There sources 2 and 3 swap:
`config.json`, the inherited `YNH_LABELS`, the manifest, then `--label`. So a
delegate whose manifest sets `seat` reports its own seat, while keys its
manifest does not set, such as `wheelhouse`, still flow down. A `YNH_LABELS` you
set yourself for such a run is treated the same way; use `--label` to override
the manifest. A run started from inside a session that is not a delegate's has
no record to inherit, so only the id marks it. Claude Code drops `OTEL_*` from
the processes it starts but passes `YNR_RESOURCE_ATTRIBUTES` on, so the id still
reaches a run started there. When neither variable carries an id, as under a
top-level parent with telemetry off, the top-level order applies.

The flag is on `ynh run` and `ynh agent run`; `ynh run` does not pass it to the
vendor.

### What a label may be

ynh refuses the run, before anything starts and before anything reaches the
spool, if the merged set breaks any of these. It never exports a sanitised
version, and its message names the key, never the refused value.

- a key matches `^[a-z][a-z0-9_.-]{0,31}$`
- a value matches `^[A-Za-z0-9._/#-]{1,64}$`: no spaces, no `@`
- a value does not start with `/` or `~`, and does not contain your home folder
- at most 16 labels

Separately, the registry declares a cap of 100 distinct values for one key on
`ynh.label` (`ynr.cardinality: 100`). ynh does not enforce it: it does not count
distinct values across runs, and never refuses a run for it. The cap is declared
for ynr, and `ynr conformance` checks metric attributes against it only once a
ynh metric carries labels; none does yet. Keep a key to a few ids (a team, a
batch, a ticket queue), never one per run.

A label is never a person's name or email, a host name, a secret, or a run or
item id. ynh checks the shape, not the meaning: choosing ids that are none of
these is yours.

### Where they go

- **Telemetry:** `ynh.label.<key>=<value>` on ynh's resource, so on every
  record `ynh agent run` and `ynh run` write (the registry declares the
  template `ynh.label`). When telemetry has a destination, every `ynh.label.*`
  in `OTEL_RESOURCE_ATTRIBUTES` is removed from ynh's environment (with a note
  on stderr naming the keys), since only these were validated; the vendor and
  `ynh check` started after that never inherit one. When a spool appears only
  after the run began, the removal happens at that moment, before the first
  record is written. With no destination at all, nothing is removed and no
  note is printed: the environment is the operator's own.
- **Child processes:** ynh sets `YNH_LABELS` to the merged set in the
  environment of every process it starts: the vendor CLI (including past
  `env_passthrough`, which does not apply to it) and each `ynh check`. With no
  labels it sets nothing, and removes an inherited `YNH_LABELS`.
- **The vendor's own telemetry:** when `ynh run` points a vendor's telemetry at
  a relay (`--telemetry-relay`, `--telemetry-relay-endpoint` or their
  settings), ynh appends each label to the vendor's `OTEL_RESOURCE_ATTRIBUTES`
  as `ynh.label.<key>=<value>`, sorted by key and percent-encoded (`/` is
  `%2F`, `#` is `%23`), after what the operator and `ynh.session.id` already
  put there. An operator's own `ynh.label.*` there is replaced, since only
  validated labels go out. With no relay endpoint the variable is left exactly
  as it was.
- **`ynh ls` and `ynh info`** show a harness's own manifest labels, and
  `ynh ls --label key:value` (repeatable, every one must match) lists only
  harnesses that carry them.

## The registry

Every name above is declared in ynh's telemetry registry, an
[OpenTelemetry Weaver](https://github.com/open-telemetry/weaver) registry in
[`telemetry/registry/`](https://github.com/eyelock/ynh/tree/develop/telemetry/registry)
(ynr ADR-007): `manifest.yaml` names the tool and pins the upstream semantic
conventions, `attributes.yaml` defines ynh's own `ynh.*` attributes with their
types, enum members and examples, and `signals.yaml` lists each span and event
with the attributes it carries and their requirement levels, and each metric.

The registry is embedded in the binary, and `ynh telemetry registry` prints it:

```bash
ynh telemetry registry                 # the names, for a person
ynh telemetry registry --format json   # the registry, for ynr
```

The JSON is a bare object in the shape every tool of the family prints
(`ynf telemetry registry --format json` defined it): `tool` and `version`,
which `service.name` and `service.version` repeat on every record,
`semantic_conventions`, `attributes`, `standard_attributes`, `spans`, `events`
and `metrics`. ynr reads it to learn the names. The schema is
[`docs/schema/cli/telemetry-registry.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/telemetry-registry.schema.json).

The Go constants ynh emits with (`internal/telemetry/names_gen.go`) are
generated from the registry with `go generate ./internal/telemetry`, and a test
fails when they differ from it, or when code spells a registered name as a
string instead of using its constant. CI checks the registry itself with
Weaver's `registry check`.

The standard names follow semantic conventions 1.41.0, the last version whose
Go package carries the `gen_ai.*` names, which upstream still marks as in
development. The registry's attributes are at stability `development`: a name
may still change, and when one does, the registry says so.

## Vendor telemetry through the relay

Claude Code, Codex, Copilot CLI and OpenCode can report their own spans, metrics and events, but
only over the network. Claude Code, Codex and OpenCode are collected under `ynh agent run`, and all
four under `ynh run`. The telemetry relay setting lets a run collect them into its spool
too: ynh starts [`ynr relay`](https://github.com/eyelock/ynr), a small OTLP/HTTP
receiver on a random loopback port, points the vendor CLI at it, and stops it
when the run ends. The relay writes what it receives into the run's spool
folder. Under `ynh agent run` that is beside ynh's own records and in the same
trace; under `ynh run` ynh's own record is the `ynh.session` span, and whether
Copilot CLI's spans join its trace has not been checked (see below). Claude Code under
`ynh run` is sent `TRACEPARENT` naming the `ynh.session` span, so its spans can join that
trace; this has not been checked against a live Claude Code.

### Turning it on

The setting is off by default. The first of these that says anything decides:

1. `--telemetry-relay` on `ynh agent run` or `ynh run` turns it on for that run.
2. `YNH_TELEMETRY_RELAY`: `1`, `true`, `yes` or `on` turn it on; `0`, `false`,
   `no` or `off` turn it off, including when the configuration turns it on.
   Any other value is a note on stderr, and off. A factory lane turns the
   relay on for its runs by setting this variable.
3. `"telemetry_relay": true` in `~/.ynh/config.json` (`$YNH_HOME/config.json`)
   turns it on for every run. An unreadable `config.json` leaves it off.

With the setting on, ynh starts the relay only when all of these hold, just
before the worker starts:

- the backend is `claude`, `codex` or `opencode` under `ynh agent run`, or one of those or `copilot`
  under `ynh run` (see [Other vendors](#other-vendors))
- the run's telemetry goes to the spool: an operator's `OTEL_EXPORTER_OTLP_*`
  means the vendor's telemetry is theirs to direct, so ynh leaves it alone,
  and with no spool there is nowhere to write. This holds whatever protocol
  the operator names: with `grpc`, ynh's own record of the run still goes to
  the spool (see above), and with `http/protobuf` it goes to their endpoint,
  but the relay does not start, under
  `ynh run` and `ynh agent run` alike
- `ynr` is on `PATH`
- the run is not under `--sandbox srt`. srt's settings can allow the relay's
  `127.0.0.1:<port>`, but that entry governs only what goes through srt's
  proxy, and srt sets `NO_PROXY` to cover `127.0.0.1` and `localhost` inside
  the sandbox, so a client that honours it dials the relay directly and the
  sandbox refuses the connection. srt's one direct opening,
  `network.allowLocalBinding`, opens every loopback port on macOS rather than
  the relay's, and none on Linux, where the worker has its own network
  namespace

When one does not hold, ynh prints one note on stderr and the run carries on
without the vendor's telemetry. ynh never starts the relay because it found
`ynr`: only the setting does. The base image carries `ynr`, and that
changes nothing: see [Docker](docker.md#image-contents).

### Its lifetime

ynh runs `ynr relay --spool <the run's spool folder> --format json
--exit-on-stdin-eof` and reads the endpoint from its first line of output,
waiting at most 5 seconds. One relay serves the whole run. It runs in its own
process group, and its stderr is kept in a small buffer that ynh shows only if
the relay fails.

The relay's standard input is a pipe that ynh holds open for the run and never
writes to. No other process ynh starts, the worker or the vendor CLI included, holds it. With
`--exit-on-stdin-eof` the relay treats that pipe closing as it treats
`SIGTERM`: it drains, flushes and exits. So when ynh ends by any means, a
`kill -9` included, the kernel closes the pipe and the relay ends with it, on
Linux and macOS alike. This needs a `ynr` that has `--exit-on-stdin-eof`; an
older one fails to start and the run carries on without it, with the note
below.

When the worker (under `ynh run`, the vendor CLI child) has exited, ynh closes the pipe and sends the relay `SIGTERM`
(either one stops it), so it drains the requests in flight, flushes and closes
its spool file, and waits up to 10 seconds before killing it. The same happens
when ynh itself is interrupted with `SIGINT` or `SIGTERM`, or a run ends in a
panic.

Under `ynh run`, when the launch writes its own record, the per-launch relay is also
started with `--resource-attr ynh.session.id=<the launch's session id>`, so every record
the relay writes for the vendor names the session, whichever vendor sent it and whatever
it did with `OTEL_RESOURCE_ATTRIBUTES`. The key is declared in ynh's telemetry registry,
which `ynr relay` reads from `ynh` on `PATH`. This needs `ynr` 0.5.0 or later. An older
one refuses the option, so ynh starts the relay again without it and shows one note on
stderr (`the telemetry relay would not take ynh.session.id ...`); the run goes on, and the
vendor's records do not name the session. A [standing relay](#a-standing-relay) is
given nothing: it serves many launches, so ynh has no one session to stamp on it. `ynh agent
run` does not pass the option.

A relay that fails to start (it exits, prints nothing within the bound, or
prints something other than a loopback endpoint) or dies during the run costs
the run only the vendor's telemetry, with one note on stderr. The run's
result, output and exit code are the same as without the relay.

### Under an enclosing relay

A delegate's `ynh run`, or a `ynh run` started inside a session, can inherit
the relay settings of the run above it. What its vendor then does:

- **It wires a relay of its own** (per-launch or standing): the inherited
  settings are replaced, and its vendor's telemetry goes to its own relay.
- **It wires none, and the inherited relay is per-launch:** ynh removes the
  inherited settings before the vendor starts, so the vendor's telemetry is not
  sent there. That relay would write it under the other run's
  `ynh.session.id`. This covers every reason for wiring none: the relay is off,
  ynh does not configure the vendor (Cursor), there is no spool or no
  `ynr`, or the relay fails to start. A relay switched on by
  `--telemetry-relay` alone is not inherited, so a delegate then needs
  `YNH_TELEMETRY_RELAY` or `telemetry_relay` in `config.json` for its vendor to
  have one.
- **It wires none, and the inherited relay is standing:** the settings stay. A
  standing relay stamps nothing, so the vendor's records keep this run's own
  `ynh.session.id`.

An `OTEL_EXPORTER_OTLP_*` endpoint you set since stays, with the vendor's other
settings. With `OTEL_SDK_DISABLED=true` ynh leaves these settings as it found
them.

`ynh run` marks what it sets with `YNH_TELEMETRY_RELAY_SETUP`, the kind of
relay and the vendor, such as `per-launch:claude`.

### What Claude Code receives

The same settings reach Claude Code under `ynh agent run` and under `ynh run`; the difference is how. Under `ynh agent run` ynh builds the worker's environment. Under `ynh run` ynh adds them to its own environment, which Claude Code inherits, after removing any variable the settings own that was already there (an inherited `OTEL_LOG_USER_PROMPTS=1`, say), and passes the same settings as `--settings` JSON, so a user's `~/.claude/settings.json` cannot undo them. A `--settings` the operator passes to Claude Code through ynh comes after ynh's.

With a relay running, the worker's environment carries the settings recorded
in ynr ADR-004 as verified with Claude Code 2.1.289, plus the per-signal
endpoints:

| Variable | Value |
|---|---|
| `CLAUDE_CODE_ENABLE_TELEMETRY` | `1` |
| `OTEL_TRACES_EXPORTER`, `OTEL_METRICS_EXPORTER`, `OTEL_LOGS_EXPORTER` | `otlp` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | the relay, such as `http://127.0.0.1:41234` |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `_METRICS_ENDPOINT`, `_LOGS_ENDPOINT` | the relay with each signal's OTLP/HTTP path: `/v1/traces`, `/v1/metrics`, `/v1/logs` |
| `CLAUDE_CODE_ENHANCED_TELEMETRY_BETA` | `1`; without it Claude Code sends no spans |
| `YNH_TELEMETRY_RELAY_WIRED` | the relay; it tells a nested ynh the endpoints above are not the operator's |
| `YNH_TELEMETRY_RELAY_SETUP` | under `ynh run`, the kind of relay and the vendor ([Under an enclosing relay](#under-an-enclosing-relay)) |
| `TRACEPARENT` | the run's span, as for every run with telemetry on |

The per-signal endpoints repeat the generic one because Claude Code uses a
per-signal endpoint "instead of the generic variable for that signal"
([monitoring](https://code.claude.com/docs/en/monitoring-usage)): one set in
the operator's user settings would otherwise send that signal elsewhere.

It also carries every content switch Claude Code documents, forced off except as
[tool details](#tool-details) says:

| Variable | Value | What it would export |
|---|---|---|
| `OTEL_LOG_USER_PROMPTS` | `0` | prompts, the system prompt, and model output under detailed tracing |
| `OTEL_LOG_ASSISTANT_RESPONSES` | `0` | the model's responses |
| `OTEL_LOG_TOOL_DETAILS` | `0`, or `1` behind a relay that keeps content out | skill and subagent names, Bash commands, tool arguments, error strings |
| `OTEL_LOG_TOOL_CONTENT` | `0` | file contents, command output, fetched pages |
| `OTEL_LOG_RAW_API_BODIES` | `0` | whole API requests and responses |
| `OTEL_LOG_MANAGED_SETTINGS` | `0` | the organisation's managed settings, redacted |
| `ENABLE_BETA_TRACING_DETAILED` | `0` | content attributes on spans |

Before adding them, ynh removes every variable of these families that a
harness's `env_passthrough` would otherwise pass: any `OTEL_EXPORTER_OTLP_*`,
any `OTEL_LOG_*`, the exporter selectors, `BETA_TRACING_ENDPOINT` and both
telemetry switches. A harness cannot turn content back on, or send the
vendor's telemetry somewhere else, by passing a variable through.

#### Tool details

Without `OTEL_LOG_TOOL_DETAILS=1`, Claude Code can report a skill as `custom_skill`
or `third-party`, and reports a custom subagent as `custom`. ynh sets it to `1` only when the
telemetry goes to a `ynr relay` that drops the content it adds: `ynr info`
reports capabilities `0.2.0` or later. That means the `ynr` on `PATH` for a relay
ynh starts itself, or, for a [standing relay](#a-standing-relay), the running relay
at the configured endpoint, as `ynr info` shows it from the same spool. With an
older `ynr`, a relay `ynr info` does not show, or any error reading it, the value
is `0`. No release of `ynr` up to 0.6.1 reports `0.2.0`.

A nested `ynh run` removes the value it inherited, and sets it again only for a
relay it has checked itself. An organisation's managed settings outrank
`--settings`: one that moves the endpoint also receives these details.

The same settings also go on the command line, as
`claude --settings '{"env":{...}}'`, for the reason below.

### Can a repository's settings override them?

Claude Code's documentation answers this, as of October 2026:

- **A repository cannot.** `.claude/settings.json` and
  `.claude/settings.local.json` cannot set the telemetry switches, the exporter
  selectors, the `OTEL_EXPORTER_OTLP_*` endpoints or the content switches:
  Claude Code ignores them there. They may set only values that turn something
  off (`none` for a selector, `0` for a content switch), and such a value does
  not override one set in "the environment you start Claude Code from, a
  `--settings` file, or managed settings"
  ([settings reference, "Variables Claude Code ignores in `env`"](https://code.claude.com/docs/en/settings-reference#variables-claude-code-ignores-in-env);
  [monitoring](https://code.claude.com/docs/en/monitoring-usage)). This needs
  Claude Code 2.1.282 or later.
- **The operator's user settings could.** An `env` block in
  `~/.claude/settings.json` "overwrites the same variable exported in your
  shell" ([settings reference, `env`](https://code.claude.com/docs/en/settings-reference#env)),
  so on its own the environment would not stop a user's settings from turning
  prompt logging on or moving the endpoint.
- **`--settings` outranks every file but managed settings.** It "applies it
  above your user, project, and local files and below managed settings", and
  it can set `env` ([settings, "Settings precedence"](https://code.claude.com/docs/en/settings#settings-precedence)).
  ynh therefore passes its settings both ways: in the environment, and as
  `--settings`, the highest precedence it can set for one session.
- **Managed settings win over both.** An organisation's managed settings are
  its own policy, and ynh does not try to override them.

The scheduled real-vendor check in ynr (ADR-008) is where this stays verified
against a live Claude Code.

Two things Claude Code does that ynh does not control, from the same pages:
with tracing on, it sends a W3C `traceparent` header on its requests to the
Anthropic API and to HTTP MCP servers; and it does not pass `OTEL_*` variables
to the processes it starts (the Bash tool, hooks, MCP servers), so an MCP
server such as ynm writes to the spool through `YNR_SPOOL` rather than to the
relay.

The `traceparent` header is an accepted exception to the rule that trace
context never goes to third parties. That rule binds ynh and its sibling
tools; Claude Code's own requests are the vendor's behaviour, there is no
documented switch to stop them short of turning spans off, and the header
carries only random ids, never content.

### What Codex receives

Codex reads its telemetry settings from its `config.toml` (an `[otel]` table),
not from `OTEL_*` variables. ynh gives each `codex exec` (one per turn) these
`-c` overrides, which outrank `~/.codex/config.toml` and its profiles:

| Override | Value | Why |
|---|---|---|
| `otel.trace_exporter` | `{otlp-http={endpoint="<relay>/v1/traces",protocol="binary"}}` | spans to the relay over OTLP/HTTP protobuf |
| `otel.metrics_exporter` | `{otlp-http={endpoint="<relay>/v1/metrics",protocol="binary"}}` | metrics to the relay |
| `otel.exporter` | `"none"` | Codex's logs (events) off: see below |
| `otel.log_user_prompt` | `false` | the prompt, which Codex otherwise logs |
| `otel.log_agent_responses` | `false` | the model's responses |
| `otel.log_guardian_assessments` | `false` | the auto-reviewer's assessments |

Codex's `otlp-http` endpoint is the URL it posts to, so each one carries its
signal's path. Each exporter is given as a whole inline table, so headers, TLS
or another endpoint in a user's `[otel]` block do not survive. Before the run,
ynh also drops any `OTEL_EXPORTER_OTLP_*` a harness's `env_passthrough` would
hand to Codex.

**Codex's logs are off** because every Codex log record carries the signed-in
account's email address and account id as attributes (`user.email`,
`user.account_id`), and nothing in its `[otel]` table leaves them out. People
appear in telemetry only by their handle, never by email ([ynr ADR-006, rule
10](https://github.com/eyelock/ynr/blob/develop/docs/adr/006-sibling-instrumentation-contract.md)). Codex's spans and metrics carry neither. The token counts its events
would have reported are on its turn spans too (`gen_ai.usage.*`,
`codex.turn.token_usage.*`).

**Codex joins the run's trace.** It reads `TRACEPARENT` and `TRACESTATE` from
its environment ("TRACEPARENT detected; continuing trace from parent
context"), and its `codex.exec` span is a child of the run's `ynh.run` span.

Verified on 2026-10-31 with codex-cli 0.166.0, signed in with ChatGPT, against
a real `ynr relay`: `ynh agent run --backend codex` with the relay on wrote
Codex's spans and metrics into the run's spool, in the caller's trace, with
`codex.exec` under `ynh.run`. No log records and no email address reached the
spool. With logs on, Codex's `codex.user_prompt` event carried
`prompt="[REDACTED]"` under `log_user_prompt=false`. An
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` or `OTEL_EXPORTER_OTLP_ENDPOINT` in Codex's
environment did not move the traces away from the `-c` endpoint.

**The relay strips paths and host names.** Codex's spans carry the working
directory (`cwd`, ynh's run directory, which sits under the user's home and so
names their account) and the host's name (`host.name`), and nothing in Codex's
`[otel]` table drops an attribute. `ynr relay` removes them before anything
reaches the spool ([ynr #86](https://github.com/eyelock/ynr/pull/86)). It drops
`cwd`, `host.name`, `host.id`, `host.ip`, `host.mac`, `process.owner`,
`process.command`, `process.command_line`, `process.command_args` and
`process.executable.path`, and any attribute whose value is the user's home
folder or a path under it, on every signal and from every vendor. Paths and host
names are dropped rather than hashed
([ynr ADR-006, rule 10](https://github.com/eyelock/ynr/blob/develop/docs/adr/006-sibling-instrumentation-contract.md)). This needs ynr v0.6.0 or later, the release
ynh pins (the `YNR_VERSION` line of the Dockerfile); an older relay writes those
attributes as Codex sends them. The relay scrubs attributes only, not log bodies or span
names; Codex's log bodies are off anyway, and its span names carry no paths.

**What Codex passes on.** The commands Codex runs inherit `TRACEPARENT` and
`OTEL_RESOURCE_ATTRIBUTES` from its environment. This was checked live on
2026-10-31 with codex-cli 0.166.0, outside ynh. `codex exec --json` ran with
`TRACEPARENT` and `OTEL_RESOURCE_ATTRIBUTES` set in its environment and was
asked to run, in Codex's default shell environment policy:

```sh
env | grep -E '^(TRACEPARENT|TRACESTATE|OTEL_)' | sed 's/=.*//' ; echo done
```

The command's output in the `command_execution` event (exit code 0) was the
variable names only, never their values:

```
OTEL_RESOURCE_ATTRIBUTES
TRACEPARENT
done
```

That shows the names reach the command, not whether the `TRACEPARENT` value
is the one Codex was given or one for its own span. `TRACESTATE` was not set
for that run, so whether it passes through is unchecked. Under ynh with the
relay on, Codex's environment carries no `OTEL_EXPORTER_OTLP_*`, so neither do
its commands.
Unchecked: whether Codex passes them to the MCP servers it starts, and whether
it sends a W3C `traceparent` header on its requests to the OpenAI API.

### What Copilot CLI receives

Under `ynh run` the vendor is a child of ynh for the whole session, so the relay lives as
long as the session and is stopped when the child exits. ynh adds these to its own
environment, which Copilot inherits (`copilot help monitoring`, Copilot CLI 1.0.106):

| Variable | Value |
|---|---|
| `COPILOT_OTEL_ENABLED` | `true` |
| `COPILOT_OTEL_EXPORTER_TYPE` | `otlp-http` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | the relay |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/json` |
| `YNH_TELEMETRY_RELAY_WIRED` | the relay; it tells a nested ynh the endpoint is not the operator's |
| `YNH_TELEMETRY_RELAY_SETUP` | the kind of relay and `copilot` ([Under an enclosing relay](#under-an-enclosing-relay)) |
| `OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT` | `NO_CONTENT`, so no prompt, response or tool argument |
| `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT` | `false` |

`COPILOT_OTEL_FILE_EXPORTER_PATH` is removed, since it would send the telemetry to a file.
An `OTEL_EXPORTER_OTLP_*` already in the environment means the telemetry is the operator's,
so no relay starts. When telemetry has a destination, `ynh run` puts a `TRACEPARENT` naming its
`ynh.session` span into the environment Copilot inherits ([What a launch emits](#what-a-launch-emits)).
The verification below predates that record, when there was no `TRACEPARENT` and Copilot's spans
started their own trace; whether Copilot now joins the `ynh.session` trace has not been checked.

Verified on 2026-11-07 with Copilot CLI 1.0.106 against a real `ynr relay`: `ynh run
--telemetry-relay -v copilot` with a one-shot prompt wrote `invoke_agent` and `chat` spans and
the `gen_ai.*` metrics into the spool (model, token counts, cost), with no prompt text and no
path, and no relay was left running.

Codex under `ynh run` is given the same `-c` overrides as under `ynh agent run` ([What Codex
receives](#what-codex-receives)), added to its command line, since Codex reads nothing from
`OTEL_*` variables; ynh adds none to its environment (an
[enclosing run's relay](#under-an-enclosing-relay) settings are still removed). This was verified before `ynh run` wrote
its own `ynh.session` span, when there was no `TRACEPARENT` to join and `codex.exec` started its
own trace; whether Codex's records now join the `ynh.session` trace has not been checked. The relay lives as long as the
Codex child and is stopped when it exits.

Verified on 2026-11-07 with codex-cli 0.166.0, signed in with ChatGPT, against a real `ynr
relay`: `ynh run local/<harness> --telemetry-relay -v codex` with a one-shot prompt wrote
`codex_exec` spans and `codex.*` metrics into the spool, with no prompt, response or email
address, and no relay was left running. The spool held one source path, the build-time path of
Codex's own MCP library.

### What OpenCode receives

OpenCode takes its settings from the environment. Under `ynh run` ynh adds these to its own
environment, which OpenCode inherits; under `ynh agent run` it adds them to the worker's, in
place of any `OTEL_EXPORTER_OTLP_*` the harness passes through:

| Variable | Value |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | the relay, with `/opencode` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/json` |
| `YNH_TELEMETRY_RELAY_WIRED` | the relay; it tells a nested ynh the endpoint is not the operator's |

`ynh run` also sets `YNH_TELEMETRY_RELAY_SETUP`, as for every vendor. ynh passes `--standalone`
to OpenCode, so each run has a private server that reads this environment.

The `/opencode` path is what keeps content out. OpenCode's own export holds the prompt and
paths under the home folder, and has no setting that leaves them out, so ynr serves it apart
and keeps only the model call: the model, tokens, cost and finish reason
([ynr #214](https://github.com/eyelock/ynr/issues/214)). OpenCode's logs and metrics are
dropped there. A `ynr` without that path answers 404 and stores nothing, so an older one shows
no OpenCode telemetry and leaks none.

Every process OpenCode starts, its shell tool included, inherits the same endpoint. A tool
that exports OTLP to it has that telemetry dropped by the relay. A nested `ynh` is not
affected: it knows the endpoint is its parent's.

Under `ynh agent run` OpenCode's spans do not join the run's trace and carry no
`ynh.session.id` or run labels, so they cannot be attributed to the run. Under `ynh run` they
carry the launch's `ynh.session.id` and labels.

Verified on 2026-12-25 with OpenCode 2.5.1 and `opencode/big-pickle`, a free model (so its cost
reads 0), against a real `ynr relay` (a build holding ynr #214): under `ynh run
--telemetry-relay`, a one-shot prompt, an interactive session with a first prompt that read a
file with a tool, a `--resume` run and a run that used the shell tool; a one-shot run with
`--telemetry-relay-endpoint` and a run label; and a one-turn `ynh agent run`. Each spool held
the `SessionStep.attempt` spans with model and tokens, and neither the prompt nor a path under
the home folder.

### A standing relay

A Wheelhouse that runs one `ynr relay` for every launch, rather than one per launch, can
tell `ynh run` where it is. The standing endpoint setting is off by default. The first of
these that says anything decides:

1. `--telemetry-relay-endpoint <url>` on `ynh run`.
2. `YNH_TELEMETRY_RELAY_ENDPOINT`.
3. `"telemetry_relay_endpoint"` in `~/.ynh/config.json` (`$YNH_HOME/config.json`).

The value must be plain `http` on a loopback address with a port, such as
`http://127.0.0.1:4318`; anything else is a note on stderr, and the setting stays off, so
this setting never sends a vendor's telemetry off the host. With it set, `ynh run` points
Claude Code, Codex, Copilot CLI or OpenCode at that endpoint exactly as it would at its own relay
([What Claude Code receives](#what-claude-code-receives)), and starts no relay. The relay
switch is not needed, and the standing endpoint wins over it. The same conditions apply:
an operator's `OTEL_EXPORTER_OTLP_*` wins and leaves the vendor alone, and Cursor
gets one note. The standing relay writes to its own spool, so `ynh run` needs no
spool folder of its own for it, and `ynr` need not be on `PATH`. Nothing starts because `ynr`
exists: with neither the switch nor the endpoint, the environment is unchanged, except that an
[enclosing run's per-launch relay](#under-an-enclosing-relay) settings are removed.

Under `ynh run` there is no `--sandbox` flag, so the srt condition above is an `ynh agent run` matter only.

### Other vendors

Cursor cannot send its telemetry to the run's relay
([vendor parity, L19](vendor-parity.md#l19-vendor-telemetry-through-the-relay)). With the
setting on, its runs start no relay and print one note, "ynh does not configure
<vendor>'s telemetry yet".

## No content

Telemetry carries ids, names, enums, counts and durations, never content. In
particular it never carries:

- the task, the focus's prompt, the plan or anything the agent wrote
- the run's error text (`reason` in the run result), which can quote paths and
  vendor output; the span's status is described by the outcome word instead
- any path: the worktree, the session directory, `--resume`, `--emit-jsonl`, a
  harness given as a path, or the changed files
- people's names or email addresses

A vendor's own telemetry through the relay is held to the same rules
([ynr ADR-006, rule 10](https://github.com/eyelock/ynr/blob/develop/docs/adr/006-sibling-instrumentation-contract.md)). ynh turns the vendor's content options off
(except as [tool details](#tool-details) says), turns off Codex's logs (they carry the account's email), and the relay drops
paths and host names before the spool (see
[What Codex receives](#what-codex-receives)).

## Conformance

[`ynr conformance`](https://github.com/eyelock/ynr/blob/develop/docs/how-to/add-conformance-to-ci.md)
checks ynh's telemetry against the instrumentation contract (ynr ADR-006), with
no model and no secret. Its scenarios are in
[`.ynr/conformance.yaml`](https://github.com/eyelock/ynh/blob/develop/.ynr/conformance.yaml).
Each runs `ynh agent run` against ynr's stub vendor, which answers as `claude`,
on a harness in `testdata/conformance/`. The four scenarios (which also exercise the turn, sensor and budget events and the counters) end converged, at the
turn cap, at the token budget, and refused before any worker starts. Each plants
a prompt and a credential, and the check fails if either reaches a record.

CI's Conformance job downloads the ynr release the Dockerfile pins (`ARG
YNR_VERSION`, the one place ynh pins ynr). Before anything else, `checksums.txt`
is verified with `cosign verify-blob` against the release's
`checksums.txt.sigstore.json`, with the signer pinned to ynr's release workflow
at that version's tag (`eyelock/ynr`, `.github/workflows/release.yml`,
`refs/tags/v<version>`, issued by GitHub Actions); a replaced `checksums.txt`
fails there. Then the downloaded `ynr` and `ynr-stub-vendor` archives must match
it before anything is extracted or run. The Test job's relay-test install and
the Dockerfile's ynr stage make the same signature check before they trust
`checksums.txt`. Locally, with `ynr` and `ynr-stub-vendor`
on your `PATH`:

```bash
make conformance
```

Every rule passes or is skipped by design, including rule 1's check that a tool
exports to the operator's `OTEL_EXPORTER_OTLP_ENDPOINT`.

## Not yet

These are still to come:

- A **warning before a budget is spent**: `ynh.budget.spent` fires only when a
  budget ends the run.

## See also

- [Spec 8: Telemetry](spec/telemetry.md): the normative contract, with the vector each statement is tested by
- [Agent Loop](agent.md): what `ynh agent run` does, and its run result
- [The Factory Pattern](factory-pattern.md): where a run sits in a factory
