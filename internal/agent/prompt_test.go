package agent

import (
	"strings"
	"testing"

	"w7a/internal/config"
	"w7a/internal/skills"
	"w7a/internal/tools"
)

func TestSystemPromptInjectsCatalogAndAlwaysSkillsOnly(t *testing.T) {
	store := &skills.Store{
		Skills: []skills.Skill{
			{Name: "always-skill", Description: "critical rules", Content: "ALWAYS BODY", Always: true},
			{Name: "lazy-skill", Description: "load on demand", Content: "LAZY BODY", Always: false},
		},
	}
	specs := []tools.Spec{{
		Name:        "read_file",
		Description: "read a file",
		Params:      []tools.Param{{Name: "path", Type: "string", Required: true}},
	}}
	cfg := config.Default()
	prompt := BuildSystemPrompt(cfg, specs, store, `C:\work`, "5.1", 5)
	for _, want := range []string{
		"<tool_call>", "read_file", "read a file",
		"<available_skills>", "<name>lazy-skill</name>", "load on demand",
		"ALWAYS BODY", "PowerShell 5.1 detected", "newer syntax",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "LAZY BODY") {
		t.Fatalf("lazy skill body must not be injected:\n%s", prompt)
	}
	if strings.Contains(prompt, "doc read") || strings.Contains(prompt, "web read") {
		t.Fatalf("legacy commands leaked into prompt:\n%s", prompt)
	}
	if !strings.Contains(prompt, "## Output Format") || !strings.Contains(prompt, "Output plain text") {
		t.Fatalf("plain output instruction missing:\n%s", prompt)
	}
}

func TestMarkdownOutputModeDoesNotAddPlainInstruction(t *testing.T) {
	cfg := config.Default()
	cfg.Output.Mode = "markdown"
	prompt := BuildSystemPrompt(cfg, nil, nil, `C:\work`, "", 0)
	if strings.Contains(prompt, "## Output Format") {
		t.Fatalf("markdown mode should not add plain instruction:\n%s", prompt)
	}
}
