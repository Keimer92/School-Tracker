<script lang="ts">
  /**
   * AvatarPickerModal — modal amplio que envuelve `AvatarPicker`.
   *
   * El picker dentro de un formulario o de un menú desplegable queda estrecho
   * (la grilla de 58 avatares no cabe). Aquí ocupa una caja de hasta 660×720
   * con la grilla expandida, y el punto de entrada es una fila compacta
   * (miniatura + botón "Cambiar avatar").
   *
   * Se monta con `portalToBody` (GOTCHA 2: `position: fixed` dentro de un
   * ancestro con `backdrop-filter`/`transform` queda atrapado) y cierra con
   * `onpointerdown` sobre el fondo, nunca con `onclick` + `stopPropagation`.
   */
  import { t } from "../../lib/i18n.svelte";
  import { portalToBody } from "../../lib/portalToBody";
  import { registerBackHandler } from "../../lib/androidBack";
  import AvatarPicker from "./AvatarPicker.svelte";
  import type { AvatarValue } from "../../lib/userAvatar";

  let {
    abierto,
    email,
    size = 96,
    onCerrar,
    onPick,
  }: {
    abierto: boolean;
    email?: string;
    size?: number;
    onCerrar: () => void;
    onPick?: (value: AvatarValue | null) => void;
  } = $props();

  $effect(() => {
    if (!abierto) return;
    return registerBackHandler(() => { onCerrar(); return true; });
  });
</script>

{#if abierto}
  <div
    class="avatar-modal-overlay"
    use:portalToBody
    role="presentation"
    onpointerdown={(event) => { if (event.target === event.currentTarget) onCerrar(); }}
  >
    <div class="avatar-modal" role="dialog" aria-modal="true" aria-label={t("avatar.choose")} tabindex="-1">
      <div class="avatar-modal-head">
        <div class="avatar-modal-titles">
          <span class="avatar-modal-title">{t("avatar.choose")}</span>
          {#if email}<span class="avatar-modal-sub">{email}</span>{/if}
        </div>
        <button type="button" class="avatar-modal-close" aria-label={t("comun.cerrar")} onclick={onCerrar}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18" /></svg>
        </button>
      </div>
      <AvatarPicker {email} {size} {onPick} />
    </div>
  </div>
{/if}

<style>
  .avatar-modal-overlay {
    position: fixed;
    z-index: 12000;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px 12px;
    background: var(--modal-overlay);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
  }
  .avatar-modal {
    display: flex;
    flex-direction: column;
    width: min(96vw, 660px);
    max-height: min(88dvh, 720px);
    padding: 18px 18px 16px;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
    overflow: hidden;
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
  }
  .avatar-modal-head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    padding-bottom: 12px;
    margin-bottom: 14px;
    border-bottom: 1px solid var(--border);
  }
  .avatar-modal-titles { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
  .avatar-modal-title { font-size: 1rem; font-weight: 650; }
  .avatar-modal-sub {
    overflow: hidden;
    color: var(--text-secondary);
    font-size: 0.76rem;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .avatar-modal-close {
    display: grid;
    flex: 0 0 36px;
    width: 36px;
    height: 36px;
    place-items: center;
    margin: -4px -4px 0 0;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    cursor: pointer;
  }
  .avatar-modal-close:hover { background: var(--bg-hover); color: var(--text-primary); }
  .avatar-modal-close svg { width: 20px; height: 20px; }

  /* El picker ocupa el alto restante y su grilla se expande (sin tope). */
  .avatar-modal :global(.avatar-picker) { flex: 1; min-height: 0; }
  .avatar-modal :global(.avatar-grid) { max-height: none; flex: 1; min-height: 0; }

  @media (max-width: 480px) {
    .avatar-modal { padding: 14px 12px 12px; max-height: min(92dvh, 720px); }
  }
</style>
