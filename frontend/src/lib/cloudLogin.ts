import { bridge } from "./bridge";
import {
  authWithGoogleIdToken,
  guardarTokenSesion,
  getRefreshToken,
  DEFAULT_WORKER_URL,
  type AuthResult,
} from "./cloudAuth";
import { d1SyncService } from "./d1SyncService";
import {
  isDriveSessionLive,
  linkDriveWithDeviceCredential,
  notifyDriveSessionChanged,
  setDriveNativeOptOut,
} from "./driveSyncService";
import { invalidateD1Cache, syncService } from "./syncService";
import { ensureWsSync, stopWsSync } from "./wsSyncService";
import { getProfile, saveProfile, setCurrentEmail } from "./accountProfiles";
import { navegadorLoginArg } from "./oauthBrowser";
import { explicarSignInNativo } from "./googleSignInError";
import { t } from "./i18n.svelte";

export interface CloudLoginTokens {
  idToken: string;
  accessToken: string | null;
  refreshToken: string | null;
}

export type CloudLoginResult =
  | { status: 'ok'; result: AuthResult; schoolKey: string; tokens?: CloudLoginTokens }
  | { status: 'cancelled' }
  /** La cuenta se vinculó a Drive pero NO tiene acceso a esta nube D1 (403). */
  | { status: 'sin-nube'; motivo: string; email?: string; tokens?: CloudLoginTokens }
  | { status: 'error'; error: string };

/** Decode exp (ms) de un id_token sin verificar firma (solo para refresh). */
function idTokenExpMs(idToken: string): number {
  try {
    const p = JSON.parse(atob(idToken.split(".")[1].replace(/-/g, "+").replace(/_/g, "/")));
    return (p.exp || 0) * 1000;
  } catch { return 0; }
}

/**
 * Guarda la sesión de Google Drive en localStorage (misma cuenta que la nube).
 *
 * MERGE, never overwrite. Writing the whole object used to wipe two things that
 * Google legitimately omits on a re-login:
 *  - `refreshToken`: it only arrives on the first consent, so re-signing in
 *    deleted the one that still renewed the session;
 *  - the profile (email/name/photo) when `userinfo` fails (typical in the
 *    Android WebView), which walked `accountTag()` back to "default".
 *
 * It also notifies the app: the Drive panel keeps its own copy of the session
 * and had no way to learn that a login done from the Cloudflare panel revived
 * it, so it stayed locked until the app restarted.
 */
async function guardarSesionDrive(clientId: string, tokenData: any): Promise<void> {
  let userInfo: any = {};
  try {
    const resp = await fetch('https://www.googleapis.com/oauth2/v2/userinfo', {
      headers: { Authorization: `Bearer ${tokenData.access_token}` },
    });
    if (resp.ok) userInfo = await resp.json();
  } catch (e) {
    console.error('[Drive] userinfo:', e);
  }
  let prev: any = {};
  try { prev = JSON.parse(localStorage.getItem('schooltracker-google-drive-settings') || '{}'); } catch { /* ignore */ }
  localStorage.setItem('schooltracker-google-drive-settings', JSON.stringify({
    ...prev,
    clientId,
    accessToken: tokenData.access_token || prev.accessToken || null,
    refreshToken: tokenData.refresh_token || prev.refreshToken || null,
    tokenExpiry: Date.now() + ((tokenData.expires_in || 3600) * 1000),
    googleUserEmail: userInfo.email || prev.googleUserEmail || null,
    googleUserName: userInfo.name || prev.googleUserName || null,
    googleUserProfilePic: userInfo.picture || prev.googleUserProfilePic || null,
  }));
  // A cloud login is an explicit authorization of Drive: it undoes a previous
  // "Desconectar" so silent renewal (Android device credential) works again.
  setDriveNativeOptOut(false);
  notifyDriveSessionChanged();
}

/** Intercambia un serverAuthCode (Android) por tokens completos (incluye refresh). */
async function exchangeServerAuthCode(code: string): Promise<any> {
  const clientId = import.meta.env.VITE_GOOGLE_CLIENT_ID || '';
  const clientSecret = import.meta.env.VITE_GOOGLE_CLIENT_SECRET || '';
  const res = await fetch('https://oauth2.googleapis.com/token', {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({ client_id: clientId, client_secret: clientSecret, code, grant_type: 'authorization_code' }),
  });
  if (!res.ok) throw new Error(await res.text());
  return await res.json();
}

/**
 * Android: links Drive from the native sign-in result.
 *
 * The `serverAuthCode` exchange is the only path that yields a refresh token,
 * but it can fail (no client secret in the build, network, code already used).
 * The Play Services device credential is the fallback: it needs neither the
 * code nor a refresh token, because Google reissues it on its own.
 */
async function vincularDriveAndroid(
  clientId: string,
  driveAuthCode: string,
  idToken: string,
  email?: string,
): Promise<{ accessToken: string | null; refreshToken: string | null }> {
  if (driveAuthCode) {
    try {
      const tokens = await exchangeServerAuthCode(driveAuthCode);
      await guardarSesionDrive(clientId, tokens);
      guardarTokenSesion(idToken, tokens.refresh_token);
      return { accessToken: tokens.access_token || null, refreshToken: tokens.refresh_token || null };
    } catch (e) {
      console.error('[Drive] vinculación android falló:', e);
    }
  }
  if (!isDriveSessionLive()) await linkDriveWithDeviceCredential(email);
  return { accessToken: null, refreshToken: null };
}

/**
 * Flujo común tras obtener credenciales (por .key o por login Google):
 * guarda la config en d1_config (protección anti-mezcla) y sincroniza.
 */
async function conectarConCredenciales(workerUrl: string, schoolKey: string, opts?: { onStatus?: (msg: string) => void; skipSync?: boolean; preferredKey?: string }) {
  // Reflejar el progreso granular que emite el Rust (d1-sync-progress) en el
  // modal de carga, para que no parezca congelado durante el sync.
  let unlisten: (() => void) | null = null;
  try {
    unlisten = await bridge.on('d1-sync-progress', (payload: any) => {
      if (payload?.message) opts?.onStatus?.(payload.message);
    });
  } catch { /* ignorable */ }
  const previa = await d1SyncService.getConfig();
  if (previa && (previa.workerUrl !== workerUrl || previa.schoolKey !== schoolKey)) {
    const ok = await bridge.dialog.ask(
      t('cl.msj.configReemplazar'),
      { title: t('cl.msj.reemplazarTitulo'), kind: 'warning', okLabel: t('cl.msj.siReemplazar'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) { if (unlisten) unlisten(); return; }
    await d1SyncService.clearConfig();
  }
  await d1SyncService.saveConfig(workerUrl, schoolKey);
  invalidateD1Cache();
  stopWsSync();
  await ensureWsSync();
  syncService.ensurePeriodicSync();
  try { if (!opts?.skipSync) await bridge.invoke('d1_sync_all', { source: 'cloud-login' }); } catch (e) { console.error('[Cloud] primer sync falló:', e); }
  if (unlisten) unlisten();
}

/**
 * Email de la sesión de Drive ya guardada. Si `userinfo` falló al vincular
 * (típico en WebView Android), se decodifica el claim del id_token: solo sirve
 * para nombrar el archivo local de la cuenta, porque el acceso a Drive lo sigue
 * dando el token que emitió Google, no este string.
 */
function leerEmailSesionDrive(idToken: string): string {
  try {
    const s = JSON.parse(localStorage.getItem('schooltracker-google-drive-settings') || '{}');
    const guardado = (s?.googleUserEmail || '').toLowerCase();
    if (guardado) return guardado;
  } catch { /* ignorable */ }
  return emailDesdeIdToken(idToken);
}

/** Email del claim del id_token: la cuenta que Google acaba de autenticar. */
function emailDesdeIdToken(idToken: string): string {
  try {
    const payload = JSON.parse(atob(idToken.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')));
    return (payload?.email || '').toLowerCase();
  } catch { return ''; }
}

/**
 * Cierre del login cuando la cuenta NO tiene acceso a esta nube D1 (403 de
 * `/auth`). Deja lo mismo que un login exitoso salvo la config de nube:
 *  - remembers la cuenta con sus tokens, para no volver a loguearse;
 *  - abre el archivo de BD propio de esa cuenta;
 *  - NO guarda `schoolKey` ni `workerUrl`: sin ellos el sync D1 y el WebSocket
 *    quedan apagados solos (`ensureWsSync` sale temprano si falta la config).
 */
async function finalizarSoloDrive(
  clientId: string,
  idToken: string,
  accessToken: string | null,
  refreshToken: string | null,
  motivo: string,
) {
  const email = leerEmailSesionDrive(idToken);
  if (!email) {
    console.warn('[CloudLogin] sin email disponible; se omite el archivo por cuenta');
    return;
  }
  saveProfile({
    email,
    googleIdToken: idToken,
    googleAccessToken: accessToken,
    googleRefreshToken: refreshToken,
    googleIdExpiresAt: idTokenExpMs(idToken),
    googleDriveExpiresAt: Date.now() + (accessToken ? 3600 * 1000 : 0),
    googleClientId: clientId,
  });
  setCurrentEmail(email);
  try {
    const { driveAutoBackup } = await import('./driveAutoBackup');
    await driveAutoBackup.flushBeforeAccountSwap();
  } catch (e) { /* el cambio de cuenta no debe bloquearse por la nube */ }
  // (El registro de la cuenta ya no usa `open_account_db`/`active_account.txt`:
  //  se hace por otro método.)
  console.info('[CloudLogin] acceso a la nube denegado, usuario solo con Drive:', motivo);
}

/**
 * LOGIN/REGISTRO con Google para el sync Cloudflare + vinculación de Drive
 * con la MISMA cuenta. Reutilizable desde WelcomePage.
 *  - Android: selector nativo (idToken + serverAuthCode con Drive scopes).
 *  - Desktop: OAuth en el NAVEGADOR DEL SISTEMA con openid + Drive scopes (una
 *    sola consentición). A pesar del nombre, `gd_open_auth_webview` abre el
 *    navegador real en Windows y Linux y el código lo captura el servidor TCP
 *    local; solo macOS sigue usando una ventana WebView embebida.
 */
export async function iniciarSesionGoogleConNube(opts?: {
  onStatus?: (msg: string) => void;
  setBackAuth?: (b: boolean) => void;
  forceSelectAccount?: boolean;
  skipSync?: boolean;
  preferredKey?: string;
}): Promise<CloudLoginResult> {
  const clientId = import.meta.env.VITE_GOOGLE_CLIENT_ID || '';
    if (!clientId) return { status: 'error', error: t('cl.error.faltClientId') };
  let driveAuthCode = '';
  try {
    let idToken = '';
    let accessToken: string | null = null;
    let refreshToken: string | null = null;
    if (/Android/i.test(navigator.userAgent)) {
      opts?.onStatus?.(t('cl.status.abriendo'));
      await bridge.invoke('gd_start_native_signin', { serverClientId: clientId });
      const deadline = Date.now() + 180000;
      let done = false;
      while (Date.now() < deadline) {
        await new Promise((r) => setTimeout(r, 1000));
        try {
          const res = await bridge.invoke<string | null>('gd_take_last_native_result');
          if (res) {
            const parsed: any = typeof res === 'string' ? JSON.parse(res) : res;
            if (!parsed.ok) {
              if (parsed.cancelled) return { status: 'cancelled' };
              return { status: 'error', error: explicarSignInNativo(parsed.statusCode, parsed.error) };
            }
            idToken = parsed.idToken || '';
            driveAuthCode = parsed.serverAuthCode || '';
            done = true;
            break;
          }
        } catch (e: any) {
          if (e?.message?.includes('Sign-In')) return { status: 'error', error: e.message };
        }
      }
      if (!done || !idToken) return { status: 'error', error: t('cl.error.sinTokenGoogle') };
    } else {
      opts?.setBackAuth?.(true);
      const redirectUri = 'http://localhost:51733/callback';
      // forceSelectAccount: al cambiar de cuenta queremos el selector de cuenta
      // (select_account) PERO también forzar el consentimiento (consent) para que
      // Google muestre la pantalla de confirmación y emita un refresh_token nuevo
      // (necesario para Drive), en lugar de devolver el código "de golpe" y cerrar
      // el modal sin confirmación.
      const prompt = opts?.forceSelectAccount ? 'select_account consent' : 'consent';
      const authUrl = `https://accounts.google.com/o/oauth2/v2/auth?client_id=${clientId}&redirect_uri=${encodeURIComponent(redirectUri)}&response_type=code&scope=${encodeURIComponent('openid email profile https://www.googleapis.com/auth/drive.file https://www.googleapis.com/auth/drive.appdata')}&access_type=offline&prompt=${encodeURIComponent(prompt)}`;
      opts?.onStatus?.(t('cl.status.navegador'));
      // El flag del "botón atrás" se baja en `finally`: si el usuario cancela o
      // el login expira, `invoke` lanza y el flag quedaba en `true` para
      // siempre (todo back posterior terminaba en `gd_cancel_oauth`).
      let code: string;
      try {
        // `browser` sale de Ajustes: si el usuario eligió un navegador en vez de
        // "el del sistema", se abre ese (en Windows la asociación http/https
        // suele seguir apuntando a Edge aunque use Firefox).
        code = await bridge.invoke<string>('gd_open_auth_webview', { url: authUrl, browser: navegadorLoginArg() });
      } finally {
        opts?.setBackAuth?.(false);
      }
      opts?.onStatus?.(t('cl.status.verificando'));
      const tokenRes = await fetch('https://oauth2.googleapis.com/token', {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
        body: new URLSearchParams({ client_id: clientId, client_secret: import.meta.env.VITE_GOOGLE_CLIENT_SECRET || '', code, grant_type: 'authorization_code', redirect_uri: redirectUri }),
      });
      if (!tokenRes.ok) return { status: 'error', error: t('cl.error.intercambio', { e: await tokenRes.text() }) };
      const tokenData = await tokenRes.json();
      idToken = tokenData.id_token || '';
      accessToken = tokenData.access_token || null;
      refreshToken = tokenData.refresh_token || null;
      if (!idToken) return { status: 'error', error: t('cl.error.sinIdToken') };
      await guardarSesionDrive(clientId, tokenData);
      // El refresh_token NO expira: permite renovar el id_token sin re-login.
      guardarTokenSesion(idToken, tokenData.refresh_token);
    }

    opts?.onStatus?.(t('cl.status.ingresando'));
    /**
     * El login de Drive ya quedó guardado ANTES de este punto (guardarSesionDrive
     * en ambas ramas). Por eso un 403 de `/auth` —la lista ALLOWED_EMAILS del
     * Worker no incluye a esta cuenta— no debe frenar el flujo: el usuario puede
     * seguir usando su propio Drive con normalidad, solo que sin nube D1. Es el
     * caso de los profesores que reciben la app y restauran desde Drive.
     *
     * Cualquier OTRO error (Worker caído, sin red) sí se propaga: ahí no sabemos
     * nada del estado y conviene no entrar a ciegas.
     */
    let result: AuthResult;
    try {
      result = await authWithGoogleIdToken(idToken);
    } catch (e: any) {
      const status = e?.status;
      const msg = String(e?.message || e || '');
      const noAutorizado = status === 403 || /no est[áa] autorizada/i.test(msg);
      if (!noAutorizado) throw e;
      console.warn('[CloudLogin] sin acceso a la nube; se continúa solo con Drive:', msg);
      guardarTokenSesion(idToken, getRefreshToken());
      // On Android the Drive tokens are linked at the END of this function, so
      // this early return used to leave the account with Drive unlinked and
      // with no way to link it (`sin-nube` users only get the Drive panel).
      if (/Android/i.test(navigator.userAgent)) {
        const drive = await vincularDriveAndroid(clientId, driveAuthCode, idToken, emailDesdeIdToken(idToken));
        accessToken = drive.accessToken;
        refreshToken = drive.refreshToken;
      }
      await finalizarSoloDrive(clientId, idToken, accessToken, refreshToken, msg);
      return {
        status: 'sin-nube',
        motivo: msg,
        email: leerEmailSesionDrive(idToken),
        tokens: { idToken, accessToken, refreshToken },
      };
    }
    guardarTokenSesion(idToken, getRefreshToken());
    opts?.onStatus?.(result.creado ? t('cl.status.cuentaCreada') : t('cl.status.bienvenido'));

    const email = (result.perfil?.email || '').toLowerCase();
    /**
     * `guardarSesionDrive` deja el email fuera si falla el fetch a
     * `oauth2/v2/userinfo` (típico en WebView Android, donde esa llamada suele
     * morir por red). Sin `googleUserEmail`, `accountTag()` cae a 'default' y
     * `listSyncFiles` busca respaldos con el prefijo equivocado: el usuario
     * tiene su backup en Drive pero la app dice que no encuentra nada.
     *
     * El email ya está disponible acá (viene en el perfil que devolvió `/auth`),
     * así que se completa el registro sin depender de otra llamada de red.
     */
    if (email) {
      try {
        const key = 'schooltracker-google-drive-settings';
        const prev = JSON.parse(localStorage.getItem(key) || '{}');
        localStorage.setItem(key, JSON.stringify({
          ...prev,
          // The email from /auth is authoritative: it is what names the backup
          // file. `prev` may still hold the previous account's email when the
          // `userinfo` call failed, so it must be replaced, not kept.
          googleUserEmail: email,
          // El Worker devuelve `perfil: { nombre, foto, email, rol }`.
          googleUserName: result.perfil?.nombre || prev.googleUserName || null,
          googleUserProfilePic: result.perfil?.foto || prev.googleUserProfilePic || null,
        }));
      } catch (e) {
        console.warn('[CloudLogin] no se pudo completar el perfil de Drive:', e);
      }
    }
    // Abrir el archivo de BD propio de esta cuenta ANTES de guardar la
    // configuración de nube, para no escribir la config de la cuenta nueva
    // en el archivo de la cuenta anterior (que sigue activo hasta este momento).
    if (email) {
      // Antes de cambiar el archivo de BD activo (que invalida la cuenta
      // saliente en local), subir cualquier cambio pendiente a Drive. Si
      // falla, logueamos y seguimos - el cambio de cuenta no debe bloquearse
      // por la nube.
      try {
          const { driveAutoBackup } = await import('./driveAutoBackup');
          await driveAutoBackup.flushBeforeAccountSwap();
        } catch (e) {
          console.warn('[CloudLogin] flush Drive antes del swap falló:', e);
        }
        setCurrentEmail(email);
    }
    const preferredKey = opts?.preferredKey;
    let effectiveKey = result.schoolKey;
    let effectiveWorker = DEFAULT_WORKER_URL;
    let known: any = null;
    let localCfg: any = null;
    if (email) {
      known = getProfile(email);
      localCfg = await d1SyncService.getConfig().catch(() => null);
      if (preferredKey) {
        // Importación explícita de .key/.db: esa clave es la fuente de verdad
        // (p. ej. restauración desde otro dispositivo). Se antepone a /auth.
        effectiveKey = preferredKey;
        if (localCfg?.workerUrl) effectiveWorker = localCfg.workerUrl;
      } else {
        // Login normal: el Worker KV (user:email -> schoolKey) es la ÚNICA
        // fuente de verdad. /auth persiste esa relación, así que usar
        // result.schoolKey garantiza la MISMA llave en cada reinicio y evita
        // caer en un namespace vacío por divergencia con el registro local o
        // d1_config. Luego se sobrescribe registro + d1_config con esta clave.
        effectiveKey = result.schoolKey;
        effectiveWorker = DEFAULT_WORKER_URL;
        // Si la config local diverge de la llave autoritativa del Worker,
        // limpiarla para adoptar la correcta sin disparar el prompt
        // "Reemplazar conexión" ni quedar en un namespace vacío.
        if (localCfg?.schoolKey && localCfg.schoolKey !== result.schoolKey) {
          try { await d1SyncService.clearConfig(); } catch {}
        }
      }
    }
    console.log(
      `[CloudLogin] effectiveKey=${effectiveKey} fromPreferred=${!!preferredKey} fromLocalCfg=${!!localCfg?.schoolKey} fromKnown=${!!known?.schoolKey} fromAuth=${!!result.schoolKey} creado=${result.creado} email=${email} skipSync=${!!opts?.skipSync}`
    );
    await conectarConCredenciales(effectiveWorker, effectiveKey, opts);
    // Registrar SIEMPRE el perfil (email → schoolKey) tras conectarse: así un
    // futuro "cambiar de usuario" reutiliza el schoolKey correcto aunque /auth
    // devuelva una escuela nueva y vacía (cuentas conectadas vía .key/.db).
    if (email) {
      saveProfile({
        email,
        schoolKey: effectiveKey,
        workerUrl: effectiveWorker,
        nombre: result.perfil?.nombre,
        foto: result.perfil?.foto,
        googleIdToken: idToken,
        googleAccessToken: accessToken,
        googleRefreshToken: refreshToken,
        googleIdExpiresAt: idTokenExpMs(idToken),
        googleDriveExpiresAt: Date.now() + (accessToken ? 3600 * 1000 : 0),
        googleClientId: clientId,
      });
      setCurrentEmail(email);
    }

    if (/Android/i.test(navigator.userAgent)) {
      if (driveAuthCode) opts?.onStatus?.(t('cl.status.vinculando'));
      const drive = await vincularDriveAndroid(clientId, driveAuthCode, idToken, email);
      accessToken = drive.accessToken;
      refreshToken = drive.refreshToken;
      // Re-guardar el perfil con los tokens de Drive actualizados
      if (email && accessToken) {
        saveProfile({
          email,
          schoolKey: effectiveKey,
          workerUrl: effectiveWorker,
          nombre: result.perfil?.nombre,
          foto: result.perfil?.foto,
          googleIdToken: idToken,
          googleAccessToken: accessToken,
          googleRefreshToken: refreshToken,
          googleIdExpiresAt: idTokenExpMs(idToken),
          googleDriveExpiresAt: Date.now() + 3600 * 1000,
          googleClientId: clientId,
        });
      }
    } else {
      await bridge.emit("show-toast", { message: t('cl.toast.driveMismaCuenta'), type: "success" });
    }
    return { status: 'ok', result, schoolKey: result.schoolKey, tokens: { idToken, accessToken, refreshToken } };
  } catch (e: any) {
    const errStr = typeof e === 'string' ? e : (e?.message || String(e));
    if (errStr.toLowerCase().includes('cancel')) return { status: 'cancelled' };
    return { status: 'error', error: errStr };
  } finally {
    opts?.setBackAuth?.(false);
  }
}
