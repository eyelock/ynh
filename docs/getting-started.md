# Getting Started

> **Prefer a guided walkthrough?** Start with [First Harness](tutorial/first-harness.md).

## Install

```bash
brew tap eyelock/tap
brew install ynh
```

Add the launcher directory to your PATH (one-time):

```bash
echo 'export PATH="$HOME/.ynh/bin:$PATH"' >> ~/.zshrc
source ~/.zshrc
```

Because `~/.ynh/bin` comes first on `PATH`, a harness's launcher takes precedence over any command of the same name. `ynh install` therefore refuses a harness named like a command already on your `PATH` (a harness named `git`, say), naming the command it would shadow. To install it anyway, pass `--allow-shadow`; otherwise rename the harness.

The `~/.ynh/` directory is created automatically on first use. To customize the location, set `YNH_HOME`:

```bash
export YNH_HOME="$HOME/.config/ynh"
```

## Try ynh with Its Guide

The fastest way to see what ynh does is to make a harness of your own and put ynh's guide in it:

```bash
ynd create harness david     # your name, your harness
ynh include add ./david github.com/eyelock/ynh --path .agents --pick skills/ynh-guide
ynh install ./david --trust
david
```

`ynh-guide` is one skill. It answers questions about ynh and walks you through adopting a setup you already have, creating a harness, sharing it with a team and fixing one that does not work. Ask for it by name: "use ynh-guide to help me adopt my .claude folder".

The include takes that one skill and nothing else, so there are no hooks or sensors to review. `--trust` accepts the harness as it is now. See [Trust](trust.md).

To use the guide without ynh installed, add it to your vendor from [ynh's own marketplace](marketplace.md#ynh-s-own-marketplace).

## Create a Harness

A harness is a directory with a `.agents/harness/plugin.json` and your artifacts:

`.agents/harness/plugin.json`:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "david",
  "version": "0.1.0",
  "default_vendor": "claude"
}
```

Add whatever you need - skills, agents, rules, commands:

```
david/
├── .agents/harness/plugin.json
├── skills/greet/SKILL.md
├── agents/reviewer.md
└── rules/concise.md
```

## Install and Use

```bash
ynh install ./david
david                              # interactive session
david "explain what this function does"   # one-shot
```

A harness that declares commands (sensors, hooks or MCP servers), requests workspace folders, or sets `env_passthrough`, `mcp_manual_approval` or `default_vendor` (as this one does) is refused until you accept it: run `ynh trust show local/david` to read what it executes, then `ynh trust accept local/david`, or install it with `ynh install ./david --trust` to do both in one step. A harness with nothing to review starts an interactive session at once; a one-shot run of it still needs accepting, because it runs with nobody to approve. See [Trust](trust.md).

## Switch Vendors

```bash
david -v codex
david -v cursor
```

Or set a global default in `~/.ynh/config.json`:

```json
{"default_vendor": "codex"}
```

## Pull Skills From Git

Point your harness at any Git repo. Skills are used as-is - no wrapping, no build step:

`.agents/harness/plugin.json`:
```json
{
  "$schema": "https://eyelock.github.io/ynh/schema/plugin.schema.json",
  "name": "david",
  "version": "0.1.0",
  "default_vendor": "claude",
  "includes": [
    {
      "git": "github.com/eyelock/claude-config-toolkit",
      "pick": ["skills/commit", "skills/tdd"]
    },
    {
      "git": "git@github.com:company/monorepo.git",
      "path": "packages/ai-config",
      "pick": ["skills/deploy"]
    }
  ]
}
```

All included repos are fetched at install time and cached locally. This means `ynh run` works offline - no network access needed unless the cache is cleared.

Reinstall to pick up changes:

```bash
ynh install ./david
```

## Passing Vendor Flags

Every flag that is not one of `ynh run`'s own (`ynh run --help` lists them) is passed through to the vendor CLI, in order. ynh does not know which vendor flags take a value, so it reads a bare word by where it stands: a word right after a passed-through flag stays with that flag as its value, and the last bare word is the prompt.

```bash
david --model opus --max-turns 1 "fix this bug"   # --model opus --max-turns 1, prompt "fix this bug"
david --verbose "fix this bug"                    # --verbose, prompt "fix this bug"
david --verbose "fix this bug" --model=opus       # --verbose --model=opus, prompt "fix this bug"
```

The one flag ynh reads is `--model`: a model tier word (`fast`, `balanced` or `deep`) is swapped for the vendor's model of that tier, and any other value is passed unchanged (see [Model tiers](delegates-reference.md#model-tiers)).

Put the prompt after `--`, or write a value with `=`, whenever the last word would otherwise be read the wrong way. Before `--`, a word right after a passed-through flag is always that flag's value:

```bash
david --model opus -- "fix this bug"
david --model=opus                                # no prompt: "--model opus" would make opus the prompt
david --model opus --                             # no prompt, the same as --model=opus
david --verbose --model opus -- "fix this bug"    # "--verbose 'fix this bug' --model opus" would make opus the prompt
david -v codex -- "refactor auth"
```

After `--`, the first word is the prompt unless it starts with `-`. A word starting with `-` there is a vendor flag, never the prompt, and every later word is forwarded to the vendor. A prompt that itself starts with `-` cannot be given this way. The `=` form is the least ambiguous way to give a value:

```bash
david -v codex "say ok" -- --model=gpt-5          # prompt "say ok", --model=gpt-5 forwarded
david -v codex "say ok" -- -m gpt-5               # the same, with a space-separated value
david -v codex -- "say ok" --model=gpt-5          # the same, prompt first after --
```

Claude's own CLI is usually written with the prompt first, `claude -p "say ok" --model haiku`. Through ynh, write it with `--`, and leave out `-p`: ynh passes the prompt to Claude itself.

```bash
david --model haiku -- "say ok"
```

With no flags at all, the prompt is simply the word after the harness name:

```bash
david "explain this function"
```

## Next Steps

- [Harness Reference](harnesses.md) - full manifest syntax
- [Artifacts Guide](artifacts.md) - skills, agents, rules, commands
- [Vendor Support](vendors.md) - supported vendors and switching between them
- [Your First Delegation](tutorial/first-delegation.md) - install a harness with a delegate, accept both, and see the delegate work
- [Tutorials](tutorial/README.md) - progressive walkthroughs from first harness to Docker images
- [ynd Developer Tools](ynd.md) - authoring, exporting, and marketplace building

---

## Advanced Topics

### Install from a Monorepo

Use `--path` to install a harness from a subdirectory:

```bash
ynh install github.com/org/assistants --path harnesses/david
ynh install ./local-monorepo --path plugins/my-plugin
```

A Git source installed without `--path` must hold a harness at its root. When it does not, ynh installs nothing and lists the harnesses it found, each with the `--path` command that installs it.

### Private Repositories

ynh uses your local `git` for all cloning. If `git clone` works on your machine, `ynh` works too - it inherits whatever authentication you already have configured.

**SSH (recommended for private repos):**

```json
{
  "includes": [
    {"git": "git@github.com:company/private-skills.git", "pick": ["skills/deploy"]}
  ]
}
```

This uses your SSH key. If you can `git clone git@github.com:company/private-skills.git` from your terminal, ynh can too.

**Shorthand (also uses SSH):**

```json
{
  "includes": [
    {"git": "github.com/company/private-repo"}
  ]
}
```

The shorthand form expands to an SSH URL (`git@github.com:company/private-repo.git`). If your SSH key has access, no extra config is needed.

**If cloning fails**, the issue is Git authentication, not ynh. Set up one of:

- **SSH keys** (most common) - [GitHub](https://docs.github.com/en/authentication/connecting-to-github-with-ssh), [GitLab](https://docs.gitlab.com/ee/user/ssh.html), [Bitbucket](https://support.atlassian.com/bitbucket-cloud/docs/set-up-personal-ssh-keys-on-macos/)
- **GitHub CLI** - `gh auth login` configures Git credentials automatically ([docs](https://cli.github.com/manual/gh_auth_login))
- **Git credential helpers** - [Git documentation](https://git-scm.com/doc/credential-helpers)

**Quick check:** if you're unsure whether auth is working, test the URL directly:

```bash
git ls-remote git@github.com:company/private-skills.git
```

### Restrict Remote Sources

By default, harnesses can pull skills and agents from any Git repo via `includes` or `delegates_to`. You can restrict which sources are allowed by adding an `allowed_remote_sources` list to `~/.ynh/config.json`. Despite the key's name, the list governs every include and delegate source, local paths included (see [Local paths](#local-paths)):

```json
{
  "default_vendor": "claude",
  "allowed_remote_sources": [
    "github.com/eyelock/*",
    "github.com/example-org/assistants",
    "github.com/example-org/monorepo/**/ai-config/*"
  ]
}
```

**Behaviour:**

| Config state | Effect |
|---|---|
| Field absent | All remote sources allowed (default) |
| Empty array `[]` | All remote sources blocked |
| Patterns present | Only matching sources allowed |

The harness you install from a local directory (e.g. `ynh install ./david`) is not checked against this list (the list is separate from [`ynh trust`](trust.md)). Its includes and delegates are.

**Pattern syntax:**

| Pattern | Meaning |
|---|---|
| `*` | Matches a single path segment (does not cross `/`) |
| `**` | Matches zero or more path segments |
| Everything else | Literal, case-sensitive match |

Patterns match against the normalized URL path. All Git URL formats (shorthand, SSH, HTTPS) are normalized before matching:

```
github.com/user/repo              →  github.com/user/repo
git@github.com:user/repo.git      →  github.com/user/repo
https://github.com/user/repo.git  →  github.com/user/repo
```

**Enforcement points:** The allow-list is checked on `ynh install`, `ynh run`, and `ynh update`, before any Git clone or fetch occurs.

#### Local paths

An include or delegate whose source is a local path (`"git": "/srv/shared/skills"`, or a `"local"` include at an absolute path) is code from outside the harness, so the allow-list governs it like a network repo. Only your own harness may name one: a harness fetched from elsewhere is [refused whatever the list says](harnesses.md#sources-a-fetched-harness-may-not-name). `ynh run` re-resolves includes from their sources on every launch, so a local path is checked on every run, not only at install.

List a local source by its absolute path. `*` and `**` work as for URLs:

```json
{
  "allowed_remote_sources": [
    "github.com/example-org/**",
    "/srv/shared/skills",
    "/Users/me/shared/**"
  ]
}
```

- A relative source (`"git": "./lib"`) is resolved against the harness directory first, so its entry is the absolute path.
- A `file:///path` URL is matched as `/path`.
- Paths are matched as written: symlinks are not resolved, so on macOS `/tmp/x` and `/private/tmp/x` are different entries.
- A `"local"` include inside the harness (`"local": "extras"`) is part of the harness and is not checked.

A refused local source names the entry to add:

```
source "/tmp/inc" is not in the allowed sources list (add "/tmp/inc" to allowed_remote_sources)
```

The key keeps the name `allowed_remote_sources` so existing configs keep working.

### Symlink Installation (Codex/Cursor)

`ynh run` writes nothing into your project. If you want the harness's files there for a vendor without native plugin support, such as to use the vendor CLI on its own, plant symlinks with `--install`:

```bash
david -v cursor --install     # creates .cursor/ symlinks: skills, agents, rules, commands
david -v cursor               # runs in your project
david -v cursor --clean       # removes symlinks
```

`--install` links skills, agents, rules and commands only, not instructions, hooks or MCP servers. On Cursor a plain `david -v cursor` carries the whole harness as a plugin, so `--install` is for using its files outside ynh (see [Vendor Support](vendors.md#vendor-notes)).

Use `ynh status` to see all symlink installations and `ynh prune` to clean up orphaned ones.

### Discover and Install From Registries

A registry is a Git repository containing a `.agents/harness/marketplace.json` that indexes available harnesses. You can add registries to discover and install harnesses by name instead of URL.

```bash
# Add a registry (a Git repo with .agents/harness/marketplace.json)
ynh registry add github.com/your-org/ynh-registry

# Search across all registries
ynh search "go development"

# Install by name
ynh install go-dev

# If the name exists in multiple registries, disambiguate
ynh install go-dev@eyelock
```

**Registry management:**

```bash
ynh registry list              # show configured registries
ynh registry remove <url>      # remove a registry
ynh registry update            # refresh all cached registries
```

**Install disambiguation:**

ynh resolves install arguments in this order:

| Argument form | Resolution |
|---|---|
| Starts with `.` or `/`, or a relative path that exists on disk | Local path |
| Starts with `git@` or `ssh://` | Git SSH URL |
| Starts with `https://` | Git HTTPS URL |
| Starts with `http://`, `git://` or any other scheme | Refused before anything is fetched; see [Git URL forms](reference.md#ynh-commands) |
| Contains `@` (not SSH) | Registry lookup as `name@registry-name` |
| Contains `/`, first segment has a `.` or `:` (a host) | Git URL shorthand (e.g., `github.com/user/repo`) |
| Contains `/`, first segment has no `.` or `:`, not on disk | Error: reported as a missing local path (e.g. `harnesses/x`, or a bare `org/repo`). Pass `./harnesses/x`, a host-qualified `github.com/org/repo`, or `git@alias:org/repo.git` for an SSH alias |
| Plain word | Exact name search across all registries |

Plain word matches: single match installs directly; multiple matches errors with disambiguation guidance; no exact match searches descriptions and suggests similar results.

See [Registry & Discovery](tutorial/registry-and-discovery.md) for a guided walkthrough.

### Build From Source

If you prefer not to use Homebrew:

```bash
brew install go
git clone https://github.com/eyelock/ynh.git
cd ynh
make install
export PATH="$HOME/.ynh/bin:$PATH"
ynh install ./david
```
