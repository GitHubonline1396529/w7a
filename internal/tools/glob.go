package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type globTool struct {
	rt *Runtime
}

type globArgs struct {
	Pattern       string `json:"pattern"`
	Path          string `json:"path"`
	MaxResults    int    `json:"max_results"`
	IncludeHidden bool   `json:"include_hidden"`
}

func NewGlobTool(rt *Runtime) Tool {
	return &globTool{rt: rt}
}

func (t *globTool) Spec() Spec {
	return Spec{
		Name:        "glob",
		Description: "Find files by glob pattern. Supports **. Results are sorted by modification time (newest first).",
		Params: []Param{
			{Name: "pattern", Type: "string", Description: "Glob pattern, e.g. **/*.go or config/*.json.", Required: true},
			{Name: "path", Type: "string", Description: "Directory to search. Defaults to the workspace."},
			{Name: "max_results", Type: "integer", Description: "Maximum results. Default 200."},
			{Name: "include_hidden", Type: "boolean", Description: "Include dot files and directories."},
		},
	}
}

type globMatch struct {
	path    string
	modTime int64
	size    int64
}

func (t *globTool) Run(ctx context.Context, raw json.RawMessage) Result {
	var args globArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult(fmt.Errorf("invalid arguments: %w", err))
	}
	pattern := strings.TrimSpace(args.Pattern)
	if pattern == "" {
		return errorResult(fmt.Errorf("pattern is required"))
	}
	if strings.TrimSpace(args.Path) == "" {
		args.Path = "."
	}
	abs, outside, trusted, err := t.rt.Resolve(args.Path)
	if err != nil {
		return errorResult(err)
	}
	if err := t.rt.AuthorizeRead(ctx, "glob", abs, outside, trusted); err != nil {
		return errorResult(err)
	}
	maxResults := args.MaxResults
	if maxResults <= 0 {
		maxResults = 200
	}
	if maxResults > 1000 {
		maxResults = 1000
	}

	re, err := compileGlob(pattern)
	if err != nil {
		return errorResult(err)
	}
	basenameOnly := !strings.Contains(filepath.ToSlash(pattern), "/")
	var matches []globMatch
	_ = filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == abs {
			return nil
		}
		if d.IsDir() {
			if !args.IncludeHidden && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			switch strings.ToLower(d.Name()) {
			case ".git", "node_modules", ".agent", ".w7a", "$recycle.bin", "system volume information":
				return filepath.SkipDir
			}
			return nil
		}
		if !args.IncludeHidden && strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, relErr := filepath.Rel(abs, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		candidate := rel
		if basenameOnly {
			candidate = d.Name()
		}
		if !re.MatchString(candidate) {
			return nil
		}
		info, statErr := d.Info()
		var size int64
		var modTime int64
		if statErr == nil {
			size = info.Size()
			modTime = info.ModTime().UnixNano()
		}
		matches = append(matches, globMatch{path: rel, size: size, modTime: modTime})
		return nil
	})
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].modTime != matches[j].modTime {
			return matches[i].modTime > matches[j].modTime
		}
		return matches[i].path < matches[j].path
	})
	if len(matches) > maxResults {
		matches = matches[:maxResults]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "root: %s\npattern: %s\n", abs, pattern)
	for _, match := range matches {
		fmt.Fprintf(&b, "%s (%d bytes)\n", match.path, match.size)
	}
	if len(matches) == 0 {
		b.WriteString("[no matches]\n")
	} else if len(matches) >= maxResults {
		fmt.Fprintf(&b, "[result limit reached at %d]\n", maxResults)
	}
	return Result{Content: truncateRunes(b.String(), t.rt.Tools.MaxToolOutputChars)}
}

func compileGlob(pattern string) (*regexp.Regexp, error) {
	pattern = filepath.ToSlash(strings.TrimSpace(pattern))
	if pattern == "" {
		return nil, fmt.Errorf("pattern is required")
	}
	var b strings.Builder
	b.WriteString("(?i)^")
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		switch ch {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				if i+2 < len(pattern) && pattern[i+2] == '/' {
					b.WriteString("(?:.*/)?")
					i += 2
				} else {
					b.WriteString(".*")
					i++
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '.', '+', '(', ')', '|', '^', '$', '{', '}', '[', ']', '\\':
			b.WriteByte('\\')
			b.WriteByte(ch)
		default:
			b.WriteByte(ch)
		}
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}
