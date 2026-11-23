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
 * Android no permite que una app se reemplace a sí misma en silencio, así que
 * el flujo cambia: Go descarga el APK, verifica el sha256 y abre el instalador
 * del sistema (el usuario confirma). Funciona en copias sideload; si la app
 * vino de Google Play, Go devuelve `soporte: "play"` y la UI no ofrece nada,
 * porque la política de Play prohíbe la auto-actualización.
 *
 * ── Seguridad ──
 *
 * La URL de descarga no la construye el frontend: la lee del manifiesto que
 * publica el repo, que es el mismo que usa Go. El nombre del archivo también
 * viene de ahí, y Go verifica el digest (sha256) antes de instalar nada.
 */

import { bridge } from './bridge';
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
 *   "propia" → la app se actualiza sola (escritorio, y Android sideload).
 *   "play"   → Google Play la instaló; la política prohíbe auto-actualizarse.
 *
 * En Android no se puede saber de antemano: lo resuelve Go leyendo el origen
 * de instalación (`installerSource`) y lo devuelve en `updater_check`.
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
  soporte: SoporteActualizacion;
}

/** Resultado de una consulta: quién actualiza + la versión, si la hay. */
export interface ConsultaActualizacion {
  soporte: SoporteActualizacion;
  info: InfoActualizacion | null;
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
 * Consulta el manifiesto. Devuelve quién actualiza la app y, si hay una
 * versión nueva, su info.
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
): Promise<ConsultaActualizacion> {
  const estado = await bridge.invoke<EstadoActualizacion>('updater_check');
  const soporte: SoporteActualizacion = estado?.soporte === 'play' ? 'play' : 'propia';

  // En una copia de Play no hay nada que ofrecer (y no es un error).
  if (soporte === 'play' || !estado?.disponible) return { soporte, info: null };

  const version = estado.version || '';
  if (!version) return { soporte, info: null };

  // El usuario ya despachó esta versión: no volver a molestar con ella.
  if (!opciones.incluirIgnorada) {
    try {
      if (localStorage.getItem(CLAVE_IGNORADA) === version) return { soporte, info: null };
    } catch { /* sin localStorage (privado/strict) */ }
  }

  return {
    soporte,
    info: {
      version,
      nombre: estado.nombre || version,
      notas: estado.notas || '',
      urlPublica: estado.urlPublica || '',
      publicado: estado.publicado ? fmtFechaNica(estado.publicado, idioma) : '',
      asset: estado.asset ?? null,
    },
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
 * Notas de la versión que se está instalando.
 *
 * El proceso muere al reiniciarse, así que el único sitio donde sobreviven es
 * `localStorage`. Al arrancar, `updates.svelte.ts` compara la versión guardada
 * con la que está corriendo y muestra el modal una sola vez.
 */
const CLAVE_NOVEDADES = 'stp_novedades_pendientes';

function guardarNovedades(info: InfoActualizacion): void {
  try {
    localStorage.setItem(CLAVE_NOVEDADES, JSON.stringify(info));
  } catch { /* sin localStorage */ }
}

/** Notas guardadas por la última instalación (no las borra). */
export function leerNovedadesPendientes(): InfoActualizacion | null {
  try {
    const crudo = localStorage.getItem(CLAVE_NOVEDADES);
    return crudo ? (JSON.parse(crudo) as InfoActualizacion) : null;
  } catch {
    return null;
  }
}

/** Olvida las notas pendientes: ya se mostraron. */
export function limpiarNovedadesPendientes(): void {
  try {
    localStorage.removeItem(CLAVE_NOVEDADES);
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
  // Las notas se guardan ANTES: el proceso se cierra al instalar, así que este
  // es el último momento en que se pueden persistir para el siguiente arranque.
  guardarNovedades(info);
  // OJO: `updater_install` reinicia la app, así que la respuesta puede no
  // llegar nunca (la ventana se cierra mientras se espera). Ese error no es un
  // fallo de la actualización: la app se está reiniciando.
  try {
    await bridge.invoke('updater_install');
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e);
    // Android: el usuario todavía no autorizó instalar apps desconocidas.
    // Java ya abrió el ajuste, así que la UI muestra cómo seguir.
    if (msg.includes('needs_permission')) {
      return { ok: false, motivo: 'needs_permission' };
    }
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
