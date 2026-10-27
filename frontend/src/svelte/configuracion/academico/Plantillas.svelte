<script lang="ts">
  import { onMount, onDestroy, tick, untrack } from "svelte";
  import { bridge } from "../lib/bridge";
  import { t } from "../lib/i18n.svelte";
  
  // Importar el constructor visual de plantillas (ya existe en globals)
  import PlantillasConfig from "../globales/PlantillasConfig.svelte";
  
  // Handler para obtener plantillas desde Go
  import { getInstrumentoPlantillasHandler } from "../lib/handlers";
  
  let isAndroid = /Android/i.test(navigator.userAgent);
  let isWindows = /Windows/i.test(navigator.userAgent);
  let isMobile = $state(window.innerWidth <= 768);
  let isAndroidMobile = $derived(isAndroid || (isMobile && !isWindows));
  
  // Estado de carga
  let loading = $state(true);
  let plantillas = $state<Array<{id: number; nombre: string; descripcion?: string}>>([]);
  let error = $state<string | null>(null);
  
  onMount(async () => {
    try {
      const result = await bridge.invoke<{plantillas: any}>('get_instrumento_plantillas', {});
      plantillas = result.plantillas || [];
    } catch (e: any) {
      error = e.message || 'Error al cargar plantillas';
      console.error('[Plantillas] Error:', e);
    } finally {
      loading = false;
    }
  });
  
  onDestroy(() => {
    // Cleanup si es necesario
  });
</script>

<!-- HTML Template -->
<div class="plantillas-page max-w-2xl mx-auto p-4">
  <header class="mb-6">
    <h1 class="text-2xl font-bold text-primary-color mb-2">
      {t('cfg.sec.plantillas')}
    </h1>
    <p class="text-text-secondary">
      {t('cfg.desc.plantillas')}
    </p>
  </header>
  
  {#if loading}
    <div class="alert alert-info mt-4">
      Cargando plantillas de evaluación...
    </div>
  {:else if error}
    <div class="alert alert-danger mt-4">
      <p>Error: {error}</p>
      <p class="mt-2 small-text-text">
        Inténtalo de nuevo o contacta soporte si el problema persiste.
      </p>
    </div>
  {:else if plantillas.length === 0}
    <div class="cfg-vacia mt-4">
      <div class="cat-vacia-ico">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="34" height="34">
          <path d="M3.5 10.6 12 4l8.5 6.6"/>
          <path d="M5.6 9.4V19a1.5 1.5 0 0 0 1.5 1.5h3.2v-5.2h3.4v5.2h3.2A1.5 1.5 0 0 0 18.4 19V9.3"/>
        </svg>
      </div>
      <p class="cat-vacia-txt">No hay plantillas registradas</p>
      <p class="cat-vacia-sub">
        Haz clic en "Crear plantilla" para agregar una nueva.
      </p>
    </div>
  {:else}
    <div class="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-3">
      {#each plantillas as planta (planta.id)}
        <div class="card-category">
          <div class="category-header">
            <span class="category-name">{planta.nombre}</span>
            {#if planta.descripcion}
              <span class="category-desc">{trunc(planta.descripcion, 50)}</span>
            {/if}
          </div>
          <div class="category-actions">
            <BotonMod 
              icono="plantillas" 
              @click={() => console.log('Abrir plantilla', planta.id)}
            >
              Ver
            </BotonMod>
          </div>
        </div>
      {/each}
    </div>
  {/if}
</div>

<!-- Estilos CSS -->
<style>
  .plantillas-page {
    .small-text-text {
      font-size: 0.75rem;
      color: var(--text-muted);
    }
  }
  
  .card-category {
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius);
    background: var(--card-bg);
    overflow: hidden;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  
  .card-category:hover {
    border-color: var(--border-hover);
    box-shadow: var(--shadow-sm);
  }
  
  .category-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0.75rem 1rem;
    border-bottom: 1px solid var(--card-border);
  }
  
  .category-name {
    font-weight: 600;
    color: var(--text-primary);
    font-size: 0.95rem;
  }
  
  .category-desc {
    font-size: 0.75rem;
    color: var(--text-muted);
    margin-top: 2px;
  }
  
  .category-actions {
    padding: 0.5rem 1rem;
    display: flex;
    gap: 0.5rem;
    justify-content: flex-end;
  }
  
  .alert {
    padding: 0.75rem 1rem;
    border-radius: var(--radius);
    margin: 1rem 0;
  }
  
  .alert-info {
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    color: var(--text-primary);
  }
  
  .alert-danger {
    background: var(--bg-error);
    border: 1px solid var(--danger);
    color: var(--danger);
  }
  
  .grid {
    gap: 1rem;
  }
  
  @media (max-width: 768px) {
    .grid {
      grid-template-columns: 1fr !important;
    }
  }
</style>