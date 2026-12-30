package conversation

import (
	"strings"
	"unicode/utf8"

	"w7a/internal/config"
	"w7a/internal/openai"
)

type Conversation struct {
	Messages []openai.Message
	Summary  string
}

func (c *Conversation) Add(messages ...openai.Message) {
	c.Messages = append(c.Messages, messages...)
}

func (c *Conversation) Reset() {
	c.Messages = nil
	c.Summary = ""
}

func (c *Conversation) Replace(messages []openai.Message) {
	c.Messages = append([]openai.Message(nil), messages...)
}

func (c *Conversation) SetSummary(summary string) {
	c.Summary = summary
}

func (c *Conversation) Len() int {
	return len(c.Messages)
}

func (c *Conversation) Chars() int {
	total := 0
	for _, message := range c.Messages {
		total += utf8.RuneCountInString(message.Content)
		total += utf8.RuneCountInString(message.ReasoningContent)
	}
	return total
}

func (c *Conversation) Turns() int {
	count := 0
	for _, message := range c.Messages {
		if message.Role == "user" && !IsToolResult(message.Content) {
			count++
		}
	}
	return count
}

func (c *Conversation) Contains(substring string) bool {
	for _, message := range c.Messages {
		if strings.Contains(message.Content, substring) {
			return true
		}
	}
	return false
}

func (c *Conversation) Trim(cfg config.MemoryConfig) {
	if len(c.Messages) == 0 {
		return
	}
	starts := turnStarts(c.Messages)
	if len(starts) == 0 {
		c.Messages = nil
		return
	}
	keepStart := starts[0]
	if cfg.MaxTurns > 0 && len(starts) > cfg.MaxTurns {
		keepStart = starts[len(starts)-cfg.MaxTurns]
	}
	c.Messages = append([]openai.Message{}, c.Messages[keepStart:]...)

	// Reasoning only matters for replaying recent turns; older copies are dead
	// weight once their turn leaves the window.
	if latest := latestTurnStart(c.Messages); latest > 0 {
		for i := 0; i < latest; i++ {
			c.Messages[i].ReasoningContent = ""
		}
	}

	if cfg.MaxToolResultChars > 0 {
		for i := range c.Messages {
			message := &c.Messages[i]
			if !IsToolResult(message.Content) {
				continue
			}
			if len([]rune(message.Content)) > cfg.MaxToolResultChars {
				message.Content = truncateRunes(message.Content, cfg.MaxToolResultChars, "\n... [tool result truncated]")
			}
		}
	}

	if cfg.MaxMessageChars > 0 {
		latest := latestTurnStart(c.Messages)
		for i := range c.Messages {
			if i >= latest {
				break
			}
			message := &c.Messages[i]
			if IsToolResult(message.Content) {
				continue
			}
			if len([]rune(message.Content)) > cfg.MaxMessageChars {
				message.Content = truncateRunes(message.Content, cfg.MaxMessageChars, "\n... [message truncated]")
			}
		}
	}

	if cfg.MaxChars > 0 {
		for c.Chars() > cfg.MaxChars {
			starts = turnStarts(c.Messages)
			if len(starts) <= 1 {
				break
			}
			c.Messages = append([]openai.Message{}, c.Messages[starts[1]:]...)
		}
	}

	for len(c.Messages) > 0 && !(c.Messages[0].Role == "user" && !IsToolResult(c.Messages[0].Content)) {
		c.Messages = c.Messages[1:]
	}
}

func IsToolResult(content string) bool {
	content = strings.TrimSpace(content)
	return strings.HasPrefix(content, "<tool_result") || strings.HasPrefix(content, "<tool_error")
}

func turnStarts(messages []openai.Message) []int {
	var starts []int
	for i, message := range messages {
		if message.Role == "user" && !IsToolResult(message.Content) {
			starts = append(starts, i)
		}
	}
	return starts
}

func latestTurnStart(messages []openai.Message) int {
	starts := turnStarts(messages)
	if len(starts) == 0 {
		return len(messages)
	}
	return starts[len(starts)-1]
}

func truncateRunes(value string, max int, suffix string) string {
	if max <= 0 || utf8.RuneCountInString(value) <= max {
		return value
	}
	cut := 0
	n := 0
	for i := range value {
		if n == max {
			cut = i
			break
		}
		n++
	}
	if cut == 0 {
		return suffix
	}
	return value[:cut] + suffix
}
