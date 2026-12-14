package tools

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

type Decision int

const (
	Deny Decision = iota
	AllowOnce
	AllowAlways
)

type ConfirmRequest struct {
	Action      string
	Tool        string
	Path        string
	Shell       string
	CWD         string
	Reason      string
	Detail      string
	AlwaysKey   string
	AlwaysLabel string
	Backup      bool
}

type Prompter interface {
	Confirm(ctx context.Context, req ConfirmRequest) (Decision, error)
}

type ConsolePrompter struct {
	Reader         *bufio.Reader
	Out            io.Writer
	NonInteractive bool
	AllowAll       bool
}

func (p *ConsolePrompter) Confirm(_ context.Context, req ConfirmRequest) (Decision, error) {
	if p.AllowAll {
		return AllowAlways, nil
	}
	if p.NonInteractive {
		return Deny, errors.New("confirmation required in non-interactive mode; rerun with --yes if this is intentional")
	}
	out := p.Out
	if out == nil {
		out = io.Discard
	}
	fmt.Fprintf(out, "\n[permission] %s\n", firstNonEmpty(req.Action, req.Tool))
	writeField(out, "tool", req.Tool)
	writeField(out, "shell", req.Shell)
	writeField(out, "cwd", req.CWD)
	writeField(out, "path", req.Path)
	writeField(out, "risk", req.Reason)
	if req.Backup {
		writeField(out, "backup", "yes")
	}
	if req.Detail != "" {
		fmt.Fprintln(out, "  detail:")
		for _, line := range strings.Split(strings.TrimRight(req.Detail, "\r\n"), "\n") {
			fmt.Fprintln(out, "    "+line)
		}
	}
	if req.AlwaysKey != "" {
		label := req.AlwaysLabel
		if label == "" {
			label = req.AlwaysKey
		}
		fmt.Fprintf(out, "  choices: [y] once  [a] always allow %q this session  [N] no\n> ", label)
	} else {
		fmt.Fprintln(out, "  choices: [y] once  [N] no")
		fmt.Fprint(out, "> ")
	}
	reader := p.Reader
	if reader == nil {
		reader = bufio.NewReader(strings.NewReader(""))
	}
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return Deny, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return AllowOnce, nil
	case "a", "always":
		if req.AlwaysKey == "" {
			return AllowOnce, nil
		}
		return AllowAlways, nil
	default:
		return Deny, nil
	}
}

func writeField(w io.Writer, name, value string) {
	if value == "" {
		return
	}
	fmt.Fprintf(w, "  %-7s: %s\n", name, value)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return "permission"
}
