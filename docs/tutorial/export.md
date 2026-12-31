# Export

Produce vendor-native distributable plugins from harnesses. The exported output passes strict vendor validation and can be loaded directly by Claude Code, Cursor, or Codex.

## Prerequisites

```bash
# Clean up from any previous run
rm -rf /tmp/ynh-tutorial

mkdir -p /tmp/ynh-tutorial
```

## Create a harness to export

```bash
mkdir -p /tmp/ynh-tutorial/exportable/skills/review
mkdir -p /tmp/ynh-tutorial/exportable/agents

cat > /tmp/ynh-tutorial/exportable/skills/review/SKILL.md << 'EOF'
---
name: review
description: Code review with security and performance focus.
---

Review code for:
1. Security vulnerabilities (OWASP top 10)
2. Performance bottlenecks
3. Error handling gaps
EOF

cat > /tmp/ynh-tutorial/exportable/agents/checker.md << 'EOF'
---
name: checker
description: Automated checks subagent.
---

Run automated checks on the codebase and report results.
EOF

cat > /tmp/ynh-tutorial/exportable/instructions.md << 'EOF'
You are a code quality harness. Focus on correctness and security.
EOF

mkdir -p /tmp/ynh-tutorial/exportable/.agents/harness
cat > /tmp/ynh-tutorial/exportable/.agents/harness/plugin.json << 'EOF'
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "exportable",
  "version": "1.0.0",
  "description": "A harness designed for cross-vendor export",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/eyelock/assistants",
      "path": "skills/pause",
      "pick": ["skills/take-a-moment"]
    }
  ]
}
EOF
```

## Export for all vendors

```bash
ynd export /tmp/ynh-tutorial/exportable -o /tmp/ynh-tutorial/export-output
```

Expected output:
```
Exported for claude → /tmp/ynh-tutorial/export-output/claude (2 skills, 1 agents)
warning: claude: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
Exported for codex → /tmp/ynh-tutorial/export-output/codex (2 skills, 0 agents)
warning: codex: skipping 1 agents (not supported)
warning: codex: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
Exported for copilot → /tmp/ynh-tutorial/export-output/copilot (2 skills, 1 agents)
warning: copilot: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
Exported for cursor → /tmp/ynh-tutorial/export-output/cursor (2 skills, 1 agents)
warning: cursor: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
Exported for opencode → /tmp/ynh-tutorial/export-output/opencode (2 skills, 1 agents)
```

## Verify Claude export

```bash
ls -Ra /tmp/ynh-tutorial/export-output/claude/
```

Expected:
```
.claude-plugin/               # plugin manifest directory
  plugin.json                 # generated from .agents/harness/plugin.json
agents/
  checker.md                  # local agent
skills/
  review/SKILL.md             # local skill
  take-a-moment/SKILL.md      # picked from remote include
```

Key points:
- No `AGENTS.md` or `CLAUDE.md`: a Claude Code plugin cannot carry instructions (checked live on Claude Code 2.1.318), so the export leaves them out and warns. Under `ynh run` the instructions do reach Claude Code, and a `CLAUDE.md` in the project you install the plugin into is read as usual
- No `.claude/` wrapper — artifacts are at the plugin root
- Remote includes are resolved and flattened

### Validate the Claude export

```bash
claude plugin validate /tmp/ynh-tutorial/export-output/claude
# Expected: validation passes
```

## Verify Cursor export

```bash
ls -Ra /tmp/ynh-tutorial/export-output/cursor/
```

Expected (note: `.cursor-plugin` is hidden — `ls -Ra` shows it):
```
.cursor-plugin/
  plugin.json

agents/
  checker.md

skills/
  review/SKILL.md
  take-a-moment/SKILL.md
```

Cursor gets no instructions file: a Cursor plugin cannot carry instructions, so the export writes neither `.cursorrules` nor `AGENTS.md` and prints a warning. Without `-a`, you'd only see `agents/` and `skills/`.

## Verify Codex export

```bash
ls -Ra /tmp/ynh-tutorial/export-output/codex/
```

Expected:
```
.codex-plugin/
  plugin.json
skills/
  review/SKILL.md
  take-a-moment/SKILL.md
```

Key points:
- `.codex-plugin/plugin.json` — plugin manifest with path pointers for skills, hooks and MCP
- Skills go to `skills/` at the plugin root (same as Claude and Cursor)
- Agents, rules, and commands are **excluded** (Codex doesn't support them in plugins)
- No `AGENTS.md`: a Codex plugin cannot carry instructions (checked live on codex-cli 0.166.0), so the export leaves it out and warns. Under `ynh run` the instructions do reach Codex

## Export for specific vendors

```bash
ynd export /tmp/ynh-tutorial/exportable -o /tmp/ynh-tutorial/export-claude -v claude
ls /tmp/ynh-tutorial/export-claude/
# Expected: only claude/ directory
```

## Export in merged mode

Merged mode produces one directory with every selected vendor's manifest, useful for CI pipelines and marketplace-ready plugins. Without `-v` that is every registered vendor, Codex included; this example selects Claude and Cursor:

```bash
ynd export /tmp/ynh-tutorial/exportable -o /tmp/ynh-tutorial/export-merged --merged -v claude,cursor
ls -Ra /tmp/ynh-tutorial/export-merged/
```

Expected (note: hidden directories and files shown with `-a`):
```
.claude-plugin/
  plugin.json

.cursor-plugin/
  plugin.json

agents/
  checker.md

skills/
  review/SKILL.md
  take-a-moment/SKILL.md
```

One physical directory with both vendor manifests — serves Claude and Cursor from the same files. Neither Claude Code nor Cursor can carry instructions, so no `AGENTS.md` or `.cursorrules` is written and the export warns for each.

Select Codex as well and the shared `agents/` stays for Claude, but Codex's manifest points at `skills/`, hooks and MCP, and Codex cannot carry instructions either. The export says so, in the same words as the per-vendor exports above:

```bash
ynd export /tmp/ynh-tutorial/exportable -o /tmp/ynh-tutorial/export-merged-codex --merged -v claude,codex
```

Expected:
```
Exported for merged → /tmp/ynh-tutorial/export-merged-codex (2 skills, 1 agents)
warning: claude: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
warning: codex: skipping 1 agents (not supported)
warning: codex: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
```

## Export as an Agent Plugin

[Agent Plugins](https://agent-plugins.org) is the open package format that Codex, Copilot, VS Code and Cursor load directly: a root `plugin.json`, skills under `skills/`, MCP servers in `mcp.json`. Everything else is client-specific and travels in a namespace the client has published. `--format agent-plugin` writes one such package, and `-v` picks which clients' own files join it:

```bash
ynd export /tmp/ynh-tutorial/exportable -o /tmp/ynh-tutorial/agent-plugin --format agent-plugin
```

Expected output:
```
Exported Agent Plugin → /tmp/ynh-tutorial/agent-plugin (2 skills, 2 agents)
warning: claude: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
warning: codex: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
warning: copilot: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
warning: cursor: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
```

```bash
find /tmp/ynh-tutorial/agent-plugin -type f | LC_ALL=C sort
```

Expected (`LC_ALL=C` pins the order, which otherwise depends on the locale):
```
/tmp/ynh-tutorial/agent-plugin/.claude-plugin/plugin.json
/tmp/ynh-tutorial/agent-plugin/AGENTS.md
/tmp/ynh-tutorial/agent-plugin/agents/checker.md
/tmp/ynh-tutorial/agent-plugin/com.github.copilot/agents/checker.md
/tmp/ynh-tutorial/agent-plugin/plugin.json
/tmp/ynh-tutorial/agent-plugin/skills/review/SKILL.md
/tmp/ynh-tutorial/agent-plugin/skills/take-a-moment/SKILL.md
```

Three layers in one directory. `plugin.json` and `skills/` are the portable core every client reads. `com.github.copilot/agents/` is Copilot's namespace, which other clients ignore. `.claude-plugin/plugin.json` and `agents/` are there because Claude Code has not adopted the format and still reads its own layout; the spec calls this a compatibility package.

```bash
cat /tmp/ynh-tutorial/agent-plugin/plugin.json
```

Expected:
```json
{
  "$schema": "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
  "name": "exportable",
  "version": "1.0.0",
  "description": "A harness designed for cross-vendor export"
}
```

The package was checked against the specification as it was written; the same check is available on demand:

```bash
ynd validate /tmp/ynh-tutorial/agent-plugin
# Expected: /tmp/ynh-tutorial/agent-plugin: valid (Agent Plugin 1.0.0)
```

Select only Cursor, which has published no namespace, and the agent has nowhere to go. The export says so rather than dropping it quietly:

```bash
ynd export /tmp/ynh-tutorial/exportable -o /tmp/ynh-tutorial/agent-plugin-cursor --format agent-plugin -v cursor
```

Expected output:
```
Exported Agent Plugin → /tmp/ynh-tutorial/agent-plugin-cursor (2 skills, 0 agents)
warning: cursor: plugins cannot carry instructions, so the harness's are not delivered to it
  Fix: use `ynh run`, or put the instructions in the project's own instructions file
warning: 1 agents not portable: no selected vendor (cursor) carries them in an Agent Plugin
```

### Install the package back

The package is also a harness source. `ynh install` reads it as an Agent
Plugin, derives the harness in memory, and never writes into the directory:

```bash
ynh install /tmp/ynh-tutorial/agent-plugin
```

Expected:
```
Fetching 1 include(s) and 0 delegate(s)...
  Local  com.github.copilot
Installed harness "exportable"
  Location: /tmp/ynh-tutorial/agent-plugin
  Launcher: /Users/<you>/.ynh/bin/exportable
```

The Copilot namespace directory became a local include, which is how its
agent reaches the assembled harness with source attribution. The install
record says what the source was:

```bash
ynh installed local/exportable
# Expected: a record with "source_type": "local" and "format": "agent-plugin"
ls -a /tmp/ynh-tutorial/agent-plugin
# Expected: no .agents or .ynh-plugin directory; the package is as exported
ynh uninstall local/exportable
# Expected: Uninstalled harness "exportable", then "Source tree left in place: /tmp/ynh-tutorial/agent-plugin"
```

### Validate and install a package you did not write

The same loader handles a package from anyone. The specification project
publishes a reference package; validate it and install it exactly as above. The
example now targets Agent Plugins 1.1.0, which ynh does not read, so check out
its last 1.0.0 commit:

```bash
git clone https://github.com/agentplugins/agent-plugins-example /tmp/ynh-tutorial/agent-plugins-example
# the last 1.0.0 commit (a copy of the package without that history skips it)
git -C /tmp/ynh-tutorial/agent-plugins-example checkout -q 5f3f5084a821aefa792e79500dd8f0462ab83473 2>/dev/null || true
ynd validate /tmp/ynh-tutorial/agent-plugins-example
```

Expected (git's own `Cloning into` line, then the validation):
```
Cloning into '/tmp/ynh-tutorial/agent-plugins-example'...
/tmp/ynh-tutorial/agent-plugins-example: valid (Agent Plugin 1.0.0)
```

```bash
ynh install /tmp/ynh-tutorial/agent-plugins-example
```

Expected:
```
Installed harness "agent-plugins-example"
  Location: /tmp/ynh-tutorial/agent-plugins-example
  Launcher: /Users/<you>/.ynh/bin/agent-plugins-example
```

```bash
ynh info local/agent-plugins-example
```

Expected output includes the package's one skill and no includes, since this
package has no vendor namespace directory:
```
Artifacts:
  skills:    migrate-agent-plugin

Includes:
  (none)
```

```bash
ls -a /tmp/ynh-tutorial/agent-plugins-example
# Expected: .git LICENSE README.md plugin.json skills; no .agents or .ynh-plugin
ynh uninstall local/agent-plugins-example
# Expected: Uninstalled harness "agent-plugins-example", then "Source tree left in place: /tmp/ynh-tutorial/agent-plugins-example"
```

### Test with GitHub Copilot

Copilot CLI loads the Agent Plugins format natively. Its `--plugin-dir` flag
mounts a local plugin for one invocation without changing your Copilot
configuration, so this is a safe check that a real client accepts what ynh
wrote:

```bash
copilot --plugin-dir /tmp/ynh-tutorial/agent-plugin plugin list
```

Expected:
```
External Plugins (via --plugin-dir):
  • exportable
```

Copilot found the root `plugin.json`, read it as an Agent Plugins manifest,
and took the package's name from it. The marketplace tutorial goes further and
installs a ynh-built package through Copilot's marketplace flow.

## Export with --clean

```bash
# First export
ynd export /tmp/ynh-tutorial/exportable -o /tmp/ynh-tutorial/clean-test

# Second export adds a new vendor dir from a different run
ynd export /tmp/ynh-tutorial/exportable -o /tmp/ynh-tutorial/clean-test -v claude

# Old codex/, copilot/, cursor/, opencode/ dirs still exist from first run
ls /tmp/ynh-tutorial/clean-test/
# Expected: claude/ codex/ copilot/ cursor/ opencode/

# --clean removes entire output first. It asks before deleting; -y skips the prompt
ynd export /tmp/ynh-tutorial/exportable -o /tmp/ynh-tutorial/clean-test -v claude --clean -y
# Expected: Exported for claude → /tmp/ynh-tutorial/clean-test/claude (2 skills, 1 agents)
ls /tmp/ynh-tutorial/clean-test/
# Expected: claude/ only
```

Without `-y`, `--clean` prompts first (`-y` is also implied by `$YNH_YES` or CI):

```
--clean will permanently delete /tmp/ynh-tutorial/clean-test and its 5 entries.
Delete it? [y/N]
```

Answering anything but `y` leaves the directory alone and exits 1. `--clean` also
refuses outright to delete the filesystem root, `$HOME`, the current directory,
any ancestor of it, or a git working copy — and that refusal ignores `-y`.

## Export from a Git URL

```bash
ynd export github.com/eyelock/assistants --path harnesses/david -o /tmp/ynh-tutorial/remote-export -v claude
```

Expected: `Exported for claude → /tmp/ynh-tutorial/remote-export/claude (12 skills, 0 agents)`

Clones the repo, applies `--path` scoping, exports. Same as exporting a local directory. The skills come from `harnesses/david`'s includes; it has no instructions of its own, so there is no `AGENTS.md`.

## Export with no instructions

```bash
mkdir -p /tmp/ynh-tutorial/no-instructions
mkdir -p /tmp/ynh-tutorial/no-instructions/.agents/harness
cat > /tmp/ynh-tutorial/no-instructions/.agents/harness/plugin.json << 'EOF'
{"$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json", "name": "no-instructions", "version": "0.1.0"}
EOF

ynd export /tmp/ynh-tutorial/no-instructions -o /tmp/ynh-tutorial/no-inst-out -v claude
# Expected: succeeds (no warning)

ls -a /tmp/ynh-tutorial/no-inst-out/claude/
# Expected: .claude-plugin/ only (generated from .agents/harness/plugin.json, no AGENTS.md)
```

## Clean up

Everything above, the two harnesses and every export, is under the tutorial workspace:

```bash
rm -rf /tmp/ynh-tutorial
```

## What you learned

- `ynd export` produces vendor-native distributable plugins
- Each vendor gets its own layout:
  - Claude: `.claude-plugin/plugin.json` + artifacts at root
  - Cursor: `.cursor-plugin/plugin.json` + artifacts (no instructions: a Cursor plugin cannot carry them)
  - Codex: `.codex-plugin/plugin.json` + `skills/` (agents, rules, commands and instructions excluded)
- `--merged` produces a single dir with every selected vendor's manifest (marketplace-ready)
- `--format agent-plugin` produces one portable Agent Plugins package; `-v` picks which clients' namespaces and compatibility files join the portable core, and whatever cannot travel is warned about
- An Agent Plugins package is itself a harness source: `ynh install` derives the harness at load time and never writes into the package, whether ynh wrote the package or someone else did
- Copilot CLI mounts an exported package with `--plugin-dir`, which confirms a real client reads it
- Remote includes are resolved and flattened into the export
- Pick filtering carries through to the export
- `AGENTS.md` is the universal instruction format (read by Cursor and OpenCode from a plugin)
- Claude Code and Copilot plugins cannot carry instructions, so a Claude or Copilot export writes no `AGENTS.md` and warns; the portable package's `AGENTS.md` serves the clients that read it

## Next

[Marketplace](marketplace.md) — generate marketplace indexes for team distribution.
