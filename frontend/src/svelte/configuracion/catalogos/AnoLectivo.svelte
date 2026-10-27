<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { bridge } from "../lib/bridge";
  import { t } from "../lib/i18n.svelte";
  
  // Estado
  let loading = $state(true);
  let error = $state<string | null>(null);
  let anos = $state<any[]>([]);
  let anoActual = $state<any>(null);
  
  onMount(async () => {
    try {
      // Cargar años lectivos
      const result = await bridge.invoke<{anos: any[]; actual: any}>('get_anos', {});
      anos = result.anos || [];
      anoActual = result.actual || null;
    } catch (e: any) {
      error = e.message || 'Error al cargar años lectivos';
      console.error('[AñoLectivo] Error:', e);
    } finally {
      loading = false;
    }
  });
  
  onDestroy(() => {
    // Cleanup
  });
</script>

<!-- HTML Template -->
<div class="anio-lectivo-page max-w-2xl mx-auto p-4">
  <header class="mb-8">
    <h1 class="text-2xl font-bold text-primary-color mb-2">
      {t('cfg.sec.ano-lectivo')}
    </h1>
    <p class="text-text-secondary text-sm">
      {t('cfg.desc.ano-lectivo')}
    </p>
  </header>
  
  {#if loading}
    <div class="alert alert-info mt-4">
      Cargando años lectivos...
    </div>
  {:else if error}
    <div class="alert alert-danger mt-4">
      <p>Error: {error}</p>
      <p class="mt-2 small-text-text">
        Inténtalo de nuevo más tarde.
      </p>
    </div>
  {:else}
    <!-- Información del año actual -->
    <section class="cfg-card mb-6">
      <div class="cfg-head">
        <h2 class="cfg-head-txt">Año Lectivo Actual</h2>
      </div>
      <div class="cfg-body">
        {#if anoActual}
          <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
            <div>
              <p class="text-caption text-text-muted">Año</p>
              <p class="font-medium">{anoActual.año}</p>
            </div>
            <div>
              <p class="text-caption text-text-muted">Activo</p>
              <p class={anoActual.activo ? 'font-medium text-success' : 'font-medium text-error'}>{anoActual.activo ? 'Sí' : 'No'}</p>
            </div>
            <div>
              <p class="text-caption text-text-muted">Fecha Creación</p>
              <p class="font-medium">{anoActual.fecha_creacion ? new Date(anoActual.fecha_creacion).toLocaleDateString() : 'N/A'}</p>
            </div>
          </div>
        {/if}
      </div>
    </section>
    
    <!-- Lista de años lectivos -->
    <section class="cfg-card">
      <div class="cfg-head">
        <h2 class="cfg-head-txt">Años Lectivos Registrados</h2>
      </div>
      <div class="cfg-body">
        {#ifanos.length > 0}
          <div class="grid grid-cols-1 gap-2">
            {#each anos as ano (ano.id)}
              <div class="ano-item">
                <span class="ano-nombre">{ano.año}</span>
                <span class="ano-estado {ano.activo ? 'estado-activo' : 'estado-inactivo'}">
                  {ano.activo ? 'Activo' : 'Inactivo'}
                </span>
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
            <p class="cat-vacia-txt">No hay años lectivos registrados</p>
            <p class="cat-vacia-sub">
              Agrega un nuevo año lectivo desde la configuración.
            </p>
          </div>
        {/if}
      </div>
    </section>
  {/if}
</div>

<!-- Estilos CSS -->
<style>
  .anio-lectivo-page {
    .small-text-text {
      font-size: 0.75rem;
      color: var(--text-muted);
    }
  }
  
  .ano-item {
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
  
  .ano-item:hover {
    border-color: var(--border-hover);
  }
  
  .ano-nombre {
    font-weight: 600;
    color: var(--text-primary);
    font-size: 0.9rem;
  }
  
  .ano-estado {
    padding: 0.25rem 0.5rem;
    border-radius: var(--radius-sm);
    font-size: 0.7rem;
    font-weight: 600;
  }
  
  .estado-activo {
    background: rgba(var(--success-rgb), 0.14);
    color: var(--success);
  }
  
  .estado-inactivo {
    background: rgba(var(--error-rgb), 0.14);
    color: var(--error);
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
    .anio-lectivo-page {
      padding: 1rem;
    }
  }
</style>