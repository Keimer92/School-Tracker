import { bridge } from './bridge';
import { aFileURL, esAndroid, unirRuta } from './platform';

/**
 * Shared delivery for instruments (PDF and XLSX): same destination folder and
 * the folder path returned so the caller can offer "Open folder" in the toast.
 *
 * Both formats share exactly the same subpath
 * (`Documents/School Tracker/Instrumentos/<Corte - Asignatura>/`).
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

/**
 * Delivers the exported instrument and returns its destination folder.
 *
 * - Android: there is no folder to open, so the file is copied to Downloads
 *   and the system chooser is shown (`guardar_en_descargas`). Returns `''`.
 * - Desktop: nothing is opened here. The caller shows the success toast with an
 *   "Open folder" action pointing at the returned folder (the same pattern as
 *   the rest of the exports in the app).
 */
export async function entregarInstrumentoExportado(fullPath: string, mime: string, subcarpeta?: string): Promise<string> {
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
    return '';
  }
  try {
    return await carpetaInstrumento(subcarpeta);
  } catch {
    return '';
  }
}
