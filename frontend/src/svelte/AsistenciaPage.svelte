<script lang="ts">
  import { onMount } from "svelte";
  import { untrack } from "svelte";
  import { bridge } from "../lib/bridge";
  import {
    rutaExportAbsoluta,
    subcarpetaRelativa,
    destinoParaToast,
  } from "../lib/carpetasExport";
  import { colorSexo, colorSexoAlfa, colorSexoExport } from "../lib/coloresSexo.svelte";
  import { syncService } from "../lib/syncService";
  import { onDataChange } from "../lib/autoSync";
  import { registerBackHandler } from "../lib/androidBack";
  import { getLocalDateISOString } from "../lib/dateUtils";
  import { loadAppSettings, onAppSettingsChange } from "../lib/appSettings";
  import { primerColegio } from "../lib/catalogo";
  import { t, tagLocale, fmtFecha, getLocale } from "../lib/i18n.svelte";
import { fmtFechaCorta, fmtFechaLarga, fmtFechaNica, nombreMes } from "../lib/fecha";
  import { generarPdfAsistencia } from "../lib/asistenciaPdf";
  import type { TablaAsistenciaPdf } from "../lib/asistenciaPdf";
  import { unirRuta } from "../lib/platform";
  import FilterContainer from "./FilterContainer.svelte";
  import FilterGroup from "./FilterGroup.svelte";
  import SelectChip from "./SelectChip.svelte";
  import { portalToBody } from "../lib/portalToBody";
import PrintPreviewModal from "./PrintPreviewModal.svelte";
  import AndroidFilterBar from "./AndroidFilterBar.svelte";
  import SearchFab from "./SearchFab.svelte";
  import PageLayout from "./PageLayout.svelte";
  import ScrollableTable from "./ScrollableTable.svelte";
  import DatePickerGlass from "./DatePickerGlass.svelte";
  import BotonMod from "./BotonMod.svelte";
  import ModoToggle from "./ModoToggle.svelte";
  import FilterSelect from "./FilterSelect.svelte";

  // ── Iconografía (SVG inline, NUNCA emoji) ────────────────────────────────
  // Todos los iconos de la página salen de acá: trazo de 1.7, `currentColor`
  // (el color lo pone el contenedor) y 16-20 px. El patrón es el mismo de
  // `Sidebar.svelte` / `DashboardPage.svelte`: un mapa por clave + `{@html}`.
  const SVG = (d: string, size = 18) =>
    `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;

  const ICONO = {
    /** Lista de estudiantes / total. */
    estudiantes: SVG('<path d="M16 20v-1.6a3.4 3.4 0 0 0-3.4-3.4H7.4A3.4 3.4 0 0 0 4 18.4V20"/><circle cx="10" cy="7.8" r="3.2"/><path d="M17.6 10.6a2.8 2.8 0 1 0-1.5-5.1"/>', 17),
    /** Presente: check. */
    presente: SVG('<path d="m4.8 12.6 4.6 4.6L19.2 6.6"/>', 17),
    /** Ausente: aspa. */
    ausente: SVG('<circle cx="12" cy="12" r="8.4"/><path d="m6.2 6.2 11.6 11.6"/>', 17),
    /** Justificado: aviso. */
    justificado: SVG('<path d="M12 4.4 21 19.6H3z"/><path d="M12 9.8v4"/><path d="M12 16.6h.01"/>', 17),
    /** Gráfico / porcentaje. */
    grafico: SVG('<path d="M4 20v-9"/><path d="M10 20V4"/><path d="M16 20v-6"/><path d="M3 20h18"/>', 17),
    /** Buscar (estado vacío). */
    buscar: SVG('<circle cx="11" cy="11" r="6.4"/><path d="m15.9 15.9 4.1 4.1"/>', 30),
    /** Sin clases. */
    sinClases: SVG('<circle cx="12" cy="12" r="8.4"/><path d="m6.2 6.2 11.6 11.6"/>', 18),
    /** Reactivar / restaurar. */
    reactivar: SVG('<path d="M20.4 12a8.4 8.4 0 1 1-2.6-6"/><path d="M20.4 3.6V9H15"/>', 16),
    /** Estudiante (modal de detalle). */
    usuario: SVG('<circle cx="12" cy="8" r="3.4"/><path d="M4.6 20a7.4 7.4 0 0 1 14.8 0"/>', 28),
    /** Observación / nota. */
    nota: SVG('<path d="M5 4.6A1.6 1.6 0 0 1 6.6 3H19v15H6.6A1.6 1.6 0 0 0 5 19.6z"/><path d="M9 3v15"/>', 16),
    /** Borrar observación. */
    borrar: SVG('<path d="M4 7h16"/><path d="M9.2 7V4.6h5.6V7"/><path d="M6.6 7 7.5 20h9L17.4 7"/><path d="M10.4 11v5.4M13.6 11v5.4"/>', 16),
    /** Guardando (reloj). */
    reloj: SVG('<circle cx="12" cy="12" r="8.4"/><path d="M12 7.4V12l3 1.8"/>', 16),
    /** Limpiar (escoba). */
    limpiar: SVG('<path d="M19.4 4.6 11 13"/><path d="M10 12.5 5 18l6 2 3.5-5z"/>', 16),
    /** Casilla marcada (popover de días). */
    check: SVG('<path d="m4.8 12.6 4.6 4.6L19.2 6.6"/>', 14),
    /** Casilla vacía (popover de días). */
    circle: SVG('<circle cx="12" cy="12" r="7.4"/>', 14),
    /** Chevron hacia abajo (caret de los selectores). */
    chevronDown: SVG('<path d="m6.5 9.5 5.5 5.5 5.5-5.5"/>', 14),
    /** Fuera del periodo lectivo (calendario). */
    calendario: SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>', 22),
  };

  interface CategoryItem { id: number; nombre: string; activo?: boolean; }
  interface EstudianteAsistencia { id: number; nombre: string; codigo: string; sexo: string; estado: string | null; observacion: string | null; }
  interface DiaEstado { estado: string | null; observacion: string | null; }
  interface DiaSinClase { id: number; colegio_id: number; grado_id: number | null; seccion_id: number | null; fecha: string; descripcion: string; }
  interface ColegioDiasAsistencia {
    colegioId: number; lunes: boolean; martes: boolean; miercoles: boolean;
    jueves: boolean; viernes: boolean; sabado: boolean; domingo: boolean;
  }

  /** Fila del reporte que devuelve `get_asistencia_rango` (solo exportación). */
  interface AsistenciaReporteItem {
    id: number; nombre: string; sexo: string;
    fechas: string[]; observaciones?: string[];
  }

  /** Estudiante con su grilla de días; es la fila que renderiza la tabla. */
  interface EstudianteMulti { id: number; nombre: string; codigo: string; sexo: string; dias: Record<string, DiaEstado>; }

  // Visible = la página contenedora está activa Y este es el sub-tab seleccionado.
  // Controla el registro del back-handler y el refresco silencioso al volver a verse.
  // `modo` decide si esta misma página es toma de asistencia (lectura/escritura)
  // o informe (solo lectura + exportar/imprimir): un único componente para no
  // mantener dos copias de la tabla, los filtros y las estadísticas.
  let {
    modo = "tomar",
    visible = true,
    onModoChange = () => {},
  }: {
    modo?: "tomar" | "informe";
    visible?: boolean;
    /** El dueño del estado es el wrapper (AsistenciaMainPage): el control
     *  segmentado de la barra de filtros solo avisa del cambio. */
    onModoChange?: (m: "tomar" | "informe") => void;
  } = $props();

  let anos: CategoryItem[] = $state([]);
  let colegios: CategoryItem[] = $state([]);
  let grados: CategoryItem[] = $state([]);
  let secciones: CategoryItem[] = $state([]);

  let selectedAno = $state(Number(localStorage.getItem("selectedAno")) || 0);
  let showAnoDropdown = $state(localStorage.getItem('stp_show_ano_dropdown') !== 'false');
  let selectedColegio = $state(Number(localStorage.getItem("selectedColegio")) || 0);
  let selectedGrado = $state(Number(localStorage.getItem("selectedGrado")) || 0);
  let selectedSeccion = $state(Number(localStorage.getItem("selectedSeccion")) || 0);
  let selectedSexo = $state(localStorage.getItem("selectedSexo") || "");
  let selectedFecha = $state(sessionStorage.getItem("asistencia_selectedFecha_v2") || sessionStorage.getItem("asistencia_selectedFecha") || getLocalDateISOString());
  let searchTerm = $state("");

  let colegioConfig: any = $state(null);
  let isFechaHabilitada = $state(true);
  /**
   * School-year periods keyed by year name, loaded from `app_settings` via
   * `get_periodos_ano_lectivo`. The authoritative rule lives in Go/Java; this
   * copy only decides whether the page should present the date as a day that
   * asks for attendance.
   */
  let periodosAno = $state<Record<string, { inicio: string; fin: string }>>({});
  /** Lets the teacher record a day outside the period on purpose. */
  let forzarFueraPeriodo = $state(false);
  let estudiantes: EstudianteAsistencia[] = $state([]);
  let loading = $state(false);
  let saving = $state(false);
  let hasUnsavedChanges = $derived(hayDiffDiario() || hayDiffMulti());
  let pendingRefreshOnSave = $state(false);
  let selectedStudentDetail: EstudianteAsistencia | null = $state(null);
  let showSummaryModal = $state<{ show: boolean; type: string; stats: { total: number; m: number; f: number } | null }>({ show: false, type: "", stats: null });

  // ── Snapshot del SERVIDOR (sin borrador) para detectar diffs reales ──
  // Un toggle P→null vuelve al estado original → ya NO cuenta como cambio.
  const norm = (e: string | null | undefined) => (e === '-' ? null : e ?? null);
  let originalDiario = $state<Record<number, { estado: string | null; observacion: string }>>({});
  let originalMulti = $state<Record<string, { estado: string | null; observacion: string }>>({});

  function hayDiffDiario(): boolean {
    for (const est of estudiantes) {
      const o = originalDiario[est.id];
      if (!o) continue;
      if (norm(est.estado) !== norm(o.estado) || (est.observacion || '') !== (o.observacion || '')) return true;
    }
    return false;
  }

  function hayDiffMulti(): boolean {
    for (const est of estudiantesMulti) {
      for (const f of fechasPeriodo) {
        const o = originalMulti[`${est.id}|${f}`];
        if (!o) continue;
        const dDraft = draftMulti[est.id]?.[f];
        const effEstado = dDraft?.estado !== undefined ? dDraft.estado : (est.dias[f]?.estado ?? null);
        const effObs = dDraft?.observacion ?? est.dias[f]?.observacion ?? '';
        if (norm(effEstado) !== norm(o.estado) || (effObs || '') !== (o.observacion || '')) return true;
      }
    }
    return false;
  }

  /** Tras un guardado exitoso: el estado actual pasa a ser la nueva referencia. */
  function capturarOriginalDiario() {
    const snap: Record<number, { estado: string | null; observacion: string }> = {};
    for (const est of estudiantes) snap[est.id] = { estado: norm(est.estado), observacion: est.observacion || '' };
    originalDiario = snap;
  }

  function capturarOriginalMulti() {
    const snap: Record<string, { estado: string | null; observacion: string }> = {};
    for (const est of estudiantesMulti) {
      for (const f of fechasPeriodo) {
        snap[`${est.id}|${f}`] = { estado: norm(est.dias[f]?.estado), observacion: est.dias[f]?.observacion || '' };
      }
    }
    originalMulti = snap;
  }

  $effect(() => {
    if (!visible) return;
    if (selectedStudentDetail) {
      return registerBackHandler(() => { selectedStudentDetail = null; return true; });
    }
  });

  $effect(() => {
    if (!visible || !showSummaryModal.show) return;
    return registerBackHandler(() => { showSummaryModal = { ...showSummaryModal, show: false }; return true; });
  });

  $effect(() => {
    if (!visible || !obsModalStudent) return;
    return registerBackHandler(() => { obsModalStudent = null; expandedObs = {}; return true; });
  });

  // Vista previa de impresión (informe): Escape/back la cierra igual que el ✕.
  $effect(() => {
    if (!visible || !printHtml) return;
    return registerBackHandler(() => { printHtml = null; return true; });
  });

  // Refresco silencioso al volver a verse (transición oculto → visible)
  let wasVisible = visible;
  $effect(() => {
    const nowVisible = visible;
    const prev = wasVisible;
    wasVisible = nowVisible;
    if (!nowVisible || prev) return;
    // The period may have been edited in Settings while this tab was hidden.
    void cargarPeriodosAno();
    if (selectedAno && selectedColegio && selectedGrado && selectedSeccion) {
      refreshingSilent = true;
      untrack(() => {
        if (periodoEfectivo === "diario") {
          if (selectedFecha && isFechaHabilitada) fetchEstudiantes();
        } else {
          fetchEstudiantesMulti();
        }
      });
    }
  });
  let expandedObs: Record<number, boolean> = $state({});
  let obsModalStudent: EstudianteAsistencia | null = $state(null);
  let refreshingSilent = $state(false);
  let skipNextRefresh = $state(false);
  let monthlyPcts = $state<Record<number, number>>({});

  // Cambio de sub-tab (tomar ↔ informe): cierra los popovers propios de cada
  // modo y recarga con el rango nuevo. Hace falta porque el informe corta el mes
  // en curso en hoy, así que lo que había en pantalla ya no sirve.
  let wasModo = modo;
  $effect(() => {
    const m = modo;
    const prev = wasModo;
    wasModo = m;
    if (m === prev) return;
    cerrarPopSinClases();
    cerrarPopSemana();
    cerrarPopSel();
    if (selectedAno && selectedColegio && selectedGrado && selectedSeccion) {
      refreshingSilent = true;
      untrack(() => {
        if (periodoEfectivo === "diario") {
          if (selectedFecha && isFechaHabilitada) fetchEstudiantes();
        } else {
          fetchEstudiantesMulti();
        }
      });
    }
  });

  let isMobile = $state(false);
  let isAndroid = $state(/Android/i.test(navigator.userAgent));
  /**
   * ¿Estamos en la UI ancha de escritorio?
   *
   * Antes esto era `isWindows = /Windows/i.test(navigator.userAgent)`, y como la
   * variable se usaba acá para elegir entre la versión ancha y la de teléfono,
   * en Linux de escritorio caía siempre en la angosta: aparecía el menú de
   * marcado diario en vez de los popovers con selector de días, el período
   * predeterminado era "diario" y los modales se medían con 320px.
   *
   * La pregunta correcta NO es "¿soy Windows?" sino "¿soy un teléfono?": en
   * este archivo el otro lado del `if` siempre fue el flujo de Android.
   */
  let esEscritorio = $derived(!isAndroid);
  let isAndroidMobile = $derived(isAndroid || (isMobile && !esEscritorio));

  /**
   * Opciones del botón Guardar. Se declaran una vez porque en Android se renderiza
   * justo después del selector de fecha (que es lo que se está marcando) y en
   * Windows al final de la cinta, junto al resto de acciones.
   */
  let optsGuardar = $derived({
    onclick: handleManualSave,
    disabled: !hasUnsavedChanges || saving,
    icono: saving ? '⏳' : '',
    etiqueta: saving ? t('asis.btn.guardandoCorto') : t('comun.guardar'),
    tono: 'verde' as const,
    title: t('asis.btn.guardar'),
  });
  let pageVisible = $state(true);

  // Ancho de los modales (Sin Clases / Semana): más grande y cómodo en Windows,
  // ajustado al viewport en móvil para no salirse de pantalla.
  const modalCardWidth = esEscritorio ? 'min(480px, calc(100vw - 64px))' : 'min(320px, calc(100vw - 32px))';

  let draft: Record<number, { estado: string | null; observacion: string | null }> = {};

  type AsistenciaPeriodo = "diario" | "semanal" | "mensual";
  /**
   * El período por defecto depende de la plataforma, y solo si no hay nada
   * guardado: la preferencia del usuario se respeta siempre.
   *
   *  - Windows: Mensual. La pantalla es ancha y ver el mes entero es lo útil.
   *  - Android: Diario. En un teléfono el día es la unidad de trabajo, y encima
   *    es el único modo donde el botón "Rellenar/Limpiar" no ofrece elegir
   *    días, así que el flujo se mantiene simple.
   *
   * En Windows el filtro Diario no se ofrece. Si quedó persistido "diario" desde
   * Android o de una versión anterior, se migra a Mensual en vez de dejar el
   * selector sin opción coincidente.
   */
  let periodo = $state<AsistenciaPeriodo>((() => {
    const guardado = localStorage.getItem("asistencia_periodo") as AsistenciaPeriodo | null;
    // Mismo criterio que `esEscritorio`: en escritorio (Windows, Linux o macOS)
    // el predeterminado es mensual, porque la pantalla entra el selector.
    const enEscritorio = !/Android/i.test(navigator.userAgent);
    if (guardado === "diario" && enEscritorio) return "mensual";
    return guardado || (enEscritorio ? "mensual" : "diario");
  })());

  /** ¿Estamos en el sub-tab Informe? (solo lectura + exportar/imprimir) */
  let enInforme = $derived(modo === "informe");
  /**
   * El informe no ofrece "Diario": ahí lo más corto es la semana. El valor
   * persistido sigue siendo `periodo` tal cual, así que volver a Tomar
   * asistencia restaura el "diario" que el usuario había elegido.
   *
   * Todas las comparaciones de este archivo usan `periodoEfectivo`, nunca
   * `periodo` crudo: así un solo `if` decide si corren los caminos de marcado
   * (diario) o los de grilla (semanal/mensual) en ambos modos.
   */
  let periodoEfectivo = $derived<AsistenciaPeriodo>(enInforme && periodo === "diario" ? "semanal" : periodo);


  let estudiantesMulti: EstudianteMulti[] = $state([]);
  /**
   * Días hábiles del período, ya sin los marcados "sin clases".
   *
   * Es un `$derived` y NO un `$state` que se llene dentro de `fetchEstudiantesMulti`:
   * ese fetch va en `untrack()`, así que asignar ahí dejaba la lista congelada con
   * los `diasSinClases` previos. Al entrar a semanal/mensual, la carga de
   * estudiantes corría antes de que llegaran las marcas del período nuevo, el día
   * sin clases entraba en la lista y se veía como marcable; solo se corregía al
   * recargar. Derivado, reacciona a `diasSinClases` y a `colegioConfig`.
   */
  let fechasPeriodo = $derived(getDiasHabilitados(getFechasPeriodo()));
  let draftMulti: Record<number, Record<string, DiaEstado>> = $state({});
  let mesSeleccionado = $state(new Date().getMonth() + 1);
  let anoSeleccionado = $state(new Date().getFullYear());
  /**
   * El año calendario del mes sigue al año lectivo: ya no hay un segundo
   * selector de año, el de "Año Lectivo" es el único que se elige.
   */
  $effect(() => {
    const n = Number(anos.find(a => a.id === selectedAno)?.nombre);
    if (Number.isFinite(n) && n > 1900) anoSeleccionado = n;
  });

  /**
   * Period of the calendar year being shown, keyed by NAME like the Go side.
   * Empty when that year has no period: it restricts nothing (fail-open).
   */
  let periodoAnoVisible = $derived(periodosAno[String(anoSeleccionado)] ?? { inicio: '', fin: '' });

  /** First and last day ('YYYY-MM-DD') of month `m` of the shown year. */
  function rangoMesISO(m: number): { inicio: string; fin: string } {
    const dos = (n: number) => String(n).padStart(2, '0');
    const ultimo = new Date(anoSeleccionado, m, 0).getDate();
    return {
      inicio: `${anoSeleccionado}-${dos(m)}-01`,
      fin: `${anoSeleccionado}-${dos(m)}-${dos(ultimo)}`,
    };
  }

  /**
   * True when the block [inicio, fin] touches the visible school-year period.
   *
   * Months and weeks fully outside the period are not offered: picking one
   * would only show the "outside the period" notice, so the dropdown stops at
   * the school calendar. A block that overlaps partially is kept — the grid
   * itself hides the days that fall outside.
   */
  function rangoTocaPeriodo(inicio: string, fin: string): boolean {
    const p = periodoAnoVisible;
    if (!p.inicio && !p.fin) return true;
    if (p.inicio && fin < p.inicio) return false;
    if (p.fin && inicio > p.fin) return false;
    return true;
  }
  let mesesOptions = $derived(
    Array.from({ length: 12 }, (_, i) => {
      const raw = new Date(2000, i, 1).toLocaleDateString(tagLocale(), { month: 'long' });
      return { value: i + 1, label: raw.charAt(0).toUpperCase() + raw.slice(1) };
    }).filter(m => {
      const r = rangoMesISO(m.value);
      return rangoTocaPeriodo(r.inicio, r.fin);
    })
  );

  // La lista filtrada (búsqueda) va ANTES de las estadísticas: las tarjetas se
  // calculan sobre ella, y TS exige que el `let` exista antes de leerse.
  let filteredEstudiantes = $derived(estudiantes.filter(est => est.nombre.toLowerCase().includes(searchTerm.toLowerCase())));
  let filteredEstudiantesMulti = $derived(estudiantesMulti.filter(est => est.nombre.toLowerCase().includes(searchTerm.toLowerCase())));

  /**
   * Estadísticas sobre la lista YA filtrada (búsqueda + sexo): cambiar un filtro
   * tiene que cambiar los totales, si no las tarjetas contradicen la tabla.
   * En diario se cuentan estudiantes del día; en grilla (semanal/mensual) se
   * cuentan pares estudiante×día.
   */
  let totalEstudiantes = $derived(filteredEstudiantes.length);
  let totalM = $derived(filteredEstudiantes.filter(e => e.sexo === 'M').length);
  let totalF = $derived(filteredEstudiantes.filter(e => e.sexo === 'F').length);

  function getStats(estado: string | null) {
    const filtered = filteredEstudiantes.filter(e => e.estado === estado);
    return { total: filtered.length, m: filtered.filter(e => e.sexo === 'M').length, f: filtered.filter(e => e.sexo === 'F').length };
  }
  let statsP = $derived(getStats('P'));
  let statsA = $derived(getStats('A'));
  let statsJ = $derived(getStats('J'));
  let asistenciaPct = $derived(totalEstudiantes > 0 ? Math.round(statsP.total / totalEstudiantes * 100) : 0);
  let totalPosibleMulti = $derived(filteredEstudiantesMulti.length * fechasPeriodo.length);

  // ── Modo semanal: popover mes + semanas ──
  const pad2 = (n: number) => String(n).padStart(2, '0');
  function lunesDeISO(iso: string): string {
    const b = new Date(iso + "T12:00:00");
    const off = (b.getDay() + 6) % 7;
    b.setDate(b.getDate() - off);
    return `${b.getFullYear()}-${pad2(b.getMonth() + 1)}-${pad2(b.getDate())}`;
  }
  function sumaDiasISO(iso: string, n: number): string {
    const d = new Date(iso + "T12:00:00");
    d.setDate(d.getDate() + n);
    return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
  }
  /**
 * `01/09` -> `01/Sep`.
 *
 * Antes era un `slice` crudo sobre el ISO. Pasaba por alto el idioma activo (el
 * mes siempre salía en inglés porque el slice era del número) y no aplicaba el
 * formato estándar de la app. Ahora sale del módulo central.
 */
function fmtDM(iso: string): string {
    return fmtFechaCorta(iso, getLocale()) || iso;
  }

  interface SemanaOpt { n: number; lunes: string; domingo: string; rango: string }

  // Semanas del mes seleccionado — DERIVED PURO (sin efectos que escriban):
  // un $effect que lee+escribe selectedFecha aquí creaba un bucle que rompía
  // la reactividad del componente (selects congelados, semanas vacías).
  let semanasOpts = $derived.by(() => {
    const primerDia = `${anoSeleccionado}-${pad2(mesSeleccionado)}-01`;
    const off = (new Date(primerDia + 'T12:00:00').getDay() + 6) % 7;
    const lunes0 = sumaDiasISO(primerDia, -off);
    const finISO = sumaDiasISO(`${anoSeleccionado}-${pad2(mesSeleccionado)}-${new Date(anoSeleccionado, mesSeleccionado, 0).getDate()}`, 0);

    const opts: SemanaOpt[] = [];
    let lu = lunes0;
    let n = 1;
    while (lu <= finISO) {
      const dom = sumaDiasISO(lu, 6);
      opts.push({ n, lunes: lu, domingo: dom, rango: `${fmtDM(lu)} – ${fmtDM(dom)}` });
      lu = sumaDiasISO(lu, 7);
      n++;
    }
    // Weeks fully outside the school-year period are not offered, and the rest
    // are renumbered 1..n: the grid numbers its blocks over the visible period,
    // so a month cut by the period must not start at "semana 3".
    return opts
      .filter(s => rangoTocaPeriodo(s.lunes, s.domingo))
      .map((s, i) => ({ ...s, n: i + 1 }));
  });

  let popSemanaAbierta = $state(false);
  let popRootEl: HTMLElement | null = $state(null);

  let semanaActiva = $derived(
    semanasOpts.find(s => selectedFecha >= s.lunes && selectedFecha <= sumaDiasISO(s.lunes, 6))?.n ?? 1
  );

  /**
   * Keep the selected month inside the offer. The period (or a change of school
   * year) can remove the month that was selected; snapping to the closest
   * available one beats leaving the select blank.
   */
  $effect(() => {
    if (mesesOptions.length === 0) return;
    if (mesesOptions.some(m => m.value === mesSeleccionado)) return;
    const anteriores = mesesOptions.filter(m => m.value < mesSeleccionado);
    const anterior = anteriores.length > 0 ? anteriores[anteriores.length - 1] : mesesOptions[0];
    mesSeleccionado = anterior.value;
  });

  /** Is there an offered month before/after the selected one? */
  let hayMesAnterior = $derived.by(() => {
    const i = mesesOptions.findIndex(m => m.value === mesSeleccionado);
    return i > 0;
  });
  let hayMesSiguiente = $derived.by(() => {
    const i = mesesOptions.findIndex(m => m.value === mesSeleccionado);
    return i >= 0 && i < mesesOptions.length - 1;
  });

  /**
   * First day of the week that starts at `lunes` and is inside the school-year
   * period. The Monday itself may be outside (the period started mid-week), so
   * anchoring the selection on it would land on a day with nothing to show.
   */
  function primerDiaSemanaEnPeriodo(lunes: string): string {
    for (let i = 0; i < 7; i++) {
      const dia = sumaDiasISO(lunes, i);
      if (enPeriodoLectivo(dia)) return dia;
    }
    return lunes;
  }

  function elegirSemana(s: SemanaOpt) {
    selectedFecha = primerDiaSemanaEnPeriodo(s.lunes);
    popSemanaAbierta = false;
  }

  /**
   * Moves the weekly popover to the previous/next OFFERED month.
   *
   * It used to add/subtract one month and roll the year over, which walked into
   * months the school-year period excludes (and silently changed the calendar
   * year, which now belongs to the school year). Now it moves inside the offer
   * and does nothing at either end.
   */
  function cambiarMesSem(d: number) {
    const disponibles = mesesOptions.map(m => m.value);
    if (disponibles.length === 0) return;
    const idx = disponibles.indexOf(mesSeleccionado);
    const destino = idx === -1
      ? disponibles[0]
      : disponibles[Math.min(Math.max(idx + d, 0), disponibles.length - 1)];
    if (destino === mesSeleccionado) return;
    mesSeleccionado = destino;
    const s0 = semanasOpts[0];
    if (s0 && !(selectedFecha >= s0.lunes && selectedFecha <= sumaDiasISO(s0.lunes, 6))) {
      selectedFecha = primerDiaSemanaEnPeriodo(s0.lunes);
    }
  }

  /**
   * Cambia el mes desde el dropdown del filtro semanal: conserva el número de
   * semana activo si el mes destino lo tiene (semana 3 → semana 3), si no cae
   * a la última disponible. Sin esto, el dropdown cambiaría solo el mes y
   * `selectedFecha` quedaría apuntando a la semana del mes anterior.
   */
  function elegirMesSemanal(m: number) {
    const nSem = semanaActiva;
    mesSeleccionado = m;
    const opts = semanasOpts;
    const objetivo = opts.find(s => s.n === Math.min(nSem, opts.length)) ?? opts[0];
    if (objetivo && !(selectedFecha >= objetivo.lunes && selectedFecha <= sumaDiasISO(objetivo.lunes, 6))) {
      selectedFecha = primerDiaSemanaEnPeriodo(objetivo.lunes);
    }
  }

  function cerrarPopSemana() { popSemanaAbierta = false; }

  // Cierre por clic fuera + Back de Android
  $effect(() => {
    if (!popSemanaAbierta) return;
    const fuera = (e: Event) => {
      if (popRootEl && !popRootEl.contains(e.target as Node)) cerrarPopSemana();
    };
    document.addEventListener('pointerdown', fuera, true);
    return () => document.removeEventListener('pointerdown', fuera, true);
  });
$effect(() => {
    if (!visible || !popSemanaAbierta) return;
      return registerBackHandler(() => { cerrarPopSemana(); return true; });
  });

  // ── Estados P/A/J ──
  // NO hay popover por celda: el marcado se hace directamente con los botones del
  // mouse sobre el recuadro de estado (ver `handleMouseEstadoClick`) y en Android
  // con el toque. El popover por hover se elimino (2026-10): aparecia al pasar el
  // cursor, tambien sobre el input de observacion (`.celda-estado:hover` incluye
  // el input), y competia con la edicion del texto.
  //
  // `$derived` porque `label` se traduce: el `id` ('P'/'A'/'J') es el valor de
  // dominio que viaja a la BD y NO se traduce, solo la etiqueta.
  const ESTADOS_PAJ = $derived([
    { id: 'P' as const, label: t('asis.estado.presente'), color: 'var(--success)', suave: 'color-mix(in srgb, var(--success) 12%, transparent)', suaveHover: 'color-mix(in srgb, var(--success) 22%, transparent)', borde: 'color-mix(in srgb, var(--success) 36%, transparent)', fondo: 'var(--success)', texto: 'var(--text-primary)', icono: ICONO.presente },
    { id: 'A' as const, label: t('asis.estado.ausente'), color: 'var(--danger)', suave: 'color-mix(in srgb, var(--danger) 12%, transparent)', suaveHover: 'color-mix(in srgb, var(--danger) 22%, transparent)', borde: 'color-mix(in srgb, var(--danger) 36%, transparent)', fondo: 'var(--danger)', texto: 'var(--text-primary)', icono: ICONO.ausente },
    { id: 'J' as const, label: t('asis.estado.justificado'), color: 'var(--warning)', suave: 'color-mix(in srgb, var(--warning) 12%, transparent)', suaveHover: 'color-mix(in srgb, var(--warning) 22%, transparent)', borde: 'color-mix(in srgb, var(--warning) 36%, transparent)', fondo: 'var(--warning)', texto: 'var(--text-primary)', icono: ICONO.justificado },
  ]);

  // ── Popover de acciones masivas sobre el período (Rellenar / Limpiar) ──
  // Mismo patrón que el popover de Acciones de NotasPage: un BotonMod que ancla
  // un panel `fixed` con las acciones dentro. Antes eran varios BotonMod sueltos
  // en la cinta de filtros y, con todos los chips desplegables, la fila se iba de
  // ancho.
  //
  // "Rellenar" va en dos pasos (estado y después QUÉ DÍAS) porque es selectivo:
  // solo celdas vacías. "Limpiar" entra directo a la lista de días, que es lo
  // único que hay que decidir. Ambos escriben directo en la base, sin pasar por
  // el borrador.
  //
  // Solo en Windows. Android trabaja con período DIARIO: no hay semana ni mes que
  // elegir, así que conserva el comportamiento directo del día completo.
  const ANCHO_POP_MASIVOS = 268;
  type PopSel = {
    x: number;
    y: number;
    abajo: string;
    modo: 'rellenar' | 'limpiar';
    paso: 'estado' | 'fechas';
    estado: 'P' | 'A' | 'J' | null;
    /** Fechas elegidas en el paso 2. */
    fechas: Set<string>;
  };
  let popSel = $state<PopSel | null>(null);
  let popSelPanelEl = $state<HTMLDivElement | null>(null);
  let popSelBtn = $state<HTMLElement | null>(null);
  /** Ref del BotonMod disparador, para anclar el panel. */
  let popSelBtnEl = $state<HTMLElement | null>(null);
  /** Ref del BotonMod "Limpiar", que abre el mismo panel en modo limpiar. */
  let popLimpiarBtnEl = $state<HTMLElement | null>(null);
  let masivosGuardando = $state(false);

  function togglePopSel(btn: HTMLElement, modo: 'rellenar' | 'limpiar') {
    if (popSel) { cerrarPopSel(); return; }
    const r = btn.getBoundingClientRect();
    if (!r) { console.warn('[Masivos] botón sin referencia; no se puede anclar el popover'); return; }
    const altoEstimado = 220;
    const abreArriba = r.bottom + altoEstimado > window.innerHeight && r.top > altoEstimado;
    popSelBtn = btn;
    popSel = {
      x: Math.max(8, Math.min(Math.round(r.left), window.innerWidth - ANCHO_POP_MASIVOS - 8)),
      y: abreArriba ? 0 : Math.round(r.bottom + 4),
      abajo: abreArriba ? `${Math.round(window.innerHeight - r.top + 4)}px` : 'auto',
      modo,
      paso: modo === 'limpiar' ? 'fechas' : 'estado',
      estado: null,
      fechas: new Set(),
    };
  }

  function cerrarPopSel() { popSel = null; popSelBtn = null; }

  /** Pasa al paso 2 con el estado elegido. */
  function pasoFechas(estado: 'P' | 'A' | 'J') {
    if (!popSel) return;
    popSel = { ...popSel, paso: 'fechas', estado, fechas: new Set() };
  }

  function volverAEstado() {
    if (!popSel) return;
    popSel = { ...popSel, paso: 'estado', estado: null, fechas: new Set() };
  }

  function alternarFecha(fecha: string) {
    if (!popSel) return;
    const fechas = new Set(popSel.fechas);
    if (fechas.has(fecha)) fechas.delete(fecha); else fechas.add(fecha);
    popSel = { ...popSel, fechas };
  }

  function elegirTodasLasFechas() {
    if (!popSel) return;
    popSel = { ...popSel, fechas: new Set(diasSeleccionables) };
  }

  function elegirNinguna() {
    if (!popSel) return;
    popSel = { ...popSel, fechas: new Set() };
  }

  /**
   * Días que el selector de "Rellenar" ofrece: los hábiles del colegio, sin los
   * días marcados sin clases.
   *
   * Misma expresión que `fechasPeriodo` (ambas `$derived`, calculadas al vuelo
   * sobre `colegioConfig` + `diasSinClases`). Se deja aparte por nombre: esta
   * lista es la de "qué se puede rellenar", no la de las columnas del período.
   *
   * Tampoco se cruza con las claves de `est.dias`: el servidor solo devuelve los
   * días que YA tienen registro, así que una celda vacía no aparece ahí. Cruzar
   * dejaría la lista vacía justo cuando es cuando hay algo que rellenar.
   */
  let diasSeleccionables = $derived(getDiasHabilitados(getFechasPeriodo()));

  /**
   * Días del período agrupados por semana (mismo criterio que la tabla, con el
   * primer día hábil del colegio). En mensual son bloques de 5-6 días; en
   * semanal, un solo bloque. Se muestran los días YA marcados como completos
   * deshabilitados, para que se vea de un vistazo que no hay nada que rellenar.
   */
  let gruposSemanaSel = $derived.by(() => {
    const rellenables = new Set(diasSeleccionables);
    const out: { numero: number; fechas: string[] }[] = [];
    let actual: string[] = [];
    // Se recorre `fechasVisibles` (que INCLUYE los días marcados sin clases) y no
    // `diasSeleccionables`, porque la numeración tiene que ser la misma que la de las
    // columnas de la tabla: `semanasMes` cuenta una semana aunque entera esté sin
    // clases. Armando los grupos sobre los días rellenables, una semana sin
    // clases no generaba grupo y la siguiente se renumeraba (la 5 se veía como 3).
    // Después se descartan, de cada semana, los días que no hay que rellenar.
    let numero = 0;
    const cerrar = () => {
      if (actual.length === 0) return;
      numero++;
      const fechas = actual.filter(f => rellenables.has(f));
      if (fechas.length > 0) out.push({ numero, fechas });
      actual = [];
    };
    fechasVisibles.forEach((fv, i) => {
      if (esInicioSemana(fv.fecha, i > 0 ? fechasVisibles[i - 1].fecha : null)) cerrar();
      actual.push(fv.fecha);
    });
    cerrar();
    return out;
  });

  /** Cuántas asistencias se van a CREAR para un estado en un día dado. */
  function celdasVacias(fecha: string): number {
    return estudiantesMulti.filter(est => {
      // Un día sin registro no está en `est.dias`, y eso ES una celda vacía.
      const actual = est.dias[fecha]?.estado || null;
      return !actual || actual === '-';
    }).length;
  }

  /** Cuántas asistencias tienen estado (y por lo tanto se pueden limpiar). */
  function celdasConEstado(fecha: string): number {
    return estudiantesMulti.filter(est => {
      const actual = est.dias[fecha]?.estado || null;
      return !!actual && actual !== '-';
    }).length;
  }

  /** Celdas que tocaría el modo abierto: vacías para rellenar, con estado para limpiar. */
  function celdasObjetivo(fecha: string): number {
    return popSel?.modo === 'limpiar' ? celdasConEstado(fecha) : celdasVacias(fecha);
  }

  /** Texto del contador de un día, según el modo. */
  function resumenCelda(fecha: string): string {
    const n = celdasObjetivo(fecha);
    if (popSel?.modo === 'limpiar') return n === 0 ? t('notas.elegir.vacio') : t('asis.limpiar.marcadas', { n });
    return n === 0 ? t('asis.celda.completo') : t('asis.celda.vacias', { n });
  }

  /** ¿Ese día tiene algo que hacer en el modo abierto? */
  function diaAccionable(fecha: string): boolean {
    return celdasObjetivo(fecha) > 0;
  }

  /** Total de celdas a tocar con la selección actual. */
  let totalAMarcar = $derived.by(() => {
    if (!popSel) return 0;
    let total = 0;
    popSel.fechas.forEach(f => { total += celdasObjetivo(f); });
    return total;
  });

  /** Hay algo que rellenar en el período (sub del botón "Rellenar"). */
  let hayPendientes = $derived(diasSeleccionables.some(f => celdasVacias(f) > 0));

  /** Hay algo que limpiar en el período (sub del botón "Limpiar"). */
  let hayLimpables = $derived(diasSeleccionables.some(f => celdasConEstado(f) > 0));

  /** Total de asistencias marcadas en el período. */
  let totalMarcadasPeriodo = $derived.by(() => {
    let total = 0;
    for (const fecha of diasSeleccionables) total += celdasConEstado(fecha);
    return total;
  });

  /** Total de celdas vacías en todo el período (sub del botón disparador). */
  let totalPendientes = $derived.by(() => {
    let total = 0;
    for (const fecha of diasSeleccionables) total += celdasVacias(fecha);
    return total;
  });

  /**
   * Rellena SOLO las celdas sin estado en las fechas elegidas y guarda en la
   * base de una sola vez. No toca el borrador: no se pasa por `draftMulti`
   * porque acá no hay nada que revisar, la escritura es inmediata.
   */
  async function aplicarMasivos() {
    const estadoElegido = popSel?.estado;
    if (!estadoElegido) return;
    const fechas = [...popSel!.fechas];
    if (fechas.length === 0) return;
    const registros: Array<{ estudianteId: number; fecha: string; estado: string; observacion: string }> = [];
    // Celdas efectivamente rellenadas, para dejar el borrador consistente.
    const escritas: Array<{ estId: number; fecha: string; observacion: string }> = [];
    for (const fecha of fechas) {
      for (const est of estudiantesMulti) {
        const actual = est.dias[fecha]?.estado || null;
        if (actual && actual !== '-') continue; // ya tiene estado: no se pisa
        // La observación sale del borrador si hay algo escrito sin guardar: si se
        // usara la del servidor, escribir acá borraría lo que el usuario escribió.
        const obsDraft = draftMulti[est.id]?.[fecha]?.observacion;
        const observacion = obsDraft !== undefined ? obsDraft : (est.dias[fecha]?.observacion || '');
        registros.push({ estudianteId: est.id, fecha, estado: estadoElegido, observacion: observacion || '' });
        escritas.push({ estId: est.id, fecha, observacion: observacion || '' });
      }
    }
    if (registros.length === 0) {
      await bridge.emit("show-toast", { message: t('asis.masivo.sinVacias'), type: 'warning' });
      return;
    }
    const rango = fechas.length === 1
      ? fmtDM(fechas[0])
      : `${fmtDM(fechas[0])} ${t('asis.masivo.al')} ${fmtDM(fechas[fechas.length - 1])}`;
    const etiqueta = estadoElegido === 'P'
      ? t('asis.estado.presente')
      : estadoElegido === 'A'
        ? t('asis.estado.ausente')
        : t('asis.estado.justificado');
    const ok = await bridge.dialog.ask(
      t('asis.masivo.confirmarMsg', {
        n: registros.length,
        estado: etiqueta,
        codigo: estadoElegido,
        rango,
        dias: fechas.length,
        estudiantes: estudiantesMulti.length,
      }),
      {
        title: t('asis.masivo.marcarTitulo', { estado: etiqueta }),
        kind: 'info',
        okLabel: t('asis.masivo.siMarcar'),
        cancelLabel: t('comun.cancelar'),
      }
    );
    if (!ok) return;
    masivosGuardando = true;
    try {
      await bridge.invoke('save_asistencia', { records: registros });
      // Reflejar en memoria para que la tabla muestre el resultado sin recargar.
      const porFecha = new Set(fechas);
      estudiantesMulti = estudiantesMulti.map(est => {
        const dias = { ...est.dias };
        for (const fecha of porFecha) {
          const actual = dias[fecha]?.estado || null;
          if (actual && actual !== '-') continue;
          dias[fecha] = { ...dias[fecha], estado: estadoElegido, observacion: dias[fecha]?.observacion || '' };
        }
        return { ...est, dias };
      });
      // Sincronizar SOLO las celdas escritas. No se vacía el borrador entero: ahí
      // pueden quedar marcas manuales de otros días que todavía no se guardaron, y
      // borrarlas las perdería. Al dejar el borrador igual a lo recién guardado, un
      // Guardar posterior no intenta borrar estas filas.
      for (const w of escritas) {
        if (!draftMulti[w.estId]) draftMulti[w.estId] = {};
        draftMulti[w.estId][w.fecha] = { estado: estadoElegido, observacion: w.observacion };
      }
      syncDraftMultiToStorage();
      capturarOriginalMulti();
      await bridge.emit('show-toast', { message: t('asis.masivo.exito', { n: registros.length, estado: etiqueta }), type: 'success' });
      onDataChange('asistencia', { immediate: true });
      skipNextRefresh = true;
      await bridge.emit('asistencia-updated');
      cerrarPopSel();
    } catch (error) {
      console.error('Error marcando asistencias masivamente:', error);
      await bridge.emit('show-toast', { message: t('asis.error.guardar', { msg: String(error) }), type: 'error' });
    } finally { masivosGuardando = false; }
  }

  /**
   * Vacía las celdas marcadas de los días elegidos y borra esas filas de la
   * base, en una sola pasada.
   *
   * `asistencia.estado` es NOT NULL con CHECK, así que no existe una fila sin
   * estado: vaciar una celda implica borrar la fila, y con ella se va también la
   * observación de ese día. Por eso el diálogo lo dice explícitamente.
   *
   * Solo se borra lo que estaba en el servidor (`originalMulti`, que es el
   * snapshot previo al borrador). Una marca hecha a mano y todavía sin guardar
   * no tiene fila: se quita del borrador y de la memoria, sin tocar la base.
   */
  async function aplicarLimpiar() {
    const fechas = [...(popSel?.fechas ?? [])];
    if (fechas.length === 0) return;
    // Ids a borrar por fecha, y celdas a vaciar en memoria.
    const borrarPorFecha: Record<string, number[]> = {};
    const aVaciar: Array<{ estId: number; fecha: string }> = [];
    for (const fecha of fechas) {
      for (const est of estudiantesMulti) {
        const efectivo = est.dias[fecha]?.estado || null;
        if (!efectivo || efectivo === '-') continue; // ya vacía
        const snap = originalMulti[`${est.id}|${fecha}`];
        const enServidor = !!snap?.estado && snap.estado !== '-';
        if (enServidor) (borrarPorFecha[fecha] ||= []).push(est.id);
        aVaciar.push({ estId: est.id, fecha });
      }
    }
    if (aVaciar.length === 0) {
      await bridge.emit('show-toast', { message: t('asis.limpiar.vacias'), type: 'warning' });
      return;
    }
    const rango = fechas.length === 1
      ? fmtDM(fechas[0])
      : `${fmtDM(fechas[0])} ${t('asis.masivo.al')} ${fmtDM(fechas[fechas.length - 1])}`;
    const enServidor = aVaciar.filter(v => !!originalMulti[`${v.estId}|${v.fecha}`]?.estado).length;
    const ok = await bridge.dialog.ask(
      t('asis.limpiar.confirmarMsg', {
        n: aVaciar.length,
        rango,
        dias: fechas.length,
        estudiantes: estudiantesMulti.length,
        aviso: enServidor > 0 ? t('asis.limpiar.avisoServidor', { n: enServidor }) : '',
      }),
      {
        title: t('asis.limpiar.btn'),
        kind: 'warning',
        okLabel: t('asis.limpiar.confirmar'),
        cancelLabel: t('comun.cancelar'),
      }
    );
    if (!ok) return;
    masivosGuardando = true;
    try {
      for (const [fecha, ids] of Object.entries(borrarPorFecha)) {
        await bridge.invoke('delete_asistencia_batch', { estudianteIds: ids, fecha });
      }
      const porPareja = new Set(aVaciar.map(v => `${v.estId}|${v.fecha}`));
      estudiantesMulti = estudiantesMulti.map(est => {
        const dias = { ...est.dias };
        for (const fecha of fechas) {
          if (!porPareja.has(`${est.id}|${fecha}`)) continue;
          dias[fecha] = { estado: null, observacion: null };
        }
        return { ...est, dias };
      });
      for (const v of aVaciar) {
        if (!draftMulti[v.estId]) draftMulti[v.estId] = {};
        draftMulti[v.estId][v.fecha] = { estado: null, observacion: null };
      }
      syncDraftMultiToStorage();
      capturarOriginalMulti();
      await bridge.emit('show-toast', { message: t('asis.limpiar.exito', { n: aVaciar.length }), type: 'success' });
      onDataChange('asistencia', { immediate: true });
      skipNextRefresh = true;
      await bridge.emit('asistencia-updated');
      cerrarPopSel();
    } catch (error) {
      console.error('Error limpiando asistencias:', error);
      await bridge.emit('show-toast', { message: t('asis.error.limpiar', { msg: String(error) }), type: 'error' });
    } finally { masivosGuardando = false; }
  }

  $effect(() => {
    if (!popSel) return;
    const onPointerDown = (ev: PointerEvent) => {
      // `nodo` y no `t`: ver la nota en el handler equivalente de arriba.
      const nodo = ev.target as Node | null;
      if (nodo && (popSelPanelEl?.contains(nodo) || popSelBtn?.contains(nodo))) return;
      cerrarPopSel();
    };
    const onKey = (ev: KeyboardEvent) => { if (ev.key === 'Escape') cerrarPopSel(); };
    window.addEventListener('pointerdown', onPointerDown, true);
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', cerrarPopSel);
    return () => {
      window.removeEventListener('pointerdown', onPointerDown, true);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', cerrarPopSel);
    };
  });

  $effect(() => {
    if (!visible || !popSel) return;
    return registerBackHandler(() => { cerrarPopSel(); return true; });
  });

  let nombreMesSel = $derived(
    ['Enero','Febrero','Marzo','Abril','Mayo','Junio','Julio','Agosto','Septiembre','Octubre','Noviembre','Diciembre'][mesSeleccionado - 1] ?? ''
  );

  /** Contadores del encabezado: los del modo diario o los de la grilla. */
  let resumenEncabezado = $derived(
    periodoEfectivo === 'diario'
      ? { total: totalEstudiantes, P: statsP.total, A: statsA.total, J: statsJ.total }
      : {
          total: filteredEstudiantesMulti.length,
          P: getMultiStats('P').total,
          A: getMultiStats('A').total,
          J: getMultiStats('J').total,
        }
  );


  function syncDraftToStorage() {
    if (Object.keys(draft).length > 0) sessionStorage.setItem("asistencia_draft", JSON.stringify(draft));
    else sessionStorage.removeItem("asistencia_draft");
  }

  function syncDraftMultiToStorage() {
    if (Object.keys(draftMulti).length > 0) sessionStorage.setItem("asistencia_draft_multi", JSON.stringify(draftMulti));
    else sessionStorage.removeItem("asistencia_draft_multi");
  }

  function computeWeekDates(baseDate: string): string[] {
    const base = new Date(baseDate + "T12:00:00");
    const day = base.getDay();
    const diff = base.getDate() - day + (day === 0 ? -6 : 1);
    const lunes = new Date(base);
    lunes.setDate(diff);
    const dates: string[] = [];
    for (let i = 0; i < 7; i++) {
      const d = new Date(lunes);
      d.setDate(lunes.getDate() + i);
      dates.push(getLocalDateISOString(d));
    }
    return dates;
  }

  function computeMonthDates(mes: number, ano: number): string[] {
    const primerDia = new Date(ano, mes - 1, 1);
    const ultimoDia = new Date(ano, mes, 0);
    const dates: string[] = [];
    const temp = new Date(primerDia);
    while (temp <= ultimoDia) {
      dates.push(getLocalDateISOString(temp));
      temp.setDate(temp.getDate() + 1);
    }
    return dates;
  }

  /**
   * Fechas del período visible. Es el punto único por el que pasan la grilla,
   * los días sin clases, el borrador y la exportación: si el período cambia,
   * todo cambia con él.
   *
   * También es el punto único donde se aplica el PERIODO DEL AÑO LECTIVO: los
   * días fuera de él no son columnas, no cuentan como pendientes y no se
   * exportan, en diario, semanal y mensual por igual.
   *
   * En el informe el mes en curso termina HOY, no el último día del calendario:
   * anunciar días que aún no tienen asistencia registrada como si fueran datos
   * dejaría el reporte con columnas vacías al final. En Tomar asistencia el mes
   * sí es completo — ahí el futuro es donde se va a marcar.
   */
  function getFechasPeriodo(): string[] {
    // The school-year period applies to EVERY view, not only the daily one:
    // a week or a month that falls outside it has nothing to request, exactly
    // like the dashboard, the pending queries and the Android alarm. The
    // teacher can still bring the days back with the manual override.
    const fechas = fechasCalendario().filter(enPeriodoLectivo);
    if (!enInforme || periodoEfectivo !== "mensual") return fechas;
    const hoy = getLocalDateISOString();
    const corte = fechas.findIndex(f => f > hoy);
    return corte === -1 ? fechas : fechas.slice(0, corte);
  }

  function getDiasHabilitados(fechas: string[]): string[] {
    // Same Sunday fallback as `getDiasHabilitadosBase`: without it a school with
    // no weekly config keeps a Sunday column in the grid and the period never
    // looks fully off. See `sinDomingos`.
    if (!colegioConfig) return sinDomingos(fechas).filter(f => !esDiaSinClases(f));
    const dayNames = ['domingo', 'lunes', 'martes', 'miercoles', 'jueves', 'viernes', 'sabado'];
    return fechas.filter(f => {
      const d = new Date(f + "T12:00:00");
      if (colegioConfig[dayNames[d.getDay()]] === false) return false;
      return !esDiaSinClases(f);
    });
  }

  /**
   * Primer día hábil de la semana según la configuración del colegio, en el
   * formato de `Date.getDay()` (0 = domingo). Un colegio que trabaja de martes a
   * sábado tiene su semana empezando el martes, no el lunes.
   */
  const DIAS_SEMANA = [
    { clave: 'lunes', getDay: 1 }, { clave: 'martes', getDay: 2 },
    { clave: 'miercoles', getDay: 3 }, { clave: 'jueves', getDay: 4 },
    { clave: 'viernes', getDay: 5 }, { clave: 'sabado', getDay: 6 },
    { clave: 'domingo', getDay: 0 },
  ] as const;
  let primerDiaSemana = $derived.by(() => {
    if (!colegioConfig) return 1;
    const d = DIAS_SEMANA.find(x => (colegioConfig as any)[x.clave] !== false);
    return d ? d.getDay : 1;
  });

  /**
   * Primer día de la semana del colegio que contiene `iso`.
   *
   * La semana empieza en el primer día hábil del colegio (`primerDiaSemana`),
   * no siempre en lunes: un colegio de martes a sábado tiene semanas que
   * arrancan el martes.
   */
  function inicioSemanaColegio(iso: string): string {
    const d = new Date(iso + 'T12:00:00');
    const delta = (d.getDay() - primerDiaSemana + 7) % 7;
    d.setDate(d.getDate() - delta);
    return getLocalDateISOString(d);
  }

  /**
   * ¿`iso` abre un bloque de semana nuevo después de `anterior`?
   *
   * ANTES se preguntaba `getDay() === primerDiaSemana`, y eso se rompe en cuanto
   * falta el primer día de una semana en la lista: un feriado, un día que el
   * colegio no trabaja o un día fuera del periodo del año lectivo. El bloque se
   * fusionaba con la semana anterior y todas las etiquetas "S N" siguientes se
   * corrían. Comparar a qué semana pertenece cada fecha sobrevive a cualquier
   * hueco.
   */
  function esInicioSemana(iso: string, anterior: string | null): boolean {
    if (!anterior) return false;
    return inicioSemanaColegio(iso) !== inicioSemanaColegio(anterior);
  }

  // ── Días sin clases (feriados / sin actividad) por sección o colegio ──
  let diasSinClases = $state<DiaSinClase[]>([]);
  let popSinClasesAbierta = $state(false);
  let popSinClasesEl: HTMLElement | null = $state(null);
  let popModalSinClasesEl: HTMLElement | null = $state(null);
  let sinClasesDescripcion = $state('');
  let sinClasesGuardando = $state(false);
  // Si viene de un click en el encabezado de una fecha concreta (semanal/mensual)
  let colFechaObjetivo = $state<string | null>(null);
  // Semana elegida en el selector de "Sin Clases" cuando el período es mensual.
  let semanaSeleccionada = $state<number | null>(null);
  // Semana señalada con el cursor en el selector: se resalta en la tabla.
  let semanaHover = $state<number | null>(null);

  /**
   * ¿Falta elegir semana para poder marcar?
   *
   * Solo aplica cuando lo que se va a marcar es una SEMANA del mes. Si el
   * usuario hizo clic en la cabecera de una columna, queda `colFechaObjetivo`
   * y el objetivo es ESE DÍA: el popover ni siquiera muestra el selector de
   * semana (lo reemplaza por el aviso de "solo esta fecha"), así que exigirla
   * dejaba los tres botones deshabilitados sin que hubiera forma de
   * habilitarlos. Se escribía el motivo y los botones seguían sin responder.
   *
   * Por eso el `!colFechaObjetivo` es parte de la condición y no un detalle:
   * con un día concreto hay que responder que no falta elegir nada.
   */
  let faltaElegirSemana = $derived(
    periodoEfectivo === 'mensual' && !semanaSeleccionada && !colFechaObjetivo
  );


  /** Un chip del encabezado. */
  interface ChipResumen {
    id: string;
    /** Clase de color del chip (`p`/`a`/`j`/`f`/`m`; vacia = neutro). */
    estilo: string;
    icono: string;
    larga: string;
    corta: string;
    valor: number;
    /** Titulo del modal de resumen al tocar el chip (solo movil). */
    titulo: string;
    stats?: { total: number; m: number; f: number };
    /**
     * Solo el chip combinado F/M (movil): las dos cifras comparten UN chip,
     * cada letra con el color de sexo que configuro el usuario.
     */
    sexo?: { f: number; m: number };
  }

  /**
   * Chips del encabezado: Estudiantes / Presentes / Ausentes / Justificados y,
   * en movil, tambien el desglose F/M.
   *
   * En movil usan la forma CORTA (`F/M`, `E`, `P`, `A`, `J`): las etiquetas
   * largas no entran en una pantalla angosta y la fila se partia en dos.
   *
   * F y M van en UN SOLO chip (dos chips mas no entran sin scroll) y en movil
   * se dibujan sin icono: la letra ya identifica el estado y el icono sumaba
   * ~15px por chip, que es justo lo que hacia desbordar la fila. En escritorio
   * ya estan las tarjetas de resumen.
   *
   * `stats` es lo que abre el modal de resumen al tocar (solo movil): en el modo
   * diario sale de `statsP/A/J` y en el informe de `getMultiStats`, igual que
   * las tarjetas de resumen de escritorio.
   */
  let chipsResumen = $derived.by((): ChipResumen[] => {
    const diario = periodoEfectivo === "diario";
    const total = diario
      ? { total: totalEstudiantes, m: totalM, f: totalF }
      : {
          total: filteredEstudiantesMulti.length,
          m: filteredEstudiantesMulti.filter((e) => e.sexo === "M").length,
          f: filteredEstudiantesMulti.filter((e) => e.sexo === "F").length,
        };
    const estados = {
      P: diario ? statsP : getMultiStats("P"),
      A: diario ? statsA : getMultiStats("A"),
      J: diario ? statsJ : getMultiStats("J"),
    };
    const lista: ChipResumen[] = [
      { id: "info", estilo: "", icono: ICONO.estudiantes, larga: t("asis.estudiantes"), corta: "E", valor: total.total, titulo: t("asis.stats.total"), stats: total },
      { id: "p", estilo: "p", icono: ICONO.presente, larga: t("asis.stats.presentes"), corta: "P", valor: estados.P.total, titulo: t("asis.stats.presentes"), stats: estados.P },
      { id: "a", estilo: "a", icono: ICONO.ausente, larga: t("asis.stats.ausentes"), corta: "A", valor: estados.A.total, titulo: t("asis.stats.ausentes"), stats: estados.A },
      { id: "j", estilo: "j", icono: ICONO.justificado, larga: t("asis.stats.justificados"), corta: "J", valor: estados.J.total, titulo: t("asis.stats.justificados"), stats: estados.J },
    ];
    if (!isAndroidMobile) return lista;
    // F/M va PRIMERO: es el desglose del total y se lee antes de los estados
    // (E → F/M → P → A → J). Comparte un solo chip porque dos mas no entran sin
    // scroll. No lleva `stats`: la tarjeta de total ya abre ese modal, y dos
    // chips abriendo lo mismo confunde.
    lista.unshift({
      id: "sexo",
      estilo: "",
      icono: ICONO.estudiantes,
      larga: t("asis.stats.total"),
      corta: "F/M",
      valor: total.total,
      titulo: "",
      sexo: { f: total.f, m: total.m },
    });
    return lista;
  });

  /** Primer y último día de la semana señalada, para dibujar el contorno. */
  let semanaHoverRango = $derived.by(() => {
    if (semanaHover === null) return null;
    const s = semanasMes.find(w => w.numero === semanaHover);
    if (!s || s.fechas.length === 0) return null;
    return { ini: s.fechas[0], fin: s.fechas[s.fechas.length - 1] };
  });

  /** Portal a <body>: ver `src/lib/portalToBody.ts` (gotcha de backdrop-filter). */
  function cerrarPopSinClases() {
    popSinClasesAbierta = false;
    colFechaObjetivo = null;
    semanaSeleccionada = null;
    semanaHover = null;
  }

  /** Click en el encabezado de una fecha: marca o desmarca solo ese día. */
  function clickHeaderFecha(fecha: string) {
    if (esDiaSinClases(fecha)) { desactivarSinClases([fecha]); return; }
    colFechaObjetivo = fecha;
    sinClasesDescripcion = '';
    popSinClasesAbierta = true;
  }

  /**
   * Click en la celda de la SEMANA (mensual): si la semana ya está completa de
   * "sin clases" la reactiva; si no, abre el panel con esa semana ya elegida.
   *
   * Es el mismo gesto que `clickHeaderFecha` un nivel arriba: el encabezado de
   * la semana es la celda que representa el bloque entero, así que marcar desde
   * ahí ahorra elegir la semana en el selector del panel.
   */
  function clickHeaderSemana(s: { numero: number; fechas: string[] }) {
    if (semanaSinClasesTotal(s)) { void desactivarSinClases(s.fechas); return; }
    colFechaObjetivo = null;
    semanaSeleccionada = s.numero;
    semanaHover = s.numero;
    sinClasesDescripcion = '';
    popSinClasesAbierta = true;
  }

  function coberturaSinClases(fecha: string): DiaSinClase | undefined {
    return diasSinClases.find(d => d.fecha === fecha && (
      (d.grado_id === null && d.seccion_id === null) ||
      (d.grado_id === selectedGrado && d.seccion_id === selectedSeccion)
    ));
  }
  function esDiaSinClases(fecha: string): boolean { return !!coberturaSinClases(fecha); }

  async function fetchDiasSinClases() {
    // Only the school is required. Right after changing school the grade/section
    // are still 0, and bailing out there wiped `diasSinClases`: the school-wide
    // marks ("todo el colegio", "todos los colegios") disappeared until something
    // else refetched, so the motive of the period was missing depending on which
    // school was selected. Passing null for grade/section returns the school-wide
    // marks; section marks arrive as soon as the section is known.
    if (!selectedColegio) { diasSinClases = []; return; }
    try {
      const fechas = getFechasPeriodo();
      const data = await bridge.invoke<DiaSinClase[]>('get_dias_sin_clases', {
        colegioId: selectedColegio,
        gradoId: selectedGrado || null,
        seccionId: selectedSeccion || null,
        fechaInicio: fechas[0], fechaFin: fechas[fechas.length - 1],
      });
      // Evitar reasignar si el contenido no cambió (rompe dependencias sin motivo)
      if (JSON.stringify(data) !== JSON.stringify(diasSinClases)) diasSinClases = data;
    } catch (e) { console.error('Error cargando días sin clases:', e); }
  }

  // ¿El período actual (diario/semanal) está totalmente marcado como sin clases?
  let sinClasesActivo = $derived.by(() => {
    if (periodoEfectivo === 'mensual') return false;
    const objetivos = getDiasHabilitadosBase(getFechasPeriodo());
    return objetivos.length > 0 && objetivos.every(f => esDiaSinClases(f));
  });
  // true si la cobertura viene de una marca a nivel colegio (todas las fechas)
  let sinClasesNivelColegio = $derived.by(() => {
    const objetivos = getDiasHabilitadosBase(getFechasPeriodo());
    return objetivos.length > 0 && objetivos.every(f => {
      const d = diasSinClases.find(x => x.fecha === f);
      return !!d && d.grado_id === null && d.seccion_id === null;
    });
  });

  /** Días hábiles según configuración semanal del colegio, SIN filtrar días sin clases. */
  function getDiasHabilitadosBase(fechas: string[]): string[] {
    if (!colegioConfig) return sinDomingos(fechas);
    const dayNames = ['domingo', 'lunes', 'martes', 'miercoles', 'jueves', 'viernes', 'sabado'];
    return fechas.filter(f => colegioConfig[dayNames[new Date(f + "T12:00:00").getDay()]] !== false);
  }

  /**
   * Fallback cuando el colegio NO tiene `colegio_dias_asistencia` cargado: antes
   * se asumían los 7 días, y eso rompía la vista de "período sin clases".
   *
   * Al marcar una semana "para todos los colegios" las marcas caen sobre los 7
   * días del calendario a propósito (ver `objetivosSinClases`), así que con el
   * supuesto de 7 días un colegio sin config siempre tenía días "laborables" sin
   * marcar: la semana NUNCA se veía completa y la página seguía mostrando la
   * tabla por días con el motivo en cada columna, en vez del panel de período sin
   * clases. Con ello la misma semana se veía de una forma en el colegio que SÍ
   * tiene config (panel) y de otra en el que no la tiene (tabla).
   *
   * Solo cae el domingo: es el único día que por defecto ningún colegio trabaja.
   * El sábado NO, porque los colegios martes-sábado son un caso real (y la
   * semana del calendario se arma desde el lunes).
   */
  function sinDomingos(fechas: string[]): string[] {
    return fechas.filter(f => new Date(f + "T12:00:00").getDay() !== 0);
  }
  /** Fechas objetivo del botón: días hábibles de la semana/día actual. */
  function fechasObjetivoSinClases(): string[] {
    const base = getDiasHabilitadosBase(getFechasPeriodo());
    // En semanal solo se marcan los días que aún no están cubiertos por otra marca
    return base;
  }

  /**
   * The period has NO enabled days because every working day is marked as
   * "sin clases", as opposed to "the school simply doesn't work these days".
   * `sinClasesActivo` excludes the monthly view on purpose (marks there are per
   * week), so this one covers all three periods and is what the empty state
   * needs: a period fully marked off is a valid state, not a broken one.
   */
  let periodoTodoSinClases = $derived.by(() => {
    const base = getDiasHabilitadosBase(getFechasPeriodo());
    return base.length > 0 && base.every(f => esDiaSinClases(f));
  });

  /**
   * Motives of the days marked "sin clases" in this period, unique and in
   * order. Goes through `motivoSinClasesEn` so a day covered by a mark without
   * a description still shows the reason from whichever mark does have it.
   */
  let motivosPeriodoSinClases = $derived.by(() => {
    const base = getDiasHabilitadosBase(getFechasPeriodo()).filter(f => esDiaSinClases(f));
    const out: string[] = [];
    for (const f of base) {
      const desc = motivoSinClasesEn(f);
      if (desc && desc !== t('asis.sinClases.motivoVacio') && !out.includes(desc)) out.push(desc);
    }
    return out;
  });

  /**
   * Days of the visible period that carry a "sin clases" mark, whatever their
   * scope. `periodoTodoSinClases` (every working day off) is just the case
   * where this covers all of them; both the banner and the empty panel read from
   * here so the reason and the restore action are ALWAYS presented the same way.
   */
  let diasMarcadosPeriodo = $derived(getDiasHabilitadosBase(getFechasPeriodo()).filter(f => esDiaSinClases(f)));
  let periodoTieneMarcas = $derived(diasMarcadosPeriodo.length > 0);

  /** Días hábiles del período para pintar la tabla (incluye los sin clases con su marca). */
  let fechasVisibles = $derived.by(() => {
    return getDiasHabilitadosBase(getFechasPeriodo()).map(f => ({
      fecha: f,
      sinClases: esDiaSinClases(f),
    }));
  });

  /**
   * Semanas del mes agrupadas por el primer día hábil del colegio, numeradas
   * correlativamente (1..n) dentro del período visible. Es la misma agrupación
   * que dibuja el separador vertical de la tabla, así que el número del header
   * y el selector de "Sin Clases" siempre coinciden.
   */
  let semanasMes = $derived.by(() => {
    const out: { numero: number; fechas: string[] }[] = [];
    let actual: string[] = [];
    fechasVisibles.forEach((fv, i) => {
      if (esInicioSemana(fv.fecha, i > 0 ? fechasVisibles[i - 1].fecha : null) && actual.length > 0) {
        out.push({ numero: out.length + 1, fechas: actual });
        actual = [];
      }
      actual.push(fv.fecha);
    });
    if (actual.length > 0) out.push({ numero: out.length + 1, fechas: actual });
    return out;
  });

  /* Measured height of the weeks header row. The dates row uses it as its
     sticky offset (--week-head-h) so it always sits right below the band. */
  let weekRowHeight = $state(0);

  /**
   * Mismas semanas que `semanasMes` pero SIN filtrar por los días hábiles del
   * colegio. `semanasMes` sale de `fechasVisibles`, que ya viene filtrada, así
   * que la semana N solo contenía los días que el colegio seleccionado tenía
   * como clase: al marcar "en todos los colegios" el otro colegio se quedaba
   * sin los días de su propio horario dentro de esa misma semana.
   *
   * La numeración coincide con `semanasMes` porque `primerDiaSemana` es siempre
   * un día hábil del colegio: en ambas listas cada bloque arranca en un día
   * igual, así que el mismo número es la misma semana del calendario.
   */
  let semanasMesBase = $derived.by(() => {
    const out: { numero: number; fechas: string[] }[] = [];
    let actual: string[] = [];
    const fechas = getFechasPeriodo();
    fechas.forEach((fecha, i) => {
      if (esInicioSemana(fecha, i > 0 ? fechas[i - 1] : null) && actual.length > 0) {
        out.push({ numero: out.length + 1, fechas: actual });
        actual = [];
      }
      actual.push(fecha);
    });
    if (actual.length > 0) out.push({ numero: out.length + 1, fechas: actual });
    return out;
  });

  /** Número de semana al que pertenece una fecha, o null si no está en la tabla. */
  function numeroSemanaDe(iso: string): number | null {
    const s = semanasMes.find(w => w.fechas.includes(iso));
    return s ? s.numero : null;
  }

  /**
   * ¿Esta fecha abre el bloque de su semana? (Primera columna visible del grupo.)
   *
   * ANTES la cabecera usaba `esInicioSemana(fecha)` para dibujar la píldora "S N",
   * que exige que el día sea el PRIMER DÍA HÁBIL de la semana del colegio. El
   * bloque 1 del mes casi nunca arranca ahí: si el mes empieza en jueves y la
   * semana del colegio es lunes, el bloque 1 va del jueves al sábado y no
   * contiene ningún lunes — la píldora "S1" NO SE DIBUJABA NUNCA, y el separador
   * vertical tampoco. Solo aparecían de la semana 2 en adelante.
   *
   * Ahora se pregunta por el BLOQUE, que es lo que el usuario ve en pantalla.
   */
  function esPrimeraColumnaDeSemana(iso: string): boolean {
    const s = semanasMes.find(w => w.fechas.includes(iso));
    return !!s && s.fechas[0] === iso;
  }

  /** Rango legible de una semana: "01/09 al 04/09". */
  function rangoSemana(s: { numero: number; fechas: string[] }): string {
    if (s.fechas.length === 0) return '';
    return `${fmtDM(s.fechas[0])} al ${fmtDM(s.fechas[s.fechas.length - 1])}`;
  }
  function semanaSinClasesTotal(s: { numero: number; fechas: string[] }): boolean {
    return s.fechas.length > 0 && s.fechas.every(f => esDiaSinClases(f));
  }
  /** At least one day of the week is marked "sin clases" (full or partial). */
  function semanaTieneSinClases(s: { numero: number; fechas: string[] }): boolean {
    return s.fechas.some(f => esDiaSinClases(f));
  }
  /**
   * Motive of a day marked as "sin clases".
   *
   * `coberturaSinClases` answers with the FIRST row that covers the day, and the
   * list is ordered by date only. With two marks on the same date (a school-wide
   * one and a leftover section one) the row that answers can be the one without
   * a description — the motive then showed for one school and vanished for
   * another, depending on which section happened to match. So: take the covering
   * mark, and if it has no description fall back to any other row of that date
   * that does.
   */
  function motivoSinClasesEn(fecha: string): string {
    const directa = (coberturaSinClases(fecha)?.descripcion || '').trim();
    if (directa) return directa;
    const alternativa = diasSinClases.find(d => d.fecha === fecha && (d.descripcion || '').trim());
    return (alternativa?.descripcion || '').trim() || t('asis.sinClases.motivoVacio');
  }

  /** Días seleccionables en el calendario: hábiles del colegio y no marcados sin clases. */
  function esDiaHabilCalendario(iso: string): boolean {
    if (!colegioConfig) return true;
    // OJO: estos nombres son CLAVES de dominio: indexan `colegioConfig`, que viene
    // de la tabla `colegio_dias_asistencia` (lunes..domingo). No se traducen.
    const dayNames = ['domingo', 'lunes', 'martes', 'miercoles', 'jueves', 'viernes', 'sabado'];
    if (colegioConfig[dayNames[new Date(iso + "T12:00:00").getDay()]] === false) return false;
    return !esDiaSinClases(iso);
  }

  function handleSinClasesClick() {
    if (sinClasesActivo) { desactivarSinClases(); return; }
    sinClasesDescripcion = '';
    semanaSeleccionada = null;
    colFechaObjetivo = null;
    popSinClasesAbierta = !popSinClasesAbierta;
  }

  /**
   * Fechas que se marcarán según el contexto: día concreto, semana elegida o período.
   *
   * `paraTodosLosColegios` usa las fechas SIN filtrar por los días hábiles: la
   * marca tiene que caer sobre la misma semana del calendario para todos los
   * colegios, aunque cada uno tenga un horario distinto. Filtrando, un colegio
   * martes-sábado se quedaba sin el lunes de esa semana y otro lunes-viernes sin
   * el sábado.
   */
  function objetivosSinClases(paraTodosLosColegios = false): { fechas: string[]; etiqueta: string } | null {
    if (colFechaObjetivo) return { fechas: [colFechaObjetivo], etiqueta: t('asis.sinClases.eseDia') };
    if (periodoEfectivo === 'mensual') {
      const lista = paraTodosLosColegios ? semanasMesBase : semanasMes;
      const sel = lista.find(w => w.numero === semanaSeleccionada);
      if (!sel) return null;
      return { fechas: sel.fechas, etiqueta: t('asis.sinClases.etiquetaSemana', { n: sel.numero }) };
    }
    if (paraTodosLosColegios) return { fechas: getFechasPeriodo(), etiqueta: t('asis.sinClases.periodoActual') };
    return { fechas: fechasObjetivoSinClases(), etiqueta: t('asis.sinClases.periodoActual') };
  }

  async function activarSinClases(nivelColegio: boolean) {
    const motivo = sinClasesDescripcion.trim();
    if (!motivo) { bridge.emit("show-toast", { message: t('asis.sinClases.motivoObligatorio'), type: "warning" }); return; }
    const obj = objetivosSinClases();
    if (!obj) {
      bridge.emit("show-toast", { message: t('asis.sinClases.seleccioneSemana'), type: 'warning' });
      return;
    }
    const objetivos = obj.fechas;
    if (objetivos.length === 0) return;
    const alcanceTxt = nivelColegio ? t('asis.sinClases.todoColegio') : t('asis.sinClases.alcanceSoloSeccion');
    const rangoTxt = objetivos.length === 1 ? objetivos[0].split('-').reverse().join('/') : `${objetivos[0].split('-').reverse().join('/')} ${t('asis.masivo.al')} ${objetivos[objetivos.length - 1].split('-').reverse().join('/')}`;
    const ok = await bridge.dialog.ask(
      t('asis.sinClases.confirmarMsg', { rango: rangoTxt, alcance: alcanceTxt, afecta: obj.etiqueta, motivo }),
      { title: t('asis.sinClases.pasto'), kind: 'warning', okLabel: t('asis.sinClases.confirmar'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    sinClasesGuardando = true;
    try {
      await bridge.invoke('set_dias_sin_clases', {
        colegioId: selectedColegio, gradoId: nivelColegio ? null : selectedGrado,
        seccionId: nivelColegio ? null : selectedSeccion,
        fechas: objetivos, descripcion: motivo, activo: true,
      });
      onDataChange('dia_sin_clases');
      cerrarPopSinClases();
      sinClasesDescripcion = '';
      await fetchDiasSinClases();
      if (periodoEfectivo !== 'diario') { refreshingSilent = true; fetchEstudiantesMulti(); }
      bridge.emit("show-toast", { message: t('asis.sinClases.exito', { nivel: nivelColegio ? t('asis.sinClases.nivelColegio') : t('asis.sinClases.nivelSeccion'), n: objetivos.length, motivo }), type: "success" });
    } catch (e) {
      console.error('Error marcando días sin clases:', e);
      await bridge.emit("show-toast", { message: t('asis.error.marcarDiasSinClases', { msg: String(e) }), type: "error" });
    } finally { sinClasesGuardando = false; }
  }

  /**
   * `dia_sin_clases` no tiene un nivel global: se guarda por colegio, así que
   * se itera llamando al comando una vez por colegio, siempre a nivel colegio.
   * Al marcar, `fechasPorColegio` limita cada marca a sus días lectivos.
   */
  async function aplicarEnTodosLosColegios(
    fechas: string[],
    motivo: string,
    activo: boolean,
    fechasPorColegio?: Map<number, string[]>,
  ) {
    if (colegios.length === 0) {
      await bridge.emit("show-toast", { message: t('asis.sinClases.sinColegios'), type: 'warning' });
      return;
    }
    for (const col of colegios) {
      const fechasColegio = fechasPorColegio?.get(col.id) ?? fechas;
      if (fechasColegio.length === 0) continue;
      await bridge.invoke('set_dias_sin_clases', {
        colegioId: col.id, gradoId: null, seccionId: null,
        fechas: fechasColegio, descripcion: motivo, activo,
      });
    }
    onDataChange('dia_sin_clases');
    await fetchDiasSinClases();
    if (periodoEfectivo !== 'diario') { refreshingSilent = true; fetchEstudiantesMulti(); }
  }

  async function obtenerFechasLectivasPorColegio(fechas: string[]): Promise<Map<number, string[]>> {
    const dayNames = ['domingo', 'lunes', 'martes', 'miercoles', 'jueves', 'viernes', 'sabado'] as const;
    const configs = await Promise.all(colegios.map(async colegio => ({
      colegioId: colegio.id,
      config: await bridge.invoke<ColegioDiasAsistencia>('get_colegio_dias_asistencia', { colegioId: colegio.id }),
    })));
    const fechasPorColegio = new Map<number, string[]>();
    for (const { colegioId, config } of configs) {
      fechasPorColegio.set(colegioId, fechas.filter(fecha => {
        const dia = dayNames[new Date(fecha + 'T12:00:00').getDay()];
        return config[dia];
      }));
    }
    return fechasPorColegio;
  }

  async function activarSinClasesTodosColegios() {
    const motivo = sinClasesDescripcion.trim();
    if (!motivo) { bridge.emit("show-toast", { message: t('asis.sinClases.motivoObligatorio'), type: "warning" }); return; }
    const obj = objetivosSinClases(true);
    if (!obj) {
      bridge.emit("show-toast", { message: t('asis.sinClases.seleccioneSemana'), type: 'warning' });
      return;
    }
    const objetivos = obj.fechas;
    if (objetivos.length === 0) return;
    let fechasPorColegio: Map<number, string[]>;
    try {
      fechasPorColegio = await obtenerFechasLectivasPorColegio(objetivos);
    } catch (e) {
      console.error('Error cargando días lectivos de los colegios:', e);
      await bridge.emit("show-toast", { message: t('asis.sinClases.errorMarcarTodos', { msg: String(e) }), type: "error" });
      return;
    }
    const colegiosElegibles = colegios.filter(col => (fechasPorColegio.get(col.id)?.length ?? 0) > 0);
    if (colegiosElegibles.length === 0) {
      await bridge.emit("show-toast", { message: t('asis.sinClases.todosSinDiasLectivos'), type: "warning" });
      return;
    }
    const diasAplicables = new Set(colegiosElegibles.flatMap(col => fechasPorColegio.get(col.id) ?? []));
    const rangoTxt = objetivos.length === 1 ? objetivos[0].split('-').reverse().join('/') : `${objetivos[0].split('-').reverse().join('/')} ${t('asis.masivo.al')} ${objetivos[objetivos.length - 1].split('-').reverse().join('/')}`;
    const ok = await bridge.dialog.ask(
      t('asis.sinClases.todosConfirmarMsg', { rango: rangoTxt, n: colegiosElegibles.length, alcance: t('asis.sinClases.todosTitulo'), afecta: obj.etiqueta, motivo }),
      { title: t('asis.sinClases.todosColegios'), kind: 'warning', okLabel: t('asis.sinClases.todosColegiosConfirmar'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    sinClasesGuardando = true;
    try {
      await aplicarEnTodosLosColegios(objetivos, motivo, true, fechasPorColegio);
      cerrarPopSinClases();
      sinClasesDescripcion = '';
      bridge.emit("show-toast", { message: t('asis.sinClases.todosExito', { dias: diasAplicables.size, n: colegiosElegibles.length, motivo }), type: "success" });
    } catch (e) {
      console.error('Error marcando días sin clases en todos los colegios:', e);
      await bridge.emit("show-toast", { message: t('asis.sinClases.errorMarcarTodos', { msg: String(e) }), type: "error" });
    } finally { sinClasesGuardando = false; }
  }

  async function desactivarSinClasesTodosColegios() {
    const obj = objetivosSinClases(true);
    if (!obj) return;
    // Sin filtro por `esDiaSinClases`: ese helper consulta la cobertura del
    // colegio/sección QUE ESTÁ SELECCIONADO, y para el alcance global puede no
    // ver las marcas de los demás. Quitar la marca es idempotente, así que se
    // envían todas las fechas de la semana.
    const objetivos = obj.fechas;
    if (objetivos.length === 0) return;
    const rangoTxt = objetivos.length === 1 ? objetivos[0].split('-').reverse().join('/') : `${objetivos[0].split('-').reverse().join('/')} ${t('asis.masivo.al')} ${objetivos[objetivos.length - 1].split('-').reverse().join('/')}`;
    const ok = await bridge.dialog.ask(
      t('asis.sinClases.reactivarTodosMsg', { rango: rangoTxt, n: colegios.length }),
      { title: t('asis.sinClases.reactivarTodos'), kind: 'info', okLabel: t('asis.sinClases.reactivarSi'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    sinClasesGuardando = true;
    try {
      await aplicarEnTodosLosColegios(objetivos, '', false);
      cerrarPopSinClases();
      bridge.emit("show-toast", { message: t('asis.sinClases.reactivarTodosExito'), type: "success" });
    } catch (e) {
      console.error('Error reactivando días sin clases en todos los colegios:', e);
      await bridge.emit("show-toast", { message: t('asis.sinClases.errorReactivarTodos', { msg: String(e) }), type: "error" });
    } finally { sinClasesGuardando = false; }
  }

  async function desactivarSinClases(fechasArg?: string[]) {
    const objetivos = (fechasArg ?? fechasObjetivoSinClases()).filter(f => esDiaSinClases(f));
    if (objetivos.length === 0) return;
    // Si la cobertura completa viene de una marca de colegio, la quitamos a ese nivel
    const nivelColegio = objetivos.every(f => {
      const d = diasSinClases.find(x => x.fecha === f);
      return !!d && d.grado_id === null && d.seccion_id === null;
    });
    const rangoTxt = objetivos.length === 1 ? objetivos[0].split('-').reverse().join('/') : `${objetivos[0].split('-').reverse().join('/')} al ${objetivos[objetivos.length - 1].split('-').reverse().join('/')}`;
    const ok = await bridge.dialog.ask(
      t('asis.sinClases.reactivarUnicoMsg', { rango: rangoTxt }) +
        '\n\n' +
        t('asis.sinClases.reactivarUnicoAlcance', { alcance: nivelColegio ? t('asis.sinClases.alcanceTodo') : t('asis.limpiar.alcanceSeccion') }),
      { title: t('asis.sinClases.reactivar'), kind: 'info', okLabel: t('asis.sinClases.reactivarSi'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    sinClasesGuardando = true;
    try {
      await bridge.invoke('set_dias_sin_clases', {
        colegioId: selectedColegio, gradoId: nivelColegio ? null : selectedGrado,
        seccionId: nivelColegio ? null : selectedSeccion,
        fechas: objetivos, descripcion: '', activo: false,
      });
      onDataChange('dia_sin_clases');
      await fetchDiasSinClases();
      if (periodoEfectivo !== 'diario') { refreshingSilent = true; fetchEstudiantesMulti(); }
      bridge.emit("show-toast", { message: t('asis.sinClases.reactivarOk', { n: objetivos.length }), type: "success" });
    } catch (e) {
      console.error('Error reactivando clases:', e);
      await bridge.emit("show-toast", { message: t('asis.error.reactivar', { msg: String(e) }), type: "error" });
    } finally { sinClasesGuardando = false; }
  }

  // Cierre por clic fuera + Back de Android para el popover de sin clases.
  // El modal puede abrirse desde el botón (semanal/diario) o desde el click en
  // el encabezado de una columna (mensual), así que se aceptan clics en ambos.
  $effect(() => {
    if (!popSinClasesAbierta) return;
    const fuera = (e: Event) => {
      // `nodo` y no `t`: ver la nota en el handler equivalente de arriba.
      const nodo = e.target as Node;
      if (popSinClasesEl && popSinClasesEl.contains(nodo)) return;
      if (popModalSinClasesEl && popModalSinClasesEl.contains(nodo)) return;
      cerrarPopSinClases();
    };
    document.addEventListener('pointerdown', fuera, true);
    return () => document.removeEventListener('pointerdown', fuera, true);
  });
  $effect(() => {
    if (!visible || !popSinClasesAbierta) return;
    return registerBackHandler(() => { cerrarPopSinClases(); return true; });
  });

  onMount(() => {
    const savedDraft = sessionStorage.getItem("asistencia_draft");
    if (savedDraft) {
      try { draft = JSON.parse(savedDraft); }
      catch (e) { console.error("Error cargando borrador:", e); }
    }
    const savedDraftMulti = sessionStorage.getItem("asistencia_draft_multi");
    if (savedDraftMulti) {
      try { draftMulti = JSON.parse(savedDraftMulti); }
      catch (e) { console.error("Error cargando borrador multi:", e); }
    }
    const checkMobile = () => { isMobile = window.innerWidth <= 768; };
    checkMobile();
    window.addEventListener('resize', checkMobile);
    // Cargar configuraciones syncronizables
    loadAppSettings().then(s => { showAnoDropdown = s.showAnoDropdown; });
    const unsubSettings = onAppSettingsChange(s => { showAnoDropdown = s.showAnoDropdown; });

    const onVisibilityChange = () => {
      const wasHidden = !pageVisible;
      pageVisible = !document.hidden;
      if (!pageVisible || !wasHidden) return;
      // Back from the background: whatever changed meanwhile (a student added on
      // the phone itself or on another device) has to land without a restart.
      // Drafts survive because both fetchers merge them over the server rows.
      refreshingSilent = true;
      if (selectedColegio && selectedAno) fetchGrados();
      triggerRefresh();
    };
    document.addEventListener('visibilitychange', onVisibilityChange);
    pageVisible = !document.hidden;
    void cargarPeriodosAno();

    function triggerRefresh() {
      if (selectedAno && selectedColegio && selectedGrado && selectedSeccion) {
        if (periodoEfectivo === "diario") {
          if (selectedFecha && isFechaHabilitada) fetchEstudiantes();
        } else {
          fetchEstudiantesMulti();
        }
      }
    }

    window.addEventListener('schooltracker-sync', () => { if (!pageVisible || hasUnsavedChanges) return; clearTimeout(at); at = setTimeout(() => { refreshingSilent = true; triggerRefresh(); }, 300); });

    let at: ReturnType<typeof setTimeout>;
    const u1 = bridge.on("asistencia-updated", () => { if (!pageVisible || hasUnsavedChanges) return; if (skipNextRefresh) { skipNextRefresh = false; return; } clearTimeout(at); at = setTimeout(() => { refreshingSilent = true; triggerRefresh(); }, 500); });
    // Unsaved marks never block this one: `fetchEstudiantes`/`fetchEstudiantesMulti`
    // merge the drafts over the server rows, so the new student shows up right away
    // and the marks the user already made stay intact.
    const u2 = bridge.on("student-updated", () => { if (!pageVisible) return; clearTimeout(at); at = setTimeout(() => { refreshingSilent = true; if (selectedColegio && selectedAno) fetchGrados(); triggerRefresh(); }, 500); });
    const u3 = bridge.on("catalog-updated", () => { if (!pageVisible || hasUnsavedChanges) return; clearTimeout(at); at = setTimeout(async () => { await fetchCatalogs(); fetchColegioConfig(); if (selectedColegio && selectedAno) fetchGrados(); refreshingSilent = true; triggerRefresh(); }, 500); });
    const u4 = bridge.on("subjects-updated", () => { if (hasUnsavedChanges) return; fetchColegioConfig(); });
    fetchCatalogs();
    return () => {
      unsubSettings();
      window.removeEventListener('resize', checkMobile);
      document.removeEventListener('visibilitychange', onVisibilityChange);
      window.removeEventListener('schooltracker-sync', () => {});
      u1.then(f => f()); u2.then(f => f()); u3.then(f => f()); u4.then(f => f());
    };
  });

  $effect(() => {
    if (selectedColegio && selectedAno) { fetchGrados(); fetchColegioConfig(); }
    else { grados = []; selectedGrado = 0; }
  });

  /**
   * True when `fecha` belongs to its school-year period.
   *
   * Same rule as the Go/Java side: no configured period restricts nothing,
   * otherwise the interval is INCLUSIVE and compared as text ('YYYY-MM-DD'
   * sorts chronologically). The manual override counts as "inside", so every
   * consumer — daily, weekly, monthly, exports and the "sin clases" picker —
   * honours it from a single place.
   */
  function enPeriodoLectivo(fecha: string): boolean {
    if (forzarFueraPeriodo) return true;
    if (!fecha || fecha.length < 10) return true;
    const p = periodosAno[fecha.slice(0, 4)];
    if (!p || (!p.inicio && !p.fin)) return true;
    if (p.inicio && fecha < p.inicio) return false;
    if (p.fin && fecha > p.fin) return false;
    return true;
  }

  /**
   * True when the selected date falls OUTSIDE its school-year period. The page
   * then stops presenting the roster as something to fill in: it shows the
   * "outside the period" notice instead, exactly like a weekend/holiday.
   */
  const fueraDePeriodo = $derived(!enPeriodoLectivo(selectedFecha));

  /**
   * Calendar days of the visible period (day, week or month) BEFORE applying
   * the school-year period. The raw list is what lets weekly/monthly tell
   * "nothing to mark here" (every day outside the period) apart from "nothing
   * loaded yet".
   */
  function fechasCalendario(): string[] {
    return periodoEfectivo === "semanal" ? computeWeekDates(selectedFecha) :
      periodoEfectivo === "mensual" ? computeMonthDates(mesSeleccionado, anoSeleccionado) :
      [selectedFecha];
  }

  /**
   * Every visible day of a week/month is outside the period. Daily mode has its
   * own banner (`fueraDePeriodo`), so it is excluded here.
   */
  let periodoVacioVisible = $derived.by(() => {
    if (periodoEfectivo === "diario") return false;
    const fechas = fechasCalendario();
    return fechas.length > 0 && fechas.every(f => !enPeriodoLectivo(f));
  });

  /** Human label of the visible week/month, for the "outside the period" banner. */
  let etiquetaPeriodoVisible = $derived.by(() => {
    const fechas = fechasCalendario();
    if (fechas.length === 0) return "";
    if (periodoEfectivo === "mensual") {
      const mes = mesesOptions.find(m => m.value === mesSeleccionado)?.label ?? nombreMesSel;
      return `${mes} ${anoSeleccionado}`.trim();
    }
    if (periodoEfectivo === "semanal") {
      return `${fmtDM(fechas[0])} al ${fmtDM(fechas[fechas.length - 1])}`;
    }
    return fmtFecha(selectedFecha, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
  });

  async function cargarPeriodosAno() {
    try {
      const rows = await bridge.invoke<{ nombre: string; inicio: string; fin: string }[]>("get_periodos_ano_lectivo");
      const map: Record<string, { inicio: string; fin: string }> = {};
      for (const row of rows) {
        if (row.inicio || row.fin) map[row.nombre] = { inicio: row.inicio, fin: row.fin };
      }
      periodosAno = map;
    } catch (error) {
      console.error("No se pudo cargar el periodo del año lectivo:", error);
    }
  }

  // Moving to another day/week/month (or another sub-tab) is a fresh decision:
  // the manual override is never carried over to dates the teacher did not ask
  // for.
  $effect(() => {
    void selectedFecha;
    void mesSeleccionado;
    void anoSeleccionado;
    void periodoEfectivo;
    forzarFueraPeriodo = false;
  });

  /** The teacher can still record a day/week/month outside the period on purpose. */
  function registrarFueraDePeriodo() {
    forzarFueraPeriodo = true;
    if (periodoEfectivo === "diario") void fetchEstudiantes();
    else void fetchEstudiantesMulti();
  }

  $effect(() => {
    if (periodoEfectivo === "diario") {
      if (!selectedFecha || !colegioConfig) { isFechaHabilitada = true; return; }
      const date = new Date(selectedFecha + "T12:00:00");
      const dayNames = ['domingo', 'lunes', 'martes', 'miercoles', 'jueves', 'viernes', 'sabado'];
      const habilitado = colegioConfig[dayNames[date.getDay()]] !== false;
      // Día sin clases (feriado / marca manual) se trata igual que día inhábil
      const sinClases = esDiaSinClases(selectedFecha);
      // Fuera del periodo del año lectivo no se piden asistencias.
      isFechaHabilitada = habilitado && !sinClases && !fueraDePeriodo;
      if (!isFechaHabilitada) estudiantes = [];
    } else {
      isFechaHabilitada = true;
    }
  });

  $effect(() => {
    if (selectedGrado && selectedColegio && selectedAno) fetchSecciones();
    else { secciones = []; selectedSeccion = 0; }
  });

  $effect(() => {
    if (selectedAno) localStorage.setItem("selectedAno", String(selectedAno));
    if (selectedColegio) localStorage.setItem("selectedColegio", String(selectedColegio));
    if (selectedGrado) localStorage.setItem("selectedGrado", String(selectedGrado));
    if (selectedSeccion) localStorage.setItem("selectedSeccion", String(selectedSeccion));
    localStorage.setItem("selectedSexo", selectedSexo);
    sessionStorage.setItem("asistencia_selectedFecha_v2", selectedFecha);
    localStorage.setItem("asistencia_periodo", periodo);
    // Monthly navigation changes these without necessarily changing selectedFecha.
    void mesSeleccionado;
    void anoSeleccionado;
    // `periodoEfectivo` depende también de `modo` (el informe no ofrece diario):
    // sin declararlo acá, cambiar de sub-tab no recargaba la grilla.
    void modo;
    if (selectedAno && selectedColegio && selectedGrado && selectedSeccion) {
      // untrack: los fetch leen diasSinClases/colegioConfig al preparar parámetros;
      // sin esto, reasignar esos estados re-disparaba este efecto en bucle.
      untrack(() => {
        if (periodoEfectivo === "diario") {
          if (selectedFecha && isFechaHabilitada) fetchEstudiantes();
        } else {
          fetchEstudiantesMulti();
        }
      });
    }
  });

  // Carga de días sin clases: efecto dedicado con dependencias acotadas
  $effect(() => {
    const c = selectedColegio, g = selectedGrado, s = selectedSeccion;
    void c; void g; void s; void periodo; void modo; void selectedFecha; void mesSeleccionado; void anoSeleccionado;
    // Solo el colegio es obligatorio (ver `fetchDiasSinClases`): exigir también
    // grado y sección dejaba el período sin motivo tras cambiar de colegio.
    if (!c) { diasSinClases = []; return; }
    untrack(() => fetchDiasSinClases());
  });

  async function fetchCatalogs() {
    try {
      const [anosData, colegiosData, recommendedColegioId] = await Promise.all([
        bridge.invoke<CategoryItem[]>("get_anos"),
        bridge.invoke<CategoryItem[]>("get_colegios"),
        bridge.invoke<number>("get_recommended_colegio", { fecha: selectedFecha }),
      ]);
      const activeAno = anosData.find(a => a.activo)?.id || (anosData.length > 0 ? anosData[0].id : 0);
      // Colegio: primero el que tenga clases HOY (`get_recommended_colegio` ya
      // desempata alfabéticamente entre los que corresponde). Si hoy no hay
      // ninguno con ese día habilitado —fin de semana, feriado o colegio sin
      // `colegio_dias_asistencia` cargado— se cae al primero alfabético. Ya no
      // se mira `colegio.activo`: no existe colegio predeterminado.
      let colegioToSelect = 0;
      if (recommendedColegioId && recommendedColegioId > 0) colegioToSelect = recommendedColegioId;
      else colegioToSelect = primerColegio(colegiosData)?.id || 0;
      anos = anosData; colegios = colegiosData; selectedAno = activeAno; selectedColegio = colegioToSelect;
    } catch (error) {
      console.error("Error fetching catalogs:", error);
      await bridge.emit("show-toast", { message: t('asis.error.catalogos', { msg: String(error) }), type: "error" });
    }
  }

  async function fetchGrados() {
    try {
      const data = await bridge.invoke<CategoryItem[]>("get_grados_by_colegio", { colegioId: selectedColegio, anoLectivoId: selectedAno });
      grados = data;
      if (data.length > 0) { if (!data.some(g => g.id === selectedGrado)) selectedGrado = data[0].id; }
      else selectedGrado = 0;
    } catch (error) {
      console.error("Error fetching grados:", error);
      await bridge.emit("show-toast", { message: t('asis.error.grados', { msg: String(error) }), type: "error" });
    }
  }

  async function fetchColegioConfig() {
    try { colegioConfig = await bridge.invoke("get_colegio_dias_asistencia", { colegioId: selectedColegio }); }
    catch (error) {
      console.error("Error fetching colegio config:", error);
      await bridge.emit("show-toast", { message: t('asis.error.configColegio', { msg: String(error) }), type: "error" });
    }
  }

  async function fetchSecciones() {
    try {
      const data: CategoryItem[] = await bridge.invoke("get_secciones_by_grado_colegio", { gradoId: selectedGrado, colegioId: selectedColegio, anoLectivoId: selectedAno });
      secciones = data;
      if (data.length > 0) { if (!data.some(s => s.id === selectedSeccion)) selectedSeccion = data[0].id; }
      else selectedSeccion = 0;
    } catch (error) {
      console.error("Error fetching secciones:", error);
      await bridge.emit("show-toast", { message: t('asis.error.secciones', { msg: String(error) }), type: "error" });
    }
  }

  async function fetchEstudiantes() {
    if (!refreshingSilent) loading = true;
    refreshingSilent = false;
    try {
      const data = await bridge.invoke<EstudianteAsistencia[]>("get_asistencia_estudiantes", {
        fecha: selectedFecha, anoLectivoId: selectedAno, colegioId: selectedColegio,
        gradoId: selectedGrado, seccionId: selectedSeccion, sexo: selectedSexo || null,
      });
      // Snapshot del estado SERVIDOR antes de mezclar borradores
      const snap: Record<number, { estado: string | null; observacion: string }> = {};
      for (const est of data) snap[est.id] = { estado: norm(est.estado), observacion: est.observacion || '' };
      originalDiario = snap;
      estudiantes = data.map(est => {
        const d = draft[est.id];
        if (d) return { ...est, estado: d.estado !== undefined ? d.estado : est.estado, observacion: d.observacion !== undefined ? d.observacion : est.observacion };
        return est;
      });
      fetchMonthlyPct();
    } catch (error) {
      console.error("Error fetching students:", error);
      await bridge.emit("show-toast", { message: t('asis.error.estudiantes', { msg: String(error) }), type: "error" });
    } finally { loading = false; }
  }

  async function fetchMonthlyPct() {
    if (!selectedGrado || !selectedSeccion) return;
    try {
      const data = await bridge.invoke<Array<{ estudianteId: number; pct: number }>>("get_monthly_attendance_pct", {
        gradoId: selectedGrado, seccionId: selectedSeccion, fecha: selectedFecha,
      });
      const map: Record<number, number> = {};
      for (const item of data) {
        map[item.estudianteId] = item.pct;
      }
      monthlyPcts = map;
    } catch (error) {
      console.error("Error fetching monthly pct:", error);
    }
  }

  async function fetchEstudiantesMulti() {
    if (!refreshingSilent) loading = true;
    refreshingSilent = false;
    try {
      const fechasBase = getDiasHabilitadosBase(getFechasPeriodo());
      if (fechasBase.length === 0) {
        estudiantesMulti = [];
        originalMulti = {};
        monthlyPcts = {};
        return;
      }
      const data = await bridge.invoke<Array<{ id: number; nombre: string; codigo: string; sexo: string; dias: Array<{ fecha: string; estado: string | null; observacion: string | null }> }>>("get_asistencia_estudiantes_rango", {
        fechaInicio: fechasBase[0], fechaFin: fechasBase[fechasBase.length - 1],
        anoLectivoId: selectedAno,
        gradoId: selectedGrado, seccionId: selectedSeccion, sexo: selectedSexo || null,
      });
      estudiantesMulti = data.map(est => {
        const diasRecord: Record<string, DiaEstado> = {};
        for (const d of est.dias) {
          diasRecord[d.fecha] = { estado: d.estado, observacion: d.observacion };
        }
        const savedDraft = draftMulti[est.id];
        if (savedDraft) {
          for (const fecha of fechasBase) {
            if (savedDraft[fecha]) {
              diasRecord[fecha] = { ...diasRecord[fecha], ...savedDraft[fecha] };
            }
          }
        }
        return { id: est.id, nombre: est.nombre, codigo: est.codigo, sexo: est.sexo, dias: diasRecord };
      });
      // Snapshot del estado SERVIDOR (clave id|fecha) antes de mezclar borradores
      const snapM: Record<string, { estado: string | null; observacion: string }> = {};
      for (const est of data) {
        for (const f of fechasBase) {
          const d = est.dias.find(x => x.fecha === f);
          snapM[`${est.id}|${f}`] = { estado: norm(d?.estado), observacion: d?.observacion || '' };
        }
      }
      originalMulti = snapM;
    } catch (error) {
      console.error("Error fetching multi students:", error);
      await bridge.emit("show-toast", { message: t('asis.error.estudiantes', { msg: String(error) }), type: "error" });
    } finally { loading = false; }
  }

  async function saveChanges(updated: EstudianteAsistencia[]) {
    saving = true;
    try {
      const records = updated.filter(est => est.estado && ['P', 'A', 'J'].includes(est.estado)).map(est => ({ estudianteId: est.id, fecha: selectedFecha, estado: est.estado, observacion: est.observacion || '' }));
      // Estudiantes limpiados ('-'/null): borrar sus registros de la BD si existen
      // (delete_asistencia_batch ya verifica existencia antes de borrar)
      const idsLimpiados = updated
        .filter(est => (!est.estado || est.estado === '-'))
        .map(est => est.id);
      if (records.length === 0) {
        const intentClear = updated.every(est => !est.estado || est.estado === '-');
        if (intentClear) {
          try {
            await bridge.invoke("delete_asistencia_batch", { estudianteIds: updated.map(est => est.id), fecha: selectedFecha });
            draft = {}; syncDraftToStorage(); saving = false;
            capturarOriginalDiario();
            if (pendingRefreshOnSave) { pendingRefreshOnSave = false; refreshingSilent = true; if (selectedColegio && selectedAno) fetchGrados(); }
            await bridge.emit("show-toast", { message: t('asis.toast.limpiadaOk'), type: "success" });
            onDataChange('asistencia', { immediate: true });
            skipNextRefresh = true;
            await bridge.emit("asistencia-updated");
          } catch (error) {
            console.error("Error al limpiar asistencia:", error);
            await bridge.emit("show-toast", { message: t('asis.error.limpiarAsistencia', { msg: String(error) }), type: "error" });
            saving = false;
          }
        } else { saving = false; await bridge.emit("show-toast", { message: t('asis.toast.nadaQueGuardar'), type: "warning" }); }
        return;
      }
      // Limpiezas parciales: borrar las celdas vaciadas antes de guardar el resto
      if (idsLimpiados.length > 0) {
        await bridge.invoke('delete_asistencia_batch', { estudianteIds: idsLimpiados, fecha: selectedFecha });
      }
      await bridge.invoke("save_asistencia", { records });
      draft = {}; syncDraftToStorage(); saving = false;
      capturarOriginalDiario();
      if (pendingRefreshOnSave) { pendingRefreshOnSave = false; refreshingSilent = true; if (selectedColegio && selectedAno) fetchGrados(); }
      await bridge.emit("show-toast", { message: t('asis.toast.guardadaOk'), type: "success" });
      onDataChange('asistencia', { immediate: true });
      skipNextRefresh = true;
      await bridge.emit("asistencia-updated");
    } catch (error) {
      console.error("Error saving attendance:", error);
      await bridge.emit("show-toast", { message: t('asis.error.guardarAsistencia', { msg: String(error) }), type: "error" });
      saving = false;
    }
  }

  async function saveChangesMulti() {
    saving = true;
    try {
      const records: Array<{ estudianteId: number; fecha: string; estado: string; observacion: string }> = [];
      // Celdas vaciadas que tenían registro guardado: hay que borrarlas de la BD
      const limpias: Record<string, number[]> = {};
      for (const est of estudiantesMulti) {
        for (const fecha of fechasPeriodo) {
          const d = est.dias[fecha];
          const draftD = draftMulti[est.id]?.[fecha];
          const estado = draftD?.estado !== undefined ? draftD.estado : (d?.estado || null);
          const obs = draftD?.observacion !== undefined ? draftD.observacion : (d?.observacion || '');
          if (estado && ['P', 'A', 'J'].includes(estado)) {
            records.push({ estudianteId: est.id, fecha, estado, observacion: obs || '' });
          } else if ((!estado || estado === '-') && d?.estado) {
            (limpias[fecha] ||= []).push(est.id);
          }
        }
      }
      // Borrar primero las celdas limpiadas (si no, quedaban huérfanas en la BD)
      for (const [fecha, ids] of Object.entries(limpias)) {
        await bridge.invoke('delete_asistencia_batch', { estudianteIds: ids, fecha });
      }
      if (records.length === 0) {
        if (Object.keys(limpias).length > 0) {
          // Todo el período quedó limpiado: mismo flujo de éxito que el modo diario
          draftMulti = {}; syncDraftMultiToStorage(); saving = false;
          capturarOriginalMulti();
          if (pendingRefreshOnSave) { pendingRefreshOnSave = false; refreshingSilent = true; if (selectedColegio && selectedAno) fetchGrados(); }
            await bridge.emit("show-toast", { message: t('asis.toast.limpiadaOk'), type: "success" });
          onDataChange('asistencia', { immediate: true });
          skipNextRefresh = true;
          await bridge.emit("asistencia-updated");
        } else {
          saving = false;
          await bridge.emit("show-toast", { message: t('asis.toast.nadaQueGuardar'), type: "warning" });
        }
        return;
      }
      await bridge.invoke("save_asistencia", { records });
      draftMulti = {}; syncDraftMultiToStorage(); saving = false;
      capturarOriginalMulti();
      if (pendingRefreshOnSave) { pendingRefreshOnSave = false; refreshingSilent = true; if (selectedColegio && selectedAno) fetchGrados(); }
      await bridge.emit("show-toast", { message: t('asis.toast.guardadaOk'), type: "success" });
      onDataChange('asistencia', { immediate: true });
      skipNextRefresh = true;
      await bridge.emit("asistencia-updated");
    } catch (error) {
      console.error("Error saving multi attendance:", error);
      await bridge.emit("show-toast", { message: t('asis.error.guardarAsistencia', { msg: String(error) }), type: "error" });
      saving = false;
    }
  }

  function handleEstadoChange(estudianteId: number, estado: string) {
    const current = estudiantes.find(est => est.id === estudianteId)?.estado;
    const newEstado = current === estado ? null : estado;
    draft[estudianteId] = { ...draft[estudianteId], estado: newEstado };
    syncDraftToStorage();
    estudiantes = estudiantes.map(est => est.id === estudianteId ? { ...est, estado: newEstado } : est);
  }

  function handleEstadoChangeMulti(estudianteId: number, fecha: string, estado: string) {
    const est = estudiantesMulti.find(e => e.id === estudianteId);
    if (!est) return;
    const current = est.dias[fecha]?.estado || null;
    const currentDraft = draftMulti[estudianteId]?.[fecha]?.estado;
    const effectiveCurrent = currentDraft !== undefined ? currentDraft : current;
    const newEstado = effectiveCurrent === estado ? null : estado;
    if (!draftMulti[estudianteId]) draftMulti[estudianteId] = {};
    draftMulti[estudianteId][fecha] = { estado: newEstado, observacion: est.dias[fecha]?.observacion || null };
    syncDraftMultiToStorage();
    estudiantesMulti = estudiantesMulti.map(e => {
      if (e.id !== estudianteId) return e;
      const newDias = { ...e.dias, [fecha]: { ...e.dias[fecha], estado: newEstado } };
      return { ...e, dias: newDias };
    });
  }

  function handleObservacionChange(estudianteId: number, observacion: string) {
    draft[estudianteId] = { ...draft[estudianteId], observacion };
    syncDraftToStorage();
    estudiantes = estudiantes.map(est => est.id === estudianteId ? { ...est, observacion } : est);
  }

  function handleObservacionChangeMulti(estudianteId: number, fecha: string, observacion: string) {
    if (!draftMulti[estudianteId]) draftMulti[estudianteId] = {};
    const existing = estudiantesMulti.find(e => e.id === estudianteId)?.dias[fecha];
    draftMulti[estudianteId][fecha] = { estado: draftMulti[estudianteId][fecha]?.estado ?? existing?.estado ?? null, observacion };
    syncDraftMultiToStorage();
    estudiantesMulti = estudiantesMulti.map(e => {
      if (e.id !== estudianteId) return e;
      return { ...e, dias: { ...e.dias, [fecha]: { ...e.dias[fecha], observacion } } };
    });
  }

  async function marcarTodos(estado: string) {
    const n = periodoEfectivo === "diario" ? getActiveStudentCount() : estudiantesMulti.length * fechasPeriodo.length;
    if (n === 0) return;
    const etiqueta = estado === 'P' ? t('asis.estado.presente') : estado === 'A' ? t('asis.estado.ausente') : t('asis.estado.justificado');
    const alcance = periodoEfectivo === "diario"
      ? t('asis.rellenar.estudiantes', { n: getActiveStudentCount() })
      : t('asis.todos.estudiantesxDias', { nEst: estudiantesMulti.length, nDias: fechasPeriodo.length });
    const ok = await bridge.dialog.ask(
      t('asis.todos.pregunta', { etiqueta, estado }) + '\n\n' + t('asis.todos.aplicara', { alcance }),
      { title: t('asis.todos.titulo', { estado: etiqueta }), kind: 'info', okLabel: t('asis.todos.ok'), cancelLabel: t('comun.cancelar') },
    );
    if (!ok) return;
    if (periodoEfectivo === "diario") {
      estudiantes.forEach(est => { draft[est.id] = { ...draft[est.id], estado }; });
      syncDraftToStorage();
      estudiantes = estudiantes.map(est => ({ ...est, estado }));
    } else {
      for (const est of estudiantesMulti) {
        for (const fecha of fechasPeriodo) {
          if (!draftMulti[est.id]) draftMulti[est.id] = {};
          draftMulti[est.id][fecha] = { ...draftMulti[est.id][fecha], estado };
        }
      }
      syncDraftMultiToStorage();
      estudiantesMulti = estudiantesMulti.map(est => {
        const newDias = { ...est.dias };
        for (const fecha of fechasPeriodo) {
          newDias[fecha] = { ...newDias[fecha], estado };
        }
        return { ...est, dias: newDias };
      });
    }
  }

  function confirmClearAllStatus() {
    if (periodoEfectivo === "diario") {
      estudiantes.forEach(est => { draft[est.id] = { estado: "-", observacion: '' }; });
      syncDraftToStorage();
      estudiantes = estudiantes.map(est => ({ ...est, estado: "-", observacion: '' }));
    } else {
      for (const est of estudiantesMulti) {
        for (const fecha of fechasPeriodo) {
          if (!draftMulti[est.id]) draftMulti[est.id] = {};
          draftMulti[est.id][fecha] = { estado: "-", observacion: '' };
        }
      }
      syncDraftMultiToStorage();
      estudiantesMulti = estudiantesMulti.map(est => {
        const newDias = { ...est.dias };
        for (const fecha of fechasPeriodo) {
          newDias[fecha] = { estado: "-", observacion: '' };
        }
        return { ...est, dias: newDias };
      });
    }
    bridge.emit("show-toast", { message: t('asis.limpiar.aviso'), type: "info" });
  }

  async function handleManualSave() {
    if (!hasUnsavedChanges) return;
    const ok = await bridge.dialog.ask(t('asis.confirmar.guardar'), {
      title: t('asis.confirmar.guardarTitulo'), kind: 'info',
      okLabel: t('comun.guardar'), cancelLabel: t('comun.cancelar'),
    });
    if (!ok) return;
    if (periodoEfectivo === "diario") {
      saveChanges(estudiantes);
    } else {
      saveChangesMulti();
    }
  }

  async function limpiarAsistencia() {
    if (getActiveStudentCount() === 0) return;
    const ok = await bridge.dialog.ask(t('asis.limpiar.pedirGuardar'), { title: t('asis.limpiar.confirmarTitulo'), kind: 'warning', okLabel: t('asis.limpiar.confirmar'), cancelLabel: t('comun.cancelar') });
    if (!ok) return;
    confirmClearAllStatus();
  }

  /**
   * `type` es SOLO el título del modal de resumen (no un valor de dominio: no
   * filtra ni viaja a la BD), así que se le pasa la etiqueta ya traducida.
   */
  function handleCardClick(type: string, stats: { total: number; m: number; f: number }) {
    showSummaryModal = { show: true, type, stats };
  }

  function toggleObs(est: EstudianteAsistencia) {
    if (obsModalStudent?.id === est.id) { obsModalStudent = null; expandedObs = {}; }
    else { obsModalStudent = est; expandedObs = { [est.id]: true }; }
  }

  /**
   * Marcado con los tres botones del mouse sobre una celda de la grilla.
   *
   *   izquierdo = Presente · derecho = Ausente · medio = Justificado
   *
   * Volver a apretar el mismo botón borra la marca (toggle).
   *
   * ⚠️ El botón central se atiende en `onmousedown` y NO en `onauxclick`: poner
   * un `auxclick` con la lógica hacía que el mismo gesto disparara DOS veces (una
   * por `mousedown`, otra por `auxclick`) y el toggle se cancelaba solo — la
   * celda no cambiaba nunca. Igual con el derecho: `oncontextmenu` también
   * dispara `mousedown`, así que el `contextmenu` solo cancela el menú nativo.
   *
   * ⚠️ El botón central dispara el "modo desplazamiento" de Windows (el cursor
   * cambia a flecha y arrastrar panea la página). Se frena con
   * `preventDefault()` en `mousedown` + un `onauxclick` que SOLO cancela: el
   * primero evita la activación y el segundo impide que el autoscroll arranque al
   * soltar. NO restrictarlo "para no romper la rueda": la rueda dispara `wheel`,
   * no `mousedown`, así que nunca llega con `button === 1` y el scroll con la
   * rueda sigue funcionando igual.
   */
  /** Effective state of one grid cell: the draft wins over the saved value. */
  function estadoEfectivoMulti(estId: number, fecha: string): string | null {
    const est = estudiantesMulti.find(e => e.id === estId);
    const current = est?.dias[fecha]?.estado || null;
    const draftD = draftMulti[estId]?.[fecha]?.estado;
    return draftD !== undefined ? draftD : current;
  }

  /** Writes the state of one grid cell into the draft and the local list. */
  function aplicarEstadoMulti(estId: number, fecha: string, newEstado: string | null) {
    const est = estudiantesMulti.find(e => e.id === estId);
    if (!est) return;
    if (!draftMulti[estId]) draftMulti[estId] = {};
    draftMulti[estId][fecha] = { estado: newEstado, observacion: est.dias[fecha]?.observacion || null };
    syncDraftMultiToStorage();
    estudiantesMulti = estudiantesMulti.map(e => {
      if (e.id !== estId) return e;
      const newDias = { ...e.dias, [fecha]: { ...e.dias[fecha], estado: newEstado } };
      return { ...e, dias: newDias };
    });
  }

  function handleMouseEstadoClick(e: MouseEvent, estId: number, fecha: string, boton: number) {
    if (enInforme) return;
    // button 0 = left, 1 = middle, 2 = right
    const map: Record<number, string | null> = { 0: 'P', 2: 'A', 1: 'J' };
    const nuevo = map[boton];
    if (nuevo === undefined) return;
    e.preventDefault();
    // Toggle: pressing the same button again clears the mark.
    const effectiveCurrent = estadoEfectivoMulti(estId, fecha);
    aplicarEstadoMulti(estId, fecha, effectiveCurrent === nuevo ? null : nuevo);
  }

  /**
   * Touch equivalent of `handleMouseEstadoClick` for the mobile grid
   * (Android weekly/monthly): a touch device has no right/middle button, so a
   * tap cycles through every state.
   *
   *   empty → P → A → J → empty
   *
   * Without the cycle the only reachable state was `P`, which made the cells
   * look "stuck on Present" no matter how many times they were tapped.
   */
  function handleTapEstadoCiclo(estId: number, fecha: string) {
    if (enInforme) return;
    const ciclo = ['P', 'A', 'J'] as const;
    const actual = estadoEfectivoMulti(estId, fecha);
    const idx = actual ? ciclo.indexOf(actual as typeof ciclo[number]) : -1;
    const newEstado = idx >= ciclo.length - 1 ? null : ciclo[idx + 1];
    aplicarEstadoMulti(estId, fecha, newEstado);
  }

  function getObsMulti(estudianteId: number, fecha: string): string {
    const est = estudiantesMulti.find(e => e.id === estudianteId);
    if (!est) return '';
    const d = est.dias[fecha];
    const draftD = draftMulti[estudianteId]?.[fecha];
    return draftD?.observacion ?? d?.observacion ?? '';
  }

  /** Cuenta cuántos días del período tienen ese estado (incluye borrador sin guardar). */
  function countMultiEstados(estId: number, estado: string): number {
    const est = estudiantesMulti.find(e => e.id === estId);
    if (!est) return 0;
    let n = 0;
    for (const f of fechasPeriodo) {
      const draftD = draftMulti[estId]?.[f];
      const eff = draftD?.estado !== undefined ? draftD.estado : (est.dias[f]?.estado || null);
      if (eff === estado) n++;
    }
    return n;
  }

  /**
   * Etiqueta visible de un estado. El `id` ('P'/'A'/'J') es el valor de dominio
   * que viaja a la BD y NO se traduce; solo la etiqueta.
   */
  function etiquetaEstado(estado: string | null): string {
    if (estado === 'P') return t('asis.estado.presente');
    if (estado === 'A') return t('asis.estado.ausente');
    if (estado === 'J') return t('asis.estado.justificado');
    return '—';
  }

  async function handleFilterChange(setter: (v: any) => void, value: any) {
    // En el informe no se escribe nada: no hay borradores que preguntar por
    // guardar, el filtro simplemente se aplica.
    if (enInforme) { setter(value); return; }
    if (hasUnsavedChanges) {
      const answer = await bridge.dialog.ask(t('asis.confirmar.sinGuardar'), { title: t('asis.confirmar.sinGuardarTitulo'), kind: 'warning', okLabel: t('comun.guardar'), cancelLabel: t('asis.confirmar.descartar') });
      if (answer) {
        if (periodoEfectivo === "diario") { await saveChanges(estudiantes); } else { await saveChangesMulti(); }
        setter(value);
      } else {
        draft = {}; syncDraftToStorage(); draftMulti = {}; syncDraftMultiToStorage();
        // Restaurar los estados del servidor (el diff es real ahora)
        estudiantes = estudiantes.map(est => {
          const o = originalDiario[est.id];
          return o ? { ...est, estado: o.estado as any, observacion: o.observacion } : est;
        });
        estudiantesMulti = estudiantesMulti.map(est => {
          const newDias: typeof est.dias = {};
          for (const f of fechasPeriodo) {
            const o = originalMulti[`${est.id}|${f}`];
            newDias[f] = { estado: o ? o.estado : (est.dias[f]?.estado ?? null), observacion: o ? o.observacion : (est.dias[f]?.observacion || '') };
          }
          return { ...est, dias: newDias };
        });
        if (pendingRefreshOnSave) { pendingRefreshOnSave = false; refreshingSilent = true; if (selectedColegio && selectedAno) fetchGrados(); }
        setter(value);
      }
    } else { setter(value); }
  }

  function getActiveStudentCount(): number {
    if (periodoEfectivo === "diario") return estudiantes.length;
    return estudiantesMulti.length;
  }

  function getMultiStats(estado: string) {
    let total = 0, m = 0, f = 0;
    for (const est of filteredEstudiantesMulti) {
      for (const fecha of fechasPeriodo) {
        const d = est.dias[fecha];
        const draftD = draftMulti[est.id]?.[fecha];
        const effective = draftD?.estado !== undefined ? draftD.estado : (d?.estado || null);
        if (effective === estado) {
          total++;
          if (est.sexo === 'M') m++;
          else f++;
        }
      }
    }
    return { total, m, f };
  }

  // ── Informe (solo lectura): rango, encabezados, impresión y exportación ──
  // En "Tomar asistencia" nada de esto se usa; en el informe es lo único que
  // hace falta además de la grilla, que ya es la misma en los dos modos.

  /** Rango real del período visible. El informe corta el mes en curso en hoy. */
  let rangoFechas = $derived.by(() => {
    const fechas = getFechasPeriodo();
    return { inicio: fechas[0] ?? '', fin: fechas[fechas.length - 1] ?? '' };
  });
  let fechaInicio = $derived(rangoFechas.inicio);
  let fechaFin = $derived(rangoFechas.fin);

  let colegioNombre = $derived(colegios.find(c => c.id === selectedColegio)?.nombre || "");
  let gradoNombre = $derived(grados.find(g => g.id === selectedGrado)?.nombre || "");
  let seccionNombre = $derived(secciones.find(s => s.id === selectedSeccion)?.nombre || "");

  /**
 * Meses en texto largo para el encabezado del período y el nombre del archivo.
 *
 * Antes eran una tabla fija en español (`MESES_ES`) y el encabezado quedaba en
 * español aunque la app estuviera en inglés. Ahora salen de `lib/fecha.ts`, que
 * tiene los dos idiomas. Se mantiene la función local porque el reporte lo
 * consume en varios puntos y el nombre no cambia.
 */
  function nombreMesEs(m: number): string { return nombreMes(m, getLocale(), true); }
  /** Fecha en texto largo: "1 de Septiembre" (es) / "September 1" (en). */
  function fechaLarga(iso: string): string {
    return fmtFechaLarga(iso, getLocale()) || iso || '';
  }

  /**
   * Rango del período para los encabezados, entre paréntesis y con el mes en
   * texto: "(01 de Septiembre al 30 de Septiembre)". Se usan las fechas reales
   * del período, así que en el mes en curso termina el día de hoy.
   */
  let encabezadoPeriodo = $derived(`(${fechaLarga(fechaInicio)} al ${fechaLarga(fechaFin)})`);
  /** Etiqueta del período: "Septiembre" (mensual) o "Semana 3 Septiembre" (semanal). */
  let periodoEtiqueta = $derived(
    periodoEfectivo === 'semanal'
      ? `Semana ${semanaActiva} ${nombreMesEs(mesSeleccionado)}`
      : nombreMesEs(mesSeleccionado)
  );
  /** Columnas de fechas para imprimir/exportar: hábiles del período, sin los sin clases. */
  let fechasColumnas = $derived(fechasVisibles.filter(fv => !fv.sinClases).map(fv => fv.fecha));

  /** Nota en español para el PDF/impresión con los días sin clases del período. */
  let diasSinClasesNota = $derived.by(() => {
    const marcadas = diasSinClases.filter(d => d.fecha >= fechaInicio && d.fecha <= fechaFin);
    if (marcadas.length === 0) return '';
    return 'Sin clases: ' + marcadas.map(d => `${fmtDM(d.fecha)} (${d.descripcion})`).join(', ');
  });

  interface ParAsistencia {
    colegioId: number; colegioNombre: string;
    gradoId: number; gradoNombre: string;
    seccionId: number; seccionNombre: string;
  }

  let exportandoMasivo = $state(false);
  let progresoMasivo = $state('');
  let printHtml: string | null = $state(null);
  let previewZoom = $state(1);

  /** Estado efectivo (borrador incluido) de un estudiante en una fecha. */
  function estadoEnFecha(est: EstudianteMulti, fecha: string): string {
    const dDraft = draftMulti[est.id]?.[fecha];
    const eff = dDraft?.estado !== undefined ? dDraft.estado : (est.dias[fecha]?.estado || null);
    return eff ?? '-';
  }

  function obsEnFecha(est: EstudianteMulti, fecha: string): string {
    const dDraft = draftMulti[est.id]?.[fecha];
    return dDraft?.observacion ?? est.dias[fecha]?.observacion ?? '';
  }

  /** Estado de una fila devuelta por `get_asistencia_rango` (`"fecha:estado"`). */
  function estadoDelReporte(item: AsistenciaReporteItem, fecha: string): string {
    const found = item.fechas.find(f => f.startsWith(fecha));
    return found ? found.split(':')[1] : '-';
  }

  /**
   * Columnas de un período dado, según la config semanal del colegio y
   * excluye los marcados como sin clases (no cuentan P/A/J).
   */
  function columnasDePeriodo(cfg: ColegioDiasAsistencia | null, sinClases: DiaSinClase[]): string[] {
    const diasMap: Record<number, boolean> = {
      0: cfg?.domingo ?? true, 1: cfg?.lunes ?? true, 2: cfg?.martes ?? true,
      3: cfg?.miercoles ?? true, 4: cfg?.jueves ?? true, 5: cfg?.viernes ?? true, 6: cfg?.sabado ?? true,
    };
    const marcadas = new Set(sinClases.map(d => d.fecha));
    const out: string[] = [];
    const temp = new Date(fechaInicio + "T12:00:00");
    const fin = new Date(fechaFin + "T12:00:00");
    while (temp <= fin) {
      const iso = getLocalDateISOString(temp);
      if (diasMap[temp.getDay()] && !marcadas.has(iso)) out.push(iso);
      temp.setDate(temp.getDate() + 1);
    }
    return out;
  }

  /**
   * Un solo PDF con una hoja por cada grado/seccion de TODOS los colegios del
   * año lectivo seleccionado. El nombre del archivo lleva el período:
   * `Asistencia_Septiembre_2026.pdf` (mensual) o
   * `Asistencia_Semana3_Septiembre_2026.pdf` (semanal).
   *
   * Trae sus propios datos por pareja (colegio, grado, sección) porque el
   * alcance es TODOS los colegios, no el que está filtrado en pantalla.
   */
  async function exportarPdfAsistencia() {
    if (!selectedAno || !fechaInicio || !fechaFin) {
      await bridge.emit("show-toast", { message: t('inf.export.sinAno'), type: 'warning' });
      return;
    }

    try {
      exportandoMasivo = true;
      progresoMasivo = t('inf.export.preparando');

      const anoNombre = anos.find(a => a.id === selectedAno)?.nombre || String(selectedAno);
      if (colegios.length === 0) {
        await bridge.emit("show-toast", { message: t('inf.export.sinColegios'), type: 'warning' });
        exportandoMasivo = false;
        return;
      }

      const pares: ParAsistencia[] = [];
      for (const col of colegios) {
        const gradosList: CategoryItem[] = await bridge.invoke("get_grados_by_colegio", { colegioId: col.id, anoLectivoId: Number(selectedAno) });
        for (const grado of gradosList) {
          const seccionesList: CategoryItem[] = await bridge.invoke("get_secciones_by_grado_colegio", { gradoId: grado.id, colegioId: col.id, anoLectivoId: Number(selectedAno) });
          for (const sec of seccionesList) {
            pares.push({
              colegioId: col.id, colegioNombre: col.nombre,
              gradoId: grado.id!, gradoNombre: grado.nombre,
              seccionId: sec.id!, seccionNombre: sec.nombre,
            });
          }
        }
      }
      if (pares.length === 0) {
        await bridge.emit("show-toast", { message: t('inf.export.sinGrados'), type: 'warning' });
        exportandoMasivo = false;
        return;
      }

      const configCache = new Map<number, ColegioDiasAsistencia | null>();
      const tablas: TablaAsistenciaPdf[] = [];

      for (let i = 0; i < pares.length; i++) {
        const p = pares[i];
        progresoMasivo = t('inf.export.progreso', { p: `${i + 1}/${pares.length}`, s: `${p.gradoNombre} - ${p.seccionNombre}` });

        if (!configCache.has(p.colegioId)) {
          try { configCache.set(p.colegioId, await bridge.invoke<ColegioDiasAsistencia>("get_colegio_dias_asistencia", { colegioId: p.colegioId })); }
          catch { configCache.set(p.colegioId, null); }
        }
        const cfg = configCache.get(p.colegioId) || null;
        const sinClases: DiaSinClase[] = await bridge.invoke<DiaSinClase[]>("get_dias_sin_clases", {
          colegioId: p.colegioId, gradoId: p.gradoId, seccionId: p.seccionId, fechaInicio, fechaFin,
        }).catch(() => [] as DiaSinClase[]);

        const filas: AsistenciaReporteItem[] = await bridge.invoke("get_asistencia_rango", {
          fechaInicio, fechaFin, anoLectivoId: Number(selectedAno),
          colegioId: p.colegioId, gradoId: p.gradoId, seccionId: p.seccionId,
        });
        const conSexo = selectedSexo ? filas.filter(e => e.sexo === selectedSexo) : filas;
        if (conSexo.length === 0) continue;

        const notaSinClases = sinClases
          .filter(d => d.fecha >= fechaInicio && d.fecha <= fechaFin)
          .map(d => `${fmtDM(d.fecha)} (${d.descripcion})`).join(', ');

        const fechasCols = columnasDePeriodo(cfg, sinClases);
        tablas.push({
          titulo: `${p.gradoNombre} - Sección ${p.seccionNombre}`,
          subtitulo: `${p.colegioNombre} · Año lectivo ${anoNombre}`,
          layout: 'fechas',
          // Sin columna "Sexo": el nombre va teñido con el color de sexo. El dato viaja
          // aparte en `sexos` para que el PDF pueda pintar cada fila.
          headers: ["No.", "Estudiante", ...fechasCols.map(f => fmtFechaCorta(f, getLocale())), "P", "A", "J"],
          sexos: conSexo.map(est => est.sexo),
          body: conSexo.map(est => {
            const estados = fechasCols.map(f => estadoDelReporte(est, f));
            const cuenta = (e: string) => estados.filter(x => x === e).length;
            return [est.nombre, ...estados, cuenta('P'), cuenta('A'), cuenta('J')];
          }),
          nota: notaSinClases || undefined,
          chip: `Sección: ${p.gradoNombre} - ${p.seccionNombre}`,
        });
      }

      if (tablas.length === 0) {
        await bridge.emit("show-toast", { message: t('inf.export.sinEstudiantes'), type: 'warning' });
        exportandoMasivo = false;
        return;
      }

      progresoMasivo = t('inf.export.generandoPdf');
      const sanitize = (s: string) => s.replace(/[<>:"/\\|?*]/g, '_');

      const lineas = [`Período ${encabezadoPeriodo}`];
      if (selectedSexo) lineas.push(`Sexo: ${selectedSexo === 'M' ? 'Masculino' : 'Femenino'}`);
      // Fecha de emisión con el formato estándar (`14/Sep/2026`). Un reporte que
      // va a la dirección del colegio tiene que decir cuándo se sackó, y con el
      // mismo formato que el resto de la app, para que no circulen dos formatos
      // distintos por el mismo colegio.
      // circulando en el mismo colegio.
      lineas.push(`${t('pdf.fechaEmision')}: ${fmtFechaNica(new Date(), getLocale())}`);

      const bytes = await generarPdfAsistencia(
        { titulo: 'Reporte de Asistencia', lineas },
        tablas
      );

      // Destino: School Tracker/Asistencias/<Año Lectivo>, SIN subcarpeta de mes.
      // El período va en el NOMBRE del archivo, que es donde se distingue un
      // PDF del otro: crear una carpeta por mes llenaba el año de carpetas de
      // un solo archivo y costaba más encontrar los reportes que verlos juntos.
      const baseDir = await rutaExportAbsoluta('asistencias', anoNombre);
      await bridge.fs.mkdir(baseDir, { recursive: true }).catch(e => console.log("mkdir:", e));

      const fileName = `Asistencia ${sanitize(periodoEtiqueta)} ${sanitize(anoNombre)}.pdf`;
      const filePath = unirRuta(baseDir, fileName);
      await bridge.fs.writeFile(filePath, bytes);

      exportandoMasivo = false;
      const destino = destinoParaToast(isAndroid, 'asistencias', anoNombre);
      if (isAndroid) {
        const ruta = await bridge.invoke<string>('guardar_en_descargas', {
          path: filePath, mime: 'application/pdf',
          carpeta: subcarpetaRelativa('asistencias', anoNombre), nombre: fileName,
        }).catch(() => "");
        if (ruta) {
          await bridge.emit("show-toast", { message: t('inf.export.hojas', { n: tablas.length, destino }), type: 'success' });
        } else {
          await bridge.emit("show-toast", { message: t('inf.export.sinDescargas'), type: 'warning' });
        }
      } else {
        // La carpeta no se abre sola: el aviso ofrece «Abrir carpeta».
        await bridge.emit("show-toast", {
          message: t('inf.export.hojas', { n: tablas.length, destino }),
          type: 'success',
          accion: { label: t('rep.export.abrirCarpeta'), ruta: baseDir },
        });
      }
    } catch (error) {
      console.error("Error al exportar PDF de asistencia:", error);
      exportandoMasivo = false;
      await bridge.emit("show-toast", { message: t('inf.error.pdf', { msg: error instanceof Error ? error.message : String(error) }), type: 'error' });
    }
  }

  /** Vista previa de impresión: una tabla HTML con las mismas filas de la grilla. */
  async function handlePrintWithIframe() {
    if (filteredEstudiantesMulti.length === 0) {
      await bridge.emit("show-toast", { message: t('inf.print.sinDatos'), type: 'warning' });
      return;
    }
    try {
      const anoNombrePrint = anos.find(a => a.id === selectedAno)?.nombre || String(selectedAno);
      const fechasCols = fechasColumnas;
      // Sin columna "Sexo": el nombre va teñido con el color de sexo, el mismo que
      // se ve en pantalla. El `!important` del bloque @media print es lo que
      // hace que el color sobreviva al diálogo de impresión del navegador,
      // que por defecto descarta los colores de fondo y de texto.
      const headers = ["No.", "Estudiante", ...fechasCols.map(f => f.split('-').slice(1).reverse().join('/')), "P", "A", "J"];
      const rows = filteredEstudiantesMulti.map((est, idx) => {
        const p = fechasCols.filter(f => estadoEnFecha(est, f) === 'P').length;
        const a = fechasCols.filter(f => estadoEnFecha(est, f) === 'A').length;
        const j = fechasCols.filter(f => estadoEnFecha(est, f) === 'J').length;
        return `<tr><td style="text-align:center">${idx + 1}</td><td class="nombre" style="color:${colorSexoExport(est.sexo)}">${est.nombre}</td>${fechasCols.map(f => {
          const estado = estadoEnFecha(est, f);
          const cls = estado === 'P' ? 'estado-P' : estado === 'A' ? 'estado-A' : estado === 'J' ? 'estado-J' : '';
          return `<td class="${cls}">${estado}</td>`;
        }).join('')}<td class="estado-P">${p}</td><td class="estado-A">${a}</td><td class="estado-J">${j}</td></tr>`;
      }).join('');
      previewZoom = 1;
      printHtml = `<!DOCTYPE html><html><head><meta charset="UTF-8"><style>
        body{font-family:Helvetica,Arial,sans-serif;padding:12px;color:#111827}
        .cab{display:flex;gap:7px;align-items:flex-start;margin-bottom:5px}
        .barra{width:4px;align-self:stretch;min-height:26px;background:#10b981;border-radius:2px}
        .titulo{font-size:18px;font-weight:700;color:#111827;line-height:1.15}
        .subtitulo{font-size:11px;color:#4b5563;font-weight:600;margin-top:2px}
        .chips{display:flex;flex-wrap:wrap;gap:4px;margin:6px 0 8px}
        .chip{background:#ecfdf5;border:1px solid #6ee7b7;color:#065f46;border-radius:5px;padding:3px 8px;font-size:9.5px;font-weight:600;white-space:nowrap}
        .chip-neutro{background:#f9fafb;border-color:#d1d5db;color:#374151}
        .chip-alerta{background:#fffbeb;border-color:#fcd34d;color:#92400e}
        table{border-collapse:collapse;width:100%;font-size:8.5px;table-layout:auto}
        thead{display:table-header-group}
        th,td{border:1.4px solid #111827;padding:3px 4px;text-align:center;line-height:1.15}
        th{background:#d1fae5;color:#064e3b;font-weight:700;white-space:nowrap}
        th:first-child{text-align:left}
        td.nombre{color:#000;font-weight:700;text-align:left;white-space:nowrap}
        tbody tr:nth-child(even){background:#f7fdfa}
        .estado-P{color:#047857;font-weight:700}
        .estado-A{color:#b91c1c;font-weight:700}
        .estado-J{color:#a16207;font-weight:700}
        @page{size:letter landscape;margin:8mm}
        @media print{*{-webkit-print-color-adjust:exact!important;print-color-adjust:exact!important}
        th{background:#d1fae5!important}tbody tr:nth-child(even){background:#f7fdfa!important}
        /* El navegador anula el color de texto al imprimir salvo que se pida
           explícitamente; sin esto el nombre del estudiante sale negro. */
        td.nombre{print-color-adjust:exact!important;-webkit-print-color-adjust:exact!important}
        .estado-P{color:#047857!important}.estado-A{color:#b91c1c!important}.estado-J{color:#a16207!important}
        tr{page-break-inside:avoid}}
      </style></head><body>
        <div class="cab">
          <div class="barra"></div>
          <div>
            <div class="titulo">${gradoNombre} - Sección ${seccionNombre}</div>
            <div class="subtitulo">${colegioNombre} · Año lectivo ${anoNombrePrint}</div>
          </div>
        </div>
        <div class="chips">
          <span class="chip">Reporte de Asistencia</span>
          <span class="chip">Período ${encabezadoPeriodo}</span>
          <span class="chip chip-neutro">Sección: ${gradoNombre} - ${seccionNombre}</span>
          ${selectedSexo ? `<span class="chip chip-neutro">Sexo: ${selectedSexo === 'M' ? 'Masculino' : 'Femenino'}</span>` : ''}
          ${diasSinClasesNota ? `<span class="chip chip-alerta">${diasSinClasesNota}</span>` : ''}
        </div>
        <table><thead><tr>${headers.map(h => `<th>${h}</th>`).join('')}</tr></thead><tbody>${rows}</tbody></table>
      </body></html>`;
    } catch (error) {
      console.error("Error generando reporte:", error);
      await bridge.emit("show-toast", { message: t('inf.error.reporteGen'), type: 'error' });
    }
  }
</script>


<div class="page-container" style="height:100%;min-height:0">
  {#if !isAndroidMobile}<SearchFab bind:value={searchTerm} placeholder={t('asis.filtro.buscar')} />{/if}
  <style>
    /* Encabezado: SOLO en Android, y solo con los contadores (los chips).
       En escritorio las tarjetas de resumen de abajo ya llevan esa info. */
       (SF Pro / Inter) y los tokens del design system. */
    .asis-header{display:flex;align-items:center;justify-content:space-between;gap:.75rem;flex-wrap:wrap;padding:.35rem .6rem .25rem;flex-shrink:0}
    .asis-header-badges{display:flex;align-items:center;gap:.3rem;flex-wrap:wrap}
    .asis-badge{display:inline-flex;align-items:center;gap:.3rem;padding:.22rem .55rem;border-radius:999px;font-size:11px;font-weight:600;
      background:var(--bg-tertiary);border:1px solid var(--border);color:var(--text-secondary);white-space:nowrap;
      font-family:-apple-system,BlinkMacSystemFont,'SF Pro Text','Inter',sans-serif}
    .asis-badge :global(svg){width:13px;height:13px;flex-shrink:0}
    .asis-badge.p{color:var(--success);background:color-mix(in srgb,var(--success) 14%,transparent);border-color:color-mix(in srgb,var(--success) 34%,transparent)}
    .asis-badge.a{color:var(--danger);background:color-mix(in srgb,var(--danger) 14%,transparent);border-color:color-mix(in srgb,var(--danger) 34%,transparent)}
    .asis-badge.j{color:var(--warning);background:color-mix(in srgb,var(--warning) 14%,transparent);border-color:color-mix(in srgb,var(--warning) 34%,transparent)}
    .asis-badge.info{color:var(--info);background:color-mix(in srgb,var(--info) 14%,transparent);border-color:color-mix(in srgb,var(--info) 34%,transparent)}

    /* Los chips de estado del encabezado, en UNA sola fila y JUNTOS, uno tras
       otro (mismo criterio que los chips de resumen de EstudiantesPage).
       En movil (`.movil`) las etiquetas son cortas (F·M / E / P / A / J), no
       llevan icono y el ancho es el del contenido: no se reparten la fila.
       El scroll horizontal queda solo como red de seguridad para numeros de 4
       cifras, que no entran de ninguna forma. */
    .asis-header-badges.movil{flex-wrap:nowrap;overflow-x:auto;width:100%;
      scrollbar-width:none;-ms-overflow-style:none;padding-bottom:1px}
    .asis-header-badges.movil::-webkit-scrollbar{display:none}
    .asis-header-badges.movil .asis-badge{flex:0 0 auto;min-width:0;font-size:11px;
      padding:.22rem .55rem;gap:0;font-variant-numeric:tabular-nums}
    /* Separador del chip combinado F · M. */
    .asis-badge-sep{margin:0 .18rem;opacity:.45}
    /* Encabezado sin titulo (movil): el bloque de titulo/subtitulo no se
       renderiza, asi que el padding superior se recorta para no dejar aire.
       Los chips quedan pegados a la barra de filtros, con una linea tenue. */
    .asis-header.sin-titulo{align-items:center;padding:.35rem .6rem .25rem}
    .asis-header.sin-titulo .asis-header-badges{justify-content:flex-start}
    /* En movil los chips con `stats` abren el modal de resumen: se nota al
       tocarlos (el resto del sistema usa el mismo feedback). */
    .asis-header-badges.movil .asis-badge.tocable{cursor:pointer;transition:transform .12s ease,background .12s ease}
    .asis-header-badges.movil .asis-badge.tocable:active{transform:scale(.94)}

    /* ══ Tarjetas de resumen ═══════════════════════════════════════════════
       Superficie translúcida (card-bg + blur), borde de 1px, radio 18px y
       sombra suave. La barra de acento de 3px va arriba (identidad del
       estado, nunca un fondo completo). */
    .summary-card{background:var(--card-bg);backdrop-filter:var(--blur);-webkit-backdrop-filter:var(--blur);border:1px solid var(--card-border);
      border-radius:var(--radius-lg);box-shadow:var(--shadow);padding:.6rem .3rem;display:flex;flex-direction:column;align-items:center;
      justify-content:center;text-align:center;min-height:74px;min-width:0;transition:transform .14s ease,border-color .14s ease,box-shadow .14s ease;
      user-select:none;-webkit-user-select:none;-webkit-tap-highlight-color:transparent;position:relative;overflow:hidden;cursor:pointer}
    .summary-card:hover{border-color:var(--card-hover-border);box-shadow:var(--shadow-lg)}
    .card-accent{position:absolute;top:0;left:0;right:0;height:3px;border-radius:var(--radius-lg) var(--radius-lg) 0 0}
    .card-icon{display:flex;align-items:center;justify-content:center;margin-bottom:3px;line-height:1;color:var(--text-secondary)}
    .card-icon :global(svg){width:16px;height:16px}
    .card-value{font-size:1.15rem;font-weight:700;color:var(--text-primary);line-height:1.2}
    .card-value.small{font-size:.95rem}
    .card-label{font-size:.62rem;color:var(--text-muted);text-transform:uppercase;letter-spacing:.04em;font-weight:600}
    .card-gender{display:flex;gap:.35rem;margin-top:3px;font-size:.62rem;font-weight:600;color:var(--text-secondary)}
    /* `.gender-m` / `.gender-f` viven en App.css (son globales). Ver el
       comentario de ahí: al estar solo en el scope de esta página, los spans
       de NotasPage no tomaban ningún color. */
    .pct-value{font-size:1.25rem;font-weight:800;line-height:1}
    .progress-bar-bg{width:100%;max-width:52px;height:4px;background:var(--bg-tertiary);border-radius:999px;margin-top:5px;overflow:hidden}
    .progress-bar-fill{height:100%;border-radius:999px;transition:width .6s ease}
    @media(max-width:600px){.asist-summary-grid-mob{grid-template-columns:repeat(2,1fr)}}

    /* ══ Botones de estado (segmented control estilo macOS) ═══════════════
       Pista neutra (bg-tertiary) + radio 7px; el activo se levanta con
       bg-elevated + shadow-sm y toma el color de su estado. */
    .asistencia-opt{width:38px!important;height:38px!important;font-size:.85rem!important;min-width:38px!important;flex-shrink:0!important;
      border-radius:var(--radius-sm)!important;border:1px solid var(--border)!important;background:var(--bg-tertiary)!important;
      color:var(--text-secondary)!important;transition:all .14s ease!important;cursor:pointer!important}
    .asistencia-opt.p{background:color-mix(in srgb,var(--success) 16%,transparent)!important;border-color:var(--success)!important;color:var(--success)!important}
    .asistencia-opt.a{background:color-mix(in srgb,var(--danger) 16%,transparent)!important;border-color:var(--danger)!important;color:var(--danger)!important}
    .asistencia-opt.j{background:color-mix(in srgb,var(--warning) 16%,transparent)!important;border-color:var(--warning)!important;color:var(--warning)!important}
    .asistencia-opt:active{transform:scale(.92)}
    .obs-toggle-btn{width:34px!important;height:34px!important;min-width:34px!important;font-size:.9rem!important;border-radius:var(--radius-sm)!important}

    /* Separador de semanas en la vista mensual: línea vertical al abrir cada bloque */
    .sep-semana{border-left:2px solid var(--border-hover)!important}

    /* ══ Tabla ════════════════════════════════════════════════════════════
       Tarjeta con radio 18px; el encabezado va en `text-muted` 11px
       uppercase (lo aporta App.css) y las filas alternan
       `--table-row-even` / `--table-row-odd`. */
    .custom-table{background:var(--card-bg);border:1px solid var(--card-border);border-radius:var(--radius-lg);box-shadow:var(--shadow)}
    .custom-table thead tr:first-child th:first-child{border-top-left-radius:var(--radius-lg)}
    .custom-table thead tr:first-child th:last-child{border-top-right-radius:var(--radius-lg)}
    .custom-table tbody tr:nth-child(odd){background:var(--table-row-odd)}
    .custom-table tbody tr:nth-child(even){background:var(--table-row-even)}
    .custom-table tbody tr:hover{background:var(--bg-hover)}
    /* Fila 1 de la cabecera: una celda propia por semana. Fondo un tono más
       oscuro que la de fechas para que la banda de semanas se lea como una
       tira propia y no como otra fila de números. */
    /* Header row 1: one cell per week. Solid tone (never derived from
       --ui-solid) so the band stays opaque while the table scrolls and no body
       row shows through it. */
    .custom-table thead tr.fila-semanas th{position:sticky;top:0;z-index:11;background:var(--table-head-band)!important;
      border-bottom:1px solid var(--border);text-align:center;padding:.25rem .3rem;vertical-align:middle;color:var(--text-muted)}
    /* Header row 2 (dates): sticks right below the weeks band. The offset is
       measured from the rendered weeks row (--week-head-h) because its height
       depends on the badge/range font; a hardcoded top let the dates row tuck
       under the band while scrolling. The extra -1px pushes the row slightly
       under the band (it paints on top, z-index 11) so clientHeight rounding
       never leaves a see-through hairline between the two rows. */
    .custom-table thead tr.fila-fechas th{position:sticky;top:calc(var(--week-head-h,45px) - 1px);z-index:10;background:var(--bg-secondary)!important;
      font-size:.7rem;white-space:nowrap;text-align:center;min-width:48px;padding:.35rem .45rem;color:var(--text-muted)}
    /* Las celdas que cruzan las dos filas (#, Estudiante, P/A/J) se quedan arriba. */
    .custom-table thead th.cab-cruce{position:sticky;top:0;z-index:12;background:var(--bg-secondary)!important;font-size:.7rem;text-align:center;color:var(--text-muted)}
    /* Píldora de semana: ahora ocupa toda la celda del bloque, así que puede
       ir bastante más grande. Antes iba apretada dentro de una celda de fecha.
       En la vista mensual es además el BOTÓN que marca/desmarca la semana. */
    .semana-badge{display:inline-flex;align-items:center;justify-content:center;font-family:inherit;font-size:.72rem;font-weight:700;
      letter-spacing:.04em;color:var(--primary-color);background:color-mix(in srgb,var(--primary-color) 16%,transparent);
      border:1px solid color-mix(in srgb,var(--primary-color) 34%,transparent);border-radius:999px;padding:1px 9px;line-height:1.4;
      -webkit-appearance:none;appearance:none;transition:filter .14s ease}
    .semana-badge.fch-chip{cursor:pointer}
    .semana-badge.fch-chip:hover{filter:brightness(1.25)}
    .semana-badge.fch-chip:active{transform:translateY(1px)}
    .semana-badge:disabled{opacity:1;cursor:default}
    /* Semana ya marcada sin clases: mismo ámbar que el resto de los avisos. */
    .semana-badge.marcada{color:var(--warning);background:color-mix(in srgb,var(--warning) 16%,transparent);
      border-color:color-mix(in srgb,var(--warning) 42%,transparent)}
    .semana-rango{display:block;font-size:.6rem;font-weight:600;color:var(--text-muted);letter-spacing:.02px;
      margin-top:1px;white-space:nowrap}
    /* Semana señalada desde el modal de Sin Clases */
    .custom-table thead th.semana-hl{background:color-mix(in srgb,var(--primary-color) 22%,var(--bg-secondary))!important}
    .semana-hl-ini{border-left:2px solid var(--primary-color)!important}
    .semana-hl-fin{border-right:2px solid var(--primary-color)!important}
    .custom-table thead th{position:sticky;top:0;z-index:10;background:var(--bg-secondary)!important;
      font-size:11px;letter-spacing:.03em;font-weight:600;color:var(--text-muted)}
    /* El estado va arriba y la observación abajo, en la misma celda. El popover
       por hover se elimino: aparecia tambien al pasar el cursor por el input de
       observacion (este contenedor lo incluye) y tapaba el texto. El marcado se
       hace con los botones del mouse sobre el recuadro de estado. */
    .celda-estado{display:flex;flex-direction:column;gap:.15rem}
    .ciclo-cell{width:32px;height:32px;border-radius:var(--radius-sm);display:flex;align-items:center;justify-content:center;
      font-size:.75rem;font-weight:700;cursor:pointer;transition:all .14s ease;border:1px solid var(--border);
      background:var(--bg-tertiary);color:var(--text-muted);margin:0 auto}
    .ciclo-cell:hover{border-color:var(--border-hover);background:var(--bg-hover)}
    .ciclo-cell:active{transform:scale(.92)}
    .ciclo-cell.estado-p{background:color-mix(in srgb,var(--success) 16%,transparent);border-color:var(--success);color:var(--success)}
    .ciclo-cell.estado-a{background:color-mix(in srgb,var(--danger) 16%,transparent);border-color:var(--danger);color:var(--danger)}
    .ciclo-cell.estado-j{background:color-mix(in srgb,var(--warning) 16%,transparent);border-color:var(--warning);color:var(--warning)}

    .mensual-chip-row{display:flex;align-items:center;gap:.4rem;overflow-x:auto;padding-bottom:.2rem}
    /* Un bloque por semana dentro de la fila horizontal: la píldora S{n} y,
       a su izquierda, el separador vertical (como la tabla de escritorio). */
    .mensual-semana-grupo{display:flex;align-items:center;gap:3px;flex-shrink:0;padding-left:.4rem;border-left:1px solid var(--border)}
    .mensual-semana-grupo:first-child{padding-left:0;border-left:none}
    .mensual-chip{width:28px;height:28px;border-radius:var(--radius-sm);display:flex;align-items:center;justify-content:center;
      font-size:.65rem;font-weight:700;cursor:pointer;flex-shrink:0;border:1px solid var(--border);background:var(--bg-tertiary);
      color:var(--text-muted);transition:all .14s ease}
    .mensual-chip:hover{border-color:var(--border-hover);background:var(--bg-hover)}
    .mensual-chip:active{transform:scale(.9)}
    .mensual-chip.estado-p{background:color-mix(in srgb,var(--success) 16%,transparent);border-color:var(--success);color:var(--success)}
    .mensual-chip.estado-a{background:color-mix(in srgb,var(--danger) 16%,transparent);border-color:var(--danger);color:var(--danger)}
    .mensual-chip.estado-j{background:color-mix(in srgb,var(--warning) 16%,transparent);border-color:var(--warning);color:var(--warning)}
    /* Chip de un día marcado sin clases: ámbar, con el ícono de "sin clases"
       DENTRO del chip (al lado del número) y NO marcable. Al tocarlo se
       reactiva ese día puntual.
       El ícono va inline y NO como `::after` con offsets negativos: el chip vive
       dentro de `.mensual-chip-row`, que tiene `overflow-x:auto` (y por ende
       `overflow-y` computa a `auto`), así que cualquier cosa que sobresalga del
       chip se ve ENTrecortada. Por eso el chip es `width:auto` cuando es sin
       clases (no rompe nada: la fila es de scroll, no una grilla). */
    .mensual-chip.conf-sin-clases{width:auto;min-width:28px;padding:0 6px;gap:3px;
      background:color-mix(in srgb,var(--warning) 14%,transparent);border-color:color-mix(in srgb,var(--warning) 42%,transparent);color:var(--warning)}
    .mensual-chip.conf-sin-clases :global(svg){width:11px;height:11px}

    /* Selector de estado de la fila diaria: pista neutra, el activo se levanta
       con superficie sólida + sombra y toma el color de su estado. */
    .asistencia-btn{padding:.32rem .8rem;border-radius:var(--radius-sm);font-size:.78rem;font-weight:600;cursor:pointer;
      border:1px solid var(--border);background:var(--bg-tertiary);color:var(--text-secondary);white-space:nowrap;
      transition:all .14s ease;-webkit-tap-highlight-color:transparent}
    .asistencia-btn:hover{border-color:var(--border-hover);background:var(--bg-hover)}
    .asistencia-btn:active{transform:scale(.95)}
    .asistencia-btn.p{background:var(--bg-elevated);box-shadow:var(--shadow-sm);border-color:var(--success);color:var(--success)}
    .asistencia-btn.a{background:var(--bg-elevated);box-shadow:var(--shadow-sm);border-color:var(--danger);color:var(--danger)}
    .asistencia-btn.j{background:var(--bg-elevated);box-shadow:var(--shadow-sm);border-color:var(--warning);color:var(--warning)}
    .pct-indicator{font-size:.85rem;font-weight:700;white-space:nowrap}

    /* Inputs: fondo de input, borde de input, radio 7px y anillo de foco. */
    .obs-inline{width:100%;padding:.32rem .55rem;border-radius:var(--radius-sm);border:1px solid var(--input-border);
      background:var(--input-bg);color:var(--text-primary);font-size:.75rem;outline:none;box-sizing:border-box;transition:border-color .14s ease,box-shadow .14s ease}
    .obs-inline:focus{border-color:var(--input-focus-border);box-shadow:0 0 0 3.5px var(--primary-light)}
    .semanal-status{display:inline-block;padding:.25rem .4rem;border-radius:var(--radius-sm);font-size:.7rem;font-weight:700;
      cursor:pointer;border:1px solid var(--border);background:var(--bg-tertiary);color:var(--text-secondary);
      transition:all .14s ease;white-space:nowrap;text-align:center;user-select:none;width:100%;box-sizing:border-box}
    .semanal-status:active{transform:scale(.95)}
    .semanal-status.estado-p{background:var(--bg-elevated);box-shadow:var(--shadow-sm);border-color:var(--success);color:var(--success)}
    .semanal-status.estado-a{background:var(--bg-elevated);box-shadow:var(--shadow-sm);border-color:var(--danger);color:var(--danger)}
    .semanal-status.estado-j{background:var(--bg-elevated);box-shadow:var(--shadow-sm);border-color:var(--warning);color:var(--warning)}
    .semanal-obs{width:100%;padding:.2rem .35rem;border-radius:var(--radius-sm);border:1px solid var(--input-border);
      background:var(--input-bg);color:var(--text-primary);font-size:.6rem;outline:none;box-sizing:border-box;margin-top:2px;
      transition:border-color .14s ease,box-shadow .14s ease}
    /* Informe: la observación se LEE, no se edita. Mismo ancho y fuente que el
       input para que la celda no cambie de tamaño entre modos. */
    .semanal-obs.solo-lectura{display:block;white-space:pre-wrap;text-align:left;cursor:default;color:var(--text-secondary);background:transparent;border-color:transparent}
    .semanal-obs:focus{border-color:var(--input-focus-border);box-shadow:0 0 0 3.5px var(--primary-light)}

    /* Popover propio de selección de semana (12px, superficie elevada). */
    .pop-wrap{position:relative;display:block;width:100%}
    .pop-trigger{display:flex;align-items:center;justify-content:space-between;gap:.4rem;text-align:left;cursor:pointer}
    .pop-caret{color:var(--text-muted);font-size:.7rem;flex-shrink:0;display:flex;align-items:center}
    .pop-caret :global(svg){width:14px;height:14px;display:block}
    .pop-panel{position:absolute;top:calc(100% + 6px);left:0;width:min(280px,calc(100vw - 40px));box-sizing:border-box;padding:.75rem;
      border-radius:var(--radius);background:var(--bg-elevated);backdrop-filter:var(--blur);-webkit-backdrop-filter:var(--blur);
      border:1px solid var(--border);box-shadow:var(--shadow-lg);z-index:1200;outline:none;animation:pop-in .15s cubic-bezier(.34,1.3,.64,1)}
    @keyframes pop-in{from{opacity:0;transform:translateY(-6px)}to{opacity:1;transform:none}}
    .pop-mes{display:flex;align-items:center;justify-content:space-between;margin-bottom:.55rem}
    .pop-nav{width:26px;height:26px;border-radius:var(--radius-sm);border:1px solid var(--border);background:var(--bg-tertiary);
      color:var(--text-secondary);font-size:.85rem;cursor:pointer;display:flex;align-items:center;justify-content:center;transition:all .14s ease}
    .pop-nav:hover{background:var(--bg-hover);color:var(--text-primary);border-color:var(--border-hover)}
    .pop-nav:disabled{opacity:.35;cursor:default;background:var(--bg-tertiary);color:var(--text-secondary);border-color:var(--border)}
    .pop-nav:disabled svg{color:var(--text-secondary)}
    .pop-nav svg{width:18px;height:18px;display:block;flex:none;color:var(--text-primary)}
    .pop-mes-txt{font-weight:700;font-size:.8rem;color:var(--text-primary)}
    .pop-sems{display:flex;flex-direction:column;gap:3px;max-height:240px;overflow-y:auto}
    .pop-sem{display:flex;align-items:center;justify-content:space-between;gap:.5rem;padding:.5rem .6rem;border:none;
      border-radius:var(--radius-sm);background:transparent;color:var(--text-primary);font-size:.76rem;font-weight:600;cursor:pointer;
      text-align:left;transition:all .14s ease;-webkit-tap-highlight-color:transparent;border-left:2px solid transparent}
    .pop-sem:hover{background:var(--bg-hover)}
    .pop-sem.sel{background:color-mix(in srgb,var(--primary-color) 16%,transparent);border-left-color:var(--primary-color);color:var(--text-primary)}
    .pop-sem-n{font-weight:700}
    .pop-sem-rango{color:var(--text-muted);font-size:.68rem}

    /* Aviso de día sin clases (ámbar). */
    .dsc-banner{display:flex;align-items:center;gap:1rem;margin:1rem;padding:1.1rem 1.3rem;border-radius:var(--radius-lg);
      background:color-mix(in srgb,var(--warning) 12%,transparent);backdrop-filter:var(--blur);-webkit-backdrop-filter:var(--blur);
      border:1px solid color-mix(in srgb,var(--warning) 34%,transparent);animation:dsc-in .2s cubic-bezier(.34,1.3,.64,1)}
    @keyframes dsc-in{from{opacity:0;transform:translateY(-6px)}to{opacity:1;transform:none}}
    .dsc-icon{width:50px;height:50px;border-radius:var(--radius);background:color-mix(in srgb,var(--warning) 16%,transparent);
      border:1px solid color-mix(in srgb,var(--warning) 34%,transparent);display:flex;align-items:center;justify-content:center;color:var(--warning);flex-shrink:0}
    .dsc-icon :global(svg){width:22px;height:22px}
    /* Fuera del periodo lectivo: mismo aviso, en el acento de marca. */
    .dsc-banner.periodo{background:color-mix(in srgb,var(--primary-color) 10%,transparent);
      border-color:color-mix(in srgb,var(--primary-color) 30%,transparent);flex-wrap:wrap}
    .dsc-banner.periodo .dsc-icon{background:color-mix(in srgb,var(--primary-color) 14%,transparent);
      border-color:color-mix(in srgb,var(--primary-color) 30%,transparent);color:var(--primary-color)}
    .dsc-badge{display:inline-block;padding:.22rem .6rem;border-radius:999px;font-size:.62rem;font-weight:700;letter-spacing:.04em;
      text-transform:uppercase;background:color-mix(in srgb,var(--warning) 15%,transparent);
      border:1px solid color-mix(in srgb,var(--warning) 36%,transparent);color:var(--warning);white-space:nowrap}
    .custom-table thead th.dsc-th{color:var(--warning)!important}
    .fch-th{cursor:pointer;transition:filter .14s ease,background .14s ease}
    .fch-th:hover{filter:brightness(1.35)}
    /* Columna de un día marcado como "sin clases".
       El ancho va FIJO en `--ancho-dsc`: antes la celda solo tenía
       `min-width`, y en una tabla con `table-layout:auto` el ancho lo fija el
       contenido más ancho — al escribir un motivo largo la columna se estiraba
       y empujaba todas las demás fuera de la vista.

       El `width` del motivo es lo que realmente ancla la celda: un `max-width`
       en el `<td>` es solo una sugerencia cuando la tabla es de ancho
       automático. Fijarlo en el bloque de texto sí manda. */
    .dsc-col{background:linear-gradient(180deg,color-mix(in srgb,var(--warning) 10%,transparent),color-mix(in srgb,var(--warning) 2%,transparent));
      text-align:center;vertical-align:top;color:var(--warning);font-weight:700;padding:.45rem .3rem;max-width:calc(var(--ancho-dsc) + .6rem)}
    .dsc-motivo{display:block;width:var(--ancho-dsc);font-size:.62rem;line-height:1.35;margin-top:2px;
      word-break:break-word;overflow-wrap:anywhere;white-space:normal}
  </style>

  {#snippet panelSinClases(soloAviso: boolean)}
    {#if isAndroidMobile}
      <!-- Banner COMPACTO para Android (2026-10): el de escritorio (con
           `min-width:220px`, `padding:.7rem .9rem` y el botón ancho) se comía un
           pedazo grande de la pantalla. Acá va el ícono + título (a lo sumo 2
           líneas) + alcance/motivo en un renglón truncado, y "Reactivar" como
           botón ícono. -->
      <div style="display:flex;align-items:center;gap:.5rem;margin:0 0 .6rem;padding:.45rem .6rem;background:color-mix(in srgb,var(--warning) 12%,transparent);border:1px solid color-mix(in srgb,var(--warning) 32%,transparent);border-radius:var(--radius)">
        <span style="display:flex;align-items:center;justify-content:center;color:var(--warning);flex-shrink:0">{@html ICONO.sinClases}</span>
        <div style="flex:1;min-width:0">
          <div style="color:var(--warning);font-weight:700;font-size:.74rem;line-height:1.25">
            {soloAviso ? t('asis.sinClases.avisoTitulo', { n: diasMarcadosPeriodo.length }) : t('asis.sinClases.vacioTitulo')}
          </div>
          <div style="color:var(--text-secondary);font-size:.66rem;line-height:1.25;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">
            {sinClasesNivelColegio ? t('asis.sinClases.alcanceTodo') : t('asis.sinClases.alcanceSoloSeccion')}{#if motivosPeriodoSinClases.length > 0} · {motivosPeriodoSinClases.join(' · ')}{/if}
          </div>
        </div>
        {#if !enInforme}
          <button class="secondary" onclick={() => desactivarSinClases()} title={t('asis.sinClases.reactivar')}
            style="padding:.3rem .5rem;font-size:.72rem;flex-shrink:0;display:flex;align-items:center;justify-content:center;color:var(--success)">{@html ICONO.reactivar}</button>
        {/if}
      </div>
    {:else}
      <div
        style={soloAviso
          ? "display:flex;align-items:center;gap:.75rem;flex-wrap:wrap;margin:0 0 .9rem;padding:.7rem .9rem;background:color-mix(in srgb,var(--warning) 12%,transparent);border:1px solid color-mix(in srgb,var(--warning) 32%,transparent);border-radius:var(--radius-lg)"
          : "padding:40px;text-align:center;background:color-mix(in srgb,var(--warning) 10%,transparent);border-radius:var(--radius-lg);border:1px dashed color-mix(in srgb,var(--warning) 55%,transparent);color:var(--warning)"}
      >
        <span style="display:flex;align-items:center;justify-content:center;color:var(--warning);line-height:1">{@html ICONO.sinClases}</span>
        <div style="flex:1;min-width:{soloAviso ? '220px' : '0'}">
          <div style="color:var(--warning);font-weight:700;font-size:{soloAviso ? '.85rem' : '1rem'}">
            {#if soloAviso}
              {t('asis.sinClases.avisoTitulo', { n: diasMarcadosPeriodo.length })}
            {:else}
              {t('asis.sinClases.vacioTitulo')}
            {/if}
            <span style="font-weight:400;color:var(--text-secondary);font-size:.8rem;margin-left:.4rem">
              ({sinClasesNivelColegio ? t('asis.sinClases.alcanceTodo') : t('asis.sinClases.alcanceSoloSeccion')})
            </span>
          </div>
          {#if motivosPeriodoSinClases.length > 0}
            <div style="color:var(--warning);font-size:{soloAviso ? '.78rem' : '.9rem'};margin-top:.2rem">
              {#each motivosPeriodoSinClases as motivo, i (motivo)}
                {i > 0 ? ' · ' : ''}{t('asis.sinClases.vacioMotivo', { motivo })}
              {/each}
            </div>
          {:else if !soloAviso}
            <div style="color:var(--text-secondary);font-size:.8rem;margin-top:.2rem">{t('asis.sinClases.vacioSinMotivo')}</div>
          {/if}
        </div>
        {#if !enInforme}
          <button class="secondary" onclick={() => desactivarSinClases()}
            style={soloAviso ? 'padding:.35rem .8rem;font-size:.78rem;display:flex;align-items:center;gap:.35rem;color:var(--success)' : 'margin-top:1.25rem;padding:.5rem 1rem;display:flex;align-items:center;gap:.35rem;color:var(--success)'}>
            {@html ICONO.reactivar} {t('asis.sinClases.reactivar')}
          </button>
        {/if}
      </div>
    {/if}
  {/snippet}

  <PageLayout>
    {#snippet filters()}
    {#if isAndroidMobile}
      <!--
        ANDROID filter bar. This page is the layout `AndroidFilterBar` was
        extracted from, so what is left here is content only: the mode row, the
        rail cells, the fixed Sexo cell and the action chips. Rows, gaps and chip
        geometry come from the component and the `.tb-*` block of
        `styles/utilities.css`, so Estudiantes and Notas cannot drift from it
        again. Rail order matches desktop: Ano -> Periodo -> [fecha / semana /
        mes] -> Colegio -> Grado -> Seccion.
      -->
      {#snippet asisModo()}
        <!-- Mode (Asistencia / Informe) + search, on the SAME row. -->
        <ModoToggle
          grande
          valor={modo}
          etiquetaGrupo={t('comun.modo')}
          onchange={(id) => onModoChange(id as "tomar" | "informe")}
          opciones={[
            { id: "tomar", etiqueta: t('subtab.tomarCorto'), titulo: t('subtab.tomarAsistencia') },
            { id: "informe", etiqueta: t('subtab.informe') },
          ]} />
      {/snippet}
      {#snippet asisBusqueda()}
        <SearchFab bind:value={searchTerm} placeholder={t('asis.filtro.buscar')} conMargen={false} />
      {/snippet}
      {#snippet asisCeldas()}
        {#if showAnoDropdown}
          <div title={t('asis.filtro.ano')} style="min-width:0">
            <FilterSelect
              value={selectedAno}
              onChange={(v) => handleFilterChange((n: number) => selectedAno = n, Number(v))}
              options={anos} />
          </div>
        {/if}
        <div title={t('asis.filtro.periodo')} style="min-width:0">
          <FilterSelect
            value={periodoEfectivo}
            onChange={(v) => periodo = v as AsistenciaPeriodo}
            options={[
              ...(!enInforme ? [{ id: 'diario', nombre: t('asis.periodo.diario') }] : []),
              { id: 'semanal', nombre: t('asis.periodo.semanal') },
              { id: 'mensual', nombre: t('asis.periodo.mensual') },
            ]} />
        </div>
        {#if periodoEfectivo === "diario"}
          <!-- Celda normal de la rejilla (no `grid-column:1/-1`): hereda el
               ancho de columna y queda justo después del selector de
               Período, como una pieza más del riel. -->
          <div class="rail-fecha" style="min-width:0">
            <DatePickerGlass bind:value={selectedFecha} diaHabilitado={esDiaHabilCalendario} />
          </div>
        {:else if periodoEfectivo === "semanal"}
          <div title={t('asis.periodo.mes')} style="min-width:0">
            <FilterSelect
              value={mesSeleccionado}
              onChange={(v) => elegirMesSemanal(Number(v))}
              options={mesesOptions.map(m => ({ id: m.value, nombre: m.label }))} />
          </div>
          <div title={t('asis.periodo.semanaDe')} style="min-width:0">
            <FilterSelect
              value={semanaActiva}
              onChange={(v) => { const s = semanasOpts.find(x => x.n === Number(v)); if (s) elegirSemana(s); }}
              options={semanasOpts.map(s => ({ id: s.n, nombre: `${t('asis.sinClases.semanaN', { n: s.n })} · ${s.rango}` }))} />
          </div>
        {:else}
          <div title={t('asis.periodo.mes')} style="min-width:0">
            <FilterSelect
              value={mesSeleccionado}
              onChange={(v) => { mesSeleccionado = Number(v); }}
              options={mesesOptions.map(m => ({ id: m.value, nombre: m.label }))} />
          </div>
        {/if}
        <div title={t('inf.filtro.colegio')} style="min-width:0">
          <FilterSelect
            value={selectedColegio}
            onChange={(v) => handleFilterChange((n: number) => selectedColegio = n, Number(v))}
            options={colegios} />
        </div>
        <div title={t('inf.filtro.grado')} style="min-width:0">
          <FilterSelect
            value={selectedGrado}
            onChange={(v) => handleFilterChange((n: number) => selectedGrado = n, Number(v))}
            options={grados} />
        </div>
        <div title={t('inf.filtro.seccion')} style="min-width:0">
          <FilterSelect
            value={selectedSeccion}
            onChange={(v) => handleFilterChange((n: number) => selectedSeccion = n, Number(v))}
            options={secciones} />
        </div>
        <!--
          Sexo is the LAST rail cell, right after Sección: it is a filter like
          the rest, so it belongs in the rail. It used to be the fixed `lead`
          cell of the action row, which put it on a row of its own below the
          filters and made it look like it wrapped away from Sección.
        -->
        <div title={t('asis.filtro.sexo')} style="min-width:0">
          <FilterSelect
            value={selectedSexo}
            onChange={(v) => handleFilterChange((s: string) => selectedSexo = s, String(v))}
            options={[
              { id: '', nombre: t('asis.filtro.todos') },
              { id: 'M', nombre: t('asis.filtros.masculino') },
              { id: 'F', nombre: t('asis.filtros.femenino') },
            ]} />
        </div>
      {/snippet}
      {#snippet asisAcciones()}
        <!--
          Sexo + the FOUR actions in one row of chips (32 px, short label, the
          accent only in the color). "Sin clases" anchors its own popover with
          `.tb-anchor`, the row cell that keeps `position:relative`.
        -->
        <button class="rail-btn verde" type="button"
          disabled={!hasUnsavedChanges || saving}
          onclick={handleManualSave} title={t('asis.btn.guardar')}>
          {saving ? t('asis.btn.guardandoCorto') : t('asis.btn.guardarCorto')}
        </button>
        <div class="tb-anchor" bind:this={popSinClasesEl}>
          <button class="rail-btn" class:ambar={sinClasesActivo} type="button"
            disabled={sinClasesGuardando || !selectedSeccion}
            onclick={handleSinClasesClick}
            title={periodoEfectivo === 'mensual' ? t('asis.sinClases.descSemana') : t('asis.sinClases.descPeriodo')}>
            {t('asis.sinClases.chip')}
          </button>
        </div>
        <button class="rail-btn" type="button"
          disabled={getActiveStudentCount() === 0}
          onclick={limpiarAsistencia} title={t('asis.limpiar.diario')}>
          {t('asis.btn.limpiar')}
        </button>
        <button class="rail-btn violeta" type="button" bind:this={popSelBtnEl}
          disabled={getActiveStudentCount() === 0}
          onclick={() => { if (popSelBtnEl) togglePopSel(popSelBtnEl, 'rellenar'); }}
          title={t('asis.masivo.todos')}>
          {t('asis.masivo.marcarTodos')}
        </button>
      {/snippet}
      {#snippet asisAccionesInforme()}
        <!--
          Informe: the actions are READ-ONLY (print / export). They used to be
          rail cells carrying their own inline gradient; the rail is filters
          only now, so they become `.rail-btn azul` chips like every other
          action.
        -->
        <button class="rail-btn azul" type="button" onclick={handlePrintWithIframe}
          disabled={filteredEstudiantesMulti.length === 0 || loading} title={t('rep.btn.vistaPrevia')}>
          {t('rep.btn.vistaPrevia')}
        </button>
        <button class="rail-btn azul" type="button" onclick={exportarPdfAsistencia}
          disabled={exportandoMasivo || !selectedAno}
          title={exportandoMasivo ? progresoMasivo : t('inf.btn.exportarTitle')}>
          <span class="rb-ico" aria-hidden="true">
            {#if exportandoMasivo}
              <span class="btn-spinner"></span>
            {:else}
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/></svg>
            {/if}
          </span>
          PDF
        </button>
      {/snippet}
      <AndroidFilterBar
        mode={asisModo}
        search={asisBusqueda}
        cells={asisCeldas}
        actions={enInforme ? asisAccionesInforme : asisAcciones} />
    {:else}
      <FilterContainer isMobile style="padding:0.4rem">
        <div style="display:flex;flex-wrap:wrap;gap:var(--filters-gap,0.4rem);width:100%;align-items:flex-end">
          <!-- El modo va PRIMERO porque es lo que define todo lo demás (en
               informe no hay borradores ni marcado). -->
          {#if !isAndroidMobile}
            <FilterGroup label={t('comun.modo')} {isMobile}>
              <ModoToggle
                valor={modo}
                etiquetaGrupo={t('comun.modo')}
                onchange={(id) => onModoChange(id as "tomar" | "informe")}
                opciones={[
                  { id: "tomar", etiqueta: t('subtab.tomarCorto'), titulo: t('subtab.tomarAsistencia') },
                  { id: "informe", etiqueta: t('subtab.informe') },
                ]} />
            </FilterGroup>
          {/if}
          {#if !isAndroidMobile && showAnoDropdown}
            <FilterGroup label={t('asis.filtro.ano')} {isMobile}>
              <SelectChip
                value={selectedAno}
                onchange={(v) => handleFilterChange((n: number) => selectedAno = n, Number(v))}
                options={anos.map(a => ({ value: a.id, label: a.nombre }))} />
            </FilterGroup>
          {/if}
          {#if !isAndroidMobile}
            <FilterGroup label={t('asis.filtro.periodo')} {isMobile}>
              <SelectChip
                value={periodoEfectivo}
                onchange={(v) => { periodo = String(v) as typeof periodo; }}
                options={[
                  ...(!esEscritorio ? [{ value: 'diario', label: t('asis.periodo.diario') }] : []),
                  { value: 'semanal', label: t('asis.periodo.semanal') },
                  { value: 'mensual', label: t('asis.periodo.mensual') },
                ]} />
            </FilterGroup>
          {/if}
          {#if periodoEfectivo === "diario"}
            {#if !isAndroidMobile}
              <FilterGroup label={t('asis.filtro.fecha')} {isMobile}>
                <DatePickerGlass bind:value={selectedFecha} diaHabilitado={esDiaHabilCalendario} />
              </FilterGroup>
            {/if}
          {:else if periodoEfectivo === "semanal"}
            {#if !isAndroidMobile}
              <!-- Un solo control: el popover de la semana ya lleva su propio
                   navegador de mes (`pop-nav` ‹/›), así que un chip de "Mes"
                   aparte era redundante y era el costo de ancho que empujaba
                   los botones a la fila siguiente. -->
              <FilterGroup label={t('asis.periodo.semanaDe')} {isMobile}>
                <div class="pop-wrap" bind:this={popRootEl} style="min-width:0">
                  <button type="button" class="filter-select pop-trigger" onclick={() => popSemanaAbierta = !popSemanaAbierta} style="min-width:0">
                    <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{t('asis.sinClases.semanaN', { n: semanaActiva })} · {semanasOpts.find(s => s.n === semanaActiva)?.rango ?? ''}</span>
                    <span class="pop-caret" aria-hidden="true">{@html ICONO.chevronDown}</span>
                  </button>

                  {#if popSemanaAbierta}
                    <div class="pop-panel" tabindex="-1">
                      <div class="pop-mes">
                        <button class="pop-nav" onclick={() => cambiarMesSem(-1)} disabled={!hayMesAnterior} title={t('inf.sem.mesAnterior')} aria-label={t('inf.sem.mesAnterior')}>
                          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m16 4-8 8 8 8" /></svg>
                        </button>
                        <span class="pop-mes-txt">{nombreMesSel} {anoSeleccionado}</span>
                        <button class="pop-nav" onclick={() => cambiarMesSem(1)} disabled={!hayMesSiguiente} title={t('inf.sem.mesSiguiente')} aria-label={t('inf.sem.mesSiguiente')}>
                          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m8 4 8 8-8 8" /></svg>
                        </button>
                      </div>

                      <div class="pop-sems">
                        {#each semanasOpts as s (s.n)}
                          <button
                            type="button"
                            class="pop-sem"
                            class:sel={semanaActiva === s.n}
                            onclick={() => elegirSemana(s)}
                          >
                            <span class="pop-sem-n">{t('asis.sinClases.semanaN', { n: s.n })}</span>
                            <span class="pop-sem-rango">{s.rango}</span>
                          </button>
                        {/each}
                      </div>
                    </div>
                  {/if}
                </div>
              </FilterGroup>
            {/if}
          {:else}
            {#if !isAndroidMobile}
              <FilterGroup label={t('asis.periodo.mes')} {isMobile}>
                <SelectChip
                  value={mesSeleccionado}
                  onchange={(v) => { mesSeleccionado = Number(v); }}
                  options={mesesOptions.map(m => ({ value: m.value, label: m.label }))} />
              </FilterGroup>
            {/if}
          {/if}
            <FilterGroup label={t('inf.filtro.colegio')} {isMobile}>
              <SelectChip
                value={selectedColegio}
                onchange={(v) => handleFilterChange((n: number) => selectedColegio = n, Number(v))}
                options={colegios.map(c => ({ value: c.id, label: c.nombre }))} />
            </FilterGroup>
            <FilterGroup label={t('inf.filtro.grado')} {isMobile}>
              <SelectChip
                value={selectedGrado}
                onchange={(v) => handleFilterChange((n: number) => selectedGrado = n, Number(v))}
                options={grados.map(g => ({ value: g.id, label: g.nombre }))} />
            </FilterGroup>
            <!--
              Sección + Sexo are ONE unit: the wrapper does not wrap, so the
              pair moves to the next row together instead of Sexo falling to a
              line of its own while Sección stays above. Same order as
              EstudiantesPage, which is the reference for this bar.
            -->
            <div style="display:flex;gap:var(--filters-gap,0.4rem);align-items:flex-end;flex-wrap:nowrap;min-width:0">
              <FilterGroup label={t('inf.filtro.seccion')} {isMobile}>
                <SelectChip
                  value={selectedSeccion}
                  onchange={(v) => handleFilterChange((n: number) => selectedSeccion = n, Number(v))}
                  options={secciones.map(s => ({ value: s.id, label: s.nombre }))} />
              </FilterGroup>
              <FilterGroup label={t('asis.filtro.sexo')} {isMobile}>
                <SelectChip
                  value={selectedSexo}
                  onchange={(v) => handleFilterChange((s: string) => selectedSexo = s, String(v))}
                  options={[
                    { value: '', label: t('asis.filtro.todos') },
                    { value: 'M', label: t('asis.filtros.masculino') },
                    { value: 'F', label: t('asis.filtros.femenino') },
                  ]} />
              </FilterGroup>
            </div>
          {#if enInforme}
            <!-- Informe: las acciones son de LECTURA (imprimir / exportar). En
                 Tomar asistencia la misma tira lleva Sin Clases, Limpiar,
                 Rellenar y Guardar; un solo componente para no mantener dos
                 barras de acciones iguales. -->
            <!-- Keep actions grouped as in the other desktop filter bars. -->
            <div style="display:flex;gap:var(--actions-gap,0.3rem);align-items:stretch;flex:0 0 auto;min-width:0;flex-wrap:nowrap;padding-right:var(--actions-gap,0.3rem)">
              {#if !isAndroidMobile}
              <button onclick={handlePrintWithIframe} disabled={filteredEstudiantesMulti.length === 0 || loading}
                title={t('rep.btn.vistaPrevia')}
                class="btn-mac btn-primary"
                style="height:{isMobile ? '36px' : 'var(--btn-h, 42px)'};padding:0 {isMobile ? '0.45rem' : 'var(--btn-pad, 0.95rem)'};flex-shrink:0;white-space:nowrap;opacity:{filteredEstudiantesMulti.length === 0 || loading ? 0.65 : 1};cursor:{filteredEstudiantesMulti.length === 0 || loading ? 'default' : 'pointer'}">
                <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>
                {t('rep.btn.vistaPrevia')}
              </button>
              {/if}
              {#if !isAndroidMobile}
              <button onclick={exportarPdfAsistencia} disabled={exportandoMasivo || !selectedAno}
                title={exportandoMasivo ? progresoMasivo : t('inf.btn.exportarTitle')}
                class="btn-mac"
                style="height:{isMobile ? '36px' : 'var(--btn-h, 42px)'};padding:0 {isMobile ? '0.45rem' : 'var(--btn-pad, 0.95rem)'};flex-shrink:0;white-space:nowrap;opacity:{exportandoMasivo || !selectedAno ? 0.65 : 1};cursor:{exportandoMasivo || !selectedAno ? 'default' : 'pointer'}">
                <span style="display:flex;align-items:center;justify-content:center;width:22px;height:22px;border-radius:var(--radius-sm);background:color-mix(in srgb,var(--primary-color) 24%,transparent);color:var(--primary-color);flex-shrink:0">
                  {#if exportandoMasivo}
                    <span class="btn-spinner"></span>
                  {:else}
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/><polyline points="10 9 9 9 8 9"/></svg>
                  {/if}
                </span>
                {#if isMobile}
                  <span>PDF</span>
                {:else}
                  <span>{t('inf.btn.exportarTodo')}</span>
                {/if}
              </button>
               {/if}
            </div>
          {:else}
          <!-- Tomar asistencia (desktop): Sin clases / Limpiar / Rellenar /
               Guardar. The Android variant lives above, in `asisAcciones`. -->
          <div style="display:flex;gap:var(--actions-gap,0.3rem);align-items:stretch;flex:0 0 auto;min-width:0;flex-wrap:nowrap">

          <!-- El boton de "Sin clases" va en un pop-wrap (es el ancla del
               popover) y ese pop-wrap mide 100% por defecto: por eso lleva
               width:auto, o se quedaba solo en la fila y empujaba los demas
               botones al borde. Con lex:0 0 auto el chip no se encoge: baja
               entero a la linea siguiente cuando la fila se queda sin ancho.

               En MENSUAL y SEMANAL no se muestra: en mensual la celda de la
               semana del encabezado abre este mismo panel con la semana
               elegida, y en semanal cada cabecera de fecha ya marca o desmarca
               su día. El chip queda solo para DIARIO, donde no hay encabezado
               de tabla que tocar. -->
          {#if periodoEfectivo === 'diario'}
          <div class="pop-wrap" bind:this={popSinClasesEl} style="flex:0 0 auto;width:auto">
            <BotonMod opts={{
              onclick: handleSinClasesClick,
              disabled: sinClasesGuardando || !selectedSeccion,
              icono: sinClasesActivo ? '' : '',
              etiqueta: t('asis.sinClases.chip'),
              tono: sinClasesActivo ? 'ambar' : 'pizarra',
              title: t('asis.sinClases.descPeriodo'),
            }} />
          </div>
          {/if}
          {#if !isAndroidMobile}
            <BotonMod bind:ref={popLimpiarBtnEl} opts={{
              onclick: () => { if (popLimpiarBtnEl) togglePopSel(popLimpiarBtnEl, 'limpiar'); },
              disabled: getActiveStudentCount() === 0 || !hayLimpables,
              icono: popSel?.modo === 'limpiar' ? '' : '', etiqueta: t('asis.btn.limpiar'), tono: 'pizarra',
              title: t('asis.limpiar.diarioDesc'),
              compacto: false,
            }} />
            <BotonMod bind:ref={popSelBtnEl} opts={{
              onclick: () => { if (popSelBtnEl) togglePopSel(popSelBtnEl, 'rellenar'); },
              disabled: getActiveStudentCount() === 0 || !hayPendientes,
              icono: popSel ? '' : '',
              etiqueta: t('asis.btn.rellenar'),
              tono: 'violeta',
              title: t('asis.masivo.todosDesc'),
            }} />
            <BotonMod opts={optsGuardar} />
          {/if}
          </div>
          {/if}
        </div>
      </FilterContainer>
    {/if}

    <!--
      "Sin clases" popover: both branches share it (the chip lives in the Android
      action row and in the desktop bar). It mounts on <body> through
      `portalToBody`, so it hangs off the bar instead of being duplicated inside
      each branch.
    -->
    {#if popSinClasesAbierta}
      <div use:portalToBody class="modal-overlay" onclick={(e) => { if (e.target === e.currentTarget) cerrarPopSinClases(); }}
        style="z-index:2000;{isAndroidMobile ? '' : 'background:transparent;backdrop-filter:none;-webkit-backdrop-filter:none;align-items:center;justify-content:center;padding-top:14vh;'}">
        <div bind:this={popModalSinClasesEl} class="pop-panel scrollbar-compact-y" tabindex="-1"
          style="position:relative;top:auto;left:auto;right:auto;bottom:auto;width:{modalCardWidth};max-width:{modalCardWidth};max-height:85dvh;overflow-y:auto;{isAndroidMobile ? '' : 'box-shadow:var(--shadow-lg);'}">
          <button type="button" class="modal-x" onclick={cerrarPopSinClases} aria-label={t('comun.cerrar')} title={t('comun.cerrar')} style="position:absolute;top:.5rem;right:.5rem;z-index:1"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg></button>
          <div class="pop-mes"><span class="pop-mes-txt">{colFechaObjetivo ? t('asis.sinClases.marcarFecha', { fecha: fmtDM(colFechaObjetivo) }) : periodoEfectivo === 'mensual' ? t('asis.sinClases.tituloSemana') : t('asis.sinClases.motivo')}</span></div>
          {#if colFechaObjetivo}
            <div style="font-size:.65rem;color:var(--text-secondary);margin:-.3rem 0 .5rem">{t('asis.ausencia.soloEstaFecha')}</div>
          {:else if periodoEfectivo === 'mensual'}
            <div style="font-size:.65rem;color:var(--text-secondary);margin:-.3rem 0 .4rem">{t('asis.ausencia.hintSemana')}</div>
            <div style="display:flex;flex-direction:column;gap:3px;margin-bottom:.55rem">
              {#each semanasMes as s (s.numero)}
                {@const todas = semanaSinClasesTotal(s)}
                <button type="button" class="pop-sem" class:sel={semanaSeleccionada === s.numero}
                  style="justify-content:space-between;border-radius:var(--radius-sm);padding:.5rem .6rem"
                  onclick={() => semanaSeleccionada = s.numero}
                  onmouseenter={() => semanaHover = s.numero}
                  onmouseleave={() => semanaHover = null}
                  onfocus={() => semanaHover = s.numero}
                  onblur={() => semanaHover = null}>
                  <span class="pop-sem-n">{t('asis.sinClases.semanaN', { n: s.numero })}</span>
                  <span class="pop-sem-rango">{rangoSemana(s)}{todas ? ' · ' + t('asis.sinClases.chip') : ''}</span>
                </button>
              {/each}
            </div>
          {/if}
          <input class="obs-inline" placeholder={t('asis.sinClases.phMotivo')}
            bind:value={sinClasesDescripcion}
            onkeydown={(e) => { if (e.key === 'Enter' && sinClasesDescripcion.trim()) activarSinClases(false); }} />
          <div style="display:flex;flex-direction:column;gap:3px;margin-top:.55rem">
            {#if periodoEfectivo === 'mensual' && semanaSeleccionada && semanaTieneSinClases(semanasMes.find(w => w.numero === semanaSeleccionada)!)}
              <button type="button" class="pop-sem" style="justify-content:center;border-radius:var(--radius-sm);border-left:2px solid var(--success)" disabled={sinClasesGuardando}
                onclick={() => { const s = semanasMes.find(w => w.numero === semanaSeleccionada); if (s) { cerrarPopSinClases(); desactivarSinClases(s.fechas); } }}>
                {@html ICONO.reactivar} {t('asis.sinClases.reactivarSemana', { n: semanaSeleccionada })}
              </button>
              {#if semanaSinClasesTotal(semanasMes.find(w => w.numero === semanaSeleccionada)!)}
              <button type="button" class="pop-sem" style="justify-content:center;border-radius:var(--radius-sm);border-left:2px solid var(--success)" disabled={sinClasesGuardando}
                onclick={desactivarSinClasesTodosColegios}>
                {@html ICONO.reactivar} {t('asis.sinClases.reactivarTodos')}
              </button>
              {/if}
            {:else if periodoEfectivo !== 'mensual' && sinClasesActivo}
              <button type="button" class="pop-sem" style="justify-content:center;border-radius:var(--radius-sm);border-left:2px solid var(--success)" disabled={sinClasesGuardando}
                onclick={desactivarSinClasesTodosColegios}>
                {@html ICONO.reactivar} {t('asis.sinClases.reactivarTodos')}
              </button>
            {/if}
            <!-- Los tres alcances llevan color propio y escalan con el
                 tamaño de lo que tocan: la sección es la más suave y la que
                 abarca todos los colegios la más llamativa, que es justo el
                 aviso de "esto toca todo". -->
            <button type="button" class="btn-mac" style="justify-content:center;color:var(--primary-color);border-color:color-mix(in srgb,var(--primary-color) 40%,transparent)" disabled={!sinClasesDescripcion.trim() || sinClasesGuardando || faltaElegirSemana}
              onclick={() => activarSinClases(false)}
              title={t('asis.sinClases.tituloSeccion', { seccion: secciones.find(s => s.id === selectedSeccion)?.nombre || t('asis.limpiar.alcanceSeccion'), grado: grados.find(g => g.id === selectedGrado)?.nombre || t('asis.limpiar.alcanceGrado') })}>
              {t('asis.sinClases.marcarSeccion')}
            </button>
            <button type="button" class="btn-mac" style="justify-content:center;color:var(--success);border-color:color-mix(in srgb,var(--success) 40%,transparent)" disabled={!sinClasesDescripcion.trim() || sinClasesGuardando || faltaElegirSemana}
              onclick={() => activarSinClases(true)}
              title={t('asis.sinClases.tituloColegio', { colegio: colegios.find(c => c.id === selectedColegio)?.nombre || t('asis.limpiar.alcanceColegio') })}>
              {t('asis.sinClases.marcarColegio')}
            </button>
            <button type="button" class="btn-mac" style="justify-content:center;color:var(--warning);border-color:color-mix(in srgb,var(--warning) 40%,transparent)" disabled={!sinClasesDescripcion.trim() || sinClasesGuardando || faltaElegirSemana}
              onclick={activarSinClasesTodosColegios}
              title={t('asis.sinClases.tituloTodos', { n: colegios.length })}>
              {t('asis.sinClases.marcarTodos')}
            </button>
          </div>
        </div>
      </div>
    {/if}
    {/snippet}

    {#if isAndroidMobile}
    <!--
      Encabezado SOLO en Android, y SOLO con los contadores.

      En escritorio no se muestra nada: el titulo ("Asistencia") repetia el
      nombre de la pestana, el contexto (colegio / grado-seccion / periodo) ya
      esta en la barra de filtros, y los contadores estan en las tarjetas de
      resumen de abajo. En Android, en cambio, no hay tarjetas: los chips son
      el unico resumen, asi que siguen siendo utiles (en una sola fila, con la
      forma corta F/M / E / P / A / J).
    -->
    <header class="asis-header sin-titulo">
      <div class="asis-header-badges movil">
        {#each chipsResumen as c (c.id)}
          <span
            class="asis-badge {c.estilo}"
            class:tocable={!!c.stats}
            onclick={c.stats ? () => handleCardClick(c.titulo, c.stats!) : undefined}
          >
            {#if c.sexo}
              <!-- F y M en un chip: cada letra con su color de sexo. -->
              <b style="color:{colorSexo('F')}">F</b>&nbsp;{c.sexo.f}
              <span class="asis-badge-sep">·</span>
              <b style="color:{colorSexo('M')}">M</b>&nbsp;{c.sexo.m}
            {:else}
              {c.corta}&nbsp;{c.valor}
            {/if}
          </span>
        {/each}
      </div>
    </header>
    {/if}

    {#if periodoEfectivo === "diario"}

      {#if !isAndroidMobile && filteredEstudiantes.length > 0}
        <div class="asist-summary-grid-mob" style="display:grid;grid-template-columns:repeat(5,minmax(0,1fr));gap:0.4rem;margin:0.5rem 0;padding:0;width:100%;max-width:100%">
          <div class="summary-card" onclick={() => handleCardClick(t('asis.stats.total'), { total: totalEstudiantes, m: totalM, f: totalF })}>
            <div class="card-accent" style="background:var(--info)"></div>
            <span class="card-icon" style="color:var(--info)">{@html ICONO.estudiantes}</span>
            <span class="card-value">{totalEstudiantes}</span>
            <span class="card-label">{t('asis.stats.total')}</span>
            <div class="card-gender"><span class="gender-m">M:{totalM}</span><span class="gender-f">F:{totalF}</span></div>
          </div>
          <div class="summary-card" onclick={() => handleCardClick(t('asis.stats.presentes'), statsP)}>
            <div class="card-accent" style="background:var(--success)"></div>
            <span class="card-icon" style="color:var(--success)">{@html ICONO.presente}</span>
            <span class="card-value">{statsP.total}</span>
            <span class="card-label">{t('asis.stats.presentes')}</span>
            <div class="card-gender"><span class="gender-m">M:{statsP.m}</span><span class="gender-f">F:{statsP.f}</span></div>
          </div>
          <div class="summary-card" onclick={() => handleCardClick(t('asis.stats.ausentes'), statsA)}>
            <div class="card-accent" style="background:var(--danger)"></div>
            <span class="card-icon" style="color:var(--danger)">{@html ICONO.ausente}</span>
            <span class="card-value">{statsA.total}</span>
            <span class="card-label">{t('asis.stats.ausentes')}</span>
            <div class="card-gender"><span class="gender-m">M:{statsA.m}</span><span class="gender-f">F:{statsA.f}</span></div>
          </div>
          <div class="summary-card" onclick={() => handleCardClick(t('asis.stats.justificados'), statsJ)}>
            <div class="card-accent" style="background:var(--warning)"></div>
            <span class="card-icon" style="color:var(--warning)">{@html ICONO.justificado}</span>
            <span class="card-value">{statsJ.total}</span>
            <span class="card-label">{t('asis.stats.justificados')}</span>
            <div class="card-gender"><span class="gender-m">M:{statsJ.m}</span><span class="gender-f">F:{statsJ.f}</span></div>
          </div>
          <div class="summary-card" onclick={() => handleCardClick(t('asis.stats.asistencia'), { total: asistenciaPct, m: 0, f: 0 })}>
            <div class="card-accent" style="background:var(--primary-color)"></div>
            <span class="card-icon" style="color:var(--primary-color)">{@html ICONO.grafico}</span>
            <span class="pct-value" style="color:{asistenciaPct >= 90 ? 'var(--success)' : asistenciaPct >= 70 ? 'var(--warning)' : 'var(--danger)'}">{asistenciaPct}%</span>
            <span class="card-label">{t('asis.stats.asistencia')}</span>
            <div class="progress-bar-bg"><div class="progress-bar-fill" style="width:{asistenciaPct}%;background:{asistenciaPct >= 90 ? 'var(--success)' : asistenciaPct >= 70 ? 'var(--warning)' : 'var(--danger)'}"></div></div>
          </div>
        </div>
      {/if}

      <ScrollableTable>
        {#if loading}
          <div class="loading-state">{t('asis.cargando')}</div>
        {:else if !isFechaHabilitada && fueraDePeriodo && periodoEfectivo === 'diario'}
          <!--
            Outside the school-year period the app stops asking for attendance:
            same treatment as a weekend/holiday. The teacher can still record a
            day on purpose (a missed class) with the button on the right.
          -->
          <div class="dsc-banner periodo">
            <div class="dsc-icon">{@html ICONO.calendario}</div>
            <div style="flex:1;min-width:0;text-align:left">
              <h3 style="margin:0 0 .25rem;color:var(--primary-color);font-size:1.05rem">{t('asis.fueraPeriodo.titulo')}</h3>
              <p style="margin:0;color:var(--text-secondary);font-size:.85rem">{t('dash.pending.fueraPeriodo')}</p>
              <p style="margin:.25rem 0 0;color:var(--text-muted);font-size:.75rem;text-transform:capitalize">{fmtFecha(selectedFecha, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}</p>
            </div>
            <button class="btn-mac btn-ghost" type="button" onclick={registrarFueraDePeriodo}>{t('asis.fueraPeriodo.forzar')}</button>
          </div>
        {:else if !isFechaHabilitada && periodoEfectivo === 'diario' && esDiaSinClases(selectedFecha)}
          {@const cov = coberturaSinClases(selectedFecha)}
          <div class="dsc-banner">
            <div class="dsc-icon">{@html ICONO.sinClases}</div>
            <div style="flex:1;min-width:0;text-align:left">
              <h3 style="margin:0 0 .25rem;color:var(--warning);font-size:1.05rem">{t('asis.noClasesHoy')}</h3>
              <p style="margin:0;color:var(--text-primary);font-size:.88rem;font-weight:600">{cov?.descripcion || t('asis.sinClases.marcado')}</p>
              <p style="margin:.25rem 0 0;color:var(--text-secondary);font-size:.75rem;text-transform:capitalize">{fmtFecha(selectedFecha, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}</p>
            </div>
            <span class="dsc-badge">{cov?.grado_id === null ? t('asis.sinClases.badgeTodo') : t('asis.sinClases.badgeSeccion')}</span>
          </div>
        {:else if !isFechaHabilitada}
          <div style="padding:40px;text-align:center;background:color-mix(in srgb,var(--danger) 12%,transparent);border-radius:var(--radius);border:1px dashed var(--danger);color:var(--danger)">
            <h3>{t('asis.diaNoLaborable')}</h3>
            <p>{t('asis.diaNoLaborableDesc')} <strong>{fmtFecha(selectedFecha, { weekday: 'long' })}</strong>.</p>
          </div>
        {:else if filteredEstudiantes.length === 0}
          <div style="text-align:center;padding:5rem 2rem;border:1px dashed var(--border);border-radius:var(--radius-lg);margin:0 1rem">
            <div style="display:flex;align-items:center;justify-content:center;margin-bottom:1rem;color:var(--text-muted)">{@html (searchTerm ? ICONO.buscar : ICONO.estudiantes)}</div>
            <h4 style="color:var(--text-secondary);margin-bottom:0.5rem">{searchTerm ? t('asis.vacio.titulo') : t('asis.vacio.tituloAlt')}</h4>
            <p style="color:var(--text-secondary);max-width:400px;margin:0 auto">{searchTerm ? t('asis.vacio.busqueda', { q: searchTerm }) : t('asis.vacio.desc')}</p>
            {#if searchTerm}<button class="secondary" onclick={() => searchTerm = ""} style="margin-top:1.5rem;padding:0.5rem 1rem">{t('asis.limpiarBusqueda')}</button>{/if}
          </div>
        {:else if isAndroidMobile}
          <div style="display:flex;flex-direction:column;gap:0.5rem;padding:0.4rem 0">
            {#each filteredEstudiantes as est, index (est.id)}
              <div style="background:var(--bg-tertiary);border:1px solid var(--border);border-radius:var(--radius);padding:0.5rem 0.6rem">
                <div style="display:flex;align-items:center;gap:0.4rem;margin-bottom:0.4rem">
                  <span style="font-size:0.7rem;color:var(--text-muted);font-weight:bold;min-width:20px">{index + 1}</span>
                  <span style="flex:1;font-weight:bold;font-size:0.85rem;cursor:pointer;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:{colorSexo(est.sexo)}" onclick={() => selectedStudentDetail = est}>{est.nombre}</span>
                </div>
                <div style="display:flex;gap:0.4rem;margin-bottom:0.3rem">
                  <!-- Sin <input type=radio>: el label reenvía un clic sintético al
                       input oculto que burbujeaba y disparaba el toggle dos veces -->
                  <label style="flex:1;height:36px;font-size:0.78rem;display:flex;align-items:center;justify-content:center;border-radius:var(--radius-sm);cursor:pointer;font-weight:700;background:{est.estado === 'P' ? 'color-mix(in srgb,var(--success) 18%,transparent)' : 'var(--bg-tertiary)'};border:{est.estado === 'P' ? '1px solid var(--success)' : '1px solid var(--border)'};color:{est.estado === 'P' ? 'var(--success)' : 'var(--text-secondary)'}" onclick={() => handleEstadoChange(est.id, 'P')}>
                    <span>{t('asis.estado.presente')}</span>
                  </label>
                  <label style="flex:1;height:36px;font-size:0.78rem;display:flex;align-items:center;justify-content:center;border-radius:var(--radius-sm);cursor:pointer;font-weight:700;background:{est.estado === 'A' ? 'color-mix(in srgb,var(--danger) 18%,transparent)' : 'var(--bg-tertiary)'};border:{est.estado === 'A' ? '1px solid var(--danger)' : '1px solid var(--border)'};color:{est.estado === 'A' ? 'var(--danger)' : 'var(--text-secondary)'}" onclick={() => handleEstadoChange(est.id, 'A')}>
                    <span>{t('asis.estado.ausente')}</span>
                  </label>
                  <label style="flex:1;height:36px;font-size:0.78rem;display:flex;align-items:center;justify-content:center;border-radius:var(--radius-sm);cursor:pointer;font-weight:700;background:{est.estado === 'J' ? 'color-mix(in srgb,var(--warning) 18%,transparent)' : 'var(--bg-tertiary)'};border:{est.estado === 'J' ? '1px solid var(--warning)' : '1px solid var(--border)'};color:{est.estado === 'J' ? 'var(--warning)' : 'var(--text-secondary)'}" onclick={() => handleEstadoChange(est.id, 'J')}>
                    <span>{t('asis.estado.justificado')}</span>
                  </label>
                </div>
                <input type="text" placeholder={t('asis.obs.phLargo')} value={est.observacion || ''} oninput={(e) => handleObservacionChange(est.id, (e.target as HTMLInputElement).value)}
                  style="width:100%;padding:0.35rem 0.6rem;border-radius:var(--radius-sm);border:1px solid var(--border);background:var(--input-bg);color:var(--text-primary);font-size:0.78rem;outline:none;box-sizing:border-box" />
              </div>
            {/each}
          </div>
        {:else}
          <table class="custom-table" style="width:100%;margin:0;overflow:visible;table-layout:fixed">
            <thead><tr>
              <th style="width:30px;position:sticky;top:0;background:var(--bg-secondary);z-index:10">#</th>
              <th style="text-align:left;position:sticky;top:0;background:var(--bg-secondary);z-index:10">{t('asis.col.estudiante')}</th>
              <th style="width:310px;text-align:center;position:sticky;top:0;background:var(--bg-secondary);z-index:10">{t('asis.col.asistencia')}</th>
              <th style="width:140px;text-align:left;position:sticky;top:0;background:var(--bg-secondary);z-index:10">{t('asis.col.observacion')}</th>
              <th style="width:60px;text-align:center;position:sticky;top:0;background:var(--bg-secondary);z-index:10">{t('asis.col.porcentajeMes')}</th>
            </tr></thead>
            <tbody>
              {#each filteredEstudiantes as est, index (est.id)}
                {@const pct = monthlyPcts[est.id] ?? -1}
                <tr>
                  <td><span class="student-number-badge">{index + 1}</span></td>
                  <td style="text-align:left">
                    <div style="font-weight:bold;cursor:pointer;display:flex;align-items:center;gap:8px;color:{colorSexo(est.sexo)}" onclick={() => selectedStudentDetail = est}>
                      <span style="white-space:nowrap">{est.nombre}</span>
                    </div>
                  </td>
                  <td style="text-align:center">
                    <div style="display:flex;gap:6px;justify-content:center">
                      <label class="asistencia-btn" class:p={est.estado === 'P'} onclick={() => handleEstadoChange(est.id, 'P')}>{t('asis.estado.presente')}</label>
                      <label class="asistencia-btn" class:a={est.estado === 'A'} onclick={() => handleEstadoChange(est.id, 'A')}>{t('asis.estado.ausente')}</label>
                      <label class="asistencia-btn" class:j={est.estado === 'J'} onclick={() => handleEstadoChange(est.id, 'J')}>{t('asis.estado.justificado')}</label>
                    </div>
                  </td>
                  <td style="text-align:left;padding:0.1rem">
                    <input type="text" placeholder={t('asis.obs.phCorto')} class="obs-inline"
                      value={est.observacion || ''} oninput={(e) => handleObservacionChange(est.id, (e.target as HTMLInputElement).value)} />
                  </td>
                  <td style="text-align:center;padding:0.1rem">
                    {#if pct >= 0}
                      <span class="pct-indicator" style="color:{pct >= 90 ? 'var(--success)' : pct >= 70 ? 'var(--warning)' : 'var(--danger)'}">{pct}%</span>
                    {:else}
                      <span class="pct-indicator" style="color:var(--text-muted)">—</span>
                    {/if}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </ScrollableTable>
    {:else}
      {#if isAndroidMobile && filteredEstudiantesMulti.length > 0}
        <div style="margin-top:0;margin-left:-0.4rem;margin-right:-0.4rem;padding:0.5rem 0.4rem 0.2rem;width:calc(100%+0.8rem);border-top:1px solid var(--border);display:flex;gap:0.5rem;align-items:stretch">
          <div style="display:flex;align-items:center;justify-content:center;gap:0.8rem;background:var(--bg-tertiary);border-radius:var(--radius-sm);padding:0 0.6rem;flex:0 0 auto">
            <div style="display:flex;align-items:center;gap:2px"><span style="color:{colorSexo('F')};font-weight:bold;font-size:0.8rem">F:</span><span style="color:var(--text-primary);font-weight:bold;font-size:0.9rem">{filteredEstudiantesMulti.filter(e => e.sexo === 'F').length}</span></div>
            <div style="display:flex;align-items:center;gap:2px"><span style="color:{colorSexo('M')};font-weight:bold;font-size:0.8rem">M:</span><span style="color:var(--text-primary);font-weight:bold;font-size:0.9rem">{filteredEstudiantesMulti.filter(e => e.sexo === 'M').length}</span></div>
          </div>
          <div style="display:flex;align-items:center;justify-content:space-around;gap:0.3rem;background:var(--bg-tertiary);border-radius:var(--radius-sm);padding:0 0.3rem;flex:1;user-select:none">
            <div onclick={() => handleCardClick(t('asis.stats.total'), { total: filteredEstudiantesMulti.length, m: filteredEstudiantesMulti.filter(e => e.sexo === 'M').length, f: filteredEstudiantesMulti.filter(e => e.sexo === 'F').length })} style="display:flex;align-items:center;gap:2px;cursor:pointer">
              <span style="color:var(--info);font-weight:bold;font-size:0.8rem">E:</span><span style="color:var(--text-primary);font-weight:bold;font-size:0.9rem">{filteredEstudiantesMulti.length}</span>
            </div>
            {#each ['P', 'A', 'J'] as estado}
              {@const st = getMultiStats(estado)}
              <div onclick={() => handleCardClick(estado === 'P' ? t('asis.stats.presentes') : estado === 'A' ? t('asis.stats.ausentes') : t('asis.stats.justificados'), st)}
                style="display:flex;align-items:center;gap:2px;cursor:pointer;position:relative">
                <span style="color:{estado === 'P' ? 'var(--success)' : estado === 'A' ? 'var(--danger)' : 'var(--warning)'};font-weight:bold;font-size:0.8rem">{estado}:</span>
                <span style="color:var(--text-primary);font-weight:bold;font-size:0.9rem">{st.total}</span>
              </div>
            {/each}
          </div>
        </div>
      {/if}

      {#if !isAndroidMobile && filteredEstudiantesMulti.length > 0 && !periodoVacioVisible}
        {@const totalMM = filteredEstudiantesMulti.filter(e => e.sexo === 'M').length}
        {@const totalFM = filteredEstudiantesMulti.filter(e => e.sexo === 'F').length}
        {@const pctMulti = totalPosibleMulti > 0 ? Math.round(getMultiStats('P').total / totalPosibleMulti * 100) : 0}
        <div class="asist-summary-grid-mob" style="display:grid;grid-template-columns:repeat(5,minmax(0,1fr));gap:0.4rem;margin:0.5rem 0;padding:0;width:100%;max-width:100%">
          <div class="summary-card" onclick={() => handleCardClick(t('asis.stats.total'), { total: filteredEstudiantesMulti.length, m: totalMM, f: totalFM })}>
            <div class="card-accent" style="background:var(--info)"></div>
            <span class="card-icon" style="color:var(--info)">{@html ICONO.estudiantes}</span>
            <span class="card-value">{filteredEstudiantesMulti.length}</span>
            <span class="card-label">{t('asis.estudiantes')}</span>
            <div class="card-gender"><span class="gender-m">M:{totalMM}</span><span class="gender-f">F:{totalFM}</span></div>
          </div>
          {#each ['P', 'A', 'J'] as estado}
            {@const st = getMultiStats(estado)}
            <div class="summary-card" onclick={() => handleCardClick(estado === 'P' ? t('asis.stats.presentes') : estado === 'A' ? t('asis.stats.ausentes') : t('asis.stats.justificados'), st)}
              style="cursor:pointer;user-select:none">
              <div class="card-accent" style="background:{estado === 'P' ? 'var(--success)' : estado === 'A' ? 'var(--danger)' : 'var(--warning)'}"></div>
              <span class="card-icon" style="color:{estado === 'P' ? 'var(--success)' : estado === 'A' ? 'var(--danger)' : 'var(--warning)'}">{@html (estado === 'P' ? ICONO.presente : estado === 'A' ? ICONO.ausente : ICONO.justificado)}</span>
              <span class="card-value">{st.total}</span>
              <span class="card-label">{estado === 'P' ? t('asis.stats.presentes') : estado === 'A' ? t('asis.stats.ausentes') : t('asis.stats.justificados')}</span>
              <div class="card-gender"><span class="gender-m">M:{st.m}</span><span class="gender-f">F:{st.f}</span></div>
            </div>
          {/each}
          <div class="summary-card" onclick={() => handleCardClick(t('asis.stats.asistencia'), { total: pctMulti, m: 0, f: 0 })}>
            <div class="card-accent" style="background:var(--primary-color)"></div>
            <span class="card-icon" style="color:var(--primary-color)">{@html ICONO.grafico}</span>
            <span class="pct-value" style="color:{pctMulti >= 90 ? 'var(--success)' : pctMulti >= 70 ? 'var(--warning)' : 'var(--danger)'}">{pctMulti}%</span>
            <span class="card-label">{t('asis.stats.asistencia')}</span>
            <div class="progress-bar-bg"><div class="progress-bar-fill" style="width:{pctMulti}%;background:{pctMulti >= 90 ? 'var(--success)' : pctMulti >= 70 ? 'var(--warning)' : 'var(--danger)'}"></div></div>
          </div>
        </div>
      {/if}

      <!--
        El aviso de días sin clases va FUERA del área con scroll para que siga
        visible mientras se desplaza la tabla en vertical, tanto en escritorio
        como en Android y en los dos modos (registrar asistencia e informe). Si
        viviera dentro de `ScrollableTable` desaparecería al bajar por la lista
        de estudiantes.
      -->
      {#if !loading && periodoTieneMarcas}
        <div class="asist-sinclases-dock">{@render panelSinClases(true)}</div>
      {/if}
      <ScrollableTable>
        {#if loading}
          <div class="loading-state">{t('asis.cargando')}</div>
        {:else}
          {#if periodoVacioVisible}
            <!--
              Same rule as the daily view: a week/month that falls outside the
              school-year period is not something to fill in. The teacher can
              still bring it back with the button on the right.
            -->
            <div class="dsc-banner periodo">
              <div class="dsc-icon">{@html ICONO.calendario}</div>
              <div style="flex:1;min-width:0;text-align:left">
                <h3 style="margin:0 0 .25rem;color:var(--primary-color);font-size:1.05rem">{t('asis.fueraPeriodo.titulo')}</h3>
                <p style="margin:0;color:var(--text-secondary);font-size:.85rem">{t('asis.fueraPeriodo.descRango')}</p>
                <p style="margin:.25rem 0 0;color:var(--text-muted);font-size:.75rem;text-transform:capitalize">{etiquetaPeriodoVisible}</p>
              </div>
              <button class="btn-mac btn-ghost" type="button" onclick={registrarFueraDePeriodo}>{t('asis.fueraPeriodo.forzar')}</button>
            </div>
          {:else if filteredEstudiantesMulti.length === 0}
            <div style="text-align:center;padding:5rem 2rem;border:1px dashed var(--border);border-radius:var(--radius-lg);margin:0 1rem">
              <div style="display:flex;align-items:center;justify-content:center;margin-bottom:1rem;color:var(--text-muted)">{@html (searchTerm ? ICONO.buscar : ICONO.estudiantes)}</div>
              <h4 style="color:var(--text-secondary);margin-bottom:0.5rem">{searchTerm ? t('asis.vacio.titulo') : t('asis.vacio.tituloAlt')}</h4>
              <p style="color:var(--text-secondary);max-width:400px;margin:0 auto">{searchTerm ? t('asis.vacio.busqueda', { q: searchTerm }) : t('asis.vacio.desc')}</p>
              {#if searchTerm}<button class="secondary" onclick={() => searchTerm = ""} style="margin-top:1.5rem;padding:0.5rem 1rem">{t('asis.limpiarBusqueda')}</button>{/if}
            </div>
          {:else if isAndroidMobile && periodoEfectivo === "semanal"}
          <div style="display:flex;flex-direction:column;gap:0.5rem;padding:0.4rem 0">
            {#each filteredEstudiantesMulti as est, index (est.id)}
              <div style="background:var(--bg-tertiary);border:1px solid var(--border);border-radius:var(--radius);padding:0.5rem 0.6rem">
                <div style="display:flex;align-items:center;gap:0.4rem;margin-bottom:0.4rem">
                  <span style="font-size:0.7rem;color:var(--text-muted);font-weight:bold;min-width:20px">{index + 1}</span>
                  <span style="flex:1;font-weight:bold;font-size:0.85rem;cursor:pointer;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:{colorSexo(est.sexo)}">{est.nombre}</span>
                </div>
                <!-- Columnas de día dentro del panel: `flex:1` reparte el ancho
                     (antes `overflow-x:auto` + `min-width:68px` obligaba a
                     scrollear de lado) y `align-items:center` centra el
                     contenido. Se recorre `fechasVisibles` —no `fechasPeriodo`—
                     para respetar los días sin clases: van con el ícono de "sin clases" y NO son
                     marcables, la misma convención que la tabla de escritorio. -->
                <div style="display:flex;gap:0.3rem">
                  {#each fechasVisibles as fv (fv.fecha)}
                    {@const fecha = fv.fecha}
                    {@const dayName = fmtFecha(fecha, { weekday: 'short' }).replace('.','')}
                    {#if fv.sinClases}
                      <div style="flex:1 1 0;min-width:0;display:flex;flex-direction:column;align-items:center;gap:2px">
                        <span style="font-size:0.55rem;color:var(--text-secondary);text-transform:uppercase;letter-spacing:0.2px;white-space:nowrap">{dayName}</span>
                        <!-- Día sin clases: no es marcable, y tocarlo REACTIVA ese
                             día puntual (mismo gesto que el encabezado en escritorio). -->
                        <div title="{motivoSinClasesEn(fecha)}{enInforme ? '' : ' — tocar para reactivar clases'}"
                          onclick={enInforme ? undefined : () => desactivarSinClases([fecha])}
                          style="width:100%;box-sizing:border-box;text-align:center;font-size:0.7rem;padding:0.15rem 0.3rem;border-radius:var(--radius-sm);border:1px solid color-mix(in srgb,var(--warning) 40%,transparent);background:color-mix(in srgb,var(--warning) 14%,transparent);color:var(--warning);cursor:{enInforme ? 'default' : 'pointer'}">{@html ICONO.sinClases}</div>
                      </div>
                    {:else}
                      {@const d = est.dias[fecha]}
                      {@const draftD = draftMulti[est.id]?.[fecha]}
                      {@const effectiveEstado = draftD?.estado !== undefined ? draftD.estado : (d?.estado || null)}
                      <div style="flex:1 1 0;min-width:0;display:flex;flex-direction:column;align-items:center;gap:2px">
                        <span style="font-size:0.55rem;color:var(--text-secondary);text-transform:uppercase;letter-spacing:0.2px;white-space:nowrap">{dayName}</span>
                        <div class="semanal-status" style="font-size:0.6rem;padding:0.15rem 0.3rem;{enInforme ? 'cursor:default' : ''}" class:estado-p={effectiveEstado === 'P'} class:estado-a={effectiveEstado === 'A'} class:estado-j={effectiveEstado === 'J'}
                          onclick={enInforme ? undefined : () => handleTapEstadoCiclo(est.id, fecha)}
                          oncontextmenu={(e) => e.preventDefault()}
                          title={enInforme ? etiquetaEstado(effectiveEstado) : t('asis.pop.tapHint')}>
                          {effectiveEstado === 'P' ? 'Pres' : effectiveEstado === 'A' ? 'Aus' : effectiveEstado === 'J' ? 'Just' : '—'}
                        </div>
                        {#if enInforme}
                          <div class="semanal-obs solo-lectura" style="font-size:0.5rem">{obsEnFecha(est, fecha)}</div>
                        {:else}
                          <input type="text" placeholder="..." class="semanal-obs" style="width:100%;padding:0.1rem 0.25rem;font-size:0.5rem"
                            value={getObsMulti(est.id, fecha)}
                            oninput={(e) => handleObservacionChangeMulti(est.id, fecha, (e.target as HTMLInputElement).value)} />
                        {/if}
                      </div>
                    {/if}
                  {/each}
                </div>
              </div>
            {/each}
          </div>
        {:else if isAndroidMobile && periodoEfectivo === "mensual"}
          <div style="display:flex;flex-direction:column;gap:0.5rem;padding:0.4rem 0">
            {#each filteredEstudiantesMulti as est, index (est.id)}
              <div style="background:var(--bg-tertiary);border:1px solid var(--border);border-radius:var(--radius);padding:0.5rem 0.6rem">
                <div style="display:flex;align-items:center;gap:0.4rem;margin-bottom:0.3rem">
                  <span style="font-size:0.7rem;color:var(--text-muted);font-weight:bold;min-width:20px">{index + 1}</span>
                  <span style="flex:1;font-weight:bold;font-size:0.85rem;cursor:pointer;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:{colorSexo(est.sexo)}">{est.nombre}</span>
                </div>
                <!-- Los días del mes se agrupan por SEMANA, igual que la tabla de
                     escritorio (`semanasMes` corta por el primer día hábil del
                     colegio). Se recorre `semanasMes` —y no `fechasPeriodo`— para
                     que los días marcados sin clases también aparezcan: van con
                     un chip ámbar que, al tocarlo, reactiva ese día puntual. -->
                <!-- Los días del mes van en UNA sola línea HORIZONTAL con scroll
                     (igual que la tabla de escritorio, que es la referencia), pero
                     agrupados por semana: cada bloque empieza con la píldora S{n} y
                     un separador vertical a su izquierda. Se recorre `semanasMes` para
                     incluir los días sin clases, que van con un chip ámbar que al
                     tocarlo reactiva ese día puntual. -->
                <div class="mensual-chip-row">
                  {#each semanasMes as s (s.numero)}
                    <div class="mensual-semana-grupo">
                      <span class="semana-badge" style="font-size:0.58rem;padding:1px 5px;line-height:1.5">S{s.numero}</span>
                      {#each s.fechas as fecha (fecha)}
                        {#if esDiaSinClases(fecha)}
                          <div class="mensual-chip conf-sin-clases"
                            title="{fmtFecha(fecha, { weekday: 'short', day: 'numeric', month: 'short' })} · {motivoSinClasesEn(fecha)}{enInforme ? '' : ' — tocar para reactivar clases'}"
                            onclick={enInforme ? undefined : () => desactivarSinClases([fecha])}>
                            <span style="display:flex;align-items:center">{@html ICONO.sinClases}</span>{new Date(fecha + "T12:00:00").getDate()}
                          </div>
                        {:else}
                          {@const d = est.dias[fecha]}
                          {@const draftD = draftMulti[est.id]?.[fecha]}
                          {@const effectiveEstado = draftD?.estado !== undefined ? draftD.estado : (d?.estado || null)}
                          <div class="mensual-chip" class:estado-p={effectiveEstado === 'P'} class:estado-a={effectiveEstado === 'A'} class:estado-j={effectiveEstado === 'J'}
                            onclick={enInforme ? undefined : () => handleTapEstadoCiclo(est.id, fecha)}
                            oncontextmenu={(e) => e.preventDefault()}
                            style={enInforme ? 'cursor:default' : ''}
                            title={enInforme ? etiquetaEstado(effectiveEstado) : t('asis.pop.tapHint')}>
                            {new Date(fecha + "T12:00:00").getDate()}
                          </div>
                        {/if}
                      {/each}
                    </div>
                  {/each}
                </div>
              </div>
            {/each}
          </div>
        {:else if periodoEfectivo === "semanal"}
          <table class="custom-table" style="width:100%;margin:0;overflow:visible;--ancho-dsc:96px">
            <thead><tr>
              <th style="width:30px;position:sticky;top:0;background:var(--bg-secondary);z-index:10">#</th>
              <th style="text-align:left;position:sticky;top:0;background:var(--bg-secondary);z-index:10;min-width:200px">{t('asis.col.estudiante')}</th>
              {#each fechasVisibles as fv (fv.fecha)}
                <th class:dsc-th={fv.sinClases} class:fch-th={!enInforme}
                  style="min-width:105px;text-align:center;position:sticky;top:0;background:var(--bg-secondary);z-index:10;font-size:0.7rem;font-weight:600;padding:0.3rem 0.15rem"
                  title={enInforme ? (fv.sinClases ? motivoSinClasesEn(fv.fecha) : '') : (fv.sinClases ? `${motivoSinClasesEn(fv.fecha)} ${t('asis.sinClases.clickReactivar')}` : t('asis.sinClases.clickMarcar'))}
                  onclick={enInforme ? undefined : () => clickHeaderFecha(fv.fecha)}>
                  {@html (fv.sinClases ? ICONO.sinClases : '')}{fmtFecha(fv.fecha, { weekday: 'short', day: 'numeric' }).replace('.','').replace(',','')}
                </th>
              {/each}
            </tr></thead>
            <tbody>
              {#each filteredEstudiantesMulti as est, index (est.id)}
                <tr>
                  <td><span class="student-number-badge">{index + 1}</span></td>
                  <td style="text-align:left">
                    <span style="font-weight:bold;font-size:0.85rem;cursor:pointer;white-space:normal;word-break:break-word;line-height:1.25;color:{colorSexo(est.sexo)}" onclick={() => selectedStudentDetail = est as any}>{est.nombre}</span>
                  </td>
                  {#each fechasVisibles as fv (fv.fecha)}
                    {#if fv.sinClases}
                      {#if index === 0}
                        <td class="dsc-col" rowspan={filteredEstudiantesMulti.length}>
                          <span style="display:flex;align-items:center;justify-content:center">{@html ICONO.sinClases}</span>
                          <span class="dsc-motivo">{motivoSinClasesEn(fv.fecha)}</span>
                        </td>
                      {/if}
                    {:else}
                      {@const d = est.dias[fv.fecha]}
                      {@const draftD = draftMulti[est.id]?.[fv.fecha]}
                      {@const effectiveEstado = draftD?.estado !== undefined ? draftD.estado : (d?.estado || null)}
                      <td style="text-align:center;padding:0.15rem;min-width:105px">
                        {#if enInforme}
                          <div class="semanal-status" class:estado-p={effectiveEstado === 'P'} class:estado-a={effectiveEstado === 'A'} class:estado-j={effectiveEstado === 'J'}
                            style="cursor:default"
                            title={effectiveEstado ? etiquetaEstado(effectiveEstado) : t('inf.tabla.sinRegistro')}>
                            {etiquetaEstado(effectiveEstado)}
                          </div>
                          {#if obsEnFecha(est, fv.fecha)}
                            <div class="semanal-obs solo-lectura" title={t('inf.tabla.observacion', { x: obsEnFecha(est, fv.fecha) })}>{obsEnFecha(est, fv.fecha)}</div>
                          {/if}
                        {:else if esEscritorio}
                          <div class="celda-estado">
                            <div class="semanal-status" class:estado-p={effectiveEstado === 'P'} class:estado-a={effectiveEstado === 'A'} class:estado-j={effectiveEstado === 'J'}
                              onmousedown={(e) => handleMouseEstadoClick(e, est.id, fv.fecha, e.button)}
                              onauxclick={(e) => e.preventDefault()}
                              oncontextmenu={(e) => e.preventDefault()}
                              title={t('asis.pop.mouseHint')}>
                              {etiquetaEstado(effectiveEstado)}
                            </div>
                            <input type="text" placeholder={t('asis.obs.phCorto')} class="semanal-obs"
                              value={getObsMulti(est.id, fv.fecha)}
                              oninput={(e) => handleObservacionChangeMulti(est.id, fv.fecha, (e.target as HTMLInputElement).value)} />
                          </div>
                        {:else}
                        <div class="semanal-status" class:estado-p={effectiveEstado === 'P'} class:estado-a={effectiveEstado === 'A'} class:estado-j={effectiveEstado === 'J'}
                          onmousedown={(e) => handleMouseEstadoClick(e, est.id, fv.fecha, e.button)}
                          oncontextmenu={(e) => e.preventDefault()}
                          title={t('asis.pop.mouseHint')}>
                          {etiquetaEstado(effectiveEstado)}
                        </div>
                          <input type="text" placeholder={t('asis.obs.phCorto')} class="semanal-obs"
                            value={getObsMulti(est.id, fv.fecha)}
                            oninput={(e) => handleObservacionChangeMulti(est.id, fv.fecha, (e.target as HTMLInputElement).value)} />
                        {/if}
                      </td>
                    {/if}
                  {/each}
                </tr>
              {/each}
            </tbody>
          </table>
        {:else if periodoEfectivo === "mensual"}
          <table class="custom-table"
            style="width:100%;margin:0;overflow:visible;--ancho-dsc:96px;{weekRowHeight > 0 ? `--week-head-h:${weekRowHeight}px` : ''}">
            <thead>
              <!-- Fila 1: la SEMANA. Cada bloque del mes tiene su propia celda
                   (colspan = nº de columnas del bloque), así la píldora S1..Sn
                   ocupa todo el ancho de su semana en vez de encogerse dentro de
                   una celda de fecha. Antes "S1" no se veía nunca: la fila
                   arrancaba en el día hábil del colegio y el bloque 1 del mes
                   casi nunca contiene ese día. -->
              <tr class="fila-semanas" bind:clientHeight={weekRowHeight}>
                <th class="cab-cruce" rowspan="2" style="width:30px">#</th>
                <th class="cab-cruce" rowspan="2" style="text-align:left;min-width:200px">{t('asis.col.estudiante')}</th>
                {#each semanasMes as s (s.numero)}
                  {@const marcada = semanaSinClasesTotal(s)}
                  <th colspan={s.fechas.length} class:sep-semana={esPrimeraColumnaDeSemana(s.fechas[0])}
                    class:semana-hl={semanaHover !== null && semanaHover === s.numero}
                    title={`${t('asis.sinClases.semanaN', { n: s.numero })} · ${rangoSemana(s)}${marcada ? ' · ' + t('asis.sinClases.chip') : ''}`}>
                    <!-- El CHIP es el botón: la celda entera ya no captura el
                         click, así seleccionar texto del rango no dispara la
                         marca por accidente. -->
                    <button type="button" class="semana-badge" class:fch-chip={!enInforme} class:marcada
                      disabled={enInforme}
                      title={enInforme ? undefined : (marcada ? t('asis.sinClases.clickReactivarSemana') : t('asis.sinClases.clickMarcarSemana'))}
                      onclick={enInforme ? undefined : () => clickHeaderSemana(s)}>S{s.numero}</button>
                    <div class="semana-rango">{rangoSemana(s)}</div>
                  </th>
                {/each}
                <th class="cab-cruce" rowspan="2" style="width:{isAndroidMobile ? '24px' : '30px'}">P</th>
                <th class="cab-cruce" rowspan="2" style="width:{isAndroidMobile ? '24px' : '30px'}">A</th>
                <th class="cab-cruce" rowspan="2" style="width:{isAndroidMobile ? '24px' : '30px'}">J</th>
              </tr>
              <tr class="fila-fechas">
                {#each fechasVisibles as fv, iFecha (fv.fecha)}
                  <th class:dsc-th={fv.sinClases} class:fch-th={!enInforme} class:sep-semana={esPrimeraColumnaDeSemana(fv.fecha)}
                    class:semana-hl={semanaHover !== null && numeroSemanaDe(fv.fecha) === semanaHover}
                    class:semana-hl-ini={semanaHoverRango?.ini === fv.fecha}
                    class:semana-hl-fin={semanaHoverRango?.fin === fv.fecha}
                    title={enInforme
                      ? `${fv.sinClases ? motivoSinClasesEn(fv.fecha) : ''}${numeroSemanaDe(fv.fecha) ? `${fv.sinClases ? ' · ' : ''}${t('asis.sinClases.semanaN', { n: numeroSemanaDe(fv.fecha)! })}` : ''}`
                      : `${fv.sinClases ? motivoSinClasesEn(fv.fecha) + ' ' + t('asis.sinClases.clickReactivar') : t('asis.sinClases.clickMarcar')}${numeroSemanaDe(fv.fecha) ? ` · ${t('asis.sinClases.semanaN', { n: numeroSemanaDe(fv.fecha)! })}` : ''}`}
                    onclick={enInforme ? undefined : () => clickHeaderFecha(fv.fecha)}>
                    <div style="font-size:0.6rem;opacity:0.7">{@html (fv.sinClases ? ICONO.sinClases : '')}{fmtFecha(fv.fecha, { weekday: 'short' })}</div>
                    {fv.fecha.split('-').slice(1).reverse().join('/')}
                  </th>
                {/each}
              </tr>
            </thead>
            <tbody>
              {#each filteredEstudiantesMulti as est, index (est.id)}
                {@const p = countMultiEstados(est.id, 'P')}
                {@const a = countMultiEstados(est.id, 'A')}
                {@const j = countMultiEstados(est.id, 'J')}
                <tr>
                  <td><span class="student-number-badge">{index + 1}</span></td>
                  <td style="text-align:left;overflow:hidden">
                    <div style="font-weight:bold;cursor:pointer;display:flex;align-items:center;gap:6px;width:100%;color:{colorSexo(est.sexo)}" onclick={() => selectedStudentDetail = est as any}>
                      <span style="white-space:normal;word-break:break-word;line-height:1.25">{est.nombre}</span>
                    </div>
                  </td>
                  {#each fechasVisibles as fv, iFecha (fv.fecha)}
                    {#if fv.sinClases}
                      {#if index === 0}
                        <td class="dsc-col" rowspan={filteredEstudiantesMulti.length}>
                          <span style="display:flex;align-items:center;justify-content:center">{@html ICONO.sinClases}</span>
                          <span class="dsc-motivo" style="font-size:.55rem">{motivoSinClasesEn(fv.fecha)}</span>
                        </td>
                      {/if}
                    {:else}
                      {@const d = est.dias[fv.fecha]}
                      {@const draftD = draftMulti[est.id]?.[fv.fecha]}
                      {@const effectiveEstado = draftD?.estado !== undefined ? draftD.estado : (d?.estado || null)}
                        <td class:sep-semana={esPrimeraColumnaDeSemana(fv.fecha)}
                          class:semana-hl-ini={semanaHoverRango?.ini === fv.fecha}
                          class:semana-hl-fin={semanaHoverRango?.fin === fv.fecha}
                          style="text-align:center;padding:0.15rem">
                          {#if enInforme}
                            <div class="ciclo-cell" class:estado-p={effectiveEstado === 'P'} class:estado-a={effectiveEstado === 'A'} class:estado-j={effectiveEstado === 'J'}
                              style="cursor:default"
                              title={fmtFecha(fv.fecha, { day: 'numeric', month: 'short' }) + ': ' + etiquetaEstado(effectiveEstado)}>
                              {effectiveEstado ?? '-'}
                            </div>
                          {:else if esEscritorio}
                            <div class="celda-estado">

                            <div class="ciclo-cell" class:estado-p={effectiveEstado === 'P'} class:estado-a={effectiveEstado === 'A'} class:estado-j={effectiveEstado === 'J'}
                              onmousedown={(e) => handleMouseEstadoClick(e, est.id, fv.fecha, e.button)}
                              onauxclick={(e) => e.preventDefault()}
                              oncontextmenu={(e) => e.preventDefault()}
                              title={t('asis.pop.mouseHint')}>
                              {effectiveEstado ?? '-'}
                            </div>
                          </div>
                        {:else}
                          <div class="ciclo-cell" class:estado-p={effectiveEstado === 'P'} class:estado-a={effectiveEstado === 'A'} class:estado-j={effectiveEstado === 'J'}
                            onmousedown={(e) => handleMouseEstadoClick(e, est.id, fv.fecha, e.button)}
                            oncontextmenu={(e) => e.preventDefault()}
                            title={t('asis.pop.mouseHint')}>
                            {effectiveEstado ?? '-'}
                          </div>
                        {/if}
                      </td>
                    {/if}
                  {/each}
                  <td style="color:var(--success);font-weight:bold">{p}</td>
                  <td style="color:var(--danger);font-weight:bold">{a}</td>
                  <td style="color:var(--warning);font-weight:bold">{j}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
          {/if}
      </ScrollableTable>
    {/if}
  </PageLayout>

  {#if popSel}
    <div
      bind:this={popSelPanelEl}
      use:portalToBody
      role="menu"
      aria-label={t('asis.pop.ariaMasivos')}
      class="scrollbar-compact-y"
      style="position:fixed; z-index:99995; left:{popSel.x}px; top:{popSel.y}px; bottom:{popSel.abajo}; width:{ANCHO_POP_MASIVOS}px; max-height:min(420px, calc(100dvh - 32px)); overflow-y:auto; background:var(--bg-elevated); backdrop-filter:blur(24px); -webkit-backdrop-filter:blur(24px); border:1px solid var(--border); border-radius:var(--radius); box-shadow:var(--shadow-lg); padding:0.4rem; box-sizing:border-box; display:flex; flex-direction:column; gap:3px;"
    >
      {#if !esEscritorio}
        <!-- Android trabaja con período DIARIO: no hay semana ni mes que elegir,
             así que va el marcado directo de todo el día (el que usa `marcarTodos`
             y deja el cambio en el borrador, para revisarlo antes de Guardar). -->
        {#each ESTADOS_PAJ as e (e.id)}
          {@const sub = e.id === 'P' ? t('asis.masivo.presentes') : e.id === 'A' ? t('asis.masivo.ausentes') : t('asis.masivo.justificados')}
          <button
            role="menuitem"
            disabled={getActiveStudentCount() === 0 || masivosGuardando}
            onclick={() => { const est = e.id; cerrarPopSel(); marcarTodos(est); }}
            title={t('asis.pop.diaCompleto', { sub })}
            style="width:100%; display:flex; align-items:center; gap:0.55rem; padding:0.5rem 0.55rem; border-radius:var(--radius-sm); border:1px solid {e.borde}; background:{e.suave}; color:{e.color}; cursor:pointer; text-align:left; transition:all .14s ease; opacity:{getActiveStudentCount() === 0 ? 0.45 : 1};"
            onmouseenter={(ev) => { ev.currentTarget.style.background = e.suaveHover; }}
            onmouseleave={(ev) => { ev.currentTarget.style.background = e.suave; }}
          >
            <span style="display:flex;align-items:center;justify-content:center;width:22px;height:22px;border-radius:var(--radius-sm);background:var(--bg-tertiary);flex-shrink:0">{@html e.icono}</span>
            <span style="flex:1; min-width:0;">
              <span style="display:block; font-weight:700; font-size:0.76rem;">{t('asis.pop.marcarEstado', { label: e.label })}</span>
              <span style="display:block; font-size:0.62rem; color:var(--text-secondary);">{t('asis.pop.diaCompleto', { sub })}</span>
            </span>
          </button>
        {/each}
      {:else if popSel.paso === 'estado'}
        {#each ESTADOS_PAJ as e (e.id)}
          {@const sub = e.id === 'P' ? t('asis.masivo.presentes') : e.id === 'A' ? t('asis.masivo.ausentes') : t('asis.masivo.justificados')}
          <button
            role="menuitem"
            disabled={!hayPendientes || masivosGuardando}
            onclick={() => pasoFechas(e.id)}
            title={t('asis.pop.elegisDias', { sub })}
            style="width:100%; display:flex; align-items:center; gap:0.55rem; padding:0.5rem 0.55rem; border-radius:var(--radius-sm); border:1px solid {e.borde}; background:{e.suave}; color:{e.color}; cursor:pointer; text-align:left; transition:all .14s ease; opacity:{!hayPendientes ? 0.45 : 1};"
            onmouseenter={(ev) => { ev.currentTarget.style.background = e.suaveHover; }}
            onmouseleave={(ev) => { ev.currentTarget.style.background = e.suave; }}
          >
            <span style="display:flex;align-items:center;justify-content:center;width:22px;height:22px;border-radius:var(--radius-sm);background:var(--bg-tertiary);flex-shrink:0">{@html e.icono}</span>
            <span style="flex:1; min-width:0;">
              <span style="display:block; font-weight:700; font-size:0.76rem;">{t('asis.pop.marcarEstado', { label: e.label })}</span>
              <span style="display:block; font-size:0.62rem; color:var(--text-secondary);">{t('asis.pop.elegiDias', { sub })}</span>
            </span>
          </button>
        {/each}
        {#if !hayPendientes}
          <div style="padding:0.5rem 0.4rem 0.2rem; font-size:0.66rem; color:var(--text-secondary); text-align:center; line-height:1.35;">
            {t('asis.pop.todoMarcado')}
          </div>
        {/if}
      {:else}
        <!-- Llega acá con `esEscritorio` y `paso === 'fechas'`: en Rellenar ya se eligió
             estado, en Limpiar entra directo. `fechasSel` / `acento` se capturan acá
             porque TypeScript pierde el estrechamiento de `popSel` dentro de los
             `{#each}` anidados. "Limpiar" no tiene estado: usa un acento neutro. -->
        {@const esLimpiar = popSel.modo === 'limpiar'}
        {@const fechasSel = popSel.fechas}
        {@const estadoSel = popSel.estado}
        {@const acento = esLimpiar
          ? { id: 'limpiar', icono: ICONO.limpiar, borde: 'var(--border)', suave: 'var(--bg-tertiary)', color: 'var(--text-primary)', fondo: 'var(--danger)', texto: 'var(--text-primary)' }
          : ESTADOS_PAJ.find(x => x.id === estadoSel)!}
        <!-- Encabezado: en Rellenar se puede volver a elegir el estado; en Limpiar
             solo muestra qué se está limpiando. -->
        <div style="display:flex; align-items:center; gap:0.4rem; padding:0.25rem 0.3rem 0.45rem; border-bottom:1px solid var(--border); margin-bottom:0.25rem;">
          {#if !esLimpiar}
            <button type="button" onclick={volverAEstado} title={t('asis.pop.elegirOtroEstado')}
              style="flex-shrink:0; display:flex; align-items:center; gap:0.3rem; padding:0.25rem 0.4rem; border-radius:var(--radius-sm); border:1px solid {acento.borde}; background:{acento.suave}; color:{acento.color}; font-size:0.68rem; font-weight:700; cursor:pointer; font-family:inherit;">
              ‹ {@html acento.icono}
            </button>
          {:else}
            <span style="flex-shrink:0; display:flex; align-items:center; padding:0.25rem 0.4rem; border-radius:var(--radius-sm); border:1px solid {acento.borde}; background:{acento.suave}; color:{acento.color}; font-size:0.68rem; font-weight:700;">{@html ICONO.limpiar}</span>
          {/if}
          <span style="flex:1; min-width:0; font-size:0.68rem; color:var(--text-secondary); overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">{esLimpiar ? t('asis.limpiar.titulo') : t('asis.masivo.titulo')}</span>
          <button type="button" onclick={elegirTodasLasFechas} title={t('asis.pop.selPendientes')}
            style="flex-shrink:0; padding:0.2rem 0.35rem; border-radius:var(--radius-sm); border:1px solid var(--border); background:var(--bg-tertiary); color:var(--text-secondary); font-size:0.62rem; font-weight:600; cursor:pointer; font-family:inherit;">{t('asis.filtros.todas')}</button>
          <button type="button" onclick={elegirNinguna} title={t('est.sub.quitarSel')}
            style="flex-shrink:0; padding:0.2rem 0.35rem; border-radius:var(--radius-sm); border:1px solid var(--border); background:var(--bg-tertiary); color:var(--text-secondary); font-size:0.62rem; font-weight:600; cursor:pointer; font-family:inherit;">{t('asis.filtros.ninguna')}</button>
        </div>

        <!-- Días, agrupados por semana como las columnas de la tabla -->
        {#each gruposSemanaSel as g (g.numero)}
          {#if gruposSemanaSel.length > 1}
            <div style="padding:0.4rem 0.5rem 0.15rem; font-size:0.58rem; font-weight:700; letter-spacing:0.5px; text-transform:uppercase; color:var(--text-muted);">{t('asis.sinClases.semanaN', { n: g.numero })}</div>
          {/if}
          {#each g.fechas as f (f)}
            {@const n = celdasObjetivo(f)}
            {@const accionable = diaAccionable(f)}
            {@const sel = fechasSel.has(f)}
            <button
              role="menuitemcheckbox"
              aria-checked={sel}
              disabled={!accionable || masivosGuardando}
              onclick={() => alternarFecha(f)}
              title={!accionable ? (esLimpiar ? t('asis.pop.nadaQueLimpiar') : t('asis.pop.nadaQueMarcar')) : (esLimpiar ? t('asis.pop.vaciarN', { n, fecha: fmtDM(f) }) : t('asis.pop.marcarN', { n, fecha: fmtDM(f) }))}
              style="width:100%; display:flex; align-items:center; justify-content:space-between; gap:0.5rem; padding:0.4rem 0.5rem; border-radius:var(--radius-sm); border:1px solid {sel ? acento.borde : 'transparent'}; background:{sel ? acento.suave : 'transparent'}; color:{!accionable ? 'var(--text-muted)' : sel ? acento.color : 'var(--text-secondary)'}; font-size:0.74rem; font-weight:{sel ? 700 : 500}; cursor:{!accionable ? 'not-allowed' : 'pointer'}; text-align:left; transition:all .14s ease; opacity:{!accionable ? 0.5 : 1};"
              onmouseenter={(ev) => { if (accionable && !sel) ev.currentTarget.style.background = 'var(--bg-hover)'; }}
              onmouseleave={(ev) => { if (accionable && !sel) ev.currentTarget.style.background = 'transparent'; }}
            >
              <span style="display:flex; align-items:center; gap:0.4rem; min-width:0;">
                <span style="width:14px; flex-shrink:0; text-align:center; color:{sel ? acento.color : 'var(--text-muted)'};">{@html (sel ? ICONO.check : ICONO.circle)}</span>
                <span style="overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">{fmtDM(f)}</span>
              </span>
              <span style="flex-shrink:0; font-size:0.62rem; color:{!accionable ? 'var(--text-muted)' : 'var(--text-secondary)'};">{resumenCelda(f)}</span>
            </button>
          {/each}
        {/each}

        <div style="display:flex; align-items:center; gap:0.45rem; padding:0.5rem 0.35rem 0.15rem; margin-top:0.25rem; border-top:1px solid var(--border);">
          <span style="flex:1; min-width:0; font-size:0.66rem; color:var(--text-secondary); line-height:1.3;">
            {#if totalAMarcar === 0}
              {t('asis.pop.elegiUnDia')}
            {:else}
              {esLimpiar ? t('asis.pop.vanAVaciar') : t('asis.pop.vanAMarcar')} <strong style="color:{acento.color}">{totalAMarcar}</strong> {t('asis.pop.nAsistYGuardar', { n: totalAMarcar })}
            {/if}
          </span>
          <button
            type="button"
            disabled={totalAMarcar === 0 || masivosGuardando}
            onclick={esLimpiar ? aplicarLimpiar : aplicarMasivos}
            title={esLimpiar ? t('asis.pop.vaciarCeldas') : t('asis.limpiar.rellenarDesc')}
            style="flex-shrink:0; display:flex; align-items:center; gap:0.3rem; padding:0.45rem 0.7rem; border-radius:var(--radius-sm); border:1px solid {acento.borde}; background:{totalAMarcar === 0 ? 'var(--bg-tertiary)' : acento.fondo}; color:{totalAMarcar === 0 ? 'var(--text-muted)' : acento.texto}; font-size:0.72rem; font-weight:700; cursor:{totalAMarcar === 0 ? 'not-allowed' : 'pointer'}; font-family:inherit; transition:all .14s ease; white-space:nowrap;">
            {#if masivosGuardando}{@html ICONO.reloj}{/if}{masivosGuardando ? t('asis.btn.guardandoCorto') : (esLimpiar ? t('asis.limpiar.limpiarGuardar') : t('asis.masivo.marcarGuardar'))}
          </button>
        </div>
      {/if}
    </div>
  {/if}

  {#if showSummaryModal.show}
    <div class="modal-overlay" onclick={() => showSummaryModal = { ...showSummaryModal, show: false }}>
      <div class="modal-content category-card" style="width:300px;max-width:85%;padding:1.2rem;text-align:center" onclick={(e) => e.stopPropagation()}>
        <h3 style="margin-top:0;color:var(--primary-color);font-size:1.2rem;margin-bottom:1rem">{@html ICONO.grafico} {showSummaryModal.type}</h3>
        <div style="display:flex;flex-direction:column;gap:0.8rem">
          <div style="background:var(--bg-tertiary);padding:0.8rem;border-radius:var(--radius-sm);display:flex;justify-content:space-between;align-items:center">
            <span style="color:var(--text-secondary)">{t('asis.filtros.total')}</span><span style="font-size:1.3rem;font-weight:bold;color:var(--text-primary)">{showSummaryModal.stats?.total}</span>
          </div>
          <div style="display:grid;grid-template-columns:1fr 1fr;gap:0.8rem">
            <div style="background:{colorSexoAlfa('M', '1a')};padding:0.8rem;border-radius:var(--radius-sm);display:flex;flex-direction:column;gap:2px">
              <span style="color:{colorSexo('M')};font-size:0.8rem">{t('asis.filtros.masculino')}</span><span style="font-size:1.2rem;font-weight:bold;color:{colorSexo('M')}">{showSummaryModal.stats?.m}</span>
            </div>
            <div style="background:{colorSexoAlfa('F', '1a')};padding:0.8rem;border-radius:var(--radius-sm);display:flex;flex-direction:column;gap:2px">
              <span style="color:{colorSexo('F')};font-size:0.8rem">{t('asis.filtros.femenino')}</span><span style="font-size:1.2rem;font-weight:bold;color:{colorSexo('F')}">{showSummaryModal.stats?.f}</span>
            </div>
          </div>
        </div>
        <button class="primary" onclick={() => showSummaryModal = { ...showSummaryModal, show: false }} style="margin-top:1.5rem;width:100%">{t('comun.cerrar')}</button>
      </div>
    </div>
  {/if}

  {#if selectedStudentDetail}
    <div class="modal-overlay" onclick={() => selectedStudentDetail = null}>
      <div class="modal-content category-card" onclick={(e) => e.stopPropagation()} style="width:400px;max-width:90%;padding:1.5rem;text-align:center;display:flex;flex-direction:column;gap:1rem">
        <div style="width:60px;height:60px;border-radius:50%;background-color:var(--primary-light);color:var(--primary-color);display:flex;align-items:center;justify-content:center;margin:0 auto">{@html ICONO.usuario}</div>
        <div>
          <h3 style="margin:0.5rem 0;color:var(--text-primary);font-size:1.2rem">{selectedStudentDetail.nombre}</h3>
          <div style="display:inline-block;padding:0.3rem 0.8rem;border-radius:999px;background:{colorSexoAlfa(selectedStudentDetail.sexo, '1a')};color:{colorSexo(selectedStudentDetail.sexo)};font-size:0.85rem;font-weight:600;margin-top:0.3rem">{selectedStudentDetail.sexo === 'M' ? t('asis.filtros.masculino') : t('asis.filtros.femenino')}</div>
        </div>
        <button class="primary" onclick={() => selectedStudentDetail = null} style="margin-top:1rem;width:100%">{t('comun.cerrar')}</button>
      </div>
    </div>
  {/if}

  {#if obsModalStudent}
    <div class="modal-overlay" onclick={() => obsModalStudent = null}>
      <div class="modal-content category-card" onclick={(e) => e.stopPropagation()} style="width:350px;max-width:90%;padding:1.2rem;text-align:left;position:relative">
        <button type="button" class="modal-x" onclick={() => obsModalStudent = null} aria-label={t('comun.cerrar')} title={t('comun.cerrar')}
          style="position:absolute;top:.5rem;right:.5rem"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg></button>
        <h3 style="margin-top:0;margin-bottom:1rem;font-size:1rem;color:var(--text-secondary);padding-right:20px">{@html ICONO.nota} {t('asis.obs.modalTitulo', { nombre: obsModalStudent.nombre.split(' ')[0] })}</h3>
        <textarea style="width:100%;min-height:100px;padding:0.75rem;border-radius:var(--radius-sm);border:1px solid var(--border);background:var(--input-bg);color:var(--text-primary);font-size:0.9rem;resize:vertical;box-sizing:border-box"
          value={obsModalStudent.observacion || ''} placeholder={t('asis.obs.phModal')}
          oninput={(e) => { const v = (e.target as HTMLTextAreaElement).value; handleObservacionChange(obsModalStudent!.id, v); obsModalStudent = { ...obsModalStudent!, observacion: v }; }} />
        <div style="display:flex;gap:0.5rem;margin-top:1rem">
          <button class="primary" onclick={() => obsModalStudent = null} style="flex:1">{t('asis.btn.listo')}</button>
          {#if obsModalStudent.observacion}
            <button onclick={() => { handleObservacionChange(obsModalStudent!.id, ''); obsModalStudent = null; }}
              style="background:color-mix(in srgb,var(--danger) 18%,transparent);border:1px solid var(--danger);border-radius:var(--radius-sm);padding:0.5rem 1rem;color:var(--danger);cursor:pointer">{@html ICONO.borrar}</button>
          {/if}
        </div>
      </div>
    </div>
  {/if}

  {#if printHtml}
    <PrintPreviewModal html={printHtml} onClose={() => printHtml = null} />
  {/if}
</div>

<style>
  /* Aviso de días sin clases: vive fuera del `ScrollableTable` (ver markup)
     para no desaparecer al desplazarse en vertical, en cualquiera de los dos
     modos. No debe encogerse ni dejar que el scroll de la tabla lo empuje
     fuera de vista. */
  .asist-sinclases-dock {
    flex: 0 0 auto;
    min-width: 0;
    position: relative;
    z-index: 2;
  }
  /* Los `.rail-btn` (chips de acción) y la geometría de la barra Android
     (`.tb-*`) viven en `styles/utilities.css`: los comparten Estudiantes,
     Asistencia y Notas a través de `AndroidFilterBar`. */

  /* El DatePicker del riel va como una celda más: iguala altura y tipografía de
     los `<select>` (32px / 0.72rem) para no estirar la fila ni recortar
     "dd/mm/aaaa". La clase la pone AsistenciaPage; `:global` porque el `<button>`
     `.dg-trigger` lo acuña DatePickerGlass. */
  .rail-fecha :global(.dg-trigger){ height:32px; padding:0 0.45rem; font-size:0.72rem; gap:0.3rem; }
</style>
