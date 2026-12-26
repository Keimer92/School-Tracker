// One-command release: validate every version mirror, build, publish to the
// worker's `RELEASES` KV and verify what production is actually serving.
//
//   node scripts/release.mjs --notes "Fixed the attendance report"
//   node scripts/release.mjs --notes-file notas.md --skip-build
//   node scripts/release.mjs --android --notes "Android self-update"
//   node scripts/release.mjs --apk bin/school-tracker.apk --skip-build
//   node scripts/release.mjs --dry-run
//
// `--android` builds the APK (`wails3 task android:package`, arm64 only) and
// publishes it as an android artifact; `--apk` publishes one already built.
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
import { existsSync, readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs';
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
// `--android` builds the APK too; `--apk <ruta>` publishes an APK already built.
const CON_ANDROID = process.argv.includes('--android');
const notasArg = arg('notes', '');
const notasFile = arg('notes-file');
const workerDir = resolve(arg('worker-dir', DEFAULT_WORKER_DIR));
const exeArg = arg('exe', join('bin', 'school-tracker.exe'));
const apkArg = arg('apk', join('bin', 'school-tracker.apk'));

function fallar(mensaje) {
  console.error(`\n✖ ${mensaje}`);
  process.exit(1);
}

// ── Firma Android ───────────────────────────────────────────────────────────
// Gradle firma la release con ANDROID_KEYSTORE_* del entorno. Si no se
// exportan, cae a la clave debug y el APK no se puede instalar encima del
// anterior. Se leen de android-signing/keystore.properties (gitignored).
function configurarFirmaAndroid() {
  const propsPath = join(RAIZ, 'android-signing', 'keystore.properties');
  const props = {};
  if (existsSync(propsPath)) {
    for (const linea of readFileSync(propsPath, 'utf8').split(/\r?\n/)) {
      const i = linea.indexOf('=');
      if (i < 0) continue;
      props[linea.slice(0, i).trim()] = linea.slice(i + 1).trim();
    }
  }
  const archivo = process.env.ANDROID_KEYSTORE_FILE ||
    (props.storeFile ? resolve(RAIZ, 'android-signing', props.storeFile) : '');
  if (archivo && existsSync(archivo)) {
    process.env.ANDROID_KEYSTORE_FILE = archivo;
    if (!process.env.ANDROID_KEYSTORE_PASSWORD) process.env.ANDROID_KEYSTORE_PASSWORD = props.storePassword || '';
    if (!process.env.ANDROID_KEY_ALIAS) process.env.ANDROID_KEY_ALIAS = props.keyAlias || '';
    if (!process.env.ANDROID_KEY_PASSWORD) {
      process.env.ANDROID_KEY_PASSWORD = props.keyPassword || props.storePassword || '';
    }
    return archivo;
  }
  return '';
}

function buscarApksigner() {
  const sdk = process.env.ANDROID_SDK_ROOT || process.env.ANDROID_HOME || '';
  if (sdk) {
    const base = join(sdk, 'build-tools');
    if (existsSync(base)) {
      for (const version of readdirSync(base).sort().reverse()) {
        for (const nombre of process.platform === 'win32' ? ['apksigner.bat', 'apksigner'] : ['apksigner', 'apksigner.bat']) {
          const ruta = join(base, version, nombre);
          if (existsSync(ruta)) return ruta;
        }
      }
    }
  }
  return process.platform === 'win32' ? 'apksigner.bat' : 'apksigner';
}

function verificarFirmaApk(apkPath) {
  const signer = buscarApksigner();
  let salida = '';
  try {
    salida = execFileSync(signer, ['verify', '--print-certs', apkPath], {
      encoding: 'utf8',
      shell: process.platform === 'win32',
    });
  } catch (e) {
    fallar(`no se pudo verificar la firma de ${basename(apkPath)} con apksigner: ${e.stderr || e.message}`);
  }
  if (/CN=Android Debug/i.test(salida)) {
    fallar(
      `el APK ${basename(apkPath)} está firmado con la clave debug.\n` +
      '  Configurá android-signing/keystore.properties (o ANDROID_KEYSTORE_*) y recompilá:\n' +
      '  un APK debug no se instala encima de la versión firmada con la clave release.',
    );
  }
  console.log(`  ✓ firma Android verificada (${basename(apkPath)})`);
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
  { archivo: 'build/windows/inno/installer.iss', etiqueta: 'installer.iss (AppVersion)', patron: /#define\s+AppVersion\s+"([^"]+)"/ },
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
const apk = resolve(RAIZ, apkArg);

if (DRY_RUN) {
  console.log('\n--dry-run: no se compila ni se publica. Plan:');
  console.log(`  wails3 build${SKIP_BUILD ? ' (omitido por --skip-build)' : ''}`);
  if (CON_ANDROID) console.log('  wails3 task android:package');
  console.log(`  publicar ${exe}`);
  if (CON_ANDROID) console.log(`  publicar ${apk} (android/arm64)`);
  console.log('  verificar /release.json y cada artefacto');
  process.exit(0);
}

if (!SKIP_BUILD) {
  console.log('\n1/4  wails3 build...');
  execSync('wails3 build', { cwd: RAIZ, stdio: 'inherit' });
  if (CON_ANDROID) {
    if (!configurarFirmaAndroid()) {
      fallar(
        'no hay firma Android configurada para compilar el APK.\n' +
        '  Falta android-signing/keystore.properties (o las variables ANDROID_KEYSTORE_*).\n' +
        '  Sin la keystore release el APK sale firmado en debug y no sirve como actualización.',
      );
    }
    console.log('\n     wails3 task android:package...');
    execSync('wails3 task android:package', { cwd: RAIZ, stdio: 'inherit' });
  }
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

// ── 4. Publicar ────────────────────────────────────────────────────────────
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

// El worker sirve el manifiesto y los binarios; se resuelve antes de publicar
// para poder comparar contra la release anterior.
const configPath = join(workerDir, 'sync-project.json');
if (!existsSync(configPath)) fallar(`no existe ${configPath}: no puedo verificar la publicación`);
const workerUrl = String(JSON.parse(readFileSync(configPath, 'utf8')).workerUrl || '').replace(/\/+$/, '');
if (!workerUrl) fallar(`workerUrl vacío en ${configPath}`);

if (CON_ANDROID) {
  if (!existsSync(apk)) {
    fallar(`no existe el APK ${apk}. Corré \`wails3 task android:package\` o pasá --apk <ruta>.`);
  }
  verificarFirmaApk(apk);

  // versionCode: Android rechaza una instalación con un código menor o igual
  // al instalado. Las dos copias del build.gradle tienen que coincidir, y el
  // número tiene que subir respecto de la última release publicada.
  const leerVersionCode = (ruta) => {
    try {
      return Number(readFileSync(ruta, 'utf8').match(/versionCode\s+(\d+)/)?.[1] || 0);
    } catch {
      return 0;
    }
  };
  const codeFuente = leerVersionCode(join(RAIZ, 'build/android/custom/app/build.gradle'));
  const codeGenerado = leerVersionCode(join(RAIZ, 'build/android/app/build.gradle'));
  if (codeFuente > 0 && codeGenerado > 0 && codeFuente !== codeGenerado) {
    fallar(
      `versionCode desincronizado: custom/app/build.gradle=${codeFuente}, app/build.gradle=${codeGenerado}.\n` +
      '  Copiá el valor nuevo a las dos (o usá la tarjeta Version de Compass).',
    );
  }

  const previo = await fetch(`${workerUrl}/release.json`, { cache: 'no-store' })
    .then((r) => (r.ok ? r.json() : null))
    .catch(() => null);
  if (previo && Number(previo.versionCode) > 0 && codeFuente <= Number(previo.versionCode)) {
    fallar(
      `versionCode ${codeFuente} no es mayor que el publicado (${previo.versionCode}).\n` +
      '  Android rechaza la instalación ("app no instalada"). Subí versionCode en\n' +
      '  build/android/{app,custom/app}/build.gradle antes de publicar.',
    );
  }
  console.log(`       APK ${basename(apk)} · versionCode ${codeFuente} · ${(statSync(apk).size / 1024 / 1024).toFixed(1)} MB`);
}

const argsPublicar = [
  join(RAIZ, 'scripts', 'publicar-release.mjs'),
  '--version', version,
  '--exe', exe,
  '--worker-dir', workerDir,
];
if (CON_ANDROID) argsPublicar.push('--apk', apk);
if (notasFile) {
  argsPublicar.push('--notes-file', resolve(notasFile));
} else if (notasArg) {
  argsPublicar.push('--notes', notasArg);
}

console.log('\n3/4  publicando en el worker...');
execFileSync(process.execPath, argsPublicar, { cwd: RAIZ, stdio: 'inherit' });

// ── 5. Verificar lo que sirve producción ───────────────────────────────────
console.log(`\n4/4  verificando ${workerUrl}/release.json ...`);

// KV es EVENTUALMENTE consistente: después del `kv put`, otro PoP puede
// seguir sirviendo el manifiesto anterior hasta ~60 s (pasó en la 1.1.0: la
// subida fue correcta y la verificación falló por leer el manifiesto viejo).
// Se reintenta con espera en vez de abortar.
const esperarManifiesto = async (intentos = 24, esperaMs = 5000) => {
  let ultimo = null;
  for (let i = 0; i < intentos; i++) {
    const res = await fetch(`${workerUrl}/release.json`, { cache: 'no-store' });
    if (res.ok) {
      ultimo = await res.json();
      if (String(ultimo.version) === version) return ultimo;
    }
    if (i < intentos - 1) {
      process.stdout.write(
        `       esperando a que KV propague la versión ${version}… (${((i + 1) * esperaMs) / 1000}s)\r`,
      );
      await new Promise((r) => setTimeout(r, esperaMs));
    }
  }
  return ultimo;
};

const manifiesto = await esperarManifiesto();
if (!manifiesto) fallar('/release.json no respondió');
if (String(manifiesto.version) !== version) {
  fallar(
    `el manifiesto publicado sigue diciendo ${manifiesto.version} y se publicó ${version}.\n` +
    '  La subida no llegó al KV que sirve el worker: revisá el namespace y el deploy.',
  );
}

const artefactos = Array.isArray(manifiesto.artifacts) ? manifiesto.artifacts : [];
if (artefactos.length === 0) fallar('el manifiesto no trae artefactos');

const esperados = [{ plataforma: 'windows', nombre: basename(exe), tam, sha256 }];
if (CON_ANDROID) {
  const bytesApk = readFileSync(apk);
  esperados.push({
    plataforma: 'android',
    nombre: basename(apk),
    tam: bytesApk.length,
    sha256: createHash('sha256').update(bytesApk).digest('hex'),
  });
}

for (const esperado of esperados) {
  const artefacto = artefactos.find((a) => a.platform === esperado.plataforma);
  if (!artefacto) fallar(`el manifiesto no trae un artefacto para ${esperado.plataforma}`);
  if (String(artefacto.filename) !== esperado.nombre) {
    fallar(`el artefacto ${esperado.plataforma} se llama ${artefacto.filename} y se subió ${esperado.nombre}`);
  }
  if (String(artefacto.sha256 || '').toLowerCase() !== esperado.sha256) {
    fallar(`el sha256 del artefacto ${esperado.plataforma} no coincide con el archivo subido`);
  }
  if (Number(artefacto.size) !== esperado.tam) {
    fallar(`el manifiesto declara ${artefacto.size} bytes para ${esperado.plataforma} y el archivo tiene ${esperado.tam}`);
  }

  // Se descarga el artefacto servido y se compara byte a byte: es la única
  // comprobación que no depende de cómo responda el worker. `HEAD` NO sirve
  // acá: `/release/<archivo>` solo atiende GET y devuelve 404 para HEAD.
  // Reintentos porque un artefacto recién subido puede tardar unos segundos en
  // aparecer en el PoP que atiende esta petición.
  let res = null;
  for (let i = 0; i < 10; i++) {
    res = await fetch(artefacto.url);
    if (res.ok) break;
    await new Promise((r) => setTimeout(r, 3000));
  }
  if (!res || !res.ok) {
    fallar(`el artefacto ${esperado.plataforma} respondió ${res ? res.status : 'sin respuesta'} en ${artefacto.url}`);
  }
  const servido = Buffer.from(await res.arrayBuffer());
  if (servido.length !== esperado.tam) {
    fallar(`el artefacto ${esperado.plataforma} servido tiene ${servido.length} bytes y se subieron ${esperado.tam}`);
  }
  const shaServido = createHash('sha256').update(servido).digest('hex');
  if (shaServido !== esperado.sha256) {
    fallar(`el sha256 del artefacto ${esperado.plataforma} servido no coincide con el archivo subido (¿caché del CDN?)`);
  }
  console.log(`       ✓ ${esperado.plataforma}: ${artefacto.url}`);
}

console.log('\n✓ Release publicada y verificada.');
console.log(`  manifiesto: ${workerUrl}/release.json`);
console.log(`  versión:    ${version}`);
console.log('\nLas apps instaladas la ven en el próximo arranque (o al abrir Ajustes > Actualizaciones).');
if (CON_ANDROID) {
  console.log('Android: la primera vez el usuario debe permitir «Instalar apps desconocidas» para School Tracker; al volver con el permiso el instalador se abre solo.');
}
