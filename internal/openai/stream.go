package openai

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	streamLineLimit = 1 << 20 // 1MB per SSE line
	// Kept for P2 native tool calls; arguments are accumulated separately and
	// capped before parsing.
	maxToolArguments = 1 << 20
)

type toolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function"`
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content          string          `json:"content"`
			ReasoningContent string          `json:"reasoning_content"`
			Reasoning        string          `json:"reasoning"`
			ToolCalls        []toolCallDelta `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage    `json:"usage"`
	Error *apiError `json:"error,omitempty"`
}

func readSSE(ctx context.Context, r io.Reader, start time.Time, idle *idleReader) (Reply, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), streamLineLimit)

	var content strings.Builder
	var reasoning strings.Builder
	var finish string
	var usage *Usage
	var firstTokenAt time.Time
	var dataLines []string
	toolArgs := 0
	sawDone := false

	current := func() Reply {
		reply := Reply{
			Content:      content.String(),
			Reasoning:    reasoning.String(),
			FinishReason: finish,
			Usage:        usage,
		}
		if !firstTokenAt.IsZero() && !start.IsZero() {
			reply.TTFTMs = firstTokenAt.Sub(start).Milliseconds()
		}
		return reply
	}

	handle := func() error {
		if len(dataLines) == 0 {
			return nil
		}
		payload := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = dataLines[:0]
		if payload == "" {
			return nil
		}
		if payload == "[DONE]" {
			sawDone = true
			return nil
		}
		var chunk streamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return fmt.Errorf("%w: %v", ErrStreamParse, err)
		}
		if chunk.Error != nil {
			return fmt.Errorf("%w: %s", ErrStreamParse, chunk.Error.Message)
		}
		if chunk.Usage != nil {
			chunk.Usage.normalize()
			usage = chunk.Usage
		}
		if len(chunk.Choices) == 0 {
			return nil
		}
		choice := chunk.Choices[0]
		if choice.FinishReason != "" {
			finish = choice.FinishReason
		}
		if text := choice.Delta.Content; text != "" {
			if firstTokenAt.IsZero() {
				firstTokenAt = time.Now()
			}
			content.WriteString(text)
		}
		if text := choice.Delta.ReasoningContent; text != "" {
			if firstTokenAt.IsZero() {
				firstTokenAt = time.Now()
			}
			reasoning.WriteString(text)
		} else if text := choice.Delta.Reasoning; text != "" {
			if firstTokenAt.IsZero() {
				firstTokenAt = time.Now()
			}
			reasoning.WriteString(text)
		}
		// Native tool-call deltas are accumulated only for the size cap; they
		// are not executed until P2 adds the native protocol.
		for _, call := range choice.Delta.ToolCalls {
			toolArgs += len(call.Function.Arguments)
			if toolArgs > maxToolArguments {
				return fmt.Errorf("%w: > %d bytes", ErrToolArgumentsTooLarge, maxToolArguments)
			}
		}
		return nil
	}

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if err := handle(); err != nil {
				return current(), err
			}
			if sawDone {
				break
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.HasPrefix(value, " ") {
			value = value[1:]
		}
		if field == "data" {
			dataLines = append(dataLines, value)
		}
	}
	if err := scanner.Err(); err != nil {
		return current(), classifyStreamErr(ctx, idle, err)
	}
	if !sawDone {
		if err := handle(); err != nil {
			return current(), err
		}
	}
	if !sawDone && finish == "" {
		return current(), fmt.Errorf("%w: missing [DONE] and finish_reason", ErrStreamTruncated)
	}

	rawContent := content.String()
	rawReasoning := reasoning.String()
	finalContent, inline := StripThinking(rawContent)
	finalReasoning := strings.TrimSpace(rawReasoning)
	if finalReasoning == "" {
		finalReasoning = inline
	}
	ttft := int64(0)
	if !firstTokenAt.IsZero() && !start.IsZero() {
		ttft = firstTokenAt.Sub(start).Milliseconds()
	}
	return Reply{
		Content:      finalContent,
		Reasoning:    finalReasoning,
		FinishReason: finish,
		Usage:        usage,
		TTFTMs:       ttft,
	}, nil
}

func classifyStreamErr(ctx context.Context, idle *idleReader, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrIdleTimeout) {
		return err
	}
	if idle != nil && idle.Fired() {
		return ErrIdleTimeout
	}
	for _, terminal := range []error{ErrStreamTooLarge, ErrStreamLineTooLong, ErrStreamParse, ErrStreamTruncated, ErrToolArgumentsTooLarge} {
		if errors.Is(err, terminal) {
			return err
		}
	}
	if strings.Contains(err.Error(), "token too long") {
		return ErrStreamLineTooLong
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %v", ErrStreamParse, err)
}
