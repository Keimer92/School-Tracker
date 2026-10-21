<script lang="ts">
  /**
   * ModalNubeDrive — Google Drive panel (backup).
   *
   * Replaces the Drive card that lived inside CloudPage and opens with
   * `openCloudPanel('drive')`. It is mounted once in App.svelte, so the sidebar,
   * the Android header or any future page can open it without duplicating the
   * Drive session state.
   *
   * What changed vs the card: "ver details" was a popover because the page had
   * no room; here the latest-backup summary is always visible (moment, size and
   * file), which is what users actually look at.
   *
   * Estética: macOS. Iconos SVG inline (nada de emojis), tarjetas translúcidas
   * con `var(--blur)`, radios 7/12/18px y color siempre desde tokens.
   */
  import { onMount } from 'svelte';
  import { bridge } from '../../lib/bridge';
  import {
    driveSyncService,
    type DriveFile,
    getDriveAccessToken,
    isDriveSettingsLive,
    notifyDriveSessionChanged,
    subscribeDriveSession,
  } from '../../lib/driveSyncService';
  import { isInstantBackupEnabled, setInstantBackupEnabled } from '../../lib/driveInstantBackup';
  import { syncManager, type SyncStatus } from '../../lib/syncService';
  import { navegadorLoginArg } from '../../lib/oauthBrowser';
  import { explicarSignInNativo } from '../../lib/googleSignInError';
  import { setBackAuthInProgress } from '../../lib/androidBack';
  import { isCloudPanelOpen, closeCloudPanel } from '../../lib/cloudPanels.svelte';
  import { t, getLocale } from '../../lib/i18n.svelte';
  import { fmtFechaHoraNica, fmtHoraNica } from '../../lib/fecha';
  import ModalBase from './ModalBase.svelte';

  const DEFAULT_CLIENT_ID = import.meta.env.VITE_GOOGLE_CLIENT_ID || '';
  const STORAGE_KEY = 'schooltracker-google-drive-settings';

  interface DriveSettings {
    clientId: string;
    accessToken: string | null;
    refreshToken: string | null;
    tokenExpiry: number | null;
    googleUserEmail: string | null;
    googleUserName: string | null;
    googleUserProfilePic: string | null;
  }

  let settings: DriveSettings = $state({
    clientId: DEFAULT_CLIENT_ID,
    accessToken: null, refreshToken: null, tokenExpiry: null,
    googleUserEmail: null, googleUserName: null, googleUserProfilePic: null,
  });

  let syncStatus = $state({
    status: 'idle' as SyncStatus,
    lastSync: null as string | null,
    lastSyncDetails: null as string | null,
    message: null as string | null,
    downloadProgress: null as { loaded: number; total: number; pct: number } | null,
    uploadProgress: null as { loaded: number; total: number; pct: number } | null,
    lastUpload: null as string | null,
    lastUploadBytes: null as number | null,
    lastUploadFile: null as { when: string | null; bytes: number | null; name: string | null } | null,
  });

  let isFetchingFiles = $state(false);
  let isAuthLoading = $state(false);
  let syncFiles: DriveFile[] = $state([]);
  let instantBackupOn = $state(isInstantBackupEnabled());
  let imgError = $state(false);
  let authHandled = false;
  /**
   * El usuario tocó "Cancelar" en este intento.
   *
   * El selector NATIVO de cuentas no se puede cerrar por código, así que su
   * resultado llega igual después de cancelar. Sin esta flag, un login cancelado
   * se concretaba solo (el `while` del sondeo seguía escuchando y
   * `handleGoogleNativeResult` procesaba el resultado).
   */
  let authCancelled = false;

  /**
   * ¿La sesión está REALMENTE viva?
   *
   * Dos cosas se corrigieron acá:
   *
   * 1. Antes era `!!settings.accessToken`, que solo miraba que el string no
   *    estuviera vacío. Ese string sobrevive una hora después de expirar, así que
   *    el modal decía "conectado" mientras la API devolvía 401 en cada llamada.
   * 2. Después pasó a `isDriveSessionLive()`, que lee `localStorage` de forma
   *    imperativa. Un `$derived` así NO se recalcula nunca (el storage no es
   *    dependencia reactiva): quedaba clavado en el valor inicial y el modal nunca
   *    cambiaba del formulario al panel de "ya conectado", aunque el login
   *    hubiera funcionado.
   *
   * Por eso usa la versión PURA y le pasa el `$state` de `settings`: con eso la
   * dependencia es reactiva y el derivado se recalcula al guardar la sesión.
   */
const isConnected = $derived(isDriveSettingsLive(settings));
  /**
   * Rastro de POR QUÉ `isConnected` es falso, visible solo en la pantalla de
   * vinculación.
   *
   * Los cuatro motivos posibles son distinguibles a simple vista: con esto no
   * hace falta adivinar si el login falló, si el token no llegó, si el refresh
   * falta o si el vencimiento se calculó como `NaN` (pasa si la respuesta del
   * endpoint de tokens no trae `expires_in`).
   */
  const porQueNoConectado = $derived.by(() => {
    if (isConnected) return '';
    if (!settings.accessToken && !settings.refreshToken) return 'sin tokens';
    if (!settings.accessToken) return 'llegó refresh pero NO access';
    if (!settings.refreshToken) return 'llegó access pero NO refresh';
    if (typeof settings.tokenExpiry !== 'number' || Number.isNaN(settings.tokenExpiry)) {
      return 'tokenExpiry inválido: ' + String(settings.tokenExpiry);
    }
    return `expiró hace ${Math.round((Date.now() - settings.tokenExpiry) / 60000)} min`;
  });
  /**
   * Conectado, pero sin forma de renovar solo.
   *
   * En Android esto NO aplica: la sesión se vincula con una credencial de
   * DISPOSITIVO que Play Services reemite sola (`tokenNativoAndroid` en
   * `driveSyncService`), así que ahí la ausencia de refresh token es lo normal y
   * no un problema. Avisarlo igual mostraba un cartel falso ("va a expirar en
   * 1 hora") y empujaba a revincular en bucle justo después de haberse vinculado.
   *
   * En escritorio sí importa: el OAuth pide `access_type=offline` y, si Google no
   * entrega el refresh token, la sesión muere a la hora de verdad.
   */
  const isAndroid = /Android/i.test(navigator.userAgent);
  const sinRenovacionAutomatica = $derived(isConnected && !settings.refreshToken && !isAndroid);

  /**
   * Rastro de depuración del estado de la sesión (`[dbg] …`).
   *
   * Es útil para diagnosticar "por qué me pide Conectar si ya me vinculé", pero
   * es texto interno ("llegó access pero NO refresh"): en una build de producción
   * el usuario no tiene por qué verlo. `import.meta.env.DEV` lo compila fuera de
   * la release, así que sigue estando para desarrollar sin ensuciar la UI.
   */
  const mostrarDiagnostico = import.meta.env.DEV;

  /**
   * Iconos SVG inline.
   *
   * Nada de emojis: cada glifo es de trazo (`stroke`, `currentColor`) con la
   * misma caja 24×24, para que todos los iconos del panel se alineen.
   */
  const SVG = (paths: string, size = 16) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO = {
    nube: SVG('<path d="M6.9 18.5h10.2a3.9 3.9 0 0 0 .4-7.78 5.6 5.6 0 0 0-10.7-1.1A4.4 4.4 0 0 0 6.9 18.5z"/>', 30),
    aviso: SVG('<path d="M12 4.3 2.9 20h18.2z"/><path d="M12 10.2v4"/><path d="M12 17.2h.01"/>', 16),
    error: SVG('<circle cx="12" cy="12" r="8.8"/><path d="M12 7.6v5"/><path d="M12 16.1h.01"/>', 16),
    llave: SVG('<circle cx="8" cy="12" r="3.6"/><path d="M11.6 12H21M18 12v3.2M15.2 12v2.4"/>', 16),
    wifi: SVG('<path d="M4.6 9.6a11 11 0 0 1 14.8 0"/><path d="M7.6 12.8a7 7 0 0 1 8.8 0"/><path d="M10.5 16a3 3 0 0 1 3 0"/><path d="M12 19.4h.01"/>', 16),
    refrescar: SVG('<path d="M20.4 12a8.4 8.4 0 0 1-14.8 5.6M3.6 12a8.4 8.4 0 0 1 14.8-5.6"/><path d="M18.4 3.2v3.6h-3.6M5.6 20.8v-3.6h3.6"/>', 15),
    subir: SVG('<path d="M20.5 15.5v3a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2v-3"/><path d="m7.5 8.5 4.5-4.5 4.5 4.5"/><path d="M12 4v11"/>', 18),
    restaurar: SVG('<path d="M3.6 12a8.4 8.4 0 0 1 14.8-5.6"/><path d="M18.4 3.2v3.6h-3.6"/><path d="M20.4 12a8.4 8.4 0 0 1-14.8 5.6"/><path d="M5.6 20.8v-3.6h3.6"/>', 15),
    borrar: SVG('<path d="M4.5 6.5h15"/><path d="M9.5 6.5V4.8a1.3 1.3 0 0 1 1.3-1.3h2.4a1.3 1.3 0 0 1 1.3 1.3v1.7"/><path d="M6.5 6.5 7.3 19a1.6 1.6 0 0 0 1.6 1.5h6.2a1.6 1.6 0 0 0 1.6-1.5l.8-12.5"/><path d="M10.4 10.2v6.4M13.6 10.2v6.4"/>', 15),
    rayo: SVG('<path d="M13.2 2.8 5.4 13.4h5.6l-.6 7.8 7.8-10.6h-5.6z"/>', 13),
    usuario: SVG('<circle cx="12" cy="8.4" r="3.8"/><path d="M4.8 20.2a7.2 7.2 0 0 1 14.4 0"/>', 16),
    google: SVG('<path d="M20.6 12.2c0-.6-.06-1.2-.16-1.8H12v3.4h4.8a4.1 4.1 0 0 1-1.8 2.7"/><path d="M12 21c2.7 0 5-.9 6.6-2.4l-3.2-2.5a5.2 5.2 0 0 1-7.7-2.7"/><path d="M7.7 13.4a5.9 5.9 0 0 1 0-2.8L4.5 8.1a9 9 0 0 0 0 7.8z"/><path d="M12 6.6c1.5 0 2.8.5 3.8 1.5l2.8-2.8A9 9 0 0 0 4.5 8.1l3.2 2.5A5.2 5.2 0 0 1 12 6.6z"/>', 16),
    reloj: SVG('<circle cx="12" cy="12" r="8.6"/><path d="M12 7.3V12l3.1 1.9"/>', 15),
    base: SVG('<ellipse cx="12" cy="6.2" rx="7.4" ry="3"/><path d="M4.6 6.2v11.6c0 1.65 3.31 3 7.4 3s7.4-1.35 7.4-3V6.2"/><path d="M4.6 12c0 1.65 3.31 3 7.4 3s7.4-1.35 7.4-3"/>', 15),
    desconectar: SVG('<path d="M9.2 3.6v5.2M14.8 3.6v5.2"/><path d="M6.6 8.8h10.8v3a5.4 5.4 0 0 1-10.8 0z"/><path d="M12 17.2v3.2"/><path d="M3.5 3.5 20.5 20.5"/>', 15),
    info: SVG('<circle cx="12" cy="12" r="8.8"/><path d="M12 11.2v5"/><path d="M12 7.9h.01"/>', 16),
  };

  /**
   * Quita los emojis de un texto traducido.
   *
   * Las claves de i18n ya traen glifos (☁️, ⚠️, 💾…) y los locales son la fuente
   * de verdad: no se tocan. Pero en la UI todo icono es SVG, así que el emoji
   * se borra del texto y el glifo SVG pone el color y el peso.
   */
  const EMOJI_RE = /[\u{1F000}-\u{1FAFF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}\u{2300}-\u{23FF}\u{21BB}\u{21EA}\u{FE0F}\u{200D}]/gu;
  function sinEmoji(texto: string): string {
    return texto.replace(EMOJI_RE, '').replace(/[ \t]{2,}/g, ' ').trim();
  }

  function fmtBytes(n: number): string {
    if (n >= 1048576) return (n / 1048576).toFixed(1) + ' MB';
    if (n >= 1024) return (n / 1024).toFixed(0) + ' KB';
    return n + ' B';
  }
  function fmtSize(bytes: number): string {
    return (bytes / 1024).toFixed(1) + ' KB';
  }
  function fmtDate(iso: string): string {
    if (!iso) return '—';
    return fmtFechaHoraNica(iso, getLocale()) || '—';
  }
  /**
   * "Hoy 10:40 p.m." si es de hoy, si no la fecha y hora completas.
   *
   * Se sigue comparando con `toDateString` a propósito: es una coincidencia de
   * CALENDARIO local, no un formateo, y `Intl` no tiene equivalente. El formato
   * de lo que se muestra sí sale del módulo central (`lib/fecha.ts`).
   */
  function fmtMomento(iso: string | null | undefined): string {
    if (!iso) return '—';
    const d = new Date(iso);
    if (isNaN(d.getTime())) return '—';
    const hoy = new Date();
    const mismoDia = d.toDateString() === hoy.toDateString();
    return mismoDia
      ? `${t('cloud.hoy')} ${fmtHoraNica(d, getLocale())}`
      : fmtFechaHoraNica(d, getLocale());
  }
  function mensajeError(error: unknown): string {
    return error instanceof Error ? error.message : String(error);
  }

  /** Latest backup moment: the one confirmed in the cloud if present, else the local one. */
  let driveUltimoRespaldo = $derived.by(() => {
    const f = syncStatus.lastUploadFile;
    if (f?.when) return { when: f.when, bytes: f.bytes, name: f.name };
    return { when: syncStatus.lastUpload ?? null, bytes: syncStatus.lastUploadBytes ?? null, name: null };
  });

  $effect(() => { if (settings.googleUserProfilePic) imgError = false; });

  function loadSettings() {
    try {
      const stored = localStorage.getItem(STORAGE_KEY);
      if (stored) {
        const parsed = JSON.parse(stored);
        settings = { ...settings, ...parsed };
        settings.clientId = parsed.clientId || DEFAULT_CLIENT_ID;
      }
    } catch {}
  }

  function saveSettings() {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(settings));
    // Avisa al resto de la app (card del sidebar, chips, barra superior) de que
    // la sesión cambió. `driveSyncService` dispara el mismo evento en SUS
    // escrituras, pero este modal escribe por su cuenta al iniciar sesión: sin
    // esto, el login desde acá no se reflejaba en ningún otro lugar hasta que
    // el servicio tocara el storage.
    notifyDriveSessionChanged();
  }

  /**
   * Token de acceso para las llamadas de ESTE modal.
   *
   * Antes este archivo tenía su propia copia de `refreshAccessToken` y
   * `getValidToken`, y la política era la OPUESTA a la de `driveSyncService`:
   *
   *   · ante CUALQUIER respuesta no-OK (incluidas 429/5xx) vaciaba el token, así
   *     que un error pasajero de Google cerraba la sesión y obligaba a un
   *     re-login sin motivo;
   *   · ante un fallo de red (el caso típico en Android cuando la app queda en
   *     segundo plano y el WebView se suspende) NO vaciaba nada, dejando un
   *     `accessToken` vencido y lleno: la UI seguía diciendo "conectado" y cada
   *     llamada a la API devolvía 401. De ahí el "se desconectó solo pero marca
   *     conectado y el modal no responde".
   *
   * Ahora no hay lógica duplicada: se delega en `driveSyncService`, que ya
   * distingue transitorio de definitivo, y se guarda el `motivo` para poder
   * explicarle al usuario qué pasó en vez de dejar el modal mudo.
   */
  async function getValidToken(): Promise<string | null> {
    const r = await getDriveAccessToken();
    if (r.token) {
      sesionFallida = '';
    } else {
      sesionFallida = r.motivo === 'ok' ? 'transitorio' : r.motivo;
      reloadSettings();
    }
    return r.token;
  }

  /**
   * Credencial de dispositivo de Drive (Android).
   *
   * Reemplaza el canje del `serverAuthCode` por tokens. Ese canje no podía pedir
   * `access_type=offline`, así que Google solo entregaba el refresh token en la
   * primera autorización y la sesión moría a la hora. Con la credencial de
   * dispositivo no hay código ni refresh que perder: Play Services reemite sola.
   */
  async function pedirTokenNativo(): Promise<{ ok: boolean; accessToken?: string; error?: string }> {
    if (!isAndroid) return { ok: false, error: 'solo Android' };
    try {
      await bridge.invoke('gd_request_drive_token');
    } catch (e) {
      return { ok: false, error: String(e) };
    }
    const deadline = Date.now() + 30000;
    while (Date.now() < deadline) {
      await new Promise((r) => setTimeout(r, 500));
      try {
        const raw = await bridge.invoke<string | null>('gd_take_drive_token_result');
        if (!raw) continue;
        return JSON.parse(raw);
      } catch (e) {
        return { ok: false, error: String(e) };
      }
    }
    return { ok: false, error: 'timeout esperando la credencial nativa' };
  }

  /**
   * Motivo del último fallo de sesión, para el aviso. Vacío = todo bien.
   * `transitorio` NO es "desconectado": la sesión sigue viva y conviene reintentar.
   */
  let sesionFallida = $state<'' | 'transitorio' | 'revocada' | 'sin-refresh'>('');

  /** Vuelve a leer `localStorage`: el estado local pudo quedar viejo. */
  function reloadSettings() {
    try {
      const raw = localStorage.getItem(STORAGE_KEY);
      if (raw) settings = { ...settings, ...JSON.parse(raw) };
    } catch {}
  }

  async function initGoogleAuth(forceSelectAccount: boolean = false) {
    if (!settings.clientId) { await bridge.emit('show-toast', { message: t('cloud.noClientId'), type: 'error' }); return; }
    /**
     * `authHandled` se resetea al EMPEZAR cada intento.
     *
     * Antes quedaba en `true` para siempre después del primer login exitoso
     * (se ponía en las líneas del intercambio de código y no lo bajaba nadie).
     * Como el modal está montado una sola vez en `App.svelte`, el SEGUNDO intento
     * moría en el acto:
     *
     *   1. `gd_take_last_native_result` devuelve el resultado
     *   2. `handleGoogleNativeResult` → línea `if (authHandled) return;`
     *   3. sale SIN limpiar `isAuthLoading` y SIN avisar nada
     *   4. el polling ve `authHandled` y sale por el `break`
     *   5. el aviso de timeout no se dispara, porque dice `&& !authHandled`
     *
     * Resultado: el botón queda en "Conectando" para siempre, sin error. Es el
     * mismo auto-bloqueo que ya se había corregido una vez en este archivo
     * (ver AGENTS.md → GOTCHAs del sign-in nativo), regresó por la misma causa:
     * la flag se sube antes de terminar y nunca se baja.
     */
    authHandled = false;
    authCancelled = false;
    isAuthLoading = true;
    if (isAndroid) {
      // Native account picker: the app never loses the foreground, which avoids
      // Android freezing the process and killing the TCP server / deep link.
      try {
        await bridge.invoke('gd_start_native_signin', { serverClientId: settings.clientId });
      } catch (e) {
        console.error('Native Google Auth failed:', e);
        await bridge.emit('show-toast', { message: t('cloud.error.selectorGoogle', { e: String(e) }), type: 'error' });
        isAuthLoading = false;
        return;
      }
      // Fallback polling: if a WebView reload dropped the event, the result is still
      // sitting in MainActivity.
      const deadline = Date.now() + 180000;
      let gotResult = false;
      // El selector nativo no se cierra por código: tras "Cancelar" el bottom
      // sheet sigue ahí y su resultado llega igual. El chequeo corta el sondeo
      // ANTES de consumir el resultado, así que un login cancelado no se concreta
      // y además el resultado queda en el slot del lado nativo para el próximo
      // intento (que empieza con `authCancelled = false`).
      while (Date.now() < deadline && !authCancelled) {
        await new Promise((r) => setTimeout(r, 1000));
        if (authCancelled || authHandled) break;
        try {
          const res = await bridge.invoke<string | null>('gd_take_last_native_result');
          if (res) {
            gotResult = true;
            handleGoogleNativeResult(res);
            break;
          }
        } catch (e) {
          console.error('[NativePoll] invoke falló:', e);
        }
      }
      if (!gotResult && !authHandled && !authCancelled) {
        isAuthLoading = false;
        await bridge.emit('show-toast', { message: t('cloud.error.timeoutSelector'), type: 'error' });
      }
      return;

    }
    setBackAuthInProgress(true);
    try {
      const port = 51733;
      const redirectUri = `${isAndroid ? 'http://127.0.0.1' : 'http://localhost'}:${port}/callback`;
      const authUrl = `https://accounts.google.com/o/oauth2/v2/auth?client_id=${settings.clientId}&redirect_uri=${encodeURIComponent(redirectUri)}&response_type=code&scope=${encodeURIComponent('https://www.googleapis.com/auth/drive.file https://www.googleapis.com/auth/userinfo.email https://www.googleapis.com/auth/userinfo.profile')}&access_type=offline&prompt=${forceSelectAccount ? 'select_account' : 'consent'}`;
      const code = await bridge.invoke<string>('gd_open_auth_webview', { url: authUrl, browser: navegadorLoginArg() });
      // `!authCancelled`: cancelar limpia el código del lado de Rust, pero si el
      // canje llegara igual (carrera) el login cancelado se concretaba solo.
      if (code && !authHandled && !authCancelled) {
        authHandled = true;
        await exchangeCode(code, redirectUri);
      }
    } catch (e) {
      // Si el usuario canceló, el error es el propio aborto del flujo: ya avisó
      // "Cancelada" y no corresponde un segundo toast rojo ("no se pudo
      // autenticar") por algo que el usuario hizo a propósito.
      if (!authHandled && !authCancelled) {
        console.error('Google Auth failed:', e);
        await bridge.emit('show-toast', { message: t('cloud.error.autenticar', { e: String(e) }), type: 'error' });
      }
    } finally { isAuthLoading = false; setBackAuthInProgress(false); }
  }

  // Result of the native Google picker: MainActivity emits a CustomEvent on
  // window and, when the global exists, a Tauri event with the same name.
  function handleGoogleNativeResult(detail: unknown) {
    let res: any = detail;
    if (typeof res === 'string') {
      try { res = JSON.parse(res); } catch { return; }
    }
    if (!res) return;
    // Este camino lo puede llamar el EVENTO (no solo el sondeo), y el evento
    // llega aunque el usuario haya cancelado: el selector nativo no se cierra
    // por código. Sin este corte, cancelar no cancelaba nada.
    if (authCancelled) return;
    if (!res.ok) {
      if (!authHandled && !res.cancelled) {
        // `explicarSignInNativo` traduce el `statusCode` (el 10 es DEVELOPER_ERROR:
        // el cliente OAuth de Android no está registrado en GCP con este paquete +
        // SHA-1). Antes se imprimía el código pelado y no decía nada.
        bridge.emit('show-toast', { message: explicarSignInNativo(res.statusCode, res.error), type: 'error' });
      }
      isAuthLoading = false;
      return;
    }
    if (authHandled) return;
    // ⚠️ Ya NO se canjea `res.serverAuthCode` por tokens. Ese canje no puede
    // pedir `access_type=offline`, así que Google solo entregaba el refresh token
    // en la primera autorización y la sesión moría a la hora.
    //
    // Ahora, con la identidad ya resuelta, se pide una credencial de DISPOSITIVO
    // a Play Services: no hay código ni refresh que perder, y Google la reemite
    // solo cuando vence. Se pasa el PERFIL COMPLETO porque, al no canjear el
    // código, esta es la única fuente de nombre y foto (ver `vincularConTokenNativo`).
    authHandled = true;
    void vincularConTokenNativo(res);
  }

  /**
   * Guarda la credencial de dispositivo como sesión de Drive.
   *
   * El perfil (email, nombre, foto) sale del SELECTOR NATIVO: la credencial de
   * dispositivo no trae esos datos, y son los que generan el tag del nombre de
   * archivo en Drive. Sin eso los respaldos se guardarían como "default" y
   * dejarían de encontrar los anteriores.
   *
   * ⚠️ Acá NO se llama a `fetchUserInfo`: el scope pedido es `drive.file`, que no
   * habilita `oauth2/v2/userinfo`, así que esa petición daba 403 y solo se salvaba
   * por el `email` que ya venía del picker (era una llamada muerta). El camino de
   * escritorio sí la usa en `exchangeCode`, porque ahí el OAuth pide además
   * `userinfo.email` y `userinfo.profile`.
   */
  async function vincularConTokenNativo(perfil: { email?: string; displayName?: string; photoUrl?: string }) {
    isAuthLoading = true;
    const r = await pedirTokenNativo();
    if (!r.ok || !r.accessToken) {
      isAuthLoading = false;
      authHandled = false;
      await bridge.emit('show-toast', { message: `${t('cloud.error.credencialDrive')}: ${r.error ?? ''}`, type: 'error' });
      return;
    }
    settings.accessToken = r.accessToken;
    // Sin refresh token a propósito: en Android la renovación la hace Play
    // Services. `getValidToken` lo tiene en cuenta y vuelve a pedir la credencial.
    settings.refreshToken = null;
    settings.tokenExpiry = Date.now() + 3300 * 1000;
    // Cada campo se pisa solo si el picker lo trajo: así un dato que falte no
    // borra el que ya estaba guardado.
    if (perfil.email) settings.googleUserEmail = perfil.email;
    if (perfil.displayName) settings.googleUserName = perfil.displayName;
    if (perfil.photoUrl) settings.googleUserProfilePic = perfil.photoUrl;
    saveSettings();
    await bridge.emit('show-toast', { message: t('cloud.toast.vinculado'), type: 'success' });
    isAuthLoading = false;
    await refreshFiles();
  }

  async function exchangeCode(code: string, redirectUri: string) {
    const clientSecret = import.meta.env.VITE_GOOGLE_CLIENT_SECRET || '';
    isAuthLoading = true;
    try {
      const resp = await fetch('https://oauth2.googleapis.com/token', {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
        body: new URLSearchParams({ code, client_id: settings.clientId, client_secret: clientSecret, redirect_uri: redirectUri, grant_type: 'authorization_code' }),
      });
      if (!resp.ok) throw new Error(`Token exchange failed: ${resp.statusText}`);
      const data = await resp.json();
      settings.accessToken = data.access_token;
      settings.refreshToken = data.refresh_token || settings.refreshToken;
      settings.tokenExpiry = Date.now() + (data.expires_in * 1000);
      saveSettings();
      await fetchUserInfo(data.access_token);
      await bridge.emit('show-toast', { message: t('cloud.toast.vinculado'), type: 'success' });
      await refreshFiles();
    } catch (e) {
      console.error('Token exchange failed:', e);
      await bridge.emit('show-toast', { message: t('cloud.error.vincular'), type: 'error' });
    } finally { isAuthLoading = false; }
  }

  async function fetchUserInfo(token: string) {
    try {
      const resp = await fetch('https://www.googleapis.com/oauth2/v2/userinfo', { headers: { Authorization: `Bearer ${token}` } });
      if (resp.ok) {
        const data = await resp.json();
        settings.googleUserEmail = data.email || null;
        settings.googleUserName = data.name || null;
        settings.googleUserProfilePic = data.picture || null;
        saveSettings();
      }
    } catch {}
  }

  async function cancelAuth() {
    setBackAuthInProgress(false);
    // Corta el sondeo del sign-in nativo y descarta el resultado que llegue
    // después: el bottom sheet de Google no se puede cerrar por código.
    authCancelled = true;
    try { await bridge.invoke('gd_cancel_oauth'); } catch {}
    isAuthLoading = false;
    await bridge.emit('show-toast', { message: t('cloud.toast.cancelada'), type: 'info' });
  }

  async function disconnect() {
    // Se vacían TODOS los campos de sesión, no solo los tokens: si sobrevive
    // alguno (el email o la foto) el bloque de "cuenta" seguía mostrando datos
    // de una sesión que ya no existe, y eso es lo que hacía confuso al modal.
    settings.accessToken = null;
    settings.refreshToken = null;
    settings.tokenExpiry = null;
    settings.googleUserEmail = null;
    settings.googleUserName = null;
    settings.googleUserProfilePic = null;
    // Estado de la UI: sin esto el modal podía quedar con la lista de respaldos
    // de la sesión anterior y con el spinner de autenticación levantado.
    syncFiles = [];
    sesionFallida = '';
    isAuthLoading = false;
    isFetchingFiles = false;
    imgError = false;
    authHandled = false;
    // `cargoAlAbrir` se resetea para que al volver a vincular se recargue la
    // lista; si queda en `true`, el efecto de apertura no vuelve a disparar.
    cargoAlAbrir = false;
    saveSettings();
    await bridge.emit('show-toast', { message: t('cloud.toast.desconectado'), type: 'success' });
  }

  async function refreshFiles() {
    isFetchingFiles = true;
    try {
      const token = await getValidToken();
      if (token) {
        syncFiles = await driveSyncService.listSyncFiles(token);
        // The list comes sorted by most recent (modifiedTime): the first entry is the
        // real last backup in the cloud. It is mirrored into the global state so
        // the sidebar card and chips can show moment + size.
        driveSyncService.setLastUploadFromDrive(syncFiles[0] ?? null);
      } else {
        /**
         * Antes no había `else`: sin token la lista quedaba vacía y el modal
         * parecía muerto, sin error ni spinner. Ahora se distingue el motivo,
         * porque no es lo mismo perder la sesión que no tener red:
         *
         *  · `transitorio` → la sesión sigue viva, solo faltó red. Decir
         *    "desconectado" haría rehacer un login que no hace falta.
         *  · `revocada` / `sin-refresh` → hay que volver a iniciar sesión.
         */
        syncFiles = [];
        sesionFallida = sesionFallida || 'transitorio';
      }
    } catch (e) {
      await bridge.emit('show-toast', { message: t('cloud.error.refrescar', { e: mensajeError(e) }), type: 'error' });
    } finally { isFetchingFiles = false; }
  }

  /** Toggles the instant Drive backup after every save. */
  async function toggleInstantBackup() {
    const next = !instantBackupOn;
    instantBackupOn = next;
    setInstantBackupEnabled(next);
    await bridge.emit('show-toast', {
      message: next ? t('cloud.toast.instantOn') : t('cloud.toast.instantOff'),
      type: next ? 'success' : 'info',
    });
  }

  /** Native system confirmation (Tauri ask). Runs `action` only when accepted. */
  async function confirm(msg: string, title: string, action: () => Promise<void>) {
    const ok = await bridge.dialog.ask(msg, { title, kind: 'warning', okLabel: t('comun.confirmar'), cancelLabel: t('comun.cancelar') });
    if (ok) await action();
  }

  async function requestRestore(file: DriveFile) {
    confirm(t('cloud.ask.restaurarMensaje', { name: file.name }), t('cloud.ask.restaurarTitulo'), async () => {
      try {
        await driveSyncService.pullById(file.id);
        await bridge.emit('show-toast', { message: t('cloud.toast.restaurado'), type: 'success' });
      } catch (e) {
        await bridge.emit('show-toast', { message: t('cloud.error.restaurar', { e: mensajeError(e) }), type: 'error' });
      }
    });
  }

  async function requestDelete(file: DriveFile) {
    confirm(t('cloud.ask.eliminarMensaje', { name: file.name }), t('cloud.ask.eliminarTitulo'), async () => {
      const token = await getValidToken();
      if (!token) return;
      await fetch(`https://www.googleapis.com/drive/v3/files/${file.id}`, { method: 'DELETE', headers: { Authorization: `Bearer ${token}` } });
      syncFiles = syncFiles.filter(f => f.id !== file.id);
      await bridge.emit('show-toast', { message: t('cloud.toast.eliminado'), type: 'success' });
    });
  }

  async function crearRespaldo() {
    try {
      await driveSyncService.pushAll();
      await refreshFiles();
    } catch (e) {
      await bridge.emit('show-toast', { message: t('cloud.error.crearRespaldo', { e: mensajeError(e) }), type: 'error' });
    }
  }

  /**
   * The Drive list is re-read when the modal opens: it can sit on screen for
   * minutes and the listing goes stale (and the local "last upload" time may not
   * match the real last backup in the cloud).
   */
  let cargoAlAbrir = false;
  $effect(() => {
    if (!abierto) { cargoAlAbrir = false; return; }
    if (cargoAlAbrir || !isConnected) return;
    cargoAlAbrir = true;
    void refreshFiles();
  });

  /**
   * El token se renueva SOLO desde `driveSyncService` (respaldos, sync, refresh
   * del propio modal). Como esas escrituras ocurren en otro módulo, este `$state`
   * se quedaba viejo: había que volver a leer `localStorage` para enterarse.
   * Sin esto, el modal seguía mostrando "conectado" con un token vencido mucho
   * después de que el servicio lo hubiera renovado.
   */
  $effect(() => subscribeDriveSession(() => {
    reloadSettings();
    // `settings` se acaba de reasignar en `reloadSettings`, así que `isConnected`
    // ya es `true` si hay sesión viva y la lista se puede recargar sola.
    if (abierto && isConnected) { cargoAlAbrir = false; }
  }));

  onMount(() => {
    const unsub = syncManager.subscribe((state) => { syncStatus = state; });
    loadSettings();
    // Recovers a half-finished login: if the WebView reloaded during the OAuth
    // flow the code is still stored in Rust, so it can be resumed as-is.
    void (async () => {
      if (!settings.accessToken && !isAuthLoading) {
        try {
          const hasCode = await bridge.invoke<boolean>('gd_has_pending_oauth_code');
          if (hasCode) {
            isAuthLoading = true;
            setBackAuthInProgress(true);
            const code = await bridge.invoke<string>('gd_wait_oauth_code', { timeoutSecs: 10 });
            const port = 51733;
            const pendingRedirect = `${isAndroid ? 'http://127.0.0.1' : 'http://localhost'}:${port}/callback`;
            if (code && !authHandled) {
              authHandled = true;
              await exchangeCode(code, pendingRedirect);
            }
            isAuthLoading = false;
            setBackAuthInProgress(false);
          }
        } catch {}
      }
    })();

    if (!isAndroid) return unsub;
    // Android deep link: MainActivity emits 'oauth-callback-android' as a
    // CustomEvent on window and, when the global exists, via Tauri event.emit.
    const handleNativeAuthCode = (code: string) => {
      if (!code || authHandled) return;
      authHandled = true;
      bridge.invoke('gd_cancel_oauth').catch(() => {});
      exchangeCode(code, 'http://127.0.0.1:51733/callback');
    };
    const nativeHandler = (e: Event) => handleNativeAuthCode((e as CustomEvent<string>).detail ?? '');
    const googleResultHandler = (e: Event) => handleGoogleNativeResult((e as CustomEvent<unknown>).detail);
    let unsub1: (() => void) | null = null;
    let unsub2: (() => void) | null = null;
    bridge.on('oauth-callback-android', (payload: any) => handleNativeAuthCode(payload)).then((u) => { unsub1 = u; }).catch(() => {});
    bridge.on('google-native-auth-result', (payload: any) => handleGoogleNativeResult(payload)).then((u) => { unsub2 = u; }).catch(() => {});
    window.addEventListener('oauth-callback-android', nativeHandler);
    window.addEventListener('google-native-auth-result', googleResultHandler);
    return () => {
      unsub();
      window.removeEventListener('oauth-callback-android', nativeHandler);
      window.removeEventListener('google-native-auth-result', googleResultHandler);
      unsub1?.();
      unsub2?.();
    };
  });

  const abierto = $derived(isCloudPanelOpen('drive'));
</script>

<ModalBase
  {abierto}
  titulo={t('cloud.driveTitulo')}
  subtitulo={t('cloud.driveSubtitulo')}
  ancho="100%"
  anchoMaximo="1100px"
  ajustarAltura
  onCerrar={closeCloudPanel}
>
  {#if syncStatus.status === 'error' && syncStatus.message}
    <div class="tarjeta alerta alerta-peligro">
      <div class="alerta-titulo">
        <span class="ic">{@html ICONO.error}</span>
        {t('cloud.errorSync.titulo')}
      </div>
      <div class="alerta-msg">{syncStatus.message}</div>
    </div>
  {/if}

  <!--
    Aviso de sesión caída o temporalmente inalcanzable.

    Sin esto el modal quedaba mudo: la lista salía vacía sin explicación, con
    el mismo aspecto que "no tenés respaldos". Y el caso de red, que en Android
    pasa cada vez que la app vuelve del segundo plano, NO es una sesión perdida:
    decirlo como tal empujaba a un re-login innecesario.
  -->
  {#if sinRenovacionAutomatica}
    <div class="tarjeta alerta alerta-aviso">
      <div class="alerta-titulo">
        <span class="ic">{@html ICONO.llave}</span>
        {t('cloud.sinRefresh.titulo')}
      </div>
      <div class="alerta-msg">{t('cloud.sinRefresh.desc')}</div>
      <button class="btn-secundario chico" onclick={() => initGoogleAuth(true)} type="button">
        <span class="ic">{@html ICONO.refrescar}</span>
        <span>{t('cloud.sinRefresh.reintentar')}</span>
      </button>
    </div>
  {/if}

  {#if sesionFallida === 'transitorio'}
    <div class="tarjeta alerta alerta-info">
      <div class="alerta-titulo">
        <span class="ic">{@html ICONO.wifi}</span>
        {t('cloud.sesion.transitoria')}
      </div>
    </div>
  {:else if sesionFallida === 'revocada' || sesionFallida === 'sin-refresh'}
    <div class="tarjeta alerta alerta-aviso">
      <div class="alerta-titulo">
        <span class="ic">{@html ICONO.aviso}</span>
        {t('cloud.sesion.revocada')}
      </div>
    </div>
  {/if}

  {#if !isConnected}
    <div class="vacio">
      <div class="vacio-ico">{@html ICONO.nube}</div>
      <p class="vacio-txt">{t('cloud.driveDesc')}</p>
      {#if mostrarDiagnostico}
        <p class="vacio-txt dbg">[dbg] {porQueNoConectado}</p>
      {/if}
      <!--
        Estado "desconectado" explícito. Antes de esta marca no había forma de
        distinguir "nunca conecté" de "me desconecté y volví a entrar": en los dos
        casos aparecía el mismo formulario, y el usuario no sabía si su cuenta
        seguía vinculada.
      -->
      {#if settings.googleUserEmail || settings.googleUserName}
        <div class="tarjeta alerta alerta-aviso mini">
          <div class="alerta-titulo">
            <span class="ic">{@html ICONO.aviso}</span>
            {t('cloud.sesion.revocada')}
          </div>
        </div>
      {/if}
      {#if settings.clientId}
        {#if isAuthLoading}
          <div class="conectando">
            <div class="btn-primario grande cargando">
              <span class="ic">{@html ICONO.usuario}</span>
              <span>{t('cloud.conectando')}</span>
            </div>
            {#if !isAndroid}
              <!-- On desktop the login happens in the SYSTEM BROWSER, not in an app window:
                   the embedded WebView is unreliable with Google and does not
                   share its session. Here we only wait for the code returned by
                   the local TCP server. Without this notice users think the app
                   froze. -->
              <p class="espera-navegador">
                <span class="ic">{@html ICONO.wifi}</span>
                <span>{sinEmoji(t('cloud.esperaNavegador'))}</span>
              </p>
            {/if}
            <button class="btn-secundario" onclick={cancelAuth} type="button">{t('comun.cancelar')}</button>
          </div>
        {:else}
          <button class="btn-primario grande" onclick={() => initGoogleAuth()} type="button">
            <span class="ic">{@html ICONO.google}</span>
            <span>{t('cloud.vincular')}</span>
          </button>
        {/if}
      {:else}
        <!-- Sin Client ID: aviso en caja de advertencia, con icono SVG. -->
        <div class="tarjeta alerta alerta-aviso">
          <div class="alerta-titulo">
            <span class="ic">{@html ICONO.aviso}</span>
            {sinEmoji(t('cloud.noClientId'))}
          </div>
        </div>
      {/if}
    </div>
  {:else}
    <!-- Signed-in user -->
    <div class="tarjeta usuario">
      {#if settings.googleUserProfilePic && !imgError}
        <img src={settings.googleUserProfilePic} alt="" class="usuario-foto" referrerpolicy="no-referrer" onerror={() => imgError = true} />
      {:else}
        <div class="usuario-foto fallback">
          <span class="ic">{@html ICONO.usuario}</span>
        </div>
      {/if}
      <div class="usuario-datos">
        <div class="usuario-nombre">{settings.googleUserName || t('cloud.userDefault')}</div>
        <div class="usuario-email">{settings.googleUserEmail || ''}</div>
      </div>
      <div class="usuario-acciones">
        <button class="btn-secundario chico peligro" onclick={disconnect} type="button">
          <span class="ic">{@html ICONO.desconectar}</span>
          <span>{t('cloud.desconectar')}</span>
        </button>
      </div>
    </div>

    {#if syncStatus.message}
      <div class="tarjeta aviso" class:es-error={syncStatus.status === 'error'}>
        <span class="ic">{@html syncStatus.status === 'error' ? ICONO.error : ICONO.info}</span>
        <span>{syncStatus.message}</span>
      </div>
    {/if}

    {#if syncStatus.downloadProgress && syncStatus.downloadProgress.pct < 100}
      <div class="descarga">
        <div class="barra"><div class="barra-fill" style="width:{syncStatus.downloadProgress.pct}%;"></div></div>
        <div class="descarga-txt">
          <span>{t('cloud.descargando')}</span>
          <span>
            {#if syncStatus.downloadProgress.total > 0}
              {fmtBytes(syncStatus.downloadProgress.loaded)} / {fmtBytes(syncStatus.downloadProgress.total)} · {syncStatus.downloadProgress.pct}%
            {:else}
              {fmtBytes(syncStatus.downloadProgress.loaded)}
            {/if}
          </span>
        </div>
      </div>
    {/if}

    <!-- Latest backup summary: it used to be a popover because the page had no
         room; inside the modal it is always visible. -->
    <div class="tarjeta resumen">
      <div class="resumen-head">
        <span class="resumen-titulo">
          <span class="ic">{@html ICONO.nube}</span>
          {sinEmoji(t('cloud.ultimoRespaldo'))}
        </span>
        <button class="btn-secundario chico" onclick={refreshFiles} disabled={isFetchingFiles} type="button">
          <span class="ic" class:gira={isFetchingFiles}>{@html ICONO.refrescar}</span>
          <span>{sinEmoji(t('cloud.btn.refrescar'))}</span>
        </button>
      </div>
      <div class="resumen-grid">
        <div class="resumen-celda">
          <div class="resumen-label">{t('cloud.momento')}</div>
          <div class="resumen-valor">{fmtMomento(driveUltimoRespaldo.when)}}</div>
        </div>
        <div class="resumen-celda">
          <div class="resumen-label">{t('cloud.enviado')}</div>
          <div class="resumen-valor">{driveUltimoRespaldo.bytes ? fmtBytes(driveUltimoRespaldo.bytes) : '—'}</div>
        </div>
        <div class="resumen-celda ancho">
          <div class="resumen-label">{t('cloud.archivo')}</div>
          <div class="resumen-valor nombre" title={driveUltimoRespaldo.name || ''}>{driveUltimoRespaldo.name || '—'}</div>
        </div>
      </div>
      {#if syncStatus.uploadProgress}
        {@const up = syncStatus.uploadProgress}
        <div class="subida">
          <div class="subida-txt">
            <span>{sinEmoji(t('cloud.subiendo'))}</span>
            <span class="mono">{fmtBytes(up.loaded)} / {fmtBytes(up.total)} · {up.pct}%</span>
          </div>
          <div class="barra"><div class="barra-fill" style="width:{up.pct}%;"></div></div>
        </div>
      {/if}
      <p class="resumen-nota">{sinEmoji(t('cloud.latestInfo'))}</p>
    </div>

    <!-- Acciones: crear respaldo / desconectar. -->
    <div class="acciones">
      <button
        class="btn-primario"
        onclick={crearRespaldo}
        disabled={syncStatus.status === 'syncing'}
        title={t('cloud.btn.crearTitle')}
        type="button"
      >
        <span class="ic">{@html ICONO.subir}</span>
        <span>{t('cloud.btn.crear')}</span>
      </button>
      <button class="btn-secundario" onclick={disconnect} type="button">
        <span class="ic">{@html ICONO.desconectar}</span>
        <span>{t('cloud.desconectar')}</span>
      </button>
    </div>

    <!-- Instant backup after every save.
     It stays a <label>, NOT a <button>: nesting a checkbox inside a button is
     invalid HTML and the input stops responding, so the toggle would look fine
     and do nothing. The label is what forwards the tap to the checkbox. -->
    <label class="tarjeta instant" title={t('cloud.instantTitle')}>
      <span class="switch">
        <input type="checkbox" checked={instantBackupOn} onchange={toggleInstantBackup} />
        <span class="slider round"></span>
      </span>
      <span class="instant-txt">
        <span class="instant-label">{t('cloud.instantLabel')}</span>
        <span class="instant-desc" class:es-on={instantBackupOn}>
          {instantBackupOn ? t('cloud.instantOnDesc') : t('cloud.instantOffDesc')}
        </span>
      </span>
    </label>

    <!-- Backup list -->
    <div class="lista">
      <div class="lista-head">
        <h5>{t('cloud.respaldosTitulo')} {syncFiles.length > 0 ? `(${syncFiles.length})` : ''}</h5>
      </div>
      {#if syncFiles.length === 0}
        <div class="lista-vacia">{t('cloud.sinRespaldos')}</div>
      {:else}
        {#each syncFiles as file (file.id)}
          <div class="fila-archivo">
            <div class="fila-datos">
              <div class="fila-nombre">{file.name}</div>
              <div class="fila-meta">
                <span>{fmtDate(file.modifiedTime || file.createdTime)} · {fmtSize(file.size)}</span>
                {#if file.name.endsWith('_latest.db')}
                  <!--
                    Indicador INLINE, no un badge. Antes era una píldora con
                    "se actualiza al guardar" al lado de la fecha: en un teléfono
                    el texto no entraba, saltaba de línea y empujaba los botones
                    "Restaurar" fuera de la fila.

                    Ahora es el rayo + una palabra, y a 380px solo queda el rayo
                    (el significado ya está en la nota de abajo de la lista, y el
                    `title` lo dice al pasar/tocar). El texto largo sigue en
                    escritorio, donde hay ancho de sobra.
                  -->
                  <span class="chip-latest" title={sinEmoji(t('cloud.chipLatest'))}>
                    <span class="ic">{@html ICONO.rayo}</span><span class="cl-txt">{t('cloud.chipLatestShort')}</span>
                  </span>
                {/if}
              </div>
            </div>
            <div class="fila-acciones">
              <!--
                Icono + TEXTO en los dos. El de eliminar era solo el emoji 🗑, y
                un botón sin etiqueta no dice qué acción hace: en una lista de
                respaldos, "restaurar" y "eliminar" son decisiones distintas y
                una de ellas destructiva. Un 🗑 a secas es el que más errores
                causa.
              -->
              <button class="btn-accion btn-accion-restaurar" onclick={() => requestRestore(file)} type="button">
                <span class="ic" aria-hidden="true">{@html ICONO.restaurar}</span>
                <span class="ba-txt">{t('cloud.btn.restaurar')}</span>
              </button>
              <button class="btn-accion btn-accion-eliminar" onclick={() => requestDelete(file)} title={t('cloud.ask.eliminarTitulo')} type="button">
                <span class="ic" aria-hidden="true">{@html ICONO.borrar}</span>
                <span class="ba-txt">{t('cloud.btn.eliminar')}</span>
              </button>
            </div>
          </div>
        {/each}
        <div class="lista-nota">
          <span class="ic">{@html ICONO.base}</span>
          <span>{sinEmoji(t('cloud.notaRespaldos'))}</span>
        </div>
      {/if}
    </div>
  {/if}
</ModalBase>

<style>
  .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }

  /* ---------- Tarjetas ---------- */
  .tarjeta {
    position: relative;
    padding: 0.8rem 0.9rem;
    margin-bottom: 0.75rem;
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    color: var(--text-primary);
  }

  .ic {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    line-height: 0;
  }
  @keyframes drive-spin { to { transform: rotate(360deg); } }
  .ic.gira { animation: drive-spin 1s linear infinite; }

  /* ---------- Alertas ---------- */
  .alerta {
    border-color: color-mix(in srgb, var(--danger) 40%, transparent);
    background: color-mix(in srgb, var(--danger) 10%, var(--card-bg));
  }
  .alerta-aviso {
    border-color: color-mix(in srgb, var(--warning) 45%, transparent);
    background: color-mix(in srgb, var(--warning) 12%, var(--card-bg));
  }
  .alerta-info {
    border-color: color-mix(in srgb, var(--info) 40%, transparent);
    background: color-mix(in srgb, var(--info) 10%, var(--card-bg));
  }
  .alerta.mini { padding: 0.55rem 0.65rem; margin: 0 auto 0.9rem; max-width: 420px; text-align: left; }
  .alerta-titulo {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    color: var(--text-primary);
    font-size: 0.72rem;
    font-weight: 700;
    line-height: 1.4;
  }
  .alerta-peligro .alerta-titulo .ic { color: var(--danger); }
  .alerta-aviso .alerta-titulo .ic { color: var(--warning); }
  .alerta-info .alerta-titulo .ic { color: var(--info); }
  .alerta-msg {
    margin-top: 0.35rem;
    color: var(--text-secondary);
    font-size: 0.75rem;
    line-height: 1.5;
  }

  /* ---------- Aviso de sincronización ---------- */
  .aviso {
    display: flex;
    align-items: flex-start;
    gap: 0.45rem;
    font-size: 0.75rem;
    line-height: 1.5;
    color: var(--text-secondary);
    border-color: color-mix(in srgb, var(--primary-color) 35%, transparent);
    background: color-mix(in srgb, var(--primary-color) 8%, var(--card-bg));
  }
  .aviso .ic { color: var(--primary-color); margin-top: 1px; }
  .aviso.es-error {
    border-color: color-mix(in srgb, var(--danger) 40%, transparent);
    background: color-mix(in srgb, var(--danger) 10%, var(--card-bg));
  }
  .aviso.es-error .ic { color: var(--danger); }

  /* ---------- Botones ---------- */
  .btn-primario,
  .btn-secundario {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.4rem;
    padding: 0.45rem 0.85rem;
    min-height: 34px;
    border-radius: var(--radius-sm);
    font-size: 0.75rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.14s ease, border-color 0.14s ease, color 0.14s ease, box-shadow 0.14s ease;
  }
  .btn-primario {
    background: var(--primary-color);
    color: #fff;
    border: 1px solid transparent;
    box-shadow: var(--shadow-sm);
  }
  .btn-primario:not(:disabled):hover { background: var(--primary-hover); }
  .btn-secundario {
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    color: var(--text-secondary);
  }
  .btn-secundario:not(:disabled):hover {
    background: var(--bg-hover);
    border-color: var(--border-hover);
    color: var(--text-primary);
  }
  .btn-primario:disabled,
  .btn-secundario:disabled { opacity: 0.5; cursor: default; }
  .btn-secundario.chico { padding: 0.3rem 0.6rem; font-size: 0.68rem; }
  .btn-primario.grande { padding: 0.6rem 1.4rem; font-size: 0.85rem; }
  .btn-primario.cargando { opacity: 0.7; cursor: default; box-shadow: none; }
  .btn-secundario.peligro {
    border-color: color-mix(in srgb, var(--danger) 40%, transparent);
    background: color-mix(in srgb, var(--danger) 10%, transparent);
    color: var(--danger);
  }
  .btn-secundario.peligro:not(:disabled):hover {
    background: color-mix(in srgb, var(--danger) 18%, transparent);
    border-color: color-mix(in srgb, var(--danger) 60%, transparent);
    color: var(--danger);
  }

  .acciones {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
    margin-bottom: 0.75rem;
  }

  /* ---------- Estado vacío / login ---------- */
  .vacio { text-align: center; padding: 1rem 0.25rem 0.5rem; }
  .vacio-ico {
    display: flex;
    justify-content: center;
    color: var(--text-muted);
    margin-bottom: 0.65rem;
  }
  .vacio-txt { color: var(--text-secondary); font-size: 0.85rem; margin: 0 0 1.1rem; line-height: 1.5; }
  .vacio-txt.dbg { opacity: 0.65; font-size: 0.68rem; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }

  .conectando {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.75rem;
  }
  .espera-navegador {
    display: flex;
    align-items: flex-start;
    gap: 0.4rem;
    color: var(--text-muted);
    font-size: 0.78rem;
    max-width: 380px;
    margin: 0;
    text-align: left;
    line-height: 1.5;
  }
  .espera-navegador .ic { margin-top: 2px; }

  /* ---------- Usuario conectado ---------- */
  .usuario {
    display: flex;
    align-items: center;
    gap: 0.85rem;
    flex-wrap: wrap;
  }
  .usuario-foto {
    width: 36px;
    height: 36px;
    border-radius: 50%;
    object-fit: cover;
    flex-shrink: 0;
  }
  .usuario-foto.fallback {
    display: flex;
    align-items: center;
    justify-content: center;
    color: #fff;
    background: var(--primary-color);
  }
  .usuario-datos { flex: 1; min-width: 140px; }
  .usuario-nombre { color: var(--text-primary); font-weight: 600; font-size: 0.85rem; }
  .usuario-email { color: var(--text-muted); font-size: 0.75rem; overflow: hidden; text-overflow: ellipsis; }
  .usuario-acciones { display: flex; gap: 6px; flex-shrink: 0; }

  /* ---------- Progreso ---------- */
  .descarga { margin-bottom: 0.75rem; }
  .descarga-txt {
    display: flex;
    justify-content: space-between;
    margin-top: 4px;
    font-size: 0.7rem;
    color: var(--text-muted);
  }
  .barra {
    width: 100%;
    height: 8px;
    background: var(--bg-tertiary);
    border-radius: 999px;
    overflow: hidden;
  }
  .barra-fill {
    height: 100%;
    background: var(--primary-color);
    border-radius: 999px;
    transition: width 0.2s ease;
  }

  /* ---------- Resumen ---------- */
  .resumen-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    margin-bottom: 0.65rem;
    flex-wrap: wrap;
  }
  .resumen-titulo {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.64rem;
    text-transform: uppercase;
    letter-spacing: 0.6px;
    font-weight: 700;
    color: var(--text-muted);
  }
  .resumen-titulo .ic { color: var(--text-secondary); }

  .resumen-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
    gap: 0.6rem;
  }
  .resumen-celda {
    padding: 0.5rem 0.6rem;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    min-width: 0;
  }
  .resumen-celda.ancho { grid-column: 1 / -1; }
  .resumen-label { font-size: 0.6rem; text-transform: uppercase; letter-spacing: 0.4px; color: var(--text-muted); }
  .resumen-valor {
    font-size: 0.9rem;
    font-weight: 700;
    color: var(--text-primary);
    margin-top: 2px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .resumen-valor.nombre { font-size: 0.72rem; font-weight: 500; color: var(--text-secondary); }
  .resumen-nota { margin: 0.7rem 0 0; font-size: 0.66rem; color: var(--text-muted); line-height: 1.45; }

  .subida { margin-top: 0.7rem; }
  .subida-txt {
    display: flex;
    align-items: center;
    justify-content: space-between;
    font-size: 0.68rem;
    color: var(--text-secondary);
    margin-bottom: 0.3rem;
  }

  /* ---------- Respaldo instantáneo ---------- */
  .instant {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    cursor: pointer;
    transition: border-color 0.15s ease, background 0.15s ease;
  }
  .instant:hover { border-color: var(--card-hover-border); }
  .instant-txt { line-height: 1.25; min-width: 0; }
  .instant-label { display: block; font-size: 0.8rem; color: var(--text-primary); font-weight: 600; }
  .instant-desc { display: block; font-size: 0.68rem; color: var(--text-muted); }
  .instant-desc.es-on { color: var(--success); }

  .instant .slider {
    background: var(--bg-tertiary);
    border-color: var(--border);
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .instant input:checked + .slider {
    background: var(--primary-color);
    border-color: transparent;
  }

  /* ---------- Lista de respaldos ---------- */
  .lista-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 0.6rem; }
  .lista-head h5 { margin: 0; color: var(--text-primary); font-size: 0.85rem; }
  .lista-vacia {
    text-align: center;
    padding: 1.25rem;
    color: var(--text-muted);
    font-size: 0.8rem;
    border: 1px dashed var(--border);
    border-radius: var(--radius);
  }
  .fila-archivo {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.6rem 0.7rem;
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius);
    box-shadow: var(--shadow-sm);
    margin-bottom: 0.35rem;
    transition: border-color 0.14s ease, background 0.14s ease;
  }
  .fila-archivo:hover { border-color: var(--card-hover-border); }
  .fila-datos { flex: 1; min-width: 0; }
  .fila-nombre {
    color: var(--text-primary);
    font-size: 0.78rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .fila-meta {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--text-muted);
    font-size: 0.65rem;
    /* `min-width: 0` + wrap: la fecha y el indicador pueden ocupar dos renglones
       sin desbordar la fila. Sin esto, en un teléfono el contenido se salía del
       `div` y los botones de la derecha quedaban desalineados. */
    flex-wrap: wrap;
    min-width: 0;
  }
  /* Indicador inline en vez de píldora: sin fondo ni borde se lee como una
     etiqueta más de la línea, no como un botón, y no compite con "Restaurar". */
  .chip-latest {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    color: var(--success);
    font-size: 0.6rem;
    font-weight: 600;
    white-space: nowrap;
    flex-shrink: 0;
  }

  /* En pantallas angostas queda solo el rayo: es un símbolo, no un texto que
     haya que leer, y el `title` sigue dando la explicación completa. */
  @media (max-width: 380px) {
    .cl-txt { display: none; }
  }
  .fila-acciones { display: flex; gap: 4px; flex-shrink: 0; }

  /*
    Botones de acción de cada respaldo.

    Siguen el patrón glass del resto de la app, pero con dos diferencias que
    importan acá: llevan SU PROPIO color (restaurar = acento, eliminar = rojo) y
    el icono va dentro de un disco translúcido, así que se lee como un botón y
    no como dos emojis sueltos pegados al texto.

    El de eliminar NO lleva gradiente: es una acción destructiva y el brillo se
    reserva para la que el usuario quiere hacer. El hover sube el fondo en vez
    de cambiar el color de golpe, para que el estado se lea en la transición.
  */
  .btn-accion {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.3rem 0.55rem 0.3rem 0.4rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--ba-borde, var(--border));
    background: var(--ba-fondo, var(--bg-tertiary));
    color: var(--ba-color, var(--text-secondary));
    cursor: pointer;
    font-size: 0.68rem;
    font-weight: 600;
    white-space: nowrap;
    transition: background 0.14s ease, border-color 0.14s ease, color 0.14s ease;
  }
  .btn-accion:hover { background: var(--ba-hover, var(--bg-hover)); }
  .ba-txt { line-height: 1; }

  .btn-accion-restaurar {
    --ba-borde: color-mix(in srgb, var(--primary-color) 35%, transparent);
    --ba-fondo: color-mix(in srgb, var(--primary-color) 10%, transparent);
    --ba-hover: color-mix(in srgb, var(--primary-color) 20%, transparent);
    --ba-icono-fondo: color-mix(in srgb, var(--primary-color) 18%, transparent);
    --ba-color: var(--primary-color);
  }
  .btn-accion-eliminar {
    --ba-borde: color-mix(in srgb, var(--danger) 35%, transparent);
    --ba-fondo: color-mix(in srgb, var(--danger) 10%, transparent);
    --ba-hover: color-mix(in srgb, var(--danger) 20%, transparent);
    --ba-icono-fondo: color-mix(in srgb, var(--danger) 18%, transparent);
    --ba-color: var(--danger);
  }

  /* En pantallas angostas la lista de respaldos se apila y el nombre del archivo
     ya ocupa el ancho completo: los botones bajan de tamaño pero NUNCA pierden
     la etiqueta. Un botón solo-icono era justo lo que había antes. */
  @media (max-width: 480px) {
    .btn-accion { padding: 0.32rem 0.5rem 0.32rem 0.38rem; font-size: 0.66rem; }
  }
  .lista-nota {
    margin-top: 0.6rem;
    display: flex;
    align-items: center;
    gap: 0.4rem;
    color: var(--text-muted);
    font-size: 0.7rem;
    line-height: 1.45;
  }
</style>
