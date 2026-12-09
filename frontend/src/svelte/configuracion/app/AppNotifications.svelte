<script lang="ts">
  import { onMount } from "svelte";
  import { bridge } from "../../../lib/bridge";
  import { t } from "../../../lib/i18n.svelte";
  import SettingsCard from "../SettingsCard.svelte";
  import NotificacionesPage from "../../notificaciones/NotificacionesPage.svelte";

  let enabled = $state(false);
  let isAndroid = $state(false);

  onMount(() => {
    isAndroid = /Android/i.test(navigator.userAgent);
    void refreshStatus();
  });

  async function refreshStatus() {
    try {
      enabled = await bridge.invoke<boolean>("notification_enabled");
    } catch (error) {
      console.error("Could not read notification permission status:", error);
    }
  }

  async function manageNotifications() {
    if (!enabled) {
      try {
        await bridge.invoke("gd_request_notification_permission");
      } catch (error) {
        await bridge.emit("show-toast", {
          message: t("ajustes.notif.error", { msg: String(error) }),
          type: "error",
        });
        return;
      }
      await refreshStatus();
      if (!enabled) {
        try {
          await bridge.invoke("open_notification_settings");
        } catch (error) {
          await bridge.emit("show-toast", {
            message: t("ajustes.notif.error", { msg: String(error) }),
            type: "error",
          });
        }
        return;
      }
      return;
    }

    try {
      await bridge.invoke("open_notification_settings");
    } catch (error) {
      await bridge.emit("show-toast", {
        message: t("ajustes.notif.error", { msg: String(error) }),
        type: "error",
      });
    }
  }
</script>

<SettingsCard
  title={t("ajustes.notif.titulo")}
  description={t("ajustes.notif.desc")}
  accent="var(--warning)"
  icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M18 8.5a6 6 0 1 0-12 0c0 6.5-2.5 8.5-2.5 8.5h17S18 15 18 8.5"/><path d="M13.7 20a2 2 0 0 1-3.4 0"/></svg>'
>
  <div class="permission-row">
    <span>{enabled ? t("ajustes.notif.activadas") : t("ajustes.notif.desactivadas")}</span>
    <button class="btn-mac btn-warning" type="button" onclick={manageNotifications}>
      {enabled ? t("ajustes.notif.abrirAjustes") : t("ajustes.notif.activar")}
    </button>
  </div>
</SettingsCard>

{#if isAndroid}
  <NotificacionesPage />
{/if}

<style>
  .permission-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0.75rem; color: var(--text-primary); font-size: 0.84rem; }
</style>
