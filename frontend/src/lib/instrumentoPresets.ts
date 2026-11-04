import type { InstrumentoTipo } from './instrumentosPdf';
import {
  gridPresetChecklist,
  instrumentLabels,
  instrumentLanguage,
  templateFitsSubject,
  type GridCelda,
  type InstrumentLanguage,
  type PlantillaDefinicion,
  type PlantillaGrid,
} from './instrumentoPlantilla';

/**
 * Built-in instrument presets.
 *
 * They are READ-ONLY on purpose: none of them is written to
 * `instrumento_plantilla`, so they never travel through the D1 sync and cannot
 * collide with (or overwrite) a user template on another device. Only a code
 * change can modify them.
 *
 * They are GLOBAL by design (`subject: ''`): every subject gets the same three
 * instruments. What changes per subject is the LANGUAGE of the document, not
 * which presets exist (see `instrumentLanguage`).
 *
 * Their ids are NEGATIVE sentinels stored in `indicador.plantilla_id`, which is
 * a plain INTEGER column: -1 already means AUTO, so presets start at -2. The
 * ids are identical in both languages, so a saved pointer keeps resolving after
 * the subject (and therefore the language) changes. That choice stays local,
 * like every other per-indicator template choice (`plantilla_id` is not part of
 * the synced column list).
 */

export const INDICADOR_PLANTILLA_AUTO = -1;

export const PRESET_IDS = {
  escala: -2,
  cotejo: -3,
  rubrica: -4,
} as const;

export interface InstrumentoPreset {
  id: number;
  nombre: string;
  tipo: InstrumentoTipo;
  subject: string;
  def: PlantillaDefinicion;
}

/**
 * Compact checklist: one column per criterion holding the student's mark, plus
 * the indicator total. Two rows (header + expanding student row) keep the
 * printed sheet readable on a phone.
 */
export function gridPresetCotejo(lang: InstrumentLanguage = 'es'): PlantillaGrid {
  const L = instrumentLabels(lang);
  const celdas: Record<string, GridCelda> = {
    '0:0': { v: L.number },
    '0:1': { v: L.student },
    '0:5': { v: L.total },
    '1:0': { v: '{N}' },
    '1:1': { v: '{ESTUDIANTE}' },
    '1:5': { v: '{TOTAL}' },
  };
  for (let k = 0; k < 3; k++) {
    celdas[`0:${2 + k}`] = { v: `{CRIT_${k + 1}}` };
    celdas[`1:${2 + k}`] = { v: `{LETRA_${k + 1}}` };
  }
  return { filas: 2, cols: 6, filaEstudiantes: 1, celdas };
}

/**
 * Rubric: each criterion spans its four performance levels plus its earned
 * points. The student's mark is a merged band across the four levels, because
 * the renderer cannot tick a single level.
 */
export function gridPresetRubrica(lang: InstrumentLanguage = 'es'): PlantillaGrid {
  const L = instrumentLabels(lang);
  const celdas: Record<string, GridCelda> = {
    '0:0': { v: L.number, rs: 2 },
    '0:1': { v: L.student, rs: 2 },
    '0:17': { v: L.total, rs: 2 },
    '2:0': { v: '{N}' },
    '2:1': { v: '{ESTUDIANTE}' },
    '2:17': { v: '{TOTAL}' },
  };
  for (let k = 0; k < 3; k++) {
    const base = 2 + k * 5;
    celdas[`0:${base}`] = { v: `{CRIT_${k + 1}}`, cs: 5 };
    L.levels.forEach((n, i) => { celdas[`1:${base + i}`] = { v: n }; });
    celdas[`1:${base + 4}`] = { v: L.score };
    celdas[`2:${base}`] = { v: `{LETRA_${k + 1}}`, cs: 4 };
    celdas[`2:${base + 4}`] = { v: `{TC_${k + 1}}` };
  }
  return { filas: 3, cols: 18, filaEstudiantes: 2, celdas };
}

function baseDef(grid: PlantillaGrid, titulo: string, textoIntro: string): PlantillaDefinicion {
  return {
    titulo,
    textoIntro,
    leyenda: '',
    mostrarPuntajeCriterios: true,
    colFinal: 'total',
    orientacion: 'horizontal',
    subject: '',
    grid,
  };
}

const GRID_BY_TIPO: Record<InstrumentoTipo, (lang: InstrumentLanguage) => PlantillaGrid> = {
  escala: gridPresetChecklist,
  cotejo: gridPresetCotejo,
  rubrica: gridPresetRubrica,
};

/**
 * The three presets in the given document language: title, intro and grid
 * wording all come from `instrumentLabels`, so an English subject is assessed
 * on an entirely English sheet.
 */
export function presetsInstrumento(lang: InstrumentLanguage): InstrumentoPreset[] {
  const L = instrumentLabels(lang);
  const tipos: InstrumentoTipo[] = ['escala', 'cotejo', 'rubrica'];
  return tipos.map((tipo) => ({
    id: PRESET_IDS[tipo],
    nombre: L.titles[tipo],
    tipo,
    subject: '',
    def: baseDef(GRID_BY_TIPO[tipo](lang), L.titles[tipo], L.intros[tipo]),
  }));
}

/** Spanish presets (the app default). Prefer `presetsForSubject`. */
export const INSTRUMENTO_PRESETS: InstrumentoPreset[] = presetsInstrumento('es');

/** Preset by id, in the language of `subject` (Spanish when unhandled). */
export function presetById(id: number, subject?: string | null): InstrumentoPreset | null {
  const lista = subject === undefined ? INSTRUMENTO_PRESETS : presetsForSubject(subject);
  return lista.find(p => p.id === id) ?? null;
}

/** Presets offered for the current subject: global, in its document language. */
export function presetsForSubject(subject: string | null | undefined): InstrumentoPreset[] {
  return presetsInstrumento(instrumentLanguage(subject))
    .filter(p => templateFitsSubject(p.subject, subject));
}
