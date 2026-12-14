package safety

import (
	"strings"
)

type Options struct {
	Shell           string
	ConfirmPrefixes []string
	ConfirmCmdlets  []string
	ConfirmPatterns []string
	BlockedPrefixes []string
	AlwaysConfirm   bool
}

type Analysis struct {
	Blocked     bool
	BlockReason string
	Confirm     bool
	Reason      string
	AlwaysKey   string
	AlwaysLabel string
}

var aliasMap = map[string]string{
	"rm": "remove-item", "del": "remove-item", "erase": "remove-item",
	"ri": "remove-item", "rmdir": "remove-item", "rd": "remove-item",
	"mv": "move-item", "move": "move-item",
	"cp": "copy-item", "copy": "copy-item", "cpi": "copy-item",
	"ren": "rename-item", "rename": "rename-item", "rni": "rename-item",
	"cat": "get-content", "type": "get-content", "gc": "get-content",
	"iex":   "invoke-expression",
	"start": "start-process", "saps": "start-process",
	"kill": "stop-process", "spps": "stop-process",
	"sc":  "set-content",
	"ac":  "add-content",
	"clc": "clear-content", "clear": "clear-content",
	"ni": "new-item", "mkdir": "new-item", "md": "new-item",
	"gi":  "get-item",
	"gci": "get-childitem", "ls": "get-childitem", "dir": "get-childitem",
	"sls": "select-string",
}

var riskyExternal = map[string]bool{
	"reg": true, "net": true, "netsh": true, "wmic": true, "sc": true,
	"takeown": true, "icacls": true, "diskpart": true, "cipher": true,
	"bcdedit": true, "shutdown": true, "powercfg": true, "schtasks": true,
	"vssadmin": true, "format": true, "del": true, "erase": true,
	"rd": true, "rmdir": true, "move": true, "copy": true, "xcopy": true,
	"robocopy": true, "taskkill": true, "cmd": true, "command": true,
	"powershell": true, "pwsh": true, "cmd.exe": true,
}

var riskyPatterns = []string{
	"frombase64string", "-encodedcommand", "-enc ", "iex ",
	"invoke-expression", "downloadstring", "webclient", "scriptblock",
	"add-type", "[system.", "::", "new-object", "start-process",
	"invoke-command", "enter-pssession", "new-pssession",
}

func Analyze(command string, opts Options) Analysis {
	command = strings.TrimSpace(command)
	if command == "" {
		return Analysis{Blocked: true, BlockReason: "empty command"}
	}
	lower := strings.ToLower(command)
	for _, blocked := range opts.BlockedPrefixes {
		for _, segment := range splitSegments(command) {
			raw, norm := tokenNames(segment)
			if tokenMatches(raw, blocked) || tokenMatches(norm, blocked) {
				return Analysis{Blocked: true, BlockReason: "command prefix \"" + strings.TrimSpace(blocked) + "\" is blocked"}
			}
			if tokenMatches(raw, "cmd") || tokenMatches(norm, "cmd") ||
				tokenMatches(raw, "powershell") || tokenMatches(norm, "powershell") {
				for _, token := range nestedTokens(segment) {
					if tokenMatches(token, blocked) {
						return Analysis{Blocked: true, BlockReason: "command prefix \"" + strings.TrimSpace(blocked) + "\" is blocked"}
					}
				}
			}
		}
	}

	var reasons []string
	var keys []string
	var labels []string
	seenTokens := map[string]bool{}
	seenPatterns := map[string]bool{}
	add := func(reason, key, label string) {
		if reason == "" {
			return
		}
		for _, existing := range reasons {
			if existing == reason {
				return
			}
		}
		reasons = append(reasons, reason)
		keys = append(keys, key)
		labels = append(labels, label)
	}
	addToken := func(token, reason, key, label string) {
		token = baseName(normalizeToken(token))
		if token == "" || seenTokens[token] {
			return
		}
		seenTokens[token] = true
		add(reason, key, label)
	}

	if opts.AlwaysConfirm {
		add("always_confirm is enabled", "always_confirm", "all commands")
	}
	if hasFileRedirection(command) && opts.Shell != "cmd" {
		add("shell output redirection; prefer write_file/edit_file", "redirect", "shell redirection")
	}

	for _, segment := range splitSegments(command) {
		raw, norm := tokenNames(segment)
		if raw == "" && norm == "" {
			continue
		}
		if tokenMatches(raw, "cmd") || tokenMatches(norm, "cmd") ||
			tokenMatches(raw, "powershell") || tokenMatches(norm, "powershell") ||
			tokenMatches(raw, "pwsh") || tokenMatches(norm, "pwsh") {
			base := baseName(norm)
			addToken(base, "nested shell invocation", "nested:"+base, "nested "+base)
		}
		for _, prefix := range opts.ConfirmPrefixes {
			if tokenMatches(raw, prefix) || tokenMatches(norm, prefix) {
				base := baseName(norm)
				addToken(base, "high-risk command \""+base+"\"",
					"prefix:"+base, base)
			}
		}
		for _, cmdlet := range opts.ConfirmCmdlets {
			if tokenMatches(norm, cmdlet) {
				base := baseName(norm)
				addToken(base, "high-risk cmdlet \""+strings.TrimSpace(cmdlet)+"\"",
					"cmdlet:"+base, base)
			}
		}
		if opts.Shell == "powershell" && riskyExternal[baseName(norm)] && !isBuiltinFileRead(raw, norm) {
			base := baseName(norm)
			addToken(base, "high-risk executable \""+base+"\"", "exe:"+base, base)
		}
	}

	for _, pattern := range append(append([]string{}, riskyPatterns...), opts.ConfirmPatterns...) {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		if pattern == "" || seenPatterns[pattern] {
			continue
		}
		if strings.Contains(lower, pattern) {
			seenPatterns[pattern] = true
			add("command contains \""+pattern+"\"", "pattern:"+pattern, pattern)
		}
	}

	if len(reasons) == 0 {
		return Analysis{}
	}
	return Analysis{
		Confirm:     true,
		Reason:      strings.Join(reasons, "; "),
		AlwaysKey:   keys[0],
		AlwaysLabel: labels[0],
	}
}

func isBuiltinFileRead(raw, norm string) bool {
	// `type`/`cat`/`get-content` are read-only even though `type` is a cmd alias.
	return tokenMatches(raw, "type") || tokenMatches(raw, "cat") ||
		tokenMatches(norm, "get-content") || tokenMatches(norm, "get-childitem") ||
		tokenMatches(raw, "dir") || tokenMatches(raw, "ls")
}

func splitSegments(command string) []string {
	var segments []string
	start := 0
	var quote byte
	escaped := false
	for i := 0; i < len(command); i++ {
		ch := command[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '`' || ch == '^' {
			escaped = true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			continue
		}
		if strings.ContainsRune("&|;\r\n(){}", rune(ch)) {
			if segment := strings.TrimSpace(command[start:i]); segment != "" {
				segments = append(segments, segment)
			}
			start = i + 1
		}
	}
	if tail := strings.TrimSpace(command[start:]); tail != "" {
		segments = append(segments, tail)
	}
	return segments
}

func tokenNames(segment string) (raw string, normalized string) {
	segment = strings.TrimSpace(segment)
	segment = strings.TrimLeft(segment, "&")
	segment = strings.TrimSpace(segment)
	if segment == "" {
		return "", ""
	}
	if strings.HasPrefix(segment, ". ") || strings.HasPrefix(segment, ".\\") || strings.HasPrefix(segment, "./") {
		segment = strings.TrimSpace(strings.TrimPrefix(segment, "."))
	}
	if segment == "" {
		return "", ""
	}
	if segment[0] == '\'' || segment[0] == '"' {
		quote := segment[0]
		if end := strings.IndexByte(segment[1:], quote); end >= 0 {
			raw = segment[1 : end+1]
		} else {
			raw = strings.Trim(segment, `"'`)
		}
	} else {
		if end := strings.IndexAny(segment, " \t"); end >= 0 {
			raw = segment[:end]
		} else {
			raw = segment
		}
	}
	raw = strings.Trim(raw, `"'`)
	normalized = normalizeToken(raw)
	return raw, normalized
}

func normalizeToken(token string) string {
	token = strings.ToLower(strings.TrimSpace(strings.Trim(token, `"'`)))
	token = strings.ReplaceAll(token, "/", `\`)
	if slash := strings.LastIndex(token, `\`); slash >= 0 {
		token = token[slash+1:]
	}
	for _, ext := range []string{".exe", ".com", ".bat", ".cmd", ".ps1"} {
		token = strings.TrimSuffix(token, ext)
	}
	if alias, ok := aliasMap[token]; ok {
		return alias
	}
	return token
}

func nestedTokens(segment string) []string {
	segment = strings.TrimSpace(segment)
	if segment == "" {
		return nil
	}
	if end := strings.IndexAny(segment, " \t"); end >= 0 {
		segment = segment[end+1:]
	} else {
		return nil
	}
	return strings.Fields(segment)
}

func baseName(token string) string {
	token = strings.ToLower(strings.TrimSpace(token))
	token = strings.ReplaceAll(token, "/", `\`)
	if slash := strings.LastIndex(token, `\`); slash >= 0 {
		token = token[slash+1:]
	}
	for _, ext := range []string{".exe", ".com", ".bat", ".cmd", ".ps1"} {
		token = strings.TrimSuffix(token, ext)
	}
	return token
}

func tokenMatches(token, expected string) bool {
	token = baseName(normalizeToken(token))
	expected = baseName(normalizeToken(expected))
	if token == "" || expected == "" {
		return false
	}
	if token == expected {
		return true
	}
	if !strings.HasPrefix(token, expected) || len(token) <= len(expected) {
		return false
	}
	next := token[len(expected)]
	return next == '.' || next == '-' || next == ' ' || next == '\t'
}

func hasFileRedirection(command string) bool {
	var quote byte
	escaped := false
	for i := 0; i < len(command); i++ {
		ch := command[i]
		if escaped {
			escaped = false
			continue
		}
		if ch == '`' || ch == '^' {
			escaped = true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			continue
		}
		if ch == '>' {
			rest := strings.TrimSpace(command[i+1:])
			rest = strings.TrimPrefix(rest, ">")
			rest = strings.TrimSpace(rest)
			if rest == "" {
				return true
			}
			target := rest
			if end := strings.IndexAny(target, " \t;&|"); end >= 0 {
				target = target[:end]
			}
			switch strings.ToLower(strings.Trim(target, `"'`)) {
			case "$null", "nul", "&1", "&2":
				continue
			}
			return true
		}
	}
	return false
}
