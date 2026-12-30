package prompts

import (
	"strings"
	"testing"
)

func TestSystemConditionalSections(t *testing.T) {
	base := SystemData{Specs: "read_file", Plain: true}
	modern := System(base)
	if strings.Contains(modern, "## Compatibility Target") {
		t.Fatal("modern system prompt must omit the Win7 section")
	}
	if !strings.Contains(modern, "Output plain text") {
		t.Fatal("plain output section missing")
	}

	win7 := base
	win7.Win7 = true
	if !strings.Contains(System(win7), "Windows 7 SP1") {
		t.Fatal("Win7 section missing for a Win7 target")
	}

	withSkills := base
	withSkills.SkillsEnabled = true
	withSkills.HasAlways = true
	withSkills.Always = "BODY"
	withSkills.Catalog = "<available_skills></available_skills>"
	rendered := System(withSkills)
	for _, want := range []string{"## Always-on Skills", "BODY", "<available_skills>"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("skills section missing %q", want)
		}
	}
}

func TestRuntimeDistinguishesHostAndTarget(t *testing.T) {
	out := Runtime(RuntimeData{
		HostLabel:         "Windows 10 amd64 (10.0.19045)",
		TargetLabel:       "Windows 7 SP1 (x86/x64)",
		Workspace:         `C:\work`,
		Date:              "2026-12-15",
		PowerShellVersion: "5.1",
		PowerShellModern:  true,
		Win7:              true,
	})
	for _, want := range []string{
		"Runtime host: Windows 10",
		"Compatibility target: Windows 7 SP1",
		"Tools run on the runtime host",
		"PowerShell 5.1 detected",
		"Prefer compatible syntax",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("runtime prompt missing %q:\n%s", want, out)
		}
	}
}

func TestCompactPromptIsLoaded(t *testing.T) {
	if !strings.Contains(Compact(), "compress agent conversation history") {
		t.Fatalf("compact prompt not embedded: %q", Compact())
	}
}
