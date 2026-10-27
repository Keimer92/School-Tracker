<script lang="ts">
  import { t } from "../../../lib/i18n.svelte";
  import ModoToggle from "../../ModoToggle.svelte";
  
  let { themeMode = 'sistema', setThemeMode = () => {} }: {
    themeMode?: string;
    setThemeMode?: (mode: string) => void;
  } = $props();
  let isAndroid = /Android/i.test(navigator.userAgent);
  let isWindows = /Windows/i.test(navigator.userAgent);
  function cambiarTema(mode: string) {
    if (mode !== 'sistema' && mode !== 'claro' && mode !== 'oscuro') return;
    setThemeMode(mode);
  }
  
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
        valor={themeMode}
        opciones={[
          { id: 'sistema', etiqueta: t('ajustes.tab.temaSistema') },
          { id: 'claro', etiqueta: t('ajustes.tab.temaClaro') },
          { id: 'oscuro', etiqueta: t('ajustes.tab.temaOscuro') },
        ]}
        onchange={cambiarTema}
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
  
  <!-- Sección de información adicional -->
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