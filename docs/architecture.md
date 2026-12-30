# Architecture

## Packages

```text
cmd/w7a/                 CLI entry point
internal/agent/          prompt assembly, tool loop, parser, panic recovery
internal/prompts/        embedded system/runtime/compact prompts (go:embed)
internal/tools/          registry, path policy, eight tools, backups
internal/platform/       Windows console, version detection, text encoding
internal/conversation/   in-memory history and trimming
internal/safety/         PowerShell/CMD risk analysis
internal/skills/         frontmatter, catalog, always, targets, overrides
internal/config/         config schema and defaults
internal/openai/         OpenAI-compatible chat client
```

## Prompt assembly

- Prompt text lives in `internal/prompts/*.md` and is compiled into the binary
  with `go:embed`; nothing is read from disk at runtime.
- `system.md` is the stable prefix: identity, tool protocol, output format,
  tool specs, skill sections, and an optional Windows 7 compatibility section.
- `runtime.md` is the dynamic tail: runtime host, compatibility target,
  workspace, date, and detected PowerShell.
- The runtime host (`RtlGetVersion` on Windows) and the compatibility target
  (`prompt.target_os`, default `auto`) are reported separately, so w7a can run
  on Windows 10 while writing Windows 7 compatible output.

## Tool protocol

The model must emit exact lowercase:

```text
<tool_call>
{"name":"tool_name","arguments":{"param":"value"}}
</tool_call>
```

- Multiple calls per response are executed in order.
- Results are returned as `<tool_result name="..." status="ok|error">`.
- DSML, `<|tool_call>`, invoke/parameter markup, fenced tool calls, and uppercase
  tags are treated as protocol errors and retried with `<tool_error>`.
- Responses are always accumulated and parsed in full before tool calls run or
  text is displayed. Optional SSE streaming changes the transport only; it does
  not alter the text tool protocol.

## LLM transport

- `timeout_seconds` is the total per-request budget (default 600, covering
  retries). Existing configs that explicitly set 120 keep 120.
- Streaming uses a separate response-header timeout (`llm.header_timeout_seconds`,
  default 60); non-streaming requests have no header timeout because gateways
  may delay headers until generation finishes.
- The idle timeout (`llm.idle_timeout_seconds`, default 45) resets on any
  received bytes. Non-streaming starts it at the first body byte; streaming
  starts it once headers arrive.
- `408`, `425`, `429`, `5xx`, and retryable transport errors are retried up to
  `llm.max_retries` (default 3) with `Retry-After` first, then exponential
  backoff plus ±25% jitter (`llm.retry_base_ms`, default 500). Certificate
  errors, `400`/`401`/`403`/`404`, context cancellation, and idle/header/total
  timeouts are never retried. A stream is only retried before any content or
  reasoning was received.
- On `400`, one optional capability at a time is dropped and remembered for the
  session: `stream_options`, then `stream`, then reasoning fields. The `tools`
  slot is reserved for native tools.
- `llm.stream` defaults to `false`; a model profile can override it with
  `stream: true|false`. Streaming sends `stream_options.include_usage`, parses
  multi-line SSE `data:` events with `[DONE]`, accumulates text with
  `strings.Builder` (safe across Unicode chunk boundaries), and falls back to
  plain JSON when the gateway ignores streaming. Limits: 1MB per SSE line, 8MB
  total response/stream, and 1MB streamed tool arguments. Missing usage is
  recorded as `usage_missing` and skipped for calibration.
- Compaction summaries always force non-streaming, no reasoning, a small
  `max_tokens`, and a 2-minute deadline.
- `finish_reason=length` allows at most one automatic continuation per turn.
  Incomplete or invalid `<tool_call>` blocks are stripped before history is
  appended and the model is asked for shorter arguments or smaller steps; a
  second truncation stops the turn.

## Why no native tool calling

Native `tool_calls` would be cleaner for providers that support it, but the
project targets arbitrary local OpenAI-compatible endpoints on Windows 7. The
text protocol works with models that do not support native tools. Native tool
calling can be added later as a separate mode.

## Memory

- No history is loaded from disk.
- Only the current process keeps conversation history.
- Token budget mode (`memory.token_budget`, default true):
  estimates tokens with a CJK-aware heuristic, calibrates against
  `usage.prompt_tokens`, keeps append-only history between compactions, and
  splits the system prompt into a stable prefix and a dynamic tail.
- When the estimate reaches `memory.compact_at` (default 0.6 of the input
  budget, `context_window` default 262144), older messages are summarized into
  `Conversation.Summary` and the recent `compact_keep` messages are kept.
- The stable prefix is not rewritten every round, so provider prefix caching
  (DeepSeek automatic cache, OpenAI cached tokens) can hit.
- `memory.token_budget: false` restores the legacy character/turn trimming
  (`max_turns`, `max_chars`, ...).
- `/context` shows the budget, calibration ratio, cache hit, compactions and
  prefix changes; `/compact` triggers a manual summary.
- `finish_reason=length` allows one automatic continuation, removes truncated
  tool calls/arguments from history, and asks the model to shorten arguments or
  split the work.

## Shell

- PowerShell 2.0 is the default profile; CMD is configurable.
- PowerShell uses `-EncodedCommand` to avoid CMD quoting issues.
- Simple external commands use the `cmd.exe` fast path (`command.fast_path`).
- High-risk commands are analyzed and confirmed.
- Command output keeps head and tail; the full text is saved under
  `.w7a/artifacts` when projected.

## Encoding

- `w7a` does not change the console input or output code page.
- `read_file` detects UTF-8 BOM, UTF-16 BOM, UTF-8, then ANSI/GBK.
- Existing files keep their encoding on overwrite/edit.
- New files default to UTF-8; configurable to UTF-8 BOM or GBK.

## Performance and budgets

- Startup does not spawn PowerShell. `tools.DetectPowerShell` reads the
  registry (`PowerShellEngine\PowerShellVersion`) and falls back to the PE
  version resource, so `w7a tools` stays in the tens of milliseconds.
- `command.fast_path` routes simple external commands (`go test`, `git`,
  `node`, ...) through `cmd.exe`. Commands containing variables, pipelines,
  grouping, or redirection keep the PowerShell path. Disable with
  `command.fast_path: false`.
- Commands run in a Windows Job Object with `WaitDelay`; timeouts and
  cancellation terminate the whole process tree.
- Command output keeps both the head and the tail. The full text is written to
  `.w7a/artifacts/<ts>-<tool>.log` when it is projected for the model.
- `read_file` paginates by `tools.max_read_chars` and reports the exact
  `offset` for the next page.
- `grep` has a 5000-file / 32MB / 3s scan budget, a text-extension filter, and
  skips binary files before decoding.
- Every turn exposes rounds, model/tool time, TTFT, prompt/completion/cached
  tokens, finish reasons, retries, stream fallbacks, missing usage, timeouts
  (total/idle/header), and per-tool timings through `/status`.
  `W7A_PERF=1` appends JSONL events to `.w7a/logs/perf.jsonl`.
- Environment overrides `W7A_BASE_URL`, `W7A_MODEL`, `W7A_API_KEY`, and
  `W7A_ACTIVE_MODEL` take precedence over the active model profile. Use them
  for benchmarks so keys never need to be written to the repository.
- `W7A_NO_STARTUP=1` suppresses the startup line.

## Home and workspace

- **Home**: `W7A_HOME` or the executable directory. Stores `config\w7a.json`,
  `skills\`, `logs\`, and docs.
- **Workspace**: the current working directory by default. File tools operate
  here; override with `tools.workspace`.
