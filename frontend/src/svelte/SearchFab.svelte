<script lang="ts">
  import { tick } from 'svelte';
  import { registerBackHandler } from '../lib/androidBack';
  import { t } from '../lib/i18n.svelte';

  /**
   * Buscador de estudiantes — barra en el FLUJO, arriba del contenido.
   *
   * Antes era un FAB flotante en la esquina inferior derecha. Se cambió por dos
   * razones: tapaba la última fila de la tabla y, al ser `position: fixed`
   * (por necessity de no alterar el layout), cualquier barra nueva arriba
   * quedaba tapada o la tapaba a ella.
   *
   * Ahora es un input normal que ocupa su propia línea arriba del contenido,
   * igual que el buscador de Android: sin `fixed`, sin `z-index` y sin overlay,
   * así que no puede pisar nada.
   *
   * Estética macOS: campo "inset" con `var(--input-bg)`, borde `var(--input-border)`,
   * radio `var(--radius-sm)` y focus ring de acento. Iconos SVG inline (nada de
   * emojis).
   *
   * Uso: <SearchFab bind:value={searchTerm} placeholder="Buscar..." />
   */

  let {
    value = $bindable(''),
    placeholder = 'Buscar...',
    conMargen = true,
  }: { value?: string; placeholder?: string; conMargen?: boolean } = $props();

  let inputEl: HTMLInputElement | null = $state(null);

  /** Enfoca el input. Lo usan los atajos externos. */
  export function abrir() {
    tick().then(() => inputEl?.focus());
  }

  export function cerrar() {
    inputEl?.blur();
  }

  function limpiar() {
    value = '';
    inputEl?.focus();
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault();
      // Escape primero borra lo escrito; si ya estaba vacío, solo suelta el foco.
      if (value) limpiar();
      else cerrar();
    }
  }

  // Android Back: si quedó texto escrito, lo borra en vez de cerrar la pantalla.
  $effect(() => {
    if (!value) return;
    return registerBackHandler(() => { limpiar(); return true; });
  });
</script>

<!-- `no-print`: el CSS de impresión de NotasPage (modo "reportes", antes
     ReportesPage) oculta `button`, pero esta barra es un `div` con un `input`.
     Sin esta clase se imprimiría el buscador con el texto de búsqueda arriba del
     reporte. -->
<div class="sfab-bar no-print" class:sin-margen={!conMargen} role="search">
  <svg class="sfab-icon" width="14" height="14" viewBox="0 0 16 16" aria-hidden="true">
    <circle cx="7" cy="7" r="4.6" fill="none" stroke="currentColor" stroke-width="1.5" />
    <path d="M10.6 10.6 14 14" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" />
  </svg>
  <input
    bind:this={inputEl}
    bind:value
    {placeholder}
    class="sfab-input"
    type="search"
    enterkeyhint="search"
    autocomplete="off"
    onkeydown={onKeydown}
  />
  {#if value}
    <!-- Escoba (SVG): el icono que se pidió para "borrar el texto escrito". Antes
         era una ✕, que se confunde con el botón de cerrar. -->
    <button class="sfab-clear" onclick={limpiar} title={t('comun.borrarTexto')} aria-label={t('comun.borrarTexto')}>
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M4 7h16" />
        <path d="M9.5 7V4.5h5V7" />
        <path d="m6.5 7 1 12.5h9L17.5 7" />
        <path d="M10 11v5" />
        <path d="M14 11v5" />
      </svg>
    </button>
  {/if}
</div>

<style>
  /* Barra en el flujo: es un hermano más del contenido, no un overlay.
     `align-self: stretch` + `max-width` la alinean con el ancho de las cards
     sin salirse de la caja flexible del padre. */
  .sfab-bar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    width: 100%;
    max-width: 420px;
    height: 38px;
    box-sizing: border-box;
    padding: 0 0.45rem 0 0.75rem;
    margin: 0 0 0.5rem;
    border-radius: var(--radius-sm);
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', 'Segoe UI', sans-serif;
    transition: border-color 0.15s ease, background 0.15s ease, box-shadow 0.15s ease;
  }
  /* En Android la barra vive DENTRO de una `category-card` que ya aporta el
     padding y el margen: ahí el espacio extra sobra y empuja el contenido. */
  .sfab-bar.sin-margen { margin-bottom: 0; }
  .sfab-bar:hover { border-color: var(--border-hover); }
  .sfab-bar:focus-within {
    border-color: var(--input-focus-border);
    background: var(--bg-elevated);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  .sfab-icon {
    flex-shrink: 0;
    color: var(--text-muted);
    transition: color 0.15s ease;
  }
  .sfab-bar:focus-within .sfab-icon { color: var(--text-secondary); }

  .sfab-input {
    flex: 1;
    min-width: 0;
    background: transparent;
    border: none;
    outline: none;
    color: var(--text-primary);
    font-size: 0.82rem;
    font-family: inherit;
    height: 100%;
  }
  .sfab-input::placeholder { color: var(--text-muted); }
  /* `type="search"` pinta una ✕ propia del navegador (WebView) que
     duplicaría la escoba. */
  .sfab-input::-webkit-search-cancel-button,
  .sfab-input::-webkit-search-decoration { -webkit-appearance: none; appearance: none; display: none; }

  /* Botón circular de acento (macOS): rellena la acción de "borrar" y da el
     punto de color de la barra. */
  .sfab-clear {
    width: 22px;
    height: 22px;
    flex-shrink: 0;
    border: none;
    border-radius: 50%;
    background: var(--primary-color);
    color: var(--text-bright);
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;
    box-shadow: var(--shadow-sm);
    transition: background 0.15s ease, box-shadow 0.15s ease, transform 0.15s ease;
    -webkit-tap-highlight-color: transparent;
  }
  .sfab-clear:hover { background: var(--primary-hover); }
  .sfab-clear:active { transform: scale(0.94); }
  .sfab-clear:focus-visible {
    outline: none;
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  @media (max-width: 640px) {
    .sfab-bar { max-width: none; }
  }
</style>
