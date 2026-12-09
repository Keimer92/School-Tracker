<script lang="ts">
  /**
   * ModalNubeD1 — Cloudflare D1 panel (bilateral sync).
   *
   * Replaces the Cloudflare card that lived inside CloudPage. Opened with
   * `openCloudPanel('d1')` (store in `lib/cloudPanels.svelte.ts`) and mounted
   * once in App.svelte, so any part of the app can open it without duplicating
   * state.
   *
   * Deliberately minimal: the sync runs on its own and is not administered here.
   * What is left is what matters when something breaks — last sync, the sync
   * button and the error diagnostics — plus `.key` import. Everything dropped
   * from the old card (interval, regenerate device id, "full sync", test,
   * disconnect) either lives in Debug or is not needed: touching those by hand
   * is the fastest way to break the sync.
   *
   * Estética: macOS. Iconos SVG inline (nada de emojis), tarjetas translúcidas
   * con `var(--blur)`, radios 7/12/18px y color siempre desde tokens.
   */
  import { bridge } from '../../lib/bridge';
  import { onMount, untrack } from 'svelte';
  import { d1SyncService, d1SyncManager, SYNC_PERIODICO_MIN, type D1Config } from '../../lib/d1SyncService';
  import { invalidateD1Cache, setD1Connected } from '../../lib/syncService';
  import { importarKeyDesdeArchivo } from '../../lib/d1KeyImport';
  import { qrSVG, urlDeConexion } from '../../lib/qr';
  import { iconoCloudflare } from '../../lib/iconosMarca';
  import { regenerarCodigos, guardarCodigosComoArchivo, textoCodigos } from '../../lib/nubeSinCuenta';
  import { d1Conectado } from '../../lib/d1Connection.svelte';
  import { isCloudPanelOpen, closeCloudPanel } from '../../lib/cloudPanels.svelte';
  import { getPerfilLocal, onCloudPerfilChange, type CloudPerfil } from '../../lib/cloudAuth';
  import { iniciarSesionGoogleConNube } from '../../lib/cloudLogin';
  import { t, getLocale } from '../../lib/i18n.svelte';
  import { fmtFechaHoraNica } from '../../lib/fecha';
  import ModalBase from './ModalBase.svelte';

  let d1Cfg = $state<D1Config | null>(null);
  let d1SyncState = $state({
    status: 'idle' as string,
    lastSync: null as string | null,
    message: null as string | null,
    lastResult: null as { pushed: Record<string, number>; pulled: Record<string, number>; deletedApplied: number } | null,
  });
  let isD1Syncing = $state(false);
  let isImporting = $state(false);
  let dailyUsage = $state<{
    rowsRead: number;
    rowsWritten: number;
    dailyReadLimit: number;
    dailyWriteLimit: number;
    readPercentage: number;
    writePercentage: number;
    dayUtc: string;
    updatedAt: string;
  } | null>(null);
  let isLoadingUsage = $state(false);
  let usageError = $state('');
  let usageRequestId = 0;

  /**
   * QR para compartir la conexion con otro dispositivo.
   *
   * El QR NO apunta al esquema `schooltracker://` (las camaras de los
   * telefonos no lo abren) sino a `<worker>/conectar?key=...`, que el worker
   * redirige (302) al esquema de la app. Asi el telefono abre la app solo.
   */
  let mostrarQR = $state(false);
  let qrCopiado = $state(false);
  const urlConexion = $derived(
    d1Cfg?.workerUrl && d1Cfg?.schoolKey ? urlDeConexion(d1Cfg.workerUrl, d1Cfg.schoolKey) : ''
  );
  const svgQR = $derived(urlConexion ? qrSVG(urlConexion, { tam: 200 }) : '');

  async function copiarLinkConexion() {
    if (!urlConexion) return;
    try {
      await navigator.clipboard.writeText(urlConexion);
      qrCopiado = true;
      setTimeout(() => (qrCopiado = false), 1600);
    } catch (e) {
      console.warn('[QR] no se pudo copiar el link:', e);
    }
  }

  /** Filled by `d1SyncService` in `window.__d1LastError`. */
  let d1ErrorDetalle = $state('');

  // Códigos de recuperación: se muestran UNA vez y solo queda su hash en KV.
  let codigosRecuperacion = $state<string[] | null>(null);
  let regenerandoCodigos = $state(false);
  let codigosCopiados = $state(false);

  async function regenerarRecuperacion() {
    if (!d1Cfg) return;
    const ok = await bridge.dialog.ask(t('d1m.recovery.askMsg'), {
      title: t('d1m.recovery.titulo'),
      kind: 'warning',
    });
    if (!ok) return;
    regenerandoCodigos = true;
    try {
      codigosRecuperacion = await regenerarCodigos(d1Cfg.workerUrl, d1Cfg.schoolKey);
    } catch (e) {
      console.warn('[nube] regenerar códigos falló:', e);
      await bridge.emit('show-toast', { message: t('d1m.recovery.error'), type: 'error' });
    } finally {
      regenerandoCodigos = false;
    }
  }

  async function descargarCodigosRecuperacion() {
    if (!d1Cfg || !codigosRecuperacion) return;
    try {
      await guardarCodigosComoArchivo(d1Cfg.schoolKey, codigosRecuperacion);
      await bridge.emit('show-toast', { message: t('d1m.recovery.descargado'), type: 'success' });
    } catch (e) {
      console.warn('[nube] descargar códigos falló:', e);
      await bridge.emit('show-toast', { message: t('d1m.recovery.descargarError'), type: 'error' });
    }
  }

  async function copiarCodigosRecuperacion() {
    if (!d1Cfg || !codigosRecuperacion) return;
    try {
      await navigator.clipboard.writeText(textoCodigos(d1Cfg.schoolKey, codigosRecuperacion));
      codigosCopiados = true;
      setTimeout(() => (codigosCopiados = false), 1600);
      await bridge.emit('show-toast', { message: t('d1m.recovery.copiados'), type: 'success' });
    } catch (e) {
      console.warn('[nube] copiar códigos falló:', e);
    }
  }

  /**
   * Iconos SVG inline.
   *
   * Nada de emojis: cada glifo es de trazo (`stroke`, `currentColor`) con la
   * misma caja 24×24, para que todos los iconos del panel se alineen.
   */
  const SVG = (paths: string, size = 16) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO = {
    sync: SVG('<path d="M20.4 12a8.4 8.4 0 0 1-14.8 5.6M3.6 12a8.4 8.4 0 0 1 14.8-5.6"/><path d="M18.4 3.2v3.6h-3.6M5.6 20.8v-3.6h3.6"/>', 17),
    copiar: SVG('<rect x="9" y="9" width="11" height="11" rx="2.6"/><path d="M5.5 15H5a1.5 1.5 0 0 1-1.5-1.5V5A1.5 1.5 0 0 1 5 3.5h8.5A1.5 1.5 0 0 1 15 5v.5"/>', 16),
    check: SVG('<path d="m4.6 12.6 4.9 4.9L19.4 6.6"/>', 16),
    llave: SVG('<circle cx="8" cy="12" r="3.6"/><path d="M11.6 12H21M18 12v3.2M15.2 12v2.4"/>', 16),
    qr: SVG('<path d="M3.5 3.5h7v7h-7zM13.5 3.5h7v7h-7zM3.5 13.5h7v7h-7z"/><path d="M6 6h2v2H6zM16 6h2v2h-2zM6 16h2v2H6z"/><path d="M13.5 13.5h3v3h-3zM17.5 13.5h3v3h-3zM13.5 17.5h3v3h-3zM17.5 17.5h3v3h-3z"/>', 16),
    aviso: SVG('<path d="M12 4.3 2.9 20h18.2z"/><path d="M12 10.2v4"/><path d="M12 17.2h.01"/>', 16),
    error: SVG('<circle cx="12" cy="12" r="8.8"/><path d="M12 7.6v5"/><path d="M12 16.1h.01"/>', 16),
    reloj: SVG('<circle cx="12" cy="12" r="8.6"/><path d="M12 7.3V12l3.1 1.9"/>', 15),
    enchufe: SVG('<path d="M9 3.6v4.6M15 3.6v4.6"/><path d="M6.4 8.2h11.2v3.2a5.6 5.6 0 0 1-11.2 0z"/><path d="M12 17v3.4"/>', 16),
    base: SVG('<ellipse cx="12" cy="6.2" rx="7.4" ry="3"/><path d="M4.6 6.2v11.6c0 1.65 3.31 3 7.4 3s7.4-1.35 7.4-3V6.2"/><path d="M4.6 12c0 1.65 3.31 3 7.4 3s7.4-1.35 7.4-3"/>', 16),
    cuenta: SVG('<circle cx="12" cy="8.4" r="3.8"/><path d="M4.8 20a7.2 7.2 0 0 1 14.4 0"/>', 16),
  };

  /**
   * Quita los emojis de un texto traducido.
   *
   * Las claves de i18n ya traen glifos (🔑, ☁️, ⏳…) y los locales son la fuente
   * de verdad: no se tocan. Pero en la UI todo icono es SVG, así que el emoji
   * se borra del texto y el glifo SVG pone el color y el peso.
   */
  const EMOJI_RE = /[\u{1F000}-\u{1FAFF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}\u{2300}-\u{23FF}\u{21BB}\u{FE0F}\u{200D}]/gu;
  function sinEmoji(texto: string): string {
    return texto.replace(EMOJI_RE, '').replace(/[ \t]{2,}/g, ' ').trim();
  }

  function refreshD1ErrorDetalle() {
    const d = (window as any).__d1LastError;
    if (!d) { d1ErrorDetalle = ''; return; }
    d1ErrorDetalle = `[${d.ts}] online=${d.online}\nMENSAJE:\n${d.mensaje}\n\nERROR COMPLETO (JSON):\n${d.completo || '(sin detalle)'}`;
  }

  async function copiarD1Error() {
    try {
      await navigator.clipboard.writeText(d1ErrorDetalle || (window as any).__d1LastError?.mensaje || '');
      await bridge.emit('show-toast', { message: t('cloud.copiarDiagnostico'), type: 'success' });
    } catch (e) {
      await bridge.emit('show-toast', { message: t('cloud.error.generico', { e: String(e) }), type: 'error' });
    }
  }

  /** Copia la clave REAL (no la enmascarada) al portapapeles. */
  let claveCopiada = $state(false);
  let copiadoTimer: ReturnType<typeof setTimeout> | undefined;
  async function copiarClave() {
    const clave = d1Cfg?.schoolKey;
    if (!clave) return;
    try {
      await navigator.clipboard.writeText(clave);
      claveCopiada = true;
      if (copiadoTimer) clearTimeout(copiadoTimer);
      copiadoTimer = setTimeout(() => { claveCopiada = false; }, 1600);
    } catch {}
  }

  async function loadD1Config() {
    try { d1Cfg = await d1SyncService.getConfig(); } catch { d1Cfg = null; }
  }

  async function loadDailyUsage() {
    if (isLoadingUsage) return;
    const requestId = ++usageRequestId;
    isLoadingUsage = true;
    usageError = '';
    let timeout: ReturnType<typeof setTimeout> | undefined;
    try {
      const result = await Promise.race([
        bridge.invoke<NonNullable<typeof dailyUsage>>('d1_daily_usage'),
        new Promise<never>((_, reject) => {
          timeout = setTimeout(() => reject(new Error(t('d1m.usage.timeout'))), 15_000);
        }),
      ]);
      if (requestId === usageRequestId) dailyUsage = result;
    } catch (e) {
      if (requestId === usageRequestId) usageError = String(e);
    } finally {
      if (timeout) clearTimeout(timeout);
      if (requestId === usageRequestId) isLoadingUsage = false;
    }
  }

  /**
   * Manual sync: push + pull.
   *
   * `force: true` skips the push retry brake: if the user pressed "Sync" on
   * purpose, they should not wait out the cooldown left by the last failed push
   * (see AGENTS.md → D1 retry brake).
   */
  async function syncD1() {
    if (isD1Syncing || !d1Conectado()) return;
    isD1Syncing = true;
    try {
      await bridge.invoke('d1_sync_all', { force: true, source: 'manual-button' });
      await bridge.emit('show-toast', { message: t('cloud.toast.syncCompleta'), type: 'success' });
    } catch (e) {
      console.error('[D1] manual sync failed:', e);
      await bridge.emit('show-toast', { message: t('cloud.error.sync', { e: String(e) }), type: 'error' });
    } finally { isD1Syncing = false; }
  }

  /**
   * Imports a `.key` produced by the sync kit's `scripts/generate-key.mjs`
   * (`Core Station/Cloudflare D1`).
   *
   * The file is `{ workerUrl, schoolKey }`. It is read through the Rust command
   * `gd_read_file_base64` instead of the fs plugin's `readTextFile` because the
   * capabilities do NOT include `fs:allow-read-text-file`, and this way the path
   * can be anything (the `fs:allow-read-file` scope only covers
   * AppData/Downloads/Documents/Home/Temp).
   */
  async function importarKey() {
    if (isImporting) return;
    isImporting = true;
    try {
      // La lógica vive en `lib/d1KeyImport.ts` porque la necesita también la
      // portada del WelcomePage. Dos copias se desincronizarían justo en la
      // parte que protege los datos (la protección anti-mezcla).
      const cfg = await importarKeyDesdeArchivo({
        actual: d1Cfg?.schoolKey ? { workerUrl: d1Cfg.workerUrl, schoolKey: d1Cfg.schoolKey } : null,
      });
      if (!cfg) return;
      await loadD1Config();
      // El primer sync tras importar es best-effort: la clave ya quedó guardada,
      // así que un fallo de red no debe deshacer lo importado.
      try {
        await bridge.invoke('d1_sync_all', { force: true, source: 'key-import' });
      } catch (e) {
        console.warn('[D1] sync after import failed:', e);
        await bridge.emit('show-toast', { message: t('d1m.error.syncTrasImportar', { e: String(e) }), type: 'warning' });
      }
    } finally { isImporting = false; }
  }

  /**
   * Connect/disconnect the cloud.
   *
   * This is the escape hatch for the case the sync itself cannot solve: the
   * Drive backup is newer than the cloud, and any sync would re-apply the cloud
   * rows. Turning it off stops the periodic sync and the WebSocket, and the
   * flag persists across restarts (`lib/d1Connection.svelte.ts`). Turning it
   * back on does a FULL sync so the local database wins.
   */
  let cambiandoConexion = $state(false);

  async function alternarConexion() {
    if (cambiandoConexion) return;
    const hacia = !d1Conectado();
    if (!hacia) {
      const ok = await bridge.dialog.ask(t('d1m.conectar.askDesconectarMsg'), {
        title: t('d1m.conectar.askDesconectarTitulo'),
        kind: 'warning',
        okLabel: t('d1m.conectar.desconectar'),
        cancelLabel: t('comun.cancelar'),
      });
      if (!ok) return;
    }
    cambiandoConexion = true;
    try {
      await setD1Connected(hacia);
      await loadD1Config();
      await bridge.emit('show-toast', {
        message: hacia ? t('d1m.conectar.toastConectado') : t('d1m.conectar.toastDesconectado'),
        type: hacia ? 'success' : 'info',
      });
    } finally { cambiandoConexion = false; }
  }

  /** `stp_f83f…7290` → `••••••7290`: last 4 chars are enough to recognise it. */
  function claveMascarada(clave: string | undefined | null): string {
    if (!clave) return '—';
    return `••••••${clave.slice(-4)}`;
  }

  onMount(() => {
    const unsub = d1SyncManager.subscribe((s) => {
      d1SyncState = s as typeof d1SyncState;
      if (s.status === 'error') refreshD1ErrorDetalle();
    });
    void loadD1Config();
    return unsub;
  });

  const abierto = $derived(isCloudPanelOpen('d1'));
  const conectado = $derived(d1Conectado());
  /** Punto de estado: verde conectado, gris desconectado, rojo con error. */
  const hayError = $derived(!!conectado && d1SyncState.status === 'error');

  /**
   * Google cloud session (id token + perfil in localStorage).
   *
   * Only WelcomePage used to create it. When the app was connected through a
   * `.key` file, a recovery code or a Drive-only login ("sin-nube"), the
   * session simply does not exist and cloud features that authenticate with
   * Google (the admin panel, silent re-auth) have nothing to work with. This
   * card gives an already-connected user a way to create it without going
   * through the Welcome screen (which would mean resetting local data).
   */
  let perfilNube = $state<CloudPerfil | null>(getPerfilLocal());
  let iniciandoSesion = $state(false);
  let mensajeSesion = $state('');
  let sesionError = $state('');
  /** Key + recovery live in a sub-modal so the main panel stays short. */
  let mostrarAcceso = $state(false);

  async function iniciarSesionGoogle() {
    if (iniciandoSesion) return;
    iniciandoSesion = true;
    sesionError = '';
    mensajeSesion = t('d1m.sesion.esperando');
    try {
      const res = await iniciarSesionGoogleConNube({ onStatus: (m) => { mensajeSesion = m; } });
      if (res.status === 'ok') {
        await bridge.emit('show-toast', { message: t('d1m.sesion.conectada'), type: 'success' });
      } else if (res.status === 'sin-nube') {
        sesionError = t('d1m.sesion.sinNube', { msg: res.motivo });
        await bridge.emit('show-toast', { message: sesionError, type: 'warning' });
      } else if (res.status === 'error') {
        sesionError = res.error;
      }
      await loadD1Config();
    } finally {
      iniciandoSesion = false;
      mensajeSesion = '';
      perfilNube = getPerfilLocal();
    }
  }

  $effect(() => {
    const off = onCloudPerfilChange(() => { perfilNube = getPerfilLocal(); });
    return off;
  });

  $effect(() => {
    if (!abierto || !conectado || !d1Cfg) return;
    untrack(() => { void loadDailyUsage(); });
    return () => {
      usageRequestId++;
      isLoadingUsage = false;
    };
  });

  /**
   * ANDROID: la tira de métricas (<svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M8 13V3M3.5 7.5 8 3l4.5 4.5"/></svg> subidas / <svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M8 3v10M3.5 8.5 8 13l4.5-4.5"/></svg> bajadas / <svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8"/></svg> borrados) que en
   * escritorio vive en la card de Cloudflare del sidebar (`CloudCards`), que en
   * Android no existe (allí el acceso a la nube es el chip del header que abre
   * este panel). Mismo estado, misma cuenta, sin duplicar lectura.
   */
  const esAndroid = /Android/i.test(navigator.userAgent);
  function sumCounts(v: unknown): number {
    if (!v || typeof v !== 'object') return 0;
    return Object.values(v as Record<string, number>).reduce((a, b) => a + (Number(b) || 0), 0);
  }
  const pushedTotal = $derived(sumCounts(d1SyncState.lastResult?.pushed));
  const pulledTotal = $derived(sumCounts(d1SyncState.lastResult?.pulled));
</script>

<ModalBase
  {abierto}
  titulo={t('d1m.titulo')}
  subtitulo={t('cloud.sync.subtitle')}
  ancho="100%"
  anchoMaximo="860px"
  ajustarAltura
  onCerrar={closeCloudPanel}
>
    <!-- Sesión de Google (nube): la necesitan el panel admin y el refresh silencioso. -->
    <section class="tarjeta sesion-card" aria-label={t('d1m.sesion.titulo')}>
      <div class="seccion-titulo con-ic">
        <span class="ic">{@html ICONO.cuenta}</span>
        {t('d1m.sesion.titulo')}
      </div>
      {#if perfilNube}
        <div class="sesion-fila">
          <span class="sesion-email" title={perfilNube.email}>{perfilNube.email}</span>
          <span class="sesion-rol" class:es-admin={perfilNube.rol === 'admin'}>
            {t(perfilNube.rol === 'admin' ? 'adm.role.admin' : 'adm.role.user')}
          </span>
          <button
            class="btn-secundario chico sesion-rec"
            type="button"
            onclick={iniciarSesionGoogle}
            disabled={iniciandoSesion}
            title={t('d1m.sesion.reconectar')}
          >
            <span class="ic" class:gira={iniciandoSesion}>{@html ICONO.sync}</span>
            <span>{t('d1m.sesion.reconectar')}</span>
          </button>
        </div>
        <div class="uso-descripcion">{t('d1m.sesion.activa')}</div>
      {:else}
        <div class="uso-descripcion">{t('d1m.sesion.sin')}</div>
        {#if sesionError}
          <div class="sesion-error">{sesionError}</div>
        {/if}
        <button
          class="btn-secundario importar"
          type="button"
          onclick={iniciarSesionGoogle}
          disabled={iniciandoSesion}
        >
          <span class="ic" class:gira={iniciandoSesion}>{@html ICONO.sync}</span>
          <span>{iniciandoSesion ? mensajeSesion || t('d1m.sesion.esperando') : t('d1m.sesion.btn')}</span>
        </button>
      {/if}
    </section>

  {#if d1Cfg}
    <!-- Estado de la conexión: punto de color + texto + switch. -->
    <label class="tarjeta estado" class:es-error={hayError}>
      <span class="punto" class:on={conectado && !hayError} class:err={hayError} aria-hidden="true"></span>
      <span class="estado-txt">
        <span class="estado-titulo">{t('d1m.conectar.titulo')}</span>
        <span class="estado-desc">{conectado ? t('d1m.conectar.activo') : t('d1m.conectar.inactivo')}</span>
      </span>
      <span class="switch">
        <input type="checkbox" checked={conectado} onchange={alternarConexion} disabled={cambiandoConexion} />
        <span class="slider round"></span>
      </span>
    </label>

    {#if !conectado}
      <div class="aviso aviso-info">
        <span class="ic">{@html ICONO.aviso}</span>
        <span>{sinEmoji(t('d1m.conectar.aviso'))}</span>
      </div>
    {:else if d1SyncState.message && d1SyncState.status !== 'error'}
      <div class="aviso aviso-info">
        <span class="ic">{@html ICONO.aviso}</span>
        <span>{d1SyncState.message}</span>
      </div>
    {/if}

    <!-- Acciones principales. -->
    <div class="acciones">
      <button class="btn-primario" onclick={syncD1} disabled={isD1Syncing || !conectado} title={t('cloud.sync.title')} type="button">
        <span class="ic" class:gira={isD1Syncing}>{@html ICONO.sync}</span>
        <span>{isD1Syncing ? t('cloud.sync.btn.syncing') : t('cloud.sync.btn.sync')}</span>
      </button>
      {#if conectado}
        <button class="btn-secundario" onclick={alternarConexion} disabled={cambiandoConexion} type="button">
          <span class="ic">{@html ICONO.enchufe}</span>
          <span>{t('d1m.conectar.desconectar')}</span>
        </button>
      {/if}
      <button class="btn-secundario" onclick={() => (mostrarAcceso = true)} type="button">
        <span class="ic">{@html ICONO.llave}</span>
        <span>{t('d1m.acceso.btn')}</span>
      </button>
    </div>

    <!-- Última sincronización. -->
    <div class="tarjeta info-sync">
      <div class="info-linea">
        <span class="ic">{@html ICONO.reloj}</span>
        <span class="info-label">{t('cloud.sync.ultima')}</span>
        <strong class="info-valor">
          {conectado && d1SyncState.lastSync ? fmtFechaHoraNica(d1SyncState.lastSync, getLocale()) : '-'}
        </strong>
      </div>
      <div class="info-auto">{conectado ? t('cloud.sync.auto', { n: SYNC_PERIODICO_MIN }) : t('d1m.conectar.sinAuto')}</div>
    </div>

    {#if conectado}
      <section class="tarjeta uso-diario" aria-label={t('d1m.usage.titulo')}>
        <div class="uso-cabecera">
          <div class="uso-titulos">
            <div class="seccion-titulo">{t('d1m.usage.titulo')}</div>
            <div class="uso-descripcion">{t('d1m.usage.desc')}</div>
          </div>
          <button
            class="uso-refresh"
            onclick={loadDailyUsage}
            disabled={isLoadingUsage}
            type="button"
            aria-label={t('d1m.usage.reintentar')}
            title={t('d1m.usage.reintentar')}
          >
            <span class="ic" class:gira={isLoadingUsage}>{@html ICONO.sync}</span>
          </button>
        </div>
        {#if dailyUsage}
          {@const porcentajeLecturas = dailyUsage.readPercentage}
          {@const porcentajeEscrituras = dailyUsage.writePercentage}
          <div class="uso-metricas">
            <div class="uso-metrica">
              <div class="uso-valores">
                <strong>{Math.round(porcentajeLecturas)}%</strong>
                <span>{t('d1m.usage.lecturas')}: {dailyUsage.rowsRead.toLocaleString()} / {dailyUsage.dailyReadLimit.toLocaleString()}</span>
              </div>
              <div
                class="uso-barra"
                class:uso-warn={porcentajeLecturas >= 70 && porcentajeLecturas < 90}
                class:uso-critico={porcentajeLecturas >= 90}
                role="progressbar"
                aria-valuemin="0"
                aria-valuemax="100"
                aria-valuenow={Math.min(100, Math.round(porcentajeLecturas))}
                aria-label={`${t('d1m.usage.lecturas')}: ${Math.round(porcentajeLecturas)}%`}
              >
                <div class="uso-progreso" style={`width:${Math.min(100, Math.max(0, porcentajeLecturas))}%`}></div>
              </div>
            </div>
            <div class="uso-metrica">
              <div class="uso-valores">
                <strong>{Math.round(porcentajeEscrituras)}%</strong>
                <span>{t('d1m.usage.escrituras')}: {dailyUsage.rowsWritten.toLocaleString()} / {dailyUsage.dailyWriteLimit.toLocaleString()}</span>
              </div>
              <div
                class="uso-barra"
                class:uso-warn={porcentajeEscrituras >= 70 && porcentajeEscrituras < 90}
                class:uso-critico={porcentajeEscrituras >= 90}
                role="progressbar"
                aria-valuemin="0"
                aria-valuemax="100"
                aria-valuenow={Math.min(100, Math.round(porcentajeEscrituras))}
                aria-label={`${t('d1m.usage.escrituras')}: ${Math.round(porcentajeEscrituras)}%`}
              >
                <div class="uso-progreso" style={`width:${Math.min(100, Math.max(0, porcentajeEscrituras))}%`}></div>
              </div>
            </div>
          </div>
          <div class="uso-pie">
            <span>{t('d1m.usage.utc', { day: dailyUsage.dayUtc })}</span>
            <span>{t('d1m.usage.actualizado', { time: new Date(dailyUsage.updatedAt).toLocaleTimeString() })}</span>
          </div>
          {#if usageError}
            <div class="uso-estado error">{t('d1m.usage.error', { error: usageError })}</div>
          {/if}
        {:else if isLoadingUsage}
          <div class="uso-estado">{t('d1m.usage.cargando')}</div>
        {:else}
          <div class="uso-estado error">{t('d1m.usage.error', { error: usageError })}</div>
        {/if}
      </section>
    {/if}

    <!-- ANDROID: métricas de la última sync (equivalente de la card del
         sidebar de escritorio). La ejecución del sync sigue opaca por diseño;
         esto solo informa qué movió la última pasada. -->
    {#if esAndroid && conectado}
      {#if d1SyncState.lastResult}
        <div class="tarjeta metricas-sync">
          <div class="seccion-titulo">{t('d1m.metrics.titulo')}</div>
          <div class="metricas-fila">
            <span class="metrica up"><strong><svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M8 13V3M3.5 7.5 8 3l4.5 4.5"/></svg> {pushedTotal}</strong><span>{t('d1m.metrics.subidas')}</span></span>
            <span class="metrica down"><strong><svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M8 3v10M3.5 8.5 8 13l4.5-4.5"/></svg> {pulledTotal}</strong><span>{t('d1m.metrics.bajadas')}</span></span>
            <span class="metrica del"><strong><svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8"/></svg> {d1SyncState.lastResult.deletedApplied}</strong><span>{t('d1m.metrics.borrados')}</span></span>
          </div>
        </div>
      {:else}
        <div class="tarjeta metricas-sync vacia">
          <div class="seccion-titulo">{t('d1m.metrics.titulo')}</div>
          <div class="metricas-nada">{t('ccards.sinSincronizar')}</div>
        </div>
      {/if}
    {/if}

    {#if conectado && d1SyncState.status === 'error' && d1SyncState.message}
      <div class="tarjeta caja-error">
        <div class="caja-error-titulo">
          <span class="ic">{@html ICONO.error}</span>
          {t('cloud.errorSync.titulo')}
        </div>
        <p class="caja-error-msg">{d1SyncState.message}</p>
        <button class="btn-secundario chico" onclick={copiarD1Error} type="button">
          <span class="ic">{@html ICONO.copiar}</span>
          <span>{sinEmoji(t('cloud.copiarDiagnostico'))}</span>
        </button>
      </div>
    {/if}

  {:else}
    <div class="vacio">
      <div class="vacio-ico">{@html iconoCloudflare(34)}</div>
      <p class="vacio-txt">{t('d1m.vacio')}</p>
      <button class="btn-primario grande" onclick={importarKey} disabled={isImporting} type="button">
        <span class="ic">{@html ICONO.llave}</span>
        <span>{isImporting ? sinEmoji(t('d1m.importando')) : sinEmoji(t('d1m.importar'))}</span>
      </button>
      <p class="vacio-hint">{t('d1m.vacioHint')}</p>
    </div>
  {/if}
</ModalBase>

<!--
  Access sub-modal: school key (copy, share by QR, import) and recovery codes.
  They used to be cards in the main panel; they are setup/recovery tools, not
  something read on every visit, so they now live behind the "Access" button.
-->
<ModalBase
  abierto={mostrarAcceso && !!d1Cfg}
  titulo={t('d1m.acceso.titulo')}
  subtitulo={t('d1m.acceso.sub')}
  ancho="100%"
  anchoMaximo="560px"
  ajustarAltura
  onCerrar={() => (mostrarAcceso = false)}
>
  {#if d1Cfg}
    <!--
      La clave se muestra ENMASCARADA: alcanza para reconocerla, no para
      filtrarla en una captura. El botón de copiar sí copia la clave real.
    -->
    <section class="tarjeta clave-card">
      <div class="seccion-titulo con-ic">
        <span class="ic">{@html ICONO.llave}</span>
        {t('d1m.clave')}
      </div>
      <div class="clave-fila">
        <input
          class="input-mono"
          readonly
          value={claveMascarada(d1Cfg.schoolKey)}
          aria-label={t('d1m.clave')}
          spellcheck="false"
        />
        <button
          class="btn-copiar"
          onclick={copiarClave}
          disabled={!d1Cfg.schoolKey}
          type="button"
          aria-label={t('rep.copiar.btn')}
          title={t('rep.copiar.btn')}
        >
          <span class="ic" class:es-check={claveCopiada}>{@html claveCopiada ? ICONO.check : ICONO.copiar}</span>
        </button>
      </div>

      <!-- Diagnóstico: a dónde apunta y con qué clave. -->
      <div class="diag">
        <div class="diag-fila">
          <span class="diag-label">{t('d1m.worker')}</span>
          <span class="diag-valor mono" title={d1Cfg.workerUrl}>{d1Cfg.workerUrl}</span>
        </div>
        <div class="diag-fila">
          <span class="diag-label">{t('d1m.clave')}</span>
          <span class="diag-valor mono">{claveMascarada(d1Cfg.schoolKey)}</span>
        </div>
      </div>

      <!--
        QR para pasar la conexión a otro dispositivo (el teléfono lo escanea y
        la app se abre sola con la clave puesta).
      -->
      <button
        class="btn-secundario qr-boton"
        onclick={() => (mostrarQR = !mostrarQR)}
        disabled={!urlConexion}
        type="button"
        aria-expanded={mostrarQR}
      >
        <span class="ic">{@html ICONO.qr}</span>
        <span>{t(mostrarQR ? 'd1m.qrOcultar' : 'd1m.qrVer')}</span>
      </button>

      {#if mostrarQR && svgQR}
        <div class="qr-panel">
          <div class="qr-imagen">{@html svgQR}</div>
          <p class="qr-texto">{t('d1m.qrDesc')}</p>
          <div class="qr-link">
            <code class="mono">{urlConexion}</code>
            <button
              class="btn-copiar"
              onclick={copiarLinkConexion}
              type="button"
              aria-label={t('rep.copiar.btn')}
              title={t('rep.copiar.btn')}
            >
              <span class="ic" class:es-check={qrCopiado}>{@html qrCopiado ? ICONO.check : ICONO.copiar}</span>
            </button>
          </div>
        </div>
      {/if}

      <button class="btn-secundario importar" onclick={importarKey} disabled={isImporting} type="button">
        <span class="ic">{@html ICONO.llave}</span>
        <span>{isImporting ? sinEmoji(t('d1m.importando')) : sinEmoji(t('d1m.importar'))}</span>
      </button>
    </section>

    <!--
      Códigos de recuperación. Sin Google, esta es la única vía para volver a
      obtener la clave si se pierde el equipo. Se muestran UNA vez (en KV solo
      queda su hash) y regenerar invalida los anteriores.
    -->
    <section class="tarjeta recuperacion">
      <div class="seccion-titulo con-ic">
        <span class="ic">{@html ICONO.llave}</span>
        {t('d1m.recovery.titulo')}
      </div>
      <div class="uso-descripcion">{t('d1m.recovery.desc')}</div>

      {#if codigosRecuperacion}
        <div class="rec-aviso">{t('d1m.recovery.aviso')}</div>
        <div class="rec-codigos">
          {#each codigosRecuperacion as c}
            <div class="rec-codigo">{c}</div>
          {/each}
        </div>
        <div class="rec-acciones">
          <button class="btn-secundario" type="button" onclick={copiarCodigosRecuperacion}>
            <span class="ic" class:es-check={codigosCopiados}>{@html codigosCopiados ? ICONO.check : ICONO.copiar}</span>
            <span>{t('d1m.recovery.copiar')}</span>
          </button>
          <button class="btn-secundario" type="button" onclick={descargarCodigosRecuperacion}>
            <span>{t('d1m.recovery.descargar')}</span>
          </button>
        </div>
        <button class="btn-secundario chico" type="button" onclick={() => (codigosRecuperacion = null)}>
          {t('d1m.recovery.listo')}
        </button>
      {:else}
        <button
          class="btn-secundario importar"
          type="button"
          onclick={regenerarRecuperacion}
          disabled={regenerandoCodigos}
        >
          <span class="ic" class:gira={regenerandoCodigos}>{@html ICONO.sync}</span>
          <span>{regenerandoCodigos ? t('d1m.recovery.generando') : t('d1m.recovery.btn')}</span>
        </button>
      {/if}
    </section>
  {/if}
</ModalBase>

<style>
  @keyframes d1m-spin { to { transform: rotate(360deg); } }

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

  .seccion-titulo {
    font-size: 0.62rem;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    font-weight: 700;
    color: var(--text-muted);
  }
  .seccion-titulo.con-ic {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin-bottom: 0.55rem;
  }

  .ic {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    line-height: 0;
  }
  .ic.gira { animation: d1m-spin 1s linear infinite; }

  /* ---------- Estado de la conexión ---------- */
  .estado {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    cursor: pointer;
    transition: border-color 0.15s ease, background 0.15s ease;
  }
  .estado:hover { border-color: var(--card-hover-border); }
  .estado:has(input:disabled) { opacity: 0.6; cursor: default; }
  .estado.es-error { border-color: color-mix(in srgb, var(--danger) 45%, transparent); }

  .punto {
    width: 9px;
    height: 9px;
    flex-shrink: 0;
    border-radius: 50%;
    background: var(--text-muted);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--text-muted) 18%, transparent);
  }
  .punto.on {
    background: var(--success);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--success) 20%, transparent);
  }
  .punto.err {
    background: var(--danger);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--danger) 20%, transparent);
  }

  .estado-txt { line-height: 1.25; min-width: 0; flex: 1; }
  .estado-titulo { display: block; font-size: 0.8rem; font-weight: 600; color: var(--text-primary); }
  .estado-desc { display: block; font-size: 0.68rem; color: var(--text-muted); }

  /* El switch es global (App.css); acá solo se tokenizan sus colores. */
  .estado .slider {
    background: var(--bg-tertiary);
    border-color: var(--border);
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .estado input:checked + .slider {
    background: var(--primary-color);
    border-color: transparent;
  }

  /* ---------- Avisos ---------- */
  .aviso {
    display: flex;
    align-items: flex-start;
    gap: 0.45rem;
    margin-bottom: 0.75rem;
    padding: 0.6rem 0.7rem;
    border-radius: var(--radius);
    font-size: 0.74rem;
    line-height: 1.5;
    color: var(--text-secondary);
    background: color-mix(in srgb, var(--info) 10%, transparent);
    border: 1px solid color-mix(in srgb, var(--info) 30%, transparent);
  }
  .aviso .ic { color: var(--info); margin-top: 1px; }

  /* ---------- Botones ---------- */
  .acciones {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
    margin-bottom: 0.75rem;
  }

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
  .btn-secundario.chico { padding: 0.3rem 0.6rem; font-size: 0.68rem; margin-top: 0.55rem; }
  .btn-primario.grande { padding: 0.6rem 1.3rem; font-size: 0.85rem; }

  /* ---------- Última sincronización ---------- */
  .info-linea {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.72rem;
    color: var(--text-muted);
  }
  .info-linea .ic { color: var(--text-muted); }
  .info-valor { color: var(--text-primary); font-weight: 600; margin-left: auto; }
  .info-auto { margin-top: 0.3rem; font-size: 0.66rem; color: var(--text-muted); }

  /* ---------- Cuota diaria ---------- */
  .uso-cabecera {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.75rem;
  }
  .uso-titulos { min-width: 0; }
  .uso-descripcion {
    margin-top: 0.2rem;
    color: var(--text-muted);
    font-size: 0.62rem;
    line-height: 1.4;
  }

  /* ---------- Sesión de Google (nube) ---------- */
  .tarjeta.sesion-card { margin-top: 0.6rem; }
  .sesion-card .uso-descripcion { margin-bottom: 0.55rem; }
  .sesion-fila {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-top: 0.45rem;
  }
  .sesion-email {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-primary);
    font-size: 0.72rem;
    font-weight: 600;
  }
  .sesion-rol {
    flex-shrink: 0;
    padding: 0.15rem 0.45rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--card-border);
    color: var(--text-muted);
    font-size: 0.6rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }
  .sesion-rol.es-admin {
    color: var(--primary-color);
    border-color: color-mix(in srgb, var(--primary-color) 45%, transparent);
  }
  .sesion-error {
    margin-bottom: 0.55rem;
    padding: 0.4rem 0.55rem;
    border-radius: var(--radius-sm);
    border: 1px solid color-mix(in srgb, var(--danger) 38%, transparent);
    background: color-mix(in srgb, var(--danger) 12%, transparent);
    color: var(--text-primary);
    font-size: 0.66rem;
    line-height: 1.4;
    word-break: break-word;
  }

  /* ---------- Códigos de recuperación ---------- */
  .tarjeta.recuperacion { margin-top: 0.6rem; }
  .tarjeta.recuperacion .uso-descripcion { margin-bottom: 0.55rem; }
  .rec-aviso {
    margin-bottom: 0.5rem;
    padding: 0.4rem 0.55rem;
    border-radius: var(--radius-sm);
    border: 1px solid color-mix(in srgb, var(--warning) 38%, transparent);
    background: color-mix(in srgb, var(--warning) 12%, transparent);
    color: var(--text-primary);
    font-size: 0.66rem;
    line-height: 1.4;
  }
  .rec-codigos {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
    gap: 0.3rem;
    margin-bottom: 0.5rem;
  }
  .rec-codigo {
    font: 600 0.74rem/1.4 ui-monospace, SFMono-Regular, Menlo, monospace;
    letter-spacing: 0.3px;
    text-align: center;
    padding: 0.38rem 0.4rem;
    border-radius: var(--radius-sm);
    border: 1px solid color-mix(in srgb, var(--primary-color) 32%, transparent);
    background: color-mix(in srgb, var(--primary-color) 10%, transparent);
    color: var(--text-primary);
  }
  .rec-acciones {
    display: flex;
    gap: 0.4rem;
  }
  .rec-acciones > .btn-secundario { flex: 1; justify-content: center; }
  .uso-refresh {
    width: 30px;
    height: 30px;
    flex: 0 0 auto;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.14s ease, color 0.14s ease;
  }
  .uso-refresh:not(:disabled):hover { background: var(--bg-hover); color: var(--text-primary); }
  .uso-refresh:disabled { opacity: 0.5; cursor: default; }

  .uso-metricas { display: grid; gap: 0.35rem; margin-top: 0.7rem; }
  .uso-valores {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    margin-bottom: 0.35rem;
  }
  .uso-valores strong { color: var(--text-primary); font-size: 1.05rem; }
  .uso-valores span { color: var(--text-secondary); font-size: 0.68rem; text-align: right; }

  .uso-barra {
    height: 7px;
    overflow: hidden;
    border-radius: 999px;
    background: var(--bg-tertiary);
  }
  .uso-progreso {
    height: 100%;
    border-radius: inherit;
    background: var(--primary-color);
    transition: width 0.2s ease;
  }
  .uso-barra.uso-warn .uso-progreso { background: var(--warning); }
  .uso-barra.uso-critico .uso-progreso { background: var(--danger); }

  .uso-pie {
    display: flex;
    justify-content: space-between;
    gap: 0.5rem;
    margin-top: 0.55rem;
    color: var(--text-muted);
    font-size: 0.62rem;
  }
  .uso-estado { margin-top: 0.65rem; color: var(--text-muted); font-size: 0.7rem; }
  .uso-estado.error { color: var(--danger); overflow-wrap: anywhere; }

  /* ---------- Métricas (Android) ---------- */
  .metricas-sync.vacia { opacity: 0.8; }
  .metricas-fila {
    display: grid;
    /* UNA sola fila: 3 columnas iguales; envolver dejaba la tercera métrica
       afuera en un teléfono y la fila "se partía" en dos. */
    grid-template-columns: repeat(3, 1fr);
    gap: 0.35rem;
    margin-top: 0.5rem;
  }
  /* Cada métrica apila número arriba y etiqueta abajo: así las tres caben en
     una línea sin recortar la etiqueta ni depender del texto traducido. */
  .metrica {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.1rem;
    min-width: 0;
    text-align: center;
  }
  .metrica strong { font-size: 0.85rem; font-weight: 700; }
  .metrica span {
    font-size: 0.56rem;
    color: var(--text-muted);
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .metrica.up strong { color: var(--success); }
  .metrica.down strong { color: var(--info); }
  .metrica.del strong { color: var(--danger); }
  .metricas-nada { margin-top: 0.4rem; font-size: 0.7rem; color: var(--text-muted); }

  /* ---------- Error de sincronización ---------- */
  .caja-error {
    border-color: color-mix(in srgb, var(--danger) 40%, transparent);
    background: color-mix(in srgb, var(--danger) 10%, var(--card-bg));
  }
  .caja-error-titulo {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin-bottom: 0.6rem;
    color: var(--danger);
    font-size: 0.66rem;
    text-transform: uppercase;
    letter-spacing: 0.6px;
    font-weight: 700;
  }
  .caja-error-msg {
    margin: 0;
    padding: 0.55rem 0.65rem;
    border-radius: var(--radius);
    background: color-mix(in srgb, var(--danger) 12%, transparent);
    color: var(--text-primary);
    font-size: 0.74rem;
    line-height: 1.5;
    border-left: 3px solid var(--danger);
    word-break: break-word;
  }

  /* ---------- Clave del colegio ---------- */
  .clave-fila { display: flex; align-items: center; gap: 0.4rem; }
  .input-mono {
    flex: 1;
    min-width: 0;
    padding: 0.4rem 0.6rem;
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    color: var(--text-primary);
    font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    font-size: 0.74rem;
    outline: none;
    transition: border-color 0.14s ease, box-shadow 0.14s ease;
  }
  .input-mono:focus { border-color: var(--input-focus-border); box-shadow: 0 0 0 3.5px var(--primary-light); }
  .btn-copiar {
    width: 32px;
    height: 32px;
    flex: 0 0 auto;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.14s ease, color 0.14s ease, border-color 0.14s ease;
  }
  .btn-copiar:not(:disabled):hover {
    background: var(--bg-hover);
    border-color: var(--border-hover);
    color: var(--text-primary);
  }
  .btn-copiar:disabled { opacity: 0.5; cursor: default; }
  .btn-copiar .ic.es-check { color: var(--success); }

  .diag {
    margin-top: 0.6rem;
    padding: 0.55rem 0.65rem;
    border-radius: var(--radius);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
  }
  .diag-fila { display: flex; align-items: baseline; gap: 0.4rem; min-width: 0; }
  .diag-label {
    font-size: 0.58rem;
    text-transform: uppercase;
    letter-spacing: 0.4px;
    color: var(--text-muted);
    flex-shrink: 0;
  }
  .diag-valor {
    font-size: 0.68rem;
    color: var(--text-secondary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }

  .btn-secundario.importar { margin-top: 0.6rem; width: 100%; }

  /* ---------- QR para compartir la conexion ---------- */
  .qr-boton { margin-top: 0.5rem; width: 100%; }
  .qr-panel {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.6rem;
    margin-top: 0.6rem;
    padding: 0.85rem;
    border: 1px solid var(--border);
    border-radius: var(--radius, 12px);
    background: var(--bg-tertiary, rgba(127, 127, 127, 0.08));
  }
  .qr-imagen {
    background: #fff;
    padding: 0.5rem;
    border-radius: var(--radius-sm, 7px);
    line-height: 0;
  }
  .qr-imagen :global(svg) { display: block; }
  .qr-texto {
    margin: 0;
    font-size: 0.75rem;
    line-height: 1.45;
    color: var(--text-secondary);
    text-align: center;
  }
  .qr-link {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    width: 100%;
    min-width: 0;
  }
  .qr-link code {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.7rem;
    color: var(--text-muted);
  }
  /* ---------- Estado vacío ---------- */
  .vacio { text-align: center; padding: 0.75rem 0.25rem 0.5rem; }
  .vacio-ico {
    display: flex;
    justify-content: center;
    color: var(--text-muted);
    margin-bottom: 0.65rem;
  }
  .vacio-txt { margin: 0 0 1rem; color: var(--text-secondary); font-size: 0.82rem; line-height: 1.5; }
  .vacio-hint { margin: 0.85rem 0 0; color: var(--text-muted); font-size: 0.68rem; line-height: 1.5; }
</style>
