<script lang="ts">
  import { onMount } from "svelte";
  import { bridge } from "../../../lib/bridge";
  import { t } from "../../../lib/i18n.svelte";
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

<section class="settings-card">
  <header>
    <h2>{t("ajustes.notif.titulo")}</h2>
    <p>{t("ajustes.notif.desc")}</p>
  </header>
  <div class="permission-row">
    <span>{enabled ? t("ajustes.notif.activadas") : t("ajustes.notif.desactivadas")}</span>
    <button class="btn-mac btn-ghost" type="button" onclick={manageNotifications}>
      {enabled ? t("ajustes.notif.abrirAjustes") : t("ajustes.notif.activar")}
    </button>
  </div>
</section>

{#if isAndroid}
  <NotificacionesPage />
{/if}

<style>
  .settings-card {
    padding: 1.1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  header h2 { margin: 0; color: var(--text-primary); font-size: 1rem; }
  header p { margin: 0.35rem 0 0; color: var(--text-secondary); font-size: 0.82rem; }
  .permission-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0.75rem; margin-top: 1rem; color: var(--text-primary); font-size: 0.84rem; }
</style>
