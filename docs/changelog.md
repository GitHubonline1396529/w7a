# Changelog

## Unreleased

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
