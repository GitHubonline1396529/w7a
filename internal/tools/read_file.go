package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"w7a/internal/platform"
)

type readFileTool struct {
	rt *Runtime
}

type readFileArgs struct {
	Path     string `json:"path"`
	Offset   int    `json:"offset"`
	Limit    int    `json:"limit"`
	Encoding string `json:"encoding"`
}

func NewReadFileTool(rt *Runtime) Tool {
	return &readFileTool{rt: rt}
}

func (t *readFileTool) Spec() Spec {
	return Spec{
		Name:        "read_file",
		Description: "Read a text file with line numbers. Supports offset/limit. Binary files are rejected.",
		Params: []Param{
			{Name: "path", Type: "string", Description: "File path. Relative paths resolve from the workspace.", Required: true},
			{Name: "offset", Type: "integer", Description: "1-based starting line. Default 1."},
			{Name: "limit", Type: "integer", Description: "Maximum lines to return. Default 2000."},
			{Name: "encoding", Type: "string", Description: "auto, utf-8, utf-8-bom, utf-16le, utf-16be, gbk."},
		},
	}
}

func (t *readFileTool) Run(ctx context.Context, raw json.RawMessage) Result {
	var args readFileArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult(fmt.Errorf("invalid arguments: %w", err))
	}
	if strings.TrimSpace(args.Path) == "" {
		return errorResult(fmt.Errorf("path is required"))
	}
	abs, outside, trusted, err := t.rt.Resolve(args.Path)
	if err != nil {
		return errorResult(err)
	}
	if err := t.rt.AuthorizeRead(ctx, "read_file", abs, outside, trusted); err != nil {
		return errorResult(err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return errorResult(err)
	}
	if info.IsDir() {
		return errorResult(fmt.Errorf("path is a directory, not a file: %s", abs))
	}

	requested := args.Encoding
	if strings.TrimSpace(requested) == "" {
		requested = t.rt.DefaultReadEncoding()
	}
	text, encoding, truncated, err := decodeFile(abs, requested, t.rt.Tools.MaxReadBytes)
	if err != nil {
		return errorResult(err)
	}
	if platform.LooksBinary(text) {
		return errorResult(fmt.Errorf("refusing to read binary file: %s", abs))
	}
	t.rt.RecordRead(abs, encoding, info)

	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	total := len(lines)
	if total == 0 {
		return Result{Content: fmt.Sprintf("<file path=%q encoding=%q empty=\"true\">\n[empty file]\n</file>", abs, encoding)}
	}

	offset := args.Offset
	if offset <= 0 {
		offset = 1
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 2000
	}
	if limit > 5000 {
		limit = 5000
	}
	if offset > total && total > 0 {
		return errorResult(fmt.Errorf("offset %d is beyond the file (%d lines)", offset, total))
	}
	start := offset - 1
	if start < 0 {
		start = 0
	}
	end := start + limit
	if end > total {
		end = total
	}

	budget := t.rt.Tools.MaxReadChars
	if budget <= 0 {
		budget = 24000
	}
	reserve := 320
	if budget <= reserve {
		reserve = 0
	}

	var body strings.Builder
	printed := 0
	lastLine := start
	for i := start; i < end; i++ {
		line := strings.TrimSuffix(lines[i], "\r")
		line = truncateLine(line, 2000)
		entry := fmt.Sprintf("%6d|%s\n", i+1, line)
		if budget > 0 && body.Len()+len(entry) > budget-reserve {
			if printed == 0 {
				entry = truncateRunesSuffix(entry, budget-reserve, "... [line truncated]\n")
				body.WriteString(entry)
				printed++
				lastLine = i
			}
			break
		}
		body.WriteString(entry)
		printed++
		lastLine = i
	}

	lastOffset := offset
	if printed > 0 {
		lastOffset = lastLine + 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<file path=%q encoding=%q lines=\"%d-%d/%d\">\n", abs, encoding, offset, lastOffset, total)
	b.WriteString(body.String())
	b.WriteString("</file>")
	if truncated {
		b.WriteString("\n[file was truncated while reading; use a smaller offset/limit or grep]")
	}
	nextOffset := lastLine + 2
	if printed == 0 {
		nextOffset = offset
	}
	if nextOffset <= total {
		fmt.Fprintf(&b, "\n[more lines available; continue with offset=%d]", nextOffset)
	}
	return Result{Content: b.String(), Truncated: nextOffset <= total || truncated}
}

func truncateLine(line string, max int) string {
	return truncateRunesSuffix(line, max, "... [line truncated]")
}
