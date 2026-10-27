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

<div class="colors-grid">
  <SettingsCard
    title={t("ajustes.config.colorResaltado")}
    description={t("ajustes.config.colorResaltadoDesc")}
    accent="var(--success)"
    icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12.4 20.5H21"/><path d="M16.4 3.9a2.1 2.1 0 0 1 3 3L8.6 17.7 4 19l1.3-4.6z"/></svg>'
  >
    <div class="highlight-control">
      <label class="color-input" style="--selected-color:{highlightColor}">
        <span class="color-input-swatch" aria-hidden="true"></span>
        <span>{highlightColor.toUpperCase()}</span>
        <input
          type="color"
          value={highlightColor}
          aria-label={t("ajustes.config.colorResaltado")}
          oninput={(event) => changeHighlightColor((event.currentTarget as HTMLInputElement).value)}
        />
      </label>
      <div class="preset-options" role="group" aria-label={t("ajustes.config.colorResaltado")}>
        {#each PRESET_COLORS as color (color)}
          <button
            type="button"
            class="preset"
            class:selected={highlightColor.toLowerCase() === color.toLowerCase()}
            style="--preset-color:{color}"
            title={color}
            aria-label={color}
            aria-pressed={highlightColor.toLowerCase() === color.toLowerCase()}
            onclick={() => changeHighlightColor(color)}
          ></button>
        {/each}
      </div>
    </div>

    <div class="preview">
      <h3>{t("ajustes.config.vistaPrevia")}</h3>
      <div class="preview-row">
        <span class="preview-name" style="--highlight-color:{highlightColor}">Student Name</span>
        <span>{t("ajustes.config.vistaPreviaEjemplo")}</span>
      </div>
    </div>
  </SettingsCard>

  <SettingsCard
    title={t("ajustes.config.colorSexo")}
    description={t("ajustes.config.colorSexoDesc")}
    accent="var(--info)"
    icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M12 21a9 9 0 1 1 9-9c0 1.7-1.4 2.6-2.9 2.6h-2a2.1 2.1 0 0 0-1.5 3.6A1.7 1.7 0 0 1 13.4 21z"/><circle cx="7.6" cy="12.2" r="1.1"/><circle cx="10" cy="8.2" r="1.1"/><circle cx="14.6" cy="8.2" r="1.1"/></svg>'
  >
    <ColorPickerSexo colorM={sexoMColor} colorF={sexoFColor} onChange={changeSexColor} />
  </SettingsCard>
</div>

<style>
  .colors-grid { display: grid; min-width: 0; gap: 1rem; }
  .highlight-control { display: flex; flex-wrap: wrap; align-items: center; gap: 1rem; margin-top: 1rem; }
  .color-input {
    position: relative;
    display: inline-flex;
    min-width: 116px;
    align-items: center;
    gap: 0.6rem;
    padding: 0.45rem 0.65rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font: inherit;
    font-size: 0.8rem;
  }
  .color-input-swatch { width: 18px; height: 18px; flex: 0 0 18px; border: 1px solid var(--border); border-radius: 50%; background: var(--selected-color); }
  .color-input input { width: 30px; height: 30px; padding: 0; border: 0; background: transparent; cursor: pointer; }
  .preset-options { display: flex; flex-wrap: wrap; gap: 0.5rem; }
  .preset {
    width: 25px;
    height: 25px;
    padding: 0;
    border: 2px solid transparent;
    border-radius: 50%;
    background: var(--preset-color);
    cursor: pointer;
  }
  .preset.selected { border-color: var(--primary-color); box-shadow: 0 0 0 2px var(--primary-light); }
  .preview { margin-top: 1.15rem; }
  .preview h3 { margin: 0 0 0.55rem; color: var(--text-primary); font-size: 0.84rem; }
  .preview-row { display: flex; flex-wrap: wrap; align-items: center; gap: 0.75rem; color: var(--text-secondary); font-size: 0.78rem; }
  .preview-name { padding: 0.35rem 0.55rem; border-left: 3px solid var(--highlight-color); background: color-mix(in srgb, var(--highlight-color) 10%, transparent); color: var(--highlight-color); }
  .color-input:focus-within { border-color: var(--input-focus-border); box-shadow: 0 0 0 3px var(--primary-light); }
  @media (max-width: 520px) {
    .highlight-control { align-items: flex-start; }
    .preset-options { gap: 0.4rem; }
  }
</style>
