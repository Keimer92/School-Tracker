<script lang="ts">
  import { onMount } from "svelte";
  import { bridge } from "../lib/bridge";
  import { portalToBody } from "../lib/portalToBody";
  import { syncService } from "../lib/syncService";
  import { onDataChange } from "../lib/autoSync";
  import { registerBackHandler } from "../lib/androidBack";
  // OJO: en este archivo ya hubo un `const t = e.target` (renombrado a `nodo`).
  // Una variable llamada `t` tapa la función `t()` de i18n y el error de
  // runtime apunta a la línea equivocada.
  import { t, getLocale } from "../lib/i18n.svelte";
  import { fmtFechaNica } from "../lib/fecha";
import { primerColegio } from "../lib/catalogo";
  import { destinoParaToast, subcarpetaRelativa } from "../lib/carpetasExport";
import ModoToggle from "./ModoToggle.svelte";
  import { colorSexo } from "../lib/coloresSexo.svelte";
  import FilterContainer from "./FilterContainer.svelte";
  import FilterGroup from "./FilterGroup.svelte";
import SelectChip from "./SelectChip.svelte";
  import SearchFab from "./SearchFab.svelte";
  import BotonMod from "./BotonMod.svelte";
  import AndroidFilterBar from "./AndroidFilterBar.svelte";
  import PageLayout from "./PageLayout.svelte";
  import FilterSelect from "./FilterSelect.svelte";
  import SummaryCard from "./SummaryCard.svelte";
  import ModalBase from "./modales/ModalBase.svelte";
  import EscanerEstudiantesModal from "./modales/EscanerEstudiantesModal.svelte";
  /* ------------------------------------------------------------------ *
   * Iconos SVG (nada de emojis).
   *
   * Todos los glifos comparten la caja 24x24 y se dibujan con trazo
   * (`stroke: currentColor`, 1.7) para que hereden el color del contexto:
   * el de la tarjeta, el del botón o el de la fila de la tabla.
   * ------------------------------------------------------------------ */
  const SVG = (paths: string, size = 18) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICON = {
    personas: SVG('<circle cx="9" cy="8" r="3.2"/><path d="M3.5 19.5a5.5 5.5 0 0 1 11 0"/><path d="M16 5.6a3.2 3.2 0 0 1 0 5.6"/><path d="M17 14.2a5.5 5.5 0 0 1 3.5 5.3"/>'),
    buscar: SVG('<circle cx="10.8" cy="10.8" r="6.3"/><path d="m15.6 15.6 4 4"/>'),
    usuario: SVG('<circle cx="12" cy="8" r="3.4"/><path d="M5.5 19.8a6.5 6.5 0 0 1 13 0"/>'),
    camara: SVG('<path d="M3.5 8.5h3l1.4-2.2h8.2l1.4 2.2h3v11h-17z"/><circle cx="12" cy="13.6" r="3.4"/>'),
    Promotion: SVG('<path d="M4 19.5V13"/><path d="M10 19.5V8"/><path d="M16 19.5v-5"/><path d="M3 19.5h18"/>'),
    colegio: SVG('<path d="M2.5 21h19"/><path d="M5 21V7l7-4 7 4v14"/><path d="M10 21v-5h4v5"/>'),
    libro: SVG('<path d="M5 4.6A1.6 1.6 0 0 1 6.6 3H19v15H6.6A1.6 1.6 0 0 0 5 19.6z"/><path d="M9 3v15"/>'),
    calendario: SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>'),
    mensaje: SVG('<path d="M20.5 12.5c0 4-3.8 7.2-8.5 7.2a9.8 9.8 0 0 1-2.7-.4L4 21l1.5-3.9a6.9 6.9 0 0 1-1.5-4.6c0-4 3.8-7.2 8.5-7.2s8 3.2 8 7.2z"/>'),
    excel: SVG('<path d="M5 4.6A1.6 1.6 0 0 1 6.6 3H19v15H6.6A1.6 1.6 0 0 0 5 19.6z"/><path d="M9 3v15"/><path d="m11.8 12.4 1.6 1.6 3-3.4"/>'),
    carpeta: SVG('<path d="M3.5 7.5A2 2 0 0 1 5.5 5.5h3.2l1.8 2.4h8a2 2 0 0 1 2 2v8.6a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/>'),
    mas: SVG('<path d="M12 5.5v13M5.5 12h13"/>'),
    eye: SVG('<path d="M2.6 12S6.1 5.8 12 5.8 21.4 12 21.4 12 17.9 18.2 12 18.2 2.6 12 2.6 12z"/><circle cx="12" cy="12" r="2.9"/>'),
    plantilla: SVG('<path d="M12 3.5v11"/><path d="m7.8 10.4 4.2 4.2 4.2-4.2"/><path d="M4.5 16.5v2.2a1.8 1.8 0 0 0 1.8 1.8h11.4a1.8 1.8 0 0 0 1.8-1.8v-2.2"/>'),
    ayuda: SVG('<circle cx="12" cy="12" r="8.5"/><path d="M9.6 9.3a2.5 2.5 0 1 1 3.6 2.2c-.8.4-1.2.9-1.2 1.7v.4"/><path d="M12 17h.01"/>'),
    lapiz: SVG('<path d="M16.6 3.9 20 7.3 8.6 18.7 4 20l1.3-4.6z"/><path d="m14.6 5.9 3.5 3.5"/>'),
    borrar: SVG('<path d="M4 7h16"/><path d="M9.5 7V5.2A1.2 1.2 0 0 1 10.7 4h2.6a1.2 1.2 0 0 1 1.2 1.2V7"/><path d="M6.5 7.8 7.4 19a1.6 1.6 0 0 0 1.6 1.5h6a1.6 1.6 0 0 0 1.6-1.5l.9-11.2"/><path d="M10.5 11v6M13.5 11v6"/>'),
    reactivar: SVG('<path d="M20.5 12a8.5 8.5 0 1 1-2.6-6.1"/><path d="M20.5 3.5V9H15"/>'),
    puntos: SVG('<path d="M6 12h.01"/><path d="M12 12h.01"/><path d="M18 12h.01"/>'),
    cerrar: SVG('<path d="M6 6l12 12"/><path d="M18 6 6 18"/>'),
    alerta: SVG('<path d="M12 4.6 21 19.4H3z"/><path d="M12 10v4"/><path d="M12 16.8h.01"/>'),
    femenino: SVG('<path d="M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20"/><path d="M12 12a2 2 0 1 1 0-4 2 2 0 0 1 0 4"/><path d="M12 16v4"/>'),
    masculino: SVG('<path d="M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20"/><path d="M12 12a2 2 0 1 1 0-4 2 2 0 0 1 0 4"/><path d="M16 16L12 12L8 16"/>')
  };

  interface CategoryItem { id: number; nombre: string; activo?: boolean; }
  interface Student { id?: number; nombre: string; codigo: string; sexo: string; anoLectivoId: number; gradoId: number; seccionId: number; colegioId: number; foto?: string | null;
    // Solo vienen en la lista de RETIRADOS (`get_estudiantes_retirados`).
    fecha_retiro?: string; motivo_retiro?: string; }

  /** La fecha de retiro viene como `YYYY-MM-DD HH:MM:SS` (datetime('now')), que
   *  `toLocaleDateString` no parsea bien. Se recorta a la parte de fecha. */
  function fmtFecha(iso: string): string {
    return fmtFechaNica(iso, getLocale()) || iso;
  }

  // Camera state
  let photoPreview: string | null = $state(null);
  let fileInputEl: HTMLInputElement | undefined = $state(undefined);

  function openCamera() { fileInputEl?.click(); }
  function clearPhoto() { photoPreview = null; if (fileInputEl) fileInputEl.value = ''; }
  function fileToBase64(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => {
        const result = reader.result as string;
        if (result.length > 500000) compressImage(result, resolve);
        else resolve(result);
      };
      reader.onerror = reject;
      reader.readAsDataURL(file);
    });
  }
  function compressImage(base64: string, resolve: (v: string) => void) {
    const img = new Image();
    img.src = base64;
    img.onload = () => {
      const canvas = document.createElement('canvas');
      const ctx = canvas.getContext('2d');
      let width = img.width; let height = img.height;
      const maxWidth = 800;
      if (width > maxWidth) { height = (height * maxWidth) / width; width = maxWidth; }
      canvas.width = width; canvas.height = height;
      if (ctx) { ctx.drawImage(img, 0, 0, width, height); resolve(canvas.toDataURL('image/jpeg', 0.7)); }
      else resolve(base64);
    };
    img.onerror = () => resolve(base64);
  }
  async function handleFileChange(e: Event) {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) return;
    if (!file.type.startsWith('image/')) { alert(t('est.fotoInvalida')); return; }
    try { photoPreview = await fileToBase64(file) as string; }
    catch (err) { console.error('Error al procesar imagen:', err); alert(t('est.fotoError')); }
    if (fileInputEl) fileInputEl.value = '';
  }

  let students: Student[] = $state([]);

  // Activos / Retirados. Mismo toggle segmentado que usa AsistenciaPage para
  // Toma/Informe: los dos modos comparten la misma pantalla, los mismos
  // dropdowns y las mismas tarjetas; lo único que cambia es de qué comando se
  // leen los estudiantes y qué botón aparece en cada fila.
  type ModoEstudiantes = "activos" | "retirados";
  // `$state<...>("activos")` y no `$state("activos")`: sin el genérico TS
  // infiere el literal `"activos"` y la comparación con `"retirados"` después
  // da "no overlap" porque parece imposible.
  let modo = $state<ModoEstudiantes>("activos");
  let esRetirados = $derived(modo === "retirados");
  let reactivando = $state(false);
  let anos: CategoryItem[] = $state([]);
  /**
   * Term visibility: a student who transfers in mid-year only takes the terms
   * that are still open. The selection is stored per student `codigo` in
   * `app_settings` (it syncs with the rest of the app); an empty selection
   * means "every term", which is the default for existing students.
   */
  let cortes: CategoryItem[] = $state([]);
  let cortesVisibles = $state<string[]>([]);
  let cortesFinalizados = $state<string[]>([]);
  let cortesAbiertos = $derived(cortes.filter(c => !cortesFinalizados.includes(c.nombre)));
  let coincideAbiertos = $derived(
    cortes.length > 0
    && cortesVisibles.length === cortesAbiertos.length
    && cortesAbiertos.every(c => cortesVisibles.includes(c.nombre))
  );
  let coincideTodos = $derived(cortes.length > 0 && cortesVisibles.length === cortes.length);
  /** Last active school year seen, to detect a year change made elsewhere. */
  let lastActiveAnoId = 0;
  let grados: CategoryItem[] = $state([]);
  let secciones: CategoryItem[] = $state([]);
  let colegios: CategoryItem[] = $state([]);
  let modalGrados: CategoryItem[] = $state([]);
  let modalSecciones: CategoryItem[] = $state([]);
  let allGrados: CategoryItem[] = $state([]);
  let allSecciones: CategoryItem[] = $state([]);

  let isModalOpen = $state(false);
  let isEditing = $state(false);

  $effect(() => {
    if (isModalOpen) {
      return registerBackHandler(() => { isModalOpen = false; return true; });
    }
  });
  $effect(() => {
    if (showImportHelp) {
      return registerBackHandler(() => { showImportHelp = false; return true; });
    }
  });
  $effect(() => {
    if (escanerAbierto) {
      return registerBackHandler(() => { escanerAbierto = false; return true; });
    }
  });
  $effect(() => {
    if (openMenuStudentId !== null) {
      return registerBackHandler(() => { openMenuStudentId = null; return true; });
    }
  });
  $effect(() => {
    if (openMenuStudentId === null) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') openMenuStudentId = null; };
    const onClick = () => { openMenuStudentId = null; };
    window.addEventListener('keydown', onKey);
    setTimeout(() => window.addEventListener('click', onClick), 0);
    return () => { window.removeEventListener('keydown', onKey); window.removeEventListener('click', onClick); };
  });
  // Cierre garantizado con Escape (desktop), autónomo y sin depender de la pila de back-handlers.
  $effect(() => {
    if (!showImportHelp) return;
    const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') showImportHelp = false; };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
  let searchTerm = $state("");
  let isMobile = $state(false);
  let estudiantesHtml: string | null = $state(null);
  let estudiantesZoom = $state(1);
  const isAndroid = /Android/i.test(navigator.userAgent);
  const isWindows = /Windows/i.test(navigator.userAgent);
  const isAndroidMobile = $derived(isAndroid || (isMobile && !isWindows));
  let openMenuStudentId: number | null = $state(null);
  let isImporting = $state(false);
  let showImportHelp = $state(false);
  // Camera/OCR importer (Android only): the native scanner emits its result
  // asynchronously through the "students:scan" event.
  let escaneando = $state(false);
  let escanerAbierto = $state(false);
  let escanerLineas = $state<string[]>([]);
  let isDeleting = $state(false);
  let studentToDeleteId: number | null = $state(null);
  let selectedIds = $state<Set<number>>(new Set());
  let selectMode = $state(false);
  let isDeletingSelected = $state(false);

  let filters = $state({ anoLectivoId: 0, colegioId: 0, gradoId: 0, seccionId: 0, sexo: "" });

  // ── Opciones de los desplegables de filtro ──
  //
  // En RETIRADOS el backend arma la lista CON los filtros puestos
  // (`get_estudiantes_retirados` filtra en SQL), así que este modo puede
  // permitirse el grado "Todos" (0 = sin filtro) y mostrar de una los retirados
  // de TODO el colegio: es la opción por defecto, porque un retirado ya no
  // pertenece a una sección en curso y lo normal es querer ver el listado
  // completo antes de acotarlo.
  //
  // En ACTIVOS se conserva el comportamiento de siempre: siempre hay un grado y
  // una sección elegidos, y son los dos `$effect` de abajo los que los rellenan
  // con el primero de la lista cuando valen 0.
  let gradoOpciones = $derived(
    esRetirados
      ? [{ value: 0, label: t('est.todos') }, ...grados.map(g => ({ value: g.id, label: g.nombre }))]
      : grados.map(g => ({ value: g.id, label: g.nombre }))
  );

  // Secciones de RETIRADOS: las que de verdad aparecen entre los retirados ya
  // cargados (que ya vienen acotados al colegio). Se derivan en vez de usar
  // `secciones` porque esa lista la trae `fetchSecciones`, y ese comando exige
  // un grado elegido: con "Todos" en grado quedaría vacía y el desplegable solo
  // ofrecería "Todos", que parece un filtro roto.
  let seccionOpciones = $derived.by(() => {
    const base = esRetirados
      ? allSecciones.filter(s => students.some(est => est.seccionId === s.id))
      : secciones;
    const opciones = base.map(s => ({ value: s.id, label: s.nombre }));
    return esRetirados ? [{ value: 0, label: t('est.todos') }, ...opciones] : opciones;
  });

  // ── Opciones de los selectores (`SelectMac` espera `{ id, nombre }`) ──
  //
  // Los selectores ya NO son `<select>` nativos: en el WebView de Android el
  // nativo se pinta como popup del sistema y dispara un `click` sintético que
  // cierra el modal que lo contiene (GOTCHA "select fantasma").
  let anosOpciones = $derived(
    anos.map(a => ({ id: a.id, nombre: a.activo ? `${a.nombre} ${t('est.activoCon')}` : a.nombre }))
  );
  let gradosOpciones = $derived(gradoOpciones.map(g => ({ id: g.value, nombre: g.label })));
  let seccionesOpciones = $derived(seccionOpciones.map(s => ({ id: s.value, nombre: s.label })));
  // En RETIRADOS el colegio tambien puede quedar en "Todos" (0 = sin filtro),
  // igual que grado/seccion: asi se ven los retirados de todos los colegios.
  let colegiosFilterOpciones = $derived(
    esRetirados
      ? [{ id: 0, nombre: t('est.todos') }, ...colegios.map(c => ({ id: c.id, nombre: c.nombre }))]
      : colegios
  );
  let colegiosChipOpciones = $derived(
    esRetirados
      ? [{ value: 0, label: t('est.todos') }, ...colegios.map(c => ({ value: c.id, label: c.nombre }))]
      : colegios.map(c => ({ value: c.id, label: c.nombre }))
  );

  // ── Exportar estudiantes a Excel (1 libro por colegio) ──
  let showExportModal = $state(false);
  let exportAno = $state(0);
  /** Colegios marcados. La selección es explícita: al abrir el modal arranca
   *  con todos, así que vacío significa "ninguno" y no "todos" (antes el mismo
   *  array vacío quería decir las dos cosas, que es lo que hacía confuso el
   *  modal: desmarcar un colegio lo borraba de la lista). */
  let exportColegioIds = $state<number[]>([]);
  let exportIncluirGradosVacios = $state(false);
  let exportando = $state(false);
  let exportUltimaCarpeta = $state("");

  $effect(() => {
    if (showExportModal) {
      return registerBackHandler(() => { showExportModal = false; return true; });
    }
  });

  /** Colegios marcados en el modal. */
  function colegiosExportables(): CategoryItem[] {
    return colegios.filter(c => exportColegioIds.includes(c.id));
  }

  function abrirModalExport() {
    const activo = anos.find(a => a.activo) || anos[0];
    exportAno = filters.anoLectivoId || activo?.id || 0;
    // Arranca con todos marcados: es el caso normal (exportar el año completo)
    // y deja claro que desmarcar es una excepción, no el estado por defecto.
    exportColegioIds = colegios.map(c => c.id);
    exportIncluirGradosVacios = false;
    exportUltimaCarpeta = "";
    showExportModal = true;
  }

  function toggleExportColegio(id: number) {
    exportColegioIds = exportColegioIds.includes(id)
      ? exportColegioIds.filter(x => x !== id)
      : [...exportColegioIds, id];
  }

  /** Todos / ninguno: el estado se lee de la selección, no de un chip aparte. */
  let exportTodosMarcados = $derived(
    colegios.length > 0 && exportColegioIds.length === colegios.length
  );

  function toggleExportTodos() {
    exportColegioIds = exportTodosMarcados ? [] : colegios.map(c => c.id);
  }

  /** Conteo por colegio del año elegido. Se calcula para TODOS los colegios
   *  (no solo los marcados) porque la lista tiene que seguir mostrando los que
   *  están sin marcar para poder volver a marcarlos. */
  let exportResumen = $derived.by(() => {
    const ano = exportAno || 0;
    return colegios.map(c => {
      const delColegio = students.filter(s => Number(s.anoLectivoId) === ano && Number(s.colegioId) === c.id);
      return { colegio: c, estudiantes: delColegio.length, grados: new Set(delColegio.map(s => Number(s.gradoId))).size };
    });
  });
  /** Totales de la selección, no de la lista completa. */
  let exportTotal = $derived(
    exportResumen.filter(r => exportColegioIds.includes(r.colegio.id)).reduce((a, b) => a + b.estudiantes, 0)
  );
  let exportArchivos = $derived(
    exportResumen.filter(r => exportColegioIds.includes(r.colegio.id) && r.estudiantes > 0).length
  );

  /**
   * Genera un archivo .xlsx POR COLEGIO en la carpeta elegida.
   * Cada libro trae: hoja "Resumen" + una hoja por grado con las secciones
   * agrupadas (bloque por sección con su propio encabezado y tabla).
   */
  async function exportarEstudiantesExcel() {
    if (exportando) return;
    const anoSel = anos.find(a => a.id === exportAno);
    if (!anoSel) { await bridge.emit("show-toast", { message: t('est.export.selAno'), type: "warning" }); return; }
    const lista = colegiosExportables();
    if (lista.length === 0) { await bridge.emit("show-toast", { message: t('est.export.selColegios'), type: "warning" }); return; }
    const conDatos = lista.filter(c => students.some(s => Number(s.anoLectivoId) === Number(anoSel.id) && Number(s.colegioId) === c.id));
    if (conDatos.length === 0) { await bridge.emit("show-toast", { message: t('est.export.vacioAno', { ano: anoSel.nombre }), type: "warning" }); return; }

    // Destino unificado: School Tracker/Estudiantes/<Año Lectivo> (traducido).
    const destino = destinoParaToast(isAndroid, 'estudiantes', anoSel.nombre);

    // En Android no se pide carpeta: el selector devuelve una URI de contenido y
    // no se puede escribir con una ruta cruda. El archivo va directo a la carpeta
    // pública Descargas/School Tracker vía MediaStore (sin permisos).
    const ok = await bridge.dialog.ask(
      isAndroid
        ? t('est.export.confirmarAndroid', { n: conDatos.length, ano: anoSel.nombre, ruta: destino })
        : t('est.export.confirmarDesktop', { n: conDatos.length, ano: anoSel.nombre }),
      { title: t('est.export.tituloAsk'), kind: "info", okLabel: isAndroid ? t('est.btn.exportar') : t('est.export.elegirCarpeta'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;

    // Vacía en Android: ahí no se elige carpeta y el destino es Descargas/School Tracker.
    let carpeta = "";
    if (!isAndroid) {
      try {
        const sel = await bridge.dialog.open({ directory: true, multiple: false, title: t('est.export.carpetaTitulo') });
        if (!sel || Array.isArray(sel)) return;
        carpeta = String(sel);
      } catch (e) {
        console.error("Error abriendo selector de carpeta:", e);
        await bridge.emit("show-toast", { message: t('est.export.carpetaError'), type: "error" });
        return;
      }
    }

    exportando = true;
    try {
      // Módulo compartido: ExcelJS con estilos reales (colores, bordes, merges,
      // panel congelado y autofiltro). El SheetJS "community" ignora los estilos.
      const { crearLibroEstudiantes, escribirLibroEnCarpeta, escribirLibroEnDescargas, nombreArchivoSeguro } = await import("../lib/excel");
      const archivos: string[] = [];
      let total = 0;

      for (const col of conDatos) {
        // invoke directo (sin tocar el estado del modal de alta/edición)
        let gradosCatalogo: CategoryItem[] = [];
        try {
          gradosCatalogo = await bridge.invoke<CategoryItem[]>("get_grados_by_colegio", { colegioId: col.id, anoLectivoId: anoSel.id });
        } catch (_) { gradosCatalogo = []; }

        const delColegio = students.filter(s => Number(s.anoLectivoId) === Number(anoSel.id) && Number(s.colegioId) === col.id);
        const { libro, total: totalColegio } = await crearLibroEstudiantes({
          estudiantes: delColegio,
          colegios: [col],
          grados: allGrados,
          secciones: allSecciones,
          anoNombre: anoSel.nombre,
          gradosPorColegio: { [col.id]: gradosCatalogo },
          incluirGradosVacios: exportIncluirGradosVacios,
        });

        const nombreBase = `Estudiantes_${nombreArchivoSeguro(anoSel.nombre)}_${nombreArchivoSeguro(col.nombre)}`;
        let ruta: string;
        try {
          ruta = isAndroid
            ? await escribirLibroEnDescargas(libro, nombreBase, subcarpetaRelativa('estudiantes', anoSel.nombre).replace(/^School Tracker\//, ''))
            : await escribirLibroEnCarpeta(libro, carpeta, nombreBase);
        } catch (err) {
          // El error crudo de Tauri ("unexpected invoke body") no dice qué paso
          // falló, así que se reenvía con el paso y el colegio de contexto.
          const detalle = err instanceof Error ? err.message : String(err);
          throw new Error(`${col.nombre}: ${detalle}`);
        }
        archivos.push(ruta);
        total += totalColegio;
      }

      if (!isAndroid) exportUltimaCarpeta = carpeta;
      // En escritorio la carpeta no se abre sola: el aviso ofrece «Abrir carpeta».
      await bridge.emit("show-toast", {
        message: isAndroid
          ? t('est.export.okAndroid', { n: archivos.length, m: total, ruta: destino })
          : `${archivos.length} archivo(s) exportados · ${total} estudiantes`,
        type: "success",
        accion: isAndroid ? undefined : { label: t('rep.export.abrirCarpeta'), ruta: carpeta },
      });
    } catch (e) {
      console.error("Error exportando Excel:", e);
      await bridge.emit("show-toast", { message: t('est.export.error', { msg: String((e as Error)?.message || e) }), type: "error" });
    } finally {
      exportando = false;
    }
  }

  // Promoción de estudiantes
  let showPromoteBanner = $state(false);
  let promoteFromAno: CategoryItem | null = $state(null);
  let promoteToAno: CategoryItem | null = $state(null);
  let promoteStudentCount = $state(0);
  let isPromoting = $state(false);
  let showColegioPicker = $state(false);
  let secundariaColegios: { id: number; nombre: string; tipo: string }[] = $state([]);
  let pendingSixthGraders: { estudianteId: number; nombre: string; colegioOrigenId: number; colegioOrigenNombre: string }[] = $state([]);
  let selectedColegioId = $state(0);
  // La promoción de 6to grado se hace en dos llamadas (la segunda con el
  // colegio destino). Los totales se acumulan para que el toast diga lo que
  // se promovió de verdad, no solo lo de la última llamada.
  let promoAccPromoted = $state(0);
  let promoAccGraduated = $state(0);

  const emptyStudent: Student = { nombre: "", codigo: "", sexo: "M", anoLectivoId: 0, gradoId: 0, seccionId: 0, colegioId: 0 };
  let formData: Student = $state({ ...emptyStudent });

  let filteredStudents = $derived.by(() => {
    let result = students;
    if (filters.anoLectivoId > 0) result = result.filter(s => s.anoLectivoId === filters.anoLectivoId);
    if (filters.colegioId > 0) result = result.filter(s => s.colegioId === filters.colegioId);
    if (filters.gradoId > 0) result = result.filter(s => s.gradoId === filters.gradoId);
    if (filters.seccionId > 0) result = result.filter(s => s.seccionId === filters.seccionId);
    if (filters.sexo) result = result.filter(s => s.sexo === filters.sexo);
    if (searchTerm) {
      const term = searchTerm.toLowerCase();
      result = result.filter(s => s.nombre.toLowerCase().includes(term) || s.codigo.toLowerCase().includes(term));
    }
    return [...result].sort((a, b) => {
      const gradoA = allGrados.find(g => g.id === a.gradoId)?.nombre || '';
      const gradoB = allGrados.find(g => g.id === b.gradoId)?.nombre || '';
      const gs = gradoA.localeCompare(gradoB, undefined, { numeric: true, sensitivity: 'base' });
      if (gs !== 0) return gs;
      const secA = allSecciones.find(s => s.id === a.seccionId)?.nombre || '';
      const secB = allSecciones.find(s => s.id === b.seccionId)?.nombre || '';
      const ss = secA.localeCompare(secB, undefined, { numeric: true, sensitivity: 'base' });
      if (ss !== 0) return ss;
      return a.nombre.localeCompare(b.nombre, undefined, { sensitivity: 'base' });
    });
  });

  let stats = $derived({ total: filteredStudents.length, f: filteredStudents.filter(s => s.sexo === 'F').length, m: filteredStudents.filter(s => s.sexo === 'M').length });

  const lowerCaseParticles = new Set([
    "de", "del", "y", "e", "la", "las", "los", "el", "en", "con",
    "por", "para", "a", "un", "una", "su", "lo", "no", "o", "ni",
    "que", "es", "se", "le", "da", "do", "das", "dos", "van", "von",
    "san", "santa", "don", "doña", "di"
  ]);

  function toTitleCase(str: string): string {
    let wordIdx = 0;
    return str.split(/(\s+)/).map(part => {
      if (/^\s+$/.test(part)) return part;
      const lower = part.toLowerCase();
      const isParticle = wordIdx > 0 && lowerCaseParticles.has(lower);
      wordIdx++;
      if (isParticle) return lower;
      return lower.charAt(0).toLocaleUpperCase("es") + lower.slice(1);
    }).join("");
  }

  function normalizeString(str: string) {
    return str.toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "").trim();
  }

  /**
   * Iniciales del avatar: la primera letra de los dos primeros nombres "de
   * verdad" (las partículas —de, del, la…— no cuentan, así que "Juan de Dios
   * Pérez" sale "JD" y no "JD"→"JD" con la partícula en medio).
   */
  function iniciales(nombre: string): string {
    const partes = (nombre ?? "")
      .trim()
      .split(/\s+/)
      .filter(p => p.length > 0 && !lowerCaseParticles.has(p.toLowerCase()));
    if (partes.length === 0) return "?";
    if (partes.length === 1) return partes[0].slice(0, 2).toUpperCase();
    return (partes[0][0] + partes[1][0]).toUpperCase();
  }

  /** Etiqueta corta del sexo, para la columna de la tabla. */
  function etiquetaSexo(sexo: string): string {
    return sexo === "F" ? t("est.femenino") : t("est.masculino");
  }

  async function findOrCreateItem(name: string, items: CategoryItem[], addCommand: string, fetchItems: () => Promise<CategoryItem[]>, _type: string): Promise<number> {
    const normalizedInput = normalizeString(name);
    const aliases: Record<string, string[]> = {
      '1er grado': ['1', '1ro', '1er', 'primero', '1 grado', 'primer grado'],
      '2do grado': ['2', '2do', 'segundo', '2 grado', 'segundo grado'],
      '3er grado': ['3', '3ro', '3er', 'tercero', '3 grado', 'tercer grado'],
      '4to grado': ['4', '4to', 'cuarto', '4 grado', 'cuarto grado'],
      '5to grado': ['5', '5to', 'quinto', '5 grado', 'quinto grado'],
      '6to grado': ['6', '6to', 'sexto', '6 grado', 'sexto grado'],
      '7mo grado': ['7', '7mo', 'septimo', '7 grado', 'septimo grado'],
      '8vo grado': ['8', '8vo', 'octavo', '8 grado', 'octavo grado'],
      '9no grado': ['9', '9no', 'noveno', '9 grado', 'noveno grado'],
      '10mo grado': ['10', '10mo', 'decimo', '10 grado', 'decimo grado'],
      '11mo grado': ['11', '11mo', 'once', 'undecimo', '11 grado', 'undecimo grado'],
    };
    let found = items.find(item => {
      const normalizedItem = normalizeString(item.nombre);
      if (normalizedItem === normalizedInput) return true;
      for (const [canonical, variations] of Object.entries(aliases)) {
        if (normalizeString(canonical) === normalizedItem && variations.includes(normalizedInput)) return true;
      }
      return false;
    });
    if (found) return Number(found.id);
    for (const [canonical, variations] of Object.entries(aliases)) {
      if (variations.includes(normalizedInput)) {
        const canonicalFound = items.find(item => normalizeString(item.nombre) === normalizeString(canonical));
        if (canonicalFound) return Number(canonicalFound.id);
        const newId = await bridge.invoke<number>(addCommand, { nombre: canonical });
        await fetchItems();
        return newId;
      }
    }
    const newId = await bridge.invoke<number>(addCommand, { nombre: name });
    await fetchItems();
    return newId;
  }

  async function fetchGrados(colegioId: number, anoId: number, isModalFlag = false) {
    try {
      let data: CategoryItem[] = [];
      if (colegioId && anoId) data = await bridge.invoke<CategoryItem[]>("get_grados_by_colegio", { colegioId: Number(colegioId), anoLectivoId: Number(anoId) });
      if (isModalFlag && data.length === 0) data = await bridge.invoke<CategoryItem[]>("get_grados");
      if (isModalFlag) modalGrados = data; else grados = data;
      return data;
    } catch (error) { console.error("Error fetching grados:", error); return []; }
  }

  async function fetchSecciones(gradoId: number, colegioId: number, anoId: number, isModalFlag = false) {
    try {
      let data: CategoryItem[] = [];
      if (gradoId && colegioId && anoId) data = await bridge.invoke("get_secciones_by_grado_colegio", { gradoId: Number(gradoId), colegioId: Number(colegioId), anoLectivoId: Number(anoId) });
      if (isModalFlag && data.length === 0) data = await bridge.invoke<CategoryItem[]>("get_secciones");
      if (isModalFlag) modalSecciones = data; else secciones = data;
      return data;
    } catch (error) { console.error("Error fetching secciones:", error); return []; }
  }

async function fetchData(preserveFilters = false) {
  try {
    const [sData, aData, colData, gData, secData, corData] = await Promise.all([
      // Activos y retirados salen de comandos distintos: los activos excluyen a
      // los retirados en el backend (vista `estudiante_activo`), y los
      // retirados se piden con los mismos filtros para que la lista tenga la
      // misma forma.
      esRetirados
        ? bridge.invoke<Student[]>("get_estudiantes_retirados", {
            anoLectivoId: filters.anoLectivoId || null,
            colegioId: filters.colegioId || null,
            gradoId: filters.gradoId || null,
            seccionId: filters.seccionId || null,
            sexo: filters.sexo || null,
          })
        : bridge.invoke<Student[]>("get_students"),
      bridge.invoke<CategoryItem[]>("get_anos"),
      bridge.invoke<CategoryItem[]>("get_colegios"),
      bridge.invoke<CategoryItem[]>("get_grados"),
      bridge.invoke<CategoryItem[]>("get_secciones"),
      bridge.invoke<CategoryItem[]>("get_cortes"),
    ]);
    anos = aData; colegios = colData; students = sData; allGrados = gData; allSecciones = secData; cortes = corData;
    const activeYear = aData.find(a => a.activo) || aData[0];
    const activeYearId = activeYear?.id ?? 0;
    lastActiveAnoId = activeYearId;
    const activeColegio = primerColegio(colData);
    const activeColegioId = activeColegio?.id ?? 0;
    if (!preserveFilters) {
      filters = { ...filters, anoLectivoId: activeYearId, colegioId: esRetirados ? 0 : activeColegioId, gradoId: 0, seccionId: 0 };
    }
    if (!isEditing) formData = { ...formData, anoLectivoId: formData.anoLectivoId || activeYearId, colegioId: formData.colegioId || activeColegioId };
    checkPromotionEligibility();
    return { students: sData, anos: aData, colegios: colData };
  } catch (error) { console.error("Error fetching data:", error); return null; }
}

  async function handleImportExcel() {
    try {
      const XLSX = await import("xlsx");
      const selected = await bridge.dialog.open({ multiple: false, filters: [{ name: "Excel", extensions: ["xlsx", "xls"] }] });
      if (!selected || Array.isArray(selected)) return;
      isImporting = true;
      const fileContent = await bridge.fs.readFile(selected);
      if (!fileContent) throw new Error("No se pudo leer el archivo");
      const wb = XLSX.read(fileContent, { type: 'array' });
      const hojaDataMap: Map<string, any[]> = new Map();
      for (const sheetName of wb.SheetNames) {
        const ws = wb.Sheets[sheetName];
        const sheetData = XLSX.utils.sheet_to_json(ws);
        if (Array.isArray(sheetData) && sheetData.length > 0) hojaDataMap.set(sheetName, sheetData);
      }
      if (hojaDataMap.size === 0) throw new Error("No se encontraron datos en ninguna de las hojas del archivo");
      let importedCount = 0; let errors = 0; let skippedCount = 0; let lastImportedFilter = { ...filters }; const newlyImportedStudents: Student[] = [];
      const freshData = await fetchData(true);
      if (!freshData) throw new Error("No se pudieron cargar los datos del sistema");
      let currentAnos = [...freshData.anos]; let currentColegios = [...freshData.colegios];
      let currentGrados = await bridge.invoke<CategoryItem[]>("get_grados"); let currentSecciones = await bridge.invoke<CategoryItem[]>("get_secciones"); let currentStudentsList = [...freshData.students];
      const refreshAnos = async () => { const a = await bridge.invoke<CategoryItem[]>("get_anos"); anos = a; currentAnos = a; return a; };
      const refreshColegios = async () => { const c = await bridge.invoke<CategoryItem[]>("get_colegios"); colegios = c; currentColegios = c; return c; };
      const refreshGrados = async () => { const g = await bridge.invoke<CategoryItem[]>("get_grados"); grados = g; currentGrados = g; return g; };
      const refreshSecciones = async () => { const s = await bridge.invoke<CategoryItem[]>("get_secciones"); secciones = s; currentSecciones = s; return s; };
      const resolveId = async (val: any, items: CategoryItem[], addCmd: string, refreshFn: () => Promise<CategoryItem[]>, type: string, filterId: number) => {
        if (val === undefined || val === null || val === "" || typeof val === 'boolean') return filterId;
        const numericVal = Number(val);
        if (!isNaN(numericVal) && numericVal > 0) { const found = items.find(item => Number(item.id) === numericVal); if (found) return numericVal; }
        return await findOrCreateItem(String(val), items, addCmd, refreshFn, type);
      };
      let rowIndex = 0;
      for (const [sheetName, sheetData] of hojaDataMap) {
        for (let i = 0; i < sheetData.length; i++) {
          const row = sheetData[i]; rowIndex++;
          try {
            const nombre = row.Nombre || row.Estudiante || row.nombre || row.estudiante || row["Nombre Completo"] || row["NOMBRE"] || row["Estudiantes"];
            if (!nombre) { skippedCount++; continue; }
            const rawAno = row["Año Lectivo"] || row.Año || row.Ano || row.Periodo || row.ano || row.año || row["AÑO LECTIVO"] || row["AÑO"];
            const rawColegio = row.Colegio || row.Escuela || row.Centro || row.colegio || row["COLEGIO"] || row["CENTRO"] || row["ESCUELA"] || sheetName;
            const rawGrado = row.Grado || row.Nivel || row.grado || row["GRADO"] || row["NIVEL"];
            const rawSeccion = row.Seccion || row["Sección"] || row.Grupo || row.Aula || row.seccion || row["SECCION"] || row["SECCIÓN"] || row["GRUPO"] || row["AULA"];
            const anoId = await resolveId(rawAno, currentAnos, "add_ano", refreshAnos, 'ano', filters.anoLectivoId);
            const colegioId = await resolveId(rawColegio, currentColegios, "add_colegio", refreshColegios, 'colegio', filters.colegioId);
            const gradoId = await resolveId(rawGrado, currentGrados, "add_grado", refreshGrados, 'grado', filters.gradoId);
            let seccionId = 0;
            const trimmedRawSeccion = String(rawSeccion || "").trim();
            if (trimmedRawSeccion) { seccionId = await resolveId(trimmedRawSeccion, currentSecciones, "add_seccion", refreshSecciones, 'seccion', 0); }
            if (!seccionId || seccionId === 0) seccionId = await findOrCreateItem("Unica", currentSecciones, "add_seccion", refreshSecciones, 'seccion');
            if (!anoId || !colegioId || !gradoId || !seccionId) { errors++; continue; }
            const isDuplicate = currentStudentsList.some(s => normalizeString(s.nombre) === normalizeString(nombre) && Number(s.anoLectivoId) === Number(anoId) && Number(s.gradoId) === Number(gradoId) && Number(s.seccionId) === Number(seccionId) && Number(s.colegioId) === Number(colegioId));
            if (isDuplicate) { skippedCount++; lastImportedFilter = { ...lastImportedFilter, anoLectivoId: Number(anoId), colegioId: Number(colegioId), gradoId: Number(gradoId), seccionId: Number(seccionId) }; continue; }
            let codigo = row.Codigo || row.codigo || row.ID || row.id || row["CODIGO"] || row["Código"] || "";
            if (!codigo) { const numericCodes = currentStudentsList.map(s => parseInt(s.codigo)).filter(code => !isNaN(code)); const nextCode = numericCodes.length > 0 ? Math.max(...numericCodes) + 1 : 1; codigo = nextCode.toString().padStart(4, '0'); }
            const rawSexo = (row.Sexo || row.sexo || row.Genero || row.genero || row["SEXO"] || row["Género"] || "M").toString().toUpperCase();
            const sexo = rawSexo.startsWith("F") || rawSexo === "MUJER" || rawSexo === "FEMENINO" ? "F" : "M";
            const newStudent: Student = {
              nombre: toTitleCase(String(nombre)), codigo: String(codigo).trim(), sexo, anoLectivoId: Number(anoId), gradoId: Number(gradoId), seccionId: Number(seccionId), colegioId: Number(colegioId),
            };
            const studentId = await bridge.invoke<number>("add_student", { student: newStudent });
            const studentWithId = { ...newStudent, id: studentId };
            currentStudentsList.push(studentWithId); students = [...students, studentWithId]; newlyImportedStudents.push(studentWithId);
            lastImportedFilter = { ...lastImportedFilter, anoLectivoId: Number(anoId), colegioId: Number(colegioId), gradoId: Number(gradoId), seccionId: Number(seccionId) };
          } catch (err) { console.error(`Error al procesar fila ${rowIndex}:`, row, err); errors++; }
        }
      }
      if (newlyImportedStudents.length > 0) onDataChange('estudiante', { immediate: true });
      if (importedCount > 0 || skippedCount > 0) {
        filters = lastImportedFilter;
        await bridge.emit("student-updated", { timestamp: Date.now() }); await bridge.emit("catalog-updated");
        setTimeout(async () => { await fetchData(true); }, 100);
      } else { await bridge.emit("student-updated", { timestamp: Date.now() }); await bridge.emit("catalog-updated"); await fetchData(true); }
      await bridge.emit("show-toast", { message: t('est.import.resumen', { ok: importedCount, skip: skippedCount, err: errors }), type: 'success' });
    } catch (err) {
      console.error("Error crítico en importación:", err);
      await bridge.emit("show-toast", { message: t('est.import.error', { msg: (err as any).message || t('est.import.errorFallback') }), type: 'error' });
    } finally { isImporting = false; }
  }

  /** Launches the Android camera + OCR scanner. The result arrives later via
   *  the "students:scan" event (registered in onMount), not by return value. */
  async function handleEscanear() {
    if (escaneando) return;
    escaneando = true;
    try {
      const estado = await bridge.invoke<string>("scan_students");
      if (estado === "unavailable") {
        escaneando = false;
        await bridge.emit("show-toast", { message: t('est.scan.sinCamara'), type: "warning" });
      } else if (estado !== "started") {
        // "busy": another scan is already running; don't leave the button stuck.
        escaneando = false;
      }
      // "started": the camera is open; wait for students:scan.
    } catch (err) {
      escaneando = false;
      await bridge.emit("show-toast", { message: t('est.scan.error', { msg: (err as any)?.message || '' }), type: "error" });
    }
  }

  /** Imports the names confirmed in the scan modal under one class context. */
  async function importarEscaneados(rows: {
    nombre: string; anoLectivoId: number; colegioId: number; gradoId: number; seccionId: number;
  }[]) {
    if (rows.length === 0) return;
    try {
      const fresh = await fetchData(true);
      if (!fresh) throw new Error("No se pudieron cargar los datos del sistema");
      const currentStudentsList = [...fresh.students];
      let seccionesList = await bridge.invoke<CategoryItem[]>("get_secciones");
      const refreshSecciones = async () => {
        const s = await bridge.invoke<CategoryItem[]>("get_secciones");
        secciones = s; seccionesList = s; return s;
      };

      const ctx = rows[0];
      let seccionId = ctx.seccionId;
      if (!seccionId) {
        seccionId = await findOrCreateItem("Unica", seccionesList, "add_seccion", refreshSecciones, 'seccion');
      }

      let ok = 0, skip = 0, err = 0;
      const nuevos: Student[] = [];
      for (const row of rows) {
        const nombre = toTitleCase(String(row.nombre || "").trim());
        if (!nombre) { skip++; continue; }
        const dup = currentStudentsList.some(s =>
          normalizeString(s.nombre) === normalizeString(nombre)
          && Number(s.anoLectivoId) === Number(ctx.anoLectivoId)
          && Number(s.gradoId) === Number(ctx.gradoId)
          && Number(s.seccionId) === Number(seccionId)
          && Number(s.colegioId) === Number(ctx.colegioId));
        if (dup) { skip++; continue; }
        const numericCodes = currentStudentsList.map(s => parseInt(s.codigo)).filter(c => !isNaN(c));
        const nextCode = numericCodes.length > 0 ? Math.max(...numericCodes) + 1 : 1;
        const newStudent: Student = {
          nombre,
          codigo: String(nextCode).padStart(4, '0'),
          sexo: 'M',
          anoLectivoId: Number(ctx.anoLectivoId),
          gradoId: Number(ctx.gradoId),
          seccionId: Number(seccionId),
          colegioId: Number(ctx.colegioId),
        };
        try {
          const id = await bridge.invoke<number>("add_student", { student: newStudent });
          const withId = { ...newStudent, id };
          currentStudentsList.push(withId);
          students = [...students, withId];
          nuevos.push(withId);
          ok++;
        } catch (e) {
          console.error("Error al importar estudiante escaneado:", nombre, e);
          err++;
        }
      }

      if (nuevos.length > 0) onDataChange('estudiante', { immediate: true });
      await bridge.emit("student-updated", { timestamp: Date.now() });
      await bridge.emit("catalog-updated");
      filters = {
        ...filters,
        anoLectivoId: Number(ctx.anoLectivoId),
        colegioId: Number(ctx.colegioId),
        gradoId: Number(ctx.gradoId),
        seccionId: Number(seccionId),
      };
      escanerAbierto = false;
      escanerLineas = [];
      await fetchData(true);
      await bridge.emit("show-toast", {
        message: t('est.scan.resumen', { ok: String(ok), skip: String(skip), err: String(err) }),
        type: ok > 0 ? 'success' : 'warning',
      });
    } catch (err) {
      console.error("Error importando estudiantes escaneados:", err);
      await bridge.emit("show-toast", { message: t('est.scan.error', { msg: (err as any)?.message || '' }), type: "error" });
    }
  }

  async function handleDownloadTemplate() {
    const XLSX = await import("xlsx");
    const wb = XLSX.utils.book_new();
    const headers = ['Nombre', 'Sexo', 'Año Lectivo', 'Colegio', 'Grado', 'Sección'];
    const sampleRow = ['Juan Pérez', 'M', '2026', 'San José', '1ro', 'A'];
    const ws = XLSX.utils.aoa_to_sheet([headers, sampleRow]);
    ws['!cols'] = headers.map(() => ({ wch: 20 }));
    XLSX.utils.book_append_sheet(wb, ws, 'Estudiantes');
    const out = XLSX.write(wb, { bookType: 'xlsx', type: 'array' });
    try {
      const path = await bridge.dialog.save({ filters: [{ name: "Excel", extensions: ["xlsx"] }], defaultPath: "plantilla_importacion_estudiantes.xlsx" });
      if (path) {
        await bridge.fs.writeFile(path, out);
        // Never open the file automatically: the toast offers "Open folder".
        const corte = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
        const carpeta = corte > 0 ? path.slice(0, corte) : '';
        await bridge.emit("show-toast", {
          message: t('est.plantilla.guardada', { ruta: path }),
          type: "success",
          accion: carpeta ? { label: t('rep.export.abrirCarpeta'), ruta: carpeta } : undefined,
        });
      }
    } catch {
      const blob = new Blob([out], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url; a.download = 'plantilla_importacion_estudiantes.xlsx';
      document.body.appendChild(a); a.click();
      document.body.removeChild(a); URL.revokeObjectURL(url);
      bridge.emit("show-toast", { message: t('est.import.plantillaOk', { archivo: "plantilla_importacion_estudiantes.xlsx" }), type: "success" });
    }
  }

function setFilter(campo: 'anoLectivoId' | 'colegioId' | 'gradoId' | 'seccionId' | 'sexo', valor: string | number | null) {
  const val = campo === 'sexo' ? String(valor ?? '') : Number(valor ?? 0);
  const newFilters = { ...filters, [campo]: val };
  if (campo === 'colegioId' || campo === 'anoLectivoId') { newFilters.gradoId = 0; newFilters.seccionId = 0; }
  else if (campo === 'gradoId') newFilters.seccionId = 0;
  filters = newFilters;
  // En RETIRADOS la lista la filtra el backend, así que hay que volver a
  // pedirla: `filteredStudents` no puede completar filas que no llegaron (solo
  // recorta lo recibido), y sin esto cambiar de grado mostraría —o vaciaría— la
  // lista del grado anterior. En ACTIVOS `get_students` trae todo y el filtro es
  // en cliente, así que no hace falta ninguna llamada.
  if (esRetirados) fetchData(true);
}

/** Cambia entre Activos y Retirados.
 *
 *  Al entrar a RETIRADOS el grado vuelve a "Todos" (y la sección también): el
 *  grado que estaba elegido en activos dejaría la lista acotada a ese grado sin
 *  que nadie lo haya pedido en este modo, que es justo lo contrario de "ver los
 *  retirados del colegio".
 *
 *  Al volver a ACTIVOS no se toca nada: el grado 0 lo rellena el efecto de
 *  grados con el primero de la lista (para eso lee `esRetirados`), y el de
 *  secciones encadena detrás. */
function cambiarModo(id: string) {
  modo = id as ModoEstudiantes;
  if (modo === "retirados") {
    filters = { ...filters, colegioId: 0, gradoId: 0, seccionId: 0 };
  } else {
    const activeColegio = primerColegio(colegios);
    const activeColegioId = activeColegio?.id ?? 0;
    filters = { ...filters, colegioId: filters.colegioId || activeColegioId, gradoId: filters.gradoId || 0, seccionId: filters.seccionId || 0 };
  }
  fetchData(true);
}


  $effect(() => {
    // `esRetirados` se lee de forma SÍNCRONA a propósito: al volver de RETIRADOS
    // el grado puede haber quedado en 0 ("Todos") y este efecto tiene que correr
    // de nuevo para rellenarlo con el primero de la lista, igual que en un
    // montaje. Sin esta lectura, cambiar de modo no lo despierta (sus otras
    // dependencias son colegio/año, que no cambiaron) y ACTIVOS se quedaría con
    // el desplegable en "Todos", que ahí no existe.
    void esRetirados;
    if (filters.colegioId > 0 && filters.anoLectivoId > 0) {
      fetchGrados(filters.colegioId, filters.anoLectivoId).then(loadedGrados => {
        // En RETIRADOS el grado "Todos" es una elección válida y por defecto: si
        // acá se auto-seleccionara el primero, el desplegable nunca podría
        // quedarse en "Todos" (volvería a un grado en el siguiente render) y la
        // lista dejaría de mostrar todo el colegio. Igual se trae la lista de
        // grados, que son las opciones del desplegable.
        if (!esRetirados && filters.gradoId === 0 && loadedGrados.length > 0) {
          filters = { ...filters, gradoId: loadedGrados[0].id };
        }
      });
    }
  });

  $effect(() => {
    // Misma razón que arriba: al volver a ACTIVOS hay que re-armar la sección
    // del grado con el que se entra (en retirados puede estar en 0).
    void esRetirados;
    if (filters.gradoId > 0 && filters.colegioId > 0 && filters.anoLectivoId > 0) {
      fetchSecciones(filters.gradoId, filters.colegioId, filters.anoLectivoId).then(loadedSecciones => {
        // Mismo caso que el grado: en retirados la sección arranca en "Todos".
        if (!esRetirados && filters.seccionId === 0 && loadedSecciones.length > 0) {
          filters = { ...filters, seccionId: loadedSecciones[0].id };
        }
      });
    } else secciones = [];
  });

  function handleFormChange(e: Event) {
    const target = e.target as HTMLInputElement | HTMLSelectElement;
    const { name, value } = target;
    const val = (name === 'nombre' || name === 'codigo' || name === 'sexo') ? value : Number(value);
    const newData = { ...formData, [name]: val };
    if (name === 'colegioId' || name === 'anoLectivoId') { newData.gradoId = 0; newData.seccionId = 0; }
    else if (name === 'gradoId') newData.seccionId = 0;
    formData = newData;
  }

  /**
   * Cambio de un selector del formulario de alta/edición.
   *
   * Los selectores ya no son `<select>` nativos (son `SelectMac`/`FilterSelect`),
   * así que NO hay evento `e.target`: el control entrega el valor YA elegido.
   * Se reutiliza `handleFormChange` para no duplicar sus reglas (limpiar grado
   * y sección al cambiar colegio/año, etc.): se le pasa un `target` sintético
   * con el `name` del campo y el valor.
   */
  function handleFormSelect(name: 'sexo' | 'anoLectivoId' | 'colegioId' | 'gradoId' | 'seccionId', value: number | string) {
    handleFormChange({ target: { name, value: String(value) } } as unknown as Event);
  }

  $effect(() => {
    if (!isModalOpen) { modalGrados = []; modalSecciones = []; return; }
    // El catálogo de grados es global: mostrar TODOS sin filtrar por colegio/año
    bridge.invoke<CategoryItem[]>("get_grados").then(data => {
      modalGrados = data;
      if (!formData.gradoId || !data.some(g => g.id === formData.gradoId)) {
        formData = { ...formData, gradoId: data[0]?.id ?? 0, seccionId: 0 };
      }
    });
  });

  $effect(() => {
    if (!isModalOpen) return;
    // El catálogo de secciones es global: mostrar TODAS sin filtrar por grado/colegio/año
    bridge.invoke<CategoryItem[]>("get_secciones").then(data => {
      modalSecciones = data;
      if (!formData.seccionId || !data.some(s => s.id === formData.seccionId)) {
        formData = { ...formData, seccionId: data[0]?.id ?? 0 };
      }
    });
  });

  // ── Cortes visibles del estudiante ─────────────────────────────────────
  //
  // Alumnos que llegan de otro colegio solo llevan notas en los cortes que
  // siguen abiertos. El modal permite marcarlos uno por uno; para un alumno
  // NUEVO se pregunta primero si debe aparecer solo en los abiertos o en todos
  // (incluidos los ya finalizados).

  /** Cortes finalizados de un año lectivo (nombres). */
  async function leerCortesFinalizados(anoId: number): Promise<string[]> {
    if (!anoId) return [];
    try {
      return await bridge.invoke<string[]>("get_cortes_finalizados", { anoLectivoId: Number(anoId) });
    } catch (e) {
      console.error("Error leyendo los cortes finalizados:", e);
      return [];
    }
  }

  function aplicarCortesAbiertos() {
    cortesVisibles = cortesAbiertos.map(c => c.nombre);
  }

  function aplicarCortesTodos() {
    cortesVisibles = cortes.map(c => c.nombre);
  }

  function toggleCorteVisible(nombre: string) {
    cortesVisibles = cortesVisibles.includes(nombre)
      ? cortesVisibles.filter(n => n !== nombre)
      : [...cortesVisibles, nombre];
  }

  /** Terms of the student being edited, plus the finalized ones of its year. */
  async function cargarCortesDeEdicion(codigo: string, anoId: number) {
    const [fin, vis] = await Promise.all([
      leerCortesFinalizados(anoId),
      bridge.invoke<string[]>("get_estudiante_cortes", { codigo }).catch(() => [] as string[]),
    ]);
    // Otra apertura/cierre del modal mientras viajaba la respuesta: descartar.
    if (!isModalOpen || !isEditing || formData.codigo !== codigo) return;
    cortesFinalizados = fin;
    const validos = vis.filter(n => cortes.some(c => c.nombre === n));
    cortesVisibles = validos.length > 0 ? validos : cortes.map(c => c.nombre);
  }

  /**
   * New student: if the year already has finalized terms, default the selection
   * to the OPEN ones. The modal shows the explicit question on top of this.
   * Re-runs when the year changes inside the modal.
   */
  $effect(() => {
    if (!isModalOpen || isEditing || cortes.length === 0) return;
    const anoId = formData.anoLectivoId;
    if (!anoId) return;
    void (async () => {
      const fin = await leerCortesFinalizados(anoId);
      if (!isModalOpen || isEditing || formData.anoLectivoId !== anoId) return;
      cortesFinalizados = fin;
      cortesVisibles = fin.length > 0
        ? cortes.filter(c => !fin.includes(c.nombre)).map(c => c.nombre)
        : cortes.map(c => c.nombre);
    })();
  });

  /** Persists the selected terms of one student (`[]` = every term). */
  async function guardarCortesVisibles(codigo: string) {
    if (!codigo || cortes.length === 0) return;
    const seleccion = cortes.filter(c => cortesVisibles.includes(c.nombre)).map(c => c.nombre);
    // "Todos" se guarda como lista vacía: si mañana se crea otro corte, el
    // estudiante sigue apareciendo sin tener que reconfigurarlo.
    const valor = seleccion.length === cortes.length ? [] : seleccion;
    await bridge.invoke("set_estudiante_cortes", { codigo, cortes: valor });
    onDataChange('app_settings', { immediate: true });
  }

  function openAddModal() {
    isEditing = false;
    const activeYear = anos.find(a => a.activo) || anos[0];
    const activeYearId = activeYear?.id ?? 0;
    const activeColegio = primerColegio(colegios);
    const activeColegioId = activeColegio?.id ?? 0;
    formData = {
      ...emptyStudent,
      anoLectivoId: filters.anoLectivoId || activeYearId,
      colegioId: filters.colegioId || activeColegioId,
      gradoId: filters.gradoId || 0,
      seccionId: filters.seccionId || 0,
    };
    modalGrados = []; modalSecciones = [];
    // Provisional: todos los cortes. El efecto de arriba los ajusta al año
    // elegido y, si hay cortes finalizados, deja solo los abiertos.
    cortesVisibles = cortes.map(c => c.nombre);
    cortesFinalizados = [];
    isModalOpen = true;
  }

  function openEditModal(student: Student) {
    isEditing = true;
    formData = { ...student, nombre: toTitleCase(student.nombre) };
    photoPreview = student.foto || null;
    modalGrados = []; modalSecciones = [];
    cortesVisibles = cortes.map(c => c.nombre);
    cortesFinalizados = [];
    void cargarCortesDeEdicion(student.codigo, student.anoLectivoId);
    isModalOpen = true;
  }

  async function handleSubmit(e: Event) {
    e.preventDefault();
    const esEdicion = isEditing;
    if (cortes.length > 0 && cortesVisibles.length === 0) {
      await bridge.emit("show-toast", { message: t('est.cortes.alMenosUno'), type: 'warning' });
      return;
    }
    const mensaje = esEdicion
      ? t('est.form.confirmarEditar', { nombre: toTitleCase(formData.nombre).trim() })
      : t('est.form.confirmarNuevo');
    const ok = await bridge.dialog.ask(mensaje, {
      title: esEdicion ? t('est.form.tituloEdit') : t('est.form.tituloNuevo'),
      kind: "info",
      okLabel: esEdicion ? t('est.form.okEditar') : t('est.form.okNuevo'),
      cancelLabel: t('comun.cancelar'),
    });
    if (!ok) return;
    try {
      let studentToSave = { ...formData, nombre: toTitleCase(formData.nombre).trim() };
      if (!studentToSave.codigo.trim()) {
        const numericCodes = students.map(s => parseInt(s.codigo)).filter(code => !isNaN(code));
        const nextCode = numericCodes.length > 0 ? Math.max(...numericCodes) + 1 : 1;
        studentToSave.codigo = nextCode.toString().padStart(4, '0');
      }
      if (isEditing) {
        studentToSave.foto = photoPreview || undefined;
        await bridge.invoke("update_student", { student: studentToSave });
        onDataChange('estudiante', { immediate: true });
      } else {
        const newStudentWithFoto = { ...studentToSave, foto: photoPreview || undefined };
        await bridge.invoke<number>("add_student", { student: newStudentWithFoto });
        onDataChange('estudiante', { immediate: true });
      }
      // La visibilidad por corte se guarda aparte (app_settings) ANTES de avisar
      // al resto de la app: Notas relee esa configuración al refrescar y, si el
      // aviso saliera primero, podría pintar la tabla con los cortes viejos.
      try {
        await guardarCortesVisibles(studentToSave.codigo);
      } catch (cortesErr) {
        console.error("Error saving student terms:", cortesErr);
        await bridge.emit("show-toast", { message: t('est.cortes.error', { msg: String(cortesErr) }), type: 'error' });
      }
      await bridge.emit("student-updated", { timestamp: Date.now() });
      await bridge.emit("catalog-updated", { timestamp: Date.now() });
      await bridge.emit("show-toast", {
        message: isEditing ? t('est.guardado.okEditado') : t('est.guardado.okCreado'),
        type: 'success',
      });
      formData = { ...emptyStudent };
      await fetchData(true);
      isModalOpen = false;
    } catch (error) {
      console.error("Error saving student:", error);
      await bridge.emit("show-toast", { message: t('est.guardado.error', { msg: String(error) }), type: 'error' });
    }
  }

  async function handleDelete(id: number) {
    // El mensaje ya no es de "eliminación irreversible": ahora es una baja
    // lógica, así que se dice qué se conserva y que es reversible.
    let impactMessage = t('est.retirado.confirmar');
    try {
      const impact = await bridge.invoke<{ totalNotas: number; totalAsistencias: number }>("get_student_impact", { studentId: id });
      const student = students.find(s => s.id === id);
      const studentName = student ? student.nombre : t('est.del.nombreFallback');
      impactMessage = t('est.retirado.confirmarA', { nombre: studentName });
      if (impact.totalNotas > 0 || impact.totalAsistencias > 0) {
        if (impact.totalNotas > 0) impactMessage += t('est.del.notas', { n: impact.totalNotas });
        if (impact.totalAsistencias > 0) impactMessage += t('est.del.asistencias', { n: impact.totalAsistencias });
        impactMessage += t('est.retirado.seConserva');
      }
    } catch (error) {
      console.error("Error getting student impact:", error);
    }
    studentToDeleteId = id;
    const ok = await bridge.dialog.ask(impactMessage, { title: t('est.retirado.confirmarTitulo'), kind: 'warning', okLabel: t('est.retirado.btn'), cancelLabel: t('comun.cancelar') });
    if (ok) await confirmDelete();
  }

  async function confirmDelete() {
    if (studentToDeleteId === null) return;
    isDeleting = true;
    const idToDelete = studentToDeleteId;
    try {
      await bridge.invoke("delete_student", { id: idToDelete });
      students = students.filter(s => s.id !== idToDelete);
      studentToDeleteId = null;
      await bridge.emit("show-toast", { message: t('est.retirado.ok'), type: 'success' });
      await bridge.emit("student-updated", { timestamp: Date.now() });
      // La tabla que cambia es `estudiante_retirado`: el estudiante no se tocó.
      onDataChange('estudiante_retirado', { immediate: true });
      setTimeout(() => { fetchData(true); }, 200);
    } catch (error) {
      console.error("Error retirando student:", error);
      await bridge.emit("show-toast", { message: t('est.retirado.error', { msg: String(error) }), type: 'error' });
    } finally { isDeleting = false; }
  }

  /** Vuelve a activo un estudiante retirado. Su historial sigue intacto. */
  async function handleReactivar(id: number) {
    const s = students.find(x => x.id === id);
    const ok = await bridge.dialog.ask(
      t('est.retirado.reactivarConfirmar', { nombre: s?.nombre ?? '' }),
      { title: t('est.retirado.reactivar'), kind: 'info', okLabel: t('est.retirado.reactivar'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    try {
      await bridge.invoke("reactivar_estudiante", { id });
      students = students.filter(x => x.id !== id);
      await bridge.emit("show-toast", { message: t('est.retirado.reactivadoOk', { nombre: s?.nombre ?? '' }), type: 'success' });
      await bridge.emit("student-updated", { timestamp: Date.now() });
      onDataChange('estudiante_retirado', { immediate: true });
      setTimeout(() => { fetchData(true); }, 200);
    } catch (e) {
      await bridge.emit("show-toast", { message: t('est.retirado.error', { msg: String(e) }), type: 'error' });
    }
  }

  /** Reactivación masiva: los seleccionados, o todos los del filtro. */
  async function reactivarMasivo(seleccion: boolean) {
    const ids = seleccion ? [...selectedIds] : filteredStudents.map(s => s.id!);
    if (ids.length === 0) return;
    const ok = await bridge.dialog.ask(
      t('est.retirado.reactivarLoteConfirmar', { n: ids.length }),
      { title: t('est.retirado.reactivar'), kind: 'info', okLabel: t('est.retirado.reactivar'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    reactivando = true;
    try {
      await bridge.invoke("reactivar_estudiantes_batch", { ids });
      students = students.filter(s => !ids.includes(s.id!));
      clearSelection();
      await bridge.emit("show-toast", { message: t('est.retirado.reactivadoLoteOk', { n: ids.length }), type: 'success' });
      await bridge.emit("student-updated", { timestamp: Date.now() });
      onDataChange('estudiante_retirado', { immediate: true });
      setTimeout(() => { fetchData(true); }, 200);
    } catch (e) {
      await bridge.emit("show-toast", { message: t('est.retirado.error', { msg: String(e) }), type: 'error' });
    } finally { reactivando = false; }
  }
  const reactivarSeleccionados = () => reactivarMasivo(true);
  const reactivarTodos = () => reactivarMasivo(false);

  async function handleBatchDelete() {
    const ids = filteredStudents.map(s => s.id!);
    if (ids.length === 0) return;
    const ok = await bridge.dialog.ask(t('est.del.loteConfirmar', { n: ids.length }), { title: t('est.del.loteTitulo'), kind: 'warning', okLabel: t('est.eliminar'), cancelLabel: t('comun.cancelar') });
    if (!ok) return;
    isDeleting = true;
    try {
      await bridge.invoke("delete_student_batch", { ids });
      students = students.filter(s => !ids.includes(s.id!));
      await bridge.emit("show-toast", { message: t('est.retirado.loteOk', { n: ids.length }), type: "success" });
      await bridge.emit("student-updated", { timestamp: Date.now() });
      onDataChange('estudiante_retirado', { immediate: true });
      setTimeout(() => { fetchData(true); }, 200);
    } catch (error) {
      await bridge.emit("show-toast", { message: t('est.del.loteError', { msg: String(error) }), type: "error" });
    } finally { isDeleting = false; }
  }

  function toggleSelect(id: number) {
    const next = new Set(selectedIds);
    if (next.has(id)) next.delete(id); else next.add(id);
    selectedIds = next;
  }

  function selectAllFiltered() {
    selectedIds = new Set(filteredStudents.map(s => s.id!));
    selectMode = true;
  }

  function verEstudiantesHtml() {
    if (filteredStudents.length === 0) return;
    estudiantesZoom = 1;
    const rows = filteredStudents.map((est, i) => {
      return `<tr><td>${i + 1}</td><td style="text-align:left">${est.nombre}</td><td>${est.codigo || '-'}</td><td>${est.sexo === 'F' ? 'F' : 'M'}</td></tr>`;
    }).join('');
    estudiantesHtml = `<!DOCTYPE html><html><head><meta charset="UTF-8"><style>
      body{font-family:Helvetica,Arial,sans-serif;padding:12px;color:#111827}
      .titulo{font-size:18px;font-weight:700;margin-bottom:4px}
      .sub{font-size:11px;color:#4b5563;margin-bottom:8px}
      table{border-collapse:collapse;width:100%;font-size:10px}
      th,td{border:1px solid #cbd5e1;padding:4px 6px;text-align:center}
      th{background:#e0f2fe;color:#075985;font-weight:700}
      td:nth-child(2){text-align:left}
      tbody tr:nth-child(even){background:#f8fafc}
    </style></head><body>
      <div class="titulo">Estudiantes</div>
      <div class="sub">${filteredStudents.length} estudiantes</div>
      <table><thead><tr><th>#</th><th>Nombre</th><th>Código</th><th>Sexo</th></tr></thead><tbody>${rows}</tbody></table>
    </body></html>`;
  }

  function clearSelection() {
    selectedIds = new Set();
    selectMode = false;
  }

  async function deleteSelected() {
    const ids = Array.from(selectedIds);
    if (ids.length === 0) return;
    const ok = await bridge.dialog.ask(t('est.del.selConfirmar', { n: ids.length }), { title: t('est.del.selTitulo'), kind: 'warning', okLabel: t('est.eliminar'), cancelLabel: t('comun.cancelar') });
    if (!ok) return;
    isDeletingSelected = true;
    const count = ids.length;
    try {
      await bridge.invoke("delete_student_batch", { ids });
      students = students.filter(s => !ids.includes(s.id!));
      selectedIds = new Set();
      selectMode = false;
      await bridge.emit("show-toast", { message: t('est.del.loteOk', { n: count }), type: "success" });
      await bridge.emit("student-updated", { timestamp: Date.now() });
      onDataChange('estudiante', { immediate: true });
      setTimeout(() => { fetchData(true); }, 200);
    } catch (error) {
      await bridge.emit("show-toast", { message: t('est.del.error', { msg: String(error) }), type: "error" });
    } finally { isDeletingSelected = false; }
  }

  // Refresca lista y dropdowns (grado/sección) ante cualquier cambio de catálogo, estudiante o sync
  async function refreshAll() {
    // A school-year change made elsewhere (banner/Settings) must move the
    // filters to the newly active year; other catalog edits keep the selection.
    const prevActiveAnoId = lastActiveAnoId;
    await fetchData(true);
    const activeAnoId = anos.find(a => a.activo)?.id ?? 0;
    if (activeAnoId && activeAnoId !== prevActiveAnoId) {
      filters = { ...filters, anoLectivoId: activeAnoId, gradoId: 0, seccionId: 0 };
      await fetchData(true);
    }
    if (filters.colegioId > 0 && filters.anoLectivoId > 0) {
      grados = await fetchGrados(filters.colegioId, filters.anoLectivoId);
    }
    if (filters.gradoId > 0 && filters.colegioId > 0 && filters.anoLectivoId > 0) {
      secciones = await fetchSecciones(filters.gradoId, filters.colegioId, filters.anoLectivoId);
    }
  }

  async function checkPromotionEligibility() {
    try {
      const allAnos = await bridge.invoke<CategoryItem[]>("get_anos");
      const activeAno = allAnos.find(a => a.activo);
      if (!activeAno) { showPromoteBanner = false; return; }

      const activeNum = parseInt(activeAno.nombre);
      if (isNaN(activeNum)) { showPromoteBanner = false; return; }

      const nextCandidates = allAnos
        .filter(a => a.id !== activeAno.id)
        .map(a => ({ ...a, _num: parseInt(a.nombre) }))
        .filter(a => !isNaN(a._num) && a._num > activeNum)
        .sort((a, b) => a._num - b._num);
      if (nextCandidates.length === 0) { showPromoteBanner = false; return; }

      const nextAno = nextCandidates[0];
      // La cuenta la hace el backend: con una fila por matrícula, la lista del
      // frontend no basta (excluye retirados, pero una matrícula retirada en el
      // año destino ya existe y no se vuelve a promover).
      const activeCount = await bridge.invoke<number>("get_promotion_pending", {
        fromAnoId: activeAno.id,
        toAnoId: nextAno.id,
      });

      if (activeCount > 0) {
        promoteFromAno = activeAno;
        promoteToAno = nextAno;
        promoteStudentCount = activeCount;
        showPromoteBanner = true;
      } else {
        showPromoteBanner = false;
      }
    } catch (e) {
      console.error("Error checking promotion:", e);
    }
  }

  async function handlePromoteStudents() {
    if (!promoteFromAno || !promoteToAno) return;
    const ok = await bridge.dialog.ask(
      t('est.promo.mensaje', { n: promoteStudentCount, de: promoteFromAno.nombre, a: promoteToAno.nombre }),
      { title: t('est.promo.confirmarTitulo'), kind: "info", okLabel: t('est.promo.confirmarOk'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    isPromoting = true;
    promoAccPromoted = 0;
    promoAccGraduated = 0;
    try {
      const result = await bridge.invoke<{ promoted: number; graduated: number; pendingSixthGraders: any[] }>("promote_students", {
        fromAnoId: promoteFromAno.id,
        toAnoId: promoteToAno.id,
      });
      promoAccPromoted += result.promoted;
      promoAccGraduated += result.graduated;

      // Si hay estudiantes de6to grado pendientes (múltiples colegios Secundaria)
      if (result.pendingSixthGraders && result.pendingSixthGraders.length > 0) {
        pendingSixthGraders = result.pendingSixthGraders;
        // Obtener colegios Secundaria disponibles
        secundariaColegios = await bridge.invoke<{ id: number; nombre: string; tipo: string }[]>("get_secundaria_colegios");
        if (secundariaColegios.length > 0) {
          selectedColegioId = secundariaColegios[0].id;
          showColegioPicker = true;
          isPromoting = false;
          return;
        }
      }

      let msg = t('est.promo.ok', { prom: promoAccPromoted });
      if (promoAccGraduated > 0) msg += t('est.promo.graduados', { n: promoAccGraduated });
      await bridge.emit("show-toast", { message: msg, type: "success" });
      await bridge.emit("student-updated", { timestamp: Date.now() });
      await bridge.emit("catalog-updated", { timestamp: Date.now() });
      onDataChange("estudiante", { immediate: true });
      showPromoteBanner = false;
      await fetchData(true);
    } catch (e) {
      console.error("Error promoting:", e);
      await bridge.emit("show-toast", { message: t('est.promo.error', { msg: String(e) }), type: "error" });
    } finally {
      isPromoting = false;
    }
  }

  async function handleColegioSelected() {
    if (!promoteFromAno || !promoteToAno || selectedColegioId === 0) return;
    showColegioPicker = false;
    isPromoting = true;
    let finished = false;
    try {
      // Construir el mapa de colegio origen → colegio destino para los estudiantes pendientes
      const colegioDestinoMap: Record<number, number> = {};
      for (const pg of pendingSixthGraders) {
        colegioDestinoMap[pg.colegioOrigenId] = selectedColegioId;
      }
      const result = await bridge.invoke<{ promoted: number; graduated: number; pendingSixthGraders: any[] }>("promote_students", {
        fromAnoId: promoteFromAno.id,
        toAnoId: promoteToAno.id,
        colegioDestinoMap,
      });
      promoAccPromoted += result.promoted;
      promoAccGraduated += result.graduated;

      // Si quedó alguien pendiente (el mapa no cubrió su colegio de origen),
      // se vuelve a pedir el destino en vez de darlo por graduado.
      if (result.pendingSixthGraders && result.pendingSixthGraders.length > 0) {
        pendingSixthGraders = result.pendingSixthGraders;
        showColegioPicker = true;
        return;
      }

      let msg = t('est.promo.ok', { prom: promoAccPromoted });
      if (promoAccGraduated > 0) msg += t('est.promo.graduados', { n: promoAccGraduated });
      await bridge.emit("show-toast", { message: msg, type: "success" });
      await bridge.emit("student-updated", { timestamp: Date.now() });
      await bridge.emit("catalog-updated", { timestamp: Date.now() });
      onDataChange("estudiante", { immediate: true });
      showPromoteBanner = false;
      finished = true;
      await fetchData(true);
    } catch (e) {
      console.error("Error promoting:", e);
      await bridge.emit("show-toast", { message: t('est.promo.error', { msg: String(e) }), type: "error" });
    } finally {
      isPromoting = false;
      if (finished) pendingSixthGraders = [];
    }
  }

  onMount(() => {
    fetchData();
    const checkMobile = () => { isMobile = window.innerWidth <= 768; };
    checkMobile();
    window.addEventListener('resize', checkMobile);
    const u1 = bridge.on("catalog-updated", () => refreshAll());
    const u2 = bridge.on("student-updated", () => refreshAll());
    // OCR scanner result (Android). The payload may arrive as an object or as
    // a JSON string depending on the transport, so normalise both.
    const u3 = bridge.on("students:scan", (payload: any) => {
      escaneando = false;
      let data: any = payload;
      if (typeof payload === "string") {
        try { data = JSON.parse(payload); } catch { data = { ok: false, error: payload }; }
      }
      if (!data || data.cancelled) return;
      if (!data.ok) {
        bridge.emit("show-toast", { message: t('est.scan.error', { msg: data.error || '' }), type: "error" });
        return;
      }
      escanerLineas = Array.isArray(data.lines) ? data.lines : [];
      escanerAbierto = true;
    });
    const onSync = () => refreshAll();
    window.addEventListener('schooltracker-sync', onSync);
    return () => {
      window.removeEventListener('resize', checkMobile);
      window.removeEventListener('schooltracker-sync', onSync);
      u1.then(f => f()); u2.then(f => f()); u3.then(f => f());
    };
  });
</script>

<!--
  Acciones masivas (seleccionar todo / retirar / reactivar).

  Van en el MISMO riel que los filtros, justo despues de los desplegables: en
  una fila aparte, abajo de las tarjetas de resumen, quedaban desconectadas de
  la lista a la que afectan.
-->
{#snippet accionesMasivas()}
  {#if filteredStudents.length > 0}
    <div class="est-masivas">
      {#if esRetirados}
        <!-- En retirados la unica accion masiva es reactivar. -->
        <BotonMod opts={{
          onclick: () => selectedIds.size > 0 ? reactivarSeleccionados() : reactivarTodos(),
          disabled: reactivando,
          icono: reactivando ? '⏳' : '', etiqueta: t('est.retirado.reactivar'), tono: 'verde',
          title: t('est.retirado.reactivarTodos'), compacto: true
        }} />
        <BotonMod opts={{
          onclick: clearSelection,
          icono: '', etiqueta: t('est.btn.deseleccionar'), tono: 'ambar',
          title: t('est.title.deseleccionar'), compacto: true
        }} />
      {:else if selectedIds.size > 0}
        <BotonMod opts={{
          onclick: deleteSelected, disabled: isDeletingSelected,
          icono: isDeletingSelected ? '⏳' : '', etiqueta: t('est.retirado.btn'), tono: 'ambar',
          title: t('est.title.eliminarSel'), compacto: true
        }} />
        <BotonMod opts={{
          onclick: clearSelection,
          icono: '', etiqueta: t('est.btn.deseleccionar'), tono: 'ambar',
          title: t('est.title.deseleccionar'), compacto: true
        }} />
      {:else}
        <BotonMod opts={{
          onclick: selectAllFiltered,
          icono: '', etiqueta: t('est.btn.seleccionar'), tono: 'azul',
          title: t('est.title.seleccionar'), compacto: true
        }} />
        <BotonMod opts={{
          onclick: handleBatchDelete, disabled: isDeleting,
          icono: isDeleting ? '⏳' : '', etiqueta: t('est.btn.retirarTodos'), tono: 'ambar',
          title: t('est.title.eliminarFiltro'), compacto: true
        }} />
      {/if}
    </div>
  {/if}
{/snippet}
{#snippet estBarra()}
<!--
  Desktop page header: the search field only. On the phone the search lives
  inside the filter bar (`estBusqueda`), because a title row and the action
  rail do not fit the same band.
-->
{#if !isAndroidMobile}<SearchFab bind:value={searchTerm} placeholder={t('est.buscarPh')} />{/if}
{#if isAndroidMobile}
  <!--
    ANDROID filter bar: `AndroidFilterBar`, i.e. the Asistencia structure (see
    the `.tb-*` block in `styles/utilities.css`). Everything this page used to
    hand out — the 3-column rail override, the `grid-column:1/-1` wrapper, the
    inline `width:100%` on each chip and the shrunken `.est-rail-acciones`
    chips — is now the component's job.

    Six chips do not fit one 360dp row, so the page uses the optional second
    action row instead of hiding actions behind a `⋯`.
  -->
  {#snippet estModo()}
    <!--
      Row 1: Activos / Retirados + search, on the SAME line.

      The toggle comes first so it never drifts to the middle: it decides
      where the whole page reads from — in retired mode the action row drops
      to export only and the table changes — so it is the most important
      choice in the view, not one filter among many.

      Desktop has its own copy of this control in the `{:else}` branch below,
      which never renders on Android, so the duplication is deliberate.
    -->
    <ModoToggle
      grande
      valor={modo}
      etiquetaGrupo={t('comun.modo')}
      onchange={(id) => cambiarModo(id)}
      opciones={[
        { id: "activos", etiqueta: t('est.modo.activos'), titulo: t('est.modo.activosDesc') },
        { id: "retirados", etiqueta: t('est.modo.retirados'), titulo: t('est.modo.retiradosDesc') },
      ]} />
  {/snippet}
  {#snippet estBusqueda()}
    <SearchFab bind:value={searchTerm} placeholder={t('est.buscarPhAndroid')} conMargen={false} />
  {/snippet}
  {#snippet estCeldas()}
    <!--
      Inline filter rail: the same selectors in the same order as the desktop
      bar, without the Filters modal detour (choose → Apply). Sexo is no
      longer here: it is the fixed cell (`lead`) of the action row.
    -->
    <div title={t('est.filtro.ano')} style="min-width:0">
      <FilterSelect
        value={filters.anoLectivoId}
        onChange={(v) => setFilter('anoLectivoId', Number(v))}
        options={anosOpciones} />
    </div>
    <div title={t('est.filtro.colegio')} style="min-width:0">
      <FilterSelect
        value={filters.colegioId}
        onChange={(v) => setFilter('colegioId', Number(v))}
        options={colegiosFilterOpciones} />
    </div>
    <div title={t('est.filtro.grado')} style="min-width:0">
      <FilterSelect
        value={filters.gradoId}
        onChange={(v) => setFilter('gradoId', Number(v))}
        options={gradosOpciones} />
    </div>
    <div title={t('est.filtro.seccion')} style="min-width:0">
      <FilterSelect
        value={filters.seccionId}
        onChange={(v) => setFilter('seccionId', Number(v))}
        options={seccionesOpciones} />
    </div>
    <!--
      Sexo is the LAST rail cell, right after Sección, exactly like Asistencia.
      It used to be the fixed `lead` cell of the action row, which put it on a
      row of its own below the filters.
    -->
    <div title={t('est.filtro.sexo')} style="min-width:0">
      <FilterSelect
        value={filters.sexo}
        onChange={(v) => setFilter('sexo', String(v))}
        options={[
          { id: '', nombre: t('est.todos') },
          { id: 'M', nombre: t('est.masculino') },
          { id: 'F', nombre: t('est.femenino') },
        ]} />
    </div>
  {/snippet}
  {#snippet estAcciones()}
    {#if esRetirados}
      <button class="rail-btn info" type="button" disabled={exportando}
        onclick={abrirModalExport} title={t('est.title.exportarCorto')}>
        <span class="rb-ico" aria-hidden="true">
          {#if exportando}<span class="btn-spinner"></span>{:else}{@html ICON.excel}{/if}
        </span>
        {t('est.btn.exportar')}
      </button>
      <button class="rail-btn info" type="button" disabled={filteredStudents.length === 0}
        onclick={verEstudiantesHtml} title={t('rep.btn.vistaPrevia')}>
        <span class="rb-ico" aria-hidden="true">{@html ICON.eye}</span>
        {t('rep.btn.vistaPrevia')}
      </button>
    {:else}
      <button class="rail-btn azul" type="button"
        onclick={openAddModal} title={t('est.title.agregar')}>
        <span class="rb-ico" aria-hidden="true">{@html ICON.mas}</span>
        {t('est.btn.nuevo')}
      </button>
      <button class="rail-btn verde" type="button" disabled={isImporting}
        onclick={handleImportExcel} title={t('est.title.importarExcelCorto')}>
        <span class="rb-ico" aria-hidden="true">{@html ICON.carpeta}</span>
        {isImporting ? t('est.btn.importando') : t('est.btn.importarCorto')}
      </button>
      {#if isAndroid}
        <button class="rail-btn ambar" type="button" disabled={escaneando}
          onclick={handleEscanear} title={t('est.scan.title')}>
          <span class="rb-ico" aria-hidden="true">{@html ICON.camara}</span>
          {escaneando ? t('est.scan.escaneando') : t('est.scan.btn')}
        </button>
      {/if}
      <button class="rail-btn info" type="button" disabled={exportando}
        onclick={abrirModalExport} title={t('est.title.exportarCorto')}>
        <span class="rb-ico" aria-hidden="true">
          {#if exportando}<span class="btn-spinner"></span>{:else}{@html ICON.excel}{/if}
        </span>
        {t('est.btn.exportar')}
      </button>
    {/if}
  {/snippet}
  {#snippet estAcciones2()}
    <!--
      Plantilla and Ayuda used to hide behind a `⋯` popover; they stay visible
      chips (icon + label), only on the second row so the first one does not
      have to shrink their text.
    -->
    <button class="rail-btn info" type="button" disabled={filteredStudents.length === 0}
      onclick={verEstudiantesHtml} title={t('rep.btn.vistaPrevia')}>
      <span class="rb-ico" aria-hidden="true">{@html ICON.eye}</span>
      {t('rep.btn.vistaPrevia')}
    </button>
    <button class="rail-btn violeta" type="button"
      onclick={handleDownloadTemplate} title={t('est.title.plantilla')}>
      <span class="rb-ico" aria-hidden="true">{@html ICON.plantilla}</span>
      {t('est.btn.plantilla')}
    </button>
    <button class="rail-btn ambar" type="button"
      onclick={() => showImportHelp = true} title={t('est.title.ayuda')}>
      <span class="rb-ico" aria-hidden="true">{@html ICON.ayuda}</span>
      {t('est.btn.ayuda')}
    </button>
  {/snippet}
  <AndroidFilterBar
    mode={estModo}
    search={estBusqueda}
    cells={estCeldas}
    actions={estAcciones}
    actionsSecond={esRetirados ? undefined : estAcciones2} />

{:else}
<FilterContainer {isMobile}>
    <!-- Fila unica de filtros + acciones: los desplegables van primero y las
         acciones van JUSTO DESPUES, en la misma fila (no en un encabezado
         aparte arriba). El flex-wrap deja que las acciones bajen
         a la linea siguiente si no entran, sin salirse por la derecha. -->
    <div style="display:flex;flex-wrap:wrap;gap:var(--filters-gap,0.4rem);width:100%;align-items:flex-end">
    <!-- Activos / Retirados: mismo toggle segmentado que usa AsistenciaPage.
         Va primero porque decide de dónde sale la lista. -->
    <FilterGroup label={t('comun.modo')} {isMobile}>
      <ModoToggle
        valor={modo}
        etiquetaGrupo={t('comun.modo')}
        onchange={(id) => cambiarModo(id)}
        opciones={[
          { id: "activos", etiqueta: t('est.modo.activos'), titulo: t('est.modo.activosDesc') },
          { id: "retirados", etiqueta: t('est.modo.retirados'), titulo: t('est.modo.retiradosDesc') },
        ]} />
    </FilterGroup>
    <FilterGroup label={t('est.modal.anoLectivo')} {isMobile}>
        <SelectChip
          value={filters.anoLectivoId}
          onchange={(v) => setFilter('anoLectivoId', v)}
          options={anos.map(a => ({ value: a.id, label: a.nombre, sub: a.activo ? t('est.activo') : undefined }))} />
    </FilterGroup>
    <FilterGroup label={t('est.filtro.colegio')} {isMobile}>
        <SelectChip
          value={filters.colegioId}
          onchange={(v) => setFilter('colegioId', v)}
          options={colegiosChipOpciones} />
    </FilterGroup>
    <FilterGroup label={t('est.filtro.grado')} {isMobile}>
        <SelectChip
          value={filters.gradoId}
          onchange={(v) => setFilter('gradoId', v)}
          options={gradoOpciones} />
    </FilterGroup>
    <!-- Sección + Sexo are one unit, like Asistencia: the pair moves together
         and Sexo never wraps to a row of its own. -->
    <div style="display:flex;gap:var(--filters-gap,0.4rem);align-items:flex-end;flex-wrap:nowrap;min-width:0">
      <FilterGroup label={t('est.filtro.seccion')} {isMobile}>
        <SelectChip
          value={filters.seccionId}
          onchange={(v) => setFilter('seccionId', v)}
          options={seccionOpciones} />
      </FilterGroup>
      <FilterGroup label={t('est.filtro.sexo')} {isMobile}>
        <SelectChip
          value={filters.sexo}
          onchange={(v) => setFilter('sexo', v)}
          options={[
            { value: '', label: t('est.todos') },
            { value: 'M', label: t('est.masculino') },
            { value: 'F', label: t('est.femenino') },
          ]} />
      </FilterGroup>
    </div>
    <!--
      Acciones de escritorio: van en la MISMA fila que los desplegables,
      justo despues del ultimo. Antes vivian en el encabezado de pagina
      (arriba del todo), separadas de los filtros a los que se aplican.
      En el telefono van detras del botón "Acciones" de la rama movil.
    -->
    <div class="est-acciones-fila">
      {#if esRetirados}
        <BotonMod opts={{
          onclick: abrirModalExport, disabled: exportando,
          icono: exportando ? 'spinner' : '', etiqueta: t('est.btn.exportar'), tono: 'azul',
          title: t('est.title.exportar'),
        }} />
      {:else}
        <BotonMod opts={{
          onclick: openAddModal,
          icono: '', etiqueta: t('est.btn.nuevo'), tono: 'azul',
          title: t('est.title.agregar'),
        }} />
        <BotonMod opts={{
          onclick: handleImportExcel, disabled: isImporting,
          icono: isImporting ? 'spinner' : '',
          etiqueta: t('est.btn.importar'), tono: 'verde',
          title: t('est.title.importarExcel'),
        }} />
        <BotonMod opts={{
          onclick: handleDownloadTemplate,
          icono: '', etiqueta: t('est.btn.plantilla'), tono: 'violeta',
          title: t('est.title.plantilla'),
        }} />
        <BotonMod opts={{
          onclick: abrirModalExport, disabled: exportando,
          icono: exportando ? 'spinner' : '', etiqueta: t('est.btn.exportar'), tono: 'azul',
          title: t('est.title.exportar'),
        }} />
        <BotonMod opts={{
          onclick: () => showImportHelp = true,
          icono: '', etiqueta: t('est.btn.ayuda'), tono: 'ambar',
          title: t('est.title.ayuda'),
        }} />
      {/if}
      <!-- Acciones masivas: van aqui, con los filtros, no en una fila aparte. -->
      {@render accionesMasivas()}
    </div>
    </div>
</FilterContainer>
{/if}
{/snippet}

<div class="page-container" id="estudiantes-page" style="height: 100%; min-height: 0;">
<!--
  PageLayout keeps the filter band out of the scroller (like Asistencia and
  Notas). The `#estudiantes-page` wrapper stays because its `:global()` rule
  carries the page font stack, and `overflow:auto` is mandatory because
  `.page-layout__content` ships `overflow:hidden`.
-->
<PageLayout contentStyle="overflow:auto" filters={estBarra}>

  {#if showPromoteBanner && promoteFromAno && promoteToAno}
    <div class="promo-banner" class:promo-movil={isMobile}>
      <div class="promo-body">
        <span class="promo-icon" aria-hidden="true">{@html ICON.Promotion}</span>
        <div class="promo-txt">
          <div class="promo-titulo">{t('est.promo.titulo')}</div>
          <div class="promo-sub">
            <strong>{promoteStudentCount}</strong>{t('est.promo.conteoA')}<strong>{promoteFromAno.nombre}</strong> → <strong>{promoteToAno.nombre}</strong>
          </div>
        </div>
        <div class="promo-actions">
          <button class="btn-mac" onclick={handlePromoteStudents} disabled={isPromoting} type="button">
            {isPromoting ? t('est.promo.promoviendo') : t('est.promo.promover')}
          </button>
          <button class="btn-mac-sec" onclick={() => showPromoteBanner = false} type="button">
            {t('est.promo.descartar')}
          </button>
        </div>
      </div>
    </div>
  {/if}

  <ModalBase
    abierto={showColegioPicker}
    titulo={t('est.picker.titulo')}
    subtitulo={pendingSixthGraders.length > 1
      ? t('est.picker.descPlural', { n: pendingSixthGraders.length })
      : t('est.picker.descSingular', { n: pendingSixthGraders.length })}
    ancho="440px"
    onCerrar={() => { showColegioPicker = false; pendingSixthGraders = []; }}
  >
    <div class="picker-block">
      <h5 class="picker-label">
        <span class="picker-label-ico" aria-hidden="true">{@html ICON.colegio}</span>
        {t('est.picker.afectados')}
      </h5>
      <div class="picker-list">
        {#each pendingSixthGraders as pg}
          <div class="picker-item">
            <span class="picker-item-name">{pg.nombre}</span>
            <span class="picker-item-sub">→ {pg.colegioOrigenNombre}</span>
          </div>
        {/each}
      </div>
    </div>

    <div class="picker-block">
      <h5 class="picker-label">{t('est.picker.mover')}</h5>
      <div class="picker-list">
        {#each secundariaColegios as col}
          <button type="button" class="picker-opcion" class:on={selectedColegioId === col.id} onclick={() => selectedColegioId = col.id}>
            <span class="radio" class:on={selectedColegioId === col.id}></span>
            <span class="picker-item-name">{col.nombre}</span>
          </button>
        {/each}
      </div>
    </div>

    <div class="picker-actions">
      <button type="button" class="btn-mac-sec" onclick={() => { showColegioPicker = false; pendingSixthGraders = []; }}>
        {t('comun.cancelar')}
      </button>
      <button type="button" class="btn-mac" onclick={handleColegioSelected} disabled={selectedColegioId === 0}>
        {t('est.picker.confirmar')}
      </button>
    </div>
  </ModalBase>

  {#if filteredStudents.length > 0}
    {#if isAndroidMobile}
      <!--
        Teléfono: los cuatro contadores como CHIPS, con el mismo lenguaje visual
        que los chips del encabezado de `AsistenciaPage` (pastilla, punto de
        color por dato, 11 px). Antes eran cuatro tarjetas con borde de acento
        que pesaban más que la lista; en un teléfono la lista manda.

        Van juntos, uno tras otro, y en UNA sola fila (`nowrap`): el scroll
        horizontal es solo la red de seguridad para cifras de 4 dígitos.
      -->
      <div class="est-resumen-fila">
        <div class="resumen-chips">
          <span class="rchip gen" title={t('est.resumen.totalTitle')}>
            <b>{t('est.resumen.generalCorto')}</b>{students.length}
          </span>
          <span class="rchip info" title={t('est.resumen.totalTitleFiltro')}>
            <b>{t('est.resumen.totalCorto')}</b>{stats.total}
          </span>
          <span class="rchip f" title={t('est.resumen.femTitle')}>
            <b>F</b>{stats.f}
          </span>
          <span class="rchip m" title={t('est.resumen.mascTitle')}>
            <b>M</b>{stats.m}
          </span>
        </div>
        <!--
          Selección masiva (Android): enlaces mínimos a la DERECHA de los chips,
          en la misma fila. Son la acción que se aplica a la lista que empieza
          justo abajo; si el ancho no alcanza (teléfonos muy angostos o textos
          largos) caen solos a la línea siguiente gracias al `flex-wrap`.
        -->
        <div class="est-mini">
          {#if esRetirados}
            <button class="mini-btn go" type="button" disabled={reactivando}
              onclick={() => selectedIds.size > 0 ? reactivarSeleccionados() : reactivarTodos()}>
              {t('est.retirado.reactivar')}{#if selectedIds.size > 0} ({selectedIds.size}){/if}
            </button>
          {:else if selectedIds.size > 0}
            <button class="mini-btn danger" type="button" disabled={isDeletingSelected} onclick={deleteSelected}>
              {t('est.retirado.btn')} ({selectedIds.size})
            </button>
          {:else}
            <button class="mini-btn danger" type="button" disabled={isDeleting} onclick={handleBatchDelete}>
              {t('est.btn.retirarTodos')}
            </button>
          {/if}
          {#if selectedIds.size > 0}
            <button class="mini-btn" type="button" onclick={clearSelection}>{t('est.btn.deseleccionar')}</button>
          {:else}
            <button class="mini-btn" type="button" onclick={selectAllFiltered}>{t('est.btn.seleccionar')}</button>
          {/if}
        </div>
      </div>
    {:else}
      <div class="summary-row" style="display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:0.4rem;margin:0.5rem 0;padding:0;width:100%;max-width:100%">
        <SummaryCard title={t('est.resumen.general')} value={students.length} icon={ICON.personas} accentColor="--primary-color" />
        <SummaryCard title={t('est.resumen.total')} value={stats.total} icon={ICON.personas} accentColor="--info" />
        <SummaryCard title={t('est.resumen.femenino')} value={stats.f} icon={ICON.femenino} accentColor="--sexo-f" />
        <SummaryCard title={t('est.resumen.masculino')} value={stats.m} icon={ICON.masculino} accentColor="--sexo-m" />
      </div>
    {/if}
  {/if}

  <ModalBase
    abierto={showImportHelp}
    titulo={t('est.ayuda.titulo')}
    ancho="760px"
    onCerrar={() => showImportHelp = false}
  >
    <p class="ayuda-intro">{t('est.ayuda.intro')}</p>

    <div class="ayuda-table-wrap">
      <table class="ayuda-table">
        <thead>
          <tr>
            <th>{t('cat.nombre')}</th>
            <th>{t('est.ayuda.col.ano')}</th>
            <th>{t('est.fallback.colegio')}</th>
            <th>{t('est.fallback.grado')}</th>
            <th>{t('est.fallback.seccion')}</th>
            <th>{t('est.ayuda.col.sexo')}</th>
            <th>{t('est.ayuda.col.telefono')}</th>
          </tr>
        </thead>
        <!-- Encabezados y filas de ejemplo: coinciden con las columnas REALES
             del .xlsx generado (ver handleDownloadTemplate), que no se
             traducen porque el importador las busca por ese nombre. -->
        <tbody>
          <tr><td>Juan Pérez</td><td>2026</td><td>San José</td><td>1ro</td><td>A</td><td>M</td><td class="opcional">{t('est.ayuda.opcional')}</td></tr>
          <tr><td>María Sosa</td><td>2026</td><td>San José</td><td>1ro</td><td>{t('est.ayuda.vacio')}</td><td>F</td><td class="opcional">{t('est.ayuda.opcional')}</td></tr>
        </tbody>
      </table>
    </div>

    <div class="ayuda-cols">
      <ul>
        <li><strong>{t('cat.nombre')}:</strong> {t('est.ayuda.descNombre')}</li>
        <li><strong>{t('est.ayuda.col.ano')}:</strong> {t('est.ayuda.descAno')}</li>
        <li><strong>{t('est.fallback.colegio')}:</strong> {t('est.ayuda.descColegio')}</li>
        <li><strong>{t('est.fallback.grado')}:</strong> {t('est.ayuda.descGrado')}</li>
      </ul>
      <ul>
        <li><strong>{t('est.fallback.seccion')}:</strong> {t('est.ayuda.descSeccion')}</li>
        <li><strong>{t('est.ayuda.col.sexo')}:</strong> {t('est.ayuda.descSexo')}</li>
        <li><strong>{t('est.ayuda.col.duplicados')}:</strong> {t('est.ayuda.descDuplicados')}</li>
      </ul>
    </div>

    <div class="ayuda-tip">
      <span class="ayuda-tip-ico" aria-hidden="true">{@html ICON.alerta}</span>
      <p><strong>{t('est.ayuda.consejoLabel')}</strong> {t('est.ayuda.consejo')}</p>
    </div>

    <div class="ayuda-acciones">
      <button type="button" class="btn-mac" onclick={() => showImportHelp = false}>{t('est.ayuda.entendido')}</button>
    </div>
  </ModalBase>


<div class="list-scroll">
    {#if filteredStudents.length === 0}
      <div class="empty-state">
        <span class="empty-ico" aria-hidden="true">{@html (searchTerm ? ICON.buscar : ICON.personas)}</span>
        <h4 class="empty-title">{searchTerm ? t('est.vacio.tituloSinResultados') : t('est.vacio.titulo')}</h4>
        <p class="empty-text">
          {searchTerm ? t('est.vacio.sinResultados', { q: searchTerm }) : t('est.vacio.sinFiltros')}
        </p>
        {#if searchTerm}
          <button class="btn-mac-sec" onclick={() => searchTerm = ""} type="button">{t('est.vacio.limpiar')}</button>
        {/if}
      </div>
    {:else if isAndroidMobile}
      <!--
        Teléfono: LISTA DE TARJETAS, no tabla.

        La tabla de escritorio tiene 6 columnas y en un teléfono obligaba a
        DESLIZAR EN HORIZONTAL para llegar a los botones de acción (editar /
        retirar), que quedaban fuera de la pantalla. Cada tarjeta lleva todo en
        dos líneas y las acciones siempre visibles.
      -->
      <div class="est-cards">
        {#each filteredStudents as st, index}
          {@const gradoName = allGrados.find(g => g.id === st.gradoId)?.nombre || ''}
          {@const seccionName = allSecciones.find(s => s.id === st.seccionId)?.nombre || ''}
          {@const colegioName = colegios.find(c => c.id === st.colegioId)?.nombre || ''}
          {@const marcado = selectedIds.has(st.id!)}
          <div class="est-card" class:sel={marcado}>
            <div class="est-card-fila">
              <button
                type="button"
                class="check"
                class:on={marcado}
                aria-pressed={marcado}
                aria-label={st.nombre}
                onclick={(e) => { e.stopPropagation(); toggleSelect(st.id!); }}
              >
                {#if marcado}
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" width="12" height="12" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5"/></svg>
                {/if}
              </button>
              <span class="est-idx">#{index + 1}</span>
              <span class="avatar" style="--c: {colorSexo(st.sexo)}">
                {#if st.foto}
                  <img src={st.foto} alt={st.nombre} />
                {:else}
                  {iniciales(st.nombre)}
                {/if}
              </span>
              <span class="est-nombre" style="color: {colorSexo(st.sexo)}">{st.nombre}</span>
              <span
                class="sexo-chip"
                class:f={st.sexo === 'F'}
                style="--c: {st.sexo === 'F' ? 'var(--sexo-f, #f472b6)' : 'var(--sexo-m, #60a5fa)'}"
              >{etiquetaSexo(st.sexo)}</span>
            </div>
            <div class="est-card-fila est-card-datos">
              <div class="est-card-info">
                {#if gradoName}
                  <span class="est-sub-item">
                    <span class="est-sub-ico" aria-hidden="true">{@html ICON.libro}</span>
                    {gradoName}{#if seccionName} · {seccionName}{/if}
                  </span>
                {/if}
                {#if colegioName}
                  <span class="est-sub-item">
                    <span class="est-sub-ico" aria-hidden="true">{@html ICON.colegio}</span>
                    {colegioName}
                  </span>
                {/if}
                {#if esRetirados && (st.fecha_retiro || st.motivo_retiro)}
                  {#if st.fecha_retiro}
                    <span class="est-extra-item">
                      <span class="est-extra-ico" aria-hidden="true">{@html ICON.calendario}</span>
                      {t('est.retirado.fecha')} {fmtFecha(st.fecha_retiro)}
                    </span>
                  {/if}
                  {#if st.motivo_retiro}
                    <span class="est-extra-item">
                      <span class="est-extra-ico" aria-hidden="true">{@html ICON.mensaje}</span>
                      {st.motivo_retiro}
                    </span>
                  {/if}
                {/if}
              </div>
              <div class="acc-cell">
                <button
                  type="button"
                  class="icon-btn"
                  title={t('est.card.editar')}
                  aria-label={t('est.card.editar')}
                  onclick={() => { openMenuStudentId = null; openEditModal(st); }}
                >
                  <span aria-hidden="true">{@html ICON.lapiz}</span>
                </button>
                {#if esRetirados}
                  <button
                    type="button"
                    class="icon-btn ok"
                    title={t('est.retirado.reactivar')}
                    aria-label={t('est.retirado.reactivar')}
                    onclick={() => { openMenuStudentId = null; handleReactivar(st.id!); }}
                  >
                    <span aria-hidden="true">{@html ICON.reactivar}</span>
                  </button>
                {:else}
                  <button
                    type="button"
                    class="icon-btn danger"
                    title={t('est.card.retirar')}
                    aria-label={t('est.card.retirar')}
                    onclick={() => { openMenuStudentId = null; handleDelete(st.id!); }}
                  >
                    <span aria-hidden="true">{@html ICON.borrar}</span>
                  </button>
                {/if}
              </div>
            </div>
          </div>
        {/each}
      </div>
    {:else}
      <div class="est-table-wrap">
        <table class="est-table">
          <thead>
            <tr>
              <th class="col-sel" aria-hidden="true"></th>
              <th class="col-est">{t('est.modal.nombrePh')}</th>
              <th class="col-grado">{t('est.modal.grado')}</th>
              <th class="col-colegio">{t('est.modal.colegio')}</th>
              <th class="col-sexo">{t('est.filtro.sexo').replace(/:\s*$/, '')}</th>
              <th class="col-acc" aria-hidden="true"></th>
            </tr>
          </thead>
          <tbody>
            {#each filteredStudents as st, index}
              {@const gradoName = allGrados.find(g => g.id === st.gradoId)?.nombre || ''}
              {@const seccionName = allSecciones.find(s => s.id === st.seccionId)?.nombre || ''}
              {@const colegioName = colegios.find(c => c.id === st.colegioId)?.nombre || ''}
              {@const marcado = selectedIds.has(st.id!)}
              <tr class:sel={marcado}>
                <td class="col-sel">
                  <button
                    type="button"
                    class="check"
                    class:on={marcado}
                    aria-pressed={marcado}
                    aria-label={st.nombre}
                    onclick={(e) => { e.stopPropagation(); toggleSelect(st.id!); }}
                  >
                    {#if marcado}
                      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" width="12" height="12" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5"/></svg>
                    {/if}
                  </button>
                </td>
                <td class="col-est">
                  <div class="est-celda">
                    <span class="avatar" style="--c: {colorSexo(st.sexo)}">
                      {#if st.foto}
                        <img src={st.foto} alt={st.nombre} />
                      {:else}
                        {iniciales(st.nombre)}
                      {/if}
                    </span>
                    <span class="est-idx">#{index + 1}</span>
                    <span class="est-nombre" style="color: {colorSexo(st.sexo)}">{st.nombre}</span>
                  </div>
                  <!-- Grado y colegio en una línea auxiliar: en el teléfono las
                       columnas de grado y colegio se ocultan y queda esto. -->
                  <div class="est-sub">
                    {#if gradoName}
                      <span class="est-sub-item">
                        <span class="est-sub-ico" aria-hidden="true">{@html ICON.libro}</span>
                        {gradoName}{#if seccionName} · {seccionName}{/if}
                      </span>
                    {/if}
                    {#if colegioName}
                      <span class="est-sub-item">
                        <span class="est-sub-ico" aria-hidden="true">{@html ICON.colegio}</span>
                        {colegioName}
                      </span>
                    {/if}
                  </div>
                  <!-- Solo en la lista de RETIRADOS: cuándo se retiró y por qué.
                       Son opcionales, así que solo aparecen si hay dato. -->
                  {#if esRetirados && (st.fecha_retiro || st.motivo_retiro)}
                    <div class="est-extra">
                      {#if st.fecha_retiro}
                        <span class="est-extra-item">
                          <span class="est-extra-ico" aria-hidden="true">{@html ICON.calendario}</span>
                          {t('est.retirado.fecha')} {fmtFecha(st.fecha_retiro)}
                        </span>
                      {/if}
                      {#if st.motivo_retiro}
                        <span class="est-extra-item">
                          <span class="est-extra-ico" aria-hidden="true">{@html ICON.mensaje}</span>
                          {st.motivo_retiro}
                        </span>
                      {/if}
                    </div>
                  {/if}
                </td>
                <td class="col-grado">
                  {#if gradoName}
                    <span class="celda-ico">
                      <span class="celda-ico-svg" aria-hidden="true">{@html ICON.libro}</span>
                      {gradoName}{#if seccionName} · {seccionName}{/if}
                    </span>
                  {:else}
                    <span class="celda-vacia">—</span>
                  {/if}
                </td>
                <td class="col-colegio">
                  {#if colegioName}
                    <span class="celda-ico">
                      <span class="celda-ico-svg" aria-hidden="true">{@html ICON.colegio}</span>
                      {colegioName}
                    </span>
                  {:else}
                    <span class="celda-vacia">—</span>
                  {/if}
                </td>
                <td class="col-sexo">
                  <span
                    class="sexo-chip"
                    class:f={st.sexo === 'F'}
                    style="--c: {st.sexo === 'F' ? 'var(--sexo-f, #f472b6)' : 'var(--sexo-m, #60a5fa)'}"
                  >{etiquetaSexo(st.sexo)}</span>
                </td>
                <td class="col-acc">
                  <div class="acc-cell">
                    <button
                      type="button"
                      class="icon-btn"
                      title={t('est.card.editar')}
                      aria-label={t('est.card.editar')}
                      onclick={() => { openMenuStudentId = null; openEditModal(st); }}
                    >
                      <span aria-hidden="true">{@html ICON.lapiz}</span>
                    </button>
                    <!-- En la lista de RETIRADOS el botón no es "eliminar" sino
                         "reactivar": el estudiante vuelve a estar activo con su
                         historial intacto. -->
                    {#if esRetirados}
                      <button
                        type="button"
                        class="icon-btn ok"
                        title={t('est.retirado.reactivar')}
                        aria-label={t('est.retirado.reactivar')}
                        onclick={() => { openMenuStudentId = null; handleReactivar(st.id!); }}
                      >
                        <span aria-hidden="true">{@html ICON.reactivar}</span>
                      </button>
                    {:else}
                      <button
                        type="button"
                        class="icon-btn danger"
                        title={t('est.card.retirar')}
                        aria-label={t('est.card.retirar')}
                        onclick={() => { openMenuStudentId = null; handleDelete(st.id!); }}
                      >
                        <span aria-hidden="true">{@html ICON.borrar}</span>
                      </button>
                    {/if}
                  </div>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

<!-- Modal: Add/Edit Student -->
  <ModalBase
    abierto={isModalOpen}
    titulo={isEditing ? t('est.modal.editar') : t('est.modal.registrar')}
    ancho="520px"
    onCerrar={() => isModalOpen = false}
  >
    <form onsubmit={handleSubmit} class="est-form">
      <div class="foto-zona">
        <button type="button" class="foto-btn" onclick={openCamera} title={t('est.modal.foto')}>
          {#if photoPreview}
            <img src={photoPreview} alt={t('est.modal.fotoAlt')} />
          {:else}
            <span class="foto-ico" aria-hidden="true">{@html ICON.camara}</span>
            <span class="foto-txt">{t('est.modal.foto')}</span>
          {/if}
        </button>
        {#if photoPreview}
          <button type="button" class="foto-quitar" onclick={clearPhoto}>{t('est.modal.quitarFoto')}</button>
        {/if}
      </div>

      <input type="file" accept="image/*" capture="environment" onchange={handleFileChange} style="display: none;" bind:this={fileInputEl} />

      <div class="campo campo-ancho">
        <input
          class="campo-input"
          name="nombre"
          placeholder={t('est.modal.nombrePh')}
          value={formData.nombre}
          oninput={(e) => { const nodo = e.target as HTMLInputElement; const start = nodo.selectionStart; const transformed = toTitleCase(nodo.value); if (transformed !== nodo.value) { nodo.value = transformed; nodo.setSelectionRange?.(start, start); } formData = { ...formData, nombre: transformed }; }}
          required
        />
      </div>

      <div class="campo">
        <input
          class="campo-input"
          name="codigo"
          placeholder={t('est.modal.codigoPh')}
          value={formData.codigo}
          disabled
        />
      </div>

      <div class="campo">
        <FilterSelect
          value={formData.sexo}
          onChange={(v) => handleFormSelect('sexo', String(v))}
          options={[
            { id: 'M', nombre: t('est.masculino') },
            { id: 'F', nombre: t('est.femenino') },
          ]} />
      </div>

      <div class="campo">
        <span class="campo-label">{t('est.modal.anoLectivo')}</span>
        <FilterSelect
          value={formData.anoLectivoId}
          onChange={(v) => handleFormSelect('anoLectivoId', Number(v))}
          options={anos} />
      </div>

      <div class="campo">
        <span class="campo-label">{t('est.modal.colegio')}</span>
        <FilterSelect
          value={formData.colegioId}
          onChange={(v) => handleFormSelect('colegioId', Number(v))}
          options={colegios} />
      </div>

      <div class="campo">
        <span class="campo-label">{t('est.modal.grado')}</span>
        <FilterSelect
          value={formData.gradoId}
          onChange={(v) => handleFormSelect('gradoId', Number(v))}
          placeholder=""
          options={modalGrados.map(g => ({ id: g.id, nombre: g.nombre }))} />
      </div>

      <div class="campo">
        <span class="campo-label">{t('est.modal.seccion')}</span>
        <FilterSelect
          value={formData.seccionId}
          onChange={(v) => handleFormSelect('seccionId', Number(v))}
          placeholder=""
          options={modalSecciones.map(s => ({ id: s.id, nombre: s.nombre }))} />
      </div>

      {#if cortes.length > 0}
        <div class="campo-ancho cortes-bloque">
          <span class="campo-label">{t('est.cortes.label')}</span>
          <p class="cortes-ayuda">{t('est.cortes.ayuda')}</p>

          {#if cortesFinalizados.length > 0}
            <div class="cortes-pregunta">
              <span class="cortes-pregunta-txt">
                {isEditing ? t('est.cortes.avisoFinalizados') : t('est.cortes.pregunta')}
              </span>
              {#if !isEditing}
                <!-- La pregunta del alta: dos atajos que fijan los chips de abajo. -->
                <div class="cortes-opciones">
                  <button
                    type="button"
                    class="corte-opcion"
                    class:on={coincideAbiertos}
                    onclick={aplicarCortesAbiertos}
                    aria-pressed={coincideAbiertos}
                  >{t('est.cortes.soloAbiertos')}</button>
                  <button
                    type="button"
                    class="corte-opcion"
                    class:on={coincideTodos}
                    onclick={aplicarCortesTodos}
                    aria-pressed={coincideTodos}
                  >{t('est.cortes.todos')}</button>
                </div>
              {/if}
            </div>
          {/if}

          <div class="cortes-chips">
            {#each cortes as c (c.id)}
              {@const sel = cortesVisibles.includes(c.nombre)}
              {@const fin = cortesFinalizados.includes(c.nombre)}
              <button
                type="button"
                class="corte-chip"
                class:on={sel}
                class:cerrado={fin}
                aria-pressed={sel}
                onclick={() => toggleCorteVisible(c.nombre)}
                title={fin ? t('est.cortes.chipFinalizadoTitle', { corte: c.nombre }) : c.nombre}
              >
                <span class="corte-chip-dot" aria-hidden="true"></span>
                <span class="corte-chip-nombre">{c.nombre}</span>
                {#if fin}<span class="corte-chip-tag">{t('est.cortes.finalizado')}</span>{/if}
              </button>
            {/each}
          </div>
        </div>
      {/if}

      <div class="form-acciones">
        <button type="button" class="btn-mac-sec" onclick={() => isModalOpen = false}>{t('comun.cancelar')}</button>
        <button type="submit" class="btn-mac">{t('comun.guardar')}</button>
      </div>
    </form>
  </ModalBase>

<!-- Modal: Importar estudiantes desde una foto (cámara + OCR, Android) -->
<EscanerEstudiantesModal
  abierto={escanerAbierto}
  lineas={escanerLineas}
  {anos}
  {colegios}
  {grados}
  {secciones}
  anoInicial={filters.anoLectivoId}
  colegioInicial={filters.colegioId}
  gradoInicial={filters.gradoId}
  seccionInicial={filters.seccionId}
  onCerrar={() => { escanerAbierto = false; }}
  onImportar={importarEscaneados}
/>

<!-- Modal: Exportar estudiantes a Excel (un libro por colegio) -->
  <ModalBase
    abierto={showExportModal}
    titulo={t('est.export.titulo')}
    subtitulo={t('est.export.sub')}
    ancho="620px"
    onCerrar={() => { if (!exportando) showExportModal = false; }}
  >
    <!-- 1 · Año lectivo. Pastillas en vez de desplegable: el desplegable
         marcaba el año con un "✓ (Activo)" heredado de los filtros, que acá
         sobra — en este modal el año activo solo se resalta como etiqueta. -->
    <section class="exp-sec">
      <h4 class="exp-sec-titulo">{t('est.export.ano')}</h4>
      <div class="exp-anos">
        {#each anos as a (a.id)}
          <button
            type="button"
            class="exp-ano"
            class:on={exportAno === a.id}
            disabled={exportando}
            aria-pressed={exportAno === a.id}
            onclick={() => { exportAno = a.id; }}
          >
            <span class="exp-ano-nombre">{a.nombre}</span>
            {#if a.activo}<span class="exp-ano-tag">{t('est.activo')}</span>{/if}
          </button>
        {/each}
      </div>
    </section>

    <!-- 2 · Colegios. La lista muestra TODOS los colegios del año y cada uno se
         enciende o apaga con su switch; el contador del encabezado dice cuántos
         van, así que no hacen falta los chips "Todos / Todos marcados". -->
    <section class="exp-sec">
      <div class="exp-sec-head">
        <h4 class="exp-sec-titulo">{t('est.export.colegios')}</h4>
        <span class="exp-sec-meta">{exportColegioIds.length} / {colegios.length}</span>
      </div>

      <button
        type="button"
        class="exp-todos"
        class:on={exportTodosMarcados}
        role="switch"
        aria-checked={exportTodosMarcados}
        disabled={exportando || colegios.length === 0}
        onclick={toggleExportTodos}
      >
        <span class="mswitch" class:on={exportTodosMarcados} aria-hidden="true">
          <span class="mswitch-knob"></span>
        </span>
        <span class="exp-todos-txt">{t('est.export.seleccionarTodos')}</span>
      </button>

      <div class="exp-lista">
        {#each exportResumen as r (r.colegio.id)}
          {@const marcado = exportColegioIds.includes(r.colegio.id)}
          <button
            type="button"
            class="exp-item"
            class:on={marcado}
            onclick={() => toggleExportColegio(r.colegio.id)}
            disabled={exportando}
            aria-pressed={marcado}
            title={marcado ? t('est.export.quitar') : t('est.export.anadir')}
          >
            <span class="mswitch" class:on={marcado} aria-hidden="true">
              <span class="mswitch-knob"></span>
            </span>
            <span class="exp-item-name">{r.colegio.nombre}</span>
            <span class="exp-item-sub">
              {r.estudiantes === 0
                ? t('est.export.sinEstudiantes')
                : (r.grados === 1 ? t('est.export.resumenUno', { n: r.estudiantes, g: r.grados }) : t('est.export.resumenN', { n: r.estudiantes, g: r.grados }))}
            </span>
          </button>
        {/each}
      </div>
    </section>

    <!-- 3 · Detalle del libro -->
    <div class="exp-switch-row">
      <button
        type="button"
        class="mswitch"
        class:on={exportIncluirGradosVacios}
        role="switch"
        aria-checked={exportIncluirGradosVacios}
        aria-label={t('est.export.incluirVacios')}
        disabled={exportando}
        onclick={() => exportIncluirGradosVacios = !exportIncluirGradosVacios}
      >
        <span class="mswitch-knob"></span>
      </button>
      <span class="exp-switch-txt">
        <span class="exp-switch-label">{t('est.export.incluirVacios')}</span>
        <span class="exp-switch-sub">{exportIncluirGradosVacios ? t('est.export.vaciosOn') : t('est.export.vaciosOff')}</span>
      </span>
    </div>

    <div class="exp-resumen">
      <span class="exp-resumen-ico" aria-hidden="true">{@html ICON.carpeta}</span>
      <div class="exp-resumen-txt">
        {#if exportArchivos === 0}
          <strong class="exp-resumen-alerta">{t('est.export.nadaQueExportar')}</strong>
        {:else}
          {t('est.export.resumenFinal', {
            n: exportArchivos,
            m: exportTotal,
            ano: anos.find(a => a.id === exportAno)?.nombre || '—',
          })}
        {/if}
        {#if isAndroid}
          <span class="exp-resumen-sub">{t('est.export.guardarAndroid')}</span>
        {:else if exportUltimaCarpeta}
          <span class="exp-resumen-sub">{t('est.export.ultimaCarpeta', { p: exportUltimaCarpeta })}</span>
        {/if}
      </div>
    </div>

    <div class="exp-acciones">
      <button type="button" class="btn-mac-sec" onclick={() => showExportModal = false} disabled={exportando}>{t('comun.cancelar')}</button>
      <button type="button" class="btn-mac" onclick={exportarEstudiantesExcel} disabled={exportando || exportTotal === 0}
        style="display:inline-flex;align-items:center;gap:0.45rem;">
        {#if exportando}<span class="btn-spinner"></span>{/if}
        {t('est.export.exportarExcel')}
      </button>
    </div>
  </ModalBase>
</PageLayout>
</div>

{#if estudiantesHtml}
  <div class="modal-overlay" use:portalToBody onpointerdown={(e) => { if (e.target === e.currentTarget) estudiantesHtml = null; }} role="presentation">
    <div class="modal-content" style="max-width:900px;width:100%;height:90dvh;display:flex;flex-direction:column;overflow:hidden">
      <div class="est-html-head" style="padding:15px 20px;border-bottom:1px solid var(--border);display:flex;justify-content:space-between;align-items:center;background-color:var(--bg-tertiary);gap:10px;flex-wrap:wrap;flex-shrink:0">
        <span style="font-size:16px;font-weight:600;color:var(--text-primary)">{t('est.vpre.titulo')}</span>
        <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
          <button onclick={() => estudiantesZoom = Math.max(0.5, +(estudiantesZoom - 0.1).toFixed(2))} style="padding:6px 10px;background-color:var(--bg-tertiary);color:var(--text-primary);border:1px solid var(--border);border-radius:var(--radius-sm);cursor:pointer;font-weight:600">-</button>
          <span style="min-width:52px;text-align:center;font-size:0.85rem;color:var(--text-secondary)">{Math.round(estudiantesZoom * 100)}%</span>
          <button onclick={() => estudiantesZoom = Math.min(2, +(estudiantesZoom + 0.1).toFixed(2))} style="padding:6px 10px;background-color:var(--bg-tertiary);color:var(--text-primary);border:1px solid var(--border);border-radius:var(--radius-sm);cursor:pointer;font-weight:600">+</button>
          <button onclick={() => estudiantesZoom = 1} style="padding:6px 10px;background-color:var(--bg-tertiary);color:var(--text-primary);border:1px solid var(--border);border-radius:var(--radius-sm);cursor:pointer;font-weight:600">100%</button>
          <button onclick={() => estudiantesHtml = null} style="padding:8px 16px;background-color:var(--bg-tertiary);color:var(--text-primary);border:1px solid var(--border);border-radius:var(--radius-sm);cursor:pointer;font-weight:600">{t('comun.cerrar')}</button>
        </div>
      </div>
      <div class="scrollbar-compact" style="flex:1;min-height:0;overflow:auto;display:flex;justify-content:center;padding:12px;background:var(--bg-tertiary)">
        <iframe srcdoc={estudiantesHtml} style="width:100%;height:100%;border:none;transform:scale({estudiantesZoom});transform-origin:top center" title={t('est.vpre.iframeTitulo')} />
      </div>
    </div>
  </div>
{/if}

<style>
  /* ==================================================================
     Estudiantes · estética macOS

     Todo el color sale de los tokens del design system. Las clases que
     ya existen en App.css (`.category-card`, `.modal-content`…) no se
     tocan: acá solo se define lo propio de la página.
     ================================================================== */

  :global(#estudiantes-page) {
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
    color: var(--text-primary);
  }

  /* ---------- Encabezado de página ---------- */
  .est-header {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 1rem;
    flex-wrap: wrap;
    margin-bottom: 0.9rem;
  }

  .est-title {
    margin: 0;
    font-size: 21px;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
  }

  .est-sub {
    margin: 0.15rem 0 0;
    font-size: 0.8rem;
    color: var(--text-secondary);
  }

  /* Acciones de escritorio: van en la barra de filtros, justo despues de los
     desplegables (no en un encabezado aparte). `flex:0 0 auto` para que la
     fila no las encoja: si cedieran espacio, el texto de los botones se
     cortaria en vez de bajar enteros a la linea siguiente. */
  .est-acciones-fila {
    display: flex;
    align-items: stretch;
    gap: var(--actions-gap, 0.35rem);
    flex: 0 0 auto;
    flex-wrap: nowrap;
  }

  /* ---------- Botones ---------- */
  .btn-mac {
    padding: 0.5rem 1.1rem;
    font-family: inherit;
    font-size: 0.85rem;
    font-weight: 600;
    border-radius: var(--radius-sm);
    border: 1px solid transparent;
    background: var(--primary-color);
    color: #fff;
    cursor: pointer;
    transition: background 0.13s ease, box-shadow 0.13s ease, transform 0.13s ease;
  }

  .btn-mac:hover:not(:disabled) { background: var(--primary-hover); }
  .btn-mac:active:not(:disabled) { transform: translateY(1px); }
  .btn-mac:disabled { opacity: 0.5; cursor: default; }

  .btn-mac-sec {
    padding: 0.5rem 1rem;
    font-family: inherit;
    font-size: 0.85rem;
    font-weight: 600;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease;
  }

  .btn-mac-sec:hover:not(:disabled) {
    background: var(--bg-hover);
    border-color: var(--border-hover);
  }

  .btn-mac-sec:disabled { opacity: 0.5; cursor: default; }

  /* ---------- Aviso de promoción ---------- */
  .promo-banner {
    margin-top: 0.75rem;
    padding: 0.8rem 1rem;
    border: 1px solid color-mix(in srgb, var(--primary-color) 28%, transparent);
    border-radius: var(--radius-lg);
    background: color-mix(in srgb, var(--primary-color) 10%, var(--card-bg));
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow-sm);
  }

  .promo-movil { margin-left: 0.25rem; margin-right: 0.25rem; }

  .promo-body {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    flex-wrap: wrap;
  }

  .promo-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    color: var(--primary-color);
    background: color-mix(in srgb, var(--primary-color) 16%, transparent);
  }

  .promo-txt { flex: 1 1 220px; min-width: 0; }

  .promo-titulo {
    font-weight: 700;
    font-size: 0.9rem;
    color: var(--text-primary);
  }

  .promo-sub {
    color: var(--text-secondary);
    font-size: 0.8rem;
    margin-top: 2px;
  }

  .promo-actions {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }

  /* ---------- Resumen (4 contadores) ---------- */
  .summary-row {
    display: flex;
    gap: 0.5rem;
    margin-top: 0.8rem;
    padding-top: 0.8rem;
    border-top: 1px solid var(--border);
    width: 100%;
  }

  .stat-tile {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    text-align: center;
    min-height: 50px;
    padding: 0.5rem 0.3rem;
    border: 1px solid var(--card-border);
    border-left: 3px solid var(--c, var(--primary-color));
    border-radius: var(--radius);
    background: var(--card-bg);
  }

  .stat-label {
    font-size: 0.65rem;
    color: var(--text-muted);
    text-transform: uppercase;
    font-weight: 700;
    letter-spacing: 0.03em;
    margin-bottom: 2px;
    white-space: nowrap;
  }

  .stat-value {
    font-size: 1.1rem;
    font-weight: 700;
    line-height: 1;
  }

  /* ---------- Resumen en chips (Android) ----------
     Mismo lenguaje que `.asis-badge` de AsistenciaPage: pastilla de 999px,
     11 px, borde de 1px y color del dato con `color-mix` al 14/34 %. Juntos,
     uno tras otro, en una sola fila. */
  /* ---------- Resumen en chips + selección masiva (Android) ----------
     Los chips van a la IZQUIERDA y los enlaces de selección a la DERECHA, en la
     MISMA fila: ambos hablan de la lista que empieza justo abajo y así ocupan
     una sola línea en vez de dos. */
  .est-resumen-fila {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    flex-wrap: wrap;
    margin: 0 0 0.45rem;
  }
  .resumen-chips {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    flex: 0 1 auto;
    min-width: 0;
    flex-wrap: nowrap;
    overflow-x: auto;
    margin: 0;
    padding-bottom: 1px;
    scrollbar-width: none;
    -ms-overflow-style: none;
  }
  .resumen-chips::-webkit-scrollbar { display: none; }
  .rchip {
    display: inline-flex;
    align-items: center;
    gap: 0.26rem;
    flex: 0 0 auto;
    padding: 0.22rem 0.55rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
    font-size: 11px;
    font-weight: 600;
    line-height: 1.4;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .rchip b {
    font-size: 0.6rem;
    font-weight: 700;
    letter-spacing: 0.02em;
    text-transform: uppercase;
    opacity: 0.72;
  }
  .rchip.gen { color: var(--primary-color); background: color-mix(in srgb, var(--primary-color) 14%, transparent); border-color: color-mix(in srgb, var(--primary-color) 34%, transparent); }
  .rchip.info { color: var(--info); background: color-mix(in srgb, var(--info) 14%, transparent); border-color: color-mix(in srgb, var(--info) 34%, transparent); }
  .rchip.f { color: var(--sexo-f, #f472b6); background: color-mix(in srgb, var(--sexo-f, #f472b6) 14%, transparent); border-color: color-mix(in srgb, var(--sexo-f, #f472b6) 34%, transparent); }
  .rchip.m { color: var(--sexo-m, #60a5fa); background: color-mix(in srgb, var(--sexo-m, #60a5fa) 14%, transparent); border-color: color-mix(in srgb, var(--sexo-m, #60a5fa) 34%, transparent); }

  /* The Android action chips are no longer styled here: they are `.rail-btn`
     cells of `AndroidFilterBar`'s action row (see the `.tb-*` block in
     `styles/utilities.css`), shared with Asistencia and Notas. */

  /* ---------- Selección masiva (Android) ----------
     Enlaces mínimos alineados a la derecha de los chips. Nunca se encogen: si no
     entran, bajan a la línea siguiente (flex-wrap del contenedor). */
  .est-mini {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    flex: 0 0 auto;
    margin-left: auto;
  }
  .mini-btn {
    height: 26px;
    padding: 0 0.55rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: transparent;
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.68rem;
    font-weight: 600;
    line-height: 1;
    cursor: pointer;
    white-space: nowrap;
    transition: color 0.12s ease, border-color 0.12s ease, background 0.12s ease;
  }
  .mini-btn:hover:not(:disabled) { color: var(--text-primary); border-color: var(--border-hover); background: var(--bg-hover); }
  .mini-btn:disabled { opacity: 0.45; cursor: default; }
  .mini-btn.danger { color: var(--danger); border-color: color-mix(in srgb, var(--danger) 30%, transparent); }
  .mini-btn.danger:hover:not(:disabled) { background: color-mix(in srgb, var(--danger) 10%, transparent); border-color: color-mix(in srgb, var(--danger) 46%, transparent); }
  .mini-btn.go { color: var(--success); border-color: color-mix(in srgb, var(--success) 30%, transparent); }
  .mini-btn.go:hover:not(:disabled) { background: color-mix(in srgb, var(--success) 10%, transparent); border-color: color-mix(in srgb, var(--success) 46%, transparent); }

  /* ---------- Estado vacío ---------- */
  .empty-state {
    text-align: center;
    padding: 4rem 2rem;
    border: 2px dashed var(--border);
    border-radius: var(--radius-lg);
    width: 100%;
    box-sizing: border-box;
  }

  .empty-ico {
    display: inline-flex;
    color: var(--text-muted);
    margin-bottom: 1rem;
  }

  .empty-ico :global(svg) { width: 34px; height: 34px; }

  .empty-title {
    margin: 0 0 0.5rem;
    font-size: 1rem;
    font-weight: 700;
    color: var(--text-primary);
  }

  .empty-text {
    margin: 0 auto;
    max-width: 400px;
    font-size: 0.85rem;
    color: var(--text-secondary);
  }

  .empty-state .btn-mac-sec { margin-top: 1.25rem; }

  /* ---------- Tabla de estudiantes ---------- */
  .list-scroll {
    flex: 1;
    overflow-y: auto;
    overflow-x: hidden;
    min-height: 0;
    min-width: 0;
    width: 100%;
    box-sizing: border-box;
  }

  .est-table-wrap {
    width: 100%;
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    overflow-x: auto;
    overflow-y: hidden;
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow);
  }

  .est-table {
    width: 100%;
    border-collapse: collapse;
    border-spacing: 0;
  }

  .est-table thead th {
    text-align: left;
    padding: 0.55rem 0.75rem;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.03em;
    text-transform: uppercase;
    color: var(--text-muted);
    background: var(--bg-secondary);
    border-bottom: 1px solid var(--border);
    white-space: nowrap;
  }

  .est-table tbody td {
    padding: 0.45rem 0.75rem;
    border-bottom: 1px solid var(--border-light);
    color: var(--text-primary);
    vertical-align: middle;
    font-size: 0.84rem;
  }

  .est-table tbody tr:nth-child(even) { background: var(--table-row-even); }
  .est-table tbody tr:nth-child(odd) { background: var(--table-row-odd); }
  .est-table tbody tr:hover { background: var(--bg-hover); }
  .est-table tbody tr.sel { background: color-mix(in srgb, var(--primary-color) 12%, transparent); }
  .est-table tbody tr:last-child td { border-bottom: none; }

  .col-sel { width: 38px; }
  .col-acc { width: 76px; text-align: right; }
  .col-sexo { width: 110px; }
  .col-grado { width: 150px; }
  .col-colegio { width: 190px; }

  /* Casilla de selección */
  .check {
    width: 18px;
    height: 18px;
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: 5px;
    border: 1.5px solid var(--border-hover);
    background: transparent;
    color: #fff;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease;
  }

  .check:hover { border-color: var(--primary-color); }

  .check.on {
    background: var(--primary-color);
    border-color: var(--primary-color);
  }

  /* Avatar con iniciales */
  .avatar {
    width: 34px;
    height: 34px;
    flex-shrink: 0;
    border-radius: 50%;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    font-size: 0.78rem;
    font-weight: 700;
    letter-spacing: 0.02em;
    color: var(--c, var(--text-secondary));
    background: color-mix(in srgb, var(--c, var(--text-muted)) 16%, transparent);
    border: 1px solid color-mix(in srgb, var(--c, var(--text-muted)) 32%, transparent);
    overflow: hidden;
  }

  .avatar img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .est-celda {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-width: 0;
  }

  .est-nombre {
    font-weight: 600;
    font-size: 0.87rem;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }

  .est-idx {
    flex-shrink: 0;
    font-size: 0.62rem;
    font-weight: 600;
    padding: 1px 6px;
    border-radius: 999px;
    color: var(--text-secondary);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
  }

  /* Línea auxiliar (solo móvil): grado y colegio */
  .est-sub { display: none; }

  .est-sub-item,
  .est-extra-item {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    font-size: 0.72rem;
    color: var(--text-secondary);
    white-space: nowrap;
  }

  .est-extra {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    flex-wrap: wrap;
    margin-top: 2px;
  }

  .est-sub-ico,
  .est-extra-ico,
  .celda-ico-svg {
    display: inline-flex;
    align-items: center;
    color: var(--text-muted);
  }

  .est-sub-ico :global(svg),
  .est-extra-ico :global(svg),
  .celda-ico-svg :global(svg) { width: 13px; height: 13px; }

  .celda-ico {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.8rem;
    color: var(--text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 100%;
  }

  .celda-vacia { color: var(--text-muted); }

  /* Chip de sexo: usa el color que el usuario configuró (--sexo-m / --sexo-f) */
  .sexo-chip {
    display: inline-block;
    padding: 1px 8px;
    border-radius: 999px;
    font-size: 0.68rem;
    font-weight: 600;
    white-space: nowrap;
    color: var(--c, var(--text-secondary));
    background: color-mix(in srgb, var(--c, var(--text-muted)) 14%, transparent);
    border: 1px solid color-mix(in srgb, var(--c, var(--text-muted)) 30%, transparent);
  }

  /* Acciones de la fila */
  .acc-cell {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 0.3rem;
  }

  .icon-btn {
    width: 28px;
    height: 28px;
    padding: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.13s ease, color 0.13s ease, border-color 0.13s ease;
  }

  .icon-btn :global(svg) { width: 15px; height: 15px; }

  .icon-btn:hover {
    background: var(--bg-hover);
    color: var(--primary-color);
    border-color: var(--border-hover);
  }

  .icon-btn.danger:hover {
    color: var(--danger);
    border-color: color-mix(in srgb, var(--danger) 45%, transparent);
  }

  .icon-btn.ok:hover {
    color: var(--success);
    border-color: color-mix(in srgb, var(--success) 45%, transparent);
  }

  /* ---------- Formulario de alta / edición ---------- */
  .est-form {
    display: grid;
    gap: 0.6rem;
    grid-template-columns: 1fr 1fr;
  }

  .campo { min-width: 0; }

  .campo-ancho,
  .foto-zona,
  .form-acciones { grid-column: span 2; }

  .campo-label {
    display: block;
    margin-bottom: 0.3rem;
    font-size: 0.7rem;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .campo-input {
    width: 100%;
    box-sizing: border-box;
    padding: 0.5rem 0.75rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--input-border);
    background: var(--input-bg);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.88rem;
    outline: none;
    transition: border-color 0.13s ease, box-shadow 0.13s ease;
  }

  .campo-input:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  .campo-input:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }

  .foto-zona {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.4rem;
    margin-bottom: 0.25rem;
  }

  .foto-btn {
    width: 80px;
    height: 80px;
    padding: 0;
    border-radius: 50%;
    border: 2px dashed var(--border-hover);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.15rem;
    overflow: hidden;
    cursor: pointer;
    transition: border-color 0.13s ease, background 0.13s ease;
  }

  .foto-btn:hover {
    border-color: var(--primary-color);
    background: var(--bg-hover);
  }

  .foto-btn img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }

  .foto-ico :global(svg) { width: 20px; height: 20px; }
  .foto-txt { font-size: 0.62rem; }

  .foto-quitar {
    font-size: 0.68rem;
    color: var(--danger);
    background: none;
    border: none;
    padding: 0;
    cursor: pointer;
    text-decoration: underline;
  }

  .form-acciones {
    display: flex;
    justify-content: flex-end;
    gap: 0.6rem;
    margin-top: 0.5rem;
  }

  /* ---------- Selector de colegio (promoción a Secundaria) ---------- */
  .picker-block { margin-bottom: 1rem; }

  .picker-label {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin: 0 0 0.5rem;
    font-size: 0.66rem;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .picker-label-ico { display: inline-flex; color: var(--text-muted); }
  .picker-label-ico :global(svg) { width: 13px; height: 13px; }

  .picker-list {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    max-height: 190px;
    overflow-y: auto;
  }

  .picker-item {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.4rem 0.6rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-light);
    background: var(--bg-tertiary);
  }

  .picker-item-name {
    flex: 1;
    min-width: 0;
    font-size: 0.82rem;
    color: var(--text-primary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .picker-item-sub {
    font-size: 0.7rem;
    color: var(--text-secondary);
    white-space: nowrap;
  }

  .picker-opcion {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    padding: 0.6rem 0.75rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-light);
    background: var(--bg-tertiary);
    font-family: inherit;
    text-align: left;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease;
  }

  .picker-opcion:hover { background: var(--bg-hover); }

  .picker-opcion.on {
    border-color: color-mix(in srgb, var(--primary-color) 50%, transparent);
    background: color-mix(in srgb, var(--primary-color) 12%, transparent);
  }

  .radio {
    width: 18px;
    height: 18px;
    flex-shrink: 0;
    border-radius: 50%;
    border: 2px solid var(--border-hover);
    background: transparent;
    transition: border-color 0.13s ease, box-shadow 0.13s ease;
  }

  .radio.on {
    border-color: var(--primary-color);
    box-shadow: inset 0 0 0 3.5px var(--primary-color);
  }

  .picker-actions {
    display: flex;
    gap: 0.5rem;
    justify-content: flex-end;
  }

  /* ---------- Ayuda de importación ---------- */
  .ayuda-intro {
    margin: 0 0 1rem;
    font-size: 0.88rem;
    color: var(--text-secondary);
  }

  .ayuda-table-wrap {
    overflow-x: auto;
    margin-bottom: 1.1rem;
    border: 1px solid var(--card-border);
    border-radius: var(--radius);
    background: var(--bg-tertiary);
  }

  .ayuda-table {
    width: 100%;
    border-collapse: collapse;
  }

  .ayuda-table th {
    padding: 0.55rem 0.7rem;
    text-align: left;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.03em;
    text-transform: uppercase;
    color: var(--text-muted);
    border-bottom: 1px solid var(--border);
    white-space: nowrap;
  }

  .ayuda-table td {
    padding: 0.55rem 0.7rem;
    font-size: 0.8rem;
    color: var(--text-primary);
    border-bottom: 1px solid var(--border-light);
    white-space: nowrap;
  }

  .ayuda-table tbody tr:last-child td { border-bottom: none; }
  .ayuda-table .opcional { color: var(--text-muted); font-style: italic; }

  .ayuda-cols {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 1.25rem;
    font-size: 0.85rem;
    color: var(--text-secondary);
  }

  .ayuda-cols ul { margin: 0; padding-left: 1.1rem; }
  .ayuda-cols li { margin-bottom: 0.4rem; }
  .ayuda-cols strong { color: var(--text-primary); }

  .ayuda-tip {
    display: flex;
    align-items: flex-start;
    gap: 0.55rem;
    margin-top: 1.1rem;
    padding: 0.8rem;
    border-radius: var(--radius);
    border: 1px solid color-mix(in srgb, var(--primary-color) 25%, transparent);
    background: color-mix(in srgb, var(--primary-color) 9%, transparent);
  }

  .ayuda-tip-ico { display: inline-flex; color: var(--primary-color); flex-shrink: 0; }
  .ayuda-tip-ico :global(svg) { width: 16px; height: 16px; }

  .ayuda-tip p {
    margin: 0;
    font-size: 0.83rem;
    color: var(--text-secondary);
  }

  .ayuda-acciones {
    display: flex;
    justify-content: center;
    margin-top: 1.4rem;
  }

  /* ---------- Modal de exportación ----------
     Tres bloques en vertical: año (pastillas), colegios (lista con switches) y
     el detalle del libro. Cada bloque lleva su título arriba y el contador a la
     derecha, sin chips "Todos / Todos marcados" que dupliquen el estado. */
  .exp-sec { margin-bottom: 1.1rem; }

  .exp-sec-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    margin-bottom: 0.45rem;
  }

  .exp-sec-titulo {
    margin: 0 0 0.45rem;
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .exp-sec-head .exp-sec-titulo { margin-bottom: 0; }

  .exp-sec-meta {
    font-size: 0.7rem;
    font-weight: 600;
    color: var(--text-secondary);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  /* Año lectivo: pastillas del mismo alto que un control de filtro. */
  .exp-anos {
    display: flex;
    gap: 0.35rem;
    flex-wrap: wrap;
  }

  .exp-ano {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.35rem 0.75rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease, color 0.13s ease;
  }

  .exp-ano:hover:not(:disabled) { background: var(--bg-hover); color: var(--text-primary); }

  .exp-ano.on {
    border-color: color-mix(in srgb, var(--primary-color) 50%, transparent);
    background: color-mix(in srgb, var(--primary-color) 14%, transparent);
    color: var(--primary-color);
  }

  .exp-ano:disabled { opacity: 0.55; cursor: default; }

  .exp-ano-nombre { font-variant-numeric: tabular-nums; }

  .exp-ano-tag {
    padding: 0 0.35rem;
    border-radius: 999px;
    font-size: 0.58rem;
    font-weight: 700;
    letter-spacing: 0.03em;
    text-transform: uppercase;
    color: var(--success);
    background: color-mix(in srgb, var(--success) 16%, transparent);
  }

  /* "Seleccionar todos": una sola fila con switch, no dos chips. */
  .exp-todos {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    width: 100%;
    padding: 0.35rem 0.15rem 0.5rem;
    border: none;
    border-bottom: 1px solid var(--border-light);
    background: transparent;
    font-family: inherit;
    text-align: left;
    cursor: pointer;
  }

  .exp-todos-txt {
    font-size: 0.78rem;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .exp-todos.on .exp-todos-txt { color: var(--text-primary); }

  .exp-todos:disabled { opacity: 0.55; cursor: default; }

  .exp-lista {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    margin-top: 0.5rem;
    max-height: 190px;
    overflow-y: auto;
  }

  .exp-item {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    padding: 0.45rem 0.7rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-light);
    background: var(--bg-tertiary);
    font-family: inherit;
    text-align: left;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease;
  }

  .exp-item:hover:not(:disabled) { background: var(--bg-hover); }

  .exp-item.on {
    border-color: color-mix(in srgb, var(--primary-color) 50%, transparent);
    background: color-mix(in srgb, var(--primary-color) 12%, transparent);
  }

  .exp-item:disabled { opacity: 0.6; cursor: default; }

  .exp-item-name {
    flex: 1;
    min-width: 0;
    font-size: 0.82rem;
    font-weight: 600;
    color: var(--text-primary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .exp-item-sub {
    font-size: 0.7rem;
    color: var(--text-secondary);
    white-space: nowrap;
  }

  /* Switch macOS: pista translúcida, knob blanco, acento cuando está activo */
  .mswitch {
    position: relative;
    width: 42px;
    height: 24px;
    flex-shrink: 0;
    padding: 0;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    cursor: pointer;
    transition: background 0.14s ease, border-color 0.14s ease;
  }

  .mswitch.on {
    background: var(--primary-color);
    border-color: var(--primary-color);
  }

  .mswitch-knob {
    position: absolute;
    top: 50%;
    left: 1px;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    background: #fff;
    box-shadow: var(--shadow-sm);
    transform: translateY(-50%);
    transition: transform 0.14s ease;
  }

  .mswitch.on .mswitch-knob { transform: translateY(-50%) translateX(19px); }
  .mswitch:disabled { opacity: 0.6; cursor: default; }

  .exp-switch-row {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    padding: 0.55rem 0.7rem;
    margin-bottom: 0.9rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-light);
    background: var(--bg-tertiary);
  }

  .exp-switch-txt { display: flex; flex-direction: column; line-height: 1.25; }
  .exp-switch-label { font-size: 0.8rem; font-weight: 600; color: var(--text-primary); }
  .exp-switch-sub { font-size: 0.68rem; color: var(--text-secondary); }

  .exp-resumen {
    display: flex;
    align-items: flex-start;
    gap: 0.6rem;
    padding: 0.65rem 0.75rem;
    border-radius: var(--radius-sm);
    border: 1px solid color-mix(in srgb, var(--primary-color) 22%, transparent);
    background: color-mix(in srgb, var(--primary-color) 9%, transparent);
  }

  .exp-resumen-ico { display: inline-flex; color: var(--primary-color); flex-shrink: 0; }
  .exp-resumen-ico :global(svg) { width: 17px; height: 17px; }

  .exp-resumen-txt { font-size: 0.76rem; color: var(--text-secondary); line-height: 1.4; }
  .exp-resumen-alerta { color: var(--warning); font-weight: 600; }
  .exp-resumen-sub { display: block; color: var(--text-muted); font-size: 0.68rem; margin-top: 2px; }

  .exp-acciones {
    display: flex;
    justify-content: flex-end;
    gap: 0.6rem;
    margin-top: 1rem;
  }

  /* ---------- Tarjetas de estudiantes (teléfono) ----------
     En el teléfono la lista es de tarjetas y NO de tabla: la tabla de
     escritorio tiene 6 columnas y obligaba a deslizar en horizontal para
     llegar a los botones de acción. Cada tarjeta lleva la numeración, el
     avatar, el nombre, el sexo y el grado/colegio en dos líneas, con las
     acciones SIEMPRE visibles a la derecha. */
  .est-cards {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    width: 100%;
  }

  .est-card {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
    padding: 0.6rem 0.7rem;
    border: 1px solid var(--card-border);
    border-radius: var(--radius);
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow-sm);
  }

  .est-card.sel {
    border-color: color-mix(in srgb, var(--primary-color) 45%, transparent);
    background: color-mix(in srgb, var(--primary-color) 10%, var(--card-bg));
  }

  .est-card-fila {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-width: 0;
  }

  /* La segunda línea: datos a la izquierda, acciones a la derecha. */
  .est-card-datos { align-items: flex-end; }

  .est-card-info {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    flex-wrap: wrap;
    flex: 1;
    min-width: 0;
  }

  /* En la tarjeta el nombre puede ocupar lo que quede: no se cutea a media
     palabra como en la tabla, y la accion queda siempre a mano. */
  .est-card .est-nombre { flex: 1; min-width: 0; }

  /* ---------- Adaptación a pantallas chicas ---------- */
  @media (max-width: 768px) {
    .est-title { font-size: 19px; }
    .est-header { margin-bottom: 0.7rem; }
    .summary-row { gap: 0.4rem; }
    .stat-tile { min-height: 42px; padding: 0.3rem 0.2rem; }
    .stat-label { font-size: 0.52rem; }
    .stat-value { font-size: 0.95rem; }
    /* Grado y colegio pasan a la línea auxiliar: la tabla no scrollea en el
       teléfono y quedan solo nombre, sexo y acciones. */
    .col-grado,
    .col-colegio { display: none; }
    .est-sub { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; margin-top: 2px; }
    .est-form { grid-template-columns: 1fr; }
    .campo-ancho,
    .foto-zona,
    .form-acciones { grid-column: span 1; }
    .ayuda-cols { grid-template-columns: 1fr; gap: 0.6rem; }
    .promo-actions { width: 100%; }
    .promo-actions .btn-mac,
    .promo-actions .btn-mac-sec { flex: 1; }
  }

  /* Vista previa HTML en teléfonos: cabecera compacta para dejarle alto a la hoja. */
  @media (max-width: 600px) {
    .est-html-head { padding: 0.65rem 0.75rem !important; gap: 0.4rem !important; }
    .est-html-head button { padding: 0.3rem 0.5rem !important; font-size: 0.72rem; }
  }

  /* ---------- Cortes visibles (modal de alta/edición) ----------
     Selección múltiple en CHIPS (nunca checkboxes): cada corte es una pastilla
     que se activa/desactiva. Los finalizados llevan su etiqueta y se pueden
     marcar igual: el bloqueo del corte no impide que el alumno "exista" en él,
     solo que se le ingresen notas. */
  .cortes-bloque {
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
    padding: 0.6rem 0.7rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
    background: var(--bg-tertiary);
  }

  .cortes-bloque .campo-label { margin-bottom: 0; }
  .cortes-ayuda { margin: 0; font-size: 0.72rem; color: var(--text-secondary); line-height: 1.35; }

  .cortes-pregunta {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    padding: 0.5rem 0.55rem;
    border-radius: var(--radius-sm);
    border: 1px solid color-mix(in srgb, var(--warning) 28%, transparent);
    background: color-mix(in srgb, var(--warning) 8%, transparent);
  }

  .cortes-pregunta-txt { font-size: 0.74rem; font-weight: 600; color: var(--text-primary); line-height: 1.3; }

  .cortes-opciones { display: flex; gap: 0.4rem; flex-wrap: wrap; }

  .corte-opcion {
    flex: 1 1 140px;
    padding: 0.4rem 0.55rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-secondary);
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.74rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease, color 0.13s ease;
  }

  .corte-opcion:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--border-hover); }

  .corte-opcion.on {
    color: var(--warning);
    border-color: color-mix(in srgb, var(--warning) 45%, transparent);
    background: color-mix(in srgb, var(--warning) 12%, transparent);
  }

  .cortes-chips { display: flex; flex-wrap: wrap; gap: 0.4rem; }

  .corte-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    max-width: 100%;
    padding: 0.32rem 0.6rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-secondary);
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.72rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease, color 0.13s ease;
  }

  .corte-chip:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--border-hover); }

  .corte-chip-dot {
    width: 8px;
    height: 8px;
    flex-shrink: 0;
    border-radius: 50%;
    border: 1.5px solid var(--border-hover);
    background: transparent;
    transition: background 0.13s ease, border-color 0.13s ease;
  }

  .corte-chip.on {
    color: var(--primary-color);
    border-color: color-mix(in srgb, var(--primary-color) 45%, transparent);
    background: color-mix(in srgb, var(--primary-color) 10%, transparent);
  }

  .corte-chip.on .corte-chip-dot {
    background: var(--primary-color);
    border-color: var(--primary-color);
  }

  .corte-chip.cerrado { border-style: dashed; }

  .corte-chip-nombre { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  .corte-chip-tag {
    flex-shrink: 0;
    padding: 0.05rem 0.35rem;
    border-radius: 999px;
    font-size: 0.58rem;
    font-weight: 700;
    letter-spacing: 0.02em;
    text-transform: uppercase;
    color: var(--warning);
    background: color-mix(in srgb, var(--warning) 14%, transparent);
    border: 1px solid color-mix(in srgb, var(--warning) 32%, transparent);
  }
</style>
