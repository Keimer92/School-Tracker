<script lang="ts">
  import { onMount } from "svelte";
  import { bridge } from "../lib/bridge";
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
  import { aFileURL } from "../lib/platform";
  import ModoToggle from "./ModoToggle.svelte";
  import { colorSexo } from "../lib/coloresSexo.svelte";
  import FilterContainer from "./FilterContainer.svelte";
  import FilterGroup from "./FilterGroup.svelte";
import SelectChip from "./SelectChip.svelte";
  import SearchFab from "./SearchFab.svelte";
  import BotonMod from "./BotonMod.svelte";
  import FiltroRail from "./FiltroRail.svelte";
  import FilterSelect from "./FilterSelect.svelte";
  import SelectMac from "./SelectMac.svelte";
  import ModalBase from "./modales/ModalBase.svelte";
  import { portalToBody } from "../lib/portalToBody";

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
    lapiz: SVG('<path d="M16.6 3.9 20 7.3 8.6 18.7 4 20l1.3-4.6z"/><path d="m14.6 5.9 3.5 3.5"/>'),
    borrar: SVG('<path d="M4 7h16"/><path d="M9.5 7V5.2A1.2 1.2 0 0 1 10.7 4h2.6a1.2 1.2 0 0 1 1.2 1.2V7"/><path d="M6.5 7.8 7.4 19a1.6 1.6 0 0 0 1.6 1.5h6a1.6 1.6 0 0 0 1.6-1.5l.9-11.2"/><path d="M10.5 11v6M13.5 11v6"/>'),
    reactivar: SVG('<path d="M20.5 12a8.5 8.5 0 1 1-2.6-6.1"/><path d="M20.5 3.5V9H15"/>'),
    puntos: SVG('<path d="M6 12h.01"/><path d="M12 12h.01"/><path d="M18 12h.01"/>'),
    cerrar: SVG('<path d="M6 6l12 12"/><path d="M18 6 6 18"/>'),
    alerta: SVG('<path d="M12 4.6 21 19.4H3z"/><path d="M12 10v4"/><path d="M12 16.8h.01"/>'),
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
  const isAndroid = /Android/i.test(navigator.userAgent);
  const isWindows = /Windows/i.test(navigator.userAgent);
  const isAndroidMobile = $derived(isAndroid || (isMobile && !isWindows));
  let openMenuStudentId: number | null = $state(null);
  let isImporting = $state(false);
  let showImportHelp = $state(false);
  let isDeleting = $state(false);
  let studentToDeleteId: number | null = $state(null);
  let selectedIds = $state<Set<number>>(new Set());
  let selectMode = $state(false);
  let isDeletingSelected = $state(false);

  // ── Popover de acciones (solo Android) ──
  //
  // En el teléfono los cinco botones de la página en rejilla ocupaban dos filas
  // y empujaban la lista hacia abajo. Ahora los TRES que se usan a diario
  // (Nuevo, Importar, Exportar) viven como botones compactos en el riel de
  // filtros, en la misma fila del último desplegable, y solo Plantilla y Ayuda
  // quedan detrás de este popover, que sigue el patrón del de `NotasPage`:
  // anclaje por coordenadas del disparador, panel portalizado a `<body>`
  // (GOTCHA de `position: fixed` dentro de superficies glass), cierre al pulsar
  // fuera, Escape, resize y botón atrás de Android.
  let popAcciones = $state<{ x: number; y: number } | null>(null);
  let popAccionesPanelEl = $state<HTMLDivElement | null>(null);
  let popAccionesBtn = $state<HTMLElement | null>(null);
  /** Se pone a true si el pointerdown ya cerró el popover: el click que viene
   *  después (el del propio disparador) no debe volver a abrirlo. */
  let cerradoPorEsteClick = false;

  function togglePopAcciones() {
    if (cerradoPorEsteClick) { cerradoPorEsteClick = false; return; }
    if (popAcciones) { cerrarPopAcciones(); return; }
    const r = popAccionesBtn?.getBoundingClientRect();
    if (!r) { console.warn('[Acciones] botón sin referencia; no se puede anclar el popover'); return; }
    // Dos filas de ~42 px + padding: si no cabe abajo, abre hacia arriba.
    const alto = 108;
    const ancho = 236;
    const abreArriba = r.bottom + alto > window.innerHeight && r.top > alto;
    popAcciones = {
      x: Math.max(8, Math.min(Math.round(r.left), window.innerWidth - ancho - 8)),
      y: Math.round(abreArriba ? r.top - alto - 4 : r.bottom + 4),
    };
  }

  function cerrarPopAcciones() { popAcciones = null; }

  /** Ejecuta una acción del popover y lo cierra. */
  function accionPop(fn: () => void) { cerrarPopAcciones(); fn(); }

  $effect(() => {
    if (!popAcciones) return;
    const onPointerDown = (ev: PointerEvent) => {
      // `nodo` y NUNCA `t`: una variable `t` taparía la función de traducción
      // (ver AGENTS.md, trampas del i18n).
      const nodo = ev.target as Node | null;
      if (nodo && popAccionesBtn?.contains(nodo)) return;
      if (nodo && popAccionesPanelEl?.contains(nodo)) return;
      cerradoPorEsteClick = true;
      cerrarPopAcciones();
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

  // ── Exportar estudiantes a Excel (1 libro por colegio) ──
  let showExportModal = $state(false);
  let exportAno = $state(0);
  /** Vacío = todos los colegios. */
  let exportColegioIds = $state<number[]>([]);
  let exportIncluirGradosVacios = $state(false);
  let exportando = $state(false);
  let exportUltimaCarpeta = $state("");

  $effect(() => {
    if (showExportModal) {
      return registerBackHandler(() => { showExportModal = false; return true; });
    }
  });

  /** Colegios a exportar: todos o los marcados en el modal. */
  function colegiosExportables(): CategoryItem[] {
    if (exportColegioIds.length === 0) return [...colegios];
    return colegios.filter(c => exportColegioIds.includes(c.id));
  }

  function abrirModalExport() {
    const activo = anos.find(a => a.activo) || anos[0];
    exportAno = filters.anoLectivoId || activo?.id || 0;
    exportColegioIds = [];
    exportIncluirGradosVacios = false;
    exportUltimaCarpeta = "";
    showExportModal = true;
  }

  function toggleExportColegio(id: number) {
    exportColegioIds = exportColegioIds.includes(id)
      ? exportColegioIds.filter(x => x !== id)
      : [...exportColegioIds, id];
  }

  /** Conteo por colegio para la vista previa del modal. */
  let exportResumen = $derived.by(() => {
    const ano = exportAno || 0;
    return colegiosExportables().map(c => {
      const n = students.filter(s => Number(s.anoLectivoId) === ano && Number(s.colegioId) === c.id).length;
      const grados = new Set(students.filter(s => Number(s.anoLectivoId) === ano && Number(s.colegioId) === c.id).map(s => Number(s.gradoId)));
      return { colegio: c, estudiantes: n, grados: grados.size };
    });
  });
  let exportTotal = $derived(exportResumen.reduce((a, b) => a + b.estudiantes, 0));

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
      await bridge.emit("show-toast", {
        message: isAndroid
          ? t('est.export.okAndroid', { n: archivos.length, m: total, ruta: destino })
          : `${archivos.length} archivo(s) exportados · ${total} estudiantes`,
        type: "success",
      });
      if (!isAndroid) {
        try {
          bridge.open.url(aFileURL(carpeta));
        } catch (_) { /* abrir la carpeta no es crítico */ }
      }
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
    const [sData, aData, colData, gData, secData] = await Promise.all([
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
    ]);
    anos = aData; colegios = colData; students = sData; allGrados = gData; allSecciones = secData;
    const activeYear = aData.find(a => a.activo) || aData[0];
    const activeYearId = activeYear?.id ?? 0;
    const activeColegio = primerColegio(colData);
    const activeColegioId = activeColegio?.id ?? 0;
    if (!preserveFilters) {
      filters = { ...filters, anoLectivoId: activeYearId, colegioId: activeColegioId, gradoId: 0, seccionId: 0 };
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
        bridge.emit("show-toast", { message: t('est.plantilla.guardada', { ruta: path }), type: "success" });
        bridge.open.url(path);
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
  if (modo === "retirados") filters = { ...filters, gradoId: 0, seccionId: 0 };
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
    isModalOpen = true;
  }

  function openEditModal(student: Student) {
    isEditing = true;
    formData = { ...student, nombre: toTitleCase(student.nombre) };
    photoPreview = student.foto || null;
    modalGrados = []; modalSecciones = [];
    isModalOpen = true;
  }

  async function handleSubmit(e: Event) {
    e.preventDefault();
    const esEdicion = isEditing;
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
        await bridge.emit("student-updated", { timestamp: Date.now() });
        await bridge.emit("catalog-updated", { timestamp: Date.now() });
        await bridge.emit("show-toast", { message: t('est.guardado.okEditado'), type: 'success' });
      } else {
        const newStudentWithFoto = { ...studentToSave, foto: photoPreview || undefined };
        const newId = await bridge.invoke<number>("add_student", { student: newStudentWithFoto });
        onDataChange('estudiante', { immediate: true });
        await bridge.emit("student-updated", { timestamp: Date.now() });
        await bridge.emit("catalog-updated", { timestamp: Date.now() });
        await bridge.emit("show-toast", { message: t('est.guardado.okCreado'), type: 'success' });
      }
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
    await fetchData(true);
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
      const activeCount = students.filter(s => s.anoLectivoId === activeAno.id).length;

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
      `¿Promover ${promoteStudentCount} estudiantes de "${promoteFromAno.nombre}" a "${promoteToAno.nombre}"?\n\nLos estudiantes subirán de grado (1er→2do, 2do→3ro...). Los de 11mo grado se marcarán como graduados.\n\nLos estudiantes de6to grado (Primaria) serán migrados a un colegio Secundaria si existe.`,
      { title: t('est.promo.confirmarTitulo'), kind: "info", okLabel: t('est.promo.confirmarOk'), cancelLabel: t('comun.cancelar') }
    );
    if (!ok) return;
    isPromoting = true;
    try {
      const result = await bridge.invoke<{ promoted: number; graduated: number; pendingSixthGraders: any[] }>("promote_students", {
        fromAnoId: promoteFromAno.id,
        toAnoId: promoteToAno.id,
      });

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

      let msg = t('est.promo.ok', { prom: result.promoted });
      if (result.graduated > 0) msg += t('est.promo.graduados', { n: result.graduated });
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
      let msg = t('est.promo.ok', { prom: result.promoted });
      if (result.graduated > 0) msg += t('est.promo.graduados', { n: result.graduated });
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
      pendingSixthGraders = [];
    }
  }

  onMount(() => {
    fetchData();
    const checkMobile = () => { isMobile = window.innerWidth <= 768; };
    checkMobile();
    window.addEventListener('resize', checkMobile);
    const u1 = bridge.on("catalog-updated", () => refreshAll());
    const u2 = bridge.on("student-updated", () => refreshAll());
    const onSync = () => refreshAll();
    window.addEventListener('schooltracker-sync', onSync);
    return () => {
      window.removeEventListener('resize', checkMobile);
      window.removeEventListener('schooltracker-sync', onSync);
      u1.then(f => f()); u2.then(f => f());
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
          sub: selectedIds.size > 0
            ? t('est.sub.seleccionados', { a: selectedIds.size, b: stats.total })
            : t('est.sub.delFiltro', { n: filteredStudents.length }),
          title: t('est.retirado.reactivarTodos'), compacto: true
        }} />
        <BotonMod opts={{
          onclick: clearSelection,
          icono: '', etiqueta: t('est.btn.deseleccionar'), tono: 'ambar',
          sub: t('est.sub.quitarSel'),
          title: t('est.title.deseleccionar'), compacto: true
        }} />
      {:else if selectedIds.size > 0}
        <BotonMod opts={{
          onclick: deleteSelected, disabled: isDeletingSelected,
          icono: isDeletingSelected ? '⏳' : '', etiqueta: t('est.retirado.btn'), tono: 'ambar',
          sub: t('est.sub.seleccionados', { a: selectedIds.size, b: stats.total }),
          title: t('est.title.eliminarSel'), compacto: true
        }} />
        <BotonMod opts={{
          onclick: clearSelection,
          icono: '', etiqueta: t('est.btn.deseleccionar'), tono: 'ambar',
          sub: t('est.sub.quitarSel'),
          title: t('est.title.deseleccionar'), compacto: true
        }} />
      {:else}
        <BotonMod opts={{
          onclick: selectAllFiltered,
          icono: '', etiqueta: t('est.btn.seleccionar'), tono: 'azul',
          sub: t('est.sub.enFiltro', { n: stats.total }),
          title: t('est.title.seleccionar'), compacto: true
        }} />
        <BotonMod opts={{
          onclick: handleBatchDelete, disabled: isDeleting,
          icono: isDeleting ? '⏳' : '', etiqueta: t('est.btn.retirarTodos'), tono: 'ambar',
          sub: t('est.sub.delFiltro', { n: filteredStudents.length }),
          title: t('est.title.eliminarFiltro'), compacto: true
        }} />
      {/if}
    </div>
  {/if}
{/snippet}
<div class="page-container" id="estudiantes-page" style="height: 100%; min-height: 0;">
  <!--
    Encabezado de página (escritorio). En el teléfono NO se muestra: ahí las
    acciones van en la barra de acciones de abajo (un botón con popover),
    porque en una barra de filtros no entra el título y el riel de acciones al
    mismo tiempo.
  -->
  {#if !isAndroidMobile}
    <header class="est-header">
      <div class="est-header-txt">
        <h1 class="est-title">{t('sb.estudiantes')}</h1>
        <p class="est-sub">{t('est.sub.enFiltro', { n: stats.total })}</p>
      </div>
    </header>
  {/if}
  {#if !isAndroidMobile}<SearchFab bind:value={searchTerm} placeholder={t('est.buscarPh')} />{/if}
  {#if isAndroidMobile}
    <!--
      Fila 1: Activos / Retirados + buscador, en la MISMA línea.

      El control va antes del buscador para que quede siempre visible y no se
     no se desplace al medio: decide de dónde sale toda la página —en retirados la
      fila de acciones se reduce a exportar y la tabla cambia— así que es la
      decisión más importante de la vista, no un filtro más.

      Compartir la fila con el buscador ahorra una barra completa, que en un
      teléfono es altura que no sobra.

      `flex: 0 0 auto` en el toggle para que NO se encoja ni empuje al buscador
      (que a su vez usa `flex: 1`): con `min-width:0` ausente, el texto largo de
      "Retirados" haría desbordar la fila en pantallas angostas. El toggle usa
      `grande` porque los tamaños por defecto de `ModoToggle` están calibrados
      para la barra densa de escritorio.

      El bloque de escritorio con este mismo control vive en la rama `{:else}` de
      `{#if isAndroidMobile}`, que en Android no se renderiza: por eso hace falta
      una copia explícita acá y no alcanza con mover el existente. -->
    <div class="category-card" style="padding: 0.4rem 0.5rem; margin-bottom: 0.4rem; display:flex; gap:0.5rem; align-items:center;">
      <div style="flex: 0 0 auto;">
        <ModoToggle
          grande
          valor={modo}
          etiquetaGrupo={t('comun.modo')}
          onchange={(id) => cambiarModo(id)}
          opciones={[
            { id: "activos", etiqueta: t('est.modo.activos'), titulo: t('est.modo.activosDesc') },
            { id: "retirados", etiqueta: t('est.modo.retirados'), titulo: t('est.modo.retiradosDesc') },
          ]} />
      </div>
      <div style="flex: 1 1 auto; min-width: 0;">
        <SearchFab bind:value={searchTerm} placeholder={t('est.buscarPhAndroid')} conMargen={false} />
      </div>
    </div>
    <!--
      Riel de filtros INLINE (Android): mismos selects y mismo orden que la barra
      de escritorio (Año → Colegio → Grado → Sección → Sexo), sin el rodeo del
      modal Filtros → elegir → Aplicar. El resumen inline del botón desaparece
      con él: el estado de cada filtro se lee directamente en su select.
    -->
    <FiltroRail estilo="margin-bottom:0.4rem">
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
          options={colegios} />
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
      <div title={t('est.filtro.sexo')} style="min-width:0">
        <SelectMac
          label=""
          value={filters.sexo}
          options={[
            { id: '', nombre: t('est.todos') },
            { id: 'M', nombre: t('est.masculino') },
            { id: 'F', nombre: t('est.femenino') },
          ]}
          onchange={(v) => setFilter('sexo', String(v))} />
      </div>
      <!--
        Acciones de la página (Android), EN EL RIEL y en la MISMA fila que el
        último desplegable: en un teléfono de 360 px los cinco filtros dejan la
        última celda de la rejilla libre, y ahí entran los tres botones que se
        usan a diario (Nuevo, Importar, Exportar) más el disparador del popover
        con el resto (Plantilla, Ayuda).

        `grid-column: span 3` ocupa justo las celdas que sobran a la derecha del
        último filtro; si el ancho de pantalla cambia el número de columnas y no
        hay hueco, cae en su propia fila, que sigue siendo un lugar razonable.

        Antes eran cinco `BotonMod` en rejilla (dos filas) o un solo botón
        "Acciones" (todo escondido): las acciones principales no se descubrían.
      -->
      <div class="est-rail-acciones">
        {#if esRetirados}
          <button class="rail-btn info" type="button" disabled={exportando}
            onclick={abrirModalExport} title={t('est.title.exportarCorto')}>
            <span class="rb-ico" aria-hidden="true">{@html ICON.excel}</span>
            {exportando ? t('est.btn.exportando') : t('est.btn.exportar')}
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
          <button class="rail-btn info" type="button" disabled={exportando}
            onclick={abrirModalExport} title={t('est.title.exportarCorto')}>
            <span class="rb-ico" aria-hidden="true">{@html ICON.excel}</span>
            {exportando ? t('est.btn.exportando') : t('est.btn.exportar')}
          </button>
          <!-- Plantilla y Ayuda: se consultan de vez en cuando, no en cada
               sesión, así que viven detrás de este disparador. -->
          <button class="rail-btn solo" type="button" bind:this={popAccionesBtn}
            onclick={togglePopAcciones} aria-label={t('est.btn.acciones')}
            aria-haspopup="menu" aria-expanded={!!popAcciones}
            title={t('est.title.acciones')}>
            {@html ICON.puntos}
          </button>
        {/if}
      </div>
    </FiltroRail>
    <!--
      Selección masiva (Android): enlaces mínimos en su PROPIA fila, alineados a
      la derecha. Es una acción sobre la lista, no un destino de la página: no
      puede robarle altura a los filtros ni mezclarse con los chips de resumen.
    -->
    {#if filteredStudents.length > 0}
      <div class="est-mini-fila">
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
    {/if}

  {:else}
  <FilterContainer {isMobile}>
      <!-- Fila unica de filtros + acciones: los desplegables van primero y las
           acciones van JUSTO DESPUES, en la misma fila (no en un encabezado
           aparte arriba). El flex-wrap deja que las acciones bajen
           a la linea siguiente si no entran, sin salirse por la derecha. -->
      <div style="display:flex;flex-wrap:wrap;gap:0.4rem;width:100%;align-items:flex-end">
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
            options={colegios.map(c => ({ value: c.id, label: c.nombre }))} />
      </FilterGroup>
      <FilterGroup label={t('est.filtro.grado')} {isMobile}>
          <SelectChip
            value={filters.gradoId}
            onchange={(v) => setFilter('gradoId', v)}
            options={gradoOpciones} />
      </FilterGroup>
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
            icono: '', etiqueta: exportando ? t('est.btn.exportando') : t('est.btn.exportar'), tono: 'azul',
            sub: exportando ? t('est.sub.generandoLibros') : t('est.sub.estudiantes', { n: stats.total }),
            title: t('est.title.exportar'),
          }} />
        {:else}
          <BotonMod opts={{
            onclick: openAddModal,
            icono: '', etiqueta: t('est.btn.nuevo'), tono: 'azul',
            sub: t('est.sub.enFiltro', { n: stats.total }), title: t('est.title.agregar'),
          }} />
          <BotonMod opts={{
            onclick: handleImportExcel, disabled: isImporting,
            icono: isImporting ? '?' : '',
            etiqueta: isImporting ? t('est.btn.importando') : t('est.btn.importar'), tono: 'verde',
            sub: isImporting ? t('est.sub.leyendo') : t('est.sub.enBase', { n: students.length }),
            title: t('est.title.importarExcel'),
          }} />
          <BotonMod opts={{
            onclick: handleDownloadTemplate,
            icono: '', etiqueta: t('est.btn.plantilla'), tono: 'violeta',
            sub: t('est.sub.formato'), title: t('est.title.plantilla'),
          }} />
          <BotonMod opts={{
            onclick: abrirModalExport, disabled: exportando,
            icono: '', etiqueta: exportando ? t('est.btn.exportando') : t('est.btn.exportar'), tono: 'azul',
            sub: exportando ? t('est.sub.generandoLibros') : t('est.sub.estudiantes', { n: stats.total }),
            title: t('est.title.exportar'),
          }} />
          <BotonMod opts={{
            onclick: () => showImportHelp = true,
            icono: '', etiqueta: t('est.btn.ayuda'), tono: 'ambar',
            sub: t('est.sub.formatoExcel'), title: t('est.title.ayuda'),
          }} />
        {/if}
        <!-- Acciones masivas: van aqui, con los filtros, no en una fila aparte. -->
        {@render accionesMasivas()}
      </div>
      </div>
  </FilterContainer>
  {/if}

  <!--
    Popover de acciones de Android (Plantilla / Ayuda). Los botones de uso
    diario (Nuevo, Importar, Exportar) están en el riel de filtros; acá solo
    queda lo que se consulta de vez en cuando. Va portalizado a `<body>` y
    anclado a las coordenadas del disparador: así no lo recorta ningún
    `overflow` ni lo confina el `backdrop-filter` de una superficie glass (ver
    GOTCHA `position: fixed`).
  -->
  {#if popAcciones}
    <div
      bind:this={popAccionesPanelEl}
      use:portalToBody
      role="menu"
      aria-label={t('est.btn.acciones')}
      style="position: fixed; z-index: 99995; left: {popAcciones.x}px; top: {popAcciones.y}px; width: 236px;
        background: var(--bg-elevated); backdrop-filter: blur(24px); -webkit-backdrop-filter: blur(24px);
        border: 1px solid var(--border); border-radius: var(--radius); box-shadow: var(--shadow-lg);
        padding: 0.35rem; box-sizing: border-box; display: flex; flex-direction: column; gap: 2px;"
    >
      <button class="pop-item violeta" role="menuitem" type="button"
        onclick={() => accionPop(handleDownloadTemplate)} title={t('est.title.plantilla')}>
        <span class="pi-ico" aria-hidden="true">{@html ICON.libro}</span>
        <span class="pi-txt">
          <span class="pi-tit">{t('est.btn.plantilla')}</span>
          <span class="pi-sub">{t('est.sub.formatoCorto')}</span>
        </span>
      </button>
      <button class="pop-item ambar" role="menuitem" type="button"
        onclick={() => accionPop(() => showImportHelp = true)} title={t('est.title.ayuda')}>
        <span class="pi-ico" aria-hidden="true">{@html ICON.alerta}</span>
        <span class="pi-txt">
          <span class="pi-tit">{t('est.btn.ayuda')}</span>
          <span class="pi-sub">{t('est.sub.formatoExcel')}</span>
        </span>
      </button>
    </div>
  {/if}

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
    {:else}
      <div class="summary-row">
        <div class="stat-tile" style="--c: var(--primary-color)" title={t('est.resumen.totalTitle')}>
          <span class="stat-label">{isMobile ? t('est.resumen.generalCorto') : t('est.resumen.general')}</span>
          <span class="stat-value" style="color: var(--c)">{students.length}</span>
        </div>
        <div class="stat-tile" style="--c: var(--info)" title={t('est.resumen.totalTitleFiltro')}>
          <span class="stat-label">{isMobile ? t('est.resumen.totalCorto') : t('est.resumen.total')}</span>
          <span class="stat-value" style="color: var(--c)">{stats.total}</span>
        </div>
        <div class="stat-tile" style="--c: var(--sexo-f, #f472b6)" title={t('est.resumen.femTitle')}>
          <span class="stat-label">{isMobile ? t('est.resumen.femeninoCorto') : t('est.resumen.femenino')}</span>
          <span class="stat-value" style="color: var(--c)">{stats.f}</span>
        </div>
        <div class="stat-tile" style="--c: var(--sexo-m, #60a5fa)" title={t('est.resumen.mascTitle')}>
          <span class="stat-label">{isMobile ? t('est.resumen.masculinoCorto') : t('est.resumen.masculino')}</span>
          <span class="stat-value" style="color: var(--c)">{stats.m}</span>
        </div>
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
            <th>Nombre</th>
            <th>Año</th>
            <th>Colegio</th>
            <th>Grado</th>
            <th>Sección</th>
            <th>Sexo</th>
            <th>Teléfono</th>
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
        <li><strong>Nombre:</strong> {t('est.ayuda.descNombre')}</li>
        <li><strong>Año:</strong> {t('est.ayuda.descAno')}</li>
        <li><strong>Colegio:</strong> {t('est.ayuda.descColegio')}</li>
        <li><strong>Grado:</strong> {t('est.ayuda.descGrado')}</li>
      </ul>
      <ul>
        <li><strong>Sección:</strong> {t('est.ayuda.descSeccion')}</li>
        <li><strong>Sexo:</strong> {t('est.ayuda.descSexo')}</li>
        <li><strong>Duplicados:</strong> {t('est.ayuda.descDuplicados')}</li>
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
          options={anosOpciones} />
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
          placeholder={t('est.modal.selGrado')}
          options={modalGrados.map(g => ({ id: g.id, nombre: g.nombre }))} />
      </div>

      <div class="campo">
        <span class="campo-label">{t('est.modal.seccion')}</span>
        <FilterSelect
          value={formData.seccionId}
          onChange={(v) => handleFormSelect('seccionId', Number(v))}
          placeholder={t('est.modal.selSeccion')}
          options={modalSecciones.map(s => ({ id: s.id, nombre: s.nombre }))} />
      </div>

      <div class="form-acciones">
        <button type="button" class="btn-mac-sec" onclick={() => isModalOpen = false}>{t('comun.cancelar')}</button>
        <button type="submit" class="btn-mac">{t('comun.guardar')}</button>
      </div>
    </form>
  </ModalBase>

<!-- Modal: Exportar estudiantes a Excel (un libro por colegio) -->
  <ModalBase
    abierto={showExportModal}
    titulo={t('est.export.titulo')}
    subtitulo={t('est.export.sub')}
    ancho="620px"
    onCerrar={() => { if (!exportando) showExportModal = false; }}
  >
    <div class="exp-bloque">
      <span class="exp-label">{t('est.export.ano')}</span>
      <div style="min-width:0;">
        <SelectMac
          label=""
          disabled={exportando}
          value={String(exportAno)}
          options={anosOpciones}
          onchange={(v) => { exportAno = Number(v); }} />
      </div>
    </div>

    <div class="exp-bloque">
      <div class="exp-label-row">
        <span class="exp-label">{t('est.export.colegios')}</span>
        <div class="exp-chips">
          <button
            type="button"
            class="chip-btn"
            class:on={exportColegioIds.length === 0}
            disabled={exportando}
            onclick={() => exportColegioIds = []}
          >{t('est.export.todos')}</button>
          <button
            type="button"
            class="chip-btn"
            class:on={exportColegioIds.length === colegios.length}
            disabled={exportando}
            onclick={() => exportColegioIds = colegios.map(c => c.id)}
          >{t('est.export.todosMarcados')}</button>
        </div>
      </div>
      <div class="exp-lista">
        {#each exportResumen as r (r.colegio.id)}
          {@const marcado = exportColegioIds.includes(r.colegio.id)}
          <button
            type="button"
            class="exp-item"
            class:on={marcado}
            onclick={() => toggleExportColegio(r.colegio.id)}
            disabled={exportando}
            title={marcado ? t('est.export.quitar') : t('est.export.anadir')}
          >
            <span class="mswitch" class:on={marcado} aria-hidden="true">
              <span class="mswitch-knob"></span>
            </span>
            <span class="exp-item-name">{r.colegio.nombre}</span>
            <span class="exp-item-sub">{r.grados === 1 ? t('est.export.resumenUno', { n: r.estudiantes, g: r.grados }) : t('est.export.resumenN', { n: r.estudiantes, g: r.grados })}</span>
          </button>
        {/each}
      </div>
    </div>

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
        {t('est.export.generarA')}<strong>{exportResumen.filter(r => r.estudiantes > 0).length}</strong>{t('est.export.generarB')}<strong>{exportTotal}</strong>{t('est.export.generarC')}{anos.find(a => a.id === exportAno)?.nombre || '—'}.
        {#if isAndroid}
          <span class="exp-resumen-sub">{t('est.export.guardarAndroid')}</span>
        {:else if exportUltimaCarpeta}
          <span class="exp-resumen-sub">{t('est.export.ultimaCarpeta', { p: exportUltimaCarpeta })}</span>
        {/if}
      </div>
    </div>

    <div class="exp-acciones">
      <button type="button" class="btn-mac-sec" onclick={() => showExportModal = false} disabled={exportando}>{t('comun.cancelar')}</button>
      <button type="button" class="btn-mac" onclick={exportarEstudiantesExcel} disabled={exportando || exportTotal === 0}>
        {exportando ? t('est.export.generando') : t('est.export.exportarExcel')}
      </button>
    </div>
  </ModalBase>
</div>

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
    gap: 0.35rem;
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
  .resumen-chips {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    flex-wrap: nowrap;
    overflow-x: auto;
    margin: 0 0 0.4rem;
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

  /* ---------- Acciones en el riel de filtros (Android) ----------
     Los tres botones de uso diario ocupan las celdas que sobran a la derecha
     del último desplegable (`grid-column: span 3`), con la MISMA altura que los
     `SelectMac` del riel (32 px) para que la fila se lea como una sola barra.
     El acento va SOLO en el icono: el texto se queda en el color primario, que
     es la regla del design system (nada de fondos ni textos de color). */
  .est-rail-acciones {
    grid-column: span 3;
    display: flex;
    align-items: center;
    gap: 0.18rem;
    min-width: 0;
    flex-wrap: wrap;
  }
  .rail-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.18rem;
    height: 32px;
    min-width: 0;
    padding: 0 0.35rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.64rem;
    font-weight: 600;
    line-height: 1;
    white-space: nowrap;
    cursor: pointer;
    transition: color 0.12s ease, border-color 0.12s ease, background 0.12s ease;
  }
  .rail-btn:hover:not(:disabled) { border-color: var(--border-hover); background: var(--bg-hover); }
  .rail-btn:active:not(:disabled) { background: var(--bg-tertiary); }
  .rail-btn:disabled { opacity: 0.45; cursor: default; }
  .rb-ico { display: flex; align-items: center; }
  .rb-ico :global(svg) { width: 13px; height: 13px; }
  .rail-btn.azul .rb-ico { color: var(--primary-color); }
  .rail-btn.verde .rb-ico { color: var(--success); }
  .rail-btn.info .rb-ico { color: var(--info); }
  /* Disparador del popover (Plantilla / Ayuda): solo el icono de puntos, sin
     caja, para que no compita con los tres botones de verdad. */
  .rail-btn.solo {
    width: 28px;
    padding: 0;
    border-color: transparent;
    background: transparent;
    color: var(--text-secondary);
  }
  .rail-btn.solo:hover:not(:disabled) { color: var(--text-primary); border-color: var(--border); }
  .rail-btn.solo :global(svg) { width: 16px; height: 16px; stroke-width: 2.4; }

  /* ---------- Selección masiva (Android) ----------
     Su PROPIA fila, alineada a la derecha: son enlaces mínimos que actúan sobre
     la lista, no destinos de la página. Compartir fila con los filtros los
     volvía ilegibles y separarlos de la lista los hacía invisibles. */
  .est-mini-fila {
    display: flex;
    justify-content: flex-end;
    margin: -0.15rem 0 0.4rem;
  }
  .est-mini {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    flex-wrap: wrap;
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

  /* ---------- Popover de acciones ---------- */
  .pop-item {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 0.55rem;
    padding: 0.36rem 0.45rem;
    border-radius: var(--radius-sm);
    border: 1px solid transparent;
    background: transparent;
    color: var(--text-primary);
    font-family: inherit;
    text-align: left;
    cursor: pointer;
    transition: background 0.12s ease, border-color 0.12s ease;
  }
  .pop-item:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--border); }
  .pop-item:disabled { opacity: 0.45; cursor: default; }
  .pi-ico {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 26px;
    height: 26px;
    border-radius: var(--radius-sm);
    flex-shrink: 0;
  }
  .pi-ico :global(svg) { width: 15px; height: 15px; }
  .pi-txt { display: flex; flex-direction: column; gap: 1px; min-width: 0; }
  .pi-tit { font-size: 0.76rem; font-weight: 700; line-height: 1.2; color: var(--text-primary); }
  .pi-sub { font-size: 0.62rem; font-weight: 500; line-height: 1.25; color: var(--text-secondary); }
  .pop-item.azul .pi-ico { color: var(--primary-color); background: color-mix(in srgb, var(--primary-color) 14%, transparent); }
  .pop-item.verde .pi-ico { color: var(--success); background: color-mix(in srgb, var(--success) 14%, transparent); }
  .pop-item.info .pi-ico { color: var(--info); background: color-mix(in srgb, var(--info) 14%, transparent); }
  .pop-item.violeta .pi-ico { color: #a78bfa; background: color-mix(in srgb, #a78bfa 14%, transparent); }
  .pop-item.ambar .pi-ico { color: var(--warning); background: color-mix(in srgb, var(--warning) 14%, transparent); }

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

  /* ---------- Modal de exportación ---------- */
  .exp-bloque { margin-bottom: 0.9rem; }

  .exp-label {
    display: block;
    margin-bottom: 0.35rem;
    font-size: 0.68rem;
    font-weight: 600;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .exp-label-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    flex-wrap: wrap;
  }

  .exp-label-row .exp-label { margin-bottom: 0; }

  .exp-chips { display: flex; gap: 0.35rem; }

  .chip-btn {
    padding: 0.2rem 0.6rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.68rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease, color 0.13s ease;
  }

  .chip-btn:hover:not(:disabled) { background: var(--bg-hover); }

  .chip-btn.on {
    border-color: color-mix(in srgb, var(--primary-color) 50%, transparent);
    background: color-mix(in srgb, var(--primary-color) 14%, transparent);
    color: var(--primary-color);
  }

  .chip-btn:disabled { opacity: 0.5; cursor: default; }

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
</style>
