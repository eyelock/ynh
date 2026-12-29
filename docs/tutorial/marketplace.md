# Marketplace

Write vendor-native marketplace indexes from a registry index. The repository that holds the plugins is then one that Claude Code, Cursor, Codex and Copilot can add as a marketplace.

## Prerequisites

```bash
# Clean up from any previous run
rm -rf /tmp/ynh-tutorial

mkdir -p /tmp/ynh-tutorial
```

## Set up source material

Create a repository holding one plugin:

```bash
mkdir -p /tmp/ynh-tutorial/marketplace-src/plugins/formatter/.claude-plugin
mkdir -p /tmp/ynh-tutorial/marketplace-src/plugins/formatter/skills/auto-format

cat > /tmp/ynh-tutorial/marketplace-src/plugins/formatter/.claude-plugin/plugin.json << 'EOT'
{
  "name": "formatter",
  "version": "1.0.0",
  "description": "Auto-format code on save"
}
EOT

cat > /tmp/ynh-tutorial/marketplace-src/plugins/formatter/skills/auto-format/SKILL.md << 'EOT'
---
name: auto-format
description: Format code using project conventions.
---

When invoked, format the specified files using the project's
configured formatter (prettier, gofmt, black, etc.).
EOT
```

## Create the registry index

The [registry index](../ynd.md#from-the-registry-index), `.agents/harness/marketplace.json`, is what `ynd marketplace build` reads. Its `plugins` entries reach the vendor indexes:

```bash
mkdir -p /tmp/ynh-tutorial/marketplace-src/.agents/harness
cat > /tmp/ynh-tutorial/marketplace-src/.agents/harness/marketplace.json << 'EOT'
{
  "$schema": "https://eyelock.github.io/ynh/schema/marketplace.schema.json",
  "name": "tutorial-marketplace",
  "owner": {"name": "tutorial"},
  "metadata": {"description": "Sample marketplace for the ynh tutorial"},
  "plugins": [
    {
      "name": "formatter",
      "description": "Auto-format code on save",
      "version": "1.0.0",
      "source": "./plugins/formatter"
    }
  ]
}
EOT
```

## Write the vendor indexes

```bash
cd /tmp/ynh-tutorial/marketplace-src
ynd marketplace build
```

Expected output:
```
Wrote 4 vendor index(es) from .agents/harness/marketplace.json under .:
  .claude-plugin/marketplace.json
  .agents/plugins/marketplace.json
  .github/plugin/marketplace.json
  .cursor-plugin/marketplace.json
```

Nothing is copied or exported: the indexes are written in place, pointing at the plugin where it is.

## Verify the output

```bash
find /tmp/ynh-tutorial/marketplace-src -type f | LC_ALL=C sort
```

Expected:
```
/tmp/ynh-tutorial/marketplace-src/.agents/harness/marketplace.json
/tmp/ynh-tutorial/marketplace-src/.agents/plugins/marketplace.json
/tmp/ynh-tutorial/marketplace-src/.claude-plugin/marketplace.json
/tmp/ynh-tutorial/marketplace-src/.cursor-plugin/marketplace.json
/tmp/ynh-tutorial/marketplace-src/.github/plugin/marketplace.json
/tmp/ynh-tutorial/marketplace-src/plugins/formatter/.claude-plugin/plugin.json
/tmp/ynh-tutorial/marketplace-src/plugins/formatter/skills/auto-format/SKILL.md
```

### Claude marketplace.json

```bash
cat /tmp/ynh-tutorial/marketplace-src/.claude-plugin/marketplace.json
```

Expected:
```json
{
  "name": "tutorial-marketplace",
  "owner": {
    "name": "tutorial"
  },
  "description": "Sample marketplace for the ynh tutorial",
  "plugins": [
    {
      "name": "formatter",
      "description": "Auto-format code on save",
      "version": "1.0.0",
      "source": "./plugins/formatter"
    }
  ]
}
```

### Cursor marketplace.json

```bash
cat /tmp/ynh-tutorial/marketplace-src/.cursor-plugin/marketplace.json
```

Expected:
```json
{
  "name": "tutorial-marketplace",
  "owner": {
    "name": "tutorial"
  },
  "metadata": {
    "description": "Sample marketplace for the ynh tutorial"
  },
  "plugins": [
    {
      "name": "formatter",
      "source": "./plugins/formatter",
      "description": "Auto-format code on save"
    }
  ]
}
```

Cursor's format differs from Claude's, and `ynd marketplace build` writes each vendor's own shape. Codex and Copilot differ again; see [Marketplace](../marketplace.md) for the comparison.

## Test with Claude Code

Claude Code requires a local marketplace to be a Git repository:

```bash
cd /tmp/ynh-tutorial/marketplace-src
git init -q
git add -A
git -c user.name=tutorial -c user.email=tutorial@example.com commit -qm "marketplace"
```

Then, in a Claude Code session:

```bash
# Add the marketplace
# /plugin marketplace add /tmp/ynh-tutorial/marketplace-src

# Install the plugin
# /plugin install formatter@tutorial-marketplace

# Reload to activate
# /reload-plugins
```

## Build for specific vendors

`-v` picks vendors, and `-o` writes the indexes somewhere else:

```bash
cd /tmp/ynh-tutorial/marketplace-src
ynd marketplace build -v claude -o /tmp/ynh-tutorial/marketplace-claude
# Only writes .claude-plugin/marketplace.json
```

## An old build config

A `marketplace.json` that lists `harnesses` with typed entries is the old build config. It is refused:

```bash
mkdir -p /tmp/ynh-tutorial/marketplace-old/plugins
cp -r /tmp/ynh-tutorial/marketplace-src/plugins/formatter /tmp/ynh-tutorial/marketplace-old/plugins/
cat > /tmp/ynh-tutorial/marketplace-old/marketplace.json << 'EOT'
{
  "name": "tutorial-marketplace",
  "owner": {"name": "tutorial"},
  "harnesses": [{"type": "plugin", "source": "./plugins/formatter"}]
}
EOT

cd /tmp/ynh-tutorial/marketplace-old
ynd marketplace build
```

Expected output, and exit code 1:
```
Error: marketplace.json: the build config (a marketplace.json that lists "harnesses" with typed entries) is no longer read: run `ynd migrate` to fold it into the registry index (.agents/harness/marketplace.json)
```

`ynd migrate` folds it into the registry index and removes it:

```bash
cd /tmp/ynh-tutorial/marketplace-old
ynd migrate -y .
ynd marketplace build -v claude
```

## Clean up

```bash
rm -rf /tmp/ynh-tutorial
```

## What you learned

- `ynd marketplace build` writes a marketplace index for Claude Code, Cursor, Codex and Copilot from the registry index, and builds no content
- Only `plugins` entries reach a vendor index
- `-v` picks vendors and `-o` moves the output
- An old build config is refused; `ynd migrate` folds it into the registry index

## Next

[Registry & Discovery](registry-and-discovery.md) — search and install harnesses from curated registries.
