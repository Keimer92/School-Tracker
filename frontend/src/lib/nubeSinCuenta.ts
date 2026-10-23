/**
 * Nube sin cuenta: alta anónima y recuperación por código.
 *
 * Es la vía que NO depende de Google ni de Cloudflare Access (Zero Trust pide
 * tarjeta incluso en el plan gratis). El Worker entrega la `schoolKey` y, en la
 * misma respuesta, seis códigos de recuperación de un solo uso. En KV solo
 * queda el SHA-256 de cada código: el servidor nunca puede volver a mostrarlos.
 *
 * Si el usuario pierde la clave y los códigos, no hay recuperación posible (la
 * alternativa sería un proveedor de identidad). Por eso la UI obliga a
 * guardarlos antes de seguir.
 */

export const WORKER_POR_DEFECTO =
  (import.meta.env.VITE_D1_WORKER_URL as string | undefined) ||
  'https://schooltracker-go-wails-v3.pedroluisnfc.workers.dev';

export interface AltaNube {
  schoolKey: string;
  worker: string;
  codigos: string[];
}

async function post<T>(
  worker: string,
  ruta: string,
  cuerpo?: unknown,
  headers?: Record<string, string>,
): Promise<T> {
  const base = (worker || WORKER_POR_DEFECTO).replace(/\/+$/, '');
  const res = await fetch(`${base}${ruta}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...(headers || {}) },
    body: JSON.stringify(cuerpo ?? {}),
  });
  const data = await res.json().catch(() => ({} as any));
  if (!res.ok || data?.ok === false) {
    throw new Error(data?.error || `No se pudo conectar con la nube (HTTP ${res.status}).`);
  }
  return data as T;
}

/** Crea un namespace nuevo (vacío) y devuelve la clave + códigos de recuperación. */
export function crearNubeNueva(worker = WORKER_POR_DEFECTO): Promise<AltaNube> {
  return post<AltaNube>(worker, '/nube/nueva');
}

/** Canjea un código de un solo uso por la `schoolKey` (y su Worker). */
export function recuperarConCodigo(
  codigo: string,
  worker = WORKER_POR_DEFECTO,
): Promise<{ schoolKey: string; worker: string }> {
  return post(worker, '/nube/recuperar', { codigo });
}

/** Emite códigos nuevos e invalida los anteriores (requiere la clave). */
export async function regenerarCodigos(
  worker: string,
  schoolKey: string,
): Promise<string[]> {
  const res = await post<{ codigos: string[] }>(
    worker,
    '/nube/codigos',
    {},
    { 'X-School-Key': schoolKey },
  );
  return res.codigos || [];
}

/** Texto plano para descargar/copiar los códigos. */
export function textoCodigos(schoolKey: string, codigos: string[]): string {
  return [
    'School Tracker — códigos de recuperación',
    '',
    `Clave de la nube: ${schoolKey}`,
    '',
    'Guardá este archivo en un lugar seguro. Cada código sirve UNA sola vez',
    'para volver a obtener la clave en otro dispositivo.',
    '',
    ...codigos.map((c, i) => `${i + 1}. ${c}`),
    '',
  ].join('\n');
}

/**
 * Guarda los códigos como `.txt` y devuelve la ruta final.
 *
 * En Android un `<a download>` no hace nada: el WebView no tiene gestor de
 * descargas. Se escribe el archivo dentro del sandbox y `guardar_en_descargas`
 * lo copia a Descargas vía MediaStore (el mismo camino que usan los Excel).
 * En escritorio se usa la descarga normal del navegador.
 */
export async function guardarCodigosComoArchivo(
  schoolKey: string,
  codigos: string[],
): Promise<string | null> {
  const texto = textoCodigos(schoolKey, codigos);
  const nombre = 'schooltracker-codigos.txt';

  if (/Android/i.test(navigator.userAgent)) {
    const { bridge } = await import('./bridge');
    const baseDir = (await bridge.path.documentDir()) + '/School Tracker';
    await bridge.fs.mkdir(baseDir, { recursive: true });
    const rutaLocal = `${baseDir}/${nombre}`;
    await bridge.fs.writeFile(rutaLocal, new TextEncoder().encode(texto));
    return await bridge.invoke<string>('guardar_en_descargas', {
      path: rutaLocal,
      mime: 'text/plain',
      carpeta: 'School Tracker',
      nombre,
    });
  }

  const blob = new Blob([texto], { type: 'text/plain;charset=utf-8' });
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = nombre;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(a.href);
  return null;
}
