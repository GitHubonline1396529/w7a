package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAppliesDefaultsAndUserConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	err := os.WriteFile(path, []byte(`{
		"base_url": "http://llm.internal/v1/chat/completions",
		"model": "corp-model",
		"command": {
			"enabled": true,
			"shell": "cmd",
			"confirm_prefixes": ["del", "reg"]
		},
		"memory": {
			"max_turns": 4
		}
	}`), 0644)
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "http://llm.internal/v1/chat/completions" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.Model != "corp-model" {
		t.Fatalf("Model = %q", cfg.Model)
	}
	if cfg.TimeoutSeconds == 0 {
		t.Fatal("TimeoutSeconds default was not applied")
	}
	if cfg.Command.MaxOutputBytes == 0 {
		t.Fatal("Command.MaxOutputBytes default was not applied")
	}
	if cfg.Command.Shell != "cmd" {
		t.Fatalf("Command.Shell = %q", cfg.Command.Shell)
	}
	if len(cfg.Command.ConfirmPrefixes) != 2 {
		t.Fatalf("ConfirmPrefixes = %#v", cfg.Command.ConfirmPrefixes)
	}
	if cfg.Memory.MaxTurns != 4 {
		t.Fatalf("Memory.MaxTurns = %d", cfg.Memory.MaxTurns)
	}
	if cfg.Memory.MaxChars == 0 || cfg.Memory.MaxToolResultChars == 0 {
		t.Fatal("memory limits should receive defaults")
	}
}

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Model == "" || cfg.TimeoutSeconds == 0 || cfg.Tools.MaxRounds == 0 {
		t.Fatalf("defaults incomplete: %#v", cfg)
	}
	if !cfg.Command.Enabled || cfg.Command.Shell != "powershell" {
		t.Fatalf("command defaults are wrong: %#v", cfg.Command)
	}
	if len(cfg.Command.ConfirmPrefixes) == 0 || len(cfg.Command.ConfirmCmdlets) == 0 {
		t.Fatal("dangerous command confirmation lists should default")
	}
	if cfg.Command.AlwaysConfirm {
		t.Fatal("only dangerous commands should require confirmation by default")
	}
	if !cfg.Tools.ConfirmOutsideWorkspace {
		t.Fatal("outside-workspace operations should require confirmation by default")
	}
	if !cfg.Skills.Enabled {
		t.Fatal("skills should be enabled by default")
	}
	if cfg.Output.Mode != "prompt" {
		t.Fatalf("Output.Mode = %q", cfg.Output.Mode)
	}
}

func TestLoadOutputMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.json")
	if err := os.WriteFile(path, []byte(`{"output":{"mode":"markdown"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Output.Mode != "markdown" {
		t.Fatalf("Output.Mode = %q", cfg.Output.Mode)
	}
}

func TestOutputModeNormalization(t *testing.T) {
	cases := map[string]string{
		"":         "prompt",
		"plain":    "prompt",
		"text":     "prompt",
		"prompt":   "prompt",
		"markdown": "markdown",
		"MD":       "markdown",
		"strip":    "prompt",
	}
	for input, want := range cases {
		if got := NormalizeOutputMode(input); got != want {
			t.Fatalf("NormalizeOutputMode(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLegacyMaxToolRoundsIsMapped(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	if err := os.WriteFile(path, []byte(`{"command":{"max_tool_rounds":5}}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Tools.MaxRounds != 5 {
		t.Fatalf("Tools.MaxRounds = %d", cfg.Tools.MaxRounds)
	}
}

func TestReasoningNormalization(t *testing.T) {
	rc := NormalizeReasoning(ReasoningConfig{Style: "DeepSeek", Effort: "xhigh"})
	if rc.Style != "deepseek" {
		t.Fatalf("style = %q", rc.Style)
	}
	if rc.Effort != "max" {
		t.Fatalf("effort = %q, want max", rc.Effort)
	}
	if rc.Replay != "never" {
		t.Fatalf("replay = %q, want never", rc.Replay)
	}
	if !rc.ShowThinking() {
		t.Fatal("show should default to true")
	}
	if NormalizeReasoning(ReasoningConfig{Style: "unknown"}).Enabled() {
		t.Fatal("unknown style must disable the feature instead of guessing")
	}
	if NormalizeReasoning(ReasoningConfig{Style: "off"}).Enabled() {
		t.Fatal(`style "off" must disable the feature`)
	}
}

func TestReasoningProfileOverridesTopLevel(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "w7a.json")
	data := `{
		"reasoning": {"style": "deepseek", "effort": "low", "replay": "always"},
		"models": {
			"deep": {
				"model": "deep-model",
				"reasoning": {"effort": "high", "budget_tokens": 4096}
			}
		}
	}`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	resolved := cfg.ResolveModel("deep")
	if resolved.Reasoning.Style != "deepseek" {
		t.Fatalf("style = %q, want inherited deepseek", resolved.Reasoning.Style)
	}
	if resolved.Reasoning.Effort != "high" {
		t.Fatalf("effort = %q, want high", resolved.Reasoning.Effort)
	}
	if resolved.Reasoning.BudgetTokens != 4096 {
		t.Fatalf("budget = %d", resolved.Reasoning.BudgetTokens)
	}
	if resolved.Reasoning.Replay != "always" {
		t.Fatalf("replay = %q, want inherited always", resolved.Reasoning.Replay)
	}
}

func TestExampleConfigLoads(t *testing.T) {
	cfg, err := Load(filepath.Join("..", "..", "config", "w7a.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Reasoning.Style != "" || cfg.Reasoning.Replay != "never" {
		t.Fatalf("example reasoning defaults = %#v", cfg.Reasoning)
	}
	profile, ok := cfg.Models["deepseek"]
	if !ok || profile.Reasoning == nil {
		t.Fatalf("example should show a per-profile reasoning block: %#v", cfg.Models)
	}
	if profile.Reasoning.Style != "deepseek" || profile.Reasoning.Effort != "high" {
		t.Fatalf("example deepseek profile = %#v", profile.Reasoning)
	}
}

func TestLoadActiveModelProfileOverridesBaseModel(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.json")
	err := os.WriteFile(path, []byte(`{
		"base_url": "http://default/v1/chat/completions",
		"model": "default-model",
		"active_model": "fast",
		"models": {
			"fast": {
				"base_url": "http://fast/v1/chat/completions",
				"model": "fast-model",
				"api_key": "fast-key",
				"headers": {"X-Model": "fast"}
			}
		}
	}`), 0644)
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	resolved := cfg.ResolveModel("")
	if resolved.BaseURL != "http://fast/v1/chat/completions" {
		t.Fatalf("BaseURL = %q", resolved.BaseURL)
	}
	if resolved.Model != "fast-model" {
		t.Fatalf("Model = %q", resolved.Model)
	}
	if resolved.APIKey != "fast-key" {
		t.Fatalf("APIKey = %q", resolved.APIKey)
	}
	if resolved.Headers["X-Model"] != "fast" {
		t.Fatalf("Headers = %#v", resolved.Headers)
	}
}
