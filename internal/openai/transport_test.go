package openai

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"w7a/internal/config"
)

func TestChatRetriesOn429AndHonorsRetryAfter(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"slow down"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", MaxRetries: 2, RetryBaseMs: 1})
	reply, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Content != "ok" {
		t.Fatalf("content = %q", reply.Content)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if got := client.TakeRetries(); got != 1 {
		t.Fatalf("TakeRetries = %d, want 1", got)
	}
}

func TestChatRetriesOn5xxThenSucceeds(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("bad gateway"))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", MaxRetries: 3, RetryBaseMs: 1})
	if _, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}); err != nil {
		t.Fatal(err)
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
	if got := client.TakeRetries(); got != 2 {
		t.Fatalf("TakeRetries = %d, want 2", got)
	}
}

func TestChatDoesNotRetryBadRequest(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("bad request"))
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", MaxRetries: 3, RetryBaseMs: 1})
	_, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("err = %v, want HTTPError 400", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}

func TestRetryClassification(t *testing.T) {
	if isRetryable(x509.UnknownAuthorityError{}) {
		t.Fatal("x509 errors must not be retried")
	}
	if isRetryable(&HTTPError{StatusCode: http.StatusUnauthorized}) {
		t.Fatal("401 must not be retried")
	}
	if !isRetryable(&HTTPError{StatusCode: http.StatusTooManyRequests}) {
		t.Fatal("429 must be retried")
	}
	if !isRetryable(io.ErrUnexpectedEOF) {
		t.Fatal("unexpected EOF must be retried")
	}
	if isRetryable(ErrIdleTimeout) {
		t.Fatal("idle timeout must not be retried")
	}
}

func TestRetryClassificationStatusAndNetwork(t *testing.T) {
	retryable := []error{
		&HTTPError{StatusCode: http.StatusRequestTimeout},
		&HTTPError{StatusCode: http.StatusTooEarly},
		&HTTPError{StatusCode: http.StatusTooManyRequests},
		&HTTPError{StatusCode: http.StatusInternalServerError},
		&net.OpError{Op: "dial", Err: errors.New("connection refused")},
	}
	for _, err := range retryable {
		if !isRetryable(err) {
			t.Fatalf("%v should be retryable", err)
		}
	}
	terminal := []error{
		&HTTPError{StatusCode: http.StatusBadRequest},
		&HTTPError{StatusCode: http.StatusUnauthorized},
		&HTTPError{StatusCode: http.StatusForbidden},
		&HTTPError{StatusCode: http.StatusNotFound},
		x509.UnknownAuthorityError{},
		x509.CertificateInvalidError{},
		x509.HostnameError{},
		context.Canceled,
		context.DeadlineExceeded,
		ErrResponseTooLarge,
		ErrToolArgumentsTooLarge,
	}
	for _, err := range terminal {
		if isRetryable(err) {
			t.Fatalf("%v must not be retryable", err)
		}
	}
}

func TestParseRetryAfter(t *testing.T) {
	if d, ok := parseRetryAfter("2"); !ok || d != 2*time.Second {
		t.Fatalf("seconds: %v %v", d, ok)
	}
	if d, ok := parseRetryAfter("-1"); !ok || d != 0 {
		t.Fatalf("negative: %v %v", d, ok)
	}
	if _, ok := parseRetryAfter("not-a-date"); ok {
		t.Fatal("invalid Retry-After should be ignored")
	}
	future := time.Now().Add(3 * time.Second).UTC().Format(http.TimeFormat)
	if d, ok := parseRetryAfter(future); !ok || d <= 0 || d > 5*time.Second {
		t.Fatalf("http date: %v %v", d, ok)
	}
}

func TestChatWithOptionsDisablesStreamAndReasoning(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"summary"}}]}`))
	}))
	defer server.Close()

	client := New(Config{
		BaseURL: server.URL, Model: "m", Stream: true,
		Reasoning: config.ReasoningConfig{Style: "deepseek", Effort: "high"},
	})
	reply, err := client.ChatWithOptions(context.Background(), []Message{{Role: "user", Content: "hi"}}, ChatOptions{
		DisableStream: true, DisableReasoning: true, MaxTokens: 321,
	})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Content != "summary" {
		t.Fatalf("content = %q", reply.Content)
	}
	if _, ok := body["stream"]; ok {
		t.Fatalf("stream must be absent: %#v", body)
	}
	if _, ok := body["thinking"]; ok {
		t.Fatalf("thinking must be absent: %#v", body)
	}
	if _, ok := body["reasoning_effort"]; ok {
		t.Fatalf("reasoning_effort must be absent: %#v", body)
	}
	if body["max_tokens"] != float64(321) {
		t.Fatalf("max_tokens = %#v, want 321", body["max_tokens"])
	}
	if client.TakeStreamFallbacks() != 0 {
		t.Fatal("forced non-stream must not count as a stream fallback")
	}
}

func TestChatStreamTotalCap(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		chunk := []byte(": " + strings.Repeat("x", 4094) + "\n\n")
		for i := 0; i < 2100; i++ {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", Stream: true})
	body := []byte(`{"model":"m","stream":true,"messages":[]}`)
	_, err := client.chatOnce(context.Background(), body, true, time.Now())
	if !errors.Is(err, ErrStreamTooLarge) {
		t.Fatalf("err = %v, want ErrStreamTooLarge", err)
	}
}

func TestStreamToolArgumentsCap(t *testing.T) {
	big := strings.Repeat("a", 600000)
	line := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"write_file","arguments":"` +
		big + `"}}]}}]}` + "\n\n"
	payload := line + line + "data: [DONE]\n\n"
	_, err := readSSE(context.Background(), strings.NewReader(payload), time.Now(), nil)
	if !errors.Is(err, ErrToolArgumentsTooLarge) {
		t.Fatalf("err = %v, want ErrToolArgumentsTooLarge", err)
	}
}

func TestChatTotalTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", TimeoutSeconds: 1, MaxRetries: 3, RetryBaseMs: 1})
	start := time.Now()
	_, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if !errors.Is(err, ErrTotalTimeout) {
		t.Fatalf("err = %v, want ErrTotalTimeout", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("total timeout took %s", time.Since(start))
	}
	if got := client.TakeTimeouts(); got.Total != 1 || got.Idle != 0 || got.Header != 0 {
		t.Fatalf("timeouts = %#v, want one total", got)
	}
}

func TestChatIdleTimeoutNonStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(" "))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer server.Close()

	client := New(Config{
		BaseURL: server.URL, Model: "m",
		TimeoutSeconds: 5, IdleTimeoutSeconds: 1, MaxRetries: 3, RetryBaseMs: 1,
	})
	_, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if !errors.Is(err, ErrIdleTimeout) {
		t.Fatalf("err = %v, want ErrIdleTimeout", err)
	}
	if got := client.TakeTimeouts(); got.Idle != 1 {
		t.Fatalf("timeouts = %#v, want one idle", got)
	}
}

func TestChatIdleTimeoutStream(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer server.Close()

	client := New(Config{
		BaseURL: server.URL, Model: "m", Stream: true,
		TimeoutSeconds: 5, IdleTimeoutSeconds: 1, MaxRetries: 3, RetryBaseMs: 1,
	})
	_, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if !errors.Is(err, ErrIdleTimeout) {
		t.Fatalf("err = %v, want ErrIdleTimeout", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1 (idle must not retry)", attempts)
	}
	if got := client.TakeTimeouts(); got.Idle != 1 {
		t.Fatalf("timeouts = %#v, want one idle", got)
	}
}

func TestChatStreamHeaderTimeout(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer server.Close()

	client := New(Config{
		BaseURL: server.URL, Model: "m", Stream: true,
		TimeoutSeconds: 5, HeaderTimeoutSeconds: 1, IdleTimeoutSeconds: 5,
		MaxRetries: 3, RetryBaseMs: 1,
	})
	_, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if !errors.Is(err, ErrHeaderTimeout) {
		t.Fatalf("err = %v, want ErrHeaderTimeout", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	if got := client.TakeTimeouts(); got.Header != 1 {
		t.Fatalf("timeouts = %#v, want one header", got)
	}
}

func TestChatStreamParsesSSEUsageAndUnicode(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		lines := []string{
			": ping",
			"",
			`data: {"choices":[{"delta":`,
			`data: {"reasoning_content":"思"}}]}`,
			"",
			`data: {"choices":[{"delta":{"content":"你"}}]}`,
			"",
			`data: {"choices":[{"delta":{"content":"好"},"finish_reason":"stop"}]}`,
			"",
			`data: {"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":2,"prompt_tokens_details":{"cached_tokens":4}}}`,
			"",
			`data: [DONE]`,
			"",
		}
		for _, line := range lines {
			_, _ = fmt.Fprintln(w, line)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", Stream: true, TimeoutSeconds: 5})
	reply, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Content != "你好" {
		t.Fatalf("content = %q, want 你好", reply.Content)
	}
	if reply.Reasoning != "思" {
		t.Fatalf("reasoning = %q, want 思", reply.Reasoning)
	}
	if reply.FinishReason != "stop" {
		t.Fatalf("finish = %q, want stop", reply.FinishReason)
	}
	if reply.Usage == nil || reply.Usage.PromptTokens != 10 || reply.Usage.CompletionTokens != 2 || reply.Usage.CachedTokens != 4 {
		t.Fatalf("usage = %#v", reply.Usage)
	}
	if reply.TTFTMs < 0 {
		t.Fatalf("ttft = %d", reply.TTFTMs)
	}
	if got["stream"] != true {
		t.Fatalf("stream = %#v, want true", got["stream"])
	}
	opts, _ := got["stream_options"].(map[string]any)
	if opts["include_usage"] != true {
		t.Fatalf("stream_options = %#v", got["stream_options"])
	}
	if fallbacks := client.TakeStreamFallbacks(); fallbacks != 0 {
		t.Fatalf("fallbacks = %d, want 0", fallbacks)
	}
}

func TestChatStreamOptionsDegradation(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if _, ok := body["stream_options"]; ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"unknown field stream_options"}}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", Stream: true, MaxRetries: 2, RetryBaseMs: 1})
	reply, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Content != "ok" {
		t.Fatalf("content = %q", reply.Content)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if retries := client.TakeRetries(); retries != 1 {
		t.Fatalf("retries = %d, want 1", retries)
	}
}

func TestChatStreamFallsBackOn400AndRemembers(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if stream, _ := body["stream"].(bool); stream {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"stream unsupported"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"plain"}}]}`))
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", Stream: true, MaxRetries: 2, RetryBaseMs: 1})
	for i := 0; i < 2; i++ {
		reply, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
		if err != nil {
			t.Fatal(err)
		}
		if reply.Content != "plain" {
			t.Fatalf("content = %q", reply.Content)
		}
	}
	// First call: stream+options, stream without options, then plain. Second
	// call remembers that stream is unavailable and goes straight to plain.
	if attempts != 4 {
		t.Fatalf("attempts = %d, want 4", attempts)
	}
	if fallbacks := client.TakeStreamFallbacks(); fallbacks != 1 {
		t.Fatalf("fallbacks = %d, want 1", fallbacks)
	}
	if retries := client.TakeRetries(); retries != 2 {
		t.Fatalf("retries = %d, want 2", retries)
	}
}

func TestChatStreamContentTypeJSONFallback(t *testing.T) {
	attempts := 0
	var firstStream, secondStream bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		stream, _ := body["stream"].(bool)
		if attempts == 1 {
			firstStream = stream
		} else {
			secondStream = stream
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"json"}}]}`))
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", Stream: true, MaxRetries: 2})
	for i := 0; i < 2; i++ {
		reply, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
		if err != nil {
			t.Fatal(err)
		}
		if reply.Content != "json" {
			t.Fatalf("content = %q", reply.Content)
		}
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if !firstStream || secondStream {
		t.Fatalf("stream flags = %v/%v, want true/false", firstStream, secondStream)
	}
	if fallbacks := client.TakeStreamFallbacks(); fallbacks != 1 {
		t.Fatalf("fallbacks = %d, want 1", fallbacks)
	}
}

func TestChat400DropsReasoning(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if _, ok := body["thinking"]; ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"unknown field thinking"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer server.Close()

	client := New(Config{
		BaseURL: server.URL, Model: "m",
		Reasoning:  config.ReasoningConfig{Style: "deepseek", Effort: "high"},
		MaxRetries: 2, RetryBaseMs: 1,
	})
	reply, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	if reply.Content != "ok" {
		t.Fatalf("content = %q", reply.Content)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
	if !client.ConsumeDegraded() {
		t.Fatal("degraded flag not set")
	}
}

func TestChatStreamDoesNotRetryAfterContent(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL, Model: "m", Stream: true, MaxRetries: 3, RetryBaseMs: 1})
	_, err := client.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}})
	if !errors.Is(err, ErrStreamTruncated) {
		t.Fatalf("err = %v, want ErrStreamTruncated", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1 (must not replay after content)", attempts)
	}
}

func TestStreamLineLimitAndCappedReader(t *testing.T) {
	longLine := "data: " + strings.Repeat("x", streamLineLimit+10) + "\n\n"
	_, err := readSSE(context.Background(), strings.NewReader(longLine), time.Now(), nil)
	if !errors.Is(err, ErrStreamLineTooLong) {
		t.Fatalf("err = %v, want ErrStreamLineTooLong", err)
	}

	data, err := io.ReadAll(newCappedReader(strings.NewReader("abcdef"), 3, ErrResponseTooLarge))
	if !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("err = %v, want ErrResponseTooLarge", err)
	}
	if string(data) != "abc" {
		t.Fatalf("data = %q, want abc", data)
	}
}
