<script lang="ts">
  import { bridge } from "../lib/bridge";
  import { getPerfilLocal, onCloudPerfilChange, type CloudPerfil } from "../lib/cloudAuth";
  import { ADMIN_AVATARES, getAdminAvatar, onAdminAvatarChange, saveAdminAvatar } from "../lib/adminAvatars";
  import { portalToBody } from "../lib/portalToBody";
  import { registerBackHandler } from "../lib/androidBack";
  import { t } from "../lib/i18n.svelte";

  let { abierto, onCerrar }: { abierto: boolean; onCerrar: () => void } = $props();
  let perfil = $state<CloudPerfil | null>(getPerfilLocal());
  let avatarId = $state<string | null>(null);
  const avatarActual = $derived(ADMIN_AVATARES.find((item) => item.id === avatarId) ?? null);
  const nombre = $derived(perfil?.nombre || perfil?.email || t("sb.admin"));
  const esAdmin = $derived(perfil?.rol === "admin");

  $effect(() => {
    if (!abierto) return;
    const actualizar = () => {
      perfil = getPerfilLocal();
      avatarId = getAdminAvatar(perfil?.email);
    };
    actualizar();
    const offPerfil = onCloudPerfilChange(actualizar);
    const offAvatar = onAdminAvatarChange(actualizar);
    return () => { offPerfil(); offAvatar(); };
  });

  $effect(() => {
    if (!abierto) return;
    return registerBackHandler(() => { onCerrar(); return true; });
  });

  function elegirAvatar(id: string) {
    if (perfil?.email && saveAdminAvatar(perfil.email, id)) avatarId = id;
  }

  function abrirCuentas() {
    onCerrar();
    bridge.emit("open-ajustes", { section: "admin-accounts" });
  }
</script>

{#if abierto}
  <div
    class="admin-profile-overlay"
    use:portalToBody
    onpointerdown={(event) => { if (event.target === event.currentTarget) onCerrar(); }}
    role="presentation"
  >
    <div class="admin-profile-sheet" role="dialog" aria-modal="true" aria-label={t("sb.adminMenu")} tabindex="-1">
      <div class="admin-profile-heading">
        <div class="admin-profile-identity">
          <span class="admin-profile-name">{nombre}</span>
          {#if perfil?.email}<span class="admin-profile-email">{perfil.email}</span>{/if}
        </div>
        <button type="button" class="admin-profile-close" aria-label={t("comun.cerrar")} onclick={onCerrar}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18" /></svg>
        </button>
      </div>

      {#if esAdmin}
        <div class="admin-profile-picker">
          <h2>{t("sb.avatar.choose")}</h2>
          <div class="admin-profile-avatars">
            {#each ADMIN_AVATARES as avatar (avatar.id)}
              <button
                type="button"
                class="admin-profile-avatar-option"
                class:admin-profile-avatar-selected={avatarId === avatar.id}
                aria-label={t(avatar.label)}
                aria-pressed={avatarId === avatar.id}
                onclick={() => elegirAvatar(avatar.id)}
              >
                <span class="admin-profile-avatar-art">{@html avatar.svg}</span>
                <span>{t(avatar.label)}</span>
              </button>
            {/each}
          </div>
        </div>
        <button type="button" class="admin-profile-accounts" onclick={abrirCuentas}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M16 21v-1.6a4 4 0 0 0-4-4H7a4 4 0 0 0-4 4V21"/><circle cx="9.5" cy="7.5" r="3.5"/><path d="M17 11.5a3.5 3.5 0 1 0 0-7M17 15.4a4 4 0 0 1 4 4V21"/></svg>
          <span>{t("cfg.sec.adminAccounts")}</span>
          <svg class="admin-profile-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg>
        </button>
      {/if}
    </div>
  </div>
{/if}

<style>
  .admin-profile-overlay {
    position: fixed;
    z-index: 12000;
    inset: 0;
    display: flex;
    align-items: flex-end;
    justify-content: center;
    padding: 16px 12px max(12px, env(safe-area-inset-bottom, 0px));
    background: var(--modal-overlay);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
  }
  .admin-profile-sheet {
    width: min(100%, 520px);
    max-height: min(80dvh, 620px);
    overflow-y: auto;
    padding: 18px 16px max(16px, env(safe-area-inset-bottom, 0px));
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    color: var(--text-primary);
    box-shadow: var(--shadow-lg);
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
    animation: admin-sheet-in 220ms cubic-bezier(0.2, 0.8, 0.2, 1);
  }
  .admin-profile-heading {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    padding-bottom: 14px;
    border-bottom: 1px solid var(--border);
  }
  .admin-profile-identity { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .admin-profile-name { overflow: hidden; font-size: 1rem; font-weight: 650; text-overflow: ellipsis; white-space: nowrap; }
  .admin-profile-email { overflow: hidden; color: var(--text-secondary); font-size: 0.78rem; text-overflow: ellipsis; white-space: nowrap; }
  .admin-profile-close {
    display: grid;
    flex: 0 0 48px;
    width: 48px;
    height: 48px;
    place-items: center;
    margin: -8px -8px 0 0;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    cursor: pointer;
  }
  .admin-profile-close:hover { background: var(--bg-hover); color: var(--text-primary); }
  .admin-profile-close svg { width: 22px; height: 22px; }
  .admin-profile-picker { padding: 16px 0; }
  .admin-profile-picker h2 { margin: 0 0 12px; font-size: 0.92rem; font-weight: 600; }
  .admin-profile-avatars { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
  .admin-profile-avatar-option {
    display: flex;
    align-items: center;
    min-width: 0;
    min-height: 60px;
    gap: 10px;
    padding: 6px 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-secondary);
    color: var(--text-primary);
    font: inherit;
    font-size: 0.8rem;
    text-align: left;
    cursor: pointer;
  }
  .admin-profile-avatar-option:hover,
  .admin-profile-avatar-selected { border-color: var(--primary-color); background: var(--bg-hover); }
  .admin-profile-avatar-art {
    display: grid;
    flex: 0 0 44px;
    width: 44px;
    height: 44px;
    place-items: center;
    border-radius: 50%;
    background: var(--primary-light);
    color: var(--primary-color);
  }
  .admin-profile-avatar-art :global(svg) { width: 30px; height: 30px; }
  .admin-profile-avatar-option:nth-child(2) .admin-profile-avatar-art { background: color-mix(in srgb, var(--info) 16%, transparent); color: var(--info); }
  .admin-profile-avatar-option:nth-child(3) .admin-profile-avatar-art { background: color-mix(in srgb, var(--warning) 16%, transparent); color: var(--warning); }
  .admin-profile-avatar-option:nth-child(4) .admin-profile-avatar-art { background: color-mix(in srgb, var(--success) 16%, transparent); color: var(--success); }
  .admin-profile-accounts {
    display: flex;
    align-items: center;
    width: 100%;
    min-height: 52px;
    gap: 12px;
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-secondary);
    color: var(--text-primary);
    font: inherit;
    font-size: 0.86rem;
    text-align: left;
    cursor: pointer;
  }
  .admin-profile-accounts:hover { border-color: var(--primary-color); background: var(--bg-hover); }
  .admin-profile-accounts > svg:first-child { width: 22px; height: 22px; color: var(--primary-color); }
  .admin-profile-accounts span { flex: 1; }
  .admin-profile-accounts .admin-profile-chevron { width: 18px; height: 18px; color: var(--text-muted); }
  @keyframes admin-sheet-in { from { opacity: 0; transform: translateY(18px); } to { opacity: 1; transform: translateY(0); } }
  @media (prefers-reduced-motion: reduce) {
    .admin-profile-sheet { animation-duration: 1ms; }
  }
</style>
