# w7a Quickstart

This is the v0.6.2 EXE/CLI edition for Windows 7 SP1 x86/x64.

## Install

1. Unzip the `w7a` folder to a user-writable directory.
2. Copy `config\w7a.example.json` to `config\w7a.json`.
3. Edit `config\w7a.json`:
   - `base_url`: internal OpenAI-compatible `/v1/chat/completions` endpoint
   - `model`: internal model name
   - `api_key`: leave empty if the gateway does not require it
4. Run `w7a64.exe` on 64-bit Windows, or `w7a32.exe` on 32-bit Windows:

```bat
w7a64.exe chat
```

### Environment overrides

For temporary endpoints or benchmarks, set these instead of editing the config
file. They win over the active model profile:

| Variable | Effect |
|---|---|
| `W7A_BASE_URL` | Chat completions URL |
| `W7A_MODEL` | Model ID |
| `W7A_API_KEY` | API key (never written to logs) |
| `W7A_ACTIVE_MODEL` | Model profile name |
| `W7A_PERF=1` | Append per-turn JSONL to `.w7a\logs\perf.jsonl` |
| `W7A_NO_STARTUP=1` | Hide the `Startup: Nms` line |

`w7a`, `w7a run`, and `w7a tools` print their startup time by default
(`w7a run`/`tools` use stderr so stdout stays clean).

### Context budget

New installs default to token-budget mode with a 262144-token window:

```json
"max_output_tokens": 4096,
"memory": {
  "token_budget": true,
  "context_window": 262144,
  "compact_at": 0.6,
  "compact_keep": 12
}
```

- `context_window` and `max_output_tokens` can be overridden in a model
  profile (`models.<name>.context_window`, `.max_output_tokens`).
- Set `memory.token_budget: false` to return to the old character/turn limits.
- In `chat`: `/context` shows estimated/calibrated tokens, cache hit and prefix
  stats; `/compact` summarizes older turns immediately.

### Transport and retries

```json
"timeout_seconds": 600,
"llm": {
  "stream": false,
  "header_timeout_seconds": 60,
  "idle_timeout_seconds": 45,
  "max_retries": 3,
  "retry_base_ms": 500
}
```

- `timeout_seconds` is the total request budget including retries. New installs
  default to 600; an existing config that explicitly sets 120 stays at 120.
- `header_timeout_seconds` applies only to streaming requests; non-streaming
  requests wait for headers until the total timeout.
- `idle_timeout_seconds` resets whenever bytes arrive: after headers for a
  stream, at the first body byte for non-streaming.
- `408`/`425`/`429`/`5xx` and retryable network errors are retried up to
  `max_retries`; `Retry-After` wins, otherwise exponential backoff with jitter.
  Certificate errors, `400`/`401`/`403`/`404`, cancellations, and timeouts are
  not retried.
- `400` responses drop optional `stream_options`, `stream`, or reasoning fields
  one at a time and remember that downgrade for the session.
- `llm.stream` defaults to `false`; enable globally or per profile with
  `"stream": true`. Streaming still accumulates the full response before
  parsing tool calls or displaying text; it reduces idle/hang latency and
  reports usage/TTFT. Gateways that reject or ignore streaming fall back to
  plain JSON automatically. Compaction summaries always use non-streaming.

## Common commands

```bat
w7a64.exe chat
w7a64.exe run "读取 config\w7a.json 并总结配置"
w7a64.exe run --yes "在当前目录创建 notes.txt"
w7a64.exe tools
w7a64.exe skills
w7a64.exe skills show win7-compat
w7a64.exe model list
w7a64.exe model use fast
w7a64.exe version
```

## Tools

| Tool | Use |
|---|---|
| `read_file` | Read text with line numbers; use offset/limit for large files |
| `write_file` | Create, overwrite, or append; existing files are backed up |
| `edit_file` | Replace exact text; must be unique unless `replace_all` is true |
| `list_dir` | Inspect a directory |
| `glob` | Find files by pattern, e.g. `**/*.go` |
| `grep` | Search text files with regex or literal text |
| `run_command` | Run a local command |
| `read_skill` | Load a skill's full instructions on demand |

The model writes files through `write_file` / `edit_file`; it is instructed not
to use `echo > file`, `Set-Content`, or `Out-File`.

## Permissions

- Inside the workspace: read/write are normally automatic.
- Outside the workspace: each operation asks for confirmation.
- Overwriting an existing file requires a prior `read_file`.
- High-risk commands, nested shells, encoded commands, and PowerShell file
  redirection ask for confirmation.

Confirmation format:

```text
[permission] run_command
  tool   : run_command
  shell  : PowerShell 2.0
  cwd    : C:\work
  risk   : high-risk cmdlet "remove-item"
  command:
    Remove-Item -Recurse -Force .\dist
  choices: [y] once  [a] always allow "remove-item" this session  [N] no
>
```

`w7a run` is non-interactive by default; use `--yes` only when you intend to
allow confirmations automatically.

## Backups and undo

Overwrites and edits create a snapshot under `.w7a\backups\`. In the current
session, `/undo` restores the most recent snapshot.

## Memory

History is in-memory only. Nothing is loaded from previous runs. Token-budget
mode is the default; when `memory.token_budget` is `false`, the legacy
turn/character limits apply:

```json
"memory": {
  "max_turns": 8,
  "max_chars": 24000,
  "max_message_chars": 16000,
  "max_tool_result_chars": 8000,
  "prune_tool_results": true
}
```

Use `/status` and `/context` to inspect token usage and transport totals, and
`/clear` to start a new in-memory session.

## Reasoning (thinking)

Endpoints disagree on how to turn thinking on and how to set its strength, so
w7a does not guess. Declare the dialect on the model profile:

```json
"models": {
  "deepseek": {
    "reasoning": {
      "style": "deepseek",
      "effort": "high",
      "replay": "never",
      "verified": false
    }
  }
}
```

| `style` | Sends |
|---|---|
| `deepseek` | `thinking:{type}` plus `reasoning_effort` |
| `openai` | `reasoning_effort` |
| `qwen` | `enable_thinking` (plus `thinking_budget`) |
| `glm` | `thinking:{type}` |
| `custom` | only what you put in `extra_body` |

- An empty `style` disables the feature and keeps the request unchanged.
- `effort`: `off`, `low`, `medium`, `high`, `max`, or empty for the endpoint default.
- `replay`: `never` (default), `tool_turns_only`, `always`. Only gateways that
  translate protocols need `always`.
- `verified` flips to `true` only after a real request; `/status` prints
  `verified` or `unverified`.

Chat commands:

```text
/think                   show the current dialect and level
/think high              set the level (session only)
/think deepseek high     set the dialect and level
/think off               ask the endpoint to stop thinking
```

Thinking is printed as `[think] ...` lines, is never parsed for tool calls, and
is not sent back to the endpoint unless `replay` asks for it. A reply that
contains thinking but no answer triggers one retry without the reasoning fields,
then a readable error. DeepSeek direct has been validated on Windows 7; the
other dialects follow vendor docs and stay `unverified` until tested.

## Skills

Skills live under `skills\`. The system prompt contains only names and
descriptions. The model calls `read_skill` when a task matches; full content is
not injected every turn.

`always: true` skills are inlined, but only for short critical rules. Bundled:

- `w7a-tool-call` (always)
- `win7-compat` (always, `targets: win7`)
- `powershell-2` (always, `targets: win7`)
- `file-tools`
- `windows-admin`
- `skill-authoring`

`targets` limits an always skill to a compatibility target. When
`prompt.target_os` does not match, the skill falls back to the catalog: it stays
visible and loadable but is not inlined. `prompt.target_os` defaults to `auto`
(the runtime host); `config/w7a.example.json` ships `win7`.

`skills.overrides` sets any skill to `always`, `catalog`, or `off` without
editing its `SKILL.md`.

Use `w7a skills` to list resolved modes and `w7a skills show <name>` to inspect.

## Output format

The console has no Markdown renderer. The default mode asks the model to answer
in plain text, but the console does not rewrite the response:

```json
"output": {
  "mode": "prompt"
}
```

- `prompt` (default): system prompt asks for plain text; no Markdown parser.
- `markdown`: no plain-text instruction, useful with an external renderer.

If you explicitly ask the model for Markdown, it remains visible and copyable.
Use `/mode prompt` or `/mode markdown` to switch for the current chat session.

## Shell

Default:

```text
powershell.exe -NoLogo -NoProfile -NonInteractive -EncodedCommand <base64>
```

The encoded command avoids CMD quoting problems. To use CMD instead:

```json
"command": {
  "shell": "cmd"
}
```

PowerShell detection:

```json
"command": {
  "powershell_version": "auto"
}
```

`auto` detects the actual version. On Windows 10 it tells the model that newer
syntax is available for testing, while the Win7/PowerShell 2.0 skills remain the
target compatibility baseline. Set `2.0` to force Win7 behavior.

Windows 7 ships PowerShell 2.0. Do not assume `Invoke-WebRequest`,
`ConvertFrom-Json`, `Expand-Archive`, `Get-FileHash`, `&&`, or `||`.

## Console code pages

`w7a` does not change the console input or output code page.

- Chinese input keeps whatever IME and code page the console already has.
- Do not run `chcp 65001` before or during a session; it changes the input code
  page and can break Chinese IME input.
- `w7a` writes UTF-8. If the console is not using a UTF-8 output code page,
  Chinese output may look garbled. That is a console limitation, not a `w7a`
  setting.

## Chinese encoding

- `read_file` detects UTF-8 BOM, UTF-16 BOM, UTF-8, then ANSI/GBK.
- Existing files keep their encoding when overwritten or edited.
- New files default to UTF-8; set `tools.new_file_encoding` to `utf-8-bom` or
  `gbk` when Win7 Notepad must open them directly.
- Command output is decoded as UTF-8, then OEM code page, then ANSI code page.

## Limitations

- Requires Windows 7 SP1 x86 or x64.
- PowerShell 2.0 syntax is limited; the `powershell-2` skill documents the gaps.
- The risk analyzer is best-effort, not a security sandbox.
- Go 1.20 is the last Windows 7-compatible Go release.
- Responses are still displayed only after the full reply is parsed; optional SSE transport (`llm.stream`, default off) does not stream tokens to the console.
- The VS Code extension edition is not part of v0.6.
