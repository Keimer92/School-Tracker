<script lang="ts">
  import { tonoBoton, type Tono } from "../lib/botones";

  let { opts, ref = $bindable(null) }: {
    opts: {
      onclick: () => void;
      disabled?: boolean;
      icono: string;
      etiqueta: string;
      tono: Tono;
      title?: string;
      compacto?: boolean;
    };
    /**
     * Referencia al <button> real. Necesaria cuando el consumidor ancla un
     * popover a su botón: `onclick` no recibe el evento, así que sin esto no
     * habría forma de conocer la posición en pantalla.
     * `$bindable` es obligatorio: sin él la asignación de `bind:this` se
     * descarta en silencio y el anclaje cae a (0,0).
     */
    ref?: HTMLElement | null;
  } = $props();

  /**
   * Iconos: SVG inline, nunca emojis (REGLA del design system).
   *
   * Las páginas siguen pasando `opts.icono` como texto (emoji histórico), así que
   * acá se traduce ese emoji al SVG equivalente. Es un mapa estático y local: si
   * un emoji no está en el mapa se dibuja un icono genérico, nunca un emoji.
   */
  const SVG_OPEN = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">';
  const SVG_CLOSE = '</svg>';

  const ICONOS: Record<string, string> = {
    // Exportar / salir de la app
    '↪': `${SVG_OPEN}<path d="M13 4h7v7"/><path d="M20 4l-9 9"/><path d="M18 14v4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4"/>${SVG_CLOSE}`,
    // Importar / volver
    '↩': `${SVG_OPEN}<path d="M11 4H4v7"/><path d="M4 4l9 9"/><path d="M6 14v4a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-4"/>${SVG_CLOSE}`,
    // Casilla vacía (deseleccionar)
    '☐': `${SVG_OPEN}<rect x="4.5" y="4.5" width="15" height="15" rx="3.5"/>${SVG_CLOSE}`,
    // Casilla marcada (seleccionar)
    '☑': `${SVG_OPEN}<rect x="4.5" y="4.5" width="15" height="15" rx="3.5"/><path d="m8.2 12.2 2.6 2.6 5.2-5.6"/>${SVG_CLOSE}`,
    // Ayuda
    '❓': `${SVG_OPEN}<circle cx="12" cy="12" r="8.5"/><path d="M9.6 9.4a2.5 2.5 0 1 1 3.4 2.4c-.6.3-1 .9-1 1.6v.4"/><path d="M12 16.9h.01"/>${SVG_CLOSE}`,
    // Cargando
    '⏳': `${SVG_OPEN}<path d="M7 3h10"/><path d="M7 21h10"/><path d="M8 3v3.4c0 1.7 4 3.2 4 5.6 0-2.4 4-3.9 4-5.6V3"/><path d="M8 21v-3.4c0-1.7 4-3.2 4-5.6 0 2.4 4 3.9 4 5.6V21"/>${SVG_CLOSE}`,
    // Salir / retirar
    '🚪': `${SVG_OPEN}<rect x="5.5" y="3" width="13" height="18" rx="2"/><path d="M15 12h.01"/>${SVG_CLOSE}`,
    // Plantilla / libro
    '📗': `${SVG_OPEN}<path d="M5 4.6A1.6 1.6 0 0 1 6.6 3H19v15H6.6A1.6 1.6 0 0 0 5 19.6z"/><path d="M9 3v15"/>${SVG_CLOSE}`,
    // Cerrar
    '✕': `${SVG_OPEN}<path d="M6 6l12 12"/><path d="M18 6L6 18"/>${SVG_CLOSE}`,
    // Más opciones
    '⋯': `${SVG_OPEN}<path d="M6 12h.01"/><path d="M12 12h.01"/><path d="M18 12h.01"/><path d="M6 12h.01" stroke-width="3"/>${SVG_CLOSE}`,
    // Personas / estudiantes
    '👥': `${SVG_OPEN}<circle cx="9" cy="8" r="3.2"/><path d="M3.5 19.5a5.5 5.5 0 0 1 11 0"/><path d="M16 5.6a3.2 3.2 0 0 1 0 5.6"/><path d="M17 14.2a5.5 5.5 0 0 1 3.5 5.3"/>${SVG_CLOSE}`,
    // Limpiar
    '🧹': `${SVG_OPEN}<path d="M19.5 4.5 11 13"/><path d="M10 12.5 5 18l6 2 3.5-5z"/>${SVG_CLOSE}`,
    // Reactivar / restaurar
    '♻': `${SVG_OPEN}<path d="M20.5 12a8.5 8.5 0 1 1-2.6-6.1"/><path d="M20.5 3.5V9H15"/>${SVG_CLOSE}`,
    // Guardar
    '💾': `${SVG_OPEN}<path d="M5 3h11l3 3v15H5z"/><path d="M8.5 3v6h7V3"/><path d="M8 21v-7h8v7"/>${SVG_CLOSE}`,
    // Colegio / clases
    '🏫': `${SVG_OPEN}<path d="M2.5 21h19"/><path d="M5 21V7l7-4 7 4v14"/><path d="M10 21v-5h4v5"/>${SVG_CLOSE}`,
    // Sin clases
    '🚫': `${SVG_OPEN}<circle cx="12" cy="12" r="8.5"/><path d="m6 6 12 12"/>${SVG_CLOSE}`,
    // Estudiante
    '👨‍🎓': `${SVG_OPEN}<path d="m12 4 10 4.8-10 4.8L2 8.8z"/><path d="M6 11v5c0 1.6 3 3 6 3s6-1.4 6-3v-5"/><path d="M22 8.8V14"/>${SVG_CLOSE}`,
    // Estadísticas / exportar
    '📊': `${SVG_OPEN}<path d="M4 20v-9"/><path d="M10 20V4"/><path d="M16 20v-6"/><path d="M3 20h18"/>${SVG_CLOSE}`,
    // Portapapeles / plantilla
    '📋': `${SVG_OPEN}<rect x="9" y="3" width="6" height="3.5" rx="1"/><path d="M7 5H5.5v16h13V5H17"/><path d="M9 11.5h6"/><path d="M9 15.5h4"/>${SVG_CLOSE}`,
    // Distribuir / automático
    '✨': `${SVG_OPEN}<path d="M11 3.5 12.6 8 17 9.5 12.6 11 11 15.5 9.4 11 5 9.5 9.4 8z"/><path d="M18 14.5l.8 2.2 2.2.8-2.2.8-.8 2.2-.8-2.2-2.2-.8 2.2-.8z"/>${SVG_CLOSE}`,
    // Eliminar
    '🗑': `${SVG_OPEN}<path d="M4 7h16"/><path d="M9.5 7V4.5h5V7"/><path d="M6.5 7l1 13h9l1-13"/><path d="M10.5 11v6"/><path d="M13.5 11v6"/>${SVG_CLOSE}`,
    // Vista previa
    '👁': `${SVG_OPEN}<path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="3.1"/>${SVG_CLOSE}`,
    // Finalizar / bloqueado
    '🔒': `${SVG_OPEN}<rect x="4.5" y="10" width="15" height="10.5" rx="2.5"/><path d="M8 10V7.2a4 4 0 0 1 8 0V10"/>${SVG_CLOSE}`,
    // Documento / PDF
    '📄': `${SVG_OPEN}<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M9 13h6"/><path d="M9 16.5h4"/>${SVG_CLOSE}`,
  };

  const ICONO_GENERICO = `${SVG_OPEN}<circle cx="12" cy="12" r="8.5"/><path d="M12 11v6"/><path d="M12 7.5h.01"/>${SVG_CLOSE}`;

  /** Mapea el tono a la clase CSS correspondiente. */
  function tonoClase(t: Tono): string {
    return `tono-${t}`;
  }

  /** Traduce el emoji de `opts.icono` a SVG inline; fallback genérico. */
  function svgIcono(emoji: string): string {
    // Solo se quita el selector de variación (U+FE0F): el ZWJ se conserva porque
    // forma parte de la clave de los emojis compuestos (👨‍🎓).
    const limpio = (emoji ?? '').replace(/\uFE0F/g, '');
    return ICONOS[limpio] ?? ICONO_GENERICO;
  }
</script>

<!--
  Botón "moderno e informativo" con estética macOS: superficie translúcida
  (`--bg-tertiary` + `--blur`), borde de 1px, radio 12px y sombra suave; el
  ícono vive en un chip y la etiqueta va en UNA línea: no hay subtítulo de
  detalle (ni fechas, ni conteos). Ese dato, si importa, va en el `title` o en
  el contenido de la página. `compacto` aprieta el padding para las barras
  horizontales de móvil.

  La API (props, `tono`, `compacto`) no cambia: solo el aspecto. Los tonos de
  `lib/botones.ts` siguen dando identidad al botón (borde en hover, color del
  ícono).
-->
<button
  type="button"
  class="btn-mod btn-mac {tonoClase(opts.tono)}{opts.compacto ? ' btn-compacto' : ''}"
  bind:this={ref}
  onclick={opts.onclick}
  disabled={opts.disabled ?? false}
  title={opts.title ?? ''}
>
  {#if opts.icono === 'spinner'}
    <span class="btn-ico"><span class="btn-spinner"></span></span>
  {:else if opts.icono}
    <span class="btn-ico">{@html svgIcono(opts.icono)}</span>
  {/if}
  <span class="txt">
    <span>{opts.etiqueta}</span>
  </span>
</button>

<style>
  .btn-mod {
    /* Hereda de .btn-mac (components.css). Solo ajustes de layout interno. */
    text-align: left;
  }
  .btn-mod .btn-ico {
    display: flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
    width: var(--btn-mod-ico, 16px);
    height: var(--btn-mod-ico, 16px);
  }
  .btn-mod .btn-ico :global(svg) {
    width: var(--btn-mod-ico, 16px);
    height: var(--btn-mod-ico, 16px);
  }
  .btn-mod .txt {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 1px;
    min-width: 0;
  }
  .btn-mod .txt > span:first-child {
    font-weight: 600;
    color: var(--text-primary);
  }
  .btn-mod.btn-compacto {
    padding: 0 0.55rem;
  }
  /* Tono: aplicar color de texto según el tono (sobrescribe .btn-mac base) */
  .btn-mod.tono-azul { color: var(--primary-color); border-color: color-mix(in srgb, var(--primary-color) 40%, transparent); }
  .btn-mod.tono-rojo { color: var(--danger); border-color: color-mix(in srgb, var(--danger) 40%, transparent); }
  .btn-mod.tono-ambar { color: var(--warning); border-color: color-mix(in srgb, var(--warning) 40%, transparent); }
  .btn-mod.tono-violeta { color: #a78bfa; border-color: color-mix(in srgb, #a78bfa 40%, transparent); }
  .btn-mod.tono-verde { color: var(--success); border-color: color-mix(in srgb, var(--success) 40%, transparent); }
  .btn-mod.tono-pizarra { color: var(--text-secondary); border-color: var(--border); }
</style>
