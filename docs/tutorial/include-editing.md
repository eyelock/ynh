# Include Editing

Add, remove, and update includes in an existing harness from the CLI — no manual JSON editing required.

## Prerequisites

```bash
# Clean up from any previous run
rm -rf /tmp/ynh-tutorial-includes
mkdir -p /tmp/ynh-tutorial-includes
```

## Add an include

Start with a bare harness and add a Git include to it:

```bash
mkdir -p /tmp/ynh-tutorial-includes/my-harness

mkdir -p /tmp/ynh-tutorial-includes/my-harness/.agents/harness
cat > /tmp/ynh-tutorial-includes/my-harness/.agents/harness/plugin.json << 'EOF'
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "my-harness",
  "version": "0.1.0",
  "default_vendor": "claude"
}
EOF

ynh include add /tmp/ynh-tutorial-includes/my-harness github.com/anthropics/skills
```

Expected:
```
Added include "github.com/anthropics/skills"
```

The include is written to `.agents/harness/plugin.json` immediately:

```bash
cat /tmp/ynh-tutorial-includes/my-harness/.agents/harness/plugin.json
```

Expected:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "my-harness",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/anthropics/skills"
    }
  ]
}
```

## Add with flags

Add a second include scoped to a subdirectory with specific picks and a pinned ref:

```bash
ynh include add /tmp/ynh-tutorial-includes/my-harness github.com/eyelock/assistants \
  --path skills/dev \
  --pick skills/dev-project,skills/dev-quality \
  --ref main
```

Expected:
```
Added include "github.com/eyelock/assistants" (path: "skills/dev")
```

```bash
cat /tmp/ynh-tutorial-includes/my-harness/.agents/harness/plugin.json
```

Expected:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "my-harness",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/anthropics/skills"
    },
    {
      "git": "github.com/eyelock/assistants",
      "ref": "main",
      "path": "skills/dev",
      "pick": [
        "skills/dev-project",
        "skills/dev-quality"
      ]
    }
  ]
}
```

**Flag reference:**

| Flag | Purpose |
|------|---------|
| `--path <subdir>` | Scope into a subdirectory of the repo |
| `--pick <items>` | Comma-separated artifact paths in `type/name` form: `skills/<name>`, `agents/<name>.md`, `rules/<name>.md`, `commands/<name>.md`, or the name alone of a top-level skill folder in a repository with no `skills/` directory (see [Skills at the top level of a repository](../harnesses.md#skills-at-the-top-level-of-a-repository)). All others excluded. The form is the same whether the repository keeps its artifacts at its root or under `.agents/`. |
| `--ref <ref>` | Pin to a branch, tag, or commit SHA |
| `--hooks` | Let the included harness's [hooks](../hooks.md#hooks-from-included-harnesses) run (off by default) |
| `--as <alias>` | Namespace for the included harness's focuses and profiles (`--profile <alias>:<name>`), instead of its own name |

## Duplicate add → error

Adding the same URL + path combination a second time is an error:

```bash
ynh include add /tmp/ynh-tutorial-includes/my-harness github.com/anthropics/skills 2>&1
```

Expected:
```
Error: include "github.com/anthropics/skills" already present in harness "my-harness".
Use 'ynh include update' to change its options, or pass --replace to overwrite
```

## Replace an existing include

Use `--replace` to overwrite an existing include rather than erroring:

```bash
ynh include add /tmp/ynh-tutorial-includes/my-harness github.com/anthropics/skills \
  --pick skills/frontend-design \
  --replace
```

Expected:
```
Replaced include "github.com/anthropics/skills"
```

```bash
cat /tmp/ynh-tutorial-includes/my-harness/.agents/harness/plugin.json
```

Expected:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "my-harness",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/anthropics/skills",
      "pick": [
        "skills/frontend-design"
      ]
    },
    {
      "git": "github.com/eyelock/assistants",
      "ref": "main",
      "path": "skills/dev",
      "pick": [
        "skills/dev-project",
        "skills/dev-quality"
      ]
    }
  ]
}
```

## Update an include

Change an include's options without removing and re-adding it. Only the flags you supply are updated; others are left unchanged.

Update the ref for the assistants include:

```bash
ynh include update /tmp/ynh-tutorial-includes/my-harness github.com/eyelock/assistants \
  --ref v1.0.0
```

Expected:
```
Updated include "github.com/eyelock/assistants"
```

The path and pick are unchanged:

```bash
cat /tmp/ynh-tutorial-includes/my-harness/.agents/harness/plugin.json
```

Expected:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "my-harness",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/anthropics/skills",
      "pick": [
        "skills/frontend-design"
      ]
    },
    {
      "git": "github.com/eyelock/assistants",
      "ref": "v1.0.0",
      "path": "skills/dev",
      "pick": [
        "skills/dev-project",
        "skills/dev-quality"
      ]
    }
  ]
}
```

## Update a path value

`--path` on `update` changes the path field — it does not control which include is targeted (that's `--from-path`):

```bash
ynh include update /tmp/ynh-tutorial-includes/my-harness github.com/eyelock/assistants \
  --path skills/tech
```

Expected:
```
Updated include "github.com/eyelock/assistants"
```

```bash
cat /tmp/ynh-tutorial-includes/my-harness/.agents/harness/plugin.json
```

Expected:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "my-harness",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/anthropics/skills",
      "pick": [
        "skills/frontend-design"
      ]
    },
    {
      "git": "github.com/eyelock/assistants",
      "ref": "v1.0.0",
      "path": "skills/tech",
      "pick": [
        "skills/dev-project",
        "skills/dev-quality"
      ]
    }
  ]
}
```

## Remove an include

```bash
ynh include remove /tmp/ynh-tutorial-includes/my-harness github.com/anthropics/skills
```

Expected:
```
Removed include "github.com/anthropics/skills"
```

```bash
cat /tmp/ynh-tutorial-includes/my-harness/.agents/harness/plugin.json
```

Expected:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "my-harness",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/eyelock/assistants",
      "ref": "v1.0.0",
      "path": "skills/tech",
      "pick": [
        "skills/dev-project",
        "skills/dev-quality"
      ]
    }
  ]
}
```

## Disambiguating a monorepo

A harness can include the same repo at two different paths. When a URL matches multiple includes, `--path` (for `remove`) or `--from-path` (for `update`) is required to disambiguate.

Set up two includes from the same repo at different paths:

```bash
mkdir -p /tmp/ynh-tutorial-includes/my-harness/.agents/harness
cat > /tmp/ynh-tutorial-includes/my-harness/.agents/harness/plugin.json << 'EOF'
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "my-harness",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/eyelock/assistants",
      "path": "skills/dev"
    },
    {
      "git": "github.com/eyelock/assistants",
      "path": "skills/tech"
    }
  ]
}
EOF
```

Removing without `--path` fails:

```bash
ynh include remove /tmp/ynh-tutorial-includes/my-harness github.com/eyelock/assistants 2>&1
```

Expected:
```
Error: include "github.com/eyelock/assistants" matches multiple entries:
  skills/dev
  skills/tech
Use --path (remove) or --from-path (update) to disambiguate
```

Specify `--path` to target one:

```bash
ynh include remove /tmp/ynh-tutorial-includes/my-harness github.com/eyelock/assistants \
  --path skills/dev
```

Expected:
```
Removed include "github.com/eyelock/assistants" (path: "skills/dev")
```

Similarly for `update`, use `--from-path` to select which include to change:

```bash
ynh include add /tmp/ynh-tutorial-includes/my-harness github.com/eyelock/assistants \
  --path skills/dev
```

Expected:
```
Added include "github.com/eyelock/assistants" (path: "skills/dev")
```

```bash
ynh include update /tmp/ynh-tutorial-includes/my-harness github.com/eyelock/assistants \
  --from-path skills/dev \
  --ref v2.0.0
```

Expected:
```
Updated include "github.com/eyelock/assistants"
```

Only the `skills/dev` include is changed; `skills/tech` is untouched:

```bash
cat /tmp/ynh-tutorial-includes/my-harness/.agents/harness/plugin.json
```

Expected:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "my-harness",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/eyelock/assistants",
      "path": "skills/tech"
    },
    {
      "git": "github.com/eyelock/assistants",
      "ref": "v2.0.0",
      "path": "skills/dev"
    }
  ]
}
```

## Installed harnesses: name-based targeting

For installed harnesses, use the harness id instead of a path. Adding a Git include to one fetches it straight away, so this step reaches the include's host:

```bash
# Install a harness first
mkdir -p /tmp/ynh-tutorial-includes/base
mkdir -p /tmp/ynh-tutorial-includes/base/.agents/harness
cat > /tmp/ynh-tutorial-includes/base/.agents/harness/plugin.json << 'EOF'
{
  "name": "base",
  "version": "0.1.0",
  "default_vendor": "claude"
}
EOF

ynh install /tmp/ynh-tutorial-includes/base

# Now edit it by its canonical id; a bare "base" is rejected
ynh include add local/base github.com/anthropics/skills
```

Expected:
```
Added include "github.com/anthropics/skills"
```

When targeting an installed harness by name, ynh pre-fetches the new include immediately so the harness is ready to run without a separate `ynh update`.

```bash
# Verify via ynh info — note the canonical id (local/<name> for local-path installs)
ynh info local/base
```

A local-path install is a pointer to its source directory (`~/.ynh/installed/local--base.json`), so the edit lands in the source manifest, `/tmp/ynh-tutorial-includes/base/.agents/harness/plugin.json`, which now contains the added include.

`ynh include`'s `<harness>` argument follows the same rule as every other ref-accepting command: a canonical id (`local/<name>` or `<host>/<org>/<repo>/<name>`) for an installed harness, or an explicit filesystem path (`./<dir>`, `/abs/<dir>`) for a directory containing a `.agents/harness/plugin.json`. Bare names are rejected with a hint.

## Path resolution — id vs path

The `<harness>` argument is classified lexically:

- Starts with `./`, `../`, `/`, `~/`, or a Windows drive letter → filesystem path
- Slash-bearing without a path prefix → canonical id (e.g. `local/<name>`, `github.com/<org>/<repo>/<name>`)
- Anything else (bare names, `name@org/repo`) → rejected with a hint

A filesystem path names a directory that contains `.agents/harness/plugin.json`. It can be relative:

```bash
cd /tmp/ynh-tutorial-includes
ynh include add ./my-harness github.com/example-org/tools
```

Expected:
```
Added include "github.com/example-org/tools"
```

An absolute path names the same harness, so it finds the include you just added:

```bash
ynh include remove /tmp/ynh-tutorial-includes/my-harness github.com/example-org/tools
```

Expected:
```
Removed include "github.com/example-org/tools"
```

A canonical id names an installed harness, here the `base` you installed above:

```bash
ynh include remove local/base github.com/anthropics/skills
```

Expected:
```
Removed include "github.com/anthropics/skills"
```

A bare name is rejected:

```bash
ynh include add my-harness github.com/example-org/tools 2>&1
```

Expected:
```
Error: "my-harness" is not a valid harness id. Use a canonical id like 'github.com/<org>/<repo>/<name>' or 'local/<name>', or './<path>' for a local harness directory. Run 'ynh ls' to see installed ids
```

There is no ambiguity to resolve: the leading character of the ref decides the kind. Same rule across `info`, `uninstall`, `run`, `update`, `include`, `delegate`.

## Clean up

```bash
ynh uninstall local/base
rm -rf /tmp/ynh-tutorial-includes
```

## What you learned

- `ynh include add <harness> <url>` — adds a Git include; accepts `--path`, `--pick`, `--ref`, `--replace`
- `ynh include remove <harness> <url>` — removes an include; uses `--path` to disambiguate monorepo entries
- `ynh include update <harness> <url>` — updates specific fields; only supplied flags change; uses `--from-path` to target one of multiple entries from the same URL; `--path` changes the path value
- `<harness>` is a **canonical id** (installed harness) or a **path** (local directory); paths take a `/` or `.` prefix
- Installed harnesses are pre-fetched after `add` or `update` so `ynh run` works immediately — no separate `ynh update` needed
- `--pick` values must use the canonical `type/name` form (`skills/<name>`, `agents/<name>.md`, `rules/<name>.md`, `commands/<name>.md`), or name a top-level folder whose `SKILL.md` is at its root; validated against the fetched repo before the manifest is touched
- If a bare basename or mistyped pick resolves to existing canonical entries, the error leads with a "Did you mean …?" hint (`--pick foo` → `did you mean skills/foo or agents/foo.md?`); otherwise the full available list is shown
- The `type/` prefix disambiguates a skill and a flat artifact that share a basename — both can be picked independently
- Mutations never happen if validation fails — the `.agents/harness/plugin.json` is only written after all checks pass

## Next

[Your First Trusted Harness](first-trusted-harness.md): see ynh refuse a harness until you review and accept what it runs.
