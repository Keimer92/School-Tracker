<!--
  ModoToggle — control segmentado de dos opciones para alternar el modo de una
  página con sub-tabs (Asistencia: Tomar ↔ Informe · Notas: Registrar ↔ Reportes).

  Vive DENTRO de la barra de filtros (envuelto en un FilterGroup), no como una
  barra propia arriba del contenido: antes cada wrapper dibujaba una caja glass
  aparte y, al apilarse con el SearchFab y con el FilterContainer, quedaban tres
  barras seguidas y la página se veía pesada. Como es un filtro más se alinea
  con el resto de la fila (mismo alto que `.filter-select`) y no gana altura.

  Se usa en escritorio Y en Android (variante `grande`): en el teléfono el modo ya
  no es un gesto oculto (swipe) sino este control visible, igual que en Windows.
  En escritorio va como un `FilterGroup` más dentro de la fila de filtros; en
  Android va en su propia fila al inicio del header, porque ahí la barra de filtros
  es el riel `.filtro-rail` (rejilla) y el control necesita el ancho completo.

  Estética macOS: pista translúcida (`--bg-tertiary`) con radio 7px y padding 2px;
  el segmento activo es una "pastilla" elevada (`--bg-elevated` + `--shadow-sm`)
  y el resto son solo etiquetas. El estado vive en el componente (no hay radios
  ocultos) para poder animar la transición entre segmentos.
-->
<script lang="ts">
  export interface ModoOpcion {
    id: string;
    etiqueta: string;
    /** Tooltip y aria-label; por defecto la propia etiqueta. */
    titulo?: string;
  }

  let {
    valor,
    opciones,
    onchange,
    etiquetaGrupo = '',
    grande = false,
  }: {
    valor: string;
    opciones: ModoOpcion[];
    onchange: (id: string) => void;
    etiquetaGrupo?: string;
    /** Letra más grande y control más alto, para cuando va en su propia fila
     *  en móvil (lejos de la barra de filtros densa del escritorio).
     *  Los `@media` de abajo ACHICAN el control para emparejarlo con
     *  `.filter-select`, así que esta variante usa `.mt.mt-grande` para ganarle
     *  en especificidad y no quedar de nuevo chica en un teléfono angosto. */
    grande?: boolean;
  } = $props();

  // `elegir` en vez de `t`: `t` es la funcion de i18n (GOTCHA de AGENTS.md).
  function elegir(o: ModoOpcion) {
    if (o.id === valor) return;
    onchange(o.id);
  }
</script>

<div class="mt" class:mt-grande={grande} role="tablist" aria-label={etiquetaGrupo || undefined}>
  {#each opciones as o (o.id)}
    {@const act = o.id === valor}
    <button
      type="button"
      role="tab"
      aria-selected={act}
      class="mt-opt"
      class:act
      title={o.titulo || o.etiqueta}
      onclick={() => elegir(o)}
    >{o.etiqueta}</button>
  {/each}
</div>

<style>
  .mt {
    display: inline-flex;
    width: auto;
    box-sizing: border-box;
    gap: 2px;
    padding: 2px;
    background: var(--bg-tertiary);
    border: 1px solid var(--border-light);
    border-radius: var(--radius-sm);
    height: 40px;
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', 'Segoe UI', sans-serif;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .mt:hover {
    background: var(--bg-hover);
  }
  .mt-opt {
    flex: 0 1 auto;
    min-width: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.78rem;
    font-weight: 500;
    letter-spacing: 0.1px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    cursor: pointer;
    padding: 0 0.85rem;
    transition: background 0.15s ease, color 0.15s ease, box-shadow 0.15s ease,
      border-color 0.15s ease;
    -webkit-tap-highlight-color: transparent;
    user-select: none;
    -webkit-user-select: none;
  }
  .mt-opt:hover:not(.act) {
    color: var(--text-primary);
    background: var(--bg-hover);
  }
  .mt-opt:active:not(.act) {
    background: var(--bg-active);
  }
  .mt-opt.act {
    background: var(--bg-elevated);
    border-color: var(--border);
    color: var(--text-primary);
    font-weight: 600;
    box-shadow: var(--shadow-sm);
  }
  .mt-opt:focus-visible {
    outline: none;
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  /* Mismos escalones de alto que `.filter-select` (App.css): sin esto el control
     quedaba más alto que los chips vecinos en pantallas cortas. */
  @media (max-width: 1400px) {
    .mt { height: 36px; }
    .mt-opt { font-size: 0.74rem; padding: 0 0.7rem; }
  }
  @media (max-height: 800px) {
    .mt { height: 32px; }
    .mt-opt { font-size: 0.72rem; padding: 0 0.6rem; }
  }
  @media (max-width: 1400px) and (max-height: 800px) {
    .mt { height: 30px; }
    .mt-opt { font-size: 0.7rem; padding: 0 0.55rem; }
  }

  /* Variante grande para móvil. Va DESPUÉS de los `@media` y con doble clase a
     propósito: en un teléfono suelen caer las dos consultas (ancho < 1400 y
     alto < 800), que lo dejarían en 22px/0.64rem justo cuando se pidió más
     legible. */
  .mt.mt-grande {
    height: 40px;
    width: 100%;
    gap: 3px;
    padding: 3px;
    border-radius: var(--radius);
  }
  .mt.mt-grande .mt-opt {
    flex: 1 1 0;
    font-size: 0.82rem;
    font-weight: 600;
    letter-spacing: 0.2px;
    padding: 0 0.5rem;
    border-radius: var(--radius-sm);
  }
</style>
