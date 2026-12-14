---
name: skill-authoring
description: How to create or update a skill, including frontmatter, always flag, and references.
---

# Authoring skills

A skill is a directory containing `SKILL.md`:

```text
skills/my-skill/
  SKILL.md
  references/
  scripts/
```

`SKILL.md` starts with frontmatter:

```yaml
---
name: my-skill
description: What this skill does and when to use it.
always: false
---
```

- `name` must be a stable single-segment name.
- `description` should say what the skill does and when to use it; keep it under 300 characters.
- `always: true` inlines the full body into the system prompt every turn. Use it only for short, critical rules (for example, platform compatibility). Keep the body under 2500 characters.
- Put detailed material in `references/` and tell the model when to read it. Do not bulk-load references.
- Do not put secrets, credentials, or machine-specific absolute paths in a skill.
- After adding or changing skills, run `agent skills reload` and check `agent skills`.
