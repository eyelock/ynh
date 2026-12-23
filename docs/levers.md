# Model, effort, context and memory

Four settings change what a session costs and how much it takes in: the **model**, the reasoning **effort**, the **context** level and the **memory** size. This page lists what each vendor receives for each one, where each can be set, and which setting wins.

Memory and context are different things:

- **Memory** is how much memory is loaded into a session. ynh passes the size as the `AGENT_MEMORY_SIZE` environment variable, and the harness's hooks read it. ynh loads no memory itself.
- **Context** is where a session compacts: the number of tokens at which the vendor summarises the conversation. It does not change the model's context window.

Checked on 2026-12-23 at `develop` [e4e22534](https://github.com/eyelock/ynh/commit/e4e22534), for v0.20.0. The model, effort and memory cells are checked against the code by `TestLeversPageMatchesCode` in `cmd/ynh/levers_docs_test.go`. The context cells follow [ynh #1352](https://github.com/eyelock/ynh/issues/1352), which is not built.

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

> **Watch out:** OpenCode 2.5.1's interactive command has no `--model`, so ynh sets the model in its config for that launch. It refuses a model `opencode models` does not list, and a model on an interactive resume: `--resume`, or a passed-through `-c`, `--continue`, `-s` or `--session` ([L51](vendor-parity.md#l51-opencode-keeps-a-resumed-session-s-model)).

With a [local model backend](vendors.md#local-model-backends), the model in `-v <backend>/<vendor>/<model>` reaches Claude Code as `ANTHROPIC_MODEL=<model>` and Codex as `-c model=<model>`. The other three vendors are refused a backend. With `--model=<name>` as well, ynh passes both and the vendor chooses: Claude Code 2.1.357 and codex-cli 0.177.1 both ask the backend for `<name>`.

### ynh agent run

| Setting | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| `--model <name>` | `--model <name>` | `--model <name>` | refused | `--model <name>` | `-m <name>` |
| `--model fast` | `--model haiku` | `--model gpt-6-luna` | refused | refused | refused |
| `--model balanced` | `--model sonnet` | `--model gpt-5.6-terra` | refused | refused | refused |
| `--model deep` | `--model opus` | refused | refused | refused | refused |
| `--effort <level>` | `--effort <level>` | `-c model_reasoning_effort="<level>"` | refused | refused | refused |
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
| `effort`: `<level>` | `--effort <level>` | `-c model_reasoning_effort="<level>"` | refused | refused | refused |

The Cursor column is refused because a delegate cannot run on Cursor at all. A delegate session never gets its parent's `AGENT_MEMORY_SIZE`: ynh removes it, and the delegate's own `default_memory` applies, or nothing.

### A native delegate (`transport: native`)

A [native delegate](delegates-reference.md) is a subagent of the parent's session, so the vendor is the parent's. ynh writes the values into the subagent's definition: frontmatter on Claude Code, or the same keys in `--agents` when the delegate has MCP servers, and the custom agent TOML file on Codex.

| Setting | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| `model`: `<name>` | `model: "<name>"` | `model = "<name>"` | ignored | refused | ignored |
| `model`: `fast` | `model: "haiku"` | `model = "gpt-6-luna"` | ignored | refused | ignored |
| `model`: `balanced` | `model: "sonnet"` | `model = "gpt-5.6-terra"` | ignored | refused | ignored |
| `model`: `deep` | `model: "opus"` | refused | ignored | refused | ignored |
| `effort`: `<level>` | `effort: "<level>"` | `model_reasoning_effort = "<level>"` | ignored | refused | ignored |

The Cursor column is refused because Cursor has no native subagents: a harness with a native delegate does not start there. Where a cell says ignored, the subagent runs on the session's own model and effort. A native delegate shares the parent's `AGENT_MEMORY_SIZE`; its own `default_memory` is not read.

### Context: coming in v0.21.0

Planned in [ynh #1352](https://github.com/eyelock/ynh/issues/1352) for `ynh run` and `ynh agent run`, and in [ynh #1353](https://github.com/eyelock/ynh/issues/1353) for delegates. None of it is in v0.20.0, where `ynh run` hands a `--context` to the vendor as typed.

| Setting | Claude Code | Codex | Copilot CLI | Cursor | OpenCode |
|---|---|---|---|---|---|
| `--context small` | `--autocompact 100000` | `-c model_auto_compact_token_limit=100000` | refused | refused | compaction settings in `OPENCODE_CONFIG_CONTENT` |
| `--context medium` | `--autocompact 200000` | `-c model_auto_compact_token_limit=200000` | refused | refused | compaction settings in `OPENCODE_CONFIG_CONTENT` |
| `--context large` | `--autocompact 400000` | `-c model_auto_compact_token_limit=400000` | refused | refused | compaction settings in `OPENCODE_CONFIG_CONTENT` |

A level that comes from the harness's `default_context` is planned to be ignored on Copilot CLI and Cursor, with a line on stderr, not refused. `ynh agent run` on Copilot CLI stays refused.

## Where each can be set

| Where | Model | Effort | Memory | Context (v0.21.0) |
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
| `ynh run` | `--memory`, then the harness's `default_memory`, then an `AGENT_MEMORY_SIZE` already in your environment |
| `ynh agent run` | `--memory`, then the harness's `default_memory`, then your environment's `AGENT_MEMORY_SIZE` if the harness's `env_passthrough` names it |
| Delegate session | the delegate's `default_memory`, then nothing |
| Native delegate | the parent session's |

When none of them names a size, `AGENT_MEMORY_SIZE` is not set. On OpenCode that has one exception: its session-start hooks run from ynh itself, not in the worker, so under `ynh agent run` with no size chosen they see your environment's value. Whether a session's hooks see the size at all differs by vendor: [What a session-start hook saw](#what-a-session-start-hook-saw).

### Context: coming in v0.21.0

| Route | Planned order |
|---|---|
| `ynh run`, `ynh agent run` | `--context`, then the harness's `default_context`, then nothing |
| Delegate session | the call's `context`, then the entry's `context`, then the delegate's `default_context`, then nothing |

v0.21.0 is also planned to let a context level choose the memory size when `--memory` is not given; the order is in [ynh #1352](https://github.com/eyelock/ynh/issues/1352).

### Exceptions

- **A task taken by a live session** of the delegate runs on that session's own model and effort. A call that names either is refused while one is live, unless it asks for `on_live: headless` ([Model and effort](delegates-reference.md#model-and-effort)).
- **`ynh agent run --resume`** does not restore `--model`, `--effort` or `--memory`. The flags given to the resume, or the harness's defaults, apply.

## What a session-start hook saw

Run live on 2026-12-23 (macOS) for [ynh #1348](https://github.com/eyelock/ynh/issues/1348): an accepted harness with an `on_session_start` hook that writes `AGENT_MEMORY_SIZE` to a file, started with `--memory small`.

| Vendor | `ynh run`, one-shot and interactive | `ynh agent run` |
|---|---|---|
| Claude Code 2.1.357 | `small` | `small` |
| Codex (codex-cli 0.177.1) | `small` | `small` |
| Copilot CLI 1.0.129 | `small` | not driven by `ynh agent run` |
| OpenCode 2.5.1 | `small` | `small` (before this check, unset) |
| Cursor (cursor-agent 2026.11.22-e9042b2) | **the harness's hook does not run** | **the harness's hook does not run** |

**Cursor cannot read the size from a harness.** A person's own run starts in your project, and the `ynh agent run` worker in the task's worktree, and neither loads the harness's hooks. ynh still sets the variable, and a `sessionStart` hook in the project's own `.cursor/hooks.json` saw `small` on both. So when a size is chosen for Cursor, by `--memory` or `default_memory`, ynh warns:

```
warning: memory size small: Cursor does not run this harness's hooks, so none of them reads AGENT_MEMORY_SIZE
  Fix: read it from a sessionStart hook in the project's .cursor/hooks.json, or run with another vendor
```

Delegate sessions were not part of this run.

## See also

- [Agent loop: Effort](agent.md#effort): what a run reports it was asked for and what it ran with.
- [Delegates reference: Model tiers](delegates-reference.md#model-tiers): the three layers of the model tier table.
- [Vendor Feature Parity](vendor-parity.md): every other feature, vendor by vendor.
