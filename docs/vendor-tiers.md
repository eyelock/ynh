# Vendor Support Tiers

ynh supports each vendor at one of two tiers: **core** or **extended**. The tier says what a release
of ynh guarantees for that vendor, and whether a gap on it can hold a release back.

- **Decided:** 2026-11-15, recorded on [ynh #881](https://github.com/eyelock/ynh/issues/881).
- **In force from:** the decision, 2026-11-15. The rule on a core vendor's **U** and **N** cells
  ([rule 2](#the-release-rule)) was decided on 2026-12-26, recorded on
  [ynh #1421](https://github.com/eyelock/ynh/issues/1421), after
  [v0.19.3](https://github.com/eyelock/ynh/releases/tag/v0.19.3) (2026-12-25) shipped.
- **Checked against:** `develop` at [aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c),
  2026-12-30.

This page is the definition. Other pages cite it rather than restate it. What each vendor receives
from a harness, cell by cell, is in [Vendor Feature Parity](vendor-parity.md). How each vendor is
launched is in [Vendor Support](vendors.md).

## The tiers

| Tier | Vendors (`ynh vendors` name) | Guarantee | A gap on it |
|---|---|---|---|
| **Core** | Claude Code (`claude`), Codex (`codex`), Copilot CLI (`copilot`), OpenCode (`opencode`) | Every feature the release claims is to be shown live on each core vendor before the release ships. Cells not shown live or not working today are [listed below](#the-core-vendors-under-this-rule). | Blocks the release when it is in a feature the release claims. A cell marked **U** (not shown live) blocks it even when the release does not claim the feature; a cell marked **N** (does not work) for a feature it does not claim does not. |
| **Extended** | Cursor (`cursor`), and any open-source or other harness beyond the four core vendors | Best effort. A feature may ship without being shown live on it. | Never blocks a release. |

Every vendor `ynh vendors` lists is in exactly one tier. A vendor that is not named in the core row
is extended.

## Where each vendor is placed

| Vendor | `ynh vendors` name | Tier | Placed by |
|---|---|---|---|
| Claude Code | `claude` | core | the decision of 2026-11-15, [ynh #881](https://github.com/eyelock/ynh/issues/881) |
| Codex | `codex` | core | the same |
| Copilot CLI | `copilot` | core | the same |
| OpenCode | `opencode` | core | the same |
| Cursor | `cursor` | extended | the same |

A harness that is not in this table, open source or not, is placed by one rule: **it starts as
extended**. The reason is the one the tiers were made for: a gap on a core vendor blocks a release, and
a gap on an extended one never does ([ynh #882](https://github.com/eyelock/ynh/issues/882)). Being open
source does not decide the tier: OpenCode is open source and core.

The change that adds a vendor's adapter to ynh adds its row here, as extended. It becomes core only by
[the decision below](#how-a-vendor-moves-between-tiers).

> **Note:** a [local model backend](vendors.md#local-model-backends) is not a vendor.
> `ynh vendors` also lists a row such as `ollama/claude` for each one you configure: that is Claude Code
> pointed at another model server. The decision of 2026-11-15 names vendors and does not mention backends.

## The release rule

1. A release's **Done-when** names **core vendors only**. Each feature it claims is to be shown live
   on Claude Code, Codex, Copilot CLI and OpenCode, and a gap on any of the four blocks the release.
2. A core vendor's cell on [Vendor Feature Parity](vendor-parity.md) for a feature the release does
   **not** claim blocks the release when it is marked **U**, until it is shown live. Marked **N**, it
   does not block.
3. **Extended vendors** are listed in the release's record with their own **evidence level** for
   that release, one of:

   | Evidence level | Meaning |
   |---|---|
   | **live** | Shown live on the release's build, on a named vendor version. |
   | **deferred** | Not shown live on the release's build, and an open issue holds the live check. |
   | **unverified** | Not shown live on the release's build, and no open issue holds the live check. |

   At `deferred` and `unverified` the feature may ship, and the release does not claim that it works
   on that vendor.
4. An extended vendor at `unverified` or `deferred` is allowed. It is not a waiver and needs no
   decision: the tier already allows it.

[Vendor Feature Parity](vendor-parity.md#legend) has one mark, **U**, for both `deferred` and
`unverified`. The issue tells them apart, not the limit's wording: every **U** limit may say its check
is "deferred to a later release", but the cell is `deferred` here only while an open issue holds that
check. An extended vendor's **U** cell is an allowed state, not a defect.

## The core vendors under this rule

The core vendors have cells marked **U** (not shown live) and **N** (does not work, and is ynh's to
fix) on [Vendor Feature Parity](vendor-parity.md). The counts are those of that page on `develop`:

| Surface | Claude Code | Codex | Copilot CLI | OpenCode |
|---|---|---|---|---|
| [`ynh run`](vendor-parity.md#ynh-run) | 3 U | 1 U | 3 U, 1 N | 3 U, 1 N |
| [`ynh agent run`](vendor-parity.md#ynh-agent-run) | 2 U | 1 U | 1 N | 2 U |
| [`ynd export`](vendor-parity.md#ynd-export) | none | none | none | none |

| Limit | Cells | Issue |
|---|---|---|
| [L43](vendor-parity.md#l43-permission-levels-not-yet-shown-live-through-ynh), permission levels | 15 U, on all four | [ynh #1333](https://github.com/eyelock/ynh/issues/1333), v0.20.0 |
| [L42](vendor-parity.md#l42-a-delegate-s-model-and-effort), a native delegate's model and effort | 2 N, on Copilot CLI and OpenCode | none open |
| [L14](vendor-parity.md#l14-copilot-is-not-a-backend), Copilot CLI as an `ynh agent run` backend | 1 N | [ynh #425](https://github.com/eyelock/ynh/issues/425), post-1.0 |

By [rule 2](#the-release-rule), the 15 **U** cells (L43) block
[v0.20.0](https://github.com/eyelock/ynh/milestone/8) until each is shown live. The 3 **N** cells (L42
and L14) do not block a release that does not claim those features.

Recorded uses of rule 1, both in v0.19.0:

- [ynh #1292](https://github.com/eyelock/ynh/issues/1292), Codex loading none of ynh's MCP tools: found
  by the release gate and fixed before the release.
- [ynh #1297](https://github.com/eyelock/ynh/issues/1297), Codex showing no dialog for a delegate's
  question: the release shipped with the gap documented, by
  [a decision on that issue](https://github.com/eyelock/ynh/issues/1297#issuecomment-7940636561).

## Cursor under this rule

Cursor is extended. Its cells on [Vendor Feature Parity](vendor-parity.md), with
[ynh #1295](https://github.com/eyelock/ynh/issues/1295)'s change to a person's own run, counted by mark:

| Surface | Y | P | X | U | N |
|---|---|---|---|---|---|
| [`ynh run`](vendor-parity.md#ynh-run) | 1 | 3 | 6 | 17 | 0 |
| [`ynh agent run`](vendor-parity.md#ynh-agent-run) | 1 | 0 | 6 | 3 | 2 |
| [`ynd export`](vendor-parity.md#ynd-export) | 5 | 3 | 1 | 3 | 0 |

The 23 **U** cells, by evidence level. All are allowed, and none blocks a release:

| Limit | U cells | Open issue for the live check | Evidence level |
|---|---|---|---|
| [L50](vendor-parity.md#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live), a person's own run with the harness | 11 | [ynh #1295](https://github.com/eyelock/ynh/issues/1295) | unverified |
| [L1](vendor-parity.md#l1-project-instructions-on-cursor), project instructions | 1 | [ynh #751](https://github.com/eyelock/ynh/issues/751) | deferred |
| [L11](vendor-parity.md#l11-cursor-workspace-folders), workspace folders | 1 | [ynh #751](https://github.com/eyelock/ynh/issues/751) | deferred |
| [L35](vendor-parity.md#l35-cursor-under-ynh-run-not-shown-live), native delegates | 2 | [ynh #751](https://github.com/eyelock/ynh/issues/751) | deferred |
| [L36](vendor-parity.md#l36-the-cursor-backend-not-shown-live), the `ynh agent run` backend | 3 | [ynh #751](https://github.com/eyelock/ynh/issues/751) | deferred |
| [L38](vendor-parity.md#l38-cursor-resume-and-interactive-trust-not-shown-live), resume | 1 | [ynh #751](https://github.com/eyelock/ynh/issues/751) | deferred |
| [L29](vendor-parity.md#l29-agent-plugins-on-claude-code-and-cursor), Agent Plugins package | 1 | [ynh #751](https://github.com/eyelock/ynh/issues/751) | deferred |
| [L26](vendor-parity.md#l26-cursor-packages-drop-rule-bodies-and-commands-need-a-slash-prompt), rules in a package | 1 | [ynh #739](https://github.com/eyelock/ynh/issues/739) | deferred |
| [L33](vendor-parity.md#l33-cursor-package-mcp-tools-need-approval-in-print-mode), MCP servers in a package | 1 | [ynh #744](https://github.com/eyelock/ynh/issues/744) | deferred |
| [L43](vendor-parity.md#l43-permission-levels-not-yet-shown-live-through-ynh), permission level `all` under `ynh run` | 1 | none: [ynh #1333](https://github.com/eyelock/ynh/issues/1333) corrects the page and schedules no Cursor run | unverified |

The other marks:

- **N cells**: ynh's to fix, and none blocks a release. The 2 are under `ynh agent run`,
  [L36](vendor-parity.md#l36-the-cursor-backend-not-shown-live).
  [ynh #1379](https://github.com/eyelock/ynh/issues/1379) made ynh warn before the first turn; the hooks
  still do not run.
- **P cells** (such as [L8](vendor-parity.md#l8-cursor-print-mode-skips-two-hooks), print mode
  skips two hooks): work with a limit. Each limit says whose it is.
- **X cells**: Cursor cannot do it; each limit gives the vendor's evidence. Not a ynh gap on any
  tier.

## How a vendor moves between tiers

A vendor changes tier only by a recorded decision of ynh's maintainers. Meeting the criteria does not
move it, and neither does missing one.

### From extended to core

All three are needed:

| Criterion | Met when |
|---|---|
| **Shown live** | No cell in the vendor's column on [Vendor Feature Parity](vendor-parity.md) is marked **U**, on any of the three surfaces, and the page names the vendor version and date of the live runs. **P** and **X** cells are allowed, each with its limit. An **N** cell is allowed for a feature the release does not claim, as for a core vendor ([rule 2](#the-release-rule)). |
| **A maintained test path** | The vendor's CLI can complete model turns, through ynh, whenever a release is checked: a working account or licence, and a pinned CLI version. |
| **An owner** | Someone is named, in the decision, as responsible for running the vendor's live checks for each release and for its gaps. |

### From core to extended

A core vendor is put to a decision when either of these is true:

- its live checks can no longer be run for a release, for example because its account or licence has
  ended or its CLI has been withdrawn;
- it has no owner.

A gap is not a reason on its own. A gap on a core vendor blocks the release
([the release rule](#the-release-rule)), and moving the vendor to extended is not a way to ship past it.

### Where a move is recorded

1. The decision, with its date and evidence: a ynh GitHub issue.
2. [Where each vendor is placed](#where-each-vendor-is-placed), on this page.
3. The vendor's tier on [Vendor Feature Parity](vendor-parity.md).
4. The feature matrix in the roadmap record.

### Worked example: Cursor

What Cursor lacks to be core, on `develop` at
[aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c), 2026-12-30:

| Criterion | Cursor today | Met |
|---|---|---|
| **Shown live** | 23 **U** cells: 17 under `ynh run`, 3 under `ynh agent run`, 3 under `ynd export` ([counted above](#cursor-under-this-rule)) | no |
| **A maintained test path** | On 2026-12-29 the account's usage limit refused every model turn ([L50](vendor-parity.md#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live)) | no |
| **An owner** | None is recorded | no |

Its 2 **N** cells ([L36](vendor-parity.md#l36-the-cursor-backend-not-shown-live)) would not stop it for a
release that does not claim hooks or session context on `ynh agent run`.

## The first use: the v0.18.0 waiver

Before the tiers existed, [ynh #729](https://github.com/eyelock/ynh/issues/729)'s Done-when named
Cursor alongside the four core vendors. Cursor could not be shown live (Cursor's Workspace Trust and
licence blocked the runs), and v0.18.0's acceptance stalled until a decision waived it, recorded on
2026-11-14 in [the decisions on ynh #729](https://github.com/eyelock/ynh/issues/729#issuecomment-6875830532):
Cursor not required for v0.18.0, its cells left **U**, "a waiver, not a verification".

Under this page's rule that waiver is no longer needed: Cursor is extended, so shipping v0.18.0 with
Cursor not shown live is the rule applied, and no later release needs a waiver for an extended
vendor.

## Related issues

- The tier of each vendor on [Vendor Feature Parity](vendor-parity.md):
  [ynh #884](https://github.com/eyelock/ynh/issues/884).
- A user page on what each tier means in practice:
  [ynh #885](https://github.com/eyelock/ynh/issues/885).
