<script lang="ts">
  /**
   * ModalBase — reusable glass modal shell (title + close button).
   *
   * Wraps overlay + card and leaves the content to the caller via the
   * `children` snippet. It backs `ModalNubeD1` and `ModalNubeDrive` (the two
   * panels that replaced CloudPage) and is the shell to reuse for any future
   * modal in the app.
   *
   * Decisions that matter:
   *  · `use:portalToBody`: `.modal-overlay` is `position: fixed` and uses
   *    `backdrop-filter`. Inside a container with `transform`/`backdrop-filter`
   *    (the glass rail panels, the sidebar) it would be confined to that ancestor
   *    and end up off-centre. See AGENTS.md → `position: fixed` gotcha.
   *  · `onpointerdown` + `e.target === e.currentTarget` to close on backdrop
   *    tap: on Android a `<select>` is a native popup that re-dispatches a
   *    synthetic `click` on whatever is under it, closing the modal without a
   *    selection ever being made (gotcha in AGENTS.md → unified modals).
   *  · `registerBackHandler`: the Android back button and the desktop Escape key
   *    both go through `handleBack()`, so registering here makes the modal close
   *    on either without extra code.
   *
   * Estética: macOS (panel translúcido con `backdrop-filter`, borde de 1 px,
   * radio `--radius-lg`, sombra `--shadow-lg`). Todo el color sale de tokens.
   */
  import type { Snippet } from 'svelte';
  import { portalToBody } from '../../lib/portalToBody';
  import { registerBackHandler } from '../../lib/androidBack';
  import { t } from '../../lib/i18n.svelte';

  let {
    abierto = false,
    titulo,
    subtitulo = '',
    onCerrar,
    ancho = '520px',
    anchoMaximo = ancho,
    ajustarAltura = false,
    children,
  }: {
    /** Nothing is rendered while this is `false`. */
    abierto: boolean;
    titulo: string;
    /** Dimmed text next to the title (e.g. "(bilateral sync)"). */
    subtitulo?: string;
    onCerrar: () => void;
    ancho?: string;
    /**
     * Techo del ancho, por si el panel necesita tomar todo el disponible sin
     * dejar de ser usable en un monitor grande. Por defecto igual a `ancho`.
     */
    anchoMaximo?: string;
    /**
     * El panel crece hasta llenar la ALTURA de la pantalla en vez de usar el
     * `max-height` fijo del cuerpo. Para paneles largos (el de Drive, con su
     * lista de respaldos) evita el scroll anidado: la card se estira y el
     * contenido que no entra scrollea adentro, pero el recuadro ya ocupa toda la
     * pantalla y no queda un borde de página asomando debajo.
     */
    ajustarAltura?: boolean;
    children: Snippet;
  } = $props();

  // Android back / desktop Escape: closes this modal and consumes the event
  // (`true`). The effect unregisters itself when the modal goes away.
  $effect(() => {
    if (!abierto) return;
    return registerBackHandler(() => { onCerrar(); return true; });
  });
</script>

{#if abierto}
  <div
    class="modal-overlay"
    use:portalToBody
    onpointerdown={(e) => { if (e.target === e.currentTarget) onCerrar(); }}
    role="presentation"
  >
    <div class="modal-content mb-card" class:mb-alto={ajustarAltura}
      style="max-width: {anchoMaximo}; width: 100%;">
      <div class="mb-head">
        <div class="mb-titulos">
          <h3 class="mb-titulo">{titulo}</h3>
          {#if subtitulo}<span class="mb-sub">{subtitulo}</span>{/if}
        </div>
        <button class="mb-x" onclick={onCerrar} aria-label={t('comun.cerrar')} type="button" title={t('comun.cerrar')}>
          <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true">
            <line x1="3" y1="3" x2="9" y2="9" />
            <line x1="9" y1="3" x2="3" y2="9" />
          </svg>
        </button>
      </div>
      <div class="mb-cuerpo scrollbar-compact-y">
        {@render children()}
      </div>
    </div>
  </div>
{/if}

<style>
  /* Overlay macOS: velo oscuro + desenfoque del fondo. */
  .modal-overlay {
    background: var(--modal-overlay);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
  }

  /* Panel: superficie translúcida elevada con borde fino y radio grande. */
  .mb-card {
    background: var(--bg-elevated);
    backdrop-filter: saturate(180%) blur(24px);
    -webkit-backdrop-filter: saturate(180%) blur(24px);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
    overflow: hidden;
  }

  .mb-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    padding: 1.1rem 1.25rem 0.9rem;
    border-bottom: 1px solid var(--border-light);
  }

  .mb-titulos {
    display: flex;
    align-items: baseline;
    gap: 0.5rem;
    flex-wrap: wrap;
    min-width: 0;
  }

  .mb-titulo {
    margin: 0;
    color: var(--text-primary);
    font-size: 15px;
    font-weight: 600;
    letter-spacing: -0.01em;
  }

  .mb-sub {
    font-size: 0.65rem;
    color: var(--text-muted);
  }

  .mb-x {
    flex-shrink: 0;
    width: 26px;
    height: 26px;
    padding: 0;
    border-radius: var(--radius-sm);
    border: 1px solid transparent;
    background: transparent;
    color: var(--text-secondary);
    cursor: pointer;
    display: flex;
    align-items: center;
    justify-content: center;
    transition: background 0.15s ease, color 0.15s ease;
  }

  .mb-x:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .mb-cuerpo {
    padding: 1.1rem 1.25rem 1.25rem;
    max-height: min(70dvh, 640px);
    overflow-y: auto;
    overscroll-behavior: contain;
  }

  /*
    Modo "ajustar altura" (Drive): la card es una columna flex de altura completa
    dentro del viewport y el cuerpo scrollea.

    `flex: 1 1 auto` + `min-height: 0` en el cuerpo es el detalle que hace que
    funcione: sin `min-height: 0`, un hijo flex no baja de su altura intrínseca y
    el `overflow-y: auto` no kicks, dejando que la card crezca fuera de pantalla.
    El `-8px` del padding inferior es para no quedarle hueco abajo cuando el
    contenido es corto.
  */
  .mb-card.mb-alto {
    /* El overlay deja 1.25rem por lado en escritorio y 0.5rem en móvil (ver la
       regla en components.css), así que el aire vertical también cambia. */
    max-height: calc(100dvh - 2.5rem);
    display: flex;
    flex-direction: column;
  }
  .mb-card.mb-alto .mb-head { flex-shrink: 0; }
  .mb-card.mb-alto .mb-cuerpo {
    flex: 1 1 auto;
    min-height: 0;
    max-height: none;
    overflow-y: auto;
    -webkit-overflow-scrolling: touch;
  }

  /* Con el panel al alto completo el padding lateral estorba más que ayuda:
     en un teléfono angosto se pierde ancho útil para el contenido. */
  @media (max-width: 600px) {
    .mb-card.mb-alto {
      max-height: calc(100dvh - env(safe-area-inset-top) - env(safe-area-inset-bottom) - 1rem);
    }
    .mb-card.mb-alto .mb-cuerpo { padding: 0.85rem 0.85rem 1rem; }
  }

  /* On narrow screens the overlay already provides the padding; the card must
     not add more, otherwise the content column gets too narrow. */
  @media (max-width: 600px) {
    .mb-head { padding: 0.9rem 0.85rem 0.75rem; }
    .mb-cuerpo { padding: 0.9rem 0.85rem 1.1rem; }
  }
</style>
