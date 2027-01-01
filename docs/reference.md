# CLI Reference

Centralized reference for both `ynh` and `ynd` binaries — environment variables, flags, and resolution order.

## Environment Variables

| Variable | Default | Scope | Fallback For |
|----------|---------|-------|-------------|
| `YNH_HOME` | `~/.ynh` | `ynh` (global) | — |
| `YNH_VENDOR` | _(none)_ | `ynh run`, `ynh agent run`, `ynd preview/export/create/compress/inspect/marketplace` | `-v` flag |
| `YNH_PROFILE` | _(none)_ | `ynh run`, `ynh agent run` (only with `--harness`, not on `--resume`), `ynd export/preview/diff` | `--profile` flag |
| `YNH_FOCUS` | _(none)_ | `ynh run`, `ynd export/preview/diff` | `--focus` flag |
| `YNH_EXPECT_TRUST_DIGEST` | _(none)_ | `ynh run` of an image (`docker run -e`) | the trust digest the run must match, or it refuses; read by the image's own ynh from v0.19.0, and ignored by an older one; not passed on to a delegate (see [Trust](trust.md#ynh-image)) |
| `YNH_HARNESS` | _(none)_ | `ynd preview/export/diff/validate/lint/fmt` | `--harness` flag / positional arg |
| `YNH_YES` | _(none)_ | `ynd compress/inspect` | `-y` flag |
| `CI` | _(none)_ | `ynd compress/inspect` | (lowest priority skip-confirm) |
| `YND_BACKUP_DIR` | `~/.ynd/backups` | `ynd compress` | — |
| `YNR_SPOOL` | _(none)_ | `ynh run`, `ynh agent run` | telemetry spool folder ([Telemetry](telemetry.md)) |
| `AGENT_MEMORY_SIZE` | _(none)_ | `ynh run`, `ynh agent run` (set by ynh when a size is chosen) | `small`, `medium` or `large`, from `--memory`, else the context level named for the run, else the harness's [`default_memory`](harnesses.md#default-memory-optional), else its `default_context`; a memory tool's hooks may read it |
| `YNH_SESSION_ID` | _(none)_ | `ynh run` (set by ynh, per run) | the run's own session id, the one `ynh ps` lists for it, set on every run (interactive or one-shot, installed or not, any vendor); a delegate or a nested run gets its own, never the id of the run that started it. The `--session` flag of `ynh inbox-mcp` reads it |
| `YNH_CONTEXT_LIMIT` | _(none)_ | `ynh run` (set by ynh for an OpenCode session with a context level, not by the operator) | `<provider/model>\|<earlier limit>`: the model whose `limit.input` ynh set in `OPENCODE_CONFIG_CONTENT` and the value that variable held before; a `ynh run` started inside the session takes ynh's limit out again |
| `YNH_CONTEXT_FROM` | _(none)_ | a delegate's `ynh run` (set by ynh, not by the operator) | Where the `--context` it was given came from: `call`, `entry` or `delegate_default`. A `delegate_default` stays a default, so a vendor that cannot take it starts anyway. Removed before the vendor starts |
| `YNH_CLAUDE_COMPACT_WINDOW` | _(none)_ | `ynh run` (set by ynh for a Claude Code session with a context level) | The `CLAUDE_CODE_AUTO_COMPACT_WINDOW` ynh removed for that session; a `ynh run` started inside it gets the variable back |
| `YNH_DELEGATES` | _(none)_ | `ynh run` (set by ynh, not read) | — |
| `YNH_DELEGATE_MAX_WAIT` | 30 | `ynh run` (read when it writes the delegates' MCP server's entry, which passes it to `ynh delegate-mcp` as `--max-wait`) | — |
| `YNH_PARENT_ASK_MAX_WAIT` | 45 | `ynh run` of a delegate's session (read when it writes the `ynh-parent` MCP server's entry, which passes it to `ynh parent-mcp` as `--max-wait`) | — |
| `YNH_DELEGATION_CHAIN` | _(none)_ | a delegate's session (set by ynh when it starts the session: the ids of the harnesses above it, root first, comma-separated; read by the next delegation it starts) | — |
| `YNH_DELEGATION_MAX_DEPTH` | 4 | any delegation ynh starts (how many harnesses may sit above a delegate; a value that is not a whole number above 0 is refused) | — |
| `YNH_DELEGATION_MAX_LIVE` | 16 | any delegation ynh starts (how many sessions may be live under one `YNH_HOME`, counted from the local session records: an endpoint-only delegate `ynh ps` lists (source `endpoint`) is not counted, an unreachable delegate record is, and the parent's own is included; a value that is not a whole number above 0 is refused) | — |
| `YNH_DELEGATION_RECORD`, `YNH_DELEGATION_HANDLE` | _(none)_ | a delegate's session (set by ynh's delegate launcher; `ynh run` reads the record to add `ynh-parent`, and with `YNH_DELEGATION_HANDLE` set a Copilot run also gets `--silent`, so the delegate's result carries no banner or stats) | — |
| `YNH_DELEGATE_<NAME>_CARD`, `YNH_DELEGATE_<NAME>_AUTH` | _(none)_ | `ynh run` (set by ynh, not read) | — |
| `A2ACLI_AGENT_CARD`, `A2ACLI_AUTH` | _(none)_ | `ynh run` (set by ynh, only with exactly one A2A delegate) | — |
| `A2ACLI_CREDENTIAL_HELPER` | _(none)_ | `ynh run` (set by ynh, with one or more A2A delegates: `127.0.0.1=<helper>`) | — |
| `XDG_STATE_HOME` | `~/.local/state` | `ynh run`, `ynh agent run` | telemetry goes to `$XDG_STATE_HOME/ynr/spool/local` when it exists |
| `TRACEPARENT`, `TRACESTATE` | _(none)_ | `ynh run`, `ynh agent run` | the trace a run or launch joins |
| `OTEL_EXPORTER_OTLP_*` | _(none)_ | `ynh run`, `ynh agent run` | an OTLP endpoint, which wins over the spool, except one ynh itself set for a relay (see `YNH_TELEMETRY_RELAY_WIRED`), which reads as unset; exported over OTLP/HTTP, see [Exporting to an OTLP endpoint](telemetry.md#exporting-to-an-otlp-endpoint) |
| `OTEL_RESOURCE_ATTRIBUTES` | _(none)_ | `ynh run`, `ynh agent run` | extra telemetry resource attributes; `ynh run` also reads an inherited `ynh.session.id` from it, which it records as `ynh.session.parent_id` and replaces with its own on ynh's resource; `ynh agent run` leaves an inherited one as it is |
| `YNR_RESOURCE_ATTRIBUTES` | _(none)_ | `ynh run` (reads and sets), `ynh agent run` (reads) | `ynh run` sets it to the session's `ynh.session.id` and `ynh.label.*`, under a name vendors that drop `OTEL_*` leave alone, and removes it with telemetry off. Both commands add an inherited value's attributes to ynh's own records: `OTEL_RESOURCE_ATTRIBUTES` wins a shared key, and `service.*` and `ynh.label.*` are ignored. For `ynh run`, the inherited id is the parent's when `OTEL_RESOURCE_ATTRIBUTES` carries none ([telemetry](telemetry.md#the-session-resource-variable)) |
| `OTEL_SDK_DISABLED` | _(unset)_ | `ynh run`, `ynh agent run` | `true` (case-insensitive) turns ynh's telemetry and the relay off, a standing relay endpoint included; beats every flag, env var and config setting that turns them on ([telemetry](telemetry.md)) |
| `YNH_WORKSPACE_ROOTS` | _(none)_ | `ynh run`, `ynh agent run` | colon-separated allow-list of folders a harness may be granted; replaces `workspace_roots` in `config.json` for the run ([Workspace Folders](workspace.md)) |
| `YNH_TELEMETRY_RELAY` | _(off)_ | `ynh run`, `ynh agent run` | `--telemetry-relay` flag; turns the [telemetry relay](telemetry.md#vendor-telemetry-through-the-relay) on or off |
| `YNH_TELEMETRY_RELAY_ENDPOINT` | _(off)_ | `ynh run` | `--telemetry-relay-endpoint` flag; a standing relay's loopback `http://host:port`: the vendor's own telemetry goes there and no relay starts ([A standing relay](telemetry.md#a-standing-relay)) |
| `YNH_TELEMETRY_RELAY_WIRED` | _(none)_ | `ynh run`, `ynh agent run` (set by ynh beside the relay endpoints it gives the vendor, not by the operator) | the relay; a ynh process that inherits it reads each `OTEL_EXPORTER_OTLP_*` endpoint still pointing there as unset |
| `YNH_TELEMETRY_RELAY_SETUP` | _(none)_ | `ynh run` (set by ynh beside the relay settings, not by the operator) | `<per-launch or standing>:<vendor>`; a nested `ynh run` that wires no relay removes an inherited per-launch relay's settings ([Under an enclosing relay](telemetry.md#under-an-enclosing-relay)) |
| `YNH_LABELS` | _(none)_ | `ynh run`, `ynh agent run` | run [labels](telemetry.md#run-labels), comma-separated `key:value`; overridden per key by `--label`, and, in a launch with a parent, by the root harness's manifest. ynh also **sets** it, to the merged set, for every process it starts (the vendor CLI, `ynh check`) |

`ynh run` sets `YNH_DELEGATES` (the A2A delegates' names, comma-separated) and, per delegate, `YNH_DELEGATE_<NAME>_CARD` (the agent card URL) and `YNH_DELEGATE_<NAME>_AUTH` (`Bearer <token>`) when the harness has `delegates_to` entries whose transport is `a2a`. With exactly one A2A delegate it also sets `A2ACLI_AGENT_CARD` and `A2ACLI_AUTH` to the same values, which the `a2a` CLI reads by itself; with several it sets neither, so the CLI never silently picks one. It always sets `A2ACLI_CREDENTIAL_HELPER` to a private script, removed when the run ends, that gives the `a2a` CLI each endpoint's own token, so a command names a delegate by its card address alone, with no variable. These are set by ynh and never read as a fallback. A run clears any it inherited from an enclosing session first (`YNH_DELEGATES`, `YNH_DELEGATE_*` other than `YNH_DELEGATE_MAX_WAIT`, which is your own setting and stays, `A2ACLI_AGENT_CARD`, `A2ACLI_AUTH`, and an `A2ACLI_CREDENTIAL_HELPER` that is ynh's own), and a delegate session never inherits the parent's `YNH_DELEGATES`, `YNH_DELEGATE_*` or `A2ACLI_*`. `YNH_DELEGATE_MAX_WAIT` is the longest, in whole seconds above 0, that a delegate's MCP tool call may be held (a `wait` asked for is cut to it); a value that is not a whole number above 0 refuses the run. See [Reaching a delegate: the A2A endpoints](delegates-reference.md#the-a2a-endpoints) and [Reaching a delegate over MCP](delegates-reference.md#the-ynh-delegates-mcp-server).

**Note:** `YNH_VENDOR` is not used by `ynd diff` — diff always compares across multiple vendors and a single vendor value is not meaningful. Use `-v` with a comma-separated list instead.

## Priority Rules

| Setting | Resolution Order |
|---------|-----------------|
| Vendor | `-v` flag > `YNH_VENDOR` > harness `default_vendor` > global config. Any of these also accepts a backend-redirected spec (`<backend>/<vendor>` or `<backend>/<vendor>/<model>`) — see [Local Model Backends](vendors.md#local-model-backends). `ynh agent run` follows the same order, with `--vendor` or `--backend` as its flag and `claude` last, and refuses a backend spec or a vendor it cannot drive. |
| Profile | `--profile` flag > `YNH_PROFILE` > no profile (top-level). `ynh check` and `ynh info` take the flag only. `--profile` may repeat on `ynh run` and `ynh info`: at most one unqualified (the root's) and one `namespace:name` per included harness, for example `--profile work --profile github:ci`. `YNH_PROFILE` is a single value. See [Profiles of included harnesses](profiles.md#profiles-and-focuses-of-included-harnesses) |
| Focus | `--focus` flag > `YNH_FOCUS` > no focus (mutually exclusive with `--profile`). `--focus namespace:name` selects a focus of an included harness. `ynh info` takes the flag only |
| Harness source | `--harness` flag > `YNH_HARNESS` > positional arg > `.` (CWD) or error |
| Non-interactive | `-y` flag > `YNH_YES` > `CI` |
| Workspace folders | never-granted paths refuse first; then `YNH_WORKSPACE_ROOTS` (replaces) > `workspace_roots` in `config.json` as the allow-list; with neither, `ynh trust accept`. `--no-workspace` grants none. See [Workspace Folders](workspace.md) |
| Telemetry relay | `OTEL_SDK_DISABLED=true` > `--telemetry-relay` flag > `YNH_TELEMETRY_RELAY` > `telemetry_relay` in `config.json` > off |
| Telemetry relay endpoint | `OTEL_SDK_DISABLED=true` > `--telemetry-relay-endpoint` flag > `YNH_TELEMETRY_RELAY_ENDPOINT` > `telemetry_relay_endpoint` in `config.json` > off |
| Model tiers | per vendor and per tier (`fast`, `balanced`, `deep`), later winning: the vendor adapter's built-in row < `model_tiers` in the harness manifest < `model_tiers` in `config.json`. A model tier with no cell for the vendor is refused. See [Model tiers](delegates-reference.md#model-tiers) |
| Run labels | merged per key, later winning: `labels` in `config.json` < `labels` in the root harness's manifest < `YNH_LABELS` < `--label` (`--label key:` removes `key`). In a launch with a parent (a delegate, or an inherited `ynh.session.id`) the manifest beats `YNH_LABELS`. Invalid labels refuse the run. See [Run labels](telemetry.md#run-labels) |

The harness source defaults to `.` (CWD) for `validate`, `lint`, and `fmt`. For `preview`, `export`, and `diff` it is an error if no source is specified.

## ynh Commands

**Git URL forms.** Every route that fetches a Git URL meets one shared check, inside the fetch itself: `ynh install`, `ynh include add`, `ynh profile include add`, `ynh delegate add` and `ynh delegate update`, and also a URL read from a harness manifest (an include or delegate fetched by `ynh install`, `ynh update` or a `ynh run` that has to fetch it) or from a registry entry. Accepted: `https://host/owner/repo` (the scheme in any case), an SSH form (`git@host:owner/repo.git` or `ssh://host/owner/repo.git`) and the `host/owner/repo` shorthand. `http://`, `git://` and any other scheme (such as `ftp://`) are refused before anything is fetched or stored, with one message naming these forms. Local paths keep each command's own handling: `install` and `include add` accept them, `delegate add` and `delegate update` refuse them (delegates are remote). A harness installed before this check, whose manifest names an `http://` or `git://` include or delegate, is refused with the same message by `ynh update`, and by `ynh run` only when the run has to fetch it (an include not yet in the cache). `ynh run` reads an include or delegate that is already cached without the check, so an installed harness keeps running until `ynh update` refuses it. Change that URL in the manifest to an accepted form (usually `https://`) and run the command again.

| Command | Key Flags |
|---------|-----------|
| `ynh init` | Show the resolved ynh home and setup instructions; creates `~/.ynh` and its subdirectories if missing |
| `ynh install <source>` | `--path <subdir>`, `--ref <ref>`, `--allow-shadow`, `--trust` (accept at install, only at full SHAs; recorded as `install --trust`) (there is no `-v`) ; fetches top-level and profile includes, and refuses a sensor declared by two of them ([sensors](sensors.md#the-same-include-twice-is-one-source)) |
| `ynh run [harness-id\|path]` | (a bare run wakes with the manifest's [`launch_focus`](focus.md#launch-focus)) `-v`/`--vendor`, `--profile`, `--focus`, `--interactive`, `--instructions <text>`, `--harness-file <file>`, `--trust` (folder runs only: accept the commands brought from other repositories, at full SHAs), `--isolated-mcp`, `--install`, `--clean`, `--resume[=<id>]`, `--on-live refuse|allow` (what to do when a session of the harness is [already live](presence.md#when-a-session-of-the-harness-is-already-live)), `--memory small|medium|large` (sets `AGENT_MEMORY_SIZE` for the session, over the harness's [`default_memory`](harnesses.md#default-memory-optional)), `--context small|medium|large` (where the session compacts, over the harness's [`default_context`](harnesses.md#default-context-optional)), `--no-workspace` (grant none of the harness's requested [workspace folders](workspace.md)), `--auto-approve none|edits|all` (narrow a one-shot run's [permission level](permission-levels.md); on an interactive session, cap the delegates it starts; it may only narrow), `--label <key:value>` (repeatable; `key:` removes a [run label](telemetry.md#run-labels)), `--telemetry-relay` (see [telemetry](telemetry.md#vendor-telemetry-through-the-relay)), `--telemetry-relay-endpoint <url>` (see [A standing relay](telemetry.md#a-standing-relay)), `--session-name <name>` (see [Resuming a Session](focus.md#resuming-a-session); on Claude the name binds `--resume` to that name's session) |
| `ynh uninstall <harness>...` | |
| `ynh update <harness>` | `--trust` (accept the harness again after the update, only at full SHAs; recorded as `update --trust`) ; refreshes top-level and profile includes, and fetches the profile includes of included harnesses and delegates |
| `ynh fork <name>` | `--to <path>`, `--name <new>`, `--format <text\|json>` |
| `ynh ls` | `--format <text\|json>`, `--label <key:value>` (repeatable; only harnesses whose manifest labels include every one), `--source <repo>` (installed from that repository), `--includes <repo>` (includes or delegates to it), `--columns <a,b,...>` (text only). Repeat `--source` or `--includes` for either; different filters must all match. On a terminal, a wide row is cut to fit (INCLUDES and DELEGATES TO, then SOURCE, then LABELS; a cut list ends `… (+N)`); piped output is never cut. A repo is `owner/repo`, `github.com/owner/repo` or an https URL (all the same repository); a subpath narrows it; a local path matches by prefix; never a substring or glob. Empty INCLUDES and DELEGATES TO cells show `-`. JSON output is filtered by all three filters but never cut, and its shape is unchanged |
| `ynh info <harness>` | `<harness>` is an installed id or a path to a harness folder (`.` for the current one), as on `ynh run`, `ynh check` and `ynh delegate add`. `--format <text\|json>`, `--check-updates` (with `--format json`), `--profile` (repeatable, as on `ynh run`), `--focus` (`name` or `namespace:name`; not with `--profile`). The hooks and MCP servers shown are what a run carries, included harnesses' with their source (an included harness's hooks only where its include says `"hooks": true`; the rest are listed as not active). With a profile or focus selected, they are what a run with that selection carries. Profiles and focuses are still listed as declared. A bare run's [`launch_focus`](focus.md#launch-focus) is not applied: pass it as `--focus` to see what a bare run wakes with. `info` only reads: it reaches no network (without `--check-updates`) and writes nothing in the cache. Includes come from the cache, except that the [harness's own repo](harnesses.md) is read at the commit a run would fetch, from a temporary clone when the cache holds another |
| `ynh installed <harness>` | `--format <text\|json>` |
| `ynh schema <name>` | (or `ynh schema --all --format json`) — print embedded JSON schemas |
| `ynh vendors` | `--format <text\|json>` |
| `ynh search [query]` | `--format <text\|json>` |
| `ynh delegate add <harness> <url>` | `--ref`, `--path`, `--profile`, `--focus` (the last two exclusive; each names one of the delegate's own, checked when the delegate is fetched) — `<url>` must be a git URL in one of the [Git URL forms](#ynh-commands); local paths are not supported (see CONTRIBUTING.md "Delegates: remote-only") |
| `ynh delegate remove <harness> <url>` | `--path` |
| `ynh delegate update <harness> <url>` | `--from-path`, `--path`, `--ref` |
| `ynh include add <harness> <url\|path>` | `--path`, `--pick`, `--ref`, `--as <alias>`, `--git`, `--hooks`, `--replace`, `--trust` (accept the harness again after the change, only at full SHAs; recorded as `include --trust`) |
| `ynh include remove <harness> <url>` | `--path`, `--trust` (accept the harness again after the removal, only at full SHAs; recorded as `include --trust`) |
| `ynh include update <harness> <url>` | `--from-path`, `--path`, `--pick`, `--ref`, `--trust` (accept the harness again after the change, only at full SHAs; recorded as `include --trust`) |
| `ynh focus ls <harness>` | `--format <text\|json>` |
| `ynh focus add <harness> <name> <prompt>` | `--profile <name>` |
| `ynh focus remove <harness> <name>` | |
| `ynh focus update <harness> <name>` | `--prompt`, `--profile`, `--clear-profile` |
| `ynh profile ls <harness>` | `--format <text\|json>` |
| `ynh profile add <harness> <name>` | |
| `ynh profile remove <harness> <name>` | (refuses if any focus references it) |
| `ynh profile hook add <harness> <profile> <event> <command>` | `--matcher`, `--timeout <seconds>` (1 to 3600) |
| `ynh profile hook remove <harness> <profile> <event> <index>` | |
| `ynh profile mcp add <harness> <profile> <name>` | `--command`, `--url`, `--type`, `--arg`, `--env`, `--cwd`, `--header`, `--null` |
| `ynh profile mcp remove <harness> <profile> <name>` | |
| `ynh profile mcp update <harness> <profile> <name>` | `--command`, `--url`, `--type`, `--arg`, `--env`, `--cwd`, `--header`, `--clear-args`, `--clear-env`, `--clear-headers` |
| `ynh profile include add <harness> <profile> <url\|path>` | `--path`, `--ref`, `--git`, `--hooks`, `--replace` |
| `ynh profile include remove <harness> <profile> <url>` | `--path` |
| `ynh profile include update <harness> <profile> <url>` | `--from-path`, `--path`, `--ref` |
| `ynh hook add <harness> <event> <command>` | `--matcher`, `--timeout <seconds>` (1 to 3600); top-level harness hook |
| `ynh hook remove <harness> <event> <index>` | top-level harness hook |
| `ynh hook export <harness>` | `--target <settings\|local>` (required), `-v <vendor>` (claude), `--dry-run` — write a harness's hooks into a Claude settings file ([why](hooks.md#running-hooks-in-a-plain-claude-session)) |
| `ynh mcp add <harness> <name>` | `--command`, `--url`, `--type`, `--arg`, `--env`, `--cwd`, `--header`, top-level harness MCP server (no `--null`; harness-level entries cannot be null) |
| `ynh mcp remove <harness> <name>` | top-level harness MCP server |
| `ynh mcp update <harness> <name>` | `--command`, `--url`, `--type`, `--arg`, `--env`, `--cwd`, `--header`, `--clear-args`, `--clear-env`, `--clear-headers` |
| `ynh sensors ls <harness-id\|path>` | `--format <text\|json>` |
| `ynh sensors show <harness-id\|path> <name>` | `--format <text\|json>` |
| `ynh sensors run <harness-id\|path> <name>` (refuses an installed harness that is not accepted; see [Trust](trust.md#the-gate)) | `--cwd <dir>`, `--no-content`, `--sensor-overlay-json <json>` |
| `ynh check <harness-id\|path>` (refuses an installed harness that is not accepted; see [Trust](trust.md#the-gate)) | `--only <a,b>`, `--profile <name>` (flag only; `YNH_PROFILE` is not read), `--cwd <dir>`, `--trust` (a folder only: fetch and accept its full-SHA remote includes and native delegates, as `ynh run <folder> --trust`), `--update-baseline`, `--no-baseline`, `--sensor-overlay <json>`, `--format <text\|json>` |
| `ynh trust [ls\|show\|accept] [harness]` | `--format <text\|json>`; `show` and `accept` also take a folder: `show` lists the commands the folder brings from other repositories (or says it brings none), `accept` accepts them; `show --image <ref>` reads an image's trust labels without starting it, and `--full` also lists what the image executes, from its own ynh. See [Trust](trust.md#inspecting-an-image) |
| `ynh agent run` | refuses an installed harness that is not accepted (see [Trust](trust.md#the-gate)). `--harness <id\|path>`, `--trust` (a folder run only; see [Trust](trust.md#the-full-sha-rule-and-trust-flags)); refuses `--auto-approve` for a harness that is not trusted (see [what follows trust](trust.md#what-follows-trust)), `--task`, `--focus`, `--profile`, `--vendor <name>` (`-v`; `--backend` is the older spelling), `--model`, `--instructions`, `--effort`, `--memory <small\|medium\|large>`, `--convergence-sensor`, `--sensor-overlay`, `--worktree`, `--sandbox`, `--auto-approve`, `--auto-commit`, `--interactive`, `--no-plan`, `--max-turns`, `--max-tokens`, `--max-wall`, `--max-plan-iterations`, `--emit-jsonl`, `--resume`, `--label`, `--telemetry-relay`, `--format <text\|json>`. See [Agent Loop](agent.md) |
| `ynh sources add <path>` | `--name`, `--description` |
| `ynh sources list` | `--format <text\|json>` |
| `ynh sources remove <name>` | |
| `ynh registry add <url>` | |
| `ynh registry list` | `--format <text\|json>` |
| `ynh registry remove <url>` | |
| `ynh registry update` | |
| `ynh backend add <name> <vendor>` | `--base-url` (required), `--auth-token`, `--type`, `--env KEY=VALUE` (repeatable) |
| `ynh backend list` | `--format <text\|json>` |
| `ynh backend remove <name> [<vendor>]` | |
| `ynh image <name>` (refuses a harness that is not accepted and bakes the accepted record; see [Trust](trust.md#ynh-image)) | `--tag`, `--base`, `--from`, `--ref`, `--path`, `--trust`, `--entrypoint <run\|agent>`, `--dry-run`, `--format text\|json` |
| `ynh paths` | `--format <text\|json>` |
| `ynh telemetry registry` | `--format <text\|json>`. See [Telemetry: The registry](telemetry.md#the-registry) |
| `ynh status` | `--format <text\|json>` |
| `ynh ps` | `[<session>]`, `--all`, `--owner <session>` (only the sessions that session started, including endpoint-only delegates, which `ynh stop --owner` does not stop), `--format <text\|json>` or `--json`. `ynh ps <session>` shows one session, whatever its status. Lists, with `bead` and `parent` columns, live, orphaned and unreachable sessions, and delegates known only from an A2A endpoint (idle, or live while a task runs); see [Session presence](presence.md) |
| `ynh logs` | `<address>` (id or `ynh:<id>`) and `--follow` / `-f`. Prints a running delegate session's output, and with `--follow` keeps printing until it ends; see [Reading a delegate's output](presence.md#reading-a-delegate-s-output) |
| `ynh stop` | `[--grace <seconds>] <session>` (id or `ynh:<id>`) or `--owner <session>` (`ynh ps --owner <session>` lists those sessions, plus endpoint-only delegates, which it does not stop). A delegate is told to finish and hand back, and killed only after the grace period (default five minutes, `YNH_STOP_GRACE`). Stops a live session, or every live session that session started; see [Stopping sessions](presence.md#stopping-sessions) |
| `ynh reap` | `--history`, `--dry-run`. Stops orphaned sessions (delegates whose owner is gone), and with `--history` deletes ended and dead records; see [Stopping sessions](presence.md#stopping-sessions) |
| `ynh prune` | |
| `ynh migrate` | `--dry-run`, `--skip-broken`, `--format <text\|json>` (`--json` is the older spelling). Moves the ynh home to the current schema; most commands do this on first use |
| `ynh quarantine <list\|restore\|drop>` | `list`, `restore <name>`, `drop <name>`; `--format <text\|json>` on `list`. Manages harnesses quarantined by a failed migration |
| `ynh baseline <harness-id\|path>` (`--explain` refuses a harness that is not accepted, since it runs the sensors; without it the command only reads; see [Trust](trust.md#the-gate)) | `--explain`, `--cwd <dir>`, `--format <text\|json>`. Reports what a harness's ratchet currently forgives. Takes an installed id or a folder, as `ynh check` does |
| `ynh version` | `--format <text\|json>` (`ynh --version` is the same command) |
| `ynh help [command]` | Also `ynh <command> --help`; `ynh help` lists the commands |
| `ynh mcp-exec` | Internal, not typed: `--env-file <path> -- <command> [args...]`. Starts an MCP server with its secrets filled in from an env file |
| `ynh mcp-headers` | Internal, not typed: `--env-file <path> -- "Name: value" ...`. Prints a remote MCP server's headers as JSON, with `${VAR}` filled in from an env file |
| `ynh delegate-run` | Internal, not typed: `start`, `status`, `cancel`, `supervise`. Runs a `delegates_to` delegate as its own detached session |
| `ynh permission-check` | Internal, not typed: `--expect <mode>`, `--event <user_prompt\|pre_tool>`. The UserPromptSubmit and PreToolUse hooks of a one-shot Claude Code session. They stop the session (exit 2 on the prompt, a denied tool as the backstop) when Claude opens in a different permission mode than the level ynh resolved |
| `ynh delegate-mcp` | Internal, not typed: `--parent <id>`, `--folder <dir>`, `--max-wait <seconds>`. The MCP server for a parent's A2A delegates |
| `ynh inbox-mcp` | Internal, not typed: `--harness <run name>`, `--session <id>` (`YNH_SESSION_ID` when not given). The MCP server an interactive session uses to take a task delegated to its harness ([Delegating to a live session](delegate-sessions.md#delegating-to-a-live-session)) |
| `ynh inbox-hook` | Internal, not typed: `--harness <run name>`, `--vendor <vendor>`, `--event <before_prompt\|on_stop\|deliver>`. The hook an interactive session of a harness that can take tasks runs to be told a task is waiting in its inbox ([Delegating to a live session](delegate-sessions.md#delegating-to-a-live-session)), or that a delegate of its own asked a question or finished ([Notices to the owning session](delegate-sessions.md#notices-to-the-owning-session)). On OpenCode the generated plugin runs `--event deliver` while the session is open and adds what it prints to the session; the `before_prompt` and `on_stop` hooks only record when a turn starts and ends |
| `ynh stop-hook` | Internal, not typed: `--vendor <vendor>`, `--event <after_tool\|before_prompt>`. The hook a delegate's session runs to be told its parent asked it to stop ([Stopping a delegate](delegate-sessions.md#stopping-a-delegate)) |
| `ynh parent-mcp` | Internal, not typed: `--record <path>`, `--max-wait <seconds>`. The MCP server a delegate session uses to ask its parent |
| `ynh doctor` | diagnose the setup: vendor availability, installed-harness integrity, symlink health, launcher on PATH, delegates that no longer resolve (every depth: a delegate's own `delegates_to` are walked too, each finding naming the chain that reached it, such as `desk > worker > reviewer`; a harness reached by two routes is walked once, so a cycle ends and each broken `delegates_to` entry is reported once, by the harness that declares it (two entries naming one missing harness are two findings); the root, reached again through its own source or by its name, is skipped as a run skips it; it checks what a run of the harness would need, read from disk and the cache without fetching), quarantine, Claude hook wiring, and the a2a CLI route for a harness with A2A delegates (the `a2a` binary and its version, the vendored skill, Codex's sandbox and the vendor's allow rule for `a2a`; warnings only, see [delegate sessions](delegate-sessions.md)), and the vendor's allow rule for the `ynh-delegates` MCP tools for the same harnesses (read from the vendor's settings files, so a rule given on a command line is not seen; Cursor is noted, not checked; warnings only, see [Allowing the tools](delegates-reference.md#allow-rules-for-the-tools)). Read-only; every finding carries the command that fixes it |

## ynd Commands

| Command | Key Flags |
|---------|-----------|
| `ynd create <type> <name>` | |
| `ynd validate [path]` | `--harness` |
| `ynd lint [path]` | `--harness` |
| `ynd fmt [path]` | `--harness` |
| `ynd compose <source>` | `--harness`, `--profile` (repeatable), `--format <text\|json>` (default `json`) |
| `ynd compress [files...]` | `-v`, `-y`, `--restore`, `--list-backups`, `--pick` |
| `ynd inspect` | `-v`, `-y`, `-o` |
| `ynd preview <source>` | `-v`, `-o`, `--harness`, `--profile`, `--focus` |
| `ynd diff <source>` | `-v`, `--harness`, `--profile`, `--focus` |
| `ynd export <source>` | `-v`, `-o`, `--harness`, `--profile`, `--focus`, `--path`, `--merged`, `--format <vendor\|agent-plugin>`, `--clean`, `-y` |
| `ynd marketplace build` | `-v`, `-o` |
| `ynd conformance [<spec>...]` | `--id`, `--implementation`, `--vectors`, `--format <text\|json>`. Runs the specs' test vectors against ynh or another implementation; see [Conformance](conformance.md) |
| `ynd migrate <path>` | `-n`/`--dry-run`, `-y`/`--yes`. Moves a harness to the current manifest layout in place, and folds a root build config into the registry index (refuses a name conflict, or a harness outside `metadata.harnessRoot`, changing nothing) |
| `ynd validate-output` | `--schema <name\|path>`, JSON on stdin. Validates a response against a CLI schema |
| `ynd version` | `--format <text\|json>` |
| `ynd help` | Also `ynd <command> --help` |

See [ynd Developer Tools](ynd.md) for detailed command documentation.

## Structured Output

Commands that take `--format json` emit machine-readable output conforming to [Structured CLI Output](cli-structured.md). Current emitters:

| Command | Structured fields |
|---------|-------------------|
| `ynd compose` | Composed harness: `name`, `version`, `description`, `default_vendor`, `artifacts` (with source), `includes`, `delegates_to` (each with its `transport` (`a2a` or `native`, as resolved) and `transport_from` (`entry`, `harness` or `default`: where it came from), its `profile` or `focus` when the entry names one, and its `mcp_servers`, composed with that selection applied: the servers the delegate carries for itself (in its subagent when `native`, in its own session when `a2a`), not the parent session's, each with a `source` of `root` for the delegate's own or its include chain; read from disk and the cache only, with `mcp_servers_error` when they cannot be read), `hooks` (what a run carries: the hooks of included harnesses whose include says `"hooks": true`, each with its `source`, then the root's own; `hooks_not_active` names the included harnesses whose hooks are declined, and `hooks_error` says why included hooks could not be composed), `mcp_servers` (what a run carries: the servers of every harness the includes reach, then the root's own, each with a `source` of `root` or the include chain; `mcp_servers_error` when two includes conflict), `profiles` (object keyed by name; see breaking change note below), `focuses`, `launch_focus` (when set), `sensors` (the root's own and those its direct includes declare, an included one with its `origin`; `sensors_error` when they cannot be merged), `counts` |
| `ynh sensors ls <harness-id\|path>` | Array of sensor summaries: `name`, `category`, `role`, `source_kind`, `format`, `inline_focus` (bool), see [Sensors](sensors.md) |
| `ynh focus ls <harness>` | Array of focus summaries: `name`, `profile` (when set), `prompt` in full — the text view abbreviates, JSON does not |
| `ynh profile ls <harness>` | Array of profile summaries: `name` plus counts of `hooks`, `mcp_servers`, `includes`, `env_passthrough` — `ynh info` resolves one in full |
| `ynh sensors show <harness-id\|path> <name>` | Resolved sensor object with inline-focus expansion |
| `ynh sensors run <harness-id\|path> <name>` | Sensor run result: `kind`, `exit_code`, `duration_ms`, `output` (raw signal, no `passed` field; pass/fail is loop-driver policy) |
| `ynh trust` | Array of harness trust states: `harness`; `source`, `source_type` (such as `git` or `local`), `ref` and `sha`, the provenance of the install (`ref` is the branch or tag tracked and `sha` the commit resolved; a local-path install has its path as `source`, `source_type` `local`, and no `ref` or `sha`); `digest`, the fingerprint of everything to review; `executables`, the sensor commands; `hooks`; `mcp_servers`; `state` (`unreviewed`, `accepted`, `changed`, `newer-scheme`, `no-commands` or `unavailable`); `newer_scheme_note`, present only with state `newer-scheme`, [when a newer ynh accepted the harness](trust.md#when-two-ynh-versions-share-a-home); `accepted_digest` and `accepted_at` (RFC3339), present when the harness has been accepted; `legacy_digest`, true when the accepted digest predates hooks and MCP servers being covered, which is why the state is `changed`; `undeclared_env`, names only of the variables these commands inherit that `env_passthrough` never declared; and `problems`, why the set could not be read in full, present only with state `unavailable`, when `digest` is empty. `hooks` are the hooks a run carries, a hook from an included harness (which consented with `"hooks": true`) with its `source`. `mcp_servers` are the servers a run carries: the harness's own, those of its included harnesses, each with its `source` (the include chain), and those its `native` delegates carry, each with its `delegate` (a delegate's servers are not the session's; an `a2a` delegate's are reviewed under its own trust grant, and not listed). That meaning is new, and the [`trust-counts-composed-mcp-servers`](cli-structured.md#wire-contract-capability-version-format-json) feature tells a consumer it gets it. `ynh trust show <harness>` returns one object of the same shape; `ynh trust show <folder>` returns `{harness, includes[]}` instead, each include with `key`, `ref`, `sha` (when pinned), `state` and `commands`. Reports what a harness will execute; the [trust gate](trust.md#the-gate) refuses to run an installed harness that is `unreviewed`, `changed`, `newer-scheme` or `unavailable`. See [Trust](trust.md) and [Sensors](sensors.md). `ynh trust show` adds an optional `launch_focus` object (`name`, `profile`, `prompt`) when the harness declares a [launch focus](focus.md#launch-focus), an optional `delegate_focuses` array (`delegate`, `name`, `profile`, `prompt`) when a `delegates_to` entry selects a [focus of a delegate](focus.md#focus-of-a-delegate), both covered by `digest`, and an optional `workspace` object (`allow_list`, `remote_install`, `entries[]` with `requested`, `resolved`, `refused`, `allow_list_covers`) when the harness requests [workspace folders](workspace.md). `ynh trust show` and `ynh trust accept` also carry `auto_approve` (`none`, `edits` or `all`: the level the harness opens at when run unattended), `auto_approve_from` (one of `call`, `entry`, `flag`, `harness`, `delegate_default`, `caller_cap`, `project`, `default`, `interactive` or `content`; `harness` for a level the harness declares, `default` for `all`, `content` for `none` because the harness's instructions, skills, agents, rules or commands changed since you accepted it) and, when a `delegates_to` entry declares one, `delegate_levels` (`<delegate>: <level>`) and, when the level is `all`, `auto_approve_as_root` (as root, Claude Code opens `all` only when `IS_SANDBOX=1` or `CLAUDE_CODE_BUBBLEWRAP` is set, else ynh refuses a Claude Code run at `all`; other vendors are unaffected, whatever the harness's default vendor); the level is covered by `digest` only when declared. They also carry `a2a_delegates`, the whole tree of a2a delegates below the harness, each with `delegate`, `parent`, `depth`, `id`, `state`, `digest`, `auto_approve`, `auto_approve_from`, what it runs (`executables`, `hooks`, `mcp_servers`, `workspace`) and `problem`; `trust accept` adds `accepted_delegates` (`id`, `digest`), and a record accepted through a parent has `accepted_with`. `ynh trust show --image <ref> --format json` returns `image`, `labels` (`harness`, `trust_digest`, `content_digest`, `trust_via`, `source`, `sha`; each `null` when the image does not carry it) and, with `--full`, `trust`: the image's own trust show block |
| `ynh doctor` | Setup diagnosis: `summary` (`checks`, `errors`, `warnings`) and `checks[]`, each with `name`, `title`, `status` and `findings[]` (`severity`, `subject`, `message`, `remedy`). Exit status is 0 regardless; gate on `summary.errors` |
| `ynh agent run` | Run result: `exit_code`, `reason`, `converged`, `budgets`/`budget_sources`/`consumed` with `bound_by`, `convergence`, `sensors[]`, `changed_files`, `warnings` (an array of `{message, fix}`, `[]` when none; not `ynh doctor`'s integer count) — see [Agent](agent.md#run-result) |
| `ynh baseline <harness-id\|path>` | What the ratchet forgives: per-sensor `recorded`, `recorded_at`, `forgiven`, and under `--explain` the `findings` themselves — see [Sensors](sensors.md#reading-the-ratchet) |
| `ynh check <harness> --calibrate` | Calibration result: `verdict` (`calibrated`\|`broken`), per-sensor `status` (`calibrated`\|`failed`\|`uncalibrated`\|`error`) with `expected`/`observed` — see [Sensors](sensors.md#reference-proving-a-sensor-still-observes) |
| `ynh check <harness>` | Gate result: `verdict` (`pass`\|`blocked`), `summary` counts, `profile` (when `--profile` was given), `sensors[]` with `status`, `tolerance`, `tolerance_source` (when not the declared one), `new_count`/`known_count`, and `baseline` when a ratchet is in play; see [Sensors](sensors.md#tolerance) |
| `ynh fork <name>` | Envelope (`capabilities`, `ynh_version`, `name`, `path`, `installed_from`) — see [ynh fork output](#ynh-fork-output) below |
| `ynh info <name>` | Envelope (`capabilities`, `ynh_version`, `harness`) wrapping a single harness object — see [Envelope and harness fields](#envelope-and-harness-fields) below |
| `ynh installed <name>` | Envelope (`capabilities`, `ynh_version`, `id`, `installed`) where `installed` mirrors the on-disk `.agents/harness/installed.json` (including `resolved[]` commit SHAs). Schema: `cli/installed.schema.json` |
| `ynh ls` | Envelope (`capabilities`, `ynh_version`, `harnesses`) wrapping an array of harness objects — same shape as `ynh info`, plus `artifacts`, minus `manifest`; both carry `auto_approve` and `auto_approve_from` (`harness` or `default`), the level the harness opens at when run unattended |
| `ynh schema <name>` | The raw JSON schema for the named CLI command (e.g. `version`, `list`, `info`, `installed`, `error`). With `--all --format json`: a manifest `{capabilities, ynh_version, schemas: {...}}`. See [Published JSON Schemas](schema-cli.md). |
| `ynh telemetry registry` | ynh's telemetry registry, a bare object in the shape every tool of the family prints: `tool`, `version`, `semantic_conventions` (`name`, `version`, `schema_url`), `attributes` (each `id`, `type`, optional `members`, `brief`, `stability`, optional `examples` and `annotations`), `standard_attributes`, `spans` (`name`, `kind`, `brief`, `attributes`), `events` (`name`, `brief`, `attributes`), `metrics` (`name`, `instrument`, `unit`, `brief`, `attributes`). A signal's `attributes` are `{name, requirement_level, cardinality?}`. See [Telemetry: The registry](telemetry.md#the-registry) |
| `ynh paths` | `home`, `config`, `harnesses`, `symlinks`, `cache`, `run`, `bin` — all absolute paths resolved for the current `$YNH_HOME` |
| `ynh search [query]` | Array of result objects: `name`, `description`, `keywords`, `repo`, `path`, `vendors`, `version`, `from` (`type`, `name`) |
| `ynh vendors` | Array of vendor objects: `name`, `display_name`, `cli`, `config_dir`, `available` (bool), `supports_initial_prompt` (bool), `supports_resume` (bool: whether the vendor's CLI can continue a previous interactive session at all; true for every current vendor, so it does not mean a specific session can be pinned, which also needs a readable local session store), and from v0.20.0 `supports_agent_run` (bool: `ynh agent run` can drive it), `supports_effort` (bool: `ynh agent run` takes a reasoning effort for it; `copilot` is false, though a Copilot CLI [delegate](delegates-reference.md#model-and-effort) takes one), `supports_context` (bool: it takes a context level; OpenCode only for a session whose model ynh knows), `key_env` (the variables its CLI reads a key or token from; empty for `opencode`, whose variables depend on the provider) and `key_required` (bool: false for every vendor today, as each also works from a stored sign-in or needs none). Plus one row per configured local model backend (see [Local Model Backends](vendors.md#local-model-backends)) — `name` becomes the `<backend>/<vendor>` or, when models were discoverable, `<backend>/<vendor>/<model>` spec `-v` accepts. A backend row has `supports_agent_run` false and an empty `key_env`, as its key comes from `config.json` |
| `ynh version` / `ynd version` | `version` (release), `capabilities` (wire-contract). See [Wire-contract capability](cli-structured.md#wire-contract-capability-version-format-json). |
| `ynh sources list` | Array of source objects: `name`, `path`, `description`, `harnesses` (discovery count) |
| `ynh backend list` | Array of objects: `backend`, `vendor`, `type`, `base_url`, `has_auth_token` (bool), `models` (array, present when live-discoverable) |

Human-readable tabwriter output remains the default for every command. Structured mode is strictly opt-in.

### `ynd compose`: `profiles` field shape (breaking change)

As of this release, `ynd compose --format json` emits `profiles` as a **map keyed by profile name** rather than an array of names. Each value carries the full content of the profile so consumers can render and diff state without re-parsing the manifest:

```json
{
  "profiles": {
    "thorough": {
      "hooks": {
        "before_tool": [{"command": "echo before"}]
      },
      "mcp_servers": {
        "github": {"command": "gh", "args": ["mcp"]}
      },
      "includes": []
    }
  }
}
```

Empty case is `"profiles": {}` (empty object), no longer `"profiles": []`. This change is **not backwards-compatible**: decoders written against the old array shape will fail. Update consumers to decode `profiles` as a `map[string]<profile-content>` before upgrading the binary.

### `ynd compose` source argument

`ynd compose <source>` accepts three forms of source:

- **Filesystem path** — absolute, relative, or anything that exists on disk.
- **Canonical harness id** from `ynh ls --format json` — `local/<name>` or `<host>/<org>/<repo>/<name>`. Resolved against installed harnesses; no clone is attempted.
- **Git URL** — falls through when the input is neither a path nor an installed canonical id.

`ynd preview`, `diff`, and `export` accept the same forms through the shared resolver.

### Envelope and harness fields

`ynh ls --format json` and `ynh info <name> --format json` share the same envelope shape:

```json
{
  "capabilities": "0.x.y",
  "ynh_version": "0.x.y",
  "harnesses": [ /* ynh ls — array */ ]
}
```

`ynh info` returns `"harness": { … }` (singular) instead of `"harnesses"`, with the same per-harness fields plus `manifest` (the raw `.agents/harness/plugin.json` body).

Per-harness fields:

| Field | Description |
|-------|-------------|
| `name` | Harness name |
| `kind` | Install kind: `local-fork` (pointer-shaped, registered via `ynh fork`), `local`, `registry`, `git`, or `-` for pre-migration entries |
| `version_installed` | Version recorded in the harness manifest |
| `version_available` | Latest version known upstream — **omitted** if `--check-updates` was not passed or the upstream check failed (the "unknown" state) |
| `description` | Optional human description |
| `default_vendor` | Vendor for `ynh run` without `-v`, and `ynh agent run` without `--vendor` |
| `path` | Absolute path to the installed harness directory |
| `ref_installed` | Currently installed Git ref or SHA — omitted when there is no Git provenance |
| `ref_available` | Latest Git SHA known upstream — same omission rules as `version_available`. For registry harnesses this is the registry entry's recorded SHA (may lag the actual source); for git harnesses it equals `sha_available` |
| `sha_available` | Live upstream SHA from a fresh `git ls-remote` against `installed_from.source` at the recorded `installed_from.ref` — answers "has the source moved since I installed?" independently of registry freshness. Omitted with the same rules as `ref_available` |
| `is_pinned` | `true` iff `ref_installed` matches `^[0-9a-f]{40}$` (a full commit SHA). Tags, branches and abbreviated SHAs are floating |
| `installed_from` | Provenance object — `source_type`, `source`, optional `ref`, `sha`, `path`, `registry_name`, `installed_at`, `forked_from` |
| `installed_from.ref` | Branch/tag/SHA recorded at install time — the ref this harness actually tracks. Empty for pre-migration installs (re-run `ynh update <name>` to backfill) |
| `installed_from.sha` | Resolved commit SHA at install time. Empty for pre-migration installs |
| `installed_from.forked_from` | Upstream a forked harness was copied from — `source_type`, `source`, `version`, `sha`, optional `ref`, `path`, `registry_name`. Absent on non-fork installs |
| `artifacts` | (`ynh ls` only) Counts: `skills`, `agents`, `rules`, `commands` |
| `includes` | Array of include objects: `git`, `ref_installed`, `ref_available`, `is_pinned`, optional `path`, `pick`. A `local` include has an empty `git` and carries `local`, its path as declared in the manifest |
| `delegates_to` | Array of delegate objects: `git`, `ref_installed`, `ref_available`, `is_pinned`, `transport` (`a2a` or `native`, as resolved) and `transport_from` (`entry` when the entry sets it, `harness` when the harness's `transport` default does, else `default`, which is a2a), optional `path`, optional `auto_approve` and `auto_approve_from` (`entry`) when the entry declares a level for the delegate's unattended runs, optional `profile` or `focus` when the entry selects one of the delegate's own (see [Profile or focus of a delegate](harnesses.md#profile-or-focus-of-a-delegate)), and optional `model`, `model_from`, `effort` and `effort_from`: what the delegate opens with when a call names none, and whether the entry, the delegate's own default or the vendor's gave it ([Model and effort](delegates-reference.md#model-and-effort)). Text output shows them as `profile=<name>` / `focus=<name>` and `transport=<value> (<origin>)` in `ynh info` and `ynd compose`, and `(profile <name>)` / `(focus <name>)` in `ynh ls` |
| `labels` | The harness's own run labels from its manifest, `key` to `value`. Absent when it declares none. Not the run's merged labels: `config.json`, `YNH_LABELS` and `--label` are per run. `ynh ls --label key:value` filters on them |
| `mcp_servers` | (`ynh info` only) The MCP servers a run carries, sorted by name: those of every harness the includes reach, then the harness's own. Each has `name`, `source` (`root` for the harness's own, or the include chain that supplied it, such as `eyelock/a > eyelock/b//path`, as `ynd preview` names it) and the `command` or `url` as written. Includes are read from disk and the cache only, never fetched |
| `mcp_servers_error` | (`ynh info` only) Present when the includes' servers could not be read (an include not in the cache, or two includes declaring one server differently). `mcp_servers` then lists only the harness's own; run `ynh update` to fill the cache |
| `hooks` | (`ynh info` only) The hooks a run carries, sorted by event; within an event in the order a run fires them, those of included harnesses whose include says `"hooks": true` first, then the harness's own. Each has `event`, `source` (`root` for the harness's own, or the include chain, as for `mcp_servers`), `command` (an included `./` script at the path the session runs it from, as `ynd compose` shows it), and `matcher` and `timeout` when set. Includes are read from disk and the cache only, never fetched |
| `hooks_not_active` | (`ynh info` only) Present when an included harness declares hooks a run does not carry, because its include does not say `"hooks": true`: one `event` and `source` per event, sorted by event |
| `hooks_error` | (`ynh info` only) Present when the includes' hooks could not be read (an include not in the cache, or a hook script outside its included harness). `hooks` then lists only the harness's own |
| `selection` | (`ynh info` only) Present when `--profile` or `--focus` was given; `mcp_servers` and `hooks` are then what a run with that selection carries. `focus` is the `--focus` value as given; `profiles` are the profiles applied, as `--profile` takes them (`name` for the harness's own, `namespace:name` for an included harness's), including the one a focus names. A selection info cannot honour is an `invalid_input` error: both flags, a profile or focus not defined, or a namespaced one whose includes are not in the cache |
| `manifest` | (`ynh info` only) Raw `.agents/harness/plugin.json` body, JSON-compacted |

#### `--check-updates` flag

`ynh info` and `ynh ls` accept `--check-updates` together with `--format json`. The flag opts in to upstream lookups for `version_available`, `ref_available`, and `sha_available`. Without it, those fields are always omitted (the "unknown" three-state).

What gets probed:

- **Includes and delegates** (per `git`, with a remote URL): `git ls-remote` against the upstream URL, targeting the recorded install ref (`installed.json.resolved[].ref`) — the branch the cache actually tracks. Falls back to the manifest ref for pre-migration installs. **Pinned entries** (`is_pinned: true`) probe `HEAD` instead of re-resolving the pinned SHA — otherwise a pinned entry could never appear behind upstream.
- **Registry-installed harnesses**: configured registries are walked. The matching entry's version → `version_available`; the entry's recorded SHA → `ref_available` (maintainer-controlled, may be stale). A live `ls-remote` against `installed_from.source` at `installed_from.ref` → `sha_available`.
- **Git-installed harnesses**: live `ls-remote` against `installed_from.source` at the recorded ref → `ref_available` and `sha_available` (identical for this source type).
- **Local-only harnesses** (no `installed_from`, or `source_type: "local"` without a remote): no probe possible — fields stay omitted.

> Note: `--check-updates` performs network calls. Failures degrade silently — fields are simply omitted, the command does not error. Default `info` and `ls` calls (without the flag) remain offline, fast, and deterministic. Each distinct remote and ref is asked once per command, however many harnesses and includes use it, and the registries are fetched once. Probes run concurrently (bounded fan-out) so a multi-include harness does not serialize the network.

Three-state rendering on the consumer side:

- Field omitted ⇒ **unknown** (probe failed, not requested, or no upstream)
- Field present and equal to `*_installed` ⇒ **up-to-date**
- Field present and different from `*_installed` ⇒ **update available**

The `is_pinned` rule is the same on harnesses and includes:

- `ref_installed` matches `^[0-9a-f]{40}$` ⇒ `"is_pinned": true` (a full commit SHA)
- Anything else (tag, branch, `main`, `HEAD`, an abbreviated SHA, empty) ⇒ `"is_pinned": false`

### ynh fork output

`ynh fork <name> --format json` returns a single result object (not an array):

```json
{
  "capabilities": "0.x.y",
  "ynh_version": "0.x.y",
  "name": "demo",
  "path": "/absolute/path/to/fork",
  "installed_from": {
    "source_type": "local",
    "source": "/absolute/path/to/fork",
    "installed_at": "<timestamp>",
    "forked_from": {
      "source_type": "git",
      "source": "github.com/org/demo",
      "sha": "abc123",
      "version": "0.1.0"
    }
  }
}
```

`forked_from` captures the upstream provenance of the harness at the time of the fork. If the source harness had no upstream (a bare local install), `forked_from.source_type` is `"local"` and `forked_from.source` is the installed directory path.

`ynh fork` self-registers the new fork: a pointer file at `~/.ynh/installed/<name>.json` records `<path>` as the install location, and a launcher script is generated at `~/.ynh/bin/<name>`. The fork is immediately visible in `ynh ls` and runnable via `ynh run <name>` — no follow-up `ynh install` needed. Edits to the source tree are live; YNH never copies it.

`ynh fork` refuses a harness fetched from elsewhere that holds a symlink leading out of it, or names a [source a fetched harness may not name](harnesses.md#sources-a-fetched-harness-may-not-name).

`ynh fork` refuses to register if a flat install of the same name already exists (either a pointer or a tree at `~/.ynh/harnesses/<name>/`). Namespaced installs of the same name are unaffected — they remain accessible via `name@org/repo`. Uninstall the conflicting flat install first if you want the fork to take that name.

**`--name <new>`** registers the fork under a different name without uninstalling the source — the common case where a user wants to keep the upstream installed and fork a copy alongside it. The fork tree's `.agents/harness/plugin.json` is rewritten so its `name` field matches the registration; upstream identity survives in `installed_from.forked_from`. The new name is validated against the same regex as harness names (`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`). If `--to` is omitted, the default destination uses the new name (`<cwd>/<new>`).

`ynh uninstall <name>` for a fork removes the pointer file (and launcher, run dir, sources entry) but leaves the source tree on disk: the user owns it. To delete the tree as well, remove the directory after uninstalling. The confirmation names the tree as `Source tree left in place: <path>` only when a directory is still there; if it was already deleted, that line is omitted.

If the source path recorded in a pointer no longer exists when the fork is loaded, `ynh` prints an actionable error directing the user to either restore the directory or run `ynh uninstall <name>`. There is no auto-relocate in this version.

A `ynh install` over an existing install that is refused, for example because an include cannot be fetched or two includes declare one sensor, leaves the existing install, its record and its launcher as they were.

`ynh update` refuses to run on a fork and prints an explanatory error. To incorporate upstream changes, re-install the original and fork again.

When `ynh update` finds a new commit for a Git or registry install, or has to clone its source afresh (after the cache is cleared), it replaces the installed copy with the source as it is now, so a file deleted or moved upstream is gone and a file added by hand to the installed copy goes with it. The update fails, and the installed copy is left as it was, if the new source does not load, no longer has the install's `--path`, holds a symlink that leads out of the repository, drops its manifest, names the harness differently (for these two, uninstall it and install again), or names a [source a fetched harness may not](harnesses.md#sources-a-fetched-harness-may-not-name). An update that is killed part way can leave a `.update-*` folder in `~/.ynh/harnesses/`; its `old` folder, if there is one, is the previous copy. Delete it once no update is running and the harness loads.

An installed harness that no longer loads (an upgrade can refuse a tree an earlier ynh accepted) stays manageable. `ynh trust ls` lists it as `unavailable`. `ynh uninstall` removes it. For a Git or registry install, `ynh update` fetches the recorded source and, if that loads and is not refused, replaces the installed copy with it, so files the source no longer has are removed. The installed copy is left as it was if the source does not load either, or loads but is refused, for example because it names a [source a fetched harness may not](harnesses.md#sources-a-fetched-harness-may-not-name).
