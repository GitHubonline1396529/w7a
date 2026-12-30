// Package prompts holds the system prompts as Markdown files compiled into the
// binary, so no prompt text is hardcoded in Go and no file is read at runtime.
package prompts

import (
	"bytes"
	"embed"
	"strings"
	"text/template"
)

//go:embed system.md runtime.md compact.md
var files embed.FS

var (
	systemTemplate  = template.Must(template.New("").ParseFS(files, "system.md"))
	runtimeTemplate = template.Must(template.New("").ParseFS(files, "runtime.md"))
	compactText     = mustRead("compact.md")
)

// SystemData fills system.md. Fields are pre-rendered by the caller so the
// template only decides layout and conditional sections.
type SystemData struct {
	Specs             string
	Plain             bool
	Win7              bool
	ToolCallAlways    bool
	ToolCallAvailable bool
	SkillsEnabled     bool
	HasAlways         bool
	Always            string
	Catalog           string
}

// RuntimeData fills runtime.md with per-session facts.
type RuntimeData struct {
	HostLabel         string
	TargetLabel       string
	Workspace         string
	Date              string
	PowerShellVersion string
	PowerShellModern  bool
	Win7              bool
}

// System renders the stable part of the system prompt.
func System(data SystemData) string {
	return render(systemTemplate, "system.md", data)
}

// Runtime renders the dynamic part of the system prompt.
func Runtime(data RuntimeData) string {
	return render(runtimeTemplate, "runtime.md", data)
}

// Compact returns the system prompt used when summarizing history.
func Compact() string {
	return compactText
}

func render(tmpl *template.Template, name string, data any) string {
	var b bytes.Buffer
	if err := tmpl.ExecuteTemplate(&b, name, data); err != nil {
		// The template and its data are both compile-time constants; a failure
		// here is a programming error, not a runtime condition to recover from.
		panic("prompts: render " + name + ": " + err.Error())
	}
	return strings.TrimSpace(b.String())
}

func mustRead(name string) string {
	data, err := files.ReadFile(name)
	if err != nil {
		panic("prompts: " + err.Error())
	}
	return strings.TrimSpace(string(data))
}
