package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

type Call struct {
	Name      string
	Arguments json.RawMessage
}

type rawCall struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

var unsupportedToolMarkers = []string{
	"｜｜dsml｜｜",
	"<|dsml|",
	"dsml calls",
	"<|tool_call",
	"<|tool_calls",
	"invoke name=",
	"parameter name=",
	"<function_call",
	"```tool_call",
	"<tool_call",
	"</tool_call>",
}

// ParseToolCalls parses exact lowercase <tool_call> blocks. The model is told
// not to use Markdown fences or native markup; anything else is handled by the
// protocol repair loop in the agent.
func ParseToolCalls(text string) ([]Call, error) {
	var calls []Call
	rest := text
	for {
		start := strings.Index(rest, "<tool_call")
		if start < 0 {
			break
		}
		openEnd := strings.Index(rest[start:], ">")
		if openEnd < 0 {
			return nil, fmt.Errorf("unterminated <tool_call> tag")
		}
		openEnd += start
		closeStart := strings.Index(rest[openEnd+1:], "</tool_call>")
		if closeStart < 0 {
			return nil, fmt.Errorf("missing </tool_call>")
		}
		closeStart += openEnd + 1
		payload := strings.TrimSpace(rest[openEnd+1 : closeStart])
		call, err := parseCall(payload)
		if err != nil {
			return nil, err
		}
		calls = append(calls, call)
		rest = rest[closeStart+len("</tool_call>"):]
	}
	return calls, nil
}

// DetectUnsupportedToolSyntax reports that the model tried to call a tool using
// a native format this harness does not execute (for example DeepSeek DSML).
// It only uses Contains, never an index into a lowercased string.
func DetectUnsupportedToolSyntax(text string) bool {
	lower := strings.ToLower(text)
	for _, marker := range unsupportedToolMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func parseCall(payload string) (Call, error) {
	var raw rawCall
	if err := json.Unmarshal([]byte(payload), &raw); err != nil {
		return Call{}, fmt.Errorf("invalid tool call JSON: %w", err)
	}
	name := strings.ToLower(strings.TrimSpace(raw.Name))
	if name == "" {
		return Call{}, fmt.Errorf("tool call is missing name")
	}
	args := raw.Arguments
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage(`{}`)
	}
	var asString string
	if len(args) > 0 && args[0] == '"' {
		if err := json.Unmarshal(args, &asString); err != nil {
			return Call{}, fmt.Errorf("invalid tool arguments: %w", err)
		}
		if strings.TrimSpace(asString) == "" {
			args = json.RawMessage(`{}`)
		} else {
			args = json.RawMessage(asString)
		}
	}
	if !json.Valid(args) {
		return Call{}, fmt.Errorf("tool arguments are not valid JSON")
	}
	return Call{Name: name, Arguments: args}, nil
}
