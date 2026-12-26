# ynd Developer Tools

`ynd` is a companion CLI for authoring and maintaining ynh harnesses. It scaffolds artifacts, validates structure, formats markdown, compresses prompts, inspects codebases to generate new skills and agents, exports harnesses as vendor-native plugins, and builds marketplaces.

## Install

ynd ships alongside ynh — both binaries are included in every release.

```bash
brew tap eyelock/tap && brew install ynh
# or download from GitHub releases
```

## Commands

### create

Scaffold a new artifact or full harness.

```bash
ynd create harness my-team     # full harness directory structure (.agents/harness/plugin.json + artifacts)
ynd create skill commit        # skills/commit/SKILL.md
ynd create agent reviewer      # agents/reviewer.md
ynd create rule be-nice        # rules/be-nice.md
ynd create command deploy      # commands/deploy.md
```

Every command takes `--help` for its own flags and behaviour:

```bash
ynd export --help      # this command's flags, not the whole page
```

### lint

Lint markdown, shell blocks, and config files for common issues.

```bash
ynd lint                       # all files under CWD
ynd lint path/to/harness       # specific directory
ynd lint --harness ./my-harness  # explicit harness flag
```

#### Ignoring paths: `.yndignore`

`ynd lint`, `ynd validate` and `ynd fmt` skip git-ignored files, `.git`,
`node_modules`, `vendor` and a few others. That does not help with tracked
files that are meant to be broken: eval fixtures for a skill that diagnoses
broken skills fail lint by design, and they must stay in git.

Put a `.yndignore` at the root of the tree you walk, in
[gitignore syntax](https://git-scm.com/docs/gitignore#_pattern_format)
(comments, `!` negation, `**`, a trailing `/` for directories, a leading `/` to
anchor at the root). All three commands read it, so they walk the same set.

```gitignore
# .yndignore: deliberately broken fixtures for the skill-doctor evals
evals/fixtures/
*.broken.md
!evals/fixtures/keep-me.broken.md
```

With that file at `./`, `ynd lint .`, `ynd validate .` and `ynd fmt .` do not
see anything under `evals/fixtures/`, including a harness inside it. Rules:

- Only the root you name is consulted: `ynd lint skills/` reads
  `skills/.yndignore`, not the repository's. Run from the directory that holds
  the file, or name that directory.
- A file named outright (`ynd lint evals/fixtures/a.md`) is still checked.
  Naming a path is a direct request.
- Patterns are matched by `git check-ignore` against a scratch repository, so
  the answer is the same inside a git repository, outside one, and in a
  worktree, and the tree's own `.gitignore` and your global excludes do not
  change it. `.gitignore` still applies separately, as before.
- It needs `git` on the PATH. If a `.yndignore` exists and cannot be applied,
  the command fails rather than lint the files you excluded. With no
  `.yndignore`, git is not required.

#### Declared reads

An artifact that tells an agent to open a file can name one that never ships.
It works for the author, whose checkout has the file, and breaks for everyone
who installs the harness. That shipped three times (#249, #256, #276): an agent
reading `docs/`, two skills reading `testdata/`, and a focus prompt reading a
`README.md`.

Nothing in the text separates those from the many paths an artifact names
legitimately, so the manifest states the intent and `ynd lint` checks it:

```json
"reads": {
  "skills/ynh-guide": ["skills/ynh-guide/references/what-moves-where.md"]
}
```

Keys are artifact paths, values are paths relative to the harness root. A
declared read must resolve **inside a shipping artifact directory**:
`skills/`, `agents/`, `rules/` or `commands/`. Existing in your repository is
not enough, and is exactly the trap: every one of the three defects named a
path that was present at the time.

```
skills/ynh-guide reads "docs/tutorial/first-harness.md", but that is not inside
a shipping artifact directory (skills/, agents/, rules/, commands/), so it will
not exist once installed
```

Lint also reports a key naming an artifact the harness does not have, so a
renamed skill cannot leave a declaration silently covering nothing.

Declaring nothing is not an error. A harness with no `reads` is not checked,
so adoption is incremental.

### validate

Validate harness structure: required files, frontmatter fields, directory layout,
and JSON Schema conformance (`plugin.json` against `plugin.schema.json`;
`.agents/harness/marketplace.json` against `marketplace.schema.json`), plus the
cross-field rules assembly enforces that a schema cannot express.

Given a `marketplace.json` file directly (`ynd validate path/to/marketplace.json`),
`validate` first tells the three files of that name apart:

| Shape | Where it lives | Validated as |
|---|---|---|
| Registry index | `.agents/harness/` | `marketplace.schema.json` |
| Vendor index | `.claude-plugin/`, `.cursor-plugin/`, `.github/plugin/` or `.agents/plugins/` | a `name` and `plugins`, each with a `name` and a `source`; under `.github/plugin/`, a `git-subdir`, `npm`, `archive` or `command` source is refused |
| Build config | anywhere else, and it lists `harnesses` | the build config's own checks |

A file that is none of the three is refused, not linted as one of them. See
[Marketplace & Distribution](marketplace.md) for the shapes in full.

One of those is worth naming. An MCP `env`/`headers` value referencing
`${VAR}` that the harness does not list in `env_passthrough` **cannot
assemble** — `ynd preview`, `ynh run` and `ynh agent run` all reject it. It
used to pass `validate` and `lint` and fail only at run time, which is worst
under automation: an unattended agent run does its setup and dies on a config
error a pre-flight check could have caught.

`validate` checks **declaration only**, never whether the variable is set. An
unset variable is legitimately a run-time condition — a developer without the
credential still needs validation to pass; an undeclared one never is.

The check is **silent when a harness declares no `env_passthrough` at all**.
Such a harness may be authored purely for distribution: `ynd export`
deliberately leaves `${VAR}` literal so the exporter's credentials are not
baked into a shared bundle, and strips `env_passthrough` from the artifact
entirely — it is a local-assembly allowlist that never reaches the consumer,
whose own CLI resolves the variable. Flagging that would redden a harness that
works, and demand an allowlist with no effect on the thing it ships. A harness
that declares an allowlist and misses an entry is the realistic mistake, and
that is what this catches.

When given a directory, validates all harnesses found within it and also checks
for a `.agents/harness/marketplace.json` at the root of that directory.

A harness report never stops at "valid". It lists what was checked, so a pass is
something you can read rather than take on trust:

```text
.: valid
  checked:
    manifest     .agents/harness/plugin.json against https://eyelock.github.io/ynh/schema/plugin.schema.json
    includes     https://github.com/eyelock/assistants path skills/dev pick skills/dev-review
                 https://github.com/eyelock/ynm path .agents pick skills/ynm-agent
    mcp_servers  ynm runs `ynm serve`
    hooks        on_session_start runs `ynm hook session-start`
    profiles     quick
    focuses      none
    sensors      none
    delegates_to none
    skills       none
    agents       none
    rules        none
    commands     none
    instructions none
```

Each part the harness does not have reads `none`. An `INVALID` harness prints its issues
first and then the same list.

A harness in the [`.agents/` layout](harnesses.md#directory-structure) gets one more row,
`artifacts    .agents/`, before `skills`, and its issues name the folder they were found in:

```text
my-project: INVALID
  - .agents/skills/review/SKILL.md missing 'name' field
  checked:
    ...
    artifacts    .agents/
    skills       review
    ...
```

A harness in the root layout prints no `artifacts` row.

```bash
ynd validate                   # current directory (harnesses + root marketplace.json)
ynd validate path/to/harness   # specific harness
ynd validate --harness ./my-harness  # explicit harness flag
```

A directory whose root `plugin.json` declares the
[Agent Plugins](https://agent-plugins.org) schema is a different package
format that happens to share the filename. `validate` recognises it by that
`$schema` value and checks it against the Agent Plugins specification instead:
the closed manifest, `skills/` discovery (immediate children with a regular
`SKILL.md`, valid Agent Skills frontmatter), and `mcp.json` (typed servers,
one-token commands, placeholder and working-directory rules, HTTPS for
non-loopback URLs). Findings are printed with the specification's own
boundaries in mind: an unknown manifest field or a broken skill is reported
and would not stop a client loading the rest, while an invalid `mcp.json`
disables MCP for the plugin. `validate` fails on either kind, because an
author about to publish wants both fixed. `lint` applies the same routing to
any `plugin.json` it walks, so an Agent Plugins manifest is not held to the
ynh manifest's `version` requirement or name rule.

```bash
ynd validate ./my-agent-plugin   # root plugin.json with the agent-plugins.org $schema
```

`validate` honours [`.yndignore`](#ignoring-paths-yndignore) when it searches a
directory for harnesses.

#### Sensors

Beyond the manifest schema, `validate` checks each declared sensor's source,
role, tolerance and focus references, plus: a `count` ratchet needs a `command`
source, `output.match` must compile, and a `reference.path` must be a relative
directory that exists in the harness. A sensor set meant to be included is
checked as an ordinary harness, because it is one.

The harness's own top-level `sensor_overrides` (tuning sensors its includes
bring) are checked with the same wording `ynh check` refuses with: the shape,
the tolerance and ratchet values, only those two keys, and no override of a
sensor this harness declares itself. Whether each name is declared by an
include is checked too, reading local includes and git includes already in the
include cache, honouring `"sensors": false`, and never touching the network.
An include that cannot be read is listed under `checked:` as `not checked:`
and does not fail validation; run `ynh update` to cache it and validate again.

### fmt

Format markdown files — normalise headings, whitespace, and list markers.

```bash
ynd fmt                        # all .md files under CWD
ynd fmt skills/                # specific directory
ynd fmt --harness ./my-harness   # explicit harness flag
```

`fmt` rewrites files, so it matters that it skips what `.gitignore` and
[`.yndignore`](#ignoring-paths-yndignore) exclude.

### compress

Compress prompt/instruction text using LLM-powered SudoLang-style techniques. Requires a vendor CLI on PATH: `claude`, `codex`, Cursor's `agent` or `copilot`, tried in that order unless `-v` names the vendor. OpenCode is deliberately not one of them: it has no argument that turns its tools off, and `ynd` sends file content as the prompt, so a model that may run commands on it is not a text answer.

A backup of every file is saved to `~/.ynd/backups/` before overwriting. Use `--restore` and `--list-backups` to manage backups.

```bash
ynd compress                   # discover and compress all .md files
ynd compress AGENTS.md         # specific file
ynd compress -y verbose.md     # skip confirmation prompt
ynd compress -v claude         # use specific vendor CLI
YNH_YES=1 ynd compress file.md # skip confirmation via env var
CI=true ynd compress file.md   # also skip confirmation (CI convention)

# Backup management
ynd compress --list-backups AGENTS.md   # show backup history
ynd compress --restore AGENTS.md        # restore latest backup
ynd compress --restore --pick 2 AGENTS.md  # restore specific backup
```

### inspect

Interactive codebase walkthrough. Detects project signals and uses an LLM to suggest skills and agents tailored to your stack.

Generated artifacts are written into the vendor-specific config directory by default (e.g. `.claude/skills/`, `.claude/agents/`). Use `--output-dir` to override.

```bash
ynd inspect                    # auto-detect vendor CLI, write to .{vendor}/
ynd inspect -v claude          # use specific vendor
ynd inspect -o .               # write artifacts to project root instead
ynd inspect -o /tmp/out        # write artifacts to a custom directory
YNH_YES=1 ynd inspect          # skip prompts via env var
YNH_VENDOR=cursor ynd inspect  # vendor via env var
```

### preview

Show the assembled vendor-native output for a harness without installing it. Useful for verifying hook config, MCP config, and artifact layout before shipping.

```bash
ynd preview ./my-harness                    # default: Claude vendor, stdout
ynd preview ./my-harness -v cursor          # specific vendor
ynd preview ./my-harness -v claude -o ./out # write to directory
ynd preview ./my-harness --profile strict   # preview with a specific profile
ynd preview ./my-harness --focus review     # preview with a focus (resolves to its profile)
ynd preview --harness ./my-harness          # explicit harness flag
```

| Flag | Description |
|------|-------------|
| `-v, --vendor <name>` | Vendor to assemble for. Default: `claude` |
| `-o, --output <dir>` | Write output to directory instead of stdout |
| `--harness <dir>` | Harness source directory (alternative to positional arg) |
| `--profile <name>` | Profile to apply during assembly. Repeatable: at most one unqualified value (the root's) and one `namespace:name` per included harness, such as `--profile work --profile github:ci` (see [Profiles of included harnesses](profiles.md#profiles-and-focuses-of-included-harnesses)) |
| `--focus <name>` | Focus to apply during assembly (mutually exclusive with `--profile`). `namespace:name` takes a focus of an included harness |

Preview lists the focuses and profiles an included harness offers, under "Focuses from included harnesses:" and "Profiles from included harnesses:", with the namespaced names to pass. It also lists the hooks that came from included harnesses ("Hooks from included harnesses:") and those declined for want of `"hooks": true`, each with its source, and warns about the declined ones on stderr.

Preview lists the MCP servers that came from included harnesses under "MCP servers from included harnesses:", each with the include chain that supplied it (`github (from eyelock/assistants//ynh/github)`). The harness's own servers are not listed there: the MCP file already shows them. See [MCP Servers: Servers from Included Harnesses](mcp.md#servers-from-included-harnesses).

Preview also lists the MCP servers each delegate carries, under "MCP servers of delegates:", one line per server as `<delegate>: <server>`, marked `(its own)` or `(from <include>)` when one of the delegate's included harnesses supplied it. These are the delegate's subagent's servers, not the session's. See [MCP Servers: MCP Servers of Delegates](mcp.md#mcp-servers-of-delegates).

When no `-o` flag is given, preview prints a tree with file contents to stdout. With `-o`, it writes the full assembled output to the specified directory.

Preview supports the same source types as export: local directories with `.agents/harness/plugin.json` or bare `AGENTS.md` directories.

See [Developer Preview](tutorial/developer-preview.md) for a guided walkthrough.

### diff

Compare assembled harness output across two or more vendors. Shows which files are unique to each vendor, which have different content, and which are identical.

```bash
ynd diff ./my-harness                       # compare all vendors (claude, codex, copilot, cursor, opencode)
ynd diff ./my-harness claude cursor         # compare specific vendors (positional)
ynd diff ./my-harness -v claude,cursor      # compare specific vendors (flag)
ynd diff ./my-harness claude cursor codex   # three-way comparison
ynd diff ./my-harness --profile strict      # diff with a specific profile applied
ynd diff ./my-harness --focus review        # diff with a focus applied
ynd diff --harness ./my-harness             # explicit harness flag
```

Files are paired across vendors by what they are, not where each vendor puts them. The same skill, agent, rule or command pairs across vendors' config directories (`.claude/skills/x/SKILL.md` with `.cursor/skills/x/SKILL.md`), as do the plugin manifest (`.claude-plugin/plugin.json` with `.codex-plugin/plugin.json`) and the instructions file (`CLAUDE.md` with `.cursorrules`). A marketplace index is not a plugin manifest and never pairs with one: Codex keeps its index at `.agents/plugins/`. Any other file is that vendor's own and is never paired, even when two vendors happen to use the same name: hook config (`.claude/hooks/hooks.json`, `.cursor/hooks.json`, `.codex/hooks.json`) is always reported as only in its vendor.

The diff output groups files into four categories:
- **Only in \<vendor\>**: files unique to that vendor (e.g., `.claude/hooks/hooks.json` for Claude hooks)
- **Different content**: files present in both but with different content
- **Same content, vendor-specific rendering**: the same artifact in the form each vendor requires (e.g., Cursor's `.mdc` rules against `.md`)
- **Identical**: files present in both with the same content

At least two vendors are required for comparison. If no vendors are specified, all registered vendors are compared.

See [Developer Preview](tutorial/developer-preview.md) for a guided walkthrough.

### compose

Show what a harness resolves to once its includes, delegates and profiles are applied, before any vendor assembly, with each artifact's source.

```bash
ynd compose ./my-harness                    # JSON (the default)
ynd compose ./my-harness --format text      # readable listing
ynd compose ./my-harness --profile staging  # with a profile applied
```

The fields are listed in the [reference](reference.md#ynd-compose-source-argument).

### export

Export a harness as vendor-native plugins. Resolves all remote includes, flattens artifacts, and writes distributable output per vendor.

```bash
ynd export ./my-harness                          # all vendors → ./dist/my-harness/
ynd export ./my-harness -v claude,cursor          # specific vendors only
ynd export ./my-harness -o ./out                  # custom output directory
ynd export ./my-harness --merged                  # single dir with every vendor's manifest
ynd export ./my-harness --format agent-plugin     # one portable Agent Plugins package
ynd export ./my-harness --clean                   # remove output dir before export
ynd export ./my-harness --profile strict          # export with a specific profile applied
ynd export ./my-harness --focus review            # export with a focus applied (mutex with --profile)
ynd export --harness ./my-harness                 # explicit harness flag
ynd export github.com/user/repo --path harnesses/david  # from a monorepo
```

| Flag | Description |
|------|-------------|
| `-o, --output <dir>` | Output directory. Default: `./dist/<harness-name>/` |
| `-v, --vendor <names>` | Comma-separated vendors. Default: all registered (`claude,codex,copilot,cursor,opencode`) |
| `--harness <dir>` | Harness source directory (alternative to positional arg) |
| `--path <subdir>` | Subdirectory within source (for monorepos). Must be a relative path with no `..` traversal. |
| `--profile <name>` | Profile to apply during assembly. Repeatable, and `namespace:name` selects a profile of an included harness, as for `ynd preview` |
| `--merged` | Single output dir with all vendor manifests (for CI/marketplace use) |
| `--format <name>` | `vendor` (default) writes each vendor's own plugin layout; `agent-plugin` writes one portable [Agent Plugins](https://agent-plugins.org) package. Not combinable with `--merged` |
| `--clean` | Remove entire output dir before export. Runs only once the source has loaded, so a refused export (a legacy tree, an unknown profile) neither creates nor empties `-o` |

**Output structure** (per-vendor mode):

```
dist/my-harness/
├── claude/
│   ├── .claude-plugin/plugin.json
│   ├── skills/<name>/SKILL.md
│   ├── agents/<name>.md
│   ├── rules/<name>.md
│   └── commands/<name>.md
├── cursor/
│   ├── .cursor-plugin/plugin.json
│   ├── skills/
│   ├── agents/
│   ├── rules/
│   └── commands/
├── codex/
│   ├── .codex-plugin/plugin.json
│   └── skills/<name>/SKILL.md
├── copilot/
│   ├── .claude-plugin/plugin.json
│   ├── skills/<name>/SKILL.md
│   └── agents/<name>.md
└── opencode/
    ├── skills/<name>/SKILL.md
    ├── agents/<name>.md
    ├── rules/<name>.md
    ├── commands/<name>.md
    ├── .opencode/opencode.json
    ├── .opencode/plugins/ynh-hooks.ts
    └── AGENTS.md
```

Key differences from runtime layout:

- Export places artifacts at the plugin root (`skills/`), not inside the vendor config dir (`.claude/skills/`)
- Claude, Copilot and Cursor exports write no instructions: a plugin cannot carry them (OBSERVED live, ynh #722 and #739), so the export warns. The instructions reach Claude Code and Copilot under `ynh run` (on Cursor that is unverified, [L35](vendor-parity.md#l35-cursor-under-ynh-run-not-shown-live)), or from the installing project's own file. Only OpenCode's export carries `AGENTS.md`
- Codex carries skills, hooks and MCP servers only — agents, rules, commands and delegates are excluded with warnings, and so are the harness's instructions, which a Codex plugin cannot carry
- Copilot carries skills, agents and commands (which it loads as skills); rules are excluded with a warning
- Copilot reuses Claude's `.claude-plugin/plugin.json` schema (Copilot's plugin loader reads the same format)
- OpenCode has no plugin manifest and no Agent Plugins support, so its export is the run-directory layout without a manifest: nothing installs it as a plugin. Delegates are excluded with a warning, as for Codex. MCP servers go to `.opencode/opencode.json` and hooks to the generated `.opencode/plugins/ynh-hooks.ts`. Rules are written as files, not composed into `AGENTS.md`, which ynh does only at launch
- `--merged` produces one directory with all vendor manifests, Codex's included; Claude and Copilot share the same `.claude-plugin/plugin.json`, which both render identically. `ynd marketplace build` exports each harness entry this way. The shared tree keeps agents, rules and commands for the vendors that read them, and the Codex, Copilot and OpenCode warnings above are printed in merged mode too, because those vendors still do not load them
- Hooks go to `hooks/<vendor>.json` at the plugin root, named by the `"hooks"` field of that vendor's manifest; there is no shared `hooks/hooks.json` (see [Hooks: Config File Locations](hooks.md#config-file-locations))
- MCP servers go to each vendor's plugin file: `mcp/claude.json` (named by the `"mcpServers"` field of `.claude-plugin/plugin.json`), Codex's `.mcp.json` (named by its manifest), Cursor's `mcp.json` and Copilot's `.github/mcp.json`. No two share a path, and every manifest is written after the files it names (see [MCP Servers: Config File Locations](mcp.md#config-file-locations))
- An MCP server carried by an included harness exports like the root's own, unless it points into the include's directory (a command or `cwd` starting with `./`, or a `${PLUGIN_ROOT}` reference), which the plugin does not contain. The export then stops with an error naming the server and the include; declare that server in the root harness, or set it to `null` there (see [MCP Servers: Exporting](mcp.md#exporting))
- A delegate's MCP servers are written into its agent unexpanded, with a warning that Claude Code ignores `mcpServers` in a plugin's agents. A delegate server that points into the delegate's own directory, or into one of its includes, cannot be exported, because the plugin carries the agent file and not the delegate's directory: the export stops with an error naming the delegate and the server (see [MCP Servers: Exporting delegates](mcp.md#exporting-delegates))

**Output structure** (`--format agent-plugin`):

Agent Plugins is the portable package format Codex, Copilot, VS Code and
Cursor load directly. Its portable core is small: a root `plugin.json`,
skills, and a typed `mcp.json`. Everything else is client-specific and
travels only inside a namespace the client has published. `-v` therefore
means something different here: it does not pick output trees, it picks
which clients' namespaces and compatibility files join the one portable
tree. The default is every vendor.

```
dist/my-harness/
├── plugin.json                  # portable manifest ($schema, name, version, ...)
├── skills/<name>/SKILL.md       # portable
├── mcp.json                     # portable, every server carries its transport type
├── AGENTS.md                    # ynh's instructions; not a portable component
├── com.github.copilot/          # -v copilot: agents/, commands/ (and delegates); commands/ here not loaded live
├── com.openai/hooks/hooks.json  # -v codex: hooks, pointed to from extensions.com.openai
├── .claude-plugin/plugin.json   # -v claude: Claude Code has not adopted the format,
├── mcp/claude.json              #   so it gets its own manifest, the MCP and hooks files
├── hooks/claude.json            #   that manifest names, agents/, rules/, commands/ and
├── agents/ rules/ commands/     #   which the spec calls a compatibility package
└── scripts/                     # the scripts a hook runs, shipped once
```

The Claude Code files follow the same layout as a per-vendor export: hooks
in `hooks/claude.json` and MCP servers in `mcp/claude.json`, each named by
`.claude-plugin/plugin.json` only when the package carries it. Nothing goes
to `hooks/hooks.json` or `.mcp.json`, the paths Codex discovers by default.
Every hook file anchors a `./` script at the plugin root in its client's own
variable (`${CLAUDE_PLUGIN_ROOT}` for Claude Code, `${PLUGIN_ROOT}` for
Codex), and the script is copied into the package.

What the format cannot carry is reported, not silently dropped:

- Agents, rules, commands, delegates and hooks reach only the selected
  vendors that load them from this package (Copilot's namespace, Codex's hooks
  pointer, Claude Code's compatibility layer). Cursor has published no
  namespace, so with `-v cursor` alone they are warned about and left out.
- An MCP server the format cannot express is left out of `mcp.json` with the
  reason: a `command` that is a shell string rather than one executable token,
  an absolute or bare-relative command path, a plain `http` URL to a
  non-loopback host. Claude Code's `mcp/claude.json` still carries every server.
- A `${VAR}` reference in `env` or `headers` is kept literal, as every export
  is, but Agent Plugins clients expand only `${PLUGIN_ROOT}` and
  `${PLUGIN_DATA}`, so the server receives the text as written. The export
  says so per server. Cursor expands neither placeholder.
- A harness name outside the spec's rule (lowercase, digits, `-` and `.`) is
  normalised and the change reported: `My_Harness` becomes `my-harness`.

The package is validated against the specification before the command
returns; `ynd validate <dir>` runs the same check on demand.

See [Export](tutorial/export.md) for a guided walkthrough.

### marketplace build

Build a marketplace from a collection of harnesses and pre-built plugins. Each entry is exported with vendor manifests for Claude Code, Cursor, Codex, and Copilot, and indexed for all four. OpenCode has no manifest or marketplace format, so a merged entry carries no OpenCode manifest (only `.opencode/opencode.json` and the hooks plugin when the harness declares MCP servers or hooks) and no OpenCode index is written.

#### From the registry index

The registry index, `.agents/harness/marketplace.json`, is also the build input ([ynh #395](https://github.com/eyelock/ynh/issues/395)). With no argument, `ynd marketplace build` reads it when the current directory has one, and writes each vendor's marketplace index **in place**, at the repository root beside it: `.claude-plugin/`, `.cursor-plugin/`, `.github/plugin/` and `.agents/plugins/`. Nothing is built: no plugins are copied or exported, and each entry's source is written in the form that vendor's index takes. Only `plugins` entries are written: `harnesses` entries stay in the registry index for `ynh search` and `ynh install`, and reach no vendor index, so a harness with a github-with-path source never makes the Copilot or Codex build refuse. An index with no plugins (harnesses only) is refused and nothing is written, so a hand-kept vendor index is never overwritten with an empty one. `-o` writes the indexes elsewhere, and `-v` picks vendors.

A source a vendor cannot carry is refused, naming the entry and the vendor, and nothing is written: Copilot CLI cannot install from a `git-subdir` source (nor a `github` source with a `path`), and Codex's index lists local plugins only, so a remote entry stops a build for Codex. A default build over every vendor refuses when any vendor cannot carry an entry, as it does here; pass `-v` for the vendors that can, and the error names the entry, the vendor and that fix. A plugin's relative path is relative to the repository root, not to `metadata.harnessRoot`, which applies to harnesses only. OpenCode has no marketplace index and writes none. A path to a registry index works too; a build config, `./marketplace.json` with typed entries, still builds as below, with a warning, for this release only.

```bash
ynd marketplace build                             # the registry index here, else ./marketplace.json
ynd marketplace build config/marketplace.json     # custom config path
ynd marketplace build -o ./marketplace-dist       # custom output directory
ynd marketplace build -v claude,cursor            # specific vendors
ynd marketplace build marketplace.json --clean    # build config only: empty the output dir first
```

| Flag | Description |
|------|-------------|
| `-o, --output <dir>` | Registry index: the root the indexes are written under (default: the repository root beside the index). Build config: the output directory (default `./dist`) |
| `-v, --vendor <names>` | Comma-separated vendors. Default: every registered vendor (`claude,cursor,codex,copilot,opencode`) |
| `--format <name>` | Build config only. `vendor` (default) or `agent-plugin`, one [Agent Plugins](https://agent-plugins.org) package per harness entry. Refused with a registry index |
| `--clean` | Build config only (refused with a registry index). Empties the output dir before building. Refuses the filesystem root, your home, the current directory and any git working copy, except the repository a previous `ynd marketplace build` created in that directory: that one is emptied but keeps its `.git`, so the rebuild commits on top and the history survives. Asks before deleting a non-empty directory unless `-y`, `YNH_YES` or `CI` is set. Runs only once every entry has been checked, so a refused build neither creates nor empties `-o`. |

**The build config is read for this release only.** A `./marketplace.json` build config (typed entries, listing `harnesses`) still builds, but prints a warning that names `ynd migrate`, which folds it into the registry index ([ynh #395](https://github.com/eyelock/ynh/issues/395)). The release after this one refuses it with the same line ([ynh #1067](https://github.com/eyelock/ynh/issues/1067)).

**Config format** (`marketplace.json`, read for this release only):

```json
{
  "name": "my-marketplace",
  "owner": { "name": "My Org" },
  "harnesses": [
    { "type": "plugin", "source": "./plugins/foo" },
    { "type": "harness", "source": "./harnesses/bar" },
    { "type": "harness", "source": "github.com/user/repo", "path": "harnesses/baz" }
  ]
}
```

- `plugin` entries are copied as-is (already in vendor-native format)
- `harness` entries are fully exported — includes resolved, artifacts flattened
- Codex participates like the other vendors: it gets its own index at `.agents/plugins/marketplace.json` using its native `source`/`policy` format
- A `harness` entry's export warnings are printed to stderr, the same warnings `ynd export --merged` reports, each as a `warning:` line prefixed with the entry's name, followed by a `  Fix:` line when a fix is known: `warning: reviewer: hook script ./scripts/guard.sh is not a file in the harness, so the plugin does not carry it`. Warnings never change the exit code. `plugin` entries are copied, not exported, so they produce none

### migrate

Run the format migration chain against a harness or registry directory.
Handles any registered migrator generically — the command itself knows
nothing about specific formats. See [docs/migration.md](migration.md) for
the full 0.1 → 0.2 migration guide.

```bash
ynd migrate                    # current directory
ynd migrate ./my-harness       # specific directory
ynd migrate ./harnesses        # walk tree, migrate every match
```

Idempotent: safe to run twice. No-op if the target already uses the new
format. It is the only command that converts `.harness.json` and
`registry.json`: every other `ynh` and `ynd` command refuses a tree that
still uses them, names this command as the fix, and leaves the tree
untouched. Installs ynh copied under `~/.ynh/harnesses/` are its own and are
converted on load.

**Folding a build config.** `ynd migrate` also folds a root build config (a `./marketplace.json` that lists `harnesses` with typed entries, [ynh #395](https://github.com/eyelock/ynh/issues/395)) into the registry index, `.agents/harness/marketplace.json`, then removes the build config. The target itself is where it looks, not the tree beneath it. The index is created when there is none; when the root holds a legacy `registry.json` and no index, that is converted first and the build config folds into the result, so no legacy entry is lost. A `harness` entry goes in `harnesses` and a `plugin` entry in `plugins`; an entry's name is read from its manifest (for a remote source, taken from its path or repository), and its `description` and `version` become the entry's own fields. An entry already listed with the same source is left as it is. Everything is checked before anything is changed, and two cases refuse, leaving every file as it was and exiting non-zero:

- **A conflicting name.** A name already in the index (or in the converted `registry.json`) with a different source, or listed in the other list, refuses.
- **A harness outside `metadata.harnessRoot`.** When the index sets `metadata.harnessRoot`, a `harness` entry whose local path is not under it refuses, because the index would read that path relative to `harnessRoot` and so point at something else. Move the harness under `harnessRoot`, or list it by hand.

The build config is read by `ynd marketplace build` for this release only. See [docs/migration.md](migration.md#for-marketplace-builders-the-build-config-folds-into-the-registry-index).

| Flag | Description |
|------|-------------|
| `-n, --dry-run` | List what would be migrated and folded, and change nothing. |
| `-y, --yes` | Skip the confirmation. Also honoured via `YNH_YES` or `CI`. |
| `-h, --help` | Show help |

This command deletes `.harness.json` and the build config, so it lists what it will touch and asks
first. The prompt refuses on EOF, so a piped or scripted run without `-y`
declines and exits non-zero rather than migrating unattended. See
[Exit codes](#exit-codes).

### validate-output

Validate a captured JSON response on stdin against a published CLI schema. Exits 0 on success, non-zero on validation failure (prints the first divergence to stderr).

```bash
ynh ls --format json | ynd validate-output --schema list
ynh version --format json | ynd validate-output --schema version

# --schema also takes a path, so a project can gate its own contracts
myapp config --json           | ynd validate-output --schema ./schema/config.json
yq -o=json '.' config.yaml    | ynd validate-output --schema ./schema/config.json
```

| Flag | Description |
|------|-------------|
| `--schema <name>` | Required. Schema name (e.g. `list`, `info`, `version`, `installed`, `error`). |
| `-h, --help` | Show help |

Schemas are embedded in the binary — `ynh schema <name>` and `ynh schema --all --format json` are the discovery side. See [Published JSON Schemas](schema-cli.md) for the full contract.

## Common Options

| Flag | Commands | Description |
|------|----------|-------------|
| `-v, --vendor <name(s)>` | compress, inspect, export, preview, diff, marketplace | Vendor to use. Comma-separated for export/diff/marketplace. Single value for preview. |
| `-y, --yes` | compress, inspect, export, marketplace, migrate | Skip confirmation prompts. Also honored via `YNH_YES` or `CI` env vars. |
| `-o, --output <path>` | inspect, export, preview, marketplace | Output directory. Defaults vary by command. |
| `--harness <dir>` | preview, diff, export, validate, lint, fmt | Harness source directory. Alternative to positional arg. Also honored via `YNH_HARNESS` env var. |
| `--clean` | export, marketplace | Remove output directory before writing. Never the filesystem root, your home, the current directory or a git working copy, unless `ynd marketplace build` created that repository itself, in which case it is emptied and its `.git` kept. |
| `--merged` | export | Single output dir with every selected vendor's manifest. |
| `--profile <name>` | preview, diff, export, compose | Profile to apply during assembly. Repeatable: one unqualified value for the root and one `namespace:name` per included harness. Also honored via `YNH_PROFILE` (a single value). |
| `--focus <name>` | preview, diff, export | Focus to apply (resolves its bound profile). `namespace:name` takes a focus of an included harness. Mutually exclusive with `--profile`. Also honored via `YNH_FOCUS`. |
| `--path <subdir>` | export | Subdirectory within source (for monorepos). Must be a relative path with no `..` traversal. |
| `--restore` | compress | Restore a file from its latest backup. |
| `--list-backups` | compress | Show backup history for a file. |
| `--pick <N>` | compress | With `--restore`, pick a specific backup by number from the list. |

## Exit codes

| Code | Meaning |
|------|---------|
| `0` | The command did what it was asked. A no-op counts: `--dry-run`, or a tree with nothing to migrate, is a success. |
| `1` | A failure, or an operation the operator declined. |
| `2` | A usage error. |

A declined operation exits non-zero. `ynd migrate`, `ynd compress` and
`ynd inspect` ask before they change anything, and a refusal means the work did
not happen, so reporting success would be wrong. Declines print a plain
sentence to stderr (`Aborted. Nothing was migrated.`) without the `Error:`
prefix a failure carries, so the two read differently even though both exit 1.

This matters most when nobody is watching. Confirmation prompts return their
refusing answer on EOF, so a piped or scripted call without `-y` declines by
default. Pass `-y`, or set `YNH_YES` or `CI`, when you mean it to proceed.

A refusal to overwrite an existing artifact is not a decline and not a failure:
`ynd inspect` skips artifacts that already exist and keeps going, so re-running
it over a project that is already partly built still exits 0.

## Examples

```bash
# Bootstrap a new harness and validate it
ynd create harness ops-team
cd ops-team
ynd validate

# Add artifacts, lint, and format
ynd create skill deploy
ynd create agent reviewer
ynd lint
ynd fmt

# Compress verbose instructions before shipping
ynd compress -y AGENTS.md

# Inspect a project to generate skills
cd /path/to/my-app
ynd inspect

# Preview assembled output for a specific vendor
ynd preview ./ops-team -v cursor
ynd preview ./ops-team -v claude -o ./preview-output

# Compare assembled output across vendors
ynd diff ./ops-team claude cursor

# Export a harness as vendor-native plugins
ynd export ./ops-team -v claude,cursor

# Build a marketplace from multiple harnesses
ynd marketplace build marketplace.json -o ./dist --clean
```
