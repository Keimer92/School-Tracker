<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { bridge } from "../lib/bridge";
  import { t } from "../lib/i18n.svelte";
  import { gradeConfigs } from "../lib/gradeConfigs"; // Ya existe en el proyecto
  
  // Estado
  let loading = $state(true);
  let error = $state<string | null>(null);
  let configuracion = $state<any>(null);
  let indicadores = $state<any[]>([]);
  
  onMount(async () => {
    try {
      // Cargar configuraciones de grado
      const result = await bridge.invoke<{config: any}>('get_grade_configs', {});
      configuracion = result.config;
      
      // Cargar indicadores
      const indicadoresResult = await bridge.invoke<{indicadores: any[]}>('get_indicadores_all', {});
      indicadores = indicadoresResult.indicadores || [];
    } catch (e: any) {
      error = e.message || 'Error al cargar notas';
      console.error('[Notas] Error:', e);
    } finally {
      loading = false;
    }
  });
  
  onDestroy(() => {
    // Cleanup
  });
</script>

<!-- HTML Template -->
<div class="notas-page max-w-2xl mx-auto p-4">
  <header class="mb-8">
    <h1 class="text-2xl font-bold text-primary-color mb-2">
      {t('cfg.sec.notas')}
    </h1>
    <p class="text-text-secondary text-sm">
      {t('cfg.desc.notas')}
    </p>
  </header>
  
  {#if loading}
    <div class="alert alert-info mt-4">
      Cargando configuración de notas...
    </div>
  {:else if error}
    <div class="alert alert-danger mt-4">
      <p>Error: {error}</p>
      <p class="mt-2 small-text-text">
        Inténtalo de nuevo más tarde.
      </p>
    </div>
  {:else}
    <!-- Resumen rápido -->
    <section class="cfg-card mb-6">
      <div class="cfg-head">
        <h2 class="cfg-head-txt">Resumen Rápido</h2>
      </div>
      <div class="cfg-body">
        {#if configuracion}
          <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
            <div>
              <p class="text-caption text-text-muted">Total Estudiantes</p>
              <p class="font-medium">{configuracion.total_estudiantes || 0}</p>
            </div>
            <div>
              <p class="text-caption text-text-muted">Total Indicadores</p>
              <p class="font-medium">{configuracion.total_indicadores || 0}</p>
            </div>
            <div>
              <p class="text-caption text-text-muted">Corte Actual</p>
              <p class="font-medium">{configuracion.corte_actual?.nombre || 'N/A'}</p>
            </div>
          </div>
        {/if}
      </div>
    </section>
    
    <!-- Lista de indicadores -->
    <section class="cfg-card">
      <div class="cfg-head">
        <h2 class="cfg-head-txt">Indicadores por Grado y Corte</h2>
      </div>
      <div class="cfg-body">
        {#if indicadores.length > 0}
          <div class="grid grid-cols-1 gap-3">
            {#each indicadores as indicador}
              <div class="indicador-chip">
                <span class="indicador-nombre">{indicador.nombre}</span>
                <span class="indicador-sigla">{indicador.sigla || ''}</span>
                <span class="indicador-corte">Corte: {indicador.corte_nombre || 'N/A'}</span>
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
            <p class="cat-vacia-txt">No hay indicadores cargados</p>
            <p class="cat-vacia-sub">
              Carga los indicadores desde la configuración.
            </p>
          </div>
        {/if}
      </div>
    </section>
  {/if}
</div>

<!-- Estilos CSS -->
<style>
  .notas-page {
    .small-text-text {
      font-size: 0.75rem;
      color: var(--text-muted);
    }
  }
  
  .indicador-chip {
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius);
    background: var(--card-bg);
    padding: 0.5rem 0.75rem;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-width: 200px;
    font-size: 0.85rem;
    transition: border-color 0.15s ease;
  }
  
  .indicador-chip:hover {
    border-color: var(--border-hover);
  }
  
  .indicador-nombre {
    font-weight: 600;
    color: var(--text-primary);
    flex: 1;
  }
  
  .indicador-sigla {
    color: var(--primary-color);
    font-weight: 600;
    min-width: 30px;
    text-align: center;
  }
  
  .indicador-corte {
    color: var(--text-muted);
    font-size: 0.75rem;
    white-space: nowrap;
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
    .notas-page {
      padding: 1rem;
    }
    
    .grid {
      grid-template-columns: 1fr !important;
    }
  }
</style>