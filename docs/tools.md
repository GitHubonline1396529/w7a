# Tools

`w7a` exposes eight local tools to the model. Tool calls use the text protocol in
the always-on `w7a-tool-call` skill.

## read_file

```json
{"path":"config\\w7a.json","offset":1,"limit":2000,"encoding":"auto"}
```

- Returns line-numbered text.
- Rejects binary files.
- Detects UTF-8 BOM, UTF-16 BOM, UTF-8, then ANSI/GBK.
- Paginates by `tools.max_read_chars`; when truncated, the header and footer
  report the exact `offset` for the next page.
- Records the encoding and modification stamp for later write checks.

## write_file

```json
{"path":"notes.txt","content":"hello\n","mode":"create","encoding":"auto"}
```

- Modes: `create`, `overwrite`, `append`.
- Creates parent directories by default.
- Existing files must be read first when `tools.require_read_before_write` is true.
- Existing files are backed up before overwrite.
- Preserves the existing encoding and common CRLF style.

## edit_file

```json
{"path":"notes.txt","old_string":"hello","new_string":"world","replace_all":false}
```

- Replaces exact text.
- `old_string` must be unique unless `replace_all` is true.
- Creates a backup before writing.

## list_dir

```json
{"path":".","depth":1,"include_hidden":false,"max_entries":500}
```

- Skips `.git`, `node_modules`, `.agent`, `.w7a`, and similar directories.
- Depth is limited to 3.

## glob

```json
{"pattern":"**/*.go","path":".","max_results":200}
```

- Supports `**`.
- Results are sorted by modification time, newest first.

## grep

```json
{"pattern":"error","path":".","include":"*.log","literal":false,"case_sensitive":false,"context":0,"max_results":100}
```

- Searches text files only.
- Skips binary files and common dependency/build directories.
- Scans at most 5000 files / 32MB / 3 seconds, and files larger than 2MB are
  skipped. The result says when a budget was reached.
- Returns `path:line: text`. Very large result sets are projected to
  head + key lines + tail before being sent to the model; the full text is
  available under `.w7a/artifacts`.

## run_command

```json
{"command":"Get-ChildItem","cwd":".","timeout_seconds":60}
```

- Uses Windows PowerShell by default, `cmd.exe` when configured.
- `command.fast_path` sends simple external commands (`go test`, `git`,
  `node`, ...) through `cmd.exe`; PowerShell-specific syntax keeps the
  PowerShell path.
- PowerShell uses `-EncodedCommand`, `-NoProfile`, and `-NonInteractive`.
- High-risk commands require confirmation.
- The process tree is terminated on timeout/cancellation; output keeps the head
  and the tail, and the full text is written to `.w7a/artifacts` when projected.
- Output is decoded from UTF-8/OEM/ANSI.

## read_skill

```json
{"name":"win7-compat"}
```

- Loads the full `SKILL.md` for a known skill.
- Returns the body, base directory, and a small resource file list.
- Does not reload a skill whose `<skill_content>` block is still in history.
- `always: true` skills are already inlined in the system prompt, unless their
  `targets` do not match the compatibility target; then they load like any
  catalog skill.
