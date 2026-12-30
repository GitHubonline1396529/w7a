package main

import (
	"os"
	"reflect"
	"testing"

	"w7a/internal/agent"
	"w7a/internal/config"
	"w7a/internal/openai"
)

func TestSetThinkingRequiresStyleForLevel(t *testing.T) {
	env := &runtimeEnv{active: config.Default()}
	ag := &agent.Agent{Config: env.active, Client: openai.New(openai.Config{})}
	if err := setThinking(env, ag, "high"); err == nil {
		t.Fatal("setting a level without a style should fail")
	}
}

func TestSetThinkingAppliesStyleAndLevel(t *testing.T) {
	env := &runtimeEnv{active: config.Default()}
	ag := &agent.Agent{Config: env.active, Client: openai.New(openai.Config{})}

	if err := setThinking(env, ag, "deepseek high"); err != nil {
		t.Fatal(err)
	}
	if env.active.Reasoning.Style != "deepseek" || env.active.Reasoning.Effort != "high" {
		t.Fatalf("reasoning = %#v", env.active.Reasoning)
	}
	if !reflect.DeepEqual(ag.Config.Reasoning, env.active.Reasoning) {
		t.Fatalf("agent config not updated: %#v", ag.Config.Reasoning)
	}
	if !reflect.DeepEqual(ag.Client.Reasoning(), env.active.Reasoning) {
		t.Fatalf("client not updated: %#v", ag.Client.Reasoning())
	}

	if err := setThinking(env, ag, "off"); err != nil {
		t.Fatal(err)
	}
	if env.active.Reasoning.Effort != "off" {
		t.Fatalf("effort = %q, want off", env.active.Reasoning.Effort)
	}
	if env.active.Reasoning.Style != "deepseek" {
		t.Fatalf("style = %q, want style kept so off can be sent", env.active.Reasoning.Style)
	}
}

func TestSetThinkingRejectsUnknownStyle(t *testing.T) {
	env := &runtimeEnv{active: config.Default()}
	ag := &agent.Agent{Config: env.active, Client: openai.New(openai.Config{})}
	if err := setThinking(env, ag, "nonsense high"); err == nil {
		t.Fatal("unknown style should fail instead of silently disabling")
	}
}

func TestApplyEnvOverridesWinsOverConfig(t *testing.T) {
	t.Setenv("W7A_BASE_URL", "https://example.test/v1/chat/completions")
	t.Setenv("W7A_MODEL", "test-model")
	t.Setenv("W7A_API_KEY", "secret")
	cfg := config.Default()
	cfg.BaseURL = "http://local"
	cfg.Model = "local"
	cfg.APIKey = "old"
	got := applyEnvOverrides(cfg)
	if got.BaseURL != os.Getenv("W7A_BASE_URL") || got.Model != "test-model" || got.APIKey != "secret" {
		t.Fatalf("override failed: %#v", got)
	}
}
