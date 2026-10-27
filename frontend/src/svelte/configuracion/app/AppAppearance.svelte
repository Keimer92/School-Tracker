<script lang="ts">
  import { getAppSettings, loadAppSettings, onAppSettingsChange, saveAppSettings } from "../../../lib/appSettings";
  import { t } from "../../../lib/i18n.svelte";
  import type { Clave } from "../../../lib/locales/es";
  import { ACCENT_PRESETS, applyAccentColor, DEFAULT_ACCENT, type AccentId } from "../../../lib/theme";
  import ModoToggle from "../../ModoToggle.svelte";

  let { themeMode = "sistema", setThemeMode = () => {} }: {
    themeMode?: string;
    setThemeMode?: (mode: string) => void;
  } = $props();

  let accentColor = $state(DEFAULT_ACCENT);

  $effect(() => {
    void loadAppSettings().then(settings => {
      accentColor = settings.accentColor || DEFAULT_ACCENT;
      applyAccentColor(accentColor);
    });
    const unsubscribe = onAppSettingsChange(settings => {
      accentColor = settings.accentColor || DEFAULT_ACCENT;
      applyAccentColor(accentColor);
    });
    return unsubscribe;
  });

  function changeTheme(mode: string) {
    if (!["sistema", "claro", "oscuro"].includes(mode)) return;
    setThemeMode(mode);
    void saveAppSettings({ ...getAppSettings(), theme: mode });
  }

  function changeAccent(color: AccentId) {
    accentColor = color;
    applyAccentColor(color);
    void saveAppSettings({ ...getAppSettings(), accentColor: color });
  }
</script>

<section class="settings-card">
  <header class="card-heading">
    <h2>{t("appearance.title")}</h2>
    <p>{t("appearance.description")}</p>
  </header>

  <div class="setting-block">
    <h3>{t("appearance.theme")}</h3>
    <ModoToggle
      grande
      valor={themeMode}
      etiquetaGrupo={t("appearance.theme")}
      onchange={changeTheme}
      opciones={[
        { id: "claro", etiqueta: t("ajustes.tab.temaClaro") },
        { id: "oscuro", etiqueta: t("ajustes.tab.temaOscuro") },
        { id: "sistema", etiqueta: t("ajustes.tab.temaSistema") },
      ]}
    />
  </div>

  <div class="setting-block">
    <h3>{t("appearance.accent")}</h3>
    <p>{t("appearance.accentDescription")}</p>
    <div class="accent-options" role="group" aria-label={t("appearance.accent")}>
      {#each ACCENT_PRESETS as preset (preset.id)}
        <button
          type="button"
          class="accent-option"
          class:selected={accentColor === preset.id}
          style="--sw-dark:{preset.dark.color};--sw-light:{preset.light.color}"
          aria-label={t(preset.label as Clave)}
          aria-pressed={accentColor === preset.id}
          title={t(preset.label as Clave)}
          onclick={() => changeAccent(preset.id)}
        ><span></span></button>
      {/each}
    </div>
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
  .card-heading p, .setting-block p { margin: 0.35rem 0 0; color: var(--text-secondary); font-size: 0.82rem; }
  .setting-block { display: grid; gap: 0.65rem; margin-top: 1.1rem; }
  .setting-block h3 { margin: 0; color: var(--text-primary); font-size: 0.88rem; }
  .accent-options { display: flex; flex-wrap: wrap; gap: 0.65rem; }
  .accent-option {
    display: grid;
    width: 32px;
    height: 32px;
    padding: 3px;
    place-items: center;
    border: 1px solid var(--border);
    border-radius: 50%;
    background: var(--surface);
    cursor: pointer;
  }
  .accent-option span {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: var(--sw-light);
  }
  :global([data-theme="dark"]) .accent-option span { background: var(--sw-dark); }
  .accent-option.selected { border-color: var(--primary-color); box-shadow: 0 0 0 2px var(--primary-light); }
</style>
