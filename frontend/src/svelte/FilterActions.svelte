<!--
  FilterActions — fila de acciones (botones) de la barra de filtros.

  Solo maquetación: los hijos (botones) se siguen renderizando tal cual. La
  espaciado y la alineación se conservan; no hay colores propios.
-->
<script lang="ts">
  let { children }: {
    children: import('svelte').Snippet;
  } = $props();
</script>

<div class="filter-actions">
  {@render children()}
</div>

<style>
  .filter-actions {
    display: flex;
    gap: 0.3rem;
    flex-wrap: nowrap;
    align-items: center;
    justify-content: flex-end;
    width: 100%;
    margin-top: 0.2rem;
  }
</style>
