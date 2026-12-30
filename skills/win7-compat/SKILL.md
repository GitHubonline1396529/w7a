---
name: win7-compat
description: Windows 7 x86/x64 compatibility baseline. Read when targeting Windows 7.
always: true
targets: win7
---

# Windows 7 compatibility

Compatibility baseline: Windows 7 SP1 x86 or x64, PowerShell 2.0, cmd.exe, .NET 2.0/3.5.
The runtime host may be newer; when it is, still produce output that runs on the compatibility target.

- Do not assume PowerShell 3/4/5/7 features. Read `references/powershell-2.md` when you need the full syntax matrix.
- Prefer the file tools for file operations. Never use `echo`, `Set-Content`, `Out-File`, or shell redirection to create or modify files.
- New files default to UTF-8. Existing files may be GBK/ANSI, UTF-8, or UTF-16; `read_file` detects the encoding and `write_file`/`edit_file` preserve it when possible.
- Never run `chcp 65001`; it changes the console input code page and breaks Chinese IME input.
- Chinese paths are supported. Prefer paths relative to the workspace or absolute paths shown by `read_file`.
- Do not assume administrator rights. If access is denied, report it instead of trying to bypass UAC.
- Avoid paths near the 260-character `MAX_PATH` limit.
- Use `glob`/`grep` for searches instead of recursive `dir /s` or full-disk scans.
- If a command may be slow or interactive, use a timeout and non-interactive arguments.
