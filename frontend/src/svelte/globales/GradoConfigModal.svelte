<script lang="ts">
  /**
   * GradoConfigModal — asignaturas (currículo) de un grado.
   *
   * Extraido de GlobalesPage.svelte, que no estaba montado en ningun sitio, asi
   * que el boton de configuracion de la card de Grado no se renderizaba nunca
   * en la UI real.
   *
   * Estética: macOS: panel `ModalBase` (vidrio, radio grande), filas toggle
   * (nunca checkboxes), interruptores con pista y knob blanco, iconos SVG.
   */
  import { bridge } from "../../lib/bridge";
  import { onDataChange } from "../../lib/autoSync";
  import { t } from "../../lib/i18n.svelte";
  import ModalBase from "../modales/ModalBase.svelte";

  export interface GradoItem { id: number; nombre: string; cualitativo?: boolean; }
  interface AsignaturaItem { id: number; nombre: string; }

  let { grado = null, onClose }: { grado?: GradoItem | null; onClose?: () => void } = $props();

  let todasAsignaturas = $state<AsignaturaItem[]>([]);
  let asignadasIds = $state<number[]>([]);
  let original = $state("");
  let saving = $state(false);

  let dirty = $derived(grado !== null && JSON.stringify(asignadasIds) !== original);

  // El efecto solo lee `grado`; escribir el resto no lo invalida.
  $effect(() => {
    const g = grado;
    if (!g) return;
    Promise.all([
      bridge.invoke<AsignaturaItem[]>("get_asignaturas"),
      bridge.invoke<AsignaturaItem[]>("get_subjects_by_grade", { gradoId: g.id }),
    ])
      .then(([todas, asignadas]) => {
        todasAsignaturas = todas;
        asignadasIds = asignadas.map(s => s.id);
        original = JSON.stringify(asignadasIds);
      })
      .catch(e => console.error("[GradoConfig]Subjects:", e));
  });

  function cerrar() {
    if (!dirty) { onClose?.(); return; }
    bridge.dialog.ask(t('ccm.ask.cerrarMsg'), {
      title: t('ccm.ask.cerrarTitulo'), kind: "warning", okLabel: t('ccm.ask.descartar'), cancelLabel: t('ccm.ask.seguirEditando'),
    }).then(ok => { if (ok) onClose?.(); });
  }

  function toggle(id: number) {
    asignadasIds = asignadasIds.includes(id) ? asignadasIds.filter(x => x !== id) : [...asignadasIds, id];
  }

  async function guardar() {
    if (!grado || !dirty) return;
    if (!await bridge.dialog.ask(t('gcm.ask.aplicar', { nombre: grado.nombre }), { title: t('ccm.ask.confirmarTitulo'), kind: "info", okLabel: t('comun.guardar'), cancelLabel: t('comun.cancelar') })) return;
    saving = true;
    try {
      const prev: number[] = JSON.parse(original);
      for (const id of asignadasIds) {
        if (!prev.includes(id)) await bridge.invoke("assign_subject_to_grade", { gradoId: grado.id, asignaturaId: id });
      }
      for (const id of prev) {
        if (!asignadasIds.includes(id)) await bridge.invoke("unassign_subject_from_grade", { gradoId: grado.id, asignaturaId: id });
      }
      original = JSON.stringify(asignadasIds);
      onDataChange("grado_asignatura");
      await bridge.emit("show-toast", { message: t('gcm.toast.guardado'), type: "success" });
      await bridge.emit("subjects-updated");
    } catch (e) { await bridge.emit("show-toast", { message: t('gcm.toast.error', { e: String(e) }), type: "error" }); }
    finally { saving = false; }
  }
</script>

{#if grado}
  <ModalBase
    abierto={true}
    titulo={grado.nombre}
    subtitulo={t('gcm.subtitulo')}
    onCerrar={cerrar}
    ancho="460px"
    anchoMaximo="460px"
  >
    <div class="gc-head">
      <span class="gc-icon" aria-hidden="true">
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
          <path d="M4 19.5V6a2 2 0 0 1 2-2h13" />
          <path d="M6 17h13V4" />
          <path d="M9 9h7M9 13h5" />
        </svg>
      </span>
      <span class="gc-titulo">{t('gcm.titulo')}</span>
      <div class="gc-bulk">
        <button type="button" class="gc-bulk-btn gc-bulk-on" onclick={() => asignadasIds = todasAsignaturas.map(s => s.id)}>{t('gcm.todas')}</button>
        <button type="button" class="gc-bulk-btn gc-bulk-off" onclick={() => asignadasIds = []}>{t('gcm.ninguna')}</button>
      </div>
    </div>

    <div class="gc-lista scrollbar-compact-y">
      {#each todasAsignaturas as sub (sub.id)}
        {@const on = asignadasIds.includes(sub.id)}
        <button type="button" class="gc-item" class:on={on} onclick={() => toggle(sub.id)}>
          <span class="mac-switch mac-switch-sm" class:on={on} aria-hidden="true">
            <span class="mac-knob"></span>
          </span>
          <span class="gc-label" class:on={on}>{sub.nombre}</span>
        </button>
      {/each}
    </div>

    {#if dirty}
      <button class="gc-btn-primario" onclick={guardar} disabled={saving}>
        {saving ? t('gcm.guardando') : t('gcm.guardarAsignaturas')}
      </button>
    {/if}
  </ModalBase>
{/if}

<style>
  .gc-head {
    display: flex; align-items: center; gap: 0.6rem;
    padding-bottom: 0.8rem; margin-bottom: 0.8rem;
    border-bottom: 1px solid var(--border-light);
  }
  .gc-icon {
    width: 32px; height: 32px; flex: none;
    display: flex; align-items: center; justify-content: center;
    border-radius: var(--radius); color: var(--primary-color);
    background: var(--bg-tertiary); border: 1px solid var(--border);
  }
  .gc-titulo {
    flex: 1; min-width: 0;
    font-size: 0.85rem; font-weight: 600; color: var(--text-primary);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .gc-bulk { display: flex; gap: 0.3rem; flex: none; }
  .gc-bulk-btn {
    padding: 0.32rem 0.6rem; font-size: 0.7rem; border-radius: 999px;
    cursor: pointer; font-family: inherit; font-weight: 600;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .gc-bulk-on {
    border: 1px solid var(--primary-color); background: var(--primary-light); color: var(--primary-color);
  }
  .gc-bulk-on:hover { background: var(--bg-hover); }
  .gc-bulk-off {
    border: 1px solid var(--border); background: var(--bg-tertiary); color: var(--text-secondary);
  }
  .gc-bulk-off:hover { background: var(--bg-hover); }

  .gc-lista {
    display: flex; flex-direction: column; gap: 0.4rem;
    max-height: 320px; overflow-y: auto;
  }
  .gc-item {
    width: 100%; text-align: left; cursor: pointer;
    display: flex; align-items: center; gap: 0.6rem;
    padding: 0.55rem 0.7rem;
    border-radius: var(--radius);
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    font-family: inherit;
    transition: border-color 0.15s ease, background 0.15s ease;
  }
  .gc-item:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .gc-item.on { border-color: var(--primary-color); }
  .gc-label {
    flex: 1; min-width: 0; font-size: 0.85rem; font-weight: 500; color: var(--text-secondary);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .gc-label.on { font-weight: 600; color: var(--text-primary); }

  .gc-btn-primario {
    margin-top: 0.85rem; width: 100%;
    padding: 0.55rem 1.1rem;
    background: var(--primary-color); color: #fff;
    border: none; border-radius: var(--radius-sm);
    font-family: inherit; font-size: 0.83rem; font-weight: 600; cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: background 0.15s ease, opacity 0.15s ease;
  }
  .gc-btn-primario:hover:not(:disabled) { background: var(--primary-hover); }
  .gc-btn-primario:disabled { opacity: 0.6; cursor: default; }

  /* Switch macOS decorativo */
  .mac-switch {
    position: relative; display: inline-flex; align-items: center; flex-shrink: 0;
    width: 40px; height: 24px; padding: 0; border: none; background: none;
    pointer-events: none;
  }
  .mac-switch::before {
    content: ''; position: absolute; inset: 0;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    border-radius: 999px;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .mac-switch.on::before { background: var(--primary-color); border-color: transparent; }
  .mac-knob {
    position: absolute; left: 3px; top: 50%;
    width: 16px; height: 16px; border-radius: 50%;
    background: #fff; transform: translateY(-50%);
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.3);
    transition: transform 0.15s ease;
  }
  .mac-switch.on .mac-knob { transform: translateY(-50%) translateX(16px); }
</style>
