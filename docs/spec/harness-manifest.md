# Spec 1: Harness manifest

Status: draft, normative. Tracked by [ynh #1204](https://github.com/eyelock/ynh/issues/1204).

This document is the contract for the harness manifest: what it holds, what each field
means, what it defaults to and what is refused. The words MUST, MUST NOT, SHOULD and MAY
are used as in RFC 2119. ynh is the reference implementation, and this is written from
what it does. Where ynh is inconsistent with itself, this spec does not choose:
[section 9](#9-open-points) lists each case, and nothing there is normative.

[Harness Reference](../harnesses.md) is the guide to writing a manifest. This is the text
a conforming tool is held to.

## 1. Conventions

### 1.1 The schema

Field names, JSON types, allowed values and patterns are defined by
[`docs/schema/plugin.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/plugin.schema.json)
(JSON Schema 2020-12). This spec cites the schema and does not copy every pattern.
[`harness.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/harness.schema.json)
describes the superseded 0.1 manifest and is not part of this spec.

### 1.2 Roles

A statement binds the role it names.

| Role | What it does | In ynh |
|---|---|---|
| Validator | checks a harness and reports every problem | `ynd validate` |
| Loader | reads a manifest so it can be used | every command that loads a harness |
| Installer | loads and then records a harness | `ynh install` |
| Launcher | loads and then starts a vendor session | `ynh run` |

An installer and a launcher are also loaders.

### 1.3 Vectors

Every numbered statement carries a tag: a vector id such as `[V-DOC-1]`, or
`[untestable: <reason>]`. A vector is a fixture harness directory, the command or role that
reads it, and the exact result: accepted, or refused with a non-zero exit, and for a merge
the composed output. The wording of an error message is not normative. The vectors are not
written yet; the ids are the names they take, and section 10 lists them. [`ynd conformance`](../conformance.md)
runs them and reports a statement whose vector is not written yet as `untested`.

## 2. The document

2.1. The manifest is the file `.agents/harness/plugin.json` under the harness root.
A loader MUST read the manifest from there. `[V-DOC-1]`
(An [Agent Plugins](https://agent-plugins.org/specification) package has no such file: ynh
derives a manifest from it, which this spec does not cover.)

2.2. A loader MUST NOT read a manifest from `.ynh-plugin/`, `.harness.json` or
`.claude-plugin/`. It MUST refuse a tree that has only one of those. The one case left open
is a copy fetched from a Git URL that has only `.ynh-plugin/` (see
[9.9](#9-open-points)). `[V-DOC-2]`

2.3. The manifest MUST be a single JSON value of type object, in UTF-8 with no byte order
mark. A loader MUST refuse a manifest that starts with one, and one whose value is not an
object. `[V-DOC-3]`

2.4. A loader MUST refuse a field that this spec does not define, at any depth of a block
whose fields are fixed (the top level, an include, a delegate, a hook entry, an MCP server,
a profile, a focus, a sensor). `[V-DOC-4]`

2.5. A loader MUST refuse a value of the wrong JSON type. `[V-DOC-5]`

2.6. A validator MUST refuse a manifest that does not match the schema. `[V-DOC-6]`

2.7. A tree's artifact folders (`skills/`, `agents/`, `rules/`, `commands/`) are either at
the root or under `.agents/`. A loader MUST refuse a tree with artifacts in both. `[V-DOC-7]`

## 3. Top-level fields

Required by the schema: `$schema`, `name` and `version` (see [9.1](#9-open-points)).

| Field | Type | When absent | Meaning |
|---|---|---|---|
| `$schema` | string | | A URL ending `/schema/plugin.schema.json` on `eyelock.github.io/ynh` or `ynh.sh` |
| `name` | string | refused | The harness name |
| `version` | string | | The harness's version |
| `description` | string | none | What the harness does |
| `author` | object: `name`, `email`, `url` | none | Carried to exports |
| `keywords` | string array | none | Carried to exports |
| `default_vendor` | `claude`, `cursor`, `codex`, `copilot`, `opencode` | the user's configuration | The vendor a launch uses ([3.2](#3-top-level-fields)) |
| `default_model` | string | the vendor's default | Model, or the tier word `fast`, `balanced` or `deep`, for a delegate session or agent run |
| `default_effort` | `low`, `medium`, `high` | the vendor's default | Reasoning effort, for the same launches |
| `model_tiers` | vendor → tier → model | built-in table and user configuration | What the tier words mean for this harness |
| `default_memory` | `small`, `medium`, `large` | `default_context` | Memory size passed to the session |
| `default_context` | `small`, `medium`, `large` | nothing passed | The level at which a session compacts |
| `auto_approve` | `none`, `edits`, `all` | `all` | Permission ceiling for unattended runs ([section 4](#4-permission-level)) |
| `includes` | array | none | Artifacts from other sources ([section 5](#5-includes-and-delegates)) |
| `delegates_to` | array | none | Harnesses a session may delegate to ([section 5](#5-includes-and-delegates)) |
| `transport` | `a2a`, `native` | `a2a` | Default transport of `delegates_to` entries |
| `delegate_questions` | `model`, `client` | `model` | Where a delegate's question goes |
| `idle_nudge` | boolean | on when there is an `a2a` delegate | Type a line into an idle session when work waits |
| `on_live` | `refuse`, `allow` | warn and start | What a launch does when a session of this harness is live |
| `hooks` | object | none | Commands run at session events ([section 6](#6-hooks-mcp-servers-and-the-environment)) |
| `mcp_servers` | object | none, or `.mcp.json` | MCP servers ([section 6](#6-hooks-mcp-servers-and-the-environment)) |
| `mcp_isolation` | boolean | `false` | Run with only the composed servers |
| `mcp_manual_approval` | boolean | `false` | Leave MCP tool approval to the vendor on unattended runs. On a one-shot `ynh run` it has no effect at [permission level](../permission-levels.md) `all`, the default; an `ynh agent run` worker differs ([at each level](../mcp.md#mcp-manual-approval-at-each-level)) |
| `env_passthrough` | string array | empty | Environment variables the harness may see |
| `workspace` | string array | none | Folders the harness asks to reach. A request, never a grant |
| `tools` | object: `deny` | none | Tools the session must not have |
| `labels` | object of strings | none | Labels on a run's telemetry |
| `agent` | object: `max_turns`, `max_tokens`, `max_wall`, `effort` | ynh's defaults | Loop defaults for `ynh agent run` |
| `profiles` | object | none | Named variants ([section 7](#7-profiles-and-focuses)) |
| `focuses` | object | none | Named prompts ([section 7](#7-profiles-and-focuses)) |
| `launch_focus` | string | none | The focus a bare launch wakes with |
| `sensors` | object | none | Observations of a tree ([section 8](#8-sensors)) |
| `sensor_overrides` | object | none | Severity of included sensors ([section 8](#8-sensors)) |
| `reads` | artifact → paths | none | Files an artifact tells an agent to open, for lint |

3.1. `name` MUST match `^[a-zA-Z0-9][a-zA-Z0-9._-]*$`. A loader MUST refuse a manifest
with no `name`, or one that does not match. `[V-NAME-1]`

3.2. A launcher MUST take the vendor from, in order: the `--vendor` flag, `YNH_VENDOR`,
`default_vendor`, the user's configuration. `[V-VENDOR-1]`

3.3. The memory size of a run MUST be the first of: the run's `--memory`, the context level
chosen for the run, the root harness's `default_memory`, its `default_context`. With none,
a launcher MUST set nothing. An included harness's values MUST NOT apply. `[V-MEM-1]`

3.4. An installer and a launcher MUST refuse a `default_model` that is empty, starts with
`-` or holds white space; a `default_effort`, `default_memory`, `default_context`,
`auto_approve` or `transport` outside its values; and a `model_tiers` tier other than
`fast`, `balanced` or `deep`. A validator MUST refuse the same. `[V-ENUM-1]`

3.5. A launcher and a validator MUST refuse an `on_live` outside its values. `[V-ENUM-2]`

3.6. A launcher and a validator MUST refuse a label key that does not match
`^[a-z][a-z0-9_.-]{0,31}$` or a value that does not match `^[A-Za-z0-9._/#-]{1,64}$`. A
launcher MUST also refuse a value that starts with `/` or `~` or holds the user's home
folder. Labels of included harnesses MUST be ignored. `[V-LABEL-1]`

3.7. An installer and a validator MUST refuse an empty name in `tools.deny`, and a tool
named in both `tools.allow` and `tools.deny` of one MCP server. `[V-TOOLS-1]`

3.8. A validator MUST refuse a `workspace` entry that names the filesystem root, the home
folder or a folder that contains the harness. A launcher MUST NOT grant one. `[V-WS-1]`

## 4. Permission level

The levels are ordered `all` > `edits` > `none`. What each approves, and what each vendor
is passed, is in [Permission Levels](../permission-levels.md).

4.1. A harness's `auto_approve` MUST be the ceiling of its unattended runs: a request
wider than it MUST be refused before a session starts. A request MAY narrow it. `[V-PERM-1]`

4.2. A profile MUST NOT change `auto_approve`. A loader MUST refuse it as an unknown field
of a profile. `[V-PERM-2]`

4.3. A loader MUST refuse `auto_approve` on a `delegates_to` entry whose transport, its own
or inherited, is `native`. `[V-PERM-3]`

## 5. Includes and delegates

An `includes` entry: `git` or `local` (exactly one), and optionally `ref`, `path`, `pick`,
`as`, `hooks`, `sensors`, `instructions`. A `delegates_to` entry: `git` (required), and
optionally `ref`, `path`, `profile` or `focus`, `transport`, `model`, `effort`,
`auto_approve`.

5.1. A validator MUST refuse an include with both or neither of `git` and `local`, and a
delegate with no `git`. `[V-SRC-1]`

5.2. A launcher and a validator MUST refuse a `path` that is absolute or leaves its base directory, and an
`as` that does not match the harness name pattern. `[V-SRC-2]`

5.3. A `ref` is a Git tag, branch or full 40-character commit SHA. Only a full SHA pins.
`[V-SRC-3]`

5.4. A `pick` entry is `skills/<name>`, `agents/<name>.md`, `rules/<name>.md`,
`commands/<name>.md`, or the bare name of a top-level skill folder. When `pick` is set,
only the picked artifacts are taken, and the included harness's own includes are not
followed. A launcher MUST refuse a pick that names nothing in the source. `[V-PICK-1]`

5.5. Includes form a graph. Each harness MUST contribute once. An include with no `pick`
that closes a cycle MUST add nothing, and a launcher MUST refuse a harness that includes
itself directly with such an include. What a validator and an installer do with one is
open (see [9.10](#9-open-points)). `[V-GRAPH-1]`

5.6. An included harness's hooks MUST NOT run unless every include on every route to it
says `"hooks": true`; a direct include by the root decides alone. `[V-CONSENT-1]`

5.7. `sensors` and `instructions` default to `true`. `false` MUST leave out the include's
sensors, or its instructions file. `[V-INC-1]`

5.8. An included harness's focuses and profiles MUST NOT apply unless selected as
`<namespace>:<name>`, where the namespace is `as`, else the included harness's name.
`[V-NS-1]`

5.9. A delegate entry MUST NOT name both `profile` and `focus`, and the name MUST be one the
delegate harness declares. A validator MUST refuse both; it checks the name only when it
can read the delegate. `[V-DEL-1]`

5.10. The transport of an entry is its own `transport`, else the harness's, else `a2a`. A
launcher MUST refuse `native` on a vendor with no native subagents. `[V-DEL-2]`

5.11. A delegate's `model` and `effort` MUST win over the delegate harness's defaults, and a
value named on the delegation call MUST win over both.
`[untestable: needs a parent session calling a delegate]`

## 6. Hooks, MCP servers and the environment

`hooks` maps an event to an array of entries: `command` (required), `matcher`, `timeout`.
The events are `before_tool`, `after_tool`, `before_prompt`, `on_stop`,
`on_session_start` and `on_session_end`. Translation to each vendor is in
[Hooks](../hooks.md).

6.1. A validator MUST refuse an unknown event, an empty `command`, and a `timeout` that is
not a whole number of seconds from 1 to 3600. `[V-HOOK-1]`

6.2. A matcher MUST be written to the vendor as declared.
`[untestable: what a vendor matches it against is the vendor's behaviour]`

An `mcp_servers` entry is an object with `command` (and `args`, `env`, `cwd`) or `url` (and
`headers`), optionally `type` and `tools`, or `null`.

6.3. A validator MUST refuse a server with both or neither of `command` and `url`, or a
`type` other than `stdio`, `streamable-http` or `sse`. A profile's entry for a server the
top-level `mcp_servers` declares MAY have neither, and inherits it (7.1). `[V-MCP-1]`

6.4. With no `type`, a server with a `command` is `stdio` and one with a `url` is
`streamable-http`. `[V-MCP-2]`

6.5. A `null` entry MUST remove a server of that name that an include brings. `[V-MCP-3]`

6.6. When the manifest declares no `mcp_servers`, a loader MUST read `mcpServers` from a
`.mcp.json` at the harness root, reading its type `http` as `streamable-http`. `[V-MCP-4]`

6.7. `${VAR}` in a server's `env` or `headers` MUST resolve only when `VAR` is named in
`env_passthrough`. A launcher MUST refuse a reference to a variable that is not named, or
that is named and not set. Bare `$VAR` MUST NOT be expanded. `${PLUGIN_ROOT}` and
`${PLUGIN_DATA}` are placeholders, not variables. `[V-ENV-1]`

6.8. A validator and a loader MUST refuse a server whose `type` disagrees with its fields:
`stdio` with no `command`, or `streamable-http` or `sse` with no `url`. This binds the
top-level `mcp_servers`, the `.mcp.json` of 6.6, and what every profile's entry gives once
merged (7.1), whether or not the profile is selected. `[V-MCP-5]`

## 7. Profiles and focuses

A profile may hold `hooks`, `mcp_servers`, `includes`, `env_passthrough`, `mcp_isolation`,
`mcp_manual_approval` and `sensor_overrides`. A focus holds `prompt` (required) and
`profile`.

7.1. A selected profile MUST merge over the top level as follows. `[V-PROF-1]`

- `hooks`: an event the profile declares replaces that event; other events are inherited.
- `mcp_servers`: merged by server name. In a server present in both, `env` merges by key and
  the other fields are replaced when the profile sets them. `null` removes the server.
- `includes`: appended after the top-level ones.
- `env_passthrough`, `mcp_isolation`, `mcp_manual_approval`: replaced when the profile sets
  them.

7.2. A launcher MUST refuse a profile or focus the harness does not declare. `[V-PROF-2]`

7.3. A focus's prompt is the run's prompt and its profile, if any, applies. A launcher MUST
refuse `--focus` together with `--profile` or a trailing prompt. `[V-FOCUS-1]`

7.4. A validator MUST refuse a focus with an empty prompt or one that names an undeclared
profile. `[V-FOCUS-2]`

7.5. `launch_focus` MUST name one of the harness's own focuses. A validator and a launcher
MUST refuse one that does not. `[V-FOCUS-3]`

7.6. A launch with no focus and no prompt MUST use the launch focus, in an interactive
session. A launch with its own focus MUST NOT use it. Agent runs and delegation MUST NOT
apply it. `[V-FOCUS-4]`

## 8. Sensors

A sensor has `source` and `output` (required), and optionally `category`
(`maintainability`, `architecture`, `behaviour`), `role` (`regular`,
`convergence-verifier`, `stuck-recovery`), `tolerance` (default `blocking`), `ratchet`
(default `fingerprint`), `version_command`, `reference` (`path`, `expect`) and `observes`.
`source` is one of `files`, `command`, `focus`, `github_status` or `github_check`.
`output` is `format` (required, free text), `channel`, `path` and `match`. How sensors are
run is in [Sensors](../sensors.md).

8.1. A loader MUST refuse a `source` that does not set exactly one kind. `[V-SENSOR-1]`

8.2. A validator MUST refuse a missing `output` or empty `output.format`, a value outside
the lists above, a `match` that is not a regular expression, and a focus name that is not
declared. `[V-SENSOR-2]`

8.3. A validator MUST refuse a `convergence-verifier` with a `files` or `focus` source, and
a `reference` on any source but `command`. `[V-SENSOR-3]`

8.4. A failing `blocking` sensor MUST fail a check. A failing `advisory` or `report` sensor
MUST be reported and MUST NOT fail it. `[V-SENSOR-4]`

8.5. `sensor_overrides` MAY set `tolerance` and `ratchet` of a sensor, and nothing else. A
profile's MAY set only `tolerance`, and not of a convergence verifier. A validator MUST
refuse an override that breaks this, and one naming a sensor nothing declares. `[V-SENSOR-5]`

8.6. A validator MUST refuse a `reads` key that names no artifact in the harness.
`[V-READS-1]`

## 9. Open points

These are places where ynh disagrees with itself or with its documentation, observed on
`develop` at `c07b3b8d`. Each needs a decision before the statement it touches is complete.
Until then an implementation MAY do either.

9.1. **`$schema` and `version`.** The schema requires both and a validator refuses a manifest
without them, or with the legacy `harness.schema.json` URL. Loader, installer and launcher
accept all three. Options: require them everywhere, or drop them from `required`.

9.2. **Values only the validator refuses.** An installer and a launcher accept what 5.1,
6.1, 6.3, 7.4, 8.2, 8.3 and 8.6 tell a validator to refuse, and also a bad
`delegate_questions`, `env_passthrough` name, `agent.max_turns` or `agent.effort`, and a bad
`default_vendor` (a launcher only when `--vendor` overrides it). An include or delegate with
no source (5.1) is refused by them only by accident, as a Git or cache error. Options:
loaders refuse all of these too, or they stay a validator's rules.

9.3. **Where the other refusals happen.** Commands that only read a harness accept the values
of 3.4. An installer accepts a bad `on_live`, label or `launch_focus` that a launcher
refuses, and a local include that is missing or leaves its base. A launcher accepts a tool
in both `tools.allow` and `tools.deny` that an installer refuses. Options: one set of checks
in the loader, or keep them by command.

9.4. **JSON that the validator refuses and ynh reads.** A key in another case (`Name` for
`name`), data after the closing brace, `null` for an optional field, and a top-level
`installed_from` are accepted by loader, installer and launcher. A duplicate key is accepted
by every role, the last winning. Options: refuse them, or state them as allowed.

9.6. **`version`.** The guide calls it a semantic version. Nothing checks it.

9.7. **A broken `.mcp.json`.** Invalid JSON there is ignored without a message by every
role. Options: refuse it, or warn.

9.8. **`agent.max_wall`.** It must be a Go duration such as `45m`, and only `ynh agent run`
reads it and refuses a bad one. Options: check it in the validator, and define the syntax
without reference to Go.

9.9. **`.ynh-plugin/` in a fetched copy.** A validator, and an installer or launcher of a
local folder, refuse a tree that has only `.ynh-plugin/`. `ynh install` of a Git URL moves
the directory to `.agents/harness/` in its own copy and installs the harness, although the
[migration tutorial](../tutorial/namespacing-and-migration.md) says ynh does not convert a
cached copy. Options: refuse it there too, or state the move as allowed.

9.10. **A harness that includes itself.** With `"includes": [{"local": "."}]`, `ynh run`
refuses the harness, as do `ynd preview` and `ynd compose`; `ynd validate` and
`ynh install` accept it. Options: refuse it in the validator and installer too, or leave
the refusal to the commands that compose.

## 10. Vectors

| Id | Covers |
|---|---|
| `V-DOC-1` to `V-DOC-7` | 2.1 to 2.7: location, legacy trees, JSON, unknown fields, types, schema, layout |
| `V-NAME-1` | 3.1 |
| `V-VENDOR-1` | 3.2 |
| `V-MEM-1` | 3.3 |
| `V-ENUM-1`, `V-ENUM-2` | 3.4, 3.5 |
| `V-LABEL-1`, `V-TOOLS-1`, `V-WS-1` | 3.6 to 3.8 |
| `V-PERM-1` to `V-PERM-3` | 4.1 to 4.3 |
| `V-SRC-1` to `V-SRC-3` | 5.1 to 5.3 |
| `V-PICK-1`, `V-GRAPH-1`, `V-CONSENT-1`, `V-INC-1`, `V-NS-1` | 5.4 to 5.8 |
| `V-DEL-1`, `V-DEL-2` | 5.9, 5.10 |
| `V-HOOK-1` | 6.1 |
| `V-MCP-1` to `V-MCP-4` | 6.3 to 6.6 |
| `V-ENV-1` | 6.7 |
| `V-MCP-5` | 6.8 |
| `V-PROF-1`, `V-PROF-2` | 7.1, 7.2 |
| `V-FOCUS-1` to `V-FOCUS-4` | 7.3 to 7.6 |
| `V-SENSOR-1` to `V-SENSOR-5` | 8.1 to 8.5 |
| `V-READS-1` | 8.6 |
