package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUndoRestoresLastBackup(t *testing.T) {
	workspace := t.TempDir()
	rt, registry := testRuntime(t, workspace, &fakePrompter{})
	if result := runTool(t, registry, "write_file", `{"path":"x.txt","content":"one\n","mode":"create"}`); result.IsError {
		t.Fatal(result.Content)
	}
	if result := runTool(t, registry, "read_file", `{"path":"x.txt"}`); result.IsError {
		t.Fatal(result.Content)
	}
	if result := runTool(t, registry, "write_file", `{"path":"x.txt","content":"two\n","mode":"overwrite"}`); result.IsError {
		t.Fatal(result.Content)
	}
	path, err := rt.UndoLast()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, "x.txt") {
		t.Fatalf("path = %q", path)
	}
	data, err := os.ReadFile(filepath.Join(workspace, "x.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "one\n" {
		t.Fatalf("restored content = %q", data)
	}
}

func TestParentTraversalIsTreatedAsOutside(t *testing.T) {
	workspace := t.TempDir()
	prompter := &fakePrompter{decisions: []Decision{Deny}}
	_, registry := testRuntime(t, workspace, prompter)
	result := runTool(t, registry, "read_file", `{"path":"../outside.txt"}`)
	if !result.IsError || !strings.Contains(result.Content, "permission denied") {
		t.Fatalf("expected denial: %s", result.Content)
	}
	if len(prompter.requests) != 1 {
		t.Fatalf("requests = %#v", prompter.requests)
	}
}
