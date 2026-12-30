package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"w7a/internal/config"
)

func TestRunCommandKeepsOutputTail(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns a shell")
	}
	workspace := t.TempDir()
	cfg := config.Default()
	cfg.Tools.Workspace = workspace
	cfg.Command.Shell = "cmd"
	cfg.Command.UseEncodedCommand = false
	cfg.Command.TimeoutSeconds = 20
	cfg.Command.MaxOutputBytes = 4096
	rt, err := NewRuntime(cfg, workspace, &fakePrompter{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry := RegisterAll(rt)

	tool, _ := registry.Get("run_command")
	result := tool.Run(context.Background(), json.RawMessage(
		`{"command":"for /L %i in (1,1,5000) do @echo line-%i","timeout_seconds":20}`))
	if result.IsError {
		t.Skipf("cmd.exe unavailable: %s", result.Content)
	}
	if !strings.Contains(result.Content, "line-1\r\n") && !strings.Contains(result.Content, "line-1\n") {
		t.Fatalf("head missing:\n%s", result.Content)
	}
	if !strings.Contains(result.Content, "line-5000") {
		t.Fatalf("tail missing:\n%s", result.Content)
	}
	if !strings.Contains(result.Content, "bytes omitted") {
		t.Fatalf("missing omission marker:\n%s", result.Content)
	}
	if !result.Truncated {
		t.Fatal("expected Truncated=true")
	}
}

func TestRunCommandFastPathUsesCmd(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns a shell")
	}
	workspace := t.TempDir()
	cfg := config.Default()
	cfg.Tools.Workspace = workspace
	cfg.Command.FastPath = true
	cfg.Command.TimeoutSeconds = 20
	rt, err := NewRuntime(cfg, workspace, &fakePrompter{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry := RegisterAll(rt)
	tool, _ := registry.Get("run_command")
	result := tool.Run(context.Background(), json.RawMessage(`{"command":"go version","timeout_seconds":20}`))
	if result.IsError {
		t.Skipf("go not available: %s", result.Content)
	}
	if !strings.Contains(result.Content, "shell: cmd (fast path)") {
		t.Fatalf("fast path not used:\n%s", result.Content)
	}
	if !strings.Contains(result.Content, "go version go1.20") {
		t.Fatalf("unexpected output:\n%s", result.Content)
	}
}

func TestRunCommandTimeoutKillsProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("spawns a shell")
	}
	workspace := t.TempDir()
	cfg := config.Default()
	cfg.Tools.Workspace = workspace
	cfg.Command.Shell = "cmd"
	cfg.Command.UseEncodedCommand = false
	cfg.Command.TimeoutSeconds = 1
	rt, err := NewRuntime(cfg, workspace, &fakePrompter{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry := RegisterAll(rt)
	tool, _ := registry.Get("run_command")
	result := tool.Run(context.Background(), json.RawMessage(
		`{"command":"ping -n 10 127.0.0.1 >nul","timeout_seconds":1}`))
	if !result.IsError {
		t.Fatalf("expected timeout error: %s", result.Content)
	}
	if !strings.Contains(result.Content, "timed out") {
		t.Fatalf("missing timeout message: %s", result.Content)
	}
}
