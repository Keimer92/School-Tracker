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
 * The selected grading period is remembered per school year: choosing "2do
 * corte" in one year must not become the default in every other year. The
 * scope keeps the two screens (Notas, Evaluaciones) from overwriting each
 * other's choice. Storage is device-local, like the other filter preferences.
 */
const CORTE_POR_ANO_KEY = 'school-tracker-last-corte';

export function getTermForYear(
  yearId: number,
  cortes: { id: number }[],
  fallback: number,
  scope: string,
): number {
  if (yearId <= 0) return fallback;
  const stored = Number(localStorage.getItem(`${CORTE_POR_ANO_KEY}:${scope}:${yearId}`));
  return Number.isFinite(stored) && stored > 0 && cortes.some(c => c.id === stored)
    ? stored
    : fallback;
}

export function setTermForYear(yearId: number, corteId: number, scope: string): void {
  if (yearId <= 0 || corteId <= 0) return;
  localStorage.setItem(`${CORTE_POR_ANO_KEY}:${scope}:${yearId}`, String(corteId));
}

/**
 * Terms enabled for one school year, keyed by the year NAME (the sync
 * protocol reconciles catalogs by name, never by id). An absent or empty
 * entry means "every term", matching the historical behavior.
 */
export type CortesPorAno = Record<string, string[]>;

export function cortesDelAno<T extends { id: number; nombre: string }>(
  cortes: T[],
  config: CortesPorAno,
  yearName: string,
): T[] {
  const habilitados = config[(yearName || '').trim()];
  if (!habilitados || habilitados.length === 0) return cortes;
  const nombres = new Set(habilitados.map(n => n.trim()));
  return cortes.filter(c => nombres.has(c.nombre.trim()));
}