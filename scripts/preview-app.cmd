@echo off
rem Thin wrapper so the disposable preview can be started from Explorer, a
rem plain cmd window or the Taskfile. All the logic lives in preview-app.ps1.
rem
rem   preview-app.cmd          run bin\school-tracker.exe on a throwaway profile
rem   preview-app.cmd dev      same, with `wails3 task dev` (hot reload)
rem
rem The profile is deleted when the app exits or when this window is closed.
setlocal EnableExtensions

set "DEV_FLAG="
if /i "%~1"=="dev" set "DEV_FLAG=-Dev"

powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0preview-app.ps1" %DEV_FLAG%
exit /b %errorlevel%
