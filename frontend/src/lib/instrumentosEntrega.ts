import { bridge } from './bridge';
import { aFileURL, esAndroid, unirRuta } from './platform';

/**
 * Shared delivery for instruments (PDF and XLSX): same destination folder and
 * automatic reveal of the export after writing it.
 *
 * Both formats share exactly the same subpath
 * (`Documents/School Tracker/Instrumentos/<Corte - Asignatura>/`) and, once the
 * file is written, the destination folder is opened so the user can see the
 * result next to the other exports.
 */

/** MIME del libro de Excel (mismo que usa `escribirLibroEnDescargas`). */
export const XLSX_MIME = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

/** Sanitiza un segmento (carpeta o archivo) para Windows/macOS/Linux. */
export function sanitizarInstrumento(s: string): string {
  return String(s ?? '').replace(/[<>:"/\\|?*]/g, '_');
}

/** Subcarpeta "<Corte> - <Asignatura>": idéntica para el PDF y el XLSX. */
export function subcarpetaInstrumento(corte: string, asignatura: string): string {
  return sanitizarInstrumento(`${corte ?? ''} - ${asignatura ?? ''}`);
}

/** Carpeta destino: `Documents/School Tracker/Instrumentos[/<sub>]` (la crea). */
export async function carpetaInstrumento(sub?: string): Promise<string> {
  const docsPath = await bridge.path.documentDir();
  const partes = sub
    ? [docsPath, 'School Tracker', 'Instrumentos', sub]
    : [docsPath, 'School Tracker', 'Instrumentos'];
  const dir = unirRuta(...partes);
  await bridge.fs.mkdir(dir, { recursive: true }).catch(() => {});
  return dir;
}

/** Last folder revealed by `abrirInstrumentoExportado`, to avoid duplicates. */
let ultimaCarpetaAbierta = '';
let ultimaApertura = 0;

/**
 * Reveals the exported instrument to the user.
 *
 * - Desktop: opens the destination FOLDER (same behaviour as the rest of the
 *   exports in the app), so the new file is visible next to its siblings.
 * - Android: there is no folder to open, so the file is copied to Downloads
 *   and the system chooser is shown (`guardar_en_descargas`).
 */
export async function abrirInstrumentoExportado(fullPath: string, mime: string, subcarpeta?: string): Promise<void> {
  const nombre = fullPath.split(/[\\/]/).pop() || 'archivo';
  if (esAndroid()) {
    const carpeta = subcarpeta ? `Instrumentos/${subcarpeta}` : 'Instrumentos';
    try {
      await bridge.invoke('guardar_en_descargas', {
        path: fullPath.replace(/\\/g, '/'),
        mime,
        carpeta,
        nombre,
      });
    } catch {}
    return;
  }
  try {
    const dir = await carpetaInstrumento(subcarpeta);
    // The mass export ("todos los PDF") writes one file per grade/section and
    // ends up here once per file: open the window only for the first one.
    const ahora = Date.now();
    if (dir === ultimaCarpetaAbierta && ahora - ultimaApertura < 1500) return;
    ultimaCarpetaAbierta = dir;
    ultimaApertura = ahora;
    await bridge.open.url(aFileURL(dir));
  } catch {}
}
