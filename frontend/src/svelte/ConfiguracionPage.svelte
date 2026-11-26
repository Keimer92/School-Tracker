<script lang="ts">
  import { onMount, tick, untrack } from "svelte";
  import { bridge } from "../lib/bridge";
  import { registerBackHandler } from "../lib/androidBack";
  // OJO: `t()` de i18n. Nunca declarar una variable local llamada `t` en este
  // archivo: taparía la función y el error de runtime apuntaría a otra línea.
  import { t } from "../lib/i18n.svelte";
  import { getAppSettings, saveAppSettings, loadAppSettings, onAppSettingsChange } from "../lib/appSettings";
  import type { CategoryConfig, CategoryItem } from "./CategoryTabContent.svelte";
  import ColegioConfigModal from "./globales/ColegioConfigModal.svelte";
  import DataPage from "./ajustes/DataPage.svelte";
  import InfoPage from "./ajustes/InfoPage.svelte";
  import AdminAccounts from "./ajustes/AdminAccounts.svelte";
  import { getPerfilLocal, onCloudPerfilChange } from "../lib/cloudAuth";
  import {
    SETTINGS_SECTIONS,
    SETTINGS_GROUPS,
    SETTINGS_GROUP_LABEL_KEY,
    visibleSettingsSections,
    type SettingsGroup,
  } from "../lib/settingsSections";
  import AppGeneral from "./configuracion/app/AppGeneral.svelte";
  import SettingsCard from "./configuracion/SettingsCard.svelte";
  import AppAppearance from "./configuracion/app/AppAppearance.svelte";
  import AppColors from "./configuracion/app/AppColors.svelte";
  import AppLanguage from "./configuracion/app/AppLanguage.svelte";
  import AppNotifications from "./configuracion/app/AppNotifications.svelte";
  import AppLockSettings from "./configuracion/app/AppLockSettings.svelte";
  import EvaluacionesConfig from "./configuracion/academico/Evaluaciones.svelte";
  import NotasConfig from "./configuracion/academico/Notas.svelte";
  import PlantillasAcademicas from "./configuracion/academico/Plantillas.svelte";
  import AnoLectivoConfig from "./configuracion/catalogos/AnoLectivo.svelte";
  import ColegioConfig from "./configuracion/catalogos/Colegio.svelte";
  import type { Component } from "svelte";
  let { pageActive = true, seccion = $bindable('evaluaciones'), sectionRequest = 0, directSection = false, sinSidebar = false, themeMode = 'sistema', setThemeMode = () => {} }: {
    pageActive?: boolean;
    seccion?: string;
    sectionRequest?: number;
    /** Android abre el contenido pedido sin interponer la lista de secciones. */
    directSection?: boolean;
    /** Ver `AppTabContent`: no hay acordeón de secciones en el `Sidebar`. */
    sinSidebar?: boolean;
    themeMode?: string;
    setThemeMode?: (v: string) => void;
  } = $props();

  const isAndroid = /Android/i.test(navigator.userAgent);
  const isWindows = /Windows/i.test(navigator.userAgent);
  const isMobile = $state(window.innerWidth <= 768);
  const isAndroidMobile = $derived(isAndroid || (isMobile && !isWindows));

  /**
   * Cuándo se muestra la LISTA de secciones en vez de abrir una directo.
   *
   * En Android siempre. En escritorio la lista estaba reservada al acordeón ⚙️
   * del `Sidebar`, pero ese sidebar no se monta cuando la navegación es la barra
   * superior (móvil y ventana estrecha, ≤1024px): ahí abrir una sección suelta
   * dejaba al usuario sin ninguna forma de cambiar de página. Por eso manda
   * `sinSidebar` (viene de `esBarraSuperior` en `App.svelte`, que sí responde al
   * resize) y no el `isMobile` de arriba, que se calcula una sola vez y queda
   * viejo al achicar la ventana.
   */
  const modoLista = $derived(isAndroidMobile || sinSidebar);

  const CATEGORIES: CategoryConfig[] = [
    // Año Lectivo: el toggle solo aparece si hay más de un año, y el activo
    // queda obligado a ser el MAYOR año calendario (ver handleSetActive).
    { title: "Año Lectivo", table: "ano_lectivo", endpoints: { get: "get_anos", add: "add_ano", update: "update_ano", delete: "delete_ano", setActive: "set_active_ano" }, ocultarToggleSiUnico: true },
    // Colegio SIN `setActive`: ya no existe un colegio "predeterminado".
    // Asistencia se autoelige por días hábiles (`get_recommended_colegio`, que
    // ya desempata alfabéticamente) y el resto de páginas toman el primero
    // alfabético. Por eso `colegio.activo` quedasiempre en 0.
    //
    // Asignaturas, grados y secciones ya NO son secciones propias: su catálogo
    // (global) se gestiona desde el ⚙️ de cada colegio, en
    // `ColegioConfigModal`, que además asigna/activa por colegio.
    { title: "Colegio", table: "colegio", endpoints: { get: "get_colegios", add: "add_colegio", update: "update_colegio", delete: "delete_colegio", updateOrder: "update_colegio_order" } },
  ];

  /* ------------------------------------------------------------------ *
   * Iconos propios de esta página (nada de emojis). Los glifos de las
   * SECCIONES ya no viven acá: vienen de `lib/settingsSections.ts` para que
   * esta lista y el acordeón ⚙️ del sidebar dibujen el mismo trazo.
   * ------------------------------------------------------------------ */
  const SVG = (paths: string, size = 20) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO = {
    calendario: SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>'),
    chevron: SVG('<path d="m9 6 6 6-6 6"/>', 16),
  };

  interface Seccion {
    id: string; label: string; icono: string; color: string; grupo: SettingsGroup;
    cat?: CategoryConfig; modulo: Component<any>; contador?: string;
  }
  // Los grupos son claves de dominio (se usan para agrupar `s.grupo`); la
  // etiqueta visible va aparte en GRUPO_LABEL para poder traducirla.
  const GRUPOS = SETTINGS_GROUPS;

  /** Etiqueta visible de cada grupo (GRUPOS conserva la clave de dominio). */
  const GRUPO_LABEL = $derived(
    Object.fromEntries(SETTINGS_GROUPS.map((g) => [g, t(SETTINGS_GROUP_LABEL_KEY[g])]))
  );

  // Cloud role of the signed-in profile (localStorage). Re-read every time the
  // page becomes active, so a login/logout updates the rail without a reload.
  let esAdmin = $state(getPerfilLocal()?.rol === 'admin');
  $effect(() => {
    if (pageActive) esAdmin = getPerfilLocal()?.rol === 'admin';
  });

  /**
   * El contenido de cada sección. Vive acá (y no en el módulo compartido) porque
   * importar los componentes fuera de esta página arrastraría todo el árbol de
   * Ajustes —y con él jsPDF/Exceljs— al chunk del `Sidebar`.
   */
  const MODULOS: Record<string, Component<any>> = {
    general: AppGeneral,
    apariencia: AppAppearance,
    colores: AppColors,
    notificaciones: AppNotifications,
    idioma: AppLanguage,
    bloqueo: AppLockSettings,
    evaluaciones: EvaluacionesConfig,
    notas: NotasConfig,
    plantillas: PlantillasAcademicas,
    'ano-lectivo': AnoLectivoConfig,
    colegios: ColegioConfig,
    datos: DataPage,
    'admin-accounts': AdminAccounts,
    info: InfoPage,
  };

  /**
   * Lista visible de secciones, derivada de `SETTINGS_SECTIONS`: el acordeón ⚙️
   * del `Sidebar` usa la misma lista y el mismo filtro. Antes cada pantalla
   * tenía la suya y se desincronizaron (el sidebar mostraba "General" en Android,
   * donde es de escritorio, y nunca mostró Apariencia/Colores/Idioma/Bloqueo).
   *
   * `$derived` y no `const`: las etiquetas siguen el idioma. `icono` guarda el
   * SVG ya dibujado (el glifo viene del módulo compartido), así que el ítem del
   * sidebar y el de esta lista son el mismo trazo.
   */
  const SECCIONES = $derived<Seccion[]>(
    visibleSettingsSections(SETTINGS_SECTIONS, { android: isAndroid, admin: esAdmin }).map((s) => ({
      id: s.id,
      label: t(s.labelKey),
      icono: SVG(s.icon),
      color: s.color,
      grupo: s.group,
      modulo: MODULOS[s.id],
      cat: s.catalog === undefined ? undefined : CATEGORIES.find((c) => c.table === s.catalog),
      contador: s.counter,
    }))
  );

  /** Sección que se abre siempre que se entra a Configuración. */
  const SECCION_POR_DEFECTO = 'evaluaciones';
  // En escritorio se abre directamente la sección pedida (por defecto Evaluaciones):
  // el rail es navegación secundaria, no una pantalla de bienvenida.
  // Se guarda SOLO la id y `activa` se deriva de SECCIONES: con el objeto
  // guardado, la etiqueta se quedaría con la traducción vieja al cambiar idioma.
  let activaId = $state<string | null>(modoLista ? null : SECCION_POR_DEFECTO);
  const activa = $derived(activaId ? SECCIONES.find(s => s.id === activaId) ?? null : null);

  // Modal de configuracion del catalogo (⚙️ de cada Colegio).
  let colegioConfig = $state<{ id: number; nombre: string; cualitativo?: boolean } | null>(null);
  let contadores = $state<Record<string, number>>({});
  const contadoresCargados = new Set<string>();

  // ── Posición del scroll al volver a la lista (Android) ──
  // En Android la lista de secciones NO es el elemento que scrollea: el scroll
  // vive en un ancestro de la app. Al entrar a una sección la lista se
  // desmonta y al volver se reconstruye desde 0, así que sin esto siempre
  // aparecía en el principio (hay que hacer scroll de nuevo para llegar a
  // secciones como "Info", que están al final).
  let listaRef = $state<HTMLDivElement | null>(null);
  let scrollGuardado = 0;

  /** Sube por el árbol hasta el primer ancestro que realmente scrollea. */
  function scrollerDe(el: HTMLElement | null): HTMLElement | null {
    let p = el?.parentElement ?? null;
    while (p) {
      const st = getComputedStyle(p);
      if (/(auto|scroll)/.test(st.overflowY) && p.scrollHeight > p.clientHeight + 1) return p;
      p = p.parentElement;
    }
    return null;
  }

  function abrir(s: Seccion) {
    // Se guarda la posición ANTES de que la lista se desmonte.
    const sc = scrollerDe(listaRef);
    if (sc) scrollGuardado = sc.scrollTop;
    activaId = s.id;
    seccion = s.id;
    if (s.contador && !contadoresCargados.has(s.id)) cargarContador(s);
    // El scroller es un ANCESTRO de la lista (el scroll no vive en la lista),
    // así que al desmontarla conserva su `scrollTop`. Sin volver arriba, la
    // sección entraba "empezando" por donde estaba la lista: General abría en
    // "Personalización de tabla de notas" y no en Apariencia/Tema. Se resetea
    // cuando el contenido nuevo ya está montado (`tick`).
    if (sc) void tick().then(() => { sc.scrollTop = 0; });
  }
  function cerrar() { activaId = null; }

  /**
   * Al volver a la lista se restaura el scroll. Necesita `tick()` porque la lista
   * recién se monta en ese cambio: si se asignara el `scrollTop` de inmediato,
   * el elemento todavía no existiría y el valor se perdería.
   */
  $effect(() => {
    if (activa) return;                 // solo cuando se vuelve a la lista
    const guardado = scrollGuardado;
    if (guardado <= 0) return;
    untrack(() => {
      void tick().then(() => {
        const sc = scrollerDe(listaRef);
        if (sc) sc.scrollTop = guardado;
      });
    });
  });

  async function cargarContador(s: Seccion) {
    if (!s.contador) return;
    contadoresCargados.add(s.id);
    try {
      const items = await bridge.invoke<CategoryItem[]>(s.contador);
      contadores = { ...contadores, [s.id]: Array.isArray(items) ? items.length : 0 };
    } catch {
      contadores = { ...contadores, [s.id]: 0 };
    }
  }

  /**
   * Carga los contadores de TODAS las secciones del catálogo de una sola vez.
   * Antes cada contador se pedía al abrir su sección, así que el número del rail
   * aparecía recién después de entrar a la página y las demás entradas quedaban
   * sin conteo. Con esto el número está siempre visible.
   *
   * `forzar` vuelve a pedir todos los contadores, para que no queden desfasados
   * después de agregar o borrar ítems en otra sección.
   */
  async function cargarTodosLosContadores(forzar = false) {
    for (const s of SECCIONES) {
      if (!s.contador) continue;
      if (!forzar && contadoresCargados.has(s.id)) continue;
      await cargarContador(s);
    }
  }

  function abrirPorId(id: string) {
    const s = SECCIONES.find(x => x.id === id);
    if (s) abrir(s);
  }

  // Al volver a la página: en Android se muestra la lista; en escritorio se
  // respeta la sección pedida por deep-link. Los contadores se recalculan porque
  // mientras la app estuvo en otra pestaña se pudieron agregar o borrar ítems.
  let fueVisible = pageActive;
  $effect(() => {
    const ahora = pageActive;
    const previo = fueVisible;
    fueVisible = ahora;
    if (!ahora || previo) return;
    if (modoLista && !directSection) {
      activaId = null;
    } else {
      abrirPorId(seccion);
    }
    void cargarTodosLosContadores(true);
  });

  let solicitudProcesada = 0;
  $effect(() => {
    const solicitud = sectionRequest;
    if (!pageActive || solicitud === 0 || solicitud === solicitudProcesada) return;
    const destino = SECCIONES.find((section) => section.id === seccion);
    if (!destino) return;
    solicitudProcesada = solicitud;
    abrir(destino);
  });

  // Deep-link: cualquier página puede pedir una sección concreta.
  $effect(() => {
    if (!pageActive) return;
    const off = bridge.on('open-ajustes', (payload: any) => {
      const id = payload?.section;
      if (id) abrirPorId(id);
    });
    return () => { off.then(f => f()); };
  });

  // Back de Android: cierra primero el modal abierto y, si no hay, vuelve a la lista.
  $effect(() => {
    if (!isAndroidMobile || !pageActive) return;
    // Un modal abierto tiene prioridad (pila LIFO): el back lo cierra a el, no la sección.
    if (colegioConfig) {
      return registerBackHandler(() => { colegioConfig = null; return true; });
    }
    if (!activa || directSection) return;
    return registerBackHandler(() => { cerrar(); return true; });
  });

  // Estado del toggle "Mostrar selector de Año Lectivo" en otras páginas.
  let showAnoDropdown = $state(true);
  // Modo de ingreso de notas en la tabla de Notas de escritorio: con el mouse
  // (clic izq/der/central) o escribiendo A/S/F/I. Vive en General.
  let notasInputMode = $state<'mouse' | 'teclado'>('mouse');

  onMount(() => {
    // El toggle del selector de año vive en AjustesGlobales, pero lo muestra
    // este shell (sección Año Lectivo): hay que suscribirse a los ajustes.
    // Lo mismo para el modo de ingreso de notas (sección General).
    loadAppSettings().then(s => {
      showAnoDropdown = s.showAnoDropdown;
      notasInputMode = s.notasInputMode ?? 'mouse';
    });
    const unsub = onAppSettingsChange(s => {
      showAnoDropdown = s.showAnoDropdown;
      notasInputMode = s.notasInputMode ?? 'mouse';
    });
    // Keep the admin-only sections in sync with cloud login/logout mid-session.
    const offPerfil = onCloudPerfilChange(() => { esAdmin = getPerfilLocal()?.rol === 'admin'; });
    // Contadores de TODAS las secciones de una vez, para que el número del rail
    // esté siempre visible y no solo en la sección abierta.
    void cargarTodosLosContadores();
    return () => { unsub(); offPerfil(); };
  });

  function toggleAnoDropdown() {
    showAnoDropdown = !showAnoDropdown;
    void saveAppSettings({ ...getAppSettings(), showAnoDropdown });
  }

  function setNotasInputMode(modo: 'mouse' | 'teclado') {
    if (modo === notasInputMode) return;
    notasInputMode = modo;
    void saveAppSettings({ ...getAppSettings(), notasInputMode: modo });
  }
</script>

{#snippet anoLectivoHeader()}
  <div class="cfg-nota">
    <span class="cfg-nota-ico" aria-hidden="true">{@html ICONO.calendario}</span>
    <span class="cfg-nota-txt">
      {t('cfg.anio.p1')}<strong>{t('cfg.anio.p2')}</strong>{t('cfg.anio.p3')}
    </span>
  </div>
  <div class="cfg-nota">
    <span class="cfg-nota-ico" aria-hidden="true">{@html ICONO.calendario}</span>
    <span class="cfg-nota-txt">{t('cfg.anio.periodo.nota')}</span>
  </div>
  <div class="cfg-fila">
    <div class="cfg-fila-txt">
      <span class="cfg-fila-titulo">{t('cfg.anio.selector')}</span>
      <span class="cfg-fila-desc">{t('cfg.anio.selectorDesc')}</span>
    </div>
    <label class="switch" title={showAnoDropdown ? t('cfg.anio.ocultar') : t('cfg.anio.mostrar')}>
      <input type="checkbox" checked={showAnoDropdown} onchange={toggleAnoDropdown} />
      <span class="slider round"></span>
    </label>
  </div>
{/snippet}

<!-- Modo de ingreso de notas (sección General). Se define acá y se pasa a
     AppGeneral como tarjeta extra: la UI vive en este archivo, pero aparece
     dentro de General. -->
{#snippet notasInputCard()}
  <SettingsCard
    title={t('cfg.notasInput.titulo')}
    description={t('cfg.notasInput.desc')}
    accent="var(--warning)"
    icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="6.5" y="2.5" width="11" height="19" rx="5.5"/><path d="M12 2.5v6"/><rect x="2.5" y="6" width="19" height="12" rx="2.5"/><path d="M6.5 10h.01M10 10h.01M13.5 10h.01M17 10h.01M6.5 14h.01M17 14h.01M9.5 14h5"/></svg>'
  >
    <div class="notas-input-modes" role="group" aria-label={t('cfg.notasInput.titulo')}>
      <button
        type="button"
        class="notas-input-mode"
        class:activo={notasInputMode === 'mouse'}
        aria-pressed={notasInputMode === 'mouse'}
        onclick={() => setNotasInputMode('mouse')}
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="17" height="17" aria-hidden="true"><rect x="6.5" y="2.5" width="11" height="19" rx="5.5"/><path d="M12 2.5v6"/></svg>
        <span>{t('cfg.notasInput.mouse')}</span>
      </button>
      <button
        type="button"
        class="notas-input-mode"
        class:activo={notasInputMode === 'teclado'}
        aria-pressed={notasInputMode === 'teclado'}
        onclick={() => setNotasInputMode('teclado')}
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="17" height="17" aria-hidden="true"><rect x="2.5" y="6" width="19" height="12" rx="2.5"/><path d="M6.5 10h.01M10 10h.01M13.5 10h.01M17 10h.01M6.5 14h.01M17 14h.01M9.5 14h5"/></svg>
        <span>{t('cfg.notasInput.teclado')}</span>
      </button>
    </div>
    <p class="notas-input-hint">
      {t(notasInputMode === 'mouse' ? 'cfg.notasInput.hintMouse' : 'cfg.notasInput.hintTeclado')}
    </p>
  </SettingsCard>
{/snippet}

{#snippet contenidoSeccion()}
  {#if !activa}
    <!-- `activa` es null en la lista raíz: acá no se renderiza nada. El guard
         además le permite a TS estrechar el tipo dentro del snippet. -->
  {:else if activa.modulo === AppGeneral}
    <AppGeneral {themeMode} {setThemeMode} extraCard={notasInputCard} />
  {:else if activa.cat}
    {@const ModuloCatalogo = activa.modulo}
    <ModuloCatalogo
      config={activa.cat}
      accentColor={activa.color}
      onConfigClick={(item: CategoryItem) => {
        if (activa?.id === 'colegios') colegioConfig = item;
      }}
      headerExtra={activa.id === 'ano-lectivo' ? anoLectivoHeader : undefined}
    />
  {:else}
    {@const Modulo = activa.modulo}
    {#if activa.modulo === AppAppearance}
      <Modulo {themeMode} {setThemeMode} />
    {:else}
      <Modulo />
    {/if}
  {/if}
{/snippet}

{#if modoLista && !directSection}
  <div class="page-container">
    {#if !activa}
      <div class="cfg-lista" style="padding:0.5rem 0.75rem;" bind:this={listaRef}>
        <h1 class="cfg-titulo">{t('cfg.titulo')}</h1>
        <div style="display:flex;flex-direction:column;gap:0.75rem;">
          {#each GRUPOS as grupo (grupo)}
            {@const delGrupo = SECCIONES.filter(s => s.grupo === grupo)}
            {#if delGrupo.length > 0}
              <div class="cfg-grupo">{GRUPO_LABEL[grupo]}</div>
              {#each delGrupo as s (s.id)}
                <button onclick={() => abrir(s)} class="cfg-item">
                  <span class="cfg-item-ico" aria-hidden="true">{@html s.icono}</span>
                  <span class="cfg-item-txt">{s.label}</span>
                  {#if contadores[s.id] !== undefined}<span class="cfg-item-count">{contadores[s.id]}</span>{/if}
                  <span class="cfg-item-chev" aria-hidden="true">{@html ICONO.chevron}</span>
                </button>
              {/each}
            {/if}
          {/each}
        </div>
      </div>
    {:else if modoLista && directSection}
      <div class="page-container">
        {#if activa}
          <div class="cfg-directo">
            {@render contenidoSeccion()}
          </div>
        {:else}
          <div class="cont-placeholder">{t('cfg.placeholder')}</div>
        {/if}
      </div>
    {:else}
      <div style="padding:0;width:100%;">
        <!--
          El botón Volver es necesario en el escritorio estrecho: ahí no hay
          back de Android ni acordeón del sidebar, así que sin él la sección
          abierta era una trampa (de ahí el "no me deja ver las otras páginas").
        -->
        <button type="button" class="cfg-volver" onclick={cerrar}>
          <span class="cfg-volver-ico" aria-hidden="true">{@html ICONO.chevron}</span>
          <span>{t('comun.volver')}</span>
        </button>
        {@render contenidoSeccion()}
      </div>
    {/if}
  </div>
{:else}
  <!--
    ESCRITORIO CON SIDEBAR: el rail de secciones vive AQUÍ, dentro de la página.

    El sidebar dejó de ser un acordeón: Configuración es ahora un ítem plano
    como Dashboard/Asistencia/Notas. Por eso la navegación entre secciones (que
    antes estaba en el ⚙️ desplegable) tiene que estar en esta columna lateral;
    si no, al entrar solo se veía la sección por defecto y no había forma de
    llegar a las demás. En Android / barra superior (`modoLista`) se usa la
    lista centrada de arriba en su lugar.
  -->
  <div class="aj-gen">
    {#if !modoLista}
      <aside class="cfg-rail" aria-label={t('cfg.titulo')}>
        <div class="cfg-rail-titulo">{t('cfg.titulo')}</div>
        {#each GRUPOS as grupo (grupo)}
          {@const delGrupo = SECCIONES.filter(s => s.grupo === grupo)}
          {#if delGrupo.length > 0}
            <div class="cfg-rail-grupo">{GRUPO_LABEL[grupo]}</div>
            {#each delGrupo as s (s.id)}
              <button
                type="button"
                class="cfg-rail-item"
                class:activo={activaId === s.id}
                aria-current={activaId === s.id ? 'page' : undefined}
                onclick={() => abrir(s)}
                title={s.label}
              >
                <span class="cfg-rail-ico" style="color:{s.color}" aria-hidden="true">{@html s.icono}</span>
                <span class="cfg-rail-txt">{s.label}</span>
                {#if contadores[s.id] !== undefined}<span class="cfg-rail-count">{contadores[s.id]}</span>{/if}
              </button>
            {/each}
          {/if}
        {/each}
      </aside>
    {/if}
    <section class="contenido">
      {#if activa}
        <div class="cont-body">
          {@render contenidoSeccion()}
        </div>
      {:else}
        <div class="cont-placeholder">{t('cfg.placeholder')}</div>
      {/if}
    </section>
  </div>
{/if}

<!-- Modal de configuración del catálogo. Se monta FUERA del condicional de
     plataforma para que funcione igual en Android y escritorio; se auto-oculta
     cuando su prop es `null`. -->
<ColegioConfigModal colegio={colegioConfig} onClose={() => colegioConfig = null} />

<style>
  /* =====================================================================
     Configuración · estética macOS
     Tarjetas translúcidas con borde de 1px, radios del sistema (7 / 12 /
     18) y el acento del sistema como único color.
     ===================================================================== */
  .aj-gen{display:flex;height:100%;min-height:0;width:100%;overflow:hidden}
  .contenido{flex:1;min-width:0;height:100%;overflow-y:auto;padding:1.5rem 1.75rem 3rem}

  /* Rail lateral de secciones (escritorio con sidebar). Reemplaza al acordeón
     ⚙️ que había en el sidebar; ahora la navegación vive dentro de la página. */
  .cfg-rail {
    width: 232px;
    flex: 0 0 232px;
    height: 100%;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: 1.1rem 0.6rem 2rem;
    border-right: 1px solid var(--border);
    background: color-mix(in srgb, var(--bg-elevated) 55%, var(--bg-secondary));
  }
  .cfg-rail-titulo {
    font-size: 1.15rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
    padding: 0 0.6rem 0.9rem;
  }
  .cfg-rail-grupo {
    font-size: 0.65rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--text-muted);
    padding: 0.85rem 0.6rem 0.3rem;
  }
  .cfg-rail-item {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    padding: 0.5rem 0.6rem;
    margin: 1px 0;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.82rem;
    font-weight: 500;
    text-align: left;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
    transition: background 0.12s ease, color 0.12s ease, border-color 0.12s ease;
  }
  .cfg-rail-item:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }
  .cfg-rail-item.activo {
    background: color-mix(in srgb, var(--primary-color) 14%, transparent);
    border-color: color-mix(in srgb, var(--primary-color) 28%, transparent);
    color: var(--primary-color);
    font-weight: 600;
  }
  .cfg-rail-ico {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 20px;
    height: 20px;
    flex-shrink: 0;
  }
  .cfg-rail-ico :global(svg) { width: 18px; height: 18px; }
  .cfg-rail-txt { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .cfg-rail-count {
    font-size: 0.7rem;
    font-weight: 700;
    color: var(--primary-color);
  }

  /* ------------------------------------------------- volver a la lista */
  /* Fantasma, sin fondo ni borde: es navegación secundaria, no la acción de la
     página (que es la que merece `.btn-mac`). */
  .cfg-volver {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    margin: 0 0 0.6rem;
    padding: 0.4rem 0.75rem 0.4rem 0.55rem;
    border: 0;
    border-radius: 999px;
    background: transparent;
    color: var(--primary-color);
    font-family: inherit;
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
    transition: background 0.15s ease;
  }
  .cfg-volver:hover { background: var(--bg-hover); }
  /* El chevron del mapa de iconos apunta a la derecha; acá se lee "para atrás".
     Transform estático: lo prohibido es el transform en `:hover`. */
  .cfg-volver-ico { display: inline-flex; transform: rotate(180deg); }

  /* --------------------------------- lista de secciones (móvil y escritorio estrecho) */
  /* En la ventana estrecha de escritorio (769–1024px) la lista es la misma del
     teléfono, pero 900px de ancho para unas pocas filas se lee dispersa: se
     topea y se centra. En el teléfono el tope nunca aplica. */
  .cfg-lista { width: 100%; max-width: 560px; margin-inline: auto; }
  .cfg-titulo {
    font-size: 1.5rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
    margin: 0 0 1.5rem;
    text-align: center;
  }
  .cfg-grupo {
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    color: var(--text-muted);
    padding: 0.35rem 0.25rem 0.1rem;
  }
  .cfg-item {
    display: flex;
    align-items: center;
    gap: 0.85rem;
    width: 100%;
    padding: 0.85rem 1rem;
    background: color-mix(in srgb, var(--bg-elevated) 72%, var(--bg-secondary));
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    color: var(--text-primary);
    font-family: inherit;
    cursor: pointer;
    text-align: left;
    transition: border-color 0.15s ease, box-shadow 0.15s ease, background 0.15s ease;
  }
  .cfg-item:hover {
    border-color: var(--card-hover-border);
    box-shadow: var(--shadow-lg);
  }
  .cfg-item-ico {
    width: 34px;
    height: 34px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: var(--primary-light);
    color: var(--primary-color);
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .cfg-item-txt { flex: 1; min-width: 0; font-size: 0.95rem; font-weight: 600; color: var(--text-primary); }
  .cfg-item-count { font-size: 0.75rem; font-weight: 700; color: var(--primary-color); }
  .cfg-item-chev { display: flex; color: var(--text-muted); }

  .cont-body{min-width:0}
  .cont-placeholder{color:var(--text-muted);font-size:0.9rem;padding:3rem 0;text-align:center}

  /* ------------------------------------------- nota del Año Lectivo */
  .cfg-nota {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.75rem 1rem;
    background: var(--card-bg);
    border: 1px solid var(--card-border);
    border-radius: var(--radius);
  }
  .cfg-nota-ico { display: flex; color: var(--primary-color); flex-shrink: 0; }
  .cfg-nota-txt { font-size: 0.75rem; color: var(--text-secondary); line-height: 1.4; }
  .cfg-nota-txt strong { color: var(--text-primary); }
  .cfg-fila {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.75rem 1rem;
    background: var(--card-bg);
    border: 1px solid var(--card-border);
    border-radius: var(--radius);
    margin-top: 0.5rem;
  }
  .cfg-fila-txt { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .cfg-fila-titulo { font-size: 0.8rem; color: var(--text-primary); font-weight: 600; }
  .cfg-fila-desc { font-size: 0.7rem; color: var(--text-muted); }

  /* ------------------------------------------- modo de ingreso de notas */
  .notas-input-modes {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }
  .notas-input-mode {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.45rem;
    min-width: 120px;
    flex: 1 1 120px;
    padding: 0.6rem 0.9rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-secondary);
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.82rem;
    font-weight: 600;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
    transition: border-color 0.15s ease, background 0.15s ease, color 0.15s ease;
  }
  .notas-input-mode:hover {
    border-color: var(--card-hover-border);
    color: var(--text-primary);
  }
  .notas-input-mode.activo {
    border-color: var(--primary-color);
    background: color-mix(in srgb, var(--primary-color) 14%, transparent);
    color: var(--primary-color);
  }
  .notas-input-hint {
    margin: 0.7rem 0 0;
    font-size: 0.72rem;
    color: var(--text-muted);
    line-height: 1.4;
  }

</style>
