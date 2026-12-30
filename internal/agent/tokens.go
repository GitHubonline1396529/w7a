package agent

import (
	"unicode"

	"w7a/internal/openai"
)

// Token estimation is intentionally provider-agnostic: CJK text costs about
// 1.25 tokens per rune, other text about 3.6 runes per token, and every message
// has a small framing overhead. The result is calibrated against
// usage.prompt_tokens after every request (see Agent.updateCalibration).
func EstimateTokens(s string) int {
	if s == "" {
		return 0
	}
	cjk := 0
	other := 0
	for _, r := range s {
		if isCJK(r) {
			cjk++
		} else {
			other++
		}
	}
	// cjk * 1.25 = cjk * 5 / 4; other / 3.6 = other * 5 / 18.
	est := (cjk*5+3)/4 + (other*5+17)/18
	if est < 1 && (cjk > 0 || other > 0) {
		est = 1
	}
	return est
}

func isCJK(r rune) bool {
	if unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r) {
		return true
	}
	// CJK punctuation and full-width forms.
	return (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

// EstimateMessageTokens includes the message content, any replayed reasoning,
// and the per-message framing overhead.
func EstimateMessageTokens(m openai.Message) int {
	n := EstimateTokens(m.Content) + 8
	if m.ReasoningContent != "" {
		n += EstimateTokens(m.ReasoningContent)
	}
	return n
}

func EstimateMessagesTokens(messages []openai.Message) int {
	total := 0
	for i := range messages {
		total += EstimateMessageTokens(messages[i])
	}
	return total
}
