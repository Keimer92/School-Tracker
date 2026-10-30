<!--
  FilterContainer — barra de filtros "pegajosa" (sticky) que agrupa los
  `FilterGroup`.

  Maquetación y comportamiento intactos (sticky, z-index, wrapping en móvil);
  lo que cambia es la piel: superficie translúcida con `backdrop-filter`,
  borde y sombra tomados de los tokens del design system (estilo macOS).

  Los estilos viven en el `style` en línea (como antes) para no perder el
  orden de cascada frente a las reglas globales de `.category-card` de
  `App.css`.
-->
<script lang="ts">
  let { children, isMobile = false, className = '', style = '', nowrap = true }: {
    children: import('svelte').Snippet;
    isMobile?: boolean;
    className?: string;
    style?: string;
    nowrap?: boolean;
  } = $props();
</script>

<div
  class="category-card sticky-filters {className}"
    style="position: sticky; top: 0; z-index: 999; box-shadow: var(--shadow); background: var(--bg-elevated); backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur); margin-bottom: {isMobile ? '0.3rem' : '1.5rem'}; width: 100%; padding: {isMobile ? '0.2rem' : '0.6rem'}; border-radius: 0 0 var(--radius) var(--radius); border: 1px solid var(--border); border-top: none; {style}"
  >
    <div
      class="filters-row"
      style="padding: var(--filters-pad, {isMobile ? '0.1rem' : '0.4rem'}); display: flex; flex-wrap: {nowrap ? (isMobile ? 'wrap' : 'nowrap') : 'wrap'}; gap: var(--filters-gap, {isMobile ? '0.2rem' : '0.4rem'}); justify-content: flex-start; align-items: flex-end; width: 100%; {nowrap && !isMobile ? 'overflow-x: hidden;' : ''}"
    >
    {@render children()}
  </div>
</div>
