package agent

import (
	"time"

	"w7a/internal/config"
	"w7a/internal/platform"
	"w7a/internal/prompts"
	"w7a/internal/skills"
	"w7a/internal/tools"
)

// PromptParts separates content that should stay byte-stable across turns from
// environment details that may change (date, workspace, detected shell). The
// stable part goes first so automatic prefix caching can hit.
type PromptParts struct {
	Stable  string
	Dynamic string
}

// PromptEnv is the environment the prompt describes. Host is the machine w7a
// runs on; Target is the compatibility target, which may be older.
type PromptEnv struct {
	Workspace         string
	Host              platform.OSInfo
	Target            string
	PowerShellVersion string
	PowerShellMajor   int
	Now               time.Time
}

// NewPromptEnv assembles the prompt environment from config and the tool
// runtime.
func NewPromptEnv(cfg config.Config, rt *tools.Runtime) PromptEnv {
	host := platform.HostOS()
	env := PromptEnv{
		Host:   host,
		Target: config.ResolveTarget(cfg.Prompt.TargetOS, host.Family),
	}
	if rt != nil {
		env.Workspace = rt.Workspace
		env.PowerShellVersion = rt.PowerShellVersion
		env.PowerShellMajor = rt.PowerShellMajor
	}
	return env
}

func BuildPromptParts(cfg config.Config, specs []tools.Spec, store *skills.Store, env PromptEnv) PromptParts {
	if env.Now.IsZero() {
		env.Now = time.Now()
	}
	target := env.Target
	if target == "" {
		target = config.ResolveTarget(cfg.Prompt.TargetOS, env.Host.Family)
	}
	win7 := target == "win7"

	data := prompts.SystemData{
		Specs: tools.FormatSpecs(specs),
		Plain: config.NormalizeOutputMode(cfg.Output.Mode) != "markdown",
		Win7:  win7,
	}
	if cfg.Skills.Enabled && store != nil {
		data.Always = store.Always(cfg.Skills.AlwaysMaxChars)
		data.Catalog = store.Catalog(cfg.Skills.CatalogDescriptionChars)
		data.HasAlways = data.Always != ""
		data.SkillsEnabled = data.Always != "" || data.Catalog != ""
		switch store.ModeOfNamed("w7a-tool-call") {
		case skills.ModeAlways:
			data.ToolCallAlways = true
		case skills.ModeCatalog:
			data.ToolCallAvailable = true
		}
	}

	stable := prompts.System(data)
	dynamic := prompts.Runtime(prompts.RuntimeData{
		HostLabel:         env.Host.Label(),
		TargetLabel:       platform.TargetLabel(target),
		Workspace:         env.Workspace,
		Date:              env.Now.Format("2006-01-02"),
		PowerShellVersion: env.PowerShellVersion,
		PowerShellModern:  env.PowerShellMajor >= 3,
		Win7:              win7,
	})

	return PromptParts{Stable: stable, Dynamic: dynamic}
}

// BuildSystemPrompt is kept for callers and tests that want one combined
// string. The agent sends Stable and Dynamic as separate system messages.
func BuildSystemPrompt(cfg config.Config, specs []tools.Spec, store *skills.Store, env PromptEnv) string {
	parts := BuildPromptParts(cfg, specs, store, env)
	if parts.Dynamic == "" {
		return parts.Stable
	}
	if parts.Stable == "" {
		return parts.Dynamic
	}
	return parts.Stable + "\n\n" + parts.Dynamic
}

// currentPromptEnv returns the prompt environment captured at construction.
// It falls back to computing it when an Agent was assembled without New.
func (a *Agent) currentPromptEnv() PromptEnv {
	if a.promptEnv.Host.Family == "" {
		a.promptEnv = NewPromptEnv(a.Config, a.Runtime)
	}
	return a.promptEnv
}
