# Spec 8: Telemetry

Status: draft, normative. Tracked by [ynh #1207](https://github.com/eyelock/ynh/issues/1207).

This document is the contract for what ynh emits as telemetry, and for what ynh, ynf and
ynr agree on: the destination order, the spool, the relay and the privacy rules. The
words MUST, MUST NOT, SHOULD and MAY are used as in RFC 2119.

[Telemetry](../telemetry.md) is the guide to using it. This is the text a conforming tool
is held to. ynr's [ADR-004](https://github.com/eyelock/ynr/blob/develop/docs/adr/004-spool-detection-and-wiring.md)
and [ADR-006](https://github.com/eyelock/ynr/blob/develop/docs/adr/006-sibling-instrumentation-contract.md)
stay as the record of how the decisions were reached; where they differ from this spec,
this spec wins.

## 1. Conventions

### 1.1 The schema is the registry

Names, types, enum members and requirement levels are defined by ynh's Weaver registry,
[`telemetry/registry/`](https://github.com/eyelock/ynh/tree/develop/telemetry/registry)
(`manifest.yaml`, `attributes.yaml`, `signals.yaml`), exported as
[`docs/schema/cli/telemetry-registry.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/telemetry-registry.schema.json)
and printed by `ynh telemetry registry --format json`. This spec cites the registry and
does not copy it. Anything this spec adds MUST be added to the registry first.

### 1.2 Vectors

Every statement in this spec carries a tag in square brackets: a vector id such as
`[V-LAUNCH-1]`, or `[untestable: <reason>]`.

A vector is a fixture launch with a fake vendor, and a fake `ynr` for the relay (no model, no
secret, no network). It fixes
the environment and says what the launch MUST, and MUST NOT, write to its spool. Two runners
check this spec, and they check different things:

| Runner | What it checks |
|---|---|
| [`ynd conformance`](../conformance.md) | this spec's statements. Its vectors, in [`docs/spec/vectors/telemetry/`](https://github.com/eyelock/ynh/tree/develop/docs/spec/vectors/telemetry), state the spans, events and metrics a launch or run writes, with their attributes and resource attributes, compared without regard to order, or that no record, or no record holding a given string, is written. A changing value is a [typed placeholder](../conformance.md#expectations), which checks its form |
| [`ynr conformance`](https://github.com/eyelock/ynr/blob/develop/docs/how-to/add-conformance-to-ci.md) | the instrumentation contract ynh shares with ynr (ynr [ADR-008](https://github.com/eyelock/ynr/blob/develop/docs/adr/008-conformance-in-ci.md)), over the `ynh agent run` scenarios of [`.ynr/conformance.yaml`](https://github.com/eyelock/ynh/blob/develop/.ynr/conformance.yaml) against ynr's stub vendor: among other things that records match the registry, outcomes are from its vocabulary and planted canaries reach no record. It does not report this spec's statements |

A vector whose statement another checker checks holds `checked_by` and no cases, and is
reported `elsewhere`, never as a pass, and one that nothing checks holds `untested` and the reason.
`ynd conformance` reports every statement here. Go tests cover behaviour too.
[Section 12](#12-vector-index) lists every vector id and what it covers.

## 2. What ynh emits

There are two units. A unit is a span, its events and its attributes.

| Unit | Command | Span | Events |
|---|---|---|---|
| Launch | `ynh run` | `ynh.session` | `ynh.session.started`, `ynh.session.finished` |
| Run | `ynh agent run` | `ynh.run`, with a `ynh.check` child (kind client) for each check | `ynh.run.started`, `ynh.run.finished`, `ynh.run.turn.ended` |

2.1. ynh MUST also emit the events `ynh.sensor.checked` and `ynh.budget.spent`, and the
metrics `ynh.run.turn.count`, `ynh.sensor.verdict.count` and `ynh.budget.spent.count`.
`[V-RUN-1]`

2.2. Every record MUST carry the resource attributes `service.name=ynh`, `service.version`
and `service.instance.id` (a v4 UUID, one for each process), and `ynh.label.<key>` for
each label ([section 5](#5-privacy-rules)). ynh's own values MUST win over the same keys in
`OTEL_RESOURCE_ATTRIBUTES`. `[V-RES-1]`

2.2.1. Every record MUST also carry the attributes of an inherited `YNR_RESOURCE_ATTRIBUTES`
(ynr ADR-006). `OTEL_RESOURCE_ATTRIBUTES` MUST win for a key both carry, and ynh's own values
win over both. ynh MUST skip a pair it cannot parse and keep the rest, and MUST ignore
`service.*` and `ynh.label.*` there: a launch or run carries only the labels it resolved
itself. `[V-RES-2]`

2.3. The attributes are:

- Run: `ynh.run.*`.
- Launch: `ynh.session.{id,outcome,signal,vendor}`.
- Harness: `ynh.harness.{name,version,commit}`. `ynh.harness.name` MUST be set only when
  it is a canonical id, and MUST be absent for a harness given by path. `[V-HARNESS-1]`
- Standard names: `gen_ai.request.model`, `gen_ai.response.model`,
  `gen_ai.usage.*_tokens` and `process.exit.code`.
- Sensors: `ynh.sensor.*`. Calls: `ynh.call.outcome`.

Which attributes each span and event carries, and at what requirement level, is the
registry's `signals.yaml`. `[V-RUN-1]`, `[V-LAUNCH-1]`

2.4. A started event MUST be written and flushed before the vendor CLI starts, so that a
consumer can show a run that is still open (ynr
[#197](https://github.com/eyelock/ynr/issues/197)). `[V-LAUNCH-2]`

2.5. A duration is the span's start and end. ynh MUST NOT emit a duration attribute.
`[V-RUN-1]`

2.6. `ynh.session` MUST carry no tokens and no cost. `[V-LAUNCH-1]`

2.7. A launch or run that ynh refuses after the vendor or backend is known MUST still emit
its started event, span and finished event, with the outcome `refused`. An argument error
is not a launch and MUST emit nothing. `[V-REFUSED-1]`

### 2.8 Vendor enrichment

What ynh does to a vendor's own telemetry, as built. This is behaviour, not a promise
about the vendor.

| Vendor | What ynh does |
|---|---|
| Claude Code | Sets `OTEL_*` to http/protobuf and also passes it as `--settings`. Forces every content switch off. `OTEL_LOG_TOOL_DETAILS` is 1 only behind a relay that keeps content out (5.2.2), otherwise 0. |
| Codex | Passes `-c` overrides for traces and metrics. Turns logs off, because they carry `user.email`. |
| Copilot CLI | Under `ynh run` only: sets `COPILOT_OTEL_*` to http/json with `CAPTURE_CONTENT=NO_CONTENT`. |
| OpenCode | Sets `OTEL_EXPORTER_OTLP_ENDPOINT` to the relay's `/opencode` path, http/json, where only the model call is kept. |
| Cursor | Nothing. |

`[untestable: the vendor CLIs are not in the fixture; a live check per vendor by the verifier]`
The fake vendor answers as `claude`, so the Claude Code row is covered by `[V-VENDOR-1]`
for the environment ynh builds, not for what the real CLI then does with it.

## 3. Identity

ynh has three ids whose names collide. Each has one meaning here.

3.1. `ynh.session.id` is the telemetry identity of one launch: 32 random hex digits.

- It MUST be new for every launch, including a delegate's and a nested run's. `[V-ID-1]`
- It MUST appear on the `ynh.session` span and its events, and in the vendor's
  `OTEL_RESOURCE_ATTRIBUTES` and `YNR_RESOURCE_ATTRIBUTES`. `[V-ID-2]`
- It MUST be the per-launch relay's stamp (`--resource-attr ynh.session.id=<id>`). ynh
  sends it today, and retries without it if the relay refuses it. `[V-RELAY-1]`
- It is the one key ynr joins on. A consumer MUST join vendor spans to a launch by it
  (ynr [#198](https://github.com/eyelock/ynr/issues/198)).

3.2. `ynh.run.session_id` is the vendor's own session id, taken from the run result, and is
exactly that. The name stays so that stored data stays readable. `[V-RUN-1]`

3.3. `YNH_SESSION_ID` is the presence and inbox id (set to its own id by every
run, since [ynh #1256](https://github.com/eyelock/ynh/pull/1256)). It is not telemetry: it
MUST NOT be emitted as a telemetry attribute and MUST NOT be used as a join key.
`[V-ID-3]`

### 3.4 Parent id

3.4.1. A launch that starts with an inherited `ynh.session.id` in `OTEL_RESOURCE_ATTRIBUTES`, or,
when that carries none, in `YNR_RESOURCE_ATTRIBUTES` (ynr ADR-006),
MUST record that value as `ynh.session.parent_id`, on its `ynh.session` span and its
`ynh.session.started` event, before replacing it with its own id. Only an enclosing ynh
launch puts the id there. This covers a delegate and a nested run alike. `[V-PARENT-1]`

3.4.2. When nothing is inherited, `ynh.session.parent_id` MUST be absent. ynh MUST NOT
guess it. `[V-PARENT-2]`

3.4.3. An inherited `TRACEPARENT` still joins the parent's trace. A consumer MUST NOT rely
on that link to find a delegate's parent, because a vendor may not pass its environment
to the MCP server that launches the delegate. `[untestable: whether each vendor passes its
environment to its MCP servers; a live check per vendor by the verifier]`

3.4.4. `ynh.session.parent_id` is what ynr needs for ynr
[#196](https://github.com/eyelock/ynr/issues/196) (roll a delegate's spend up to its
parent). It is in the registry, on the `ynh.session` span and its started and finished
events, added by [ynh #1248](https://github.com/eyelock/ynh/issues/1248).

## 4. Labels on a delegate

Labels merge per key from four sources; a later source wins. See
[Run labels](../telemetry.md#run-labels) for the sources and syntax.

4.1. A top-level launch (no inherited `ynh.session.id`, read as in 3.4.1, and no delegation record) MUST merge in the order
`config.json`, the root manifest, `YNH_LABELS`, `--label`. `[V-LABEL-1]`

4.2. **Decision D1 (decided 2026-12-19, option A).** For a launch that has a parent (an inherited
`ynh.session.id`, read as in 3.4.1, or `YNH_DELEGATION_RECORD`, which ynh sets on a delegate and
which survives a vendor that drops `OTEL_*`), the delegate's own manifest MUST beat the inherited `YNH_LABELS`, key by key: the order is `config.json`, inherited
`YNH_LABELS`, manifest, `--label`. Keys the delegate's manifest does not set, such as
`wheelhouse` or an operator's experiment label, still flow down. `[V-LABEL-2]`

The reason: `YNH_LABELS` is inherited, so without this a review seat woken by the desk
counts as the desk in ynr, which defeats per-seat spend.

The alternatives, rejected: **B**, delegates do not inherit `YNH_LABELS` at all (drops
the operator's labels); **C**, no change (ynr names a seat from `ynh.harness.name` alone,
so per-seat label queries stay wrong). A top-level launch is unchanged.

## 5. Privacy rules

### 5.1 No content

5.1.1. An emitter (ynh, ynf, or a script emitting for a seat) MUST NOT emit any of:

- prompts, task text, tool inputs or outputs, or error message text;
- file paths or email addresses;
- host and process identity: `host.{name,id,ip,mac}`, `process.{owner,command,command_line,command_args,executable.path}` and cwd;
- `user.email` and `user.full_name`.

`[V-PRIV-1]` (the conformance canaries: a planted prompt and a planted credential must not
reach any record)

5.1.2. The relay MUST drop each of these as a second line of defence. It MUST also drop any
value that is a whole email address or a path under the home folder. `[V-RELAY-2]`

5.1.3. `user.id`, `user.account_uuid`, `user.account_id` and `organization.id` MUST be
HMAC-hashed by a relay that holds a key, and dropped by one that does not. `[V-RELAY-3]`

### 5.2 Vendor content switches

5.2.1. ynh MUST force every vendor content switch it knows off: those in
[section 2.8](#28-vendor-enrichment), except as 5.2.2 says. `[V-VENDOR-1]`

5.2.2. **Decision D2 (decided 2026-12-19, amended 2026-12-23).** Claude Code's
`OTEL_LOG_TOOL_DETAILS` names the skill and subagent a session used, and also logs tool inputs
and error strings. ynh MUST set it to 1 only when Claude Code's telemetry goes to a `ynr relay`
that says, with `ynr info` capabilities 0.2.0 or later, that it holds Claude Code's records to
verified attribute names and drops raw error strings. For the per-launch relay those are the
capabilities of the `ynr` ynh starts; for a standing relay, the capabilities of the running
relay at the configured endpoint. Otherwise ynh MUST set it to 0. `[V-VENDOR-1]`

The cost: content now leaves Claude Code for the relay, which must strip it; before the
amendment it never left.

### 5.3 Labels

5.3.1. Label keys MUST match `^[a-z][a-z0-9_.-]{0,31}$`, values `^[A-Za-z0-9._/#-]{1,64}$`,
and there MUST be at most 16 labels. A value that starts with `/` or `~`, or holds the home
folder, MUST refuse the run. ynh refuses before anything is written, never exports a sanitised
value, and names the key, never the value, in the message. `[V-LABEL-3]`

5.3.2. When a destination exists, ynh MUST remove `ynh.label.*` from the process's
`OTEL_RESOURCE_ATTRIBUTES`, since only validated labels may go out. `[V-LABEL-4]`

5.3.3. The registry's cap of 100 distinct values for one key (`ynr.cardinality: 100`) is a
guard for consumers. ynh keeps no state across runs and is not required to count values. A
consumer (ynr) SHOULD fold values past the cap into `(other)`. `[untestable: ynh does not
count; ynr's behaviour is ynr's vector]`

## 6. Opt-in and an explicit off

6.1. Telemetry is on when a destination exists. ynh MUST choose the first of, in order:

1. the operator's `OTEL_EXPORTER_OTLP_*`, over OTLP/HTTP, JSON or protobuf;
2. a spool: `YNR_SPOOL`, else `$XDG_STATE_HOME/ynr/spool/local` when it exists. Only ynr
   creates that folder, so setting up ynr is the opt-in.

`[V-DEST-1]`

An endpoint ynh itself set to point a vendor at a relay is not the operator's. ynh MUST NOT
read one inherited from an enclosing ynh run (a delegate's or a nested run's parent) as the
operator's choice. `[V-DEST-4]`

A `ynh run` that wires no relay of its own MUST NOT leave an inherited per-launch relay in
its vendor's environment: that relay stamps another run's session id on what it receives. It
SHOULD leave an inherited standing relay, which stamps nothing. It MUST keep an endpoint the
operator set, and with `OTEL_SDK_DISABLED=true` MUST NOT change the relay settings (6.5). `[V-DEST-5]`

6.2. With neither, ynh MUST write nothing, open no connection and leave the vendor's
environment exactly as it found it, except that it MUST remove an inherited per-launch
relay's settings (`[V-DEST-5]`) and an inherited `YNR_RESOURCE_ATTRIBUTES` (ynr ADR-006). It SHOULD look again for a spool once a minute.
`[V-DEST-2]`

6.3. ynh does not speak grpc: a grpc endpoint MUST go to the spool with one note on stderr.
Custom certificates or compression other than `none` MUST mean nothing is written, with one
note. `[V-DEST-3]`

6.4. Vendor telemetry through the per-launch relay is a second, separate opt-in:
`--telemetry-relay`, `YNH_TELEMETRY_RELAY` or `telemetry_relay` in `config.json`. A
standing relay endpoint MUST be plain `http` on loopback. `[V-RELAY-4]`

6.5. **The off switch.** ynh MUST honour `OTEL_SDK_DISABLED=true`, the OpenTelemetry
standard switch, even while a spool exists. With it set, ynh MUST write no record, MUST
start no relay and MUST leave the vendor's environment exactly as it found it, except that
it MUST remove an inherited `YNR_RESOURCE_ATTRIBUTES` (ynr ADR-006). ynf SHOULD
honour the same switch (a ynf follow-up, outside this initiative). `[V-OFF-1]`

6.6. Telemetry MUST NOT block or fail a run: flushes are bounded at 2 s, the relay gets 5 s
to start and 10 s to stop, and any failure becomes one note. The result, output and exit
code are the same with telemetry and without it. `[V-BOUND-1]`

## 7. The spool and relay contract

Shared by ynh, ynf and ynr.

7.1. The destination order is section 6.1, for every tool.

7.2. A relative `XDG_STATE_HOME` MUST be ignored. ynh does; ynr's spool root did not and is
fixed in ynr's R3. `[V-SPOOL-1]`

7.3. **Spool format.** OTLP/JSON, one batch per line. Files are named
`<tool>-<instance>-<seq>.jsonl` and end in `.open.jsonl` while being written. Writer
folders are `local/`, `runs/<id>/`, `services/<svc>/` and `factory/`. Provenance comes from
the folder, never from a record. This carries ynr's
[spool reference](https://github.com/eyelock/ynr/blob/develop/docs/reference/spool.md) over
as normative text. `[V-SPOOL-2]`

7.4. **Per-launch relay.** ynh starts `ynr relay --spool <dir> --format json
--exit-on-stdin-eof --resource-attr ynh.session.id=<id>`. It listens on a loopback port,
port 0 by default. Its limits are 4 MiB per request, 64 MiB of memory and 100 requests per
second. It applies the scrubber of section 5.1. `[V-RELAY-1]`
`[untestable: the limits are ynr's to test, in ynr's relay suite]`

7.5. **Standing relay.** It listens on a fixed port, holds the HMAC key and MUST refuse
`--resource-attr`. `[V-RELAY-5]`

7.6. **How vendor telemetry joins a launch**, in three layers: `TRACEPARENT`;
`ynh.session.id` in the vendor's `OTEL_RESOURCE_ATTRIBUTES`; the relay's stamp. A consumer
MUST join on `ynh.session.id`. ynh MUST append `ynh.session.id` to the vendor's resource
attributes. When it points a vendor at a relay, ynh also appends each validated label (as
built, and as the guide says); that is not part of the contract, so ynh MAY append labels and
a consumer MUST NOT depend on labels there: it gets them through the join. `[V-ID-2]`

## 8. Events emitted for a seat: `ynh.item.*`

ynr already reads `ynh.item.claimed`, `ynh.item.released` and `ynh.item.closed` (ynr
[#199](https://github.com/eyelock/ynr/issues/199), done). The wheelhouse plugin is to emit
them (assistants [#450](https://github.com/eyelock/assistants/issues/450), open). The names
stay, because ynr shipped them.

8.1. ynh's registry MUST declare `ynh.item.claimed`, `ynh.item.released`,
`ynh.item.closed` and the attribute `ynh.item.key`. `[V-ITEM-1]` (checked against the
registry golden)

8.2. Each of the three events MUST carry `ynh.item.key`, `ynh.session.id` and
`ynh.harness.name`; `user.name` is OPTIONAL. `[untestable: emitted by the wheelhouse plugin,
not by ynh; its vector belongs to assistants #450]`

8.3. Any tool that holds the run's `ynh.session.id` MAY emit these events. They are a seat's
script emitting, so the privacy rules of section 5 bind it. `[untestable: same reason as
8.2]`

## 9. Decisions recorded

Both were open in the design and are decided (2026-12-19; ynw-nzoz9 and ynw-ffhco).

| Id | Question | This spec writes |
|---|---|---|
| D1 | whose labels win on a delegate | decided A: the delegate's manifest beats inherited `YNH_LABELS` (section 4.2) |
| D2 | `OTEL_LOG_TOOL_DETAILS` for Claude Code | 1 only behind a relay that keeps content out, else 0 (section 5.2.2) |

## 10. Not covered

ynr's own derived metrics, ynf's emission beyond the shared contract, and live behaviour
of the vendor CLIs.

## 11. See also

- [Telemetry](../telemetry.md): the guide
- [`.ynr/conformance.yaml`](https://github.com/eyelock/ynh/blob/develop/.ynr/conformance.yaml)

## 12. Vector index

Each has a file in
[`docs/spec/vectors/telemetry/`](https://github.com/eyelock/ynh/tree/develop/docs/spec/vectors/telemetry).
Most are fixture launches with a fake vendor. Three hold no cases, only the reason nothing checks
their statement: `V-RELAY-2`, `V-RELAY-3` and `V-RELAY-5`, which are the relay's behaviour.

A vector checks what it can see. It does not check the wording of a message (5.3.1) or that a
note is printed (6.3), the time limits of 6.6 or that a run's output is unchanged, that no
connection is opened or the spool is looked for again (6.2), that records reach an operator's
endpoint (6.1), the value of `ynh.run.session_id` (3.2: only that there is one), a delegate run
itself (3.1: a nested launch stands for it), or the reader's side of the spool format (7.3).

| Vector | Covers |
|---|---|
| `V-RUN-1` | `ynh agent run`: span, events, metrics, attributes, no duration attribute |
| `V-LAUNCH-1` | `ynh run`: `ynh.session` attributes, no tokens or cost |
| `V-LAUNCH-2` | the started event is written before the vendor starts |
| `V-REFUSED-1` | a refused launch emits all three with `refused`; an argument error emits nothing |
| `V-RES-1` | resource attributes; ynh's values beat `OTEL_RESOURCE_ATTRIBUTES` |
| `V-RES-2` | the session resource variable is merged; `OTEL_RESOURCE_ATTRIBUTES` wins a shared key |
| `V-HARNESS-1` | `ynh.harness.name` absent for a harness given by path |
| `V-ID-1`, `V-ID-2`, `V-ID-3` | new id each launch; id in the vendor's resource attributes; `YNH_SESSION_ID` never emitted |
| `V-PARENT-1`, `V-PARENT-2` | parent id recorded when inherited; absent otherwise |
| `V-LABEL-1` … `V-LABEL-4` | top-level order; delegate order (D1); validation; removal of `ynh.label.*` |
| `V-ITEM-1` | the registry declares the `ynh.item.*` events and `ynh.item.key` |
| `V-PRIV-1` | planted prompt and credential never reach a record |
| `V-VENDOR-1` | content switches forced off in the environment ynh builds, except as 5.2.2 says |
| `V-DEST-1` … `V-DEST-5` | destination order; nothing without a destination; grpc and unsupported settings; an inherited relay endpoint is not the operator's, and an inherited per-launch relay gets no other launch's vendor telemetry |
| `V-OFF-1` | `OTEL_SDK_DISABLED=true` |
| `V-BOUND-1` | telemetry never changes a run's result or exit code |
| `V-SPOOL-1`, `V-SPOOL-2` | relative `XDG_STATE_HOME` ignored; file naming |
| `V-RELAY-1` … `V-RELAY-5` | the stamp; scrubbing; account-id hashing; opt-in and loopback; standing relay refuses the stamp |
