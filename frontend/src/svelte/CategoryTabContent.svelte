<script module lang="ts">
  export interface CategoryItem { id: number; nombre: string; activo?: boolean; cualitativo?: boolean; }
  export interface CategoryConfig {
    title: string;
    table: string;
    endpoints: { get: string; add: string; update: string; delete: string; setActive?: string; updateOrder?: string };
    hideDefault?: boolean;
    ocultarToggleSiUnico?: boolean;
  }
</script>

<script lang="ts">
  import { onMount, untrack } from "svelte";
  import { bridge } from "../lib/bridge";
  import { onDataChange } from "../lib/autoSync";
  import { registerBackHandler } from "../lib/androidBack";
  // OJO: `t()` de i18n. Nunca declarar una variable local llamada `t` aquí.
  import { t } from "../lib/i18n.svelte";
  import { deleteCatalogItem, type DeleteCheckResponse } from "../lib/catalogDelete";
  import { numeroAnioLectivo } from "../lib/catalogo";
  import ModalBase from "./modales/ModalBase.svelte";
  import ConfirmarBorradoAnoModal from "./modales/ConfirmarBorradoAnoModal.svelte";

  let { config, onConfigClick, accentColor = 'var(--primary-color)', accentIcon = '', headerExtra, rowExtra }: {
    config: CategoryConfig;
    onConfigClick?: (item: CategoryItem) => void;
    accentColor?: string;
    accentIcon?: string;
    headerExtra?: import('svelte').Snippet;
    /**
     * Optional per-row content, rendered just before the action buttons. It lets
     * one catalog (Año Lectivo) inject its own control into the row without
     * forking this generic list. Catalogs that do not pass it are unchanged.
     */
    rowExtra?: import('svelte').Snippet<[CategoryItem]>;
  } = $props();

  const isAndroid = /Android/i.test(navigator.userAgent);

  /**
   * Título visible del catálogo. Se deriva de `config.table` (id de dominio) y
   * NO de `config.title`: ese valor en español se sigue usando para las
   * comparaciones (`config.title === "Colegio"`), que no se traducen.
   * Va en `$derived` (no en `const`) para que cambie al cambiar el idioma.
   * Mapa y no `t(\`cfg.cat.${...}\`)`: `config.table` es `string` y el tipo de
   * clave de `t()` es una unión de literales, así que el template no compila.
   */
  const CAT_TITULOS = $derived<Record<string, string>>({
    'ano_lectivo': t('cfg.cat.ano_lectivo'),
    'asignatura': t('cfg.cat.asignatura'),
    'colegio': t('cfg.cat.colegio'),
    'grado': t('cfg.cat.grado'),
    'seccion': t('cfg.cat.seccion'),
  });
  const titulo = $derived(CAT_TITULOS[config.table] ?? config.title);

  // ── Iconos SVG (nada de emojis) ──────────────────────────────────────
  // El ícono del catálogo se elige por `config.table`. `accentIcon` se
  // conserva como prop (la usa `ConfiguracionPage`) y se usa como clave de
  // respaldo: los emojis que se pasaban antes NO se renderizan.
  const SVG = (paths: string, w = 18) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${w}" height="${w}" aria-hidden="true">${paths}</svg>`;

  const ICONO_CAT: Record<string, string> = {
    ano_lectivo: SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>'),
    asignatura: SVG('<path d="M4.5 19.2A2.7 2.7 0 0 1 7.2 16.5h12.3"/><path d="M7.2 3.5h12.3v17H7.2a2.7 2.7 0 0 1-2.7-2.7V6.2a2.7 2.7 0 0 1 2.7-2.7z"/>'),
    colegio: SVG('<path d="M3.5 10.6 12 4l8.5 6.6"/><path d="M5.6 9.4V19h12.8V9.4"/><path d="M9.8 19v-5.2h4.4V19"/>'),
    grado: SVG('<path d="M4 3.5v16.5h16"/><path d="M8.5 16.5v-5M12.5 16.5V7.5M16.5 16.5v-8"/>'),
    seccion: SVG('<circle cx="9.3" cy="8.2" r="3.1"/><path d="M3.6 19.6a5.7 5.7 0 0 1 11.4 0"/><path d="M16.1 5.6a3.1 3.1 0 0 1 0 5.9M17.6 19.6a5.6 5.6 0 0 0-2.3-4.5"/>'),
    generico: SVG('<path d="M8.5 6.5h11M8.5 12h11M8.5 17.5h11"/><path d="M4.2 6.5h.01M4.2 12h.01M4.2 17.5h.01"/>'),
  };

  const ICO = {
    mas: SVG('<path d="M12 5v14M5 12h14"/>', 16),
    lapiz: SVG('<path d="M12.4 20.5H21"/><path d="M16.4 3.9a2.1 2.1 0 0 1 3 3L8.6 17.7 4 19l1.3-4.6z"/>', 16),
    papelera: SVG('<path d="M3.6 6.5h16.8"/><path d="M8.6 6.5V4.9A1.9 1.9 0 0 1 10.5 3h3a1.9 1.9 0 0 1 1.9 1.9v1.6"/><path d="M18.4 6.5 17.6 19a1.9 1.9 0 0 1-1.9 1.8H8.3A1.9 1.9 0 0 1 6.4 19L5.6 6.5"/><path d="M10.2 10.8v5.6M13.8 10.8v5.6"/>', 16),
    engranaje: SVG('<circle cx="12" cy="12" r="3.2"/><path d="M12 2.8v2.4M12 18.8v2.4M21.2 12h-2.4M5.2 12H2.8M18.5 5.5l-1.7 1.7M7.2 16.8l-1.7 1.7M18.5 18.5l-1.7-1.7M7.2 7.2 5.5 5.5"/>', 16),
    agarre: SVG('<path d="M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01"/>', 16),
    check: SVG('<path d="M4.6 12.4 9.4 17.2 19.4 6.6"/>', 13),
  };

  /** Ícono del catálogo (acento chico, nunca el fondo). */
  const icono = $derived(ICONO_CAT[config.table] ?? ICONO_CAT[accentIcon] ?? ICONO_CAT.generico);

  // ---- Estado: lista del servidor (snapshot) + draft local ----
  let items: CategoryItem[] = $state([]);
  let original: CategoryItem[] = $state([]);
  // Altas pendientes (sin id real aún)
  let nuevos: { tempId: number; nombre: string; cualitativo: boolean }[] = $state([]);
  let tempCounter = -1;

  let saving = $state(false);
  let isDeleting = $state(false);
  /** Typed confirmation for a school year with data. */
  let borradoAnio: { item: CategoryItem; check: DeleteCheckResponse } | null = $state(null);
  let resolverBorradoAnio: ((ok: boolean) => void) | null = null;
  let selectedIds: Set<number> = $state(new Set());
  let draggedItem: CategoryItem | null = $state(null);
  let promptInput: HTMLInputElement | undefined = $state(undefined);

  // Prompt (entrada de nombre — modal glass; la CONFIRMACIÓN es nativa)
  let showPrompt = $state(false);
  let promptTitle = $state("");
  let promptLabel = $state("");
  let promptValue = $state("");
  let promptOnConfirm: ((val: string) => void) | null = $state(null);
  let promptPlaceholder = $state("");
  /** `true` solo en el prompt de ALTA: las sugerencias no aplican al renombrar. */
  let promptEsAlta = $state(false);

  function snap(list: CategoryItem[]) {
    return JSON.stringify(list.map(i => ({ id: i.id, nombre: i.nombre, activo: !!i.activo, cualitativo: !!i.cualitativo })));
  }

  // Vista combinada: existentes + altas pendientes
  let vista: (CategoryItem & { esNuevo?: boolean })[] = $derived([
    ...items,
    ...nuevos.map(n => ({ id: n.tempId, nombre: n.nombre, cualitativo: n.cualitativo, esNuevo: true })),
  ]);

  let hasUnsavedChanges = $derived(snap(items) !== snap(original) || nuevos.length > 0);

  function countCambios(): number {
    const orig = new Map(original.map(i => [i.id, i]));
    let n = nuevos.length;
    for (const it of items) {
      const o = orig.get(it.id);
      if (!o || o.nombre !== it.nombre || !!o.activo !== !!it.activo || !!o.cualitativo !== !!it.cualitativo) n++;
    }
    return n;
  }

  function orderChanged(): boolean {
    if (!config.endpoints.updateOrder) return false;
    const a = items.map(i => i.id).join(",");
    const b = original.map(i => i.id).join(",");
    return a !== b && items.length === original.length && nuevos.length === 0
      ? true
      : a !== b;
  }

  $effect(() => {
    if (showPrompt) {
      const dispose = registerBackHandler(() => { showPrompt = false; return true; });
      return () => dispose();
    }
  });

  // Back de Android con draft pendiente → confirmación nativa de descarte
  $effect(() => {
    if (!hasUnsavedChanges) return;
    const dispose = registerBackHandler(() => {
      descartarConConfirmacion();
      return true;
    });
    return () => dispose();
  });

  /**
   * Identidad de la última carga. El rail de Ajustes abre por hover, así que al
   * recorrerlo se encadenan varias cargas y sus respuestas pueden llegar
   * desordenadas: sin este control, una respuesta lenta de la sección ANTERIOR
   * escribiría encima de la actual y la lista mostraría los datos equivocados.
   */
  let pedidoSeq = 0;
  function claveSeccion() { return `${config.table}|${config.endpoints.get}`; }

  async function fetchItems() {
    const clave = claveSeccion();
    const miPedido = ++pedidoSeq;
    try {
      const data: CategoryItem[] = await bridge.invoke(config.endpoints.get);
      // Descarte si meanwhile se lanzó otra carga o se cambió de sección.
      if (miPedido !== pedidoSeq || clave !== claveSeccion()) return;
      items = data;
      original = JSON.parse(JSON.stringify(data));
      nuevos = [];
    }
    catch (error) {
      if (miPedido !== pedidoSeq || clave !== claveSeccion()) return;
      console.error(`Error fetching ${config.title}:`, error);
    }
  }


  function captureOriginal() {
    original = JSON.parse(JSON.stringify(items));
    nuevos = [];
  }

  async function descartarConConfirmacion() {
    const ok = await bridge.dialog.ask(t('cat.sinCambiosMensaje', { x: titulo }), {
      title: t('cat.sinCambiosTitulo'), kind: "warning", okLabel: t('cat.sinCambiosOk'), cancelLabel: t('cat.seguirEditando'),
    });
    if (ok) { items = JSON.parse(JSON.stringify(original)); nuevos = []; }
  }

  function descartar() {
    items = JSON.parse(JSON.stringify(original));
    nuevos = [];
  }

  // ---- Reordenar (drag & drop, solo escritorio) ----
  // `mover()` se elimino: solo lo usaban los botones de subir/bajar de Android,
  // que se quitaron. En escritorio el reordenamiento es por arrastre.

  function handleDragStart(e: DragEvent, item: CategoryItem) {
    if (!config.endpoints.updateOrder) return;
    draggedItem = item;
    if (e.dataTransfer) { e.dataTransfer.effectAllowed = "move"; e.dataTransfer.setData("text/plain", item.id?.toString() || ""); }
  }

  function handleDragOver(e: DragEvent) { e.preventDefault(); if (e.dataTransfer) e.dataTransfer.dropEffect = "move"; }

  function handleDrop(e: DragEvent, targetItem: CategoryItem) {
    e.preventDefault();
    if (!draggedItem || draggedItem.id === targetItem.id || !config.endpoints.updateOrder) return;
    const newItems = [...items];
    const draggedIndex = newItems.findIndex(i => i.id === draggedItem!.id);
    const targetIndex = newItems.findIndex(i => i.id === targetItem.id);
    if (draggedIndex === -1 || targetIndex === -1) return;
    newItems.splice(draggedIndex, 1);
    newItems.splice(targetIndex, 0, draggedItem);
    items = newItems;
    draggedItem = null;
  }

  // ---- Prompt add/edit (muta el DRAFT, no invoca) ----
  function openPrompt(title: string, label: string, initialValue: string, onConfirm: (val: string) => void, placeholder = "") {
    promptTitle = title; promptLabel = label; promptValue = initialValue; promptOnConfirm = onConfirm; promptPlaceholder = placeholder; showPrompt = true;
  }

  /**
   * REGLA: el año lectivo SIEMPRE se ingresa como año calendario de 4 dígitos
   * (2026, 2027, …), nunca como rango ("2026-2027"). El sistema usa el año
   * lectivo como año calendario: si vale 2026, la vista mensual muestra 2026.
   */
  function esAnioLectivoValido(name: string): boolean {
    return numeroAnioLectivo(name) > 0;
  }
  /** Highest year in a list, 0 when it has none. Draft rows count too. */
  function maxAnioLectivo(lista: { nombre: string }[]): number {
    return lista.reduce((max, i) => Math.max(max, numeroAnioLectivo(i.nombre)), 0);
  }
  // `$derived` (no `const`): se lee dentro de handleAdd/handleEdit en el momento
  // del clic, así que tiene que responder al idioma activo.
  const AVISO_ANIO = $derived(t('cat.avisoAnio'));

  // ---- Sugerencias: catálogo por defecto, como primeras opciones del alta ----
  /**
   * El alta de Sección/Asignatura/Grado/Año ofrece primero los nombres que el
   * propio sistema siembra (A–D, las 12 asignaturas, 1er…11mo grado, 2026–2028).
   * La fuente es `get_seed_options` (Go), NO una lista copiada aquí: es la única
   * forma de que lo que se sugiere sea idéntico a lo que el asistente siembra y
   * a lo que espera `seed_selected_data`, que reconcilía catálogos por nombre.
   */
  interface SeedOptionsResponse {
    anos: { nombre: string }[];
    grados: { nombre: string }[];
    secciones: { nombre: string }[];
    asignaturas: { nombre: string }[];
  }
  /** `config.table` → clave de `SeedOptionsResponse`. Los que no están, no sugieren. */
  const SUGERENCIA_CLAVE: Record<string, keyof SeedOptionsResponse> = {
    ano_lectivo: 'anos', grado: 'grados', seccion: 'secciones', asignatura: 'asignaturas',
  };

  let sugerencias: string[] = $state([]);
  let seedCache: SeedOptionsResponse | null = null;

  /** Nombres del catálogo por defecto que aún no existen en la lista local. */
  async function cargarSugerencias() {
    const clave = SUGERENCIA_CLAVE[config.table];
    if (!clave) { sugerencias = []; return; }
    if (!seedCache) {
      try {
        seedCache = await bridge.invoke<SeedOptionsResponse>('get_seed_options');
      } catch (error) {
        // Sin opciones no hay sugerencias: el alta sigue siendo texto libre.
        console.warn(`Error loading seed options for ${config.table}:`, error);
        sugerencias = [];
        return;
      }
    }
    const existentes = new Set([...items, ...nuevos].map(i => i.nombre.trim().toLowerCase()));
    sugerencias = (seedCache[clave] ?? [])
      .map(o => o.nombre)
      .filter(n => n && !existentes.has(n.trim().toLowerCase()));
  }

  /** El clic solo rellena el campo: Aceptar/Enter hace el alta, como siempre. */
  function elegirSugerencia(nombre: string) {
    promptValue = nombre;
    promptInput?.focus();
  }

  function handleAdd() {
    const placeholder = config.table === 'ano_lectivo' ? t('cat.ejAnio') : '';
    promptEsAlta = true;
    // Se lanza sin esperar: el modal abre al instante y los chips aparecen
    // cuando responde el comando (es local, llega en milisegundos).
    void cargarSugerencias();
    openPrompt(t('cat.nuevoTitulo', { x: titulo }), t('cat.nombre'), "", (nombre) => {
      if (!nombre || !nombre.trim()) return;
      const name = nombre.trim();
      if (config.table === 'ano_lectivo' && !esAnioLectivoValido(name)) {
        bridge.emit("show-toast", { message: AVISO_ANIO, type: "warning" });
        return;
      }
      if ([...items, ...nuevos].some(i => i.nombre.toLowerCase() === name.toLowerCase())) {
        bridge.emit("show-toast", { message: t('cat.existe'), type: "warning" });
        return;
      }
      if (config.table === 'ano_lectivo') {
        const max = maxAnioLectivo([...items, ...nuevos]);
        if (numeroAnioLectivo(name) <= max) {
          bridge.emit("show-toast", { message: t('cat.anio.altaSuperior', { n: String(max) }), type: "warning" });
          return;
        }
      }
      nuevos = [...nuevos, { tempId: tempCounter--, nombre: name, cualitativo: false }];
    }, placeholder);
  }

  async function handleEdit(item: CategoryItem & { esNuevo?: boolean }) {
    promptEsAlta = false;
    sugerencias = [];
    // A year with data cannot be renamed. Ask before opening the prompt so the
    // user does not type a new name that the backend will reject anyway.
    if (config.table === 'ano_lectivo' && !item.esNuevo && item.id) {
      try {
        const conDatos = await bridge.invoke<boolean>('ano_lectivo_tiene_datos', { id: item.id });
        if (conDatos) {
          bridge.emit("show-toast", { message: t('cat.anio.renombrarConDatos'), type: "warning" });
          return;
        }
      } catch (error) {
        console.error("Error comprobando el año lectivo:", error);
        bridge.emit("show-toast", { message: t('cat.errorConsultarAnio', { msg: String(error) }), type: "error" });
        return;
      }
    }
    openPrompt(t('cat.editarTitulo', { x: titulo }), t('cat.nombre'), item.nombre, (nuevoNombre) => {
      if (!nuevoNombre || !nuevoNombre.trim() || nuevoNombre.trim() === item.nombre) return;
      const name = nuevoNombre.trim();
      if (config.table === 'ano_lectivo' && !esAnioLectivoValido(name)) {
        bridge.emit("show-toast", { message: AVISO_ANIO, type: "warning" });
        return;
      }
      if (config.table === 'ano_lectivo') {
        const otros = [...items.filter(i => i.id !== item.id), ...nuevos];
        const max = maxAnioLectivo(otros);
        if (numeroAnioLectivo(name) <= max) {
          bridge.emit("show-toast", { message: t('cat.anio.renombrarAbajo', { n: String(max) }), type: "warning" });
          return;
        }
      }
      if (item.esNuevo) {
        nuevos = nuevos.map(n => n.tempId === item.id ? { ...n, nombre: name } : n);
      } else {
        items = items.map(i => i.id === item.id ? { ...i, nombre: name } : i);
      }
    });
  }

  // ---- Toggles (buffered) ----

  /**
   * Activación EXCLUSIVA: el catálogo siempre queda con uno activo. Cualquier
   * año puede activarse, incluidos los anteriores (para análisis); el banner
   * global avisa cuando el activo no es el más reciente.
   *
   * Antes el toggle era bidireccional (`i.id === id ? !yaActivo : false`), así
   * que se podía dejar el catálogo sin ningún activo. Eso no lo persistía
   * `handleSave` (solo llama a `setActive` si hay un `nuevoActivo`), dejando la
   * UI y la base desincronizadas: se veía "nada activo" pero en la BD seguía el
   * anterior. Ahora desactivar no es una operación: para cambiar hay que activar
   * otro, y esa activación baja el anterior en el mismo paso.
   */
  function handleSetActive(id: number) {
    if (!config.endpoints.setActive) return;
    const item = items.find(i => i.id === id);
    if (!item) return;

    if (item.activo) {
      bridge.emit('show-toast', {
        message: t('cat.activoYa', { n: item.nombre }),
        type: 'info',
      });
      return;
    }

    items = items.map(i => ({ ...i, activo: i.id === id }));
  }

  // NOTA: ya no hay `handleToggleCualitativo` ni `handleGlobalCualitativo`. El
  // flag cualitativo de grado/asignatura se edita SOLO desde el modal de
  // configuracion del Colegio, que es el unico escritor. Aqui es de solo lectura.
  // ---- GUARDAR: confirmación NATIVA y aplicación agrupada ----
  async function handleSave() {
    const total = countCambios() + (orderChanged() ? 1 : 0);
    if (total === 0) return;
    const ok = await bridge.dialog.ask(
      t('cat.aplicarMensaje', { n: total, x: titulo }),
      { title: t('cat.aplicarTitulo'), kind: "info", okLabel: t('comun.guardar'), cancelLabel: t('comun.cancelar') },
    );
    if (!ok) return;
    saving = true;
    try {
      // 1. Altas pendientes
      for (const n of nuevos) {
        await bridge.invoke(config.endpoints.add, { nombre: n.nombre.trim() });
      }
      // 2. Updates (renombrar / toggles) sobre existentes
      const origMap = new Map(original.map(i => [i.id, i]));
      for (const it of items) {
        const o = origMap.get(it.id);
        if (!o) continue;
        if (o.nombre !== it.nombre || !!o.cualitativo !== !!it.cualitativo || (!!o.activo !== !!it.activo && !config.endpoints.setActive)) {
          await bridge.invoke(config.endpoints.update, { id: it.id, nombre: it.nombre, cualitativo: !!it.cualitativo });
        }
      }
      // 3. Activo (semántica exclusiva): detectar el nuevo activo
      if (config.endpoints.setActive) {
        const origActivo = original.find(i => i.activo);
        const nuevoActivo = items.find(i => i.activo);
        if ((origActivo?.id ?? null) !== (nuevoActivo?.id ?? null) && nuevoActivo) {
          await bridge.invoke(config.endpoints.setActive, { id: nuevoActivo.id });
        }
      }
      // 4. Orden
      if (config.endpoints.updateOrder && orderChanged()) {
        let orderedIds = items.map(i => i.id);
        if (nuevos.length > 0) {
          // Resolver ids reales de las altas por nombre
          const fresh: CategoryItem[] = await bridge.invoke(config.endpoints.get);
          const byName = new Map(fresh.map(f => [f.nombre.toLowerCase(), f.id]));
          orderedIds = vista.map(v => v.esNuevo ? (byName.get(v.nombre.toLowerCase()) ?? 0) : v.id).filter(id => id > 0);
        }
        await bridge.invoke(config.endpoints.updateOrder, { items: orderedIds });
      }
      onDataChange(config.table);
      await bridge.emit("show-toast", { message: t('cat.guardadosToast', { n: total }), type: "success" });
      await bridge.emit("catalog-updated");
      await fetchItems();
    } catch (error) {
      console.error("Error guardando cambios:", error);
      await bridge.emit("show-toast", { message: t('cat.errorGuardar', { msg: String(error) }), type: "error" });
      await fetchItems();
    } finally { saving = false; }
  }

  // ---- ELIMINAR: comprobación de dependencias + confirmación NATIVA ----
  // El flujo vive en `lib/catalogDelete` porque el modal del colegio también
  // lo usa. Aquí solo se refresca la lista cuando el borrado se confirma.
  async function handleDelete(item: CategoryItem) {
    if (!item.id) return;
    try {
      isDeleting = true;
      const borrado = await deleteCatalogItem({
        table: config.table,
        id: item.id,
        nombre: item.nombre,
        titulo,
        confirmarConEscritura: (check) => new Promise<boolean>((resolve) => {
          resolverBorradoAnio = resolve;
          borradoAnio = { item, check };
        }),
      });
      if (!borrado) return;
      items = items.filter(i => i.id !== item.id);
      original = original.filter(i => i.id !== item.id);
      selectedIds = new Set([...selectedIds].filter(id => id !== item.id));
      onDataChange(config.table);
      await bridge.emit("catalog-updated");
    } catch (error) {
      console.error("Error en handleDelete:", error);
      await bridge.emit("show-toast", { message: t('cat.errorEliminar', { msg: String(error) }), type: "error" });
    } finally { isDeleting = false; }
  }

  function cerrarBorradoAnio(ok: boolean) {
    borradoAnio = null;
    const resolver = resolverBorradoAnio;
    resolverBorradoAnio = null;
    resolver?.(ok);
  }

  function toggleSelectAll() {
    if (selectedIds.size === items.length) selectedIds = new Set();
    else selectedIds = new Set(items.map(i => i.id));
  }

  function toggleSelectItem(id: number) {
    const next = new Set(selectedIds);
    if (next.has(id)) next.delete(id); else next.add(id);
    selectedIds = next;
  }

  async function handleBatchDelete() {
    if (selectedIds.size === 0) return;
    const seleccionados = items.filter(i => selectedIds.has(i.id));
    if (config.table === 'ano_lectivo') {
      // The batch command would skip the typed confirmation of years with
      // data. Delete them one by one instead, through the normal flow.
      let conDatos = false;
      for (const item of seleccionados) {
        try {
          if (await bridge.invoke<boolean>('ano_lectivo_tiene_datos', { id: item.id })) {
            conDatos = true;
            break;
          }
        } catch (error) {
          console.error("Error comprobando el año lectivo:", error);
          conDatos = true;
          break;
        }
      }
      if (conDatos) {
        bridge.emit("show-toast", { message: t('cat.anio.loteConDatos'), type: "warning" });
        for (const item of seleccionados) await handleDelete(item);
        return;
      }
    }
    const nombres = seleccionados.map(i => `"${i.nombre}"`).slice(0, 8).join(", ");
    const resto = selectedIds.size > 8 ? t('cat.loteResto', { n: selectedIds.size - 8 }) : "";
    const ok = await bridge.dialog.ask(
      t('cat.loteMensaje', { n: selectedIds.size, x: titulo, lista: nombres, resto }),
      { title: t('cat.loteTitulo'), kind: "warning", okLabel: t('cat.loteOk'), cancelLabel: t('comun.cancelar') },
    );
    if (!ok) return;
    isDeleting = true;
    const ids = Array.from(selectedIds);
    try {
      await bridge.invoke("delete_category_force_batch", { table: config.table, ids });
      items = items.filter(i => !ids.includes(i.id));
      original = original.filter(i => !ids.includes(i.id));
      selectedIds = new Set();
      await bridge.emit("show-toast", { message: t('cat.loteToast', { n: ids.length, x: titulo }), type: "success" });
      onDataChange(config.table);
      await bridge.emit("catalog-updated");
    } catch (error) {
      await bridge.emit("show-toast", { message: t('cat.errorLote', { msg: String(error) }), type: "error" });
    } finally { isDeleting = false; }
  }

  $effect(() => { if (showPrompt && promptInput) promptInput.focus(); });

  /**
   * Recarga cuando cambia la sección. El componente se REUTILIZA al moverme por
   * el rail de Ajustes: sin esto seguía mostrando los ítems de la sección
   * anterior (los datos se cargaban solo en `onMount`) y el encabezado ya decía
   * otra cosa. Se resets el estado local porque es de la sección que se estaba
   * viendo: la selección, las altas pendientes y el prompt abierto.
   */
  $effect(() => {
    // Dependencia de la recarga: leer la config reejecuta el efecto cuando el
    // rail cambia de sección. `untrack` evita que el fetch lea más estado y
    // dispare el efecto otra vez.
    void config.table;
    void config.endpoints.get;
    untrack(() => {
      nuevos = [];
      tempCounter = -1;
      selectedIds = new Set();
      draggedItem = null;
      showPrompt = false;
      promptOnConfirm = null;
      isDeleting = false;
      saving = false;
      borradoAnio = null;
      resolverBorradoAnio = null;
      items = [];
      original = [];
      fetchItems();
    });
  });

  onMount(() => {
    const u1 = bridge.on("subjects-updated", async () => { await fetchItems(); });
    const onSync = () => { fetchItems(); };
    window.addEventListener('schooltracker-sync', onSync);
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
        e.preventDefault();
        if (hasUnsavedChanges && !saving) handleSave();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => {
      u1.then(u => u());
      window.removeEventListener('schooltracker-sync', onSync);
      window.removeEventListener('keydown', onKey);
    };
  });
</script>

<!--
  Tarjeta del catálogo. El ACENTO vive en dos lugares y solo en dos: el ícono
  chico de la cabecera y una barra de 3 px a la izquierda. Nunca en el fondo ni
  en un borde grueso.
-->
<div class="category-card cat-card" style="--cat-accent: {accentColor};">
  <div class="cat-head">
    <div class="cat-head-left">
      <span class="cat-ico">{@html icono}</span>
      <h2 class="cat-titulo">{titulo}</h2>
      {#if hasUnsavedChanges}
        <span class="cat-dot" title={t('cat.sinCambiosTitulo')}></span>
      {/if}
      <!-- School years are deleted one at a time with a typed confirmation;
           schools are managed per school in ColegioConfigModal. Neither has an
           "All" deletion shortcut. -->
      {#if items.length > 0 && config.title !== "Grado" && config.table !== 'ano_lectivo' && config.table !== 'colegio'}
        <button
          class="cat-select-all"
          class:active={selectedIds.size > 0}
          onclick={(e) => { e.stopPropagation(); toggleSelectAll(); }}
          aria-pressed={items.length > 0 && selectedIds.size === items.length}
          type="button">
          <span class="cat-check" class:checked={items.length > 0 && selectedIds.size === items.length}>
            {@html ICO.check}
          </span>
          <span class="cat-select-all-text">{t('cat.todo')}{selectedIds.size > 0 ? ` · ${selectedIds.size}` : ""}</span>
        </button>
        {#if selectedIds.size > 0}
          <button onclick={handleBatchDelete} disabled={isDeleting} class="cat-btn-lote" type="button">
            {@html ICO.papelera} {selectedIds.size}
          </button>
        {/if}
      {/if}
      {#if config.title === "Asignatura" && items.length > 0}
        <!-- Solo informativa: el cualitativo se cambia desde el engranaje del Colegio.
             Una sola linea: nowrap evita que en pantallas angostas el texto se
             parta en dos tramos descolocados. -->
        <div
          class="cat-qual-note"
          title={t('cat.cualitativoAsigTitle')}>
          <span>{t('cat.cualitativo')}</span>
          <span class="cat-qual-note-sep">·</span>
          <span>{t('cat.seCambiaEnColegio')}</span>
        </div>
      {/if}
    </div>
    <button onclick={handleAdd} class="cat-btn-add" type="button">
      <span class="cat-ico">{@html ICO.mas}</span>
      {t('cat.agregar', { x: titulo })}
    </button>
  </div>

  {#if headerExtra}
    <div class="cat-extra">{@render headerExtra()}</div>
  {/if}

  <div class="cat-lista">
    {#if vista.length === 0}
      <div class="cat-vacia">
        <span class="cat-vacia-ico">{@html icono}</span>
        <p class="cat-vacia-txt">{t('cat.vacio', { x: titulo })}</p>
        <p class="cat-vacia-sub">{t('cat.clicA')}<strong>{t('cat.agregar', { x: titulo })}</strong>{t('cat.clicB')}</p>
      </div>
    {:else}
      {#each vista as item (item.id)}
        <div
          class="cat-item"
          class:con-extra={!!rowExtra}
          class:arrastrando={draggedItem?.id === item.id}
          class:nuevo={item.esNuevo}
          ondragstart={(e) => handleDragStart(e, item)}
          ondragover={handleDragOver}
          ondrop={(e) => handleDrop(e, item)}
          draggable={!!config.endpoints.updateOrder && !isAndroid}>
          <div class="cat-item-izq">
            {#if !item.esNuevo}
              <button
                class="cat-check"
                class:checked={selectedIds.has(item.id)}
                onclick={(e) => { e.stopPropagation(); toggleSelectItem(item.id); }}
                aria-pressed={selectedIds.has(item.id)}
                type="button">
                {@html ICO.check}
              </button>
            {/if}
            {#if config.endpoints.updateOrder}
              <!-- Solo escritorio con drag & drop. En Android se quitaron los
                   botones de subir/bajar: quedaban apilados sobre el nombre y
                   ensuciaban la fila. El orden se cambia arrastrando en PC. -->
              {#if !isAndroid}
                <span class="cat-agarre" aria-hidden="true">{@html ICO.agarre}</span>
              {/if}
            {/if}
          </div>
          <span class="cat-item-nombre"
            class:activo={!!item.activo && config.title !== 'Colegio'}
            class:cualitativo={!!item.cualitativo}>
            {item.nombre}
            {#if item.esNuevo}
              <span class="cat-chip cat-chip-nuevo">{t('cat.nuevoChip')}</span>
            {/if}
            {#if item.activo && config.title !== "Colegio"}
              <span class="cat-chip cat-chip-activo">{t('cat.activoChip')}</span>
            {/if}
            {#if item.cualitativo}
              <span class="cat-chip cat-chip-cualitativo">{t('cat.cualitativoChip')}</span>
            {/if}
          </span>
          {#if rowExtra}
            <div class="cat-item-extra">{@render rowExtra(item)}</div>
          {/if}
          <div class="cat-item-acc">
            {#if config.endpoints.setActive && !config.hideDefault && !item.esNuevo && !(config.ocultarToggleSiUnico && items.length <= 1)}
              <span class="cat-toggle-slot">
                <label class="switch" title={t('cat.activar')}>
                  <input type="checkbox" checked={item.activo || false} onchange={() => handleSetActive(item.id)} />
                  <span class="slider round"></span>
                </label>
              </span>
            {/if}
            {#if config.title === "Asignatura"}
              <!-- SOLO LECTURA: el cualitativo se edita unicamente desde el modal
                   de configuracion del Colegio. Se muestra el estado, no se cambia. -->
              <span class="cat-toggle-slot">
                {#if item.cualitativo}
                  <span class="cat-qual-chip" title={t('cat.cualitativoChipTitle')}>{t('cat.cualitativoChip')}</span>
                {/if}
              </span>
            {/if}
            {#if config.title === "Grado" && onConfigClick && !item.esNuevo}
              <!-- Solo lectura: el cualitativo se edita en el engranaje del Colegio. -->
              <span class="cat-toggle-slot">
                {#if item.cualitativo}
                  <span class="cat-qual-chip" title={t('cat.cualitativoChipTitle')}>{t('cat.cualitativoChip')}</span>
                {/if}
              </span>
              <button onclick={() => onConfigClick(item)} title={t('cat.configGrado')} class="cat-btn-icon" type="button">
                {@html ICO.engranaje}
              </button>
            {/if}
            {#if config.title === "Colegio" && onConfigClick && !item.esNuevo}
              <button onclick={() => onConfigClick(item)} title={t('cat.configColegio')} class="cat-btn-icon" type="button">
                {@html ICO.engranaje}
              </button>
            {/if}
            {#if config.title !== "Colegio" && !(config.title === "Grado" && onConfigClick)}
              <button onclick={() => handleEdit(item)} title={t('cat.editar')} class="cat-btn-icon" type="button">
                {@html ICO.lapiz}
              </button>
            {/if}
            {#if config.title !== "Grado"}
              <button onclick={() => handleDelete(item)} disabled={isDeleting} title={t('cat.eliminar')} class="cat-btn-icon cat-btn-peligro" type="button">
                {@html ICO.papelera}
              </button>
            {/if}
          </div>
        </div>
      {/each}
    {/if}
  </div>

  <!-- Barra Guardar / Descartar (aparece solo con cambios pendientes) -->
  {#if hasUnsavedChanges}
    <div class="cat-savebar">
      <span class="cat-savebar-txt">{t('cat.cambiosSinGuardar', { n: countCambios() + (orderChanged() ? 1 : 0) })}</span>
      <div class="cat-savebar-acc">
        <button onclick={descartar} disabled={saving} class="cat-btn-ghost">{t('cat.descartar')}</button>
        <button onclick={handleSave} disabled={saving} class="cat-btn-save">{saving ? t('cat.guardando') : t('cat.guardarCambios')}</button>
      </div>
    </div>
  {/if}
</div>

<!-- Prompt Modal (Add/Edit — solo entrada de texto; la confirmación final es nativa) -->
<ModalBase
  abierto={showPrompt}
  titulo={promptTitle}
  onCerrar={() => { showPrompt = false; }}
  ancho="420px"
>
  <div class="cat-prompt">
    <label class="cat-prompt-label" for="cat-prompt-input">{promptLabel}</label>
    <input
      id="cat-prompt-input"
      class="cat-prompt-input"
      type="text"
      bind:value={promptValue}
      bind:this={promptInput}
      placeholder={promptPlaceholder}
      onkeydown={(e) => { if (e.key === "Enter" && promptOnConfirm) { promptOnConfirm(promptValue); showPrompt = false; } }}
    />
    {#if promptEsAlta && sugerencias.length > 0}
      <div class="cat-prompt-sug">
        <span class="cat-prompt-sug-titulo">{t('cat.sugerencias')}</span>
        <div class="cat-prompt-chips">
          {#each sugerencias as s (s)}
            <button
              type="button"
              class="cat-sug-chip"
              class:sel={promptValue.trim().toLowerCase() === s.trim().toLowerCase()}
              onclick={() => elegirSugerencia(s)}>{s}</button>
          {/each}
        </div>
      </div>
    {/if}
    {#if config.table === 'ano_lectivo'}
      <div class="cat-prompt-note">{t('cat.ano.p1')}<strong>{t('cfg.anio.p2')}</strong>{t('cat.ano.p3')}</div>
    {/if}
    <div class="cat-prompt-pie">
      <button onclick={() => showPrompt = false} class="cat-btn-ghost" type="button">{t('comun.cancelar')}</button>
      <button
        onclick={() => { if (promptOnConfirm) promptOnConfirm(promptValue); showPrompt = false; }}
        class="cat-btn-primario"
        type="button">{t('cat.aceptar')}</button>
    </div>
  </div>
</ModalBase>

<ConfirmarBorradoAnoModal
  abierto={!!borradoAnio}
  anio={borradoAnio?.item.nombre ?? ''}
  check={borradoAnio?.check ?? null}
  onCancelar={() => cerrarBorradoAnio(false)}
  onConfirmar={() => cerrarBorradoAnio(true)}
/>

<style>
  /* ══ Tarjeta del catálogo ══ */
  .cat-card {
    position: relative;
    padding: 1.4rem 1.5rem;
    margin-bottom: 1.5rem;
    overflow: hidden;
    /* El acento: barra de 3 px (nunca un borde grueso ni el fondo). */
    border-left: 3px solid var(--cat-accent, var(--primary-color));
    border-radius: var(--radius-lg);
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .cat-card:hover { border-color: var(--card-hover-border); border-left-color: var(--cat-accent, var(--primary-color)); }

  /* ══ Cabecera ══ */
  .cat-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 0.75rem;
    margin-bottom: 1.1rem;
    padding-bottom: 0.9rem;
    border-bottom: 1px solid var(--border-light);
  }
  .cat-head-left {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    flex-wrap: wrap;
    flex: 1 1 auto;
    min-width: 0;
  }
  /* Ícono pequeño con el acento del catálogo. */
  .cat-ico {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: 30px;
    height: 30px;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    border: 1px solid var(--border-light);
    color: var(--cat-accent, var(--primary-color));
  }
  .cat-titulo {
    margin: 0;
    font-size: 1.15rem;
    font-weight: 600;
    letter-spacing: -0.02em;
    color: var(--text-primary);
  }
  .cat-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--warning);
    flex-shrink: 0;
  }

  .cat-extra { margin-bottom: 1rem; }

  /* ══ Botones ══ */
  .cat-btn-add {
    flex-shrink: 0;
    white-space: nowrap;
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.5rem 0.95rem;
    font-family: inherit;
    font-size: 0.8rem;
    font-weight: 600;
    border-radius: var(--radius-sm);
    border: none;
    background: var(--primary-color);
    color: #fff;
    cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: background 0.13s ease, box-shadow 0.13s ease, transform 0.13s ease;
  }
  .cat-btn-add:hover { background: var(--primary-hover); box-shadow: var(--shadow); }
  .cat-btn-add:active { transform: translateY(1px); }

  .cat-btn-lote {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.28rem 0.55rem;
    font-family: inherit;
    font-size: 0.7rem;
    font-weight: 600;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    border: 1px solid var(--danger);
    color: var(--danger);
    cursor: pointer;
    transition: background 0.13s ease;
  }
  .cat-btn-lote:hover { background: var(--bg-hover); }
  .cat-btn-lote:disabled { opacity: 0.5; cursor: not-allowed; }

  .cat-btn-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: 28px;
    height: 28px;
    padding: 0;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.13s ease, color 0.13s ease, border-color 0.13s ease;
  }
  .cat-btn-icon:hover { background: var(--bg-hover); color: var(--text-primary); border-color: var(--border-hover); }
  .cat-btn-icon:disabled { opacity: 0.5; cursor: not-allowed; }
  .cat-btn-peligro { color: var(--danger); }
  .cat-btn-peligro:hover { background: var(--bg-hover); color: var(--danger); border-color: var(--danger); }

  /* ══ Selección (borrado en lote) ══ */
  .cat-check {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: 20px;
    height: 20px;
    padding: 0;
    border-radius: var(--radius-sm);
    border: 1.5px solid var(--border);
    background: var(--bg-tertiary);
    color: #fff;
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease;
  }
  .cat-check:hover { border-color: var(--primary-color); background: var(--bg-hover); }
  .cat-check.checked { border-color: transparent; background: var(--primary-color); }
  .cat-check :global(svg) { opacity: 0; }
  .cat-check.checked :global(svg) { opacity: 1; }

  .cat-select-all {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    cursor: pointer;
    padding: 0.3rem 0.65rem;
    border-radius: 999px;
    background: var(--bg-tertiary);
    border: 1px solid transparent;
    font-family: inherit;
    font-size: 0.72rem;
    font-weight: 600;
    color: var(--text-secondary);
    user-select: none;
    transition: background 0.13s ease, color 0.13s ease, border-color 0.13s ease;
  }
  .cat-select-all:hover { background: var(--bg-hover); color: var(--text-primary); }
  .cat-select-all.active {
    background: var(--primary-light);
    border-color: var(--primary-color);
    color: var(--primary-color);
  }
  .cat-select-all-text { white-space: nowrap; }

  /* ══ Lista de ítems ══ */
  .cat-lista { display: flex; flex-direction: column; gap: 0.5rem; }
  .cat-item {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.7rem 0.85rem;
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius);
    box-shadow: var(--shadow-sm);
    transition: border-color 0.13s ease, background 0.13s ease, opacity 0.13s ease;
  }
  .cat-item:hover { border-color: var(--border-hover); }
  .cat-item.arrastrando { opacity: 0.4; }
  .cat-item.nuevo { border-style: dashed; border-color: var(--primary-color); }
  /* Only rows that carry a `rowExtra` may wrap, so the other six catalogs keep
     their exact one-line layout. */
  .cat-item.con-extra { flex-wrap: wrap; }
  .cat-item-extra { display: flex; align-items: center; flex: none; margin-left: auto; }
  .cat-item-izq { display: flex; align-items: center; gap: 0.35rem; flex: none; }
  .cat-agarre { display: inline-flex; color: var(--text-muted); opacity: 0.6; cursor: grab; user-select: none; }
  .cat-item-nombre {
    flex: 1;
    min-width: 0;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--text-primary);
    font-weight: 500;
    font-size: 0.9rem;
    letter-spacing: 0.01em;
  }
  .cat-item-nombre.activo { color: var(--success); font-weight: 600; }
  .cat-item-nombre.cualitativo { color: var(--info); font-weight: 600; }
  .cat-item-acc { display: flex; gap: 0.35rem; flex: none; align-items: center; }

  .cat-chip {
    display: inline-flex;
    align-items: center;
    margin-left: 0.4rem;
    padding: 0.12rem 0.45rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.03em;
    white-space: nowrap;
    vertical-align: middle;
  }
  .cat-chip-nuevo { color: var(--primary-color); border-color: var(--primary-color); }
  .cat-chip-activo { color: var(--success); border-color: var(--success); }
  .cat-chip-cualitativo { color: var(--info); border-color: var(--info); }

  /* ══ Estado vacío ══ */
  .cat-vacia {
    padding: 2.2rem 1.5rem;
    text-align: center;
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px dashed var(--border);
    border-radius: var(--radius);
  }
  .cat-vacia-ico { display: inline-flex; color: var(--text-muted); }
  .cat-vacia-ico :global(svg) { width: 34px; height: 34px; }
  .cat-vacia-txt { margin: 0.6rem 0 0; font-size: 0.95rem; font-weight: 500; color: var(--text-secondary); }
  .cat-vacia-sub { margin: 0.5rem 0 0; font-size: 0.82rem; color: var(--text-muted); }
  .cat-vacia-sub strong { color: var(--primary-color); }

  /* ══ Barra de guardar ══ */
  .cat-savebar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    flex-wrap: wrap;
    margin-top: 1.1rem;
    padding: 0.75rem 0.9rem;
    background: var(--bg-tertiary);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .cat-savebar-txt { font-size: 0.78rem; font-weight: 600; color: var(--warning); }
  .cat-savebar-acc { display: flex; gap: 0.5rem; }

  .cat-btn-ghost {
    padding: 0.5rem 0.95rem;
    font-family: inherit;
    font-size: 0.8rem;
    font-weight: 600;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    cursor: pointer;
    transition: background 0.13s ease, border-color 0.13s ease;
  }
  .cat-btn-ghost:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .cat-btn-ghost:disabled { opacity: 0.5; cursor: not-allowed; }

  .cat-btn-save {
    padding: 0.5rem 1.1rem;
    font-family: inherit;
    font-size: 0.82rem;
    font-weight: 600;
    border-radius: var(--radius-sm);
    border: none;
    background: var(--primary-color);
    color: #fff;
    cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: background 0.13s ease, box-shadow 0.13s ease, transform 0.13s ease;
  }
  .cat-btn-save:hover { background: var(--primary-hover); box-shadow: var(--shadow); }
  .cat-btn-save:active { transform: translateY(1px); }
  .cat-btn-save:disabled { opacity: 0.6; cursor: not-allowed; transform: none; }

  .cat-btn-primario {
    padding: 0.5rem 1.15rem;
    font-family: inherit;
    font-size: 0.8rem;
    font-weight: 600;
    border-radius: var(--radius-sm);
    border: none;
    background: var(--primary-color);
    color: #fff;
    cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: background 0.13s ease, box-shadow 0.13s ease;
  }
  .cat-btn-primario:hover { background: var(--primary-hover); box-shadow: var(--shadow); }

  /* ══ Prompt (alta/edición) ══ */
  .cat-prompt-label {
    display: block;
    margin-bottom: 0.35rem;
    font-size: 0.72rem;
    font-weight: 600;
    color: var(--text-secondary);
  }
  .cat-prompt-input {
    width: 100%;
    box-sizing: border-box;
    padding: 0.55rem 0.7rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--input-border);
    background: var(--input-bg);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.9rem;
    outline: none;
    transition: border-color 0.13s ease, box-shadow 0.13s ease;
  }
  .cat-prompt-input:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
  /* ══ Sugerencias del catálogo por defecto ══ */
  /* Chips, nunca `<select>` nativo: en Android el select cierra el modal por el
     clic fantasma (GOTCHA 3 de AGENTS.md). */
  .cat-prompt-sug { margin-top: 0.75rem; }
  .cat-prompt-sug-titulo {
    display: block;
    margin-bottom: 0.4rem;
    font-size: 0.68rem;
    font-weight: 600;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: var(--text-muted);
  }
  /* Con 12 asignaturas la fila se vuelve varias; se limita el alto para que el
     pie (Cancelar/Aceptar) nunca se salga del modal. */
  .cat-prompt-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
    max-height: 8.5rem;
    overflow-y: auto;
  }
  .cat-sug-chip {
    padding: 0.28rem 0.62rem;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.76rem;
    font-weight: 600;
    white-space: nowrap;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
    transition: color 0.13s ease, border-color 0.13s ease, background 0.13s ease;
  }
  .cat-sug-chip:hover {
    color: var(--text-primary);
    border-color: var(--border-hover);
    background: var(--bg-hover);
  }
  .cat-sug-chip.sel {
    color: var(--primary-color);
    border-color: var(--primary-color);
    background: var(--primary-light);
  }
  .cat-prompt-note {
    margin-top: 0.6rem;
    padding: 0.5rem 0.65rem;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    font-size: 0.72rem;
    color: var(--text-secondary);
    line-height: 1.45;
  }
  .cat-prompt-pie { display: flex; justify-content: flex-end; gap: 0.6rem; margin-top: 1.1rem; }

  /* ══ Interruptor (switch) con los tokens ══ */
  .cat-toggle-slot {
    display: inline-flex;
    align-items: center;
    padding-right: 0.4rem;
    margin-right: 0.1rem;
    border-right: 1px solid var(--border-light);
  }
  .cat-toggle-slot :global(.slider) {
    background: var(--bg-tertiary);
    border-color: var(--border);
  }
  .cat-toggle-slot :global(input:checked + .slider) { border-color: transparent; }

  /* Indicador de solo lectura del cualitativo (chip por fila). */
  .cat-qual-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0.18rem 0.5rem;
    border-radius: 999px;
    font-size: 0.68rem;
    font-weight: 600;
    white-space: nowrap;
    color: var(--info);
    background: var(--bg-tertiary);
    border: 1px solid var(--info);
  }
  /* Banner de la cabecera: una sola linea, nunca partido en dos tramos.
     `min-width:0` + `flex-shrink:1` para que en pantallas angostas se recorte con
     ellipsis en vez de crecer: si no, empujaba el boton "Agregar" fuera de la
     tarjeta (que tiene overflow:hidden) y quedaba invisible. */
  .cat-qual-note {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    flex-wrap: nowrap;
    white-space: nowrap;
    flex: 0 1 auto;
    min-width: 0;
    margin-left: 0.35rem;
    padding: 0.28rem 0.55rem;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    border-radius: 999px;
    font-size: 0.7rem;
    font-weight: 600;
    color: var(--info);
    overflow: hidden;
  }
  .cat-qual-note > span { overflow: hidden; text-overflow: ellipsis; }
  .cat-qual-note-sep { color: var(--text-muted); flex-shrink: 0; }
</style>
