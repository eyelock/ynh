# Harness Reference

A harness is a portable template that assembles the guide layer of a coding harness — skills, rules, agents, commands, and instructions — for any supported vendor. See [Harness Engineering](harness-engineering.md) for the broader context.

A harness is defined by a `.agents/harness/plugin.json` manifest and artifact directories.

`.agents/` is the cross-vendor configuration directory that Codex and the
[Agent Skills](skills-standard.md) standard already use, so the harness
manifest lives in `.agents/harness/` rather than claiming another
dot-directory at the project root. The harness's skills, agents, rules and
commands sit either at the harness root, the default, or under `.agents/`
beside the manifest: see [Directory Structure](#directory-structure).

> **Still on `.ynh-plugin/`?** That was the manifest directory before it
> moved under `.agents/`. ynh no longer reads it from a tree you own: it
> refuses the tree, naming `ynd migrate`, which moves it. If both exist, ynh
> refuses the tree naming both, and `ynd migrate` leaves it alone. See
> [migration](migration.md).

> **Migration note:** Legacy format (`.claude-plugin/plugin.json` + `metadata.json`) is no longer supported. Consolidate into `.agents/harness/plugin.json`.

## Directory Structure

```
david/
├── .agents/harness/plugin.json              # required - name, version, vendor, includes, hooks, etc.
├── AGENTS.md                 # optional - project-level instructions (read natively by most vendors; ynh shims Claude via @-import)
├── skills/                   # optional - embedded skills
│   └── review/
│       └── SKILL.md
├── agents/                   # optional - embedded agents
│   └── code-reviewer.md
├── rules/                    # optional - embedded rules
│   └── always-test.md
└── commands/                 # optional - embedded commands
    └── check.md
```

That is the **root layout**, the default: `ynd create harness` writes it, and it is the shape of a
Claude Code, Codex or Agent Plugins package, which all keep `skills/` at the root
([ynh #1201](https://github.com/eyelock/ynh/issues/1201)).

The same folders can sit under `.agents/` instead, beside the manifest. This is the **`.agents/`
layout**, for a harness that lives inside a project as the project's own guide layer, where the
project root belongs to the project's code:

```
my-project/
├── .agents/
│   ├── harness/plugin.json
│   ├── skills/
│   │   └── review/
│   │       └── SKILL.md
│   ├── agents/
│   │   └── code-reviewer.md
│   ├── rules/
│   │   └── always-test.md
│   └── commands/
│       └── check.md
├── AGENTS.md
└── src/                      # the project's own code
```

ynh reads the four folders from one place for each tree: from `.agents/` when any of
`.agents/skills/`, `.agents/agents/`, `.agents/rules/` or `.agents/commands/` holds an artifact
and the root folders hold none, and from the root otherwise. Both layouts read the same: `ynh install`, `ynh info`, `ynd validate`, `ynd preview` and
`ynd export` were run on the `.agents/` layout above on 2026-12-21 (ynh develop 178b6b40) and found
its skill and agent, and the other readers go through the same function
(`harness.ArtifactRoot`, `internal/harness/artifactroot.go`). The output a vendor is given does not
change: `ynd preview -v claude` still writes `.claude/skills/`, and `ynd export` still puts
`skills/` at the plugin root. A [`pick`](#includes-optional) names an artifact
the same way in either layout (`skills/review`), so a harness that moves its folders needs no change
in the harnesses that include it.

A tree's artifacts are in one layout or the other, never both. A tree with artifacts at the root
and under `.agents/` (say `skills/review/` and `.agents/skills/lint/`) is refused, as ynh refuses
`.ynh-plugin/` beside `.agents/harness/`: it will not guess which of the two is meant
([ynh #1235](https://github.com/eyelock/ynh/pull/1235)). `ynd validate` marks the tree `INVALID`,
with the refusal as an issue and on its `artifacts` row, and `ynd preview` and `ynh install` stop with
the same error (run on ynh develop 178b6b40, 2026-12-21), naming the tree's folder and the artifact folders found in each place:

```text
Error: my-harness holds artifacts in both the root folders (skills/) and .agents/ (skills/): ynh reads one layout, not both; move them all into one of the two
```

Move every artifact folder into one of the two layouts, then run `ynd validate` again. `ynd migrate`
does not move a tree from one layout to the other: move the folders yourself. An empty folder does not
count: only a folder that holds an artifact decides the layout.

## Harness Manifest (`.agents/harness/plugin.json`)

All harness configuration lives in a single `.agents/harness/plugin.json` file. Add `"$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json"` for editor autocompletion and validation.

The normative contract for the manifest is [Spec 1: Harness manifest](spec/harness-manifest.md); this page is the guide.

### Annotated Example

```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "david",
  "version": "0.1.0",
  "description": "David's personal coding harness",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/eyelock/claude-config-toolkit",
      "pick": ["skills/commit", "skills/tdd"]
    }
  ],
  "delegates_to": [
    {"git": "github.com/eyelock/team-dev-harness"}
  ],
  "hooks": {
    "before_tool": [
      {"matcher": "Bash", "command": "/usr/local/bin/check-dangerous-commands.sh"}
    ]
  },
  "mcp_servers": {
    "sqlite": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-sqlite", "/path/to/db.sqlite"]
    }
  },
  "profiles": {
    "strict": {
      "hooks": {
        "before_tool": [
          {"matcher": "Bash", "command": "/usr/local/bin/strict-check.sh"}
        ]
      }
    }
  }
}
```

After install, `david` becomes a command on your PATH.

### name (required)

The harness name. This becomes the launcher command on your PATH.

### version (required)

Semantic version string.

### description (optional)

Human-readable description of what the harness does.

### default_vendor (optional)

Which vendor CLI to launch by default. Overridable with `-v` flag.

If omitted, falls back to `~/.ynh/config.json` default.

Setting it, `env_passthrough` or `mcp_manual_approval` is something to review: ynh refuses the installed harness until you accept it (`ynh trust accept`), even when it runs no commands ([Trust](trust.md)).

### default_model and default_effort (optional)

From v0.18.1; v0.18.0 does not read them. The model and the reasoning effort (`low`, `medium` or `high`) this harness opens with when a parent runs it as a
delegate, and neither the parent's call nor its `delegates_to` entry names one. Unset leaves the vendor's own
default. `default_model` may be a model tier word (`fast`, `balanced` or `deep`; see [model_tiers](#model-tiers-optional)). They apply to a delegate session and, from v0.20.0, to
[`ynh agent run`](agent.md#choosing-the-vendor-model-and-effort), not to a plain `ynh run`. See
[Model and effort](delegates-reference.md#model-and-effort), and [Model, effort, context and memory](levers.md) for what
each vendor receives.

### default_context (optional)

The level at which a session of this harness compacts: `small` (300,000 tokens), `medium` (500,000) or
`large` (700,000); any other value is refused when the harness is installed or loaded. It does not change the
model's context window.

```json
{
  "default_context": "medium"
}
```

`--context` on `ynh run` or `ynh agent run` wins over it, as does the level a resumed `ynh agent run` session
recorded, and the vendor's own setting given by hand. With no `default_memory`, it is the memory size too.
A vendor that cannot take a level (Copilot CLI, Cursor, or OpenCode with no known model) starts anyway, and
ynh says so on stderr. Older releases of ynh refuse a manifest with this field. What each vendor receives is in
[Model, effort, context and memory](levers.md#context).

### default_memory (optional)

The memory size a run of this harness asks for: `small`, `medium` or `large`; any other value is refused
when the harness is installed or loaded.

```json
{
  "default_memory": "medium"
}
```

ynh passes the size to the session as the `AGENT_MEMORY_SIZE` environment variable, for its hooks to read.
ynh does not call a memory tool or check that one is there, and no memory tool is required: a session with
nothing that reads the variable behaves as before. A profile cannot change it, and it is the root
harness's value that counts, never an included harness's.

For each run, in this order:

1. `--memory small|medium|large` on `ynh run` or `ynh agent run`.
2. The context level named for the run (`--context`, or one a resumed `ynh agent run` session was given by
   name). Memory follows context, never the reverse.
3. The harness's `default_memory`.
4. The harness's [`default_context`](#default-context-optional).
5. None of these: ynh sets nothing. `ynh run` leaves an `AGENT_MEMORY_SIZE` already in your environment as it is.
   `ynh agent run` starts its worker from a [restricted environment](agent.md), which carries the variable
   only if `env_passthrough` names it (OpenCode's session-start hooks run from ynh itself, so they see your
   environment's).

On Cursor, the `ynh agent run` worker and a baked harness image's run do not run a harness's hooks, so ynh
warns when a size is chosen there; a person's own `ynh run` does run them. What each vendor's session-start
hook was seen to get is in [Model, effort, context and memory](levers.md#what-a-session-start-hook-saw).

An [`a2a` delegate](#transport) never gets its parent's size: ynh removes `AGENT_MEMORY_SIZE` from the
environment of the delegate's `ynh run`. A [`context` level](delegates-reference.md#context-level) from the call or the entry is then the
size; with neither, the delegate's own `default_memory`, else its `default_context`, applies, or nothing is set.
A `native` delegate is a subagent of the parent's session: it gets the parent's `AGENT_MEMORY_SIZE`, and its
own `default_memory` is not read.

Every place a memory size can be set, vendor by vendor, is in [Model, effort, context and memory](levers.md).

### auto_approve (optional)

The [permission level](permission-levels.md) a session of this harness opens at when it runs with
nobody to approve: a delegate session, `ynh run <id> -- "<task>"` and `ynh agent run --harness`. One of
`none`, `edits` or `all`; any other value is refused when the harness is installed or loaded.

```json
{
  "auto_approve": "edits"
}
```

It is a ceiling: a `delegates_to` entry, a `delegate_to` call or `--auto-approve` may only narrow it.
Omitted, an accepted harness opens at `all`. Interactive runs are unchanged: a person approves. A
profile cannot change it. Declaring or changing it changes what `ynh trust accept` reviewed, so the
harness must be accepted again.

### includes (optional)

Additional sources to pull artifacts from. Each include is either a remote
Git source (`git`) or a local filesystem source (`local`) — exactly one of
the two must be set.

A symlink in content fetched from a Git source must lead to somewhere inside
that repository. ynh refuses a repository holding one that leads out of it, or
into `.git`, whether or not a `path` or `pick` reaches the link; this covers an
installed harness, its includes and its delegates. An install of a subfolder
(`--path`) leaves behind a link that points elsewhere in the repository, and
says so. A `local` include, or a `git` source that is a directory on your
machine, is your own and is not checked for links.

A harness fetched from elsewhere may not name a directory on your machine: see
[Sources a fetched harness may not name](#sources-a-fetched-harness-may-not-name).

```json
{
  "includes": [
    {
      "git": "github.com/user/skills-repo",
      "ref": "v2.0.0",
      "pick": ["skills/commit", "agents/reviewer.md"]
    },
    {
      "local": "shared-artifacts"
    }
  ]
}
```

**Fields:**

| Field | Required | Description |
|-------|----------|-------------|
| `git` | one of git/local | Git URL (see formats below) |
| `local` | one of git/local | Local filesystem path. Absolute, or relative to the harness root. |
| `ref` | no | Git tag, branch, or a full 40-character commit SHA (Git sources only). A short SHA is refused at install; only a full SHA pins. See [What Pinning Means Here](factory-pattern.md#what-pinning-means-here) |
| `path` | no | Subdirectory within the resolved source. Must be a relative path with no `..` traversal. |
| `pick` | no | Specific artifact paths to include, in `type/name` form (`skills/<name>`, `agents/<name>.md`, `rules/<name>.md`, `commands/<name>.md`), or a top-level skill folder by its name alone (see [Skills at the top level of a repository](#skills-at-the-top-level-of-a-repository)). If omitted, includes all. A `type/name` pick is relative to the include's artifact folders, wherever they are: `skills/<name>` finds `.agents/skills/<name>` in an include that uses the [`.agents/` layout](#directory-structure). A pick written `.agents/skills/<name>` is refused, naming the form to write. |
| `instructions` | no | Boolean, default `true`. `false` leaves the include's `instructions.md` / `AGENTS.md` out of the composed instructions; its skills, agents, rules and commands still come through. See [Artifacts](artifacts.md#project-instructions). |
| `sensors` | no | Boolean, default `true`. `false` drops the sensors the include declares; its skills, agents, rules and commands still come through. See [sensors](sensors.md#taking-an-include-without-its-sensors). |
| `hooks` | no | `true` to let the included harness's hooks run in the session. Absent or `false` keeps them off, and only absent warns (`false` is your choice); a harness reached through another needs it at every link, on every route (see [When routes disagree](#when-routes-disagree)). See [Hooks from Included Harnesses](hooks.md#hooks-from-included-harnesses). |
| `as` | no | Namespace for the included harness's focuses and profiles, in place of its own name. A harness name: letters, digits, `.`, `_`, `-`, and no `:`. See [Profiles and focuses of included harnesses](profiles.md#profiles-and-focuses-of-included-harnesses). |

If the resolved directory holds a harness manifest, the include is a harness: its `mcp_servers` come with it, and, unless `pick` is set, so do its own `includes`. Its sensors come with it too unless the include says `"sensors": false` (see [Sensors from an include](sensors.md#sensors-from-an-include)), and its hooks only when the include says `"hooks": true` (see [Hooks from Included Harnesses](hooks.md#hooks-from-included-harnesses)). Its focuses and profiles are not applied unless you select them by namespace (`--profile github:ci`, `--focus github:triage`). See [Servers from Included Harnesses](mcp.md#servers-from-included-harnesses) and [Profiles and focuses of included harnesses](profiles.md#profiles-and-focuses-of-included-harnesses).

#### An include that loads nothing

A `path` names the folder that holds `skills/`, `agents/`, `rules/` or
`commands/`; `pick` chooses among them. A `path` that names one skill folder,
such as `skills/dev/skills/security`, holds none of those, so nothing loads.
The form that loads it is:

```json
{"local": "vendor", "path": "skills/dev", "pick": ["skills/security"]}
```

ynh warns, naming the include and the form to write, about an include that has
no `pick`, holds no harness manifest and brings no skill, agent, rule, command
or instructions, and about one that points at a skill folder. The warning comes
from `ynh run`, `ynh agent run`, `ynh image`, `ynd preview`, `ynd diff`,
`ynd export` and `ynd validate`. It does not fail them. `ynh image` and
`ynd diff` build for several vendors and give it once. A [native delegate](delegate-sessions.md#native-subagents)'s
own includes are checked when its subagent file is built, as by a run or
`ynd preview`, and not by `ynd validate` or `ynd export`.

#### Skills at the top level of a repository

Many community skill repositories keep each skill as a folder at the top level,
with its `SKILL.md` at the folder's root and no `skills/` directory:

```
community-skills/
├── README.md
├── bash-scripting/
│   └── SKILL.md
└── python/
    └── SKILL.md
```

Pick such a skill by its folder name alone, and ynh takes it as the skill
`skills/<name>`, with everything in the folder:

```json
{
  "includes": [
    {
      "git": "github.com/Mindrally/skills",
      "ref": "7682ca77710e0971eab4e0ae5dddfa281aea0ba5",
      "pick": ["bash-scripting"]
    }
  ]
}
```

- A bare name is taken this way only when it names a folder at the include's
  top level (after `path`, if the include has one) whose `SKILL.md` is at its
  root. Any other bare name is refused, as before, with a "did you mean" hint.
- Nothing about other includes changes. A pick without a type used to be an
  error, so this only gives a meaning to picks that failed before. An include of
  such a repository with no `pick` still takes nothing, since ynh does not guess
  which folders are skills; pick the ones you want.
- `ynh include add --pick bash-scripting` validates the pick against the fetched
  repository like any other, and `ynd compose` lists the skill with the include
  as its source.

#### When routes disagree

A harness can be reached by more than one route: the root includes it directly and through another harness, or two included harnesses both include it. It contributes once. When its routes disagree about it, **the default holds, and the root's own direct include is its final word**. The order of the includes makes no difference.

- **MCP servers default on.** An included harness's `null` removes a server from its dependencies only if every route to the dependency removes it. A direct include by the root removes nothing, so it keeps the server. See [Servers from Included Harnesses](mcp.md#servers-from-included-harnesses).
- **Hooks default off.** A harness's hooks run only if every route to it says `"hooks": true` at every link. If the root includes the harness directly, that include decides alone: with `"hooks": true` its hooks run, whatever an intermediate harness's include of it says, and without it they do not. See [Hooks from Included Harnesses](hooks.md#hooks-from-included-harnesses).

#### Cycles, shared includes and versions

Includes form a graph, and ynh resolves it so that every harness in it is included exactly once.

- **A cycle resolves.** When A includes B, B includes C and C includes A, the include that closes the cycle (C's include of A) adds nothing, because A is already included. ynh skips it, includes A, B and C once each, and notes the skipped include. `ynh info` shows the note under Includes (and in `include_notes` with `--format json`), and `ynd preview` shows it under "Include notes:":

  ```
  include cycle: root -> a -> b -> c -> a; a is already included, so this include adds nothing
  ```

  The skipped include is not a route to A, so it neither removes A's MCP servers nor withholds consent to A's hooks (see [When routes disagree](#when-routes-disagree)). A harness that includes itself directly is refused: `harness a includes itself`.
- **A shared include collapses.** When B and C both include D (a diamond), D is included once, before the first harness that needs it.
- **One source, one version.** A git include is known by its repository, its `path` and the commit its `ref` resolves to, so two refs that name one commit are one harness. The same repository and `path` reached at two different commits, for example B includes it at `v1` and C at `v2`, is an error naming both routes:

  ```
  include o/shared// is reached at two versions: <v1's commit> by b > o/shared, and <v2's commit> by c > o/shared; include it at one version
  ```

  Pin both includes to the same `ref`, or include the source once, from the root.

Local includes are useful when a harness ships bundled artifact directories
**inside** its root, or when a profile needs to pull in an adjacent
directory (see [Profiles](#profiles) for profile-level includes).

> **Relative paths must stay inside the harness root.** `ynh install`
> copies the harness directory to `~/.ynh/harnesses/…`; anything outside
> the source tree (e.g. `../sibling`) is not copied and the include fails
> to resolve post-install. Use an absolute path or fold the content into
> the harness if you need it after install. Absolute paths are resolved
> as-is and are unaffected by the install copy, in your own harness only.

### Sources a fetched harness may not name

A harness that came from a Git or registry source, and any harness it
includes or delegates to from there, may not name a directory on your machine,
in `includes`, `delegates_to` or a profile:

- a `local` include at an absolute path
- a `git` source that is an absolute path or a `file://` URL
- a relative `git` source that leads out of the harness's repository

ynh refuses to install, update, run or export it, and `ynh include add` refuses
to add an absolute `local` path to an installed copy. The
[allow-list](getting-started.md#restrict-remote-sources) does not lift this: it
says which sources you trust, not which ones someone else's harness may name.
`ynh fork` does not get round this. A fork counts as your own, so ynh refuses to
fork a fetched harness that names such a source or any relative source that
leads out of its folder, or that holds a [symlink leading out of it](#includes-optional).
Nothing is written. To use your own folder with a fetched harness, `ynh fork` it
and then add the folder to the fork. If you had already added the folder to the
installed harness, run `ynh include remove` first.

Harnesses of your own (installed from a folder, forked, or run by path) are not
affected. A harness that itself came from a repository on disk (a `file://` URL,
or a path) may name `file://` URLs.

**Git URL formats:**

```
# Shorthand - expands to git@github.com:user/repo.git (SSH)
github.com/user/repo

# Full SSH
git@github.com:company/private-repo.git

# Full HTTPS - authenticates via Git credential helper
https://github.com/user/repo.git
```

**Local Git repositories:** `git` also takes a path to a Git repo on disk,
absolute (`/srv/shared/skills`, `file:///srv/shared/skills`) or relative
(`./inc`, `../shared`). A relative path is resolved against the harness
directory, never against the directory `ynh` or `ynd` is run from, so the
same harness clones the same repo wherever it is installed, run, updated,
previewed or exported from. The [allow-list](getting-started.md#restrict-remote-sources)
checks the same absolute path, and the clone is cached under it, so two
harnesses that each name `./inc` get their own repos. The same applies to
`delegates_to`.

An include or delegate whose source is the harness's own repo (`"git": "."`)
is refreshed from that repo on every run, so one committed after the first run
is found without `ynh update`. `ynh info` shows the same commit without
refreshing the cache. Uncommitted work is not picked up: a `path` that
is on disk but not committed fails the run, and `ynh doctor` says so. A harness in a
subfolder of its repository works too: a `"."` source means the repository the
harness came from, fetched at its root, and the entry's `path` is taken
relative to the harness's own folder. `ynh doctor` reports the delegate case
(a `path` that is not committed); it does not check includes yet. Every other source, including another repo on disk, is served from
the cache until `ynh update`; if a delegate or include `path` is missing from
it, the error says the cached copy may be out of date and suggests `ynh update`.

A harness installed from a Git URL or a registry is a copy without its repository.
A relative `git` source with no `ref` that names a folder inside that copy
(`"./sub"`, or `"."` with a `path`) is read from the copy, so it is the content
that was installed and `ynh update` of the harness refreshes it. A source with a
`ref`, or one that leads out of the copy, is not read this way.

The resolved path is what `ynh install` prints:

```
Fetching 1 include(s) and 0 delegate(s)...
  Fetched /home/me/harnesses/my-dev/inc
```

Relative Git sources suit harnesses installed from a local path, which run
from the source tree. A harness installed from Git runs from its installed
copy, which holds no nested repos, so a relative Git source there has
nothing to resolve to (an image built by `ynh image` is the exception: it
carries the clone).

See [Private Repositories](getting-started.md#private-repositories) for authentication setup and [Restrict Remote Sources](getting-started.md#restrict-remote-sources) to control which Git repos are allowed.

**Monorepo example:**

```json
{
  "includes": [
    {
      "git": "github.com/company/monorepo",
      "path": "packages/ai-config",
      "pick": ["skills/deploy", "agents/ops.md"]
    }
  ]
}
```

**Include everything from a repo:**

```json
{
  "includes": [
    {"git": "github.com/user/skills-repo", "ref": "main"}
  ]
}
```

No `pick` means all recognized artifact directories (`skills/`, `agents/`, `rules/`, `commands/`) are included.

### delegates_to (optional)

Other harnesses this one can hand work to. By default each runs as its own ynh session (`a2a`); with `transport: native` it runs as the vendor's subagent. See [Transport](#transport).

```json
{
  "delegates_to": [
    {"git": "github.com/eyelock/team-dev-harness"},
    {"git": "github.com/company/monorepo", "path": "harnesses/team-ops"}
  ]
}
```

**Fields:**

| Field | Required | Description |
|-------|----------|-------------|
| `git` | yes | Git URL (same formats as includes) |
| `ref` | no | Git tag, branch, or a full 40-character commit SHA. A short SHA is refused at install. See [What Pinning Means Here](factory-pattern.md#what-pinning-means-here) |
| `path` | no | Subdirectory within the repo (monorepo support). Must be a relative path with no `..` traversal. |
| `profile` | no | One of the delegate harness's own profiles, applied to it. Not with `focus`. |
| `focus` | no | One of the delegate harness's own focuses: its profile is applied, and its prompt becomes standing instructions for the delegate. Not with `profile`. |
| `model` | no | From v0.18.1. The model the delegate opens with unless the call names its own; wins over the delegate's `default_model`. A model tier word (`fast`, `balanced`, `deep`) is allowed. See [Model and effort](delegates-reference.md#model-and-effort). |
| `effort` | no | From v0.18.1. The reasoning effort (`low`, `medium` or `high`) the delegate opens with unless the call names its own; wins over the delegate's `default_effort`. |
| `context` | no | From v0.20.0. Where the delegate's session compacts (`small`, `medium` or `large`) unless the call names its own; wins over the delegate's `default_context`. For `a2a` entries: on a `native` entry it is not honoured, with a warning. See [Context level](delegates-reference.md#context-level). |
| `transport` | no | How the parent reaches this delegate: `a2a` (its own detached ynh session) or `native` (the vendor's subagents). Overrides the harness's `transport`; `a2a` when neither says. See [Transport](#transport). |
| `auto_approve` | no | `none`, `edits` or `all`: the most this delegate's session may open at when this harness starts it. Narrows the delegate's own [`auto_approve`](#auto-approve-optional), never widens it. Part of this harness's trust review. For `a2a` entries only: on a `native` entry it is refused at load, since a native delegate runs at its parent's level ([ynh #1091](https://github.com/eyelock/ynh/pull/1091)). See [Permission levels](permission-levels.md). |

#### Transport

`transport` says how the parent reaches a delegate, and takes `a2a` or `native`. Set it on a `delegates_to` entry, and as a harness-level default of the same name at the top of the manifest:

```json
{
  "transport": "a2a",
  "delegates_to": [
    {"git": "github.com/eyelock/team-dev-harness", "transport": "native"},
    {"git": "github.com/company/monorepo", "path": "harnesses/team-ops"}
  ]
}
```

An entry's own value wins over the harness default; `a2a` applies when neither says. One harness may mix the two, as above: the first delegate is `native`, the second `a2a` from the default.

A delegate set to `native` on a vendor with no native subagents (today only Cursor, whose subagents are unverified: limit L35 on [vendor parity](vendor-parity.md)) is refused by `ynh install`, `ynh run` and `ynd validate`, with this fix: set `transport: a2a` on this delegate, or run on a vendor with subagents. There is no silent fallback. `ynh install` and `ynd validate` check the harness's `default_vendor` (`ynh install` then the global default); `ynh run` checks the vendor it launches.

`ynh run`, `ynd preview` and `ynh image` assemble a subagent only for a `native` delegate (and for the `native` delegates it reaches, each by its own entry's transport); `ynd export` does the same, and leaves an `a2a` delegate out with one warning, since it needs ynh at runtime. An `a2a` delegate's own `delegates_to` are its session's business, and are not walked from the parent. See [Delegate sessions](delegate-sessions.md) for how an `a2a` delegate runs.

When running as `david`, you can ask it to delegate a task to `team-dev`. How the delegation happens depends on the entry's [transport](#transport). By default (`a2a`) the delegate is its own ynh session, started when the parent asks; see [Delegate sessions](delegate-sessions.md). Only with `transport: native` does it happen through the vendor's own subagent system, and ynh assembles a subagent for the delegate. An `a2a` delegate gets no agent file and no `--agents` entry.

For a `native` delegate, ynh generates a vendor-native agent file at runtime containing:

- **Description** from the delegate's `.agents/harness/plugin.json` (helps the AI route to the right delegate)
- **Instructions** from the delegate's `AGENTS.md` (gives the delegate its identity)
- **Rules** inlined from the delegate's `rules/` directory
- **Skills** listed from the delegate's `skills/` directory, and from the harnesses it includes
- **MCP servers** the delegate declares, and those of the harnesses it includes, carried by the subagent alone; see [MCP servers of delegates](mcp.md#mcp-servers-of-delegates)

A delegate is resolved as a harness: its own `includes` are followed, against its own directory and the same allow-list. A delegate's own `delegates_to` are followed too (see [Cycles and shared delegates](#cycles-and-shared-delegates)).

#### Cycles and shared delegates

Delegates form a graph too, and for `native` delegates ynh flattens it: starting from the root's `native` entries, it follows each delegate's own `native` entries and makes every harness it reaches **one top-level agent, exactly once**. An agent does not nest inside another. They all sit beside one another in the session's agents, so any of them can be asked for.

- **A diamond is one agent.** When B and C both name D as a delegate, D is one agent, and both B's and C's prompts list it.
- **A cycle ends.** When A names B and B names A, each is one agent and each lists the other. This is how the agent list is built for `native` delegates and `ynh doctor`, and **it is not a runtime guard**: an `a2a` delegate is its own session, so a loop in `delegates_to` is stopped at runtime, by [limits on delegation](delegate-sessions.md#limits-on-delegation) (a return to a harness already in the chain, a depth of 4 and 16 live sessions of any kind under the same `YNH_HOME` by default, interactive ones included; a delegation past that is refused, and a plain `ynh run` never is).
- **The root is never its own delegate.** A `delegates_to` entry that reaches the root harness, however far down, is skipped, and a `ynh run`, `ynd preview` or image build prints a `note:` line naming the harness that declared it. The root is the session itself, not an agent. It is recognised the way any delegate is (by source, below) or by its name. A root with uncommitted changes, or at a commit its clone does not hold, differs in source, so there it is recognised by its name.
- **What makes two routes one agent.** A delegate is known by its source: the repository it comes from, the commit and its path in that repository, not the folder it was fetched into. The same repository, commit and path is one agent however it is reached, including a seat that names a sibling by a relative `git` source such as `"../.."` from inside a clone of the root's repository (that is cloned again, into another folder, from the first clone). The same repository and path at two commits is two harnesses, so it is the name clash below. A harness in no git repository is known by its folder.
- **A harness naming itself is skipped** the same way.
- **Each agent's prompt lists the delegates it declares itself**, under "Delegates", and tells it to hand back to the main session: it reports to the session that invoked it. It does not list the root or itself.
- **One harness, one selection.** A [profile or focus](#profile-or-focus-of-a-delegate) is per entry. The same harness reached with two different selections (or one with a selection and one without) is an error naming both routes, as one agent cannot be both. Two different harnesses with the same `name` are an error too.

A delegate's relative `git` source resolves against the delegate's own directory. For an installed harness, `ynh trust` lists the MCP servers of every `native` delegate reached this way (a folder run [does not check them](trust.md#folder-runs)). The parent's trust digest covers what runs inside the parent's process. A `native` delegate is a subagent of the parent's session, so its MCP servers and its selected focus prompt are in the digest. An `a2a` delegate is its own ynh session under its own trust grant, so its servers and focus prompt are reviewed there, not in the parent's digest. A native entry must also be at a full 40-character SHA for `--trust` to accept it (`ynh trust accept` accepts a floating one at the commit it is at now and records it), whether its `git` is a URL or a path to another repository; only the harness's own repository (`.`) is exempt. For every delegate, of either transport, the digest covers the entry as written (git URL, local folder, path, ref), its selection (profile, focus) and its settled transport, so repointing an entry, or flipping it between `a2a` and `native`, changes the digest, since it changes what the parent may start or run. A parent accepted before v0.18.0 that has delegates reads `changed` once. `ynh install` and `ynh update` fetch the whole graph, and each delegate's own includes, each nested source checked against `allowed_remote_sources`, so `ynh trust` can read every delegate's servers before the first run. `ynh update` also fetches what the profiles of each delegate, and of the harnesses it includes, add.

#### Profile or focus of a delegate

A `delegates_to` entry may name one of the delegate harness's own profiles or focuses, or neither:

```json
{
  "delegates_to": [
    {"git": "github.com/eyelock/reviewer", "profile": "strict"},
    {"git": "github.com/eyelock/triager", "focus": "ci-failures"},
    {"git": "github.com/eyelock/helper"}
  ]
}
```

- **`profile`** applies that profile to the delegate, as `--profile` would to a run of it: its `mcp_servers` (including a `null` removal), `includes` and the rest of what a profile changes. A `native` delegate's agent carries the result; an `a2a` delegate's own session applies it.
- **`focus`** applies the focus's profile, if it has one, the same way, and adds the focus's prompt as standing instructions: to a `native` delegate's agent, under `## Focus: <name>`, while an `a2a` delegate's own session applies it when it starts. The prompt does not become the delegate's task: the calling session still says what to do, each time it hands work to the delegate.
- **Neither** runs the delegate on its base configuration, as before.
- **Both is an error.** A focus already carries its profile, so an entry that names both is refused by `ynd validate`, by the schema, and when ynh assembles the delegate.
- The names are the delegate's own, never `namespace:name`. A name the delegate harness does not declare fails `ynd validate` and the run, naming what it does declare. `ynd validate` reads the delegate from disk or the cache only; one it cannot read there is a note, not checked.
- The delegate's `launch_focus` is never applied. A delegate runs a focus only when its entry names one.
- **`ynh delegate add`** writes the selection with `--profile <name>` or `--focus <name>`; naming both is an error, with the same message `ynd validate` gives. For an installed harness the delegate is fetched and the name checked against what it declares, as `ynd validate` does; for a harness being edited in place, nothing is fetched and `ynd validate` is the check.
- A selected focus's prompt is listed by `ynh trust show` and covered by the trust digest, since it steers the delegate for every task (see [What a command sensor can reach](sensors.md#what-a-command-sensor-can-reach)).

The same selection applies wherever ynh builds a delegate: `ynh run`, `ynh agent run`, `ynd preview`, `ynh image`, `ynd export`, and the delegate servers `ynd compose` and `ynh trust` report. `ynd compose` and `ynh info` show the selection beside the delegate (`profile=strict`, `focus=ci-failures`), `ynh ls` in brackets (`(focus ci-failures)`), and their JSON carries it as optional `profile` and `focus` fields.

## Embedded vs External Artifacts

**Embedded** artifacts live directly in the harness directory. They're always included.

**External** artifacts are pulled from Git repos via `includes`. They're fetched at install time and cached locally. At runtime, cached repos are used without network access (with a fallback fetch on cache miss); the harness's own repo is the exception and is refreshed on every run.

Both are assembled into the same vendor config. Use embedded for harness-specific customizations, external for shared libraries.

### hooks (optional)

Lifecycle hooks. See [Hooks](hooks.md) for full reference.

### mcp_servers (optional)

MCP server declarations. See [MCP Servers](mcp.md) for full reference.

A server set to `null` removes a server of that name inherited from an included harness, which is how a harness drops one it does not want:

```json
{
  "mcp_servers": {
    "github": null,
    "docs": { "url": "https://docs.example.com/mcp" }
  }
}
```

The servers of an included harness are carried into the including harness; see [Servers from Included Harnesses](mcp.md#servers-from-included-harnesses).

### mcp_isolation (optional)

Boolean, default `false`. When `true`, `ynh run` and `ynh agent run` launch the harness with only the MCP servers it composes (its own and those of its included harnesses; its delegates keep theirs), not alongside the ones you have configured. `ynh run --isolated-mcp` turns it on for one run. See [Running with only the harness's servers](mcp.md#running-with-only-the-harness-s-servers).

### mcp_manual_approval (optional)

Boolean, default `false`. A one-shot Codex run (`ynh run -v codex "prompt"`, or an `ynh agent run --backend codex` worker) has no one to approve an MCP tool call, and Codex refuses it. By default ynh approves the tools of the MCP servers the harness composes (its own and its included harnesses'), and nothing else. Set `true` to leave approval to Codex and the caller. It has an effect only below [level `all`](permission-levels.md), on a one-shot `ynh run` and on an `ynh agent run` worker: at `all`, the default, the vendor approves every tool whatever this is set to, except that an `ynh agent run` worker needs `--auto-approve all` for that ([At each level](mcp.md#mcp-manual-approval-at-each-level)). The same setting stops the allow rule ynh gives a trusted harness's one-shot Claude Code session for those servers ([ynh #858](https://github.com/eyelock/ynh/issues/858); see [Claude Code Format](mcp.md#claude-code-format)). A profile may set it too, either way. See [Codex Format](mcp.md#codex-format).

### on_live (optional)

`"refuse"` or `"allow"`; absent by default. What `ynh run` does when a session of this harness is already live (see [`ynh ps`](presence.md)): `refuse` stops the second run, naming the live session and giving a Fix line; `allow` starts it with no warning; absent warns, naming the live session, and starts it. `ynh run --on-live=refuse|allow` overrides it for one run. See [When a session of the harness is already live](presence.md#when-a-session-of-the-harness-is-already-live).

### delegate_questions (optional)

`"model"` or `"client"`; `"model"` when absent, in every session. Where a question from one of this harness's delegates goes. `model` gives it to the harness's model: an interactive session is told in its [ynh inbox](delegate-sessions.md#notices-to-the-owning-session), the model reads it with `delegate_status` (state `input-required`, the delegate's name, how long it has waited) and answers with `delegate_reply`. The model may answer it itself, ask another delegate, or put it to the person in the parent's chat first; no dialog is raised. A delegate that needs a person's answer says so itself ([`needs_human`](delegate-sessions.md#a-question-only-a-person-can-answer)), whatever this is set to. `client` first puts it to the client's own question prompts (elicitation, and Claude Code's Tasks), for a client that has them; a client with none, or one that declines or cancels, falls back to the result. See [Questions from a delegate](delegate-sessions.md#questions-from-a-delegate).

Before v0.20.0 an absent value meant `client` in an interactive parent. Set `"client"` to keep that.

> **Known issue.** An interactive Codex parent (codex-cli 0.177.1) cancels ynh's question prompt without showing it under `client`; its model may then ask the person itself or answer in their place ([ynh #1297](https://github.com/eyelock/ynh/issues/1297)).

### idle_nudge (optional)

`true` or `false`; absent, it is on for a harness with [A2A delegates](delegate-sessions.md) and off otherwise (before v0.20.0, always off). Makes `ynh run` own the vendor's terminal and type a one-line nudge into the session when it is idle and a delegated task, or a [notice from one of its own delegates](delegate-sessions.md#notices-to-the-owning-session), waits in its inbox, so the session acts without a person prompting it. Set `false` to turn it off. Nothing is typed when it is off, and the vendor keeps the terminal. It acts only on an interactive session that takes tasks on Claude Code, Codex or Copilot CLI. An OpenCode session is [told by ynh's plugin](delegate-sessions.md#telling-the-session-a-task-is-waiting) instead, and a harness that sets `true` is told so. When the session takes no tasks, or the platform is unsupported, a harness that sets `true` is told why no nudge will be typed, and the default says nothing. It is silent, and the vendor keeps the terminal, for a one-shot run (a prompt given), a run whose stdin or stdout is not a terminal, and a run whose output ynh filters (a stream mode). It holds while a person is typing or has unsent text. macOS and Linux; on another platform ynh leaves the terminal alone. With it on, the vendor runs in its own session, so **Ctrl-Z does not suspend it**: the vendor prints "suspended" and nothing stops. A Wheelhouse sets it on every seat. A launch-time setting; it does not change an export. See [The typed nudge](delegate-sessions.md#the-typed-nudge).

### workspace (optional)

Extra folders the vendor CLI should be able to reach, such as sibling repositories: `"workspace": ["../ynh", "~/code/shared"]`. A request, not a grant. The operator's allow-list (`workspace_roots`, `YNH_WORKSPACE_ROOTS`) or `ynh trust accept` grants it, and some paths are never granted. See [Workspace Folders](workspace.md).

### tools (optional)

Limits on the session's tools: `"tools": {"deny": ["Agent"]}` names tools the session must not have, passed to each vendor that can deny them. See [Tool Deny](tool-deny.md).

### model_tiers (optional)

From v0.19.0. This harness's layer of the model tier table: which vendor model the reserved words `fast`, `balanced` and `deep` stand for, as an object of vendor, then tier, then the vendor's model. A layer may set a single cell: `"model_tiers": {"codex": {"deep": "gpt-5.6-terra"}}`.

It wins over the vendor adapter's built-in row and loses to `model_tiers` in `config.json`. It applies to the delegation of this harness as a delegate, and to `ynh run` and `ynh agent run` of it, and to the `model` of the delegates it names itself. Any tier other than `fast`, `balanced` or `deep`, or a model that is empty, starts with `-` or holds white space, is refused when the harness loads. A model tier word with no cell on its vendor is refused with a reason. The trust digest does not cover it. `ynh info` shows the model a tier word resolves to and the layer that set it (`model_tier`, `model_table_from`), and the delegation record carries the same two fields. See [Model tiers](delegates-reference.md#model-tiers).

### labels (optional)

Run labels for a run of this harness, as an object of `key` to `value`: `"labels": {"wheelhouse": "ynw"}`. They are merged with `config.json` labels, `YNH_LABELS` and `--label`, exported on the run's telemetry as `ynh.label.<key>`, and refused if they break the limits. Only the root harness's labels count; those of harnesses it includes are ignored. See [Run labels](telemetry.md#run-labels).

### launch_focus (optional)

The name of the focus a bare `ynh run` wakes with: interactive, the focus prompt as the first message, the focus's profile applied. It must name a key of the harness's own `focuses` whose prompt is not empty: never an included harness's `namespace:name` focus or a delegate's focus. `ynd validate` errors on any other value and `ynh run` refuses it; run an included harness's focus with `--focus namespace:name` instead. An explicit `--focus` or prompt overrides it, and `ynh agent run` and delegation ignore it. See [Focus: Launch focus](focus.md#launch-focus).

### profiles (optional)

Named configuration variants. A profile can override `hooks`, override `mcp_servers`, append additional `includes`, and change the `tolerance` of sensors through `sensor_overrides`. It cannot override identity fields (`name`, `version`, `description`), `delegates_to`, or `default_vendor`. See [Profiles](profiles.md) for full scope reference.

## Profiles

Profiles let a single harness carry multiple configurations — e.g. a `strict` profile with extra hooks for CI, or a `lite` profile that skips MCP servers.

### Selection Precedence

| Priority | Source | Example |
|----------|--------|---------|
| 1 (highest) | `--profile` flag | `david --profile strict` |
| 2 | `YNH_PROFILE` env var | `export YNH_PROFILE=strict` |
| 3 (lowest) | Top-level config | Fields in `.agents/harness/plugin.json` root |

When a profile is selected, its fields are **merged** with the top-level values:

- **`hooks`** use per-event replace. If the profile declares an event
  (e.g. `before_tool`), that event is replaced wholesale; events the
  profile does not declare are inherited from the top-level config.
- **`mcp_servers`** use deep merge. Profile entries win on collision;
  entries the profile does not declare are inherited. Setting a server
  to `null` in the profile removes an inherited server.
- **`includes`** are appended to the base harness's includes. A profile
  cannot remove a base include; it only adds.

### Example

```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "ops-team",
  "version": "1.0.0",
  "default_vendor": "claude",
  "hooks": {
    "before_tool": [
      {"matcher": "Bash", "command": "/usr/local/bin/basic-check.sh"}
    ]
  },
  "profiles": {
    "strict": {
      "hooks": {
        "before_tool": [
          {"matcher": "Bash", "command": "/usr/local/bin/strict-check.sh"}
        ],
        "on_stop": [
          {"command": "/usr/local/bin/audit-log.sh"}
        ]
      }
    },
    "lite": {
      "mcp_servers": {}
    }
  }
}
```

Running `ops-team --profile strict` uses the strict `before_tool` hook in
place of the basic one, and keeps any base hooks on other events.

### Profile-level includes

Profiles can pull in additional artifact sources that are only active when
the profile is selected. This is how a single harness can ship a
"user-facing" view by default and a "contributor" view under a
`maintainer` profile:

```json
{
  "name": "ops-team",
  "version": "0.1.0",
  "default_vendor": "claude",
  "profiles": {
    "maintainer": {
      "includes": [
        {"local": "maintainer"}
      ]
    }
  }
}
```

Running `ops-team` gives users the base artifact set (whatever sits at the
harness root under `skills/`, `agents/`, `rules/`, `commands/`). Running
`ops-team --profile maintainer` additionally includes everything from the
harness's `maintainer/` directory on top of the base set.

Profile-level includes use the same schema as top-level `includes` — either
a remote Git source (`git`) or a local path (`local`), with optional
`path`, `ref`, and `pick`.

## Installing an Agent Plugin

A directory whose root `plugin.json` declares the
[Agent Plugins](https://agent-plugins.org) schema is a portable package, not
a ynh harness, and `ynh install` takes it as one. ynh never writes into the
package: the harness is derived from it in memory every time it is loaded,
so the directory stays a clean Agent Plugin whether it sits in your own tree
(a local install) or in ynh's copy (a git install). The install record notes
`"format": "agent-plugin"`.

What the derivation carries:

| In the package | In the harness |
|---|---|
| `plugin.json` identity (`name`, `version`, `description`, `author`, `keywords`) | the same fields; a missing `version` reads as `0.0.0` |
| `skills/<name>/SKILL.md` | skills, as for any harness |
| `mcp.json` | `mcp_servers`, each server keeping its declared transport |
| `com.github.copilot/` with `agents/`, `rules/` or `commands/` | a local include of that directory, so its artifacts assemble with source attribution |
| `AGENTS.md` | instructions |

What it does not: hooks, in any client's namespace or at the root, are that
client's own shape and are not read as ynh's canonical events; the loader
says so once, at install. `extensions` data is not interpreted, and
`ynd export --format agent-plugin` of such a harness warns which namespaces
it cannot reproduce. There is no `env_passthrough`: an Agent Plugins client
expands only `${PLUGIN_ROOT}` and `${PLUGIN_DATA}`, so any other `${VAR}` in
a server's `env` reaches the server literally, exactly as it would under
Codex or Copilot. See [MCP servers](mcp.md#plugin-placeholders) for what ynh
resolves at assembly time.

A derived harness cannot be edited with `ynh mcp`, `ynh include` and the
other manifest editors, because there is no manifest file to edit and
writing one would change what the package is. Edit its `plugin.json` and
`mcp.json` directly, or export it as a harness.

The loader applies the specification's own failure boundaries: a fatal
manifest violation rejects the package, an invalid top-level `mcp.json`
disables MCP for it, and an invalid skill or server entry is skipped and
reported while the rest loads. `ynd validate <dir>` shows the same findings
before you install.

## Editing an Installed Harness

After a harness is installed, use `ynh include` to add, remove, or update its Git includes from the CLI — no manual JSON editing required.

### Add an include

```bash
ynh include add <harness> <url|path> [--path <subdir>] [--pick <items>] [--ref <ref>] [--as <alias>] [--git] [--hooks] [--replace] [--trust]
```

The source is a Git URL, or a path to a directory on disk: absolute, starting `./`, `../` or `~/`, or an existing directory. A path is recorded as a `local` include, so `--as`, `--pick` and the rest apply to it and nothing is cloned. A path inside the harness is stored relative to it; one outside is stored absolute, and the source allow-list governs it. `--ref` is Git-only. `--git` keeps a path a Git source (a repository on disk, such as `.` for the harness's own repo). `remove` and `update` find a local include by the path as typed.

`--as <alias>` sets the include's `as`: the namespace its focuses and profiles are selected under. The alias must be a valid harness name and may not contain `:`.

`--hooks` sets `"hooks": true`: the included harness's hooks run in the session. Without it they are declared but not carried, and a warning names them unless the include says `"hooks": false`. See [Hooks from Included Harnesses](hooks.md#hooks-from-included-harnesses).

`<harness>` is the installed harness name **or** a filesystem path to a harness directory. Names resolve to `~/.ynh/harnesses/<name>`; a leading `/` or `.` forces path semantics.

When targeting an installed harness by name, the new include is pre-fetched immediately so `ynh run` works without a separate `ynh update`. When targeting a local path (not yet installed), the JSON is updated only.

`--replace` overwrites an existing URL+path combination instead of erroring.

`--trust` accepts the installed harness again in the same step, when the change moved what it executes. The change is checked before anything is written, so a refused call leaves the harness and its trust record as they were. It works only at full 40-character commit SHAs (the harness's own ref and every remote include that brings commands and every native delegate entry from another repository) and is recorded as `include --trust`. Without it, the command says the harness is no longer trusted and `ynh run` refuses it until `ynh trust accept`. `--trust` needs an installed harness id, not a path.

### Remove an include

```bash
ynh include remove <harness> <url> [--path <subdir>] [--trust]
```

If the same URL appears at multiple paths (monorepo), `--path` selects which entry to remove.

Removing an include changes what an installed harness executes, so an accepted harness reads `changed` afterwards: without `--trust` the command says the harness is no longer trusted and names `ynh trust accept`. With `--trust` it records the new digest as accepted in the same step, under the same full-SHA rule as `include add`: everything that remains and brings commands must be pinned to a full 40-character commit SHA, or the removal is refused and nothing is changed.

### Update an include

```bash
ynh include update <harness> <url> [--from-path <subdir>] [--path <newpath>] [--pick <items>] [--ref <ref>] [--trust]
```

Only the flags you supply are changed; others are left unchanged. `--from-path` disambiguates which entry to target when the URL matches multiple includes. `--path` sets a new path value on the selected entry. `--trust` works as it does for `include add`.

### Pick validation

When `--pick` is supplied, `ynh include add` and `ynh include update` validate that every named artifact exists in the fetched source before writing the `.agents/harness/plugin.json`. An error lists both the unknown names and what's available.

### Disambiguation rules

Includes are keyed by **URL + path**. When a URL matches multiple includes and no path is given, the command errors and lists the paths that would disambiguate:

```
Error: include "github.com/example-org/tools" matches multiple entries:
  skills/dev
  skills/tech
Use --path (remove) or --from-path (update) to disambiguate
```

See [Include Editing](tutorial/include-editing.md) for a full walkthrough.

## Examples

### Minimal

`.agents/harness/plugin.json`:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "scratch",
  "version": "0.1.0",
  "default_vendor": "claude"
}
```

Just a named launcher. Useful as a starting point.

### Harness with external skills

`.agents/harness/plugin.json`:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "david",
  "version": "0.1.0",
  "description": "David's coding harness",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/eyelock/claude-config-toolkit",
      "pick": ["skills/commit", "skills/tdd", "skills/create-pr"]
    }
  ]
}
```

### Team with private repos

`.agents/harness/plugin.json`:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "team-dev",
  "version": "1.0.0",
  "default_vendor": "claude",
  "includes": [
    {"git": "github.com/eyelock/assistants", "path": "skills/dev"},
    {
      "git": "git@github.com:company/internal-tools.git",
      "path": "ai-config"
    }
  ],
  "delegates_to": [
    {"git": "git@github.com:company/team-ops-harness.git"}
  ]
}
```

### Multi-source composition

`.agents/harness/plugin.json`:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "full-stack",
  "version": "1.0.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/eyelock/claude-config-toolkit",
      "pick": ["skills/commit", "skills/tdd"]
    },
    {
      "git": "github.com/vercel-labs/skills",
      "pick": ["skills/next-app-router"]
    },
    {
      "git": "github.com/company/design-system",
      "path": "ai",
      "pick": ["rules/component-standards.md"]
    }
  ],
  "delegates_to": [
    {"git": "github.com/company/team-backend-harness"},
    {"git": "github.com/company/team-design-harness"}
  ]
}
```
