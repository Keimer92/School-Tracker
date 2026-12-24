/**
 * Global state for the in-app updater.
 *
 * One store feeds every surface — the startup check, the floating pill, the
 * "what's new" modal and the Settings section — so a manual check updates all
 * of them at once.
 *
 * Rules that keep it unobtrusive:
 *  · The check runs ~4 s after launch (the sync already competes for the
 *    network at startup). That first check is NOT throttled: it always asks
 *    the manifest so a release published minutes after the previous check is
 *    detected on the next launch. Focus re-checks are throttled to 6 h.
 *  · Failures are silent unless the user asked for the check.
 *  · The version the user chose to ignore is filtered out by
 *    `updateService`; only a manual check shows it again.
 *  · On Android the updater only works for sideloaded builds: if Go reports
 *    the app came from Google Play, `soporte` is "play" and no download is
 *    offered (Play policy forbids self-updates).
 *
 * The state is a module-level `$state` object on purpose: a class with rune
 * fields gets compiled to `__publicField(...)` in the constructor and Vite
 * rejects it.
 */
import {
  consultarActualizacion,
  descargarYInstalar,
  ignorarVersion,
  leerNovedadesPendientes,
  limpiarNovedadesPendientes,
  type InfoActualizacion,
  type SoporteActualizacion,
} from './updateService';
import { bridge } from './bridge';
import { esAndroid } from './platform';

/** Last successful check (ms since epoch), to throttle the automatic ones. */
const CLAVE_CHEQUEO = 'stp_actualizacion_chequeo';
const INTERVALO_MS = 6 * 60 * 60 * 1000;
/** Delay before the first check, so it does not race the startup sync. */
const ARRANQUE_MS = 4000;

export const updates = $state({
  /** A newer version exists and was not installed yet. */
  disponible: false,
  info: null as InfoActualizacion | null,
  comprobando: false,
  descargando: false,
  /** 0..100 while downloading. */
  progreso: 0,
  textoProgreso: '',
  error: '',
  /** The "what's new" modal is open. */
  modalAbierto: false,
  /** The user pressed "Later": hides the pill until the next launch. */
  pospuesta: false,
  /** Android only: the APK was downloaded and the system installer is open. */
  instaladorAbierto: false,
  /** At least one check finished (lets Settings say "you are up to date"). */
  chequeado: false,
  /** Who updates the app; "" until the first check answers. */
  soporte: '' as '' | SoporteActualizacion,
  /** Notes of the version that was just installed, shown once on startup. */
  novedades: null as InfoActualizacion | null,
});

let iniciado = false;

/** Schedules the first check and re-checks when the window regains focus. */
export function initUpdates(): void {
  if (iniciado) return;
  iniciado = true;
  void cargarNovedades();
  setTimeout(() => { void checkUpdates({ arranque: true }); }, ARRANQUE_MS);
  window.addEventListener('focus', () => { void checkUpdates(); });
}

/**
 * Shows the "what's new" modal once after an update.
 *
 * `descargarYInstalar` saves the release notes in localStorage just before the
 * app restarts. Here they are compared against the version that is actually
 * running: if the installation was cancelled the versions differ and nothing
 * is shown.
 */
async function cargarNovedades(): Promise<void> {
  const pendiente = leerNovedadesPendientes();
  if (!pendiente?.version) return;

  let actual = '';
  try {
    actual = (await bridge.app.getVersion()) ?? '';
  } catch {
    actual = '';
  }
  if (!actual || pendiente.version !== actual) return;

  updates.novedades = pendiente;
}

/** Closes the "what's new" modal and forgets the stored notes. */
export function cerrarNovedades(): void {
  updates.novedades = null;
  limpiarNovedadesPendientes();
}

/**
 * Queries the manifest. `manual` bypasses the 6 h throttle, surfaces errors
 * and shows a version the user had ignored. `arranque` also bypasses the
 * throttle (the launch check must always hit the network) but stays silent on
 * errors and still respects an ignored version.
 */
export async function checkUpdates(opciones: { manual?: boolean; arranque?: boolean } = {}): Promise<void> {
  if (updates.comprobando) return;
  const manual = opciones.manual === true;
  if (!manual && opciones.arranque !== true && !tocaComprobar()) return;

  updates.comprobando = true;
  if (manual) updates.error = '';
  try {
    const res = await consultarActualizacion(undefined, { incluirIgnorada: manual });
    marcarChequeo();
    updates.chequeado = true;
    updates.soporte = res.soporte;
    updates.info = res.info;
    updates.disponible = !!res.info;
    if (res.info) updates.pospuesta = false;
  } catch (e) {
    if (manual) updates.error = e instanceof Error ? e.message : String(e);
    console.warn('[Update] no se pudo comprobar:', e);
  } finally {
    updates.comprobando = false;
  }
}

export function abrirModalActualizacion(): void {
  updates.modalAbierto = true;
  // Si el usuario canceló el instalador de Android y vuelve a abrir el aviso,
  // tiene que poder reintentar en vez de ver el mensaje de "instalador abierto".
  updates.instaladorAbierto = false;
}
export function cerrarModalActualizacion(): void { updates.modalAbierto = false; }

/** Hides the pill for the rest of this session. */
export function posponerActualizacion(): void {
  updates.pospuesta = true;
  updates.modalAbierto = false;
}

/** Never offers this version again (until the next release). */
export function ignorarActualizacion(): void {
  if (updates.info) ignorarVersion(updates.info.version);
  updates.info = null;
  updates.disponible = false;
  updates.modalAbierto = false;
  updates.pospuesta = false;
}

/** Downloads, verifies and installs; the app restarts when it succeeds. */
export async function instalarActualizacion(): Promise<void> {
  const info = updates.info;
  if (!info || updates.descargando) return;

  updates.descargando = true;
  updates.error = '';
  updates.progreso = 0;
  updates.textoProgreso = '';
  updates.instaladorAbierto = false;
  try {
    const res = await descargarYInstalar(info, (pct, texto) => {
      updates.progreso = pct;
      updates.textoProgreso = texto;
    });
    if (!res.ok) updates.error = res.motivo || '';
    // Android no se reinicia solo: se abrió el instalador del sistema y el
    // usuario tiene que confirmar. La UI lo dice en vez de mostrar otra vez
    // el botón como si nada hubiera pasado.
    else if (esAndroid()) updates.instaladorAbierto = true;
  } catch (e) {
    updates.error = e instanceof Error ? e.message : String(e);
  } finally {
    updates.descargando = false;
  }
}

function tocaComprobar(): boolean {
  try {
    const ultimo = Number(localStorage.getItem(CLAVE_CHEQUEO) || 0);
    return !ultimo || Date.now() - ultimo >= INTERVALO_MS;
  } catch {
    return true;
  }
}

function marcarChequeo(): void {
  try {
    localStorage.setItem(CLAVE_CHEQUEO, String(Date.now()));
  } catch { /* sin localStorage */ }
}
