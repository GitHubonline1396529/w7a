package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentSummarizesLargeToolOutputAndRecordsStats(t *testing.T) {
	workspace := t.TempDir()
	var big strings.Builder
	for i := 1; i <= 3000; i++ {
		big.WriteString("needle-")
		big.WriteString(strings.Repeat("x", 80))
		big.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(workspace, "big.txt"), []byte(big.String()), 0644); err != nil {
		t.Fatal(err)
	}

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		content := "done"
		if requests == 1 {
			content = `<tool_call>{"name":"grep","arguments":{"pattern":"needle","path":".","max_results":3000}}</tool_call>`
		} else {
			var req struct {
				Messages []struct {
					Content string `json:"content"`
				} `json:"messages"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			joined := ""
			for _, m := range req.Messages {
				joined += m.Content
			}
			if !strings.Contains(joined, "bytes omitted") && !strings.Contains(joined, "full output saved") {
				t.Fatalf("large tool output was not projected: %s", joined)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message": map[string]interface{}{"role": "assistant", "content": content},
			}},
			"usage": map[string]interface{}{
				"prompt_tokens":     100,
				"completion_tokens": 10,
				"prompt_tokens_details": map[string]interface{}{
					"cached_tokens": 80,
				},
			},
		})
	}))
	defer server.Close()

	ag, _ := testAgent(t, server.URL, workspace)
	if err := ag.RunTurn(context.Background(), "read the big file"); err != nil {
		t.Fatal(err)
	}
	stats := ag.LastStats()
	if stats.Rounds != 2 || stats.ToolCalls != 1 {
		t.Fatalf("stats = %#v", stats)
	}
	if stats.PromptTokens != 200 || stats.CompletionTokens != 20 || stats.CachedTokens != 160 {
		t.Fatalf("token stats = %#v", stats)
	}
	matches, err := filepath.Glob(filepath.Join(workspace, ".w7a", "artifacts", "*.log"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("artifact not written: %v %v", matches, err)
	}
}
