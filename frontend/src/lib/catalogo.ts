/**
 * Helpers de selección por defecto para los catálogos.
 *
 * Con `set_active_colegio` eliminado ya no existe un colegio "predeterminado":
 * `colegio.activo` queda siempre en 0 y las páginas eligen uno por su cuenta.
 * Centralizarlo acá evita que cada página invente su propio criterio y que
 * terminen dependiendo de un `activo` que nadie escribe.
 */

export interface CatItem { id: number; nombre: string; }

/**
 * School-year name as a calendar year. Returns 0 for any name that is not a
 * four-digit year, so callers can both validate and sort with one helper.
 */
export function numeroAnioLectivo(nombre: string): number {
  const m = (nombre || '').trim().match(/^(19|20)\d{2}$/);
  return m ? Number(m[0]) : 0;
}

/**
 * Orden alfabético real (español): `localeCompare` con locale `es` para que
 * "Ángel" ordene antes que "Beta" y no después de "Zeta" como hace el comparador
 * por punto de código.
 */
export function porNombre<T extends CatItem>(lista: T[]): T[] {
  return [...lista].sort((a, b) => a.nombre.localeCompare(b.nombre, 'es'));
}

/**
 * Primer colegio por orden alfabético. Es el desempate que usan todas las
 * páginas cuando no hay un criterio más específico (días hábiles, filtro, etc).
 */
export function primerColegio<T extends CatItem>(lista: T[]): T | undefined {
  return porNombre(lista)[0];
}

/**
 * Default grading period of one school year, keyed by the year NAME (the sync
 * protocol reconciles catalogs by name, never by id). The four grading
 * periods are always available in the selectors; this only decides which one
 * they preselect. An absent or empty entry means "no default", and the caller
 * falls back to the first period.
 */
export type CorteDefaultPorAno = Record<string, string>;

/**
 * Resolves the id of the default grading period for a school year, falling
 * back to `fallback` when the year has no default or the stored name is no
 * longer in the catalog.
 */
export function corteDefaultDeAno(
  cortes: { id: number; nombre: string }[],
  config: CorteDefaultPorAno,
  yearName: string,
  fallback: number,
): number {
  const nombre = (config[(yearName || '').trim()] || '').trim();
  if (!nombre) return fallback;
  const found = cortes.find(c => c.nombre.trim() === nombre);
  return found ? found.id : fallback;
}