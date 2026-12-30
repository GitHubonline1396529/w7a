//go:build windows

package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPowerShellFileVersionDetection(t *testing.T) {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	regVersion, regMajor, regOK := powerShellRegistryVersion()
	major, minor, build, ok := powerShellFileVersion(path)
	version, productMajor := powerShellVersionName(major, minor, build)
	t.Logf("registry=%q major=%d ok=%v; file=%d.%d.%d -> %q major=%d ok=%v",
		regVersion, regMajor, regOK, major, minor, build, version, productMajor, ok)
	if !ok && !regOK {
		t.Skip("PowerShell version unavailable")
	}
	if regOK && regMajor < 2 {
		t.Fatalf("registry major = %d, want >= 2", regMajor)
	}
	if ok && productMajor < 2 {
		t.Fatalf("file major = %d, want >= 2", productMajor)
	}
	if regOK && regVersion == "" {
		t.Fatal("empty registry version")
	}
}
