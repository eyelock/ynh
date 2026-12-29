# Workspace Folders

A harness often works somewhere other than where its session starts. A seat's session must start in its own repository, because its session-start hook runs from there, but its work is in sibling repositories. Without help that takes `--add-dir ../ynh` on every launch.

`workspace` lets the harness say which folders it needs. It does not let the harness take them.

## Request versus grant

**A harness requests; the operator grants.** The manifest names the folders:

```json
{
  "name": "seat",
  "version": "0.1.0",
  "workspace": ["../ynh", "../ynm", "~/code/shared"]
}
```

Relative entries resolve against the harness's own directory, like other relative paths in the manifest. Absolute paths and `~/` are allowed and expanded. A request on its own grants nothing.

A requested folder is granted in one of two ways, decided in this order:

1. **The operator allow-list.** If one is set, a folder that resolves inside one of its roots is granted, with no trust step. A folder outside the roots is refused with a warning that names the allow-list. **Trust cannot override the allow-list.**
2. **Trust.** With no allow-list, a folder is granted only while the harness is accepted with `ynh trust accept <harness>`, and the accepted digest covers its current `workspace` entries. Anything else is skipped with a warning that says to run `ynh trust accept`. A harness run from a path rather than installed has no trust record, so it needs an allow-list. When a harness's trust state is `changed`, `ynh run` warns before launch and names its ungranted folders.

### The allow-list

Set `workspace_roots` in `~/.ynh/config.json`. `~/` expands:

```json
{
  "workspace_roots": ["~/code"]
}
```

`YNH_WORKSPACE_ROOTS` is the same list, colon-separated. When it is set and non-empty it **replaces** the configured list for that run, so a tool that launches ynh (a container runner, say) can set the boundary for one launch without editing the operator's config:

```bash
YNH_WORKSPACE_ROOTS=/work/repos ynh run local/seat
```

Roots must be absolute after `~/` expansion. A root that is relative or does not exist is ignored, and ynh says so.

**The trade-off.** With a root allowed, any locally installed harness can reach any folder under it. Choose roots as narrowly as the work allows: `~/code/team`, not `~/`.

## Never granted

These are refused whatever the allow-list and trust say. Paths are fully resolved first, symlinks included, so a symlink cannot smuggle one in:

- a path that does not exist or is not a directory;
- the filesystem root;
- your home directory itself;
- any directory that contains the harness directory or the project directory (an ancestor, or the directory itself);
- anything requested by a harness **installed from a remote source** (a git URL or a registry).

A remote harness is somebody else's text. It can still be used, but it cannot ask for your other repositories. A harness installed from a local path, a fork, or a configured source, and a harness run from a path, is yours, and may request. ynh decides this from the install record (`source_type` in `installed.json`): `git`, `registry`, and any value it does not recognise count as remote; `local` and `source` do not.

## What you see at launch

Every launch prints one line per folder on stderr. A granted folder is a note and prints where it happens, before `Launching <vendor>...`. A folder that is not granted is a warning: `ynh run` holds it and prints it numbered, together with the run's other setup warnings, after `Launching <vendor>...` and just before the vendor starts (see [How `ynh run` prints these warnings](hooks.md#how-ynh-run-prints-these-warnings)):

```
  workspace: granted /work/repos/ynh (inside the YNH_WORKSPACE_ROOTS allow-list)
Launching claude...
warning 1 of 1: workspace: "../../elsewhere" not granted: /elsewhere is outside the YNH_WORKSPACE_ROOTS allow-list (/work/repos)
```

Other commands that resolve the folders (`ynh agent run`, for one) print a warning on its own, as `warning: workspace: ...`.

`ynh trust show <harness>` lists the requested folders in their own section, with the strings as written and where they resolve to, and says whether the allow-list covers each one. It lists them even when the allow-list would grant them without trust. `--format json` carries the same in an optional `workspace` field.

## Per vendor

Each granted folder becomes the vendor's own flag, or needs none. `ynh run` and the worker that `ynh agent run` starts both use it.

| Vendor | Flag | Notes |
|--------|------|-------|
| Claude Code | `--add-dir <dir>` | [CLI reference](https://code.claude.com/docs/en/cli-reference): "Add additional working directories for Claude to read and edit files." File access only: Claude Code does not discover most `.claude/` configuration from an added directory. |
| GitHub Copilot CLI | `--add-dir <dir>` | The [command reference](https://docs.github.com/en/copilot/reference/cli-command-reference) describes `/add-dir` as allowing file access to a directory and loading its `.github/skills` and `.github/agents` as trusted configurations. **A granted folder's agent configuration is loaded as trusted**, a wider grant than file access. Treat a Copilot workspace root accordingly. |
| OpenAI Codex | `--add-dir <dir>` | [CLI reference](https://developers.openai.com/codex/cli/reference): "Grant additional directories write access alongside the main workspace. Repeat for multiple paths." Listed as a global flag; `codex exec resume` rejects it (0.166.0), so a resume with a prompt, and each later turn of `ynh agent run`, passes the folders as `-c sandbox_workspace_write.writable_roots=[...]` instead. That key applies only under the `workspace-write` sandbox: under read-only (the `codex exec` default when nothing sets `sandbox_mode`) the grant does nothing, and ynh warns on stderr. `-c` replaces the key rather than adding to it, so ynh merges in the `writable_roots` from your `config.toml` (`$CODEX_HOME`, else `~/.codex`) and from any earlier `-c` on the key. |
| Cursor | `--add-dir <dir>` | `agent --help` (2026.10.22): "Add an additional workspace root directory", repeatable. `--workspace` still names the single primary workspace. **Effect unverified**: in print mode with `--sandbox enabled`, Cursor wrote to a sibling folder under `/tmp`, `/var/tmp` and `/Users/Shared` with and without the flag, so no folder was found that it cannot reach without it. Without `--force` it blocked writes both ways. A one-shot run is refused when Cursor does not trust a granted folder ([Cursor Workspace Trust](vendors.md#cursor-workspace-trust)). |
| OpenCode | `external_directory` rule | `opencode --help` (2.2.3) lists no flag that adds a directory. ynh appends `external_directory` allow `<dir>/**` for each granted folder to every agent in the run directory that has a permissions block (an agent with none inherits `* * allow`). Without the rule a deny-by-default agent (`* * deny`, as a `tools:` allow-list translates to) is refused with `Permission denied: external_directory`, and with it the folder is read (live, OpenCode 2.2.3, [ynh #698](https://github.com/eyelock/ynh/pull/698)). A rule in `opencode.json` does not work, because the agent's own deny comes after it. A pre-assembled run directory (a `ynh image`) gets no grant: it is reused and never reassembled, so ynh leaves it unedited and reports each folder once as `not granted` on stderr. Bake the folder into the image instead. |

**Proof that the grant takes effect on Claude Code and Codex.** `scripts/workspace-effect-live.sh` (opt-in, not part of `make check`: it needs the vendor CLIs, a login and a model call) passes only if a write into a requested folder succeeds with the grant and the vendor itself refuses it with `--no-workspace`; it passed on Claude Code 2.1.318 and codex-cli 0.166.0, 2026-11-05 ([ynh #712](https://github.com/eyelock/ynh/pull/712)). To check a grant by hand, use a folder outside `/tmp` and `$TMPDIR`: Codex's `workspace-write` sandbox writes there freely, and Copilot CLI 1.0.113 reads there without approval (live, 2026-11-26, in the v0.18.0 acceptance recorded under [L40](vendor-parity.md#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live)), so a check of either vendor's grant made in a temp folder passes with or without the grant. Run Claude Code with `--permission-mode acceptEdits`, since its default mode in print mode refuses an edit even inside a granted folder. The arguments ynh passes on each path (one-shot, interactive, resume, and `codex exec resume`'s `writable_roots` form) are pinned by `internal/vendor/workspace_effect_args_test.go`.

A vendor with no equivalent is never silently dropped: `scripts/workspace-parity.sh` (run by `make check-vendor-parity`) requires every vendor adapter to declare its flag, the reason it has none, or why it needs none.

ynh passes `--add-dir` for its own assembled directory on Copilot. On Claude Code it grants the directory an allow rule for reading instead (`--allowedTools=Read(//<dir>/**)`), because Claude Code asks to trust each `--add-dir` folder it has not seen and loads that folder's agents, and a run directory's path changes with its content. The granted folders are `--add-dir` flags.

## Switching it off

`ynh run --no-workspace` grants none of the harness's requested folders for that run, and says so:

```
  workspace: --no-workspace, 2 requested folder(s) not granted
```

## Exports

`workspace` is not carried into exports. A plugin cannot grant its host a folder; only the operator running the harness can. `ynd export` warns when the harness has `workspace` entries that were dropped.

## Authoring checks

`ynd validate` checks the shape of `workspace` and reports as errors any entry that resolves to a never-granted path it can see: the filesystem root, your home directory, a directory containing the harness. A folder that does not exist on the machine validating is a note rather than an error, since sibling checkouts are often absent in CI; ynh still refuses it at launch.

`ynd validate` cannot tell where the harness will be installed from, so it cannot warn that a remote install will be refused. Publishing a harness for others to install from git: its `workspace` does nothing for them.

## Try it

The [Workspace Folders tutorial](tutorial/workspace.md) runs all of this offline.
