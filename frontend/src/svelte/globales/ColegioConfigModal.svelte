<script lang="ts">
  /**
   * ColegioConfigModal — configuracion unificada de un colegio, en 5 pestañas:
   *   Tipo        Primaria / Secundaria (define que grados ofrece)
   *   Días        dias de clase (lunes a viernes)
   *   Asignaturas que ofrece el colegio (+ catalogo global)
   *   Grados      activos en el colegio (+ catalogo global)
   *   Secciones   catalogo global (las secciones no son por colegio)
   *
   * Los catalogos de asignatura, grado y seccion son GLOBALES: se comparten
   * entre colegios. Este modal es su unico punto de gestion desde que se
   * retiraron las paginas de catalogo del rail de Ajustes, asi que ademas de
   * asignar/activar permite crear, renombrar y eliminar entradas.
   *
   * Extraido de GlobalesPage.svelte, que NO estaba montado en ningun sitio: la
   * UI real de catalogos vive en ConfiguracionPage -> CategoryTabContent, y ahi
   * el boton de configuracion solo aparece si se le pasa `onConfigClick`. Sin
   * ese handler el boton ni se renderizaba, asi que estas opciones habian
   * desaparecido de la UI.
   *
   * Los toggles usan el patron de AGENTS.md: no hay `<input type=checkbox>`
   * controlable, la fila entera es el boton y el estado vive en el array/objeto.
   * El `switch` visual es decorativo (`pointer-events:none`).
   *
   * Estética: macOS. El panel es `ModalBase` (vidrio, radio grande, sombra
   * suave) y todo el color sale de tokens; los iconos son SVG inline.
   */
  import { bridge } from "../../lib/bridge";
  import { onDataChange } from "../../lib/autoSync";
  import { t } from "../../lib/i18n.svelte";
  import { deleteCatalogItem } from "../../lib/catalogDelete";
  import ModalBase from "../modales/ModalBase.svelte";
  import SelectMac from "../SelectMac.svelte";
  import GradoConfigModal from "./GradoConfigModal.svelte";

  export interface ColegioItem { id: number; nombre: string; cualitativo?: boolean; }
  /** Fila de cualquiera de los catálogos globales (asignatura, grado, sección). */
  interface CatalogoItem { id: number; nombre: string; cualitativo?: boolean; }
  interface ColegioDiasAsistencia {
    colegioId: number; lunes: boolean; martes: boolean; miercoles: boolean;
    jueves: boolean; viernes: boolean; sabado: boolean; domingo: boolean;
  }
  /** `get_colegio_uso`: cuántos estudiantes activos tiene cada grado/sección. */
  interface UsoColegio {
    grados: { id: number; nombre: string; alumnos: number }[];
    secciones: { id: number; nombre: string; alumnos: number }[];
  }
  type Dia = keyof Omit<ColegioDiasAsistencia, "colegioId">;
  /**
   * Catálogos globales que se pueden crear, renombrar y borrar desde el modal.
   *
   * Los grados NO están aquí: se cargan solos según el tipo del colegio
   * (Primaria 1º–6º, Secundaria 7º–11º) y no se inventan ni se borran.
   */
  type TabCatalogo = "asignatura" | "seccion";

  let { colegio = null, onClose }: { colegio?: ColegioItem | null; onClose?: () => void } = $props();

  const DIAS: Dia[] = ["lunes", "martes", "miercoles", "jueves", "viernes"];
  // `$derived` (no `const`): las etiquetas usan `t()` y deben re-traducirse al
  // cambiar el idioma. OJO: el `each` de abajo NO puede llamarse `t` porque
  // taparía la función de i18n.
  const TABS = $derived([
    { id: "tipo", label: t('ccm.tab.tipo') },
    { id: "dias", label: t('ccm.tab.dias') },
    { id: "asignaturas", label: t('ccm.tab.asignaturas') },
    { id: "grados", label: t('ccm.tab.grados') },
    { id: "secciones", label: t('ccm.tab.secciones') },
  ] as const);
  type TabId = typeof TABS[number]["id"];

  /** Los locales llevan un glifo delante; la UI dibuja SVG, así que se quita. */
  const EMOJI_RE = /[\u{1F000}-\u{1FAFF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}\u{2300}-\u{23FF}\u{21BB}\u{FE0F}\u{200D}]/gu;
  const sinEmoji = (texto: string) => texto.replace(EMOJI_RE, "").replace(/[ \t]{2,}/g, " ").trim();

  let tab = $state<TabId>("tipo");
  let nombreEdit = $state("");
  let tipo = $state("Primaria");
  let dias = $state<ColegioDiasAsistencia | null>(null);
  let diasOriginal = $state("");

  // Asignaturas: el catálogo global completo + cuáles ofrece este colegio.
  let todasAsignaturas = $state<CatalogoItem[]>([]);
  let asignadasIds = $state<number[]>([]);
  let asignadasOriginal = $state("");
  let asignaturasCualOriginal = $state<Record<number, boolean>>({});

  // Grados: catálogo global completo; la lista visible se filtra por `tipo`.
  let catalogoGrados = $state<CatalogoItem[]>([]);
  let gradosCualOriginal = $state<Record<number, boolean>>({});

  // Secciones: catálogo global (no se asignan por colegio).
  let secciones = $state<CatalogoItem[]>([]);
  let seccionesCualOriginal = $state<Record<number, boolean>>({});

  // Uso real: estudiantes activos por grado y por sección en ESTE colegio.
  // Es lo que enciende los interruptores (no hay preferencia guardada).
  let alumnosGrado = $state<Record<number, number>>({});
  let alumnosSeccion = $state<Record<number, number>>({});

  let saving = $state(false);
  /**
   * Grado cuyo currículo (qué asignaturas dicta) se está editando. Abre
   * `GradoConfigModal` encima de este: antes se llegaba por la página de
   * Grados, que ya no existe, y `grado_asignatura` no tiene otro punto de
   * edición en la app.
   */
  let gradoConfig = $state<CatalogoItem | null>(null);

  // ── Alta / renombrado de catálogos globales ───────────────────────────
  let nuevoNombre = $state<Record<TabCatalogo, string>>({ asignatura: "", seccion: "" });
  let editando = $state<{ tabla: TabCatalogo; id: number } | null>(null);
  let editandoValor = $state("");
  let catalogoBusy = $state(false);
  /** El alta de asignatura se muestra al elegir "Nueva" en el selector. */
  let creandoAsignatura = $state(false);

  /** Opción sintética del selector de asignaturas. */
  const OPCION_NUEVA = "__nueva";

  let diasDirty = $derived(dias !== null && JSON.stringify(dias) !== diasOriginal);
  let asignaturasDirty = $derived(
    colegio !== null &&
    (JSON.stringify(asignadasIds) !== asignadasOriginal ||
      todasAsignaturas.some(s => asignaturasCualOriginal[s.id] !== !!s.cualitativo))
  );
  let gradosDirty = $derived(
    colegio !== null && catalogoGrados.some(g => gradosCualOriginal[g.id] !== !!g.cualitativo)
  );
  let seccionesDirty = $derived(
    colegio !== null && secciones.some(s => seccionesCualOriginal[s.id] !== !!s.cualitativo)
  );
  let hayCambios = $derived(diasDirty || asignaturasDirty || gradosDirty || seccionesDirty);

  /** Grados que corresponden al tipo del colegio, con su uso real. */
  let grados = $derived(
    catalogoGrados
      .filter(g => esDelTipo(g.nombre))
      .map(g => ({ ...g, alumnos: alumnosGrado[g.id] ?? 0 }))
  );

  /** Asignaturas que el colegio ofrece (las demás viven en el selector). */
  let asignadas = $derived(todasAsignaturas.filter(s => asignadasIds.includes(s.id)));

  /** Opciones del selector: las que faltan por asignar + "Nueva asignatura". */
  let opcionesAsignatura = $derived([
    ...todasAsignaturas
      .filter(s => !asignadasIds.includes(s.id))
      .map(s => ({ id: s.id as number | string, nombre: s.nombre })),
    { id: OPCION_NUEVA, nombre: t('ccm.cat.nuevaAsignatura') },
  ]);

  /** Títulos de los catálogos, para los diálogos y toasts de borrado. */
  const TITULOS_CATALOGO = $derived<Record<TabCatalogo, string>>({
    asignatura: t('cfg.cat.asignatura'),
    seccion: t('cfg.cat.seccion'),
  });

  // Carga al abrir (o al cambiar de colegio). El efecto solo lee `colegio`, asi
  // que escribir el resto del estado NO lo invalida (no hace falta untrack).
  $effect(() => {
    const c = colegio;
    if (!c) return;
    tab = "tipo";
    nombreEdit = c.nombre;
    editando = null;
    creandoAsignatura = false;
    nuevoNombre = { asignatura: "", seccion: "" };
    bridge.invoke("get_colegio_dias_asistencia", { colegioId: c.id })
      .then((cfg) => {
        // Sabado/domingo se fuerzan a false: no forman parte del selector.
        dias = { ...(cfg as ColegioDiasAsistencia), sabado: false, domingo: false };
        diasOriginal = JSON.stringify(dias);
      })
      .catch(e => console.error("[ColegioConfig] días:", e));
    void cargarTipo(c.id);
    cargarAsignaturas(c.id);
    cargarGrados();
    cargarSecciones();
    cargarUso(c.id);
  });

  /** Tipo del colegio: decide qué grados se listan. */
  async function cargarTipo(colegioId: number) {
    try {
      const cols = await bridge.invoke<ColegioItem[]>("get_colegios");
      tipo = (cols.find(x => x.id === colegioId) as any)?.tipo || "Primaria";
    } catch { /* se queda con Primaria */ }
  }

  /** Asignaturas del catálogo global + cuáles ofrece este colegio. */
  async function cargarAsignaturas(colegioId: number) {
    try {
      const [todas, asignadas] = await Promise.all([
        bridge.invoke<CatalogoItem[]>("get_asignaturas"),
        bridge.invoke<CatalogoItem[]>("get_subjects_by_colegio", { colegioId }),
      ]);
      todasAsignaturas = todas;
      asignadasIds = asignadas.map(s => s.id);
      asignadasOriginal = JSON.stringify(asignadasIds);
      const mapa: Record<number, boolean> = {};
      for (const s of todas) mapa[s.id] = !!s.cualitativo;
      asignaturasCualOriginal = mapa;
    } catch (e) { console.error("[ColegioConfig] asignaturas:", e); }
  }

  /**
   * Catálogo global de grados.
   *
   * El `cualitativo` de un grado es global (`grado.cualitativo`), no por
   * colegio: es lo que leen NotasPage, ReportesPage, EvaluacionesPage y los
   * PDF. La lista visible se filtra por `tipo` (ver `grados`).
   */
  async function cargarGrados() {
    try {
      const catalogo = await bridge.invoke<CatalogoItem[]>("get_grados");
      catalogoGrados = catalogo;
      const cua: Record<number, boolean> = {};
      for (const g of catalogo) cua[g.id] = !!g.cualitativo;
      gradosCualOriginal = cua;
    } catch (e) { console.error("[ColegioConfig] grados:", e); }
  }

  /** Secciones del catálogo global (no dependen del colegio). */
  async function cargarSecciones() {
    try {
      const lista = await bridge.invoke<CatalogoItem[]>("get_secciones");
      secciones = lista;
      const cua: Record<number, boolean> = {};
      for (const s of lista) cua[s.id] = !!s.cualitativo;
      seccionesCualOriginal = cua;
    } catch (e) { console.error("[ColegioConfig] secciones:", e); }
  }

  /**
   * Estudiantes activos por grado y por sección en este colegio.
   *
   * Los interruptores de grado y sección no son una preferencia: se encienden
   * solo donde hay datos. Así el modal muestra la realidad del colegio (p. ej.
   * Manuela Ignacio tiene 3º y 5º con estudiantes, y las secciones C y D).
   */
  async function cargarUso(colegioId: number) {
    try {
      const uso = await bridge.invoke<UsoColegio>("get_colegio_uso", { colegioId });
      const gradosMapa: Record<number, number> = {};
      for (const g of uso.grados) gradosMapa[g.id] = g.alumnos;
      const seccionesMapa: Record<number, number> = {};
      for (const s of uso.secciones) seccionesMapa[s.id] = s.alumnos;
      alumnosGrado = gradosMapa;
      alumnosSeccion = seccionesMapa;
    } catch (e) { console.error("[ColegioConfig] uso:", e); }
  }

  /** "7mo grado" -> 7. */
  function numeroGrado(nombre: string): number {
    const n = parseInt(nombre, 10);
    return Number.isFinite(n) ? n : 999;
  }

  /** ¿Este grado pertenece al nivel del colegio? Primaria 1º–6º, Secundaria 7º–11º. */
  function esDelTipo(nombre: string): boolean {
    const n = numeroGrado(nombre);
    return tipo === "Secundaria" ? n >= 7 && n <= 11 : n >= 1 && n <= 6;
  }

  /** Cualitativo actual de un ítem (lo exige `update_*` para no borrarlo). */
  function cualitativoDe(tabla: TabCatalogo, id: number): boolean {
    if (tabla === "asignatura") return !!todasAsignaturas.find(s => s.id === id)?.cualitativo;
    return !!secciones.find(s => s.id === id)?.cualitativo;
  }

  /**
   * Crea una entrada en el catálogo global.
   *
   * El catálogo se comparte entre colegios: una asignatura creada aquí queda
   * disponible para que cualquier otro colegio la agregue. Si se crea desde la
   * configuración de un colegio, se deja ya asignada en él (es lo que el
   * usuario espera al pulsar "Nueva asignatura" ahí).
   */
  async function crearCatalogo(tabla: TabCatalogo) {
    const nombre = nuevoNombre[tabla].trim();
    if (!colegio || !nombre || catalogoBusy) return;
    catalogoBusy = true;
    try {
      const id = await bridge.invoke<number>(`add_${tabla}`, { nombre });
      if (tabla === "asignatura") {
        await bridge.invoke("assign_subject_to_colegio", { colegioId: colegio.id, asignaturaId: id });
        todasAsignaturas = [...todasAsignaturas, { id, nombre, cualitativo: false }];
        asignadasIds = [...asignadasIds, id];
        asignadasOriginal = JSON.stringify(asignadasIds);
        asignaturasCualOriginal = { ...asignaturasCualOriginal, [id]: false };
        creandoAsignatura = false;
        onDataChange("colegio_asignatura");
        await bridge.emit("subjects-updated");
      } else {
        secciones = [...secciones, { id, nombre, cualitativo: false }];
        seccionesCualOriginal = { ...seccionesCualOriginal, [id]: false };
      }
      nuevoNombre = { ...nuevoNombre, [tabla]: "" };
      onDataChange(tabla, { immediate: true });
      await bridge.emit("catalog-updated");
      await bridge.emit("show-toast", { message: t('ccm.toast.creado', { x: nombre }), type: "success" });
    } catch (e) {
      await bridge.emit("show-toast", { message: t('ccm.toast.errorCrear', { e: String(e) }), type: "error" });
    } finally { catalogoBusy = false; }
  }

  /** Asigna al colegio una asignatura del catálogo global (desde el selector). */
  function asignarAsignatura(id: number) {
    if (!id || asignadasIds.includes(id)) return;
    asignadasIds = [...asignadasIds, id];
  }

  /** Elección en el selector de asignaturas: una existente o "Nueva". */
  function elegirAsignatura(valor: string) {
    if (valor === OPCION_NUEVA) { creandoAsignatura = true; return; }
    const id = Number(valor);
    if (Number.isFinite(id)) asignarAsignatura(id);
  }

  /** Pasa una fila a modo edición (el nombre se cambia en el sitio). */
  function empezarEdicion(tabla: TabCatalogo, id: number, valor: string) {
    editando = { tabla, id };
    editandoValor = valor;
  }

  /** Enfoca y selecciona el input de renombrado al montarse. */
  function enfocarAlMontar(node: HTMLInputElement) {
    queueMicrotask(() => { node.focus(); node.select(); });
  }

  async function guardarEdicion() {
    const ed = editando;
    if (!ed) return;
    const nombre = editandoValor.trim();
    if (!nombre) return;
    try {
      await bridge.invoke(`update_${ed.tabla}`, { id: ed.id, nombre, cualitativo: cualitativoDe(ed.tabla, ed.id) });
      editando = null;
      if (ed.tabla === "asignatura") {
        todasAsignaturas = todasAsignaturas.map(s => s.id === ed.id ? { ...s, nombre } : s);
      } else {
        secciones = secciones.map(s => s.id === ed.id ? { ...s, nombre } : s);
      }
      onDataChange(ed.tabla, { immediate: true });
      await bridge.emit("catalog-updated");
      await bridge.emit("show-toast", { message: t('ccm.toast.nombreActualizado'), type: "success" });
    } catch (e) {
      await bridge.emit("show-toast", { message: t('ccm.toast.errorRenombrar', { e: String(e) }), type: "error" });
    }
  }

  /** Borra una entrada del catálogo global (con comprobación de dependencias). */
  async function borrarCatalogo(tabla: TabCatalogo, id: number, nombre: string) {
    if (catalogoBusy) return;
    catalogoBusy = true;
    try {
      const borrado = await deleteCatalogItem({ table: tabla, id, nombre, titulo: TITULOS_CATALOGO[tabla] });
      if (!borrado) return;
      if (tabla === "asignatura") {
        todasAsignaturas = todasAsignaturas.filter(s => s.id !== id);
        asignadasIds = asignadasIds.filter(x => x !== id);
        asignadasOriginal = JSON.stringify(asignadasIds);
        delete asignaturasCualOriginal[id];
        asignaturasCualOriginal = { ...asignaturasCualOriginal };
        onDataChange("colegio_asignatura");
        await bridge.emit("subjects-updated");
      } else {
        secciones = secciones.filter(s => s.id !== id);
        delete seccionesCualOriginal[id];
        seccionesCualOriginal = { ...seccionesCualOriginal };
      }
      onDataChange(tabla, { immediate: true });
      await bridge.emit("catalog-updated");
    } catch (e) {
      await bridge.emit("show-toast", { message: t('ccm.toast.errorBorrar', { e: String(e) }), type: "error" });
    } finally { catalogoBusy = false; }
  }

  /** Cierra el modal; si hay cambios sin guardar, pregunta. */
  export function cerrar() {
    if (!hayCambios) { onClose?.(); return; }
    bridge.dialog.ask(t('ccm.ask.cerrarMsg'), {
      title: t('ccm.ask.cerrarTitulo'), kind: "warning", okLabel: t('ccm.ask.descartar'), cancelLabel: t('ccm.ask.seguirEditando'),
    }).then(ok => { if (ok) onClose?.(); });
  }

  function toggleDia(day: Dia) {
    if (!dias) return;
    dias = { ...dias, [day]: !dias[day] };
  }
  function bulkDias(marcar: boolean) {
    if (!dias) return;
    dias = { ...dias, lunes: marcar, martes: marcar, miercoles: marcar, jueves: marcar, viernes: marcar, sabado: false, domingo: false };
  }
  function toggleAsignatura(id: number) {
    asignadasIds = asignadasIds.includes(id) ? asignadasIds.filter(x => x !== id) : [...asignadasIds, id];
  }
  function toggleGradoCualitativo(g: CatalogoItem) {
    catalogoGrados = catalogoGrados.map(x => x.id === g.id ? { ...x, cualitativo: !x.cualitativo } : x);
  }
  function toggleSeccionCualitativo(s: CatalogoItem) {
    secciones = secciones.map(x => x.id === s.id ? { ...x, cualitativo: !x.cualitativo } : x);
  }

  async function guardarDias() {
    if (!dias || !colegio || !diasDirty) return;
    if (!await bridge.dialog.ask(t('ccm.ask.aplicarDias', { nombre: colegio.nombre }), { title: t('ccm.ask.confirmarTitulo'), kind: "info", okLabel: t('comun.guardar'), cancelLabel: t('comun.cancelar') })) return;
    saving = true;
    try {
      await bridge.invoke("save_colegio_dias_asistencia", { config: dias });
      diasOriginal = JSON.stringify(dias);
      onDataChange("colegio_dias_asistencia");
      await bridge.emit("show-toast", { message: t('ccm.toast.configGuardada'), type: "success" });
      await bridge.emit("catalog-updated");
    } catch (e) { await bridge.emit("show-toast", { message: t('ccm.toast.errorConfig', { e: String(e) }), type: "error" }); }
    finally { saving = false; }
  }

  function toggleAsignaturaCualitativo(s: CatalogoItem) {
    todasAsignaturas = todasAsignaturas.map(x => x.id === s.id ? { ...x, cualitativo: !x.cualitativo } : x);
  }

  async function guardarAsignaturas() {
    if (!colegio || !asignaturasDirty) return;
    if (!await bridge.dialog.ask(t('ccm.ask.aplicarAsig', { nombre: colegio.nombre }), { title: t('ccm.ask.confirmarTitulo'), kind: "info", okLabel: t('comun.guardar'), cancelLabel: t('comun.cancelar') })) return;
    saving = true;
    try {
      const prev: number[] = JSON.parse(asignadasOriginal);
      for (const id of asignadasIds) {
        if (!prev.includes(id)) await bridge.invoke("assign_subject_to_colegio", { colegioId: colegio.id, asignaturaId: id });
      }
      for (const id of prev) {
        if (!asignadasIds.includes(id)) await bridge.invoke("unassign_subject_from_colegio", { colegioId: colegio.id, asignaturaId: id });
      }
      // El cualitativo de la asignatura tambien es GLOBAL (`asignatura.cualitativo`).
      const mapa: Record<number, boolean> = {};
      let tocoCualitativo = false;
      for (const s of todasAsignaturas) {
        if (asignaturasCualOriginal[s.id] !== !!s.cualitativo) {
          await bridge.invoke("update_asignatura", { id: s.id, nombre: s.nombre, cualitativo: !!s.cualitativo });
          tocoCualitativo = true;
        }
        mapa[s.id] = !!s.cualitativo;
      }
      asignadasOriginal = JSON.stringify(asignadasIds);
      asignaturasCualOriginal = mapa;
      onDataChange("colegio_asignatura");
      if (tocoCualitativo) onDataChange("asignatura", { immediate: true });
      await bridge.emit("show-toast", { message: t('ccm.toast.asigGuardada'), type: "success" });
      await bridge.emit("subjects-updated");
      await bridge.emit("catalog-updated");
    } catch (e) { await bridge.emit("show-toast", { message: t('ccm.toast.errorAsig', { e: String(e) }), type: "error" }); }
    finally { saving = false; }
  }

  /**
   * Guarda el `cualitativo` de los grados (global).
   *
   * No hay nada que guardar en `colegio_grado`: los interruptores de grado son
   * el reflejo de los estudiantes activos, no una preferencia editable.
   */
  async function guardarGrados() {
    if (!colegio || !gradosDirty) return;
    if (!await bridge.dialog.ask(t('ccm.ask.aplicarGrados', { nombre: colegio.nombre }), { title: t('ccm.ask.confirmarTitulo'), kind: "info", okLabel: t('comun.guardar'), cancelLabel: t('comun.cancelar') })) return;
    saving = true;
    try {
      const cua: Record<number, boolean> = {};
      for (const g of catalogoGrados) {
        if (gradosCualOriginal[g.id] !== !!g.cualitativo) {
          await bridge.invoke("update_grado", { id: g.id, nombre: g.nombre, cualitativo: !!g.cualitativo });
        }
        cua[g.id] = !!g.cualitativo;
      }
      gradosCualOriginal = cua;
      onDataChange("grado", { immediate: true });
      await bridge.emit("show-toast", { message: t('ccm.toast.gradosGuardados'), type: "success" });
      await bridge.emit("catalog-updated");
    } catch (e) { await bridge.emit("show-toast", { message: t('ccm.toast.errorGrados', { e: String(e) }), type: "error" }); }
    finally { saving = false; }
  }

  async function guardarSecciones() {
    if (!colegio || !seccionesDirty) return;
    if (!await bridge.dialog.ask(t('ccm.ask.aplicarSecciones'), { title: t('ccm.ask.confirmarTitulo'), kind: "info", okLabel: t('comun.guardar'), cancelLabel: t('comun.cancelar') })) return;
    saving = true;
    try {
      const mapa: Record<number, boolean> = {};
      for (const s of secciones) {
        if (seccionesCualOriginal[s.id] !== !!s.cualitativo) {
          await bridge.invoke("update_seccion", { id: s.id, nombre: s.nombre, cualitativo: !!s.cualitativo });
        }
        mapa[s.id] = !!s.cualitativo;
      }
      seccionesCualOriginal = mapa;
      onDataChange("seccion", { immediate: true });
      await bridge.emit("show-toast", { message: t('ccm.toast.seccionesGuardadas'), type: "success" });
      await bridge.emit("catalog-updated");
    } catch (e) { await bridge.emit("show-toast", { message: t('ccm.toast.errorSecciones', { e: String(e) }), type: "error" }); }
    finally { saving = false; }
  }

  async function guardarTipo() {
    if (!colegio) return;
    saving = true;
    try {
      await bridge.invoke("update_colegio", { id: colegio.id, nombre: colegio.nombre, cualitativo: colegio.cualitativo || false, tipo });
      onDataChange("colegio");
      await bridge.emit("catalog-updated");
      await bridge.emit("show-toast", { message: t('ccm.toast.tipoGuardado'), type: "success" });
    } catch (e) { await bridge.emit("show-toast", { message: t('ccm.toast.errorGuardar', { e: String(e) }), type: "error" }); }
    finally { saving = false; }
  }

  async function guardarNombre() {
    if (!colegio || !nombreEdit.trim()) return;
    const nuevo = nombreEdit.trim();
    if (nuevo === colegio.nombre) return;
    saving = true;
    try {
      await bridge.invoke("update_colegio", { id: colegio.id, nombre: nuevo, cualitativo: colegio.cualitativo || false, tipo });
      onDataChange("colegio");
      await bridge.emit("catalog-updated");
      await bridge.emit("show-toast", { message: t('ccm.toast.nombreActualizado'), type: "success" });
    } catch (e) { await bridge.emit("show-toast", { message: t('ccm.toast.errorRenombrar', { e: String(e) }), type: "error" }); }
    finally { saving = false; }
  }
</script>

{#if colegio}
  <!-- ── Piezas compartidas por las tres pestañas de catálogo ──────────────
       Se declaran como snippets porque la fila (switch + estrella + lápiz +
       papelera) se repite igual en asignaturas, grados y secciones. -->

  {#snippet estrella(on: boolean, accion: () => void)}
    <button
      type="button"
      class="cc-cual"
      class:on={on}
      title={on ? t('ccm.asig.titleQuitarCual') : t('ccm.asig.titleMarcarCual')}
      onclick={accion}
      aria-label={on ? t('ccm.asig.titleQuitarCual') : t('ccm.asig.titleMarcarCual')}
    >
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M12 3l2.6 5.3 5.9.9-4.3 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8L3.5 9.2l5.9-.9L12 3z" />
      </svg>
    </button>
  {/snippet}

  {#snippet accionesCatalogo(tabla: TabCatalogo, id: number, nombre: string)}
    <button
      type="button"
      class="cc-edit"
      onclick={() => empezarEdicion(tabla, id, nombre)}
      title={t('ccm.cat.titleEditar')}
      aria-label={t('ccm.cat.titleEditar')}
    >
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M12 20h9" />
        <path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z" />
      </svg>
    </button>
    <button
      type="button"
      class="cc-del"
      onclick={() => borrarCatalogo(tabla, id, nombre)}
      disabled={catalogoBusy}
      title={t('cat.eliminar')}
      aria-label={t('cat.eliminar')}
    >
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M3 6h18" />
        <path d="M8 6V4h8v2" />
        <path d="M6 6l1 14a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-14" />
        <path d="M10 11v6M14 11v6" />
      </svg>
    </button>
  {/snippet}

  {#snippet editorNombre()}
    <input
      class="cc-input cc-input-inline"
      bind:value={editandoValor}
      use:enfocarAlMontar
      onkeydown={(e) => {
        if (e.key === "Enter") { e.preventDefault(); guardarEdicion(); }
        else if (e.key === "Escape") { editando = null; }
      }}
    />
    <button type="button" class="cc-ok" onclick={guardarEdicion} title={t('comun.guardar')} aria-label={t('comun.guardar')}>
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M4 12.5 9 17.5 20 6.5" />
      </svg>
    </button>
    <button type="button" class="cc-edit" onclick={() => editando = null} title={t('comun.cancelar')} aria-label={t('comun.cancelar')}>
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M6 6l12 12M18 6 6 18" />
      </svg>
    </button>
  {/snippet}

  {#snippet altaCatalogo(tabla: TabCatalogo, placeholder: string)}
    <div class="cc-add">
      <input
        class="cc-input"
        bind:value={nuevoNombre[tabla]}
        placeholder={placeholder}
        onkeydown={(e) => { if (e.key === "Enter") { e.preventDefault(); crearCatalogo(tabla); } }}
      />
      <button
        type="button"
        class="cc-btn-sec"
        onclick={() => crearCatalogo(tabla)}
        disabled={catalogoBusy || !nuevoNombre[tabla].trim()}
      >{t('ccm.cat.agregar')}</button>
    </div>
  {/snippet}

  <ModalBase
    abierto={true}
    titulo={colegio.nombre}
    onCerrar={cerrar}
    ancho="540px"
    anchoMaximo="540px"
  >
    <!-- Cabecera: icono + línea de contexto -->
    <div class="cc-top">
      <span class="cc-top-icon" aria-hidden="true">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
          <path d="M3 21h18" />
          <path d="M5 21V9l7-5 7 5v12" />
          <path d="M10 21v-6h4v6" />
        </svg>
      </span>
      <span class="cc-top-txt">{t('ccm.tipo.desc')}</span>
    </div>

    <!-- Editar nombre -->
    <div class="cc-nombre-row">
      <input class="cc-input" bind:value={nombreEdit} placeholder={t('ccm.ph.nombre')} />
      {#if nombreEdit !== colegio.nombre}
        <button class="cc-btn-sec" onclick={guardarNombre} disabled={saving}>
          {saving ? '...' : t('ccm.btn.renombrar')}
        </button>
      {/if}
    </div>

    <!-- Segmented control -->
    <div
      class="cc-tabs"
      role="tablist"
      onclick={(e) => {
        if (e.target !== e.currentTarget) return;
        const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
        if (rect.width <= 0) return;
        const idx = Math.min(
          TABS.length - 1,
          Math.max(0, Math.floor(((e.clientX - rect.left) / rect.width) * TABS.length)),
        );
        tab = TABS[idx].id;
      }}
    >
      {#each TABS as pestania}
        <button
          type="button"
          role="tab"
          aria-selected={tab === pestania.id}
          class="cc-tab"
          class:on={tab === pestania.id}
          onclick={() => tab = pestania.id}
        >{sinEmoji(pestania.label)}</button>
      {/each}
    </div>

    <div class="cc-panel">
      <!-- TIPO -->
      {#if tab === "tipo"}
        <div class="cc-col">
          {#each [
            { value: "Primaria", label: t('welcome.wizard.primaria'), desc: t('ccm.tipo.primariaDesc'), icon: "escuela" },
            { value: "Secundaria", label: t('welcome.wizard.secundaria'), desc: t('ccm.tipo.secundariaDesc'), icon: "birrete" },
          ] as option}
            <button type="button" class="cc-opcion" class:on={tipo === option.value} onclick={() => tipo = option.value}>
              <span class="cc-opcion-icon" aria-hidden="true">
                {#if option.icon === "escuela"}
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M3 21h18" />
                    <path d="M5 21V9l7-5 7 5v12" />
                    <path d="M10 21v-6h4v6" />
                  </svg>
                {:else}
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
                    <path d="m22 10-10-5L2 10l10 5 10-5z" />
                    <path d="M6 12v5c0 1 2.5 2.5 6 2.5s6-1.5 6-2.5v-5" />
                  </svg>
                {/if}
              </span>
              <span class="cc-opcion-text">
                <span class="cc-opcion-titulo">{option.label}</span>
                <span class="cc-opcion-desc">{option.desc}</span>
              </span>
              {#if tipo === option.value}
                <span class="cc-opcion-check" aria-hidden="true">
                  <svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M3.5 8.5 6.5 11.5 12.5 4.5" />
                  </svg>
                </span>
              {/if}
            </button>
          {/each}
          <button class="cc-btn-primario cc-btn-full" onclick={guardarTipo} disabled={saving}>
            {saving ? t('ccm.guardando') : t('ccm.btn.guardarTipo')}
          </button>
        </div>

      <!-- DÍAS -->
      {:else if tab === "dias"}
        <div class="cc-col">
          <div class="cc-bulk">
            <button type="button" class="cc-bulk-btn cc-bulk-on" onclick={() => bulkDias(true)}>{t('ccm.dias.marcarTodos')}</button>
            <button type="button" class="cc-bulk-btn cc-bulk-off" onclick={() => bulkDias(false)}>{t('ccm.dias.desmarcarTodos')}</button>
          </div>
          <div class="cc-dias">
            {#each DIAS as day}
              {@const on = dias?.[day] ?? false}
              <button type="button" class="cc-dia" class:on={on} onclick={() => toggleDia(day)}>
                <span class="mac-switch mac-switch-sm" class:on={on} aria-hidden="true">
                  <span class="mac-knob"></span>
                </span>
                <span class="cc-dia-label">{day}</span>
              </button>
            {/each}
          </div>
          {#if diasDirty}
            <button class="cc-btn-primario cc-btn-full" onclick={guardarDias} disabled={saving}>
              {saving ? t('ccm.guardando') : t('ccm.btn.guardarDias')}
            </button>
          {/if}
        </div>

      <!-- ASIGNATURAS -->
      {:else if tab === "asignaturas"}
        <div class="cc-col">
          <p class="cc-desc">{t('ccm.asig.desc')}</p>
          <div class="cc-lista">
            {#each asignadas as sub (sub.id)}
              <div class="cc-item">
                {#if editando?.tabla === "asignatura" && editando.id === sub.id}
                  {@render editorNombre()}
                {:else}
                  <!-- Dos controles independientes: la fila es `div` (no `button`)
                       porque anidar botones seria HTML invalido. -->
                  <button type="button" class="cc-main" onclick={() => toggleAsignatura(sub.id)} title={t('ccm.asig.titleQuitar')}>
                    <span class="mac-switch mac-switch-sm on" aria-hidden="true">
                      <span class="mac-knob"></span>
                    </span>
                    <span class="cc-label on">{sub.nombre}</span>
                  </button>
                  {@render estrella(!!sub.cualitativo, () => toggleAsignaturaCualitativo(sub))}
                  {@render accionesCatalogo("asignatura", sub.id, sub.nombre)}
                {/if}
              </div>
            {:else}
              <p class="cc-vacio">{t('ccm.asig.vacio')}</p>
            {/each}
          </div>

          <!-- Selector: asignaturas del catálogo global que este colegio aún no
               dicta. La última opción crea una nueva para todo el catálogo. -->
          <SelectMac
            label={t('ccm.asig.agregar')}
            value=""
            options={opcionesAsignatura}
            placeholder={t('ccm.asig.elegir')}
            onchange={elegirAsignatura}
          />
          {#if creandoAsignatura}
            {@render altaCatalogo("asignatura", t('ccm.cat.nuevaAsignatura'))}
          {/if}
          {#if asignaturasDirty}
            <button class="cc-btn-primario cc-btn-full" onclick={guardarAsignaturas} disabled={saving}>
              {saving ? t('ccm.guardando') : t('ccm.btn.guardarAsig')}
            </button>
          {/if}
        </div>

      <!-- GRADOS (se cargan según el tipo; el interruptor refleja los datos) -->
      {:else if tab === "grados"}
        <div class="cc-col">
          <p class="cc-desc">{t('ccm.grados.desc')}</p>
          <div class="cc-lista">
            {#each grados as g (g.id)}
              {@const enUso = g.alumnos > 0}
              <div class="cc-item" class:on={enUso} class:inactivo={!enUso}>
                <div class="cc-main cc-main-uso" title={enUso ? t('ccm.uso.conAlumnos', { n: g.alumnos }) : t('ccm.uso.sinAlumnos')}>
                  <span class="mac-switch mac-switch-sm" class:on={enUso} aria-hidden="true">
                    <span class="mac-knob"></span>
                  </span>
                  <span class="cc-label" class:on={enUso}>{g.nombre}</span>
                  <span class="cc-count">{g.alumnos}</span>
                </div>
                {@render estrella(!!g.cualitativo, () => toggleGradoCualitativo(g))}
                <!-- Currículo del grado: qué asignaturas dicta. -->
                <button
                  type="button"
                  class="cc-edit"
                  onclick={() => gradoConfig = g}
                  title={t('ccm.grados.titleMaterias')}
                  aria-label={t('ccm.grados.titleMaterias')}
                >
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                    <path d="M4.5 19.2A2.7 2.7 0 0 1 7.2 16.5h12.3" />
                    <path d="M7.2 3.5h12.3v17H7.2a2.7 2.7 0 0 1-2.7-2.7V6.2a2.7 2.7 0 0 1 2.7-2.7z" />
                  </svg>
                </button>
              </div>
            {:else}
              <p class="cc-vacio">{t('ccm.grados.vacio')}</p>
            {/each}
          </div>
          {#if gradosDirty}
            <button class="cc-btn-primario cc-btn-full" onclick={guardarGrados} disabled={saving}>
              {saving ? t('ccm.guardando') : t('ccm.btn.guardarGrados')}
            </button>
          {/if}
        </div>

      <!-- SECCIONES (globales: no se asignan por colegio) -->
      {:else if tab === "secciones"}
        <div class="cc-col">
          <p class="cc-desc">{t('ccm.secciones.desc')}</p>
          <div class="cc-lista">
            {#each secciones as s (s.id)}
              {@const alumnos = alumnosSeccion[s.id] ?? 0}
              {@const enUso = alumnos > 0}
              <div class="cc-item" class:on={enUso} class:inactivo={!enUso}>
                {#if editando?.tabla === "seccion" && editando.id === s.id}
                  {@render editorNombre()}
                {:else}
                  <div class="cc-main cc-main-uso" title={enUso ? t('ccm.uso.conAlumnos', { n: alumnos }) : t('ccm.uso.sinAlumnos')}>
                    <span class="mac-switch mac-switch-sm" class:on={enUso} aria-hidden="true">
                      <span class="mac-knob"></span>
                    </span>
                    <span class="cc-label" class:on={enUso}>{s.nombre}</span>
                    <span class="cc-count">{alumnos}</span>
                  </div>
                  {@render estrella(!!s.cualitativo, () => toggleSeccionCualitativo(s))}
                  {@render accionesCatalogo("seccion", s.id, s.nombre)}
                {/if}
              </div>
            {:else}
              <p class="cc-vacio">{t('ccm.cat.vacio')}</p>
            {/each}
          </div>
          {@render altaCatalogo("seccion", t('ccm.cat.nuevaSeccion'))}
          {#if seccionesDirty}
            <button class="cc-btn-primario cc-btn-full" onclick={guardarSecciones} disabled={saving}>
              {saving ? t('ccm.guardando') : t('ccm.btn.guardarSecciones')}
            </button>
          {/if}
        </div>
      {/if}
    </div>
  </ModalBase>

  <!-- Currículo de un grado (asignaturas que dicta). Se abre encima de este
       modal; `ModalBase` lo portea al body, así que el apilado es correcto. -->
  <GradoConfigModal grado={gradoConfig} onClose={() => gradoConfig = null} />
{/if}

<style>
  .cc-top {
    display: flex; align-items: center; gap: 0.6rem;
    padding-bottom: 0.85rem; margin-bottom: 0.85rem;
    border-bottom: 1px solid var(--border-light);
  }
  .cc-top-icon {
    width: 34px; height: 34px; flex: none;
    display: flex; align-items: center; justify-content: center;
    border-radius: var(--radius); color: var(--primary-color);
    background: var(--bg-tertiary); border: 1px solid var(--border);
  }
  .cc-top-txt { font-size: 0.78rem; color: var(--text-secondary); line-height: 1.45; }

  /* Editar nombre */
  .cc-nombre-row { display: flex; align-items: center; gap: 0.5rem; margin-bottom: 0.75rem; }
  .cc-input {
    flex: 1; min-width: 0;
    padding: 0.5rem 0.7rem;
    background: var(--input-bg); border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    color: var(--text-primary); font-family: inherit; font-size: 0.85rem; outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .cc-input:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  /* Segmented control */
  .cc-tabs {
    display: flex; gap: 3px; padding: 4px;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    touch-action: manipulation;
  }
  .cc-tab {
    flex: 1; min-width: 0;
    padding: 0.45rem 0.4rem;
    border: none; border-radius: var(--radius-sm);
    background: transparent; color: var(--text-secondary);
    font-family: inherit; font-size: 0.76rem; font-weight: 600; cursor: pointer;
    transition: background 0.15s ease, color 0.15s ease;
    touch-action: manipulation;
    -webkit-tap-highlight-color: transparent;
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .cc-tab:hover { color: var(--text-primary); }
  .cc-tab.on {
    background: var(--primary-color); color: #fff;
    box-shadow: var(--shadow-sm);
  }

  .cc-panel { padding-top: 0.85rem; }
  .cc-col { display: flex; flex-direction: column; gap: 0.55rem; }
  .cc-desc { margin: 0; color: var(--text-secondary); font-size: 0.78rem; line-height: 1.45; }
  .cc-vacio { color: var(--text-muted); font-size: 0.8rem; text-align: center; padding: 1rem; margin: 0; }

  /* Tipo: opciones con icono */
  .cc-opcion {
    display: flex; align-items: center; gap: 0.7rem;
    width: 100%; padding: 0.8rem 0.9rem;
    border-radius: var(--radius);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    cursor: pointer; text-align: left;
    font-family: inherit;
    transition: border-color 0.15s ease, background 0.15s ease;
  }
  .cc-opcion:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .cc-opcion.on { border-color: var(--primary-color); background: var(--primary-light); }
  .cc-opcion-icon {
    width: 34px; height: 34px; flex: none;
    display: flex; align-items: center; justify-content: center;
    border-radius: var(--radius-sm);
    background: var(--bg-elevated); border: 1px solid var(--border);
    color: var(--text-secondary);
  }
  .cc-opcion.on .cc-opcion-icon { color: var(--primary-color); }
  .cc-opcion-text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
  .cc-opcion-titulo { font-size: 0.88rem; font-weight: 600; color: var(--text-primary); }
  .cc-opcion-desc { font-size: 0.73rem; color: var(--text-secondary); }
  .cc-opcion-check {
    width: 20px; height: 20px; flex: none;
    display: flex; align-items: center; justify-content: center;
    border-radius: 50%; background: var(--primary-color); color: #fff;
  }

  /* Botones */
  .cc-btn-primario {
    padding: 0.55rem 1.1rem;
    background: var(--primary-color); color: #fff;
    border: none; border-radius: var(--radius-sm);
    font-family: inherit; font-size: 0.83rem; font-weight: 600; cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: background 0.15s ease, opacity 0.15s ease;
  }
  .cc-btn-primario:hover:not(:disabled) { background: var(--primary-hover); }
  .cc-btn-primario:disabled { opacity: 0.6; cursor: default; }
  .cc-btn-full { width: 100%; margin-top: 0.35rem; }
  .cc-btn-sec {
    padding: 0.45rem 0.8rem;
    background: var(--bg-tertiary); color: var(--text-primary);
    border: 1px solid var(--border); border-radius: var(--radius-sm);
    font-family: inherit; font-size: 0.78rem; font-weight: 600; cursor: pointer;
    white-space: nowrap;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .cc-btn-sec:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--border-hover); }
  .cc-btn-sec:disabled { opacity: 0.6; cursor: default; }

  /* Acciones masivas */
  .cc-bulk { display: flex; gap: 0.4rem; }
  .cc-bulk-btn {
    flex: 1; padding: 0.4rem; font-size: 0.74rem; border-radius: var(--radius-sm);
    cursor: pointer; font-family: inherit; font-weight: 600;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .cc-bulk-on {
    border: 1px solid var(--primary-color); background: var(--primary-light); color: var(--primary-color);
  }
  .cc-bulk-on:hover { background: var(--bg-hover); }
  .cc-bulk-off {
    border: 1px solid var(--border); background: var(--bg-tertiary); color: var(--text-secondary);
  }
  .cc-bulk-off:hover { background: var(--bg-hover); }

  /* Grilla de días: toggles (nunca checkboxes) */
  .cc-dias {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
    gap: 0.45rem;
  }
  .cc-dia {
    display: flex; align-items: center; gap: 0.6rem;
    padding: 0.55rem 0.7rem;
    border-radius: var(--radius);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    cursor: pointer; text-align: left;
    font-family: inherit;
    transition: border-color 0.15s ease, background 0.15s ease;
  }
  .cc-dia:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .cc-dia.on { border-color: var(--primary-color); background: var(--primary-light); }
  .cc-dia-label {
    flex: 1; min-width: 0; font-size: 0.82rem; font-weight: 500;
    color: var(--text-secondary); text-transform: capitalize;
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .cc-dia.on .cc-dia-label { font-weight: 600; color: var(--text-primary); }

  /* Filas de la lista (asignaturas / grados) */
  .cc-lista { display: flex; flex-direction: column; gap: 0.4rem; }
  .cc-item {
    display: flex; align-items: center; gap: 0.6rem;
    padding: 0.55rem 0.7rem;
    border-radius: var(--radius);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    transition: border-color 0.15s ease, background 0.15s ease, opacity 0.15s ease;
  }
  .cc-item:hover { background: var(--bg-hover); }
  .cc-item.on { border-color: var(--primary-color); }
  .cc-item.inactivo { opacity: 0.6; }
  .cc-main {
    flex: 1; min-width: 0; display: flex; align-items: center; gap: 0.6rem;
    background: none; border: none; padding: 0; cursor: pointer; text-align: left;
    font-family: inherit;
  }
  /* Fila de solo lectura: el interruptor refleja los datos, no se pulsa. */
  .cc-main-uso { cursor: default; }
  /* Contador de estudiantes de la fila (grados y secciones). */
  .cc-count {
    flex: none; min-width: 24px; padding: 1px 6px;
    border-radius: 999px; text-align: center;
    font-size: 0.7rem; font-weight: 600; font-variant-numeric: tabular-nums;
    color: var(--text-secondary); background: var(--bg-secondary);
    border: 1px solid var(--border);
  }
  .cc-item.on .cc-count { color: var(--text-primary); border-color: var(--border-hover); }
  .cc-label {
    flex: 1; min-width: 0; font-size: 0.85rem; font-weight: 500; color: var(--text-secondary);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .cc-label.on { font-weight: 600; color: var(--text-primary); }

  .cc-cual {
    flex: none;
    width: 30px; height: 26px; padding: 0;
    display: flex; align-items: center; justify-content: center;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border); background: var(--bg-secondary);
    color: var(--text-muted); cursor: pointer;
    transition: background 0.15s ease, color 0.15s ease, border-color 0.15s ease;
  }
  .cc-cual:hover { color: var(--warning); border-color: var(--border-hover); }
  .cc-cual.on { color: var(--warning); border-color: var(--warning); background: var(--bg-tertiary); }

  .cc-del {
    flex: none;
    width: 30px; height: 26px; padding: 0;
    display: flex; align-items: center; justify-content: center;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border); background: var(--bg-tertiary);
    color: var(--danger); cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .cc-del:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--danger); }
  .cc-del:disabled { opacity: 0.5; cursor: default; }

  /* Renombrar / confirmar dentro de la fila */
  .cc-edit,
  .cc-ok {
    flex: none;
    width: 30px; height: 26px; padding: 0;
    display: flex; align-items: center; justify-content: center;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border); background: var(--bg-tertiary);
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease, color 0.15s ease;
  }
  .cc-edit { color: var(--text-muted); }
  .cc-edit:hover { background: var(--bg-hover); border-color: var(--border-hover); color: var(--text-primary); }
  .cc-ok { color: var(--primary-color); border-color: var(--primary-color); }
  .cc-ok:hover { background: var(--bg-hover); }
  .cc-input-inline { flex: 1; min-width: 0; padding: 0.3rem 0.5rem; font-size: 0.83rem; }

  /* Alta de una entrada del catálogo global */
  .cc-add { display: flex; align-items: center; gap: 0.5rem; margin-top: 0.15rem; }

  /* Switch macOS decorativo */
  .mac-switch {
    position: relative; display: inline-flex; align-items: center; flex-shrink: 0;
    width: 40px; height: 24px; padding: 0; border: none; background: none;
    pointer-events: none;
  }
  .mac-switch::before {
    content: ''; position: absolute; inset: 0;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    border-radius: 999px;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .mac-switch.on::before { background: var(--primary-color); border-color: transparent; }
  .mac-knob {
    position: absolute; left: 3px; top: 50%;
    width: 16px; height: 16px; border-radius: 50%;
    background: #fff; transform: translateY(-50%);
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.3);
    transition: transform 0.15s ease;
  }
  .mac-switch.on .mac-knob { transform: translateY(-50%) translateX(16px); }
</style>
