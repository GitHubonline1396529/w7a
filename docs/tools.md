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
- Skips binary files.
- Returns `path:line: text`.

## run_command

```json
{"command":"Get-ChildItem","cwd":".","timeout_seconds":60}
```

- Uses Windows PowerShell by default, `cmd.exe` when configured.
- PowerShell uses `-EncodedCommand`, `-NoProfile`, and `-NonInteractive`.
- High-risk commands require confirmation.
- Output is capped and decoded from UTF-8/OEM/ANSI.

## read_skill

```json
{"name":"win7-compat"}
```

- Loads the full `SKILL.md` for a known skill.
- Returns the body, base directory, and a small resource file list.
- Does not reload a skill whose `<skill_content>` block is still in history.
- `always: true` skills are already inlined in the system prompt.
