<!--
  SelectMac — selector con popover, estilo macOS.

  Sustituye al `<select>` NATIVO de los filtros. En el WebView de Android un
  `<select>` se pinta como popup del sistema y, al elegir, el WebView re-despacha
  un `click` sintético cuyo target ya no es el select: ese click cae en el fondo
  del modal y lo cierra solo (GOTCHA "select fantasma"). Además, un `<select>`
  nativo no se puede estilar con los tokens del design system.

  El popover se monta en `<body>` con `portalToBody`: los contenedores de la app
  usan `backdrop-filter` y `transform`, y eso los convierte en bloque contenedor
  de sus descendientes `position: fixed` (GOTCHA "position: fixed").

  Cierra con: click fuera, Escape y el botón atrás de Android.
  Navegación con teclado: ArrowUp/ArrowDown mueven el ítem activo, Enter elige,
  Escape cierra.
-->
<script lang="ts">
  import { registerBackHandler } from '../lib/androidBack';
  import { portalToBody } from '../lib/portalToBody';
  import { t } from '../lib/i18n.svelte';

  let {
    label,
    value,
    options,
    placeholder = 'Seleccionar…',
    disabled = false,
    onchange,
  }: {
    label: string;
    /**
     * Valor seleccionado. El contrato maneja strings: la comparación contra
     * las opciones se hace con `String(o.id)`.
     */
    value: string;
    /**
     * `grupo` es opcional y solo afecta al dibujo: las opciones consecutivas
     * con el mismo grupo se muestran bajo un encabezado. La navegación por
     * teclado sigue indexando `options`, así que los encabezados no cuentan.
     */
    options: { id: number | string; nombre: string; grupo?: string }[];
    placeholder?: string;
    disabled?: boolean;
    /**
     * Se invoca con el id ORIGINAL de la opción elegida. En este proyecto los
     * `id` pueden ser numéricos, así que el valor entregado conserva su tipo
     * (número si el `id` es numérico) aunque el contrato lo declare string.
     */
    onchange: (v: string) => void;
  } = $props();

  let abierto = $state(false);
  let activo = $state(0);
  let triggerEl = $state<HTMLButtonElement | null>(null);
  let panelEl = $state<HTMLDivElement | null>(null);
  let pos = $state({ x: 0, y: 'auto', abajo: 'auto', ancho: 220, maxAlto: 300 });

  const actual = $derived(options.find((o) => String(o.id) === String(value)));

  const SEPARACION = 6;
  const ANCHO_MIN = 200;

  function medir() {
    const r = triggerEl?.getBoundingClientRect();
    if (!r) return;
    const ancho = Math.min(Math.max(r.width, ANCHO_MIN), window.innerWidth - 16);
    const altoEstimado = (options.length + 1) * 34 + 14;
    const abreArriba = r.bottom + altoEstimado > window.innerHeight && r.top > altoEstimado;
    const disponible = abreArriba ? r.top - SEPARACION : window.innerHeight - r.bottom - SEPARACION;
    pos = {
      x: Math.max(8, Math.min(Math.round(r.left), window.innerWidth - ancho - 8)),
      y: abreArriba ? 'auto' : `${Math.round(r.bottom + SEPARACION)}px`,
      // Abierto hacia arriba se ancla por el BORDE INFERIOR: la altura la define
      // el contenido, así que anclar por arriba lo dejaría más alto de lo previsto.
      abajo: abreArriba ? `${Math.round(window.innerHeight - r.top + SEPARACION)}px` : 'auto',
      ancho: Math.round(ancho),
      maxAlto: Math.max(120, Math.round(disponible)),
    };
  }

  function abrir() {
    if (disabled || options.length === 0) return;
    medir();
    activo = Math.max(0, options.findIndex((o) => String(o.id) === String(value)));
    abierto = true;
  }

  function cerrar(foco = false) {
    if (!abierto) return;
    abierto = false;
    if (foco) triggerEl?.focus();
  }

  function alternar() {
    abierto ? cerrar() : abrir();
  }

  function elegir(id: number | string) {
    cerrar();
    // Se entrega el id ORIGINAL de la opción (número si el id es numérico).
    // El contrato declara `string`; el cast es porque en este proyecto los
    // `id` son `number | string` (ver la nota del prop `onchange`).
    onchange(id as unknown as string);
    // El foco vuelve al control: el ítem elegido vivía en el popover
    // portaleado, que se desmonta al cerrar.
    triggerEl?.focus();
  }

  function onTriggerKeydown(e: KeyboardEvent) {
    if (disabled) return;
    if (!abierto && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
      e.preventDefault();
      abrir();
    }
  }

  function onKeydown(e: KeyboardEvent) {
    if (!abierto) return;
    const t = e.target as HTMLElement | null;
    // Escape: el popover se lo "come" (no sigue al modal de atrás) y cierra.
    // El handler global de Escape de `App.svelte` está en `window` (fase bubble)
    // y este listener corre en fase capture: con `stopPropagation` el evento no
    // llega al target ni vuelve a subir, así que el modal de fondo NO se cierra.
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      cerrar(true);
      return;
    }
    if (e.key === 'Tab') {
      cerrar();
      return;
    }
    // El resto de las teclas solo se atienden si el foco está en el control o
    // en el panel: si el usuario está escribiendo en otro campo, no se toca.
    const enCampo =
      !!t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.isContentEditable);
    if (enCampo) return;
    const dentro =
      !t ||
      t === document.body ||
      t === document.documentElement ||
      !!triggerEl?.contains(t) ||
      !!panelEl?.contains(t);
    if (!dentro || options.length === 0) return;
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      activo = (activo + 1) % options.length;
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      activo = (activo - 1 + options.length) % options.length;
    } else if (e.key === 'Enter') {
      e.preventDefault();
      elegir(options[activo].id);
    }
  }

  // Los listeners globales solo existen mientras el popover está abierto: así
  // no se acumulan en las páginas con muchos filtros.
  $effect(() => {
    if (!abierto) return;

    const onPointerDown = (ev: PointerEvent) => {
      const t = ev.target as Node | null;
      if (t && (panelEl?.contains(t) || triggerEl?.contains(t))) return;
      cerrar();
    };
    const onResize = () => medir();

    window.addEventListener('pointerdown', onPointerDown, true);
    window.addEventListener('keydown', onKeydown, true);
    window.addEventListener('resize', onResize);
    window.addEventListener('scroll', onResize, true);
    return () => {
      window.removeEventListener('pointerdown', onPointerDown, true);
      window.removeEventListener('keydown', onKeydown, true);
      window.removeEventListener('resize', onResize);
      window.removeEventListener('scroll', onResize, true);
    };
  });

  // Botón atrás de Android: cierra el popover si está abierto.
  $effect(() => {
    if (!abierto) return;
    return registerBackHandler(() => {
      cerrar();
      return true;
    });
  });
</script>

<div class="sm-root">
  {#if label}
    <span class="sm-label">{label}</span>
  {/if}
  <button
    bind:this={triggerEl}
    type="button"
    class="sm-trigger"
    class:abierto
    class:vacio={!actual}
    {disabled}
    aria-haspopup="listbox"
    aria-expanded={abierto}
    aria-label={label || undefined}
    title={actual?.nombre ?? placeholder}
    onclick={alternar}
    onkeydown={onTriggerKeydown}
  >
    <span class="sm-valor">{actual?.nombre ?? placeholder}</span>
    <svg class="sm-chev" viewBox="0 0 16 16" aria-hidden="true">
      <path
        d="M4 6.5 8 10.5 12 6.5"
        fill="none"
        stroke="currentColor"
        stroke-width="1.6"
        stroke-linecap="round"
        stroke-linejoin="round"
      />
    </svg>
  </button>
</div>

{#if abierto}
  <div
    bind:this={panelEl}
    use:portalToBody
    class="sm-panel"
    role="listbox"
    tabindex="-1"
    style="left:{pos.x}px; top:{pos.y}; bottom:{pos.abajo}; width:{pos.ancho}px; max-height:{pos.maxAlto}px;"
  >
    {#each options as o, i (i)}
      {@const sel = String(o.id) === String(value)}
      {#if o.grupo && o.grupo !== options[i - 1]?.grupo}
        <div class="sm-grupo" role="presentation">{o.grupo}</div>
      {/if}
      <button
        type="button"
        role="option"
        aria-selected={sel}
        class="sm-opcion"
        class:seleccionada={sel}
        class:activa={i === activo}
        onmouseenter={() => (activo = i)}
        onclick={() => elegir(o.id)}
      >
        <span class="sm-nombre">{o.nombre}</span>
        {#if sel}
          <svg class="sm-check" viewBox="0 0 16 16" aria-hidden="true">
            <path
              d="M3.5 8.5 6.5 11.5 12.5 4.5"
              fill="none"
              stroke="currentColor"
              stroke-width="1.9"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </svg>
        {/if}
      </button>
    {/each}
    {#if options.length === 0}
      <div class="sm-vacio">{t('comun.sinOpciones')}</div>
    {/if}
  </div>
{/if}

<style>
  .sm-root {
    display: flex;
    flex-direction: column;
    gap: 4px;
    width: 100%;
    min-width: 0;
  }

  .sm-label {
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.02em;
    text-transform: uppercase;
    color: var(--text-muted);
    padding-left: 2px;
  }

  .sm-trigger {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    width: 100%;
    min-width: 0;
    /* El control se estira al alto del bloque (`flex: 1`) y nunca baja de
       `--sm-h` (30px por defecto). Quien lo usa (p. ej. `FilterSelect`) puede
       fijar `--sm-h` para compactarlo. */
    flex: 1 1 auto;
    height: auto;
    min-height: var(--sm-h, 30px);
    padding: 0 8px 0 11px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font-family: inherit;
    /* `--sm-fs`: tipografía del control. Por defecto `1em` (la del contenedor).
       `--sm-fw`: peso (500 por defecto). */
    font-size: var(--sm-fs, 1em);
    font-weight: var(--sm-fw, 500);
    line-height: 1.2;
    text-align: left;
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease, box-shadow 0.15s ease;
  }

  .sm-trigger:hover:not(:disabled) {
    background: var(--bg-hover);
    border-color: var(--border-hover);
  }

  .sm-trigger:focus-visible {
    outline: none;
    border-color: var(--primary-color);
    box-shadow: 0 0 0 3px var(--primary-light);
  }

  .sm-trigger.abierto {
    border-color: var(--primary-color);
    box-shadow: 0 0 0 3px var(--primary-light);
  }

  .sm-trigger:disabled {
    opacity: 0.5;
    cursor: default;
  }

  .sm-trigger.vacio .sm-valor {
    color: var(--text-muted);
    font-weight: 400;
  }

  .sm-valor {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .sm-chev {
    width: 14px;
    height: 14px;
    flex: none;
    color: var(--text-muted);
    transition: transform 0.18s ease;
  }

  .sm-trigger.abierto .sm-chev {
    transform: rotate(180deg);
  }

  .sm-panel {
    position: fixed;
    /*
      Capas de la app (todas sobre `body`, que es donde se portalea el panel):
        99990/99995  popovers de página (SelectChip, menús de acciones)
        100000       overlay de WelcomePage
        200000       modales (+200001 el escudo táctil de Android)
        250000       ESTE panel: un SelectMac dentro de un modal tiene que
                     quedar POR ENCIMA de él (con 99990 se abría detrás y solo
                     se veía el trozo que sobresalía del modal)
        300000       toasts
    */
    z-index: 250000;
    margin: 0;
    padding: 5px;
    box-sizing: border-box;
    overflow-y: auto;
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow-lg);
    animation: sm-pop 0.13s ease-out;
  }

  @keyframes sm-pop {
    from {
      opacity: 0;
      transform: translateY(-4px) scale(0.98);
    }
  }

  .sm-opcion {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    width: 100%;
    padding: 6px 8px;
    border: none;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-primary);
    font-family: inherit;
    font-size: 13px;
    text-align: left;
    cursor: pointer;
  }

  .sm-opcion.activa {
    background: var(--primary-color);
    /* Blanco sobre el acento saturado, en light y dark (mismo criterio que
       `DatePickerGlass`): `--text-bright` es NEGRO en el tema claro y el ítem
       quedaría ilegible sobre el azul. */
    color: #fff;
  }

  .sm-opcion.seleccionada {
    font-weight: 600;
  }

  .sm-nombre {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .sm-check {
    width: 13px;
    height: 13px;
    flex: none;
  }

  .sm-grupo {
    padding: 8px 8px 4px;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .sm-vacio {
    padding: 10px;
    font-size: 12px;
    color: var(--text-muted);
    text-align: center;
  }
</style>
