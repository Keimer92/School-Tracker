#!/usr/bin/env node
/**
 * d1-provision.mjs — Aprovisiona la infraestructura Cloudflare (D1 + KV) para
 * School Tracker sobre la base NUEVA.
 *
 * Qué hace (TODO es idempotente: se puede correr las veces que haga falta):
 *   1. Resuelve la base D1 del binding "DB" declarado en wrangler.toml.
 *      - Si NO existe en la cuenta, opcionalmente la crea
 *        (`wrangler d1 create <nombre>`) y escribe su database_id en el TOML.
 *   2. Aplica el esquema `schema.sql` a la base remota (CREATE TABLE IF NOT
 *      EXISTS → se puede re-aplicar sin romper nada) + la migración de
 *      `scripts/migrate-asistencia.sql`.
 *   3. Verifica/crea los KV namespaces SCHOOL_ROUTING y USERS y deja sus ids
 *      en el wrangler.toml.
 *   4. Reutiliza (o acuña) la school key del colegio "nube" de schools.json y
 *      la registra en el KV SCHOOL_ROUTING.
 *   5. (Con --deploy) hace `wrangler deploy` del Worker.
 *
 * Uso:
 *   node scripts/d1-provision.mjs              # plan + confirmación interactiva
 *   node scripts/d1-provision.mjs --dry-run    # solo muestra el plan, no toca nada
 *   node scripts/d1-provision.mjs --yes        # sin confirmaciones (CI / scripts)
 *   node scripts/d1-provision.mjs --no-create  # no crear la base si falta (falla)
 *   node scripts/d1-provision.mjs --no-kv      # no crear/verificar los KV namespaces
 *   node scripts/d1-provision.mjs --skip-schema# no aplicar schema.sql
 *   node scripts/d1-provision.mjs --deploy     # además despliega el Worker
 *
 * Requisitos: node >= 18 y wrangler logueado (`npx wrangler login`).
 */

import { execSync } from 'node:child_process';
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import crypto from 'node:crypto';
import readline from 'node:readline';

const __dirname = dirname(fileURLToPath(import.meta.url));
const ROOT = join(__dirname, '..');

const FLAGS = {
  dryRun: process.argv.includes('--dry-run'),
  yes: process.argv.includes('--yes'),
  noCreate: process.argv.includes('--no-create'),
  noKv: process.argv.includes('--no-kv'),
  skipSchema: process.argv.includes('--skip-schema'),
  deploy: process.argv.includes('--deploy'),
};

const PLACEHOLDER_DB = 'REEMPLAZAR_CON_EL_ID_DE_LA_BASE_NUEVA';

// ---------------------------------------------------------------------------
// Utilidades
// ---------------------------------------------------------------------------

/** Ejecuta wrangler y devuelve stdout. Lanza con un mensaje legible. */
function wrangler(args, { allowFail = false } = {}) {
  const cmd = `${WRANGLER_CMD} ${args}`;
  console.log(`\n$ ${cmd}`);
  try {
    return execSync(cmd, {
      cwd: ROOT,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'pipe'],
      shell: true,
    }).trim();
  } catch (e) {
    if (allowFail) return '';
    const salida = [e.stdout, e.stderr].filter(Boolean).join('\n').trim();
    throw new Error(`wrangler ${args} falló:\n${salida || e.message}`);
  }
}

/** Detecta si el binario `wrangler` está en el PATH; si no, usa `npx wrangler`. */
function detectarWrangler() {
  try {
    execSync('wrangler --version', { stdio: 'ignore', shell: true });
    return 'wrangler';
  } catch {
    return 'npx --yes wrangler';
  }
}
let WRANGLER_CMD = 'npx --yes wrangler';

/** Escribe texto en UTF-8 sin BOM (GOTCHA: Set-Content rompe el encoding). */
function escribir(archivo, contenido) {
  writeFileSync(archivo, contenido, 'utf8');
}

function leerToml() {
  return readFileSync(join(ROOT, 'wrangler.toml'), 'utf8');
}

/**
 * Devuelve el texto del bloque de tabla `[[tabla]]` del TOML.
 * `indice` permite elegir entre varios bloques del mismo tipo (p. ej. los dos
 * [[kv_namespaces]]). Devuelve null si no existe.
 * Se parsea línea a línea para no confundirse con menciones a "[[tabla]]"
 * dentro de comentarios.
 */
function bloqueTabla(toml, tabla, indice = 0) {
  const lineas = toml.split(/\r?\n/);
  let dentro = false;
  let n = 0;
  let buf = [];
  for (const linea of lineas) {
    const t = linea.trim();
    if (t.startsWith('[')) {
      if (dentro) {
        if (n === indice) return buf.join('\n');
        n++;
        dentro = false;
        buf = [];
      }
      if (t === `[[${tabla}]]` || t === `[${tabla}]`) {
        dentro = true;
        buf = [];
      }
      continue;
    }
    if (dentro) buf.push(linea);
  }
  if (dentro && n === indice) return buf.join('\n');
  return null;
}

/** Devuelve el valor de una clave simple dentro de una tabla del TOML. */
function valorEnBloque(toml, tabla, clave, indice = 0) {
  const bloque = bloqueTabla(toml, tabla, indice);
  if (bloque === null) return null;
  return bloque.match(new RegExp(`${clave}\\s*=\\s*"([^"]*)"`))?.[1] ?? null;
}

/** Reemplaza una clave dentro de una tabla del TOML, conservando el resto. */
function reemplazarEnBloque(toml, tabla, clave, valor, indice = 0) {
  const bloque = bloqueTabla(toml, tabla, indice);
  if (bloque === null) throw new Error(`No se encontró el bloque [[${tabla}]] en wrangler.toml`);
  const nuevoBloque = bloque.replace(
    new RegExp(`(${clave}\\s*=\\s*)"[^"]*"`),
    `$1"${valor}"`,
  );
  if (nuevoBloque === bloque) throw new Error(`No se encontró ${clave} dentro de [[${tabla}]]`);
  return toml.replace(bloque, nuevoBloque);
}

function confirmar(pregunta) {
  if (FLAGS.yes) return Promise.resolve(true);
  const rl = readline.createInterface({ input: process.stdin, output: process.stdout });
  return new Promise((resolve) => {
    rl.question(`${pregunta} [s/N] `, (r) => {
      rl.close();
      resolve(/^s(i)?$/i.test(r.trim()));
    });
  });
}

/** Lista de bases D1 de la cuenta (normaliza el formato de wrangler v3/v4). */
function listarBases() {
  const out = wrangler('d1 list --json', { allowFail: true });
  if (!out) return [];
  try {
    const json = JSON.parse(out);
    const arr = Array.isArray(json) ? json : (json.result ?? []);
    return arr.map((d) => ({ uuid: d.uuid ?? d.database_id ?? d.id, name: d.name }));
  } catch {
    return [];
  }
}

/** Crea la base y devuelve su database_id. */
function crearBase(nombre) {
  const out = wrangler(`d1 create ${nombre}`);
  const m =
    out.match(/database_id\s*=\s*"([^"]+)"/) ||
    out.match(/"database_id"\s*:\s*"([^"]+)"/) ||
    out.match(/uuid\s*=\s*"([^"]+)"/i) ||
    out.match(/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})/i);
  if (!m) throw new Error(`No se pudo extraer el database_id de:\n${out}`);
  return m[1];
}

/** Crea un KV namespace y devuelve su id. */
function crearNamespace(binding) {
  const out = wrangler(`kv namespace create ${binding}`);
  const m =
    out.match(/id\s*=\s*"([^"]+)"/) ||
    out.match(/"id"\s*:\s*"([^"]+)"/) ||
    out.match(/([0-9a-f]{32})/i);
  if (!m) throw new Error(`No se pudo extraer el id del KV ${binding} de:\n${out}`);
  return m[1];
}

function schoolKey() {
  return `stp_${crypto.randomBytes(9).toString('hex')}`;
}

// ---------------------------------------------------------------------------
// Plan / ejecución
// ---------------------------------------------------------------------------

async function main() {
  WRANGLER_CMD = detectarWrangler();
  console.log(`Usando: ${WRANGLER_CMD}`);

  const toml = leerToml();
  const dbName = valorEnBloque(toml, 'd1_databases', 'database_name');
  let dbId = valorEnBloque(toml, 'd1_databases', 'database_id');
  const kvRoutingId = valorEnBloque(toml, 'kv_namespaces', 'id', 0);
  const kvUsersId = valorEnBloque(toml, 'kv_namespaces', 'id', 1);

  if (!dbName) throw new Error('No se encontró [[d1_databases]] con database_name en wrangler.toml');

  console.log('\n=== Plan ===');
  console.log(`  base D1 (binding DB): ${dbName}`);
  console.log(`  database_id en TOML  : ${dbId ?? '(vacío)'}${toml.includes(PLACEHOLDER_DB) ? '  <-- PLACEHOLDER, hay que pegarlo' : ''}`);
  console.log(`  KV SCHOOL_ROUTING id : ${kvRoutingId ?? '(vacío)'}`);
  console.log(`  KV USERS id          : ${kvUsersId ?? '(vacío)'}`);
  console.log(`  esquema a aplicar    : ${FLAGS.skipSchema ? 'NO (--skip-schema)' : 'schema.sql + scripts/migrate-asistencia.sql'}`);

  if (FLAGS.dryRun) {
    console.log('\n--dry-run: no se toca nada.');
    return;
  }

  const ok = await confirmar('¿Continuar?');
  if (!ok) {
    console.log('Cancelado. No se tocó nada.');
    return;
  }

  // --- 1) Resolver / crear la base D1 ------------------------------------
  const bases = listarBases();
  let base = bases.find((b) => b.name === dbName);
  let tomlNuevo = toml;

  if (!base) {
    if (FLAGS.noCreate) {
      throw new Error(
        `La base "${dbName}" no existe en la cuenta y se pasó --no-create.\n` +
        '  Creala con: npx wrangler d1 create ' + dbName
      );
    }
    console.log(`\nLa base "${dbName}" no existe en la cuenta.`);
    const crear = await confirmar(`¿Crear la base D1 "${dbName}"?`);
    if (!crear) throw new Error('La base no existe y el usuario canceló la creación.');
    dbId = crearBase(dbName);
    console.log(`Base creada: ${dbName} -> ${dbId}`);
  } else {
    dbId = base.uuid;
    console.log(`\nBase existente: ${dbName} -> ${dbId}`);
  }

  if (dbId !== valorEnBloque(tomlNuevo, 'd1_databases', 'database_id')) {
    tomlNuevo = reemplazarEnBloque(tomlNuevo, 'd1_databases', 'database_id', dbId);
    escribir(join(ROOT, 'wrangler.toml'), tomlNuevo);
    console.log('✅ wrangler.toml actualizado con el database_id.');
  }

  // --- 2) Aplicar el esquema ---------------------------------------------
  if (!FLAGS.skipSchema) {
    console.log('\nAplicando schema.sql (idempotente)...');
    wrangler(`d1 execute ${dbName} --file=./schema.sql --remote --yes`);
    console.log('Aplicando scripts/migrate-asistencia.sql (idempotente)...');
    wrangler(`d1 execute ${dbName} --file=./scripts/migrate-asistencia.sql --remote --yes`);
    console.log('✅ Esquema aplicado.');
  }

  // --- 3) KV namespaces ---------------------------------------------------
  if (!FLAGS.noKv) {
    for (const [binding, indice, currentId] of [
      ['SCHOOL_ROUTING', 0, kvRoutingId],
      ['USERS', 1, kvUsersId],
    ]) {
      if (currentId) {
        console.log(`\nKV ${binding}: se conserva el id ${currentId} (revisalo si es de otra cuenta).`);
        continue;
      }
      console.log(`\nKV ${binding}: sin id en wrangler.toml.`);
      const crear = await confirmar(`¿Crear el KV namespace "${binding}"?`);
      if (!crear) {
        console.log(`   Se deja el binding ${binding} sin id: el deploy va a fallar hasta que lo completes.`);
        continue;
      }
      const id = crearNamespace(binding);
      tomlNuevo = reemplazarEnBloque(tomlNuevo, 'kv_namespaces', 'id', id, indice);
      escribir(join(ROOT, 'wrangler.toml'), tomlNuevo);
      console.log(`✅ KV ${binding} creado: ${id} (escrito en wrangler.toml)`);
    }
  }

  // --- 4) School key ------------------------------------------------------
  const schoolsPath = join(ROOT, 'schools.json');
  const slug = existsSync(schoolsPath)
    ? (JSON.parse(readFileSync(schoolsPath, 'utf8')).schools ?? [])[0]?.slug ?? 'nube'
    : 'nube';

  const savedPath = join(ROOT, 'school-keys.json');
  const saved = existsSync(savedPath) ? JSON.parse(readFileSync(savedPath, 'utf8')) : {};
  let key = saved[slug]?.schoolKey;
  if (!key) {
    key = schoolKey();
    console.log(`\nSchool key nueva para "${slug}": ${key}`);
  } else {
    console.log(`\nSchool key existente para "${slug}" (se conserva): ${key}`);
  }

  const kvIdFinal = valorEnBloque(leerToml(), 'kv_namespaces', 'id', 0);
  if (kvIdFinal) {
    wrangler(`kv key put --namespace-id=${kvIdFinal} "${key}" ${dbId} --remote`);
    console.log('✅ Registrada en el KV SCHOOL_ROUTING.');
  } else {
    console.log('⚠️  Sin id de KV SCHOOL_ROUTING: la school key NO se registró en el KV.');
  }

  saved[slug] = { name: slug, schoolKey: key, databaseId: dbId };
  escribir(savedPath, JSON.stringify(saved, null, 2));
  console.log('✅ school-keys.json actualizado (no commitear: está en .gitignore).');

  // --- 5) Deploy opcional -------------------------------------------------
  if (FLAGS.deploy) {
    console.log('\nDesplegando el Worker...');
    wrangler('deploy');
    console.log('✅ Worker desplegado.');
  }

  console.log('\n===================================================');
  console.log('Resumen');
  console.log('===================================================');
  console.log(`  base D1   : ${dbName} (${dbId})`);
  console.log(`  schoolKey : ${key}`);
  console.log('  Siguiente paso: npx wrangler deploy  (y revisar GOOGLE_CLIENT_ID / ADMIN_EMAILS)');
}

// Sólo se ejecuta si el archivo se invoca directamente (no al importarlo).
const invocadoDirecto = process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1];
if (invocadoDirecto) {
  main().catch((e) => {
    console.error(`\n❌ ${e.message}`);
    process.exit(1);
  });
}

// Exportados para poder testear los parsers del TOML.
export { bloqueTabla, valorEnBloque, reemplazarEnBloque };
