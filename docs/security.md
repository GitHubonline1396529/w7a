# Security

`w7a` is a local-machine agent, not a security sandbox. Treat model output and
tool results as untrusted data.

## File permissions

- Inside the workspace: read and write are normally automatic.
- Outside the workspace: each operation asks for confirmation.
- Existing files must be read before overwrite.
- Overwrites and edits create a snapshot under `.w7a\backups\`.
- `/undo` restores the latest backup in the current session.
- Protected paths such as `C:\Windows\System32\config` are denied.

## Command permissions

Commands are enabled by default.

High-risk cases require confirmation:

- PowerShell cmdlets such as `Remove-Item`, `Move-Item`, `Rename-Item`,
  `Copy-Item`, `Set-Content`, `Out-File`, `Start-Process`, `Invoke-Expression`,
  `Set-ExecutionPolicy`, and service/computer controls.
- External admin tools such as `reg`, `net`, `netsh`, `wmic`, `sc`, `takeown`,
  `icacls`, `diskpart`, `cipher`, `bcdedit`, `shutdown`, `powercfg`, and `schtasks`.
- Nested `cmd`/PowerShell, `-EncodedCommand`, `FromBase64String`, `ScriptBlock`,
  and `[System.*]::` calls.
- PowerShell output redirection.

`blocked_prefixes` commands are refused without a confirmation prompt.

## Confirmation format

```text
[permission] run_command
  tool   : run_command
  shell  : PowerShell 2.0
  cwd    : C:\work
  risk   : high-risk cmdlet "remove-item"
  command:
    Remove-Item -Recurse -Force .\dist
  choices: [y] once  [a] always allow "remove-item" this session  [N] no
```

`[a]` applies only to the displayed scope for the current session.

## Limits

- The risk analyzer is best-effort, not an OS-level sandbox.
- `w7a run` is non-interactive by default; use `--yes` only when intentional.
- Go 1.20 is end-of-life but remains the only practical Windows 7 toolchain.
