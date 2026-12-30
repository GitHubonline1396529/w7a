package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"w7a/internal/config"
	"w7a/internal/openai"
)

type capturedRequest struct {
	Model     string           `json:"model"`
	Messages  []openai.Message `json:"messages"`
	MaxTokens int              `json:"max_tokens"`
	Stream    *bool            `json:"stream"`
}

func TestBuildPromptPartsKeepsDynamicOutOfStablePrefix(t *testing.T) {
	cfg := config.Default()
	parts := BuildPromptParts(cfg, nil, nil, testPromptEnv(`C:\work`, "5.1", 5))
	if parts.Stable == "" || parts.Dynamic == "" {
		t.Fatal("expected both prompt parts")
	}
	for _, want := range []string{"<tool_call>", "## Available Tools"} {
		if !strings.Contains(parts.Stable, want) {
			t.Fatalf("stable missing %q", want)
		}
	}
	for _, unwanted := range []string{`C:\work`, "Current date", "PowerShell 5.1"} {
		if strings.Contains(parts.Stable, unwanted) {
			t.Fatalf("stable must not contain %q", unwanted)
		}
		if !strings.Contains(parts.Dynamic, unwanted) {
			t.Fatalf("dynamic missing %q", unwanted)
		}
	}
	combined := BuildSystemPrompt(cfg, nil, nil, testPromptEnv(`C:\work`, "5.1", 5))
	if !strings.Contains(combined, "PowerShell 5.1") || !strings.Contains(combined, "## Available Tools") {
		t.Fatalf("combined prompt incomplete: %s", combined)
	}
}

func TestBuildMessagesCompactsAtThresholdAndKeepsPrefixStable(t *testing.T) {
	requests := 0
	var lastReq capturedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if err := json.NewDecoder(r.Body).Decode(&lastReq); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message": map[string]interface{}{"role": "assistant", "content": "SUMMARY"},
			}},
			"usage": map[string]interface{}{"prompt_tokens": 20, "completion_tokens": 5},
		})
	}))
	defer server.Close()

	ag, conv := testAgent(t, server.URL, t.TempDir())
	ag.Config.Memory.ContextWindow = 8000
	ag.Config.MaxOutputTokens = 1000
	ag.Config.Memory.CompactAt = 0.5
	ag.Config.Memory.CompactKeep = 2
	ag.Client.SetStream(true)

	for i := 0; i < 20; i++ {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		conv.Add(openai.Message{Role: role, Content: "message-" + strings.Repeat("x", 1000) + "-" + string(rune('A'+i))})
	}
	parts := BuildPromptParts(ag.Config, ag.Tools.Specs(), ag.Runtime.Skills, ag.currentPromptEnv())
	msgs := ag.buildMessages(context.Background(), parts)
	if requests != 1 {
		t.Fatalf("requests = %d, want 1 summary request", requests)
	}
	if !strings.Contains(conv.Summary, "SUMMARY") {
		t.Fatalf("summary missing: %q", conv.Summary)
	}
	if len(conv.Messages) != 2 {
		t.Fatalf("kept messages = %d, want 2", len(conv.Messages))
	}
	if len(msgs) != 2+1+2 {
		t.Fatalf("context messages = %d, want 5 (stable, dynamic, summary, 2 kept)", len(msgs))
	}
	if lastReq.MaxTokens != 1000 {
		t.Fatalf("summary request max_tokens = %d, want 1000", lastReq.MaxTokens)
	}
	if lastReq.Stream != nil {
		t.Fatalf("compaction summary must be non-streaming: stream=%v", *lastReq.Stream)
	}

	firstStable := msgs[0].Content
	firstDynamic := msgs[1].Content
	msgs2 := ag.buildMessages(context.Background(), parts)
	if requests != 1 {
		t.Fatalf("second build triggered extra summary request: %d", requests)
	}
	if msgs2[0].Content != firstStable || msgs2[1].Content != firstDynamic {
		t.Fatal("stable/dynamic prefix changed between requests")
	}
}

func TestTokenBudgetDoesNotUseLegacyMaxTurns(t *testing.T) {
	requests := 0
	var stablePrefix string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var req capturedRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if len(req.Messages) >= 1 {
			if stablePrefix == "" {
				stablePrefix = req.Messages[0].Content
			} else if req.Messages[0].Content != stablePrefix {
				t.Errorf("stable system changed between turns")
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message": map[string]interface{}{"role": "assistant", "content": "ok"},
			}},
		})
	}))
	defer server.Close()

	ag, conv := testAgent(t, server.URL, t.TempDir())
	ag.Config.Memory.MaxTurns = 1
	ag.Config.Memory.MaxChars = 10
	for _, input := range []string{"first", "second", "third"} {
		if err := ag.RunTurn(context.Background(), input); err != nil {
			t.Fatal(err)
		}
	}
	if conv.Turns() != 3 {
		t.Fatalf("turns = %d, want 3 (token budget must ignore legacy max_turns)", conv.Turns())
	}
	if requests != 3 {
		t.Fatalf("requests = %d, want 3", requests)
	}
}

func TestMaxTokensAndFinishReasonLength(t *testing.T) {
	requests := 0
	var firstMax int
	var secondText string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var req capturedRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if requests == 1 {
			firstMax = req.MaxTokens
		} else {
			for _, m := range req.Messages {
				secondText += m.Content
			}
		}
		content := "done"
		finish := "stop"
		if requests == 1 {
			content = "partial output"
			finish = "length"
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message":       map[string]interface{}{"role": "assistant", "content": content},
				"finish_reason": finish,
			}},
		})
	}))
	defer server.Close()

	ag, _ := testAgent(t, server.URL, t.TempDir())
	ag.Config.MaxOutputTokens = 1234
	if err := ag.RunTurn(context.Background(), "do it"); err != nil {
		t.Fatal(err)
	}
	if firstMax != 1234 {
		t.Fatalf("max_tokens = %d, want 1234", firstMax)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want 2", requests)
	}
	if !strings.Contains(secondText, "finish_reason=length") {
		t.Fatalf("truncation notice missing: %s", secondText)
	}
	if ag.LastStats().LengthTruncated != 1 {
		t.Fatalf("LengthTruncated = %d", ag.LastStats().LengthTruncated)
	}
}

func TestFinishReasonLengthDiscardsTruncatedToolCall(t *testing.T) {
	requests := 0
	var second string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var req capturedRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if requests == 2 {
			for _, m := range req.Messages {
				second += m.Content + "\n"
			}
		}
		content := "done"
		finish := "stop"
		if requests == 1 {
			content = `thinking<tool_call>{"name":"write_file","arguments":{"path":"a.txt","content":"`
			finish = "length"
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message":       map[string]interface{}{"role": "assistant", "content": content},
				"finish_reason": finish,
			}},
		})
	}))
	defer server.Close()

	ag, conv := testAgent(t, server.URL, t.TempDir())
	if err := ag.RunTurn(context.Background(), "write"); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want 2", requests)
	}
	if !strings.Contains(second, "shorter arguments") {
		t.Fatalf("truncated tool-call notice missing: %s", second)
	}
	for _, m := range conv.Messages {
		if m.Role == "assistant" && strings.Contains(m.Content, "<tool_call") {
			t.Fatalf("incomplete tool call leaked into history: %q", m.Content)
		}
	}
	if ag.LastStats().LengthTruncated != 1 {
		t.Fatalf("LengthTruncated = %d, want 1", ag.LastStats().LengthTruncated)
	}
}

func TestFinishReasonLengthStopsAfterOneContinue(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message":       map[string]interface{}{"role": "assistant", "content": "partial"},
				"finish_reason": "length",
			}},
		})
	}))
	defer server.Close()

	ag, _ := testAgent(t, server.URL, t.TempDir())
	if err := ag.RunTurn(context.Background(), "long task"); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want 2 (one auto-continue)", requests)
	}
	if ag.LastStats().LengthTruncated != 2 {
		t.Fatalf("LengthTruncated = %d, want 2", ag.LastStats().LengthTruncated)
	}
}

func TestCalibrationAndContextReport(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message": map[string]interface{}{"role": "assistant", "content": "ok"},
			}},
			"usage": map[string]interface{}{
				"prompt_tokens":     1000,
				"completion_tokens": 5,
				"prompt_tokens_details": map[string]interface{}{
					"cached_tokens": 800,
				},
			},
		})
	}))
	defer server.Close()

	ag, _ := testAgent(t, server.URL, t.TempDir())
	if err := ag.RunTurn(context.Background(), "hello"); err != nil {
		t.Fatal(err)
	}
	if ag.calibrationRatio() <= 1.0 {
		t.Fatalf("calibration ratio = %v, want > 1", ag.calibrationRatio())
	}
	report := ag.ContextReport()
	for _, want := range []string{"context window:", "estimated:", "calibration x", "last request:", "cached 800", "prefix changes:"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q:\n%s", want, report)
		}
	}
}
