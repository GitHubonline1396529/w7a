package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync/atomic"
	"testing"

	"w7a/internal/config"
)

func replyJSON(content string) string {
	encoded, _ := json.Marshal(content)
	return fmt.Sprintf(`{"choices":[{"message":{"role":"assistant","content":%s}}]}`, encoded)
}

func newCaptureServer(t *testing.T, requests *[]map[string]any, responses ...string) *httptest.Server {
	t.Helper()
	var index int32
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		*requests = append(*requests, body)
		n := int(atomic.AddInt32(&index, 1))
		if n > len(responses) {
			n = len(responses)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, responses[n-1])
	}))
}

func runChat(t *testing.T, rc config.ReasoningConfig, responses ...string) ([]map[string]any, Reply, error) {
	t.Helper()
	var requests []map[string]any
	server := newCaptureServer(t, &requests, responses...)
	defer server.Close()
	client := New(Config{BaseURL: server.URL, Model: "test-model", Reasoning: rc})
	reply, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	return requests, reply, err
}

func TestReasoningDialectRequestFields(t *testing.T) {
	enabled := map[string]any{"type": "enabled"}
	disabled := map[string]any{"type": "disabled"}

	cases := []struct {
		name   string
		rc     config.ReasoningConfig
		want   map[string]any
		absent []string
	}{
		{
			name: "deepseek high",
			rc:   config.ReasoningConfig{Style: "deepseek", Effort: "high"},
			want: map[string]any{"thinking": enabled, "reasoning_effort": "high"},
		},
		{
			name:   "deepseek off",
			rc:     config.ReasoningConfig{Style: "deepseek", Effort: "off"},
			want:   map[string]any{"thinking": disabled},
			absent: []string{"reasoning_effort"},
		},
		{
			name:   "deepseek auto",
			rc:     config.ReasoningConfig{Style: "deepseek"},
			want:   map[string]any{"thinking": enabled},
			absent: []string{"reasoning_effort"},
		},
		{
			name:   "openai high",
			rc:     config.ReasoningConfig{Style: "openai", Effort: "high"},
			want:   map[string]any{"reasoning_effort": "high"},
			absent: []string{"thinking"},
		},
		{
			name: "openai off",
			rc:   config.ReasoningConfig{Style: "openai", Effort: "off"},
			want: map[string]any{"reasoning_effort": "none"},
		},
		{
			name:   "openai auto",
			rc:     config.ReasoningConfig{Style: "openai"},
			absent: []string{"reasoning_effort", "thinking"},
		},
		{
			name:   "qwen high",
			rc:     config.ReasoningConfig{Style: "qwen", Effort: "high"},
			want:   map[string]any{"enable_thinking": true},
			absent: []string{"reasoning_effort", "thinking"},
		},
		{
			name: "qwen off",
			rc:   config.ReasoningConfig{Style: "qwen", Effort: "off"},
			want: map[string]any{"enable_thinking": false},
		},
		{
			name: "glm off",
			rc:   config.ReasoningConfig{Style: "glm", Effort: "off"},
			want: map[string]any{"thinking": disabled},
		},
		{
			name:   "custom has no built-in fields",
			rc:     config.ReasoningConfig{Style: "custom", Effort: "high"},
			absent: []string{"thinking", "reasoning_effort", "enable_thinking"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requests, _, err := runChat(t, tc.rc, replyJSON("ok"))
			if err != nil {
				t.Fatalf("Chat: %v", err)
			}
			if len(requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(requests))
			}
			body := requests[0]
			for key, want := range tc.want {
				if got := body[key]; !reflect.DeepEqual(got, want) {
					t.Fatalf("%s = %#v, want %#v", key, got, want)
				}
			}
			for _, key := range tc.absent {
				if _, ok := body[key]; ok {
					t.Fatalf("%s must be absent: %#v", key, body)
				}
			}
		})
	}
}

func TestReasoningBudgetRequiresRoomForAnAnswer(t *testing.T) {
	cases := []struct {
		name   string
		rc     config.ReasoningConfig
		want   any
		absent bool
	}{
		{"no max tokens", config.ReasoningConfig{Style: "qwen", Effort: "high", BudgetTokens: 4096}, nil, true},
		{"fits", config.ReasoningConfig{Style: "qwen", Effort: "high", BudgetTokens: 4096, MaxTokens: 8192}, float64(4096), false},
		{"equal", config.ReasoningConfig{Style: "qwen", Effort: "high", BudgetTokens: 8192, MaxTokens: 8192}, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requests, _, err := runChat(t, tc.rc, replyJSON("ok"))
			if err != nil {
				t.Fatal(err)
			}
			got, ok := requests[0]["thinking_budget"]
			if tc.absent {
				if ok {
					t.Fatalf("thinking_budget must be absent: %#v", requests[0])
				}
				return
			}
			if !ok || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("thinking_budget = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestReasoningExtraBodyWins(t *testing.T) {
	rc := config.ReasoningConfig{
		Style:     "deepseek",
		Effort:    "high",
		ExtraBody: map[string]json.RawMessage{"thinking": json.RawMessage(`{"type":"adaptive"}`)},
	}
	requests, _, err := runChat(t, rc, replyJSON("ok"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"type": "adaptive"}
	if got := requests[0]["thinking"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("thinking = %#v, want explicit extra_body %#v", got, want)
	}
}

func TestReasoningResponseExtraction(t *testing.T) {
	cases := []struct {
		name          string
		payload       string
		wantContent   string
		wantReasoning string
	}{
		{
			name:          "reasoning_content",
			payload:       `{"choices":[{"message":{"role":"assistant","content":"answer","reasoning_content":"step one"}}]}`,
			wantContent:   "answer",
			wantReasoning: "step one",
		},
		{
			name:          "reasoning",
			payload:       `{"choices":[{"message":{"role":"assistant","content":"answer","reasoning":"step two"}}]}`,
			wantContent:   "answer",
			wantReasoning: "step two",
		},
		{
			name:          "inline think block",
			payload:       `{"choices":[{"message":{"role":"assistant","content":"<think>step three</think>\nanswer"}}]}`,
			wantContent:   "answer",
			wantReasoning: "step three",
		},
		{
			name:          "trailing close tag",
			payload:       `{"choices":[{"message":{"role":"assistant","content":"answer</think>"}}]}`,
			wantContent:   "answer",
			wantReasoning: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, reply, err := runChat(t, config.ReasoningConfig{}, tc.payload)
			if err != nil {
				t.Fatal(err)
			}
			if reply.Content != tc.wantContent {
				t.Fatalf("content = %q, want %q", reply.Content, tc.wantContent)
			}
			if reply.Reasoning != tc.wantReasoning {
				t.Fatalf("reasoning = %q, want %q", reply.Reasoning, tc.wantReasoning)
			}
		})
	}
}

func TestReasoningOnlyFailsWhenThinkingDisabled(t *testing.T) {
	payload := `{"choices":[{"message":{"role":"assistant","content":"","reasoning_content":"thinking hard"}}]}`
	requests, _, err := runChat(t, config.ReasoningConfig{}, payload)
	if !errors.Is(err, ErrReasoningOnly) {
		t.Fatalf("err = %v, want ErrReasoningOnly", err)
	}
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1 (no field to remove)", len(requests))
	}
}

func TestReasoningOnlyRetriesOnceWithoutEffort(t *testing.T) {
	first := `{"choices":[{"message":{"role":"assistant","content":"","reasoning_content":"thinking"}}],"usage":{"total_tokens":10,"completion_tokens":8}}`
	second := `{"choices":[{"message":{"role":"assistant","content":"done"}}],"usage":{"total_tokens":5,"completion_tokens":2}}`

	var requests []map[string]any
	server := newCaptureServer(t, &requests, first, second)
	defer server.Close()
	client := New(Config{BaseURL: server.URL, Model: "m", Reasoning: config.ReasoningConfig{Style: "deepseek", Effort: "high"}})

	reply, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if reply.Content != "done" || reply.Reasoning != "thinking" {
		t.Fatalf("reply = %#v", reply)
	}
	if reply.Usage == nil || reply.Usage.TotalTokens != 15 {
		t.Fatalf("usage = %#v, want accumulated", reply.Usage)
	}
	if _, ok := requests[1]["thinking"]; ok {
		t.Fatalf("fallback must not send thinking: %#v", requests[1])
	}
	if _, ok := requests[1]["reasoning_effort"]; ok {
		t.Fatalf("fallback must not send reasoning_effort: %#v", requests[1])
	}
	if !client.ConsumeDegraded() {
		t.Fatal("degrade should be recorded for the session")
	}
	if client.ConsumeDegraded() {
		t.Fatal("degrade flag should reset after being consumed")
	}
}

func TestEmptyResponseRetriesOnceThenFails(t *testing.T) {
	requests, _, err := runChat(t, config.ReasoningConfig{}, replyJSON(""), replyJSON(""))
	if !errors.Is(err, ErrEmptyResponse) {
		t.Fatalf("err = %v, want ErrEmptyResponse", err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
}

func TestReasoningReplayModes(t *testing.T) {
	base := []Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "answer", ReasoningContent: "secret"},
		{Role: "user", Content: "again"},
	}

	cases := []struct {
		replay string
		want   bool
	}{
		{"never", false},
		{"always", true},
		{"tool_turns_only", false},
	}
	for _, tc := range cases {
		t.Run(tc.replay, func(t *testing.T) {
			var requests []map[string]any
			server := newCaptureServer(t, &requests, replyJSON("ok"))
			defer server.Close()
			client := New(Config{BaseURL: server.URL, Model: "m", Reasoning: config.ReasoningConfig{Style: "deepseek", Effort: "high", Replay: tc.replay}})
			if _, err := client.Chat(context.Background(), base); err != nil {
				t.Fatal(err)
			}
			messages, ok := requests[0]["messages"].([]any)
			if !ok || len(messages) != 3 {
				t.Fatalf("messages = %#v", requests[0]["messages"])
			}
			assistant := messages[1].(map[string]any)
			if _, present := assistant["reasoning_content"]; present != tc.want {
				t.Fatalf("reasoning_content present = %v, want %v", present, tc.want)
			}
		})
	}
}

func TestReasoningReplayToolTurnsOnlyKeepsToolTurns(t *testing.T) {
	messages := []Message{
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "<tool_call>{\"name\":\"list_dir\"}</tool_call>", ReasoningContent: "secret"},
		{Role: "user", Content: "<tool_result name=\"list_dir\" status=\"ok\">.</tool_result>"},
	}
	var requests []map[string]any
	server := newCaptureServer(t, &requests, replyJSON("ok"))
	defer server.Close()
	client := New(Config{BaseURL: server.URL, Model: "m", Reasoning: config.ReasoningConfig{Style: "deepseek", Effort: "high", Replay: "tool_turns_only"}})
	if _, err := client.Chat(context.Background(), messages); err != nil {
		t.Fatal(err)
	}
	list := requests[0]["messages"].([]any)
	assistant := list[1].(map[string]any)
	if _, ok := assistant["reasoning_content"]; !ok {
		t.Fatalf("tool turn should replay reasoning: %#v", assistant)
	}
}
