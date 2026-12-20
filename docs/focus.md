# Focus

A focus is a named binding of a prompt to an optional profile. It captures a recurring intent — "review staged changes", "audit dependencies", "summarise this release" — so the same harness can be run for that specific job in a single, repeatable invocation.

## Why Focus Matters

Profiles change *how* a harness runs (hooks, MCP servers, includes). Prompts express *what* the agent should do. The two are usually paired: a "security audit" prompt only makes sense when the audit profile's tools are loaded; a "format docs" prompt only matters when the formatter MCP is available. Focus encodes that pairing once so operators do not have to remember the right `--profile` + prompt combination each time.

A focus is the unit of automation. CI pipelines, schedulers, and loop drivers can drive a harness by name (`ynh run my-harness --focus security`) instead of by ad-hoc command construction.

## Manifest Format

Focuses live under the `focuses` key in `.agents/harness/plugin.json`. Each focus name maps to an object with a required `prompt` and an optional `profile`:

```json
{
  "name": "my-harness",
  "version": "0.1.0",
  "profiles": {
    "ci": { "hooks": { "before_tool": [{"command": "./scripts/strict-lint.sh"}] } },
    "security": { "mcp_servers": { "sast": {"command": "semgrep-mcp"} } }
  },
  "focuses": {
    "review":   { "prompt": "Review the staged changes and report findings." },
    "audit":    { "prompt": "Audit the codebase for vulnerabilities.", "profile": "security" },
    "ci-check": { "prompt": "Run the CI checklist and report failures.", "profile": "ci" }
  }
}
```

When `--focus audit` is used, the harness runs with the `security` profile loaded *and* the audit prompt as the initial instruction. A focus without a `profile` runs against the top-level (default) configuration.

## Selection

Focus is selected through a flag or environment variable:

| Method | Example | Precedence |
|--------|---------|------------|
| `--focus` flag | `ynh run my-harness --focus audit` | Highest |
| `YNH_FOCUS` env var | `YNH_FOCUS=audit ynh run my-harness` | Middle |
| _(none)_ | `ynh run my-harness` | Lowest: interactive, top-level config (or the harness's [launch focus](#launch-focus), if it declares one) |

The `--focus` flag is supported on `ynh run`, `ynd preview`, `ynd diff`, and `ynd export`. When both the flag and the environment variable are set, the flag wins.

## Focuses of Included Harnesses

A focus of an included harness is selected as `namespace:name`, where the namespace is the included harness's name or the `as` alias on the include:

```bash
ynh run my-harness --focus github:triage
```

The focus's prompt is the run's prompt, and its `profile`, if any, is applied to that included harness only. The root's configuration is unchanged. The namespace, the `:` separator and the ambiguity rule are described in [Profiles and focuses of included harnesses](profiles.md#profiles-and-focuses-of-included-harnesses).

`--focus namespace:name` is the only way to run an included harness's focus. A harness's [launch focus](#launch-focus) cannot name one.

## Mutual Exclusivity

`--focus` and `--profile` are mutually exclusive. A focus already names a profile (or names "no profile" by omission); accepting `--profile` alongside it would create ambiguity over which profile wins.

Similarly, `--focus` is mutually exclusive with a trailing prompt on `ynh run` — the focus carries its own prompt and a second prompt would be silently dropped.

```
$ ynh run my-harness --focus audit --profile security
Error: cannot use --focus and --profile together (focus includes a profile)

$ ynh run my-harness --focus audit -- "and also format the docs"
Error: cannot use --focus and a trailing prompt together (focus includes a prompt)
```

## Non-Interactive Implication

Specifying `--focus` implies non-interactive mode by default — the focus prompt is fed to the vendor CLI as the initial instruction and execution proceeds without further user input. Pass `--interactive` alongside `--focus` to override and keep the session interactive after the focus prompt is delivered.

## Launch Focus

A harness can declare the focus it always wakes with, so launching it with no arguments starts a useful session instead of an empty one:

```json
{
  "focuses": { "wake": { "prompt": "Begin: act on your wake block", "profile": "live" } },
  "launch_focus": "wake"
}
```

`launch_focus` is the name of one of the harness's own `focuses`, never an included harness's `namespace:name` focus or a delegate's focus. It is read by `ynh run` and nothing else. To run an included harness's focus, pass it explicitly with `--focus namespace:name` (see [Focuses of Included Harnesses](#focuses-of-included-harnesses)).

| You run | What happens |
|---------|--------------|
| `ynh run h` (no `--focus`, no prompt) | Same as `--focus wake --interactive`: an interactive session, the focus prompt as the first message, the focus's profile applied. ynh prints one stderr line saying it is using `launch_focus` `wake`. The generated launcher (`exec ynh run "local/<name>" "$@"`) with no arguments is this case. |
| `ynh run h --focus other` | Unchanged: that focus, one-shot unless `--interactive`. The launch focus is not involved: not its prompt, not its profile, and its interactive session does not leak in. A dispatcher running `worker --focus next` still gets a run that exits. |
| `ynh run h -- "text"` | Your prompt replaces the launch focus's prompt, but the launch focus's profile still applies. Interactivity is as it always was: one-shot unless `--interactive`. |
| `ynh run h --resume` | The launch focus's profile applies. Its prompt is not sent, for the same reason a focus prompt is not: a resume continues a task. If there is nothing to resume and ynh starts a new session, that session is a bare launch and the prompt is sent. |
| `ynh agent run`, delegation | Not applied: no wake prompt, no forced interactive session. Neither goes through `ynh run`, and nothing on their paths reads the field. A delegate runs a focus only when its `delegates_to` entry names one (see [Focus of a delegate](#focus-of-a-delegate)). |

There is no off switch. An explicit prompt is how you get a session that does not wake with the launch focus. A `--profile` (or `YNH_PROFILE`) you pass wins over the launch focus's profile.

On a vendor that cannot start an interactive session with a first message, ynh warns, naming the vendor, that the launch focus prompt cannot be sent, and starts the session bare with the profile only. It never drops the prompt silently.

Because the launch focus's prompt steers every session of the harness, `ynh trust show` lists it and the trust digest covers it. A harness without `launch_focus` keeps the digest it had.

`ynd validate` errors when `launch_focus` names a focus that is not one of the harness's own (including a `namespace:name` value or a delegate's focus), or one that has no prompt, and `ynh run` refuses to start such a harness. It also warns, for the vendors the harness targets, when a vendor has no way to deliver `on_session_start` output to the model (see [Hooks](hooks.md#on-session-start-output-becomes-model-context)), since a wake prompt that relies on that output would find nothing.

## Resuming a Session

`ynh run <harness> --resume` (or `--resume=<id>`) continues a previous session
instead of starting one. What reaches the resumed session:

- **A trailing prompt** (`-- "<prompt>"`) is delivered to it. With
  `--interactive` the session stays open with the prompt as its next message;
  without, it is a one-shot run, as on a cold launch.
- **A focus prompt is not delivered.** `--resume --focus <name>` still applies
  the focus's profile, but a focus prompt starts a task and a resume continues
  one, so a caller that re-sends a stored command with `--resume` does not
  repeat the task. If there is nothing to resume and ynh falls back to a cold
  launch, the focus prompt is used as normal, because that is a new session.

| Vendor | Resume with a prompt |
|--------|----------------------|
| Claude | Supported, interactive and one-shot |
| Codex | One-shot only (`codex exec resume`); refused with `--interactive` |
| Copilot | Supported, interactive (`-i`) and one-shot (`-p`); confirmed through `ynh run` on Copilot CLI 1.0.105 |
| Cursor | Supported, interactive (positional prompt) and one-shot (`-p`); confirmed through `ynh run` on cursor-agent 2026.10.22 |
| OpenCode | Supported, interactive (`--prompt`) and one-shot (`opencode run -s <id> -- <prompt>`); confirmed by hand on OpenCode 2.2.3 |

Where a vendor refuses, ynh stops before launching with an error naming it
(for example `codex cannot resume a session interactively with a prompt; drop
--resume or the prompt`). The prompt is never dropped silently.

On Cursor, and on Codex for a harness that carries skills, `--resume` continues the
newest session that started in any snapshot of the harness, by id, in the newest
snapshot. On Codex for a harness with no skills, which starts in your project, it
continues the newest session in that folder that carries the harness's marker line.
With none found it stops
with an error naming the harness and suggesting `--resume=<id>`; it never falls
back to the vendor's own "last session".

### Binding a resume to a session name

Without `--session-name`, `--resume` continues the newest session in the
directory, which may be another caller's. For Claude, `--session-name <name>`
binds the resume to that name instead:

- A launch without `--resume` starts a new session under an id ynh chooses
  (`claude --session-id <uuid>`) and records it for the name, the harness and
  the directory in `$YNH_HOME/sessions/`, replacing any earlier record.
- `--resume` continues the recorded session. If nothing is recorded, or Claude
  no longer has that session, ynh says so on stderr and starts a new one. It
  never falls back to the newest session in the directory.
- `--resume=<id>` continues that session, and the name follows it if Claude
  has it.
- If `--session-id`, `--resume`, `-r`, `--continue` or `-c` is passed straight
  to Claude, ynh adds none of its own and binds nothing.

Two names in one directory keep separate sessions. Codex, Copilot and Cursor
are unchanged: `--session-name` is only a label there, and `--resume` still
continues the newest session in the directory.

## Focus of a Delegate

A `delegates_to` entry may name one of the delegate harness's own focuses:

```json
{ "delegates_to": [ { "git": "github.com/eyelock/triager", "focus": "ci-failures" } ] }
```

The focus's profile, if it has one, is applied to the delegate, and its prompt is added to the delegate's agent as standing instructions, under `## Focus: ci-failures`. This is for a `transport: native` delegate, which is a subagent of the session; an `a2a` delegate (the default) is its own ynh session, which applies the focus when it starts. It does not become the delegate's task: the calling session still gives the task each time it delegates. An entry names a profile or a focus, not both, since a focus carries its profile.

Because that prompt steers the delegate for every task, for a `native` delegate `ynh trust show` lists it against the delegate, with its profile, and the trust digest covers it, as it does a [launch focus](#launch-focus). Changing the prompt, or selecting another focus, asks for review again. An `a2a` delegate's focus prompt is reviewed under that delegate's own trust grant, not in the parent's digest. The digest does cover every `delegates_to` entry (its source, selection and transport) whatever it selects, so a parent with delegates reads `changed` once from v0.18.0. See [delegates_to](harnesses.md#profile-or-focus-of-a-delegate).

## Missing Focus Behavior

Selecting a focus that is not defined is a hard error:

```
Error: focus "release-notes" not defined in harness
```

This matches profile-not-found behaviour — a typo in a CI pipeline should fail loudly rather than silently fall back to defaults.

## Validation

`ynd validate` checks each focus's contents:

- `prompt` is required and must be a non-empty string.
- `profile`, if present, must reference a profile defined in the same manifest.
- Unknown fields inside a focus block are rejected.
- A focus referencing a missing profile fails validation with the focus name for context:

```
  - focus.audit: references unknown profile "security"
```

Profile removal is also focus-aware: `ynh profile remove` refuses to delete a profile while any focus still references it, listing the blocking focuses.

## CLI Editing

Focuses can be edited from the command line as well as authored directly in the manifest. Edits route through the same resolver as `ynh include` and `ynh profile`, so changes to a pointer-form local install land in your source tree.

```bash
# Add a focus (prompt required; profile optional)
ynh focus add <harness> <name> "<prompt>" [--profile <name>]

# Remove a focus
ynh focus remove <harness> <name>

# Update a focus — change prompt, change profile, or clear the profile binding
ynh focus update <harness> <name> [--prompt "<new>"] [--profile <name>] [--clear-profile]
```

`<harness>` is a canonical id from `ynh ls` (e.g. `local/my-harness` or `github.com/<org>/<repo>/<name>`). For tree-form (registry/git) installs the edits land in the install copy; for pointer-form (local source) installs they land in your source tree.

See [reference.md](reference.md) for the complete flag matrix.

## Inline Focus in Sensors

A sensor's `focus` source can be either a string reference to a top-level focus or an inline focus object scoped to that sensor only. Inline focuses do not appear in the top-level `focuses` map and are not selectable via `--focus`. See [Sensors → focus source](sensors.md) for details.

## See Also

- [Profiles](profiles.md) — environment-specific runtime overrides
- [Hooks](hooks.md) — lifecycle commands a profile can declare
- [MCP Servers](mcp.md) — tool dependencies a profile can declare
- [Sensors](sensors.md) — observation surfaces that can carry an inline focus
- [Focus](tutorial/focus.md) — guided walkthrough
