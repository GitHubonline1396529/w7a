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
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"w7a/internal/config"
)

const maxResponseBytes = 8 << 20

type Config struct {
	BaseURL              string
	Model                string
	APIKey               string
	TimeoutSeconds       int
	MaxTokens            int
	Stream               bool
	HeaderTimeoutSeconds int
	IdleTimeoutSeconds   int
	MaxRetries           int
	RetryBaseMs          int
	CAFile               string
	InsecureSkipVerify   bool
	Headers              map[string]string
	Reasoning            config.ReasoningConfig
}

// ChatOptions overrides a single request without mutating the shared Client.
// Compaction uses it to force a non-streaming, reasoning-free summary.
type ChatOptions struct {
	DisableStream    bool
	DisableReasoning bool
	MaxTokens        int
}

type Client struct {
	cfg        Config
	http       *http.Client
	streamHTTP *http.Client
	degraded   bool
	retries    int

	streamFallbacks int
	streamOK        bool
	streamOptionsOK bool
	reasoningOK     bool

	timeoutTotal  int
	timeoutIdle   int
	timeoutHeader int
}

// TimeoutCounts reports how many of the last calls failed on each timeout
// class. Retries happen inside one call, so the counts describe calls, not
// individual attempts.
type TimeoutCounts struct {
	Total  int
	Idle   int
	Header int
}

type Message struct {
	Role             string `json:"role"`
	Content          string `json:"content"`
	ReasoningContent string `json:"reasoning_content,omitempty"`
}

type Reply struct {
	Content        string
	Reasoning      string
	FinishReason   string
	Usage          *Usage
	TTFTMs         int64
	StreamFallback bool
}

type Usage struct {
	PromptTokens            int `json:"prompt_tokens"`
	CompletionTokens        int `json:"completion_tokens"`
	TotalTokens             int `json:"total_tokens"`
	CompletionTokensDetails struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`

	// Cache accounting. The same number is reported under different names by
	// different gateways; normalize() folds them into CachedTokens.
	CachedTokens          int `json:"cached_tokens,omitempty"`
	CacheWriteTokens      int `json:"cache_write_tokens,omitempty"`
	PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens,omitempty"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens,omitempty"`
	PromptTokensDetails   struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

func (u *Usage) normalize() {
	if u == nil {
		return
	}
	if u.CachedTokens == 0 {
		switch {
		case u.PromptTokensDetails.CachedTokens > 0:
			u.CachedTokens = u.PromptTokensDetails.CachedTokens
		case u.PromptCacheHitTokens > 0:
			u.CachedTokens = u.PromptCacheHitTokens
		}
	}
}

func (u *Usage) add(other *Usage) {
	if u == nil || other == nil {
		return
	}
	u.PromptTokens += other.PromptTokens
	u.CompletionTokens += other.CompletionTokens
	u.TotalTokens += other.TotalTokens
	u.CompletionTokensDetails.ReasoningTokens += other.CompletionTokensDetails.ReasoningTokens
	u.CachedTokens += other.CachedTokens
	u.CacheWriteTokens += other.CacheWriteTokens
	u.PromptCacheHitTokens += other.PromptCacheHitTokens
	u.PromptCacheMissTokens += other.PromptCacheMissTokens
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
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = 600
	}
	if cfg.HeaderTimeoutSeconds == 0 {
		cfg.HeaderTimeoutSeconds = 60
	}
	if cfg.HeaderTimeoutSeconds < 0 {
		cfg.HeaderTimeoutSeconds = 0
	}
	if cfg.IdleTimeoutSeconds == 0 {
		cfg.IdleTimeoutSeconds = 45
	}
	if cfg.IdleTimeoutSeconds < 0 {
		cfg.IdleTimeoutSeconds = 0
	}
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = 3
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.RetryBaseMs <= 0 {
		cfg.RetryBaseMs = 500
	}

	headerTimeout := time.Duration(cfg.HeaderTimeoutSeconds) * time.Second
	return &Client{
		cfg:             cfg,
		http:            &http.Client{Transport: transport(cfg, 0)},
		streamHTTP:      &http.Client{Transport: transport(cfg, headerTimeout)},
		streamOK:        true,
		streamOptionsOK: true,
		reasoningOK:     true,
	}
}

// SetReasoning swaps the dialect at runtime (used by the /think command).
func (c *Client) SetReasoning(rc config.ReasoningConfig) {
	c.cfg.Reasoning = config.NormalizeReasoning(rc)
	c.degraded = false
	c.reasoningOK = true
}

func (c *Client) Reasoning() config.ReasoningConfig {
	return c.cfg.Reasoning
}

// MaxTokens returns the current per-request output cap.
func (c *Client) MaxTokens() int { return c.cfg.MaxTokens }

// SetMaxTokens changes the per-request output cap (used by the agent to apply
// the configured window-derived limit and by compaction for a small summary).
func (c *Client) SetMaxTokens(n int) { c.cfg.MaxTokens = n }

// StreamEnabled reports whether streaming is configured for this client.
func (c *Client) StreamEnabled() bool { return c.cfg.Stream }

// SetStream toggles streaming, resetting the learned capability when enabled.
func (c *Client) SetStream(on bool) {
	c.cfg.Stream = on
	if on {
		c.streamOK = true
	}
}

// TakeStreamFallbacks returns how many requests fell back from streaming to
// non-streaming, and resets the counter.
func (c *Client) TakeStreamFallbacks() int {
	n := c.streamFallbacks
	c.streamFallbacks = 0
	return n
}

// TakeTimeouts returns timeout failures by class since the last call and
// resets the counters.
func (c *Client) TakeTimeouts() TimeoutCounts {
	counts := TimeoutCounts{
		Total:  c.timeoutTotal,
		Idle:   c.timeoutIdle,
		Header: c.timeoutHeader,
	}
	c.timeoutTotal = 0
	c.timeoutIdle = 0
	c.timeoutHeader = 0
	return counts
}

func (c *Client) recordTimeout(err error) {
	if err == nil {
		return
	}
	switch {
	case errors.Is(err, ErrTotalTimeout):
		c.timeoutTotal++
	case errors.Is(err, ErrIdleTimeout):
		c.timeoutIdle++
	case errors.Is(err, ErrHeaderTimeout):
		c.timeoutHeader++
	}
}

// ConsumeDegraded reports whether the last Chat had to drop reasoning because
// the endpoint answered with thinking only, and resets the flag.
func (c *Client) ConsumeDegraded() bool {
	degraded := c.degraded
	c.degraded = false
	return degraded
}

// TakeRetries returns how many extra requests the last Chat performed and
// resets the counter. It is used by the performance log only.
func (c *Client) TakeRetries() int {
	retries := c.retries
	c.retries = 0
	return retries
}

func (c *Client) totalTimeout() time.Duration {
	return time.Duration(c.cfg.TimeoutSeconds) * time.Second
}

func (c *Client) idleTimeout() time.Duration {
	return time.Duration(c.cfg.IdleTimeoutSeconds) * time.Second
}

func (c *Client) Chat(ctx context.Context, messages []Message) (Reply, error) {
	return c.chat(ctx, messages, ChatOptions{})
}

// ChatWithOptions performs one chat request with per-call overrides.
func (c *Client) ChatWithOptions(ctx context.Context, messages []Message, opts ChatOptions) (Reply, error) {
	return c.chat(ctx, messages, opts)
}

func (c *Client) chat(ctx context.Context, messages []Message, opts ChatOptions) (Reply, error) {
	total := c.totalTimeout()
	totalCtx, cancel := context.WithTimeout(ctx, total)
	defer cancel()
	start := time.Now()

	rc := c.cfg.Reasoning
	if opts.DisableReasoning {
		rc = config.ReasoningConfig{}
	}
	allowStream := !opts.DisableStream

	reply, err := c.chatWithRetry(totalCtx, messages, rc, allowStream, opts.MaxTokens, start)
	if err != nil {
		return Reply{}, c.finishErr(ctx, totalCtx, total, err)
	}
	if reply.Content != "" {
		return reply, nil
	}

	if reply.Reasoning != "" {
		// Thinking ate the whole budget or the endpoint rejects the field.
		// Try once without any reasoning field, then remember the downgrade
		// so later turns do not pay twice. Never retry on HTTP 4xx.
		if rc.Enabled() && rc.Effort != "off" {
			c.retries++
			fallback, fallbackErr := c.chatWithRetry(totalCtx, messages, config.ReasoningConfig{}, allowStream, opts.MaxTokens, start)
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
	c.retries++
	second, secondErr := c.chatWithRetry(totalCtx, messages, rc, allowStream, opts.MaxTokens, start)
	if secondErr != nil {
		return Reply{}, c.finishErr(ctx, totalCtx, total, secondErr)
	}
	if second.Content != "" {
		return second, nil
	}
	if second.Reasoning != "" {
		return Reply{}, ErrReasoningOnly
	}
	return Reply{}, ErrEmptyResponse
}

// finishErr maps the shared total deadline to a readable error while keeping
// HTTP and idle/header errors distinct for callers and tests.
func (c *Client) finishErr(parent, totalCtx context.Context, total time.Duration, err error) (out error) {
	if err == nil {
		return nil
	}
	defer func() { c.recordTimeout(out) }()
	if errors.Is(err, ErrTotalTimeout) || errors.Is(err, ErrIdleTimeout) || errors.Is(err, ErrHeaderTimeout) {
		return err
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		return err
	}
	if totalCtx.Err() == context.DeadlineExceeded && parent.Err() == nil {
		return fmt.Errorf("%w after %s", ErrTotalTimeout, total)
	}
	return err
}

func (c *Client) chatWithRetry(ctx context.Context, messages []Message, rc config.ReasoningConfig, allowStream bool, maxTokens int, start time.Time) (Reply, error) {
	useRC := rc
	if !c.reasoningOK {
		useRC = config.ReasoningConfig{}
	}
	retriesUsed := 0
	fallbackUsed := false
	for {
		stream := allowStream && c.cfg.Stream && c.streamOK
		streamOptions := stream && c.streamOptionsOK
		body, err := c.buildBody(messages, useRC, stream, streamOptions, maxTokens)
		if err != nil {
			return Reply{}, err
		}
		reply, err := c.chatOnce(ctx, body, stream, start)
		if err == nil {
			if reply.StreamFallback {
				if c.streamOK {
					c.streamOK = false
				}
				c.streamFallbacks++
				fallbackUsed = true
			}
			if fallbackUsed {
				reply.StreamFallback = true
			}
			return reply, nil
		}
		if reply.Content != "" || reply.Reasoning != "" {
			// Content already reached the caller; replaying would duplicate it.
			return reply, err
		}

		var httpErr *HTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusBadRequest {
			// Some gateways reject optional fields instead of ignoring them.
			// Drop one capability at a time and remember it for this session.
			if stream && streamOptions && c.streamOptionsOK {
				c.streamOptionsOK = false
				c.retries++
				continue
			}
			if stream && c.streamOK {
				c.streamOK = false
				c.streamFallbacks++
				fallbackUsed = true
				c.retries++
				continue
			}
			if useRC.Enabled() && c.reasoningOK {
				c.reasoningOK = false
				c.degraded = true
				useRC = config.ReasoningConfig{}
				c.retries++
				continue
			}
			return Reply{}, err
		}

		if stream && (errors.Is(err, ErrStreamParse) || errors.Is(err, ErrStreamTruncated) ||
			errors.Is(err, ErrStreamTooLarge) || errors.Is(err, ErrStreamLineTooLong)) {
			// A malformed stream before any content is safe to retry as a
			// normal non-streaming request.
			c.streamOK = false
			c.streamFallbacks++
			fallbackUsed = true
			c.retries++
			continue
		}

		if !isRetryable(err) || retriesUsed >= c.cfg.MaxRetries {
			return Reply{}, err
		}
		delay := retryDelay(err, retriesUsed+1, time.Duration(c.cfg.RetryBaseMs)*time.Millisecond)
		retriesUsed++
		c.retries++
		if err := sleepContext(ctx, delay); err != nil {
			return Reply{}, err
		}
	}
}

func (c *Client) chatOnce(ctx context.Context, body []byte, stream bool, start time.Time) (Reply, error) {
	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.cfg.BaseURL, bytes.NewReader(body))
	if err != nil {
		return Reply{}, err
	}
	c.addHeaders(req)

	client := c.http
	if stream {
		client = c.streamHTTP
	}
	resp, err := client.Do(req)
	if err != nil {
		if stream && strings.Contains(err.Error(), "timeout awaiting response headers") {
			return Reply{}, fmt.Errorf("%w: %v", ErrHeaderTimeout, err)
		}
		return Reply{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		httpErr := &HTTPError{
			StatusCode: resp.StatusCode,
			Status:     resp.Status,
			Body:       strings.TrimSpace(string(data)),
		}
		if delay, ok := parseRetryAfter(resp.Header.Get("Retry-After")); ok {
			httpErr.RetryAfter = delay
			httpErr.HasRetryAfter = true
		}
		return Reply{}, httpErr
	}

	var bodyReader io.Reader = resp.Body
	var idle *idleReader
	if d := c.idleTimeout(); d > 0 {
		// A streaming response should produce bytes promptly after headers.
		// A non-streaming server may wait until generation finishes before
		// sending anything, so its idle clock starts at the first byte.
		idle = newIdleReader(resp.Body, d, cancel, !stream)
		bodyReader = idle
		defer idle.Close()
	}

	if stream && isEventStream(resp.Header.Get("Content-Type")) {
		streamReader := newCappedReader(bodyReader, maxResponseBytes, ErrStreamTooLarge)
		reply, err := readSSE(reqCtx, streamReader, start, idle)
		if err != nil {
			return reply, mapReadErr(reqCtx, idle, err)
		}
		return reply, nil
	}

	reader := newCappedReader(bodyReader, maxResponseBytes, ErrResponseTooLarge)
	data, err := io.ReadAll(reader)
	if err != nil {
		return Reply{}, mapReadErr(reqCtx, idle, err)
	}
	reply, err := decodeChatReply(data, start)
	if err != nil {
		return Reply{}, err
	}
	if stream {
		// The gateway ignored stream=true and returned an ordinary JSON body.
		reply.StreamFallback = true
	}
	return reply, nil
}

func isEventStream(contentType string) bool {
	contentType = strings.ToLower(strings.TrimSpace(contentType))
	return contentType == "" || strings.HasPrefix(contentType, "text/event-stream")
}

func mapReadErr(ctx context.Context, idle *idleReader, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrIdleTimeout) {
		return err
	}
	if idle != nil && idle.Fired() {
		return ErrIdleTimeout
	}
	for _, terminal := range []error{
		ErrResponseTooLarge, ErrStreamTooLarge, ErrStreamLineTooLong,
		ErrStreamTruncated, ErrStreamParse, ErrToolArgumentsTooLarge,
	} {
		if errors.Is(err, terminal) {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func decodeChatReply(data []byte, start time.Time) (Reply, error) {
	var decoded chatResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return Reply{}, err
	}
	if decoded.Error != nil {
		return Reply{}, errors.New(decoded.Error.Message)
	}
	decoded.Usage.normalize()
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
	ttft := int64(0)
	if !start.IsZero() {
		ttft = time.Since(start).Milliseconds()
	}
	return Reply{
		Content:      content,
		Reasoning:    reasoning,
		FinishReason: choice.FinishReason,
		Usage:        decoded.Usage,
		TTFTMs:       ttft,
	}, nil
}

func (c *Client) buildBody(messages []Message, rc config.ReasoningConfig, stream, streamOptions bool, maxTokensOverride int) ([]byte, error) {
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
	if stream {
		body["stream"] = true
		if streamOptions {
			body["stream_options"] = map[string]any{"include_usage": true}
		}
	}
	maxTokens := c.cfg.MaxTokens
	if maxTokensOverride > 0 {
		maxTokens = maxTokensOverride
	}
	if maxTokens > 0 {
		existing, ok := body["max_tokens"].(int)
		if !ok || existing <= 0 || maxTokens < existing {
			body["max_tokens"] = maxTokens
		}
	}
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

func transport(cfg Config, headerTimeout time.Duration) http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	t.TLSHandshakeTimeout = 10 * time.Second
	t.ResponseHeaderTimeout = headerTimeout
	if cfg.CAFile != "" || cfg.InsecureSkipVerify {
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
	}
	return t
}

type cappedReader struct {
	r     io.Reader
	limit int64
	err   error
	n     int64
}

func newCappedReader(r io.Reader, limit int64, err error) *cappedReader {
	return &cappedReader{r: r, limit: limit, err: err}
}

func (c *cappedReader) Read(p []byte) (int, error) {
	if c.n >= c.limit {
		return 0, c.err
	}
	if remaining := c.limit - c.n; int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

type idleReader struct {
	r               io.Reader
	d               time.Duration
	cancel          context.CancelFunc
	startAfterFirst bool
	timer           *time.Timer
	started         bool
	closed          int32
	fired           int32
}

func newIdleReader(r io.Reader, d time.Duration, cancel context.CancelFunc, startAfterFirst bool) *idleReader {
	ir := &idleReader{r: r, d: d, cancel: cancel, startAfterFirst: startAfterFirst}
	if !startAfterFirst {
		ir.startTimer()
	}
	return ir
}

func (ir *idleReader) startTimer() {
	if ir.d <= 0 || ir.timer != nil {
		return
	}
	ir.timer = time.AfterFunc(ir.d, func() {
		if atomic.LoadInt32(&ir.closed) == 0 {
			atomic.StoreInt32(&ir.fired, 1)
			ir.cancel()
		}
	})
}

func (ir *idleReader) Read(p []byte) (int, error) {
	n, err := ir.r.Read(p)
	if n > 0 {
		if !ir.started {
			ir.started = true
			if ir.startAfterFirst {
				ir.startTimer()
			}
		}
		if ir.timer != nil {
			ir.timer.Reset(ir.d)
		}
	}
	if atomic.LoadInt32(&ir.fired) == 1 {
		return n, fmt.Errorf("%w after %s", ErrIdleTimeout, ir.d)
	}
	return n, err
}

func (ir *idleReader) Fired() bool {
	return atomic.LoadInt32(&ir.fired) == 1
}

func (ir *idleReader) Close() error {
	atomic.StoreInt32(&ir.closed, 1)
	if ir.timer != nil {
		ir.timer.Stop()
	}
	return nil
}
