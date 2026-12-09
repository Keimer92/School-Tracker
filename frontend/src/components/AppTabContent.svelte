<script lang="ts">
  import type { Tab } from "../lib/types";
  import DashboardPage from "../svelte/DashboardPage.svelte";
  import AsistenciaMainPage from "../svelte/asistencia/AsistenciaMainPage.svelte";
  import NotasMainPage from "../svelte/notas/NotasMainPage.svelte";
  import EstudiantesPage from "../svelte/EstudiantesPage.svelte";
  import ConfiguracionPage from "../svelte/ConfiguracionPage.svelte";
  import SchoolYearBanner from "../svelte/SchoolYearBanner.svelte";

  export let activeTab: Tab;
  export let visitedTabs: Set<Tab>;
  export let handleTabChange: (tab: Tab) => void;
  export let asistenciaSubTabRequest: string | null;
  export let notasSubTabRequest: string | null;
  export let ajustesSeccion: string;
  export let solicitudSeccionAjustes: number = 0;
  export let android: boolean = false;
  /**
   * `true` cuando la navegación principal es la barra superior (móvil y
   * escritorio estrecho) y por lo tanto NO existe el acordeón de secciones del
   * `Sidebar`. Configuración tiene que mostrar su lista de secciones: sin ese
   * acordeón no habría forma de cambiar de una.
   */
  export let esBarraSuperior: boolean = false;
  export let themeMode: string;
  export let setThemeMode: (mode: string) => void;
</script>

<main class="main-content">
  <SchoolYearBanner />
  {#if visitedTabs.has("dashboard")}
    <div
      style="display: {activeTab === "dashboard" ? "block" : "none"}; width: 100%; flex: 1 1 auto; min-height: 0;"
    >
      <DashboardPage onNavigate={handleTabChange} />
    </div>
  {/if}
  {#if visitedTabs.has("asistencia")}
    <div
      style="display: {activeTab === "asistencia" ? "block" : "none"}; width: 100%; flex: 1 1 auto; min-height: 0;"
    >
      <AsistenciaMainPage
        pageActive={activeTab === "asistencia"}
        subTabRequest={asistenciaSubTabRequest}
      />
    </div>
  {/if}
  {#if visitedTabs.has("notas")}
    <div
      style="display: {activeTab === "notas" ? "block" : "none"}; width: 100%; flex: 1 1 auto; min-height: 0;"
    >
      <NotasMainPage
        pageActive={activeTab === "notas"}
        subTabRequest={notasSubTabRequest}
      />
    </div>
  {/if}
  {#if visitedTabs.has("estudiantes")}
    <div
      style="display: {activeTab === "estudiantes" ? "block" : "none"}; width: 100%; flex: 1 1 auto; min-height: 0;"
    >
      <EstudiantesPage />
    </div>
  {/if}
  {#if visitedTabs.has("ajustes")}
    <div
      style="display: {activeTab === "ajustes" ? "block" : "none"}; width: 100%; flex: 1 1 auto; min-height: 0;"
    >
      <ConfiguracionPage
        pageActive={activeTab === "ajustes"}
        bind:seccion={ajustesSeccion}
        sectionRequest={solicitudSeccionAjustes}
        directSection={android}
        sinSidebar={esBarraSuperior}
        {themeMode}
        {setThemeMode}
      />
    </div>
  {/if}
</main>