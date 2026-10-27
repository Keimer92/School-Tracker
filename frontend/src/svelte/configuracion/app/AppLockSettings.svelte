<script lang="ts">
  import { appLock } from "../../../lib/appLock.svelte";
  import { bridge } from "../../../lib/bridge";
  import { portalToBody } from "../../../lib/portalToBody";
  import { t } from "../../../lib/i18n.svelte";

  type LockMode = "pin" | "pattern";
  type LockAction = "create" | "disable" | "recover";

  let modalOpen = $state(false);
  let mode = $state<LockMode>("pin");
  let action = $state<LockAction>("create");
  let confirming = $state(false);
  let firstEntry = $state("");
  let input = $state("");
  let recovery = $state("");
  let error = $state("");
  let busy = $state(false);
  let dragging = $state(false);

  const inputType = $derived(action === "disable" ? appLock.type ?? "pin" : mode);

  function openModal(nextAction: LockAction) {
    action = nextAction;
    confirming = false;
    firstEntry = "";
    input = "";
    recovery = "";
    error = "";
    modalOpen = true;
  }

  async function submit() {
    if (busy) return;
    busy = true;
    error = "";

    try {
      if (action === "disable") {
        const result = await appLock.disable(input);
        if (!result.ok) {
          error = result.error ?? t("applock.errorGenerico");
        } else {
          modalOpen = false;
          await bridge.emit("show-toast", { message: t("applock.desactivado"), type: "success" });
        }
        return;
      }

      if (input.length < 4) {
        error = t("applock.min");
        return;
      }
      if (action === "recover" && recovery.trim() === "") {
        error = t("applock.recoveryRequired");
        return;
      }
      if (!confirming) {
        firstEntry = input;
        input = "";
        confirming = true;
        return;
      }
      if (input !== firstEntry) {
        error = t("applock.noCoincide");
        firstEntry = "";
        input = "";
        confirming = false;
        await bridge.emit("show-toast", { message: error, type: "error" });
        return;
      }

      const result = action === "recover"
        ? await appLock.resetWithRecovery(recovery, mode, input)
        : await appLock.setCredential(mode, input, recovery);
      if (!result.ok) {
        error = result.error ?? t("applock.errorGenerico");
        return;
      }

      modalOpen = false;
      await bridge.emit("show-toast", {
        message: t(action === "recover" ? "applock.restablecido" : "applock.activado"),
        type: "success",
      });
    } catch (cause) {
      console.error("Could not update app lock:", cause);
      error = String(cause);
    } finally {
      busy = false;
    }
  }

  function addDigit(digit: string) {
    if (input.length < 6) input += digit;
  }

  function startPattern(event: PointerEvent) {
    if (!dragging) input = "";
    dragging = true;
    const target = event.target as HTMLElement;
    const index = target.dataset.idx;
    if (index !== undefined && !input.includes(index)) input += index;
    target.setPointerCapture?.(event.pointerId);
  }

  function movePattern(event: PointerEvent) {
    if (!dragging) return;
    const target = document.elementFromPoint(event.clientX, event.clientY);
    const index = target instanceof HTMLElement ? target.dataset.idx : undefined;
    if (index !== undefined && !input.includes(index)) input += index;
  }
</script>

<section class="settings-card">
  <header>
    <h2>{t("applock.tituloAjustes")}</h2>
    <p>{t("applock.desc")}</p>
  </header>

  {#if appLock.enabled}
    <p class="lock-status">
      {t("applock.tipo")}: {appLock.type === "pin" ? t("applock.pin") : t("applock.patron")}
    </p>
    <div class="lock-actions">
      <button class="btn-mac btn-ghost" type="button" onclick={() => openModal("disable")}>{t("applock.desactivar")}</button>
      <button class="btn-mac btn-ghost" type="button" onclick={() => { mode = appLock.type ?? "pin"; openModal("create"); }}>{t("applock.cambiar")}</button>
      <button class="btn-mac btn-ghost" type="button" onclick={() => appLock.lock()}>{t("applock.bloquearAhora")}</button>
      <button class="btn-mac btn-ghost" type="button" onclick={() => { mode = appLock.type ?? "pin"; openModal("recover"); }}>{t("applock.olvide")}</button>
    </div>
  {:else}
    <div class="lock-actions">
      <button class="btn-mac btn-ghost" type="button" onclick={() => { mode = "pin"; openModal("create"); }}>{t("applock.usarPin")}</button>
      <button class="btn-mac btn-ghost" type="button" onclick={() => { mode = "pattern"; openModal("create"); }}>{t("applock.usarPatron")}</button>
    </div>
  {/if}
</section>

{#if modalOpen}
  <div use:portalToBody class="lock-overlay" role="dialog" aria-modal="true" aria-labelledby="lock-title">
    <div class="lock-dialog">
      <h2 id="lock-title">
        {action === "disable" ? t("applock.desactivar") : confirming ? t("applock.confirmar") : action === "recover" ? t("applock.olvide") : t("applock.crear")}
      </h2>
      <p class="lock-description">
        {confirming
          ? t("applock.repite")
          : action === "disable"
            ? t("applock.ingresaActual")
            : action === "recover"
              ? t("applock.ingresaRecovery")
              : mode === "pin"
                ? t("applock.ingresaPin")
                : t("applock.ingresaPatron")}
      </p>

      {#if action === "create" && !confirming}
        <input class="recovery-input" type="text" placeholder={t("applock.recoveryPlaceholder")} bind:value={recovery} />
      {/if}
      {#if action === "recover" && !confirming}
        <input class="recovery-input" type="text" placeholder={t("applock.recoveryPlaceholder")} bind:value={recovery} />
      {/if}

      <div class="input-dots" aria-label={`${input.length} characters entered`}>
        {#each Array(Math.max(4, input.length)) as _, index}
          <span class:filled={index < input.length}></span>
        {/each}
      </div>

      {#if inputType === "pin"}
        <div class="keypad">
          {#each ["1", "2", "3", "4", "5", "6", "7", "8", "9", "", "0", "⌫"] as key}
            {#if key === ""}
              <span></span>
            {:else}
              <button class="key" type="button" aria-label={key === "⌫" ? "Delete" : key} onclick={() => key === "⌫" ? input = input.slice(0, -1) : addDigit(key)}>
                {key}
              </button>
            {/if}
          {/each}
        </div>
      {:else}
        <div class="pattern-grid" role="group" aria-label="Unlock pattern" onpointerup={() => dragging = false} onpointerleave={() => dragging = false}>
          {#each Array(9) as _, index}
            <button
              type="button"
              class="pattern-dot"
              class:active={input.includes(String(index))}
              data-idx={index}
              aria-label={`Pattern point ${index + 1}`}
              onpointerdown={startPattern}
              onpointermove={movePattern}
            ></button>
          {/each}
        </div>
        <p class="lock-hint">{t("applock.patronHint")}</p>
      {/if}

      {#if error}<p class="lock-error" role="alert">{error}</p>{/if}
      <div class="dialog-actions">
        <button class="btn-mac btn-ghost" type="button" onclick={() => modalOpen = false}>{t("comun.cancelar")}</button>
        <button class="btn-mac btn-primary" type="button" disabled={busy} onclick={submit}>{t("comun.aceptar")}</button>
      </div>
    </div>
  </div>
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
  .lock-status { color: var(--text-secondary); font-size: 0.84rem; }
  .lock-actions { display: flex; flex-wrap: wrap; gap: 0.55rem; margin-top: 1rem; }
  .lock-overlay {
    position: fixed;
    inset: 0;
    z-index: 200000;
    display: grid;
    padding: 1rem;
    place-items: center;
    background: var(--modal-overlay);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  .lock-dialog {
    display: flex;
    width: min(360px, 100%);
    max-height: 85vh;
    flex-direction: column;
    gap: 0.75rem;
    overflow-y: auto;
    padding: 1.2rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    box-shadow: var(--shadow-lg);
    text-align: center;
  }
  .lock-dialog h2 { margin: 0; color: var(--text-primary); font-size: 1.1rem; }
  .lock-description, .lock-hint { margin: 0; color: var(--text-secondary); font-size: 0.82rem; }
  .recovery-input { padding: 0.6rem; border: 1px solid var(--border); border-radius: var(--radius-sm); background: var(--bg-tertiary); color: var(--text-primary); }
  .input-dots { display: flex; justify-content: center; gap: 0.55rem; }
  .input-dots span { width: 10px; height: 10px; border: 2px solid var(--border); border-radius: 50%; }
  .input-dots span.filled { border-color: var(--primary-color); background: var(--primary-color); }
  .keypad { display: grid; max-width: 240px; grid-template-columns: repeat(3, 1fr); gap: 0.5rem; margin: 0 auto; }
  .key { height: 46px; border: 1px solid var(--border); border-radius: var(--radius); background: var(--bg-tertiary); color: var(--text-primary); font-size: 1.15rem; }
  .key:active { transform: translateY(1px); }
  .pattern-grid { display: grid; width: 200px; height: 200px; grid-template-columns: repeat(3, 1fr); gap: 0.6rem; margin: 0 auto; touch-action: none; }
  .pattern-dot { width: 100%; aspect-ratio: 1; border: 2px solid var(--border); border-radius: 50%; background: var(--bg-tertiary); }
  .pattern-dot.active { border-color: var(--primary-color); background: var(--primary-color); }
  .lock-error { margin: 0; color: var(--danger); font-size: 0.84rem; }
  .dialog-actions { display: flex; justify-content: center; gap: 0.55rem; }
</style>
