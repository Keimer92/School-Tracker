<script lang="ts">
  /**
   * UpdatePrompt — the in-app surface of the updater.
   *
   * Two pieces:
   *  · a floating pill (bottom-left) that appears only when a newer version
   *    exists and the user has not postponed it;
   *  · the "what's new" modal, opened from the pill or from Settings.
   *
   * The state lives in `lib/updates.svelte.ts`, so the Settings section and
   * this component always agree. Nothing here builds a URL or touches the
   * disk: `descargarYInstalar` drives Go, which verifies the digest and
   * replaces the binary.
   */
  import { onMount } from 'svelte';
  import {
    updates,
    abrirModalActualizacion,
    cerrarModalActualizacion,
    cerrarNovedades,
    ignorarActualizacion,
    posponerActualizacion,
    instalarActualizacion,
  } from '../lib/updates.svelte';
  import { t } from '../lib/i18n.svelte';
  import { bridge } from '../lib/bridge';
  import { esAndroid } from '../lib/platform';
  import ModalBase from './modales/ModalBase.svelte';

  let versionActual = $state('');

  onMount(() => {
    bridge.app.getVersion()
      .then((v) => { versionActual = v ?? ''; })
      .catch(() => { versionActual = ''; });
  });

  const info = $derived(updates.info);
</script>

{#if updates.disponible && info && !updates.pospuesta && !updates.modalAbierto && !updates.novedades}
  <button type="button" class="upd-pill" onclick={() => abrirModalActualizacion()}>
    <span class="upd-pill-ico" aria-hidden="true">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
        <path d="M12 16V4m0 0-4 4m4-4 4 4" /><path d="M4 16v2.5A1.5 1.5 0 0 0 5.5 20h13a1.5 1.5 0 0 0 1.5-1.5V16" />
      </svg>
    </span>
    <span class="upd-pill-txt">{t('upd.pill', { version: info.version })}</span>
  </button>
{/if}

<ModalBase
  abierto={updates.modalAbierto && !!info}
  titulo={t('upd.titulo')}
  subtitulo={info ? `v${info.version}` : ''}
  ancho="560px"
  onCerrar={() => cerrarModalActualizacion()}
>
  {#if info}
    <div class="upd-cuerpo">
      <div class="upd-versiones">
        <div class="upd-ver">
          <span class="upd-ver-lbl">{t('upd.versionActual')}</span>
          <span class="upd-ver-num">{versionActual || '—'}</span>
        </div>
        <span class="upd-flecha" aria-hidden="true">→</span>
        <div class="upd-ver">
          <span class="upd-ver-lbl">{t('upd.versionNueva')}</span>
          <span class="upd-ver-num upd-ver-nueva">{info.version}</span>
        </div>
      </div>

      {#if info.publicado}
        <p class="upd-fecha">{t('upd.publicado', { fecha: info.publicado })}</p>
      {/if}

      {#if info.notas}
        <div class="upd-notas">
          <h4>{t('upd.notas')}</h4>
          <p>{info.notas}</p>
        </div>
      {/if}

      {#if !info.asset}
        <p class="upd-aviso">{t('upd.sinAsset')}</p>
      {/if}

      {#if updates.descargando}
        <div class="upd-progreso">
          <div class="upd-barra" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow={updates.progreso}>
            <span style="width: {updates.progreso}%"></span>
          </div>
          <p class="upd-progreso-txt">
            {t('upd.descargando', { pct: updates.progreso })}
            {#if updates.textoProgreso}<span class="upd-progreso-bytes">{updates.textoProgreso}</span>{/if}
          </p>
          <p class="upd-aviso">
            {esAndroid() ? t('upd.reinicioAndroid') : t('upd.reinicio')}
          </p>
        </div>
      {/if}

      {#if updates.instaladorAbierto}
        <p class="upd-aviso upd-instalador">{t('upd.instaladorAbierto')}</p>
      {/if}

      {#if updates.error}
        <p class="upd-error">
          {updates.error === 'needs_permission' ? t('upd.permisoInstalar') : updates.error}
        </p>
      {/if}

      {#if !updates.descargando}
        <div class="upd-acciones">
          {#if updates.instaladorAbierto}
            <div class="upd-acciones-der">
              <button type="button" class="btn-mac" onclick={() => cerrarModalActualizacion()}>
                {t('upd.cerrar')}
              </button>
            </div>
          {:else}
            <button type="button" class="btn-mac btn-ghost" onclick={() => ignorarActualizacion()}>
              {t('upd.ignorar')}
            </button>
            <div class="upd-acciones-der">
              <button type="button" class="btn-mac" onclick={() => posponerActualizacion()}>
                {t('upd.masTarde')}
              </button>
              {#if info.asset}
                <button type="button" class="btn-mac btn-primary" onclick={() => instalarActualizacion()}>
                  {t('upd.actualizar')}
                </button>
              {/if}
            </div>
          {/if}
        </div>
      {/if}
    </div>
  {/if}
</ModalBase>

<!-- "What's new" after an update: the release notes are stored right before the
     app restarts, so this is the first thing the user sees on the new version. -->
<ModalBase
  abierto={!!updates.novedades}
  titulo={t('upd.novedadesTitulo')}
  subtitulo={updates.novedades ? `v${updates.novedades.version}` : ''}
  ancho="560px"
  onCerrar={() => cerrarNovedades()}
>
  {#if updates.novedades}
    <div class="upd-cuerpo">
      <p class="upd-intro">{t('upd.novedadesIntro', { version: updates.novedades.version })}</p>

      {#if updates.novedades.publicado}
        <p class="upd-fecha">{t('upd.publicado', { fecha: updates.novedades.publicado })}</p>
      {/if}

      {#if updates.novedades.notas}
        <div class="upd-notas">
          <h4>{t('upd.notas')}</h4>
          <p>{updates.novedades.notas}</p>
        </div>
      {/if}

      <div class="upd-acciones">
        <div class="upd-acciones-der">
          <button type="button" class="btn-mac btn-primary" onclick={() => cerrarNovedades()}>
            {t('upd.entendido')}
          </button>
        </div>
      </div>
    </div>
  {/if}
</ModalBase>

<style>
  .upd-pill {
    position: fixed;
    left: calc(18px + env(safe-area-inset-left, 0px));
    bottom: calc(18px + env(safe-area-inset-bottom, 0px));
    z-index: 9000;
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    max-width: min(340px, 86vw);
    padding: 0.5rem 0.85rem 0.5rem 0.6rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow);
    color: var(--text-primary);
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    transition: border-color 0.15s ease, box-shadow 0.15s ease, color 0.15s ease;
  }
  .upd-pill:hover {
    border-color: color-mix(in srgb, var(--primary-color) 55%, var(--border));
    box-shadow: var(--shadow-lg);
  }
  .upd-pill:active { transform: translateY(1px); }
  .upd-pill-ico {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    flex: 0 0 26px;
    border-radius: 50%;
    background: color-mix(in srgb, var(--primary-color) 16%, transparent);
    color: var(--primary-color);
  }
  .upd-pill-ico svg { width: 15px; height: 15px; }
  .upd-pill-txt {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .upd-cuerpo { display: flex; flex-direction: column; gap: 0.9rem; }

  .upd-versiones {
    display: flex;
    align-items: center;
    gap: 0.9rem;
    padding: 0.8rem 0.95rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius);
    background: var(--bg-secondary);
  }
  .upd-ver { display: flex; flex-direction: column; gap: 0.1rem; min-width: 0; }
  .upd-ver-lbl { color: var(--text-secondary); font-size: 0.68rem; text-transform: uppercase; letter-spacing: 0.04em; }
  .upd-ver-num { color: var(--text-primary); font-size: 1rem; font-weight: 700; }
  .upd-ver-nueva { color: var(--primary-color); }
  .upd-flecha { color: var(--text-muted); font-size: 1rem; }

  .upd-fecha { margin: 0; color: var(--text-secondary); font-size: 0.76rem; }
  .upd-intro { margin: 0; color: var(--text-primary); font-size: 0.86rem; line-height: 1.55; }

  .upd-notas h4 {
    margin: 0 0 0.35rem;
    color: var(--text-secondary);
    font-size: 0.7rem;
    font-weight: 700;
    text-transform: uppercase;
    letter-spacing: 0.05em;
  }
  .upd-notas p {
    margin: 0;
    color: var(--text-primary);
    font-size: 0.84rem;
    line-height: 1.55;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .upd-aviso { margin: 0; color: var(--text-secondary); font-size: 0.75rem; }
  .upd-instalador {
    padding: 0.5rem 0.65rem;
    border: 1px solid color-mix(in srgb, var(--success) 40%, transparent);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--success) 12%, transparent);
    color: var(--text-primary);
    font-size: 0.8rem;
  }
  .upd-error {
    margin: 0;
    padding: 0.5rem 0.65rem;
    border: 1px solid color-mix(in srgb, var(--danger) 40%, transparent);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--danger) 12%, transparent);
    color: var(--danger);
    font-size: 0.78rem;
  }

  .upd-progreso { display: flex; flex-direction: column; gap: 0.4rem; }
  .upd-barra {
    height: 6px;
    border-radius: 999px;
    background: color-mix(in srgb, var(--text-primary) 10%, transparent);
    overflow: hidden;
  }
  .upd-barra span {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--primary-color);
    transition: width 0.25s ease;
  }
  .upd-progreso-txt {
    margin: 0;
    display: flex;
    justify-content: space-between;
    gap: 0.5rem;
    color: var(--text-secondary);
    font-size: 0.75rem;
  }
  .upd-progreso-bytes { font-variant-numeric: tabular-nums; }

  .upd-acciones {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.6rem;
    flex-wrap: wrap;
    margin-top: 0.2rem;
  }
  .upd-acciones-der { display: flex; gap: 0.5rem; margin-left: auto; }

  @media (max-width: 520px) {
    .upd-pill { left: 12px; right: 12px; max-width: none; justify-content: center; }
    .upd-acciones-der { width: 100%; }
    .upd-acciones-der .btn-mac { flex: 1 1 auto; }
  }
</style>
