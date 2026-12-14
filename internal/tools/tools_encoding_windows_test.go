//go:build windows

package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"w7a/internal/platform"
)

func TestWriteFilePreservesGBKEncoding(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, "gbk.txt")
	original, err := platform.Encode("旧内容", platform.EncodingGBK)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}
	_, registry := testRuntime(t, workspace, &fakePrompter{})

	result := runTool(t, registry, "read_file", `{"path":"gbk.txt"}`)
	if result.IsError || !strings.Contains(result.Content, "旧内容") {
		t.Fatalf("read_file: %s", result.Content)
	}
	result = runTool(t, registry, "write_file", `{"path":"gbk.txt","content":"新内容\n","mode":"overwrite"}`)
	if result.IsError {
		t.Fatalf("write_file: %s", result.Content)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text, encoding, err := platform.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if text != "新内容\n" {
		t.Fatalf("text = %q", text)
	}
	if encoding != platform.EncodingANSI {
		t.Fatalf("encoding = %q", encoding)
	}
}
