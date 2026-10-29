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

<div class="adm-page">
  {#if !autorizado}
    <div class="category-card adm-card" style="border-left: 3px solid {ACCENT};">
      <div class="adm-notauth">
        <span class="adm-notauth-ico" aria-hidden="true">{@html ICONO.usuarios}</span>
        <div>
          <h3 class="adm-notauth-titulo">{t('adm.notAuthorized.title')}</h3>
          <p class="adm-notauth-txt">{t('adm.notAuthorized.desc')}</p>
        </div>
      </div>
    </div>
  {:else}
    <div class="category-card adm-card" style="border-left: 3px solid {ACCENT};">
      <div class="adm-head">
        <div class="adm-head-txt">
          <h3>{t('adm.title')}</h3>
          <p class="adm-desc">{t('adm.subtitle')}</p>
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
      {:else if isPhone}
        <div class="adm-cards">
          {#each usuarios as u (u.email)}
            {@const ocupada = !!ocupado[u.email]}
            {@const esAdmin = u.rol === 'admin'}
            <div class="adm-card-fila">
              <div class="adm-card-l1">
                <span class="adm-nombre">{u.nombre || u.email}</span>
                <span class="adm-chip" class:adm-chip-admin={esAdmin}>{esAdmin ? t('adm.role.admin') : t('adm.role.user')}</span>
                {#if u.suspendido}<span class="adm-chip adm-chip-susp">{t('adm.status.suspended')}</span>{/if}
              </div>
              <div class="adm-card-l2">
                <span class="adm-mail">{u.email}</span>
                <span class="adm-fecha">{fechaCreado(u.creado)}</span>
              </div>
              <div class="adm-acciones">
                {#if esAdmin}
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
                    <span class="adm-nombre">{u.nombre || '—'}</span>
                    <span class="adm-mail">{u.email}</span>
                  </td>
                  <td>
                    <span class="adm-chip" class:adm-chip-admin={esAdmin}>{esAdmin ? t('adm.role.admin') : t('adm.role.user')}</span>
                  </td>
                  <td class="adm-fecha">{fechaCreado(u.creado)}</td>
                  <td>
                    <span class="adm-estado-txt" class:adm-estado-susp={u.suspendido}>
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

<style>
  .adm-page {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 0.25rem 0;
  }

  .adm-card {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .adm-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.75rem;
    flex-wrap: wrap;
  }

  .adm-head-txt h3 {
    margin: 0;
    font-size: 0.95rem;
    font-weight: 600;
    color: var(--text-primary);
  }

  .adm-desc {
    margin: 0.15rem 0 0;
    font-size: 0.75rem;
    color: var(--text-secondary);
  }

  .adm-estado {
    padding: 1.25rem 0.5rem;
    text-align: center;
    font-size: 0.8rem;
    color: var(--text-muted);
  }

  .adm-error {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.5rem;
    padding: 0.75rem 0.9rem;
    border: 1px solid color-mix(in srgb, var(--danger) 40%, transparent);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--danger) 8%, transparent);
    color: var(--text-primary);
    font-size: 0.8rem;
  }

  .adm-error-det {
    color: var(--danger);
    font-size: 0.72rem;
    word-break: break-word;
  }

  /* ── Tabla (escritorio) ── */
  .adm-tabla-wrap {
    overflow-x: auto;
  }

  .adm-tabla {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.8rem;
  }

  .adm-tabla th {
    text-align: left;
    padding: 0.45rem 0.6rem;
    color: var(--text-secondary);
    font-weight: 600;
    font-size: 0.7rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    border-bottom: 1px solid var(--border);
  }

  .adm-tabla td {
    padding: 0.5rem 0.6rem;
    border-bottom: 1px solid var(--border-light);
    color: var(--text-primary);
    vertical-align: middle;
  }

  .adm-tabla tr:last-child td {
    border-bottom: none;
  }

  .adm-tabla tbody tr:hover {
    background: var(--bg-hover);
  }

  .adm-fila-susp td {
    opacity: 0.75;
  }

  .adm-td-cuenta {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    min-width: 0;
  }

  .adm-col-acciones {
    width: 1%;
    white-space: nowrap;
  }

  .adm-nombre {
    font-weight: 600;
    color: var(--text-primary);
  }

  .adm-mail {
    color: var(--text-secondary);
    font-size: 0.72rem;
    word-break: break-all;
  }

  .adm-fecha {
    color: var(--text-secondary);
    white-space: nowrap;
  }

  .adm-chip {
    display: inline-flex;
    align-items: center;
    padding: 0.1rem 0.5rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-size: 0.66rem;
    font-weight: 600;
    white-space: nowrap;
  }

  .adm-chip-admin {
    color: var(--primary-color);
    border-color: color-mix(in srgb, var(--primary-color) 40%, transparent);
  }

  .adm-chip-susp {
    color: var(--warning);
    border-color: color-mix(in srgb, var(--warning) 40%, transparent);
  }

  .adm-estado-txt {
    color: var(--success);
    font-size: 0.75rem;
    white-space: nowrap;
  }

  .adm-estado-susp {
    color: var(--warning);
  }

  .adm-protected {
    color: var(--text-muted);
    font-size: 0.7rem;
    font-style: italic;
  }

  .adm-acciones {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    flex-wrap: wrap;
  }

  .adm-btn {
    padding: 0 0.7rem;
  }

  .adm-btn-icono {
    padding: 0 0.6rem;
  }

  .adm-btn-ico {
    display: inline-flex;
    align-items: center;
  }

  .adm-btn-ico.girando {
    animation: adm-girar 1s linear infinite;
  }

  @keyframes adm-girar {
    to { transform: rotate(360deg); }
  }

  /* ── Tarjetas (teléfono) ── */
  .adm-cards {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
  }

  .adm-card-fila {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    padding: 0.7rem 0.8rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--card-bg);
  }

  .adm-card-l1 {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    flex-wrap: wrap;
  }

  .adm-card-l2 {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
  }

  .adm-card-l1 .adm-nombre {
    font-size: 0.85rem;
  }

  /* ── Modal de confirmación ── */
  .adm-confirm {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .adm-confirm-txt {
    margin: 0;
    font-size: 0.82rem;
    color: var(--text-primary);
    line-height: 1.45;
  }

  .adm-confirm-label {
    font-size: 0.75rem;
    color: var(--text-secondary);
  }

  .adm-confirm-input {
    width: 100%;
    box-sizing: border-box;
    padding: 0.55rem 0.75rem;
    border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    background: var(--input-bg);
    color: var(--text-primary);
    font-size: 0.85rem;
    outline: none;
  }

  .adm-confirm-input:focus {
    border-color: var(--input-focus-border);
  }

  .adm-confirm-acciones {
    display: flex;
    justify-content: flex-end;
    gap: 0.5rem;
    margin-top: 0.25rem;
  }

  /* ── Sin autorización (deep-link a la sección sin rol admin) ── */
  .adm-notauth {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
  }

  .adm-notauth-ico {
    display: inline-flex;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    align-items: center;
    justify-content: center;
    background: color-mix(in srgb, var(--success) 12%, transparent);
    color: var(--success);
    flex-shrink: 0;
  }

  .adm-notauth-titulo {
    margin: 0 0 0.2rem;
    font-size: 0.9rem;
    color: var(--text-primary);
  }

  .adm-notauth-txt {
    margin: 0;
    font-size: 0.78rem;
    color: var(--text-secondary);
    line-height: 1.45;
  }
</style>
