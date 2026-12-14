param(
    [string]$Version = "1.20.14",
    [string]$Dest = "$env:LOCALAPPDATA\w7a\go1.20.14"
)

$ErrorActionPreference = "Stop"

if (Test-Path (Join-Path $Dest "bin\go.exe")) {
    & (Join-Path $Dest "bin\go.exe") version
    exit 0
}

$urls = @(
    "https://mirrors.aliyun.com/golang/go$Version.windows-amd64.zip",
    "https://golang.google.cn/dl/go$Version.windows-amd64.zip",
    "https://go.dev/dl/go$Version.windows-amd64.zip"
)

$zip = Join-Path $env:TEMP "go$Version.windows-amd64.zip"
$downloaded = $false
foreach ($url in $urls) {
    try {
        Write-Host "Downloading $url"
        Invoke-WebRequest -Uri $url -OutFile $zip -UseBasicParsing
        $downloaded = $true
        break
    } catch {
        Write-Warning "Download failed: $($_.Exception.Message)"
    }
}
if (-not $downloaded) {
    throw "Unable to download Go $Version. Download it manually and extract to $Dest."
}

$tmp = "$Dest.tmp"
if (Test-Path $tmp) { Remove-Item -Recurse -Force $tmp }
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
Expand-Archive -Path $zip -DestinationPath $tmp -Force

$parent = Split-Path -Parent $Dest
New-Item -ItemType Directory -Force -Path $parent | Out-Null
if (Test-Path $Dest) { Remove-Item -Recurse -Force $Dest }
Move-Item (Join-Path $tmp "go") $Dest
Remove-Item -Recurse -Force $tmp
Remove-Item -Force $zip

& (Join-Path $Dest "bin\go.exe") version
