---
name: powershell-2
description: Windows PowerShell 2.0 syntax and compatibility rules. Read before writing shell commands for Windows 7.
always: true
targets: win7
---

# PowerShell 2.0

When the compatibility target is Windows 7, assume Windows PowerShell 2.0. Use simple, compatible syntax.

- No `&&`, `||`, `??`, `?:`, `-Parallel`, or `$PSStyle`.
- No `Get-ChildItem -File/-Directory`, `-Depth`, `Invoke-WebRequest`, `Invoke-RestMethod`, `ConvertFrom-Json`, `ConvertTo-Json`, `Expand-Archive`, `Get-FileHash`, `Unblock-File`, `$PSScriptRoot`, or `$PSCommandPath`.
- Use `;` and `if ($?)` instead of `&&`/`||`.
- Use `New-Object PSObject -Property` instead of `[pscustomobject]`.
- Use `-LiteralPath` for paths containing `[`, `]`, `$`, or other wildcard characters.
- Prefer single quotes for literal paths; use double quotes only when variable expansion is needed.
- Do not run interactive commands. Use non-interactive flags and timeouts.
- The harness invokes PowerShell with `-EncodedCommand`; do not manually encode commands.
- For file creation and editing, use `write_file`/`edit_file`, not shell redirection.
- If a cmdlet is missing, check with `Get-Command` and fall back to a compatible alternative or `cmd.exe`.
