@echo off
setlocal
cd /d "%~dp0\.."

where windres >nul 2>nul
if errorlevel 1 (
  echo windres was not found.
  echo Install MSYS2/MinGW binutils or add windres to PATH.
  exit /b 1
)

if not exist images\icon\w7a.ico (
  echo Missing images\icon\w7a.ico
  echo Run scripts\make-icon.cmd first.
  exit /b 1
)

set "ICONDIR=%CD:\=/%/images/icon"

echo Building 64-bit icon resource...
windres -I "%ICONDIR%" -i resources/w7a.rc -o cmd/w7a/rsrc_windows_amd64.syso -O coff -F pe-x86-64
if errorlevel 1 exit /b 1

echo Building 32-bit icon resource...
windres -I "%ICONDIR%" -i resources/w7a.rc -o cmd/w7a/rsrc_windows_386.syso -O coff -F pe-i386
if errorlevel 1 exit /b 1

echo Icon resources updated in cmd\w7a
endlocal
