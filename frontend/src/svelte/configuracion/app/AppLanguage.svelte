<script lang="ts">
  import { t } from "../../../lib/i18n.svelte";
  import SettingsCard from "../SettingsCard.svelte";
  import LanguagePicker from "../../LanguagePicker.svelte";
</script>

<SettingsCard
  title={t("idioma.titulo")}
  description={t("idioma.descripcion")}
  accent="var(--info)"
  icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5c2.4 2.4 3.6 5.4 3.6 8.5s-1.2 6.1-3.6 8.5c-2.4-2.4-3.6-5.4-3.6-8.5S9.6 5.9 12 3.5z"/></svg>'
>
  <LanguagePicker />
</SettingsCard>
