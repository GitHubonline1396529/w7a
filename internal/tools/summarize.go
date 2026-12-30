package tools

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Tool output projection.
//
// A failed build or test run often produces tens of thousands of lines, while
// the only useful information is a handful of error lines plus the final
// summary. Truncating from the head (the old behavior) throws the summary away.
// This summarizer keeps head + key lines + tail, and the caller can spill the
// full text to an artifact.
const (
	DefaultToolOutputBudget = 12000
	summaryHeadLines        = 20
	summaryTailLines        = 30
	summaryKeyMax           = 120
)

var importantMarkers = []string{
	"error", "错误", "fatal", "panic", "exception", "traceback",
	"fail", "失败", "cannot", "无法", "not found", "找不到", "未找到",
	"denied", "拒绝", "warning", "警告", "undefined", "null pointer",
	"build failed", "编译失败", "syntax error", "out of memory", "timeout", "超时",
	"exit status", "exit code",
}

var locPattern = regexp.MustCompile(`[^\s:]*[/\\][^\s:]*:\d+`)

func lineLooksImportant(line string) bool {
	lower := strings.ToLower(line)
	for _, marker := range importantMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return locPattern.MatchString(line)
}

// SummarizeToolOutput compresses out to roughly budget bytes. It returns false
// when the input already fits and was not changed.
func SummarizeToolOutput(out string, budget int) (string, bool) {
	if budget <= 0 {
		budget = DefaultToolOutputBudget
	}
	if len(out) <= budget {
		return out, false
	}

	lines := strings.Split(out, "\n")
	if len(lines) < summaryHeadLines+summaryTailLines+5 {
		return cutMiddleText(out, budget), true
	}

	head := lines[:summaryHeadLines]
	tail := lines[len(lines)-summaryTailLines:]

	var keys []string
	seen := map[string]bool{}
	omitted := 0
	for _, line := range lines[summaryHeadLines : len(lines)-summaryTailLines] {
		if !lineLooksImportant(line) {
			omitted++
			continue
		}
		key := strings.TrimSpace(line)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		if len(keys) < summaryKeyMax {
			keys = append(keys, line)
			continue
		}
		omitted++
	}

	var b strings.Builder
	b.Grow(budget + 2048)
	writeLines(&b, head)

	fmt.Fprintf(&b, "\n... [%d middle lines omitted; %d lines / %d bytes total] ...\n",
		omitted, len(lines), len(out))

	if len(keys) > 0 {
		writeLines(&b, keys)
	} else {
		b.WriteString("[no error, warning, or file:line markers found in the omitted middle]\n")
	}

	fmt.Fprintf(&b, "\n... [last %d lines] ...\n", len(tail))
	writeLines(&b, tail)

	summary := b.String()
	if len(summary) > budget+4096 {
		// Head/tail themselves can exceed the budget when lines are huge.
		summary = cutMiddleText(summary, budget)
	}
	return summary, true
}

func writeLines(b *strings.Builder, lines []string) {
	for _, line := range lines {
		b.WriteString(strings.TrimSuffix(line, "\r"))
		b.WriteByte('\n')
	}
}

// cutMiddleText keeps a byte budget for the head and the tail without
// splitting a UTF-8 rune.
func cutMiddleText(text string, budget int) string {
	if budget <= 0 {
		budget = DefaultToolOutputBudget
	}
	if len(text) <= budget {
		return text
	}
	head := budget * 55 / 100
	tail := budget - head
	prefix := utf8Prefix(text, head)
	suffix := utf8Suffix(text, tail)
	omitted := len(text) - len(prefix) - len(suffix)
	if omitted < 0 {
		omitted = 0
	}
	return prefix + fmt.Sprintf("\n... [%d bytes omitted] ...\n", omitted) + suffix
}

func utf8Prefix(text string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(text) <= maxBytes {
		return text
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

func utf8Suffix(text string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(text) <= maxBytes {
		return text
	}
	cut := len(text) - maxBytes
	for cut < len(text) && !utf8.RuneStart(text[cut]) {
		cut++
	}
	return text[cut:]
}
