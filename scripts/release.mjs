// One-command release: validate every version mirror, build, publish to the
// worker's `RELEASES` KV and verify what production is actually serving.
//
//   node scripts/release.mjs --notes "Fixed the attendance report"
//   node scripts/release.mjs --notes-file notas.md --skip-build
//   node scripts/release.mjs --dry-run
//
// Why this exists: publishing used to be "bump every mirror by hand, build,
// then run publicar-release.mjs and hope". A mirror left behind ships a binary
// that reports one version while the manifest says another, and the updater
// then either loops or never offers the update. This script fails before
// uploading if any mirror disagrees with `main.go`.
//
// The distribution channel is the Cloudflare Worker (KV `RELEASES`), not
// GitHub: `/release.json` is the manifest and `/release/<file>` the binary.
//
// Rollback note: the Wails updater only moves FORWARD (`version > current`),
// so republishing an old version never reaches clients that already updated.
// A rollback is a new, higher version built from the old code.

import { execFileSync, execSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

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

const DRY_RUN = process.argv.includes('--dry-run');
const SKIP_BUILD = process.argv.includes('--skip-build');
const notasArg = arg('notes', '');
const notasFile = arg('notes-file');
const workerDir = resolve(arg('worker-dir', DEFAULT_WORKER_DIR));
const exeArg = arg('exe', join('bin', 'school-tracker.exe'));

function fallar(mensaje) {
  console.error(`\n✖ ${mensaje}`);
  process.exit(1);
}

// ── 1. Version, single source of truth ──────────────────────────────────────
const mainGo = readFileSync(join(RAIZ, 'main.go'), 'utf8');
const version = mainGo.match(/^const version = "([^"]+)"/m)?.[1];
if (!version) fallar('no pude leer `const version` de main.go');

const versionPedida = arg('version');
if (versionPedida && versionPedida.replace(/^v/, '') !== version) {
  fallar(
    `--version ${versionPedida} no coincide con main.go (${version}).\n` +
    '  main.go es la fuente de verdad: cambiala ahí (o con la tarjeta Version\n' +
    '  de Compass, que actualiza todos los espejos) y volvé a correr esto.',
  );
}

// ── 2. Every mirror must agree (AGENTS.md, gotcha 15) ──────────────────────
// `normalizar` adapta los formatos de cuatro partes (1.0.0.0) a tres.
const tresPartes = (v) => v.split('.').slice(0, 3).join('.');

const ESPEJOS = [
  // Indentado a propósito: el `version: '3'` de la cabecera es el formato del
  // archivo, no la versión de la app.
  { archivo: 'build/config.yml', etiqueta: 'config.yml', patron: /^[ \t]+version:\s*["']([^"']+)["']/m },
  { archivo: 'frontend/package.json', etiqueta: 'package.json', patron: /^\s*"version":\s*"([^"]+)"/m },
  { archivo: 'build/windows/nsis/project.nsi', etiqueta: 'project.nsi (INFO_PRODUCTVERSION)', patron: /^!define\s+INFO_PRODUCTVERSION\s+"([^"]+)"/m },
  { archivo: 'build/windows/info.json', etiqueta: 'info.json (file_version)', patron: /"file_version":\s*"([^"]+)"/, normalizar: tresPartes },
  { archivo: 'build/windows/info.json', etiqueta: 'info.json (product_version)', patron: /"product_version":\s*"([^"]+)"/, normalizar: tresPartes },
  { archivo: 'build/windows/info.json', etiqueta: 'info.json (ProductVersion)', patron: /"ProductVersion":\s*"([^"]+)"/ },
  { archivo: 'build/android/app/build.gradle', etiqueta: 'android app/build.gradle (versionName)', patron: /versionName\s+"([^"]+)"/ },
  { archivo: 'build/android/custom/app/build.gradle', etiqueta: 'android custom/app/build.gradle (versionName)', patron: /versionName\s+"([^"]+)"/ },
  { archivo: 'build/darwin/Info.plist', etiqueta: 'darwin/Info.plist (CFBundleShortVersionString)', patron: /CFBundleShortVersionString<\/key>\s*<string>([^<]+)<\/string>/ },
  { archivo: 'build/ios/Info.plist', etiqueta: 'ios/Info.plist (CFBundleShortVersionString)', patron: /CFBundleShortVersionString<\/key>\s*<string>([^<]+)<\/string>/ },
];

const desajustes = [];
const faltantes = [];
for (const espejo of ESPEJOS) {
  const ruta = join(RAIZ, espejo.archivo);
  if (!existsSync(ruta)) { faltantes.push(espejo.etiqueta); continue; }
  const texto = readFileSync(ruta, 'utf8');
  const valor = texto.match(espejo.patron)?.[1];
  if (!valor) {
    desajustes.push(`${espejo.etiqueta}: no encontré la versión en ${espejo.archivo}`);
    continue;
  }
  const comparado = espejo.normalizar ? espejo.normalizar(valor) : valor;
  if (comparado !== version) {
    desajustes.push(`${espejo.etiqueta}: ${valor} (main.go dice ${version})`);
  }
}

console.log(`Release ${version}`);
console.log(`  espejos: ${ESPEJOS.length - faltantes.length} revisados`);
if (faltantes.length) console.log(`  omitidos (no existen): ${faltantes.join(', ')}`);

if (desajustes.length) {
  console.error('\n✖ Espejos de versión desincronizados:');
  for (const d of desajustes) console.error(`   · ${d}`);
  console.error(
    '\n  Corregilos (o usá la tarjeta Version de Compass, que los actualiza\n' +
    '  todos) y volvé a correr. Si se publica así, el binario reporta una\n' +
    '  versión distinta a la del manifiesto y el actualizador falla.',
  );
  process.exit(1);
}
console.log('  ✓ todos los espejos coinciden');

// ── 3. Build ───────────────────────────────────────────────────────────────
const exe = resolve(RAIZ, exeArg);

if (DRY_RUN) {
  console.log('\n--dry-run: no se compila ni se publica. Plan:');
  console.log(`  wails3 build${SKIP_BUILD ? ' (omitido por --skip-build)' : ''}`);
  console.log(`  publicar ${exe}`);
  console.log('  verificar /release.json y /release/<archivo>');
  process.exit(0);
}

if (!SKIP_BUILD) {
  console.log('\n1/4  wails3 build...');
  execSync('wails3 build', { cwd: RAIZ, stdio: 'inherit' });
} else {
  console.log('\n1/4  build omitido (--skip-build)');
}

if (!existsSync(exe)) {
  fallar(
    `no existe el binario ${exe}.\n` +
    '  `wails3 build` debería dejarlo en bin/school-tracker.exe; si tu build\n' +
    '  usa otro nombre, pasalo con --exe <ruta>.',
  );
}

// ── 4. Publish ─────────────────────────────────────────────────────────────
const bytes = readFileSync(exe);
const tam = bytes.length;
const sha256 = createHash('sha256').update(bytes).digest('hex');
console.log(`\n2/4  binario ${basename(exe)} · ${(tam / 1024 / 1024).toFixed(1)} MB · sha256 ${sha256.slice(0, 16)}…`);

if (tam > 25 * 1024 * 1024) {
  fallar(
    `el binario pesa ${(tam / 1024 / 1024).toFixed(1)} MB y el KV rechaza más de 25 MB.\n` +
    '  Compilá con `-trimpath -ldflags "-w -s"` o mové los binarios a R2.',
  );
}

const argsPublicar = [
  join(RAIZ, 'scripts', 'publicar-release.mjs'),
  '--version', version,
  '--exe', exe,
  '--worker-dir', workerDir,
];
if (notasFile) {
  argsPublicar.push('--notes-file', resolve(notasFile));
} else if (notasArg) {
  argsPublicar.push('--notes', notasArg);
}

console.log('\n3/4  publicando en el worker...');
execFileSync(process.execPath, argsPublicar, { cwd: RAIZ, stdio: 'inherit' });

// ── 5. Verify what production serves ───────────────────────────────────────
const configPath = join(workerDir, 'sync-project.json');
if (!existsSync(configPath)) fallar(`no existe ${configPath}: no puedo verificar la publicación`);
const workerUrl = String(JSON.parse(readFileSync(configPath, 'utf8')).workerUrl || '').replace(/\/+$/, '');
if (!workerUrl) fallar(`workerUrl vacío en ${configPath}`);

console.log(`\n4/4  verificando ${workerUrl}/release.json ...`);

const manifiestoRes = await fetch(`${workerUrl}/release.json`, { cache: 'no-store' });
if (!manifiestoRes.ok) fallar(`/release.json respondió ${manifiestoRes.status}`);
const manifiesto = await manifiestoRes.json();

if (String(manifiesto.version) !== version) {
  fallar(`el manifiesto publicado dice ${manifiesto.version} y se publicó ${version} (¿caché del worker?)`);
}

const artefacto = Array.isArray(manifiesto.artifacts) ? manifiesto.artifacts[0] : null;
if (!artefacto) fallar('el manifiesto no trae artefactos');
if (String(artefacto.sha256 || '').toLowerCase() !== sha256) {
  fallar('el sha256 del manifiesto no coincide con el binario que se subió');
}
if (Number(artefacto.size) !== tam) {
  fallar(`el manifiesto declara ${artefacto.size} bytes y el binario tiene ${tam}`);
}

const artefactoRes = await fetch(artefacto.url, { method: 'HEAD' });
if (!artefactoRes.ok) fallar(`el binario publicado respondió ${artefactoRes.status} en ${artefacto.url}`);
const largo = Number(artefactoRes.headers.get('content-length') || 0);
if (largo && largo !== tam) {
  fallar(`el binario servido tiene ${largo} bytes y se subieron ${tam}`);
}

console.log('\n✓ Release publicada y verificada.');
console.log(`  manifiesto: ${workerUrl}/release.json`);
console.log(`  binario:    ${artefacto.url}`);
console.log(`  versión:    ${version}`);
console.log('\nLas apps instaladas la ven en el próximo arranque (o al abrir Ajustes > Actualizaciones).');
