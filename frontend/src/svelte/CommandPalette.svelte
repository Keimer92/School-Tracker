<script lang="ts">
  import { onMount } from 'svelte';
  import { portalToBody } from '../lib/portalToBody';
  import { t } from '../lib/i18n.svelte';

  let { open = false, onClose, onNavigate }: {
    open: boolean;
    onClose: () => void;
    onNavigate: (tab: string) => void;
  } = $props();

  let query = $state('');
  const acciones = [
    { label: 'sb.inicio', tab: 'dashboard', keys: ['inicio', 'dashboard', 'home'] },
    { label: 'sb.asistencia', tab: 'asistencia', keys: ['asistencia', 'attendance'] },
    { label: 'sb.notas', tab: 'notas', keys: ['notas', 'grades'] },
    { label: 'sb.estudiantes', tab: 'estudiantes', keys: ['estudiantes', 'students'] },
    { label: 'sb.configuracion', tab: 'ajustes', keys: ['ajustes', 'config', 'settings'] },
  ];

  const filtradas = $derived(
    query.trim() === ''
      ? acciones
      : acciones.filter(a => a.keys.some(k => k.includes(query.toLowerCase())) || t(a.label as any).toLowerCase().includes(query.toLowerCase()))
  );

  function elegir(tab: string) { onNavigate(tab); onClose(); query = ''; }

  function handleKey(e: KeyboardEvent) {
    if (e.key === 'Escape') { onClose(); query = ''; }
  }
</script>

{#if open}
  <div class="cp-overlay" use:portalToBody onpointerdown={onClose} role="presentation">
    <div class="cp-panel" onpointerdown={(e) => e.stopPropagation()} role="dialog" aria-label="Búsqueda global">
      <input class="cp-input" type="search" placeholder={t('dash.search.placeholder')} bind:value={query} onkeydown={handleKey} autofocus />
      <ul class="cp-list">
        {#each filtradas as a}
          <li>
            <button class="cp-item" onclick={() => elegir(a.tab)} type="button">{t(a.label as any)}</button>
          </li>
        {/each}
        {#if filtradas.length === 0}
          <li class="cp-empty">{t('dash.search.sinResultados')}</li>
        {/if}
      </ul>
    </div>
  </div>
{/if}

<style>
  .cp-overlay { position: fixed; inset: 0; z-index: 99999; background: var(--modal-overlay); backdrop-filter: blur(8px); display: flex; align-items: flex-start; justify-content: center; padding-top: 12vh; }
  .cp-panel { width: 100%; max-width: 520px; background: var(--bg-elevated); border: 1px solid var(--border); border-radius: var(--radius-lg); box-shadow: var(--shadow-lg); overflow: hidden; }
  .cp-input { width: 100%; padding: 0.9rem 1rem; border: none; background: transparent; color: var(--text-primary); font-size: 1rem; outline: none; border-bottom: 1px solid var(--border); }
  .cp-list { list-style: none; margin: 0; padding: 0.4rem; max-height: 320px; overflow-y: auto; }
  .cp-item { width: 100%; text-align: left; padding: 0.6rem 0.75rem; border: none; background: transparent; color: var(--text-primary); border-radius: var(--radius-sm); cursor: pointer; font-size: 0.9rem; }
  .cp-item:hover { background: var(--bg-hover); }
  .cp-empty { padding: 0.8rem; text-align: center; color: var(--text-secondary); font-size: 0.85rem; }
</style>
