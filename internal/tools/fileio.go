package tools

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"w7a/internal/platform"
)

func readFileLimited(path string, maxBytes int64) ([]byte, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, false, err
	}
	if maxBytes <= 0 || info.Size() <= maxBytes {
		data, err := io.ReadAll(file)
		return data, false, err
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes))
	if err != nil {
		return nil, false, err
	}
	return trimIncompleteUTF8(data), true, nil
}

func trimIncompleteUTF8(data []byte) []byte {
	if utf8.Valid(data) {
		return data
	}
	for i := 1; i <= 3 && i < len(data); i++ {
		if utf8.Valid(data[:len(data)-i]) {
			return data[:len(data)-i]
		}
	}
	return data
}

func decodeFile(path, requestedEncoding string, maxBytes int64) (text, encoding string, truncated bool, err error) {
	data, truncated, err := readFileLimited(path, maxBytes)
	if err != nil {
		return "", "", false, err
	}
	encoding = platform.NormalizeEncoding(requestedEncoding)
	if encoding == platform.EncodingAuto {
		text, encoding, err = platform.Decode(data)
	} else {
		text, encoding, err = platform.DecodeWithEncoding(data, encoding)
	}
	return text, encoding, truncated, err
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".agent-write-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(perm); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}

func readTextForWrite(path, requestedEncoding string, maxBytes int64) (text, encoding string, err error) {
	text, encoding, _, err = decodeFile(path, requestedEncoding, maxBytes)
	return
}

func detectEOL(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	if strings.Contains(text, "\n") {
		return "\n"
	}
	return ""
}

func normalizeEOL(text, eol string) string {
	if eol == "" {
		return text
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if eol == "\r\n" {
		return strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}

func truncateRunes(value string, max int) string {
	if max <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "\n... [output truncated]"
}

func countLines(text string) int {
	if text == "" {
		return 0
	}
	count := 1
	for _, r := range text {
		if r == '\n' {
			count++
		}
	}
	return count
}

func ensureParent(path string) error {
	parent := filepath.Dir(path)
	info, err := os.Stat(parent)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("parent is not a directory: %s", parent)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.MkdirAll(parent, 0755)
}
