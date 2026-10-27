<script lang="ts">
  import { t } from "../../../lib/i18n.svelte";
  import AppAppearance from "./AppAppearance.svelte";
  import AppColors from "./AppColors.svelte";
  import AppLanguage from "./AppLanguage.svelte";
  import BrowserPicker from "../../BrowserPicker.svelte";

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
    <section class="settings-card">
      <header>
        <h2>{t("nav.titulo")}</h2>
        <p>{t("nav.desc")}</p>
      </header>
      <div class="browser-picker"><BrowserPicker /></div>
    </section>
  </div>
</div>

<style>
  .app-general-page { display: grid; gap: 1rem; width: 100%; }
  .app-general-page > header h1 { margin: 0; color: var(--text-primary); font-size: 1.35rem; }
  .app-general-page > header p { margin: 0.3rem 0 0; color: var(--text-secondary); font-size: 0.84rem; }
  .settings-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 360px), 1fr)); gap: 0.85rem; }
  .settings-card {
    padding: 1.1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  .settings-card header h2 { margin: 0; color: var(--text-primary); font-size: 1rem; }
  .settings-card header p { margin: 0.35rem 0 0; color: var(--text-secondary); font-size: 0.82rem; }
  .browser-picker { margin-top: 1rem; }
</style>