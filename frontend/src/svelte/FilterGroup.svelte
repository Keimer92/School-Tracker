<!--
  FilterGroup — agrupa un filtro (o un control) dentro de la barra de filtros.

  Solo maquetación: el layout, el `flex` y el `gap` se mantienen; el color de la
  etiqueta pasa a los tokens del design system (estilo macOS).
-->
<script lang="ts">
  let { children, label, isMobile = false, flex }: {
    children: import('svelte').Snippet;
    label?: string;
    isMobile?: boolean;
    flex?: string;
  } = $props();

  let defaultFlex = $derived(isMobile ? '1 1 30%' : '0 1 auto');
</script>

<div class="fg-group" style="gap: {isMobile ? '0' : '2px'}; flex: {flex || defaultFlex};">
  {#if !isMobile && label}
    <label class="fg-label">{label}</label>
  {/if}
  {@render children()}
</div>

<style>
  .fg-group {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    width: auto;
    gap: 2px;
    min-width: 0;
  }

  .fg-label {
    font-size: var(--fg-label-fs, 0.7rem);
    line-height: var(--fg-label-lh, normal);
    white-space: var(--fg-label-ws, normal);
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 100%;
    font-weight: 600;
    color: var(--text-secondary);
    padding-left: 2px;
  }
</style>
