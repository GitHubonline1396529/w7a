package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"w7a/internal/skills"
)

type readSkillTool struct {
	rt *Runtime
}

type readSkillArgs struct {
	Name string `json:"name"`
}

func NewReadSkillTool(rt *Runtime) Tool {
	return &readSkillTool{rt: rt}
}

func (t *readSkillTool) Spec() Spec {
	return Spec{
		Name:        "read_skill",
		Description: "Load the full instructions of an available skill by name. Use when a task matches a skill description.",
		Params: []Param{
			{Name: "name", Type: "string", Description: "Skill name exactly as listed in <available_skills>.", Required: true},
		},
	}
}

func (t *readSkillTool) Run(_ context.Context, raw json.RawMessage) Result {
	var args readSkillArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult(fmt.Errorf("invalid arguments: %w", err))
	}
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return errorResult(fmt.Errorf("name is required"))
	}
	store := t.rt.Skills
	if store == nil {
		return errorResult(fmt.Errorf("skills are not loaded"))
	}
	skill, mode, ok := store.Lookup(name)
	if !ok {
		var names []string
		for _, item := range store.Skills {
			if store.ModeOf(item) == skills.ModeOff {
				continue
			}
			names = append(names, item.Name)
		}
		return errorResult(fmt.Errorf("unknown skill %q; available skills: %s", name, strings.Join(names, ", ")))
	}
	if mode == skills.ModeOff {
		return errorResult(fmt.Errorf("skill %q is disabled by configuration", skill.Name))
	}
	if mode == skills.ModeAlways {
		return Result{Content: fmt.Sprintf("skill %q is always inlined in the system prompt; no need to reload it", skill.Name)}
	}
	if t.rt.IsSkillLoaded != nil && t.rt.IsSkillLoaded(skill.Name) {
		return Result{Content: fmt.Sprintf("skill %q was already loaded earlier in this conversation; refer to its <skill_content> block. Call read_skill again only if it is no longer visible.", skill.Name)}
	}

	content := skill.Content
	if t.rt.MaxSkillChars > 0 {
		content = skills.TruncateRunes(content, t.rt.MaxSkillChars)
	}
	files := store.ListFiles(skill, t.rt.MaxSkillFiles)

	var b strings.Builder
	fmt.Fprintf(&b, "<skill_content name=%q>\n", skill.Name)
	b.WriteString(content)
	b.WriteString("\n\nBase directory: ")
	b.WriteString(skill.Dir)
	b.WriteString("\n")
	if len(files) > 0 {
		b.WriteString("<skill_files>\n")
		for _, file := range files {
			b.WriteString(file)
			b.WriteByte('\n')
		}
		b.WriteString("</skill_files>\n")
	}
	b.WriteString("</skill_content>")
	return Result{Content: b.String(), Metadata: map[string]any{"name": skill.Name, "directory": skill.Dir}}
}
