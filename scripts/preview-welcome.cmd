@echo off
rem ---------------------------------------------------------------------------
rem Opens WelcomePage against a throwaway data profile, so the real database
rem (%APPDATA%\School Tracker\school.db) is never opened or modified.
rem
rem Usage:
rem   preview-welcome.cmd          run the built app (bin\school-tracker.exe)
rem   preview-welcome.cmd dev      run `wails3 task dev` (hot reload)
rem   preview-welcome.cmd reset    wipe the scratch profile and exit
rem
rem The scratch profile lives in %TEMP%\st-welcome. Deleting it (or `reset`)
rem makes the app start from an empty database again, which is what shows the
rem welcome screen, the intro tour and the landing cards.
rem ---------------------------------------------------------------------------
setlocal EnableExtensions

set "ROOT=%~dp0.."
set "PROFILE_DIR=%TEMP%\st-welcome"

if /i "%~1"=="reset" (
  if exist "%PROFILE_DIR%" rmdir /s /q "%PROFILE_DIR%"
  echo Scratch profile cleared: %PROFILE_DIR%
  exit /b 0
)

if not exist "%PROFILE_DIR%" mkdir "%PROFILE_DIR%"
set "APPDATA=%PROFILE_DIR%"
set "SCHOOLTRACKER_BACKUP_DIR=%PROFILE_DIR%\Backups"

if /i "%~1"=="dev" goto :dev

if not exist "%ROOT%\bin\school-tracker.exe" (
  echo bin\school-tracker.exe not found. Run `wails3 build` first, or use:
  echo     preview-welcome.cmd dev
  pause
  exit /b 1
)

echo Opening WelcomePage with a scratch profile: %PROFILE_DIR%
start "" "%ROOT%\bin\school-tracker.exe"
exit /b 0

:dev
where wails3 >nul 2>nul
if errorlevel 1 (
  echo wails3 is not in PATH. Run `wails3 build` and use the default mode.
  pause
  exit /b 1
)
pushd "%ROOT%"
call wails3 task dev
popd
exit /b %errorlevel%
