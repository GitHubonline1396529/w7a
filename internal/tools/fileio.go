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
		if info.Size() <= 0 {
			return nil, false, nil
		}
		data := make([]byte, info.Size())
		if _, err := io.ReadFull(file, data); err != nil {
			return nil, false, err
		}
		return data, false, nil
	}
	data := make([]byte, 0, maxBytes)
	buf := make([]byte, 32*1024)
	remaining := maxBytes
	for remaining > 0 {
		n := int64(len(buf))
		if n > remaining {
			n = remaining
		}
		read, readErr := file.Read(buf[:n])
		data = append(data, buf[:read]...)
		remaining -= int64(read)
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return nil, false, readErr
		}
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
	return truncateRunesSuffix(value, max, "\n... [output truncated]")
}

func truncateRunesSuffix(value string, max int, suffix string) string {
	if max <= 0 || utf8.RuneCountInString(value) <= max {
		return value
	}
	cut := 0
	n := 0
	for i := range value {
		if n == max {
			cut = i
			break
		}
		n++
	}
	if cut == 0 {
		return suffix
	}
	return value[:cut] + suffix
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
