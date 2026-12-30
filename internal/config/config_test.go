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

func TestTargetOSNormalizationAndResolution(t *testing.T) {
	cases := map[string]string{
		"":          "auto",
		"auto":      "auto",
		"host":      "auto",
		"Windows 7": "win7",
		"win7":      "win7",
		"6.1":       "win7",
		"10":        "win10",
		"win10":     "win10",
		"win11":     "win11",
	}
	for input, want := range cases {
		if got, ok := NormalizeTargetOS(input); !ok || got != want {
			t.Fatalf("NormalizeTargetOS(%q) = %q, %t; want %q, true", input, got, ok, want)
		}
	}
	if _, ok := NormalizeTargetOS("windows-xp"); ok {
		t.Fatal("unknown target must not be accepted")
	}
	if got := ResolveTarget("auto", "win10"); got != "win10" {
		t.Fatalf("ResolveTarget(auto, win10) = %q", got)
	}
	if got := ResolveTarget("win7", "win10"); got != "win7" {
		t.Fatalf("ResolveTarget(win7, win10) = %q", got)
	}
}

func TestLoadRejectsInvalidTargetAndOverrides(t *testing.T) {
	dir := t.TempDir()
	badTarget := filepath.Join(dir, "target.json")
	if err := os.WriteFile(badTarget, []byte(`{"prompt":{"target_os":"windows-xp"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(badTarget); err == nil {
		t.Fatal("invalid prompt.target_os should fail to load")
	}

	badMode := filepath.Join(dir, "mode.json")
	if err := os.WriteFile(badMode, []byte(`{"skills":{"overrides":{"win7-compat":"sometimes"}}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(badMode); err == nil {
		t.Fatal("invalid skills.overrides mode should fail to load")
	}
}

func TestLoadNormalizesSkillOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.json")
	if err := os.WriteFile(path, []byte(`{
		"prompt": {"target_os": "Windows 7"},
		"skills": {"overrides": {"win7-compat": "Inline", "heavy": "disabled"}}
	}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Prompt.TargetOS != "win7" {
		t.Fatalf("Prompt.TargetOS = %q", cfg.Prompt.TargetOS)
	}
	if cfg.Skills.Overrides["win7-compat"] != "always" {
		t.Fatalf("win7-compat override = %q", cfg.Skills.Overrides["win7-compat"])
	}
	if cfg.Skills.Overrides["heavy"] != "off" {
		t.Fatalf("heavy override = %q", cfg.Skills.Overrides["heavy"])
	}
}

func TestExampleConfigTargetsWindows7(t *testing.T) {
	cfg, err := Load(filepath.Join("..", "..", "config", "w7a.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Prompt.TargetOS != "win7" {
		t.Fatalf("example prompt.target_os = %q, want win7", cfg.Prompt.TargetOS)
	}
}

func TestLLMDefaultsAndExplicitTimeoutPreserved(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TimeoutSeconds != 600 {
		t.Fatalf("TimeoutSeconds = %d, want 600", cfg.TimeoutSeconds)
	}
	if cfg.LLM.Stream || cfg.LLM.HeaderTimeoutSeconds != 60 || cfg.LLM.IdleTimeoutSeconds != 45 ||
		cfg.LLM.MaxRetries != 3 || cfg.LLM.RetryBaseMs != 500 {
		t.Fatalf("LLM defaults = %#v", cfg.LLM)
	}

	path := filepath.Join(t.TempDir(), "w7a.json")
	if err := os.WriteFile(path, []byte(`{
		"timeout_seconds": 120,
		"llm": {"stream": true, "idle_timeout_seconds": 10}
	}`), 0644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.TimeoutSeconds != 120 {
		t.Fatalf("explicit timeout = %d, want 120", loaded.TimeoutSeconds)
	}
	if !loaded.LLM.Stream || loaded.LLM.IdleTimeoutSeconds != 10 ||
		loaded.LLM.HeaderTimeoutSeconds != 60 || loaded.LLM.MaxRetries != 3 {
		t.Fatalf("LLM merged config = %#v", loaded.LLM)
	}
}

func TestModelProfileStreamOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "w7a.json")
	if err := os.WriteFile(path, []byte(`{
		"llm": {"stream": true},
		"models": {
			"plain": {"model": "a", "stream": false},
			"streamed": {"model": "b", "stream": true}
		}
	}`), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ResolveModel("plain").LLM.Stream {
		t.Fatal("profile stream:false did not override base stream:true")
	}
	if !cfg.ResolveModel("streamed").LLM.Stream {
		t.Fatal("profile stream:true was not applied")
	}
	if !cfg.ResolveModel("").LLM.Stream {
		t.Fatal("base stream:true was lost")
	}
}
