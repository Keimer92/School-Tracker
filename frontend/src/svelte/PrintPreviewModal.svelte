<script lang="ts">
  import { portalToBody } from '../lib/portalToBody';
  import { t } from '../lib/i18n.svelte';

  /** HTML completo (<!DOCTYPE html>...) a previsualizar. `null` oculta el modal. */
  let { html, title = '', onClose }: {
    html: string | null;
    title?: string;
    onClose: () => void;
  } = $props();

  let zoom = $state(1);

  // Reset del zoom cada vez que se abre un documento nuevo.
  $effect(() => {
    if (html) zoom = 1;
  });

  function imprimir() {
    const iframe = document.querySelector('iframe[srcdoc]') as HTMLIFrameElement | null;
    if (iframe?.contentWindow) iframe.contentWindow.print();
  }

  function ajustarZoom(delta: number) {
    zoom = Math.min(2, Math.max(0.5, +(zoom + delta).toFixed(2)));
  }
</script>

{#if html}
  <div class="modal-overlay" use:portalToBody onpointerdown={(e) => { if (e.target === e.currentTarget) onClose(); }} role="presentation">
    <div class="modal-content" style="max-width:900px;width:100%;height:90vh;display:flex;flex-direction:column;overflow:hidden">
      <div style="padding:15px 20px;border-bottom:1px solid var(--border);display:flex;justify-content:space-between;align-items:center;background-color:var(--bg-tertiary);gap:10px;flex-wrap:wrap">
        <span style="font-size:16px;font-weight:600;color:var(--text-primary)">{title || t('inf.print.titulo')}</span>
        <div style="display:flex;gap:8px;align-items:center;flex-wrap:wrap">
          <button onclick={() => ajustarZoom(-0.1)} style="padding:6px 10px;background-color:var(--bg-tertiary);color:var(--text-primary);border:1px solid var(--border);border-radius:var(--radius-sm);cursor:pointer;font-weight:600">-</button>
          <span style="min-width:52px;text-align:center;font-size:0.85rem;color:var(--text-secondary)">{Math.round(zoom * 100)}%</span>
          <button onclick={() => ajustarZoom(0.1)} style="padding:6px 10px;background-color:var(--bg-tertiary);color:var(--text-primary);border:1px solid var(--border);border-radius:var(--radius-sm);cursor:pointer;font-weight:600">+</button>
          <button onclick={() => zoom = 1} style="padding:6px 10px;background-color:var(--bg-tertiary);color:var(--text-primary);border:1px solid var(--border);border-radius:var(--radius-sm);cursor:pointer;font-weight:600">100%</button>
          <button onclick={imprimir}
            style="padding:8px 16px;background-color:var(--primary-color);color:#fff;border:none;border-radius:var(--radius-sm);cursor:pointer;font-weight:600">{t('inf.print.imprimir')}</button>
          <button onclick={onClose} style="padding:8px 16px;background-color:var(--bg-tertiary);border:1px solid var(--border);color:var(--text-primary);border-radius:var(--radius-sm);cursor:pointer;font-weight:600">{t('comun.cerrar')}</button>
        </div>
      </div>
      <div style="flex:1;overflow:auto;display:flex;justify-content:center;padding:12px;background:var(--bg-tertiary)">
        <iframe srcdoc={html} style="width:100%;height:100%;border:none;transform:scale({zoom});transform-origin:top center" title="Print Preview" />
      </div>
    </div>
  </div>
{/if}
