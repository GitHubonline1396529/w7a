package metrics

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppendWritesJSONLine(t *testing.T) {
	dir := t.TempDir()
	if err := Append(dir, map[string]any{"kind": "startup", "ms": 12}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".w7a", "logs", "perf.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		t.Fatalf("unexpected file: %q", data)
	}
}

func TestEnabled(t *testing.T) {
	t.Setenv(perfEnv, "")
	if Enabled() {
		t.Fatal("empty W7A_PERF must be disabled")
	}
	t.Setenv(perfEnv, "0")
	if Enabled() {
		t.Fatal("0 must be disabled")
	}
	t.Setenv(perfEnv, "1")
	if !Enabled() {
		t.Fatal("1 must be enabled")
	}
}
