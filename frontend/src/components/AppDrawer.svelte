<script lang="ts">
  export let isNarrow: boolean;
  export let drawerOpen: boolean;
  export let toggleDrawer: () => void;
  export let closeDrawer: () => void;
</script>

{#if isNarrow}
  <button
    class="narrow-menu-btn"
    onclick={toggleDrawer}
    aria-label="Abrir menú"
    type="button"
  >
    <span class="hamb-icon" aria-hidden="true">
      <span></span>
      <span></span>
      <span></span>
    </span>
  </button>
  {#if drawerOpen}
    <div class="drawer-backdrop" onclick={closeDrawer}></div>
  {/if}
{/if}