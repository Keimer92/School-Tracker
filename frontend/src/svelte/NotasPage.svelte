<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { bridge } from "../lib/bridge";
  import { syncService } from "../lib/syncService";
  import { onDataChange } from "../lib/autoSync";
  import { getCurrentEmail } from "../lib/accountProfiles";
  import { loadAppSettings, onAppSettingsChange } from "../lib/appSettings";
import { primerColegio, corteDefaultDeAno, type CorteDefaultPorAno } from "../lib/catalogo";
  import FilterContainer from "./FilterContainer.svelte";
  import BotonMod from "./BotonMod.svelte";
  import FilterGroup from "./FilterGroup.svelte";
  import SelectChip from "./SelectChip.svelte";
  import ModoToggle from "./ModoToggle.svelte";
  import SearchFab from "./SearchFab.svelte";
  import AndroidFilterBar from "./AndroidFilterBar.svelte";
  import PageLayout from "./PageLayout.svelte";
  import FilterSelect from "./FilterSelect.svelte";
  import SelectMac from "./SelectMac.svelte";
  import { generarInstrumentoPDF, generarInstrumentosTodosPDF, type InstrumentoInput, type InstrumentoTipo } from "../lib/instrumentosPdf";
  import { listarInstrumentoPlantillas, parseDefinicion, subjectDePlantilla, templateFitsSubject, type InstrumentoPlantilla, type PlantillaDefinicion } from "../lib/instrumentoPlantilla";
  import { presetsForSubject, presetById, INDICADOR_PLANTILLA_AUTO } from "../lib/instrumentoPresets";
  import { aplicarOrden, clavePreset, clavePlantilla } from "../lib/instrumentOrder.svelte";
  import { registerBackHandler } from "../lib/androidBack";
  import { loadCurriculum, unitByOrden } from "../lib/curriculumUnits";
  // OJO al importar `t`: en este archivo ya hubo dos `const t = ev.target`
  // (renombrados a `nodo`). Si vuelve a aparecer una variable llamada `t`
  // en un scope donde se llama `t('clave')`, el error de runtime apunta a la
  // línea equivocada y es un infierno de depurar.
  import { t, getLocale } from "../lib/i18n.svelte";
  import { fmtFechaNica } from "../lib/fecha";

  // --- Imports used only by the report half ("reportes" mode) ---
  import {
    rutaExportAbsoluta,
    subcarpetaRelativa,
    destinoParaToast,
  } from "../lib/carpetasExport";
  import { unirRuta } from "../lib/platform";
  import { colorSexo, colorSexoExport, coloresSexo } from "../lib/coloresSexo.svelte";
  import { generarPdfNotas } from "../lib/notasPdf";
  
  import { portalToBody } from "../lib/portalToBody";
import PrintPreviewModal from "./PrintPreviewModal.svelte";

  /**
   * Iconos SVG de la página (REGLA del design system: NADA de emojis).
   *
   * Glifos de trazo (`fill="none"`, `stroke="currentColor"`, `stroke-width="1.7"`)
   * con la misma caja 24×24, para que convivan alineados. Se guardan como
   * cadenas y se pintan con `{@html}` SOLO cuando el icono viene de datos
   * (chips de contexto); en el markup estático se escribe el `<svg>` a mano.
   */
  const SVG_ICON = (paths: string, size = 16) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO = {
    candado: SVG_ICON('<rect x="4.5" y="10" width="15" height="10.5" rx="2.5"/><path d="M8 10V7.2a4 4 0 0 1 8 0V10"/>'),
    /** Corte evaluativo: calendario. */
    calendario: SVG_ICON('<rect x="3.5" y="5" width="17" height="15.5" rx="2.5"/><path d="M8 3.2v3.6"/><path d="M16 3.2v3.6"/><path d="M3.5 10.2h17"/>'),
    colegio: SVG_ICON('<path d="M2.5 21h19"/><path d="M5 21V7l7-4 7 4v14"/><path d="M10 21v-5h4v5"/>'),
    grafico: SVG_ICON('<path d="M4 20v-9"/><path d="M10 20V4"/><path d="M16 20v-6"/><path d="M3 20h18"/>'),
    personas: SVG_ICON('<circle cx="9" cy="8" r="3.2"/><path d="M3.5 19.5a5.5 5.5 0 0 1 11 0"/><path d="M16 5.6a3.2 3.2 0 0 1 0 5.6"/><path d="M17 14.2a5.5 5.5 0 0 1 3.5 5.3"/>'),
    libro: SVG_ICON('<path d="M4.5 19.2A2.7 2.7 0 0 1 7.2 16.5h12.3"/><path d="M7.2 3.5h12.3v17H7.2a2.7 2.7 0 0 1-2.7-2.7V6.2a2.7 2.7 0 0 1 2.7-2.7z"/>'),
    /** Tres puntos del disparador del popover de acciones (⋯). */
    puntos: SVG_ICON('<path d="M6 12h.01"/><path d="M12 12h.01"/><path d="M18 12h.01"/>'),
  };

  // `visible`: the container page is active AND this mode is the selected one.
  // `modo`: which half of this component renders ("registrar" | "reportes").
  // The ModoToggle in the filter bar owns the UI and reports the change through
  // `onModoChange`; the state itself lives in the wrapper (NotasMainPage).
  let {
    visible = true,
    modo = "registrar",
    onModoChange = () => {},
  }: {
    visible?: boolean;
    modo?: "registrar" | "reportes";
    onModoChange?: (id: "registrar" | "reportes") => void;
  } = $props();

  // Report mode is read-only: it renders the report and never writes grades.
  // Both halves keep their OWN filter state (repSelected*), so switching modes
  // restores exactly what each one had selected, and the draft typed in
  // "registrar" survives a round trip through the reports.
  let enReporte = $derived(modo === "reportes");

  interface CategoryItem { id: number; nombre: string; activo?: boolean; cualitativo?: boolean; }
  interface Criterio { id: number; orden: number; descripcion: string; puntajeMaximo: number; }
  interface Indicador { id: number; orden: number; descripcion: string; activo: boolean; instrumento?: string; plantillaId?: number; unidadNumero?: number; corteEvaluativoId?: number; criterios: Criterio[]; }
  interface Estudiante { id: number; nombre: string; codigo?: string; gradoId: number; seccionId: number; grado: string; seccion: string; sexo: string; }
  /** `sexo` se copia del estudiante para poder teñir el nombre en la grilla. */
  interface NotaEstudiante { estudianteId: number; estudianteNombre: string; sexo: string; notas: Record<number, number>; }
  /** Primeras 3 letras distribuibles de un indicador (C1, C2, C3) y su peso. */
  interface IndDist { weight: number; c1: Criterio; c2: Criterio; c3: Criterio; }

  const COLORES_UNIDAD_NOTAS = [
    'var(--primary-color)', 'var(--success)', 'var(--warning)', 'var(--danger)',
    'var(--purple, #bf5af2)', 'var(--info)', 'var(--orange, #ff9f0a)',
  ];
  function colorUnidadNotas(n: number): string {
    const idx = ((n - 1) % COLORES_UNIDAD_NOTAS.length + COLORES_UNIDAD_NOTAS.length) % COLORES_UNIDAD_NOTAS.length;
    return COLORES_UNIDAD_NOTAS[idx];
  }

  let anos: CategoryItem[] = $state([]);
  let cortes: CategoryItem[] = $state([]);
  /** Default period name per school year (keyed by year name). */
  let cortesCfg: CorteDefaultPorAno = $state({});
  let colegios: CategoryItem[] = $state([]);
  let asignaturas: CategoryItem[] = $state([]);
  let grados: CategoryItem[] = $state([]);
  let secciones: CategoryItem[] = $state([]);

  let selectedAno = $state(0);
  let showAnoDropdown = $state(localStorage.getItem('stp_show_ano_dropdown') !== 'false');
  /** Desktop grade entry: mouse buttons (default) or typing A/S/F/I. From General. */
  let notasInputMode = $state<'mouse' | 'teclado'>(
    localStorage.getItem('stp_notas_input_mode') === 'teclado' ? 'teclado' : 'mouse'
  );
  let selectedCorte = $state(0);
  let selectedColegio = $state(0);
  let selectedAsignatura = $state(Number(localStorage.getItem('notas-last-asignatura')) || 0);
  let selectedGrado = $state(Number(localStorage.getItem('notas-last-grado')) || 0);
  let selectedSeccion = $state(0);
  let selectedSexo = $state("");
  let searchTerm = $state("");

  let indicadores: Indicador[] = $state([]);

  /**
   * ¿Los ids exentos son de ESTOS indicadores?
   *
   * `idsActivosSeccion` y `indicadores` se llenan por consultas separadas y no
   * llegan en el mismo instante. Cuando se desincronizan (cambio de corte: los ids
   * ya son nuevos pero `indicadores` todavía son los viejos), el `map` de abajo no
   * encuentra coincidencia y apaga TODAS las columnas.
   *
   * Un id que no corresponde a ningún indicador de la lista actual es, por
   * definición, de otra combinación de grado/asignatura/corte: se descarta y se
   * usa el global. Es la diferencia entre "esta sección apagó estos indicadores"
   * (caso válido: la lista tiene todos los ids y algunos faltan) y "estos ids son
   * de otro corte" (basura temporal), que antes se confundían.
   *
   * Se exige que la lista tenga al menos un id conocido: si `indicadores` está
   * vacía no hay nada que validar todavía y `[]` es un estado honesto.
   *
   * Va ANTES de `indicadoresSeccion` a propósito: este lee aquel, y los `$derived`
   * son perezosos pero no hace falta depender de eso.
   */
  let idsActivosValidos = $derived.by(() => {
    if (idsActivosSeccion === null) return null;
    const conocidos = new Set(indicadores.map(i => i.id));
    if (conocidos.size === 0) return idsActivosSeccion;
    const filtrados = idsActivosSeccion.filter(id => conocidos.has(id));
    // Ni uno solo es de otra combinación: toda la lista es basura para esta pantalla.
    return filtrados.length === 0 ? null : filtrados;
  });

  /**
   * Indicadores tal como los ve la SECCION actual: `activo` ya viene resuelto
   * (excepción de la sección si existe, si no el global). Todo el template y los
   * cálculos de notas leen este derivado, así que el cambio por sección es
   * automático en la tabla, los totales, la distribución y el guardado.
   *
   * Lee `idsActivosValidos`, no `idsActivosSeccion` directo: si la lista llegó de
   * otra combinación, se descarta y rija el global.
   */
  let indicadoresSeccion = $derived.by(() => {
    if (idsActivosValidos === null) return indicadores;
    return indicadores.map(i => i.activo === idsActivosValidos.includes(i.id) ? i : { ...i, activo: idsActivosValidos.includes(i.id) });
  });

  let estudiantes: Estudiante[] = $state([]);
  let notas: NotaEstudiante[] = $state([]);
  let gradeConfigs: { id: string; nombre: string; color: string; minimo: number }[] = $state([]);
  let multiplicadores: { id: string; multiplicador: number }[] = $state([]);

  let loading = $state(false);
  let saving = $state(false);
  let highlightColor = $state(localStorage.getItem('student-highlight-color') || 'var(--success)');

  let showDeleteModal = $state(false);
  let deleteMode: 'all' | 'student' | 'indicator' = $state('all');
  let deleteStudentId = $state(0);
  let deleteIndicatorId = $state(0);
  let deleting = $state(false);

  let showDistribuirModal = $state(false);

  // ── Comparación con cortes previos (solo lectura, dentro del modal de distribuir) ──
  // Global: al activarlo se añade una columna por cada corte anterior, en la misma fila.
  let mostrarComparacion = $state(true);
  let comparacionCortes = $state<Record<number, Record<number, number | null>>>({});
  let cargandoComparacion = $state(false);

  /** Cortes anteriores al seleccionado, en orden de creación (id ascendente). */
  let cortesPrecios = $derived.by(() => {
    const ordenados = [...cortes].sort((a, b) => a.id - b.id);
    const idx = ordenados.findIndex(c => c.id === selectedCorte);
    return idx <= 0 ? [] : ordenados.slice(0, idx);
  });

  function colorPctAnterior(pct: number | null): string {
    if (pct === null) return 'var(--text-muted)';
    return getGradeColor(getGradeFromScore(pct)?.id || '');
  }

  /** Etiqueta corta para la cabecera de columna: "1er corte evaluativo" -> "1er". */
  function nombreCortoCorte(nombre: string): string {
    const n = nombre.trim();
    const m = n.match(/^(\S+)\s+corte\b/i) || n.match(/^corte\s+(\S+)/i);
    return m ? m[1] : n;
  }

  let corteActualNombre = $derived(cortes.find(c => c.id === selectedCorte)?.nombre || t('notas.filtro.corteActual'));

  /**
   * Chips de contexto de los headers de los modales (Distribuir, Instrumentos):
   * corte, colegio, grado, sección y asignatura. Además de informar, en el
   * modal de Distribuir cada chip es un `SelectChip` que abre su lista para
   * cambiar el filtro sin cerrar el modal — así se reparte la misma nota en
   * varias combinaciones seguidas. El ícono es SVG inline (nada de emojis) y el
   * color de acento sale de los tokens del design system.
   */
  let contextoChips = $derived([
    {
      clave: 'corte', icon: ICONO.calendario, color: 'var(--purple, #bf5af2)', titulo: t('notas.chip.corte'),
      label: cortes.find(c => c.id === selectedCorte)?.nombre || '',
      value: selectedCorte,
      // Un corte finalizado se ve en la lista pero no se puede elegir: la UI
      // de ese corte es de solo lectura, así que repartir ahí no haría nada.
      opciones: cortes.map(c => ({
        value: c.id,
        label: c.nombre,
        disabled: corteCerrado(c.nombre),
        sub: corteCerrado(c.nombre) ? t('notas.finalizado.cerradoTag') : undefined,
      })),
    },
    {
      clave: 'colegio', icon: ICONO.colegio, color: 'var(--success)', titulo: t('notas.chip.colegio'),
      label: colegios.find(c => c.id === selectedColegio)?.nombre || '',
      value: selectedColegio,
      opciones: colegios.map(c => ({ value: c.id, label: c.nombre })),
    },
    {
      clave: 'grado', icon: ICONO.grafico, color: 'var(--warning)', titulo: t('notas.chip.grado'),
      label: grados.find(g => g.id === selectedGrado)?.nombre || '',
      value: selectedGrado,
      opciones: grados.map(g => ({ value: g.id, label: g.nombre })),
    },
    {
      clave: 'seccion', icon: ICONO.personas, color: 'var(--primary-color)', titulo: t('notas.chip.seccion'),
      label: secciones.find(s => s.id === selectedSeccion)?.nombre || '',
      value: selectedSeccion,
      opciones: secciones.map(s => ({ value: s.id, label: s.nombre })),
    },
    {
      clave: 'asignatura', icon: ICONO.libro, color: 'var(--info)', titulo: t('notas.chip.asignatura'),
      label: asignaturas.find(a => a.id === selectedAsignatura)?.nombre || '',
      value: selectedAsignatura,
      opciones: asignaturas.map(a => ({ value: a.id, label: a.nombre })),
    },
  ]);

  /** Descarta los objetivos del modal y sus temporizadores de validación. */
  function limpiarObjetivosDistribuir() {
    for (const timer of objetivoTimers.values()) clearTimeout(timer);
    objetivoTimers.clear();
    distribuirTargets = {};
    distribuirErrores = {};
  }

  /**
   * Cambia un filtro desde los chips del modal de Distribuir. Los objetivos ya
   * escritos se descartan porque están indexados por `estudianteId` y
   * pertenecen a la combinación que se acaba de dejar.
   *
   * El grado pasa por `cambiarGrado()`: es la única forma de invalidar la
   * sección en el mismo gesto y evitar la carga intermedia con el par
   * grado/sección incoherente.
   */
  function cambiarFiltroDesdeChip(clave: string, v: string | number | null) {
    const n = Number(v);
    if (!Number.isFinite(n) || n <= 0) return;
    if (clave === 'corte' && n === selectedCorte) return;
    if (clave === 'colegio' && n === selectedColegio) return;
    if (clave === 'grado' && n === selectedGrado) return;
    if (clave === 'seccion' && n === selectedSeccion) return;
    if (clave === 'asignatura' && n === selectedAsignatura) return;
    // Doble guardia: el ítem ya llega deshabilitado, pero un corte finalizado
    // nunca debe convertirse en el destino del reparto.
    if (clave === 'corte') {
      const nombre = cortes.find(c => c.id === n)?.nombre || '';
      if (nombre && corteCerrado(nombre)) { avisarCorteCerrado(nombre); return; }
    }
    limpiarObjetivosDistribuir();
    switch (clave) {
      case 'corte': selectCorte(n); break;
      case 'colegio': selectedColegio = n; break;
      case 'grado': cambiarGrado(n); break;
      case 'seccion': selectedSeccion = n; break;
      case 'asignatura':
        selectedAsignatura = n;
        localStorage.setItem('notas-last-asignatura', String(n));
        break;
    }
  }

  /** Aviso de corte cerrado: se ve en la lista, pero hay que reabrirlo antes. */
  function avisarCorteCerrado(nombre: string) {
    void bridge.emit('show-toast', { message: t('notas.dist.corteCerrado', { corte: nombre }), type: 'warning' });
  }

  /**
   * Every school year has its own default corte, synced in `app_settings`.
   * On load (or when the configured name is gone) fall back to the active
   * corte, matching the historical behavior.
   */
  function applyTermForYear(yearId: number, list: CategoryItem[] = cortes) {
    // A year without a configured default starts on the FIRST period.
    const fallback = list.length > 0 ? list[0].id : 0;
    const anioNombre = anos.find(a => a.id === yearId)?.nombre || '';
    selectedCorte = corteDefaultDeAno(list, cortesCfg, anioNombre, fallback);
  }

  /**
   * Single entry point for every corte selector: filter bar and modal chips.
   * The choice is the year's synced default (single source of truth).
   *
   * The write is debounced: switching A→B→C quickly used to fire one
   * `set_corte_default_ano` per click, and the resulting `cortes-ano-updated`
   * reads raced each other and made the selector bounce between periods for a
   * few seconds. Now only the last choice is persisted.
   */
  function selectCorte(corteId: number) {
    selectedCorte = corteId;
    programarGuardarCorteDefault(selectedAno, corteId);
  }

  let corteDefaultTimer: ReturnType<typeof setTimeout> | null = null;
  let corteDefaultPendiente: { yearId: number; corteId: number } | null = null;

  function programarGuardarCorteDefault(yearId: number, corteId: number) {
    corteDefaultPendiente = { yearId, corteId };
    if (corteDefaultTimer) clearTimeout(corteDefaultTimer);
    corteDefaultTimer = setTimeout(() => {
      corteDefaultTimer = null;
      const pendiente = corteDefaultPendiente;
      corteDefaultPendiente = null;
      if (pendiente) void guardarCorteDefault(pendiente.yearId, pendiente.corteId);
    }, 350);
  }

  /** Persists the chosen corte as the default of the year (synced). */
  async function guardarCorteDefault(yearId: number, corteId: number) {
    const anio = anos.find(a => a.id === yearId);
    const corte = cortes.find(c => c.id === corteId);
    if (!anio || !corte) return;
    if ((cortesCfg[anio.nombre] || '').trim() === corte.nombre.trim()) return;
    // Optimistic local update so the selectors and chips reflect it at once.
    cortesCfg = { ...cortesCfg, [anio.nombre]: corte.nombre };
    try {
      await bridge.invoke("set_corte_default_ano", { nombre: anio.nombre, corte: corte.nombre });
      // Do NOT call onDataChange here. The default corte is a view preference:
      // forcing an immediate D1 sync + instant Drive backup on every selector
      // change was the erratic behavior users saw. The row is written to
      // app_settings and will be pushed by the next natural sync (the push
      // collects rows with updated_at > last_push_sync).
      await bridge.emit("cortes-ano-updated");
    } catch (e) {
      console.error("[Notas] No se pudo guardar el corte predeterminado:", e);
      await bridge.emit("show-toast", { message: t('cfg.anio.cortes.error', { e: String(e) }), type: 'error' });
    }
  }

  /**
   * Carga la nota final (%) de cada estudiante en los cortes anteriores al actual.
   * Usa `get_pcts_por_corte`, que es SOLO LECTURA: no siembra indicadores ni
   * configuración (a diferencia de `get_evaluation_config`, que sí lo hace).
   */
  async function cargarComparacionCortes() {
    const previas = cortesPrecios;
    comparacionCortes = {};
    if (previas.length === 0 || selectedGrado === 0) return;
    cargandoComparacion = true;
    try {
      const filas = await bridge.invoke<{ corteId: number; estudianteId: number; pct: number }[]>(
        'get_pcts_por_corte',
        {
          gradoId: selectedGrado,
          seccionId: selectedSeccion,
          asignaturaId: selectedAsignatura,
          cortesIds: previas.map(c => c.id),
        }
      );
      const mapa: Record<number, Record<number, number | null>> = {};
      for (const c of previas) mapa[c.id] = {};
      for (const f of filas) {
        if (!mapa[f.corteId]) mapa[f.corteId] = {};
        mapa[f.corteId][f.estudianteId] = f.pct;
      }
      comparacionCortes = mapa;
    } catch (e) {
      console.error('[Comparación cortes] Error cargando cortes anteriores:', e);
      await bridge.emit('show-toast', { message: t('notas.dist.errorPrevias', { msg: e instanceof Error ? e.message : String(e) }), type: 'error' });
    } finally { cargandoComparacion = false; }
  }

  // El histórico se carga al activar la comparación (perezoso), no al abrir el modal
  $effect(() => {
    if (!showDistribuirModal || !mostrarComparacion) return;
    untrack(() => void cargarComparacionCortes());
  });

  // ── Instrumentos de evaluación ──
  let showInstrumentosModal = $state(false);
  let generatingPdf = $state(false);

  let cargandoPlantillas = $state(false);

  // Plantillas del CONSTRUCTOR VISUAL (Configuración → 🧩 Plantillas).
  // Viven en la BD sincronizada: generan el PDF sin depender de archivos sueltos
  // (en Android no hay carpeta Plantillas editable).
  let plantillasBD = $state<InstrumentoPlantilla[]>([]);

  /** Subject currently filtered on screen (its NAME, as stored in templates). */
  const asignaturaActual = $derived(asignaturas.find(a => a.id === selectedAsignatura)?.nombre || '');

  interface PlantillaResuelta { id: number; nombre: string; tipo: string; def: PlantillaDefinicion; }

  /** Saved templates that apply to the current subject (general ones included). */
  const plantillasAsignatura = $derived<PlantillaResuelta[]>(
    plantillasBD
      .filter(p => templateFitsSubject(subjectDePlantilla(p), asignaturaActual))
      .map(p => ({ id: p.id, nombre: p.nombre, tipo: p.tipo, def: parseDefinicion(p.definicion) })),
  );

  /** Read-only built-in presets for the current subject. */
  const presetsAsignatura = $derived(presetsForSubject(asignaturaActual));

  /**
   * Presets y plantillas de la asignatura en el ORDEN que definió el usuario en
   * Configuración → Plantillas (`lib/instrumentOrder.svelte.ts`). Se ordena la
   * lista COMBINADA, no cada una por separado: así una plantilla propia puede
   * quedar por encima de un preset, que es justo lo que se configura allí.
   */
  const candidatasOrdenadas = $derived.by((): PlantillaResuelta[] => {
    const items = [
      ...presetsAsignatura.map(p => ({ clave: clavePreset(p.id), item: p as PlantillaResuelta })),
      ...plantillasAsignatura.map(p => ({ clave: clavePlantilla(p.nombre), item: p })),
    ];
    // `aplicarOrden` lee el orden guardado; la llamada va dentro del `$derived`
    // para que el selector se actualice si se reordena en otra pantalla.
    return aplicarOrden(items, x => x.clave).map(x => x.item);
  });

  /**
   * Plantilla resuelta de UN indicador:
   *   - id positivo  → plantilla guardada de la BD;
   *   - id < AUTO    → preset de la app (id negativo);
   *   - sin asignar  → la PRIMERA del orden configurado.
   *
   * Antes se ADIVINABA el instrumento (la única candidata de la asignatura o
   * la primera cuyo `tipo` coincidiera con el del indicador), así que aparecía
   * uno que el maestro no había elegido y cambiaba solo al crear otra
   * plantilla. Ahora el orden de Configuración → Plantillas manda: el primero
   * de la lista es el que se usa por defecto.
   */
  function plantillaDeIndicador(ind: Indicador): PlantillaResuelta | null {
    const id = ind.plantillaId ?? INDICADOR_PLANTILLA_AUTO;
    if (id > 0) {
      const p = plantillasBD.find(x => x.id === id);
      if (p) return { id: p.id, nombre: p.nombre, tipo: p.tipo, def: parseDefinicion(p.definicion) };
    } else if (id < INDICADOR_PLANTILLA_AUTO) {
      // El mismo preset, en el idioma del documento de ESTA asignatura.
      const p = presetById(id, asignaturaActual);
      if (p) return { id: p.id, nombre: p.nombre, tipo: p.tipo, def: p.def };
    }
    // Sin asignación explícita (o la plantilla asignada ya no existe).
    return candidatasOrdenadas[0] ?? null;
  }

  /**
   * Opciones del selector por indicador: presets y plantillas en el orden
   * configurado. Una asignación fuera de la asignatura se añade al final para
   * que el control nunca quede en blanco.
   */
  function opcionesPlantilla(ind: Indicador): { id: string | number; nombre: string }[] {
    const lista: { id: string | number; nombre: string }[] = candidatasOrdenadas.map(p => ({ id: p.id, nombre: p.nombre }));
    const sel = ind.plantillaId ?? INDICADOR_PLANTILLA_AUTO;
    if (sel !== INDICADOR_PLANTILLA_AUTO && !lista.some(o => String(o.id) === String(sel))) {
      const pl = plantillaDeIndicador(ind);
      // `plantillaDeIndicador` cae en la primera del orden si la asignada ya no
      // existe; en ese caso no se duplica, porque ya está en la lista.
      if (pl && !lista.some(o => String(o.id) === String(pl.id))) {
        lista.push({ id: pl.id, nombre: pl.nombre });
      }
    }
    return lista;
  }

  /**
   * Valor que muestra el selector de un indicador. Sin asignación (o si la
   * plantilla asignada desapareció) cae en la PRIMERA opción del orden, no en
   * una opción vacía: lo que se ve es lo que se va a imprimir.
   */
  function valorPlantillaIndicador(ind: Indicador): string {
    const sel = ind.plantillaId ?? INDICADOR_PLANTILLA_AUTO;
    if (sel !== INDICADOR_PLANTILLA_AUTO && opcionesPlantilla(ind).some(o => String(o.id) === String(sel))) {
      return String(sel);
    }
    return candidatasOrdenadas[0] ? String(candidatasOrdenadas[0].id) : '';
  }

  /** El usuario cambia la plantilla de UN indicador: persiste YA en la BD. */
  async function elegirPlantillaInd(ind: Indicador, valor: string) {
    const id = valor ? parseInt(valor, 10) : null;
    try {
      await bridge.invoke('set_indicador_plantilla', { id: ind.id, plantillaId: id });
      ind.plantillaId = id ?? undefined;
      onDataChange('indicador', {} as any);
      await bridge.emit('show-toast', {
        message: id ? t('notas.inst.asignado') : t('notas.inst.autoOk'),
        type: 'success',
      });
    } catch (e) {
      console.error('[Instrumentos] set_indicador_plantilla:', e);
      await bridge.emit('show-toast', { message: t('notas.inst.noGuardado', { msg: String(e) }), type: 'error' });
    }
  }

  async function recargarPlantillas() {
    cargandoPlantillas = true;
    try {
      try {
        plantillasBD = await listarInstrumentoPlantillas({
          propietario: (getCurrentEmail() ?? '').trim().toLowerCase(),
        });
      } catch (e) { console.error('[Instrumentos] plantillas BD:', e); }
    } finally { cargandoPlantillas = false; }
  }

  // Al abrir el modal: cargar lista de plantillas de la carpeta fija
  $effect(() => {
    if (showInstrumentosModal) void recargarPlantillas();
  });

  let distribuirTargets: Record<number, string> = $state({});
  /** Students whose typed target was below the lowest reachable percentage. */
  let distribuirErrores: Record<number, boolean> = $state({});
  let distribuirOverwrite = $state(true);
  /** true (por defecto) = C1, C2 y C3 se distribuyen. false = C3 queda fijo en AA. */
  let distribuirC3 = $state(true);
  let distribuirInputs = new Map<number, HTMLInputElement>();

  /**
   * `notas.dist.*` labels carry a decorative glyph; the UI uses SVG icons only,
   * so the emoji is stripped at the call site and never in the locales.
   */
  const EMOJI_RE = /[\u{1F000}-\u{1FAFF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}\u{2300}-\u{23FF}\u{21BB}\u{21EA}\u{FE0F}\u{200D}]/gu;
  function stripEmoji(text: string): string {
    return text.replace(EMOJI_RE, '').replace(/[ \t]{2,}/g, ' ').trim();
  }

  /** Footer counter of the Android sheet: how many students have a target set. */
  let distTargetCount = $derived(
    Object.values(distribuirTargets).filter((v) => (v ?? '').trim() !== '').length
  );

  function regDistInput(node: HTMLInputElement, id: number) {
    distribuirInputs.set(id, node);
    // Android: the soft keyboard covers the lower third of the sheet, so the
    // focused row is centered inside the scroller to keep what is typed and its
    // result on screen at the same time. Desktop keeps its own scroll behavior.
    const centerRow = () => {
      if (repIsAndroidMobile) node.scrollIntoView({ block: 'center', behavior: 'smooth' });
    };
    node.addEventListener('focus', centerRow);
    return { destroy() { distribuirInputs.delete(id); node.removeEventListener('focus', centerRow); } };
  }

  let isMobile = $state(false);
  const isAndroid = /Android/i.test(navigator.userAgent);
  const isWindows = /Windows/i.test(navigator.userAgent);
  const isAndroidMobile = $derived(isAndroid || (isMobile && !isWindows));
  let currentStudentIdx = $state(0);
  let showStudentList = $state(false);

  // Cerrar modales con Escape / back de Android
  $effect(() => {
    if (isMobile && showStudentList) {
      return registerBackHandler(() => { showStudentList = false; return true; });
    }
  });
  $effect(() => {
    if (showDistribuirModal) {
      return registerBackHandler(() => { showDistribuirModal = false; return true; });
    }
  });
  $effect(() => {
    if (showInstrumentosModal) {
      return registerBackHandler(() => { showInstrumentosModal = false; return true; });
    }
  });
  $effect(() => {
    if (showDeleteModal) {
      return registerBackHandler(() => { showDeleteModal = false; return true; });
    }
  });

  let notasScrollRef = $state<HTMLDivElement | null>(null);
  let notasScrollHeight = $state('');
  function updateNotasScrollHeight() {
    if (!isAndroid || !notasScrollRef) return;
    const rect = notasScrollRef.getBoundingClientRect();
    const vh = window.visualViewport?.height ?? window.innerHeight;
    const h = Math.max(100, Math.floor(vh - rect.top - 10));
    if (notasScrollHeight !== h + 'px') notasScrollHeight = h + 'px';
  }
  $effect(() => {
    if (isAndroid && isMobile && !loading && estudiantes.length > 0 && notasScrollRef) {
      const raf = requestAnimationFrame(updateNotasScrollHeight);
      const t1 = setTimeout(updateNotasScrollHeight, 60);
      const t2 = setTimeout(updateNotasScrollHeight, 300);
      return () => { cancelAnimationFrame(raf); clearTimeout(t1); clearTimeout(t2); };
    }
  });
  $effect(() => {
    const idx = currentStudentIdx;
    if (isAndroid && notasScrollRef) notasScrollRef.scrollTop = 0;
  });

  let history: Record<string, string>[] = $state([]);
  let redoStack: Record<string, string>[] = $state([]);

  /**
   * Celda del último paso del historial (`est-crit`). Sirve para COALESCER:
   * mientras el usuario siga editando la MISMA celda, no se apila un snapshot
   * por pulsación/commit — se conserva el estado previo a toda la edición, así
   * un solo «deshacer» limpia el input completo en vez de borrarlo letra por
   * letra. Al cambiar de celda (o al deshacer/rehacer) se reinicia.
   */
  let claveUltimoPaso: string | null = null;

  let refreshTrigger = $state(0);

  let notasCualitativas: Record<string, string> = $state({});

  /** Estado que coincide con lo guardado en la BD (se actualiza al cargar y al guardar). */
  let savedBaseline: Record<string, string> = $state({});

  /** Compara dos mapas de notas ignorando el orden y las claves vacías. */
  function notasIguales(a: Record<string, string>, b: Record<string, string>): boolean {
    const sinVacias = (m: Record<string, string>) => {
      const out: Record<string, string> = {};
      for (const k in m) { if (m[k]) out[k] = m[k]; }
      return out;
    };
    const ca = sinVacias(a);
    const cb = sinVacias(b);
    const ka = Object.keys(ca);
    if (ka.length !== Object.keys(cb).length) return false;
    return ka.every(k => ca[k] === cb[k]);
  }

  /**
   * Derivado: hay cambios SOLO si el estado actual difiere del guardado. Así
   * Guardar se deshabilita solo cuando se deshace un cambio o cuando se borra
   * lo que se había escrito en un input.
   */
  let hasUnsavedChanges = $derived.by(() => !notasIguales(notasCualitativas, savedBaseline));
  /** Cuántas notas difieren de la BD: alimenta el subtítulo del botón Guardar. */
  let cambiosPendientes = $derived.by(() => {
    let n = 0;
    for (const k in notasCualitativas) {
      if ((notasCualitativas[k] ?? '') !== (savedBaseline[k] ?? '')) n++;
    }
    for (const k in savedBaseline) {
      if (!(k in notasCualitativas)) n++;
    }
    return n;
  });

  let inputsRef = new Map<string, HTMLInputElement>();
  let cellSnapshot: Record<string, string> | null = null;

  // ── Popover de acciones (Instrumentos / Eliminar / Distribuir) ──
  // La barra de acciones quedaba muy apretada en horizontal, así que las tres
  // acciones de infrequently se agruparon tras un único botón. Sigue el mismo
  // patrón que el popover de indicador/criterio: anclaje por coordenadas del
  // botón, cierre al pulsar fuera, Escape, resize y back de Android.
  let popAcciones = $state<{ x: number; y: number; arriba: boolean } | null>(null);
  let popAccionesPanelEl = $state<HTMLDivElement | null>(null);
  let popAccionesBtn = $state<HTMLElement | null>(null);

  /** Se pone a true si el pointerdown ya cerró el popover, para que el click
   *  que viene después (el del propio botón) no lo vuelva a abrir. */
  let cerradoPorEsteClick = false;

  function togglePopAcciones() {
    if (cerradoPorEsteClick) { cerradoPorEsteClick = false; return; }
    if (popAcciones) { cerrarPopAcciones(); return; }
    const r = popAccionesBtn?.getBoundingClientRect();
    if (!r) { console.warn('[Acciones] botón sin referencia; no se puede anclar el popover'); return; }
    // Si no cabe abajo (p. ej. barra pegada al borde inferior), abre hacia arriba.
    const altoEstimado = 190;
    const abreArriba = r.bottom + altoEstimado > window.innerHeight && r.top > altoEstimado;
    popAcciones = {
      x: Math.max(8, Math.min(Math.round(r.left), window.innerWidth - 250)),
      y: Math.round(abreArriba ? r.top - altoEstimado - 4 : r.bottom + 4),
      arriba: abreArriba,
    };
  }

  function cerrarPopAcciones() {
    popAcciones = null;
  }

  /** Ejecuta una acción del popover y lo cierra. */
  function accionPop(fn: () => void) {
    cerrarPopAcciones();
    fn();
  }

  $effect(() => {
    if (!popAcciones) return;
    const onPointerDown = (ev: PointerEvent) => {
      // `nodo` y no `t`: el nombre `t` taparía la función de traducción `t()`
      // importada en este componente (ver AGENTS.md, trampas del i18n).
      const nodo = ev.target as Node | null;
      // Clic sobre el propio disparador: no cerrar aquí, lo hace su onclick.
      if (nodo && popAccionesBtn?.contains(nodo)) return;
      if (nodo && popAccionesPanelEl?.contains(nodo)) return;
      cerradoPorEsteClick = true;
      cerrarPopAcciones();
      // Se libera tras el click para no swallow-ear el siguiente clic real.
      setTimeout(() => { cerradoPorEsteClick = false; }, 0);
    };
    const onKey = (ev: KeyboardEvent) => { if (ev.key === 'Escape') cerrarPopAcciones(); };
    window.addEventListener('pointerdown', onPointerDown, true);
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', cerrarPopAcciones);
    return () => {
      window.removeEventListener('pointerdown', onPointerDown, true);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', cerrarPopAcciones);
    };
  });

  $effect(() => {
    if (!popAcciones) return;
    return registerBackHandler(() => { cerrarPopAcciones(); return true; });
  });

  // ── Popovers de indicador y criterio (clic en la cabecera) ──
  type PopoverTipo = 'indicador' | 'criterio';
  interface PopoverAbierto {
    tipo: PopoverTipo;
    indicadorId: number;
    criterioId: number;
    /** 'menu' = opciones del indicador; 'elegir' = selector de a quién desplazar. */
    modo: 'menu' | 'elegir';
    x: number;
    y: number;
    ancho: number;
  }
  let popover = $state<PopoverAbierto | null>(null);
  /** Elemento que abrió el popover y el panel, para no cerrarlo al pulsarlos. */
  let popoverTriggerEl = $state<HTMLElement | null>(null);
  let popoverPanelEl = $state<HTMLDivElement | null>(null);
  /** Cuando está activo, la nota masiva solo rellena celdas vacías. */
  let aplicarSoloVacias = $state(false);
  let procesandoAccion = $state(false);

  function abrirPopover(tipo: PopoverTipo, indId: number, critId: number, e: MouseEvent) {
    e.stopPropagation();
    e.preventDefault();
    const el = e.currentTarget as HTMLElement | null;
    const r = el?.getBoundingClientRect();
    if (popover && popover.tipo === tipo && popover.indicadorId === indId && popover.criterioId === critId) {
      popover = null;
      return;
    }
    popoverTriggerEl = el;
    popover = {
      tipo, indicadorId: indId, criterioId: critId, modo: 'menu',
      x: r ? Math.round(r.left) : 0,
      y: r ? Math.round(r.bottom + 4) : 0,
      ancho: r ? Math.round(r.width) : 80
    };
  }

  function cerrarPopover() {
    popover = null;
    popoverTriggerEl = null;
  }

  // Cierra al pulsar fuera, en pointerdown para no bloquear el clic siguiente:
  // así se pasa de una cabecera a otra con un solo clic.
  $effect(() => {
    if (!popover) return;
    const onPointerDown = (ev: PointerEvent) => {
      // `nodo` y no `t`: ver la nota en el handler equivalente de arriba.
      const nodo = ev.target as Node | null;
      if (nodo && (popoverPanelEl?.contains(nodo) || popoverTriggerEl?.contains(nodo))) return;
      cerrarPopover();
    };
    const onKey = (ev: KeyboardEvent) => { if (ev.key === 'Escape') cerrarPopover(); };
    window.addEventListener('pointerdown', onPointerDown, true);
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', cerrarPopover);
    return () => {
      window.removeEventListener('pointerdown', onPointerDown, true);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', cerrarPopover);
    };
  });

  $effect(() => {
    if (!popover) return;
    return registerBackHandler(() => { cerrarPopover(); return true; });
  });

  /**
   * Reencuadre del popover al viewport.
   *
   * `abrirPopover` lo ancla con las coordenadas del disparador, pero cerca del
   * borde derecho/inferior el panel se saldría de la pantalla (peor aún en un
   * teléfono). El panel está portalado a `<body>`, así que se mide ya renderizado
   * y se mete dentro del viewport: si no entra por abajo, se sube por ENCIMA del
   * disparador. El guard `nx/ny !== x/y` evita el bucle (al recolocar, el rect ya
   * cae dentro y no se vuelve a escribir).
   */
  $effect(() => {
    if (!popover || !popoverPanelEl) return;
    const rect = popoverPanelEl.getBoundingClientRect();
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    const margen = 8;
    let nx = popover.x;
    let ny = popover.y;
    if (rect.right > vw - margen) nx = Math.max(margen, Math.round(vw - rect.width - margen));
    if (rect.bottom > vh - margen) {
      const tr = popoverTriggerEl?.getBoundingClientRect();
      const arriba = tr ? Math.round(tr.top - rect.height - 4) : 0;
      ny = arriba >= margen ? arriba : Math.max(margen, Math.round(vh - rect.height - margen));
    }
    if (nx !== popover.x || ny !== popover.y) {
      popover = { ...popover, x: nx, y: ny };
    }
  });

  /** Indicador/criterio sobre el que está abierto el popover. */
  function popoverIndicador() {
    if (!popover) return null;
    return indicadoresSeccion.find(i => i.id === popover!.indicadorId) || null;
  }
  function popoverCriterio() {
    if (!popover) return null;
    const ind = popoverIndicador();
    return ind ? (ind.criterios.find(c => c.id === popover!.criterioId) || null) : null;
  }

  /**
   * Máximo de indicadores que pueden estar ACTIVOS a la vez. Al superarlo se
   * pide elegir a cuál desactivar (intercambio), nunca se borra nada.
   */
  const MAX_INDICADORES_ACTIVOS = 5;
  /** Regla de la evaluación: 5 indicadores activos × 20 pts = 100 pts. */
  const MAX_PTS_POR_INDICADOR = 20;

  /** Suma de puntos de los criterios de un indicador. */
  function puntosDeIndicador(ind: Indicador): number {
    return ind.criterios.reduce((s, c) => s + (c.puntajeMaximo || 0), 0);
  }

  /** Estudiantes con al menos una nota en los criterios de este indicador. */
  function estudiantesConNota(ind: Indicador): number {
    return notas.filter(n => ind.criterios.some(c => notasCualitativas[`${n.estudianteId}-${c.id}`])).length;
  }

  /** Marcar el indicador como activo/inactivo **en esta sección** (no afecta a las demás). */
  async function alternarActivoIndicador(ind: Indicador) {
    const activoEnSeccion = idsActivos.includes(ind.id);
    if (!activoEnSeccion && activeIndicadores.length >= MAX_INDICADORES_ACTIVOS) {
      // Ya está el cupo: en vez de activar y pasarse del límite, se pregunta
      // qué indicador activo se desactiva a cambio. El popover se transforma
      // en el selector en el mismo sitio.
      if (popover) popover = { ...popover, modo: 'elegir' };
      return;
    }
    aplicarActivo(ind, !activoEnSeccion);
  }

  /** Ejecuta el cambio de estado (con confirmación) o el intercambio completo. */
  async function aplicarActivo(ind: Indicador, nuevoEstado: boolean) {
    if (nuevoEstado) {
      const pts = puntosDeIndicador(ind);
      if (!isQualitative && pts > MAX_PTS_POR_INDICADOR) {
        await bridge.emit("show-toast", {
          message: t('notas.activo.excesoPts', { n: ind.orden, pts, max: MAX_PTS_POR_INDICADOR }),
          type: 'error'
        });
        return;
      }
    }
    cerrarPopover();
    const nombreSeccion = secciones.find(s => s.id === selectedSeccion)?.nombre || t('notas.alcanceSeccion');
    const ok = await bridge.dialog.ask(
      nuevoEstado
        ? t('notas.activo.sumarMsg', { n: ind.orden, seccion: nombreSeccion })
        : t('notas.activo.noSumarMsg', { n: ind.orden, seccion: nombreSeccion }),
      {
        title: nuevoEstado ? t('notas.activo.activarTitulo') : t('notas.activo.desactivarTitulo'),
        kind: 'info',
        okLabel: nuevoEstado ? t('notas.activo.activarBtn') : t('notas.activo.desactivarBtn'),
        cancelLabel: t('comun.cancelar'),
      }
    );
    if (!ok) return;
    procesandoAccion = true;
    try {
      await bridge.invoke('set_indicador_colegio_seccion_activo', { colegioId: selectedColegio, seccionId: selectedSeccion, indicadorId: ind.id, activo: nuevoEstado });
      await cargarActivosDeSeccion(selectedSeccion);
      await bridge.emit("show-toast", { message: t('notas.activo.exito', { n: ind.orden, estado: nuevoEstado ? t('notas.activo.exitoSuma') : t('notas.activo.exitoNoSuma'), seccion: nombreSeccion }), type: 'success' });
      bridge.emit("indicadores-updated");
    } catch (e) {
      await bridge.emit("show-toast", { message: t('notas.errorGenerico', { msg: String(e) }), type: "error" });
    } finally { procesandoAccion = false; }
  }

  /** Vuelve a que esta sección use los indicadores globales por defecto. */
  async function restablecerActivosSeccion() {
    const n = seccionTieneExcepciones ? activeIndicadores.length : 0;
    const ok = await bridge.dialog.ask(
      t('notas.reestablecer.msg', { n }),
      {
        title: t('notas.reestablecer.titulo'), kind: 'info',
        okLabel: t('notas.reestablecer.btn'), cancelLabel: t('comun.cancelar'),
      }
    );
    if (!ok) return;
    procesandoAccion = true;
    try {
      const borradas = await bridge.invoke<number>('reset_indicadores_colegio_seccion', {
        colegioId: selectedColegio,
        seccionId: selectedSeccion,
        gradoId: selectedGrado,
        asignaturaId: selectedAsignatura,
        corteEvaluativoId: selectedCorte
      });

      await cargarActivosDeSeccion(selectedSeccion);
      await bridge.emit("show-toast", { message: t('notas.reestablecer.exito', { n: borradas }), type: 'success' });
      bridge.emit("indicadores-updated");
    } catch (e) {
      await bridge.emit("show-toast", { message: t('notas.errorGenerico', { msg: String(e) }), type: "error" });
    } finally { procesandoAccion = false; }
  }

  /**
   * Intercambio: activa el indicador elegido y desactiva otro que ya estaba
   * activo. NUNCA se borra nada — el indicador que sale conserva sus notas y
   * sus criterios, solo deja de sumar al total.
   */
  async function intercambiarActivo(nuevo: Indicador, saliente: Indicador) {
    const ptsNuevo = puntosDeIndicador(nuevo);
    if (!isQualitative && ptsNuevo > MAX_PTS_POR_INDICADOR) {
      cerrarPopover();
      await bridge.emit("show-toast", {
        message: t('notas.intercambio.excesoPts', { n: nuevo.orden, pts: ptsNuevo, max: MAX_PTS_POR_INDICADOR }),
        type: 'error'
      });
      return;
    }
    cerrarPopover();
    const conNotaSaliente = estudiantesConNota(saliente);
    // IMPORTANTE: el texto es placeholder ({nuevo}, {puntosNuevo}…), NO template
    // literal. Antes estaba como `${...}`/`{...}` mezclado y salía "En esta
    // sección: {nuevo.orden} suma" a la vista del usuario (faltaba el `$`).
    const ok = await bridge.dialog.ask(
      t('notas.intercambio.msg', {
        ordenNuevo: nuevo.orden,
        descNuevo: nuevo.descripcion || '',
        puntosNuevo: isQualitative ? t('notas.intercambio.cualitativo') : `${ptsNuevo} pts`,
        ordenSaliente: saliente.orden,
        descSaliente: saliente.descripcion || '',
        conserva: conNotaSaliente > 0 ? t('notas.intercambio.conserva', { n: conNotaSaliente }) : '',
        max: MAX_INDICADORES_ACTIVOS,
        total: isQualitative ? '' : `${MAX_INDICADORES_ACTIVOS * MAX_PTS_POR_INDICADOR} pts`,
      }),
      {
        title: t('notas.intercambio.titulo'), kind: 'info',
        okLabel: t('notas.intercambio.btn'), cancelLabel: t('comun.cancelar'),
      }
    );
    if (!ok) return;
    procesandoAccion = true;
    try {
      await bridge.invoke('set_indicador_colegio_seccion_activo', { colegioId: selectedColegio, seccionId: selectedSeccion, indicadorId: saliente.id, activo: false });
      await bridge.invoke('set_indicador_colegio_seccion_activo', { colegioId: selectedColegio, seccionId: selectedSeccion, indicadorId: nuevo.id, activo: true });
      await cargarActivosDeSeccion(selectedSeccion);
      await bridge.emit("show-toast", { message: t('notas.intercambio.exito', { nuevo: nuevo.orden, saliente: saliente.orden }), type: 'success' });
      bridge.emit("indicadores-updated");
    } catch (e) {
      await bridge.emit("show-toast", { message: t('notas.intercambio.error', { msg: String(e) }), type: "error" });
    } finally { procesandoAccion = false; }
  }

  /**
   * Vacía las notas de todos los criterios del indicador **en el corte y
   * asignatura actuales**, dejándolas listas para volver a llenar. El indicador
   * y sus criterios NO se borran nunca, y los demás cortes no se tocan.
   */
  async function vaciarNotasIndicador(ind: Indicador) {
    cerrarPopover();
    if (soloLectura) {
      await bridge.emit("show-toast", { message: t('notas.finalizado.bloqueadoAviso'), type: 'warning' });
      return;
    }
    if (selectedCorte <= 0 || selectedAsignatura <= 0) {
      await bridge.emit("show-toast", { message: t('notas.vaciar.previo'), type: 'warning' });
      return;
    }
    const nombreCorte = cortes.find(c => c.id === selectedCorte)?.nombre || t('notas.filtro.corteActual');
    const conNota = notas.filter(n => ind.criterios.some(c => notasCualitativas[`${n.estudianteId}-${c.id}`])).length;
    const ok = await bridge.dialog.ask(
      t('notas.vaciar.msg', {
        criterios: ind.criterios.length,
        orden: ind.orden,
        descripcion: ind.descripcion || '',
        corte: nombreCorte,
        asignatura: asignaturas.find(a => a.id === selectedAsignatura)?.nombre || t('notas.chip.asignatura'),
        estudiantes: conNota,
      }),
      {
        title: t('notas.vaciar.titulo'), kind: 'warning',
        okLabel: t('notas.vaciar.btn'), cancelLabel: t('comun.cancelar'),
      }
    );
    if (!ok) return;
    procesandoAccion = true;
    try {
      const corteId = selectedCorte;
      const asignaturaId = selectedAsignatura;
      const borradas = await bridge.invoke<number>('vaciar_notas_indicador', { id: ind.id, corteId, asignaturaId });
      // Imprescindible: el comando borra en local y deja tombstones, pero SIN
      // esto no se dispara ni el push a D1 ni el respaldo a Drive. Las notas
      // vaciadas volverían del otro dispositivo en el próximo pull.
      onDataChange('nota', { immediate: true });
      await bridge.emit("show-toast", { message: t('notas.vaciar.exito', { orden: ind.orden, n: borradas, corte: nombreCorte }), type: 'success' });
      await recargarIndicadoresYNotas();
    } catch (e) {
      await bridge.emit("show-toast", { message: t('notas.vaciar.error', { msg: String(e) }), type: "error" });
    } finally { procesandoAccion = false; }
  }

  /** Elimina un solo criterio (una columna) con todas sus notas. */
  async function eliminarCriterio(ind: Indicador, crit: Criterio) {
    cerrarPopover();
    if (soloLectura) {
      await bridge.emit("show-toast", { message: t('notas.finalizado.bloqueadoAviso'), type: 'warning' });
      return;
    }
    const conNota = notas.filter(n => notasCualitativas[`${n.estudianteId}-${crit.id}`]).length;
    const ok = await bridge.dialog.ask(
      t('notas.criterio.msg', {
        c: crit.orden,
        i: ind.orden,
        notas: conNota,
        estudiantes: filteredNotas.length,
      }),
      {
        title: t('notas.criterio.titulo'), kind: 'warning',
        okLabel: t('notas.criterio.btn'), cancelLabel: t('comun.cancelar'),
      }
    );
    if (!ok) return;
    procesandoAccion = true;
    try {
      await bridge.invoke('delete_criterio', { id: crit.id });
      // Mismo motivo que en "vaciar notas": sin `onDataChange` el tombstone del
      // criterio y de sus notas queda local, y el criterio reaparece al bajar
      // desde otro dispositivo.
      onDataChange('nota', { immediate: true });
      onDataChange('criterio', { immediate: true });
      await bridge.emit("show-toast", { message: t('notas.criterio.exito', { n: crit.orden }), type: 'success' });
      await recargarIndicadoresYNotas();
    } catch (e) {
      await bridge.emit("show-toast", { message: t('notas.criterio.error', { msg: String(e) }), type: "error" });
    } finally { procesandoAccion = false; }
  }

  /**
   * Aplica una letra a un criterio de todos los estudiantes visibles (el filtro
   * de búsqueda también cuenta). Con `aplicarSoloVacias` solo rellena las
   * celdas vacías. Es un solo paso de historial: se puede deshacer con Ctrl+Z.
   */
  async function aplicarNotaMasiva(ind: Indicador, crit: Criterio, letra: string) {
    if (soloLectura) {
      await bridge.emit("show-toast", { message: t('notas.finalizado.bloqueadoAviso'), type: 'warning' });
      return;
    }
    const soloVacias = aplicarSoloVacias;
    cerrarPopover();
    const destino = notas.filter(n => soloVacias ? !notasCualitativas[`${n.estudianteId}-${crit.id}`] : true);
    if (destino.length === 0) {
      await bridge.emit("show-toast", { message: t('notas.masiva.vacias', { n: crit.orden }), type: 'info' });
      return;
    }
    const ok = await bridge.dialog.ask(
      t('notas.masiva.msg', {
        letra,
        c: crit.orden,
        i: ind.orden,
        n: destino.length,
        alcance: soloVacias ? t('notas.masiva.soloVacias') : t('notas.masiva.sobrescribe'),
      }),
      {
        title: t('notas.masiva.titulo', { letra }), kind: 'info',
        okLabel: t('notas.masiva.btn', { letra }), cancelLabel: t('comun.cancelar'),
      }
    );
    if (!ok) return;
    pushHistory({ ...notasCualitativas });
    for (const n of destino) handleNotaChange(n.estudianteId, crit.id, letra);
    await bridge.emit("show-toast", { message: t('notas.masiva.exito', { letra, n: destino.length, c: crit.orden }), type: 'success' });
  }

  /** Recarga indicadores + notas del filtro actual (tras borrar estructura). */
  async function recargarIndicadoresYNotas() {
    savedBaseline = {};
    history = [];
    redoStack = [];
    claveUltimoPaso = null;
    hasUnsavedRef = false;
    const nuevos = await fetchConfiguracionEvaluacion(true);
    await fetchEstudiantes(nuevos, true);
  }

  let hasUnsavedRef = false;
  let pendingRefreshOnSave = $state(false);
  let nextRefreshSilent = false;
  let loadId = 0;
  /**
   * Último juego de filtros que arrancó una carga (`ano|corte|colegio|
   * asignatura|grado|seccion`). Ver la guarda en `loadNotas`: evita que el mismo
   * par dispare dos cargas y se vea "Cargando" dos veces.
   */
  let ultimaCargaClave = '';
  let isUndoRedoAction = false;

  // Filters ref for async callbacks
  let filtersRef = { ano: 0, corte: 0, colegio: 0, asignatura: 0, grado: 0, seccion: 0, sexo: "" };

  // Derived
  let isQualitative = $derived.by(() => {
    const grado = grados.find(g => g.id === selectedGrado);
    const asignatura = asignaturas.find(a => a.id === selectedAsignatura);
    return (grado?.cualitativo === true) || (asignatura?.cualitativo === true);
  });

  /**
   * 1er y 2do grado son los únicos con `grado.cualitativo = 1` en el catálogo
   * original. Por exigencia del sistema educativo, en esos dos grados NUNCA se
   * puede ingresar la nota AI: el piso es AF. La regla se deriva del GRADO (no
   * de la asignatura) para que se aplique aunque la asignatura no esté marcada
   * como cualitativa.
   */
  let esGradoInicial = $derived(
    grados.find(g => g.id === selectedGrado)?.cualitativo === true
  );

  /** Letras que se pueden INGRESAR (teclado, mouse, pegado, reparto, notas masivas). */
  let allowedQualitativeGrades = $derived(
    esGradoInicial || isQualitative
      ? ['AA', 'AS', 'AF']
      : ['AA', 'AS', 'AF', 'AI']
  );

  /** Guardia única para TODAS las vías de ingreso de notas. */
  function notaEsPermitida(value: string): boolean {
    const v = (value || '').trim().toUpperCase();
    return v === '' || allowedQualitativeGrades.includes(v);
  }

  // ── Finalización de corte (notas en solo lectura) ─────────────────────────
  //
  // Cerrar un corte es una decisión PEDAGÓGICA, no un borrado: las notas siguen
  // en la base y en la nube, pero la UI deja de aceptar cambios para que un
  // clic accidental no altere un corte ya entregado.
  //
  // DÓNDE VIVE EL ESTADO: `app_settings`, nunca una columna nueva de
  // `corte_evaluativo`. Esa tabla viaja por el protocolo con columnas fijas
  // (`id,nombre,activo,cualitativo,updated_at`) y una columna local se pierde en
  // cada pull. `app_settings` sí forma parte del manifiesto, así que el bloqueo
  // viaja entre dispositivos sin tocar el worker.
  //
  // CLAVE POR NOMBRES, no por ids: los ids locales divergen entre equipos y el
  // protocolo reconcilia los catálogos por `nombre`. Una fila por año + corte:
  //
  //   notas_corte_finalizado:<año>:<corte>
  //   {"finalizado":true,"fecha":"2026-11-25"}
  //
  // Nunca se borra la fila (app_settings no tiene tombstones): reabrir escribe
  // `{"finalizado":false,"fecha":""}`.
  const PREFIJO_CORTE_FINALIZADO = 'notas_corte_finalizado:';

  let corteFinalizado = $state(false);
  let corteFinalizadoFecha = $state('');
  /** Desbloqueo temporal, SOLO de esta sesión: cambiar de corte lo revierte. */
  let edicionTemporal = $state(false);
  let cargandoFinalizado = $state(false);
  let procesandoFinalizado = $state(false);
  /** Se incrementa al sincronizar para volver a leer el estado desde la nube. */
  let finalizadoVersion = $state(0);

  /**
   * Cortes finalizados del año actual, por NOMBRE (la misma clave que guarda
   * `app_settings`). El selector de corte del modal de Distribuir los muestra
   * atenuados: repartir notas en un corte cerrado no tendría efecto porque la
   * UI está en solo lectura, así que ahí se bloquea y se invita a reabrirlo.
   */
  let cortesCerrados: string[] = $state([]);

  async function cargarCortesCerrados(): Promise<void> {
    const ano = selectedAno;
    if (ano <= 0) { cortesCerrados = []; return; }
    try {
      const lista = await bridge.invoke<string[]>('get_cortes_finalizados', { anoLectivoId: ano });
      if (ano !== selectedAno) return;
      cortesCerrados = Array.isArray(lista) ? lista : [];
    } catch (e) {
      console.error('[Notas] No se pudieron leer los cortes finalizados:', e);
      cortesCerrados = [];
    }
  }

  /** ¿Este corte (por nombre) está finalizado? */
  function corteCerrado(nombre: string): boolean {
    return cortesCerrados.includes(nombre.trim());
  }

  $effect(() => {
    void selectedAno;
    void finalizadoVersion;
    void cargarCortesCerrados();
  });

  /** true = la UI no acepta ninguna escritura de notas. */
  let soloLectura = $derived(corteFinalizado && !edicionTemporal);

  function claveCorteFinalizado(anoId: number, corteId: number): string | null {
    const ano = anos.find(a => a.id === anoId)?.nombre?.trim();
    const corte = cortes.find(c => c.id === corteId)?.nombre?.trim();
    if (!ano || !corte) return null;
    return `${PREFIJO_CORTE_FINALIZADO}${ano}:${corte}`;
  }

  /** Fecha local en 'YYYY-MM-DD' (no UTC: finalizar a las 20:00 no es "mañana"). */
  function fechaLocalISO(): string {
    const d = new Date();
    const mes = String(d.getMonth() + 1).padStart(2, '0');
    const dia = String(d.getDate()).padStart(2, '0');
    return `${d.getFullYear()}-${mes}-${dia}`;
  }

  // Cambiar de año/corte siempre vuelve a bloquear: el desbloqueo es de la
  // vista en la que se pidió, no un permiso global. Va en su PROPIO efecto para
  // que una sincronización (que solo relee el estado) no re-bloquee mientras el
  // docente está editando con el desbloqueo temporal activo.
  $effect(() => {
    void selectedAno;
    void selectedCorte;
    edicionTemporal = false;
  });

  $effect(() => {
    void finalizadoVersion;
    const clave = claveCorteFinalizado(selectedAno, selectedCorte);
    if (!clave) {
      corteFinalizado = false;
      corteFinalizadoFecha = '';
      return;
    }
    let cancelado = false;
    cargandoFinalizado = true;
    bridge.invoke<string>('get_app_setting', { key: clave })
      .then(raw => {
        if (cancelado) return;
        let info: { finalizado?: boolean; fecha?: string } = {};
        try { info = JSON.parse(raw || '{}'); } catch { info = {}; }
        corteFinalizado = info.finalizado === true;
        corteFinalizadoFecha = info.fecha || '';
      })
      .catch(e => {
        if (cancelado) return;
        console.error('[Notas] No se pudo leer el estado del corte:', e);
        corteFinalizado = false;
        corteFinalizadoFecha = '';
      })
      .finally(() => { if (!cancelado) cargandoFinalizado = false; });
    return () => { cancelado = true; };
  });

  async function guardarEstadoCorte(finalizado: boolean): Promise<void> {
    const clave = claveCorteFinalizado(selectedAno, selectedCorte);
    if (!clave) throw new Error('No hay año y corte seleccionados');
    const fecha = finalizado ? fechaLocalISO() : '';
    await bridge.invoke('set_app_setting', {
      key: clave,
      value: JSON.stringify({ finalizado, fecha }),
    });
    // `app_settings` es una tabla del manifiesto: sin esto el bloqueo no viaja.
    onDataChange('app_settings', { immediate: true });
    corteFinalizado = finalizado;
    corteFinalizadoFecha = fecha;
    edicionTemporal = false;
    // El selector de corte del modal de Distribuir lee esta lista.
    void cargarCortesCerrados();
  }

  async function finalizarCorte() {
    if (procesandoFinalizado || corteFinalizado || selectedCorte <= 0) return;
    if (hasUnsavedChanges) {
      await bridge.emit("show-toast", { message: t('notas.finalizar.pendientes'), type: 'warning' });
      return;
    }
    const nombre = corteActualNombre;
    const ok = await bridge.dialog.ask(
      t('notas.finalizar.confirmar', { corte: nombre }),
      { title: t('notas.finalizar.titulo'), kind: 'warning', okLabel: t('notas.finalizar.btn'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    procesandoFinalizado = true;
    try {
      await guardarEstadoCorte(true);
      await bridge.emit("show-toast", { message: t('notas.finalizar.ok', { corte: nombre }), type: 'success' });
    } catch (e) {
      await bridge.emit("show-toast", { message: t('notas.finalizar.error', { msg: String(e) }), type: 'error' });
    } finally { procesandoFinalizado = false; }
  }

  async function reabrirCorte() {
    if (procesandoFinalizado || !corteFinalizado) return;
    const nombre = corteActualNombre;
    const ok = await bridge.dialog.ask(
      t('notas.finalizado.reabrirConfirmar', { corte: nombre }),
      { title: t('notas.finalizado.reabrir'), kind: 'warning', okLabel: t('notas.finalizado.reabrir'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    procesandoFinalizado = true;
    try {
      await guardarEstadoCorte(false);
      await bridge.emit("show-toast", { message: t('notas.finalizado.reabrirOk', { corte: nombre }), type: 'success' });
    } catch (e) {
      await bridge.emit("show-toast", { message: t('notas.finalizar.error', { msg: String(e) }), type: 'error' });
    } finally { procesandoFinalizado = false; }
  }

  function habilitarEdicionTemporal() { edicionTemporal = true; }
  function bloquearEdicionTemporal() { edicionTemporal = false; }

  let allCriterios = $derived(indicadoresSeccion.flatMap(ind => ind.criterios));
  let criterioIndexMap = $derived(new Map(allCriterios.map((c, i) => [c.id, i])));
  let totalColumns = $derived(allCriterios.length);
  let studentIndexMap = $derived(new Map(estudiantes.map((e, i) => [e.id, i])));

  /**
   * IDs de indicadores que suman **en la seccion seleccionada**. Viene del
   * backend, que ya aplica la herencia: si la seccion no tiene excepcion para
   * un indicador, manda el `indicador.activo` global. Mientras no haya
   * respuesta usamos el global, para que la tabla nunca se quede vacia.
   */
  let idsActivosSeccion = $state<number[] | null>(null);
  let idsActivosPorDefecto = $derived(indicadores.filter(i => i.activo).map(i => i.id));
  // `idsActivosValidos` y no `idsActivosSeccion`: si la lista es de otro corte,
  // aquí daría `[]` y `seccionTieneExcepciones` marcaría TODOS los indicadores
  // como "excepción de la sección", que es lo que dispara el botón de reactivar.
  let idsActivos = $derived(idsActivosValidos ?? idsActivosPorDefecto);
  /** true = esta seccion tiene excepciones propias sobre el global. */
  let seccionTieneExcepciones = $derived(
    indicadores.some(i => i.activo !== idsActivos.includes(i.id))
  );

  let activeIndicadores = $derived(indicadoresSeccion.filter(i => i.activo));

  /**
   * Indicador abierto en las PESTAÑAS del modo móvil (ver la sección "Indicators
   * Wrapper" del markup).
   *
   * Se guarda el `id` y no el índice a propósito: al cambiar de asignatura o
   * corte, `indicadoresSeccion` se reconstruye entero y un índice quedaría
   * apuntando a otro indicador (o fuera de rango). Con el id, la pestaña activa
   * sobrevive mientras el indicador exista y cae al primero si desaparece.
   *
   * NO se resetea al cambiar de estudiante: el flujo real es "cargo el indicador
   * 2 a todos" — si saltar de estudiante volviera al indicador 1, cada alumno
   * costaría una pestaña extra.
   */
  let indicadorSelId = $state(0);
  const indicadorSel = $derived(
    indicadoresSeccion.find(i => i.id === indicadorSelId) ?? indicadoresSeccion[0] ?? null
  );

  /**
   * Carga los indicadores activos del colegio + sección.
   *
   * ⚠️ `idsActivosSeccion` distingue TRES estados, y confundirlos apagaba
   * columnas sin avisar:
   *
   *   `null` → todavía no sabemos (o el filtro está incompleto) → usar el global
   *   `[]`   → esta sección no tiene NINGUNO activo → todas las columnas apagadas
   *   `[..]` → la lista real de esta sección
   *
   * El backend devuelve `Ok([])` (no `null`) cuando grado/asignatura/corte
   * llegan en 0, porque su firma es `Vec<i64>` y no tiene cómo expresar "no sé".
   * Pero `idsActivos` resuelve con `idsActivosSeccion ?? idsActivosPorDefecto`, y
   * `[] ?? global` devuelve `[]`: o sea, un filtro a medio completar apagaba TODOS
   * los indicadores y la tabla dejaba de sumar. Como nada más vuelve a poner el
   * global, solo se recuperaba accionando "Sumar en esta sección" a mano, que es
   * exactamente lo que reportaste.
   *
   * La carrera era real: al cambiar de colegio/grado se vacían los catálogos
   * (`selectedGrado = 0`, `selectedAsignatura = 0`) y el `$effect` de secciones
   * dispara esta función justo en esa ventana. Un `[]` envenenado desactiva
   * columnas que después ya nadie reactiva.
   *
   * Por eso acá se filtra: si falta grado, asignatura o corte, NO se pregunta y se
   * deja `null` (se usa el global). Y una respuesta `[]` se acepta solo si el
   * filtro estaba completo, que es el único caso en que "ninguno activo" es real.
   */
  async function cargarActivosDeSeccion(seccionId: number) {
    if (seccionId <= 0 || selectedColegio <= 0 || selectedGrado <= 0 || selectedAsignatura <= 0 || selectedCorte <= 0) {
      idsActivosSeccion = null;
      return;
    }
    // Se captura el filtro con el que se pregunta: si el usuario cambia algo
    // mientras la respuesta viaja, esta ya no describe la pantalla actual.
    const queried = { colegio: selectedColegio, seccion: seccionId, grado: selectedGrado, asignatura: selectedAsignatura, corte: selectedCorte };
    try {
      const ids = await bridge.invoke<number[]>('get_indicadores_activos_colegio_seccion', {
        colegioId: queried.colegio,
        seccionId: queried.seccion,
        gradoId: queried.grado,
        asignaturaId: queried.asignatura,
        corteEvaluativoId: queried.corte
      });
      if (queried.colegio !== selectedColegio || queried.seccion !== selectedSeccion
        || queried.grado !== selectedGrado || queried.asignatura !== selectedAsignatura
        || queried.corte !== selectedCorte) return;
      // Sin excepciones guardadas para este par, la respuesta es la lista
      // completa de la sección. Es indistinguible de `[]`, pero ambos casos son
      // válidos acá porque el filtro ya está completo.
      idsActivosSeccion = ids;
    } catch (e) {
      console.error('[Notas] No se pudieron cargar los activos del colegio/sección:', e);
      idsActivosSeccion = null;
    }
  }
  /** Máximo real de puntos = suma de los criterios de los indicadores ACTIVOS (8 indicadores = 160, no 100). */
  let maxPuntosTotales = $derived(
    activeIndicadores.reduce((s, i) => s + i.criterios.reduce((a, c) => a + (c.puntajeMaximo || 0), 0), 0)
  );

  let filteredNotas = $derived.by(() => {
    if (!searchTerm) return notas;
    const term = searchTerm.toLowerCase();
    return notas.filter(n => n.estudianteNombre.toLowerCase().includes(term));
  });

  let sortedGradeConfigs = $derived.by(() => {
    const defaultConfigs = [
      { id: 'AA', color: 'var(--success)', minimo: 90 },
      { id: 'AS', color: '#6b7280', minimo: 70 },
      { id: 'AF', color: '#eab308', minimo: 50 },
      { id: 'AI', color: 'var(--danger)', minimo: 0 },
    ];
    const configs = gradeConfigs.length > 0 ? gradeConfigs : defaultConfigs;
    return [...configs].sort((a, b) => b.minimo - a.minimo);
  });

  // Constants
  let notaMapping = $derived.by(() => {
    const map: Record<string, number> = {};
    for (const m of multiplicadores) map[m.id] = m.multiplicador;
    return map;
  });
  const qualitativeWeights: Record<string, number> = { AA: 4, AS: 3, AF: 2, AI: 1 };
  const reverseQualitativeWeights: Record<number, string> = { 4: 'AA', 3: 'AS', 2: 'AF', 1: 'AI' };

  // Helpers
  function getMidPctForGrade(grade: string): number {
    const sortedConfigs = [...(gradeConfigs.length > 0 ? gradeConfigs : [
      { id: 'AA', nombre: 'AA', color: 'var(--success)', minimo: 90 },
      { id: 'AS', nombre: 'AS', color: '#6b7280', minimo: 70 },
      { id: 'AF', nombre: 'AF', color: '#eab308', minimo: 50 },
      { id: 'AI', nombre: 'AI', color: 'var(--danger)', minimo: 0 },
    ])].sort((a, b) => a.minimo - b.minimo);
    const idx = sortedConfigs.findIndex(c => c.id === grade);
    if (idx === -1) return 50;
    const min = sortedConfigs[idx].minimo;
    const nextMin = idx < sortedConfigs.length - 1 ? sortedConfigs[idx + 1].minimo : 101;
    return Math.round((min + (nextMin - 1)) / 2);
  }

  function getGradeFromScore(score: number) {
    const config = sortedGradeConfigs.find(c => score >= c.minimo);
    if (config) return config;
    if (isQualitative) return { id: 'AF', color: '#eab308', minimo: 0 };
    return { id: 'AI', color: 'var(--danger)', minimo: 0 };
  }

  function getGradeConfig(gradeValue: string) {
    const trimmedValue = gradeValue.trim().toUpperCase();
    const config = gradeConfigs.find(gc => gc.id === trimmedValue);
    return config || null;
  }

  function getGradeColor(value: string, maxScore?: number): string {
    if (!value) return 'var(--text-secondary)';
    const upperValue = value.trim().toUpperCase();
    if (['AA', 'AS', 'AF', 'AI'].includes(upperValue)) {
      const config = getGradeConfig(upperValue);
      if (config) return config.color;
      if (upperValue === 'AA') return 'var(--success)';
      if (upperValue === 'AS') return '#6b7280';
      if (upperValue === 'AF') return '#eab308';
      if (upperValue === 'AI') return 'var(--danger)';
      return 'var(--text-secondary)';
    }
    if (maxScore !== undefined && !isNaN(parseFloat(value))) {
      const score = parseFloat(value);
      const normalizedScore = (score / maxScore) * 100;
      const config = getGradeFromScore(normalizedScore);
      return config ? config.color : 'var(--text-secondary)';
    }
    return 'var(--text-secondary)';
  }

  function calcularTotalIndicador(estudianteNotas: Record<number, number>, indicador: Indicador): number {
    return indicador.criterios.reduce((sum, criterio) => sum + (estudianteNotas[criterio.id] || 0), 0);
  }

  function calcularTotalFinal(estudianteNotas: Record<number, number>): number {
    if (isQualitative) return 0;
    return indicadoresSeccion.filter(i => i.activo).reduce((sum, ind) => sum + calcularTotalIndicador(estudianteNotas, ind), 0);
  }

  function calcularPctActual(estudianteId: number): number {
    const maxTotal = activeIndicadores.reduce((sum, ind) => sum + ind.criterios.reduce((s, c) => s + (c.puntajeMaximo || 0), 0), 0);
    if (maxTotal === 0) return 0;
    const rawTotal = activeIndicadores.reduce((sum, ind) => sum + ind.criterios.reduce((s, c) => {
      const qv = notasCualitativas[`${estudianteId}-${c.id}`];
      if (qv && ['AA', 'AS', 'AF', 'AI'].includes(qv)) return s + Math.round(c.puntajeMaximo * (notaMapping[qv] || 0));
      return s;
    }, 0), 0);
    return Math.round((rawTotal / maxTotal) * 100);
  }

  const GRADES_VALIDAS = new Set(['AA', 'AS', 'AF', 'AI']);

  /**
   * Regla de la nota final: solo se muestra si el estudiante tiene calificados
   * TODOS los criterios de TODOS los indicadores activos (los 5 requeridos).
   * Un total calculado con huecos (por ejemplo 2 de 5 indicadores) no es una
   * nota: es un parcial y confunde. Mientras falte algo, la UI muestra
   * "Incompleto".
   */
  function criteriosFaltantes(estudianteId: number): number {
    let faltan = 0;
    for (const ind of activeIndicadores) {
      for (const c of ind.criterios) {
        const qv = notasCualitativas[`${estudianteId}-${c.id}`];
        if (!qv || !GRADES_VALIDAS.has(qv)) faltan++;
      }
    }
    return faltan;
  }

  function estaCompleto(estudianteId: number): boolean {
    if (activeIndicadores.length === 0) return false;
    if (activeIndicadores.some(ind => ind.criterios.length === 0)) return false;
    return criteriosFaltantes(estudianteId) === 0;
  }

  /** Letra final (cualitativa o derivada del porcentaje) de un estudiante. */
  function letraFinalEstudiante(estudianteId: number): string {
    if (isQualitative) {
      return calcularNotaCualitativaFinal(
        activeIndicadores.map(ind =>
          calcularNotaCualitativaFinal(ind.criterios.map(c => notasCualitativas[`${estudianteId}-${c.id}`] || '')),
        ),
      );
    }
    return getGradeFromScore(calcularPctActual(estudianteId))?.id || 'AI';
  }

  /**
   * Resumen de UN indicador para UN estudiante: total, máximo, escala 0-100,
   * sigla cualitativa y color. Lo usan las pestañas de indicador y el
   * encabezado del indicador abierto; antes el MISMO cálculo estaba duplicado
   * en dos IIFE distintas del markup.
   */
  function resumenIndicador(estudianteId: number, ind: Indicador) {
    const total = ind.criterios.reduce((sum, c) => {
      const qv = notasCualitativas[`${estudianteId}-${c.id}`];
      if (qv && ['AA', 'AS', 'AF', 'AI'].includes(qv)) return sum + Math.round(c.puntajeMaximo * (notaMapping[qv] || 0));
      return sum;
    }, 0);
    const max = ind.criterios.reduce((s, c) => s + (c.puntajeMaximo || 0), 0);
    const esc = max > 0 ? (total / max) * 100 : 0;
    const qual = isQualitative
      ? calcularNotaCualitativaFinal(ind.criterios.map(c => notasCualitativas[`${estudianteId}-${c.id}`] || ''))
      : (getGradeFromScore(esc)?.id || 'AI');
    return { total, max, esc, qual, color: qual ? getGradeColor(qual) : 'var(--text-secondary)' };
  }

  /**
   * Letras candidatas para el reparto automático y para interpretar metas.
   * En 1er/2do grado no incluye AI (ver `esGradoInicial`), así que el reparto
   * nunca puede escribir una nota prohibida.
   */
  let GRADES = $derived(allowedQualitativeGrades);

  function valorCriterio(c: Criterio, g: string): number {
    return Math.round(c.puntajeMaximo * (notaMapping[g] || 0));
  }

  /** Toma los 3 primeros criterios de cada indicador activo y el máximo total global. */
  function construirIndInfos(): { indInfos: IndDist[]; maxTotal: number } {
    const indInfos: IndDist[] = [];
    let maxTotal = 0;
    for (const ind of activeIndicadores) {
      const c1 = ind.criterios[0];
      const c2 = ind.criterios[1];
      const c3 = ind.criterios[2];
      if (!c1 || !c2 || !c3) continue;
      const w = c1.puntajeMaximo + c2.puntajeMaximo + c3.puntajeMaximo;
      maxTotal += w;
      indInfos.push({ weight: w, c1, c2, c3 });
    }
    return { indInfos, maxTotal };
  }

  /** Índice de calidad: 0 = AA (más alto) … 3 = AI (más bajo). */
  function pesoLetra(g: string): number {
    const i = GRADES.indexOf(g);
    return i === -1 ? 0 : i;
  }

  /**
   * Elige, por indicador, el combo de letras (C1, C2 y C3) cuyo total global
   * quede lo más cerca posible de la meta. Si `incluirC3` es false, C3 queda
   * fijo en AA (comportamiento anterior, donde solo C1 y C2 eran distribuibles).
   *
   * BÚSQUEDA GLOBAL, no indicador por indicador: la versión anterior elegía el
   * mejor combo de cada indicador arrastrando el error al siguiente, y eso
   * dejaba hasta 1 punto sobre la mesa aunque existiera una combinación exacta
   * (p. ej. 84 % con cinco indicadores de 20 pts). Acá se calculan TODOS los
   * totales alcanzables por indicador y se combinan entre sí (≤5 indicadores y
   * ≤20 totales cada uno: el espacio es diminuto).
   *
   * Desempate:
   *   - entre totales globales igual de cercanos, gana el mayor (mismo criterio
   *     que Math.round);
   *   - dentro de un mismo total, gana el reparto más equilibrado (menor suma de
   *     desviaciones contra la meta proporcional de cada indicador), para que
   *     una nota de 84 no se logre con un indicador en 20 y otro en 8.
   *
   * Monotonía: el desempeño nunca retrocede, siempre valor(C1) <= valor(C2) <=
   * valor(C3) entre los criterios que se distribuyen.
   */
  function elegirCombos(indInfos: IndDist[], maxTotal: number, targetRaw: number, incluirC3: boolean) {
    const opcionesC3 = incluirC3 ? GRADES : ['AA'];
    // C1 de menor a mayor valor; C2/C3 de mayor a menor.
    const ordenC1 = [...GRADES].reverse();

    // 1) Totales alcanzables de cada indicador. Se conserva el PRIMER combo de
    //    cada total (C1 más bajo, C2/C3 más altos), que es el desempate
    //    histórico y el que se ve mejor en el boletín.
    const totalesPorIndicador = indInfos.map(ii => {
      const totales = new Map<number, [string, string, string]>();
      for (const g1 of ordenC1) {
        for (const g2 of GRADES) {
          for (const g3 of opcionesC3) {
            // Solo combos monótonos: el C2 no puede superar al C1, ni el C3 al C2.
            if (pesoLetra(g2) > pesoLetra(g1)) continue;
            if (incluirC3 && pesoLetra(g3) > pesoLetra(g2)) continue;
            const total = valorCriterio(ii.c1, g1) + valorCriterio(ii.c2, g2) + valorCriterio(ii.c3, g3);
            if (!totales.has(total)) totales.set(total, [g1, g2, g3]);
          }
        }
      }
      return totales;
    });

    // 2) Programación dinámica sobre la suma global. Cada estado guarda el
    //    camino de combos y el costo de desequilibrio acumulado.
    type Estado = { camino: [string, string, string][]; costo: number };
    let estados = new Map<number, Estado>([[0, { camino: [], costo: 0 }]]);
    indInfos.forEach((ii, i) => {
      const indTarget = (ii.weight / maxTotal) * targetRaw;
      const siguiente = new Map<number, Estado>();
      for (const [suma, estado] of estados) {
        for (const [total, combo] of totalesPorIndicador[i]) {
          const nueva = suma + total;
          const costo = estado.costo + Math.abs(total - indTarget);
          const previo = siguiente.get(nueva);
          if (!previo || costo < previo.costo) {
            siguiente.set(nueva, { camino: [...estado.camino, combo], costo });
          }
        }
      }
      estados = siguiente;
    });

    let mejorSuma = 0;
    let mejorCamino: [string, string, string][] = [];
    let mejorDiff = Infinity;
    for (const [suma, estado] of estados) {
      const diff = Math.abs(suma - targetRaw);
      if (diff < mejorDiff || (diff === mejorDiff && suma > mejorSuma)) {
        mejorDiff = diff;
        mejorSuma = suma;
        mejorCamino = estado.camino;
      }
    }

    const elegidos = indInfos
      .map((ind, i) => ({ ind, combo: mejorCamino[i] }))
      .filter((e): e is { ind: IndDist; combo: [string, string, string] } => !!e.combo);
    return { elegidos, predictedTotal: mejorSuma };
  }

  /** Escribe la letra de un criterio respetando "solo llenar vacíos" si no se sobrescribe. */
  function aplicarNotaCriterio(estudianteId: number, criterio: Criterio, grade: string) {
    if (soloLectura) return;
    // Doble guardia: el reparto ya solo genera letras permitidas, pero esto
    // evita que una nota prohibida se cuele si cambia el origen de los combos.
    if (!notaEsPermitida(grade)) return;
    const key = `${estudianteId}-${criterio.id}`;
    if (distribuirOverwrite) notasCualitativas[key] = grade;
    else if (!notasCualitativas[key]) notasCualitativas[key] = grade;
  }

  function calcularPctPreview(estudianteId: number, targetStr: string | undefined): number {
    if (!targetStr || targetStr.trim() === '') return calcularPctActual(estudianteId);
    let targetPct: number;
    if (isQualitative && GRADES.includes(targetStr.trim().toUpperCase())) {
      targetPct = getMidPctForGrade(targetStr.trim().toUpperCase());
    } else {
      targetPct = parseFloat(targetStr);
      if (isNaN(targetPct) || targetPct < 0) return calcularPctActual(estudianteId);
    }
    if (activeIndicadores.length === 0) return 0;
    const { indInfos, maxTotal } = construirIndInfos();
    if (maxTotal === 0) return 0;
    // Sin redondear: la búsqueda global compara contra la meta real (84 % de 60
    // pts = 50.4) y elige el total alcanzable más cercano.
    const targetRaw = (Math.min(targetPct, 100) / 100) * maxTotal;
    const { predictedTotal } = elegirCombos(indInfos, maxTotal, targetRaw, distribuirC3);
    return Math.round((predictedTotal / maxTotal) * 100);
  }

  /**
   * Lowest percentage the current weights can actually distribute. The floor
   * is the all-AI total (40 % with the default 7/7/6 indicators) and the first
   * target above it the estimator can honour is 44 %, so 0–43 collapse to the
   * same all-AI distribution and typing them changes nothing. Only for
   * quantitative subjects; 0 disables the check.
   */
  let minObjetivoCuantitativo = $derived.by(() => {
    if (isQualitative || activeIndicadores.length === 0) return 0;
    const piso = calcularPctPreview(0, '0');
    for (let pct = piso + 1; pct <= 100; pct++) {
      if (calcularPctPreview(0, String(pct)) === pct) return pct;
    }
    return 0;
  });

  const objetivoTimers = new Map<number, ReturnType<typeof setTimeout>>();

  function marcarErrorObjetivo(estudianteId: number, activo: boolean) {
    if (!!distribuirErrores[estudianteId] === activo) return;
    distribuirErrores[estudianteId] = activo;
    distribuirErrores = distribuirErrores;
  }

  /** Empties a target outside the distributable range and flags the error icon. */
  function validarObjetivo(estudianteId: number, raw: string, el?: HTMLInputElement | null) {
    const n = Number(raw);
    if (raw.trim() === '' || Number.isNaN(n)) {
      marcarErrorObjetivo(estudianteId, false);
      return;
    }
    if (n < minObjetivoCuantitativo || n > 100) {
      distribuirTargets[estudianteId] = '';
      distribuirTargets = distribuirTargets;
      if (el) el.value = '';
      marcarErrorObjetivo(estudianteId, true);
      return;
    }
    marcarErrorObjetivo(estudianteId, false);
  }

  /**
   * Typing is validated after a short pause: checking on every keystroke would
   * clear the field on the "4" of "44" and make the minimum unreachable.
   */
  function onObjetivoInput(estudianteId: number, raw: string, el: HTMLInputElement) {
    distribuirTargets[estudianteId] = raw;
    distribuirTargets = distribuirTargets;
    marcarErrorObjetivo(estudianteId, false);
    const prev = objetivoTimers.get(estudianteId);
    if (prev) clearTimeout(prev);
    objetivoTimers.set(estudianteId, setTimeout(() => {
      objetivoTimers.delete(estudianteId);
      validarObjetivo(estudianteId, raw, el);
    }, 600));
  }

  /** Enter/blur commits the value, so the check runs without waiting. */
  function onObjetivoChange(estudianteId: number, raw: string, el: HTMLInputElement) {
    const prev = objetivoTimers.get(estudianteId);
    if (prev) {
      clearTimeout(prev);
      objetivoTimers.delete(estudianteId);
    }
    // An empty field that we cleared ourselves keeps its error sign.
    if (raw.trim() === '' && distribuirErrores[estudianteId]) return;
    validarObjetivo(estudianteId, raw, el);
  }

  function distribuirNotas() {
    if (soloLectura) return;
    if (activeIndicadores.length === 0 || filteredNotas.length === 0) return;
    const { indInfos, maxTotal } = construirIndInfos();
    if (maxTotal === 0) return;
    let updatedCount = 0;
    for (const estNota of filteredNotas) {
      const targetStr = distribuirTargets[estNota.estudianteId];
      if (!targetStr || targetStr.trim() === '') continue;
      // Cualitativo: se reparte la letra objetivo entre C1 y C2 (y C3 si está activo)
      if (isQualitative && GRADES.includes(targetStr.trim().toUpperCase())) {
        const grade = targetStr.trim().toUpperCase();
        const g3 = distribuirC3 ? grade : 'AA';
        for (const ii of indInfos) {
          aplicarNotaCriterio(estNota.estudianteId, ii.c1, grade);
          aplicarNotaCriterio(estNota.estudianteId, ii.c2, grade);
          aplicarNotaCriterio(estNota.estudianteId, ii.c3, g3);
        }
        updatedCount++;
        continue;
      }
      // Cuantitativo: se busca el combo de letras más cercano al % objetivo
      const targetPct = parseFloat(targetStr);
      if (isNaN(targetPct) || targetPct < 0) continue;
      // Un objetivo fuera del rango distribuible no es una nota válida.
      if (!isQualitative && (targetPct < minObjetivoCuantitativo || targetPct > 100)) continue;
      // Meta exacta (sin redondear) para que la búsqueda global elija el total
      // más cercano posible, no el que deje el error de cada indicador.
      const targetRaw = (Math.min(targetPct, 100) / 100) * maxTotal;
      const { elegidos } = elegirCombos(indInfos, maxTotal, targetRaw, distribuirC3);
      for (const { ind: ii, combo } of elegidos) {
        aplicarNotaCriterio(estNota.estudianteId, ii.c1, combo[0]);
        aplicarNotaCriterio(estNota.estudianteId, ii.c2, combo[1]);
        aplicarNotaCriterio(estNota.estudianteId, ii.c3, combo[2]);
      }
      updatedCount++;
    }
    if (updatedCount > 0) {
      hasUnsavedRef = true;
      bridge.emit("show-toast", { message: t('notas.dist.exito', { n: updatedCount }), type: 'success' });
    }
    // El modal se queda ABIERTO después de aplicar, con los objetivos escritos
    // intactos: así se ve el resultado en la columna de la derecha y se puede
    // ajustar y volver a aplicar, o cambiar de periodo con los chips de arriba.
    // Cerrar con la X, Escape, el fondo o "Cancelar".
  }

  function calcularNotaCualitativaFinal(notasQual: string[]): string {
    if (notasQual.length === 0) return '';
    const validNotes = notasQual.filter(n => ['AA', 'AS', 'AF', 'AI'].includes(n));
    if (validNotes.length === 0) return '';
    const counts: Record<string, number> = {};
    let maxCount = 0;
    validNotes.forEach(n => { counts[n] = (counts[n] || 0) + 1; if (counts[n] > maxCount) maxCount = counts[n]; });
    const modes = Object.keys(counts).filter(n => counts[n] === maxCount);
    if (modes.length === 1 && maxCount > 1) return modes[0];
    const weights = validNotes.map(n => qualitativeWeights[n]);
    const sum = weights.reduce((a, b) => a + b, 0);
    const average = Math.round(sum / weights.length);
    return reverseQualitativeWeights[average] || 'AI';
  }

  function previewQualitativeGrade(targetGrade: string): string {
    const g3 = distribuirC3 ? targetGrade : 'AA';
    const values: string[] = [];
    for (const ind of activeIndicadores) {
      if (ind.criterios[0]) values.push(targetGrade);
      if (ind.criterios[1]) values.push(targetGrade);
      if (ind.criterios[2]) values.push(g3);
    }
    return calcularNotaCualitativaFinal(values) || targetGrade;
  }

  /**
   * View model for one card of the Android distribution sheet: the result the
   * student has in the corte being distributed and the result that applying the
   * typed target would produce. It reuses the same helpers the desktop table
   * columns run, so card and table can never disagree. Colors stay in the
   * markup: only grade ids travel out of here.
   */
  function distCard(est: NotaEstudiante) {
    const target = distribuirTargets[est.estudianteId] ?? '';
    const upper = target.trim().toUpperCase();
    if (isQualitative) {
      const letters = allCriterios.map(c => notasCualitativas[`${est.estudianteId}-${c.id}`] || '');
      // Same rule as the grades table: a parcial is not a grade. Until every
      // active criterion is filled the corte column stays empty instead of
      // falling back to the 0 % score, which always reads as AI.
      const gradeActual = estaCompleto(est.estudianteId)
        ? (calcularNotaCualitativaFinal(letters) || '')
        : '';
      const gradeNext = allowedQualitativeGrades.includes(upper) ? (previewQualitativeGrade(upper) || '') : '';
      return { target, upper, actual: gradeActual, gradeActual, next: gradeNext, gradeNext };
    }
    const pctActual = calcularPctActual(est.estudianteId);
    const pctNext = calcularPctPreview(est.estudianteId, target);
    return {
      target,
      upper,
      actual: String(pctActual),
      gradeActual: getGradeFromScore(pctActual)?.id || '',
      next: String(pctNext),
      gradeNext: getGradeFromScore(pctNext)?.id || '',
    };
  }

  // Undo/Redo
  function updateInputsUI(targetState: Record<string, string>) {
    notasCualitativas = { ...targetState };
    inputsRef.forEach((inputEl, inputKey) => {
      const parts = inputKey.split('-');
      if (parts.length === 4) {
        const estId = parseInt(parts[1]);
        const critIdx = parseInt(parts[3]);
        const criterio = allCriterios[critIdx];
        if (criterio) {
          const key = `${estId}-${criterio.id}`;
          const val = targetState[key] || '';
          if (inputEl.value !== val) inputEl.value = val;
        }
      }
    });
  }

  function undo() {
    if (soloLectura) return;
    if (history.length === 0) return;
    const previousState = history[history.length - 1];
    const newHistory = history.slice(0, -1);
    const currentRedoStack = [{ ...notasCualitativas }, ...redoStack];
    redoStack = currentRedoStack;
    history = newHistory;
    isUndoRedoAction = true;
    cellSnapshot = null;
    claveUltimoPaso = null;
    updateInputsUI(previousState);
    const newNotas = estudiantes.map(est => {
      const studentNotas: Record<number, number> = {};
      indicadoresSeccion.forEach(ind => { ind.criterios.forEach(crit => {
        const key = `${est.id}-${crit.id}`;
        const qualValue = previousState[key] || '';
        let numValue = 0;
        if (['AA', 'AS', 'AF', 'AI'].includes(qualValue)) {
          const percentage = notaMapping[qualValue];
          numValue = crit.puntajeMaximo * percentage;
        }
        studentNotas[crit.id] = numValue;
      }); });
      return { estudianteId: est.id, estudianteNombre: est.nombre, sexo: est.sexo, notas: studentNotas };
    });
    notas = newNotas;
  }

  function redo() {
    if (soloLectura) return;
    if (redoStack.length === 0) return;
    const nextState = redoStack[0];
    redoStack = redoStack.slice(1);
    history = [...history, { ...notasCualitativas }];
    isUndoRedoAction = true;
    cellSnapshot = null;
    claveUltimoPaso = null;
    updateInputsUI(nextState);
    const newNotas = estudiantes.map(est => {
      const studentNotas: Record<number, number> = {};
      indicadoresSeccion.forEach(ind => { ind.criterios.forEach(crit => {
        const key = `${est.id}-${crit.id}`;
        const qualValue = nextState[key] || '';
        let numValue = 0;
        if (['AA', 'AS', 'AF', 'AI'].includes(qualValue)) {
          const percentage = notaMapping[qualValue];
          numValue = crit.puntajeMaximo * percentage;
        }
        studentNotas[crit.id] = numValue;
      }); });
      return { estudianteId: est.id, estudianteNombre: est.nombre, sexo: est.sexo, notas: studentNotas };
    });
    notas = newNotas;
  }

  // Input handlers
  function handleNotaChange(estudianteId: number, criterioId: number, value: string) {
    // Corte finalizado: ninguna vía de ingreso escribe. Va PRIMERO para que el
    // teclado, el ratón, el reparto y las notas masivas queden cubiertos por el
    // mismo punto, igual que `notaEsPermitida`.
    if (soloLectura) return;
    const normalizedValue = value.toUpperCase();
    if (normalizedValue.length > 2) return;
    if (normalizedValue !== '' && !/^[A-Z]*$/.test(normalizedValue)) return;
    // 1er/2do grado: AI está prohibido por el sistema educativo.
    if (!notaEsPermitida(normalizedValue)) return;
    const key = `${estudianteId}-${criterioId}`;
    notasCualitativas[key] = normalizedValue;
    const idx = criterioIndexMap.get(criterioId);
    const criterio = idx !== undefined ? allCriterios[idx] : undefined;
    if (!criterio) return;
    const finalNotes = ['AA', 'AS', 'AF', 'AI'];
    let numValue = 0;
    if (finalNotes.includes(normalizedValue)) {
      const percentage = notaMapping[normalizedValue];
      numValue = criterio.puntajeMaximo * percentage;
    } else if (normalizedValue === 'A') {
      numValue = 0;
    }
    hasUnsavedRef = true;
  }

  function handleInputFocus() {
    if (!cellSnapshot) cellSnapshot = { ...notasCualitativas };
  }

  /**
   * Agrega un snapshot al historial (máx 50) y vacía el redo.
   *
   * `clave` identifica la celda editada. Si es la MISMA del paso anterior, no
   * se apila otro snapshot: el que ya está guardado es el estado previo a toda
   * la edición de esa celda, y es el que debe restaurar un «deshacer». Sin esto
   * cada commit intermedio (tecla, blur, navegación con flechas) añadía un
   * paso y deshacer borraba una letra a la vez.
   */
  function pushHistory(snapshot: Record<string, string>, clave?: string) {
    if (clave && clave === claveUltimoPaso && history.length > 0) {
      redoStack = [];
      hasUnsavedRef = true;
      return;
    }
    const newHistory = [...history, snapshot];
    if (newHistory.length > 50) newHistory.shift();
    history = newHistory;
    claveUltimoPaso = clave ?? null;
    redoStack = [];
    hasUnsavedRef = true;
  }

  /**
   * Quick grade assignment with the mouse on a grade input (desktop):
   * button 0 (left)   = AA
   * button 2 (right)  = AS
   * button 1 (middle) = AF
   * Works in both qualitative and points-based modes: the input always stores
   * the letter and the score is derived from `notaMapping`.
   * Toggle: clicking the grade that is already set clears the cell.
   */
  function handleMouseNotaClick(e: MouseEvent, estudianteId: number, criterioId: number, criterioIndex: number) {
    // En modo teclado el clic NO asigna nota: solo coloca el cursor para escribir.
    if (notasInputMode !== 'mouse') return;
    if (soloLectura) return;
    const mapBoton: Record<number, string> = { 0: 'AA', 2: 'AS', 1: 'AF' };
    const targetNota = mapBoton[e.button];
    if (!targetNota) return;
    e.preventDefault();

    const key = `${estudianteId}-${criterioId}`;
    const actual = (notasCualitativas[key] || '').toUpperCase();
    const nueva = actual === targetNota ? '' : targetNota;

    if (actual !== nueva) {
      pushHistory({ ...notasCualitativas }, key);
      handleNotaChange(estudianteId, criterioId, nueva);
      cellSnapshot = null;
      const inputEl = inputsRef.get(`row-${estudianteId}-col-${criterioIndex}`);
      if (inputEl) {
        inputEl.value = nueva;
        inputEl.focus();
        inputEl.select();
      }
    }
  }

  /**
   * Cierra la edición en curso de una celda (blur o Ctrl+Z): compara el valor
   * actual contra el snapshot del focus y, si cambió, guarda el estado previo
   * en el historial. Si el valor quedó igual, no hay nada que deshacer.
   */
  function commitCellEdit(estudianteId: number, criterioIndex: number, value?: string) {
    if (!cellSnapshot) return;
    const criterio = allCriterios[criterioIndex];
    if (!criterio) { cellSnapshot = null; return; }
    const key = `${estudianteId}-${criterio.id}`;
    const inputEl = inputsRef.get(`row-${estudianteId}-col-${criterioIndex}`);
    const current = value !== undefined ? value : (inputEl ? inputEl.value : (notasCualitativas[key] || ''));
    const newValue = (current || '').toUpperCase();
    const oldValue = (cellSnapshot[key] || '').toUpperCase();
    if (oldValue !== newValue) pushHistory({ ...cellSnapshot }, key);
    cellSnapshot = null;
  }

  function handleInputBlur(estudianteId: number, criterioId: number, value: string) {
    if (!cellSnapshot) return;
    const key = `${estudianteId}-${criterioId}`;
    const oldValue = cellSnapshot[key] || '';
    const newValue = value.toUpperCase();
    if (oldValue !== newValue) pushHistory({ ...cellSnapshot }, key);
    cellSnapshot = null;
  }

  // Keyboard navigation
  function handleKeyDown(e: KeyboardEvent, estudianteId: number, criterioIndex: number) {
    // Corte finalizado: se permite navegar con las flechas y con Tab (leer el
    // corte no cambia nada), pero ninguna tecla puede asignar ni borrar notas.
    if (soloLectura) {
      const esEdicion = /^[aAsSfFiI]$/.test(e.key) || e.key === 'Delete' || e.key === 'Backspace' || e.ctrlKey || e.metaKey;
      if (esEdicion) { e.preventDefault(); return; }
    }
    // Ctrl+Z / Ctrl+Y dentro del input: lo maneja la app, no el navegador, para
    // que el texto del input y el estado no se desincronicen.
    if ((e.ctrlKey || e.metaKey) && !e.altKey) {
      const k = e.key.toLowerCase();
      if (k === 'z' && !e.shiftKey) { e.preventDefault(); commitCellEdit(estudianteId, criterioIndex); undo(); return; }
      if (k === 'y' || (k === 'z' && e.shiftKey)) { e.preventDefault(); commitCellEdit(estudianteId, criterioIndex); redo(); return; }
      return;
    }
    const rowIndex = studentIndexMap.get(estudianteId);
    if (rowIndex === undefined) return;
    let nextRow = rowIndex;
    let nextCol = criterioIndex;
    if (/^[aAsSfFiI]$/.test(e.key)) {
      const currentCriterio = allCriterios[criterioIndex];
      if (currentCriterio) {
        const k = e.key.toUpperCase();
        const mapK: Record<string, string> = { 'A': 'AA', 'S': 'AS', 'F': 'AF', 'I': 'AI' };
        const notaK = mapK[k];
        if (notaK && !notaEsPermitida(notaK)) {
          // 1er/2do grado: AI está prohibido. Se consume la tecla para que no
          // llegue al input y borre la nota que ya había en la celda.
          e.preventDefault();
          return;
        }
        if (notaK) {
          e.preventDefault();
          const claveCelda = `${estudianteId}-${currentCriterio.id}`;
          commitCellEdit(estudianteId, criterioIndex);
          pushHistory({ ...notasCualitativas }, claveCelda);
          handleNotaChange(estudianteId, currentCriterio.id, notaK);
          const inputEl = e.target as HTMLInputElement;
          if (inputEl) {
            inputEl.value = notaK;
            inputEl.select();
          }
          cellSnapshot = null;
        }
      }
      return;
    }
    switch (e.key) {
      case 'Delete': case 'Backspace':
        e.preventDefault();
        const currentCriterio = allCriterios[criterioIndex];
        if (currentCriterio) {
          const key = `${estudianteId}-${currentCriterio.id}`;
          // Borrar con el teclado también entra al historial: antes la celda
          // quedaba vacía sin paso propio y «deshacer» saltaba a una edición
          // anterior de otra celda.
          if (notasCualitativas[key]) pushHistory({ ...notasCualitativas }, key);
          notasCualitativas[key] = '';
          (e.target as HTMLInputElement).value = '';
          handleNotaChange(estudianteId, currentCriterio.id, '');
        }
        return;
      case 'ArrowRight': if (criterioIndex < totalColumns - 1) nextCol++; break;
      case 'ArrowLeft': if (criterioIndex > 0) nextCol--; break;
      case 'ArrowDown': if (rowIndex < estudiantes.length - 1) nextRow++; break;
      case 'ArrowUp': if (rowIndex > 0) nextRow--; break;
      default: return;
    }
    e.preventDefault();
    const nextEstudiante = estudiantes[nextRow];
    if (!nextEstudiante) return;
    const nextCriterio = allCriterios[nextCol];
    if (nextCriterio) {
      const key = `row-${nextEstudiante.id}-col-${nextCol}`;
      inputsRef.get(key)?.focus();
    }
  }

  // Navigation helpers
  function goPrevStudent() { currentStudentIdx = Math.max(0, currentStudentIdx - 1); }
  function goNextStudent() { currentStudentIdx = Math.min(filteredNotas.length - 1, currentStudentIdx + 1); }

  // La navegación entre estudiantes es SOLO por ◀/▶ y por la lista (tocar el
  // nombre). El swipe horizontal del contenedor se quitó: el modo tiene su
  // control visible (ModoToggle) y un toque dentro del área de notas ya no
  // puede interpretarse como navegación.

  // CRUD operations
  async function fetchGradeConfigs() {
    try {
      const configs = await bridge.invoke<{ id: string; nombre: string; color: string; minimo: number }[]>("get_grade_configs");
      gradeConfigs = configs;
      refreshTrigger++;
    } catch (error) { console.error("[fetchGradeConfigs] Error:", error); }
  }

  async function fetchMultiplicadores() {
    try {
      const data = await bridge.invoke<{ id: string; multiplicador: number }[]>("get_multiplicadores");
      multiplicadores = data;
    } catch (error) { console.error("[fetchMultiplicadores] Error:", error); }
  }

  /**
   * `followActiveAno` is used when the catalog changed elsewhere (the school
   * year banner or Settings): the selected year must jump to the newly active
   * one so every dependent dropdown reloads for it.
   */
  async function fetchCatalogs(followActiveAno = false) {
    try {
      const [anosData, cortesData, colegiosData, cortesCfgData] = await Promise.all([
        bridge.invoke<CategoryItem[]>("get_anos"),
        bridge.invoke<CategoryItem[]>("get_cortes"),
        bridge.invoke<CategoryItem[]>("get_colegios"),
        bridge.invoke<{ nombre: string; corte: string }[]>("get_corte_default_ano"),
      ]);
      const activeAno = anosData.find(a => a.activo)?.id || (anosData.length > 0 ? anosData[0].id : 0);
      // Colegio: no hay predeterminado, se toma el primero alfabético.
      const activeColegio = primerColegio(colegiosData)?.id || 0;
      const yearChanged = followActiveAno && selectedAno !== activeAno;
      anos = anosData;
      cortes = cortesData;
      cortesCfg = Object.fromEntries(cortesCfgData.filter(r => r.corte).map(r => [r.nombre, r.corte]));
      colegios = colegiosData;
      if (followActiveAno) selectedAno = activeAno;
      else if (!selectedAno) selectedAno = activeAno;
      // Only resolve the default on first load or when the year actually
      // changed. Re-applying it on every catalog refresh would override the
      // corte the user just picked.
      if (selectedCorte <= 0 || yearChanged) applyTermForYear(selectedAno);
      if (!selectedColegio) selectedColegio = activeColegio;
    } catch (error) { console.error("Error fetching catalogs:", error); }
  }

  /**
   * Re-reads the per-year default corte (it travels in `app_settings`, so
   * another device may have changed it).
   *
   * IMPORTANT: it must NOT re-apply the default to `selectedCorte`. The local
   * selector is the single source of truth while the user is working; resetting
   * it here is what made the selector bounce between periods when several
   * `cortes-ano-updated` events arrived close together. It only falls back if
   * the selected id is no longer a valid period.
   */
  async function recargarCortesDelAno() {
    try {
      const rows = await bridge.invoke<{ nombre: string; corte: string }[]>("get_corte_default_ano");
      const next = Object.fromEntries(rows.filter(r => r.corte).map(r => [r.nombre, r.corte]));
      if (JSON.stringify(next) !== JSON.stringify(cortesCfg)) cortesCfg = next;
      if (selectedCorte > 0 && !cortes.some(c => c.id === selectedCorte)) {
        applyTermForYear(selectedAno);
      }
    } catch (e) {
      console.error("[Notas] No se pudo recargar el corte predeterminado:", e);
    }
  }

  async function fetchGradosYAsignaturas() {
    try {
      const [gradosData, asignaturasData] = await Promise.all([
        bridge.invoke<CategoryItem[]>("get_grados_by_colegio", { colegioId: selectedColegio, anoLectivoId: selectedAno }),
        bridge.invoke<CategoryItem[]>("get_subjects_by_colegio", { colegioId: selectedColegio }),
      ]);
      grados = gradosData;
      const firstGradoId = gradosData.length > 0 ? gradosData[0].id : 0;
      if (gradosData.length > 0) selectedGrado = firstGradoId; else selectedGrado = 0;
      let filteredAsignaturas = asignaturasData;
      if (firstGradoId > 0) {
        try {
          const subjectsByGrade = await bridge.invoke<CategoryItem[]>("get_subjects_by_grade", { gradoId: firstGradoId });
          if (subjectsByGrade.length > 0) filteredAsignaturas = subjectsByGrade.filter(sg => asignaturasData.some(ca => ca.id === sg.id));
        } catch (e) { console.debug("Comando get_subjects_by_grade no disponible, usando globales"); }
      }
      const sortedAsignaturas = [...filteredAsignaturas].sort((a, b) => a.nombre.localeCompare(b.nombre));
      asignaturas = sortedAsignaturas;
      if (sortedAsignaturas.length > 0) selectedAsignatura = sortedAsignaturas[0].id;
      else {
        selectedAsignatura = 0;
        await bridge.emit("show-toast", { message: t('notas.colegio.sinAsignaturas', { colegio: colegios.find(c => c.id === selectedColegio)?.nombre ?? '' }), type: 'warning' });
      }
    } catch (error) { console.error("Error fetching grados y asignaturas:", error); }
  }

  async function fetchSecciones() {
    try {
      const grado = selectedGrado;
      const data: CategoryItem[] = await bridge.invoke("get_secciones_by_grado_colegio", {
        gradoId: grado, colegioId: selectedColegio, anoLectivoId: selectedAno
      });
      // El grado pudo cambiar otra vez mientras esperaba la respuesta: si ya no
      // es el de la petición, el resultado es de otro grado y no debe pisar nada.
      if (grado !== selectedGrado) return;
      secciones = data;
      if (data.length > 0) {
        const stillExists = data.some(s => s.id === selectedSeccion);
        if (!stillExists) selectedSeccion = data[0].id;
      } else selectedSeccion = 0;
      filtersRef = { ano: selectedAno, corte: selectedCorte, colegio: selectedColegio, asignatura: selectedAsignatura, grado: selectedGrado, seccion: selectedSeccion, sexo: selectedSexo };
      // NO se llama `loadNotas` ni `cargarActivosDeSeccion` acá: de ambas es
      // dueño un `$effect`. Llamarlas desde los dos lados hacía doble trabajo
      // (el "Cargando" duplicado que se veía al cambiar de grado) y además con
      // datos cruzados.
      //
      // Antes se llamaba en ambos lados y al cambiar de grado se veía "Cargando"
      // dos veces seguidas (dos `loading = true` casi pegados). Peor todavía: la
      // primera de las dos corría con la sección VIEJA — `fetchSecciones` todavía
      // no había resuelto — así que pedía notas de un grado con una sección que ya
      // no le pertenecía, y esa respuesta vieja se pintaba un instante antes de
      // que llegara la buena.
    } catch (error) { console.error("Error fetching secciones:", error); }
  }

  /**
   * Completa `unidadNumero` con la unidad del currículo oficial cuando la fila
   * del indicador no la trae: la sincronización de Evaluaciones escribe ese
   * campo, y si no se corrió para el corte la columna queda en NULL y el chip
   * de unidad no se pinta. Es solo lectura; no escribe en la base.
   */
  async function completarUnidadesCurriculo(data: Indicador[], gradoId: number, asignaturaId: number, corteId: number): Promise<Indicador[]> {
    if (!data.some(i => !i.unidadNumero || i.unidadNumero <= 0)) return data;
    const gradeName = grados.find(g => g.id === gradoId)?.nombre || '';
    const subjectName = asignaturas.find(a => a.id === asignaturaId)?.nombre || '';
    const corteNum = cortes.findIndex(c => c.id === corteId) + 1;
    if (!gradeName || !subjectName || corteNum <= 0) return data;
    const units = unitByOrden(await loadCurriculum(gradeName, subjectName), corteNum);
    if (units.size === 0) return data;
    return data.map(ind => {
      if (ind.unidadNumero && ind.unidadNumero > 0) return ind;
      const unidad = units.get(ind.orden);
      return unidad ? { ...ind, unidadNumero: unidad } : ind;
    });
  }

  /**
   * @param escribir `false` devuelve los indicadores SIN asignarlos a `indicadores`.
   *   Lo usa `loadNotas` para que las columnas nuevas y las filas nuevas caigan en
   *   el mismo lote de render (ver el comentario ahí). Con `true` se comporta como
   *   siempre: escribe y devuelve.
   */
  async function fetchConfiguracionEvaluacion(
    silent = false,
    escribir = true,
    filtros?: { ano: number; corte: number; asignatura: number; grado: number },
  ): Promise<Indicador[]> {
    const isActuallySilent = silent || nextRefreshSilent;
    if (!isActuallySilent) loading = true;
    // Explicit filters win over `filtersRef`: when `loadNotas` is called from a
    // rapid selector change, the shared ref may still describe the previous
    // corte for a tick, and this would fetch the wrong period's config.
    const { corte, asignatura, grado, ano } = filtros ?? {
      ano: filtersRef.ano, corte: filtersRef.corte,
      asignatura: filtersRef.asignatura, grado: filtersRef.grado,
    };
    try {
      const data = await bridge.invoke<Indicador[]>("get_evaluation_config", { gradoId: grado, asignaturaId: asignatura, corteEvaluativoId: corte, anoLectivoId: ano });
      const conUnidades = await completarUnidadesCurriculo(data, grado, asignatura, corte);
      if (escribir) indicadores = conUnidades;
      return conUnidades;
    } catch (error) {
      console.error("Error fetching evaluation config:", error);
      if (!silent) await bridge.emit("show-toast", { message: t('notas.error.cargaConfig', { msg: String(error) }), type: 'error' });
      return [];
    } finally { if (!silent) loading = false; }
  }

  /**
   * Hides the students who are not visible in the requested term.
   *
   * A student who transferred in mid-year is only registered in the terms the
   * user marked (Estudiantes → modal → "Cortes visibles"). No configuration at
   * all means "every term", which is the historical behavior and keeps old
   * students untouched. The term is matched by NAME because that is what the
   * sync protocol reconciles by.
   */
  async function filtrarPorCorteVisible(data: Estudiante[], corteId: number): Promise<Estudiante[]> {
    if (data.length === 0) return data;
    const nombreCorte = cortes.find(c => c.id === corteId)?.nombre?.trim() || '';
    if (!nombreCorte) return data;
    try {
      const config = await bridge.invoke<Record<string, string[]>>("get_estudiantes_cortes", {
        codigos: data.map(e => e.codigo).filter((c): c is string => !!c),
      });
      return data.filter(e => {
        const delEst = e.codigo ? config[e.codigo] : undefined;
        return !delEst || delEst.length === 0 || delEst.includes(nombreCorte);
      });
    } catch (e) {
      // Fail-open: a visibility read error must never empty the grade grid.
      console.error('[Notas] No se pudo leer la visibilidad por corte:', e);
      return data;
    }
  }

  async function fetchEstudiantes(currentIndicadores?: Indicador[], silent = false, preFetchedData?: { estudiantes: Estudiante[]; notas: { estudianteId: number; criterioId: number; valor: number }[] }, corteOverride?: number) {
    const isActuallySilent = silent || nextRefreshSilent;
    if (!isActuallySilent) loading = true;
    nextRefreshSilent = false;
    const indToUse = currentIndicadores || indicadores;
    const { corte, asignatura, grado, seccion, sexo } = filtersRef;
    // The corte comes from the caller when it was passed explicitly (loadNotas
    // captures it in the same gesture as the selector change). Without this, a
    // response for the previous period could be filtered/painted as if it were
    // the new one while the selector is changing quickly.
    const corteUsado = corteOverride ?? corte;
    // A newer load invalidates this response even if it reaches us later.
    const myLoadId = loadId;
    try {
      const [dataRaw, notasGuardadas] = preFetchedData
        ? [preFetchedData.estudiantes, preFetchedData.notas]
        : await Promise.all([
            bridge.invoke<Estudiante[]>("get_estudiantes_by_filters", { gradoId: grado, seccionId: seccion, anoLectivoId: selectedAno }),
            bridge.invoke<{ estudianteId: number; criterioId: number; valor: number }[]>("get_notas_by_filters", { gradoId: grado, seccionId: seccion, corteId: corteUsado, asignaturaId: asignatura, anoLectivoId: selectedAno })
          ]);
      const dataDelCorte = await filtrarPorCorteVisible(dataRaw, corteUsado);
      if (myLoadId !== loadId) return;
      const data = sexo ? dataDelCorte.filter(est => est.sexo === sexo) : dataDelCorte;
      estudiantes = data;
      const notasMap: Record<string, string> = {};
      const cuantitativasMap: Record<number, Record<number, number>> = {};
      data.forEach(est => { cuantitativasMap[est.id] = {}; });
      // Índice de criterios por id construido UNA vez. Antes se hacía
      // `indToUse.flatMap(...).find(...)` por cada fila de nota, o sea una
      // lista nueva de criterios por nota (540 filas por corte y asignatura).
      const criteriosPorId = new Map<number, Criterio>();
      for (const ind of indToUse) for (const c of ind.criterios) criteriosPorId.set(c.id, c);
      let mappedCount = 0;
      let unmatchedCount = 0;
      let unmatchedSamples: { estudianteId: number; criterioId: number; valor: number }[] = [];
      notasGuardadas.forEach(n => {
        const key = `${n.estudianteId}-${n.criterioId}`;
        const criterio = criteriosPorId.get(n.criterioId);
        if (criterio) {
          mappedCount++;
          const candidates = [
            { grade: 'AA', saved: Math.round(criterio.puntajeMaximo * (notaMapping.AA || 1.0)) },
            { grade: 'AS', saved: Math.round(criterio.puntajeMaximo * (notaMapping.AS || 0.85)) },
            { grade: 'AF', saved: Math.round(criterio.puntajeMaximo * (notaMapping.AF || 0.65)) },
            { grade: 'AI', saved: Math.round(criterio.puntajeMaximo * (notaMapping.AI || 0.40)) },
          ];
          const match = candidates.find(c => c.saved === n.valor);
          let qualValue = match ? match.grade : "";
          if (!qualValue) {
            const ratio = n.valor / criterio.puntajeMaximo;
            if (ratio >= 0.90) qualValue = "AA";
            else if (ratio >= 0.70) qualValue = "AS";
            else if (ratio >= 0.50) qualValue = "AF";
            else if (ratio >= 0.30) qualValue = "AI";
          }
          if (qualValue) notasMap[key] = qualValue;
        } else {
          unmatchedCount++;
          if (unmatchedSamples.length < 5) unmatchedSamples.push({ estudianteId: n.estudianteId, criterioId: n.criterioId, valor: n.valor });
        }
        if (cuantitativasMap[n.estudianteId]) cuantitativasMap[n.estudianteId][n.criterioId] = n.valor;
      });
      if (isActuallySilent) { history = []; redoStack = []; claveUltimoPaso = null; savedBaseline = { ...notasMap }; hasUnsavedRef = false; }
      // Preservar el estudiante que el usuario está viendo durante refrescos
      // Se parte del índice ACTUAL: si la lista está igual, el usuario sigue en
      // el mismo estudiante aunque el efecto de "lista vacía" haya pasado por 0.
      const keepIdx = Math.min(Math.max(0, currentStudentIdx), Math.max(0, data.length - 1));
      notas = data.map(est => ({
        estudianteId: est.id,
        estudianteNombre: est.nombre,
        sexo: est.sexo,
        notas: cuantitativasMap[est.id] || {}
      }));
      notasCualitativas = { ...notasMap };
      if (keepIdx < data.length) currentStudentIdx = keepIdx;
      if (isActuallySilent) {
        setTimeout(() => {
          allCriterios.forEach((criterio, critIdx) => {
            data.forEach(est => {
              const key = `${est.id}-${criterio.id}`;
              const inputKey = `row-${est.id}-col-${critIdx}`;
              const inputEl = inputsRef.get(inputKey);
              if (inputEl) {
                const val = notasMap[key] || '';
                if (inputEl.value !== val) inputEl.value = val;
              }
            });
          });
        }, 100);
      }
    } catch (error) {
      console.error("Error fetching estudiantes:", error);
      if (!silent) await bridge.emit("show-toast", { message: t('notas.error.cargaEstudiantes', { msg: String(error) }), type: 'error' });
    } finally { if (!silent) loading = false; }
  }

  /**
   * Re-reads only the student list for the current filters, keeping the grades
   * the user has typed but not saved (`notasCualitativas`).
   *
   * Why it exists: a full `fetchEstudiantes` rebuilds the grid from the server,
   * so it cannot run while there are unsaved cells. Without this merge, a
   * `student-updated` that arrives while the page is dirty was simply deferred
   * and the new student stayed invisible until the app was restarted.
   */
  async function refreshStudentListKeepingDrafts() {
    const { grado, seccion } = filtersRef;
    if (!(grado > 0 && seccion > 0 && selectedAno > 0)) return;
    const currentLoadId = loadId;
    try {
      const dataRaw = await bridge.invoke<Estudiante[]>("get_estudiantes_by_filters", { gradoId: grado, seccionId: seccion, anoLectivoId: selectedAno });
      if (currentLoadId !== loadId) return;
      const dataDelCorte = await filtrarPorCorteVisible(dataRaw, filtersRef.corte);
      const data = selectedSexo ? dataDelCorte.filter(est => est.sexo === selectedSexo) : dataDelCorte;
      const prevById = new Map(notas.map(n => [n.estudianteId, n]));
      estudiantes = data;
      notas = data.map(est => {
        const prev = prevById.get(est.id);
        return { estudianteId: est.id, estudianteNombre: est.nombre, sexo: est.sexo, notas: prev ? prev.notas : {} };
      });
      if (data.length === 0) currentStudentIdx = 0;
    } catch (error) {
      console.error("Error refreshing student list:", error);
    }
  }

  // Save
  async function handleGuardarNotas() {
    if (soloLectura) return;
    if (notas.length === 0) { await bridge.emit("show-toast", { message: t('notas.sinEstudiantesGuardar'), type: 'info' }); return; }
    const saveCorteId = selectedCorte;
    const saveAsignaturaId = selectedAsignatura;
    const notasActualizadas = notas.map(notaEst => {
      const updatedNotas: Record<number, number> = { ...notaEst.notas };
      /** Criterios que quedaron vacios y hay que borrar de la BD. */
      const borrados: number[] = [];
      indicadoresSeccion.forEach(ind => { ind.criterios.forEach(crit => {
        const key = `${notaEst.estudianteId}-${crit.id}`;
        const qualValue = notasCualitativas[key];
        if (qualValue && ['AA', 'AS', 'AF', 'AI'].includes(qualValue)) {
          const percentage = notaMapping[qualValue];
          updatedNotas[crit.id] = Math.round(crit.puntajeMaximo * percentage);
        } else if (!qualValue) {
          // Celda vacia: si tenia algo guardado, la fila se borra de verdad. Antes
          // el upsert la dejaba intacta y la nota reaparecia al recargar.
          if (savedBaseline[key] || notaEst.notas[crit.id] !== undefined) {
            borrados.push(crit.id);
            // Si se enviara en `notas`, el upsert volveria a insertarla.
            delete updatedNotas[crit.id];
          }
        }
      }); });
      return { ...notaEst, notas: updatedNotas, borrados };
    });
    const hasIncomplete = Object.values(notasCualitativas).some(v => v === 'A');
    if (hasIncomplete) {
      await bridge.emit("show-toast", { message: t('notas.guardar.incompletas'), type: 'error' });
      return;
    }
    for (const notaEst of notasActualizadas) {
      for (const indicador of indicadoresSeccion) {
        if (!indicador.activo) continue;
        if (isQualitative) continue;
        const totalIndicador = calcularTotalIndicador(notaEst.notas, indicador);
        if (totalIndicador > 20) {
          await bridge.emit("show-toast", { message: t('notas.guardar.maxPts', { nombre: notaEst.estudianteNombre, pts: totalIndicador, n: indicador.orden }), type: 'error' });
          return;
        }
      }
    }
    const okGuardar = await bridge.dialog.ask(t('notas.guardar.confirmar'), { title: t('notas.guardar.titulo'), kind: "info", okLabel: t('comun.guardar'), cancelLabel: t('comun.cancelar') });
    if (!okGuardar) return;
    saving = true;
    try {
      const notasParaGuardar = notasActualizadas.map(notaEst => ({
        estudianteId: notaEst.estudianteId,
        notas: Object.entries(notaEst.notas).map(([criterioId, valor]) => ({ criterioId: parseInt(criterioId), valor })),
        borrados: notaEst.borrados
      }));
      const totalBorrados = notasActualizadas.reduce((a, n) => a + n.borrados.length, 0);
      await bridge.invoke("save_notas_estudiantes", { notas: notasParaGuardar, corteId: saveCorteId, asignaturaId: saveAsignaturaId });
      savedBaseline = { ...notasCualitativas };
      history = [];
      redoStack = [];
      claveUltimoPaso = null;
      hasUnsavedRef = false;
      if (pendingRefreshOnSave) { pendingRefreshOnSave = false; nextRefreshSilent = true; refreshTrigger++; }
      saving = false;
      await bridge.emit("show-toast", {
        message: totalBorrados > 0
          ? t('notas.guardar.okBorrados', { n: totalBorrados })
          : t('notas.guardar.okSimple'),
        type: 'success'
      });
      onDataChange('nota', { immediate: true });

      setTimeout(() => fetchEstudiantes(undefined, true), 200);
    } catch (error) {
      console.error("Error saving notes:", error);
      await bridge.emit("show-toast", { message: t('notas.guardar.error', { msg: String(error) }), type: "error" });
      saving = false;
    }
  }

  // Delete
  async function handleDeleteNotas() {
    if (soloLectura) return;
    if (deleteMode === 'student' && !deleteStudentId) { await bridge.emit("show-toast", { message: t('notas.del.selUnEstudiante'), type: "warning" }); return; }
    if (deleteMode === 'indicator' && !deleteIndicatorId) { await bridge.emit("show-toast", { message: t('notas.del.selUnIndicador'), type: "warning" }); return; }
    const mensaje = deleteMode === 'all'
      ? t('notas.del.confirmarTodas')
      : deleteMode === 'student'
        ? t('notas.del.confirmarEstudiante', { nombre: filteredNotas.find(n => n.estudianteId === deleteStudentId)?.estudianteNombre || '' })
        : t('notas.del.confirmarIndicador', { indicador: indicadores.find(i => i.id === deleteIndicatorId) ? t('notas.indicador', { n: indicadores.find(i => i.id === deleteIndicatorId)!.orden }) : t('notas.del.indicadorSel') });
    const ok = await bridge.dialog.ask(mensaje, { title: t('notas.del.confirmarTitulo'), kind: "warning", okLabel: t('notas.del.confirmarOk'), cancelLabel: t('comun.cancelar') });
    if (!ok) return;
    try {
      deleting = true;
      const delCorteId = selectedCorte;
      const delAsignaturaId = selectedAsignatura;
      await bridge.invoke<number>("delete_notas", {
        corteEvaluativoId: delCorteId,
        asignaturaId: delAsignaturaId,
        estudianteId: deleteMode === 'student' ? deleteStudentId : 0,
        criterioId: deleteMode === 'indicator' ? deleteIndicatorId : 0,
        gradoId: selectedGrado || 0,
        seccionId: selectedSeccion || 0,
      });
      showDeleteModal = false;
      await bridge.emit("show-toast", { message: t('notas.del.ok'), type: "success" });
      savedBaseline = {};
      history = [];
      redoStack = [];
      claveUltimoPaso = null;
      hasUnsavedRef = false;
      if (pendingRefreshOnSave) { pendingRefreshOnSave = false; nextRefreshSilent = true; refreshTrigger++; }
      onDataChange('nota', { immediate: true });
      setTimeout(() => fetchEstudiantes(undefined, true), 200);
    } catch (error) {
      console.error("Error deleting notas:", error);
      await bridge.emit("show-toast", { message: t('notas.del.error', { msg: String(error) }), type: "error" });
    } finally { deleting = false; }
  }

  // ── Instrumentos de evaluación ──
  // El TIPO de instrumento ya no se elige ni se deduce: lo define el usuario al
  // escoger un preset o una plantilla en el modal. `normTipo` queda solo como
  // saneamiento de la columna legada `indicador.instrumento` cuando el
  // generador tiene que caer al diseño por defecto.
  const normTipo = (v: any): InstrumentoTipo =>
    ['cotejo', 'escala', 'rubrica'].includes(v) ? v : 'escala';

  /** Letras del indicador para UN estudiante (solo notas REGISTRADAS, mayúsculas). */
  function letrasIndicadorDeEst(ind: Indicador, estId: number): string[] {
    return ind.criterios.map(c => (notasCualitativas[`${estId}-${c.id}`] || '').toUpperCase());
  }

  /** Puntos por sigla en un indicador (misma fórmula de la tabla de Reportes:
   *  pts redondeados por criterio según notaMapping; 0 si no hay nota). */
  function ptsIndicadorDeEst(ind: Indicador, estId: number): number {
    return ind.criterios.reduce((s, c) => {
      const qv = (notasCualitativas[`${estId}-${c.id}`] || '').toUpperCase();
      if (qv && ['AA', 'AS', 'AF', 'AI'].includes(qv)) return s + Math.round(c.puntajeMaximo * (notaMapping[qv] || 0));
      return s;
    }, 0);
  }

  /** Total del indicador "pts + sigla" (ej. "17 AS"); vacío si no hay notas. */
  function totalIndText(ind: Indicador, estId: number): string {
    const letras = letrasIndicadorDeEst(ind, estId);
    const validas = letras.filter(l => ['AA', 'AS', 'AF', 'AI'].includes(l));
    if (validas.length === 0) return '';
    const pts = ptsIndicadorDeEst(ind, estId);
    const sigla = calcularNotaCualitativaFinal(validas);
    return sigla ? `${pts} ${sigla}` : String(pts);
  }

  /** Nota Final del corte "pts + sigla": todos los indicadores ACTIVOS de la
   *  sección, igual que la NF de la registrar. Vacía si no hay notas. */
  function nfText(estId: number): string {
    const activos = activeIndicadores;
    if (activos.length === 0) return '';
    const letras = activos.flatMap(i => i.criterios.map(c => (notasCualitativas[`${estId}-${c.id}`] || '').toUpperCase()));
    const validas = letras.filter(l => ['AA', 'AS', 'AF', 'AI'].includes(l));
    if (validas.length === 0) return '';
    const pts = activos.reduce((s, i) => s + ptsIndicadorDeEst(i, estId), 0);
    const sigla = calcularNotaCualitativaFinal(validas);
    return sigla ? `${pts} ${sigla}` : String(pts);
  }

  /**
   * Puntos de UN criterio para un estudiante con la convención de la tabla:
   *  - CUALITATIVO (grado/sección/asignatura cualitativa) → solo la sigla.
   *  - Normal → puntos + sigla, p. ej. "8 (AA)".
   * '' si no hay nota. Es el token {TC_k}.
   */
  function tcCriterioDeEst(c: Criterio, estId: number): string {
    const qv = (notasCualitativas[`${estId}-${c.id}`] || '').toUpperCase();
    if (!qv || !['AA', 'AS', 'AF', 'AI'].includes(qv)) return '';
    if (isQualitative) return qv;
    const pts = Math.round(c.puntajeMaximo * (notaMapping[qv] || 0));
    return `${pts} (${qv})`;
  }

  /** Colores del sistema para el instrumento: sigla de nota → color y fuente
   *  por sexo. Sin esto el PDF sale en negro. */
  function coloresInstrumento() {
    const porLetra: Record<string, string> = {};
    for (const g of gradeConfigs) porLetra[g.id] = g.color;
    const sx = coloresSexo();
    return {
      porLetra,
      sexoM: sx.m,
      sexoF: sx.f,
      // Escala configurada (sigla/nombre/mínimo) para la leyenda del instrumento.
      escala: gradeConfigs.map(g => ({ id: g.id, nombre: g.nombre, minimo: g.minimo })),
    };
  }

  function buildInstrumentoInput(ind: Indicador): InstrumentoInput {
    const estudiantes_input = estudiantes.map(est => {
      const letras = letrasIndicadorDeEst(ind, est.id);
      const validas = letras.filter(l => ['AA', 'AS', 'AF', 'AI'].includes(l));
      return {
        id: est.id,
        nombre: est.nombre,
        sexo: (est as any).sexo || '',
        letras,
        valoracion: calcularNotaCualitativaFinal(validas),
        total: totalIndText(ind, est.id),
        nf: nfText(est.id),
        tcs: ind.criterios.map(c => tcCriterioDeEst(c, est.id)),
      };
    });
    return {
      tipo: normTipo((ind as any).instrumento),
      orden: ind.orden,
      descripcion: ind.descripcion,
      criterios: ind.criterios.map(c => ({ orden: c.orden, descripcion: c.descripcion, puntajeMaximo: c.puntajeMaximo })),
      estudiantes: estudiantes_input,
      // Lógica de negocio: grado/asignatura cualitativos → escala sin AI.
      cualitativo: isQualitative,
      colores: coloresInstrumento(),
      meta: {
        colegio: colegios.find(c => c.id === selectedColegio)?.nombre || '',
        ano: anos.find(a => a.id === selectedAno)?.nombre || '',
        corte: cortes.find(c => c.id === selectedCorte)?.nombre || '',
        asignatura: asignaturas.find(a => a.id === selectedAsignatura)?.nombre || '',
        grado: grados.find(g => g.id === selectedGrado)?.nombre || '',
        seccion: secciones.find(s => s.id === selectedSeccion)?.nombre || '',
      },
    };
  }

  async function generarPDFInstrumento(ind: Indicador) {
    generatingPdf = true;
    try {
      // El PDF de rúbrica forcing vertical; el resto horizontal — salvo que la
      // plantilla del constructor fuerce otra cosa (orientacion).
      const input = buildInstrumentoInput(ind);
      const pl = plantillaDeIndicador(ind);
      if (pl) input.plantilla = pl.def;
      const { ruta, carpeta } = await generarInstrumentoPDF(input);
      await bridge.emit("show-toast", {
        message: t('notas.inst.pdfOk', { ruta: 'Documents/School Tracker/Instrumentos' }),
        type: "success",
        accion: repIsAndroid || !carpeta ? undefined : { label: t('rep.export.abrirCarpeta'), ruta: carpeta },
      });
      console.debug('[Instrumentos] PDF:', ruta);
    } catch (e) {
      console.error('[Instrumentos] Error:', e);
      await bridge.emit("show-toast", { message: t('notas.inst.errorPdf', { msg: String(e) }), type: "error" });
    } finally { generatingPdf = false; }
  }

  async function generarTodosInstrumentos() {
    if (indicadores.length === 0) return;
    generatingPdf = true;
    try {
      const inputs = indicadores.map(ind => {
        const input = buildInstrumentoInput(ind);
        const pl = plantillaDeIndicador(ind);
        if (pl) input.plantilla = pl.def;
        return input;
      });
      const { carpeta } = await generarInstrumentosTodosPDF(inputs);
      await bridge.emit("show-toast", {
        message: t('notas.inst.todosOk', { n: inputs.length }),
        type: "success",
        accion: repIsAndroid || !carpeta ? undefined : { label: t('rep.export.abrirCarpeta'), ruta: carpeta },
      });
    } catch (e) {
      console.error('[Instrumentos] Error generación masiva:', e);
      await bridge.emit("show-toast", { message: t('notas.inst.errorTodos', { msg: String(e) }), type: "error" });
    } finally { generatingPdf = false; }
  }

  function registerInput(node: HTMLInputElement, key: string) {
    inputsRef.set(key, node);
    return { destroy() { inputsRef.delete(key); } };
  }

  // Effects
  $effect(() => {
    const root = document.documentElement;
    root.style.setProperty('--highlight-color', highlightColor);
    const hex = highlightColor.replace('#', '');
    const r = parseInt(hex.substring(0, 2), 16);
    const g = parseInt(hex.substring(2, 4), 16);
    const b = parseInt(hex.substring(4, 6), 16);
    root.style.setProperty('--highlight-bg', `rgba(${r}, ${g}, ${b}, 0.2)`);
  });

  $effect(() => {
    filtersRef = { ano: selectedAno, corte: selectedCorte, colegio: selectedColegio, asignatura: selectedAsignatura, grado: selectedGrado, seccion: selectedSeccion, sexo: selectedSexo };
    currentStudentIdx = 0;
  });

  $effect(() => {
    const s = searchTerm;
    currentStudentIdx = 0;
  });

  /**
   * Reencuadre del índice cuando la lista cambia de tamaño.
   *
   * ⚠️ NO se vuelve a 0 cuando la lista queda VACÍA. Antes sí, y ese era el bug
   * "después de tocar una nota el carrusel vuelve al primer estudiante": durante
   * el refresco silencioso la lista pasa por un instante sin filas, el effect la
   * ve vacía y pone el índice en 0; cuando las filas vuelven, el `keepIdx` de
   * `fetchEstudiantes` ya parte de 0 y no hay forma de recuperar la posición.
   *
   * El reinicio por cambio de FILTRO es otro effect (más arriba), que es donde
   * corresponde: si el filtro no cambió, la posición del estudiante se respeta.
   */
  $effect(() => {
    const n = filteredNotas;
    if (n.length > 0 && currentStudentIdx > n.length - 1) {
      currentStudentIdx = n.length - 1;
    }
    if (currentStudentIdx < 0) currentStudentIdx = 0;
  });

  $effect(() => {
    if (selectedColegio && selectedAno) {
      grados = [];
      asignaturas = [];
      secciones = [];
      selectedGrado = 0;
      selectedSeccion = 0;
      selectedAsignatura = 0;
      estudiantes = [];
      notas = [];
      fetchGradosYAsignaturas();
    } else {
      grados = [];
      asignaturas = [];
      selectedGrado = 0;
      selectedAsignatura = 0;
    }
  });

  $effect(() => {
    if (selectedGrado && selectedColegio && selectedAno) { fetchSecciones(); }
    else { secciones = []; selectedSeccion = 0; }
  });

  /**
   * Los activos por sección se releen SOLO cuando cambia la SECCIÓN.
   *
   * Antes no existía este efecto: los activos se cargaban únicamente dentro de
   * `fetchSecciones`, que se dispara al cambiar GRADO. Elegir otra sección desde
   * su dropdown no recargaba nada, así que la tabla seguía mostrando las
   * excepciones de la sección anterior — y como `idsActivosSeccion` es la fuente
   * de `indicadoresSeccion`, las columnas quedaban apagadas (o prendidas) según los
   * datos de otra sección.
   *
   * Solo mira `selectedSeccion` a propósito: los cambios de grado, colegio,
   * asignatura o corte ya pasan por `fetchSecciones` o por el `$effect` de
   * `loadNotas`, y duplicar la llamada ahí reintroduciría la doble carga que se
   * acaba de eliminar. Además vuelve a `null` mientras no haya filtro completo, en
   * vez de dejar los datos de la sección anterior pegados.
   */
  $effect(() => {
    const seccion = selectedSeccion;
    const colegio = selectedColegio;
    const grado = selectedGrado;
    const asignatura = selectedAsignatura;
    const corte = selectedCorte;
    if (seccion > 0 && colegio > 0 && grado > 0 && asignatura > 0 && corte > 0) {
      // ⚠️ Se invalidan los ids ANTES de pedir los nuevos. Es lo que hace que
      // cambiar de corte no apague todas las columnas.
      //
      // Sin esto pasaba esto: al cambiar de corte, `indicadores` seguía con la
      // lista del corte ANTERIOR mientras `idsActivosSeccion` ya traía los ids
      // del corte NUEVO. Como `indicadoresSeccion` mapeaindicator por indicador
      // buscando su id en esa lista, ninguno coincidía y TODOS quedaban con
      // `activo: false`. Se veía la tabla entera apagada y sin sumar.
      //
      // Ponerlo en `null` hace que en esa ventana se use el global, que siempre
      // es coherente con `indicadores` (vienen de la misma consulta). Cuando
      // llega la respuesta real se reemplaza.
      idsActivosSeccion = null;
      untrack(() => cargarActivosDeSeccion(seccion));
    } else {
      idsActivosSeccion = null;
    }
  });

  /**
   * Cambio de GRADO desde el dropdown.
   *
   * La sección se invalida en el MISMO gesto, antes de que corran los efectos.
   * Sin esto, `selectedGrado` cambia y el `$effect` de carga ve la sección
   * VIEJA (todavía no llegó la nueva de `fetchSecciones`) y dispara `loadNotas`
   * con un par grado/sección incoherente: se pintaban las notas de una sección
   * que ya no pertenece al grado elegido, y después se recargaba con la correcta.
   *
   * Ponerla en 0 hace que el guard de `loadNotas` (`seccion > 0`) corte la carga
   * intermedia. La tabla se vacía en vez de mostrar datos de otro grado.
   */
  function cambiarGrado(grado: number) {
    if (grado === selectedGrado) return;
    localStorage.setItem('notas-last-grado', String(grado));
    // Orden importante: primero se limpia el par, después se cambia el grado.
    // Al revés, el efecto vería grado nuevo + sección vieja.
    selectedSeccion = 0;
    selectedGrado = grado;
  }

  async function loadNotas(ano: number, corte: number, colegio: number, asignatura: number, grado: number, seccion: number) {
    if (!(ano > 0 && corte > 0 && colegio > 0 && asignatura > 0 && grado > 0 && seccion > 0)) {
      console.debug(`[NotasPage] loadNotas SKIPPED: ano=${ano} corte=${corte} colegio=${colegio} asignatura=${asignatura} grado=${grado} seccion=${seccion}`);
      return;
    }
    /**
     * Guarda de deduplicación por juego de filtros.
     *
     * Varios effects escriben en estos mismos estados (los de catálogos, el de
     * secciones, el de la visibilidad) y Svelte los agrupa en un único lote, así
     * que una sola interacción puede alcanzar a este `$effect` con el MISMO par
     * ano/corte/colegio/asignatura/grado/seccion dos veces. Cada pasada prendía
     * `loading` otra vez y se veía el "Cargando" duplicado.
     *
     * La guarda es INCONDICIONAL, sin mirar `loading`: si el par es idéntico al
     * de la carga anterior, es que NINGUNA de las seis dependencias cambió (este
     * `$effect` solo corre cuando cambia alguna), o sea que repetir la carga no
     * puede dar un resultado distinto. Y si lo que se repite es el mismo efecto en
     * el mismo lote, la carga anterior ni siquiera terminó — `loading` ya volvió
     * a `false` y una guarda que lo mirara dejaría pasar la segunda.
     *
     * Un cambio real (otro grado, otra sección…) produce OTRA clave y la carga
     * sigue. El `loadId` de abajo ya invalida las respuestas que queden atrás.
     */
    const clave = `${ano}|${corte}|${colegio}|${asignatura}|${grado}|${seccion}`;
    if (clave === ultimaCargaClave) return;
    ultimaCargaClave = clave;
    console.debug(`[NotasPage] loadNotas CALLED: ano=${ano} corte=${corte} colegio=${colegio} asignatura=${asignatura} grado=${grado} seccion=${seccion}`);
    const currentLoadId = ++loadId;
    loading = true;
    try {
      const [currentIndicadores, estudiantesData, notasData] = await Promise.all([
        fetchConfiguracionEvaluacion(true, false, { ano, corte, asignatura, grado }),
        bridge.invoke<Estudiante[]>("get_estudiantes_by_filters", { gradoId: grado, seccionId: seccion, anoLectivoId: ano }),
        bridge.invoke<{ estudianteId: number; criterioId: number; valor: number }[]>("get_notas_by_filters", { gradoId: grado, seccionId: seccion, corteId: corte, asignaturaId: asignatura, anoLectivoId: ano })
      ]);
      if (currentLoadId !== loadId) return;
      // Las columnas (`indicadores`) se escriben acá y no dentro de
      // fetchConfiguracionEvaluacion a propósito. Ahí quedaban en un lote de render
      // ANTERIOR al de `fetchEstudiantes`, y como hay un `await` de por medio Svelte
      // no los agrupaba: al cambiar de sección se veía la tabla con los
      // indicadores de la sección nueva arriba y las notas de la anterior abajo,
      // y recién en el segundo render aparecía todo junto. Ahora ambas
      // escrituras caen en el mismo tick.
      indicadores = currentIndicadores;
      await fetchEstudiantes(currentIndicadores, true, { estudiantes: estudiantesData, notas: notasData }, corte);
      if (currentLoadId !== loadId) return;
      history = [];
      redoStack = [];
      claveUltimoPaso = null;
    } catch (error) {
      console.error("Error loading data:", error);
      if (currentLoadId === loadId) await bridge.emit("show-toast", { message: t('notas.error.cargaDatos', { msg: String(error) }), type: 'error' });
    } finally { if (currentLoadId === loadId) loading = false; }
  }

  $effect(() => {
    const ano = selectedAno;
    const corte = selectedCorte;
    const colegio = selectedColegio;
    const asignatura = selectedAsignatura;
    const grado = selectedGrado;
    const seccion = selectedSeccion;
    if (ano > 0 && corte > 0 && colegio > 0 && asignatura > 0 && grado > 0 && seccion > 0) {
      loadNotas(ano, corte, colegio, asignatura, grado, seccion);
    } else if (grado > 0 && seccion === 0) {
      // Filtro incompleto (típicamente al cambiar de grado: `cargarGrado` deja la
      // sección en 0 hasta que `fetchSecciones` responda). Se vacían las filas para
      // que no queden notas del grado anterior bajo los indicadores nuevos, y NO se
      // prende `loading`: no hay ninguna carga en curso.
      loadId++;
      ultimaCargaClave = '';
      estudiantes = [];
      notas = [];
      indicadores = [];
      loading = false;
    }
  });

  $effect(() => {
    if (refreshTrigger > 0 && !hasUnsavedRef && !loading && selectedAno > 0 && selectedCorte > 0 && selectedColegio > 0 && selectedAsignatura > 0 && selectedGrado > 0 && selectedSeccion > 0) {
      refreshTrigger = 0;
      fetchEstudiantes(undefined, true);
    }
  });

  // Refresco silencioso al volver a verse (transición oculto → visible)
  let wasVisible = visible;
  $effect(() => {
    const nowVisible = visible;
    const prev = wasVisible;
    wasVisible = nowVisible;
    if (!nowVisible || prev) return;
    if (!(selectedAno > 0 && selectedCorte > 0 && selectedColegio > 0 && selectedAsignatura > 0 && selectedGrado > 0 && selectedSeccion > 0)) return;
    if (hasUnsavedRef) { void refreshStudentListKeepingDrafts(); return; }
    nextRefreshSilent = true;
    refreshTrigger++;
  });

  onMount(() => {
    fetchGradeConfigs();
    fetchMultiplicadores();
    fetchCatalogs();
    // Cargar configuraciones syncronizables
    loadAppSettings().then(s => {
      highlightColor = s.highlightColor;
      showAnoDropdown = s.showAnoDropdown;
      notasInputMode = s.notasInputMode ?? 'mouse';
    });
    const unsubSettings = onAppSettingsChange(s => {
      highlightColor = s.highlightColor;
      showAnoDropdown = s.showAnoDropdown;
      notasInputMode = s.notasInputMode ?? 'mouse';
    });

    const checkMobile = () => {
      const portrait = window.innerHeight > window.innerWidth;
      // En Android: portrait => vista de cards; landscape => vista desktop (tabla).
      // En el resto: responsivo por ancho.
      isMobile = isAndroid ? portrait : (window.innerWidth <= 768);
    };
    checkMobile();
    window.addEventListener('resize', checkMobile);

    const onResizeScrollArea = () => updateNotasScrollHeight();
    window.addEventListener('resize', onResizeScrollArea);
    window.visualViewport?.addEventListener('resize', onResizeScrollArea);

    // Safety: force load if catalogs chain didn't trigger it
    const forceLoadTimer = setTimeout(() => {
      if (selectedAno > 0 && selectedCorte > 0 && selectedColegio > 0 && selectedAsignatura > 0 && selectedGrado > 0 && selectedSeccion > 0 && estudiantes.length === 0) {
        console.debug('[NotasPage] Force-loading notas (fallback timer)');
        nextRefreshSilent = true;
        refreshTrigger++;
      }
    }, 2000);

    // Keyboard shortcuts
    const handleKeyDownGlobal = (e: KeyboardEvent) => {
      if (soloLectura) return;
      if (e.ctrlKey && e.key === 'z') { e.preventDefault(); undo(); }
      else if (e.ctrlKey && e.key === 'y') { e.preventDefault(); redo(); }
      else if (e.ctrlKey && e.key === 'g') { e.preventDefault(); handleGuardarNotas(); }
    };
    window.addEventListener('keydown', handleKeyDownGlobal);

    // Event listeners
    let studentTimeout: ReturnType<typeof setTimeout>;
    let notasTimeout: ReturnType<typeof setTimeout>;
    let catalogTimeout: ReturnType<typeof setTimeout>;

    const u1 = bridge.on("student-updated", () => {
      clearTimeout(studentTimeout);
      studentTimeout = setTimeout(() => {
        if (hasUnsavedRef) {
          // A full reload would discard the typed grades, but the new student has
          // to appear anyway: merge the server list and keep `notasCualitativas`.
          pendingRefreshOnSave = true;
          void refreshStudentListKeepingDrafts();
          return;
        }
        nextRefreshSilent = true;
        refreshTrigger++;
      }, 500);
    });

    const u2 = bridge.on("notas-updated", () => {
      if (hasUnsavedRef) { pendingRefreshOnSave = true; return; }
      clearTimeout(notasTimeout);
      notasTimeout = setTimeout(() => { nextRefreshSilent = true; refreshTrigger++; }, 500);
    });

    const u3 = bridge.on("catalog-updated", () => {
      if (hasUnsavedRef) { pendingRefreshOnSave = true; return; }
      clearTimeout(catalogTimeout);
      catalogTimeout = setTimeout(async () => {
        // Follow the newly activated school year before refreshing the table.
        await fetchCatalogs(true);
        nextRefreshSilent = true;
        refreshTrigger++;
      }, 500);
    });

    // Grade config listener
    const u4 = bridge.on("grade-configs-updated", () => fetchGradeConfigs());
    const u5 = bridge.on("highlight-color-updated", (payload: any) => { highlightColor = payload; });
    const u6 = bridge.on("indicadores-updated", async () => {
      const newInd = await fetchConfiguracionEvaluacion(true);
      await fetchEstudiantes(newInd, true);
    });

    // A year's enabled periods can change from Settings or another device.
    const uCortes = bridge.on("cortes-ano-updated", () => { void recargarCortesDelAno(); });

    const onSync = () => {
      // El bloqueo del corte viaja por `app_settings`: releerlo tras cada pull
      // es lo que evita que otro equipo siga editando un corte ya finalizado.
      finalizadoVersion++;
      if (hasUnsavedRef) return;
      // Enabled periods per year also travel in `app_settings`.
      void recargarCortesDelAno();
      clearTimeout(notasTimeout);
      notasTimeout = setTimeout(() => { nextRefreshSilent = true; refreshTrigger++; }, 300);
    };
    window.addEventListener('schooltracker-sync', onSync);

    // Resume after the app was in the background: the OS pauses the WebView, so
    // a `student-updated` emitted while suspended is gone. The tab transition
    // effect does not fire here (the tab never changed), only this one does.
    const onVisibilityChange = () => {
      if (document.hidden) return;
      if (!(selectedAno > 0 && selectedCorte > 0 && selectedColegio > 0 && selectedAsignatura > 0 && selectedGrado > 0 && selectedSeccion > 0)) return;
      if (hasUnsavedRef) { void refreshStudentListKeepingDrafts(); return; }
      nextRefreshSilent = true;
      refreshTrigger++;
    };
    document.addEventListener('visibilitychange', onVisibilityChange);

    return () => {
      unsubSettings();
      clearTimeout(forceLoadTimer);
      window.removeEventListener('resize', checkMobile);
      window.removeEventListener('resize', onResizeScrollArea);
      window.visualViewport?.removeEventListener('resize', onResizeScrollArea);
      window.removeEventListener('keydown', handleKeyDownGlobal);
      window.removeEventListener('schooltracker-sync', onSync);
      document.removeEventListener('visibilitychange', onVisibilityChange);
      try {
        if (screen.orientation && ('unlock' in screen.orientation)) {
          // @ts-ignore
          screen.orientation.unlock();
        }
      } catch (err) { console.warn("No se pudo desbloquear la orientación:", err); }
      u1.then(f => f());
      u2.then(f => f());
      u3.then(f => f());
      u4.then(f => f());
      u5.then(f => f());
      u6.then(f => f());
      uCortes.then(f => f());
    };
  });

// ===========================================================================
// Report half - READ-ONLY report mode ("reportes"), formerly ReportesPage.svelte.
// Every local here is prefixed with "rep" because both halves live in one
// component: they read different sources and keep their own filters. Shared
// with the grade-entry half: searchTerm, showAnoDropdown, gradeConfigs,
// multiplicadores, notaMapping and the qualitative-scale helpers.
// ===========================================================================

  interface EstudianteRep { id: number; nombre: string; sexo: string; grado: string; seccion: string; }
  /**
   * Nota de UN periodo para un estudiante. `valor` son puntos (cuantitativo) o
   * porcentaje 0-100 (cualitativo), `max` el máximo contra el que se colorea y
   * `label` la sigla (AA/AS/AF/AI).
   */
  interface PeriodoValor { valor: number; label: string; max: number; tiene: boolean }
  interface EstudianteReporte extends EstudianteRep {
    /** Nota final de cada corte, indexada por `corte_evaluativo.id`. */
    porCorte: Record<number, PeriodoValor>;
    sem1: PeriodoValor;
    sem2: PeriodoValor;
    notaFinal: number;
    notaFinalCualitativa?: string;
  }
  /** Columna del reporte: un corte, un semestre o la nota final. */
  interface PeriodoCol { id: string; nombre: string; color: string }


  let repAnos: CategoryItem[] = $state([]);
  let repCortes: CategoryItem[] = $state([]);
  let repColegios: CategoryItem[] = $state([]);
  let repAsignaturas: CategoryItem[] = $state([]);
  let repGrados: CategoryItem[] = $state([]);
  let repSecciones: CategoryItem[] = $state([]);

  let repSelectedAno = $state(0);
  let repSelectedColegio = $state(0);
  let repSelectedAsignatura = $state(0);
  let repSelectedGrado = $state(0);
  let repSelectedSeccion = $state(0);
  let repSelectedSexo = $state("");

  let repEstudiantes: EstudianteReporte[] = $state([]);
  let configIndicadores: Indicador[] = $state([]);
  let repLoading = $state(false);
  let repRefreshTrigger = $state(0);
  let repSilentRefresh = $state(false);
  /**
   * El reporte quedó desactualizado mientras estaba OCULTO. Cada refresco son
   * 13 consultas (4 cortes × configuración + notas + indicadores activos) y la
   * conexión de SQLite es única (`SetMaxOpenConns(1)`), así que refrescar el
   * reporte mientras el docente escribe en la grilla le roba turno a
   * `loadNotas`. Se marca y se relee al volver al modo reportes.
   */
  let repDirty = false;
  let activeSlide = $state<'estadisticas'>('estadisticas');
  let repIsMobile = $state(false);
  let repIsAndroid = $state(false);
  let reporteHtml: string | null = $state(null);
  let mostrarReporteHtml = $state(false);
  let reporteZoom = $state(1);
  const repIsAndroidMobile = $derived(repIsAndroid || (repIsMobile && !isWindows));
  /**
   * Orientación real del dispositivo. En Android el evento `resize` se dispara
   * al rotar, así que `checkMobile` ya la recalcula sin listener extra.
   */
  let repEsPortrait = $state(true);
  /**
   * "Boleta": el reporte en un teléfono VERTICAL se dibuja como una tarjeta por
   * estudiante en vez de la tabla.
   *
   * La tabla de 7 columnas (nombre + hasta 5 indicadores + NF) necesita
   * `min-width:max-content` para no aplastarse, así que en ~380px obliga a
   * scroll horizontal y solo se ven 2 columnas a la vez: para leer la fila
   * completa del estudiante hay que ir y volver. La boleta muestra todo el
   * estudiante de una y no tiene scroll horizontal.
   *
   * En HORIZONTAL (y en escritorio) sigue la tabla, que ahí sí entra. No es un
   * segundo diseño del dato: es el mismo `filteredReporte` con los mismos
   * helpers, otra presentación para otra geometría de pantalla.
   */
  const repEsBoleta = $derived(repIsAndroidMobile && repEsPortrait);
  let printHtml: string | null = $state(null);
  let exportandoMasivo = $state(false);
  let progresoMasivo = $state('');
  let repLoadId = 0;

  let repIsQualitative = $derived.by(() => {
    const grado = repGrados.find(g => g.id === repSelectedGrado);
    const asignatura = repAsignaturas.find(a => a.id === repSelectedAsignatura);
    return (grado?.cualitativo || false) || (asignatura?.cualitativo || false);
  });


  let filteredReporte = $derived.by(() => {
    if (!searchTerm) return repEstudiantes;
    const term = searchTerm.toLowerCase();
    return repEstudiantes.filter(est => est.nombre.toLowerCase().includes(term));
  });

  /**
   * Máximo TEÓRICO de UN periodo (un corte). La NF y los semestres son el
   * PROMEDIO de varios cortes, así que se colorean contra el máximo de un
   * corte, no contra la suma de la unión de indicadores (~400 con 4 cortes),
   * que los dejaría siempre en rojo. `fetchReporte` lo recalcula por corte.
   */
  let repMaxPeriodo = $state(0);

  // ── Columnas del reporte: cada corte + los dos semestres + la nota final ──
  // Una franja de color por columna, para distinguirlas de un vistazo. Los
  // semestres usan la MEZCLA de sus dos cortes (se leen como "el promedio de
  // esos dos") y la NF el acento primario, que es la columna que importa.
  const COLORES_CORTE = ['var(--info)', 'var(--success)', 'var(--warning)', 'var(--purple, #bf5af2)'];
  const COLOR_SEM1 = 'color-mix(in srgb, var(--info) 45%, var(--success))';
  const COLOR_SEM2 = 'color-mix(in srgb, var(--warning) 45%, var(--purple, #bf5af2))';
  const COLOR_NF = 'var(--primary-color)';

  const PERIODO_VACIO: PeriodoValor = { valor: 0, label: '-', max: 0, tiene: false };

  /**
   * Periodo especial: la tabla COMPLETA del panel (todos los cortes + los
   * semestres + la nota final). Es la única opción que usa la vista previa y
   * una opción más al exportar/copiar, para que el archivo se vea igual que la
   * pantalla.
   */
  const PERIODO_TODOS = 'TODOS';

  /**
   * Cortes que forman un semestre. Se resuelven por NOMBRE («1er», «2do»…) y no
   * por posición porque el catálogo es editable y el orden de las filas no
   * garantiza nada.
   */
  function idsSemestre(cual: '1S' | '2S'): number[] {
    const busca = (frag: string) => repCortes.find(c => c.nombre.toLowerCase().includes(frag))?.id;
    const ids = cual === '1S' ? [busca('1er'), busca('2do')] : [busca('3er'), busca('4to')];
    return ids.filter((x): x is number => !!x);
  }

  /** Columnas visibles: los cortes del catálogo + los semestres que existan + NF. */
  let repPeriodos = $derived.by((): PeriodoCol[] => {
    const cols: PeriodoCol[] = repCortes.map((c, i) => ({
      id: `c:${c.id}`,
      nombre: c.nombre,
      color: COLORES_CORTE[i % COLORES_CORTE.length],
    }));
    if (idsSemestre('1S').length > 0) cols.push({ id: '1S', nombre: t('rep.corte.1s'), color: COLOR_SEM1 });
    if (idsSemestre('2S').length > 0) cols.push({ id: '2S', nombre: t('rep.corte.2s'), color: COLOR_SEM2 });
    cols.push({ id: 'NF', nombre: t('rep.corte.nf'), color: COLOR_NF });
    return cols;
  });

  /** Valor de una columna para un estudiante. `id` = `c:<corteId>`, `1S`, `2S` o `NF`. */
  function valorDePeriodo(est: EstudianteReporte, id: string): PeriodoValor {
    if (id === '1S') return est.sem1;
    if (id === '2S') return est.sem2;
    if (id === 'NF') {
      const tiene = !!est.notaFinalCualitativa && est.notaFinalCualitativa !== '-';
      return { valor: est.notaFinal, label: est.notaFinalCualitativa ?? '-', max: repMaxPeriodo, tiene };
    }
    return est.porCorte[Number(id.slice(2))] ?? PERIODO_VACIO;
  }

  /** Texto de la celda: sigla en cualitativo, puntos + sigla en cuantitativo. */
  function textoPeriodo(p: PeriodoValor): string {
    if (!p.tiene) return '—';
    return repIsQualitative ? p.label : String(Math.round(p.valor));
  }

  /** Cortes que cubre un periodo (para exportar solo esa columna). */
  function cortesDePeriodo(id: string): number[] {
    if (id === PERIODO_TODOS) return repCortes.map(c => c.id);
    if (id === '1S') return idsSemestre('1S');
    if (id === '2S') return idsSemestre('2S');
    if (id === 'NF') return repCortes.map(c => c.id);
    return [Number(id.slice(2))];
  }


  let estudiantesConNotas = $derived(repEstudiantes.filter(e => e.notaFinal >= 0));
  let tieneEstudiantesConNotas = $derived(estudiantesConNotas.length > 0);
  let promedioGrupalNum = $derived.by(() => {
    if (!tieneEstudiantesConNotas) return 0;
    return estudiantesConNotas.reduce((s, e) => s + e.notaFinal, 0) / estudiantesConNotas.length;
  });
  let promedioGrupalLabel = $derived.by(() => {
    if (!tieneEstudiantesConNotas) return "-";
    if (repIsQualitative) return calcularNotaCualitativaFinal(estudiantesConNotas.map(e => e.notaFinalCualitativa || 'AI'));
    const lbl = getQualitativeLabel(promedioGrupalNum);
    return `${Math.round(promedioGrupalNum)}${lbl ? ` (${lbl})` : ''}`;
  });
  let promedioGrupalColor = $derived.by(() => {
    if (!tieneEstudiantesConNotas) return 'var(--text-muted)';
    let lab: string | undefined;
    if (repIsQualitative) lab = calcularNotaCualitativaFinal(estudiantesConNotas.map(e => e.notaFinalCualitativa || 'AI'));
    return getNoteColor(promedioGrupalNum, lab, repMaxPeriodo);
  });

  function getQualitativeLabel(score: number): string {
    if (!gradeConfigs || gradeConfigs.length === 0) return 'AI';
    const sortedConfigs = [...gradeConfigs].sort((a, b) => {
      if (b.minimo !== a.minimo) return b.minimo - a.minimo;
      return a.id.localeCompare(b.id);
    });
    const config = sortedConfigs.find(c => score >= c.minimo - 0.01);
    return config ? config.id : (gradeConfigs.find(c => c.id === 'AI')?.id || 'AI');
  }

  function getPorcentajeFinal(nota: number, maximo: number) {
    if (maximo <= 0) return 0;
    return (nota / maximo) * 100;
  }


  function getNoteColor(score: number, label?: string, maxScore?: number): string {
    if (repIsQualitative && label) {
      const config = gradeConfigs.find(c => c.id === label);
      if (config) return config.color;
    }
    if (gradeConfigs.length === 0) return score >= 60 ? 'var(--success)' : 'var(--danger)';
    const scorePercent = maxScore && maxScore > 0 ? (score / maxScore) * 100 : score;
    const sortedConfigs = [...gradeConfigs].sort((a, b) => b.minimo - a.minimo);
    const config = sortedConfigs.find(c => scorePercent >= c.minimo);
    return config ? config.color : 'var(--danger)';
  }

  function valorToQualitativo(valor: number, puntajeMaximo: number): string {
    const candidates = [
      { grade: 'AA' as const, saved: Math.round(puntajeMaximo * notaMapping.AA) },
      { grade: 'AS' as const, saved: Math.round(puntajeMaximo * notaMapping.AS) },
      { grade: 'AF' as const, saved: Math.round(puntajeMaximo * notaMapping.AF) },
      { grade: 'AI' as const, saved: Math.round(puntajeMaximo * notaMapping.AI) },
    ];
    const match = candidates.find(c => c.saved === Math.round(valor));
    if (match) return match.grade;
    const ratio = valor / (puntajeMaximo || 1);
    if (ratio >= 0.90) return 'AA';
    if (ratio >= 0.70) return 'AS';
    if (ratio >= 0.50) return 'AF';
    return 'AI';
  }

  /** Nombre legible de un periodo (`c:<id>`, `1S`, `2S`, `NF`, `TODOS`). */
  function nombrePeriodo(id: string): string {
    if (id === PERIODO_TODOS) return t('rep.corte.todos');
    return repPeriodos.find(p => p.id === id)?.nombre || '';
  }

  let selectedNames = $derived.by(() => {
    return {
      ano: repAnos.find(a => a.id === repSelectedAno)?.nombre || "",
      // El reporte ya no se filtra por corte: la tabla muestra todos los
      // periodos y el corte solo se elige al exportar.
      corte: t('rep.corte.todos'),
      colegio: repColegios.find(c => c.id === repSelectedColegio)?.nombre || "",
      asignatura: repAsignaturas.find(a => a.id === repSelectedAsignatura)?.nombre || "",
      grado: repGrados.find(g => g.id === repSelectedGrado)?.nombre || "",
      seccion: repSecciones.find(s => s.id === repSelectedSeccion)?.nombre || ""
    };
  });

  /** Subtítulo del botón "PDF colegio": a qué colegio aplica. */
  let subtituloColegio = $derived(selectedNames.colegio || t('rep.subtitulo.todosGrados'));
  /** Subtítulo del botón "Exportar Todo": cuántos colegios entran. */
  let subtituloTodos = $derived(
    repColegios.length === 0
      ? t('rep.subtitulo.todosColegios')
      : t(repColegios.length === 1 ? 'rep.subtitulo.colegio' : 'rep.subtitulo.colegios', { n: repColegios.length })
  );

  /**
   * Un cambio de datos (notas, estudiantes, catálogos, sync) invalida el
   * reporte. Si está a la vista se relee en silencio; si no, se marca sucio y
   * se relee al volver al modo reportes (ver `repDirty`).
   */
  function marcarReporteDirty() {
    if (enReporte) { repSilentRefresh = true; repRefreshTrigger++; }
    else repDirty = true;
  }

  onMount(() => {
    const checkMobile = () => { repIsMobile = window.innerWidth <= 768; repIsAndroid = /Android/i.test(navigator.userAgent); repEsPortrait = window.innerHeight >= window.innerWidth; };
    checkMobile();
    window.addEventListener('resize', checkMobile);
    window.addEventListener('schooltracker-sync', marcarReporteDirty);
    // Cargar configuraciones syncronizables
    loadAppSettings().then(s => {
      showAnoDropdown = s.showAnoDropdown;
      notasInputMode = s.notasInputMode ?? 'mouse';
    });
    const unsubSettings = onAppSettingsChange(s => {
      showAnoDropdown = s.showAnoDropdown;
      notasInputMode = s.notasInputMode ?? 'mouse';
    });

    const unsubGradeConfigs = bridge.on("grade-configs-updated", async () => {
      try { gradeConfigs = await bridge.invoke<{ id: string; nombre: string; color: string; minimo: number }[]>("get_grade_configs"); } catch (e) { console.error("Error refreshing grade configs:", e); }
      try { multiplicadores = await bridge.invoke<{ id: string; multiplicador: number }[]>("get_multiplicadores"); } catch (e) { console.error("Error refreshing multiplicadores:", e); }
    });
    const unsubNotas = bridge.on("notas-updated", marcarReporteDirty);
    const unsubStudents = bridge.on("student-updated", marcarReporteDirty);
    const unsubCatalogs = bridge.on("catalog-updated", marcarReporteDirty);

    fetchInitialCatalogs();

    return () => {
      unsubSettings();
      window.removeEventListener('resize', checkMobile);
      window.removeEventListener('schooltracker-sync', marcarReporteDirty);
      window.removeEventListener('keydown', () => {});
      unsubGradeConfigs.then(f => f());
      unsubNotas.then(f => f());
      unsubStudents.then(f => f());
      unsubCatalogs.then(f => f());
    };
  });

  $effect(() => {
    if (repSelectedColegio > 0 && repSelectedAno > 0) repFetchGradosYAsignaturas();
    else { repGrados = []; repAsignaturas = []; repSelectedGrado = 0; repSelectedAsignatura = 0; }
  });

  $effect(() => {
    if (repSelectedGrado > 0 && repSelectedColegio > 0 && repSelectedAno > 0) repFetchSecciones();
    else { repSecciones = []; repSelectedSeccion = 0; }
  });

  $effect(() => {
    // Sin filtro de corte: la tabla muestra TODOS los periodos a la vez, así
    // que basta con tener el catálogo de cortes cargado.
    if (repCortes.length > 0 && repSelectedGrado > 0 && repSelectedSeccion > 0 && repSelectedAsignatura > 0) {
      if (repRefreshTrigger > 0) repRefreshTrigger = 0;
      const lid = ++repLoadId;
      if (!repSilentRefresh) repLoading = true;
      repSilentRefresh = false;
      fetchReporte(lid).finally(() => { if (repLoadId === lid) repLoading = false; });
    } else {
      repRefreshTrigger = 0;
      repEstudiantes = []; configIndicadores = []; repLoading = false; repSilentRefresh = false;
    }
  });

  // Refresco silencioso al volver a verse (transición oculto → visible)
  let repWasVisible = visible;
  $effect(() => {
    const nowVisible = visible;
    const prev = repWasVisible;
    repWasVisible = nowVisible;
    if (!nowVisible || prev) return;
    // Con el modo registro a la vista no se consulta nada: se marca sucio.
    if (!enReporte) { repDirty = true; return; }
    repSilentRefresh = true;
    repRefreshTrigger++;
  });

  // Al entrar al modo reportes, si quedó sucio se relee en silencio (sin
  // spinner: los datos viejos siguen en pantalla hasta que llegan los nuevos).
  $effect(() => {
    if (!enReporte || !repDirty) return;
    repDirty = false;
    repSilentRefresh = true;
    repRefreshTrigger++;
  });

  /**
   * Indicadores que suman en el colegio + seccion indicados (con la herencia
   * del global que aplica el backend). Devuelve null si el backend no
   * responde, para poder seguir con el `activo` global en vez de vaciar el
   * reporte. OJO: no usar `untrack` fuera de un efecto; aqui es una lectura normal.
   *
   * `corteId` es EXPLICITO a propósito. Antes usaba `selectedCorte`, que vale 0
   * cuando hay un corte agregado seleccionado (1S/2S/NF): la consulta volvía
   * vacía y el reporte sumaba todos los indicadores en vez de los activos,
   * descuadrando el máximo de puntos.
   */
  async function idsActivosDe(colegioId: number, seccionId: number, gradoId: number, corteId: number): Promise<number[] | null> {
    if (colegioId <= 0 || seccionId <= 0 || gradoId <= 0) return null;
    if (corteId <= 0) return null;
    try {
      return await bridge.invoke<number[]>('get_indicadores_activos_colegio_seccion', {
        colegioId,
        seccionId,
        gradoId,
        asignaturaId: repSelectedAsignatura,
        corteEvaluativoId: corteId
      });
    } catch (e) {
      console.error('[Reportes] No se pudieron cargar los indicadores activos:', e);
      return null;
    }
  }

  /**
   * Unión de los indicadores activos de los cortes que cubre el reporte.
   *
   * Cada corte tiene sus PROPIOS indicadores (ids distintos), así que en un
   * semestre entran los activos del 1er más los del 2do. El máximo de puntos
   * del reporte se recalcula a partir de ese conjunto (ver `maxPtsPar`), por
   * lo que un semestre puede legítimamente sumar 200 pts.
   *
   * Si ningún corte devuelve datos, se mantiene null para que el llamador use
   * el fallback por el flag `activo` global, como antes.
   */
  async function idsActivosDeCortes(
    colegioId: number, seccionId: number, gradoId: number, cortesIds: number[]
  ): Promise<number[] | null> {
    if (cortesIds.length === 1) return idsActivosDe(colegioId, seccionId, gradoId, cortesIds[0]);
    const porCorte = await Promise.all(
      cortesIds.map(cId => idsActivosDe(colegioId, seccionId, gradoId, cId))
    );
    if (porCorte.every(r => r === null)) return null;
    const union = new Set<number>();
    for (const r of porCorte) if (r) for (const id of r) union.add(id);
    return Array.from(union);
  }

  /** Todos los cortes del catálogo, en su orden. */
  function todosLosCortes(): number[] {
    return repCortes.map(c => c.id);
  }

  async function fetchInitialCatalogs() {
    try {
      const [anosData, cortesData, colegiosData, configsData] = await Promise.all([
        bridge.invoke<CategoryItem[]>("get_anos"),
        bridge.invoke<CategoryItem[]>("get_cortes"),
        bridge.invoke<CategoryItem[]>("get_colegios"),
        bridge.invoke<{ id: string; nombre: string; color: string; minimo: number }[]>("get_grade_configs"),
      ]);
      const activeAno = anosData.length > 0 ? (anosData.find(a => a.activo)?.id || anosData[0].id) : 0;
      const activeColegio = primerColegio(colegiosData)?.id || 0;
      repAnos = anosData;
      repCortes = cortesData;
      repColegios = colegiosData;
      gradeConfigs = configsData;
      try { multiplicadores = await bridge.invoke<{ id: string; multiplicador: number }[]>("get_multiplicadores"); } catch (e) { console.error("Error fetching multiplicadores:", e); }
      repSelectedAno = activeAno;
      repSelectedColegio = activeColegio;
    } catch (error) {
      console.error("Error fetching catalogs:", error);
      await bridge.emit("show-toast", { message: t('rep.error.catalogos', { msg: String(error) }), type: "error" });
    }
  }

  async function repFetchGradosYAsignaturas() {
    try {
      const [gradosData, asignaturasData] = await Promise.all([
        bridge.invoke<CategoryItem[]>("get_grados_by_colegio", { colegioId: repSelectedColegio, anoLectivoId: repSelectedAno }),
        bridge.invoke<CategoryItem[]>("get_subjects_by_colegio", { colegioId: repSelectedColegio }),
      ]);
      let finalAsignaturas = asignaturasData;
      if (asignaturasData.length === 0) {
        try { finalAsignaturas = await bridge.invoke<CategoryItem[]>("get_all_subjects"); } catch {}
      }
      repGrados = gradosData;
      if (gradosData.length > 0 && !gradosData.some(g => g.id === repSelectedGrado)) repSelectedGrado = gradosData[0].id || 0;
      else if (gradosData.length === 0) repSelectedGrado = 0;
      let filteredAsignaturas = finalAsignaturas;
      if (repSelectedGrado > 0) {
        try {
          const subjectsByGrade = await bridge.invoke<CategoryItem[]>("get_subjects_by_grade", { gradoId: repSelectedGrado });
          if (subjectsByGrade.length > 0) filteredAsignaturas = subjectsByGrade.filter(sg => finalAsignaturas.some(ca => ca.id === sg.id));
        } catch {}
      }
      repAsignaturas = filteredAsignaturas;
      if (filteredAsignaturas.length > 0 && !filteredAsignaturas.some(a => a.id === repSelectedAsignatura)) repSelectedAsignatura = filteredAsignaturas[0].id || 0;
      else if (filteredAsignaturas.length === 0) repSelectedAsignatura = 0;
    } catch (error) {
      console.error("Error fetching grados y asignaturas:", error);
      await bridge.emit("show-toast", { message: t('rep.error.gradosAsig', { msg: String(error) }), type: "error" });
    }
  }

  async function repFetchSecciones() {
    try {
      const data: CategoryItem[] = await bridge.invoke("get_secciones_by_grado_colegio", { gradoId: repSelectedGrado, colegioId: repSelectedColegio, anoLectivoId: repSelectedAno });
      repSecciones = data;
      if (data.length > 0 && !data.some(s => s.id === repSelectedSeccion)) repSelectedSeccion = data[0].id || 0;
      else if (data.length === 0) repSelectedSeccion = 0;
    } catch (error) {
      console.error("Error fetching secciones:", error);
      await bridge.emit("show-toast", { message: t('rep.error.secciones', { msg: String(error) }), type: "error" });
    }
  }

  async function fetchReporte(lid: number) {
    try {
      const cortesIds = todosLosCortes();
      if (cortesIds.length === 0) throw new Error(t('rep.error.cortes'));

      const indicadoresArrays = await Promise.all(cortesIds.map(cId =>
        bridge.invoke<Indicador[]>("get_evaluation_config", { gradoId: repSelectedGrado, asignaturaId: repSelectedAsignatura, corteEvaluativoId: cId, anoLectivoId: repSelectedAno })
      ));
      if (lid !== repLoadId) return;

      const mergedMap = new Map<number, { ind: Indicador; criteriaMap: Map<number, Criterio> }>();
      for (const arr of indicadoresArrays) {
        for (const ind of arr) {
          if (!mergedMap.has(ind.id)) {
            mergedMap.set(ind.id, { ind: { ...ind, criterios: [] }, criteriaMap: new Map() });
          }
          const entry = mergedMap.get(ind.id)!;
          for (const crit of ind.criterios) {
            if (!entry.criteriaMap.has(crit.id)) {
              entry.criteriaMap.set(crit.id, crit);
            }
          }
        }
      }
      const indicadoresBase: Indicador[] = Array.from(mergedMap.values()).map(entry => ({
        ...entry.ind,
        criterios: Array.from(entry.criteriaMap.values())
      }));

      if (indicadoresBase.length === 0) {
        configIndicadores = []; repEstudiantes = [];
        await bridge.emit("show-toast", { message: t('rep.error.sinIndicadores'), type: "warning" });
        return;
      }

      // Que indicators suman depende del COLEGIO, la SECCION y el CORTE. Con un
      // corte agregado se resuelve la unión de los activos de cada corte (ver
      // `idsActivosDeCortes`) y se sobrescribe `activo` para que todo lo de abajo
      // (totales, colores, columnas) use el mismo criterio que NotasPage.
      const idsSec = await idsActivosDeCortes(repSelectedColegio, repSelectedSeccion, repSelectedGrado, cortesIds);
      const indicadores: Indicador[] = (idsSec && idsSec.length > 0)
        ? indicadoresBase.map(i => ({ ...i, activo: idsSec.includes(i.id) }))
        : indicadoresBase;
      configIndicadores = indicadores.filter(ind => ind.activo);

      const results = await Promise.all([
        bridge.invoke<any[]>("get_estudiantes_by_filters", { gradoId: repSelectedGrado, seccionId: repSelectedSeccion, anoLectivoId: repSelectedAno }),
        ...cortesIds.map(cId => bridge.invoke<any[]>("get_notas_by_filters", { gradoId: repSelectedGrado, seccionId: repSelectedSeccion, corteId: cId, asignaturaId: repSelectedAsignatura }))
      ]);
      if (lid !== repLoadId) return;

      const listaEstudiantes = results[0];
      const todasLasNotas = results.slice(1);
      const notasGlobales: Record<number, Record<number, Record<number, number>>> = {};
      todasLasNotas.forEach((notasCorte, index) => {
        const cId = cortesIds[index];
        notasGlobales[cId] = {};
        notasCorte.forEach((n: any) => {
          if (!notasGlobales[cId][n.estudianteId]) notasGlobales[cId][n.estudianteId] = {};
          notasGlobales[cId][n.estudianteId][n.criterioId] = n.valor;
        });
      });

      // Máximo TEÓRICO de un corte, calculado con los indicadores de ESE corte
      // (`indicadoresArrays`, no la unión): sumar la unión daría ~400 con 4
      // cortes y los semestres saldrían todos en rojo. Es contra lo que se
      // colorean los agregados, que promedian puntos de varios cortes.
      const maxPorCorte: Record<number, number> = {};
      cortesIds.forEach((cId, i) => {
        const arr = (indicadoresArrays[i] || []) as Indicador[];
        const activos = (idsSec && idsSec.length > 0) ? arr.filter(ind => idsSec.includes(ind.id)) : arr.filter(ind => ind.activo);
        maxPorCorte[cId] = activos.reduce((t, ind) => t + ind.criterios.reduce((s, c) => s + (c.puntajeMaximo || 0), 0), 0);
      });
      const maxUnCorte = Math.max(0, ...Object.values(maxPorCorte));
      repMaxPeriodo = maxUnCorte;

      const reporte: EstudianteReporte[] = listaEstudiantes.map((est: any) => {
        // Nota final de CADA corte: se guardan todas para poder pintar una
        // columna por periodo en la misma tabla.
        const porCorte: Record<number, PeriodoValor> = {};
        cortesIds.forEach(cId => {
          const notasCriterios = notasGlobales[cId]?.[est.id] || {};
          let totalCorte = 0, totalMaximoCorte = 0;
          const labelsCualitativosCorte: string[] = [];
          indicadores.forEach(ind => {
            if (!ind.activo) return;
            ind.criterios.forEach(crit => {
              const valor = notasCriterios[crit.id];
              if (valor === undefined) return;
              totalCorte += valor;
              totalMaximoCorte += crit.puntajeMaximo;
              if (repIsQualitative) labelsCualitativosCorte.push(valorToQualitativo(valor, crit.puntajeMaximo));
            });
          });
          if (totalMaximoCorte === 0) {
            porCorte[cId] = { valor: 0, label: '-', max: 0, tiene: false };
            return;
          }
          const pct = (totalCorte / totalMaximoCorte) * 100;
          porCorte[cId] = {
            valor: repIsQualitative ? pct : Math.round(totalCorte),
            label: repIsQualitative ? calcularNotaCualitativaFinal(labelsCualitativosCorte) : getQualitativeLabel(pct),
            max: repIsQualitative ? 100 : totalMaximoCorte,
            tiene: true,
          };
        });

        /** Promedio de los cortes con notas (misma fórmula que la NF de antes). */
        const agregar = (ids: number[]): PeriodoValor => {
          const con = ids.filter(id => porCorte[id]?.tiene);
          if (con.length === 0) return { valor: 0, label: '-', max: maxUnCorte, tiene: false };
          const promedio = con.reduce((s, id) => s + porCorte[id].valor, 0) / con.length;
          const label = repIsQualitative
            ? calcularNotaCualitativaFinal(con.map(id => porCorte[id].label))
            : getQualitativeLabel(getPorcentajeFinal(promedio, maxUnCorte));
          return {
            valor: repIsQualitative ? promedio : Math.round(promedio),
            label,
            max: repIsQualitative ? 100 : maxUnCorte,
            tiene: true,
          };
        };

        const sem1 = agregar(idsSemestre('1S'));
        const sem2 = agregar(idsSemestre('2S'));
        const nf = agregar(cortesIds);

        return {
          ...est,
          porCorte,
          sem1,
          sem2,
          notaFinal: nf.valor,
          notaFinalCualitativa: nf.tiene ? nf.label : '-',
        };
      });

      repEstudiantes = repSelectedSexo ? reporte.filter(est => est.sexo === repSelectedSexo) : reporte;
    } catch (error) {
      console.error("Error fetching reporte:", error);
      await bridge.emit("show-toast", { message: t('rep.error.reporte', { msg: String(error) }), type: 'error' });
    }
  }


  /**
   * Genera un PDF por cada combinacion grado x seccion.
   *
   * - alcance 'colegio' (boton PDF): todos los grados del colegio filtrado.
   * - alcance 'todos'   (boton Exportar Todo): todos los colegios del ano y corte
   *   seleccionados, ignorando el filtro de colegio.
   */
  async function exportarPdfs(alcance: 'colegio' | 'todos', periodo: string) {
    const esTodos = alcance === 'todos';
    if (!repSelectedAno || !repSelectedAsignatura || (!esTodos && !repSelectedColegio)) {
      await bridge.emit("show-toast", { message: esTodos
        ? t('rep.export.sinAnoTodo')
        : t('rep.export.sinAnoColegio'), type: 'warning' });
      return;
    }
    const cortesIds = cortesDePeriodo(periodo);
    if (cortesIds.length === 0) {
      await bridge.emit("show-toast", { message: t('rep.export.sinCorte'), type: 'warning' });
      return;
    }
    const periodoNombre = nombrePeriodo(periodo);
    // "Todos los periodos": el archivo lleva las mismas columnas del panel
    // (cortes + semestres + NF) en vez de una sola.
    const esTodosPeriodos = periodo === PERIODO_TODOS;

    try {
      exportandoMasivo = true;
      progresoMasivo = t('inf.export.preparando');
      const names = selectedNames;
      const sanitize = (s: string) => s.replace(/[<>:"/\\|?*]/g, '_');
      // Destino: School Tracker/Notas/<Año Lectivo>/<Periodo - Asignatura>.
      const detalle = `${periodoNombre} - ${names.asignatura}`;
      const baseDir = await rutaExportAbsoluta('notas', names.ano, detalle);
      await bridge.fs.mkdir(baseDir, { recursive: true });

      // Colegios a recorrer: el filtrado, o todos los del catalogo.
      const colegiosScope: CategoryItem[] = esTodos
        ? repColegios
        : repColegios.filter(c => c.id === repSelectedColegio);
      if (colegiosScope.length === 0) {
        await bridge.emit("show-toast", { message: t('inf.export.sinColegios'), type: 'warning' });
        exportandoMasivo = false;
        return;
      }

      const pares: { colegioId: number; colegioNombre: string; gradoId: number; gradoNombre: string; seccionId: number; seccionNombre: string; cualitativo: boolean }[] = [];
      for (const col of colegiosScope) {
        const gradosList: CategoryItem[] = await bridge.invoke("get_grados_by_colegio", { colegioId: col.id, anoLectivoId: repSelectedAno });
        for (const grado of gradosList) {
          const seccionesList: CategoryItem[] = await bridge.invoke("get_secciones_by_grado_colegio", { gradoId: grado.id, colegioId: col.id, anoLectivoId: repSelectedAno });
          for (const sec of seccionesList) {
            pares.push({
              colegioId: col.id, colegioNombre: col.nombre,
              gradoId: grado.id!, gradoNombre: grado.nombre,
              seccionId: sec.id!, seccionNombre: sec.nombre,
              cualitativo: grado.cualitativo || false
            });
          }
        }
      }

      if (pares.length === 0) {
        await bridge.emit("show-toast", { message: t('inf.export.sinGrados'), type: 'warning' });
        exportandoMasivo = false;
        return;
      }

      let processed = 0;
      let copiados = 0;
      let fallaronDescargas = 0;
      for (const pair of pares) {
        processed++;
        progresoMasivo = t('rep.export.progreso', { p: `${processed}/${pares.length}`, col: pair.colegioNombre, grado: pair.gradoNombre, sec: pair.seccionNombre });

        const listaEstudiantes: any[] = await bridge.invoke("get_estudiantes_by_filters", { gradoId: pair.gradoId, seccionId: pair.seccionId, anoLectivoId: repSelectedAno });
        if (!listaEstudiantes || listaEstudiantes.length === 0) continue;

        const notasResults = await Promise.all(cortesIds.map(cId =>
          bridge.invoke<any[]>("get_notas_by_filters", { gradoId: pair.gradoId, seccionId: pair.seccionId, corteId: cId, asignaturaId: repSelectedAsignatura })
        ));

        const notasGlobales: Record<number, Record<number, Record<number, number>>> = {};
        notasResults.forEach((notasCorte, idx) => {
          const cId = cortesIds[idx];
          notasGlobales[cId] = {};
          notasCorte.forEach((n: any) => {
            if (!notasGlobales[cId][n.estudianteId]) notasGlobales[cId][n.estudianteId] = {};
            notasGlobales[cId][n.estudianteId][n.criterioId] = n.valor;
          });
        });

        const indicadoresArrays = await Promise.all(cortesIds.map(cId =>
          bridge.invoke<any[]>("get_evaluation_config", { gradoId: pair.gradoId, asignaturaId: repSelectedAsignatura, corteEvaluativoId: cId, anoLectivoId: repSelectedAno })
        ));

        // Indicadores que suman en este colegio + sección, POR CORTE: cada
        // corte tiene sus propios criterios, así que mezclarlos en una sola
        // lista sumaba solo los del primer corte.
        const idsSec = await idsActivosDeCortes(pair.colegioId, pair.seccionId, pair.gradoId, cortesIds);
        const indicadoresPorCorte: Record<number, any[]> = {};
        cortesIds.forEach((cId, i) => {
          const arr = (indicadoresArrays[i] || []) as any[];
          indicadoresPorCorte[cId] = (idsSec && idsSec.length > 0)
            ? arr.filter((ind: any) => idsSec.includes(ind.id))
            : arr.filter((ind: any) => ind.activo);
        });
        if (cortesIds.every(cId => (indicadoresPorCorte[cId] || []).length === 0)) continue;

        const esCualitativo = pair.cualitativo;
        /** Máximo de pts de UN corte de este par (para colorear el promedio). */
        const maxPtsPar = esCualitativo ? 0 : Math.max(...cortesIds.map(cId =>
          (indicadoresPorCorte[cId] || []).reduce((t: number, i: any) =>
            t + (i.criterios || []).reduce((s: number, c: any) => s + (c.puntajeMaximo || 0), 0), 0)));

        const reporteData = listaEstudiantes.map((est: any) => {
          // Nota de cada corte del periodo elegido, y su promedio: el mismo
          // número que muestra la columna del reporte.
          const porCorte: { valor: number; max: number; label: string; tiene: boolean }[] = [];
          cortesIds.forEach(cId => {
            const notasCriterios = notasGlobales[cId]?.[est.id] || {};
            let totalSuma = 0, totalMaximo = 0;
            const labelsCualitativos: string[] = [];
            (indicadoresPorCorte[cId] || []).forEach((ind: any) => {
              (ind.criterios || []).forEach((crit: any) => {
                const valor = notasCriterios[crit.id];
                if (valor === undefined) return;
                totalSuma += valor;
                totalMaximo += crit.puntajeMaximo || 0;
                if (esCualitativo) labelsCualitativos.push(valorToQualitativo(valor, crit.puntajeMaximo || 0));
              });
            });
            if (totalMaximo === 0) { porCorte.push({ valor: 0, max: 0, label: '-', tiene: false }); return; }
            const pct = (totalSuma / totalMaximo) * 100;
            porCorte.push({
              valor: esCualitativo ? pct : Math.round(totalSuma),
              max: esCualitativo ? 100 : totalMaximo,
              label: esCualitativo ? calcularNotaCualitativaFinal(labelsCualitativos) : getQualitativeLabel(pct),
              tiene: true,
            });
          });

          const con = porCorte.filter(v => v.tiene);
          let notaFinal = -1, notaFinalQual = "-";
          if (con.length > 0) {
            const prom = con.reduce((s, v) => s + v.valor, 0) / con.length;
            notaFinal = esCualitativo ? prom : Math.round(prom);
            notaFinalQual = esCualitativo
              ? calcularNotaCualitativaFinal(con.map(v => v.label))
              : getQualitativeLabel(getPorcentajeFinal(prom, maxPtsPar));
          }
          const valores = esTodosPeriodos
            ? celdasTodosPeriodos(porCorte, cortesIds, esCualitativo, maxPtsPar, notaFinal, notaFinalQual)
            : undefined;
          return { ...est, notaFinal, notaFinalQual, valores };
        });

        const colorDeFila = (i: number) => {
          const est = reporteData[i];
          const colorHex = (!est.notaFinalQual || est.notaFinalQual === "-") ? undefined
            : getNoteColor(est.notaFinal, est.notaFinalQual, maxPtsPar);
          return colorHex;
        };

        const conNotas = reporteData.filter((e: any) => e.notaFinal >= 0);
        let promedioText = "-";
        if (conNotas.length > 0) {
          if (esCualitativo) { promedioText = calcularNotaCualitativaFinal(conNotas.map((e: any) => e.notaFinalQual || 'AI')); }
          else {
            const prom = conNotas.reduce((s: number, e: any) => s + e.notaFinal, 0) / conNotas.length;
            const lblProm = getQualitativeLabel(getPorcentajeFinal(prom, maxPtsPar));
            promedioText = `${Math.round(prom)}${lblProm ? ` (${lblProm})` : ''}`;
          }
        }

        // Generador COMPARTIDO con el reporte de asistencia: mismo lenguaje
        // visual (barra de acento, chips, encabezados verdes, pie paginado).
        const pdfData = await generarPdfNotas({
          colegio: pair.colegioNombre,
          grado: pair.gradoNombre,
          seccion: pair.seccionNombre,
          asignatura: names.asignatura,
          corte: periodoNombre,
          ano: names.ano,
          cualitativo: esCualitativo,
          totalEstudiantes: reporteData.length,
          promedio: promedioText,
          columnas: esTodosPeriodos ? repPeriodos.map(p => p.nombre) : undefined,
          filas: reporteData.map((est: any, i: number) => ({
            nombre: est.nombre,
            sexo: est.sexo,
            nota: (!est.notaFinalQual || est.notaFinalQual === "-") ? "-"
              : esCualitativo ? est.notaFinalQual
                : `${Math.round(est.notaFinal)}${est.notaFinalQual ? ` (${est.notaFinalQual})` : ''}`,
            color: colorDeFila(i),
            valores: est.valores,
          })),
        });
        const fileName = `Notas ${sanitize(pair.colegioNombre)} ${sanitize(pair.gradoNombre)} - Seccion ${sanitize(pair.seccionNombre)}.pdf`;
        const fullPath = unirRuta(baseDir, fileName);
        await bridge.fs.writeFile(fullPath, new Uint8Array(pdfData));
        if (repIsAndroid) {
          // Copia a Descargas/School Tracker (carpeta publica) con MediaStore.
          const ruta = await bridge.invoke<string>('guardar_en_descargas', {
            path: fullPath, mime: 'application/pdf',
            carpeta: subcarpetaRelativa('notas', names.ano, detalle), nombre: fileName
          }).catch(() => "");
          if (!ruta) fallaronDescargas++;
        }
        copiados++;
      }

      exportandoMasivo = false;
      const destino = destinoParaToast(repIsAndroid, 'notas', names.ano, detalle);
      const alcanceTxt = esTodos ? t('rep.export.todosColegios') : repColegios.find(c => c.id === repSelectedColegio)?.nombre || t('rep.export.elColegio');
      // En escritorio la carpeta NO se abre sola: el aviso ofrece el botón. Abrir
      // una ventana del explorador por sorpresa encima de la app era más molesto
      // que útil cuando se exportan varios grupos.
      const abrirCarpeta = repIsAndroid ? undefined : { label: t('rep.export.abrirCarpeta'), ruta: baseDir };
      if (processed === 0) {
        await bridge.emit("show-toast", { message: t('rep.export.sinEstudiantesEn', { alcance: alcanceTxt }), type: 'warning' });
      } else if (repIsAndroid && fallaronDescargas > 0) {
        await bridge.emit("show-toast", { message: t('rep.export.pdfsParcial', { copiados, ruta: destino, fallaron: fallaronDescargas }), type: 'warning' });
      } else {
        await bridge.emit("show-toast", {
          message: t('rep.export.pdfsOk', { n: repIsAndroid ? copiados : processed, alcance: alcanceTxt, ruta: destino }),
          type: 'success',
          accion: abrirCarpeta,
        });
      }
    } catch (error) {
      console.error("Error en exportación masiva:", error);
      exportandoMasivo = false;
      await bridge.emit("show-toast", { message: t('rep.export.error', { msg: error instanceof Error ? error.message : String(error) }), type: 'error' });
    }
  }

  let showClipboardMenu = $state(false);
  /**
   * Disparador del menú. SOLO lo escribe `bind:this`: antes esta variable la
   * ponía el propio toggle al abrir y la anulaba al cerrar, y como el `onclick`
   * la comprobaba (`clipboardBtn && toggle(...)`), quedaba en `null` y el segundo
   * clic se perdía en silencio. Ahora el elemento llega por `event.currentTarget`
   * y esta ref se usa únicamente para NO cerrar cuando el puntero está sobre el
   * botón.
   */
  let clipboardBtn = $state<HTMLElement | null>(null);
  let clipboardPanelEl = $state<HTMLDivElement | null>(null);
  /**
   * El menú se posiciona con `fixed` + coordenadas de viewport y se monta en
   * `<body>`. Antes iba en `absolute` dentro de la cinta de filtros, y en Android
   * esa cinta tiene `overflow-x: auto` más ancestros con `backdrop-filter`: el
   * panel quedaba recortado y tapado por el contenido de abajo.
   */
  let clipboardPos = $state({ x: 0, y: 0, abajo: 'auto' });
  const CLIPBOARD_ALTO_EST = 108;

  function toggleClipboardMenu(btn: HTMLElement) {
    if (showClipboardMenu) { showClipboardMenu = false; return; }
    const r = btn.getBoundingClientRect();
    if (!r) return;
    const abreArriba = r.bottom + CLIPBOARD_ALTO_EST > window.innerHeight && r.top > CLIPBOARD_ALTO_EST;
    clipboardPos = {
      x: Math.max(8, Math.min(Math.round(r.left), window.innerWidth - 248 - 8)),
      y: abreArriba ? 0 : Math.round(r.bottom + 4),
      abajo: abreArriba ? `${Math.round(window.innerHeight - r.top + 4)}px` : 'auto',
    };
    showClipboardMenu = true;
  }

  function closeClipboardMenu() {
    showClipboardMenu = false;
  }

  // ── Elección de periodo para exportar ────────────────────────────────────
  // La tabla muestra todos los periodos a la vez, pero cada archivo lleva UNA
  // columna: antes de exportar se pregunta cuál.
  type AccionPeriodo = 'preview' | 'pdf' | 'todos' | 'copiar' | 'copiarNotas';
  let periodoDlg = $state<AccionPeriodo | null>(null);

  function pedirPeriodo(accion: AccionPeriodo) {
    if (filteredReporte.length === 0) return;
    // La vista previa ya no pregunta el periodo: reproduce la tabla completa
    // (todos los cortes, semestres y nota final) tal como se ve en el panel.
    if (accion === 'preview') { verReporteHtml(PERIODO_TODOS); return; }
    periodoDlg = accion;
  }

  function ejecutarConPeriodo(periodo: string) {
    const accion = periodoDlg;
    periodoDlg = null;
    if (accion === 'preview') verReporteHtml(periodo);
    else if (accion === 'pdf') void exportarPdfs('colegio', periodo);
    else if (accion === 'todos') void exportarPdfs('todos', periodo);
    else if (accion === 'copiar') void copyFullTable(periodo);
    else if (accion === 'copiarNotas') void copyFinalGradesOnly(periodo);
  }

  /**
   * Vista previa del reporte: reproduce la HOJA del PDF, no una tabla suelta.
   *
   * El PDF (`lib/notasPdf.ts` + `lib/pdfChrome.ts`) tiene un lenguaje fijo:
   * barra verde de acento + título/subtítulo, chips de metadatos, encabezado
   * verde claro, bordes de 0.5mm, filas alternas y cajas de resumen. La previa
   * usa las MISMAS medidas en mm/pt (CSS las soporta) y la misma paleta, para
   * que lo que se ve sea lo que sale impreso. Si cambia `pdfChrome`, hay que
   * cambiar estas constantes a la par.
   */
  /**
   * `getNoteColor` devuelve a veces tokens del tema (`var(--success)`), que no
   * existen dentro del iframe de la previa ni en el PDF: se resuelven a hex.
   */
  const VAR_HEX: Record<string, string> = {
    'var(--success)': '#22c55e', 'var(--danger)': '#ef4444',
    'var(--warning)': '#eab308', 'var(--info)': '#3b82f6',
    'var(--primary-color)': '#007aff', 'var(--text-muted)': '#64748b',
  };
  const aHex = (c: string) => (c?.startsWith('#') ? c : (VAR_HEX[c] ?? '#64748b'));

  function verReporteHtml(periodo: string) {
    if (filteredReporte.length === 0) return;
    reporteZoom = 1;
    const nombre = nombrePeriodo(periodo);
    const names = selectedNames;
    const fecha = fmtFechaNica(new Date(), getLocale());

    const esc = (s: unknown) => String(s ?? '').replace(/[&<>"]/g, c =>
      ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' } as Record<string, string>)[c]);

    /** Paleta de `pdfChrome.ts` (los chips del PDF). */
    const CHIP = {
      principal: { bg: '#ecfdf5', bd: '#6ee7b7', tx: '#065f46' },
      neutro:    { bg: '#f9fafb', bd: '#d1d5db', tx: '#374151' },
      alerta:    { bg: '#fffbeb', bd: '#fcd34d', tx: '#92400e' },
      info:      { bg: '#eff6ff', bd: '#93c5fd', tx: '#1e40af' },
      violeta:   { bg: '#f5f3ff', bd: '#c4b5fd', tx: '#5b21b6' },
      rosa:      { bg: '#fdf2f8', bd: '#f4c2d9', tx: '#9f1239' },
    };

    // Columnas de la hoja: con `TODOS` son las mismas del panel (cortes +
    // semestres + NF) en una sola tabla; con un periodo, solo esa columna.
    const esTodos = periodo === PERIODO_TODOS;
    const cols = esTodos ? repPeriodos : repPeriodos.filter(p => p.id === periodo);

    const textoCelda = (p: PeriodoValor) =>
      !p.tiene ? '-' : (repIsQualitative ? p.label : `${Math.round(p.valor)}${p.label && p.label !== '-' ? ` (${p.label})` : ''}`);
    const colorCelda = (p: PeriodoValor) =>
      p.tiene ? aHex(getNoteColor(repIsQualitative ? 0 : p.valor, p.label, p.max)) : '#64748b';

    const filas = filteredReporte.map(est => ({
      nombre: est.nombre,
      sexo: est.sexo,
      valores: cols.map(col => {
        const p = valorDePeriodo(est, col.id);
        return { texto: textoCelda(p), color: colorCelda(p) };
      }),
    }));

    // Promedio grupal: siempre sobre la NOTA FINAL, que es el número que
    // resume el año (con un solo periodo es esa misma columna).
    const colPromedio = esTodos ? 'NF' : periodo;
    const conNotas = filteredReporte.map(est => valorDePeriodo(est, colPromedio)).filter(p => p.tiene);
    let promedioText = '-';
    if (conNotas.length > 0) {
      if (repIsQualitative) {
        promedioText = calcularNotaCualitativaFinal(conNotas.map(p => p.label)) || '-';
      } else {
        const prom = conNotas.reduce((s, p) => s + p.valor, 0) / conNotas.length;
        const lbl = getQualitativeLabel(getPorcentajeFinal(prom, repMaxPeriodo || 1));
        promedioText = `${Math.round(prom)}${lbl ? ` (${lbl})` : ''}`;
      }
    }

    // Escala tipográfica del PDF: más filas → letra más chica (mínimo 6.5pt).
    // Con muchas columnas se recorta un poco más para que los números entren.
    const n = filas.length;
    const porFilas = n > 44 ? 0.8 : n >= 28 ? 0.86 : n >= 22 ? 0.9 : 1;
    const fsTabla = Math.max(6.5, Math.round(10 * porFilas * (cols.length > 5 ? 0.8 : 1) * 10) / 10);
    const padTabla = Math.max(0.7, Math.round(1.4 * porFilas * 10) / 10);

    const chips: { texto: string; c: typeof CHIP.principal }[] = [
      { texto: 'Reporte de Notas', c: CHIP.principal },
      { texto: `Asignatura: ${names.asignatura}`, c: CHIP.info },
      { texto: `Corte: ${nombre}`, c: CHIP.violeta },
      { texto: `Año Lectivo: ${names.ano}`, c: CHIP.rosa },
    ];
    if (repIsQualitative) chips.push({ texto: 'Cualitativo', c: CHIP.alerta });
    chips.push({ texto: `Fecha: ${fecha}`, c: CHIP.neutro });

    reporteHtml = `<!DOCTYPE html><html><head><meta charset="UTF-8"><style>
      @page { size: letter; margin: 0 }
      * { box-sizing: border-box }
      html, body { margin: 0; padding: 0; background: #e5e7eb }
      body { font-family: Helvetica, Arial, "Segoe UI", sans-serif; color: #111827 }
      /* Hoja carta (216×279mm) con los márgenes del PDF (10mm). */
      .hoja { width: 216mm; min-height: 279mm; padding: 10mm; margin: 0 auto; background: #fff;
              display: flex; flex-direction: column; box-shadow: 0 6px 24px rgba(0,0,0,.18) }
      /* Título: barra verde de 1.8×11mm + título 15pt + subtítulo 9.5pt. */
      .titulo { display: flex; gap: 2.6mm; align-items: flex-start }
      .barra { width: 1.8mm; height: 11mm; border-radius: .9mm; background: #10b981; flex-shrink: 0 }
      .titulo h1 { margin: 0; font-size: 15pt; line-height: 1.15; font-weight: 700; color: #111827 }
      .titulo p { margin: .8mm 0 0; font-size: 9.5pt; color: #4b5563 }
      /* Chips: alto 6.4mm, radio 1.8mm, borde 0.5mm, texto 8pt. */
      .chips { display: flex; flex-wrap: wrap; gap: 2.2mm; margin: 4mm 0 0 }
      .chip { height: 6.4mm; display: inline-flex; align-items: center; padding: 0 2.6mm;
              border-radius: 1.8mm; border: .5mm solid; font-size: 8pt; white-space: nowrap }
      table { width: 100%; border-collapse: collapse; margin-top: 4mm; table-layout: fixed;
              font-size: ${fsTabla}pt }
      th, td { border: .5mm solid #111827; padding: ${padTabla}mm 2mm; vertical-align: middle }
      th { background: #d1fae5; color: #064e3b; font-weight: 700; text-align: center;
           height: 6mm; font-size: ${fsTabla}pt }
      tbody tr:nth-child(even) { background: #f7fdfa }
      td.num { width: 12mm; text-align: center; font-weight: 700 }
      td.nom { text-align: left; font-weight: 700; overflow-wrap: anywhere }
      td.nota { width: 30mm; text-align: center; font-weight: 700 }
      /* Con varias columnas el nombre cede ancho y las notas lo reparten. */
      table.ancha td.nom { width: 30% }
      table.ancha td.nota { width: auto }
      /* Cajas de resumen: 42×13mm, fondo #ecfdf5, borde #6ee7b7. */
      .resumen { display: flex; gap: 4mm; margin-top: 6mm }
      .caja { width: 42mm; height: 13mm; border: .5mm solid #6ee7b7; border-radius: 2mm;
              background: #ecfdf5; padding: 3mm; display: flex; flex-direction: column; justify-content: space-between }
      .caja .et { font-size: 6.5pt; color: #065f46; text-transform: uppercase; font-weight: 700 }
      .caja .va { font-size: 11pt; color: #065f46; font-weight: 700 }
      .pie { margin-top: auto; padding-top: 6mm; font-size: 7.5pt; color: #4b5563 }
      @media print { html, body { background: #fff } .hoja { box-shadow: none; margin: 0 } }
    </style></head><body>
      <div class="hoja">
        <div class="titulo">
          <span class="barra"></span>
          <div>
            <h1>Notas ${esc(names.grado)} - Sección ${esc(names.seccion)}</h1>
            <p>${esc(names.colegio)}</p>
          </div>
        </div>
        <div class="chips">
          ${chips.map(ch => `<span class="chip" style="background:${ch.c.bg};border-color:${ch.c.bd};color:${ch.c.tx}">${esc(ch.texto)}</span>`).join('')}
        </div>
        <table class:ancha={cols.length > 1}>
          <thead><tr><th>No.</th><th>Estudiante</th>${cols.map(c => `<th>${esc(c.nombre)}</th>`).join('')}</tr></thead>
          <tbody>
            ${filas.map((f, i) => `<tr><td class="num">${i + 1}</td><td class="nom" style="color:${colorSexoExport(f.sexo)}">${esc(f.nombre)}</td>${f.valores.map(v => `<td class="nota"${v.color ? ` style="color:${v.color}"` : ''}>${esc(v.texto)}</td>`).join('')}</tr>`).join('')}
          </tbody>
        </table>
        <div class="resumen">
          <div class="caja"><span class="et">Total Estudiantes</span><span class="va">${filas.length}</span></div>
          <div class="caja"><span class="et">Promedio Grupal</span><span class="va">${esc(promedioText)}</span></div>
        </div>
        <div class="pie">Página 1 de 1 · Grupo 1 de 1</div>
      </div>
    </body></html>`;
    mostrarReporteHtml = true;
  }

  /**
   * Celdas de una fila para el modo "todos los periodos": una por columna de
   * `repPeriodos` (cortes, semestres y nota final), con el mismo texto que el
   * panel. `porCorte` viene alineado con `cortesIds`.
   *
   * Se usa al exportar el PDF masivo (que recorre otros grados y secciones) y
   * al copiar la tabla completa: ahí no existe el objeto `EstudianteReporte`
   * del panel, solo los valores por corte.
   */
  function celdasTodosPeriodos(
    porCorte: PeriodoValor[],
    cortesIds: number[],
    esCualitativo: boolean,
    maxPtsPar: number,
    notaFinal: number,
    notaFinalQual: string,
  ): { texto: string; color?: string }[] {
    const porId = new Map<string, PeriodoValor>();
    cortesIds.forEach((cId, i) => { if (porCorte[i]) porId.set(`c:${cId}`, porCorte[i]); });

    /** Promedio de los cortes con nota (misma fórmula que la columna del panel). */
    const promedio = (ids: number[]): PeriodoValor => {
      const con = ids.map(id => porId.get(`c:${id}`)).filter((v): v is PeriodoValor => !!v && v.tiene);
      if (con.length === 0) return { valor: 0, max: maxPtsPar, label: '-', tiene: false };
      const val = con.reduce((s, v) => s + v.valor, 0) / con.length;
      const label = esCualitativo
        ? calcularNotaCualitativaFinal(con.map(v => v.label))
        : getQualitativeLabel(getPorcentajeFinal(val, maxPtsPar));
      return { valor: esCualitativo ? val : Math.round(val), max: esCualitativo ? 100 : maxPtsPar, label, tiene: true };
    };
    porId.set('1S', promedio(idsSemestre('1S')));
    porId.set('2S', promedio(idsSemestre('2S')));
    porId.set('NF', { valor: notaFinal, max: maxPtsPar, label: notaFinalQual, tiene: notaFinal >= 0 });

    const texto = (p: PeriodoValor) => {
      if (!p.tiene) return '-';
      if (esCualitativo) return p.label;
      return `${Math.round(p.valor)}${p.label && p.label !== '-' ? ` (${p.label})` : ''}`;
    };
    return repPeriodos.map(col => {
      const p = porId.get(col.id) ?? PERIODO_VACIO;
      return { texto: texto(p), color: p.tiene ? aHex(getNoteColor(esCualitativo ? 0 : p.valor, p.label, p.max)) : undefined };
    });
  }

  /** Texto de una celda del periodo para copiar/exportar. */
  function textoPeriodoExport(est: EstudianteReporte, periodo: string): string {
    const p = valorDePeriodo(est, periodo);
    if (!p.tiene) return '-';
    if (repIsQualitative) return p.label;
    return String(Math.round(p.valor));
  }

  function getNotaFinalValue(est: EstudianteReporte): string {
    if (!est.notaFinalCualitativa || est.notaFinalCualitativa === '-') return '-';
    if (repIsQualitative) return est.notaFinalCualitativa;
    return String(Math.round(est.notaFinal));
  }

  /**
   * Copia SOLO dos columnas: el nombre del estudiante y su nota final.
   *
   * Antes exportaba `Estudiante | Sexo | Ind. 1..n | Nota Final`, que al pegar
   * en Excel generaba una tabla intermedia difícil de usar: el maestro termina
   * borrando las columnas de indicadores a mano para poder calzar la lista con
   * su planilla. Ahora la salida es directamente de dos columnas, la misma
   * información de la fila del reporte, y el formato queda alineado con el de
   * "Solo Nota Final" (que es esta misma información sin la columna del nombre).
   */
  async function copyFullTable(periodo: string) {
    if (filteredReporte.length === 0) return;
    // "Todos los periodos": la misma tabla del panel (nombre + cada columna).
    const cols = periodo === PERIODO_TODOS ? repPeriodos : null;
    const headers = cols
      ? ['Estudiante', ...cols.map(c => c.nombre)]
      : ['Estudiante', nombrePeriodo(periodo)];
    const rows = filteredReporte.map(est => {
      const celdas = cols
        ? cols.map(c => textoPeriodoExport(est, c.id))
        : [textoPeriodoExport(est, periodo)];
      return [est.nombre, ...celdas].join('\t');
    });
    const tsv = [headers.join('\t'), ...rows].join('\n');
    try {
      await navigator.clipboard.writeText(tsv);
      await bridge.emit('show-toast', { message: t('rep.copiar.okTabla', { n: filteredReporte.length }), type: 'success' });
    } catch (e) {
      await bridge.emit('show-toast', { message: t('rep.copiar.error', { e: String(e) }), type: 'error' });
    }
    showClipboardMenu = false;
  }

  async function copyFinalGradesOnly(periodo: string) {
    if (filteredReporte.length === 0) return;
    // Con "todos" la columna de notas es la NF: es la que resume el año.
    const col = periodo === PERIODO_TODOS ? 'NF' : periodo;
    const values = filteredReporte.map(est => textoPeriodoExport(est, col)).join('\n');
    try {
      await navigator.clipboard.writeText(values);
      await bridge.emit('show-toast', { message: t('rep.copiar.okNotas', { n: filteredReporte.length }), type: 'success' });
    } catch (e) {
      await bridge.emit('show-toast', { message: t('rep.copiar.error', { e: String(e) }), type: 'error' });
    }
    showClipboardMenu = false;
  }

  $effect(() => {
    if (!showClipboardMenu) return;
    const dispose = registerBackHandler(() => { closeClipboardMenu(); return true; });
    // `pointerdown` en fase de captura: si se cerrara con `click`, el clic que
    // abre el menú lo cerraría en el mismo gesto. Se ignora el interior del
    // panel y el propio disparador (que vive en la cinta, no en el portal).
    const onPointerDown = (ev: PointerEvent) => {
      // `nodo`, no `t`: `t` es la función de i18n importada arriba.
      const nodo = ev.target as Node | null;
      if (nodo && (clipboardPanelEl?.contains(nodo) || clipboardBtn?.contains(nodo))) return;
      closeClipboardMenu();
    };
    const onKey = (ev: KeyboardEvent) => { if (ev.key === 'Escape') closeClipboardMenu(); };
    window.addEventListener('pointerdown', onPointerDown, true);
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', closeClipboardMenu);
    return () => {
      window.removeEventListener('pointerdown', onPointerDown, true);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', closeClipboardMenu);
      dispose();
    };
  });

  async function handlePrintWithIframe() {
    if (repEstudiantes.length === 0) { await bridge.emit("show-toast", { message: t('inf.print.sinDatos'), type: 'warning' }); return; }
    try {
      await bridge.emit("show-toast", { message: t('inf.print.preparando'), type: 'success' });
      const names = selectedNames; const date = fmtFechaNica(new Date(), getLocale());
      // Sin columna "Sexo": el nombre va teñido con el color de sexo de Ajustes.
      const headers = ["Estudiante", "Nota Final"];
      const rows = repEstudiantes.map(est => {
        const cells = [`<span style="color:${colorSexoExport(est.sexo)}">${est.nombre}</span>`,
          (est.notaFinalCualitativa === "-" || !est.notaFinalCualitativa) ? "-" : (repIsQualitative ? (est.notaFinalCualitativa || '-') : `${est.notaFinal}${est.notaFinalCualitativa ? ` ${est.notaFinalCualitativa}` : ''}`)
        ];
        return `<tr>${cells.map(c => `<td>${c}</td>`).join('')}</tr>`;
      }).join('');

      printHtml = `<!DOCTYPE html><html><head><meta charset="UTF-8"><style>
        body{font-family:Arial,sans-serif;padding:20px;color:#000}h2{margin:0 0 10px 0;text-align:center}
        .info{margin-bottom:15px;font-size:12px;display:grid;grid-template-columns:1fr 1fr;gap:5px}
        table{border-collapse:collapse;width:100%;font-size:11px}th,td{border:1px solid #ddd;padding:6px;text-align:center;color:#000}
        th{background-color:#6b7280;color:white}tr:nth-child(even){background-color:#f9f9f9}td:first-child{text-align:left}
        @media print{*{-webkit-print-color-adjust:exact!important;print-color-adjust:exact!important}
        th{background-color:#6b7280!important}tr:nth-child(even){background-color:#f9f9f9!important}}
      </style></head><body>
        <h2>Reporte de Calificaciones</h2>
        <div class="info">
          <p><strong>Colegio:</strong> ${names.colegio}</p><p><strong>Año Lectivo:</strong> ${names.ano}</p>
          <p><strong>Grado:</strong> ${names.grado} - Sección: ${names.seccion}</p><p><strong>Asignatura:</strong> ${names.asignatura}</p>
          <p><strong>Corte:</strong> ${names.corte}</p><p><strong>Fecha:</strong> ${date}${repSelectedSexo ? ` - Sexo: ${repSelectedSexo === 'M' ? 'Masculino' : 'Femenino'}` : ''}</p>
        </div>
        <table><thead><tr>${headers.map(h => `<th>${h}</th>`).join('')}</tr></thead><tbody>${rows}</tbody></table>
      </body></html>`;
    } catch (error) {
      console.error("Error generando reporte:", error);
      await bridge.emit("show-toast", { message: t('inf.error.reporteGen'), type: 'error' });
    }
  }
</script>
{#if enReporte}
{#snippet botonCopiar(compacto: boolean)}
  {#if compacto}
    <!--
      Android: the Copiar trigger is a chip of `.tb-actions`, so it takes the
      shared `.rail-btn azul` body (32px, no tinted box, no JS-driven hover —
      `:disabled` and `:hover` are CSS). The menu it opens is still positioned
      with viewport coordinates and portalized, so it needs no anchor element.
    -->
    <button class="rail-btn azul" type="button" bind:this={clipboardBtn}
      onclick={(e) => toggleClipboardMenu(e.currentTarget)}
      disabled={filteredReporte.length === 0 || repLoading}
      title={t('rep.copiar.title')}>
      <span class="rb-ico">
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2" ry="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
      </span>
      {t('rep.copiar.btn')}
    </button>
  {:else}
  <!-- Desktop: same `BotonMod` chip as the rest of the report rail; the ref is
       what anchors the copy menu to the button. -->
  <BotonMod opts={{
    onclick: () => { if (clipboardBtn) toggleClipboardMenu(clipboardBtn); },
    disabled: filteredReporte.length === 0 || repLoading,
    icono: '📋', etiqueta: t('rep.copiar.btn'), tono: 'pizarra',
    title: t('rep.copiar.title'),
    compacto: true,
  }} bind:ref={clipboardBtn} />
  {/if}
{/snippet}

{#snippet menuCopiar()}
  <div
    bind:this={clipboardPanelEl}
    use:portalToBody
    role="menu"
    aria-label={t('rep.copiar.menu')}
    style="position:fixed; z-index:99995; left:{clipboardPos.x}px; top:{clipboardPos.y}px; bottom:{clipboardPos.abajo}; min-width:240px; max-height:calc(100dvh - 16px); background:var(--bg-elevated); backdrop-filter:blur(24px); -webkit-backdrop-filter:blur(24px); border:1px solid var(--border); border-radius:var(--radius); box-shadow:var(--shadow-lg); padding:0.4rem; box-sizing:border-box; overflow-y:auto; overscroll-behavior:contain; animation:fadeIn 0.15s ease-out"
  >
    <button role="menuitem" onclick={() => { showClipboardMenu = false; pedirPeriodo('copiar'); }}
      style="display:flex;align-items:center;gap:8px;width:100%;padding:0.65rem 0.75rem;font-size:0.8rem;background:transparent;color:var(--text-primary);border:none;border-radius:var(--radius-sm);cursor:pointer;transition:all 0.15s ease;white-space:nowrap;text-align:left"
      onmouseenter={(e) => e.currentTarget.style.backgroundColor = 'color-mix(in srgb, var(--primary-color) 15%, transparent)'}
      onmouseleave={(e) => e.currentTarget.style.backgroundColor = 'transparent'}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><polyline points="13 2 13 9 20 9"/></svg>
      {t('rep.copiar.completo')}
    </button>
    <button role="menuitem" onclick={() => { showClipboardMenu = false; pedirPeriodo('copiarNotas'); }}
      style="display:flex;align-items:center;gap:8px;width:100%;padding:0.65rem 0.75rem;font-size:0.8rem;background:transparent;color:var(--text-primary);border:none;border-radius:var(--radius-sm);cursor:pointer;transition:all 0.15s ease;white-space:nowrap;text-align:left"
      onmouseenter={(e) => e.currentTarget.style.backgroundColor = 'color-mix(in srgb, var(--primary-color) 15%, transparent)'}
      onmouseleave={(e) => e.currentTarget.style.backgroundColor = 'transparent'}>
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-8l-4-4m0 0L8 8m4-4v12"/></svg>
      {t('rep.copiar.soloNota')}
    </button>
  </div>
{/snippet}

<!--
  Estadísticas del reporte, en un snippet porque se pintan en DOS sitios según
  la geometría: en la boleta (Android vertical) van ARRIBA como tira de KPIs
  (pocos, legibles, sin scroll vertical interno) y en la tabla van DEBAJO como
  la grilla de siempre. Duplicar el markup es como se desincronizan las dos
  vistas.
-->
{#snippet estadisticasReporte(kpi: boolean)}
  <div class="asistencia-summary" class:kpi-strip={kpi} style="margin:0;padding:0.5rem;display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:1rem;flex-shrink:0">
    <div class="summary-card students">
      <span class="summary-label">{searchTerm ? t('rep.stats.resultados') : t('rep.stats.estudiantes')}</span>
      <span class="summary-value">{filteredReporte.length}</span>
      <div class="gender-labels">
        <span class="gender-m">M: {filteredReporte.filter(e => e.sexo === 'M').length}</span>
        <span class="gender-f">F: {filteredReporte.filter(e => e.sexo === 'F').length}</span>
      </div>
    </div>
    <div class="summary-card p">
      <span class="summary-label">{t('rep.stats.promedioGrupal')}</span>
      <div class="summary-value" style="color: {promedioGrupalColor}">
        {promedioGrupalLabel}
      </div>
    </div>
    <!--
      Las tarjetas por indicador se quitaron: la tabla ya no tiene columnas de
      indicador (muestra cortes, semestres y nota final), así que describirlos
      acá no tenía referente y con los 4 cortes la unión pasaba de 15 tarjetas.
    -->
  </div>
{/snippet}


<!--
  PageLayout (both platforms): the filter band stops in flow and the body
  scrolls under it, exactly like Asistencia. `overflow:auto` is mandatory —
  `.page-layout__content` ships `overflow:hidden`, and this page used to scroll
  through `.main-content` / `.category-grid`. The `gap` is the gap the old
  `.notas-page-root .category-grid` column carried (0.25rem, not the 1.5rem of
  the global `.category-grid` rule).
-->
<PageLayout contentStyle="overflow:auto;gap:0.25rem">
  {#snippet filters()}
    {#if !repIsAndroidMobile}<SearchFab bind:value={searchTerm} placeholder={t('inf.buscar')} />{/if}

        {#if repIsAndroidMobile}
          <!--
            ANDROID: the same shared bar as `registrar`, so the two modes of
            this page are one structure. The card this replaces was hand-rolled
            and broke the design system (`blur(10px)` instead of `var(--blur)`,
            a 12px radius, `--border-light`, `--shadow-sm`); `FilterContainer`
            inside the bar already carries the right tokens. `AccionesRail` is
            gone as well — `.tb-actions` owns the chip geometry now, and the
            three gradient buttons became plain `.rail-btn azul` chips (accent
            in the text, never in the background).
          -->
          <AndroidFilterBar>
            {#snippet mode()}
              <!-- Mismo control que en `registrar`: un único ModoToggle visible en
                   Android, sin swipe. Ver el comentario gemelo en esa rama. -->
              <ModoToggle
                grande
                valor={modo}
                etiquetaGrupo={t('comun.modo')}
                onchange={(id) => onModoChange(id as "registrar" | "reportes")}
                opciones={[
                  { id: "registrar", etiqueta: t('subtab.registrarCorto'), titulo: t('subtab.registrar') },
                  { id: "reportes", etiqueta: t('subtab.reportes') },
                ]} />
            {/snippet}
            {#snippet search()}
              <SearchFab bind:value={searchTerm} placeholder={t('inf.buscar')} conMargen={false} />
            {/snippet}
            {#snippet cells()}
              <!--
                FILTROS INLINE (Android): en el WebView un `<select>` abre el popup
                NATIVO del sistema, así que sacarlos del modal no reintroduce el bug
                del "cierre fantasma" (ese bug era del overlay, no del select) y
                ahorra el rodeo Filtros → elegir → Aplicar.
              -->
              {#if showAnoDropdown}
                <div title={t('rep.filtro.ano')} style="min-width:0">
                  <FilterSelect
                    value={repSelectedAno}
                    onChange={(v) => { repSelectedAno = Number(v); }}
                    options={repAnos} />
                </div>
              {/if}
              <div title={t('inf.filtro.colegio')} style="min-width:0">
                <FilterSelect
                  value={repSelectedColegio}
                  onChange={(v) => { repSelectedColegio = Number(v); }}
                  options={repColegios} />
              </div>
              <div title={t('inf.filtro.grado')} style="min-width:0">
                <FilterSelect
                  value={repSelectedGrado}
                  onChange={(v) => { repSelectedGrado = Number(v); }}
                  options={repGrados} />
              </div>
              <div title={t('inf.filtro.seccion')} style="min-width:0">
                <FilterSelect
                  value={repSelectedSeccion}
                  onChange={(v) => { repSelectedSeccion = Number(v); }}
                  options={repSecciones} />
              </div>
              <div title={t('inf.filtro.sexo')} style="min-width:0">
                <FilterSelect
                  value={repSelectedSexo}
                  onChange={(v) => { repSelectedSexo = String(v); }}
                  options={[
                    { id: '', nombre: t('asis.filtro.todos') },
                    { id: 'M', nombre: t('asis.filtros.masculino') },
                    { id: 'F', nombre: t('asis.filtros.femenino') },
                  ]} />
              </div>
              <div title={t('rep.filtro.asignatura')} style="min-width:0">
                <FilterSelect
                  disabled={repAsignaturas.length === 0}
                  value={repSelectedAsignatura}
                  onChange={(v) => { repSelectedAsignatura = Number(v); }}
                  options={repAsignaturas.map(a => ({ id: a.id, nombre: a.nombre }))} />
              </div>
            {/snippet}
            {#snippet actions()}
              <button class="rail-btn azul" type="button" onclick={() => pedirPeriodo('preview')}
                disabled={filteredReporte.length === 0 || repLoading}>
                {t('rep.btn.vistaPrevia')}
              </button>
              <button class="rail-btn azul" type="button" onclick={() => pedirPeriodo('pdf')}
                disabled={exportandoMasivo || !repSelectedColegio || !repSelectedAno || !repSelectedAsignatura}
                title={exportandoMasivo ? progresoMasivo : t('rep.btn.pdfColegioTitle')}>
                <span class="rb-ico">
                  {#if exportandoMasivo}
                    <span class="btn-spinner"></span>
                  {:else}
                    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/><polyline points="10 9 9 9 8 9"/></svg>
                  {/if}
                </span>
                PDF
              </button>
              <button class="rail-btn azul" type="button" onclick={() => pedirPeriodo('todos')}
                disabled={exportandoMasivo || !repSelectedAno || !repSelectedAsignatura}
                title={exportandoMasivo ? progresoMasivo : t('rep.btn.exportarTodoTitle')}>
                <span class="rb-ico">
                  {#if exportandoMasivo}
                    <span class="btn-spinner"></span>
                  {:else}
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="13" height="13" aria-hidden="true"><path d="M4.5 19.2A2.7 2.7 0 0 1 7.2 16.5h12.3"/><path d="M7.2 3.5h12.3v17H7.2a2.7 2.7 0 0 1-2.7-2.7V6.2a2.7 2.7 0 0 1 2.7-2.7z"/></svg>
                  {/if}
                </span>
                {t('rep.btn.todo')}
              </button>
              {@render botonCopiar(true)}
            {/snippet}
          </AndroidFilterBar>
        {:else}
        <FilterContainer {isMobile} style="margin-bottom:0.25rem">
          <!-- El modo va PRIMERO: es lo que define si esta barra reporta o
               captura notas. En Android no se renderiza: ahí el único control
               del modo es el swipe horizontal del wrapper. -->
          <FilterGroup label={t('comun.modo')} {isMobile} flex="0 0 auto">
            <ModoToggle
              valor={modo}
              etiquetaGrupo={t('comun.modo')}
              onchange={(id) => onModoChange(id as "registrar" | "reportes")}
              opciones={[
                { id: "registrar", etiqueta: t('subtab.registrarCorto'), titulo: t('subtab.registrar') },
                { id: "reportes", etiqueta: t('subtab.reportes') },
              ]} />
          </FilterGroup>

          {#if showAnoDropdown}
          <FilterGroup label={t('notas.filtro.anoLectivo')} {isMobile} flex="0 0 auto">
            <SelectChip
              value={repSelectedAno}
              onchange={(v) => { repSelectedAno = Number(v); }}
              options={repAnos.map(a => ({ value: a.id, label: a.nombre }))} />
          </FilterGroup>
          {/if}
          <FilterGroup label={t('inf.filtro.colegio')} {isMobile} flex="0 0 auto">
            <SelectChip
              value={repSelectedColegio}
              onchange={(v) => { repSelectedColegio = Number(v); }}
              options={repColegios.map(c => ({ value: c.id, label: c.nombre }))} />
          </FilterGroup>
          <FilterGroup label={t('inf.filtro.grado')} {isMobile} flex="0 0 auto">
            <SelectChip
              value={repSelectedGrado}
              onchange={(v) => { repSelectedGrado = Number(v); }}
              options={repGrados.map(g => ({ value: g.id, label: g.nombre }))} />
          </FilterGroup>
          <FilterGroup label={t('inf.filtro.seccion')} {isMobile} flex="0 0 auto">
            <SelectChip
              value={repSelectedSeccion}
              onchange={(v) => { repSelectedSeccion = Number(v); }}
              options={repSecciones.map(s => ({ value: s.id, label: s.nombre }))} />
          </FilterGroup>
          <FilterGroup label={t('inf.filtro.sexo')} {isMobile} flex="0 0 auto">
            <SelectChip
              value={repSelectedSexo}
              onchange={(v) => { repSelectedSexo = String(v); }}
              options={[
                { value: '', label: t('asis.filtro.todos') },
                { value: 'M', label: t('asis.filtros.masculino') },
                { value: 'F', label: t('asis.filtros.femenino') },
              ]} />
          </FilterGroup>
          <FilterGroup label={t('rep.filtro.asignatura')} {isMobile} flex="0 0 auto">
            <SelectChip
              value={repSelectedAsignatura}
              onchange={(v) => { repSelectedAsignatura = Number(v); }}
              placeholder={repAsignaturas.length === 0 ? t('rep.sinAsignaturas') : '—'}
              options={repAsignaturas.map(a => ({ value: a.id, label: a.nombre }))} />
          </FilterGroup>
          <div style="display:flex;gap:var(--actions-gap,0.3rem);align-items:flex-end;margin-left:var(--actions-gap,0.3rem);flex:{isMobile ? '1 1 100%' : '0 0 auto'};{isMobile ? 'flex-wrap:wrap;' : ''}">
            <!--
              Mismo lenguaje que la barra del modo registro: `BotonMod` (chip de
              42px con icono + etiqueta y su tono). Antes eran botones con
              gradientes y `translateY` propios, que rompían la barra.
            -->
            <BotonMod opts={{
              onclick: () => pedirPeriodo('preview'),
              disabled: filteredReporte.length === 0 || repLoading,
              icono: '👁', etiqueta: t('rep.btn.vistaPrevia'), tono: 'azul',
              title: t('rep.btn.vistaPrevia'),
              compacto: true,
            }} />
            <BotonMod opts={{
              onclick: () => pedirPeriodo('pdf'),
              disabled: exportandoMasivo || !repSelectedColegio || !repSelectedAno || !repSelectedAsignatura,
              icono: exportandoMasivo ? 'spinner' : '📄',
              etiqueta: repIsMobile ? 'PDF' : t('rep.btn.pdfColegio'),
              tono: 'rojo',
              title: exportandoMasivo ? progresoMasivo : t('rep.btn.pdfColegioTitle'),
              compacto: true,
            }} />
            <BotonMod opts={{
              onclick: () => pedirPeriodo('todos'),
              disabled: exportandoMasivo || !repSelectedAno || !repSelectedAsignatura,
              icono: exportandoMasivo ? 'spinner' : '📊',
              etiqueta: repIsMobile ? t('rep.btn.todo') : t('inf.btn.exportarTodo'),
              tono: 'verde',
              title: exportandoMasivo ? progresoMasivo : t('rep.btn.exportarTodoTitle'),
              compacto: true,
            }} />
            {@render botonCopiar(false)}
          </div>
        </FilterContainer>
        {/if}
      {/snippet}

      <!--
        Print header: `display:none` on screen and revealed by the `@media print`
        block below. It belongs to the body, not to the filter band (the band is
        `.category-card`, which print hides).
      -->
      <div class="print-header" style="display:none">
        <div class="print-title">Reporte de Calificaciones</div>
        <div class="print-grid">
          <div><strong>Colegio:</strong> {selectedNames.colegio}</div>
          <div><strong>Año Lectivo:</strong> {selectedNames.ano}</div>
          <div><strong>Grado:</strong> {selectedNames.grado}</div>
          <div><strong>Sección:</strong> {selectedNames.seccion}</div>
          <div><strong>Asignatura:</strong> {selectedNames.asignatura}</div>
          <div><strong>Corte:</strong> {selectedNames.corte}</div>
          <div><strong>Fecha:</strong> {fmtFechaNica(new Date(), getLocale())}</div>
          <div><strong>Sexo:</strong> {repSelectedSexo === "M" ? "Masculino" : repSelectedSexo === "F" ? "Femenino" : "Todos"}</div>
        </div>
      </div>

      {#if printHtml}
        <PrintPreviewModal html={printHtml} onClose={() => printHtml = null} />
      {/if}
    <div style="position:relative;flex:1;min-height:400px;display:flex;flex-direction:column;overflow:hidden">
      {#if repLoading}
        <div style="display:flex;flex-direction:column;align-items:center;justify-content:center;padding:5rem">
          <div class="loading-spinner" style="width:50px;height:50px;border:4px solid rgba(var(--primary-rgb),0.1);border-top:4px solid var(--primary-color);border-radius:50%;animation:spin 1s linear infinite;margin-bottom:1rem"></div>
          <p style="color:var(--text-secondary);font-weight:500">{t('rep.vacio.generando')}</p>
        </div>
      {:else if filteredReporte.length === 0}
        <div style="text-align:center;padding:5rem 2rem;border:2px dashed var(--border);border-radius:var(--radius-lg)">
          <div style="display:flex;justify-content:center;margin-bottom:1rem;color:var(--text-muted)">
            {#if searchTerm}
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="44" height="44" aria-hidden="true"><circle cx="11" cy="11" r="6.8"/><path d="m20 20-3.6-3.6"/></svg>
            {:else}
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="44" height="44" aria-hidden="true"><rect x="9" y="3" width="6" height="3.5" rx="1"/><path d="M7 5H5.5v16h13V5H17"/><path d="M9 11.5h6"/><path d="M9 15.5h4"/></svg>
            {/if}
          </div>
          <h4 style="color:var(--text-secondary);margin-bottom:0.5rem">{searchTerm ? t('inf.vacio.resultados') : t('inf.vacio.datos')}</h4>
          <p style="color:var(--text-secondary);max-width:400px;margin:0 auto">
            {searchTerm ? t('inf.vacio.busqueda', { q: searchTerm }) : t('rep.vacio.seleccione')}
          </p>
          {#if searchTerm}
            <button class="btn-mac btn-ghost" onclick={() => searchTerm = ""} style="margin-top:1.5rem">{t('asis.limpiarBusqueda')}</button>
          {/if}
        </div>
      {:else}
        <div style="display:flex;flex-direction:column;flex:1;min-height:0;gap:0.5rem">
          {#if repEsBoleta}
            <!--
              BOLETA (Android en VERTICAL): una tarjeta por estudiante.

              Por qué existe, si antes se quitó una lista de tarjetas: aquella
              lista era un SEGUNDO componente con su propia carga de datos. Esta
              es el MISMO `filteredReporte` y los MISMOS helpers que la tabla
              (`getNoteColor`, `colorSexo`), solo otra
              presentación para la geometría donde la tabla no sirve.

              La tabla de 7 columnas necesita `min-width:max-content`, así que en
              ~380px obliga a scroll horizontal y se ven 2 columnas a la vez: leer
              la fila de un estudiante es ir y volver. Acá el nombre y la NF son
              el héroe (lo que el profesor mira) y los indicadores van como chips
              que envuelven, sin scroll lateral.
            -->
            <div class="rep-boleta" style="flex:1;min-height:0">
              {#each filteredReporte as estudiante (estudiante.id)}
                {@const nfVacia = estudiante.notaFinalCualitativa === "-" || !estudiante.notaFinalCualitativa}
                {@const nfColor = nfVacia ? 'var(--text-muted)' : getNoteColor(estudiante.notaFinal, estudiante.notaFinalCualitativa, repMaxPeriodo)}
                {@const nfTexto = nfVacia ? '—' : (repIsQualitative ? (estudiante.notaFinalCualitativa ?? '—') : `${Math.round(estudiante.notaFinal)}`)}
                {@const nfSigla = (!repIsQualitative && !nfVacia) ? (estudiante.notaFinalCualitativa ?? '') : ''}
                <div class="boleta-card">
                  <div class="boleta-top">
                    <span class="boleta-nombre" style="color:{colorSexo(estudiante.sexo)}">{estudiante.nombre}</span>
                    <span class="boleta-nf">
                      <span style="color:{nfColor}">{nfTexto}</span>
                      {#if nfSigla}<i style="color:{nfColor}">{nfSigla}</i>{/if}
                    </span>
                  </div>
                  <div class="boleta-chips">
                      {#each repPeriodos as p (p.id)}
                        {@const v = valorDePeriodo(estudiante, p.id)}
                        {@const noteColor = v.tiene ? getNoteColor(repIsQualitative ? 0 : v.valor, v.label, v.max) : 'var(--text-muted)'}
                        <span class="boleta-chip" title={p.nombre}
                          style="border-left:3px solid {p.color};background:color-mix(in srgb, {p.color} 7%, transparent)">
                          <em>{p.nombre}</em>
                          {#if repIsQualitative}
                            <b style="color:{noteColor}">{v.tiene ? v.label : '—'}</b>
                          {:else}
                            <b style="color:{noteColor}">{v.tiene ? Math.round(v.valor) : '—'}</b>
                            {#if v.tiene && v.label && v.label !== '-'}<i style="color:{noteColor}">{v.label}</i>{/if}
                          {/if}
                        </span>
                      {/each}
                    </div>
                </div>
              {/each}
            </div>
          {:else}
            <!--
              TABLA (escritorio, y Android en HORIZONTAL).

              Donde la tabla es legítima: en horizontal hay ancho para las 7
              columnas y el PDF/impresión sale de acá. Contenedor con
              `overflow:auto` + scroll táctil, `min-width:max-content` para que
              las columnas no se aplasten y la primera columna `sticky` para que
              el nombre no se vaya con el scroll horizontal. Notas habilita el
              sensor de orientación justamente para poder rotar y verla completa.
            -->
            <div class="category-card table-card" style="padding:0;overflow:hidden;display:flex;flex-direction:column;flex:1;min-height:0">
              <!--
                Encabezado del reporte: título con el colegio y una fila de
                CHIPS con el contexto (año, grado, sección, asignatura, corte).
                Los chips usan el lenguaje del design system (fondo tenue,
                borde de 1px, radio 999px, 11px).
              -->
              <div class="category-header rep-context-header" style="display:flex;justify-content:space-between;align-items:center;gap:.75rem;flex-wrap:nowrap;padding:.7rem .9rem;border-bottom:1px solid var(--border-light);flex-shrink:0;">
                <h3 class="rep-context-title" style="margin:0;font-size:1.1rem;font-weight:700;letter-spacing:-.02em;color:var(--text-primary);display:flex;align-items:center;gap:.5rem;min-width:0;flex:0 0 auto">
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="17" height="17" aria-hidden="true" style="color:var(--primary-color);flex-shrink:0"><path d="M5 4.5h14v15H5z"/><path d="M8.5 9h7"/><path d="M8.5 12.5h7"/><path d="M8.5 16h4.5"/></svg>
                  <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{selectedNames.colegio || t('rep.subtitulo.todosGrados')}</span>
                </h3>
                <div class="rep-context-chips" style="display:flex;align-items:center;gap:.35rem;flex-wrap:wrap;flex:0 1 auto;justify-content:flex-start;">
                  {#each [selectedNames.ano, selectedNames.grado, selectedNames.seccion, selectedNames.asignatura, selectedNames.corte] as chip}
                    {#if chip}
                      <span style="display:inline-flex;align-items:center;padding:.15rem .55rem;border-radius:999px;background:color-mix(in srgb, var(--primary-color) 8%, transparent);border:1px solid color-mix(in srgb, var(--primary-color) 20%, transparent);font-size:11px;font-weight:600;color:var(--text-secondary);white-space:nowrap;max-width:min(100%, 220px);overflow:hidden;text-overflow:ellipsis">{chip}</span>
                    {/if}
                  {/each}
                </div>
              </div>
              <div class="notas-table-container scrollbar-compact" style="overflow:auto;padding:0;width:100%;max-width:100%;-webkit-overflow-scrolling:touch;border:none;border-radius:0;flex:1;min-height:0">
                <table class="rep-tabla" style="width:100%;min-width:max-content;border-collapse:separate;border-spacing:0">
                  <thead style="position:sticky;top:0;z-index:100">
                    <tr>
                      <th style="padding:0.85rem 1rem;text-align:left;background-color:var(--bg-secondary);border-bottom:2px solid var(--border);color:var(--text-secondary);position:sticky;left:0;z-index:110">{t('rep.tabla.estudiante')}</th>
                      <!-- Una columna por periodo (cortes + semestres + NF), cada
                           una con su franja de color para no confundirlas. -->
                      {#each repPeriodos as p (p.id)}
                        <th title={p.nombre}
                          style="padding:0.95rem 0.8rem;text-align:center;background-color:color-mix(in srgb, {p.color} 12%, transparent);border-bottom:2px solid {p.color};border-top:3px solid {p.color};border-left:2px solid color-mix(in srgb, {p.color} 40%, transparent);color:var(--text-secondary);font-size:0.85rem;font-weight:700;white-space:nowrap">
                          {p.nombre}
                        </th>
                      {/each}
                    </tr>
                  </thead>
                  <tbody>
                    {#each filteredReporte as estudiante, idx}
                      <tr class="table-row-hover" style="background-color:{idx % 2 === 0 ? 'transparent' : 'var(--table-row-odd)'}">
                        <td style="padding:0.85rem 1rem;border-bottom:1px solid var(--border-light);color:{colorSexo(estudiante.sexo)};font-weight:500;position:sticky;left:0;background-color:{idx % 2 === 0 ? 'var(--bg-secondary)' : 'var(--bg-secondary)'};z-index:5">
                          <!--
                            El nombre se muestra COMPLETO, en varias líneas si hace
                            falta. Estaba en `nowrap` + `ellipsis`, que en escritorio
                            no se notaba pero en un teléfono cortaba el nombre a la
                            mitad sin más pista: la columna es `sticky left`, así que
                            es la única que queda fija cuando se scrollea la tabla,
                            y si el nombre no se lee no sirve de nada que siga
                            visible.
                          -->
                          <div style="white-space:normal;overflow-wrap:anywhere;min-width:150px">{estudiante.nombre}</div>
                        </td>
                        {#each repPeriodos as p (p.id)}
                          {@const v = valorDePeriodo(estudiante, p.id)}
                          {@const noteColor = v.tiene ? getNoteColor(repIsQualitative ? 0 : v.valor, v.label, v.max) : 'var(--text-muted)'}
                          <td style="padding:0.85rem 0.8rem;text-align:center;border-bottom:1px solid var(--border-light);border-left:2px solid color-mix(in srgb, {p.color} 35%, transparent);background-color:color-mix(in srgb, {p.color} 5%, transparent);color:{noteColor}">
                            {#if repIsQualitative}
                              <span style="font-weight:{v.tiene ? 'bold' : 'normal'};color:{noteColor}">{v.tiene ? v.label : '-'}</span>
                            {:else}
                              <!--
                                Número y sigla van en DOS spans: la sigla como
                                subíndice reducido `.rep-sigla`, para que la tabla
                                no se ensanche en el teléfono.
                              -->
                              <span style="font-weight:{v.tiene ? 'bold' : 'normal'};color:{noteColor}">{v.tiene ? Math.round(v.valor) : '-'}</span>
                              {#if v.tiene && v.label && v.label !== '-'}<span class="rep-sigla">{v.label}</span>{/if}
                            {/if}
                          </td>
                        {/each}
                      </tr>
                    {/each}
                  </tbody>
                </table>
              </div>
            </div>

            {@render estadisticasReporte(false)}
          {/if}
        </div>
      {/if}
    </div>
  

  {#if showClipboardMenu}
    {@render menuCopiar()}
  {/if}

  <!--
    Elección de periodo antes de exportar. La tabla muestra todos los periodos,
    pero cada archivo lleva UNA columna: se pregunta cuál y se reutiliza el
    mismo diálogo para vista previa, PDF, exportar todo y las dos copias.
  -->
  {#if periodoDlg}
    <div use:portalToBody
      style="position:fixed;inset:0;z-index:200000;display:flex;align-items:center;justify-content:center;padding:1rem;">
      <div onpointerdown={(e) => { if (e.target === e.currentTarget) periodoDlg = null; }}
        style="position:absolute;inset:0;background:var(--modal-overlay);backdrop-filter:blur(4px);"></div>
      <div role="dialog" aria-modal="true" aria-label={t('rep.periodo.titulo')}
        style="position:relative;width:min(420px,100%);max-height:calc(100dvh - 2rem);overflow-y:auto;background:var(--bg-elevated);border:1px solid var(--border);border-radius:var(--radius-lg);box-shadow:var(--shadow-lg);padding:1.25rem;">
        <h3 style="margin:0;font-size:1rem;font-weight:700;color:var(--text-primary)">{t('rep.periodo.titulo')}</h3>
        <p style="margin:0.3rem 0 0;font-size:0.76rem;line-height:1.45;color:var(--text-secondary)">{t('rep.periodo.desc')}</p>
        <div style="display:flex;flex-direction:column;gap:0.4rem;margin-top:0.9rem;">
          {#each [{ id: PERIODO_TODOS, nombre: t('rep.corte.todos'), color: 'var(--primary-color)' }, ...repPeriodos] as p (p.id)}
            <button type="button" onclick={() => ejecutarConPeriodo(p.id)}
              style="display:flex;align-items:center;gap:0.6rem;width:100%;padding:0.55rem 0.7rem;border:1px solid var(--border);border-left:4px solid {p.color};border-radius:var(--radius-sm);background:color-mix(in srgb, {p.color} 7%, transparent);color:var(--text-primary);font-family:inherit;font-size:0.82rem;font-weight:600;text-align:left;cursor:pointer;transition:background 0.13s ease,border-color 0.13s ease;"
              onmouseenter={(e) => e.currentTarget.style.background = `color-mix(in srgb, ${p.color} 16%, transparent)`}
              onmouseleave={(e) => e.currentTarget.style.background = `color-mix(in srgb, ${p.color} 7%, transparent)`}>
              <span style="flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">{p.nombre}</span>
            </button>
          {/each}
        </div>
        <button type="button" onclick={() => periodoDlg = null}
          style="margin-top:0.9rem;width:100%;padding:0.5rem;border:1px solid var(--border);border-radius:var(--radius-sm);background:var(--bg-tertiary);color:var(--text-secondary);font-family:inherit;font-size:0.8rem;font-weight:600;cursor:pointer;">
          {t('comun.cancelar')}
        </button>
      </div>
    </div>
  {/if}
</PageLayout>

{:else}
<PageLayout contentStyle="overflow:auto;gap:0.25rem">
  {#snippet filters()}
    {#if !isAndroidMobile}<SearchFab bind:value={searchTerm} placeholder={t('notas.buscar.placeholder')} />{/if}
    {#if !isAndroidMobile}
      <FilterContainer {isMobile} style="margin-bottom:0.25rem">
        <!-- El modo va PRIMERO: es lo que define si esta barra guarda o solo
             muestra. En Android no se renderiza: ahí el único control del
             modo es el swipe horizontal del wrapper. -->
        <FilterGroup label={t('comun.modo')} {isMobile}>
          <ModoToggle
            valor={modo}
            etiquetaGrupo={t('comun.modo')}
            onchange={(id) => onModoChange(id as "registrar" | "reportes")}
            opciones={[
              { id: "registrar", etiqueta: t('subtab.registrarCorto'), titulo: t('subtab.registrar') },
              { id: "reportes", etiqueta: t('subtab.reportes') },
            ]} />
        </FilterGroup>

        {#if showAnoDropdown}
        <FilterGroup label={t('notas.filtro.anoLectivo')} {isMobile}>
          <SelectChip
            value={selectedAno}
            onchange={(v) => { selectedAno = Number(v); applyTermForYear(selectedAno); }}
            options={anos.map(a => ({ value: a.id, label: a.nombre }))} />
        </FilterGroup>
        {/if}

        <FilterGroup label={t('notas.filtro.corte')} {isMobile}>
          <SelectChip
            value={selectedCorte}
            onchange={(v) => selectCorte(Number(v))}
            options={cortes.map(c => ({ value: c.id, label: c.nombre }))} />
        </FilterGroup>

        <FilterGroup label={t('notas.filtro.colegio')} {isMobile}>
          <SelectChip
            value={selectedColegio}
            onchange={(v) => { selectedColegio = Number(v); }}
            options={colegios.map(col => ({ value: col.id, label: col.nombre }))} />
        </FilterGroup>

        <FilterGroup label={t('notas.filtro.grado')} {isMobile}>
          <SelectChip
            value={selectedGrado}
            onchange={(v) => cambiarGrado(Number(v))}
            options={grados.map(g => ({ value: g.id, label: g.nombre }))} />
        </FilterGroup>

        <FilterGroup label={t('notas.filtro.seccion')} {isMobile}>
          <SelectChip
            value={selectedSeccion}
            onchange={(v) => { selectedSeccion = Number(v); }}
            options={secciones.map(s => ({ value: s.id, label: s.nombre }))} />
        </FilterGroup>

        <FilterGroup label={t('notas.filtro.sexo')} {isMobile}>
          <SelectChip
            value={selectedSexo}
            onchange={(v) => { selectedSexo = String(v); }}
            options={[
              { value: '', label: t('notas.filtro.todos') },
              { value: 'M', label: t('notas.filtro.masculino') },
              { value: 'F', label: t('notas.filtro.femenino') },
            ]} />
        </FilterGroup>

        <FilterGroup label={t('notas.filtro.asignatura')} {isMobile}>
          <SelectChip
            value={selectedAsignatura}
            onchange={(v) => { selectedAsignatura = Number(v); localStorage.setItem('notas-last-asignatura', String(selectedAsignatura)); }}
            options={asignaturas.map(a => ({ value: a.id, label: a.nombre }))} />
        </FilterGroup>

          <div style="display:flex;gap:var(--actions-gap,0.3rem);align-items:flex-end;flex:{isMobile ? '1 1 100%' : '0 0 auto'};{isMobile ? 'overflow-x:auto;-webkit-overflow-scrolling:touch;flex-wrap:nowrap;' : ''}">
            <!--
              Las tres acciones de administración salieron del popover `⋯` y son
              botones propios, ANTES de Guardar. Deshacer/Rehacer se movieron a
              la cabecera de la tabla, así que el ancho de la barra no crece.
              Sin `sub`: el dato de estado que llevaban debajo (activos/total,
              nº de indicadores, nº de notas) es el mismo que ya muestran los
              contadores de la cabecera, y ocupaba el ancho que necesitan los
              filtros de la fila de arriba.
            -->
            <BotonMod opts={{
              onclick: () => { showInstrumentosModal = true; },
              disabled: indicadores.length === 0,
              icono: '📋', etiqueta: t('notas.btn.instrumentos'), tono: 'azul',
              title: t('notas.btn.instrumentosTitulo'),
              compacto: true,
            }} />
            <BotonMod opts={{
              onclick: () => { distribuirTargets = {}; distribuirErrores = {}; distribuirOverwrite = true; showDistribuirModal = true; },
              disabled: activeIndicadores.length === 0 || filteredNotas.length === 0 || soloLectura,
              icono: '✨', etiqueta: t('notas.btn.distribuir'), tono: 'violeta',
              title: t('notas.popover.distribuirAuto'),
              compacto: true,
            }} />
            <BotonMod opts={{
              onclick: () => {
                if (!selectedCorte || !selectedAsignatura) { bridge.emit("show-toast", { message: t('notas.del.previa'), type: "warning" }); return; }
                deleteMode = 'all'; deleteStudentId = 0; deleteIndicatorId = 0; showDeleteModal = true;
              },
              disabled: estudiantes.length === 0 || soloLectura,
              icono: '🗑', etiqueta: t('notas.btn.eliminarNotas'), tono: 'rojo',
              title: t('notas.btn.eliminarNotas'),
              compacto: true,
            }} />
            <BotonMod opts={{
              onclick: handleGuardarNotas,
              disabled: !hasUnsavedChanges || saving || estudiantes.length === 0 || soloLectura,
              icono: saving ? '⏳' : '', etiqueta: saving ? t('notas.btn.guardando') : t('notas.btn.guardarCorto'), tono: 'verde',
              title: t('notas.btn.guardar'),
            }} />
            <BotonMod opts={{
              onclick: finalizarCorte,
              disabled: corteFinalizado || procesandoFinalizado || cargandoFinalizado || selectedCorte <= 0,
              icono: procesandoFinalizado ? 'spinner' : '🔒', etiqueta: t('notas.finalizar.btn'), tono: 'ambar',
              title: corteFinalizado ? t('notas.finalizado.banner', { corte: corteActualNombre }) : t('notas.finalizar.title'),
            }} />
          </div>

      </FilterContainer>
      {/if}

      {#if isAndroidMobile}
        <!--
          ANDROID filter bar: the shared `AndroidFilterBar`, i.e. the Asistencia
          layout pixel for pixel. Every geometric decision (row split, rail
          `auto-fit`, chip row gap) is owned by the component, so this page only
          hands over content. That is why the old forced 3-column grid and the
          `.notas-rail-acciones` wrapper are gone.
        -->
        <AndroidFilterBar>
          {#snippet mode()}
            <!--
              MODO en Android, igual que en escritorio: el mismo `ModoToggle` que el
              branch de escritorio, en su variante `grande` (fila propia). Reemplaza
              al swipe horizontal del wrapper: un control visible se descubre solo,
              el gesto no. El estado sigue viviendo en el wrapper (`NotasMainPage`) y
              este control solo avisa por `onModoChange`.
            -->
            <ModoToggle
              grande
              valor={modo}
              etiquetaGrupo={t('comun.modo')}
              onchange={(id) => onModoChange(id as "registrar" | "reportes")}
              opciones={[
                { id: "registrar", etiqueta: t('subtab.registrarCorto'), titulo: t('subtab.registrar') },
                { id: "reportes", etiqueta: t('subtab.reportes') },
              ]} />
          {/snippet}
          {#snippet search()}
            <SearchFab bind:value={searchTerm} placeholder={t('notas.buscar.placeholder')} conMargen={false} />
          {/snippet}
          {#snippet cells()}
            <!--
              FILTROS INLINE (Android): en el WebView un `<select>` abre el popup
              NATIVO del sistema, así que sacarlos del modal no reintroduce el bug
              del "cierre fantasma" (ese bug era del overlay, no del select) y
              ahorra el rodeo Filtros → elegir → Aplicar.

              Mismo orden que el branch de escritorio: Año → Corte → Colegio →
              Grado → Sección → Asignatura. El corte va antes del colegio
              a propósito (lo pidió el usuario): es una decisión de vista, no
              cambia la lógica.
            -->
            {#if showAnoDropdown}
              <div title={t('notas.filtro.anoLectivo')} style="min-width:0">
                <FilterSelect
                  value={selectedAno}
                  onChange={(v) => { selectedAno = Number(v); applyTermForYear(selectedAno); }}
                  options={anos} />
              </div>
            {/if}
            <div title={t('notas.filtro.corte')} style="min-width:0">
              <FilterSelect
                value={selectedCorte}
                onChange={(v) => selectCorte(Number(v))}
                options={cortes} />
            </div>
            <div title={t('notas.filtro.colegio')} style="min-width:0">
              <FilterSelect
                value={selectedColegio}
                onChange={(v) => { selectedColegio = Number(v); }}
                options={colegios} />
            </div>
            <div title={t('notas.filtro.grado')} style="min-width:0">
              <FilterSelect
                value={selectedGrado}
                onChange={(v) => cambiarGrado(Number(v))}
                options={grados} />
            </div>
            <div title={t('notas.filtro.seccion')} style="min-width:0">
              <FilterSelect
                value={selectedSeccion}
                onChange={(v) => { selectedSeccion = Number(v); }}
                options={secciones} />
            </div>
            <div title={t('notas.filtro.asignatura')} style="min-width:0">
              <FilterSelect
                value={selectedAsignatura}
                onChange={(v) => { selectedAsignatura = Number(v); localStorage.setItem('notas-last-asignatura', String(selectedAsignatura)); }}
                options={asignaturas} />
            </div>
          {/snippet}
          {#snippet lead()}
            <!-- Sexo is a fixed lead cell of the actions row, not a rail cell. -->
            <SelectMac
              label=""
              value={selectedSexo}
              options={[
                { id: '', nombre: t('notas.filtro.todos') },
                { id: 'M', nombre: t('notas.filtro.masculino') },
                { id: 'F', nombre: t('notas.filtro.femenino') },
              ]}
              onchange={(v) => { selectedSexo = String(v); }} />
          {/snippet}
          {#snippet actions()}
            <!--
              Las acciones de administración (Instrumentos, Distribuir, Eliminar
              notas) siguen detrás del `⋯`, con el MISMO popover de escritorio
              (`popAcciones`), no una copia.
            -->
            <button class="rail-btn verde" type="button"
              disabled={!hasUnsavedChanges || saving || estudiantes.length === 0 || soloLectura}
              onclick={handleGuardarNotas} title={t('notas.btn.guardar')}>
              {saving ? t('notas.btn.guardando') : t('notas.btn.guardarCorto')}
            </button>
            <button class="rail-btn ambar" type="button" disabled={history.length === 0 || soloLectura}
              onclick={undo} title={t('notas.deshacer')}>
              {t('notas.btn.deshacer')}
            </button>
            <button class="rail-btn ambar" type="button" disabled={redoStack.length === 0 || soloLectura}
              onclick={redo} title={t('notas.rehacer')}>
              {t('notas.btn.rehacer')}
            </button>
            <button class="rail-btn icono" type="button" bind:this={popAccionesBtn}
              onclick={togglePopAcciones} aria-label={t('notas.acciones')}
              aria-haspopup="menu" aria-expanded={!!popAcciones}
              title={t('notas.btn.acciones')}>
              {@html ICONO.puntos}
            </button>
          {/snippet}
        </AndroidFilterBar>

      {/if}
      {/snippet}

      {#if corteFinalizado}
        <!--
          Estado del corte: es la ÚNICA superficie que explica por qué la tabla
          está en solo lectura, y donde vive el desbloqueo. Se pinta pegado a la
          barra de filtros para que se lea antes que la tabla.
        -->
        <div class="corte-lock" class:temporal={edicionTemporal} role="status">
          <span class="corte-lock-ico" aria-hidden="true">{@html ICONO.candado}</span>
          <div class="corte-lock-txt">
            <strong>
              {edicionTemporal
                ? t('notas.finalizado.temporalTitulo', { corte: corteActualNombre })
                : t('notas.finalizado.banner', { corte: corteActualNombre })}
            </strong>
            <span>
              {edicionTemporal
                ? t('notas.finalizado.temporalDesc')
                : (corteFinalizadoFecha
                  ? t('notas.finalizado.fecha', { fecha: fmtFechaNica(corteFinalizadoFecha, getLocale()) })
                  : t('notas.finalizado.soloLectura'))}
            </span>
          </div>
          <div class="corte-lock-acc">
            {#if edicionTemporal}
              <button class="btn-mac" type="button" onclick={bloquearEdicionTemporal}>
                {t('notas.finalizado.bloquear')}
              </button>
            {:else}
              <button class="btn-mac" type="button" onclick={habilitarEdicionTemporal}>
                {t('notas.finalizado.habilitar')}
              </button>
              <button class="btn-mac" type="button" onclick={reabrirCorte} disabled={procesandoFinalizado}>
                {t('notas.finalizado.reabrir')}
              </button>
            {/if}
          </div>
        </div>
      {/if}

      <!-- Mobile: Card View -->
      {#if isMobile && !loading && estudiantes.length > 0}
        <!--
          Estudiante (◀ / nombre completo / ▶) arriba y Nota Final abajo, en la
          misma caja glass de dos filas (`.notas-barra-estudiante`). Antes eran
          dos tarjetas apiladas (~125px) y luego una sola fila (~52px), pero el
          nombre se recortaba con elipsis: por eso el nombre puede envolver y la
          NF bajó a su propia fila.
        -->
        <div class="notas-barra-estudiante">
          <div class="nav-est-fila">
            <button onclick={goPrevStudent} disabled={currentStudentIdx === 0} aria-label={t('comun.anterior')} title={t('comun.anterior')}
              style="background: var(--border-light); border: 1px solid var(--border); color: {currentStudentIdx === 0 ? 'var(--text-muted)' : 'var(--text-primary)'}; border-radius:var(--radius-sm); padding: 0.5rem 0.7rem; font-size: 1.1rem; cursor: {currentStudentIdx === 0 ? 'not-allowed' : 'pointer'}; opacity: {currentStudentIdx === 0 ? 0.4 : 1}; display: flex; align-items: center; justify-content: center; min-width: 40px;"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="18" height="18" aria-hidden="true"><path d="m14.5 6-6 6 6 6"/></svg></button>
            <div style="flex: 1; text-align: center; min-width: 0; padding: 0 0.5rem; cursor: pointer;" onclick={() => showStudentList = true}>
              <!-- Nombre COMPLETO: sin `nowrap`/elipsis el nombre largo envuelve a
                  2 líneas en vez de recortarse. La fila crece solo cuando hace
                  falta; la Nota Final ya no compite por el mismo ancho porque vive
                  en su propia fila (ver `.notas-barra-estudiante`). -->
              <div style="font-weight: bold; font-size: 0.95rem; color: var(--text-primary); white-space: normal; overflow-wrap: anywhere; line-height: 1.15;">
                {filteredNotas[currentStudentIdx]?.estudianteNombre || ''}
              </div>
              <div style="font-size: 0.7rem; color: var(--text-muted); margin-top: 2px;">
                {t('notas.movil.indice', { i: currentStudentIdx + 1, n: filteredNotas.length })}
              </div>
            </div>
            <button onclick={goNextStudent} disabled={currentStudentIdx >= filteredNotas.length - 1} aria-label={t('comun.siguiente')} title={t('comun.siguiente')}
              style="background: var(--border-light); border: 1px solid var(--border); color: {currentStudentIdx >= filteredNotas.length - 1 ? 'var(--text-muted)' : 'var(--text-primary)'}; border-radius:var(--radius-sm); padding: 0.5rem 0.7rem; font-size: 1.1rem; cursor: {currentStudentIdx >= filteredNotas.length - 1 ? 'not-allowed' : 'pointer'}; opacity: {currentStudentIdx >= filteredNotas.length - 1 ? 0.4 : 1}; display: flex; align-items: center; justify-content: center; min-width: 40px;"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="18" height="18" aria-hidden="true"><path d="m9.5 6 6 6-6 6"/></svg></button>
          </div>

          {#if filteredNotas[currentStudentIdx]}
            {@const est = filteredNotas[currentStudentIdx]}
            {@const faltanFinal = criteriosFaltantes(est.estudianteId)}
            {@const completoFinal = estaCompleto(est.estudianteId)}
            <div class="nf-est">
                  <div style="color: var(--text-secondary); font-weight: bold; font-size: 0.85rem;">{t('notas.col.notaFinal')}</div>
                  {#if completoFinal}
                    {@const letraFinal = letraFinalEstudiante(est.estudianteId)}
                    <div style="display: flex; align-items: center; gap: 0.4rem;">
                      {#if !isQualitative}
                        <span title={t('notas.escala0a100')} style="font-size: 0.9rem; color: var(--text-primary);">
                          {calcularPctActual(est.estudianteId)}
                        </span>
                      {/if}
                      <div style="color: {letraFinal ? getGradeColor(letraFinal) : 'var(--text-secondary)'}; font-weight: bold; font-size: 1.1rem;">
                        {letraFinal}
                      </div>
                    </div>
                  {:else}
                    <div class="nf-incompleto" title={t('notas.incompletoTooltip', { n: faltanFinal })}>
                      {t('notas.incompleto')}
                    </div>
                  {/if}
                </div>
                <div style="text-align:center; font-size:0.72rem; color:var(--primary-color); font-weight:600; margin-top:0.25rem;">
                  {t('notas.col.acumulado')}: {calcularPctActual(est.estudianteId)}%
                </div>
            {/if}
        </div>
      {/if}

    {#if loading}
      <div style="text-align: center; padding: {isMobile ? '0.5rem' : '2rem'}; font-size: {isMobile ? '0.75rem' : '1rem'};">{t('notas.cargando')}</div>
    {/if}

    <!-- Mobile: Card View -->
    {#if isMobile && !loading && estudiantes.length > 0}
      <!-- Indicators Wrapper -->
      <div class="category-card" style="flex: 1; min-height: 0; width: 100%; max-width: 100%; display: flex; flex-direction: column; padding: 0.3rem;">
        {#if filteredNotas[currentStudentIdx]}
          {@const estTab = filteredNotas[currentStudentIdx]}
          <!--
            PESTAÑAS DE INDICADOR en vez de scroll vertical: con 1-3 criterios por
            indicador uno solo entra holgado acá, así que en vez de apilar los 5
            (bajar hasta el 5to era el viaje) se salta con un tap. El punto de
            cada pestaña lleva el color de la nota del indicador, así de un
            vistazo se ve cuáles ya tienen nota.
            El modo ya NO se cambia con swipe (hay ModoToggle visible), así que
            este control podría ganar gesto propio si hiciera falta; hoy se
            elige con tap, que es lo que el teléfono pide.
          -->
          <div class="ind-tabs">
            {#each indicadoresSeccion as ind, i}
              {@const r = resumenIndicador(estTab.estudianteId, ind)}
              <button class="ind-tab" class:activo={ind.id === indicadorSel?.id} class:sin-suma={!ind.activo}
                onclick={() => { indicadorSelId = ind.id; }}
                title={ind.activo ? t('notas.indicador', { n: ind.orden }) : `${t('notas.indicador', { n: ind.orden })} ${t('notas.noSuma')}`}>
                <span class="ind-tab-dot" style="background: {ind.activo ? r.color : 'var(--text-muted)'}"></span>
                <span>{ind.orden}</span>
                {#if ind.unidadNumero && ind.unidadNumero > 0}
                  <span style="display: inline-flex; flex: 0 0 auto; align-items: center; padding: 0.075rem 0.45rem; border-radius: 999px; background: color-mix(in srgb, {colorUnidadNotas(ind.unidadNumero)} 16%, transparent); border: 1px solid color-mix(in srgb, {colorUnidadNotas(ind.unidadNumero)} 40%, transparent); color: {colorUnidadNotas(ind.unidadNumero)}; font-size: 0.65rem; font-weight: 700; white-space: nowrap;">U{ind.unidadNumero}</span>
                {/if}
                {#if !isQualitative}
                  <span class="ind-tab-sep" aria-hidden="true">·</span>
                  <span class="ind-tab-val">{Math.round(r.total)}</span>
                {/if}
              </button>
            {/each}
          </div>
        {/if}
        <!-- Sin swipe entre estudiantes: la navegación va por ◀/▶ y por la lista
             (tocar el nombre). El gesto se quitó junto con el swipe de modo; ver
             `NotasMainPage`. -->
        <div bind:this={notasScrollRef} style="flex: 1; overflow: auto; padding: 0 0.15rem; -webkit-overflow-scrolling: touch; height: {notasScrollHeight};">
          {#if filteredNotas[currentStudentIdx]}
            {@const est = filteredNotas[currentStudentIdx]}
            <div>
              {#each (indicadorSel ? [indicadorSel] : []) as ind}
                {@const r = resumenIndicador(est.estudianteId, ind)}
                                 <div style="margin-bottom: 0.15rem; border-radius: var(--radius); border: 1px solid {ind.activo ? 'rgba(var(--primary-rgb), 0.25)' : 'color-mix(in srgb, var(--text-muted) 30%, transparent)'}; background: {ind.activo ? 'var(--bg-secondary)' : 'var(--bg-secondary)'};">
                  <div style="padding: 0.4rem 0.6rem; background: var(--bg-elevated); backdrop-filter: blur(8px); border-bottom: 1px solid {ind.activo ? 'rgba(var(--primary-rgb), 0.15)' : 'color-mix(in srgb, var(--text-muted) 20%, transparent)'}; display: flex; justify-content: space-between; align-items: center; position: sticky; top: 0; z-index: 10; border-top-left-radius: 11px; border-top-right-radius: 11px;">
                      <div
                        role="button" tabindex="0"
                        onclick={(e) => abrirPopover('indicador', ind.id, 0, e)}
                        onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); abrirPopover('indicador', ind.id, 0, e as unknown as MouseEvent); } }}
                        style="color: {ind.activo ? 'var(--text-secondary)' : 'var(--text-muted)'}; font-weight: bold; font-size: 0.8rem; cursor: pointer;">
                        {t('notas.indicador', { n: ind.orden })}
                        {#if ind.unidadNumero && ind.unidadNumero > 0}
                          <span style="display: inline-flex; flex: 0 0 auto; align-items: center; padding: 0.075rem 0.45rem; border-radius: 999px; background: color-mix(in srgb, {colorUnidadNotas(ind.unidadNumero)} 16%, transparent); border: 1px solid color-mix(in srgb, {colorUnidadNotas(ind.unidadNumero)} 40%, transparent); color: {colorUnidadNotas(ind.unidadNumero)}; font-size: 0.65rem; font-weight: 700; white-space: nowrap; margin-left: 0.3rem;">U{ind.unidadNumero}</span>
                        {/if}
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="12" height="12" aria-hidden="true" style="vertical-align:-2px;opacity:.7"><circle cx="12" cy="12" r="3.1"/><path d="M19.2 14.4a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-2.6 1.1v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-2.6-1.2l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0-1.1-2.6h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.2-2.6l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 2.6-1.1v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 2.6 1.2l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0 1.1 2.6h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4 1z"/></svg>
                        {#if !ind.activo}<span style="font-size: 0.6rem; color: var(--text-muted);">{' '}{t('notas.noSuma')}</span>{/if}
                      </div>
                    <!-- Score del indicador: sale de `resumenIndicador` (el mismo
                         helper que alimenta las pestañas), no de un IIFE duplicado. -->
                    <div style="color: {ind.activo ? r.color : 'var(--text-muted)'}; font-weight: bold; font-size: 0.75rem;{ind.activo ? '' : ' opacity: 0.75;'}">
                      {isQualitative ? r.qual : `${Math.round(r.total)} (${r.qual})`}
                    </div>
                  </div>
                  {#each ind.criterios as crit}
                    <div style="padding: 0.4rem 0.6rem; border-bottom: 1px solid var(--bg-tertiary); display: flex; flex-direction: column;">
                      <div style="font-size: 0.7rem; color: var(--text-secondary); margin-bottom: 0.3rem; display: flex; justify-content: space-between; align-items: center; gap: 0.4rem;">
                        <span
                          role="button" tabindex="0"
                          onclick={(e) => abrirPopover('criterio', ind.id, crit.id, e)}
                          onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); abrirPopover('criterio', ind.id, crit.id, e as unknown as MouseEvent); } }}
                          style="cursor: pointer; text-align: left;">{t('notas.col.criterio', { n: crit.orden })}<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="11" height="11" aria-hidden="true" style="vertical-align:-1px;opacity:.7"><circle cx="12" cy="12" r="3.1"/><path d="M19.2 14.4a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-2.6 1.1v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-2.6-1.2l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0-1.1-2.6h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.2-2.6l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 2.6-1.1v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 2.6 1.2l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0 1.1 2.6h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4 1z"/></svg>{crit.descripcion ? ': ' + crit.descripcion : ''}</span>
                        {#if !isQualitative}<span style="color: var(--success);">{t('notas.maxCriterio', { n: crit.puntajeMaximo })}</span>{/if}
                      </div>
                      <div style="display: flex; gap: 4px; flex-wrap: wrap;">
                        {#each allowedQualitativeGrades as grade}
                          {@const currentKey = `${est.estudianteId}-${crit.id}`}
                          {@const currentVal = notasCualitativas[currentKey] || ''}
                          {@const isSelected = currentVal === grade}
                          {@const gradeColor = getGradeColor(grade)}
                          <button
                            disabled={soloLectura}
                            onclick={() => {
                              const oldVal = notasCualitativas[currentKey] || '';
                              const newVal = isSelected ? '' : grade;
                              if (oldVal !== newVal) pushHistory({ ...notasCualitativas });
                              handleNotaChange(est.estudianteId, crit.id, newVal);
                              cellSnapshot = null;
                            }}
                            style="flex: 1; min-width: 52px; padding: 0.5rem 0.3rem; border-radius:var(--radius-sm); border: 2px solid {gradeColor}; background: {isSelected ? gradeColor : 'transparent'}; color: {isSelected ? '#fff' : gradeColor}; font-weight: bold; font-size: 0.8rem; cursor: {soloLectura ? 'default' : 'pointer'}; opacity: {soloLectura ? 0.6 : 1}; text-align: center; transition: all 0.15s ease;"
                          >{grade}</button>
                        {/each}
                      </div>
                    </div>
                  {/each}
                </div>
              {/each}
            </div>
          {/if}
        </div>
      </div>
    {/if}

    <!-- Mobile: Student List Modal -->
    {#if isMobile && showStudentList}
      <div style="position: fixed; inset: 0; z-index: 200000; display: flex; align-items: flex-end; justify-content: center;">
        <div onclick={() => showStudentList = false} style="position: absolute; inset: 0; background: var(--modal-overlay); backdrop-filter: blur(4px);"></div>
        <div style="position: relative; background: var(--bg-elevated); border: 1px solid var(--border); border-bottom: none; border-radius:var(--radius-lg) var(--radius-lg) 0 0; width: 100%; max-height: 78dvh; display: flex; flex-direction: column; box-shadow:var(--shadow-lg);">
          <div style="padding: 1rem 1rem 0.5rem; border-bottom: 1px solid var(--border-light); display: flex; justify-content: space-between; align-items: center; flex-shrink: 0;">
            <div>
              <div style="color: var(--text-primary); font-weight: bold; font-size: 1rem;">{t('notas.estudiantes')}</div>
              <div style="color: var(--text-muted); font-size: 0.75rem;">{t('notas.estudiantesConteo', { n: filteredNotas.length })}</div>
            </div>
            <button class="modal-x" onclick={() => showStudentList = false} aria-label={t('comun.cerrar')} title={t('comun.cerrar')}><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg></button>
          </div>
          <div style="flex: 1; overflow: auto; padding: 0.3rem 0 calc(0.3rem + env(safe-area-inset-bottom)); -webkit-overflow-scrolling: touch;">
            {#each filteredNotas as est, idx}
              {@const isCurrent = idx === currentStudentIdx}
              {@const rawFinal = activeIndicadores.reduce((sum, ind) => sum + ind.criterios.reduce((s, c) => {
                const qv = notasCualitativas[`${est.estudianteId}-${c.id}`];
                if (qv && ['AA','AS','AF','AI'].includes(qv)) return s + Math.round(c.puntajeMaximo * (notaMapping[qv] || 0));
                return s;
              }, 0), 0)}
              {@const maxTotal = activeIndicadores.reduce((sum, i) => sum + i.criterios.reduce((s, c) => s + (c.puntajeMaximo || 0), 0), 0)}
              {@const escFinal = maxTotal > 0 ? (rawFinal / maxTotal) * 100 : 0}
              {@const grade = getGradeFromScore(escFinal)?.id || ''}
              {@const color = grade ? getGradeColor(grade) : 'var(--text-muted)'}
              <div onclick={() => { currentStudentIdx = idx; showStudentList = false; }}
                style="display: flex; align-items: center; gap: 0.6rem; padding: 0.7rem 1rem; background: {isCurrent ? 'rgba(var(--primary-rgb), 0.1)' : 'transparent'}; border-bottom: 1px solid var(--table-row-even); cursor: pointer; transition: background 0.1s;">
                <div style="width: 28px; height: 28px; border-radius: 50%; background: {isCurrent ? 'var(--primary-color)' : 'var(--border-light)'}; display: flex; align-items: center; justify-content: center; font-weight: bold; font-size: 0.75rem; color: {isCurrent ? '#fff' : 'var(--text-secondary)'}; flex-shrink: 0;">{idx + 1}</div>
                <!-- El color de sexo cede ante el resaltado: cuando la fila es la del
                     estudiante en curso, el nombre vuelve a su gris claro en
                     negrita, porque ahí el color de fondo y el avatar ya
                     marcan la selección y el nombre tiene que acompañar ese
                     cambio de peso/glose. En el resto de la lista manda el
                     color de sexo. -->
                <div style="flex: 1; font-weight: {isCurrent ? 'bold' : 'normal'}; font-size: 0.85rem; color: {isCurrent ? 'var(--text-primary)' : colorSexo(est.sexo)}; white-space: nowrap; overflow: hidden; text-overflow: ellipsis;">{est.estudianteNombre}</div>
                {#if grade}
                  <div style="color: {color}; font-weight: bold; font-size: 0.85rem;">{grade}</div>
                {/if}
              </div>
            {/each}
          </div>
        </div>
      </div>
    {/if}

    <!-- Desktop: Table View -->
    {#if !isMobile && !loading && estudiantes.length > 0}
      <div class="category-card" style="flex: 1; min-height: 0; width: 100%; max-width: 100%; overflow: visible; display: flex; flex-direction: column; padding: 0.75rem;">
        <div class="category-header notas-context-header" style="display: flex; justify-content: space-between; align-items: center; gap: 0.5rem; margin-bottom: 0.3rem; flex-shrink: 0; flex-wrap: nowrap;">
          <h3 style="margin: 0; font-size: 1.1rem; font-weight: 700; letter-spacing: -0.02em; color: var(--text-primary); display: flex; align-items: center; gap: 0.4rem; flex-shrink: 0; white-space: nowrap; max-width: 40%; overflow: hidden; text-overflow: ellipsis;">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="17" height="17" aria-hidden="true" style="color:var(--primary-color);flex-shrink:0"><path d="M5 4.5h14v15H5z"/><path d="M8.5 9h7"/><path d="M8.5 12.5h7"/><path d="M8.5 16h4.5"/></svg>
            {t('notas.estudiantes')} <span style="opacity: 0.7; font-size: 0.85em;">({filteredNotas.length})</span>
          </h3>
          <div style="display: flex; align-items: center; gap: 0.35rem; flex-wrap: nowrap; flex: 1 1 0; min-width: 0; justify-content: flex-start; overflow-x: auto; scrollbar-width: none; -webkit-overflow-scrolling: touch;">
            <span title={t('notas.sumanTitulo')} style="display: inline-flex; align-items: center; padding: 0.15rem 0.5rem; border-radius: 999px; background: color-mix(in srgb, var(--primary-color) 10%, transparent); border: 1px solid color-mix(in srgb, var(--primary-color) 22%, transparent); font-size: 0.7rem; font-weight: 600; color: var(--text-secondary); white-space: nowrap; flex-shrink: 0; cursor: help;">
              {t('notas.sumanSeccion')} <strong style="color: var(--primary-color); margin-left: 0.25rem;">{activeIndicadores.length}/{MAX_INDICADORES_ACTIVOS}</strong>
            </span>
            {#if seccionTieneExcepciones}
              <span title={t('notas.configPropiaTitulo')} style="display: inline-flex; align-items: center; padding: 0.15rem 0.5rem; border-radius: 999px; background: color-mix(in srgb, var(--info) 10%, transparent); border: 1px solid color-mix(in srgb, var(--info) 25%, transparent); font-size: 0.7rem; font-weight: 600; color: var(--info); white-space: nowrap; flex-shrink: 0; cursor: help;">{t('notas.configPropia')}</span>
            {/if}
            {#if indicadoresSeccion.length > activeIndicadores.length}
              <span title={t('notas.noSumanTitulo')} style="display: inline-flex; align-items: center; padding: 0.15rem 0.5rem; border-radius: 999px; background: var(--bg-tertiary); border: 1px solid var(--border); font-size: 0.7rem; font-weight: 600; color: var(--text-muted); white-space: nowrap; flex-shrink: 0;">{t('notas.noSumanCount', { n: indicadoresSeccion.length - activeIndicadores.length })}</span>
            {/if}
            {#if maxPuntosTotales !== 100}
              <span title={t('notas.maxRealTitulo', { n: activeIndicadores.length, pts: maxPuntosTotales })} style="display: inline-flex; align-items: center; padding: 0.15rem 0.5rem; border-radius: 999px; background: color-mix(in srgb, var(--warning) 12%, transparent); border: 1px solid color-mix(in srgb, var(--warning) 30%, transparent); font-size: 0.7rem; font-weight: 600; color: var(--warning); white-space: nowrap; flex-shrink: 0; cursor: help;">{t('notas.maxReal', { pts: maxPuntosTotales })}</span>
            {/if}
          </div>
          <!--
            Deshacer/Rehacer viven en la ESQUINA DERECHA de esta cabecera: son
            acciones de edición de la tabla que hay justo debajo, y así quedan
            junto a los contadores («Suman en esta sección») en vez de ocupar
            sitio en la barra de acciones.
          -->
          <div style="display:flex;align-items:center;gap:0.4rem;flex-shrink:0;">
            <button type="button" class="btn-mac btn-ghost" onclick={undo} disabled={history.length === 0}
              title={t('notas.deshacer')} aria-label={t('notas.deshacer')}
              style="width:42px;height:42px;padding:0;display:flex;align-items:center;justify-content:center;flex-shrink:0;opacity:{history.length === 0 ? 0.4 : 1};">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="19" height="19" aria-hidden="true"><path d="M9 7 4.5 11.5 9 16"/><path d="M4.5 11.5H14a5.5 5.5 0 0 1 0 11h-2"/></svg>
            </button>
            <button type="button" class="btn-mac btn-ghost" onclick={redo} disabled={redoStack.length === 0}
              title={t('notas.rehacer')} aria-label={t('notas.rehacer')}
              style="width:42px;height:42px;padding:0;display:flex;align-items:center;justify-content:center;flex-shrink:0;opacity:{redoStack.length === 0 ? 0.4 : 1};">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="19" height="19" aria-hidden="true"><path d="m15 7 4.5 4.5L15 16"/><path d="M19.5 11.5H10a5.5 5.5 0 0 0 0 11h2"/></svg>
            </button>
          </div>
        </div>

        <div class="notas-table-container scrollbar-compact" style="flex: 1; min-height: 0; overflow: auto; padding: 0; width: 100%; max-width: 100%; -webkit-overflow-scrolling: touch; border: 1px solid var(--border); border-radius:var(--radius-sm);">
          <table class="notas-table" style="width: 100%; min-width: max-content; border-collapse: separate; border-spacing: 0; font-size: 0.7rem;">
            <thead style="position: sticky; top: 0; z-index: 100;">
              <tr style="background: var(--bg-secondary);">
                <th style="padding: 0.3rem; text-align: center; font-weight: bold; color: var(--text-secondary); position: sticky; left: 0; z-index: 110; background: var(--bg-secondary); border-bottom: 2px solid var(--border); width: 35px;">{t('notas.col.num')}</th>
                <th style="padding: 0.3rem; text-align: left; font-weight: bold; color: var(--text-secondary); position: sticky; left: 35px; z-index: 110; background: var(--bg-secondary); border-bottom: 2px solid var(--border); min-width: 170px; width: 200px;">{t('notas.col.estudiante')}</th>
                {#each indicadoresSeccion as ind}
                  <th colspan={ind.criterios.length + 1} style="padding: 0.2rem; text-align: center; font-weight: bold; border-bottom: 2px solid {ind.activo ? 'var(--border)' : 'color-mix(in srgb, var(--text-muted) 25%, transparent)'};">
                    <div
                      role="button" tabindex="0"
                      onclick={(e) => abrirPopover('indicador', ind.id, 0, e)}
                      onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); abrirPopover('indicador', ind.id, 0, e as unknown as MouseEvent); } }}
                      title={ind.activo ? (ind.descripcion || t('notas.indicador', { n: ind.orden })) : `${ind.descripcion || t('notas.indicador', { n: ind.orden })} · ${t('notas.indicadorInactivo')}`}
                      style="background: {ind.activo ? 'rgba(var(--primary-rgb), 0.15)' : 'color-mix(in srgb, var(--text-muted) 8%, transparent)'}; padding: 0.2rem; border-radius:var(--radius-sm); border: 1px solid {ind.activo ? 'rgba(var(--primary-rgb), 0.4)' : 'color-mix(in srgb, var(--text-muted) 30%, transparent)'}; color: {ind.activo ? 'var(--text-secondary)' : 'var(--text-muted)'}; cursor: pointer; {ind.activo ? '' : 'border-style: dashed;'} transition: all 0.15s ease;">
                      <div style="display: flex; align-items: center; justify-content: center; gap: 0.3rem; font-weight: bold; font-size: 0.7rem; white-space: nowrap;">
                        <span>{t('notas.col.ind', { n: ind.orden })}{ind.activo ? '' : ' ·'}</span>
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="11" height="11" aria-hidden="true" style="flex: 0 0 auto; opacity:.7"><circle cx="12" cy="12" r="3.1"/><path d="M19.2 14.4a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-2.6 1.1v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-2.6-1.2l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0-1.1-2.6h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.2-2.6l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 2.6-1.1v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 2.6 1.2l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0 1.1 2.6h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4 1z"/></svg>
                        {#if ind.unidadNumero && ind.unidadNumero > 0}
                          <span style="display: inline-flex; flex: 0 0 auto; align-items: center; padding: 0.075rem 0.4rem; border-radius: 999px; background: color-mix(in srgb, {colorUnidadNotas(ind.unidadNumero)} 16%, transparent); border: 1px solid color-mix(in srgb, {colorUnidadNotas(ind.unidadNumero)} 40%, transparent); color: {colorUnidadNotas(ind.unidadNumero)}; font-size: 0.62rem; font-weight: 700; white-space: nowrap;">U{ind.unidadNumero}</span>
                        {/if}
                      </div>
                    </div>
                  </th>
                {/each}
                <th title={t('notas.col.acumuladoTitulo')} style="padding: 0.3rem; text-align: center; font-weight: bold; color: var(--primary-color); background: var(--bg-secondary); border-bottom: 2px solid color-mix(in srgb, var(--primary-color) 35%, transparent); position: sticky; right: 60px; z-index: 110; width: 62px;">
                  <div style="font-weight: bold; font-size: 0.7rem;">{t('notas.col.acumulado')}</div>
                  <div style="font-size: 0.55rem; color: var(--text-secondary);">{isQualitative ? 'pts' : '%'}</div>
                </th>
                <th title={t('notas.col.finalTitulo')} style="padding: 0.3rem; text-align: center; font-weight: bold; color: var(--success); background: var(--bg-secondary); border-bottom: 2px solid color-mix(in srgb, var(--success) 40%, transparent); position: sticky; right: 0; z-index: 110; width: 60px;">
                  <div style="font-weight: bold; font-size: 0.7rem;">{t('notas.col.final')}</div>
                  <div style="font-size: 0.55rem; color: var(--text-secondary);">{isQualitative ? 'Cual.' : '100'}</div>
                </th>
              </tr>
              <tr style="background: var(--bg-secondary);">
                <th style="position: sticky; left: 0; z-index: 110; background: var(--bg-secondary); border-bottom: 1px solid var(--border);"></th>
                <th style="position: sticky; left: 35px; z-index: 110; background: var(--bg-secondary); border-bottom: 1px solid var(--border);"></th>
                {#each indicadoresSeccion as ind}
                  {#each ind.criterios as crit}
                    <th
                      role="button" tabindex="0"
                      onclick={(e) => abrirPopover('criterio', ind.id, crit.id, e)}
                      onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); abrirPopover('criterio', ind.id, crit.id, e as unknown as MouseEvent); } }}
                      title={(crit.descripcion || t('notas.sinDescripcion')) + t('notas.criterioClic')}
                      style="padding: 0.2rem; text-align: center; color: {ind.activo ? 'var(--text-secondary)' : 'var(--text-muted)'}; font-size: 0.65rem; border-bottom: 1px solid var(--border); cursor: pointer;">
                      <div style="font-weight: bold;">C{crit.orden} <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="10" height="10" aria-hidden="true" style="vertical-align:-1px;opacity:.7"><circle cx="12" cy="12" r="3.1"/><path d="M19.2 14.4a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-2.6 1.1v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-2.6-1.2l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0-1.1-2.6h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.2-2.6l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 2.6-1.1v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 2.6 1.2l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0 1.1 2.6h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4 1z"/></svg></div>
                      {#if !isQualitative}<div style="font-size: 0.55rem; color: {ind.activo ? 'var(--success)' : 'var(--text-muted)'};">{crit.puntajeMaximo}</div>{/if}
                    </th>
                  {/each}
                  <th style="padding: 0.2rem; text-align: center; color: {ind.activo ? 'var(--text-secondary)' : 'var(--text-muted)'}; font-weight: bold; background: {ind.activo ? 'rgba(var(--primary-rgb), 0.08)' : 'color-mix(in srgb, var(--text-muted) 6%, transparent)'}; border-bottom: 1px solid var(--border);">
                    <div style="color: {ind.activo ? 'var(--success)' : 'var(--text-muted)'}; font-size: 0.6rem;">{ind.activo ? (isQualitative ? 'Cual.' : 'Tot') : t('notas.noSumaCorto')}</div>
                  </th>
                {/each}
                <th style="padding: 0.2rem; text-align: center; color: var(--text-secondary); font-weight: bold; background: var(--bg-secondary); position: sticky; right: 0; z-index: 110; border-bottom: 1px solid color-mix(in srgb, var(--success) 40%, transparent);">
                  <div style="color: var(--success); font-size: 0.65rem;">{isQualitative ? 'Cual.' : 'Tot'}</div>
                </th>
              </tr>
            </thead>
            <tbody>
              {#each filteredNotas as est, index}
                <tr class="notas-row" style="border-bottom: 2px solid var(--border);">
                  <td class="sticky-cell student-number" style="padding: 0.3rem; text-align: center; position: sticky; left: 0; z-index: 5; border-bottom: 1px solid var(--border-light); font-size: 0.65rem;">{index + 1}</td>
                  <td class="sticky-cell student-name" style="padding: 0.3rem; position: sticky; left: 35px; z-index: 5; border-bottom: 1px solid var(--border-light);">
                    <div style="font-weight: bold; font-size: 0.75rem; color: {colorSexo(est.sexo)}; line-height: 1.25; white-space: normal; overflow-wrap: anywhere; hyphens: auto;">{est.estudianteNombre}</div>
                  </td>
                  {#each indicadoresSeccion as ind}
                    {#each ind.criterios as crit}
                      {@const criterioIndex = criterioIndexMap.get(crit.id) ?? 0}
                      {@const inputKey = `row-${est.estudianteId}-col-${criterioIndex}`}
                      {@const key = `${est.estudianteId}-${crit.id}`}
                      {@const currentQualitativeValue = notasCualitativas[key] || ''}
                      <td style="padding: 0.15rem; text-align: center; border-bottom: 1px solid var(--border-light);">
                        <input
                          type="text"
                          value={currentQualitativeValue}
                          readonly={soloLectura}
                          onmousedown={(e) => handleMouseNotaClick(e, est.estudianteId, crit.id, criterioIndex)}
                          onauxclick={(e) => e.preventDefault()}
                          oncontextmenu={(e) => e.preventDefault()}
                          title={notasInputMode === 'mouse' ? t('notas.tooltip.raton') : t('notas.tooltip.teclado')}
                          oninput={(e) => {
                            hasUnsavedRef = true;
                            let rawVal = (e.target as HTMLInputElement).value.toUpperCase();
                            const val = rawVal.slice(0, 2);
                            const firstChar = val.charAt(0);
                            const isValidFirstChar = firstChar === '' || firstChar === 'A';
                            if (!isValidFirstChar) {
                              (e.target as HTMLInputElement).value = '';
                              notasCualitativas[key] = '';
                              (e.target as HTMLInputElement).style.borderColor = 'var(--danger)';
                              (e.target as HTMLInputElement).style.backgroundColor = 'color-mix(in srgb, var(--danger) 20%, transparent)';
                              setTimeout(() => { (e.target as HTMLInputElement).style.borderColor = ''; (e.target as HTMLInputElement).style.backgroundColor = ''; }, 1000);
                              return;
                            }
                            const secondChar = val.charAt(1);
                            // En 1er/2do grado la I se rechaza igual que cualquier
                            // letra que no forme una nota permitida (AI prohibido).
                            const segundasPermitidas = allowedQualitativeGrades.map(g => g.charAt(1));
                            const isValidSecondChar = secondChar === '' || segundasPermitidas.includes(secondChar);
                            if (!isValidSecondChar) {
                              (e.target as HTMLInputElement).value = val.charAt(0);
                              notasCualitativas[key] = val.charAt(0);
                              (e.target as HTMLInputElement).style.borderColor = 'var(--danger)';
                              (e.target as HTMLInputElement).style.backgroundColor = 'color-mix(in srgb, var(--danger) 20%, transparent)';
                              setTimeout(() => { (e.target as HTMLInputElement).style.borderColor = ''; (e.target as HTMLInputElement).style.backgroundColor = ''; }, 1000);
                            } else {
                              notasCualitativas[key] = val;
                              (e.target as HTMLInputElement).value = val;
                            }
                          }}
                          onkeydown={(e) => handleKeyDown(e, est.estudianteId, criterioIndex)}
                          onfocus={(e) => {
                            handleInputFocus();
                            (e.target as HTMLInputElement).select();
                          }}
                          onblur={(e) => {
                            const val = (e.target as HTMLInputElement).value.toUpperCase();
                            const isValid = notaEsPermitida(val);
                            if (!isValid) {
                              (e.target as HTMLInputElement).value = '';
                              notasCualitativas[key] = '';
                              handleInputBlur(est.estudianteId, crit.id, '');
                            } else {
                              notasCualitativas[key] = val;
                              handleInputBlur(est.estudianteId, crit.id, val);
                            }
                          }}
                          use:registerInput={inputKey}
                          style="width: 48px; padding: 0.15rem; font-size: {isQualitative ? '0.85rem' : '0.75rem'}; text-align: center; background: {isQualitative ? 'color-mix(in srgb, var(--primary-color) 10%, transparent)' : 'var(--input-bg)'}; border: 2px solid {currentQualitativeValue ? getGradeColor(currentQualitativeValue, crit.puntajeMaximo) : (isQualitative ? 'color-mix(in srgb, var(--primary-color) 40%, transparent)' : 'var(--border)')}; border-radius:var(--radius-sm); color: {currentQualitativeValue ? getGradeColor(currentQualitativeValue, crit.puntajeMaximo) : (isQualitative ? 'var(--primary-color)' : 'var(--text-primary)')}; text-transform: uppercase; font-weight: {currentQualitativeValue ? 'bold' : 'normal'}; outline: none; cursor: {soloLectura ? 'default' : 'text'};"
                          maxlength={2}
                        />
                      </td>
                    {/each}
                    <td style="padding: 0.2rem; text-align: center; font-weight: bold; background: {ind.activo ? 'rgba(var(--primary-rgb), 0.05)' : 'color-mix(in srgb, var(--text-muted) 8%, transparent)'}; border-bottom: 1px solid var(--border-light);">
                      {#each [ind] as indicador}
                        {@const totalIndicador = indicador.criterios.reduce((sum, c) => {
                          const qualValue = notasCualitativas[`${est.estudianteId}-${c.id}`];
                          if (qualValue && ['AA','AS','AF','AI'].includes(qualValue)) return sum + Math.round(c.puntajeMaximo * (notaMapping[qualValue] || 0));
                          return sum;
                        }, 0)}
                        {@const totalIndicadorRedondeado = Math.round(totalIndicador)}
                        {@const maximoIndicador = indicador.criterios.reduce((sum, c) => sum + (c.puntajeMaximo || 0), 0)}
                        {@const totalEscalado = maximoIndicador > 0 ? (totalIndicador / maximoIndicador) * 100 : 0}
                        {@const gradeConfig = getGradeFromScore(totalEscalado)}
                        {@const qualitativeGrade = isQualitative ? calcularNotaCualitativaFinal(indicador.criterios.map(c => notasCualitativas[`${est.estudianteId}-${c.id}`] || '')) : (gradeConfig?.id || 'AI')}
                        {@const displayColor = indicador.activo ? (qualitativeGrade ? getGradeColor(qualitativeGrade) : 'var(--text-secondary)') : 'var(--text-muted)'}
                        <div title={indicador.activo ? t('notas.tooltip.sumaTotal', { a: totalIndicadorRedondeado, b: maximoIndicador }) : t('notas.tooltip.inactivo', { a: totalIndicadorRedondeado, b: maximoIndicador })} style="color: {displayColor}; font-size: 0.75rem; font-weight: bold; {indicador.activo ? '' : 'opacity: 0.75;'}">
                          {#if indicador.activo}
                            {isQualitative ? qualitativeGrade : `${totalIndicadorRedondeado}${qualitativeGrade ? ` (${qualitativeGrade})` : ''}`}
                          {:else}
                            <span style="font-size: 0.7rem;">{isQualitative ? qualitativeGrade || '—' : totalIndicadorRedondeado}</span>
                            <span style="display: block; font-size: 0.5rem; font-weight: 400; color: var(--text-muted);">{t('notas.noSumaCorto')}</span>
                          {/if}
                        </div>
                      {/each}
                    </td>
                  {/each}
                  <td style="padding: 0.2rem; text-align: center; font-weight: bold; background: var(--bg-secondary); position: sticky; right: 60px; z-index: 5; border-bottom: 1px solid color-mix(in srgb, var(--primary-color) 20%, transparent); white-space: nowrap; min-width: 62px;">
                    {#each [{ id: 0 }]}
                      {@const rawTotalFinal = activeIndicadores.reduce((sum, ind) => sum + ind.criterios.reduce((s, c) => {
                        const qualValue = notasCualitativas[`${est.estudianteId}-${c.id}`];
                        if (qualValue && ['AA','AS','AF','AI'].includes(qualValue)) return s + Math.round(c.puntajeMaximo * (notaMapping[qualValue] || 0));
                        return s;
                      }, 0), 0)}
                      {@const maximoTotal = activeIndicadores.reduce((sum, i) => sum + i.criterios.reduce((s, c) => s + (c.puntajeMaximo || 0), 0), 0)}
                      {@const acumulado = maximoTotal > 0 ? Math.round((rawTotalFinal / maximoTotal) * 100) : 0}
                      <div title={t('notas.tooltip.acumulado', { a: rawTotalFinal, b: maximoTotal })} style="color: var(--primary-color); font-size: 0.78rem; font-weight: bold; padding: 0.15rem 0.3rem; border-radius:var(--radius-sm); display: inline-block;">
                        {acumulado}%
                      </div>
                    {/each}
                  </td>
                  <td style="padding: 0.2rem; text-align: center; font-weight: bold; background: var(--bg-secondary); position: sticky; right: 0; z-index: 5; border-bottom: 1px solid color-mix(in srgb, var(--success) 20%, transparent); white-space: nowrap; min-width: 50px;">
                    {#each [{ id: 0 }]}
                      {@const rawTotalFinal = activeIndicadores.reduce((sum, ind) => sum + ind.criterios.reduce((s, c) => {
                        const qualValue = notasCualitativas[`${est.estudianteId}-${c.id}`];
                        if (qualValue && ['AA','AS','AF','AI'].includes(qualValue)) return s + Math.round(c.puntajeMaximo * (notaMapping[qualValue] || 0));
                        return s;
                      }, 0), 0)}
                      {@const totalFinal = Math.round(rawTotalFinal)}
                      {@const maximoTotal = activeIndicadores.reduce((sum, i) => sum + i.criterios.reduce((s, c) => s + (c.puntajeMaximo || 0), 0), 0)}
                      {@const totalEscaladoFinal = maximoTotal > 0 ? (rawTotalFinal / maximoTotal) * 100 : 0}
                      {@const qualitativeFinal = isQualitative ? calcularNotaCualitativaFinal(activeIndicadores.map(i => calcularNotaCualitativaFinal(i.criterios.map(c => notasCualitativas[`${est.estudianteId}-${c.id}`] || '')))) : (getGradeFromScore(totalEscaladoFinal)?.id || 'AI')}
                      {@const faltanFinal = criteriosFaltantes(est.estudianteId)}
                      {#if !estaCompleto(est.estudianteId)}
                        <span class="nota-incompleta" title={t('notas.incompletoTooltip', { n: faltanFinal })}>
                          {t('notas.incompleto')}
                        </span>
                      {:else}
                        {@const displayColor = qualitativeFinal ? getGradeColor(qualitativeFinal) : 'var(--text-secondary)'}
                        <div title={t('notas.tooltip.total', { a: totalFinal, b: maximoTotal })} style="color: {displayColor}; font-size: 0.8rem; font-weight: bold; padding: 0.15rem 0.3rem; border-radius:var(--radius-sm); display: inline-block;">
                          {isQualitative ? qualitativeFinal : `${Math.round(totalEscaladoFinal)}${qualitativeFinal ? ` (${qualitativeFinal})` : ''}`}
                        </div>
                      {/if}
                    {/each}
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
    {/if}

    <!-- Empty States -->
    {#if !loading}
      {#if estudiantes.length > 0 && filteredNotas.length === 0}
        <div style="text-align: center; padding: 5rem 2rem; border: 2px dashed var(--border); border-radius:var(--radius-lg); margin: 1rem 0;">
          <div style="display:flex;justify-content:center;margin-bottom:1rem;color:var(--text-muted)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="44" height="44" aria-hidden="true"><circle cx="11" cy="11" r="6.8"/><path d="m20 20-3.6-3.6"/></svg></div>
          <h4 style="color: var(--text-secondary); margin-bottom: 0.5rem;">{t('notas.vacio.titulo')}</h4>
          <p style="color: var(--text-secondary); max-width: 400px; margin: 0 auto;">{t('notas.vacio.sinResultados', { q: searchTerm })}</p>
          <button class="btn-mac btn-ghost" onclick={() => searchTerm = ""} style="margin-top:1.5rem">{t('notas.limpiarBusqueda')}</button>
        </div>
      {:else if estudiantes.length === 0 && selectedGrado > 0 && selectedSeccion > 0}
        <div style="text-align: center; padding: 5rem 2rem; border: 2px dashed var(--border); border-radius:var(--radius-lg); margin: 1rem 0;">
          <div style="display:flex;justify-content:center;margin-bottom:1rem;color:var(--text-muted)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="44" height="44" aria-hidden="true"><circle cx="9" cy="8" r="3.2"/><path d="M3.5 19.5a5.5 5.5 0 0 1 11 0"/><path d="M16 5.6a3.2 3.2 0 0 1 0 5.6"/><path d="M17 14.2a5.5 5.5 0 0 1 3.5 5.3"/></svg></div>
          <h4 style="color: var(--text-secondary); margin-bottom: 0.5rem;">{t('notas.vacio.tituloAlt')}</h4>
          <p style="color: var(--text-secondary); max-width: 400px; margin: 0 auto;">
            {t('notas.vacio.sinEstudiantes', { grado: grados.find(g => g.id === selectedGrado)?.nombre || '', seccion: secciones.find(s => s.id === selectedSeccion)?.nombre || '' })}
          </p>
        </div>
      {:else if !selectedGrado || !selectedSeccion}
        <div style="text-align: center; padding: 5rem 2rem; border: 2px dashed var(--border); border-radius:var(--radius-lg); margin: 1rem 0;">
          <div style="display:flex;justify-content:center;margin-bottom:1rem;color:var(--text-muted)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="44" height="44" aria-hidden="true"><rect x="9" y="3" width="6" height="3.5" rx="1"/><path d="M7 5H5.5v16h13V5H17"/><path d="M9 11.5h6"/><path d="M9 15.5h4"/></svg></div>
          <h4 style="color: var(--text-secondary); margin-bottom: 0.5rem;">{t('notas.vacio.seleccioneFiltros')}</h4>
          <p style="color: var(--text-secondary); max-width: 400px; margin: 0 auto;">
            {t('notas.vacio.seleccioneDesc')}
          </p>
        </div>
      {/if}
    {/if}

    <!-- Popover de acciones (Instrumentos / Eliminar / Distribuir) -->
    {#if popAcciones}
      <div
        bind:this={popAccionesPanelEl}
        use:portalToBody
        role="menu"
        style="position: fixed; z-index: 99995; left: {popAcciones.x}px; top: {popAcciones.y}px; width: 242px; max-height: calc(100dvh - 16px); overflow-y: auto; overscroll-behavior: contain; background: var(--bg-elevated); backdrop-filter: blur(24px); -webkit-backdrop-filter: blur(24px); border: 1px solid var(--border); border-radius:var(--radius); box-shadow:var(--shadow-lg); padding: 0.4rem; box-sizing: border-box; display: flex; flex-direction: column; gap: 3px;">

        <button
          role="menuitem" disabled={indicadores.length === 0}
          onclick={() => accionPop(() => { showInstrumentosModal = true; })}
          title={t('notas.btn.instrumentosTitulo')}
          style="width:100%;display:flex;align-items:center;gap:0.55rem;padding:0.5rem 0.55rem;border-radius:var(--radius-sm);border:1px solid color-mix(in srgb, var(--info) 22%, transparent);background:color-mix(in srgb, var(--info) 8%, transparent);color:var(--info);cursor:pointer;text-align:left;transition:all 0.15s ease;opacity:{indicadores.length === 0 ? 0.45 : 1};"
          onmouseenter={(e) => { e.currentTarget.style.background = 'color-mix(in srgb, var(--info) 16%, transparent)'; }}
          onmouseleave={(e) => { e.currentTarget.style.background = 'color-mix(in srgb, var(--info) 8%, transparent)'; }}>
          <span style="display:flex;align-items:center;color:var(--info)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><rect x="9" y="3" width="6" height="3.5" rx="1"/><path d="M7 5H5.5v16h13V5H17"/><path d="M9 11.5h6"/><path d="M9 15.5h4"/></svg></span>
          <span style="flex:1;min-width:0;">
            <span style="display:block;font-weight:700;font-size:0.76rem;">{t('notas.btn.instrumentos')}</span>
            <span style="display:block;font-size:0.62rem;color:var(--text-secondary);">{t('notas.btn.instrumentosSub', { a: activeIndicadores.length, b: indicadores.length })}</span>
          </span>
        </button>

        <button
          role="menuitem" disabled={activeIndicadores.length === 0 || filteredNotas.length === 0 || soloLectura}
          onclick={() => accionPop(() => { distribuirTargets = {}; distribuirErrores = {}; distribuirOverwrite = true; showDistribuirModal = true; })}
          title={t('notas.popover.distribuirAuto')}
          style="width:100%;display:flex;align-items:center;gap:0.55rem;padding:0.5rem 0.55rem;border-radius:var(--radius-sm);border:1px solid color-mix(in srgb, var(--primary-color) 22%, transparent);background:color-mix(in srgb, var(--primary-color) 8%, transparent);color:var(--primary-color);cursor:pointer;text-align:left;transition:all 0.15s ease;opacity:{activeIndicadores.length === 0 || filteredNotas.length === 0 || soloLectura ? 0.45 : 1};"
          onmouseenter={(e) => { e.currentTarget.style.background = 'color-mix(in srgb, var(--primary-color) 16%, transparent)'; }}
          onmouseleave={(e) => { e.currentTarget.style.background = 'color-mix(in srgb, var(--primary-color) 8%, transparent)'; }}>
          <span style="display:flex;align-items:center;color:var(--primary-color)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><path d="M11 3.5 12.6 8 17 9.5 12.6 11 11 15.5 9.4 11 5 9.5 9.4 8z"/><path d="M18 14.5l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8z"/></svg></span>
          <span style="flex:1;min-width:0;">
            <span style="display:block;font-weight:700;font-size:0.76rem;">{t('notas.btn.distribuir')}</span>
            <span style="display:block;font-size:0.62rem;color:var(--text-secondary);">{t('notas.btn.distribuirSub', { n: activeIndicadores.length })}</span>
          </span>
        </button>

        <button
          role="menuitem" disabled={estudiantes.length === 0 || soloLectura}
          onclick={() => accionPop(() => {
            if (!selectedCorte || !selectedAsignatura) { bridge.emit("show-toast", { message: t('notas.del.previa'), type: "warning" }); return; }
            deleteMode = 'all'; deleteStudentId = 0; deleteIndicatorId = 0; showDeleteModal = true;
          })}
          title={t('notas.btn.eliminarNotas')}
          style="width:100%;display:flex;align-items:center;gap:0.55rem;padding:0.5rem 0.55rem;border-radius:var(--radius-sm);border:1px solid color-mix(in srgb, var(--danger) 22%, transparent);background:color-mix(in srgb, var(--danger) 8%, transparent);color:var(--danger);cursor:pointer;text-align:left;transition:all 0.15s ease;opacity:{estudiantes.length === 0 || soloLectura ? 0.45 : 1};"
          onmouseenter={(e) => { e.currentTarget.style.background = 'color-mix(in srgb, var(--danger) 16%, transparent)'; }}
          onmouseleave={(e) => { e.currentTarget.style.background = 'color-mix(in srgb, var(--danger) 8%, transparent)'; }}>
          <span style="display:flex;align-items:center;color:var(--danger)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><path d="M4 7h16"/><path d="M9.5 7V4.5h5V7"/><path d="M6.5 7l1 13h9l1-13"/><path d="M10.5 11v6M13.5 11v6"/></svg></span>
          <span style="flex:1;min-width:0;">
            <span style="display:block;font-weight:700;font-size:0.76rem;">{t('notas.btn.eliminarNotas')}</span>
            <span style="display:block;font-size:0.62rem;color:var(--text-secondary);">{t('notas.btn.eliminarNotasSub', { n: filteredNotas.length })}</span>
          </span>
        </button>

        <!-- Finalizar el corte desde el teléfono: la fila de acciones ya no
             tiene ancho para otro chip, así que vive aquí, junto a las otras
             acciones de administración. -->
        <button
          role="menuitem" disabled={corteFinalizado || procesandoFinalizado || cargandoFinalizado || selectedCorte <= 0}
          onclick={() => accionPop(() => { void finalizarCorte(); })}
          title={t('notas.finalizar.title')}
          style="width:100%;display:flex;align-items:center;gap:0.55rem;padding:0.5rem 0.55rem;border-radius:var(--radius-sm);border:1px solid color-mix(in srgb, var(--warning) 22%, transparent);background:color-mix(in srgb, var(--warning) 8%, transparent);color:var(--warning);cursor:pointer;text-align:left;transition:all 0.15s ease;opacity:{corteFinalizado || procesandoFinalizado || cargandoFinalizado || selectedCorte <= 0 ? 0.45 : 1};"
          onmouseenter={(e) => { e.currentTarget.style.background = 'color-mix(in srgb, var(--warning) 16%, transparent)'; }}
          onmouseleave={(e) => { e.currentTarget.style.background = 'color-mix(in srgb, var(--warning) 8%, transparent)'; }}>
          <span style="display:flex;align-items:center;color:var(--warning)">{@html ICONO.candado}</span>
          <span style="flex:1;min-width:0;font-weight:700;font-size:0.76rem;">{t('notas.finalizar.btn')}</span>
        </button>
      </div>
    {/if}

    <!-- Popover de indicador / criterio (anclado a la cabecera pulsada) -->
    {#if popover && popoverIndicador()}
      {@const indPop = popoverIndicador()}
      {@const critPop = popoverCriterio()}
      <div
        bind:this={popoverPanelEl}
        use:portalToBody
        role="dialog" aria-label={t('notas.popover.opciones')}
        style="position: fixed; z-index: 99995; left: {Math.max(8, Math.min(popover.x, (typeof window !== 'undefined' ? window.innerWidth : 1920) - Math.max(228, popover.ancho + 12)))}px; top: {popover.y}px; min-width: 220px; max-width: 280px; max-height: calc(100dvh - 16px); overflow-y: auto; overscroll-behavior: contain; background: var(--bg-elevated); backdrop-filter: blur(24px); -webkit-backdrop-filter: blur(24px); border: 1px solid var(--border); border-radius:var(--radius); box-shadow:var(--shadow-lg); padding: 0.45rem; box-sizing: border-box;">
        {#if popover.tipo === 'indicador' && indPop && popover.modo === 'elegir'}
          <div style="padding: 0.35rem 0.5rem 0.45rem; border-bottom: 1px solid var(--border); margin-bottom: 0.3rem;">
            <div style="font-size: 0.78rem; font-weight: 700; color: var(--text-primary);">{t('notas.elegir.lleno', { n: MAX_INDICADORES_ACTIVOS })}</div>
            <div style="font-size: 0.66rem; color: var(--text-muted); line-height: 1.35;">{t('notas.elegir.desc1', { n: indPop.orden })} <strong style="color:var(--text-secondary);">{t('notas.elegir.desc2')}</strong> {t('notas.elegir.desc3')}</div>
          </div>
          <div style="max-height: 260px; overflow-y: auto; display: flex; flex-direction: column; gap: 4px;">
            {#each activeIndicadores as cand (cand.id)}
              {@const nConNota = estudiantesConNota(cand)}
              {@const ptsCand = puntosDeIndicador(cand)}
              <button
                onclick={() => intercambiarActivo(indPop, cand)}
                disabled={procesandoAccion}
                title={t('notas.elegir.swapTitle', { a: cand.orden, b: indPop.orden })}
                style="width: 100%; display: flex; align-items: center; gap: 0.5rem; padding: 0.45rem 0.5rem; border-radius:var(--radius-sm); border: 1px solid color-mix(in srgb, var(--warning) 28%, transparent); background: color-mix(in srgb, var(--warning) 7%, transparent); color: var(--warning); font-size: 0.74rem; cursor: pointer; text-align: left; transition: all 0.15s ease;">
                <span style="display:flex;align-items:center;color:var(--warning)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><path d="M4 8.5h13l-3.2-3.2"/><path d="M20 15.5H7l3.2 3.2"/></svg></span>
                <span style="flex: 1; min-width: 0;">
                  <span style="display: block; font-weight: 700; font-size: 0.74rem;">{t('notas.indicador', { n: cand.orden })} · {isQualitative ? t('notas.elegir.cualitativo') : ptsCand + ' pts'}</span>
                  <span style="display: block; font-size: 0.62rem; color: var(--text-secondary); overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">{cand.descripcion || t('notas.sinDescripcion')}</span>
                </span>
                <span style="font-size: 0.6rem; padding: 0.1rem 0.3rem; border-radius:var(--radius-sm); background: {nConNota > 0 ? 'color-mix(in srgb, var(--success) 15%, transparent)' : 'var(--border-light)'}; color: {nConNota > 0 ? 'var(--success)' : 'var(--text-muted)'}; white-space: nowrap; flex-shrink: 0;" title={nConNota > 0 ? t('notas.elegir.conservaTitle', { n: nConNota }) : t('notas.sinNotas')}>
                  {nConNota > 0 ? t('notas.elegir.conservaCount', { n: nConNota }) : t('notas.elegir.vacio')}
                </span>
              </button>
            {/each}

          </div>
          <button
            onclick={cerrarPopover}
            style="width: 100%; margin-top: 0.35rem; padding: 0.4rem; border-radius:var(--radius-sm); border: 1px solid var(--border); background: transparent; color: var(--text-secondary); font-size: 0.72rem; font-weight: 600; cursor: pointer;">{t('comun.cancelar')}</button>
        {:else if popover.tipo === 'indicador' && indPop}
          {@const sumaEnSeccion = idsActivos.includes(indPop.id)}
          <div style="padding: 0.35rem 0.5rem 0.45rem; border-bottom: 1px solid var(--border); margin-bottom: 0.3rem;">
            <div style="font-size: 0.78rem; font-weight: 700; color: var(--text-primary);">{t('notas.indicador', { n: indPop.orden })}</div>
            <div style="font-size: 0.66rem; color: var(--text-muted);">{indPop.descripcion || t('notas.sinDescripcion')} · {t('notas.criteriosCount', { n: indPop.criterios.length })} · {isQualitative ? t('notas.elegir.cualitativo') : puntosDeIndicador(indPop) + ' pts'}</div>
            <div style="font-size: 0.62rem; color: var(--text-muted); margin-top: 0.15rem;">{colegios.find(c => c.id === selectedColegio)?.nombre || '—'} · {t('notas.chip.seccion')} <strong style="color:var(--text-secondary);">{secciones.find(s => s.id === selectedSeccion)?.nombre || '—'}</strong> · {sumaEnSeccion ? t('notas.popover.sumaAqui') : t('notas.popover.noSumaAqui')}</div>
          </div>
          <button
            onclick={() => alternarActivoIndicador(indPop)}
            disabled={procesandoAccion}
            style="width: 100%; display: flex; align-items: center; gap: 0.5rem; padding: 0.5rem 0.55rem; border-radius:var(--radius-sm); border: 1px solid {sumaEnSeccion ? 'color-mix(in srgb, var(--warning) 30%, transparent)' : 'color-mix(in srgb, var(--success) 30%, transparent)'}; background: {sumaEnSeccion ? 'color-mix(in srgb, var(--warning) 10%, transparent)' : 'color-mix(in srgb, var(--success) 10%, transparent)'}; color: {sumaEnSeccion ? 'var(--warning)' : 'var(--success)'}; font-size: 0.78rem; font-weight: 600; cursor: pointer; text-align: left; transition: all 0.15s ease;">
            <span style="display:flex;align-items:center;color:{sumaEnSeccion ? 'var(--warning)' : 'var(--success)'}">{#if sumaEnSeccion}<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><path d="M2.5 12S6 6.2 12 6.2 21.5 12 21.5 12 18 17.8 12 17.8 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="2.8"/></svg>{:else}<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7"/></svg>{/if}</span>
            <span>{sumaEnSeccion ? t('notas.popover.dejarSumar') : t('notas.popover.sumarSeccion')}</span>
          </button>
          <div style="font-size: 0.62rem; color: var(--text-muted); padding: 0.2rem 0.55rem 0.35rem; line-height: 1.3;">
            {#if sumaEnSeccion}
              {t('notas.popover.ayuda1')}
            {:else if activeIndicadores.length >= MAX_INDICADORES_ACTIVOS}
              {t('notas.popover.ayuda2', { n: MAX_INDICADORES_ACTIVOS, a: activeIndicadores.length })}
            {:else}
              {t('notas.popover.ayuda3', { a: activeIndicadores.length, b: MAX_INDICADORES_ACTIVOS })}
            {/if}
          </div>
          {#if seccionTieneExcepciones}
            <button
              onclick={restablecerActivosSeccion}
              disabled={procesandoAccion}
              title={t('notas.popover.restablecerTitulo')}
              style="width: 100%; display: flex; align-items: center; gap: 0.5rem; padding: 0.45rem 0.55rem; border-radius:var(--radius-sm); border: 1px solid color-mix(in srgb, var(--text-secondary) 30%, transparent); background: color-mix(in srgb, var(--text-secondary) 8%, transparent); color: var(--text-secondary); font-size: 0.74rem; font-weight: 600; cursor: pointer; text-align: left; transition: all 0.15s ease; margin-bottom: 0.3rem;">
              <span style="display:flex;align-items:center;color:var(--text-secondary)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><path d="M4.5 12a7.5 7.5 0 1 0 2.3-5.4"/><path d="M4 4.5v4.2h4.2"/></svg></span>
              <span>{t('notas.popover.restablecer')}</span>
            </button>
          {/if}
          <button
            onclick={() => vaciarNotasIndicador(indPop)}
            disabled={procesandoAccion || soloLectura}
            style="width: 100%; display: flex; align-items: center; gap: 0.5rem; padding: 0.5rem 0.55rem; border-radius:var(--radius-sm); border: 1px solid color-mix(in srgb, var(--warning) 30%, transparent); background: color-mix(in srgb, var(--warning) 10%, transparent); color: var(--warning); font-size: 0.78rem; font-weight: 600; cursor: {soloLectura ? 'default' : 'pointer'}; opacity: {soloLectura ? 0.5 : 1}; text-align: left; transition: all 0.15s ease;">
            <span style="display:flex;align-items:center;color:var(--warning)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><path d="M19.5 4.5 11 13"/><path d="M10 12.5 5 18l6 2 3.5-5z"/></svg></span>
            <span>{t('notas.popover.vaciar')}</span>
          </button>
          <div style="font-size: 0.62rem; color: var(--text-muted); padding: 0.2rem 0.55rem 0.1rem; line-height: 1.3;">{t('notas.popover.vaciarAyuda', { n: indPop.criterios.length, corte: cortes.find(c => c.id === selectedCorte)?.nombre || t('notas.esteCorte') })}</div>
        {:else if popover.tipo === 'criterio' && indPop && critPop}
          <div style="padding: 0.35rem 0.5rem 0.45rem; border-bottom: 1px solid var(--border); margin-bottom: 0.3rem;">
            <div style="font-size: 0.78rem; font-weight: 700; color: var(--text-primary);">{t('notas.popover.criterioTitulo', { c: critPop.orden, i: indPop.orden })}</div>
            <div style="font-size: 0.66rem; color: var(--text-muted);">{critPop.descripcion || t('notas.sinDescripcion')}{!isQualitative ? t('notas.popover.maxPts', { n: critPop.puntajeMaximo }) : ''}</div>
          </div>
          <div style="font-size: 0.68rem; color: var(--primary-color); font-weight: 700; padding: 0.15rem 0.55rem 0.35rem; text-transform: uppercase; letter-spacing: 0.4px;">{t('notas.popover.aplicarTodos')}</div>
          <label style="display: flex; align-items: center; gap: 0.45rem; padding: 0.3rem 0.5rem 0.4rem 0.35rem; cursor: pointer;">
            <span class="switch" style="margin: 0;">
              <input type="checkbox" checked={aplicarSoloVacias} onchange={() => aplicarSoloVacias = !aplicarSoloVacias} />
              <span class="slider round" style="background: {aplicarSoloVacias ? 'var(--info)' : 'var(--border)'}; border-color: {aplicarSoloVacias ? 'transparent' : 'var(--border-hover)'};"></span>
            </span>
            <span style="line-height: 1.2;">
              <span style="display: block; font-size: 0.7rem; color: var(--text-secondary); font-weight: 500;">{t('notas.popover.soloVacias')}</span>
              <span style="display: block; font-size: 0.62rem; color: {aplicarSoloVacias ? 'var(--info)' : 'var(--text-secondary)'};">{aplicarSoloVacias ? t('notas.popover.soloVaciasEstado') : t('notas.popover.sobrescribeEstado')}</span>
            </span>
          </label>
          <div style="display: flex; gap: 4px; padding: 0 0.5rem 0.4rem;">
            {#each allowedQualitativeGrades as letra}
              <button
                onclick={() => aplicarNotaMasiva(indPop, critPop, letra)}
                disabled={procesandoAccion || soloLectura}
                style="flex: 1; padding: 0.32rem 0; border-radius: var(--radius-sm); border: 2px solid {getGradeColor(letra)}; background: transparent; color: {getGradeColor(letra)}; font-weight: 800; font-size: 0.72rem; cursor: {soloLectura ? 'default' : 'pointer'}; opacity: {soloLectura ? 0.5 : 1}; transition: all 0.15s ease;">{letra}</button>
            {/each}
          </div>
          <button
            onclick={() => eliminarCriterio(indPop, critPop)}
            disabled={procesandoAccion || soloLectura}
            style="width: 100%; display: flex; align-items: center; gap: 0.5rem; padding: 0.5rem 0.55rem; border-radius:var(--radius-sm); border: 1px solid color-mix(in srgb, var(--danger) 30%, transparent); background: color-mix(in srgb, var(--danger) 10%, transparent); color: var(--danger); font-size: 0.78rem; font-weight: 600; cursor: {soloLectura ? 'default' : 'pointer'}; opacity: {soloLectura ? 0.5 : 1}; text-align: left; transition: all 0.15s ease; margin-top: 0.15rem;">
            <span style="display:flex;align-items:center;color:var(--danger)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><path d="M4 7h16"/><path d="M9.5 7V4.5h5V7"/><path d="M6.5 7l1 13h9l1-13"/><path d="M10.5 11v6M13.5 11v6"/></svg></span>
            <span>{t('notas.popover.eliminarCriterio')}</span>
          </button>
          <div style="font-size: 0.62rem; color: var(--text-muted); padding: 0.2rem 0.55rem 0.1rem; line-height: 1.3;">{t('notas.popover.eliminarAyuda', { n: critPop.orden })}</div>
        {/if}
      </div>
    {/if}

    <!-- Distribuir Modal -->
    {#if showDistribuirModal && repIsAndroidMobile}
      <!--
        Android: full-height sheet with one card per student. The desktop table
        puts the target input and the resulting grade at opposite ends of a
        horizontally scrolling strip, so every keystroke needs a swipe to be
        checked. Here both live in the same card (current value on the name row,
        target and result on the control row), the header and the three switches
        collapse to two lines, and the footer stays pinned: no scrolling to see
        what a number does.
      -->
      <div class="distmov-wrap" use:portalToBody role="dialog" aria-modal="true" aria-label={t('notas.dist.titulo')}>
        <div class="distmov-head">
          <span class="distmov-hicon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15"><path d="M11 3.5 12.6 8 17 9.5 12.6 11 11 15.5 9.4 11 5 9.5 9.4 8z"/><path d="M18 14.5l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8z"/></svg></span>
          <div class="distmov-tit">
            <h3>{t('notas.dist.titulo')}</h3>
            {#if contextoChips.some((c) => c.label)}
              <p class="distmov-ctx">{contextoChips.filter((c) => c.label).map((c) => c.label).join(' · ')}</p>
            {/if}
          </div>
          <button class="modal-x" onclick={() => showDistribuirModal = false} aria-label={t('comun.cerrar')} title={t('comun.cerrar')}><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg></button>
        </div>

        <div class="distmov-opts">
          <label class="distmov-opt" title={distribuirOverwrite ? t('notas.dist.overwriteOn') : t('notas.dist.overwriteOff')}>
            <span class="switch">
              <input type="checkbox" checked={distribuirOverwrite} onchange={() => distribuirOverwrite = !distribuirOverwrite} />
              <span class="slider round" style="background: {distribuirOverwrite ? 'var(--primary-color)' : 'var(--border)'}; border-color: {distribuirOverwrite ? 'transparent' : 'var(--border-hover)'};"></span>
            </span>
            <span class="distmov-opt-txt">{t('notas.dist.movil.optOverwrite')}</span>
          </label>
          <label class="distmov-opt" title={distribuirC3 ? t('notas.dist.c3On') : t('notas.dist.c3Off')}>
            <span class="switch">
              <input type="checkbox" checked={distribuirC3} onchange={() => distribuirC3 = !distribuirC3} />
              <span class="slider round" style="background: {distribuirC3 ? 'var(--danger)' : 'var(--border)'}; border-color: {distribuirC3 ? 'transparent' : 'var(--border-hover)'};"></span>
            </span>
            <span class="distmov-opt-txt">{t('notas.dist.movil.optC3')}</span>
          </label>
          {#if cortesPrecios.length > 0}
            <label class="distmov-opt" title={t('notas.dist.notaFinalAnterior')}>
              <span class="switch">
                <input type="checkbox" checked={mostrarComparacion} onchange={() => mostrarComparacion = !mostrarComparacion} />
                <span class="slider round" style="background: {mostrarComparacion ? 'var(--primary-color)' : 'var(--border)'}; border-color: {mostrarComparacion ? 'transparent' : 'var(--border-hover)'};"></span>
              </span>
              <span class="distmov-opt-txt">{t('notas.dist.movil.optCompare')}</span>
            </label>
          {/if}
        </div>
        <!-- One state line: what the two switches would do. The comparison
             needs no text once loaded, its values are inside the cards. -->
        <div class="distmov-states">
          {distribuirOverwrite ? t('notas.dist.overwriteOn') : t('notas.dist.overwriteOff')}
          {' · '}{distribuirC3 ? t('notas.dist.c3On') : t('notas.dist.c3Off')}
        </div>
        {#if mostrarComparacion && cargandoComparacion}
          <div class="distmov-states" style="color:var(--primary-color)">{stripEmoji(t('notas.dist.cargandoAnt'))}</div>
        {/if}

        <div class="distmov-list scrollbar-compact-y">
          {#each filteredNotas as est, idx (est.estudianteId)}
            {@const d = distCard(est)}
            <div class="distmov-card">
              <div class="distmov-r1">
                <span class="distmov-idx">{idx + 1}</span>
                <span class="distmov-nom" style="color:{colorSexo(est.sexo)}" title={est.estudianteNombre}>{est.estudianteNombre}</span>
                <span class="distmov-cur" title={t('notas.dist.notaFinalActual', { nombre: corteActualNombre })}>
                  <span class="distmov-cur-lbl">{nombreCortoCorte(corteActualNombre)}</span>
                  <span class="distmov-val" style="color:{d.gradeActual ? getGradeColor(d.gradeActual) : 'var(--text-secondary)'}">{d.actual || '—'}</span>
                </span>
              </div>
              {#if mostrarComparacion && cortesPrecios.length > 0}
                <div class="distmov-comp">
                  {#each cortesPrecios as corte (corte.id)}
                    {@const pctPrev = comparacionCortes[corte.id]?.[est.estudianteId] ?? null}
                    {@const gradePrev = pctPrev === null ? '' : (getGradeFromScore(pctPrev)?.id || '')}
                    <span class="distmov-comp-item" title={t('notas.dist.corteTitulo', { nombre: corte.nombre, valor: pctPrev === null ? t('notas.dist.sinNotas') : (isQualitative ? gradePrev : pctPrev) })}>
                      <span class="distmov-comp-lbl">{nombreCortoCorte(corte.nombre)}</span>
                      {#if pctPrev === null}
                        <span class="distmov-comp-val" style="color:var(--text-muted)">—</span>
                      {:else if isQualitative}
                        <span class="distmov-comp-val" style="color:{gradePrev ? getGradeColor(gradePrev) : 'var(--text-secondary)'}">{gradePrev || '—'}</span>
                      {:else}
                        <span class="distmov-comp-val" style="color:{colorPctAnterior(pctPrev)}">{pctPrev}</span>
                      {/if}
                    </span>
                  {/each}
                </div>
              {/if}
              <div class="distmov-r3">
                {#if isQualitative}
                  <div class="distmov-grades">
                    {#each allowedQualitativeGrades as grade (grade)}
                      <button type="button" class="distmov-g" class:sel={d.upper === grade} style="--gc:{getGradeColor(grade)}"
                        onclick={() => distribuirTargets[est.estudianteId] = d.upper === grade ? '' : grade}>
                        {grade}
                      </button>
                    {/each}
                  </div>
                {:else}
                  <input class="distmov-input" class:input-error={distribuirErrores[est.estudianteId]} type="number" min="0" max="100" enterkeyhint="next"
                    value={d.target}
                    use:regDistInput={est.estudianteId}
                    oninput={(e) => onObjetivoInput(est.estudianteId, (e.target as HTMLInputElement).value, e.target as HTMLInputElement)}
                    onchange={(e) => onObjetivoChange(est.estudianteId, (e.target as HTMLInputElement).value, e.target as HTMLInputElement)}
                    onkeydown={(e) => {
                      const step = (e.key === 'Enter' || e.key === 'ArrowDown') ? 1 : e.key === 'ArrowUp' ? -1 : 0;
                      if (!step) return;
                      e.preventDefault();
                      const next = filteredNotas[idx + step];
                      if (next) distribuirInputs.get(next.estudianteId)?.focus();
                    }} />
                  {#if distribuirErrores[est.estudianteId]}
                    <span class="distmov-err" role="img" aria-label={t('notas.dist.objetivoRango', { min: minObjetivoCuantitativo })} title={t('notas.dist.objetivoRango', { min: minObjetivoCuantitativo })}>
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M12 7.5v5.5" /><path d="M12 16.5h.01" /></svg>
                    </span>
                  {/if}
                {/if}
                <span class="distmov-arrow" aria-hidden="true">→</span>
                <span class="distmov-res" title={isQualitative ? t('notas.dist.metaCual') : t('notas.dist.metaNum')}>
                  <span style="color:{d.gradeNext ? getGradeColor(d.gradeNext) : 'var(--text-muted)'}">{isQualitative ? (d.next || '—') : d.next}</span>
                  {#if !isQualitative && d.gradeNext}
                    <span class="distmov-res-g" style="color:{getGradeColor(d.gradeNext)}">{d.gradeNext}</span>
                  {/if}
                </span>
              </div>
            </div>
          {:else}
            <div class="distmov-empty">{t('notas.dist.movil.empty')}</div>
          {/each}
        </div>

        <div class="distmov-foot">
          <span class="distmov-count">{t('notas.dist.movil.targets', { n: distTargetCount })}</span>
          <button class="btn-mac" onclick={() => showDistribuirModal = false}>{t('comun.cancelar')}</button>
          <button class="btn-mac btn-primary" onclick={distribuirNotas}>{stripEmoji(t('notas.dist.aplicar'))}</button>
        </div>
      </div>
    {:else if showDistribuirModal}
      <!--
        Escritorio: la tabla. A diferencia de la hoja de Android, aquí cada
        estudiante es una fila completa; el padding holgado y los anchos mínimos
        existen para que el objetivo y su resultado se vean sin scroll vertical
        ni horizontal en una ventana de 1280px.
      -->
      <div class="distribuir-wrap" use:portalToBody role="dialog" aria-modal="true" aria-label={t('notas.dist.titulo')}>
        <div class="distribuir-backdrop" onpointerdown={() => showDistribuirModal = false}></div>
        <div class="distribuir-modal">
          <div class="dist-head">
            <div class="dist-head-ico" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="22" height="22"><path d="M11 3.5 12.6 8 17 9.5 12.6 11 11 15.5 9.4 11 5 9.5 9.4 8z"/><path d="M18 14.5l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8z"/></svg></div>
            <div class="dist-head-txt">
              <h3>{t('notas.dist.titulo')}</h3>
              <p class="dist-sub">{isQualitative ? t('notas.dist.subCual', { c3: distribuirC3 ? t('notas.dist.subCualC3') : '', sinC3: distribuirC3 ? '' : t('notas.dist.subCualSinC3') }) : t('notas.dist.subNum', { c3: distribuirC3 ? t('notas.dist.subCualC3') : '' })}</p>
              {#if !isQualitative}
                <p class="dist-hint">{t('notas.dist.consejo1')}<strong>C1 ≤ C2 ≤ C3</strong>{t('notas.dist.consejo2')}</p>
              {/if}
              {#if contextoChips.some((c) => c.label)}
                <div class="dist-chips">
                  {#each contextoChips as chip (chip.clave)}
                    {#if chip.label}
                      <SelectChip
                        clase="dist-chip-select"
                        value={chip.value}
                        options={chip.opciones}
                        icono={chip.icon}
                        acento={chip.color}
                        zIndex={200010}
                        label={chip.titulo}
                        titulo={t('notas.dist.chipTitle', { titulo: chip.titulo, label: chip.label })}
                        onDisabled={(o) => avisarCorteCerrado(o.label)}
                        onchange={(v) => cambiarFiltroDesdeChip(chip.clave, v)} />
                    {/if}
                  {/each}
                </div>
              {/if}
            </div>
            <button class="modal-x" onclick={() => showDistribuirModal = false} aria-label={t('comun.cerrar')} title={t('comun.cerrar')}><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg></button>
          </div>

          <!-- Opciones: toggles (switch global de App.css) con su texto de estado -->
          <div class="dist-opts">
            <label class="dist-opt">
              <span class="switch">
                <input type="checkbox" checked={distribuirOverwrite} onchange={() => distribuirOverwrite = !distribuirOverwrite} />
                <span class="slider round" style="background: {distribuirOverwrite ? 'var(--primary-color)' : 'var(--border)'}; border-color: {distribuirOverwrite ? 'transparent' : 'var(--border-hover)'};"></span>
              </span>
              <span class="dist-opt-txt">
                <span class="dist-opt-lbl">{t('notas.popover.sobrescribir')}</span>
                <span class="dist-opt-state" style="--state:{distribuirOverwrite ? 'var(--primary-color)' : 'var(--success)'};">{distribuirOverwrite ? t('notas.dist.overwriteOn') : t('notas.dist.overwriteOff')}</span>
              </span>
            </label>
            <label class="dist-opt">
              <span class="switch">
                <input type="checkbox" checked={distribuirC3} onchange={() => distribuirC3 = !distribuirC3} />
                <span class="slider round" style="background: {distribuirC3 ? 'var(--danger)' : 'var(--border)'}; border-color: {distribuirC3 ? 'transparent' : 'var(--border-hover)'};"></span>
              </span>
              <span class="dist-opt-txt">
                <span class="dist-opt-lbl">{t('notas.popover.modificarC3')}</span>
                <span class="dist-opt-state" style="--state:{distribuirC3 ? 'var(--danger)' : 'var(--warning)'};">{distribuirC3 ? t('notas.dist.c3On') : t('notas.dist.c3Off')}</span>
              </span>
            </label>
            {#if cortesPrecios.length > 0}
              <label class="dist-opt">
                <span class="switch">
                  <input type="checkbox" checked={mostrarComparacion} onchange={() => mostrarComparacion = !mostrarComparacion} />
                  <span class="slider round" style="background: {mostrarComparacion ? 'var(--primary-color)' : 'var(--border)'}; border-color: {mostrarComparacion ? 'transparent' : 'var(--border-hover)'};"></span>
                </span>
                <span class="dist-opt-txt">
                  <span class="dist-opt-lbl">{t('notas.popover.compararCortes')}</span>
                  <span class="dist-opt-state" style="--state:{cargandoComparacion ? 'var(--primary-color)' : 'var(--text-muted)'};">
                    {#if cargandoComparacion}{t('notas.dist.cargandoAnt')}
                    {:else if mostrarComparacion}{t(cortesPrecios.length > 1 ? 'notas.dist.colConNotaN' : 'notas.dist.colConNota1', { n: cortesPrecios.length })}
                    {:else}{t('notas.dist.notaFinalAnterior')}{/if}
                  </span>
                </span>
              </label>
            {/if}
          </div>

          <div class="dist-scroll scrollbar-compact-y">
            <table class="tabla-distribuir">
              <thead>
                <tr>
                  <th class="col-idx th-idx">#</th>
                  <th class="th-est">{t('notas.col.estudiante')}</th>
                  {#if mostrarComparacion}
                    {#each cortesPrecios as corte (corte.id)}
                      <th class="th-corte" title={corte.nombre}>
                        <span class="th-nom">{nombreCortoCorte(corte.nombre)}</span>
                        <span class="th-sub">{t('notas.dist.corte')}</span>
                      </th>
                    {/each}
                  {/if}
                  <th class="th-actual" title={t('notas.dist.corteDistribuyendo', { nombre: corteActualNombre })}>
                    <span class="th-nom">{nombreCortoCorte(corteActualNombre)}</span>
                    <span class="th-sub">{t('notas.dist.corteActual')}</span>
                  </th>
                  <!-- Se quitó la columna "Meta" (solo cualitativo): repetía literalmente
                       la letra elegida en la columna "Nota objetivo" de la derecha, sin
                       aportar nada. Su sentido de "total objetivo" solo aplica a las notas
                       numéricas, y ese caso ya tiene su propia columna "Nuevo total". -->
                  <th class="th-res" title={isQualitative ? t('notas.dist.metaCual') : t('notas.dist.metaNum')}>{isQualitative ? t('notas.dist.nuevaNota') : t('notas.dist.resultante')}</th>
                  <th class="th-goal">{isQualitative ? t('notas.dist.notaObjetivo') : t('notas.dist.nuevoTotal')}</th>
                </tr>
              </thead>
              <tbody>
                {#each filteredNotas as est, idx}
                  <tr>
                    <td class="col-idx">{idx + 1}</td>
                    <td class="td-est" title={est.estudianteNombre} style="color:{colorSexo(est.sexo)}">{est.estudianteNombre}</td>
                    {#if mostrarComparacion}
                      {#each cortesPrecios as corte (corte.id)}
                        {@const pctPrevCorte = comparacionCortes[corte.id]?.[est.estudianteId] ?? null}
                        {@const gradePrevCorte = pctPrevCorte === null ? '' : (getGradeFromScore(pctPrevCorte)?.id || '')}
                        <td class="td-corte" title={t('notas.dist.corteTitulo', { nombre: corte.nombre, valor: pctPrevCorte === null ? t('notas.dist.sinNotas') : (isQualitative ? gradePrevCorte : pctPrevCorte) })} style="color:{isQualitative ? (gradePrevCorte ? getGradeColor(gradePrevCorte) : 'var(--text-secondary)') : colorPctAnterior(pctPrevCorte)}">
                          {#if pctPrevCorte === null}
                            <span class="dist-none">—</span>
                          {:else if isQualitative}
                            <span class="dist-strong">{gradePrevCorte || '—'}</span>
                          {:else}
                            <span class="dist-strong">{pctPrevCorte}</span>
                          {/if}
                        </td>
                      {/each}
                    {/if}
                    <td class="td-actual" title={t('notas.dist.notaFinalActual', { nombre: corteActualNombre })}>
                      {#if isQualitative}
                        {@const qualValues = allCriterios.map(c => notasCualitativas[`${est.estudianteId}-${c.id}`] || '')}
                        <!-- Igual que en la tabla de notas: sin todos los criterios
                             activos calificados no hay nota final, así que la
                             columna queda vacía en vez de caer al 0 % (AI). -->
                        {@const gradeActual = estaCompleto(est.estudianteId)
                          ? (calcularNotaCualitativaFinal(qualValues) || '')
                          : ''}
                        <span class="dist-strong" style="color:{gradeActual ? getGradeColor(gradeActual) : 'var(--text-secondary)'}">{gradeActual || '—'}</span>
                      {:else}
                        {@const pctActual = calcularPctActual(est.estudianteId)}
                        {@const gradeActual = getGradeFromScore(pctActual)?.id || ''}
                        <span class="dist-strong" style="color:{gradeActual ? getGradeColor(gradeActual) : 'var(--text-secondary)'}">{pctActual}</span>
                      {/if}
                    </td>
                    <td class="td-res">
                      {#if isQualitative}
                        <!-- "Nueva Nota": queda VACÍA hasta que se elige una letra.
                             Mostrar antes el equivalente de la nota actual era
                             engañoso: parecía un resultado ya calculado cuando en
                             realidad no se había tocado nada, y esa información
                             ya está en la columna "Nota final actual" de la
                             izquierda. El guion es el marcador de "vacío" que ya
                             usa el resto de la tabla para "sin datos". -->
                        {@const objetivoQual = distribuirTargets[est.estudianteId]?.trim().toUpperCase() || ''}
                        {@const gradePrev = allowedQualitativeGrades.includes(objetivoQual)
                          ? (previewQualitativeGrade(objetivoQual) || '')
                          : ''}
                        {#if gradePrev}
                          <span class="dist-strong dist-big" style="color:{getGradeColor(gradePrev)}">{gradePrev}</span>
                        {:else}
                          <span class="dist-none">—</span>
                        {/if}
                      {:else}
                        {@const pctPrev = calcularPctPreview(est.estudianteId, distribuirTargets[est.estudianteId])}
                        {@const gradePrevNum = getGradeFromScore(pctPrev)?.id || ''}
                        <span class="dist-strong" style="color:{gradePrevNum ? getGradeColor(gradePrevNum) : 'var(--primary-color)'}">{pctPrev}</span>
                      {/if}
                    </td>
                    <td class="td-goal">
                      {#if isQualitative}
                        <div class="dist-grades">
                          {#each allowedQualitativeGrades as grade}
                            {@const isSelected = distribuirTargets[est.estudianteId]?.trim().toUpperCase() === grade}
                            <button
                              type="button"
                              class="btn-grade"
                              class:sel={isSelected}
                              style="--gc:{getGradeColor(grade)}"
                              onclick={() => {
                                distribuirTargets[est.estudianteId] = isSelected ? '' : grade;
                                distribuirTargets = distribuirTargets;
                              }}
                            >{grade}</button>
                          {/each}
                        </div>
                      {:else}
                        <div class="objetivo-wrap">
                          <input class="input-total" class:input-error={distribuirErrores[est.estudianteId]} type="number" min="0" max="100" enterkeyhint="next" value={distribuirTargets[est.estudianteId] ?? ''}
                            use:regDistInput={est.estudianteId}
                            oninput={(e) => onObjetivoInput(est.estudianteId, (e.target as HTMLInputElement).value, e.target as HTMLInputElement)}
                            onchange={(e) => onObjetivoChange(est.estudianteId, (e.target as HTMLInputElement).value, e.target as HTMLInputElement)}
                            onwheel={(e) => (e.currentTarget as HTMLInputElement).blur()}
                            onkeydown={(e) => { if (e.key === 'ArrowUp' || e.key === 'ArrowDown') { e.preventDefault(); const dir = e.key === 'ArrowUp' ? -1 : 1; const next = filteredNotas[idx + dir]; if (next) distribuirInputs.get(next.estudianteId)?.focus(); } }} />
                          {#if distribuirErrores[est.estudianteId]}
                            <span class="objetivo-error" role="img" aria-label={t('notas.dist.objetivoRango', { min: minObjetivoCuantitativo })} title={t('notas.dist.objetivoRango', { min: minObjetivoCuantitativo })}>
                              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="15" height="15" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M12 7.5v5.5" /><path d="M12 16.5h.01" /></svg>
                            </span>
                          {/if}
                        </div>
                      {/if}
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>

          <div class="distribuir-actions">
            <button class="btn-mac" onclick={() => showDistribuirModal = false}>{t('comun.cancelar')}</button>
            <button class="btn-mac btn-primary" onclick={distribuirNotas} disabled={soloLectura}>{stripEmoji(t('notas.dist.aplicar'))}</button>
          </div>
        </div>
      </div>
    {/if}

    <!-- Instrumentos de evaluación -->
    {#if showInstrumentosModal}
      <div class="inst-wrap" use:portalToBody style="position: fixed; inset: 0; z-index: 200000; display: flex; align-items: center; justify-content: center; overflow-y: auto; overscroll-behavior: contain; padding: max(1rem, env(safe-area-inset-top)) 1rem max(1rem, env(safe-area-inset-bottom));">
        <div onclick={() => showInstrumentosModal = false} style="position: absolute; inset: 0; background: var(--modal-overlay); backdrop-filter: blur(4px);"></div>
        <div class="inst-modal" style="position: relative; background: var(--bg-elevated); border: 1px solid color-mix(in srgb, var(--info) 25%, transparent); border-radius:var(--radius-lg); width: min(1240px, 100%); max-height: calc(100dvh - 2rem); display: flex; flex-direction: column; overflow: hidden; box-shadow: 0 25px 60px -12px var(--modal-overlay);">
          <div class="inst-head" style="display: flex; align-items: flex-start; justify-content: space-between; gap: 0.75rem; padding: 1.1rem 1.75rem; border-bottom: 1px solid var(--border); flex-shrink: 0;">
            <div style="min-width: 0;">
              <h3 style="margin: 0; color: var(--text-primary); font-size: 1.15rem; font-weight: 700;">{t('notas.inst.titulo')}</h3>
              {#if contextoChips.some(c => c.label)}
                <div style="display: flex; align-items: center; gap: 0.4rem; flex-wrap: wrap; margin-top: 0.4rem;">
                  {#each contextoChips as chip (chip.titulo)}
                    {#if chip.label}
                      <span title={t('notas.dist.chipTitle', { titulo: chip.titulo, label: chip.label })} style="display: inline-flex; align-items: center; gap: 0.3rem; padding: 0.18rem 0.5rem; border-radius: 999px; background: color-mix(in srgb, {chip.color} 12%, transparent); border: 1px solid color-mix(in srgb, {chip.color} 28%, transparent); font-size: 0.7rem; color: var(--text-primary); white-space: nowrap; max-width: 220px; overflow: hidden; text-overflow: ellipsis;">
                        <span style="display:flex;align-items:center;color:{chip.color}">{@html chip.icon}</span>{chip.label}
                      </span>
                    {/if}
                  {/each}
                </div>
              {/if}
            </div>
            <button class="modal-x" onclick={() => showInstrumentosModal = false} aria-label={t('comun.cerrar')} title={t('comun.cerrar')}><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg></button>
          </div>

          <div class="inst-actions" style="display: flex; gap: 0.5rem; padding: 1rem 1.75rem 0; flex-shrink: 0;">
            <button onclick={generarTodosInstrumentos} disabled={generatingPdf}
              style="flex: 1; display: flex; align-items: center; justify-content: center; gap: 0.5rem; padding: 0.55rem; border-radius:var(--radius-sm); border: none; background:var(--info); color: #fff; font-weight: 700; font-size: 0.8rem; cursor: pointer; opacity: {generatingPdf ? 0.6 : 1};">
              {#if generatingPdf}<span class="btn-spinner"></span>{/if}
              {t('notas.inst.generarTodos')}
            </button>
          </div>

          <div class="inst-body" style="flex: 1; overflow-y: auto; padding: 0 1.75rem 1.75rem; min-height: 0;">
          <!-- Plantillas del CONSTRUCTOR (BD): la elección es POR INDICADOR y
               se guarda en la BD (set_indicador_plantilla) para que viaje con
               el sync. Cada fila de abajo tiene su propio selector. Las
               plantillas .xlsx de la carpeta Plantillas ya no existen: solo se
               crean con el constructor visual. -->
          {#if plantillasAsignatura.length === 0 && presetsAsignatura.length === 0}
            <div style="display: flex; align-items: center; gap: 0.5rem; padding: 0.65rem 0.8rem; background: color-mix(in srgb, var(--warning) 8%, transparent); border: 1px solid color-mix(in srgb, var(--warning) 35%, transparent); border-radius: var(--radius); margin-bottom: 1rem;">
              <span style="color: var(--warning); font-size: 0.72rem; flex: 1; display:flex; align-items:center; gap:0.35rem;"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="14" height="14" aria-hidden="true"><path d="M9.8 3.5h3.4v2.2a1.8 1.8 0 1 0 3.6 0v-.2h2.7v3.6h-.2a1.8 1.8 0 1 0 0 3.6h.2v3.6h-3.6v-.2a1.8 1.8 0 1 0-3.6 0v.2H9.4v-3.6h-.2a1.8 1.8 0 1 0 0-3.6h.2V5.5h1.8V3.5z"/></svg>{t('notas.inst.vaciaAsignatura', { asignatura: asignaturaActual || t('notas.chip.asignatura') })}</span>
            </div>
          {/if}

          {#each indicadoresSeccion as ind (ind.id)}
            <div style="display: flex; align-items: center; gap: 0.5rem; padding: 0.6rem 0.7rem; background: {ind.activo ? 'var(--table-row-even)' : 'color-mix(in srgb, var(--text-muted) 6%, transparent)'}; border: 1px solid {ind.activo ? 'var(--border-light)' : 'color-mix(in srgb, var(--text-muted) 22%, transparent)'}; border-radius: var(--radius); margin-bottom: 0.45rem; flex-wrap: wrap;">
              <span style="width: 26px; height: 26px; border-radius:var(--radius-sm); background: {ind.activo ? 'color-mix(in srgb, var(--info) 15%, transparent)' : 'color-mix(in srgb, var(--text-muted) 15%, transparent)'}; color: {ind.activo ? 'var(--info)' : 'var(--text-secondary)'}; display: flex; align-items: center; justify-content: center; font-weight: 700; font-size: 0.72rem; flex-shrink: 0;">{ind.orden}</span>
              <div style="flex: 1; min-width: 140px;">
                <div style="color: {ind.activo ? 'var(--text-primary)' : 'var(--text-secondary)'}; font-size: 0.8rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">{ind.descripcion || t('notas.sinDescripcionPar')}{#if !ind.activo}<span style="font-size: 0.62rem; color: var(--text-muted);">{' '}{t('notas.noSumaTotal')}</span>{/if}</div>
                <div style="color: var(--text-muted); font-size: 0.65rem;">{t('notas.criteriosCount', { n: ind.criterios.length })}</div>
              </div>
              <div class="inst-select" style="max-width:170px; min-width:0;">
                <SelectMac
                  label=""
                  value={valorPlantillaIndicador(ind)}
                  options={opcionesPlantilla(ind)}
                  onchange={(v) => elegirPlantillaInd(ind, String(v))} />
              </div>
              <button onclick={() => generarPDFInstrumento(ind)} disabled={generatingPdf}
                title={t('notas.inst.tituloPdf')}
                style="padding: 0.35rem 0.6rem; border-radius:var(--radius-sm); border: 1px solid color-mix(in srgb, var(--info) 35%, transparent); background: color-mix(in srgb, var(--info) 12%, transparent); color: var(--info); cursor: pointer; font-size: 0.7rem; font-weight: 700; flex-shrink: 0;">PDF</button>
            </div>
          {:else}
            <div style="text-align: center; padding: 1rem; color: var(--text-muted); font-size: 0.8rem;">{t('notas.inst.sinIndicadores')}</div>
          {/each}

          <p style="margin: 0.75rem 0 0; color: var(--text-muted); font-size: 0.68rem; text-align: center;">
            {t('notas.inst.pie')}
          </p>
         </div>
        </div>
      </div>
    {/if}

    <!-- Delete Modal -->
    {#if showDeleteModal}
      <div class="del-wrap" use:portalToBody style="position: fixed; inset: 0; z-index: 200000; display: flex; align-items: center; justify-content: center; overflow-y: auto; overscroll-behavior: contain; padding: max(1rem, env(safe-area-inset-top)) 1rem max(1rem, env(safe-area-inset-bottom));">
        <div onclick={() => showDeleteModal = false} style="position: absolute; inset: 0; background: var(--modal-overlay); backdrop-filter: blur(4px);"></div>
        <div class="del-modal" style="position: relative; background: var(--bg-elevated); border: 1px solid color-mix(in srgb, var(--danger) 25%, transparent); border-radius:var(--radius-lg); padding: 2rem; max-width: 520px; width: 100%; max-height: calc(100dvh - 2rem); overflow-y: auto; box-shadow:var(--shadow-lg);">
          <div style="display: flex; align-items: center; gap: 0.75rem; margin-bottom: 1.5rem;">
            <div style="width: 48px; height: 48px; border-radius:var(--radius); background: color-mix(in srgb, var(--danger) 12%, transparent); border: 1px solid color-mix(in srgb, var(--danger) 20%, transparent); display: flex; align-items: center; justify-content: center; flex-shrink: 0;color:var(--danger);"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="24" height="24" aria-hidden="true"><path d="M4 7h16"/><path d="M9.5 7V4.5h5V7"/><path d="M6.5 7l1 13h9l1-13"/><path d="M10.5 11v6M13.5 11v6"/></svg></div>
            <div>
              <h3 style="margin: 0; color: var(--text-primary); font-size: 1.2rem; font-weight: 700;">{t('notas.del.titulo')}</h3>
              <p style="margin: 0.25rem 0 0; color: var(--text-secondary); font-size: 0.8rem;">{t('notas.del.noDeshacer')}</p>
            </div>
          </div>

          <div style="display: flex; flex-direction: column; gap: 0.5rem; margin-bottom: 1.5rem;">
            <!-- Option: Todas -->
            <div onclick={() => deleteMode = 'all'}
              style="display: flex; align-items: flex-start; gap: 0.75rem; cursor: pointer; padding: 0.85rem 1rem; border-radius: var(--radius); background: {deleteMode === 'all' ? 'color-mix(in srgb, var(--danger) 8%, transparent)' : 'transparent'}; border: {deleteMode === 'all' ? '1.5px solid color-mix(in srgb, var(--danger) 40%, transparent)' : '1.5px solid var(--border-light)'}; transition: all 0.2s ease;">
              <div style="width: 22px; height: 22px; border-radius: 50%; flex-shrink: 0; margin-top: 1px; border: {deleteMode === 'all' ? '6px solid var(--danger)' : '2px solid var(--border-hover)'}; background: {deleteMode === 'all' ? 'var(--danger)' : 'transparent'};"></div>
              <div>
                <div style="color: var(--text-primary); font-weight: 600; font-size: 0.9rem;">{t('notas.del.todas')}</div>
                <div style="color: var(--text-muted); font-size: 0.75rem; margin-top: 2px;">{t('notas.del.todasDesc')}</div>
              </div>
            </div>

            <!-- Option: Por estudiante -->
            <div onclick={(e) => { if ((e.target as HTMLElement).closest('[data-selector]')) return; deleteMode = 'student'; deleteStudentId = 0; }}
              style="display: flex; align-items: flex-start; gap: 0.75rem; cursor: pointer; padding: 0.85rem 1rem; border-radius: var(--radius); background: {deleteMode === 'student' ? 'rgba(var(--primary-rgb), 0.08)' : 'transparent'}; border: {deleteMode === 'student' ? '1.5px solid rgba(var(--primary-rgb), 0.4)' : '1.5px solid var(--border-light)'};">
              <div style="width: 22px; height: 22px; border-radius: 50%; flex-shrink: 0; margin-top: 1px; border: {deleteMode === 'student' ? '6px solid var(--primary-color)' : '2px solid var(--border-hover)'}; background: {deleteMode === 'student' ? 'var(--primary-color)' : 'transparent'};"></div>
              <div style="flex: 1;">
                <div style="color: var(--text-primary); font-weight: 600; font-size: 0.9rem;">{t('notas.del.porEstudiante')}</div>
                <div style="color: var(--text-muted); font-size: 0.75rem; margin-top: 2px;">{t('notas.del.porEstudianteDesc')}</div>
                {#if deleteMode === 'student'}
                  <div data-selector style="width: 100%; margin-top: 0.5rem; min-width:0;">
                    <FilterSelect
                      value={deleteStudentId}
                      onChange={(v) => deleteStudentId = Number(v)}
                      placeholder={t('notas.del.selEstudiante')}
                      options={filteredNotas.map(n => ({ id: n.estudianteId, nombre: n.estudianteNombre }))} />
                  </div>
                {/if}
              </div>
            </div>

            <!-- Option: Por indicador -->
            <div onclick={(e) => { if ((e.target as HTMLElement).closest('[data-selector]')) return; deleteMode = 'indicator'; deleteIndicatorId = 0; }}
              style="display: flex; align-items: flex-start; gap: 0.75rem; cursor: pointer; padding: 0.85rem 1rem; border-radius: var(--radius); background: {deleteMode === 'indicator' ? 'color-mix(in srgb, var(--warning) 8%, transparent)' : 'transparent'}; border: {deleteMode === 'indicator' ? '1.5px solid color-mix(in srgb, var(--warning) 40%, transparent)' : '1.5px solid var(--border-light)'};">
              <div style="width: 22px; height: 22px; border-radius: 50%; flex-shrink: 0; margin-top: 1px; border: {deleteMode === 'indicator' ? '6px solid var(--warning)' : '2px solid var(--border-hover)'}; background: {deleteMode === 'indicator' ? 'var(--warning)' : 'transparent'};"></div>
              <div style="flex: 1;">
                <div style="color: var(--text-primary); font-weight: 600; font-size: 0.9rem;">{t('notas.del.porIndicador')}</div>
                <div style="color: var(--text-muted); font-size: 0.75rem; margin-top: 2px;">{t('notas.del.porIndicadorDesc')}</div>
                {#if deleteMode === 'indicator'}
                  <div data-selector style="width: 100%; margin-top: 0.5rem; min-width:0;">
                    <FilterSelect
                      value={deleteIndicatorId}
                      onChange={(v) => deleteIndicatorId = Number(v)}
                      placeholder={t('notas.del.selIndicador')}
                      options={indicadoresSeccion.filter(i => i.activo).map(ind => ({ id: ind.id, nombre: `${t('notas.indicador', { n: ind.orden })}: ${ind.descripcion || t('notas.indicador', { n: ind.orden })}` }))} />
                  </div>
                {/if}
              </div>
            </div>
          </div>

          <div style="display: flex; gap: 0.75rem; justify-content: flex-end; border-top: 1px solid var(--border-light); padding-top: 1rem;">
            <button onclick={() => showDeleteModal = false}
              style="padding: 0.6rem 1.2rem; border-radius:var(--radius-sm); background: transparent; border: 1px solid var(--border); color: var(--text-secondary); font-weight: 600; font-size: 0.85rem; cursor: pointer; transition: all 0.15s ease;">{t('comun.cancelar')}</button>
            <button onclick={handleDeleteNotas} disabled={deleting}
              style="padding: 0.6rem 1.4rem; border-radius:var(--radius-sm); background: {deleting ? 'color-mix(in srgb, var(--danger) 50%, transparent)' : 'var(--danger)'}; border: none; color: white; font-weight: 700; font-size: 0.85rem; cursor: {deleting ? 'not-allowed' : 'pointer'}; transition: all 0.2s ease; box-shadow: {deleting ? 'none' : '0 4px 14px color-mix(in srgb, var(--danger) 35%, transparent)'};">
              {deleting ? t('notas.del.eliminando') : t('comun.continuar')}
            </button>
          </div>
        </div>
      </div>
    {/if}



    </PageLayout>

{/if}

{#if mostrarReporteHtml && reporteHtml}
  <PrintPreviewModal html={reporteHtml} title={t('notas.vpre.titulo')} onClose={() => { reporteHtml = null; mostrarReporteHtml = false; }} />
{/if}

<style>
    .rep-context-title {
      flex: 0 0 auto;
      max-width: 40%;
    }

    .rep-context-chips {
      display: flex;
      align-items: center;
      gap: 0.35rem;
      flex-wrap: nowrap;
      flex: 1 1 0;
      min-width: 0;
      justify-content: flex-start;
      overflow-x: auto;
      scrollbar-width: none;
      -webkit-overflow-scrolling: touch;
    }

    .notas-context-chips {
      display: flex;
      align-items: center;
      gap: 0.35rem;
      flex-wrap: nowrap;
      flex: 1 1 0;
      min-width: 0;
      justify-content: flex-start;
      overflow-x: auto;
      scrollbar-width: none;
      -webkit-overflow-scrolling: touch;
    }

    /*
      Tabla del reporte de notas, en pantallas angostas.

      El padding de las celdas era de 1rem por lado, pensado para escritorio.
      Con 5 indicadores en una pantalla de teléfono eso obliga a un scroll
      horizontal largo para llegar al NF, que es la columna que más importa.

      ⚠️ El `!important` NO es descuido: el padding base está escrito como
      estilo INLINE en cada `th`/`td`, y el estilo en línea gana a cualquier
      regla de clase. Sin `!important` esta media query no aplicaría nada y el
      ajuste sería invisible. La solución alternative —mover el padding a una
      clase— sería más limpia, pero toca decenas de celdas del markup; se deja
      para una pasada aparte.
    */
    @media (max-width: 768px) {
      .rep-tabla th,
      .rep-tabla td { padding-left: 0.45rem !important; padding-right: 0.45rem !important; }
      .rep-tabla thead th { font-size: 0.75rem; }
      .rep-tabla tbody td { font-size: 0.85rem; }
    }

    @media print {
      :root{color-scheme:light!important}
      *,*::before,*::after{background-color:white!important;background-image:none!important;color:black;box-shadow:none!important;text-shadow:none!important;-webkit-print-color-adjust:exact!important;print-color-adjust:exact!important;position:static!important}
      html,body,#root,.app-layout,.main-content,.page-container{background:white!important;background-color:white!important;color:black!important;margin:0!important;padding:0!important;width:100%!important;height:auto!important;overflow:visible!important;display:block!important;position:static!important}
      nav,.sidebar,.navbar,.no-print,button,.filters-section,.background-decoration,.resizer,.loading-spinner,.input-container,.sidebar-nav,.sidebar-title,.filters-row,.category-card:not(.print-header):not(.table-card){display:none!important}
      .print-header{display:block!important;visibility:visible!important;width:100%!important;margin-bottom:20px!important;border-bottom:2px solid black!important;padding-bottom:10px!important;position:relative!important}
      .print-title{text-align:center!important;font-size:20pt!important;font-weight:bold!important;margin-bottom:10px!important;color:black!important;display:block!important}
      .print-grid{display:grid!important;grid-template-columns:1fr 1fr!important;gap:5px 20px!important;font-size:11pt!important;color:black!important}
      .category-card.table-card{display:block!important;background:white!important;padding:0!important;margin:0!important;border:none!important;box-shadow:none!important;position:relative!important}
      table{display:table!important;width:100%!important;border-collapse:collapse!important;border:1px solid black!important;margin-top:10px!important;color:black!important}
      thead{display:table-header-group!important}tr{page-break-inside:avoid!important}
      th,td{border:1px solid black!important;padding:6px 4px!important;text-align:center!important;background-color:white!important;position:static!important}
      th{background-color:#f2f2f2!important;font-weight:bold!important;color:black!important}
      td:first-child{text-align:left!important;padding-left:10px!important;font-weight:500!important;color:black!important}
      td[style*="color"],span[style*="color"]{-webkit-print-color-adjust:exact!important;print-color-adjust:exact!important}
      .main-content{padding:0!important}::-webkit-scrollbar{display:none!important}
    }
    .print-header{display:none}
    /* Tarjetas de las estadísticas del reporte: en NotasPage no existía ese
       estilo (los nombres de clase vienen del port de AsistenciaPage, pero el
       CSS es scoped a ese componente y acá nunca aplicó) → se veían como texto
       pelado. Se define acá, para que en ambos dispositivos aparezcan como
       tarjetas glass compactas. */
    .summary-card{background:var(--card-bg);backdrop-filter:var(--blur);-webkit-backdrop-filter:var(--blur);border:1px solid var(--card-border);border-radius:var(--radius);box-shadow:var(--shadow-sm);padding:.6rem .35rem;display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center;min-width:0;position:relative;overflow:hidden;transition:all .25s cubic-bezier(.4,0,.2,1)}
    .summary-card:hover{background:var(--bg-hover);border-color:var(--card-hover-border);}
    .summary-label{font-size:.63rem;font-weight:700;letter-spacing:.5px;text-transform:uppercase;color:var(--text-secondary);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:100%}
    .summary-value{font-size:1.05rem;font-weight:700;line-height:1.15;color:var(--text-primary)}
    .gender-labels{display:flex;gap:.5rem;justify-content:center;margin-top:2px;font-size:.6rem;color:var(--text-secondary)}
    .gender-m{color:var(--sexo-m,var(--info))}
    .gender-f{color:var(--sexo-f,var(--danger))}
    .rep-sigla{font-size:.62rem;font-weight:700;letter-spacing:.3px;color:var(--text-secondary);margin-left:.25rem;opacity:.75;vertical-align:middle}

    /*
      Compactación del reporte en pantalla angosta (móvil/tablet, Android incluido).

      ⚠️ Acá vivía el parche del bug "el reporte se ve como una card comprimida":
      la card de la tabla y `.asistencia-summary` se reparten la MISMA columna de
      altura, y las estadísticas (con `flex-shrink:0` en línea y un tope de
      `calc(100dvh - 170px)`) se la comían entera, dejando la tabla en una tira de
      pocos píxeles. El parche era darle a la tabla un piso de `45dvh` con
      `!important`.

      Ese piso YA NO HACE FALTA, y por eso se quitó: en Android vertical el
      reporte no dibuja la tabla, dibuja la boleta (ver `.rep-boleta`), así que no
      hay dos bloques compitiendo por la misma altura. Lo que queda es (a) la
      compactación de `.rep-tabla`, que sirve a la tabla de escritorio y a la de
      Android en horizontal, y (b) dejar que las estadísticas CEDAN espacio en vez
      de ganarlo, que sigue siendo correcto donde la tabla sí se dibuja.

      Los `!important` son a propósito: `flex-shrink`, `min-height` y
      `grid-template-columns` están escritos como estilo EN LÍNEA en esos divs, y
      el estilo en línea gana a cualquier regla de clase (misma razón que el
      `!important` del padding de `.rep-tabla`, más arriba).
    */
    @media (max-width:1024px){
      .rep-tabla th,.rep-tabla td{padding-left:.35rem!important;padding-right:.35rem!important}
      .rep-tabla thead th{font-size:.72rem!important}
      .rep-tabla tbody td{font-size:.77rem!important}
      .rep-tabla tbody td div{min-width:110px!important}
      .asistencia-summary{overflow-y:auto;-webkit-overflow-scrolling:touch;grid-template-columns:repeat(auto-fit,minmax(100px,1fr))!important;gap:.4rem!important;padding:.4rem!important;max-height:calc(100dvh - 170px);flex-shrink:1!important;min-height:0!important}
      .summary-card{min-height:50px!important;padding:.3rem .25rem!important}
      /* Las etiquetas quedaban en .56rem y con elipsis: "Promedio grupal" o
         "Estudiantes" se truncaban y se leían mal justo cuando la tabla deja de
         dibujarse (≤1024px = horizontal del teléfono / tablet). Un punto más
         grandes y con WRAP a 2 líneas en vez de recortar. La tarjeta crece con
         el contenido (`min-height` es solo piso), así que no se clipa nada. */
      .summary-label{font-size:.62rem!important;white-space:normal!important;text-overflow:clip!important;overflow-wrap:anywhere;line-height:1.15}
      .summary-value{font-size:.88rem!important}
      .gender-labels{font-size:.52rem!important}
    }

    /*
      BOLETA (Android en vertical): una tarjeta por estudiante.

      Elegida en vez de achicar más la tabla: con 7 columnas y
      `min-width:max-content` el scroll horizontal obligaba a ir y volver para
      leer una fila. Acá no hay scroll lateral y la NF (lo que el profesor mira)
      va destacada a la derecha del nombre.
    */
    .rep-boleta{
      display:flex;flex-direction:column;gap:.45rem;
      overflow-y:auto;-webkit-overflow-scrolling:touch;
      overscroll-behavior:contain;padding-right:2px;
    }
    .boleta-card{
      background:var(--card-bg);backdrop-filter:var(--blur);-webkit-backdrop-filter:var(--blur);
      border:1px solid var(--card-border);border-radius:var(--radius-lg);box-shadow:var(--shadow-sm);
      padding:.55rem .7rem;display:flex;flex-direction:column;gap:.4rem;
      transition:border-color .13s ease,box-shadow .13s ease;
    }
    .boleta-top{display:flex;align-items:center;gap:.5rem}
    .boleta-nombre{flex:1;min-width:0;font-size:.86rem;font-weight:600;line-height:1.2;overflow-wrap:anywhere}
    .boleta-nf{
      flex-shrink:0;display:inline-flex;align-items:baseline;gap:.2rem;
      font-size:.95rem;font-weight:800;line-height:1;
      padding:.25rem .5rem;border-radius:var(--radius-sm);
      background:rgba(var(--primary-rgb),.12);border:1px solid rgba(var(--primary-rgb),.25);
      white-space:nowrap;
    }
    .boleta-nf i{font-style:normal;font-size:.62rem;font-weight:700;opacity:.85}
    .boleta-chips{display:flex;flex-wrap:wrap;gap:.3rem}
    .boleta-chip{
      display:inline-flex;align-items:baseline;gap:.3rem;
      padding:.18rem .42rem;border-radius:var(--radius-sm);line-height:1.1;
      background:var(--bg-tertiary);border:1px solid var(--border-light);
    }
    .boleta-chip em{font-style:normal;font-size:.6rem;font-weight:700;letter-spacing:.3px;text-transform:uppercase;color:var(--text-secondary)}
    .boleta-chip b{font-size:.8rem;font-weight:800}
    .boleta-chip i{font-style:normal;font-size:.62rem;font-weight:700;opacity:.85}

    /*
      TIRA DE KPIs: las mismas estadísticas, en una sola línea horizontal, arriba
      de la boleta. Pisa la grilla compacta del bloque `@media` (que bajaba las
      etiquetas a .56rem y las volvía ilegibles) con reglas de mayor
      especificidad: `.kpi-strip .summary-card` (0,2,0) le gana a
      `.summary-card` (0,1,0) aunque las dos sean `!important`. El `!important`
      es imprescindible porque `display:grid` y las columnas van como estilo EN
      LÍNEA en el div.
    */
    .asistencia-summary.kpi-strip{
      display:flex!important;flex-wrap:nowrap!important;
      grid-template-columns:none!important;
      overflow-x:auto!important;overflow-y:hidden!important;-webkit-overflow-scrolling:touch;
      gap:.45rem!important;padding:0 0 .15rem!important;margin:0!important;
      flex-shrink:0!important;min-height:0!important;max-height:none!important;
    }
    .kpi-strip .summary-card{
      flex:0 0 auto!important;min-width:0!important;min-height:0!important;
      flex-direction:row!important;align-items:center!important;justify-content:flex-start!important;
      text-align:left!important;gap:.45rem!important;padding:.45rem .6rem!important;
    }
    .kpi-strip .summary-label{font-size:.68rem!important;white-space:nowrap!important}
    .kpi-strip .summary-value{font-size:1.05rem!important;white-space:nowrap}
    .kpi-strip .gender-labels{margin:0 0 0 auto!important;font-size:.66rem!important;white-space:nowrap}

    /* ─────────────────────────────────────────────────────────────────────
       NotasPage en Android: riel de filtros inline, acciones sin marco y la
       barra de estudiante + Nota Final fusionada. Reemplaza 5 tarjetas
       apiladas (~300px) por ~3 filas compactas (~135px).
       ───────────────────────────────────────────────────────────────────── */
    /* The filter rail, the action row and the button grid are no longer here:
       both Android modes of this page render `AndroidFilterBar`, whose geometry
       lives in the `.tb-*` block of `styles/utilities.css` (shared with
       Asistencia and Estudiantes, so the three bars are one structure). */

    /* Estudiante + Nota Final en DOS filas: el nombre completo necesita todo el
       ancho (envuelve a 2 líneas si es largo), así que la Nota Final baja a su
       propia fila en vez de robarle ancho al nombre. Antes eran una sola fila
       (~52px) pero el nombre se recortaba con elipsis. */
    .notas-barra-estudiante{
       display:flex;flex-direction:column;align-items:stretch;gap:.3rem;padding:.2rem;margin-top:0;flex-shrink:0;width:100%;
      background:var(--bg-elevated);border:1px solid var(--border-light);border-radius:var(--radius);
    }
    .nav-est-fila{
      width:100%;min-width:0;display:flex;align-items:center;justify-content:space-between;
      padding:.15rem;user-select:none;
    }
    .nf-est{
      width:100%;display:flex;align-items:center;justify-content:center;gap:.4rem;padding:.3rem .5rem;
      border-radius:var(--radius-sm);background:color-mix(in srgb, var(--success) 8%, transparent);border:1px solid color-mix(in srgb, var(--success) 30%, transparent);
    }
    .nf-incompleto{
      font-size:.82rem;font-weight:700;color:var(--warning);
    }

    /* Nota final incompleta (escritorio): mensaje, no un total parcial. */
    .nota-incompleta{
      display:inline-block;padding:.12rem .35rem;border-radius:999px;
      font-size:.62rem;font-weight:700;color:var(--warning);
      background:color-mix(in srgb, var(--warning) 12%, transparent);
      border:1px solid color-mix(in srgb, var(--warning) 30%, transparent);
    }

    /* Pestañas de indicador: filas de 4 chips en todo el ancho disponible,
       sin scroll horizontal. En móvil se envuelven en filas de 4. */
     .ind-tabs{
       display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:7px;overflow-x:visible;-webkit-overflow-scrolling:touch;
       padding:0 .05rem 2px;flex-shrink:0;width:100%;
     }
     .ind-tab{
       flex:none;display:flex;align-items:center;gap:.28rem;height:34px;padding:0 .45rem;
       width:100%;border-radius:var(--radius-sm);background:var(--bg-tertiary);border:1px solid var(--border);
       color:var(--text-secondary);font-weight:700;font-size:.78rem;cursor:pointer;transition:all .15s ease;
       min-width:0;box-sizing:border-box;
     }
    .ind-tab.activo{background:rgba(var(--primary-rgb),.16);border-color:rgba(var(--primary-rgb),.55);color:var(--text-primary)}
    .ind-tab.sin-suma{opacity:.55}
    .ind-tab-dot{width:8px;height:8px;border-radius:50%;flex-shrink:0}
    .ind-tab-sep{font-size:.72rem;color:var(--text-muted);opacity:.75;margin:0 -1px}
    .ind-tab-val{font-size:.68rem;color:var(--text-secondary);font-weight:600}

    @keyframes fadeIn{from{opacity:0;transform:translateY(10px)}to{opacity:1;transform:translateY(0)}}
    @keyframes spin{from{transform:rotate(0deg)}to{transform:rotate(360deg)}}
    .table-row-hover:hover{background-color:var(--bg-hover)!important}
    .filter-select{width:100%;background:var(--input-bg);border:1px solid var(--input-border);color:var(--text-primary);padding:0.6rem;border-radius:var(--radius-sm);outline:none;cursor:pointer;transition:border-color .13s ease,box-shadow .13s ease}
    .filter-select:focus{border-color:var(--input-focus-border);box-shadow:0 0 0 3.5px var(--primary-light)}
    /* Scrollbar styling lives in the shared module (src/styles/scrollbar.css):
       .notas-table-container also carries .scrollbar-compact. */
    .notas-table-container table thead th{background:var(--bg-secondary)!important;position:sticky;top:0;z-index:100}

    /*
      Tabla de notas (escritorio): encabezado compacto, filas alternadas y
      hover suave. Todo con los tokens del design system, para que la tabla
      se vea igual en modo claro y oscuro.
    */
    .notas-table thead th{
      font-size:.66rem;letter-spacing:.3px;text-transform:uppercase;
      border-bottom:1px solid var(--border);
    }
    .notas-table tbody tr{transition:background-color .13s ease}
    .notas-table tbody tr:nth-child(odd){background:var(--table-row-odd)}
    .notas-table tbody tr:nth-child(even){background:var(--table-row-even)}
    .notas-table tbody tr:hover{background:var(--bg-hover)}
    /* Las celdas `sticky` (nº y nombre) se desplazan sobre el resto de la
       tabla: necesitan fondo OPACO o se ve el contenido que pasa por debajo. */
    .notas-table td.sticky-cell{background:var(--bg-secondary)}
    /* Al pasar el mouse por una FILA o al editar una celda de esa fila, la celda
       del estudiante se "rellena" con el color de resaltado configurado en
       Ajustes. No se aplica por defecto para no saturar la tabla. */
    .notas-table tr.notas-row:hover td.sticky-cell,
    .notas-table tr.notas-row:focus-within td.sticky-cell {
      background: var(--highlight-bg) !important;
    }
    /* Celdas editables: input del design system (fondo, borde y foco). */
    .notas-table input[type="text"]{
      background:var(--input-bg);
      transition:border-color .13s ease,box-shadow .13s ease;
    }
    .notas-table input[type="text"]:focus{
      outline:none;
      border-color:var(--input-focus-border);
      box-shadow:0 0 0 3.5px var(--primary-light);
    }

    /* Tabla del reporte: mismo lenguaje que la tabla de notas. */
    .rep-tabla thead th{font-size:11px;text-transform:uppercase;letter-spacing:.3px}
    .rep-tabla tbody tr:nth-child(odd){background:var(--table-row-odd)}
    .rep-tabla tbody tr:nth-child(even){background:var(--table-row-even)}
    .rep-tabla tbody tr{transition:background-color .13s ease}

    /* ── Distribuir on Android: one card per student ────────────────────
       Full-height sheet (no backdrop eating vertical space) with the header,
       the switches and the footer pinned; only the list scrolls. Every card
       carries the corte's current value next to the name and, on the same row
       as the control, the grade that applying it would produce. */
    .distmov-wrap {
      position: fixed; inset: 0; z-index: 200000;
      display: flex; flex-direction: column;
      background: var(--bg-elevated);
      padding: max(0.4rem, env(safe-area-inset-top, 0px))
        max(0.6rem, env(safe-area-inset-right, 0px))
        max(0.5rem, env(safe-area-inset-bottom, 0px))
        max(0.6rem, env(safe-area-inset-left, 0px));
    }
    .distmov-head { display: flex; align-items: flex-start; gap: 0.5rem; padding: 0.35rem 0 0.45rem; }
    .distmov-hicon {
      width: 26px; height: 26px; margin-top: 1px; flex-shrink: 0; border-radius: var(--radius-sm);
      background: color-mix(in srgb, var(--primary-color) 12%, transparent);
      border: 1px solid color-mix(in srgb, var(--primary-color) 20%, transparent);
      color: var(--primary-color); display: flex; align-items: center; justify-content: center;
    }
    .distmov-tit { min-width: 0; flex: 1 1 auto; }
    .distmov-tit h3{margin:0;font-size:0.9rem;font-weight:700;color:var(--text-primary);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
    .distmov-ctx{margin:0.12rem 0 0;font-size:0.6rem;color:var(--text-muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}

    .distmov-opts { display: flex; gap: 0.28rem; margin-top: 0.4rem; }
    .distmov-opt {
      flex: 1 1 0; min-width: 0; display: flex; align-items: center; gap: 0.28rem;
      padding: 0.22rem 0.4rem; background: var(--bg-hover);
      border: 1px solid var(--border-light); border-radius: var(--radius-sm); cursor: pointer;
    }
    /* The global switch is 44px wide: three cells cannot hold it at 360dp, so it
       is scaled down and the space the transform leaves behind is reclaimed. */
    .distmov-opt .switch { transform: scale(0.66); transform-origin: left center; margin-right: -0.95rem; }
    .distmov-opt-txt { min-width: 0; font-size: 0.58rem; font-weight: 600; color: var(--text-secondary); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .distmov-states { margin-top: 0.3rem; font-size: 0.55rem; line-height: 1.3; color: var(--text-muted); }

    .distmov-list {
      flex: 1 1 auto; min-height: 0; overflow-y: auto; overscroll-behavior: contain;
      display: flex; flex-direction: column; gap: 0.28rem; margin-top: 0.45rem; padding-right: 0.15rem;
    }
    .distmov-card {
      display: flex; flex-direction: column; gap: 0.22rem;
      padding: 0.32rem 0.5rem; border: 1px solid var(--border-light); border-radius: var(--radius-sm);
    }
    .distmov-r1 { display: flex; align-items: center; gap: 0.4rem; min-width: 0; }
    .distmov-idx { flex: 0 0 auto; min-width: 1.3rem; text-align: right; font-size: 0.56rem; color: var(--text-muted); font-variant-numeric: tabular-nums; }
    .distmov-nom { flex: 1 1 auto; min-width: 0; font-size: 0.74rem; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
    .distmov-cur { flex: 0 0 auto; display: flex; align-items: baseline; gap: 0.25rem; }
    .distmov-cur-lbl { font-size: 0.55rem; color: var(--text-muted); text-transform: uppercase; letter-spacing: 0.3px; }
    .distmov-val { font-size: 0.82rem; font-weight: 700; font-variant-numeric: tabular-nums; }
    /* Comparison: the previous columns as a short subtitle inside the card. */
    .distmov-comp { display: flex; flex-wrap: wrap; gap: 0.1rem 0.45rem; margin-left: 1.7rem; }
    .distmov-comp-item { display: inline-flex; align-items: baseline; gap: 0.2rem; font-size: 0.6rem; }
    .distmov-comp-lbl { color: var(--text-muted); }
    .distmov-comp-val { font-weight: 600; font-variant-numeric: tabular-nums; }

    .distmov-r3 { display: flex; align-items: center; gap: 0.35rem; margin-left: 1.7rem; }
    .distmov-input {
      flex: 1 1 0; min-width: 0; height: 34px; padding: 0 0.5rem; text-align: center;
      border-radius: var(--radius-sm); border: 1px solid color-mix(in srgb, var(--primary-color) 30%, transparent);
      background: var(--input-bg); color: var(--text-primary); font-size: 0.8rem; outline: none;
      font-variant-numeric: tabular-nums;
      transition: border-color .13s ease, box-shadow .13s ease;
    }
    .distmov-input:focus { border-color: var(--input-focus-border); box-shadow: 0 0 0 3px var(--primary-light); }
    .distmov-input.input-error { border-color: var(--danger); box-shadow: 0 0 0 3px color-mix(in srgb, var(--danger) 16%, transparent); }
    .distmov-err { flex: 0 0 auto; display: inline-flex; align-items: center; color: var(--danger); }
    .distmov-grades { flex: 1 1 0; min-width: 0; display: flex; gap: 0.25rem; }
    .distmov-g {
      flex: 1 1 0; min-width: 0; height: 34px; border-radius: var(--radius-sm); cursor: pointer;
      border: 1px solid color-mix(in srgb, var(--gc) 45%, transparent); background: transparent; color: var(--gc);
      font-weight: 700; font-size: 0.68rem;
      transition: background-color .13s ease, border-color .13s ease;
    }
    .distmov-g.sel { border-color: var(--gc); background: color-mix(in srgb, var(--gc) 22%, transparent); }
    .distmov-arrow { flex: 0 0 auto; font-size: 0.8rem; color: var(--text-muted); }
    .distmov-res {
      flex: 0 0 auto; min-width: 3.4rem; height: 34px; padding: 0 0.4rem;
      display: flex; align-items: center; justify-content: center; gap: 0.22rem;
      border-radius: var(--radius-sm); font-size: 0.82rem; font-weight: 700; font-variant-numeric: tabular-nums;
      background: color-mix(in srgb, var(--primary-color) 10%, transparent);
      border: 1px solid color-mix(in srgb, var(--primary-color) 25%, transparent);
    }
    .distmov-res-g { font-size: 0.62rem; }
    .distmov-empty { padding: 1.2rem 0.5rem; text-align: center; font-size: 0.68rem; color: var(--text-muted); }

    .distmov-foot {
      display: flex; align-items: center; gap: 0.4rem;
      margin-top: 0.45rem; padding-top: 0.45rem; border-top: 1px solid var(--border-light);
      --btn-h: 36px; --btn-pad: 0.7rem; --btn-fs: 0.72rem;
    }
    .distmov-count { flex: 1 1 auto; min-width: 0; font-size: 0.62rem; color: var(--text-secondary); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

    /* ── Distribuir (rama de escritorio: tabla) ───────────────────────
       La hoja de tarjetas es `.distmov-*` (Android); esta es la tabla de
       escritorio. El espaciado vive aquí, en tokens, para que el sistema de
       diseño y los breakpoints manden y no los estilos en línea sueltos. */
    .distribuir-wrap {
      position: fixed; inset: 0; z-index: 200000;
      display: flex; align-items: center; justify-content: center;
      overflow-y: auto; overscroll-behavior: contain;
      padding: max(1rem, env(safe-area-inset-top)) 1rem max(1rem, env(safe-area-inset-bottom));
    }
    .distribuir-backdrop {
      position: absolute; inset: 0;
      background: var(--modal-overlay);
      backdrop-filter: blur(4px); -webkit-backdrop-filter: blur(4px);
    }
    .distribuir-modal {
      position: relative;
      display: flex; flex-direction: column;
      width: min(1240px, 100%);
      max-height: calc(100dvh - 2rem);
      padding: 1.15rem 1.25rem 1.1rem;
      background: var(--bg-elevated);
      border: 1px solid color-mix(in srgb, var(--primary-color) 25%, transparent);
      border-radius: var(--radius-lg);
      box-shadow: 0 25px 60px -12px var(--modal-overlay);
    }
    .dist-head { display: flex; align-items: flex-start; gap: 0.85rem; }
    .dist-head-ico {
      flex: 0 0 auto; width: 44px; height: 44px; border-radius: var(--radius);
      display: flex; align-items: center; justify-content: center;
      color: var(--primary-color);
      background: color-mix(in srgb, var(--primary-color) 12%, transparent);
      border: 1px solid color-mix(in srgb, var(--primary-color) 20%, transparent);
    }
    .dist-head-txt { flex: 1 1 auto; min-width: 0; }
    .dist-head-txt h3 { margin: 0; color: var(--text-primary); font-size: 1.12rem; font-weight: 700; line-height: 1.25; }
    .dist-sub { margin: 0.3rem 0 0; color: var(--text-secondary); font-size: 0.82rem; line-height: 1.4; }
    .dist-hint { margin: 0.3rem 0 0; color: var(--text-muted); font-size: 0.75rem; line-height: 1.4; }
    .dist-hint strong { color: var(--primary-color); font-weight: 700; }
    .dist-chips { display: flex; align-items: center; gap: 0.45rem; flex-wrap: wrap; margin-top: 0.6rem; }
    /* Cada chip es un `SelectChip` (abre su lista sin cerrar el modal). El
       componente envuelve el botón en un div de ancho 100%, que la barra de
       filtros necesita; aquí el chip se encoge al contenido. */
    .dist-chips > :global(div) { width: auto !important; flex: 0 0 auto; max-width: 100%; }
    .dist-chips :global(.filter-select.dist-chip-select) {
      display: inline-flex; align-items: center; gap: 0.35rem;
      max-width: 260px; padding: 0.26rem 0.5rem 0.26rem 0.6rem;
      border-radius: 999px;
      font-size: 0.75rem; font-weight: 500; line-height: 1.2;
      color: var(--text-primary);
      background: color-mix(in srgb, var(--acento) 12%, transparent);
      border: 1px solid color-mix(in srgb, var(--acento) 28%, transparent);
      transition: background-color 0.13s ease, border-color 0.13s ease;
    }
    .dist-chips :global(.filter-select.dist-chip-select:hover) {
      background: color-mix(in srgb, var(--acento) 20%, transparent);
      border-color: color-mix(in srgb, var(--acento) 45%, transparent);
    }
    .dist-chips :global(.dist-chip-select .sc-caret) { width: 9px; height: 9px; color: var(--acento); opacity: 0.8; }

    .dist-opts { display: flex; align-items: stretch; gap: 0.85rem; flex-wrap: wrap; margin: 1.05rem 0 1.15rem; }
    .dist-opt {
      flex: 1 1 260px; min-width: 0;
      display: flex; align-items: center; gap: 0.7rem;
      padding: 0.6rem 0.95rem 0.6rem 0.7rem;
      background: var(--bg-hover);
      border: 1px solid var(--border-light);
      border-radius: var(--radius);
      cursor: pointer;
      transition: border-color 0.15s ease, background-color 0.15s ease;
    }
    .dist-opt:hover { border-color: var(--border-hover); }
    .dist-opt .switch { flex: 0 0 auto; margin: 0; }
    .dist-opt-txt { min-width: 0; line-height: 1.3; }
    .dist-opt-lbl { display: block; font-size: 0.84rem; font-weight: 600; color: var(--text-primary); }
    .dist-opt-state { display: block; font-size: 0.75rem; color: var(--state, var(--text-muted)); }

    .dist-scroll {
      flex: 1 1 auto; min-height: 0; overflow: auto; overscroll-behavior: contain;
      border: 1px solid var(--border-light); border-radius: var(--radius);
    }
    .tabla-distribuir {
      width: 100%; border-collapse: separate; border-spacing: 0;
      font-size: 0.84rem; font-variant-numeric: tabular-nums;
    }
    .tabla-distribuir th {
      position: sticky; top: 0; z-index: 1;
      padding: 0.65rem 0.7rem; text-align: center; white-space: nowrap;
      background: var(--bg-elevated);
      color: var(--text-secondary); font-weight: 600; font-size: 0.78rem;
      border-bottom: 1px solid var(--border-light);
    }
    .tabla-distribuir .th-idx { width: 40px; text-align: left; padding-left: 0.9rem; }
    .tabla-distribuir .th-est { min-width: 200px; text-align: left; padding-left: 0.9rem; }
    .tabla-distribuir .th-corte { min-width: 66px; }
    .tabla-distribuir .th-nom { display: block; font-size: 0.76rem; font-weight: 700; color: var(--primary-color); }
    .tabla-distribuir .th-sub {
      display: block; margin-top: 0.1rem; font-size: 0.58rem; font-weight: 600;
      text-transform: uppercase; letter-spacing: 0.4px; color: var(--text-muted);
    }
    .tabla-distribuir .th-actual {
      min-width: 88px;
      background: color-mix(in srgb, var(--danger) 16%, var(--bg-elevated));
      border-left: 1px solid color-mix(in srgb, var(--danger) 22%, transparent);
      border-right: 1px solid color-mix(in srgb, var(--danger) 22%, transparent);
      border-bottom: 2px solid color-mix(in srgb, var(--danger) 50%, transparent);
    }
    .tabla-distribuir .th-actual .th-nom,
    .tabla-distribuir .th-actual .th-sub { color: var(--danger); }
    .tabla-distribuir .th-res {
      min-width: 96px; color: var(--primary-color);
      border-bottom: 1px solid color-mix(in srgb, var(--primary-color) 15%, transparent);
    }
    .tabla-distribuir .th-goal { min-width: 200px; }
    .tabla-distribuir td {
      padding: 0.5rem 0.7rem; text-align: center; white-space: nowrap;
      border-bottom: 1px solid var(--table-row-even); color: var(--text-primary);
    }
    .tabla-distribuir tbody tr:last-child td { border-bottom: none; }
    /* La fila resaltada sigue al input con foco, no al puntero: al navegar con
       las flechas el mouse se queda donde se hizo clic y, sin esto, el resaltado
       se quedaba atrás. Con un input enfocado se anula el hover de las demás
       filas para que solo una quede marcada. */
    .tabla-distribuir tbody tr:hover td,
    .tabla-distribuir tbody tr:focus-within td { background: var(--bg-hover); }
    .tabla-distribuir:focus-within tbody tr:hover:not(:focus-within) td { background: transparent; }
    .tabla-distribuir .col-idx { width: 40px; text-align: left; padding-left: 0.9rem; color: var(--text-muted); font-size: 0.75rem; }
    .tabla-distribuir .td-est {
      min-width: 200px; max-width: 340px; text-align: left; padding-left: 0.9rem;
      font-weight: 500; overflow: hidden; text-overflow: ellipsis;
    }
    .tabla-distribuir .td-corte { min-width: 66px; font-size: 0.8rem; }
    .tabla-distribuir .td-actual {
      min-width: 88px;
      background: color-mix(in srgb, var(--danger) 7%, transparent);
      border-left: 1px solid color-mix(in srgb, var(--danger) 20%, transparent);
      border-right: 1px solid color-mix(in srgb, var(--danger) 20%, transparent);
    }
    .tabla-distribuir tbody tr:hover .td-actual,
    .tabla-distribuir tbody tr:focus-within .td-actual { background: color-mix(in srgb, var(--danger) 12%, var(--bg-hover)); }
    .tabla-distribuir:focus-within tbody tr:hover:not(:focus-within) .td-actual { background: color-mix(in srgb, var(--danger) 7%, transparent); }
    .tabla-distribuir .td-res { min-width: 96px; }
    .tabla-distribuir .td-goal { min-width: 200px; padding: 0.35rem 0.7rem; }
    .dist-strong { font-weight: 700; }
    .dist-big { font-size: 1rem; }
    .dist-none { color: var(--text-muted); }
    .dist-grades { display: flex; gap: 0.3rem; justify-content: center; flex-wrap: nowrap; }
    .btn-grade {
      width: 40px; height: 34px; padding: 0; border-radius: var(--radius-sm); cursor: pointer;
      border: 2px solid var(--gc); background: transparent; color: var(--gc);
      font-weight: 700; font-size: 0.78rem; text-align: center;
      transition: background-color 0.13s ease, box-shadow 0.13s ease;
    }
    .btn-grade:hover { background: color-mix(in srgb, var(--gc) 14%, transparent); }
    .btn-grade.sel { background: color-mix(in srgb, var(--gc) 26%, transparent); box-shadow: inset 0 0 0 1px var(--gc); }
    .tabla-distribuir .input-total {
      width: 92px; height: 34px; padding: 0 0.5rem; text-align: center; outline: none;
      border-radius: var(--radius-sm);
      border: 1px solid color-mix(in srgb, var(--primary-color) 30%, transparent);
      background: var(--input-bg); color: var(--text-primary);
      font-size: 0.85rem; font-variant-numeric: tabular-nums;
      transition: border-color 0.13s ease, box-shadow 0.13s ease;
      /* The target is typed by hand: no native spinner arrows (Firefox). */
      -moz-appearance: textfield; appearance: textfield;
    }
    /* Same for WebKit/Blink (Chrome, Edge, Safari). */
    .tabla-distribuir .input-total::-webkit-outer-spin-button,
    .tabla-distribuir .input-total::-webkit-inner-spin-button { -webkit-appearance: none; margin: 0; }
    .tabla-distribuir .input-total:focus { border-color: var(--input-focus-border); box-shadow: 0 0 0 3px var(--primary-light); }
    .tabla-distribuir .input-total.input-error { border-color: var(--danger); box-shadow: 0 0 0 3px color-mix(in srgb, var(--danger) 16%, transparent); }
    .objetivo-wrap { display: flex; align-items: center; gap: 0.35rem; }
    .objetivo-error { display: inline-flex; align-items: center; flex: 0 0 auto; color: var(--danger); }
    .distribuir-actions {
      display: flex; gap: 0.85rem; justify-content: flex-end; flex-wrap: wrap;
      margin-top: 1rem; padding-top: 1rem; border-top: 1px solid var(--border-light);
    }

    /* ── Modales grandes en pantallas pequeñas ─────────────────────────
       Distribuir, instrumentos y eliminar se portalizan a <body>: en un
       teléfono el padding se reduce, la tarjeta nunca supera el viewport
       (dvh + safe areas) y las filas de acciones se envuelven en vez de
       comprimir el contenido. */
    @media (max-width: 700px) {
      .distribuir-wrap,
      .inst-wrap,
      .del-wrap {
        padding: max(0.5rem, env(safe-area-inset-top)) 0.5rem
          max(0.5rem, env(safe-area-inset-bottom)) !important;
        align-items: flex-start !important;
      }
      .distribuir-modal,
      .inst-modal,
      .del-modal {
        max-height: calc(100dvh - env(safe-area-inset-top) - env(safe-area-inset-bottom) - 1rem) !important;
        margin-block: auto;
      }
      .distribuir-modal { padding: 0.6rem !important; }
      .inst-head { padding: 0.85rem 0.85rem 0.75rem !important; }
      .inst-actions { padding: 0.8rem 0.85rem 0 !important; flex-wrap: wrap !important; }
      .inst-actions > button { flex: 1 1 140px !important; }
      .inst-body { padding: 0 0.85rem 1rem !important; }
      .del-modal { padding: 1.1rem !important; }
    }

    @media (max-width: 460px) {
      .distribuir-modal { padding: 0.5rem !important; }
      .distribuir-actions > button { flex: 1 1 120px; }
      .tabla-distribuir .col-idx { display: none; }
      .inst-select { max-width: 100% !important; flex: 1 1 100%; }
    }

  /* ── Corte finalizado: aviso y desbloqueo ──────────────────────────────
     Ámbar = bloqueado (solo lectura); azul = desbloqueo temporal de esta
     sesión. Es la única superficie que explica por qué la tabla no acepta
     cambios, y donde viven «Habilitar edición» y «Reabrir corte». */
  .corte-lock {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    flex-wrap: wrap;
    margin: 0.4rem 0 0.5rem;
    padding: 0.6rem 0.75rem;
    border: 1px solid color-mix(in srgb, var(--warning) 38%, transparent);
    border-radius: var(--radius);
    background: color-mix(in srgb, var(--warning) 10%, var(--card-bg));
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow-sm);
  }

  .corte-lock.temporal {
    border-color: color-mix(in srgb, var(--info) 38%, transparent);
    background: color-mix(in srgb, var(--info) 10%, var(--card-bg));
  }

  .corte-lock-ico { display: flex; align-items: center; color: var(--warning); flex-shrink: 0; }
  .corte-lock.temporal .corte-lock-ico { color: var(--info); }
  .corte-lock-ico :global(svg) { width: 18px; height: 18px; }

  .corte-lock-txt { display: flex; flex-direction: column; gap: 2px; flex: 1 1 240px; min-width: 0; }
  .corte-lock-txt strong { font-size: 0.82rem; font-weight: 700; color: var(--text-primary); }
  .corte-lock-txt span { font-size: 0.72rem; color: var(--text-secondary); }

  .corte-lock-acc { display: flex; gap: 0.45rem; flex-wrap: wrap; margin-left: auto; }
  .corte-lock-acc .btn-mac { font-size: 0.78rem; padding: 0.4rem 0.8rem; }

  @media (max-width: 768px) {
    .corte-lock { padding: 0.55rem 0.6rem; }
    .corte-lock-acc { width: 100%; margin-left: 0; }
    .corte-lock-acc .btn-mac { flex: 1 1 140px; }
  }
  </style>
