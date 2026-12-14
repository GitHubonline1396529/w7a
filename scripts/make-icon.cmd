@echo off
setlocal
cd /d "%~dp0\.."

set "TOOLS=%TEMP%\w7a-icon-tools"
if not exist "%TOOLS%" mkdir "%TOOLS%"
if not exist "%TOOLS%\package.json" (
  > "%TOOLS%\package.json" echo {"private":true}
)
if not exist "%TOOLS%\node_modules\@resvg\resvg-js" (
  echo Installing @resvg/resvg-js into %TOOLS% ...
  pushd "%TOOLS%"
  call npm install --no-save --no-audit --no-fund @resvg/resvg-js@2.6.2
  if errorlevel 1 (
    popd
    exit /b 1
  )
  popd
)

set "NODE_PATH=%TOOLS%\node_modules"
node scripts\make-icon.cjs
if errorlevel 1 exit /b 1

python scripts\make-ico.py
if errorlevel 1 exit /b 1

python scripts\make-icon-preview.py
if errorlevel 1 exit /b 1

echo Icon assets updated in images\icon
endlocal
