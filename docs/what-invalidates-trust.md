<!-- Reference. The auto_approve row and the CI section's fresh-home row checked 2026-12-29 on a build of develop at b6d1c3a2; the transport row and the two settings rows under 'What does not invalidate trust' on 2026-12-29 at 2d64a52b; the two tool-list rows under 'The harness' on 2026-12-29 on a build of develop at a916ff28 with ynh #1503. Each other row was produced live on a build of ynh v0.18.0 (develop) in a scratch YNH_HOME, 2026-11-27; the upgrade row with an acceptance made by ynh v0.17.2. -->

# What Invalidates Trust

Each event that makes ynh refuse a harness it ran before, what you see, and the command that lets it run
again. `ynh trust` prints the state; a refusal exits 1 before any vendor or sensor starts, with the
JSON error code `untrusted`. The steps are in
[Accept a harness again after it changes](how-to/accept-a-harness-again.md).

## The harness

| Event | State | What you see | What restores trust |
|---|---|---|---|
| Installed, never accepted | `unreviewed` | `refusing to run <id>: you have not accepted what it executes.`, then the list, `Review them:` and `Then accept:` | `ynh trust show <id>`, then `ynh trust accept <id>` |
| Installed, only asks for workspace folders, never accepted | `unreviewed` | `refusing to run <id>: you have not accepted what it asks for.`, then `It requests workspace folders:` | the same |
| A hook, MCP server or sensor is added, removed or changed | `changed` | `refusing to run <id>: what it executes or its settings differ from what you accepted on <date>.` | the same |
| A script that a hook, MCP server or sensor runs changes, with the command text the same | `changed` | the same | the same |
| A workspace folder it asks for, its launch focus prompt, or a delegate's focus prompt changes | `changed` | the same | the same |
| A folder you installed with `ynh install ./<folder>` is edited in any of the ways above | `changed` | the same | the same |
| `ynh update <id>` moves a Git harness to a new commit, whatever changed in it | `changed` | `refusing to run <id>: your acceptance on <date> does not cover it: it was accepted at commit <old>, and is now at <new>.`; `ynh trust show` adds a `moved:` line | `ynh trust show <id>`, then `ynh trust accept <id>` |
| `ynh update <id>` brings any of the changes above | `changed` | at the update: `<id> is no longer trusted: what it executes changed since you accepted it on <date>, so ynh run, ynh agent run and ynh check refuse it.` | the same |
| `ynh include add`, `include update` or `include remove` changes what runs | `changed` | at the change: the same `is no longer trusted` message | `ynh trust show <id>`, then `ynh trust accept <id>`; for a harness installed from a folder, the same command with `--trust` accepts in one step, as long as every remote include that stays is pinned to a full SHA (`include remove --trust` too) |
| The harness is uninstalled and installed again | `unreviewed`: uninstalling removes its record | the `unreviewed` refusal of the first rows: `refusing to run <id>: you have not accepted what it executes.` (or `what it asks for.`) | `ynh trust show <id>`, then `ynh trust accept <id>` |
| The harness was accepted with ynh v0.17 or earlier, and ynh is now v0.18.0 or later | `changed` | the `changed` refusal, then `Your acceptance predates the digest covering the contents of the scripts ...` | `ynh trust show <id>`, then `ynh trust accept <id>` |
| `env_passthrough` changes, at the top level or in a profile (digest scheme 4) | `changed` | the `changed` refusal | `ynh trust show <id>`, then `ynh trust accept <id>` |
| A harness that runs no commands first sets `env_passthrough`, `mcp_manual_approval` or `default_vendor` (digest scheme 4) | `unreviewed`, never `no-commands`: these settings count as something to review, so it is refused until accepted once | the `unreviewed` refusal | `ynh trust show <id>`, then `ynh trust accept <id>` |
| `mcp_manual_approval` changes, at the top level or in a profile (scheme 4) | `changed` | the same | the same |
| The harness's own `default_vendor` changes (scheme 4) | `changed` | the same | the same |
| A `tools.deny` entry is removed or replaced, at the top level or on an MCP server ([tool lists](trust.md#tool-lists)) | `changed` | `refusing to run <id>: it no longer denies tools it denied when you accepted it on <date>: <tools>.` | `ynh trust show <id>`, then `ynh trust accept <id>` |
| An MCP server's `tools.allow` gains or replaces an entry, or is removed or emptied | `changed` | `refusing to run <id>: it allows more tools than when you accepted it on <date>: <tools>.` | the same |
| `auto_approve` is declared, changed or removed, on the harness or on a `delegates_to` entry | `changed` | the same | the same |
| `transport` changes, on the harness or on a `delegates_to` entry, and moves an entry between `a2a` and `native` | `changed` | the same | the same |
| The harness was accepted under digest scheme 3 (ynh v0.18), and ynh is now at scheme 4 (v0.19.0) | `changed` once, with a note | the `changed` refusal, then a note about `env_passthrough`, `mcp_manual_approval`, `default_vendor` and the full-length digest | the same |
| An older ynh sharing `YNH_HOME` reads a record made under a newer digest scheme | `newer-scheme` | `refusing to run <id>: a newer ynh accepted it, ...` | upgrade that ynh or fix `PATH`; do not accept again ([two versions sharing a home](trust.md#when-two-ynh-versions-share-a-home)) |
| A harness that runs no commands but declares `default_vendor` was never accepted, and ynh is upgraded from v0.18 to v0.19.0 | `unreviewed` | the `unreviewed` refusal | the same |
| An include is missing from ynh's cache | `unavailable` | `refusing to run <id>: <id> cannot be reviewed yet: what it executes could not be read in full.` | `ynh update <id>` |
| A script is a link that leads outside the harness, or a covered script is missing | refused, accepted or not | `a script its commands run cannot be read in full, so what runs cannot be reviewed:` and a `Fix:` line | make it a regular file inside the harness, as the `Fix:` line says; accepting does not help |

## What does not invalidate trust

| Event | State |
|---|---|
| Instructions, skills, agents, rules or commands change, in the harness, an include or a native delegate | stays `accepted`, and runs [without its approvals](#content-changes) until accepted again |
| `default_model`, `default_effort`, `default_memory`, `default_context`, `model_tiers`, the `agent` limits, `mcp_isolation`, `on_live`, `delegate_questions` or `idle_nudge` changes, or the `model`, `effort` or `context` of a `delegates_to` entry | stays `accepted` ([what the digest leaves out](trust.md#what-the-digest-leaves-out)) |
| A `tools.deny` entry is added, a `tools.allow` list loses entries but stays non-empty, a server with no `tools.allow` gets one, or a tool list is reordered | stays `accepted` |
| A deny is removed or an allow list widens, and the harness was accepted with ynh v0.19 or earlier | stays `accepted`, until accepted again ([tool lists](trust.md#tool-lists)) |
| `version`, `description`, `author`, `keywords`, `labels`, `reads`, `sensor_overrides`, or a sensor's `category`, `role` or `tolerance` changes in the manifest | stays `accepted` |
| A run is given `-v <vendor>` or `YNH_VENDOR` | stays `accepted` |
| Project code a hook or sensor runs changes, such as `scripts/wake.sh` or a sensor's `./lint.sh` | stays `accepted` |
| A program found on `PATH` changes, such as `gofmt` or a package `npx` downloads | stays `accepted` |

## Content changes

A content change never refuses a run, except on Cursor when the run would open at `none`, which Cursor
cannot hold. A one-shot run, `ynh agent run` and a delegate session open at `none` with no MCP
pre-approval; an interactive run loses only pre-approval. The run names what changed, `ynh trust ls`
shows an accepted harness as `accepted (content changed)`, and `ynh trust accept <id>` restores it. See [Content digests](trust.md#content-digests).

## Delegates

| Event | Whose run is refused | What you see | What restores trust |
|---|---|---|---|
| An `a2a` delegate is not installed | the parent's | `delegate <source> of <parent> is not installed`, and the `Run:` line with the install command | `ynh install <source> --ref <ref>`, then `ynh trust accept <id>` |
| An `a2a` delegate is installed, never accepted | the parent's | `delegate <source> of <parent> is installed as <id> but not trusted` | `ynh trust show <id>`, then `ynh trust accept <id>` |
| An `a2a` delegate's commands change | the parent's | `delegate <source> of <parent> is installed as <id> but its commands changed since you accepted them` | the same |
| A `native` delegate's MCP servers change | the parent's, as `changed` | the `changed` refusal; the list names the server `of delegate <name>` | `ynh trust accept <parent>` |

## Runs from a folder

A folder run (`ynh run ./<folder>`, `ynh agent run --harness ./<folder>`) does not check the folder's
own commands. It checks the commands it [brings from other repositories](trust.md#what-a-folder-brings-from-other-repositories), through remote
includes and native delegates:

| Event | What you see | What restores trust |
|---|---|---|
| A remote include or native delegate is not in the cache | `refusing to run <name>: what its includes execute could not be read in full.`, and `Fetch them by running it with --trust ...` | `ynh run ./<folder> --trust`, with each remote include and native delegate pinned to a full commit SHA |
| A remote include is in the cache, or a native delegate brings commands, never accepted | `refusing to run <name>: it brings commands from other repositories that you have not accepted:`, and `Accept them for this folder: ynh trust accept <folder>` | `ynh trust accept <folder>`, or `ynh run ./<folder> --trust` |
| A one-shot run of the folder (`ynh run ./<folder> -- "<task>"`, or a prompt or focus; or any `ynh agent run --harness ./<folder>`) without `--trust` | `refusing to run <name> one-shot from a folder: it opens at all with nobody to approve, and a folder is not trust-checked.` | `ynh run ./<folder> --trust` or `ynh agent run --harness ./<folder> --trust` (with the run's task or focus), with each remote include and delegate pinned to a full commit SHA; or install the folder, `ynh trust accept local/<name>` and run `local/<name>` |
| `ynh check ./<folder>` without `--trust`, with a remote include not in the cache | the same refusal | `ynh check ./<folder> --trust`, with each remote include pinned to a full commit SHA; or `ynh run ./<folder> --trust` once, then check again |

## On CI

A CI job accepts in the step that fetches the harness. Set `YNH_HOME` to an empty folder in every job
([Run a harness on CI](how-to/run-a-harness-on-ci.md)):

| Event | What restores trust |
|---|---|
| The job starts in an empty `YNH_HOME`, which holds no acceptance | `ynh install <url> --ref <40-character-sha> --trust` |
| Any change to a harness from another repository | the same command with the new commit's SHA |
| ynh is upgraded to a new digest scheme | nothing to do: each job accepts afresh |
| The harness is in the repository the job builds | `ynh run ./<folder> --trust` or `ynh agent run --harness ./<folder> --trust`, with each remote include and delegate from another repository pinned to a full commit SHA |

## Images

| Event | What you see | What restores trust |
|---|---|---|
| `ynh image <id>` of a harness that is `unreviewed` or `changed` | `refusing to build an image of <id>: ...`, before Docker starts | accept it, then build |
| `ynh image <name> --from <source>` of a harness with commands, workspace folders or settings to accept, without `--trust` | `refusing to build an image of <name> from <source>: ...` and a `Fix:` line | build with `--trust`, and `--ref <40-character-sha>` for a Git source |
| `YNH_EXPECT_TRUST_DIGEST` is set and differs from the digest the image computes, or is not a full digest | `refusing to run local/<name>: its trust digest is not the one you expect.` or `... is not a full trust digest` | expect the digest of the harness you accept, or unset it |
| `ynh image` bakes a trust record onto a v0.18 base | the build fails and tags nothing: `the image would refuse its own harness, so it was not tagged: ...` | build on a v0.19.0 base (`docker pull` it if the cached one is stale) |
| The image was built with ynh v0.18 and runs a v0.19.0 base | the image's run: `refusing to run local/<name>: ...` | build with ynh v0.19.0 on a v0.19.0 base |
| A layer built on top of the image changes the harness's commands or settings | the image's run: `refusing to run local/<name>: what it executes or its settings differ from what you accepted on <date>.` | change the harness before the build, accept it, and build again |

## Related

- [ynh trust commands](trust-commands.md): every command and flag that reads or makes a record.
- [Trust reference](trust.md): what the digest covers, the gate, and the full-SHA rule.
