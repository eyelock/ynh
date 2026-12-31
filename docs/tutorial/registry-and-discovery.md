# Registry & Discovery

Search for harnesses from curated registries and install them by name. A registry is just a Git repo with a `.agents/harness/marketplace.json` index.

## Prerequisites

```bash
# Clean up from any previous run
rm -rf /tmp/ynh-tutorial
ynh uninstall github.com/eyelock/assistants/david 2>/dev/null
ynh uninstall github.com/eyelock/assistants/planner 2>/dev/null
ynh uninstall github.com/eyelock/assistants/tester 2>/dev/null
ynh uninstall local/codereview 2>/dev/null
ynh registry remove /tmp/ynh-tutorial/my-registry 2>/dev/null
ynh registry remove /tmp/ynh-tutorial/pinned-registry 2>/dev/null
ynh sources remove codereview 2>/dev/null

mkdir -p /tmp/ynh-tutorial
```

## Create a local registry

A registry is a Git repo containing `.agents/harness/marketplace.json`:

```bash
mkdir -p /tmp/ynh-tutorial/my-registry/.agents/harness
cd /tmp/ynh-tutorial/my-registry

cat > .agents/harness/marketplace.json << 'EOF'
{
  "$schema": "https://eyelock.github.io/ynh/schema/marketplace.schema.json",
  "name": "tutorial-registry",
  "owner": {"name": "tutorial"},
  "metadata": {"description": "Sample registry for the ynh tutorial"},
  "harnesses": [
    {
      "name": "david",
      "description": "Full-stack development harness with Go expertise",
      "version": "0.1.0",
      "keywords": ["go", "development", "full-stack", "testing"],
      "source": {
        "type": "github",
        "repo": "github.com/eyelock/assistants",
        "path": "harnesses/david"
      }
    },
    {
      "name": "planner",
      "description": "Project planning and architecture harness",
      "version": "0.1.0",
      "keywords": ["planning", "architecture", "design"],
      "source": {
        "type": "github",
        "repo": "github.com/eyelock/assistants",
        "path": "harnesses/planner"
      }
    },
    {
      "name": "media-management",
      "description": "Music library processing and Apple Music import",
      "version": "0.1.0",
      "keywords": ["media", "music", "mp3", "apple-music", "ffmpeg"],
      "source": {
        "type": "github",
        "repo": "github.com/eyelock/assistants",
        "path": "plugins/media-management"
      }
    }
  ]
}
EOF

git init && git add . && git commit -m "init registry"
```

> **An older registry with a top-level `registry.json`** is no longer read.
> `ynh registry add` accepts it, but search and install then fail with
> `... uses the legacy registry.json, which ynh no longer reads`. If the
> registry is yours, convert it with `ynd migrate <dir>` and commit the
> result; if it is someone else's, ask its maintainer to.

## Add the registry

```bash
ynh registry add /tmp/ynh-tutorial/my-registry
```

Expected:
```
Added registry: /tmp/ynh-tutorial/my-registry
```

## List registries

```bash
ynh registry list
```

Expected:
```
  /tmp/ynh-tutorial/my-registry
```

## Search

Search matches against name, description, and keywords (case-insensitive):

```bash
ynh search "go"
```

Expected:
```
NAME   DESCRIPTION                                       REPO                                             FROM
david  Full-stack development harness with Go expertise  github.com/eyelock/assistants (harnesses/david)  tutorial-registry (registry)
```

```bash
ynh search "planning"
```

Expected:
```
NAME     DESCRIPTION                                REPO                                               FROM
planner  Project planning and architecture harness  github.com/eyelock/assistants (harnesses/planner)  tutorial-registry (registry)
```

```bash
ynh search "music"
```

Expected:
```
NAME              DESCRIPTION                                      REPO                                                      FROM
media-management  Music library processing and Apple Music import  github.com/eyelock/assistants (plugins/media-management)  tutorial-registry (registry)
```

```bash
ynh search "nonexistent"
# Expected: No results for "nonexistent"
```

Omit the query to list every harness across all registries and sources:

```bash
ynh search
```

```bash
ynh search --format json
```

Expected: all three harnesses from `tutorial-registry` (david, planner, media-management) in the output.

## Install — by exact name

```bash
ynh install david
```

Expected: resolves `david` from the registry to `github.com/eyelock/assistants` with `--path harnesses/david`, then installs normally. The canonical id is derived from the harness's source repo (`github.com/eyelock/assistants/david`), and the install lives at the on-disk equivalent:

```
Installed harness "david"
  Location: /Users/<you>/.ynh/harnesses/github.com--eyelock--assistants--david
  Launcher: /Users/<you>/.ynh/bin/david
  Vendor:   claude
```

Before that summary it prints `Fetching 4 include(s) and 0 delegate(s)...` and a `Fetched` line for each include.

Inspect and uninstall use the canonical id — bare names like `david` are no longer accepted:

```bash
ynh ls --format json | jq -r '.harnesses[].id'
# Expected: github.com/eyelock/assistants/david

ynh info github.com/eyelock/assistants/david --format json | jq -r '.harness.path'
# Expected: contains "github.com--eyelock--assistants--david"
```

The launcher script (`~/.ynh/bin/david`) keeps the short name while it remains unambiguous; if a second `david` is installed from a different source, the short launcher is removed and you invoke the harness via the canonical id with `ynh run`.

## Install — with registry qualifier

If you have multiple registries and names collide at search time, the `name@registry` form picks one:

```bash
ynh install planner@tutorial-registry
```

After install, refer to the harness by its canonical id (`github.com/eyelock/assistants/planner`) for `info`, `uninstall`, etc. The `@` form is only used to disambiguate `install`.

## Pin a registry entry to a ref or SHA

**The model in one line: `ref` is the primary identifier; `sha` is an optional integrity pin.**

ynh follows the Claude Code marketplace model — identity is a git ref, optionally anchored to a commit SHA. There is no separate semver resolver. To track "version 1.0" you set `"ref": "v1.0"`, not a version field.

The entries in [Create a local registry](#create-a-local-registry) track the repo's default branch. An entry's `source` object also supports `ref` (branch, tag, or SHA) and `sha` (commit verification):

```bash
mkdir -p /tmp/ynh-tutorial/pinned-registry/.agents/harness
cd /tmp/ynh-tutorial/pinned-registry

cat > .agents/harness/marketplace.json << 'EOF'
{
  "$schema": "https://eyelock.github.io/ynh/schema/marketplace.schema.json",
  "name": "pinned-registry",
  "owner": {"name": "tutorial"},
  "harnesses": [
    {
      "name": "david-stable",
      "description": "david pinned to the develop branch",
      "source": {
        "type": "github",
        "repo": "github.com/eyelock/assistants",
        "path": "harnesses/david",
        "ref": "develop"
      }
    }
  ]
}
EOF

git init && git add . && git commit -m "init pinned registry"

ynh registry add /tmp/ynh-tutorial/pinned-registry
ynh install david-stable
```

The entry's `ref` controls which branch, tag, or commit gets cloned for the install — independent of the registry's own ref. If `sha` is also set, ynh verifies the fetched commit matches and aborts the install on mismatch:

```json
{
  "name": "david-locked",
  "source": {
    "type": "github",
    "repo": "github.com/eyelock/assistants",
    "path": "harnesses/david",
    "ref": "develop",
    "sha": "0000000000000000000000000000000000000000"
  }
}
```

```
Error: sha mismatch: registry entry declared 0000... but fetched commit is <actual>
```

Use `ref` for human-friendly pins (a release tag, a stable branch); add `sha` when you want belt-and-braces protection against branch tip movement or repo tampering.

Three legitimate combinations:

| `ref` | `sha` | Behaviour |
|---|---|---|
| `"v1.0"` | _empty_ | Tracks the tag. Tag rewrites are silently honoured. |
| `"v1.0"` | `"abc123…"` | Fetches `v1.0`, verifies HEAD matches the SHA. Recommended for published releases. |
| `"abc123…"` (full SHA) | _empty_ | Pins to an exact commit. Never drifts. |

**Tools that compose ynh harnesses (delegate sheets, dashboards, CI integrations) should default to whatever `ref` the user installed with — that's the user's stated tracking intent. Offer SHA-pinning as an opt-in choice, not the default.** See [`docs/marketplace.md` § Pinning: refs and SHAs](../marketplace.md#pinning-refs-and-shas) for the full guidance.

Remove the pinned registry before moving on, so `tutorial-registry` is again the only one configured for the rest of this tutorial:

```bash
ynh registry remove /tmp/ynh-tutorial/pinned-registry
```

Expected:
```
Removed registry: /tmp/ynh-tutorial/pinned-registry
```

## Install — direct URL still works

```bash
ynh install github.com/eyelock/assistants --path harnesses/tester
```

Git URLs (containing `/`) take precedence over registry search.

## Install — partial match suggests results

If the name doesn't match exactly but is similar to registry entries:

```bash
ynh install development
# Expected:
#   Error: "development" not found. Similar results:
#     david - Full-stack development harness with Go expertise (from tutorial-registry)
```

ynh tries an exact name match first. If that fails, it searches descriptions and keywords and shows similar results — but doesn't install automatically. Use the exact registry name:

```bash
ynh install david
```

(The bare-name form is accepted by `install` because it is a registry lookup. Other commands — `info`, `uninstall`, `run`, `update` — require the canonical id.)

## Install — no match error

```bash
ynh install nonexistent-thing
# Expected:
#   Error: "nonexistent-thing" not found in any registry.
#     Did you mean a Git URL? Try: ynh install github.com/user/nonexistent-thing
```

## Update registries

```bash
ynh registry update
```

Expected:
```
  tutorial-registry (up to date, 3 entries)
```

This fetches the latest `.agents/harness/marketplace.json` from each configured registry.

## Remove a registry

```bash
ynh registry remove /tmp/ynh-tutorial/my-registry
ynh registry list
# Expected: no registries
```

## Add a local source

Local sources are directories of harnesses registered in config — no Git or internet required. When a source name matches a harness name, uninstalling the harness also removes the source entry.

```bash
mkdir -p /tmp/ynh-tutorial/sources/codereview/.agents/harness
cat > /tmp/ynh-tutorial/sources/codereview/.agents/harness/plugin.json << 'EOF'
{
  "name": "codereview",
  "version": "0.1.0",
  "description": "Code review harness",
  "default_vendor": "claude"
}
EOF

ynh sources add /tmp/ynh-tutorial/sources --name codereview
```

Expected:
```
Added source "codereview" (/tmp/ynh-tutorial/sources) — 1 harness(es) found
```

## List sources

```bash
ynh sources list
```

Expected:
```
NAME        PATH                       DESCRIPTION  HARNESSES
codereview  /tmp/ynh-tutorial/sources  -            1
```

## Search includes source harnesses

`ynh search` queries both registries and local sources in a single pass:

```bash
ynh search "code review"
```

Expected:
```
NAME        DESCRIPTION          REPO                                  FROM
codereview  Code review harness  /tmp/ynh-tutorial/sources/codereview  codereview (source)
```

## Install from source

Install the harness by name — ynh resolves it from the configured source:

```bash
ynh install codereview
```

Expected:
```
Installed harness "codereview"
  Location: /tmp/ynh-tutorial/sources/codereview
  Launcher: /Users/<you>/.ynh/bin/codereview
  Vendor:   claude
```

A local-source install is a pointer, not a copy: `Location` is the source directory itself, and nothing is written under `~/.ynh/harnesses/`. It gets the canonical id `local/codereview` — the source itself has no remote origin to derive a host-prefixed id from. `ynh ls` shows it with KIND `source`:

```bash
ynh ls
```

The `david`, `planner` and `tester` installs from earlier sections are still listed (KIND `registry` and `git`, with their includes spelled out, which makes the table wide). Trimmed to the header and the new row:

```
ID                                     KIND      VENDOR  SOURCE                                              ARTIFACTS  INCLUDES  ...
local/codereview                       source    claude  /tmp/ynh-tutorial/sources/codereview                0          -         ...
```

## Uninstall removes the source entry

When a harness and its source share the same name, uninstalling the harness cleans up the source entry from config automatically:

```bash
ynh uninstall local/codereview
ynh sources list
```

Expected:
```
Uninstalled harness "codereview"
  Source tree left in place: /tmp/ynh-tutorial/sources/codereview
No sources configured.
Add one with: ynh sources add <path>
```

The `codereview` source entry is removed because its name matched the uninstalled harness.

## Disambiguation rules

ynh resolves the install argument in this order:

| Pattern | Example | Interpretation |
|---|---|---|
| Starts with `.` or `/`, or is an existing relative path | `./my-harness`, `/tmp/foo`, `harnesses/x` (when the folder exists) | Local path |
| Starts with `git@` or `ssh://` | `git@github.com:user/repo.git`, `ssh://github.com/user/repo.git` | Git SSH URL |
| Starts with `https://` | `https://github.com/user/repo` | Git HTTPS URL |
| Starts with `http://`, `git://` or any other scheme | `http://github.com/user/repo` | Refused before anything is fetched |
| Contains `@` | `david@my-registry` | Registry qualified name |
| Contains `/` with a host (first segment has a `.` or `:`) | `github.com/user/repo` | Git URL shorthand |
| Contains `/` with no host, not on disk | `harnesses/x` | Reported as a missing local path; use `./harnesses/x`, a host-qualified form (`github.com/org/repo`), or `git@alias:org/repo.git` for an SSH alias |
| Plain word | `david` | Registry search |

Rules are applied in order. Earlier rules take precedence.

## Config storage

Registries are stored in `~/.ynh/config.json`:

```json
{
  "default_vendor": "claude",
  "registries": [
    {"url": "/tmp/ynh-tutorial/my-registry"}
  ]
}
```

Remote registries use Git URLs:
```json
{
  "registries": [
    {"url": "github.com/eyelock/ynh-registry"},
    {"url": "github.com/your-org/internal-registry", "ref": "main"}
  ]
}
```

## Clean up

`local/codereview` is already gone, and so are both registries and the source. `david-stable` needs no line of its own: a canonical id comes from the source repo and the harness's own name, not the registry entry's, so it installed as `github.com/eyelock/assistants/david`, over the earlier `david`.

```bash
ynh uninstall github.com/eyelock/assistants/david 2>/dev/null
ynh uninstall github.com/eyelock/assistants/planner 2>/dev/null
ynh uninstall github.com/eyelock/assistants/tester 2>/dev/null
ynh ls
# Expected: none of the three is listed
cd /
rm -rf /tmp/ynh-tutorial
```

## What you learned

- A registry is a Git repo with `.agents/harness/marketplace.json` listing available harnesses
- `ynh registry add/list/remove/update` manages registry sources
- `ynh search [query]` queries both registries and local sources; omit the query to list all
- `ynh install <name>` resolves from registries and local sources (exact match installs, multiple matches prompt)
- `name@registry` disambiguates across registries
- Git URLs and local paths still work as before (higher precedence)
- Registries are cached locally and updated on demand
- `ynh sources add/list/remove` manages local source directories (no Git required)
- Uninstalling a harness automatically removes its matching source entry from config

## Next

[Docker Images](docker-image.md) — build harness appliance images for CI/CD.
