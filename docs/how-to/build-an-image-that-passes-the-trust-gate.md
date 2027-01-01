<!-- How-to. Checked against a build of ynh v0.18.0 (develop), and a base image built from the same commit, in a scratch YNH_HOME, 2026-11-27. "Inspect an image before you run it" and "Pin the digest at run time" run 2026-12-31 on a build of develop at b3c1afc8 with the base image ghcr.io/eyelock/ynh:0.19.5, Docker 27.4.0 and a local registry; the vendor started and stopped at its login, so no model turn ran. Which image ynh checks the pin: run 2027-01-01 with images on the bases ghcr.io/eyelock/ynh:0.18.2 (ignored a wrong digest and started claude) and 0.19.0 (refused it). -->

# Build an Image That Passes the Trust Gate

The ynh inside a harness image checks the harness at every start, like any other run. After these
steps your image carries an accepted trust record, so it starts; a harness changed after the build is
refused.

Pick the route for where the harness comes from:

- [An installed harness](#from-an-installed-harness), already accepted on the build machine.
- [A source that is not installed](#from-a-source-that-is-not-installed), a Git URL or a folder, with
  `--from`.

The image flags themselves are in [Docker: Harness Images](../docker.md#harness-images).

## Before you start

- Docker.
- A base image with ynh v0.19.0 or later, when you build with ynh v0.19.0. The image runs its base's
  ynh, not the ynh that builds it, and a v0.18 base refuses the record a v0.19.0 build bakes.
  The default base is `ghcr.io/eyelock/ynh:latest`; pass another with `--base <image>`. A cached
  `latest` is used as it is, so `docker pull` it first. The build checks the image with its own ynh
  and fails, naming both versions, when that ynh does not read the harness as accepted.
- For a Git source: the 40-character commit SHA to build, every remote include that brings hooks,
  MCP servers or sensors pinned to a full SHA in the manifest, and every git native delegate too.

## From an installed harness

1. Accept it on the build machine, by review:

   ```bash
   ynh trust show <id>
   ynh trust accept <id>
   ```

   or at install, at a pinned commit:

   ```bash
   ynh install https://github.com/<org>/<repo> --ref <40-character-sha> --trust
   ```

2. Build it:

   ```bash
   ynh image <id> --tag <your-tag>
   ```

   ```
   Harness image built: <your-tag>
   Trust digest: sha256:<64 hex>
   Run: docker run --rm -v $(pwd):/workspace -e ANTHROPIC_API_KEY <your-tag> -- "your prompt"
   ```

   A harness you have not accepted, or that changed since, is refused with exit 1, before Docker
   starts:

   ```
   Error: refusing to build an image of local/reviewer: you have not accepted what it executes.
   It executes:
     hook before_tool: ./hooks/guard.sh
     sensor lint (command): echo lint ok from include <include>
   Review them: ynh trust show local/reviewer
   Then accept:  ynh trust accept local/reviewer
   ```

## From a source that is not installed

1. Build with `--from` and `--trust`, and with `--ref` at a full SHA for a Git source:

   ```bash
   ynh image <name> --from https://github.com/<org>/<repo> --ref <40-character-sha> --trust --tag <your-tag>
   ```

   For a local folder, leave out `--ref`; its remote includes and git native delegates still need full SHAs.

   `--trust` accepts what the source runs and bakes that acceptance into the image. Without it, a
   harness with hooks, MCP servers, sensors, workspace folders or
   [settings to accept](../trust.md#the-gate) (`env_passthrough`,
   `mcp_manual_approval`, `default_vendor`) is refused at build time, exit 1, and the refusal lists those settings.
   While a remote include or git native delegate is not in this machine's include cache yet (the usual case
   the first time), ynh cannot read what it executes, and says so (shown here for an include):

   ```
   Error: refusing to build an image of local/reviewer: local/reviewer cannot be reviewed yet: what it executes could not be read in full.
     the harness: include github.com/<org>/<include-repo> is not in the cache, so what it executes cannot be read: resolving github.com/<org>/<include-repo>: not in the include cache
   Fix: review it, then build with 'ynh image reviewer --from <source> --trust', which fetches its includes and native delegates (each remote include and native delegate must be pinned to a 40-character commit SHA).
   ```

   Once its includes and native delegates are cached, or when it has no remote ones, it lists what it
   executes, and any settings to accept:

   ```
   Error: refusing to build an image of reviewer from <source>: you have not accepted what it executes.
   It executes:
     hook before_tool: ./hooks/guard.sh
     sensor lint (command): echo lint ok from include <include>
     Fix: review it, then build with 'ynh image reviewer --from <source> --ref <40-character commit SHA> --trust'
   ```

   A ref that can move is refused too:

   ```
   Error: --trust refuses to accept this image: it is not pinned to a full commit SHA, so what runs could change under the acceptance:
     the source's own ref: "main" is a tag or branch, which can move
   Fix: build again with --ref <40-character commit SHA>
   ```

   A harness with nothing to accept is refused without `--trust` too: the image runs one-shot, which
   needs an acceptance baked in.

## Check the image

1. Preview the Dockerfile without building, with `--dry-run`. It copies the record in and labels the
   digest:

   ```
   # Schema version of the layout above, so ynh does not try to migrate it, the
   # include cache (cache/), so included sensors are read from the build, and the
   # accepted trust record (trust.json), which the run's trust gate checks
   COPY --chown=ynh:ynh home/ /home/ynh/.ynh/
   ...
   LABEL dev.ynh.harness="reviewer" \
         ...
         dev.ynh.harness.trust-digest="sha256:<64 hex>" \
   ```

2. After the build, read the label and the record inside the image:

   ```bash
   docker inspect --format '{{ index .Config.Labels "dev.ynh.harness.trust-digest" }}' <your-tag>
   docker run --rm --entrypoint ynh <your-tag> trust
   ```

   ```
   sha256:<64 hex>
   HARNESS         STATE     VIA    COMMANDS  SOURCE
   local/reviewer  accepted  image  2         <source>
   ```

   The record is keyed `local/<name>`, the id the image runs the harness under, with `VIA image`. An
   image built with `--from` shows `(local)` as its source.

3. If the harness has sensors, check that the gate passes without starting a vendor:

   ```bash
   docker run --rm --entrypoint ynh <your-tag> check local/<name>
   ```

   ```
     ✓  lint  pass  1ms

   ok: 1 passed
   ```

## Inspect an image before you run it

Do this on the machine that will run the image, when someone else built it. The machine needs Docker,
and ynh v0.18.2 or later. To [pin the digest](#pin-the-digest-at-run-time) afterwards, the image itself
needs ynh v0.19.0 or later, which step 3 reads.

1. Pull the image. ynh never pulls it for you:

   ```bash
   docker pull <image>
   ```

2. Read its labels. No container starts:

   ```bash
   ynh trust show --image <image>
   ```

   ```
   Image: <image>
     harness:       reviewer
     trust digest:  sha256:<64 hex>
     content digest: sha256:<64 hex>
     trust via:     image
     source:        <source>
     commit:        <40-character-sha>

   These are the build host's labels, which the image's gate never reads. --full lists what the image executes.
   ```

3. Read which ynh is inside the image, from the label its base carries. No container starts:

   ```bash
   docker image inspect --format '{{ index .Config.Labels "dev.ynh.version" }}' <image>
   ```

   ```
   0.19.5
   ```

   If it prints nothing, ask the image's own ynh, with no network:

   ```bash
   docker run --rm --network none --entrypoint ynh <image> version
   ```

4. List what it executes:

   ```bash
   ynh trust show --image <image> --full
   ```

   This runs the image's own ynh, with no network and no mounts, and starts no vendor. After the labels
   it prints:

   ```
   What the image executes, from the image's own ynh (no network, no mounts):
   local/reviewer
     source:   <source> (<40-character-sha>)
     commit:   <40-character-sha>
     state:    accepted
     digest:   sha256:<64 hex>
     via:      image

   Sensors, executed via /bin/sh -c in the tree being measured:

     lint (command)
       echo lint ok

   Hooks, executed by the vendor CLI with your environment:

     before_tool
       ./hooks/guard.sh
       script:  ./hooks/guard.sh (covered with its folder hooks: 1 file(s), sha256:<16 hex>)
   ...
   ```

5. If you decide to run it, keep the `digest` line's value for the next section.

## Pin the digest at run time

To make a start fail unless the image holds the commands you reviewed, pass the full trust digest. The
ynh inside the image makes this check, and it must be v0.19.0 or later:

```bash
docker run -e YNH_EXPECT_TRUST_DIGEST=sha256:<64 hex> <image> -- "your prompt"
```

An image with another digest is refused with exit 1, before a vendor starts:

```
Error: refusing to run local/reviewer: its trust digest is not the one you expect.
  expected: sha256:<64 hex>
  actual:   sha256:<64 hex>
  Fix: review what it executes with 'ynh trust show local/reviewer', then expect the digest you accept, or unset YNH_EXPECT_TRUST_DIGEST
```

A shortened digest is refused too.

> **Watch out:** an image with a ynh older than v0.19.0 ignores `YNH_EXPECT_TRUST_DIGEST`. It prints no
> warning and starts, whatever digest you pass and whichever ynh your own machine has. Read the image's
> version first ([step 3 above](#inspect-an-image-before-you-run-it)). If it is older, ask for the image
> to be rebuilt on a base with ynh v0.19.0 or later.

> **Watch out:** the trust digest covers what the harness executes, not its instructions, skills,
> agents, rules or commands. An image rebuilt with other instructions keeps the same trust digest and
> starts. To fix the words as well, name the image by its image digest:
> `docker run ... <repository>@sha256:<64 hex>`.

### In CI

1. In the job that builds the image, use ynh v0.19.0 or later. It fails the build on a base with an older
   ynh, so the image it builds checks the pin. Keep the build's JSON and take `trust_digest` from it. The
   JSON is on stdout and Docker's own output is on stderr:

   ```bash
   ynh image <name> --from https://github.com/<org>/<repo> --ref <40-character-sha> --trust \
     --tag <image> --format json > image.json
   echo "trust_digest=$(jq -r .trust_digest image.json)" >> "$GITHUB_OUTPUT"
   docker push <image>
   ```

   `$GITHUB_OUTPUT` is GitHub Actions' file for a step's outputs. On another CI system, pass the value
   on in its own way.

2. In the job that runs the image, pass that value, here in the variable `TRUST_DIGEST`. If another
   pipeline built the image, [read its ynh version](#inspect-an-image-before-you-run-it) first:

   ```bash
   docker run --rm -e YNH_EXPECT_TRUST_DIGEST="$TRUST_DIGEST" <image> -- "<prompt>"
   ```

   > **Watch out:** an empty value counts as unset, and the image then starts without the check. Make
   > the step fail when the value is missing: `: "${TRUST_DIGEST:?no trust digest}"`.

## When the image is refused later

- **A layer on top changes the harness.** The gate inside the image works out the digest again at
  every start, so a `RUN` step that edits a hook makes the run refuse, exit 1:

  ```
  Error: refusing to run local/reviewer: what it executes or its settings differ from what you accepted on 2026-11-27T16:52:07Z.
  ```

  Change the harness before the build, accept it, and build again. A layer that changes only
  instructions, skills, agents, rules or commands does not refuse the run; it
  [narrows it](../trust.md#content-digests).
- **The machine that runs the image is never asked.** Its own `trust.json` is not read: the
  acceptance in the image is the build machine's.
