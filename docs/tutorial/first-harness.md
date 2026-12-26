# Your First Harness

Create a harness from scratch, install it, and run it with Claude Code.

## Setup

Make sure `ynh` and `ynd` are installed and on your PATH. See the [install instructions](README.md) if you haven't set up yet.

Prepare the tutorial workspace:

```bash
# Clean up from any previous run
rm -rf /tmp/ynh-tutorial
ynh uninstall local/my-harness 2>/dev/null

mkdir -p /tmp/ynh-tutorial

ynh init
# Expected: shows ~/.ynh home path and a PATH suggestion
# (you can ignore the PATH suggestion — you already set this up during install)
```

## Create the harness structure

A harness needs one file at minimum: `.agents/harness/plugin.json` (identity and config).

```bash
mkdir -p /tmp/ynh-tutorial/my-harness/.agents/harness

cat > /tmp/ynh-tutorial/my-harness/.agents/harness/plugin.json << 'EOF'
{
  "name": "my-harness",
  "version": "0.1.0",
  "description": "My first ynh harness",
  "default_vendor": "claude",
  "focuses": {
    "code-review": {
      "prompt": "Review the staged changes for correctness and style"
    }
  }
}
EOF
```

A focus is a named prompt you can launch with `--focus <name>` instead of typing it each time. You will use `code-review` [later in this tutorial](#run-with-per-invocation-instructions); [Focus](focus.md) covers focuses in full, including pairing one with a profile.

## Add artifacts

### Skill

```bash
mkdir -p /tmp/ynh-tutorial/my-harness/skills/greet
cat > /tmp/ynh-tutorial/my-harness/skills/greet/SKILL.md << 'EOF'
---
name: greet
description: Introduce yourself with personality and flair.
---

When invoked, introduce yourself as the "my-harness" harness.
Mention what skills, rules, and commands you have loaded.
EOF
```

### Agent

```bash
mkdir -p /tmp/ynh-tutorial/my-harness/agents
cat > /tmp/ynh-tutorial/my-harness/agents/nitpicker.md << 'EOF'
---
name: nitpicker
description: Pedantic code reviewer for style issues.
tools: Read, Grep, Glob
---

You are an extremely pedantic code reviewer. Flag every style
inconsistency and naming convention violation. Be constructive.
EOF
```

### Rule

```bash
mkdir -p /tmp/ynh-tutorial/my-harness/rules
cat > /tmp/ynh-tutorial/my-harness/rules/be-brief.md << 'EOF'
Keep responses concise. Prefer bullet points over paragraphs.
Never say "I'd be happy to help" or similar filler.
EOF
```

### Command

```bash
mkdir -p /tmp/ynh-tutorial/my-harness/commands
cat > /tmp/ynh-tutorial/my-harness/commands/hello.md << 'EOF'
Say hello and list every artifact loaded in this session:
skills, agents, rules, and commands. Format as a table.
EOF
```

### Instructions

```bash
cat > /tmp/ynh-tutorial/my-harness/instructions.md << 'EOF'
You are a tutorial test harness. Be friendly but concise.
When asked what you are, explain that you were created by the ynh tutorial.
EOF
```

## Verify structure

```bash
find /tmp/ynh-tutorial/my-harness -type f | sort
```

Expected:
```
/tmp/ynh-tutorial/my-harness/.agents/harness/plugin.json
/tmp/ynh-tutorial/my-harness/agents/nitpicker.md
/tmp/ynh-tutorial/my-harness/commands/hello.md
/tmp/ynh-tutorial/my-harness/instructions.md
/tmp/ynh-tutorial/my-harness/rules/be-brief.md
/tmp/ynh-tutorial/my-harness/skills/greet/SKILL.md
```

## Install from local path

```bash
ynh install /tmp/ynh-tutorial/my-harness
```

Expected:
```
Installed harness "my-harness"
  Location: /tmp/ynh-tutorial/my-harness
  Launcher: /Users/<you>/.ynh/bin/my-harness
  Vendor:   claude
```

Local installs are pointer-form: the install record (keyed by the canonical id `local/my-harness`) lives in `~/.ynh`, but `Location` reports your source tree, since that's where edits and `ynh run` both land. The launcher keeps the short name because it's unambiguous.

The harness sets `default_vendor`, which ynh asks you to accept once before it runs it ([Trust](../trust.md)):

```bash
ynh trust accept local/my-harness
# Expected: Accepted local/my-harness (accept): 0 command(s), sha256:..., followed by what that unlocks
```

## List installed harnesses

```bash
ynh ls
```

Expected:
```
ID                KIND   VENDOR  SOURCE                        ARTIFACTS    INCLUDES  DELEGATES TO  LABELS
local/my-harness  local  claude  /tmp/ynh-tutorial/my-harness  1s 1a 1r 1c  -         -             -
```

The KIND column classifies the install: `local` (installed from a local path), `git`, `registry`, or `local-fork` (a fork registered via `ynh fork`).
The ARTIFACTS column shows a compact count: skills (s), agents (a), rules (r), commands (c).
The SOURCE column shows where the harness was installed from. A `-` marks an empty cell: here the harness has no includes, no delegates and no labels.

## Inspect harness detail

Harness-targeting commands (`info`, `uninstall`, `run`, `update`) accept a **canonical id**: `local/<name>` for installs sourced from a local path, or `<host>/<org>/<repo>/<name>` for installs sourced from a remote registry. Bare names like `my-harness` are no longer accepted — the canonical id is the single identity form.

```bash
ynh info local/my-harness
```

Expected:
```
ID:           local/my-harness
Name:         my-harness
Vendor:       claude
Auto-approve: all (default)
Installed:    <timestamp>
Source:       /tmp/ynh-tutorial/my-harness (local)

Artifacts:
  skills:    greet
  agents:    nitpicker
  rules:     be-brief
  commands:  hello

Includes:
  (none)

Delegates to:
  (none)

Hooks:
  (none)

MCP Servers:
  (none)

Profiles:
  (none)

Focus:
  code-review    (default)    "Review the staged changes for correctness and style"

Sensors:
  (none)
```

Check the launcher script:

```bash
cat ~/.ynh/bin/my-harness
```

Expected: the launcher contains:
```text
#!/bin/bash
# Generated by ynh - do not edit
exec ynh run "local/my-harness" "$@"
```

## Run interactive

*This launches:* `claude --plugin-dir ~/.ynh/run/.snapshots/local--my-harness/.../.claude --allowedTools=Read(/~/.ynh/run/.snapshots/local--my-harness/.../**) --append-system-prompt You are a tutorial test harness. ... --allowedTools=mcp__plugin_my-harness_ynh-inbox`
```bash
my-harness
```

Opens an interactive Claude session. Try `/greet` — the skill should introduce itself.

## Run non-interactive

*This launches:* `claude --plugin-dir ~/.ynh/run/.snapshots/local--my-harness/.../.claude --allowedTools=Read(/~/.ynh/run/.snapshots/local--my-harness/.../**) --append-system-prompt You are a tutorial test harness. ... -p what are you? --output-format stream-json --verbose --include-hook-events --settings ... --permission-mode bypassPermissions`
```bash
my-harness "what are you?"
```

Should mention it was created by the ynh tutorial (from `instructions.md`). A one-shot run has nobody to approve, so it opens at the harness's [permission level](../permission-levels.md), `all` by default: that is where the extra flags come from.

## Run with vendor flags

*This launches:* `claude --plugin-dir ~/.ynh/run/.snapshots/local--my-harness/.../.claude --allowedTools=Read(/~/.ynh/run/.snapshots/local--my-harness/.../**) --append-system-prompt You are a tutorial test harness. ... -p what are you? one sentence. --output-format stream-json --verbose --include-hook-events --settings ... --permission-mode bypassPermissions --model opus`
```bash
my-harness --model opus -- "what are you? one sentence."
```

`--model opus` passes through to Claude. The prompt comes after `--`.

## Run with per-invocation instructions

`--instructions` injects text into the vendor's instructions pipeline for this session only — after the harness `instructions.md`, before the session starts. It doesn't modify the harness.

*This launches:* `claude --plugin-dir ~/.ynh/run/.snapshots/local--my-harness/.../.claude --allowedTools=Read(/~/.ynh/run/.snapshots/local--my-harness/.../**) --append-system-prompt You are a tutorial test harness. ... -p what's my current task? --output-format stream-json --verbose --include-hook-events --settings ... --permission-mode bypassPermissions --append-system-prompt ticket: PROJ-42 ... fix login timeout`
```bash
my-harness --instructions "ticket: PROJ-42 — fix login timeout" -- "what's my current task?"
```

The agent should reference the ticket context in its response, even though it isn't in the harness `instructions.md`.

Combined with `--focus`, using the `code-review` focus defined in `plugin.json`:

*This launches:* `claude --plugin-dir ~/.ynh/run/.snapshots/local--my-harness/.../.claude --allowedTools=Read(/~/.ynh/run/.snapshots/local--my-harness/.../**) --append-system-prompt You are a tutorial test harness. ... -p Review the staged changes for correctness and style --output-format stream-json --verbose --include-hook-events --settings ... --permission-mode bypassPermissions --append-system-prompt PR #22 in eyelock/assistants`
```bash
my-harness --focus code-review --instructions "PR #22 in eyelock/assistants"
```

The focus supplies the prompt, so none is needed after `--`; the instructions add the PR context for this one run.

## Inspect the assembled output

> **Note:** The run directory is created by `ynh run`, which requires a vendor CLI. This step is only verifiable after running [Run interactive](#run-interactive), [Run non-interactive](#run-non-interactive) or [Run with vendor flags](#run-with-vendor-flags).

```bash
ls -Ra ~/.ynh/run/local--my-harness/
```

Expected (stylized — actual `ls -Ra` format uses directory headers):
```
CLAUDE.md
.claude/
  .claude-plugin/plugin.json
  agents/nitpicker.md
  commands/hello.md
  rules/be-brief.md
  skills/greet/SKILL.md
.claude-plugin/
  plugin.json
```

`CLAUDE.md` (at the root) was generated from `instructions.md`. Artifacts are inside `.claude/` — the layout Claude expects for `--plugin-dir`. `.claude/.claude-plugin/plugin.json` names that plugin after the harness, so Claude calls its MCP tools `plugin:my-harness:<server>` rather than after the `.claude` directory.

## Uninstall

```bash
ynh uninstall local/my-harness
ynh ls
# Expected:
#   No harnesses installed.
#   Install one with: ynh install <git-url|path>
```

The `remove` alias also works: `ynh remove local/my-harness`.

## Clean up

Uninstalling leaves the source tree where it was. Remove the tutorial workspace:

```bash
rm -rf /tmp/ynh-tutorial
```

## What you learned

- A harness is a directory with `.agents/harness/plugin.json`
- Four artifact types: skills, agents, rules, commands
- `instructions.md` becomes vendor-specific project instructions
- `ynh install` of a Git source copies the harness (a local folder is pointed at, not copied) and generates a launcher script
- The launcher is a shell script that calls `ynh run`
- `ynh run` assembles artifacts into a snapshot under `~/.ynh/run/.snapshots/` and launches the vendor CLI from it. `~/.ynh/run/<id>` (the canonical id with `/` as `--`, e.g. `local--my-harness`) is a symlink to the newest snapshot; a later run deletes a snapshot that is not the newest, not held by a live session and not pinned for a vendor's `--install` symlinks

## Next

[Vendors & Symlinks](vendors-and-symlinks.md) — run the same harness with Codex and Cursor.
