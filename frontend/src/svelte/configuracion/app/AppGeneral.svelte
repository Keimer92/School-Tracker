<script lang="ts">
  import type { Snippet } from "svelte";
  import { t } from "../../../lib/i18n.svelte";
  import AppAppearance from "./AppAppearance.svelte";
  import AppColors from "./AppColors.svelte";
  import AppLanguage from "./AppLanguage.svelte";
  import AppTransparency from "./AppTransparency.svelte";
  import BrowserPicker from "../../BrowserPicker.svelte";
  import SettingsCard from "../SettingsCard.svelte";

  let { themeMode = "sistema", setThemeMode = () => {}, extraCard }: {
    themeMode?: string;
    setThemeMode?: (mode: string) => void;
    /** Optional card appended to the grid (the Notas input-mode toggle lives in
     *  ConfiguracionPage.svelte and is rendered here inside the General page). */
    extraCard?: Snippet;
  } = $props();
</script>

<div class="app-general-page">
  <header class="general-head">
    <h1>{t("cfg.sec.general")}</h1>
    <p>{t("cfg.desc.general")}</p>
  </header>

  <!--
    Rejilla equilibrada de 6 columnas (diseño macOS de Ajustes):
    - 2 tarjetas altas (Apariencia y Resaltado): ocupan 3 columnas cada una.
    - 3 tarjetas bajas (Color Sexo, Navegador e Idioma): ocupan 2 columnas cada una.
  -->
  <div class="cfg-config-grid">
    <div class="cfg-col-alto">
      <AppAppearance {themeMode} {setThemeMode} />
    </div>

    <div class="cfg-col-alto">
      <AppColors soloResaltado />
    </div>

    <div class="cfg-col-bajo">
      <AppColors soloSexo />
    </div>

    <div class="cfg-col-bajo">
      <SettingsCard
        title={t("nav.titulo")}
        description={t("nav.desc")}
        accent="var(--info)"
        icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.7 2.5 15.3 0 18M12 3c-2.5 2.7-2.5 15.3 0 18"/></svg>'
      >
        <BrowserPicker />
      </SettingsCard>
    </div>

    <div class="cfg-col-bajo">
      <AppLanguage />
    </div>

    <div class="cfg-col-full">
      <AppTransparency />
    </div>

    {#if extraCard}
      <div class="cfg-col-full">
        {@render extraCard()}
      </div>
    {/if}
  </div>
</div>

<style>
  .app-general-page {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    width: 100%;
  }

  .general-head h1 {
    margin: 0;
    color: var(--text-primary);
    font-size: 1.35rem;
    font-weight: 700;
    letter-spacing: -0.02em;
  }

  .general-head p {
    margin: 0.3rem 0 0;
    color: var(--text-secondary);
    font-size: 0.84rem;
  }

  .cfg-config-grid {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 1rem;
    align-items: stretch;
  }

  .cfg-col-alto {
    grid-column: span 3;
    display: flex;
    flex-direction: column;
  }

  .cfg-col-bajo {
    grid-column: span 2;
    display: flex;
    flex-direction: column;
  }

  .cfg-col-full {
    grid-column: span 6;
    display: flex;
    flex-direction: column;
  }

  .cfg-col-alto > :global(.settings-card),
  .cfg-col-bajo > :global(.settings-card),
  .cfg-col-full > :global(.settings-card) {
    height: 100%;
  }

  @media (max-width: 1100px) {
    .cfg-config-grid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .cfg-col-alto,
    .cfg-col-bajo {
      grid-column: span 1;
    }
    .cfg-col-full {
      grid-column: span 2;
    }
  }

  @media (max-width: 640px) {
    .cfg-config-grid {
      grid-template-columns: 1fr;
    }
    .cfg-col-alto,
    .cfg-col-bajo {
      grid-column: span 1;
    }
    .cfg-col-full {
      grid-column: span 1;
    }
  }
</style>
