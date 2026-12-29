# Spec 9: Marketplace and registry formats

Status: draft, normative. Tracked by [ynh #1206](https://github.com/eyelock/ynh/issues/1206).

This document is the contract for the files named `marketplace.json`: the **registry
index** a registry publishes and ynh reads, the **vendor index** a build writes for a
vendor's own marketplace, and how each is found, read and validated. The words MUST,
MUST NOT, SHOULD and MAY are used as in RFC 2119. ynh is the reference implementation,
and this is written from what it does. Where ynh is inconsistent with itself, this spec
does not choose: [section 9](#9-open-points) lists each case, and nothing there is
normative.

[Marketplace & Distribution](../marketplace.md) is the guide. This is the text a
conforming tool is held to.

## 1. Conventions

### 1.1 The schemas

- Registry index:
  [`docs/schema/marketplace.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/marketplace.schema.json).
- Vendor index:
  [`docs/schema/vendor-index.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/vendor-index.schema.json),
  the minimum only: the formats belong to the vendors.

Both are JSON Schema 2020-12. This spec cites them and does not copy every pattern.

### 1.2 Roles

A statement binds the role it names.

| Role | What it does | In ynh |
|---|---|---|
| Validator | checks a file and reports every problem | `ynd validate` |
| Reader | reads a registry to search and install | `ynh registry`, `ynh search`, `ynh install` |
| Builder | writes vendor indexes from a registry index | `ynd marketplace build` |

### 1.3 Vectors

Every numbered statement carries a tag: a vector id such as `[V-SHAPE-1]`, or
`[untestable: <reason>]`. A vector is a fixture tree, the command that reads it, and the
exact result: accepted, refused with a non-zero exit, or the files written. The wording
of a message is not normative. The vectors are in
[`docs/spec/vectors/marketplace/`](https://github.com/eyelock/ynh/tree/develop/docs/spec/vectors/marketplace)
and [`ynd conformance`](../conformance.md) runs them; section 10 lists the ids. Every
numbered statement here has a vector.

## 2. The three shapes

Three different files are called `marketplace.json`.

| Shape | Where | What it is |
|---|---|---|
| Registry index | `.agents/harness/` | what a reader reads, and a builder's input |
| Vendor index | `.claude-plugin/`, `.cursor-plugin/`, `.github/plugin/` or `.agents/plugins/` | what a vendor's own marketplace reads |
| Build config | anywhere else, with a top-level `harnesses` key | superseded, and refused by `ynd marketplace build` ([section 8](#8-the-build-config)) |

2.1. A validator MUST take the shape from the directory that holds the file, when that is
one of those above, and else from the `harnesses` key. `[V-SHAPE-1]`

2.2. A validator MUST refuse a file that is none of the three. `[V-SHAPE-2]`

2.3. A validator given a directory MUST check the registry index in it, when there is
one. `[V-SHAPE-3]`

## 3. The registry index

### 3.1 Fields

| Field | Type | Meaning |
|---|---|---|
| `$schema` | string, required | A URL ending `/marketplace.schema.json` |
| `name` | string, required | The registry's name |
| `owner` | object, required: `name` (required), `email` | Who publishes it |
| `metadata` | object: `description`, `version`, `harnessRoot` | See [4.4](#4-reading-a-registry) for `harnessRoot` |
| `harnesses` | array of entries, required | What a reader searches and installs |
| `plugins` | array of entries | What a builder writes into vendor indexes |

An entry: `name` and `source` (required), `description`, `version`, `author` (`name`,
`email`, `url`), `keywords`, `category`, `tags`. A `plugins` entry may also have
`excludeVendors`, an array of `claude`, `codex`, `copilot` and `cursor` ([6.10](#6-building-vendor-indexes)).

### 3.2 Sources

| `source` | Required | Optional |
|---|---|---|
| a string, a path in the registry's repository | begins `./` | |
| `{"type": "github"}` | `repo`, as `host/owner/repo` | `path`, `ref`, `sha` |
| `{"type": "url"}` | `url` | `path`, `ref`, `sha` |
| `{"type": "git-subdir"}` | `url`, `path` | `ref`, `sha` |

`sha` is a 40-character lower-case hexadecimal commit.

3.1. A validator MUST refuse an index that does not match the schema, including an unknown
field, a missing `$schema`, `name`, `owner` or `harnesses`, a name outside
`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`, and a source in none of the forms above. `[V-REG-1]`

## 4. Reading a registry

A registry is a Git repository, configured by URL.

4.1. A reader MUST read the index at `.agents/harness/marketplace.json` in the fetched
repository, and MUST refuse a repository with no index or one that is not JSON. See
[9.6](#9-open-points). `[V-READ-1]`

4.2. A reader MUST refuse a repository that has the legacy `registry.json` and no index,
and MUST NOT convert it. `[V-READ-2]`

4.3. A reader MUST take the registry's name from `name`, else from `owner.name`.
`[V-READ-3]`

4.4. A reader MUST prefix `metadata.harnessRoot` to a harness entry's path source that
does not already begin with it, and MUST NOT apply it to a remote source. See
[9.4](#9-open-points). `[V-READ-4]`

4.5. A reader MUST read a path source as a directory of the registry's own repository, and
a remote source as the repository `repo` or `url`, the directory `path` in it, and `ref`.
`[V-READ-5]`

4.6. A reader MUST read `harnesses` only. A `plugins` entry is never searched or
installed, including one that shares a harness's name. `[V-READ-6]`

## 5. Search and install

5.1. A search MUST match the query, without regard to case, as a substring of an entry's
name, description or any keyword. `[V-SEARCH-1]`

5.2. An install by `name@label` MUST match the entry name without regard to case, and
`label` against either the registry's name or the last two path segments of its URL. See
[9.11](#9-open-points) for more than one match. `[V-INST-1]`

5.3. An install by a plain name MUST try the configured local sources first, and install
from the first that holds the name without reading a registry. Only when none holds it, the
install MUST read the registries, and MUST refuse a name that no entry has, and one that
more than one entry has. `[V-INST-2]`

5.4. An install MUST fetch the entry's `ref` when it has one, and the default branch when
it does not. With `sha`, it MUST refuse a fetched commit that is not that commit, and
install nothing. `[V-INST-3]`

5.5. An install MUST refuse an entry `path` that leaves its repository. `[V-INST-4]`

5.6. A `ref` named by the user MUST replace the entry's `ref`, and the entry's `sha` is
then not checked. `[V-INST-5]`

5.7. Where an allow-list of sources is configured, an install MUST check it against the
repository the harness is fetched from, and refuse one not on it. `[V-INST-6]`

## 6. Building vendor indexes

6.1. A builder MUST refuse a registry index with no `name`, no `owner.name`, an entry with
no name, or a name listed twice in `harnesses` or twice in `plugins`. It MUST accept a name
listed once in each. `[V-BUILD-1]`

6.2. A builder MUST refuse a plugin whose source is not a path beginning `./`, or one of
the three remote forms with its required fields. It does not check a harness entry's
source. `[V-BUILD-2]`

6.3. A builder MUST write only `plugins`. A harness reaches no vendor index. `[V-BUILD-3]`

6.4. A builder MUST refuse an index with no plugins and write nothing. `[V-BUILD-4]`

6.5. A plugin's path source is relative to the repository root: `metadata.harnessRoot`
does not apply. `[V-BUILD-5]`

6.6. A builder MUST refuse a source a chosen vendor cannot carry, and then write no
vendor's index. `[V-BUILD-6]`

6.7. A builder MUST write each chosen vendor's index under the repository root:
`.claude-plugin/`, `.cursor-plugin/`, `.github/plugin/` and `.agents/plugins/`, for
Claude Code, Cursor, Copilot CLI and Codex. OpenCode has none. `[V-BUILD-7]`

6.8. A builder MUST map sources as follows. `[V-BUILD-8]`

| Registry source | Claude Code, Cursor | Copilot CLI | Codex |
|---|---|---|---|
| path `./p` | `"./p"` | `"./p"` | `{"source": "local", "path": "./p"}` |
| `github`, host `github.com`, no `path` | `{"source": "github", "repo": "owner/repo"}` | the same | refused |
| `github`, another host, no `path` | `{"source": "url", "url": "https://<repo>.git"}` | the same | refused |
| `url`, no `path` | `{"source": "url", "url": ...}` | the same | refused |
| `github`, host `github.com`, with `path` | `{"source": "git-subdir", "url": ..., "path": ...}` | `{"source": "github", "repo": "owner/repo", "path": ...}` | refused |
| any other source with `path`, or `git-subdir` | `{"source": "git-subdir", "url": ..., "path": ...}` | `{"source": "url", "url": ..., "path": ...}` | refused |

`ref` and `sha` are copied into each object form.

6.9. The other fields written are these. `[V-BUILD-9]`

| Index | Top level | Each plugin |
|---|---|---|
| Claude Code, Copilot CLI | `name`, `owner`, `description`, `plugins` | `name`, `description`, `version`, `source` |
| Cursor | `name`, `owner`, `metadata.description`, `plugins` | `name`, `description`, `source` |
| Codex | `name`, `interface.displayName` (the name), `plugins` | `name`, `source`, `policy.installation` = `AVAILABLE` |

An empty optional value is left out, except Cursor's `metadata` object.

6.10. A builder MUST leave a plugin out of the index of each vendor its `excludeVendors`
names, and MUST NOT refuse it for a source that vendor cannot carry. It MUST refuse a name
that is not a vendor with an index, and MUST refuse a build in which a chosen vendor is left
with no plugin, writing no vendor's index. `[V-BUILD-10]`

## 7. The vendor index

7.1. A validator MUST refuse a vendor index with no `name`, no plugins, or a plugin with
no name or no source. `[V-VEND-1]`

7.2. A validator MUST refuse, under `.github/plugin/`, a source object of type
`git-subdir`, `npm`, `archive` or `command`. `[V-VEND-2]`

## 8. The build config

The build config, a `marketplace.json` with `name`, `owner` and `harnesses` entries of
`type`, `source`, `description`, `version` and `path`, is superseded by the registry
index. `ynd migrate` folds it in. From v0.20.0 `ynd marketplace build` and `ynd validate`
refuse it, naming `ynd migrate` ([ynh #1067](https://github.com/eyelock/ynh/issues/1067)).
This spec defines nothing about it beyond telling it apart ([section 2](#2-the-three-shapes)).

## 9. Open points

These are places where ynh disagrees with itself or with its documentation, observed on
`develop` at `c07b3b8d`. Each needs a decision before the statement it touches is complete.
Until then an implementation MAY do either.

9.1. **What search says to install.** For a remote entry, `ynh search` gives an `install`
value of `host/owner/repo/name`. Installing it does not read the registry, so the entry's
`path`, `ref` and `sha` are dropped: a harness pinned to a tag installs from the default
branch. A repository nested more than two segments deep also loses its outer segments. For
a registry addressed by a path or `file://` URL, a path entry's `install` is
`local/<name>`, which `ynh install` refuses. Options: give an `install` value that goes
through the registry, or one that carries the path and the pin.

9.2. **A registry's own ref.** A registry can be configured with a `ref`. The index is read
at it, but a path entry is then installed from the default branch. Options: install path
entries at the registry's ref, or say the ref applies to the index only.

9.3. **Values only the validator refuses.** A reader accepts an index that 3.1 tells a
validator to refuse: unknown fields, no `$schema`, `owner` or `name`, `{}`, a short `sha`
(checked as a prefix), a name listed twice (an install that reaches the registries by the
plain name is then refused; for `name@label` see 9.11), and a source
object of another `type`, read as its fields say. A source object with no `type` is listed,
and installing it tries to clone a URL made from the entry's name. A builder accepts a bad
name pattern, an unknown field, a short `sha` and a `./` path that leaves the repository.
Options: readers and builders check the schema, or those stay a validator's rules.

9.4. **`harnessRoot`.** "Already begins with it" compares text: with `./ynh`, the path
`./ynh-x/h` is left as it is, and with `ynh` (no `./`), `./ynh/h` becomes `ynh/ynh/h`.
Options: always prefix, or compare whole path segments after cleaning both.

9.5. **A path source that begins `.\`.** The schema accepts it; the builder refuses it.

9.6. **`.ynh-plugin/`.** ynh moves the old manifest directory to `.agents/harness/` in its
own fetched copy before reading it, so a Git registry that has only the old layout is
read, against 4.1, while `ynd validate` of the same tree refuses it. A harness installed
from Git is treated the same way, against statement 2.2 of the Harness manifest spec
([ynh #1425](https://github.com/eyelock/ynh/pull/1425), in review), which says a loader
MUST refuse it. Options: say a fetched copy is migrated, or refuse it there too.

9.7. **One bad registry.** A registry that cannot be fetched or read makes every search
fail, and every install that reads the registries (`name@label`, and a plain name that no
configured local source holds), while `ynh registry update` reports it and goes on. Options:
skip it with a warning, or keep failing.

9.8. **A vendor index's source.** A validator accepts a `source` of any JSON type but
`null`, and an object with no `source` key. The schema requires a string or an object with
one.

9.9. **Fields that stop at the registry.** `category` is in the schema and the Codex format,
and is not carried; `author`, `keywords` and `tags` reach no vendor index. Options: carry
them, or say they are for readers only.

9.10. **The build config in 1.0.** Closed: `ynd marketplace build` and `ynd validate`
refuse it from v0.20.0 (ynh #1067), as [section 8](#8-the-build-config) says.

9.11. **More than one match for `name@label`.** Where an index lists a name twice, or two
configured registries answer to the same `label`, an install by plain name is refused but
`name@label` installs the first match, in configured registry order and then index order,
and says nothing of the other. Options: refuse it, as for a plain name; install the first
and warn; or say the first match wins.

## 10. Vectors

| Id | Covers |
|---|---|
| `V-SHAPE-1` to `V-SHAPE-3` | 2.1 to 2.3 |
| `V-REG-1` | 3.1 |
| `V-READ-1` to `V-READ-6` | 4.1 to 4.6 |
| `V-SEARCH-1` | 5.1 |
| `V-INST-1` to `V-INST-6` | 5.2 to 5.7 |
| `V-BUILD-1` to `V-BUILD-10` | 6.1 to 6.10 |
| `V-VEND-1`, `V-VEND-2` | 7.1, 7.2 |
