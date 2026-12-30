package agent

import (
	"strings"
	"testing"
	"time"

	"w7a/internal/config"
	"w7a/internal/platform"
	"w7a/internal/skills"
	"w7a/internal/tools"
)

func testPromptEnv(workspace, powerShellVersion string, powerShellMajor int) PromptEnv {
	return PromptEnv{
		Workspace:         workspace,
		Host:              platform.OSInfo{Family: "win10", Major: 10, Minor: 0, Build: 19045, Arch: "amd64"},
		Target:            "win10",
		PowerShellVersion: powerShellVersion,
		PowerShellMajor:   powerShellMajor,
		Now:               time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
	}
}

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
	prompt := BuildSystemPrompt(cfg, specs, store, testPromptEnv(`C:\work`, "5.1", 5))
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
	prompt := BuildSystemPrompt(cfg, nil, nil, testPromptEnv(`C:\work`, "", 0))
	if strings.Contains(prompt, "## Output Format") {
		t.Fatalf("markdown mode should not add plain instruction:\n%s", prompt)
	}
}

func TestPromptSeparatesRuntimeHostFromCompatibilityTarget(t *testing.T) {
	env := testPromptEnv(`C:\work`, "5.1", 5)
	env.Target = "win7"
	prompt := BuildSystemPrompt(config.Default(), nil, nil, env)
	for _, want := range []string{
		"Runtime host: Windows 10 amd64 (10.0.19045)",
		"Compatibility target: Windows 7 SP1",
		"Tools run on the runtime host, not on the compatibility target",
		"## Compatibility Target",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "target machine is Windows 7") {
		t.Fatalf("prompt still hardcodes an unconditional Win7 target:\n%s", prompt)
	}
}

func TestModernTargetOmitsWin7Section(t *testing.T) {
	prompt := BuildSystemPrompt(config.Default(), nil, nil, testPromptEnv(`C:\work`, "5.1", 5))
	if strings.Contains(prompt, "## Compatibility Target") {
		t.Fatalf("modern target should not add the Win7 section:\n%s", prompt)
	}
	if !strings.Contains(prompt, "Compatibility target: Windows 10") {
		t.Fatalf("modern target missing from runtime section:\n%s", prompt)
	}
}
