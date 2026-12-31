# Composition patterns

Worked shapes, the rules that decide what wins, and the traps. Everything here
was run against a real harness rather than read off a schema.

## Include: the manifest form

```json
{
  "includes": [
    {
      "git": "github.com/org/shared-skills",
      "ref": "v1.2.0",
      "path": "harnesses/team",
      "pick": ["skills/commit", "agents/reviewer"]
    },
    { "local": "vendor-shared" }
  ]
}
```

| Field | Meaning |
|---|---|
| `git` | shorthand (`github.com/user/repo`), SSH, or HTTPS |
| `ref` | tag, branch or commit — **pin third-party includes** |
| `path` | subdirectory, for a monorepo holding several harnesses |
| `pick` | take only these paths instead of everything |
| `local` | a directory in this repo — no CLI, hand-written |

`ynh include add` covers `git`, `--ref` and `--path`. For `pick` and `local`,
edit the manifest.

### The local-include boundary

A local include may not traverse above the harness directory, and `ynd validate`
enforces it:

```console
$ ynd validate app          # includes: [ { "local": "../shared" } ]
Error: validation failed
```

The reason is that a harness must be self-contained to be installable: an
include pointing at a sibling directory resolves on the author's machine and
nowhere else. Copy or symlink the shared content inside the harness rather than
pointing up.

### What an include brings

Files: `skills/`, `agents/`, `rules/`, `commands/`. When the included directory
is a harness (it has a manifest), its **MCP servers** come with it too, and, unless
the include uses `pick`, so do the harnesses it includes in turn. Its sensors
come with it unless the include says `"sensors": false`, and its hooks only when the include says `"hooks": true` (at every
link of a chain; `ynh include add --hooks`), with a stderr warning when it
declines them. Its profiles and focuses are carried only when asked
for by namespace: `--profile github:ci` applies the included harness's `ci`
profile to that harness alone, and `--focus github:triage` runs its focus. The
namespace is the included harness's name, or an `as` alias on the include
(`ynh include add <harness> <url> --as gh-work`). `--profile` repeats, once per
harness: `--profile work --profile github:ci`.

Included servers follow rules worth stating to a user: the root's server of the
same name wins; `"name": null` in the root's `mcp_servers` (or in a profile)
removes an inherited one; two includes declaring the same name differently is an
error; each server expands against its own include's directory and
`env_passthrough`, never widening the root's; a cycle of includes resolves, each harness in it once, with a note naming the include that closes it, but one git source included at two different versions is an error. A
path-relative included server cannot be exported. See `docs/mcp.md`.

Sensors travel so a sensor set can be published as an ordinary harness and
adopted like any other. They run from the included harness's own directory,
so its scripts and fixtures come with them. Only the root's direct includes
contribute sensors; `"sensors": false` takes a harness's files without its gate.

## Pattern: the shared team baseline

Everyone includes the team harness; each person's own harness adds to it.

```json
{
  "name": "david",
  "includes": [ { "git": "github.com/example-org/team-standards", "ref": "v3" } ],
  "default_vendor": "claude"
}
```

Team standards update by moving the tag. Nobody re-copies anything.

**Why `ref: "v3"` and not a branch:** an include is markdown that becomes
instructions inside an agent. Tracking `main` means whoever can push to that repo
can change how your assistant behaves, silently, on your next run. Pin it, and
move the pin deliberately.

## Pattern: cherry-picking from a large repo

```json
{
  "includes": [
    {
      "git": "github.com/awesome/skills",
      "ref": "v2.0.0",
      "pick": ["skills/code-review", "skills/commit"]
    }
  ]
}
```

Two skills from a repo of thirty. Everything not picked never reaches the
vendor, so it costs no context.

## Pattern: profile per situation

```json
{
  "profiles": {
    "ci": {
      "hooks": { "on_stop": [ { "command": "make check" } ] }
    },
    "review": {
      "includes": [ { "git": "github.com/example-org/review-skills", "ref": "v1" } ]
    }
  }
}
```

```bash
ynh run <harness> --profile ci
ynd preview <harness> --profile ci      # see what it resolves to
```

A profile can add `includes`, `hooks`, `mcp_servers` and `env_passthrough`. It
**cannot** add or override sensors, which are out of scope for profiles in v1.

## Pattern: focus as the front door

```json
{
  "focuses": {
    "ship":   { "prompt": "Walk me through shipping this change.", "profile": "ci" },
    "review": { "prompt": "Review the diff against main for correctness and security.", "profile": "review" },
    "learn":  { "prompt": "Introduce this codebase to me from the README." }
  }
}
```

A focus without a profile is fine — most are just a prompt.

```bash
ynh run <harness> --focus ship
ynh run <harness> --focus ship --interactive   # stay in the session afterwards
```

A focus implies non-interactive by default, which surprises people. `--interactive`
is the override.

## Includes vs delegates

The distinction people get wrong:

| | Include | Delegate |
|---|---|---|
| What happens | artifacts merge into this harness | the other harness takes work handed to it, as its own ynh session (`a2a`, the default) or, with `native` only, as a subagent |
| Context | shared — one session | separate — its own |
| Use when | you want their skills | you want their *specialist*, with its own setup |
| Manifest | `includes` | `delegates_to` |

Merging a large harness you only occasionally need costs context on every run.
That is the case for a delegate.

## Fork

```bash
ynh fork <name> --to ./my-version
```

Copies an installed harness into a directory you own, carrying an
`installed_from` provenance record so the origin is not lost. Use when you want
to diverge; use an include when you want to track.

## Resolution order

| Thing | Order |
|---|---|
| Vendor | `-v` flag > harness `default_vendor` > `~/.ynh/config.json` |
| Instructions | last source wins — the harness's own `AGENTS.md` beats an included one |
| Sensors | root's own, plus each direct include's unless it says `"sensors": false`; they run from the include's directory |
| Hooks | root's, plus an included harness's when its include says `"hooks": true` (every link); included first, root last |
| MCP servers | included harnesses' servers are carried; the root's wins on a name clash |
| Profiles | overlay the base manifest; `--profile` selects |

## Reading the result

```bash
ynd compose <harness> --format text     # what resolved, and from where
ynd compose <harness> --format json     # same, machine-readable
ynd preview <harness> -v claude         # what the vendor actually receives
ynd diff <harness> claude cursor        # what differs between two vendors
```

`compose` answers "where did this come from". `preview` answers "what will the
vendor see". Reach for `compose` when an artifact appears you did not expect,
and `preview` when something you declared is missing.

Both kinds of include attribute, so an artifact you did not expect can be traced
to whichever include supplied it:

```console
$ ynd compose app --format text
Artifacts (1 total):
  TYPE   NAME    SOURCE
  skill  commit  vendor-shared
```
