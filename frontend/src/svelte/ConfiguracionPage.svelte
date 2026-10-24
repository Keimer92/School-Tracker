<script lang="ts">
    import { onMount, onDestroy, tick, untrack } from "svelte";
  import { bridge } from "../lib/bridge";

  import { registerBackHandler } from "../lib/androidBack";
  // OJO: `t()` de i18n. Nunca declarar una variable local llamada `t` en este
  // archivo: taparía la función y el error de runtime apuntaría a otra línea.
  import { t } from "../lib/i18n.svelte";
  import { getAppSettings, saveAppSettings, loadAppSettings, onAppSettingsChange } from "../lib/appSettings";
  import CategoryTabContent from "./CategoryTabContent.svelte";
  import CalificacionesConfig from "./globales/CalificacionesConfig.svelte";
  import MultiplicadoresConfig from "./globales/MultiplicadoresConfig.svelte";
  import PlantillasConfig from "./globales/PlantillasConfig.svelte";
  import ColegioConfigModal from "./globales/ColegioConfigModal.svelte";
  import GradoConfigModal from "./globales/GradoConfigModal.svelte";
  import AjustesPage from "./AjustesPage.svelte";
  import EvaluacionesPage from "./EvaluacionesPage.svelte";
  // CloudPage and AccountPage are gone: the cloud became the modals
  // `modales/ModalNubeD1` + `modales/ModalNubeDrive` (opened from the sidebar
  // cards and the Android header chips), and the account page had nothing left
  // once the cloud was single-user. Device handover moved to DebugPage.

  interface CategoryItem { id: number; nombre: string; activo?: boolean; cualitativo?: boolean; }
  interface CategoryConfig {
    title: string; table: string;
    endpoints: { get: string; add: string; update: string; delete: string; setActive?: string; updateOrder?: string; };
    hideDefault?: boolean; noAdd?: boolean;
    /** Ocultar el toggle de "activo" cuando hay un solo elemento. */
    ocultarToggleSiUnico?: boolean;
    /** El activo queda obligado a ser el de mayor año calendario. */
    soloElMayor?: boolean;
  }

  let { pageActive = true, seccion = $bindable('evaluaciones'), themeMode = 'sistema', setThemeMode = () => {} }: {
    pageActive?: boolean;
    seccion?: string;
    themeMode?: string;
    setThemeMode?: (v: string) => void;
  } = $props();

  const isAndroid = /Android/i.test(navigator.userAgent);
  const isWindows = /Windows/i.test(navigator.userAgent);
  const isMobile = $state(window.innerWidth <= 768);
  const isAndroidMobile = $derived(isAndroid || (isMobile && !isWindows));

  const CATEGORIES: CategoryConfig[] = [
    // Año Lectivo: el toggle solo aparece si hay más de un año, y el activo
    // queda obligado a ser el MAYOR año calendario (ver handleSetActive).
    { title: "Año Lectivo", table: "ano_lectivo", endpoints: { get: "get_anos", add: "add_ano", update: "update_ano", delete: "delete_ano", setActive: "set_active_ano" }, ocultarToggleSiUnico: true, soloElMayor: true },
    { title: "Corte Evaluativo", table: "corte_evaluativo", endpoints: { get: "get_cortes", add: "add_corte", update: "update_corte", delete: "delete_corte", setActive: "set_active_corte" }, noAdd: true },
    { title: "Asignatura", table: "asignatura", endpoints: { get: "get_asignaturas", add: "add_asignatura", update: "update_asignatura", delete: "delete_asignatura" } },
    // Colegio SIN `setActive`: ya no existe un colegio "predeterminado".
    // Asistencia se autoelige por días hábiles (`get_recommended_colegio`, que
    // ya desempata alfabéticamente) y el resto de páginas toman el primero
    // alfabético. Por eso `colegio.activo` quedasiempre en 0.
    { title: "Colegio", table: "colegio", endpoints: { get: "get_colegios", add: "add_colegio", update: "update_colegio", delete: "delete_colegio", updateOrder: "update_colegio_order" } },
    { title: "Grado", table: "grado", endpoints: { get: "get_grados", add: "add_grado", update: "update_grado", delete: "delete_grado" }, noAdd: true },
    { title: "Sección", table: "seccion", endpoints: { get: "get_secciones", add: "add_seccion", update: "update_seccion", delete: "delete_seccion" } },
  ];

  interface Seccion {
    id: string; label: string; icono: string; color: string; grupo: string;
    cat?: CategoryConfig; contador?: string; soloAndroid?: boolean; soloEscritorio?: boolean;
  }
  // Los grupos son claves de dominio (se usan para agrupar `s.grupo`); la
  // etiqueta visible va aparte en GRUPO_LABEL para poder traducirla.
  const GRUPOS = ['Aplicación', 'Académico', 'Sistema'] as const;

  /* ------------------------------------------------------------------ *
   * Iconos SVG de las secciones (nada de emojis).
   *
   * Mismo patrón que `Sidebar.svelte`: un mapa por clave + glifos de
   * trazo (`currentColor`, 1.7) con la misma caja 24×24 para que la
   * lista quede alineada.
   * ------------------------------------------------------------------ */
  const SVG = (paths: string, size = 20) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO_SECCION: Record<string, string> = {
    evaluaciones: SVG('<path d="M12.4 20.5H21"/><path d="M16.4 3.9a2.1 2.1 0 0 1 3 3L8.6 17.7 4 19l1.3-4.6z"/>'),
    notas: SVG('<path d="m12 3.2 2.7 5.5 6.1.9-4.4 4.3 1 6-5.4-2.9-5.4 2.9 1-6L3.2 9.6l6.1-.9z"/>'),
    plantillas: SVG('<path d="M10.2 3.5h3.6v2.3a1.8 1.8 0 1 1 3.6 0v.3h2.6v3.6h-.3a1.8 1.8 0 1 0 0 3.6h.3v3.6h-3.6v-.3a1.8 1.8 0 1 0-3.6 0v.3H8.4v-3.6h-.3a1.8 1.8 0 1 1 0-3.6h.3V6.1h1.8z"/>'),
    multiplicadores: SVG('<path d="M6 6l12 12M18 6 6 18"/>'),
    'ano-lectivo': SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>'),
    corte: SVG('<circle cx="6.5" cy="6.5" r="2.8"/><circle cx="6.5" cy="17.5" r="2.8"/><path d="M20 4.5 8.8 15.4M20 19.5 8.8 8.6"/>'),
    asignaturas: SVG('<path d="M4.5 19.2A2.7 2.7 0 0 1 7.2 16.5h12.3"/><path d="M7.2 3.5h12.3v17H7.2a2.7 2.7 0 0 1-2.7-2.7V6.2a2.7 2.7 0 0 1 2.7-2.7z"/>'),
    colegios: SVG('<path d="M3.5 10.6 12 4l8.5 6.6"/><path d="M5.6 9.4V19h12.8V9.4"/><path d="M9.8 19v-5.2h4.4V19"/>'),
    grados: SVG('<path d="M4 3.5v16.5h16"/><path d="M8.5 16.5v-5M12.5 16.5V7.5M16.5 16.5v-8"/>'),
    secciones: SVG('<path d="M20.4 13.1 12.9 20.6a2 2 0 0 1-2.8 0l-5.7-5.7a2 2 0 0 1-.6-1.5l.3-7a2 2 0 0 1 1.9-1.9l7-.3a2 2 0 0 1 1.5.6l5.9 5.5a2 2 0 0 1 0 2.8z"/><path d="M7.6 7.6h.01"/>'),
    general: SVG('<circle cx="12" cy="12" r="3.1"/><path d="M19.2 14.6a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-1.7-.3 1.5 1.5 0 0 0-.9 1.4v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-1-1.4 1.5 1.5 0 0 0-1.7.3l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0 .3-1.7 1.5 1.5 0 0 0-1.4-.9h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.4-1 1.5 1.5 0 0 0-.3-1.7l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 1.7.3h.1a1.5 1.5 0 0 0 .9-1.4v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 .9 1.4 1.5 1.5 0 0 0 1.7-.3l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0-.3 1.7v.1a1.5 1.5 0 0 0 1.4.9h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4.9z"/>'),
    notificaciones: SVG('<path d="M18 8.5a6 6 0 1 0-12 0c0 6.5-2.5 8.5-2.5 8.5h17S18 15 18 8.5"/><path d="M13.7 20a2 2 0 0 1-3.4 0"/>'),
    debug: SVG('<rect x="8.5" y="6.5" width="7" height="13" rx="3.5"/><path d="M8.5 12H4.5M19.5 12h-4M9.8 8 7.5 5.7M14.2 8l2.3-2.3M9.8 16l-2.3 2.3M14.2 16l2.3 2.3"/>'),
    info: SVG('<path d="M5 4.5h11a3 3 0 0 1 3 3v12H8a3 3 0 0 1-3-3z"/><path d="M19 19.5v-12"/>'),
    calendario: SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>'),
    chevron: SVG('<path d="m9 6 6 6-6 6"/>', 16),
  };

  /**
   * Una línea que explica qué hace cada sección, bajo el título.
   * Va en `$derived` (y no en `const`) porque lee `t()`: con un `const` se
   * evaluaría una sola vez al importar el módulo y nunca cambiaría de idioma.
   */
  const DESCRIPCIONES = $derived<Record<string, string>>({
    'ano-lectivo': t('cfg.desc.ano-lectivo'),
    'corte': t('cfg.desc.corte'),
    'asignaturas': t('cfg.desc.asignaturas'),
    'colegios': t('cfg.desc.colegios'),
    'grados': t('cfg.desc.grados'),
    'secciones': t('cfg.desc.secciones'),
    'notas': t('cfg.desc.notas'),
    'plantillas': t('cfg.desc.plantillas'),
    // Antes faltaba 'multiplicadores' y el encabezado imprimía `undefined`.
    'multiplicadores': t('cfg.desc.multiplicadores'),
    'evaluaciones': t('cfg.desc.evaluaciones'),
    'general': t('cfg.desc.general'),
    'notificaciones': t('cfg.desc.notificaciones'),
    'debug': t('cfg.desc.debug'),
    'info': t('cfg.desc.info'),
  });

  /** Etiqueta visible de cada grupo (GRUPOS conserva la clave de dominio). */
  const GRUPO_LABEL = $derived<Record<string, string>>({
    'Académico': t('cfg.grupo.academico'),
    'Aplicación': t('cfg.grupo.aplicacion'),
    'Sistema': t('cfg.grupo.sistema'),
  });

  // `$derived` y no `const`: las etiquetas cambian al cambiar el idioma.
  // `icono` es la CLAVE del SVG (mapa `ICONO_SECCION`).
  // `color` es el acento que consume `CategoryTabContent` (componente externo
  // a esta migración: sus degradados inline necesitan un color literal). La
  // UI propia de esta página usa SIEMPRE el acento del sistema.
  const SECCIONES = $derived<Seccion[]>([
    { id: 'evaluaciones', label: t('cfg.sec.evaluaciones'), icono: 'evaluaciones', color: '#c084fc', grupo: 'Académico' },
    { id: 'notas', label: t('cfg.sec.notas'), icono: 'notas', color: '#fbbf24', grupo: 'Académico', contador: 'get_grade_configs' },
    { id: 'plantillas', label: t('cfg.sec.plantillas'), icono: 'plantillas', color: '#38bdf8', grupo: 'Académico' },
    { id: 'multiplicadores', label: t('cfg.sec.multiplicadores'), icono: 'multiplicadores', color: '#a78bfa', grupo: 'Académico', contador: 'get_multiplicadores' },
    { id: 'ano-lectivo', label: t('cfg.sec.ano-lectivo'), icono: 'ano-lectivo', color: '#818cf8', grupo: 'Académico', cat: CATEGORIES[0], contador: 'get_anos' },
    { id: 'corte', label: t('cfg.sec.corte'), icono: 'corte', color: '#f472b6', grupo: 'Académico', cat: CATEGORIES[1], contador: 'get_cortes' },
    { id: 'asignaturas', label: t('cfg.sec.asignaturas'), icono: 'asignaturas', color: '#60a5fa', grupo: 'Académico', cat: CATEGORIES[2], contador: 'get_asignaturas' },
    { id: 'colegios', label: t('cfg.sec.colegios'), icono: 'colegios', color: '#34d399', grupo: 'Académico', cat: CATEGORIES[3], contador: 'get_colegios' },
    { id: 'grados', label: t('cfg.sec.grados'), icono: 'grados', color: '#fb923c', grupo: 'Académico', cat: CATEGORIES[4], contador: 'get_grados' },
    { id: 'secciones', label: t('cfg.sec.secciones'), icono: 'secciones', color: '#a78bfa', grupo: 'Académico', cat: CATEGORIES[5], contador: 'get_secciones' },
    { id: 'general', label: t('cfg.sec.general'), icono: 'general', color: '#60a5fa', grupo: 'Aplicación', soloEscritorio: true },
     { id: 'apariencia', label: t('cfg.sec.apariencia'), icono: 'general', color: '#60a5fa', grupo: 'Aplicación', soloAndroid: true },
     { id: 'colores', label: t('cfg.sec.colores'), icono: 'general', color: '#60a5fa', grupo: 'Aplicación', soloAndroid: true },
     { id: 'notificaciones', label: t('cfg.sec.notificaciones'), icono: 'notificaciones', color: '#fbbf24', grupo: 'Aplicación', soloAndroid: true },
     { id: 'idioma', label: t('cfg.sec.idioma'), icono: 'general', color: '#60a5fa', grupo: 'Aplicación', soloAndroid: true },
     { id: 'bloqueo', label: t('cfg.sec.bloqueo'), icono: 'general', color: '#60a5fa', grupo: 'Aplicación', soloAndroid: true },
    { id: 'debug', label: t('cfg.sec.debug'), icono: 'debug', color: '#ef4444', grupo: 'Sistema' },
    { id: 'info', label: t('cfg.sec.info'), icono: 'info', color: '#a78bfa', grupo: 'Sistema' },
  ]);

  const seccionesVisibles = $derived(SECCIONES.filter(s => (!s.soloAndroid || isAndroid) && !(s.soloEscritorio && isAndroid)));
  /** Sección que se abre siempre que se entra a Configuración. */
  const SECCION_POR_DEFECTO = 'evaluaciones';
  // En escritorio se abre directamente la sección pedida (por defecto Notas):
  // el rail es navegación secundaria, no una pantalla de bienvenida.
  // Se guarda SOLO la id y `activa` se deriva de SECCIONES: con el objeto
  // guardado, la etiqueta se quedaría con la traducción vieja al cambiar idioma.
  let activaId = $state<string | null>(isAndroidMobile ? null : SECCION_POR_DEFECTO);
  const activa = $derived(activaId ? SECCIONES.find(s => s.id === activaId) ?? null : null);
  // Modales de configuracion de catalogo (⚙️ de Colegio y de Grado).
  let colegioConfig = $state<{ id: number; nombre: string; cualitativo?: boolean } | null>(null);
  let gradoConfig = $state<{ id: number; nombre: string; cualitativo?: boolean } | null>(null);
  let busqueda = $state('');
  let railExpandido = $state(false);
  let railFijado = $state(false);
  let contadores = $state<Record<string, number>>({});
  const contadoresCargados = new Set<string>();

  const filtradas = $derived.by(() => {
    const q = busqueda.trim().toLowerCase();
    if (!q) return seccionesVisibles;
    return seccionesVisibles.filter(s => s.label.toLowerCase().includes(q) || s.grupo.toLowerCase().includes(q));
  });
  const activaVisible = $derived(!!activa && filtradas.some(s => s.id === activa!.id));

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
    cancelarHover();
    // Se guarda la posición ANTES de que la lista se desmonte.
    const sc = scrollerDe(listaRef);
    if (sc) scrollGuardado = sc.scrollTop;
    activaId = s.id;
    seccion = s.id;
    busqueda = '';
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

  /**
   * Abrir al pasar el cursor por el rail. Va con retardo a propósito: sin él,
   * recorrer el rail de punta a punta abría las quince secciones y disparaba una
   * carga de datos por cada una. En táctil no se activa: no hay hover real y un
   * toque dispararía `mouseenter`, abriendo de a una mientras se navega.
   */
  const PUEDE_HOVER = typeof window !== 'undefined'
    && typeof window.matchMedia === 'function'
    && window.matchMedia('(hover: hover) and (pointer: fine)').matches;
  const HOVER_ABIERTO_MS = 200;
  let hoverTimer: ReturnType<typeof setTimeout> | null = null;

  function hoverAbrir(s: Seccion) {
    if (!PUEDE_HOVER) return;
    if (activa?.id === s.id) return;
    cancelarHover();
    hoverTimer = setTimeout(() => { hoverTimer = null; abrir(s); }, HOVER_ABIERTO_MS);
  }

  function cancelarHover() {
    if (hoverTimer) { clearTimeout(hoverTimer); hoverTimer = null; }
  }

  onDestroy(cancelarHover);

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
    if (isAndroidMobile) { activaId = null; }
    else { abrirPorId(seccion); }
    void cargarTodosLosContadores(true);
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
    if (colegioConfig || gradoConfig) {
      return registerBackHandler(() => { colegioConfig = null; gradoConfig = null; return true; });
    }
    if (!activa) return;
    return registerBackHandler(() => { cerrar(); return true; });
  });

  function onSearchKey(e: KeyboardEvent) {
    if (e.key === 'Enter' && filtradas.length > 0) abrir(filtradas[0]);
    if (e.key === 'Escape') { busqueda = ''; railFijado = false; }
  }

  const railAncho = $derived(railExpandido || railFijado || !!busqueda.trim() ? '252px' : '64px');

  // Estado del toggle "Mostrar selector de Año Lectivo" en otras páginas.
  let showAnoDropdown = $state(true);

  onMount(() => {
    // El toggle del selector de año vive en AjustesGlobales, pero lo muestra
    // este shell (sección Año Lectivo): hay que suscribirse a los ajustes.
    loadAppSettings().then(s => { showAnoDropdown = s.showAnoDropdown; });
    const unsub = onAppSettingsChange(s => { showAnoDropdown = s.showAnoDropdown; });
    // Contadores de TODAS las secciones de una vez, para que el número del rail
    // esté siempre visible y no solo en la sección abierta.
    void cargarTodosLosContadores();
    return unsub;
  });

  function toggleAnoDropdown() {
    showAnoDropdown = !showAnoDropdown;
    void saveAppSettings({ ...getAppSettings(), showAnoDropdown });
  }
</script>

{#snippet anoLectivoHeader()}
  <div class="cfg-nota">
    <span class="cfg-nota-ico" aria-hidden="true">{@html ICONO_SECCION.calendario}</span>
    <span class="cfg-nota-txt">
      {t('cfg.anio.p1')}<strong>{t('cfg.anio.p2')}</strong>{t('cfg.anio.p3')}
    </span>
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

{#snippet contenidoSeccion()}
  {#if !activa}
    <!-- `activa` es null en la lista raíz: acá no se renderiza nada. El guard
         además le permite a TS estrechar el tipo dentro del snippet. -->
  {:else if activa.cat}
    <CategoryTabContent
      config={activa.cat}
      accentColor={activa.color}
      accentIcon=""
      headerExtra={activa.id === 'ano-lectivo' ? anoLectivoHeader : undefined}
      onConfigClick={(item) => {
        // El boton ⚙️ SOLO se renderiza si se le pasa este handler. Sin el, las
        // opciones de dias/asignaturas/grados de cada colegio y el curriculo de
        // cada grado no tenian forma de abrirse.
        if (activa?.id === 'colegios') colegioConfig = item;
        if (activa?.id === 'grados') gradoConfig = item;
      }}
    />
  {:else if activa.id === 'notas'}
    <CalificacionesConfig />
  {:else if activa.id === 'multiplicadores'}
    <MultiplicadoresConfig />
  {:else if activa.id === 'plantillas'}
    <PlantillasConfig />
  {:else if activa.id === 'evaluaciones'}
    <div style="width:100%;height:100%;"><EvaluacionesPage /></div>
  {:else}
    <AjustesPage seccion={activa.id} pageActive={pageActive} soloContenido {themeMode} {setThemeMode} />
  {/if}
{/snippet}

{#if isAndroidMobile}
  <div class="page-container">
    {#if !activa}
      <div style="padding:0.5rem 0.75rem;" bind:this={listaRef}>
        <h1 class="cfg-titulo">{t('cfg.titulo')}</h1>
        <div style="display:flex;flex-direction:column;gap:0.75rem;">
          {#each GRUPOS as grupo (grupo)}
            {@const delGrupo = filtradas.filter(s => s.grupo === grupo)}
            {#if delGrupo.length > 0}
              <div class="cfg-grupo">{GRUPO_LABEL[grupo]}</div>
              {#each delGrupo as s (s.id)}
                <button onclick={() => abrir(s)} class="cfg-item">
                  <span class="cfg-item-ico" aria-hidden="true">{@html ICONO_SECCION[s.icono] ?? ''}</span>
                  <span class="cfg-item-txt">{s.label}</span>
                  {#if contadores[s.id] !== undefined}<span class="cfg-item-count">{contadores[s.id]}</span>{/if}
                  <span class="cfg-item-chev" aria-hidden="true">{@html ICONO_SECCION.chevron}</span>
                </button>
              {/each}
            {/if}
          {/each}
        </div>
      </div>
    {:else}
      <div style="padding:0;width:100%;">
        {@render contenidoSeccion()}
      </div>
    {/if}
  </div>
{:else}
  <!--
    ESCRITORIO: ya no hay rail.

    La navegación por secciones vive ahora en el acordeón del botón ⚙️ del
    sidebar (`Sidebar.svelte`). Este archivo conserva el CONTENIDO de la sección
    y, en escritorio, abre directo la que le pidan (el sidebar manda la id vía
    `open-ajustes`). Por eso el bloque solo se ocupa del contenido.
  -->
  <div class="aj-gen">
    <section class="contenido">
      {#if activa}
        <header class="cont-head" style="--acento: var(--primary-color);">
          <span class="cont-head-ico" aria-hidden="true">{@html ICONO_SECCION[activa.icono] ?? ''}</span>
          <div>
            <h1>{activa.label}</h1>
            <p>{DESCRIPCIONES[activa.id]}</p>
          </div>
          {#if contadores[activa.id] !== undefined}
            <div class="cont-contador">{contadores[activa.id]}</div>
          {/if}
        </header>

        <div class="cont-body">
          {@render contenidoSeccion()}
        </div>
      {:else}
        <div class="cont-placeholder">{t('cfg.placeholder')}</div>
      {/if}
    </section>
  </div>
{/if}

<!-- Modales de configuración de catálogo. Se montan FUERA del condicional de
     plataforma para que funcionen igual en Android y escritorio. Cada uno se
     auto-oculta cuando su prop es `null`. -->
<ColegioConfigModal colegio={colegioConfig} onClose={() => colegioConfig = null} />
<GradoConfigModal grado={gradoConfig} onClose={() => gradoConfig = null} />

<style>
  /* =====================================================================
     Configuración · estética macOS
     Tarjetas translúcidas con borde de 1px, radios del sistema (7 / 12 /
     18) y el acento del sistema como único color.
     ===================================================================== */
  .aj-gen{display:flex;height:100%;min-height:0;width:100%;overflow:hidden}
  .contenido{flex:1;min-width:0;height:100%;overflow-y:auto;padding:1.5rem 1.75rem 3rem}

  /* ---------------------------------------------------- lista Android */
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
    background: var(--card-bg);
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

  /* -------------------------------------------- cabecera de sección */
  .cont-head {
    display: flex;
    align-items: center;
    gap: 0.85rem;
    margin-bottom: 1.25rem;
  }
  .cont-head-ico {
    width: 38px;
    height: 38px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: var(--primary-light);
    color: var(--primary-color);
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .cont-head h1 {
    margin: 0;
    font-size: 1.4rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
  }
  .cont-head p {
    margin: 0.25rem 0 0;
    font-size: 0.82rem;
    color: var(--text-secondary);
    line-height: 1.5;
    max-width: 70ch;
  }
  .cont-contador {
    margin-left: auto;
    font-size: 1.6rem;
    font-weight: 700;
    color: var(--primary-color);
    line-height: 1;
  }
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

  /* `CategoryTabContent` recibe `accentIcon` vacío (los emojis quedaron
     atrás): se oculta su caja de icono para que no quede un cuadrado
     tintado sin glifo. El SVG de la sección lo pone esta misma página. */
  :global(.cat-head-left > div:first-child) { display: none; }
</style>
