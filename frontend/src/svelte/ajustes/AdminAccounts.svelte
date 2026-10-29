<script lang="ts">
  /**
   * AdminAccounts — in-app panel to manage the cloud accounts stored in the
   * Cloudflare D1 (list, suspend/restore, purge data, delete account).
   *
   * Replaces the token-copying ritual of `cloudflare-sync/scripts/admin.mjs`:
   * the app already holds a Google ID token for the signed-in administrator
   * (`cloudAuth.getValidAuthToken()` refreshes it silently), and the worker
   * accepts it on `/admin/*` with CORS open for the WebView.
   *
   * Only rendered for profiles with `rol === 'admin'` (the section is hidden
   * in ConfiguracionPage, and this component double-checks it in case a
   * deep-link opened it directly).
   */
  import { onMount } from 'svelte';
  import { bridge } from '../../lib/bridge';
  import { t } from '../../lib/i18n.svelte';
  import {
    DEFAULT_WORKER_URL,
    deleteAccount,
    deleteUserData,
    fetchAdminUsers,
    getPerfilLocal,
    suspendUser,
    type AdminUserInfo,
  } from '../../lib/cloudAuth';
  import { d1SyncService } from '../../lib/d1SyncService';
  import ModalBase from '../modales/ModalBase.svelte';

  const isAndroid = /Android/i.test(navigator.userAgent);
  const isWindows = /Windows/i.test(navigator.userAgent);
  const isPhone = isAndroid || (window.innerWidth <= 768 && !isWindows);

  const ACCENT = 'var(--success)';

  const SVG = (paths: string, size = 16) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO: Record<string, string> = {
    usuarios: SVG('<circle cx="9" cy="8" r="3.2"/><path d="M3.5 19.5a5.5 5.5 0 0 1 11 0"/><path d="M15.5 5.3a3.2 3.2 0 0 1 0 5.4"/><path d="M17.5 19.5a5.5 5.5 0 0 0-2.2-4.4"/>', 22),
    refresh: SVG('<path d="M20 11.5a8 8 0 1 0-.6 4.5"/><path d="M20.5 5.5v5h-5"/>'),
    suspend: SVG('<path d="M9.5 5.5v13M14.5 5.5v13"/>'),
    restore: SVG('<path d="M8 5.5v13l10-6.5z"/>'),
    eraseData: SVG('<path d="M4.5 7.5h15"/><path d="M9 7.5V5.4a1.4 1.4 0 0 1 1.4-1.4h3.2A1.4 1.4 0 0 1 15 5.4v2.1"/><path d="M6.5 7.5 7.4 19a1.6 1.6 0 0 0 1.6 1.5h6a1.6 1.6 0 0 0 1.6-1.5l.9-11.5"/>'),
    trash: SVG('<path d="M4.5 7.5h15"/><path d="M9 7.5V5.4a1.4 1.4 0 0 1 1.4-1.4h3.2A1.4 1.4 0 0 1 15 5.4v2.1"/><path d="M6.5 7.5 7.4 19a1.6 1.6 0 0 0 1.6 1.5h6a1.6 1.6 0 0 0 1.6-1.5l.9-11.5"/><path d="M10.4 11v6M13.6 11v6"/>'),
  };

  /** Effective worker URL: the D1 config first, the bundled default as fallback. */
  async function resolverWorkerUrl(): Promise<string> {
    const cfg = await d1SyncService.getConfig().catch(() => null);
    return cfg?.workerUrl || DEFAULT_WORKER_URL;
  }

  let autorizado = $state(getPerfilLocal()?.rol === 'admin');
  let usuarios = $state<AdminUserInfo[]>([]);
  let cargando = $state(false);
  let errorCarga = $state('');
  /** email -> name of the action currently running on that row. */
  let ocupado = $state<Record<string, string>>({});

  let worker = $state('');

  async function cargar() {
    if (!autorizado) return;
    cargando = true;
    errorCarga = '';
    try {
      worker = await resolverWorkerUrl();
      usuarios = await fetchAdminUsers(worker);
    } catch (e) {
      errorCarga = e instanceof Error ? e.message : String(e);
      usuarios = [];
    } finally {
      cargando = false;
    }
  }

  onMount(() => {
    autorizado = getPerfilLocal()?.rol === 'admin';
    void cargar();
  });

  async function toast(message: string, type: 'success' | 'error') {
    await bridge.emit('show-toast', { message, type });
  }

  async function accionSuspend(u: AdminUserInfo, suspender: boolean) {
    ocupado = { ...ocupado, [u.email]: 'suspend' };
    try {
      await suspendUser(u.email, suspender, worker || DEFAULT_WORKER_URL);
      u.suspendido = suspender;
      usuarios = [...usuarios];
      await toast(t(suspender ? 'adm.suspend.done' : 'adm.restore.done', { email: u.email }), 'success');
    } catch (e) {
      await toast(t('adm.error', { msg: e instanceof Error ? e.message : String(e) }), 'error');
    } finally {
      const resto = { ...ocupado };
      delete resto[u.email];
      ocupado = resto;
    }
  }

  // ── Deletion confirmation (typed email, same standard as the CLI) ──
  type ModoBorrado = 'data' | 'account';
  let confirmacion = $state<{ email: string; modo: ModoBorrado } | null>(null);
  let textoEscrito = $state('');
  const coincidencia = $derived(
    !!confirmacion && textoEscrito.trim().toLowerCase() === confirmacion.email.toLowerCase(),
  );
  let procesando = $state(false);

  function abrirConfirmacion(email: string, modo: ModoBorrado) {
    confirmacion = { email, modo };
    textoEscrito = '';
  }

  function cerrarConfirmacion() {
    confirmacion = null;
    textoEscrito = '';
  }

  async function confirmarBorrado() {
    if (!confirmacion || !coincidencia || procesando) return;
    const { email, modo } = confirmacion;
    procesando = true;
    const url = worker || DEFAULT_WORKER_URL;
    try {
      if (modo === 'data') {
        const rows = await deleteUserData(email, url);
        await toast(t('adm.deleteData.done', { rows, email }), 'success');
      } else {
        const rows = await deleteAccount(email, url);
        await toast(t('adm.deleteAccount.done', { email, rows }), 'success');
        usuarios = usuarios.filter(u => u.email.toLowerCase() !== email);
      }
      cerrarConfirmacion();
    } catch (e) {
      await toast(t('adm.error', { msg: e instanceof Error ? e.message : String(e) }), 'error');
    } finally {
      procesando = false;
    }
  }

  function fechaCreado(v: string): string {
    if (!v) return '—';
    const d = new Date(v.includes('T') || v.includes('-') ? v : Number(v) * 1000);
    return Number.isNaN(d.getTime()) ? v : d.toLocaleDateString();
  }
</script>

  function fechaCreado(v: string): string {
    if (!v) return '—';
    const d = new Date(v.includes('T') || v.includes('-') ? v : Number(v) * 1000);
    return Number.isNaN(d.getTime()) ? v : d.toLocaleDateString();
  }

  function iniciales(u: AdminUserInfo): string {
    const base = (u.nombre || u.email || '?').trim();
    const partes = base.split(/\s+/).filter(Boolean);
    if (partes.length >= 2) return (partes[0][0] + partes[1][0]).toUpperCase();
    return base.slice(0, 2).toUpperCase();
  }

  const stats = $derived({
    total: usuarios.length,
    activas: usuarios.filter(u => !u.suspendido).length,
    suspendidas: usuarios.filter(u => u.suspendido).length,
    admins: usuarios.filter(u => u.rol === 'admin').length,
  });
</script>

<div class="adm-page">
  {#if !autorizado}
    <div class="category-card adm-card">
      <div class="adm-notauth">
        <span class="adm-notauth-ico" aria-hidden="true">{@html ICONO.usuarios}</span>
        <div>
          <h3 class="adm-notauth-titulo">{t('adm.notAuthorized.title')}</h3>
          <p class="adm-notauth-txt">{t('adm.notAuthorized.desc')}</p>
        </div>
      </div>
    </div>
  {:else}
    <div class="category-card adm-card">
      <div class="adm-head">
        <div class="adm-head-txt">
          <span class="adm-head-ico" aria-hidden="true">{@html ICONO.usuarios}</span>
          <div>
            <h3>{t('adm.title')}</h3>
            <p class="adm-desc">{t('adm.subtitle')}</p>
          </div>
        </div>
        <button
          type="button"
          class="btn-mac btn-ghost adm-btn"
          onclick={() => void cargar()}
          disabled={cargando}
          title={t('adm.refresh')}
        >
          <span class="adm-btn-ico" class:girando={cargando} aria-hidden="true">{@html ICONO.refresh}</span>
          {#if !isPhone}<span>{t('adm.refresh')}</span>{/if}
        </button>
      </div>

      {#if cargando && usuarios.length === 0}
        <div class="adm-estado">{t('adm.loading')}</div>
      {:else if errorCarga}
        <div class="adm-error" role="alert">
          <span>{t('adm.loadError')}</span>
          <span class="adm-error-det">{errorCarga}</span>
          <button type="button" class="btn-mac adm-btn" onclick={() => void cargar()}>{t('adm.retry')}</button>
        </div>
      {:else if usuarios.length === 0 && !cargando}
        <div class="adm-estado">{t('adm.empty')}</div>
      {:else}
        <div class="adm-stats">
          <div class="adm-stat">
            <span class="adm-stat-valor">{stats.total}</span>
            <span class="adm-stat-label">{t('adm.stats.total')}</span>
          </div>
          <div class="adm-stat adm-stat-ok">
            <span class="adm-stat-valor">{stats.activas}</span>
            <span class="adm-stat-label">{t('adm.stats.active')}</span>
          </div>
          <div class="adm-stat adm-stat-warn">
            <span class="adm-stat-valor">{stats.suspendidas}</span>
            <span class="adm-stat-label">{t('adm.stats.suspended')}</span>
          </div>
          <div class="adm-stat adm-stat-accent">
            <span class="adm-stat-valor">{stats.admins}</span>
            <span class="adm-stat-label">{t('adm.stats.admins')}</span>
          </div>
        </div>

        {#if isPhone}
          <div class="adm-cards">
            {#each usuarios as u (u.email)}
              {@const ocupada = !!ocupado[u.email]}
              {@const esAdmin = u.rol === 'admin'}
              <div class="adm-card-fila" class:adm-card-susp={u.suspendido}>
                <div class="adm-card-l1">
                  <span class="adm-avatar" class:adm-avatar-admin={esAdmin}>{iniciales(u)}</span>
                  <span class="adm-nombre">{u.nombre || u.email}</span>
                  {#if u.suspendido}
                    <span class="adm-pill adm-pill-susp">{t('adm.status.suspended')}</span>
                  {:else}
                    <span class="adm-pill adm-pill-ok">{t('adm.status.active')}</span>
                  {/if}
                </div>
                <div class="adm-card-l2">
                  <span class="adm-mail">{u.email}</span>
                  <span class="adm-fecha">{fechaCreado(u.creado)}</span>
                </div>
                <div class="adm-acciones">
                  {#if esAdmin}
                    <span class="adm-pill adm-pill-admin">{t('adm.role.admin')}</span>
                    <span class="adm-protected">{t('adm.protected')}</span>
                  {:else}
                    <button type="button" class="btn-mac adm-btn {u.suspendido ? 'btn-success' : ''}"
                      disabled={ocupada || cargando}
                      onclick={() => void accionSuspend(u, !u.suspendido)}>
                      <span class="adm-btn-ico" aria-hidden="true">{@html u.suspendido ? ICONO.restore : ICONO.suspend}</span>
                      <span>{u.suspendido ? t('adm.action.restore') : t('adm.action.suspend')}</span>
                    </button>
                    <button type="button" class="btn-mac btn-warning adm-btn"
                      disabled={ocupada || cargando}
                      onclick={() => abrirConfirmacion(u.email, 'data')}>
                      <span class="adm-btn-ico" aria-hidden="true">{@html ICONO.eraseData}</span>
                      <span>{t('adm.action.deleteData')}</span>
                    </button>
                    <button type="button" class="btn-mac btn-danger adm-btn"
                      disabled={ocupada || cargando}
                      onclick={() => abrirConfirmacion(u.email, 'account')}>
                      <span class="adm-btn-ico" aria-hidden="true">{@html ICONO.trash}</span>
                      <span>{t('adm.action.deleteAccount')}</span>
                    </button>
                  {/if}
                </div>
              </div>
            {/each}
          </div>
        {:else}
          <div class="adm-tabla-wrap scrollbar-compact-y">
            <table class="adm-tabla">
              <thead>
                <tr>
                  <th>{t('adm.col.account')}</th>
                  <th>{t('adm.col.role')}</th>
                  <th>{t('adm.col.created')}</th>
                  <th>{t('adm.col.status')}</th>
                  <th class="adm-col-acciones">{t('adm.col.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {#each usuarios as u (u.email)}
                  {@const ocupada = !!ocupado[u.email]}
                  {@const esAdmin = u.rol === 'admin'}
                  <tr class:adm-fila-susp={u.suspendido}>
                    <td class="adm-td-cuenta">
                      <span class="adm-avatar" class:adm-avatar-admin={esAdmin}>{iniciales(u)}</span>
                      <span class="adm-cuenta-txt">
                        <span class="adm-nombre">{u.nombre || '—'}</span>
                        <span class="adm-mail">{u.email}</span>
                      </span>
                    </td>
                    <td>
                      <span class="adm-pill" class:adm-pill-admin={esAdmin}>
                        {esAdmin ? t('adm.role.admin') : t('adm.role.user')}
                      </span>
                    </td>
                    <td class="adm-fecha">{fechaCreado(u.creado)}</td>
                    <td>
                      <span class="adm-pill-celda" class:adm-pill-susp={u.suspendido}>
                        {u.suspendido ? t('adm.status.suspended') : t('adm.status.active')}
                      </span>
                    </td>
                    <td class="adm-col-acciones">
                      {#if esAdmin}
                        <span class="adm-protected">{t('adm.protected')}</span>
                      {:else}
                        <div class="adm-acciones">
                          <button type="button" class="btn-mac adm-btn adm-btn-icono {u.suspendido ? 'btn-success' : ''}"
                            disabled={ocupada || cargando}
                            title={u.suspendido ? t('adm.action.restore') : t('adm.action.suspend')}
                            onclick={() => void accionSuspend(u, !u.suspendido)}>
                            <span class="adm-btn-ico" aria-hidden="true">{@html u.suspendido ? ICONO.restore : ICONO.suspend}</span>
                          </button>
                          <button type="button" class="btn-mac btn-warning adm-btn adm-btn-icono"
                            disabled={ocupada || cargando}
                            title={t('adm.action.deleteData')}
                            onclick={() => abrirConfirmacion(u.email, 'data')}>
                            <span class="adm-btn-ico" aria-hidden="true">{@html ICONO.eraseData}</span>
                          </button>
                          <button type="button" class="btn-mac btn-danger adm-btn adm-btn-icono"
                            disabled={ocupada || cargando}
                            title={t('adm.action.deleteAccount')}
                            onclick={() => abrirConfirmacion(u.email, 'account')}>
                            <span class="adm-btn-ico" aria-hidden="true">{@html ICONO.trash}</span>
                          </button>
                        </div>
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      {/if}
    </div>
  {/if}
</div>

<ModalBase
  abierto={!!confirmacion}
  titulo={confirmacion?.modo === 'account' ? t('adm.confirm.title.account') : t('adm.confirm.title.data')}
  onCerrar={cerrarConfirmacion}
  ancho="460px"
>
  {#if confirmacion}
    <div class="adm-confirm">
      <p class="adm-confirm-txt">
        {t(confirmacion.modo === 'account' ? 'adm.confirm.text.account' : 'adm.confirm.text.data', { email: confirmacion.email })}
      </p>
      <label class="adm-confirm-label" for="adm-confirm-email">{t('adm.confirm.typeEmail')}</label>
      <input
        id="adm-confirm-email"
        class="adm-confirm-input"
        type="email"
        autocomplete="off"
        spellcheck="false"
        placeholder={confirmacion.email}
        bind:value={textoEscrito}
        onkeydown={(e) => { if (e.key === 'Enter' && coincidencia) void confirmarBorrado(); }}
      />
      <div class="adm-confirm-acciones">
        <button type="button" class="btn-mac" onclick={cerrarConfirmacion} disabled={procesando}>
          {t('adm.confirm.cancel')}
        </button>
        <button
          type="button"
          class="btn-mac {confirmacion.modo === 'account' ? 'btn-danger' : 'btn-warning'}"
          disabled={!coincidencia || procesando}
          onclick={() => void confirmarBorrado()}
        >
          {t(confirmacion.modo === 'account' ? 'adm.confirm.confirmAccount' : 'adm.confirm.confirmData')}
        </button>
      </div>
    </div>
  {/if}
</ModalBase>

