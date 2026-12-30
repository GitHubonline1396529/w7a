package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"w7a/internal/skills"
)

type Config struct {
	BaseURL            string                  `json:"base_url"`
	Model              string                  `json:"model"`
	ActiveModel        string                  `json:"active_model"`
	Models             map[string]ModelProfile `json:"models"`
	APIKey             string                  `json:"api_key"`
	TimeoutSeconds     int                     `json:"timeout_seconds"`
	MaxOutputTokens    int                     `json:"max_output_tokens"`
	CAFile             string                  `json:"ca_file"`
	InsecureSkipVerify bool                    `json:"insecure_skip_verify"`
	Headers            map[string]string       `json:"headers"`
	Reasoning          ReasoningConfig         `json:"reasoning"`
	LLM                LLMConfig               `json:"llm"`
	Tools              ToolsConfig             `json:"tools"`
	Command            CommandConfig           `json:"command"`
	Memory             MemoryConfig            `json:"memory"`
	Skills             SkillsConfig            `json:"skills"`
	Output             OutputConfig            `json:"output"`
	Prompt             PromptConfig            `json:"prompt"`
}

type ModelProfile struct {
	BaseURL         string            `json:"base_url"`
	Model           string            `json:"model"`
	APIKey          string            `json:"api_key"`
	Headers         map[string]string `json:"headers"`
	Reasoning       *ReasoningConfig  `json:"reasoning,omitempty"`
	ContextWindow   int               `json:"context_window,omitempty"`
	MaxOutputTokens int               `json:"max_output_tokens,omitempty"`
	Stream          *bool             `json:"stream,omitempty"`
}

// LLMConfig controls transport behavior of the chat client. TimeoutSeconds at
// the top level is the total per-request budget (including retries); the
// values here split out header/idle detection and retry policy.
type LLMConfig struct {
	Stream               bool `json:"stream"`
	HeaderTimeoutSeconds int  `json:"header_timeout_seconds"`
	IdleTimeoutSeconds   int  `json:"idle_timeout_seconds"`
	MaxRetries           int  `json:"max_retries"`
	RetryBaseMs          int  `json:"retry_base_ms"`
}

// ReasoningConfig controls the "thinking" extension of OpenAI-compatible
// endpoints. Style selects the wire dialect; an empty style disables the
// feature and keeps the request body identical to a build without it.
type ReasoningConfig struct {
	Style        string                     `json:"style"`
	Effort       string                     `json:"effort"`
	BudgetTokens int                        `json:"budget_tokens"`
	MaxTokens    int                        `json:"max_tokens"`
	Show         *bool                      `json:"show"`
	Replay       string                     `json:"replay"`
	Verified     bool                       `json:"verified"`
	ExtraBody    map[string]json.RawMessage `json:"extra_body"`
}

var reasoningStyles = map[string]bool{
	"": true, "deepseek": true, "openai": true, "qwen": true, "glm": true, "custom": true,
}

// NormalizeReasoning canonicalizes user input. Unknown styles disable the
// feature instead of guessing a dialect: a wrong guess fails silently.
func NormalizeReasoning(rc ReasoningConfig) ReasoningConfig {
	style := strings.ToLower(strings.TrimSpace(rc.Style))
	switch style {
	case "off", "none", "disabled", "false":
		style = ""
	}
	if !reasoningStyles[style] {
		style = ""
	}
	rc.Style = style

	effort := strings.ToLower(strings.TrimSpace(rc.Effort))
	switch effort {
	case "auto", "default":
		effort = ""
	case "none", "disabled":
		effort = "off"
	case "minimal":
		effort = "low"
	case "xhigh", "extra-high", "extra_high":
		effort = "max"
	}
	switch effort {
	case "", "off", "low", "medium", "high", "max":
	default:
		effort = ""
	}
	rc.Effort = effort

	switch strings.ToLower(strings.TrimSpace(rc.Replay)) {
	case "always":
		rc.Replay = "always"
	case "tool_turns_only", "tools":
		rc.Replay = "tool_turns_only"
	default:
		rc.Replay = "never"
	}
	if rc.BudgetTokens < 0 {
		rc.BudgetTokens = 0
	}
	if rc.MaxTokens < 0 {
		rc.MaxTokens = 0
	}
	return rc
}

func (rc ReasoningConfig) Enabled() bool { return rc.Style != "" }

func (rc ReasoningConfig) ShowThinking() bool { return rc.Show == nil || *rc.Show }

func mergeReasoning(base, over ReasoningConfig) ReasoningConfig {
	merged := NormalizeReasoning(base)
	o := NormalizeReasoning(over)
	if strings.TrimSpace(over.Style) != "" {
		merged.Style = o.Style
	}
	if strings.TrimSpace(over.Effort) != "" {
		merged.Effort = o.Effort
	}
	if over.BudgetTokens > 0 {
		merged.BudgetTokens = over.BudgetTokens
	}
	if over.MaxTokens > 0 {
		merged.MaxTokens = over.MaxTokens
	}
	if over.Show != nil {
		merged.Show = over.Show
	}
	if strings.TrimSpace(over.Replay) != "" {
		merged.Replay = o.Replay
	}
	merged.Verified = over.Verified
	if over.ExtraBody != nil {
		merged.ExtraBody = over.ExtraBody
	}
	return merged
}

type ToolsConfig struct {
	Workspace               string   `json:"workspace"`
	ConfirmOutsideWorkspace bool     `json:"confirm_outside_workspace"`
	ConfirmWrites           bool     `json:"confirm_writes"`
	RequireReadBeforeWrite  bool     `json:"require_read_before_write"`
	MaxRounds               int      `json:"max_rounds"`
	MaxCallsPerRound        int      `json:"max_calls_per_round"`
	MaxReadBytes            int64    `json:"max_read_bytes"`
	MaxWriteBytes           int64    `json:"max_write_bytes"`
	MaxReadChars            int      `json:"max_read_chars"`
	MaxToolOutputChars      int      `json:"max_tool_output_chars"`
	MaxSearchResults        int      `json:"max_search_results"`
	BackupDir               string   `json:"backup_dir"`
	ArtifactDir             string   `json:"artifact_dir"`
	BackupLimit             int      `json:"backup_limit"`
	BackupMaxBytes          int64    `json:"backup_max_bytes"`
	NewFileEncoding         string   `json:"new_file_encoding"`
	DefaultEncoding         string   `json:"default_encoding"`
	ProtectedPaths          []string `json:"protected_paths"`
}

type CommandConfig struct {
	Enabled               bool     `json:"enabled"`
	Shell                 string   `json:"shell"`
	PowerShellPath        string   `json:"powershell_path"`
	PowerShellVersion     string   `json:"powershell_version"`
	FallbackToCmd         bool     `json:"fallback_to_cmd"`
	FastPath              bool     `json:"fast_path"`
	UseEncodedCommand     bool     `json:"use_encoded_command"`
	ExecutionPolicyBypass bool     `json:"execution_policy_bypass"`
	TimeoutSeconds        int      `json:"timeout_seconds"`
	MaxOutputBytes        int      `json:"max_output_bytes"`
	OutputEncoding        string   `json:"output_encoding"`
	ConfirmPrefixes       []string `json:"confirm_prefixes"`
	ConfirmCmdlets        []string `json:"confirm_cmdlets"`
	ConfirmPatterns       []string `json:"confirm_patterns"`
	BlockedPrefixes       []string `json:"blocked_prefixes"`
	AlwaysConfirm         bool     `json:"always_confirm"`
	AuditLog              string   `json:"audit_log"`
	MaxToolRounds         int      `json:"max_tool_rounds"`
}

type MemoryConfig struct {
	TokenBudget        bool    `json:"token_budget"`
	ContextWindow      int     `json:"context_window"`
	CompactAt          float64 `json:"compact_at"`
	CompactKeep        int     `json:"compact_keep"`
	MaxTurns           int     `json:"max_turns"`
	MaxChars           int     `json:"max_chars"`
	MaxMessageChars    int     `json:"max_message_chars"`
	MaxToolResultChars int     `json:"max_tool_result_chars"`
	PruneToolResults   bool    `json:"prune_tool_results"`
}

type SkillsConfig struct {
	Enabled                 bool              `json:"enabled"`
	Dir                     string            `json:"dir"`
	CatalogDescriptionChars int               `json:"catalog_description_chars"`
	MaxChars                int               `json:"max_chars"`
	AlwaysMaxChars          int               `json:"always_max_chars"`
	MaxFiles                int               `json:"max_files"`
	TrustedRead             bool              `json:"trusted_read"`
	Overrides               map[string]string `json:"overrides"`
}

type OutputConfig struct {
	Mode string `json:"mode"`
}

// PromptConfig controls what the agent is told about its environment.
// TargetOS is the compatibility target, which is not necessarily the machine
// w7a runs on: "auto" follows the runtime host.
type PromptConfig struct {
	TargetOS string `json:"target_os"`
}

// NormalizeTargetOS canonicalizes a target_os value. The second result is
// false when the value is not recognised.
func NormalizeTargetOS(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto", "detect", "host", "runtime":
		return "auto", true
	case "win7", "windows7", "windows 7", "windows-7", "6.1", "7":
		return "win7", true
	case "win8", "windows8", "windows 8", "windows-8", "6.2", "6.3", "8", "8.1", "windows 8.1":
		return "win8", true
	case "win10", "windows10", "windows 10", "windows-10", "10", "10.0":
		return "win10", true
	case "win11", "windows11", "windows 11", "windows-11", "11":
		return "win11", true
	default:
		return "", false
	}
}

// ResolveTarget returns the effective compatibility target. "auto" follows the
// runtime host.
func ResolveTarget(target, hostFamily string) string {
	normalized, ok := NormalizeTargetOS(target)
	if !ok || normalized == "auto" {
		if hostFamily == "" {
			return "windows"
		}
		return hostFamily
	}
	return normalized
}

func NormalizeOutputMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "markdown", "md":
		return "markdown"
	case "", "prompt", "plain", "text":
		return "prompt"
	default:
		return "prompt"
	}
}

func Default() Config {
	return Config{
		BaseURL:         "http://127.0.0.1:8000/v1/chat/completions",
		Model:           "local-model",
		TimeoutSeconds:  600,
		MaxOutputTokens: 4096,
		Headers:         map[string]string{},
		Models:          map[string]ModelProfile{},
		Reasoning:       ReasoningConfig{Replay: "never"},
		LLM: LLMConfig{
			Stream:               false,
			HeaderTimeoutSeconds: 60,
			IdleTimeoutSeconds:   45,
			MaxRetries:           3,
			RetryBaseMs:          500,
		},
		Tools: ToolsConfig{
			Workspace:               ".",
			ConfirmOutsideWorkspace: true,
			ConfirmWrites:           false,
			RequireReadBeforeWrite:  true,
			MaxRounds:               12,
			MaxCallsPerRound:        8,
			MaxReadBytes:            2 * 1024 * 1024,
			MaxWriteBytes:           5 * 1024 * 1024,
			MaxReadChars:            24000,
			MaxToolOutputChars:      24000,
			MaxSearchResults:        100,
			BackupDir:               filepath.Join(".w7a", "backups"),
			ArtifactDir:             filepath.Join(".w7a", "artifacts"),
			BackupLimit:             20,
			BackupMaxBytes:          10 * 1024 * 1024,
			NewFileEncoding:         "utf-8",
			DefaultEncoding:         "auto",
			ProtectedPaths: []string{
				`C:\Windows\System32\config`,
				`C:\Windows\System32\drivers`,
				`C:\Windows\WinSxS`,
				`C:\Boot`,
			},
		},
		Command: CommandConfig{
			Enabled:           true,
			Shell:             "powershell",
			PowerShellVersion: "auto",
			FallbackToCmd:     true,
			FastPath:          true,
			UseEncodedCommand: true,
			TimeoutSeconds:    60,
			MaxOutputBytes:    65536,
			OutputEncoding:    "auto",
			ConfirmPrefixes:   []string{"del", "erase", "format", "reg", "net", "netsh", "wmic", "shutdown", "sc", "takeown", "icacls", "diskpart", "cipher"},
			ConfirmCmdlets: []string{
				"remove-item", "move-item", "rename-item", "copy-item",
				"set-content", "add-content", "out-file", "new-item", "clear-content",
				"set-item", "set-itemproperty", "new-itemproperty", "remove-itemproperty",
				"invoke-expression", "start-process", "stop-process",
				"add-type", "set-executionpolicy", "set-service", "start-service", "stop-service",
				"stop-computer", "restart-computer",
			},
			ConfirmPatterns: []string{
				"frombase64string", "-encodedcommand", "iex ", "downloadstring",
				"scriptblock", "[system.", "::",
			},
			BlockedPrefixes: []string{},
			AlwaysConfirm:   false,
			AuditLog:        filepath.Join("logs", "commands.log"),
		},
		Memory: MemoryConfig{
			TokenBudget:        true,
			ContextWindow:      262144,
			CompactAt:          0.6,
			CompactKeep:        12,
			MaxTurns:           8,
			MaxChars:           24000,
			MaxMessageChars:    16000,
			MaxToolResultChars: 8000,
			PruneToolResults:   true,
		},
		Skills: SkillsConfig{
			Enabled:                 true,
			Dir:                     "skills",
			CatalogDescriptionChars: 300,
			MaxChars:                12000,
			AlwaysMaxChars:          2500,
			MaxFiles:                20,
			TrustedRead:             true,
			Overrides:               map[string]string{},
		},
		Output: OutputConfig{Mode: "prompt"},
		Prompt: PromptConfig{TargetOS: "auto"},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	// Leave MaxRounds at zero so a legacy command.max_tool_rounds value can be
	// mapped when tools.max_rounds is absent.
	cfg.Tools.MaxRounds = 0
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			applyDefaults(&cfg)
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if err := validate(&cfg); err != nil {
		return cfg, err
	}
	applyDefaults(&cfg)
	return cfg, nil
}

func validate(cfg *Config) error {
	if value := strings.TrimSpace(cfg.Prompt.TargetOS); value != "" {
		if _, ok := NormalizeTargetOS(value); !ok {
			return fmt.Errorf("prompt.target_os %q is invalid; use auto, win7, win8, win10, or win11", value)
		}
	}
	for name, mode := range cfg.Skills.Overrides {
		if _, ok := skills.ParseMode(mode); !ok {
			return fmt.Errorf("skills.overrides[%q] = %q is invalid; use always, catalog, or off", name, mode)
		}
	}
	return nil
}

func Save(path string, cfg Config) error {
	applyDefaults(&cfg)
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}

func applyDefaults(cfg *Config) {
	def := Default()
	if cfg.BaseURL == "" {
		cfg.BaseURL = def.BaseURL
	}
	if cfg.Model == "" {
		cfg.Model = def.Model
	}
	if cfg.TimeoutSeconds == 0 {
		cfg.TimeoutSeconds = def.TimeoutSeconds
	}
	if cfg.MaxOutputTokens <= 0 {
		cfg.MaxOutputTokens = def.MaxOutputTokens
	}
	if cfg.LLM.HeaderTimeoutSeconds == 0 {
		cfg.LLM.HeaderTimeoutSeconds = def.LLM.HeaderTimeoutSeconds
	}
	if cfg.LLM.IdleTimeoutSeconds == 0 {
		cfg.LLM.IdleTimeoutSeconds = def.LLM.IdleTimeoutSeconds
	}
	if cfg.LLM.MaxRetries == 0 {
		cfg.LLM.MaxRetries = def.LLM.MaxRetries
	}
	if cfg.LLM.RetryBaseMs <= 0 {
		cfg.LLM.RetryBaseMs = def.LLM.RetryBaseMs
	}
	if cfg.Headers == nil {
		cfg.Headers = map[string]string{}
	}
	if cfg.Models == nil {
		cfg.Models = map[string]ModelProfile{}
	}

	if cfg.Tools.Workspace == "" {
		cfg.Tools.Workspace = def.Tools.Workspace
	}
	if cfg.Tools.MaxRounds <= 0 {
		cfg.Tools.MaxRounds = cfg.Command.MaxToolRounds
		if cfg.Tools.MaxRounds <= 0 {
			cfg.Tools.MaxRounds = def.Tools.MaxRounds
		}
	}
	if cfg.Tools.MaxCallsPerRound <= 0 {
		cfg.Tools.MaxCallsPerRound = def.Tools.MaxCallsPerRound
	}
	if cfg.Tools.MaxReadBytes <= 0 {
		cfg.Tools.MaxReadBytes = def.Tools.MaxReadBytes
	}
	if cfg.Tools.MaxWriteBytes <= 0 {
		cfg.Tools.MaxWriteBytes = def.Tools.MaxWriteBytes
	}
	if cfg.Tools.MaxReadChars <= 0 {
		cfg.Tools.MaxReadChars = def.Tools.MaxReadChars
	}
	if cfg.Tools.MaxToolOutputChars <= 0 {
		cfg.Tools.MaxToolOutputChars = def.Tools.MaxToolOutputChars
	}
	if cfg.Tools.MaxSearchResults <= 0 {
		cfg.Tools.MaxSearchResults = def.Tools.MaxSearchResults
	}
	if cfg.Tools.BackupDir == "" {
		cfg.Tools.BackupDir = def.Tools.BackupDir
	}
	if cfg.Tools.ArtifactDir == "" {
		cfg.Tools.ArtifactDir = def.Tools.ArtifactDir
	}
	if cfg.Tools.BackupLimit <= 0 {
		cfg.Tools.BackupLimit = def.Tools.BackupLimit
	}
	if cfg.Tools.BackupMaxBytes <= 0 {
		cfg.Tools.BackupMaxBytes = def.Tools.BackupMaxBytes
	}
	if cfg.Tools.NewFileEncoding == "" {
		cfg.Tools.NewFileEncoding = def.Tools.NewFileEncoding
	}
	if cfg.Tools.DefaultEncoding == "" {
		cfg.Tools.DefaultEncoding = def.Tools.DefaultEncoding
	}
	if cfg.Tools.ProtectedPaths == nil {
		cfg.Tools.ProtectedPaths = def.Tools.ProtectedPaths
	}

	if cfg.Command.Shell == "" {
		cfg.Command.Shell = def.Command.Shell
	}
	shell := strings.ToLower(strings.TrimSpace(cfg.Command.Shell))
	switch shell {
	case "ps", "powershell", "pwsh":
		cfg.Command.Shell = "powershell"
	case "cmd", "cmd.exe", "command":
		cfg.Command.Shell = "cmd"
	default:
		cfg.Command.Shell = def.Command.Shell
	}
	if cfg.Command.PowerShellVersion == "" {
		cfg.Command.PowerShellVersion = def.Command.PowerShellVersion
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Command.PowerShellVersion)) {
	case "auto", "detect":
		cfg.Command.PowerShellVersion = "auto"
	case "2", "2.0", "win7":
		cfg.Command.PowerShellVersion = "2.0"
	default:
		cfg.Command.PowerShellVersion = strings.TrimSpace(cfg.Command.PowerShellVersion)
	}
	if cfg.Command.TimeoutSeconds <= 0 {
		cfg.Command.TimeoutSeconds = def.Command.TimeoutSeconds
	}
	if cfg.Command.MaxOutputBytes <= 0 {
		cfg.Command.MaxOutputBytes = def.Command.MaxOutputBytes
	}
	if cfg.Command.OutputEncoding == "" {
		cfg.Command.OutputEncoding = def.Command.OutputEncoding
	}
	if cfg.Command.ConfirmPrefixes == nil {
		cfg.Command.ConfirmPrefixes = def.Command.ConfirmPrefixes
	}
	if cfg.Command.ConfirmCmdlets == nil {
		cfg.Command.ConfirmCmdlets = def.Command.ConfirmCmdlets
	}
	if cfg.Command.ConfirmPatterns == nil {
		cfg.Command.ConfirmPatterns = def.Command.ConfirmPatterns
	}
	if cfg.Command.BlockedPrefixes == nil {
		cfg.Command.BlockedPrefixes = def.Command.BlockedPrefixes
	}
	if cfg.Command.AuditLog == "" {
		cfg.Command.AuditLog = def.Command.AuditLog
	}

	if cfg.Memory.ContextWindow <= 0 {
		cfg.Memory.ContextWindow = def.Memory.ContextWindow
	}
	if cfg.Memory.CompactAt <= 0 {
		cfg.Memory.CompactAt = def.Memory.CompactAt
	}
	if cfg.Memory.CompactAt < 0.3 {
		cfg.Memory.CompactAt = 0.3
	}
	if cfg.Memory.CompactAt > 0.9 {
		cfg.Memory.CompactAt = 0.9
	}
	if cfg.Memory.CompactKeep <= 0 {
		cfg.Memory.CompactKeep = def.Memory.CompactKeep
	}
	if cfg.Memory.MaxTurns <= 0 {
		cfg.Memory.MaxTurns = def.Memory.MaxTurns
	}
	if cfg.Memory.MaxChars <= 0 {
		cfg.Memory.MaxChars = def.Memory.MaxChars
	}
	if cfg.Memory.MaxMessageChars <= 0 {
		cfg.Memory.MaxMessageChars = def.Memory.MaxMessageChars
	}
	if cfg.Memory.MaxToolResultChars <= 0 {
		cfg.Memory.MaxToolResultChars = def.Memory.MaxToolResultChars
	}

	if cfg.Skills.Dir == "" {
		cfg.Skills.Dir = def.Skills.Dir
	}
	if cfg.Skills.CatalogDescriptionChars <= 0 {
		cfg.Skills.CatalogDescriptionChars = def.Skills.CatalogDescriptionChars
	}
	if cfg.Skills.MaxChars <= 0 {
		cfg.Skills.MaxChars = def.Skills.MaxChars
	}
	if cfg.Skills.AlwaysMaxChars <= 0 {
		cfg.Skills.AlwaysMaxChars = def.Skills.AlwaysMaxChars
	}
	if cfg.Skills.MaxFiles <= 0 {
		cfg.Skills.MaxFiles = def.Skills.MaxFiles
	}
	if cfg.Skills.Overrides == nil {
		cfg.Skills.Overrides = map[string]string{}
	}
	for name, mode := range cfg.Skills.Overrides {
		parsed, ok := skills.ParseMode(mode)
		if !ok {
			delete(cfg.Skills.Overrides, name)
			continue
		}
		cfg.Skills.Overrides[name] = string(parsed)
	}
	if cfg.Prompt.TargetOS == "" {
		cfg.Prompt.TargetOS = def.Prompt.TargetOS
	}
	if normalized, ok := NormalizeTargetOS(cfg.Prompt.TargetOS); ok {
		cfg.Prompt.TargetOS = normalized
	} else {
		cfg.Prompt.TargetOS = def.Prompt.TargetOS
	}
	cfg.Output.Mode = NormalizeOutputMode(cfg.Output.Mode)
	cfg.Reasoning = NormalizeReasoning(cfg.Reasoning)
}

func (cfg Config) ResolveModel(name string) Config {
	applyDefaults(&cfg)
	if name == "" {
		name = cfg.ActiveModel
	}
	if name == "" {
		return cfg
	}
	profile, ok := cfg.Models[name]
	if !ok {
		return cfg
	}
	if profile.BaseURL != "" {
		cfg.BaseURL = profile.BaseURL
	}
	if profile.Model != "" {
		cfg.Model = profile.Model
	}
	if profile.APIKey != "" {
		cfg.APIKey = profile.APIKey
	}
	if profile.Headers != nil {
		merged := map[string]string{}
		for k, v := range cfg.Headers {
			merged[k] = v
		}
		for k, v := range profile.Headers {
			merged[k] = v
		}
		cfg.Headers = merged
	}
	if profile.Reasoning != nil {
		cfg.Reasoning = mergeReasoning(cfg.Reasoning, *profile.Reasoning)
	}
	if profile.ContextWindow > 0 {
		cfg.Memory.ContextWindow = profile.ContextWindow
	}
	if profile.MaxOutputTokens > 0 {
		cfg.MaxOutputTokens = profile.MaxOutputTokens
	}
	if profile.Stream != nil {
		cfg.LLM.Stream = *profile.Stream
	}
	cfg.ActiveModel = name
	return cfg
}

func DefaultConfigPath(baseDir string) string {
	return filepath.Join(baseDir, "config", "w7a.json")
}

func ExampleConfigPath(baseDir string) string {
	return filepath.Join(baseDir, "config", "w7a.example.json")
}
