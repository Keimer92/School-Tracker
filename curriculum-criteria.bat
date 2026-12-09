@echo off
setlocal
cd /d "%~dp0"

where node >nul 2>nul
if errorlevel 1 (
  echo [ERROR] Node.js was not found in PATH.
  echo Install Node.js 20 or newer from https://nodejs.org and run this file again.
  echo.
  pause
  exit /b 1
)

if not exist "frontend\node_modules\exceljs" (
  echo [ERROR] Frontend dependencies are missing.
  echo Open a terminal in the frontend folder and run: npm install
  echo.
  pause
  exit /b 1
)

if not exist "curriculum-criteria" (
  echo Generating workbooks from the curriculum JSON...
  node scripts\curriculum-criteria.mjs export --all
  if errorlevel 1 goto :error
)

echo.
echo ============================================================
echo  Curriculum criteria - automatic mode
echo ============================================================
echo  Folder: curriculum-criteria
echo.
echo  Edit an Excel file and save it: the JSON is updated on its own.
echo  Workbooks saved while this window was closed are applied when
echo  you open this file again.
echo.
echo  Keep this window open while you edit. Press Ctrl+C to stop.
echo.
echo  The app bundles the curriculum JSON when it is built, so the
echo  installed app only shows new criteria after: wails3 build
echo  (wails3 task dev picks them up instantly).
echo ============================================================
echo.

node scripts\curriculum-criteria.mjs watch
if errorlevel 1 goto :error
goto :eof

:error
echo.
echo [ERROR] The importer stopped. Read the message above.
echo.
pause
exit /b 1
