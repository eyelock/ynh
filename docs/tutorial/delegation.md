<!-- Tutorial. Run from start to end on 2027-01-01 on a build of develop at b3c1afc8, macOS, with Claude Code 2.1.358, in an empty project folder (so the delegate found no main.go to analyze), and with a local stand-in for github.com/eyelock/assistants. -->

# Native Delegation

This tutorial runs a delegate the other way: as the vendor's own subagent, inside the parent's session, with `"transport": "native"`. By default a delegate runs as its own ynh session instead; start with [A First Delegate Session](first-delegate-session.md) for that. A native delegate carries only part of its harness: its instructions everywhere, its MCP servers only on Claude Code, and its hooks and workspace folders nowhere ([limit L12](../vendor-parity.md#l12-delegates-carry-only-part-of-a-harness)).

## Prerequisites

```bash
# Clean up from any previous run
rm -rf /tmp/ynh-tutorial
ynh uninstall local/team-lead 2>/dev/null

mkdir -p /tmp/ynh-tutorial
```

## Create a delegate harness

Delegates must be Git repos (local or remote). Create a specialist harness and turn it into a Git repo:

```bash
mkdir -p /tmp/ynh-tutorial/specialist/skills/analyze

mkdir -p /tmp/ynh-tutorial/specialist/.agents/harness
cat > /tmp/ynh-tutorial/specialist/.agents/harness/plugin.json << 'EOF'
{
  "name": "specialist",
  "version": "0.1.0",
  "description": "Code analysis specialist"
}
EOF

cat > /tmp/ynh-tutorial/specialist/instructions.md << 'EOF'
You are a code analysis specialist. When delegated to, provide
detailed technical analysis. Always cite file paths and line numbers.
EOF

cat > /tmp/ynh-tutorial/specialist/skills/analyze/SKILL.md << 'EOF'
---
name: analyze
description: Deep code analysis with complexity metrics.
---

Analyze the specified code for:
1. Cyclomatic complexity
2. Dependency coupling
3. Test coverage gaps
Provide metrics and actionable recommendations.
EOF

# Make it a Git repo (required for delegation)
git -C /tmp/ynh-tutorial/specialist init
git -C /tmp/ynh-tutorial/specialist add .
git -C /tmp/ynh-tutorial/specialist commit -m "init"
```

## Create a parent harness with delegates

```bash
mkdir -p /tmp/ynh-tutorial/team-lead

mkdir -p /tmp/ynh-tutorial/team-lead/.agents/harness
cat > /tmp/ynh-tutorial/team-lead/.agents/harness/plugin.json << 'EOF'
{
  "name": "team-lead",
  "version": "0.1.0",
  "description": "Team lead harness with specialist delegates",
  "default_vendor": "claude",
  "transport": "native",
  "delegates_to": [
    {"git": "/tmp/ynh-tutorial/specialist"},
    {"git": "github.com/eyelock/assistants", "path": "harnesses/researcher"}
  ]
}
EOF

cat > /tmp/ynh-tutorial/team-lead/instructions.md << 'EOF'
You are a team lead. Delegate specialist tasks to your team members.
Use the specialist delegate for deep code analysis.
EOF
```

## Install and verify

```bash
ynh install /tmp/ynh-tutorial/team-lead
```

Expected install output includes delegate fetching:
```
Fetching 0 include(s) and 2 delegate(s)...
  Fetched /tmp/ynh-tutorial/specialist
  Fetched eyelock/assistants
Installed harness "team-lead"
```

ynh runs nothing of a harness you have not accepted, so accept it:

```bash
ynh trust accept local/team-lead
```

It prints `Accepted local/team-lead`, then names each delegate under `Floating, accepted at what is installed now`, because neither entry pins a `ref`.

```bash
ynh ls
```

This lists every harness installed on your machine, so other rows may appear. Find the `local/team-lead` row: its source is `/tmp/ynh-tutorial/team-lead`, and its `DELEGATES TO` column shows two delegates. The column may be shortened to `… (+2)`, which is the two delegates.

On an otherwise empty install the row reads:
```
ID               KIND   VENDOR  SOURCE                       ARTIFACTS  INCLUDES  DELEGATES TO                                                           LABELS
local/team-lead  local  claude  /tmp/ynh-tutorial/team-lead  0          -         /tmp/ynh-tutorial/specialist, eyelock/assistants/harnesses/researcher  -
```

## Inspect delegate agent files

Delegate repos are fetched at install time and cached locally. Agent files are generated at runtime from the cached repos. Run the harness to trigger assembly:

*This launches:* `claude --plugin-dir ~/.ynh/run/.snapshots/local--team-lead/.../.claude --allowedTools=Read(/~/.ynh/run/.snapshots/local--team-lead/.../**) --append-system-prompt You are a team lead. ... -p list your available agents ...`
```bash
team-lead "list your available agents"
```

Check what was generated:

```bash
ls ~/.ynh/run/local--team-lead/.claude/agents/
```

Expected: `specialist.md` and `researcher.md` — generated agent files with each delegate's instructions, rules, and skill list inlined, for whichever of those the delegate has of its own. Most of the researcher harness's skills come from includes, which a delegate's agent file does not list, so `researcher.md` is short: its frontmatter, the line `You are the **researcher** harness, invoked as a delegate.`, and a list of whatever skills the harness holds itself.

```bash
cat ~/.ynh/run/local--team-lead/.claude/agents/specialist.md
```

Expected: frontmatter with name/description, then an Instructions section and an Available Skills section, pulled from the specialist harness. A Rules section appears too when the delegate has rules; this one has none.

## Test delegation

*This launches:* `claude --plugin-dir ~/.ynh/run/.snapshots/local--team-lead/.../.claude --allowedTools=Read(/~/.ynh/run/.snapshots/local--team-lead/.../**) --append-system-prompt You are a team lead. ... -p delegate to the specialist agent and ask it to analyze this project's main.go ...`
```bash
team-lead "delegate to the specialist agent and ask it to analyze this project's main.go"
```

The specialist's `instructions.md` says to provide detailed technical analysis with file paths. If you see that style of response, delegation is working.

*This launches:* `claude --plugin-dir ~/.ynh/run/.snapshots/local--team-lead/.../.claude --allowedTools=Read(/~/.ynh/run/.snapshots/local--team-lead/.../**) --append-system-prompt You are a team lead. ... -p ask the researcher delegate to review the project structure ...`
```bash
team-lead "ask the researcher delegate to review the project structure"
```

This delegates to the researcher harness — a remote delegate from GitHub (from the assistants monorepo).

## Clean up

```bash
ynh uninstall local/team-lead
rm -rf /tmp/ynh-tutorial
```

## What you learned

- `delegates_to` in .agents/harness/plugin.json references other harnesses; with `"transport": "native"` they run as subagents, and by default (`a2a`) as their own sessions
- Delegates must be Git repos (local or remote)
- ynh generates vendor-native agent files from `native` delegate harnesses at runtime; an `a2a` delegate gets none
- Agent files inline the delegate's own instructions, rules, and skill list, when it has them
- Delegate repos are fetched at install time and cached — `ynh run` works offline
- Use `ynh update` to refresh cached delegate repos (a delegate in the harness's own repo, `"git": "."`, is refreshed on every run)

## Next

[Export](export.md) — produce vendor-native distributable plugins.
