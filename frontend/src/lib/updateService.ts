/**
 * Auto-actualización de School Tracker.
 *
 * ── Dónde vive ahora la lógica ──
 *
 * El flujo viejo (heredado del proyecto Tauri) livingía acá en el frontend:
 * consultaba la API de releases de GitHub con `fetch`, bajaba el instalador
 * con el `reader` del body y lo ejecutaba con un comando Rust
 * (`gd_instalar_actualizacion`) que en la migración a Wails v3 nunca existió
 * (el frontend lanzaba "comando no implementado").
 *
 * Ahora todo eso lo hace el `pkg/updater` de Wails v3, en Go
 * (`internal/updater`): descarga, verifica el digest, reemplaza el binario y
 * reinicia la app. El frontend solo pide cuatro cosas:
 *
 *   updater_check    → ¿hay actualización? (versión, notas, URL de descarga)
 *   updater_download → empieza la descarga en segundo plano (con progreso)
 *   updater_install  → aplica la actualización y reinicia la app
 *   updater_cancel   → cancela la descarga en curso
 *
 * El progreso y el final de la descarga llegan por eventos emitidos desde Go:
 *
 *   updater:progreso → { escrito, total, porcentaje, velocidad }
 *   updater:listo    → la descarga terminó y el archivo quedó verificado
 *   updater:error    → { etapa, mensaje }
 *
 * ── Android ──
 *
 * En Android NO hay auto-actualización: las actualizaciones las publica
 * Google Play. La app no puede reemplazarse a sí misma (sin root ni
 * instalador privilegiado, Android ignora una reinstalación automática), así
 * que acá no se intenta instalar ningún APK a mano: `soporteActualizacion()`
 * devuelve "play" y la UI lo dice.
 *
 * ── Seguridad ──
 *
 * La URL de descarga no la construye el frontend: la lee del manifiesto que
 * publica el repo, que es el mismo que usa Go. El nombre del archivo también
 * viene de ahí, y el `pkg/updater` verifica el digest (sha256) antes de
 * instalar nada.
 */

import { bridge } from './bridge';
import { esAndroid } from './platform';
import { fmtFechaNica, type IdiomaFecha } from './fecha';
import { t } from './i18n.svelte';

/** Versión que el usuario eligió ignorar. Si coincide con la última, no se molesta. */
const CLAVE_IGNORADA = 'stp_actualizacion_ignorada';

export interface AssetPlataforma {
  nombre: string;
  url: string;
  /** Tamaño en bytes; 0 si el manifiesto no lo dice. */
  tam: number;
}

export interface InfoActualizacion {
  /** Versión nueva, sin el `v` del tag. */
  version: string;
  /** Título de la release. */
  nombre: string;
  /** Notas de la release. */
  notas: string;
  /** URL humana de la release, para el botón "ver en GitHub". */
  urlPublica: string;
  /** Fecha de publicación, ya formateada en el idioma de la app. */
  publicado: string;
  /** Artefacto que corresponde a esta plataforma, si la release lo incluye. */
  asset: AssetPlataforma | null;
}

export interface ResultadoDescarga {
  ok: boolean;
  /** Motivo cuando `ok` es false. */
  motivo?: string;
}

/**
 * Quién se encarga de las actualizaciones en esta plataforma.
 *
 *   "propia" → la app se actualiza sola (escritorio: Windows/macOS/Linux).
 *   "play"   → las publica Google Play; la app no se actualiza sola.
 */
export type SoporteActualizacion = 'propia' | 'play';

/** Respuesta de `updater_check` (la que arma Go). */
interface EstadoActualizacion {
  disponible: boolean;
  version: string;
  nombre: string;
  notas: string;
  urlPublica: string;
  publicado: string;
  asset: AssetPlataforma | null;
  mensaje: string;
  plataforma: string;
}

/** Payload de `updater:progreso`. */
interface ProgresoDescarga {
  escrito: number;
  total: number;
  porcentaje: number;
  velocidad: number;
}

/** Payload de `updater:listo` y `updater:error`. */
interface DetalleActualizacion {
  etapa: string;
  mensaje: string;
  version?: string;
}

/**
 * ¿Quién actualiza la app en esta plataforma?
 *
 * En Android la respuesta es siempre "play": Google Play publica las
 * actualizaciones y la app no puede instalarse a sí misma.
 */
export function soporteActualizacion(): SoporteActualizacion {
  return esAndroid() ? 'play' : 'propia';
}

/**
 * Devuelve la info de la nueva versión, o null si no hay nada que avisar.
 *
 * `idioma` solo afecta al formato de la fecha de publicación.
 *
 * `opciones.incluirIgnorada` salta el filtro de "el usuario ya descartó esta
 * versión": lo usa la comprobación manual de Ajustes, donde ocultarla haría
 * creer que no hay nada nuevo.
 */
export async function consultarActualizacion(
  idioma: IdiomaFecha = 'es',
  opciones: { incluirIgnorada?: boolean } = {}
): Promise<InfoActualizacion | null> {
  // En Android no hay nada que comprobar: manda Google Play.
  if (soporteActualizacion() === 'play') return null;

  const estado = await bridge.invoke<EstadoActualizacion>('updater_check');
  if (!estado?.disponible) return null;

  const version = estado.version || '';
  if (!version) return null;

  // El usuario ya despachó esta versión: no volver a molestar con ella.
  if (!opciones.incluirIgnorada) {
    try {
      if (localStorage.getItem(CLAVE_IGNORADA) === version) return null;
    } catch { /* sin localStorage (privado/strict) */ }
  }

  return {
    version,
    nombre: estado.nombre || version,
    notas: estado.notas || '',
    urlPublica: estado.urlPublica || '',
    publicado: estado.publicado ? fmtFechaNica(estado.publicado, idioma) : '',
    asset: estado.asset ?? null,
  };
}

/**
 * Marca una versión como ignorada, para no volver a mostrar el aviso.
 */
export function ignorarVersion(version: string): void {
  try {
    localStorage.setItem(CLAVE_IGNORADA, version);
  } catch { /* idem */ }
}

/**
 * Descarga la actualización, la instala y reinicia la app.
 *
 * `onProgreso` recibe 0..100 y la cantidad legible; el caller lo pinta.
 *
 * El flujo es: `updater_download` (en segundo plano) → espera el evento
 * `updater:listo` → `updater_install` (que reinicia la app). Por eso la
 * promesa no se resuelve hasta que la app se está reiniciando.
 */
export async function descargarYInstalar(
  info: InfoActualizacion,
  onProgreso?: (pct: number, texto: string) => void
): Promise<ResultadoDescarga> {
  if (soporteActualizacion() === 'play') {
    return { ok: false, motivo: 'play_store' };
  }
  if (!info?.version) {
    return { ok: false, motivo: 'sin_version' };
  }

  let resolver: ((r: ResultadoDescarga) => void) | null = null;
  const fin = new Promise<ResultadoDescarga>((r) => { resolver = r; });

  // Los listeners se suscriben ANTES de pedir la descarga: si no, se puede
  // perder el evento de "listo" y la promesa quedaría colgada.
  const offProgreso = await bridge.on('updater:progreso', (p: ProgresoDescarga) => {
    const pct = Math.max(0, Math.min(100, Number(p?.porcentaje ?? 0)));
    onProgreso?.(pct, textoProgreso(p));
  });
  const offListo = await bridge.on('updater:listo', () => {
    resolver?.({ ok: true });
  });
  const offError = await bridge.on('updater:error', (e: DetalleActualizacion) => {
    resolver?.({ ok: false, motivo: e?.mensaje || t('dbg.update.error_descarga') });
  });

  const limpiar = () => {
    offProgreso();
    offListo();
    offError();
  };

  try {
    const r = await bridge.invoke<{ iniciado: boolean; mensaje?: string }>('updater_download');
    if (!r?.iniciado) {
      limpiar();
      return { ok: false, motivo: r?.mensaje || t('dbg.update.error_inicio_descarga') };
    }
  } catch (e) {
    limpiar();
    return { ok: false, motivo: `descargar: ${e instanceof Error ? e.message : String(e)}` };
  }

  const res = await fin;
  limpiar();
  if (!res.ok) return res;

  // Aplicar la actualización: en Windows el `pkg/updater` lanza un proceso
  // ayudante que reemplaza el binario y vuelve a arrancar la app.
  //
  // OJO: `updater_install` reinicia la app, así que la respuesta puede no
  // llegar nunca (la ventana se cierra mientras se espera). Ese error no es un
  // fallo de la actualización: la app se está reiniciando.
  try {
    await bridge.invoke('updater_install');
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e);
    if (!/clos|reinici|cancel|disconnect/i.test(msg)) {
      return { ok: false, motivo: `instalar: ${msg}` };
    }
    console.warn('[Update] la app se cerró al reiniciarse:', e);
  }

  return { ok: true };
}

/**
 * Cancela la descarga en curso (si la hay).
 *
 * La UI de Ajustes no tiene botón de cancelar: la función queda exportada
 * para cuando haga falta.
 */
export async function cancelarDescarga(): Promise<boolean> {
  if (soporteActualizacion() === 'play') return false;
  try {
    await bridge.invoke('updater_cancel');
    return true;
  } catch (e) {
    console.warn('[Update] no se pudo cancelar la descarga:', e);
    return false;
  }
}

/** Texto legible del progreso de descarga. */
function textoProgreso(p?: ProgresoDescarga): string {
  const mb = (bytes: number) => (bytes / 1024 / 1024).toFixed(1);
  if (!p) return '0 %';
  if (p.total > 0) return `${mb(p.escrito)} / ${mb(p.total)} MB`;
  return `${mb(p.escrito)} MB`;
}
