<script lang="ts">
  import { registerBackHandler } from "../lib/androidBack";
  import { portalToBody } from "../lib/portalToBody";
  import { t } from "../lib/i18n.svelte";
  import { getPerfilLocal, onCloudPerfilChange } from "../lib/cloudAuth";
  import {
    SETTINGS_SECTIONS,
    SETTINGS_GROUPS,
    SETTINGS_GROUP_LABEL_KEY,
    visibleSettingsSections,
    type SettingsGroup,
  } from "../lib/settingsSections";
  import CloudCards from "./CloudCards.svelte";
  import appIcon from "../assets/app-icon.png";

  type Tab = "dashboard" | "asistencia" | "notas" | "estudiantes" | "ajustes";

  let {
    abierto,
    activeTab,
    currentSection,
    onAbrir,
    onCerrar,
    onOpenSettingsSection,
  }: {
    abierto: boolean;
    activeTab: Tab;
    currentSection: string;
    onAbrir: () => void;
    onCerrar: () => void;
    onOpenSettingsSection: (section: string) => void;
  } = $props();

  let panel: HTMLElement | null = $state(null);
  let inicioGesto: { id: number; x: number; y: number; cerrar: boolean } | null = null;
  let esAdmin = $state(getPerfilLocal()?.rol === "admin");

  /**
   * Width of the edge zone that starts the open gesture. It used to be a
   * transparent 64px overlay, which swallowed every tap in that strip: the
   * mode toggle of Notas/Estudiantes/Asistencia sits at the very left of the
   * filter bar, so its first segment (Registrar / Activos) was unreachable.
   * The gesture now lives on `window` and never captures the pointer, so a tap
   * still reaches the control underneath; only a real horizontal drag opens
   * the drawer. Keep it wider than the ~24dp system back-gesture strip, or the
   * OS would claim every swipe that starts at the very edge.
   */
  const BORDE_PX = 56;

  const SECCIONES = $derived(
    visibleSettingsSections(SETTINGS_SECTIONS, { android: true, admin: esAdmin }).map((section) => ({
      ...section,
      label: t(section.labelKey),
      iconSvg: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${section.icon}</svg>`,
    }))
  );
  const GRUPOS = $derived(
    SETTINGS_GROUPS.map((group: SettingsGroup) => ({
      id: group,
      label: t(SETTINGS_GROUP_LABEL_KEY[group]),
      sections: SECCIONES.filter((section) => section.group === group),
    })).filter((group) => group.sections.length > 0)
  );

  $effect(() => onCloudPerfilChange(() => { esAdmin = getPerfilLocal()?.rol === "admin"; }));

  $effect(() => {
    if (!abierto) return;
    const offBack = registerBackHandler(() => { onCerrar(); return true; });
    window.addEventListener("pointerdown", iniciarCierre, true);
    window.addEventListener("pointermove", alMoverGesto, true);
    window.addEventListener("pointerup", terminarGesto, true);
    window.addEventListener("pointercancel", terminarGesto, true);
    return () => {
      offBack();
      window.removeEventListener("pointerdown", iniciarCierre, true);
      window.removeEventListener("pointermove", alMoverGesto, true);
      window.removeEventListener("pointerup", terminarGesto, true);
      window.removeEventListener("pointercancel", terminarGesto, true);
    };
  });

  // Open gesture. No overlay and no `setPointerCapture`: capturing on
  // pointerdown is what used to eat the taps of the leftmost control.
  //
  // It listens to TOUCH events, not pointer events: the WebView cancels a
  // pointer stream with `pointercancel` as soon as it decides the drag is a
  // page scroll, so the drawer never opened. A non-passive `touchmove` lets us
  // claim only the horizontal drag (`preventDefault`) while a plain tap keeps
  // firing its `click` normally.
  $effect(() => {
    if (abierto) return;
    window.addEventListener("touchstart", iniciarApertura, { capture: true, passive: true });
    window.addEventListener("touchmove", moverApertura, { capture: true, passive: false });
    window.addEventListener("touchend", terminarApertura, { capture: true, passive: true });
    window.addEventListener("touchcancel", terminarApertura, { capture: true, passive: true });
    return () => {
      window.removeEventListener("touchstart", iniciarApertura, { capture: true });
      window.removeEventListener("touchmove", moverApertura, { capture: true });
      window.removeEventListener("touchend", terminarApertura, { capture: true });
      window.removeEventListener("touchcancel", terminarApertura, { capture: true });
    };
  });

  function targetProtegido(target: EventTarget | null): boolean {
    return target instanceof Element
      && !!target.closest('[role="dialog"], .modal-overlay, input, textarea, select, [contenteditable="true"]');
  }

  function iniciarApertura(event: TouchEvent) {
    if (abierto || targetProtegido(event.target)) return;
    const touch = event.changedTouches[0];
    if (!touch || touch.clientX > BORDE_PX) return;
    inicioGesto = { id: touch.identifier, x: touch.clientX, y: touch.clientY, cerrar: false };
  }

  function moverApertura(event: TouchEvent) {
    if (!inicioGesto || inicioGesto.cerrar) return;
    const touch = Array.from(event.changedTouches).find((t) => t.identifier === inicioGesto!.id);
    if (!touch) return;
    const dx = touch.clientX - inicioGesto.x;
    const dy = touch.clientY - inicioGesto.y;
    if (Math.abs(dy) > Math.abs(dx)) {
      inicioGesto = null;
      return;
    }
    if (dx < 8) return;
    // Horizontal intent confirmed: take the gesture away from the scroller.
    if (event.cancelable) event.preventDefault();
    if (dx >= 54) {
      inicioGesto = null;
      onAbrir();
    }
  }

  function terminarApertura(event: TouchEvent) {
    if (!inicioGesto || inicioGesto.cerrar) return;
    if (Array.from(event.changedTouches).some((t) => t.identifier === inicioGesto!.id)) {
      inicioGesto = null;
    }
  }

  function iniciarCierre(event: PointerEvent) {
    if (event.pointerType !== "touch" || !panel?.contains(event.target as Node)) return;
    inicioGesto = { id: event.pointerId, x: event.clientX, y: event.clientY, cerrar: true };
  }

  function alMoverGesto(event: PointerEvent) {
    if (!inicioGesto || !inicioGesto.cerrar || inicioGesto.id !== event.pointerId) return;
    const dx = event.clientX - inicioGesto.x;
    const dy = event.clientY - inicioGesto.y;
    if (Math.abs(dy) > Math.abs(dx) * 0.8) {
      inicioGesto = null;
      return;
    }
    if (dx <= -64) {
      inicioGesto = null;
      onCerrar();
    }
  }

  function terminarGesto(event: PointerEvent) {
    if (inicioGesto?.id !== event.pointerId) return;
    inicioGesto = null;
  }
</script>

{#if !abierto}
  <!-- Pure affordance: the gesture is on `window`, so this never blocks a tap. -->
  <div class="android-drawer-edge-swipe" aria-hidden="true"></div>
{/if}

{#if abierto}
  <div class="android-drawer-layer" use:portalToBody>
    <div
      class="android-drawer-backdrop"
      onpointerdown={(event) => { if (event.target === event.currentTarget) onCerrar(); }}
      role="presentation"
    ></div>
    <div
      bind:this={panel}
      class="android-navigation-drawer"
      role="dialog"
      aria-modal="true"
      aria-label={t("sb.principal")}
      tabindex="-1"
    >
      <header class="android-drawer-header">
        <img src={appIcon} alt="" draggable="false" />
        <div class="android-drawer-brand">
          <strong>School Tracker</strong>
          <span>{t("sb.principal")}</span>
        </div>
        <button type="button" class="android-drawer-close" aria-label={t("comun.cerrar")} onclick={onCerrar}>
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 6 12 12M18 6 6 18" /></svg>
        </button>
      </header>

      <section class="android-drawer-drive" aria-label={t("ccards.drive")}>
        <CloudCards ocultarD1 />
      </section>

      <div class="android-drawer-divider"></div>
      <nav class="android-drawer-navigation" aria-label={t("sb.generales")}>
        <h2 class="android-drawer-settings-title">{t("sb.configuracion")}</h2>
        {#each GRUPOS as grupo (grupo.id)}
          <section class="android-drawer-settings-group" aria-label={grupo.label}>
            <h3>{grupo.label}</h3>
            {#each grupo.sections as section (section.id)}
              <button
                type="button"
                class="android-drawer-settings"
                class:android-drawer-settings-active={activeTab === "ajustes" && section.id === currentSection}
                aria-current={activeTab === "ajustes" && section.id === currentSection ? "page" : undefined}
                onclick={() => {
                  onCerrar();
                  onOpenSettingsSection(section.id);
                }}
              >
                <span class="android-drawer-settings-icon">{@html section.iconSvg}</span>
                <span>{section.label}</span>
                <svg class="android-drawer-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg>
              </button>
            {/each}
          </section>
        {/each}
      </nav>
    </div>
  </div>
{/if}

<style>
  .android-drawer-edge-swipe {
    position: fixed;
    z-index: 9999;
    inset: 0 auto 0 0;
    width: 10px;
    /* Decoration only: `pointer-events: none` keeps the leftmost controls
       (mode toggle, first filter) tappable. */
    pointer-events: none;
    -webkit-tap-highlight-color: transparent;
  }
  .android-drawer-edge-swipe::after {
    position: absolute;
    top: 50%;
    left: 3px;
    width: 3px;
    height: 44px;
    border-radius: 0 var(--radius-sm) var(--radius-sm) 0;
    background: var(--primary-color);
    opacity: 0.36;
    content: "";
    pointer-events: none;
    transform: translateY(-50%);
  }
  .android-drawer-layer { position: fixed; z-index: 11000; inset: 0; }
  .android-drawer-backdrop {
    position: absolute;
    inset: 0;
    background: var(--modal-overlay);
    backdrop-filter: blur(2px);
    -webkit-backdrop-filter: blur(2px);
    animation: android-drawer-fade 180ms ease-out;
  }
  .android-navigation-drawer {
    position: absolute;
    top: 0;
    bottom: 0;
    left: 0;
    display: flex;
    flex-direction: column;
    width: min(86vw, 360px);
    max-width: calc(100vw - 48px);
    padding: max(16px, env(safe-area-inset-top, 0px)) 16px max(16px, env(safe-area-inset-bottom, 0px));
    overflow-y: auto;
    border-right: 1px solid var(--border);
    border-radius: 0 var(--radius-lg) var(--radius-lg) 0;
    background: var(--drawer-bg);
    color: var(--text-primary);
    box-shadow: var(--shadow-lg);
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
    animation: android-drawer-enter 220ms cubic-bezier(0.2, 0.8, 0.2, 1);
    touch-action: pan-y;
  }
  .android-drawer-header { display: flex; align-items: center; gap: 12px; min-height: 60px; }
  .android-drawer-header > img { width: 42px; height: 42px; border-radius: var(--radius-sm); }
  .android-drawer-brand { display: flex; flex: 1; flex-direction: column; gap: 3px; min-width: 0; }
  .android-drawer-brand strong { font-size: 0.95rem; font-weight: 650; }
  .android-drawer-brand span { color: var(--text-secondary); font-size: 0.74rem; }
  .android-drawer-close {
    display: grid;
    flex: 0 0 48px;
    width: 48px;
    height: 48px;
    place-items: center;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    cursor: pointer;
  }
  .android-drawer-close:hover { background: var(--bg-hover); color: var(--text-primary); }
  .android-drawer-close svg { width: 22px; height: 22px; }
  .android-drawer-navigation { padding-top: 20px; }
  .android-drawer-settings-title {
    margin: 0 8px 12px;
    color: var(--text-primary);
    font-size: 1.05rem;
    font-weight: 650;
  }
  .android-drawer-settings-group { margin: 0 0 12px; }
  .android-drawer-settings-group h3 {
    margin: 0;
    padding: 10px 10px 5px;
    color: var(--text-secondary);
    font-size: 0.7rem;
    font-weight: 650;
    letter-spacing: 0.04em;
    text-transform: uppercase;
  }
  .android-drawer-settings {
    display: flex;
    align-items: center;
    width: 100%;
    min-height: 48px;
    gap: 12px;
    padding: 6px 10px;
    border: 1px solid transparent;
    border-radius: var(--radius);
    background: transparent;
    color: var(--text-primary);
    font: inherit;
    font-size: 0.86rem;
    font-weight: 550;
    text-align: left;
    cursor: pointer;
  }
  .android-drawer-settings:hover { background: var(--bg-hover); }
  .android-drawer-settings-active { background: var(--primary-light); color: var(--primary-color); }
  .android-drawer-settings-icon { display: flex; flex: 0 0 24px; width: 24px; height: 24px; color: var(--primary-color); }
  .android-drawer-settings-icon :global(svg) { width: 22px; height: 22px; }
  .android-drawer-settings > span:nth-child(2) { flex: 1; }
  .android-drawer-chevron { flex: 0 0 18px; width: 18px; height: 18px; color: var(--text-muted); }
  .android-drawer-divider { height: 1px; margin: 14px 0 2px; background: var(--border); }
  .android-drawer-drive { padding-top: 10px; }
  .android-drawer-drive :global(.cloud-widget) { gap: 0; margin: 0; padding: 0; }
  .android-drawer-drive :global(.cloud-card) { background: var(--bg-secondary); border-color: var(--border); }
  @keyframes android-drawer-fade { from { opacity: 0; } to { opacity: 1; } }
  @keyframes android-drawer-enter { from { transform: translateX(-24px); opacity: 0.7; } to { transform: translateX(0); opacity: 1; } }
  @media (prefers-reduced-motion: reduce) {
    .android-drawer-backdrop,
    .android-navigation-drawer { animation-duration: 1ms; }
  }
</style>
