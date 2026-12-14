package tools

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrBackupTooLarge = errors.New("file is too large to back up")

type BackupStore struct {
	Dir      string
	Limit    int
	MaxBytes int64
	mu       sync.Mutex
}

type Backup struct {
	Original string
	Path     string
	Created  time.Time
}

func NewBackupStore(dir string, limit int, maxBytes int64) *BackupStore {
	return &BackupStore{Dir: dir, Limit: limit, MaxBytes: maxBytes}
}

func (b *BackupStore) Save(path string) (Backup, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Backup{}, nil
		}
		return Backup{}, err
	}
	if info.IsDir() {
		return Backup{}, fmt.Errorf("cannot back up a directory: %s", path)
	}
	if b.MaxBytes > 0 && info.Size() > b.MaxBytes {
		return Backup{}, ErrBackupTooLarge
	}
	if err := os.MkdirAll(b.Dir, 0755); err != nil {
		return Backup{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	stamp := time.Now().Format("20060102-150405.000000")
	base := sanitizeName(filepath.Base(path))
	backupPath := filepath.Join(b.Dir, stamp+"-"+base)
	for i := 1; ; i++ {
		if _, err := os.Stat(backupPath); errors.Is(err, os.ErrNotExist) {
			break
		}
		backupPath = filepath.Join(b.Dir, fmt.Sprintf("%s-%d-%s", stamp, i, base))
	}
	if err := copyFile(path, backupPath); err != nil {
		return Backup{}, err
	}
	b.pruneLocked()
	return Backup{Original: path, Path: backupPath, Created: time.Now()}, nil
}

func (b *BackupStore) pruneLocked() {
	if b.Limit <= 0 {
		return
	}
	entries, err := os.ReadDir(b.Dir)
	if err != nil {
		return
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	if len(names) <= b.Limit {
		return
	}
	sort.Strings(names)
	for _, name := range names[:len(names)-b.Limit] {
		_ = os.Remove(filepath.Join(b.Dir, name))
	}
}

func copyFile(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func sanitizeName(name string) string {
	replacer := strings.NewReplacer(`\`, "_", "/", "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_")
	return replacer.Replace(name)
}
