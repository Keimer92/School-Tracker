<script lang="ts">
  /**
   * PlantillasConfig — CRUD de plantillas de instrumentos de evaluación.
   *
   * El constructor visual vive ACÁ (Configuración); NotasPage solo las consume
   * al generar PDF/Excel. La definición se guarda en la tabla
   * `instrumento_plantilla` (BD SQLite, sincronizada por Cloudflare D1), no en
   * archivos .xlsx sueltos: así viaja entre dispositivos y sobrevive al
   * restore de Drive.
   *
   * El editor es una CUADRÍCULA tipo Excel: celdas editables en vivo (el
   * preview ES la edición), fusionar celdas (col/rowspan), filas/columnas
   * dinámicas y una FILA DE ESTUDIANTES que se expande sola al generar.
   * Los tokens {COLEGIO}, {CRIT_1}, {ESTUDIANTE}, {LETRA_1}, {VALORACION}…
   * se reemplazan con datos reales en los generadores.
   *
   * Estética: macOS. Todo el color sale de los tokens del design system;
   * los iconos son SVG inline (nada de emojis) y la cuadrícula sigue siendo
   * usable en un teléfono (overlay a sangre, tabla a `max-content`).
   */
  import { bridge } from "../../lib/bridge";
  import { t } from "../../lib/i18n.svelte";
  import { onDataChange } from "../../lib/autoSync";
  import { coloresSexo } from "../../lib/coloresSexo.svelte";
  import { portalToBody } from "../../lib/portalToBody";
  import { registerBackHandler } from "../../lib/androidBack";
  import SelectMac from "../SelectMac.svelte";
  import {
    defaultDefinicion,
    gridPresetChecklist,
    parseDefinicion,
    listarInstrumentoPlantillas,
    guardarInstrumentoPlantilla,
    eliminarInstrumentoPlantilla,
    resolverTokens,
    centrarCelda,
    fechaHoyDDMM,
    colorDeCelda,
    columnasCualitativo,
    leyendaEscalaConfig,
    templateFitsSubject,
    instrumentLanguage,
    labelsForSubject,
    type InstrumentoPlantilla,
    type InstrumentLanguage,
    type PlantillaDefinicion,
    type PlantillaGrid,
    type GridCelda,
    type TokenDatos,
    type InstrumentoColores,
  } from "../../lib/instrumentoPlantilla";
  import { INSTRUMENTO_OPS, type InstrumentoTipo } from "../../lib/instrumentosPdf";
  import { presetsForSubject } from "../../lib/instrumentoPresets";

  interface FilaUI extends InstrumentoPlantilla {
    def: PlantillaDefinicion;
  }

  let plantillas = $state<FilaUI[]>([]);
  let cargando = $state(false);

  // Estado del editor. `editando` = modal abierto.
  let editandoId = $state(0);
  let editando = $state(false);
  let editNombre = $state("");
  // Sin selección de tipo visible (tags retirados); guardamos siempre el tipo
  // tal cual vino para la columna legada de la BD.
  let editTipo = $state<InstrumentoTipo>("escala");
  let editDef = $state<PlantillaDefinicion>(defaultDefinicion());
  let guardando = $state(false);
  let borrandoId = $state(0);
  // Vista previa (modal dentro de la app)
  let previewAbierto = $state(false);
  let previewDef = $state<PlantillaDefinicion | null>(null);
  // Contexto de la vista previa: cualitativo (sin AI, sin TC, sin Total) o
  // cuantitativo (diseño completo). El usuario lo alterna en el modal.
  let previewCualitativo = $state(false);

  // Escala cualitativa configurada (Globales → Calificaciones): alimenta los
  // colores y la leyenda de la vista previa, de modo que un cambio de nombre,
  // sigla, color o mínimo se refleje aquí. Sin datos → escala por defecto.
  let calificaciones = $state<{ id: string; nombre: string; color: string; minimo: number }[]>([]);
  bridge.invoke<{ id: string; nombre: string; color: string; minimo: number }[]>("get_grade_configs")
    .then(d => { if (Array.isArray(d) && d.length) calificaciones = d; })
    .catch(e => console.error("[Plantillas] Error cargando calificaciones:", e));

  // Subjects for the template scope (by NAME: templates sync by name, ids do not).
  let asignaturas = $state<{ id: number; nombre: string }[]>([]);
  bridge.invoke<{ id: number; nombre: string }[]>("get_asignaturas")
    .then(d => { if (Array.isArray(d)) asignaturas = d; })
    .catch(e => console.error("[Plantillas] Error cargando asignaturas:", e));

  // List filter: '@all' | '@general' | subject name.
  let filtroAsignatura = $state('@all');

  // Celda seleccionada de la cuadrícula (para fusionar/borrar/arriba).
  let selR = $state(0);
  let selC = $state(0);

  const isAndroid = /Android/i.test(navigator.userAgent);

  /**
   * Pantalla angosta: la capa del modal se abre a sangre y la cuadrícula se
   * dimensiona por su contenido. En un teléfono real lo marca el UA; en una
   * ventana angosta de escritorio, el `matchMedia`. Misma clase CSS para los
   * dos casos → una sola definición de las reglas "compacto".
   */
  let pantallaChica = $state(false);
  $effect(() => {
    if (typeof window === 'undefined' || !window.matchMedia) return;
    const mq = window.matchMedia('(max-width: 720px)');
    const upd = () => { pantallaChica = mq.matches; };
    upd();
    mq.addEventListener('change', upd);
    return () => mq.removeEventListener('change', upd);
  });
  const esCompacto = $derived(isAndroid || pantallaChica);

  async function recargar() {
    cargando = true;
    try {
      const filas = await listarInstrumentoPlantillas();
      plantillas = filas.map(p => ({ ...p, def: parseDefinicion(p.definicion) }));
    } catch (e) {
      console.error("[Plantillas] Error cargando:", e);
    } finally {
      cargando = false;
    }
  }
  recargar();

  /**
   * Opciones del selector: el catálogo completo, no solo las asignaturas que ya
   * tienen algo. La plantilla guarda la asignatura por NOMBRE (los ids nunca
   * sincronizan), así que también se ofrece cualquier nombre referenciado por
   * una fila que ya no esté en el catálogo: si no, sus instrumentos quedarían
   * inalcanzables para verlos o editarlos.
   */
  const opcionesAsignatura = $derived.by(() => {
    const nombres = new Set<string>();
    for (const a of asignaturas) if (a.nombre) nombres.add(a.nombre);
    for (const p of plantillas) if (p.def.subject) nombres.add(p.def.subject);
    return [...nombres]
      .sort((a, b) => a.localeCompare(b, 'es'))
      .map((nombre) => ({ id: nombre, nombre }));
  });

  /** La opción elegida es una asignatura real (no "Todas" / "General"). */
  const filtroEsAsignatura = $derived(
    filtroAsignatura !== '@all' && filtroAsignatura !== '@general',
  );

  /**
   * Lo que muestra la lista. Con una asignatura concreta el criterio es el
   * mismo que usa Notas al ofrecer instrumentos: las plantillas generales
   * aplican a todas, así que filtrar por asignatura nunca esconde un
   * instrumento reutilizable.
   */
  const plantillasVisibles = $derived(
    filtroAsignatura === '@all'
      ? plantillas
      : filtroAsignatura === '@general'
        ? plantillas.filter(p => !p.def.subject)
        : plantillas.filter(p => templateFitsSubject(p.def.subject, filtroAsignatura)),
  );

  /**
   * Los presets son GLOBALES (subject ''), así que se muestran con cualquier
   * filtro. Lo único que cambia es el IDIOMA del documento: con "Ingles"
   * aparecen traducidos (No. · Student · Total · Rating Scale…).
   */
  const presetsVisibles = $derived(
    presetsForSubject(filtroEsAsignatura ? filtroAsignatura : null),
  );

  /** Idioma del documento que se está editando (lo fija la asignatura). */
  const idiomaEditor = $derived<InstrumentLanguage>(
    instrumentLanguage(filtroEsAsignatura ? filtroAsignatura : null),
  );

  function abrirCrear() {
    editandoId = 0;
    editNombre = "";
    // Sin tags de tipo: el usuario arma SU instrumento desde cero. El tipo
    // queda fijo en la BD (columna legada) pero ya no se elige ni se muestra.
    editTipo = "escala";
    // La cuadrícula inicial sale en el idioma de la asignatura filtrada: un
    // instrumento de inglés nace en inglés, sin tener que traducir celda a
    // celda. El texto queda guardado literal (así lo consume la BD y D1).
    editDef = defaultDefinicion("escala", idiomaEditor);
    // Al crear desde el filtro, la asignatura elegida es la asignatura de la
    // plantilla: si no, el usuario termina con un instrumento "General" sin
    // querer y tiene que ir a corregirlo al editor.
    if (filtroEsAsignatura) editDef = { ...editDef, subject: filtroAsignatura };
    selR = 0; selC = 0;
    editando = true;
  }

  function abrirEditar(p: FilaUI) {
    editandoId = p.id;
    editNombre = p.nombre;
    editTipo = p.tipo;
    // El fallback del tipo sigue el idioma de la plantilla guardada.
    editDef = { ...defaultDefinicion(p.tipo, instrumentLanguage(p.def.subject)), ...p.def };
    selR = 0; selC = 0;
    editando = true;
  }

  function cerrarEditor() {
    editando = false;
  }

  // ════════════════ Cuadrícula tipo Excel ════════════════

  const grid = (): PlantillaGrid => editDef.grid ?? gridPresetChecklist(instrumentLanguage(editDef.subject));

  function mutarGrid(fn: (g: PlantillaGrid) => void) {
    const g = { ...grid(), celdas: { ...grid().celdas } };
    fn(g);
    editDef = { ...editDef, grid: g };
  }

  const kOf = (r: number, c: number): string => `${r}:${c}`;

  /** Posiciones CUBIERTAS por un merge (claves "r:c" → celda dueña). */
  function cubiertos(g: PlantillaGrid): Map<string, [number, number]> {
    const m = new Map<string, [number, number]>();
    for (const [k, cel] of Object.entries(g.celdas)) {
      const [r, c] = k.split(":").map(Number);
      const cs = cel.cs ?? 1;
      const rs = cel.rs ?? 1;
      for (let rr = r; rr < Math.min(r + rs, g.filas); rr++) {
        for (let cc = c; cc < Math.min(c + cs, g.cols); cc++) {
          if (rr !== r || cc !== c) m.set(`${rr}:${cc}`, [r, c]);
        }
      }
    }
    return m;
  }

  function setCeldaVal(r: number, c: number, v: string) {
    const g = grid();
    mutarGrid(cg => { cg.celdas[kOf(r, c)] = { ...cg.celdas[kOf(r, c)] ?? { v: "" }, v }; });
    void g;
  }

  /** Fusiona la celda seleccionada: → derecha, ↓ abajo, o deshacer. */
  function fusionar(dir: "der" | "ab" | "no") {
    const g = grid();
    const key = kOf(selR, selC);
    const cel = g.celdas[key];
    if (dir === "no") {
      mutarGrid(cg => {
        const c2 = { ...cel };
        delete c2.cs; delete c2.rs;
        if (!c2.v) delete cg.celdas[key]; else cg.celdas[key] = c2;
      });
      return;
    }
    // La celda destino no debe estar ya cubierta por otro merge.
    const cov = cubiertos(g);
    if (cov.has(key)) return;
    if (dir === "der") {
      const nuevoCs = Math.min((cel?.cs ?? 1) + 1, g.cols - selC);
      mutarGrid(cg => {
        cg.celdas[key] = { ...(cel ?? { v: "" }), cs: nuevoCs };
        // Al expandir se pierde la celda engranada debajo.
        for (let cc = selC + 1; cc < selC + nuevoCs; cc++) {
          const kk = kOf(selR, cc);
          if (!cov.has(kk)) delete cg.celdas[kk];
        }
      });
      return;
    }
    const nuevoRs = Math.min((cel?.rs ?? 1) + 1, g.filas - selR);
    mutarGrid(cg => {
      cg.celdas[key] = { ...(cel ?? { v: "" }), rs: nuevoRs };
      for (let rr = selR + 1; rr < selR + nuevoRs; rr++) {
        const kk = kOf(rr, selC);
        if (!cov.has(kk)) delete cg.celdas[kk];
      }
    });
  }

  function toggleFilaEstudiantes() {
    mutarGrid(cg => {
      cg.filaEstudiantes = cg.filaEstudiantes === selR ? -1 : selR;
    });
  }

  function addFila() {
    mutarGrid(cg => { cg.filas += 1; });
  }

  function delFila(r: number) {
    const g = grid();
    if (g.filas <= 1) return;
    mutarGrid(cg => {
      const nd: Record<string, GridCelda> = {};
      for (const [kk, celOrig] of Object.entries(cg.celdas)) {
        const cel = { ...celOrig };
        let [rr, cc] = kk.split(":").map(Number);
        const rs = cel.rs ?? 1;
        // Fila borrada dentro del merge: recortar rowspan si empieza arriba.
        if (rr === r) continue; // celda que arranca en la fila borrada
        if (rr < r && rr + rs > r) cel.rs = rs - 1; // merge cruzaba la fila
        if (rr > r) rr -= 1;
        nd[`${rr}:${cc}`] = cel;
      }
      cg.celdas = nd;
      cg.filas -= 1;
      if (cg.filaEstudiantes === r) cg.filaEstudiantes = -1;
      else if (cg.filaEstudiantes > r) cg.filaEstudiantes -= 1;
      if (selR >= cg.filas) selR = Math.max(0, cg.filas - 1);
    });
  }

  function addCol() {
    mutarGrid(cg => { cg.cols += 1; });
  }

  function delCol(c: number) {
    const g = grid();
    if (g.cols <= 1) return;
    mutarGrid(cg => {
      const nd: Record<string, GridCelda> = {};
      for (const [kk, celOrig] of Object.entries(cg.celdas)) {
        const cel = { ...celOrig };
        let [rr, cc] = kk.split(":").map(Number);
        const cs = cel.cs ?? 1;
        if (cc === c) continue;
        if (cc < c && cc + cs > c) cel.cs = cs - 1; // merge cruzaba la col
        if (cc > c) cc -= 1;
        nd[`${rr}:${cc}`] = cel;
      }
      cg.celdas = nd;
      cg.cols -= 1;
      if (selC >= cg.cols) selC = Math.max(0, cg.cols - 1);
    });
  }

  /** Conmuta la fila seleccionada como fila de estudiantes (toggle). */

  async function guardar() {
    if (!editNombre.trim()) {
      await bridge.emit("show-toast", { message: t('pl.err.nombre'), type: "warning" });
      return;
    }
    // Names are the D1 sync key, but the local table has no UNIQUE constraint.
    const dup = plantillas.find(p => p.id !== editandoId && p.nombre.trim().toLowerCase() === editNombre.trim().toLowerCase());
    if (dup) {
      await bridge.emit("show-toast", { message: t('pl.err.nombreDuplicado'), type: "warning" });
      return;
    }
    guardando = true;
    try {
      const saved = await guardarInstrumentoPlantilla({
        id: editandoId,
        nombre: editNombre,
        tipo: editTipo,
        definicion: editDef,
      });
      onDataChange("instrumento_plantilla", { immediate: true });
      editando = false;
      await recargar();
      await bridge.emit("show-toast", { message: t('pl.ok.guardada', { n: saved.nombre }), type: "success" });
    } catch (e) {
      console.error("[Plantillas] Error guardando:", e);
      await bridge.emit("show-toast", { message: t('pl.err.guardar', { msg: String(e) }), type: "error" });
    } finally {
      guardando = false;
    }
  }

  async function eliminar(p: FilaUI) {
    if (borrandoId) return;
    const ok = await bridge.dialog.ask(t('pl.confirmar.borrar', { n: p.nombre }), {
      title: t('pl.confirmar.titulo'),
      kind: "warning",
      okLabel: t('comun.eliminar'),
      cancelLabel: t('comun.cancelar'),
    });
    if (!ok) return;
    borrandoId = p.id;
    try {
      await eliminarInstrumentoPlantilla(p.id);
      onDataChange("instrumento_plantilla", { immediate: true });
      await recargar();
      await bridge.emit("show-toast", { message: t('pl.ok.borrada'), type: "success" });
    } catch (e) {
      console.error("[Plantillas] Error borrando:", e);
      await bridge.emit("show-toast", { message: t('pl.err.borrar', { msg: String(e) }), type: "error" });
    } finally {
      borrandoId = 0;
    }
  }

  // ════════════════ Iconos SVG (nada de emojis) ════════════════
  // Todos los glifos usan la misma caja 24×24, trazo (`stroke`) y
  // `currentColor`: así heredan el color del texto donde se insertan.
  const SVG = (paths: string, w = 16) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${w}" height="${w}" aria-hidden="true">${paths}</svg>`;

  const ICO = {
    plus: SVG('<path d="M12 5v14M5 12h14"/>'),
    eye: SVG('<path d="M2.6 12S6.1 5.8 12 5.8 21.4 12 21.4 12 17.9 18.2 12 18.2 2.6 12 2.6 12z"/><circle cx="12" cy="12" r="2.9"/>'),
    pencil: SVG('<path d="M12.4 20.5H21"/><path d="M16.4 3.9a2.1 2.1 0 0 1 3 3L8.6 17.7 4 19l1.3-4.6z"/>'),
    trash: SVG('<path d="M3.6 6.5h16.8"/><path d="M8.6 6.5V4.9A1.9 1.9 0 0 1 10.5 3h3a1.9 1.9 0 0 1 1.9 1.9v1.6"/><path d="M18.4 6.5 17.6 19a1.9 1.9 0 0 1-1.9 1.8H8.3A1.9 1.9 0 0 1 6.4 19L5.6 6.5"/><path d="M10.2 10.8v5.6M13.8 10.8v5.6"/>'),
    user: SVG('<circle cx="12" cy="8" r="3.3"/><path d="M4.8 20.2a7.2 7.2 0 0 1 14.4 0"/>'),
    arrowR: SVG('<path d="M4.5 12h14"/><path d="m12.5 6 6 6-6 6"/>'),
    arrowD: SVG('<path d="M12 4.5v15"/><path d="m6 13.5 6 6 6-6"/>'),
    split: SVG('<path d="M12 3.5v5.2a3 3 0 0 1-3 3H4.5"/><path d="m7.5 8.5-3 3 3 3"/><path d="M12 20.5v-5.2a3 3 0 0 1 3-3h4.5"/><path d="m16.5 9.3 3 3-3 3"/>'),
    clock: SVG('<circle cx="12" cy="12" r="8.4"/><path d="M12 7.2V12l3.1 1.9"/>'),
    check: SVG('<path d="M4.6 12.4 9.4 17.2 19.4 6.6"/>'),
    grid: SVG('<rect x="3.5" y="3.5" width="17" height="17" rx="2.6"/><path d="M3.5 9.4h17M3.5 14.9h17M9.4 3.5v17M14.9 3.5v17"/>'),
    puzzle: SVG('<path d="M10.2 3.5h3.6v2.3a1.8 1.8 0 1 1 3.6 0v.3h2.6v3.6h-.3a1.8 1.8 0 1 0 0 3.6h.3v3.6h-3.6v-.3a1.8 1.8 0 1 0-3.6 0v.3H8.4v-3.6h-.3a1.8 1.8 0 1 1 0-3.6h.3V6.1h1.8z"/>'),
  };

  /** Etiqueta del tipo de instrumento (cotejo / escala / rúbrica). */
  function tipoLabel(tipo: string): string {
    return INSTRUMENTO_OPS.find(o => o.id === tipo)?.label ?? tipo;
  }

  // ════════════════ Vista previa (modal dentro de la app) ════════════════
  // Refleja el MISMO render que el PDF/Excel (tokens, colores del sistema,
  // columnas eliminadas y franja separadora en cualitativo), pero como tabla
  // HTML y con datos FICTICIOS: no toca la BD ni genera archivos.
  interface EscalaItem { id: string; nombre: string; color: string; minimo: number; }

  const ESCALA_FALLBACK: EscalaItem[] = [
    { id: "AA", nombre: "Aprendizaje Avanzado", color: "#22c55e", minimo: 90 },
    { id: "AS", nombre: "Aprendizaje Satisfactorio", color: "#3b82f6", minimo: 70 },
    { id: "AF", nombre: "Aprendizaje Fundamental", color: "#eab308", minimo: 50 },
    { id: "AI", nombre: "Aprendizaje Inicial", color: "#ef4444", minimo: 0 },
  ];

  const escalaEfectiva = $derived(calificaciones.length ? calificaciones : ESCALA_FALLBACK);

  interface PvCelda { v: string; cs: number; rs: number; centrar: boolean; color?: string; sep: boolean; }
  interface PvFila { celdas: PvCelda[]; est: boolean; }
  interface PvDoc {
    titulo: string; subtitulo: string; chips: string[];
    corte: string; indicador: string; intro: string; leyenda: string; filas: PvFila[];
  }

  // Factor de puntos por sigla (misma convención que el sistema: notaMapping).
  const PESO_LETRA: Record<string, number> = { AA: 1, AS: 0.85, AF: 0.65, AI: 0.4 };

  /** Total Criterio de ejemplo: "pts (sigla)". La regla es que los 3 criterios
   *  de un indicador SUMAN 20 — no 20 cada uno. */
  function tcDe(puntajeMax: number, letra: string): string {
    if (!letra) return "";
    return `${Math.round(puntajeMax * (PESO_LETRA[letra] ?? 0))} (${letra})`;
  }

  /** Sigla resultante para un % según los mínimos configurados. */
  function siglaPorPct(pct: number, escala: EscalaItem[]): string {
    for (const id of ["AA", "AS", "AF", "AI"]) {
      const c = escala.find(e => e.id.toUpperCase() === id);
      if (c && pct >= c.minimo) return id;
    }
    return "AI";
  }

  function construirPreview(def: PlantillaDefinicion, cualitativo: boolean): PvDoc {
    // El idioma del documento lo decide su asignatura: la cuadrícula inicial y
    // el encabezado fijo salen en inglés solo para inglés (los valores de
    // ejemplo siguen el idioma de la app: son datos simulados, no encabezados).
    const L = labelsForSubject(def.subject);
    const g = def.grid ?? gridPresetChecklist(instrumentLanguage(def.subject));
    const sinAI = cualitativo;
    const escala = escalaEfectiva;
    const sx = coloresSexo();
    const colores: InstrumentoColores = {
      porLetra: Object.fromEntries(escala.map(e => [e.id, e.color])),
      sexoM: sx.m,
      sexoF: sx.f,
      escala: escala.map(e => ({ id: e.id, nombre: e.nombre, minimo: e.minimo })),
    };

    // Mismo colapso de columnas que los generadores reales (AI + Total fuera;
    // las TC quedan como franja separadora entre criterios).
    const { quitar, separador: sepOld } = columnasCualitativo(g, sinAI);
    const kept: number[] = [];
    for (let c = 0; c < g.cols; c++) if (!quitar.has(c)) kept.push(c);
    const newIdx = new Map<number, number>();
    kept.forEach((oc, i) => newIdx.set(oc, i));
    const sepOut = new Set<number>();
    for (const c of sepOld) { const i = newIdx.get(c); if (i !== undefined) sepOut.add(i); }

    const metaSel: Record<string, string> = {
      COLEGIO: t('pl.preview.colegio'),
      GRADO: t('pl.preview.grado'),
      SECCION: 'A',
      ASIGNATURA: t('pl.preview.asignatura'),
      CORTE: t('pl.preview.corte'),
      ANO: '2026',
    };
    const base: TokenDatos = {
      metaSel,
      sinAI,
      indN: 1,
      indDesc: t('pl.preview.ind'),
      criterios: [1, 2, 3].map(n => `${t('pl.preview.crit')} ${n}`),
    };

    const nombres = ['Ana García', 'Luis Martínez', 'María López', 'Pedro Ramírez', 'Sofía Torres', 'Diego Fernández'];
    const sexos = ['F', 'M', 'F', 'M', 'F', 'M'];
    // Puntaje máximo por criterio: suman 20 (regla del sistema).
    const MAX_CRIT = [7, 7, 6];
    // Notas de ejemplo por estudiante (sin AI: sirven también en cualitativo).
    const LETRAS = [
      ['AA', 'AA', 'AA'],
      ['AA', 'AS', 'AS'],
      ['AS', 'AS', 'AF'],
      ['AS', 'AF', 'AF'],
      ['AF', 'AF', 'AF'],
      ['AA', 'AA', 'AS'],
    ];
    const estDe = (i: number) => {
      const letritas = LETRAS[i];
      const tcs = letritas.map((l, k) => tcDe(MAX_CRIT[k], l));
      const pts = letritas.reduce((s, l, k) => s + Math.round(MAX_CRIT[k] * (PESO_LETRA[l] ?? 0)), 0);
      const sigla = siglaPorPct((pts / 20) * 100, escala);
      return { n: i + 1, nombre: nombres[i], letras: letritas, valoracion: sigla, total: `${pts} ${sigla}`, tcs };
    };

    const celdaDe = (r: number, est?: ReturnType<typeof estDe>, sexo?: string): PvCelda[] => {
      const d: TokenDatos = est ? { ...base, est } : base;
      const out: { c0: number; c: PvCelda }[] = [];
      for (const [k, cel] of Object.entries(g.celdas)) {
        const [rr, oldC0] = k.split(":").map(Number);
        if (rr !== r) continue;
        const oldCs = Math.min(cel.cs ?? 1, g.cols - oldC0);
        const span: number[] = [];
        for (let cc = oldC0; cc < oldC0 + oldCs; cc++) if (!quitar.has(cc)) span.push(cc);
        if (span.length === 0) continue;
        const raw = cel.v ?? '';
        const esSep = (cel.cs ?? 1) === 1 && sepOld.has(oldC0);
        const texto = esSep ? '' : resolverTokens(raw, d);
        out.push({
          c0: newIdx.get(span[0])!,
          c: {
            v: texto,
            cs: span.length,
            rs: cel.rs ?? 1,
            centrar: est ? centrarCelda(raw) : true,
            color: est ? colorDeCelda(raw, texto, colores, sexo) : undefined,
            sep: esSep,
          },
        });
      }
      return out.sort((a, b) => a.c0 - b.c0).map(x => x.c);
    };

    const filas: PvFila[] = [];
    for (let r = 0; r < g.filas; r++) {
      if (r === g.filaEstudiantes) {
        for (let i = 0; i < nombres.length; i++) filas.push({ celdas: celdaDe(r, estDe(i), sexos[i]), est: true });
      } else {
        filas.push({ celdas: celdaDe(r), est: false });
      }
    }

    const intro = (def.textoIntro || '').trim();
    // Leyenda: la personalizada o la de la CONFIGURACIÓN real (sigla + nombre +
    // mínimo). No se traduce: son datos (igual que los encabezados de PDF).
    const leyenda = (def.leyenda || '').trim() || leyendaEscalaConfig(colores.escala, sinAI);
    return {
      titulo: (def.titulo || '').trim() || L.instrument,
      subtitulo: `${metaSel.COLEGIO} — ${metaSel.GRADO}-${metaSel.SECCION}`,
      chips: [
        `${L.subject}: ${metaSel.ASIGNATURA}`,
        `${L.year}: ${metaSel.ANO}`,
        `${L.date}: ${fechaHoyDDMM()}`,
      ],
      corte: `${L.term}: ${metaSel.CORTE}`,
      indicador: `${L.indicator} 1: ${t('pl.preview.ind')}`,
      intro,
      leyenda,
      filas,
    };
  }

  function vistaPrevia(def: PlantillaDefinicion) {
    previewDef = def;
    previewCualitativo = false;
    previewAbierto = true;
  }
  function cerrarPrevia() { previewAbierto = false; }

  function cambiar<K extends keyof PlantillaDefinicion>(k: K, v: PlantillaDefinicion[K]) {
    editDef = { ...editDef, [k]: v };
  }

  // ════════════════ Tokens de la cuadrícula ════════════════
  // El selector de tokens es `SelectMac` (popover propio): un `<select>`
  // nativo se pinta como popup del sistema en Android y dispara un `click`
  // sintético que cierra el modal (GOTCHA "select fantasma").
  let tokenSel = $state("");

  const TOKENS = $derived<{ id: string; nombre: string }[]>([
    { id: '{COLEGIO}', nombre: t('pl.tok.colegio') },
    { id: '{GRADO}', nombre: t('pl.tok.grado') },
    { id: '{SECCION}', nombre: t('pl.tok.seccion') },
    { id: '{ASIGNATURA}', nombre: t('pl.tok.asignatura') },
    { id: '{CORTE}', nombre: t('pl.tok.corte') },
    { id: '{ANO}', nombre: t('pl.tok.ano') },
    { id: '{FECHA}', nombre: t('pl.tok.fecha') },
    { id: '{IND_N}', nombre: t('pl.tok.indN') },
    { id: '{IND_DESC}', nombre: t('pl.tok.indDesc') },
    ...[1, 2, 3].map(n => ({ id: `{CRIT_${n}}`, nombre: `${t('pl.tok.crit')} ${n}` })),
    ...[1, 2, 3].map(n => ({ id: `{LETRA_${n}}`, nombre: `${t('pl.tok.letra')} ${n}` })),
    ...[1, 2, 3].map(n => ({ id: `{TC_${n}}`, nombre: `${t('pl.tok.tc')} ${n}` })),
    { id: '{N}', nombre: t('pl.tok.num') },
    { id: '{ESTUDIANTE}', nombre: t('pl.tok.estudiante') },
    { id: '{TOTAL}', nombre: t('pl.tok.total') },
    { id: '{NF}', nombre: t('pl.tok.nf') },
    { id: '{AA}', nombre: t('pl.tok.aa') },
    { id: '{AS}', nombre: t('pl.tok.as') },
    { id: '{AF}', nombre: t('pl.tok.af') },
    { id: '{AI}', nombre: t('pl.tok.ai') },
  ]);

  /** Inserta el token elegido al final del texto de la celda seleccionada. */
  function insertarToken(tk: string) {
    if (!tk) return;
    setCeldaVal(selR, selC, ((grid().celdas[kOf(selR, selC)]?.v ?? '') || '') + tk);
    tokenSel = '';
  }

  // Back de Android: cierra el modal abierto. Como la vista previa puede abrirse
  // ENCIMA del editor, se registra un solo handler y la vista previa tiene
  // prioridad (así un back cierra la previa y el siguiente cierra el editor).
  $effect(() => {
    if (!isAndroid) return;
    if (!editando && !previewAbierto) return;
    if (previewAbierto) {
      return registerBackHandler(() => { cerrarPrevia(); return true; });
    }
    return registerBackHandler(() => { cerrarEditor(); return true; });
  });
</script>

<!-- ── Lista de plantillas ── -->
<div class="category-card pl-panel" class:compacto={esCompacto}>
  <div class="category-header">
    <h3 class="pl-panel-titulo">
      <span class="pl-panel-ico">{@html ICO.puzzle}</span>
      {t('pl.titulo')}
    </h3>
  </div>
  <div class="cfg-body">
    <p class="pl-desc">{t('pl.desc')}</p>

    <!--
      Barra de trabajo: el selector de asignatura gobierna las dos listas (los
      presets de la app y las plantillas guardadas) y define la asignatura de lo
      que se cree desde aquí. Vive arriba y siempre visible: con cero plantillas
      guardadas es justo cuando hace falta elegir para cuál se trabaja.
    -->
    <div class="pl-barra">
      <div class="pl-filtro">
        <span class="pl-filtro-label">{t('pl.filtro.asignatura')}</span>
        <div class="pl-filtro-select">
          <SelectMac
            label=""
            value={filtroAsignatura}
            options={[
              { id: '@all', nombre: t('pl.filtro.todas') },
              { id: '@general', nombre: t('pl.opt.general') },
              ...opcionesAsignatura,
            ]}
            onchange={(v) => { filtroAsignatura = String(v); }} />
        </div>
      </div>
      <div class="pl-barra-der">
        {#if filtroEsAsignatura}
          <span class="pl-barra-resumen">{t('pl.filtro.aplican', { n: plantillasVisibles.length, p: presetsVisibles.length })}</span>
        {/if}
        <button class="pl-btn-crear" onclick={abrirCrear} type="button">
          <span class="pl-ico">{@html ICO.plus}</span>
          {t('pl.btn.crear')}
        </button>
      </div>
    </div>

    <!-- Built-in presets: fixed in the app code, never saved to the DB, so
         they never enter the D1 sync. Preview only. -->
    {#if presetsVisibles.length > 0}
      <div class="pl-presets">
        <div class="pl-presets-cab">
          <h4 class="pl-presets-titulo">{t('pl.presets.titulo')}</h4>
          <p class="pl-presets-desc">{t('pl.presets.desc')}</p>
        </div>
        <div class="pl-lista">
          {#each presetsVisibles as p (p.id)}
            <div class="pl-card pl-card-preset">
              <div class="pl-card-cab">
                <span class="pl-card-ico">{@html ICO.grid}</span>
                <div class="pl-card-txt">
                  <span class="pl-card-nombre">{p.nombre}</span>
                  <div class="pl-card-meta">
                    <span class="pl-chip pl-chip-preset">{t('pl.presets.badge')}</span>
                    <span class="pl-chip">{tipoLabel(p.tipo)}</span>
                    <span class="pl-chip">{t('pl.opt.general')}</span>
                  </div>
                </div>
              </div>
              <div class="pl-acciones">
                <button class="pl-btn" onclick={() => vistaPrevia(p.def)} title={t('pl.btn.preview')} type="button">
                  <span class="pl-ico">{@html ICO.eye}</span>{t('pl.btn.preview')}
                </button>
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    {#if cargando && plantillas.length === 0}
      <div class="pl-cargando">
        <span class="pl-ico">{@html ICO.clock}</span>
        {t('comun.cargando')}
      </div>
    {:else if plantillas.length === 0}
      <div class="pl-vacia">{t('pl.vacia')}</div>
    {:else if plantillasVisibles.length === 0}
      <div class="pl-vacia">{t('pl.filtro.sinResultados')}</div>
    {:else}
      <div class="pl-lista">
        {#each plantillasVisibles as p (p.id)}
          <div class="pl-card">
            <div class="pl-card-cab">
              <span class="pl-card-ico">{@html ICO.grid}</span>
              <div class="pl-card-txt">
                <span class="pl-card-nombre">{p.nombre}</span>
                <div class="pl-card-meta">
                  <span class="pl-chip">{p.def.subject || t('pl.opt.general')}</span>
                  <span class="pl-chip pl-chip-tipo">{tipoLabel(p.tipo)}</span>
                  <span class="pl-chip">{t('pl.hint.colFinal')}: {p.def.colFinal === 'total' ? t('pl.opt.total') : p.def.colFinal === 'ninguno' ? t('pl.opt.ninguno') : t('pl.opt.valoracion')}</span>
                  {#if p.def.orientacion !== 'auto'}
                    <span class="pl-chip">{p.def.orientacion === 'horizontal' ? t('pl.opt.horizontal') : t('pl.opt.vertical')}</span>
                  {/if}
                </div>
              </div>
            </div>
            <div class="pl-acciones">
              <button class="pl-btn" onclick={() => vistaPrevia(p.def)} title={t('pl.btn.preview')} type="button">
                <span class="pl-ico">{@html ICO.eye}</span>{t('pl.btn.preview')}
              </button>
              <button class="pl-btn" onclick={() => abrirEditar(p)} title={t('pl.editar')} type="button">
                <span class="pl-ico">{@html ICO.pencil}</span>{t('pl.btn.editar')}
              </button>
              <button class="pl-btn pl-btn-rojo" onclick={() => eliminar(p)} disabled={borrandoId === p.id} title={t('comun.eliminar')} type="button">
                <span class="pl-ico">{@html ICO.trash}</span>{t('pl.btn.eliminar')}
              </button>
            </div>
          </div>
        {/each}
      </div>
    {/if}
  </div>
</div>

<!-- ── Constructor: cuadrícula tipo Excel (modal) ── -->
{#if editando}
  <div class="modal-overlay" class:android={esCompacto} use:portalToBody onpointerdown={(e) => { if (e.target === e.currentTarget) cerrarEditor(); }}>
    <div class="modal-capa" class:android={esCompacto}>
      <div class="ed-head">
        <h3 class="ed-titulo">
          {editandoId ? t('pl.editor.tituloEditar') : t('pl.editor.tituloCrear')}
        </h3>
        <div class="ed-head-acciones">
          <button class="pl-btn-preview" onclick={() => vistaPrevia(editDef)} type="button">
            <span class="pl-ico">{@html ICO.eye}</span>{t('pl.editor.preview')}
          </button>
          <button class="modal-x" onclick={cerrarEditor} aria-label={t('comun.cerrar')} title={t('comun.cerrar')} type="button">
            <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg>
          </button>
        </div>
      </div>

      <!-- Nombre + orientación -->
      <div class="ed-meta">
        <div class="ed-meta-col">
          <label class="pl-label" for="pl-editor-nombre">{t('pl.editor.nombre')}</label>
          <input id="pl-editor-nombre" class="pl-input" bind:value={editNombre} placeholder={t('pl.editor.nombreEj')} />
        </div>
        <div class="ed-meta-col">
          <span class="pl-label">{t('pl.editor.subject')}</span>
          <SelectMac
            label=""
            value={editDef.subject}
            options={[
              { id: '', nombre: t('pl.opt.general') },
              ...asignaturas.map(a => ({ id: a.nombre, nombre: a.nombre })),
              ...(editDef.subject && !asignaturas.some(a => a.nombre === editDef.subject)
                ? [{ id: editDef.subject, nombre: editDef.subject }]
                : []),
            ]}
            onchange={(v) => cambiar('subject', String(v))} />
        </div>
        <div class="ed-meta-col">
          <span class="pl-label">{t('pl.editor.orientacion')}</span>
          <div class="pl-seg">
            <button class="pl-seg-btn" class:activo={editDef.orientacion === 'auto'} onclick={() => cambiar('orientacion', 'auto')} type="button">{t('pl.opt.auto')}</button>
            <button class="pl-seg-btn" class:activo={editDef.orientacion === 'horizontal'} onclick={() => cambiar('orientacion', 'horizontal')} type="button">{t('pl.opt.horizontal')}</button>
            <button class="pl-seg-btn" class:activo={editDef.orientacion === 'vertical'} onclick={() => cambiar('orientacion', 'vertical')} type="button">{t('pl.opt.vertical')}</button>
          </div>
        </div>
      </div>

      <!-- Barra de herramientas de la cuadrícula -->
      <div class="gr-toolbar">
        <button class="gr-tool" onclick={addFila} title={t('pl.grid.addFila')} type="button">
          <span class="pl-ico">{@html ICO.plus}</span>{t('pl.grid.fila')}
        </button>
        <button class="gr-tool" onclick={addCol} title={t('pl.grid.addCol')} type="button">
          <span class="pl-ico">{@html ICO.plus}</span>{t('pl.grid.col')}
        </button>
        <span class="gr-sep"></span>
        <button class="gr-tool" onclick={() => fusionar('der')} title={t('pl.grid.mDer')} type="button">
          <span class="pl-ico">{@html ICO.arrowR}</span>{t('pl.grid.fusion')}
        </button>
        <button class="gr-tool" onclick={() => fusionar('ab')} title={t('pl.grid.mAb')} type="button">
          <span class="pl-ico">{@html ICO.arrowD}</span>{t('pl.grid.fusion')}
        </button>
        <button class="gr-tool" onclick={() => fusionar('no')} title={t('pl.grid.mNo')} type="button">
          <span class="pl-ico">{@html ICO.split}</span>{t('pl.grid.desfus')}
        </button>
        <span class="gr-sep"></span>
        <button class="gr-tool" class:gr-tool-on={grid().filaEstudiantes === selR} onclick={toggleFilaEstudiantes} type="button">
          <span class="pl-ico">{@html ICO.user}</span>
          {t('pl.grid.filaEst')}
          {#if grid().filaEstudiantes === selR}<span class="pl-ico">{@html ICO.check}</span>{/if}
        </button>
        <div class="gr-token-wrap">
          <SelectMac
            label=""
            value={tokenSel}
            options={TOKENS}
            placeholder={t('pl.grid.tokens')}
            onchange={(v) => insertarToken(String(v))}
          />
        </div>
      </div>

      <!-- Cuadrícula editable en vivo -->
      <div class="gr-wrap">
        <table class="gr-tabla">
          <thead>
            <tr>
              <th class="gr-head"></th>
              {#each Array(grid().cols) as _, ci (ci)}
                <th class="gr-head" onclick={() => { selC = ci; }}>{ci + 1}</th>
              {/each}
            </tr>
          </thead>
          <tbody>
            {#each Array(grid().filas) as _, ri (ri)}
              {@const cov = cubiertos(grid())}
              <tr class:est={grid().filaEstudiantes === ri}>
                <th class="gr-head gr-head-row" class:activa={grid().filaEstudiantes === ri}
                  onclick={() => { selR = ri; }}>
                  {#if grid().filaEstudiantes === ri}
                    <span class="pl-ico">{@html ICO.user}</span>
                  {:else}
                    {ri + 1}
                  {/if}
                </th>
                {#each Array(grid().cols) as _, ci (ci)}
                  {#if !cov.has(`${ri}:${ci}`)}
                    {@const cel = grid().celdas[kOf(ri, ci)]}
                    <td colspan={cel?.cs ?? 1} rowspan={cel?.rs ?? 1}
                      class:sel={selR === ri && selC === ci}
                      class:est={grid().filaEstudiantes === ri}
                      onpointerdown={() => { selR = ri; selC = ci; }}>
                      <div class="gr-celda" contenteditable="true"
                        onblur={(e) => setCeldaVal(ri, ci, (e.currentTarget as HTMLElement).innerText)}
                        onkeydown={(e) => { if ((e as KeyboardEvent).key === 'Enter') { e.preventDefault(); (e.currentTarget as HTMLElement).blur(); } }}>
                        {cel?.v ?? ''}
                      </div>
                    </td>
                  {/if}
                {/each}
              </tr>
            {/each}
          </tbody>
        </table>
      </div>

      <!-- Borrar fila/col de la selección -->
      <div class="ed-borrar">
        <button class="gr-tool gr-tool-rojo" onclick={() => delFila(selR)} disabled={grid().filas <= 1} type="button">
          <span class="pl-ico">{@html ICO.trash}</span>{t('pl.grid.delFila')}
        </button>
        <button class="gr-tool gr-tool-rojo" onclick={() => delCol(selC)} disabled={grid().cols <= 1} type="button">
          <span class="pl-ico">{@html ICO.trash}</span>{t('pl.grid.delCol')}
        </button>
        <span class="ed-borrar-spacer"></span>
        <span class="ed-selpos">{t('pl.grid.selpos')} {selR + 1}×{selC + 1}</span>
      </div>

      <div class="ed-pie">
        <button onclick={cerrarEditor} class="pl-btn-cancelar" type="button">{t('comun.cancelar')}</button>
        <button onclick={guardar} disabled={guardando} class="pl-btn-guardar" type="button">
          {guardando ? t('comun.guardando') : t('comun.guardar')}
        </button>
      </div>
    </div>
  </div>
{/if}

<!-- ── Vista previa: modal dentro de la app, con datos de ejemplo ── -->
{#if previewAbierto && previewDef}
  {@const pv = construirPreview(previewDef, previewCualitativo)}
  <div class="modal-overlay" class:android={esCompacto} use:portalToBody onpointerdown={(e) => { if (e.target === e.currentTarget) cerrarPrevia(); }}>
    <div class="modal-capa pv-capa" class:android={esCompacto}>
      <div class="pv-head">
        <h3 class="pv-head-titulo">{t('pl.preview.titulo')}</h3>
        <div class="pv-toggle">
          <button class:activo={!previewCualitativo} onclick={() => { previewCualitativo = false; }} type="button">{t('pl.preview.cuantitativo')}</button>
          <button class:activo={previewCualitativo} onclick={() => { previewCualitativo = true; }} type="button">{t('pl.preview.cualitativo')}</button>
        </div>
        <button class="modal-x" onclick={cerrarPrevia} aria-label={t('comun.cerrar')} title={t('comun.cerrar')} type="button">
          <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg>
        </button>
      </div>
      <div class="pv-scroll">
        <div class="pv-hoja">
          <div class="pv-titulo">{pv.titulo}</div>
          <div class="pv-sub">{pv.subtitulo}</div>
          <div class="pv-chips">
            {#each pv.chips as chip, i (i)}
              <span class="pv-chip" class:chip-azul={i === 0} class:chip-rosa={i === 1} class:chip-gris={i === 2}>{chip}</span>
            {/each}
          </div>
          <div class="pv-corte">{pv.corte}</div>
          <div class="pv-ind">{pv.indicador}</div>
          {#if pv.intro}<div class="pv-intro">{pv.intro}</div>{/if}
          <table class="pv-tabla">
            <tbody>
              {#each pv.filas as f, fi (fi)}
                <tr class:est={f.est}>
                  {#each f.celdas as c, ci (ci)}
                    <td colspan={c.cs} rowspan={c.rs}
                      class:izq={!c.centrar}
                      class:sep={c.sep}
                      style={c.color ? 'color:' + c.color : ''}>{c.v}</td>
                  {/each}
                </tr>
              {/each}
            </tbody>
          </table>
          {#if pv.leyenda}<div class="pv-leyenda">{pv.leyenda}</div>{/if}
        </div>
      </div>
    </div>
  </div>
{/if}

<style>
  /* ══ Panel general ══ */
  .pl-panel {
    border-left: 3px solid var(--primary-color);
    padding: 1.1rem 1.2rem 1.2rem;
  }
  .pl-panel-titulo {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    color: var(--text-primary);
  }
  .pl-panel-ico {
    display: inline-flex;
    color: var(--primary-color);
  }
  .cfg-body { padding: 0.9rem 0 0; }

  .pl-desc {
    margin: 0 0 1rem;
    color: var(--text-secondary);
    font-size: 0.85rem;
    line-height: 1.5;
  }

  /* Barra: selector de asignatura a la izquierda, resumen + Crear a la derecha */
  .pl-barra {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    flex-wrap: wrap;
    margin: 0 0 0.95rem;
  }
  .pl-barra .pl-filtro { margin: 0; }
  .pl-barra-der {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    flex-wrap: wrap;
    margin-left: auto;
  }
  .pl-barra-resumen {
    color: var(--text-muted);
    font-size: 0.72rem;
    line-height: 1.35;
  }

  /* Built-in presets (read-only) */
  .pl-presets {
    margin: 0 0 1rem;
    padding: 0.85rem 0.9rem 0.9rem;
    border: 1px dashed var(--border);
    border-radius: var(--radius);
    background: var(--bg-tertiary);
  }
  .pl-presets-cab { margin-bottom: 0.7rem; }
  .pl-presets-titulo {
    margin: 0 0 0.2rem;
    color: var(--text-primary);
    font-size: 0.82rem;
    font-weight: 650;
    letter-spacing: -0.01em;
  }
  .pl-presets-desc {
    margin: 0;
    color: var(--text-muted);
    font-size: 0.72rem;
    line-height: 1.45;
  }
  .pl-chip-preset {
    color: var(--purple);
    border-color: color-mix(in srgb, var(--purple) 35%, transparent);
    background: color-mix(in srgb, var(--purple) 10%, transparent);
  }
  .pl-filtro {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin: 0 0 0.85rem;
  }
  .pl-filtro-label {
    flex: none;
    color: var(--text-muted);
    font-size: 0.7rem;
    font-weight: 600;
    letter-spacing: 0.02em;
    text-transform: uppercase;
  }
  .pl-filtro-select { flex: 1; max-width: 260px; min-width: 0; }

  .pl-btn-crear {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.55rem 1.1rem;
    border: none;
    border-radius: var(--radius-sm);
    background: var(--primary-color);
    color: #fff;
    font-family: inherit;
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: background 0.13s ease, transform 0.13s ease, box-shadow 0.13s ease;
  }
  .pl-btn-crear:hover { background: var(--primary-hover); box-shadow: var(--shadow); }
  .pl-btn-crear:active { transform: translateY(1px); }

  .pl-cargando {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.45rem;
    padding: 1.5rem 0;
    color: var(--text-muted);
    font-size: 0.8rem;
  }

  .pl-vacia {
    text-align: center;
    padding: 2rem 1rem;
    color: var(--text-secondary);
    font-size: 0.85rem;
    line-height: 1.5;
    border: 1px dashed var(--border);
    border-radius: var(--radius);
    background: var(--bg-hover);
  }

  /* ── Android: compacto (mismo lenguaje de Debug/Info/Calificaciones) ──
     La cabecera del .category-card SE CONSERVA (único título de la sección). */
  .pl-panel.compacto { padding: 0.85rem; }
  .pl-panel.compacto .cfg-body { padding: 0.5rem 0 0; }
  .pl-panel.compacto .category-header { margin-bottom: 0.7rem; }
  .pl-panel.compacto .category-header h3 { font-size: 1.05rem; }

  /* ══ Tarjetas de plantilla ══ */
  .pl-lista {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 290px), 1fr));
    gap: 0.75rem;
  }
  .pl-card {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 0.85rem;
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-sm);
    transition: border-color 0.14s ease, box-shadow 0.14s ease;
  }
  .pl-card:hover { border-color: var(--card-hover-border); box-shadow: var(--shadow); }

  .pl-card-cab { display: flex; align-items: flex-start; gap: 0.6rem; min-width: 0; }
  .pl-card-ico {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: 32px;
    height: 32px;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    border: 1px solid var(--border-light);
    color: var(--primary-color);
  }
  .pl-card-txt { display: flex; flex-direction: column; gap: 0.35rem; min-width: 0; flex: 1; }
  .pl-card-nombre {
    color: var(--text-primary);
    font-size: 0.92rem;
    font-weight: 600;
    letter-spacing: -0.01em;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pl-card-meta { display: flex; flex-wrap: wrap; gap: 0.3rem; }

  .pl-chip {
    display: inline-flex;
    align-items: center;
    padding: 0.15rem 0.5rem;
    border-radius: 999px;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    color: var(--text-secondary);
    font-size: 11px;
    font-weight: 600;
    line-height: 1.5;
    white-space: nowrap;
  }
  .pl-chip-tipo { color: var(--primary-color); border-color: var(--border-hover); }

  .pl-acciones { display: flex; flex-wrap: wrap; gap: 0.4rem; }
  .pl-btn {
    flex: 1 1 auto;
    min-width: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.35rem;
    padding: 0.45rem 0.6rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.78rem;
    font-weight: 600;
    white-space: nowrap;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease, color 0.13s ease;
  }
  .pl-btn:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .pl-btn:disabled { opacity: 0.5; cursor: not-allowed; }
  .pl-btn-rojo { color: var(--danger); }
  .pl-btn-rojo:hover { background: var(--bg-hover); border-color: var(--danger); }

  .pl-btn-preview {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.45rem 0.9rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.78rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease;
  }
  .pl-btn-preview:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .pl-btn-preview:disabled { opacity: 0.6; cursor: not-allowed; }

  /* Íconos un poco más grandes que el texto: se leen de un vistazo. */
  .pl-ico {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    line-height: 1;
    color: currentColor;
  }
  .pl-ico :global(svg) { width: 16px; height: 16px; }

  /* ══ Controles del editor ══ */
  .pl-label {
    display: block;
    margin: 0 0 0.3rem;
    font-size: 0.65rem;
    letter-spacing: 0.4px;
    text-transform: uppercase;
    color: var(--text-muted);
    font-weight: 600;
  }
  .pl-input {
    width: 100%;
    box-sizing: border-box;
    padding: 0.5rem 0.65rem;
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.85rem;
    outline: none;
    transition: border-color 0.13s ease, box-shadow 0.13s ease;
  }
  .pl-input:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  .pl-seg { display: flex; gap: 0.3rem; flex-wrap: wrap; }
  .pl-seg-btn {
    padding: 0.42rem 0.7rem;
    border-radius: var(--radius-sm);
    font-family: inherit;
    font-size: 0.74rem;
    font-weight: 600;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.13s ease, color 0.13s ease, border-color 0.13s ease;
  }
  .pl-seg-btn:hover { background: var(--bg-hover); color: var(--text-primary); }
  .pl-seg-btn.activo {
    background: var(--primary-light);
    border-color: var(--primary-color);
    color: var(--primary-color);
  }

  /* ══ Modal (macOS) ══ */
  .modal-overlay {
    position: fixed;
    inset: 0;
    z-index: 2000;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: max(1rem, env(safe-area-inset-top)) max(1rem, env(safe-area-inset-right))
      max(1rem, env(safe-area-inset-bottom)) max(1rem, env(safe-area-inset-left));
    overflow-y: auto;
    overscroll-behavior: contain;
    background: var(--modal-overlay);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
  }
  .modal-capa {
    box-sizing: border-box;
    background: var(--bg-elevated);
    backdrop-filter: saturate(180%) blur(24px);
    -webkit-backdrop-filter: saturate(180%) blur(24px);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    padding: 1.1rem 1.3rem 1.3rem;
    width: min(1050px, 97vw);
    max-height: calc(100dvh - 2rem);
    overflow-y: auto;
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
  }

  /* Header del constructor (antes con estilos inline que no envolvían: en un
     teléfono el título + Vista previa + ✕ se desbordaban a lo ancho). */
  .ed-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    flex-wrap: wrap;
    margin-bottom: 0.8rem;
  }
  .ed-titulo {
    margin: 0;
    color: var(--text-primary);
    font-size: 1.05rem;
    font-weight: 600;
    letter-spacing: -0.01em;
  }
  .ed-head-acciones { display: flex; align-items: center; gap: 0.5rem; margin-left: auto; }

  .ed-meta {
    display: flex;
    gap: 0.6rem;
    flex-wrap: wrap;
    margin-bottom: 0.7rem;
  }
  .ed-meta-col { min-width: 200px; flex: 1; }

  .ed-borrar { display: flex; gap: 0.5rem; margin-top: 0.5rem; align-items: center; }
  .ed-borrar-spacer { flex: 1; }
  .ed-selpos { color: var(--text-muted); font-size: 0.68rem; }

  .ed-pie { display: flex; justify-content: flex-end; gap: 0.6rem; margin-top: 0.9rem; }

  /* ── Pantalla chica (teléfono): modales a pantalla completa ──
     Con `padding:1rem` en el overlay sobraban márgenes y el header se
     desbordaba. A ancho completo se aprovecha cada píxel y el contenido
     interno (toolbar/cuadrícula/hoja) scrollea. */
  .modal-overlay.android { padding: 0.4rem; }
  .modal-capa.android {
    width: 100%;
    max-width: 100%;
    max-height: 100%;
    border-radius: var(--radius);
    padding: 0.8rem;
  }
  .modal-capa.android .ed-head { margin-bottom: 0.6rem; }
  /* Toolbar más densa: los botones se quedan en menos líneas. */
  .modal-capa.android .gr-toolbar { padding: 0.4rem; gap: 0.3rem; }
  .modal-capa.android .gr-tool { padding: 0.3rem 0.5rem; font-size: 0.68rem; }
  .modal-capa.android .gr-token-wrap { width: 150px; }
  .modal-capa.android .pl-btn-cancelar,
  .modal-capa.android .pl-btn-guardar { padding: 0.6rem 1rem; }
  /* Guardar/Cancelar pegados al fondo del modal (que ahora es toda la pantalla
     y scrollea): sin esto quedaban al final del scroll, tras la cuadrícula. */
  .modal-capa.android .ed-pie {
    position: sticky;
    bottom: 0;
    margin-top: 0.7rem;
    padding: 0.5rem 0 0.2rem;
    background: var(--bg-elevated);
  }
  /* La cuadrícula deja de repartir columnas a lo ancho del teléfono (quedaban
     ilegibles) y las dimensiona a su CONTENIDO: los tokens se leen y el riel
     horizontal de .gr-wrap sigue disponible. */
  .modal-capa.android .gr-tabla { table-layout: auto; width: max-content; min-width: 100%; }
  .modal-capa.android .gr-tabla td { min-width: 3.6rem; }
  .modal-capa.android .gr-head { width: auto; min-width: 1.8rem; }
  .modal-capa.android .gr-celda { font-size: 0.78rem; }
  /* Hoja de la vista previa: menos padding para ganar ancho útil. */
  .modal-capa.android .pv-hoja { padding: 0.8rem 0.7rem; }
  .modal-capa.android .pv-head { gap: 0.4rem; }
  /* Encabezado de la hoja más chico. */
  .modal-capa.android .pv-chips { gap: 0.3rem; }
  .modal-capa.android .pv-chip { font-size: 0.62rem; }

  /* ══ Vista previa: "hoja" clara dentro del modal ══
     La HOJA imita el papel impreso: por eso conserva sus colores propios
     (no son tokens del design system, son el documento que se generará). */
  .pv-capa { width: min(1100px, 97vw); }
  .pv-head {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin-bottom: 0.8rem;
    flex-wrap: wrap;
  }
  .pv-head-titulo {
    margin: 0;
    color: var(--text-primary);
    font-size: 1.05rem;
    font-weight: 600;
    letter-spacing: -0.01em;
  }
  .pv-toggle {
    display: inline-flex;
    margin-left: auto;
    border-radius: var(--radius-sm);
    overflow: hidden;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
  }
  .pv-toggle button {
    padding: 0.34rem 0.7rem;
    font-family: inherit;
    font-size: 0.72rem;
    font-weight: 600;
    cursor: pointer;
    border: none;
    background: transparent;
    color: var(--text-secondary);
    transition: background 0.13s ease, color 0.13s ease;
  }
  .pv-toggle button.activo { background: var(--primary-light); color: var(--primary-color); }

  .pv-scroll { overflow: auto; border-radius: var(--radius); }
  .pv-hoja {
    /* `width:max-content` + `min-width:100%`: la HOJA (el fondo blanco) mide el
       ancho de su CONTENIDO, no el del viewport del scroll. Sin esto, al
       desplazarse a la derecha (la tabla de 18 columnas es más ancha) aparecía el
       fondo oscuro a la derecha de la hoja. `border-box` evita que su padding
       sume un scroll de más. */
    box-sizing: border-box;
    width: max-content;
    min-width: 100%;
    background: #f8fafc;
    color: #0f172a;
    padding: 1.3rem 1.5rem;
    border-radius: var(--radius);
  }
  .pv-titulo { text-align: center; font-size: 1.05rem; font-weight: 800; color: #065f46; }
  .pv-sub { text-align: center; font-size: 0.78rem; color: #374151; margin-top: 0.15rem; }
  .pv-chips { display: flex; gap: 0.4rem; flex-wrap: wrap; margin-top: 0.55rem; }
  .pv-chip { font-size: 0.66rem; font-weight: 700; padding: 0.2rem 0.55rem; border-radius: 999px; border: 1px solid transparent; }
  .pv-chip.chip-azul { background: #dbeafe; color: #1e40af; border-color: #bfdbfe; }
  .pv-chip.chip-rosa { background: #fce7f3; color: #9d174d; border-color: #fbcfe8; }
  .pv-chip.chip-gris { background: #e2e8f0; color: #334155; border-color: #cbd5e1; }
  .pv-corte { margin-top: 0.5rem; font-size: 0.78rem; font-weight: 700; color: #5b21b6; }
  .pv-ind { font-size: 0.78rem; font-weight: 700; color: #1e3a8a; }
  .pv-intro { font-size: 0.74rem; color: #475569; margin-top: 0.3rem; }
  .pv-tabla { border-collapse: collapse; width: 100%; min-width: 620px; margin-top: 0.6rem; }
  .pv-tabla td {
    border: 1px solid #000;
    padding: 0.22rem 0.3rem;
    font-size: 0.66rem;
    text-align: center;
    vertical-align: middle;
    overflow-wrap: anywhere;
  }
  .pv-tabla td.izq { text-align: left; }
  .pv-tabla tr.est td { background: rgba(56, 189, 248, 0.07); }
  /* Franja separadora entre criterios (donde estaba el TC, en cualitativo). */
  .pv-tabla td.sep { background: #e2e8f0; padding: 0.22rem 0.12rem; }
  .pv-leyenda { margin-top: 0.6rem; font-style: italic; font-size: 0.68rem; color: #64748b; }
  @media (max-width: 560px) {
    .pv-hoja { padding: 0.8rem; }
  }

  /* ══ Cuadrícula tipo Excel ══ */
  .gr-toolbar {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    flex-wrap: wrap;
    padding: 0.5rem 0.6rem;
    margin-bottom: 0.5rem;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .gr-tool {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.36rem 0.65rem;
    border-radius: var(--radius-sm);
    font-family: inherit;
    font-size: 0.73rem;
    font-weight: 600;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease, color 0.13s ease;
    white-space: nowrap;
  }
  .gr-tool:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .gr-tool-on {
    background: var(--primary-light);
    border-color: var(--primary-color);
    color: var(--primary-color);
  }
  .gr-tool-rojo { color: var(--danger); }
  .gr-tool-rojo:hover { background: var(--bg-hover); border-color: var(--danger); color: var(--danger); }
  .gr-tool-rojo:disabled { opacity: 0.4; cursor: not-allowed; }
  .gr-sep { width: 1px; height: 1.2rem; background: var(--border); }

  /* Selector de tokens: `SelectMac` (popover propio, sin `<select>` nativo). */
  .gr-token-wrap {
    width: 190px;
    min-width: 140px;
    margin-left: auto;
    font-size: 0.73rem;
  }

  .gr-wrap {
    overflow-x: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-hover);
  }
  .gr-tabla { border-collapse: collapse; width: 100%; min-width: 640px; table-layout: fixed; }
  .gr-head {
    width: 1.6rem;
    padding: 0.15rem 0.2rem;
    font-size: 0.58rem;
    font-weight: 600;
    color: var(--text-muted);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    cursor: pointer;
    text-align: center;
    user-select: none;
  }
  .gr-head-row.activa { background: var(--primary-light); color: var(--primary-color); }
  .gr-tabla tr.est .gr-head-row { background: var(--primary-light); color: var(--primary-color); }
  .gr-tabla td {
    border: 1px solid var(--border);
    padding: 0;
    vertical-align: top;
    min-width: 3.2rem;
  }
  .gr-tabla td.sel { outline: 2px solid var(--primary-color); outline-offset: -2px; }
  .gr-celda {
    min-height: 1.7rem;
    padding: 0.25rem 0.4rem;
    font-size: 0.74rem;
    color: var(--text-primary);
    outline: none;
    cursor: text;
    overflow-wrap: anywhere;
  }
  .gr-celda:focus { background: var(--primary-light); }
  .gr-tabla td.est .gr-celda { color: var(--primary-color); }
  .gr-tabla tr.est td { background: var(--bg-hover); }

  .pl-btn-cancelar {
    padding: 0.55rem 1.1rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.13s ease, color 0.13s ease, border-color 0.13s ease;
  }
  .pl-btn-cancelar:hover { background: var(--bg-hover); color: var(--text-primary); border-color: var(--border-hover); }
  .pl-btn-guardar {
    padding: 0.55rem 1.4rem;
    border-radius: var(--radius-sm);
    border: none;
    background: var(--primary-color);
    color: #fff;
    font-family: inherit;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: background 0.13s ease, transform 0.13s ease, box-shadow 0.13s ease;
  }
  .pl-btn-guardar:hover { background: var(--primary-hover); box-shadow: var(--shadow); }
  .pl-btn-guardar:active { transform: translateY(1px); }
  .pl-btn-guardar:disabled { opacity: 0.6; cursor: not-allowed; }
</style>
