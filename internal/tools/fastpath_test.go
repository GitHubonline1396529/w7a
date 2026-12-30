package tools

import "testing"

func TestShouldUseCmdFastPath(t *testing.T) {
	yes := []string{
		"go test ./...",
		"git status",
		"node script.js",
		".\\tool.exe --flag",
		"scripts\\build.cmd",
		"python -m pytest -q",
		"go test ./... 2>&1",
	}
	for _, command := range yes {
		if !shouldUseCmdFastPath(command) {
			t.Fatalf("expected fast path: %q", command)
		}
	}
	no := []string{
		"",
		"Get-ChildItem",
		"$env:GOOS='windows'; go build ./...",
		"go test ./... | Select-String FAIL",
		"scripts\\build.ps1",
		"if ($x) { go build }",
		"echo %PATH%",
	}
	for _, command := range no {
		if shouldUseCmdFastPath(command) {
			t.Fatalf("expected PowerShell path: %q", command)
		}
	}
}
