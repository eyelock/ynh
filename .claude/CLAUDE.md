# ynh

@../AGENTS.md
@../.agents/rules/branching.md
@../.agents/rules/destructive-operations.md
@../.agents/rules/go-standards.md
@../.agents/rules/pre-remote.md

The lines above load `AGENTS.md` and the rules that bind every change. Claude Code does not load the
skills, agents and commands in `.agents/` by itself. To get them, run this repository's harness:
`ynh install . --trust`, then `ynh-dev`.
