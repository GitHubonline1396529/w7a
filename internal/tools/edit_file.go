package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"w7a/internal/platform"
)

type editFileTool struct {
	rt *Runtime
}

type editFileArgs struct {
	Path       string `json:"path"`
	OldString  string `json:"old_string"`
	NewString  string `json:"new_string"`
	ReplaceAll bool   `json:"replace_all"`
	Encoding   string `json:"encoding"`
}

func NewEditFileTool(rt *Runtime) Tool {
	return &editFileTool{rt: rt}
}

func (t *editFileTool) Spec() Spec {
	return Spec{
		Name:        "edit_file",
		Description: "Replace exact text in an existing file. By default old_string must match exactly once. A backup is created before writing.",
		Params: []Param{
			{Name: "path", Type: "string", Description: "File path. Relative paths resolve from the workspace.", Required: true},
			{Name: "old_string", Type: "string", Description: "Exact text to replace. Must be unique unless replace_all is true.", Required: true},
			{Name: "new_string", Type: "string", Description: "Replacement text.", Required: true},
			{Name: "replace_all", Type: "boolean", Description: "Replace every occurrence. Default false."},
			{Name: "encoding", Type: "string", Description: "auto (preserve), utf-8, utf-8-bom, utf-16le, utf-16be, gbk."},
		},
	}
}

func (t *editFileTool) Run(ctx context.Context, raw json.RawMessage) Result {
	var args editFileArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult(fmt.Errorf("invalid arguments: %w", err))
	}
	if strings.TrimSpace(args.Path) == "" {
		return errorResult(fmt.Errorf("path is required"))
	}
	if args.OldString == "" {
		return errorResult(fmt.Errorf("old_string is required"))
	}
	abs, outside, _, err := t.rt.Resolve(args.Path)
	if err != nil {
		return errorResult(err)
	}
	if err := t.rt.ValidateWritePath(abs); err != nil {
		return errorResult(err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errorResult(fmt.Errorf("file does not exist: %s", abs))
		}
		return errorResult(err)
	}
	if info.IsDir() {
		return errorResult(fmt.Errorf("path is a directory: %s", abs))
	}
	if info.Size() > t.rt.Tools.MaxWriteBytes {
		return errorResult(fmt.Errorf("file is too large to edit safely: %d bytes (limit %d)", info.Size(), t.rt.Tools.MaxWriteBytes))
	}

	text, detectedEncoding, err := readTextForWrite(abs, platform.EncodingAuto, t.rt.Tools.MaxWriteBytes)
	if err != nil {
		return errorResult(err)
	}
	encoding := platform.NormalizeEncoding(args.Encoding)
	if encoding == platform.EncodingAuto {
		if recorded, ok := t.rt.EncodingFor(abs); ok {
			encoding = recorded
		} else {
			encoding = detectedEncoding
		}
	}
	eol := detectEOL(text)
	matchText := normalizeEOL(text, "\n")
	oldString := normalizeEOL(args.OldString, "\n")
	newString := normalizeEOL(args.NewString, "\n")
	count := strings.Count(matchText, oldString)
	if count == 0 {
		return errorResult(fmt.Errorf("old_string not found in %s", abs))
	}
	if count > 1 && !args.ReplaceAll {
		return errorResult(fmt.Errorf("old_string matched %d times; include more context or set replace_all=true", count))
	}
	updated := strings.ReplaceAll(matchText, oldString, newString)
	if eol != "" {
		updated = normalizeEOL(updated, eol)
	}
	encoded, err := platform.Encode(updated, encoding)
	if err != nil {
		return errorResult(err)
	}
	if int64(len(encoded)) > t.rt.Tools.MaxWriteBytes {
		return errorResult(fmt.Errorf("edited file is too large (%d bytes)", len(encoded)))
	}

	line := 1
	if idx := strings.Index(matchText, oldString); idx >= 0 {
		line = strings.Count(matchText[:idx], "\n") + 1
	}
	detail := fmt.Sprintf("file: %s\nline: %d\nreplacements: %d\nold: %s\nnew: %s",
		abs, line, count, truncateLine(firstLine(args.OldString), 200), truncateLine(firstLine(args.NewString), 200))
	canBackup := t.rt.Tools.BackupMaxBytes <= 0 || info.Size() <= t.rt.Tools.BackupMaxBytes
	if err := t.rt.AuthorizeWrite(ctx, "edit_file", abs, outside, canBackup, detail); err != nil {
		return errorResult(err)
	}
	backup, backupErr := t.rt.SaveBackup(abs)
	backupNote := ""
	if errors.Is(backupErr, ErrBackupTooLarge) {
		backupNote = "backup skipped: file is too large"
	} else if backupErr != nil {
		return errorResult(backupErr)
	}
	if err := writeFileAtomic(abs, encoded, info.Mode().Perm()); err != nil {
		return errorResult(err)
	}

	replaced := count
	if !args.ReplaceAll {
		replaced = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "edited %s\nreplacements: %d\nline: %d\nencoding: %s", abs, replaced, line, encoding)
	if backup.Path != "" {
		fmt.Fprintf(&b, "\nbackup: %s", backup.Path)
	}
	if backupNote != "" {
		b.WriteString("\n" + backupNote)
	}
	return Result{Content: b.String()}
}

func firstLine(value string) string {
	if idx := strings.IndexAny(value, "\r\n"); idx >= 0 {
		return value[:idx]
	}
	return value
}
