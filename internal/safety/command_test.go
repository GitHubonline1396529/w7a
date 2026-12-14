package safety

import (
	"strings"
	"testing"
)

func testOptions() Options {
	return Options{
		Shell:           "powershell",
		ConfirmPrefixes: []string{"del", "reg", "format"},
		ConfirmCmdlets:  []string{"remove-item", "invoke-expression", "start-process"},
		ConfirmPatterns: []string{"frombase64string"},
	}
}

func TestOrdinaryPowerShellCommandsDoNotRequireConfirmation(t *testing.T) {
	opts := testOptions()
	for _, command := range []string{
		`Get-ChildItem -LiteralPath 'C:\temp'`,
		`Get-Content -LiteralPath 'C:\temp\notes.txt'`,
		`Select-String -Path 'C:\temp\*.log' -Pattern 'error'`,
		`Write-Output "a;b"`,
		`echo "Remove-Item important.txt"`,
		`Get-ChildItem | Select-Object Name`,
	} {
		analysis := Analyze(command, opts)
		if analysis.Blocked || analysis.Confirm {
			t.Fatalf("%q should be allowed: %#v", command, analysis)
		}
	}
}

func TestHighRiskCmdletsRequireConfirmation(t *testing.T) {
	opts := testOptions()
	for _, command := range []string{
		`Remove-Item -Recurse -Force .\dist`,
		`rm important.txt`,
		`ri important.txt`,
		`Get-ChildItem | Remove-Item`,
		`& { Remove-Item 'C:\temp\x' }`,
		`Invoke-Expression "Get-Process"`,
	} {
		analysis := Analyze(command, opts)
		if !analysis.Confirm || analysis.Blocked {
			t.Fatalf("%q should require confirmation: %#v", command, analysis)
		}
	}
}

func TestRiskReasonsAreDedupedAndLabelled(t *testing.T) {
	analysis := Analyze(`Remove-Item -LiteralPath 'x' -Force`, testOptions())
	if !analysis.Confirm {
		t.Fatalf("expected confirmation: %#v", analysis)
	}
	if strings.Contains(analysis.Reason, ";") {
		t.Fatalf("reasons should be deduped: %q", analysis.Reason)
	}
	if analysis.AlwaysLabel != "remove-item" {
		t.Fatalf("AlwaysLabel = %q", analysis.AlwaysLabel)
	}
}

func TestNestedShellsRequireConfirmation(t *testing.T) {
	opts := testOptions()
	for _, command := range []string{
		`cmd.exe /d /c "echo ready & del important.txt"`,
		`powershell.exe -NoProfile -Command "Get-Process"`,
		`& 'C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe' -Command "Get-Date"`,
	} {
		analysis := Analyze(command, opts)
		if !analysis.Confirm {
			t.Fatalf("%q should require confirmation: %#v", command, analysis)
		}
	}
}

func TestBlockedPrefixesRejectNestedCommands(t *testing.T) {
	opts := testOptions()
	opts.BlockedPrefixes = []string{"format"}
	for _, command := range []string{
		`format C:`,
		`echo ready; format C:`,
		`cmd /c format C:`,
	} {
		analysis := Analyze(command, opts)
		if !analysis.Blocked {
			t.Fatalf("%q should be blocked: %#v", command, analysis)
		}
	}
}

func TestEncodedAndObfuscatedCommandsRequireConfirmation(t *testing.T) {
	opts := testOptions()
	opts.Shell = "cmd"
	for _, command := range []string{
		`powershell -EncodedCommand ZwBlAHQALQBwAHIAbwBjAGUAcwBzAA==`,
		`powershell -Command "IEX ([Convert]::FromBase64String('Z2V0LXByb2Nlc3M='))"`,
		`powershell -Command "[System.IO.File]::Delete('C:\temp\x')"`,
	} {
		analysis := Analyze(command, opts)
		if !analysis.Confirm {
			t.Fatalf("%q should require confirmation: %#v", command, analysis)
		}
	}
}

func TestPowerShellRedirectionRequiresConfirmation(t *testing.T) {
	opts := testOptions()
	if analysis := Analyze(`Get-Process > C:\temp\out.txt`, opts); !analysis.Confirm {
		t.Fatalf("file redirection should require confirmation: %#v", analysis)
	}
	if analysis := Analyze(`Get-Process > $null`, opts); analysis.Confirm {
		t.Fatalf("$null redirection should not require confirmation: %#v", analysis)
	}
}
