<script lang="ts">
  /**
   * CalificacionesConfig — escalas de calificacion cualitativa (tabla
   * `configuracion_calificacion`): sigla, nombre, color y puntaje minimo.
   *
   * Extraido de NotasConfig.svelte, que mezclaba esta card con la de
   * multiplicadores y las guardaba juntas. Ahora cada una es un modulo
   * independiente con su propio boton de guardado.
   *
   * Estética: macOS. Cada escala es una tarjeta con borde suave, el swatch del
   * color configurado (dato del usuario), la sigla, el nombre, el mínimo y el
   * multiplicador asociado, que se edita aquí mismo: la card de
   * `MultiplicadoresConfig` se retiró porque era el mismo dato partido en dos
   * pantallas.
   */
  import { bridge } from "../../lib/bridge";
  import { onDataChange } from "../../lib/autoSync";
  import { t } from "../../lib/i18n.svelte";

  interface GradeConfig { id: string; nombre: string; color: string; minimo: number; }
  interface MultiplicadorRef { id: string; multiplicador: number; }

  const PRESET_COLORS = ["#000000","#7f7f7f","#880015","#ed1c24","#ff7f27","#fff200","#22b14c","#00a2e8","#3f48cc","#a349a4","#ffffff","#c3c3c3","#b97a57","#ffaec9","#ffc90e","#efe4b0","#b5e61d","#99d9ea","#7092be","#c8bfe7","#C00000","#FF0000","#FFC000","#FFFF00","#92D050","#00B050","#00B0F0","#0070C0","#002060","#7030A0"];
  const GRADE_ORDER = ["AA", "AS", "AF", "AI"];

  let gradeConfigs = $state<GradeConfig[]>([]);
  let original = $state("");
  let saving = $state(false);
  /** Ponderación por criterio de cada escala; se edita en la misma tarjeta. */
  let multiplicadores = $state<MultiplicadorRef[]>([]);
  let originalMult = $state("");

  let multDirty = $derived(originalMult !== JSON.stringify(multiplicadores));
  let hasUnsaved = $derived(original !== JSON.stringify(gradeConfigs) || multDirty);

  const isAndroid = /Android/i.test(navigator.userAgent);

  async function recargar() {
    try {
      const [gc, mult] = await Promise.all([
        bridge.invoke<GradeConfig[]>("get_grade_configs"),
        bridge.invoke<MultiplicadorRef[]>("get_multiplicadores").catch(() => [] as MultiplicadorRef[]),
      ]);
      gradeConfigs = gc.sort((a, b) => GRADE_ORDER.indexOf(a.id) - GRADE_ORDER.indexOf(b.id));
      original = JSON.stringify(gradeConfigs);
      multiplicadores = mult;
      originalMult = JSON.stringify(multiplicadores);
    } catch (e) {
      console.error("[Calificaciones] Error cargando:", e);
    }
  }
  recargar();

  function multiplicadorDe(id: string): number | undefined {
    return multiplicadores.find(m => m.id === id)?.multiplicador;
  }

  function update(id: string, nombre: string, color: string, minimo: number, oldId?: string) {
    let v = minimo;
    if (id !== "AI") { if (v < 0) v = 0; if (v > 100) v = 100; } else v = 0;
    const old = oldId || id;
    gradeConfigs = gradeConfigs.map(c => c.id === old ? { ...c, id, nombre, color, minimo: v } : c);
    gradeConfigs = gradeConfigs.sort((a, b) => GRADE_ORDER.indexOf(a.id) - GRADE_ORDER.indexOf(b.id));
  }

  /** Clamped to 0..1, the range the weighting factor accepts. */
  function updateMultiplicador(id: string, valor: number) {
    const v = Math.max(0, Math.min(1, Number.isFinite(valor) ? valor : 0));
    multiplicadores = multiplicadores.map(m => m.id === id ? { ...m, multiplicador: v } : m);
  }

  async function save() {
    if (!hasUnsaved) {
      await bridge.emit("show-toast", { message: t('cc_calificaciones.sinCambios'), type: "info" });
      return;
    }
    const multChanged = multDirty;
    saving = true;
    try {
      for (const gc of gradeConfigs) {
        await bridge.invoke("update_grade_config", { id: gc.id, nombre: gc.nombre, color: gc.color, minimo: gc.minimo, oldId: gc.id });
      }
      const prevMult: MultiplicadorRef[] = JSON.parse(originalMult || "[]");
      for (const m of multiplicadores) {
        const before = prevMult.find(p => p.id === m.id);
        if (!before || before.multiplicador !== m.multiplicador) {
          await bridge.invoke("update_multiplicador", { id: m.id, multiplicador: m.multiplicador });
        }
      }
      original = JSON.stringify(gradeConfigs);
      originalMult = JSON.stringify(multiplicadores);
      onDataChange("configuracion_calificacion", { immediate: true });
      if (multChanged) onDataChange("multiplicador_calificacion", { immediate: true });
      await bridge.emit("grade-configs-updated");
      await bridge.emit("show-toast", { message: t('cc_calificaciones.toast.guardado'), type: "success" });
    } catch (error) {
      console.error("[Calificaciones] Error al guardar:", error);
      await bridge.emit("show-toast", { message: t('cc_calificaciones.toast.error', { error: String(error) }), type: "error" });
    } finally {
      saving = false;
    }
  }
</script>

<div class="category-card cc-card" class:compacto={isAndroid}>
  <div class="category-header">
    <h3>
      <svg class="cc-h-icon" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M4 19.5V6a2 2 0 0 1 2-2h13" />
        <path d="M6 17h13V4" />
        <path d="M9 9h7M9 13h5" />
      </svg>
      {t('cc_calificaciones.titulo')}
    </h3>
  </div>
  <div class="cfg-body">
    <p class="cc-desc">{t('cc_calificaciones.desc')}</p>

    <div class="cc-grid">
      {#each gradeConfigs as grade (grade.id)}
        {@const mult = multiplicadorDe(grade.id)}
        <div class="cc-item">
          <!-- Franja de acento: el color es DATO del usuario (no un token). -->
          <span class="cc-accent" style="background:{grade.color};"></span>

          <div class="cc-item-head">
            <!-- Swatch: círculo del color configurado. -->
            <span class="cc-swatch" style="background:{grade.color};"></span>
            <input
              class="cc-sigla"
              value={grade.id}
              onfocus={(e) => { e.currentTarget.dataset.old = grade.id; }}
              oninput={(e) => { const v = e.currentTarget.value; gradeConfigs = gradeConfigs.map(g => g.id === grade.id ? { ...g, id: v } : g); }}
              onblur={(e) => { const old = e.currentTarget.dataset.old || grade.id; if (e.currentTarget.value !== old) update(e.currentTarget.value, grade.nombre, grade.color, grade.minimo, old); }}
              onkeydown={(e) => { if (e.key === 'Enter') e.currentTarget.blur(); }}
              aria-label={t('cc_calificaciones.campo.sigla')} />
            <input
              class="cc-nombre"
              value={grade.nombre}
              oninput={(e) => { const v = e.currentTarget.value; gradeConfigs = gradeConfigs.map(g => g.id === grade.id ? { ...g, nombre: v } : g); }}
              onblur={(e) => { if (e.currentTarget.value !== grade.nombre) update(grade.id, e.currentTarget.value, grade.color, grade.minimo, grade.id); }}
              onkeydown={(e) => { if (e.key === 'Enter') e.currentTarget.blur(); }}
              aria-label={t('cc_calificaciones.campo.nombre')} />
          </div>

          <div class="cc-item-meta">
            <div class="cc-field">
              <span class="cc-field-label">{t('cc_calificaciones.campo.minimo')}</span>
              {#if grade.id !== "AI"}
                <input
                  type="number"
                  class="cc-num"
                  value={grade.minimo}
                  oninput={(e) => update(grade.id, grade.nombre, grade.color, parseInt((e.target as HTMLInputElement).value) || 0, grade.id)} />
              {:else}
                <span class="cc-dash">—</span>
              {/if}
            </div>

            <div class="cc-field">
              <span class="cc-field-label">{t('cc_calificaciones.campo.multiplicador')}</span>
              {#if mult === undefined}
                <span class="cc-chip cc-chip-off">—</span>
              {:else}
                <input
                  type="number"
                  class="cc-chip-input"
                  step="0.01"
                  min="0"
                  max="1"
                  value={mult}
                  oninput={(e) => updateMultiplicador(grade.id, parseFloat(e.currentTarget.value))}
                  aria-label={t('cc_calificaciones.campo.multiplicador')} />
              {/if}
            </div>

            <div class="cc-field cc-field-color">
              <span class="cc-field-label">{t('cc_calificaciones.campo.color')}</span>
              <div class="cc-color">
                <button
                  type="button"
                  class="cc-color-btn"
                  style="background:{grade.color};"
                  onclick={() => document.getElementById(`color-input-${grade.id}`)?.click()}
                  aria-label={t('cc_calificaciones.campo.color')}
                ></button>
                <input
                  id={`color-input-${grade.id}`}
                  type="color"
                  value={grade.color}
                  oninput={(e) => update(grade.id, grade.nombre, (e.target as HTMLInputElement).value, grade.minimo, grade.id)} />
                <span class="cc-hex">{grade.color.toUpperCase()}</span>
              </div>
            </div>
          </div>

          <div class="cc-presets">
            {#each PRESET_COLORS as preset}
              <button
                type="button"
                class="cc-preset"
                class:cc-preset-on={grade.color.toLowerCase() === preset.toLowerCase()}
                style="background:{preset};"
                onclick={() => update(grade.id, grade.nombre, preset, grade.minimo, grade.id)}
                title={preset}
                aria-label={preset}
              ></button>
            {/each}
          </div>
        </div>
      {/each}
    </div>
  </div>
</div>

{#if hasUnsaved}
  <div class="cc-guardar">
    <span class="cc-guardar-txt">{t('cc_calificaciones.sinGuardar')}</span>
    <button class="cc-btn-primario" onclick={save} disabled={saving}>
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z" />
        <path d="M17 21v-8H7v8M7 3v5h8" />
      </svg>
      {saving ? t('cc_calificaciones.guardando') : t('cc_calificaciones.btn.guardarCambios')}
    </button>
  </div>
{/if}

<style>
  /* El padding del cuerpo era inline (`1.5rem 2rem`): moverlo a clase permite
     compactarlo en Android SIN pisar el estilo inline desde el stylesheet. */
  .cfg-body { padding: 1.25rem 1.35rem 1.35rem; }

  .cc-card {
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
    color: var(--text-primary);
  }
  .cc-card :global(.category-header h3) {
    display: flex; align-items: center; gap: 0.45rem;
    color: var(--text-primary);
  }
  .cc-h-icon { color: var(--warning); flex: none; }
  .cc-desc {
    margin: 0 0 1rem 0; color: var(--text-secondary); font-size: 0.83rem; line-height: 1.5;
  }

  /* ── Grilla de escalas ── */
  .cc-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 300px), 1fr));
    gap: 0.85rem;
  }
  .cc-item {
    position: relative;
    display: flex; flex-direction: column; gap: 0.85rem;
    padding: 1rem 1rem 0.85rem 1.15rem;
    border-radius: var(--radius-lg);
    background: var(--card-bg);
    backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    box-shadow: var(--shadow-sm);
    overflow: hidden;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .cc-item:hover {
    border-color: var(--card-hover-border);
    box-shadow: var(--shadow);
  }
  .cc-accent {
    position: absolute; top: 0; left: 0; bottom: 0; width: 3px;
  }

  .cc-item-head { display: flex; align-items: center; gap: 0.55rem; }
  .cc-swatch {
    width: 16px; height: 16px; border-radius: 50%; flex: none;
    border: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
  }
  .cc-sigla {
    width: 46px; flex: none; text-align: center;
    padding: 0.25rem 0.3rem;
    background: var(--input-bg); border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    color: var(--text-primary); font-family: inherit;
    font-size: 0.92rem; font-weight: 700; letter-spacing: -0.02em;
    outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .cc-nombre {
    flex: 1; min-width: 40px;
    padding: 0.3rem 0.45rem;
    background: var(--input-bg); border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    color: var(--text-secondary); font-family: inherit; font-size: 0.82rem;
    outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .cc-sigla:focus, .cc-nombre:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  .cc-item-meta { display: flex; align-items: flex-end; gap: 0.9rem; flex-wrap: wrap; }
  .cc-field { display: flex; flex-direction: column; gap: 0.25rem; }
  .cc-field-color { flex: 1; min-width: 0; }
  .cc-field-label {
    font-size: 0.62rem; color: var(--text-muted); font-weight: 600;
    text-transform: uppercase; letter-spacing: 0.05em;
  }
  .cc-num {
    width: 60px; padding: 0.35rem 0.4rem;
    background: var(--input-bg); border: 1px solid var(--input-border);
    border-radius: var(--radius-sm);
    color: var(--text-primary); font-family: inherit;
    font-size: 0.85rem; font-weight: 600; text-align: center; outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .cc-num:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
  .cc-dash { font-size: 0.85rem; color: var(--text-muted); }
  .cc-chip {
    display: inline-flex; align-items: center; justify-content: center;
    min-width: 52px; padding: 0.3rem 0.55rem;
    border-radius: 999px; font-size: 0.75rem; font-weight: 600;
    background: var(--bg-tertiary); border: 1px solid var(--border);
    color: var(--text-primary);
  }
  .cc-chip-off { color: var(--text-muted); font-weight: 500; }
  /* Mismo aspecto que el chip, pero editable: la píldora es solo presentación. */
  .cc-chip-input {
    width: 64px; padding: 0.3rem 0.55rem;
    border-radius: 999px; text-align: center;
    background: var(--input-bg); border: 1px solid var(--input-border);
    color: var(--text-primary); font-family: inherit;
    font-size: 0.75rem; font-weight: 600; outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .cc-chip-input:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  .cc-color { display: flex; align-items: center; gap: 0.45rem; min-width: 0; }
  .cc-color-btn {
    width: 30px; height: 24px; flex: none; padding: 0; cursor: pointer;
    border-radius: var(--radius-sm); border: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
    transition: transform 0.12s ease;
  }
    .cc-color input[type='color'] {
    position: absolute; width: 1px; height: 1px; opacity: 0; pointer-events: none;
  }
  .cc-hex {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.68rem; color: var(--text-muted);
    min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }

  .cc-presets {
    display: flex; flex-wrap: wrap; gap: 5px;
    padding-top: 0.55rem; border-top: 1px solid var(--border-light);
  }
  .cc-preset {
    width: 16px; height: 16px; padding: 0; cursor: pointer;
    border-radius: var(--radius-sm); border: 1px solid var(--border);
    transition: transform 0.12s ease, box-shadow 0.12s ease;
  }
    .cc-preset-on {
    box-shadow: 0 0 0 2px var(--bg-primary);
    transform: scale(1.12);
  }

  /* ── Barra de guardar ── */
  .cc-guardar {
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
  .cc-guardar-txt { font-size: 0.78rem; color: var(--text-secondary); }
  .cc-btn-primario {
    display: flex; align-items: center; gap: 0.45rem;
    padding: 0.55rem 1.1rem;
    background: var(--primary-color); color: #fff;
    border: none; border-radius: var(--radius-sm);
    font-family: inherit; font-size: 0.83rem; font-weight: 600; cursor: pointer;
    box-shadow: var(--shadow-sm);
    transition: background 0.15s ease, opacity 0.15s ease;
  }
  .cc-btn-primario:hover:not(:disabled) { background: var(--primary-hover); }
  .cc-btn-primario:disabled { opacity: 0.6; cursor: default; }

  /* ── Android: compacto (`.and-card`) ───────────────────────────────────
     La cabecera se conserva (en Android es el único título de la sección);
     lo que se reduce es el aire interno del cuerpo. */
  .cc-card.compacto .cfg-body { padding: 0.75rem; }
  .cc-card.compacto :global(.category-header) { margin-bottom: 0.6rem; }
  .cc-card.compacto :global(.category-header h3) { font-size: 1rem; }
</style>
