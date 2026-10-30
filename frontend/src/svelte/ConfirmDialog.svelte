<script lang="ts">
  import { onMount } from 'svelte';
  import { registerBackHandler } from '../lib/androidBack';
  import { t } from '../lib/i18n.svelte';

  let { isOpen, title, message, confirmText, cancelText, variant = 'danger', onConfirm, onCancel }: {
    isOpen: boolean;
    title: string;
    message: string;
    confirmText?: string;
    cancelText?: string;
    variant?: 'danger' | 'warning' | 'info';
    onConfirm: () => void;
    onCancel: () => void;
  } = $props();

  // Los textos por defecto van en $derived y NO en los defaults del
  // destructuring: esos se evalúan una sola vez al montar, así que el diálogo
  // no cambiaría de idioma hasta recargar la app.
  const textoConfirmar = $derived(confirmText ?? t('comun.confirmar'));
  const textoCancelar = $derived(cancelText ?? t('comun.cancelar'));

  let isVisible = $state(false);

  $effect(() => {
    if (isOpen) {
      requestAnimationFrame(() => isVisible = true);
    } else {
      isVisible = false;
    }
  });

  // Android back / Escape global → igual que Cancelar
  $effect(() => {
    if (isOpen) {
      return registerBackHandler(() => { onCancel(); return true; });
    }
  });

  function handleKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape' && isOpen) onCancel();
  }

  onMount(() => {
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  });

  // Iconos SVG inline (nunca emoji). El color del icono lo hereda del
  // contenedor, que cambia según la variante.
  const iconos = {
    danger: 'M12 3.2 L21.2 19.4 H2.8 Z',
    warning: 'M12 2.6 L21.4 20.4 H2.6 Z',
    info: 'M12 2.6 A9.4 9.4 0 1 1 11.99 2.6 Z',
  } as const;

  // Colores: el rojo/amarillo son colores del sistema macOS (permitidos como
  // literales); el informativo usa el token de marca.
  const variantes = {
    danger: { color: '#ff3b30', bg: 'rgba(255, 59, 48, 0.12)', borde: 'rgba(255, 59, 48, 0.28)', fill: 'none' },
    warning: { color: '#ff9500', bg: 'rgba(255, 149, 0, 0.12)', borde: 'rgba(255, 149, 0, 0.28)', fill: 'none' },
    info: { color: 'var(--primary-color)', bg: 'var(--primary-light)', borde: 'var(--primary-light)', fill: 'none' },
  };

  let style = $derived(variantes[variant]);
</script>

{#if isOpen}
  <div class="cd-root">
    <div
      class="cd-overlay"
      style="opacity: {isVisible ? 1 : 0};"
      onclick={onCancel}
      role="presentation"
    ></div>
    <div class="cd-panel" class:visible={isVisible} role="alertdialog" aria-modal="true" aria-label={title}>
      <div class="cd-bloque">
        <div class="cd-ico" style="color: {style.color}; background: {style.bg}; border-color: {style.borde};">
          {#if variant === 'info'}
            <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <circle cx="12" cy="12" r="9.2" />
              <line x1="12" y1="11" x2="12" y2="16.5" />
              <line x1="12" y1="7.6" x2="12.01" y2="7.6" />
            </svg>
          {:else if variant === 'warning'}
            <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d={iconos.warning} />
              <line x1="12" y1="9.5" x2="12" y2="14" />
              <line x1="12" y1="16.6" x2="12.01" y2="16.6" />
            </svg>
          {:else}
            <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d={iconos.danger} />
              <line x1="12" y1="9.5" x2="12" y2="14" />
              <line x1="12" y1="16.6" x2="12.01" y2="16.6" />
            </svg>
          {/if}
        </div>
        <h3 class="cd-titulo">{title}</h3>
        <p class="cd-msg">{message}</p>
        <div class="cd-acciones">
          <button class="cd-btn cd-btn-sec" onclick={onCancel} type="button">{textoCancelar}</button>
          <button
            class="cd-btn cd-btn-pri"
            style="background: {style.color}; border-color: {style.color};"
            onclick={onConfirm}
            type="button"
          >{textoConfirmar}</button>
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  .cd-root {
    position: fixed;
    inset: 0;
    z-index: 99999;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: max(1rem, env(safe-area-inset-top)) max(1rem, env(safe-area-inset-right))
      max(1rem, env(safe-area-inset-bottom)) max(1rem, env(safe-area-inset-left));
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
  }

  .cd-overlay {
    position: absolute;
    inset: 0;
    background: var(--modal-overlay);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
    opacity: 0;
    transition: opacity 0.2s ease-out;
  }

  .cd-panel {
    position: relative;
    background: var(--bg-elevated);
    backdrop-filter: saturate(180%) blur(24px);
    -webkit-backdrop-filter: saturate(180%) blur(24px);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
    padding: 1.75rem;
    max-width: 420px;
    width: 100%;
    max-height: calc(100dvh - 2rem);
    overflow-y: auto;
    transform: scale(0.96) translateY(10px);
    opacity: 0;
    transition: transform 0.25s cubic-bezier(0.4, 0, 0.2, 1), opacity 0.2s ease-out;
  }
  .cd-panel.visible {
    transform: scale(1) translateY(0);
    opacity: 1;
  }

  .cd-bloque {
    display: flex;
    flex-direction: column;
    align-items: center;
    text-align: center;
  }

  .cd-ico {
    width: 52px;
    height: 52px;
    border-radius: 50%;
    border: 1px solid transparent;
    display: flex;
    align-items: center;
    justify-content: center;
    margin-bottom: 0.9rem;
  }

  .cd-titulo {
    margin: 0 0 0.4rem;
    color: var(--text-primary);
    font-size: 15px;
    font-weight: 600;
    letter-spacing: -0.01em;
  }

  .cd-msg {
    margin: 0 0 1.4rem;
    color: var(--text-secondary);
    font-size: 0.85rem;
    line-height: 1.55;
  }

  .cd-acciones {
    display: flex;
    flex-wrap: wrap;
    gap: 0.6rem;
    width: 100%;
  }

  .cd-btn {
    flex: 1 1 120px;
    min-width: 0;
    padding: 0.55rem 0.9rem;
    border-radius: var(--radius-sm);
    font-family: inherit;
    font-size: 0.85rem;
    font-weight: 500;
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease, opacity 0.15s ease;
  }

  .cd-btn-sec {
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    color: var(--text-primary);
  }
  .cd-btn-sec:hover { background: var(--bg-hover); }

  .cd-btn-pri {
    background: var(--primary-color);
    border: 1px solid var(--primary-color);
    color: #fff;
  }
  .cd-btn-pri:hover { background: var(--primary-hover); border-color: var(--primary-hover); }

  .cd-btn:focus-visible {
    outline: none;
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
</style>
