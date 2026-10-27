<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { bridge } from "../lib/bridge";
  import { t } from "../lib/i18n.svelte";
  import { ModoToggle } from "../ModoToggle.svelte";
  import { SelectMac } from "../SelectMac.svelte";
  
  // Estado local
  let themeMode = $state<'sistema' | 'claro' | 'oscuro'>('sistema');
  let isAndroid = /Android/i.test(navigator.userAgent);
  let isWindows = /Windows/i.test(navigator.userAgent);
  let isMobile = $state(window.innerWidth <= 768);
  let isAndroidMobile = $derived(isAndroid || (isMobile && !isWindows));
  
  // Cargar configuración actual desde Go
  onMount(async () => {
    try {
      const result = await bridge.invoke<'sistema' | 'claro' | 'oscuro'>('get_app_settings', { key: 'theme_mode' });
      if (result) themeMode = result;
    } catch (e: any) {
      console.error('[AppGeneral] Error cargando tema:', e);
      // Mantener default 'sistema'
    }
  });
  
  function setThemeMode(mode: 'sistema' | 'claro' | 'oscuro') {
    themeMode = mode;
    // Enviar a Go para guardar
    bridge.invoke('save_app_settings', { key: 'theme_mode', value: mode });
    // Forzar re-renderización
    // Svelte manejará esto reactivamente
  }
  
  onDestroy(() => {
    // Cleanup
  });
</script>

<!-- HTML Template -->
<div class="app-general-page max-w-2xl mx-auto p-4">
  <header class="mb-8">
    <h1 class="text-2xl font-bold text-primary-color mb-2">
      {t('cfg.sec.general')}
    </h1>
    <p class="text-text-secondary text-sm">
      {t('cfg.desc.general')}
    </p>
  </header>
  
  <section class="cfg-card mt-6">
    <div class="cfg-head">
      <h2 class="cfg-head-txt">Tema de la Aplicación</h2>
    </div>
    
    <div class="cfg-body mt-4">
      <ModoToggle 
        modoActual={themeMode} 
        setModo={setThemeMode}
        soloEscritorio={true}
      />
      
      <div class="mt-4">
        <p class="text-text-secondary small-text-text mb-2">
          El tema seleccionado se guardará en tu base de datos local.
        </p>
        <p class="text-caption text-text-muted">
          Si seleccionas "Según sistema", la app seguirá el tema del sistema operativo.
        </p>
      </div>
    </div>
  </section>
  
  {/* Sección de información adicional */}
  <section class="cfg-card mt-6">
    <div class="cfg-head">
      <h2 class="cfg-head-txt">Información</h2>
    </div>
    
    <div class="cfg-body">
      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div>
          <p class="text-caption text-text-muted">Versión</p>
          <p class="font-medium" id="app-version">Cargando...</p>
        </div>
        <div>
          <p class="text-caption text-text-muted">Plataforma</p>
          <p class="font-medium" id="app-platform">
            {isAndroid ? 'Android' : isWindows ? 'Windows' : 'Desktop'}
          </p>
        </div>
      </div>
    </div>
  </section>
</div>

<!-- Estilos CSS -->
<style>
  .app-general-page {
    .small-text-text {
      font-size: 0.75rem;
      color: var(--text-muted);
    }
    
    .caption {
      font-size: 0.85rem;
      color: var(--text-secondary);
    }
  }
  
  /* Responsive */
  @media (max-width: 768px) {
    .app-general-page {
      padding: 1rem;
    }
  }
</style>