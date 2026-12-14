package openai

import (
	"regexp"
	"strings"

	"w7a/internal/config"
)

var (
	thinkBlockPattern = regexp.MustCompile(`(?is)<think(?:ing)?>(.*?)</think(?:ing)?>`)
	thinkTailPattern  = regexp.MustCompile(`(?is)</think(?:ing)?>\s*$`)
)

// StripThinking removes inline reasoning from a content string and returns the
// clean text plus whatever reasoning it found. Structured response fields take
// priority; this only handles providers that inline <think> blocks, where a
// tool call inside the thinking block must never reach the parser.
func StripThinking(content string) (string, string) {
	matches := thinkBlockPattern.FindAllStringSubmatch(content, -1)
	clean := thinkBlockPattern.ReplaceAllString(content, "")
	clean = thinkTailPattern.ReplaceAllString(clean, "")

	var parts []string
	for _, match := range matches {
		if len(match) > 1 {
			if text := strings.TrimSpace(match[1]); text != "" {
				parts = append(parts, text)
			}
		}
	}
	return strings.TrimSpace(clean), strings.Join(parts, "\n")
}

// applyReasoning translates the canonical effort into dialect-specific request
// fields. Every branch is a pure function of the configuration; nothing here
// inspects the model name or base URL, because a wrong guess fails silently
// (HTTP 2xx, no reasoning, no error).
func applyReasoning(body map[string]any, rc config.ReasoningConfig) {
	if !rc.Enabled() {
		return
	}
	on := rc.Effort != "off"
	switch rc.Style {
	case "deepseek", "glm":
		// Both accept an Anthropic-shaped thinking object; DeepSeek V4 also
		// takes reasoning_effort, and its absence keeps the model default.
		if on {
			body["thinking"] = map[string]any{"type": "enabled"}
			if rc.Effort != "" {
				body["reasoning_effort"] = rc.Effort
			}
		} else {
			body["thinking"] = map[string]any{"type": "disabled"}
		}
	case "openai":
		if rc.Effort == "off" {
			body["reasoning_effort"] = "none"
		} else if rc.Effort != "" {
			body["reasoning_effort"] = rc.Effort
		}
	case "qwen":
		// DashScope toggles thinking with a boolean; strength is a token
		// budget rather than an enum.
		body["enable_thinking"] = on
	case "custom":
		// The dialect is described entirely by extra_body.
	}

	if rc.MaxTokens > 0 {
		body["max_tokens"] = rc.MaxTokens
	}
	// Only dialects that document a budget field get one, and only when it
	// fits below the output limit: Alibaba rejects a budget that exceeds the
	// completion limit, and a budget equal to it leaves no room for an answer.
	if rc.Style == "qwen" && rc.BudgetTokens > 0 && rc.MaxTokens > rc.BudgetTokens {
		body["thinking_budget"] = rc.BudgetTokens
	}

	// Explicit configuration always wins over generated fields.
	for key, raw := range rc.ExtraBody {
		body[key] = raw
	}
}
