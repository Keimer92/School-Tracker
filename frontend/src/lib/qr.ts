/**
 * Generador de codigos QR (para compartir la conexion con la nube).
 *
 * El QR NO apunta al esquema `schooltracker://`: las camaras de los telefonos
 * no abren QR con esquemas propios. Apunta a una URL **https** del worker
 * (`<worker>/conectar?key=<schoolKey>`) y el worker responde con un 302 al
 * esquema de la app (`schooltracker://conectar?key=...&worker=...`). Asi el
 * mismo QR sirve en cualquier telefono y el link profundo llega solo.
 *
 * Se usa `qrcode-generator` (sin dependencias, ~30 KB) y se devuelve **SVG**
 * en vez de PNG: se ve nitido en cualquier tamano y no necesita canvas.
 */

import qrcode from 'qrcode-generator';

export interface OpcionesQR {
  /** Lado del cuadrado en pixeles (el viewBox escala solo). */
  tam?: number;
  /** Correccion de errores: 'L' | 'M' | 'Q' | 'H'. */
  nivel?: 'L' | 'M' | 'Q' | 'H';
  /** Color del modulo (por defecto, el negro). */
  color?: string;
}

/**
 * Devuelve el SVG del QR como string (para meterlo con `{@html}`).
 *
 * Devuelve `''` si el texto es demasiado largo para un QR (en la practica no
 * pasa: el link del worker son ~60 caracteres).
 */
export function qrSVG(texto: string, opts: OpcionesQR = {}): string {
  const { tam = 220, nivel = 'M', color = '#000000' } = opts;
  if (!texto) return '';

  const qr = qrcode(0, nivel);
  qr.addData(texto);
  qr.make();

  const count = qr.getModuleCount();
  const margen = 2;
  const total = count + margen * 2;

  // Un path por fila: menos nodos que un rect por modulo.
  const partes: string[] = [];
  for (let fila = 0; fila < count; fila++) {
    for (let col = 0; col < count; col++) {
      if (qr.isDark(fila, col)) {
        partes.push(`M${col + margen},${fila + margen}h1v1h-1z`);
      }
    }
  }

  return (
    `<svg xmlns="http://www.w3.org/2000/svg" width="${tam}" height="${tam}" ` +
    `viewBox="0 0 ${total} ${total}" shape-rendering="crispEdges" role="img" ` +
    `aria-label="Codigo QR">` +
    `<rect width="${total}" height="${total}" fill="#ffffff"/>` +
    `<path d="${partes.join('')}" fill="${color}"/>` +
    `</svg>`
  );
}

/**
 * Construye la URL https que se escanea para abrir la app conectada.
 *
 * `workerUrl` es la direccion del worker (sin barra final) y `schoolKey` la
 * credencial del namespace.
 */
export function urlDeConexion(workerUrl: string, schoolKey: string): string {
  const base = (workerUrl || '').trim().replace(/\/+$/, '');
  const key = (schoolKey || '').trim();
  if (!base || !key) return '';
  return `${base}/conectar?key=${encodeURIComponent(key)}`;
}
