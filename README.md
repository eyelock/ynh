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

`david` is now a command. It knows your skills, your team's rules, your coding standards. It works on Claude today. Switch to Codex with `-v codex`: same harness, but Codex does not yet get everything (see [Known gaps](#known-gaps)).

## What this gives you

**You become a command.** Not "claude with some config files." A named identity that carries your entire AI working environment — tools, standards, style — all behind your name.

```bash
david                              # your configured AI
david "review this PR"             # it knows how you review
david -v codex                     # same harness, different vendor
```

**Compose from anywhere.** Cherry-pick skills from community repos, your team's private config, open-source libraries — and mix them with your own. Like a package manager for AI capabilities, backed by Git.

**You say what runs.** A harness can bring hooks, sensors and MCP servers: commands that run on your machine. For an installed harness, ynh shows you every one of them and runs none until you accept it. Change a command, or install a new version, and ynh asks again. A harness you run straight from a folder is treated as yours, and its own commands are not checked; what it brings from other repositories, through includes and native delegates, needs accepting, and a one-shot `ynh run` of a folder needs `--trust`. Start with the tutorial [Your First Trusted Harness](docs/tutorial/first-trusted-harness.md), then [Why ynh Asks for Trust](docs/why-trust.md).

**Delegate to a whole harness.** Your personal harness can hand a piece of work to a team harness, its delegate. By default (`transport: a2a`) the delegate runs as its own ynh session, with its own vendor, instructions, MCP servers, hooks and workspace folders, and its answer comes back to your session. A `transport: native` delegate is a vendor subagent instead, and carries only part of a harness ([L12](docs/vendor-parity.md#l12-delegates-carry-only-part-of-a-harness)). See [Delegate Sessions](docs/delegate-sessions.md).

## Known gaps

Not every vendor gets every feature of a harness yet: some gaps are ynh's to fix, and some are things a vendor cannot do. [Vendor Feature Parity](docs/vendor-parity.md) has the matrix for `ynh run`, `ynh agent run` and `ynd export`, and says for each gap whose it is and the evidence, with its tracking issue where one exists.

On Cursor, `ynh run` starts Cursor in your project and never passes `--trust`, and passes the harness as a plugin from outside the project, writing nothing into it. In an interactive session Cursor asks for Workspace Trust itself, as it does for any project. A one-shot run passes `--force`, which skips that question, so ynh refuses it unless Cursor already trusts the folder, and each [added folder](docs/vendors.md#cursor-workspace-trust): run `agent` there once and accept its prompt. [Vendor Support](docs/vendors.md#vendor-notes) says more.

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

`--trust` accepts the harness as it is now: here that is one skill and the default vendor, with no hooks or sensors. See [Trust](docs/trust.md).

Inside the session, ask `ynh-guide` to help you create, adopt or fix a harness. Or do it all by hand:

```bash
# Create a harness
mkdir -p david/.agents/harness && cat > david/.agents/harness/plugin.json << 'EOF'
{"name":"david","version":"0.1.0","default_vendor":"claude"}
EOF

# Install and run
ynh install ./david
ynh trust accept local/david
david
```

This harness sets `default_vendor`, which counts as something to review, so ynh refuses to start it until you accept it once: `ynh trust show local/david`, then `ynh trust accept local/david`. A harness that sets none of `env_passthrough`, `mcp_manual_approval` or `default_vendor` and runs no commands starts an interactive session at once; a one-shot run (`david "review this PR"`) still needs it accepted.

Add skills, agents, rules, and commands to the harness directory. Pull from Git repos. Compose across sources. Switch vendors. Delegate to team harnesses.

## Why harness management?

> **Agent = Model + Harness.** Weak results are usually harness problems, not model problems.

The term "harness" was formalized by [Martin Fowler](https://martinfowler.com/articles/harness-engineering.html) and adopted by [OpenAI](https://openai.com/index/harness-engineering/) and [Anthropic](https://www.anthropic.com/engineering/harness-design-long-running-apps). A harness is everything in an AI coding agent except the model itself — the skills, rules, context, and constraints that shape its behavior.

ynh manages the **guide layer** of that harness: the proactive steering that happens *before* the agent acts. One harness definition, assembled for Claude, Codex, Cursor, Copilot or OpenCode. Read more in [Harness Engineering](https://eyelock.github.io/ynh/#/harness-engineering).

## What you can do

**Build**: create harnesses with skills, agents, rules, and commands. Pull artifacts from any Git repo with cherry-picking (`pick`). Declare hooks, MCP servers, environment-specific profiles, [focuses](docs/focus.md) (named prompt-and-profile bindings for repeatable runs) and [sensors](docs/sensors.md), the observation surfaces that loop drivers consume between agent turns. Let a harness request sibling [workspace folders](docs/workspace.md) that you grant with an allow-list or `ynh trust accept`.

**Refine** — Scaffold with `ynd create`, lint and validate with `ynd lint`/`ynd validate`, compress prompts with `ynd compress`, preview assembled output with `ynd preview`, diff across vendors with `ynd diff`. Edit focuses, profiles, hooks, MCP servers, includes, and delegates from the CLI with `ynh focus`/`profile`/`hook`/`mcp`/`include`/`delegate` — the same surface a GUI consumer drives.

**Share**: export as vendor-native plugins with `ynd export`, or as one portable [Agent Plugins](https://agent-plugins.org) package with `ynd export --format agent-plugin`. Write team marketplace indexes with `ynd marketplace build`. Publish to registries. Bake harnesses into Docker images for CI/CD.

## Documentation

Full docs at **[eyelock.github.io/ynh](https://eyelock.github.io/ynh)**:

- **[Getting Started](https://eyelock.github.io/ynh/#/getting-started)** — Create and run your first harness
- **[Harness Engineering](https://eyelock.github.io/ynh/#/harness-engineering)** — Why harness management matters
- **[Tutorials](https://eyelock.github.io/ynh/#/tutorial/)** — 28 progressive tutorials from first harness to sensors
- **[Artifacts Guide](https://eyelock.github.io/ynh/#/artifacts)** — Skills, agents, rules, commands
- **[CLI Reference](https://eyelock.github.io/ynh/#/reference)** — Full command reference for ynh and ynd
- **[Agent Skills Standard](https://eyelock.github.io/ynh/#/skills-standard)** — Cross-platform spec, discovery paths, catalog budget
- **[Trust](https://eyelock.github.io/ynh/#/tutorial/first-trusted-harness)** — What a harness will run, accepting it, and when ynh asks again
- **[Delegates](https://eyelock.github.io/ynh/#/delegate-sessions)** — Hand work to another harness, as its own session
- **[Vendor Support](https://eyelock.github.io/ynh/#/vendors)** — Claude, Codex, Cursor, Copilot and OpenCode capabilities

## License

[MIT](LICENSE)
