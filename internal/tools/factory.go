package tools

func RegisterAll(rt *Runtime) *Registry {
	registry := NewRegistry()
	registry.Add(NewReadFileTool(rt))
	registry.Add(NewWriteFileTool(rt))
	registry.Add(NewEditFileTool(rt))
	registry.Add(NewListDirTool(rt))
	registry.Add(NewGlobTool(rt))
	registry.Add(NewGrepTool(rt))
	registry.Add(NewShellTool(rt))
	if rt.SkillsEnabled && rt.Skills != nil {
		registry.Add(NewReadSkillTool(rt))
	}
	return registry
}
