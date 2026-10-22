// Publica una release del auto-actualizador en el KV `RELEASES` del Worker.
//
// Uso (desde cloudflare-sync/):
//
//   node scripts/publicar-release.mjs --version 0.1.1 --exe ../bin/school-tracker.exe
//   node scripts/publicar-release.mjs --version 0.1.1 --exe ../bin/school-tracker.exe \
//        --notes "Corregido el backup al cerrar"
//
// Qué hace:
//   1. Sube el binario al KV en la clave `file:<nombre>`.
//   2. Arma el manifiesto (el formato que entiende `internal/updater`) y lo sube
//      en la clave `manifest`.
//   3. Imprime la URL del manifesto, que es la que consulta la app.
//
// El manifiesto y los binarios los sirve el Worker en:
//   GET /release.json         -> el manifiesto
//   GET /release/<archivo>    -> el binario
//
// Las subidas se hacen con `wrangler kv key put` (usa la sesion de wrangler:
// hay que estar logueado con `npx wrangler whoami`).
//
// ⚠️ El limite de KV por valor es 25 MB: el `.exe` tiene que entrar.
//    Con `-trimpath -ldflags "-w -s"` (la build de release) entra de sobra.

import { execSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { basename, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// `fileURLToPath` y no `URL.pathname`: en Windows el pathname viene
// percent-encoded ("%20" por los espacios) y la ruta no existe.
const RAIZ = resolve(fileURLToPath(new URL('..', import.meta.url)));

function arg(nombre, porDefecto) {
  const i = process.argv.indexOf('--' + nombre);
  if (i >= 0 && i + 1 < process.argv.length) return process.argv[i + 1];
  return porDefecto;
}

const version = arg('version');
const exePath = arg('exe');
const notas = arg('notes', '');
const workerUrl = arg('worker', 'https://schooltracker-go-wails-v3.pedroluisnfc.workers.dev');

if (!version || !exePath) {
  console.error('Uso: node scripts/publicar-release.mjs --version <x.y.z> --exe <ruta del .exe> [--notas "..."]');
  process.exit(1);
}

const exe = resolve(exePath);
if (!existsSync(exe)) {
  console.error('No existe el binario: ' + exe);
  process.exit(1);
}

const nombre = basename(exe);
const bytes = readFileSync(exe);
const tam = bytes.length;
if (tam > 25 * 1024 * 1024) {
  console.error(`El binario pesa ${(tam / 1024 / 1024).toFixed(1)} MB y KV no guarda valores de mas de 25 MB.`);
  process.exit(1);
}
const sha256 = createHash('sha256').update(bytes).digest('hex');
const tamArchivo = statSync(exe).size;

console.log(`Release ${version}`);
console.log(`  binario: ${exe} (${(tamArchivo / 1024 / 1024).toFixed(1)} MB)`);
console.log(`  sha256:  ${sha256}`);

function kvPut(clave, rutaArchivo) {
  // Se usa `execSync` (con shell) y no `execFileSync`: en Windows `npx` es un
  // `.cmd`, que Node no puede ejecutar sin shell. Las comillas protegen las
  // rutas con espacios ("C:\Mis Proyectos\...").
  const cmd = `npx --yes wrangler kv key put --binding RELEASES --remote "${clave}" --path "${rutaArchivo}"`;
  execSync(cmd, { cwd: RAIZ, stdio: 'inherit' });
}

console.log('\n1/2  subiendo el binario...');
kvPut('file:' + nombre, exe);

const publicado = new Date().toISOString();
const manifiesto = {
  version,
  name: 'School Tracker ' + version,
  notes: notas,
  publishedAt: publicado,
  url: workerUrl + '/release/' + nombre,
  artifacts: [
    {
      url: workerUrl + '/release/' + nombre,
      filename: nombre,
      platform: 'windows',
      arch: 'amd64',
      size: tam,
      sha256,
    },
  ],
};

console.log('\n2/2  subiendo el manifiesto...');
// El manifiesto va por `--path` (archivo temporal): pasarlo como argumento de
// linea de comandos rompe con las comillas del JSON.
const manifiestoPath = join(tmpdir(), 'schooltracker-release-manifest.json');
writeFileSync(manifiestoPath, JSON.stringify(manifiesto, null, 2), 'utf8');
kvPut('manifest', manifiestoPath);

console.log('\nListo.');
console.log('  manifiesto: ' + workerUrl + '/release.json');
console.log('  binario:   ' + workerUrl + '/release/' + nombre);
console.log('\nLa app lo va a detectar en Ajustes > Actualizaciones (o al abrir la app).');
