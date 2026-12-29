# Vendor Support Tiers

ynh supports each vendor at one of two tiers: **core** or **extended**. The tier says what a release
of ynh guarantees for that vendor, and whether a gap on it can hold a release back.

- **Decided:** 2026-11-15, recorded on [ynh #881](https://github.com/eyelock/ynh/issues/881).
- **In force from:** the decision, 2026-11-15. The rule on a core vendor's **U** and **N** cells
  ([rule 2](#the-release-rule)) was decided on 2026-12-26, recorded on
  [ynh #1421](https://github.com/eyelock/ynh/issues/1421), after
  [v0.19.3](https://github.com/eyelock/ynh/releases/tag/v0.19.3) (2026-12-25) shipped.
- **Checked against:** `develop` at [c3ee7d20](https://github.com/eyelock/ynh/commit/c3ee7d20),
  2026-12-26.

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
fix) on [Vendor Feature Parity](vendor-parity.md). The counts are the same in
[v0.19.3](https://github.com/eyelock/ynh/releases/tag/v0.19.3) and on `develop` at
[c3ee7d20](https://github.com/eyelock/ynh/commit/c3ee7d20):

| Surface | Claude Code | Codex | Copilot CLI | OpenCode |
|---|---|---|---|---|
| [`ynh run`](vendor-parity.md#ynh-run) | 3 U | 1 U | 3 U, 1 N | 4 U, 1 N |
| [`ynh agent run`](vendor-parity.md#ynh-agent-run) | 2 U | 1 U | 1 N | 3 U |
| [`ynd export`](vendor-parity.md#ynd-export) | none | none | none | none |

| Limit | Cells | Issue |
|---|---|---|
| [L43](vendor-parity.md#l43-permission-levels-not-yet-shown-live-through-ynh), permission levels | 15 U, on all four | [ynh #1333](https://github.com/eyelock/ynh/issues/1333), v0.20.0 |
| [L46](vendor-parity.md#l46-opencode-tool-deny-not-shown-live), OpenCode tool deny | 2 U | [ynh #1421](https://github.com/eyelock/ynh/issues/1421), v0.20.0 |
| [L42](vendor-parity.md#l42-a-delegate-s-model-and-effort), a native delegate's model and effort | 2 N, on Copilot CLI and OpenCode | none open |
| [L14](vendor-parity.md#l14-copilot-is-not-a-backend), Copilot CLI as an `ynh agent run` backend | 1 N | [ynh #425](https://github.com/eyelock/ynh/issues/425), post-1.0 |

By [rule 2](#the-release-rule), the 17 **U** cells (L43 and L46) block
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
| [`ynh run`](vendor-parity.md#ynh-run) | 1 | 3 | 5 | 17 | 0 |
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
  [L36](vendor-parity.md#l36-the-cursor-backend-not-shown-live)
  ([ynh #1379](https://github.com/eyelock/ynh/issues/1379)).
- **P cells** (such as [L8](vendor-parity.md#l8-cursor-print-mode-skips-two-hooks), print mode
  skips two hooks): work with a limit. Each limit says whose it is.
- **X cells**: Cursor cannot do it; each limit gives the vendor's evidence. Not a ynh gap on any
  tier.

## The first use: the v0.18.0 waiver

Before the tiers existed, [ynh #729](https://github.com/eyelock/ynh/issues/729)'s Done-when named
Cursor alongside the four core vendors. Cursor could not be shown live (Cursor's Workspace Trust and
licence blocked the runs), and v0.18.0's acceptance stalled until a decision waived it, recorded on
2026-11-14 in [the decisions on ynh #729](https://github.com/eyelock/ynh/issues/729#issuecomment-6875830532):
Cursor not required for v0.18.0, its cells left **U**, "a waiver, not a verification".

Under this page's rule that waiver is no longer needed: Cursor is extended, so shipping v0.18.0 with
Cursor not shown live is the rule applied, and no later release needs a waiver for an extended
vendor.

## Not yet defined here

The other parts of the tiers are their own issues, on the same milestone, and will be added to or
linked from this page when they merge:

- Where open-source and other harnesses are placed, and the reason for the default:
  [ynh #882](https://github.com/eyelock/ynh/issues/882).
- How a vendor moves between tiers, and who decides:
  [ynh #883](https://github.com/eyelock/ynh/issues/883).
- A Support tier on every vendor in [Vendor Feature Parity](vendor-parity.md):
  [ynh #884](https://github.com/eyelock/ynh/issues/884).
- A user page on what each tier means in practice:
  [ynh #885](https://github.com/eyelock/ynh/issues/885).
