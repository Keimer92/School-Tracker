<script lang="ts">
    import { onMount, onDestroy, tick, untrack } from "svelte";
  import { bridge } from "../lib/bridge";
  import { t } from "../lib/i18n.svelte";
  import { getPerfilLocal, onCloudPerfilChange } from "../lib/cloudAuth";
  import appIcon from '../assets/app-icon.png';
  import CloudCards from './CloudCards.svelte';

  const isAndroid = /Android/i.test(navigator.userAgent);
  const isWindows = /Windows/i.test(navigator.userAgent);
  let sidebarWidth = $state(Math.min(Math.max(220, Math.floor(Number(window.innerWidth) * 0.16)), 260));

  // Nube y Cuenta ya no son tabs ni secciones: la nube se abre en modales desde
  // las cards de abajo y la página de Cuenta se eliminó.
  type Tab = "dashboard" | "notas" | "estudiantes" | "ajustes" | "asistencia";

  /**
   * `isMobile` VIENE como prop (`App.svelte` lo pasa como `isMobile || isNarrow`).
   *
   * Antes NO se sacaba de `$props()`: el template usaba una `const` local
   * (`window.innerWidth <= 768`) evaluada UNA sola vez al cargar, así que el
   * sidebar NUNCA se volvía drawer. Con el CSS de 769-1024 px el `.app-layout`
   * pasa a ser una columna flex y el sidebar, sin la clase `drawer`, quedaba
   * como un item a ancho completo: se veía SOLO el sidebar y el contenido
   * quedaba empujado hacia abajo.
   */
  let { activeTab, drawerOpen, isMobile, onTabChange, toggleDrawer, onDrawerClose } = $props<{
    activeTab: Tab;
    drawerOpen: boolean;
    isMobile: boolean;
    onTabChange: (tab: Tab) => void;
    toggleDrawer: () => void;
    onDrawerClose: () => void;
  }>();

  /**
   * Settings accordion (desktop).
   *
   * Replaces the rail that used to live inside ConfiguracionPage. The rail took
   * a fixed 64/252 px column and competed with the content; now the sidebar gear
   * button unfolds the list and takes no space while closed.
   *
   * On desktop the list always opens as a side submenu to the right, measured
   * and clamped to the window so every section stays visible on short screens
   * (1366x768 included). Picking any section navigates and closes the submenu
   * right away, so it never stays pinned over the content.
   */
  let ajustesAbierto = $state(false);

  // The list is an absolute popover anchored to the settings button. Measuring
  // the real room around the button lets the desktop variant clamp itself to
  // the window (and scroll inside when the window is shorter than the list)
  // instead of pushing the last entries below the viewport.
  let botonAjustesEl: HTMLButtonElement | null = $state(null);
  let listaAjustesEl: HTMLDivElement | null = $state(null);
  let listaModo = $state<"abajo" | "arriba" | "lateral">("abajo");
  let listaTop = $state<number | null>(null);
  let listaMaxAlto = $state<number | null>(null);

  function ajustarListaAjustes() {
    if (!botonAjustesEl || !listaAjustesEl) return;
    const wrap = botonAjustesEl.parentElement;
    if (!wrap) return;
    const rect = botonAjustesEl.getBoundingClientRect();
    const wrapRect = wrap.getBoundingClientRect();
    const margen = 10;
    const alto = listaAjustesEl.scrollHeight + 2;
    const espacioAbajo = window.innerHeight - rect.bottom - margen;
    const espacioArriba = rect.top - margen;

    // Desktop always unfolds to the right of the sidebar. The clamp keeps the
    // whole list inside the window even when the button sits near the edge.
    if (!isMobile) {
      listaModo = "lateral";
      listaMaxAlto = Math.max(150, Math.min(alto, window.innerHeight - margen * 2));
      const topViewport = Math.min(
        Math.max(margen, rect.top),
        window.innerHeight - listaMaxAlto - margen
      );
      listaTop = Math.round(topViewport - wrapRect.top);
      return;
    }

    // Drawer (mobile): open below the button, flip above when that side is
    // roomier, and let it scroll inside when neither side fits.
    if (alto <= espacioAbajo || alto <= espacioArriba) {
      listaModo = alto <= espacioAbajo ? "abajo" : "arriba";
      listaMaxAlto = alto;
      listaTop = null;
      return;
    }
    const arriba = espacioArriba > espacioAbajo;
    listaModo = arriba ? "arriba" : "abajo";
    listaMaxAlto = Math.max(150, Math.floor(arriba ? espacioArriba : espacioAbajo));
    listaTop = null;
  }

  $effect(() => {
    if (ajustesAbierto) tick().then(ajustarListaAjustes);
  });

  onMount(() => {
    const alRedimensionar = () => {
      if (ajustesAbierto) ajustarListaAjustes();
    };
    window.addEventListener("resize", alRedimensionar);
    return () => window.removeEventListener("resize", alRedimensionar);
  });

  // Retardo de cierre del popover de Configuración (hover-out delay): permite
  // atravesar el gap entre el botón y la lista sin que se cierre.
  let cierreAjustesTimer: ReturnType<typeof setTimeout> | null = null;
  function programarCierreAjustes() {
    if (cierreAjustesTimer) clearTimeout(cierreAjustesTimer);
    cierreAjustesTimer = setTimeout(() => {
      if (PUEDE_HOVER) ajustesAbierto = false;
      cierreAjustesTimer = null;
    }, 220);
  }
  function cancelarCierreAjustes() {
    if (cierreAjustesTimer) { clearTimeout(cierreAjustesTimer); cierreAjustesTimer = null; }
  }
  let ultimaSeccionSeleccionada: string | null = $state(null);

  /**
   * Iconos SVG de las secciones de Configuración.
   *
   * Nada de emojis: cada sección tiene un glifo de trazo (`stroke`, `currentColor`)
   * con la misma caja de 24×24, para que la columna del desplegable quede
   * alineada. Se renderizan con `{@html}` porque vienen de datos.
   */
  const SVG = (paths: string) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="17" height="17" aria-hidden="true">${paths}</svg>`;

  const ICONO_SECCION: Record<string, string> = {
    general: SVG('<circle cx="12" cy="12" r="3.1"/><path d="M19.2 14.6a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-1.7-.3 1.5 1.5 0 0 0-.9 1.4v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-1-1.4 1.5 1.5 0 0 0-1.7.3l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0 .3-1.7 1.5 1.5 0 0 0-1.4-.9h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.4-1 1.5 1.5 0 0 0-.3-1.7l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 1.7.3h.1a1.5 1.5 0 0 0 .9-1.4v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 .9 1.4 1.5 1.5 0 0 0 1.7-.3l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0-.3 1.7v.1a1.5 1.5 0 0 0 1.4.9h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4.9z"/>'),
    notificaciones: SVG('<path d="M18 8.5a6 6 0 1 0-12 0c0 6.5-2.5 8.5-2.5 8.5h17S18 15 18 8.5"/><path d="M13.7 20a2 2 0 0 1-3.4 0"/>'),
    evaluaciones: SVG('<path d="M12.4 20.5H21"/><path d="M16.4 3.9a2.1 2.1 0 0 1 3 3L8.6 17.7 4 19l1.3-4.6z"/>'),
    notas: SVG('<path d="m12 3.2 2.7 5.5 6.1.9-4.4 4.3 1 6-5.4-2.9-5.4 2.9 1-6L3.2 9.6l6.1-.9z"/>'),
    plantillas: SVG('<path d="M10.2 3.5h3.6v2.3a1.8 1.8 0 1 1 3.6 0v.3h2.6v3.6h-.3a1.8 1.8 0 1 0 0 3.6h.3v3.6h-3.6v-.3a1.8 1.8 0 1 0-3.6 0v.3H8.4v-3.6h-.3a1.8 1.8 0 1 1 0-3.6h.3V6.1h1.8z"/>'),
    multiplicadores: SVG('<path d="M6 6l12 12M18 6 6 18"/>'),
    'ano-lectivo': SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>'),
    corte: SVG('<circle cx="6.5" cy="6.5" r="2.8"/><circle cx="6.5" cy="17.5" r="2.8"/><path d="M20 4.5 8.8 15.4M20 19.5 8.8 8.6"/>'),
    asignaturas: SVG('<path d="M4.5 19.2A2.7 2.7 0 0 1 7.2 16.5h12.3"/><path d="M7.2 3.5h12.3v17H7.2a2.7 2.7 0 0 1-2.7-2.7V6.2a2.7 2.7 0 0 1 2.7-2.7z"/>'),
    colegios: SVG('<path d="M3.5 10.6 12 4l8.5 6.6"/><path d="M5.6 9.4V19h12.8V9.4"/><path d="M9.8 19v-5.2h4.4V19"/>'),
    grados: SVG('<path d="M4 3.5v16.5h16"/><path d="M8.5 16.5v-5M12.5 16.5V7.5M16.5 16.5v-8"/>'),
    secciones: SVG('<circle cx="9.3" cy="8.2" r="3.1"/><path d="M3.6 19.6a5.7 5.7 0 0 1 11.4 0"/><path d="M16.1 5.6a3.1 3.1 0 0 1 0 5.9M17.6 19.6a5.6 5.6 0 0 0-2.3-4.5"/>'),
    debug: SVG('<rect x="8.5" y="6.5" width="7" height="13" rx="3.5"/><path d="M8.5 12H4.5M19.5 12h-4M9.8 8 7.5 5.7M14.2 8l2.3-2.3M9.8 16l-2.3 2.3M14.2 16l2.3 2.3"/>'),
    info: SVG('<path d="M5 4.5h11a3 3 0 0 1 3 3v12H8a3 3 0 0 1-3-3z"/><path d="M19 19.5v-12"/>'),
    admin: SVG('<path d="M12 3.5 5 6v5.2c0 4.3 2.9 7.3 7 9.3 4.1-2 7-5 7-9.3V6z"/><path d="m9.4 11.8 1.8 1.9 3.4-3.7"/>'),
  };

  // Cloud role of the signed-in profile: the admin section only shows for
  // administrators and follows login/logout mid-session.
  let esAdmin = $state(getPerfilLocal()?.rol === 'admin');
  $effect(() => onCloudPerfilChange(() => { esAdmin = getPerfilLocal()?.rol === 'admin'; }));

  /** Canales de secciones de Configuración, para el acordeón del sidebar. */
  const SECCIONES_AJUSTES = $derived([
    // General primero.
    { grupo: t('cfg.grupo.aplicacion'), items: [
      { id: 'general', label: t('cfg.sec.general'), icono: 'general', color: 'var(--primary-color)' },
      ...(isAndroid ? [{ id: 'notificaciones', label: t('cfg.sec.notificaciones'), icono: 'notificaciones', color: 'var(--primary-color)' }] : []),
    ]},
    { grupo: t('cfg.grupo.academico'), items: [
      { id: 'evaluaciones', label: t('cfg.sec.evaluaciones'), icono: 'evaluaciones', color: 'var(--primary-color)' },
      { id: 'notas', label: t('cfg.sec.notas'), icono: 'notas', color: 'var(--primary-color)' },
      { id: 'plantillas', label: t('cfg.sec.plantillas'), icono: 'plantillas', color: 'var(--primary-color)' },
      { id: 'multiplicadores', label: t('cfg.sec.multiplicadores'), icono: 'multiplicadores', color: 'var(--primary-color)' },
      { id: 'ano-lectivo', label: t('cfg.sec.ano-lectivo'), icono: 'ano-lectivo', color: 'var(--primary-color)' },
      { id: 'corte', label: t('cfg.sec.corte'), icono: 'corte', color: 'var(--primary-color)' },
      { id: 'asignaturas', label: t('cfg.sec.asignaturas'), icono: 'asignaturas', color: 'var(--primary-color)' },
      { id: 'colegios', label: t('cfg.sec.colegios'), icono: 'colegios', color: 'var(--primary-color)' },
      { id: 'grados', label: t('cfg.sec.grados'), icono: 'grados', color: 'var(--primary-color)' },
      { id: 'secciones', label: t('cfg.sec.secciones'), icono: 'secciones', color: 'var(--primary-color)' },
    ]},
    { grupo: t('cfg.grupo.sistema'), items: [
      { id: 'debug', label: t('cfg.sec.debug'), icono: 'debug', color: 'var(--primary-color)' },
      ...(esAdmin ? [{ id: 'admin-accounts', label: t('cfg.sec.adminAccounts'), icono: 'admin', color: 'var(--primary-color)' }] : []),
      { id: 'info', label: t('cfg.sec.info'), icono: 'info', color: 'var(--primary-color)' },
    ]},
  ]);

  /** Get the color for a section ID */
  function getSectionColor(sectionId: string): string {
    for (const grupo of SECCIONES_AJUSTES) {
      for (const item of grupo.items) {
        if (item.id === sectionId) {
          return item.color;
        }
      }
    }
    return 'var(--primary-color)'; // fallback color
  }

  /** Pick a section: navigate and close the submenu right away. */
  function irASeccion(id: string) {
    ajustesAbierto = false;
    ultimaSeccionSeleccionada = id;
    bridge.emit('open-ajustes', { section: id });
  }


  function irAPagina(tab: Tab) {
    // Leaving Settings closes the submenu: outside Configuración it would just
    // sit on top of the sidebar content.
    if (tab !== 'ajustes') ajustesAbierto = false;
    onTabChange(tab);
  }

  /** Canales de secciones de Configuración, para el acordeón del sidebar. */
  const PUEDE_HOVER = typeof window !== 'undefined'
    && typeof window.matchMedia === 'function'
    && window.matchMedia('(hover: hover) and (pointer: fine)').matches;
</script>

<nav
  class="sidebar {isMobile ? 'drawer' : ''} {drawerOpen ? 'open' : ''}"
  onclick={(e) => e.stopPropagation()}
  style="pointer-events: auto;">
  <div class="sidebar-header-integrated">
    <div class="mode-badge">
      <img class="sidebar-app-icon" src={appIcon} alt="School Tracker" draggable="false" />
      <div class="mode-info">
        <span class="mode-label">SCHOOL</span>
        <div class="mode-name-line">
          <span class="mode-name">TRACKER</span>
        </div>
      </div>
    </div>
    {#if isMobile}
      <button class="drawer-close-btn" onclick={toggleDrawer} aria-label={t('comun.cerrar')}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" width="16" height="16" aria-hidden="true">
          <path d="M6 6l12 12M18 6 6 18" />
        </svg>
      </button>
    {/if}
  </div>
  <div class="sidebar-nav">
    <div class="sidebar-section-header">{t('sb.principal')}</div>
    <button class="sidebar-button {activeTab === 'dashboard' ? 'active' : ''}" onclick={() => irAPagina('dashboard')} type="button">
      <span class="nav-ico" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="18" height="18">
          <path d="M3.5 10.6 12 3.5l8.5 7.1" />
          <path d="M5.6 9.3V19a1.5 1.5 0 0 0 1.5 1.5h3.2v-5.2h3.4v5.2h3.2A1.5 1.5 0 0 0 18.4 19V9.3" />
        </svg>
      </span><span class="nav-txt">{t('sb.inicio')}</span>
    </button>
    <button class="sidebar-button {activeTab === 'asistencia' ? 'active' : ''}" onclick={() => irAPagina('asistencia')} type="button">
      <span class="nav-ico" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="18" height="18">
          <rect x="3.5" y="5" width="17" height="15.5" rx="3" />
          <path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4" />
        </svg>
      </span><span class="nav-txt">{t('sb.asistencia')}</span>
    </button>
    <button class="sidebar-button {activeTab === 'notas' ? 'active' : ''}" onclick={() => irAPagina('notas')} type="button">
      <span class="nav-ico" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="18" height="18">
          <rect x="5" y="4.2" width="14" height="16.3" rx="2.6" />
          <path d="M9 4.2h6v3.1H9z" />
          <path d="M8.8 12h6.4M8.8 15.6h4.4" />
        </svg>
      </span><span class="nav-txt">{t('sb.notas')}</span>
    </button>
    <button class="sidebar-button {activeTab === 'estudiantes' ? 'active' : ''}" onclick={() => irAPagina('estudiantes')} type="button">
      <span class="nav-ico" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="18" height="18">
          <circle cx="9.3" cy="8.2" r="3.1" />
          <path d="M3.6 19.6a5.7 5.7 0 0 1 11.4 0" />
          <path d="M16.1 5.6a3.1 3.1 0 0 1 0 5.9M17.6 19.6a5.6 5.6 0 0 0-2.3-4.5" />
        </svg>
      </span><span class="nav-txt">{t('sb.estudiantes')}</span>
    </button>

    <div class="sidebar-section-header">{t('sb.generales')}</div>

    <!--
      SETTINGS ACCORDION (desktop).

      `onmouseenter` unfolds the list when the cursor reaches the button and
      `onmouseleave` schedules a short close, so the cursor can cross the gap
      between the button and the side list without collapsing it.

      On desktop `ajustarListaAjustes` always opens the list as a side submenu
      on the right, clamped to the window. Picking any section navigates and
      closes the submenu (`irASeccion`), so it never stays pinned.

      `PUEDE_HOVER` keeps a stray tap on touch devices from unfolding the list
      (same criterion the previous rail used).
    -->
<div
      class="acc-wrap"
      onmouseenter={() => { if (PUEDE_HOVER) { cancelarCierreAjustes(); ajustesAbierto = true; } }}
      onmouseleave={() => { if (PUEDE_HOVER) programarCierreAjustes(); }}
    >
      <button
        bind:this={botonAjustesEl}
        class="sidebar-button {activeTab === 'ajustes' ? 'active' : ''}"
        class:acc-abierto={ajustesAbierto}
        class:acc-sel={!!ultimaSeccionSeleccionada}
        style="--acento: {getSectionColor(ultimaSeccionSeleccionada ?? '')}"
        onclick={() => {
          // A click both toggles the accordion and enters Settings on its
          // default section: one gesture for the common "I want Settings".
          if (activeTab !== 'ajustes') { ajustesAbierto = true; onTabChange('ajustes'); }
          else { ajustesAbierto = !ajustesAbierto; }
        }}
        type="button"
      >
        <span class="nav-ico" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="18" height="18">
            <circle cx="12" cy="12" r="3.1" />
            <path d="M19.2 14.6a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-1.7-.3 1.5 1.5 0 0 0-.9 1.4v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-1-1.4 1.5 1.5 0 0 0-1.7.3l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0 .3-1.7 1.5 1.5 0 0 0-1.4-.9h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.4-1 1.5 1.5 0 0 0-.3-1.7l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 1.7.3h.1a1.5 1.5 0 0 0 .9-1.4v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 .9 1.4 1.5 1.5 0 0 0 1.7-.3l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0-.3 1.7v.1a1.5 1.5 0 0 0 1.4.9h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4.9z" />
          </svg>
        </span><span class="nav-txt">{t('sb.configuracion')}</span>
        <span class="acc-flecha" class:acc-flecha-on={ajustesAbierto} aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" width="14" height="14">
            <path d="m9 6 6 6-6 6" />
          </svg>
        </span>
      </button>

      {#if ajustesAbierto}
        <div
          bind:this={listaAjustesEl}
          class="acc-lista"
          class:acc-lista-arriba={listaModo === "arriba"}
          class:acc-lista-lateral={listaModo === "lateral"}
          style:max-height={listaMaxAlto ? `${listaMaxAlto}px` : null}
          style:top={listaModo === "lateral" && listaTop !== null ? `${listaTop}px` : null}
          onmouseenter={cancelarCierreAjustes}
          onmouseleave={programarCierreAjustes}
        >
          {#each SECCIONES_AJUSTES as grupo (grupo.grupo)}
            <div class="acc-grupo">{grupo.grupo}</div>
            {#each grupo.items as s (s.id)}
              <button class="acc-item {ultimaSeccionSeleccionada === s.id ? 'acc-item-activa' : ''}" style="--acento:{s.color}" onclick={() => irASeccion(s.id)} type="button" title={s.label}>
                <span class="acc-icono">{@html ICONO_SECCION[s.icono] ?? ''}</span>
                <span class="acc-label">{s.label}</span>
              </button>
            {/each}
          {/each}
        </div>
      {/if}
    </div>
  </div>

  <!--
    Las cards de nube (D1 / Drive) se muestran SIEMPRE dentro del sidebar.

    Antes estaban dentro de un `{#if !isMobile}`: en el móvil real el
    `Sidebar` no se monta (lo reemplaza la `MobileTopBar`), así que ese cond
    solo afectaba al rango 769-1024 px y dejaba al usuario SIN acceso a la
    nube en una ventana de escritorio estrecha.
  -->
  <div class="sidebar-cloud-sticky">
    <CloudCards />
  </div>
</nav>

<style>
  /* =====================================================================
     Sidebar · estética macOS
     Superficie translúcida (vibrancy), ítems planos y un único color de
     acento. Todo sale de tokens: nada de colores, radios ni sombras
     escritas a mano.
     ===================================================================== */

  .sidebar {
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
    color: var(--text-primary);
    background: var(--sidebar-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border-right: 1px solid var(--border);
    padding: 12px 10px;
    gap: 2px;
    /* The backdrop-filter above turns the sidebar into its own stacking context,
       so the lateral Settings submenu used to be painted with the sidebar and the
       page (`.main-content`, z-index 10) covered it. The sidebar must sit above
       the content for the submenu to overlap it. The drawer variants in
       styles/sidebar.css override this with their own !important values. */
    position: relative;
    z-index: 20;
  }

  /* Quita el degradado radial-superior global: la superficie es plana. */
  .sidebar::before { content: none; }

  /* ---------------------------------------------------------------- logo */
  /* Centered brand lockup on a macOS glass tile: no outline, just a soft
     accent wash at the top and elevation. */
  .sidebar .sidebar-header-integrated {
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 12px;
    margin-bottom: 14px;
    border: 0;
    border-radius: var(--radius-lg);
    background-color: var(--bg-elevated);
    background-image: radial-gradient(120% 140% at 50% -20%, var(--primary-light) 0%, transparent 62%);
    box-shadow: var(--shadow-sm);
    cursor: default;
    transition: background-color 0.2s ease, box-shadow 0.2s ease;
  }
  .sidebar .sidebar-header-integrated::before { content: none; }
  .sidebar .sidebar-header-integrated:hover {
    background-color: var(--bg-hover);
    border-color: transparent;
    box-shadow: var(--shadow-sm);
  }

  .sidebar .mode-badge {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    width: 100%;
    min-width: 0;
  }

  .sidebar .sidebar-app-icon {
    width: 34px;
    height: 34px;
    flex: 0 0 auto;
    border: 0;
    border-radius: var(--radius-sm);
    box-shadow: var(--shadow-sm);
  }

  .sidebar .mode-label {
    color: var(--text-muted);
    font-size: 0.6rem;
    letter-spacing: 0.14em;
  }
  .sidebar .mode-name {
    color: var(--text-bright);
    font-size: 0.72rem;
    letter-spacing: 0.06em;
  }

  /* ------------------------------------------------------- botón cerrar */
  .sidebar .drawer-close-btn {
    position: static;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    padding: 0;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.12s ease, color 0.12s ease;
  }
  .sidebar .drawer-close-btn:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  /* ------------------------------------------------------- item de navegación */
  .sidebar .sidebar-button {
    position: relative;
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 7px 10px;
    margin-bottom: 2px;
    border: 1px solid transparent;
    border-radius: 10px;
    background: transparent;
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.88rem;
    font-weight: 500;
    text-align: left;
    cursor: pointer;
    transition: background 0.18s cubic-bezier(0.22, 1, 0.36, 1), color 0.18s cubic-bezier(0.22, 1, 0.36, 1);
  }

  /* Sin la barra de acento lateral global: el activo se marca con color. */
  .sidebar .sidebar-button::before { content: none; }

  .sidebar .sidebar-button:hover {
    background: var(--bg-hover);
    color: var(--text-primary);

  }

  /* Activo: relleno de acento + texto blanco (macOS sidebar). */
  .sidebar .sidebar-button.active {
    background: var(--primary-color);
    color: #fff;
    font-weight: 600;
    border-color: transparent;
    box-shadow: var(--shadow-sm);
  }
  .sidebar .sidebar-button.active:hover {
    background: var(--primary-hover);
    color: #fff;
  }

  /* Icono: caja de 26px sin fondo (el activo ya tiene su propio color). */
  .sidebar .sidebar-button .nav-ico {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    font-size: 1rem;
    transition: background 0.12s ease;
  }
  .sidebar .sidebar-button .nav-ico svg { width: 16px; height: 16px; }
  .sidebar .sidebar-button:hover .nav-ico {
    background: var(--bg-active);

  }
  .sidebar .sidebar-button.active .nav-ico { background: transparent; }

  .sidebar .sidebar-button .nav-txt {
    font-size: 0.88rem;
    font-weight: inherit;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* ------------------------------------------- encabezado de sección */
  /* macOS sidebars group by whitespace and small caps, not by full-width
     rules: no border lines here. */
  .sidebar .sidebar-section-header {
    font-size: 0.62rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.1em;
    color: var(--text-muted);
    padding: 16px 10px 6px;
    margin-top: 12px;
    opacity: 1;
    border-top: none;
  }
  .sidebar .sidebar-section-header:first-of-type {
    margin-top: 0;
    padding-top: 4px;
  }

  /* ----------------------------------------------- acordeón de ajustes */
  .acc-wrap { position: relative; }

  .acc-flecha {
    display: flex;
    align-items: center;
    justify-content: center;
    margin-left: auto;
    color: var(--text-muted);
    opacity: 0.8;
    transition: transform 0.15s ease, opacity 0.15s ease;
  }
  .acc-flecha-on { transform: rotate(90deg); opacity: 1; }
  .sidebar .sidebar-button.acc-abierto { border-color: var(--border-light); }

  /* Filete de acento eliminado: el activo se marca solo con el relleno azul. */

  .acc-lista {
    position: absolute;
    left: 0;
    top: calc(100% + 4px);
    z-index: 40;
    width: 100%;
    min-width: 210px;
    max-height: 60vh;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: 6px;
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow-lg);
    display: flex;
    flex-direction: column;
    gap: 2px;
    animation: acc-aparece 0.15s ease;
  }
  @keyframes acc-aparece {
    from { opacity: 0; transform: translateY(-4px); }
    to   { opacity: 1; transform: translateY(0); }
  }

  /* Opens upward when the button sits low in a short window. */
  .acc-lista.acc-lista-arriba {
    top: auto;
    bottom: calc(100% + 4px);
    animation-name: acc-aparece-arriba;
  }
  @keyframes acc-aparece-arriba {
    from { opacity: 0; transform: translateY(4px); }
    to   { opacity: 1; transform: translateY(0); }
  }

  /* Desktop default: side submenu to the right of the sidebar. It is clamped
     vertically to the window (see ajustarListaAjustes) and scrolls inside when
     the window is shorter than the list. */
  .acc-lista.acc-lista-lateral {
    left: calc(100% + 12px);
    width: max-content;
    min-width: 230px;
    max-width: 280px;
    animation-name: acc-aparece-lateral;
  }
  @keyframes acc-aparece-lateral {
    from { opacity: 0; transform: translateX(-4px); }
    to   { opacity: 1; transform: translateX(0); }
  }

  .acc-grupo {
    font-size: 0.6rem;
    text-transform: uppercase;
    letter-spacing: 0.07em;
    color: var(--text-muted);
    padding: 7px 8px 3px;
    font-weight: 700;
  }

  .acc-item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 6px 8px;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.78rem;
    text-align: left;
    cursor: pointer;
    transition: background 0.12s ease, color 0.12s ease;
    min-width: 0;
  }
  .acc-item:hover { background: var(--bg-hover); color: var(--text-primary); }
  .acc-item-activa {
    background: rgba(var(--primary-rgb), 0.14);
    color: var(--primary-color);
    box-shadow: inset 2px 0 0 var(--acento, var(--primary-color));
  }

  .acc-icono {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 18px;
    height: 18px;
    flex-shrink: 0;
    color: inherit;
  }
  .acc-icono :global(svg) { width: 17px; height: 17px; }

  .acc-label { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

  /* Animación de entrada escalonada (Fase 3). */
  .sidebar .sidebar-button,
  .sidebar .sidebar-section-header,
  .sidebar .sidebar-header-integrated {
    animation: sidebarFadeIn 0.35s cubic-bezier(0.22, 1, 0.36, 1) both;
  }
  .sidebar .sidebar-button:nth-of-type(1),
  .sidebar .sidebar-section-header:nth-of-type(1),
  .sidebar .sidebar-header-integrated:nth-of-type(1) { animation-delay: 0.02s; }
  .sidebar .sidebar-button:nth-of-type(2),
  .sidebar .sidebar-section-header:nth-of-type(2) { animation-delay: 0.05s; }
  .sidebar .sidebar-button:nth-of-type(3),
  .sidebar .sidebar-section-header:nth-of-type(3) { animation-delay: 0.08s; }
  .sidebar .sidebar-button:nth-of-type(4),
  .sidebar .sidebar-section-header:nth-of-type(4) { animation-delay: 0.11s; }
  .sidebar .sidebar-button:nth-of-type(5),
  .sidebar .sidebar-section-header:nth-of-type(5) { animation-delay: 0.14s; }
  .sidebar .sidebar-button:nth-of-type(6),
  .sidebar .sidebar-section-header:nth-of-type(6) { animation-delay: 0.17s; }
  @keyframes sidebarFadeIn {
    from { opacity: 0; transform: translateY(6px); }
    to   { opacity: 1; transform: translateY(0); }
  }

  /* ------------------------------------------------- CloudCards al pie (sticky) */
  .sidebar-cloud-sticky {
    position: sticky;
    bottom: 0;
    margin-top: auto;
    padding-top: 0.75rem;
    background: linear-gradient(180deg, transparent 0%, var(--sidebar-bg) 40%);
  }
  .sidebar-cloud-sticky :global(.cloud-card) {
    padding: 0.4rem 0.6rem;
  }
  .sidebar-cloud-sticky :global(.cloud-head) {
    gap: 0.35rem;
  }

  /* ------------------------------------------------- drawer (móvil) */
  .sidebar.drawer .sidebar-button {
    padding: 11px 12px;
    gap: 12px;
  }
  .sidebar.drawer .sidebar-button .nav-ico {
    width: 30px;
    height: 30px;
  }
  .sidebar.drawer .sidebar-button .nav-ico svg { width: 20px; height: 20px; }
  .sidebar.drawer .sidebar-button .nav-txt {
    font-size: 0.98rem;
    font-weight: 600;
  }
  .sidebar.drawer .sidebar-section-header {
    font-size: 0.66rem;
    padding: 14px 12px 4px;
  }
</style>
