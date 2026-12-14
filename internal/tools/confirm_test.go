package tools

import (
	"bufio"
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestConsolePrompterUsesAlwaysLabel(t *testing.T) {
	var out bytes.Buffer
	prompter := &ConsolePrompter{
		Reader: bufio.NewReader(strings.NewReader("n\n")),
		Out:    &out,
	}
	decision, err := prompter.Confirm(context.Background(), ConfirmRequest{
		Action:      "run command",
		Tool:        "run_command",
		AlwaysKey:   "prefix:remove-item",
		AlwaysLabel: "remove-item",
	})
	if err != nil {
		t.Fatal(err)
	}
	if decision != Deny {
		t.Fatalf("decision = %v", decision)
	}
	text := out.String()
	if strings.Contains(text, "prefix:") {
		t.Fatalf("internal key leaked: %q", text)
	}
	if !strings.Contains(text, `"remove-item"`) {
		t.Fatalf("label missing: %q", text)
	}
}
