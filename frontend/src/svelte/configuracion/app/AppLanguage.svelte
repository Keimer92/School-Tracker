<script lang="ts">
  import { t } from "../../../lib/i18n.svelte";
  import LanguagePicker from "../../LanguagePicker.svelte";
</script>

<section class="settings-card">
  <header>
    <h2>{t("idioma.titulo")}</h2>
    <p>{t("idioma.descripcion")}</p>
  </header>
  <LanguagePicker />
</section>

<style>
  .settings-card {
    display: grid;
    gap: 1rem;
    padding: 1.1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  h2 { margin: 0; color: var(--text-primary); font-size: 1rem; }
  p { margin: 0.35rem 0 0; color: var(--text-secondary); font-size: 0.82rem; }
</style>
