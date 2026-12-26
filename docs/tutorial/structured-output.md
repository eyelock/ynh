# Structured Output

Use `--format json` to get machine-readable output from ynh commands. Useful for scripts, CI pipelines, shell automation, and IDE integrations.

## Prerequisites

Make sure `ynh` is installed and on your PATH. See the [install instructions](README.md) if you haven't set up yet.

The `ynh paths` examples work with just ynh itself. The `ynh ls` examples need at least one harness installed — if you completed [First Harness](first-harness.md), `my-harness` will be available.

## How structured output works

Every ynh command defaults to human-readable text. Commands that support structured output accept:

```
--format json     ← machine-readable JSON on stdout
--format text     ← human-readable text (the default)
```

The flag is **space-separated only** — `--format json`, not `--format=json`. This matches every other flag in ynh.

## Show resolved paths — text

`ynh paths` reports every path root ynh uses for the current environment:

```bash
ynh paths
```

Expected:
```
home       /Users/<you>/.ynh
config     /Users/<you>/.ynh/config.json
harnesses  /Users/<you>/.ynh/harnesses
symlinks   /Users/<you>/.ynh/symlinks.json
cache      /Users/<you>/.ynh/cache
run        /Users/<you>/.ynh/run
bin        /Users/<you>/.ynh/bin
```

Seven rows, tab-aligned. These are the same values ynh uses internally — no guessing at `$YNH_HOME` or platform defaults.

## Show resolved paths — JSON

```bash
ynh paths --format json
```

Expected:
```json
{
  "home": "/Users/<you>/.ynh",
  "config": "/Users/<you>/.ynh/config.json",
  "harnesses": "/Users/<you>/.ynh/harnesses",
  "symlinks": "/Users/<you>/.ynh/symlinks.json",
  "cache": "/Users/<you>/.ynh/cache",
  "run": "/Users/<you>/.ynh/run",
  "bin": "/Users/<you>/.ynh/bin"
}
```

A single JSON object on stdout. All paths are absolute. Keys are `snake_case`. Output ends with a newline.

## Pipe to jq

Extract a single path for use in a script:

```bash
ynh paths --format json | jq -r '.harnesses'
```

Expected:
```
/Users/<you>/.ynh/harnesses
```

Count installed harnesses:

```bash
ls "$(ynh paths --format json | jq -r '.harnesses')" 2>/dev/null | wc -l | tr -d ' '
```

Expected: the number of harnesses you have installed (possibly `0`).

## Explicit text format

`--format text` is the default and produces identical output to omitting the flag:

```bash
ynh paths --format text
```

Expected: same tabwriter output as [Show resolved paths — text](#show-resolved-paths-text).

## Error handling — text mode

When `--format json` is **not** active, errors come back as plain text on stderr, prefixed with `Error:`:

```bash
ynh paths --format yaml
```

Expected:
```
Error: invalid --format value "yaml" (want text or json)
```

Exit code is `1`. No JSON anywhere — plain text for humans.

```bash
ynh paths --nope
```

Expected:
```
Error: unknown flag: --nope
```

## Error handling — JSON error envelope

When `--format json` **is** active and an error occurs, ynh writes a structured error envelope to **stderr** (not stdout). Stdout is empty:

```bash
ynh paths --format json extra 2>/dev/null
```

Expected: no output (stdout is empty on error).

```bash
ynh paths --format json extra 2>&1 1>/dev/null
```

Expected (on stderr):
```json
{"error":{"code":"invalid_input","message":"unexpected argument: extra"}}
```

The envelope has two fields:
- `code` — a stable identifier safe to branch on in scripts (`invalid_input`, `not_found`, `config_error`, `io_error`, `untrusted`)
- `message` — human-readable, do not parse

Extract the error code in a script:

```bash
ynh paths --format json extra 2>&1 1>/dev/null | jq -r '.error.code'
```

Expected:
```
invalid_input
```

## Space-separated flags only

ynh flags are always space-separated. The `=` form is rejected:

```bash
ynh paths --format=json
```

Expected:
```
Error: unknown flag: --format=json
```

Always use `--format json` (with a space).

## List installed harnesses — JSON

`ynh ls` also supports `--format json`. First, make sure a harness is installed:

```bash
rm -rf /tmp/ynh-tutorial
mkdir -p /tmp/ynh-tutorial/my-harness/skills/greet

mkdir -p /tmp/ynh-tutorial/my-harness/.agents/harness
cat > /tmp/ynh-tutorial/my-harness/.agents/harness/plugin.json << 'EOF'
{
  "name": "my-harness",
  "version": "0.1.0",
  "description": "Tutorial harness",
  "default_vendor": "claude"
}
EOF

cat > /tmp/ynh-tutorial/my-harness/skills/greet/SKILL.md << 'EOF'
---
name: greet
description: Say hello.
---
Say hello.
EOF

ynh install /tmp/ynh-tutorial/my-harness
```

Now list in JSON:

```bash
ynh ls --format json
```

Expected (timestamps and paths will differ):
```json
{
  "capabilities": "0.15.0",
  "schema_version": 3,
  "ynh_version": "<version>",
  "harnesses": [
    {
      "id": "local/my-harness",
      "name": "my-harness",
      "kind": "local",
      "version_installed": "0.1.0",
      "description": "Tutorial harness",
      "default_vendor": "claude",
      "auto_approve": "all",
      "auto_approve_from": "default",
      "path": "/tmp/ynh-tutorial/my-harness",
      "is_pinned": false,
      "installed_from": {
        "source_type": "local",
        "source": "/tmp/ynh-tutorial/my-harness",
        "installed_at": "<timestamp>"
      },
      "artifacts": {
        "skills": 1,
        "agents": 0,
        "rules": 0,
        "commands": 0
      },
      "includes": [],
      "delegates_to": []
    }
  ]
}
```

Key points:
- Output is wrapped in an **envelope**: `capabilities` (wire-contract version of JSON shapes ynh speaks), `schema_version` (on-disk format version of `~/.ynh`), `ynh_version` (release), and `harnesses` (the array).
- `id` is the canonical, host-prefixed harness identifier — `<host>/<org>/<repo>/<name>` for installs sourced from a remote registry, or `local/<name>` for local-path installs. This is the single identity form to pass back to ynh at the CLI for any harness-targeting command.
- `kind` classifies the install source: `local` (installed from a local path), `local-fork` (registered via `ynh fork`), `local-fork-broken` (fork whose source directory is missing or has no manifest — see `broken_reason`), `git` (installed from a remote git URL), `registry` (installed via a registry reference), or `-` (pre-migration entries with no recorded source).
- `broken_reason` is present only when `kind` is `local-fork-broken`. It contains the load error string explaining what is wrong (e.g. `"no harness manifest found in <path>"` or a stat error when the source directory is gone). Consumers should surface broken entries distinctly — they are still registered in `~/.ynh` and can be removed with `ynh uninstall <id>`.
- `version_installed` is the version recorded in the harness manifest. Pass `--check-updates` to add `version_available` (and `ref_available`) by querying the upstream.
- `is_pinned` is `true` when the installed Git ref is a full commit SHA (matches `^[0-9a-f]{40}$`); `false` for tags, branches, or local-only installs.
- `path` is the absolute path to the harness directory. For a local install that is the source directory itself (a pointer install); for a remote install it is the copy under `~/.ynh/harnesses/`.
- `artifacts` always includes all four counts (never omitted when zero).
- `includes` and `delegates_to` are always present, even when empty (`[]`).
- `description` is omitted if the harness has none (not present as `""`).

## List harnesses — extract with jq

Get just the names:

```bash
ynh ls --format json | jq -r '.harnesses[].name'
```

Expected:
```
my-harness
```

Check if a specific harness is installed:

```bash
ynh ls --format json | jq -e '.harnesses[] | select(.name == "my-harness")' > /dev/null && echo "installed" || echo "not installed"
```

Expected:
```
installed
```

## Empty list — JSON

With no harnesses installed, `harnesses` is an empty array — but the envelope (with `capabilities` and `ynh_version`) is still present:

```bash
ynh uninstall local/my-harness
ynh ls --format json
```

Expected (truncated):
```json
{
  "capabilities": "0.15.0",
  "schema_version": 3,
  "ynh_version": "<version>",
  "harnesses": []
}
```

`harnesses` is never `null`, never omitted — always at least a clean empty array. Reinstall for subsequent tutorials:

```bash
ynh install /tmp/ynh-tutorial/my-harness
```

## Check for updates — `--check-updates`

By default `ynh ls` and `ynh info` are **offline** — they read installed manifests and emit local provenance only. To learn whether an installed harness or include is behind upstream, opt in with `--check-updates`:

```bash
ynh ls --format json --check-updates | jq '.harnesses[0]'
```

`my-harness` is a local install, so that call adds nothing for it: there is no upstream to ask. Install one from a Git URL and the probe has something to compare against:

```bash
ynh install github.com/eyelock/assistants --path ynh/tester
ynh ls --format json --check-updates | jq '.harnesses[] | select(.name == "tester") | {ref_installed, ref_available}'
ynh uninstall github.com/eyelock/assistants/tester
```

Expected: the install's own lines, then the two refs (the SHAs are the repository's head, so yours differ; right after an install the two are equal), then the uninstall:
```
Fetching 2 include(s) and 0 delegate(s)...
  Fetched eyelock/assistants
  Fetched eyelock/assistants
Installed harness "tester"
  Location: /Users/<you>/.ynh/harnesses/github.com--eyelock--assistants--tester
  Launcher: /Users/<you>/.ynh/bin/tester
  Vendor:   claude
{
  "ref_installed": "<sha>",
  "ref_available": "<sha>"
}
Uninstalled harness "tester"
```

Once the repository gains a commit, `ref_available` shows the new SHA while `ref_installed` stays put.

The flag adds two optional fields per harness and per include:

- `version_available` — the latest version known upstream (registry-installed harnesses only)
- `ref_available` — the latest Git SHA known upstream (anything with a remote)

The fields are **omitted entirely** when:

- `--check-updates` was not passed
- The probe failed (network down, repo gone, lookup miss)
- The harness has no upstream (pure local install)

This is the "unknown" arm of a three-state contract — consumers must distinguish *unknown* from *up-to-date* (field present and equal to `*_installed`) from *update available* (field present and different).

> Note: `--check-updates` contacts each source's Git remote (`git ls-remote`), and a registry's repository for `version_available`. Probes run concurrently with a bounded fan-out and per-probe failures degrade silently: the command never errors on probe failure. Default calls (without the flag) stay fast and deterministic.

## YNH_HOME override

Paths reflect the active `YNH_HOME`, which is useful for testing or multi-environment setups:

```bash
YNH_HOME=/tmp/ynh-custom ynh paths --format json
```

Expected:
```json
{
  "home": "/tmp/ynh-custom",
  "config": "/tmp/ynh-custom/config.json",
  "harnesses": "/tmp/ynh-custom/harnesses",
  "symlinks": "/tmp/ynh-custom/symlinks.json",
  "cache": "/tmp/ynh-custom/cache",
  "run": "/tmp/ynh-custom/run",
  "bin": "/tmp/ynh-custom/bin"
}
```

All seven paths shift to the overridden root.

## Inspect install provenance

`ynh installed <name> --format json` exposes the recorded install provenance — useful when scripting "where did this harness come from?" without reading `.agents/harness/installed.json` directly.

```bash
ynh installed local/my-harness --format json
```

Expected:
```json
{
  "capabilities": "0.15.0",
  "ynh_version": "0.3.x",
  "id": "local/my-harness",
  "installed": {
    "source_type": "local",
    "source": "<path>",
    "installed_at": "<timestamp>"
  }
}
```

The `installed` object mirrors the on-disk record byte-for-byte (including any `resolved[]` commit SHAs for includes/delegates). Unlike `ynh info`, this focuses purely on provenance — no manifest, no artifact counts.

## Validate output against the published schema

Every `--format json` command except `ynh sensors run` has a published JSON Schema. Inspect a schema with `ynh schema <name>`:

```bash
ynh schema list | jq '.["$id"]'
```

Expected: `"https://eyelock.github.io/ynh/schema/cli/list.schema.json"`

Validate a captured response with `ynd validate-output --schema <name>`:

```bash
ynh ls --format json | ynd validate-output --schema list
```

Expected: `ok` on stdout, exit code 0. If the shape ever drifts, the command exits non-zero and prints the first divergence.

For tools that want every schema at once (MCP servers, codegen), `ynh schema --all --format json` returns a manifest:

```bash
ynh schema --all --format json | jq '.schemas | keys'
```

Expected: an array of every embedded schema name (`"cli/list"`, `"cli/info"`, `"shared/harness"`, etc.).

See [Published JSON Schemas](../schema-cli.md) for the full contract — capability versioning, envelope shape, error vocabulary, and the workflow for adding a new schema.

## Clean up

```bash
ynh uninstall local/my-harness 2>/dev/null
rm -rf /tmp/ynh-tutorial
```

## What you learned

- `--format json` gives machine-readable JSON on stdout; `--format text` is the default
- The flag is space-separated only (`--format json`, not `--format=json`)
- `ynh paths --format json` emits a single object; `ynh ls --format json` emits an envelope object with a `harnesses` array
- Empty arrays are `[]`, never `null` or omitted
- Optional fields like `description` are omitted when unset, never serialised as `""`
- Pipe to `jq` for extraction — names, paths, counts, install status checks
- Errors in text mode go to stderr as plain `Error:` lines
- Errors in JSON mode go to stderr as a structured envelope: `{"error":{"code":"...","message":"..."}}`
- Stdout is always empty on error — scripts can check exit code and parse stderr
- `code` values are stable identifiers for scripting; `message` is for humans
- `YNH_HOME` changes all resolved paths — useful for testing and multi-environment setups
- These conventions apply to every command that supports `--format json`
- `ynh installed <name> --format json` exposes raw install provenance independently of `ynh info`
- `ynh schema <name>` and `ynh schema --all --format json` expose the published JSON Schemas; `ynd validate-output --schema <name>` confirms a captured response matches

## Next

[Sensors](sensors.md) — declare the observation surfaces a gate and a loop both consume.

The `--format json` pattern established here will appear on additional commands as structured output is added. See [Structured CLI Output](../cli-structured.md) for the full conventions.
