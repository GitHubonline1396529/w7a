package main

import (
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
