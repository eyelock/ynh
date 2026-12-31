<!-- Reference. Rewritten 2026-12-12 for ynh #1052 against a build of ynh develop at d6b5a3b4, in a scratch YNH_HOME: the ids, refusals, install folders, pointer files and launchers below were run (github.com/eyelock/ynh --path docs/tutorial/harnesses/librarian, and two local harnesses both named david). The install order is from cmd/ynh/install.go, the id rules from internal/namespace/namespace.go, and the migration of older layouts from internal/migration/canonicalid.go; no schema-1 home was migrated here. -->

# Namespacing

Every installed harness has one **canonical id**, the name every command but `ynh install` takes. It
is built from where the harness came from, so two harnesses with the same name from different
repositories never collide. A worked example is in the tutorial
[Namespacing & Migration](tutorial/namespacing-and-migration.md).

## Canonical ids

| Installed from | Canonical id | Example |
|---|---|---|
| A remote Git repository (`https://`, `git@`, or `<host>/<org>/<repo>`) | `<host>/<org>/<repo>/<name>` | `github.com/eyelock/ynh/librarian` |
| A local path | `local/<name>` | `local/david` |

`<name>` is the `name` in the harness's `.agents/harness/plugin.json`. The host is kept, so the
source can be read back from the id:

| Source URL | Name | Canonical id |
|---|---|---|
| `https://github.com/eyelock/assistants` | `planner` | `github.com/eyelock/assistants/planner` |
| `git@github.com:eyelock/assistants.git` | `planner` | `github.com/eyelock/assistants/planner` |
| `https://gitlab.com/myorg/tools` | `linter` | `gitlab.com/myorg/tools/linter` |
| `/Users/david/harnesses` | `planner` | `local/planner` |

`ynh ls` lists the ids of what is installed (`ynh ls --format json | jq -r '.harnesses[].id'`).

> **Watch out**: two local-path harnesses with the same name share one id, `local/<name>`. Installing
> the second replaces the first.

## What each command accepts

| Command | Accepts |
|---|---|
| `ynh install` | a local path, a Git URL or shorthand, a canonical id of a Git-hosted harness, `<name>@<registry>`, or a plain `<name>` to search the configured sources, then the registries (see [the order](#how-ynh-install-reads-its-argument)) |
| `ynh run`, `ynh info`, `ynh uninstall`, `ynh update`, `ynh check`, `ynh trust` and every other command that names an installed harness | a canonical id, or a path starting `./`, `../`, `/` or `~/` for a harness folder |

A bare name or a `<name>@<org>/<repo>` is refused by every command but `ynh install`, exit 1:

```
$ ynh run david
Error: "david" is not a valid harness id. Use a canonical id like 'github.com/<org>/<repo>/<name>' or 'local/<name>', or './<path>' for a local harness directory. Run 'ynh ls' to see installed ids
```

`ynh info david@eyelock/assistants` gives the same error, naming `"david@eyelock/assistants"`. An `@` in
an id is kept for a version pin in a later release; no command accepts one today.

## How `ynh install` reads its argument

In this order; the first rule that matches decides:

1. A path starting `.` or `/`, or a relative path that exists on disk (such as `harnesses/x`): a local
   install.
2. Starting `git@` or `ssh://`: a Git SSH URL.
3. Starting `https://` or `file://`: a Git URL. Any other scheme (`http://`, `git://`, `ftp://`) is refused. A `file://` repository has no host, so its
   harness gets a `local/<name>` id, as a local path does.
4. Containing `@`: `<name>@<registry>`, a lookup of `<name>` in one registry. `<registry>` matches a
   configured registry's namespace, the `<org>/<repo>` of its URL, or its own name, so
   `david@eyelock/assistants` and `david@eyelock-assistants` find the same entry.
5. Shaped like a canonical id:
   - `local/<name>` is refused, exit 1: a local harness is installed from its folder, not its id.
   - `<host>/<org>/<repo>/<name>` (four segments, the host has a `.`) clones
     `https://<host>/<org>/<repo>` and installs the harness named `<name>` wherever it sits in that
     repository. If none is named so, the install is refused; `--path <subdir>` says where it is.
   - Five or more segments, such as `github.com/eyelock/assistants/ynh/david`, clone the same way and
     read everything after `<repo>` as the folder of the harness in the repository.
6. Containing `/`: Git shorthand, when the first segment is a host (has a `.` or `:`), such as
   `github.com/eyelock/assistants`. A host-less `org/repo` that is not on disk is reported as a missing
   local path: pass `./org/repo`, `github.com/org/repo`, or `git@alias:org/repo.git` for an SSH alias.
   A Git URL or shorthand that names only a repository (no harness name, no `--path`) installs from its root only when the root is a harness (a manifest or plugin package); otherwise the
   install is refused, nothing is cached, and the harnesses the repository holds are listed with a
   `ynh install <url> --path <dir>` command for each. A root `AGENTS.md` is never turned into a harness
   this way (a local folder holding only `AGENTS.md` still is).
7. A plain word: first a harness of that name (letter case ignored) in the configured sources (the
   folders added with `ynh sources add <path>`), the first source in your config winning; then a search
   of the configured registries, refused when more than one matches.

So the id a page or `ynh ls` shows, such as `github.com/eyelock/assistants/david`, reinstalls that
harness: step 5 reads it.

Checked on 2026-12-12 against `resolveInstallSource` in `cmd/ynh/install_resolve.go` and a build of
develop at `d6b5a3b4`, in a scratch `YNH_HOME`:

```
$ ynh install local/david
Error: "local/david" is a local canonical id; install from a filesystem path instead (e.g. 'ynh install ./path/to/harness')
$ ynh install github.com/eyelock/assistants/david
Installed harness "david"
$ ynh install github.com/eyelock/assistants/ynh/david
Installed harness "david"
$ ynh install github.com/eyelock/assistants/nosuchharness
Error: no harness named "nosuchharness" found in https://github.com/eyelock/assistants; the canonical id ends in "nosuchharness" but the cloned repo has no matching manifest. Pass --path <subdir> if the harness lives at a non-default location
$ ynh sources add /tmp/ynh-vm6/src
$ ynh install sol
Installed harness "sol"
```

Both `github.com/eyelock/assistants/...` installs got the id `github.com/eyelock/assistants/david`.

The harness's id comes from its source repository, not from the registry that listed it.

### A credential in the URL is not kept

`ynh install` removes a credential from the source before it fetches anything, and says so:
`https://<user>:<token>@host/org/repo` and `https://<token>@host/org/repo` install exactly as
`https://host/org/repo` does, with the same id and folder. The same applies to the
`<token>@host/org/repo` shorthand and to a URL a registry entry gives. In an `ssh://` URL the user
name is kept, because the server is logged in to with it, and only a password is removed.

To install and update from a private repository, give Git the credential, not ynh: set up a
[Git credential helper](https://git-scm.com/docs/gitcredentials) for HTTPS (for GitHub,
`gh auth setup-git`), or use an SSH URL with your key.

An install made by ynh before v0.20.0 may hold the credential. The next `ynh` command moves it to
the id without the credential, rewrites its record, launcher and cached clone, and removes any
acceptance recorded under the old id. If the same harness is also installed without the credential,
the old copy is removed. **Replace that token**: it was stored in plain text, and may be in logs and
terminal history.

This covers the source you install. ynh does not remove a credential written into an include or
delegate URL in a harness's manifest, so never write one there.

## Where installs are kept

| What | Where |
|---|---|
| A harness copied from a Git source | `~/.ynh/harnesses/<id with each / as -->/`, such as `~/.ynh/harnesses/github.com--eyelock--ynh--librarian/` |
| A harness installed from a local path | not copied: ynh reads your folder, and keeps a pointer file at `~/.ynh/installed/<id with each / as -->.json`, such as `~/.ynh/installed/local--david.json` |

The `--` form is only for the file system. ynh never accepts it on the command line.

`~/.ynh` is the default home; `YNH_HOME` moves it.

## Launchers

Each install writes `~/.ynh/bin/<name>`, a script that runs `ynh run "<canonical id>" "$@"`:

```bash
#!/bin/bash
# Generated by ynh - do not edit
exec ynh run "github.com/eyelock/ynh/librarian" "$@"
```

There is one launcher per name. Installing a second harness with the same name points the launcher at
the newer install; uninstalling one of them points it at an install of that name that is left. A
harness named `ynh` gets no launcher. To be sure which harness runs, use `ynh run <canonical id>`.

## Older layouts

Before canonical ids, installs were kept flat (`~/.ynh/harnesses/<name>/`) or by namespace
(`~/.ynh/harnesses/<org>--<repo>/<name>/`), with pointer files named by the bare name. ynh moves such
a home to the canonical-id layout on first use (most commands do it), or when you run `ynh migrate` (see
[Migration](migration.md)). `ynh migrate --dry-run` shows what would move; `--skip-broken` sets aside
an entry it cannot move, which `ynh quarantine` lists and restores.
