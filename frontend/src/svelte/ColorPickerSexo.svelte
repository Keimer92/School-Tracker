<script lang="ts">
  /**
   * Shared sex-color picker. It delegates persistence to `onChange` so the
   * settings module controls when the synchronized settings are saved.
   */
  import { PRESET_COLORS } from "../lib/presetsColor";
  import { COLOR_MASCULINO_POR_DEFECTO, COLOR_FEMENINO_POR_DEFECTO } from "../lib/coloresSexo.svelte";
  import { t } from "../lib/i18n.svelte";

  let {
    colorM,
    colorF,
    onChange,
    compacto = false,
  }: {
    colorM: string;
    colorF: string;
    onChange: (sexo: "M" | "F", color: string) => void;
    compacto?: boolean;
  } = $props();

  function aHexLargo(color: string): string {
    const hex = String(color || "").trim().replace(/^#/, "");
    if (/^[0-9a-f]{3}$/i.test(hex)) {
      return "#" + hex.split("").map((c) => c + c).join("").toLowerCase();
    }
    if (/^[0-9a-f]{6}$/i.test(hex)) return "#" + hex.toLowerCase();
    return COLOR_MASCULINO_POR_DEFECTO;
  }
</script>

<div class="sex-color-picker" class:compacto>
  {#each [{ s: "M" as const, color: colorM, etiqueta: t("ajustes.config.sexoMasculino"), porDefecto: COLOR_MASCULINO_POR_DEFECTO },
          { s: "F" as const, color: colorF, etiqueta: t("ajustes.config.sexoFemenino"), porDefecto: COLOR_FEMENINO_POR_DEFECTO }] as fila (fila.s)}
    <div class="sex-card">
      <div class="sex-head">
        <div class="sex-info">
          <h5>{fila.etiqueta}</h5>
          <div class="sex-values">
            <span class="sex-sample" style="color: {fila.color}">Aa</span>
            <span class="sex-hex">{fila.color.toUpperCase()}</span>
            {#if fila.color.toLowerCase() !== fila.porDefecto.toLowerCase()}
              <button
                type="button"
                class="sex-reset"
                onclick={() => onChange(fila.s, fila.porDefecto)}
                title={t("ajustes.config.restablecer")}
                aria-label={t("ajustes.config.restablecer")}
              >↺</button>
            {/if}
          </div>
        </div>
        <div
          class="sex-swatch"
          style="background-color: {fila.color}"
          onclick={() => document.getElementById(`sexo-color-picker-${fila.s}`)?.click()}
          role="presentation"
        >
          <input
            id={`sexo-color-picker-${fila.s}`}
            type="color"
            value={aHexLargo(fila.color)}
            aria-label={fila.etiqueta}
            oninput={(e) => onChange(fila.s, (e.target as HTMLInputElement).value)}
          />
        </div>
      </div>
      <div class="sex-presets">
        {#each PRESET_COLORS as preset}
          <button
            type="button"
            class="preset-dot"
            class:on={fila.color.toLowerCase() === preset.toLowerCase()}
            style="background-color: {preset}"
            onclick={() => onChange(fila.s, preset)}
            title={preset}
            aria-label={preset}
          ></button>
        {/each}
      </div>
    </div>
  {/each}

  <div class="sex-preview-box">
    <h5>{t("ajustes.config.colorSexoEjemplo")}</h5>
    <div class="sex-chips">
      <span class="sex-chip" style="background: {colorM}1a; border-left: 3px solid {colorM}; color: {colorM}">
        M · Juan Pérez
      </span>
      <span class="sex-chip" style="background: {colorF}1a; border-left: 3px solid {colorF}; color: {colorF}">
        F · María López
      </span>
    </div>
  </div>
</div>

<style>
  .sex-color-picker {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
    width: 100%;
  }

  .sex-card {
    background: var(--bg-tertiary);
    padding: 0.85rem 1rem;
    border-radius: var(--radius);
    border: 1px solid var(--border-light);
  }

  .sex-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
  }

  .sex-info {
    flex: 1;
    min-width: 0;
  }

  .sex-info h5 {
    margin: 0 0 0.35rem 0;
    color: var(--text-primary);
    font-size: 0.86rem;
    font-weight: 600;
  }

  .sex-values {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .sex-sample {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.82rem;
    font-weight: 700;
  }

  .sex-hex {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    color: var(--text-secondary);
    font-size: 0.76rem;
    letter-spacing: 0.03em;
  }

  .sex-reset {
    background: none;
    border: none;
    color: var(--text-secondary);
    cursor: pointer;
    font-size: 0.85rem;
    padding: 0 0.2rem;
    line-height: 1;
    transition: color 0.15s ease;
  }
  .sex-reset:hover {
    color: var(--primary-color);
  }

  .sex-swatch {
    position: relative;
    width: 38px;
    height: 38px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
    cursor: pointer;
    overflow: hidden;
  }
  .sex-swatch input {
    position: absolute;
    inset: -25%;
    width: 150%;
    height: 150%;
    border: none;
    padding: 0;
    opacity: 0;
    cursor: pointer;
  }

  .sex-presets {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 0.75rem;
  }

  .preset-dot {
    width: 20px;
    height: 20px;
    padding: 0;
    border-radius: 50%;
    border: 1px solid var(--border);
    cursor: pointer;
    transition: border-color 0.12s ease, box-shadow 0.12s ease;
  }
  .preset-dot.on {
    border: 2px solid var(--primary-color);
    box-shadow: 0 0 0 2px var(--primary-light);
  }

  .sex-preview-box {
    padding: 0.75rem 0.85rem;
    border-radius: var(--radius);
    border: 1px solid var(--border-light);
    background: var(--bg-tertiary);
  }
  .sex-preview-box h5 {
    margin: 0 0 0.5rem 0;
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .sex-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.6rem;
  }

  .sex-chip {
    padding: 0.3rem 0.6rem;
    border-radius: var(--radius-sm);
    font-size: 0.8rem;
    font-weight: 700;
  }

  .sex-color-picker.compacto .sex-card {
    padding: 0.75rem 0.85rem;
  }
  .sex-color-picker.compacto .sex-swatch {
    width: 34px;
    height: 34px;
  }
</style>
