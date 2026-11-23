// Publishes an auto-updater release into the worker's `RELEASES` KV.
//
// Usage (from anywhere in this repo):
//
//   node scripts/publicar-release.mjs --version 0.1.1 --exe bin/school-tracker.exe
//   node scripts/publicar-release.mjs --version 0.1.1 --exe bin/school-tracker.exe \
//        --notes "Fixed the backup on shutdown"
//   node scripts/publicar-release.mjs --version 0.1.1 --exe bin/school-tracker.exe \
//        --notes-file notas.md
//   node scripts/publicar-release.mjs --version 0.1.1 --exe bin/school-tracker.exe \
//        --apk bin/school-tracker.apk
//
// `--apk` adds an android/arm64 artifact to the same manifest, so the Android
// app (sideload) can update itself too. Normalmente lo llama
// `scripts/release.mjs`, que además valida los espejos de versión, compila y
// verifica lo que quedó publicado.
//
// What it does:
//   1. Uploads the binary under the KV key `file:<name>`.
//   2. Builds the manifest (`internal/updater`'s format) and uploads it under
//      the key `manifest`.
//   3. Prints the manifest URL, which is what installed apps poll.
//
// The worker serves both:
//   GET /release.json        -> the manifest
//   GET /release/<archivo>   -> the binary
//
// Uploads run through `wrangler kv key put`, so this needs an authenticated
// wrangler session (`npx wrangler whoami`).
//
// The binding lives in the sync-kit's project instance, not in this repo:
//   <worker-dir>/wrangler.toml       -> [[kv_namespaces]] binding = "RELEASES"
//   <worker-dir>/sync-project.json   -> workerUrl
// Override the directory with --worker-dir.
//
// ⚠️ KV stores values up to 25 MB: the `.exe` has to fit. The release build
//    (`-trimpath -ldflags "-w -s"`) fits comfortably.

import { execSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// `fileURLToPath`, not `URL.pathname`: on Windows the pathname comes
// percent-encoded ("%20" for the spaces in "Mis Proyectos") and does not exist.
const RAIZ = resolve(fileURLToPath(new URL('..', import.meta.url)));

const DEFAULT_WORKER_DIR = join(
  RAIZ, '..', '..',
  'Core Station', 'Cloudflare D1', 'worker', 'instances', 'school-tracker',
);

function arg(nombre, porDefecto) {
  const i = process.argv.indexOf('--' + nombre);
  if (i >= 0 && i + 1 < process.argv.length) return process.argv[i + 1];
  return porDefecto;
}

// Every value below is interpolated into a shell command line, so it has to
// pass an allowlist first (shell-injection guard).
const PATTERNS = {
  version: /^[\w][\w.\-+]{0,63}$/,
  file: /^[\w][\w.\- ]{0,127}$/,
  id: /^[0-9a-fA-F]{16,64}$/,
  url: /^https:\/\/[A-Za-z0-9._-]+(?::\d+)?$/,
  // Absolute paths: drive letters, slashes, dots, spaces. Anything a shell
  // could read as a metacharacter (quotes, $, backtick, ;, &, |, <, >) is out.
  path: /^[\w+.\-:/\\ ]{1,512}$/,
};

function guard(valor, nombre, patron) {
  if (!PATTERNS[patron].test(String(valor))) {
    throw new Error(`${nombre} looks unusable as a command argument: ${String(valor).slice(0, 80)}`);
  }
  return valor;
}

const version = arg('version');
const exePath = arg('exe');
// `--notes-file` exists for `scripts/release.mjs`: release notes are usually
// markdown with quotes and newlines, which do not survive a shell argument.
const notasPath = arg('notes-file');
let notas = arg('notes', '');
if (notasPath) {
  const rutaNotas = resolve(notasPath);
  if (!existsSync(rutaNotas)) {
    console.error(`notes file not found: ${rutaNotas}`);
    process.exit(1);
  }
  notas = readFileSync(rutaNotas, 'utf8').trim();
}
const workerDir = resolve(arg('worker-dir', DEFAULT_WORKER_DIR));
// --dry-run resolves the KV binding, the worker URL and the manifest, then
// stops before any upload (used to check the wiring against production).
const DRY_RUN = process.argv.includes('--dry-run');

if (!version || !exePath) {
  console.error('Usage: node scripts/publicar-release.mjs --version <x.y.z> --exe <path to .exe> [--notes "..."]');
  process.exit(1);
}
guard(version, '--version', 'version');

const exe = resolve(exePath);
if (!existsSync(exe)) {
  console.error(`binary not found: ${exe}`);
  process.exit(1);
}
guard(exe, '--exe', 'path');

const tomlPath = join(workerDir, 'wrangler.toml');
if (!existsSync(tomlPath)) {
  console.error(
    `no ${tomlPath}\n` +
    '  The RELEASES KV binding lives in the sync-kit project instance. Pass\n' +
    '  --worker-dir <path> if the kit is not next to this repo.',
  );
  process.exit(1);
}

// [[kv_namespaces]] blocks are `binding = "RELEASES"` + `id = "<hex>"`.
const releasesId = readFileSync(tomlPath, 'utf8')
  .split('[[kv_namespaces]]')
  .slice(1)
  .find((bloque) => /binding\s*=\s*"RELEASES"/.test(bloque))
  ?.match(/id\s*=\s*"([^"]+)"/)?.[1];
if (!releasesId) {
  console.error(`no KV id for binding "RELEASES" in ${tomlPath}`);
  process.exit(1);
}
guard(releasesId, 'RELEASES KV id', 'id');

let workerUrl = arg('worker');
if (!workerUrl) {
  const configPath = join(workerDir, 'sync-project.json');
  if (!existsSync(configPath)) {
    console.error(`no workerUrl: pass --worker or define it in ${configPath}`);
    process.exit(1);
  }
  workerUrl = JSON.parse(readFileSync(configPath, 'utf8')).workerUrl;
}
if (!workerUrl) {
  console.error(`no workerUrl defined for ${workerDir}`);
  process.exit(1);
}
guard(workerUrl, 'worker URL', 'url');
workerUrl = String(workerUrl).replace(/\/+$/, '');

const nombre = basename(exe);
guard(nombre, 'binary name', 'file');
const bytes = readFileSync(exe);
const tam = bytes.length;
if (tam > 25 * 1024 * 1024) {
  console.error(`the binary is ${(tam / 1024 / 1024).toFixed(1)} MB and KV rejects values over 25 MB.`);
  process.exit(1);
}
const sha256 = createHash('sha256').update(bytes).digest('hex');

// ── APK opcional (Android) ─────────────────────────────────────────────────
// El APK se publica en el MISMO namespace: el manifiesto lleva un artefacto
// `platform: android` y la app sideload lo descarga desde /release/<archivo>.
// KV corta en 25 MB, así que el APK tiene que ser arm64-only (ver
// `wails3 task android:package`, que limpia las otras ABI).
const apkPath = arg('apk');
let apk = null;
if (apkPath) {
  const ruta = resolve(apkPath);
  if (!existsSync(ruta)) {
    console.error(`APK not found: ${ruta}`);
    process.exit(1);
  }
  const nombreApk = basename(ruta);
  guard(nombreApk, 'APK name', 'file');
  const bytesApk = readFileSync(ruta);
  const tamApk = bytesApk.length;
  if (tamApk > 25 * 1024 * 1024) {
    console.error(
      `the APK is ${(tamApk / 1024 / 1024).toFixed(1)} MB and KV rejects values over 25 MB.\n` +
      '  Build it arm64-only: wails3 task android:package (cleans the other ABIs).',
    );
    process.exit(1);
  }
  apk = {
    ruta,
    nombre: nombreApk,
    tam: tamApk,
    sha256: createHash('sha256').update(bytesApk).digest('hex'),
  };
}

// versionCode del APK: Android lo compara para permitir la instalación, y el
// manifiesto lo guarda para que `release.mjs` detecte un olvido de bump.
const versionCode = (() => {
  try {
    const gradle = readFileSync(
      join(RAIZ, 'build', 'android', 'custom', 'app', 'build.gradle'), 'utf8');
    return Number(gradle.match(/versionCode\s+(\d+)/)?.[1] || 0);
  } catch {
    return 0;
  }
})();

console.log(`Release ${version}`);
console.log(`  worker:  ${workerUrl} (KV RELEASES ${releasesId})`);
console.log(`  binary:  ${exe} (${(statSync(exe).size / 1024 / 1024).toFixed(1)} MB)`);
console.log(`  sha256:  ${sha256}`);
if (apk) {
  console.log(`  APK:     ${apk.ruta} (${(apk.tam / 1024 / 1024).toFixed(1)} MB, versionCode ${versionCode})`);
  console.log(`  sha256:  ${apk.sha256}`);
}

function kvPut(clave, rutaArchivo) {
  // `execSync` (with a shell) instead of `execFileSync`: on Windows `npx` is a
  // `.cmd`, which Node cannot spawn without a shell. The quotes protect paths
  // with spaces; the interpolated values are allowlisted above.
  const cmd = `npx --yes wrangler kv key put --namespace-id=${releasesId} --remote "${clave}" --path "${rutaArchivo}"`;
  execSync(cmd, { cwd: workerDir, stdio: 'inherit' });
}

const publicado = new Date().toISOString();
const artefactos = [
  {
    url: `${workerUrl}/release/${nombre}`,
    filename: nombre,
    platform: 'windows',
    arch: 'amd64',
    size: tam,
    sha256,
  },
];
if (apk) {
  artefactos.push({
    url: `${workerUrl}/release/${apk.nombre}`,
    filename: apk.nombre,
    platform: 'android',
    arch: 'arm64',
    size: apk.tam,
    sha256: apk.sha256,
  });
}

const manifiesto = {
  version,
  name: 'School Tracker ' + version,
  notes: notas,
  publishedAt: publicado,
  url: `${workerUrl}/release/${nombre}`,
  artifacts: artefactos,
};
if (apk && versionCode > 0) manifiesto.versionCode = versionCode;

// The manifest travels by `--path` (temp file): passing it as a command-line
// argument breaks on the JSON's quotes.
const manifiestoPath = join(tmpdir(), 'schooltracker-release-manifest.json');
writeFileSync(manifiestoPath, JSON.stringify(manifiesto, null, 2), 'utf8');

if (DRY_RUN) {
  console.log('\n--dry-run: nothing uploaded. Plan:');
  console.log(`  kv put file:${nombre}  <- ${exe}`);
  if (apk) console.log(`  kv put file:${apk.nombre}  <- ${apk.ruta}`);
  console.log(`  kv put manifest       <- ${manifiestoPath}`);
  console.log(JSON.stringify(manifiesto, null, 2));
  process.exit(0);
}

const pasos = apk ? 3 : 2;
console.log(`\n1/${pasos}  uploading the binary...`);
kvPut(`file:${nombre}`, exe);

if (apk) {
  console.log(`\n2/${pasos}  uploading the APK...`);
  kvPut(`file:${apk.nombre}`, apk.ruta);
}

console.log(`\n${pasos}/${pasos}  uploading the manifest...`);
kvPut('manifest', manifiestoPath);

console.log('\nDone.');
console.log(`  manifest: ${workerUrl}/release.json`);
console.log(`  binary:   ${workerUrl}/release/${nombre}`);
if (apk) console.log(`  APK:      ${workerUrl}/release/${apk.nombre}`);
console.log('\nInstalled apps pick it up in Settings > Updates (or on launch).');
