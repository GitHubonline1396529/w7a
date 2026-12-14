package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"w7a/internal/config"
	"w7a/internal/skills"
)

type fakePrompter struct {
	decisions []Decision
	requests  []ConfirmRequest
}

func (f *fakePrompter) Confirm(_ context.Context, req ConfirmRequest) (Decision, error) {
	f.requests = append(f.requests, req)
	if len(f.decisions) == 0 {
		return AllowOnce, nil
	}
	decision := f.decisions[0]
	f.decisions = f.decisions[1:]
	return decision, nil
}

func testRuntime(t *testing.T, workspace string, prompter Prompter) (*Runtime, *Registry) {
	t.Helper()
	cfg := config.Default()
	cfg.Tools.Workspace = workspace
	cfg.Tools.ConfirmOutsideWorkspace = true
	cfg.Tools.RequireReadBeforeWrite = true
	rt, err := NewRuntime(cfg, workspace, prompter, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rt, RegisterAll(rt)
}

func runTool(t *testing.T, registry *Registry, name, args string) Result {
	t.Helper()
	tool, ok := registry.Get(name)
	if !ok {
		t.Fatalf("tool %q not found", name)
	}
	return tool.Run(context.Background(), json.RawMessage(args))
}

func TestWriteReadEditAndBackup(t *testing.T) {
	workspace := t.TempDir()
	_, registry := testRuntime(t, workspace, &fakePrompter{})

	result := runTool(t, registry, "write_file", `{"path":"notes.txt","content":"hello\n","mode":"create"}`)
	if result.IsError {
		t.Fatalf("write_file: %s", result.Content)
	}
	if _, err := os.Stat(filepath.Join(workspace, "notes.txt")); err != nil {
		t.Fatal(err)
	}

	result = runTool(t, registry, "read_file", `{"path":"notes.txt"}`)
	if result.IsError || !strings.Contains(result.Content, "1|hello") {
		t.Fatalf("read_file: %s", result.Content)
	}

	result = runTool(t, registry, "write_file", `{"path":"notes.txt","content":"second\n","mode":"overwrite"}`)
	if result.IsError {
		t.Fatalf("overwrite after read should work: %s", result.Content)
	}

	result = runTool(t, registry, "edit_file", `{"path":"notes.txt","old_string":"second","new_string":"third"}`)
	if result.IsError || !strings.Contains(result.Content, "replacements: 1") {
		t.Fatalf("edit_file: %s", result.Content)
	}
	data, err := os.ReadFile(filepath.Join(workspace, "notes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "third\n" {
		t.Fatalf("file = %q", data)
	}

	backups, err := os.ReadDir(filepath.Join(workspace, ".w7a", "backups"))
	if err != nil || len(backups) == 0 {
		t.Fatalf("expected backups, got %v, %v", backups, err)
	}
}

func TestOverwriteRequiresPriorRead(t *testing.T) {
	workspace := t.TempDir()
	_, registry := testRuntime(t, workspace, &fakePrompter{})
	if result := runTool(t, registry, "write_file", `{"path":"x.txt","content":"one","mode":"create"}`); result.IsError {
		t.Fatal(result.Content)
	}
	result := runTool(t, registry, "write_file", `{"path":"x.txt","content":"two","mode":"overwrite"}`)
	if !result.IsError || !strings.Contains(result.Content, "read the file") {
		t.Fatalf("expected read-before-write error: %s", result.Content)
	}
}

func TestEditRequiresUniqueMatch(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, "x.txt")
	if err := os.WriteFile(path, []byte("x x"), 0644); err != nil {
		t.Fatal(err)
	}
	_, registry := testRuntime(t, workspace, &fakePrompter{})
	result := runTool(t, registry, "edit_file", `{"path":"x.txt","old_string":"x","new_string":"y"}`)
	if !result.IsError || !strings.Contains(result.Content, "matched 2 times") {
		t.Fatalf("expected uniqueness error: %s", result.Content)
	}
}

func TestOutsideWorkspaceRequiresConfirmation(t *testing.T) {
	workspace := t.TempDir()
	outside := t.TempDir()
	prompter := &fakePrompter{decisions: []Decision{Deny}}
	rt, registry := testRuntime(t, workspace, prompter)
	target := filepath.Join(outside, "outside.txt")
	result := runTool(t, registry, "write_file", `{"path":`+quoteJSON(target)+`,"content":"x","mode":"create"}`)
	if !result.IsError || !strings.Contains(result.Content, "permission denied") {
		t.Fatalf("expected denial: %s", result.Content)
	}
	if len(prompter.requests) != 1 || !strings.Contains(prompter.requests[0].Path, "outside.txt") {
		t.Fatalf("requests = %#v", prompter.requests)
	}

	prompter.decisions = []Decision{AllowOnce}
	result = runTool(t, registry, "write_file", `{"path":`+quoteJSON(target)+`,"content":"x","mode":"create"}`)
	if result.IsError {
		t.Fatalf("allowed write failed: %s", result.Content)
	}
	_ = rt
}

func TestGlobGrepAndListDir(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "a.txt"), []byte("hello world\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "b.txt"), []byte("HELLO\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, registry := testRuntime(t, workspace, &fakePrompter{})

	result := runTool(t, registry, "glob", `{"pattern":"**/*.txt"}`)
	if result.IsError || !strings.Contains(result.Content, "a.txt") || !strings.Contains(result.Content, "b.txt") {
		t.Fatalf("glob: %s", result.Content)
	}
	result = runTool(t, registry, "grep", `{"pattern":"hello","include":"*.txt"}`)
	if result.IsError || !strings.Contains(result.Content, "matches: 2") {
		t.Fatalf("grep: %s", result.Content)
	}
	result = runTool(t, registry, "list_dir", `{"path":"."}`)
	if result.IsError || !strings.Contains(result.Content, "f a.txt") {
		t.Fatalf("list_dir: %s", result.Content)
	}
}

func TestReadFileOffsetAndLimit(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, "lines.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0644); err != nil {
		t.Fatal(err)
	}
	_, registry := testRuntime(t, workspace, &fakePrompter{})
	result := runTool(t, registry, "read_file", `{"path":"lines.txt","offset":2,"limit":1}`)
	if result.IsError || !strings.Contains(result.Content, "2|two") || strings.Contains(result.Content, "1|one") {
		t.Fatalf("read_file: %s", result.Content)
	}
}

func TestHighRiskCommandRequiresConfirmation(t *testing.T) {
	workspace := t.TempDir()
	prompter := &fakePrompter{decisions: []Decision{Deny}}
	_, registry := testRuntime(t, workspace, prompter)
	result := runTool(t, registry, "run_command", `{"command":"Remove-Item -LiteralPath 'missing.txt'"}`)
	if !result.IsError || !strings.Contains(result.Content, "permission denied") {
		t.Fatalf("expected denial: %s", result.Content)
	}
	if len(prompter.requests) != 1 || !strings.Contains(prompter.requests[0].Reason, "remove-item") {
		t.Fatalf("requests = %#v", prompter.requests)
	}
	if prompter.requests[0].AlwaysLabel != "remove-item" {
		t.Fatalf("AlwaysLabel = %q", prompter.requests[0].AlwaysLabel)
	}
}

func TestRunCommandPowerShell(t *testing.T) {
	workspace := t.TempDir()
	_, registry := testRuntime(t, workspace, &fakePrompter{})
	result := runTool(t, registry, "run_command", `{"command":"Write-Output hello","timeout_seconds":15}`)
	if result.IsError || !strings.Contains(result.Content, "hello") {
		t.Fatalf("run_command: %s", result.Content)
	}
}

func TestReadSkillLoadsContentAndAvoidsRepeats(t *testing.T) {
	workspace := t.TempDir()
	skillDir := filepath.Join(workspace, "skills", "demo")
	if err := os.MkdirAll(filepath.Join(skillDir, "references"), 0755); err != nil {
		t.Fatal(err)
	}
	store := &skills.Store{
		Skills: []skills.Skill{{
			Name: "demo", Description: "demo skill", Dir: skillDir, Path: filepath.Join(skillDir, "SKILL.md"), Content: "demo body",
		}},
		ByName: map[string]skills.Skill{},
	}
	store.ByName["demo"] = store.Skills[0]
	cfg := config.Default()
	cfg.Tools.Workspace = workspace
	rt, err := NewRuntime(cfg, workspace, &fakePrompter{}, store)
	if err != nil {
		t.Fatal(err)
	}
	rt.MaxSkillChars = 1000
	rt.MaxSkillFiles = 10
	registry := RegisterAll(rt)
	result := runTool(t, registry, "read_skill", `{"name":"demo"}`)
	if result.IsError || !strings.Contains(result.Content, "demo body") {
		t.Fatalf("read_skill: %s", result.Content)
	}
	rt.IsSkillLoaded = func(string) bool { return true }
	result = runTool(t, registry, "read_skill", `{"name":"demo"}`)
	if result.IsError || !strings.Contains(result.Content, "already loaded") {
		t.Fatalf("read_skill repeat: %s", result.Content)
	}
}

func quoteJSON(value string) string {
	data, _ := json.Marshal(value)
	return string(data)
}
