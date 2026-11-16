/**
 * Catalog and payload helpers for the "start from scratch" wizard.
 *
 * The wizard creates each school with its own grades, class days and subjects.
 * Sections stay global (they are shared by every grade), so they live outside
 * the school draft.
 */

export type SchoolLevel = 'Primaria' | 'Secundaria';

export interface GradeSeed {
  nombre: string;
  cualitativo: boolean;
}

export interface SubjectSeed {
  nombre: string;
  cualitativo: boolean;
}

export interface ClassDays {
  lunes: boolean;
  martes: boolean;
  miercoles: boolean;
  jueves: boolean;
  viernes: boolean;
  sabado: boolean;
  domingo: boolean;
}

/**
 * One school as edited in the wizard.
 *
 * `tipo` is chosen explicitly (like in `ColegioConfigModal`) and `grados` is
 * always a subset of that level: a school never mixes Primary and Secondary,
 * because the config modal only lists the grades of its level.
 */
export interface SchoolDraft {
  nombre: string;
  tipo: SchoolLevel;
  grados: string[];
  dias: ClassDays;
  asignaturas: string[];
}

/** Same shape as the draft; kept for the payload type. */
export type WizardSchool = SchoolDraft;

/** Payload sent to `seed_selected_data`; the field names match the Go structs. */
export interface WizardSelections {
  anos: string[];
  grados: GradeSeed[];
  secciones: string[];
  asignaturas: SubjectSeed[];
  colegios: WizardSchool[];
}

export interface GradeEntry {
  nombre: string;
  /** Grade number (1-11), used for the qualitative flag and summaries. */
  n: number;
  /** Compact label for tiles and summaries ("1º", "11º"). */
  short: string;
  level: SchoolLevel;
}

export const DAY_KEYS = ['lunes', 'martes', 'miercoles', 'jueves', 'viernes'] as const;
export type DayKey = (typeof DAY_KEYS)[number];

/**
 * Grade names match the backend catalog ("1er grado" … "11mo grado") exactly:
 * `seed_selected_data` reconciles catalogs by name.
 */
const GRADE_NAMES: Record<number, string> = {
  1: '1er grado',
  2: '2do grado',
  3: '3er grado',
  4: '4to grado',
  5: '5to grado',
  6: '6to grado',
  7: '7mo grado',
  8: '8vo grado',
  9: '9no grado',
  10: '10mo grado',
  11: '11mo grado',
};

export const GRADES: GradeEntry[] = Array.from({ length: 11 }, (_, i) => {
  const n = i + 1;
  return {
    nombre: GRADE_NAMES[n],
    n,
    short: `${n}º`,
    level: n <= 6 ? 'Primaria' : 'Secundaria',
  };
});

export const PRIMARY_GRADES = GRADES.filter((g) => g.level === 'Primaria').map((g) => g.nombre);
export const SECONDARY_GRADES = GRADES.filter((g) => g.level === 'Secundaria').map((g) => g.nombre);
export const ALL_GRADES = GRADES.map((g) => g.nombre);

/**
 * Section suggestions. Only the initial value: `WelcomeWizard` replaces it
 * with `get_seed_options` on mount, so the Go defaults stay the source of
 * truth.
 */
export const SECTION_SUGGESTIONS = ['A', 'B', 'C', 'D'];

/**
 * Default subject catalog, in the same two groups the backend uses.
 *
 * Only the initial value: `WelcomeWizard` replaces it with `get_seed_options`
 * on mount, so adding or renaming a default subject in Go flows here without
 * touching this file.
 */
export const SUBJECT_CATALOG: SubjectSeed[] = [
  { nombre: 'Ingles', cualitativo: false },
  { nombre: 'Matematicas', cualitativo: false },
  { nombre: 'Fisica', cualitativo: false },
  { nombre: 'Biologia', cualitativo: false },
  { nombre: 'Ciencias Naturales', cualitativo: false },
  { nombre: 'Ciencias Sociales', cualitativo: false },
  { nombre: 'TAC', cualitativo: true },
  { nombre: 'AEP', cualitativo: true },
  { nombre: 'Convivencia & Civismo', cualitativo: true },
  { nombre: 'Creciendo en Valores', cualitativo: true },
  { nombre: 'Derecho & Dignidad de la Mujer', cualitativo: true },
  { nombre: 'Educación Física', cualitativo: true },
];

/** Monday to Friday, the wizard's default schedule. */
export function weekdayDays(): ClassDays {
  return { lunes: true, martes: true, miercoles: true, jueves: true, viernes: true, sabado: false, domingo: false };
}

/** Grades of a level, in catalog order. */
export function gradesForLevel(level: SchoolLevel): string[] {
  return level === 'Secundaria' ? [...SECONDARY_GRADES] : [...PRIMARY_GRADES];
}

/** A new school starts with every grade of its level, Mon-Fri and every chosen subject. */
export function newSchool(nombre: string, subjects: string[], tipo: SchoolLevel = 'Primaria'): SchoolDraft {
  return { nombre, tipo, grados: gradesForLevel(tipo), dias: weekdayDays(), asignaturas: [...subjects] };
}

export function toggleInList(list: string[], value: string): string[] {
  return list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
}

/** Sorts grade names in catalog order and drops unknown ones. */
export function orderGrades(grados: string[]): string[] {
  return ALL_GRADES.filter((g) => grados.includes(g));
}

/** `1º-6º` for a contiguous block, `1º, 3º` otherwise. */
export function gradeRangeLabel(grados: string[]): string {
  const numbers = GRADES.filter((g) => grados.includes(g.nombre)).map((g) => g.n).sort((a, b) => a - b);
  if (numbers.length === 0) return '';
  const contiguous = numbers.every((n, i) => i === 0 || n === numbers[i - 1] + 1);
  const short = (n: number) => `${n}º`;
  if (!contiguous) return numbers.map(short).join(', ');
  return numbers.length === 1 ? short(numbers[0]) : `${short(numbers[0])}-${short(numbers[numbers.length - 1])}`;
}

/**
 * Builds the `seed_selected_data` payload.
 *
 * `grados` is the union of every school's grades (the backend also links them
 * per school through `colegios[].grados`); 1st and 2nd grade stay qualitative.
 */
export function buildSelections(
  years: string[],
  sections: string[],
  subjects: SubjectSeed[],
  schools: SchoolDraft[],
): WizardSelections {
  const subjectNames = subjects.map((s) => s.nombre);
  const gradeUnion = orderGrades(schools.flatMap((s) => s.grados));
  const qualitative = new Set(GRADES.filter((g) => g.n <= 2).map((g) => g.nombre));
  return {
    anos: years.map((y) => y.trim()),
    grados: gradeUnion.map((nombre) => ({ nombre, cualitativo: qualitative.has(nombre) })),
    secciones: sections.map((s) => s.trim()),
    asignaturas: subjects.map((s) => ({ nombre: s.nombre, cualitativo: s.cualitativo })),
    colegios: schools.map((s) => ({
      nombre: s.nombre.trim(),
      tipo: s.tipo,
      dias: { ...s.dias, sabado: false, domingo: false },
      grados: orderGrades(s.grados),
      asignaturas: subjectNames.filter((n) => s.asignaturas.includes(n)),
    })),
  };
}
