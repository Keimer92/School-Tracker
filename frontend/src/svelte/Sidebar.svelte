<script lang="ts">
    import { onMount, onDestroy, tick, untrack } from "svelte";
  import { bridge } from "../lib/bridge";
  import { t, type Clave } from "../lib/i18n.svelte";
  import { getPerfilLocal, onCloudPerfilChange, type CloudPerfil } from "../lib/cloudAuth";
  import {
    SETTINGS_SECTIONS,
    SETTINGS_GROUP_LABEL_KEY,
    visibleSettingsSections,
    groupSettingsSections,
  } from "../lib/settingsSections";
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
   * Glifo de una sección de Configuración: caja 24×24 y trazo `currentColor`
   * (nada de emojis). El DIBUJO viene de `lib/settingsSections.ts`, así que el
   * acordeón ⚙️ y la página de Ajustes muestran el mismo ícono; acá solo se
   * elige el tamaño del desplegable (17px).
   */
  const SVG = (paths: string) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="17" height="17" aria-hidden="true">${paths}</svg>`;

  const ADMIN_AVATAR_DEFINITIONS: { id: string; label: Clave; art: string }[] = [
    { id: "trailblazer", label: "sb.avatar.trailblazer", art: '<path d="M5 22c.7-4.5 3.2-6.8 7-6.8s6.3 2.3 7 6.8"/><path d="M6 11a6 6 0 0 1 12 0v2H6z"/><path d="M4 10.5 12 4l8 6.5"/><path d="M8.5 11h.01M15.5 11h.01"/>' },
    { id: "navigator", label: "sb.avatar.navigator", art: '<path d="M4 9.5h16l-2-3H6z"/><path d="M6 10v2a6 6 0 0 0 12 0v-2"/><path d="M5 20h14M8 16.8l-1 3.2m9-3.2 1 3.2"/><path d="m9 6 3-2 3 2"/>' },
    { id: "tracker", label: "sb.avatar.tracker", art: '<path d="M4 22c.6-4.5 3.3-7 8-7s7.4 2.5 8 7"/><path d="M5 13V9a7 7 0 0 1 14 0v4l-3-2-4 2-4-2z"/><circle cx="9" cy="10" r="1"/><circle cx="15" cy="10" r="1"/>' },
    { id: "sentinel", label: "sb.avatar.sentinel", art: '<path d="M5 22c.6-4.5 3-6.8 7-6.8s6.4 2.3 7 6.8"/><path d="M12 3 5.5 6v5.3c0 4 2.7 6.6 6.5 8.7 3.8-2.1 6.5-4.7 6.5-8.7V6z"/><path d="m9 11 2 2 4-4"/>' },
  ];
  const ADMIN_AVATARES = ADMIN_AVATAR_DEFINITIONS.map((avatar) => ({
    ...avatar,
    svg: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${avatar.art}</svg>`,
  }));
  const ADMIN_AVATAR_KEY = "school-tracker-admin-avatar";
  const avatarKeyFor = (email: string) => `${ADMIN_AVATAR_KEY}:${email.trim().toLowerCase()}`;
  function readAdminAvatar(email: string | undefined): string | null {
    if (!email) return null;
    try {
      const saved = localStorage.getItem(avatarKeyFor(email));
      return ADMIN_AVATARES.some((avatar) => avatar.id === saved) ? saved : null;
    } catch (error) {
      console.error("Could not load the administrator avatar", error);
      return null;
    }
  }

  let perfilAdmin = $state<CloudPerfil | null>(getPerfilLocal());
  let adminAvatarId = $state<string | null>(readAdminAvatar(perfilAdmin?.email));
  let menuAdminAbierto = $state(false);
  let menuAdminEl: HTMLDivElement | null = $state(null);
  const esAdmin = $derived(perfilAdmin?.rol === "admin");
  const avatarAdmin = $derived(ADMIN_AVATARES.find((avatar) => avatar.id === adminAvatarId) ?? null);
  const nombreAdmin = $derived(perfilAdmin?.nombre || perfilAdmin?.email || t("sb.admin"));

  function actualizarPerfilAdmin() {
    perfilAdmin = getPerfilLocal();
    adminAvatarId = readAdminAvatar(perfilAdmin?.email);
    if (perfilAdmin?.rol !== "admin") menuAdminAbierto = false;
  }

  function elegirAvatarAdmin(id: string) {
    if (!perfilAdmin?.email) return;
    try {
      localStorage.setItem(avatarKeyFor(perfilAdmin.email), id);
      adminAvatarId = id;
    } catch (error) {
      console.error("Could not save the administrator avatar", error);
    }
  }

  function abrirCuentasAdmin() {
    menuAdminAbierto = false;
    bridge.emit("open-ajustes", { section: "admin-accounts" });
  }

  $effect(() => onCloudPerfilChange(actualizarPerfilAdmin));
  onMount(() => {
    const alPulsarFuera = (event: PointerEvent) => {
      if (menuAdminEl && !menuAdminEl.contains(event.target as Node)) menuAdminAbierto = false;
    };
    const alPulsarEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape") menuAdminAbierto = false;
    };
    document.addEventListener("pointerdown", alPulsarFuera);
    window.addEventListener("keydown", alPulsarEscape);
    return () => {
      document.removeEventListener("pointerdown", alPulsarFuera);
      window.removeEventListener("keydown", alPulsarEscape);
    };
  });

  /**
   * Secciones del acordeón ⚙️. La lista, el orden, los íconos y la visibilidad
   * salen de `lib/settingsSections.ts`, la misma fuente que usa la página de
   * Ajustes. Mantener dos listas a mano fue lo que hizo que el acordeón siguiera
   * ofreciendo "General" en Android (donde es de escritorio) y nunca mostrara
   * Apariencia, Colores, Idioma ni Bloqueo.
   */
  const SECCIONES_AJUSTES = $derived(
    groupSettingsSections(
      visibleSettingsSections(SETTINGS_SECTIONS, { android: isAndroid, admin: esAdmin })
        .filter((section) => section.id !== "admin-accounts")
    ).map((g) => ({
      grupo: t(SETTINGS_GROUP_LABEL_KEY[g.group]),
      items: g.items.map((s) => ({
        id: s.id,
        label: t(s.labelKey),
        icono: SVG(s.icon),
        color: "var(--primary-color)",
      })),
    }))
  );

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
                <span class="acc-icono">{@html s.icono}</span>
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
  {#if !isMobile && esAdmin}
    <div class="sidebar-admin" bind:this={menuAdminEl}>
      {#if menuAdminAbierto}
        <div class="sidebar-admin-menu" role="dialog" aria-label={t("sb.adminMenu")}>
          <div class="sidebar-admin-identity">
            <span class="sidebar-admin-name">{nombreAdmin}</span>
            {#if perfilAdmin?.email}<span class="sidebar-admin-email">{perfilAdmin.email}</span>{/if}
          </div>
          <div class="sidebar-admin-picker">
            <span class="sidebar-admin-picker-label">{t("sb.avatar.choose")}</span>
            <div class="sidebar-avatar-options">
              {#each ADMIN_AVATARES as avatar (avatar.id)}
                <button
                  type="button"
                  class="sidebar-avatar-option"
                  class:sidebar-avatar-selected={adminAvatarId === avatar.id}
                  aria-label={t(avatar.label)}
                  aria-pressed={adminAvatarId === avatar.id}
                  title={t(avatar.label)}
                  onclick={() => elegirAvatarAdmin(avatar.id)}
                >
                  <span class="sidebar-avatar-art">{@html avatar.svg}</span>
                  <span>{t(avatar.label)}</span>
                </button>
              {/each}
            </div>
          </div>
          <button type="button" class="sidebar-admin-action" onclick={abrirCuentasAdmin}>
            <span class="sidebar-admin-action-icon" aria-hidden="true">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M16 21v-1.6a4 4 0 0 0-4-4H7a4 4 0 0 0-4 4V21"/><circle cx="9.5" cy="7.5" r="3.5"/><path d="M17 11.5a3.5 3.5 0 1 0 0-7M17 15.4a4 4 0 0 1 4 4V21"/></svg>
            </span>
            <span>{t("cfg.sec.adminAccounts")}</span>
          </button>
        </div>
      {/if}
      <button
        type="button"
        class="sidebar-admin-trigger"
        aria-haspopup="dialog"
        aria-expanded={menuAdminAbierto}
        aria-label={t("sb.adminMenu")}
        onclick={() => menuAdminAbierto = !menuAdminAbierto}
      >
        <span class="sidebar-admin-avatar" class:sidebar-admin-avatar-custom={!!avatarAdmin}>
          {#if avatarAdmin}
            {@html avatarAdmin.svg}
          {:else if perfilAdmin?.foto}
            <img src={perfilAdmin.foto} alt="" referrerpolicy="no-referrer" />
          {:else}
            <span>{nombreAdmin.slice(0, 1).toLocaleUpperCase()}</span>
          {/if}
        </span>
        <span class="sidebar-admin-trigger-copy">
          <span class="sidebar-admin-trigger-name">{nombreAdmin}</span>
          <span class="sidebar-admin-trigger-role">{t("sb.admin")}</span>
        </span>
        <svg class="sidebar-admin-chevron" class:sidebar-admin-chevron-open={menuAdminAbierto} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
      </button>
    </div>
  {/if}
</nav>

<style>
  /* =====================================================================
     Sidebar · estética macOS
     Superficie translúcida (vibrancy), ítems planos y un único color de
     acento. Todo sale de tokens: nada de colores, radios ni sombras
     escritas a mano.
     ===================================================================== */

  .sidebar {
    display: flex;
    flex-direction: column;
    min-height: 0;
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
    background: color-mix(in srgb, var(--bg-elevated) 72%, var(--bg-secondary));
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

  .sidebar-admin {
    position: relative;
    flex: 0 0 auto;
    margin-top: 0.5rem;
  }
  .sidebar-admin-trigger {
    display: flex;
    align-items: center;
    width: 100%;
    min-width: 0;
    gap: 0.65rem;
    padding: 0.55rem 0.45rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    text-align: left;
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .sidebar-admin-trigger:hover,
  .sidebar-admin-trigger[aria-expanded="true"] {
    background: var(--bg-hover);
    border-color: var(--border-hover);
  }
  .sidebar-admin-avatar,
  .sidebar-avatar-art {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 auto;
    width: 34px;
    height: 34px;
    overflow: hidden;
    border-radius: 50%;
    background: var(--primary-light);
    color: var(--primary-color);
  }
  .sidebar-admin-avatar img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .sidebar-admin-avatar svg,
  .sidebar-avatar-art svg {
    width: 24px;
    height: 24px;
  }
  .sidebar-admin-trigger-copy {
    display: flex;
    flex: 1 1 auto;
    flex-direction: column;
    gap: 0.15rem;
    min-width: 0;
  }
  .sidebar-admin-trigger-name,
  .sidebar-admin-email {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sidebar-admin-trigger-name {
    font-size: 0.76rem;
    font-weight: 650;
  }
  .sidebar-admin-trigger-role {
    color: var(--text-secondary);
    font-size: 0.65rem;
  }
  .sidebar-admin-chevron {
    flex: 0 0 auto;
    width: 15px;
    height: 15px;
    color: var(--text-muted);
    transition: transform 0.15s ease;
  }
  .sidebar-admin-chevron-open { transform: rotate(180deg); }
  .sidebar-admin-menu {
    position: absolute;
    z-index: 60;
    left: 0;
    bottom: calc(100% + 0.5rem);
    display: flex;
    flex-direction: column;
    width: min(250px, calc(100vw - 24px));
    max-height: min(420px, calc(100dvh - 24px));
    overflow-y: auto;
    padding: 0.7rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
    animation: acc-aparece-arriba 0.15s ease;
  }
  .sidebar-admin-identity {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    min-width: 0;
    padding: 0.2rem 0.25rem 0.65rem;
    border-bottom: 1px solid var(--border);
  }
  .sidebar-admin-name {
    overflow: hidden;
    font-size: 0.8rem;
    font-weight: 650;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sidebar-admin-email {
    color: var(--text-secondary);
    font-size: 0.66rem;
  }
  .sidebar-admin-picker { padding: 0.65rem 0 0.7rem; }
  .sidebar-admin-picker-label {
    display: block;
    margin: 0 0 0.45rem;
    color: var(--text-secondary);
    font-size: 0.68rem;
    font-weight: 600;
  }
  .sidebar-avatar-options {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.35rem;
  }
  .sidebar-avatar-option {
    display: flex;
    align-items: center;
    min-width: 0;
    gap: 0.4rem;
    padding: 0.35rem;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    font: inherit;
    font-size: 0.65rem;
    text-align: left;
    cursor: pointer;
  }
  .sidebar-avatar-option:hover { background: var(--bg-hover); color: var(--text-primary); }
  .sidebar-avatar-selected {
    border-color: var(--primary-color);
    background: var(--bg-hover);
    color: var(--text-primary);
  }
  .sidebar-avatar-option .sidebar-avatar-art {
    width: 30px;
    height: 30px;
    background: var(--primary-light);
    color: var(--primary-color);
  }
  .sidebar-avatar-option:nth-child(2) .sidebar-avatar-art {
    background: color-mix(in srgb, var(--info) 16%, transparent);
    color: var(--info);
  }
  .sidebar-avatar-option:nth-child(3) .sidebar-avatar-art {
    background: color-mix(in srgb, var(--warning) 16%, transparent);
    color: var(--warning);
  }
  .sidebar-avatar-option:nth-child(4) .sidebar-avatar-art {
    background: color-mix(in srgb, var(--success) 16%, transparent);
    color: var(--success);
  }
  .sidebar-admin-action {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    width: 100%;
    padding: 0.55rem 0.3rem 0.2rem;
    border: 0;
    border-top: 1px solid var(--border);
    border-radius: 0;
    background: transparent;
    color: var(--text-primary);
    font: inherit;
    font-size: 0.76rem;
    text-align: left;
    cursor: pointer;
  }
  .sidebar-admin-action:hover { color: var(--primary-color); }
  .sidebar-admin-action-icon {
    display: flex;
    width: 20px;
    height: 20px;
    color: var(--primary-color);
  }
  .sidebar-admin-action-icon svg { width: 100%; height: 100%; }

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
