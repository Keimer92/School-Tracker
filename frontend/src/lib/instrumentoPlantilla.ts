// Plantillas de instrumentos de evaluación (constructor visual).
//
// La definición vive en la BD (`instrumento_plantilla`, tabla sincronizable con
// Cloudflare D1), NO en archivos .xlsx de una carpeta del disco: así las
// plantillas viajan entre dispositivos (Windows ↔ Android) con el resto de
// los datos y sobreviven al restore de Drive.
//
// El CRUD visual vive en Configuración (globales/PlantillasConfig.svelte);
// NotasPage SOLO consume: elige la plantilla por tipo y la pasa a los
// generadores de PDF/Excel junto con los datos reales del indicador.
//
// Hay DOS modos de definición:
// - `grid` presente → editor de CUADRÍCULA tipo Excel (celdas fusionables,
//   fila de estudiantes que se expande, tokens {COLEGIO}, {LETRA_1}...).
// - sin `grid` → diseño "rápido" por campos (el primero que hubo; los docs
//   anteriores siguen renderizando igual).
import { bridge } from "./bridge";
import type { InstrumentoTipo } from "./instrumentosPdf";

/** Celda de la cuadrícula. `v` admite texto y tokens. cs/rs = col/rowspan (merge). */
export interface GridCelda {
  v: string;
  cs?: number; // colspan: columnas que abarca
  rs?: number; // rowspan: filas que abarca
}

/** Cuadrícula tipo Excel. `celdas` indexa la celda SUPERIOR-IZQUIERDA de cada
 *  merge con la clave "fila:col" (0-based); las celdas cubiertas no van. */
export interface PlantillaGrid {
  filas: number; // nº de filas de la plantilla
  cols: number; // nº de columnas (sin expandir)
  /** Índice (0-based) de la fila que se expande por estudiante. -1 = ninguna. */
  filaEstudiantes: number;
  celdas: Record<string, GridCelda>;
}

export const TOKEN_FILA = "{ESTUDIANTE}"; // nombre del estudiante
export const TOKEN_NUM = "{N}"; // numeración 1..n
export const TOKEN_VALORACION = "{VALORACION}"; // nota final (letra)
export const TOKEN_LETRA = "{LETRA_"; // prefijo de {LETRA_1}..{LETRA_5}

/** Contexto de datos para reemplazar tokens al generar un documento. */
export interface TokenDatos {
  metaSel: Record<string, string>; // COLEGIO, GRADO, SECCION, ASIGNATURA, CORTE, ANO
  indN: number;
  indDesc: string;
  /** descripciones de criterios (0-based): criterios[0] = criterio 1 */
  criterios: string[];
  /** Contexto CUALITATIVO (grado/asignatura cualitativa): la escala NO incluye
   *  AI (lógica de negocio: AA/AS/AF solamente). {AI} colapsa a vacío. */
  sinAI?: boolean;
  est?: {
    n: number;
    nombre: string;
    /** letras por criterio (0-based), '' sin nota */
    letras: string[];
    valoracion: string;
    /** Total del indicador "pts + sigla" (ej. "17 AS"); '' sin notas. */
    total?: string;
    /** Nota Final del corte "pts + sigla"; '' sin notas. */
    nf?: string;
    /** Total Criterio {TC_k}: pts de cada criterio (0-based), '' sin nota. */
    tcs?: string[];
  };
}

const fechaHoy = (): string => {
  const d = new Date();
  return `${String(d.getDate()).padStart(2, "0")}/${String(d.getMonth() + 1).padStart(2, "0")}/${d.getFullYear()}`;
};

/** Reemplaza los tokens de la plantilla con los datos reales de un indicador
 *  (auth de cabecera, sin estudiante) o de UN estudiante (fila expandida). */
export function resolverTokens(texto: string, d: TokenDatos): string {
  if (!texto) return "";
  let o = texto;
  const m = d.metaSel;
  o = o
    .replace(/\{COLEGIO\}/g, m.COLEGIO ?? "")
    .replace(/\{GRADO\}/g, m.GRADO ?? "")
    .replace(/\{SECCION\}/g, m.SECCION ?? "")
    .replace(/\{ASIGNATURA\}/g, m.ASIGNATURA ?? "")
    .replace(/\{CORTE\}/g, m.CORTE ?? "")
    .replace(/\{ANO\}/g, m.ANO ?? "")
    .replace(/\{FECHA\}/g, fechaHoy())
    .replace(/\{IND_N\}/g, String(d.indN))
    .replace(/\{IND_DESC\}/g, d.indDesc);
  for (let k = 1; k <= 3; k++) {
    const desc = d.criterios[k - 1];
    // Criterio inexistente → el texto se colapsa a vacío (no imprime marcador).
    o = o.replace(new RegExp(`\\{CRIT_${k}\\}`, "g"), desc || `Criterio ${k}`);
  }
  // Tokens de escala: la sigla queda tal cual; AI solo existe en contextos
  // CUANTITATIVOS (grado/asignatura cualitativa → sinAI colapsa a vacío).
  o = o
    .replace(/\{AA\}/g, "AA")
    .replace(/\{AS\}/g, "AS")
    .replace(/\{AF\}/g, "AF")
    .replace(/\{AI\}/g, d.sinAI ? "" : "AI");
  if (d.est) {
    o = o
      .replace(/\{N\}/g, String(d.est.n))
      .replace(/\{ESTUDIANTE\}/g, d.est.nombre)
      .replace(/\{VALORACION\}/g, d.est.valoracion)
      // {TOTAL}: en CUANTITATIVO muestra "pts sigla" (ej. "17 AS"); en
      // CUALITATIVO (grado/asignatura cualitativa) solo la nota cualitativa
      // (la sigla), porque ahí no se manejan puntos.
      .replace(/\{TOTAL\}/g, d.sinAI ? (d.est.valoracion || "") : (d.est.total || ""))
      .replace(/\{NF\}/g, d.est.nf || "");
    for (let k = 1; k <= 3; k++) {
      o = o.replace(new RegExp(`\\{LETRA_${k}\\}`, "g"), d.est.letras[k - 1] ?? "");
      // {TC_k}: Total Criterio (pts de ese criterio, misma fórmula que TC en la
      // tabla de notas).
      o = o.replace(new RegExp(`\\{TC_${k}\\}`, "g"), d.est.tcs?.[k - 1] ?? "");
    }
  } else {
    // Fila de cabecera: la fila de estudiantes no se repite, tokens vacíos.
    o = o
      .replace(/\{N\}/g, "")
      .replace(/\{ESTUDIANTE\}/g, "")
      .replace(/\{VALORACION\}/g, "")
      .replace(/\{TOTAL\}/g, "")
      .replace(/\{NF\}/g, "");
    for (let k = 1; k <= 3; k++) {
      o = o.replace(new RegExp(`\\{LETRA_${k}\\}`, "g"), "");
      o = o.replace(new RegExp(`\\{TC_${k}\\}`, "g"), "");
    }
  }
  return o;
}

/**
 * Colores del sistema para pintar el instrumento (PDF y Excel). Sin esto las
 * celdas salen en negro. `porLetra` mapea la sigla (AA/AS/AF/AI) a su color
 * configurado en Globales → Calificaciones; `sexoM`/`sexoF` son los colores de
 * fuente por sexo del ajuste de Apariencia.
 */
export interface InstrumentoColores {
  porLetra?: Record<string, string>;
  sexoM?: string;
  sexoF?: string;
  /** Escala cualitativa configurada (Globales → Calificaciones): sigla, nombre
   *  y mínimo. La usa la leyenda para reflejar la configuración real. */
  escala?: { id: string; nombre: string; minimo: number }[];
}

const RE_LETRA_NOTA = /(AA|AS|AF|AI)/;

/**
 * Color de una celda de DATOS (fila de estudiantes) siguiendo la convención de
 * la tabla de NotasPage: el nombre va con el color del sexo y una celda con una
 * sigla de nota (letra, TC, total o NF) con el color de esa sigla. `undefined`
 * = sin color (se pinta en negro, como los encabezados).
 */
export function colorDeCelda(
  raw: string,
  texto: string,
  colores: InstrumentoColores | undefined,
  sexo?: string,
): string | undefined {
  if (!colores) return undefined;
  if ((raw || "").trim() === "{ESTUDIANTE}") {
    return sexo === "F" ? colores.sexoF : colores.sexoM;
  }
  const m = (texto || "").toUpperCase().match(RE_LETRA_NOTA);
  if (m && colores.porLetra?.[m[1]]) return colores.porLetra[m[1]];
  return undefined;
}

/**
 * ¿La celda va CENTRADA? Sí para las celdas de datos cortas (Nº, escala,
 * letras, TC, total, NF); el nombre del estudiante y los encabezados van a la
 * izquierda.
 */
const RE_CENTRAR = /^\{(N|LETRA_\d|TC_\d|TOTAL|NF|VALORACION|AA|AS|AF|AI)\}$/;
export function centrarCelda(raw: string): boolean {
  const r = (raw || "").trim();
  // El NOMBRE del estudiante va SIEMPRE a la izquierda: aunque la celda combine
  // {ESTUDIANTE} con otro texto, se lee mucho mejor alineado a la izquierda.
  if (r.includes("{ESTUDIANTE}")) return false;
  return RE_CENTRAR.test(r);
}

/** Set de columnas (una sola col) cuyo texto pelado cumple `test`. */
function columnasPorToken(g: PlantillaGrid, test: (t: string) => boolean): Set<number> {
  const out = new Set<number>();
  for (const [k, cel] of Object.entries(g.celdas)) {
    if ((cel.cs ?? 1) !== 1) continue;
    if (test((cel.v ?? "").trim())) out.add(Number(k.split(":")[1]));
  }
  return out;
}

/** Columnas de la cuadrícula que representan la nota AI de la escala: celdas
 *  cuyo texto pelado es exactamente `{AI}` (o `AI` estático, por plantillas
 *  hechas a mano). Al generar en un contexto cualitativo esas columnas SE
 *  ELIMINAN (el AI no aplica en ese régimen). */
export function columnasAI(g: PlantillaGrid): Set<number> {
  return columnasPorToken(g, t => t === "{AI}" || t === "AI");
}

/** Columnas de DATOS `{TC_k}` (Total Criterio). */
export function columnasTC(g: PlantillaGrid): Set<number> {
  return columnasPorToken(g, t => /^\{TC_\d\}$/.test(t));
}

/**
 * Reparto de columnas para un contexto CUALITATIVO:
 * - `quitar`: columnas que DESAPARECEN de la salida (solo las {AI}: el AI no
 *   aplica en ese régimen).
 * - `separador`: columnas TC que quedan como FRANJA separadora vacía entre
 *   criterios (su contenido no se dibuja).
 *
 * La columna **TOTAL se conserva**: en cualitativo `{TOTAL}` resuelve a la nota
 * cualitativa (la sigla), no a los puntos (ver `resolverTokens`). Por eso cada
 * TC tiene siempre una columna de datos a su derecha (otro criterio o el Total)
 * y todas las TC quedan como franja separadora; si alguna no tuviera datos a la
 * derecha, se eliminaría.
 */
export function columnasCualitativo(
  g: PlantillaGrid,
  cualitativo: boolean,
): { quitar: Set<number>; separador: Set<number> } {
  const quitar = new Set<number>();
  const separador = new Set<number>();
  if (!cualitativo) return { quitar, separador };
  for (const c of columnasAI(g)) quitar.add(c);
  const tc = columnasTC(g);
  for (const c of tc) {
    let tieneDatosDespues = false;
    for (let cc = c + 1; cc < g.cols; cc++) {
      if (quitar.has(cc) || tc.has(cc)) continue; // eliminadas o más TC no cuentan
      tieneDatosDespues = true;
      break;
    }
    if (tieneDatosDespues) separador.add(c);
    else quitar.add(c);
  }
  return { quitar, separador };
}

/** Fecha de hoy como dd/mm/yyyy (los encabezados de los instrumentos). */
export function fechaHoyDDMM(): string {
  const d = new Date();
  return `${String(d.getDate()).padStart(2, "0")}/${String(d.getMonth() + 1).padStart(2, "0")}/${d.getFullYear()}`;
}

/** Escala cualitativa por defecto (espejo de la semilla de la BD). Se usa para
 *  COMPLETAR la configuración real si le falta alguna sigla. */
const ESCALA_POR_DEFECTO = [
  { id: "AA", nombre: "Aprendizaje Avanzado", minimo: 90 },
  { id: "AS", nombre: "Aprendizaje Satisfactorio", minimo: 70 },
  { id: "AF", nombre: "Aprendizaje Fundamental", minimo: 50 },
  { id: "AI", nombre: "Aprendizaje Inicial", minimo: 0 },
];

/**
 * Leyenda de la escala construida con la CONFIGURACIÓN real (Globales →
 * Calificaciones): `SIGLA = nombre (rango)` — p. ej. `AA = Aprendizaje Avanzado
 * (90-100)`. Así un cambio de nombre/sigla/mínimo se refleja en la vista previa
 * y en el PDF/Excel. `sinAI` omite el AI (contexto cualitativo). Los nombres
 * NO se traducen: son datos del usuario (igual que los encabezados de PDF).
 */
export function leyendaEscalaConfig(
  configs: { id: string; nombre: string; minimo: number }[] | undefined,
  sinAI: boolean,
): string {
  const byId = new Map<string, { id: string; nombre: string; minimo: number }>();
  for (const c of configs ?? []) {
    const id = String(c.id ?? "").toUpperCase();
    if (id) byId.set(id, { id, nombre: c.nombre ?? "", minimo: c.minimo ?? 0 });
  }
  for (const d of ESCALA_POR_DEFECTO) if (!byId.has(d.id)) byId.set(d.id, d);
  const orden = sinAI ? ["AA", "AS", "AF"] : ["AA", "AS", "AF", "AI"];
  const partes: string[] = [];
  for (let i = 0; i < orden.length; i++) {
    const c = byId.get(orden[i]);
    if (!c) continue;
    let rango: string;
    if (c.id === "AA") rango = `${c.minimo}-100`;
    else if (c.id === "AI") rango = `<${byId.get("AF")?.minimo ?? 50}`;
    else rango = `${c.minimo}-${(byId.get(orden[i - 1])?.minimo ?? 100) - 1}`;
    partes.push(`${c.id} = ${c.nombre} (${rango})`);
  }
  return partes.join("    ");
}

/**
 * Presentación configurable del modo "rápido" (sin cuadrícula). Todas las
 * claves son opcionales para tolerar JSON viejos/incompletos.
 */
export interface PlantillaDefinicion {
  /** Título grande del documento. '' → usa el título por defecto del tipo. */
  titulo: string;
  /** Texto libre bajo el encabezado (objetivo/instrucciones para el docente). */
  textoIntro: string;
  /** Pie/leyenda de la escala. '' → usa la leyenda estándar (solo tipo escala). */
  leyenda: string;
  /** Muestra "(N pts)" junto a cada criterio en el encabezado. */
  mostrarPuntajeCriterios: boolean;
  /** Columna final de la tabla: Valoración / Total / sin columna final. */
  colFinal: "valoracion" | "total" | "ninguno";
  /** Orientación del PDF: auto (rúbrica vertical, resto horizontal) o forzada. */
  orientacion: "auto" | "horizontal" | "vertical";
  /**
   * Subject this template is scoped to, stored by NAME (e.g. "Ingles").
   * '' = general, offered for every subject. It lives inside the definition
   * JSON, so no SQLite migration or D1 sync change is needed.
   */
  subject: string;
  /** Cuadrícula tipo Excel: si existe, el editor y los generadores la usan. */
  grid?: PlantillaGrid;
}

/** Definición por defecto según el tipo del instrumento. */
export function defaultDefinicion(tipo: InstrumentoTipo = "escala", lang: InstrumentLanguage = 'es'): PlantillaDefinicion {
  return {
    titulo: "",
    textoIntro: "",
    leyenda: "",
    mostrarPuntajeCriterios: true,
    colFinal: "valoracion",
    orientacion: "auto",
    subject: "",
    grid: gridPresetChecklist(lang),
  };
}

/** JSON guardado en BD → PlantillaDefinicion completa (tolera claves faltantes). */
export function parseDefinicion(raw: string | null | undefined): PlantillaDefinicion {
  let obj: Partial<PlantillaDefinicion> = {};
  let valido = true;
  if (raw) {
    try {
      obj = JSON.parse(raw) as Partial<PlantillaDefinicion>;
    } catch {
      valido = false;
    }
  }
  if (!valido) return defaultDefinicion();
  // La cuadrícula de relleno sale en el idioma de la plantilla: un instrumento
  // de inglés nunca puede heredar encabezados en español.
  const base = defaultDefinicion('escala', instrumentLanguage(obj.subject));
  const def = { ...base, ...obj };
  if (def.grid) def.grid = sinColumnaNF(def.grid);
  return def;
}

/** Case/accent-insensitive subject name used for comparisons. */
export function normalizeSubject(s: string | null | undefined): string {
  return (s ?? "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").trim().toLowerCase();
}

/** Names that identify the same subject across renames and devices. */
const SUBJECT_ALIASES: string[][] = [["ingles", "english", "idioma ingles", "idioma english"]];

export function sameSubject(a: string | null | undefined, b: string | null | undefined): boolean {
  const na = normalizeSubject(a);
  const nb = normalizeSubject(b);
  if (!na || !nb) return na === nb;
  if (na === nb) return true;
  return SUBJECT_ALIASES.some(g => g.includes(na) && g.includes(nb));
}

/** A template applies to a subject when it is general ('') or matches it. */
export function templateFitsSubject(
  templateSubject: string | null | undefined,
  currentSubject: string | null | undefined,
): boolean {
  return !normalizeSubject(templateSubject) || sameSubject(templateSubject, currentSubject);
}

/** Subject stored in a saved template ('' for legacy or general rows). */
export function subjectDePlantilla(p: InstrumentoPlantilla): string {
  return parseDefinicion(p.definicion).subject || "";
}

/**
 * Language of the PRINTED document, not of the app.
 *
 * Instrument headers are document text and stay out of the UI i18n on purpose
 * (design rule: never translate PDF/Excel headers). What decides them is the
 * SUBJECT: an English class is assessed on an English sheet even while the app
 * runs in Spanish, because the student has to read it in English. Every other
 * subject keeps Spanish.
 */
export type InstrumentLanguage = 'es' | 'en';

/** The subject aliases that carry an English document (`SUBJECT_ALIASES`). */
export function instrumentLanguage(subject: string | null | undefined): InstrumentLanguage {
  return sameSubject(subject, 'Ingles') ? 'en' : 'es';
}

/** Fixed (non-data) wording of an instrument. */
export interface InstrumentLabels {
  /** Default document title when the template leaves it empty. */
  instrument: string;
  school: string;
  subject: string;
  gradeSection: string;
  year: string;
  date: string;
  term: string;
  indicator: string;
  criteria: string;
  perStudent: string;
  student: string;
  total: string;
  /** Last column when `colFinal` is 'valoracion'. */
  rating: string;
  criterion: string;
  /** Points column of the rubric matrix. */
  score: string;
  /** Row-number header. */
  number: string;
  /** Per-criterion total inside the grid (Spanish "TC"). */
  criterionTotal: string;
  levels: string[];
  titles: Record<InstrumentoTipo, string>;
  /** Intro paragraph offered by the built-in presets. */
  intros: Record<InstrumentoTipo, string>;
}

const LABELS: Record<InstrumentLanguage, InstrumentLabels> = {
  es: {
    instrument: 'Instrumento de Evaluación',
    school: 'Colegio',
    subject: 'Asignatura',
    gradeSection: 'Grado-Sección',
    year: 'Año',
    date: 'Fecha',
    term: 'Corte evaluativo',
    indicator: 'Indicador',
    criteria: 'Criterios',
    perStudent: 'Registro por estudiante',
    student: 'Estudiante',
    total: 'Total',
    rating: 'Valoración',
    criterion: 'Criterio',
    score: 'Puntaje',
    number: 'Nº',
    criterionTotal: 'TC',
    levels: ['Superior (4)', 'Alto (3)', 'Básico (2)', 'Bajo (1)'],
    titles: { escala: 'Escala de Evaluación', cotejo: 'Lista de Cotejo', rubrica: 'Rúbrica' },
    intros: {
      escala: 'Instrumento para registrar el nivel alcanzado (AA/AS/AF/AI) en cada criterio.',
      cotejo: 'Lista de cotejo para marcar el nivel alcanzado en cada criterio y su total.',
      rubrica: 'Rúbrica para valorar cada criterio en cuatro niveles: Superior, Alto, Básico y Bajo.',
    },
  },
  en: {
    instrument: 'Assessment Instrument',
    school: 'School',
    subject: 'Subject',
    gradeSection: 'Grade-Section',
    year: 'School year',
    date: 'Date',
    term: 'Evaluation term',
    indicator: 'Indicator',
    criteria: 'Criteria',
    perStudent: 'Per-student record',
    student: 'Student',
    total: 'Total',
    rating: 'Rating',
    criterion: 'Criterion',
    score: 'Score',
    number: 'No.',
    criterionTotal: 'Pts',
    levels: ['Superior (4)', 'High (3)', 'Basic (2)', 'Low (1)'],
    titles: { escala: 'Rating Scale', cotejo: 'Checklist', rubrica: 'Rubric' },
    intros: {
      escala: 'Instrument to record the level reached (AA/AS/AF/AI) for each criterion.',
      cotejo: 'Checklist to mark the level reached for each criterion and its total.',
      rubrica: 'Rubric to rate each criterion at four levels: Superior, High, Basic and Low.',
    },
  },
};

export function instrumentLabels(lang: InstrumentLanguage): InstrumentLabels {
  return LABELS[lang];
}

/** Labels for the subject being assessed (see `instrumentLanguage`). */
export function labelsForSubject(subject: string | null | undefined): InstrumentLabels {
  return LABELS[instrumentLanguage(subject)];
}

/**
 * Quita la columna NF de plantillas creadas con el preset VIEJO (19 columnas).
 * La Nota Final se retiró de los instrumentos (2026-10) y el preset viejo la
 * tenía como ÚLTIMA columna, así que basta borrar sus celdas y bajar `cols`.
 * Las plantillas hechas a mano que no terminan en NF quedan intactas (para no
 * romper un diseño propio que use {NF} legítimamente).
 */
function sinColumnaNF(grid: PlantillaGrid): PlantillaGrid {
  const ult = grid.cols - 1;
  if (grid.celdas[`0:${ult}`]?.v === "NF" && grid.celdas[`2:${ult}`]?.v === "{NF}") {
    const celdas = { ...grid.celdas };
    delete celdas[`0:${ult}`];
    delete celdas[`2:${ult}`];
    return { ...grid, cols: ult, celdas };
  }
  return grid;
}

/** Cuadrícula inicial estilo "lista de cotejo" — 3 CRITERIOS (regla global:
 *  los indicadores del sistema funcionan SIEMPRE con 3 criterios), cada uno
 *  con su grupo de escala completa AA/AS/AF/AI como tokens. Con la plantilla
 *  en modo cualitativo (grado/sección `cualitativo`, ya contemplado por la
 *  lógica de negocio) el renderizador COLAPSA la columna {AI}: no aplica.
 *
 *  El ENCABEZADO (colegio/grado/corte/indicador) NO va en la cuadrícula: lo
 *  dibuja el generador con la convención estándar de informe/reporte. La
 *  cuadrícula pura es la tabla: Nº · Estudiante · criterios · Valoración. */
export function gridPresetChecklist(lang: InstrumentLanguage = 'es'): PlantillaGrid {
  const L = LABELS[lang];
  const celdas: Record<string, GridCelda> = {
    // Encabezados verticales (span las 2 filas de cabecera), como en la tabla
    // de NotasPage: Nº · Estudiante · [criterios] · TC por criterio · Total.
    // La Nota Final (NF) se retiró de los instrumentos (2026-10).
    "0:0": { v: L.number, rs: 2 },
    "0:1": { v: L.student, rs: 2 },
    "0:17": { v: L.total, rs: 2 },
    // Fila 1: escala dedicada (AA/AS/AF/AI) bajo cada criterio.
    "2:0": { v: "{N}" },
    "2:1": { v: "{ESTUDIANTE}" },
    "2:17": { v: "{TOTAL}" },
  };
  // Por criterio: 4 columnas de escala (AA/AS/AF/AI) + 1 columna TC (Total
  // Criterio, abreviado) — misma convención que la tabla de notas (regla de
  // negocio: máx 3 criterios por indicador, NUNCA van CRIT_4/CRIT_5).
  const ESCALA = ["{AA}", "{AS}", "{AF}", "{AI}"];
  for (let k = 0; k < 3; k++) {
    const base = 2 + k * 5;
    celdas[`0:${base}`] = { v: `{CRIT_${k + 1}}`, cs: 4 };
    // TC abarca las 2 filas de cabecera (su texto ya es la abreviatura).
    celdas[`0:${base + 4}`] = { v: L.criterionTotal, rs: 2 };
    ESCALA.forEach((e, i) => { celdas[`1:${base + i}`] = { v: e }; });
    // Fila 2: letra del estudiante (merge de las 4 cols de escala) + puntos TC.
    celdas[`2:${base}`] = { v: `{LETRA_${k + 1}}`, cs: 4 };
    celdas[`2:${base + 4}`] = { v: `{TC_${k + 1}}` };
  }
  return { filas: 3, cols: 18, filaEstudiantes: 2, celdas };
}

export interface InstrumentoPlantilla {
  id: number;
  /** Correo de la cuenta que la creó; `''` = compartida (sin dueño). */
  propietario: string;
  nombre: string;
  tipo: InstrumentoTipo;
  definicion: string;
  updatedAt?: string;
}

function mappingDesdeBD(p: any): InstrumentoPlantilla | null {
  const tipo = ["cotejo", "escala", "rubrica"].includes(String(p?.tipo)) ? (p.tipo as InstrumentoTipo) : "escala";
  if (!p || typeof p.id !== "number" || !p.nombre) return null;
  return {
    id: p.id,
    propietario: typeof p.propietario === "string" ? p.propietario : "",
    nombre: String(p.nombre),
    tipo,
    definicion: typeof p.definicion === "string" ? p.definicion : "{}",
    updatedAt: p.updatedAt ?? p.updated_at,
  };
}

/**
 * Lista las plantillas del usuario (más las compartidas) o, con `catalogo`,
 * las de los DEMÁS usuarios (para importarlas).
 */
export async function listarInstrumentoPlantillas(
  opts?: { propietario?: string; catalogo?: boolean },
): Promise<InstrumentoPlantilla[]> {
  const rows = await bridge.invoke<any[]>("get_instrumento_plantillas", {
    propietario: opts?.propietario ?? "",
    alcance: opts?.catalogo ? "catalogo" : "mios",
  });
  return (rows || []).map(mappingDesdeBD).filter((p): p is InstrumentoPlantilla => p !== null);
}

/**
 * Guarda (insert o update). Devuelve la fila persistida con su id real, para
 * que la UI refresque sin recargar toda la lista.
 */
export async function guardarInstrumentoPlantilla(
  p: {
    id: number;
    propietario: string;
    nombre: string;
    tipo: InstrumentoTipo;
    definicion: PlantillaDefinicion;
  },
): Promise<InstrumentoPlantilla> {
  const saved = await bridge.invoke<any>("save_instrumento_plantilla", {
    plantilla: {
      id: p.id,
      propietario: p.propietario,
      nombre: p.nombre,
      tipo: p.tipo,
      definicion: JSON.stringify(p.definicion),
    },
  });
  return mappingDesdeBD(saved) ?? { ...p, id: 0, definicion: JSON.stringify(p.definicion) };
}

export async function eliminarInstrumentoPlantilla(id: number): Promise<void> {
  await bridge.invoke("delete_instrumento_plantilla", { id });
}
