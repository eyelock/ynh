# Vendors & Symlinks

Run the same harness with different AI coding assistants. Understand how ynh adapts to each vendor's capabilities.

## Setup

Make sure `ynh` and `ynd` are installed and on your PATH. See the [install instructions](README.md) if you haven't set up yet.

```bash
# Clean up from any previous run
rm -rf /tmp/ynh-tutorial
ynh uninstall local/my-harness 2>/dev/null

mkdir -p /tmp/ynh-tutorial
```

## Create and install a test harness

```bash
mkdir -p /tmp/ynh-tutorial/my-harness/skills/ping

mkdir -p /tmp/ynh-tutorial/my-harness/.agents/harness
cat > /tmp/ynh-tutorial/my-harness/.agents/harness/plugin.json << 'EOF'
{
  "name": "my-harness",
  "version": "0.1.0",
  "description": "Vendor test harness",
  "default_vendor": "claude"
}
EOF

cat > /tmp/ynh-tutorial/my-harness/skills/ping/SKILL.md << 'EOF'
---
name: ping
description: Reply with pong.
---
Reply with "pong" when invoked.
EOF

ynh install /tmp/ynh-tutorial/my-harness
# Expected: Installed harness "my-harness"

# default_vendor is a reviewed setting: accept it once, or every run below is refused
ynh trust accept local/my-harness
```

## List available vendors

```bash
ynh vendors
```

Expected:
```
NAME      DISPLAY NAME        CLI       CONFIG DIR  AVAILABLE
claude    Claude Code         claude    .claude     true
codex     OpenAI Codex        codex     .codex      true
copilot   GitHub Copilot CLI  copilot   .copilot    true
cursor    Cursor              agent     .cursor     true
opencode  OpenCode            opencode  .opencode   true
```

## How vendor resolution works

ynh picks the vendor in this order:
1. CLI flag `-v` (highest priority)
2. The `YNH_VENDOR` environment variable
3. Harness's `default_vendor` in `.agents/harness/plugin.json`
4. Global `~/.ynh/config.json` default (fallback: "claude")

## Switch vendors

Run these from a directory of their own, so that the symlinks you install below stay there:

```bash
mkdir -p /tmp/ynh-tutorial/switch
cd /tmp/ynh-tutorial/switch
```

Codex and Cursor have no plugin loading. `ynh run` writes nothing into your project for either, and `--install` plants symlinks there when you want the harness's files in the project:

```bash
my-harness -v codex --install
my-harness -v cursor --install
```

Then launch:

*This launches:* `codex -c ...`

*This launches:* `agent`
```bash
my-harness -v codex
my-harness -v cursor
```

Both start in this directory. Codex gets the harness through `-c` settings and a session Codex home. Cursor gets the harness only through the files `--install` linked here (skills, in this harness), and ynh prints a line saying the rest does not come with it ([Vendor Notes](../vendors.md#vendor-notes)).

**Note:** Codex and Cursor require their CLIs installed separately. If missing, you'll see: `exec: "codex": executable file not found in $PATH`.

Remove the symlinks either run created, then the directory, so they do not show up in `ynh status` below:

```bash
my-harness -v codex --clean
my-harness -v cursor --clean
cd /
rm -rf /tmp/ynh-tutorial/switch
```

Each `--clean` prints `Cleaned <vendor> symlinks for harness "my-harness" in /tmp/ynh-tutorial/switch`, or `No <vendor> installation found for harness "my-harness" in /tmp/ynh-tutorial/switch` if the symlinks were never installed. `--install` writes them before any vendor CLI starts, so a missing CLI does not stop them being created.

## Symlinks — explicit install and clean

You manage symlinks explicitly, without launching a session:

```bash
# Install symlinks without launching
mkdir -p /tmp/ynh-tutorial/project
cd /tmp/ynh-tutorial/project
my-harness -v cursor --install
```

Expected:
```
Installed 1 symlinks for my-harness (cursor) in /tmp/ynh-tutorial/project:

  .cursor/skills/ping -> /Users/<you>/.ynh/run/.pins/local--my-harness/cursor/.cursor/skills/ping
```

### Verify symlinks

```bash
ls -la .cursor/skills/
```

Symlinks point back to `~/.ynh/run/.pins/local--my-harness/cursor/`, a link that follows the newest snapshot made for Cursor.

### Check installation status

```bash
ynh status
```

Expected:
```
HARNESS     VENDOR  PROJECT                    SYMLINKS
my-harness  cursor  /tmp/ynh-tutorial/project  1
```

### Clean symlinks

```bash
my-harness -v cursor --clean
```

Expected:
```
Cleaned cursor symlinks for harness "my-harness" in /tmp/ynh-tutorial/project
```

Verify:
```bash
ynh status
# Expected: No symlink installations found.
```

## Symlinks — Claude doesn't need them

```bash
my-harness -v claude --install
# Expected: "claude uses native plugin loading - no symlink installation needed."

my-harness -v claude --clean
# Expected: "claude uses native plugin loading - no symlinks to clean."
```

## Prune orphaned installations

If a project directory is deleted while symlinks are still registered, `ynh prune` cleans up the stale entries. It also removes stale launcher scripts from `~/.ynh/bin/` and stale run directories and pins from `~/.ynh/run/` when their harness no longer exists.

### Prune orphaned symlinks

Re-create the project and install symlinks:

```bash
mkdir -p /tmp/ynh-tutorial/project
cd /tmp/ynh-tutorial/project
my-harness -v cursor --install
```

Verify it's tracked:

```bash
ynh status
# Expected: shows my-harness / cursor / /tmp/ynh-tutorial/project
```

Simulate an orphan by deleting the project directory:

```bash
rm -rf /tmp/ynh-tutorial/project
```

Prune finds and removes the orphaned entry:

```bash
ynh prune
```

Expected:
```
Removed orphaned installation: my-harness (cursor) in /tmp/ynh-tutorial/project
```

Verify the orphan was removed:

```bash
ynh status
# Expected: no cursor installation for my-harness in /tmp/ynh-tutorial/project
```

### Prune stale launchers

Simulate a stale launcher by removing the install record but leaving its launcher script:

```bash
rm ~/.ynh/installed/local--my-harness.json
ls ~/.ynh/bin/my-harness
# Expected: file exists (stale launcher)
```

Prune detects and removes the stale launcher:

```bash
ynh prune
```

Expected:
```
Removed stale launcher: /Users/<you>/.ynh/bin/my-harness
Removed stale run dir: /Users/<you>/.ynh/run/local--my-harness
Removed stale run dir: /Users/<you>/.ynh/run/my-harness
Removed stale run pins: /Users/<you>/.ynh/run/.pins/local--my-harness
```

The assembled run directories under `~/.ynh/run/` belong to the harness too, so
prune clears them along with the launcher, and the pins the project symlinks went through.

Verify the launcher was removed:

```bash
ls ~/.ynh/bin/my-harness 2>/dev/null
# Expected: no such file
```

Verify ynh and ynd binaries are untouched:

```bash
ls ~/.ynh/bin/ynh ~/.ynh/bin/ynd
# Expected: both still exist
```

## Clean up

The prune above already removed everything `local/my-harness` left in `~/.ynh`: its install record, launcher, run directories and pins. There is nothing left to uninstall:

```bash
cd /
ynh ls
# Expected: local/my-harness is not listed
rm -rf /tmp/ynh-tutorial
```

## What you learned

- ynh supports five vendors: Claude, Codex, Copilot, Cursor, OpenCode
- Claude uses `--plugin-dir` (no symlinks needed); OpenCode loads a config directory named by `OPENCODE_CONFIG_DIR`, also with no symlinks
- Codex and Cursor have no plugin loading; `ynh run` writes nothing into your project, and `--install` adds symlinks to ynh's staging area
- `--install` and `--clean` manage symlinks explicitly without launching
- `ynh status` shows all symlink installations across projects
- `ynh prune` cleans orphaned symlink entries, stale launcher scripts, stale run directories and stale pins

## Next

[Composition](composition.md) — pull skills from Git repos with pick, path, and ref.
