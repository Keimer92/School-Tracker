<script lang="ts">
  /**
   * AdminAccounts — in-app panel to manage the cloud accounts stored in the
   * Cloudflare D1 (list, suspend/restore, purge data, delete account).
   *
   * Replaces the token-copying ritual of the kit's `scripts/admin.mjs`
   * (`Core Station/Cloudflare D1`):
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
  import { getLocale, t } from '../../lib/i18n.svelte';
  import {
    DEFAULT_WORKER_URL,
    deleteAccount,
    deleteUserData,
    fetchAdminUsers,
    fetchAdminUserActivity,
    getPerfilLocal,
    setAdminUserPassword,
    suspendUser,
    type AdminUserActivity,
    type AdminUserInfo,
  } from '../../lib/cloudAuth';
  import { d1SyncService } from '../../lib/d1SyncService';
  import { getUserAvatarSrc, onAvatarChange } from '../../lib/userAvatar';
  import ModalBase from '../modales/ModalBase.svelte';

  const isAndroid = /Android/i.test(navigator.userAgent);
  const isWindows = /Windows/i.test(navigator.userAgent);
  const isPhone = isAndroid || (window.innerWidth <= 768 && !isWindows);

  const SVG = (paths: string, size = 16) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO: Record<string, string> = {
    usuarios: SVG('<circle cx="9" cy="8" r="3.2"/><path d="M3.5 19.5a5.5 5.5 0 0 1 11 0"/><path d="M15.5 5.3a3.2 3.2 0 0 1 0 5.4"/><path d="M17.5 19.5a5.5 5.5 0 0 0-2.2-4.4"/>', 22),
    refresh: SVG('<path d="M20 11.5a8 8 0 1 0-.6 4.5"/><path d="M20.5 5.5v5h-5"/>'),
    suspend: SVG('<path d="M9.5 5.5v13M14.5 5.5v13"/>'),
    restore: SVG('<path d="M8 5.5v13l10-6.5z"/>'),
    details: SVG('<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 8h.01"/>'),
    password: SVG('<path d="M7 10V7.5a5 5 0 0 1 10 0V10"/><rect x="5" y="10" width="14" height="10" rx="2"/><path d="M12 14v2"/>'),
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
  let selectedEmail = $state('');
  let activity = $state<AdminUserActivity | null>(null);
  let loadingActivity = $state(false);
  let activityError = $state('');

  /** Bump on any avatar change so the avatar lookups below re-run. */
  let avatarVersion = $state(0);
  const avatarDe = (email: string): string | null => {
    void avatarVersion;
    return getUserAvatarSrc(email);
  };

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
    return onAvatarChange(() => { avatarVersion++; });
  });

  async function toast(message: string, type: 'success' | 'error') {
    await bridge.emit('show-toast', { message, type });
  }

  async function loadActivity(user: AdminUserInfo) {
    selectedEmail = user.email;
    activity = null;
    activityError = '';
    loadingActivity = true;
    try {
      const result = await fetchAdminUserActivity(user.email, worker || DEFAULT_WORKER_URL);
      if (selectedEmail === user.email) activity = result;
    } catch (e) {
      if (selectedEmail === user.email) {
        activityError = e instanceof Error ? e.message : String(e);
      }
    } finally {
      if (selectedEmail === user.email) loadingActivity = false;
    }
  }

  async function toggleDetails(user: AdminUserInfo) {
    if (selectedEmail === user.email) {
      selectedEmail = '';
      activity = null;
      activityError = '';
      loadingActivity = false;
      return;
    }

    await loadActivity(user);
  }

  /** Suspending/restoring is destructive too: it goes through the same
   *  double-confirmation modal as deleting data/account. */
  function accionSuspend(u: AdminUserInfo, suspender: boolean) {
    abrirConfirmacion(u.email, suspender ? 'suspend' : 'restore');
  }

  // ── Double confirmation (typed email + final step) ──
  type ModoBorrado = 'data' | 'account' | 'suspend' | 'restore';
  let confirmacion = $state<{ email: string; modo: ModoBorrado } | null>(null);
  let textoEscrito = $state('');
  /** 1 = type the email, 2 = final irreversible confirmation. */
  let paso = $state<1 | 2>(1);
  const coincidencia = $derived(
    !!confirmacion && textoEscrito.trim().toLowerCase() === confirmacion.email.toLowerCase(),
  );
  const esSuspension = $derived(
    confirmacion?.modo === 'suspend' || confirmacion?.modo === 'restore',
  );
  let procesando = $state(false);

  let passwordTarget = $state<AdminUserInfo | null>(null);
  let newPassword = $state('');
  let confirmPassword = $state('');
  let isChangingPassword = $state(false);
  let isPasswordValid = $derived(newPassword.length >= 8 && newPassword.length <= 128 && newPassword === confirmPassword);

  function openPasswordDialog(user: AdminUserInfo) {
    passwordTarget = user;
    newPassword = '';
    confirmPassword = '';
  }

  function closePasswordDialog() {
    if (isChangingPassword) return;
    passwordTarget = null;
    newPassword = '';
    confirmPassword = '';
  }

  async function changePassword() {
    if (!passwordTarget || !isPasswordValid || isChangingPassword) return;
    const user = passwordTarget;
    isChangingPassword = true;
    try {
      await setAdminUserPassword(user.email, newPassword, worker || DEFAULT_WORKER_URL);
      await toast(t('adm.password.done', { email: user.email }), 'success');
      isChangingPassword = false;
      closePasswordDialog();
      if (selectedEmail === user.email) {
        await loadActivity(user);
      }
    } catch (e) {
      await toast(t('adm.error', { msg: e instanceof Error ? e.message : String(e) }), 'error');
    } finally {
      isChangingPassword = false;
    }
  }

  function abrirConfirmacion(email: string, modo: ModoBorrado) {
    confirmacion = { email, modo };
    textoEscrito = '';
    paso = 1;
  }

  function cerrarConfirmacion() {
    if (procesando) return;
    confirmacion = null;
    textoEscrito = '';
    paso = 1;
  }

  /** First verification passed (email typed): move to the final step. */
  function avanzarConfirmacion() {
    if (!coincidencia) return;
    paso = 2;
  }

  /** Second verification: only from step 2, and re-checks the typed email. */
  async function confirmarBorrado() {
    if (!confirmacion || !coincidencia || procesando || paso !== 2) return;
    const { email, modo } = confirmacion;
    procesando = true;
    const url = worker || DEFAULT_WORKER_URL;
    try {
      if (modo === 'data') {
        const rows = await deleteUserData(email, url);
        await toast(t('adm.deleteData.done', { rows, email }), 'success');
        const selectedUser = usuarios.find((user) => user.email.toLowerCase() === email.toLowerCase());
        if (selectedEmail && selectedUser?.email === selectedEmail) await loadActivity(selectedUser);
      } else if (modo === 'account') {
        const rows = await deleteAccount(email, url);
        await toast(t('adm.deleteAccount.done', { email, rows }), 'success');
        usuarios = usuarios.filter(u => u.email.toLowerCase() !== email);
        if (selectedEmail.toLowerCase() === email.toLowerCase()) {
          selectedEmail = '';
          activity = null;
        }
      } else {
        const suspender = modo === 'suspend';
        await suspendUser(email, suspender, url);
        const u = usuarios.find(user => user.email.toLowerCase() === email.toLowerCase());
        if (u) {
          u.suspendido = suspender;
          usuarios = [...usuarios];
        }
        await toast(t(suspender ? 'adm.suspend.done' : 'adm.restore.done', { email }), 'success');
      }
      // Close directly: `cerrarConfirmacion` refuses while `procesando` is true.
      confirmacion = null;
      textoEscrito = '';
      paso = 1;
    } catch (e) {
      await toast(t('adm.error', { msg: e instanceof Error ? e.message : String(e) }), 'error');
    } finally {
      procesando = false;
    }
  }

  function formatDateTime(v: string | null | undefined): string {
    if (!v) return '—';
    const normalized = v.includes('T') || /[+-]\d{2}:\d{2}$|Z$/.test(v) ? v : `${v.replace(' ', 'T')}Z`;
    const d = new Date(normalized);
    if (Number.isNaN(d.getTime())) return v;
    return new Intl.DateTimeFormat(getLocale() === 'es' ? 'es-NI' : 'en-US', {
      dateStyle: 'medium',
      timeStyle: 'short',
    }).format(d);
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
                  <span class="adm-avatar" class:adm-avatar-admin={esAdmin}>
                    {#if avatarDe(u.email)}
                      <img src={avatarDe(u.email)} alt="" />
                    {:else if u.foto}
                      <img src={u.foto} alt="" referrerpolicy="no-referrer" />
                    {:else}
                      {iniciales(u)}
                    {/if}
                  </span>
                  <span class="adm-nombre">{u.nombre || u.email}</span>
                  {#if u.suspendido}
                    <span class="adm-pill adm-pill-susp">{t('adm.status.suspended')}</span>
                  {:else}
                    <span class="adm-pill adm-pill-ok">{t('adm.status.active')}</span>
                  {/if}
                </div>
                <div class="adm-card-l2">
                  <span class="adm-mail">{u.email}</span>
                  <span class="adm-fecha">{t('adm.col.created')}: {formatDateTime(u.creado)}</span>
                  <span class="adm-fecha">{t('adm.col.lastLogin')}: {formatDateTime(u.lastLoginAt)}</span>
                </div>
                <div class="adm-acciones">
                  <button type="button" class="btn-mac adm-btn"
                    aria-expanded={selectedEmail === u.email}
                    onclick={() => void toggleDetails(u)}>
                    <span class="adm-btn-ico" aria-hidden="true">{@html ICONO.details}</span>
                    <span>{selectedEmail === u.email ? t('adm.detail.hide') : t('adm.detail.show')}</span>
                  </button>
                  {#if esAdmin}
                    <span class="adm-pill adm-pill-admin">{t('adm.role.admin')}</span>
                    <span class="adm-protected">{t('adm.protected')}</span>
                  {:else}
                    <button type="button" class="btn-mac adm-btn"
                      disabled={ocupada || cargando}
                      onclick={() => openPasswordDialog(u)}>
                      <span class="adm-btn-ico" aria-hidden="true">{@html ICONO.password}</span>
                      <span>{t('adm.action.setPassword')}</span>
                    </button>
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
                  <th>{t('adm.col.lastLogin')}</th>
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
                      <div class="adm-cuenta-fila">
                        <span class="adm-avatar" class:adm-avatar-admin={esAdmin}>
                          {#if avatarDe(u.email)}
                            <img src={avatarDe(u.email)} alt="" />
                          {:else if u.foto}
                            <img src={u.foto} alt="" referrerpolicy="no-referrer" />
                          {:else}
                            {iniciales(u)}
                          {/if}
                        </span>
                        <span class="adm-cuenta-txt">
                          <span class="adm-nombre">{u.nombre || '—'}</span>
                          <span class="adm-mail">{u.email}</span>
                        </span>
                      </div>
                    </td>
                    <td>
                      <span class="adm-pill" class:adm-pill-admin={esAdmin}>
                        {esAdmin ? t('adm.role.admin') : t('adm.role.user')}
                      </span>
                    </td>
                    <td class="adm-fecha">{formatDateTime(u.creado)}</td>
                    <td class="adm-fecha">{formatDateTime(u.lastLoginAt)}</td>
                    <td>
                      <span class="adm-pill-celda" class:adm-pill-susp={u.suspendido}>
                        {u.suspendido ? t('adm.status.suspended') : t('adm.status.active')}
                      </span>
                    </td>
                    <td class="adm-col-acciones">
                      <div class="adm-acciones">
                        <button type="button" class="btn-mac adm-btn adm-btn-icono"
                          aria-label={selectedEmail === u.email ? t('adm.detail.hide') : t('adm.detail.show')}
                          aria-expanded={selectedEmail === u.email}
                          title={selectedEmail === u.email ? t('adm.detail.hide') : t('adm.detail.show')}
                          onclick={() => void toggleDetails(u)}>
                          <span class="adm-btn-ico" aria-hidden="true">{@html ICONO.details}</span>
                        </button>
                      {#if esAdmin}
                        <span class="adm-protected">{t('adm.protected')}</span>
                      {:else}
                          <button type="button" class="btn-mac adm-btn adm-btn-icono"
                            aria-label={t('adm.action.setPassword')}
                            title={t('adm.action.setPassword')}
                            disabled={ocupada || cargando}
                            onclick={() => openPasswordDialog(u)}>
                            <span class="adm-btn-ico" aria-hidden="true">{@html ICONO.password}</span>
                          </button>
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
                            aria-label={t('adm.action.deleteAccount')}
                            disabled={ocupada || cargando}
                            title={t('adm.action.deleteAccount')}
                            onclick={() => abrirConfirmacion(u.email, 'account')}>
                            <span class="adm-btn-ico" aria-hidden="true">{@html ICONO.trash}</span>
                          </button>
                      {/if}
                      </div>
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
        {#if selectedEmail}
          {@const selectedUser = usuarios.find((user) => user.email === selectedEmail)}
          {#if selectedUser}
            <section class="adm-detail" aria-live="polite">
              <header class="adm-detail-head">
                <div>
                  <h4>{t('adm.detail.title')}</h4>
                  <p>{selectedUser.nombre || selectedUser.email} · {selectedUser.email}</p>
                </div>
                <button type="button" class="btn-mac adm-btn" onclick={() => void toggleDetails(selectedUser)}>
                  {t('adm.detail.hide')}
                </button>
              </header>
              {#if loadingActivity}
                <div class="adm-estado">{t('adm.detail.loading')}</div>
              {:else if activityError}
                <div class="adm-error" role="alert">
                  <span>{t('adm.detail.error')}</span>
                  <span class="adm-error-det">{activityError}</span>
                  <button type="button" class="btn-mac adm-btn" onclick={() => void loadActivity(selectedUser)}>{t('adm.retry')}</button>
                </div>
              {:else if activity}
                <div class="adm-detail-meta">
                  <div><span>{t('adm.col.created')}</span><strong>{formatDateTime(selectedUser.creado)}</strong></div>
                  <div><span>{t('adm.col.lastLogin')}</span><strong>{formatDateTime(selectedUser.lastLoginAt)}</strong></div>
                  <div><span>{t('adm.detail.passwordChanged')}</span><strong>{formatDateTime(activity.passwordChangedAt)}</strong></div>
                  <div><span>{t('adm.detail.lastCloudActivity')}</span><strong>{formatDateTime(activity.lastActivityAt)}</strong></div>
                </div>
                <div class="adm-detail-counts">
                  <div><strong>{activity.totalRows.toLocaleString(getLocale() === 'es' ? 'es-NI' : 'en-US')}</strong><span>{t('adm.detail.records')}</span></div>
                  <div><strong>{activity.deletedRows.toLocaleString(getLocale() === 'es' ? 'es-NI' : 'en-US')}</strong><span>{t('adm.detail.deletions')}</span></div>
                </div>
                <div class="adm-detail-changes">
                  <h5>{t('adm.detail.latestChanges')}</h5>
                  {#if activity.tables.length > 0}
                    <div class="adm-detail-table-wrap">
                      <table class="adm-detail-table">
                        <thead><tr><th>{t('adm.detail.table')}</th><th>{t('adm.detail.records')}</th><th>{t('adm.detail.lastModified')}</th></tr></thead>
                        <tbody>
                          {#each activity.tables as table (table.name)}
                            <tr><td>{table.name}</td><td>{table.rows.toLocaleString(getLocale() === 'es' ? 'es-NI' : 'en-US')}</td><td>{formatDateTime(table.lastModifiedAt)}</td></tr>
                          {/each}
                        </tbody>
                      </table>
                    </div>
                  {:else}
                    <p class="adm-estado">{t('adm.detail.noChanges')}</p>
                  {/if}
                </div>
                <p class="adm-detail-privacy">{t('adm.detail.privacy')}</p>
              {/if}
            </section>
          {/if}
        {/if}
      {/if}
    </div>
  {/if}
</div>

<ModalBase
  abierto={!!confirmacion}
  titulo={confirmacion?.modo === 'account'
    ? t('adm.confirm.title.account')
    : confirmacion?.modo === 'data'
      ? t('adm.confirm.title.data')
      : confirmacion?.modo === 'suspend'
        ? t('adm.confirm.title.suspend')
        : t('adm.confirm.title.restore')}
  onCerrar={cerrarConfirmacion}
  ancho="460px"
>
  {#if confirmacion}
    <div class="adm-confirm">
      {#if paso === 1}
        <p class="adm-confirm-txt">
          {confirmacion.modo === 'account'
            ? t('adm.confirm.text.account', { email: confirmacion.email })
            : confirmacion.modo === 'data'
              ? t('adm.confirm.text.data', { email: confirmacion.email })
              : confirmacion.modo === 'suspend'
                ? t('adm.confirm.text.suspend', { email: confirmacion.email })
                : t('adm.confirm.text.restore', { email: confirmacion.email })}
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
          onkeydown={(e) => { if (e.key === 'Enter' && coincidencia) avanzarConfirmacion(); }}
        />
        <div class="adm-confirm-acciones">
          <button type="button" class="btn-mac" onclick={cerrarConfirmacion} disabled={procesando}>
            {t('adm.confirm.cancel')}
          </button>
          <button
            type="button"
            class="btn-mac btn-warning"
            disabled={!coincidencia || procesando}
            onclick={avanzarConfirmacion}
          >
            {t('adm.confirm.continue')}
          </button>
        </div>
      {:else}
        <p class="adm-confirm-step">{t('adm.confirm.step', { n: '2' })}</p>
        <p class="adm-confirm-txt adm-confirm-final">
          {t('adm.confirm.step2', { email: confirmacion.email })}
        </p>
        <div class="adm-confirm-acciones">
          <button type="button" class="btn-mac" onclick={() => (paso = 1)} disabled={procesando}>
            {t('adm.confirm.back')}
          </button>
          <button
            type="button"
            class="btn-mac {confirmacion.modo === 'account' ? 'btn-danger' : 'btn-warning'}"
            disabled={procesando}
            onclick={() => void confirmarBorrado()}
          >
            {procesando
              ? t('adm.confirm.working')
              : confirmacion.modo === 'account'
                ? t('adm.confirm.confirmAccount')
                : confirmacion.modo === 'data'
                  ? t('adm.confirm.confirmData')
                  : confirmacion.modo === 'suspend'
                    ? t('adm.confirm.confirmSuspend')
                    : t('adm.confirm.confirmRestore')}
          </button>
        </div>
      {/if}
    </div>
  {/if}
</ModalBase>

<ModalBase
  abierto={!!passwordTarget}
  titulo={t('adm.password.title')}
  onCerrar={closePasswordDialog}
  ancho="460px"
>
  {#if passwordTarget}
    <form class="adm-confirm" onsubmit={(e) => { e.preventDefault(); void changePassword(); }}>
      <p class="adm-confirm-txt">{t('adm.password.description', { email: passwordTarget.email })}</p>
      <label class="adm-confirm-label" for="adm-new-password">{t('adm.password.new')}</label>
      <input id="adm-new-password" class="adm-confirm-input" type="password" autocomplete="new-password"
        minlength="8" maxlength="128" bind:value={newPassword} required />
      <p class="adm-password-hint">{t('adm.password.requirement')}</p>
      <label class="adm-confirm-label" for="adm-confirm-password">{t('adm.password.confirm')}</label>
      <input id="adm-confirm-password" class="adm-confirm-input" type="password" autocomplete="new-password"
        minlength="8" maxlength="128" bind:value={confirmPassword} required />
      {#if confirmPassword && newPassword !== confirmPassword}
        <p class="adm-password-error" role="alert">{t('adm.password.mismatch')}</p>
      {/if}
      <div class="adm-confirm-acciones">
        <button type="button" class="btn-mac" onclick={closePasswordDialog} disabled={isChangingPassword}>
          {t('adm.confirm.cancel')}
        </button>
        <button type="submit" class="btn-mac btn-primary" disabled={!isPasswordValid || isChangingPassword}>
          {isChangingPassword ? t('adm.password.saving') : t('adm.password.submit')}
        </button>
      </div>
    </form>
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
    gap: 0.85rem;
  }

  /* ── Header ── */
  .adm-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.75rem;
    flex-wrap: wrap;
  }

  .adm-head-txt {
    display: flex;
    align-items: flex-start;
    gap: 0.7rem;
    min-width: 0;
  }

  .adm-head-ico {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 38px;
    height: 38px;
    flex-shrink: 0;
    border-radius: var(--radius);
    border: 1px solid color-mix(in srgb, var(--success) 35%, transparent);
    background: color-mix(in srgb, var(--success) 12%, transparent);
    color: var(--success);
  }

  .adm-head-txt h3 {
    margin: 0;
    font-size: 0.95rem;
    font-weight: 600;
    color: var(--text-primary);
    letter-spacing: -0.01em;
  }

  .adm-desc {
    margin: 0.15rem 0 0;
    font-size: 0.75rem;
    color: var(--text-secondary);
    line-height: 1.45;
  }

  /* ── Stats strip ── */
  .adm-stats {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(110px, 1fr));
    gap: 0.6rem;
  }

  .adm-stat {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    padding: 0.65rem 0.8rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
    background: var(--bg-tertiary);
    min-width: 0;
  }

  .adm-stat-valor {
    font-size: 1.15rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
    line-height: 1.15;
  }

  .adm-stat-label {
    font-size: 0.62rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--text-muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .adm-stat-ok .adm-stat-valor { color: var(--success); }
  .adm-stat-warn .adm-stat-valor { color: var(--warning); }
  .adm-stat-accent .adm-stat-valor { color: var(--primary-color); }

  /* ── Estados de carga / error ── */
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
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
    background: var(--card-bg);
  }

  .adm-tabla {
    width: 100%;
    min-width: 800px;
    border-collapse: collapse;
    font-size: 0.8rem;
    table-layout: auto;
  }

  .adm-tabla th {
    text-align: left;
    padding: 0.55rem 0.75rem;
    color: var(--text-muted);
    font-weight: 600;
    font-size: 0.64rem;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    border-bottom: 1px solid var(--border);
    background: color-mix(in srgb, var(--bg-tertiary) 55%, transparent);
    white-space: nowrap;
  }

  /* Every column but the account one shrinks to its content, so the account
     column takes the remaining width instead of spreading all five evenly. */
  .adm-tabla th:not(:first-child),
  .adm-tabla td:not(:first-child) {
    width: 1px;
    white-space: nowrap;
  }

  .adm-tabla td {
    padding: 0.55rem 0.75rem;
    border-bottom: 1px solid var(--border-light);
    color: var(--text-primary);
    vertical-align: middle;
  }

  .adm-tabla tr:last-child td {
    border-bottom: none;
  }

  .adm-tabla tbody tr {
    transition: background 0.14s ease;
  }

  .adm-tabla tbody tr:hover {
    background: var(--bg-hover);
  }

  .adm-fila-susp td {
    opacity: 0.72;
  }

  /* A <td> must stay a table cell: `display: flex` on it breaks the row and
     stretches every row to the height of the tallest cell. */
  .adm-cuenta-fila {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
  }

  .adm-cuenta-txt {
    display: flex;
    flex-direction: column;
    gap: 0.05rem;
    min-width: 0;
  }

  .adm-col-acciones {
    text-align: right;
  }

  .adm-tabla .adm-acciones {
    flex-wrap: nowrap;
  }

  .adm-nombre {
    font-weight: 600;
    color: var(--text-primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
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

  /* ── Avatar ── */
  .adm-avatar {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 32px;
    height: 32px;
    flex-shrink: 0;
    border-radius: 50%;
    background: color-mix(in srgb, var(--text-muted) 16%, transparent);
    color: var(--text-secondary);
    font-size: 0.66rem;
    font-weight: 700;
    letter-spacing: 0.02em;
    user-select: none;
  }

  .adm-avatar img {
    width: 100%;
    height: 100%;
    border-radius: 50%;
    object-fit: cover;
  }

  .adm-avatar-admin {
    background: color-mix(in srgb, var(--primary-color) 16%, transparent);
    color: var(--primary-color);
  }

  /* ── Pills ── */
  .adm-pill {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.12rem 0.5rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-size: 0.64rem;
    font-weight: 600;
    white-space: nowrap;
  }

  .adm-pill::before {
    content: '';
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: currentColor;
  }

  .adm-pill-admin {
    color: var(--primary-color);
    border-color: color-mix(in srgb, var(--primary-color) 40%, transparent);
    background: color-mix(in srgb, var(--primary-color) 8%, transparent);
  }

  .adm-pill-ok {
    color: var(--success);
    border-color: color-mix(in srgb, var(--success) 40%, transparent);
    background: color-mix(in srgb, var(--success) 8%, transparent);
  }

  .adm-pill-susp {
    color: var(--warning);
    border-color: color-mix(in srgb, var(--warning) 40%, transparent);
    background: color-mix(in srgb, var(--warning) 8%, transparent);
  }

  .adm-pill-celda {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    color: var(--success);
    font-size: 0.72rem;
    font-weight: 600;
    white-space: nowrap;
  }

  .adm-pill-celda::before {
    content: '';
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: currentColor;
  }

  .adm-pill-celda.adm-pill-susp {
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
    justify-content: flex-end;
  }

  .adm-detail {
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
    margin-top: 0.35rem;
    padding-top: 1rem;
    border-top: 1px solid var(--border);
  }

  .adm-detail-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.75rem;
  }

  .adm-detail-head h4,
  .adm-detail-changes h5 {
    margin: 0;
    color: var(--text-primary);
    font-size: 0.85rem;
    font-weight: 650;
  }

  .adm-detail-head p {
    margin: 0.2rem 0 0;
    color: var(--text-secondary);
    font-size: 0.75rem;
    overflow-wrap: anywhere;
  }

  .adm-detail-meta {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 0.65rem 1rem;
  }

  .adm-detail-meta > div,
  .adm-detail-counts > div {
    display: flex;
    flex-direction: column;
    gap: 0.22rem;
    min-width: 0;
  }

  .adm-detail-meta span,
  .adm-detail-counts span {
    color: var(--text-muted);
    font-size: 0.68rem;
  }

  .adm-detail-meta strong {
    color: var(--text-primary);
    font-size: 0.75rem;
    font-weight: 550;
    overflow-wrap: anywhere;
  }

  .adm-detail-counts {
    display: flex;
    gap: 2rem;
    padding: 0.7rem 0;
    border-block: 1px solid var(--border-light);
  }

  .adm-detail-counts strong {
    color: var(--text-primary);
    font-size: 1rem;
    font-variant-numeric: tabular-nums;
  }

  .adm-detail-changes {
    display: flex;
    flex-direction: column;
    gap: 0.55rem;
  }

  .adm-detail-table-wrap {
    overflow-x: auto;
  }

  .adm-detail-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.75rem;
  }

  .adm-detail-table th,
  .adm-detail-table td {
    padding: 0.45rem 0.55rem;
    border-bottom: 1px solid var(--border-light);
    text-align: left;
  }

  .adm-detail-table th {
    color: var(--text-muted);
    font-size: 0.64rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.035em;
  }

  .adm-detail-table td {
    color: var(--text-primary);
  }

  .adm-detail-table td:nth-child(2) {
    font-variant-numeric: tabular-nums;
  }

  .adm-detail-privacy,
  .adm-password-hint,
  .adm-password-error {
    margin: 0;
    font-size: 0.72rem;
    line-height: 1.4;
  }

  .adm-detail-privacy,
  .adm-password-hint {
    color: var(--text-muted);
  }

  .adm-password-error {
    color: var(--danger);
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
    gap: 0.55rem;
  }

  .adm-card-fila {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    padding: 0.75rem 0.8rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
    background: var(--card-bg);
    transition: border-color 0.14s ease;
  }

  .adm-card-fila:hover {
    border-color: var(--card-hover-border);
  }

  .adm-card-susp {
    opacity: 0.8;
  }

  .adm-card-l1 {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
  }

  .adm-card-l2 {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.2rem;
  }

  .adm-card-l1 .adm-nombre {
    font-size: 0.85rem;
    flex: 1;
    min-width: 0;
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

  .adm-confirm-step {
    margin: 0;
    font-size: 0.7rem;
    font-weight: 600;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .adm-confirm-final {
    color: var(--danger);
    font-weight: 600;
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
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 0.5rem;
    margin-top: 0.25rem;
  }

  .adm-confirm-acciones > button {
    flex: 0 1 auto;
    min-width: 0;
  }

  @media (max-width: 420px) {
    .adm-confirm-acciones > button {
      flex: 1 1 120px;
    }
  }

  @media (max-width: 600px) {
    .adm-detail-meta {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }

    .adm-detail-head {
      align-items: center;
    }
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
    border-radius: var(--radius);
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
