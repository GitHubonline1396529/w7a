package agent

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"w7a/internal/conversation"
	"w7a/internal/openai"
	"w7a/internal/prompts"
)

const (
	defaultContextWindow = 262144
	fixedOmissionNotice  = "[earlier conversation omitted due to the context limit]"
	summaryHeader        = "[conversation summary - earlier turns compacted]\n"
	summarySourceBudget  = 24000
	compactTimeout       = 2 * time.Minute
)

func (a *Agent) contextWindow() int {
	w := a.Config.Memory.ContextWindow
	if w <= 0 {
		w = defaultContextWindow
	}
	return w
}

func (a *Agent) effectiveMaxOutputTokens() int {
	max := a.Config.MaxOutputTokens
	if max <= 0 {
		max = 4096
	}
	cap := a.contextWindow() / 3
	if cap < 512 {
		cap = 512
	}
	if max > cap {
		max = cap
	}
	return max
}

func (a *Agent) contextInputLimit() int {
	limit := a.contextWindow() - a.effectiveMaxOutputTokens()
	if limit < 1024 {
		limit = a.contextWindow() / 2
	}
	if limit < 512 {
		limit = 512
	}
	return limit
}

func (a *Agent) compactThreshold() int {
	at := a.Config.Memory.CompactAt
	if at <= 0 {
		at = 0.6
	}
	if at < 0.3 {
		at = 0.3
	}
	if at > 0.9 {
		at = 0.9
	}
	threshold := int(float64(a.contextInputLimit()) * at)
	if threshold < 512 {
		threshold = 512
	}
	return threshold
}

func (a *Agent) calibrationRatio() float64 {
	if a.calib <= 0 {
		return 1
	}
	return a.calib
}

func (a *Agent) calibratedTokens(est int) int {
	if est <= 0 {
		return 0
	}
	n := int(float64(est) * a.calibrationRatio())
	if n < 1 {
		n = 1
	}
	return n
}

// updateCalibration blends the ratio between the local estimate and the real
// prompt_tokens reported by the endpoint. Ratios are clamped to 0.5..2.0 so a
// single odd gateway response cannot poison the context budget.
func (a *Agent) updateCalibration(est, actual int) {
	if est <= 0 || actual <= 0 {
		return
	}
	ratio := float64(actual) / float64(est)
	if ratio < 0.5 {
		ratio = 0.5
	}
	if ratio > 2.0 {
		ratio = 2.0
	}
	if a.calib <= 0 {
		a.calib = ratio
		return
	}
	a.calib = 0.5*a.calib + 0.5*ratio
	if a.calib < 0.5 {
		a.calib = 0.5
	}
	if a.calib > 2.0 {
		a.calib = 2.0
	}
}

func composeMessages(parts PromptParts, summary string, history []openai.Message) []openai.Message {
	msgs := make([]openai.Message, 0, len(history)+3)
	if parts.Stable != "" {
		msgs = append(msgs, openai.Message{Role: "system", Content: parts.Stable})
	}
	if parts.Dynamic != "" {
		msgs = append(msgs, openai.Message{Role: "system", Content: parts.Dynamic})
	}
	if s := strings.TrimSpace(summary); s != "" {
		msgs = append(msgs, openai.Message{Role: "user", Content: s})
	}
	msgs = append(msgs, history...)
	return msgs
}

// buildMessages returns the exact message slice for one model request. In
// token-budget mode it owns context compaction; the legacy char-based Trim is
// only used when memory.token_budget is false.
func (a *Agent) buildMessages(ctx context.Context, parts PromptParts) []openai.Message {
	if !a.Config.Memory.TokenBudget {
		a.Conversation.Trim(a.Config.Memory)
		system := parts.Stable
		if parts.Dynamic != "" {
			system += "\n\n" + parts.Dynamic
		}
		msgs := make([]openai.Message, 0, len(a.Conversation.Messages)+1)
		if system != "" {
			msgs = append(msgs, openai.Message{Role: "system", Content: system})
		}
		msgs = append(msgs, a.Conversation.Messages...)
		return msgs
	}

	msgs := composeMessages(parts, a.Conversation.Summary, a.Conversation.Messages)
	keep := a.Config.Memory.CompactKeep
	if keep <= 0 {
		keep = 12
	}
	// Hysteresis: after a compaction the kept slice is at most keep messages,
	// so wait for a few new messages before paying for another summary. This
	// also prevents repeated summaries when the window is too small for the
	// fixed system prompt alone.
	canCompact := a.Conversation.Summary == "" || len(a.Conversation.Messages) > keep+2
	if canCompact && a.calibratedTokens(EstimateMessagesTokens(msgs)) > a.compactThreshold() {
		if ok, _ := a.compact(ctx); ok {
			msgs = composeMessages(parts, a.Conversation.Summary, a.Conversation.Messages)
		}
	}
	if a.calibratedTokens(EstimateMessagesTokens(msgs)) > a.contextInputLimit() {
		msgs = a.hardTrimMessages(parts, msgs)
	}
	return msgs
}

// hardTrimMessages drops the oldest complete turns from a request copy. It
// never mutates Conversation.Messages, so the stored history stays intact for
// a later successful compaction.
func (a *Agent) hardTrimMessages(parts PromptParts, msgs []openai.Message) []openai.Message {
	prefixLen := 0
	if parts.Stable != "" {
		prefixLen++
	}
	if parts.Dynamic != "" {
		prefixLen++
	}
	if strings.TrimSpace(a.Conversation.Summary) != "" {
		prefixLen++
	}
	if prefixLen >= len(msgs) {
		return msgs
	}
	prefix := msgs[:prefixLen]
	history := msgs[prefixLen:]
	starts := messageTurnStarts(history)
	if len(starts) == 0 {
		return msgs
	}
	limit := a.contextInputLimit()
	startTurn := 0
	for startTurn < len(starts)-1 {
		if a.calibratedTokens(EstimateMessagesTokens(msgs)) <= limit {
			break
		}
		startTurn++
		candidate := make([]openai.Message, 0, len(prefix)+1+len(history)-starts[startTurn])
		candidate = append(candidate, prefix...)
		candidate = append(candidate, openai.Message{Role: "user", Content: fixedOmissionNotice})
		candidate = append(candidate, history[starts[startTurn]:]...)
		msgs = candidate
	}
	return msgs
}

func messageTurnStarts(messages []openai.Message) []int {
	var starts []int
	for i, m := range messages {
		if m.Role == "user" && !conversation.IsToolResult(m.Content) {
			starts = append(starts, i)
		}
	}
	return starts
}

// compact summarizes older messages and replaces them with Conversation.Summary.
// It returns false without changing history when there is nothing safe to cut.
func (a *Agent) compact(ctx context.Context) (bool, error) {
	if a.Client == nil || len(a.Conversation.Messages) < 4 {
		return false, nil
	}
	msgs := a.Conversation.Messages
	keep := a.Config.Memory.CompactKeep
	if keep <= 0 {
		keep = 12
	}
	if keep > len(msgs)-1 {
		keep = len(msgs) - 1
	}
	split := len(msgs) - keep
	if split <= 0 {
		return false, nil
	}
	// Do not leave a tool result at the front of the kept slice without its
	// assistant call in context; step back to the previous non-result message.
	for split > 0 && conversation.IsToolResult(msgs[split].Content) {
		split--
	}
	if split <= 0 {
		return false, nil
	}

	source := renderSummarySource(a.Conversation.Summary, msgs[:split])
	if strings.TrimSpace(source) == "" {
		return false, nil
	}

	summaryMax := a.effectiveMaxOutputTokens()
	if summaryMax > 1200 {
		summaryMax = 1200
	}
	if summaryMax < 256 {
		summaryMax = 256
	}

	req := []openai.Message{
		{Role: "system", Content: prompts.Compact()},
		{Role: "user", Content: source + "\n\nWrite the updated summary now."},
	}
	compactCtx, cancel := context.WithTimeout(ctx, compactTimeout)
	defer cancel()
	start := time.Now()
	reply, err := a.Client.ChatWithOptions(compactCtx, req, openai.ChatOptions{
		DisableStream:    true,
		DisableReasoning: true,
		MaxTokens:        summaryMax,
	})
	a.stats.ModelMs += time.Since(start).Milliseconds()
	a.recordTransportCounters()
	_ = a.Client.ConsumeDegraded()
	if err != nil {
		return false, err
	}
	if reply.Usage != nil {
		a.stats.CompactTokens += reply.Usage.PromptTokens + reply.Usage.CompletionTokens
	}
	content := strings.TrimSpace(reply.Content)
	if content == "" {
		return false, fmt.Errorf("empty compaction summary")
	}

	kept := append([]openai.Message(nil), msgs[split:]...)
	a.Conversation.Replace(kept)
	a.Conversation.SetSummary(summaryHeader + content)
	a.stats.Compactions++
	return true, nil
}

// Compact manually compresses the current history (the /compact command).
func (a *Agent) Compact(ctx context.Context) (string, error) {
	if !a.Config.Memory.TokenBudget {
		return "", fmt.Errorf("compaction requires memory.token_budget=true")
	}
	before := a.Conversation.Len()
	ok, err := a.compact(ctx)
	if err != nil {
		return "", err
	}
	if !ok {
		return "nothing to compact", nil
	}
	return fmt.Sprintf("compacted %d messages into a summary; %d messages kept",
		before-len(a.Conversation.Messages), len(a.Conversation.Messages)), nil
}

func renderSummarySource(existingSummary string, old []openai.Message) string {
	var b strings.Builder
	if strings.TrimSpace(existingSummary) != "" {
		b.WriteString("Existing summary:\n")
		b.WriteString(strings.TrimSpace(existingSummary))
		b.WriteString("\n\n")
	}
	for _, m := range old {
		content := strings.TrimSpace(m.Content)
		if content == "" {
			continue
		}
		fmt.Fprintf(&b, "[%s]\n%s\n\n", m.Role, content)
	}
	text := b.String()
	runes := []rune(text)
	if len(runes) > summarySourceBudget {
		head := summarySourceBudget / 3
		tail := summarySourceBudget - head
		text = string(runes[:head]) +
			fmt.Sprintf("\n... [%d runes omitted] ...\n", len(runes)-summarySourceBudget) +
			string(runes[len(runes)-tail:])
	}
	return text
}

func promptHash(parts PromptParts) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(parts.Stable))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(parts.Dynamic))
	return h.Sum64()
}

func (a *Agent) currentParts() PromptParts {
	if a.lastParts.Stable != "" || a.lastParts.Dynamic != "" {
		return a.lastParts
	}
	if a.Tools == nil || a.Runtime == nil {
		return PromptParts{}
	}
	return BuildPromptParts(a.Config, a.Tools.Specs(), a.Runtime.Skills, a.currentPromptEnv())
}

// ContextReport is the human-readable /context output.
func (a *Agent) ContextReport() string {
	window := a.contextWindow()
	inputLimit := a.contextInputLimit()
	threshold := a.compactThreshold()
	parts := a.currentParts()
	msgs := composeMessages(parts, a.Conversation.Summary, a.Conversation.Messages)
	est := EstimateMessagesTokens(msgs)
	calibrated := a.calibratedTokens(est)
	ratio := a.calibrationRatio()
	cachePct := 0.0
	if a.lastPromptTokens > 0 {
		cachePct = float64(a.lastCachedTokens) * 100 / float64(a.lastPromptTokens)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "context window: %d tokens (input limit %d, compact at %d)\n",
		window, inputLimit, threshold)
	fmt.Fprintf(&b, "estimated: %d tokens (calibration x%.2f -> %d)\n", est, ratio, calibrated)
	fmt.Fprintf(&b, "history: %d messages, %d turns, summary: %t\n",
		len(a.Conversation.Messages), a.Conversation.Turns(), strings.TrimSpace(a.Conversation.Summary) != "")
	fmt.Fprintf(&b, "last request: prompt %d, cached %d (%.1f%%)\n",
		a.lastPromptTokens, a.lastCachedTokens, cachePct)
	fmt.Fprintf(&b, "compactions: %d, prefix changes: %d, length truncations: %d\n",
		a.stats.Compactions, a.prefixChanges, a.stats.LengthTruncated)
	return b.String()
}
