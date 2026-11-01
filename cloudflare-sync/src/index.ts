/**
 * LEGACY — NOT DEPLOYED SINCE 2026-11-01. The live worker is assembled from
 * the sync-kit's manifest-driven template
 * (`Core Station/Cloudflare D1/worker/template/src` →
 * `worker/instances/school-tracker/src`). This file is kept only as the
 * rollback implementation; changing it does not change production. Protocol,
 * engine and table-contract fixes belong in the kit (see AGENTS.md, "Where the
 * sync code lives"). See `../README.md`.
 *
 * School Tracker Pro — Cloudflare D1 Sync Worker
 *
 * API multi-usuario (un namespace `sk` por usuario dentro de una sola D1):
 *   GET  /hello            -> test de conexión
 *   POST /push             -> { since, deviceId, data, deletions }
 *   POST /pull             -> { since, deviceId }  =>  { rows, deleted }
 *   POST /ids              -> reserva de bloques de ids
 *   POST /auth             -> { idToken } (Google) => login/registro + schoolKey
 *   POST /admin/users       -> lista de usuarios (solo admin)
 *   POST /admin/suspend     -> revoca acceso de un usuario (datos quedan)
 *   POST /admin/delete-data -> purga TODOS los datos de un usuario
 *   POST /admin/delete-account -> permanently deletes a user's data and credentials
 *
 * Ruteo: header `X-School-Key` -> KV SCHOOL_ROUTING -> database_id.
 * Aislamiento: TODA fila lleva columna `sk` = hash corto del school key;
 * push/pull/deletes/tombstones se filtran por ese namespace.
 */

export interface Env {
  CF_ACCOUNT_ID: string;
  CF_API_TOKEN: string;
  SCHOOL_ROUTING: KVNamespace;
  USERS: KVNamespace;
  /** Releases del auto-actualizador (manifiesto + binarios). */
  RELEASES: KVNamespace;
  DB: D1Database;
  SYNC_HUB: DurableObjectNamespace;
  GOOGLE_CLIENT_ID: string;
  ADMIN_EMAILS: string; // lista separada por comas
  ALLOWED_EMAILS: string; // cuentas Google autorizadas a INICIAR SESION
  RESEND_API_KEY?: string;
}

/**
 * Hub de WebSockets por colegio (una instancia por school key).
 */
export class SyncHub {
  private state: DurableObjectState;

  constructor(state: DurableObjectState, _env: Env) {
    this.state = state;
    try {
      this.state.setWebSocketAutoResponse(new WebSocketRequestResponsePair('ping', 'pong'));
    } catch {}
  }

  async fetch(req: Request): Promise<Response> {
    const url = new URL(req.url);

    if (url.pathname === '/connect') {
      const pair = new WebSocketPair();
      this.state.acceptWebSocket(pair[1]);
      return new Response(null, { status: 101, webSocket: pair[0] });
    }

    if (url.pathname === '/broadcast') {
      const body: any = await req.json().catch(() => ({}));
      const msg = JSON.stringify({ type: 'changes', from: body.from || '', ts: Date.now() });
      let notified = 0;
      for (const ws of this.state.getWebSockets()) {
        try { ws.send(msg); notified++; } catch { /* socket ya muerto */ }
      }
      return json({ ok: true, notified });
    }

    if (url.pathname === '/stats') {
      return json({ ok: true, clients: this.state.getWebSockets().length });
    }

    return json({ error: 'Ruta no encontrada' }, 404);
  }
}

const TABLES: Record<string, { pk: string[]; cols: string[] }> = {
  ano_lectivo: {
    pk: ['id'],
    cols: ['id', 'nombre', 'activo', 'cualitativo', 'updated_at'],
  },
  corte_evaluativo: {
    pk: ['id'],
    cols: ['id', 'nombre', 'activo', 'cualitativo', 'updated_at'],
  },
  colegio: {
    pk: ['id'],
    cols: ['id', 'nombre', 'activo', 'cualitativo', 'orden', 'tipo', 'updated_at'],
  },
  asignatura: {
    pk: ['id'],
    cols: ['id', 'nombre', 'cualitativo', 'updated_at'],
  },
  grado: {
    pk: ['id'],
    cols: ['id', 'nombre', 'cualitativo', 'updated_at'],
  },
  seccion: {
    pk: ['id'],
    cols: ['id', 'nombre', 'cualitativo', 'updated_at'],
  },
  grado_asignatura: {
    pk: ['grado_id', 'asignatura_id'],
    cols: ['grado_id', 'asignatura_id', 'updated_at'],
  },
  colegio_asignatura: {
    pk: ['colegio_id', 'asignatura_id'],
    cols: ['colegio_id', 'asignatura_id', 'updated_at'],
  },
  colegio_grado: {
    pk: ['colegio_id', 'grado_id'],
    cols: ['colegio_id', 'grado_id', 'activo', 'cualitativo', 'updated_at'],
  },
  indicador: {
    pk: ['id'],
    cols: ['id', 'grado_id', 'asignatura_id', 'corte_evaluativo_id', 'ano_lectivo_id', 'orden', 'descripcion', 'activo', 'instrumento', 'unidad_numero', 'updated_at'],
  },
  criterio: {
    pk: ['id'],
    cols: ['id', 'indicador_id', 'orden', 'descripcion', 'puntaje_maximo', 'updated_at'],
  },
  // Bandera de "suma al total" por colegio y seccion (excepcion al global).
  indicador_colegio_seccion_activo: {
    pk: ['colegio_id', 'seccion_id', 'indicador_id'],
    cols: ['colegio_id', 'seccion_id', 'indicador_id', 'activo', 'updated_at'],
  },
  estudiante: {
    pk: ['id'],
    cols: ['id', 'nombre', 'codigo', 'sexo', 'ano_lectivo_id', 'grado_id', 'seccion_id', 'colegio_id', 'foto', 'updated_at'],
  },
  // Baja lógica. La PK es `estudiante_id` (y no el `id` autoincrement local)
  // porque el retiro es UNO por estudiante: si se usara `id`, cada equipo
  // tendría su propio id y un retiro no ocultaría al estudiante en el otro.
  // El `estudiante_id` que se guarda es el canónico de la nube: el push lo
  // re-escribe a partir del `estudiante_codigo` (ver `CANONIZA_ESTUDIANTE`).
  estudiante_retirado: {
    pk: ['estudiante_id'],
    cols: ['estudiante_id', 'fecha_retiro', 'motivo', 'updated_at'],
  },
  configuracion_calificacion: {
    pk: ['id'],
    cols: ['id', 'nombre', 'color', 'minimo', 'updated_at'],
  },
  multiplicador_calificacion: {
    pk: ['id'],
    cols: ['id', 'multiplicador', 'updated_at'],
  },
  colegio_dias_asistencia: {
    pk: ['colegio_id'],
    cols: ['colegio_id', 'lunes', 'martes', 'miercoles', 'jueves', 'viernes', 'sabado', 'domingo', 'updated_at'],
  },
  dia_sin_clases: {
    pk: ['id'],
    cols: ['id', 'colegio_id', 'grado_id', 'seccion_id', 'fecha', 'descripcion', 'updated_at'],
  },
  instrumento_plantilla: {
    pk: ['id'],
    cols: ['id', 'nombre', 'tipo', 'definicion', 'updated_at'],
  },
  asistencia: {
    // Clave de negocio: (estudiante_id, fecha), pero el `estudiante_id` que se
    // guarda es el id CANÓNICO de la nube: el push lo re-escribe a partir del
    // `estudiante_codigo` que manda el cliente (ver `buildUpsert`). Los ids
    // locales divergen entre dispositivos y una asistencia escrita con el id de
    // un equipo apuntaba a otro alumno (o a ninguno) en los demás.
    pk: ['estudiante_id', 'fecha'],
    cols: ['id', 'estudiante_id', 'fecha', 'estado', 'observacion', 'updated_at'],
  },
  nota: {
    pk: ['estudiante_id', 'criterio_id', 'corte_evaluativo_id', 'asignatura_id'],
    cols: ['estudiante_id', 'criterio_id', 'valor', 'corte_evaluativo_id', 'asignatura_id', 'updated_at'],
  },
  app_settings: {
    pk: ['key'],
    cols: ['key', 'value', 'updated_at'],
  },
};

// Tablas cuya fila lleva además el `codigo` del alumno (campo de protocolo: lo
// calcula el SELECT del pull y lo manda el cliente en el push; NUNCA se guarda).
//
// Es la alias SQL de cada tabla en el `LEFT JOIN estudiante` del pull. El
// `estudiante_id` local diverge entre dispositivos, así que:
// - `asistencia` y `estudiante_retirado` se re-escriben al id canónico de la
//   nube en el push (`CANONIZA_ESTUDIANTE`);
// - `nota` no se re-escribe (su clave son 4 ids): el `codigo` le alcanza al
//   destino para descartar la nota que sería de otra alumna.
const CODIGO_JOIN: Record<string, string> = {
  asistencia: 'a',
  estudiante_retirado: 'r',
  nota: 'n',
};

// Tablas cuya FK al alumno se canoniza con el `codigo` al insertar.
const CANONIZA_ESTUDIANTE = new Set(['asistencia', 'estudiante_retirado']);

const VALID_TABLES = new Set(Object.keys(TABLES));

// Columnas con las que se identifica un BORRADO cuando no son el pk del upsert.
// La plantilla se reconcilia por `nombre` (los ids autoincrement divergen entre
// dispositivos), así que su tombstone también viaja por `nombre`; borrar por el
// id del emisor eliminaría otra plantilla en el equipo destino.
const DELETE_KEY: Record<string, string[]> = {
  instrumento_plantilla: ['nombre'],
  // El estudiante se borra por su `codigo` (clave de negocio), no por su id:
  // los ids locales divergen entre dispositivos, asi que borrar por id no
  // eliminaba la fila remota (tenia el id del otro equipo) y el alumno
  // reaparecia en los demas. El cliente manda el tombstone con el codigo.
  estudiante: ['codigo'],
};

// Tablas catálogo/entidades cuya clave de negocio NO es el id autoincrement,
// sino una columna única (nombre/codigo). Se reconcilian por esa clave en el
// sync para no chocar con UNIQUE(nombre/codigo) cuando los ids locales
// divergen de los remotos tras reseeds/restores.
const BUSINESS_KEY: Record<string, string> = {
  ano_lectivo: 'nombre',
  corte_evaluativo: 'nombre',
  colegio: 'nombre',
  asignatura: 'nombre',
  grado: 'nombre',
  seccion: 'nombre',
  estudiante: 'codigo',
  // La plantilla se identifica por `nombre` (los ids autoincrement divergen entre
  // dispositivos). Requiere el índice único `idx_instrumento_plantilla_nombre`.
  instrumento_plantilla: 'nombre',
  // Clave de negocio de criterio: el id autoincrement diverge entre devices
  // tras import/restore; upsert por (indicador_id, orden) evita duplicados.
  criterio: 'indicador_id, orden',
};

// ── Hash corto del school key → namespace de filas (`sk`) ──
async function skOf(schoolKey: string): Promise<string> {
  const buf = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(schoolKey));
  return Array.from(new Uint8Array(buf)).slice(0, 8).map(b => b.toString(16).padStart(2, '0')).join('');
}

// ── Auto-migración ligera ──
let schemaReady = false;
async function ensureSchema(env: Env): Promise<void> {
  if (schemaReady) return;
  // NOTA: sin UNIQUE globales en nombre/codigo — con múltiples usuarios en una
  // sola D1 cada usuario necesita sus propias claves de negocio. Las tablas ya
  // existentes con UNIQUE se reconstruyen una vez vía deUniqueTables().
  const schemaStmts = [
    `CREATE TABLE IF NOT EXISTS ano_lectivo (id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, activo INTEGER DEFAULT 0, cualitativo INTEGER DEFAULT 0, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS corte_evaluativo (id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, activo INTEGER DEFAULT 0, cualitativo INTEGER DEFAULT 0, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS colegio (id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, activo INTEGER DEFAULT 0, cualitativo INTEGER DEFAULT 0, orden INTEGER, tipo TEXT DEFAULT 'Primaria', updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS asignatura (id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, cualitativo INTEGER DEFAULT 0, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS grado (id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, cualitativo INTEGER DEFAULT 0, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS seccion (id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, cualitativo INTEGER DEFAULT 0, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS grado_asignatura (grado_id INTEGER NOT NULL, asignatura_id INTEGER NOT NULL, updated_at TEXT, PRIMARY KEY (grado_id, asignatura_id))`,
    `CREATE TABLE IF NOT EXISTS colegio_asignatura (colegio_id INTEGER NOT NULL, asignatura_id INTEGER NOT NULL, updated_at TEXT, PRIMARY KEY (colegio_id, asignatura_id))`,
    `CREATE TABLE IF NOT EXISTS colegio_grado (colegio_id INTEGER NOT NULL, grado_id INTEGER NOT NULL, activo INTEGER DEFAULT 1, cualitativo INTEGER DEFAULT 0, updated_at TEXT, PRIMARY KEY (colegio_id, grado_id))`,
    `CREATE TABLE IF NOT EXISTS indicador (id INTEGER PRIMARY KEY AUTOINCREMENT, grado_id INTEGER, asignatura_id INTEGER, corte_evaluativo_id INTEGER, ano_lectivo_id INTEGER DEFAULT 0, orden INTEGER, descripcion TEXT DEFAULT '', activo INTEGER DEFAULT 1, instrumento TEXT, unidad_numero INTEGER, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS criterio (id INTEGER PRIMARY KEY AUTOINCREMENT, indicador_id INTEGER NOT NULL, orden INTEGER NOT NULL, descripcion TEXT DEFAULT '', puntaje_maximo INTEGER NOT NULL, updated_at TEXT, UNIQUE(indicador_id, orden))`,
    `CREATE TABLE IF NOT EXISTS estudiante (id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, codigo TEXT, sexo TEXT, ano_lectivo_id INTEGER, grado_id INTEGER, seccion_id INTEGER, colegio_id INTEGER, foto TEXT, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS estudiante_retirado (estudiante_id INTEGER PRIMARY KEY, fecha_retiro TEXT, motivo TEXT, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS configuracion_calificacion (id TEXT PRIMARY KEY, nombre TEXT, color TEXT, minimo INTEGER, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS multiplicador_calificacion (id TEXT PRIMARY KEY, multiplicador REAL, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS colegio_dias_asistencia (colegio_id INTEGER PRIMARY KEY, lunes INTEGER DEFAULT 1, martes INTEGER DEFAULT 1, miercoles INTEGER DEFAULT 1, jueves INTEGER DEFAULT 1, viernes INTEGER DEFAULT 1, sabado INTEGER DEFAULT 1, domingo INTEGER DEFAULT 1, updated_at TEXT)`,
    `CREATE TABLE IF NOT EXISTS asistencia (estudiante_id INTEGER NOT NULL, fecha TEXT NOT NULL, estado TEXT, observacion TEXT, id INTEGER, updated_at TEXT, PRIMARY KEY (estudiante_id, fecha))`,
    `CREATE TABLE IF NOT EXISTS nota (estudiante_id INTEGER NOT NULL, criterio_id INTEGER NOT NULL, corte_evaluativo_id INTEGER NOT NULL, asignatura_id INTEGER NOT NULL, valor REAL, updated_at TEXT, PRIMARY KEY (estudiante_id, criterio_id, corte_evaluativo_id, asignatura_id))`,
    `CREATE TABLE IF NOT EXISTS indicador_colegio_seccion_activo (colegio_id INTEGER NOT NULL, seccion_id INTEGER NOT NULL, indicador_id INTEGER NOT NULL, activo INTEGER NOT NULL DEFAULT 0, updated_at TEXT, PRIMARY KEY (colegio_id, seccion_id, indicador_id))`,
    `CREATE TABLE IF NOT EXISTS sync_tombstone (
      tabla TEXT NOT NULL,
      pk TEXT NOT NULL,
      updated_at TEXT NOT NULL,
      device_id TEXT,
      sk TEXT DEFAULT '',
      PRIMARY KEY (tabla, pk, sk)
    )`,
    `CREATE TABLE IF NOT EXISTS sync_metadata (key TEXT PRIMARY KEY, value INTEGER NOT NULL DEFAULT 0)`,
    `CREATE TABLE IF NOT EXISTS dia_sin_clases (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      colegio_id INTEGER NOT NULL,
      grado_id INTEGER,
      seccion_id INTEGER,
      fecha TEXT NOT NULL,
      descripcion TEXT NOT NULL DEFAULT '',
      updated_at TEXT,
      device_id TEXT
    )`,
    "ALTER TABLE dia_sin_clases ADD COLUMN device_id TEXT",
    "CREATE UNIQUE INDEX IF NOT EXISTS idx_dia_sin_clases_unica ON dia_sin_clases(colegio_id, IFNULL(grado_id, 0), IFNULL(seccion_id, 0), fecha)",
    `CREATE TABLE IF NOT EXISTS instrumento_plantilla (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      nombre TEXT,
      tipo TEXT DEFAULT 'escala',
      definicion TEXT NOT NULL DEFAULT '{}',
      updated_at TEXT,
      device_id TEXT
    )`,
    `CREATE TABLE IF NOT EXISTS app_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '{}', updated_at TEXT, device_id TEXT)`,
  ];
  const stmts = [...schemaStmts];

  // Migration markers persist across Worker isolates; the in-memory
  // `schemaReady` flag does not. Create this before checking any one-time
  // migration marker.
  await env.DB.prepare(
    "CREATE TABLE IF NOT EXISTS sync_metadata (key TEXT PRIMARY KEY, value INTEGER NOT NULL DEFAULT 0)",
  ).run();

  // Reshape de dia_sin_clases antiguo sin grado_id
  try {
    const dscCols = await queryRows(env.DB, "SELECT name FROM pragma_table_info('dia_sin_clases')");
    if (dscCols.length > 0 && !dscCols.some((c: any) => c.name === 'grado_id')) {
      await env.DB.prepare("DROP TABLE dia_sin_clases").run();
      stmts.push(schemaStmts[schemaStmts.length - 2]); // recrear dia_sin_clases
    }
  } catch { /* tabla no existe aún */ }

  // Migración de sync_tombstone antigua (PK sin sk): copiar preservando filas
  try {
    const tsCols = await queryRows(env.DB, "SELECT name FROM pragma_table_info('sync_tombstone')");
    if (tsCols.length > 0 && !tsCols.some((c: any) => c.name === 'sk')) {
      await env.DB.prepare("ALTER TABLE sync_tombstone RENAME TO sync_tombstone_old").run();
      await env.DB.exec(`CREATE TABLE sync_tombstone (
        tabla TEXT NOT NULL, pk TEXT NOT NULL, updated_at TEXT NOT NULL,
        device_id TEXT, sk TEXT DEFAULT '',
        PRIMARY KEY (tabla, pk, sk))`);
      await env.DB.exec(`INSERT OR IGNORE INTO sync_tombstone (tabla, pk, updated_at, device_id, sk)
        SELECT tabla, pk, updated_at, device_id, '' FROM sync_tombstone_old`);
      await env.DB.prepare("DROP TABLE sync_tombstone_old").run();
    }
  } catch { /* best effort */ }

  // Migration: preserve the official curriculum unit when applying D1 pulls.
  try {
    const indicadorCols3 = await queryRows(env.DB, "SELECT name FROM pragma_table_info('indicador')");
    if (indicadorCols3.length > 0 && !indicadorCols3.some((c: any) => c.name === 'unidad_numero')) {
      await env.DB.prepare("ALTER TABLE indicador ADD COLUMN unidad_numero INTEGER").run();
      console.log('[migration] indicador: added unidad_numero column');
    }
  } catch { /* best effort */ }

  // Migración: agregar columna 'tipo' a colegio si no existe
  try {
    const colegioCols = await queryRows(env.DB, "SELECT name FROM pragma_table_info('colegio')");
    if (colegioCols.length > 0 && !colegioCols.some((c: any) => c.name === 'tipo')) {
      await env.DB.prepare("ALTER TABLE colegio ADD COLUMN tipo TEXT DEFAULT 'Primaria'").run();
      console.log('[migración] colegio: columna tipo agregada');
    }
  } catch { /* best effort */ }

  // Migración: agregar columna 'ano_lectivo_id' a indicador si no existe
  try {
    const indicadorCols = await queryRows(env.DB, "SELECT name FROM pragma_table_info('indicador')");
    if (indicadorCols.length > 0 && !indicadorCols.some((c: any) => c.name === 'ano_lectivo_id')) {
      await env.DB.prepare("ALTER TABLE indicador ADD COLUMN ano_lectivo_id INTEGER DEFAULT 0").run();
      console.log('[migración] indicador: columna ano_lectivo_id agregada');
    }
  } catch { /* best effort */ }

  // Migración: agregar columna 'plantilla_id' a indicador si no existe
  // (elección de plantilla del constructor POR indicador; sync bilateral).
  try {
    const indicadorCols2 = await queryRows(env.DB, "SELECT name FROM pragma_table_info('indicador')");
    if (indicadorCols2.length > 0 && !indicadorCols2.some((c: any) => c.name === 'plantilla_id')) {
      await env.DB.prepare("ALTER TABLE indicador ADD COLUMN plantilla_id INTEGER").run();
      console.log('[migración] indicador: columna plantilla_id agregada');
    }
  } catch { /* best effort */ }

  for (const sql of stmts) {
    try { await env.DB.prepare(sql).run(); } catch { /* ya existe */ }
  }

  // One-time migration: this dedup joins each criterion against nota and can
  // read the full notes table. `schemaReady` is isolate-local, so gate the
  // expensive work with a durable marker and never treat a marker-read error
  // (for example a D1 quota error) as "migration not done".
  const criterioUniqueMigrado = await env.DB.prepare(
    "SELECT value FROM sync_metadata WHERE key = 'criterio_unique_v1'",
  ).first();
  if (!criterioUniqueMigrado) {
    const indexes = await queryRows(env.DB, "PRAGMA index_list('criterio')");
    let hasUniquePair = false;
    let deduplicated = false;
    for (const index of indexes) {
      if (Number(index.unique) !== 1) continue;
      const indexName = String(index.name).replace(/'/g, "''");
      const columns = await queryRows(env.DB, `PRAGMA index_info('${indexName}')`);
      if (columns.map((column: any) => column.name).join('|') === 'indicador_id|orden') {
        hasUniquePair = true;
        break;
      }
    }

    if (!hasUniquePair) {
      const hasDuplicates = await env.DB.prepare(
        "SELECT 1 FROM criterio GROUP BY indicador_id, orden HAVING COUNT(*) > 1 LIMIT 1",
      ).first();
      if (hasDuplicates) {
        await env.DB.prepare(`
          DELETE FROM criterio WHERE id NOT IN (
            SELECT id FROM (
              SELECT id, ROW_NUMBER() OVER (
                PARTITION BY indicador_id, orden
                ORDER BY (SELECT COUNT(*) FROM nota n WHERE n.criterio_id = criterio.id) DESC, id ASC
              ) AS rn
              FROM criterio
            ) WHERE rn = 1
          )
        `).run();
        deduplicated = true;
      }
    }
    await env.DB.prepare(
      "CREATE UNIQUE INDEX IF NOT EXISTS idx_criterio_indicador_orden ON criterio(indicador_id, orden)"
    ).run();
    await env.DB.prepare(
      "INSERT OR REPLACE INTO sync_metadata (key, value) VALUES ('criterio_unique_v1', 1)",
    ).run();
    console.log(`[migración] criterio: índice UNIQUE(indicador_id, orden) listo (dedup=${deduplicated})`);
  }

  // Reconstruir tablas con UNIQUE globales (una sola vez) ANTES de tocar columnas
  await deUniqueTables(env);

  // Columnas `sk` y `device_id` en todas las tablas sincronizadas + índices.
  // buildUpsert inserta SIEMPRE `device_id` y `sk`, así que TODAS las tablas
  // deben tenerlas (incluidas las de catálogo que el CREATE TABLE inicial no
  // declara, p. ej. colegio_grado).
  for (const table of VALID_TABLES) {
    try { await env.DB.prepare(`ALTER TABLE ${table} ADD COLUMN sk TEXT`).run(); } catch { /* ya existe */ }
    try { await env.DB.prepare(`ALTER TABLE ${table} ADD COLUMN device_id TEXT`).run(); } catch { /* ya existe */ }
    try { await env.DB.prepare(`CREATE INDEX IF NOT EXISTS idx_${table}_sk ON ${table}(sk, updated_at)`).run(); } catch { /* índice ya existe */ }
  }

  // `BUSINESS_KEY.instrumento_plantilla = 'nombre'` exige un índice único para el
  // `ON CONFLICT(nombre)`. Tolerante: si hubiera nombres repetidos, no se rompe el
  // arranque (el upsert de plantillas caería al conflicto por id).
  try {
    await env.DB.prepare(
      "CREATE UNIQUE INDEX IF NOT EXISTS idx_instrumento_plantilla_nombre ON instrumento_plantilla(nombre)",
    ).run();
  } catch { /* nombres duplicados */ }

  schemaReady = true;
}

// Máximo de sentencias por llamada a env.DB.batch() (el límite real es 100).
const BATCH_STMT = 90;

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
}

// ── CORS: el frontend llama a /auth y /admin/* con fetch del WebView
// (el sync D1 va por Rust/reqwest y no necesita esto) ──
const CORS_HEADERS: Record<string, string> = {
  'Access-Control-Allow-Origin': '*',
  'Access-Control-Allow-Methods': 'GET, POST, OPTIONS',
  'Access-Control-Allow-Headers': 'Content-Type, X-School-Key, X-Device-Id, X-Auth-Token',
  'Access-Control-Max-Age': '86400',
};

function jsonCors(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json', ...CORS_HEADERS } });
}

function nowSqlite(): string {
  return new Date().toISOString().slice(0, 19).replace('T', ' ');
}

/** Ejecuta una consulta simple en el binding D1 y devuelve las filas. */
async function queryRows(db: D1Database, sql: string, params: unknown[] = []): Promise<any[]> {
  const r = await db.prepare(sql).bind(...params).all();
  if (!r.success) throw new Error(`D1 error: ${r.error || 'desconocido'}`);
  return r.results as any[];
}

/** Convierte `{ sql, params }[]` en un batch. Devuelve resultados + cambios reales por sentencia. */
async function batchExec(db: D1Database, statements: { sql: string; params: any[] }[]): Promise<{ results: any[]; changes: number; rowsRead: number }[]> {
  if (statements.length === 0) return [];
  const stmts = statements.map((s) => db.prepare(s.sql).bind(...s.params));
  try {
    const res = await db.batch(stmts);
    for (const r of res) {
      if (!r.success) throw new Error(`D1 batch error: ${r.error || 'desconocido'}`);
    }
    return res.map((r) => ({
      results: r.results as any[],
      changes: r.meta?.changes ?? 0,
      rowsRead: r.meta?.rows_read ?? 0,
    }));
  } catch (e: any) {
    throw new Error(`D1 batch error: ${e?.message || String(e)}`);
  }
}

async function routeToDb(env: Env, req: Request): Promise<string> {
  const schoolKey = req.headers.get('X-School-Key');
  if (!schoolKey) throw new Error('Falta X-School-Key');
  const dbId = await env.SCHOOL_ROUTING.get(schoolKey);
  if (!dbId) throw new Error('School key desconocida o suspendida');
  return dbId;
}

/** SELECT del `/pull`: las columnas guardadas (+ el `codigo` del alumno). */
function pullSelect(table: string): string {
  const alias = CODIGO_JOIN[table];
  if (!alias) {
    return `SELECT * FROM ${table} WHERE sk = ?1 AND updated_at > ?2 AND IFNULL(device_id, '') != ?3`;
  }
  return `SELECT ${alias}.*, e.codigo AS estudiante_codigo FROM ${table} ${alias}
LEFT JOIN estudiante e ON e.sk = ${alias}.sk AND e.id = ${alias}.estudiante_id
WHERE ${alias}.sk = ?1 AND ${alias}.updated_at > ?2 AND IFNULL(${alias}.device_id, '') != ?3`;
}

/** Upsert LWW con namespace de usuario (`sk`). El updated_at lo sella el SERVIDOR. */
function buildUpsert(table: string, rows: any[], deviceId: string, serverNow: string, sk: string): { sql: string; params: any[] } {
  const def = TABLES[table];
  const upsertCols = [...def.cols, 'device_id', 'sk'];
  const pkTarget = def.pk.join(', ');
  // Catálogo/entidades: reconciliar por la clave de negocio (nombre/codigo) en
  // lugar del id autoincrement, para no chocar con UNIQUE(nombre/codigo) cuando
  // los ids locales divergen de los remotos tras reseeds/restores.
  const bk = BUSINESS_KEY[table];
  const conflictTarget = bk || pkTarget;
  const setCols = bk ? upsertCols.filter((c) => c !== 'id') : upsertCols;
  // La plantilla se identifica por su clave de negocio: el INSERT NO incluye el
  // `id` (lo asigna el servidor). Sus ids locales divergen entre dispositivos y un
  // id repetido chocaría con la PK de OTRA plantilla (ON CONFLICT(nombre) no
  // cubriría ese conflicto de PK y el push fallaría o duplicaría). Para el resto de
  // las tablas se mantiene el comportamiento previo (el id viaja en el INSERT) para
  // no alterar su reconciliación.
  const insertCols = (table === 'instrumento_plantilla') ? upsertCols.filter((c) => c !== 'id') : upsertCols;
  const colList = insertCols.join(', ');

  const valueTuples: string[] = [];
  const params: any[] = [];
  let n = 0;
  for (const row of rows) {
    const cells: string[] = [];
    for (const c of insertCols) {
      if (CANONIZA_ESTUDIANTE.has(table) && c === 'estudiante_id') {
        // La FK canónica: el `estudiante_id` que manda el cliente es un id LOCAL
        // (diverge entre dispositivos), así que se re-escribe al id del alumno
        // de ESTE namespace identificado por su `codigo`. Si el código no está
        // (cliente antiguo o alumno aún no sincronizado) se conserva el id que
        // llegó, que es el comportamiento previo.
        cells.push(
          `COALESCE((SELECT e.id FROM estudiante e WHERE e.sk = ?${n + 1} AND e.codigo = ?${n + 2}), ?${n + 3})`,
        );
        let id: any = row.estudiante_id ?? null;
        if (typeof id === 'boolean') id = id ? 1 : 0;
        params.push(sk, row.estudiante_codigo ?? null, id);
        n += 3;
        continue;
      }
      if (c === 'device_id') {
        cells.push(`?${n + 1}`);
        params.push(deviceId);
        n += 1;
        continue;
      }
      if (c === 'updated_at') {
        cells.push(`?${n + 1}`);
        params.push(serverNow);
        n += 1;
        continue;
      }
      if (c === 'sk') {
        cells.push(`?${n + 1}`);
        params.push(sk);
        n += 1;
        continue;
      }
      let v: any = row[c] ?? null;
      if (typeof v === 'boolean') v = v ? 1 : 0;
      cells.push(`?${n + 1}`);
      params.push(v);
      n += 1;
    }
    valueTuples.push(`(${cells.join(', ')})`);
  }

  const setClause = setCols.map((c) => `${c} = excluded.${c}`).join(', ');
  const changedCols = setCols.filter((c) => c !== 'updated_at' && c !== 'device_id' && c !== 'sk');
  const changedClause = changedCols.length
    ? changedCols.map((c) => `${table}.${c} IS NOT excluded.${c}`).join(' OR ')
    : '0';
  return {
    sql: `INSERT INTO ${table} (${colList}) VALUES ${valueTuples.join(', ')}
ON CONFLICT(${conflictTarget}) DO UPDATE SET ${setClause}
WHERE ${changedClause}`,
    params,
  };
}

// ═══════════════════ Verificación Google ID Token ═══════════════════

interface GoogleClaims {
  sub: string; email: string; email_verified?: boolean;
  name?: string; picture?: string; aud: string; iss: string; exp: number;
}

function b64urlToBytes(s: string): Uint8Array {
  s = s.replace(/-/g, '+').replace(/_/g, '/');
  while (s.length % 4) s += '=';
  const bin = atob(s);
  return Uint8Array.from(bin, c => c.charCodeAt(0));
}

async function verifyGoogleIdToken(env: Env, idToken: string): Promise<GoogleClaims> {
  const parts = idToken.split('.');
  if (parts.length !== 3) throw new Error('ID token malformado');
  const header = JSON.parse(new TextDecoder().decode(b64urlToBytes(parts[0])));
  if (header.alg !== 'RS256') throw new Error('Algoritmo no soportado');
  const kid: string = header.kid;

  // JWKS de Google (con caché simple por isolate)
  let jwks: any = (globalThis as any).__googleJwks;
  if (!jwks) {
    const res = await fetch('https://www.googleapis.com/oauth2/v3/certs');
    if (!res.ok) throw new Error('No se pudo obtener JWKS de Google');
    jwks = await res.json();
    (globalThis as any).__googleJwks = jwks;
  }
  const jwk = jwks.keys.find((k: any) => k.kid === kid);
  if (!jwk) throw new Error('kid desconocido');

  const key = await crypto.subtle.importKey(
    'jwk', jwk,
    { name: 'RSASSA-PKCS1-v1_5', hash: 'SHA-256' },
    false, ['verify'],
  );
  const signedPart = new TextEncoder().encode(`${parts[0]}.${parts[1]}`);
  const sig = b64urlToBytes(parts[2]);
  const valid = await crypto.subtle.verify('RSASSA-PKCS1-v1_5', key, sig, signedPart);
  if (!valid) throw new Error('Firma del ID token inválida');

  const claims: GoogleClaims = JSON.parse(new TextDecoder().decode(b64urlToBytes(parts[1])));
  const now = Math.floor(Date.now() / 1000);
  if (claims.exp < now - 60) throw new Error('ID token expirado');
  if (!['accounts.google.com', 'https://accounts.google.com'].includes(claims.iss)) throw new Error('Issuer inválido');
  if (claims.aud !== env.GOOGLE_CLIENT_ID) throw new Error('Audience inválido');
  if (!claims.email || claims.email_verified === false) throw new Error('Email no verificado');
  return claims;
}

function isAdminEmail(env: Env, email: string): boolean {
  return (env.ADMIN_EMAILS || '').split(',').map(e => e.trim().toLowerCase()).includes(email.toLowerCase());
}

/** Cuentas Google autorizadas a iniciar sesión.
 *  - Si ALLOWED_EMAILS está vacío => se permite CUALQUIER cuenta Google
 *    (cada una recibe su propio schoolKey/namespace; sólo ADMIN_EMAILS es admin).
 *  - Si ALLOWED_EMAILS tiene emails => sólo esos pueden iniciar sesión. */
function isAllowedEmail(env: Env, email: string): boolean {
  const list = (env.ALLOWED_EMAILS || '').split(',').map(e => e.trim().toLowerCase()).filter(Boolean);
  if (list.length === 0) return true;
  return list.includes(email.toLowerCase());
}

/**
 * Reconstruye las tablas con restricciones UNIQUE globales (nombre/codigo)
 * SIN esa constraint: con múltiples usuarios en una sola D1, cada usuario
 * necesita poder tener "2026" o el mismo código de estudiante.
 * Se ejecuta UNA sola vez (flag en sync_metadata).
 */
const DEUNIQUE_TABLES: Record<string, string> = {
  ano_lectivo: `(id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, activo INTEGER DEFAULT 0, cualitativo INTEGER DEFAULT 0, updated_at TEXT, device_id TEXT, sk TEXT)`,
  corte_evaluativo: `(id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, activo INTEGER DEFAULT 0, cualitativo INTEGER DEFAULT 0, updated_at TEXT, device_id TEXT, sk TEXT)`,
  colegio: `(id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, activo INTEGER DEFAULT 0, cualitativo INTEGER DEFAULT 0, orden INTEGER, tipo TEXT DEFAULT 'Primaria', updated_at TEXT, device_id TEXT, sk TEXT)`,
  asignatura: `(id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, cualitativo INTEGER DEFAULT 0, updated_at TEXT, device_id TEXT, sk TEXT)`,
  grado: `(id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, cualitativo INTEGER DEFAULT 0, updated_at TEXT, device_id TEXT, sk TEXT)`,
  seccion: `(id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, cualitativo INTEGER DEFAULT 0, updated_at TEXT, device_id TEXT, sk TEXT)`,
  estudiante: `(id INTEGER PRIMARY KEY AUTOINCREMENT, nombre TEXT, codigo TEXT, sexo TEXT, ano_lectivo_id INTEGER, grado_id INTEGER, seccion_id INTEGER, colegio_id INTEGER, foto TEXT, updated_at TEXT, device_id TEXT, sk TEXT)`,
  estudiante_retirado: `(estudiante_id INTEGER PRIMARY KEY, fecha_retiro TEXT, motivo TEXT, updated_at TEXT, device_id TEXT, sk TEXT)`,
};

async function deUniqueTables(env: Env): Promise<void> {
  const done = await env.DB.prepare(`SELECT value FROM sync_metadata WHERE key = 'deunique_v2'`).first();
  if (done) return;
  for (const [table, def] of Object.entries(DEUNIQUE_TABLES)) {
    let renamed = false;
    try {
      const info = await queryRows(env.DB, `SELECT sql FROM sqlite_master WHERE type='table' AND name='${table}'`);
      if (!info.length || !String(info[0].sql || '').toUpperCase().includes('UNIQUE')) continue;
      // Copiar explícitamente las columnas existentes + defaults para las nuevas
      // (device_id, sk) que aún NO existen en la tabla vieja. El SELECT * previo
      // fallaba por diferencia de nº de columnas y dejaba la UNIQUE sin quitar.
      const oldCols = await queryRows(env.DB, `SELECT name FROM pragma_table_info('${table}')`);
      const colList = oldCols.map((c: any) => c.name).join(', ');
      await env.DB.prepare(`ALTER TABLE ${table} RENAME TO ${table}_old_dq`).run();
      renamed = true;
      await env.DB.exec(`CREATE TABLE ${table} ${def}`);
      await env.DB.exec(`INSERT INTO ${table} (${colList}, device_id, sk) SELECT ${colList}, '', '' FROM ${table}_old_dq`);
      await env.DB.prepare(`DROP TABLE ${table}_old_dq`).run();
      console.log(`[migración] ${table}: UNIQUE global eliminado`);
    } catch (e: any) {
      console.error(`[migración] ${table}: ${e?.message}`);
      // Si quedó renombrada a medias, revertir para no perder datos
      if (renamed) { try { await env.DB.prepare(`ALTER TABLE ${table}_old_dq RENAME TO ${table}`).run(); } catch {} }
    }
  }
  try { await env.DB.prepare(`INSERT OR REPLACE INTO sync_metadata (key, value) VALUES ('deunique_v2', 1)`).run(); } catch {}
}

function randomSchoolKey(): string {
  const bytes = new Uint8Array(18);
  crypto.getRandomValues(bytes);
  return Array.from(bytes).map(b => b.toString(16).padStart(2, '0')).join('');
}

// ── Códigos de recuperación ──
//
// La `schoolKey` es la credencial, pero si se pierde no hay forma de volver a
// entrar sin Google. Estos códigos son el respaldo: se entregan UNA vez al
// crear la nube y en KV solo queda su SHA-256 (nunca el código en claro).
//
// - Seis códigos por emisión, formato `ST-XXXX-XXXX-XXXX`.
// - De un solo uso: al recuperar se borra ese hash.
// - El alfabeto excluye 0/O y 1/I para poder dictarlos por teléfono.
const RECOVERY_ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789';

function nuevoCodigoRecuperacion(): string {
  const bytes = new Uint8Array(12);
  crypto.getRandomValues(bytes);
  const raw = Array.from(bytes).map(b => RECOVERY_ALPHABET[b % RECOVERY_ALPHABET.length]).join('');
  return `ST-${raw.slice(0, 4)}-${raw.slice(4, 8)}-${raw.slice(8, 12)}`;
}

/** Compara sin importar mayúsculas ni guiones/espacios (el usuario dicta el código). */
function normalizarCodigo(codigo: string): string {
  return (codigo || '').toUpperCase().replace(/[^A-Z0-9]/g, '');
}

async function hashCodigo(codigo: string): Promise<string> {
  const buf = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(normalizarCodigo(codigo)));
  return Array.from(new Uint8Array(buf)).map(b => b.toString(16).padStart(2, '0')).join('');
}

/** Emite una tanda nueva y borra la anterior (regenerar invalida los viejos). */
async function emitirCodigos(env: Env, schoolKey: string, cantidad = 6): Promise<string[]> {
  const prev = await env.USERS.get(`recoverymeta:${schoolKey}`);
  if (prev) {
    try {
      const hashes: string[] = JSON.parse(prev).hashes || [];
      for (const h of hashes) await env.USERS.delete(`recovery:${h}`);
    } catch { /* meta corrupta: se ignora */ }
  }
  const codigos: string[] = [];
  const hashes: string[] = [];
  for (let i = 0; i < cantidad; i++) {
    const codigo = nuevoCodigoRecuperacion();
    const hash = await hashCodigo(codigo);
    codigos.push(codigo);
    hashes.push(hash);
    await env.USERS.put(`recovery:${hash}`, schoolKey);
  }
  await env.USERS.put(`recoverymeta:${schoolKey}`, JSON.stringify({ hashes, creado: nowSqlite() }));
  return codigos;
}

interface UserRecord {
  sub: string; email: string; nombre: string; foto: string;
  schoolKey: string; rol: 'admin' | 'user';
  creado: string; suspendido?: boolean;
}
interface UserPasswordCred {
  email: string;
  hash: string;
  salt: string;
  schoolKey: string;
  creado: string;
}

async function sendResendOtpEmail(apiKey: string, toEmail: string, otp: string): Promise<void> {
  const html = [
    '<div style="font-family:-apple-system,sans-serif;max-width:480px;margin:0 auto;padding:24px;border:1px solid #e5e5e5;border-radius:12px;background:#fff">',
    '<h2 style="color:#111827;margin-top:0;font-size:20px">Recuperaci\u00f3n de cuenta - School Tracker</h2>',
    '<p style="color:#4b5563;font-size:14px;line-height:1.5">Has solicitado un c\u00f3digo para restablecer tu contrase\u00f1a.</p>',
    '<div style="margin:24px 0;padding:16px;background:#f3f4f6;border-radius:8px;text-align:center">',
    '<span style="font-size:32px;font-weight:700;letter-spacing:6px;color:#0a84ff;font-family:monospace">' + otp + '</span>',
    '</div>',
    '<p style="color:#6b7280;font-size:12px">V\u00e1lido por 10 minutos. Si no lo solicitaste, ignora este mensaje.</p>',
    '</div>',
  ].join('');

  const res = await fetch('https://api.resend.com/emails', {
    method: 'POST',
    headers: {
      'Authorization': 'Bearer ' + apiKey,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      from: 'School Tracker <onboarding@resend.dev>',
      to: [toEmail],
      subject: 'C\u00f3digo de recuperaci\u00f3n School Tracker: ' + otp,
      html,
    }),
  });

  if (!res.ok) {
    const errText = await res.text();
    console.warn('[Resend] Error:', errText);
    throw new Error('No se pudo enviar el correo: ' + errText);
  }
}

async function hashPassword(password: string, saltHex: string): Promise<string> {
  const enc = new TextEncoder();
  const saltBytes = new Uint8Array(saltHex.match(/.{1,2}/g)?.map(byte => parseInt(byte, 16)) || []);
  const keyMaterial = await crypto.subtle.importKey('raw', enc.encode(password), { name: 'PBKDF2' }, false, ['deriveBits']);
  const derivedBits = await crypto.subtle.deriveBits({ name: 'PBKDF2', salt: saltBytes, iterations: 100000, hash: 'SHA-256' }, keyMaterial, 256);
  return Array.from(new Uint8Array(derivedBits)).map(b => b.toString(16).padStart(2, '0')).join('');
}

async function loadUserByEmail(env: Env, email: string): Promise<UserRecord | null> {
  const raw = await env.USERS.get(`user:${email.toLowerCase()}`);
  return raw ? JSON.parse(raw) as UserRecord : null;
}

async function saveUser(env: Env, u: UserRecord): Promise<void> {
  await env.USERS.put(`user:${u.email.toLowerCase()}`, JSON.stringify(u));
}

/** Autentica un request admin: header X-Auth-Token con idToken válido de un admin. */
async function requireAdmin(env: Env, req: Request): Promise<UserRecord> {
  const token = req.headers.get('X-Auth-Token') || '';
  if (!token) throw new Error('Falta autenticación');
  const claims = await verifyGoogleIdToken(env, token);
  const user = await loadUserByEmail(env, claims.email);
  if (!user || user.rol !== 'admin') throw new Error('Solo administradores');
  if (user.suspendido) throw new Error('Cuenta suspendida');
  return user;
}

async function purgeNamespace(env: Env, schoolKey: string): Promise<number> {
  const sk = await skOf(schoolKey);
  const statements = [
    ...[...VALID_TABLES].map(table => ({
      sql: `DELETE FROM ${table} WHERE sk = ?1`,
      params: [sk],
    })),
    { sql: 'DELETE FROM sync_tombstone WHERE sk = ?1', params: [sk] },
  ];
  let deletedRows = 0;
  for (let i = 0; i < statements.length; i += BATCH_STMT) {
    const results = await batchExec(env.DB, statements.slice(i, i + BATCH_STMT));
    deletedRows += results.reduce((total, result) => total + result.changes, 0);
  }
  return deletedRows;
}

async function route(req: Request, env: Env): Promise<Response> {
    const url = new URL(req.url);
    const path = url.pathname;

    try {
      // ── Endpoints públicos (no requieren schoolKey) ──
      if (req.method === 'GET' && path === '/ping') {
        return jsonCors({ ok: true, serverTime: new Date().toISOString() });
      }

      // -- Enlace profundo por QR ------------------------------------------
      //
      // `GET /conectar?key=<schoolKey>` responde con un 302 al esquema de la
      // app: `schooltracker://conectar?key=...&worker=...`.
      //
      // Existe para que el QR que muestra la app apunte a una URL **https**:
      // las camaras de los telefonos no abren QR con esquemas propios
      // (`schooltracker://`), pero si siguen un https y el servidor responde
      // con el redirect. Asi el mismo QR sirve para iOS, Android y escritorio.
      if (req.method === 'GET' && path === '/conectar') {
        const key = (url.searchParams.get('key') || '').trim();
        // Solo se aceptan claves con la forma de una schoolKey: evita que la
        // ruta se use para redirigir a cualquier parte.
        if (!/^[A-Za-z0-9_-]{8,64}$/.test(key)) {
          return new Response('Clave invalida', { status: 400 });
        }
        const destino = 'schooltracker://conectar?key=' + encodeURIComponent(key) +
          '&worker=' + encodeURIComponent(url.origin);
        return new Response(null, {
          status: 302,
          headers: {
            'Location': destino,
            'Cache-Control': 'no-store',
          },
        });
      }

      // -- Releases del auto-actualizador --------------------------------
      //
      // El manifiesto (JSON) y los binarios viven en el KV `RELEASES`: el
      // manifiesto en la clave `manifest` y cada binario en `file:<nombre>`.
      // Los sube `scripts/publicar-release.mjs`.
      //
      // El updater de la app (internal/updater) consulta `/release.json` y
      // descarga el binario desde `/release/<archivo>`.
      if (req.method === 'GET' && path === '/release.json') {
        const raw = await env.RELEASES.get('manifest');
        if (!raw) {
          return json({ error: 'Todavia no hay ninguna release publicada' }, 404);
        }
        return new Response(raw, {
          headers: {
            'Content-Type': 'application/json; charset=utf-8',
            'Cache-Control': 'no-store',
          },
        });
      }
      if (req.method === 'GET' && path.startsWith('/release/')) {
        const nombre = decodeURIComponent(path.slice('/release/'.length));
        // Solo nombres de archivo simples: evita que se usen como ruta.
        if (!/^[A-Za-z0-9._-]+$/.test(nombre)) {
          return json({ error: 'nombre de archivo invalido' }, 400);
        }
        const objeto = await env.RELEASES.getWithMetadata('file:' + nombre, 'stream');
        if (!objeto.value) {
          return json({ error: 'no encontrado' }, 404);
        }
        // `metadata` es null si la clave se subio sin metadatos (lo que
        // hace `wrangler kv key put`): en ese caso no se manda Content-Length
        // y la respuesta va por chunked. El updater usa el tamano del
        // MANIFIESTO, no el de la cabecera.
        const meta = (objeto.metadata ?? {}) as { size?: number };
        const headers: Record<string, string> = {
          'Content-Type': 'application/octet-stream',
          'Content-Disposition': 'attachment; filename="' + nombre + '"',
          'Cache-Control': 'public, max-age=3600',
        };
        if (typeof meta.size === 'number' && meta.size > 0) {
          headers['Content-Length'] = String(meta.size);
        }
        return new Response(objeto.value, { headers });
      }

      // ── Nube sin cuenta (alta y recuperación por código) ──
      //
      // Reemplazan al login con Google para quien solo necesita una schoolKey:
      // no hay identidad de terceros ni tarjeta. La seguridad de la
      // recuperación son los códigos (hash en KV, un solo uso).
      if (req.method === 'POST' && path === '/nube/nueva') {
        const schoolKey = randomSchoolKey();
        await env.SCHOOL_ROUTING.put(schoolKey, 'primary');
        await env.USERS.put(`anon:${schoolKey}`, JSON.stringify({
          schoolKey, rol: 'user', creado: nowSqlite(),
        }));
        const codigos = await emitirCodigos(env, schoolKey);
        console.log(`[nube] alta anonima: ${await skOf(schoolKey)}`);
        return jsonCors({ ok: true, schoolKey, worker: url.origin, codigos });
      }

      if (req.method === 'POST' && path === '/nube/recuperar') {
        const body: any = await req.json();
        const codigo = String(body.codigo || '');
        if (normalizarCodigo(codigo).length < 8) {
          return jsonCors({ ok: false, error: 'Código inválido' }, 400);
        }
        // Límite por IP: un código tiene ~60 bits, pero igual se frena la fuerza bruta.
        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = `rl:recuperar:${ip}`;
        const intentos = Number(await env.USERS.get(rlKey) || '0');
        if (intentos >= 20) {
          return jsonCors({ ok: false, error: 'Demasiados intentos. Esperá unos minutos.' }, 429);
        }
        await env.USERS.put(rlKey, String(intentos + 1), { expirationTtl: 600 });

        const hash = await hashCodigo(codigo);
        const schoolKey = await env.USERS.get(`recovery:${hash}`);
        if (!schoolKey) {
          return jsonCors({ ok: false, error: 'Código inválido o ya usado' }, 404);
        }
        // Un solo uso: se consume al recuperar.
        await env.USERS.delete(`recovery:${hash}`);
        const metaRaw = await env.USERS.get(`recoverymeta:${schoolKey}`);
        if (metaRaw) {
          try {
            const meta = JSON.parse(metaRaw);
            meta.hashes = (meta.hashes || []).filter((h: string) => h !== hash);
            await env.USERS.put(`recoverymeta:${schoolKey}`, JSON.stringify(meta));
          } catch { /* meta corrupta: se ignora */ }
        }
        console.log(`[nube] recuperacion: ${await skOf(schoolKey)}`);
        return jsonCors({ ok: true, schoolKey, worker: url.origin });
      }

      if (req.method === 'POST' && path === '/nube/codigos') {
        const schoolKey = (req.headers.get('X-School-Key') || '').trim();
        if (!schoolKey) return jsonCors({ ok: false, error: 'Falta la clave' }, 401);
        if (!(await env.SCHOOL_ROUTING.get(schoolKey))) {
          return jsonCors({ ok: false, error: 'Clave inválida' }, 403);
        }
        const codigos = await emitirCodigos(env, schoolKey);
        return jsonCors({ ok: true, codigos });
      }

      // ── Email / Password Auth ──
      if (req.method === 'POST' && path === '/auth/register') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const password = String(body.password || '');

        if (!email || !email.includes('@') || email.length < 5) {
          return jsonCors({ ok: false, error: 'Correo electronico invalido' }, 400);
        }
        if (password.length < 8) {
          return jsonCors({ ok: false, error: 'La contrasena debe tener al menos 8 caracteres' }, 400);
        }

        const existing = await env.USERS.get('user_cred:' + email);
        if (existing) {
          return jsonCors({ ok: false, error: 'Ya existe una cuenta con este correo' }, 409);
        }

        const saltBytes = new Uint8Array(16);
        crypto.getRandomValues(saltBytes);
        const saltHex = Array.from(saltBytes).map(b => b.toString(16).padStart(2, '0')).join('');
        const hash = await hashPassword(password, saltHex);

        // Si el usuario ya tenia un registro o schoolKey previo (ej. de Google o claim), vincularlo
        const existingProfile = await loadUserByEmail(env, email);
        const schoolKey = existingProfile?.schoolKey || randomSchoolKey();
        const now = nowSqlite();

        const cred: UserPasswordCred = {
          email,
          hash,
          salt: saltHex,
          schoolKey,
          creado: now,
        };

        await env.USERS.put('user_cred:' + email, JSON.stringify(cred));
        await env.SCHOOL_ROUTING.put(schoolKey, 'primary');

        const profile: UserRecord = {
          sub: 'email:' + email,
          email,
          nombre: email.split('@')[0],
          foto: '',
          schoolKey,
          rol: isAdminEmail(env, email) ? 'admin' : 'user',
          creado: now,
        };
        await saveUser(env, profile);

        console.log('[auth] registro por email: ' + email);
        return jsonCors({ ok: true, schoolKey, email });
      }

      if (req.method === 'POST' && path === '/auth/login') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const password = String(body.password || '');

        if (!email || !password) {
          return jsonCors({ ok: false, error: 'Credenciales incompletas' }, 400);
        }

        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:login:' + ip;
        const attempts = Number(await env.USERS.get(rlKey) || '0');
        if (attempts >= 25) {
          return jsonCors({ ok: false, error: 'Demasiados intentos fallidos. Espera unos minutos.' }, 429);
        }

        const raw = await env.USERS.get('user_cred:' + email);
        if (!raw) {
          await env.USERS.put(rlKey, String(attempts + 1), { expirationTtl: 300 });
          return jsonCors({ ok: false, error: 'Correo o contrasena incorrectos' }, 401);
        }

        let cred: UserPasswordCred;
        try {
          cred = JSON.parse(raw);
        } catch {
          return jsonCors({ ok: false, error: 'Error leyendo credenciales' }, 500);
        }

        const hash = await hashPassword(password, cred.salt);
        if (hash !== cred.hash) {
          await env.USERS.put(rlKey, String(attempts + 1), { expirationTtl: 300 });
          return jsonCors({ ok: false, error: 'Correo o contrasena incorrectos' }, 401);
        }

        // Login correcto: resetear intentos
        await env.USERS.delete(rlKey);
        console.log('[auth] login por email exitoso: ' + email);
        return jsonCors({ ok: true, schoolKey: cred.schoolKey, email: cred.email });
      }

      // ── Recuperar / Restablecer contrasena por codigo de recuperacion ──
      if (req.method === 'POST' && path === '/auth/reset-password') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const codigo = String(body.codigo || '').trim();
        const newPassword = String(body.newPassword || '');

        if (!email || !codigo || !newPassword) {
          return jsonCors({ ok: false, error: 'Todos los campos son obligatorios' }, 400);
        }

        if (newPassword.length < 8) {
          return jsonCors({ ok: false, error: 'La nueva contrasena debe tener al menos 8 caracteres' }, 400);
        }

        const user = await loadUserByEmail(env, email);
        if (!user || !user.schoolKey) {
          return jsonCors({ ok: false, error: 'No se encontro una cuenta con este correo' }, 404);
        }

        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:reset:' + ip;
        const intentos = Number(await env.USERS.get(rlKey) || '0');
        if (intentos >= 15) {
          return jsonCors({ ok: false, error: 'Demasiados intentos. Espera unos minutos.' }, 429);
        }

        const hash = await hashCodigo(codigo);
        const codeSchoolKey = await env.USERS.get('recovery:' + hash);

        if (!codeSchoolKey || codeSchoolKey !== user.schoolKey) {
          await env.USERS.put(rlKey, String(intentos + 1), { expirationTtl: 600 });
          return jsonCors({ ok: false, error: 'Codigo de recuperacion invalido o no corresponde a esta cuenta' }, 401);
        }

        // Consumir el codigo usado
        await env.USERS.delete('recovery:' + hash);
        const metaRaw = await env.USERS.get('recoverymeta:' + user.schoolKey);
        if (metaRaw) {
          try {
            const meta = JSON.parse(metaRaw);
            meta.hashes = (meta.hashes || []).filter((h: string) => h !== hash);
            await env.USERS.put('recoverymeta:' + user.schoolKey, JSON.stringify(meta));
          } catch { /* meta corrupta */ }
        }

        // Generar nuevo salt y hash para la contrasena
        const saltBytes = new Uint8Array(16);
        crypto.getRandomValues(saltBytes);
        const saltHex = Array.from(saltBytes).map(b => b.toString(16).padStart(2, '0')).join('');
        const newHash = await hashPassword(newPassword, saltHex);

        const cred: UserPasswordCred = {
          email,
          hash: newHash,
          salt: saltHex,
          schoolKey: user.schoolKey,
          creado: nowSqlite(),
        };

        await env.USERS.put('user_cred:' + email, JSON.stringify(cred));
        await env.USERS.delete(rlKey);

        console.log('[auth] contrasena restablecida por codigo: ' + email);
        return jsonCors({ ok: true, schoolKey: user.schoolKey, email });
      }

        // ── Email / Password Register ──────────────────────────────────────────
      if (req.method === 'POST' && path === '/auth/register') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const password = String(body.password || '');
        if (!email || !email.includes('@') || email.length < 5) return jsonCors({ ok: false, error: 'Correo invalido' }, 400);
        if (password.length < 8) return jsonCors({ ok: false, error: 'La contrasena debe tener al menos 8 caracteres' }, 400);
        const existing = await env.USERS.get('user_cred:' + email);
        if (existing) return jsonCors({ ok: false, error: 'Ya existe una cuenta con este correo' }, 409);

        const saltBytes = new Uint8Array(16);
        crypto.getRandomValues(saltBytes);
        const saltHex = Array.from(saltBytes).map(b => b.toString(16).padStart(2, '0')).join('');
        const hash = await hashPassword(password, saltHex);
        const existingProfile = await loadUserByEmail(env, email);
        const schoolKey = existingProfile?.schoolKey || randomSchoolKey();
        const now = nowSqlite();
        const cred: UserPasswordCred = { email, hash, salt: saltHex, schoolKey, creado: now };
        await env.USERS.put('user_cred:' + email, JSON.stringify(cred));
        await env.SCHOOL_ROUTING.put(schoolKey, 'primary');
        if (!existingProfile) {
          const profile: UserRecord = {
            sub: 'email:' + email, email, nombre: email.split('@')[0], foto: '',
            schoolKey, rol: isAdminEmail(env, email) ? 'admin' : 'user', creado: now,
          };
          await saveUser(env, profile);
        }
        console.log('[auth] registro por email: ' + email);
        return jsonCors({ ok: true, schoolKey, email });
      }

      // ── Email / Password Login ────────────────────────────────────────────
      if (req.method === 'POST' && path === '/auth/login') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const password = String(body.password || '');
        if (!email || !password) return jsonCors({ ok: false, error: 'Credenciales incompletas' }, 400);
        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:login:' + ip;
        const attempts = Number(await env.USERS.get(rlKey) || '0');
        if (attempts >= 25) return jsonCors({ ok: false, error: 'Demasiados intentos. Espera unos minutos.' }, 429);
        const raw = await env.USERS.get('user_cred:' + email);
        if (!raw) {
          await env.USERS.put(rlKey, String(attempts + 1), { expirationTtl: 300 });
          return jsonCors({ ok: false, error: 'Correo o contrasena incorrectos' }, 401);
        }
        let cred: UserPasswordCred;
        try { cred = JSON.parse(raw); } catch { return jsonCors({ ok: false, error: 'Error leyendo credenciales' }, 500); }
        const hash = await hashPassword(password, cred.salt);
        if (hash !== cred.hash) {
          await env.USERS.put(rlKey, String(attempts + 1), { expirationTtl: 300 });
          return jsonCors({ ok: false, error: 'Correo o contrasena incorrectos' }, 401);
        }
        await env.USERS.delete(rlKey);
        console.log('[auth] login por email: ' + email);
        return jsonCors({ ok: true, schoolKey: cred.schoolKey, email: cred.email });
      }

      // ── Send OTP code to email (6 digits, 10min TTL) ──────────────────────
      if (req.method === 'POST' && path === '/auth/send-otp') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        if (!email || !email.includes('@')) return jsonCors({ ok: false, error: 'Correo invalido' }, 400);
        const user = await loadUserByEmail(env, email);
        if (!user) return jsonCors({ ok: false, error: 'No se encontro una cuenta con este correo' }, 404);
        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:otp:' + ip;
        const intentos = Number(await env.USERS.get(rlKey) || '0');
        if (intentos >= 5) return jsonCors({ ok: false, error: 'Demasiadas solicitudes. Espera unos minutos.' }, 429);
        await env.USERS.put(rlKey, String(intentos + 1), { expirationTtl: 300 });
        const randBytes = new Uint8Array(4);
        crypto.getRandomValues(randBytes);
        const randNum = ((randBytes[0] << 24) | (randBytes[1] << 16) | (randBytes[2] << 8) | randBytes[3]) >>> 0;
        const otp = String((randNum % 900000) + 100000);
        const apiKey = env.RESEND_API_KEY || '';
        if (!apiKey) return jsonCors({ ok: false, error: 'Servicio de correo no configurado' }, 503);
        await sendResendOtpEmail(apiKey, email, otp);
        await env.USERS.put('otp:' + email, otp, { expirationTtl: 600 });
        console.log('[auth] OTP enviado: ' + email);
        return jsonCors({ ok: true, email });
      }

      // ── Verify OTP + reset password ───────────────────────────────────────
      if (req.method === 'POST' && path === '/auth/reset-with-otp') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const otp = String(body.otp || '').trim();
        const newPassword = String(body.newPassword || '');
        if (!email || !otp || !newPassword) return jsonCors({ ok: false, error: 'Todos los campos son obligatorios' }, 400);
        if (newPassword.length < 8) return jsonCors({ ok: false, error: 'La contrasena debe tener al menos 8 caracteres' }, 400);
        const user = await loadUserByEmail(env, email);
        if (!user) return jsonCors({ ok: false, error: 'No se encontro una cuenta con este correo' }, 404);
        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:otp_verify:' + ip;
        const intentos = Number(await env.USERS.get(rlKey) || '0');
        if (intentos >= 10) return jsonCors({ ok: false, error: 'Demasiados intentos. Espera unos minutos.' }, 429);
        const storedOtp = await env.USERS.get('otp:' + email);
        if (!storedOtp || storedOtp !== otp) {
          await env.USERS.put(rlKey, String(intentos + 1), { expirationTtl: 300 });
          return jsonCors({ ok: false, error: 'Codigo invalido o expirado' }, 401);
        }
        await env.USERS.delete('otp:' + email);
        await env.USERS.delete(rlKey);
        const saltBytes = new Uint8Array(16);
        crypto.getRandomValues(saltBytes);
        const saltHex = Array.from(saltBytes).map(b => b.toString(16).padStart(2, '0')).join('');
        const newHash = await hashPassword(newPassword, saltHex);
        const cred: UserPasswordCred = { email, hash: newHash, salt: saltHex, schoolKey: user.schoolKey, creado: nowSqlite() };
        await env.USERS.put('user_cred:' + email, JSON.stringify(cred));
        console.log('[auth] contrasena restablecida por OTP: ' + email);
        return jsonCors({ ok: true, schoolKey: user.schoolKey, email });
      }

      // ── Reset password with emergency recovery code ───────────────────────
      if (req.method === 'POST' && path === '/auth/reset-password') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const codigo = String(body.codigo || '').trim();
        const newPassword = String(body.newPassword || '');
        if (!email || !codigo || !newPassword) return jsonCors({ ok: false, error: 'Todos los campos son obligatorios' }, 400);
        if (newPassword.length < 8) return jsonCors({ ok: false, error: 'La contrasena debe tener al menos 8 caracteres' }, 400);
        const user = await loadUserByEmail(env, email);
        if (!user) return jsonCors({ ok: false, error: 'No se encontro una cuenta con este correo' }, 404);
        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:reset:' + ip;
        const intentos = Number(await env.USERS.get(rlKey) || '0');
        if (intentos >= 15) return jsonCors({ ok: false, error: 'Demasiados intentos. Espera unos minutos.' }, 429);
        const hash = await hashCodigo(codigo);
        const codeSchoolKey = await env.USERS.get('recovery:' + hash);
        if (!codeSchoolKey || codeSchoolKey !== user.schoolKey) {
          await env.USERS.put(rlKey, String(intentos + 1), { expirationTtl: 600 });
          return jsonCors({ ok: false, error: 'Codigo de recuperacion invalido o no corresponde a esta cuenta' }, 401);
        }
        await env.USERS.delete('recovery:' + hash);
        const metaRaw = await env.USERS.get('recoverymeta:' + user.schoolKey);
        if (metaRaw) {
          try {
            const meta = JSON.parse(metaRaw);
            meta.hashes = (meta.hashes || []).filter((h: string) => h !== hash);
            await env.USERS.put('recoverymeta:' + user.schoolKey, JSON.stringify(meta));
          } catch { /* meta corrupta */ }
        }
        const saltBytes = new Uint8Array(16);
        crypto.getRandomValues(saltBytes);
        const saltHex = Array.from(saltBytes).map(b => b.toString(16).padStart(2, '0')).join('');
        const newHash = await hashPassword(newPassword, saltHex);
        const cred: UserPasswordCred = { email, hash: newHash, salt: saltHex, schoolKey: user.schoolKey, creado: nowSqlite() };
        await env.USERS.put('user_cred:' + email, JSON.stringify(cred));
        await env.USERS.delete(rlKey);
        console.log('[auth] contrasena restablecida por codigo de emergencia: ' + email);
        return jsonCors({ ok: true, schoolKey: user.schoolKey, email });
      }

      // ── Auth/registro NO requiere schoolKey ──
      if (path === '/auth') {
        const body: any = await req.json();
        if (!body.idToken) throw new Error('Falta idToken');
        const claims = await verifyGoogleIdToken(env, body.idToken);
        const email = claims.email.toLowerCase();
        if (!isAllowedEmail(env, email)) {
          console.log(`[auth] cuenta NO autorizada: ${email}`);
          return json({ ok: false, error: 'Esta cuenta de Google no está autorizada para usar la nube.' }, 403);
        }
        const admin = isAdminEmail(env, email);

        let user = await loadUserByEmail(env, email);
        let creado = false;
        if (!user) {
          // Registro nuevo
          const schoolKey = randomSchoolKey();
          user = {
            sub: claims.sub, email, nombre: claims.name || email,
            foto: claims.picture || '', schoolKey,
            rol: admin ? 'admin' : 'user',
            creado: nowSqlite(),
          };
          await saveUser(env, user);
          await env.SCHOOL_ROUTING.put(schoolKey, 'primary');
          creado = true;
          console.log(`[auth] registrado: ${email} (${user.rol})`);
        } else {
          if (user.suspendido) return json({ ok: false, error: 'Cuenta suspendida. Contacta al administrador.' }, 403);
          // Actualizar perfil si cambió
          if ((claims.name && claims.name !== user.nombre) || (claims.picture && claims.picture !== user.foto)) {
            user.nombre = claims.name || user.nombre;
            user.foto = claims.picture || user.foto;
            await saveUser(env, user);
          }
          console.log(`[auth] login: ${email}`);
        }

        // Reclamo legacy: el PRIMER admin que entra reclama los datos existentes.
        // Si aún no hay otros usuarios, reclama TODO (incluye filas ya estampadas
        // con la sk de una .key previa); si no, solo las huérfanas (NULL/'').
        let reclamadas = 0;
        if (user.rol === 'admin') {
          const flag = await env.USERS.get('legacy_claimed');
          if (!flag) {
            const sk = await skOf(user.schoolKey);
            const others = await env.USERS.list({ prefix: 'user:' });
            const soloAdmin = others.keys.length <= 1;
            const stmts = [...VALID_TABLES].map(t => soloAdmin
              ? { sql: `UPDATE ${t} SET sk = ?1`, params: [sk] }
              : { sql: `UPDATE ${t} SET sk = ?1 WHERE sk IS NULL OR sk = ''`, params: [sk] });
            stmts.push(soloAdmin
              ? { sql: `UPDATE sync_tombstone SET sk = ?1`, params: [sk] }
              : { sql: `UPDATE sync_tombstone SET sk = ?1 WHERE sk IS NULL OR sk = ''`, params: [sk] });
            for (let i = 0; i < stmts.length; i += BATCH_STMT) {
              const res = await batchExec(env.DB, stmts.slice(i, i + BATCH_STMT));
              reclamadas += res.reduce((a, b) => a + b.changes, 0);
            }
            await env.USERS.put('legacy_claimed', `${user.email}:${nowSqlite()}`);
            console.log(`[auth] legacy reclamado por ${email}: ${reclamadas} filas (soloAdmin=${soloAdmin})`);
          }
        }

        // Asegurar routing vigente (p. ej. tras restore)
        if (!(await env.SCHOOL_ROUTING.get(user.schoolKey))) {
          await env.SCHOOL_ROUTING.put(user.schoolKey, 'primary');
        }

        return json({
          ok: true, creado,
          schoolKey: user.schoolKey,
          perfil: { nombre: user.nombre, foto: user.foto, email: user.email, rol: user.rol },
          legacyReclamadas: reclamadas,
        });
      }

      // ── Endpoints admin (requieren X-Auth-Token de un admin) ──
      if (path.startsWith('/admin/')) {
        const admin = await requireAdmin(env, req);

        if (path === '/admin/users' && req.method === 'POST') {
          const list = await env.USERS.list({ prefix: 'user:' });
          const users: any[] = [];
          for (const k of list.keys) {
            const raw = await env.USERS.get(k.name);
            if (!raw) continue;
            const u = JSON.parse(raw);
            users.push({
              email: u.email, nombre: u.nombre, foto: u.foto,
              rol: u.rol, creado: u.creado, suspendido: !!u.suspendido,
            });
          }
          return json({ ok: true, users });
        }

        if (path === '/admin/suspend' && req.method === 'POST') {
          const body: any = await req.json();
          const target = String(body.email || '').toLowerCase();
          const suspend = body.suspend !== false;
          const u = await loadUserByEmail(env, target);
          if (!u) throw new Error('Usuario no encontrado');
          if (u.rol === 'admin') throw new Error('No se puede suspender a un administrador');
          u.suspendido = suspend;
          await saveUser(env, u);
          if (suspend) await env.SCHOOL_ROUTING.delete(u.schoolKey);
          else await env.SCHOOL_ROUTING.put(u.schoolKey, 'primary');
          console.log(`[admin] ${target} ${suspend ? 'suspendido' : 'restaurado'}`);
          return json({ ok: true });
        }

        if (path === '/admin/delete-data' && req.method === 'POST') {
          const body: any = await req.json();
          const target = String(body.email || '').toLowerCase();
          const u = await loadUserByEmail(env, target);
          if (!u) throw new Error('Usuario no encontrado');
          const deletedRows = await purgeNamespace(env, u.schoolKey);
          console.log(`[admin] datos de ${target} purgados: ${deletedRows} filas`);
          return json({ ok: true, borradas: deletedRows });
        }

        if (path === '/admin/delete-account' && req.method === 'POST') {
          const body: any = await req.json();
          const target = String(body.email || '').trim().toLowerCase();
          const confirmation = String(body.confirmEmail || '').trim().toLowerCase();
          if (!target || confirmation !== target) {
            return json({ ok: false, error: 'Repeat the target email in confirmEmail to confirm deletion' }, 400);
          }

          const user = await loadUserByEmail(env, target);
          if (!user) throw new Error('User not found');
          if (user.rol === 'admin' || admin.email.toLowerCase() === target) {
            return json({ ok: false, error: 'Administrator accounts cannot be deleted' }, 403);
          }

          const recoveryMetaKey = `recoverymeta:${user.schoolKey}`;
          const recoveryMetaRaw = await env.USERS.get(recoveryMetaKey);
          let recoveryHashes: string[] = [];
          if (recoveryMetaRaw) {
            const recoveryMeta = JSON.parse(recoveryMetaRaw) as { hashes?: string[] };
            if (recoveryMeta.hashes && !Array.isArray(recoveryMeta.hashes)) {
              throw new Error('Metadatos de recuperación inválidos');
            }
            recoveryHashes = recoveryMeta.hashes || [];
            for (const hash of recoveryHashes) {
              if (!/^[a-f0-9]{64}$/i.test(hash)) {
                throw new Error('Hash de recuperación inválido');
              }
            }
          }

          // Purge D1 first. If that fails, keep the account credentials so the
          // administrator can retry without leaving an unmanageable account.
          const deletedRows = await purgeNamespace(env, user.schoolKey);

          for (const hash of recoveryHashes) await env.USERS.delete(`recovery:${hash}`);
          await env.USERS.delete(recoveryMetaKey);
          await env.SCHOOL_ROUTING.delete(user.schoolKey);
          await env.USERS.delete(`anon:${user.schoolKey}`);
          await env.USERS.delete(`otp:${target}`);
          await env.USERS.delete(`user_cred:${target}`);
          await env.USERS.delete(`user:${target}`);

          console.log(`[admin] deleted account ${target}: ${deletedRows} rows`);
          return json({ ok: true, email: target, deletedRows });
        }

        return json({ ok: false, error: 'Ruta admin desconocida' }, 404);
      }

      // Account-wide D1 row reads, taken from the same GraphQL analytics data
      // used by Cloudflare's dashboard. This path intentionally bypasses
      // ensureSchema so the usage panel still works when D1's read quota is
      // exhausted.
      if (path === '/usage' && req.method === 'POST') {
        const schoolKey = req.headers.get('X-School-Key') || '';
        await routeToDb(env, req);
        if (!env.CF_API_TOKEN || !env.CF_ACCOUNT_ID) {
          throw new Error('Cloudflare Analytics API is not configured');
        }

        const dayUtc = new Date().toISOString().slice(0, 10);
        const usageCacheKey = `d1-usage-v2:${env.CF_ACCOUNT_ID}:${dayUtc}`;
        const cachedUsage = await env.USERS.get(usageCacheKey);
        if (cachedUsage) {
          return new Response(cachedUsage, {
            headers: { 'Content-Type': 'application/json', 'X-Usage-Cache': 'HIT' },
          });
        }

        const query = `
          query D1DailyUsage($accountTag: String!, $start: Date, $end: Date) {
            viewer {
              accounts(filter: { accountTag: $accountTag }) {
                d1AnalyticsAdaptiveGroups(
                  limit: 10000
                  filter: { date_geq: $start, date_leq: $end }
                ) {
                  sum { rowsRead rowsWritten }
                }
              }
            }
          }
        `;
        const analyticsResponse = await fetch('https://api.cloudflare.com/client/v4/graphql', {
          method: 'POST',
          headers: {
            Authorization: `Bearer ${env.CF_API_TOKEN}`,
            'Content-Type': 'application/json',
          },
          body: JSON.stringify({
            query,
            variables: { accountTag: env.CF_ACCOUNT_ID, start: dayUtc, end: dayUtc },
          }),
          signal: AbortSignal.timeout(10000),
        });
        if (!analyticsResponse.ok) {
          if (analyticsResponse.status === 429) {
            const retryAfter = analyticsResponse.headers.get('Retry-After') || '60';
            return new Response(
              JSON.stringify({
                ok: false,
                error: 'Cloudflare Analytics is rate-limiting usage checks; please retry later.',
              }),
              {
                status: 429,
                headers: {
                  'Content-Type': 'application/json',
                  'Retry-After': retryAfter,
                },
              },
            );
          }
          throw new Error(`Cloudflare Analytics API returned HTTP ${analyticsResponse.status}`);
        }

        const analytics: any = await analyticsResponse.json();
        if (analytics.errors?.length) {
          console.error('[usage] Analytics GraphQL query failed:', JSON.stringify(analytics.errors));
          const messages = analytics.errors
            .map((error: any) => error?.message)
            .filter((message: unknown): message is string => typeof message === 'string')
            .join('; ');
          if (/not authorized.*account|unauthorized.*account|account.*not authorized/i.test(messages)) {
            return json(
              {
                ok: false,
                error:
                  'The Worker CF_API_TOKEN cannot access the configured Cloudflare account. Grant Account Analytics:Read to the token and verify that its account scope matches CF_ACCOUNT_ID.',
              },
              502,
            );
          }
          throw new Error(messages || 'Cloudflare Analytics query failed; verify the token has Account Analytics:Read permission');
        }

        const groups = analytics.data?.viewer?.accounts?.[0]?.d1AnalyticsAdaptiveGroups;
        if (!Array.isArray(groups)) throw new Error('Cloudflare Analytics returned no account data');
        const rowsRead = groups.reduce(
          (total: number, group: any) => total + (Number(group.sum?.rowsRead) || 0),
          0,
        );
        const rowsWritten = groups.reduce(
          (total: number, group: any) => total + (Number(group.sum?.rowsWritten) || 0),
          0,
        );
        const dailyReadLimit = 5_000_000;
        const dailyWriteLimit = 100_000;
        const usage = {
          ok: true,
          scope: 'account',
          dayUtc,
          rowsRead,
          rowsWritten,
          dailyReadLimit,
          dailyWriteLimit,
          readPercentage: (rowsRead / dailyReadLimit) * 100,
          writePercentage: (rowsWritten / dailyWriteLimit) * 100,
          updatedAt: new Date().toISOString(),
        };
        await env.USERS.put(usageCacheKey, JSON.stringify(usage), { expirationTtl: 60 });
        return json(usage);
      }

      await ensureSchema(env);

      // ── WebSocket: reenviar el upgrade al hub de esta school key ──
      if (path === '/ws') {
        const key = url.searchParams.get('key') || '';
        if (!key || !(await env.SCHOOL_ROUTING.get(key))) {
          return json({ ok: false, error: 'School key inválida' }, 403);
        }
        const id = env.SYNC_HUB.idFromName(key);
        const stub = env.SYNC_HUB.get(id);
        const hubUrl = new URL(url.toString());
        hubUrl.pathname = '/connect';
        return stub.fetch(new Request(hubUrl.toString(), req));
      }

      if (path === '/ping') {
        // Health check público (sin school key): devuelve 200 mientras el Worker
        // esté vivo. Usado por el frontend para detectar rate limit / caídas
        // ANTES de intentar un restore largo que pueda fallar silencioso.
        return jsonCors({ ok: true, serverTime: new Date().toISOString() });
      }

      if (path === '/hello') {
        const dbId = await routeToDb(env, req);
        const rows = await queryRows(env.DB, 'SELECT 1 AS ok');
        return json({
          ok: rows.length > 0,
          databaseId: dbId,
          serverTime: new Date().toISOString(),
        });
      }

      if (path === '/reset') {
        // Reseteo TOTAL del namespace del caller (validado por X-School-Key,
        // igual nivel de acceso que /push y /pull). Borra TODAS las filas y
        // TODOS los tombstones de este school key. Útil antes de importar un
        // backup completo: elimina tombstones residuales (de purgas previas)
        // que de otro modo borrarían las filas recién subidas en el pull.
        const schoolKey = req.headers.get('X-School-Key') || '';
        if (!schoolKey) return json({ ok: false, error: 'Falta X-School-Key' }, 403);
        await routeToDb(env, req);
        const sk = await skOf(schoolKey);
        const stmts = [
          ...[...VALID_TABLES].map(t => ({ sql: `DELETE FROM ${t} WHERE sk = ?1`, params: [sk] })),
          { sql: `DELETE FROM sync_tombstone WHERE sk = ?1`, params: [sk] },
        ];
        let borradas = 0;
        for (let i = 0; i < stmts.length; i += BATCH_STMT) {
          const res = await batchExec(env.DB, stmts.slice(i, i + BATCH_STMT));
          borradas += res.reduce((a, b) => a + b.changes, 0);
        }
        console.log(`[reset] namespace ${sk.slice(0, 8)}… purgado: ${borradas} filas + tombstones`);
        return json({ ok: true, borradas });
      }

      if (path === '/stats') {
        // Cuántas filas tiene guardadas la nube para este namespace, y cuántos
        // tombstones. Mismo nivel de auth que /push y /pull (X-School-Key).
        //
        // Lo usa el cliente al restaurar un respaldo de Drive para decidir si
        // la nube está vacía o muy atrasada (ahí sí conviene un push completo)
        // o si ya tiene datos (donde un merge incremental es infinitamente más
        // barato y no los pisa). Son 23 COUNT(*) sobre el índice (sk, updated_at):
        // una sola petición y unas pocas filas leídas.
        const schoolKey = req.headers.get('X-School-Key') || '';
        if (!schoolKey) return json({ ok: false, error: 'Falta X-School-Key' }, 403);
        await routeToDb(env, req);
        const sk = await skOf(schoolKey);
        const stmts = [
          ...[...VALID_TABLES].map(t => ({ sql: `SELECT COUNT(*) AS n FROM ${t} WHERE sk = ?1`, params: [sk] })),
          { sql: `SELECT COUNT(*) AS n FROM sync_tombstone WHERE sk = ?1`, params: [sk] },
        ];
        const results = await batchExec(env.DB, stmts);
        const porTabla: Record<string, number> = {};
        let total = 0;
        [...VALID_TABLES].forEach((t, i) => {
          const n = Number(results[i].results?.[0]?.n) || 0;
          porTabla[t] = n;
          total += n;
        });
        const tombstones = Number(results[VALID_TABLES.size].results?.[0]?.n) || 0;
        console.log(`[stats] namespace ${sk.slice(0, 8)}…: ${total} filas, ${tombstones} tombstones`);
        return json({ ok: true, total, tombstones, porTabla });
      }

      if (path === '/push') {
        const schoolKey = req.headers.get('X-School-Key') || '';
        await routeToDb(env, req);
        const sk = await skOf(schoolKey);
        const body: any = await req.json();
        const deviceId = body.deviceId || (req.headers.get('X-Device-Id') ?? '');
        if (!deviceId) throw new Error('Falta deviceId');
        const data: Record<string, any[]> = body.data || {};
        const deletions: { tabla: string; pk: any[] }[] = body.deletions || [];

        const statements: { sql: string; params: any[] }[] = [];
        const stats: Record<string, number> = {};

        const serverNow = nowSqlite();
        for (const [table, rows] of Object.entries(data)) {
          if (!VALID_TABLES.has(table) || !Array.isArray(rows) || rows.length === 0) continue;
          const def = TABLES[table];
          // Las tablas que canonizan la FK gastan 2 params extra por fila: el
          // subquery que re-escribe el id local del emisor al id canónico de la
          // nube.
          const extraParams = CANONIZA_ESTUDIANTE.has(table) ? 2 : 0;
          const chunkSize = Math.max(1, Math.floor(90 / (def.cols.length + 3 + extraParams)));
          for (let i = 0; i < rows.length; i += chunkSize) {
            const chunk = rows.slice(i, i + chunkSize);
            statements.push(buildUpsert(table, chunk, deviceId, serverNow, sk));
          }
          stats[table] = rows.length;
        }

        let delCount = 0;
        for (const del of deletions) {
          if (!VALID_TABLES.has(del.tabla)) continue;
          const def = TABLES[del.tabla];
          const delCols = DELETE_KEY[del.tabla] || def.pk;
          const w = delCols.map((c, i) => `${c} = ?${i + 1}`).join(' AND ');
          const tsSql = `INSERT INTO sync_tombstone (tabla, pk, updated_at, device_id, sk)
VALUES (?1, ?2, ?3, ?4, ?5)
ON CONFLICT(tabla, pk, sk) DO UPDATE SET updated_at = excluded.updated_at, device_id = excluded.device_id`;
          statements.push({ sql: tsSql, params: [del.tabla, JSON.stringify(del.pk), serverNow, deviceId, sk] });
          if (del.tabla === 'asistencia') {
            // pk = [codigo, fecha] en los clientes nuevos; [id, fecha] en los
            // tombstones escritos por versiones anteriores. El `codigo` identifica
            // al alumno en TODOS los dispositivos; el id solo en el que escribió
            // la fila (borrar por id ajeno mata la asistencia de otro alumno).
            const [primero, fecha] = del.pk;
            const deleteSql = typeof primero === 'number'
              ? `DELETE FROM asistencia WHERE estudiante_id = ?1 AND fecha = ?2 AND sk = ?3`
              : `DELETE FROM asistencia WHERE sk = ?3 AND fecha = ?2
   AND estudiante_id IN (SELECT id FROM estudiante WHERE sk = ?3 AND codigo = ?1)`;
            statements.push({ sql: deleteSql, params: [primero, fecha, sk] });
            delCount++;
            continue;
          }
          // Delete acotado al namespace del usuario
          statements.push({ sql: `DELETE FROM ${del.tabla} WHERE ${w} AND sk = ?${delCols.length + 1}`, params: [...del.pk, sk] });
          delCount++;
        }

        let realChanges = 0;
        let rowsRead = 0;
        for (let i = 0; i < statements.length; i += BATCH_STMT) {
          const batchRes = await batchExec(env.DB, statements.slice(i, i + BATCH_STMT));
          realChanges += batchRes.reduce((a, b) => a + b.changes, 0);
          rowsRead += batchRes.reduce((a, b) => a + b.rowsRead, 0);
        }
        console.log(`[push] device=${deviceId.slice(0, 8)} rows_read=${rowsRead} enviadas=${Object.values(stats).reduce((a, b) => a + b, 0)} cambiosReales=${realChanges} del=${delCount}`);

        const appliedTables = Object.keys(stats);
        if ((realChanges > 0 || delCount > 0) && schoolKey && env.SYNC_HUB) {
          try {
            const id = env.SYNC_HUB.idFromName(schoolKey);
            const stub = env.SYNC_HUB.get(id);
            const bc = await stub.fetch('https://sync-hub/broadcast', {
              method: 'POST',
              body: JSON.stringify({ from: deviceId }),
            });
            console.log(`[push] broadcast -> ${await bc.text()}`);
          } catch (e) {
            console.error('[WS] broadcast falló:', e);
          }
        } else {
          console.log('[push] sin cambios reales; no se difunde');
        }

        return json({ ok: true, applied: stats, deletionsApplied: delCount });
      }

      if (path === '/pull') {
        const schoolKey = req.headers.get('X-School-Key') || '';
        await routeToDb(env, req);
        const sk = await skOf(schoolKey);
        const body: any = await req.json();
        const since = body.since || '1970-01-01 00:00:00';
        const deviceId: string = body.deviceId || '';

        // Solo filas DEL PROPIO namespace (aislamiento por usuario),
        // excluyendo las escritas por este mismo dispositivo.
        //
        // Las tablas de `CODIGO_JOIN` salen además con el `codigo` de su alumno:
        // es la única forma de que el dispositivo destino la reconcilie con SU id
        // local (o de que descarte la fila si el id apunta a otra alumna).
        const statements = Object.keys(TABLES).map((table) => ({
          sql: pullSelect(table),
          params: [sk, since, deviceId],
        }));
        statements.push({
          sql: `SELECT tabla, pk, updated_at, device_id FROM sync_tombstone WHERE sk = ?1 AND updated_at > ?2 AND IFNULL(device_id, '') != ?3`,
          params: [sk, since, deviceId],
        });
        const results = await batchExec(env.DB, statements);
        const rowsRead = results.reduce((total, result) => total + result.rowsRead, 0);
        const returnedRows = results
          .slice(0, Object.keys(TABLES).length)
          .reduce((total, result) => total + result.results.length, 0);
        const readByTable = Object.fromEntries(
          [...Object.keys(TABLES), 'sync_tombstone'].map((table, index) => [table, results[index].rowsRead]),
        );
        console.log(
          `[pull] device=${deviceId.slice(0, 8)} since=${since} rows_read=${rowsRead} rows_returned=${returnedRows} reads_by_table=${JSON.stringify(readByTable)} tombstones=${results[results.length - 1]?.results.length ?? 0}`,
        );

        const rows: Record<string, any[]> = {};
        Object.keys(TABLES).forEach((table, i) => {
          const def = TABLES[table];
          // Columnas del protocolo que no se guardan, sino que se calculan en
          // el SELECT (p. ej. el `codigo` del alumno de una asistencia).
          const extra = CODIGO_JOIN[table] ? ['estudiante_codigo'] : [];
          rows[table] = (results[i].results || []).map((r: any) => {
            const o: Record<string, any> = {};
            for (const c of [...def.cols, ...extra]) o[c] = r[c];
            return o;
          });
        });
        const tombstones = results[Object.keys(TABLES).length].results || [];
        const deleted = tombstones.map((t: any) => ({
          tabla: t.tabla,
          pk: JSON.parse(t.pk),
          updated_at: t.updated_at,
          device_id: t.device_id,
        }));

        return json({ ok: true, rows, deleted, serverTime: nowSqlite() });
      }

      if (path === '/ids') {
        await routeToDb(env, req);
        const body: any = await req.json();
        const blocks: Record<string, { start: number; end: number }> = {};

        const tablesNeeded = Object.entries(body.blocks || {}).filter(([t]) => VALID_TABLES.has(t));
        const statements = tablesNeeded.map(([table, count]) => ({
          sql: `INSERT INTO sync_metadata (key, value) VALUES (?1, ?2)
ON CONFLICT(key) DO UPDATE SET value = value + ?2
RETURNING value`,
          params: [`id:${table}`, Math.max(1, Math.floor(Number(count) || 1))],
        }));
        const results = await batchExec(env.DB, statements);

        tablesNeeded.forEach(([table, count], i) => {
          const n = Math.max(1, Math.floor(Number(count) || 1));
          const newVal = Number(results[i].results[0]?.value) || n;
          blocks[table] = { start: newVal - n + 1, end: newVal };
        });

        return json({ ok: true, blocks });
      }

      return json({ error: 'Ruta no encontrada' }, 404);
    } catch (e: any) {
      return json({ ok: false, error: e?.message || String(e) }, 400);
    }
}

export default {
  async fetch(req: Request, env: Env, _ctx: ExecutionContext): Promise<Response> {
    // Preflight CORS (fetch del WebView hacia /auth y /admin/*)
    if (req.method === 'OPTIONS') {
      return new Response(null, { status: 204, headers: CORS_HEADERS });
    }
    const res = await route(req, env);
    // Adjuntar cabeceras CORS a TODAS las respuestas
    const out = new Response(res.body, res);
    for (const [k, v] of Object.entries(CORS_HEADERS)) out.headers.set(k, v);
    return out;
  },
};
