# ynh

**Your name. Your AI.**

```bash
brew tap eyelock/tap && brew install ynh
ynd create harness david     # your name, your harness
ynh include add ./david github.com/eyelock/ynh --path .agents --pick skills/ynh-guide
ynh install ./david --trust
david
```

That makes a harness of your own, with one skill in it: `ynh-guide`, which teaches you ynh and helps you build the harness up. Ask it something: "use ynh-guide, what can I do with ynh?". When your harness is in a Git repository, install it anywhere:

```bash
ynh install github.com/myorg/david
david
```

`david` is now a command. It knows your skills, your team's rules, your coding standards. It works on Claude today. Switch to Codex with `-v codex`. Same harness, different vendor; Codex does not yet get everything (see [Vendor Feature Parity](vendor-parity.md)).

## What this gives you

**You become a command.** Not "claude with some config files." Not "a dotfile repo." A named identity that carries your entire AI working environment. Your tools, your standards, your style - all behind your name.

```bash
david                              # your configured AI
david "review this PR"             # it knows how you review
david -v codex                     # same harness, different vendor
```

**Compose from anywhere.** Cherry-pick skills from community repos, your team's private config, open-source libraries - and mix them with your own. Like a package manager for AI capabilities, backed by Git.

```json
{
  "name": "david",
  "version": "0.1.0",
  "includes": [
    {"git": "github.com/eyelock/assistants", "path": "skills/dev", "pick": ["skills/dev-project", "skills/dev-quality"]},
    {"git": "github.com/vercel-labs/skills", "pick": ["skills/next-app-router"]},
    {"git": "git@github.com:company/internal-tools.git", "path": "ai-config"}
  ]
}
```

**You say what runs.** A harness can bring hooks, sensors and MCP servers: commands that run on your machine. For an installed harness, ynh shows you every one of them and runs none until you accept it. Change a command, or install a new version, and ynh asks again. A harness you run straight from a folder is treated as yours, and its own commands are not checked; what it brings from other repositories, through includes and native delegates, needs accepting, and a one-shot `ynh run` of a folder needs `--trust`.

```bash
ynh trust show local/david         # read every command it will run
ynh trust accept local/david       # record that you have
ynh trust                          # what you have accepted, and what has changed since
```

Start with the tutorial [Your First Trusted Harness](tutorial/first-trusted-harness.md), then [Why ynh Asks for Trust](why-trust.md).

**Delegate to a whole harness.** Your personal harness can hand a piece of work to a team harness, its delegate. By default (`transport: a2a`) the delegate runs as its own ynh session, with its own vendor, instructions, MCP servers, hooks and workspace folders, and its answer comes back to your session. A `transport: native` delegate is a vendor subagent instead, and carries only part of a harness ([L12](vendor-parity.md#l12-delegates-carry-only-part-of-a-harness)). See [Delegate Sessions](delegate-sessions.md) and [Add a delegate](how-to/add-a-delegate.md).

```json
{
  "name": "david",
  "version": "0.1.0",
  "delegates_to": [{"git": "github.com/myorg/team-dev"}]
}
```

**Discover and share.** Search registries for harnesses by name or keyword, install with a single command. Export your harness as vendor-native plugins or as one portable [Agent Plugins](https://agent-plugins.org) package, install such a package back as a harness, or write vendor marketplace indexes for your team or community.

```bash
ynh search "go development"       # find harnesses across registries
ynh install go-dev                 # install by name
ynd export ./david                 # vendor-native plugins
ynd export ./david --format agent-plugin   # one portable Agent Plugins package
ynd marketplace build              # write vendor marketplace indexes
```

**Git is the package manager.** No lock files. No build steps. Skills from [skills.sh](https://skills.sh), agents from your team repo, rules from a company monorepo - they all work as-is. Standard-format files, versioned with Git tags. Registries are just Git repos with a `.agents/harness/marketplace.json`.

## The 60-second version

```bash
# Install ynh
brew tap eyelock/tap && brew install ynh

# Make a harness of your own, with the skill that teaches you ynh
ynd create harness david     # your name, your harness
ynh include add ./david github.com/eyelock/ynh --path .agents --pick skills/ynh-guide
ynh install ./david --trust
david
```

`--trust` accepts the harness as it is now: here that is one skill and the default vendor, with no hooks or sensors. See [Trust](trust.md).

Inside the session, ask `ynh-guide` to help you create, adopt or fix a harness. Or do it all by hand:

```bash
# Create a harness
mkdir -p david/.agents/harness
echo '{"name":"david","version":"0.1.0","default_vendor":"claude"}' > david/.agents/harness/plugin.json

# Install it
ynh install ./david

# default_vendor is a reviewed setting: accept it once
ynh trust accept local/david

# It's a command now
david
```

This harness sets `default_vendor`, which counts as something to review, so ynh refuses to start it until you accept it once: `ynh trust show local/david`, then `ynh trust accept local/david`. A harness that sets none of `env_passthrough`, `mcp_manual_approval` or `default_vendor` and runs no commands starts an interactive session at once; a one-shot run (`david "review this PR"`) still needs it accepted.

Add skills, agents, rules, and commands to the harness directory. Pull from Git repos. Compose across sources. Switch vendors. Delegate to team harnesses.

## Guides

- **[Harness Engineering](harness-engineering.md)** - Why harness management matters (Fowler, OpenAI, Anthropic)
- **[Getting Started](getting-started.md)** - Install, try ynh with its guide, then create your own
- **[Tutorials](tutorial/README.md)** - Progressive tutorials: build, refine, share & scale
- **[Artifacts Guide](artifacts.md)** - Skills, agents, rules, commands, and project instructions
- **[Agent Skills Standard](skills-standard.md)** - Cross-platform spec, frontmatter fields, catalog budget, discovery paths
- **[Harness Reference](harnesses.md)** - Harness manifest, includes, delegates, profiles
- **[Trust](tutorial/first-trusted-harness.md)** - What a harness will run, accepting it, and when ynh asks again ([why](why-trust.md), [reference](trust.md))
- **[Delegates](delegate-sessions.md)** - Hand work to another harness, as its own session ([how-to](how-to/add-a-delegate.md), [reference](delegates-reference.md))
- **[Model, effort, context and memory](levers.md)** - what each vendor receives for each, where to set it, and which setting wins
- **[Vendor Support](vendors.md)** - Claude Code, Codex, Cursor, Copilot CLI, OpenCode - capabilities and launch strategies
- **[Vendor Feature Parity](vendor-parity.md)** - what each vendor gets from a harness, and whose each gap is
- **[Telemetry Spec (Spec 8)](spec/telemetry.md)** - The normative telemetry contract: what ynh emits, identity, labels, privacy, the spool and relay ([guide](telemetry.md))
- **[Harness Manifest Spec (Spec 1)](spec/harness-manifest.md)** - The normative manifest contract: fields, defaults and refusals ([guide](harnesses.md))
- **[Structured Output Spec (Spec 7)](spec/structured-output.md)** - The normative `--format json` contract: flags, errors, exit codes, schemas, warnings and the capabilities version ([guide](cli-structured.md))
- **[ynd Developer Tools](ynd.md)** - CLI for scaffolding, linting, formatting, compressing, inspecting, exporting, and marketplace building
- **[Marketplace Spec (Spec 9)](spec/marketplace.md)** - The normative registry index and vendor index contract ([guide](marketplace.md))
- **[Marketplace & Distribution](marketplace.md)** - Cross-vendor marketplace systems, distribution formats, and ynh's marketplace builder
- **[Docker](docker.md)** - Run harnesses in containers, build harness appliance images for CI/CD
