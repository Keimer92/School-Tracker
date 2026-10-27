<script lang="ts">
  import { t } from "../../../lib/i18n.svelte";
  import AppAppearance from "./AppAppearance.svelte";
  import AppColors from "./AppColors.svelte";
  import AppLanguage from "./AppLanguage.svelte";
  import BrowserPicker from "../../BrowserPicker.svelte";
  import SettingsCard from "../SettingsCard.svelte";

  let { themeMode = "sistema", setThemeMode = () => {} }: {
    themeMode?: string;
    setThemeMode?: (mode: string) => void;
  } = $props();
</script>

<div class="app-general-page">
  <header>
    <h1>{t("cfg.sec.general")}</h1>
    <p>{t("cfg.desc.general")}</p>
  </header>

  <div class="settings-grid">
    <AppAppearance {themeMode} {setThemeMode} />
    <AppColors />
    <AppLanguage />
    <SettingsCard
      title={t("nav.titulo")}
      description={t("nav.desc")}
      accent="var(--info)"
      icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.7 2.5 15.3 0 18M12 3c-2.5 2.7-2.5 15.3 0 18"/></svg>'
    >
      <BrowserPicker />
    </SettingsCard>
  </div>
</div>

<style>
  .app-general-page { display: grid; gap: 1rem; width: 100%; }
  .app-general-page > header h1 { margin: 0; color: var(--text-primary); font-size: 1.35rem; }
  .app-general-page > header p { margin: 0.3rem 0 0; color: var(--text-secondary); font-size: 0.84rem; }
  .settings-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 360px), 1fr)); gap: 0.85rem; }
</style>