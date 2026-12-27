# Marketplace & Distribution

ynh can generate vendor-native marketplace indexes from collections of harnesses and plugins. This page covers how each vendor's marketplace system works, the state of cross-vendor distribution, and how ynh bridges the differences.

The contract for these files, what a conforming tool must read, write and refuse, is
the [Marketplace Spec (Spec 9)](spec/marketplace.md).

## ynh's own marketplace

**This repository is itself a plugin marketplace.** Add it in any of the four
vendors and install the skills without ynh on the machine — which matters
because the skills teach ynh, and requiring ynh to get them is a chicken-and-egg
problem for anyone evaluating it.

Two plugins, and neither is a copy of anything:

| Plugin | Directory | Contents |
|---|---|---|
| `ynh-guide` | the repository root | one skill, for people using ynh |
| `ynh-dev` | `.agents/` | `ynh-guide` and 5 contributor skills, 3 agents, 4 rules, 3 commands |

`.agents/` has the plugin layout: `skills/`, `agents/`, `rules/`, `commands/`. The root has
none of those folders, so the `ynh-guide` manifest names its one skill:
`"skills": ["./.agents/skills/ynh-guide"]`. Claude Code, Copilot and Codex all read that
key from `.claude-plugin/plugin.json` and install that skill alone. Without it, the plugin
installs and is empty. The marketplace indexes point at both folders in place:

```
.claude-plugin/plugin.json           ynh-guide      (repo root)
.cursor-plugin/plugin.json           ynh-guide
.agents/.claude-plugin/plugin.json   ynh-dev
.agents/.cursor-plugin/plugin.json   ynh-dev

.claude-plugin/marketplace.json      Claude Code
.cursor-plugin/marketplace.json      Cursor
.agents/plugins/marketplace.json     Codex
.github/plugin/marketplace.json      Copilot
```

### Committed, not generated

`ynd marketplace build` has two inputs. Given a build config (`./marketplace.json`
with typed entries, **read for this release only**: it warns, and `ynd migrate`
folds it into the registry index) it produces a **standalone** marketplace: plugins copied into
`./plugins/<name>/` with a generated README, ready to push as its own repository.
That is the right tool for publishing a marketplace of harnesses you do not own,
and the wrong one here: it would duplicate every skill in the repository into
`plugins/`, and CI would have to build and commit the result on every change.

Given a **registry index** (`.agents/harness/marketplace.json`, which it reads with
no argument), it builds no content. It writes each vendor's index in place at the
repository root, with each entry's source in the form that vendor takes
([ynd marketplace build](ynd.md#marketplace-build)). That is the layout a
repository that is already the plugin needs.

Only the index's `plugins` entries reach a vendor index. Its `harnesses` entries
stay in the registry index for `ynh search` and `ynh install`: a harness is not a
vendor plugin, so it has no place in a Claude, Cursor, Copilot or Codex index,
and a harness whose source is a github repository with a path never makes the
Copilot or Codex build refuse. An index with no plugins is refused by the build,
which writes nothing, so a hand-kept vendor index is never overwritten with an empty one.

ynh's own four indexes are still committed and hand-maintained, and
`make check-marketplace` asserts they still agree with the plugin manifests: they
list their plugins at `"./"` and `"./.agents"`, and ynh has no registry index
listing them (the registry index takes `./path`, github, url and git-subdir
sources, not `"./"`). They could come from the in-place build once ynh has one;
that is not done here.

### Four indexes, three formats

The vendors do not share one file, and two of them do not share a shape:

| | Claude · Copilot | Cursor | Codex |
|---|---|---|---|
| description | top-level `description` | `metadata.description` | — |
| display | `owner` | `owner` | `interface.displayName` |
| plugin source | `"./"` (relative) | `"./"` (relative) | `{"source":"local","path":"./"}` |
| remote source (from the registry index build) | `github`, `url`, `git-subdir` objects; Copilot refuses `git-subdir` | the same objects as Claude | refused: local only |
| per-plugin version | yes | no | no |
| install policy | — | — | `policy.installation` |

Shapes follow `.agents/skills/vendor-adapters/references/` — the hand-tested
per-vendor references, which are the authority when they and this page disagree.

`make check-marketplace` asserts the Cursor and Codex shapes specifically,
because the obvious tidy-up is to collapse all four into one file, and three of
them would then be wrong.

`ynd marketplace build` produces each of these shapes correctly (ynh#301 fixed
that for Cursor), so the committed files and the generator agree. They stay
hand-written because ynh has no registry index to build them from (see
[Committed, not generated](#committed-not-generated)) — not because the
generator gets the shapes wrong.

### Installing it

| Vendor | Install |
|---|---|
| Claude Code | `/plugin marketplace add eyelock/ynh`, then `/plugin install ynh-guide` |
| Cursor | add the marketplace, then `/add-plugin` |
| Codex | add the marketplace repo; both entries carry an `AVAILABLE` install policy |
| Copilot | `copilot plugin install`, `/plugin install`, or `enabledPlugins` in `settings.json` |

### Or with ynh

```bash
# The guide, in a harness of yours
ynh include add <harness> github.com/eyelock/ynh --path .agents --pick skills/ynh-guide

# The contributor harness, ynh-dev
ynh install github.com/eyelock/ynh
ynh trust show github.com/eyelock/ynh/ynh-dev      # read the hooks and sensors it will run
ynh trust accept github.com/eyelock/ynh/ynh-dev    # accept them
ynh-dev
```

`--path .agents` matters: it takes the skill without the repository's own `AGENTS.md`, which is
for contributors. `ynh-dev` runs hooks and sensors, so ynh refuses to start it until you accept it.

Same artifacts, one install, plus profiles and focuses that the native plugin
formats have no equivalent for.

## The Landscape

AI coding assistants are converging on a plugin/marketplace model for distributing skills, agents, and configuration. Four of the five vendors ynh supports have marketplace systems, though they differ significantly in maturity, openness, and format. OpenCode is the exception: it has no plugin manifest and no marketplace format, so ynh generates neither for it (see [OpenCode](#opencode)).

| | Claude Code | Cursor | Codex | Copilot | OpenCode |
|---|---|---|---|---|---|
| **Status** | GA | GA (Feb 2026) | Beta (Mar 2026) | Installs from a local marketplace directory: verified live on Copilot CLI 1.0.105, 2026-11-05 ([L28](vendor-parity.md#l28-copilot-marketplace-index)). GitHub's release status for marketplaces not checked | Not supported |
| **Model** | Open — anyone hosts a marketplace | Curated — official + team | Curated — official catalog | A marketplace you host yourself installs: a `ynd marketplace build` index added with `copilot plugin marketplace add <dir>` ([L28](vendor-parity.md#l28-copilot-marketplace-index)). Whether Copilot has an official or curated catalog is not checked | Not supported |
| **Plugin format** | `.claude-plugin/plugin.json` | `.cursor-plugin/plugin.json` | `.codex-plugin/plugin.json` | `.claude-plugin/plugin.json` (Copilot reads Claude's manifest schema) | None |
| **Marketplace index** | `.claude-plugin/marketplace.json` | `.cursor-plugin/marketplace.json` | `.agents/plugins/marketplace.json` | `.github/plugin/marketplace.json` (installed live, [L28](vendor-parity.md#l28-copilot-marketplace-index)) | None |
| **Install mechanism** | TUI: `/plugin install`. CLI: `--plugin-dir` (direct load) | IDE one-click / CLI | CLI / Plugin Directory | `copilot plugin marketplace add <dir>`, then `copilot plugin install <plugin>@<marketplace>`, with no prompt ([L28](vendor-parity.md#l28-copilot-marketplace-index)). CLI: `--plugin-dir` (direct load, same as Claude) | `opencode --standalone` with `OPENCODE_CONFIG_DIR` (what `ynh run` does); no install step |
| **Private marketplaces** | Yes (any Git repo) | Yes (Teams/Enterprise) | Yes (repo or personal) | A local directory works ([L28](vendor-parity.md#l28-copilot-marketplace-index)); a marketplace hosted in a private repository is not checked | Not supported |
| **Ecosystem size** | Large (40+ marketplaces, 800+ plugins) | Growing (30+ curated plugins) | Growing (official directory coming soon) | Unknown | Not supported |

## Claude Code

Claude Code has the most mature and open marketplace system. Any Git repository containing a `.claude-plugin/marketplace.json` can act as a marketplace.

### Key Concepts

- **Marketplace** — a Git repo with a `.claude-plugin/marketplace.json` index listing available plugins
- **Plugin** — a directory with a `.claude-plugin/plugin.json` manifest, containing skills, agents, rules, commands, hooks, MCP servers, and LSP servers
- **Source** — where the plugin lives: relative path within the marketplace repo, GitHub repo, Git URL, Git subdirectory, or npm package

### marketplace.json Format

Located at `.claude-plugin/marketplace.json` in the repository root:

```json
{
  "name": "my-marketplace",
  "owner": { "name": "My Org", "email": "team@example.com" },
  "metadata": {
    "description": "Optional marketplace description",
    "version": "1.0.0",
    "pluginRoot": "./plugins"
  },
  "plugins": [
    {
      "name": "my-plugin",
      "source": "./plugins/my-plugin",
      "description": "What this plugin does",
      "version": "1.0.0"
    },
    {
      "name": "external-plugin",
      "source": {
        "source": "github",
        "repo": "org/plugin-repo",
        "ref": "v2.0.0"
      }
    }
  ]
}
```

**Required fields:**

| Field | Type | Notes |
|-------|------|-------|
| `name` | string | Marketplace identifier (kebab-case). Users see this when installing: `name@marketplace` |
| `owner.name` | string | Publisher name |
| `plugins` | array | List of available plugins |

**Optional metadata:**

| Field | Type | Notes |
|-------|------|-------|
| `owner.email` | string | Contact email |
| `metadata.description` | string | Marketplace description |
| `metadata.version` | string | Marketplace version |
| `metadata.pluginRoot` | string | Base directory prepended to relative plugin source paths |

**Plugin entry fields:**

| Field | Required | Notes |
|-------|----------|-------|
| `name` | Yes | Plugin identifier (kebab-case) |
| `source` | Yes | String (relative path) or object (see plugin sources below) |
| `description` | No | Plugin description |
| `version` | No | Semver string |
| `author` | No | Object with `name` and optional `email` |
| `category` | No | Plugin category for organization |
| `tags` | No | Array of tags for searchability |
| `keywords` | No | Array of tags for discovery |
| `strict` | No | Whether `plugin.json` is the authority for component definitions (default: `true`) |
| `commands` | No | Custom paths to command files or directories |
| `agents` | No | Custom paths to agent files |
| `hooks` | No | Hooks configuration or path to hooks file |
| `mcpServers` | No | MCP server configurations |

**Plugin source types:**

| Source | Format | Notes |
|--------|--------|-------|
| Relative path | `"./plugins/my-plugin"` | Must start with `./`. Only works with Git-based marketplaces |
| GitHub | `{"source": "github", "repo": "owner/repo"}` | Optional `ref`, `sha` for pinning |
| Git URL | `{"source": "url", "url": "https://..."}` | Any Git host. Optional `ref`, `sha` |
| Git subdirectory | `{"source": "git-subdir", "url": "...", "path": "..."}` | Sparse clone for monorepos. Optional `ref`, `sha` |
| npm | `{"source": "npm", "package": "@scope/pkg"}` | Optional `version`, `registry` |

### CLI vs TUI Commands

Claude Code has two distinct interfaces for working with plugins:

**CLI flags** (used when launching `claude` from the terminal):

```bash
# Load plugins directly from a directory (bypasses marketplace)
claude --plugin-dir ./my-plugin
claude --plugin-dir ./plugin-a --plugin-dir ./plugin-b

# Validate marketplace and plugin structure
claude plugin validate .
```

The `--plugin-dir` flag loads a plugin for the current session only. It does not install from a marketplace — it takes a direct path to a plugin directory. Repeat the flag for multiple plugins.

**TUI slash commands** (used inside an interactive Claude Code session):

```
# Marketplace management
/plugin marketplace add <url-or-repo>
/plugin marketplace list
/plugin marketplace update <name>
/plugin marketplace remove <name>

# Plugin installation
/plugin install <name>@<marketplace>
/plugin disable <name>@<marketplace>
/reload-plugins
```

These are the primary way users discover and install marketplace plugins. The marketplace is cloned, the plugin is copied to `~/.claude/plugins/cache/`, and it persists across sessions.

**Settings-based configuration** (for teams and CI):

Marketplaces can also be configured via `.claude/settings.json` for automatic prompting:

```json
{
  "extraKnownMarketplaces": {
    "company-tools": {
      "source": { "source": "github", "repo": "org/claude-plugins" }
    }
  },
  "enabledPlugins": {
    "formatter@company-tools": true
  }
}
```

For containers and CI, use `CLAUDE_CODE_PLUGIN_SEED_DIR` to pre-populate plugins at image build time without cloning at runtime.

### Enterprise Controls

Administrators can restrict which marketplaces users are allowed to add via the `strictKnownMarketplaces` managed setting. This supports exact matching on GitHub repos, Git URLs, regex patterns on hostnames (`hostPattern`), and filesystem paths (`pathPattern`).

### Official Resources

- **Plugin docs:** [code.claude.com/docs/en/plugins](https://code.claude.com/docs/en/plugins)
- **Plugin reference:** [code.claude.com/docs/en/plugins-reference](https://code.claude.com/docs/en/plugins-reference)
- **Creating marketplaces:** [code.claude.com/docs/en/plugin-marketplaces](https://code.claude.com/docs/en/plugin-marketplaces)
- **Discovering plugins:** [code.claude.com/docs/en/discover-plugins](https://code.claude.com/docs/en/discover-plugins)
- **CLI reference:** [code.claude.com/docs/en/cli-reference](https://code.claude.com/docs/en/cli-reference)
- **Official marketplace:** [github.com/anthropics/claude-plugins-official](https://github.com/anthropics/claude-plugins-official)

### Key Design Points

- **Git-native** — marketplaces are repos, plugins are directories within repos. No central registry with auth gates.
- **Relative source paths** — `source` fields use `./plugins/name` paths that resolve within the Git working tree. This is why Claude Code requires marketplaces to be Git repos (not just directories). URL-based marketplaces must use external source types (GitHub, npm, Git URL) instead.
- **Plugin caching** — installed plugins are copied to `~/.claude/plugins/cache/`, not used in-place. Files outside the plugin directory (e.g. `../shared-utils`) won't be available.
- **Plugin scope** — plugins can be installed at user scope (`~/.claude/plugins/`) or project scope (`.claude/plugins/`).

## Cursor

Cursor launched its plugin marketplace in February 2026 alongside Cursor 2.5. The system bundles five primitives into installable packages: MCP servers, skills, subagents, hooks, and rules.

### Plugin Format

Each plugin has a `.cursor-plugin/` directory containing:
- `plugin.json` — per-plugin manifest (same schema as Claude Code's `plugin.json`)
- Skills, rules, MCP server configs, hooks, subagent definitions

The marketplace index uses `.cursor-plugin/marketplace.json` at the repository root with the same format as Claude Code (name, owner, plugins array).

### Discovery

The primary discovery surface is the Cursor Marketplace (in-IDE and web). Initial launch partners included Amplitude, AWS, Figma, Linear, and Stripe. The catalog has grown to 30+ plugins.

On Teams/Enterprise plans, admins can create private team marketplaces with controlled distribution.

### Format Compatibility

Cursor and Claude Code share nearly identical plugin and marketplace formats:

| Aspect | Claude Code | Cursor |
|--------|------------|--------|
| Plugin manifest dir | `.claude-plugin/` | `.cursor-plugin/` |
| Manifest file | `plugin.json` | `plugin.json` |
| Marketplace index | `.claude-plugin/marketplace.json` | `.cursor-plugin/marketplace.json` |
| Schema | Same | Same |

This is why ynh's merged export mode works: one set of artifacts with both `.claude-plugin/` and `.cursor-plugin/` directories serves both vendors from the same physical plugin directory. Codex's `.codex-plugin/` manifest sits in the same directory too; it points at `skills/`, the hooks file and `.mcp.json`, so the shared agents, rules and commands do not reach Codex, nor does the shared `AGENTS.md`, which no vendor but OpenCode carries.

### Official Resources

- **Plugin docs:** [cursor.com/docs/plugins](https://cursor.com/docs/plugins)
- **Building plugins:** [cursor.com/docs/plugins/building](https://cursor.com/docs/plugins/building)
- **Marketplace:** [cursor.com/marketplace](https://cursor.com/marketplace)
- **Marketplace launch blog:** [cursor.com/blog/marketplace](https://cursor.com/blog/marketplace)

## OpenAI Codex

Codex added marketplace support in early March 2026. The system is the newest of the three and is still evolving.

### Current State

Codex's marketplace is curated rather than open. It supports:
- Plugin discovery from the official catalog
- Install/uninstall via CLI
- Auth checks at install time
- Automatic prompting to install missing plugins

### Limitations for Distribution

Codex has significant differences from Claude Code and Cursor:

- **No self-hosted marketplaces** — the catalog is centrally managed (as of March 2026)
- **Skills, hooks and MCP servers only** — Codex plugins carry skills, hooks and MCP servers, not agents, rules, commands or instructions: there is no loading mechanism for those in a plugin. When it runs a harness under Codex, `ynh` writes a harness's agents as TOML custom agents and registers each one with Codex at launch (see [Vendors: Symlink Installation](vendors.md#symlink-installation-codex-cursor))
- **Limited marketplace.json** — the format exists but the schema is still evolving

ynh includes Codex in marketplace generation. `ynd marketplace build` writes a Codex-specific index at `.agents/plugins/marketplace.json` (source/path pointers and an install policy per plugin) alongside the Claude Code and Cursor indexes. Individual Codex export (`ynd export -v codex`) produces a `.codex-plugin/plugin.json` manifest with a `skills/` directory at the plugin root.

### Official Resources

- **Codex CLI docs:** [developers.openai.com/codex/cli](https://developers.openai.com/codex/cli)
- **CLI reference:** [developers.openai.com/codex/cli/reference](https://developers.openai.com/codex/cli/reference)
- **Changelog:** [developers.openai.com/codex/changelog](https://developers.openai.com/codex/changelog)
- **GitHub:** [github.com/openai/codex](https://github.com/openai/codex)

## GitHub Copilot CLI

Copilot's plugin loader (`--plugin-dir`) reads the same `.claude-plugin/plugin.json` schema Claude Code uses, confirmed by hands-on testing. Copilot CLI 1.0.105 installed a marketplace from `ynd marketplace build` and loaded its plugin live on 2026-11-05. In an interactive session the plugin's MCP tool ran once its call was approved; a one-shot run refuses the call, as no one is there to approve it ([L28](vendor-parity.md#l28-copilot-marketplace-index), [L37](vendor-parity.md#l37-copilot-package-mcp-tools-need-approval)).

### Current State

- Skills, agents and commands export like Claude Code's. Rules are excluded, because they ride in the instructions, which a Copilot plugin cannot carry. Copilot loads a plugin's `commands/*.md` as skills, reached by name, with no `/name` expansion (see [L24](vendor-parity.md#l24-commands-in-a-copilot-package))
- Marketplace index is written to `.github/plugin/marketplace.json`
- **Hooks** are written to `hooks.json` at the plugin root, in Copilot's own format, and fire on Copilot CLI 1.0.105 (in a package that also targets Claude, Copilot loads Claude's `hooks/claude.json` instead); see [Hooks: Copilot](hooks.md#copilot-format-and-trust)

### Official Resources

- **Copilot CLI:** [github.com/features/copilot/cli](https://github.com/features/copilot/cli)

## OpenCode

OpenCode 2 loads a config directory (`OPENCODE_CONFIG_DIR`) and plugins by npm name or local path, but it defines no plugin manifest format and no marketplace, and it does not read Agent Plugins packages. ynh therefore writes no OpenCode manifest or marketplace index (`GeneratePluginManifest` and `GenerateMarketplaceIndex` return nothing). A merged tree therefore carries no OpenCode manifest, only the `.opencode/opencode.json` and `.opencode/plugins/ynh-hooks.ts` files when the harness declares MCP servers or hooks, and nothing loads them as a plugin. Use `ynh install` and `ynh run -v opencode` to deliver a harness to OpenCode.

### Official Resources

- **OpenCode 2:** [opencode.ai/v2/docs](https://opencode.ai/v2/docs)

## ynh and Marketplaces

ynh acts as the translation layer between your harness definition and vendor-native distribution formats. The `ynd marketplace build` command takes a `marketplace.json` config, resolves all harness includes, and produces a Git-ready directory with vendor indexes for Claude Code, Cursor, Codex and Copilot (OpenCode has no marketplace format, so it gets none).

### What ynh Does

1. **Reads** your `marketplace.json` config listing harnesses and plugins
2. **Resolves** all remote includes (Git repos, pick filtering, monorepo subpaths)
3. **Exports** each entry as a merged plugin with `.claude-plugin/` (shared by Claude Code and Copilot), `.cursor-plugin/` and `.codex-plugin/` manifests, printing any export warning to stderr prefixed with the entry's name (`warning: reviewer: ...`)
4. **Generates** vendor-native `marketplace.json` indexes for Claude Code, Cursor, Codex and Copilot
5. **Initializes** the output as a Git repo (required by Claude Code for relative source path resolution)

### marketplace.json (ynh Config)

ynh's `marketplace.json` is a build config — it describes *what* to include in the marketplace. The vendor-native `marketplace.json` files (in `.claude-plugin/` and `.cursor-plugin/`) are generated output.

```json
{
  "name": "my-marketplace",
  "owner": { "name": "My Org" },
  "description": "Skills and harnesses for the team",
  "harnesses": [
    {
      "type": "plugin",
      "source": "./plugins/formatter"
    },
    {
      "type": "harness",
      "source": "./harnesses/reviewer",
      "description": "Override description for the marketplace"
    },
    {
      "type": "harness",
      "source": "github.com/user/repo",
      "path": "harnesses/baz"
    }
  ]
}
```

| Field | Required | Notes |
|-------|----------|-------|
| `name` | Yes | Marketplace name |
| `owner.name` | Yes | Publisher name |
| `owner.email` | No | Contact email |
| `description` | No | Marketplace description |
| `harnesses[].type` | Yes | `"harness"` or `"plugin"` |
| `harnesses[].source` | Yes | Local path or remote Git source (see below) |
| `harnesses[].description` | No | Overrides plugin.json description |
| `harnesses[].version` | No | Overrides plugin.json version |
| `harnesses[].path` | No | Monorepo subdirectory within a remote repo |

**Source formats:**

| Format | Example | Notes |
|--------|---------|-------|
| Relative path | `"./plugins/my-plugin"` | Resolved relative to marketplace.json |
| Absolute path | `"/home/ci/harnesses/reviewer"` | Used as-is |
| GitHub shorthand | `"github.com/org/repo"` | Cloned and cached; same shorthand as harness `git:` includes |
| HTTPS URL | `"https://github.com/org/repo.git"` | Any Git host |
| SSH URL | `"git@github.com:org/repo.git"` | Any Git host |

> **Note:** The `github.com/org/repo` shorthand works in both harness `git:` includes and `harnesses[].source`. However, the vendor-native `marketplace.json` format (inside `.claude-plugin/` or `.cursor-plugin/`) uses a different object syntax for remote plugins — that format is output generated by ynh, not authored directly.

### Entry Types

- **`plugin`**: a self-contained plugin directory, either a Claude Code plugin (`.claude-plugin/plugin.json`) or an [Agent Plugins](https://agent-plugins.org) package (root `plugin.json` with the spec's `$schema`). Copied as-is with missing vendor manifests generated. An Agent Plugins package gets only Claude Code's compatibility manifest: the clients that load the format detect it from the root manifest, and a second manifest of their own would make the package ambiguous.
- **`harness`**: a ynh harness (has `.agents/harness/plugin.json` with includes), or an Agent Plugins package ynh [derives a harness from](harnesses.md#installing-an-agent-plugin). Fully exported: remote includes resolved, pick filtering applied, delegates generated, every vendor's manifest written.

### Output Structure

```
dist/
├── plugins/
│   ├── formatter/
│   │   ├── .claude-plugin/plugin.json
│   │   ├── .cursor-plugin/plugin.json
│   │   └── skills/auto-format/SKILL.md
│   └── reviewer/
│       ├── .claude-plugin/plugin.json
│       ├── .cursor-plugin/plugin.json
│       └── skills/...
├── .claude-plugin/marketplace.json    # Claude Code index
├── .cursor-plugin/marketplace.json    # Cursor index
├── .git/                              # auto-initialized
└── README.md                          # auto-generated
```

### Agent Plugins Output

`--format agent-plugin` builds each `harness` entry as one portable
[Agent Plugins](https://agent-plugins.org) package instead of a merged
vendor tree, the same package `ynd export --format agent-plugin` writes.
Every selected vendor's index is still written, because every vendor's
marketplace points at plugin directories and the ones that load the format
(Codex, Copilot, VS Code, Cursor) detect it from the root manifest. Claude
Code, which does not, finds its compatibility manifest inside the package.
A harness name outside the spec's rule is normalised, and the directory and
every index use the normalised name.

```
dist/
├── plugins/
│   └── reviewer/
│       ├── plugin.json                  # portable manifest
│       ├── skills/...                   # portable
│       ├── mcp.json                     # portable, when the harness declares servers
│       ├── com.github.copilot/{agents,commands}/   # Copilot's namespace; commands/ not loaded live
│       ├── .claude-plugin/plugin.json   # Claude Code compatibility
│       ├── agents/  AGENTS.md
│       └── ...
├── .agents/plugins/marketplace.json     # Codex index
├── .claude-plugin/marketplace.json      # Claude Code index
├── .cursor-plugin/marketplace.json      # Cursor index
└── .github/plugin/marketplace.json      # Copilot index
```

### CLI Usage

```bash
# Build from marketplace.json in current directory
ynd marketplace build

# Custom config, output, and vendor targeting
ynd marketplace build config/marketplace.json -o ./dist -v claude,cursor

# Each harness entry as a portable Agent Plugins package
ynd marketplace build --format agent-plugin

# Clean rebuild
ynd marketplace build --clean

# Validate a marketplace.json config
ynd validate marketplace.json
```

Three files are called `marketplace.json`, and `ynd validate <file>` tells them
apart before it lints one:

| Shape | Where it lives | Validated as |
|---|---|---|
| Registry index (what `ynh` reads) | `.agents/harness/` | `marketplace.schema.json` |
| Vendor index (what `ynd marketplace build` writes) | `.claude-plugin/`, `.cursor-plugin/`, `.github/plugin/` or `.agents/plugins/` | a name and plugins, each with a name and a source; under `.github/plugin/`, a `git-subdir`, `npm`, `archive` or `command` source is refused |
| Build config (what `ynd marketplace build` reads) | anywhere else, and it lists `harnesses` | the build config's own checks |

A file that is none of the three is refused, not linted as one of them.

### Distribution

Once built, push the output directory to a Git repository. Users can then:

**Claude Code:**
```bash
/plugin marketplace add github.com/org/my-marketplace
/plugin install formatter@my-marketplace
```

**Cursor:**
Add the marketplace URL in Cursor's plugin settings, then install from the IDE marketplace browser.

### Pinning: refs and SHAs

ynh follows the Claude Code marketplace model: identity is a **git ref**, optionally anchored to a **commit SHA**. There is no semver-style version resolver. The `ref` field is the user's stated tracking intent; the `sha` field, when present, is an integrity pin layered on top.

Three legitimate combinations on a registry or marketplace entry:

| `ref` | `sha` | What you get |
|---|---|---|
| `"v1.0"` | _empty_ | Tracks the `v1.0` tag. If upstream rewrites the tag, you silently move with it. |
| `"v1.0"` | `"abc123…"` | Fetches `v1.0`, then verifies the fetched commit equals `abc123…`. Aborts on mismatch. Recommended for published releases. |
| `"abc123…"` | _empty_ | Fetches the commit directly. Immutable; will never drift. |

**`ref` is primary. `sha` is opt-in.** A user who installs `example-tools --ref v1.0` is saying "give me 1.0, including future patches of 1.0." Auto-converting that to a SHA pin downstream means they'll never receive those patches even though their original install would. The "safe" default ends up subtly wrong: defaulting to the SHA throws away the user's symbolic tracking intent.

> **Note:** The `harnesses[].version` field in ynh's `marketplace.json` is a cosmetic display label, not a resolution input. Tracking "version 1.0" is done by setting `"ref": "v1.0"`, not by the `version` field. Downstream consumers should not rely on `version` for pinning decisions.

### After install: what the harness records

After install, a harness's `installed.json` records:

| Field | Meaning |
|---|---|
| `source` | Where the harness came from (git URL or local path) |
| `ref` | What the user asked to track: a tag, a branch, or a SHA |
| `sha` | The commit that was actually fetched at install time |

`ref` and `sha` are independent. `ref` reflects *intent*; `sha` reflects *what we got*. They can disagree — installing `--ref main` today gives you `sha = abc123…`; tomorrow `main` will be a different SHA. `ynh ls` exposes both.

### Guidance for tools that compose ynh harnesses

Delegate-management UIs, dashboards, and CI integrations that pre-fill harness references should follow the same model:

| Pre-filled value | Semantic | Drift behaviour |
|---|---|---|
| `installed.json` `ref` (e.g. `"v1.0"`) | "Track what `v1.0` means" | Floats forward when upstream moves the tag |
| `installed.json` `ref` (e.g. `"main"`) | "Track the branch" | Floats freely with every push |
| `installed.json` `sha` | "Exact bytes, never drift" | Frozen forever |

Recommended UX:

1. Pre-fill the ref field from `installed.json` `ref`.
2. Show the resolved SHA as additional information so the user knows what bytes the ref currently points at.
3. Offer a checkbox like **"Pin to exact commit (integrity check)"**. When ticked, substitute the SHA as the ref — ynh's resolver supports SHA-as-ref directly.

Edge cases:

- **`ref` is empty**: the harness was installed without an explicit ref (tracking HEAD). Pre-fill empty; surface this clearly so the user knows they're floating.
- **`ref` is a SHA**: the user already chose immutable pinning. Pre-fill the SHA; no further opt-in needed.

If your tool genuinely needs hermetic builds (CI pipelines, reproducible deployments), surface SHA pinning prominently and make it explicit — but as a deliberate choice, not a hidden default.

For the architectural rationale and contributor-facing rules, see [`.github/CONTRIBUTING.md` § Versioning & Identifiers](https://github.com/eyelock/ynh/blob/main/.github/CONTRIBUTING.md#versioning--identifiers).

### Design Decisions

**Why one marketplace.json per vendor?** Vendor formats reject unknown fields. Claude Code requires `.claude-plugin/marketplace.json`, Cursor `.cursor-plugin/marketplace.json` and Copilot `.github/plugin/marketplace.json`. ynh generates each from the same source config, producing one physical plugin directory that serves every vendor.

**Why does Codex get its own index format?** Codex's marketplace schema uses `source`/`policy` objects rather than the Claude/Cursor plugin-directory convention, so it can't share the Claude and Cursor index shape. `ynd marketplace build` generates its index at `.agents/plugins/marketplace.json` alongside the other vendors' ones, using Codex's native format. A Codex plugin carries skills, hooks and MCP servers but no agents, rules, commands or instructions, so a plugin in a Codex-consumed marketplace delivers only those regardless of what the harness defines for the other vendors.

**Why auto-init Git?** Claude Code's plugin loader resolves relative `source` paths (e.g., `./plugins/formatter`) within the Git working tree. A marketplace directory that isn't a Git repo causes path resolution failures at install time.

## Cross-Vendor Compatibility

What an export or a marketplace build carries to each vendor, and whose each gap is, is in the `ynd export` matrix of [Vendor Feature Parity](vendor-parity.md#ynd-export). The file each part becomes is in [Export Output by Vendor](vendors.md#export-output-by-vendor).

## References

- Agent Skills spec: [agentskills.io](https://agentskills.io)
- Claude Code plugins: [code.claude.com/docs/en/plugins](https://code.claude.com/docs/en/plugins)
- Claude Code marketplaces: [code.claude.com/docs/en/plugin-marketplaces](https://code.claude.com/docs/en/plugin-marketplaces)
- Cursor marketplace: [cursor.com/marketplace](https://cursor.com/marketplace)
- Cursor plugins: [cursor.com/docs/plugins](https://cursor.com/docs/plugins)
- Codex CLI: [developers.openai.com/codex/cli](https://developers.openai.com/codex/cli)
- ynh marketplace tutorial: [Marketplace](tutorial/marketplace.md)
- ynd marketplace command: [ynd Developer Tools](ynd.md#marketplace-build)
