package agent

import (
	"context"
	"fmt"
	"io"
	"strings"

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
	}
	if rt != nil {
		rt.IsSkillLoaded = func(name string) bool {
			return conv.Contains("<skill_content name=\"" + name + "\"")
		}
	}
	return agent
}

func (a *Agent) RunTurn(ctx context.Context, input string) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("agent panic: %v", recovered)
		}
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
	system := BuildSystemPrompt(a.Config, a.Tools.Specs(), a.Runtime.Skills, a.Runtime.Workspace,
		a.Runtime.PowerShellVersion, a.Runtime.PowerShellMajor)

	rounds := 0
	finalOnly := false
	lastSignature := ""
	streak := 0

	for {
		a.Conversation.Trim(a.Config.Memory)
		messages := make([]openai.Message, 0, a.Conversation.Len()+1)
		messages = append(messages, openai.Message{Role: "system", Content: system})
		messages = append(messages, a.Conversation.Messages...)

		reply, err := a.send(ctx, messages)
		if err != nil {
			return fmt.Errorf("api error: %w", err)
		}
		if reply.Reasoning != "" && a.Config.Reasoning.ShowThinking() {
			fmt.Fprintf(a.Out, "[think] %s\n", truncateText(reply.Reasoning, 400))
		}
		if a.Client.ConsumeDegraded() {
			degraded := a.Config.Reasoning
			degraded.Style = ""
			degraded.Effort = ""
			a.Config.Reasoning = degraded
			a.Client.SetReasoning(degraded)
			fmt.Fprintln(a.Out, "[think] endpoint returned reasoning only; thinking disabled for this session")
		}
		answer, _ := openai.StripThinking(reply.Content)
		assistant := openai.Message{Role: "assistant", Content: answer}
		if a.Config.Reasoning.Replay != "never" && reply.Reasoning != "" {
			assistant.ReasoningContent = reply.Reasoning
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
			result := a.runTool(ctx, call)
			signature := call.Name + ":" + string(call.Arguments)
			if signature == lastSignature {
				streak++
			} else {
				lastSignature = signature
				streak = 1
			}
			content := result.Content
			if streak >= 3 {
				content += fmt.Sprintf("\n\n[warn] This is the %d consecutive identical tool call. Check whether another tool or different arguments would move the task forward.", streak)
			}
			status := "ok"
			if result.IsError {
				status = "error"
			}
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
	return a.Client.Chat(ctx, messages)
}

func truncateText(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + " ..."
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
	fmt.Fprintf(&b, "history: %d turns, %d chars (limit %d turns / %d chars)\n",
		a.Conversation.Turns(), a.Conversation.Chars(), a.Config.Memory.MaxTurns, a.Config.Memory.MaxChars)
	fmt.Fprintf(&b, "output: %s\n", config.NormalizeOutputMode(a.Config.Output.Mode))
	fmt.Fprintf(&b, "reasoning: %s\n", reasoningStatus(a.Config.Reasoning))
	fmt.Fprintf(&b, "shell: %s", a.Runtime.Command.Shell)
	if a.Runtime.PowerShellVersion != "" {
		fmt.Fprintf(&b, " (detected %s)", a.Runtime.PowerShellVersion)
	}
	b.WriteByte('\n')
	return b.String()
}
