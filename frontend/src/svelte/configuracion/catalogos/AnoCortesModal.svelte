<script lang="ts">
  /**
   * Per-year grading periods.
   *
   * The four system `corte_evaluativo` rows stay untouched: this modal only
   * chooses which of them one school year uses. The choice is stored by name
   * in `app_settings`, so it travels with the D1 sync with no schema change.
   * Deliberately independent from the global GradoConfigModal: that one edits
   * unrelated catalog relations and must not become a dependency here.
   */
  import { bridge } from "../../../lib/bridge";
  import { onDataChange } from "../../../lib/autoSync";
  import { t } from "../../../lib/i18n.svelte";
  import ModalBase from "../../modales/ModalBase.svelte";

  interface Ano { id: number; nombre: string }
  interface Corte { id: number; nombre: string }

  let { ano = null, onClose }: { ano?: Ano | null; onClose?: () => void } = $props();

  let todosCortes = $state<Corte[]>([]);
  let seleccion = $state<string[]>([]);
  let original = $state("");
  let saving = $state(false);
  let cargando = $state(false);

  let dirty = $derived(ano !== null && JSON.stringify(seleccion) !== original);
  let sinCortes = $derived(seleccion.length === 0);

  $effect(() => {
    const a = ano;
    if (!a) return;
    let cancelado = false;
    cargando = true;
    Promise.all([
      bridge.invoke<Corte[]>("get_cortes"),
      bridge.invoke<{ nombre: string; cortes: string[] }[]>("get_cortes_ano_lectivo"),
    ])
      .then(([cat, cfg]) => {
        if (cancelado) return;
        todosCortes = cat;
        const guardado = cfg.find(r => r.nombre.trim() === a.nombre.trim())?.cortes || [];
        seleccion = guardado.length > 0 ? guardado : cat.map(c => c.nombre);
        original = JSON.stringify(seleccion);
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

  function toggle(nombre: string) {
    if (seleccion.includes(nombre)) {
      seleccion = seleccion.filter(n => n !== nombre);
      return;
    }
    // Keep the system catalog order regardless of the order of previous clicks.
    seleccion = todosCortes.filter(c => c.nombre === nombre || seleccion.includes(c.nombre)).map(c => c.nombre);
  }

  async function guardar() {
    if (!ano || !dirty || saving) return;
    if (sinCortes) {
      await bridge.emit("show-toast", { message: t('cfg.anio.cortes.sinCortes'), type: 'warning' });
      return;
    }
    saving = true;
    try {
      await bridge.invoke("set_cortes_ano_lectivo", { nombre: ano.nombre, cortes: seleccion });
      original = JSON.stringify(seleccion);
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

      <div class="ano-cortes-bulk">
        <button type="button" class="btn-mac btn-ghost" onclick={() => seleccion = todosCortes.map(c => c.nombre)} disabled={saving || cargando}>
          {t('cfg.anio.cortes.todos')}
        </button>
        <button type="button" class="btn-mac btn-ghost" onclick={() => seleccion = []} disabled={saving || cargando}>
          {t('cfg.anio.cortes.ninguno')}
        </button>
      </div>

      <div class="ano-cortes-lista">
        {#each todosCortes as corte (corte.id)}
          {@const on = seleccion.includes(corte.nombre)}
          <button type="button" class="ano-cortes-fila" class:on onclick={() => toggle(corte.nombre)} aria-pressed={on} disabled={saving || cargando}>
            <span class="ano-cortes-switch" class:on aria-hidden="true"><span class="ano-cortes-knob"></span></span>
            <span class="ano-cortes-nombre">{corte.nombre}</span>
          </button>
        {/each}
        {#if !cargando && todosCortes.length === 0}
          <p class="ano-cortes-vacio">{t('cfg.anio.cortes.sinCortes')}</p>
        {/if}
      </div>

      {#if sinCortes && todosCortes.length > 0}
        <p class="ano-cortes-aviso">{t('cfg.anio.cortes.sinCortes')}</p>
      {/if}

      <div class="ano-cortes-acciones">
        <button type="button" class="btn-mac btn-ghost" onclick={cerrar} disabled={saving}>{t('comun.cancelar')}</button>
        <button type="button" class="btn-mac btn-primary" onclick={guardar} disabled={saving || !dirty || sinCortes}>
          {saving ? t('cfg.anio.cortes.guardando') : t('comun.guardar')}
        </button>
      </div>
    </div>
  </ModalBase>
{/if}

<style>
  .ano-cortes { display: flex; flex-direction: column; gap: 0.85rem; }
  .ano-cortes-desc { margin: 0; color: var(--text-secondary); font-size: 0.82rem; line-height: 1.4; }
  .ano-cortes-bulk { display: flex; gap: 0.4rem; flex-wrap: wrap; }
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
  .ano-cortes-vacio, .ano-cortes-aviso { margin: 0; color: var(--warning); font-size: 0.75rem; }
  .ano-cortes-acciones { display: flex; justify-content: flex-end; gap: 0.5rem; }

  /* Decorative switch: the whole row is the real button. */
  .ano-cortes-switch { position: relative; flex: 0 0 36px; width: 36px; height: 21px; }
  .ano-cortes-switch::before {
    content: ''; position: absolute; inset: 0; border-radius: 999px;
    border: 1px solid var(--border); background: color-mix(in srgb, var(--text-muted) 18%, transparent);
    transition: background-color 0.14s ease, border-color 0.14s ease;
  }
  .ano-cortes-switch.on::before { background: var(--primary-color); border-color: var(--primary-color); }
  .ano-cortes-knob {
    position: absolute; left: 2px; top: 50%; width: 15px; height: 15px; border-radius: 50%;
    background: #fff; transform: translateY(-50%); box-shadow: var(--shadow-sm);
    transition: transform 0.14s ease;
  }
  .ano-cortes-switch.on .ano-cortes-knob { transform: translateY(-50%) translateX(15px); }
</style>
