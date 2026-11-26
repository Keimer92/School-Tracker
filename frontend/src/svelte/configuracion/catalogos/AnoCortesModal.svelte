<script lang="ts">
  /**
   * Default grading period of one school year.
   *
   * The four system `corte_evaluativo` rows are always available in every
   * year; this modal only chooses which one the Notas/Evaluaciones selectors
   * preselect. The choice is stored by name in `app_settings`, so it travels
   * with the D1 sync with no schema change. Deliberately independent from the
   * global GradoConfigModal: that one edits unrelated catalog relations and
   * must not become a dependency here.
   */
  import { bridge } from "../../../lib/bridge";
  import { onDataChange } from "../../../lib/autoSync";
  import { t } from "../../../lib/i18n.svelte";
  import ModalBase from "../../modales/ModalBase.svelte";

  interface Ano { id: number; nombre: string }
  interface Corte { id: number; nombre: string; activo?: boolean }

  let { ano = null, onClose }: { ano?: Ano | null; onClose?: () => void } = $props();

  let todosCortes = $state<Corte[]>([]);
  let seleccion = $state("");
  let original = $state("");
  let saving = $state(false);
  let cargando = $state(false);

  let dirty = $derived(ano !== null && seleccion !== original);

  $effect(() => {
    const a = ano;
    if (!a) return;
    let cancelado = false;
    cargando = true;
    Promise.all([
      bridge.invoke<Corte[]>("get_cortes"),
      bridge.invoke<{ nombre: string; corte: string }[]>("get_corte_default_ano"),
    ])
      .then(([cat, cfg]) => {
        if (cancelado) return;
        todosCortes = cat;
        const guardado = (cfg.find(r => r.nombre.trim() === a.nombre.trim())?.corte || "").trim();
        // No configured default: preselect the active period, else the first.
        const fallback = (cat.find(c => c.activo)?.nombre || cat[0]?.nombre || "").trim();
        seleccion = guardado || fallback;
        original = seleccion;
      })
      .catch(e => console.error("[AnoCortesModal] Could not load the configuration:", e))
      .finally(() => { if (!cancelado) cargando = false; });
    return () => { cancelado = true; };
  });

  function cerrar() {
    if (!dirty) { onClose?.(); return; }
    void bridge.dialog.ask(t('ccm.ask.cerrarMsg'), {
      title: t('ccm.ask.cerrarTitulo'),
      kind: 'warning',
      okLabel: t('ccm.ask.descartar'),
      cancelLabel: t('ccm.ask.seguirEditando'),
    }).then(ok => { if (ok) onClose?.(); });
  }

  async function guardar() {
    if (!ano || !dirty || saving || !seleccion) return;
    saving = true;
    try {
      await bridge.invoke("set_corte_default_ano", { nombre: ano.nombre, corte: seleccion });
      original = seleccion;
      onDataChange("app_settings", { immediate: true });
      await bridge.emit("cortes-ano-updated");
      await bridge.emit("show-toast", { message: t('cfg.anio.cortes.guardado'), type: 'success' });
      onClose?.();
    } catch (e) {
      await bridge.emit("show-toast", { message: t('cfg.anio.cortes.error', { e: String(e) }), type: 'error' });
    } finally {
      saving = false;
    }
  }
</script>

{#if ano}
  <ModalBase
    abierto={true}
    titulo={t('cfg.anio.cortes.titulo')}
    subtitulo={ano.nombre}
    onCerrar={cerrar}
    ancho="480px"
    anchoMaximo="480px"
  >
    <div class="ano-cortes">
      <p class="ano-cortes-desc">{t('cfg.anio.cortes.desc')}</p>

      <div class="ano-cortes-lista" role="radiogroup" aria-label={t('cfg.anio.cortes.titulo')}>
        {#each todosCortes as corte (corte.id)}
          {@const on = seleccion === corte.nombre}
          <button
            type="button"
            class="ano-cortes-fila"
            class:on
            role="radio"
            aria-checked={on}
            onclick={() => (seleccion = corte.nombre)}
            disabled={saving || cargando}
          >
            <span class="ano-cortes-radio" class:on aria-hidden="true"></span>
            <span class="ano-cortes-nombre">{corte.nombre}</span>
          </button>
        {/each}
        {#if !cargando && todosCortes.length === 0}
          <p class="ano-cortes-vacio">{t('cfg.anio.cortes.sinCortes')}</p>
        {/if}
      </div>

      <div class="ano-cortes-acciones">
        <button type="button" class="btn-mac btn-ghost" onclick={cerrar} disabled={saving}>{t('comun.cancelar')}</button>
        <button type="button" class="btn-mac btn-primary" onclick={guardar} disabled={saving || !dirty || !seleccion}>
          {saving ? t('cfg.anio.cortes.guardando') : t('comun.guardar')}
        </button>
      </div>
    </div>
  </ModalBase>
{/if}

<style>
  .ano-cortes { display: flex; flex-direction: column; gap: 0.85rem; }
  .ano-cortes-desc { margin: 0; color: var(--text-secondary); font-size: 0.82rem; line-height: 1.4; }
  .ano-cortes-lista { display: flex; flex-direction: column; gap: 0.35rem; max-height: 300px; overflow-y: auto; }
  .ano-cortes-fila {
    display: flex; align-items: center; gap: 0.65rem; width: 100%;
    padding: 0.55rem 0.7rem; text-align: left; font-family: inherit;
    border: 1px solid var(--border); border-radius: var(--radius-sm);
    background: var(--surface); color: var(--text-primary);
    cursor: pointer; transition: background-color 0.14s ease, border-color 0.14s ease;
  }
  .ano-cortes-fila:hover:not(:disabled) { background: var(--bg-hover, var(--surface)); border-color: var(--primary-color); }
  .ano-cortes-fila.on { border-color: var(--primary-color); }
  .ano-cortes-fila:disabled { opacity: 0.65; cursor: default; }
  .ano-cortes-nombre { flex: 1; min-width: 0; font-size: 0.84rem; font-weight: 500; }
  .ano-cortes-vacio { margin: 0; color: var(--warning); font-size: 0.75rem; }
  .ano-cortes-acciones { display: flex; justify-content: flex-end; gap: 0.5rem; }

  /* Radio indicator: the whole row is the real button. */
  .ano-cortes-radio {
    position: relative; flex: 0 0 18px; width: 18px; height: 18px; border-radius: 50%;
    border: 1.5px solid var(--border); background: transparent;
    transition: border-color 0.14s ease;
  }
  .ano-cortes-radio.on { border-color: var(--primary-color); }
  .ano-cortes-radio.on::after {
    content: ''; position: absolute; inset: 3px; border-radius: 50%;
    background: var(--primary-color);
  }
</style>
