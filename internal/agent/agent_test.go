package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"w7a/internal/config"
	"w7a/internal/conversation"
	"w7a/internal/openai"
	"w7a/internal/tools"
)

func testAgent(t *testing.T, serverURL, workspace string) (*Agent, *conversation.Conversation) {
	t.Helper()
	cfg := config.Default()
	cfg.BaseURL = serverURL
	cfg.Model = "test-model"
	cfg.Tools.Workspace = workspace
	cfg.Tools.ConfirmOutsideWorkspace = false
	rt, err := tools.NewRuntime(cfg, workspace, &tools.ConsolePrompter{NonInteractive: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry := tools.RegisterAll(rt)
	client := openai.New(openai.Config{BaseURL: serverURL, Model: "test-model", TimeoutSeconds: 10})
	conv := &conversation.Conversation{}
	return New(cfg, client, registry, rt, conv, io.Discard), conv
}

func TestAgentFeedsToolResultBackToModel(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("hello from tool\n"), 0644); err != nil {
		t.Fatal(err)
	}
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var request struct {
			Messages []openai.Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		content := "finished"
		if requests == 1 {
			content = "<tool_call>\n{\"name\":\"read_file\",\"arguments\":{\"path\":\"notes.txt\"}}\n</tool_call>"
		} else {
			found := false
			for _, message := range request.Messages {
				if strings.Contains(message.Content, "<tool_result") && strings.Contains(message.Content, "hello from tool") {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("second request did not include tool output: %#v", request.Messages)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message": map[string]interface{}{"role": "assistant", "content": content},
			}},
		})
	}))
	defer server.Close()

	ag, conv := testAgent(t, server.URL, workspace)
	if err := ag.RunTurn(context.Background(), "read the notes"); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want 2", requests)
	}
	if conv.Len() < 4 {
		t.Fatalf("conversation = %#v", conv.Messages)
	}
	if !conv.Contains("hello from tool") || !conv.Contains("finished") {
		t.Fatalf("conversation = %#v", conv.Messages)
	}
}

func TestAgentRetriesAfterUnsupportedToolSyntax(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		content := "done"
		switch requests {
		case 1:
			content = "先看目录\n<｜｜DSML｜｜ calls>\n<｜｜DSML｜｜ invoke name=\"list_dir\">\n<｜｜DSML｜｜ parameter name=\"path\" string=\"true\">.</｜｜DSML｜｜ parameter>\n</｜｜DSML｜｜ invoke>\n</｜｜DSML｜｜ calls>"
		case 2:
			content = "<tool_call>\n{\"name\":\"list_dir\",\"arguments\":{\"path\":\".\"}}\n</tool_call>"
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message": map[string]interface{}{"role": "assistant", "content": content},
			}},
		})
	}))
	defer server.Close()

	ag, conv := testAgent(t, server.URL, t.TempDir())
	if err := ag.RunTurn(context.Background(), "look at the directory"); err != nil {
		t.Fatal(err)
	}
	if requests != 3 {
		t.Fatalf("requests = %d, want 3", requests)
	}
	if !conv.Contains("unsupported tool-call format") {
		t.Fatalf("missing protocol correction: %#v", conv.Messages)
	}
	if !conv.Contains("directory:") {
		t.Fatalf("list_dir did not execute: %#v", conv.Messages)
	}
}

func TestAgentRecoversFromMalformedToolCall(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		content := "recovered"
		if requests == 1 {
			content = "<tool_call>{bad json}</tool_call>"
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []interface{}{map[string]interface{}{
				"message": map[string]interface{}{"role": "assistant", "content": content},
			}},
		})
	}))
	defer server.Close()

	ag, conv := testAgent(t, server.URL, t.TempDir())
	if err := ag.RunTurn(context.Background(), "do something"); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d, want 2", requests)
	}
	if !conv.Contains("<tool_error>") || !conv.Contains("recovered") {
		t.Fatalf("conversation = %#v", conv.Messages)
	}
}
