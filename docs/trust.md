<!-- Reference. 'What the digest covers' and 'What the digest leaves out' checked 2026-12-29 on a build of develop at b6d1c3a2: each manifest field named was changed alone on an accepted harness and the state read with ynh trust ls; auto_approve was also added to a delegates_to entry. Every setting in 'What the digest leaves out' was run again the same day on a build of develop at 2d64a52b, on a harness with no delegate and on one with an a2a delegate; what idle_nudge types is read from cmd/ynh/inbox_hook.go. 'One decision' and the invalidation table's rows checked 2026-12-28 on a build of develop at af4655c0: every command in the 'One decision' table but the A2A delegate's, run on an unaccepted harness, exited 1 with that refusal and ran no hook or sensor; the admission's fields are read from cmd/ynh (admission.go). 'Further checks' and the delegate's row checked 2026-12-28 on a build of 69bbe18d (the same cmd/ynh code) with a stub vendor: an unaccepted no-commands harness ran interactively and was refused one-shot, as a delegate session and as an image, installed and --from; ynh run and ynh image <id> refused a parent over an unaccepted delegate, and ynh image <id> over a no-commands one that ynh run let through. Read from the code, not run: a delegate that is changed, nested or not installed. Checked against a build of ynh v0.18.0 (develop), 2026-11-27. The sensor-overlay item checked 2026-12-12 on a build of develop at d6b5a3b4: ynh check --sensor-overlay on an accepted harness ran the overlay's command and left it accepted; the sensors run and agent run routes are read from cmd/ynh/sensors.go (mergeSensorOverlay) and internal/agent/loop.go, not run. -->

# Trust Reference

What the trust digest covers, how the gate decides, folder runs, the full-SHA rule and the trust
record in an image. Why ynh asks for trust is in [Why ynh asks you to trust a harness](why-trust.md);
the commands are in [ynh trust commands](trust-commands.md) and the JSON in
[`trust.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/trust.schema.json).

The trust pages, in reading order:

1. Tutorial: [Your first trusted harness](tutorial/first-trusted-harness.md)
2. Explanation: [Why ynh asks you to trust a harness](why-trust.md)
3. How-to: [Accept a harness again after it changes](how-to/accept-a-harness-again.md),
   [Run a harness on CI](how-to/run-a-harness-on-ci.md),
   [Build an image that passes the trust gate](how-to/build-an-image-that-passes-the-trust-gate.md),
   [Trust a delegate](how-to/trust-a-delegate.md)
4. Reference: [What invalidates trust](what-invalidates-trust.md),
   [ynh trust commands](trust-commands.md),
   [What an accepted harness gets, by vendor](trust-by-vendor.md), and this page

## What the digest covers

The digest covers what ynh itself runs, grants or sends for a harness, as resolved for a run, for the harness and each of its profiles:

- sensor `command` and `version_command` strings, including sensors an include contributes;
- hook commands with their event and matcher, including hooks of an included harness that consented with `"hooks": true`;
- MCP servers: command, arguments, URL, `cwd` and the values of `env` entries and headers (hashed, never printed), including those a native delegate carries on its own and those of every harness the includes reach;
- the `workspace` folders, which ynh grants;
- the `launch_focus` prompt, the `delegates_to` entries (each with the transport it settles on and its own `auto_approve`) and the focus prompts they select, which ynh sends as the user's message;
- the harness's own `auto_approve`, when it declares one: the [permission level](permission-levels.md) it opens at when it runs unattended. Declaring it is a change, even at the default, `all`;
- **the settings that widen what runs, or what runs without asking** (since scheme 4): `env_passthrough` (the names, sorted, so their order is not a change, and for a harness with includes the names a run composes: its own and every included harness's) and `mcp_manual_approval`, each at the top level and in every profile that changes it (a profile that turns `mcp_manual_approval` off under a harness that turns it on is a change), and the harness's own `default_vendor`.

The rule for a manifest setting is: every field that widens what runs, or what runs without asking, belongs in the digest. A field the manifest gains later that meets the rule goes in with the next scheme.

It also covers **the scripts those commands run**, so changing a script's body, with its command text untouched, is noticed.

### How a script is found

For each hook, MCP server and sensor command, ynh picks one word as the script:

1. Leading `NAME=value` words are skipped, including a quoted value that holds spaces (`CI=1 ./run.sh`, `FOO="a b" ./run.sh`).
2. A leading `env` is skipped with its own options (`-i`, `-u NAME`, `-C DIR`, `--unset`, `--chdir`) and any `NAME=value` words that follow. `env -S` hands `env` a whole command line and names no file.
3. If the next word is an interpreter (`sh`, `bash`, `zsh`, `python`, `python3`, `node`, with or without a path such as `/bin/bash`), the script is the first word after its options. An option that takes a value consumes it: `-o` and `-O` (and `+o`, `+O`) for the shells, including a cluster that ends in one (`bash -euo pipefail ./x`), `--rcfile` and `--init-file` for bash, `-W` and `-X` for Python, `-r`, `--require`, `--import` and `--loader` for Node. `--` ends the options. `-c`, `-m`, `-e` and `-p` take code, not a file, so they name no script.
4. Otherwise the script is the first word.

Quotes around the word are removed.

### What is covered

The script is **covered** when the word is `./x` or `$YNH_HARNESS_DIR/x` (`${YNH_HARNESS_DIR}/x` too), and for an MCP server `${PLUGIN_ROOT}/x` or `"${PLUGIN_ROOT}"/x`, and the file is in the harness or include that declares the command. `./x` and `${PLUGIN_ROOT}` are not covered for a hook or a sensor where they do not mean the harness's folder:

| Command | Script word | Covered |
|---|---|---|
| hook `./hooks/guard.sh` | `./hooks/guard.sh` | yes, against the declaring harness (an included harness's script is read from that include) |
| MCP `bash -o pipefail ${PLUGIN_ROOT}/mcp/serve.sh` | `${PLUGIN_ROOT}/mcp/serve.sh` | yes |
| sensor `CI=1 "$YNH_HARNESS_DIR/test-trust/run.sh" strong` | `$YNH_HARNESS_DIR/test-trust/run.sh` | yes, against the declaring harness |
| sensor `./lint.sh` | `./lint.sh` | no: a sensor runs in the measured tree, so `./x` is the project's file |
| hook `bash scripts/wake.sh` | `scripts/wake.sh` | no: a path into the project |

What is hashed is **the script's whole folder**: every regular file in it and in its subfolders, by path and contents. Code a script builds or reads from beside itself, such as the Go checker a sensor's `run.sh` compiles from `test-trust/`, is therefore in the digest. A `.git` folder is left out, because a fetch changes it without changing anything that runs. A script that does not exist yet is recorded as missing, so creating it later changes the digest.

### Links and other files

Only regular files inside the harness are read:

- a link to a regular file inside the harness is read through;
- a link that leaves the harness, one that loops or dangles, and a link to a device such as `/dev/zero` is never opened;
- a link to a folder is not followed, but a script's own folder that is a link to a folder inside the harness is read as that folder; one that leaves the harness is refused.

`ynh trust show` reports every refusal as a `skipped` line under the command, with the reason. A script that is itself refused reads as **not covered**. A skipped entry is recorded in the digest, so adding, removing or changing one is noticed, but what it points at is not read.

**A skipped script blocks the run.** The digest could not read it, so nothing can vouch for it, and accepting does not help. The [gate](#the-gate) refuses the run, accepted or not, naming the script, the reason it was skipped and a Fix line, and `ynh trust show` marks the entry "this blocks a run". A covered script whose folder is missing or unreadable blocks the same way.

### What the digest leaves out

- **The vendor a run is given.** `default_vendor` is the harness's own content and is covered. The `-v <vendor>` of one run, or `YNH_VENDOR`, is your choice for that run and is not.
- **Instructions, skills, agents, rules and commands.** They are context the vendor reads, not something ynh runs or grants, so changing one does not change the digest or make an accepted harness read `changed`. They are tracked separately, and a change takes away what the run may do without asking: see [Content digests](#content-digests). A harness's `launch_focus` and the focus a `delegates_to` entry selects are covered, because ynh itself sends those prompts as the user's message.
- **Settings that choose or limit a run.** `default_model`, `default_effort`, `default_memory`, `default_context`, `model_tiers` (the model each [tier word](delegates-reference.md#model-tiers) stands for), the `agent` limits, `mcp_isolation`, `on_live`, `delegate_questions`, `idle_nudge`, `tools.deny` and a server's `tools.allow` are not covered by the digest (the record keeps the two tool lists apart: see [Tool lists](#tool-lists)). Nor are the `model`, `effort` and `context` of a `delegates_to` entry, or a focus that neither `launch_focus` nor a `delegates_to` entry selects.
- **The line `idle_nudge` types.** [`idle_nudge`](harnesses.md#idle-nudge-optional) has ynh type a line into an idle session, so ynh does send something, and turning it on or off still leaves the harness `accepted`. The harness supplies only `true` or `false`. ynh writes the line: which parent's task or which delegate's notice is waiting, and which tool to call. It carries none of the task's or the delegate's own words.
- **The harness's `transport`, on its own.** It is the default for `delegates_to` entries that name none, and each entry is covered with the transport it settles on. So changing it reads `changed` when it moves an entry between `a2a` and `native`, and `accepted` when it moves none.
- **Descriptive and tuning fields.** `version`, `description`, `author`, `keywords`, `labels`, `reads`, `sensor_overrides`, and a sensor's `category`, `role` and `tolerance`.
- **Project code.** A script in the project (`bash scripts/wake.sh`, a sensor's `./lint.sh`) is the project's, like `make check`. `ynh trust show` says it is not covered.
- **A file on this host.** A script at an absolute path outside the harness (`/usr/local/bin/format-check.sh`), or one named from the home directory (`~/bin/check.sh`, `$HOME/bin/check.sh` or `${HOME}/bin/check.sh`), is whatever is installed on the machine, not part of the project. `ynh trust show` says it is not covered, and labels it differently from project code.
- **Anything a covered script reaches outside its own folder.** A script that sources `../lib/common.sh`, or runs another script elsewhere, is covered for its own folder only.
- **Tools found on `PATH`.** A command such as `gofmt`, `golangci-lint` or `go` has its command string covered, not the binary.
- **What a skipped link points at**, as above. A skipped script is not silently accepted: it blocks the run (see [Links and other files](#links-and-other-files)).
- **Who wrote it.** The digest is a SHA-256 fingerprint, not a signature: it notices that something changed, and says nothing about where it came from.
- **A sensor overlay given on the command line.** `ynh check --sensor-overlay <json>`, `ynh sensors run --sensor-overlay-json <json>` and `ynh agent run --sensor-overlay <json>` may replace a sensor's `source.command` for one run, after the gate has passed. The overlay's command runs unchecked, and the harness stays `accepted`: it is the caller's own command line, not the harness's content, and whoever can pass it could run the same command in a shell. The gate is there to keep a harness's unreviewed commands from running, not yours ([ynh #1007](https://github.com/eyelock/ynh/issues/1007)).

> **Watch out**: never pass an overlay built from content you have not reviewed (a harness field, a lane file): its command runs with no trust check.

The digest is a review aid, not a sandbox: it tells you when what you reviewed has moved, and the list above is what it cannot tell you.

### Tool lists

Adding a [`tools.deny`](tool-deny.md) entry only narrows a run, so it needs no acceptance. Removing one widens the run, and so does widening an MCP server's `tools.allow`. A digest cannot tell the two directions apart, so these lists are not in it. The trust record keeps them as they were at acceptance, and every gate compares them with the harness.

Compared are the top-level `tools.deny` of the harness, and the `tools` block of every MCP server a run composes, included harnesses' servers among them, in the harness itself and under each profile. A run applies neither an included harness's top-level `tools.deny` nor a native delegate's server lists, so those are not compared. An a2a delegate is a harness of its own, with its own lists in its own record.

| Change since the accept | State |
|---|---|
| A deny entry is removed, at the top level or on a server the run still has | `changed` |
| A deny entry is replaced, such as `Bash` becoming `Bash(git push:*)` | `changed`: entries are compared as exact text, so this counts as a removal, even when the new entry is wider |
| A deny entry is added, or a list is reordered | stays `accepted` |
| A server's `tools.allow` gains an entry, a replacement included | `changed` |
| A server's `tools.allow` is removed or emptied, so the server offers all its tools | `changed` |
| A server's `tools.allow` loses entries but is not empty, or a server with no list gets one | stays `accepted` |
| The server that carried a list is removed | the digest decides |

The refusal names what moved:

```
refusing to run local/tooled: it no longer denies tools it denied when you accepted it on <date>: Bash, deny_me (MCP server probe).
it allows more tools than when you accepted it on <date>: all tools (MCP server probe)
```

`ynh trust show` lists what the harness denies and allows, and `--format json` carries `tools_deny`, `tools_allow`, `tools_deny_removed` and `tools_allow_widened`. For a folder (`ynh trust show <dir>`), the text lists them for each remote include and native delegate shown, with the reason for a changed list; that form's JSON carries the state only. A run applies `tools.allow` on Copilot CLI only ([Tool deny](tool-deny.md#narrowing-one-mcp-server)), but a wider list reads `changed` whichever vendor you run.

Limits:

- **A record from ynh v0.19 or earlier holds no lists.** The harness stays `accepted`, and a removed deny or a wider allow list is not noticed until you accept it again. `ynh trust show` says so.
- **The trust digest does not change** when a deny is removed or an allow list widens, so [`YNH_EXPECT_TRUST_DIGEST`](how-to/build-an-image-that-passes-the-trust-gate.md) alone does not notice it. The record does, the one baked into an image included.
- **An older ynh ignores the lists.** If it writes the trust record, it drops them, and the record then reads as one from before them.

### Content digests

Beside the trust digest, a record keeps one digest for each source of instructions, skills (their scripts and data included), agents, rules and commands: the harness, each include and each native delegate. They never change the trust digest or the harness's state. In the `ynh trust ls` table an accepted harness whose content has changed reads `accepted (content changed)`, with a note below on how to restore it (the JSON `state` stays `accepted`; read `content.state`). `ynh trust show` names each source that changed.

A content digest reads what ynh composes, so it follows every link, to a file or to a folder, whether it leads inside the source or out of it: an edit of the target is a content change. The trust digest's [rule for links](#links-and-other-files) is for scripts, not for this.

A change does narrow the run ([ynh #1251](https://github.com/eyelock/ynh/pull/1251)). Until you accept again:

- a one-shot run, `ynh agent run` and a delegate session open at [permission level](permission-levels.md) `none` with no MCP pre-approval, and a wider `--auto-approve` is narrowed, not refused;
- an interactive run starts as usual, without pre-approval;
- Cursor cannot hold `none`, so a Cursor run that would open at it is refused;
- `ynh check` runs the sensors and prints a notice.

The run prints which sources changed:

```
local/greeter: its content changed since you accepted it on <date> (harness), so it opens at none, with no MCP pre-approval. ynh trust accept local/greeter restores it.
auto-approve: none (content)
```

### What `ynh trust show` prints

Under each hook, MCP server or sensor command that names a script, `ynh trust show` prints one `script:` line:

```
script:  ./tools/lint.sh (covered with its folder tools: 3 file(s), sha256:f49d58b15cc65fee)
script:  scripts/wake.sh (not covered: project code, outside what this digest reads)
script:  /usr/local/bin/format-check.sh (not covered: a file on this host, outside the harness)
script:  ./hooks/z.sh (NOT covered: refused; this blocks a run)
           skipped z.sh: a link that leads outside the harness, not read (this blocks a run)
```

The JSON has the same facts in a `script` object on each executable, hook and MCP server: `path`, `covered`, `folder`, `files`, `skipped` and `digest`.

### When the scheme changes

A record carries the digest scheme it was made under. A harness accepted under an older scheme reads `changed` once even if nothing in it moved, and `ynh trust show` says why: the old acceptance never saw what the new scheme adds. A harness accepted under scheme 3 sees the note about `env_passthrough`, `mcp_manual_approval`, `default_vendor` and the full-length digest; under scheme 2 (command text only), the note about scripts; under the first scheme (sensors only), the note about hooks and MCP servers. Old records are never accepted on your behalf and nothing is carried forward: review, then `ynh trust accept` again.

Scheme 4 also stores the whole SHA-256, `sha256:` and 64 hexadecimal characters, in `trust.json`, the JSON, the image label `dev.ynh.harness.trust-digest` and [`trust.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/trust.schema.json); schemes 1 to 3 kept the first 16. Comparison is always on the full value.

What each event does to a record, with the scheme 4 settings, is in [What invalidates trust](what-invalidates-trust.md).

### When two ynh versions share a home

Every ynh on a machine that uses the same `YNH_HOME` reads the same `trust.json`. A generated launcher runs the `ynh` found first on `PATH`, so a job with its own `PATH`, such as a scheduled one, can run an older install than the one that accepted.

A record made under a newer digest scheme than the running ynh reads is not compared, so the harness is not said to have changed. Its state is `newer-scheme` and it is refused. The gate, `ynh trust show` and `ynh trust ls` say that a newer ynh accepted it, name both schemes and the running binary's path and version, and say to upgrade it or fix `PATH`:

```
Error: refusing to run local/notes: a newer ynh accepted it, under trust digest scheme 5, and this ynh reads up to scheme 4.
This ynh is /opt/homebrew/bin/ynh, version <version>.
Upgrade it, or fix PATH so the newer ynh is found first. Do not accept it again with this one.
```

`--format json` carries the same text in `newer_scheme_note`. An ynh released before this state existed reads a newer record as `changed`, so upgrade that install.

`ynh trust accept` with the older ynh still works, and replaces the newer record with one the newer ynh reads as `changed`. An older ynh that writes `trust.json` for any harness also drops the fields it does not know from every record.

## What a record is keyed by

A record is keyed by the harness's installed id, and it carries the `source` and, for a remote harness, the commit (`sha`) it was accepted from. It counts only while all of these hold: the digest matches, the harness is installed from the same source, and it is at the same commit. A harness that matches the digest but was installed from another source, or is at another commit, reads `changed` with a `moved` reason: `ynh trust show` prints it as a `moved:` line and `--format json` carries it as `moved`, and the [gate](#the-gate) names it in its refusal. Review it and `ynh trust accept` again.

An image's baked record is keyed the same way, by what the image will see. `ynh image <name> --from <source> --trust` from a remote source writes the `--from` source, ref and commit into the image's copy of the harness as its install record, and the baked record names the same source and commit, so `ynh ls` and `ynh trust show` inside the image report where the harness came from and the record reads accepted. A local `--from` folder keeps neither: its path means nothing inside an image, so it reads as `(local)` and its record carries no source. The full-SHA rule is enforced at build time either way. An image of an installed harness (`ynh image <id>`) carries that harness's install record, so its baked record keeps the source and commit.

`ynh uninstall` removes the harness's record, so a harness installed later under the same id starts `unreviewed`. The source and commit check is what keeps a record safe if one is left behind (for instance, by editing `trust.json` or a failed removal, which `ynh uninstall` reports as a warning).

## The gate

### One decision

One function in ynh, `decideTrust` (`cmd/ynh/admission.go`), decides whether a harness may launch
what it declares. Every command that launches something a harness declares asks it first
([ynh #1006](https://github.com/eyelock/ynh/issues/1006)), and some then make
[further checks](#further-checks):

| Command | Refuses with |
|---|---|
| `ynh run` (interactive and one-shot) | `refusing to run` |
| `ynh agent run`, and its `--resume` | `refusing to run` |
| `ynh check` | `refusing to run` |
| `ynh sensors run`, and `ynh baseline --explain` (which runs the sensors; without `--explain` it only reads) | `refusing to run` |
| an A2A delegate session, started by its parent | `delegate <source> of <parent> is installed as <id> but`, then why, such as `not trusted` or `its commands changed since you accepted them` |
| `ynh image <id>` and `ynh image <name> --from <source>` | `refusing to build an image of` |

It lets an installed harness through when its trust state is `accepted` or `no-commands` and every script
[the digest covers](#what-is-covered) could be read. For the same harness and the same trust record, each command gets the same
answer, with one exception: `ynh run` and `ynh agent run` also refuse a harness whose digest is not the one
`YNH_EXPECT_TRUST_DIGEST` names, when it is set ([Environment Variables](reference.md#environment-variables)).
A `--from` source is not installed, so it is judged with no trust record.
`ynh run`, `ynh check`, `ynh sensors run`, `ynh baseline --explain`, `ynh agent run` and `ynh image`
exit 1 with the error code `untrusted`.

What it returns, an **admission**:

| Field | What it holds |
|---|---|
| the harness and its id | the harness as loaded, before a focus or profile reshapes it (the form a record covers); the id is empty for a folder run |
| trust state | `accepted`, `no-commands`, `unreviewed`, `changed`, `newer-scheme` or `unavailable`; none for a folder run, whose own commands are not checked |
| trusted | yes for an installed harness whose record is `accepted` and current, or that is `no-commands`; never for a folder run |
| refusal | the error the command prints, or none when the launch may go ahead |
| record | the trust record the harness's id matched, if any |
| content changed | the sources whose content differs from the record ([ynh #1026](https://github.com/eyelock/ynh/issues/1026)): the harness runs, narrowed to the permission level `none` with no MCP pre-approval (`content` in [Where a level comes from](permission-levels.md#where-a-level-comes-from)) |

A launch that holds no admission from this function is refused (`internal error: a launch path
skipped the trust decision (decideTrust)`), so a path that skipped the decision fails rather than
running unchecked. What the admission unlocks is [one table](#what-follows-trust).

### Further checks

A harness that `decideTrust` lets through can still be refused by the command:

| Command | What it also needs |
|---|---|
| a one-shot run: `ynh run <id> -- "<task>"`, `ynh agent run`, an A2A delegate session | the harness is accepted, even when it is `no-commands`; a folder run, which has no record, needs `--trust` |
| `ynh run` of a harness with a2a delegates | each delegate it names is installed, and `decideTrust` lets it through |
| `ynh image <id>` | the harness is accepted, even when it is `no-commands`, because the image runs one-shot; and every a2a delegate below it, nested ones included, is installed and `accepted` on this machine (`no-commands` is not enough) |
| `ynh image <name> --from <source>` | `--trust`, even when the harness is `no-commands`. With it, the [full-SHA rule](#the-full-sha-rule-and-trust-flags) holds, and every a2a delegate below the harness can be accepted too |

So an unaccepted `no-commands` harness starts with an interactive `ynh run` and is refused an image. For the
delegates of an installed harness, `ynh image` reads each trust state itself (`installedImageTree` in
`cmd/ynh/image_trust.go`) and does not ask `decideTrust`.

### Who is refused

`ynh run`, `ynh agent run` (and its `--resume`), `ynh check`, `ynh sensors run` and `ynh baseline --explain` refuse an **installed** harness, before any vendor starts, unless its record says `accepted` or `no-commands`; a one-shot run (`ynh run <id> -- "<task>"`, a delegate session or `ynh agent run`) of a `no-commands` harness is refused too until it is accepted, because acceptance covers the permission level the run opens at (see below). Refused states are `unreviewed` (never accepted), `changed` (what it executes differs from what you accepted, or you accepted under an older digest scheme) and `unavailable` (an include is not in the cache, so what runs cannot be read in full).

A refusal exits 1 and prints, on stderr (a harness installed from `/home/you/acme`, with a hook, a sensor and two requested workspace folders):

```
Error: refusing to run local/acme: you have not accepted what it executes.
It executes:
  hook before_tool: ./hooks/guard.sh
  sensor lint (command): gofmt -l .
It requests workspace folders:
  ../ynh (resolves to /home/you/ynh)
  ~/code/shared (resolves to /home/you/code/shared)
Review them: ynh trust show local/acme
Then accept:  ynh trust accept local/acme
```

The `It requests workspace folders:` list appears only when the harness requests some, and shows each entry as written and where it resolves to; accepting grants them.

For a `changed` harness the first line says when you accepted it. Longer lists stop after eight entries and point at `ynh trust show`, which lists them all. Under `--format json`, `ynh check`, `ynh baseline --explain` and `ynh sensors run` (which only emits JSON) write the error envelope with code `untrusted`, and `ynh agent run` carries `error_code: "untrusted"` in its result, also with exit code 1 (capabilities `0.11.0`; see [Structured output](cli-structured.md)). A harness whose workspace folders are not allow-listed has them granted by accepting it.

What counts as something to review is the commands (sensors, hooks, MCP servers), the workspace folders, the focuses of delegates and, since scheme 4, the settings that widen what runs: `env_passthrough`, `mcp_manual_approval` and `default_vendor`. A harness that only requests workspace folders is refused until you accept it, like any other: its refusal has no `It executes:` list, only the `It requests workspace folders:` list and the `Review them:` and `Then accept:` lines, and accepting grants the folders. A harness that sets only `env_passthrough`, `mcp_manual_approval` or `default_vendor` and runs no commands is therefore not `no-commands`: it is refused until you accept it, once, and `default_vendor` alone counts. Only a harness with none of these (`no-commands`) runs without acceptance, and only interactively: a one-shot run, which has nobody to approve, opens at the harness's `auto_approve` level (`all` when it declares none) and so needs the harness accepted. `ynh trust show` lists that level, and `ynh trust accept` says it.

Three refusals are not "you have not accepted this":

- **A skipped script blocks the run**, accepted or not (see [Links and other files](#links-and-other-files)). The refusal names the script and the reason and ends in a Fix line: make the file a regular file inside the harness, or add the missing script, then run `ynh trust show`.
- **An include that cannot be read refuses the run.** The refusal says what could not be read and names `ynh update`, which fetches it again.
- **An invalid profile refuses the whole harness.** The digest resolves every profile of a harness, so one that cannot be resolved leaves the set incomplete, and `ynh run` and `ynh check` refuse the harness as a whole, not only that profile. This is intended: a profile nobody can resolve is a profile nobody reviewed.

If the trust record itself cannot be read, the run is refused too.

### The messages as printed

Every way of accepting prints the same verb, `Accepted`, then what was accepted and, in brackets, the route (`accept`, `install --trust`, `run --trust`, `update --trust`, `include --trust`, `image`). An acceptance of an installed harness also says the level it opens at, and every route that accepts a harness then lists [what it unlocks on each vendor](trust-commands.md#output). `ynh image <name> --from <source> --trust` prints its line on stderr, as `Accepted local/<name> (image): <n> command(s), <digest>`, so a `--dry-run` Dockerfile on stdout stays clean; a build that accepts nothing prints nothing:

```
# the digests below are examples: yours is the full 64 hexadecimal characters of your harness
$ ynh trust accept local/acme
Accepted local/acme (accept): 2 command(s), sha256:<64 hex>, opens at all when run unattended
  ...
$ ynh install ./acme --trust
Accepted local/acme (install --trust): 2 command(s), sha256:<64 hex>, opens at all when run unattended
It executes:
  hook before_tool: ./hooks/guard.sh
  sensor lint (command): gofmt -l .
  ...
```

A refusal says which act it refused. The gate says `refusing to run`; an acceptance that cannot go ahead says `refusing to accept`, for example when a remote include of `./dir` cannot be read:

```
$ ynh trust accept ./dir
Error: refusing to accept dir: what its includes execute could not be read in full.
  the harness: include github.com/you/shared is not in the cache, so what it executes cannot be read: resolving github.com/you/shared: not in the include cache
Fetch them by running it with --trust, once each remote include and native delegate is pinned to a full 40-character commit SHA (ynh run <folder> --trust, ynh check <folder> --trust, or ynh agent run --harness <folder> --trust). ynh update takes installed harnesses only.
```

`ynh check` and `ynh run` refuse the same untrusted harness alike: exit 1, error code `untrusted`, the same message, whether the harness is installed or a folder, and including a folder whose remote include cannot be read.

A refusal names each executable by its own kind: `hook <event>`, `MCP server <name>` or `sensor <name> (<field>)`. The note about an acceptance made under an older digest scheme names only the kinds the harness declares, so a harness with only an MCP server reads `the scripts that MCP servers run`, not `sensors`.

Delegates keep their own gate: an A2A delegate that declares commands is refused until you accept it, and workspace grants and Codex's hook trust follow the record. Cursor's Workspace Trust does not: ynh never passes `--trust`, and an `ynh agent run` worker on Cursor needs folders [Cursor already trusts](vendors.md#cursor-workspace-trust). See [Sensors: what a command sensor can reach](sensors.md#what-a-command-sensor-can-reach), [Hooks](hooks.md#codex-hook-trust) and [Workspace Folders](workspace.md).

What the gate does not do: it does not sandbox. It decides whether a run starts, on what you reviewed; it does not limit what an accepted command can reach. An accepted harness's hooks and MCP servers run as you, with your user's permissions: the same files, network and credentials a command you typed in a shell could reach.

## Folder runs

A **folder run** is a run named by a path, not an installed id: `ynh run ./dir`, `ynh check ./dir`, `ynh run --harness-file <file>`, a manifest in the current folder, and `ynh agent run --harness <path>`. A folder has no record: it is yours, and you are looking at it.

"Folder" is not the same as "installed from a folder". `ynh install ./dir` copies nothing: it records a pointer to the folder under `$YNH_HOME` as `local/<name>`, and from then on it is an installed harness like any other: the gate refuses it until you accept it, by its id, whether or not the folder is a Git checkout. Because the installed harness is the folder itself, editing the folder changes the installed harness: it reads `changed` and is refused until you accept it again. Only a run by path is a folder run.

The two share the records of what the folder [brings from other repositories](#what-a-folder-brings-from-other-repositories), in one direction. Accepting `local/<name>`, by `ynh install ./dir --trust`, `ynh trust accept local/<name>`, `ynh update local/<name> --trust` or `ynh include add|update|remove local/<name> <url> --trust`, also records each remote include and native delegate that brings commands, as `ynh trust accept ./dir` would, so a run of the folder by path then needs no further accept. Accepting the folder alone (`ynh trust accept ./dir` or `ynh run ./dir --trust`) records only those: `local/<name>` stays refused until you accept it by its id.

- A **one-shot run** of a folder (`ynh run` with a prompt, `-- "<task>"` or a focus, and every `ynh agent run`, `--resume` included) has nobody to approve and opens at the harness's [permission level](permission-levels.md), so it runs only with `--trust`; without it the run is refused, exit 1, naming `--trust`. An interactive folder run needs no `--trust`. What an `ynh agent run` worker is passed at `all` is in [Permissions](agent.md#permissions-and-auto-approve).
- The folder's **own commands run unchecked**, and ynh says so once on stderr: `ynh: <name> runs from a folder, so its own commands are not trust-checked; the commands it brings from other repositories are.`
- The commands the folder **brings from other repositories** are refused unless accepted: see [below](#what-a-folder-brings-from-other-repositories).
- **A run checks the gate offline.** Without `--trust` it never reaches the network: a remote include or native delegate that is not in the cache is refused, and the Fix line says to run it again with `--trust`, once it is pinned to a full SHA.
- **Fetch and accept them in one step with `--trust`**: `ynh run <dir> --trust`, `ynh check <dir> --trust` and `ynh agent run --harness <dir> --trust` fetch each remote include, under any profile, and each native delegate with the includes it brings, that is missing from the cache, once, then record it as in [the full-SHA rule](#the-full-sha-rule-and-trust-flags). Only an include or native delegate pinned to a full 40-character SHA is fetched, held to the allow-list first; an uncached one at a tag, a branch, a short SHA or no ref is refused and nothing is fetched. The refusal says to pin it and run again with `--trust`; it does not offer `ynh trust accept`, which reads an include from the cache and so cannot help. An include already in the cache is not fetched again. `ynh update <dir>` is not a route: it takes installed ids only. `ynh check <dir>` reaches the network only with `--trust`, so a CI job that only runs sensors can fetch and accept pinned includes itself; without it, an uncached remote include fails before the gate (exit 2) and the refusal says to fetch it with `--trust`.
- **Review them first with `ynh trust show <dir>`**, which lists each remote include and native delegate that brings commands with its key, ref, commit SHA (when pinned to a full SHA), state (`unreviewed`, `accepted` or `changed`) and the commands it executes, in text or with `--format json`. The text also lists the tools its servers deny and allow, and says when a removed deny or a wider allow list is why it changed ([Tool lists](#tool-lists)). The JSON (`{harness, includes[]}`, published as [trust-show-folder.schema.json](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/trust-show-folder.schema.json)) carries neither. It changes nothing, and refuses an include that is not in the cache as the gate does.
- **Or accept them by hand with `ynh trust accept <dir>`**, once they are in the cache, which records each remote include and native delegate listed and prints how many commands. An include or native delegate entry that floats is accepted at the commit it is at now, which is recorded and printed ([the full-SHA rule](#the-full-sha-rule-and-trust-flags)). With none to accept it says so. A folder run gets none of the [grants that follow trust](#what-follows-trust): ynh adds no approval for its MCP tools by name, and `ynh agent run --auto-approve` is refused. Its [permission level](permission-levels.md) still applies: a one-shot `ynh run` with `--trust` at `all`, the default, starts the vendor with everything approved, and on Copilot that includes the MCP tools.
- A script the digest could not read in full blocks the run of a folder that brings it, exactly as it blocks an installed harness.

### What a folder brings from other repositories

A folder's own files are yours: its manifest, its local includes, the includes of its own repository and the delegates inside its own tree. Everything else that executes needs accepting:

- **Remote includes.** A Git include of another repository, at any depth, **under every profile**: the folder's own profiles and those of each included harness, whether or not this run selects them.
- **Native delegates**, whose MCP servers run inside your session. A delegate from another repository needs accepting for the MCP servers it carries. Any delegate, including one inside the folder's own tree and one that another delegate declares, needs accepting for the remote includes it brings.

Each one that brings commands has a record of its own over its own commands. A remote include's is keyed by repository, subpath and ref. A native delegate's key starts `delegate:` and also names the profile or focus its entry selects. So a record means the same to every folder that brings that source, and accepting one folder never changes another's. A source whose commands cannot be read is refused. A `--harness-file` run names no folder for `ynh trust accept` to read, so its refusal says to run it with `--trust`. For an installed harness the Fix line names `ynh update`; for a folder run it names `--trust`, because `ynh update` takes installed ids only.

An `a2a` delegate is a session of its own, accepted as a harness of its own ([Trust a delegate](how-to/trust-a-delegate.md)).

## The full-SHA rule and trust flags

One rule covers every way of accepting: `ynh trust accept`, `ynh install --trust`, `ynh run <dir> --trust`, and `--trust` on `ynh update` and `ynh include`. **What an acceptance covers is a commit that cannot move.** `--trust` accepts in the same step as the action, with no review in between, so it requires it: everything that runs must be pinned to a full SHA, the harness's own `--ref` for a Git or registry install, every remote include that brings commands and every native delegate entry from another repository; for `--trust` this covers everything a harness brings, at any depth, wherever it was installed or built from: the includes under every profile, of the harness and of each harness it includes, and what each delegate includes or declares. A source already in the cache is judged like any other. `ynh trust accept` is the review itself, so it accepts what you have just read, at the commit it is at now. The harness's own ref may float: it is accepted at the exact commit that was installed (the `sha` in its `installed.json`), and a branch or tag that later moves reads as `changed`. A remote include or native delegate entry that floats (no ref, a branch, a tag) is accepted too, and its exact commit is recorded in the trust record's `floating` list and printed. The one thing `ynh trust accept` refuses is an install that recorded no full commit SHA, since it has no commit to record: reinstall at one. A harness installed from a folder needs no Git checkout. If what an entry brings later changes, the digest differs and the harness reads `changed`.

**In CI**, do not call `ynh trust accept`, which is for a person who has reviewed: pin the refs, then install with `ynh install <source> --ref <40-character SHA> --trust`, or run a folder with `ynh run <dir> --trust`. Both refuse what floats and record how they were accepted.

A **full SHA** is a 40-character commit hash. A tag, a branch, a short SHA or no ref at all is not one: each can name another commit tomorrow, so an acceptance of it would cover code you never saw. `--trust` (not `ynh trust accept`) is refused, with the reason named, unless the harness's own ref (for a Git or registry install) and the ref of every remote include that brings commands is a full SHA. A local folder is your own files and needs no pin for them, but its remote includes still do. A native delegate entry is judged like an include of the same source: its ref must be a full SHA, whether its `git` is a URL or a path to another repository. Only an entry that names the harness's own repository (`.` or `./sub`) is exempt. The `--trust` refusal ends with the way out: pin it. The refusal of `ynh trust accept` for an install with no recorded commit ends with its own line, the reinstall:

```
Error: --trust refuses to accept this install: it is not pinned to a full commit SHA, so what runs could change under the acceptance:
  /home/you/inc//@main: "main" is a tag or branch, which can move
Pin it to a 40-character commit SHA and try again. Acceptance is a step for a person who has reviewed what runs, and it covers only a commit that cannot move
```

```
Error: ynh trust accept refuses to accept github.com/acme/acme/acme: it is not pinned to a full commit SHA, so what runs could change under the acceptance:
  the commit installed: its install record holds no full commit SHA
Pin it to a 40-character commit SHA: reinstall at one, for example 'ynh install github.com/acme/acme --ref <40-character SHA>', then run 'ynh trust accept github.com/acme/acme/acme' again
```

| Route | What it accepts | When the pin is checked |
|---|---|---|
| `ynh install <git-or-registry-source> --ref <sha> --trust` | the harness just installed | the ref before anything is cloned; the native delegate entries and the includes once fetched, before anything is written |
| `ynh install ./dir --trust` | the harness just installed from a folder, as `local/<name>` (no `--ref`: a folder has none), and the records of what it brings from other repositories, which are shared with a run of the folder | before anything is written: its remote includes and its native delegate entries from another repository |
| `ynh image <name> --from <source> --trust` (with `--ref <sha>` for a remote source) | the harness built into the image, baked as a record with `via: image` | before the image is built: the source's own ref, its remote includes' refs and its native delegate entries' refs, after the includes and native delegates are fetched |
| `ynh run <dir> --trust`, `ynh agent run --harness <dir> --trust` | what a folder run brings from other repositories | before the run launches: the remote includes and the native delegate entries (the entries the folder declares are refused before anything is fetched) |
| `ynh update local/<name> --trust`, for a harness installed from a folder | the harness again, after the update | before anything is fetched |
| `ynh include add local/<name> <url> --trust` (with `--replace` too), `ynh include update local/<name> <url> --trust` and `ynh include remove local/<name> <url> --trust`, for a harness installed from a folder | the harness again, after the change | as the change would leave it, judged before the change is written (the include is fetched first, since what it brings is only known then); a refusal writes nothing, so nothing is changed |

Before it decides, `ynh install --trust` and `ynh image --from --trust` also fetch each native delegate, at any depth, with what it includes, so neither needs the cache filled first. As on a folder run, what is not cached is fetched only when it is pinned to a full SHA and the allow-list permits its source; anything else is refused.

The same two commands fetch what the profiles of included harnesses add, because the gate reads every profile. Such an include that is not cached is fetched only when it is pinned to a full SHA; otherwise the refusal says to pin it.

Notes on the routes:

- `ynh run --trust` is ynh's own flag. It is not passed on to Cursor, and a person's own `ynh run` on Cursor never passes `--trust`. In an interactive session Cursor asks for Workspace Trust itself. A run that ynh passes `--force` (a one-shot run, [`--resume` with a focus](vendors.md#cursor-workspace-trust) included) would skip that question, so ynh asks Cursor first and refuses a folder, added ones included, that it does not already trust. `ynh agent run` on Cursor passes no `--trust` either, and ynh asks Cursor about its folders before the worker starts, at every `--auto-approve` level. A [Cursor delegate](delegates-reference.md#where-a-cursor-delegate-works-v0-20-0) is such a one-shot run in its parent's folder: in a folder Cursor does not trust its delegation ends `failed`, naming the folder.
- An **installed harness never takes `--trust` at run time**: it is refused, with the commands that do accept it (`ynh trust accept <harness>`, or `ynh install --trust`). A run-time `--trust` that you type from habit would otherwise accept whatever the harness had become.
- `include add --trust`, `include update --trust` and `include remove --trust` build the harness as it would be after the change, in memory, and judge that before writing anything. What an include brings is only known once it is fetched, so `include add` and `include update` fetch it first. If something is unpinned, or the includes cannot be read in full, the call is refused with the reason and nothing is written: the harness's manifest and its trust record are exactly as they were, and nothing is printed as done.
  The refusal names a way out that works on a harness left unchanged: pin each remote include to a full SHA and run it again with `--trust`, or make the change without `--trust` and then run `ynh trust accept <harness>`, which accepts an include that floats at the commit installed now. For an include that cannot be read in full it says to make the change without `--trust`, run `ynh update <harness>` to fetch the includes, and then `ynh trust accept <harness>`; `ynh update` has nothing to fetch before the change is made.
- `include remove` changes what the harness executes, so an accepted harness reads `changed` afterwards. Without `--trust` it says so ("no longer trusted") and names `ynh trust show` and `ynh trust accept`. With `--trust` it records the new digest as accepted, under the same full-SHA rule as the other routes: what stays in the harness must be pinned.
- `--trust` is for an installed id on `update` and `include`, not a path.

### Without `--trust`

`ynh update` and `ynh include` print, when the change moved what an accepted harness executes, that it is **no longer trusted**, with `ynh trust show <harness>` and `ynh trust accept <harness>` to review and accept. Until you accept, the gate refuses it.

### How an acceptance was made

A trust record carries `via`: `accept` (`ynh trust accept`), `install --trust`, `run --trust`, `update --trust` or `include --trust`. A further value, `image`, is written by [`ynh image`](#ynh-image) into the record it bakes. `ynh trust show` and `ynh trust` print it, and `--format json` carries it as `accepted_via`. It records how you accepted, not what was safe: an acceptance by `--trust` is as strong as the pins it required.

## A parent and its a2a delegates

An a2a delegate is its own harness with its own record. Accepting a parent, with `ynh trust accept`,
`ynh install --trust` or `ynh run <folder> --trust`, accepts the whole tree of its a2a delegates, nested
ones included, each with its own record at the commit it is installed at: a change to one re-gates only
it. `ynh trust show <parent>` first lists each one, with the level it opens at and what it runs, and the
acceptance is all or nothing: if any delegate cannot be accepted, nothing is recorded, the parent
included. `ynh trust ls` shows a delegate accepted this way as `with <parent>`. Native delegates are part
of the parent's own review.

Installing a delegate never replaces an install from another source. If a harness is already installed
under the delegate's id from another folder, repository or path, the acceptance is refused, the error
names both sources and nothing is recorded. An install of the same name under another id stays, and so
does its launcher: run the delegate by its id.

Nor does it move an install back. An install from the same repository and path is replaced only by a
commit that has the installed one in its history. An older commit, or one on another line of history,
is refused, as is an install with no recorded commit or a history ynh cannot fetch. The error says
which, and nothing is recorded. To tell, ynh fetches the new commit's history from the repository. `ynh install` run by you replaces an install as before, at any commit.

A delegate earlier in the tree may already have been installed when a later one is refused. It is
installed but not accepted.

## What follows trust

Some approvals let a run act without asking you. ynh gives them only to a harness that passed the gate as **trusted**: installed, and accepted or with nothing to accept. A [content change](#content-digests) withholds the MCP pre-approval until you accept again. A harness run from a folder is never trusted, because the gate does not check its own commands. Every approval below is read from one table in the code (`grantsFor`), which takes the decision of the gate and the vendor the run starts, so no approval is decided anywhere else; a test holds this table to it.

For a trusted harness, on a one-shot run (an interactive run approves nothing in advance). The table is for a harness that does not set `mcp_manual_approval`; the paragraph below says what setting it changes:

| Grant | Claude Code | Codex | Copilot | Cursor | OpenCode |
|---|---|---|---|---|---|
| Own MCP tools on a one-shot run | granted | granted | granted | by level | by level |
| One-shot run approves every tool | - | - | granted | - | - |
| `ynh agent run --auto-approve` | granted | granted | granted | granted | granted |
| Workspace folders | granted | granted | granted | granted | granted |
| Codex hooks and project trust | - | granted | - | - | - |

The same rule covers the workers of `ynh agent run` on every backend, decided for the backend that runs (a resumed session's, not the flag's). `granted` is given to a trusted harness; `by level` means that ynh has no approval by name for that vendor, so the run's [permission level](permission-levels.md#what-each-vendor-is-passed) alone decides: at `all`, the default, ynh passes the vendor's setting that approves everything, and OpenCode called the tool ([what was run](mcp.md#mcp-manual-approval-at-each-level)). OpenCode below `all`, and Cursor at any level, were not run; `-` means the grant is not one that vendor has. Claude Code's grant is `--allowedTools=mcp__plugin_<harness>_<server>` for each server the harness declares, on a run you start directly as well as on a delegate's. A Copilot one-shot run at level `all` approves every tool (`--allow-all-tools`), so its own MCP tools are covered by that grant; at `edits` or `none` it does not. A one-shot run of an installed harness you have not accepted, or of a folder without `--trust`, is refused before launch on every vendor (exit 1). With `--trust`, a folder's one-shot Copilot run at `all` passes `--allow-all-tools` too: that is how Copilot runs at that level, not a grant that follows trust. A harness that sets `mcp_manual_approval`, at the top level or in the profile that runs, gets no MCP approval by name from ynh on Claude Code or Codex, the two vendors where ynh gives one. That changes a one-shot run only below [level `all`](permission-levels.md): the vendor refuses the tool, since nobody is there to answer. At `all`, the default, the setting stops nothing: the vendor is started with its setting that approves everything, and the tool is called with the setting on or off ([what was run](mcp.md#mcp-manual-approval-at-each-level)). An `ynh agent run` worker with the setting on is started that way only with `--auto-approve all` ([Permissions](agent.md#permissions-and-auto-approve)). A run from a folder gets none of these grants: `ynh agent run --auto-approve` is refused (exit 1, error code `untrusted`), and on Codex, when there are MCP servers to approve, ynh says once on stderr that they are not pre-approved. What the vendor then does depends on the run. An interactive run asks you. A one-shot run, which needs `--trust`, opens at its [permission level](permission-levels.md#what-each-vendor-is-passed): at `all`, the default, the vendor is started with its setting that approves everything (`--permission-mode bypassPermissions` on Claude Code, `--dangerously-bypass-approvals-and-sandbox` on Codex, `--allow-all-tools` on Copilot), so it does not ask; `--auto-approve none`, or `edits` where the vendor can hold it, narrows a `ynh run`. An `ynh agent run` worker of a folder at `all` is passed no permission flag ([Permissions](agent.md#permissions-and-auto-approve)). Not run live: a Codex folder run at `all` calling an MCP tool that ynh did not approve.

An installed harness you have not accepted is refused by the gate before any of this is reached, so in practice the case that gets none is the folder run. A run with no `--harness` runs no harness commands, so `--auto-approve` there is your own grant. Every vendor's row is in [What an accepted harness gets, by vendor](trust-by-vendor.md). See also [MCP Servers](mcp.md), [Agent Loop](agent.md) and [Vendors](vendors.md).

Every command that accepts a harness (`trust accept`, `install --trust`, `update --trust`, `include --trust`, `image --from --trust`) prints this table's rows for each vendor right after its `Accepted` line, and `trust accept --format json` carries them as `unlocks`; see [Output](trust-commands.md#output). A folder run's `--trust` prints that it unlocks none of them.

A one-shot run of a folder harness without `--trust`, as ynh prints it (`ynh run ./acme -v copilot -- "<task>"`; the same on every vendor):

```
ynh: acme runs from a folder, so its own commands are not trust-checked; the commands it brings from other repositories are.
Error: refusing to run acme one-shot from a folder: it opens at all with nobody to approve, and a folder is not trust-checked.
Run it with --trust (its remote includes, a2a delegates and native delegates from other repositories must be pinned at a full SHA), or install it and accept it (ynh install <folder>, then ynh trust accept local/acme).
```

The same run with `--trust` starts Copilot, with `--allow-all-tools`:

```
ynh: acme runs from a folder, so its own commands are not trust-checked; the commands it brings from other repositories are.
auto-approve: all (default)
Launching copilot...
```

<!-- Both checked 2026-12-29 on a build of develop at b6d1c3a2, with a stand-in copilot that prints its arguments. What a folder's one-shot run with --trust passes at each level checked 2026-12-29 on a build of develop at 2d64a52b, on a harness with one MCP server, with stand-ins for claude, codex and copilot; Cursor and OpenCode did not reach a launch. -->

`--auto-approve` on a folder harness, as `ynh agent run --harness <folder> --trust --auto-approve edits` prints it (without `--trust` the run is refused first, as a one-shot run from a folder):

```
ynh: acme runs from a folder, so its own commands are not trust-checked; the commands it brings from other repositories are.
Error: refusing --auto-approve edits: acme runs from a folder, which is not trust-checked, so nothing it executes is vouched for.
Install it and accept what it executes (ynh install <folder>, ynh trust accept local/<name>), or run without --auto-approve.
```

## What invalidates trust, and how to accept again

[What invalidates trust](what-invalidates-trust.md) is the full table: each change to a harness, a
delegate, a folder run or an image, the state it leaves and what restores it. This one adds how the
gate's own cases are accepted on [CI](how-to/run-a-harness-on-ci.md) and in an image:

| What happens | Run refused? | How to accept again | CI | Image |
|---|---|---|---|---|
| A launching command ([the list above](#one-decision)) is used on a harness you have not accepted | yes, with exit 1; a `no-commands` harness only where a [further check](#further-checks) needs it accepted | `ynh trust show <id>`, then `ynh trust accept <id>` | `ynh install <url> --ref <sha> --trust` | `ynh image <id>` after accepting, or `ynh image --from <source> --ref <sha> --trust` |
| Something a folder brings from another repository changes | the folder run, until it is accepted | `ynh trust accept <dir>`, or accepting the folder's install `local/<name>`, which writes the same records ([Folder runs](#folder-runs)) | `ynh run <dir> --trust` or `ynh agent run --harness <dir> --trust`, with the includes at full SHAs | the include's records are baked with the harness |
| A trusted harness runs one-shot | no: its own MCP tools are pre-approved on Claude Code, on Codex and, at level `all`, on Copilot; on Cursor and OpenCode the level alone decides ([What follows trust](#what-follows-trust)) | n/a | n/a | the baked record makes it trusted inside the image |
| `mcp_manual_approval` is set | no, once you have accepted the setting: ynh pre-approves none of its MCP tools by name on Claude Code or Codex. A one-shot run at level `all`, the default, still approves every tool; below `all` the vendor refuses them ([at each level](mcp.md#mcp-manual-approval-at-each-level)) | n/a | n/a | n/a |

## `ynh image`

`ynh image <name>` applies the same gate as a run, then [further checks](#further-checks) of its own. An installed harness that is unreviewed, changed, newer-scheme or unavailable, or that carries a script the digest could not read, is refused. For an unreviewed or changed one the refusal has the same list and the same `Review them` and `Then accept` lines as a run's, worded as a build (a `newer-scheme` one has neither, only [the newer-ynh message](#when-two-ynh-versions-share-a-home)):

```
Error: refusing to build an image of local/acme: you have not accepted what it executes.
It executes:
  hook before_tool: ./hooks/guard.sh
  sensor lint (command): gofmt -l .
It requests workspace folders:
  ../ynh (resolves to /home/you/ynh)
  ~/code/shared (resolves to /home/you/code/shared)
Review them: ynh trust show local/acme
Then accept:  ynh trust accept local/acme
```

An accepted harness is built, and the image **bakes the accepted record**: the trust record, with `via` set to `image`, is written as `trust.json` in the image's home, keyed `local/<name>`, the id the image's entrypoint runs the harness under, so the run inside the image passes its own gate. The image carries the label `dev.ynh.harness.trust-digest` with the digest; to make a start fail unless the digest is the one you expect, pass it as `docker run -e YNH_EXPECT_TRUST_DIGEST=<digest>` ([Docker: Image Metadata](docker.md#image-metadata)), which needs ynh v0.19.0 or later [in the image](#inspecting-an-image). The record bakes the content digests too, so a later layer that changes instructions or skills narrows the run as [above](#content-digests). A harness that executes nothing is no exception: the image runs one-shot, and a one-shot run needs the harness accepted (it opens at the harness's `auto_approve` level), so building its image without an acceptance is refused, naming `ynh trust accept <id>`. Accepted on the host, it bakes the record like any other.

An image runs the ynh of its base. **Build on a base with ynh v0.19.0 or later:** a v0.18 base cannot match a scheme 4 record and refuses to run the harness, and a record baked by ynh v0.18 is refused by a v0.19.0 base, so rebuild both together. The gate that checks the baked record arrived in ynh 0.18.0. A build that bakes a record, an installed harness's or a `--from` one, asks the built image's own `ynh trust show` before it tags the image, and fails, naming both versions, unless that ynh reads the harness as accepted: so a base with another digest scheme, or with no gate at all, fails the build whether it was cached or pulled, with a version label or without. A dry run builds no image. When its base image is already pulled and its `dev.ynh.version` label names a release older than 0.18.0, a dry run that bakes a record warns on stderr that the image would run the harness with no trust check; pass `--base <image>` to build on a newer ynh image.

### `ynh image --from`

`ynh image <name> --from <source>` builds from a Git URL or a local path rather than an installed harness, so nothing has accepted it yet. A harness with hooks, MCP servers, sensors, workspace folders or settings to accept (`env_passthrough`, `mcp_manual_approval`, `default_vendor`) is refused at build time, with exit 1, the `untrusted` error code and a `Fix:` line naming `--trust`; a harness with nothing to accept is refused too, naming `--trust`, because the image runs one-shot and needs an acceptance baked in.

`--trust` accepts what the source executes and bakes the record, with `via` set to `image`, as above, so the image's start passes its gate. It follows the full-SHA rule of `ynh install --trust`: a remote source must be pinned with `--ref` at a 40-character commit SHA, and so must every remote include that brings commands and every native delegate entry from a remote source or another repository, or the build is refused, naming what floats (a tag, a branch, a short SHA or no ref). A local folder is your own files and needs no pin; its remote includes still do.

```bash
ynh image acme --from github.com/org/acme --ref 0123456789abcdef0123456789abcdef01234567 --trust
```

A refusal for a floating source or include ends with a `Fix:` line that names the pin: `--ref <40-character commit SHA>` for the source, or the include's own ref in the manifest. For a local folder, pin the include and build again. For a Git source the manifest is the one at the `--ref` commit, so building again with the same `--ref` reads the same floating includes: commit the pins, then build with `--ref` at the new commit's SHA. It never points at `ynh trust accept`, because a `--from` build has nothing installed to accept.

`--trust` is only valid with `--from`; an installed harness is accepted with `ynh trust accept`. `--ref` is likewise `--from` only, and not valid for a local folder. A baked record is the host's acceptance carried to where the harness runs; it is not a fresh review. That is the policy: **the image carries the build host's acceptance, and the host that runs the image is never asked**, whatever vendor the image runs.

### Inspecting an image

An image's baked record is the acceptance of the host that built it. The host that runs the image is never asked, and need not be: an image runs without any step on the running host. The running host can look first:

```bash
ynh trust show --image acme/reviewer:1.0           # the labels, nothing starts
ynh trust show --image acme/reviewer:1.0 --full    # and what the image executes
```

`ynh trust show --image <ref>` reads the image's labels with `docker image inspect`: the harness, its trust digest, its content digest (one digest over the per-source content digests the build host recorded), how it was accepted (`trust-via`), its source and its commit. It never pulls the image (it must be present) and starts no container. A label the image does not carry, such as one on an image built before the label existed, reads `not set`. With `--format json` the output has [its own schema](https://github.com/eyelock/ynh/blob/develop/docs/schema/cli/trust-show-image.schema.json), and a missing label is `null`.

`--full` also runs the image's own `ynh trust show local/<name>` in a container started with `--network none`, no mounts and the entrypoint replaced, and prints what the image executes: its commands, hooks and MCP servers, with the record it carries (how it was accepted and when) and the level it opens at; an image built by a ynh that bakes the a2a delegate tree ([ynh #1058](https://github.com/eyelock/ynh/issues/1058)) lists each delegate's record and level too, and one built before that lists the parent's alone. It needs ynh and Docker on the inspecting host.

Run on 2027-01-01, with ynh at `develop` [b3c1afc8](https://github.com/eyelock/ynh/commit/b3c1afc8), on an image of a parent with one `a2a` delegate, built on the base `ghcr.io/eyelock/ynh:0.19.5`: `--full` listed the delegate as `accepted`, with its hook and `opens at edits when run unattended (entry)`, the level its `delegates_to` entry sets.

The labels are the build host's, and the image's own gate never reads them. They tell you what the image says it carries, not what it will run; `--full` shows what it will run.

The running host can also demand a digest: with `YNH_EXPECT_TRUST_DIGEST` set, the ynh in the image compares the digest it computes at start, not the label, with that value, in addition to the baked record, and refuses to start on a difference or on a value that is not a full `sha256:` digest. An empty value counts as unset.

That check is in the image's ynh from v0.19.0. An older one ignores the variable, prints no warning and starts, whichever ynh the running host has. The image's `dev.ynh.version` label says which it carries: `docker image inspect --format '{{ index .Config.Labels "dev.ynh.version" }}' <image>`. The steps are in [Inspect an image before you run it](how-to/build-an-image-that-passes-the-trust-gate.md#inspect-an-image-before-you-run-it) and [Pin the digest at run time](how-to/build-an-image-that-passes-the-trust-gate.md#pin-the-digest-at-run-time).

ynh does not check who built or pushed an image. That stays with your registry's signing and with naming the image by its image digest (`<repository>@sha256:<64 hex>`).

## Related

- [What invalidates trust](what-invalidates-trust.md): each event that makes ynh ask again, and what restores trust.
- [Sensors](sensors.md#what-a-command-sensor-can-reach), [Hooks](hooks.md), [MCP Servers](mcp.md) and [Workspace Folders](workspace.md): what else follows the record.
- [Delegate Sessions](delegate-sessions.md): the delegate gate.
