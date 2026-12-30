@echo off
setlocal
cd /d "%~dp0\.."

set "GO120=%LOCALAPPDATA%\w7a\go1.20.14"
if not exist "%GO120%\bin\go.exe" (
  echo Go 1.20.14 was not found; running setup...
  powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0setup-go120.ps1"
  if errorlevel 1 exit /b 1
)

set "GOROOT=%GO120%"
set "PATH=%GO120%\bin;%PATH%"
set "CGO_ENABLED=0"
set "GOOS=windows"

go version | findstr /C:"go1.20" >nul
if errorlevel 1 (
  echo The selected Go toolchain is not Go 1.20:
  go version
  exit /b 1
)

if not exist cmd\w7a\rsrc_windows_amd64.syso (
  echo Missing icon resource: cmd\w7a\rsrc_windows_amd64.syso
  echo Run scripts\make-icon-resource.cmd
  exit /b 1
)
if not exist cmd\w7a\rsrc_windows_386.syso (
  echo Missing icon resource: cmd\w7a\rsrc_windows_386.syso
  echo Run scripts\make-icon-resource.cmd
  exit /b 1
)

go test ./...
if errorlevel 1 exit /b 1

if not exist dist mkdir dist
if exist dist\w7a rmdir /s /q dist\w7a
mkdir dist\w7a
mkdir dist\w7a\config
mkdir dist\w7a\skills
mkdir dist\w7a\docs

set GOARCH=amd64
go build -trimpath -ldflags "-s -w" -o dist\w7a\w7a64.exe .\cmd\w7a
if errorlevel 1 exit /b 1

set GOARCH=386
go build -trimpath -ldflags "-s -w" -o dist\w7a\w7a32.exe .\cmd\w7a
if errorlevel 1 exit /b 1

xcopy config dist\w7a\config /E /I /Y >nul
xcopy skills dist\w7a\skills /E /I /Y >nul
xcopy docs dist\w7a\docs /E /I /Y >nul
copy LICENSE dist\w7a\LICENSE >nul
copy THIRD_PARTY_NOTICES.md dist\w7a\THIRD_PARTY_NOTICES.md >nul
copy README.md dist\w7a\README.md >nul
copy README.zh_CN.md dist\w7a\README.zh_CN.md >nul

certutil -hashfile dist\w7a\w7a32.exe SHA256 > dist\w7a\checksums.txt
certutil -hashfile dist\w7a\w7a64.exe SHA256 >> dist\w7a\checksums.txt
echo Built dist\w7a
endlocal
