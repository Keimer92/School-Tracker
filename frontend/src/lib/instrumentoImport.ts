// Importación de instrumentos desde Excel (.xlsx / .xls).
//
// Lee una hoja y la convierte en `PlantillaGrid`. La lectura NO adivina el
// significado de las celdas: eso lo decide el usuario con una tabla de roles
// por columna (ver `RolColumna`). Un import silencioso que adivina mal se
// descubre al imprimir 30 boletas, así que el mapeo es siempre explícito.
//
// Los encabezados se reconocen en ESPAÑOL e INGLÉS (la app se usa en los dos
// idiomas): «Estudiante»/«Student», «Criterio»/«Criterion», «Total»,
// «Valoración»/«Rating», «TC»/«Pts»/«Score»…
//
// Reglas del mapeo:
// - Las filas de ENCABEZADO se copian literales (el docente conserva su
//   redacción). La única excepción son las columnas de nivel (`nivel:AA`…):
//   se vuelven `{AA}`… para que el renderizador siga colapsando la columna
//   `{AI}` en contextos cualitativos.
// - Los demás roles solo actúan en la FILA DE ESTUDIANTES, que es la única
//   que se repite por alumno al generar el documento.
// - `omitir` descarta la columna; los merges se recalculan sobre las que
//   quedan.
//
// Lo que NO se conserva: negritas, colores, bordes, anchos de columna, altos
// de fila, imágenes. `PlantillaGrid` es texto + spans y el documento se
// re-renderiza con el diseño de la app.

import type { GridCelda, PlantillaGrid } from './instrumentoPlantilla';

/** Rol de una columna, codificado como string para poder vivir en un select. */
export type RolColumna =
  | 'texto'
  | 'omitir'
  | 'num'
  | 'est'
  | 'total'
  | 'val'
  | 'nf'
  | `nivel:${'AA' | 'AS' | 'AF' | 'AI'}`
  | `letra:${1 | 2 | 3}`
  | `tc:${1 | 2 | 3}`;

export interface HojaCruda {
  nombre: string;
  filas: number;
  cols: number;
  /** Celdas con contenido o con merge (clave "fila:col", 0-based). */
  celdas: Record<string, GridCelda>;
  /** Texto del encabezado de cada columna (para la tabla de mapeo). */
  encabezados: string[];
  /** Encabezado del merge que cubre la columna («C1» sobre AA/AS/AF/AI). */
  padres: string[];
  /** Columna donde EMPIEZA ese merge (la del título del grupo). */
  padreIni: number[];
  /** Ancho del merge que cubre la columna (0 = sin grupo). */
  padreSpan: number[];
  /** Fila detectada como fila de estudiantes (-1 si no se encontró). */
  filaEstudiantes: number;
  /** Fila del encabezado que dice «Estudiante» (-1 si no se encontró). */
  filaCabecera: number;
  merges: number;
}

export interface HojaResumen {
  nombre: string;
  filas: number;
  cols: number;
  merges: number;
}

export interface ExcelAnalizado {
  hojas: HojaResumen[];
  leer: (nombre: string) => HojaCruda;
}

export interface OpcionesGrid {
  filaEstudiantes: number;
  /** Vaciar el texto literal de la fila de estudiantes. */
  vaciarFila: boolean;
  /** Descartar las filas de datos que quedan por debajo de la de estudiantes. */
  recortar: boolean;
  /** Descartar las filas de título que quedan por encima del encabezado. */
  recortarArriba: boolean;
}

const norm = (s: string): string =>
  s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/\s+/g, ' ').trim();

const esToken = (v: string): boolean => /^\{[A-Z0-9_]+\}$/.test(v.trim());

// ── Vocabulario bilingüe de encabezados ──────────────────────────────────────

/** Columna del nombre del alumno. */
const RE_EST =
  /^(estudiante|estudiantes|nombre|nombres|nombre del estudiante|nombre del alumno|nombre y apellidos|apellidos y nombres|nombre completo|alumno|alumnos|student|students|student name|students name|name|full name|last name and name)$/;

/** Número de fila. */
const RE_NUM = /^(n|nº|n°|no|no\.|#|num|nro|numero|number|item|item no)$/;

/** Total del indicador. */
const RE_TOTAL =
  /^(total|total del indicador|total indicador|total del criterio general|indicator total|total indicator|final total|overall total)$/;

/** Valoración final (sigla cualitativa). */
const RE_VAL =
  /^(valoracion|valoracion final|valoracion del indicador|rating|final rating|grade|final grade|qualitative grade|achievement level)$/;

/** Nota final del corte (token {NF}, hoy retirado de los instrumentos). */
const RE_NF = /^(nota final|nf|final note|final mark)$/;

/** Total por criterio (TC / Pts). */
const RE_TC =
  /^(tc|pts|ptos|puntos|puntaje|puntaje obtenido|total criterio|total del criterio|total crit|criterion total|crit total|points|score|score total|points earned)$/;

/**
 * Niveles de la ESCALA del sistema. Se aceptan las siglas y los nombres por
 * defecto (los de la semilla, en los dos idiomas): una columna que dice
 * «Aprendizaje Avanzado» es la columna AA.
 */
const NIVEL_POR_NOMBRE: Record<string, 'AA' | 'AS' | 'AF' | 'AI'> = {
  aa: 'AA',
  'aprendizaje avanzado': 'AA',
  'advanced learning': 'AA',
  as: 'AS',
  'aprendizaje satisfactorio': 'AS',
  'satisfactory learning': 'AS',
  af: 'AF',
  'aprendizaje fundamental': 'AF',
  'fundamental learning': 'AF',
  ai: 'AI',
  'aprendizaje inicial': 'AI',
  'initial learning': 'AI',
};

/**
 * Niveles de una RÚBRICA (los que usa `gridPresetRubrica`). No son tokens de
 * escala —no hay `{SUPERIOR}`—, pero sirven para reconocer la fila de niveles
 * y, con ella, la fila de estudiantes.
 */
const NIVELES_RUBRICA = new Set([
  'superior', 'alto', 'basico', 'bajo', 'high', 'basic', 'low', 'medium',
]);

const nivelDeEscala = (texto: string): 'AA' | 'AS' | 'AF' | 'AI' | null =>
  NIVEL_POR_NOMBRE[norm(texto)] ?? null;

const esCeldaDeNivel = (texto: string): boolean =>
  !!nivelDeEscala(texto) || NIVELES_RUBRICA.has(norm(texto));

/** Texto visible de una celda de SheetJS (usa el formateado si existe). */
function textoDeCelda(cell: { w?: string; v?: unknown } | undefined): string {
  if (!cell) return '';
  if (typeof cell.w === 'string') return cell.w.replace(/\r\n/g, '\n').trim();
  const v = cell.v;
  if (v === null || v === undefined) return '';
  if (v instanceof Date) return v.toLocaleDateString();
  return String(v).replace(/\r\n/g, '\n').trim();
}

/** Abre el libro y devuelve un lector de hojas ya normalizado. */
export async function analizarExcel(bytes: Uint8Array): Promise<ExcelAnalizado> {
  const XLSX = await import('xlsx');
  const wb = XLSX.read(bytes, { type: 'array' });

  const rangoDe = (nombre: string) => {
    const ws = wb.Sheets[nombre];
    const ref = ws?.['!ref'];
    if (!ref) return null;
    return { ws, r: XLSX.utils.decode_range(ref) };
  };

  const hojas: HojaResumen[] = wb.SheetNames.map((nombre) => {
    const info = rangoDe(nombre);
    if (!info) return { nombre, filas: 0, cols: 0, merges: 0 };
    return {
      nombre,
      filas: info.r.e.r - info.r.s.r + 1,
      cols: info.r.e.c - info.r.s.c + 1,
      merges: (info.ws?.['!merges'] ?? []).length,
    };
  });

  function leer(nombre: string): HojaCruda {
    const info = rangoDe(nombre);
    if (!info) {
      return {
        nombre, filas: 0, cols: 0, celdas: {}, encabezados: [], padres: [],
        padreIni: [], padreSpan: [],
        filaEstudiantes: -1, filaCabecera: -1, merges: 0,
      };
    }
    const { ws, r } = info;
    let filas = r.e.r - r.s.r + 1;
    const cols = r.e.c - r.s.c + 1;
    const merges = (ws?.['!merges'] ?? []) as { s: { r: number; c: number }; e: { r: number; c: number } }[];

    const cubiertas = new Set<string>();
    const spans = new Map<string, { cs: number; rs: number }>();
    for (const m of merges) {
      const rr = m.s.r - r.s.r;
      const cc = m.s.c - r.s.c;
      if (rr < 0 || cc < 0 || rr >= filas || cc >= cols) continue;
      const cs = Math.min(m.e.c - m.s.c + 1, cols - cc);
      const rs = Math.min(m.e.r - m.s.r + 1, filas - rr);
      if (cs <= 0 || rs <= 0) continue;
      if (cs > 1 || rs > 1) spans.set(`${rr}:${cc}`, { cs, rs });
      for (let y = 0; y < rs; y++) {
        for (let x = 0; x < cs; x++) if (x || y) cubiertas.add(`${rr + y}:${cc + x}`);
      }
    }

    const celdas: Record<string, GridCelda> = {};
    for (let rr = 0; rr < filas; rr++) {
      for (let cc = 0; cc < cols; cc++) {
        if (cubiertas.has(`${rr}:${cc}`)) continue;
        const cell = ws?.[XLSX.utils.encode_cell({ r: r.s.r + rr, c: r.s.c + cc })];
        const texto = textoDeCelda(cell as { w?: string; v?: unknown } | undefined);
        const span = spans.get(`${rr}:${cc}`);
        if (!texto && !span) continue;
        const cel: GridCelda = { v: texto };
        if (span && span.cs > 1) cel.cs = span.cs;
        if (span && span.rs > 1) cel.rs = span.rs;
        celdas[`${rr}:${cc}`] = cel;
      }
    }

    const textoEn = (rr: number, cc: number): string => (celdas[`${rr}:${cc}`]?.v ?? '').trim();

    // 1) Fila del encabezado «Estudiante / Student». Es el ENCABEZADO, no la
    //    fila de datos: debajo viene la fila que se repite por alumno.
    let filaCabecera = -1;
    let colEst = -1;
    for (let rr = 0; rr < filas && filaCabecera < 0; rr++) {
      for (let cc = 0; cc < cols; cc++) {
        if (RE_EST.test(norm(textoEn(rr, cc)))) { filaCabecera = rr; colEst = cc; break; }
      }
    }

    // 2) Primera fila con un nombre real: acota dónde puede estar la fila de
    //    niveles (si un dato tiene «AA» no es un nivel, es una nota).
    let primeraData = filas;
    if (filaCabecera >= 0) {
      for (let rr = filaCabecera + 1; rr < filas; rr++) {
        const v = textoEn(rr, colEst);
        if (v && !esToken(v)) { primeraData = rr; break; }
      }
    }

    // 3) Fila de niveles: la que tiene al menos dos celdas de nivel (AA/AS/AF/
    //    AI, sus nombres, o Superior/Alto/Básico/Bajo de una rúbrica).
    let filaNiveles = -1;
    for (let rr = Math.max(0, filaCabecera); rr < primeraData; rr++) {
      let cuenta = 0;
      for (let cc = 0; cc < cols; cc++) if (esCeldaDeNivel(textoEn(rr, cc))) cuenta += 1;
      if (cuenta >= 2) { filaNiveles = rr; break; }
    }

    // 4) Fila de estudiantes: la primera bajo el encabezado y la fila de
    //    niveles que (a) ya trae tokens —archivo exportado por la app—,
    //    (b) tiene un merge vacío que empieza en ella —la nota por criterio—
    //    o, en su defecto, (c) la siguiente a esos encabezados.
    const base = Math.max(filaCabecera, filaNiveles);
    let filaEstudiantes = -1;
    if (filaCabecera >= 0) {
      for (let rr = base + 1; rr < filas; rr++) {
        if (esToken(textoEn(rr, colEst))) { filaEstudiantes = rr; break; }
      }
      if (filaEstudiantes < 0) {
        for (let rr = base + 1; rr < filas; rr++) {
          if (textoEn(rr, colEst) !== '') continue;
          const mergeVacio = Object.entries(celdas).some(([k, cel]) => {
            const [r0, c0] = k.split(':').map(Number);
            return r0 === rr && c0 !== colEst && !cel.v && (cel.cs ?? 1) > 1;
          });
          if (mergeVacio) { filaEstudiantes = rr; break; }
        }
      }
      if (filaEstudiantes < 0) {
        // La hoja termina en los encabezados (plantilla sin filas de datos).
        // Se añade una fila vacía al final para que el instrumento tenga su
        // fila repetible: sin ella no habría {ESTUDIANTE}, {LETRA_k} ni {TC_k}
        // y el documento se generaría sin datos.
        filaEstudiantes = base + 1;
        if (filaEstudiantes >= filas) filas = filaEstudiantes + 1;
      }
    }

    // Encabezado por columna: la celda no vacía MÁS CERCANA por encima de la
    // fila de estudiantes (de abajo hacia arriba), para que el título del
    // documento —que suele estar fusionado a todo lo ancho— no tape los
    // encabezados reales.
    const limite = filaEstudiantes > 0 ? filaEstudiantes : filas;
    const encabezados = new Array<string>(cols).fill('');
    for (let rr = limite - 1; rr >= 0; rr--) {
      for (let cc = 0; cc < cols; cc++) {
        const cel = celdas[`${rr}:${cc}`];
        if (!cel || !cel.v || encabezados[cc]) continue;
        encabezados[cc] = cel.v;
        for (let x = 1; x < (cel.cs ?? 1) && cc + x < cols; x++) {
          if (!encabezados[cc + x]) encabezados[cc + x] = cel.v;
        }
      }
    }

    // Merge que cubre la columna («C1» sobre AA/AS/AF/AI): la tabla de mapeo
    // lo muestra como «C1 › AA» para que se entienda de dónde sale la columna.
    // Los merges a todo lo ancho (título y subtítulo del documento) no son
    // agrupadores: se ignoran. Solo cuentan los que están POR ENCIMA de la fila
    // de niveles (el encabezado del grupo), y su ANCHO manda sobre la corrida
    // de celdas de nivel: un grupo puede tener una columna vacía y aun así el
    // merge del encabezado abarca las cinco.
    const padres = new Array<string>(cols).fill('');
    const padreIni = new Array<number>(cols).fill(-1);
    const padreSpan = new Array<number>(cols).fill(0);
    const topePadre = filaNiveles >= 0 ? filaNiveles : limite;
    for (let rr = topePadre - 1; rr >= 0; rr--) {
      for (let cc = 0; cc < cols; cc++) {
        const cel = celdas[`${rr}:${cc}`];
        if (!cel || !cel.v) continue;
        const ancho = cel.cs ?? 1;
        if (ancho < 2 || ancho >= cols) continue;
        for (let x = 0; x < ancho && cc + x < cols; x++) {
          if (padres[cc + x]) continue;
          padres[cc + x] = cel.v;
          padreIni[cc + x] = cc;
          padreSpan[cc + x] = ancho;
        }
      }
    }

    return {
      nombre, filas, cols, celdas, encabezados, padres, padreIni, padreSpan,
      filaEstudiantes, filaCabecera, merges: merges.length,
    };
  }

  return { hojas, leer };
}

/** Rol que sugiere un texto de encabezado (bilingüe). */
function rolDeTexto(texto: string): RolColumna {
  const t = norm(texto);
  if (!t) return 'texto';
  const nivel = nivelDeEscala(t);
  if (nivel) return `nivel:${nivel}`;
  if (RE_NUM.test(t)) return 'num';
  if (RE_EST.test(t)) return 'est';
  if (RE_VAL.test(t)) return 'val';
  if (RE_NF.test(t)) return 'nf';
  if (RE_TC.test(t)) return 'tc:1';
  if (RE_TOTAL.test(t)) return 'total';
  return 'texto';
}

/**
 * ¿La columna tiene una celda de nivel por encima de la fila de estudiantes?
 * Vale tanto la escala del sistema (AA…AI) como los niveles de una rúbrica
 * (Superior/Alto/Básico/Bajo), que no son tokens pero sí delimitan el grupo.
 */
function esColumnaDeNivel(h: HojaCruda, c: number): boolean {
  const hasta = h.filaEstudiantes >= 0 ? h.filaEstudiantes : h.filas;
  for (let rr = 0; rr < hasta; rr++) {
    if (esCeldaDeNivel(h.celdas[`${rr}:${c}`]?.v ?? '')) return true;
  }
  return false;
}

/** Ancho de la corrida de columnas de nivel que empieza en `c`. */
function anchoNivelEn(h: HojaCruda, c: number): number {
  if (!esColumnaDeNivel(h, c)) return 1;
  let fin = c;
  while (fin + 1 < h.cols && esColumnaDeNivel(h, fin + 1)) fin += 1;
  return fin - c + 1;
}

/**
 * Grupo de un criterio: manda el merge del ENCABEZADO («C1» sobre sus
 * columnas). La corrida de celdas de nivel solo se usa cuando la hoja no trae
 * el encabezado fusionado (rúbrica hecha a mano). El ancho del encabezado es
 * el que debe respetar la fila de datos: si no, la tabla queda desalineada y
 * las columnas TC/Total se corren una posición en los criterios siguientes.
 */
export function grupoDe(h: HojaCruda, c: number): { ini: number; ancho: number } {
  const span = h.padreSpan?.[c] ?? 0;
  if (span > 1) return { ini: h.padreIni[c] ?? c, ancho: span };
  return { ini: c, ancho: anchoNivelEn(h, c) };
}

/**
 * Roles propuestos a partir de los encabezados y de las propias celdas.
 * Todo lo dudoso queda como `texto` y el usuario lo corrige en el mapeo.
 */
export function detectarRoles(h: HojaCruda): RolColumna[] {
  const roles: RolColumna[] = h.encabezados.map(rolDeTexto);

  // El nivel manda sobre el encabezado: si la columna tiene una celda que es
  // exactamente AA/AS/AF/AI por encima de la fila de estudiantes, es un nivel
  // aunque su encabezado sea «C1» (un merge sobre las cuatro columnas).
  if (h.filaEstudiantes >= 0) {
    for (let c = 0; c < h.cols; c++) {
      if (String(roles[c]).startsWith('nivel:') || String(roles[c]).startsWith('letra:')) continue;
      for (let rr = h.filaEstudiantes - 1; rr >= 0; rr--) {
        const nivel = nivelDeEscala(h.celdas[`${rr}:${c}`]?.v ?? '');
        if (nivel) { roles[c] = `nivel:${nivel}`; break; }
      }
    }
  }

  // SOBRANTE de un grupo: el encabezado fusionado abarca N columnas pero la
  // corrida de celdas de nivel sigue una más (p. ej. «C2» cubre H:K y la
  // quinta celda «AI» cae suelta en L). Esa celda no pertenece al criterio y
  // descuadraba la fila entera, así que se propone omitir. Solo se toca lo que
  // queda DENTRO de un grupo fusionado: una rúbrica sin merges conserva todos
  // sus niveles, y un merge de título (que no cubre niveles) no borra nada.
  for (let c = 0; c < h.cols; c++) {
    if (!esColumnaDeNivel(h, c)) continue;
    const span = h.padreSpan[c] ?? 0;
    const run = anchoNivelEn(h, c);
    if (span > 1 && run > span) {
      for (let x = c + span; x < c + run && x < h.cols; x++) {
        if (esColumnaDeNivel(h, x)) roles[x] = 'omitir';
      }
    }
    c += run - 1;
  }

  // Nada válido vive a la derecha de la columna Total: una celda de nivel
  // suelta ahí (resto de una leyenda o de una columna ya borrada) no es un
  // criterio y se descarta. El usuario puede devolverle un rol en el paso 2.
  const iTotal = roles.lastIndexOf('total');
  if (iTotal >= 0) {
    for (let c = iTotal + 1; c < roles.length; c++) {
      if (String(roles[c]).startsWith('nivel:')) roles[c] = 'omitir';
    }
  }

  // TC / Pts: se numeran por orden de aparición (1..3).
  let tc = 0;
  for (let i = 0; i < roles.length; i++) {
    if (roles[i] !== 'tc:1') continue;
    tc += 1;
    roles[i] = tc <= 3 ? (`tc:${tc}` as RolColumna) : 'texto';
  }

  // La NOTA del criterio no se asigna a ninguna columna: el Excel solo trae
  // los niveles (AA/AS/AF/AI) y la nota es una celda que se genera abarcando
  // el grupo entero (ver `construirGrid`). Robar la columna AA para poner ahí
  // la nota haría que el mapeo mostrara «Criterion score» donde el docente
  // escribió «AA», que es justo lo que no debe pasar.
  return roles;
}

/**
 * Número de grupo de niveles de cada columna (1..3; 0 = no es un grupo).
 * Sirve para la tabla del paso 2 (fila sintética de la nota) y para saber
 * dónde va cada `{LETRA_k}`.
 */
export function gruposDeNiveles(h: HojaCruda, roles: RolColumna[]): number[] {
  const out = new Array<number>(h.cols).fill(0);
  let n = 0;
  for (let c = 0; c < h.cols; c++) {
    if (roles[c] === 'omitir') continue;
    if (!esColumnaDeNivel(h, c)) continue;
    const { ancho } = grupoDe(h, c);
    n += 1;
    for (let x = c; x < c + ancho && x < h.cols; x++) out[x] = n;
    c += ancho - 1;
  }
  return out;
}

/** Token que aporta cada rol en la fila de estudiantes ('' = ninguno). */
function tokenDeRol(rol: RolColumna): string {
  if (rol === 'num') return '{N}';
  if (rol === 'est') return '{ESTUDIANTE}';
  if (rol === 'total') return '{TOTAL}';
  if (rol === 'val') return '{VALORACION}';
  if (rol === 'nf') return '{NF}';
  if (rol.startsWith('letra:')) return `{LETRA_${rol.slice(6)}}`;
  if (rol.startsWith('tc:')) return `{TC_${rol.slice(3)}}`;
  return '';
}

/** Hoja cruda + roles + opciones → cuadrícula del constructor. */
export function construirGrid(h: HojaCruda, roles: RolColumna[], opts: OpcionesGrid): PlantillaGrid {
  const filaEst = opts.filaEstudiantes;
  const desde = opts.recortarArriba && h.filaCabecera >= 0 ? h.filaCabecera : 0;
  const limite = opts.recortar && filaEst >= 0 ? filaEst + 1 : h.filas;
  const totalFilas = Math.max(1, limite - desde);

  const conservadas: number[] = [];
  roles.forEach((rol, i) => { if (rol !== 'omitir') conservadas.push(i); });
  const nuevoIdx = new Map<number, number>();
  conservadas.forEach((c, i) => nuevoIdx.set(c, i));

  const celdas: Record<string, GridCelda> = {};
  const filasOrigen = [...new Set(Object.keys(h.celdas).map(k => Number(k.split(':')[0])))];

  for (const rr of filasOrigen) {
    if (rr < desde || rr >= limite) continue;
    for (const [k, cel] of Object.entries(h.celdas)) {
      const [r0, c0] = k.split(':').map(Number);
      if (r0 !== rr) continue;
      const cubiertas: number[] = [];
      for (let c = c0; c < c0 + (cel.cs ?? 1) && c < h.cols; c++) {
        if (nuevoIdx.has(c)) cubiertas.push(c);
      }
      if (cubiertas.length === 0) continue;

      const rol = roles[c0] ?? 'texto';
      let v = cel.v ?? '';
      // El nivel se reconoce por el TEXTO de la celda, nunca por el rol de la
      // columna: el encabezado «C1» vive en la misma columna que el nivel «AA»
      // (el merge del grupo empieza ahí), y convertirlo en {AA} borraría el
      // nombre del criterio y dejaría el grupo sin título.
      const nivel = nivelDeEscala(v);
      if (nivel) {
        // Una celda que dice AA/AS/AF/AI (o el nombre del nivel) se vuelve
        // token en TODAS las filas: es lo que permite que el renderizador
        // elimine la columna {AI} en contextos cualitativos.
        v = `{${nivel}}`;
      } else if (rr === filaEst) {
        const tk = tokenDeRol(rol);
        if (tk) v = tk;
        else if (opts.vaciarFila) v = '';
      }

      const salida: GridCelda = { v };
      if (cubiertas.length > 1) salida.cs = cubiertas.length;
      // La nota del criterio abarca SIEMPRE todo el grupo, aunque en el Excel
      // original la celda estuviera suelta: una sola letra no puede repartirse
      // entre las columnas de nivel. El ancho lo fija el encabezado del grupo.
      if (rr === filaEst && rol.startsWith('letra:')) {
        const ancho = grupoDe(h, c0).ancho;
        if (ancho > 1) {
          const libre = Array.from({ length: ancho - 1 }, (_, i) => c0 + 1 + i)
            .every(x => x >= h.cols || !h.celdas[`${rr}:${x}`]);
          let n = 0;
          for (let c = c0; c < c0 + ancho && c < h.cols; c++) if (nuevoIdx.has(c)) n += 1;
          if (libre && n > 1) salida.cs = n;
        }
      }
      if ((cel.rs ?? 1) > 1) {
        const rs = Math.min(cel.rs as number, limite - rr);
        if (rs > 1) salida.rs = rs;
      }
      celdas[`${rr - desde}:${nuevoIdx.get(c0) as number}`] = salida;
    }
  }

  const filaEstOut = filaEst >= desde && filaEst < limite ? filaEst - desde : -1;

  // Tokens de la fila de estudiantes que no tenían celda propia (columna
  // vacía sin merge): se crean para que el dato no se pierda al generar.
  if (filaEstOut >= 0) {
    roles.forEach((rol, c) => {
      const tk = tokenDeRol(rol);
      if (!tk) return;
      const idx = nuevoIdx.get(c);
      if (idx === undefined) return;
      const clave = `${filaEstOut}:${idx}`;
      if (celdas[clave]) return;
      const cel: GridCelda = { v: tk };
      if (rol.startsWith('letra:')) {
        const ancho = grupoDe(h, c).ancho;
        const libre = Array.from({ length: ancho - 1 }, (_, i) => c + 1 + i)
          .every(x => x >= h.cols || !h.celdas[`${filaEst}:${x}`]);
        let n = 0;
        for (let x = c; x < c + ancho && x < h.cols; x++) if (nuevoIdx.has(x)) n += 1;
        if (libre && n > 1) cel.cs = n;
      }
      celdas[clave] = cel;
    });
  }

  // NOTA del criterio: no es una columna del Excel. Se genera una sola celda
  // {LETRA_k} por grupo de niveles, abarcando todo el grupo (una letra no se
  // reparte entre AA/AS/AF/AI). No se crea si el docente ya marcó una columna
  // como nota en el paso 2.
  if (filaEstOut >= 0 && !roles.some(r => String(r).startsWith('letra:'))) {
    const grupos = gruposDeNiveles(h, roles);
    for (let c = 0; c < h.cols; c++) {
      const g = grupos[c];
      if (!g || g > 3) continue;
      if (c > 0 && grupos[c - 1] === g) continue; // solo el inicio del grupo
      const idx = nuevoIdx.get(c);
      if (idx === undefined) continue;
      const clave = `${filaEstOut}:${idx}`;
      if (celdas[clave]) continue;
      const ancho = grupoDe(h, c).ancho;
      let n = 0;
      for (let x = c; x < c + ancho && x < h.cols; x++) if (nuevoIdx.has(x)) n += 1;
      const cel: GridCelda = { v: `{LETRA_${g}}` };
      if (n > 1) cel.cs = n;
      celdas[clave] = cel;
    }
  }

  return {
    filas: totalFilas,
    cols: Math.max(1, conservadas.length),
    filaEstudiantes: filaEstOut,
    celdas,
  };
}
