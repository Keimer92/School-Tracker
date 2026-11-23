/**
 * bridge/wails.ts — Adaptador de la fachada sobre Wails v3.
 *
 * Es el ÚNICO archivo del proyecto que puede importar `@wailsio/runtime`.
 * Sustituye a `bridge/tauri.ts` (que queda como referencia histórica de la
 * equivalencia de APIs).
 *
 * DIFERENCIAS CLAVE CON TAURI (y por qué el contrato de `bridge.ts` existe):
 *
 * | Necesidad            | Tauri                              | Wails v3                                       |
 * |----------------------|------------------------------------|-----------------------------------------------|
 * | Llamar a un comando  | `invoke('cmd', {args})`             | `Call.ByName('pkg.Svc.Method', args)`         |
 * | Emitir evento       | `emit(ev, payload)`                | `Events.Emit(ev, payload)`                    |
 * | Escuchar evento     | `listen(ev, h)` -> `h({payload})`  | `Events.On(ev, h)` -> `h(payload)`            |
 * | Diálogo sí/no       | `ask()` -> boolean                 | `Dialogs.Question()` -> etiqueta del botón   |
 * | Elegir archivo      | `open()` plugin                    | `Dialogs.OpenFile()`                          |
 * | Guardar archivo     | `save()` plugin                    | `Dialogs.SaveFile()`                          |
 * | Abrir URL           | `openUrl()` plugin                 | `Browser.OpenURL()`                           |
 * | Filesystem          | `plugin-fs` (con scopes)           | **No existe** -> pasa por comandos Go         |
 * | Botón "atrás"       | `onBackButtonPress()`              | **No existe** -> se resuelve como no-op       |
 */

import { Browser, Dialogs, Events } from "@wailsio/runtime";
import { Call as ApiCall } from "../../../bindings/schooltracker/internal/api/service";

import { emitLocal, onLocal } from "../bridge";
import type {
  AskOptions,
  BridgeAdapter,
  OpenOptions,
  PlatformWindow,
  SaveOptions,
  Unlisten,
} from "../bridge";

/**
 * Servicio Go que despacha TODOS los comandos de dominio.
 *
 * Se eligió un único punto de entrada (`ApiService.Call`) en vez de un método
 * Go por comando porque permite portar de a uno: se agrega un handler en Go y
 * el frontend no se toca. Ver `internal/api/service.go`.
 *
 * El binding es GENERADO (`wails3 generate bindings -ts`) y por eso está
 * tipado: si el contrato Go cambia, el `svelte-check` lo avisa.
 */
async function apiCall<T = unknown>(command: string, args?: Record<string, unknown>): Promise<T> {
  const resultado = await ApiCall({ command, args: args ?? {} });
  return resultado as T;
}

/** Implementación real de `dialog.open` (la sobrecarga la castea el contrato). */
async function openImpl(options?: OpenOptions): Promise<string | string[] | null> {
  const elegido = await Dialogs.OpenFile({
    Title: options?.title ?? "",
    CanChooseFiles: !options?.directory,
    CanChooseDirectories: !!options?.directory,
    AllowsMultipleSelection: !!options?.multiple,
    Filters: options?.filters?.map((f) => ({
      DisplayName: f.name,
      Pattern: f.extensions.map((e) => `*.${e}`).join(";"),
    })),
  });
  if (elegido === "") return null;
  return elegido as string | string[];
}

export const wailsAdapter: BridgeAdapter = {
  invoke<T = unknown>(command: string, args?: Record<string, unknown>): Promise<T> {
    return apiCall<T>(command, args);
  },

  async emit(event: string, payload?: unknown): Promise<void> {
    // 1) Bus local del frontend (JS -> JS). Sin esto, `open-ajustes`,
    //    `show-toast` y los `*-updated` se perdian: en Wails, Events.Emit
    //    manda el evento al BACKEND, no a los listeners del frontend.
    emitLocal(event, payload);
    // 2) Al backend Go, por si algun listener de Go esta suscrito.
    if (payload === undefined) {
      await Events.Emit(event as never, undefined as never);
    } else {
      await Events.Emit(event as never, payload as never);
    }
  },

  async on(event: string, handler: (payload: any) => void): Promise<Unlisten> {
    // Suscribirse a las DOS fuentes:
    //  - el bus local (eventos emitidos por el frontend),
    //  - los eventos de Wails (emitidos desde Go: p. ej. el sync de D1).
    const offLocal = onLocal(event, handler);
    // OJO: `Events.On` NO entrega el payload, entrega un `WailsEvent`
    // ({ name, data, sender }). Sin desenvolverlo, todo handler que leyera
    // campos del payload los veía `undefined`: la barra del updater mostraba
    // "NaN MB" y se quedaba en 0 %, y `d1-sync-progress` nunca encontraba
    // `.message`. Acá se normaliza para que las dos fuentes entreguen lo mismo.
    const offWails = Events.On(event as never, ((ev: any) => {
      handler(ev && typeof ev === "object" && "data" in ev ? ev.data : ev);
    }) as never);
    return () => {
      offLocal();
      offWails();
    };
  },

  dialog: {
    async ask(text: string, options?: AskOptions): Promise<boolean> {
      const okLabel = options?.okLabel ?? "Aceptar";
      const cancelLabel = options?.cancelLabel ?? "Cancelar";
      const elegida = await Dialogs.Question({
        Title: options?.title ?? "",
        Message: text,
        Buttons: [
          { Label: okLabel, IsDefault: true },
          { Label: cancelLabel, IsCancel: true },
        ],
      });
      return elegida === okLabel;
    },

    async message(text: string, options?: AskOptions): Promise<void> {
      await Dialogs.Question({
        Title: options?.title ?? "",
        Message: text,
        Buttons: [{ Label: options?.okLabel ?? "OK", IsDefault: true }],
      });
    },

    open: openImpl as BridgeAdapter["dialog"]["open"],

    async save(options?: SaveOptions): Promise<string | null> {
      const elegido = await Dialogs.SaveFile({
        Title: options?.title ?? "",
        Filename: options?.defaultPath ?? "",
        CanChooseFiles: true,
        Filters: options?.filters?.map((f) => ({
          DisplayName: f.name,
          Pattern: f.extensions.map((e) => `*.${e}`).join(";"),
        })),
      });
      return elegido === "" ? null : elegido;
    },
  },

  fs: {
    async writeFile(path: string, data: Uint8Array): Promise<void> {
      await apiCall("fs_write_file", { path, contentBase64: toBase64(data) });
    },

    async readFile(path: string): Promise<Uint8Array> {
      const b64 = await apiCall<string>("fs_read_file_base64", { path });
      return fromBase64(b64);
    },

    async mkdir(path: string, options?: { recursive?: boolean }): Promise<void> {
      await apiCall("fs_mkdir", { path, recursive: options?.recursive ?? false });
    },

    async copyFile(from: string, to: string): Promise<void> {
      await apiCall("fs_copy_file", { from, to });
    },

    async exists(path: string): Promise<boolean> {
      return apiCall<boolean>("fs_exists", { path });
    },
  },

  path: {
    async documentDir(): Promise<string> {
      return apiCall<string>("path_document_dir");
    },

    async appCacheDir(): Promise<string> {
      return apiCall<string>("path_cache_dir");
    },

    async join(...parts: string[]): Promise<string> {
      return apiCall<string>("path_join", { parts });
    },
  },

  open: {
    async url(target: string): Promise<void> {
      await Browser.OpenURL(target);
    },
    async path(target: string): Promise<void> {
      await apiCall<void>("open_path", { path: target });
    },
  },

  app: {
    async getVersion(): Promise<string> {
      return apiCall<string>("app_version");
    },

    async onBackButton(_handler: () => void): Promise<Unlisten> {
      // Wails v3 no expone el botón físico "atrás" de Android.
      // La app lo gestiona con `androidBack.ts` (pila de handlers en JS) y, en
      // el futuro, con un listener en la Activity de Android (Fase 5).
      // Se devuelve un no-op para no romper el contrato.
      return () => {};
    },
  },

  window: {
    current(): PlatformWindow {
      // En Wails no hay ventana auxiliar de OAuth: el flujo de Google usa el
      // navegador del sistema y un servidor local (ver internal/drive).
      return {
        label: "main",
        close: async () => {
          /* sin ventana secundaria que cerrar */
        },
      };
    },
  },
};

// ---------------------------------------------------------------------------
// base64 (el runtime no expone Buffer y `btoa` no sirve con binario)
// ---------------------------------------------------------------------------

function toBase64(bytes: Uint8Array | ArrayLike<number>): string {
  // Acepta tanto un Uint8Array como un array plano de bytes: hay librerias
  // (p. ej. la plantilla de importacion de estudiantes, con SheetJS) que
  // devuelven `XLSX.write(wb, { type: 'array' })`, que es un Array y NO tiene
  // `.subarray`. Sin esto, esa exportacion reventaba antes de llegar a Go.
  const view: Uint8Array =
    bytes instanceof Uint8Array ? bytes : Uint8Array.from(bytes as ArrayLike<number>);
  let bin = "";
  const chunk = 0x8000;
  for (let i = 0; i < view.length; i += chunk) {
    bin += String.fromCharCode(...view.subarray(i, i + chunk));
  }
  return btoa(bin);
}

function fromBase64(b64: string): Uint8Array {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}
