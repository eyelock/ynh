# ynh

The instructions for working on this repository are in `AGENTS.md` at its root. Read that file first.

- Rules that bind every change: `.agents/rules/`
- Contributor skills, agents and commands: `.agents/skills/`, `.agents/agents/`, `.agents/commands/`

Claude Code does not load those folders by itself. To get them as skills and commands, run this
repository's harness: `ynh install . --trust`, then `ynh-dev`.
