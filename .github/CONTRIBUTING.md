# Contributing to ynh

## Design Stance

These principles constrain what gets accepted into ynh. Read them before proposing a feature; they explain why some natural-looking ideas are out of scope.

- **Declarative-first.** Manifests describe; they do not execute. Proposals that require ynh to run code at agent runtime, mutate state mid-session, or own the agent loop belong in a runtime project, not here.
- **Vendor-neutral.** Every feature must translate cleanly into every supported vendor. A capability that exists in only one vendor either gets a portable abstraction or stays out.
- **Restraint over richness.** The canonical hook vocabulary, the freeform sensor `format` string, the absence of a `passed` boolean on `ynh sensors run` — these are not gaps. They are deliberate refusals to take on responsibility that belongs to the layer above (the loop driver) or below (the vendor runtime).
- **Structure where the layer above needs to discover.** When an external consumer needs to know about something — a sensor, a focus, a hook event — it goes in the manifest as structured data with CLI discovery. When the *agent* needs to know about something, it goes in `instructions.md` as prose. The two channels are complementary.

See [Harness Engineering §"Design Stance"](../docs/harness-engineering.md#design-stance--declarative-first-vendor-neutral) for the user-facing version of this rationale.

## Architecture

ynh is a packaging and distribution tool. It does not own the agent: the AI vendor CLI (Claude, Codex, Cursor, Copilot, OpenCode) handles all interaction. ynh's job is to resolve, assemble, and launch, and it stays alive as the vendor CLI's parent for the whole session (supervising it, keeping telemetry and the run directory's lock).

### Core Flow

```
.agents/harness/plugin.json → resolve Git includes → assemble vendor config → launch vendor CLI
```

1. **Detect** the harness format and load its manifest (`internal/harness/`, `internal/plugin/`)
2. **Resolve** Git includes by cloning/caching repos (`internal/resolver/`)
3. **Assemble** a staging directory with vendor-specific layout (`internal/assembler/`)
4. **Launch** the vendor CLI, adapting to each vendor's capabilities (`internal/vendor/`)

### Package Structure

```
cmd/ynh/                  CLI entry point: harness template manager (init, install, uninstall, update, run, ls, info, installed, schema, vendors, sources, paths, status, search, registry, backend, delegate, fork, include, focus, profile, hook, doctor, mcp, sensors, check, agent, image, prune, migrate, quarantine)
cmd/ynd/                  CLI entry point: developer tools (create, lint, validate, fmt, compress, export, marketplace, inspect, preview, diff)
internal/
  config/                 Global config (~/.ynh/) and path management
  harness/                Harness loading, name validation, namespaced storage
  migration/              Format migration filter chain (see Migration Chain below)
  plugin/                 Harness manifest types (.agents/harness/plugin.json, marketplace.json)
  resolver/               Git clone, cache, and content extraction
  assembler/              Build vendor config dir from resolved content
  exporter/               Produce vendor-native plugin dirs from harness definitions
  marketplace/            Generate marketplace indexes from sets of harnesses/plugins
  namespace/              @ syntax parsing, URL → namespace derivation, FS name encoding
  registry/               Registry discovery: fetch, search, lookup across Git-hosted indexes
  symlink/                Symlink transaction log (~/.ynh/symlinks.json)
  telemetry/              OpenTelemetry for `ynh agent run`: destination, run span and events (docs/telemetry.md)
  vendor/                 Vendor adapter interface and implementations
    adapter.go            Interface definition + registry
    claude.go             Claude Code adapter (child process with --plugin-dir)
    codex.go              OpenAI Codex adapter (child process + symlinks)
    copilot.go            GitHub Copilot CLI adapter (child process with --plugin-dir)
    cursor.go             Cursor adapter (child process + symlinks)
    opencode.go           OpenCode 2.x adapter (child process of `opencode --standalone` with OPENCODE_CONFIG_DIR)
    symlinks.go           Shared symlink install/clean helpers
    process.go            Child process management with signal forwarding
    toml.go               Minimal TOML emitter for Codex MCP config
testdata/                 Test fixtures
docs/                     User guide (GitHub Pages)
```

### Key Design Decisions

**No build system on content.** Skills, agents, rules, and commands are standard-format files. ynh never transforms or wraps them. A skill from skills.sh works as-is.

**Vendor is a deployment concern, not a content concern.** Harnesses define what artifacts to include. The vendor adapter decides where to put them and how to launch. Each vendor's adapter, one file implementing the `Adapter` interface, carries most of its behaviour, but adding a vendor touches more than that file: see [Vendor Adapters](#vendor-adapters).

**Git is the package manager.** No npm, no custom registry. Content lives in Git repos, versioned with Git tags, cached locally by hash.

**Harnesses compose from any source.** A harness can embed its own artifacts and pull from any number of Git repos. The `path` field supports monorepos.

**Vendor-adaptive launch.** Each vendor gets the strategy that matches its capabilities. Claude supports `--plugin-dir`, and OpenCode loads a config directory named by `OPENCODE_CONFIG_DIR`, so ynh needs no symlinks for them. Codex and Cursor lack native plugin loading: Codex reads the harness through inline `-c` overrides, a Cursor run starts in your project without the harness's files, and symlinks are planted only by `--install`. Every vendor CLI runs as a supervised child process of ynh, with signal forwarding. This pragmatic split avoids forcing a lowest-common-denominator approach.

**Single manifest.** Harnesses use a single `plugin.json` inside `.agents/harness/` as their manifest: all config (identity, includes, hooks, MCP servers, profiles) lives in one place. The directory was `.ynh-plugin/` before it moved under `.agents/`; ynh no longer reads it (#404), and nothing creates it. `internal/plugin` knows only `PluginDir`; `LegacyPluginDir` exists for the migrator. `migration.ManifestDirMigrator` is the one place the old layout is understood, and it is in `FormatChain`, which every load runs first: in a tree ynh owns (an install under `~/.ynh/harnesses/` or a git clone under `~/.ynh/cache/`) it renames `.ynh-plugin/` to `.agents/harness/`, so a remote source that has not moved keeps working; in any other tree it returns an error naming `ynd migrate`, and a tree with both layouts (or a symlink) is an error in every tree. Only `ynd migrate` (`MigrateChain`) renames a tree the user owns, never as a side effect of reading (#406). `ynd validate` and `ynd preview` ask `migration.LegacyManifestDir` for the same answer. `resolver.EnsureRepo` resets a clone and runs `git clean` after every fetch because ynh may have renamed its manifest directory, which git would otherwise refuse to check out over. `ynh update` replaces an install with a fresh copy of its source (`replaceInstalledCopy`), so nothing moved or deleted upstream stays behind. Every reader and writer goes through the path helpers (`PluginPath`, `InstalledPath`, `MarketplacePath`, `HarnessRoot`) rather than joining the directory name by hand. Do not confuse `LegacyPluginDir` with `IsClaudePluginDir`, which detects the unsupported `.claude-plugin/plugin.json` layout.

**Migration via filter chain.** All backward compatibility lives in `internal/migration/`. Each migration is one struct implementing `Migrator` — its own `Applies` conditions and `Run` transform. Loaders call the chain once before reading; they never branch on old formats themselves. Removing support for a legacy format means deleting that one file and unregistering the struct. No other code changes.

## Harness Identity

Every installed harness has exactly one identity form: a path-shaped, host-prefixed **canonical id**. There is no fallback path; every code path that accepts a user-typed harness reference goes through the same lexical classifier and rejects everything else. This section codifies the rules so the next contributor doesn't accidentally re-introduce a bare-name fallback "for backwards compat" — the whole point of schema 2 is that those branches don't exist.

### The classification rule

`internal/namespace.Classify(ref)` is the single entry point. It returns `RefPath` / `RefID` / `RefInvalid`:

| Ref shape | Classification | Examples |
|---|---|---|
| Starts with `./`, `../`, `/`, `~/`, drive-letter | `RefPath` | `./planner`, `~/work/planner`, `/abs/path` |
| Slash-bearing, no path prefix, no `@` | `RefID` | `github.com/eyelock/assistants/planner`, `local/planner` |
| Anything else | `RefInvalid` | `planner` (bare), `planner@eyelock/assistants` (legacy `@`-form), `id@v1` (version pin slot, reserved) |

Classify is purely lexical — no `os.Stat`, no heuristic, no fallback. If you find yourself adding "if not found as id, try as bare name" anywhere outside `internal/migration/`, that's a regression of this rule.

### The "no fallback in code paths" contract

PR-canonical-3 deliberately removed every bare-name lookup from the resolver. `harness.LoadQualified` calls `LoadByID` directly when given a `RefID` and returns `BadRefError` for everything else. `harness.ResolveEditTarget` does the same. Under schema 2 there's exactly one valid ref shape per kind.

**Rules for adding a new ref-accepting command:**

1. Take the user input verbatim.
2. Call `namespace.Classify` once.
3. Switch on the result. `RefPath` → resolve via filesystem. `RefID` → call `harness.LoadByID`. `RefInvalid` → return `harness.BadRefError(ref)` unchanged.
4. Do not invent a new ref form. Do not accept "bare name as fallback."
5. If a downstream library you call wants to look something up by bare name, that library is wrong; convert to a canonical id at the boundary.

### Migration is the only place legacy is touched

`internal/migration/canonicalid.go` runs **once** on schema-1 homes via the auto-migration gate in `cmd/ynh/main.go`. It walks `~/.ynh/installed/`, `~/.ynh/harnesses/`, and `~/.ynh/bin/` exactly once, rewrites everything to schema 2, and stamps `~/.ynh/.schema-version`. After that, the rest of the codebase has no memory that legacy forms ever existed.

When you encounter pre-schema-2 layout in a non-migration code path: that's a bug. Fix the bug by reaching schema 2 before the read, not by teaching the reader about both formats.

### On-disk encoding

Canonical ids contain `/`, which is not a filesystem-safe character. The transliteration is mechanical:

| Layer | Form |
|---|---|
| User-typed at CLI / JSON envelope | `github.com/eyelock/assistants/planner` |
| Pointer file path | `~/.ynh/installed/github.com--eyelock--assistants--planner.json` |
| Tree-shaped install dir | `~/.ynh/harnesses/github.com--eyelock--assistants--planner/` |
| `installed.json` `id` field | `github.com/eyelock/assistants/planner` (canonical, never `--`-form) |

`namespace.IDToFSName` and `FSNameToID` are the two adapters between these forms. Users never type `--` on the CLI; ynh never accepts it as input. The transliteration is a one-direction encoding for filesystem safety, same way npm stores `@scope/pkg` under `node_modules/@scope/pkg/`.

### Reserved prefixes

- `local/` — installs that have no remote source (local paths, forks, `--url` aliases). The fork command defaults `--as` to `local/<source-name>`. The CLI accepts `local/<name>` as an id but **rejects it as an install source** (`ynh install local/foo` is an error pointing at "use a filesystem path").
- `<host-with-dot>/<...>` — registry / Git-URL-derived ids. The host segment must contain a `.` (else it's not a real hostname); the next two segments are org and repo.

### Install topologies

An installed harness lives on disk in one of two shapes. The shape is chosen at install time from the source kind, recorded in `installed.json.source_type`, and is the single source of truth for both reads (LoadByID) and writes (ResolveEditTarget) — they always resolve to the same directory, so the include/delegate edits a user makes are always visible to `ynh run`.

| Topology | `source_type` | Created by | On-disk shape | Reads & writes go to |
|---|---|---|---|---|
| **Pointer-form** | `local`, `source` | `ynh install /path`, `ynh install <name>` (sources: entry), `ynh fork` | A single pointer file at `~/.ynh/installed/<id-fsname>.json` carrying both the registration (id, name) and the full provenance (ref, sha, path, namespace, registry_name, forked_from, resolved). No content is copied. | The user's source tree at `installed.json.source`. |
| **Tree-form** | `git`, `registry` | `ynh install <git-url>`, `ynh install <name>` (registry) | Content copy at `~/.ynh/harnesses/<id-fsname>/` plus a sibling `.agents/harness/installed.json` with the provenance. | The copy under HarnessesDir. |

The single classifier `harness.IsLocalSource(ins *plugin.InstalledJSON)` discriminates the two — every code path that needs to choose "consult the user's source tree" vs "consult the install copy" routes through it. See `internal/harness/topology.go`.

**Why two topologies, not one:** remote installs need a local copy (we can't run `ynh run` if the network is down); local installs already have a local copy (the user's working tree), and any second copy is just drift waiting to happen. The split keeps remote installs self-contained while keeping local installs honest about where the canonical source is.

**Why no `installed.json` in the user's source tree:** for pointer-form installs, the provenance record is ynh-owned state — it has no business being in the user's git repository. The pointer file is the home for that data. Prior schemas left a `.agents/harness/installed.json` in the source tree; the schema-3 migration absorbs and removes it.

### Schema version contract

`~/.ynh/.schema-version` records the on-disk format version. Absent file means **schema 1** (legacy / pre-migration). Content `2` means canonical-id layout. Content `3` means pointer-form local installs (see above).

The `ynh ls` and `ynh info` JSON envelopes carry `schema_version` as a **dynamic** field (read from disk via `migration.ReadSchemaVersion(home)`, not the static `config.SchemaVersion` constant). Consumers like a structured consumer gate their behaviour on this — never on `capabilities`, which is a separate wire-contract version.

**When bumping the schema version:** add a new migration step in `internal/migration/` (one file per schema version — see `local_install_collapse.go` for the schema-3 example), make it write the literal new version at the end of its work (not `CurrentSchemaVersion` — that constant moves), bump `migration.CurrentSchemaVersion`, chain it into `autoMigrate` and `cmdMigrateTo` so a home at any older schema migrates through every step in order, and write tests for both the legacy → new round-trip and idempotent re-runs. The auto-migration gate runs on first invocation against a stale home; do not accept stale-home reads anywhere else.

## Versioning & Identifiers

ynh inherits the **git-as-package-manager** model from Claude Code's plugin marketplace: identity is a git ref, optionally anchored to a commit SHA. There is no semver-style version resolver. Several version-shaped fields exist in the schema; only some are load-bearing. The next contributor will be tempted to wire the cosmetic ones into resolution — don't.

### The four identifiers

| Identifier | Where | Load-bearing? |
|---|---|---|
| `marketplace.json` `harnesses[].version` | Registry / marketplace metadata | **No.** Cosmetic label, surfaced in `ynh search` output only. Never consulted at install or update time. |
| `source.ref` (branch, tag, or SHA string) | Marketplace `RemoteSource`, registry `Entry`, `installed.json` | **Yes — primary.** Drives `git fetch` / `git checkout`. Whatever string is here is what the user is tracking. |
| `source.sha` (40-char commit) | Marketplace `RemoteSource`, registry `Entry`, `installed.json` | **Yes — optional integrity pin.** When set alongside `ref`, install verifies the fetched HEAD matches and aborts on mismatch (`cmd/ynh/install_helpers.go:verifyResolvedSHA`). |
| `plugin.json` `version` | Harness's own manifest | Cosmetic, surfaced as `version_installed` in `ynh ls`. Authored by the harness, decoupled from any registry's `version` field. |

### The contract: ref is primary, sha is an optional pin

`ref` is the user's stated intent ("track `v1.0`", "track `develop`", "stay on this exact commit"). `sha`, when present, is a belt-and-braces check that the fetched bytes are the bytes the registry author signed off on. Three legitimate combinations:

| `ref` | `sha` | Behaviour |
|---|---|---|
| `"v1.0"` | _empty_ | Fetch the tag. Tracks tag updates. (Tag rewrites silently honoured.) |
| `"v1.0"` | `"abc123…"` | Fetch the tag. Verify HEAD == sha. Abort if mismatch — protects against tag rewrites and tampering. |
| `"abc123…"` (full SHA) | _empty_ | Fetch by SHA. Immutable. (Resolver mode 3, `cloneAtSHA`.) |

The third row is the "I don't trust the registry to keep tags stable" mode. The second is the standard published-release mode. The first is the lightweight mode for internal/developer registries.

### Don't add a `--version` flag

`ynh install` and `ynh delegate add` accept `--ref` and `--sha`; they do not accept `--version`. Adding a `--version` flag would imply ynh has a version resolver, which it does not. If a user wants "version 1.0," they pin `--ref v1.0`. Mapping a semver request to a ref is the registry's job, not ynh's.

The cosmetic `marketplace.json` `version` field is a known wart kept for display compatibility. It is not a roadmap signal that resolution-by-version is coming. If you find yourself reading `entry.Version` in resolver code, that's the regression this section exists to prevent.

### Guidance for downstream consumers

Tools that compose ynh harnesses (delegate sheets, dashboards, CI integrations) should follow the same model:

1. Default to `installed.json.ref` when proposing a delegate or include — that's the user's stated intent at install time.
2. Offer `installed.json.sha` as an opt-in **integrity pin** (typically a checkbox: "pin to exact commit"), not as the default.
3. Don't use the cosmetic `version` field for anything other than display.

The user-facing version of this guidance lives in [`docs/marketplace.md` § Pinning: refs and SHAs](../docs/marketplace.md#pinning-refs-and-shas).

## Technologies

- **Go 1.26+** - single binary, no runtime dependencies
- **OpenTelemetry Go SDK** - telemetry from `ynh agent run` only (API, trace and log SDKs; no OTLP exporters), written to ynr's spool by `github.com/eyelock/ynr/spoolexporter`
- **Git** - content resolution, caching, versioning
- **JSON** - all configuration (harness manifests, global config)

## Development Setup

```bash
# Prerequisites + dev tools (Go, linter, formatter, jq); checks python3 is present
make deps

# Build and install binaries to ~/.ynh/bin/
make install

# Run all tests
make test

# Run tests for a specific package
make test FILE=./cmd/ynh
make test FILE=./cmd/ynd

# Format code
make format

# Lint
make lint

# Every CI check needing no Docker or network (deps, format, lint, check-tidy,
# check-go-pin, check-spoolexporter-pin, test, build, check-artifacts, check-vendor-parity, check-marketplace)
make check

# E2E suite (runs on every PR in CI; not part of `make check`)
make e2e
```

### E2E test suite

`make e2e` runs an end-to-end test suite (~150 tests, ~30s wallclock) that exercises both binaries against fixtures each test builds in its own temp dir. Tests live in `test/e2e/` behind the `e2e` build tag and are **not** part of `make check` or `make test`.

**What the suite locks:**

- Every documented entry point on `ynh` and `ynd` (init, install, uninstall, update, run, ls, info, installed, schema, vendors, sources, paths, status, search, registry, backend, delegate, fork, include, focus, profile, hook, doctor, mcp, sensors, check, agent, image, prune, migrate, quarantine; create, lint, validate, fmt, compress, inspect, export, compose, preview, diff, marketplace, migrate, validate-output, conformance)
- The Claude, Codex and Cursor adapters end-to-end (Copilot only for its exported MCP file and `--resume`; OpenCode is not in the matrix yet): instructions files, hooks (with matchers + per-vendor event remapping), MCP servers (command + URL forms, env passthrough)
- Profile + focus resolution (hook replace + inherit, MCP deep-merge, mutex/unknown errors)
- Schema/security guards (path traversal, --ref + local, fork update, duplicate sources)
- JSON error envelope, override semantics (harness AGENTS.md beats include's), symlink stability across reinstall
- Local file:// registry support (registry add → search → install with namespace collision handling)

The suite runs on every pull request and gates releases. It takes under a minute on CI, so it needs no subset, and a PR that breaks it is red before merge:

| Trigger | Behaviour |
|---------|-----------|
| PR opened/updated, any base (including `develop`) | The `E2E Suite` job in `.github/workflows/ci.yml` runs when code changes, and `All Clear`, the required check, needs it |
| PR opened/updated targeting `main` | E2E must pass before merge (`.github/workflows/e2e.yml`) |
| Push to `develop` | `e2e.yml` reports on every merge, so a break is attributed to one merge |
| Tag push `v*` | E2E runs as part of `release.yml`, blocking `goreleaser` |
| Manual `workflow_dispatch` | Ad-hoc "is develop healthy?" check before opening release PR |

The suite drops the `YNH_*` variables of the shell that runs it, all but `YNH_E2E_LIVE` (`test/e2e/main_test.go`), so `make e2e` can be run from inside a ynh session. A test that needs one of them sets it itself.

The suite needs no network. Harness fixtures are written into a git repository in the test's temp dir (`test/e2e/fixtures.go`) and served from a bare copy over `file://`, so includes, delegates and git installs fetch from it and a flaky connection cannot fail the run. A test that needs another commit adds one to that repository.

**Live smoke test.** `TestSmoke_LiveAssistants` installs real harnesses from `github.com/eyelock/assistants`, so it is the one test that has to reach GitHub. It is skipped unless `YNH_E2E_LIVE=1` is set; the release workflow sets it, so a broken upstream still blocks a release:

```bash
YNH_E2E_LIVE=1 make e2e
```

The trigger table above is the full trigger model; the coverage is the list of areas at the top of this section.

### Testing Unreleased ynh Against Downstream Tooling

Downstream consumers (for example) gate on `ynh`'s wire-contract version, exposed as `capabilities` in `ynh version --format json`. Unlike `version` (release tag, injected via ldflags), `capabilities` is a source constant in `internal/config/config.go` — `make install` produces a developer build that honestly reports whatever contract the current branch implements.

To test a branch against downstream tooling without cutting a release:

```bash
# From this repo — build and install to ~/.ynh/bin/
make install

# Verify the contract
ynh version --format json
# {"version": "dev-<branch>-<sha>", "capabilities": "0.x.y"}

# Downstream tooling on PATH now sees the dev build
```

Bump `CapabilitiesVersion` (`internal/config/config.go`) whenever you change a JSON shape, command name, or manifest field that downstream code decodes or depends on. Do **not** bump it for internal refactors, bug fixes, or additive fields that older clients can safely ignore. Distinct from `SchemaVersion`, which is the on-disk format version of `~/.ynh` (see Harness Identity § Schema version contract); they bump independently.

### Two Binaries

The project produces two binaries:

- **`ynh`** (`cmd/ynh/`) - Harness manager for end users. Install, run, update, uninstall, search registries, and manage registry sources.
- **`ynd`** (`cmd/ynd/`) - Developer tools for harness authors. Scaffold, lint, validate, format, compress, inspect, export vendor-native plugins, and build marketplace indexes. LLM-powered commands (compress, inspect) delegate to vendor CLIs on PATH.

Both are built by `make build`, installed by `make install`, and released via goreleaser (single tag, both binaries, synced versions). They share `internal/config` for version injection but are otherwise independent.

### ynd Internals

ynd is self-contained in `cmd/ynd/` with its own command routing, file discovery, and signal scanning. Key patterns:

- **LLM integration** (`llm.go`): Compress and inspect shell out to vendor CLIs (claude, codex, cursor, copilot) via `queryLLM()`; OpenCode is deliberately absent, since no argument turns its tools off. `llmVendors` holds each vendor's one-shot arguments; the binary is the vendor adapter's `CLIName`, never a literal. Auto-detection tries each vendor's CLI on PATH in that order.
- **Signal scanning** (`inspect.go`): Discovers project files by category (build, test, CI, lint, config) to provide context for LLM analysis.
- **Backup system** (`compress.go`): Backups are stored in `~/.ynd/backups/` mirroring the absolute file path. Override with `YND_BACKUP_DIR` env var (used in tests).
- **Vendor-aware output** (`inspect.go`): Inspect writes artifacts to `.{vendor}/` by default (e.g., `.claude/skills/`). Override with `-o`. Discovery searches both project root and all vendor dirs.
- **Export** (`export.go`): Produces vendor-native plugin directories from harness definitions. Resolves includes, applies pick filtering, generates vendor manifests. Supports per-vendor and merged output modes.
- **Marketplace** (`marketplace.go`): Writes each vendor's `marketplace.json` index from the registry index, building no content.

### Exporter

The exporter (`internal/exporter/`) takes the same inputs as the assembler but produces distributable, vendor-native plugin directories instead of runtime config.

**Key differences from assembler:**
- Output goes to plugin root (not inside `ConfigDir`)
- Generates vendor-specific manifests (`.claude-plugin/plugin.json`, `.cursor-plugin/plugin.json`, `.codex-plugin/plugin.json`)
- Codex export puts `skills/` at the plugin root (different from runtime `.codex/`)
- Supports merged mode (every selected vendor's manifest in one directory, Codex included)

The exporter reuses `assembler.CopyPicked`, `CopyAllArtifacts`, `CopyFile`, and `BuildDelegateAgent` for content operations but owns its own layout decisions per vendor.

### Registry

The registry system (`internal/registry/`) enables harness discovery from Git-hosted indexes. A registry is a Git repo with a `.agents/harness/marketplace.json` at its root. Registries are configured in `~/.ynh/config.json` and fetched/cached via `resolver.EnsureRepo`.

The install command uses a 6-rule disambiguation chain: local path → SSH URL → HTTPS URL → `name@org/repo` → Git shorthand (host-qualified only; a host-less `a/b` not on disk is a missing-local-path error) → plain name registry search. See `cmd/ynh/install_resolve.go`.

### Migration Chain

All backward compatibility lives in `internal/migration/`. The pattern:

```go
type Migrator interface {
    Applies(dir string) bool  // check conditions — should this run?
    Run(dir string) error     // perform the transform
    Description() string      // user-facing label for what was migrated
}

type Chain []Migrator

func (c Chain) Run(dir string) ([]string, error)  // returns descriptions of applied migrations
```

**Adding a migration:** create one file in `internal/migration/`, implement `Migrator`, add it to `FormatChain()` and `MigrateChain()`.

**Removing a migration:** delete the file and remove the struct from the chains. No other code changes: loaders never branch on old formats directly.

**Which trees a migrator may rewrite:** only `MigrateChain()`, run by `ynd migrate` behind its confirmation, rewrites a tree ynh did not install. `FormatChain()`, which every read command runs, rewrites only installs under `~/.ynh/harnesses/` (`insideHarnessesDir`). A format that has no read fallback (`.harness.json`, `registry.json`) makes `FormatChain()` return an error naming `ynd migrate <dir>` instead (#406). Keep each decision a pure predicate, per `.agents/rules/destructive-operations.md`.

**Rule:** loaders (`internal/plugin`, `internal/registry`, `internal/harness`) call the migration chain before reading. They assume the new format. Legacy detection logic lives only in `Applies()` methods inside `internal/migration/`.

## Code Patterns

### Vendor Adapters

Each vendor is an adapter, `internal/vendor/<name>.go`, that implements the `Adapter` interface and self-registers via `init()`. The adapter file is not the whole job. A new vendor also declares its hook events, its hook timeout field (or why it has none), its session-start context and its workspace flag (or why it has none), adds itself to the per-vendor tables in `internal/vendor/` that read those declarations, and needs the schema, the Docker image, the parity checks, tests and the docs that list vendors. The [`add-vendor-adapter`](../.agents/skills/add-vendor-adapter/SKILL.md) skill is the checklist for all of it; this section covers only the interface and the two launch patterns.

**Interface** (`internal/vendor/adapter.go`):

```go
type Adapter interface {
	Name() string
	DisplayName() string
	CLIName() string
	ConfigDir() string
	ArtifactDirs() map[string]string
	InstructionsFile() string
	NeedsSymlinks() bool
	Install(stagingDir string, projectDir string) ([]SymlinkEntry, error)
	Clean(entries []SymlinkEntry) error
	LaunchInteractive(configPath string, extraArgs []string) error
	LaunchNonInteractive(configPath string, prompt string, extraArgs []string) error
	LaunchWithInitialPrompt(configPath string, prompt string, extraArgs []string) error
	SupportsResume() bool
	ResolveLastSession(cwd string, notBefore time.Time) (string, error)
	LaunchResume(configPath string, sessionID string, prompt string, interactive bool, extraArgs []string) error
	IsolateMCP(configPath string) (args []string, warning string)
	GenerateSystemPrompt(content []byte) map[string][]byte
	ApplyRuntimeInstructions(runDir, text string) ([]string, error)
	GenerateHookConfig(hooks map[string][]plugin.HookEntry) (map[string][]byte, error)
	GenerateMCPConfig(servers map[string]plugin.MCPServer) (map[string][]byte, error)
	GeneratePluginManifest(hj *plugin.HarnessJSON, outputDir string) (map[string][]byte, error)
	PluginManifestDir() string
	ExportArtifactDirs() map[string]string
	SupportsExportDelegates() bool
	SupportsNativeSubagents() bool
	MarketplaceManifestDir() string
	GenerateMarketplaceIndex(cfg MarketplaceIndexConfig, plugins []MarketplacePluginInfo) ([]byte, error)
	AgentPluginLayout() AgentPluginLayout
}
```

**28 methods.** Regenerated from `internal/vendor/adapter.go`; that
declaration is the only authority. This copy has drifted before: it read 10,
11 and 18 methods in three different places while the interface had 24, which
hid the entire resume subsystem from anyone writing a new adapter, and later
read 25, without `AgentPluginLayout` and with an old `LaunchResume`
signature, while the interface had 26, and then 26 without `IsolateMCP` while
it had 27.

**Consumer-side narrow interfaces.** Packages that consume adapters define their own interfaces covering only the methods they need:

- `assembler.LayoutProvider` — `ConfigDir()`, `ArtifactDirs()`, `InstructionsFile()`
- `exporter.VendorExporter` — generation methods needed for export
- `exporter.SystemPromptGenerator` — `GenerateSystemPrompt()` only

This follows the "accept interfaces, return structs" principle and keeps coupling minimal.

**One launch pattern exists:** every vendor CLI runs as a child process of ynh, which stays alive as its parent for the whole session. Use `execVendor` (or `runChildProcess` when you build the `exec.Cmd` yourself); it forwards SIGTERM and SIGHUP, lets the terminal deliver SIGINT and SIGQUIT to the child, and returns an `*ExitError` carrying the child's exit code. Never call `syscall.Exec` for a vendor: it would replace ynh and lose cleanup, telemetry and the run directory's lock handling.

Vendors with native plugin support (like Claude's `--plugin-dir`) need no symlinks:

```go
func launchMyVendor(configPath string, extraArgs []string) error {
    bin, err := exec.LookPath("myvendor")
    if err != nil {
        return err
    }
    args := []string{"myvendor", "--plugin-dir", filepath.Join(configPath, ".myvendor")}
    args = append(args, extraArgs...)
    return execVendor(bin, args, os.Environ())
}
```

Vendors that need symlinks run in the symlinked directory, through the same child-process path:

```go
func launchMyVendor(configPath string, extraArgs []string) error {
    bin, err := exec.LookPath("myvendor")
    if err != nil {
        return err
    }
    cmd := exec.Command(bin, extraArgs...)
    cmd.Dir = configPath
    return runChildProcess(cmd) // forwards SIGTERM/SIGHUP; the terminal delivers SIGINT/SIGQUIT
}
```

The `init()` function registers the adapter automatically via Go's init mechanism. See `internal/vendor/claude.go`, `codex.go`, `copilot.go`, `cursor.go` and `opencode.go` for working examples.

### Resolver

The resolver clones Git repos into `~/.ynh/cache/` using a deterministic directory name (`org--repo--hash`, with double hyphens for parsibility). Repos are shallow-cloned (`--depth 1`) for speed. The `path` field scopes into a subdirectory within the cloned repo for monorepo support.

### Assembler

The assembler builds the vendor's layout in a staging folder, which `ynh run` seals as a content-addressed snapshot (`~/.ynh/run/.snapshots/<idfsname>/<hash>/`); `~/.ynh/run/<idfsname>` (e.g. `run/local--foo`) is a symlink to the newest one. The layout has the vendor's expected layout. It accepts the narrow `LayoutProvider` interface (not the full `Adapter`) and copies files from resolved content into the right artifact directories (e.g., `skills/` files go into `.claude/skills/`), and copies instructions (`instructions.md` or `AGENTS.md` as fallback) to the vendor's project instructions file (e.g., `CLAUDE.md`). After assembly, hook and MCP configs are generated via the adapter's `GenerateHookConfig()` and `GenerateMCPConfig()` methods, and plugin manifests via `GeneratePluginManifest()`. A snapshot is reused when its inputs hash the same and its tree still hashes to its name (`runsnap.Seal` re-hashes it; one a vendor wrote into is replaced, or, while a session holds it, left alone and a sibling `<hash>.<n>` is sealed), and ynh never rewrites a snapshot a session holds (a session running on it is not disturbed); a run deletes every snapshot that is not current, not pinned and not held by a live session (the session holds a shared lock for the vendor's life). A pin, `run/.pins/<idfsname>/<vendor>`, is the link Codex and Cursor project symlinks go through: `--install` makes it, each later run of that vendor moves it on, and uninstall or prune removes it. Two modes:

- **With pick list**: Only specified paths are copied
- **Without pick list**: All recognized artifact directories are scanned and copied

For `native` delegates, the assembler generates a vendor-native agent file for each delegate harness, embedding the delegate's `plugin.json` description, `instructions.md`, rules, and skill list.

### Error Handling

Functions return errors rather than panicking. The CLI's `main()` function handles all error display. Internal packages wrap errors with context using `fmt.Errorf("context: %w", err)`.

### Testing

Tests use Go's standard `testing` package. No test frameworks.

- `t.TempDir()` for isolated filesystem tests
- `t.Setenv("HOME", ...)` to isolate config from the real home directory
- Local Git repos (created in tests) for resolver testing
- Mock adapters for assembler testing

Run with race detection and coverage:

```bash
go test ./... -cover -race
```

### Resolution and Assembly Test Matrix

`test/assembly/` compares what the three assembly paths build from one set of fixtures per backend: `ynh run`, `ynh agent run` and `ynd preview`. It has no build tag, so it runs in `make test` and `make check`. The paths do not yet agree, and the table `expected` in `test/assembly/drift_test.go` records each difference, with a reason, as today's drift ([ynh #918](https://github.com/eyelock/ynh/issues/918)). A difference that is not in the table fails the test, and so does an entry whose difference has gone.

So a change to how any of the three paths assembles a folder is made together with the table: add an entry for each difference the change creates and delete each it removes. Every entry needs a reason (the `why` constants) saying what differs and where in the code, because the table is the list of what the one assembly pipeline is to remove: an entry with no reason cannot be judged fixed or forgotten. A new agent backend is added to the `backends` list in `test/assembly/scenario_test.go`, with the stand-in CLI it needs, and gets its own entry list.

The scene environment is an allow-list with temporary homes, so nothing on the machine running the test reaches it; keep it that way when you add a variable.

The include/subpath logic has many combinations. Integration tests in `internal/assembler/` cover them all:

| Test | Repos | Subpath | Pick | What it verifies |
|------|-------|---------|------|-----------------|
| `PickSingleSkill` | 1 | yes | yes | Single skill from subpath, others excluded |
| `PickMixedArtifactTypes` | 1 | yes | yes | All 4 artifact types via pick from subpath |
| `NoPickIncludesAllArtifacts` | 1 | yes | no | Everything under subpath auto-discovered |
| `SameRepoMultipleSubpaths` | 1 | yes x2 | yes | Two different subpaths from same repo |
| `MixedWithAndWithoutPath` | 2 | mixed | yes | One include with subpath, one without |
| `PlusEmbeddedContent` | 1 | yes | yes | External subpath + local embedded artifacts |
| `NonexistentPathErrors` | 1 | invalid | - | Clean error for bad subpath |
| `RootNoPathFullInclude` | 1 | no | no | Full repo, no subpath, no pick |
| `DeeplyNested` | 1 | 4 levels | no | `org/division/team/ai-config` works |
| `ComplexComposition` | 3 | mixed | mixed | 3 repos, multiple subpaths, selective picks |
| `MultiSourceComposition` | 2+embed | mixed | yes | Integration using testdata fixtures |
| `MonorepoNoPickIncludesAll` | 1 | yes | no | Integration with testdata monorepo |
| `SkillsRepoFullInclude` | 1 | no | no | Integration with testdata skills-repo |
| `CrossVendorAssembly` | 1 | no | yes | Same content assembled for 4 vendors |

Test fixtures in `testdata/` simulate real-world sources:
- `skills-repo/` - standalone skills library with skills, agents, and rules
- `monorepo/` - company monorepo with AI config under `packages/ai-config/` and unrelated code alongside
- `composed-harness/` - personal harness with embedded artifacts
- `team-harness/` - team harness for delegation testing
- `sample-harness/` - minimal self-contained harness
- `plugin-harness/` - harness with author and keyword metadata fields

## Configuration

### Harness Manifest (`.agents/harness/plugin.json`)

```json
{
  "name": "my-harness",
  "version": "0.1.0",
  "description": "My coding harness",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/user/repo",
      "ref": "v1.0.0",
      "path": "subdirectory",
      "pick": ["skills/commit", "agents/reviewer"]
    }
  ],
  "delegates_to": [
    {"git": "github.com/user/other-harness"}
  ],
  "hooks": {
    "before_tool": [{"matcher": "Bash", "command": "/path/to/lint.sh"}],
    "on_stop": [{"command": "/path/to/log.sh"}]
  },
  "mcp_servers": {
    "github": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {"GITHUB_TOKEN": "${GITHUB_TOKEN}"}
    }
  },
  "profiles": {
    "ci": {
      "hooks": { "before_tool": [{"matcher": "Bash", "command": "/path/to/ci-lint.sh"}] },
      "mcp_servers": { "github": null }
    }
  },
  "focuses": {
    "review": { "profile": "ci", "prompt": "Review staged changes for quality" },
    "docs": { "prompt": "Generate API documentation for all public interfaces" }
  }
}
```

`name` and `version` are required for installed harnesses. For project-local manifests (loaded via `--harness-file` or auto-discovered in cwd), they are optional. See the JSON schema at `docs/schema/harness.schema.json` for the full specification. See [Hooks](../docs/hooks.md), [MCP Servers](../docs/mcp.md), [Profiles](../docs/profiles.md), and the focus tutorial (`docs/tutorial/focus.md`) for details.

### Delegates: remote-only

Unlike `includes`, `delegates_to` entries must be remote git URLs. The `local` source form is not supported and the schema rejects it. Reasons:

- **Portability.** A delegate path baked into a committed `plugin.json` either breaks on another machine or — worse — silently resolves to a different harness with the same path. Delegates are part of a harness's public contract; they need a stable, shareable identity.
- **Identity.** ynh keys delegate matching, SHA backfill, and provenance on the git URL. A local path has no global identity, no SHA, and no ref to track.
- **Post-install resolution.** A relative path written during authoring (`./sibling-harness`) does not resolve from the installed location (`~/.ynh/harnesses/<id>/`). Working pre-install but broken post-install is a worse failure mode than not supporting it at all.

To iterate on a delegate locally, install it (`ynh install <path>`), then reference it by its canonical id from the parent harness — or test the parent with `ynd preview` against an in-tree manifest.

### Focus Entries

Focus entries combine a profile + prompt for repeatable, non-interactive AI execution. When `ynh run --focus review` is invoked, ynh looks up the focus entry, applies its profile (if any), and sends its prompt to the vendor CLI via `LaunchNonInteractive`.

Profiles use merge semantics when applied — see `ResolveProfile()` in `internal/harness/harness.go`. Focus validation (`ValidateFocus()` in `internal/plugin/plugin.go`) checks that prompts are non-empty, and `ynd validate` cross-references profile names.

### Harness Resolution Order

When `ynh run` is invoked, the harness source is resolved in this order:

1. **Positional id or path**: `loadHarnessIDOrPath` (shared with `ynh check`) classifies the ref via `namespace.Classify`.
   - A canonical id (`ynh run local/my-harness`, `ynh run github.com/org/repo/name`) goes to `LoadByID`, which reads the schema-2 install at `~/.ynh/harnesses/<idfsname>/.agents/harness/plugin.json` (or the pointer file at `~/.ynh/installed/<idfsname>.json` for forks).
   - A path (`./my-harness`, `../x`, `/abs/x`, `~/x`) is run in place without installing it, after the format chain: a tree whose only manifest is `.harness.json` is refused with the `ynd migrate` fix and never rewritten.
   - Anything else, such as a bare name (`ynh run my-harness`), is rejected with `BadRefOrPathError`. Commands that take only an id use `BadRefError`, whose hint does not offer a path: each command's hint lists only the forms it accepts.
2. **`--harness-file`**: `ynh run --harness-file path/manifest.json` → loads a single-file manifest directly from the given path, whatever it is named, with no canonical-id classification. A file named `.harness.json` is refused like any other legacy manifest. A `plugin.json` inside its manifest directory takes its local artifacts from the tree above it (`plugin.HarnessRoot`); any other file takes them from its own directory.
3. **Auto-discovery**: bare `ynh run` → loads `.agents/harness/plugin.json` from cwd. A cwd whose only manifest is `.harness.json` is refused with the `ynd migrate` fix; cwd is never rewritten.

For a path, `--harness-file` and auto-discovery, the harness is assembled into `~/.ynh/run/_inline-<hash>/` (hash of the source directory for stable run dirs). For positional refs, the run-dir is the canonical id's fs name (`local/foo` → `~/.ynh/run/local--foo/`), keeping `~/.ynh/run/` paths flat while giving same-named installs with distinct canonical ids distinct run dirs. While a bare name is unambiguous (one install claims it), run also maintains a legacy alias symlink (`run/<name>` → `<idfsname>`) so project symlinks planted before the id-keyed re-key keep resolving; when several installs claim the name the alias is removed, and a project symlink left dangling stays so until `--clean` or `--install`.

### Install Lifecycle

A harness has two locations in its life:

1. **Source** — git-tracked in the harness's repo. Author-managed. The author writes `.agents/harness/plugin.json` containing `name`, `version`, `includes`, `delegates_to`, `default_vendor`, hooks, MCP servers, profiles, focuses.
2. **Installed copy** — at `~/.ynh/harnesses/<idfsname>/` where `<idfsname>` is the canonical id with `/` → `--` (e.g. `github.com--eyelock--assistants--planner`). Created by `ynh install`. Local-only, not git-tracked. Contains the copied source plus a separate `.agents/harness/installed.json` file written by ynh.

There are two install layouts on disk, chosen by command:

- **Tree-shaped** (`~/.ynh/harnesses/<idfsname>/`) — created by `ynh install` for git and registry sources. The harness lives as a copy under `harnesses/`, with `.agents/harness/installed.json` recording provenance in-tree (including the canonical `id` field).
- **Pointer-shaped** (`~/.ynh/installed/<idfsname>.json`) — created by `ynh fork`. The harness lives at a user-chosen path; the pointer file in `installed/` registers it under the YNH layer using the same id-keyed transliteration. No copy under `harnesses/` is made. Edits to the source tree are live to `ynh run`. The pointer file holds registration metadata (`id`, `name`, source path, timestamp); provenance still lives in the source tree's `.agents/harness/installed.json`. `harness.LoadByID(id)` checks pointers before tree directories.

Both layouts are id-keyed under schema 2. The schema-1 layouts (`harnesses/<name>/` flat, `harnesses/<ns--repo>/<name>/` two-level, `installed/<name>.json` name-keyed) are converted in place by the migration in `internal/migration/canonicalid.go`. See § Harness Identity above for the full classification + on-disk encoding rules.

During install:
- `ynh install` copies the entire harness directory (including the `.agents/harness/` directory) to `~/.ynh/harnesses/<idfsname>/`. The id is derived from the recorded source URL plus the harness name via `namespace.CanonicalID(sourceURL, name)`.
- For canonical-id install sources (`ynh install github.com/eyelock/assistants/researcher`), `cmdInstall` synthesizes the clone URL from the first three segments and uses `sources.Discover` to find a manifest matching the trailing segment within the cloned repo.
- If the source uses the legacy `.harness.json` single-file format, install refuses it with an error naming `ynd migrate <dir>` and changes nothing. A remote source still on it gets the same refusal, pointing at its maintainer.
- ynh writes `~/.ynh/harnesses/<idfsname>/.agents/harness/installed.json` recording install provenance — separate from the author-controlled `plugin.json`. This records where the harness was installed from (source type, URL/path, timestamp), and a `resolved[]` slice of per-include/per-delegate SHAs captured at fetch time.
- ynh then pre-fetches all `includes` and `delegates_to` Git repos into `~/.ynh/cache/`. This ensures `ynh run` works offline and validates all Git refs at install time. If any fetch fails, the install fails with a clear error.
- ynh stamps `~/.ynh/.schema-version` to the current schema version after a successful install, so subsequent commands skip the auto-migrate gate cleanly.
- The source `.agents/harness/plugin.json` is never modified.

At runtime:
- `ynh run` reads the installed copy at `~/.ynh/harnesses/<idfsname>/.agents/harness/plugin.json` to resolve includes, delegates, and vendor settings. Run-dir naming uses the canonical id's fs name (`run/<idfsname>/`), so same-named installs with distinct canonical ids can't clobber each other's assembled layouts or live sessions.
- Cached repos are used as-is without hitting the network. If a cache entry is missing (e.g. manually cleared), ynh falls back to a network fetch with a warning.
- Launchers at `~/.ynh/bin/<name>` invoke `ynh run "<canonical-id>" "$@"` — the schema-2 resolver rejects bare names, so the embedded ref must be the canonical id.

`installed.json` looks like:

```json
{
  "source_type": "git",
  "source": "github.com/eyelock/assistants",
  "path": "harnesses/david",
  "installed_at": "2026-03-22T10:30:00Z",
  "resolved": [
    {"git": "github.com/example/repo", "path": "skills", "sha": "a1b2c3d..."}
  ]
}
```

Possible `source_type` values: `"local"`, `"git"`, `"registry"`. Registry installs also include `"registry_name"`. Forks include a `"forked_from"` block recording upstream provenance.

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `YNH_HOME` | Override the ynh home directory | `~/.ynh` |
| `YNH_VENDOR` | Fallback for `-v` flag | _(none)_ |
| `YNH_PROFILE` | Fallback for `--profile` flag | _(none)_ |
| `YNH_FOCUS` | Fallback for `--focus` flag | _(none)_ |
| `YNH_HARNESS_FILE` | Fallback for `--harness-file` flag | _(none)_ |
| `YNH_HARNESS` | Fallback for `--harness` flag (ynd) | _(none)_ |
| `YND_BACKUP_DIR` | Override the ynd compress backup directory | `~/.ynd/backups` |

### Global Config (`~/.ynh/config.json`)

```json
{
  "default_vendor": "claude",
  "allowed_remote_sources": ["github.com/myorg/*"],
  "registries": [
    {"url": "github.com/myorg/harness-registry"}
  ]
}
```

### Directory Structure (`~/.ynh/`)

```
~/.ynh/
├── .schema-version           # On-disk format version (2 = canonical-id layout)
├── .migration-manifest.json  # Last migration's old_id→new_id map (after first migrate)
├── .quarantine/              # Entries migration couldn't convert (--skip-broken)
│   └── broken/
├── config.json               # Global configuration
├── symlinks.json             # Symlink transaction log (install/clean tracking)
├── harnesses/                # Installed harnesses (tree-shaped: git, registry)
│   ├── github.com--eyelock--assistants--david/   # canonical-id-keyed (id with / → --)
│   │   ├── .agents/harness/
│   │   │   ├── plugin.json   # Author manifest (copied from source)
│   │   │   └── installed.json  # Install provenance (id, source URL, SHA, timestamp)
│   │   ├── skills/
│   │   ├── agents/
│   │   ├── rules/
│   │   └── commands/
│   └── local--my-harness/    # local installs land under "local/" namespace
├── installed/                # Pointer files for forks (id-keyed)
│   └── local--researcher.json    # registers a user-owned tree under canonical id
├── cache/                    # Cloned Git repos (URL-derived hash, not id-keyed)
│   └── eyelock--assistants--a1b2c3d4/
├── run/                      # Assembled vendor config (keyed by manifest Name, not id)
│   ├── david/
│   │   ├── .claude/          # vendor config dir with assembled artifacts
│   │   └── CLAUDE.md         # vendor instructions file (from instructions.md)
│   └── _inline-a1b2c3d4/     # inline harness run dirs (--harness-file / auto-discovery)
└── bin/                      # Launcher scripts (add to PATH)
    └── david                 # -> exec ynh run "github.com/eyelock/assistants/david" "$@"
```

The `<idfsname>` directory naming uses the canonical id with `/` → `--` (one-direction encoding for filesystem safety). Users never type `--` on the CLI; ynh never accepts it. See § Harness Identity → On-disk encoding for the full rule.

## Using ynh's Own Harness

Everything ynh ships for agents is in `.agents/`, and [`AGENTS.md`](../AGENTS.md) says what each part is. The repository's harness is `ynh-dev`. From a checkout:

```bash
ynh install . --trust
ynh-dev                      # or: ynh-dev --focus contribute
```

It has the contributor skills (`ynh-dev`, `add-vendor-adapter`, `add-ynd-command`, `capability-bump`, `vendor-adapters`), the `evals`, `ynh-contributor` and `ynh-releaser` agents, the rules, the sensors for build, lint and tests, and `ynh-guide`, the skill ynh's users get. Claude Code does not read `.agents/` by itself, so a plain `claude` in the checkout has none of these: run the harness.

If an older `ynh-dev` is installed, `ynh install .` refuses because the launcher name is taken. Remove that one with `ynh uninstall` first.

## Repository Settings

The repository's GitHub settings (rulesets, security features, labels, and the names of
its secrets, never their values) live in [`infra/github`](../infra/github/README.md) and
are applied with Terraform. Change them there, in a pull request, not in the settings page.

## Submitting Changes

1. Fork the repo
2. Create a feature branch
3. Make your changes
4. Run `make check` (format, lint, tidy, the Go and spoolexporter pins, test, build and the artifact checks)
5. Submit a pull request

All tests must pass. New features should include tests. Keep the code simple - this is a tool for developers, not a framework.
