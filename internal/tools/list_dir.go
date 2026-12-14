package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type listDirTool struct {
	rt *Runtime
}

type listDirArgs struct {
	Path          string `json:"path"`
	Depth         int    `json:"depth"`
	IncludeHidden bool   `json:"include_hidden"`
	MaxEntries    int    `json:"max_entries"`
}

func NewListDirTool(rt *Runtime) Tool {
	return &listDirTool{rt: rt}
}

func (t *listDirTool) Spec() Spec {
	return Spec{
		Name:        "list_dir",
		Description: "List directory entries. Skips .git, node_modules, and .agent by default.",
		Params: []Param{
			{Name: "path", Type: "string", Description: "Directory path. Defaults to the workspace."},
			{Name: "depth", Type: "integer", Description: "Recursion depth, 1-3. Default 1."},
			{Name: "include_hidden", Type: "boolean", Description: "Include dot files and directories. Default false."},
			{Name: "max_entries", Type: "integer", Description: "Maximum entries. Default 500."},
		},
	}
}

func (t *listDirTool) Run(ctx context.Context, raw json.RawMessage) Result {
	var args listDirArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult(fmt.Errorf("invalid arguments: %w", err))
	}
	if strings.TrimSpace(args.Path) == "" {
		args.Path = "."
	}
	abs, outside, trusted, err := t.rt.Resolve(args.Path)
	if err != nil {
		return errorResult(err)
	}
	if err := t.rt.AuthorizeRead(ctx, "list_dir", abs, outside, trusted); err != nil {
		return errorResult(err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return errorResult(err)
	}
	if !info.IsDir() {
		return Result{Content: fmt.Sprintf("f %s (%d bytes)", filepath.Base(abs), info.Size())}
	}
	depth := args.Depth
	if depth <= 0 {
		depth = 1
	}
	if depth > 3 {
		depth = 3
	}
	maxEntries := args.MaxEntries
	if maxEntries <= 0 {
		maxEntries = 500
	}
	if maxEntries > 2000 {
		maxEntries = 2000
	}

	type entry struct {
		rel   string
		isDir bool
		size  int64
	}
	var entries []entry
	err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == abs {
			return nil
		}
		rel, relErr := filepath.Rel(abs, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		currentDepth := strings.Count(rel, "/") + 1
		if d.IsDir() {
			if !args.IncludeHidden && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			switch strings.ToLower(d.Name()) {
			case ".git", "node_modules", ".agent", ".w7a", "$recycle.bin", "system volume information":
				return filepath.SkipDir
			}
			if currentDepth > depth {
				return filepath.SkipDir
			}
			entries = append(entries, entry{rel: rel + "/", isDir: true})
		} else {
			if !args.IncludeHidden && strings.HasPrefix(d.Name(), ".") {
				return nil
			}
			if currentDepth > depth {
				return nil
			}
			info, statErr := d.Info()
			var size int64
			if statErr == nil {
				size = info.Size()
			}
			entries = append(entries, entry{rel: rel, size: size})
		}
		if len(entries) >= maxEntries {
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return errorResult(err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].rel < entries[j].rel })
	var b strings.Builder
	fmt.Fprintf(&b, "directory: %s\n", abs)
	for _, e := range entries {
		if e.isDir {
			fmt.Fprintf(&b, "d %s\n", e.rel)
		} else {
			fmt.Fprintf(&b, "f %s (%d bytes)\n", e.rel, e.size)
		}
	}
	if len(entries) >= maxEntries {
		fmt.Fprintf(&b, "[entry limit reached at %d]\n", maxEntries)
	}
	if len(entries) == 0 {
		b.WriteString("[empty]\n")
	}
	return Result{Content: truncateRunes(b.String(), t.rt.Tools.MaxToolOutputChars)}
}
