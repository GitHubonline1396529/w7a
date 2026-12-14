package conversation

import (
	"strings"
	"testing"

	"w7a/internal/config"
	"w7a/internal/openai"
)

func msg(role, content string) openai.Message {
	return openai.Message{Role: role, Content: content}
}

func TestTrimKeepsCompleteRecentTurns(t *testing.T) {
	conv := &Conversation{}
	for i := 0; i < 5; i++ {
		conv.Add(msg("user", "u"))
		conv.Add(msg("assistant", "a"))
		conv.Add(msg("user", "<tool_result name=\"x\" status=\"ok\">r</tool_result>"))
	}
	conv.Trim(config.MemoryConfig{MaxTurns: 2, MaxChars: 100000, MaxMessageChars: 1000, MaxToolResultChars: 1000, PruneToolResults: true})
	if conv.Turns() != 2 {
		t.Fatalf("turns = %d, messages = %#v", conv.Turns(), conv.Messages)
	}
	if conv.Messages[0].Role != "user" || strings.HasPrefix(conv.Messages[0].Content, "<tool_result") {
		t.Fatalf("first message is not a real user turn: %#v", conv.Messages[0])
	}
	if !strings.Contains(conv.Messages[len(conv.Messages)-1].Content, "<tool_result") {
		t.Fatalf("last tool result was dropped: %#v", conv.Messages)
	}
}

func TestTrimByCharsDropsOldestCompleteTurns(t *testing.T) {
	cfg := config.MemoryConfig{MaxTurns: 10, MaxChars: 30, MaxMessageChars: 1000, MaxToolResultChars: 1000, PruneToolResults: true}
	conv := &Conversation{}
	conv.Add(msg("user", strings.Repeat("a", 20)))
	conv.Add(msg("assistant", strings.Repeat("b", 20)))
	conv.Add(msg("user", "latest"))
	if got := conv.Chars(); got <= cfg.MaxChars {
		t.Fatalf("test setup too small: %d", got)
	}
	conv.Trim(cfg)
	if conv.Turns() != 1 || conv.Messages[0].Content != "latest" {
		t.Fatalf("conversation = %#v", conv.Messages)
	}
}

func TestTrimTruncatesLargeToolResults(t *testing.T) {
	cfg := config.MemoryConfig{MaxTurns: 10, MaxChars: 100000, MaxMessageChars: 1000, MaxToolResultChars: 10, PruneToolResults: true}
	conv := &Conversation{}
	conv.Add(msg("user", "u"))
	conv.Add(msg("assistant", "a"))
	conv.Add(msg("user", `<tool_result name="x" status="ok">`+strings.Repeat("x", 100)+`</tool_result>`))
	conv.Trim(cfg)
	last := conv.Messages[len(conv.Messages)-1].Content
	if len([]rune(last)) > 80 || !strings.Contains(last, "tool result truncated") {
		t.Fatalf("tool result was not truncated: %q", last)
	}
}

func TestIsToolResult(t *testing.T) {
	if !IsToolResult(`<tool_result name="x">y</tool_result>`) {
		t.Fatal("tool result not detected")
	}
	if !IsToolResult(`<tool_error>bad</tool_error>`) {
		t.Fatal("tool error not detected")
	}
	if IsToolResult("hello") {
		t.Fatal("ordinary text detected as tool result")
	}
}
