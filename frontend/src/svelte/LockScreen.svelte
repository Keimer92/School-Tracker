<script lang="ts">
  import { portalToBody } from '../lib/portalToBody';
  import { registerBackHandler } from '../lib/androidBack';
  import { appLock } from '../lib/appLock.svelte';
  import { bridge } from '../lib/bridge';
  import { t } from '../lib/i18n.svelte';

  let pin = $state('');
  let pattern = $state<number[]>([]);
  let dragging = $state(false);
  let error = $state('');
  let busy = $state(false);
  let lockout = $state(appLock.lockoutSeconds);

  $effect(() => {
    lockout = appLock.lockoutSeconds;
    if (lockout <= 0) return;
    const id = setInterval(() => {
      if (lockout > 0) lockout--;
      else clearInterval(id);
    }, 1000);
    return () => clearInterval(id);
  });

  $effect(() => {
    const dispose = registerBackHandler(() => true);
    return () => dispose();
  });

  async function submitPin() {
    if (pin.length < 4 || busy || lockout > 0) return;
    busy = true; error = '';
    const r = await appLock.unlock(pin);
    busy = false;
    if (r.ok) { pin = ''; }
    else {
      error = t('applock.error', { n: r.attemptsLeft });
      void bridge.emit('show-toast', { message: error, type: 'error' });
      pin = '';
      appLock.lockoutSeconds = r.lockoutSeconds;
    }
  }

  function pressDigit(d: string) {
    if (busy || lockout > 0) return;
    if (pin.length >= 6) return;
    pin += d;
    if (pin.length === 4 && appLock.type === 'pin') void submitPin();
  }

  function backspace() { if (!busy) pin = pin.slice(0, -1); }

  // Pattern
  function dotIndex(e: PointerEvent): number {
    const target = e.target as HTMLElement;
    const i = target?.dataset?.idx;
    return i != null ? Number(i) : -1;
  }
  function startPattern(e: PointerEvent) {
    if (busy || lockout > 0) return;
    const i = dotIndex(e);
    if (i < 0) return;
    dragging = true;
    pattern = [i];
    (e.target as HTMLElement).setPointerCapture?.(e.pointerId);
  }
  function movePattern(e: PointerEvent) {
    if (!dragging) return;
    const el = document.elementFromPoint(e.clientX, e.clientY) as HTMLElement | null;
    const idx = el?.dataset?.idx;
    if (idx == null) return;
    const n = Number(idx);
    if (!pattern.includes(n)) pattern = [...pattern, n];
  }
  async function endPattern() {
    if (!dragging) return;
    dragging = false;
    if (pattern.length < 4) { pattern = []; error = t('applock.patternMin'); return; }
    const secret = pattern.join('');
    busy = true; error = '';
    const r = await appLock.unlock(secret);
    busy = false;
    if (r.ok) { pattern = []; }
    else {
      error = t('applock.error', { n: r.attemptsLeft });
      void bridge.emit('show-toast', { message: error, type: 'error' });
      pattern = [];
      appLock.lockoutSeconds = r.lockoutSeconds;
    }
  }
</script>

<div use:portalToBody class="lock-overlay" role="dialog" aria-modal="true" aria-label={t('applock.titulo')}>
  <div class="lock-card">
    <div class="lock-icon">
      <svg viewBox="0 0 24 24" width="34" height="34" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/></svg>
    </div>
    <h2 class="lock-title">{t('applock.titulo')}</h2>
    <p class="lock-sub">{t('applock.sub')}</p>

    {#if appLock.type === 'pin'}
      <div class="lock-dots">
        {#each Array(4) as _, i}
          <span class="dot" class:filled={i < pin.length}></span>
        {/each}
      </div>
      <div class="keypad">
        {#each ['1','2','3','4','5','6','7','8','9','','0','⌫'] as k}
          {#if k === ''}
            <span></span>
          {:else if k === '⌫'}
            <button type="button" class="key" onclick={backspace} aria-label="borrar">⌫</button>
          {:else}
            <button type="button" class="key" onclick={() => pressDigit(k)}>{k}</button>
          {/if}
        {/each}
      </div>
    {:else}
      <div class="pattern-grid" onpointerup={endPattern} onpointerleave={endPattern}>
        {#each Array(9) as _, i}
          <button
            type="button"
            class="pdot"
            class:active={pattern.includes(i)}
            data-idx={i}
            onpointerdown={startPattern}
            onpointermove={movePattern}
            aria-label={`punto ${i + 1}`}
          ></button>
        {/each}
      </div>
      <svg class="pattern-line" viewBox="0 0 300 300" aria-hidden="true">
        {#if pattern.length > 1}
          <polyline points={pattern.map(i => `${(i%3)*100+50},${Math.floor(i/3)*100+50}`).join(' ')} fill="none" stroke="var(--primary-color)" stroke-width="4" stroke-linecap="round" stroke-linejoin="round" />
        {/if}
      </svg>
    {/if}

    {#if lockout > 0}
      <p class="lock-error">{t('applock.lockout', { n: lockout })}</p>
    {:else if error}
      <p class="lock-error">{error}</p>
    {/if}
  </div>
</div>

<style>
  .lock-overlay {
    position: fixed; inset: 0; z-index: 200000;
    display: flex; align-items: center; justify-content: center;
    background: rgba(0,0,0,0.7); backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
  }
  .lock-card {
    width: min(360px, 92vw); padding: 28px 22px; border-radius: var(--radius-lg);
    background: var(--bg-elevated); border: 1px solid var(--border); box-shadow: var(--shadow-lg);
    text-align: center; font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', sans-serif;
  }
  .lock-icon { color: var(--primary-color); margin-bottom: 8px; }
  .lock-title { margin: 0 0 4px; font-size: 1.25rem; font-weight: 700; color: var(--text-primary); }
  .lock-sub { margin: 0 0 18px; font-size: 0.85rem; color: var(--text-secondary); }
  .lock-dots { display: flex; justify-content: center; gap: 14px; margin-bottom: 18px; }
  .lock-dots .dot { width: 12px; height: 12px; border-radius: 50%; border: 2px solid var(--border); background: transparent; transition: background .12s; }
  .lock-dots .dot.filled { background: var(--primary-color); border-color: var(--primary-color); }
  .keypad { display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; max-width: 260px; margin: 0 auto; }
  .key { height: 56px; border-radius: var(--radius); border: 1px solid var(--border); background: var(--bg-tertiary); color: var(--text-primary); font-size: 1.4rem; font-weight: 600; cursor: pointer; }
  .key:active { transform: scale(0.94); }
  .pattern-grid { position: relative; width: 240px; height: 240px; margin: 0 auto 12px; display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; touch-action: none; }
  .pdot { width: 100%; aspect-ratio: 1; border-radius: 50%; border: 2px solid var(--border); background: var(--bg-tertiary); cursor: pointer; transition: background .12s, border-color .12s; }
  .pdot.active { background: var(--primary-color); border-color: var(--primary-color); }
  .pattern-line { position: absolute; inset: 0; pointer-events: none; }
  .lock-error { margin-top: 12px; color: var(--danger); font-size: 0.85rem; }
</style>
