package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"w7a/internal/agent"
	"w7a/internal/config"
	"w7a/internal/conversation"
	"w7a/internal/openai"
	"w7a/internal/skills"
	"w7a/internal/tools"
)

const version = "0.6.2"

type runtimeEnv struct {
	baseDir    string
	configPath string
	cfg        config.Config
	active     config.Config
	client     *openai.Client
	skills     *skills.Store
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		args = []string{"chat"}
	}
	env, err := loadEnv()
	if err != nil {
		return err
	}
	switch args[0] {
	case "chat":
		return chat(&env)
	case "run":
		return runOnce(&env, args[1:])
	case "tools":
		return listTools(&env)
	case "skills":
		return skillsCommand(&env, args[1:])
	case "model":
		return modelCommand(&env, args[1:])
	case "version":
		fmt.Println("w7a " + version)
		return nil
	case "help", "-h", "--help":
		usage()
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func loadEnv() (runtimeEnv, error) {
	base := baseDir()
	configPath := config.DefaultConfigPath(base)
	cfg, err := config.Load(configPath)
	if err != nil {
		return runtimeEnv{}, err
	}
	active := cfg.ResolveModel("")
	client := newClient(base, active)
	store, skillErr := skills.LoadDir(absMaybe(base, cfg.Skills.Dir))
	if skillErr != nil {
		fmt.Fprintln(os.Stderr, "skills warning:", skillErr)
	}
	if store == nil {
		store = &skills.Store{ByName: map[string]skills.Skill{}}
	}
	return runtimeEnv{
		baseDir:    base,
		configPath: configPath,
		cfg:        cfg,
		active:     active,
		client:     client,
		skills:     store,
	}, nil
}

func newClient(base string, cfg config.Config) *openai.Client {
	return openai.New(openai.Config{
		BaseURL:            cfg.BaseURL,
		Model:              cfg.Model,
		APIKey:             cfg.APIKey,
		TimeoutSeconds:     cfg.TimeoutSeconds,
		CAFile:             absMaybe(base, cfg.CAFile),
		InsecureSkipVerify: cfg.InsecureSkipVerify,
		Headers:            cfg.Headers,
		Reasoning:          cfg.Reasoning,
	})
}

func createAgent(env *runtimeEnv, prompter tools.Prompter) (*agent.Agent, *tools.Runtime, error) {
	toolRuntime, err := tools.NewRuntime(env.cfg, env.baseDir, prompter, env.skills)
	if err != nil {
		return nil, nil, err
	}
	toolRuntime.DetectPowerShell()
	registry := tools.RegisterAll(toolRuntime)
	conversationState := &conversation.Conversation{}
	return agent.New(env.active, env.client, registry, toolRuntime, conversationState, os.Stdout), toolRuntime, nil
}

func chat(env *runtimeEnv) error {
	reader := bufio.NewReader(os.Stdin)
	prompter := &tools.ConsolePrompter{Reader: reader, Out: os.Stdout}
	ag, _, err := createAgent(env, prompter)
	if err != nil {
		return err
	}
	printBanner(env, ag)
	for {
		fmt.Printf("[%s]> ", env.active.Model)
		line, readErr := reader.ReadString('\n')
		if readErr != nil {
			if errors.Is(readErr, os.ErrClosed) {
				return nil
			}
			return nil
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		switch {
		case line == "/quit" || line == "/exit":
			return nil
		case line == "/help":
			chatHelp()
			continue
		case line == "/status":
			fmt.Print(ag.Status())
			continue
		case line == "/mode":
			fmt.Printf("output mode: %s\n", config.NormalizeOutputMode(env.cfg.Output.Mode))
			continue
		case line == "/think":
			fmt.Println("reasoning:", reasoningLabel(ag.Config.Reasoning))
			continue
		case strings.HasPrefix(line, "/think "):
			if thinkErr := setThinking(env, ag, strings.TrimSpace(strings.TrimPrefix(line, "/think "))); thinkErr != nil {
				fmt.Println("think error:", thinkErr)
			}
			continue
		case strings.HasPrefix(line, "/mode "):
			mode := config.NormalizeOutputMode(strings.TrimSpace(strings.TrimPrefix(line, "/mode ")))
			env.cfg.Output.Mode = mode
			env.active.Output.Mode = mode
			ag.Config.Output.Mode = mode
			fmt.Println("output mode:", mode)
			continue
		case line == "/clear" || line == "/new":
			ag.Conversation.Reset()
			fmt.Println("current session history cleared")
			continue
		case line == "/skills":
			printSkills(env.skills)
			continue
		case line == "/skills reload":
			store, reloadErr := skills.LoadDir(absMaybe(env.baseDir, env.cfg.Skills.Dir))
			if reloadErr != nil {
				fmt.Println("skills reload error:", reloadErr)
				continue
			}
			env.skills = store
			ag.Runtime.Skills = store
			fmt.Printf("skills reloaded: %d\n", len(store.Skills))
			continue
		case strings.HasPrefix(line, "/skill "):
			name := strings.TrimSpace(strings.TrimPrefix(line, "/skill "))
			showSkill(env.skills, name)
			continue
		case line == "/model":
			printModels(env)
			continue
		case strings.HasPrefix(line, "/model "):
			name := strings.TrimSpace(strings.TrimPrefix(line, "/model "))
			if switchErr := switchModel(env, name); switchErr != nil {
				fmt.Println("model error:", switchErr)
			} else {
				ag.Config = env.active
				ag.Client = env.client
			}
			continue
		case line == "/undo":
			path, undoErr := ag.Runtime.UndoLast()
			if undoErr != nil {
				fmt.Println("undo error:", undoErr)
			} else {
				fmt.Println("restored:", path)
			}
			continue
		}
		if err := ag.RunTurn(context.Background(), line); err != nil {
			fmt.Println("error:", err)
		}
	}
}

func runOnce(env *runtimeEnv, args []string) error {
	allowAll := false
	var taskParts []string
	for _, arg := range args {
		switch arg {
		case "--yes", "-y":
			allowAll = true
		default:
			taskParts = append(taskParts, arg)
		}
	}
	task := strings.TrimSpace(strings.Join(taskParts, " "))
	if task == "" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		task = strings.TrimSpace(string(data))
	}
	if task == "" {
		return errors.New(`usage: w7a run [--yes] "<task>"`)
	}
	prompter := &tools.ConsolePrompter{
		Reader:         bufio.NewReader(os.Stdin),
		Out:            os.Stdout,
		NonInteractive: !allowAll,
		AllowAll:       allowAll,
	}
	ag, _, err := createAgent(env, prompter)
	if err != nil {
		return err
	}
	return ag.RunTurn(context.Background(), task)
}

func listTools(env *runtimeEnv) error {
	prompter := &tools.ConsolePrompter{NonInteractive: true}
	ag, _, err := createAgent(env, prompter)
	if err != nil {
		return err
	}
	fmt.Println(tools.FormatSpecs(ag.Tools.Specs()))
	return nil
}

func skillsCommand(env *runtimeEnv, args []string) error {
	if len(args) == 0 || args[0] == "list" {
		printSkills(env.skills)
		return nil
	}
	switch args[0] {
	case "show":
		if len(args) < 2 {
			return errors.New("usage: agent skills show <name>")
		}
		return showSkill(env.skills, args[1])
	case "reload":
		store, err := skills.LoadDir(absMaybe(env.baseDir, env.cfg.Skills.Dir))
		if err != nil {
			return err
		}
		env.skills = store
		fmt.Printf("skills reloaded: %d\n", len(store.Skills))
		return nil
	default:
		return fmt.Errorf("unknown skills command %q", args[0])
	}
}

func printSkills(store *skills.Store) {
	if store == nil || len(store.Skills) == 0 {
		fmt.Println("no skills found")
		return
	}
	for _, skill := range store.Skills {
		marker := ""
		if skill.Always {
			marker = " [always]"
		}
		desc := skill.Description
		if len(desc) > 100 {
			desc = string([]rune(desc)[:100]) + "..."
		}
		fmt.Printf("%s%s\t%s\n", skill.Name, marker, desc)
	}
}

func showSkill(store *skills.Store, name string) error {
	skill, ok := store.Get(name)
	if !ok {
		return fmt.Errorf("unknown skill %q", name)
	}
	fmt.Printf("# %s\npath: %s\nalways: %t\n\n%s\n", skill.Name, skill.Path, skill.Always, skill.Raw)
	return nil
}

func modelCommand(env *runtimeEnv, args []string) error {
	if len(args) == 0 || args[0] == "current" {
		fmt.Printf("active model: %s (%s)\n", env.active.Model, env.active.BaseURL)
		if env.cfg.ActiveModel != "" {
			fmt.Println("profile:", env.cfg.ActiveModel)
		}
		return nil
	}
	switch args[0] {
	case "list":
		printModels(env)
		return nil
	case "use":
		if len(args) < 2 {
			return errors.New("usage: agent model use <name>")
		}
		return switchModel(env, args[1])
	default:
		return fmt.Errorf("unknown model command %q", args[0])
	}
}

func switchModel(env *runtimeEnv, name string) error {
	if name == "" || name == "default" {
		env.cfg.ActiveModel = ""
	} else if _, ok := env.cfg.Models[name]; !ok {
		return fmt.Errorf("unknown model profile %q", name)
	} else {
		env.cfg.ActiveModel = name
	}
	if err := config.Save(env.configPath, env.cfg); err != nil {
		return err
	}
	env.active = env.cfg.ResolveModel("")
	env.client = newClient(env.baseDir, env.active)
	fmt.Printf("switched model: %s\n", env.active.Model)
	return nil
}

var reasoningStyles = map[string]bool{
	"deepseek": true,
	"openai":   true,
	"qwen":     true,
	"glm":      true,
	"custom":   true,
}

// setThinking applies a session-only reasoning override. It never writes the
// config file: /model switches rebuild the client from the stored profile.
func setThinking(env *runtimeEnv, ag *agent.Agent, arg string) error {
	fields := strings.Fields(strings.ToLower(arg))
	if len(fields) == 0 || len(fields) > 2 {
		return errors.New("usage: /think <off|low|medium|high|max> or /think <style> <level>")
	}
	rc := env.active.Reasoning
	if len(fields) == 1 {
		if reasoningStyles[fields[0]] {
			rc.Style = fields[0]
		} else {
			rc.Effort = fields[0]
		}
	} else {
		if !reasoningStyles[fields[0]] {
			return fmt.Errorf("unknown reasoning style %q (deepseek|openai|qwen|glm|custom)", fields[0])
		}
		rc.Style = fields[0]
		rc.Effort = fields[1]
	}
	rc = config.NormalizeReasoning(rc)
	if !rc.Enabled() && rc.Effort != "" && rc.Effort != "off" {
		return errors.New("no reasoning style configured; use /think <style> <level>, e.g. /think deepseek high")
	}
	env.active.Reasoning = rc
	ag.Config.Reasoning = rc
	ag.Client.SetReasoning(rc)
	fmt.Println("reasoning:", reasoningLabel(rc))
	return nil
}

func reasoningLabel(rc config.ReasoningConfig) string {
	if !rc.Enabled() {
		return "off"
	}
	effort := rc.Effort
	if effort == "" {
		effort = "auto"
	}
	state := "unverified"
	if rc.Verified {
		state = "verified"
	}
	return fmt.Sprintf("%s/%s (%s)", rc.Style, effort, state)
}

func printModels(env *runtimeEnv) {
	if len(env.cfg.Models) == 0 {
		fmt.Printf("default: %s (%s)\n", env.cfg.Model, env.cfg.BaseURL)
		return
	}
	for name, profile := range env.cfg.Models {
		marker := " "
		if name == env.cfg.ActiveModel {
			marker = "*"
		}
		modelName := profile.Model
		if modelName == "" {
			modelName = env.cfg.Model
		}
		baseURL := profile.BaseURL
		if baseURL == "" {
			baseURL = env.cfg.BaseURL
		}
		fmt.Printf("%s %s: %s (%s)\n", marker, name, modelName, baseURL)
	}
}

func printBanner(env *runtimeEnv, ag *agent.Agent) {
	fmt.Println("w7a - AI Agent for Windows 7 v" + version)
	fmt.Printf("Model: %s", env.active.Model)
	if env.cfg.ActiveModel != "" {
		fmt.Printf(" profile=%s", env.cfg.ActiveModel)
	}
	fmt.Println()
	fmt.Printf("Workspace: %s\n", ag.Runtime.Workspace)
	fmt.Printf("Tools: %d, skills: %d, output: %s, history: in-memory only\n",
		len(ag.Tools.Tools()), len(env.skills.Skills), config.NormalizeOutputMode(env.cfg.Output.Mode))
	fmt.Println("Type /help for commands, /status for context, /quit to exit.")
}

func baseDir() string {
	cwd, _ := os.Getwd()
	if home := strings.TrimSpace(os.Getenv("W7A_HOME")); home != "" {
		if !filepath.IsAbs(home) {
			home = filepath.Join(cwd, home)
		}
		return filepath.Clean(home)
	}
	exeDir := cwd
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	if hasConfigDir(exeDir) {
		return exeDir
	}
	if hasConfigDir(cwd) {
		return cwd
	}
	return exeDir
}

func hasConfigDir(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "config"))
	return err == nil && info.IsDir()
}

func absMaybe(base, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	if len(path) > 1 && path[1] == ':' {
		return path
	}
	return filepath.Join(base, path)
}

func usage() {
	fmt.Println(`w7a - AI Agent for Windows 7

Usage:
  w7a chat
  w7a run [--yes] "<task>"
  w7a tools
  w7a skills [list|show <name>|reload]
  w7a model list
  w7a model use <name>
  w7a version

Chat commands:
  /help
  /status
  /clear | /new
  /skills
  /skills reload
  /skill <name>
  /model
  /model <name>
  /mode [prompt|markdown]
  /think [style] [level]
  /undo
  /quit`)
}

func chatHelp() {
	fmt.Println(`Chat commands:
  /status        show model, workspace, tools, and history usage
  /clear /new    clear the current in-memory session
  /skills        list available skills
  /skills reload reload skill files from disk
  /skill <name>  print a skill's full content
  /model         list model profiles
  /model <name>  switch model profile and save config
  /mode          show the current output mode
  /mode <mode>   set output mode for this session: prompt or markdown
  /think         show reasoning style and effort
  /think <level> set effort: off|low|medium|high|max
  /think <style> <level> set dialect (deepseek|openai|qwen|glm|custom) and effort
  /undo          restore the last file backup in this session
  /quit          exit`)
}
