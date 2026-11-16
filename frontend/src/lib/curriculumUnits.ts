/**
 * curriculumUnits.ts — resuelve la unidad curricular de cada indicador.
 *
 * El número de unidad vive en la fila del indicador (`indicador.unidad_numero`)
 * y lo escribe la sincronización de Evaluaciones. Cuando esa sincronización no
 * se ha corrido para un corte, la fila queda en NULL y la UI (chips U4, U8…)
 * no tiene qué pintar aunque el currículo oficial sí defina la unidad.
 *
 * Este módulo lee el MISMO JSON oficial que usa Evaluaciones y devuelve la
 * unidad por `orden` para un corte. Es solo lectura: no escribe en la base.
 */
export interface CurriculumUnit {
  unidad: number;
  descripcion?: string;
  corte: number;
  indicadores: { orden: number; descripcion: string }[];
}

export type CurriculumGrade = Record<string, CurriculumUnit>;

const loaders = import.meta.glob("./curriculum/*/*.json", { import: "default" });
const cache = new Map<string, Promise<CurriculumGrade | null>>();

function numeroGrado(nombre: string): number {
  const m = (nombre || "").match(/(\d+)/);
  return m ? Number(m[1]) : 0;
}

function sufijoGrado(n: number): string {
  if (n === 1) return "st";
  if (n === 2) return "nd";
  if (n === 3) return "rd";
  return "th";
}

/** Carga (y memoriza) el currículo del grado/asignatura; null si no existe. */
export function loadCurriculum(gradeName: string, subjectName: string): Promise<CurriculumGrade | null> {
  const key = `${gradeName}|${subjectName}`;
  const hit = cache.get(key);
  if (hit) return hit;

  const normalized = subjectName.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();
  const folder = normalized.includes("english") || normalized.includes("ingles") ? "English" : subjectName.trim();
  const n = numeroGrado(gradeName);
  const load = n > 0 ? loaders[`./curriculum/${folder}/${n}${sufijoGrado(n)}-Grade.json`] : undefined;
  const promise = load ? (load() as Promise<CurriculumGrade>) : Promise.resolve(null);
  cache.set(key, promise);
  return promise;
}

/**
 * Unidad por `orden` global del corte, con el mismo aplanado que usa
 * Evaluaciones: unidades del corte ordenadas por número y, dentro de cada una,
 * los indicadores ordenados por `orden`.
 */
export function unitByOrden(curriculum: CurriculumGrade | null, corteNum: number): Map<number, number> {
  const map = new Map<number, number>();
  if (!curriculum || corteNum <= 0) return map;
  const units = Object.values(curriculum)
    .filter(u => Number(u.corte) === corteNum)
    .sort((a, b) => Number(a.unidad) - Number(b.unidad));
  let orden = 0;
  for (const unit of units) {
    const inds = [...(unit.indicadores ?? [])].sort((a, b) => Number(a.orden) - Number(b.orden));
    for (let i = 0; i < inds.length; i++) {
      orden += 1;
      map.set(orden, Number(unit.unidad));
    }
  }
  return map;
}
