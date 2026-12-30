package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"w7a/internal/platform"
)

const (
	grepMaxFiles    = 5000
	grepMaxBytes    = 32 << 20
	grepMaxFileSize = 2 << 20
	grepMaxDuration = 3 * time.Second
)

type grepTool struct {
	rt *Runtime
}

type grepArgs struct {
	Pattern       string `json:"pattern"`
	Path          string `json:"path"`
	Include       string `json:"include"`
	Literal       bool   `json:"literal"`
	CaseSensitive bool   `json:"case_sensitive"`
	Context       int    `json:"context"`
	MaxResults    int    `json:"max_results"`
}

func NewGrepTool(rt *Runtime) Tool {
	return &grepTool{rt: rt}
}

func (t *grepTool) Spec() Spec {
	return Spec{
		Name:        "grep",
		Description: "Search text files by regular expression or literal text. Returns path:line: text.",
		Params: []Param{
			{Name: "pattern", Type: "string", Description: "Text or regular expression to search.", Required: true},
			{Name: "path", Type: "string", Description: "Directory to search. Defaults to the workspace."},
			{Name: "include", Type: "string", Description: "File name glob, e.g. *.go or *.txt."},
			{Name: "literal", Type: "boolean", Description: "Treat pattern as literal text. Default false."},
			{Name: "case_sensitive", Type: "boolean", Description: "Case-sensitive search. Default false."},
			{Name: "context", Type: "integer", Description: "Context lines before/after each match, 0-3."},
			{Name: "max_results", Type: "integer", Description: "Maximum matches. Default 100."},
		},
	}
}

func (t *grepTool) Run(ctx context.Context, raw json.RawMessage) Result {
	var args grepArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult(fmt.Errorf("invalid arguments: %w", err))
	}
	pattern := args.Pattern
	if pattern == "" {
		return errorResult(fmt.Errorf("pattern is required"))
	}

	literalText := ""
	var re *regexp.Regexp
	var err error
	if args.Literal && args.CaseSensitive {
		literalText = pattern
	} else {
		if args.Literal {
			pattern = regexp.QuoteMeta(pattern)
		}
		if !args.CaseSensitive {
			pattern = "(?i)" + pattern
		}
		re, err = regexp.Compile(pattern)
		if err != nil {
			return errorResult(fmt.Errorf("invalid pattern: %w", err))
		}
	}

	if strings.TrimSpace(args.Path) == "" {
		args.Path = "."
	}
	abs, outside, trusted, err := t.rt.Resolve(args.Path)
	if err != nil {
		return errorResult(err)
	}
	if err := t.rt.AuthorizeRead(ctx, "grep", abs, outside, trusted); err != nil {
		return errorResult(err)
	}

	maxResults := args.MaxResults
	if maxResults <= 0 {
		maxResults = t.rt.Tools.MaxSearchResults
	}
	if maxResults <= 0 {
		maxResults = 100
	}
	if maxResults > 1000 {
		maxResults = 1000
	}
	contextLines := args.Context
	if contextLines < 0 {
		contextLines = 0
	}
	if contextLines > 3 {
		contextLines = 3
	}

	var b strings.Builder
	b.Grow(4096)
	matches := 0
	files := 0
	entries := 0
	var bytesRead int64
	limitReached := false
	scanStopped := ""
	deadline := time.Now().Add(grepMaxDuration)

	_ = filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if ctx.Err() != nil {
			scanStopped = "canceled"
			return filepath.SkipAll
		}
		if entries > 0 && (entries >= grepMaxFiles || time.Now().After(deadline) || bytesRead >= grepMaxBytes) {
			scanStopped = "scan budget reached"
			return filepath.SkipAll
		}
		if path == abs {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			switch strings.ToLower(d.Name()) {
			case ".git", "node_modules", "vendor", "dist", "build", "target",
				"__pycache__", ".agent", ".w7a", "$recycle.bin", "system volume information":
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		if args.Include != "" {
			matched, matchErr := filepath.Match(args.Include, d.Name())
			if matchErr != nil || !matched {
				return nil
			}
		} else if !isProbablyTextFile(d.Name()) {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil || info.Size() > grepMaxFileSize {
			return nil
		}
		entries++
		data, readErr := os.ReadFile(path)
		if readErr != nil || len(data) == 0 {
			return nil
		}
		bytesRead += int64(len(data))
		if bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		text, _, decodeErr := platform.Decode(data)
		if decodeErr != nil || platform.LooksBinary(text) {
			return nil
		}
		lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
		fileMatched := false
		for i, line := range lines {
			line = strings.TrimSuffix(line, "\r")
			matched := false
			if literalText != "" {
				matched = strings.Contains(line, literalText)
			} else {
				matched = re.MatchString(line)
			}
			if !matched {
				continue
			}
			matches++
			fileMatched = true
			rel, relErr := filepath.Rel(abs, path)
			if relErr != nil {
				rel = path
			}
			rel = filepath.ToSlash(rel)
			start := i - contextLines
			if start < 0 {
				start = 0
			}
			end := i + contextLines
			if end >= len(lines) {
				end = len(lines) - 1
			}
			for j := start; j <= end; j++ {
				prefix := "  "
				if j == i {
					prefix = ""
				}
				fmt.Fprintf(&b, "%s:%d:%s %s\n", rel, j+1, prefix, truncateLine(lines[j], 500))
			}
			if matches >= maxResults {
				limitReached = true
				break
			}
		}
		if fileMatched {
			files++
		}
		if limitReached {
			return filepath.SkipAll
		}
		return nil
	})

	if matches == 0 {
		content := fmt.Sprintf("no matches for %q under %s", args.Pattern, abs)
		if scanStopped != "" {
			content += "\n[" + scanStopped + "]"
		}
		return Result{Content: content}
	}
	header := fmt.Sprintf("root: %s\npattern: %s\nmatches: %d in %d files\n", abs, args.Pattern, matches, files)
	content := header + b.String()
	if limitReached {
		content += fmt.Sprintf("[result limit reached at %d]\n", maxResults)
	}
	if scanStopped != "" {
		content += "[" + scanStopped + "]\n"
	}
	return Result{Content: content, Truncated: scanStopped != "" || limitReached}
}

func isProbablyTextFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".go", ".py", ".js", ".ts", ".tsx", ".jsx", ".c", ".h", ".cpp", ".hpp", ".cs",
		".java", ".kt", ".rs", ".rb", ".php", ".swift", ".m", ".mm", ".sh", ".bat", ".cmd",
		".ps1", ".sql", ".json", ".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf", ".md",
		".txt", ".html", ".htm", ".css", ".scss", ".less", ".xml", ".vue", ".svelte",
		".mod", ".sum", ".gradle", ".properties", ".log", ".csv", ".gitignore", ".env":
		return true
	}
	return ext == ""
}
