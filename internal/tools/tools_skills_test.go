package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"w7a/internal/config"
	"w7a/internal/skills"
)

func TestTrustedSkillReadDoesNotPrompt(t *testing.T) {
	workspace := t.TempDir()
	skillRoot := t.TempDir()
	skillDir := filepath.Join(skillRoot, "demo")
	refDir := filepath.Join(skillDir, "references")
	if err := os.MkdirAll(refDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refDir, "guide.md"), []byte("guide body"), 0644); err != nil {
		t.Fatal(err)
	}
	store := &skills.Store{
		Skills: []skills.Skill{{
			Name: "demo", Description: "demo", Dir: skillDir, Path: filepath.Join(skillDir, "SKILL.md"), Content: "demo body",
		}},
		ByName: map[string]skills.Skill{},
	}
	store.ByName["demo"] = store.Skills[0]

	prompter := &fakePrompter{decisions: []Decision{Deny}}
	cfg := config.Default()
	cfg.Tools.Workspace = workspace
	cfg.Skills.Dir = skillRoot
	cfg.Skills.TrustedRead = true
	rt, err := NewRuntime(cfg, workspace, prompter, store)
	if err != nil {
		t.Fatal(err)
	}
	registry := RegisterAll(rt)
	result := runTool(t, registry, "read_file", `{"path":`+quoteJSON(filepath.Join(refDir, "guide.md"))+`}`)
	if result.IsError || !strings.Contains(result.Content, "guide body") {
		t.Fatalf("trusted read failed: %s", result.Content)
	}
	if len(prompter.requests) != 0 {
		t.Fatalf("trusted skill read should not prompt: %#v", prompter.requests)
	}
}

func TestReadAlwaysSkillReturnsNote(t *testing.T) {
	workspace := t.TempDir()
	store := &skills.Store{
		Skills: []skills.Skill{{
			Name: "always", Description: "always", Content: "body", Always: true,
		}},
		ByName: map[string]skills.Skill{},
	}
	store.ByName["always"] = store.Skills[0]
	cfg := config.Default()
	cfg.Tools.Workspace = workspace
	rt, err := NewRuntime(cfg, workspace, &fakePrompter{}, store)
	if err != nil {
		t.Fatal(err)
	}
	registry := RegisterAll(rt)
	result := runTool(t, registry, "read_skill", `{"name":"always"}`)
	if result.IsError || !strings.Contains(result.Content, "always inlined") {
		t.Fatalf("read_skill: %s", result.Content)
	}
}
