# Skill Authoring Reference

## Required reading

Before creating or modifying any skill, read the Agent Skills specification:

**https://agentskills.io/**

This is the canonical spec for how AI coding agent skills are structured. It covers:

- SKILL.md format and frontmatter requirements
- Directory layout conventions (references/, scripts/)
- How agents discover and invoke skills
- Progressive disclosure patterns
- Interaction models (interactive vs automated)

## ynh-specific notes

ynh distributes skills as harness artifacts. The assembler copies skill directories into the vendor's config dir at run time (e.g. `.claude/skills/`, `.codex/skills/`). This means:

- Skills must be self-contained within their directory
- References should be co-located in `references/` (not absolute paths)
- Scripts should be co-located in `scripts/` and be executable
- The SKILL.md is the entry point - agents read it first, then follow references as needed

## Trigger evals

A skill's description decides whether it loads, so `ynh-guide` and `ynh-dev` keep trigger evals in
`evals/eval_queries.json`: requests that must load the skill, and near misses that must not. When
you change either description, or add a skill beside them, run both suites. The runner is in
[eyelock/assistants](https://github.com/eyelock/assistants/blob/develop/docs/testing/run-evals.md),
and each query is a model call on your own login. From an assistants checkout beside this one:

```bash
node scripts/skill-evals.mjs ../ynh/.agents/skills/ynh-guide --triggers                  # beside the contributor skills
node scripts/skill-evals.mjs ../ynh/.agents/skills/ynh-guide --triggers --plugin ../ynh  # as a user has it
node scripts/skill-evals.mjs ../ynh/.agents/skills/ynh-dev --triggers
```

Fix the description, not the query, unless the query expects the wrong skill.
