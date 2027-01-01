# Vendor Feature Parity

What each vendor receives from a harness, on each surface ynh has: `ynh run`, `ynh agent run` and `ynd export`. Every cell that is not **Y** names a limit, and every limit says whose it is.

- **ynh version:** v0.17.0, as on `release/v0.17.0` [3916dd5](https://github.com/eyelock/ynh/commit/3916dd5): `develop` at [d71026a](https://github.com/eyelock/ynh/commit/d71026a) with the harness manifests stamped 0.17.0. Since `develop` [f2822a1](https://github.com/eyelock/ynh/commit/f2822a1), which included [ynh #721](https://github.com/eyelock/ynh/pull/721), [ynh #725](https://github.com/eyelock/ynh/pull/725), [ynh #726](https://github.com/eyelock/ynh/pull/726) and [ynh #727](https://github.com/eyelock/ynh/pull/727), it adds [ynh #728](https://github.com/eyelock/ynh/pull/728), [ynh #736](https://github.com/eyelock/ynh/pull/736), [ynh #741](https://github.com/eyelock/ynh/pull/741), [ynh #742](https://github.com/eyelock/ynh/pull/742), [ynh #743](https://github.com/eyelock/ynh/pull/743), [ynh #749](https://github.com/eyelock/ynh/pull/749), [ynh #750](https://github.com/eyelock/ynh/pull/750) and [ynh #752](https://github.com/eyelock/ynh/pull/752).
- **Checked on:** 2026-11-05. The verification is recorded in [ynh #716](https://github.com/eyelock/ynh/issues/716) and [ynh #735](https://github.com/eyelock/ynh/issues/735); each limit below links the pull request or run that proved it. Each column was checked by its own run:
  - **Claude Code** 2.1.318, **Codex** (codex-cli 0.166.0), **Copilot CLI** 1.0.105 and **OpenCode** 2.2.3: live runs through ynh at `develop` [958b7a3](https://github.com/eyelock/ynh/commit/958b7a3), and on the branches of the four pull requests above for the cells they changed. Copilot CLI's marketplace index ([L28](#l28-copilot-marketplace-index)) was checked live at `develop` [1c68ebe](https://github.com/eyelock/ynh/commit/1c68ebe). The release verification re-ran the cells of L6, L9, L12, L29, L30, L31 and L37 live on the same four versions at `release/v0.17.0` [3916dd5](https://github.com/eyelock/ynh/commit/3916dd5), 2026-11-05 (the release verification, in the body of [ynh #753](https://github.com/eyelock/ynh/pull/753)).
  - **`delegates_to` rows** (`ynh run`, split by transport for v0.18.0): live on 2026-11-14: the v0.18.0 acceptance run at `develop` [ce97443](https://github.com/eyelock/ynh/commit/ce974435), on Claude Code 2.1.325, codex-cli 0.166.0, Copilot CLI 1.0.110, OpenCode 2.2.3 and cursor-agent 2026.11.05-86047df, and the re-verification on a fresh build of `develop` at [c2690e2d](https://github.com/eyelock/ynh/commit/c2690e2d) ([L40](#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live), [L12](#l12-delegates-carry-only-part-of-a-harness), [L39](#l39-a-parent-s-model-answers-a-delegate-s-question-not-a-person)). Re-run live on 2026-11-26, the v0.18.0 acceptance, on a fresh build of `develop` at [f585e32c](https://github.com/eyelock/ynh/commit/f585e32c), under the trust gate ([ynh #970](https://github.com/eyelock/ynh/pull/970)), on Claude Code 2.1.332, codex-cli 0.166.0, Copilot CLI 1.0.113 and OpenCode 2.2.3, through both A2A routes (ynh's MCP tools and the `a2a` CLI) and `transport: native`; Cursor waived. The rest of the page is as checked for v0.17.0.
  - **Cursor**, `ynd export` column: a package loaded live into cursor-agent 2026.11.05-86047df, at `develop` [c29ebd6](https://github.com/eyelock/ynh/commit/c29ebd6), whose export code is the same as at f2822a1. The record is on [ynh #735](https://github.com/eyelock/ynh/issues/735). [ynh #742](https://github.com/eyelock/ynh/pull/742), merged at `develop` [fbe9e14](https://github.com/eyelock/ynh/commit/fbe9e14), then stopped the export writing `.cursorrules` and `AGENTS.md`. A live load of the package it writes is deferred to a later release.
  - **Cursor**, `ynh run` and `ynh agent run` columns: not run live in this verification. Their live check is deferred to a later release. Run live since, on 2026-12-23 with cursor-agent 2026.11.22-e9042b2, for three `ynh agent run` cells: Backend (a worker ran a turn), Hooks and Session context (a harness's hooks did not run; [L36](#l36-the-cursor-backend-not-shown-live)). Four `ynh run` cells were shown live before it, through `ynh run -v cursor`, and were not re-checked: Hooks ([ynh #621](https://github.com/eyelock/ynh/pull/621), cursor-agent 2026.10.01-e373342, and [L8](#l8-cursor-print-mode-skips-two-hooks)), Session context ([ynh #627](https://github.com/eyelock/ynh/pull/627)), Resume ([ynh #714](https://github.com/eyelock/ynh/pull/714), cursor-agent 2026.10.22) and focuses ([Focus](focus.md), cursor-agent 2026.10.22). Those `ynh run` runs were made when Cursor started in the run directory; from v0.19.0 a person's own run starts in the project and delivers no hooks or session context ([L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live)). Every other Cursor cell on these two surfaces is U ([L35](#l35-cursor-under-ynh-run-not-shown-live), [L36](#l36-the-cursor-backend-not-shown-live)), or N or X with its own limit.

This page is the only copy of this table. Other pages link here rather than repeat it. `make check-vendor-parity` checks the page against ynh (`scripts/parity-page.sh`, [ynh #718](https://github.com/eyelock/ynh/issues/718)): it fails when a vendor that `ynh vendors` reports has no column, when a cell outside the Support tier row is not a legend mark or a non-Y cell names no limit, when a limit has no Owner or Evidence, when an N limit links no issue, when a Hooks, Session context or Workspace folders cell contradicts what the vendor's adapter declares, when a vendor's support tier is not the one [Vendor Support Tiers](vendor-tiers.md) gives it, and when another page holds a copy of the table. How each vendor is launched, and where its files go, is in [Vendor Support](vendors.md). The exact model, effort and memory setting each vendor receives is in [Model, effort, context and memory](levers.md).

## Legend

| Mark | Meaning |
|---|---|
| **Y** | Works. |
| **P** | Works, with a limit. The limit says what is missing and whose it is. |
| **N** | Does not work, and is ynh's to fix. The limit names its issue and milestone, or says there is none yet. |
| **X** | Does not work because the vendor cannot do it. The limit gives the vendor's evidence. |
| **U** | Unverified. The limit says what was checked, and that the live check is deferred to a later release. |
| – | Does not apply: the surface does not exist for that vendor. |

A gap is marked **N** until there is evidence that the vendor cannot do it. Limit ids (`L1`, `L2`, ...) are never reused: a limit that is fixed keeps its id and says what fixed it.

In the [ynd export](#ynd-export) matrix, a cell says what `ynd export` writes into the package, in the form the vendor documents. Whether the vendor then loads the package is its own row, the first: it is Y where a package was loaded into the vendor live. An **X** below it is something a live load showed the vendor ignores, or that the vendor has no place for.

Columns are in the order `ynh vendors` lists the vendors.

The first row of each matrix is the vendor's **support tier**, as [Vendor Support Tiers](vendor-tiers.md) defines it:

| Tier | What a cell not marked Y means for a release |
|---|---|
| **core** | A **U** cell blocks the release until it is shown live. An **N** cell blocks it when the release claims the feature. |
| **extended** | No cell blocks a release. **U** is an allowed state, not a defect. |

## Evidence by release

What each release's pull request records as shown live on that release's own build, and what was not. A run on an earlier build does not count as live for the release, so it is in the last column. Checked on 2026-12-31. The mark on a single cell, and its limit, say more than this table.

| Release | Vendors | Live on the release's build | Not live on the release's build |
|---|---|---|---|
| v0.17.0, [ynh #753](https://github.com/eyelock/ynh/pull/753) | core | A one-shot `ynh run` on all four: instructions, project instructions, rules, skills, an agent and a workspace folder. Also the limits its report lists as run. | The other cells. Those shown live were run on earlier builds (**Checked on**, above). |
| | Cursor | None. | Every cell. Shown live on earlier builds only: `ynd export`, except its U cells, and hooks, session context, resume and focuses under `ynh run`. |
| v0.18.0, [ynh #1050](https://github.com/eyelock/ynh/pull/1050) | core | Not stated. The record lists 17 delegate checks and 22 trust gate checks as passed, but not on which vendors, or whether live. | The other cells. `delegates_to` was shown live on all four at `develop` [f585e32c](https://github.com/eyelock/ynh/commit/f585e32c), an earlier build. |
| | Cursor | None recorded. | Every cell, waived for this release ([the decision](https://github.com/eyelock/ynh/issues/729#issuecomment-6875830532)). |
| v0.19.0, [ynh #1323](https://github.com/eyelock/ynh/pull/1323) | core | Delegate permission levels on all four; ynh's MCP tools in a Codex and a Claude Code parent; a Codex delegate's skills. | The other cells: the record names no live run of them. |
| | Cursor | A one-shot run and the `--install` skill link. | The other cells. |
| v0.19.2, [ynh #1383](https://github.com/eyelock/ynh/pull/1383) | core | None: stand-in CLIs only, no model call. | Every cell. |
| | Cursor | None: a stand-in CLI only, no model call. | Every cell. |

For Cursor, a cell that was not live is **deferred** when an open issue holds its live check ([ynh #751](https://github.com/eyelock/ynh/issues/751), [ynh #739](https://github.com/eyelock/ynh/issues/739) or [ynh #744](https://github.com/eyelock/ynh/issues/744)), and **unverified** when none does. [Vendor Support Tiers](vendor-tiers.md#the-release-rule) defines these levels, for extended vendors only.

The pull requests of v0.18.2 ([ynh #1106](https://github.com/eyelock/ynh/pull/1106)) and v0.19.1 ([ynh #1344](https://github.com/eyelock/ynh/pull/1344)) name no vendor shown live in their description. v0.17.1, v0.17.2, v0.18.1, v0.19.3 and v0.19.4 were not checked for this table.

## ynh run

What a harness delivers when you launch it with `ynh run` (or its launcher), interactive or one-shot.

| Feature | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| Support tier | core | core | core | extended | core |
| Instructions | Y | Y | Y | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | Y |
| Project instructions (the project's own `AGENTS.md` or `CLAUDE.md`) | Y | Y | Y | U [L1](#l1-project-instructions-on-cursor) | Y |
| Skills | Y | Y | Y | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | Y |
| Agents | Y | P [L31](#l31-codex-agents-cannot-restrict-tools) | Y | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | Y |
| Rules | P [L2](#l2-rules-are-always-on) | P [L2](#l2-rules-are-always-on) | P [L2](#l2-rules-are-always-on) | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | P [L2](#l2-rules-are-always-on) |
| Commands | Y | P [L3](#l3-codex-commands-arrive-as-skills) | P [L32](#l32-copilot-commands-under-ynh-run) | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | P [L4](#l4-opencode-commands-in-a-one-shot-prompt) |
| MCP servers | Y | Y | Y | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | Y |
| MCP isolation (`mcp_isolation`, `--isolated-mcp`) | Y | Y | Y | X [L6](#l6-mcp-isolation) | Y |
| Hooks | Y | P [L7](#l7-codex-hooks-need-an-accepted-harness) | Y | P [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | P [L9](#l9-opencode-has-no-session-end-event) |
| Session context (`on_session_start` output) | Y | P [L7](#l7-codex-hooks-need-an-accepted-harness) | Y | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | Y |
| Profiles | Y | Y | Y | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | Y |
| Focuses, includes, sensors | Y | Y | Y | P [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | Y |
| Workspace folders | Y | P [L10](#l10-codex-workspace-folders-on-resume) | Y | U [L11](#l11-cursor-workspace-folders) | Y |
| `delegates_to`, `transport: a2a` (the default) | P [L40](#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live) | P [L40](#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live) | P [L40](#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live) | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | P [L40](#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live) |
| `delegates_to`, `transport: a2a`: the delegate's workspace grant | Y | Y | Y | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | X [L41](#l41-opencode-reads-outside-folders-without-a-workspace-grant) |
| Tasks and delegate notices in a live interactive session | Y [L52](#l52-tasks-and-notices-in-a-live-session) | P [L52](#l52-tasks-and-notices-in-a-live-session) | Y [L52](#l52-tasks-and-notices-in-a-live-session) | X [L52](#l52-tasks-and-notices-in-a-live-session) | Y [L52](#l52-tasks-and-notices-in-a-live-session) |
| `delegates_to`, `transport: native` | P [L12](#l12-delegates-carry-only-part-of-a-harness) | P [L12](#l12-delegates-carry-only-part-of-a-harness) | P [L12](#l12-delegates-carry-only-part-of-a-harness) | U [L35](#l35-cursor-under-ynh-run-not-shown-live) | P [L12](#l12-delegates-carry-only-part-of-a-harness) |
| `delegates_to`: a model and effort per call, entry and delegate default, `transport: a2a` | Y [L42](#l42-a-delegate-s-model-and-effort) | P [L42](#l42-a-delegate-s-model-and-effort) | P [L42](#l42-a-delegate-s-model-and-effort) | U [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live) | P [L42](#l42-a-delegate-s-model-and-effort) |
| `delegates_to`: a model and effort per entry and delegate default, `transport: native` | P [L42](#l42-a-delegate-s-model-and-effort) | P [L42](#l42-a-delegate-s-model-and-effort) | N [L42](#l42-a-delegate-s-model-and-effort) | U [L35](#l35-cursor-under-ynh-run-not-shown-live) | N [L42](#l42-a-delegate-s-model-and-effort) |
| Resume (`--resume`, with or without a prompt) | Y | P [L30](#l30-codex-resumes-a-prompt-one-shot-only) | Y | U [L38](#l38-cursor-resume-and-interactive-trust-not-shown-live) | P [L51](#l51-opencode-keeps-a-resumed-session-s-model) |
| Own `ynh.session` record from `ynh run` | Y | Y | Y | Y | Y |
<!-- TODO(live): the three permission-level rows stay U until each cell is shown live through ynh on what ships; then set each Y, or X with L17. Cursor none is X only if it ships refused. -->
| Vendor telemetry through the relay (`--telemetry-relay`) | Y [L13](#l13-ynh-run-does-not-wire-every-vendor-s-own-telemetry) | Y [L19](#l19-vendor-telemetry-through-the-relay) | Y | X [L19](#l19-vendor-telemetry-through-the-relay) | Y [L19](#l19-vendor-telemetry-through-the-relay) |
| Permission level `none` (one-shot runs and delegates) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | P [L49](#l49-codex-at-none-has-no-shell-so-it-reads-no-files) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | X [L17](#l17-auto-approve-edits) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) |
| Permission level `edits` (one-shot runs and delegates) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | X [L17](#l17-auto-approve-edits) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | X [L17](#l17-auto-approve-edits) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) |
| Tool deny (`tools.deny`, for example `Agent`) | Y | P [L44](#l44-codex-denies-only-the-shell-tool-cursor-denies-none) | P [L45](#l45-copilot-cannot-deny-a-subagent-tool) | X [L44](#l44-codex-denies-only-the-shell-tool-cursor-denies-none) | Y [L46](#l46-what-a-tool-deny-covers-on-opencode) |
| Per-server MCP tool filter (`mcp_servers.<name>.tools`) | P [L48](#l48-per-server-mcp-tool-allow-and-deny-are-not-on-every-vendor) | P [L48](#l48-per-server-mcp-tool-allow-and-deny-are-not-on-every-vendor) | P [L48](#l48-per-server-mcp-tool-allow-and-deny-are-not-on-every-vendor) | P [L48](#l48-per-server-mcp-tool-allow-and-deny-are-not-on-every-vendor) | P [L48](#l48-per-server-mcp-tool-allow-and-deny-are-not-on-every-vendor) |
| Permission level `all` (one-shot runs and delegates; the default) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) |

## ynh agent run

Where the backends of `ynh agent run` differ. Its flags and behaviour are in [The Agent Loop](agent.md).

| Feature | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| Support tier | core | core | core | extended | core |
| Backend (`--backend`) | Y | Y | N [L14](#l14-copilot-is-not-a-backend) | Y | Y |
| Hooks | Y | Y | – | N [L36](#l36-the-cursor-backend-not-shown-live) | P [L9](#l9-opencode-has-no-session-end-event) |
| Session context (`on_session_start` output) | Y | Y | – | N [L36](#l36-the-cursor-backend-not-shown-live) | Y |
| MCP isolation (`mcp_isolation`) | Y | Y | – | X [L6](#l6-mcp-isolation) | Y |
| Effort (`--effort`, `default_effort`, `agent.effort`) | Y | Y | – | X [L16](#l16-cursor-and-opencode-have-no-effort-setting) | X [L16](#l16-cursor-and-opencode-have-no-effort-setting) |
| `--auto-approve none` | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | – | X [L17](#l17-auto-approve-edits) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) |
| `--auto-approve edits` | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) | X [L17](#l17-auto-approve-edits) | – | X [L17](#l17-auto-approve-edits) | U [L43](#l43-permission-levels-not-yet-shown-live-through-ynh) |
| `--auto-approve all` | Y | Y | – | U [L36](#l36-the-cursor-backend-not-shown-live) | Y |
| `--sandbox srt` | Y | Y | – | U [L36](#l36-the-cursor-backend-not-shown-live) | P [L18](#l18-sandbox-srt) |
| Tool deny (`tools.deny`) | Y | P [L44](#l44-codex-denies-only-the-shell-tool-cursor-denies-none) | – | X [L44](#l44-codex-denies-only-the-shell-tool-cursor-denies-none) | Y [L46](#l46-what-a-tool-deny-covers-on-opencode) |
| Telemetry (ynh's own spans and events) | Y | Y | – | U [L36](#l36-the-cursor-backend-not-shown-live) | Y |
| Vendor telemetry through the relay (`--telemetry-relay`) | Y | Y | – | X [L19](#l19-vendor-telemetry-through-the-relay) | Y [L19](#l19-vendor-telemetry-through-the-relay) |

## ynd export

What a package from `ynd export` carries, and whether the vendor loads it. The file each row becomes is in [Export Output by Vendor](vendors.md#export-output-by-vendor).

| Feature | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| Support tier | core | core | core | extended | core |
| The vendor loads the package | Y | Y | Y | Y | X [L27](#l27-opencode-reads-no-packages) |
| Skills | Y | Y | Y | Y | – |
| Agents | Y | X [L22](#l22-a-codex-plugin-carries-only-skills-hooks-and-mcp-servers) | Y | Y | – |
| Rules | X [L23](#l23-rules-in-claude-code-and-copilot-packages) | X [L22](#l22-a-codex-plugin-carries-only-skills-hooks-and-mcp-servers) | X [L23](#l23-rules-in-claude-code-and-copilot-packages) | U [L26](#l26-cursor-packages-drop-rule-bodies-and-commands-need-a-slash-prompt) | – |
| Commands | Y | X [L22](#l22-a-codex-plugin-carries-only-skills-hooks-and-mcp-servers) | P [L24](#l24-commands-in-a-copilot-package) | P [L26](#l26-cursor-packages-drop-rule-bodies-and-commands-need-a-slash-prompt) | – |
| Instructions | X [L20](#l20-claude-code-and-copilot-plugins-carry-no-instructions) | X [L21](#l21-a-codex-plugin-carries-no-instructions) | X [L20](#l20-claude-code-and-copilot-plugins-carry-no-instructions) | X [L34](#l34-a-cursor-plugin-carries-no-instructions) | – |
| Hooks | Y | P [L25](#l25-codex-package-hooks-and-mcp-tools-need-approval) | Y | P [L8](#l8-cursor-print-mode-skips-two-hooks) | – |
| MCP servers | Y | P [L25](#l25-codex-package-hooks-and-mcp-tools-need-approval) | P [L37](#l37-copilot-package-mcp-tools-need-approval) | U [L33](#l33-cursor-package-mcp-tools-need-approval-in-print-mode) | – |
| Delegates | P [L12](#l12-delegates-carry-only-part-of-a-harness) | X [L22](#l22-a-codex-plugin-carries-only-skills-hooks-and-mcp-servers) | P [L12](#l12-delegates-carry-only-part-of-a-harness) | P [L12](#l12-delegates-carry-only-part-of-a-harness) | – |
| Merged export (`--merged`) | Y | Y | Y | Y | X [L27](#l27-opencode-reads-no-packages) |
| Marketplace index (`ynd marketplace build`) | Y | Y | Y [L28](#l28-copilot-marketplace-index) | Y | X [L27](#l27-opencode-reads-no-packages) |
| Agent Plugins package (`--format agent-plugin`) | P [L29](#l29-agent-plugins-on-claude-code-and-cursor) | Y | Y | U [L29](#l29-agent-plugins-on-claude-code-and-cursor) | X [L27](#l27-opencode-reads-no-packages) |

## Limits

### L1: Project instructions on Cursor

- **What:** whether Cursor reads the project's own instructions file under `ynh run` is unverified. The live check is deferred to a later release.
- **Owner:** unknown until verified.
- **Evidence:** checked: Cursor's docs say `AGENTS.md` is read from a project's root and subdirectories ([Rules](https://cursor.com/docs/context/rules)). A person's own `ynh run` on Cursor starts in the project from v0.19.0 ([Vendor Notes](vendors.md#vendor-notes)), where Cursor reads the project's own file, but ynh puts nothing of the harness there; the older runs below were made when it started in the run directory. The live runs on 2026-11-05 showed Claude Code, Codex, Copilot CLI and OpenCode reading the project's file under `ynh run`. Deferred: a live `ynh run -v cursor` that shows whether Cursor reads it. No Cursor run under `ynh run` completed in this verification.
- **Tracking:** [ynh #751](https://github.com/eyelock/ynh/issues/751), v0.18.0: the live check is deferred to a later release. [ynh #716](https://github.com/eyelock/ynh/issues/716) records the v0.17.0 verification.
- **Workaround:** none recorded.
- **Detail:** [Project Instructions](artifacts.md#project-instructions).

### L2: Rules are always on

- **What:** on Claude Code, Codex and Copilot CLI, rules reach the model only by being appended to the instructions it reads. On OpenCode they are composed into `.opencode/AGENTS.md`. Either way a rule is always on, with no path scoping.
- **Owner:** the vendor. None of them reads a harness's rules from where ynh loads the harness; OpenCode 2 has no rules at all.
- **Evidence:** [ynh #695](https://github.com/eyelock/ynh/pull/695).
- **Tracking:** none.
- **Workaround:** on Cursor, ynh writes rules as native `.mdc` files that keep their scoping ([Rules](artifacts.md#rules)); a person's own `ynh run` on Cursor carries a rule with globs that way, not yet shown live ([L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live)), and whether Cursor applies the ones `--install` links is unverified ([L35](#l35-cursor-under-ynh-run-not-shown-live)).
- **Detail:** [Rules](artifacts.md#rules).

### L3: Codex commands arrive as skills

- **What:** Codex reads no command files from a project, so under `ynh run` each `commands/<name>.md` is written as a skill, `.codex/skills/<name>/SKILL.md`. Codex lists it as `<harness>:<name>` and you invoke it by name, not as a slash command. Frontmatter other than `description` is dropped, and `$ARGUMENTS` is not substituted. When the harness also has a skill with the same name, the skill is kept and the command is not written, with the warning `command "<name>": a skill of the same name exists, so the command is not written as a skill`. A person's own run, or a delegate, of a harness that has commands and no skills gets none of them: nothing gives Codex a session home, and nothing is written into the folder.
- **Owner:** the vendor.
- **Evidence:** live on codex-cli 0.166.0, 2026-11-05, [ynh #721](https://github.com/eyelock/ynh/pull/721).
- **Tracking:** [ynh #720](https://github.com/eyelock/ynh/issues/720), v0.17.0.
- **Workaround:** write the command as a skill.
- **Detail:** [Commands](artifacts.md#commands).

### L4: OpenCode commands in a one-shot prompt

- **What:** `ynh run` with a prompt uses `opencode run`, which has no flag to run a command, so `/name` reaches the model as plain text. Commands do run through OpenCode's command API (`GET /api/command`, `POST /api/session/{id}/command`). The interactive TUI was not driven.
- **Owner:** the vendor.
- **Evidence:** live on OpenCode 2.2.3, 2026-11-05, [ynh #707](https://github.com/eyelock/ynh/pull/707).
- **Tracking:** none. Expanding `/name` inside ynh before `opencode run` was deferred past v0.17.0.
- **Workaround:** ask for the command in words, or ship it as a skill.
- **Detail:** [Vendor Notes](vendors.md#vendor-notes).

### L5: Codex MCP servers did not get env_passthrough (fixed)

- **What:** under Codex, a harness's MCP server did not receive the variables named in `env_passthrough`, so a server configured through one, such as ynm with `YNM_HOME`, fell back to its default (for ynm, the real `~/.ynm`). Fixed: ynh now names each `env_passthrough` variable to Codex with `-c mcp_servers.<name>.env_vars=[...]` for every stdio server, on one-shot, interactive, resumed and `ynh agent run` launches.
- **Owner:** ynh.
- **Evidence:** live on codex-cli 0.166.0, 2026-11-05: `YNM_HOME=<scratch> ynh run <harness> -v codex`, then ynm's `memory_status`, reported the default store before the fix and the scratch store after it, also with `--resume` and `ynh agent run --backend codex` ([ynh #726](https://github.com/eyelock/ynh/pull/726)). The interactive launch is covered by a launch-arguments test, not a live run.
- **Tracking:** [ynh #723](https://github.com/eyelock/ynh/issues/723), v0.17.0, fixed by [ynh #726](https://github.com/eyelock/ynh/pull/726).
- **Workaround:** none needed. A `ynh image` is covered too: the run in the container writes the passthrough names file when it composes the MCP servers.
- **Detail:** [Credentials](mcp.md#credentials-var-and-env-passthrough).

### L6: MCP isolation

- **What:** isolation runs with only the harness's MCP servers. It works under `ynh run` on Claude Code, Codex, Copilot CLI and OpenCode, and under `ynh agent run` on the Claude Code, Codex and OpenCode backends. It does not work on Cursor, which gets a `warning:` line and loads your own servers too.
- **Owner:** the vendor for Cursor, whose cells are **X**. On the other cells there is no limit left.
- **Evidence:** live runs on Codex, Copilot CLI and OpenCode, and Cursor's documentation:
  - **Codex**, codex-cli 0.166.0, live through `ynh run`, 2026-11-06: a probe MCP server in `$CODEX_HOME/config.toml` started without isolation and did not with `--isolated-mcp`, while the harness's own probe server started in both. Codex has `codex mcp list --json` and `-c mcp_servers.<name>.enabled=false`; `codex exec --ignore-user-config` exists too but only on `exec`, so it cannot serve an interactive launch.
  - **Copilot CLI**, 1.0.106, live through `ynh run`, 2026-11-06: the same probe in `$COPILOT_HOME/mcp-config.json`, with the same result, using `copilot mcp list --json` and `--disable-mcp-server <name>`. This replaces the 1.0.105 result of the release verification, where only the built-ins could be turned off.
  - **OpenCode**, 2.2.3, live through `ynh run`, 2026-11-06: a server in the global `opencode.json` did not start even without isolation, since `OPENCODE_CONFIG_DIR` replaces the global config directory (`opencode debug config` lists no global source when it is set). A server in the project's `opencode.json` started without isolation and did not with it, and the harness's own server started in both. The "no isolation" claim recorded before was wrong for the global config.
  - **`ynh agent run`**, live 2026-11-06 with a harness that sets `mcp_isolation`, a probe server in the operator's Codex config and another in the worktree's OpenCode `opencode.json`: on the Codex backend the operator's probe started without isolation and not with it; on the OpenCode backend the worktree's probe started without it and not with it; the harness's probe started in every run. The worker's environment is smaller than ynh's, so the vendor is asked which servers it would load under the worker's environment and in its worktree.
  - **Cursor**, cursor-agent 2026.11.05-86047df, **from documentation, not a live run** (no Cursor licence was available): [Cursor's MCP page](https://cursor.com/docs/mcp) documents `~/.cursor/mcp.json` and `.cursor/mcp.json` and only an in-app toggle for turning servers off. `cursor-agent --help` has no flag for it (`--approve-mcps` only approves); `cursor-agent mcp disable <name>` persists to the user's own state, which a launch must not rewrite; and the bundle reads no environment variable that moves its config. The live check is deferred with the rest of the Cursor `ynh run` column ([L35](#l35-cursor-under-ynh-run-not-shown-live)).
- **Tracking:** [ynh #731](https://github.com/eyelock/ynh/issues/731), v0.18.0.
- **Workaround:** none for Cursor.
- **Detail:** [Running with only the harness's servers](mcp.md#running-with-only-the-harness-s-servers).

### L7: Codex hooks need an accepted harness

- **What:** Codex runs a hook only when it trusts it. `ynh run` and `ynh agent run --backend codex` grant that trust for one run (see [L15](#l15-a-codex-worker-ran-no-hooks-fixed) and [Codex hook trust](hooks.md#codex-hook-trust)), under the same rule: only an installed harness that is accepted and unchanged in `ynh trust`. Otherwise Codex skips the hooks, and with them the `on_session_start` context, and ynh prints a line saying so.
- **Owner:** ynh, by design: it grants trust only to a harness you have accepted.
- **Evidence:** codex-cli 0.166.0, [ynh #701](https://github.com/eyelock/ynh/pull/701).
- **Tracking:** none.
- **Workaround:** `ynh trust accept local/<name>`. A harness run from a path (`ynh run ./dir`) must be installed first.
- **Detail:** [Codex hook trust](hooks.md#codex-hook-trust).

### L8: Cursor print mode skips two hooks

- **What:** when Cursor runs non-interactively (`cursor-agent -p`), `before_prompt` and `on_stop` do not fire. A person's own `ynh run` gives Cursor the harness's hooks as a plugin's ([L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live)); which of them print mode runs from a plugin has not been checked, and ynh prints the same warning. The other four events do. On the `ynh agent run --backend cursor` worker, a harness's hooks do not run ([L36](#l36-the-cursor-backend-not-shown-live)). ynh warns, naming each event. The hooks of a package from `ynd export -v cursor` behave the same in `cursor-agent -p`: four of the six fire.
- **Owner:** the vendor. `cursor-agent -p` run directly, without ynh, skips them too.
- **Evidence:** cursor-agent 2026.10.22-27dcf5f, 2026-11-05, [ynh #710](https://github.com/eyelock/ynh/pull/710). For a package: live on cursor-agent 2026.11.05-86047df, 2026-11-05, at `develop` c29ebd6 ([ynh #735](https://github.com/eyelock/ynh/issues/735)). Under `ynh agent run --backend cursor`, on 2026-12-23 with cursor-agent 2026.11.22-e9042b2, a harness's `on_session_start` and `before_tool` hooks did not run ([L36](#l36-the-cursor-backend-not-shown-live)).
- **Tracking:** none.
- **Workaround:** none verified. The interactive CLI is untested.
- **Detail:** [Hooks Cursor's CLI does not run](hooks.md#hooks-cursor-s-cli-does-not-run).

### L9: OpenCode has no session-end event

- **What:** `on_session_end` never fires on OpenCode. The other five events do.
- **Owner:** the vendor: OpenCode 2 has no such event.
- **Evidence:** live on OpenCode 2.2.3, 2026-11-05, at `release/v0.17.0` [3916dd5](https://github.com/eyelock/ynh/commit/3916dd5) (the release verification, in the body of [ynh #753](https://github.com/eyelock/ynh/pull/753)), on both surfaces. `ynh run -v opencode` printed `warning: hook event on_session_end has no equivalent on opencode, so it is not written`, and the hook log shows `on_session_start`, `before_prompt`, `before_tool`, `after_tool` and `on_stop`, with no `on_session_end`. `ynh agent run --backend opencode` printed the same warning and fired `on_session_start`. Background: [Events a vendor cannot express](hooks.md#events-a-vendor-cannot-express).
- **Tracking:** none.
- **Workaround:** none.
- **Detail:** [OpenCode hooks are a generated plugin](hooks.md#opencode-hooks-are-a-generated-plugin).

### L10: Codex workspace folders on resume

- **What:** `codex exec resume` rejects `--add-dir`, so a resume with a prompt, and each later turn of `ynh agent run`, passes the granted folders as `writable_roots`. That key takes effect only under the `workspace-write` sandbox. `codex exec` defaults to read-only, and ynh does not change Codex's sandbox; it warns on stderr instead.
- **Owner:** the vendor.
- **Evidence:** codex-cli 0.166.0, [ynh #700](https://github.com/eyelock/ynh/pull/700).
- **Tracking:** none.
- **Workaround:** run Codex under the `workspace-write` sandbox, for example with `sandbox_mode` in Codex's `config.toml`.
- **Detail:** [Per vendor](workspace.md#per-vendor).

### L11: Cursor workspace folders

- **What:** Cursor receives `--add-dir` for each granted folder, but whether the grant changes what Cursor can reach is unverified. The live check is deferred to a later release.
- **Owner:** unknown until verified.
- **Evidence:** verified: Cursor's own help documents the flag (`agent --help`, 2026.10.22: "Add an additional workspace root directory", repeatable), and ynh passes it ([Per vendor](workspace.md#per-vendor)). On cursor-agent 2026.10.22-27dcf5f, in print mode with `--sandbox enabled`, Cursor wrote outside the project with or without the flag, so no folder was found that it cannot reach without it ([ynh #698](https://github.com/eyelock/ynh/pull/698)). Deferred: a live `ynh run -v cursor` that shows what the grant changes. No Cursor run under `ynh run` completed in the live runs on 2026-11-05.
- **Tracking:** [ynh #751](https://github.com/eyelock/ynh/issues/751), v0.18.0: the live check is deferred to a later release. [ynh #716](https://github.com/eyelock/ynh/issues/716) records the v0.17.0 verification.
- **Workaround:** none needed to launch; the folder is passed either way.
- **Detail:** [Per vendor](workspace.md#per-vendor).

### L12: Delegates carry only part of a harness

- **What:** this limit is `transport: native`'s only. An `a2a` delegate, the default, is its own ynh session, reaches no vendor as an agent, and carries its own MCP servers, hooks and workspace grant (on OpenCode the grant shuts nothing out, [L41](#l41-opencode-reads-outside-folders-without-a-workspace-grant); [L40](#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live)). Under `transport: native`, a delegate reaches the vendor as an agent carrying its instructions. On Claude Code it also carries its MCP servers, offered once, as `<name>`, through `--agents` (no plugin copy, [ynh #1022](https://github.com/eyelock/ynh/issues/1022); proved on the assembled run directory, and re-run live on 2026-11-27 against ynh 769f43d5 with Claude Code 2.1.332: its init lists one agent (`nprobe`), where before it listed two, and the subagent called `mcp__probe__probe_ping` and got `PROBE-PONG-KUMQUAT`), and a one-shot (headless) run at [level `all`](permission-levels.md), the default, calls their tools with no allow rule. Only below `all` does it need a rule for the subagent's own server, `--allowedTools=mcp__<server>` passed to Claude Code (for a server named `probe`, `mcp__probe`): without one the server starts and no tool is called. That is not the `mcp__plugin_<harness>_<server>` form of a harness's own servers, and ynh adds no such rule. On no vendor does it carry its hooks or workspace folders. Under `ynh run`, OpenCode offers a delegate as a subagent the task tool can call, with its instructions only. `ynd export -v opencode` leaves delegates out with the warning `opencode: skipping N delegates (not supported)`. In an export, a delegate carries only its instructions; on Claude Code its MCP servers are written into the agent, but Claude Code ignores them in a plugin agent (ynd warns).
- **Owner:** ynh.
- **Evidence:** under `ynh run`, live on Claude Code 2.1.318, codex-cli 0.166.0, Copilot CLI 1.0.105 and OpenCode 2.2.3, 2026-11-05, at `release/v0.17.0` [3916dd5](https://github.com/eyelock/ynh/commit/3916dd5) (the release verification, in the body of [ynh #753](https://github.com/eyelock/ynh/pull/753)): a delegate's codeword, set only in its instructions, came back on Claude Code, Codex and Copilot. On Claude Code the delegate's MCP server started (its log shows `initialize` and `tools/list`), and the one-shot run refused the tool call for permission. Codex, Copilot and OpenCode printed `warning: delegate <name> declares MCP servers (<server>) that <vendor> subagents cannot carry; they are not available to it`. The delegate's hooks fired on none of the four. On OpenCode the delegate was not offered as a subagent type (only `explore` and `general`) because its agent file had no `mode`, which OpenCode reads as primary. It is written with `mode: all` now, and a live run on OpenCode 2.2.3, 2026-11-06, on [ynh #762](https://github.com/eyelock/ynh/pull/762) at 84b9e44, called the delegate through the task tool and got its codeword back from it. In an export, the same verification found that Claude Code ignores the MCP servers written into a plugin agent. Background: [MCP Servers of Delegates](mcp.md#mcp-servers-of-delegates). Under `transport: native` for v0.18.0, live on 2026-11-14 at `develop` [ce97443](https://github.com/eyelock/ynh/commit/ce974435): a native delegate's codeword came back on Claude Code 2.1.325, Copilot CLI 1.0.110 and OpenCode 2.2.3; on Codex it was shown in a stability check of 2026-11-13 at `develop` [8ea433e](https://github.com/eyelock/ynh/commit/8ea433ec), and on all four again in the re-verification at `develop` [c2690e2d](https://github.com/eyelock/ynh/commit/c2690e2d). On Cursor a native delegate is refused at `ynh install` and at `ynh run -v cursor` with `Fix: set transport: a2a on this delegate, or run on a vendor with subagents` ([L35](#l35-cursor-under-ynh-run-not-shown-live)). Re-run live, 2026-11-26, at `develop` [f585e32c](https://github.com/eyelock/ynh/commit/f585e32c) under the trust gate, after a person's `ynh trust accept` of the parent: on Claude Code 2.1.332 a native delegate's codeword came back, its MCP server's tool was called with `--allowedTools mcp__probe` and not without it (the server started, no call), its hook did not fire, and its workspace folder was refused; on Copilot CLI 1.0.113 and OpenCode 2.2.3 it carried its instructions only. The gate refuses a native parent that carries an unaccepted delegate's MCP server, and names it in the digest (`MCP server probe: python3 of delegate <name>`). Cursor still refuses it with the same Fix line. Those runs were made before ynh had [permission levels](permission-levels.md) ([ynh #1058](https://github.com/eyelock/ynh/issues/1058)), so their refusals without a rule do not hold at `all`. The allow rule by level, live on Claude Code: on 2026-12-31 at `develop` [aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c), and again on 2027-01-01 at `develop` [8103e78a](https://github.com/eyelock/ynh/commit/8103e78a) with Claude Code 2.1.358, a native delegate's tool was called at `all` with no rule, refused at `edits` with no rule, and called at `edits` with `--allowedTools=mcp__probe`. Level `none` was not run.
- **Tracking:** none: it is what `transport: native` is. [ynh #729](https://github.com/eyelock/ynh/issues/729) (v0.18.0) answered it with `transport: a2a`, the default.
- **Workaround:** use `transport: a2a`, the default, which runs the delegate as its own ynh session ([L40](#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live)); or include the harness (`includes`) rather than delegating to it.
- **Detail:** [delegates_to](harnesses.md#delegates-to-optional), [Delegate sessions](delegate-sessions.md).

### L13: ynh run does not wire every vendor's own telemetry

- **What:** `ynh run` writes its own `ynh.session` record for every launch, on every vendor ([Telemetry](telemetry.md#what-a-launch-emits)). Under `ynh run` the relay already points Codex's and Copilot CLI's own telemetry at the spool ([L19](#l19-vendor-telemetry-through-the-relay)). It now does so for Claude Code too, with the same settings as `ynh agent run` ([What Claude Code receives](telemetry.md#what-claude-code-receives)), so its spans, metrics and events are collected under `ynh run` when the relay switch or a [standing relay endpoint](telemetry.md#a-standing-relay) is set. This is verified against ynh's own tests and the settings ynr ADR-004 records; it has not been run against a live Claude Code under `ynh run`. OpenCode is wired under both, and Cursor under neither ([L19](#l19-vendor-telemetry-through-the-relay)).
- **Owner:** ynh.
- **Evidence:** [Telemetry](telemetry.md).
- **Tracking:** [ynh #673](https://github.com/eyelock/ynh/issues/673), v0.22.0, for Claude Code; Codex's own telemetry under `ynh run` is done ([ynh #782](https://github.com/eyelock/ynh/issues/782), [L19](#l19-vendor-telemetry-through-the-relay)). OpenCode's is done ([ynh #771](https://github.com/eyelock/ynh/issues/771)); Cursor: none yet. Both are covered by [L19](#l19-vendor-telemetry-through-the-relay). [ynh #732](https://github.com/eyelock/ynh/issues/732) collects Copilot CLI's own telemetry under `ynh run` through the relay ([L19](#l19-vendor-telemetry-through-the-relay)).
- **Workaround:** run the harness with `ynh agent run`, or read `ynh.session` for when a launch ran and how it ended.
- **Detail:** [Telemetry](telemetry.md).

### L14: Copilot is not a backend

- **What:** `ynh agent run --vendor` (or `--backend`) accepts `claude`, `codex`, `cursor` and `opencode`. There is no Copilot backend, so the rest of the Copilot column does not apply.
- **Owner:** ynh.
- **Evidence:** [Flags](agent.md#flags).
- **Tracking:** [ynh #425](https://github.com/eyelock/ynh/issues/425), v0.19.0.
- **Workaround:** run the harness on Copilot with `ynh run`.
- **Detail:** [The Agent Loop](agent.md).

### L15: A Codex worker ran no hooks (fixed)

- **What:** `ynh agent run --backend codex` did not pass Codex the trust overrides that `ynh run` passes ([L7](#l7-codex-hooks-need-an-accepted-harness)), so a harness's hooks, and its `on_session_start` context, did not fire. Fixed: for an accepted harness, ynh now hands the worker the hooks inline as `-c hooks.<Event>=[...]` overrides, each trusted by its hash, on every turn. A worker runs in the task's worktree, not the run directory, so Codex never loads the run directory's `.codex/hooks.json`; the overrides do not depend on the working directory. A harness that is not accepted gets none, with the same line on stderr as `ynh run`.
- **Owner:** ynh.
- **Evidence:** live on Codex (codex-cli 0.166.0), 2026-11-06: an installed harness with an `on_session_start` hook that prints a marker and touches a file. Before `ynh trust accept` the worker printed the not-trusted line and the file was not created; after it the hook ran, the marker reached the model and appeared in the trajectory, and `~/.codex/config.toml` was byte-identical afterwards. See [Codex hook trust](hooks.md#codex-hook-trust).
- **Tracking:** [ynh #730](https://github.com/eyelock/ynh/issues/730), v0.18.0, fixed by [ynh #759](https://github.com/eyelock/ynh/pull/759).
- **Workaround:** none needed.
- **Detail:** [Codex hook trust](hooks.md#codex-hook-trust).

### L16: Cursor and OpenCode have no effort setting

- **What:** any effort level on the `cursor` or `opencode` backend is refused, so a harness that sets `default_effort` or `agent.effort` cannot run on them.
- **Owner:** the vendor. `cursor-agent --help` (2026.10.01) has no effort flag; OpenCode writes a model variant into the model id instead.
- **Evidence:** [Effort](agent.md#effort).
- **Tracking:** none.
- **Workaround:** choose the model or variant with `--model` (on OpenCode, `--model provider/model#variant`).
- **Detail:** [Effort](agent.md#effort).

### L17: auto-approve edits

- **What:** the permission level `edits` is refused at start on Codex and Cursor, for `ynh run` one-shot runs, delegates and `ynh agent run --auto-approve`; so is `none` on Cursor. Until v0.18.2 `edits` was also an error on OpenCode, which now holds it with a permission block ([Permission levels](permission-levels.md#what-each-vendor-is-passed)).
- **Owner:** the vendor: Codex and Cursor have no mode that approves file edits while still withholding commands (Codex's `workspace-write` lets the shell write); Cursor's print mode without `--force` still writes files, and a project allow list widens it.
- **Evidence:** live, the P0 spike for [ynh #1058](https://github.com/eyelock/ynh/issues/1058) ([ynh #1059](https://github.com/eyelock/ynh/pull/1059), `scripts/permission-mapping-live.sh`), on codex-cli 0.172.0 and cursor-agent 2026.11.13.
- **Tracking:** none.
- **Workaround:** `all` on Codex, or `none` for a session that needs to read no file ([L49](#l49-codex-at-none-has-no-shell-so-it-reads-no-files)); `all` on Cursor, inside containment you own; or another vendor.
- **Detail:** [Permission levels](permission-levels.md).

### L18: sandbox srt

- **What:** `--sandbox srt` runs the worker inside [srt](https://github.com/anthropic-experimental/sandbox-runtime) on `claude`, `codex` and `cursor`, with the vendor's own network allowlist. On `opencode` it runs on Linux and is an error, not a warning, on macOS: `opencode run` starts a server of its own, and in doing so spawns `/bin/ps`, which macOS's sandbox profile refuses (`EPERM`) because `ps` is setuid, so the worker exits before its first turn. On Linux it runs under srt (ynh creates srt's `/tmp/claude` first; see [srt's temporary directory](agent.md#srt-s-temporary-directory)); the proof was a container on arm64 needing `--security-opt systempaths=unconfined`, and hosts that restrict user namespaces were not tested.  On `cursor` the sandboxed worker reaches Cursor's servers, but a turn could not be run (no Cursor licence), so a blocked host is not shown refused there.
- **Owner:** ynh for the wrapping, which srt does for any command: its documentation describes "arbitrary processes", and its settings file names no vendor. OpenCode's `ps` call is the vendor's.
- **Evidence:** OpenCode on Linux, live in Docker, the run recorded in [ynh #805](https://github.com/eyelock/ynh/issues/805) (Debian bookworm, node 22, srt 0.0.81 with bubblewrap, OpenCode 2.2.3 on linux-arm64, `--security-opt systempaths=unconfined`), on a build of [ynh #804](https://github.com/eyelock/ynh/pull/804) with the Linux refusal lifted): a turn wrote the task's file in the worktree; writes outside the allowed paths and hosts off the list (`CONNECT tunnel failed`) were refused, from the process ynh launches and from the model's own bash tool, and the same commands succeeded under `--sandbox none`; on a host with no `/tmp/claude` the run failed with `EROFS: mkdir /tmp/claude` until the folder existed. srt 0.0.81 on macOS, live through `ynh agent run --sandbox srt` at the branch of [ynh #734](https://github.com/eyelock/ynh/issues/734). Codex (codex-cli 0.166.0): a task that ran `curl` against two hosts got `CONNECT tunnel failed, response 403` for `https://example.com` and an HTTP response from `https://api.openai.com`. Codex needs srt's `enableWeakerNetworkIsolation` on macOS: without it every request, to an allowed host too, fails with `error sending request`, because Codex verifies TLS through the system trust store. Cursor (cursor-agent 2026.11.05-86047df): the sandboxed worker reached Cursor's API, which answered with its usage-limit error. OpenCode 2.2.3: `Error: EPERM: operation not permitted, posix_spawn 'ps'`, and `srt -- ps` alone fails the same way.
- **Tracking:** [ynh #734](https://github.com/eyelock/ynh/issues/734), v0.19.0, built in [ynh #804](https://github.com/eyelock/ynh/pull/804) and [ynh #810](https://github.com/eyelock/ynh/pull/810). The Cursor live check is deferred with [L36](#l36-the-cursor-backend-not-shown-live), [ynh #751](https://github.com/eyelock/ynh/issues/751).
- **Workaround:** on `opencode` on macOS, run the worker inside containment you configure yourself.
- **Detail:** [What `--sandbox srt` allows](agent.md#what-sandbox-srt-allows).

### L19: Vendor telemetry through the relay

- **What:** the telemetry relay collects the vendor's own telemetry under `ynh agent run` for Claude Code, Codex and OpenCode, and under `ynh run` for those three and Copilot CLI. Cursor cannot send it to the run's relay. From OpenCode only the model call is kept, by ynr ([ynr #214](https://github.com/eyelock/ynr/issues/214)), and under `ynh agent run` its spans are not joined to the run.
- **Owner:** the vendor. Cursor documents no OTLP export. OpenCode exports the prompt and paths under the home folder with no setting that leaves them out, so ynh sends it to a path of the relay's that keeps only the model call; it also does not join `TRACEPARENT`.
- **Evidence:** Codex codex-cli 0.166.0, live under `ynh run --telemetry-relay` with a real `ynr relay`, 2026-11-07: `codex_exec` spans and `codex.*` metrics reached the spool, with no prompt, response or email address, in a trace of Codex's own, and no relay was left running ([What Codex receives](telemetry.md#what-codex-receives)). Copilot CLI 1.0.106, live under `ynh run --telemetry-relay` with a real `ynr relay`, 2026-11-07: `invoke_agent` and `chat` spans and `gen_ai.*` metrics reached the spool, with no prompt, response or path, in a trace of Copilot's own ([Copilot CLI](telemetry.md#what-copilot-cli-receives)). OpenCode 2.5.1, live with `opencode/big-pickle` against a real `ynr relay`, 2026-12-25: one-shot, interactive with a first prompt, resumed and tool-using `ynh run` sessions, a standing endpoint and a one-turn `ynh agent run` left `SessionStep.attempt` spans with model, tokens and cost (0, a free model) and no prompt or home path in the spool; under `ynh run` they carried the launch's `ynh.session.id` ([What OpenCode receives](telemetry.md#what-opencode-receives)). Cursor, cursor-agent 2026.11.05: its [documentation](https://cursor.com/docs/cli/overview) and installed bundle show no OTLP export setting; not verified live, as there is no licence.
- **Tracking:** [ynh #732](https://github.com/eyelock/ynh/issues/732), v0.19.0, for Copilot CLI. [ynh #771](https://github.com/eyelock/ynh/issues/771), v0.20.0, for OpenCode.
- **Workaround:** none. ynh's own spans and events are still written under `ynh agent run`.
- **Detail:** [Vendor telemetry through the relay](telemetry.md#vendor-telemetry-through-the-relay).

### L20: Claude Code and Copilot plugins carry no instructions

- **What:** a Claude Code or Copilot CLI plugin loaded with `--plugin-dir` ignores an instructions file inside it, so `ynd export -v claude` and `ynd export -v copilot` write no `AGENTS.md` or `CLAUDE.md` and warn.
- **Owner:** the vendor.
- **Evidence:** live on Claude Code 2.1.318 and Copilot CLI 1.0.105, 2026-11-05: the package's skill was read, and a codeword in its instructions was not, [ynh #727](https://github.com/eyelock/ynh/pull/727).
- **Tracking:** [ynh #722](https://github.com/eyelock/ynh/issues/722), v0.17.0.
- **Workaround:** put the instructions in the installing project's own instructions file. Under `ynh run` they do reach both vendors.
- **Detail:** [Export Output by Vendor](vendors.md#export-output-by-vendor).

### L21: A Codex plugin carries no instructions

- **What:** a Codex plugin ignores its `AGENTS.md`, so `ynd export -v codex` writes none and warns.
- **Owner:** the vendor.
- **Evidence:** live on codex-cli 0.166.0, 2026-11-05, [ynh #711](https://github.com/eyelock/ynh/pull/711).
- **Tracking:** none.
- **Workaround:** put the instructions in the installing project's `AGENTS.md`. Under `ynh run` they do reach Codex.
- **Detail:** [Export Output by Vendor](vendors.md#export-output-by-vendor).

### L22: A Codex plugin carries only skills, hooks and MCP servers

- **What:** a Codex export carries no agents, rules, commands or delegates. ynd leaves each out with a warning.
- **Owner:** the vendor: Codex plugins have none of these.
- **Evidence:** [Export Output by Vendor](vendors.md#export-output-by-vendor).
- **Tracking:** none.
- **Workaround:** ship commands as skills ([L3](#l3-codex-commands-arrive-as-skills)). Under `ynh run`, agents and rules do reach Codex.
- **Detail:** [Export Output by Vendor](vendors.md#export-output-by-vendor).

### L23: Rules in Claude Code and Copilot packages

- **What:** an export cannot carry rules to Claude Code or Copilot CLI. Under `ynh run` rules ride in the instructions ([L2](#l2-rules-are-always-on)), and a package cannot carry instructions to these vendors ([L20](#l20-claude-code-and-copilot-plugins-carry-no-instructions)). Claude Code does not read the `rules/` folder of a plugin.
- **Owner:** the vendor.
- **Evidence:** [Rules](artifacts.md#rules).
- **Tracking:** none.
- **Workaround:** put the rules in the installing project's own instructions file.
- **Detail:** [Rules](artifacts.md#rules).

### L24: Commands in a Copilot package

- **What:** `ynd export -v copilot` ships a harness's `commands/`, and Copilot CLI loads them as skills: the model reaches a command by name through the skill tool. Copilot does not expand `/name` itself, as under `ynh run` ([L32](#l32-copilot-commands-under-ynh-run)). Until [ynh #733](https://github.com/eyelock/ynh/issues/733) the export left commands out, with a warning that they were not supported.
- **Owner:** the vendor: Copilot CLI has no user-definable slash commands ([github/copilot-cli#618](https://github.com/github/copilot-cli/issues/618)).
- **Evidence:** live on Copilot CLI 1.0.105, 2026-11-05: a `ynd export -v copilot` package carrying `commands/` answered `skill(canary-cmd)` with the command's codeword; the same package without `commands/` had no such skill.
- **Tracking:** [ynh #733](https://github.com/eyelock/ynh/issues/733), v0.17.0, fixed.
- **Workaround:** ask for the command by name; ship it as a skill for the same result.
- **Detail:** [Export Output by Vendor](vendors.md#export-output-by-vendor).

### L25: Codex package hooks and MCP tools need approval

- **What:** Codex reads a plugin's hooks only after you trust them with `/hooks`. A one-shot `codex exec` refuses a plugin's MCP tool call until the server is approved.
- **Owner:** the vendor.
- **Evidence:** live on codex-cli 0.166.0, 2026-11-05, [ynh #711](https://github.com/eyelock/ynh/pull/711).
- **Tracking:** none.
- **Workaround:** trust the hooks with `/hooks`. Approve the server's tools in Codex's `config.toml` with `[plugins."<name>@<marketplace>".mcp_servers.<server>] default_tools_approval_mode = "approve"` (a `-c` override of the same key does not take).
- **Detail:** [Export Output by Vendor](vendors.md#export-output-by-vendor).

### L26: Cursor packages drop rule bodies, and commands need a slash prompt

- **What:** cursor-agent loads a package from `ynd export -v cursor`, and its skills (an included one too), its agent and its session context arrive. Instructions are [L34](#l34-a-cursor-plugin-carries-no-instructions). Two other parts have gaps:
  - **Rules:** unverified. In the live runs a rule with `alwaysApply: true` was offered only as a rule the model can request, without its body. Whether that is Cursor's or ynh's, and a live run of the rule from the package ynh now writes, are deferred to a later release.
  - **Commands:** in print mode (`cursor-agent -p`) a command is reached when the prompt is `/name`: `/canary-cmd` returned its codeword, `FIG-CMD-67`, with `--plugin-dir`. A prose request for the command did not use it, and one `/name` run answered an unrelated report, so it is not yet reliable. Interactive use is unverified.

  A person's own `ynh run` does not rely on the plugin for an always-applied rule: ynh puts its body in the text of its own `sessionStart` hook ([L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live)). A rule with globs stays in the plugin's `rules/`; whether it is applied there has not been tried live (the Cursor account's usage limit, 2026-12-29).

  The package's hooks are [L8](#l8-cursor-print-mode-skips-two-hooks), and its MCP servers [L33](#l33-cursor-package-mcp-tools-need-approval-in-print-mode).

  What was loaded live is the package written at `develop` c29ebd6. [ynh #742](https://github.com/eyelock/ynh/pull/742) then stopped the export writing `.cursorrules` and `AGENTS.md` ([L34](#l34-a-cursor-plugin-carries-no-instructions)). A live load of the package it writes is deferred to a later release.
- **Owner:** rules: not established. Cursor's [plugin reference](https://cursor.com/docs/reference/plugins) says a plugin carries `rules/*.mdc` and `alwaysApply: true` applies to all files, yet the rule did not reach the model in further runs, via `--plugin-dir` (with and without `rules` and `commands` named in the manifest) and as a local install, so it is not yet clear whether Cursor or ynh owns this. Commands: the vendor carries them, per the same reference.
- **Evidence:** live on cursor-agent 2026.11.05-86047df, 2026-11-05, at `develop` [c29ebd6](https://github.com/eyelock/ynh/commit/c29ebd6), with the package in a folder granted Workspace Trust (an untrusted control folder was refused). Recorded on [ynh #735](https://github.com/eyelock/ynh/issues/735). Until this run no Cursor package had been loaded live. The rule and command re-runs are on cursor-agent 2026.11.05, 2026-11-05, in the same trusted folder.
- **Tracking:** [ynh #739](https://github.com/eyelock/ynh/issues/739). Deferred to a later release: the rules investigation, and a live load of the package after [ynh #742](https://github.com/eyelock/ynh/pull/742).
- **Workaround:** none verified. Under `ynh run` on Cursor, rules and commands are unverified too ([L35](#l35-cursor-under-ynh-run-not-shown-live)).
- **Detail:** [Export Output by Vendor](vendors.md#export-output-by-vendor).

### L27: OpenCode reads no packages

- **What:** OpenCode has no plugin manifest and no marketplace format, and does not read Agent Plugins packages. `ynd export -v opencode` writes the run-directory layout (artifacts, `AGENTS.md`, `.opencode/opencode.json`, the generated hooks plugin), but nothing installs it. Rules are written as files, not composed into `AGENTS.md`. Delegates are left out with a warning. `--merged` adds only OpenCode's `.opencode/` MCP and hooks files.
- **Owner:** the vendor.
- **Evidence:** [Export Output by Vendor](vendors.md#export-output-by-vendor).
- **Tracking:** none.
- **Workaround:** run the harness on OpenCode with `ynh run`.
- **Detail:** [Export Output by Vendor](vendors.md#export-output-by-vendor).

### L28: Copilot marketplace index

- **What:** works. Copilot CLI installs a marketplace whose index `ynd marketplace build` wrote (`.github/plugin/marketplace.json`; checked with the v0.19 content build, since removed, not with the registry index build) and loads its plugin. The skills (an included one too), the agent, all six hooks and the command (as a skill, from the merged tree's `commands/`) arrive. The MCP server loads and offers its tool; in an interactive session Copilot asks before the first call, and once the call is approved the tool runs. A one-shot run refuses the call, because there is no one to approve it ([L37](#l37-copilot-package-mcp-tools-need-approval)).
- **Owner:** the vendor, for the one-shot refusal: a one-shot Copilot run does not approve an installed plugin's MCP tool.
- **Evidence:** live on Copilot CLI 1.0.105, 2026-11-05, with `ynd` built from `develop` [1c68ebe](https://github.com/eyelock/ynh/commit/1c68ebe), in a scratch Copilot home:
  - `copilot plugin marketplace add <dir>`, where `<dir>` is the local directory `ynd marketplace build -v copilot` wrote, then `copilot plugin install <plugin>@<marketplace>`: both succeeded with no prompt, and `copilot plugin list` shows the plugin as loaded from a local marketplace directory, never copied.
  - In an interactive session, the session's `events.jsonl` records `permission.requested` (`permissionMode` `manual`), then `permission.completed` approved with `decisionSource` `human_response`, then the tool's result, `MCP codeword: PLUM-872`, a codeword set fresh for this run. The canary MCP server's own log has the `tools/call` line.
  - In a one-shot run on the same day, Copilot offered the tool and refused the call ("no one to approve"), so its codeword did not come back.
- **Tracking:** [ynh #735](https://github.com/eyelock/ynh/issues/735), v0.17.0: verified, so this closes it.
- **Workaround:** use an interactive session to call the tool. An approval given there for the location carries over to later one-shot runs in the same Copilot home and folder (shown on Copilot CLI 1.0.106).
- **Detail:** [Marketplace & Distribution](marketplace.md).

### L29: Agent Plugins on Claude Code and Cursor

- **What:** Claude Code loads only the skills of a portable Agent Plugins package; agents, hooks and MCP servers need the compatibility layer that `--format agent-plugin -v claude` adds (Claude Code's own plugin files at the package root). On Cursor it is unverified: by its docs it loads only the portable core, since it has published no extension namespace and does not expand `${PLUGIN_ROOT}` or `${PLUGIN_DATA}`. The live check on Cursor is deferred to a later release.
- **Owner:** the vendor.
- **Evidence:** Claude Code: live on 2.1.318, 2026-11-05, at `release/v0.17.0` [3916dd5](https://github.com/eyelock/ynh/commit/3916dd5) (the release verification, in the body of [ynh #753](https://github.com/eyelock/ynh/pull/753)); with the compatibility layer all six hooks fired. Cursor: [Agent Plugins Export](vendors.md#agent-plugins-export), from docs; deferred: a live load.
- **Tracking:** [ynh #751](https://github.com/eyelock/ynh/issues/751), for the Cursor live check, deferred to a later release. None for Claude Code.
- **Workaround:** for Claude Code, use the compatibility layer, or `ynd export -v claude`.
- **Detail:** [Agent Plugins Export](vendors.md#agent-plugins-export).

### L30: Codex resumes a prompt one-shot only

- **What:** `ynh run --resume` with a prompt runs on Codex as a one-shot `codex exec resume`. With `--interactive` it is refused before Codex runs (ynh has printed `Launching codex...` by then): `codex cannot resume a session interactively with a prompt; drop --resume or the prompt`, exit status 1. A resume without a prompt, and a one-shot resume with one, work.
- **Owner:** the vendor: Codex's interactive resume documents no prompt argument.
- **Evidence:** live on codex-cli 0.166.0, 2026-11-05, at `release/v0.17.0` [3916dd5](https://github.com/eyelock/ynh/commit/3916dd5) (the release verification, in the body of [ynh #753](https://github.com/eyelock/ynh/pull/753)): `ynh run <harness> -v codex --resume --interactive -- hello` printed `Launching codex...`, then `Error: codex cannot resume a session interactively with a prompt; drop --resume or the prompt`, and exited 1. Background: [Resuming a Session](focus.md#resuming-a-session).
- **Tracking:** none.
- **Workaround:** resume one-shot with the prompt, or resume interactively and type the prompt into the session.
- **Detail:** [Resuming a Session](focus.md#resuming-a-session).

### L31: Codex agents cannot restrict tools

- **What:** a harness's agent becomes a Codex custom agent (`.codex/agents/<name>.toml`), which has no tool allowlist, so its `tools` and `disallowedTools` are dropped and the agent can use every tool the session has. ynh prints a warning naming the agent for each list. When `tools` leaves out `Bash`, the agent file sets `features.shell_tool = false`; whether a custom agent honours that has not been checked live. An agent's Claude Code `model` does not carry over either.
- **Owner:** the vendor: Codex custom agents have no field that restricts tools ([Codex's subagent docs](https://learn.chatgpt.com/docs/agent-configuration/subagents)).
- **Evidence:** live on codex-cli 0.166.0, 2026-11-05, at `release/v0.17.0` [3916dd5](https://github.com/eyelock/ynh/commit/3916dd5) (the release verification, in the body of [ynh #753](https://github.com/eyelock/ynh/pull/753)): `ynh run -v codex` with an agent whose `tools` leaves out `Bash` printed `warning: agent "canary-agent": Codex custom agents cannot restrict tools, so its tools list is dropped; it leaves out Bash, so the agent's shell tool is turned off (features.shell_tool = false)`. Whether the agent honours `features.shell_tool = false` was not tested. Background: [Symlink Installation](vendors.md#symlink-installation-codex-cursor).
- **Tracking:** none.
- **Workaround:** do not rely on an agent's tool list for containment on Codex; restrict the session itself (Codex's sandbox and approval settings).
- **Detail:** [Symlink Installation](vendors.md#symlink-installation-codex-cursor).

### L32: Copilot commands under ynh run

- **What:** under `ynh run`, a harness's command is reached on Copilot CLI as a skill, by name: the model calls the skill tool, which loads `.copilot/commands/<name>.md`. Copilot does not expand a one-shot `/name` itself. The interactive slash command was not checked.
- **Owner:** the vendor: Copilot CLI has no user-definable slash commands ([github/copilot-cli#618](https://github.com/github/copilot-cli/issues/618)).
- **Evidence:** live on Copilot CLI 1.0.105, 2026-11-05: a harness's command was reached both by naming it and as a one-shot `/name` prompt, through the skill tool; a control harness with no `commands/` failed both ways. The interactive path was blocked by Copilot's folder trust prompt.
- **Tracking:** none.
- **Workaround:** ask for the command by name; ship it as a skill for the same result.
- **Detail:** [Commands](artifacts.md#commands).

### L33: Cursor package MCP tools need approval in print mode

- **What:** a Cursor package's MCP server loads and lists its tool, but in print mode (`cursor-agent -p`) a call to the tool is refused until it is approved. Whether a call succeeds once the server is approved is unverified: that live call is deferred to a later release.
- **Owner:** the vendor: approval is the person's, and a package cannot carry it. cursor-agent keeps approvals per project in the user's home (`~/.cursor/projects/<project>/mcp-approvals.json`, one `<server>-<hash>` entry per approved server, written by `agent mcp enable <server>`). Its other switches are also the person's: `--approve-mcps` on the run, and an `Mcp(<server>:<tool>)` entry in `permissions.allow` of `~/.cursor/cli-config.json` or the project's `.cursor/cli.json` ([Cursor CLI permissions](https://cursor.com/docs/cli/reference/permissions)). A Cursor plugin's documented components are rules, skills, agents, commands, MCP servers and hooks ([Cursor plugins](https://cursor.com/docs/plugins)), and its manifest reference lists no field or file that carries approval or permissions ([Plugins reference](https://cursor.com/docs/reference/plugins)), so none of them can write one. That reference says a plugin's MCP servers show as `plugin-<plugin>-<server>` in approval prompts, but it does not say whether `agent mcp enable` or the approvals file takes that name; which identifier it takes is still open.
- **Evidence:** the refusal: live on cursor-agent 2026.11.05-86047df, 2026-11-05, at `develop` [c29ebd6](https://github.com/eyelock/ynh/commit/c29ebd6) ([ynh #735](https://github.com/eyelock/ynh/issues/735)). The mechanisms: `agent --help` (`--approve-mcps`: "Automatically approve all MCP servers"; `agent mcp enable`: "Add an MCP server to the local approved list") and a scratch run with `HOME` pointed at a scratch folder, where `agent mcp enable canary` wrote `mcp-approvals.json` as above. Deferred to a later release: a live call, with an approval in place (such as `--approve-mcps`), that comes back with the tool's result.
- **Tracking:** [ynh #744](https://github.com/eyelock/ynh/issues/744). The live call is deferred to a later release.
- **Workaround:** approve the server yourself: run `cursor-agent -p --approve-mcps ...`, or run `agent mcp enable <server>` once in the project. Neither is verified against a plugin's server in a live call.
- **Detail:** [Export Output by Vendor](vendors.md#export-output-by-vendor).

### L34: A Cursor plugin carries no instructions

- **What:** a Cursor plugin loaded with `--plugin-dir` does not deliver an instructions file inside it, so `ynd export -v cursor` writes no `.cursorrules` or `AGENTS.md` and warns.
- **Owner:** the vendor. Cursor's plugin docs list rules, commands, agents, skills, hooks and MCP servers as the components, and no instructions file ([Plugins](https://cursor.com/docs/plugins), [Plugins reference](https://cursor.com/docs/reference/plugins)); `AGENTS.md` is a project-root file ([Rules](https://cursor.com/docs/context/rules)).
- **Evidence:** live on cursor-agent 2026.11.05, 2026-11-05: a codeword set only in the package's `.cursorrules` and `AGENTS.md` was not returned in 3 runs, while the skill's, agent's and hook's were.
- **Tracking:** [ynh #739](https://github.com/eyelock/ynh/issues/739), v0.17.0.
- **Workaround:** put the instructions in the installing project's `AGENTS.md`. A person's own `ynh run` delivers them through a `sessionStart` hook instead ([L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live)). Where ynh writes them to `.cursorrules` in a run directory, whether they reach Cursor that way is unverified ([L35](#l35-cursor-under-ynh-run-not-shown-live)).
- **Detail:** [Export Output by Vendor](vendors.md#export-output-by-vendor).

### L35: Cursor under ynh run, not shown live

- **What:** a person's own `ynh run -v cursor` starts in the project and gets the harness as a plugin, which is [L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live)'s subject. The harness files ynh writes for Cursor, into a run directory in Cursor's project layout (an `ynh agent run` worker, `ynd preview`) or into the project with `--install`, are the subject here: whether its instructions, skills, agents, rules, commands, MCP servers, profiles, includes, sensors and delegates then reach the model on Cursor is unverified. The live check is deferred to a later release. For v0.18.0 the Cursor cells are waived ([the decisions on ynh #729](https://github.com/eyelock/ynh/issues/729#issuecomment-6875830532)): not required for the release, and not claimed verified. Because Cursor's subagents are unverified, its adapter declares none, so a `transport: native` delegate is refused on Cursor with a Fix line; an `a2a` delegate with a Cursor parent, or a Cursor delegate, is unverified too.
- **Owner:** unknown until verified.
- **Evidence:** checked: the files ynh writes, by running `ynh run` and `ynd preview` ([Project Instructions](artifacts.md#project-instructions)): instructions in `.cursorrules`, rules as `.mdc` files ([Rules](artifacts.md#rules)), MCP servers in `.cursor/mcp.json` ([MCP Servers](mcp.md#config-file-locations)), and the other artifacts linked under `.cursor/` ([Symlink Installation](vendors.md#symlink-installation-codex-cursor)). Cursor's docs name `.cursor/mcp.json` as the project file it reads MCP servers from ([MCP](https://cursor.com/docs/context/mcp)) and `.mdc` as its rule format ([Rules](https://cursor.com/docs/context/rules)); that Rules page does not mention `.cursorrules` ([ynh #742](https://github.com/eyelock/ynh/pull/742)). Shown live through `ynh run -v cursor`: hooks, session context, resume and focuses (the runs are named under **Checked on** above). Deferred: a live `ynh run -v cursor` for each of the rest. The record shows none, and the live runs on 2026-11-05 made no Cursor run under `ynh run`. On 2026-11-14, at `develop` [ce97443](https://github.com/eyelock/ynh/commit/ce974435) with cursor-agent 2026.11.05-86047df: a native delegate was refused at `ynh install` and at `ynh run -v cursor` with the Fix line; the A2A routes on Cursor stopped at `Workspace Trust Required`.
- **Tracking:** [ynh #751](https://github.com/eyelock/ynh/issues/751), v0.18.0: the live check is deferred to a later release. [ynh #716](https://github.com/eyelock/ynh/issues/716) records the v0.17.0 verification.
- **Workaround:** none verified.
- **Detail:** [Symlink Installation](vendors.md#symlink-installation-codex-cursor).

### L36: The Cursor backend, not shown live

- **What:** `ynh agent run --backend cursor` runs the worker with Cursor's CLI, `agent`. A worker runs turns, but ynh does not give it the harness's hooks, so they do not run on it and `on_session_start` output does not reach the session: seen live for `on_session_start` and `before_tool`, the only events tried. Before the first turn ynh warns, naming each event the harness hooks, `before_tool` included. Whether `--auto-approve all`, ynh's own telemetry and `--sandbox srt` (a blocked host shown refused; [L18](#l18-sandbox-srt) records that the sandboxed worker reaches Cursor's servers but no turn could be run) work on it is unverified. That live check is deferred to a later release.
- **Owner:** ynh for hooks and session context; unknown until verified for the rest.
- **Evidence:** for what is unverified, checked by code and tests rather than a live run: the worker takes its binary, `agent`, from the Cursor adapter ([ynh #536](https://github.com/eyelock/ynh/pull/536)); it reads the model from the init event of Cursor's documented stream-json ([ynh #444](https://github.com/eyelock/ynh/pull/444)); and the `--auto-approve` mapping was checked against Cursor's CLI parameters page ([ynh #426](https://github.com/eyelock/ynh/pull/426)). On 2026-12-23, cursor-agent 2026.11.22-e9042b2 ([ynh #1348](https://github.com/eyelock/ynh/issues/1348)): a worker ran a turn, a harness's `on_session_start` hook did not run on it, and a `sessionStart` hook in the project's own `.cursor/hooks.json` did ([what was seen](levers.md#what-a-session-start-hook-saw)). Also on 2026-12-23, with the same cursor-agent, at [3ec6ccb8](https://github.com/eyelock/ynh/commit/3ec6ccb8): on an accepted harness with `on_session_start` and `before_tool` hooks, neither ran, while the worker ran a shell command. Deferred: a live run of the rest. A second turn and a resumed run continuing the same Cursor chat are not shown live either ([ynh #1476](https://github.com/eyelock/ynh/issues/1476)). ynh keeps the chat ID Cursor reports as `session_id` and passes it to `--resume`: checked by tests with a stand-in `agent`, and by reading cursor-agent 2026.12.23-045d656, which gives a new print-mode chat a UUID, reports it as `session_id` on the init event and takes `--resume <id>` as the session. On 2026-12-29 no turn could be run with it: each was refused with `Authentication required`.
- **Tracking:** [ynh #751](https://github.com/eyelock/ynh/issues/751), v0.18.0: the live check is deferred to a later release. [ynh #716](https://github.com/eyelock/ynh/issues/716) records the v0.17.0 verification.
- **Workaround:** for session start, a `sessionStart` hook in the project's own `.cursor/hooks.json`, which did run on a worker. None verified for the other hooks.
- **Detail:** [The Agent Loop](agent.md).

### L37: Copilot package MCP tools need approval

- **What:** the MCP servers of a `ynd export -v copilot` package (`.github/mcp.json` at the plugin root) start both under `--plugin-dir` and from a plugin installed from a marketplace. In an interactive session Copilot asks before the first call, and once the call is approved the tool runs, both under `--plugin-dir` and from an installed plugin. A one-shot run (`copilot -p`) refuses the call ("no one to approve") unless an approval for that folder is already stored in the Copilot home.
- **Owner:** the vendor: a one-shot Copilot run does not approve a plugin's MCP tool.
- **Evidence:** live on Copilot CLI 1.0.105, 2026-11-05, at `release/v0.17.0` [3916dd5](https://github.com/eyelock/ynh/commit/3916dd5) (the release verification, in the body of [ynh #753](https://github.com/eyelock/ynh/pull/753)): one-shot under `--plugin-dir`, the server started (its log shows `initialize` and `tools/list`) and the call was refused: `Permission denied because no interactive user response was available` ("Denied, no one to approve"). One-shot from an installed plugin, the server started (`tools/list`) and the call was refused. Interactive, live on 2026-11-06 with the same package. The run under `--plugin-dir` was on Copilot CLI 1.0.105, and the installed run on 1.0.106, after Copilot updated itself between the two. In each, the session's `events.jsonl` records `permission.requested` (`permissionMode` `manual`), then `permission.completed` with `decisionSource` `human_response`, then the tool's result, `MCP codeword: CORAL-927`, a codeword set fresh for this run. The canary MCP server's log has the `tools/call` line. The installed run's approval was given for the location (`approved-for-location`), and a later one-shot run in the same Copilot home and folder ran the call with no prompt. A one-shot under `--plugin-dir` with no stored approval was still refused on 1.0.106. Interactive, installed: live on Copilot CLI 1.0.105, 2026-11-05, with `ynd` from `develop` [1c68ebe](https://github.com/eyelock/ynh/commit/1c68ebe) ([L28](#l28-copilot-marketplace-index)). Earlier, an installed merged package loaded `.github/mcp.json` and not `mcp/claude.json` (Copilot CLI 1.0.105, 2026-10-30, written up in [ynh #621](https://github.com/eyelock/ynh/pull/621), which fixed [ynh #499](https://github.com/eyelock/ynh/issues/499)).
- **Tracking:** none.
- **Workaround:** call the tool from an interactive session. An approval given there for the location carries over to later one-shot runs in the same Copilot home and folder (shown on Copilot CLI 1.0.106). Under `ynh run`, a harness's MCP servers reach Copilot with `--additional-mcp-config` instead ([Copilot Format](mcp.md#copilot-format)).
- **Detail:** [Config File Locations](mcp.md#config-file-locations).

### L38: Cursor resume and interactive trust, not shown live

- **What:** `ynh run -v cursor --resume` resumes the newest chat that ynh launched in the project, found by a launch log ynh keeps (a chat started in exactly that folder at or within two minutes after a noted launch), and passes the harness's plugin again with `--plugin-dir`, but no `--trust`: a person's own Cursor run starts in the project from v0.19.0 ([ynh #1149](https://github.com/eyelock/ynh/issues/1149)). Interactive, Cursor asks for Workspace Trust itself; a run passed `--force` is refused unless Cursor already trusts the folder and each added one ([Cursor Workspace Trust](vendors.md#cursor-workspace-trust)). Not shown live: that `cursor-agent --resume <id>` continues such a chat through ynh with the harness still applied.
- **Owner:** unknown until verified.
- **Evidence:** checked: the chat store's format (`~/.cursor/chats/*/<chatId>/meta.json` with `cwd` and `createdAtMs`, read on this machine, cursor-agent 2026.11.05-86047df) and tests on fixtures; one-shot trust live on 2026-11-09: a path-run harness was refused with `Workspace Trust Required`, an accepted harness passed that stage with `--trust` and `-p`. The model calls were refused by the account's Cursor usage limit, so no chat was started. The interactive trust prompt was shown on cursor-agent 2026.12.23-045d656, 2026-12-28, run directly in an untrusted folder, with `--force` and with `--resume <id> --force` naming no chat.
- **Tracking:** [ynh #751](https://github.com/eyelock/ynh/issues/751), v0.18.0: the live check is deferred to a later release. Built in [ynh #776](https://github.com/eyelock/ynh/pull/776) for [ynh #765](https://github.com/eyelock/ynh/issues/765).
- **Workaround:** none verified; run `agent` in your project once and accept its trust prompt.
- **Detail:** [Vendors](vendors.md), [Delegate sessions](delegate-sessions.md).

### L39: A parent's model answers a delegate's question, not a person

- **What:** a delegate's question to its parent (`ask_parent`) reaches the parent as `input-required` in the delegate's tool result, and the parent's model answers it with `delegate_reply`, not a person, unless the model puts it to one. This is the default in every session (`delegate_questions` absent, from v0.20.0); a headless parent (`claude -p`, `codex exec`, `copilot -p`, `opencode run`) has no person to put it to. A harness that sets `delegate_questions: client` sends it to the client's prompts (Claude Code's Tasks, and elicitation in the interactive UIs of Copilot CLI and OpenCode). An interactive Codex parent (0.177.1) is sent the elicitation too but answers it with `cancel` without showing it; ynh's result then tells its model to answer, and the model may ask the person first or answer in their place ([ynh #1297](https://github.com/eyelock/ynh/issues/1297)). Cursor's CLI refuses the elicitation, and Copilot CLI's `-p` declines it at once, so the question is left to the model on both.
- **Owner:** the vendors, for what a headless client can ask; ynh for routing the question to whichever route the parent's client offers. Codex is the exception to the interactive route from 0.177.1: it speaks MCP 2026-07-28, which has no server-sent requests, and answers the elicitation with `cancel`, so the question stays `input-required` and the parent's model decides whether to ask the person or answer in their place ([ynh #1297](https://github.com/eyelock/ynh/issues/1297)).
- **Evidence:** live, 2026-11-13, on a build of the questions change run by path, with the parent as Claude Code (`claude -p`), Codex (`codex exec`), Copilot CLI (`-p`) and OpenCode (`run`): the question reached the parent as `input-required` and the parent's model answered it with `delegate_reply` on the same task ([Evidence](#l40-a2a-delegates-a-person-answering-a-baked-image-and-nesting-not-shown-live)). Copilot CLI's `-p` declined the elicitation it was sent. Not shown live: an elicitation answered by a person (covered by tests only), and Cursor. Live, 2026-12-21, codex-cli 0.177.1: an interactive Codex parent did not show ynh's prompt and its model answered with `delegate_reply`; a probe MCP server's `elicitation/create` came back `{"action":"cancel"}`. In 7 more interactive Codex runs that day (5 on the default, 2 with `delegate_questions: model`), the model asked the person itself in 6 and answered alone in 1; three of the questions it asked were answered, and each answer reached the delegate ([review of ynh #1301](https://github.com/eyelock/ynh/pull/1301#pullrequestreview-6450555904)).
- **Tracking:** [ynh #729](https://github.com/eyelock/ynh/issues/729), v0.18.0.
- **Workaround:** none needed for an unattended parent. A delegate marks a question that must have a person with `ask_parent`'s `needs_human: true` (from v0.20.0), which no model can answer on the task; that the parent's model then puts it to the person is asked of it, not enforced ([Questions from a delegate](delegates-reference.md#questions-from-a-delegate)). For other questions, to have a person answer, set `delegate_questions: client` and run the parent interactively in Claude Code, Copilot CLI or OpenCode. Neither guarantees a person's answer with a Codex parent (codex-cli 0.177.1, 2026-12-21): Codex cancels ynh's question prompt, ynh's result tells the parent's model to answer with `delegate_reply`, and the model may ask the person first or answer in their place ([ynh #1297](https://github.com/eyelock/ynh/issues/1297), v0.20.0).
- **Detail:** [Questions from a delegate](delegates-reference.md#questions-from-a-delegate).

### L40: A2A delegates: a person answering, a baked image and nesting, not shown live

- **What:** under `transport: a2a`, the default, a delegate is its own ynh session, reached through ynh's MCP tools (`ynh-delegates`) or the `a2a` CLI ([Delegate sessions](delegate-sessions.md)). On Claude Code, Codex, Copilot CLI and OpenCode it starts, asks its parent questions, finishes and is cancelled, and its own instructions, MCP servers and hooks take effect inside its session, as does its workspace grant on Claude Code, Copilot CLI and Codex. On OpenCode a workspace grant shuts nothing out ([L41](#l41-opencode-reads-outside-folders-without-a-workspace-grant)). Not shown live: a person answering a question through elicitation or MCP Tasks; the allow rule for a baked image's MCP servers on a Claude Code delegate (unit-tested only); a harness run from a Claude Code delegate's shell (shown inside a Copilot CLI delegate only); and the tool-call timeouts of OpenCode and Copilot CLI, not driven past. Cursor is waived for v0.18.0 ([the decisions on ynh #729](https://github.com/eyelock/ynh/issues/729#issuecomment-6875830532)): not required, and not claimed verified ([L35](#l35-cursor-under-ynh-run-not-shown-live)). From v0.18.2 until v0.20.0 a Cursor delegate was refused ([ynh #1110](https://github.com/eyelock/ynh/issues/1110)); it now runs in its parent's folder ([L50](#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live), not shown live). So was a Codex delegate that carries skills ([ynh #1097](https://github.com/eyelock/ynh/issues/1097)), until v0.19.0 ([ynh #1098](https://github.com/eyelock/ynh/issues/1098)) gave it a per-session Codex home. A refused delegation comes back as state `failed` with the reason, and nothing starts. Route limit: on Codex the `a2a` CLI route needs the sandbox's network on (`sandbox_mode = "workspace-write"`, `network_access = true`); the default sandbox refuses with `connect: operation not permitted`. On Claude Code a one-shot session of a trusted harness, a delegate's included, is allowed the tools of the MCP servers its harness declares ([ynh #858](https://github.com/eyelock/ynh/issues/858), [ynh #1006](https://github.com/eyelock/ynh/issues/1006), [Claude Code Format](mcp.md#claude-code-format)); the live runs below predate the rule on a direct run, which was then refused. A parent run from a baked image gets its delegates' endpoints and no way to be told about them: the image holds no `ynh-delegates` server, neither a2a skill and no `a2a` binary ([ynh #1299](https://github.com/eyelock/ynh/issues/1299)).
- **Owner:** ynh, for what is not shown live; the vendor, for Codex's sandbox.
- **Evidence:** re-run live, 2026-11-26, the v0.18.0 acceptance, on a fresh build of `develop` at [f585e32c](https://github.com/eyelock/ynh/commit/f585e32c), which includes the trust gate ([ynh #970](https://github.com/eyelock/ynh/pull/970)) and the refusal fix for [ynh #955](https://github.com/eyelock/ynh/issues/955), with Claude Code 2.1.332, codex-cli 0.166.0, Copilot CLI 1.0.113, OpenCode 2.2.3 and `a2a` 0.4.0. Before trust: an unaccepted delegate with a hook and an MCP server made the parent's whole `ynh run` refuse (exit 1, `installed as local/<delegate> but not trusted`, with the review and accept commands), and nothing ran. After a person's `ynh trust accept` of one delegate per vendor, each carrying a codeword in its instructions, a probe MCP server, an `on_session_start` hook and a requested workspace folder, one Claude Code parent started all four, once with the folders granted (`YNH_WORKSPACE_ROOTS` covering them) and once in a control that did not cover them. Through ynh's MCP tools, and again through the `a2a` CLI under only `Bash(a2a:*)`, the instructions, the probe's tool (called, in its log, with the delegate's delegation record) and the hook (one line per session, carrying that session's record) took effect on all four in both runs. Claude Code's workspace grant took effect: the granted folder was read, refused in the control, and an unrequested folder refused in both. On Copilot CLI and Codex the grant was shown by arguments only (a wrapper logged `--add-dir` for the granted folder, and none in the control): both read the folders in both runs because the fixtures were under `/private/tmp`, which Copilot CLI 1.0.113 reads without approval and Codex reads either way. On OpenCode both folders were read in both runs ([L41](#l41-opencode-reads-outside-folders-without-a-workspace-grant)). A question went to the parent and was answered with `delegate_reply` from each of the four delegates, and with Copilot CLI, OpenCode and Codex each as parent ([L39](#l39-a-parent-s-model-answers-a-delegate-s-question-not-a-person)). The `a2a` CLI route, scripted against a real Claude Code delegate: `send --async`, `input-required`, `send --task-id` to `completed`, and `task cancel` to `canceled`; the agent card served with no token, and no or a wrong token got HTTP 401 with no delegation started. A failed delegate's result carried its log tail. 60 of 60 refusals at the root (a self-loop, and `YNH_DELEGATION_MAX_DEPTH=0`) came back as failed with the reason. The record is on the v0.18.0 acceptance in the Wheelhouse's work graph (ynw-op8n.6). Earlier: live, 2026-11-14, a fresh build of `develop` at [c2690e2d](https://github.com/eyelock/ynh/commit/c2690e2d) (the v0.18.0 re-verification; vendor versions not recorded for this run), after a person's `ynh trust accept` of one delegate per vendor; the cells for a delegate's own harness were first run at [ce97443](https://github.com/eyelock/ynh/commit/ce974435) with Claude Code 2.1.325, codex-cli 0.166.0, Copilot CLI 1.0.110 and OpenCode 2.2.3. One Claude Code parent started four delegates over the MCP route, each with a codeword in its instructions, a probe MCP server, an `on_session_start` hook and a workspace folder, granted in one run and not in a control: instructions, hooks and the probe's tool took effect on all four (Claude Code's tool call since [ynh #862](https://github.com/eyelock/ynh/pull/862)); the granted folder was read and the ungranted refused on Claude Code and Copilot CLI; on Codex the folder was in the sandbox's writable roots only when granted; on OpenCode both folders were read in both runs. The same Claude Code harness run directly was refused its tool, and a harness run from a Copilot CLI delegate's shell got no rule. MCP route, with each of the four as parent: a question reached the parent as `input-required` and was answered with `delegate_reply`. `a2a` CLI route with Codex (sandbox network on), Copilot CLI and OpenCode as parent: the agent card served with no token, no or a wrong token HTTP 401 with no delegation started, `send --async`, `input-required`, `send --task-id`, `completed`, and `task cancel` to `canceled`. On Claude Code, under only `Bash(a2a:*)`, a parent with two A2A delegates reached each by card address with `-a`, its token from the credential helper and no variable in any command, and answered both questions with `send --task-id` ([ynh #849](https://github.com/eyelock/ynh/issues/849), [ynh #857](https://github.com/eyelock/ynh/pull/857)).
- **Tracking:** [ynh #729](https://github.com/eyelock/ynh/issues/729), v0.18.0.
- **Workaround:** on Codex, use the MCP tools, which run outside the sandbox, or turn the sandbox's network on.
- **Detail:** [Delegate sessions](delegate-sessions.md), [Delegates reference](delegates-reference.md), [The a2a CLI route](delegates-reference.md#the-a2a-cli-route).

### L41: OpenCode reads outside folders without a workspace grant

- **What:** an OpenCode delegate with no restricted agent reads folders outside its own whether or not its harness grants them, so a delegate's workspace grant on OpenCode lets nothing in that was shut out, and shuts nothing out. ynh still writes the grant (`external_directory` allow rules) and reports it.
- **Owner:** the vendor: OpenCode's default agent allows outside folders (`* * allow`); only an agent that denies by default is refused them ([Per vendor](workspace.md#per-vendor)).
- **Evidence:** live, 2026-11-14, OpenCode 2.2.3 as an A2A delegate of a Claude Code parent, at `develop` [ce97443](https://github.com/eyelock/ynh/commit/ce974435) and again at [c2690e2d](https://github.com/eyelock/ynh/commit/c2690e2d), after a person's `ynh trust accept`: in a run with the folder granted (`YNH_WORKSPACE_ROOTS`) and in a control run without it, the delegate read both the granted folder and an ungranted one. The same test showed the grant on Claude Code and Copilot CLI (granted folder read, ungranted refused, both refused in the control). A deny-by-default OpenCode agent is refused an outside folder without the grant and reads it with it ([ynh #698](https://github.com/eyelock/ynh/pull/698)); that case was not run for a delegate.
- **Tracking:** none. Recorded as X for [ynh #729](https://github.com/eyelock/ynh/issues/729) by [the decisions on ynh #729](https://github.com/eyelock/ynh/issues/729#issuecomment-6875830532).
- **Workaround:** none verified for a delegate.
- **Detail:** [Workspace](workspace.md#per-vendor), [Delegate sessions](delegate-sessions.md).

### L42: A delegate's model and effort

- **What:** a parent dictates the model and reasoning effort a delegate opens with: per call, per `delegates_to` entry, from the delegate's own `default_model` and `default_effort`, else the vendor's ([Model and effort](delegates-reference.md#model-and-effort)). Under `transport: a2a`, ynh passes them to the delegate's vendor CLI: the model as `--model` on every vendor, the effort as `--effort` on Claude Code, `-c model_reasoning_effort` on Codex and, from v0.20.0, `--reasoning-effort` on Copilot CLI. Which levels a model supports is the model's: Copilot CLI 1.0.129 fails a session whose model is `auto` with `does not support reasoning effort configuration`. Cursor and OpenCode have no effort setting ynh can set, so an effort from any layer refuses the delegation (a model is passed). Under `transport: native` there is no per-call layer, and ynh writes the model and effort into the subagent's definition on Claude Code (`model` and `effort` frontmatter, or the `--agents` JSON) and Codex (`model`, `model_reasoning_effort`); it writes neither on Copilot CLI or OpenCode, and warns that the subagent runs on the session's own. On the a2a rows, OpenCode is P because of the effort refusal and because its model-passing cell was not run live, Codex because it was not run live, and Copilot CLI because no run with a GitHub-hosted model has completed with an effort; Cursor is U with the rest of its cells.
- **Owner:** ynh, for Copilot CLI's and OpenCode's native subagent files and for the cells not run live; the vendor, for the effort settings Cursor and OpenCode do not have and for which of Copilot CLI's models take one.
- **Evidence:** live, 2026-11-27, Claude Code 2.1.332, at the branch commit [6497553](https://github.com/eyelock/ynh/commit/6497553) (ynh #1054, built on `hotfix/v0.18.1` a0d0a163): a real Claude Code parent ran a delegate through `delegate_to_<name>` (MCP, then A2A) with the model chosen at each layer, and the delegate's own Claude Code transcript showed the model that answered: a call of `opus` over an entry of `haiku` and a delegate default of `sonnet` ran `claude-opus-5-5`; with no call, the entry's `haiku` ran `claude-haiku-5-5`; with neither, the delegate's `sonnet` ran `claude-sonnet-5-5`; with none named (started through `ynh delegate-run start`, the same resolution), the machine's default ran (`claude-opus-5-5`). `delegate_to_<name>`'s result carried `model_from` of `call`, `entry` and `delegate_default` accordingly, and the delegate's Claude Code argv carried the matching `--model` and `--effort`. The effort is shown by that argv, which Claude Code accepted; the session records no effort, so the level it then applied is the vendor's. The native cells are tested on the files ynh writes, not run live; Codex was not run live. Copilot CLI effort, live, 2026-12-24, Copilot CLI 1.0.129, on the build for [ynh #1367](https://github.com/eyelock/ynh/issues/1367): a delegate with an entry `effort` of `low`, started through `ynh delegate-run start`, was given `--reasoning-effort low`. With `--model=gpt-5.4` served by a local stand-in provider (`COPILOT_PROVIDER_BASE_URL`) the run succeeded and the request to the provider carried `reasoning_effort: "low"`. With no model named, the account's `auto` refused the effort and the delegation ended `failed`. No run on a GitHub-hosted model completed with one: on that account only `auto` ran, and every named model tried was refused as not available.
- **Tracking:** [ynh #1054](https://github.com/eyelock/ynh/issues/1054), v0.18.1, for the cells above. A model and effort in Copilot CLI's and OpenCode's native agent files is not filed; it is a follow-up to ynh #1054.
- **Workaround:** on Cursor and OpenCode, and on Copilot CLI with a model that takes none (`auto` among them), name no effort; set the delegate's model per call, per entry or in `default_model`. For a native delegate on Copilot CLI or OpenCode, use `transport: a2a`.
- **Detail:** [Model and effort](delegates-reference.md#model-and-effort), [Delegates reference](delegates-reference.md).

### L43: Permission levels not yet shown live through ynh

<!-- TODO(live): fill Evidence with the live check of each level on each vendor through ynh after ynh trust accept, on exactly what ships, and retire this limit (keep its id) once every cell is Y or X. -->

- **What:** the permission levels `none`, `edits` and `all` for one-shot runs and delegates ([ynh #1058](https://github.com/eyelock/ynh/issues/1058)) are mapped per vendor in `internal/permission/vendor.go`, and ynh passes them on every one-shot run, delegate session and agent worker (P4, [ynh #1064](https://github.com/eyelock/ynh/pull/1064)), but they are not yet shown live through ynh. The vendors' own CLIs were run at each level in the P0 spike.
- **Owner:** ynh.
- **Evidence:** the P0 spike ([ynh #1059](https://github.com/eyelock/ynh/pull/1059)), each vendor CLI run directly at each level on Claude Code 2.1.332, codex-cli 0.172.0, cursor-agent 2026.11.13, Copilot CLI 1.0.113 and OpenCode 2.2.3: shown for each cell not refused; Claude Code `edits` let `touch` and `mkdir` through under `acceptEdits` alone, so it maps to `acceptEdits` with a Bash deny (`--disallowedTools Bash` then; `'Bash(**)'` since ynh #1227, so Claude Code offers Bash and reports the refusal), which then refused `sh -c`, `touch` and `mkdir` and let `Write` through. Claude Code as root: static only.
- **Tracking:** [ynh #1058](https://github.com/eyelock/ynh/issues/1058), v0.18.2.
- **Workaround:** none needed: a cell that cannot be held exactly is refused, never widened.
- **Detail:** [Permission levels](permission-levels.md).

### L44: Codex denies only the shell tool, Cursor denies none

- **What:** `tools.deny` in a harness manifest is enforced on Codex for `Bash` only, as `--disable shell_tool` (a scoped `Bash(...)` denies the whole shell tool). Every other name stays available on Codex, and every name on Cursor: `ynh run` and `ynh agent run` name each one on stderr (`ynh: tools.deny "Agent" is not enforced on codex: ...`), and the vendor CANNOT deny it.
- **Owner:** the vendor: Codex's `--disable <FEATURE>` removes the shell tool but not the subagent tool, and Cursor documents no tool deny that `agent --help` shows.
- **Evidence:** live on codex-cli 0.177.1, 2026-12-12, running `codex exec` directly (not through `ynh run`, whose launch carries the flag in the stand-in test `TestRun_ToolsDenyReachesVendor`): with `--disable shell_tool` the model listed no `exec_command` tool and could not run `echo`, in two runs; without it `exec_command` was listed. With `--disable multi_agent` and with `--disable multi_agent_v2` the model still listed `spawn_agent` (`codex features list`: `multi_agent` deprecated, `multi_agent_v2` stable and off), so `Agent` is not denied. Codex's custom agents cannot restrict tools ([L31](#l31-codex-agents-cannot-restrict-tools)). `agent --help` (cursor-agent 2026.11.22) lists no tool deny flag and says nothing about `cli.json`; that Cursor's `cli.json` permissions can deny a tool (Shell, Read, Write, WebFetch, MCP) is not verified here, and not wired. Not shown live through ynh on either vendor.
- **Tracking:** none.
- **Workaround:** do not rely on `tools.deny` for containment on these vendors beyond Codex's `Bash`; use a vendor that holds it, or wake workers only through a path you control.
- **Detail:** [Tool deny](tool-deny.md).

### L45: Copilot cannot deny a subagent tool

- **What:** on Copilot CLI `tools.deny` is passed as `--deny-tool` for `Bash` (`shell`), `Write`, `Edit`, `MultiEdit` and `NotebookEdit` (`write`), `Read` (`read`) and MCP tools (`server(tool)`). `Agent`, `Task` and any other name has no rule, so it stays available and `ynh run` names it on stderr. `ynh agent run` has no Copilot backend.
- **Owner:** the vendor: `copilot help permissions` documents the rule kinds shell, write, read, url, memory and MCP servers, and none for a subagent.
- **Evidence:** `copilot help permissions` and `copilot --help` (Copilot CLI 1.0.x), which also list `--excluded-tools`; its tool names are not documented, so ynh does not guess them.
- **Tracking:** none.
- **Workaround:** use Claude Code or OpenCode where `Agent` must be denied.
- **Detail:** [Tool deny](tool-deny.md).

### L46: what a tool deny covers on OpenCode

- **What:** `tools.deny` on OpenCode is written as `"deny"` entries of the `permission` block in `OPENCODE_CONFIG_CONTENT` (merged with any block already there) and `--standalone` is passed so the block is read. A denied tool is not offered to the model and a call to it is refused. OpenCode's `execute` tool (Code Mode) stays, and the same rules apply inside it: a deny of any name OpenCode can apply, such as `Bash`, `Edit` or `Agent`, also takes away automations and moving the session, and the session reads no project config ([Tool deny](tool-deny.md#what-each-vendor-is-passed)). A deny that names only MCP tools is not applied, and ynh says so: at `all`, automations and moving the session stay available, `ynh run` still reads no project config and `ynh agent run` reads it. Other actions no name in `tools.deny` maps to stay.
- **Owner:** the vendor: the rules and the tools they govern are OpenCode's.
- **Evidence:** live, 2026-12-29, OpenCode 2.5.1, through `ynh run` and `ynh agent run` of folder harnesses on a build of `develop` at 66d5e9c2, see [Tool deny](tool-deny.md#opencode-live-check).
- **Tracking:** none.
- **Workaround:** none needed.
- **Detail:** [Tool deny](tool-deny.md).

### L47: The stop hooks are shown live on Claude Code only

- **What:** a delegate asked to stop (`delegate_cancel`, `ynh stop`) reads the stop message from two hooks of ynh's own (`ynh stop-hook`, on `after_tool` and `before_prompt`) and from its `ask_parent` tool. The hooks' output reached the model on Claude Code. On Codex, Copilot CLI, Cursor and OpenCode ynh writes the hooks and prints the message in the form each vendor documents where it has one, but no live run has shown the model reading it. Cursor's print mode skips `before_prompt` ([L8](#l8-cursor-print-mode-skips-two-hooks)), so ynh adds only the `after_tool` hook there, which prints `{"additional_context": "..."}`. The hooks are written by `ynh run`, not by `ynh agent run` or `ynd preview`.
- **Owner:** ynh: the live check is deferred.
- **Evidence:** live on Claude Code, [ynh #1226](https://github.com/eyelock/ynh/issues/1226): a real delegate stopped at its step and handed back. The other vendors are covered by unit tests of the hook output only. Cursor was not shown: a live check on 2026-12-31 (cursor-agent 2026.12.23-045d656) could not run, the CLI answering `Authentication required`.
- **Tracking:** none.
- **Workaround:** none needed: `ask_parent` and the kill at the end of the grace period do not depend on the hooks, so a delegate on any vendor is stopped at the deadline at the latest ([Stopping a delegate](delegate-sessions.md#stopping-a-delegate)).
- **Detail:** [Stopping a delegate](delegate-sessions.md#stopping-a-delegate).

### L48: per-server MCP tool allow and deny are not on every vendor

- **What:** a per-server `tools` block (`mcp_servers.<name>.tools`) is enforced as follows. `deny`: Claude Code (`--disallowedTools=mcp__plugin_<harness>_<server>__<tool>`, the form Claude Code gives a harness's server tools; the plain `mcp__<server>__<tool>` matched nothing live. Under MCP isolation the tools are named `mcp__<server>__<tool>`, so ynh passes that form as well) and Copilot CLI (`--deny-tool <server>(<tool>)`, which refuses the denied tool's call while still listing the tool); on Codex, Cursor and OpenCode, `ynh run` names each tool on stderr as not enforced, because none has a way to name an MCP tool. `allow`: Copilot CLI only (the server's `tools` field in its MCP document); every other vendor gets one stderr line per server saying it is not enforced. `ynh agent run` applies neither: it names each on stderr as not enforced.
- **Owner:** the vendors: no MCP tool name in Codex's `--disable`, in Cursor, or in OpenCode's `permission` keys (`ToolDenyArgs` has no key for an `mcp__server__tool` name). Claude Code has no per-server allow list.
- **Evidence:** the launch-argument tests (`TestRun_ToolsDenyReachesVendor`, `TestRun_IncludedServerToolsDenyReachesVendor`) show what each launch carries; the live check is under "Narrowing one MCP server" in [Tool deny](tool-deny.md#narrowing-one-mcp-server).
- **Tracking:** none.
- **Workaround:** use `deny` on Claude Code where a tool must be absent, or on Copilot CLI where a call to it must be refused (Copilot still lists the tool); elsewhere do not rely on the filter.
- **Detail:** [Tool deny](tool-deny.md#narrowing-one-mcp-server).

### L49: Codex at none has no shell, so it reads no files

- **What:** at the permission level `none`, a Codex run has no shell tool, so no command runs, and since Codex reads files through the shell, the model reads no file either. A skill is listed, but its body loads only when the prompt or task names it (`$<harness>:<skill>`). A command gets no refusal line, since none is attempted; a refused file edit does. Until [ynh #1284](https://github.com/eyelock/ynh/issues/1284), v0.20.0, `none` kept the shell under Codex's read-only sandbox and commands that only read ran.
- **Owner:** the vendor: Codex's read-only sandbox runs commands that only read without asking, and it has no file-reading tool apart from the shell, so ynh holds `none` with `--disable shell_tool`.
- **Evidence:** live, 2026-12-27, codex-cli 0.180.0: a headless A2A delegate at `none`, from a Codex parent, asked to run `ls -a` had no tool to run it, and its file edit was refused; `ynh run` one-shot loaded a skill only by its `$<harness>:<skill>` name. `codex exec` run directly with the same arguments had no shell tool with `shell_tool = true` set in config, in a subagent and on resume. The mapping is pinned by `TestFor_Golden` (`internal/permission/permission_test.go`). `ynh agent run --backend codex --auto-approve none` uses the same mapping and has not been run live.
- **Tracking:** none.
- **Workaround:** put what the session needs in the task, or name the skill; where it must read files and run no command, use Claude Code, Copilot CLI or OpenCode.
- **Detail:** [Permission levels: Codex at `none`](permission-levels.md#codex-at-none).

### L50: A person's own Cursor run, most of the harness not shown live

- **What:** a person's own `ynh run -v cursor` starts cursor-agent in the project, writes nothing there and loads the harness as a plugin ynh builds in the sealed snapshot, passed with `--plugin-dir`: skills, agents, commands, MCP servers (the delegates' server included) and hooks. The instructions, the `--instructions` text and each always-applied rule's body reach the session as the `additional_context` of a `sessionStart` hook ynh adds, because a Cursor plugin delivers neither ([L34](#l34-a-cursor-plugin-carries-no-instructions), [L26](#l26-cursor-packages-drop-rule-bodies-and-commands-need-a-slash-prompt)). Harness hooks run in the project, as on the other vendors. A rule with globs stays in the plugin's `rules/`. Before v0.20.0 none of it reached the session. A delegate (`transport: a2a`) runs the same way in its parent's folder, from v0.20.0, and is refused in a folder Cursor does not trust. A [baked harness image](docker.md)'s run still loads none of it. In print mode two hooks do not run ([L8](#l8-cursor-print-mode-skips-two-hooks)).
- **Owner:** unknown until verified; ynh for the baked image.
- **Evidence:** live through ynh, 2026-12-29, cursor-agent 2026.12.23-045d656, in a folder Cursor trusts: the harness's MCP server started and listed its tool; in an interactive session with a first prompt its `on_session_start` hook ran with the project as its working folder, saw `AGENT_MEMORY_SIZE` and was given `CURSOR_PLUGIN_ROOT` naming the plugin in the snapshot; `git status` in the project showed nothing from ynh, and no file of the snapshot changed. The account's usage limit refused every model turn, so nothing that needs the model was shown through ynh: the instructions, rules and the project's `AGENTS.md` being followed, a skill or agent being used, a `before_tool` hook blocking a write, an MCP tool answering (one-shot or interactive), `--resume`, a rule with globs, commands and profiles. By hand, without ynh, on a hand-built plugin, 2026-12-28 (cursor-agent 2026.12.15-99da7c2 and 2026.12.23-045d656): a `sessionStart` hook's text reached the model in 7 of 7 runs, a skill and an agent loaded, a `preToolUse` hook that denies blocked a write with `--force`, an MCP call was refused in print mode without `--force` and returned with it, and `--resume` kept the instructions. Not shown live for a delegate: that it follows its harness's instructions, writes in its parent's folder and gets an answer through `ask_parent`; that two delegates in one folder each follow only their own harness; and the refusal in an untrusted folder or a new git worktree by cursor-agent itself (the refusal and the arguments are unit-tested with a stand-in).
- **Tracking:** [ynh #1295](https://github.com/eyelock/ynh/issues/1295), v0.20.0.
- **Workaround:** use another vendor for a session that must be shown to carry the harness.
- **Detail:** [Vendor Notes](vendors.md#vendor-notes).

### L51: OpenCode keeps a resumed session's model

- **What:** `ynh run -v opencode --resume` in the interactive screen refuses `--model`, with or without a prompt, and so does an interactive launch that passes `-c`, `--continue`, `-s` or `--session` through, including `-s` with an id that does not exist yet. A one-shot resume (`opencode run`) is passed the flag as before.
- **Owner:** the vendor. OpenCode 2.5.1's interactive command has no `--model`, and the `model` config key ynh sets for a new session does not change a resumed one.
- **Evidence:** live, 2026-12-23, OpenCode 2.5.1: `opencode --standalone -c` with another model in `OPENCODE_CONFIG_CONTENT` kept the session's model, with and without `--prompt`.
- **Tracking:** [ynh #1368](https://github.com/eyelock/ynh/issues/1368).
- **Context level:** it is set on a model, so such a session takes none either: `--context` is refused ([levers](levers.md#context)).
- **Workaround:** leave `--model` out and choose the model with `/models`, or resume one-shot with a prompt.
- **Detail:** [Vendor Notes](vendors.md#vendor-notes).

### L52: tasks and notices in a live session

- **What:** an interactive `ynh run` of an installed harness is told of a task delegated to it, and of its own delegates' questions and finishes. On Claude Code, Codex and Copilot CLI, ynh's hooks print the line, and the typed nudge wakes an idle session. On Codex this needs an accepted harness ([L7](#l7-codex-hooks-need-an-accepted-harness)). On OpenCode the generated plugin adds the line to the session, and nothing is typed: it goes to the session of the person's latest prompt, so before the first prompt a task waits, and each task and notice is told once. A Cursor session takes no tasks, so a task for it goes headless and its parent polls for questions and finishes.
- **Owner:** the vendor for how a line can reach a session; ynh for Cursor, which has not been run this way.
- **Evidence:** tasks on Claude Code 2.1.326, Codex 0.166.0 and Copilot CLI 1.0.113, live ([ynh #907](https://github.com/eyelock/ynh/issues/907)). OpenCode 2.5.1, live on macOS with a local `ollama/qwen3` model, 2026-12-29, two interactive `ynh run` sessions: a task queued by a parent was added to the seat's session, which took it and completed it; the parent's session was told that a delegate asked a question and that one had finished; and a task queued after the seat ran a subagent went to the seat's own session, not the child ([ynh #1320](https://github.com/eyelock/ynh/issues/1320)). Typed text and an open command palette were left alone in the spike on the same route ([ynh #1320 comment](https://github.com/eyelock/ynh/issues/1320#issuecomment-7975110724)). Not run: other OpenCode versions, Linux, resumed sessions.
- **Tracking:** none for OpenCode. Cursor: none yet.
- **Workaround:** on Cursor, hold calls with a `wait` or poll `delegate_list`.
- **Detail:** [Delegating to a live session](delegate-sessions.md#delegating-to-a-live-session).
