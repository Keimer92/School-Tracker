<script lang="ts">
  import { getAppSettings, loadAppSettings, onAppSettingsChange, saveAppSettings } from "../../../lib/appSettings";
  import { t } from "../../../lib/i18n.svelte";
  import type { Clave } from "../../../lib/locales/es";
  import { ACCENT_PRESETS, applyAccentColor, DEFAULT_ACCENT, type AccentId } from "../../../lib/theme";
  import SettingsCard from "../SettingsCard.svelte";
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

<SettingsCard
  title={t("appearance.title")}
  description={t("appearance.description")}
  accent="var(--primary-color)"
  icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 3.5a8.5 8.5 0 0 1 0 17"/></svg>'
>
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
</SettingsCard>

<style>
  .setting-block { display: grid; gap: 0.65rem; }
  .setting-block + .setting-block { margin-top: 1.1rem; padding-top: 0.85rem; border-top: 1px solid var(--border-light); }
  .setting-block h3 { margin: 0; color: var(--text-primary); font-size: 0.88rem; }
  .setting-block p { margin: 0; color: var(--text-secondary); font-size: 0.76rem; }
  .accent-options { display: flex; flex-wrap: wrap; gap: 0.65rem; }
  .accent-option {
    display: grid;
    width: 32px;
    height: 32px;
    padding: 3px;
    place-items: center;
    border: 2px solid transparent;
    border-radius: 50%;
    background: var(--bg-tertiary);
    cursor: pointer;
  }
  .accent-option span {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: linear-gradient(135deg, var(--sw-dark), var(--sw-light));
  }
  .accent-option.selected { border-color: var(--primary-color); box-shadow: 0 0 0 2px var(--primary-light); }
</style>
