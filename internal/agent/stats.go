package agent

import (
	"time"

	"w7a/internal/openai"
)

// ToolStat is one tool invocation inside a turn.
type ToolStat struct {
	Name      string `json:"name"`
	Ms        int64  `json:"ms"`
	Chars     int    `json:"chars"`
	IsError   bool   `json:"is_error,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// TurnStats describes one RunTurn. It is intentionally small and cheap to
// collect: performance logging must never become a hot path.
type TurnStats struct {
	StartedAt        time.Time      `json:"-"`
	ElapsedMs        int64          `json:"elapsed_ms"`
	Rounds           int            `json:"rounds"`
	ModelMs          int64          `json:"model_ms"`
	TTFTMs           int64          `json:"ttft_ms,omitempty"`
	ToolMs           int64          `json:"tool_ms"`
	PromptTokens     int            `json:"prompt_tokens"`
	CompletionTokens int            `json:"completion_tokens"`
	CachedTokens     int            `json:"cached_tokens,omitempty"`
	ToolCalls        int            `json:"tool_calls"`
	FailedTools      int            `json:"failed_tools,omitempty"`
	Retries          int            `json:"retries,omitempty"`
	StreamFallbacks  int            `json:"stream_fallbacks,omitempty"`
	UsageMissing     int            `json:"usage_missing,omitempty"`
	TimeoutTotal     int            `json:"timeout_total,omitempty"`
	TimeoutIdle      int            `json:"timeout_idle,omitempty"`
	TimeoutHeader    int            `json:"timeout_header,omitempty"`
	Degraded         bool           `json:"degraded,omitempty"`
	EstTokens        int            `json:"est_tokens,omitempty"`
	CalibRatio       float64        `json:"calib_ratio,omitempty"`
	Compactions      int            `json:"compactions,omitempty"`
	CompactTokens    int            `json:"compact_tokens,omitempty"`
	PrefixChanged    bool           `json:"prefix_changed,omitempty"`
	LengthTruncated  int            `json:"length_truncated,omitempty"`
	FinishReasons    map[string]int `json:"finish_reasons,omitempty"`
	Tools            []ToolStat     `json:"tools,omitempty"`
}

// SessionStats accumulates turns for the current process.
type SessionStats struct {
	Turns            int   `json:"turns"`
	Rounds           int   `json:"rounds"`
	ModelMs          int64 `json:"model_ms"`
	TTFTMs           int64 `json:"ttft_ms,omitempty"`
	ToolMs           int64 `json:"tool_ms"`
	PromptTokens     int   `json:"prompt_tokens"`
	CompletionTokens int   `json:"completion_tokens"`
	CachedTokens     int   `json:"cached_tokens,omitempty"`
	ToolCalls        int   `json:"tool_calls"`
	FailedTools      int   `json:"failed_tools,omitempty"`
	Retries          int   `json:"retries,omitempty"`
	StreamFallbacks  int   `json:"stream_fallbacks,omitempty"`
	UsageMissing     int   `json:"usage_missing,omitempty"`
	TimeoutTotal     int   `json:"timeout_total,omitempty"`
	TimeoutIdle      int   `json:"timeout_idle,omitempty"`
	TimeoutHeader    int   `json:"timeout_header,omitempty"`
	Compactions      int   `json:"compactions,omitempty"`
	CompactTokens    int   `json:"compact_tokens,omitempty"`
}

func (s *TurnStats) addUsage(u *openai.Usage, finish string) {
	if finish != "" {
		if s.FinishReasons == nil {
			s.FinishReasons = map[string]int{}
		}
		s.FinishReasons[finish]++
	}
	if u == nil {
		s.UsageMissing++
		return
	}
	s.PromptTokens += u.PromptTokens
	s.CompletionTokens += u.CompletionTokens
	s.CachedTokens += u.CachedTokens
}

func (s *TurnStats) addTool(stat ToolStat) {
	s.ToolCalls++
	s.ToolMs += stat.Ms
	if stat.IsError {
		s.FailedTools++
	}
	s.Tools = append(s.Tools, stat)
}

func (s *TurnStats) finish() {
	s.ElapsedMs = time.Since(s.StartedAt).Milliseconds()
}

func (s *SessionStats) addTurn(t TurnStats) {
	s.Turns++
	s.Rounds += t.Rounds
	s.ModelMs += t.ModelMs
	if t.TTFTMs > 0 && s.TTFTMs == 0 {
		s.TTFTMs = t.TTFTMs
	}
	s.ToolMs += t.ToolMs
	s.PromptTokens += t.PromptTokens
	s.CompletionTokens += t.CompletionTokens
	s.CachedTokens += t.CachedTokens
	s.ToolCalls += t.ToolCalls
	s.FailedTools += t.FailedTools
	s.Retries += t.Retries
	s.StreamFallbacks += t.StreamFallbacks
	s.UsageMissing += t.UsageMissing
	s.TimeoutTotal += t.TimeoutTotal
	s.TimeoutIdle += t.TimeoutIdle
	s.TimeoutHeader += t.TimeoutHeader
	s.Compactions += t.Compactions
	s.CompactTokens += t.CompactTokens
}
