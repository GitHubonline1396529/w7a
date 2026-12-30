package openai

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrIdleTimeout reports that the response stream went silent for longer
	// than the configured idle window.
	ErrIdleTimeout = errors.New("llm idle timeout")
	// ErrHeaderTimeout reports that no response headers arrived in time.
	ErrHeaderTimeout = errors.New("llm response header timeout")
	// ErrTotalTimeout reports that the whole request budget was exhausted.
	ErrTotalTimeout = errors.New("llm total timeout")
	// ErrResponseTooLarge reports a non-streaming response above the byte cap.
	ErrResponseTooLarge = errors.New("llm response too large")
	// ErrStreamTooLarge reports a streaming response above the byte cap.
	ErrStreamTooLarge = errors.New("llm stream too large")
	// ErrStreamLineTooLong reports an SSE line above the line buffer cap.
	ErrStreamLineTooLong = errors.New("llm stream line too long")
	// ErrStreamTruncated reports a stream that ended without [DONE] or a
	// finish_reason.
	ErrStreamTruncated = errors.New("llm stream truncated")
	// ErrStreamParse reports malformed SSE/JSON data.
	ErrStreamParse = errors.New("llm stream parse error")
	// ErrToolArgumentsTooLarge reports streamed tool-call arguments beyond the
	// per-stream safety cap.
	ErrToolArgumentsTooLarge = errors.New("llm streamed tool arguments too large")
)

// HTTPError is a non-2xx response from the chat endpoint. The agent only
// needs the status, a short body snippet, and Retry-After for backoff.
type HTTPError struct {
	StatusCode    int
	Status        string
	Body          string
	RetryAfter    time.Duration
	HasRetryAfter bool
}

func (e *HTTPError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("chat API status %d", e.StatusCode)
	}
	return fmt.Sprintf("chat API status %d: %s", e.StatusCode, e.Body)
}

// Retryable reports whether the endpoint said the request may succeed later.
func (e *HTTPError) Retryable() bool {
	if e == nil {
		return false
	}
	switch {
	case e.StatusCode == http.StatusRequestTimeout,
		e.StatusCode == http.StatusTooEarly,
		e.StatusCode == http.StatusTooManyRequests:
		return true
	case e.StatusCode >= 500 && e.StatusCode <= 599:
		return true
	default:
		return false
	}
}

func parseRetryAfter(value string) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds < 0 {
			seconds = 0
		}
		return time.Duration(seconds) * time.Second, true
	}
	if at, err := http.ParseTime(value); err == nil {
		d := time.Until(at)
		if d < 0 {
			d = 0
		}
		return d, true
	}
	return 0, false
}

func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	for _, terminal := range []error{
		ErrIdleTimeout, ErrHeaderTimeout, ErrTotalTimeout,
		ErrResponseTooLarge, ErrStreamTooLarge, ErrStreamLineTooLong,
		ErrStreamTruncated, ErrStreamParse, ErrToolArgumentsTooLarge,
	} {
		if errors.Is(err, terminal) {
			return false
		}
	}

	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.Retryable()
	}

	// Certificate failures never improve by retrying. Check these before
	// net.Error because *url.Error implements net.Error as well.
	var unknown x509.UnknownAuthorityError
	if errors.As(err, &unknown) {
		return false
	}
	var invalid x509.CertificateInvalidError
	if errors.As(err, &invalid) {
		return false
	}
	var hostname x509.HostnameError
	if errors.As(err, &hostname) {
		return false
	}
	var verify *tls.CertificateVerificationError
	if errors.As(err, &verify) {
		return false
	}

	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	// Any transport-level dial/read/write failure is a network error worth
	// retrying once the certificate/context cases above were ruled out.
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return netErr.Timeout() || netErr.Temporary()
	}
	return false
}

// retryDelay returns Retry-After when the server supplied it, otherwise an
// exponential backoff with +/-25% jitter. attempt starts at 1.
func retryDelay(err error, attempt int, base time.Duration) time.Duration {
	if base <= 0 {
		base = 500 * time.Millisecond
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) && httpErr.HasRetryAfter {
		d := httpErr.RetryAfter
		if d > 60*time.Second {
			d = 60 * time.Second
		}
		if d < 0 {
			d = 0
		}
		return d
	}
	if attempt < 1 {
		attempt = 1
	}
	d := base << uint(attempt-1)
	if d > 30*time.Second {
		d = 30 * time.Second
	} else if d <= 0 {
		d = base
	}
	jitter := 0.75 + rand.Float64()*0.5
	return time.Duration(float64(d) * jitter)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
