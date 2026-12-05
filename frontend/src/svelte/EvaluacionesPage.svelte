<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { bridge } from "../lib/bridge";
  import { syncService } from "../lib/syncService";
  import { onDataChange } from "../lib/autoSync";
  import { corteDefaultDeAno, type CorteDefaultPorAno } from "../lib/catalogo";
import FilterContainer from "./FilterContainer.svelte";
import FilterGroup from "./FilterGroup.svelte";
import SelectChip from "./SelectChip.svelte";
import FiltroRail from "./FiltroRail.svelte";
import FilterSelect from "./FilterSelect.svelte";
  import { t } from "../lib/i18n.svelte";

  interface Criterio { id: number; orden: number; descripcion: string; puntajeMaximo: number; }
  interface Indicador { id: number; orden: number; descripcion: string; activo: boolean; instrumento?: string; unidadNumero?: number | null; criterios: Criterio[]; }
  interface CategoryItem { id: number; nombre: string; activo?: boolean; cualitativo?: boolean; }
  interface CurriculumCriterio { orden: number; descripcion: string; puntajeMaximo?: number; }
  interface CurriculumIndicator { orden: number; descripcion: string; instrumento?: string | null; criterios?: CurriculumCriterio[]; }
  interface CurriculumUnit { unidad: number; descripcion: string; corte: number; indicadores: CurriculumIndicator[]; }
  type CurriculumGrade = Record<string, CurriculumUnit>;
  const curriculumLoaders = import.meta.glob("../lib/curriculum/*/*.json", { import: "default" });

  let grados: CategoryItem[] = $state([]);
  let asignaturas: CategoryItem[] = $state([]);
  let cortes: CategoryItem[] = $state([]);
  /** Default period name per school year (keyed by year name). */
  let cortesCfg: CorteDefaultPorAno = $state({});
  let anos: CategoryItem[] = $state([]);
  let selectedAno = $state(0);
  let selectedGrado = $state(0);
  let selectedAsignatura = $state(0);
  let selectedCorte = $state(0);

  let indicadores: Indicador[] = $state([]);
  let curriculumDataForSelection: CurriculumGrade | null = $state(null);
  let subjectsGradeId = $state(0);
  let subjectLoadVersion = 0;
  let loading = $state(false);
  let isQualitative = $state(false);
  let isMobile = $state(false);
  let isAndroid = $state(/Android/i.test(navigator.userAgent));
  let expandedIndicador = $state<number | null>(null);
  let accordionOpen = $state<Set<number>>(new Set());
  let unitsOpen = $state<Set<number>>(new Set());
  let configLoadVersion = 0;

  /** Agrupa indicadores por su unidad curricular. */
  let groupedIndicadores = $derived.by(() => {
    const groups: Record<number, Indicador[]> = {};
    indicadores.forEach(ind => {
      const u = ind.unidadNumero || 0;
      if (!groups[u]) groups[u] = [];
      groups[u].push(ind);
    });
    return groups;
  });

  let filteredActiveIndicadores = $derived(indicadores.filter(i => i.activo));
  let activeCount = $derived(filteredActiveIndicadores.length);
  let puntosActivos = $derived(
    filteredActiveIndicadores.reduce((sum, ind) => {
      if (isQualitative) return sum;
      return sum + ind.criterios.reduce((s, c) => s + Number(c.puntajeMaximo), 0);
    }, 0)
  );

  /** Máximo de indicadores que pueden sumar: 5 x 20 pts = 100 pts de evaluación. */
  const MAX_ACTIVOS = 5;
  const MAX_PTS_POR_INDICADOR = 20;

  /** Suma de puntos de un indicador (sus criterios). */
  function puntosDe(ind: Indicador): number {
    return ind.criterios.reduce((s, c) => s + Number(c.puntajeMaximo || 0), 0);
  }

  /**
   * Etiqueta de solo lectura: el activo/inactivo se decide desde NotasPage.
   * Aquí solo se informa si el indicador suma y cuántos puntos vale.
   *
   * Los colores salen de los tokens del sistema (--success / --danger /
   * --text-muted): nada de hexes escritos a mano.
   */
  function etiquetaEstado(ind: Indicador): { texto: string; color: string; fondo: string; title: string } {
    const pts = puntosDe(ind);
    if (ind.activo) {
      const excede = !isQualitative && pts > MAX_PTS_POR_INDICADOR;
      return {
        texto: t('ev.estado.sumando', { x: isQualitative ? t('ev.cualitativo') : `${pts} pts` }),
        color: excede ? 'var(--danger)' : 'var(--success)',
        fondo: excede
          ? 'color-mix(in srgb, var(--danger) 14%, transparent)'
          : 'color-mix(in srgb, var(--success) 14%, transparent)',
        title: excede
          ? t('ev.title.excede', { pts, max: MAX_PTS_POR_INDICADOR })
          : t('ev.title.activo')
      };
    }
    return {
      texto: t('ev.estado.inactivo', { x: isQualitative ? t('ev.noSuma') : `${pts} pts` }),
      color: 'var(--text-muted)',
      fondo: 'var(--bg-tertiary)',
      title: t('ev.title.inactivo')
    };
  }

  /* ------------------------------------------------------------------ *
   * Iconos SVG (nada de emojis). Trazo `currentColor`, caja 24×24.
   * ------------------------------------------------------------------ */
  const SVG = (paths: string, size = 18) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO: Record<string, string> = {
    engrane: SVG('<circle cx="12" cy="12" r="3.1"/><path d="M19.2 14.6a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-1.7-.3 1.5 1.5 0 0 0-.9 1.4v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-1-1.4 1.5 1.5 0 0 0-1.7.3l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0 .3-1.7 1.5 1.5 0 0 0-1.4-.9h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.4-1 1.5 1.5 0 0 0-.3-1.7l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 1.7.3h.1a1.5 1.5 0 0 0 .9-1.4v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 .9 1.4 1.5 1.5 0 0 0 1.7-.3l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0-.3 1.7v.1a1.5 1.5 0 0 0 1.4.9h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4.9z"/>', 26),
    reloj: SVG('<circle cx="12" cy="12" r="8.4"/><path d="M12 7.4V12l3 1.8"/>'),
    guardar: SVG('<path d="M19.5 20.5h-15a1 1 0 0 1-1-1v-15a1 1 0 0 1 1-1h11l5 5v11a1 1 0 0 1-1 1z"/><path d="M7.5 3.5v5h7v-5"/><path d="M7.5 20.5v-6h9v6"/>'),
    check: SVG('<path d="m5 12.6 4.4 4.4L19 7.4"/>', 14),
    alerta: SVG('<path d="M12 4.6 21 19.4H3z"/><path d="M12 10v4"/><path d="M12 16.8h.01"/>', 13),
    chevron: SVG('<path d="m9 6 6 6-6 6"/>', 14),
  };

  onMount(() => {
    // La preferencia `evaluaciones-view-mode` quedó sin uso: ahora la vista de
    // panel es la única. Se limpia la clave vieja para no dejar basura persistida.
    localStorage.removeItem("evaluaciones-view-mode");
    const checkMobile = () => { isMobile = window.innerWidth <= 768; };
    checkMobile();
    window.addEventListener("resize", checkMobile);
    fetchCatalogs();
    // Enabled periods per year travel in `app_settings`: refresh on change/sync.
    const unsubCortes = bridge.on("cortes-ano-updated", () => { void recargarCortesDelAno(); });
    const onSync = () => { void recargarCortesDelAno(); };
    window.addEventListener("schooltracker-sync", onSync);
    const unsub = bridge.on("subjects-updated", async () => {
      if (selectedGrado) {
        try {
          const data = await bridge.invoke<CategoryItem[]>("get_subjects_by_grade", { gradoId: selectedGrado });
          const sorted = data.sort((a, b) => a.nombre.localeCompare(b.nombre));
          asignaturas = sorted;
          if (sorted.length > 0 && !sorted.some(a => a.id === selectedAsignatura)) {
            selectedAsignatura = sorted[0].id;
          }
        } catch (e) { console.error("Error refreshing subjects:", e); }
      }
    });
    return () => {
      window.removeEventListener("resize", checkMobile);
      window.removeEventListener("schooltracker-sync", onSync);
      unsubCortes.then(f => f());
      unsub.then(f => f());
    };
  });

  $effect(() => {
    // untrack es OBLIGATORIO aquí: fetchConfig es async y antes de su primer
    // await lee `hayCambios` / `comboCargado`, que dependen de `indicadores`.
    // Sin untrack, escribir un caracter en un descriptor cambiaría esos valores
    // -> el efecto se re-ejecutaría -> recargaría desde la BD y pisaría el texto.
    if (selectedGrado && selectedAsignatura && selectedCorte && selectedAno && subjectsGradeId === selectedGrado) {
      untrack(() => { void fetchConfig(); });
    }
    else if (
      !selectedGrado
      || !selectedAno
      || !selectedCorte
      || (subjectsGradeId === selectedGrado && !selectedAsignatura)
    ) {
      indicadores = [];
      configBaseline = '';
      comboCargado = '';
    }
  });

  $effect(() => {
    if (selectedGrado) {
      const gradeId = selectedGrado;
      const requestVersion = ++subjectLoadVersion;
      subjectsGradeId = 0;
      const grado = grados.find(g => g.id === gradeId);
      isQualitative = grado?.cualitativo || false;
      bridge.invoke<CategoryItem[]>("get_subjects_by_grade", { gradoId: gradeId })
        .then(data => {
          if (requestVersion !== subjectLoadVersion || gradeId !== selectedGrado) return;
          const sorted = data.sort((a, b) => a.nombre.localeCompare(b.nombre));
          asignaturas = sorted;
          subjectsGradeId = gradeId;
          selectedAsignatura = sorted.length > 0 ? sorted[0].id : 0;
        })
        .catch(async (err) => {
          if (requestVersion !== subjectLoadVersion || gradeId !== selectedGrado) return;
          console.error("Error fetching subjects:", err);
          await bridge.emit("show-toast", { message: t('ev.errorAsignaturas', { error: String(err) }), type: "error" });
          asignaturas = [];
          selectedAsignatura = 0;
          subjectsGradeId = 0;
          isQualitative = false;
        });
    } else {
      subjectLoadVersion++;
      subjectsGradeId = 0;
      asignaturas = [];
      selectedAsignatura = 0;
      isQualitative = false;
    }
  });

  /** Each school year has its own default corte; fall back to the active one. */
  function applyTermForYear(yearId: number) {
    // A year without a configured default starts on the FIRST period.
    const fallback = cortes.length > 0 ? cortes[0].id : 0;
    const anioNombre = anos.find(a => a.id === yearId)?.nombre || '';
    selectedCorte = corteDefaultDeAno(cortes, cortesCfg, anioNombre, fallback);
  }

  /** Every corte selector goes through here; the choice becomes the year default. */
  function selectCorte(corteId: number) {
    selectedCorte = corteId;
    programarGuardarCorteDefault(selectedAno, corteId);
  }

  // Debounced write: rapid A→B→C clicks used to fire one write per click and
  // the `cortes-ano-updated` reads raced, bouncing the selector. Only the last
  // choice is persisted.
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
    cortesCfg = { ...cortesCfg, [anio.nombre]: corte.nombre };
    try {
      await bridge.invoke("set_corte_default_ano", { nombre: anio.nombre, corte: corte.nombre });
      // No onDataChange: a corte change is a view preference, not a data edit.
      // Forcing a sync + instant backup on every change was erratic; the row
      // still reaches the cloud with the next natural sync.
      await bridge.emit("cortes-ano-updated");
    } catch (e) {
      console.error("[Evaluaciones] No se pudo guardar el corte predeterminado:", e);
      await bridge.emit("show-toast", { message: t('cfg.anio.cortes.error', { e: String(e) }), type: "error" });
    }
  }

  async function fetchCatalogs() {
    try {
      const [gData, cData, aData, cortesCfgData] = await Promise.all([
        bridge.invoke<CategoryItem[]>("get_grados"),
        bridge.invoke<CategoryItem[]>("get_cortes"),
        bridge.invoke<CategoryItem[]>("get_anos"),
        bridge.invoke<{ nombre: string; corte: string }[]>("get_corte_default_ano"),
      ]);
      grados = gData;
      cortes = cData;
      cortesCfg = Object.fromEntries(cortesCfgData.filter(r => r.corte).map(r => [r.nombre, r.corte]));
      anos = aData;
      const activeAno = aData.find(a => a.activo);
      if (activeAno) selectedAno = activeAno.id;
      else if (aData.length > 0) selectedAno = aData[0].id;
      applyTermForYear(selectedAno);
      if (gData.length > 0) { selectedGrado = gData[0].id; isQualitative = gData[0].cualitativo || false; }
    } catch (error) {
      console.error("Error fetching catalogs:", error);
      await bridge.emit("show-toast", { message: t('rep.error.catalogos', { msg: String(error) }), type: "error" });
    }
  }

  /**
   * Re-reads the per-year default corte. It must NOT re-apply the default to
   * `selectedCorte`: the local selector is the source of truth while working,
   * and resetting it here made the selector bounce when several
   * `cortes-ano-updated` events arrived close together.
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
      console.error("[Evaluaciones] No se pudo recargar el corte predeterminado:", e);
    }
  }

  async function fetchConfig() {
    const requestVersion = ++configLoadVersion;
    const request = {
      ano: selectedAno,
      grado: selectedGrado,
      asignatura: selectedAsignatura,
      corte: selectedCorte,
    };
    const combo = `${request.ano}-${request.grado}-${request.asignatura}-${request.corte}`;
    // Cambiar de grado/asignatura/corte/año con ediciones sin guardar las perdería:
    // se pregunta antes de cargar otra combinación.
    if (hayCambios && comboCargado !== '' && combo !== comboCargado) {
      const ok = await bridge.dialog.ask(
        t('ev.ask.mensaje'),
        { title: t('ev.ask.titulo'), kind: 'warning', okLabel: t('ev.ask.ok'), cancelLabel: t('ev.ask.cancel') }
      );
      if (requestVersion !== configLoadVersion) return;
      if (ok) await handleSaveConfig();
    }
    loading = true;
    try {
      let loadedIndicators = await bridge.invoke<Indicador[]>("get_evaluation_config", {
        gradoId: request.grado,
        asignaturaId: request.asignatura,
        corteEvaluativoId: request.corte,
        anoLectivoId: request.ano,
      });
      if (requestVersion !== configLoadVersion) return;
      curriculumDataForSelection = await loadCurriculumForSelection(request.grado, request.asignatura);
      if (requestVersion !== configLoadVersion) return;
      const corteNum = cortes.findIndex(c => c.id === request.corte) + 1;
      const officialEntries = curriculumEntries(corteNum);
      const curriculumIndicators = officialEntries.length;
      if (curriculumIndicators > loadedIndicators.length) {
        const added = await bridge.invoke<boolean>("ensure_evaluation_indicator_count", {
          gradoId: request.grado,
          asignaturaId: request.asignatura,
          corteEvaluativoId: request.corte,
          anoLectivoId: request.ano,
          desiredCount: curriculumIndicators,
        });
        if (requestVersion !== configLoadVersion) return;
        if (added) {
          onDataChange("indicador");
          onDataChange("criterio");
          loadedIndicators = await bridge.invoke<Indicador[]>("get_evaluation_config", {
            gradoId: request.grado,
            asignaturaId: request.asignatura,
            corteEvaluativoId: request.corte,
            anoLectivoId: request.ano,
          });
          if (requestVersion !== configLoadVersion) return;
        }
      }
      const synchronizedIndicators = loadedIndicators.map(indicator => {
        const official = officialEntries[indicator.orden - 1];
        if (!official) return indicator;
        // Official criteria are matched by `orden` (1..3), never by array index:
        // the DB may have fewer/more rows while it self-heals.
        const officialCriteria = official.criterios ?? [];
        const criterios = indicator.criterios.map(crit => {
          const officialCrit = officialCriteria.find(c => Number(c.orden) === Number(crit.orden));
          const descripcion = officialCrit?.descripcion?.trim();
          if (!descripcion) return crit;
          const puntaje = Number(officialCrit?.puntajeMaximo);
          return {
            ...crit,
            descripcion,
            puntajeMaximo: Number.isFinite(puntaje) ? puntaje : crit.puntajeMaximo,
          };
        });
        return {
          ...indicator,
          descripcion: official.descripcion.trim() ? official.descripcion : indicator.descripcion,
          unidadNumero: official.unidadNumero > 0 ? official.unidadNumero : indicator.unidadNumero,
          criterios,
        };
      });
      let criteriaSynced = false;
      for (let index = 0; index < synchronizedIndicators.length; index++) {
        if (requestVersion !== configLoadVersion) return;
        const current = loadedIndicators[index];
        const synchronized = synchronizedIndicators[index];
        if (current.descripcion !== synchronized.descripcion
          || current.unidadNumero !== synchronized.unidadNumero) {
          await bridge.invoke("update_indicador", {
            id: current.id,
            descripcion: synchronized.descripcion,
            activo: current.activo,
            unidadNumero: synchronized.unidadNumero,
          });
        }
        for (const crit of synchronized.criterios) {
          const previous = current.criterios.find(c => c.id === crit.id);
          if (!previous) continue;
          if (previous.descripcion === crit.descripcion
            && Number(previous.puntajeMaximo) === Number(crit.puntajeMaximo)) continue;
          await bridge.invoke("update_criterio", {
            id: crit.id,
            descripcion: crit.descripcion,
            puntajeMaximo: Number(crit.puntajeMaximo),
          });
          criteriaSynced = true;
        }
      }
      const indicatorsSynced = synchronizedIndicators.some((indicator, index) =>
        indicator.descripcion !== loadedIndicators[index].descripcion
        || indicator.unidadNumero !== loadedIndicators[index].unidadNumero
      );
      if (indicatorsSynced) onDataChange("indicador");
      if (criteriaSynced) onDataChange("criterio");
      indicadores = synchronizedIndicators;
      configBaseline = snapshotConfig(synchronizedIndicators);
      comboCargado = combo;
      expandedIndicador = indicadores[0]?.id ?? null;
      accordionOpen = new Set();
      unitsOpen = new Set(indicadores.map(ind => ind.unidadNumero || 0));
    } catch (error) {
      if (requestVersion === configLoadVersion) {
        await bridge.emit("show-toast", { message: t('ev.errorConfig', { error: String(error) }), type: "error" });
      }
    } finally {
      if (requestVersion === configLoadVersion) loading = false;
    }
  }

  /** Convierte "1er grado" / "11mo grado" a número de grado. */
  function numeroGrado(nombre: string): number {
    const m = (nombre || '').match(/(\d+)/);
    return m ? Number(m[1]) : 0;
  }

  function sufijoGrado(n: number): string {
    if (n === 1) return 'st';
    if (n === 2) return 'nd';
    if (n === 3) return 'rd';
    return 'th';
  }

  function claveGrado(n: number): string {
    return `${n}${sufijoGrado(n)} Grade`;
  }

  /** Número de corte (1..4) a partir del id seleccionado. */
  function numeroCorte(corteId = selectedCorte): number {
    const idx = cortes.findIndex(c => c.id === corteId);
    return idx >= 0 ? idx + 1 : 0;
  }

  async function loadCurriculumForSelection(gradeId: number, subjectId: number): Promise<CurriculumGrade | null> {
    const gradeName = grados.find(g => g.id === gradeId)?.nombre || '';
    const subjectName = asignaturas.find(subject => subject.id === subjectId)?.nombre || '';
    if (!gradeName || !subjectName) return null;

    const normalizedSubject = subjectName.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
    const subjectFolder = normalizedSubject.includes('english') || normalizedSubject.includes('ingles')
      ? 'English'
      : subjectName.trim();
    const gradeFile = `${claveGrado(numeroGrado(gradeName)).replace(' ', '-')}.json`;
    const path = `../lib/curriculum/${subjectFolder}/${gradeFile}`;
    const load = curriculumLoaders[path];
    return load ? await load() as CurriculumGrade : null;
  }

  function curriculumEntries(corteNum = numeroCorte()) {
    return Object.values(curriculumDataForSelection || {})
      .filter(unit => Number(unit.corte) === corteNum)
      .sort((a, b) => Number(a.unidad) - Number(b.unidad))
      .flatMap(unit => [...unit.indicadores]
        .sort((a, b) => Number(a.orden) - Number(b.orden))
        .map(indicator => ({
          ...indicator,
          unidadNumero: Number(unit.unidad),
        })));
  }

  function hasOfficialCurriculum(indicator: Indicador): boolean {
    const official = curriculumEntries()[indicator.orden - 1];
    return Boolean(official?.descripcion.trim() && official.unidadNumero > 0);
  }

  function nombreUnidadCurricular(unitNumber: number, inds: Indicador[]): string {
    const unit = Object.values(curriculumDataForSelection || {}).find(entry =>
      Number(entry.unidad) === unitNumber && Number(entry.corte) === numeroCorte()
    );
    return unit?.descripcion?.trim() || inds[0]?.descripcion || `Unit ${unitNumber}`;
  }

  /** Paleta de colores para las unidades (chips). Cada unidad recibe un color
   *  distinto del conjunto de acentos del design system; se repite si hay
   *  más unidades que colores. */
  const COLORES_UNIDAD = [
    'var(--primary-color)',
    'var(--success)',
    'var(--warning)',
    'var(--danger)',
    'var(--purple, #bf5af2)',
    'var(--info)',
    'var(--orange, #ff9f0a)',
    '#32d74b',
  ];
  function colorUnidad(n: number): string {
    const idx = ((n - 1) % COLORES_UNIDAD.length + COLORES_UNIDAD.length) % COLORES_UNIDAD.length;
    return COLORES_UNIDAD[idx];
  }

  function handleUpdateIndicadorDesc(id: number, desc: string) {
    indicadores = indicadores.map(i => i.id === id && !hasOfficialCurriculum(i) ? { ...i, descripcion: desc } : i);
  }

  /**
   * Instantánea de lo que está guardado en la BD (descripciones y puntos).
   * El botón Guardar se habilita solo mientras el estado actual difiere de aquí.
   */
  function snapshotConfig(lista: Indicador[]): string {
    // Se ordena por id para que un simple cambio de orden de la consulta
    // (por ejemplo tras numerar de nuevo los criterios) NO cuente como cambio.
    const porId = (a: { id: number }, b: { id: number }) => a.id - b.id;
    return JSON.stringify([...lista].sort(porId).map(i => ({
      id: i.id,
      d: i.descripcion,
      u: i.unidadNumero ?? null,
      i: i.instrumento ?? null,
      c: [...i.criterios].sort(porId).map(c => [c.id, c.descripcion, Number(c.puntajeMaximo) || 0])
    })));
  }
  let configBaseline = $state('');
  let comboCargado = $state('');
  let hayCambios = $derived(configBaseline !== '' && snapshotConfig(indicadores) !== configBaseline);
  let recienGuardado = $state(false);
  let guardando = $state(false);

  function handleUpdateCriterio(indicadorId: number, criterioId: number, field: "descripcion" | "puntajeMaximo", value: string | number) {
    indicadores = indicadores.map(ind => {
      if (ind.id !== indicadorId) return ind;
      return { ...ind, criterios: ind.criterios.map(crit => crit.id === criterioId ? { ...crit, [field]: value } : crit) };
    });
  }

  async function handleSaveConfig(silentSuccess = false): Promise<boolean> {
    if (!hayCambios || guardando) return false;
    const problemas: string[] = [];
    if (!isQualitative) {
      for (const ind of indicadores) {
        if (!ind.activo) continue;
        const total = puntosDe(ind);
        if (total > MAX_PTS_POR_INDICADOR) {
          problemas.push(t('ev.problema.pts', { ord: ind.orden, total, max: MAX_PTS_POR_INDICADOR }));
        }
      }
      if (activeCount > MAX_ACTIVOS) {
        problemas.push(t('ev.problema.tooMany', { n: activeCount, max: MAX_ACTIVOS, pts: MAX_PTS_POR_INDICADOR }));
      }
    }
    if (problemas.length > 0) {
      await bridge.emit("show-toast", { message: t('ev.noGuardo', { problemas: problemas.join('\n') }), type: "error" });
      return false;
    }
    guardando = true;
    try {
      for (const ind of indicadores) {
        await bridge.invoke("update_indicador", { id: ind.id, descripcion: ind.descripcion, activo: ind.activo, instrumento: ind.instrumento ?? null, unidadNumero: ind.unidadNumero ?? null });
        for (const crit of ind.criterios) {
          await bridge.invoke("update_criterio", { id: crit.id, descripcion: crit.descripcion, puntajeMaximo: Number(crit.puntajeMaximo) });
        }
      }
      configBaseline = snapshotConfig(indicadores);
      recienGuardado = true;
      setTimeout(() => { recienGuardado = false; }, 1600);
      // Hay que marcar LAS DOS tablas: el guardado escribe indicadores y criterios.
      // Antes solo se marcaba 'indicador' y el sync D1 se salvaba porque el push
      // es por cursor (updated_at) sobre todas las tablas, pero 'criterio'
      // quedaba sin marcar y el rastro de sync no reflejaba lo que se guardo.
      onDataChange('indicador');
      onDataChange('criterio');
      await bridge.emit("notas-updated", { timestamp: Date.now() });
      if (!silentSuccess) {
        await bridge.emit("show-toast", { message: t('ev.guardadoOk'), type: "success" });
      }
      return true;
    } catch (error) {
      await bridge.emit("show-toast", { message: t('ev.errorGuardar', { error: String(error) }), type: "error" });
      return false;
    } finally { guardando = false; }
  }

  async function handleUpdateCurriculum() {
    if (await handleSaveConfig(true)) {
      await bridge.emit("show-toast", { message: t('ev.curriculumGuardado'), type: "success" });
    }
  }
</script>

<div class="page-container">
    <div class="category-grid" style="display: block;">
      <div class="ev-sticky-header" class:ev-sticky-mobile={isMobile}>
        <FilterContainer {isMobile}>
          {#if isAndroid}
            <!-- Android: mismo riel rejilla que AsistenciaPage. Los selectores son
                 FilterSelect → SelectMac (popover propio), NUNCA <select> nativo:
                 en el WebView de Android el nativo se pinta como popup del
                 sistema y dispara un click sintético (GOTCHA "select fantasma"). -->
            <FiltroRail estilo="width:100%;margin-bottom:0.3rem">
              <div title={t('rep.filtro.ano')} style="min-width:0">
                <FilterSelect
                  value={selectedAno}
                  onChange={(v) => { selectedAno = Number(v); applyTermForYear(selectedAno); }}
                  options={anos} />
              </div>
              <div title={t('inf.filtro.grado')} style="min-width:0">
                <FilterSelect
                  value={selectedGrado}
                  onChange={(v) => { selectedGrado = Number(v); }}
                  options={grados} />
              </div>
              <div title={t('rep.filtro.asignatura')} style="min-width:0">
                <FilterSelect
                  value={selectedAsignatura}
                  onChange={(v) => { selectedAsignatura = Number(v); }}
                  options={asignaturas} />
              </div>
              <div title={t('rep.filtro.corte')} style="min-width:0">
                <FilterSelect
                  value={selectedCorte}
                  onChange={(v) => selectCorte(Number(v))}
                  options={cortes} />
              </div>
            </FiltroRail>
          {:else}
            <div class="filters-row" style="display:flex;flex-wrap:wrap;gap:0.5rem;justify-content:flex-start;align-items:flex-end;width:100%;">
              <FilterGroup label={t('rep.filtro.ano')} {isMobile} flex={isMobile ? '1 1 0' : '0 1 auto'}>
                <SelectChip
                  clase="ev-filter-select"
                  label={t('ev.sel.ano')}
                  value={selectedAno}
                  onchange={(v) => { selectedAno = Number(v); applyTermForYear(selectedAno); }}
                  options={anos.map(a => ({ value: a.id, label: a.nombre, sub: a.activo ? 'Active year' : 'School year' }))} />
              </FilterGroup>
              <FilterGroup label={t('inf.filtro.grado')} {isMobile} flex={isMobile ? '1 1 0' : '0 1 auto'}>
                <SelectChip
                  clase="ev-filter-select"
                  label={t('ev.sel.grado')}
                  value={selectedGrado}
                  onchange={(v) => { selectedGrado = Number(v); }}
                  options={grados.map(g => ({ value: g.id, label: g.nombre, sub: g.cualitativo ? 'Qualitative' : 'Points-based' }))} />
              </FilterGroup>
              <FilterGroup label={t('rep.filtro.asignatura')} {isMobile} flex={isMobile ? '1 1 0' : '0 1 auto'}>
                <SelectChip
                  clase="ev-filter-select"
                  label={t('ev.sel.asignatura')}
                  value={selectedAsignatura}
                  onchange={(v) => { selectedAsignatura = Number(v); }}
                  disabled={asignaturas.length === 0}
                  placeholder={t('rep.sinAsignaturas')}
                  options={asignaturas.map(a => ({ value: a.id, label: a.nombre }))} />
              </FilterGroup>
              <FilterGroup label={t('rep.filtro.corte')} {isMobile} flex={isMobile ? '1 1 0' : '0 1 auto'}>
                <SelectChip
                  clase="ev-filter-select"
                  label={t('ev.sel.corte')}
                  value={selectedCorte}
                  onchange={(v) => selectCorte(Number(v))}
                  options={cortes.map(c => ({ value: c.id, label: c.nombre, sub: c.activo ? 'Current period' : 'Grading period' }))} />
              </FilterGroup>
            </div>
          {/if}
          <div class="ev-filter-actions">
          {#if hayCambios}
            <span class="ev-chip-pendiente" title={t('ev.hayCambios')}>
              <span class="ev-chip-punto"></span>{t('ev.sinGuardar.chip')}
            </span>
          {/if}
          <button
            class="primary ev-save-btn"
            class:ev-save-btn-mini={isMobile}
            onclick={handleUpdateCurriculum}
            disabled={!hayCambios || loading || guardando || asignaturas.length === 0}
            title={t('ev.btn.actualizarCurriculum')}>
            {#if loading}
              <span class="ev-btn-ico" aria-hidden="true">{@html ICONO.reloj}</span>
              {#if !isMobile}<span>...</span>{/if}
            {:else if guardando}
              <span class="ev-btn-ico" aria-hidden="true">{@html ICONO.guardar}</span>Updating...
            {:else if recienGuardado}
              <span class="ev-btn-ico" aria-hidden="true">{@html ICONO.check}</span>{isMobile ? 'Updated' : 'Curriculum updated'}
            {:else}
              <span class="ev-btn-ico" aria-hidden="true">{@html ICONO.guardar}</span>Update curriculum
            {/if}
          </button>
          {#if isMobile && indicadores.length > 0}
            <div class="ev-score-pill">
              <span>{t('ev.activos')}</span>
              <strong>{activeCount}/5</strong>
            </div>
          {/if}
        </div>
      </FilterContainer>
    </div>

    {#if loading}
      <div class="ev-loading">
        <div class="ev-loading-spinner"></div>
        <span>{t('ev.vacio.cargando')}</span>
      </div>
    {:else if indicadores.length === 0}
      <div class="ev-empty">
        <div class="ev-empty-icon" aria-hidden="true">{@html ICONO.engrane}</div>
        <h4>{t('ev.vacio.titulo')}</h4>
        <p>
          {!selectedGrado || !selectedAsignatura || !selectedCorte
            ? t('ev.vacio.seleccione')
            : t('ev.vacio.noEncontrado')}
        </p>
      </div>
    {:else}
      {@const activeCount = filteredActiveIndicadores.length}
      {@const maxScore = isQualitative ? activeCount * 20 : 100}
      {@const scoreRatio = maxScore > 0 ? Math.min(puntosActivos / maxScore, 1) : 0}
      {#if !isMobile}
          <div class="ev-score-summary">
          <div class="ev-score-text">
            <span>{t('ev.score.indicadores')} <strong>{activeCount}</strong> / {MAX_ACTIVOS}</span>
            {#if !isQualitative}
              <span style="margin-left: 1rem;">{t('ev.score.puntaje')} <strong>{puntosActivos}</strong> / {maxScore} pts</span>
            {/if}
            <span style="margin-left: 1rem; font-size: 0.72rem; color: var(--text-muted);">{isQualitative ? t('ev.editable.cualitativo') : t('ev.editable.cuantitativo')}</span>
            {#if hayCambios}
              <span class="ev-inline-warn" style="margin-left: 1rem; font-size: 0.72rem;"><span class="ev-inline-ico" aria-hidden="true">{@html ICONO.alerta}</span>· {t('ev.cambiosSinGuardar')}</span>
            {:else if recienGuardado}
              <span class="ev-inline-ok" style="margin-left: 1rem; font-size: 0.72rem;"><span class="ev-inline-ico" aria-hidden="true">{@html ICONO.check}</span>· {t('ev.guardado')}</span>
            {/if}
          </div>

          {#if !isQualitative}
            <div class="ev-score-bar">
              <div class="ev-score-fill" style="width: {scoreRatio * 100}%;"></div>
            </div>
          {/if}
        </div>
      {/if}

      {#if isMobile}
        <div class="accordion-container">
            {#each Object.entries(groupedIndicadores) as [uNum, inds] (uNum)}
              {@const unitId = Number(uNum)}
              {@const isOpen = unitsOpen.has(unitId)}
              <div class="unit-group" class:expanded={isOpen}>
                <div class="unit-header" onclick={() => {
                  const next = new Set(unitsOpen);
                  if (next.has(unitId)) next.delete(unitId); else next.add(unitId);
                  unitsOpen = next;
                }}>
                  <div class="unit-header-left">
                    <span class="unit-badge" style="background: color-mix(in srgb, {colorUnidad(unitId)} 16%, transparent); border: 1px solid color-mix(in srgb, {colorUnidad(unitId)} 40%, transparent); color: {colorUnidad(unitId)};">{t('ev.unidadN', { n: unitId })}</span>
                    <span class="unit-name">{nombreUnidadCurricular(unitId, inds)}</span>
                  </div>
                  <span class="accordion-chevron" class:open={isOpen} aria-hidden="true">{@html ICONO.chevron}</span>
                </div>
                {#if isOpen}
                  <div class="unit-content">
                    {#each inds as ind (ind.id)}
                      {@const expanded = accordionOpen.has(ind.id)}
                      {@const est = etiquetaEstado(ind)}
                      <div id="indicador-{ind.id}" class="accordion-item" class:active={ind.activo} class:inactive={!ind.activo} class:expanded>
                        <button type="button" class="accordion-header ev-accordion-trigger" aria-expanded={expanded} onclick={() => { const next = new Set(accordionOpen); if (next.has(ind.id)) next.delete(ind.id); else next.add(ind.id); accordionOpen = next; }}>
                          <div class="accordion-header-left">
                            <span title={est.title} style="display: inline-flex; align-items: center; padding: 0.1rem 0.35rem; border-radius: 999px; background: {est.fondo}; color: {est.color}; font-size: 0.6rem; font-weight: 700; white-space: nowrap; flex-shrink: 0;">{est.texto}</span>
                            <div class="indicador-badge" class:active={ind.activo} class:inactive={!ind.activo}>{ind.orden}</div>
                            <span>{ind.descripcion || t('ev.indicadorN', { n: ind.orden })}</span>
                          </div>
                          <div class="accordion-header-right">
                            <span class="status-tag" class:qualitative={isQualitative} class:quantitative={!isQualitative}>{isQualitative ? t('ev.cualitativo') : puntosDe(ind) + ' pts'}</span>
                            <span class="accordion-chevron" class:open={expanded} aria-hidden="true">{@html ICONO.chevron}</span>
                          </div>
                        </button>
                        {#if expanded}
                          <div class="accordion-body">
                            <div class="criterio-row" style="margin-bottom:0.45rem;">
                              <span class="criterio-label">{t('ev.etiqueta.indicador')}</span>
                              <input
                                type="text"
                                value={ind.descripcion}
                                oninput={(e) => handleUpdateIndicadorDesc(ind.id, (e.target as HTMLInputElement).value)}
                                disabled={hasOfficialCurriculum(ind)}
                                title={hasOfficialCurriculum(ind) ? "Managed by the official curriculum" : undefined}
                                placeholder={t('ev.ph.indicador')}
                                class="criterio-input"
                                style="font-weight:600;" />
                            </div>
                            {#each ind.criterios as crit (crit.id)}
                              <div class="criterio-row">
                                <span class="criterio-label">{t('ev.critN', { n: crit.orden })}</span>
                                <input type="text" value={crit.descripcion} oninput={(e) => handleUpdateCriterio(ind.id, crit.id, "descripcion", (e.target as HTMLInputElement).value)} placeholder={t('ev.ph.descripcion')} class="criterio-input" />
                                {#if !isQualitative}
                                  <div class="criterio-score">
                                    <input type="number" value={crit.puntajeMaximo} oninput={(e) => handleUpdateCriterio(ind.id, crit.id, "puntajeMaximo", Number((e.target as HTMLInputElement).value))} class="criterio-puntaje" />
                                    <span class="criterio-pts">{t('ev.pts')}</span>
                                  </div>
                                {/if}
                              </div>
                            {/each}
                          </div>
                        {/if}
                      </div>
                    {/each}
                  </div>
                {/if}
                </div>
              {/each}
            </div>
        {:else}
          {@const selected = indicadores.find(i => i.id === expandedIndicador) || indicadores[0] || null}
          <div class="split-layout">
            <div class="split-list">
              {#each Object.entries(groupedIndicadores) as [uNum, inds] (uNum)}
                {@const unitId = Number(uNum)}
                {@const isOpen = unitsOpen.has(unitId)}
                <div class="unit-group" class:expanded={isOpen}>
                  <div class="unit-header" onclick={() => {
                    const next = new Set(unitsOpen);
                    if (next.has(unitId)) next.delete(unitId); else next.add(unitId);
                    unitsOpen = next;
                  }}>
                    <div class="unit-header-left">
                      <span class="unit-badge" style="background: color-mix(in srgb, {colorUnidad(unitId)} 16%, transparent); border: 1px solid color-mix(in srgb, {colorUnidad(unitId)} 40%, transparent); color: {colorUnidad(unitId)};">{t('ev.unidadN', { n: unitId })}</span>
                      <span class="unit-name">{nombreUnidadCurricular(unitId, inds)}</span>
                    </div>
                    <span class="accordion-chevron" class:open={isOpen} aria-hidden="true">{@html ICONO.chevron}</span>
                  </div>
                  {#if isOpen}
                    <div class="unit-content">
                      {#each inds as ind (ind.id)}
                        {@const est = etiquetaEstado(ind)}
                        <div id="indicador-{ind.id}" class="split-item" class:active={ind.activo} class:inactive={!ind.activo} class:selected={expandedIndicador === ind.id} onclick={() => expandedIndicador = ind.id}>
                          <div class="split-item-row">
                            <span title={est.title} style="display: inline-flex; align-items: center; padding: 0.1rem 0.4rem; border-radius: 999px; background: {est.fondo}; color: {est.color}; font-size: 0.62rem; font-weight: 700; white-space: nowrap; flex-shrink: 0;">{est.texto}</span>
                            <div class="indicador-badge" class:active={ind.activo} class:inactive={!ind.activo}>{ind.orden}</div>
                            <span class="split-item-desc">{ind.descripcion || t('ev.indicadorN', { n: ind.orden })}</span>
                            <span class="status-tag" class:qualitative={isQualitative} class:quantitative={!isQualitative}>{isQualitative ? t('ev.cualitativo') : puntosDe(ind) + ' pts'}</span>
                          </div>
                        </div>
                      {/each}
                    </div>
                  {/if}
                </div>
                {/each}
              </div>
            <div class="split-detail">
              {#if selected}
                {@const estSel = etiquetaEstado(selected)}
                <div class="split-detail-header">
                  <h3>{t('ev.indicadorN', { n: selected.orden })}</h3>
                  <div style="display: flex; align-items: center; gap: 0.5rem; flex-wrap: wrap;">
                    <span class="ev-estado-pill" title={estSel.title} style="background: {estSel.fondo}; color: {estSel.color};">{estSel.texto}</span>
                    <span class="status-tag" class:qualitative={isQualitative} class:quantitative={!isQualitative}>{isQualitative ? t('ev.cualitativo') : puntosDe(selected) + ' pts'}</span>
                    <span style="font-size: 0.62rem; color: var(--text-muted);">{t('ev.soloLectura')}</span>
                  </div>
                </div>
                <input
                  type="text"
                  value={selected.descripcion}
                  oninput={(e) => handleUpdateIndicadorDesc(selected.id, (e.target as HTMLInputElement).value)}
                  disabled={hasOfficialCurriculum(selected)}
                  title={hasOfficialCurriculum(selected) ? "Managed by the official curriculum" : undefined}
                  placeholder={t('ev.ph.indicador')}
                  class="split-detail-desc" />
                <div class="split-detail-criterios">
                  {#each selected.criterios as crit (crit.id)}
                    <div class="criterio-row">
                      <span class="criterio-label">{t('ev.critN', { n: crit.orden })}</span>
                      <input type="text" value={crit.descripcion} oninput={(e) => handleUpdateCriterio(selected.id, crit.id, "descripcion", (e.target as HTMLInputElement).value)} placeholder={t('ev.ph.descripcion')} class="criterio-input" />
                      <!-- Ver nota en la vista accordion: en cualitativo no se
                           muestra el puntaje. -->
                      {#if !isQualitative}
                        <div class="criterio-score">
                          <input type="number" value={crit.puntajeMaximo} oninput={(e) => handleUpdateCriterio(selected.id, crit.id, "puntajeMaximo", Number((e.target as HTMLInputElement).value))} class="criterio-puntaje" />
                          <span class="criterio-pts">{t('ev.pts')}</span>
                        </div>
                      {/if}
                    </div>
                  {/each}
                </div>
              {:else}
                <div class="accordion-empty">{t('ev.selecciona')}</div>
              {/if}
            </div>
          </div>
        {/if}
    {/if}
  </div>
</div>

<style>
  /* =====================================================================
     Evaluaciones · estética macOS
     Barra de filtros pegajosa translúcida, botón de guardado con el acento
     del sistema y píldoras de estado con los colores semánticos.
     ===================================================================== */

  /* Cabecera pegajosa en móvil: superficie translúcida, no un color fijo. */
  .ev-sticky-mobile {
    position: sticky;
    top: 0;
    z-index: 60;
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border-radius: 0 0 var(--radius) var(--radius);
    padding-bottom: 0.1rem;
  }

  /* Botón Guardar: acento del sistema, sin degradados. */
  .ev-save-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    background: var(--primary-color);
    color: #fff;
    border: none;
    border-radius: var(--radius-sm);
    font-family: inherit;
    cursor: pointer;
    transition: background 0.15s ease, opacity 0.15s ease;
  }
  .ev-save-btn:hover:not(:disabled) { background: var(--primary-hover); }
  .ev-save-btn:disabled {
    background: var(--bg-tertiary);
    color: var(--text-muted);
    cursor: default;
    opacity: 1;
  }
  .ev-save-btn-mini { padding: 0.35rem 0.75rem; }
  .ev-btn-ico { display: inline-flex; align-items: center; }
  .ev-btn-ico :global(svg) { width: 14px; height: 14px; }

  /* Chip "sin guardar": pastilla con el color de advertencia del sistema. */
  .ev-chip-pendiente {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.25rem 0.55rem;
    border-radius: 999px;
    background: color-mix(in srgb, var(--warning) 14%, transparent);
    border: 1px solid color-mix(in srgb, var(--warning) 35%, transparent);
    color: var(--warning);
    font-size: 0.7rem;
    font-weight: 700;
    white-space: nowrap;
  }
  .ev-chip-punto { width: 6px; height: 6px; border-radius: 50%; background: var(--warning); }

  /* Avisos en línea del resumen de puntaje. */
  .ev-inline-warn { color: var(--warning); font-weight: 700; display: inline-flex; align-items: center; gap: 0.25rem; }
  .ev-inline-ok { color: var(--success); font-weight: 700; display: inline-flex; align-items: center; gap: 0.25rem; }
  .ev-inline-ico { display: inline-flex; align-items: center; }

  /* Chip de unidad: píldora con el color asignado a esa unidad. */
  .unit-badge {
    display: inline-flex;
    align-items: center;
    padding: 0.18rem 0.5rem;
    border-radius: 999px;
    font-size: 0.62rem;
    font-weight: 700;
    white-space: nowrap;
    flex-shrink: 0;
    letter-spacing: 0.02em;
  }

  /* Píldora de estado del indicador seleccionado. */
  .ev-estado-pill {
    display: inline-flex;
    align-items: center;
    padding: 0.2rem 0.55rem;
    border-radius: 999px;
    font-size: 0.7rem;
    font-weight: 700;
  }

  /* La barra de puntaje usa el acento del sistema (sin degradado). */
  .ev-score-fill { background: var(--primary-color); }
  .ev-accordion-trigger {
    width: 100%;
    border: 0;
    color: inherit;
    font: inherit;
    text-align: left;
    background: transparent;
  }

  /* Estado vacío: el icono es un SVG, no un emoji. */
  .ev-empty-icon { display: flex; justify-content: center; color: var(--text-muted); }
  .ev-empty-icon :global(svg) { width: 34px; height: 34px; }

  :global(.ev-sticky-header .sticky-filters) {
    overflow: visible !important;
    padding: 0.35rem !important;
    margin-bottom: 0.6rem !important;
  }
  /* Solo la versión de escritorio (SelectChip) va en una fila sin wrap: en
     móvil usamos FiltroRail (rejilla) y no este contenedor. */
  :global(.ev-sticky-header .sticky-filters .filters-row) {
    display: flex !important;
    flex-wrap: nowrap !important;
    gap: 0.5rem !important;
    justify-content: flex-start !important;
    padding: 0.2rem !important;
    align-items: flex-end !important;
  }
  .ev-filter-actions {
    display: flex;
    flex: 0 0 auto;
    align-items: center;
    justify-content: flex-end;
    gap: 0.4rem;
    margin-left: auto;
  }
  .ev-filter-actions :global(.ev-save-btn) {
    padding: 0.5rem 1rem;
    font-size: 0.82rem;
    font-weight: 700;
    white-space: nowrap;
  }
  :global(.ev-score-pill) {
    display: flex; align-items: center; gap: 0.3rem;
    background: rgba(255,255,255,0.06);
    border: 1px solid rgba(255,255,255,0.08);
    border-radius: 999px; padding: 0.3rem 0.65rem;
    font-size: 0.7rem; color: var(--text-primary, #e2e8f0);
    white-space: nowrap; flex-shrink: 0;
  }
  :global(.ev-score-pill span) {
    color: var(--text-muted, #64748b);
  }

  /* ── Móvil/Android: FiltroRail (rejilla) ─────────────────────────────── */
  /* Los SelectChip del escritorio se convierten en FilterSelect → SelectMac
     (popover propio) en Android: mismo ancho, mismo alto, mismo espaciado. */
  :global(.ev-sticky-mobile .filters-row) {
    display: none;
  }
  :global(.ev-sticky-mobile .filtro-rail) {
    margin-bottom: 0.3rem;
  }

  @media (max-width: 768px) {
    :global(.ev-sticky-header .sticky-filters) {
      padding: 0.3rem !important;
      margin-bottom: 0.1rem !important;
    }
    :global(.ev-sticky-header .sticky-filters .filters-row) {
      flex-wrap: wrap !important;
      gap: 0.3rem !important;
      padding: 0.15rem !important;
    }
    .ev-filter-actions {
      flex: 1 1 100%;
      margin-left: auto;
    }
    .ev-filter-actions :global(.ev-save-btn) {
      padding: 0.35rem 0.75rem;
      font-size: 0.75rem;
    }
    :global(.filter-select) {
      padding: 0.5rem 0.8rem !important;
      font-size: 0.85rem !important;
      min-height: 38px !important;
    }
    :global(.ev-score-pill) {
      padding: 0.2rem 0.5rem !important;
      font-size: 0.65rem !important;
    }
    :global(.ev-score-pill span) {
      font-size: 0.65rem !important;
    }
  }
</style>
