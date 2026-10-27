<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { bridge } from "../../../lib/bridge";
  import { t } from "../../../lib/i18n.svelte";
  
  // Estado
  let loading = $state(true);
  let error = $state<string | null>(null);
  let configActual = $state<any>(null);
  
  onMount(async () => {
    try {
      // Cargar multiplicadores actuales
      configActual = await bridge.invoke<Array<{id: string; multiplicador: number}>>('get_multiplicadores');
    } catch (e: any) {
      error = e.message || 'Error al cargar multiplicadores';
      console.error('[Multiplicadores] Error:', e);
    } finally {
      loading = false;
    }
  });
  
  onDestroy(() => {
    // Cleanup
  });

  function multiplicador(id: string, fallback: number) {
    const item = configActual?.find((entry: { id: string; multiplicador: number }) => entry.id === id);
    return Number(item?.multiplicador ?? fallback).toFixed(2);
  }
</script>

<!-- HTML Template -->
<div class="multiplicadores-page max-w-2xl mx-auto p-4">
  <header class="mb-8">
    <h1 class="text-2xl font-bold text-primary-color mb-2">
      {t('cfg.sec.multiplicadores')}
    </h1>
    <p class="text-text-secondary text-sm">
      {t('cfg.desc.multiplicadores')}
    </p>
  </header>
  
  {#if loading}
    <div class="alert alert-info mt-4">
      Cargando multiplicadores...
    </div>
  {:else if error}
    <div class="alert alert-danger mt-4">
      <p>Error: {error}</p>
      <p class="mt-2 small-text-text">
        Inténtalo de nuevo más tarde.
      </p>
    </div>
  {:else}
    <!-- Configuración actual -->
    <section class="cfg-card mb-6">
      <div class="cfg-head">
        <h2 class="cfg-head-txt">Configuración Actual</h2>
      </div>
      <div class="cfg-body">
        {#if configActual}
          <div class="grid grid-cols-1 md:grid-cols-4 gap-3">
            <!-- AA -->
            <div class="card-category small">
              <div class="category-header">
                <span class="category-name">AA</span>
                <span class="category-value">{multiplicador('AA', 1)}</span>
              </div>
              <p class="category-desc small-text-text">
                Aprendizaje Avanzado
              </p>
            </div>
            
            <!-- AS -->
            <div class="card-category small">
              <div class="category-header">
                <span class="category-name">AS</span>
                <span class="category-value">{multiplicador('AS', 0.85)}</span>
              </div>
              <p class="category-desc small-text-text">
                Aprendizaje Satisfactorio
              </p>
            </div>
            
            <!-- AF -->
            <div class="card-category small">
              <div class="category-header">
                <span class="category-name">AF</span>
                <span class="category-value">{multiplicador('AF', 0.65)}</span>
              </div>
              <p class="category-desc small-text-text">
                Aprendizaje Fundamental
              </p>
            </div>
            
            <!-- AI -->
            <div class="card-category small">
              <div class="category-header">
                <span class="category-name">AI</span>
                <span class="category-value">{multiplicador('AI', 0.4)}</span>
              </div>
              <p class="category-desc small-text-text">
                Aprendizaje Inicial
              </p>
            </div>
          </div>
        {/if}
      </div>
    </section>
    
    <!-- Información de uso -->
    <section class="cfg-card">
      <div class="cfg-head">
        <h2 class="cfg-head-txt">Información</h2>
      </div>
      <div class="cfg-body">
        <p class="text-caption text-text-muted mb-3">
          Los multiplicadores se utilizan para calcular la nota final cualitativa de cada indicador. Cada calificación tiene un peso diferente:
        </p>
        
        <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
          <div>
            <p class="font-medium">AA - Aprendizaje Avanzado</p>
            <p class="small-text-text">Multiplicador: 1.00</p>
            <p class="text-success small-text-text">Mayor impacto en la nota final</p>
          </div>
          <div>
            <p class="font-medium">AI - Aprendizaje Inicial</p>
            <p class="small-text-text">Multiplicador: 0.40</p>
            <p class="text-error small-text-text">Menor impacto en la nota final</p>
          </div>
        </div>
        
        <p class="mt-4 small-text-text">
          <strong>Fórmula:</strong> Nota Final = (Puntos Obtenidos × Multiplicador) / Total Posibles
        </p>
      </div>
    </section>
  {/if}
</div>

<!-- Estilos CSS -->
<style>
  .multiplicadores-page {
    .small-text-text {
      font-size: 0.75rem;
      color: var(--text-muted);
    }
  }
  
  .small {
    min-height: 80px;
  }
  
  .card-category.small {
    padding: 0.5rem;
  }
  
  .category-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding-bottom: 0.25rem;
    margin-bottom: 0.25rem;
    border-bottom: 1px solid var(--card-border);
  }
  
  .category-name {
    font-weight: 600;
    color: var(--text-primary);
    font-size: 0.85rem;
  }
  
  .category-value {
    color: var(--primary-color);
    font-weight: 700;
    font-size: 1.2rem;
  }
  
  .category-desc {
    font-size: 0.7rem;
    color: var(--text-muted);
  }
  
  .grid {
    gap: 1rem;
  }
  
  @media (max-width: 768px) {
    .multiplicadores-page {
      padding: 1rem;
    }
    
    .grid {
      grid-template-columns: 1fr !important;
    }
  }
</style>