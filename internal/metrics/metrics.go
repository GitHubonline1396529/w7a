// Package metrics writes opt-in performance events. It must stay out of the
// hot path: callers check Enabled before doing any formatting, and failures are
// ignored because losing a metrics line must never break a task.
package metrics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const perfEnv = "W7A_PERF"

// Enabled reports whether W7A_PERF is set to a truthy value.
func Enabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(perfEnv))) {
	case "", "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

// Append writes one JSON event to <baseDir>/.w7a/logs/perf.jsonl.
func Append(baseDir string, event any) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	dir := filepath.Join(baseDir, ".w7a", "logs")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(dir, "perf.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	data = append(data, '\n')
	_, err = file.Write(data)
	return err
}
