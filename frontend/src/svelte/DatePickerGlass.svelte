<script lang="ts">
  import { tick } from 'svelte';
  import { registerBackHandler } from '../lib/androidBack';
  import { t } from '../lib/i18n.svelte';

  /**
   * Calendario glass estilo macOS — reemplaza al <input type="date"> nativo.
   * Uso: <DatePickerGlass bind:value={fecha} invalid={bool} disabled={bool} />
   * value en formato 'YYYY-MM-DD'. Popup con blur, acento de marca (tokens),
   * semana iniciando en lunes, botón Hoy, cierre por fuera/Escape/Back(Android).
   *
   * NO usa `<select>` nativo (Android re-dispacha un click sintético).
   */

  let {
    value = $bindable(''),
    disabled = false,
    invalid = false,
    zIndex = 1200,
    diaHabilitado,
    // Panel expuesto como bindable para que el padre pueda reaccionar a la
    // apertura (p. ej. quitar overflow-x:auto del contenedor y evitar recorte).
    abierto = $bindable(false),
  }: {
    value?: string;
    disabled?: boolean;
    invalid?: boolean;
    zIndex?: number;
    /** Predicado opcional: los días que devuelven false se muestran tachados y no seleccionables. */
    diaHabilitado?: (iso: string) => boolean;
    abierto?: boolean;
  } = $props();

  const habilitado = (iso: string): boolean => (diaHabilitado ? !!diaHabilitado(iso) : true);

  const MESES = ['Enero', 'Febrero', 'Marzo', 'Abril', 'Mayo', 'Junio', 'Julio', 'Agosto', 'Septiembre', 'Octubre', 'Noviembre', 'Diciembre'];
  const DIAS = ['L', 'M', 'X', 'J', 'V', 'S', 'D'];

  let abrirAbajo = $state(true);
  let alinearDerecha = $state(false);
  let verAno = $state(new Date().getFullYear());
  let verMes = $state(new Date().getMonth()); // 0-based
  let rootEl: HTMLElement | null = $state(null);
  let panelEl: HTMLElement | null = $state(null);

  const pad = (n: number) => String(n).padStart(2, '0');
  const hoyIso = () => {
    const h = new Date();
    return `${h.getFullYear()}-${pad(h.getMonth() + 1)}-${pad(h.getDate())}`;
  };

  function abrir() {
    if (disabled) return;
    const base = value || hoyIso();
    verAno = parseInt(base.slice(0, 4), 10);
    verMes = parseInt(base.slice(5, 7), 10) - 1;
    // Voltear hacia arriba si no hay espacio suficiente debajo,
    // y anclar a la derecha si el panel desbordaría el viewport.
    try {
      const r = rootEl!.getBoundingClientRect();
      const espacioAbajo = window.innerHeight - r.bottom;
      abrirAbajo = espacioAbajo >= 340 || espacioAbajo > r.top;
      const anchoPanel = Math.min(300, window.innerWidth - 24);
      alinearDerecha = r.left + anchoPanel > window.innerWidth - 8;
    } catch { abrirAbajo = true; }
    abierto = true;
    tick().then(() => panelEl?.focus());
  }

  function cerrar() {
    abierto = false;
  }

  function seleccionar(iso: string) {
    value = iso;
    cerrar();
  }

  function irHoy() {
    value = hoyIso();
    verAno = parseInt(value.slice(0, 4), 10);
    verMes = parseInt(value.slice(5, 7), 10) - 1;
    cerrar();
  }

  function mesDelta(d: number) {
    let m = verMes + d;
    let a = verAno;
    if (m < 0) { m = 11; a--; }
    if (m > 11) { m = 0; a++; }
    verAno = a; verMes = m;
  }
  function anoDelta(d: number) { verAno += d; }

  // Cuadrícula del mes (semana inicia lunes). leading/trailing = celdas vacías.
  let celdas = $derived.by(() => {
    const primero = new Date(verAno, verMes, 1);
    const startDow = (primero.getDay() + 6) % 7;
    const diasEnMes = new Date(verAno, verMes + 1, 0).getDate();
    const out: { iso: string; dia: number }[] = [];
    for (let i = 0; i < startDow; i++) out.push({ iso: '', dia: 0 });
    for (let d = 1; d <= diasEnMes; d++) {
      out.push({ iso: `${verAno}-${pad(verMes + 1)}-${pad(d)}`, dia: d });
    }
    while (out.length % 7 !== 0) out.push({ iso: '', dia: 0 });
    return out;
  });

  let hoyStr = $derived(hoyIso());
  let displayTxt = $derived.by(() => {
    if (!value || value.length < 10) return '--/--/----';
    return `${value.slice(8, 10)}/${value.slice(5, 7)}/${value.slice(0, 4)}`;
  });

  // Cierre por clic/touch fuera del componente
  $effect(() => {
    if (!abierto) return;
    const fuera = (e: Event) => {
      if (rootEl && !rootEl.contains(e.target as Node)) cerrar();
    };
    document.addEventListener('pointerdown', fuera, true);
    return () => document.removeEventListener('pointerdown', fuera, true);
  });

  // Android Back: cerrar el calendario primero
  $effect(() => {
    if (!abierto) return;
    return registerBackHandler(() => { cerrar(); return true; });
  });

  function onPanelKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') { e.preventDefault(); cerrar(); }
  }
</script>

<div class="dg-root" bind:this={rootEl}>
  <button
    type="button"
    class="dg-trigger"
    class:invalid
    disabled={disabled}
    onclick={() => (abierto ? cerrar() : abrir())}
    title={displayTxt}
  >
    <span class="dg-txt">{displayTxt}</span>
    <svg class="dg-cal-ico" width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
      <rect x="3" y="4" width="18" height="18" rx="2"/>
      <line x1="16" y1="2" x2="16" y2="6"/><line x1="8" y1="2" x2="8" y2="6"/>
      <line x1="3" y1="10" x2="21" y2="10"/>
      <circle cx="12" cy="16" r="1.4" fill="currentColor" stroke="none"/>
    </svg>
    <svg class="dg-caret" width="10" height="10" viewBox="0 0 10 10" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <polyline points="2 4 5 7 8 4"/>
    </svg>
  </button>

  {#if abierto}
    <div
      class="dg-panel"
      class:arriba={!abrirAbajo}
      class:der={alinearDerecha}
      style="z-index:{zIndex}"
      bind:this={panelEl}
      tabindex="-1"
      onkeydown={onPanelKeydown}
    >
      <div class="dg-nav">
        <button class="dg-nav-btn" onclick={() => anoDelta(-1)} title={t('dpg.anioAnterior')} type="button" aria-label={t('dpg.anioAnterior')}>
          <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline points="10,3 5,8 10,13"/><line x1="5" y1="8" x2="14" y2="8"/>
          </svg>
        </button>
        <button class="dg-nav-btn" onclick={() => mesDelta(-1)} title={t('dpg.mesAnterior')} type="button" aria-label={t('dpg.mesAnterior')}>
          <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline points="10,3 5,8 10,13"/>
          </svg>
        </button>
        <span class="dg-mes">{MESES[verMes]} {verAno}</span>
        <button class="dg-nav-btn" onclick={() => mesDelta(1)} title={t('dpg.mesSiguiente')} type="button" aria-label={t('dpg.mesSiguiente')}>
          <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline points="6,3 11,8 6,13"/>
          </svg>
        </button>
        <button class="dg-nav-btn" onclick={() => anoDelta(1)} title={t('dpg.anioSiguiente')} type="button" aria-label={t('dpg.anioSiguiente')}>
          <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline points="6,3 11,8 6,13"/><line x1="2" y1="8" x2="11" y2="8"/>
          </svg>
        </button>
      </div>

      <div class="dg-dias-head">
        {#each DIAS as d}<span class="dg-dow">{d}</span>{/each}
      </div>

      <div class="dg-grid">
        {#each celdas as c}
          {@const esHoy = c.iso === hoyStr}
          {@const esSel = c.iso !== '' && c.iso === value}
          {#if c.iso === ''}
            <span class="dg-vacio"></span>
          {:else}
            <button
              type="button"
              class="dg-dia"
              class:hoy={esHoy}
              class:sel={esSel}
              class:deshab={!habilitado(c.iso)}
              disabled={!habilitado(c.iso)}
              title={habilitado(c.iso) ? undefined : t('dpg.sinClases')}
              onclick={() => habilitado(c.iso) && seleccionar(c.iso)}
            >{c.dia}</button>
          {/if}
        {/each}
      </div>

      <div class="dg-foot">
        <button class="dg-hoy" onclick={irHoy} disabled={!habilitado(hoyIso())} type="button">
          <svg width="10" height="10" viewBox="0 0 10 10" fill="currentColor" aria-hidden="true">
            <circle cx="5" cy="5" r="4"/>
          </svg>
          <span>{t('cloud.hoy')}</span>
        </button>
      </div>
    </div>
  {/if}
</div>

<style>
  .dg-root {
    position: relative;
    width: 100%;
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
  }

  .dg-trigger {
    width: 100%;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.6rem 0.75rem;
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.85rem;
    cursor: pointer;
    outline: none;
    transition: border-color 0.2s ease, box-shadow 0.2s ease, background 0.2s ease;
  }
  .dg-trigger:hover:not(:disabled) { border-color: var(--border-hover); }
  .dg-trigger:focus-visible {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
  .dg-trigger.invalid { border-color: #ff3b30; }
  .dg-trigger.invalid .dg-txt,
  .dg-trigger.invalid .dg-cal-ico { color: #ff3b30; }
  .dg-trigger:disabled { opacity: 0.5; cursor: not-allowed; }

  .dg-txt { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; text-align: left; }
  .dg-cal-ico { color: var(--primary-color); flex-shrink: 0; }
  .dg-caret { color: var(--text-muted); flex-shrink: 0; }

  .dg-panel {
    position: absolute;
    top: calc(100% + 6px);
    left: 0;
    width: min(300px, calc(100vw - 24px));
    box-sizing: border-box;
    padding: 0.75rem;
    border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    backdrop-filter: saturate(180%) blur(24px);
    -webkit-backdrop-filter: saturate(180%) blur(24px);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
    outline: none;
    animation: dg-in 0.18s cubic-bezier(0.34, 1.3, 0.64, 1);
  }
  .dg-panel.arriba { top: auto; bottom: calc(100% + 6px); animation-name: dg-in-up; }
  .dg-panel.der { left: auto; right: 0; }
  @keyframes dg-in { from { opacity: 0; transform: translateY(-6px); } to { opacity: 1; transform: none; } }
  @keyframes dg-in-up { from { opacity: 0; transform: translateY(6px); } to { opacity: 1; transform: none; } }

  .dg-nav {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 0.5rem;
  }
  .dg-mes {
    font-weight: 600;
    font-size: 0.82rem;
    letter-spacing: -0.01em;
    color: var(--text-primary);
  }
  .dg-nav-btn {
    width: 26px;
    height: 26px;
    padding: 0;
    border-radius: var(--radius-sm);
    border: 1px solid transparent;
    background: transparent;
    color: var(--text-secondary);
    cursor: pointer;
    transition: background 0.15s ease, color 0.15s ease;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .dg-nav-btn:hover { background: var(--bg-hover); color: var(--text-primary); }

  .dg-dias-head {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 2px;
    width: 100%;
    margin-bottom: 2px;
  }
  .dg-dow {
    text-align: center;
    font-size: 0.58rem;
    font-weight: 600;
    letter-spacing: 0.04em;
    color: var(--text-muted);
    padding: 2px 0;
  }

  .dg-grid {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 2px;
    width: 100%;
  }
  .dg-vacio { visibility: hidden; }

  .dg-dia {
    width: 100%;
    margin: 0;
    padding: 0;
    box-sizing: border-box;
    display: flex;
    align-items: center;
    justify-content: center;
    line-height: 1;
    aspect-ratio: 1 / 0.92;
    border-radius: var(--radius-sm);
    border: none;
    background: transparent;
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.74rem;
    font-weight: 500;
    cursor: pointer;
    transition: background 0.14s ease, color 0.14s ease, box-shadow 0.14s ease;
    -webkit-tap-highlight-color: transparent;
  }
  .dg-dia:hover:not(:disabled) {
    background: var(--primary-light);
    color: var(--text-bright);
  }

  .dg-dia.hoy {
    box-shadow: inset 0 0 0 1.5px var(--primary-color);
    color: var(--primary-color);
    font-weight: 600;
  }
  .dg-dia.hoy:hover:not(:disabled) {
    color: var(--text-bright);
  }

  .dg-dia.sel {
    background: var(--primary-color);
    color: #fff;
    font-weight: 600;
    box-shadow: 0 2px 10px var(--primary-light);
  }
  .dg-dia.sel.hoy { box-shadow: inset 0 0 0 1.5px var(--bg-elevated); }

  .dg-dia.deshab {
    color: var(--text-muted);
    text-decoration: line-through;
    cursor: not-allowed;
  }
  .dg-dia.deshab:hover {
    background: transparent;
    color: var(--text-muted);
    box-shadow: none;
  }

  .dg-foot {
    display: flex;
    justify-content: center;
    margin-top: 0.55rem;
    padding-top: 0.5rem;
    border-top: 1px solid var(--border-light);
  }
  .dg-hoy {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    background: transparent;
    border: none;
    cursor: pointer;
    font-family: inherit;
    font-size: 0.72rem;
    font-weight: 600;
    letter-spacing: 0.02em;
    color: var(--primary-color);
    transition: opacity 0.15s ease;
  }
  .dg-hoy:hover { opacity: 0.8; }
</style>
