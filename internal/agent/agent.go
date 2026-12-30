package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"w7a/internal/config"
	"w7a/internal/conversation"
	"w7a/internal/openai"
	"w7a/internal/tools"
)

type Agent struct {
	Config       config.Config
	Client       *openai.Client
	Tools        *tools.Registry
	Runtime      *tools.Runtime
	Conversation *conversation.Conversation
	Out          io.Writer

	stats   TurnStats
	session SessionStats

	calib            float64
	lastEstTokens    int
	lastPromptTokens int
	lastCachedTokens int
	lastPrefixHash   uint64
	prefixChanges    int
	lastParts        PromptParts
	promptEnv        PromptEnv
}

func New(cfg config.Config, client *openai.Client, registry *tools.Registry, rt *tools.Runtime, conv *conversation.Conversation, out io.Writer) *Agent {
	if out == nil {
		out = io.Discard
	}
	agent := &Agent{
		Config:       cfg,
		Client:       client,
		Tools:        registry,
		Runtime:      rt,
		Conversation: conv,
		Out:          out,
		calib:        1,
	}
	if rt != nil {
		rt.IsSkillLoaded = func(name string) bool {
			return conv.Contains("<skill_content name=\"" + name + "\"")
		}
	}
	agent.promptEnv = NewPromptEnv(cfg, rt)
	return agent
}

func (a *Agent) RunTurn(ctx context.Context, input string) (err error) {
	a.stats = TurnStats{StartedAt: time.Now(), FinishReasons: map[string]int{}}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("agent panic: %v", recovered)
		}
		a.stats.finish()
		a.session.addTurn(a.stats)
	}()
	input = strings.TrimSpace(input)
	if input == "" {
		return nil
	}
	a.Conversation.Add(openai.Message{Role: "user", Content: input})

	maxRounds := a.Config.Tools.MaxRounds
	if maxRounds <= 0 {
		maxRounds = 12
	}
	maxCalls := a.Config.Tools.MaxCallsPerRound
	if maxCalls <= 0 {
		maxCalls = 8
	}
	if a.Client != nil {
		a.Client.SetMaxTokens(a.effectiveMaxOutputTokens())
	}
	parts := BuildPromptParts(a.Config, a.Tools.Specs(), a.Runtime.Skills, a.currentPromptEnv())
	if h := promptHash(parts); h != a.lastPrefixHash {
		if a.lastPrefixHash != 0 {
			a.prefixChanges++
			a.stats.PrefixChanged = true
		}
		a.lastPrefixHash = h
	}
	a.lastParts = parts

	rounds := 0
	lengthRetries := 0
	finalOnly := false
	lastSignature := ""
	streak := 0

	for {
		messages := a.buildMessages(ctx, parts)
		est := EstimateMessagesTokens(messages)
		a.lastEstTokens = est
		a.stats.EstTokens = est
		a.stats.CalibRatio = a.calibrationRatio()

		reply, err := a.send(ctx, messages)
		a.stats.Rounds++
		a.recordTransportCounters()
		if err != nil {
			return fmt.Errorf("api error: %w", err)
		}
		if reply.TTFTMs > 0 && a.stats.TTFTMs == 0 {
			a.stats.TTFTMs = reply.TTFTMs
		}
		if reply.Usage != nil {
			a.updateCalibration(est, reply.Usage.PromptTokens)
			a.lastPromptTokens = reply.Usage.PromptTokens
			a.lastCachedTokens = reply.Usage.CachedTokens
		}
		a.stats.addUsage(reply.Usage, reply.FinishReason)
		if reply.Reasoning != "" && a.Config.Reasoning.ShowThinking() {
			fmt.Fprintf(a.Out, "[think] %s\n", truncateText(reply.Reasoning, 400))
		}
		if a.Client.ConsumeDegraded() {
			a.stats.Degraded = true
			degraded := a.Config.Reasoning
			degraded.Style = ""
			degraded.Effort = ""
			a.Config.Reasoning = degraded
			a.Client.SetReasoning(degraded)
			fmt.Fprintln(a.Out, "[think] endpoint rejected or ignored reasoning; thinking disabled for this session")
		}
		answer, _ := openai.StripThinking(reply.Content)
		assistant := openai.Message{Role: "assistant", Content: answer}
		if a.Config.Reasoning.Replay != "never" && reply.Reasoning != "" {
			assistant.ReasoningContent = reply.Reasoning
		}

		if reply.FinishReason == "length" {
			a.stats.LengthTruncated++
			truncatedTool := hasUnclosedToolCall(answer)
			if truncatedTool {
				assistant.Content = stripUnclosedToolCall(answer)
			}
			a.Conversation.Add(assistant)
			if lengthRetries >= 1 {
				a.Conversation.Add(openai.Message{
					Role: "user",
					Content: "<tool_error>Your response was still cut off by the output token limit " +
						"(finish_reason=length). Stop and report completed work, next steps, and what remains.</tool_error>",
				})
				fmt.Fprintln(a.Out, "[length] output token limit reached again; stopping this turn")
				return nil
			}
			lengthRetries++
			notice := "<tool_error>Your previous response was cut off by the output token limit " +
				"(finish_reason=length). Continue from where you stopped, or split the work into " +
				"smaller steps/tool calls. Do not repeat completed work.</tool_error>"
			if truncatedTool {
				notice = "<tool_error>Your previous tool call was cut off by the output token limit " +
					"(finish_reason=length). Retry with shorter arguments, or split the work into smaller steps. " +
					"Do not repeat completed work.</tool_error>"
			}
			a.Conversation.Add(openai.Message{Role: "user", Content: notice})
			if rounds >= maxRounds {
				return nil
			}
			rounds++
			continue
		}
		a.Conversation.Add(assistant)

		calls, parseErr := ParseToolCalls(answer)
		if parseErr != nil {
			fmt.Fprintln(a.Out, "[protocol] malformed tool call; asking the model to retry with <tool_call>")
			a.Conversation.Add(openai.Message{
				Role:    "user",
				Content: "<tool_error>\n" + parseErr.Error() + "\n</tool_error>",
			})
			if rounds >= maxRounds {
				return nil
			}
			rounds++
			continue
		}
		if len(calls) == 0 {
			if DetectUnsupportedToolSyntax(answer) {
				fmt.Fprintln(a.Out, "[protocol] unsupported tool-call format; asking the model to retry with <tool_call>")
				a.Conversation.Add(openai.Message{
					Role: "user",
					Content: "<tool_error>Your previous response used an unsupported tool-call format. " +
						"Use exactly <tool_call>{\"name\":\"tool_name\",\"arguments\":{...}}</tool_call>. " +
						"Do not use DSML, <|tool_call>, invoke/parameter markup, or any other native format.</tool_error>",
				})
				if rounds >= maxRounds {
					return nil
				}
				rounds++
				continue
			}
			if text := strings.TrimSpace(answer); text != "" {
				fmt.Fprintf(a.Out, "assistant> %s\n", text)
			}
			return nil
		}
		if finalOnly {
			a.Conversation.Add(openai.Message{
				Role:    "user",
				Content: "<tool_error>The tool round limit has been reached. Do not request another tool; summarize the completed work, remaining problems, and next steps.</tool_error>",
			})
			return nil
		}
		if len(calls) > maxCalls {
			calls = calls[:maxCalls]
			a.Conversation.Add(openai.Message{
				Role:    "user",
				Content: fmt.Sprintf("<tool_error>Only the first %d tool calls in this response were executed.</tool_error>", maxCalls),
			})
		}

		for _, call := range calls {
			toolStart := time.Now()
			result := a.runTool(ctx, call)
			elapsed := time.Since(toolStart).Milliseconds()
			content := a.toolResultContent(call.Name, result)
			signature := call.Name + ":" + string(call.Arguments)
			if signature == lastSignature {
				streak++
			} else {
				lastSignature = signature
				streak = 1
			}
			if streak >= 3 {
				content += fmt.Sprintf("\n\n[warn] This is the %d consecutive identical tool call. Check whether another tool or different arguments would move the task forward.", streak)
			}
			status := "ok"
			if result.IsError {
				status = "error"
			}
			a.stats.addTool(ToolStat{
				Name:      call.Name,
				Ms:        elapsed,
				Chars:     len(content),
				IsError:   result.IsError,
				Truncated: result.Truncated || len(result.Content) > toolOutputBudget,
			})
			fmt.Fprintf(a.Out, "[tool] %s: %s\n", call.Name, status)
			a.Conversation.Add(openai.Message{
				Role:    "user",
				Content: formatToolResult(call.Name, status, content),
			})
		}

		rounds++
		if rounds >= maxRounds {
			finalOnly = true
			a.Conversation.Add(openai.Message{
				Role:    "user",
				Content: "<tool_error>The tool round limit has been reached. Do not request another tool; summarize the completed work, remaining problems, and next steps.</tool_error>",
			})
		}
	}
}

func (a *Agent) runTool(ctx context.Context, call Call) (result tools.Result) {
	tool, ok := a.Tools.Get(call.Name)
	if !ok {
		return tools.Result{Content: fmt.Sprintf("unknown tool %q", call.Name), IsError: true}
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			result = tools.Result{Content: fmt.Sprintf("tool panicked: %v", recovered), IsError: true}
		}
	}()
	return tool.Run(ctx, call.Arguments)
}

func (a *Agent) send(ctx context.Context, messages []openai.Message) (openai.Reply, error) {
	start := time.Now()
	reply, err := a.Client.Chat(ctx, messages)
	a.stats.ModelMs += time.Since(start).Milliseconds()
	return reply, err
}

func (a *Agent) recordTransportCounters() {
	a.stats.Retries += a.Client.TakeRetries()
	a.stats.StreamFallbacks += a.Client.TakeStreamFallbacks()
	timeouts := a.Client.TakeTimeouts()
	a.stats.TimeoutTotal += timeouts.Total
	a.stats.TimeoutIdle += timeouts.Idle
	a.stats.TimeoutHeader += timeouts.Header
}

const toolOutputBudget = tools.DefaultToolOutputBudget

// toolResultContent keeps the conversation copy of a tool result bounded while
// preserving the head, key error lines, and the tail. The full output is
// spilled to .w7a/artifacts so it can be read back when needed.
func (a *Agent) toolResultContent(name string, result tools.Result) string {
	content := result.Content
	if name == "read_file" || len(content) <= toolOutputBudget {
		// read_file already paginates to max_read_chars; summarizing it would
		// discard the middle of the requested range for no token win.
		return content
	}
	summary, _ := tools.SummarizeToolOutput(content, toolOutputBudget)
	if a.Runtime != nil {
		if p, err := a.Runtime.SaveArtifact(name, content); err == nil && p != "" {
			summary += "\n\n[full output saved to " + p + "]"
		}
	}
	return summary
}

// LastStats returns the stats of the most recent turn.
func (a *Agent) LastStats() TurnStats { return a.stats }

// SessionStats returns cumulative stats for the current process.
func (a *Agent) SessionStats() SessionStats { return a.session }

func truncateText(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + " ..."
}

func hasUnclosedToolCall(content string) bool {
	return truncatedToolCallIndex(content) >= 0
}

func stripUnclosedToolCall(content string) string {
	idx := truncatedToolCallIndex(content)
	if idx < 0 {
		return content
	}
	return strings.TrimSpace(content[:idx])
}

// truncatedToolCallIndex finds the first <tool_call block that is either
// unclosed or contains invalid JSON, which is what a response cut off by
// finish_reason=length normally looks like.
func truncatedToolCallIndex(content string) int {
	offset := 0
	for {
		rel := strings.Index(content[offset:], "<tool_call")
		if rel < 0 {
			return -1
		}
		start := offset + rel
		openRel := strings.Index(content[start:], ">")
		if openRel < 0 {
			return start
		}
		openEnd := start + openRel
		closeRel := strings.Index(content[openEnd+1:], "</tool_call>")
		if closeRel < 0 {
			return start
		}
		closeStart := openEnd + 1 + closeRel
		payload := strings.TrimSpace(content[openEnd+1 : closeStart])
		if !json.Valid([]byte(payload)) {
			return start
		}
		offset = closeStart + len("</tool_call>")
	}
}

func reasoningStatus(rc config.ReasoningConfig) string {
	if !rc.Enabled() {
		return "off"
	}
	state := "unverified"
	if rc.Verified {
		state = "verified"
	}
	effort := rc.Effort
	if effort == "" {
		effort = "auto"
	}
	show := "hide"
	if rc.ShowThinking() {
		show = "show"
	}
	replay := rc.Replay
	if replay == "" {
		replay = "never"
	}
	return fmt.Sprintf("%s/%s (%s, %s, replay=%s)", rc.Style, effort, state, show, replay)
}

func formatToolResult(name, status, content string) string {
	content = strings.ReplaceAll(content, "</tool_result>", "<\\/tool_result>")
	return fmt.Sprintf("<tool_result name=%q status=%q>\n%s\n</tool_result>", name, status, content)
}

func (a *Agent) Status() string {
	var b strings.Builder
	fmt.Fprintf(&b, "model: %s\n", a.Config.Model)
	fmt.Fprintf(&b, "api: %s\n", a.Config.BaseURL)
	fmt.Fprintf(&b, "workspace: %s\n", a.Runtime.Workspace)
	fmt.Fprintf(&b, "tools: %d\n", len(a.Tools.Tools()))
	if a.Config.Memory.TokenBudget {
		fmt.Fprintf(&b, "history: %d turns, %d chars, est %d tokens (window %d, compact at %d)\n",
			a.Conversation.Turns(), a.Conversation.Chars(), a.calibratedTokens(a.lastEstTokens),
			a.contextWindow(), a.compactThreshold())
	} else {
		fmt.Fprintf(&b, "history: %d turns, %d chars (limit %d turns / %d chars)\n",
			a.Conversation.Turns(), a.Conversation.Chars(), a.Config.Memory.MaxTurns, a.Config.Memory.MaxChars)
	}
	fmt.Fprintf(&b, "output: %s\n", config.NormalizeOutputMode(a.Config.Output.Mode))
	fmt.Fprintf(&b, "reasoning: %s\n", reasoningStatus(a.Config.Reasoning))
	fmt.Fprintf(&b, "llm: stream=%t, retries=%d, stream fallbacks=%d, usage missing=%d, timeouts total=%d idle=%d header=%d\n",
		a.Client.StreamEnabled(), a.stats.Retries, a.stats.StreamFallbacks, a.stats.UsageMissing,
		a.stats.TimeoutTotal, a.stats.TimeoutIdle, a.stats.TimeoutHeader)
	fmt.Fprintf(&b, "last turn: %d rounds, model %dms, ttft %dms, tools %dms, tokens %d (cached %d), tool calls %d\n",
		a.stats.Rounds, a.stats.ModelMs, a.stats.TTFTMs, a.stats.ToolMs,
		a.stats.PromptTokens+a.stats.CompletionTokens, a.stats.CachedTokens, a.stats.ToolCalls)
	fmt.Fprintf(&b, "session: %d turns, %d rounds, model %dms, ttft %dms, tools %dms, tokens %d (cached %d), timeouts total=%d idle=%d header=%d\n",
		a.session.Turns, a.session.Rounds, a.session.ModelMs, a.session.TTFTMs, a.session.ToolMs,
		a.session.PromptTokens+a.session.CompletionTokens, a.session.CachedTokens,
		a.session.TimeoutTotal, a.session.TimeoutIdle, a.session.TimeoutHeader)
	fmt.Fprintf(&b, "shell: %s", a.Runtime.Command.Shell)
	if a.Runtime.PowerShellVersion != "" {
		fmt.Fprintf(&b, " (detected %s)", a.Runtime.PowerShellVersion)
	}
	b.WriteByte('\n')
	return b.String()
}
