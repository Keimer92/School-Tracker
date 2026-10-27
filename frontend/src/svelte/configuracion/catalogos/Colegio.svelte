<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { bridge } from "../lib/bridge";
  import { t } from "../lib/i18n.svelte";
  
  // Estado
  let loading = $state(true);
  let error = $state<string | null>(null);
  let colegios = $state<any[]>([]);
  let colegioActual = $state<any>(null);
  
  onMount(async () => {
    try {
      // Cargar colegios
      const result = await bridge.invoke<{colegios: any[]; actual: any}>('get_colegios', {});
      colegios = result.colegios || [];
      colegioActual = result.actual || null;
    } catch (e: any) {
      error = e.message || 'Error al cargar colegios';
      console.error('[Colegio] Error:', e);
    } finally {
      loading = false;
    }
  });
  
  onDestroy(() => {
    // Cleanup
  });
</script>

<!-- HTML Template -->
<div class="colegio-page max-w-2xl mx-auto p-4">
  <header class="mb-8">
    <h1 class="text-2xl font-bold text-primary-color mb-2">
      {t('cfg.sec.colegios')}
    </h1>
    <p class="text-text-secondary text-sm">
      {t('cfg.desc.colegios')}
    </p>
  </header>
  
  {#if loading}
    <div class="alert alert-info mt-4">
      Cargando colegios...
    </div>
  {:else if error}
    <div class="alert alert-danger mt-4">
      <p>Error: {error}</p>
      <p class="mt-2 small-text-text">
        Inténtalo de nuevo más tarde.
      </p>
    </div>
  {:else}
    <!-- Información del colegio actual -->
    <section class="cfg-card mb-6">
      <div class="cfg-head">
        <h2 class="cfg-head-txt">Colegio Actual</h2>
      </div>
      <div class="cfg-body">
        {#if colegioActual}
          <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
            <div>
              <p class="text-caption text-text-muted">Nombre</p>
              <p class="font-medium">{colegioActual.nombre}</p>
            </div>
            <div>
              <p class="text-caption text-text-muted">RUC</p>
              <p class="font-medium small-text-text">{colegioActual.ruc || 'N/A'}</p>
            </div>
            <div>
              <p class="text-caption text-text-muted">Dirección</p>
              <p class="font-medium small-text-text">{colegioActual.direccion || 'N/A'}</p>
            </div>
          </div>
        {/if}
      </div>
    </section>
    
    <!-- Lista de colegios -->
    <section class="cfg-card">
      <div class="cfg-head">
        <h2 class="cfg-head-txt">Colegios Registrados</h2>
      </div>
      <div class="cfg-body">
        {#if colegios.length > 0}
          <div class="grid grid-cols-1 gap-2">
            {#each colegios as colegio (colegio.id)}
              <div class="colegio-item">
                <span class="colegio-nombre">{colegio.nombre}</span>
                <span class="colegio-r">RUC: {colegio.ruc || 'N/A'}</span>
              </div>
            {/each}
          </div>
        {:else}
          <div class="cfg-vacia">
            <div class="cat-vacia-ico">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="34" height="34">
                <path d="M3.5 10.6 12 4l8.5 6.6"/>
                <path d="M5.6 9.4V19a1.5 1.5 0 0 0 1.5 1.5h3.2v-5.2h3.4v5.2h3.2A1.5 1.5 0 0 0 18.4 19V9.3"/>
              </svg>
            </div>
            <p class="cat-vacia-txt">No hay colegios registrados</p>
            <p class="cat-vacia-sub">
              Agrega un nuevo colegio desde la configuración.
            </p>
          </div>
        {/if}
      </div>
    </section>
  {/if}
</div>

<!-- Estilos CSS -->
<style>
  .colegio-page {
    .small-text-text {
      font-size: 0.75rem;
      color: var(--text-muted);
    }
  }
  
  .colegio-item {
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius);
    background: var(--card-bg);
    padding: 0.5rem 0.75rem;
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin: 0.25rem 0;
    transition: border-color 0.15s ease;
  }
  
  .colegio-item:hover {
    border-color: var(--border-hover);
  }
  
  .colegio-nombre {
    font-weight: 600;
    color: var(--text-primary);
    font-size: 0.9rem;
    flex: 1;
  }
  
  .colegio-r {
    color: var(--primary-color);
    font-size: 0.75rem;
    font-family: inherit;
  }
  
  .cfg-vacia {
    padding: 2rem 1rem;
    text-align: center;
  }
  
  .cat-vacia-ico {
    display: inline-flex;
    color: var(--text-muted);
    margin-bottom: 0.5rem;
  }
  
  .grid {
    gap: 1rem;
  }
  
  @media (max-width: 768px) {
    .colegio-page {
      padding: 1rem;
    }
  }
</style>