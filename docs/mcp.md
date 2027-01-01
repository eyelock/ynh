# MCP Servers

MCP (Model Context Protocol) servers provide tools and resources that AI coding agents can use during a session. A harness can declare MCP server dependencies so that the correct servers are configured automatically when the harness is installed or previewed.

ynh treats MCP server declarations as part of the harness template. At assembly time, each vendor adapter translates the canonical format into the vendor's native MCP configuration.

> **Note:** MCP servers can vary by [profile](harnesses.md#profiles). When a profile is selected, its `mcp_servers` field is deep-merged with the top-level servers: profile keys win on collision, absent keys are inherited, a server's `env` map is merged key by key, and setting a server to `null` removes an inherited one. See [Profiles](profiles.md#merge-semantics).

## Why Harnesses Declare MCP Servers

Without harness-level MCP declarations, each developer must manually configure MCP servers per vendor per project. A harness that requires a database query tool or a documentation server can declare those dependencies once, and ynh handles vendor translation.

## Manifest Format

MCP servers are declared under the top-level `mcp_servers` key in `.agents/harness/plugin.json`. Each key is the server name, and the value defines either a stdio server (with `command` + `args`) or a remote server (with `url`).

The transport vocabulary is the one defined by the [Agent Plugins](https://agent-plugins.org/specification) specification: `stdio`, `streamable-http` and `sse`. A server may declare it with `type`; when it does not, `command` means `stdio` and `url` means `streamable-http`. The only case that needs the field is a remote server that still speaks the deprecated HTTP+SSE transport.

### Stdio Server

A stdio server runs as a subprocess:

```json
{
  "name": "my-harness",
  "version": "0.1.0",
  "mcp_servers": {
    "sqlite": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-sqlite", "/path/to/db.sqlite"],
      "env": {
        "NODE_ENV": "production"
      }
    }
  }
}
```

### HTTP Server

An HTTP server connects to a remote endpoint:

```json
{
  "name": "my-harness",
  "version": "0.1.0",
  "mcp_servers": {
    "docs-api": {
      "url": "https://docs.example.com/mcp",
      "headers": {
        "Authorization": "Bearer ${DOCS_API_KEY}"
      }
    }
  }
}
```

### Legacy SSE Server

A remote server on the deprecated HTTP+SSE transport declares it, because nothing else in the entry can:

```json
{
  "mcp_servers": {
    "events": {
      "type": "sse",
      "url": "https://legacy.example.com/sse"
    }
  }
}
```

### Fields

| Field | Type | Description |
|-------|------|-------------|
| `type` | string | Transport: `stdio`, `streamable-http` or `sse`. Optional; inferred from `command` or `url` when absent |
| `command` | string | Executable to launch (stdio servers) |
| `args` | string[] | Arguments to pass to the command |
| `env` | map | Environment variables for the subprocess |
| `cwd` | string | Working directory for the subprocess (stdio servers) |
| `url` | string | Endpoint URL (remote servers) |
| `headers` | map | HTTP headers for the connection |
| `tools` | object | Narrows the server's tools: `allow` keeps only the named tools, `deny` removes them, in the server's own names. See [Tool deny](tool-deny.md#narrowing-one-mcp-server) |

Each server must have either `command` or `url`, not both. Validation rejects servers with neither or both.

A declared `type` must agree with those fields: `stdio` needs a `command`, and `streamable-http` and `sse` need a `url`. Validation rejects a server that disagrees, and so does every command that loads the harness, `ynh install` and `ynh run` among them. This covers `mcp_servers`, a root `.mcp.json` that stands in for it, and what each profile's entry gives once laid over the harness's server, whether or not the profile is selected.

## Vendor Translation

### Config File Locations

| Vendor | File | Format |
|--------|------|--------|
| Claude Code | `.claude/.mcp.json` in a session, `mcp/claude.json` in a plugin | JSON with `mcpServers` key; remote servers carry `"type": "http"` or `"sse"` |
| Cursor | `.cursor/mcp.json` | JSON with `mcpServers` key; no transport field, Cursor infers it |
| Codex | `.mcp.json` in the run directory, passed to Codex as `-c mcp_servers.<name>.*` overrides (stdio and streamable HTTP; `sse` is not loaded); `.mcp.json` at the plugin root in an export | JSON with `mcpServers` key (at plugin root), same shape as Claude Code |
| Copilot | `.copilot/.mcp.json` in the run directory (`.github/mcp.json` at the plugin root in an export) | JSON with `mcpServers` key, each server requires an explicit `"type": "local"|"http"` field |
| OpenCode | `.opencode/opencode.json` (in the `OPENCODE_CONFIG_DIR` bundle) | JSON with servers under `mcp.servers`; `"type": "local"` with `command` as an array, or `"type": "remote"` with `url` |

Claude, Cursor and Copilot read MCP servers from a different file depending on how the harness reaches them, and ynh writes each file only where it is read:

| Vendor | `ynh run`, `ynd preview`, `ynh agent` (a session) | `ynd export` (a plugin) |
|--------|------|------|
| Claude Code | `.claude/.mcp.json`: `.mcp.json` at the root of the `.claude/` plugin directory the session loads | `mcp/claude.json`, named by the `mcpServers` field of `.claude-plugin/plugin.json` ([plugin reference](https://code.claude.com/docs/en/plugins-reference)) |
| Codex | `.mcp.json` in the run directory, which Codex does not read itself: every launch, `ynh agent run` included, registers each server in it with `-c mcp_servers.<name>.*` overrides (see [Codex Format](#codex-format)) | `.mcp.json` at the plugin root, named by the `mcpServers` field of `.codex-plugin/plugin.json` |
| Cursor | `.cursor/mcp.json`, the only project-level path Cursor reads ([cursor.com/docs/context/mcp](https://cursor.com/docs/context/mcp)) | `mcp.json` (no dot) at the plugin root, which a Cursor plugin discovers automatically ([cursor.com/docs/reference/plugins](https://cursor.com/docs/reference/plugins)) |
| OpenCode | `.opencode/opencode.json` in the run directory, the config bundle OpenCode launches with | `.opencode/opencode.json`, the same document; nothing loads it as a plugin, since OpenCode has no plugin manifest |
| Copilot | `.copilot/.mcp.json` in the run directory, passed to Copilot with `--additional-mcp-config` at launch, never copied into the project (see [Copilot Format](#copilot-format)) | `.github/mcp.json` at the plugin root, a default MCP path for a Copilot plugin ([Copilot CLI plugin reference](https://docs.github.com/en/copilot/reference/cli-plugin-reference)) |

A person's own `ynh run -v cursor` starts in your project and writes nothing there: the harness's servers go in the `mcp.json` of the plugin it passes with `--plugin-dir` ([L50](vendor-parity.md#l50-a-person-s-own-cursor-run-most-of-the-harness-not-shown-live)). `--install` links no MCP file.

The document is identical in both places; only the path differs. A manifest names a file only when the plugin carries it.

Every vendor in a merged package gets a file of its own. A Claude plugin reads `.mcp.json` at its root and then what its manifest's `mcpServers` names, but Codex keeps its `.mcp.json` at the root, so Claude's servers go in `mcp/claude.json` instead. Claude still loads that root file first; it holds the same document, so the merge changes nothing. Copilot also accepts `.mcp.json` at a plugin root, which is why its file is `.github/mcp.json`.

Copilot reads `.claude-plugin/plugin.json`, the manifest Claude writes. In a Copilot-only export that manifest names no MCP file and Copilot reads `.github/mcp.json`, its default. In a package that also carries Claude, the manifest's `mcpServers` names `mcp/claude.json`, and Copilot's plugin reference lists that field beside `.mcp.json` and `.github/mcp.json` without saying how the three combine. `mcp/claude.json` is in Claude's format, which gives a stdio server no `"type"` where Copilot's own file says `"local"`; CONFIRMED live (Copilot CLI 1.0.105, 2026-10-30, a package installed from a local marketplace into a scratch `COPILOT_HOME`): Copilot loads `.github/mcp.json`, so both its servers started, and does **not** load the manifest-named `mcp/claude.json`, so neither of that file's servers started ([#499](https://github.com/eyelock/ynh/issues/499); the run is written up in [#621](https://github.com/eyelock/ynh/pull/621)). `${PLUGIN_ROOT}` expands in an MCP `command`.

Each adapter spells the canonical transport in the vendor's own words:

| Canonical `type` | Claude Code | Codex | Cursor | Copilot | OpenCode |
|---|---|---|---|---|---|
| `stdio` | _(omitted)_ | _(omitted)_ | _(omitted)_ | `local` | `local` |
| `streamable-http` | `http` | `http` | _(omitted)_ | `http` | `remote` |
| `sse` | `sse` | `sse` | _(omitted)_ | `sse` | `remote` |

Claude Code rejects a `url` entry that carries no `type` and reads an untyped entry as stdio, so the `http` on a remote server is not cosmetic.

> **Claude Code:** `ynh run` passes the assembled `.claude/` directory as `--plugin-dir`, and Claude activates its MCP servers (and hooks) from there with no `/plugin install` step. They load alongside your own MCP servers (user config, claude.ai connectors) unless you isolate them: see [Running with only the harness's servers](#running-with-only-the-harness-s-servers). Copilot is the exception: see [Copilot Format](#copilot-format).

### Claude Code Format

Claude uses the same document in `.claude/.mcp.json` (a session) and `mcp/claude.json` (a plugin), with the canonical fields as they are, plus Claude's spelling of the transport on a remote server:

```json
{
  "mcpServers": {
    "sqlite": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-sqlite", "/path/to/db.sqlite"],
      "env": {
        "NODE_ENV": "production"
      }
    },
    "docs-api": {
      "type": "http",
      "url": "https://docs.example.com/mcp",
      "headers": {
        "Authorization": "Bearer ${DOCS_API_KEY}"
      }
    }
  }
}
```

**Approval on a one-shot run.** Claude Code refuses an MCP tool call it has no allow rule for, and ignores a project `.claude/settings.json` allow rule while the workspace is untrusted, so a headless session could not call its own harness's tools unless the user's own Claude settings allowed them ([ynh #858](https://github.com/eyelock/ynh/issues/858)). So a one-shot Claude Code session that `ynh run` starts of a **trusted** harness (installed and accepted, or with nothing to accept: [what follows trust](trust.md#what-follows-trust)) adds `--allowedTools=mcp__plugin_<harness>_<server>,...` for each server the harness declares: its own and those of its included harnesses. It is the same rule on every vendor that can take it, for a delegate's session and for a harness you run directly (`ynh run <harness> -- "prompt"`); a run from a folder, which the gate does not vouch for, gets none. (A folder's one-shot run needs `--trust` and opens at its [permission level](permission-levels.md): at `all`, the default, `--permission-mode bypassPermissions` approves everything.) Nor on an interactive session, or when the manifest or the profile that runs sets `mcp_manual_approval` (as for Codex below; [at `all` that stops nothing](#mcp-manual-approval-at-each-level)). It allows nothing else: not your own Claude servers, and not `ynh-delegates` (see [The delegates' server](#the-delegates-server)); `ynh-parent` has its own rule, on a delegate's session only. A baked image composes its servers when it runs, and allows the same ones. A delegate's session was shown live on 2026-11-14 at `develop` [c2690e2d](https://github.com/eyelock/ynh/commit/c2690e2d), when the rule was added to delegates only; the same rule on a direct run is unit-tested (`TestRunOneShotClaudeOwnMCPRuleFollowsGrants`) and was shown live on 2026-12-12 at `develop` [678c2259](https://github.com/eyelock/ynh/commit/678c2259) with a stand-in `claude` that prints its arguments: `ynh run <harness>` of an installed, accepted harness passed `--allowedTools=mcp__plugin_<harness>_<server>`, and the same harness run from its folder passed none.

### Cursor Format

Cursor uses `.cursor/mcp.json` in a project, or `mcp.json` at the root of an exported plugin, with the same JSON structure as Claude:

```json
{
  "mcpServers": {
    "sqlite": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-sqlite", "/path/to/db.sqlite"],
      "env": {
        "NODE_ENV": "production"
      }
    }
  }
}
```

**Session variable:** in the `.cursor/mcp.json` ynh writes for a session, each stdio server's `env` also names `"YNR_RESOURCE_ATTRIBUTES": "${env:YNR_RESOURCE_ATTRIBUTES}"` ([the session resource variable](telemetry.md#the-session-resource-variable)). This `${env:...}` form is one cursor-agent does expand.

**Cursor env var limitation:** Cursor does not expand `${VAR}` references in env values at runtime. If your MCP server needs environment variables, set them in the shell environment before launching Cursor rather than relying on `${VAR}` syntax in the config.

### Codex Format

Codex uses `.mcp.json` at the plugin root with the same JSON format as Claude. In a run, though, Codex reads no MCP file from its working directory: it reads `mcp_servers` only from its config layers, and a project's `.codex/` layer only when the project is trusted. So `ynh run` (interactive, one-shot, with a first prompt or resumed) and `ynh agent run --backend codex` (every turn) pass each server in the run directory's `.mcp.json` as `-c mcp_servers.<name>.*` overrides: `.command`, `.args`, `.env` and `.cwd` for a stdio server, or `.url` and `.env_http_headers` for a remote one. Codex treats `-c` as a config layer that is always enabled, so no trust is needed and nothing is written to your Codex config. A server whose name holds anything but letters, digits, `-` and `_` cannot be a `-c` key; the run prints a warning naming it and does not load it.

**Secrets stay off the command line.** A command line is readable by any local process (`ps -axww`), and a server's `${VAR}` references in `env` and `headers` are values by the time ynh builds the overrides. So ynh passes none of them there:

- A stdio server with an `env` is started through `ynh mcp-exec`, as for a delegate's servers on Claude (see [MCP Servers of Delegates](#mcp-servers-of-delegates)). The override carries `command="ynh"` with `args=["mcp-exec", "--env-file", <ynh home>/cache/mcp-env/<hash>/.env.ynh, "--", <command>, <args...>]` and `env={"KEY" = "${YNH_MCP_0}"}`; the values are in that `.env.ynh`, mode 0600 in a 0700 directory outside the run directory (the run directory is a sealed snapshot, and nothing is written into it at launch), and the launcher expands them in its own process. A server whose `command` or `args` hold a literal `${` is not loaded, and the run says so, since the launcher would try to expand it.
- A remote server's headers are passed with `env_http_headers`, which names the environment variable of the Codex process that holds each header's value (`env_http_headers={"Authorization" = "YNH_MCP_HEADER_SECRET_0"}`). ynh sets those variables in the environment of the Codex process it starts, never in its arguments. Codex's shell tool inherits that environment, and Codex 0.166.0 applies its default excludes (names containing `KEY`, `SECRET` or `TOKEN`) only when `shell_environment_policy.ignore_default_excludes` is `false`, which is not its default. So the variables are named so those patterns match, and ynh passes `-c shell_environment_policy.ignore_default_excludes=false` whenever a remote server has headers. ynh does not set `shell_environment_policy.exclude`, so your own exclude list still applies. The cost: on Codex's defaults (`ignore_default_excludes` is `true`), every run with a header server also hides your own `*KEY*`, `*SECRET*` and `*TOKEN*` variables from the shell tool, because ynh's `-c` setting turns the default excludes on for that run. If you set `ignore_default_excludes = true` in your own config, you get the same, since `-c` overrides your config for that run. This fails safe: it hides variables, never exposes them. The MCP client reads the variables from the Codex process, not through that policy.
- Secrets are numbered (`YNH_MCP_n`, `YNH_MCP_HEADER_SECRET_n`) in sorted server-name, then sorted key order, so the numbering is the same on every call.

**What is proven.** Observed live on codex-cli 0.166.0 (2026-11-04): a stdio server declared in `.mcp.json` loaded through `ynh run`, and Codex listed and called its tool (ynw-81jp.5). Re-checked after moving the secrets off the command line (ynw-g9pu): a stdio server whose `env` held a secret received it, and sampling `ps -axww -o args` through the run never showed it. A streamable-HTTP server (a local `http://127.0.0.1` one, no TLS), declared with a header in `.mcp.json` and reached through `ynh run` itself (`codex exec`), received its `Authorization` value on `initialize`, `tools/list` and `tools/call` with the final shell policy in place; `env` in Codex's shell tool in the same run listed neither `YNH_MCP_HEADER_SECRET_0`, nor a variable the user's own config excluded, nor a `*KEY*` variable, while an ordinary variable was still listed (ynw-2452, ynw-ibf1). Renaming the variable alone was tried first and did not hide it, since the default excludes were off. Not proven live: a remote server over TLS, or with OAuth; `ynh agent run --backend codex` loading a server (the unit tests check its arguments and environment, and the run was not made); and the interactive `codex`.

**`sse` is not loaded.** Codex supports stdio and streamable-HTTP servers; its client has no legacy HTTP+SSE transport. A server declared `"type": "sse"` would otherwise be given to Codex as a streamable-HTTP `url` and fail at the first request, so ynh does not pass it: the run prints a warning naming the server and Codex starts without it. Not tried against a real SSE server.

**Approval on a one-shot run and on workers.** `codex exec` has no one to ask, and its approval policy is `never`, so an unapproved MCP call fails with `MCP tool call requires approval, but approval policy is never`. So a one-shot `ynh run` (a prompt, not interactive, resumed or not) and every turn of an `ynh agent run --backend codex` worker add `-c mcp_servers.<name>.default_tools_approval_mode="approve"` for each server ynh loads from the run directory's `.mcp.json`: the servers the harness declares and those its included harnesses bring. They are approved because you installed the harness and accepted it, and what you accept lists each of those servers: `ynh trust show <harness>` prints them, an include's with where it comes from, and if one changes, ynh refuses the harness until you accept it again. For Copilot, a one-shot run at `all` passes `--allow-all-tools`, which covers them. A harness you have not accepted is refused before Codex starts. A harness run from a folder is not trust-checked for its own commands, so it gets no MCP approval by name, and a one-shot run of it is refused before launch, on every vendor, without `--trust`. With `--trust` it opens at its [permission level](permission-levels.md), and at `all`, the default, ynh passes Copilot `--allow-all-tools`. Accepting says that you reviewed what the harness runs; it does not sandbox it ([The gate](trust.md#the-gate)). It approves nothing else: your own servers in `config.toml` keep Codex's policy, and an interactive run is untouched. It is merged with your settings, not laid over them: a server whose `default_tools_approval_mode` your `config.toml` or your own `-c` already sets is left alone (ynh says so on stderr), and a per-tool `tools.<tool>.approval_mode` you set still wins over the server default. This includes `ynh-delegates` (see [The delegates' server](#the-delegates-server)), which ynh adds to the same file. To turn it off, set `"mcp_manual_approval": true` in the manifest (a profile may set it too; it turns off the approval of `ynh-delegates` as well); below [level `all`](permission-levels.md) the run then stops at Codex's policy until you pass an approval yourself, such as `-- -c 'mcp_servers.<name>.tools.<tool>.approval_mode="approve"'`. At `all`, the default, the setting stops nothing ([at each level](#mcp-manual-approval-at-each-level)). The runs below with the setting on are from before ynh had permission levels ([ynh #1058](https://github.com/eyelock/ynh/issues/1058)). Observed live on codex-cli 0.166.0 (2026-11-04): a one-shot run called a harness stdio server's tool and got its result; with `mcp_manual_approval` set it stopped with the approval error; a per-tool `approval_mode="prompt"` passed after `--` still stopped the call. Observed live on codex-cli 0.166.0 (2026-11-05): `ynh agent run --backend codex` on a harness with a stdio server called its tool and got the result; the same run on develop 41ae2bf, and with `mcp_manual_approval` set, stopped with the approval error. A resumed one-shot (`ynh run --resume -v codex -- "<prompt>"`) was observed live the same way on 2026-11-05: it called the harness stdio server's tool and got the result, and with `mcp_manual_approval` set it stopped with the approval error.

**Environment of a stdio server.** Codex gives an MCP server only a small default environment, not the environment of the Codex process. So for each stdio server ynh loads, it adds `-c mcp_servers.<name>.env_vars=[...]` naming every variable in the `env_passthrough` of the harness and of its included harnesses (less any the server's own `env` sets), `YNH_SESSION_ID` and `YNR_RESOURCE_ATTRIBUTES` ([the session resource variable](telemetry.md#the-session-resource-variable)), on every launch: `ynh run` (one-shot, interactive and resumed) and every turn of `ynh agent run --backend codex`. Without it, a ynm server did not see `YNM_HOME` and opened the user's own `~/.ynm` ([ynh #723](https://github.com/eyelock/ynh/issues/723)). A variable that is not set is simply absent. Only the names are recorded, in `.ynh-env-passthrough.json` in the run directory; a streamable HTTP server takes no environment. Observed live on codex-cli, 2026-11-05: `ynh run local/maymem -v codex` (one-shot and resumed) and `ynh agent run --backend codex`, with `YNM_HOME` set to a scratch store, each had `memory_status` report the scratch store; on develop the one-shot reported `~/.ynm`.

The file, as an export carries it:

```json
{
  "mcpServers": {
    "sqlite": {
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-sqlite", "/path/to/db.sqlite"],
      "env": {
        "NODE_ENV": "production"
      }
    }
  }
}
```

### Copilot Format

Copilot requires an explicit `"type"` field on every server (`"local"` for a `command`-based server, `"http"` for a `url`-based one, `"sse"` for the legacy transport). Claude Code and Codex carry `"type"` only on a remote server and treat an entry without one as stdio; Cursor has no `"type"` field and infers the transport from which fields are present:

```json
{
  "mcpServers": {
    "sqlite": {
      "type": "local",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-sqlite", "/path/to/db.sqlite"],
      "tools": ["*"]
    }
  }
}
```

**Delivery is by file, outside the project, not plugin-dir.** A root `.mcp.json` bundled in a plugin was not read via `--plugin-dir` (confirmed by hand-testing on Copilot CLI v1.0.75; not re-run on 1.0.105, whereas the `.github/mcp.json` placement is read there, as below), and the run's file is that root placement, so `ynh run` passes the generated config, `<run dir>/.copilot/.mcp.json`, with `--additional-mcp-config @<absolute path>` (session-scoped; confirmed on Copilot CLI 1.0.105: the server starts and nothing is written into the project). ynh never writes your project's `.github/mcp.json`. That run-directory file holds the servers' `${VAR}` references already expanded, so it contains real credentials. It is written at mode 0600 in the run directory and stays there, so it cannot be committed from your project. An older ynh wrote the same expanded document to your project's `.github/mcp.json`; if a Copilot run on an older version left one, delete it and rotate the credentials in it. A Copilot run warns on stderr, and never deletes the file, when the project's `.github/mcp.json` has the shape ynh wrote (only `mcpServers`, each server with `type` and `tools`) and the same server names as the run, and at least one `env` or `headers` value is a literal rather than a `${VAR}` reference (the file an older ynh wrote held expanded values; the one `ynd export` writes keeps the references, so it draws no warning). The warning names the path and never a value. The file carries no marker, so a hand-written file of the same shape and names would draw the warning too. `ynd export` writes the same document to `.github/mcp.json` at the plugin root, where an installed Copilot plugin reads it (CONFIRMED on Copilot CLI 1.0.105, 2026-11-05: the server starts both from an installed plugin and from one loaded with `--plugin-dir`). A one-shot run refuses the tool call, and an interactive session runs it once approved ([L37](vendor-parity.md#l37-copilot-package-mcp-tools-need-approval)). The manifest sits beside it at `.claude-plugin/plugin.json` in the plugin root, next to the exported skills, whatever other files the export holds.

A server's `tools` block lands in Copilot's own `tools` field: `allow` replaces the `["*"]` with the named tools, and `deny` is passed as `--deny-tool` at launch. The other vendors' MCP files carry no `tools`; Claude Code reads `deny` from `--disallowedTools`, and Codex, Cursor and OpenCode have it named on stderr as not enforced ([Tool deny](tool-deny.md#narrowing-one-mcp-server)).

### OpenCode Format

OpenCode 2 reads MCP servers from the `mcp.servers` key of `opencode.json`, not a top-level `mcpServers`. A local server's `command` is one array holding the executable and its arguments, and `env` becomes `environment`:

```json
{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "servers": {
      "sqlite": {
        "type": "local",
        "command": ["npx", "-y", "@modelcontextprotocol/server-sqlite", "/path/to/db.sqlite"],
        "environment": { "DB_KEY": "{env:DB_KEY}" }
      }
    }
  }
}
```

A `url` server becomes `"type": "remote"` with `url` and `headers`; ynh writes `"oauth": false` on it. OpenCode expands environment variables as `{env:NAME}` only (`$NAME` and `${NAME}` are not expanded in JSON strings), so ynh rewrites `${NAME}` references to that form.

A local stdio server was confirmed to connect and its tool to be callable by hand-testing; remote servers were not connected to. OpenCode reaches MCP tools through its Code Mode by default: the model sees one `execute` tool and calls `tools.<server>.<tool>(...)` inside it. Each MCP tool it calls still fires `before_tool` and `after_tool` as a tool of its own, and an `mcp__<server>__<tool>` matcher catches it; see [Hooks](hooks.md#opencode-hooks-are-a-generated-plugin).

An agent whose Claude `tools:` list names an MCP tool, such as `tools: Bash, mcp__echo__ynh_ping`, can call that tool and no other tool of the server; this was confirmed live on OpenCode 2.2.3. Such an agent's `execute` tool is denied, so Code Mode is off for it and the MCP tool is an ordinary tool named `<server>_<tool>`. OpenCode often leaves MCP tools out of the model's tool list on its first step, while a local server is still connecting, so a prompt whose very first action is an MCP call may be told the tool does not exist; it is there once the model has made any other call.

### mcp_manual_approval at each level

What a one-shot `ynh run` of an accepted harness does with a tool of the harness's own MCP server:

| Vendor | Level | Setting on | Setting off |
|---|---|---|---|
| Claude Code | `all` | called | called |
| Claude Code | `edits`, `none` | refused | called |
| Codex | `all` | called | called |
| Codex | `none` | refused | called |
| Copilot CLI | `all` | called | called |
| Copilot CLI | `edits` | refused | refused |
| OpenCode | `all` | called | called |

Run live on 2026-12-31, macOS, on `develop` [aaeee53c](https://github.com/eyelock/ynh/commit/aaeee53c), with Claude Code
2.1.358, codex-cli 0.180.0, Copilot CLI 1.0.129 and OpenCode 2.5.1, and an MCP server that logs each call. ynh refuses
Codex at `edits`. Not run: Cursor, which ynh would not start in a folder it does not trust, Copilot CLI at `none`, and
OpenCode below `all`.

An `ynh agent run` worker, and Codex's `ynh-delegates` tools, follow the same rule. Run live on the same day, machine,
commit and vendor versions, an accepted harness each time:

| Run | Level | Setting on | Setting off |
|---|---|---|---|
| `ynh agent run` worker on Claude Code, the harness's own server | `all` | called | not run |
| `ynh agent run` worker on Claude Code, the harness's own server | `none` | not called | called |
| `ynh agent run` worker on Codex, the harness's own server | `all` | called | not run |
| `ynh agent run` worker on Codex, the harness's own server | `none` | not called | called |
| One-shot `ynh run` on Codex, `delegate_list` of `ynh-delegates` | `all` | called | not run |
| One-shot `ynh run` on Codex, `delegate_list` of `ynh-delegates` | `none` | refused: `MCP tool call cancelled: interactive approval is unavailable in exec mode` | called |

"Not called" is what the server's log shows: it listed its tool and got no call. The worker's output does not print the
vendor's reason.

With the setting on, a worker is started at `all` with the vendor's approve-everything setting only with
`--auto-approve all`. Without the flag it is passed no permission flag ([Permissions](agent.md#permissions-and-auto-approve)).

## Running with only the harness's servers

By default a harness's MCP servers load alongside the servers you have already configured: your user config and, on Claude Code, your claude.ai connectors. To run with only the servers the harness composes, isolate them: its own and those of the harnesses it includes are kept, as are its delegates' (see [MCP Servers of Delegates](#isolation)), and yours and your connectors are left out.

Two ways, which combine:

- `mcp_isolation` in the manifest, a boolean that defaults to `false`. A profile may set it too, and a profile's value replaces the harness's when set, either way; a profile that leaves it out inherits.
- `ynh run --isolated-mcp`, which turns isolation on for that run. It cannot turn isolation off: a harness that declares `"mcp_isolation": true` stays isolated.

```json
{
  "mcp_servers": { "docs-api": { "url": "https://example.com/mcp" } },
  "mcp_isolation": true,
  "profiles": {
    "open": { "mcp_isolation": false }
  }
}
```

Isolation is a launch setting. It changes how `ynh run` and `ynh agent run` start the vendor CLI; an export (`ynd export`) and `ynd preview` are unchanged.

| Vendor | Isolation |
|--------|-----------|
| Claude Code | Full. ynh adds `--strict-mcp-config` and, when the harness has servers, `--mcp-config=<run dir>/.claude/.mcp.json`; `--plugin-dir` stays, so hooks still fire. A harness with no servers gets only the servers ynh adds (see [The delegates' server](#the-delegates-server)): `ynh-delegates` for A2A delegates and, on an interactive session, `ynh-inbox`. |
| Codex | Full. ynh asks `codex mcp list --json` which servers Codex would load and adds `-c mcp_servers.<name>.enabled=false` for each one the harness does not compose. Your Codex config is not written. |
| Copilot | Full. ynh asks `copilot mcp list --json` which servers Copilot would load (yours, the project's, installed plugins' and the built-ins) and adds `--disable-mcp-server <name>` for each one the harness does not compose, and `--disable-builtin-mcps`. |
| OpenCode | Full. `ynh run` already leaves your global `~/.config/opencode` config out, because it points `OPENCODE_CONFIG_DIR` at the run directory, which replaces that directory. Isolation also turns off the servers in the project's `opencode.json`: ynh reads their names from `opencode debug config` and sets `OPENCODE_CONFIG_CONTENT` with a disabled placeholder for each. Below `all`, and with a `tools.deny`, the project's config is [not read at all](permission-levels.md#opencode-below-all). |
| Cursor | Not supported, and not ynh's to fix. `cursor-agent` has no flag, environment variable or per-launch setting that leaves `~/.cursor/mcp.json` or `.cursor/mcp.json` out. ynh warns that your servers will load, and launches normally. |

On OpenCode, ynh copies nothing of your servers into the launch: each one it turns off is replaced by a placeholder (`opencode debug config` shows a `{env:NAME}` in a command or url with the value substituted, so a copy could carry a credential). On Codex, Copilot and OpenCode, ynh can turn off only the servers the vendor's own listing reports, by name. If the listing cannot be read, ynh warns and launches without isolation (on Copilot it still drops the built-ins). A Codex server whose name has a `.` cannot be passed with `-c`, so ynh names it in the warning. A server the harness composes under the same name as one of yours is left on.

The warning is one line on stderr, prefixed `warning:`, and never fails the run. `ynh agent run` applies isolation on the Claude, Codex and OpenCode backends, the same way, and warns on Cursor (see [L6](vendor-parity.md#l6-mcp-isolation)).

**Tool names change on Claude Code.** Without isolation a harness's servers are named `plugin:<harness>:<server>` (`ynh run` and `ynh agent run` write a plugin manifest carrying the harness's name into the plugin directory, because Claude Code names a plugin without one after its directory); with it they are named `<server>`. A permission rule or hook matcher that names a tool by its server prefix must use the name for the mode the harness runs in. A harness's `tools.deny` is the exception: an isolated run also writes under the isolated name each entry in the plugin form that names one of the harness's servers or one ynh adds (`ynh-delegates`, `ynh-inbox`, `ynh-parent`) ([Tool deny](tool-deny.md)).

## Servers from Included Harnesses

An include whose directory holds a harness manifest (`.agents/harness/plugin.json`, or an Agent Plugins package) is a harness, not just a folder of artifacts. Its `mcp_servers` are carried into the composed harness along with its skills, agents, rules and commands. An include with no manifest behaves as it always has: artifacts only.

```json
{
  "includes": [
    { "git": "github.com/eyelock/assistants", "path": "harnesses/github" }
  ]
}
```

If `harnesses/github` declares a `github` server, a run of this harness carries it. `ynd preview` lists each such server with where it came from:

```
MCP servers from included harnesses:
  github (from eyelock/assistants//harnesses/github)
```

`ynh info` lists every server a run with no profile carries in the same form, marking the harness's own. With `--profile` or `--focus` it lists what a run with that selection carries instead, so a profile's `null` removal (see the rules below) shows only with a selection that applies that profile: `--profile`, or a `--focus` whose focus names it (plain or `ns:name`):

```
MCP Servers:
  docs: https://docs.example.com/mcp  (own)
  github: github-mcp-server  (from eyelock/assistants//harnesses/github)
```

It reads includes from disk and the cache only, never the network; an include that is not cached yet is named instead, and `ynh update` fills the cache. With `--format json` the same list is the harness's `mcp_servers` (see [reference](reference.md#envelope-and-harness-fields)).

`ynd compose <dir> --format text` shows the same list for a harness you are developing, and `ynd compose` (JSON) gives each server in `mcp_servers` a `source`: `root`, or the include chain that supplied it. When two includes define a server differently, both commands show the harness's own servers and say why the rest are missing (`mcp_servers_error` in compose's JSON).

The rules:

- **Transitive.** An included harness's own `includes` are followed, so what it composes comes with it. Dependencies are assembled before the harness that includes them, and the root last, so later sources keep overriding earlier ones. Relative sources in an included harness resolve against that harness's directory, and the allow-list (`allowed_remote_sources`) applies to every include in the chain.
- **The root wins.** A server the root declares replaces an included server of the same name entirely: nothing is merged field by field.
- **`null` removes.** Set a top-level server to `null` in the root's `mcp_servers` to drop one inherited from an include. A profile can do the same with `null` in its own `mcp_servers`, which removes the server only while that profile is active. Removing a name that no include declares is not an error.
- **Conflicts are errors.** Two includes that declare the same server name must declare it identically, once expanded, or the run stops with an error naming the server and both includes. Declare the server in the root to choose one, or set it to `null` and declare nothing.
- **Each server expands in its own include's context.** `${PLUGIN_ROOT}` and a leading `./` resolve against the include's directory, and `${VAR}` references resolve against the include's own `env_passthrough`. An unset variable fails the run, exactly as it does for the root.
- **The root's `env_passthrough` is not widened.** This is about `${VAR}` expansion in server definitions: an include's variables are visible to that include's servers only, and a variable only the root declares is not visible to an include's servers. It does not narrow the run's own environment, which passes the composed list of the root and every include (see [agent](agent.md)). The allow-list stays a containment boundary the root author controls.
- **`pick` brings the servers but not the includes.** An include that names `pick` contributes the picked artifacts and its own MCP servers, and its own `includes` are not followed. To pull in an include's dependencies, include it without `pick`.
- **Cycles resolve; one source at two versions does not.** See [Cycles, shared includes and versions](harnesses.md#cycles-shared-includes-and-versions): every harness in a cycle is included once, and the include that closes it is skipped and shown as a note. A harness reached by two routes contributes once. One git source reached at two different commits is an error naming both routes.
- **An included harness's own `null` removes from its own dependencies.** A `null` in the `mcp_servers` of an included harness, or of the profile selected for it, drops that server from the harnesses it includes, as the root's `null` does for everything. It removes the server only from what reaches the root through that harness: a harness reached by more than one route loses a server only when every route removes it, so a direct include by the root, or a route through a harness that keeps the server, wins. The order of the includes makes no difference (see [When routes disagree](harnesses.md#when-routes-disagree)). The root's `null` still removes a server whichever harness declared it.
- **Sensors of an included harness are carried, and its hooks only with consent.** Its sensors travel unless its include says `"sensors": false` (see [sensors](sensors.md#sensors-from-an-include)). An included harness's hooks run only when its include says `"hooks": true` (see [hooks](hooks.md#hooks-from-included-harnesses)).
- **Profiles and focuses of an included harness are carried only when selected.** `--profile github:ci` applies the included harness's `ci` profile to that harness alone, and its `mcp_servers` and `includes` change accordingly. See [Profiles and focuses of included harnesses](profiles.md#profiles-and-focuses-of-included-harnesses).

### Exporting

`ynd export` ships a plugin that does not contain an include's directory. An included server that points into it (a command or `cwd` starting with `./`, or a `${PLUGIN_ROOT}` reference in its command, args, env or cwd) cannot work there, so the export stops:

```
Error: included MCP server "db" from eyelock/assistants//harnesses/db uses a path inside the include and cannot be exported; declare it in the root harness
```

Declare that server in the root harness, or set it to `null` in the root. An included server with no such reference, such as `npx` or a remote `url`, exports normally, and its `${VAR}` references stay literal as for any exported server.

## The delegates' server

A parent with `delegates_to` entries whose transport is `a2a` gets one more MCP server than the harness declared: `ynh-delegates`, which is ynh itself (`ynh delegate-mcp`) and exposes the delegates as tools. `ynh run` writes it into the same config as the harness's own servers, on every vendor, so what applies to those applies to it: isolation keeps it, and on a one-shot Codex run it is approved with them. A harness that declares a server of that name is refused at run, with a fix to rename it. A parent with no A2A delegates, and a run from a baked image, gets none. An interactive session on Claude Code, Codex or Copilot CLI also gets `ynh-inbox`, through which it takes tasks delegated to its harness ([Delegating to a live session](delegate-sessions.md#delegating-to-a-live-session)); a harness that declares a server of that name is refused. A delegate's own session gets one more in the same way, `ynh-parent` (`ynh parent-mcp`), whose one tool, `ask_parent`, asks the parent a question ([Questions from a delegate](delegates-reference.md#questions-from-a-delegate)); a harness that declares a server of that name is refused too. The `ynh-delegates` tools, the allow rule each vendor needs for them, and what the server holds are in [Reaching a delegate over MCP](delegates-reference.md#the-ynh-delegates-mcp-server); `ask_parent`'s allow rule is in [Questions from a delegate](delegates-reference.md#questions-from-a-delegate) (Allowing the tool).

## MCP Servers of Delegates

This section is about a delegate with `transport: native`, which runs as a subagent of the parent's session. An `a2a` delegate (the default) is its own ynh session: it connects to its servers itself, and the parent's run assembles nothing for it (see [Delegate sessions](delegate-sessions.md)).

A delegate (`delegates_to`) is a harness, and the MCP servers it declares are its own. They are not the session's: the parent harness's run does not list them, and the delegate's subagent is the only one that connects to them. ynh resolves the delegate the way it resolves any harness. Its `includes` are followed (transitively, with `pick`, the cycle guard and the allow-list, against the delegate's own directory), and its servers are composed from its included harnesses' and its own under the rules of [Servers from Included Harnesses](#servers-from-included-harnesses). Each server expands in its own harness's context, so `${VAR}` references resolve against the delegate's `env_passthrough`, not the parent's. The skills of the delegate's includes are listed in its agent file with its own. A delegate's own delegates are followed and flattened (see [Cycles and shared delegates](harnesses.md#cycles-and-shared-delegates)); each is another agent that carries its own servers. When the `delegates_to` entry names a `profile` or a `focus` of the delegate, that profile (or the focus's) is applied first, so its `mcp_servers`, `null` removals and `includes` decide what the delegate carries (see [delegates_to](harnesses.md#profile-or-focus-of-a-delegate)).

```
$ ynd preview ./team-lead
...
MCP servers of delegates:
  probe: probe-srv (its own)
  probe: db (from eyelock/assistants//harnesses/db)
```

`ynd compose` shows the same servers under each delegate in `delegates_to`, apart from the session's `mcp_servers`: each with a `source` (`root` for the delegate's own, or the include chain), and in `--format text` as `MCP server <name>: <command>  (its own)` beneath the delegate. Compose reads the delegate from disk and the cache only; a delegate it cannot read is still listed, with `mcp_servers_error` saying why.

| Vendor | Delegate servers |
|--------|------------------|
| Claude Code | Carried. The generated agent has an `mcpServers` frontmatter field and a run hands the agent to Claude with `--agents`; see below. A headless (one-shot) parent below [level `all`](permission-levels.md) calls their tools only with an allow rule for each server, `mcp__<server>`, which ynh does not add: see [Allow rules for a native delegate's MCP servers](delegates-reference.md#allow-rules-for-a-native-delegate-s-mcp-servers). |
| Cursor, Copilot, OpenCode | Not carried. ynh warns once per delegate on stderr and writes the agent without them. |
| Codex | Not carried. ynh warns once per delegate on stderr and writes the delegate as a TOML custom agent without them; see below. |

The warning reads:

```
warning: delegate probe declares MCP servers (db, probe-srv) that Cursor subagents cannot carry; they are not available to it
```

No documented per-agent MCP field exists for the other vendors. Copilot's references document MCP only at the project and user level (`.github/mcp.json`, `~/.copilot/mcp-config.json`), so ynh does not guess at a custom-agent field it has not verified. For Codex, a run writes the delegate as a custom agent, `.codex/agents/<name>.toml`, in the form [Codex's subagent docs](https://learn.chatgpt.com/docs/agent-configuration/subagents) define: the three fields every custom agent file must set, `name`, `description` (the delegate's) and `developer_instructions` (the delegate's instructions, rules and skills, as the Markdown agent's body holds them for the other vendors). The same docs say a custom agent inherits the parent session's MCP servers, sandbox and approval policy, and its file cannot override them, so there is no field for the delegate's own servers: the warning stands, and the subagent has the session's servers instead. The run registers the agent with Codex, which reads only agents it has registered: see [Symlink Installation](vendors.md#symlink-installation-codex-cursor).

### How Claude Code gets them

Claude Code subagents accept an `mcpServers` frontmatter field: a list whose entries are a one-key map from the server name to its definition, in the same per-server shape as `.mcp.json`. The servers connect when the subagent starts and disconnect when it finishes. ynh writes the field into the agent file:

```markdown
---
name: "probe"
description: "Probe agent with a ping tool"
mcpServers: [{"probe-srv":{"command":"python3","args":["/opt/probe/server.py"]}}]
---
```

The tools appear to the subagent as `mcp__<server>__<tool>`.

**Claude ignores that field in a plugin's agents** ("For security reasons, plugin subagents don't support the `hooks`, `mcpServers`, or `permissionMode` frontmatter fields", code.claude.com/docs/en/sub-agents), and `ynh run` loads the assembled directory as a plugin with `--plugin-dir`. Checked against Claude Code 2.1.293: with the field alone, the subagent had no `probe_ping` tool. So for each delegate that declares servers, ynh writes `<run dir>/.ynh-delegate-agents.json` (mode 0600) and launches Claude with `--agents <that JSON>` (in `ynh run` and `ynh agent run`). An agent passed that way is a session-level definition, which Claude honours `mcpServers` for. In a run, ynh writes no agent file for such a delegate, so the model is offered it once, as `<name>`: a plugin copy would be offered as well, as `<harness>:<name>`, without the servers ([ynh #1022](https://github.com/eyelock/ynh/issues/1022)). A delegate with no servers is the plugin's agent file only. An export keeps the agent file and its `mcpServers` line. With that, the subagent called `mcp__probe-srv__probe_ping` and got its answer, and the main session's `init` event did not list the server.

### Secrets: `.env.ynh` and `ynh mcp-exec`

A server's `${VAR}` references are resolved from the delegate's own `env_passthrough`, as for any harness: an undeclared reference, or a declared variable that is not set, fails the run with the usual error naming the server and the field. But the `--agents` JSON is a command-line argument, and any local process can read a command line (`ps -axww`). Claude does not expand `${VAR}` inside `--agents` either (the server received the text `${PROBE_TOKEN}`). So ynh does not put the values there. Instead:

- For each delegate with servers that reference a variable, ynh writes `<run dir>/delegates/<delegate>/.env.ynh`, mode 0600 in a 0700 directory, regenerated on every run. It holds exactly the variables that delegate's servers reference, as `NAME="value"` lines. The value is a double-quoted string with Go escapes (`\n`, `\"`, `\\`, `\xNN`), so any value, including `=`, quotes, newlines and arbitrary bytes, stays on one line and reads back exactly. Blank lines and `#` comments are skipped. The launch file does not hold the run directory's path as it was when ynh assembled it: `ynh run` assembles in a staging folder that is renamed when the snapshot is sealed. It names the file as `{{ynh:run-dir}}/delegates/<delegate>/.env.ynh`, and each launch replaces the token with the run directory the CLI starts from ([ynh #1186](https://github.com/eyelock/ynh/issues/1186)). The token is resolved in exactly two places, the `--env-file` operand of the `ynh mcp-exec` args and the `--env-file` operand of a `headersHelper` that runs `ynh mcp-headers`, which are the two ynh writes. The same text in a delegate's description, prompt or in any other field of its servers is the delegate's own and reaches Claude unchanged.
- A **stdio** server that references a variable is passed to Claude as `ynh mcp-exec --env-file <abs path to .env.ynh> -- <command> <args...>`. The `args` and `env` keep `${VAR}` literal. `ynh mcp-exec` is an internal command (it is not in `ynh help`): it reads the file, expands `${VAR}` in the arguments and in its own environment values using only the file's variables (an unknown reference is an error naming it, on stderr, with a non-zero exit and nothing on stdout, which is the MCP channel), and then replaces itself with the command, so stdin and stdout are the server's. `ynh` is found through `PATH`, like every other tool of the family.
- A **remote** (`http`, `sse`) server whose `headers` reference a variable keeps its `url` and its other headers as they are, and gets a `headersHelper`: `ynh mcp-headers --env-file <path> -- 'Authorization: Bearer ${TOKEN}'`. Claude runs that command and reads a JSON object of headers from its stdout (checked against Claude Code 2.1.294: a `headersHelper` in a server passed with `--agents` is honoured, and its headers arrive alongside the static ones). The command line carries the template, never the value. A `${VAR}` in the `url` itself is an error that tells you to move the secret to a header.
- A server with no `${VAR}` reference is passed unchanged, with no launcher.
- `${PLUGIN_ROOT}`, `${PLUGIN_DATA}` and plugin-relative `./` paths are not secrets; ynh expands them as it always has. A `${VAR}` in a server's `cwd` is not expanded by anything.

Checked against Claude Code 2.1.294 with `PROBE_TOKEN=s3cret-xyz`: the subagent's tool returned `pong:s3cret-xyz`, and sampling `ps -axww -o args` through the whole run never showed the value in the `claude` process's arguments.

On Codex, ynh also writes a `.env.ynh` outside the run directory, at `<ynh home>/cache/mcp-env/<hash of the run directory's path>/.env.ynh` (the run directory is a sealed snapshot that must keep hashing to its name), mode 0600, holding the values of the `env` of each stdio server of the harness's `.mcp.json` as `YNH_MCP_n` entries, for the `ynh mcp-exec` launcher that wraps those servers (see [Codex](#codex-format)). It is regenerated on every launch. The values of remote servers' headers are not in it; they are set in the Codex process's environment.

`.env.ynh` matches common `.env.*` ignore patterns, which is the intent, but ynh only ever writes it under its own run directory or its own cache. It is never written by `ynd export`, `ynd preview` or `ynh image`. In `ynh agent run` the run directory is the loop's temporary config directory, which is removed when the run ends, and on Codex the matching `cache/mcp-env/<hash>/` folder is removed with it; a snapshot removed by pruning (a newer snapshot of the same harness replaces it) takes its `cache/mcp-env/<hash>/` folder with it too.

A run that is killed without the chance to clean up (`SIGKILL`, power loss) can leave its `.env.ynh` in `<ynh home>/cache/mcp-env/`. `Ctrl-C` and `SIGTERM` clean up. ynh has no sweep of that folder. Every launch writes the file again, and a running session reads it each time it starts a server, so the folder is safe to delete when no ynh session is running (`ynh ps` lists them), and unsafe while one is: its Codex servers would fail to start. Deleting it loses nothing, since the next launch writes it again. `ynh uninstall` does not remove the current snapshot or its `cache/mcp-env/<hash>/` folder, so those stay until you delete them or a newer snapshot of the same harness replaces them. The launcher reads the file, so the worker's environment (built from the composed `env_passthrough` list of the root harness and every include) does not need the delegate's variables. A baked image (`ynh image`) is assembled without secrets, so its delegates' servers are not carried on Claude; run the harness from source to get them.

The field stays in the agent file as well: it is what `ynd export` ships, and it works once the file is copied into `.claude/agents/`.

### Isolation

A delegate's servers are the delegate's own declaration, so isolation (`mcp_isolation`, `--isolated-mcp`) keeps them. `--strict-mcp-config` restricts the session's servers and the servers of subagent frontmatter, but not servers passed inline with `--agents`, which Claude treats as explicit caller input. Checked: an isolated run's `init` event listed no MCP servers, and the delegate's subagent still called `mcp__probe-srv__probe_ping` and got `pong`.

### Exporting delegates

`ynd export` writes delegate agents too, with the servers unexpanded: `${VAR}` is left literal for the consumer, as for any exported server. Claude Code does not honour `mcpServers` in a plugin's subagents, so in an installed plugin the field is there for whoever copies the agent into `.claude/agents/`. The export says so, with a warning in its result: `delegate probe declares MCP servers (probe-srv); Claude Code ignores mcpServers in plugin agents, so they will not load when this plugin is installed`. A delegate server that points into the delegate's own directory (a `./` command or `cwd`, or a `${PLUGIN_ROOT}` reference), or into one of its includes, cannot be exported, because the plugin carries the agent file and not the delegate's directory. The export stops with an error naming the delegate and the server. Other vendors get a warning in the export result, as above.

## Plugin Placeholders

The Agent Plugins specification reserves two placeholders for a stdio
server's `args`, `env` values and `cwd`: `${PLUGIN_ROOT}`, the package's own
directory, and `${PLUGIN_DATA}`, a writable directory the client keeps for
that plugin across updates. A `command` or `cwd` beginning with `./` is
relative to the package. ynh does what the specification asks of a client
whenever it assembles a run (`ynh run`, `ynd preview`, `ynh agent run`):

- both placeholders are replaced, in one pass, with the harness directory and
  `~/.ynh/plugin-data/<id>/`, which `ynh run` creates before launching;
- a `./` command or working directory is made absolute against the harness
  directory, since the vendor CLI that launches the server has no idea where
  the package is;
- for a harness [installed from an Agent Plugin](harnesses.md#installing-an-agent-plugin),
  `PLUGIN_ROOT` and `PLUGIN_DATA` are also supplied in each stdio server's
  `env`, last, so a configured entry cannot override them.

The two names are never credentials: `env_passthrough` neither admits nor
refuses them, and `ynd validate` does not report them as undeclared. A ynh
harness that uses them assembles and exports the same way.

## Scripts in an export

A stdio server whose `command` (or `cwd`) starts with `./` names a script the harness ships. A server runs in the user's project, not in the plugin, so `ynd export` does for it what it does for [hook scripts](hooks.md#hook-script-paths): copy each `./` command into the package at the same path, keeping its mode, and rewrite the `./` to the vendor's plugin-root placeholder.

| Vendor | `./scripts/x.sh` becomes |
|--------|--------------------------|
| Claude Code | `${CLAUDE_PLUGIN_ROOT}/scripts/x.sh` |
| Cursor | `${CURSOR_PLUGIN_ROOT}/scripts/x.sh` |
| Copilot | `${PLUGIN_ROOT}/scripts/x.sh` (CONFIRMED to expand in a command, Copilot CLI 1.0.105) |
| Codex | left as `./scripts/x.sh`, with a warning: its docs name no placeholder for an MCP server |
| Agent Plugins `mcp.json` | left as `./scripts/x.sh`, which is the form the specification defines |

A script that is not a file in the harness, or climbs out of it, is not copied and the export warns (`mcp script ./scripts/x.sh is not a file in the harness, so the plugin does not carry it`). Session assembly (`ynh run`) is unchanged: it already makes `./` absolute against the harness.

## The Portable Format

The [Agent Plugins](https://agent-plugins.org) specification defines a portable `mcp.json` (`$schema`, `mcpServers`, and a mandatory `type` per server) that Codex, Copilot, Cursor and others load directly. ynh's transport names are that specification's, so a harness declaration carries over without translation; the remaining differences (the `$schema` line, `${PLUGIN_ROOT}` and `${PLUGIN_DATA}` placeholders, one-token `command` values) are the export's job. `ynd validate` checks a directory holding a root `plugin.json` with the Agent Plugins schema against that specification.

## CLI Editing

MCP servers can be added, updated, and removed from the command line. The CLI distinguishes harness-level entries from profile-level overlays:

```bash
# Top-level harness MCP servers
ynh mcp add <harness> <name> --command <cmd> [--arg <v>...] [--env K=V...] [--cwd <dir>]
ynh mcp add <harness> <name> --url <url> [--header K=V...] [--type sse]
ynh mcp update <harness> <name> [flags] [--clear-args|--clear-env|--clear-headers]
ynh mcp remove <harness> <name>

# Profile-level MCP servers (override or extend the harness-level set when the profile is active)
ynh profile mcp add <harness> <profile> <name> [...flags] [--null]
ynh profile mcp update <harness> <profile> <name> [flags] [--clear-args|--clear-env|--clear-headers]
ynh profile mcp remove <harness> <profile> <name>
```

`--command` and `--url` are mutually exclusive; `mcp add` requires one of them, and so does `profile mcp add` unless it passes `--null` or names a server the harness declares. `--arg` builds the args array in declaration order; `--env K=V` and `--header K=V` are repeatable. `--type` sets the transport and is refused when it disagrees with the fields; `--cwd` sets the subprocess working directory, and `--cwd ""` on update clears it.

**`--null` is profile-only.** A profile MCP entry can be a JSON null to suppress an inherited server when the profile is active. A harness can also null a server inherited from an [included harness](#servers-from-included-harnesses), but that is written in the manifest by hand: passing `--null` to `ynh mcp add` is rejected.

`mcp update` requires at least one flag. `profile mcp add` and `profile mcp update` accept and refuse the same blocks as [`ynd validate`](profiles.md#validation), and a refused call leaves the manifest as it was. Both work with a [partial block](profiles.md#merge-semantics), one that sets neither `command` nor `url` for a server the harness declares; `add` with only `--env K=V`, say, writes one. The server the block resolves to must have `command` or `url`, not both, and a `type` that agrees, so `--url` over a server the harness declares with `command` is refused. The `--clear-*` flags zero out a collection (args, env, headers) without supplying replacement content — useful for "remove all args" without writing the empty list out manually.

See [reference.md](reference.md) for the complete flag matrix and [profiles.md](profiles.md#cli-editing) for the surrounding profile-editor surface.

## See Also

- [MCP Servers](tutorial/mcp-servers.md) — step-by-step walkthrough
- [Composing Tools Across Harnesses](tutorial/composing-tools.md): servers, profiles, focuses and hooks across includes
- [Hooks](hooks.md) — lifecycle hooks that bridge guides to sensors
- [Vendor Support](vendors.md) — vendor capabilities and differences

## Credentials — `${VAR}` and `env_passthrough`

An MCP server usually needs a token. Writing it literally in `plugin.json`
means committing it, so `env` values and `headers` support `${VAR}`
references resolved from the environment at assembly time:

```json
{
  "env_passthrough": ["GITHUB_TOKEN"],
  "mcp_servers": {
    "github": {
      "command": "gh-mcp",
      "env": { "TOKEN": "${GITHUB_TOKEN}" }
    }
  }
}
```

`env_passthrough` is the allowlist, and it governs three things deliberately:
which variables a `${VAR}` reference may resolve, which variables reach an
agent worker's process under [`ynh agent run`](agent.md), and, on Codex, which
variables reach a stdio MCP server under `ynh run` and `ynh agent run`
(see [Environment of a stdio server](#codex-format)). One declaration, one place to
review.

The same list is all a worker is given, so a server (or any tool) configured
through its own variable, such as `YNM_HOME`, silently falls back to its default
unless that variable is listed. Nothing reports the omission.

Two rules keep the mechanism from becoming a hole of its own:

- **A reference to a variable outside the allowlist is an error.** Otherwise any
  manifest — including one pulled in from another repository — could name any
  variable in your environment and copy it into a config file.
- **A reference to an allowed but unset variable is an error**, not an empty
  string. An empty credential fails somewhere far from its cause, and a control
  that silently degrades is the failure this exists to avoid.

Bare `$VAR` is not expanded. It collides with ordinary shell and path content,
and a credential mechanism should not depend on guessing intent.

### Profiles can narrow it

A profile replaces the list rather than extending it, so a restrictive posture
can actually restrict:

```json
"profiles": {
  "untrusted": { "env_passthrough": [] }
}
```

Under that profile the example above fails to assemble, which is the intended
outcome: the server cannot run without a credential the profile has withheld.

### Export never expands

`ynd export` leaves `${VAR}` references literal. Assembly for a local run
resolves them because the config is about to be used by this operator on this
machine; an export is a distributable artifact, and resolving there would bake
whoever ran the export's credentials into a bundle meant to be shared.

Because a local run resolves them, the vendor MCP file it writes holds the real
values. `ynh run`, `ynh agent run` and `ynd preview` write that file (for
example `.mcp.json` for Codex, `.claude/.mcp.json` for Claude) into the run
directory at mode 0600, in directories at 0700, tightening any that already
exist, the way the `.env.ynh` paragraph above does for delegates.
`ynd preview -o <dir>` does the same in the output directory, including over a
0644 copy an earlier preview left there, and sets `<dir>` itself to 0700. The
values are still in plain text, so do not point `-o` at a directory that is
committed, shared or published. Copilot's file stays in the run directory too:
it is passed to Copilot with `--additional-mcp-config` (see Delivery under
Copilot Format), and no copy is written into your project.

### What this is not

ynh **declares** the scope. The process boundary that makes the declaration
meaningful is the container's — see
[ynh does not own containment](harness-engineering.md).
