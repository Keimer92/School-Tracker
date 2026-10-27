/**
 * bridge.ts — Fachada única de acceso a la plataforma.
 *
 * MOTIVACIÓN (migración Tauri → Wails v3):
 * El frontend-usaba `invoke`/`emit`/`listen` y los plugins de Tauri
 * (~115 imports en 40 archivos). Con esta fachada, el frontend habla con UN
 * contrato propio y el runtime (Tauri o Wails) queda detrás de un adaptador.
 *
 * POR QUÉ ASÍ:
 * - Permite migrar comando por comando sin reescribir las ~25 páginas que
 *   usan la API de plataforma.
 * - Deja un único punto donde cambiar cuando el runtime cambie.
 * - Obliga a que TODA la superficie nativa pase por aquí (fs, diálogos,
 *   rutas, eventos), que es justo lo que hay que portar a Go.
 *
 * USO:
 *   import { bridge } from "../lib/bridge";
 *   const rows = await bridge.invoke<Row[]>("get_students", { gradoId });
 *   await bridge.on("data-updated", (p) => refrescar());
 *
 * REGLA: NUNCA importar directamente de `@tauri-apps/*` ni de `@wailsio/runtime`
 * fuera de `src/lib/bridge/`. Si hace falta algo nuevo, se agrega al contrato
 * y a los dos adaptadores.
 */

// ---------------------------------------------------------------------------
// Tipos del contrato
// ---------------------------------------------------------------------------

export type Unlisten = () => void;

export type DialogKind = "info" | "warning" | "error";

export interface DialogFilter {
  name: string;
  extensions: string[];
}

export interface AskOptions {
  title?: string;
  kind?: DialogKind;
  okLabel?: string;
  cancelLabel?: string;
}

export interface OpenOptions {
  title?: string;
  multiple?: boolean;
  directory?: boolean;
  filters?: DialogFilter[];
}

export interface SaveOptions {
  title?: string;
  defaultPath?: string;
  filters?: DialogFilter[];
}

export interface MkdirOptions {
  recursive?: boolean;
}

export interface AppPaths {
  documents: string;
  appData: string;
  cache: string;
  downloads: string;
}

export interface PlatformWindow {
  /** "main" en la ventana principal; "google-login" en la ventana de OAuth. */
  label: string;
  close(): Promise<void>;
}

export interface BridgeAdapter {
  // --- núcleo ---
  invoke<T = unknown>(command: string, args?: Record<string, unknown>): Promise<T>;
  emit(event: string, payload?: unknown): Promise<void>;
  on(event: string, handler: (payload: any) => void): Promise<Unlisten>;

  // --- diálogos ---
  dialog: {
    ask(message: string, options?: AskOptions): Promise<boolean>;
    message(message: string, options?: AskOptions): Promise<void>;
    open(options: OpenOptions & { multiple: true }): Promise<string[]>;
    open(options?: OpenOptions): Promise<string | null>;
    save(options?: SaveOptions): Promise<string | null>;
  };

  // --- archivos ---
  fs: {
    writeFile(path: string, data: Uint8Array): Promise<void>;
    readFile(path: string): Promise<Uint8Array>;
    mkdir(path: string, options?: MkdirOptions): Promise<void>;
    copyFile(from: string, to: string): Promise<void>;
    exists(path: string): Promise<boolean>;
  };

  // --- rutas ---
  path: {
    documentDir(): Promise<string>;
    appCacheDir(): Promise<string>;
    join(...parts: string[]): Promise<string>;
  };

  // --- sistema ---
  open: {
    url(target: string): Promise<void>;
    path(target: string): Promise<void>;
  };

  app: {
    getVersion(): Promise<string>;
    onBackButton(handler: () => void): Promise<Unlisten>;
  };

  window: {
    current(): PlatformWindow;
  };
}

// ---------------------------------------------------------------------------
// Bus de eventos LOCAL (dentro del frontend)
//
// ⚠️ POR QUÉ EXISTE: en Tauri, `emit`/`listen` eran un bus BIDIRECCIONAL: un
// `emit` hecho en el frontend llegaba a los listeners del frontend. En Wails v3
// NO: `Events.Emit` manda el evento al BACKEND Go, y `Events.On` solo recibe
// los eventos emitidos DESDE Go.
//
// Sin este bus, todo evento emitido por el frontend se perdía: `open-ajustes`
// (Sidebar → ConfiguracionPage), `show-toast` (cualquier página → App.svelte) y
// los `*-updated` que se emiten tras cada guardado (las páginas no se
// refrescaban).
//
// El adaptador se encarga de que `emit`/`on` consulten las DOS fuentes:
// este bus local (JS → JS) y los eventos de Wails (Go → JS).
// ---------------------------------------------------------------------------

type Handler = (payload: any) => void;

const localListeners = new Map<string, Set<Handler>>();

/** Emite un evento a los listeners del frontend. */
export function emitLocal(event: string, payload?: unknown): void {
  const set = localListeners.get(event);
  if (!set) return;
  for (const handler of [...set]) {
    try {
      handler(payload);
    } catch (err) {
      console.error(`[bridge] error en el handler de "${event}":`, err);
    }
  }
}

/** Suscribe un listener del frontend a un evento. */
export function onLocal(event: string, handler: Handler): Unlisten {
  let set = localListeners.get(event);
  if (!set) {
    set = new Set();
    localListeners.set(event, set);
  }
  set.add(handler);
  return () => {
    set!.delete(handler);
    if (set!.size === 0) localListeners.delete(event);
  };
}

// ---------------------------------------------------------------------------
// Instalación del adaptador
// ---------------------------------------------------------------------------

let adapter: BridgeAdapter | null = null;

/**
 * Installa el adaptador de runtime. Lo llama el bootstrap (`main.ts`).
 * En el proyecto Tauri: `installBridge(tauriAdapter)`.
 * En el proyecto Wails:   `installBridge(wailsAdapter)`.
 */
export function installBridge(a: BridgeAdapter): void {
  adapter = a;
}

function impl(): BridgeAdapter {
  if (!adapter) {
    throw new Error(
      "[bridge] No hay adaptador de plataforma instalado. " +
        "Llama a installBridge() en el bootstrap antes de usar la app.",
    );
  }
  return adapter;
}

/** ¿La app corre dentro de un runtime nativo (y no en un navegador pelado)? */
export function tieneBridge(): boolean {
  return adapter !== null;
}

// ---------------------------------------------------------------------------
// API pública
// ---------------------------------------------------------------------------

export const bridge = {
  invoke<T = unknown>(command: string, args?: Record<string, unknown>): Promise<T> {
    return impl().invoke<T>(command, args);
  },

  emit(event: string, payload?: unknown): Promise<void> {
    return impl().emit(event, payload);
  },

  on(event: string, handler: (payload: any) => void): Promise<Unlisten> {
    return impl().on(event, handler);
  },

  dialog: {
    ask: (message: string, options?: AskOptions) => impl().dialog.ask(message, options),
    message: (message: string, options?: AskOptions) => impl().dialog.message(message, options),
    open: ((options?: OpenOptions) => impl().dialog.open(options)) as BridgeAdapter["dialog"]["open"],
    save: (options?: SaveOptions) => impl().dialog.save(options),
  },

  fs: {
    writeFile: (path: string, data: Uint8Array) => impl().fs.writeFile(path, data),
    readFile: (path: string) => impl().fs.readFile(path),
    mkdir: (path: string, options?: MkdirOptions) => impl().fs.mkdir(path, options),
    copyFile: (from: string, to: string) => impl().fs.copyFile(from, to),
    exists: (path: string) => impl().fs.exists(path),
  },

  path: {
    documentDir: () => impl().path.documentDir(),
    appCacheDir: () => impl().path.appCacheDir(),
    join: (...parts: string[]) => impl().path.join(...parts),
  },

  open: {
    url: (target: string) => impl().open.url(target),
    path: (target: string) => impl().open.path(target),
  },

  app: {
    getVersion: () => impl().app.getVersion(),
    onBackButton: (handler: () => void) => impl().app.onBackButton(handler),
  },

  window: {
    current: () => impl().window.current(),
  },
};
