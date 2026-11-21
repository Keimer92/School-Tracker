// Importación de instrumentos desde Excel (.xlsx / .xls).
//
// Lee una hoja y la convierte en `PlantillaGrid`. La lectura NO adivina el
// significado de las celdas: eso lo decide el usuario con una tabla de roles
// por columna (ver `RolColumna`). Un import silencioso que adivina mal se
// descubre al imprimir 30 boletas, así que el mapeo es siempre explícito.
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

/** Texto visible de una celda de SheetJS (usa el formateado si existe). */
function textoDeCelda(cell: { w?: string; v?: unknown } | undefined): string {
  if (!cell) return '';
  if (typeof cell.w === 'string') return cell.w.replace(/\r\n/g, '\n').trim();
  const v = cell.v;
  if (v === null || v === undefined) return '';
  if (v instanceof Date) return v.toLocaleDateString();
  return String(v).replace(/\r\n/g, '\n').trim();
}

const RE_FILA_EST =
  /^(estudiante|estudiantes|nombre|nombres|alumno|alumnos|student|students|nombre del estudiante|nombre completo|apellidos y nombres)$/;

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
      return { nombre, filas: 0, cols: 0, celdas: {}, encabezados: [], filaEstudiantes: -1, filaCabecera: -1, merges: 0 };
    }
    const { ws, r } = info;
    const filas = r.e.r - r.s.r + 1;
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

    // La fila que dice «Estudiante» es el ENCABEZADO: la fila de estudiantes es
    // la primera de debajo cuya celda de nombre está vacía (o ya es un token,
    // como en un archivo exportado por la app). Si no hay ninguna, se usa la
    // siguiente al encabezado.
    let filaCabecera = -1;
    let colEst = -1;
    for (let rr = 0; rr < filas && filaCabecera < 0; rr++) {
      for (let cc = 0; cc < cols; cc++) {
        const cel = celdas[`${rr}:${cc}`];
        if (cel && RE_FILA_EST.test(norm(cel.v))) { filaCabecera = rr; colEst = cc; break; }
      }
    }
    let filaEstudiantes = -1;
    if (filaCabecera >= 0) {
      // 1) Fila con token en la columna del nombre: archivo exportado por la app.
      for (let rr = filaCabecera + 1; rr < filas; rr++) {
        const v = (celdas[`${rr}:${colEst}`]?.v ?? '').trim();
        if (/^\{[A-Z0-9_]+\}$/.test(v)) { filaEstudiantes = rr; break; }
      }
      // 2) Fila con el nombre vacío y un merge vacío que EMPIEZA en ella: es la
      //    fila de la nota por criterio ({LETRA_k}), que va debajo del nivel.
      if (filaEstudiantes < 0) {
        for (let rr = filaCabecera + 1; rr < filas; rr++) {
          if ((celdas[`${rr}:${colEst}`]?.v ?? '') !== '') continue;
          const mergeVacio = Object.entries(celdas).some(([k, cel]) => {
            const [r0, c0] = k.split(':').map(Number);
            return r0 === rr && c0 !== colEst && !cel.v && (cel.cs ?? 1) > 1;
          });
          if (mergeVacio) { filaEstudiantes = rr; break; }
        }
      }
      // 3) Sin pistas: la fila siguiente al encabezado.
      if (filaEstudiantes < 0 && filaCabecera + 1 < filas) filaEstudiantes = filaCabecera + 1;
    }

    // Encabezado por columna: la celda no vacía MÁS CERCANA por encima de la
    // fila de estudiantes (de abajo hacia arriba), para que el título del
    // documento —que suele estar fusionado a todo lo ancho— no tape los
    // encabezados reales. Un merge propaga su texto a las columnas que cubre:
    // «Criterio 1» sobre 4 columnas de nivel.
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

    return { nombre, filas, cols, celdas, encabezados, filaEstudiantes, filaCabecera, merges: merges.length };
  }

  return { hojas, leer };
}

/**
 * Roles propuestos a partir de los encabezados. Todo lo dudoso queda como
 * `texto` y el usuario lo corrige en la tabla de mapeo.
 */
export function detectarRoles(h: HojaCruda): RolColumna[] {
  const roles: RolColumna[] = h.encabezados.map((txt) => {
    const t = norm(txt);
    if (!t) return 'texto';
    if (/^(aa|as|af|ai)$/.test(t)) return `nivel:${t.toUpperCase()}` as RolColumna;
    if (/^(n|nº|no|no\.|#|num|nro|numero)$/.test(t)) return 'num';
    if (/^(estudiante|estudiantes|nombre|alumno|alumnos|student|nombre completo)$/.test(t)) return 'est';
    if (/^(valoracion|valoraciones|rating)$/.test(t)) return 'val';
    if (/^(nota final|nf)$/.test(t)) return 'nf';
    if (/^total( del indicador)?$/.test(t)) return 'total';
    return 'texto';
  });

  // TC / Pts: se numeran por orden de aparición (1..3).
  let tc = 0;
  for (let i = 0; i < roles.length; i++) {
    const t = norm(h.encabezados[i]);
    if (roles[i] === 'texto' && /^(tc|pts|puntos|puntaje|total criterio|total crit)$/.test(t)) {
      tc += 1;
      if (tc <= 3) roles[i] = `tc:${tc}` as RolColumna;
    }
  }

  // Nota del criterio: la celda VACÍA de la fila de estudiantes que abarca un
  // grupo de columnas de nivel es la nota de ese criterio (layout estándar).
  if (h.filaEstudiantes >= 0) {
    let grupo = 0;
    for (let c = 0; c < h.cols; c++) {
      if (!String(roles[c]).startsWith('nivel:')) continue;
      let fin = c;
      while (fin + 1 < h.cols && String(roles[fin + 1]).startsWith('nivel:')) fin += 1;
      grupo += 1;
      const ancho = fin - c + 1;
      const cel = h.celdas[`${h.filaEstudiantes}:${c}`];
      if (grupo <= 3 && (!cel || (!cel.v && (cel.cs ?? 1) === ancho))) {
        roles[c] = `letra:${grupo}` as RolColumna;
      }
      c = fin;
    }
  }

  return roles;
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
      const nivel = /^(AA|AS|AF|AI)$/.exec(v.trim())?.[1];
      if (rol.startsWith('nivel:')) {
        // Los niveles SÍ se vuelven token en todas las filas: es lo que
        // permite que el renderizador elimine la columna {AI} en cualitativo.
        v = `{${rol.slice(6)}}`;
      } else if (nivel) {
        // Una celda que dice exactamente AA/AS/AF/AI es un nivel aunque su
        // columna tenga otro rol (p. ej. «Nota criterio 1» en la fila de
        // estudiantes): se imprime igual y conserva el colapso del AI.
        v = `{${nivel}}`;
      } else if (rr === filaEst) {
        const tk = tokenDeRol(rol);
        if (tk) v = tk;
        else if (opts.vaciarFila) v = '';
      }

      const salida: GridCelda = { v };
      if (cubiertas.length > 1) salida.cs = cubiertas.length;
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
      if (!celdas[clave]) celdas[clave] = { v: tk };
    });
  }

  return {
    filas: totalFilas,
    cols: Math.max(1, conservadas.length),
    filaEstudiantes: filaEstOut,
    celdas,
  };
}
