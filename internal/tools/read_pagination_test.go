package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"w7a/internal/config"
)

func TestReadFilePaginationReportsNextOffset(t *testing.T) {
	workspace := t.TempDir()
	cfg := config.Default()
	cfg.Tools.Workspace = workspace
	cfg.Tools.MaxReadChars = 2000
	rt, err := NewRuntime(cfg, workspace, &fakePrompter{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry := RegisterAll(rt)

	var b strings.Builder
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&b, "line-%03d-%s\n", i, strings.Repeat("x", 60))
	}
	if err := os.WriteFile(filepath.Join(workspace, "big.txt"), []byte(b.String()), 0644); err != nil {
		t.Fatal(err)
	}

	tool, _ := registry.Get("read_file")
	result := tool.Run(context.Background(), json.RawMessage(`{"path":"big.txt","limit":300}`))
	if result.IsError {
		t.Fatal(result.Content)
	}
	if len(result.Content) > cfg.Tools.MaxReadChars+400 {
		t.Fatalf("output exceeds budget: %d", len(result.Content))
	}
	if !strings.Contains(result.Content, "continue with offset=") {
		t.Fatalf("missing next offset:\n%s", result.Content)
	}
	if !strings.Contains(result.Content, "line-001-") {
		t.Fatalf("head line missing:\n%s", result.Content)
	}
}
