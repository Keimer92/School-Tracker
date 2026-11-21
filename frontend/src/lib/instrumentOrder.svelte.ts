/**
 * instrumentOrder.svelte.ts — orden de los instrumentos de evaluación.
 *
 * El usuario decide en qué orden aparecen los instrumentos, mezclando los
 * PRESETS de la app con sus plantillas creadas o importadas. Ese orden es el
 * que se usa en el selector de cada indicador (Notas → Instrumentos) y el que
 * se ve en Configuración → Plantillas.
 *
 * Vive en `localStorage` y NO en la base de datos a propósito:
 *  - es una preferencia de presentación de ESTE dispositivo, no un dato de la
 *    escuela (no debe viajar por D1 ni pisar el orden de otro equipo);
 *  - las plantillas se identifican por su NOMBRE (clave de negocio del sync) y
 *    no por id, porque el id lo asigna el servidor y cambia entre dispositivos.
 *
 * Claves:
 *   `p:<id>`      → preset de la app (ids negativos, ver `PRESET_IDS`)
 *   `t:<nombre>`  → plantilla del usuario, nombre normalizado
 *
 * Los instrumentos que no están en el orden guardado se añaden AL FINAL en el
 * orden en que llegan, así que una plantilla nueva nunca reordena el resto.
 */

const CLAVE_ALMACEN = 'school-tracker-instrument-order';

/** Clave de orden de un preset de la app. */
export function clavePreset(id: number): string {
  return `p:${id}`;
}

/** Clave de orden de una plantilla del usuario (por nombre, no por id). */
export function clavePlantilla(nombre: string): string {
  return `t:${nombre.trim().toLowerCase()}`;
}

function leer(): string[] {
  try {
    const crudo = localStorage.getItem(CLAVE_ALMACEN);
    if (!crudo) return [];
    const datos = JSON.parse(crudo);
    return Array.isArray(datos) ? datos.filter((x): x is string => typeof x === 'string') : [];
  } catch {
    return [];
  }
}

let orden = $state<string[]>(leer());

function persistir() {
  try { localStorage.setItem(CLAVE_ALMACEN, JSON.stringify(orden)); } catch { /* sin storage */ }
}

/** Orden guardado (reactivo). */
export function ordenInstrumentos(): string[] {
  return orden;
}

/**
 * Ordena una lista según el orden guardado. Los elementos desconocidos van al
 * final conservando su orden de entrada (orden estable).
 */
export function aplicarOrden<T>(items: T[], clave: (item: T) => string): T[] {
  if (orden.length === 0) return items;
  const pos = new Map(orden.map((k, i) => [k, i] as const));
  return items
    .map((item, i) => ({ item, i, p: pos.get(clave(item)) }))
    .sort((a, b) => (a.p ?? Number.MAX_SAFE_INTEGER) - (b.p ?? Number.MAX_SAFE_INTEGER) || a.i - b.i)
    .map(x => x.item);
}

/**
 * Mueve un instrumento un puesto arriba (`dir = -1`) o abajo (`dir = 1`).
 *
 * `visibles` es la secuencia que el usuario está viendo; el intercambio se hace
 * sobre el orden GLOBAL, así que mover arriba de un elemento filtrado salta por
 * encima de lo que esté oculto en medio, que es lo que espera quien mira la
 * lista filtrada. Devuelve `true` si hubo movimiento.
 */
export function moverInstrumento(visibles: string[], clave: string, dir: -1 | 1): boolean {
  const i = visibles.indexOf(clave);
  const j = i + dir;
  if (i < 0 || j < 0 || j >= visibles.length) return false;
  const otra = visibles[j];

  // Materializa primero lo visible: en una instalación nueva el orden guardado
  // está vacío y sin esto no habría índices que intercambiar.
  const base = [...orden];
  for (const k of visibles) if (!base.includes(k)) base.push(k);

  const ia = base.indexOf(clave);
  const ib = base.indexOf(otra);
  if (ia < 0 || ib < 0) return false;
  [base[ia], base[ib]] = [base[ib], base[ia]];
  orden = base;
  persistir();
  return true;
}

/** Vuelve al orden natural: presets primero, después las plantillas. */
export function restablecerOrden() {
  orden = [];
  persistir();
}
