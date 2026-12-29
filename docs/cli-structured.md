# Structured CLI Output

Conventions governing machine-readable output from `ynh` and `ynd` commands. Applies to every command that exposes a structured-output mode. The normative contract for `ynh` is [Spec 7](spec/structured-output.md).

## Why

Human-readable tabwriter output is the default for every command — it is what a user at a terminal wants, and it stays that way. But a growing set of use cases need stable, parseable output:

- CI scripts (detecting whether a harness is installed, enumerating vendors, reading resolved paths)
- Shell automation (pipe `ynh paths` into `jq`, feed `ynh ls` into a worktree picker, etc.)
- IDE and editor integrations that treat the CLI as their source of truth rather than re-parsing on-disk files
- Troubleshooting — asking the CLI "what do you think is where?" is more reliable than guessing

Structured output exists to serve those consumers without breaking the humans-first default.

## Format

**JSON.** One format, everywhere. No YAML, no TOML, no per-command bespoke shapes.

- Fields use `snake_case` — matching `.agents/harness/plugin.json` and `config.json`.
- Output is written to `stdout` as a single top-level value (object or array), terminated by a newline. No banners, no prompts, no progress chatter on `stdout`.
- Progress or informational messages, when emitted by a structured-output command, go to `stderr` and are advisory only. Consumers parse `stdout`.
- Arrays are emitted even when empty (`[]`, not omitted). Required object fields are always present.
- Optional object fields are **omitted when unset, never serialised as `null`**. Consumers can safely treat "field missing" as "field unset" without also checking for a `null` value. This matches Go's `omitempty` behaviour, which every emitter uses.

## Opt-in flag

Structured output is always **opt-in** via a single flag:

```
--format json
```

- `--format text` is the default and explicit equivalent of omitting the flag.
- Other values are rejected with a non-zero exit and an error on `stderr`.
- No `-o json` and no per-command variants. One convention, one flag name. Three commands still also accept `--json`, the older spelling of `--format json`: `ynh ps`, `ynh migrate` and `ynh quarantine list`. Every other command rejects it as an unknown flag.
- The flag is **space-separated only**: `--format json`, not `--format=json`. This matches every existing flag in `ynh` and `ynd`. The `=` form is rejected as an unknown flag.

Commands that do not yet have structured output do not accept `--format`; the flag is added per-command as structured mode is implemented.

## Error envelope

When a command invoked with `--format json` fails:

- Exit code is non-zero: `1` for user, runtime and usage errors alike (a bad flag exits 1, not 2). Two commands choose their own codes: `ynh check` exits 1 when a blocking sensor fails and 2 when it could not run the check at all (its usage errors included), and `ynh agent run` exits with the code its run result reports.
- `stdout` is empty, or contains a partial result only if the command explicitly documents streaming semantics (none do today).
- `stderr` contains a single JSON object:

```json
{
  "error": {
    "code": "<short-stable-identifier>",
    "message": "<human-readable description>"
  }
}
```

- `code` values are stable identifiers (e.g. `not_found`, `invalid_input`, `config_error`) — consumers may branch on them.
- `message` is for humans; do not parse.
- Additional fields may be added to the `error` object over time (additive-compat; see below).

This holds for every error the command reports, including a bad argument: `--format json` is recognised wherever it appears on the command line, so `ynh check --bogus --format json` reports the unknown flag as the envelope even though it comes first.

When the same command is invoked without `--format json`, errors remain human-readable on `stderr` as they do today. Errors follow the format the output would have had, so two commands differ:

- `ynh sensors run` has no text mode: its output is always JSON, so its errors are always the envelope.
- `ynd compose` defaults to JSON, so its errors are the envelope unless `--format text` is given.

The same applies to an unknown subcommand of a command group that has a structured mode (`ynh sources bogus --format json`), and to `--json`, the older spelling of `--format json` that `ynh migrate` and `ynh quarantine list` still accept.

`ynd export` and `ynd marketplace` also take `--format`, but there it names a package layout (`vendor`, `agent-plugin`), not an output format, and their errors are plain text.

## Compatibility policy

**Additive-compat within a major version.** Consumers can rely on:

- Fields present today will remain present with the same meaning.
- New optional fields may be added at any time.
- Field removals, renames, or semantic changes require a major version bump.
- Enum-valued fields (e.g. `installed_from.type`) may gain new values within a major version. Consumers **must** tolerate unknown enum values — treat them as "something I don't recognise" rather than erroring.

Pre-1.0 caveat: breaking changes remain possible across minor versions, but will be called out in release notes and avoided where practical. Once `ynh` reaches 1.0, the policy above is binding.

## Field naming conventions

- `snake_case` for all keys.
- Paths are absolute, fully resolved — no `~`, no relative fragments. Consumers receive exactly what they can pass to `os.Open` or its equivalent.
- Timestamps are ISO 8601 in UTC (`2026-04-15T12:34:56Z`). No Unix epochs.
- Booleans are `true` / `false`, never `0` / `1` or `"yes"` / `"no"`.
- Vendor and adapter IDs use the canonical short form (`claude`, `codex`, `cursor`) — the same identifiers used in `.agents/harness/plugin.json` and on the `-v` flag.

## Envelope shape

Some `--format json` commands wrap their result in an envelope:

```json
{
  "capabilities": "0.x.y",
  "ynh_version": "0.x.y",
  "<payload-key>": <payload>
}
```

- `capabilities` — wire-contract version (see below). Lets a consumer gate behaviour on the contract this `ynh` build supports.
- `ynh_version` — the release version of the `ynh` binary that produced the output. Distinct from `capabilities`: two builds at the same release may bump `capabilities` independently across minor versions, and a developer build will report `dev-*` here while still emitting a stable `capabilities` value.
- `<payload-key>` — command-specific. `harnesses` (array) for `ls`, `harness` (object) for `info`, etc. Field reference per command lives in [`reference.md`](reference.md).

Not every command envelopes its result. The rule is:

| Shape | When | Commands |
|---|---|---|
| **Envelope** (`capabilities` + `ynh_version` + payload) | Harness-centric reads where consumers gate on the wire contract before acting on the payload | `ynh ls`, `ynh info`, `ynh installed`, `ynh fork`, `ynh doctor`, `ynh check`, `ynh baseline`, `ynh agent run` |
| **Bare value** (object or array, no envelope) | Config introspection and operation results — no per-call wire-contract gating needed; consumers call `ynh version --format json` once at startup | `ynh version`, `ynh paths`, `ynh ps`, `ynh status`, `ynh vendors`, `ynh search`, `ynh sources list`, `ynh registry list`, `ynh sensors ls`, `ynh sensors show`, `ynh sensors run`, `ynh telemetry registry` (whose shape is shared with the family's other tools) |

`ynh version --format json` is the canonical wire-contract probe. Consumers that need to gate on `capabilities` should call it once at startup rather than parse the envelope from every response. The envelope on harness reads is a convenience for tools whose entire job revolves around enumerating and acting on installed harnesses (the kind whose entire job is that enumeration).

This convention is additive-compat: bare-value commands may grow new top-level fields, and envelope commands may grow new envelope-level fields, without bumping the major contract version. New commands choose whichever shape fits — the table above lists the rule, not a closed set.

## Wire-contract capability (`version --format json`)

Both `ynh version --format json` and `ynd version --format json` emit:

```json
{
  "version": "0.x.y",
  "capabilities": "0.x.y",
  "features": ["agent-run-fetches-includes", "agent-run-harness-path", "delegate-graph-flattens", "image-format-json", "include-cycles-resolve", "ps-telemetry-session-id", "run-labels", "trust-counts-composed-mcp-servers", "trust-folder-includes", "trust-gate", "trust-show-image", "workspace-folders"]
}
```

- `version` — the release version (or `dev-*` for developer builds).
- `capabilities` — the **wire-contract version**: a semantic version consumers gate on when they depend on specific JSON shapes, command names, or manifest fields exposed by this ynh build.

`capabilities` is a source constant (`internal/config.CapabilitiesVersion`), so developer builds report the contract they actually support — not whatever tag the repo was last released at. Bumped when consumer-visible contracts change; additive fields older clients can ignore do **not** bump it.

- `features`: optional array of strings naming capabilities a consumer can gate on without comparing versions, for example `agent-run-harness-path` (`ynh agent run --harness` takes a path) `agent-run-fetches-includes` (a run fetches its git includes at setup), `delegate-graph-flattens` (`delegates_to` is flattened: a delegate's own delegates are followed, and every harness reached is one agent, once, with the root never its own delegate), `include-cycles-resolve` (an include cycle resolves, with every harness in it included once and the include that closes it noted in `ynh info`'s `include_notes`, and one git source reached at two versions is an error), `ps-telemetry-session-id` (`ynh ps --format json` reports each session's `telemetry_session_id`, the id ynr records), `run-labels` (run labels from config.json, the manifest, `YNH_LABELS` and `--label`; `ynh ls --label`), `trust-counts-composed-mcp-servers` (`ynh trust` and `ynh trust show` list in `mcp_servers` the servers of included harnesses, each with its `source`, and those carried by `native` delegates, each with its `delegate`; a delegate's servers are not the session's, and from v0.18.0 an `a2a` delegate's are under its own trust grant and not listed), `trust-folder-includes` (`ynh check <folder> --trust` fetches and accepts a folder's remote includes, and `ynh trust show <folder>` lists them; its `--format json` is `{harness, includes[]}`, [trust-show-folder.schema.json](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/trust-show-folder.schema.json)), `trust-gate` (`ynh run`, `ynh agent run`, `ynh check` and `--resume` refuse a harness that is not accepted, and `ynh install`, `ynh run` and `ynh agent run` take `--trust`; a ynh that predates the name but reports `capabilities` 0.11.0 or later has the gate too) and `workspace-folders` (a harness can request workspace folders that the operator's allow-list or trust grants; `ynh trust show --format json` reports them in `workspace`). Names are stable, kebab-case and **only ever added**: a name that shipped is never renamed or removed. Consumers must tolerate names they do not know. The list is sorted and declared in one place, `internal/config.Features`. Adding a name is additive and does not bump `capabilities`.

Downstream tooling (for example) reads `capabilities` and refuses to run against an older ynh than it requires.

Capabilities `0.13.0` is trust digest scheme 4 ([#1007](https://github.com/eyelock/ynh/issues/1007)): the `digest` in `ynh trust`, `ynh trust show` and the trust record is the full SHA-256 (`sha256:` and 64 hexadecimal characters, where it was 16), and it now covers `env_passthrough`, `mcp_manual_approval` and `default_vendor`, so every accepted harness reads `changed` once. A harness whose only reviewable content is one of these settings moves from `no-commands` to `unreviewed`, and is refused until accepted. A consumer that compares digests as opaque strings needs no change; one that assumed 16 characters does.

Capabilities `0.14.0` adds the content tier of the trust record ([#1026](https://github.com/eyelock/ynh/issues/1026)): the trust record keeps one content digest for each source (the harness, each include within its pick list, each native delegate), and `ynh trust` and `ynh trust show` carry a `content` block with its state and a list of sources, each `accepted`, `changed` or `unreviewed`. The block's own `state` can also be `unreadable` when the content could not be read: it is then not compared, and `state` is unchanged. A record written before this reads as content `changed` until accepted again. `state` itself is unchanged by a content change. A consumer that ignores unknown fields needs no change.

Capabilities `0.15.0` adds `warnings` to the `ynh agent run --format json` result ([#807](https://github.com/eyelock/ynh/issues/807)): an array of `{message, fix}`, one for each warning the run printed on stderr, in order, `fix` an empty string when no command or edit clears the warning, and `[]` when there were none. The warnings still print on stderr. It is a different field from the integer `warnings` count in `ynh doctor`'s summary. A command whose JSON response can follow warnings adds the same list. Adding an optional field does not bump by the rule, but this field is one a consumer has to be able to depend on ([#807](https://github.com/eyelock/ynh/issues/807)), so it bumps anyway: a consumer can gate on `0.15.0` and rely on the list being there. The list covers every warning printed through ynh's shared warning printer from the start of the command, telemetry notices included. Separately, from v0.20.0 the [`ynh image --format json`](https://github.com/eyelock/ynh/blob/main/docs/schema/cli/image.schema.json) output lists the warnings its build printed in the same shape, as an added optional field with no bump. v0.19.4 already reports `0.15.0` without that list, so a consumer cannot gate on it by capabilities version: check that the field is present.

Capabilities `0.12.0` adds the model tier fields of [ynh #1220](https://github.com/eyelock/ynh/issues/1220): `ynh info --format json` carries `model_tier` and `model_table_from` on each `delegates_to` entry beside `model` and `model_from` (`model` is then the vendor model a tier word resolved to), and `default_model`, `default_model_tier` and `default_model_table_from` for the harness's own `default_model`; the delegation records (`delegate_to_<name>`, `delegate_status`, `delegate_result` and `delegate_list`) carry `model_tier` and `model_table_from`. All are optional and absent for a direct model value. See [Model and effort](delegates-reference.md#model-and-effort).

Capabilities `0.11.0` adds the error code `untrusted`, the refusal of the trust gate ([#950](https://github.com/eyelock/ynh/issues/950)): `ynh check --format json` writes it in the error envelope, and `ynh agent run --format json` carries it as `error_code` in its result, with exit code 1. `ynh run` and an `ynh agent run` of an installed harness refuse until `ynh trust accept <harness>`, so a consumer that branches on error codes must handle it. The error-code enum is closed, so adding a member bumps the version.

The feature `image-format-json` announces a new command shape, with no capabilities bump (a new schema is additive): `ynh image <name> --format json` prints the image build result ([image.schema.json](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/image.schema.json); [#1025](https://github.com/eyelock/ynh/issues/1025)). It is not enveloped.

The feature `trust-show-image` announces a new command shape, with no capabilities bump (a new schema is additive, as `trust-folder-includes` was): `ynh trust show --image <ref> --format json` prints the trust labels of an image on the host that would run it, with the image's own trust show block under `--full` ([trust-show-image.schema.json](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/trust-show-image.schema.json); [#1025](https://github.com/eyelock/ynh/issues/1025)). It is not enveloped, like `ynh trust show <folder>`.

Capabilities `0.10.0` is a breaking bump. `ynh info`'s harness carries `mcp_servers`, the servers a run would get with its includes composed, as a required field (with an optional `mcp_servers_error` when an include could not be read, and an optional `selection` when `--profile` or `--focus` chose what a run carries) and `hooks`, the hooks a run carries with their source, also as a required field (with an optional `hooks_not_active` for included hooks without consent and an optional `hooks_error` when an include could not be read), and the trajectory's `session_start` no longer writes the deprecated `model` (read `model_requested`, and `worker_model` for what ran). `ynh trust` and `ynh trust show` are not enveloped, so the change in what their `mcp_servers` counts is reported by the `trust-counts-composed-mcp-servers` feature instead.

## Scope

This document governs *output* shape and stability. It does not govern:

- On-disk file formats (`.agents/harness/plugin.json`, `config.json`, `symlinks.json`) — those have their own schemas under `docs/schema/`.
- Command-line argument shape — flags and positional args are part of each command's own contract.
- Log or diagnostic output from long-running operations (e.g. Git clones) — that remains human-oriented text on `stderr`.

Each structured-output command documents its own field reference in `docs/reference.md` or its command page. This doc is the overarching rule set they all conform to.

## Published JSON Schemas

Every `--format json` command has a published JSON Schema embedded in the binary (`delegate-run` and `mcp-headers` are internal and take no `--format`). The schemas are the machine-readable form of the conventions in this document — wire-protocol versioning, envelope shape, error envelope, additive-compat rules.

- `ynh schema <name>` — print one embedded schema (`version`, `list`, `info`, `installed`, `fork`, `error`, etc.).
- `ynh schema --all --format json` — manifest of every embedded schema, for tools that load them at startup.
- `ynd validate-output --schema <name>` — validate a captured response against the schema; exits non-zero on a divergence.

See [Published JSON Schemas](schema-cli.md) for the contract details — capability-bump rule, validator subset, consumer boundary, and the workflow for adding a new schema.

### The agent trajectory

`ynh agent run --emit-jsonl` writes a stream rather than a response, so it is
published separately as
[`agent/trajectory.schema.json`](https://eyelock.github.io/ynh/schema/agent/trajectory.schema.json).

Each **line** is a complete JSON object; the file as a whole is not JSON.
Validate line by line. The schema is a discriminated union on `type`, covering
all 19 event kinds — one schema rather than one per event, because a consumer
reads whatever arrives next and a directory of files would make it choose the
schema before knowing the type.

It is not listed by `ynh schema --all`, which describes command responses. It is
embedded in the binary all the same, and validated in CI against events emitted
through the real writer — so a wire field renamed in Go fails the build rather
than silently diverging from the published contract.

Unknown event types must be tolerated, for the same reason as unknown enum
members above: kinds are added additively.

Capabilities `0.9.0` added `auto_approve` (`edits` or `all`) to `session_start`,
`session_resumed` and the `agent run` result, recording the `--auto-approve`
level the worker ran with. Absent means none. An older ynh rejects
`--auto-approve` as an unknown flag, so a consumer that passes it checks
`capabilities` first.

In v0.18.2 (ynh #1058) the level may also be `none`, and with `--harness` it
is the harness's level unless narrowed. `ynh ls` and `ynh info` carry
`auto_approve` and `auto_approve_from` on each harness, and on each
`delegates_to` entry that declares a level; `ynh trust show` carries
`auto_approve`, `auto_approve_from`, `delegate_levels` and `a2a_delegates`; `delegate_status` and a
delegation's result carry `auto_approve` and `auto_approve_from`. Capabilities stay `0.11.0` at
develop 960ecb6f. See
[Permission levels](permission-levels.md).

The `agent run` result also carries `effort` and, under `consumed`,
`input_tokens`, `output_tokens`, `cache_read_tokens`, `cache_creation_tokens`
and `cost_usd`. They were
added as optional fields without a capabilities bump, so a consumer detects
them by presence, not by version. Each is absent when the backend did not
report it; a consumer must not read an absent `cost_usd` as zero. See
[Agent](agent.md#cost-the-token-split-and-effort).

`model` in the `agent run` result is the model the worker reported it ran on,
and `model_requested` is what `--model`, or else the harness's `default_model`,
asked for. Earlier releases put the
requested value in `model`, which was empty for a run on the backend's default
and an alias for a pinned one; that value moved to `model_requested`, added
without a capabilities bump because `model` still names the model, now
completely. Each is absent when unknown, and `model` is never filled in from
`model_requested`. In the trajectory, `session_start` and `session_resumed`
carry `model_requested`, and a new `worker_model` event records the model that
ran, since the header is written before the worker reports one.
`session_start.model`, a deprecated copy of `model_requested`, was removed at
capabilities `0.10.0` ([#443](https://github.com/eyelock/ynh/issues/443)). See
[Agent](agent.md#the-model).

A convergence verifier's `sensor_result` in the trajectory used to carry
`kind: "focus"` whatever the sensor was. That was wrong, and it now carries the
sensor's real kind (a verifier is a command sensor), a `status`, and the rest of
what any `sensor_result` carries. Identify verifiers by `role:
"convergence-verifier"`, not by `kind`. Every verifier now runs, not just one,
and the `agent run` result's `convergence` gains an optional `verifiers` array
listing each with its `sensor`, `kind`, `status`, `passed` and `summary`;
`convergence.sensor` is the first verifier that failed, or the first when all
passed. See [Agent](agent.md#convergence).

`effort_requested` in the `agent run` result, and on the trajectory's
`session_start` and `session_resumed`, is the effort `--effort`, or else the
harness's `default_effort` or `agent.effort`, asked for: `low`, `medium` or `high`. It sits beside
`effort`, which keeps meaning what the backend reported it used, so a request
the backend changed shows as the two disagreeing. It is optional, absent when
nothing was asked for, and was added without a capabilities bump. An older ynh
rejects `--effort` as an unknown flag. See [Agent](agent.md#effort).

**Error envelope evolution.** The current emission is `{"error": {"code": "...", "message": "..."}}` (the `code` values listed above are the closed enum). Additive fields `category` (coarse routing class), `retryable` (bool), and `hint` (human guidance) are reserved and may appear on a future capabilities bump — consumers must tolerate either shape today.
