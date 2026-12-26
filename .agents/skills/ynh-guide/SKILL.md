---
name: ynh-guide
description: Helps people use ynh and ynd, the harness manager for AI coding assistants. Answers how ynh works, and walks through adopting an existing .claude folder or CLAUDE.md, creating, composing and sharing a harness, choosing sensors for ynh check, inspecting a project, compressing prompts, reviewing a harness or one SKILL.md or agent file, and fixing a harness that will not install, load or run. Use when someone mentions ynh, ynd, a harness, profiles, focuses, delegates or sensors. Not for changing ynh's own source code, such as adding a ynd command or a vendor adapter.
---

# Use ynh

ynh assembles skills, agents, rules and commands from any source into a
vendor-native layout for Claude Code, OpenAI Codex, Cursor, GitHub Copilot CLI or
OpenCode, and launches that vendor. `ynh` manages and runs harnesses. `ynd` is
for people who write them.

## Pick the job

Open the one reference that fits, and follow it. If the reader typed a word after
the skill's name (`adopt`, `create`, `fix`), it names a row here.

| They want to | Read |
|---|---|
| **adopt**: bring an existing `.claude/` folder, `.cursorrules` or grown `CLAUDE.md` under ynh without losing it. Most people start here, not from nothing | `references/adopt.md` |
| **create**: build a harness from scratch: name, vendor, artifacts, install | `references/create-harness.md` |
| **inspect**: read a codebase's signals to propose the skills, agents, profiles and sensors it needs | `references/inspect.md` |
| **compose**: reuse artifacts across projects: includes, profiles, focuses, delegates, fork | `references/compose.md` |
| **sensors**: decide what a project should observe, and make `ynh check` a gate worth trusting | `references/sensors.md` |
| **team**: grow a personal harness into a team one with delegation | `references/team-setup.md` |
| **fix**: something is broken and it is not obvious why | `references/troubleshoot.md` |
| **new skill**: add one skill to a harness, and prove it reaches the vendor | `references/new-skill.md` |
| **compress**: shorten instruction files without losing meaning | `references/compress.md` |
| **review a harness** before it is installed, published or tagged | `references/review-harness.md` |
| **review one skill or agent** for specificity, frontmatter and references | `references/review-artifact.md` |
| ask how something in ynh works | `references/answering.md` |

Both reviews are self-contained. If your client can run a subagent, give it the
file as its instructions so the review does not fill this session.

The house style for skills, agents, rules and commands is in
`references/artifact-authoring.md`. Read it before you draft one.

## Answer from what you can check

This skill does not ship ynh's documentation or source, and the ynh repository is
usually not in a user's project. So do not answer from a document you have not
opened. The installed CLI describes itself and is always available:

```bash
ynh help                        # every command
ynh vendors                     # vendors, and which are on PATH
ynh info <name>                 # a harness's resolved config
ynh doctor                      # diagnose the setup and report what is wrong
ynd validate <dir>              # is this harness valid, and why not
ynd preview <dir> -v <vendor>   # exactly what a vendor will receive
```

`ynh <command> --help` describes that command and runs nothing, so it is safe
to probe with. `ynh help` and `ynd help` give the command lists.

One exception: `ynh run` forwards unrecognised flags to the vendor CLI, so
`ynh run <name> -- --help` sends `--help` onward rather than describing
`ynh run`. The `--` is what makes the difference.

Prose docs are published at **https://eyelock.github.io/ynh**. Point people there
rather than paraphrasing a page you cannot read.

## Key concepts

- A **harness** is a directory with `.agents/harness/plugin.json` plus `skills/`,
  `agents/`, `rules/` and `commands/`, all at its root or all under `.agents/`.
  (`.harness.json` is the legacy form. Only `ynd migrate` converts it; every other
  command, `ynd validate` included, refuses it and names that fix.)
- `ynh install` copies a harness from Git into `~/.ynh/harnesses/`. A harness
  installed from a local folder stays where it is, and ynh points at it.
- `ynh run <name>` launches the vendor CLI with the assembled config.
- Harnesses compose via `includes` (pull artifacts from other repos) and
  `delegates_to` (hand work to another harness).
- **Profiles** layer config variants; **focuses** pair a starting prompt with a
  profile. `ynh profile ls <name>` and `ynh focus ls <name>` list them.
- Switch vendors at any time: `-v claude`, `-v codex`, `-v cursor`, `-v copilot`,
  `-v opencode`.
