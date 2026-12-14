package openai

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"w7a/internal/config"
)

type Config struct {
	BaseURL            string
	Model              string
	APIKey             string
	TimeoutSeconds     int
	CAFile             string
	InsecureSkipVerify bool
	Headers            map[string]string
	Reasoning          config.ReasoningConfig
}

type Client struct {
	cfg      Config
	http     *http.Client
	degraded bool
}

type Message struct {
	Role             string `json:"role"`
	Content          string `json:"content"`
	ReasoningContent string `json:"reasoning_content,omitempty"`
}

type Reply struct {
	Content      string
	Reasoning    string
	FinishReason string
	Usage        *Usage
}

type Usage struct {
	PromptTokens            int `json:"prompt_tokens"`
	CompletionTokens        int `json:"completion_tokens"`
	TotalTokens             int `json:"total_tokens"`
	CompletionTokensDetails struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

func (u *Usage) add(other *Usage) {
	if u == nil || other == nil {
		return
	}
	u.PromptTokens += other.PromptTokens
	u.CompletionTokens += other.CompletionTokens
	u.TotalTokens += other.TotalTokens
	u.CompletionTokensDetails.ReasoningTokens += other.CompletionTokensDetails.ReasoningTokens
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Role             string `json:"role"`
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			Reasoning        string `json:"reasoning"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage    `json:"usage"`
	Error *apiError `json:"error,omitempty"`
}

type apiError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
}

var (
	// ErrReasoningOnly reports a response that spent its whole output budget
	// on thinking, leaving neither an answer nor a tool call.
	ErrReasoningOnly = errors.New("model returned reasoning only (no content or tool call); increase max_tokens, shorten the context, or disable thinking")
	// ErrEmptyResponse reports two consecutive responses with no content.
	ErrEmptyResponse = errors.New("model returned an empty response twice")
)

func New(cfg Config) *Client {
	cfg.Reasoning = config.NormalizeReasoning(cfg.Reasoning)
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if timeout == 0 {
		timeout = 120 * time.Second
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: timeout, Transport: transport(cfg)}}
}

// SetReasoning swaps the dialect at runtime (used by the /think command).
func (c *Client) SetReasoning(rc config.ReasoningConfig) {
	c.cfg.Reasoning = config.NormalizeReasoning(rc)
	c.degraded = false
}

func (c *Client) Reasoning() config.ReasoningConfig {
	return c.cfg.Reasoning
}

// ConsumeDegraded reports whether the last Chat had to drop reasoning because
// the endpoint answered with thinking only, and resets the flag.
func (c *Client) ConsumeDegraded() bool {
	degraded := c.degraded
	c.degraded = false
	return degraded
}

func (c *Client) Chat(ctx context.Context, messages []Message) (Reply, error) {
	reply, err := c.chatOnce(ctx, messages, c.cfg.Reasoning)
	if err != nil {
		return Reply{}, err
	}
	if reply.Content != "" {
		return reply, nil
	}

	if reply.Reasoning != "" {
		// Thinking ate the whole budget or the endpoint rejects the field.
		// Try once without any reasoning field, then remember the downgrade
		// so later turns do not pay twice. Never retry on HTTP 4xx.
		if rc := c.cfg.Reasoning; rc.Enabled() && rc.Effort != "off" {
			fallback, fallbackErr := c.chatOnce(ctx, messages, config.ReasoningConfig{})
			if fallbackErr == nil {
				switch {
				case reply.Usage == nil:
					// Keep the fallback usage as-is.
				case fallback.Usage == nil:
					fallback.Usage = reply.Usage
				default:
					reply.Usage.add(fallback.Usage)
					fallback.Usage = reply.Usage
				}
				if fallback.Content != "" {
					c.degraded = true
					fallback.Reasoning = reply.Reasoning
					return fallback, nil
				}
			}
		}
		return Reply{}, ErrReasoningOnly
	}

	// Truly empty: a gateway hiccup or a context trimmed down to nothing.
	second, secondErr := c.chatOnce(ctx, messages, c.cfg.Reasoning)
	if secondErr != nil {
		return Reply{}, secondErr
	}
	if second.Content != "" {
		return second, nil
	}
	if second.Reasoning != "" {
		return Reply{}, ErrReasoningOnly
	}
	return Reply{}, ErrEmptyResponse
}

func (c *Client) chatOnce(ctx context.Context, messages []Message, rc config.ReasoningConfig) (Reply, error) {
	body, err := c.buildBody(messages, rc)
	if err != nil {
		return Reply{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL, bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	c.addHeaders(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return Reply{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return Reply{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Reply{}, fmt.Errorf("chat API status %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var decoded chatResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return Reply{}, err
	}
	if decoded.Error != nil {
		return Reply{}, errors.New(decoded.Error.Message)
	}
	if len(decoded.Choices) == 0 {
		return Reply{}, errors.New("chat API returned no choices")
	}

	choice := decoded.Choices[0]
	content, inline := StripThinking(choice.Message.Content)
	reasoning := strings.TrimSpace(choice.Message.ReasoningContent)
	if reasoning == "" {
		reasoning = strings.TrimSpace(choice.Message.Reasoning)
	}
	if reasoning == "" {
		reasoning = inline
	}
	return Reply{
		Content:      content,
		Reasoning:    reasoning,
		FinishReason: choice.FinishReason,
		Usage:        decoded.Usage,
	}, nil
}

func (c *Client) buildBody(messages []Message, rc config.ReasoningConfig) ([]byte, error) {
	msgs := make([]Message, 0, len(messages))
	for _, message := range messages {
		copied := message
		if copied.Role == "assistant" {
			switch rc.Replay {
			case "never":
				copied.ReasoningContent = ""
			case "tool_turns_only":
				if !strings.Contains(copied.Content, "<tool_call") {
					copied.ReasoningContent = ""
				}
			}
		}
		msgs = append(msgs, copied)
	}
	body := map[string]any{
		"model":    c.cfg.Model,
		"messages": msgs,
	}
	applyReasoning(body, rc)
	return json.Marshal(body)
}

func (c *Client) addHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}
	for k, v := range c.cfg.Headers {
		req.Header.Set(k, v)
	}
}

func transport(cfg Config) http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.CAFile == "" && !cfg.InsecureSkipVerify {
		return t
	}
	tlsCfg := &tls.Config{InsecureSkipVerify: cfg.InsecureSkipVerify} //nolint:gosec
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err == nil {
			pool, err := x509.SystemCertPool()
			if err != nil || pool == nil {
				pool = x509.NewCertPool()
			}
			if pool.AppendCertsFromPEM(pem) {
				tlsCfg.RootCAs = pool
			}
		}
	}
	t.TLSClientConfig = tlsCfg
	return t
}
