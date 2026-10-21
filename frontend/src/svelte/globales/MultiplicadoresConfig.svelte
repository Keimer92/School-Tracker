<script lang="ts">
  /**
   * MultiplicadoresConfig — factor de ponderacion por criterio (tabla
   * `multiplicador_calificacion`).
   *
   * Extraido de NotasConfig.svelte. Antes esta card vivia pegada a la de
   * calificaciones y se guardaban juntas con un unico boton; ahora es un modulo
   * independiente con su propio estado y su propio guardado.
   *
   * Lee `get_grade_configs` solo para pintar el nombre y el color de cada
   * calificacion: son datos de SOLO LECTURA, no se editan desde aqui (eso lo
   * hace CalificacionesConfig), asi que no se sincronizan al guardar.
   *
   * Estética: macOS (tarjetas translúcidas, radios del design system, inputs
   * con tokens, iconos SVG inline).
   */
  import { bridge } from "../../lib/bridge";
  import { onDataChange } from "../../lib/autoSync";
  import { t } from "../../lib/i18n.svelte";

  interface MultiplicadorItem { id: string; multiplicador: number; }
  interface GradeRef { id: string; nombre: string; color: string; }

  let multiplicadores = $state<MultiplicadorItem[]>([]);
  let original = $state("");
  let // Solo lectura: para mostrar nombre/color de cada calificacion.
  ref = $state<GradeRef[]>([]);
  let saving = $state(false);

  let hasUnsaved = $derived(original !== JSON.stringify(multiplicadores));

  const isAndroid = /Android/i.test(navigator.userAgent);

  async function recargar() {
    try {
      const [mult, grades] = await Promise.all([
        bridge.invoke<MultiplicadorItem[]>("get_multiplicadores"),
        bridge.invoke<GradeRef[]>("get_grade_configs"),
      ]);
      multiplicadores = mult;
      original = JSON.stringify(multiplicadores);
      ref = grades;
    } catch (e) {
      console.error("[Multiplicadores] Error cargando:", e);
    }
  }
  recargar();

  function update(id: string, multiplicador: number) {
    if (multiplicador < 0 || multiplicador > 1) {
      bridge.emit("show-toast", { message: `El multiplicador debe estar entre 0 y 1 (recibido: ${multiplicador}). Se ajustó automáticamente.`, type: "error" });
    }
    const clamped = Math.max(0, Math.min(1, multiplicador));
    multiplicadores = multiplicadores.map(m => m.id === id ? { ...m, multiplicador: clamped } : m);
  }

  async function save() {
    if (!hasUnsaved) {
      await bridge.emit("show-toast", { message: "No hay cambios en los multiplicadores por guardar.", type: "info" });
      return;
    }
    saving = true;
    try {
      for (const m of multiplicadores) {
        await bridge.invoke("update_multiplicador", { id: m.id, multiplicador: m.multiplicador });
      }
      original = JSON.stringify(multiplicadores);
      onDataChange("multiplicador_calificacion", { immediate: true });
      await bridge.emit("show-toast", { message: "Multiplicadores guardados correctamente", type: "success" });
    } catch (error) {
      console.error("[Multiplicadores] Error al guardar:", error);
      await bridge.emit("show-toast", { message: "Error al guardar multiplicadores: " + error, type: "error" });
    } finally {
      saving = false;
    }
  }
</script>

<div class="category-card mm-card" class:compacto={isAndroid}>
  <div class="category-header">
    <h3>
      <svg class="mm-h-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M6 20V10M12 20V4M18 20v-6" />
      </svg>
      {t('ccm.multiplicadores.titulo')}
    </h3>
  </div>
  <div class="cfg-body">
    <p class="mm-desc">{t('ccm.multiplicadores.desc')}</p>

    <div class="mm-grid">
      {#if multiplicadores.length === 0}
        <div class="mm-vacio">Cargando multiplicadores...</div>
      {:else}
        {#each multiplicadores as m (m.id)}
          {@const gc = ref.find(g => g.id === m.id)}
          <div class="mm-item">
            <span class="mm-accent" style="background:{gc?.color || 'transparent'};"></span>
            <div class="mm-id">
              <span class="mm-swatch" style="background:{gc?.color || 'transparent'};"></span>
              <div class="mm-textos">
                <span class="mm-nombre">{gc?.nombre || m.id}</span>
                <span class="mm-sub">{m.id} · Ponderación por criterio</span>
              </div>
            </div>
            <div class="mm-campo">
              <span class="mm-label">Multiplicador</span>
              <input
                type="number"
                class="mm-num"
                step="0.01"
                min="0"
                max="1"
                value={m.multiplicador}
                oninput={(e) => update(m.id, parseFloat((e.target as HTMLInputElement).value) || 0)} />
            </div>
          </div>
        {/each}
      {/if}
    </div>
  </div>
</div>

{#if hasUnsaved}
  <div class="mm-guardar">
    <span class="mm-guardar-txt">{t('ccm.sinGuardar')}</span>
    <button class="mm-btn-primario" onclick={save} disabled={saving}>
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z" />
        <path d="M17 21v-8H7v8M7 3v5h8" />
      </svg>
      {saving ? t('ccm.guardando') : t('ccm.btn.guardarCambios')}
    </button>
  </div>
{/if}

<style>
  /* El padding del cuerpo era inline (`1.5rem 2rem`): moverlo a clase permite
     compactarlo en Android SIN `!important` (los estilos inline no se pueden
     pisar desde el stylesheet). */
  .cfg-body { padding: 1.25rem 1.35rem 1.35rem; }

  .mm-card {
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
    color: var(--text-primary);
  }
  .mm-card :global(.category-header h3) {
    display: flex; align-items: center; gap: 0.45rem;
    color: var(--text-primary);
  }
  .mm-h-icon { color: var(--primary-color); flex: none; }
  .mm-desc {
    margin: 0 0 1rem 0; color: var(--text-secondary); font-size: 0.83rem; line-height: 1.5;
  }

  .mm-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: 0.75rem;
  }
  .mm-vacio {
    grid-column: 1 / -1; text-align: center; padding: 1.4rem;
    color: var(--text-muted); font-size: 0.85rem;
  }

  .mm-item {
    position: relative;
    display: flex; align-items: center; gap: 0.9rem;
    padding: 0.8rem 0.9rem 0.8rem 1.05rem;
    border-radius: var(--radius-lg);
    background: var(--card-bg);
    backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    box-shadow: var(--shadow-sm);
    overflow: hidden;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .mm-item:hover {
    border-color: var(--card-hover-border);
    box-shadow: var(--shadow);
  }
  .mm-accent { position: absolute; top: 0; left: 0; bottom: 0; width: 3px; }

  .mm-id { display: flex; align-items: center; gap: 0.55rem; flex: 1; min-width: 0; }
  .mm-swatch {
    width: 14px; height: 14px; border-radius: 50%; flex: none;
    border: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
  }
  .mm-textos { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
  .mm-nombre {
    font-size: 0.95rem; font-weight: 600; color: var(--text-primary);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .mm-sub {
    font-size: 0.63rem; color: var(--text-muted); font-weight: 500;
    text-transform: uppercase; letter-spacing: 0.05em;
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .mm-campo { display: flex; flex-direction: column; gap: 0.25rem; flex: none; }
  .mm-label {
    font-size: 0.62rem; color: var(--text-muted); font-weight: 600;
    text-transform: uppercase; letter-spacing: 0.05em;
  }
  .mm-num {
    width: 74px; padding: 0.35rem 0.4rem;
    background: var(--input-bg); border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    color: var(--text-primary); font-family: inherit;
    font-size: 0.92rem; font-weight: 600; text-align: center; outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .mm-num:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  /* ── Barra de guardar ── */
  .mm-guardar {
    position: sticky; bottom: 0;
    display: flex; justify-content: flex-end; align-items: center; gap: 0.75rem;
    padding: 0.8rem 1.1rem; margin-top: 0.6rem;
    background: var(--toast-bg);
    backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    z-index: 5;
  }
  .mm-guardar-txt { font-size: 0.78rem; color: var(--text-secondary); }
  .mm-btn-primario {
    display: flex; align-items: center; gap: 0.45rem;
    padding: 0.55rem 1.1rem;
    background: var(--primary-color); color: #fff;
    border: none; border-radius: var(--radius-sm);
    font-family: inherit; font-size: 0.83rem; font-weight: 600; cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: background 0.15s ease, opacity 0.15s ease;
  }
  .mm-btn-primario:hover:not(:disabled) { background: var(--primary-hover); }
  .mm-btn-primario:disabled { opacity: 0.6; cursor: default; }

  /* ── Android: compacto (`.and-card`) ───────────────────────────────────
     El marco `.category-card` en móvil ya queda con `padding: 0.75rem`
     (App.css), así que basta achicar el aire interno; la cabecera se
     conserva porque en Android es el único título de la sección. */
  .mm-card.compacto .cfg-body { padding: 0.75rem; }
  .mm-card.compacto :global(.category-header) { margin-bottom: 0.6rem; }
  .mm-card.compacto :global(.category-header h3) { font-size: 1rem; }
</style>
