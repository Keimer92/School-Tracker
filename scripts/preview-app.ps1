<#
Disposable School Tracker instance.

The app runs against a throwaway profile under %TEMP%, so the real database
(%APPDATA%\School Tracker) and the real backups are never opened. Because the
profile starts empty, the app always lands on WelcomePage. The profile is
deleted when the app exits, or, if the console is closed first, by a detached
reaper that waits for both the console and the app to go away.

Usage (through preview-app.cmd):
  preview-app.cmd          run bin\school-tracker.exe
  preview-app.cmd dev      run `wails3 task dev` (hot reload)
#>
[CmdletBinding()]
param(
  [switch]$Dev,

  # Internal: reaper mode. The main run relaunches this same script hidden,
  # outside the console, so it survives the window being closed.
  [switch]$Cleanup,
  [int]$ConsolePid = 0,
  [string]$ProcessName = '',
  [string]$ProfilePath = ''
)

$ErrorActionPreference = 'Stop'

function Remove-WithRetry([string]$Dir) {
  for ($i = 0; $i -lt 40; $i++) {
    if (-not (Test-Path -LiteralPath $Dir)) { return $true }
    try {
      Remove-Item -LiteralPath $Dir -Recurse -Force -ErrorAction Stop
      return $true
    } catch {
      Start-Sleep -Milliseconds 250
    }
  }
  return $false
}

if ($Cleanup) {
  if ($ConsolePid -gt 0) {
    Wait-Process -Id $ConsolePid -ErrorAction SilentlyContinue
  }
  # A console close reaches this shell before the app finishes closing, and the
  # app writes a backup on close: let it exit (up to 30 s) before deleting.
  if ($ProcessName) {
    $deadline = (Get-Date).AddSeconds(30)
    while ((Get-Process -Name $ProcessName -ErrorAction SilentlyContinue) -and (Get-Date) -lt $deadline) {
      Start-Sleep -Milliseconds 300
    }
  }
  Remove-WithRetry $ProfilePath | Out-Null
  exit 0
}

$Root     = Split-Path -Parent $PSScriptRoot
$TempRoot = [System.IO.Path]::GetTempPath()

# Unique per run: a reaper from a previous run can never delete the profile of
# a new one. Only old leftovers are swept, never a profile still in use.
Get-ChildItem -LiteralPath $TempRoot -Filter 'st-preview-*' -Directory -ErrorAction SilentlyContinue |
  Where-Object { $_.LastWriteTime -lt (Get-Date).AddHours(-1) } |
  Remove-Item -Recurse -Force -ErrorAction SilentlyContinue

$ProfileDir = Join-Path $TempRoot ('st-preview-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
New-Item -ItemType Directory -Path $ProfileDir | Out-Null

$env:APPDATA = $ProfileDir
$env:SCHOOLTRACKER_BACKUP_DIR = Join-Path $ProfileDir 'Backups'

Write-Host "Scratch profile: $ProfileDir" -ForegroundColor DarkGray
Write-Host 'Everything saved in this session is deleted when the app or this window closes.' -ForegroundColor DarkGray

$reaperArgs = '-NoProfile -ExecutionPolicy Bypass -File "{0}" -Cleanup -ConsolePid {1} -ProcessName school-tracker -ProfilePath "{2}"' -f `
  $PSCommandPath, $PID, $ProfileDir
Start-Process -FilePath 'powershell.exe' -ArgumentList $reaperArgs -WindowStyle Hidden | Out-Null

$code = 0
try {
  if ($Dev) {
    if (-not (Get-Command wails3 -ErrorAction SilentlyContinue)) {
      Write-Host 'wails3 is not in PATH. Run `wails3 build` and use `preview-app.cmd` instead.' -ForegroundColor Yellow
      exit 1
    }
    Push-Location $Root
    try { & wails3 task dev; $code = $LASTEXITCODE } finally { Pop-Location }
  } else {
    $exe = Join-Path $Root 'bin\school-tracker.exe'
    if (-not (Test-Path -LiteralPath $exe)) {
      Write-Host 'bin\school-tracker.exe not found. Run `wails3 build` first, or use `preview-app.cmd dev`.' -ForegroundColor Yellow
      exit 1
    }
    $app = Start-Process -FilePath $exe -PassThru
    $app.WaitForExit()
  }
} finally {
  if (Remove-WithRetry $ProfileDir) {
    Write-Host 'Scratch profile removed.' -ForegroundColor DarkGray
  } else {
    Write-Host "Could not remove the scratch profile: $ProfileDir" -ForegroundColor Yellow
  }
}
exit $code
