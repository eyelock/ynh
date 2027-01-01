# Add a delegate to a harness

You have a parent harness and want it to hand work to another harness. After these steps `ynh run` of the
parent starts with that harness as an `a2a` delegate: its own ynh session, which is the default from v0.18.0.

Two routes, by where the delegate lives:

- **A local folder**, for developing the delegate and the parent together.
- **A remote git URL**, for a delegate someone else publishes.

Why a delegate is its own session is in [Delegate sessions](../delegate-sessions.md). The manifest fields are
in [delegates_to](../harnesses.md#delegates-to-optional).

## Before you start

You know two ynh terms:

- **Installed harness.** One that `ynh install` has copied or linked into `$YNH_HOME`. Its id is
  `local/<name>` for a local folder and `github.com/<org>/<repo>/<name>` for a remote one.
- **Trust.** `ynh trust accept <id>` records that you have read the commands, hooks and MCP servers a
  harness will run, before ynh runs them. See [Sensors: ynh trust](../sensors.md#what-a-command-sensor-can-reach).

## Route 1: a delegate in a local folder

1. Install the delegate from its folder. This records it as a local install, `local/<name>`:

   ```
   ynh install /absolute/path/to/delegate
   ```

2. Write the entry into the parent's `plugin.json` by hand. `ynh delegate add` refuses a local path
   (`delegates are remote, give a Git URL`), because a delegate needs a stable, shareable identity: a path
   baked into a committed `plugin.json` breaks on another machine, and a local path has no SHA or ref to
   track (see [CONTRIBUTING, Delegates: remote-only](https://github.com/eyelock/ynh/blob/develop/.github/CONTRIBUTING.md#delegates-remote-only)).
   A `git:` entry holding an absolute folder still resolves locally, so add it yourself:

   ```json
   {"delegates_to": [{"git": "/absolute/path/to/delegate"}]}
   ```

   The path must be absolute. A relative path is resolved against the parent's own folder, and it breaks
   once the parent is installed elsewhere. Because the entry holds a machine-specific path, keep it out of
   anything you publish: switch to route 2 before you do.

3. Read what the delegate would run, then accept it. A delegate that runs nothing and sets none of `env_passthrough`,
   `mcp_manual_approval` or `default_vendor` shows `no-commands` in `ynh trust`, and it still needs
   accepting: its session is a one-shot run, which is refused until then. One that shows `unreviewed` needs it
   too. Accepting the parent, below, accepts its delegates with it:

   ```
   ynh trust show local/<name>
   ynh trust accept local/<name>
   ```

4. Check the match. `ynh doctor` reads each delegate's source and reports one that no longer resolves; its
   "delegates" check prints `ok` when they all do:

   ```
   ynh doctor
   ```

> **Watch out.** The allow-list governs a local source like a network one. If `allowed_remote_sources` in
> `~/.ynh/config.json` is set, add the delegate's folder to it, or the parent is refused. See
> [Getting started: local paths](../getting-started.md#local-paths).

## Route 2: a delegate at a remote git URL

1. Install it:

   ```
   ynh install github.com/<org>/<repo>
   ```

   For a harness in a subfolder of the repository, add `--path <subdir>`, here and in step 2.

   If a registry you have added lists it, `ynh install <name>@<registry>` installs the same harness. Step 2
   still takes its Git URL, which `ynh search <name>` prints under `REPO`.

2. Add the entry to the parent, with `--ref` to pin a tag, branch or commit if you want one:

   ```
   ynh delegate add <parent> github.com/<org>/<repo>
   ```

3. Read and accept it as in route 1, step 3. `ynh trust` lists its id: `github.com/<org>/<repo>/<name>`.

## After either route

1. Review and accept the parent again. Its digest covers every `delegates_to` entry, so adding one makes it
   read `changed` once:

   ```
   ynh trust show <parent>
   ynh trust accept <parent>
   ```

2. Check the transport. `ynh info <parent-id>` prints each delegate's resolved transport, as
   `transport=a2a (default)`.

> **Watch out.** A delegate that is not installed, not trusted, changed since it was trusted, or unreadable
> refuses the parent's whole run, before the vendor starts, and the message names the command that fixes it.
> ynh never installs or trusts anything for you. The four messages are under
> [Refusals when a delegate cannot be matched](../delegates-reference.md#refusals-when-a-delegate-cannot-be-matched).

## Checked against

ynh `develop` [aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c), 2026-12-31, macOS, in a scratch `YNH_HOME`, with
Claude Code as the parent and the delegate, headless. Both routes were run to a finished delegation: route 1 with a local
delegate that has a hook, and with an `allowed_remote_sources` that left its folder out (refused) and then listed it;
route 2 with `github.com/eyelock/assistants --path plugins/vendor-harness`, with and without `--ref`. Run on 2027-01-01
on `develop` [b3c1afc8](https://github.com/eyelock/ynh/commit/b3c1afc8): a delegate installed from an entry of a local registry and started by its parent, and a Codex parent
(codex-cli 0.180.0) with a Codex delegate, each to a finished delegation. Not run on this build: Copilot CLI, OpenCode and Cursor.
OpenCode as the parent has to run on a local model, with the rest of the network closed, so that nothing reaches a hosted
model; that was not set up for these runs.
