<script lang="ts">
  import { t } from '../lib/i18n.svelte';

  // El placeholder por defecto se resuelve en $derived (no en el default del
  // prop): con `= t(...)` quedaria congelado en el idioma del arranque.
  let { value, onChange, placeholder, isMobile = false, height }: {
    value: string;
    onChange: (v: string) => void;
    placeholder?: string;
    isMobile?: boolean;
    height?: string;
  } = $props();

  const ph = $derived(placeholder ?? t('inf.buscar'));

  let focused = $state(false);
  let expanded = $derived(focused || value.length > 0);
  let inputHeight = $derived(height || (isMobile ? '34px' : '30px'));
</script>

<!--
  Campo de búsqueda "inset" al estilo macOS: superficie `var(--input-bg)`, borde
  `var(--input-border)` de 1px, radio `var(--radius-sm)` y placeholder en
  `var(--text-muted)`. Al enfocar aparece el focus ring (borde de acento + halo
  `var(--primary-light)`). Los iconos son SVG inline: nada de emojis.
-->
<div
  class="search-container"
  style="width: {isMobile ? '100%' : expanded ? '260px' : '80px'}; max-width: 40vw; margin-right: 0; position: relative; transition: width 0.2s ease; height: {inputHeight};"
>
  <svg
    class="search-icon"
    width="14"
    height="14"
    viewBox="0 0 16 16"
    aria-hidden="true"
  >
    <circle cx="7" cy="7" r="4.6" fill="none" stroke="currentColor" stroke-width="1.5" />
    <path d="M10.6 10.6 14 14" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
  </svg>
  <input
    type="text"
    class="search-input search-input-with-icon"
    placeholder={expanded ? ph : ''}
    bind:value={value}
    onfocus={() => focused = true}
    onblur={() => focused = false}
    oninput={(e) => onChange((e.target as HTMLInputElement).value)}
    style="width: 100%; padding: {expanded ? '0.35rem 1.9rem 0.35rem 1.9rem' : '0.35rem 0.3rem 0.35rem 1.75rem'}; font-size: {isMobile ? '0.9rem' : '0.85rem'}; height: {inputHeight}; cursor: {expanded ? 'text' : 'pointer'}; box-sizing: border-box;"
  />
  {#if value}
    <button
      class="search-clear"
      onclick={() => onChange('')}
      aria-label={t('asis.limpiarBusqueda')}
    >
      <svg width="11" height="11" viewBox="0 0 12 12" aria-hidden="true">
        <path d="M2.5 2.5 9.5 9.5M9.5 2.5 2.5 9.5" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" />
      </svg>
    </button>
  {/if}
</div>

<style>
  .search-container {
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', 'Segoe UI', sans-serif;
  }

  .search-icon {
    position: absolute;
    left: 6px;
    top: 50%;
    transform: translateY(-50%);
    pointer-events: none;
    color: var(--text-muted);
    transition: color 0.15s ease;
  }
  .search-container:focus-within .search-icon { color: var(--text-secondary); }

  .search-input {
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    color: var(--text-primary);
    box-shadow: inset 0 1px 0 var(--border-light);
    font-family: inherit;
    transition: padding 0.2s ease, border-color 0.15s ease, box-shadow 0.15s ease,
      background 0.15s ease;
  }
  .search-input::placeholder { color: var(--text-muted); }
  .search-input:hover { border-color: var(--border-hover); }
  .search-input:focus {
    outline: none;
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
    background: var(--bg-elevated);
  }
  .search-input:focus::placeholder { color: var(--text-muted); }

  .search-clear {
    position: absolute;
    right: 4px;
    top: 50%;
    transform: translateY(-50%);
    display: flex;
    align-items: center;
    justify-content: center;
    width: 18px;
    height: 18px;
    padding: 0;
    background: transparent;
    border: none;
    border-radius: 50%;
    color: var(--text-muted);
    cursor: pointer;
    transition: background 0.12s ease, color 0.12s ease;
  }
  .search-clear:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }
  .search-clear:focus-visible {
    outline: none;
    border: 1px solid var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
</style>
