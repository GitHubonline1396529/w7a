# Skills

Skills are instruction bundles stored under `skills\`.

```text
skills\
  my-skill\
    SKILL.md
    references\
    scripts\
```

`SKILL.md` starts with frontmatter:

```yaml
---
name: my-skill
description: What this skill does and when to use it.
always: false
---
```

## Discovery and loading

- The system prompt contains a compact catalog with only `name` and `description`.
- The model calls `read_skill` when a task matches a skill.
- The full `SKILL.md` is returned as a tool result, not re-injected into the system prompt.
- If the tool result is still in history, `read_skill` returns a short note instead of loading it again.
- After memory trimming removes the old result, the model can load the skill again.

## `always: true`

`always: true` inlines the skill body into the system prompt on every request.
Use it only for short, critical rules. Keep it below `skills.always_max_chars`.

The bundled always-on skills are:

- `w7a-tool-call`: exact text tool-call protocol and forbidden formats.
- `win7-compat`: Windows 7 platform, encoding, path, and permission rules.
- `powershell-2`: Windows PowerShell 2.0 syntax and compatibility.

## On-demand skills

- `file-tools`: how to use the file tools safely.
- `windows-admin`: high-risk Windows operations.
- `skill-authoring`: how to create or update a skill.

## Commands

```bat
w7a skills
w7a skills show win7-compat
w7a skills reload
```

In chat:

```text
/skills
/skills reload
/skill <name>
```
