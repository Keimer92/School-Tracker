# preparar.ps1 — arma la COPIA del proyecto original en la que corre el
# generador de referencia Rust.
#
# El repo original ("D:\Mis Proyectos\Tauri\School Tracker") es de SOLO
# LECTURA: acá NUNCA se lo toca. Se copia a una carpeta temporal y sobre esa
# copia se aplican los parches mínimos:
#
#   1. Cargo.toml: se habilita el feature "test" de Tauri (para `tauri::test`).
#   2. lib.rs: se agrega `pub mod parity;` (el módulo del generador).
#   3. src/parity.rs y src/bin/paridad_dump.rs: se copian desde scripts/rust.
#   4. dist/index.html: dummy, porque tauri-build exige que exista
#      `frontendDist` (../dist) aunque no se compile el frontend.
#
# Uso:
#   pwsh -File scripts/rust/preparar.ps1 [-Fuente <repo>] [-Destino <copia>] [-Forzar]

[CmdletBinding()]
param(
    [string]$Fuente = "D:\Mis Proyectos\Tauri\School Tracker",
    [string]$Destino = (Join-Path $env:TEMP "schooltracker-rust"),
    [switch]$Forzar
)

$ErrorActionPreference = "Stop"

$utf8 = New-Object System.Text.UTF8Encoding($false)

function Write-Step($msg) { Write-Host "[paridad-rust] $msg" -ForegroundColor Cyan }

if (-not (Test-Path (Join-Path $Fuente "src-tauri\Cargo.toml"))) {
    throw "No se encontró el proyecto original en '$Fuente'."
}

if (Test-Path $Destino) {
    if ($Forzar) {
        Write-Step "Borrando la copia anterior: $Destino"
        Remove-Item -Recurse -Force $Destino
    } else {
        Write-Step "La copia ya existe ($Destino). Se reutiliza (use -Forzar para rehacerla)."
    }
}

if (-not (Test-Path $Destino)) {
    Write-Step "Copiando '$Fuente\src-tauri' -> '$Destino\src-tauri' (sin target/)"
    New-Item -ItemType Directory -Path $Destino | Out-Null
    $previo = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    $null = robocopy (Join-Path $Fuente "src-tauri") (Join-Path $Destino "src-tauri") /E /XD target /NFL /NDL /NJH /NJS /NP
    $codigo = $LASTEXITCODE
    $ErrorActionPreference = $previo
    if ($codigo -ge 8) { throw "robocopy falló con código $codigo" }
}

$crate = Join-Path $Destino "src-tauri"

# ── 1. Cargo.toml: feature "test" de Tauri ─────────────────────────────────
$cargoPath = Join-Path $crate "Cargo.toml"
$cargo = [System.IO.File]::ReadAllText($cargoPath)
if ($cargo -notmatch '"test"') {
    $cargo = $cargo.Replace('features = ["devtools"]', 'features = ["devtools", "test"]')
    [System.IO.File]::WriteAllText($cargoPath, $cargo, $utf8)
    Write-Step "Cargo.toml: feature 'test' habilitado"
}

# ── 2. lib.rs: `pub mod parity;` ──────────────────────────────────────────
$libPath = Join-Path $crate "src\lib.rs"
$lib = [System.IO.File]::ReadAllText($libPath)
if ($lib -notmatch 'pub mod parity;') {
    $lib = $lib.TrimEnd() + "`n`npub mod parity;`n"
    [System.IO.File]::WriteAllText($libPath, $lib, $utf8)
    Write-Step "lib.rs: 'pub mod parity;' agregado"
}

# ── 3. Módulo del generador + binario ─────────────────────────────────────
$scriptsDir = Split-Path -Parent $PSCommandPath
Copy-Item (Join-Path $scriptsDir "parity.rs") (Join-Path $crate "src\parity.rs") -Force
New-Item -ItemType Directory -Path (Join-Path $crate "src\bin") -Force | Out-Null
Copy-Item (Join-Path $scriptsDir "paridad_dump.rs") (Join-Path $crate "src\bin\paridad_dump.rs") -Force
Write-Step "Módulo del generador copiado a src/parity.rs y src/bin/paridad_dump.rs"

# ── 4. dist/ dummy (tauri-build lo exige) ─────────────────────────────────
$dist = Join-Path $Destino "dist"
New-Item -ItemType Directory -Path $dist -Force | Out-Null
$index = Join-Path $dist "index.html"
if (-not (Test-Path $index)) {
    [System.IO.File]::WriteAllText($index, "<html><body>paridad</body></html>", $utf8)
    Write-Step "dist/index.html dummy creado"
}

Write-Step "Copia lista en $crate"
