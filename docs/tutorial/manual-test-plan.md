# Manual Test Plan

Verification checklist for ynh and ynd. Each test references a tutorial step or is an edge case tested here.

Run every tutorial in `docs/tutorial/` in sequence to cover the happy path. This file adds
edge cases and error-handling tests the tutorials do not cover, plus a reference table for
tracking.

The count is deliberately not written down. It has been wrong twice — it read 15 when there
were 20, and still read 15 when there were 22 — because a number in prose does not move when
a tutorial is added. Every tutorial should have a section below; a missing one is a gap to
close, not a number to correct.

---

## Prerequisites

Before running any tests, install the dev binaries so `ynh` and `ynd` resolve to your local build everywhere — including outside the repo:

```bash
make install
```

This builds both binaries and copies them to `~/.ynh/bin/`. Verify you're running the dev build:

```bash
ynd version
# Expected: dev-<branch>-<sha> (not a release tag)
```

Re-run `make install` after any code change you want to test.

---

## Test Reference

### First Harness

| Test | Tutorial step |
|---|---|
| Create harness structure | [Create the harness structure](first-harness.md#create-the-harness-structure) |
| Add all artifact types | [Add artifacts](first-harness.md#add-artifacts) |
| Verify structure | [Verify structure](first-harness.md#verify-structure) |
| Install from local path | [Install from local path](first-harness.md#install-from-local-path) |
| List installed harnesses | [List installed harnesses](first-harness.md#list-installed-harnesses) |
| Inspect harness detail | [Inspect harness detail](first-harness.md#inspect-harness-detail) |
| Run interactive | [Run interactive](first-harness.md#run-interactive) |
| Run non-interactive | [Run non-interactive](first-harness.md#run-non-interactive) |
| Run with vendor flags | [Run with vendor flags](first-harness.md#run-with-vendor-flags) |
| Run with --instructions | [Run with per-invocation instructions](first-harness.md#run-with-per-invocation-instructions) |
| Inspect assembled output | [Inspect the assembled output](first-harness.md#inspect-the-assembled-output) |
| Uninstall | [Uninstall](first-harness.md#uninstall) |

### Vendors & Symlinks

| Test | Tutorial step |
|---|---|
| Create and install test harness | [Create and install a test harness](vendors-and-symlinks.md#create-and-install-a-test-harness) |
| List available vendors | [List available vendors](vendors-and-symlinks.md#list-available-vendors) |
| Switch vendors | [Switch vendors](vendors-and-symlinks.md#switch-vendors) |
| Explicit install and clean | [Symlinks — explicit install and clean](vendors-and-symlinks.md#symlinks-explicit-install-and-clean) |
| Claude no-symlinks | [Symlinks — Claude doesn't need them](vendors-and-symlinks.md#symlinks-claude-doesn-t-need-them) |
| Prune orphans | [Prune orphaned installations](vendors-and-symlinks.md#prune-orphaned-installations) |

### OpenCode (real CLI, manual only)

These need a real OpenCode 2.x install (`brew install anomalyco/tap/opencode-v2`), so the eval suite stubs `opencode` and does not run them. Use a throwaway harness under `/tmp/` that carries a skill, an agent, a rule and a stdio MCP server, and clean it up afterwards. The free model `-m opencode/nemotron-3-ultra-free` needs no login, and pinning `-m` matters because the free list changes.

| Test | What to do and what to expect |
|---|---|
| Version gate | With OpenCode 1.x first on PATH, `ynh run <harness> -v opencode` refuses with a message naming the version found and `brew install anomalyco/tap/opencode-v2`. With 2.x it launches |
| Skills, agents and rules load | `ynh run <harness> -v opencode -m opencode/nemotron-3-ultra-free -- "<prompt>"` (flags ynh does not know pass through to OpenCode): the model can load the bundle skill through its `skill` tool, `--agent <name>` finds the bundle agent, and an instruction that only the harness's rule carries is followed (rules are composed into `.opencode/AGENTS.md`) |
| Blocking `before_tool` hook | Declare a `before_tool` hook with matcher `Bash` and a command that prints a reason to stderr and exits 2. Ask the model to run a shell command: the tool does not run and the model sees the reason as the tool error. A matcher of `Edit` must not fire on a shell call |
| MCP server visible | Declare a stdio MCP server in the harness. Ask the model to call one of its tools: it connects and the tool is callable. With no `tools:` list it is reached through Code Mode, so the model calls it from inside `execute`; for an agent whose `tools:` list names it (`mcp__<server>__<tool>`), Code Mode is off and it is an ordinary tool. Add a `before_tool` hook with the matcher `mcp__<server>__<tool>` that exits 2: in both cases the call is blocked with the hook's message and the server never receives it |
| Resume | Run a turn, then `ynh run <harness> -v opencode --resume`: OpenCode continues the last session with `-c`, with no picker. ynh cannot look a session id up itself because OpenCode keeps sessions in SQLite, so `--resume` always means continue-last; `--resume=<id>` resumes that id with `-s` |
| Preview matches | `ynd preview <harness> -v opencode` lists `.opencode/opencode.json`, `.opencode/plugins/ynh-hooks.ts`, `.opencode/agents/`, `.opencode/rules/`, `.opencode/skills/` and the root `AGENTS.md`; the composed `.opencode/AGENTS.md` appears only in the run directory after launch |
| Agent backend | `ynh agent run --backend opencode` runs a loop turn. An effort level is refused (select a variant with `--model provider/model#variant`), and auto-approve accepts `all` only |

### Composition

| Test | Tutorial step |
|---|---|
| Pick skills from own repo | [Own repo — pick skills from eyelock/assistants](composition.md#own-repo-pick-skills-from-eyelock-assistants) |
| Local checkout include | [Own repo — local checkout (no clone)](composition.md#own-repo-local-checkout-no-clone) |
| Anthropic third-party skills | [Third-party — Anthropic's official skills](composition.md#third-party-anthropic-s-official-skills) |
| Vercel third-party skills | [Third-party — Vercel's skills](composition.md#third-party-vercel-s-skills) |
| Mix own + third-party | [Mixed sources — own + third-party](composition.md#mixed-sources-own-third-party) |
| Embedded local skills | [Local — embedded skills in the harness](composition.md#local-embedded-skills-in-the-harness) |
| Local Git repo include | [Local — include from a local Git repo](composition.md#local-include-from-a-local-git-repo) |
| Pin with ref | [Pin a version with ref](composition.md#pin-a-version-with-ref) |
| Update Git sources | [Update Git sources](composition.md#update-git-sources) |
| Install from monorepo | [Install from a monorepo](composition.md#install-from-a-monorepo) |
| Allow-list deny | [Allow-list — deny a source](composition.md#allow-list-deny-a-source) |
| Allow-list allow | [Allow-list — allow a source](composition.md#allow-list-allow-a-source) |
| Allow-list local path | [Allow-list: local paths are sources too](composition.md#allow-list-local-paths-are-sources-too) |

### Delegation

| Test | Tutorial step |
|---|---|
| Create delegate harness | [Create a delegate harness](delegation.md#create-a-delegate-harness) |
| Create parent with delegates | [Create a parent harness with delegates](delegation.md#create-a-parent-harness-with-delegates) |
| Install and verify | [Install and verify](delegation.md#install-and-verify) |
| Inspect delegate agents | [Inspect delegate agent files](delegation.md#inspect-delegate-agent-files) |
| Test delegation | [Test delegation](delegation.md#test-delegation) |

### Export

| Test | Tutorial step |
|---|---|
| Create export harness | [Create a harness to export](export.md#create-a-harness-to-export) |
| Export all vendors | [Export for all vendors](export.md#export-for-all-vendors) |
| Verify Claude export | [Verify Claude export](export.md#verify-claude-export) |
| Verify Cursor export | [Verify Cursor export](export.md#verify-cursor-export) |
| Verify Codex export | [Verify Codex export](export.md#verify-codex-export) |
| Export specific vendor | [Export for specific vendors](export.md#export-for-specific-vendors) |
| Export merged mode | [Export in merged mode](export.md#export-in-merged-mode) |
| Export --clean | [Export with --clean](export.md#export-with-clean) |
| Export from Git URL | [Export from a Git URL](export.md#export-from-a-git-url) |
| Export no instructions | [Export with no instructions](export.md#export-with-no-instructions) |

### Marketplace

| Test | Tutorial step |
|---|---|
| Set up source material | [Set up source material](marketplace.md#set-up-source-material) |
| Create the registry index | [Create the registry index](marketplace.md#create-the-registry-index) |
| Write the indexes | [Write the vendor indexes](marketplace.md#write-the-vendor-indexes) |
| Verify output | [Verify the output](marketplace.md#verify-the-output) |
| Test with Claude Code | [Test with Claude Code](marketplace.md#test-with-claude-code) |
| Build specific vendors | [Build for specific vendors](marketplace.md#build-for-specific-vendors) |
| Old build config refused | [An old build config](marketplace.md#an-old-build-config) |

### Registry & Discovery

| Test | Tutorial step |
|---|---|
| Create local registry | [Create a local registry](registry-and-discovery.md#create-a-local-registry) |
| Add registry | [Add the registry](registry-and-discovery.md#add-the-registry) |
| List registries | [List registries](registry-and-discovery.md#list-registries) |
| Search | [Search](registry-and-discovery.md#search) |
| Install by exact name | [Install — by exact name](registry-and-discovery.md#install-by-exact-name) |
| Install with qualifier | [Install — with registry qualifier](registry-and-discovery.md#install-with-registry-qualifier) |
| Direct URL precedence | [Install — direct URL still works](registry-and-discovery.md#install-direct-url-still-works) |
| Partial match | [Install — partial match suggests results](registry-and-discovery.md#install-partial-match-suggests-results) |
| No match error | [Install — no match error](registry-and-discovery.md#install-no-match-error) |
| Update registries | [Update registries](registry-and-discovery.md#update-registries) |
| Remove registry | [Remove a registry](registry-and-discovery.md#remove-a-registry) |
| Add local source | [Add a local source](registry-and-discovery.md#add-a-local-source) |
| List sources | [List sources](registry-and-discovery.md#list-sources) |
| Search includes source harnesses | [Search includes source harnesses](registry-and-discovery.md#search-includes-source-harnesses) |
| Install from source | [Install from source](registry-and-discovery.md#install-from-source) |
| Uninstall removes source entry | [Uninstall removes the source entry](registry-and-discovery.md#uninstall-removes-the-source-entry) |

### Developer Tools

| Test | Tutorial step |
|---|---|
| Scaffold harness | [Scaffold a harness](developer-tools.md#scaffold-a-harness) |
| Scaffold artifacts | [Scaffold artifacts](developer-tools.md#scaffold-artifacts) |
| Author content | [Author content](developer-tools.md#author-content) |
| Lint | [Lint](developer-tools.md#lint) |
| Validate | [Validate](developer-tools.md#validate) |
| Format | [Format](developer-tools.md#format) |
| Compress | [Compress](developer-tools.md#compress) |
| Inspect | [Inspect](developer-tools.md#inspect) |

### Docker Images

Requires Docker installed and running.

| Test | Tutorial step |
|---|---|
| Pull or build base image | [Pull the base image](docker-image.md#pull-the-base-image) |
| Create and install tutorial harness | [Create and install a tutorial harness](docker-image.md#create-and-install-a-tutorial-harness) |
| Build a harness image | [Build a harness image](docker-image.md#build-a-harness-image) |
| Run the harness image | [Run the harness image](docker-image.md#run-the-harness-image) |
| Switch vendors at runtime | [Switch vendors at runtime](docker-image.md#switch-vendors-at-runtime) |
| Pass vendor flags | [Pass vendor flags](docker-image.md#pass-vendor-flags) |
| Inspect with --dry-run | [Inspect with --dry-run](docker-image.md#inspect-with-dry-run) |
| Build from Git source | [Build from Git source](docker-image.md#build-from-git-source) |
| Override entrypoint | [Override entrypoint](docker-image.md#override-entrypoint) |
| CI/CD matrix example | [CI/CD matrix example](docker-image.md#ci-cd-matrix-example) |

### Hooks

| Test | Tutorial step |
|---|---|
| Add hooks to .agents/harness/plugin.json | [Add hooks to a harness](hooks.md#add-hooks-to-a-harness) |
| Preview for Claude — verify hooks.json | [Preview for Claude](hooks.md#preview-for-claude) |
| Preview for Cursor — verify hooks.json | [Preview for Cursor](hooks.md#preview-for-cursor) |
| Preview for Codex — verify hooks.json | [Preview for Codex](hooks.md#preview-for-codex) |
| Export hooks in a plugin: one `hooks/<vendor>.json` per vendor, named by its manifest | [Export hooks in a plugin](hooks.md#export-hooks-in-a-plugin) |
| Write a blocking hook script | [Write a blocking hook example](hooks.md#write-a-blocking-hook-example) |
| Diff hook config across vendors | [Compare hook config across vendors](hooks.md#compare-hook-config-across-vendors) |
| `on_session_end` with `--timeout`: Claude `SessionEnd`, Copilot `timeoutSec`, Codex clamp warning, Cursor matcher warning, Claude export warning | [Run something once per session, with a timeout](hooks.md#run-something-once-per-session-with-a-timeout) |
| Live Copilot, Claude and Cursor hook checks (not run by the eval) | [Live Vendor Checks: hooks](#live-vendor-checks-hooks) |

### MCP Servers

| Test | Tutorial step |
|---|---|
| Add stdio MCP server to harness | [Add a stdio MCP server to a harness](mcp-servers.md#add-a-stdio-mcp-server-to-a-harness) |
| Preview for Claude — verify .claude/.mcp.json | [Preview for Claude](mcp-servers.md#preview-for-claude) |
| Preview for Cursor — verify .cursor/mcp.json | [Preview for Cursor](mcp-servers.md#preview-for-cursor) |
| Preview for Codex — verify JSON | [Preview for Codex](mcp-servers.md#preview-for-codex) |
| Export as a plugin, verify each vendor's plugin MCP path and manifest pointer, per-vendor and merged | [Export as a plugin](mcp-servers.md#export-as-a-plugin) |
| Add HTTP MCP server — verify URL | [Add an HTTP MCP server](mcp-servers.md#add-an-http-mcp-server) |
| Diff MCP config across vendors | [Compare MCP config across vendors](mcp-servers.md#compare-mcp-config-across-vendors) |

### Developer Preview

| Test | Tutorial step |
|---|---|
| Preview harness for Claude | [Preview a harness for Claude](developer-preview.md#preview-a-harness-for-claude) |
| Preview harness for Cursor | [Preview the same harness for Cursor](developer-preview.md#preview-the-same-harness-for-cursor) |
| Diff Claude vs Cursor | [Compare Claude vs Cursor output](developer-preview.md#compare-claude-vs-cursor-output) |
| Preview with hooks — inspect config | [Preview a harness with hooks](developer-preview.md#preview-a-harness-with-hooks) |
| Preview with MCP — inspect per vendor | [Preview a harness with MCP servers](developer-preview.md#preview-a-harness-with-mcp-servers) |

### Profiles

| Test | Tutorial step |
|---|---|
| Add profiles to the plugin manifest | [Add profiles to the plugin manifest](profiles.md#add-profiles-to-the-plugin-manifest) |
| Validate profiles | [Validate profiles](profiles.md#validate-profiles) |
| Preview with --profile ci | [Preview with --profile ci](profiles.md#preview-with-profile-ci) |
| Run with --profile ci | [Run with --profile ci](profiles.md#run-with-profile-ci) |
| Try --profile nonexistent | [Try --profile nonexistent](profiles.md#try-profile-nonexistent) |
| Use YNH_PROFILE env var | [Edit profiles from the command line](profiles.md#edit-profiles-from-the-command-line) |
| Flag wins over env var | [Both flag and env var — flag wins](profiles.md#both-flag-and-env-var-flag-wins) |
| Diff with --profile | [Use ynd diff --profile ci](profiles.md#use-ynd-diff-profile-ci) |

### Structured Output

| Test | Tutorial step |
|---|---|
| Show resolved paths — text | [Show resolved paths — text](structured-output.md#show-resolved-paths-text) |
| Show resolved paths — JSON | [Show resolved paths — JSON](structured-output.md#show-resolved-paths-json) |
| Pipe to jq | [Pipe to jq](structured-output.md#pipe-to-jq) |
| Explicit text format | [Explicit text format](structured-output.md#explicit-text-format) |
| Error handling — text mode | [Error handling — text mode](structured-output.md#error-handling-text-mode) |
| Error handling — JSON error envelope | [Error handling — JSON error envelope](structured-output.md#error-handling-json-error-envelope) |
| Space-separated flags only | [Space-separated flags only](structured-output.md#space-separated-flags-only) |
| List harnesses — JSON | [List installed harnesses — JSON](structured-output.md#list-installed-harnesses-json) |
| List harnesses — jq extraction | [List harnesses — extract with jq](structured-output.md#list-harnesses-extract-with-jq) |
| Empty list — JSON | [Empty list — JSON](structured-output.md#empty-list-json) |
| YNH_HOME override | [Check for updates — `--check-updates`](structured-output.md#check-for-updates-check-updates) |
| Inspect install provenance | [Inspect install provenance](structured-output.md#inspect-install-provenance) |
| Validate output against the published schema | [Validate output against the published schema](structured-output.md#validate-output-against-the-published-schema) |

### Focus

| Test | Tutorial step |
|---|---|
| Create a harness with focus entries | [Create a harness with focus entries](focus.md#create-a-harness-with-focus-entries) |
| Validate focus entries | [Validate focus entries](focus.md#validate-focus-entries) |
| Preview with --focus review | [Preview with --focus review](focus.md#preview-with-focus-review) |
| Focus and profile are mutually exclusive | [Focus and profile are mutually exclusive](focus.md#focus-and-profile-are-mutually-exclusive) |
| Unknown focus is an error | [Unknown focus is an error](focus.md#unknown-focus-is-an-error) |
| Use YNH_FOCUS env var | [Use YNH_FOCUS env var](focus.md#use-ynh-focus-env-var) |
| Install and view focus in ynh info | [Install and view focus in ynh info](focus.md#install-and-view-focus-in-ynh-info) |
| Edit focuses from the command line | [Edit focuses from the command line](focus.md#edit-focuses-from-the-command-line) |
| Clean up | [Clean up](focus.md#clean-up) |
| What You Learned | [What You Learned](focus.md#what-you-learned) |

### Project-Local Config

| Test | Tutorial step |
|---|---|
| Create a project with .agents/harness/plugin.json | [Create a project with .agents/harness/plugin.json](project-local-config.md#create-a-project-with-agents-harness-plugin-json) |
| Validate the project config | [Validate the project config](project-local-config.md#validate-the-project-config) |
| Preview the assembled output | [Preview the assembled output](project-local-config.md#preview-the-assembled-output) |
| Preview with --focus | [Preview with --focus](project-local-config.md#preview-with-focus) |
| Clean up | [Clean up](project-local-config.md#clean-up) |
| What You Learned | [What You Learned](project-local-config.md#what-you-learned) |
| Composition with focus | [Composition with focus](project-local-config.md#composition-with-focus) |

### Include Editing

| Test | Tutorial step |
|---|---|
| Add an include | [Add an include](include-editing.md#add-an-include) |
| Add with flags | [Add with flags](include-editing.md#add-with-flags) |
| Duplicate add → error | [Duplicate add → error](include-editing.md#duplicate-add-error) |
| Replace an existing include | [Replace an existing include](include-editing.md#replace-an-existing-include) |
| Update an include | [Update an include](include-editing.md#update-an-include) |
| Update a path value | [Update a path value](include-editing.md#update-a-path-value) |
| Remove an include | [Remove an include](include-editing.md#remove-an-include) |
| Disambiguating a monorepo | [Disambiguating a monorepo](include-editing.md#disambiguating-a-monorepo) |
| Installed harnesses: name-based targeting | [Installed harnesses: name-based targeting](include-editing.md#installed-harnesses-name-based-targeting) |
| Path resolution — id vs path | [Path resolution — id vs path](include-editing.md#path-resolution-id-vs-path) |
| Clean up | [Clean up](include-editing.md#clean-up) |

### Namespacing & Migration

| Test | Tutorial step |
|---|---|
| Canonical ids — the new identity model | [Canonical ids — the new identity model](namespacing-and-migration.md#canonical-ids-the-new-identity-model) |
| Demo — two registries, two `david` harnesses | [Demo — two registries, two `david` harnesses](namespacing-and-migration.md#demo-two-registries-two-david-harnesses) |
| Search returns both entries | [Search returns both entries](namespacing-and-migration.md#search-returns-both-entries) |
| Disambiguate install with `@<registry>` | [Disambiguate install with `@<registry>`](namespacing-and-migration.md#disambiguate-install-with) |
| Inspect by canonical id | [Inspect by canonical id](namespacing-and-migration.md#inspect-by-canonical-id) |
| Uninstall by canonical id | [Uninstall by canonical id](namespacing-and-migration.md#uninstall-by-canonical-id) |
| Migrate a legacy harness with `ynd migrate` | [Migrate a legacy harness with `ynd migrate`](namespacing-and-migration.md#migrate-a-legacy-harness-with-ynd-migrate) |
| Recursive migration | [Recursive migration](namespacing-and-migration.md#recursive-migration) |
| Read commands refuse a legacy tree; only `ynd migrate` converts it | [Transparent migration on use (removed)](namespacing-and-migration.md#transparent-migration-on-use) |
| `ynh migrate` — upgrade `~/.ynh` schema | [`ynh migrate` — upgrade `~/.ynh` schema](namespacing-and-migration.md#ynh-migrate-upgrade-ynh-schema) |
| `ynh quarantine` — recover from broken installs | [`ynh quarantine` — recover from broken installs](namespacing-and-migration.md#ynh-quarantine-recover-from-broken-installs) |
| Clean up | [Clean up](namespacing-and-migration.md#clean-up) |
| What You Learned | [What You Learned](namespacing-and-migration.md#what-you-learned) |

### Sensors

| Test | Tutorial step |
|---|---|
| A `files` sensor | [A `files` sensor](sensors.md#a-files-sensor) |
| A `command` sensor | [A `command` sensor](sensors.md#a-command-sensor) |
| A `focus`-referencing sensor | [A `focus`-referencing sensor](sensors.md#a-focus-referencing-sensor) |
| An inline-focus sensor | [An inline-focus sensor](sensors.md#an-inline-focus-sensor) |
| Discovery — `ynh sensors ls/show` | [Discovery — `ynh sensors ls/show`](sensors.md#discovery-ynh-sensors-ls-show) |
| Validation — every rule produces a clear error | [Validation — every rule produces a clear error](sensors.md#validation-every-rule-produces-a-clear-error) |
| Hook–sensor pairing | [Hook–sensor pairing](sensors.md#hook-sensor-pairing) |
| Install round-trip preserves sensors | [Install round-trip preserves sensors](sensors.md#install-round-trip-preserves-sensors) |
| What a loop driver does with this | [What a loop driver does with this](sensors.md#what-a-loop-driver-does-with-this) |

### Check & Baseline

| Test | Tutorial step |
|---|---|
| Declare sensors with a tolerance | [Declare sensors with a tolerance](check.md#declare-sensors-with-a-tolerance) |
| A clean run | [A clean run](check.md#a-clean-run) |
| A blocking failure gates | [A blocking failure gates](check.md#a-blocking-failure-gates) |
| A `files` sensor gates on freshness | [A `files` sensor gates on freshness](check.md#a-files-sensor-gates-on-freshness) |
| The problem with inheriting a repository | [The problem with inheriting a repository](check.md#the-problem-with-inheriting-a-repository) |
| Record a baseline | [Record a baseline](check.md#record-a-baseline) |
| Read what the ratchet forgives | [Read what the ratchet forgives](check.md#read-what-the-ratchet-forgives) |
| Only new failures gate | [Only new failures gate](check.md#only-new-failures-gate) |
| Moving code is not a new failure | [Moving code is not a new failure](check.md#moving-code-is-not-a-new-failure) |
| Paying off debt tightens the ratchet | [Paying off debt tightens the ratchet](check.md#paying-off-debt-tightens-the-ratchet) |
| CI cannot write a baseline | [CI cannot write a baseline](check.md#ci-cannot-write-a-baseline) |
| Exit codes and structured output | [Exit codes and structured output](check.md#exit-codes-and-structured-output) |
| Wire it into the edit loop | [Wire it into the edit loop](check.md#wire-it-into-the-edit-loop) |

### Agent Loop

| Test | Tutorial step |
|---|---|
| A harness with one sensor and a focus | [A harness with one sensor and a focus](agent-loop.md#a-harness-with-one-sensor-and-a-focus) |
| Run the loop | [Run the loop](agent-loop.md#run-the-loop) |
| Budgets, and where the defaults come from | [Budgets, and where the defaults come from](agent-loop.md#budgets-and-where-the-defaults-come-from) |
| Convergence | [Convergence](agent-loop.md#convergence) |
| Running against a scratch checkout | [Running against a scratch checkout](agent-loop.md#running-against-a-scratch-checkout) |
| Reading a trajectory | [Reading a trajectory](agent-loop.md#reading-a-trajectory) |
| The run result | [The run result](agent-loop.md#the-run-result) |
| Exit codes | [Exit codes](agent-loop.md#exit-codes) |
| Resuming | [Resuming](agent-loop.md#resuming) |
| The controls a run does not have | [The controls a run does not have](agent-loop.md#the-controls-a-run-does-not-have) |
| Summary | [Summary](agent-loop.md#summary) |

### Shadow Mode

| Test | Tutorial step |
|---|---|
| Select candidates | [Select candidates](shadow-mode.md#select-candidates) |
| Build the base state | [Build the base state](shadow-mode.md#build-the-base-state) |
| Pin the harness, do not inherit it | [Pin the harness, do not inherit it](shadow-mode.md#pin-the-harness-do-not-inherit-it) |
| Capture the finding as it stood | [Capture the finding as it stood](shadow-mode.md#capture-the-finding-as-it-stood) |
| Run the loop against the base state | [Run the loop against the base state](shadow-mode.md#run-the-loop-against-the-base-state) |
| Compare | [Compare](shadow-mode.md#compare) |
| Grade blind | [Grade blind](shadow-mode.md#grade-blind) |
| Read the result honestly | [Read the result honestly](shadow-mode.md#read-the-result-honestly) |
| Aggregate | [Aggregate](shadow-mode.md#aggregate) |
| Summary | [Summary](shadow-mode.md#summary) |

### Composing Tools

| Test | Tutorial step |
|---|---|
| Preview shows included servers with provenance, and the unset-variable error | [Preview what the root gets](composing-tools.md#preview-what-the-root-gets) |
| Root override, conflict error, include cycle | [The root wins, conflicts are errors, cycles resolve](composing-tools.md#the-root-wins-conflicts-are-errors-cycles-resolve) |
| Launch with only the harness's servers | [Run with only the harness's servers](composing-tools.md#run-with-only-the-harness-s-servers) |
| Select a profile or focus of an include as `namespace:name` | [Select a profile or a focus from an include](composing-tools.md#select-a-profile-or-a-focus-from-an-include) |
| Ambiguous namespace, settled by an `as` alias | [Two includes with one name](composing-tools.md#two-includes-with-one-name) |
| Include hook consent, script placement | [Turn the hook on](composing-tools.md#turn-the-hook-on) |

---

## Edge Cases

Tests not covered by tutorials. Run these after completing the tutorials.

Every case that writes files works in its own directory, `/tmp/ynh-edge/<case>` (for
example `/tmp/ynh-edge/e13`). It creates that directory and moves into it first, and at
the end it moves out (`cd /`) and removes that directory and nothing else. No case works
directly in `/tmp`, and no case relies on files another case created, so any case can be
run on its own and two runs of different cases cannot collide. Cases that use
`mktemp -d` for `YNH_HOME` remove exactly the directory `mktemp` gave them.

When you have finished, the [last step](#clean-up) removes the root with `rmdir`. It
fails if a case left something behind, which is a bug in that case.

### E1: Version output

```bash
ynh version        # Expected: version string
ynh --version      # Expected: same
ynd version        # Expected: version string
ynd --version      # Expected: same
```

### E2: Help output

```bash
ynh help           # Expected: usage text
ynh --help         # Expected: same
ynh -h             # Expected: same
ynd help           # Expected: usage text
ynd --help         # Expected: same
```

### E3: Install with invalid --path

```bash
mkdir -p /tmp/ynh-edge/e3 && cd /tmp/ynh-edge/e3
mkdir -p repo/.agents/harness
echo '{"$schema":"https://eyelock.github.io/ynh/schema/plugin.schema.json","name":"edge","version":"0.1.0"}' > repo/.agents/harness/plugin.json

ynh install /tmp/ynh-edge/e3/repo --path nonexistent/path
# Expected: Error: path "nonexistent/path" not found in source

cd /
rm -rf /tmp/ynh-edge/e3
```

### E4: Install duplicate harness

```bash
mkdir -p /tmp/ynh-edge/e4 && cd /tmp/ynh-edge/e4
mkdir -p dup/.agents/harness
echo '{"$schema":"https://eyelock.github.io/ynh/schema/plugin.schema.json","name":"dup","version":"0.1.0"}' > dup/.agents/harness/plugin.json

ynh install /tmp/ynh-edge/e4/dup
ynh install /tmp/ynh-edge/e4/dup
# Expected: overwrites without error (idempotent)

ynh uninstall local/dup

cd /
rm -rf /tmp/ynh-edge/e4
```

### E5: Uninstall nonexistent harness

```bash
ynh uninstall local/nonexistent-harness
# Expected: Error: harness "local/nonexistent-harness" is not installed
```

### E6: Run nonexistent harness

```bash
ynh run nonexistent-harness
# Expected: Error: "nonexistent-harness" is not a valid harness id. Use a canonical id like 'github.com/<org>/<repo>/<name>' or 'local/<name>', or './<path>' for a local harness directory. Run 'ynh ls' to see installed ids

ynh run local/nonexistent
# Expected: Error: harness "local/nonexistent": harness not found
```

### E7: Export unknown vendor

```bash
mkdir -p /tmp/ynh-edge/e7 && cd /tmp/ynh-edge/e7
mkdir -p repo/.agents/harness
echo '{"$schema":"https://eyelock.github.io/ynh/schema/plugin.schema.json","name":"edge","version":"0.1.0"}' > repo/.agents/harness/plugin.json

ynd export /tmp/ynh-edge/e7/repo -v fakevend
# Expected: Error: unknown vendor "fakevend" (available: [claude codex copilot cursor opencode])

cd /
rm -rf /tmp/ynh-edge/e7
```

### E8: Export missing source

```bash
ynd export
# Expected: Error: usage: ynd export <harness-dir|git-url> [--harness dir] [flags]
```

### E9: Marketplace build without a registry index

```bash
mkdir -p /tmp/ynh-edge/e9 && cd /tmp/ynh-edge/e9
ynd marketplace build
# Expected: Error: no registry index: ynd marketplace build reads .agents/harness/marketplace.json, and the current directory has none

cd /
rm -rf /tmp/ynh-edge/e9
```

### E10: Search with no registries

```bash
# A fresh ynh home has no config.json yet: back it up only if there is one.
if [ -f ~/.ynh/config.json ]; then cp ~/.ynh/config.json ~/.ynh/config.json.bak; fi
echo '{"default_vendor":"claude"}' > ~/.ynh/config.json

ynh search "anything"
# Expected: No results for "anything"
# (no error — unified search succeeds with empty results when no registries or sources are configured)

# Put the backup back, or, if there was none, remove the config written above.
if [ -f ~/.ynh/config.json.bak ]; then mv ~/.ynh/config.json.bak ~/.ynh/config.json; else rm -f ~/.ynh/config.json; fi
```

### E11: Install plain word with no registries

```bash
# A fresh ynh home has no config.json yet: back it up only if there is one.
if [ -f ~/.ynh/config.json ]; then cp ~/.ynh/config.json ~/.ynh/config.json.bak; fi
echo '{"default_vendor":"claude"}' > ~/.ynh/config.json

ynh install somename
# Expected:
#   Error: no registries configured.
#     Add one with: ynh registry add <url>
#     Or specify a Git URL: ynh install github.com/user/somename

# Put the backup back, or, if there was none, remove the config written above.
if [ -f ~/.ynh/config.json.bak ]; then mv ~/.ynh/config.json.bak ~/.ynh/config.json; else rm -f ~/.ynh/config.json; fi
```

### E12: SSH URL not confused with registry

What this case tests is where the address goes: to git, not to a registry
lookup. It needs no network to show that. `GIT_ALLOW_PROTOCOL=file` lets git
parse the SSH address and then refuse the `ssh` transport before it connects.

```bash
GIT_ALLOW_PROTOCOL=file ynh install git@github.com:eyelock/nonexistent.git 2>&1 | head -1
# Expected: Error: resolving git@github.com:eyelock/nonexistent.git: git clone git@github.com:eyelock/nonexistent.git: exit status 128
# (a git clone error, NOT a registry lookup error)
```

### E13: Create duplicate scaffold

```bash
mkdir -p /tmp/ynh-edge/e13 && cd /tmp/ynh-edge/e13
ynd create harness edge-test
ynd create harness edge-test
# Expected: error about already existing

cd /
rm -rf /tmp/ynh-edge/e13
```

### E14: Validate broken harness

```bash
mkdir -p /tmp/ynh-edge/e14 && cd /tmp/ynh-edge/e14
ynd create harness broken-test
mkdir -p broken-test/skills/orphan
ynd validate broken-test
# Expected (exit 1):
#   broken-test: INVALID
#     - skills/orphan/ missing SKILL.md
#     checked:
#       manifest     broken-test/.agents/harness/plugin.json against https://eyelock.github.io/ynh/schema/plugin.schema.json
#       includes     none
#       mcp_servers  none
#       hooks        none
#       profiles     none
#       focuses      none
#       sensors      none
#       delegates_to none
#       skills       orphan
#       agents       none
#       rules        none
#       commands     none
#       instructions AGENTS.md
#   Error: validation failed

cd /
rm -rf /tmp/ynh-edge/e14
```

### E15: Empty allow-list blocks all sources

```bash
mkdir -p /tmp/ynh-edge/e15 && cd /tmp/ynh-edge/e15
mkdir -p allow/.agents/harness
echo '{"name":"allow-edge","version":"0.1.0","default_vendor":"claude","includes":[{"git":"github.com/eyelock/assistants","path":"skills/pause","pick":["skills/help-me-answer"]}]}' > allow/.agents/harness/plugin.json

# A fresh ynh home has no config.json yet: back it up only if there is one.
if [ -f ~/.ynh/config.json ]; then cp ~/.ynh/config.json ~/.ynh/config.json.bak; fi
echo '{"default_vendor":"claude","allowed_remote_sources":[]}' > ~/.ynh/config.json

# A harness with a remote include fails at both install and run time.
# Neither step needs the network: the allow-list is checked before any fetch.
ynh install /tmp/ynh-edge/e15/allow 2>&1 | grep Error
# Expected: Error: include "github.com/eyelock/assistants": remote source "github.com/eyelock/assistants" is not in the allowed sources list (add "github.com/eyelock/assistants" to allowed_remote_sources) (exit 1)

ynh run /tmp/ynh-edge/e15/allow "hello" 2>&1 | grep Error
# Expected: Error: refusing to run allow-edge: what its includes execute could not be read in full. (exit 1)
# At develop 960ecb6f the run is refused by the trust gate, which reads the includes first, so the
# allow-list message is no longer reached at run time; the install above still shows it.

# Put the backup back, or, if there was none, remove the config written above.
if [ -f ~/.ynh/config.json.bak ]; then mv ~/.ynh/config.json.bak ~/.ynh/config.json; else rm -f ~/.ynh/config.json; fi
ynh ls
# Expected: local/allow-edge is not listed. The install was refused, and running a path installs nothing

cd /
rm -rf /tmp/ynh-edge/e15
```

### E16: Info on installed harness

```bash
mkdir -p /tmp/ynh-edge/e16 && cd /tmp/ynh-edge/e16
mkdir -p info/.agents/harness
echo '{"name":"info-edge","version":"0.1.0","default_vendor":"claude"}' > info/.agents/harness/plugin.json
ynh install /tmp/ynh-edge/e16/info

ynh info local/info-edge
# Expected: Name, Vendor, Installed timestamp, Source (local path), no includes, no delegates

ynh uninstall local/info-edge

cd /
rm -rf /tmp/ynh-edge/e16
```

### E17: Info on non-existent harness

```bash
ynh info nonexistent
# Expected: Error: "nonexistent" is not a valid harness id. Use a canonical id like 'github.com/<org>/<repo>/<name>' or 'local/<name>', or './<path>' for a local harness directory. Run 'ynh ls' to see installed ids
# (`ynh info` takes an installed id or a './<path>', as `ynh run` does in E6)

ynh info local/nonexistent
# Expected: Error: harness "local/nonexistent": harness not found
```

### E18: Info with no args

```bash
ynh info
# Expected: Error: usage: ynh info <harness-id|path>
```

### E19: Focus and profile mutual exclusivity

E19 and E20 each use a harness that defines a focus and a profile, and each creates its
own copy.

```bash
mkdir -p /tmp/ynh-edge/e19 && cd /tmp/ynh-edge/e19
mkdir -p some-harness/.agents/harness
cat > some-harness/.agents/harness/plugin.json << 'EOF'
{"$schema":"https://eyelock.github.io/ynh/schema/plugin.schema.json","name":"some-harness","version":"0.1.0","profiles":{"ci":{}},"focuses":{"review":{"prompt":"Review the diff"}}}
EOF

ynd preview /tmp/ynh-edge/e19/some-harness -v claude --focus review --profile ci
# Expected (exit 1): Error: cannot use --focus and --profile together (focus includes a profile)

cd /
rm -rf /tmp/ynh-edge/e19
```

### E20: Unknown focus name

```bash
mkdir -p /tmp/ynh-edge/e20 && cd /tmp/ynh-edge/e20
mkdir -p some-harness/.agents/harness
cat > some-harness/.agents/harness/plugin.json << 'EOF'
{"$schema":"https://eyelock.github.io/ynh/schema/plugin.schema.json","name":"some-harness","version":"0.1.0","profiles":{"ci":{}},"focuses":{"review":{"prompt":"Review the diff"}}}
EOF

ynd preview /tmp/ynh-edge/e20/some-harness -v claude --focus nonexistent
# Expected (exit 1): Error: focus "nonexistent" not defined in harness

cd /
rm -rf /tmp/ynh-edge/e20
```

### E21: Focus with missing prompt in .agents/harness/plugin.json

```bash
mkdir -p /tmp/ynh-edge/e21 && cd /tmp/ynh-edge/e21
mkdir -p bad-focus/.agents/harness
cat > bad-focus/.agents/harness/plugin.json << 'EOF'
{"$schema":"https://eyelock.github.io/ynh/schema/plugin.schema.json","name":"bad","version":"0.1.0","focuses":{"review":{"profile":"ci"}}}
EOF
ynd validate /tmp/ynh-edge/e21/bad-focus
# Expected (exit 1): "/tmp/ynh-edge/e21/bad-focus: INVALID", then three errors:
#     - focuses/review: missing property 'prompt'
#     - focus.review: prompt must not be empty
#     - focus.review: references unknown profile "ci"
#   then the "checked:" list (focuses: review, every other part: none)
#   and "Error: validation failed"

cd /
rm -rf /tmp/ynh-edge/e21
```

### E22: Focus referencing unknown profile

```bash
mkdir -p /tmp/ynh-edge/e22 && cd /tmp/ynh-edge/e22
mkdir -p bad-focus/.agents/harness
cat > bad-focus/.agents/harness/plugin.json << 'EOF'
{"$schema":"https://eyelock.github.io/ynh/schema/plugin.schema.json","name":"bad","version":"0.1.0","focuses":{"review":{"profile":"nonexistent","prompt":"Review code"}}}
EOF
ynd validate /tmp/ynh-edge/e22/bad-focus
# Expected (exit 1): "/tmp/ynh-edge/e22/bad-focus: INVALID", then:
#     - focus.review: references unknown profile "nonexistent"
#   then the "checked:" list (focuses: review, every other part: none)
#   and "Error: validation failed"

cd /
rm -rf /tmp/ynh-edge/e22
```

### E23: Fork uninstall via canonical id

`ynh fork` registers a pointer-shaped install. `ynh uninstall local/<name>` must resolve the schema-1 pointer and remove the registration cleanly — this is the form JSON consumers pass back.

```bash
mkdir -p /tmp/ynh-edge/e23 && cd /tmp/ynh-edge/e23

# Create a minimal harness to fork from
mkdir -p fork-src/.agents/harness
cat > fork-src/.agents/harness/plugin.json << 'EOF'
{"name":"fork-src","version":"1.0.0","default_vendor":"claude"}
EOF

# Install it, then fork by canonical id. `ynh fork` takes an installed
# harness, not a source directory — see `ynh fork <harness-name>` in
# docs/reference.md. Forking a path has never been supported.
ynh install /tmp/ynh-edge/e23/fork-src
ynh fork local/fork-src --to /tmp/ynh-edge/e23/fork-copy --name fork-copy
# Expected: Forked harness "fork-src" as "fork-copy" to /tmp/ynh-edge/e23/fork-copy
#             Source:  /tmp/ynh-edge/e23/fork-src (local)
#             Version: 1.0.0

# Verify it appears in ls
ynh ls --format json | jq -r '.harnesses[] | select(.name=="fork-copy") | .id'
# Expected: local/fork-copy

# Uninstall via canonical id (the form machine consumers use)
ynh uninstall local/fork-copy
# Expected: Uninstalled harness "fork-copy"
#             Source tree left in place: /tmp/ynh-edge/e23/fork-copy

# Verify the pointer is gone
ynh ls --format json | jq -r '.harnesses[] | select(.name=="fork-copy") | .id'
# Expected: (empty — no output)

# The fork's source is installed too; uninstall it before deleting its tree
ynh uninstall local/fork-src
# Expected: Uninstalled harness "fork-src"
#             Source tree left in place: /tmp/ynh-edge/e23/fork-src

cd /
rm -rf /tmp/ynh-edge/e23
```

### E25: Fork and registry install sharing a leaf name both appear in ls

A fork (`local/<name>`) and a registry install (`<host>/…/<name>`) that share the same leaf name but have distinct canonical ids must both appear in `ynh ls`. This is the central scenario the canonical-id work enabled.

```bash
mkdir -p /tmp/ynh-edge/e25 && cd /tmp/ynh-edge/e25
export YNH_HOME=$(mktemp -d)

# Simulate a registry install (schema-2 tree). installed.json is not optional:
# a tree without it is a broken entry, and auto-migration aborts on one rather
# than guessing where it came from.
mkdir -p "$YNH_HOME/harnesses/github.com--eyelock--assistants--shared/.agents/harness"
cat > "$YNH_HOME/harnesses/github.com--eyelock--assistants--shared/.agents/harness/plugin.json" << 'EOF'
{"name":"shared","version":"1.0.0","default_vendor":"claude"}
EOF
cat > "$YNH_HOME/harnesses/github.com--eyelock--assistants--shared/.agents/harness/installed.json" << 'EOF'
{"source_type":"registry","source":"github.com/eyelock/assistants","namespace":"github.com/eyelock/assistants","registry_name":"shared","installed_at":"2026-01-01T00:00:00Z"}
EOF

# Register a fork with the same leaf name
mkdir -p fork-shared/.agents/harness "$YNH_HOME/installed"
cat > fork-shared/.agents/harness/plugin.json << 'EOF'
{"name":"shared","version":"2.0.0","default_vendor":"claude"}
EOF
cat > "$YNH_HOME/installed/shared.json" << 'EOF'
{"name":"shared","source_type":"local","source":"/tmp/ynh-edge/e25/fork-shared","installed_at":"2026-01-01T00:00:00Z"}
EOF

ynh ls --format json | jq '[.harnesses[] | select(.name=="shared") | .id]'
# Expected (both ids, local first: entries sort by namespace, then name):
# [
#   "local/shared",
#   "github.com/eyelock/assistants/shared"
# ]

cd /
rm -rf /tmp/ynh-edge/e25 "$YNH_HOME"
unset YNH_HOME
```

### E24: Broken fork appears as local-fork-broken in ls JSON

When a fork's source directory exists but has no `.agents/harness/plugin.json`, `ynh ls --format json` must tag it as `kind: "local-fork-broken"` with a non-empty `broken_reason` rather than emitting an empty-field `local-fork` entry.

```bash
mkdir -p /tmp/ynh-edge/e24 && cd /tmp/ynh-edge/e24

# Register a pointer to a directory with no manifest
mkdir -p hollow-src   # exists but no .agents/harness/
export YNH_HOME=$(mktemp -d)
mkdir -p "$YNH_HOME/installed"
cat > "$YNH_HOME/installed/hollow.json" << 'EOF'
{"name":"hollow","source_type":"local","source":"/tmp/ynh-edge/e24/hollow-src","installed_at":"2026-01-01T00:00:00Z"}
EOF

ynh ls --format json | jq '.harnesses[] | select(.name=="hollow") | {kind, broken_reason}'
# Expected:
# {
#   "kind": "local-fork-broken",
#   "broken_reason": "no harness manifest found in /tmp/ynh-edge/e24/hollow-src"
# }

cd /
rm -rf /tmp/ynh-edge/e24 "$YNH_HOME"
unset YNH_HOME
```

### E26: Local model backend spec — unknown vendor, and vendors listing fallback

```bash
mkdir -p /tmp/ynh-edge/e26 && cd /tmp/ynh-edge/e26
mkdir -p .agents/harness
cat > .agents/harness/plugin.json << 'EOF'
{"name":"backend-edge","version":"0.1.0","default_vendor":"claude"}
EOF
export YNH_HOME=$(mktemp -d)
echo '{"backends":{"ollama":{"vendors":{"claude":{"base_url":"http://localhost:11434","auth_token":"ollama"}}}}}' > "$YNH_HOME/config.json"

ynh run -v ollama/codex
# Expected: a note that backend-edge runs from a folder, so is not trust-checked, then
#   Error: backend "ollama" has no config for vendor "codex" (add backends.ollama.vendors.codex to ~/.ynh/config.json)

ynh vendors --format json | jq '.[] | select(.name=="ollama/claude")'
# Expected: a row present (name, display_name, cli, config_dir, available, supports_initial_prompt,
# supports_resume, supports_agent_run (false for a backend row), supports_effort, supports_context,
# key_env (empty for a backend row), key_required).
# No live Ollama server is required for this check: model discovery is best-effort — an
# unreachable/unconfigured-type backend falls back to the bare "<backend>/<vendor>" row
# instead of erroring the whole `ynh vendors` listing.

cd /
rm -rf /tmp/ynh-edge/e26 "$YNH_HOME"
unset YNH_HOME
```

### E27: Uninstall several names at once

`ynh uninstall` takes one or more names. Every name is resolved before anything
is removed, so a typo in one name removes nothing (#398).

```bash
mkdir -p /tmp/ynh-edge/e27 && cd /tmp/ynh-edge/e27
export YNH_HOME=$(mktemp -d)
for n in a b c; do
  mkdir -p $n/.agents/harness
  printf '{"name":"%s","version":"0.1.0"}' $n > $n/.agents/harness/plugin.json
  ynh install /tmp/ynh-edge/e27/$n
done

ynh uninstall local/a local/typo; echo "exit=$?"
# Expected: Error: harness "local/typo" is not installed
#           Error: 1 of 2 harnesses could not be uninstalled, nothing was removed
#           exit=1
ynh ls
# Expected: local/a, local/b and local/c all still listed

ynh uninstall local/a local/b local/c; echo "exit=$?"
# Expected: Uninstalled harness "a" / "b" / "c", exit=0
ynh ls
# Expected: no harnesses

cd /
rm -rf /tmp/ynh-edge/e27 "$YNH_HOME"
unset YNH_HOME
```

### E28: Run a local directory; refuse a legacy manifest however it is named

`ynh run` takes a local harness directory as well as an installed id (#448).
A legacy `.harness.json` is refused whether it is reached through a path or
through `--harness-file` (#449), and nothing is written.

```bash
mkdir -p /tmp/ynh-edge/e28 && cd /tmp/ynh-edge/e28
export YNH_HOME=$(mktemp -d)
mkdir -p my-dev/.agents/harness my-dev/skills/hello old project
printf '{"name":"my-dev","version":"0.1.0"}' > my-dev/.agents/harness/plugin.json
printf -- '---\nname: hello\ndescription: A trivial skill.\n---\n\n# hello\n' > my-dev/skills/hello/SKILL.md
printf '{"name":"old","version":"0.1.0"}' > old/.harness.json
cd project

ynh run ../my-dev -v cursor --install
ls .cursor/skills
# Each run of a folder below first prints a note that my-dev is not trust-checked.
# Expected: hello. `ynh ls` lists nothing: running a path installs nothing

ynh run --harness-file /tmp/ynh-edge/e28/my-dev/.agents/harness/plugin.json -v cursor --clean
ynh run --harness-file /tmp/ynh-edge/e28/my-dev/.agents/harness/plugin.json -v cursor --install
ls .cursor/skills
# Expected: hello. A plugin.json in its manifest directory takes its skills from the tree above it

ynh run /tmp/ynh-edge/e28/old -v cursor --install
# Expected: Error: /tmp/ynh-edge/e28/old uses the legacy .harness.json manifest, which ynh no longer reads; convert it with: ynd migrate /tmp/ynh-edge/e28/old

ynh run --harness-file /tmp/ynh-edge/e28/old/.harness.json -v cursor --install
# Expected: the same error

ls -a /tmp/ynh-edge/e28/old
# Expected: only .harness.json; no .agents was written

ynh run my-dev
# Expected: Error: "my-dev" is not a valid harness id. Use a canonical id like 'github.com/<org>/<repo>/<name>' or 'local/<name>', or './<path>' for a local harness directory. Run 'ynh ls' to see installed ids

cd /
rm -rf /tmp/ynh-edge/e28 "$YNH_HOME"
unset YNH_HOME
```

---

## Sensors

### S1: Declare a command sensor and run it

```bash
mkdir -p /tmp/ynh-edge/s1 && cd /tmp/ynh-edge/s1
mkdir -p .agents/harness
cat > .agents/harness/plugin.json << 'EOF'
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "sensor-test",
  "version": "0.1.0",
  "default_vendor": "claude",
  "sensors": {
    "build": {
      "category": "maintainability",
      "source": { "command": "echo built && exit 0" },
      "output": { "format": "text" }
    }
  }
}
EOF
ynd validate /tmp/ynh-edge/s1
ynh install /tmp/ynh-edge/s1
ynh trust accept local/sensor-test
ynh sensors ls local/sensor-test
ynh sensors run local/sensor-test build | jq '.exit_code, .output.stdout'
ynh uninstall local/sensor-test

cd /
rm -rf /tmp/ynh-edge/s1
```

Expected: `valid`, sensor listed in ls output, run result with `exit_code: 0` and stdout `"built\n"`. No `passed` field in run output.

### S2: focus-source sensor returns resolved payload

A sensor whose source is a focus is not run by ynh: `ynh sensors run` returns the resolved focus declaration, with a note that ynh does not invoke the agent runtime.

```bash
mkdir -p /tmp/ynh-edge/s2 && cd /tmp/ynh-edge/s2
mkdir -p .agents/harness
cat > .agents/harness/plugin.json << 'EOF'
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "sensor-focus-test",
  "version": "0.1.0",
  "default_vendor": "claude",
  "focuses": { "review": { "prompt": "Review the diff" } },
  "sensors": {
    "review": {
      "category": "maintainability",
      "source": { "focus": "review" },
      "output": { "format": "text" }
    }
  }
}
EOF
ynh install /tmp/ynh-edge/s2
ynh trust accept local/sensor-focus-test
ynh sensors run local/sensor-focus-test review | jq .
ynh uninstall local/sensor-focus-test

cd /
rm -rf /tmp/ynh-edge/s2
```

Expected: JSON whose `kind` is `focus`, whose `output.focus` is the `review` focus with its prompt, and whose `output.note` reads `ynh resolves the focus declaration; the loop driver invokes the agent runtime`.

### S3: Validation rejects two-source declaration

`source` with both `command` and `files` set must error.

```bash
mkdir -p /tmp/ynh-edge/s3 && cd /tmp/ynh-edge/s3
mkdir -p .agents/harness
cat > .agents/harness/plugin.json << 'EOF'
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "sensor-bad",
  "version": "0.1.0",
  "sensors": {
    "build": {
      "category": "maintainability",
      "source": { "command": "make build", "files": ["report.txt"] },
      "output": { "format": "text" }
    }
  }
}
EOF
ynd validate /tmp/ynh-edge/s3

cd /
rm -rf /tmp/ynh-edge/s3
```

Expected: `INVALID`, with the error `sensor "build": source must have exactly one of files, command, focus, github_status, github_check` among the lines.

---

## Clean up

Every case removes its own directory, which leaves the root they share. Remove it
last. `rmdir` removes only an empty directory, so it doubles as the check that no
case left anything behind.

```bash
cd /
rmdir /tmp/ynh-edge
ls -d /tmp/ynh-edge 2>/dev/null
# Expected: no output. If rmdir fails with "Directory not empty", the directory
# still inside the root names the case whose cleanup is broken.
```

---

## Live Vendor Checks: hooks

**Not run by the eval.** These need the real Copilot, Claude Code and Cursor CLIs, a login for each, and a person to approve the runs; the eval stubs every vendor CLI. Run them by hand after a change to hook generation, and record the CLI version and date next to the result in [Hooks](../hooks.md) and the vendor references. They are how the CONFIRMED results there were obtained.

Set up once. A probe script logs its event, its working directory and the plugin-root variables, so one script answers most questions:

```bash
mkdir -p /tmp/ynh-live/probe-harness/.agents/harness /tmp/ynh-live/probe-harness/scripts /tmp/ynh-live/project
cat > /tmp/ynh-live/probe-harness/scripts/probe.sh << 'EOF'
#!/bin/sh
# usage: probe.sh <label> [sleep-seconds]
payload=$(cat)
printf '%s %s pwd=%s PLUGIN_ROOT=%s CLAUDE_PLUGIN_ROOT=%s COPILOT_PLUGIN_ROOT=%s payload=%s\n' "$(date +%T)" "$1" "$PWD" "$PLUGIN_ROOT" "$CLAUDE_PLUGIN_ROOT" "$COPILOT_PLUGIN_ROOT" "$payload" >> /tmp/ynh-live/probe.log
sleep "${2:-0}"
printf '%s %s done\n' "$(date +%T)" "$1" >> /tmp/ynh-live/probe.log
EOF
chmod +x /tmp/ynh-live/probe-harness/scripts/probe.sh
cat > /tmp/ynh-live/probe-harness/.agents/harness/plugin.json << 'EOF'
{
  "name": "probe",
  "version": "0.1.0",
  "hooks": {
    "before_tool": [{ "matcher": "Bash", "command": "./scripts/probe.sh before_tool" }],
    "after_tool": [{ "matcher": "Bash", "command": "./scripts/probe.sh after_tool" }],
    "before_prompt": [{ "command": "./scripts/probe.sh before_prompt" }],
    "on_stop": [{ "command": "./scripts/probe.sh on_stop" }],
    "on_session_start": [{ "command": "./scripts/probe.sh on_session_start" }],
    "on_session_end": [{ "command": "./scripts/probe.sh on_session_end 3", "timeout": 10 }]
  }
}
EOF
```

### L1: Copilot, session layout, untrusted folder

In a scratch git repository that is not in Copilot's `trustedFolders`, install and accept the probe harness, then launch it with a prompt that makes the agent run `ls`, and read the log. Copilot's one-shot mode approves every tool, so ynh refuses a one-shot run of a harness that is not installed and accepted (`ynh run /tmp/ynh-live/probe-harness -v copilot -- "..."` exits 1 as untrusted); accepting it first keeps this step testing what it is for, the hooks in an untrusted Copilot folder. `--allow-tool 'shell(ls)'` lets the one-shot session run that command and nothing else:

*Your output will differ: it shows what the model did.*

```bash
cd /tmp/ynh-live/project && git init -q
ynh install /tmp/ynh-live/probe-harness && ynh trust accept local/probe
ynh run local/probe -v copilot --allow-tool 'shell(ls)' -- "Run the shell command: ls . Then reply with the single word done."
cat /tmp/ynh-live/probe.log
```

Confirm a line for each of the six events, the `pwd` being the project root (ynh writes `"cwd": "."`, in a merged package with Claude too), `PLUGIN_ROOT`, `CLAUDE_PLUGIN_ROOT` and `COPILOT_PLUGIN_ROOT` set, `tool_name` `Bash` in the tool payloads, and `reason` `complete` in the `SessionEnd` payload. Record that the hooks fired without trusting the folder.

### L2: Copilot, matcher and timeout

Change the matchers to `Edit`, reinstall (`ynh install /tmp/ynh-live/probe-harness`), accept again (`ynh trust accept local/probe`) and rerun L1: neither tool hook should fire for the shell call. Change `on_session_start` to `./scripts/probe.sh on_session_start 3` with `--timeout 1` added to one hook and `--timeout 10` to a second: the `done` line must be missing for the first and present for the second (`timeoutSec` is honoured). This second change alters the hook commands too, so reinstall and accept again (`ynh install /tmp/ynh-live/probe-harness`, `ynh trust accept local/probe`) before the rerun; otherwise ynh refuses it as changed since accepted.

### L3: Copilot, export layouts

Export three layouts and load each with `--plugin-dir`; each hook must fire exactly once:

```bash
ynd export /tmp/ynh-live/probe-harness -v copilot -o /tmp/ynh-live/exp-copilot
ynd export /tmp/ynh-live/probe-harness --merged -v claude,copilot -o /tmp/ynh-live/exp-merged
ynd export /tmp/ynh-live/probe-harness --format agent-plugin -v copilot -o /tmp/ynh-live/exp-ap
```

In the merged package Copilot must read `hooks/claude.json` and ignore a root `hooks.json` (there is none). For MCP, install the merged package from a local marketplace into a scratch `COPILOT_HOME` and confirm `.github/mcp.json` loads and `mcp/claude.json` does not.

### L4: Claude, SessionEnd budget

*Your output will differ: it shows what the model did.*

```bash
cd /tmp/ynh-live/project
ynh run /tmp/ynh-live/probe-harness -v claude --trust -- "Reply with the single word done." < /dev/null
cat /tmp/ynh-live/probe.log
```

Confirm `SessionEnd` fires after `Stop`. `ynh run` sets `CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS=10000` because the hook has `timeout` 10, so the 3 s hook must show its `done` line. Then run the exported plugin without the variable (`claude --plugin-dir /tmp/ynh-live/exp-merged -p "Reply with the single word done." < /dev/null`): the `done` line must be missing ("Hook cancelled"), which is what the export warning says. Setting `CLAUDE_CODE_SESSIONEND_HOOKS_TIMEOUT_MS=10000` makes it finish.

### L5: Cursor, print mode

A person's own `ynh run -v cursor` carries no hooks into the session ([Vendor Notes](../vendors.md#vendor-notes)), so check Cursor's hooks through an exported plugin. Cursor reads tool permissions from the project's `.cursor/cli.json`; allow `ls` and nothing else. Grant Cursor's own workspace trust for the folder first, by starting `agent` there once.

*Your output will differ: it shows what the model did.*

```bash
ynd export /tmp/ynh-live/probe-harness -v cursor -o /tmp/ynh-live/exp-cursor
cd /tmp/ynh-live/project
mkdir -p .cursor && echo '{"permissions":{"allow":["Shell(ls)"],"deny":[]}}' > .cursor/cli.json
agent -p --plugin-dir /tmp/ynh-live/exp-cursor/cursor "First read README.md if it exists. Then run the shell command: ls . Then reply with the single word done."
cat /tmp/ynh-live/probe.log
```

Confirm `sessionStart` and `sessionEnd` lines, and that `beforeSubmitPrompt` and `stop` do not fire in print mode. The `Bash`-matched tool hooks never fire (Cursor calls its shell tool `Shell`). To check a `Shell` matcher, change both matchers to `Shell`, export again and rerun: `preToolUse` and `postToolUse` fire for the `ls` call. Interactive CLI and IDE behaviour is not yet tested.

Clean up:

```bash
rm -rf /tmp/ynh-live
```

---

## Summary

| Section | Tests |
|---------|-------|
| First Harness | 11 |
| Vendors & Symlinks | 7 |
| Composition | 12 |
| Delegation | 5 |
| Export | 10 |
| Marketplace | 7 |
| Registry & Discovery | 11 |
| Developer Tools | 8 |
| Docker Images | 10 |
| Hooks | 8 |
| MCP Servers | 7 |
| Developer Preview | 5 |
| Profiles | 8 |
| Focus | 7 |
| Project-Local Config | 4 |
| Structured Output | 11 |
| Sensors | 3 |
| Edge Cases | 28 |
| **Total** | **162** |
