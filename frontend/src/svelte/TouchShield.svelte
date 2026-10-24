<script lang="ts">
  import { portalToBody } from '../lib/portalToBody';
  import { registerBackHandler } from '../lib/androidBack';
  import { touchShield } from '../lib/touchShield.svelte';
  import { t } from '../lib/i18n.svelte';

  let track = $state<HTMLElement | null>(null);
  let knob = $state<HTMLElement | null>(null);
  let dragging = $state(false);
  let progress = $state(0); // 0..1
  let startX = 0;
  let trackWidth = 0;

  $effect(() => {
    const dispose = registerBackHandler(() => true);
    return () => dispose();
  });

  function start(e: PointerEvent) {
    dragging = true;
    startX = e.clientX;
    trackWidth = track?.clientWidth ?? 0;
    knob?.setPointerCapture?.(e.pointerId);
  }
  function move(e: PointerEvent) {
    if (!dragging || !track) return;
    const dx = e.clientX - startX;
    const max = Math.max(1, trackWidth - 56);
    progress = Math.min(1, Math.max(0, dx / max));
  }
  function end() {
    if (!dragging) return;
    dragging = false;
    if (progress >= 0.9) {
      touchShield.deactivate();
      progress = 0;
    } else {
      progress = 0;
    }
  }
</script>

{#if touchShield.active}
  <div use:portalToBody class="shield-overlay" role="dialog" aria-modal="true" aria-label={t('shield.titulo')}>
    <div class="shield-body">
      <svg class="shield-icon" viewBox="0 0 24 24" width="64" height="64" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M12 3l8 3v6c0 5-3.5 8.5-8 9-4.5-.5-8-4-8-9V6l8-3z"/>
        <path d="M9 12l2 2 4-4"/>
      </svg>
      <h2 class="shield-title">{t('shield.titulo')}</h2>
      <p class="shield-sub">{t('shield.sub')}</p>
    </div>
    <div class="shield-track" bind:this={track} onpointerdown={start} onpointermove={move} onpointerup={end} onpointercancel={end}>
      <div class="shield-fill" style="width: {progress * 100}%;"></div>
      <div class="shield-knob" style="transform: translateX({progress * ( (track?.clientWidth ?? 280) - 56)}px);">
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m9 6 6 6-6 6"/></svg>
      </div>
      <span class="shield-label">{t('shield.deslizar')}</span>
    </div>
  </div>
{/if}

<style>
  .shield-overlay {
    position: fixed; inset: 0; z-index: 200001;
    display: flex; flex-direction: column; align-items: center; justify-content: space-between;
    padding: 64px 24px 48px; background: rgba(0,0,0,0.6); backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    color: #fff;
  }
  .shield-body { text-align: center; }
  .shield-icon { color: #fff; opacity: 0.9; }
  .shield-title { margin: 12px 0 4px; font-size: 1.3rem; font-weight: 700; }
  .shield-sub { margin: 0; font-size: 0.9rem; opacity: 0.8; }
  .shield-track {
    position: relative; width: min(320px, 90vw); height: 56px; border-radius: 999px;
    background: rgba(255,255,255,0.15); border: 1px solid rgba(255,255,255,0.25);
    overflow: hidden; touch-action: none; user-select: none;
  }
  .shield-fill { position: absolute; inset: 0 auto 0 0; background: rgba(255,255,255,0.25); transition: width .05s; }
  .shield-knob {
    position: absolute; top: 4px; left: 4px; width: 48px; height: 48px; border-radius: 50%;
    background: #fff; color: #000; display: flex; align-items: center; justify-content: center;
    box-shadow: 0 2px 8px rgba(0,0,0,0.3); cursor: grab;
  }
  .shield-label {
    position: absolute; inset: 0; display: flex; align-items: center; justify-content: center;
    font-size: 0.85rem; font-weight: 600; pointer-events: none; opacity: 0.9;
  }
</style>
