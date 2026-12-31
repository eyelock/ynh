# Vendor Support

ynh works with multiple AI coding assistants. The vendor determines which CLI is launched and where config files are placed. Your harnesses and artifacts stay the same regardless of vendor.

## Supported Vendors

Run `ynh vendors` to see what's available:

```
$ ynh vendors
NAME      DISPLAY NAME        CLI       CONFIG DIR  AVAILABLE
claude    Claude Code         claude    .claude     true
codex     OpenAI Codex        codex     .codex      true
copilot   GitHub Copilot CLI  copilot   .copilot    true
cursor    Cursor              agent     .cursor     true
opencode  OpenCode            opencode  .opencode   true
```

If `~/.ynh/config.json` declares any [local model backends](#local-model-backends), `ynh vendors` (including `--format json`) also lists one extra row per configured `<backend>/<vendor>` pair — the exact spec string `-v` accepts — so a caller can discover what's launchable on this machine without parsing config.json itself.

## Feature Parity

What each vendor receives from a harness under `ynh run`, `ynh agent run` and `ynd export`, and whose each gap is, is in [Vendor Feature Parity](vendor-parity.md). What each receives for a model, an effort and a memory size is in [Model, effort, context and memory](levers.md). This page covers how each vendor is launched and where its files go.

Which vendors are core and which are extended, and what a release guarantees for each, is in [Vendor Support Tiers](vendor-tiers.md). What that means when you use one is in [What a Vendor's Support Tier Means for You](what-support-tiers-mean.md).

## Launch Strategies

Each vendor gets the strategy that matches its capabilities:

| Vendor | Launch | Artifacts | Process |
|--------|--------|-----------|---------|
| **Claude** | Child process with `--plugin-dir` | Native plugin loading | Supervised |
| **Codex** | Child process with `cmd.Dir` (the project, from v0.19.0) | Inline `-c` overrides and, with skills, a session Codex home; symlinks into project only with `--install` | Supervised |
| **Cursor** | Child process with `cmd.Dir` (the project, from v0.19.0) | Symlinks into project, only with `--install` | Supervised |
| **Copilot** | Child process with `--plugin-dir` | Native plugin loading | Supervised |
| **OpenCode** | Child process of `opencode --standalone` with `OPENCODE_CONFIG_DIR` | Native config-directory loading | Supervised |

Claude and Copilot support `--plugin-dir` natively, and OpenCode loads a whole config directory named by `OPENCODE_CONFIG_DIR`, so ynh needs no symlinks for all three. Cursor takes a plugin with `--plugin-dir`, which a person's own run uses, and Codex has no such flag. `ynh run` writes nothing into your project for either; `--install` plants symlinks there when you ask for them.

### Supervision

Every vendor CLI is a child of `ynh run`, and ynh stays alive as its parent for the whole session, with or without telemetry. There is no opt-in flag, and ynh has no zero-runtime mode. The child keeps ynh's terminal and environment. Claude, Copilot and OpenCode also keep ynh's working directory (the project), and so does a person's own Cursor run, from v0.19.0: it starts in the project and gets the harness as a plugin, passed with `--plugin-dir` (see [Vendor Notes](#vendor-notes)). Codex does too: a person's own run starts in your project, and a delegate session in its parent's folder (a Cursor delegate does from v0.20.0, see [Where a Cursor delegate works](delegates-reference.md#where-a-cursor-delegate-works-v0-20-0)). Both read the harness from the run directory through inline `-c` overrides, and a harness with skills also gets a session Codex home ([delegates reference](delegates-reference.md#where-a-codex-delegate-works-v0-18-2)).

| Event | What ynh does |
|-------|---------------|
| The CLI exits | ynh exits with the same code (0, 1 and 255 are passed through exactly). A CLI ended by a signal gives `128` plus the signal number, as a shell reports it. |
| Ctrl-C (SIGINT) or Ctrl-\\ (SIGQUIT) | Nothing. The terminal delivers it to the CLI, and ynh stays alive until the CLI exits. ynh does not forward it (the CLI would see it twice) and does not set it to ignored (the CLI would inherit that). Left to Go's default, SIGQUIT would dump ynh's goroutines and end the session. |
| SIGTERM or SIGHUP sent to ynh | Forwarded to the CLI. |
| ynh is killed (SIGKILL) or crashes | The CLI is ended, so no vendor CLI is left running without its parent. On Linux the kernel does it (parent-death signal). On macOS a small detached watchdog shell does it within about three seconds; if the watchdog cannot start, the CLI runs unwatched. |

A process that looked at the vendor's parent and found the shell now finds ynh.

### Symlink Installation (Codex/Cursor)

A Codex delegate whose harness carries skills runs with a session Codex home that links your own Codex home and adds the harness's skills (v0.19.0; v0.18.2 refused it): see [A Codex delegate carries its skills](delegates-reference.md#a-codex-delegate-carries-its-skills-v0-19-0).

A Cursor delegate runs in its parent's folder from v0.20.0, with its harness loaded as a plugin, and only in a folder Cursor already trusts. See [Where a Cursor delegate works](delegates-reference.md#where-a-cursor-delegate-works-v0-20-0).

For vendors that need symlinks:

```bash
david -v cursor --install     # creates .cursor/ symlinks in current project
david -v cursor               # launches normally
david -v cursor --clean       # removes symlinks
```

`--install` links the harness's skills, agents, rules and commands (on Codex, commands as skills). It writes no instructions, hooks or MCP servers into the project. The links keep resolving when the harness is run with another vendor, and show what the last run with their own vendor assembled. Links planted by v0.19.1 or earlier go through a path every run moves; run `--install` again to replace them.

Codex reads a project's custom agents only as TOML files in `.codex/agents/` ([Codex's subagent docs](https://learn.chatgpt.com/docs/agent-configuration/subagents)), so a harness's own agents are written there as `<name>.toml`, not linked as Markdown. Each sets the three fields a custom agent must: `name` and `description` from the agent's frontmatter (the file name, and a description naming the agent, when it has none) and `developer_instructions` from its body. An `effort` of `low`, `medium` or `high` becomes `model_reasoning_effort` at the same level, the mapping `ynh agent run --effort` uses for Codex ([Effort](agent.md#effort)); `xhigh` and `max` are dropped, as ynh maps only those three. Codex has no tool allowlist, so `tools` and `disallowedTools` cannot carry over: the run prints a warning naming the agent for each of them it declares, such as `warning: agent "reviewer": Codex custom agents cannot restrict tools, so its tools list is dropped`. When `tools` leaves out `Bash` (whole, or as `Bash(...)` for some commands), the agent file sets `features.shell_tool = false`, so the agent has no shell tool, and the warning says so; whether a custom agent honours that setting has not been checked live. No other frontmatter field carries over: Claude Code's `model` names are not Codex models, and a custom agent inherits the session's permissions and MCP servers. Codex refuses an MCP tool call on a one-shot run, so `ynh run` one-shot and every `ynh agent run --backend codex` turn approve the harness's own MCP servers' tools unless the manifest sets `mcp_manual_approval` ([Codex Format](mcp.md#codex-format)). Codex registers custom agents only from enabled config layers, and a project's `.codex/` is enabled only when the project is trusted. So on every Codex launch, `ynh run` (interactive, one-shot, with a first prompt, or resumed) and `ynh agent run` register each agent file they wrote in the run directory with `-c agents.<name>.config_file="<absolute path>"` and `-c agents.<name>.description=...`. Codex treats those flags as a config layer that is always enabled, so no trust is needed, whatever Codex's working directory. Codex splits a `-c` key on every `.`, so an agent whose `name` holds anything but letters, digits, `-` and `_` (a `.`, for instance) is not registered, and the run prints a warning naming it. OBSERVED live on codex-cli 0.166.0 (2026-10-31, ynw-t7i): through `ynh run` one-shot and resumed, and through `ynh agent run --backend codex`, a `spawn_agent` call naming the agent or delegate as its `agent_type` succeeded, and Codex's session log for the subagent records it under that agent role. The interactive `codex` has not been run live. A Codex export carries no agents, since Codex plugins have none.

Without `--install`, a run plants nothing and asks nothing. `--install` records the install.

`--clean` removes the symlinks the install made, then the artifact folder (such as `.cursor/rules`) and the config folder (`.cursor`) when each is left empty. A folder that still holds anything stays. ynh does not record whether a folder existed before the install, so an empty one you created earlier is removed too.

Installations are tracked in `~/.ynh/symlinks.json`. Use `ynh status` to see all installations and `ynh prune` to clean up orphaned ones.

## Choosing a Vendor

**Per-harness** (in `.agents/harness/plugin.json`):

```json
{
  "default_vendor": "claude"
}
```

**Per-session** (CLI flag overrides everything):

```bash
david -v codex
```

**Global default** (in `~/.ynh/config.json`):

```json
{"default_vendor": "claude"}
```

Resolution order: **CLI flag (`-v`) > `YNH_VENDOR` env var > harness default > global config**.

`YNH_VENDOR` is honored by both `ynh` commands (`ynh run`, `ynh agent run`) and `ynd` commands (`preview`, `export`, `create`, `compress`, `inspect`, `marketplace`).

Any of these — the flag, the env var, or either `default_vendor` — also accepts a **backend-redirected spec** instead of a plain vendor name, to run that vendor against a local model instead of its cloud API. See [Local Model Backends](#local-model-backends) below. `ynh agent run` follows the same order but refuses a backend spec: it drives only `claude`, `codex`, `cursor` and `opencode` (see [Agent](agent.md)).

## Local Model Backends

By default a vendor CLI talks to its normal cloud API (Anthropic for Claude Code, OpenAI for Codex). A **backend spec** redirects it at a different model server instead — e.g. a local [Ollama](https://ollama.com) instance — without changing anything else about the session: same CLI, same MCP servers, same tools, same skills. Quality then depends entirely on the local model, not on ynh.

A backend isn't a separate flag — it's the same `-v` you already use for vendor selection, extended with two optional `/`-separated segments:

```
-v <vendor>                    # plain vendor, e.g. -v claude — unchanged, no backend
-v <backend>/<vendor>          # vendor's default model against <backend>
-v <backend>/<vendor>/<model>  # explicit model against <backend>
```

`<backend>` is a name you define in `~/.ynh/config.json`; `<vendor>` and `<model>` are otherwise ordinary vendor/model names. This flows through the exact same `-v` / `YNH_VENDOR` / harness `default_vendor` / global `default_vendor` precedence chain as plain vendor selection — no separate resolution rule to learn.

### Setting up Ollama

1. Install Ollama: `brew install ollama` (macOS) or see [ollama.com/download](https://ollama.com/download).
2. Start the server, if it isn't already running as a background service: `ollama serve`. Check with `curl http://localhost:11434/api/tags`.
3. Pull a model: `ollama pull qwen3` (or any tool-calling-capable model — see caveats below). This can be several GB.
4. Define the `ollama` backend's connection details in `~/.ynh/config.json` (below), then select it per invocation with `-v ollama/<vendor>/<model>` — no separate config entry needed per model.

### Configuring a backend

Use `ynh backend add` rather than hand-editing `~/.ynh/config.json` — it validates the vendor name and won't silently create a malformed entry:

```bash
ynh backend add ollama claude --base-url http://localhost:11434 --auth-token ollama --type ollama
ynh backend add ollama codex  --base-url http://localhost:11434/v1/
```

```bash
ynh backend list                    # human-readable, includes live-discovered models
ynh backend list --format json      # structured: backend, vendor, type, base_url, has_auth_token, models
ynh backend remove ollama codex     # drop just the codex connection
ynh backend remove ollama           # drop the whole backend
```

`--type` (currently only `ollama` is recognized) enables live model discovery — see below. `--env KEY=VALUE` (repeatable) is an escape hatch for anything backend-specific beyond `base_url`/`auth_token`.

This writes to the same `~/.ynh/config.json` `backends` map either way — `ynh backend add` is just a validated way to get there. Directly, the shape is:

```json
{
  "backends": {
    "ollama": {
      "type": "ollama",
      "vendors": {
        "claude": {
          "base_url": "http://localhost:11434",
          "auth_token": "ollama"
        },
        "codex": {
          "base_url": "http://localhost:11434/v1/"
        }
      }
    }
  }
}
```

Then:

```bash
ynh run david -v ollama/claude/qwen3        # Claude Code against local qwen3
ynh run david -v ollama/codex/gpt-oss:120b  # Codex against local gpt-oss:120b
```

With no backend segment (`-v claude`), behavior is unchanged — the vendor talks to its real cloud API. Note the `base_url` format is **not interchangeable** between vendors: Codex's OpenAI-compatible endpoint needs the `/v1/` suffix; Claude's Anthropic-compatible one does not.

Each vendor's connection is applied differently:

- **`claude`** — sets `ANTHROPIC_BASE_URL` to `base_url` verbatim, sets `ANTHROPIC_AUTH_TOKEN` to `auth_token`, and clears `ANTHROPIC_API_KEY` so no real key leaks to the local server. The model segment becomes the `ANTHROPIC_MODEL` env var, not a `--model` CLI flag — Claude Code treats `--model`/`/model` as an explicit user choice and persists it to `~/.claude/settings.json` as the default for *all future sessions*, which would leak a backend's model (e.g. `qwen3`) into unrelated, non-redirected launches. `ANTHROPIC_MODEL` only affects the current process.
- **`codex`** — writes a `[model_providers.<provider>]` block into `~/.codex/config.toml` with `base_url` verbatim and `wire_api = "responses"`, then passes `-c model_provider=<provider>` and `-c model=<model>`. `<provider>` is the backend name, except for the names Codex reserves (`openai`, `ollama`, `lmstudio`, `amazon-bedrock`), which ynh writes as `ynh-<backend>`: the `ollama` backend becomes `ynh-ollama`.

An earlier ynh wrote `[model_providers.ollama]`, which newer Codex refuses to load (`model_providers contains reserved built-in provider IDs`), inside ynh or not. The next `ynh run` against any Codex backend removes that block if it holds only what ynh wrote. To fix it by hand, or if you have added to the block, delete `[model_providers.ollama]` and its lines from `~/.codex/config.toml`.

An `env` map on a `backends.<name>.vendors.<vendor>` entry is an escape hatch for anything backend-specific beyond these fields.

`-v ollama/claude` with no model segment does **not** prompt you to pick one — it launches with the vendor's own default model id, which Ollama won't recognize, and the vendor CLI errors out. Use `ynh vendors` (below) to see which models are actually installed before picking one.

### Discovering installed models

Set `"type": "ollama"` on a backend and `ynh vendors --format json` queries that server's `/api/tags` live and expands its rows into one per **installed** model — `"ollama/claude/qwen3"`, not just `"ollama/claude"` — using whichever vendor connection is configured (the model list comes from the server itself, independent of vendor). This is how a caller enumerates exactly which specs will actually work, without guessing at model names or parsing `config.json`:

```bash
$ ynh vendors
NAME                  DISPLAY NAME                  CLI     CONFIG DIR  AVAILABLE
claude                Claude Code                   claude  .claude     true
codex                 OpenAI Codex                   codex   .codex      true
copilot               GitHub Copilot CLI             copilot .copilot    true
cursor                Cursor                         agent   .cursor     true
opencode              OpenCode                       opencode .opencode  true
ollama/claude/qwen3   Claude Code (ollama · qwen3)   claude  .claude     true
```

If the server is unreachable, or `type` is omitted/unrecognized, `ynh vendors` falls back to the plain `"<backend>/<vendor>"` row instead of failing the whole listing — model discovery is best-effort, not a hard dependency of vendor listing.

### Ollama caveats

These come from Ollama's own docs, not ynh:

- Tool-calling reliability depends entirely on the local model — qwen3-class models are what's documented as working well; not every model on [ollama.com/library](https://ollama.com/library) supports tool calling.
- Use a model with at least a 64k context window for non-trivial repos (`ollama show <model>` reports a model's context length).
- Claude Code's extended-thinking and prompt-caching behavior isn't something Ollama's Anthropic-compatible API actually implements — the parameters are accepted but have no effect.
- `tool_choice` forcing, token-counting, the Batches API, PDF input, and image-by-URL are not supported by Ollama's Anthropic compatibility layer.

## Vendor Notes

**Claude Code** - Full interactive and non-interactive support. Uses `--plugin-dir` for artifact loading and `--append-system-prompt` for harness instructions. Requires `claude` CLI installed. See [claude.ai/code](https://claude.ai/code).

**OpenAI Codex** - Full interactive and non-interactive support. **Where it works (v0.19.0, [ynh #1116](https://github.com/eyelock/ynh/issues/1116) and [ynh #1098](https://github.com/eyelock/ynh/issues/1098)):** a person's own `ynh run -v codex` starts Codex in the project, the folder you ran it from, and a delegate session in its parent's folder. The harness is read from ynh's sealed snapshot through inline `-c` overrides: its instructions (rules included) as `developer_instructions`, its agents, delegates and MCP servers, and its hooks when the harness is accepted and current. A harness with skills also runs with `CODEX_HOME` set to a session home that links your own Codex home and adds the harness's skills ([delegates reference](delegates-reference.md#a-codex-delegate-carries-its-skills-v0-19-0)), so ynh writes nothing into the folder and asks no consent; symlinks planted by an earlier run or `--install` are no longer needed, and `--clean` removes them. Codex reads the project's own `AGENTS.md` itself, so ynh appends nothing to the harness's instructions. **Resume:** `ynh run -v codex --resume` finds the newest session that started in this folder and carries a marker line, `(ynh-harness: <run name>)`, which ynh appends to the `developer_instructions` it passes (OBSERVED live on codex-cli 0.175.0, 2026-12-10, L1: the rollout records the `-c developer_instructions` text as a developer-role message, so the marker can be read back; a session you started there without ynh, or by another harness, is never picked). With none found, or a store it cannot read, it stops and says so; `--resume=<id>` names one. It never falls back to `resume --last`. OBSERVED live on the same version (L2): in a project ynh has not marked trusted, Codex does not load the project's own `.codex/` layer (`Untrusted project-local configuration is disabled`) but does read its `AGENTS.md`, so ynh never passes a trusted-project override for the project. Requires `codex` CLI installed. Codex requires a Git working tree — if running in a non-Git directory (e.g. Docker containers), pass `--skip-git-repo-check` as a vendor flag. See [openai.com/codex](https://openai.com/codex). A one-shot run with real Codex answered a codeword set only in the harness's instructions and one set only in the project's `AGENTS.md`, left only the file it was told to write in the project and wrote nothing else into it (OBSERVED, codex-cli 0.175.0, a harness with no skills). A one-shot `ynh run` and every `ynh agent run --backend codex` turn approve the tools of the harness's own MCP servers, unless the manifest sets [mcp_manual_approval](harnesses.md#mcp-manual-approval-optional) ([MCP servers](agent.md#mcp-servers)).

**Cursor Agent** - Interactive and non-interactive launches; which Cursor cells were shown live is in [Vendor Feature Parity](vendor-parity.md). `--install` links artifacts into a project with symlinks. Requires `agent` CLI installed (`curl https://cursor.com/install -fsS | bash`). Uses `-p` for non-interactive prompts. See [cursor.com/cli](https://cursor.com/cli). **Where it works (v0.19.0, [ynh #1149](https://github.com/eyelock/ynh/issues/1149)):** a person's own `ynh run -v cursor` starts cursor-agent in the project, the folder you ran it from, and never passes `--trust`: see [Cursor Workspace Trust](#cursor-workspace-trust). From v0.20.0 the harness comes with it ([ynh #1295](https://github.com/eyelock/ynh/issues/1295)): ynh builds a Cursor plugin in the sealed snapshot (skills, agents, commands, rules, MCP servers and hooks) and passes it with `--plugin-dir`, writing nothing into your project (no `.cursor/` links, no `.cursorrules`). Cursor delivers neither an instructions file nor an always-applied rule's body from a plugin, so ynh adds a `sessionStart` hook of its own, first in the list, whose `additional_context` holds the harness's instructions, the `--instructions` text and those rules. Each harness hook runs in your project (`cd "$CURSOR_PROJECT_DIR" && ` goes before it), and a `./` script stays in the plugin. How much of this was shown live is [L50](vendor-parity.md#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live). A [baked harness image](docker.md)'s run does not load the harness. A one-shot run at the permission level `all`, the default for an accepted harness, passes `--force`, which applies in your project, so it needs a folder Cursor already trusts. Every such run prints one line: `ynh: Cursor runs in <project> with this harness loaded as a plugin from outside it; a one-shot run needs a folder Cursor already trusts.` Before v0.19.0 it started in the session's own snapshot under `$YNH_HOME/run/.snapshots/` and passed `--trust` for an accepted harness. A [Cursor delegate](delegates-reference.md#where-a-cursor-delegate-works-v0-20-0) runs the same way, in its parent's folder. `ynh run -v cursor --install` still links the skills, agents, rules and commands when you ask for them. **Resume:** `ynh run -v cursor --resume` resumes the newest chat that ynh launched in this folder. Cursor records no instructions ynh could mark, so ynh notes each launch (folder and start time) in `<ynh cache>/cursor-launches/<harness>.json`, and a chat is ynh's only when it started in exactly this folder, at or within two minutes after a noted launch (read from `~/.cursor/chats/*/<chatId>/meta.json`, fields `cwd` and `createdAtMs`; an undocumented format, pinned by tests on fixtures). A chat you started in the folder without ynh is never picked, except one started within that two minutes of a ynh launch there. With none found, or a store it cannot read, it stops and says so; `--resume=<id>` names one. It never falls back to `--continue`.

**GitHub Copilot CLI** - Full interactive and non-interactive support. Uses `--plugin-dir` for artifact loading, like Claude. Requires `copilot` CLI installed. A non-interactive run at level `all`, the default, gets `--allow-all-tools` (added automatically), which approves every tool. As on every vendor, a one-shot run is refused before launch for an installed harness you have not accepted (`ynh trust accept`), and for a folder harness without `--trust`. A delegate's run (the delegate launcher sets `YNH_DELEGATION_HANDLE`) also gets `--silent`, so the result its parent receives is the answer alone, without Copilot's model-selection banner and stats block; a person's run is unchanged and keeps them. Harness instructions are projected into the calling project's `.github/instructions/ynh-harness.instructions.md`, because Copilot doesn't read plugin-bundled `AGENTS.md` via `--plugin-dir` (OBSERVED live on Copilot CLI 1.0.105, 2026-11-05, so `ynd export -v copilot` writes none); that file is left behind after the run and holds no secrets, but ynh adds it to the repository's own `.git/info/exclude` (not your `.gitignore`), so it does not show in `git status` or get picked up by `git add -A`, in the project or in a worktree of it. A folder that is not a git repository has nothing to exclude it from, and a file your project already tracks stays tracked ([ynh #792](https://github.com/eyelock/ynh/issues/792)). MCP servers are not projected: Copilot doesn't read a plugin-bundled `.mcp.json` either, so ynh passes the run directory's 0600 `.copilot/.mcp.json` with `--additional-mcp-config @<file>`, which keeps the expanded credentials out of your project. The instructions file gets one frontmatter block, `applyTo: "**/*"` so it is always on, followed by any fields of the harness instructions' own frontmatter except `applyTo`. **Hooks** are written into the `--plugin-dir` plugin (`.copilot/hooks/hooks.json`), not into your repository, and fire in an untrusted folder (verified on Copilot CLI 1.0.105). See [Hooks: Copilot format and trust](hooks.md#copilot-format-and-trust). See [github.com/features/copilot/cli](https://github.com/features/copilot/cli).

**OpenCode** - Full interactive and non-interactive support, for **OpenCode 2.x only**; 1.x is refused with a clear message (the two differ in launch model, config schema and plugin API, and both install an `opencode` binary). Install 2.x with `brew install anomalyco/tap/opencode-v2`. OpenCode 2 runs every command through a shared background service that ignores the client's environment, so ynh launches `opencode --standalone` with `OPENCODE_CONFIG_DIR` pointing at the run directory's `.opencode/`; no symlinks. Skills load from `skills/`. Agents load from `agents/`, with their frontmatter translated: OpenCode silently drops an agent that has a comma-string `tools:`, a bare model alias such as `sonnet`, or a `color:`, so ynh keeps `description`, `mode` (an agent with none gets `mode: all`, since OpenCode refuses to run a mode-less agent as a subagent), `permissions` and a `provider/model` model, and Claude `tools:` become deny-by-default permissions (an agent whose `permissions:` is written inline as well is refused at assembly, as its tool lists could not be enforced; write `permissions:` as a block list instead). Commands go to `commands/`; bundle commands run through OpenCode's command API (2.2.3, live), but not from a one-shot `opencode run` prompt, where `/name` reaches the model as plain text and there is no flag to run a command. OpenCode 2 reads `AGENTS.md` only (its `instructions` config key is accepted but ignored) and has no concept of rules, so ynh composes `.opencode/AGENTS.md` at launch from the harness instructions, the rules and the runtime context. MCP servers go in `.opencode/opencode.json` under `mcp.servers`; by default OpenCode reaches MCP tools through its Code Mode, so the model calls them from inside one `execute` tool; an agent with a Claude `tools:` list may not use `execute`, so Code Mode is off for it and the MCP tools it is granted are ordinary tools. **Hooks** are supported, all but `on_session_end` (OpenCode has no such event, a vendor limit). The tool, prompt and stop hooks go through a generated plugin, `.opencode/plugins/ynh-hooks.ts`, because OpenCode 2 has no declarative hooks; `on_session_start` is not in the plugin: ynh runs it once before launch and folds its output into `AGENTS.md`; see [Hooks](hooks.md#opencode-hooks-are-a-generated-plugin) for the event mapping and caveats. Resume with `-s <id>` or `-c` works, but ynh cannot pin the session itself because OpenCode keeps sessions in SQLite, so it is the same as Codex. There is no plugin manifest and no marketplace format, and OpenCode does not read Agent Plugins packages: `ynd export -v opencode` writes the run-directory layout with no manifest, leaving delegates out with a warning (see [Export Output by Vendor](#export-output-by-vendor)). For `ynh agent run --backend opencode`, effort is refused (select a variant with `--model provider/model#variant`) and auto-approve accepts `all` only. OpenCode is not a [`ynd compress`/`ynd inspect`](ynd.md) LLM vendor: it has no argument that turns its tools off. A `--model` on an interactive launch is set as `model` in `OPENCODE_CONFIG_CONTENT` for that launch, as OpenCode's interactive command has no such flag; ynh first checks that `opencode models` lists it (a few seconds), because OpenCode would otherwise start another model without saying so, and refuses `--model` on an interactive resume (`--resume`, or a passed-through `-c` or `-s`), which keeps the session's model, and so takes no [context level](levers.md#context) there ([L51](vendor-parity.md#l51-opencode-keeps-a-resumed-session-s-model)). A one-shot run passes `--model` to `opencode run`. OpenCode's free models need no login, which makes one handy for a smoke test: pick one from `opencode models` (for example `opencode/deepseek-v4.1-flash-free`), as the free list changes. See [opencode.ai/v2/docs](https://opencode.ai/v2/docs).

### Cursor Workspace Trust

In an interactive session Cursor asks you for Workspace Trust itself. A one-shot run passes `--force`, which cursor-agent takes as trust for that run, so the folder's own `.cursor/` hooks would run with no question. Before any launch it passes `--force`, ynh therefore asks Cursor whether it already trusts the folder, with `agent -p ""` and no input. That makes no model call and takes a few seconds. A `--resume` with a focus and no typed prompt counts, since ynh passes it `--force` too.

Only Cursor's "trusted" answer lets the run start. An untrusted folder, any other answer, an error or no answer within 30 seconds is refused before anything launches. To fix it, run `agent` in that folder once and accept its trust prompt. ynh never passes `--trust` for you. Trust of a folder covers its subfolders; a new git worktree of a trusted repository is not trusted.

A [Cursor delegate](delegates-reference.md#where-a-cursor-delegate-works-v0-20-0) is a one-shot run in its parent's folder, so it is asked about the same way, and in an untrusted folder its delegation ends `failed`.

The same goes for `ynh agent run` on Cursor, at every `--auto-approve` level and with or without a harness: before the worker starts, ynh asks about the run folder or `--worktree`, and each granted [workspace folder](workspace.md), and refuses one Cursor does not trust. A CI runner or container needs that folder trusted in Cursor beforehand.

For `ynh run`, the folder is the one you run from, or the one you pass Cursor with `--workspace`. Pass `--workspace` a folder path, not a saved workspace's name: Cursor reads a saved name before a path and opens the folders saved under it, so a one-shot run refuses a value that is a name in `~/.cursor/cli-workspaces.json`, or any value when it cannot read that file. `./name` means a folder of the same name. `ynh agent run` makes the same check on the path it passes. Each added folder is asked about too, whether you pass it with `--add-dir` (`--add-dir x` or `--add-dir=x`) or it is a [workspace folder](workspace.md) granted to the harness, and one that is not trusted refuses the run. `--worktree` is not asked about separately: it is a worktree of the repository already checked, and another branch or ref comes in only if you name it with `--worktree-base`.

## Export Output by Vendor

`ynd export` produces vendor-native plugin layouts. Each vendor has a different file structure:

| | Claude | Cursor | Codex | Copilot | OpenCode |
|---|---|---|---|---|---|
| **Manifest** | `.claude-plugin/plugin.json` | `.cursor-plugin/plugin.json` | `.codex-plugin/plugin.json` | `.claude-plugin/plugin.json` | *none* |
| **Skills** | `skills/<name>/SKILL.md` | `skills/<name>/SKILL.md` | `skills/<name>/SKILL.md` | `skills/<name>/SKILL.md` | `skills/<name>/SKILL.md` |
| **Agents** | `agents/<name>.md` | `agents/<name>.md` | *excluded* | `agents/<name>.md` | `agents/<name>.md` |
| **Rules** | `rules/<name>.md` | `rules/<name>.mdc` (an always-applied rule arrives without its body; see [L26](vendor-parity.md#l26-cursor-packages-drop-rule-bodies-and-commands-need-a-slash-prompt)) | *excluded* | *excluded* | `rules/<name>.md` |
| **Commands** | `commands/<name>.md` | `commands/<name>.md` | *excluded* | `commands/<name>.md` (Copilot loads them as skills, see [L24](vendor-parity.md#l24-commands-in-a-copilot-package)) | `commands/<name>.md` |
| **Instructions** | *none* (a Claude Code plugin cannot carry them) | *none* (a Cursor plugin cannot carry them; see [L34](vendor-parity.md#l34-a-cursor-plugin-carries-no-instructions)) | *none* (a Codex plugin cannot carry them) | *none* (a Copilot plugin cannot carry them) | `AGENTS.md` |
| **Hooks** | `hooks/claude.json` | `hooks/cursor.json` | `hooks/codex.json` | `hooks.json` (Copilot-only; a merged package with Claude uses `hooks/claude.json`) | `.opencode/plugins/ynh-hooks.ts` |
| **MCP servers** | `mcp/claude.json` | `mcp.json` | `.mcp.json` | `.github/mcp.json` | `.opencode/opencode.json` |
| **Marketplace** | `.claude-plugin/marketplace.json` | `.cursor-plugin/marketplace.json` | `.agents/plugins/marketplace.json` | `.github/plugin/marketplace.json` (installed live; see [L28](vendor-parity.md#l28-copilot-marketplace-index)) | *not supported* |

Key differences between runtime and export:

- **Runtime** places artifacts inside the vendor config directory (e.g., `.claude/skills/`)
- **Export** places artifacts at the plugin root (e.g., `skills/`) — the standard distributable layout
- Claude and Copilot exports carry no instructions: a plugin cannot (OBSERVED live, 2026-11-05, ynh #722). `claude -p --plugin-dir` on a `ynd export -v claude` package (Claude Code 2.1.318) and `copilot -p --plugin-dir` on a `ynd export -v copilot` package (Copilot CLI 1.0.105), each holding a codeword set only in the harness's `AGENTS.md` and another in a skill, returned the skill's codeword and "unknown" for the instructions' (two runs on Claude Code, one on Copilot), and a codeword in the project's own `CLAUDE.md` did reach Claude Code. So `ynd export -v claude` and `-v copilot` write no `AGENTS.md` or `CLAUDE.md` and say so; a merged package keeps the shared `AGENTS.md` only for the vendors that read it. Under `ynh run` the instructions do reach both. To ship instructions with a plugin, put them in the installing project's own file (`CLAUDE.md` for Claude Code, `.github/instructions/*.instructions.md` for Copilot, which is where `ynh run` projects them). Claude Code does have a plugin route that is not an instructions file: a plugin whose `settings.json` is `{"agent": "<plugin>:<agent>"}` runs that plugin agent as the main thread, and its body then acts as the instructions (also observed live); ynh does not generate it, as it replaces the user's default agent
- Cursor export carries no instructions: a Cursor plugin cannot (ynh #739). Cursor's plugin docs list six components, rules, commands, agents, skills, hooks and MCP servers, and no instructions file ([Plugins](https://cursor.com/docs/plugins), [Plugins reference](https://cursor.com/docs/reference/plugins)); `AGENTS.md` is read from a project's root and subdirectories ([Rules](https://cursor.com/docs/context/rules)), and `.cursorrules` is not mentioned there. OBSERVED live on cursor-agent 2026.11.05, 2026-11-05: `cursor-agent -p --plugin-dir` on a `ynd export -v cursor` package whose `.cursorrules` and `AGENTS.md` held a codeword returned "unknown" for it in 3 runs, while the package's skill, agent and hook codewords came back. So `ynd export -v cursor` writes neither file and says so; a merged package keeps the shared `AGENTS.md` only for the vendors that read it. A person's own `ynh run` on Cursor delivers no instructions ([L50](vendor-parity.md#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live)). To ship instructions with a plugin, put them in the installing project's `AGENTS.md`.
- Codex export carries skills, hooks and MCP servers (`.mcp.json`). Agents, rules, commands and delegates are excluded with warnings. **Instructions are CANNOT**: a Codex plugin cannot carry them, so `ynd export -v codex` writes no `AGENTS.md` and says so (OBSERVED live on codex-cli 0.166.0, 2026-11-05: a `ynd export -v codex` package, installed with `codex plugin marketplace add` and `codex plugin add`, loaded its skill and its MCP server (`codex mcp list` showed it; a `codex exec` call reached the tool and was stopped only by the one-shot approval rule), but a codeword set only in its `AGENTS.md` was never returned, twice). Under `ynh run` the harness's instructions do reach Codex; to ship them in a package, put them in the installing project's `AGENTS.md`. An MCP tool of a plugin's server needs approval on a one-shot `codex exec`: `ynh run` grants it for a harness's own servers and a plugin install does not. To approve a plugin's server, set `[plugins."<name>@<marketplace>".mcp_servers.<server>] default_tools_approval_mode = "approve"` in Codex's `config.toml` (a `-c` override of the same key does not take); with it a `codex exec` call completed and returned the tool's result (OBSERVED live on codex-cli 0.166.0, 2026-11-05)
- Hooks go to the session path at runtime (`.claude/hooks/hooks.json`, `.cursor/hooks.json`, `.codex/hooks.json`, `.copilot/hooks/hooks.json`) and to `hooks/<vendor>.json` at the plugin root in an export, named by the `"hooks"` field of that vendor's manifest, never both. A plugin never reads the session path, and there is no shared `hooks/hooks.json`, so a merged package never hands one vendor's format to another (see [Hooks: Config File Locations](hooks.md#config-file-locations))
- MCP config goes to the session path at runtime (`.claude/.mcp.json`, `.cursor/mcp.json`) and to the plugin path in an export (`mcp/claude.json`, named by the `"mcpServers"` field of `.claude-plugin/plugin.json`, and Cursor's root `mcp.json`), never both, for the same reason. Every vendor in a merged package has its own MCP file, and each manifest names only a file that is there (see [MCP Servers: Config File Locations](mcp.md#config-file-locations))
- Codex is included in merged export (`--merged`): `.codex-plugin/plugin.json` sits beside the other vendors' manifests and points at `skills/`, the hooks file and `.mcp.json`, so Codex ignores the agents, rules and commands the other vendors read from the same directory, and ignores the shared `AGENTS.md` too. `ynd export --merged` says so with the same warning a per-vendor Codex export prints. Pass `-v` without `codex` to leave it out
- OpenCode has no plugin manifest, no marketplace format and no Agent Plugins support. `ynd export -v opencode` writes the same layout the run directory holds (artifacts, `AGENTS.md`, `.opencode/opencode.json` and the generated hooks plugin), but nothing installs it as a plugin and no marketplace entry is produced. Delegates are left out with a warning, as for Codex. Rules are exported as files rather than composed into `AGENTS.md`, which only happens at launch. In `--merged` mode OpenCode adds no manifest, only its `.opencode/` MCP and hooks files when the harness has them
- Copilot export carries commands and leaves rules out, with a warning. Rules ride in the instructions, which a Copilot plugin cannot carry. A Copilot plugin's `commands/` load as skills, reached by name through the skill tool, with no `/name` expansion (OBSERVED live on Copilot CLI 1.0.105, 2026-11-05: `copilot -p --plugin-dir` on a `ynd export -v copilot` package, whose command replied with a codeword, called `skill(<command>)` and returned it; see [L24](vendor-parity.md#l24-commands-in-a-copilot-package))
- Under `ynh run`, rules reach Claude Code, Copilot and Codex by being appended to the instructions they read, always on and without path scoping; an export package cannot carry them to those vendors. See [Rules](artifacts.md#rules). Codex reads no commands from a project, so under `ynh run` a harness's commands reach it as skills (see [L3](vendor-parity.md#l3-codex-commands-arrive-as-skills)); an export package carries none
- Cursor loads a `ynd export -v cursor` package (OBSERVED live on cursor-agent 2026.11.05-86047df, 2026-11-05, at `develop` c29ebd6, [ynh #735](https://github.com/eyelock/ynh/issues/735)): its skills, agent and session context arrive, and four of its six hooks fire in print mode ([L8](vendor-parity.md#l8-cursor-print-mode-skips-two-hooks)). Its instructions never reached the model, so the export writes none ([L34](vendor-parity.md#l34-a-cursor-plugin-carries-no-instructions)); an always-applied rule was offered without its body, and a command is reached in print mode only as a `/name` prompt ([L26](vendor-parity.md#l26-cursor-packages-drop-rule-bodies-and-commands-need-a-slash-prompt)). Its MCP server loads, but a tool call in print mode needs approval ([L33](vendor-parity.md#l33-cursor-package-mcp-tools-need-approval-in-print-mode)). Deferred to a later release: a live load of the package written after [ynh #742](https://github.com/eyelock/ynh/pull/742), the rule's investigation ([ynh #739](https://github.com/eyelock/ynh/issues/739)), and a tool call with an approval in place ([ynh #744](https://github.com/eyelock/ynh/issues/744))
- Copilot uses Claude's plugin manifest format (`.claude-plugin/plugin.json`), since Copilot's own plugin loader reads the same schema. At runtime the manifest and MCP config nest under `.copilot/`, the `--plugin-dir` target; an export always puts the manifest at the plugin root beside the skills, and MCP config at `.github/mcp.json` there. In a package that also carries Claude, the shared manifest's `"mcpServers"` names Claude's `mcp/claude.json`; see [MCP Servers: Config File Locations](mcp.md#config-file-locations) for what that means for Copilot

See [ynd export](ynd.md#export) for full command reference.

## Agent Plugins Export

`ynd export --format agent-plugin` writes one package in the
[Agent Plugins](https://agent-plugins.org) open format instead of a tree per
vendor. The portable core (root `plugin.json`, `skills/`, `mcp.json`) is the
same whichever vendors are selected; `-v` chooses which clients' own files
join it, each where that client documents reading them:

| | Loads the format | What `-v` adds to the package |
|---|---|---|
| Codex | yes | `com.openai/hooks/hooks.json`, named under `extensions.com.openai` |
| Copilot / VS Code | yes | `com.github.copilot/agents/` and `com.github.copilot/commands/` (same subset as the vendor export; no live load of `commands/` in this namespace has been shown, only of a vendor-export package) and `com.github.copilot/hooks/hooks.json` |
| Cursor | yes, core only | nothing: Cursor has published no extension namespace, and does not expand `${PLUGIN_ROOT}` or `${PLUGIN_DATA}` |
| OpenCode | no | nothing: OpenCode does not read Agent Plugins packages |
| Claude Code | no | `.claude-plugin/plugin.json`, `mcp/claude.json` and `hooks/claude.json` (named by that manifest, as in its own plugin export), `agents/`, `rules/` and `commands/` at the root: a compatibility package, as the spec's migration guide describes |

Anything the selected vendors cannot receive is reported as a warning rather
than dropped in silence. See [ynd export](ynd.md#export) for the rules the
portable `mcp.json` applies to each server.

## Vendor Spec Tracking

Vendor plugin formats evolve frequently. The `vendor-adapters` skill (`.agents/skills/vendor-adapters/`) maintains current documentation links, format mappings, and known discrepancies for each vendor. Consult it when updating adapters or verifying spec compliance.

## Adding a New Vendor

Adding a vendor touches more than its adapter file. The [`add-vendor-adapter`](https://github.com/eyelock/ynh/blob/main/.agents/skills/add-vendor-adapter/SKILL.md) skill is the checklist of every file to change, and [CONTRIBUTING.md](https://github.com/eyelock/ynh/blob/main/.github/CONTRIBUTING.md#vendor-adapters) describes the `Adapter` interface and the launch patterns.
