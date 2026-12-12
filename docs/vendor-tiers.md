# Vendor Support Tiers

ynh supports each vendor at one of two tiers: **core** or **extended**. The tier says what a release
of ynh guarantees for that vendor, and whether a gap on it can hold a release back.

- **Decided:** 2026-11-15, recorded on [ynh #881](https://github.com/eyelock/ynh/issues/881).
- **Checked against:** `develop` at [a2679134](https://github.com/eyelock/ynh/commit/a2679134),
  2026-12-11.

This page is the definition. Other pages cite it rather than restate it. What each vendor receives
from a harness, cell by cell, is in [Vendor Feature Parity](vendor-parity.md). How each vendor is
launched is in [Vendor Support](vendors.md).

## The tiers

| Tier | Vendors (`ynh vendors` name) | Guarantee | A gap on it |
|---|---|---|---|
| **Core** | Claude Code (`claude`), Codex (`codex`), Copilot CLI (`copilot`), OpenCode (`opencode`) | Works live on every release. Every feature the release claims is shown live on each core vendor before the release ships. | Blocks the release. |
| **Extended** | Cursor (`cursor`), and any open-source or other harness beyond the four core vendors | Best effort. A feature may ship unverified on it. | Never blocks a release. |

Every vendor `ynh vendors` lists is in exactly one tier. A vendor that is not named in the core row
is extended.

## The release rule

1. A release's **Done-when** names **core vendors only**. Each feature it claims is shown live on
   Claude Code, Codex, Copilot CLI and OpenCode, and a gap on any of the four blocks the release
   until it is fixed or the claim is withdrawn.
2. **Extended vendors** are listed in the release's record with their own **evidence level** for
   that release, one of:

   | Evidence level | Meaning |
   |---|---|
   | **live** | Shown live on the release's build, on a named vendor version. |
   | **unverified** | Not shown live on the release's build. Nothing is claimed for it. |
   | **deferred** | Not shown live on the release's build; the live check is planned for a later release. |

3. An extended vendor at `unverified` or `deferred` is allowed. It is not a waiver and needs no
   decision: the tier already allows it.

On [Vendor Feature Parity](vendor-parity.md), an extended vendor's **U** cell is therefore an
allowed state, not a defect. A core vendor's **U** cell is a gap the release must close.

## Cursor under this rule

Cursor is extended. Its cells on [Vendor Feature Parity](vendor-parity.md) on `develop` at
[a2679134](https://github.com/eyelock/ynh/commit/a2679134), counted by mark:

| Surface | Y | P | X | U | N |
|---|---|---|---|---|---|
| [`ynh run`](vendor-parity.md#ynh-run) | 2 | 1 | 4 | 17 | 0 |
| [`ynh agent run`](vendor-parity.md#ynh-agent-run) | 0 | 0 | 5 | 6 | 0 |
| [`ynd export`](vendor-parity.md#ynd-export) | 5 | 3 | 1 | 3 | 0 |

How each kind of cell is classed under the tiers:

- **U cells** (limits [L1](vendor-parity.md#l1-project-instructions-on-cursor),
  [L11](vendor-parity.md#l11-cursor-workspace-folders),
  [L26](vendor-parity.md#l26-cursor-packages-drop-rule-bodies-and-commands-need-a-slash-prompt),
  [L29](vendor-parity.md#l29-agent-plugins-on-claude-code-and-cursor),
  [L33](vendor-parity.md#l33-cursor-package-mcp-tools-need-approval-in-print-mode),
  [L35](vendor-parity.md#l35-cursor-under-ynh-run-not-shown-live),
  [L36](vendor-parity.md#l36-the-cursor-backend-not-shown-live),
  [L38](vendor-parity.md#l38-cursor-resume-and-interactive-trust-across-snapshots-not-shown-live),
  and the `all` permission row's
  [L43](vendor-parity.md#l43-permission-levels-not-yet-shown-live-through-ynh)): `unverified` or
  `deferred`, as each limit says. Allowed; none blocks a release.
- **P cells** (such as [L8](vendor-parity.md#l8-cursor-print-mode-skips-two-hooks), print mode
  skips two hooks): work with a limit. Each limit says whose it is.
- **X cells**: Cursor cannot do it; each limit gives the vendor's evidence. Not a ynh gap on any
  tier.
- **N cells**: none today. A ynh gap on Cursor would be filed and scheduled like any other, but it
  would not block a release.

## The first use: the v0.18.0 waiver

Before the tiers existed, [ynh #729](https://github.com/eyelock/ynh/issues/729)'s Done-when named
Cursor alongside the four core vendors. Cursor could not be shown live (Cursor's Workspace Trust and
licence blocked the runs), and v0.18.0's acceptance stalled until a decision waived it, recorded on
2026-11-14 in [the decisions on ynh #729](https://github.com/eyelock/ynh/issues/729#issuecomment-6875830532):
Cursor not required for v0.18.0, its cells left **U**, "a waiver, not a verification".

Under this page's rule that waiver is no longer needed: Cursor is extended, so v0.18.0's record of
Cursor as unverified is the rule applied, and no later release needs a waiver for an extended
vendor.

## Not yet defined here

These parts of the tiers are their own issues, on the same milestone, and will be added to or
linked from this page when they merge:

- Where open-source and other harnesses are placed, and the reason for the default:
  [ynh #882](https://github.com/eyelock/ynh/issues/882).
- How a vendor moves between tiers, and who decides:
  [ynh #883](https://github.com/eyelock/ynh/issues/883).
- A Support tier on every vendor in [Vendor Feature Parity](vendor-parity.md):
  [ynh #884](https://github.com/eyelock/ynh/issues/884).
- A user page on what each tier means in practice:
  [ynh #885](https://github.com/eyelock/ynh/issues/885).
