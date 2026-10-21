<#
.SYNOPSIS
    Verifica que el backend Go devuelva EXACTAMENTE lo mismo que el backend Rust
    del proyecto original (Tauri).

.DESCRIPTION
    El script hace cuatro cosas:

      1. Prepara una COPIA del proyecto original en la carpeta temporal
         (el original es de SOLO LECTURA: nunca se lo toca) y le agrega el
         generador de referencia Rust.
      2. Compila y ejecuta ese generador: crea una base SQLite TEMPORAL,
         aplica el esquema + las migraciones + la semilla original + el
         fixture compartido, e invoca los comandos por el MISMO canal IPC que
         usa el frontend, volcando las respuestas a JSON.
      3. Ejecuta el generador Go: la misma base temporal, el mismo fixture y
         los mismos comandos, pero invocados por `api.Service.Call` (el mismo
         punto de entrada que usa el frontend).
      4. Compara los dos JSON campo por campo y muestra el diff.

    Los datos de prueba viven en:
      cmd/paridad/fixture.sql        (contenido idéntico de las dos bases)
      cmd/paridad/comandos.json      (comandos y argumentos, en orden)
      cmd/paridad/diferencias-conocidas.json  (divergencias ya documentadas)

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File scripts/paridad.ps1
    powershell -ExecutionPolicy Bypass -File scripts/paridad.ps1 -Estricto     # falla también con las conocidas
    powershell -ExecutionPolicy Bypass -File scripts/paridad.ps1 -SinRust      # solo genera el volcado Go
#>

[CmdletBinding()]
param(
    [string]$CopiaRust = (Join-Path $env:TEMP "schooltracker-rust"),
    [switch]$ForzarCopia,
    [switch]$SinRust,
    [switch]$Estricto,
    [string]$Salida = (Join-Path $env:TEMP "paridad")
)

$ErrorActionPreference = "Stop"

$raiz = Split-Path -Parent $PSCommandPath
$raiz = Split-Path -Parent $raiz          # <repo>/scripts -> <repo>
Set-Location $raiz

$fixture  = Join-Path $raiz "cmd\paridad\fixture.sql"
$spec     = Join-Path $raiz "cmd\paridad\comandos.json"
$conocidas = Join-Path $raiz "cmd\paridad\diferencias-conocidas.json"

function Step($msg) { Write-Host "`n=== $msg" -ForegroundColor Cyan }
function Info($msg) { Write-Host "    $msg" }

# Corre un programa nativo sin que su stderr (warnings de Rust, etc.) dispare
# la terminación por error: el resultado se decide con el código de salida.
function Invoke-Native {
    param(
        [Parameter(Mandatory = $true)][string]$Programa,
        [Parameter(Mandatory = $true)][string[]]$Argumentos
    )
    $previo = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try {
        & $Programa @Argumentos | Out-Host
        $codigo = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $previo
    }
    return $codigo
}

# ── Herramientas ───────────────────────────────────────────────────────────
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    $goBin = "C:\Program Files\Go\bin"
    if (Test-Path $goBin) { $env:PATH = "$goBin;$env:PATH" }
}
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "No se encontró 'go' en el PATH."
}
$tieneCargo = [bool](Get-Command cargo -ErrorAction SilentlyContinue)

New-Item -ItemType Directory -Path $Salida -Force | Out-Null
$jsonRust = Join-Path $Salida "rust.json"
$jsonGo   = Join-Path $Salida "go.json"
$informe  = Join-Path $Salida "informe.json"

Step "1/4  Generador de referencia RUST"
if ($SinRust) {
    Info "omitido (-SinRust)"
} elseif (-not $tieneCargo) {
    Info "NO se encontró 'cargo': se omite la referencia Rust."
    Info "Se puede compilar la referencia con: cargo build --offline --bin paridad_dump"
} else {
    $preparar = Join-Path $raiz "scripts\rust\preparar.ps1"
    # Ojo: `$LASTEXITCODE` no aplica a un script de PowerShell: si algo falla
    # adentro, la excepción se propaga sola (ErrorActionPreference = Stop).
    & $preparar -Destino $CopiaRust -Forzar:$ForzarCopia

    Push-Location (Join-Path $CopiaRust "src-tauri")
    try {
        Info "compilando paridad_dump (cargo build --offline)..."
        $rc = Invoke-Native -Programa "cargo" -Argumentos @("build", "--offline", "--bin", "paridad_dump")
        if ($rc -ne 0) { throw "Falló la compilación del generador Rust (cargo exit $rc)." }

        $exe = Join-Path (Join-Path $CopiaRust "src-tauri") "target\debug\paridad_dump.exe"
        Info "generando la referencia..."
        $rc = Invoke-Native -Programa $exe -Argumentos @(
            "--db", (Join-Path $Salida "paridad-rust.db"),
            "--fixture", $fixture,
            "--spec", $spec,
            "--out", $jsonRust
        )
        if ($rc -ne 0) { throw "Falló el generador Rust (exit $rc)." }
    } finally {
        Pop-Location
    }
}

Step "2/4  Generador de referencia GO"
Info "creando la base temporal y ejecutando los comandos por api.Service.Call..."
$rc = Invoke-Native -Programa "go" -Argumentos @(
    "run", "./cmd/paridad", "dump",
    "--db", (Join-Path $Salida "paridad-go.db"),
    "--fixture", $fixture,
    "--spec", $spec,
    "--out", $jsonGo
)
if ($rc -ne 0) { throw "Falló el generador Go (exit $rc)." }

Step "3/4  Comparación"
if (-not (Test-Path $jsonRust)) {
    Info "No hay referencia Rust: se comparó sólo el volcado Go consigo mismo (sin sentido)."
    Info "Corré el script sin -SinRust (y con cargo disponible) para comparar de verdad."
    exit 2
}

$argsCompare = @("run", "./cmd/paridad", "compare", "--rust", $jsonRust, "--go", $jsonGo,
                  "--permitidos", $conocidas, "--out", $informe)
if ($Estricto) { $argsCompare += "--estricto" }
$codigo = Invoke-Native -Programa "go" -Argumentos $argsCompare

Step "4/4  Resumen"
Info "referencia Rust: $jsonRust"
Info "salida Go:       $jsonGo"
Info "informe:         $informe"
if ($codigo -eq 0) {
    Write-Host "`nPARIDAD OK: sin diferencias nuevas.`n" -ForegroundColor Green
} else {
    Write-Host "`nPARIDAD: hay diferencias (ver el detalle arriba).`n" -ForegroundColor Yellow
}
exit $codigo
