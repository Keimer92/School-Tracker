/**
 * Pista de arranque: ¿la app ya fue configurada en una sesión anterior?
 *
 * `is_app_initialized` necesita abrir la base SQLite, y esa espera
 * (apertura, PRAGMAs, migraciones) se nota como un splash antes del
 * Dashboard. Guardando el dato en `localStorage` la app puede pintar el
 * Dashboard en el PRIMER render y confirmar con la base después; si la base
 * contradijera la pista (base recién borrada), se cae al Welcome.
 *
 * La pista es solo una optimización de arranque: la fuente de verdad sigue
 * siendo la tabla `app_meta` de SQLite.
 */
const CLAVE = "stp_app_inicializada";

/** ¿La app quedó configurada en una sesión anterior? */
export function leerPistaInit(): boolean {
  try {
    return localStorage.getItem(CLAVE) === "1";
  } catch {
    // Almacenamiento bloqueado (modo privado): se arranca sin pista.
    return false;
  }
}

/** Marca la app como configurada (se llama al completar el Welcome). */
export function marcarInitCompletada(): void {
  try {
    localStorage.setItem(CLAVE, "1");
  } catch {
    // Sin almacenamiento: la próxima vez se arranca sin pista. No es fatal.
  }
}

/** Borra la pista (traspaso de dispositivo, restore desde la nube, etc.). */
export function limpiarPistaInit(): void {
  try {
    localStorage.removeItem(CLAVE);
  } catch {
    // noop
  }
}

/** Clave del dato, para las listas de claves a limpiar al reiniciar. */
export const CLAVE_PISTA_INIT = CLAVE;
