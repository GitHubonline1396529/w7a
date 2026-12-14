# PowerShell 2.0 compatibility matrix

## Available on Windows 7 by default

- `Get-ChildItem`, `Get-Item`, `Get-Content`, `Set-Content`, `Add-Content`, `Out-File`
- `Test-Path`, `Select-String`, `Where-Object`, `ForEach-Object`, `Select-Object`
- `New-Item`, `Remove-Item`, `Move-Item`, `Copy-Item`, `Rename-Item`
- `Get-Process`, `Stop-Process`, `Start-Process`
- `Get-Service`, `Start-Service`, `Stop-Service`, `Set-Service`
- `Get-WmiObject`, `Get-Command`, `Get-Help`
- `Invoke-Command`, `Enter-PSSession`, `New-PSSession`
- `[System.IO.File]`, `[System.IO.Directory]`, `New-Object System.Net.WebClient`

## Do not use (introduced after PowerShell 2.0)

- `Invoke-WebRequest`, `Invoke-RestMethod` (PS3)
- `ConvertFrom-Json`, `ConvertTo-Json` (PS3)
- `Get-ChildItem -File`, `-Directory` (PS3)
- `Get-ChildItem -Depth` (PS5)
- `Expand-Archive`, `Compress-Archive` (PS5)
- `Get-FileHash` (PS4)
- `Unblock-File` (PS3)
- `$PSScriptRoot`, `$PSCommandPath` (PS3)
- `[pscustomobject]` (PS3); use `New-Object PSObject -Property`
- `&&`, `||` (PS7); use `;` and `if ($?)`
- `??`, `?:`, `-Parallel`, `$PSStyle` (PS7)
- `Get-CimInstance` (PS3); use `Get-WmiObject`
- `Invoke-RestMethod` for JSON APIs; use `System.Net.WebClient` or a local tool instead

## Quoting rules

- Single quotes are literal: `'C:\Program Files'`.
- Double quotes expand variables: `"$env:TEMP\file.txt"`.
- Backtick escapes the next character in double quotes: `` "a`"b" ``.
- Use `-LiteralPath` for paths containing `[`, `]`, `$`, or other wildcard characters.
- Prefer `& 'C:\path\to\program.exe'` to run a quoted executable path.
- The harness already uses `-EncodedCommand`; do not base64-encode commands yourself.

## Common safe patterns

```powershell
# List files
Get-ChildItem -LiteralPath 'C:\work'

# Read a file
Get-Content -LiteralPath 'C:\work\notes.txt'

# Find text
Select-String -Path 'C:\work\*.log' -Pattern 'error'

# Create a directory
New-Item -ItemType Directory -Force -Path 'C:\work\out'

# Run a native command and capture its exit code
robocopy 'C:\src' 'C:\dst' /E
if ($LASTEXITCODE -ne 0) { Write-Error "robocopy failed: $LASTEXITCODE" }
```
