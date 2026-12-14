package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"w7a/internal/platform"
)

type writeFileTool struct {
	rt *Runtime
}

type writeFileArgs struct {
	Path       string `json:"path"`
	Content    string `json:"content"`
	Mode       string `json:"mode"`
	Encoding   string `json:"encoding"`
	CreateDirs *bool  `json:"create_dirs"`
}

func NewWriteFileTool(rt *Runtime) Tool {
	return &writeFileTool{rt: rt}
}

func (t *writeFileTool) Spec() Spec {
	return Spec{
		Name:        "write_file",
		Description: "Create, overwrite, or append a text file. Creates parent directories by default. Existing files are backed up before overwrite.",
		Params: []Param{
			{Name: "path", Type: "string", Description: "File path. Relative paths resolve from the workspace.", Required: true},
			{Name: "content", Type: "string", Description: "UTF-8 text content to write.", Required: true},
			{Name: "mode", Type: "string", Description: "create, overwrite (default), or append."},
			{Name: "encoding", Type: "string", Description: "auto (preserve existing), utf-8, utf-8-bom, utf-16le, utf-16be, gbk."},
			{Name: "create_dirs", Type: "boolean", Description: "Create missing parent directories. Default true."},
		},
	}
}

func (t *writeFileTool) Run(ctx context.Context, raw json.RawMessage) Result {
	var args writeFileArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult(fmt.Errorf("invalid arguments: %w", err))
	}
	if strings.TrimSpace(args.Path) == "" {
		return errorResult(fmt.Errorf("path is required"))
	}
	mode := strings.ToLower(strings.TrimSpace(args.Mode))
	if mode == "" {
		mode = "overwrite"
	}
	if mode != "create" && mode != "overwrite" && mode != "append" {
		return errorResult(fmt.Errorf("mode must be create, overwrite, or append"))
	}
	abs, outside, _, err := t.rt.Resolve(args.Path)
	if err != nil {
		return errorResult(err)
	}
	if err := t.rt.ValidateWritePath(abs); err != nil {
		return errorResult(err)
	}

	info, statErr := os.Stat(abs)
	exists := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return errorResult(statErr)
	}
	if exists && info.IsDir() {
		return errorResult(fmt.Errorf("path is a directory: %s", abs))
	}
	if exists && mode == "create" {
		return errorResult(fmt.Errorf("file already exists: %s", abs))
	}

	createDirs := true
	if args.CreateDirs != nil {
		createDirs = *args.CreateDirs
	}
	if createDirs {
		if err := ensureParent(abs); err != nil {
			return errorResult(err)
		}
	} else if parentInfo, err := os.Stat(filepath.Dir(abs)); err != nil || !parentInfo.IsDir() {
		return errorResult(fmt.Errorf("parent directory does not exist: %s", filepath.Dir(abs)))
	}

	content := args.Content
	var backup Backup
	var backupNote string
	encoding := platform.NormalizeEncoding(args.Encoding)
	if encoding == "" {
		encoding = platform.EncodingAuto
	}

	if exists {
		if t.rt.Tools.RequireReadBeforeWrite {
			stamp, ok := t.rt.ReadStamp(abs)
			if !ok {
				return errorResult(fmt.Errorf("read the file before writing it: %s", abs))
			}
			if stamp.Size != info.Size() || !stamp.ModTime.Equal(info.ModTime()) {
				return errorResult(fmt.Errorf("file changed since it was last read: %s", abs))
			}
		}
		if mode == "append" && info.Size() > t.rt.Tools.MaxWriteBytes {
			return errorResult(fmt.Errorf("file is too large to append safely: %d bytes", info.Size()))
		}
		existingText, existingEncoding, readErr := readTextForWrite(abs, platform.EncodingAuto, t.rt.Tools.MaxWriteBytes)
		if readErr != nil {
			return errorResult(readErr)
		}
		if encoding == platform.EncodingAuto {
			if recorded, ok := t.rt.EncodingFor(abs); ok {
				encoding = recorded
			} else {
				encoding = existingEncoding
			}
		}
		if mode == "append" {
			content = existingText + content
		}
		eol := detectEOL(existingText)
		if eol == "\r\n" {
			content = normalizeEOL(content, eol)
		}
	} else if encoding == platform.EncodingAuto {
		encoding = t.rt.NewFileEncoding()
	}

	encoded, err := platform.Encode(content, encoding)
	if err != nil {
		return errorResult(err)
	}
	if int64(len(encoded)) > t.rt.Tools.MaxWriteBytes {
		return errorResult(fmt.Errorf("content is too large (%d bytes, limit %d)", len(encoded), t.rt.Tools.MaxWriteBytes))
	}

	detail := fmt.Sprintf("mode: %s\nencoding: %s\nbytes: %d", mode, encoding, len(encoded))
	if len(content) > 0 {
		detail += "\npreview:\n" + truncateLine(content, 400)
	}
	canBackup := exists && (t.rt.Tools.BackupMaxBytes <= 0 || info.Size() <= t.rt.Tools.BackupMaxBytes)
	if err := t.rt.AuthorizeWrite(ctx, "write_file", abs, outside, canBackup, detail); err != nil {
		return errorResult(err)
	}
	if exists {
		backup, err = t.rt.SaveBackup(abs)
		if errors.Is(err, ErrBackupTooLarge) {
			backupNote = "backup skipped: file is too large"
		} else if err != nil {
			return errorResult(err)
		}
	}

	perm := os.FileMode(0644)
	if exists {
		perm = info.Mode().Perm()
	}
	if err := writeFileAtomic(abs, encoded, perm); err != nil {
		return errorResult(err)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "wrote %s\nmode: %s\nencoding: %s\nbytes: %d\nlines: %d", abs, mode, encoding, len(encoded), countLines(content))
	if backup.Path != "" {
		fmt.Fprintf(&b, "\nbackup: %s", backup.Path)
	}
	if backupNote != "" {
		b.WriteString("\n" + backupNote)
	}
	return Result{Content: b.String()}
}
