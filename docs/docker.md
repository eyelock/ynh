# Docker

Run ynh in a container with all vendor CLIs pre-installed. Designed for non-interactive use — CI pipelines, automation, and scripted runs.

## Quick Start

```bash
# Build the image
docker compose build

# Run a harness non-interactively (install it and accept what it runs first:
# docker compose run --rm ynh trust accept <id>)
docker compose run --rm ynh run david "fix this bug"

# List installed harnesses
docker compose run --rm ynh ls

# Install a harness from Git
docker compose run --rm ynh install github.com/user/my-harness

# Install from a monorepo subdirectory
docker compose run --rm ynh install github.com/org/assistants --path harnesses/david
```

## Base Image

The base runtime image `ghcr.io/eyelock/ynh:latest` ships with all vendor CLIs pre-installed (Claude Code, Codex, Cursor). It's published automatically on each release via goreleaser.

```bash
# Pull the pre-built base (skip local build entirely)
docker pull ghcr.io/eyelock/ynh:latest

# Or use docker compose (pulls if available, builds if not)
docker compose up
```

The `docker-compose.yml` specifies both `image:` and `build:` — `docker compose up` uses the pre-built image if pulled, `docker compose build` builds locally.

## Harness Images

Build a self-contained Docker image with a specific harness baked in using `ynh image`:

```bash
# Build from an installed harness
ynh image david --tag ghcr.io/org/harness-david:latest

# Build from a Git source: --trust accepts what it runs and bakes the record,
# and the source must be pinned
ynh image david --from github.com/org/harnesses --ref <40-character-sha> --trust --tag harness-david:latest

# Build from a monorepo subdirectory
ynh image david --from github.com/org/monorepo --path harnesses/david --ref <40-character-sha> --trust

# Preview the generated Dockerfile without building
ynh image david --dry-run

# Use a custom base image
ynh image david --base my-registry.io/ynh:v2
```

The image runs the base image's ynh, not the ynh that built it. When the base is
already pulled locally, `ynh image` reads its `dev.ynh.version` label (falling back
to `org.opencontainers.image.version`) and prints a warning to stderr if that ynh is
older than the one building, including in a dry run. A developer build counts as
newer than every release, so a build from a branch warns against a released base.
It stays silent when the base's version carries a suffix, a pre-release such as
`0.18.0-rc.1` or a local build such as `0.18.0-may-check`: such a base is often
built from the same code, and a developer build has no release number to order it
against, so an older pre-release base is not flagged either. A base whose version
is not a release is never checked. The warning never stops the build or changes the
Dockerfile; pass `--base <image>` to build on a newer ynh image. A base that is not
pulled is not checked, so the check never pulls or runs anything.

**Trust.** `ynh image` refuses a harness you have not accepted, and an accepted harness's image carries its trust record, so its run passes the gate inside the image. The record is the acceptance of the host that built the image; the machine that runs the image is never asked, and an image is only as trustworthy as the host that built it (`ynh trust show --image <ref>` lets the running host look first: [Trust Reference](trust.md#inspecting-an-image)). See [Build an image that passes the trust gate](how-to/build-an-image-that-passes-the-trust-gate.md).

Build on a base with ynh v0.19.0 or later: a v0.18 base refuses the trust record a v0.19.0 build bakes,
and a v0.19.0 base refuses one baked by v0.18, so rebuild images you built earlier.

A build that bakes a trust record checks it with the image's own ynh before the image takes its tag.
It builds the image untagged, runs `ynh trust show` in it with no network, and fails with exit 1
(`untrusted` under `--format json`), naming both versions, unless that ynh reads the harness as
accepted under the digest the host computed. This covers a base docker had to pull, a base with no
version label and a base older than the [trust gate](trust.md#ynh-image). A refused image is not
tagged, so an image the tag already named stays as it was. The usual cause is a stale cached
`latest`: run `docker pull` on the base, or pass `--base <image>`.

### Inspecting and pinning an image

On the host that runs an image, with the image already pulled:

```bash
ynh trust show --image <image>           # its trust labels; no container starts
ynh trust show --image <image> --full    # and what it executes, from its own ynh
docker image inspect --format '{{ index .Config.Labels "dev.ynh.version" }}' <image>    # the ynh inside it
docker run -e YNH_EXPECT_TRUST_DIGEST=sha256:<64 hex> <image> -- "your prompt"
```

The last one refuses to start, exit 1, when the image's trust digest differs. The ynh inside the image
makes that check, from v0.19.0.

> **Watch out:** an image with an older ynh ignores `YNH_EXPECT_TRUST_DIGEST`, prints no warning and
> starts. Read its `dev.ynh.version` label first, as above.

The steps, with a CI job, are in [Inspect an image before you run it](how-to/build-an-image-that-passes-the-trust-gate.md#inspect-an-image-before-you-run-it).

### What goes into the image

The harness source is copied into the build context the way git sees it: tracked
files plus untracked files that are not ignored. `node_modules`, build output and
a gitignored `.env` stay out of the image, while a new uncommitted harness file
still goes in. A source that is not in a git working tree is copied whole, except
`.git`. Symlinks, including the links to directories that pnpm and npm workspaces
leave in `node_modules`, are recreated as symlinks and never followed.

The same rule applies to `ynh install` from a local path and to `ynh update`.

The harness image pre-assembles vendor layouts for all five vendors (Claude, Codex, Cursor, Copilot and OpenCode) at build time. At runtime, `ynh run` detects the pre-assembled layout and skips assembly, composing only the MCP servers ([below](#hooks-and-mcp-servers-in-the-image)).

That includes workspace folders on OpenCode. OpenCode has no flag to add a directory; ynh grants one by editing the agent files in the run directory, and ynh does not edit a pre-assembled one. A run from an image reports each requested folder once on stderr as `not granted: opencode: a pre-assembled run directory is not edited; bake the folder into the image`, and never as `granted`. Put the folder in the image at build time.

> **Known issue:** a person's own `ynh run -v cursor` from a harness image starts `agent` in the working directory and gives it none of the image's harness: no instructions, rules, skills, agents, commands, MCP servers, hooks or session-start context (a run outside an image does, as a plugin). A focus's prompt and granted workspace folders are still passed. Use another vendor when the run needs the harness. See limit [L50](vendor-parity.md#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) and [ynh #1295](https://github.com/eyelock/ynh/issues/1295).

### Hooks and MCP servers in the image

The image carries the harness's hooks and its plugin manifest. It carries no MCP
config file: those hold expanded values, which must not reach an image layer.
`ynh run` in the container composes the MCP servers from the container's
environment, writes the file into the pre-assembled run directory and adds it to
the manifest. So pass each variable a server references at run time (`docker run
-e NAME`); a missing one fails the run, as it does on a host. A container with a
read-only filesystem cannot run a harness that has MCP servers.

As with skills and agents, the baked hooks are the harness's own and its
includes': a `--profile` chosen at run time changes the MCP servers, not the
baked hooks.

### Includes in the image

The image carries the include cache. Every git include the harness resolves, and
every include a profile adds, is copied into `~/.ynh/cache/` inside the image,
so `ynh check`, `ynh sensors` and `ynh agent run` read included sensors from
what the image was built from. Nothing is fetched at run time, so a private
include needs no credentials in the container, and the `dev.ynh.harness.sha`
label pins the included sensors as well as the harness's own.

Each entry is stored under the key the image itself will look up, not the one
the build used. For a remote URL the two are the same. A relative source
(`"git": "../.."` or `"."`) is joined to the harness directory, which in the
image is `/home/ynh/.ynh/harnesses/local--<name>`, so it is baked under that
path's key.

An include with `"sensors": false` is baked too: its artifacts are already
assembled, but a run still resolves every include through the cache, and a miss
is a network fetch. An absolute `local` include is not baked: it names a path on
the build machine, which the image does not have.

Each baked include is a shallow clone, with its `.git`, so includes add to the
size of the image.

### Delegates in the image

What the image holds of a delegate depends on its
[transport](delegates-reference.md#transport).

A `native` delegate is written into the vendor layouts at build time, as a
subagent on the vendors that have them. The image's trust check also reads it from
the include cache, so its clone is baked there, with what it includes and the
native delegates it declares itself, under the same keys the image looks up.

One kind of source cannot be found that way, and refuses the build: a relative
`git` source that names a folder of the harness's own repository, declared by a
harness read from that repository (a folder, or `--from`). That is `"./sub"`, or
`"."` from a harness in a subfolder of its repository. The image holds the
harness's folder without the repository around it. Name the repository by its URL
instead. A harness at the root of its repository can also write `"git": "."` with
`"path": "sub"`. An installed copy of a Git harness reads a folder inside itself
from the copy (`"./sub"`, or `"."` with a `path`), so the image holds it with the harness.

An `a2a` delegate (the default) is carried as an install of its own: the harness,
its includes' cache and its trust record, for every delegate in the tree. The
build accepts the tree itself (`--trust` with `--from`) or, for an installed
harness, requires that the host has already accepted it. A delegate installed from a local folder
refuses the build. The image holds no `ynh-delegates` server, neither
[a2a skill](delegates-reference.md#the-a2a-cli-route) and, on ynh's base image,
no `a2a` binary, so a parent in an image has no supported way to be told how to
reach one ([ynh #1299](https://github.com/eyelock/ynh/issues/1299)).

### Running Harness Images

```bash
# Basic run (default vendor from harness config)
docker run --rm -v $(pwd):/workspace -e ANTHROPIC_API_KEY \
  harness-david:latest -- "fix this bug"

# Switch vendor at runtime
docker run --rm -v $(pwd):/workspace -e CODEX_API_KEY \
  -e YNH_VENDOR=codex harness-david:latest -- "refactor auth"
```

### Passing Vendor Flags

Everything after the image name becomes arguments to `ynh run <harness>`. Unrecognised flags pass through to the vendor CLI. Put the prompt after `--`, or write a flag's value with `=` (`--model=haiku`): see [Passing Vendor Flags](getting-started.md#passing-vendor-flags).

```bash
# Model override (Claude's own "claude -p 'fix this' --model ...", written with --)
docker run --rm -v $(pwd):/workspace -e ANTHROPIC_API_KEY \
  harness-david:latest --model claude-sonnet-4-5-20250514 -- "fix this"

# A one-shot run already opens at the harness's permission level; narrow it with
docker run --rm -v $(pwd):/workspace -e ANTHROPIC_API_KEY \
  harness-david:latest --auto-approve edits -- "fix this"

# Skip permissions (Claude Code's own flag)
docker run --rm -v $(pwd):/workspace -e ANTHROPIC_API_KEY \
  harness-david:latest --dangerously-skip-permissions -- "fix this"

# Multiple flags + vendor switch
docker run --rm -v $(pwd):/workspace -e CODEX_API_KEY \
  harness-david:latest -v codex --model gpt-4.1 --full-auto -- "refactor auth"
```

### Entrypoint Overrides

Override the entrypoint for full ynh/ynd access inside the image:

```bash
# Full ynh CLI
docker run --rm --entrypoint ynh harness-david:latest ls

# ynd tools
docker run --rm --entrypoint ynd harness-david:latest lint .

# Shell access
docker run --rm -it --entrypoint sh harness-david:latest
```

## API Keys

Set vendor API keys as environment variables before running. Create a `.env` file or export them:

```bash
# .env (git-ignored)
ANTHROPIC_API_KEY=sk-ant-...
CODEX_API_KEY=sk-...
CURSOR_API_KEY=...
```

| Variable | Vendor |
|----------|--------|
| `ANTHROPIC_API_KEY` | Claude Code |
| `CODEX_API_KEY` | Codex |
| `CURSOR_API_KEY` | Cursor |

> **Watch out**: Codex in the image does not read `OPENAI_API_KEY`. With only that variable set, a
> one-shot run ends in `401 Unauthorized: Missing bearer or basic authentication in header`. Pass the
> same key as `CODEX_API_KEY`.
>
> <!-- Checked 2026-12-29 in ghcr.io/eyelock/ynh:latest (ynh 0.19.4, codex-cli 0.114.0) with dummy keys and codex exec: CODEX_API_KEY reached the API as the key, OPENAI_API_KEY was not sent. -->

## Volumes

### Simple: bind-mount ~/.ynh

The default `docker-compose.yml` mounts your host `~/.ynh` into the container. Harnesses, cache, and config are shared between host and container:

```bash
docker compose run --rm ynh run david "review this PR"
```

Git cache reuse works automatically — cloned repos persist in `~/.ynh/cache/` across runs.

### Granular: named volumes

Use the `ynh-granular` service to mount subdirectories individually. Useful in CI where you want shared cache but isolated config:

```bash
docker compose run --rm ynh-granular run david "deploy"
```

### Project directory

The current directory is mounted at `/workspace` by default. Override with `PROJECT_DIR`:

```bash
PROJECT_DIR=/path/to/project docker compose run --rm ynh run david "fix tests"
```

### Direct docker run

```bash
docker run --rm \
  -e ANTHROPIC_API_KEY \
  -v ~/.ynh:/home/ynh/.ynh \
  -v $(pwd):/workspace \
  ghcr.io/eyelock/ynh:latest run david "fix this bug"
```

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `YNH_VENDOR` | _(none)_ | Override the default vendor (between `-v` flag and harness default in priority) |
| `YNH_HARNESS` | _(none)_ | Harness source directory for `ynd` commands (fallback for `--harness` flag) |
| `YNH_YES` | _(none)_ | Skip confirmation prompts in `ynd compress`/`inspect` |
| `CI` | _(none)_ | Also skips confirmation prompts (lowest priority) |
| `ANTHROPIC_API_KEY` | _(none)_ | API key for Claude Code |
| `CODEX_API_KEY` | _(none)_ | API key for Codex |
| `CURSOR_API_KEY` | _(none)_ | API key for Cursor |

## Vendor Override

```bash
# Use Codex
docker compose run --rm ynh run david -v codex "refactor auth"

# Pass vendor-specific flags
docker compose run --rm ynh run david --model opus -- "explain this function"
```

## Claude Code Permissions

Claude Code has a permission system that prompts for approval on tool use. In a headless container there is no TTY to approve prompts, so a one-shot `ynh run` opens at the harness's [permission level](permission-levels.md): `all` unless the harness declares less, and no vendor flag is needed. Narrow one run with `--auto-approve`:

```bash
docker compose run --rm ynh run david \
  --auto-approve edits -- "fix the failing test"
```

> **Security note:** At `all`, Claude Code runs with all permission checks off. Only use it in trusted environments where the prompt and codebase are controlled.

## ynd in Docker

Override the entrypoint to use ynd:

```bash
docker compose run --rm --entrypoint ynd ynh lint .
docker compose run --rm --entrypoint ynd ynh validate
docker compose run --rm --entrypoint ynd ynh fmt
```

## Private Git Repos

If your harnesses reference private repos via `includes` or `delegates_to`, mount your SSH keys (read-only):

Uncomment the SSH volume in `docker-compose.yml`:

```yaml
volumes:
  - ~/.ssh:/home/ynh/.ssh:ro
```

Or pass with `docker run`:

```bash
docker run --rm \
  -e ANTHROPIC_API_KEY \
  -v ~/.ynh:/home/ynh/.ynh \
  -v ~/.ssh:/home/ynh/.ssh:ro \
  -v $(pwd):/workspace \
  ghcr.io/eyelock/ynh:latest run david "deploy"
```

## UID/GID Mapping

When bind-mounting `~/.ynh` from the host, file ownership can mismatch between host and container. Set `USER_UID` and `USER_GID` at build time to match your host user:

```bash
# macOS default UID is 501
docker compose build --build-arg USER_UID=$(id -u) --build-arg USER_GID=$(id -g)
```

Or set in `.env`:

```bash
USER_UID=501
USER_GID=20
```

## Building with a Specific Version

```bash
VERSION=0.1.0 docker compose build
```

The version is injected into the ynh/ynd binaries via ldflags.

Vendor CLI versions are pinned in the Dockerfile via build args (`CLAUDE_CODE_VERSION`, `CODEX_VERSION`). Update these periodically:

```bash
docker compose build --build-arg CLAUDE_CODE_VERSION=2.1.341 --build-arg CODEX_VERSION=0.115.0
```

## Image Metadata

The image includes OCI and ynh-specific labels with version information:

```bash
docker inspect ynh-ynh:latest --format '{{json .Config.Labels}}' | jq .
```

| Label | Description |
|-------|-------------|
| `dev.ynh.version` | ynh/ynd binary version |
| `dev.ynh.claude-code.version` | Claude Code CLI version |
| `dev.ynh.codex.version` | Codex CLI version |
| `dev.ynh.cursor-agent.version` | Cursor Agent CLI version |

A **harness image** built with `ynh image` carries a further set describing what
it holds, so an orchestrator can learn it with `docker inspect` without running
anything:

| Label | Description |
|-------|-------------|
| `dev.ynh.harness` | Harness name |
| `dev.ynh.harness.version` | Author-declared version from the manifest |
| `dev.ynh.harness.sha` | **Commit the harness came from.** Empty when there is none to name |
| `dev.ynh.harness.default-vendor` | Vendor baked as the default |
| `dev.ynh.harness.trust-digest` | Trust digest of the harness the image carries, on every image (the digest of a harness that executes nothing is still a digest). Pass it as `docker run -e YNH_EXPECT_TRUST_DIGEST=<digest>` and the image refuses to start, exit 1 with code `untrusted`, when the digest it computes differs, or when the value is not a full `sha256:` digest. The image's own ynh must be v0.19.0 or later (`dev.ynh.version`); an older one ignores the variable and starts. `ynh image` prints it after "Harness image built", and `--format json` carries it as `trust_digest` |
| `dev.ynh.harness.content-digest` | One digest over the per-source content digests the build host recorded (instructions, skills, agents, rules, commands). It moves when any source's content does. Informational: `ynh trust show --image` reports it, and the gate never reads it |
| `dev.ynh.harness.trust-via` | How the build host accepted the harness (`image`), empty when no acceptance was baked. Informational: the gate never reads it |
| `dev.ynh.harness.source` | Where the harness came from. Empty for a local `--from` folder; for an image of a harness installed from a folder it is that folder's path on the build machine. Informational |
| `dev.ynh.entrypoint` | `run` or `agent` — see below |
| `dev.ynh.assembled-by` | Version of ynh that built the image |

`dev.ynh.harness.sha` is the field that pins an image to one set of sensors and
guards. `version` is an author-declared string that can be reused across
different content; the SHA cannot. It comes from the ref resolved by
`--from`, or from the provenance `ynh install` recorded.

**Empty is deliberate** for a harness built from a local working directory:
there is no commit to name, and a label reading `unknown` would be worse,
because a reader could not tell a missing value from a real one.

## Interactive or autonomous

`ynh image` bakes an entrypoint. The default starts an interactive vendor
session, unchanged:

```bash
ynh image my-harness
docker run -it ynh-my-harness:latest "review this diff"
```

`--entrypoint agent` bakes the autonomous loop instead, which is what a factory
run needs — an image that can only start an interactive session cannot do batch
work:

```bash
ynh image my-harness --entrypoint agent
docker run ynh-my-harness:latest --task "fix the failing test" --format json
```

`CMD` stays empty in both, so the prompt or the task arrives as arguments.

Pair it with the image digest so the run is reproducible — a run cannot observe
its own digest, so the launcher passes it (see [Agent](agent.md#pinning-a-run-to-a-toolchain)):

```bash
docker run -e YNH_IMAGE_DIGEST="$(docker inspect --format '{{index .RepoDigests 0}}' ynh-my-harness)" \
  ynh-my-harness:latest --task "..." --format json
```

## Image Contents

| Component | Source |
|-----------|--------|
| ynh, ynd | Built from source (Go, static binary) |
| Claude Code (`claude`) | `npm install -g @anthropic-ai/claude-code` (pinned) |
| Codex (`codex`) | `npm install -g @openai/codex` (pinned) |
| Cursor (`agent`) | Versioned release archive from `downloads.cursor.com`, checked against a pinned SHA-256 |
| ynr (`ynr`) | The pinned release binary from `eyelock/ynr`, its `checksums.txt` verified against ynr's sigstore bundle (`cosign verify-blob`, identity pinned to ynr's release workflow at the tag) and the binary checked against that file; only the binary is copied in. Its version is the `dev.ynh.ynr.version` label. Having it starts nothing: the [telemetry relay](telemetry.md#vendor-telemetry-through-the-relay) runs only when asked |
| Git, SSH, bash | Alpine packages |
| tini | PID 1 signal handler |
