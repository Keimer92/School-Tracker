<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { bridge } from "../../../lib/bridge";
  import { t } from "../../../lib/i18n.svelte";
  
  // Estado
  let loading = $state(true);
  let error = $state<string | null>(null);
  let datosSincronizacion = $state<any>(null);
  
  onMount(async () => {
    try {
      // Cargar configuración de evaluaciones
      const [indicadores, cortes] = await Promise.all([
        bridge.invoke<any[]>('get_indicadores_all'),
        bridge.invoke<any[]>('get_cortes'),
      ]);
      datosSincronizacion = {
        corte_actual: cortes.find((corte) => corte.activo) || null,
        total_cortes: cortes.length,
        total_indicadores: indicadores.length,
      };
    } catch (e: any) {
      error = e.message || 'Error al cargar evaluaciones';
      console.error('[Evaluaciones] Error:', e);
    } finally {
      loading = false;
    }
  });
  
  onDestroy(() => {
    // Cleanup
  });
</script>

<!-- HTML Template -->
<div class="evaluaciones-page max-w-2xl mx-auto p-4">
  <header class="mb-8">
    <h1 class="text-2xl font-bold text-primary-color mb-2">
      {t('cfg.sec.evaluaciones')}
    </h1>
    <p class="text-text-secondary text-sm">
      {t('cfg.desc.evaluaciones')}
    </p>
  </header>
  
  {#if loading}
    <div class="alert alert-info mt-4">
      Cargando configuración de evaluaciones...
    </div>
  {:else if error}
    <div class="alert alert-danger mt-4">
      <p>Error: {error}</p>
      <p class="mt-2 small-text-text">
        Inténtalo de nuevo más tarde.
      </p>
    </div>
  {:else}
    <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
      <!-- Estadísticas principales -->
      {#if datosSincronizacion}
        <!-- Corte actual -->
        <div class="card-category">
          <div class="category-header">
            <span class="category-name">Corte Actual</span>
          </div>
          <div class="category-content">
            <p class="category-desc small-text-text">
              {datosSincronizacion.corte_actual?.nombre || 'Sin definir'}
            </p>
            <p class="font-medium">{datosSincronizacion.total_indicadores} indicators</p>
          </div>
        </div>
        
        <!-- Total de cortes -->
        <div class="card-category">
          <div class="category-header">
            <span class="category-name">Total Cortes</span>
          </div>
          <div class="category-content">
            <p class="category-desc small-text-text">
              {datosSincronizacion.total_cortes || 0} cortes configurados
            </p>
          </div>
        </div>
        
        <!-- Indicadores -->
        <div class="card-category">
          <div class="category-header">
            <span class="category-name">Indicadores</span>
          </div>
          <div class="category-content">
            <p class="category-desc small-text-text">
              {datosSincronizacion.total_indicadores || 0} indicadores activos
            </p>
          </div>
        </div>
      {/if}
    </div>
  {/if}
  
  <!-- Acciones rápidas -->
  {#if !error}
    <div class="cfg-card mt-6">
      <div class="cfg-head">
        <h2 class="cfg-head-txt">Acciones Rápidas</h2>
      </div>
      <div class="cfg-body">
        <p class="text-caption text-text-muted mb-3">
          Realiza operaciones comunes en la configuración de evaluaciones:
        </p>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-2">
          <!-- Botón para importar malla curricular -->
          <button class="btn-mac btn-primary w-full md:w-auto">
            <svg class="nav-ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
              <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M10 3 7 12h3m5 0v5a2 2 0 0 0 2 2h-4"/>
            </svg>
            Importar Malla Curricular
          </button>
          
          <!-- Botón para configurar cortes -->
          <button class="btn-mac btn-info w-full md:w-auto">
            <svg class="nav-ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="9" cy="21" r="1"/>
              <circle cx="20" cy="21" r="1"/>
              <path d="M1 1l4 4M15 3l4 4M22 7l-3 9l-7-2l-7 2"/>
            </svg>
            Configurar Cortes
          </button>
        </div>
      </div>
    </div>
  {/if}
</div>

<!-- Estilos CSS -->
<style>
  .evaluaciones-page {
    .small-text-text {
      font-size: 0.75rem;
      color: var(--text-muted);
    }
    
    .small-caption {
      font-size: 0.85rem;
      color: var(--text-secondary);
    }
  }
  
  .grid {
    gap: 1rem;
  }
  
  @media (max-width: 768px) {
    .evaluaciones-page {
      padding: 1rem;
    }
    
    .grid {
      grid-template-columns: 1fr !important;
    }
  }
</style>