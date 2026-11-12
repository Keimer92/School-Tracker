<#
.SYNOPSIS
  Copia de seguridad de los assets de Android que `wails3 update build-assets`
  SOBREESCRIBE.

.DESCRIPTION
  El template de Wails trae sus propios `MainActivity.java`, `AndroidManifest.xml`,
  `strings.xml`, `file_paths.xml`, `build.gradle` e iconos. La tarea
  `wails3 task common:update:build-assets` los reescribe SIN preguntar (extrae el
  template con `gosod`), asi que se perderian:

    - el deep link (`intent-filter` del esquema `schooltracker://`),
    - el boton "atras" de Android (`onBackPressed` -> evento `schooltracker:back`),
    - el re-armado de la alarma del respaldo automatico,
    - el nombre de la app ("School Tracker") y su icono,
    - los permisos y el `applicationId` de `build.gradle`.

  Este script guarda una COPIA de esos archivos en `build/android/custom/` y la
  puede restaurar.

  -Snapshot  copia el estado actual del arbol -> `build/android/custom/`.
             Correrlo DESPUES de editar cualquiera de esos archivos.
  -Restore  copia `build/android/custom/` -> el arbol. Es lo que hay que correr
             DESPUES de un `update:build-assets`.
  -Check    compara ambos y avisa si quedaron desincronizados (no falla).

  ⚠️ `build/android/Taskfile.yml` NO se guarda aqui a proposito: se edita
  seguido y una copia vieja podria revertir un cambio sin avisar. Si el
  `update:build-assets` lo pisa, se recupera con git:
      git checkout build/android/Taskfile.yml

.EXAMPLE
  pwsh -File scripts/android-assets.ps1 -Snapshot
  pwsh -File scripts/android-assets.ps1 -Check
  pwsh -File scripts/android-assets.ps1 -Restore
#>
[CmdletBinding()]
param(
    [switch]$Snapshot,
    [switch]$Restore,
    [switch]$Check
)

$ErrorActionPreference = 'Stop'

$raiz = Split-Path -Parent $PSCommandPath
$raiz = Split-Path -Parent $raiz            # <repo>/scripts -> <repo>
$android = Join-Path $raiz 'build\android'
$copia = Join-Path $android 'custom'

# Archivos que el template de Wails sobreescribe y que el proyecto personaliza.
$Archivos = @(
    'app\build.gradle',
    'app\src\main\AndroidManifest.xml',
    'app\src\main\res\values\strings.xml',
    'app\src\main\res\values\colors.xml',
    'app\src\main\res\values\themes.xml',
    'app\src\main\res\values-night\colors.xml',
    'app\src\main\res\xml\file_paths.xml',
    'app\src\main\java\com\wails\app\MainActivity.java',
    'app\src\main\java\com\wails\app\SchoolTracker.java',
    'app\src\main\java\com\wails\app\AttendanceBootReceiver.java',
    'app\src\main\res\mipmap-mdpi\ic_launcher.png',
    'app\src\main\res\mipmap-mdpi\ic_launcher_round.png',
    'app\src\main\res\mipmap-hdpi\ic_launcher.png',
    'app\src\main\res\mipmap-hdpi\ic_launcher_round.png',
    'app\src\main\res\mipmap-xhdpi\ic_launcher.png',
    'app\src\main\res\mipmap-xhdpi\ic_launcher_round.png',
    'app\src\main\res\mipmap-xxhdpi\ic_launcher.png',
    'app\src\main\res\mipmap-xxhdpi\ic_launcher_round.png',
    'app\src\main\res\mipmap-xxxhdpi\ic_launcher.png',
    'app\src\main\res\mipmap-xxxhdpi\ic_launcher_round.png'
)

function Write-Step($msg) { Write-Host $msg -ForegroundColor Cyan }
function Write-Ok($msg) { Write-Host $msg -ForegroundColor Green }
function Write-Warn($msg) { Write-Host $msg -ForegroundColor Yellow }

if (-not $Snapshot -and -not $Restore -and -not $Check) {
    Write-Step 'Uso: android-assets.ps1 [-Snapshot] [-Restore] [-Check]'
    exit 1
}

# ---------------------------------------------------------------------------
# Snapshot
# ---------------------------------------------------------------------------
if ($Snapshot) {
    Write-Step "Guardando una copia de los assets personalizados en $copia"
    foreach ($rel in $Archivos) {
        $origen = Join-Path $android $rel
        if (-not (Test-Path $origen)) {
            Write-Warn "  (no existe) $rel"
            continue
        }
        $destino = Join-Path $copia $rel
        $dir = Split-Path -Parent $destino
        if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
        Copy-Item $origen $destino -Force
        Write-Ok "  $rel"
    }
    Write-Step 'Copia actualizada. Commitear `build/android/custom/` junto con los cambios.'
    exit 0
}

# ---------------------------------------------------------------------------
# Restore
# ---------------------------------------------------------------------------
if ($Restore) {
    if (-not (Test-Path $copia)) {
        Write-Warn "No hay copia en $copia (corre primero -Snapshot)."
        exit 1
    }
    Write-Step 'Restaurando los assets personalizados'
    foreach ($rel in $Archivos) {
        $origen = Join-Path $copia $rel
        if (-not (Test-Path $origen)) { continue }
        $destino = Join-Path $android $rel
        $dir = Split-Path -Parent $destino
        if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
        $cambia = $true
        if (Test-Path $destino) {
            $cambia = (Get-FileHash $origen).Hash -ne (Get-FileHash $destino).Hash
        }
        Copy-Item $origen $destino -Force
        if ($cambia) { Write-Ok "  restaurado: $rel" } else { Write-Host "  sin cambios: $rel" }
    }
    Write-Step 'Listo. Si el `update:build-assets` piso el Taskfile, recupera con: git checkout build/android/Taskfile.yml'
    exit 0
}

# ---------------------------------------------------------------------------
# Check
# ---------------------------------------------------------------------------
Write-Step 'Comparando el arbol con la copia'
$desincronizados = 0
foreach ($rel in $Archivos) {
    $origen = Join-Path $android $rel
    $respaldo = Join-Path $copia $rel
    if (-not (Test-Path $origen)) {
        Write-Warn "  (no existe en el arbol) $rel"
        $desincronizados++
        continue
    }
    if (-not (Test-Path $respaldo)) {
        Write-Warn "  (sin copia) $rel"
        $desincronizados++
        continue
    }
    if ((Get-FileHash $origen).Hash -ne (Get-FileHash $respaldo).Hash) {
        Write-Warn "  desincronizado: $rel  (corre -Snapshot para actualizar la copia)"
        $desincronizados++
    }
}
if ($desincronizados -eq 0) {
    Write-Ok 'Todo en orden.'
} else {
    Write-Step "$desincronizados archivo(s) con diferencias."
}
exit 0
