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
targets: win7
---
```

## Discovery and loading

- The system prompt contains a compact catalog with only `name` and `description`.
- The model calls `read_skill` when a task matches a skill.
- The full `SKILL.md` is returned as a tool result, not re-injected into the system prompt.
- If the tool result is still in history, `read_skill` returns a short note instead of loading it again.
- After memory trimming removes the old result, the model can load the skill again.

## Modes

Each skill resolves to one of three modes:

| Mode | In the catalog | Body in system prompt | `read_skill` |
| :--- | :--- | :--- | :--- |
| `always` | yes, marked `<always>` | yes | refuses and points at the inline copy |
| `catalog` | yes | no | loads the body |
| `off` | no | no | reports that it is disabled |

The mode comes from, in order:

1. `skills.overrides` in `config/w7a.json`;
2. the skill's own `always` frontmatter;
3. the default, `catalog`.

```json
"skills": {
  "overrides": {
    "win7-compat": "always",
    "powershell-2": "catalog",
    "legacy-notes": "off"
  }
}
```

Skills not listed keep their own default, so adding a skill never requires a
config entry.

## `always: true`

`always: true` inlines the skill body into the system prompt on every request.
Use it only for short, critical rules. Keep it below `skills.always_max_chars`.

## `targets`

`targets` restricts an `always` skill to a compatibility target:

```yaml
---
name: win7-compat
always: true
targets: win7
---
```

- Accepted values: `win7`, `win8`, `win10`, `win11`.
- `targets` accepts a comma list or a YAML-style list: `win7,win8` or `[win7, win8]`.
- Omit `targets` for rules that apply everywhere, such as `w7a-tool-call`.
- `targets` only affects `always` skills. When the target does not match, the
  skill falls back to `catalog`: it stays visible and can still be read, it is
  just not inlined.
- The target is `prompt.target_os` in `config/w7a.json`. `auto` (the code
  default) follows the runtime host; the example config ships `win7`.

The bundled always-on skills are:

- `w7a-tool-call`: exact text tool-call protocol and forbidden formats (no `targets`).
- `win7-compat`: Windows 7 platform, encoding, path, and permission rules (`targets: win7`).
- `powershell-2`: Windows PowerShell 2.0 syntax and compatibility (`targets: win7`).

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

`w7a skills` prints the resolved mode and target for each skill.
