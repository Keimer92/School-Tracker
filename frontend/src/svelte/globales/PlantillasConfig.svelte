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
  import { tick } from "svelte";
  import { bridge } from "../../lib/bridge";
  import { t } from "../../lib/i18n.svelte";
  import { onDataChange } from "../../lib/autoSync";
  import { getCurrentEmail } from "../../lib/accountProfiles";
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
  import { presetsForSubject, type InstrumentoPreset } from "../../lib/instrumentoPresets";
  import {
    aplicarOrden,
    clavePreset,
    clavePlantilla,
    moverInstrumento,
    restablecerOrden,
    ordenInstrumentos,
  } from "../../lib/instrumentOrder.svelte";
  import {
    analizarExcel,
    detectarRoles,
    construirGrid,
    gruposDeNiveles,
    type ExcelAnalizado,
    type HojaCruda,
    type HojaResumen,
    type RolColumna,
  } from "../../lib/instrumentoImport";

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

  /**
   * Deshacer/rehacer del editor. Cada operación guarda la definición COMPLETA
   * antes de mutarla; son objetos planos y pequeños (la cuadrícula son unas
   * decenas de claves), así que una pila de 60 pasos no cuesta nada y evita
   * perder un diseño por un merge equivocado.
   */
  const LIMITE_HISTORIAL = 60;
  let historial = $state<PlantillaDefinicion[]>([]);
  let futuro = $state<PlantillaDefinicion[]>([]);

  /** "Ver con datos": la cuadrícula se pinta resuelta con datos de ejemplo. */
  let verDatos = $state(false);

  /**
   * Última celda con el cursor y su posición. Insertar un token en el punto
   * donde está escribiendo el usuario es lo que hace usable el selector: antes
   * el token caía siempre al final del texto.
   */
  let celdaFoco = $state<{ r: number; c: number } | null>(null);
  let caretPos = $state<number | null>(null);
  let grWrapEl = $state<HTMLDivElement | null>(null);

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

  /** Correo de la cuenta activa; '' = uso local sin cuenta (compartidas). */
  const duenoActual = (): string => (getCurrentEmail() ?? '').trim().toLowerCase();

  async function recargar() {
    cargando = true;
    try {
      const filas = await listarInstrumentoPlantillas({ propietario: duenoActual() });
      plantillas = filas.map(p => ({ ...p, def: parseDefinicion(p.definicion) }));
    } catch (e) {
      console.error("[Plantillas] Error cargando:", e);
    } finally {
      cargando = false;
    }
  }
  recargar();

  // ── Catálogo: plantillas de los DEMÁS usuarios (para importarlas) ────────
  let catalogoAbierto = $state(false);
  let catalogo = $state<FilaUI[]>([]);
  let catalogoCargando = $state(false);
  let catalogoCargado = $state(false);

  async function cargarCatalogo(forzar = false) {
    if (catalogoCargando || (catalogoCargado && !forzar)) return;
    catalogoCargando = true;
    try {
      const filas = await listarInstrumentoPlantillas({ propietario: duenoActual(), catalogo: true });
      catalogo = filas.map(p => ({ ...p, def: parseDefinicion(p.definicion) }));
      catalogoCargado = true;
    } catch (e) {
      console.error("[Plantillas] Error cargando el catálogo:", e);
    } finally {
      catalogoCargando = false;
    }
  }

  function alternarCatalogo() {
    catalogoAbierto = !catalogoAbierto;
    if (catalogoAbierto) void cargarCatalogo();
  }

  /** Nombre libre dentro de MIS plantillas (el catálogo puede repetir nombres). */
  function nombreLibre(base: string): string {
    const usados = new Set(plantillas.map(p => p.nombre.trim().toLowerCase()));
    if (!usados.has(base.trim().toLowerCase())) return base;
    for (let n = 2; n < 100; n++) {
      const cand = `${base} ${n}`;
      if (!usados.has(cand.trim().toLowerCase())) return cand;
    }
    return `${base} ${Date.now()}`;
  }

  /** Copia una plantilla del catálogo a mis plantillas (abre el editor). */
  function usarDelCatalogo(p: FilaUI) {
    editandoId = 0;
    editTipo = p.tipo;
    editDef = structuredClone(p.def);
    editNombre = nombreLibre(`${p.nombre} (${t('pl.catalogo.copia')})`);
    selR = 0; selC = 0;
    reiniciarEditor();
    editando = true;
  }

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

  // ── Orden de los instrumentos (presets + mis plantillas) ────────────────
  // Una sola secuencia mezcla las dos listas: es la que decide el orden del
  // selector en Notas → Instrumentos. El orden se guarda en localStorage
  // (ver `lib/instrumentOrder.svelte.ts`), no en la BD.
  let ordenAbierto = $state(false);

  interface InstrumentoOrden {
    clave: string;
    nombre: string;
    tipo: InstrumentoTipo;
    preset: boolean;
    sujeto: string;
  }

  const instrumentosOrdenados = $derived.by((): InstrumentoOrden[] => {
    const items: InstrumentoOrden[] = [
      ...presetsVisibles.map(p => ({
        clave: clavePreset(p.id), nombre: p.nombre, tipo: p.tipo, preset: true, sujeto: '',
      })),
      ...plantillasVisibles.map(p => ({
        clave: clavePlantilla(p.nombre), nombre: p.nombre, tipo: p.tipo, preset: false, sujeto: p.def.subject || '',
      })),
    ];
    // Se lee `ordenInstrumentos()` para que el `$derived` reaccione al mover.
    void ordenInstrumentos();
    return aplicarOrden(items, x => x.clave);
  });

  const clavesOrdenadas = $derived(instrumentosOrdenados.map(x => x.clave));

  function mover(clave: string, dir: -1 | 1) {
    moverInstrumento(clavesOrdenadas, clave, dir);
  }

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
    reiniciarEditor();
    editando = true;
  }

  /**
   * Abre el constructor con la cuadrícula de un preset ya cargada. Los presets
   * siguen siendo de solo lectura (nunca se escriben en la BD): esto crea una
   * plantilla NUEVA que el usuario puede editar, guardar y sincronizar.
   */
  function abrirDesdePreset(p: InstrumentoPreset) {
    editandoId = 0;
    editNombre = `${p.nombre} (${t('pl.presets.copia')})`;
    editTipo = p.tipo;
    editDef = {
      ...p.def,
      subject: filtroEsAsignatura ? filtroAsignatura : '',
      // Copia profunda de la cuadrícula: editar no puede tocar el preset, que
      // es un objeto compartido del módulo.
      grid: p.def.grid
        ? { ...p.def.grid, celdas: Object.fromEntries(Object.entries(p.def.grid.celdas).map(([k, c]) => [k, { ...c }])) }
        : undefined,
    };
    selR = 0; selC = 0;
    reiniciarEditor();
    editando = true;
  }

  /** Estado transitorio del editor que no forma parte de la plantilla. */
  function reiniciarEditor() {
    historial = [];
    futuro = [];
    verDatos = false;
    celdaFoco = null;
    caretPos = null;
  }

  function abrirEditar(p: FilaUI) {
    editandoId = p.id;
    editNombre = p.nombre;
    editTipo = p.tipo;
    // El fallback del tipo sigue el idioma de la plantilla guardada.
    editDef = { ...defaultDefinicion(p.tipo, instrumentLanguage(p.def.subject)), ...p.def };
    selR = 0; selC = 0;
    reiniciarEditor();
    editando = true;
  }

  function cerrarEditor() {
    editando = false;
  }

  // ════════════════ Cuadrícula tipo Excel ════════════════

  const grid = (): PlantillaGrid => editDef.grid ?? gridPresetChecklist(instrumentLanguage(editDef.subject));

  /**
   * Apila la definición actual antes de una mutación (deshacer/rehacer).
   * `clave` agrupa ráfagas: escribir en un campo de texto no debe dejar un
   * paso de historial por pulsación, solo uno por ráfaga.
   */
  let ultimaClave = '';
  let ultimoTiempo = 0;
  function snapshot(clave = '') {
    const ahora = Date.now();
    if (clave && clave === ultimaClave && ahora - ultimoTiempo < 900) {
      ultimoTiempo = ahora;
      return;
    }
    ultimaClave = clave;
    ultimoTiempo = ahora;
    historial = [...historial, editDef].slice(-LIMITE_HISTORIAL);
    futuro = [];
  }

  function deshacer() {
    // Si se está escribiendo en una celda, primero se confirma el texto: el
    // blur apila un paso con lo escrito y el pop de abajo devuelve el estado
    // anterior (así Ctrl+Z deshace justo lo último que se tecleó).
    const activo = document.activeElement as HTMLElement | null;
    if (activo?.classList.contains('gr-celda')) activo.blur();
    if (historial.length === 0) return;
    futuro = [editDef, ...futuro].slice(0, LIMITE_HISTORIAL);
    editDef = historial[historial.length - 1];
    historial = historial.slice(0, -1);
    ultimaClave = '';
  }

  function rehacer() {
    if (futuro.length === 0) return;
    historial = [...historial, editDef].slice(-LIMITE_HISTORIAL);
    editDef = futuro[0];
    futuro = futuro.slice(1);
    ultimaClave = '';
  }

  /**
   * Ctrl/Cmd+Z y Ctrl/Cmd+Y (o Shift+Z). Dentro de los campos de texto del
   * encabezado se deja el deshacer nativo: ahí el usuario espera recuperar lo
   * que escribió, no la última operación de la cuadrícula.
   */
  function atajosEditor(e: KeyboardEvent) {
    if (!editando || previewAbierto || !(e.ctrlKey || e.metaKey)) return;
    const k = e.key.toLowerCase();
    if (k !== 'z' && k !== 'y') return;
    const tgt = e.target as HTMLElement | null;
    if (tgt && (tgt.tagName === 'INPUT' || tgt.tagName === 'TEXTAREA')) return;
    e.preventDefault();
    if (k === 'y' || e.shiftKey) rehacer();
    else deshacer();
  }

  function mutarGrid(fn: (g: PlantillaGrid) => void) {
    snapshot();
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
    // Sin cambio real no se toca la definición: si no, recorrer celdas con el
    // ratón llenaría el historial de pasos vacíos y Ctrl+Z no haría nada.
    if ((grid().celdas[kOf(r, c)]?.v ?? '') === v) return;
    mutarGrid(cg => { cg.celdas[kOf(r, c)] = { ...cg.celdas[kOf(r, c)] ?? { v: "" }, v }; });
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
        propietario: duenoActual(),
        nombre: editNombre,
        tipo: editTipo,
        definicion: editDef,
      });
      onDataChange("instrumento_plantilla", { immediate: true });
      editando = false;
      await recargar();
      catalogoCargado = false;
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
    const ok = await bridge.dialog.ask(
      p.propietario
        ? t('pl.confirmar.borrar', { n: p.nombre })
        : t('pl.confirmar.borrarCompartida', { n: p.nombre }),
      {
        title: t('pl.confirmar.titulo'),
        kind: "warning",
        okLabel: t('comun.eliminar'),
        cancelLabel: t('comun.cancelar'),
      },
    );
    if (!ok) return;
    borrandoId = p.id;
    try {
      await eliminarInstrumentoPlantilla(p.id);
      onDataChange("instrumento_plantilla", { immediate: true });
      await recargar();
      catalogoCargado = false;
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
    arrowU: SVG('<path d="M12 19.5v-15"/><path d="m6 10.5 6-6 6 6"/>'),
    arrowD: SVG('<path d="M12 4.5v15"/><path d="m6 13.5 6 6 6-6"/>'),
    split: SVG('<path d="M12 3.5v5.2a3 3 0 0 1-3 3H4.5"/><path d="m7.5 8.5-3 3 3 3"/><path d="M12 20.5v-5.2a3 3 0 0 1 3-3h4.5"/><path d="m16.5 9.3 3 3-3 3"/>'),
    clock: SVG('<circle cx="12" cy="12" r="8.4"/><path d="M12 7.2V12l3.1 1.9"/>'),
    check: SVG('<path d="M4.6 12.4 9.4 17.2 19.4 6.6"/>'),
    grid: SVG('<rect x="3.5" y="3.5" width="17" height="17" rx="2.6"/><path d="M3.5 9.4h17M3.5 14.9h17M9.4 3.5v17M14.9 3.5v17"/>'),
    puzzle: SVG('<path d="M10.2 3.5h3.6v2.3a1.8 1.8 0 1 1 3.6 0v.3h2.6v3.6h-.3a1.8 1.8 0 1 0 0 3.6h.3v3.6h-3.6v-.3a1.8 1.8 0 1 0-3.6 0v.3H8.4v-3.6h-.3a1.8 1.8 0 1 1 0-3.6h.3V6.1h1.8z"/>'),
    undo: SVG('<path d="M4.5 9.5h9.2a5.3 5.3 0 0 1 0 10.6H9.6"/><path d="m8 5.5-3.5 4 3.5 4"/>'),
    redo: SVG('<path d="M19.5 9.5h-9.2a5.3 5.3 0 0 0 0 10.6h4.1"/><path d="m16 5.5 3.5 4-3.5 4"/>'),
    upload: SVG('<path d="M12 16.5V4.2"/><path d="m7 9.2 5-5 5 5"/><path d="M4.5 15v3.4A1.6 1.6 0 0 0 6.1 20h11.8a1.6 1.6 0 0 0 1.6-1.6V15"/>'),
    chevD: SVG('<path d="m6 9.5 6 6 6-6"/>'),
    chevR: SVG('<path d="m9.5 6 6 6-6 6"/>'),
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

    // Columnas ocupadas en cada fila por los merges VERTICALES («Nº», «TC» y
    // «Total» abarcan dos filas). Al rellenar huecos hay que saltarlas: el
    // navegador ya las reserva y una celda de más correría la fila entera.
    const ocupadas = new Map<number, Set<number>>();
    for (const [k, cel] of Object.entries(g.celdas)) {
      const [r0, c0] = k.split(':').map(Number);
      const rs = cel.rs ?? 1;
      if (rs < 2) continue;
      const oldCs = Math.min(cel.cs ?? 1, g.cols - c0);
      const cols: number[] = [];
      for (let cc = c0; cc < c0 + oldCs; cc++) {
        const ni = newIdx.get(cc);
        if (ni !== undefined) cols.push(ni);
      }
      for (let rr = r0 + 1; rr < Math.min(r0 + rs, g.filas); rr++) {
        const set = ocupadas.get(rr) ?? new Set<number>();
        for (const x of cols) set.add(x);
        ocupadas.set(rr, set);
      }
    }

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
      // Huecos interiores: una columna vacía dentro de un grupo (p. ej. el
      // quinto nivel que el encabezado abarca pero la hoja no rellena) no puede
      // simplemente omitirse; sin una celda vacía la fila se corre a la
      // izquierda y las TC/Total quedan bajo el encabezado equivocado.
      const orden = out.sort((a, b) => a.c0 - b.c0);
      const res: PvCelda[] = [];
      let pos = 0;
      for (const { c0, c } of orden) {
        if (c0 > pos) {
          // Un hueco se rellena respetando la franja separadora de las TC y las
          // columnas que un rowspan de una fila anterior ya ocupa.
          const occ = ocupadas.get(r);
          let ini = pos;
          while (ini < c0) {
            if (occ?.has(ini)) { ini += 1; continue; }
            let fin = ini;
            while (fin + 1 < c0 && !occ?.has(fin + 1)
              && sepOut.has(fin + 1) === sepOut.has(ini)) fin += 1;
            res.push({ v: '', cs: fin - ini + 1, rs: 1, centrar: true, sep: sepOut.has(ini) });
            ini = fin + 1;
          }
          pos = c0;
        }
        if (c0 < pos) {
          const sobra = pos - c0;
          if (sobra >= c.cs) continue;
          c.cs -= sobra;
        }
        res.push(c);
        pos += c.cs;
      }
      return res;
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

  /**
   * Vista "con datos" DENTRO del editor: la misma resolución que la vista
   * previa, sin abrir otro modal. `null` = cuadrícula editable normal.
   */
  const pvEditor = $derived(verDatos ? construirPreview(editDef, previewCualitativo) : null);

  function cambiar<K extends keyof PlantillaDefinicion>(k: K, v: PlantillaDefinicion[K]) {
    snapshot(`def:${String(k)}`);
    editDef = { ...editDef, [k]: v };
  }

  // ════════════════ Tokens de la cuadrícula ════════════════
  //
  // Los tokens se ven DENTRO de la celda como píldoras no editables
  // (`contenteditable="false"`): el docente lee «Estudiante», no
  // `{ESTUDIANTE}`. Al salir de la celda se serializa de vuelta al token
  // crudo, que es lo que consumen los generadores y lo que se guarda en la BD.
  interface TokenDef {
    id: string;
    nombre: string;
    grupo: string;
    /** Etiqueta larga de la paleta lateral (hay sitio para leerla). */
    corto: string;
    /** Etiqueta de la píldora dentro de la celda: 1–2 palabras, para que quepa. */
    compacto: string;
  }

  const EMOJI_RE = /[\u{1F000}-\u{1FAFF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}\u{2300}-\u{23FF}\u{21BB}\u{FE0F}\u{200D}]/gu;
  /** Los `pl.tok.*` vienen como «{TOKEN} · Nombre»: la píldora usa el nombre. */
  function cortoDe(nombre: string): string {
    return nombre
      .replace(/^\{[^}]+\}\s*·\s*/, '')
      // «(fila 🧑)» es una pista del desplegable antiguo: en la píldora sobra.
      .replace(/\(\s*fila[^)]*\)/gi, '')
      .replace(EMOJI_RE, '')
      .replace(/[ \t]{2,}/g, ' ')
      .trim();
  }

  const TOKENS = $derived.by((): TokenDef[] => {
    // `nombre` es la etiqueta larga (paleta + tooltip); `c` la corta que va
    // DENTRO de la celda. Las columnas del grid miden ~45 px: con la etiqueta
    // larga las píldoras se salían de la celda y se pisaban con las vecinas.
    const defs: { id: string; nombre: string; grupo: string; c: string }[] = [
      { id: '{COLEGIO}', nombre: t('pl.tok.colegio'), grupo: t('pl.grupo.contexto'), c: t('pl.tokc.colegio') },
      { id: '{GRADO}', nombre: t('pl.tok.grado'), grupo: t('pl.grupo.contexto'), c: t('pl.tokc.grado') },
      { id: '{SECCION}', nombre: t('pl.tok.seccion'), grupo: t('pl.grupo.contexto'), c: t('pl.tokc.seccion') },
      { id: '{ASIGNATURA}', nombre: t('pl.tok.asignatura'), grupo: t('pl.grupo.contexto'), c: t('pl.tokc.asignatura') },
      { id: '{CORTE}', nombre: t('pl.tok.corte'), grupo: t('pl.grupo.contexto'), c: t('pl.tokc.corte') },
      { id: '{ANO}', nombre: t('pl.tok.ano'), grupo: t('pl.grupo.contexto'), c: t('pl.tokc.ano') },
      { id: '{FECHA}', nombre: t('pl.tok.fecha'), grupo: t('pl.grupo.contexto'), c: t('pl.tokc.fecha') },
      { id: '{IND_N}', nombre: t('pl.tok.indN'), grupo: t('pl.grupo.indicador'), c: t('pl.tokc.indN') },
      { id: '{IND_DESC}', nombre: t('pl.tok.indDesc'), grupo: t('pl.grupo.indicador'), c: t('pl.tokc.indDesc') },
      ...[1, 2, 3].map(n => ({ id: `{CRIT_${n}}`, nombre: `${t('pl.tok.crit')} ${n}`, grupo: t('pl.grupo.criterios'), c: t('pl.tokc.crit', { n }) })),
      ...[1, 2, 3].map(n => ({ id: `{LETRA_${n}}`, nombre: `${t('pl.tok.letra')} ${n}`, grupo: t('pl.grupo.criterios'), c: t('pl.tokc.letra', { n }) })),
      ...[1, 2, 3].map(n => ({ id: `{TC_${n}}`, nombre: `${t('pl.tok.tc')} ${n}`, grupo: t('pl.grupo.criterios'), c: t('pl.tokc.tc', { n }) })),
      { id: '{N}', nombre: t('pl.tok.num'), grupo: t('pl.grupo.estudiante'), c: t('pl.tokc.num') },
      { id: '{ESTUDIANTE}', nombre: t('pl.tok.estudiante'), grupo: t('pl.grupo.estudiante'), c: t('pl.tokc.estudiante') },
      { id: '{VALORACION}', nombre: t('pl.tok.valoracion'), grupo: t('pl.grupo.estudiante'), c: t('pl.tokc.valoracion') },
      { id: '{TOTAL}', nombre: t('pl.tok.total'), grupo: t('pl.grupo.estudiante'), c: t('pl.tokc.total') },
      { id: '{NF}', nombre: t('pl.tok.nf'), grupo: t('pl.grupo.estudiante'), c: t('pl.tokc.nf') },
      { id: '{AA}', nombre: t('pl.tok.aa'), grupo: t('pl.grupo.escala'), c: t('pl.tokc.aa') },
      { id: '{AS}', nombre: t('pl.tok.as'), grupo: t('pl.grupo.escala'), c: t('pl.tokc.as') },
      { id: '{AF}', nombre: t('pl.tok.af'), grupo: t('pl.grupo.escala'), c: t('pl.tokc.af') },
      { id: '{AI}', nombre: t('pl.tok.ai'), grupo: t('pl.grupo.escala'), c: t('pl.tokc.ai') },
    ];
    return defs.map(tk => ({
      id: tk.id,
      nombre: tk.nombre,
      grupo: tk.grupo,
      corto: cortoDe(tk.nombre),
      compacto: tk.c,
    }));
  });

  const TOKENS_VALIDOS = $derived(new Set(TOKENS.map(tk => tk.id)));

  /** Tokens agrupados para la paleta lateral (mismo orden que `TOKENS`). */
  const gruposPaleta = $derived.by(() => {
    const out: { nombre: string; tokens: TokenDef[] }[] = [];
    for (const tk of TOKENS) {
      let g = out.find(x => x.nombre === tk.grupo);
      if (!g) { g = { nombre: tk.grupo, tokens: [] }; out.push(g); }
      g.tokens.push(tk);
    }
    return out;
  });

  const escapeHtml = (s: string): string =>
    s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');

  /** Texto crudo → HTML de la celda, con cada token como píldora. */
  function htmlCelda(raw: string): string {
    if (!raw) return '';
    return escapeHtml(raw)
      .replace(/\{([A-Z0-9_]+)\}/g, (full, id: string) => {
        const tk = `{${id}}`;
        const def = TOKENS.find(x => x.id === tk);
        if (!def) return full; // token desconocido: se deja literal y se marca
        // Píldora = etiqueta CORTA (la larga no cabe en una columna del grid);
        // el nombre completo queda en el tooltip.
        const ayuda = `${tk} · ${def.corto}`;
        return `<span class="gr-tok" data-token="${tk}" contenteditable="false" title="${escapeHtml(ayuda)}">${escapeHtml(def.compacto)}</span>`;
      })
      .replace(/\n/g, '<br>');
  }

  /** DOM de la celda → texto crudo (las píldoras vuelven a ser `{TOKEN}`). */
  function serializarCelda(el: HTMLElement): string {
    let out = '';
    const visitar = (nodo: Node) => {
      if (nodo.nodeType === Node.TEXT_NODE) {
        out += (nodo.textContent ?? '').replace(/\u00a0/g, ' ');
        return;
      }
      if (nodo.nodeType !== Node.ELEMENT_NODE) return;
      const hijo = nodo as HTMLElement;
      const tk = hijo.dataset?.token;
      if (tk) { out += tk; return; }
      if (hijo.tagName === 'BR') { out += '\n'; return; }
      if ((hijo.tagName === 'DIV' || hijo.tagName === 'P') && out && !out.endsWith('\n')) out += '\n';
      for (const n of Array.from(hijo.childNodes)) visitar(n);
    };
    for (const n of Array.from(el.childNodes)) visitar(n);
    return out.replace(/\n+$/, '');
  }

  /**
   * Acción: pinta las píldoras y NO repinta mientras la celda tiene el foco
   * (reemplazar el HTML en mitad de la escritura movería el cursor al inicio).
   */
  function accionTokens(el: HTMLElement, raw: string) {
    const pintar = (v: string) => {
      const html = htmlCelda(v);
      if (el.innerHTML !== html) el.innerHTML = html;
    };
    pintar(raw);
    return {
      update(next: string) {
        if (document.activeElement === el) return;
        pintar(next);
      },
    };
  }

  /** Tokens escritos a mano que no existen (o llaves sin cerrar). */
  function tokensDesconocidos(v: string): string[] {
    const out: string[] = [];
    for (const m of v.matchAll(/\{([A-Z0-9_]+)\}/g)) {
      const tk = `{${m[1]}}`;
      if (!TOKENS_VALIDOS.has(tk)) out.push(tk);
    }
    if ((v.match(/\{/g)?.length ?? 0) !== (v.match(/\}/g)?.length ?? 0)) out.push('{');
    return out;
  }

  /** Desplazamiento del cursor en el TEXTO CRUDO de la celda. */
  function caretDe(el: HTMLElement): number | null {
    const sel = window.getSelection();
    if (!sel || sel.rangeCount === 0) return null;
    const range = sel.getRangeAt(0);
    if (!el.contains(range.startContainer)) return null;
    const pre = range.cloneRange();
    pre.selectNodeContents(el);
    pre.setEnd(range.startContainer, range.startOffset);
    // El fragmento conserva las píldoras (con `data-token`), así que el
    // serializador devuelve la longitud en tokens, no en etiquetas visibles.
    const tmp = document.createElement('div');
    tmp.appendChild(pre.cloneContents());
    return serializarCelda(tmp).length;
  }

  /** Guarda celda + cursor: es la posición donde caerá el próximo token. */
  function recordarCaret(r: number, c: number, el: HTMLElement) {
    celdaFoco = { r, c };
    const p = caretDe(el);
    if (p !== null) caretPos = p;
  }

  /** Coloca el cursor en `offset` (texto crudo) dentro de la celda. */
  function ponerCaret(el: HTMLElement, offset: number) {
    const sel = window.getSelection();
    if (!sel) return;
    const range = document.createRange();
    let resto = offset;
    const buscar = (nodo: Node): boolean => {
      if (nodo.nodeType === Node.TEXT_NODE) {
        const largo = nodo.textContent?.length ?? 0;
        if (resto <= largo) { range.setStart(nodo, resto); return true; }
        resto -= largo;
        return false;
      }
      if (nodo.nodeType !== Node.ELEMENT_NODE) return false;
      const hijo = nodo as HTMLElement;
      const tk = hijo.dataset?.token;
      if (tk) {
        if (resto <= tk.length) {
          if (resto === tk.length) range.setStartAfter(hijo);
          else range.setStartBefore(hijo);
          return true;
        }
        resto -= tk.length;
        return false;
      }
      if (hijo.tagName === 'BR') {
        if (resto <= 1) { range.setStartAfter(hijo); return true; }
        resto -= 1;
        return false;
      }
      for (const n of Array.from(hijo.childNodes)) if (buscar(n)) return true;
      return false;
    };
    if (buscar(el)) {
      range.collapse(true);
    } else {
      range.selectNodeContents(el);
      range.collapse(false);
    }
    sel.removeAllRanges();
    sel.addRange(range);
  }

  /**
   * Inserta el token elegido EN EL CURSOR de la celda seleccionada; si no hay
   * cursor conocido (o la selección cambió de celda), cae al final del texto.
   */
  async function insertarToken(tk: string) {
    if (!tk) return;
    const actual = grid().celdas[kOf(selR, selC)]?.v ?? '';
    const mismoCursor = celdaFoco?.r === selR && celdaFoco?.c === selC;
    const at = mismoCursor && caretPos !== null
      ? Math.max(0, Math.min(caretPos, actual.length))
      : actual.length;
    const nuevo = actual.slice(0, at) + tk + actual.slice(at);
    setCeldaVal(selR, selC, nuevo);
    caretPos = at + tk.length;
    celdaFoco = { r: selR, c: selC };
    // La celda se repinta con el texto nuevo: el foco y el cursor se reponen
    // después de que Svelte aplique el cambio.
    await tick();
    const el = grWrapEl?.querySelector<HTMLElement>(`[data-celda="${selR}:${selC}"]`);
    if (!el) return;
    el.focus();
    ponerCaret(el, at + tk.length);
  }

  /** Token que se está arrastrando desde la paleta (resalta las celdas). */
  let tokenArrastrado = $state('');

  /** Soltar una píldora de la paleta sobre una celda la añade al final. */
  function soltarToken(ri: number, ci: number, e: DragEvent) {
    e.preventDefault();
    const tk = e.dataTransfer?.getData('text/plain') || tokenArrastrado;
    tokenArrastrado = '';
    if (!tk) return;
    const actual = grid().celdas[kOf(ri, ci)]?.v ?? '';
    selR = ri; selC = ci;
    setCeldaVal(ri, ci, actual + tk);
  }

  /**
   * Mueve el foco a otra celda (Tab / Enter). Si el destino está cubierto por
   * un merge, sigue avanzando en la misma dirección hasta encontrar una celda.
   */
  async function enfocarCelda(r: number, c: number, dr = 0, dc = 0) {
    let rr = r;
    let cc = c;
    while (rr >= 0 && cc >= 0 && rr < grid().filas && cc < grid().cols) {
      const el = grWrapEl?.querySelector<HTMLElement>(`[data-celda="${rr}:${cc}"]`);
      if (el) {
        selR = rr; selC = cc;
        await tick();
        el.focus();
        ponerCaret(el, (grid().celdas[kOf(rr, cc)]?.v ?? '').length);
        return;
      }
      if (dr === 0 && dc === 0) return;
      rr += dr;
      cc += dc;
    }
  }

  // ════════════════ Importar desde Excel ════════════════
  //
  // El instrumento circula en Excel. Se lee la hoja, se PROPONEN roles por
  // columna y el usuario los confirma: el mapeo nunca es silencioso, porque un
  // error de mapeo no se nota hasta imprimir. Ver `lib/instrumentoImport.ts`.
  let importando = $state(false);
  let impPaso = $state(1);
  let impCargando = $state(false);
  let impError = $state('');
  let impHojas = $state<HojaResumen[]>([]);
  let impHoja = $state('');
  let impCruda = $state<HojaCruda | null>(null);
  let impRoles = $state<RolColumna[]>([]);
  let impFilaEst = $state(-1);
  let impVaciar = $state(true);
  let impRecortar = $state(true);
  let impArriba = $state(true);
  let impNombre = $state('');
  /** Lector de hojas del libro abierto (no reactivo: contiene funciones). */
  let impAnalizado: ExcelAnalizado | null = null;

  const ROLES_IMPORT = $derived<{ id: string; nombre: string }[]>([
    { id: 'texto', nombre: t('pl.imp.rol.texto') },
    { id: 'est', nombre: t('pl.imp.rol.est') },
    { id: 'num', nombre: t('pl.imp.rol.num') },
    { id: 'nivel:AA', nombre: t('pl.imp.rol.nivelAA') },
    { id: 'nivel:AS', nombre: t('pl.imp.rol.nivelAS') },
    { id: 'nivel:AF', nombre: t('pl.imp.rol.nivelAF') },
    { id: 'nivel:AI', nombre: t('pl.imp.rol.nivelAI') },
    ...[1, 2, 3].map(k => ({ id: `letra:${k}`, nombre: `${t('pl.imp.rol.letra')} ${k}` })),
    ...[1, 2, 3].map(k => ({ id: `tc:${k}`, nombre: `${t('pl.imp.rol.tc')} ${k}` })),
    { id: 'total', nombre: t('pl.imp.rol.total') },
    { id: 'val', nombre: t('pl.imp.rol.val') },
    { id: 'nf', nombre: t('pl.imp.rol.nf') },
    { id: 'omitir', nombre: t('pl.imp.rol.omitir') },
  ]);

  const opcionesFilaEst = $derived([
    { id: '-1', nombre: t('pl.imp.sinFila') },
    ...Array.from({ length: impCruda?.filas ?? 0 }, (_, i) => ({ id: String(i), nombre: `${t('pl.imp.fila')} ${i + 1}` })),
  ]);

  /** Grupo de niveles (1..3) de cada columna; 0 = no es un grupo. */
  const impGrupos = $derived(impCruda ? gruposDeNiveles(impCruda, impRoles) : []);

  function abrirImportar() {
    importando = true;
    impPaso = 1;
    impError = '';
    impHojas = [];
    impHoja = '';
    impCruda = null;
    impRoles = [];
    impFilaEst = -1;
    impVaciar = true;
    impRecortar = true;
    impArriba = true;
    impNombre = '';
    impAnalizado = null;
  }

  async function elegirExcel() {
    impError = '';
    try {
      const sel = await bridge.dialog.open({
        multiple: false,
        filters: [{ name: 'Excel', extensions: ['xlsx', 'xls'] }],
      });
      if (!sel || Array.isArray(sel)) return;
      impCargando = true;
      const bytes = await bridge.fs.readFile(sel);
      if (!bytes || bytes.length === 0) throw new Error(t('pl.imp.vacio'));
      const analizado = await analizarExcel(bytes);
      const hojas = analizado.hojas.filter(h => h.filas > 0 && h.cols > 0);
      if (hojas.length === 0) throw new Error(t('pl.imp.sinDatos'));
      impAnalizado = analizado;
      impHojas = hojas;
      cargarHoja(hojas[0].nombre);
    } catch (e) {
      console.error('[Plantillas] Importar Excel:', e);
      impError = e instanceof Error ? e.message : String(e);
    } finally {
      impCargando = false;
    }
  }

  function cargarHoja(nombre: string) {
    if (!impAnalizado) return;
    const h = impAnalizado.leer(nombre);
    impHoja = nombre;
    impCruda = h;
    impRoles = detectarRoles(h);
    impFilaEst = h.filaEstudiantes;
    if (!impNombre.trim()) impNombre = nombre;
  }

  const impGrid = $derived(
    impCruda
      ? construirGrid(impCruda, impRoles, {
        filaEstudiantes: impFilaEst,
        vaciarFila: impVaciar,
        recortar: impRecortar,
        recortarArriba: impArriba,
      })
      : null,
  );

  const impPreview = $derived(
    impGrid
      ? construirPreview(
        { ...defaultDefinicion('escala', idiomaEditor), subject: filtroEsAsignatura ? filtroAsignatura : '', grid: impGrid },
        false,
      )
      : null,
  );

  function importarPlantilla() {
    if (!impGrid) return;
    editandoId = 0;
    editNombre = impNombre.trim() || t('pl.imp.nombreDef');
    editTipo = 'escala';
    editDef = {
      ...defaultDefinicion('escala', idiomaEditor),
      subject: filtroEsAsignatura ? filtroAsignatura : '',
      grid: impGrid,
    };
    selR = 0; selC = 0;
    reiniciarEditor();
    importando = false;
    editando = true;
  }

  // ════════════════ Asistente de plantillas ════════════════
  //
  // Tres pasos para quien no quiere tocar la cuadrícula: elegir criterios y
  // columnas, decidir el encabezado y la columna final, y ver el resultado.
  // El asistente GENERA una `PlantillaGrid` válida; la cuadrícula sigue
  // existiendo como modo avanzado (se abre al crear, ya con esa base).
  let asistente = $state(false);
  let asPaso = $state(1);
  let asNombre = $state('');
  let asCriterios = $state(3);
  let asNiveles = $state<string[]>(['AA', 'AS', 'AF']);
  let asTC = $state(true);
  let asFinal = $state<'total' | 'valoracion' | 'ninguno'>('total');
  let asTitulo = $state('');
  let asIntro = $state('');
  let asLeyenda = $state('');

  const NIVELES_AS = ['AA', 'AS', 'AF', 'AI'] as const;

  function abrirAsistente() {
    asPaso = 1;
    asNombre = '';
    asCriterios = 3;
    asNiveles = ['AA', 'AS', 'AF'];
    asTC = true;
    asFinal = 'total';
    asTitulo = '';
    asIntro = '';
    asLeyenda = '';
    asistente = true;
  }

  function alternarNivel(n: string) {
    asNiveles = asNiveles.includes(n) ? asNiveles.filter(x => x !== n) : [...asNiveles, n];
  }

  /** Cuadrícula que produce el asistente con las opciones actuales. */
  function gridDelAsistente(): PlantillaGrid {
    const L = labelsForSubject(filtroEsAsignatura ? filtroAsignatura : null);
    const niveles = asNiveles.length ? asNiveles : ['AA'];
    const conTC = asTC;
    const ancho = niveles.length + (conTC ? 1 : 0);
    const celdas: Record<string, GridCelda> = {
      '0:0': { v: L.number, rs: 2 },
      '0:1': { v: L.student, rs: 2 },
      '2:0': { v: '{N}' },
      '2:1': { v: '{ESTUDIANTE}' },
    };
    let c = 2;
    for (let k = 0; k < asCriterios; k++) {
      celdas[`0:${c}`] = { v: `{CRIT_${k + 1}}`, cs: ancho };
      niveles.forEach((n, i) => { celdas[`1:${c + i}`] = { v: `{${n}}` }; });
      if (conTC) celdas[`0:${c + niveles.length}`] = { v: L.criterionTotal, rs: 2 };
      celdas[`2:${c}`] = { v: `{LETRA_${k + 1}}`, cs: niveles.length };
      if (conTC) celdas[`2:${c + niveles.length}`] = { v: `{TC_${k + 1}}` };
      c += ancho;
    }
    if (asFinal !== 'ninguno') {
      celdas[`0:${c}`] = { v: asFinal === 'total' ? L.total : L.rating, rs: 2 };
      celdas[`2:${c}`] = { v: asFinal === 'total' ? '{TOTAL}' : '{VALORACION}' };
      c += 1;
    }
    return { filas: 3, cols: c, filaEstudiantes: 2, celdas };
  }

  /** Definición completa del asistente (la usa el paso 3 y el botón Crear). */
  const asDef = $derived<PlantillaDefinicion>({
    ...defaultDefinicion('escala', idiomaEditor),
    titulo: asTitulo,
    textoIntro: asIntro,
    leyenda: asLeyenda,
    colFinal: asFinal,
    subject: filtroEsAsignatura ? filtroAsignatura : '',
    grid: gridDelAsistente(),
  });

  const asPreview = $derived(construirPreview(asDef, false));

  function crearDesdeAsistente() {
    editandoId = 0;
    editNombre = asNombre.trim() || t('pl.as.nombreDef');
    editTipo = 'escala';
    editDef = asDef;
    selR = 0; selC = 0;
    reiniciarEditor();
    asistente = false;
    editando = true;
  }

  // Back de Android: cierra el modal abierto. Como la vista previa puede abrirse
  // ENCIMA del editor, se registra un solo handler y la vista previa tiene
  // prioridad (así un back cierra la previa y el siguiente cierra el editor).
  $effect(() => {
    if (!isAndroid) return;
    if (!editando && !previewAbierto && !asistente && !importando) return;
    if (previewAbierto) {
      return registerBackHandler(() => { cerrarPrevia(); return true; });
    }
    if (asistente) {
      return registerBackHandler(() => { asistente = false; return true; });
    }
    if (importando) {
      return registerBackHandler(() => { importando = false; return true; });
    }
    return registerBackHandler(() => { cerrarEditor(); return true; });
  });
</script>

<svelte:window onkeydown={atajosEditor} />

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
    {#if !duenoActual()}
      <p class="pl-aviso">{t('pl.sinCuenta')}</p>
    {/if}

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
        <button class="pl-btn-asistente" onclick={abrirImportar} title={t('pl.imp.btnTitulo')} type="button">
          <span class="pl-ico">{@html ICO.upload}</span>
          {t('pl.imp.btn')}
        </button>
        <button class="pl-btn-asistente" onclick={abrirAsistente} title={t('pl.as.btnTitulo')} type="button">
          <span class="pl-ico">{@html ICO.puzzle}</span>
          {t('pl.as.btn')}
        </button>
        <button class="pl-btn-crear" onclick={abrirCrear} type="button">
          <span class="pl-ico">{@html ICO.plus}</span>
          {t('pl.btn.crear')}
        </button>
      </div>
    </div>

    <!--
      ORDEN de los instrumentos: una sola secuencia mezcla los presets de la app
      con las plantillas del usuario. Es el orden que ve el maestro en el
      selector de cada indicador (Notas → Instrumentos), de primero a último.
      Se guarda en el dispositivo (localStorage), no en la BD: es una
      preferencia de presentación, no un dato de la escuela.
    -->
    <div class="pl-orden">
      <button class="pl-orden-cab" onclick={() => { ordenAbierto = !ordenAbierto; }} type="button" aria-expanded={ordenAbierto}>
        <span class="pl-ico">{@html ordenAbierto ? ICO.chevD : ICO.chevR}</span>
        <span class="pl-orden-titulo">{t('pl.orden.titulo')}</span>
        <span class="pl-orden-desc">{t('pl.orden.desc')}</span>
        <span class="pl-orden-count">{instrumentosOrdenados.length}</span>
      </button>
      {#if ordenAbierto}
        {#if instrumentosOrdenados.length === 0}
          <div class="pl-vacia">{t('pl.orden.vacio')}</div>
        {:else}
          <ol class="pl-orden-lista">
            {#each instrumentosOrdenados as inst, i (inst.clave)}
              <li class="pl-orden-fila">
                <span class="pl-orden-num">{i + 1}</span>
                <span class="pl-orden-nombre" title={inst.nombre}>{inst.nombre}</span>
                <span class="pl-chip">{tipoLabel(inst.tipo)}</span>
                {#if inst.preset}
                  <span class="pl-chip pl-chip-preset">{t('pl.presets.badge')}</span>
                {:else}
                  <span class="pl-chip">{inst.sujeto || t('pl.opt.general')}</span>
                {/if}
                <span class="pl-orden-btns">
                  <button class="pl-orden-btn" onclick={() => mover(inst.clave, -1)}
                    disabled={i === 0} title={t('pl.orden.subir')} aria-label={t('pl.orden.subir')} type="button">
                    {@html ICO.arrowU}
                  </button>
                  <button class="pl-orden-btn" onclick={() => mover(inst.clave, 1)}
                    disabled={i === instrumentosOrdenados.length - 1} title={t('pl.orden.bajar')} aria-label={t('pl.orden.bajar')} type="button">
                    {@html ICO.arrowD}
                  </button>
                </span>
              </li>
            {/each}
          </ol>
          <div class="pl-orden-pie">
            <button class="pl-btn" onclick={restablecerOrden} type="button">
              <span class="pl-ico">{@html ICO.undo}</span>{t('pl.orden.restablecer')}
            </button>
          </div>
        {/if}
      {/if}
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
                <button class="pl-btn pl-btn-base" onclick={() => abrirDesdePreset(p)} title={t('pl.presets.usarTitulo')} type="button">
                  <span class="pl-ico">{@html ICO.pencil}</span>{t('pl.presets.usar')}
                </button>
              </div>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <!-- Catálogo: plantillas creadas por OTROS usuarios. «Usar» abre el editor
         con una copia propia; la original nunca se toca. -->
    <div class="pl-catalogo">
      <button class="pl-catalogo-cab" onclick={alternarCatalogo} type="button" aria-expanded={catalogoAbierto}>
        <span class="pl-ico">{@html catalogoAbierto ? ICO.chevD : ICO.chevR}</span>
        <span class="pl-catalogo-titulo">{t('pl.catalogo.titulo')}</span>
        <span class="pl-catalogo-desc">{t('pl.catalogo.desc')}</span>
      </button>
      {#if catalogoAbierto}
        {#if catalogoCargando}
          <div class="pl-cargando">
            <span class="pl-ico">{@html ICO.clock}</span>
            {t('comun.cargando')}
          </div>
        {:else if catalogo.length === 0}
          <div class="pl-vacia">{t('pl.catalogo.vacio')}</div>
        {:else}
          <div class="pl-lista">
            {#each catalogo as p (p.id)}
              <div class="pl-card">
                <div class="pl-card-cab">
                  <span class="pl-card-ico">{@html ICO.grid}</span>
                  <div class="pl-card-txt">
                    <span class="pl-card-nombre">{p.nombre}</span>
                    <div class="pl-card-meta">
                      <span class="pl-chip pl-chip-autor">{p.propietario}</span>
                      <span class="pl-chip">{p.def.subject || t('pl.opt.general')}</span>
                      <span class="pl-chip pl-chip-tipo">{tipoLabel(p.tipo)}</span>
                    </div>
                  </div>
                </div>
                <div class="pl-acciones">
                  <button class="pl-btn" onclick={() => vistaPrevia(p.def)} title={t('pl.btn.preview')} type="button">
                    <span class="pl-ico">{@html ICO.eye}</span>{t('pl.btn.preview')}
                  </button>
                  <button class="pl-btn pl-btn-base" onclick={() => usarDelCatalogo(p)} title={t('pl.catalogo.usarTitulo')} type="button">
                    <span class="pl-ico">{@html ICO.plus}</span>{t('pl.catalogo.usar')}
                  </button>
                </div>
              </div>
            {/each}
          </div>
        {/if}
      {/if}
    </div>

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
                  {#if !p.propietario}
                    <span class="pl-chip pl-chip-compartida">{t('pl.chip.compartida')}</span>
                  {/if}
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

      <!--
        Encabezado del documento. Son los campos que la vista previa y los
        generadores ya leían pero no tenían editor: hasta ahora solo se podían
        tocar editando el JSON de la BD.
      -->
      <div class="ed-doc">
        <div class="ed-meta">
          <div class="ed-meta-col">
            <label class="pl-label" for="pl-editor-doc-titulo">{t('pl.editor.documentoTitulo')}</label>
            <input id="pl-editor-doc-titulo" class="pl-input"
              value={editDef.titulo}
              placeholder={t('pl.editor.documentoTituloEj')}
              oninput={(e) => cambiar('titulo', e.currentTarget.value)} />
          </div>
          <div class="ed-meta-col ed-meta-ancha">
            <label class="pl-label" for="pl-editor-doc-intro">{t('pl.editor.textoIntro')}</label>
            <textarea id="pl-editor-doc-intro" class="pl-input pl-textarea" rows="2"
              value={editDef.textoIntro}
              placeholder={t('pl.editor.textoIntroEj')}
              oninput={(e) => cambiar('textoIntro', e.currentTarget.value)}></textarea>
          </div>
          <div class="ed-meta-col ed-meta-ancha">
            <label class="pl-label" for="pl-editor-doc-leyenda">{t('pl.editor.leyenda')}</label>
            <input id="pl-editor-doc-leyenda" class="pl-input"
              value={editDef.leyenda}
              placeholder={t('pl.editor.leyendaEj')}
              oninput={(e) => cambiar('leyenda', e.currentTarget.value)} />
          </div>
        </div>
      </div>

      <!-- Barra de herramientas de la cuadrícula -->
      <div class="gr-toolbar">
        {#if verDatos}
          <button class="gr-tool gr-tool-on" onclick={() => { verDatos = false; }} type="button">
            <span class="pl-ico">{@html ICO.pencil}</span>{t('pl.grid.editar')}
          </button>
          <span class="gr-sep"></span>
          <div class="pl-seg">
            <button class="pl-seg-btn" class:activo={!previewCualitativo} onclick={() => { previewCualitativo = false; }} type="button">{t('pl.preview.cuantitativo')}</button>
            <button class="pl-seg-btn" class:activo={previewCualitativo} onclick={() => { previewCualitativo = true; }} type="button">{t('pl.preview.cualitativo')}</button>
          </div>
          <span class="gr-pista">{t('pl.grid.verDatosPista')}</span>
        {:else}
          <button class="gr-tool" onclick={deshacer} disabled={historial.length === 0} title={t('pl.grid.deshacer')} type="button">
            <span class="pl-ico">{@html ICO.undo}</span>
          </button>
          <button class="gr-tool" onclick={rehacer} disabled={futuro.length === 0} title={t('pl.grid.rehacer')} type="button">
            <span class="pl-ico">{@html ICO.redo}</span>
          </button>
          <span class="gr-sep"></span>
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
          <span class="gr-sep"></span>
          <button class="gr-tool" class:gr-tool-on={verDatos} onclick={() => { verDatos = true; }} title={t('pl.grid.verDatosTitulo')} type="button">
            <span class="pl-ico">{@html ICO.eye}</span>{t('pl.grid.verDatos')}
          </button>
        {/if}
      </div>

      <!-- Cuadrícula editable en vivo (o resuelta, en modo "con datos") -->
      <div class="gr-cuerpo" class:arrastrando={!!tokenArrastrado}>
        <div class="gr-wrap" bind:this={grWrapEl}>
        {#if pvEditor}
          <div class="gr-pv">
            <div class="pv-titulo">{pvEditor.titulo}</div>
            <div class="pv-sub">{pvEditor.subtitulo}</div>
            <div class="pv-ind">{pvEditor.indicador}</div>
            {#if pvEditor.intro}<div class="pv-intro">{pvEditor.intro}</div>{/if}
            <table class="pv-tabla">
              <tbody>
                {#each pvEditor.filas as f, fi (fi)}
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
            {#if pvEditor.leyenda}<div class="pv-leyenda">{pvEditor.leyenda}</div>{/if}
          </div>
        {:else}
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
                      {@const raw = cel?.v ?? ''}
                      {@const malos = tokensDesconocidos(raw)}
                      <td colspan={cel?.cs ?? 1} rowspan={cel?.rs ?? 1}
                        class:sel={selR === ri && selC === ci}
                        class:est={grid().filaEstudiantes === ri}
                        class:invalida={malos.length > 0}
                        onpointerdown={() => { selR = ri; selC = ci; }}
                        ondragover={(e) => { e.preventDefault(); }}
                        ondrop={(e) => soltarToken(ri, ci, e)}>
                        <div class="gr-celda" contenteditable="true" role="textbox" aria-multiline="true" tabindex="-1"
                          data-celda={`${ri}:${ci}`}
                          title={malos.length ? t('pl.grid.tokenInvalido', { t: malos.join(' ') }) : undefined}
                          use:accionTokens={raw}
                          onfocus={(e) => recordarCaret(ri, ci, e.currentTarget as HTMLElement)}
                          onkeyup={(e) => recordarCaret(ri, ci, e.currentTarget as HTMLElement)}
                          onmouseup={(e) => recordarCaret(ri, ci, e.currentTarget as HTMLElement)}
                          onblur={(e) => setCeldaVal(ri, ci, serializarCelda(e.currentTarget as HTMLElement))}
                          onkeydown={(e) => {
                            const k = (e as KeyboardEvent).key;
                            if (k === 'Escape') { (e.currentTarget as HTMLElement).blur(); return; }
                            if (k !== 'Enter' && k !== 'Tab') return;
                            e.preventDefault();
                            setCeldaVal(ri, ci, serializarCelda(e.currentTarget as HTMLElement));
                            const dr = k === 'Enter' ? ((e as KeyboardEvent).shiftKey ? -1 : 1) : 0;
                            const dc = k === 'Tab' ? ((e as KeyboardEvent).shiftKey ? -1 : 1) : 0;
                            void enfocarCelda(ri + dr, ci + dc, dr, dc);
                          }}>
                        </div>
                      </td>
                    {/if}
                  {/each}
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
        </div>

        {#if !verDatos}
          <!--
            Paleta de bloques: cada chip es un token con su nombre legible.
            Se puede arrastrar sobre una celda (cae al final de su texto) o
            pulsar para insertarlo en el cursor. Sustituye al desplegable: ver
            «{TOKEN}» en una lista no ayuda a quien no conoce los tokens.
          -->
          <aside class="gr-paleta">
            <div class="gr-paleta-cab">{t('pl.paleta.titulo')}</div>
            {#each gruposPaleta as g (g.nombre)}
              <div class="gr-paleta-grupo">
                <span class="gr-paleta-lbl">{g.nombre}</span>
                <div class="gr-paleta-chips">
                  {#each g.tokens as tk (tk.id)}
                    <button type="button" class="gr-chip" draggable="true"
                      title={`${tk.nombre} — ${t('pl.paleta.ayuda')}`}
                      ondragstart={(e) => { tokenArrastrado = tk.id; e.dataTransfer?.setData('text/plain', tk.id); if (e.dataTransfer) e.dataTransfer.effectAllowed = 'copy'; }}
                      ondragend={() => { tokenArrastrado = ''; }}
                      onclick={() => { void insertarToken(tk.id); }}>{tk.corto}</button>
                  {/each}
                </div>
              </div>
            {/each}
          </aside>
        {/if}
      </div>

      <!-- Borrar fila/col de la selección -->
      {#if !verDatos}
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
      {/if}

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

<!-- ── Importar desde Excel ── -->
{#if importando}
  <div class="modal-overlay" class:android={esCompacto} use:portalToBody
    onpointerdown={(e) => { if (e.target === e.currentTarget) importando = false; }}>
    <div class="modal-capa as-capa" class:android={esCompacto} role="dialog" aria-modal="true" aria-label={t('pl.imp.titulo')}>
      <div class="ed-head">
        <h3 class="ed-titulo">{t('pl.imp.titulo')}</h3>
        <span class="as-paso">{t('pl.as.paso', { n: impPaso })}</span>
        <div class="ed-head-acciones">
          <button class="modal-x" onclick={() => { importando = false; }} aria-label={t('comun.cerrar')} title={t('comun.cerrar')} type="button">
            <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg>
          </button>
        </div>
      </div>

      <div class="as-pasos">
        {#each [1, 2, 3] as p (p)}
          <span class="as-dot" class:activo={impPaso >= p}></span>
        {/each}
      </div>

      {#if impPaso === 1}
        <div class="as-bloque">
          <h4 class="as-h">{t('pl.imp.p1')}</h4>
          <p class="as-ayuda">{t('pl.imp.p1Ayuda')}</p>
          <button class="pl-btn-crear imp-elegir" onclick={elegirExcel} disabled={impCargando} type="button">
            <span class="pl-ico">{@html ICO.upload}</span>
            {impCargando ? t('comun.cargando') : t('pl.imp.elegir')}
          </button>
          {#if impError}<div class="imp-error">{impError}</div>{/if}
          {#if impHojas.length > 0}
            <div class="imp-hojas">
              <span class="pl-label">{t('pl.imp.hoja')}</span>
              <div class="as-niveles">
                {#each impHojas as h (h.nombre)}
                  <button class="as-nivel imp-hoja" class:on={impHoja === h.nombre}
                    onclick={() => cargarHoja(h.nombre)} type="button">{h.nombre}</button>
                {/each}
              </div>
              {#if impCruda}
                <p class="as-ayuda">{t('pl.imp.resumenHoja', { f: impCruda.filas, c: impCruda.cols, m: impCruda.merges })}</p>
              {/if}
            </div>
          {/if}
        </div>
      {:else if impPaso === 2 && impCruda}
        <div class="as-bloque">
          <h4 class="as-h">{t('pl.imp.p2')}</h4>
          <p class="as-ayuda">{t('pl.imp.p2Ayuda')}</p>
          <div class="ed-meta">
            <div class="ed-meta-col">
              <span class="pl-label">{t('pl.imp.filaEst')}</span>
              <SelectMac label="" value={String(impFilaEst)} options={opcionesFilaEst}
                onchange={(v) => { impFilaEst = Number(v); }} />
            </div>
            <div class="ed-meta-col imp-checks">
              <label class="as-check">
                <input type="checkbox" checked={impVaciar} onchange={(e) => { impVaciar = e.currentTarget.checked; }} />
                <span>{t('pl.imp.vaciar')}</span>
              </label>
              <label class="as-check">
                <input type="checkbox" checked={impRecortar} onchange={(e) => { impRecortar = e.currentTarget.checked; }} />
                <span>{t('pl.imp.recortar')}</span>
              </label>
              <label class="as-check">
                <input type="checkbox" checked={impArriba} onchange={(e) => { impArriba = e.currentTarget.checked; }} />
                <span>{t('pl.imp.arriba')}</span>
              </label>
            </div>
          </div>
          <div class="imp-tabla-wrap">
            <table class="imp-tabla">
              <thead>
                <tr>
                  <th class="imp-num">#</th>
                  <th>{t('pl.imp.encabezado')}</th>
                  <th class="imp-rol">{t('pl.imp.rol')}</th>
                </tr>
              </thead>
              <tbody>
                {#each impRoles as rol, i (i)}
                  {@const padre = impCruda.padres[i]}
                  {@const propio = impCruda.encabezados[i]}
                  {@const grupo = impGrupos[i] ?? 0}
                  {#if padre && (i === 0 || impCruda.padres[i - 1] !== padre)}
                    <tr class="imp-grupo">
                      <td class="imp-num"></td>
                      <td class="imp-grupo-titulo" colspan="2">{padre}</td>
                    </tr>
                  {/if}
                  {#if grupo > 0 && (i === 0 || (impGrupos[i - 1] ?? 0) !== grupo)}
                    <tr class="imp-sintetica">
                      <td class="imp-num"></td>
                      <td class="imp-txt">
                        <span class="imp-padre">{t('pl.imp.nota')}</span>
                      </td>
                      <td class="imp-sintetica-rol">{t('pl.imp.rol.letra')} {grupo}</td>
                    </tr>
                  {/if}
                  <tr>
                    <td class="imp-num">{i + 1}</td>
                    <td class="imp-txt" title={[padre, propio].filter(Boolean).join(' › ')}>
                      {propio || t('pl.imp.sinTitulo')}
                    </td>
                    <td class="imp-sel">
                      <SelectMac label="" value={rol} options={ROLES_IMPORT}
                        onchange={(v) => { impRoles[i] = String(v) as RolColumna; }} />
                    </td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        </div>
      {:else if impPreview}
        <div class="as-bloque">
          <h4 class="as-h">{t('pl.imp.p3')}</h4>
          <p class="as-resumen">{t('pl.imp.resumenGrid', { f: impGrid?.filas ?? 0, c: impGrid?.cols ?? 0 })}</p>
          <div class="gr-pv as-pv">
            <div class="pv-titulo">{impPreview.titulo}</div>
            <div class="pv-sub">{impPreview.subtitulo}</div>
            <div class="pv-ind">{impPreview.indicador}</div>
            {#if impPreview.intro}<div class="pv-intro">{impPreview.intro}</div>{/if}
            <table class="pv-tabla">
              <tbody>
                {#each impPreview.filas as f, fi (fi)}
                  <tr class:est={f.est}>
                    {#each f.celdas as cc, ci (ci)}
                      <td colspan={cc.cs} rowspan={cc.rs}
                        class:izq={!cc.centrar}
                        class:sep={cc.sep}
                        style={cc.color ? 'color:' + cc.color : ''}>{cc.v}</td>
                    {/each}
                  </tr>
                {/each}
              </tbody>
            </table>
            {#if impPreview.leyenda}<div class="pv-leyenda">{impPreview.leyenda}</div>{/if}
          </div>
          <div class="ed-meta as-nombre-bloque">
            <div class="ed-meta-col">
              <label class="pl-label" for="imp-nombre">{t('pl.as.nombre')}</label>
              <input id="imp-nombre" class="pl-input" bind:value={impNombre} placeholder={t('pl.as.nombreEj')} />
            </div>
          </div>
        </div>
      {/if}

      <div class="ed-pie">
        <button class="pl-btn-cancelar" onclick={() => { importando = false; }} type="button">{t('comun.cancelar')}</button>
        {#if impPaso > 1}
          <button class="pl-btn-cancelar" onclick={() => { impPaso -= 1; }} type="button">{t('pl.as.atras')}</button>
        {/if}
        {#if impPaso < 3}
          <button class="pl-btn-guardar" onclick={() => { impPaso += 1; }} disabled={!impCruda} type="button">{t('pl.as.siguiente')}</button>
        {:else}
          <button class="pl-btn-guardar" onclick={importarPlantilla} disabled={!impGrid} type="button">{t('pl.imp.crear')}</button>
        {/if}
      </div>
    </div>
  </div>
{/if}

<!-- ── Asistente: genera una plantilla en 3 pasos ── -->
{#if asistente}
  <div class="modal-overlay" class:android={esCompacto} use:portalToBody
    onpointerdown={(e) => { if (e.target === e.currentTarget) asistente = false; }}>
    <div class="modal-capa as-capa" class:android={esCompacto} role="dialog" aria-modal="true" aria-label={t('pl.as.titulo')}>
      <div class="ed-head">
        <h3 class="ed-titulo">{t('pl.as.titulo')}</h3>
        <span class="as-paso">{t('pl.as.paso', { n: asPaso })}</span>
        <div class="ed-head-acciones">
          <button class="modal-x" onclick={() => { asistente = false; }} aria-label={t('comun.cerrar')} title={t('comun.cerrar')} type="button">
            <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg>
          </button>
        </div>
      </div>

      <div class="as-pasos">
        {#each [1, 2, 3] as p (p)}
          <span class="as-dot" class:activo={asPaso >= p}></span>
        {/each}
      </div>

      {#if asPaso === 1}
        <div class="as-bloque">
          <h4 class="as-h">{t('pl.as.p1')}</h4>
          <div class="ed-meta">
            <div class="ed-meta-col">
              <span class="pl-label">{t('pl.as.criterios')}</span>
              <div class="pl-seg">
                {#each [1, 2, 3] as n (n)}
                  <button class="pl-seg-btn" class:activo={asCriterios === n} onclick={() => { asCriterios = n; }} type="button">{n}</button>
                {/each}
              </div>
            </div>
          </div>
          <span class="pl-label">{t('pl.as.niveles')}</span>
          <div class="as-niveles">
            {#each NIVELES_AS as n (n)}
              <button class="as-nivel" class:on={asNiveles.includes(n)} onclick={() => alternarNivel(n)} type="button">{n}</button>
            {/each}
          </div>
          <p class="as-ayuda">{t('pl.as.nivelesAyuda')}</p>
          <label class="as-check">
            <input type="checkbox" checked={asTC} onchange={(e) => { asTC = e.currentTarget.checked; }} />
            <span>{t('pl.as.tc')}</span>
          </label>
        </div>
      {:else if asPaso === 2}
        <div class="as-bloque">
          <h4 class="as-h">{t('pl.as.p2')}</h4>
          <div class="ed-meta">
            <div class="ed-meta-col">
              <label class="pl-label" for="as-titulo">{t('pl.editor.documentoTitulo')}</label>
              <input id="as-titulo" class="pl-input" bind:value={asTitulo} placeholder={t('pl.editor.documentoTituloEj')} />
            </div>
            <div class="ed-meta-col ed-meta-ancha">
              <label class="pl-label" for="as-intro">{t('pl.editor.textoIntro')}</label>
              <textarea id="as-intro" class="pl-input pl-textarea" rows="2" bind:value={asIntro} placeholder={t('pl.editor.textoIntroEj')}></textarea>
            </div>
            <div class="ed-meta-col ed-meta-ancha">
              <label class="pl-label" for="as-leyenda">{t('pl.editor.leyenda')}</label>
              <input id="as-leyenda" class="pl-input" bind:value={asLeyenda} placeholder={t('pl.editor.leyendaEj')} />
            </div>
          </div>
          <span class="pl-label">{t('pl.as.final')}</span>
          <div class="pl-seg">
            <button class="pl-seg-btn" class:activo={asFinal === 'total'} onclick={() => { asFinal = 'total'; }} type="button">{t('pl.as.finalTotal')}</button>
            <button class="pl-seg-btn" class:activo={asFinal === 'valoracion'} onclick={() => { asFinal = 'valoracion'; }} type="button">{t('pl.as.finalValoracion')}</button>
            <button class="pl-seg-btn" class:activo={asFinal === 'ninguno'} onclick={() => { asFinal = 'ninguno'; }} type="button">{t('pl.as.finalNinguna')}</button>
          </div>
        </div>
      {:else}
        <div class="as-bloque">
          <h4 class="as-h">{t('pl.as.p3')}</h4>
          <p class="as-resumen">{t('pl.as.resumen', { f: asDef.grid?.filas ?? 0, c: asDef.grid?.cols ?? 0, n: asCriterios })}</p>
          <div class="gr-pv as-pv">
            <div class="pv-titulo">{asPreview.titulo}</div>
            <div class="pv-sub">{asPreview.subtitulo}</div>
            <div class="pv-ind">{asPreview.indicador}</div>
            {#if asPreview.intro}<div class="pv-intro">{asPreview.intro}</div>{/if}
            <table class="pv-tabla">
              <tbody>
                {#each asPreview.filas as f, fi (fi)}
                  <tr class:est={f.est}>
                    {#each f.celdas as cc, ci (ci)}
                      <td colspan={cc.cs} rowspan={cc.rs}
                        class:izq={!cc.centrar}
                        class:sep={cc.sep}
                        style={cc.color ? 'color:' + cc.color : ''}>{cc.v}</td>
                    {/each}
                  </tr>
                {/each}
              </tbody>
            </table>
            {#if asPreview.leyenda}<div class="pv-leyenda">{asPreview.leyenda}</div>{/if}
          </div>
          <div class="ed-meta as-nombre-bloque">
            <div class="ed-meta-col">
              <label class="pl-label" for="as-nombre">{t('pl.as.nombre')}</label>
              <input id="as-nombre" class="pl-input" bind:value={asNombre} placeholder={t('pl.as.nombreEj')} />
            </div>
          </div>
        </div>
      {/if}

      <div class="ed-pie">
        <button class="pl-btn-cancelar" onclick={() => { asistente = false; }} type="button">{t('comun.cancelar')}</button>
        {#if asPaso > 1}
          <button class="pl-btn-cancelar" onclick={() => { asPaso -= 1; }} type="button">{t('pl.as.atras')}</button>
        {/if}
        {#if asPaso < 3}
          <button class="pl-btn-guardar" onclick={() => { asPaso += 1; }} type="button">{t('pl.as.siguiente')}</button>
        {:else}
          <button class="pl-btn-guardar" onclick={crearDesdeAsistente} type="button">{t('pl.as.crear')}</button>
        {/if}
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
  .pl-aviso {
    margin: -0.6rem 0 1rem;
    padding: 0.5rem 0.7rem;
    border: 1px solid color-mix(in srgb, var(--info) 35%, transparent);
    border-radius: var(--radius-sm, var(--radius));
    background: color-mix(in srgb, var(--info) 10%, transparent);
    color: var(--text-secondary);
    font-size: 0.74rem;
    line-height: 1.45;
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
  /* Catálogo de plantillas de otros usuarios (importar una copia) */
  .pl-catalogo {
    margin: 0 0 1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-tertiary);
    overflow: hidden;
  }
  .pl-catalogo-cab {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    width: 100%;
    padding: 0.7rem 0.9rem;
    border: none;
    background: transparent;
    color: var(--text-primary);
    font-family: inherit;
    text-align: left;
    cursor: pointer;
  }
  .pl-catalogo-cab:hover { background: var(--bg-hover, rgba(127, 127, 127, 0.08)); }
  .pl-catalogo-titulo {
    flex: none;
    font-size: 0.82rem;
    font-weight: 650;
    letter-spacing: -0.01em;
  }
  .pl-catalogo-desc {
    min-width: 0;
    overflow: hidden;
    color: var(--text-muted);
    font-size: 0.72rem;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pl-catalogo .pl-lista { padding: 0 0.9rem 0.9rem; }
  /* Orden de los instrumentos (presets + plantillas) */
  .pl-orden {
    margin: 0 0 1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-tertiary);
    overflow: hidden;
  }
  .pl-orden-cab {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    width: 100%;
    padding: 0.7rem 0.9rem;
    border: none;
    background: transparent;
    color: var(--text-primary);
    font-family: inherit;
    text-align: left;
    cursor: pointer;
  }
  .pl-orden-cab:hover { background: var(--bg-hover, rgba(127, 127, 127, 0.08)); }
  .pl-orden-titulo {
    flex: none;
    font-size: 0.82rem;
    font-weight: 650;
    letter-spacing: -0.01em;
  }
  .pl-orden-desc {
    min-width: 0;
    flex: 1;
    overflow: hidden;
    color: var(--text-muted);
    font-size: 0.72rem;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pl-orden-count {
    flex: none;
    min-width: 1.5rem;
    padding: 0.05rem 0.4rem;
    border-radius: 999px;
    background: color-mix(in srgb, var(--primary-color) 12%, transparent);
    color: var(--primary-color);
    font-size: 0.7rem;
    font-weight: 700;
    text-align: center;
  }
  .pl-orden-lista {
    margin: 0;
    padding: 0 0.9rem;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .pl-orden-fila {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.35rem 0.5rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius-sm);
    background: var(--bg-elevated);
  }
  .pl-orden-num {
    flex: none;
    width: 1.4rem;
    color: var(--text-muted);
    font-size: 0.7rem;
    font-weight: 700;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .pl-orden-nombre {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    color: var(--text-primary);
    font-size: 0.8rem;
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pl-orden-btns { display: flex; gap: 0.2rem; flex: none; }
  .pl-orden-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  }
  .pl-orden-btn:hover:not(:disabled) { border-color: var(--border-hover); color: var(--text-primary); }
  .pl-orden-btn:disabled { opacity: 0.35; cursor: default; }
  .pl-orden-pie { padding: 0.6rem 0.9rem 0.9rem; }
  .pl-chip-compartida {
    color: var(--info);
    border-color: color-mix(in srgb, var(--info) 35%, transparent);
    background: color-mix(in srgb, var(--info) 10%, transparent);
  }
  .pl-chip-autor {
    max-width: 14rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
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

  .pl-btn-asistente {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.55rem 0.95rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.82rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease, color 0.13s ease;
  }
  .pl-btn-asistente:hover { background: var(--bg-hover); border-color: var(--primary-color); color: var(--primary-color); }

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
  /* "Usar como base": la acción que convierte un preset en plantilla propia. */
  .pl-btn-base { color: var(--primary-color); border-color: var(--border-hover); }
  .pl-btn-base:hover { background: var(--primary-light); border-color: var(--primary-color); }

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

  /* ══ Asistente de plantillas ══ */
  .as-capa { width: min(760px, 96vw); }
  .as-paso { color: var(--text-muted); font-size: 0.7rem; font-weight: 600; }
  .as-pasos { display: flex; gap: 6px; margin: 0 0 1rem; }
  .as-dot { flex: 1; height: 3px; border-radius: 999px; background: var(--border); transition: background 0.16s ease; }
  .as-dot.activo { background: var(--primary-color); }
  .as-bloque { min-height: 220px; }
  .as-h { margin: 0 0 0.8rem; color: var(--text-primary); font-size: 0.9rem; font-weight: 650; }
  .as-niveles { display: flex; gap: 0.4rem; flex-wrap: wrap; margin: 0.35rem 0 0.2rem; }
  .as-nivel {
    min-width: 3.2rem;
    padding: 0.5rem 0.8rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.8rem;
    font-weight: 700;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease, color 0.13s ease;
  }
  .as-nivel:hover { background: var(--bg-hover); color: var(--text-primary); }
  .as-nivel.on { background: var(--primary-light); border-color: var(--primary-color); color: var(--primary-color); }
  .as-ayuda { margin: 0.4rem 0 0.7rem; color: var(--text-muted); font-size: 0.7rem; line-height: 1.45; }
  .as-check {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    color: var(--text-primary);
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }
  .as-check input { width: 15px; height: 15px; accent-color: var(--primary-color); }
  .as-resumen { margin: 0 0 0.6rem; color: var(--text-secondary); font-size: 0.76rem; line-height: 1.45; }
  .as-pv {
    border: 1px solid var(--border);
    border-radius: var(--radius);
    max-height: 42vh;
    overflow: auto;
  }
  .as-nombre-bloque { margin-top: 0.8rem; }

  /* ══ Importar desde Excel ══ */
  .imp-elegir { margin-top: 0.2rem; }
  .imp-error {
    margin-top: 0.7rem;
    padding: 0.55rem 0.7rem;
    border: 1px solid var(--danger);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--danger) 10%, transparent);
    color: var(--danger);
    font-size: 0.75rem;
    line-height: 1.45;
  }
  .imp-hojas { margin-top: 0.9rem; }
  .imp-hoja { max-width: 100%; overflow: hidden; text-overflow: ellipsis; }
  .imp-checks { display: flex; flex-direction: column; gap: 0.4rem; justify-content: center; }
  .imp-tabla-wrap {
    max-height: 42vh;
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .imp-tabla { width: 100%; border-collapse: collapse; }
  .imp-tabla th {
    position: sticky;
    top: 0;
    z-index: 1;
    padding: 0.4rem 0.55rem;
    background: var(--bg-tertiary);
    border-bottom: 1px solid var(--border);
    color: var(--text-muted);
    font-size: 0.6rem;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    text-align: left;
  }
  .imp-tabla td {
    padding: 0.35rem 0.55rem;
    border-bottom: 1px solid var(--border-light);
    vertical-align: middle;
  }
  .imp-tabla tr:last-child td { border-bottom: none; }
  .imp-num { width: 2.2rem; color: var(--text-muted); font-size: 0.68rem; text-align: right; }
  .imp-txt {
    max-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text-primary);
    font-size: 0.76rem;
  }
  .imp-padre { color: var(--text-muted); font-weight: 600; }
  .imp-grupo td { padding: 0.45rem 0.55rem 0.2rem; border-bottom: none; }
  .imp-grupo-titulo {
    color: var(--text-primary);
    font-size: 0.72rem;
    font-weight: 700;
    letter-spacing: 0.02em;
  }
  .imp-grupo-titulo::before {
    content: '';
    display: inline-block;
    width: 0.5rem;
    height: 0.5rem;
    margin-right: 0.4rem;
    border-left: 2px solid var(--primary-color);
    border-top: 2px solid var(--primary-color);
    border-top-left-radius: 2px;
    vertical-align: 0.05em;
  }
  /* Fila sintética: la nota del criterio no existe como columna en el Excel,
     se genera abarcando el grupo de niveles. */
  .imp-sintetica td { padding-top: 0.15rem; padding-bottom: 0.15rem; }
  .imp-sintetica-rol {
    color: var(--text-muted);
    font-size: 0.7rem;
    font-style: italic;
  }
  .imp-rol { width: 44%; }
  .imp-sel { width: 44%; font-size: 0.72rem; }
  .imp-sel :global(.sm-root) { font-size: 0.72rem; }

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
  .ed-meta-ancha { flex: 2 1 320px; }

  /* Encabezado del documento: fila propia, separada de los metadatos. */
  .ed-doc {
    padding: 0.6rem 0.7rem 0.15rem;
    margin-bottom: 0.7rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
    background: var(--bg-hover);
  }
  .ed-doc .ed-meta { margin-bottom: 0.5rem; }

  .pl-textarea {
    min-height: 2.4rem;
    resize: vertical;
    line-height: 1.4;
  }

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
  /* En el teléfono la paleta pasa a tira horizontal encima de la cuadrícula. */
  .modal-capa.android .gr-cuerpo { flex-direction: column-reverse; }
  .modal-capa.android .gr-paleta { flex: none; max-height: 124px; }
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

  /* Selector de tokens retirado: la paleta lateral (`.gr-paleta`) lo sustituye. */

  .gr-wrap {
    overflow-x: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-hover);
  }
  /* Modo "con datos": la misma tabla de la vista previa, sobre el papel claro. */
  .gr-pv {
    padding: 0.9rem 1rem;
    background: #f8fafc;
    color: #0f172a;
    min-width: 100%;
    box-sizing: border-box;
  }
  /* Cuerpo del editor: cuadrícula + paleta de bloques. */
  .gr-cuerpo { display: flex; gap: 0.6rem; align-items: stretch; }
  .gr-cuerpo .gr-wrap { flex: 1 1 auto; min-width: 0; }
  /* Mientras se arrastra un chip, cada celda se ofrece como destino. */
  .gr-cuerpo.arrastrando .gr-tabla td { outline: 1px dashed var(--primary-color); outline-offset: -2px; }

  .gr-paleta {
    flex: 0 0 192px;
    box-sizing: border-box;
    padding: 0.55rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-tertiary);
    max-height: 46vh;
    overflow-y: auto;
  }
  .gr-paleta-cab {
    margin-bottom: 0.45rem;
    color: var(--text-primary);
    font-size: 0.7rem;
    font-weight: 650;
    letter-spacing: -0.01em;
  }
  .gr-paleta-grupo + .gr-paleta-grupo { margin-top: 0.55rem; }
  .gr-paleta-lbl {
    display: block;
    margin-bottom: 0.25rem;
    color: var(--text-muted);
    font-size: 0.58rem;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
  }
  .gr-paleta-chips { display: flex; flex-wrap: wrap; gap: 0.25rem; }
  .gr-chip {
    padding: 0.24rem 0.48rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-secondary);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.66rem;
    font-weight: 600;
    line-height: 1.4;
    white-space: nowrap;
    cursor: grab;
    user-select: none;
    transition: background 0.13s ease, border-color 0.13s ease, color 0.13s ease;
  }
  .gr-chip:hover { background: var(--primary-light); border-color: var(--primary-color); color: var(--primary-color); }
  .gr-chip:active { cursor: grabbing; }

  /* Token dentro de la celda: píldora no editable. `:global` porque el span lo
     crea la acción `accionTokens` con innerHTML, no Svelte.
     `max-width` + `ellipsis` es la red de seguridad: una columna del grid mide
     ~45 px y una píldora más ancha se salía de la celda y se pintaba encima de
     la vecina (las celdas no recortan por sí solas). */
  :global(.gr-tok) {
    /* `inline-block` y no `inline-flex`: en un contenedor flex el texto es un
       ítem anónimo y `text-overflow` no recorta. */
    display: inline-block;
    max-width: 100%;
    padding: 0 0.3rem;
    margin: 0 1px;
    border-radius: 999px;
    background: var(--primary-light);
    border: 1px solid color-mix(in srgb, var(--primary-color) 32%, transparent);
    color: var(--primary-color);
    font-size: 0.66rem;
    font-weight: 600;
    line-height: 1.45;
    vertical-align: top;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    cursor: default;
    user-select: all;
  }
  /* Celda con un token que no existe: se marca sin romper la edición. */
  .gr-tabla td.invalida { box-shadow: inset 0 0 0 2px var(--danger); }
  .gr-tabla td.invalida .gr-celda { color: var(--danger); }

  .gr-pista {
    margin-left: auto;
    color: var(--text-muted);
    font-size: 0.68rem;
    line-height: 1.35;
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
    /* Nada de una celda puede pintarse fuera de ella: sin esto la píldora
       ancha se derramaba sobre la celda vecina. */
    overflow: hidden;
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
