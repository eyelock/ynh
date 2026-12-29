# Spec 7: Structured output and CapabilitiesVersion

Status: draft, normative. Tracked by [ynh #1205](https://github.com/eyelock/ynh/issues/1205).

This document is the contract for ynh's `--format json` output: how it is asked for, what
goes to stdout and stderr, the exit codes, the schemas, the warnings list and when the
capabilities version changes. The words MUST, MUST NOT, SHOULD and MAY are used as in
RFC 2119.

[Structured CLI Output](../cli-structured.md) and
[Published JSON Schemas](../schema-cli.md) are the guides. This is the text a conforming
implementation is held to; where they differ from this spec, this spec wins. The questions
it does not settle are in [section 9](#9-open-decisions): until each is decided, the text
here says what ynh does today and marks it open.

## 1. Conventions

### 1.1 The schemas are the data definition

Field names, types, required fields and enum members are defined by the JSON Schemas in
[`docs/schema/`](https://github.com/eyelock/ynh/tree/develop/docs/schema), which ynh embeds
and prints with `ynh schema <name>`. This spec cites them and does not copy them.

1.1.1. A success response MUST validate against the schema [section 4](#4-responses) names
for its command. The known exceptions are open
decisions D2, D3, D10 and D12. `[V-CLI-SCHEMA-1]`

1.1.2. An implementation MUST publish its schemas through `schema <name>`, and
`schema --all --format json` MUST return
`{capabilities, ynh_version, schemas: {<name>: <schema>}}` holding every one of them.
`[V-CLI-SCHEMA-2]`

### 1.2 Vectors

Every statement carries a vector id, such as `[V-CLI-FLAG-1]`, or
`[untestable: <reason>]`. A vector is one invocation against a fixture harness in an empty
ynh home: the arguments and environment, and the stdout, stderr and exit code it MUST
produce, with paths, times, versions and digests masked. The vectors are not written yet;
[section 10](#10-vector-index) lists the names they take. [`ynd conformance`](../conformance.md) runs them: it checks the
form of a changing value and masks nothing.

## 2. Asking for structured output

2.1. JSON MUST be the only structured format, asked for with `--format json` as two
arguments. `--format=json` MUST be rejected as an unknown flag. `[V-CLI-FLAG-1]`

2.2. `--format text` MUST mean the same as no flag. Any other value MUST be refused with a
non-zero exit. `[V-CLI-FLAG-2]`

2.3. Text is the default. `sensors run` is the exception: its output is always JSON, and it
MUST refuse any `--format` but `json`. `[V-CLI-FLAG-3]`

2.4. `ps`, `migrate` and `quarantine list` also accept `--json`, meaning `--format json`.
Every other command with a structured mode MUST refuse it. Open: decision D8.
`[V-CLI-FLAG-4]`

2.5. `--help` wins over `--format json`: help is printed as text and the command does not
run. `[V-CLI-FLAG-5]`

2.6. A command not listed in [section 4](#4-responses) has no structured mode. What it does
with `--format` is not specified, and a consumer MUST NOT rely on it.
`[untestable: no behaviour is required]`

## 3. Output, errors and exit codes

### 3.1 Success

3.1.1. stdout MUST hold exactly one JSON value, an object or an array, followed by a
newline, and nothing else. The one stream is `agent run --emit-jsonl -`
([section 3.3](#33-results-that-are-not-errors)). `[V-CLI-OUT-1]`

3.1.2. Progress, notices and warnings MUST go to stderr. They are advisory and a consumer
MUST NOT need them. `[V-CLI-OUT-2]`

3.1.3. A required array MUST be present and MUST be `[]` when empty, never `null`. An
optional field MUST be omitted when unset, never `null`. The known exception is decision D2.
`[V-CLI-OUT-3]`

3.1.4. Field names are `snake_case`. Keys that are data (a hook event, an MCP server name)
are as declared. `[V-CLI-OUT-4]`

3.1.5. Timestamps MUST be RFC 3339 in UTC. `[V-CLI-OUT-5]`

3.1.6. Paths ynh resolves SHOULD be absolute. They are not when the input they come from is
relative: a relative `YNH_HOME`, or `sensors run --cwd`. Open: decision D5.
`[V-CLI-OUT-6]`

### 3.2 The error envelope

3.2.1. A command with a structured mode that fails MUST write
`{"error": {"code": ..., "message": ...}}` to stderr, as one line, MUST write nothing to
stdout and MUST exit non-zero. [Section 3.3](#33-results-that-are-not-errors) lists what is
a result rather than a failure. The schema is
[`cli/error`](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/error.schema.json). `[V-CLI-ERR-1]`

3.2.2. This MUST hold for argument errors too, wherever `--format json` is on the command
line, and for an unknown subcommand of a command group that has a structured mode.
`[V-CLI-ERR-2]`

3.2.3. Errors follow the format the output would have had: the envelope from `sensors run`
with no flag, plain text from `--format yaml`. `[V-CLI-ERR-3]`

3.2.4. `code` MUST be one of:

| Code | Meaning |
|---|---|
| `invalid_input` | the arguments, or a value given, are wrong |
| `not_found` | the named harness, sensor, session or schema does not exist |
| `config_error` | configuration could not be loaded (a harness manifest: decision D11) |
| `io_error` | reading, writing or fetching failed |
| `untrusted` | the trust gate refused the harness |

A consumer MUST tolerate a code it does not know. A string that is not a valid harness id is
`not_found` from `check`, `baseline`, `sensors` and `trust show`, and `io_error` from
`info`, `focus ls`, `profile ls`, `fork` and `image`. Open: decision D1. A harness manifest
that cannot be loaded is not `config_error` today: it is `io_error` from `info`, `focus ls`,
`profile ls`, `fork` and `image`, and `not_found` from `check`, `baseline`, `sensors`,
`trust show` and `installed`. Open: decision D11. `[V-CLI-ERR-4]`

3.2.5. `message` is for people. A consumer MUST NOT parse it. `[untestable: a rule for
consumers]`

3.2.6. `category`, `retryable` and `hint` are reserved and MAY appear in `error`; ynh emits
none today. `[untestable: nothing emits them]`

3.2.7. A trust refusal MUST exit 1 with code `untrusted`, including from `check`.
`[V-CLI-ERR-5]`

### 3.3 Results that are not errors

These report a bad outcome as a normal response on stdout, with no envelope.

3.3.1. `check` MUST exit 0 on a pass, 1 when a blocking sensor failed, with the report on
stdout, and 2 when it could not run the check (usage errors included), with the envelope.
The trust refusal of 3.2.7 is the exception to 2. `[V-CLI-EXIT-1]`

3.3.2. Once `agent run` has good arguments, it MUST write its result on every end,
refusals included, and exit with the result's `exit_code`. The codes are in
[`cli/agent-run`](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/agent-run.schema.json). A trust refusal is the result with
`error_code: "untrusted"`, not an envelope. An argument error is an envelope and exit 1.
`[V-CLI-EXIT-2]`

3.3.3. With `--emit-jsonl -`, stdout MUST carry only the trajectory, one JSON object a line
([`agent/trajectory`](https://github.com/eyelock/ynh/blob/develop/docs/schema/agent/trajectory.schema.json)), and the result MUST go to
stderr. `[V-CLI-EXIT-3]`

3.3.4. `doctor` MUST exit 0 whatever it finds; the findings and `summary.errors` carry them.
`[V-CLI-EXIT-4]`

3.3.5. `sensors run` MUST exit 0 when it observed the sensor, whatever the sensor's own
`exit_code`. It reports no pass or fail. `[V-CLI-EXIT-5]`

3.3.6. Every other failure MUST exit 1. `[V-CLI-EXIT-6]`

## 4. Responses

4.1. An **enveloped** response is an object that carries `capabilities` (the capabilities
version, [section 6](#6-capabilitiesversion)) and `ynh_version` (the release, which a
consumer MUST NOT gate on) beside its payload. A **bare** response carries the payload
alone. Which each command uses is below. Open: decision D6. `[V-CLI-ENV-1]`

4.2. `ls` and `info` also carry `schema_version`, the on-disk format version of the ynh
home. It is not the capabilities version. `[V-CLI-ENV-2]`

| Command | Shape | Schema | Vector |
|---|---|---|---|
| `ls` | enveloped | `list` | `[V-CLI-LS]` |
| `info <harness>` | enveloped | `info` | `[V-CLI-INFO]` |
| `installed <harness>` | enveloped | `installed` | `[V-CLI-INSTALLED]` |
| `fork <harness>` | enveloped | `fork` | `[V-CLI-FORK]` |
| `doctor` | enveloped | `doctor` | `[V-CLI-DOCTOR]` |
| `check <harness>` | enveloped | `check` | `[V-CLI-CHECK]` |
| `check <harness> --calibrate` | enveloped | `check-calibrate` | `[V-CLI-CALIBRATE]` |
| `baseline <harness>` | enveloped | `baseline` | `[V-CLI-BASELINE]` |
| `agent run` | enveloped | `agent-run` | `[V-CLI-AGENT]` |
| `version` | `capabilities`, `version`, `features` | `version` | `[V-CLI-VERSION]` |
| `paths` | bare | `paths` | `[V-CLI-PATHS]` |
| `vendors` | bare | `vendors` | `[V-CLI-VENDORS]` |
| `ps` | bare | `ps` | `[V-CLI-PS]` |
| `status` | bare | `status` | `[V-CLI-STATUS]` |
| `search <term>` | bare | `search` | `[V-CLI-SEARCH]` |
| `sources list` | bare | `sources` | `[V-CLI-SOURCES]` |
| `registry list` | bare | `registry` | `[V-CLI-REGISTRY]` |
| `backend ls` | bare | `backend` | `[V-CLI-BACKEND]` |
| `focus ls <harness>` | bare | `focus` | `[V-CLI-FOCUS]` |
| `profile ls <harness>` | bare | `profile` | `[V-CLI-PROFILE]` |
| `sensors ls <harness>` | bare | `sensors` | `[V-CLI-SENSORS]` |
| `sensors show <harness> <name>` | bare (decision D4) | `sensors-show` | `[V-CLI-SENSORS-SHOW]` |
| `sensors run <harness> <name>` | bare | `sensors-run` | `[V-CLI-SENSORS-RUN]` |
| `trust` | bare | `trust` | `[V-CLI-TRUST]` |
| `trust show <harness>` | bare | `trust-show` | `[V-CLI-TRUST-SHOW]` |
| `trust show <folder>` | bare | `trust-show-folder` | `[V-CLI-TRUST-FOLDER]` |
| `trust show --image <ref>` | bare | `trust-show-image` | `[untestable: needs a container host]` |
| `image <harness>` | bare | `image` | `[untestable: needs a container host]` |
| `migrate` | bare (decision D2) | `migrate` | `[V-CLI-MIGRATE]` |
| `quarantine list` | bare | `quarantine` | `[V-CLI-QUARANTINE]` |
| `telemetry registry` | bare | `telemetry-registry` | `[V-CLI-TELEMETRY]` |
| `schema --all` | enveloped | none: it is the manifest of 1.1.2 | `[V-CLI-SCHEMA-2]` |

`schema <name>` prints the schema document itself. `delegate-run` and `mcp-headers` are
internal to ynh and are not part of this contract. `ynd version` MUST report the same
`capabilities` and `features` as `version` `[V-CLI-VERSION]`. Whether the rest of `ynd` is
covered is decision D9.

## 5. Warnings

5.1. The `agent run` result MUST carry `warnings`: one `{message, fix}` for each warning the
run printed on stderr, in order, `fix` an empty string when no command or edit clears it,
and `[]` when there were none. `[V-CLI-WARN-1]`

5.2. The warnings MUST still be printed on stderr. `[V-CLI-WARN-2]`

5.3. No other response carries the list today. A command whose response starts to carry one
MUST use this name and shape. `doctor`'s integer `summary.warnings` is a different field.
`[untestable: a rule for future changes]`

## 6. CapabilitiesVersion

`capabilities` is the version of this contract, a semantic version held in ynh's source
(`internal/config.CapabilitiesVersion`), apart from the release version.

6.1. `version --format json` is the probe: it MUST report `capabilities`, and a
development build MUST report the contract it supports. A consumer SHOULD read it once, and
compare it as a semantic version. `[V-CLI-VERSION]`

6.2. It MUST change when a consumer has to adapt: a field removed, renamed or retyped, a
type narrowed, an enum member removed, an optional field made required, or the meaning of an
existing value changed. `[untestable: a rule for a change, checked in review]`

6.3. It need not change for an added optional field, an added command or schema, or a
relaxed constraint. It MAY change for an added field that a consumer has to be able to rely
on. Whether an added enum member or error code changes it is decision D7.
`[untestable: a rule for a change]`

6.4. A consumer MUST tolerate unknown fields, at any depth, and unknown enum values.
`[untestable: a rule for consumers]`

6.5. Each schema's `x-capabilities` MUST name the version at which its shape last changed.
`[untestable: needs the schema's history]`

### 6.6 Features

`version --format json` MAY carry `features`, names a consumer can gate on without comparing
versions. When present it MUST be sorted, the names MUST be kebab-case, and a shipped name
MUST NOT be renamed or removed. A consumer MUST ignore names it does not know. Adding a name
does not change `capabilities`. `[V-CLI-FEATURE-1]`

## 7. Compatibility

7.1. Before ynh 1.0, a breaking change MAY ship in a minor release, and MUST change
`capabilities` and be named in the release notes. From 1.0, removing, renaming or changing
the meaning of a field MUST need a new major release. `[untestable: a release rule]`

## 8. Not covered

The text output; the files ynh reads and writes; command arguments beyond `--format` and
`--json`; the meaning of each payload field, which is in the schemas and the
[reference](../reference.md); the A2A and MCP protocols.

## 9. Open decisions

Each is a place where ynh today is inconsistent with itself or with its published
contract. None is settled here.

| Id | What ynh does today | Options |
|---|---|---|
| D1 | A string that is not a valid harness id is `io_error` from some commands and `not_found` from others (3.2.4) | A: `invalid_input` everywhere; B: `not_found` everywhere; C: as it is |
| D2 | `migrate` with nothing to do prints `{action, message, schema_version}`, which fails `cli/migrate`; a run that moves nothing writes `entries` and `quarantined` as `null` | A: one shape with `[]`; B: describe both shapes in the schema |
| D3 | An `agent run` refused before the worker starts (untrusted, or the harness not found or not loadable) writes empty strings in `budget_sources`, which fails the enum in `cli/agent-run` | A: omit or fill the sources; B: allow the empty string |
| D4 | `sensors show` of a `github_status` or `github_check` sensor prints `"source": {}` | A: add the two source kinds to the response and schema; B: state that they are not shown |
| D5 | A relative `YNH_HOME` or `--cwd` yields relative paths (3.1.6) | A: resolve them to absolute; B: drop the absolute-path promise |
| D6 | Some responses are enveloped and some bare (4.1) | A: keep for 1.0; B: envelope every response before 1.0, a breaking change |
| D7 | Adding the error code `untrusted` bumped `capabilities`; the shared enum schema says an added member does not | A: an added error code bumps; B: it does not |
| D8 | Three commands accept `--json` (2.4) | A: part of the 1.0 contract; B: deprecate and remove |
| D9 | `ynd compose` defaults to JSON and has no published schema | A: this spec covers `ynd`, with a schema for `compose`; B: `ynh` only |
| D10 | `sensors ls` of a `github_status` or `github_check` sensor prints that `source_kind`, which fails the enum in `cli/sensors` | A: add the two kinds to the enum; B: leave them out of the response |
| D11 | A harness manifest that cannot be loaded is `io_error` from some commands and `not_found` from others (3.2.4) | A: `config_error` everywhere; B: as it is |
| D12 | `ls` lists an installed local harness whose manifest cannot be loaded with `auto_approve` and `auto_approve_from` empty, which fails `cli/list` | A: omit the fields, a change to required fields; B: allow the empty string |

## 10. Vector index

Not written yet.

| Vector | Covers |
|---|---|
| `V-CLI-SCHEMA-1`, `-2` | responses validate; the schema manifest |
| `V-CLI-FLAG-1` … `-5` | the flag, its values, defaults, `--json`, `--help` |
| `V-CLI-OUT-1` … `-6` | one value on stdout; stderr; empty arrays; key case; timestamps; paths |
| `V-CLI-ERR-1` … `-5` | the envelope, argument errors, format, codes, trust refusal |
| `V-CLI-EXIT-1` … `-6` | `check`, `agent run`, the trajectory, `doctor`, `sensors run`, other failures |
| `V-CLI-ENV-1`, `-2` | enveloped and bare; `schema_version` |
| `V-CLI-<COMMAND>` | one success response for each row of section 4 |
| `V-CLI-WARN-1`, `-2` | the warnings list, and stderr |
| `V-CLI-FEATURE-1` | `features` |
