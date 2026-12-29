# ynh — Project Context

## What This Is

ynh is a harness template manager for AI coding assistants (Claude Code, OpenAI Codex, Cursor, GitHub Copilot, OpenCode). Resolves config, assembles vendor-specific layout, launches the vendor CLI as a child process and supervises it until the session ends.

## Agent Content

Everything this repository ships for agents is under `.agents/`:

| Path | What it is |
|---|---|
| `.agents/skills/ynh-guide/` | the one skill for people **using** ynh. The `ynh-guide` plugin (the manifests at the repository root) is this skill alone |
| `.agents/skills/` (the rest), `.agents/agents/`, `.agents/commands/`, `.agents/rules/` | for people **developing** ynh. The `ynh-dev` plugin is the whole `.agents/` folder |
| `.agents/harness/plugin.json` | the `ynh-dev` harness: all of the above, plus sensors, hooks, focuses and included skills |

The rules in `.agents/rules/` bind every change. Read `branching.md`, `pre-remote.md`,
`destructive-operations.md` and `go-standards.md` before you start.

`ynh-dev` includes third-party Go skills. Where `go-lang` or this repository's own
conventions disagree with `golang-patterns` or `golang-testing`, `go-lang` and the
repository win. Examples are the coverage target, whether to test private functions, the
`golangci-lint` config version, and `internal/` versus `pkg/`. The vetting record is
`.agents/harness/pinned-skills.md`.

## Two Binaries

- **`ynh`** (`cmd/ynh/`) — Harness manager: init, install, uninstall, update, run, ls, info, installed, schema, vendors, sources, paths, status, search, registry, backend, delegate, fork, include, focus, profile, hook, doctor, mcp, sensors, check, agent, image, prune, migrate, quarantine
- **`ynd`** (`cmd/ynd/`) — Developer tools: create, lint, validate, fmt, compress, inspect, export, compose, preview, diff, marketplace, migrate, validate-output, conformance

Both built by `make build`, released together via goreleaser (single `v*` tag).

## Build Commands

**Always use Make targets, not raw `go`/`golangci-lint` commands.** The Makefile wraps them with correct flags (race detection, coverage, ldflags, version injection).

```bash
make check              # every CI check needing no Docker or network: deps, format, lint, check-tidy, check-go-pin, check-spoolexporter-pin, test, build, check-artifacts, check-vendor-parity, check-marketplace, spec-vectors
make build              # build both binaries to bin/
make test               # all tests with race detection and coverage
make test FILE=./cmd/ynd  # test specific package
make lint               # golangci-lint
make format             # goimports + gofmt
make test-coverage          # tests with coverage profile + per-function report
make test-coverage FILE=./cmd/ynd  # coverage for specific package
make clean              # remove build artifacts and caches
make clean && make build  # fresh build (use when binary seems stale)
make check-artifacts    # ynd validate + ynd lint over .agents/ and .claude/
make check-vendor-parity # every vendor documented, assembles the same artifacts, stubbed in evals (needs jq)
make spec-vectors       # the specs' test vectors against the built ynh (ynd conformance)
make check-marketplace  # committed marketplace indexes agree with the plugin manifests (needs python3)
make scan-artifacts     # SkillSpector security scan of the same dirs (needs Docker)
make evals              # tutorial evals headless via claude (the release gate; costs model calls)
make vulncheck          # govulncheck over the Go code (needs network)
make conformance        # ynr conformance against ynh's telemetry (needs ynr and ynr-stub-vendor on PATH)
```

`scan-artifacts` is deliberately NOT part of `make check` — it needs Docker, and a
missing optional tool should not fail a contributor's build. CI runs the same gate
([eyelock/actions/skillspector](https://github.com/eyelock/actions/tree/develop/skillspector))
on every change to the harness artifacts. It scans every skill, plus `.agents/agents/`,
`.agents/rules/`, `.agents/commands/` and `.claude/` as units, from a pinned image
(`SKILLSPECTOR_IMAGE`).

Findings are triaged by hand into `.skillspector-baseline.yaml`. Every suppression
needs a scoped `path:` and a written `reason:` — never a bare rule id, which would
silence the whole rule family repo-wide.

`skillspector scan` exits 0 for anything scoring 50 or below, whatever it found,
so the gate takes its verdict from the SARIF: any finding the baseline does not
suppress fails, and a scan that did not complete fails too. A full scan warns
about baseline rules that no longer suppress anything; delete those.

CI sends code scanning only the findings the baseline does not suppress, so an
accepted finding opens no alert there.

`make vulncheck` is also outside `make check`, for a different reason: it
queries a live vulnerability database, so an unchanged tree can pass today and
fail tomorrow, and a non-deterministic step does not belong in the check people
run before pushing. `.github/workflows/vulncheck.yml` gates every PR and runs
nightly. A standard-library advisory is fixed by the `toolchain` directive in
`go.mod`, not by a dependency bump. The Docker image does not read that
directive (the golang images set `GOTOOLCHAIN=local`): its Go is the
Dockerfile's `ARG GO_VERSION`, so a toolchain bump moves `GO_VERSION` with it,
and `make check-go-pin` (part of `make check`, and a CI step) fails when they
differ.

`make conformance` is outside `make check` too: it needs `ynr` and
`ynr-stub-vendor` on your PATH, which CI downloads from a pinned,
checksum-verified ynr release, and a missing optional tool should not fail a
contributor's build. It runs the scenarios in `.ynr/conformance.yaml` against
`bin/ynh` and the stub vendor, so it needs no model and no secret. CI's
Conformance job runs it on every PR. See the Conformance section of
`docs/telemetry.md`.

**Do not use:** `go build ./...`, `go test ./...`, `golangci-lint run` directly. They miss flags, ldflags, or tool paths that the Makefile provides.

## Architecture & Code Patterns

Read `.github/CONTRIBUTING.md` — it has the full architecture, package structure, vendor adapter guide, testing patterns, and test matrix. Don't duplicate it here.

## ynd-Specific Patterns

- **LLM mocking**: `queryLLMFunc` in `cmd/ynd/llm.go` — replaceable function variable for tests
- **Prompt mocking**: `promptActionFunc` / `promptInputFunc` in `cmd/ynd/inspect.go` — replaceable for stdin-dependent tests
- **Backup system**: `~/.ynd/backups/` mirroring absolute paths. Override with `YND_BACKUP_DIR` in tests
- **Vendor-aware output**: `ynd inspect` writes to `.{vendor}/` by default, override with `-o`

## Artifact Format

Follows the [Agent Skills](https://agentskills.io) open standard. See `docs/skills-standard.md` for spec details and known issues (especially: don't use `compatibility`, `license`, or `metadata` frontmatter in harness skills — Claude Code's plugin loader demotes them).

## Key Files

| File | Purpose |
|------|---------|
| `.github/CONTRIBUTING.md` | Architecture, code patterns, vendor adapters, test matrix |
| `.goreleaser.yml` | Release config (both binaries, brew tap) |
| `.github/workflows/release.yml` | Tag-triggered release |
| `docs/tutorial/` | Progressive tutorials, run in sequence for the happy path |
| `docs/tutorial/manual-test-plan.md` | Manual verification for `ynh` and `ynd`: edge cases the tutorials do not cover |
| `docs/skills-standard.md` | Agent Skills spec, cross-platform compat, known issues |
| `docs/ynd.md` | ynd command reference |

## Local notes and plans

Planning documents, review write-ups and session scratch material go in
`.claude/plans/`, which is gitignored. **Do not commit them**, and do not leave
them loose at `.claude/` root. That directory holds Claude Code's settings for this
repository and nothing else.

Anything worth keeping from a review becomes a GitHub issue, not a file. A
findings document in the repo goes stale the moment someone fixes half of it,
and nothing tells you which half.

Note that `ynd lint` currently walks gitignored paths (#290), so local notes
under `.claude/plans/` are still linted by `make check` until that is fixed.

## Verify Before Push

**NEVER push to remote without full local verification first.** The workflow is always:

1. Make the fix
2. Run the full verification locally (`make check`, `/evals`, whatever caught the issue)
3. Confirm the fix actually resolves the problem — don't assume
4. Only then: commit, push, create PR

This applies to everything — code, docs, tutorials. Pushing a fix that hasn't been locally verified is not acceptable. Multiple follow-up fix PRs for the same issue is unprofessional.

**Never push directly to main.** Always use a PR branch.

## Code Conventions

- Go 1.26+, standard library by default. A few direct dependencies, each
  deliberate: `santhosh-tekuri/jsonschema/v6` (JSON Schema draft 2020-12 is
  not in the standard library and hand-rolling a validator for the published
  schemas would be worse), `golang.org/x/text`, `golang.org/x/term` (terminal-width detection for
  `ynh ls`: the standard library has no portable way to ask), and the OpenTelemetry Go SDK
  with ynr's spool exporter, `github.com/eyelock/ynr/spoolexporter` (ynr's
  instrumentation contract requires both for `ynh agent run` telemetry; not
  the SDK's OTLP exporters, which bring in gRPC). **Do not add
  another without a reason of that weight**: no frameworks, no CLI libraries,
  no assertion packages. `go mod tidy -diff` is enforced in CI.
- Errors returned, not panicked. Wrap: `fmt.Errorf("context: %w", err)`
- Standard `testing` package, `t.TempDir()`, `t.Setenv()` for isolation
- errcheck is strict — all returned errors must be checked
- Coverage target: 90%+ on testable code

## Capability-Bump Rule

`config.CapabilitiesVersion` is the wire-protocol version every structured response carries. Bump it when consumers must adapt. Do not bump it for additive changes.

**Bumps `CapabilitiesVersion`:**
- Removing a field from any structured response
- Renaming a field
- Changing a field's type
- Narrowing a type (e.g. `string` → `enum`)
- Tightening an enum (removing a member)
- Making an optional field required
- Changing the meaning of an existing field value

**Does NOT bump:**
- Adding an optional field
- Adding a new enum member to an open-set enum (consumers MUST tolerate unknowns per `docs/cli-structured.md`)
- Adding a new schema entirely
- Relaxing a constraint

Any change that bumps capabilities MUST also update goldens under `test/golden/<command>.json` and the relevant schema under `docs/schema/cli/`.

## Environment Variables

| Variable | Default | Used by |
|----------|---------|---------|
| `YNH_HOME` | `~/.ynh` | ynh |
| `YNH_VENDOR` | _(none)_ | ynh run, ynh agent run, ynd preview/export/create/compress/inspect/marketplace — fallback for `-v` flag |
| `YNH_PROFILE` | _(none)_ | ynh run, ynh agent run (only with --harness, not on --resume), ynd preview/export/diff — fallback for `--profile` flag |
| `YNH_HARNESS` | _(none)_ | ynd preview/export/diff/validate/lint/fmt — fallback for `--harness` flag |
| `YNH_YES` | _(none)_ | ynd compress/inspect — fallback for `-y` flag |
| `CI` | _(none)_ | ynd compress/inspect — lowest priority skip-confirm |
| `YND_BACKUP_DIR` | `~/.ynd/backups` | ynd compress |
| `YNH_HARNESS_DIR` | _(set by ynh)_ | exported to `command` sensors and `version_command`, so a harness can address a script it ships |
| `YNR_SPOOL` | _(none)_ | ynh agent run: spool folder for telemetry; see `docs/telemetry.md` |
| `XDG_STATE_HOME` | `~/.local/state` | ynh agent run: telemetry goes to `$XDG_STATE_HOME/ynr/spool/local` when that folder exists |
| `TRACEPARENT` / `TRACESTATE` | _(none)_ | ynh agent run: the trace the run joins |
| `OTEL_EXPORTER_OTLP_*` | _(none)_ | ynh agent run: an OTLP endpoint wins over the spool; not exported yet, so it turns telemetry off with a note |
| `YNH_WORKSPACE_ROOTS` | _(none)_ | ynh run, ynh agent run: colon-separated allow-list of folders a harness may be granted as workspace folders; replaces `workspace_roots` in config.json for the run; see `docs/workspace.md` |
| `OTEL_SDK_DISABLED` | _(unset)_ | ynh run, ynh agent run: `true` (case-insensitive) turns ynh's telemetry and the relay off, a standing relay endpoint included; see `docs/telemetry.md` |
| `YNH_TELEMETRY_RELAY` | _(off)_ | ynh run, ynh agent run: fallback for `--telemetry-relay`, over `telemetry_relay` in config.json; starts `ynr relay` for the vendor's own telemetry (Claude Code, Copilot CLI, Codex and OpenCode under `ynh run`; Claude Code, Codex and OpenCode under `ynh agent run`); see `docs/telemetry.md` |
