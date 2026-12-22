<!-- Reference. Each command and output was run on a build of ynh v0.18.0 (develop) in a scratch YNH_HOME, 2026-11-27; the permission level and the a2a delegates re-run 2026-11-28 on a build of develop at 960ecb6f (P0 to P4 of ynh #1058 merged); the root line and the accepted-commit line 2026-12-12 on a build of develop at d6b5a3b4. Lines marked TODO(live) need a vendor session, which the stand-in cannot give; they are checked in the release's live check on all five vendors. -->

# ynh trust Commands

The commands that read or make trust records, and the `--trust` flag of other commands. Records are
kept in `$YNH_HOME/trust.json`. What each state means for a run is in the
[Trust reference](trust.md#the-gate).

## `ynh trust`

```
ynh trust [ls|show|accept] [harness] [--format text|json]
```

| Command | What it does |
|---|---|
| `ynh trust`, `ynh trust ls` | One line per installed harness: `HARNESS`, `STATE`, `VIA`, `COMMANDS`, `SOURCE`. An `accepted` harness whose [content](trust.md#content-digests) has changed reads `accepted (content changed)`, and a note below the table says to run `ynh trust accept <harness>` |
| `ynh trust show <id>` | Everything the harness runs, the scripts behind it, the [permission level](permission-levels.md) it opens at when run unattended, each `a2a` delegate with its own state and level, its digest, and, when accepted, the accepted digest, date and route; and a content block, one line for each source of instructions, skills, agents, rules and commands (the harness, each include, each native delegate) saying `accepted`, `changed` or `unreviewed`, which never changes the harness's own state, though a change [narrows its runs](trust.md#content-digests) |
| `ynh trust show --image <ref> [--full]` | An image's trust labels, without starting it; with `--full`, what the image executes ([Inspecting an image](trust.md#inspecting-an-image)) |
| `ynh trust show <folder>` | The commands the folder's remote includes bring, or that it has none. It does not show [two cases](trust.md#folder-runs): a native delegate that brings in commands from another repository, itself or through what it includes; and a remote include declared only in a profile |
| `ynh trust accept <id>` | Records the harness's current digest as accepted, and accepts each of its `a2a` delegates under the delegate's own id, at the commit it is installed at, installing one that is not installed. For a harness installed from a folder (`local/<name>`) it also records each remote include that brings commands, for runs of that folder, as `ynh trust accept <folder>` would; one way only, so accepting the folder alone does not accept `local/<name>`. A remote include that brings commands, or a native delegate entry from another repository, with no full 40-character SHA ref is accepted at the commit it is at now, which is recorded (`floating` in the record) and printed; nothing is refused for floating |
| `ynh trust accept <folder>` | Records the remote includes of a folder, for runs of that folder. It records nothing for a native delegate, or for a remote include declared only in a profile |

| Flag | Values | Default |
|---|---|---|
| `--format` | `text`, `json` | `text` |

`ynh trust show` takes an installed id or a folder. For a folder it shows the commands its remote includes bring, or says it has none, leaving out the [two cases](trust.md#folder-runs) a folder run does not check.

### Output

`ynh trust accept <id>` (`sha256:<64 hex>` stands for your harness's own 64 hexadecimal characters):

```
Accepted local/greeter (accept): 2 command(s), sha256:<64 hex>, opens at all when run unattended
  opens at all when run unattended (default)
  As root, Claude Code opens 'all' only when IS_SANDBOX=1 or CLAUDE_CODE_BUBBLEWRAP is set; otherwise ynh refuses a Claude Code run at 'all' as root. Other vendors are unaffected.
```

followed by what the acceptance unlocks.

After the `Accepted` line, `ynh trust accept`, `ynh install --trust`, `ynh update --trust`, `ynh include --trust` and `ynh image --from --trust` each print what the acceptance unlocks on every vendor, read from the same table the launch uses (`grantsFor`). `ynh trust accept <id> --format json` carries it as `unlocks`, one `{"vendor", "unlocks"}` entry per vendor. For a harness that sets `mcp_manual_approval` the MCP row is left out for Claude Code and Codex. `ynh run <folder> --trust` and `ynh trust accept <folder>` accept only remote includes and say that a folder run unlocks none of it.

```
  What this acceptance unlocks, by vendor (a one-shot run; see docs/trust.md#what-follows-trust):
    Claude Code:  Own MCP tools on a one-shot run; `ynh agent run --auto-approve`; Workspace folders
    Codex:        Own MCP tools on a one-shot run; `ynh agent run --auto-approve`; Workspace folders; Codex hooks and project trust
    Copilot:      Own MCP tools on a one-shot run; One-shot run approves every tool; `ynh agent run --auto-approve`; Workspace folders
    Cursor:       `ynh agent run --auto-approve`; Workspace folders; Cursor `--trust`, on the workers of `ynh agent run` only (a person's own `ynh run` never passes it)
    OpenCode:     `ynh agent run --auto-approve`; Workspace folders
```

`ynh trust accept <id>` of a parent with one `a2a` delegate, not yet installed:

```
A2A delegate file:///work/reviewer of team, opens at all when run unattended (default):
It executes:
  hook on_session_start: echo Reviewer session started.
Installed harness "reviewer"
  Location: <YNH_HOME>/harnesses/local--reviewer
  Launcher: <YNH_HOME>/bin/reviewer
  Vendor:   claude
Accepted local/reviewer (accept, with local/team): 1 command(s), sha256:<64 hex>, opens at all when run unattended
Accepted local/team (accept): 0 command(s), sha256:<64 hex>, opens at all when run unattended
It is accepted at commit <sha>, the one installed; if "main" moves, the harness reads as changed.
  opens at all when run unattended (default)
  As root, Claude Code opens 'all' only when IS_SANDBOX=1 or CLAUDE_CODE_BUBBLEWRAP is set; otherwise ynh refuses a Claude Code run at 'all' as root. Other vendors are unaffected.
```

What each delegate runs is shown first; the whole tree of a2a delegates, nested ones included, is
accepted all or nothing, and the parent last. `It is accepted at commit` follows a harness installed
from a branch or tag, not a full commit SHA.

`ynh trust show <id>`, after what the harness executes:

```
Permission level when run unattended (a delegate session, a one-shot 'ynh run' or 'ynh agent run'):

  opens at all when run unattended (not declared; the default for an accepted harness)
  As root, Claude Code opens 'all' only when IS_SANDBOX=1 or CLAUDE_CODE_BUBBLEWRAP is set; otherwise ynh refuses a Claude Code run at 'all' as root. Other vendors are unaffected.
  delegate file:///work/reviewer: edits

A2A delegates, the whole tree, each its own harness with its own record. 'ynh trust accept local/team' accepts them all, or none:

  file:///work/reviewer: local/reviewer [accepted], declared by team
    opens at edits when run unattended (entry)
    hook on_session_start: echo Reviewer session started.
```

`ynh trust show <id>` also prints the content block, after what the harness executes: the state of what the harness tells the model, one line for each source. A content change reads `changed` here and never moves the harness's state, but [narrows its runs](trust.md#content-digests); a content file that cannot be read reads `unreadable`, with the file named, and does not make the harness unavailable:

```
Content (instructions, skills, agents, rules and commands), by source: changed

  accepted  harness
  changed   include https://github.com/<org>/skills
```

The first level line reads `(declared by the harness)` when the harness sets `auto_approve`. A
harness at `all` gets one more line, `As root, ...`, in `trust show` and `trust accept` alike
([ynh #1066](https://github.com/eyelock/ynh/pull/1066); see
[Claude Code as root](permission-levels.md#claude-code-as-root)). A
`delegate <source>: <level>` line follows for each `delegates_to` entry that declares one. Each a2a
delegate is listed with the harness that declares it, then the level it opens at and where that comes
from (`default`, `harness` or `entry`), then what it runs; one not installed reads
`(not installed; accepting installs it) [not-installed]`. A harness
with no commands prints `This harness declares no commands.` and then the same two sections.

A harness that only asks for workspace folders: `Accepted local/ws (accept): 0 command(s), 1 workspace folder(s), sha256:<64 hex>, ...`.

`ynh trust accept <folder>`:

```
Accepted 1 remote include(s) of /work/proj/harness: 1 command(s)
```

`ynh trust`:

```
HARNESS         STATE     VIA              COMMANDS  SOURCE
local/reviewer  accepted  install --trust  2         https://github.com/<org>/reviewer
```

When an accepted harness's instructions, skills, agents, rules or commands have changed:

```
HARNESS         STATE                       VIA              COMMANDS  SOURCE
local/reviewer  accepted (content changed)  install --trust  2         https://github.com/<org>/reviewer

'content changed': instructions, skills, agents, rules or commands differ from what you accepted,
so unattended runs open at permission level 'none'. 'ynh trust show <harness>' names what changed;
'ynh trust accept <harness>' restores it.
```

`--format json` prints an array of objects, one per harness, with `harness`, `source`, `source_type`,
`ref`, `sha`, `digest`, `executables`, `hooks`, `mcp_servers`, `state`, `accepted_digest`,
`accepted_at`, `accepted_via`, `undeclared_env` and `content` (`state`, `sources`, each with `source`, `state`, `digest` and, when changed, `accepted_digest`, and a `note` when the record predates content digests or the content could not be read). `ynh trust show <id> --format json` prints one such
object, with `auto_approve`, `auto_approve_from`, `delegate_levels` and `a2a_delegates` (each with
`delegate`, `id`, `state`, `auto_approve` and `auto_approve_from`) as well. The full shape is in [Structured CLI output](cli-structured.md) and `ynh schema trust`.

### States

| State | Meaning | Runs |
|---|---|---|
| `unreviewed` | never accepted | refused |
| `accepted` | what it runs matches what you accepted | yes |
| `changed` | what it runs differs from what you accepted, or the acceptance was made by an older ynh | refused |
| `unavailable` | an include is missing from the cache, so what it runs cannot be read in full, or (in `ynh trust ls`) the installed harness no longer loads | refused |
| `no-commands` | it runs nothing, asks for no folders and sets none of `env_passthrough`, `mcp_manual_approval` or `default_vendor` | interactive runs: yes. One-shot runs (`ynh run <id> -- "<task>"`, `ynh agent run`, a delegate session): refused until accepted, because a one-shot run opens at its permission level with nobody to approve |

A one-shot run of an unaccepted `no-commands` harness is refused, exit 1:

```
Error: refusing to run local/team one-shot: you have not accepted it. It executes no commands, but a one-shot run opens at all with nobody to approve (default).
Review it: ynh trust show local/team
Then accept:  ynh trust accept local/team
```

Accepting it records the state `accepted`.

### `VIA`: how an acceptance was made

| Value | Made by |
|---|---|
| `accept` | `ynh trust accept` |
| `install --trust` | `ynh install ... --trust` |
| `run --trust` | `ynh run <folder> --trust`, `ynh agent run --harness <folder> --trust` |
| `update --trust` | `ynh update <id> --trust` |
| `include --trust` | `ynh include add ... --trust`, `ynh include update ... --trust`, `ynh include remove ... --trust` |
| `image` | the record `ynh image` bakes into an image |
| `with <parent>` | accepted through its parent: `ynh trust accept <parent>`, `ynh install <parent> --trust` or `ynh run <folder> --trust`. The `Accepted` line names the route too, such as `(accept, with local/team)` |

`ynh trust` prints `with <parent>`; `--format json` carries the route as `accepted_via`.

## The `--trust` flag

`--trust` accepts in the same step as the command, without a separate `ynh trust accept`. Everything it
accepts (unlike `ynh trust accept`, which accepts what you reviewed at the commit installed) must be pinned to a full 40-character commit SHA; otherwise the command is refused, exit 1,
naming what can move. A local folder needs no pin for its own files; its remote includes and its delegate entries from another repository, `a2a` or `native`, do. Each `a2a` delegate is accepted with its own record, installed first if it is not. Where this section says a folder's remote includes, it means those declared outside profiles: a remote include declared only in a profile, and a native delegate that brings in commands from another repository, itself or through what it includes, are [not checked by a folder run](trust.md#folder-runs) ([ynh #1327](https://github.com/eyelock/ynh/issues/1327)). `ynh install <url> --ref <branch> --trust` is refused before anything is cloned.

| Command | Accepts | Pins required |
|---|---|---|
| `ynh install <url> --ref <sha> --trust` | the installed harness and its `a2a` delegates | `--ref`, and every remote include that brings commands, and every delegate entry from another repository |
| `ynh install ./<folder> --trust` | the installed harness, as `local/<name>`, and its `a2a` delegates, and each remote include that brings commands, for runs of that folder | every remote include that brings commands, and every delegate entry from another repository |
| `ynh run ./<folder> --trust` | the folder's remote includes and its `a2a` delegates, fetching any include not in the cache. Native delegates and the includes they bring are fetched, but nothing is recorded for them | every remote include that brings commands, and every delegate entry from another repository |
| `ynh agent run --harness ./<folder> --trust` | the same | the same |
| `ynh check ./<folder> --trust` | the same, then runs the folder's sensors | the same |
| `ynh image <name> --from <source> --trust` | the harness built into the image, baked as `via: image` | `--ref` for a Git source, and every remote include that brings commands, and every delegate entry from another repository |
| `ynh update local/<name> --trust`, for a harness installed from a folder | the harness again, after the update, and each remote include that brings commands, for runs of that folder | every remote include that brings commands, and every delegate entry from another repository |
| `ynh include add local/<name> <url> --ref <sha> --trust`, `ynh include update ... --trust`, `ynh include remove ... --trust`, for a harness installed from a folder | the harness again, after the change, and each remote include that brings commands, for runs of that folder | every remote include that brings commands, and every delegate entry from another repository |

Refusals:

| Command | Output |
|---|---|
| `ynh trust accept <id>` or `<folder>` with a remote include or native delegate entry not at a full SHA | not a refusal: `Accepted ...`, then `Floating, accepted at what is installed now (what it executes reads as changed if it moves):` and one line each, for example `native delegate ...: no ref, so it floats with the default branch; accepted at commit <sha>, the one installed` (or `no commit could be told, so none is recorded`) |
| a ref that can move | `Error: --trust refuses to accept this install: it is not pinned to a full commit SHA, so what runs could change under the acceptance:` then each ref, such as `the harness's own ref: "main" is a tag or branch, which can move` or `a2a delegate <source>: "main" is a tag or branch, which can move` |
| `ynh run <id> --trust` on an installed id | `Error: --trust is for a run from a folder; an installed harness is accepted with 'ynh trust accept <id>', or at install with 'ynh install --trust'` |
| `ynh check <id> --trust` on an installed id | `Error: check execution failed: --trust is for a check of a folder; an installed harness is accepted with 'ynh trust accept <id>'`, exit 2 |
| `ynh include add`, `update` or `remove ... --trust`, when a remote include that stays in the harness is not pinned | `Error: --trust refuses to accept <id> after this change: it is not pinned to a full commit SHA, so what runs could change under the acceptance:` then each include that can move, then `The include change was not made.` and the way out; nothing is written |

`ynh run --trust` is ynh's own flag and is not passed on to the vendor.

## Related

- [What invalidates trust](what-invalidates-trust.md): the events that change a state.
- [Trust reference](trust.md): what the digest covers, the gate, folder runs.
