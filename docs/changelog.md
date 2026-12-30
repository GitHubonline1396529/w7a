# Changelog

## Unreleased

- License: w7a is now distributed under the MIT License, following upstream
  win7-agent commit `224fdee`. Added `docs/THIRD_PARTY_NOTICES.md` for the
  MIT-licensed WIN7Harness optimizations referenced by the project; README.md
  and README.zh_CN.md are kept in sync, and the performance plan moved to
  `docs/develop/performance-plan.md`.
- Prompts: the system, runtime, and compaction prompts now live in
  `internal/prompts/*.md` and are embedded with `go:embed`, so no prompt text is
  hardcoded in Go and nothing is read from disk at runtime.
- Prompts: the runtime host and the compatibility target are reported
  separately. The host is detected with `RtlGetVersion`; the target comes from
  `prompt.target_os` (`auto` default, `win7` in the example config). The
  unconditional "target machine is Windows 7 SP1" claim is gone.
- Skills: new `targets` frontmatter and `skills.overrides`. An `always` skill
  whose target does not match falls back to the catalog (visible and loadable,
  not inlined). `overrides` sets any skill to `always`, `catalog`, or `off`
  without editing its `SKILL.md`. `win7-compat` and `powershell-2` default to
  `always` with `targets: win7`.

- Context: added token-budget mode (`memory.token_budget`, default true) with a
  262144-token default window, CJK-aware token estimation calibrated from
  `usage.prompt_tokens`, automatic summarization at `compact_at` (default 0.6),
  and a stable/dynamic system prompt split so provider prefix caches survive
  across turns.
- Context: `/context` reports budget, calibration, cache hit, compactions and
  prefix changes; `/compact` compacts older turns on demand. `/status` now shows
  token-based history usage.
- LLM: requests now send an explicit `max_tokens` (default 4096, capped at
  window/3); `finish_reason=length` allows one auto-continuation per turn,
  strips incomplete/invalid `<tool_call>` blocks from history, and asks for
  shorter arguments or smaller steps; a second truncation stops the turn.
- LLM transport: `timeout_seconds` default is now 600 (explicit old values such
  as 120 are preserved), with separate streaming header timeout (60s), idle
  timeout (45s), and bounded retries for `408`/`425`/`429`/`5xx`/network errors
  using `Retry-After` or jittered exponential backoff. Certificate errors, 4xx
  except 408/425/429, context cancellation, and timeouts are not retried.
  `400` responses degrade optional `stream_options`/`stream`/reasoning fields
  one at a time and remember the capability for the session.
- LLM streaming: optional SSE transport behind `llm.stream` (default `false`,
  overridable per model profile) with multi-line `data:` handling, `[DONE]`,
  `stream_options.include_usage`, Unicode-safe accumulation, 1MB line / 8MB
  stream / 1MB tool-argument caps, and automatic non-stream fallback when the
  gateway rejects or ignores streaming. Compaction summaries force a short
  non-streaming, reasoning-free request. The full reply is still accumulated
  before tool parsing/display.
- Observability: `/status` and perf JSONL now expose `ttft_ms`,
  `stream_fallbacks`, `usage_missing`, and timeout counts
  (`timeout_total`/`timeout_idle`/`timeout_header`).
- Performance: `w7a` no longer starts PowerShell at launch to detect its
  version; the version is read from the registry (or the PE resource). Startup
  on the development host dropped from ~2.0s to ~25ms in-process.
- Performance: simple external commands (`go test`, `git status`, `node ...`)
  run through `cmd.exe` with a conservative fast path; PowerShell-specific
  commands keep the existing encoded-command path. Can be disabled with
  `command.fast_path=false`.
- Performance: `run_command` output now keeps the head and the tail, and the
  full text is written to `.w7a/artifacts`. `read_file` paginates by character
  budget and reports the exact next offset.
- Performance: grep now has file/byte/time scan budgets, a text-extension
  filter, a literal fast path, and skips binary files before decoding.
  ASCII text skips the ANSI code-page probe.
- Performance: command processes are assigned to a Windows Job Object and use
  `WaitDelay`, so timeouts/cancellation do not leave orphan process trees.
- Observability: every turn records rounds, model/tool time, prompt/completion
  and cached tokens, finish reasons, retries, and per-tool timings.
  `W7A_PERF=1` appends JSONL to `.w7a/logs/perf.jsonl`; `startup` is shown in
  the banner (stderr for `run`/`tools`, disable with `W7A_NO_STARTUP=1`).
- Config: `W7A_BASE_URL`, `W7A_MODEL`, `W7A_API_KEY`, and `W7A_ACTIVE_MODEL`
  override the active profile without writing secrets to `config/w7a.json`.
- Added reasoning (thinking) support: a `reasoning` block on the top level or a
  model profile, and the `/think` chat command.
- Dialects: `deepseek`, `openai`, `qwen`, `glm`, `custom` (via `extra_body`).
  An empty `style` disables the feature and keeps the request unchanged.
- Thinking is printed as `[think] ...`, never parsed for tool calls, and is not
  replayed unless `replay` asks for it.
- A reply with thinking but no answer retries once without the reasoning fields,
  then fails with an actionable message.
- DeepSeek direct is validated on Windows 7; the other dialects follow vendor
  docs and show as `unverified` in `/status`.

## 0.6.2

- Removed automatic console code page switching.
- `w7a` no longer calls `SetConsoleCP` or `SetConsoleOutputCP`; starting it no
  longer breaks Chinese IME input.
- Removed `console.utf8_output`, `console.utf8_input`, and the input decoding
  helper. Console code pages are left entirely to the user.
- `w7a` keeps writing UTF-8; Chinese output depends on the console output code
  page.

## 0.6.1

- Fixed Chinese IME input breaking under `chcp 65001`.
- `console.utf8_output` (default `true`) only switches the output code page.
- `console.utf8_input` (default `false`) leaves the input code page untouched;
  console input is decoded from the active input code page.
- Do not run `chcp 65001` before starting `w7a`; it changes both code pages.

## 0.6.0

- Renamed the downstream project to `w7a - AI Agent for Windows 7`.
- Added `w7a32.exe` and `w7a64.exe` builds sharing one portable config/skills/docs folder.
- Moved the default config to `config\w7a.json`.
- Moved backups to `.w7a\backups\`.
- Added `W7A_HOME` and separated Home (config/skills/logs) from Workspace (current directory).
- Restored and restructured documentation; added tools, skills, security, architecture, and changelog docs.

## 0.5.1

- Removed token-level streaming, `ChatStream`, `Stream` config, and the streaming filter.
- Simplified the tool protocol to exact lowercase `<tool_call>` blocks.
- Removed the fenced tool-call fallback and Markdown display sanitizer.
- Added `Agent.RunTurn` panic recovery.
- Added the always-on `w7a-tool-call` skill.
- Added `output.mode` (`prompt` default, `markdown` optional) and `/mode`.
- Fixed the Unicode lowercasing index crash.

## 0.5.0

- Reworked the document/web assistant into a local-machine agent.
- Added eight tools: `read_file`, `write_file`, `edit_file`, `list_dir`, `glob`,
  `grep`, `run_command`, `read_skill`.
- Added on-demand skills with catalog + `read_skill`.
- Added PowerShell/CMD execution, unified confirmations, backups, in-memory
  history, and Win7 Chinese encoding support.
- Added Go 1.20.14 setup and Windows 7 build scripts.

## 0.4.x

- Original upstream document and static web assistant.
