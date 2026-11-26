<!--
  SelectChip — filtro desplegable con forma de chip.

  Reemplaza al `<select>` nativo de las barras de filtro: muestra el valor
  actual como chip y, al pulsarlo, abre la lista para cambiarlo. Es el mismo
  lenguaje visual de los popovers de la grilla de Notas, pero reutilizable.

  El panel se monta en `<body>` con `portalToBody` y se posiciona con
  `position: fixed` + coordenadas de viewport. Sin el portal, los contenedores de
  la app usan `backdrop-filter` y `transform`, y eso los convierten en bloque
  contenedor de sus descendientes `fixed` además de abrir un stacking context: el
  panel salía descentrado y por debajo de los paneles hermanos.

  Cierra al pulsar fuera (en `pointerdown`, para no tragarse el clic siguiente),
  con Escape, al redimensionar y con el botón atrás de Android.

  Estética macOS: panel translúcido (`--bg-elevated` + `--blur`), borde de 1px,
  radio 12px y sombra grande; el ítem activo se resalta con `--primary-light` y
  un check SVG. El caret del chip también es SVG inline (nada de caracteres).
-->
<script lang="ts">
  import { onMount } from "svelte";
  import { registerBackHandler } from "../lib/androidBack";
  import { portalToBody } from "../lib/portalToBody";
  import { t } from "../lib/i18n.svelte";

  export interface ChipOpcion {
    value: string | number | null;
    label: string;
    sub?: string;
    /** Encabezado de grupo; los ítems con el mismo valor se agrupan juntos. */
    grupo?: string;
    /**
     * El ítem se muestra atenuado y no se puede elegir. Al pulsarlo se llama
     * `onDisabled` (si existe), que es donde el llamador explica el motivo.
     */
    disabled?: boolean;
  }

  let {
    value,
    options,
    onchange,
    label = '',
    placeholder = '—',
    ancho = 0,
    titulo = '',
    disabled = false,
    clase = '',
    icono = '',
    acento = '',
    zIndex = 99990,
    onDisabled,
  }: {
    value: string | number | null;
    options: ChipOpcion[];
    onchange: (v: string | number | null) => void;
    label?: string;
    placeholder?: string;
    /** Ancho mínimo del panel; si es 0 se usa el ancho del chip. */
    ancho?: number;
    titulo?: string;
    disabled?: boolean;
    /** Clase extra para variantes de estilo (ej. `dashboard-select`). */
    clase?: string;
    /** SVG inline (de confianza) que se dibuja antes del valor actual. */
    icono?: string;
    /** Color de acento del ícono y, en variantes de chip, del borde y fondo. */
    acento?: string;
    /** z-index del panel. Súbelo cuando el chip vive dentro de un modal. */
    zIndex?: number;
    /** Se llama al pulsar una opción con `disabled: true` (no cambia el valor). */
    onDisabled?: (o: ChipOpcion) => void;
  } = $props();

  const isAndroid = /Android/i.test(navigator.userAgent);

  /** Alto estimado de un ítem, usado para decidir si abre hacia arriba. */
  const ALTO_ITEM = 34;
  const SEPARACION = 4;
  /** Ancho mínimo del panel: cabe un nombre de colegio largo sin cortar. */
  const ANCHO_MIN = 300;

  let abierto = $state(false);
  let triggerEl = $state<HTMLElement | null>(null);
  let panelEl = $state<HTMLElement | null>(null);
  let pos = $state({ x: 0, y: 0, abajo: 'auto' });
  let maxiAlto = $state(320);
  let anchoPanelActivo = $state(ANCHO_MIN);

  const textoActual = $derived(
    options.find(o => String(o.value) === String(value))?.label ?? placeholder
  );

  function abrir() {
    if (disabled) return;
    const r = triggerEl?.getBoundingClientRect();
    if (!r) return;
    // Alto estimado SOLO para decidir si abre hacia arriba. El panel no fija su
    // altura a esta estimación: crece hasta el contenido, así que una lista con
    // muchas opciones se ve completa y sin scroll. El max-height queda como red
    // de seguridad para cuando no cabe ni abierta hacia arriba.
    const items = options.length || 1;
    const altoEstimado = items * ALTO_ITEM + 10;
    const abreArriba = r.bottom + altoEstimado > window.innerHeight && r.top > altoEstimado;
    const disponible = abreArriba ? r.top - SEPARACION : window.innerHeight - r.bottom - SEPARACION;
    maxiAlto = Math.max(140, disponible);
    // El panel nunca es más angosto que ANCHO_MIN: los chips de la barra de
    // filtros son angostos por la grilla y con el ancho del chip los nombres
    // largos (colegios) quedaban con ellipsis. Crece a lo que haga falta y se
    // recorta al viewport.
    const anchoPanel = Math.min(
      Math.max(ancho || 0, r.width, ANCHO_MIN),
      window.innerWidth - 16
    );
    pos = {
      x: Math.max(8, Math.min(Math.round(r.left), window.innerWidth - anchoPanel - 8)),
      // Abierto hacia arriba se ancla por el BORDE INFERIOR (no con `top`): como
      // la altura la define el contenido, anclar por arriba lo dejaría más alto
      // de lo previsto y se saldría de la pantalla.
      y: abreArriba ? 0 : Math.round(r.bottom + SEPARACION),
      abajo: abreArriba ? `${Math.round(window.innerHeight - r.top + SEPARACION)}px` : 'auto',
    };
    anchoPanelActivo = Math.round(anchoPanel);
    abierto = true;
  }

  function alternar() { abierto ? cerrar() : abrir(); }

  function cerrar() { abierto = false; }

  function elegir(v: string | number | null) {
    cerrar();
    onchange(v);
  }

  onMount(() => {
    const onPointerDown = (ev: PointerEvent) => {
      if (!abierto) return;
      const t = ev.target as Node | null;
      if (t && (panelEl?.contains(t) || triggerEl?.contains(t))) return;
      cerrar();
    };
    const onKey = (ev: KeyboardEvent) => { if (ev.key === 'Escape') cerrar(); };
    window.addEventListener('pointerdown', onPointerDown, true);
    window.addEventListener('keydown', onKey);
    window.addEventListener('resize', cerrar);
    return () => {
      window.removeEventListener('pointerdown', onPointerDown, true);
      window.removeEventListener('keydown', onKey);
      window.removeEventListener('resize', cerrar);
    };
  });

  $effect(() => {
    if (!abierto || !isAndroid) return;
    return registerBackHandler(() => { cerrar(); return true; });
  });
</script>

<div style="position:relative; width:100%; min-width:0;">
  <button
    bind:this={triggerEl}
    type="button"
    class="filter-select sc-trigger {clase}"
    class:chip-abierto={abierto}
    onclick={alternar}
    {disabled}
    title={titulo || textoActual || label}
    aria-label={label || undefined}
    aria-haspopup="listbox"
    aria-expanded={abierto}
    style="--acento:{acento || 'var(--primary-color)'}; width:100%; display:flex; align-items:center; justify-content:space-between; gap:0.4rem; text-align:left; cursor:{disabled ? 'not-allowed' : 'pointer'}; appearance:none; -webkit-appearance:none; line-height:1.2; font-family:inherit; box-sizing:border-box; opacity:{disabled ? 0.5 : 1};"
  >
    {#if icono}
      <span class="sc-ico">{@html icono}</span>
    {/if}
    {#if clase.includes('ev-filter-select')}
      <span class="sc-context">{label}</span>
      <span class="sc-current">{textoActual}</span>
    {:else}
      <span style="overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">{textoActual}</span>
    {/if}
    <svg class="sc-caret" width="10" height="10" viewBox="0 0 10 10" aria-hidden="true">
      <path d="M1.5 3.5 5 7l3.5-3.5" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
    </svg>
  </button>
</div>

{#if abierto}
  <div
    bind:this={panelEl}
    use:portalToBody
    role="listbox"
    class="sc-panel"
    style="position:fixed; z-index:{zIndex}; left:{pos.x}px; top:{pos.y}px; bottom:{pos.abajo}; width:{anchoPanelActivo}px; max-height:{maxiAlto}px;"
  >
    {#each options as o, i (o.value)}
      {@const nuevoGrupo = i === 0 || o.grupo !== options[i - 1].grupo}
      {@const activo = String(o.value) === String(value)}
      {#if nuevoGrupo && o.grupo}
        <div class="sc-grupo">{o.grupo}</div>
      {/if}
      <button
        role="option"
        aria-selected={activo}
        aria-disabled={o.disabled || undefined}
        class="sc-item"
        class:act={activo}
        class:deshabilitado={o.disabled}
        onclick={() => { if (o.disabled) onDisabled?.(o); else elegir(o.value); }}
        onmouseenter={(e) => { if (!activo && !o.disabled) e.currentTarget.style.background = 'var(--bg-hover)'; }}
        onmouseleave={(e) => { if (!activo && !o.disabled) e.currentTarget.style.background = ''; }}
      >
        <span class="sc-label">{o.label}</span>
        {#if o.sub}<span class="sc-sub">{o.sub}</span>{/if}
        {#if activo}
          <svg class="sc-check" width="13" height="13" viewBox="0 0 14 14" aria-hidden="true">
            <path d="M2.5 7.5 5.5 10.5 11.5 3.5" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        {/if}
      </button>
    {/each}
    {#if options.length === 0}
      <div class="sc-vacio">{t('comun.sinOpcionesCorto')}</div>
    {/if}
  </div>
{/if}

<style>
  .sc-trigger {
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', 'Segoe UI', sans-serif;
    width: auto !important;
    min-width: 0 !important;
    max-width: 100%;
  }
  .filter-select.chip-abierto { border-color: var(--input-focus-border); }

  .sc-ico {
    flex: 0 0 auto;
    display: flex;
    align-items: center;
    color: var(--acento);
  }

  .sc-context,
  .sc-current {
    min-width: 0;
    overflow: visible;
    text-overflow: clip;
    white-space: nowrap;
  }
  .sc-context { display: none; }

  :global(.filter-select.ev-filter-select) {
    min-height: 40px;
    padding: 0.55rem 0.75rem !important;
    border-radius: var(--radius-sm) !important;
    border-color: var(--border) !important;
    background: var(--card-bg) !important;
    color: var(--text-primary) !important;
    transition: border-color 0.15s ease, background 0.15s ease, box-shadow 0.15s ease;
    width: auto !important;
    min-width: 0 !important;
    max-width: 100%;
  }
  :global(.sticky-filters .filter-select.ev-filter-select) {
    height: auto !important;
    font-size: 0.82rem !important;
  }
  :global(.filter-select.ev-filter-select:hover:not(:disabled)) {
    border-color: var(--primary-color) !important;
    background: var(--bg-hover) !important;
  }
  :global(.filter-select.ev-filter-select.chip-abierto) {
    border-color: var(--primary-color) !important;
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--primary-color) 16%, transparent);
  }
  :global(.filter-select.ev-filter-select:focus-visible) {
    outline: 2px solid var(--primary-color);
    outline-offset: 2px;
  }

  .sc-caret {
    flex-shrink: 0;
    color: var(--text-muted);
    transition: color 0.15s ease, transform 0.15s ease;
  }
  .sc-trigger:hover .sc-caret { color: var(--text-secondary); }

  /* Panel: translúcido + blur (superficie macOS), borde 1px, radio 12px. */
  .sc-panel {
    box-sizing: border-box;
    overflow-y: auto;
    padding: 0.35rem;
    border-radius: var(--radius);
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', 'Segoe UI', sans-serif;
    animation: pop-in 0.15s cubic-bezier(0.2, 0.9, 0.3, 1);
  }
  .sc-panel::-webkit-scrollbar { width: var(--scrollbar-size-compact); }
  .sc-panel::-webkit-scrollbar-thumb {
    background: var(--scrollbar-thumb);
    border-radius: 4px;
    border: var(--scrollbar-thumb-inset) solid transparent;
    background-clip: content-box;
  }

  .sc-grupo {
    padding: 0.4rem 0.55rem 0.2rem;
    font-size: 0.6rem;
    font-weight: 600;
    letter-spacing: 0.5px;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .sc-item {
    width: 100%;
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.4rem 0.55rem;
    border-radius: var(--radius-sm);
    border: 1px solid transparent;
    background: transparent;
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.78rem;
    font-weight: 500;
    cursor: pointer;
    text-align: left;
    transition: background 0.12s ease, color 0.12s ease;
  }
  .sc-item.act {
    background: var(--primary-light);
    border-color: var(--primary-color);
    color: var(--text-primary);
    font-weight: 600;
  }
  /* Opción bloqueada (p. ej. un corte finalizado): visible, pero no elegible. */
  .sc-item.deshabilitado { opacity: 0.55; cursor: not-allowed; }
  .sc-item.deshabilitado:hover { background: transparent; }
  .sc-item.deshabilitado .sc-sub { color: var(--warning); font-weight: 600; }
  .sc-label {
    flex: 1;
    min-width: 0;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .sc-sub {
    font-size: 0.62rem;
    color: var(--text-secondary);
    flex-shrink: 0;
    padding-top: 0.1rem;
    text-align: right;
  }
  .sc-check {
    flex-shrink: 0;
    padding-top: 0.1rem;
    color: var(--primary-color);
  }
  .sc-vacio {
    padding: 0.6rem;
    text-align: center;
    color: var(--text-muted);
    font-size: 0.75rem;
  }

  @keyframes pop-in {
    from { opacity: 0; transform: translateY(-4px); }
    to { opacity: 1; transform: none; }
  }

  @media (max-width: 768px) {
    :global(.filter-select.ev-filter-select) {
      position: relative;
      min-height: 58px !important;
      padding: 0.55rem 2rem 0.55rem 0.7rem !important;
      align-items: flex-start !important;
      justify-content: center !important;
      gap: 0.2rem !important;
      border-radius: var(--radius) !important;
      text-align: left !important;
    }
    :global(.sticky-filters .filter-select.ev-filter-select) {
      height: 58px !important;
      font-size: 0.78rem !important;
    }
    .sc-context {
      display: block;
      width: 100%;
      color: var(--text-muted);
      font-size: 0.62rem;
      font-weight: 600;
      letter-spacing: 0.035em;
      line-height: 1.1;
      text-transform: uppercase;
    }
    .sc-current {
      display: block;
      width: 100%;
      color: var(--text-primary);
      font-size: 0.78rem;
      font-weight: 600;
      line-height: 1.25;
    }
    .sc-caret {
      position: absolute;
      top: 50%;
      right: 0.7rem;
      transform: translateY(-50%);
    }
  }
</style>
