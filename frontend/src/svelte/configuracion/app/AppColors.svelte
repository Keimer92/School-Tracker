<script lang="ts">
  import { onMount } from "svelte";
  import {
    getAppSettings,
    loadAppSettings,
    onAppSettingsChange,
    saveAppSettings,
  } from "../../../lib/appSettings";
  import { bridge } from "../../../lib/bridge";
  import { COLOR_FEMENINO_POR_DEFECTO, COLOR_MASCULINO_POR_DEFECTO } from "../../../lib/coloresSexo.svelte";
  import { t } from "../../../lib/i18n.svelte";
  import { PRESET_COLORS } from "../../../lib/presetsColor";
  import SettingsCard from "../SettingsCard.svelte";
  import ColorPickerSexo from "../../ColorPickerSexo.svelte";

  let { soloResaltado = false, soloSexo = false }: {
    soloResaltado?: boolean;
    soloSexo?: boolean;
  } = $props();

  let highlightColor = $state("#32d74b");
  let sexoMColor = $state(COLOR_MASCULINO_POR_DEFECTO);
  let sexoFColor = $state(COLOR_FEMENINO_POR_DEFECTO);

  onMount(() => {
    void loadAppSettings().then(applySettings);
    return onAppSettingsChange(applySettings);
  });

  function applySettings(settings: ReturnType<typeof getAppSettings>) {
    highlightColor = settings.highlightColor;
    sexoMColor = settings.sexoMColor || COLOR_MASCULINO_POR_DEFECTO;
    sexoFColor = settings.sexoFColor || COLOR_FEMENINO_POR_DEFECTO;
  }

  function changeHighlightColor(color: string) {
    highlightColor = color;
    void saveAppSettings({ ...getAppSettings(), highlightColor: color });
    void bridge.emit("highlight-color-updated", color);
  }

  function changeSexColor(sexo: "M" | "F", color: string) {
    if (sexo === "M") sexoMColor = color;
    else sexoFColor = color;
    void saveAppSettings({
      ...getAppSettings(),
      sexoMColor: sexo === "M" ? color : sexoMColor,
      sexoFColor: sexo === "F" ? color : sexoFColor,
    });
  }
</script>

<div class="colors-wrap" class:single={soloResaltado || soloSexo}>
  {#if !soloSexo}
    <SettingsCard
      title={t("ajustes.config.colorResaltado")}
      description={t("ajustes.config.colorResaltadoDesc")}
      accent="var(--success)"
      icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12.4 20.5H21"/><path d="M16.4 3.9a2.1 2.1 0 0 1 3 3L8.6 17.7 4 19l1.3-4.6z"/></svg>'
    >
      <div class="highlight-block">
        <div class="highlight-row">
          <div class="highlight-row-text">
            <span class="highlight-row-label">{t("ajustes.config.colorResaltado")}</span>
            <span class="highlight-row-desc">{t("ajustes.config.colorResaltadoDesc")}</span>
          </div>
          <div class="highlight-actions">
            <span class="highlight-hex">{highlightColor.toUpperCase()}</span>
            <div
              class="highlight-swatch"
              style="background-color: {highlightColor}"
              onclick={() => document.getElementById("highlight-color-picker")?.click()}
              role="presentation"
            >
              <input
                id="highlight-color-picker"
                type="color"
                value={highlightColor}
                aria-label={t("ajustes.config.colorResaltado")}
                oninput={(e) => changeHighlightColor((e.target as HTMLInputElement).value)}
              />
            </div>
          </div>
        </div>

        <div class="preset-row" role="group" aria-label={t("ajustes.config.colorResaltado")}>
          {#each PRESET_COLORS as preset (preset)}
            <button
              type="button"
              class="preset-dot"
              class:on={highlightColor.toLowerCase() === preset.toLowerCase()}
              style="background-color: {preset}"
              onclick={() => changeHighlightColor(preset)}
              title={preset}
              aria-label={preset}
            ></button>
          {/each}
        </div>
      </div>

      <div class="preview-block">
        <h4 class="preview-label">{t("ajustes.config.vistaPrevia")}</h4>
        <div class="preview-box">
          <div
            class="preview-chip"
            style="background: {highlightColor}1a; border-left: 3px solid {highlightColor}; color: {highlightColor}"
          >
            Juan Pérez García
          </div>
          <span class="preview-note">{t("ajustes.config.vistaPreviaEjemplo")}</span>
        </div>
      </div>
    </SettingsCard>
  {/if}

  {#if !soloResaltado}
    <SettingsCard
      title={t("ajustes.config.colorSexo")}
      description={t("ajustes.config.colorSexoDesc")}
      accent="var(--info)"
      icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 21a9 9 0 1 1 9-9c0 1.7-1.4 2.6-2.9 2.6h-2a2.1 2.1 0 0 0-1.5 3.6A1.7 1.7 0 0 1 13.4 21z"/><circle cx="7.6" cy="12.2" r="1.1"/><circle cx="10" cy="8.2" r="1.1"/><circle cx="14.6" cy="8.2" r="1.1"/></svg>'
    >
      <ColorPickerSexo colorM={sexoMColor} colorF={sexoFColor} onChange={changeSexColor} />
    </SettingsCard>
  {/if}
</div>

<style>
  .colors-wrap {
    display: grid;
    min-width: 0;
    gap: 1rem;
    width: 100%;
  }

  .colors-wrap.single {
    display: contents;
  }

  .highlight-block {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
  }

  .highlight-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    flex-wrap: wrap;
  }

  .highlight-row-text {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    min-width: 0;
    flex: 1 1 auto;
  }

  .highlight-row-label {
    font-size: 0.86rem;
    font-weight: 600;
    color: var(--text-primary);
  }

  .highlight-row-desc {
    font-size: 0.75rem;
    color: var(--text-secondary);
  }

  .highlight-actions {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    flex-shrink: 0;
  }

  .highlight-hex {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.76rem;
    font-weight: 600;
    letter-spacing: 0.03em;
    color: var(--text-secondary);
  }

  .highlight-swatch {
    position: relative;
    width: 40px;
    height: 40px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
    cursor: pointer;
    overflow: hidden;
  }

  .highlight-swatch input {
    position: absolute;
    inset: -25%;
    width: 150%;
    height: 150%;
    border: none;
    padding: 0;
    opacity: 0;
    cursor: pointer;
  }

  .preset-row {
    display: flex;
    flex-wrap: wrap;
    gap: 7px;
  }

  .preset-dot {
    width: 22px;
    height: 22px;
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

  .preview-block {
    margin-top: 1rem;
    padding-top: 0.85rem;
    border-top: 1px solid var(--border-light);
  }

  .preview-label {
    margin: 0 0 0.55rem;
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .preview-box {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.6rem;
    padding: 0.7rem;
    border-radius: var(--radius);
    border: 1px solid var(--border-light);
    background: var(--bg-tertiary);
  }

  .preview-chip {
    padding: 0.28rem 0.6rem;
    border-radius: var(--radius-sm);
    font-size: 0.8rem;
    font-weight: 700;
  }

  .preview-note {
    font-size: 0.74rem;
    color: var(--text-secondary);
  }
</style>
