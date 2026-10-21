<!--
  FilterHeader — cabecera "pegajosa" de la barra de filtros.

  Igual que `FilterContainer`: la posición (sticky) y el `z-index` quedan igual;
  la piel pasa a los tokens del design system (superficie translúcida, borde de
  1px, radio de 12px y sombra suave).
-->
<script lang="ts">
  let { children, style = '' }: {
    children: import('svelte').Snippet;
    style?: string;
  } = $props();

  let el: HTMLDivElement | undefined = $state();
  const expose = { getElement: () => el };
</script>

<div
  bind:this={el}
  style="position: sticky; top: 0; z-index: 1000; background: var(--bg-elevated); backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur); box-shadow: var(--shadow); width: 100%; border-radius: 0 0 var(--radius) var(--radius); border: 1px solid var(--border); border-top: none; padding: 0.4rem; {style}"
>
  {#if children}
    {@render children()}
  {/if}
</div>
