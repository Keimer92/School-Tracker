<script lang="ts">
  /**
   * AppUpdates — "Actualizaciones" section in Settings.
   *
   * It only *reports* and *triggers*: the state lives in `lib/updates.svelte.ts`
   * and the install surface is the global `UpdatePrompt` modal, so the app has
   * exactly one progress bar and one set of buttons.
   */
  import { onMount } from 'svelte';
  import { t } from '../../../lib/i18n.svelte';
  import { bridge } from '../../../lib/bridge';
  import {
    updates,
    actualizacionSoportada,
    checkUpdates,
    abrirModalActualizacion,
  } from '../../../lib/updates.svelte';
  import SettingsCard from '../SettingsCard.svelte';

  let versionActual = $state('');

  onMount(() => {
    bridge.app.getVersion()
      .then((v) => { versionActual = v ?? ''; })
      .catch(() => { versionActual = ''; });
  });
</script>

<div class="upd-page">
  <SettingsCard
    title={t('upd.titulo')}
    description={t('upd.desc')}
    accent="var(--info)"
    icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 16V4m0 0-4 4m4-4 4 4"/><path d="M4 16v2.5A1.5 1.5 0 0 0 5.5 20h13a1.5 1.5 0 0 0 1.5-1.5V16"/></svg>'
  >
    <div class="upd-fila">
      <span class="upd-lbl">{t('upd.versionActual')}</span>
      <span class="upd-val">{versionActual || '—'}</span>
    </div>

    {#if !actualizacionSoportada}
      <p class="upd-nota">{t('upd.play')}</p>
    {:else}
      <div class="upd-estado">
        {#if updates.comprobando}
          <span class="upd-punto upd-punto-espera" aria-hidden="true"></span>
          <span>{t('upd.comprobando')}</span>
        {:else if updates.disponible && updates.info}
          <span class="upd-punto upd-punto-nueva" aria-hidden="true"></span>
          <span>{t('upd.hayNueva', { version: updates.info.version })}</span>
        {:else if updates.chequeado}
          <span class="upd-punto upd-punto-ok" aria-hidden="true"></span>
          <span>{t('upd.alDia')}</span>
        {:else}
          <span class="upd-punto upd-punto-espera" aria-hidden="true"></span>
          <span>{t('upd.sinComprobar')}</span>
        {/if}
      </div>

      {#if updates.error}
        <p class="upd-error">{t('upd.error', { error: updates.error })}</p>
      {/if}

      <div class="upd-botones">
        <button
          type="button"
          class="btn-mac btn-ghost"
          disabled={updates.comprobando}
          onclick={() => void checkUpdates({ manual: true })}
        >
          {updates.comprobando ? t('upd.comprobando') : t('upd.comprobar')}
        </button>
        {#if updates.disponible && updates.info}
          <button type="button" class="btn-mac btn-primary" onclick={() => abrirModalActualizacion()}>
            {t('upd.verNovedades')}
          </button>
        {/if}
      </div>

      {#if updates.info?.publicado}
        <p class="upd-nota">{t('upd.publicado', { fecha: updates.info.publicado })}</p>
      {/if}
    {/if}
  </SettingsCard>
</div>

<style>
  .upd-page { display: flex; flex-direction: column; gap: 1.25rem; width: 100%; min-width: 0; }

  .upd-fila {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.75rem;
    padding: 0.55rem 0;
    border-bottom: 1px solid var(--border-light);
  }
  .upd-lbl { color: var(--text-secondary); font-size: 0.8rem; }
  .upd-val { color: var(--text-primary); font-size: 0.9rem; font-weight: 700; font-variant-numeric: tabular-nums; }

  .upd-estado {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.7rem 0 0.2rem;
    color: var(--text-primary);
    font-size: 0.82rem;
  }
  .upd-punto { width: 8px; height: 8px; flex: 0 0 8px; border-radius: 50%; }
  .upd-punto-ok { background: var(--success); }
  .upd-punto-nueva { background: var(--primary-color); box-shadow: 0 0 0 3px color-mix(in srgb, var(--primary-color) 20%, transparent); }
  .upd-punto-espera { background: var(--text-muted); }

  .upd-botones { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-top: 0.85rem; }

  .upd-nota { margin: 0.7rem 0 0; color: var(--text-secondary); font-size: 0.75rem; line-height: 1.5; }

  .upd-error {
    margin: 0.7rem 0 0;
    padding: 0.5rem 0.65rem;
    border: 1px solid color-mix(in srgb, var(--danger) 40%, transparent);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--danger) 12%, transparent);
    color: var(--danger);
    font-size: 0.78rem;
  }
</style>
