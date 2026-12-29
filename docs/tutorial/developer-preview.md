# Developer Preview

Use `ynd preview` and `ynd diff` to inspect assembled harness output without installing. These tools let you iterate on harness design and verify vendor-specific behavior before shipping.

## Prerequisites

```bash
# Clean up from any previous run
rm -rf /tmp/ynh-tutorial
```

Create a harness with multiple artifact types, hooks, and MCP servers:

```bash
mkdir -p /tmp/ynh-tutorial/preview-harness/skills/deploy
mkdir -p /tmp/ynh-tutorial/preview-harness/rules

cat > /tmp/ynh-tutorial/preview-harness/skills/deploy/SKILL.md << 'EOF'
---
name: deploy
description: Deploy application to staging or production
---

## Deploy Workflow

1. Run tests
2. Build artifacts
3. Push to registry
4. Deploy to target environment
EOF

cat > /tmp/ynh-tutorial/preview-harness/rules/safety.md << 'EOF'
---
name: safety
description: Production safety rules
---

Never deploy to production without running the test suite first.
Always create a rollback plan before deploying.
EOF

mkdir -p /tmp/ynh-tutorial/preview-harness/.agents/harness
cat > /tmp/ynh-tutorial/preview-harness/.agents/harness/plugin.json << 'EOF'
{
  "name": "preview-demo",
  "version": "0.1.0",
  "default_vendor": "claude",
  "hooks": {
    "before_tool": [
      {
        "matcher": "Bash",
        "command": "/usr/local/bin/check-deploy.sh"
      }
    ],
    "after_tool": [
      {
        "command": "/usr/local/bin/validate-output.sh"
      }
    ]
  },
  "mcp_servers": {
    "sqlite": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-sqlite", "/tmp/status.db"]
    }
  }
}
EOF

cat > /tmp/ynh-tutorial/preview-harness/instructions.md << 'EOF'
You are a DevOps assistant. Use the deployment skill for releases and query the database for status checks.
EOF
```

## Preview a harness for Claude

Preview shows the fully assembled vendor-native output as a tree with file contents:

```bash
ynd preview /tmp/ynh-tutorial/preview-harness -v claude
```

Expected output structure:

```
.claude/
  agents/
  commands/
  hooks/
    hooks.json
  rules/
    safety.md
  skills/
    deploy/
      SKILL.md
  .mcp.json
.claude-plugin/
  plugin.json
CLAUDE.md
```

Key things to verify:
- `CLAUDE.md` contains the harness instructions
- `.claude/skills/deploy/SKILL.md` has the skill content
- `.claude/rules/safety.md` has the rule content
- `.claude/hooks/hooks.json` has hooks in Claude's three-level format
- `.claude/.mcp.json` has the MCP server config

These are session paths: `ynh run` loads `.claude/` as a plugin directory. An export is a plugin in its own right and lays hooks and MCP out differently, in `hooks/claude.json` and `mcp/claude.json` at its root, both named by `.claude-plugin/plugin.json` (see [MCP Servers: Config File Locations](../mcp.md#config-file-locations)).

## Preview the same harness for Cursor

```bash
ynd preview /tmp/ynh-tutorial/preview-harness -v cursor
```

Expected output structure, after a warning on stderr: Cursor matches its tool hooks against its own tool types, so the `Bash` matcher will not match there (see [Hooks: Matchers](../hooks.md#matchers)):

```
warning: hook matcher "Bash" on before_tool is written to Cursor as-is, but Cursor matches tool types such as Shell, Read and Write, so a Claude tool name like Bash will not match
  Fix: use Cursor's tool types in the matcher on before_tool, such as Shell for Bash and Write for Edit
.cursor/
  agents/
  commands/
  rules/
    safety.mdc
  skills/
    deploy/
      SKILL.md
  hooks.json
  mcp.json
.cursor-plugin/
  plugin.json
.cursorrules
```

Note the differences from Claude:
- Instructions go to `.cursorrules` instead of `CLAUDE.md`
- Rules are rendered as `.mdc` files (`.cursor/rules/safety.mdc`) with a single frontmatter block, merged from the rule's own (see below)
- Hooks go to `.cursor/hooks.json` instead of `.claude/hooks/hooks.json`. That is the only project file Cursor reads hooks from; an export writes the plugin's `hooks/cursor.json` instead, named by the plugin manifest (see [Hooks: Config File Locations](../hooks.md#config-file-locations))
- MCP config goes to `.cursor/mcp.json` instead of `.claude/.mcp.json`. That is the only project file Cursor reads MCP servers from; an export writes the plugin's root `mcp.json` instead (see [MCP Servers: Config File Locations](../mcp.md#config-file-locations))
- Artifacts are under `.cursor/` instead of `.claude/`

In the preview output, the `safety.mdc` entry reads:

```
---
description: "Production safety rules"
alwaysApply: true
---

Never deploy to production without running the test suite first.
Always create a rollback plan before deploying.
```

There is one frontmatter block, not Cursor's followed by the rule's. The
rule's `description` replaces the default taken from the file name, and its
`name` is dropped because Cursor does not read it. Cursor reads only
`description`, `globs` and `alwaysApply`; a rule that sets `globs`, or
Claude Code's `paths`, comes out scoped to those files with
`alwaysApply: false`. [Artifacts: Rules](../artifacts.md#rules) has the full
mapping.

## Compare Claude vs Cursor output

```bash
ynd diff /tmp/ynh-tutorial/preview-harness claude cursor
```

Expected output, with the same Cursor matcher warning first:

```
warning: hook matcher "Bash" on before_tool is written to Cursor as-is, but Cursor matches tool types such as Shell, Read and Write, so a Claude tool name like Bash will not match
  Fix: use Cursor's tool types in the matcher on before_tool, such as Shell for Bash and Write for Edit
=== claude vs cursor ===
Only in claude:
  .claude/.mcp.json
  .claude/hooks/hooks.json
Only in cursor:
  .cursor/hooks.json
  .cursor/mcp.json
Different content:
  CLAUDE.md
Same content, vendor-specific rendering:
  .claude/rules/safety.md ↔ .cursor/rules/safety.mdc
Identical:
  .claude-plugin/plugin.json
  .claude/skills/deploy/SKILL.md
```

Read the groups as answers to different questions. **Identical** is the
interesting one: the plugin manifest and the skill are byte-for-byte the same,
so the vendors differ less than the directory names suggest. **Same content,
vendor-specific rendering** pairs files that say the same thing under names each
vendor requires — `safety.md` against `safety.mdc`. The genuine divergence is how
hooks and MCP config are laid out, and the instructions file: Claude's carries
the harness's rule inline, and Cursor keeps the rule in its `.mdc` file only
([Artifacts: Rules](../artifacts.md#rules)).

`ynd diff` normalises each vendor's prefixes before comparing — `.claude/`,
`.claude-plugin/` and `CLAUDE.md` against `.cursor/`, `.cursor-plugin/` and
`.cursorrules` — which is what lets the two file sets intersect at all.
Inside the config directory only artifacts (skills, agents, rules, commands)
are paired. Hook and MCP config is each vendor's own file, so it is always
listed as only in that vendor, never compared against another vendor's.

## Preview a harness with hooks

Write the preview to a directory for closer inspection:

```bash
ynd preview /tmp/ynh-tutorial/preview-harness -v claude -o /tmp/ynh-tutorial/claude-output
```

Inspect the hook config:

```bash
cat /tmp/ynh-tutorial/claude-output/.claude/hooks/hooks.json
```

Expected:

```json
{
  "hooks": {
    "PostToolUse": [
      {
        "hooks": [
          { "type": "command", "command": "/usr/local/bin/validate-output.sh" }
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          { "type": "command", "command": "/usr/local/bin/check-deploy.sh" }
        ]
      }
    ]
  }
}
```

Now compare with Cursor's hook format:

```bash
ynd preview /tmp/ynh-tutorial/preview-harness -v cursor -o /tmp/ynh-tutorial/cursor-output
cat /tmp/ynh-tutorial/cursor-output/.cursor/hooks.json
```

Expected: the same Cursor matcher warning first, on stderr, and the line `ynd preview` prints when it writes to a directory:

```
warning: hook matcher "Bash" on before_tool is written to Cursor as-is, but Cursor matches tool types such as Shell, Read and Write, so a Claude tool name like Bash will not match
  Fix: use Cursor's tool types in the matcher on before_tool, such as Shell for Bash and Write for Edit
Preview written to /tmp/ynh-tutorial/cursor-output
```

Then the hooks file:

```json
{
  "hooks": {
    "postToolUse": [
      { "command": "/usr/local/bin/validate-output.sh" }
    ],
    "preToolUse": [
      { "command": "/usr/local/bin/check-deploy.sh", "matcher": "Bash" }
    ]
  },
  "version": 1
}
```

## Preview a harness with MCP servers

Inspect MCP config for each vendor:

```bash
cat /tmp/ynh-tutorial/claude-output/.claude/.mcp.json
```

Expected:

```json
{
  "mcpServers": {
    "sqlite": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-sqlite", "/tmp/status.db"]
    }
  }
}
```

```bash
cat /tmp/ynh-tutorial/cursor-output/.cursor/mcp.json
```

Expected: same JSON structure as Claude, different file location. The `sqlite` server also has an `env` that names `YNR_RESOURCE_ATTRIBUTES`, ynh's [session resource variable](../telemetry.md#the-session-resource-variable):

```json
"env": {
  "YNR_RESOURCE_ATTRIBUTES": "${env:YNR_RESOURCE_ATTRIBUTES}"
}
```

Preview Codex to see its MCP format:

```bash
ynd preview /tmp/ynh-tutorial/preview-harness -v codex -o /tmp/ynh-tutorial/codex-output
cat /tmp/ynh-tutorial/codex-output/.mcp.json
```

Expected (JSON, same format as Claude, at plugin root):

```json
{
  "mcpServers": {
    "sqlite": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-sqlite", "/tmp/status.db"]
    }
  }
}
```

## Clean up

```bash
rm -rf /tmp/ynh-tutorial
```

## What You Learned

- `ynd preview` assembles a harness for a specific vendor and shows the output without installing
- `ynd preview -o <dir>` writes the output to a directory for closer inspection
- `ynd diff` compares assembled output across two or more vendors
- Each vendor places hooks, MCP config, instructions, and artifacts in different locations and formats
- Preview and diff are the primary tools for iterating on harness design before publishing

## Next

[Structured Output](structured-output.md) — use `--format json` for scripts, CI, and tool integration.
