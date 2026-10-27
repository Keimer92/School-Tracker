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

<section class="settings-card">
  <header class="card-heading">
    <h2>{t("ajustes.config.colorResaltado")}</h2>
    <p>{t("ajustes.config.colorResaltadoDesc")}</p>
  </header>

  <div class="highlight-control">
    <label class="color-input" style="--selected-color:{highlightColor}">
      <span>{highlightColor.toUpperCase()}</span>
      <input
        type="color"
        value={highlightColor}
        aria-label={t("ajustes.config.colorResaltado")}
        oninput={(event) => changeHighlightColor((event.currentTarget as HTMLInputElement).value)}
      />
    </label>
    <div class="preset-options" aria-label={t("ajustes.config.colorResaltado")}>
      {#each PRESET_COLORS as color (color)}
        <button
          type="button"
          class="preset"
          class:selected={highlightColor.toLowerCase() === color.toLowerCase()}
          style="--preset-color:{color}"
          title={color}
          aria-label={color}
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
</section>

<section class="settings-card">
  <header class="card-heading">
    <h2>{t("ajustes.config.colorSexo")}</h2>
    <p>{t("ajustes.config.colorSexoDesc")}</p>
  </header>
  <div class="sex-colors">
    <ColorPickerSexo colorM={sexoMColor} colorF={sexoFColor} onChange={changeSexColor} />
  </div>
</section>

<style>
  .settings-card {
    padding: 1.1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  .card-heading h2 { margin: 0; color: var(--text-primary); font-size: 1rem; }
  .card-heading p { margin: 0.35rem 0 0; color: var(--text-secondary); font-size: 0.82rem; }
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
  .color-input::before { width: 18px; height: 18px; border-radius: 50%; background: var(--selected-color); content: ""; }
  .color-input input { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
  .preset-options { display: flex; flex-wrap: wrap; gap: 0.5rem; }
  .preset {
    width: 25px;
    height: 25px;
    padding: 0;
    border: 2px solid var(--border);
    border-radius: 50%;
    background: var(--preset-color);
    cursor: pointer;
  }
  .preset.selected { border-color: var(--text-primary); box-shadow: 0 0 0 2px var(--surface); }
  .preview { margin-top: 1.15rem; }
  .preview h3 { margin: 0 0 0.55rem; color: var(--text-primary); font-size: 0.84rem; }
  .preview-row { display: flex; flex-wrap: wrap; align-items: center; gap: 0.75rem; color: var(--text-secondary); font-size: 0.78rem; }
  .preview-name { padding: 0.35rem 0.55rem; border-left: 3px solid var(--highlight-color); background: color-mix(in srgb, var(--highlight-color) 10%, transparent); color: var(--highlight-color); }
  .sex-colors { margin-top: 1rem; }
</style>
