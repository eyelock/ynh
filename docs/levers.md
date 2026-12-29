# Model, effort, context and memory

Four settings change what a session costs and how much it takes in: the **model**, the reasoning **effort**, the **context** level and the **memory** size. This page lists what each vendor receives for each one, where each can be set, and which setting wins.

Memory and context are different things:

- **Memory** is how much memory is loaded into a session. ynh passes the size as the `AGENT_MEMORY_SIZE` environment variable, and the harness's hooks read it. ynh loads no memory itself.
- **Context** is where a session compacts: the number of tokens at which the vendor summarises the conversation. It does not change the model's context window.

Checked on 2026-12-23 at `develop` [e4e22534](https://github.com/eyelock/ynh/commit/e4e22534), for v0.20.0. The model, effort and memory cells are checked against the code by `TestLeversPageMatchesCode` in `cmd/ynh/levers_docs_test.go`. The context cells of `ynh run` and `ynh agent run` are checked by the same test.

## What each vendor receives

In the tables, `<name>` is a vendor's own model name, `<level>` is `low`, `medium` or `high`, and `<size>` is `small`, `medium` or `large`. `fast`, `balanced` and `deep` are [model tier words](delegates-reference.md#model-tiers): ynh swaps the word for a model of that tier. The cells show the built-in models, which [`model_tiers`](harnesses.md#model-tiers-optional) can change.

- **refused**: ynh stops with an error before the vendor starts. A refused model tier word is accepted once `model_tiers` names a model for it.
- **ignored**: the session starts without the setting.

### ynh run

| Setting | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| `--model=<name>` | `--model=<name>` | `--model=<name>` | `--model=<name>` | `--model=<name>` | `--model=<name>` (one-shot; interactive: `model` in its config) |
| `--model=fast` | `--model=haiku` | `--model=gpt-6-luna` | refused | refused | refused |
| `--model=balanced` | `--model=sonnet` | `--model=gpt-5.6-terra` | refused | refused | refused |
| `--model=deep` | `--model=opus` | refused | refused | refused | refused |
| `--effort=<level>` | `--effort=<level>` | `--effort=<level>` | `--effort=<level>` | `--effort=<level>` | `--effort=<level>` |
| `--context=small` | `--autocompact 300000` | `-c model_auto_compact_token_limit=300000` | refused | refused | refused (without `--model`) |
| `--context=medium` | `--autocompact 500000` | `-c model_auto_compact_token_limit=500000` | refused | refused | refused (without `--model`) |
| `--context=large` | `--autocompact 700000` | `-c model_auto_compact_token_limit=700000` | refused | refused | refused (without `--model`) |
| `--memory=<size>` | `AGENT_MEMORY_SIZE=<size>` | `AGENT_MEMORY_SIZE=<size>` | `AGENT_MEMORY_SIZE=<size>` | `AGENT_MEMORY_SIZE=<size>` | `AGENT_MEMORY_SIZE=<size>` |

`ynh run` has no `--effort` of its own. It hands the flag to the vendor as typed, unchecked, as it does any flag it does not know:

| Vendor | What the vendor's CLI does with `--effort` | The vendor's own form |
|---|---|---|
| Claude Code 2.1.357 | takes it | `--effort=<level>` |
| Codex (codex-cli 0.177.1) | exits: `unexpected argument '--effort'` | `-c=model_reasoning_effort=<level>` |
| Copilot CLI 1.0.129 | takes it | `--reasoning-effort=<level>` |
| Cursor (cursor-agent 2026.11.22-e9042b2) | exits: `unknown option '--effort'` | none; some models take it in the name, `--model='<name>[effort=high]'` |
| OpenCode 2.5.1 | exits: `Unrecognized flag: --effort` | none; a variant in the model id, `--model=<provider>/<model>#<variant>` |

> **Watch out:** in `ynh run`, join every vendor flag to its value with `=`, as the forms above do. ynh does not know which vendor flags take a value, so when nothing follows, a value after a space is read as the prompt: `--model opus` prompts `opus`, `--effort high` prompts `high`, and Codex's `-c model_reasoning_effort=high` prompts `model_reasoning_effort=high`. Each starts a one-shot run instead of a session.

> **Watch out:** only `--model` takes a model tier word. `-m fast` reaches the vendor as `-m fast`.

> **Watch out:** OpenCode 2.5.1's interactive command has no `--model`, so ynh sets the model in its config for that launch. It refuses a model `opencode models` does not list, and a model on an interactive resume: `--resume`, or a passed-through `-c`, `--continue`, `-s` or `--session` ([L51](vendor-parity.md#l51-opencode-keeps-a-resumed-session-s-model)). Such a resume takes no context level either, even with `--model`: see [Context](#context).

With a [local model backend](vendors.md#local-model-backends), the model in `-v <backend>/<vendor>/<model>` reaches Claude Code as `ANTHROPIC_MODEL=<model>` and Codex as `-c model=<model>`. The other three vendors are refused a backend. With `--model=<name>` as well, ynh passes both and the vendor chooses: Claude Code 2.1.357 and codex-cli 0.177.1 both ask the backend for `<name>`.

### ynh agent run

| Setting | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| `--model <name>` | `--model <name>` | `--model <name>` | refused | `--model <name>` | `-m <name>` |
| `--model fast` | `--model haiku` | `--model gpt-6-luna` | refused | refused | refused |
| `--model balanced` | `--model sonnet` | `--model gpt-5.6-terra` | refused | refused | refused |
| `--model deep` | `--model opus` | refused | refused | refused | refused |
| `--effort <level>` | `--effort <level>` | `-c model_reasoning_effort="<level>"` | refused | refused | refused |
| `--context small` | `--autocompact 300000` | `-c model_auto_compact_token_limit=300000` | refused | refused | refused (without `--model`) |
| `--context medium` | `--autocompact 500000` | `-c model_auto_compact_token_limit=500000` | refused | refused | refused (without `--model`) |
| `--context large` | `--autocompact 700000` | `-c model_auto_compact_token_limit=700000` | refused | refused | refused (without `--model`) |
| `--memory <size>` | `AGENT_MEMORY_SIZE=<size>` | `AGENT_MEMORY_SIZE=<size>` | refused | `AGENT_MEMORY_SIZE=<size>` | `AGENT_MEMORY_SIZE=<size>` |

The Copilot CLI column is refused because `ynh agent run` does not drive Copilot CLI at all. A harness's `default_model`, `default_effort`, `agent.effort` and `default_memory` give the same cells as the flags, refusals included.

### A delegate session (`transport: a2a`)

What the delegate's own vendor receives, whether the value comes from the call, the `delegates_to` entry or the delegate's defaults.

| Setting | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| `model`: `<name>` | `--model=<name>` | `--model=<name>` | `--model=<name>` | refused | `--model=<name>` |
| `model`: `fast` | `--model=haiku` | `--model=gpt-6-luna` | refused | refused | refused |
| `model`: `balanced` | `--model=sonnet` | `--model=gpt-5.6-terra` | refused | refused | refused |
| `model`: `deep` | `--model=opus` | refused | refused | refused | refused |
| `effort`: `<level>` | `--effort <level>` | `-c model_reasoning_effort="<level>"` | `--reasoning-effort <level>` | refused | refused |

A delegate's `context` is given to its own `ynh run` as `--context`, so each vendor receives what [Context](#context) says for that flag. A level the call or the entry chose is refused where the flag would be; the delegate's `default_context` is not applied there, and the delegation starts.

The Cursor column is refused because a delegate cannot run on Cursor at all. On Copilot CLI the model must take an effort: its `auto` model does not (1.0.129), and the delegation ends `failed`. A delegate session never gets its parent's `AGENT_MEMORY_SIZE`: ynh removes it. A `context` level from the call or the entry is the size; with neither, the delegate's own `default_memory` applies, else its `default_context`, or nothing.

### A native delegate (`transport: native`)

A [native delegate](delegates-reference.md) is a subagent of the parent's session, so the vendor is the parent's. ynh writes the values into the subagent's definition: frontmatter on Claude Code, or the same keys in `--agents` when the delegate has MCP servers, and the custom agent TOML file on Codex.

| Setting | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| `model`: `<name>` | `model: "<name>"` | `model = "<name>"` | ignored | refused | ignored |
| `model`: `fast` | `model: "haiku"` | `model = "gpt-6-luna"` | ignored | refused | ignored |
| `model`: `balanced` | `model: "sonnet"` | `model = "gpt-5.6-terra"` | ignored | refused | ignored |
| `model`: `deep` | `model: "opus"` | refused | ignored | refused | ignored |
| `effort`: `<level>` | `effort: "<level>"` | `model_reasoning_effort = "<level>"` | ignored | refused | ignored |

The Cursor column is refused because Cursor has no native subagents: a harness with a native delegate does not start there. Where a cell says ignored, the subagent runs on the session's own model and effort. No subagent is given an entry's `context`: it runs inside the parent's session, and ynh warns. A native delegate shares the parent's `AGENT_MEMORY_SIZE`; its own `default_memory` is not read.

### Context

A level is where the session compacts: `small` is 300,000 tokens, `medium` 500,000 and `large` 700,000, whatever the model. It does not change the model's context window, and a level that does not fit the window leaves the vendor's own limit in charge. `ynh run` and `ynh agent run` take `--context`, and a harness may set `default_context`; when neither names a level, ynh passes nothing. A delegate takes one too: see [A delegate's context level](delegates-reference.md#context-level).

- **Claude Code.** `CLAUDE_CODE_AUTO_COMPACT_WINDOW` beats the flag, so ynh leaves it out of the vendor's environment when a level applies. `/autocompact` still works inside the session. Claude Code compacts before the conversation reaches the level (see [below](#what-a-live-session-did)). The level reaches its subagents too, though one that takes in a large batch in a single step can finish above it without compacting.
- **OpenCode** takes the level only when ynh knows the model: `--model provider/model`, `-m` on `ynh run`, a model tier word given to `--model`, or `default_model` under `ynh agent run`. A session resumed interactively (`--resume`, or a passed-through `-c`, `--continue`, `-s` or `--session`) takes no level, because it keeps its own model and `--model` is refused there ([L51](vendor-parity.md#l51-opencode-keeps-a-resumed-session-s-model)): `--context` is refused and `default_context` is not applied. To set one, resume one-shot with `--model provider/model` and a prompt. Otherwise ynh merges that model's `limit.input` into `OPENCODE_CONFIG_CONTENT`, above the level by the 15% (at least 16k) OpenCode keeps free: 352942, 588236 and 823530. OpenCode takes the smaller of this and the model's context, and a lower limit OpenCode already holds for the model is kept, whether from its own model list, a config file or that variable. Where several config files declare one for the model, the lowest is used. To read it, ynh starts a private `opencode serve` at launch and stops it again, which adds a moment to the start (longer on a first run, while OpenCode fetches its model list, and at most 15 seconds); when it cannot, it says so in one line on stderr and sets the level's limit.
- **The vendor's own setting** given by hand (Claude Code's `--autocompact`, Codex's `-c` or `--config model_auto_compact_token_limit=`) is refused beside `--context`, and wins over `default_context`.
- **A vendor that cannot take a level** refuses `--context` before anything starts. With `default_context` it starts, and ynh says so in one line on stderr.
- On `ynh run`, any other `--context` value goes to the vendor as typed (Copilot CLI has its own `--context`). `ynh agent run` refuses it.

### What a live session did

Run live on 2026-12-24 (macOS) through `ynh run` at `develop` [8074b5c2](https://github.com/eyelock/ynh/commit/8074b5c2), for [ynh #1352](https://github.com/eyelock/ynh/issues/1352): `--context small`, beside the same session without it. `small` was 100,000 tokens then; it is 300,000 now. Token counts are those each vendor recorded for its requests.

| Vendor and model | Session | With `--context small` | Without |
|---|---|---|---|
| Claude Code 2.1.358, `haiku` (Haiku 5.5) | interactive | compacted four times: three at 74,000 to 76,000 while it read files, and once at 67,500 in the turns that ran subagents | no compaction up to 137,000 |
| | resumed, interactive | compacted a 138,000 session before its first turn, and again at 78,000 | no compaction up to 162,000 |
| | two subagents of the session | one compacted three times, at 67,000 to 89,000; the other went from 26,700 to 171,300 and handed back without compacting | no compaction up to 196,000 |
| Codex (codex-cli 0.180.0), `gpt-6-luna` | interactive | compacted after the first request above 100,000 (103,000) | no compaction up to 149,000 |
| | resumed, interactive | compacted a 149,000 session before its first turn | no compaction on its next turn, at 149,000 |
| OpenCode 2.5.1, `opencode/big-pickle` | interactive | compacted before a message that would have passed 100,000, and after a request of 100,300 (98,200 did not) | first compacted after 128,000 |
| | resumed, one-shot | compacted a 111,000 session before its turn | no compaction on its next turn, at 111,000 |

- **Claude Code** takes the level as its auto-compact window and keeps room free inside it, so `small` compacted from about 67,000 tokens. The subagent that did not compact had read six files in one batch, and its one request above the level was the one that handed back. Only `small` was run.
- **Codex** keeps your own messages through a compaction. A session whose size is mostly text you sent stays large, and can compact again on every turn.
- No compaction at a level of 300,000 tokens or more has been run live on a model whose window holds it, and `ynh agent run --resume` has not been run.

### A level above the model's window

Run live on 2026-12-29 (macOS): a session fed about the same amount of new text each turn until it compacted (one-shot, resumed for each turn), with `large` (700,000 tokens) and again with no level. Each vendor started, and compacted at the same turn both times.

| Vendor and model (window) | How the level was given | With `large` | Without |
|---|---|---|---|
| Claude Code 2.1.358, `claude-haiku-4-5` (200,000) | `ynh run --context large` | compacted at 199,166 tokens | compacted at 199,289 |
| Codex (codex-cli 0.180.0), `gpt-6-luna` (258,400 reported) | `-c model_auto_compact_token_limit=700000` to `codex exec` | compacted after a request of 235,603 | the same |
| OpenCode 2.5.1, `opencode/mimo-v2.6-flash-free` (200,000) | `limit.input` 823,530 in `OPENCODE_CONFIG_CONTENT` to `opencode run` | compacted after a request of 158,630 | compacted after a request of 158,625 |

So ynh sets no cap of its own.

## Where each can be set

| Where | Model | Effort | Memory | Context |
|---|---|---|---|---|
| `ynh run` flag | `--model` | not ynh's; the vendor's own flag, as typed | `--memory` | `--context` |
| `ynh agent run` flag | `--model` | `--effort` | `--memory` | `--context` |
| Harness manifest | `default_model`, not read by `ynh run` | `default_effort`, not read by `ynh run`; `agent.effort`, read by `ynh agent run` only | `default_memory` | `default_context` |
| [Backend spec](vendors.md#local-model-backends), `<backend>/<vendor>/<model>`, in `-v`, `YNH_VENDOR` or a `default_vendor` | its `<model>`, on Claude Code and Codex; `ynh agent run` refuses the spec | no | no | no |
| [Profile](profiles.md) | no | no | no | no |
| `delegates_to` entry | `model` | `effort` | no | `context`, `a2a` only |
| Delegate call (`delegate_to_<name>`) | `model`, `a2a` only | `effort`, `a2a` only | no | `context`, `a2a` only |

Which model a tier word stands for is set by `model_tiers`, in the harness manifest or in `~/.ynh/config.json`. A profile that names any of these fields fails to load, with `unknown field`.

## Which setting wins

Each setting resolves on its own: the first in its list that names a value wins.

### Model

| Route | Order |
|---|---|
| `ynh run` | `--model`, then the backend spec's `<model>`, then the vendor's own default |
| `ynh agent run` | `--model`, then the harness's `default_model`, then the vendor's own default |
| Delegate session | the call's `model`, then the entry's `model`, then the delegate's `default_model`, then the `<model>` of the backend spec it runs on, then the vendor's own default |
| Native delegate | the entry's `model`, then the delegate's `default_model`, then the session's own |

A model tier word is then looked up in `model_tiers` in `~/.ynh/config.json`, then the harness's `model_tiers`, then the vendor's built-in row. The harness is the one being run; for a delegate session it is the delegate, and for a native delegate it is the parent.

### Effort

| Route | Order |
|---|---|
| `ynh run` | the vendor's own flag, then the vendor's own default |
| `ynh agent run` | `--effort`, then the harness's `default_effort`, then its `agent.effort`, then the vendor's own default |
| Delegate session | the call's `effort`, then the entry's `effort`, then the delegate's `default_effort`, then the vendor's own default |
| Native delegate | the entry's `effort`, then the delegate's `default_effort`, then the session's own |

### Memory

| Route | Order |
|---|---|
| `ynh run` | `--memory`, then `--context`, then the harness's `default_memory`, then its `default_context`, then an `AGENT_MEMORY_SIZE` already in your environment |
| `ynh agent run` | `--memory`, then a level you named (`--context`, or one a resumed session was given by name), then the harness's `default_memory`, then its `default_context`, then your environment's `AGENT_MEMORY_SIZE` if the harness's `env_passthrough` names it |
| Delegate session | the call's `context`, then the entry's `context`, then the delegate's `default_memory`, then its `default_context`, then nothing |
| Native delegate | the parent session's |

When none of them names a size, `AGENT_MEMORY_SIZE` is not set. On OpenCode that has one exception: its session-start hooks run from ynh itself, not in the worker, so under `ynh agent run` with no size chosen they see your environment's value. Whether a session's hooks see the size at all differs by vendor: [What a session-start hook saw](#what-a-session-start-hook-saw).

### Context

| Route | Order |
|---|---|
| `ynh run` | `--context`, then the harness's `default_context`, then nothing |
| `ynh agent run` | `--context`, then on a `--resume` the checkpoint's level, then the harness's `default_context`, then nothing |
| Delegate session | the call's `context`, then the entry's `context`, then the delegate's `default_context`, then nothing |
| Native delegate | none of its own: it runs inside the parent's session |

Memory follows context, never the reverse, on every vendor: a level that a vendor cannot take still chooses the memory size.

### Exceptions

- **A task taken by a live session** of the delegate runs on that session's own model, effort and context level. A call that names one is refused while one is live, unless it asks for `on_live: headless` ([Model and effort](delegates-reference.md#model-and-effort), [Context level](delegates-reference.md#context-level)).
- **`ynh agent run --resume`** does not restore `--model`, `--effort` or `--memory`. The flags given to the resume, or the harness's defaults, apply. It does keep the context level: see [Context](#context).

## What a session-start hook saw

Run live on 2026-12-23 (macOS) for [ynh #1348](https://github.com/eyelock/ynh/issues/1348): an accepted harness with an `on_session_start` hook that writes `AGENT_MEMORY_SIZE` to a file, started with `--memory small`.

| Vendor | `ynh run`, one-shot and interactive | `ynh agent run` |
|---|---|---|
| Claude Code 2.1.357 | `small` | `small` |
| Codex (codex-cli 0.177.1) | `small` | `small` |
| Copilot CLI 1.0.129 | `small` | not driven by `ynh agent run` |
| OpenCode 2.5.1 | `small` | `small` (before this check, unset) |
| Cursor (`ynh run`: cursor-agent 2026.12.23-045d656, 2026-12-29, interactive only; `ynh agent run`: 2026.11.22-e9042b2) | `small` | **the harness's hook does not run** |

**Cursor's worker cannot read the size from a harness.** The `ynh agent run` worker starts in the task's worktree and does not load the harness's hooks, but a `sessionStart` hook in the project's own `.cursor/hooks.json` saw `small`. When a size is chosen there, ynh warns:

```
warning: memory size small: the Cursor worker does not run a harness's hooks, so none of them reads AGENT_MEMORY_SIZE
  Fix: read it from a sessionStart hook in the project's .cursor/hooks.json, or use another backend
```

A person's own run does load them, from v0.20.0: on 2026-12-29 (cursor-agent 2026.12.23-045d656) a harness's `on_session_start` hook saw `small` under `ynh run -v cursor --memory small`. A baked image's run does not, and ynh warns:

```
warning: memory size small: Cursor does not run this image's harness hooks, so none of them reads AGENT_MEMORY_SIZE
  Fix: read it from a sessionStart hook in the project's .cursor/hooks.json, or run with another vendor
```

Delegate sessions were not part of this run.

## See also

- [Agent loop: Effort](agent.md#effort): what a run reports it was asked for and what it ran with.
- [Delegates reference: Model tiers](delegates-reference.md#model-tiers): the three layers of the model tier table.
- [Vendor Feature Parity](vendor-parity.md): every other feature, vendor by vendor.
