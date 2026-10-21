/**
 * Enlaces profundos (deep links).
 *
 * Esquema: `schooltracker://conectar?key=<schoolKey>&worker=<workerUrl>`
 *
 * Sirve para abrir la app YA CONECTADA a la nube sin escribir la clave a mano:
 * en el móvil, un QR o un mensaje con ese link abre la app, conecta con la
 * nube y restaura la base.
 *
 * De dónde llega el enlace:
 *  - **Android**: el Intent (`onCreate` al arrancar, `onNewIntent` si la app ya
 *    estaba abierta). El lado Java lo emite como evento `schooltracker:deeplink`.
 *  - **Escritorio**: la línea de comandos
 *    (`school-tracker.exe schooltracker://conectar?key=...`). Go lo recoge al
 *    arrancar y lo expone con el comando `get_pending_deep_link`.
 *
 * ⚠️ La OPCIÓN 3 (escanear un QR) queda PENDIENTE: este módulo es el punto
 * de extensión natural para engancharla (el QR solo tendría que producir la
 * misma URL).
 */

import { bridge } from "./bridge";

export interface DeepLinkTarget {
  /** School key de la nube. */
  key: string;
  /** URL del worker (opcional: si no viene, se usa el de por defecto). */
  worker: string;
}

/** Nombre del evento con el que Android entrega el Intent. */
export const DEEP_LINK_EVENT = "schooltracker:deeplink";

/**
 * Convierte una URL de deep link en `{key, worker}`.
 * Devuelve `null` si la URL no es válida o no trae key.
 */
export function parseDeepLink(url: string): DeepLinkTarget | null {
  if (!url) return null;
  try {
    const u = new URL(url.trim());
    // Con un esquema propio, el "host" es el destino ('conectar').
    const key = u.searchParams.get("key");
    if (!key) return null;
    const worker = u.searchParams.get("worker") ?? "";
    return { key: key.trim(), worker: worker.trim() };
  } catch {
    return null;
  }
}

/**
 * Registra un handler para los enlaces profundos.
 *
 * Devuelve una función para dejar de escuchar. Es seguro llamarlo una sola vez
 * (por ejemplo en `onMount` de la app).
 */
export function registrarDeepLink(handler: (t: DeepLinkTarget) => void): () => void {
  let unsub: (() => void) | undefined;
  let cancelado = false;

  // 1) Evento desde Android (el Intent llega al JS por el bridge).
  void bridge
    .on(DEEP_LINK_EVENT, (payload: any) => {
      const url = typeof payload === "string" ? payload : payload?.url;
      const t = url ? parseDeepLink(url) : null;
      if (t) handler(t);
    })
    .then((f) => {
      if (cancelado) f();
      else unsub = f;
    })
    .catch(() => {});

  // 2) Enlace pasado por línea de comandos (escritorio). Se consume una vez.
  void bridge
    .invoke<string>("get_pending_deep_link")
    .then((url) => {
      const t = url ? parseDeepLink(url) : null;
      if (t) handler(t);
    })
    .catch(() => {});

  return () => {
    cancelado = true;
    unsub?.();
  };
}

/** Construye la URL de deep link (útil para generar QR o compartir). */
export function buildDeepLink(key: string, worker?: string): string {
  const u = new URL(`schooltracker://conectar`);
  u.searchParams.set("key", key);
  if (worker) u.searchParams.set("worker", worker);
  return u.toString();
}
