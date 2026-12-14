package tools

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"w7a/internal/platform"
	"w7a/internal/safety"
)

type shellTool struct {
	rt *Runtime
}

type shellArgs struct {
	Command        string `json:"command"`
	CWD            string `json:"cwd"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

func NewShellTool(rt *Runtime) Tool {
	return &shellTool{rt: rt}
}

func (t *shellTool) Spec() Spec {
	return Spec{
		Name:        "run_command",
		Description: "Run a local command with PowerShell 2.0 by default. High-risk commands require confirmation.",
		Params: []Param{
			{Name: "command", Type: "string", Description: "Command to execute.", Required: true},
			{Name: "cwd", Type: "string", Description: "Working directory. Defaults to the workspace."},
			{Name: "timeout_seconds", Type: "integer", Description: "Timeout in seconds. Default 60, max 300."},
		},
	}
}

func (t *shellTool) Run(ctx context.Context, raw json.RawMessage) Result {
	var args shellArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult(fmt.Errorf("invalid arguments: %w", err))
	}
	command := strings.TrimSpace(args.Command)
	if command == "" {
		return errorResult(fmt.Errorf("command is required"))
	}
	if !t.rt.Command.Enabled {
		return errorResult(fmt.Errorf("command execution is disabled"))
	}

	cwd := t.rt.Workspace
	if strings.TrimSpace(args.CWD) != "" {
		resolved, outside, _, err := t.rt.Resolve(args.CWD)
		if err != nil {
			return errorResult(err)
		}
		cwd = resolved
		if outside {
			if err := t.rt.confirm(ConfirmRequest{
				Action:      "run command",
				Tool:        "run_command",
				CWD:         cwd,
				Shell:       t.shellName(),
				Reason:      "working directory is outside the workspace",
				Detail:      command,
				AlwaysKey:   "cwd:" + strings.ToLower(cwd),
				AlwaysLabel: "run commands in " + cwd,
			}); err != nil {
				return errorResult(err)
			}
		}
	}
	info, err := os.Stat(cwd)
	if err != nil || !info.IsDir() {
		return errorResult(fmt.Errorf("working directory is not a directory: %s", cwd))
	}

	analysis := safety.Analyze(command, safety.Options{
		Shell:           t.rt.Command.Shell,
		ConfirmPrefixes: t.rt.Command.ConfirmPrefixes,
		ConfirmCmdlets:  t.rt.Command.ConfirmCmdlets,
		ConfirmPatterns: t.rt.Command.ConfirmPatterns,
		BlockedPrefixes: t.rt.Command.BlockedPrefixes,
		AlwaysConfirm:   t.rt.Command.AlwaysConfirm,
	})
	if analysis.Blocked {
		return errorResult(fmt.Errorf("command blocked: %s", analysis.BlockReason))
	}
	if analysis.Confirm {
		alwaysKey := analysis.AlwaysKey
		alwaysLabel := analysis.AlwaysLabel
		if t.rt.Command.AlwaysConfirm {
			alwaysKey = ""
			alwaysLabel = ""
		}
		if err := t.rt.confirm(ConfirmRequest{
			Action:      "run command",
			Tool:        "run_command",
			CWD:         cwd,
			Shell:       t.shellName(),
			Reason:      analysis.Reason,
			Detail:      command,
			AlwaysKey:   alwaysKey,
			AlwaysLabel: alwaysLabel,
		}); err != nil {
			return errorResult(err)
		}
	}

	timeout := args.TimeoutSeconds
	if timeout <= 0 {
		timeout = t.rt.Command.TimeoutSeconds
	}
	if timeout <= 0 {
		timeout = 60
	}
	if timeout > 300 {
		timeout = 300
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	cmd, shellName, err := t.buildCommand(timeoutCtx, command, cwd)
	if err != nil {
		return errorResult(err)
	}
	output := &lockedBuffer{limit: t.rt.Command.MaxOutputBytes}
	cmd.Stdout = output
	cmd.Stderr = output
	cmd.Dir = cwd
	cmd.Env = os.Environ()

	runErr := cmd.Run()
	if timeoutCtx.Err() == context.DeadlineExceeded {
		if cmd.Process != nil && runtime.GOOS == "windows" {
			_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
		}
		runErr = fmt.Errorf("command timed out after %d seconds", timeout)
	}
	t.audit(command, cwd, runErr)

	text := output.String()
	if strings.TrimSpace(text) == "" {
		text = "[empty]"
	} else {
		text = t.decodeOutput(text)
	}
	status := "ok"
	isError := false
	if runErr != nil {
		status = "error"
		isError = true
	}
	content := fmt.Sprintf("cwd: %s\nshell: %s\nexit: %s", cwd, shellName, status)
	if runErr != nil {
		content += "\nerror: " + runErr.Error()
	}
	content += "\noutput:\n" + text
	return Result{Content: truncateRunes(content, t.rt.Tools.MaxToolOutputChars), IsError: isError}
}

func (t *shellTool) shellName() string {
	if strings.EqualFold(t.rt.Command.Shell, "cmd") {
		return "cmd"
	}
	return "PowerShell"
}

func (t *shellTool) buildCommand(ctx context.Context, command, cwd string) (*exec.Cmd, string, error) {
	if runtime.GOOS != "windows" {
		return exec.CommandContext(ctx, "/bin/sh", "-c", command), "sh", nil
	}
	if strings.EqualFold(t.rt.Command.Shell, "cmd") {
		return exec.CommandContext(ctx, "cmd.exe", "/C", command), "cmd", nil
	}
	powerShell, err := findPowerShell(t.rt.Command.PowerShellPath)
	if err != nil {
		if t.rt.Command.FallbackToCmd {
			return exec.CommandContext(ctx, "cmd.exe", "/C", command), "cmd (PowerShell fallback)", nil
		}
		return nil, "", err
	}
	args := []string{"-NoLogo", "-NoProfile", "-NonInteractive"}
	if t.rt.Command.ExecutionPolicyBypass {
		args = append(args, "-ExecutionPolicy", "Bypass")
	}
	args = append(args, "-OutputFormat", "Text")
	if t.rt.Command.UseEncodedCommand {
		script := "$ProgressPreference = 'SilentlyContinue'\n$ErrorView = 'NormalView'\n" + command
		args = append(args, "-EncodedCommand", encodePowerShellCommand(script))
	} else {
		args = append(args, "-Command", command)
	}
	return exec.CommandContext(ctx, powerShell, args...), "PowerShell 2.0", nil
}

func findPowerShell(configured string) (string, error) {
	if strings.TrimSpace(configured) != "" {
		if _, err := os.Stat(configured); err == nil {
			return configured, nil
		}
		return "", fmt.Errorf("configured powershell_path does not exist: %s", configured)
	}
	if path, err := exec.LookPath("powershell.exe"); err == nil {
		return path, nil
	}
	if systemRoot := os.Getenv("SystemRoot"); systemRoot != "" {
		candidate := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", errors.New("powershell.exe was not found; set command.powershell_path or use shell=cmd")
}

func encodePowerShellCommand(script string) string {
	units := utf16.Encode([]rune(script))
	buf := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(buf[i*2:], unit)
	}
	return base64.StdEncoding.EncodeToString(buf)
}

func (t *shellTool) decodeOutput(text string) string {
	encoding := platform.NormalizeEncoding(t.rt.Command.OutputEncoding)
	if encoding == platform.EncodingAuto {
		return platform.DecodeCommandOutput([]byte(text))
	}
	decoded, _, err := platform.DecodeWithEncoding([]byte(text), encoding)
	if err != nil {
		return text
	}
	return decoded
}

func (t *shellTool) audit(command, cwd string, runErr error) {
	if strings.TrimSpace(t.rt.Command.AuditLog) == "" {
		return
	}
	path := t.rt.Command.AuditLog
	if !filepath.IsAbs(path) {
		path = filepath.Join(t.rt.BaseDir, path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return
	}
	status := "ok"
	if runErr != nil {
		status = runErr.Error()
	}
	line := time.Now().Format(time.RFC3339) + "\t" + auditField(status) + "\t" + auditField(cwd) + "\t" + auditField(command) + "\n"
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = file.WriteString(line)
}

func auditField(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "\r", "\\r", "\n", "\\n", "\t", "\\t")
	return replacer.Replace(value)
}

type lockedBuffer struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	written := len(p)
	if b.limit <= 0 {
		_, _ = b.buf.Write(p)
		return written, nil
	}
	remaining := b.limit - b.buf.Len()
	if remaining > 0 {
		if remaining > len(p) {
			remaining = len(p)
		}
		_, _ = b.buf.Write(p[:remaining])
	}
	if remaining < len(p) {
		b.truncated = true
	}
	return written, nil
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	text := b.buf.String()
	if b.truncated {
		text += "\n[output truncated]"
	}
	return text
}
