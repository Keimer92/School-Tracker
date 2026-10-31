import type { InstrumentoTipo } from './instrumentosPdf';
import {
  gridPresetChecklist,
  templateFitsSubject,
  type GridCelda,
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
 * Their ids are NEGATIVE sentinels stored in `indicador.plantilla_id`, which is
 * a plain INTEGER column: -1 already means AUTO, so presets start at -2. That
 * choice stays local, like every other per-indicator template choice
 * (`plantilla_id` is not part of the synced column list).
 */

export const PRESET_SUBJECT = 'Ingles';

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
export function gridPresetCotejo(): PlantillaGrid {
  const celdas: Record<string, GridCelda> = {
    '0:0': { v: 'Nº' },
    '0:1': { v: 'Estudiante' },
    '0:5': { v: 'Total' },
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
 * Rubric: each criterion spans its four performance levels (same labels as the
 * quick-mode rubric) plus its earned points. The student's mark is a merged
 * band across the four levels, because the renderer cannot tick a single level.
 */
export function gridPresetRubrica(): PlantillaGrid {
  const celdas: Record<string, GridCelda> = {
    '0:0': { v: 'Nº', rs: 2 },
    '0:1': { v: 'Estudiante', rs: 2 },
    '0:17': { v: 'Total', rs: 2 },
    '2:0': { v: '{N}' },
    '2:1': { v: '{ESTUDIANTE}' },
    '2:17': { v: '{TOTAL}' },
  };
  const NIVELES = ['Superior (4)', 'Alto (3)', 'Básico (2)', 'Bajo (1)'];
  for (let k = 0; k < 3; k++) {
    const base = 2 + k * 5;
    celdas[`0:${base}`] = { v: `{CRIT_${k + 1}}`, cs: 5 };
    NIVELES.forEach((n, i) => { celdas[`1:${base + i}`] = { v: n }; });
    celdas[`1:${base + 4}`] = { v: 'Puntaje' };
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
    subject: PRESET_SUBJECT,
    grid,
  };
}

/** The three presets, built once. Consumers only read them. */
export const INSTRUMENTO_PRESETS: InstrumentoPreset[] = [
  {
    id: PRESET_IDS.escala,
    nombre: 'Escala de Evaluación · Inglés',
    tipo: 'escala',
    subject: PRESET_SUBJECT,
    def: baseDef(
      gridPresetChecklist(),
      'Escala de Evaluación',
      'Instrumento para evaluar Listening, Speaking, Reading and Writing. Registra el nivel alcanzado (AA/AS/AF/AI) en cada criterio.',
    ),
  },
  {
    id: PRESET_IDS.cotejo,
    nombre: 'Lista de Cotejo · Inglés',
    tipo: 'cotejo',
    subject: PRESET_SUBJECT,
    def: baseDef(
      gridPresetCotejo(),
      'Lista de Cotejo',
      'Lista de cotejo para evaluar Listening, Speaking, Reading and Writing. Marca el nivel alcanzado en cada criterio y su total.',
    ),
  },
  {
    id: PRESET_IDS.rubrica,
    nombre: 'Rúbrica · Inglés',
    tipo: 'rubrica',
    subject: PRESET_SUBJECT,
    def: baseDef(
      gridPresetRubrica(),
      'Rúbrica',
      'Rúbrica para valorar Listening, Speaking, Reading and Writing en cuatro niveles: Superior, Alto, Básico y Bajo.',
    ),
  },
];

export function presetById(id: number): InstrumentoPreset | null {
  return INSTRUMENTO_PRESETS.find(p => p.id === id) ?? null;
}

/** Presets offered for the current subject (general + matching templates). */
export function presetsForSubject(subject: string | null | undefined): InstrumentoPreset[] {
  return INSTRUMENTO_PRESETS.filter(p => templateFitsSubject(p.subject, subject));
}
