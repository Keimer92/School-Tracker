<script lang="ts">
  import { registerBackHandler } from "../lib/androidBack";
  import { portalToBody } from "../lib/portalToBody";
  import { t } from "../lib/i18n.svelte";
  import CloudCards from "./CloudCards.svelte";
  import appIcon from "../assets/app-icon.png";

  type Tab = "dashboard" | "asistencia" | "notas" | "estudiantes" | "ajustes";

  let {
    abierto,
    activeTab,
    onAbrir,
    onCerrar,
    onTabChange,
  }: {
    abierto: boolean;
    activeTab: Tab;
    onAbrir: () => void;
    onCerrar: () => void;
    onTabChange: (tab: Tab) => void;
  } = $props();

  let panel: HTMLElement | null = $state(null);
  let inicioGesto: { id: number; x: number; y: number; cerrar: boolean; capturador?: HTMLElement } | null = null;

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

  function targetProtegido(target: EventTarget | null): boolean {
    return target instanceof Element
      && !!target.closest('[role="dialog"], .modal-overlay, input, textarea, select, [contenteditable="true"]');
  }

  function iniciarApertura(event: PointerEvent) {
    if (event.pointerType !== "touch") return;
    if (abierto || targetProtegido(event.target)) return;
    const capturador = event.currentTarget as HTMLElement;
    capturador.setPointerCapture(event.pointerId);
    inicioGesto = { id: event.pointerId, x: event.clientX, y: event.clientY, cerrar: false, capturador };
  }

  function iniciarCierre(event: PointerEvent) {
    if (event.pointerType !== "touch" || !panel?.contains(event.target as Node)) return;
    inicioGesto = { id: event.pointerId, x: event.clientX, y: event.clientY, cerrar: true };
  }

  function alMoverGesto(event: PointerEvent) {
    if (!inicioGesto || inicioGesto.id !== event.pointerId) return;
    const dx = event.clientX - inicioGesto.x;
    const dy = event.clientY - inicioGesto.y;
    if (Math.abs(dy) > Math.abs(dx) * 0.8) {
      inicioGesto = null;
      return;
    }
    if (!inicioGesto.cerrar && dx >= 54) {
      inicioGesto = null;
      onAbrir();
    } else if (inicioGesto.cerrar && dx <= -64) {
      inicioGesto = null;
      onCerrar();
    }
  }

  function terminarGesto(event: PointerEvent) {
    if (inicioGesto?.id !== event.pointerId) return;
    if (inicioGesto.capturador?.hasPointerCapture(event.pointerId)) {
      inicioGesto.capturador.releasePointerCapture(event.pointerId);
    }
    inicioGesto = null;
  }
</script>

{#if !abierto}
  <div
    class="android-drawer-edge-swipe"
    aria-hidden="true"
    onpointerdown={iniciarApertura}
    onpointermove={alMoverGesto}
    onpointerup={terminarGesto}
    onpointercancel={terminarGesto}
  ></div>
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

      <nav class="android-drawer-navigation" aria-label={t("sb.generales")}>
        <button
          type="button"
          class="android-drawer-settings"
          class:android-drawer-settings-active={activeTab === "ajustes"}
          aria-current={activeTab === "ajustes" ? "page" : undefined}
          onclick={() => onTabChange("ajustes")}
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3.1" /><path d="M19.2 14.6a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-1.7-.3 1.5 1.5 0 0 0-.9 1.4v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-1-1.4 1.5 1.5 0 0 0-1.7.3l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0 .3-1.7 1.5 1.5 0 0 0-1.4-.9h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.4-1 1.5 1.5 0 0 0-.3-1.7l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 1.7.3h.1a1.5 1.5 0 0 0 .9-1.4v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 .9 1.4 1.5 1.5 0 0 0 1.7-.3l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0-.3 1.7v.1a1.5 1.5 0 0 0 1.4.9h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4.9z" /></svg>
          <span>{t("sb.configuracion")}</span>
          <svg class="android-drawer-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg>
        </button>
      </nav>

      <div class="android-drawer-divider"></div>
      <section class="android-drawer-drive" aria-label={t("ccards.drive")}>
        <CloudCards ocultarD1 />
      </section>
    </div>
  </div>
{/if}

<style>
  .android-drawer-edge-swipe {
    position: fixed;
    z-index: 10001;
    inset: 0 auto 0 0;
    width: 64px;
    background: transparent;
    touch-action: pan-y;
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
  .android-drawer-settings {
    display: flex;
    align-items: center;
    width: 100%;
    min-height: 56px;
    gap: 14px;
    padding: 8px 12px;
    border: 1px solid transparent;
    border-radius: var(--radius);
    background: transparent;
    color: var(--text-primary);
    font: inherit;
    font-size: 0.94rem;
    font-weight: 550;
    text-align: left;
    cursor: pointer;
  }
  .android-drawer-settings:hover { background: var(--bg-hover); }
  .android-drawer-settings-active { background: var(--primary-light); color: var(--primary-color); }
  .android-drawer-settings > svg:first-child { flex: 0 0 24px; width: 24px; height: 24px; }
  .android-drawer-settings span { flex: 1; }
  .android-drawer-chevron { width: 18px; height: 18px; color: var(--text-muted); }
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
