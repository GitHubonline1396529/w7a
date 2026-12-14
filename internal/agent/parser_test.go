package agent

import (
	"strings"
	"testing"

	"w7a/internal/openai"
)

func TestThinkingBlockCannotTriggerToolCall(t *testing.T) {
	raw := `<think><tool_call>{"name":"run_command","arguments":{"command":"del *"}}</tool_call></think>final answer`
	clean, reasoning := openai.StripThinking(raw)
	if reasoning == "" {
		t.Fatal("reasoning should be extracted")
	}
	calls, err := ParseToolCalls(clean)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Fatalf("tool call inside thinking must not parse: %#v", calls)
	}
}

func TestParseToolCallsMultiple(t *testing.T) {
	text := `I will inspect.
<tool_call>
{"name":"read_file","arguments":{"path":"a.txt"}}
</tool_call>
<tool_call>
{"name":"grep","arguments":"{\"pattern\":\"x\"}"}
</tool_call>
done`
	calls, err := ParseToolCalls(text)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %#v", calls)
	}
	if calls[0].Name != "read_file" || !strings.Contains(string(calls[0].Arguments), "a.txt") {
		t.Fatalf("first call = %#v", calls[0])
	}
	if calls[1].Name != "grep" || !strings.Contains(string(calls[1].Arguments), "pattern") {
		t.Fatalf("second call = %#v", calls[1])
	}
}

func TestParseToolCallsRejectsMalformedJSON(t *testing.T) {
	_, err := ParseToolCalls("<tool_call>{bad}</tool_call>")
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestParseToolCallsRejectsMissingClose(t *testing.T) {
	_, err := ParseToolCalls("<tool_call>{\"name\":\"list_dir\"}")
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestDetectUnsupportedToolSyntax(t *testing.T) {
	for _, text := range []string{
		"先看目录\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"list_dir\">\n</｜｜DSML｜｜ invoke>",
		"<|tool_call>{\"name\":\"list_dir\"}",
		"<TOOL_CALL>{\"name\":\"list_dir\"}</TOOL_CALL>",
		"```tool_call\n{\"name\":\"list_dir\"}\n```",
	} {
		if !DetectUnsupportedToolSyntax(text) {
			t.Fatalf("unsupported syntax not detected: %q", text)
		}
	}
	if DetectUnsupportedToolSyntax("ordinary answer") {
		t.Fatal("ordinary text should not be detected")
	}
}
