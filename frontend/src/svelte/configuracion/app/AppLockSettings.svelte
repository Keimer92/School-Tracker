<script lang="ts">
  import { appLock, GRACE_OPCIONES, NEVER_GRACE } from "../../../lib/appLock.svelte";
  import { touchShield, SHIELD_OPCIONES, NEVER_SHIELD } from "../../../lib/touchShield.svelte";
  import { bridge } from "../../../lib/bridge";
  import { portalToBody } from "../../../lib/portalToBody";
  import { t } from "../../../lib/i18n.svelte";
  import SelectMac from "../../SelectMac.svelte";
  import SettingsCard from "../SettingsCard.svelte";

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

  // `$derived` because the labels follow the language: a `const` would freeze
  // them at the wording of app start.
  const opcionesRetardo = $derived(
    GRACE_OPCIONES.map((seg) => ({
      id: seg,
      nombre:
        seg === NEVER_GRACE
          ? t("applock.nunca")
          : seg >= 60
            ? t("applock.minutos", { n: seg / 60 })
            : t("applock.segundos", { n: seg }),
    })),
  );

  async function cambiarRetardo(valor: string) {
    const seg = Number(valor);
    if (!(await appLock.setDelay(seg))) return;
    const etiqueta = opcionesRetardo.find((o) => Number(o.id) === seg)?.nombre ?? "";
    await bridge.emit("show-toast", {
      message: t("applock.retardoAjustado", { t: etiqueta }),
      type: "success",
    });
  }

  const opcionesEscudo = $derived(
    SHIELD_OPCIONES.map((seg) => ({
      id: seg,
      nombre:
        seg === NEVER_SHIELD
          ? t("applock.nunca")
          : seg >= 60
            ? t("applock.minutos", { n: seg / 60 })
            : t("applock.segundos", { n: seg }),
    })),
  );

  async function cambiarRetardoEscudo(valor: string) {
    const seg = Number(valor);
    if (!touchShield.setDelay(seg)) return;
    const etiqueta = opcionesEscudo.find((o) => Number(o.id) === seg)?.nombre ?? "";
    await bridge.emit("show-toast", {
      message: t("shield.retardoAjustado", { t: etiqueta }),
      type: "success",
    });
  }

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

<SettingsCard
  title={t("applock.tituloAjustes")}
  description={t("applock.desc")}
  accent="var(--primary-color)"
  icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/></svg>'
>
  {#if appLock.enabled}
    <p class="lock-status">
      {t("applock.tipo")}: {appLock.type === "pin" ? t("applock.pin") : t("applock.patron")}
    </p>
    <div class="lock-delay">
      <span class="lock-delay-label">{t("applock.tras")}</span>
      <SelectMac
        label=""
        value={String(appLock.graceSeconds)}
        options={opcionesRetardo}
        onchange={cambiarRetardo}
      />
      <p class="lock-delay-hint">{t("applock.trasDesc")}</p>
    </div>
    <div class="lock-actions">
      <button class="btn-mac btn-danger" type="button" onclick={() => openModal("disable")}>{t("applock.desactivar")}</button>
      <button class="btn-mac btn-primary" type="button" onclick={() => { mode = appLock.type ?? "pin"; openModal("create"); }}>{t("applock.cambiar")}</button>
      <button class="btn-mac btn-info" type="button" onclick={() => appLock.lock()}>{t("applock.bloquearAhora")}</button>
      <button class="btn-mac btn-ghost" type="button" onclick={() => { mode = appLock.type ?? "pin"; openModal("recover"); }}>{t("applock.olvide")}</button>
    </div>
  {:else}
    <div class="lock-actions">
      <button class="btn-mac btn-ghost" type="button" onclick={() => { mode = "pin"; openModal("create"); }}>{t("applock.usarPin")}</button>
      <button class="btn-mac btn-ghost" type="button" onclick={() => { mode = "pattern"; openModal("create"); }}>{t("applock.usarPatron")}</button>
    </div>
  {/if}

  <!--
    Touch shield: independent from the app lock. It is the "slide to unlock"
    overlay that blocks accidental taps, so its delay lives here next to the
    other lock timing instead of in a section of its own.
  -->
  <div class="lock-separator"></div>
  <div class="lock-delay">
    <span class="lock-delay-label">{t("shield.tras")}</span>
    <SelectMac
      label=""
      value={String(touchShield.delaySeconds)}
      options={opcionesEscudo}
      onchange={cambiarRetardoEscudo}
    />
    <p class="lock-delay-hint">{t("shield.trasDesc")}</p>
  </div>
</SettingsCard>

{#if modalOpen}
  <div use:portalToBody class="lock-overlay" role="dialog" aria-modal="true" aria-labelledby="lock-title">
    <div class="lock-dialog">
      <h2 id="lock-title">
        {confirming
          ? t("applock.confirmar")
          : action === "disable"
            ? t("applock.desactivar")
            : action === "recover"
              ? t("applock.olvide")
              : t("applock.crear")}
      </h2>
      <p class="lock-description">
        {confirming
          ? t("applock.repite")
          : action === "disable"
            ? t("applock.ingresaActual")
            : action === "recover"
              ? (firstEntry === "" ? t("applock.ingresaRecovery") : t("applock.repite"))
              : (mode === "pin" ? t("applock.ingresaPin") : t("applock.ingresaPatron"))}
      </p>

      {#if (action === "create" || action === "recover") && !confirming}
        <input class="recovery-input" type="text" placeholder={t("applock.recoveryPlaceholder")} bind:value={recovery} />
      {/if}

      <div class="input-dots" aria-label={`${input.length} characters entered`}>
        {#each Array(Math.max(4, input.length)) as _, index}
          <span class="dot" class:filled={index < input.length}></span>
        {/each}
      </div>

      {#if inputType === "pin"}
        <div class="keypad">
          {#each ["1", "2", "3", "4", "5", "6", "7", "8", "9", "", "0", "⌫"] as key}
            {#if key === ""}
              <span></span>
            {:else}
              <button
                class="key"
                type="button"
                aria-label={key === "⌫" ? "Delete" : key}
                onclick={() => (key === "⌫" ? (input = input.slice(0, -1)) : addDigit(key))}
              >
                {key}
              </button>
            {/if}
          {/each}
        </div>
      {:else}
        <div class="pattern-grid" role="group" aria-label={t('applock.ariaPatron')} onpointerup={() => (dragging = false)} onpointerleave={() => (dragging = false)}>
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
        <button class="btn-mac btn-ghost" type="button" onclick={() => (modalOpen = false)}>{t("comun.cancelar")}</button>
        <button class="btn-mac btn-primary" type="button" disabled={busy} onclick={submit}>{t("comun.aceptar")}</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .lock-status { margin: 0 0 0.75rem; color: var(--text-secondary); font-size: 0.84rem; }
  .lock-separator { height: 1px; margin: 1rem 0; background: var(--border); }
  .lock-delay { display: flex; flex-direction: column; gap: 0.4rem; margin-bottom: 0.85rem; }
  .lock-delay-label {
    font-size: 0.6rem;
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--text-muted);
  }
  .lock-delay-hint { margin: 0; color: var(--text-secondary); font-size: 0.78rem; }
  .lock-actions { display: flex; flex-wrap: wrap; gap: 0.55rem; }
  .lock-overlay {
    position: fixed;
    inset: 0;
    z-index: 200000;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 1rem;
    background: var(--modal-overlay);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  .lock-dialog {
    display: flex;
    width: min(360px, 92vw);
    max-height: 85dvh;
    flex-direction: column;
    gap: 0.75rem;
    overflow-y: auto;
    padding: 1.25rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    box-shadow: var(--shadow-lg);
    text-align: center;
  }
  .lock-dialog h2 { margin: 0; color: var(--text-primary); font-size: 1.15rem; font-weight: 700; }
  .lock-description, .lock-hint { margin: 0; color: var(--text-secondary); font-size: 0.82rem; }
  .recovery-input {
    width: 100%;
    box-sizing: border-box;
    padding: 0.6rem 0.75rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font-size: 0.88rem;
  }
  .input-dots { display: flex; justify-content: center; gap: 0.55rem; }
  .input-dots .dot { width: 10px; height: 10px; border: 2px solid var(--border); border-radius: 50%; background: transparent; }
  .input-dots .dot.filled { border-color: var(--primary-color); background: var(--primary-color); }
  .keypad { display: grid; max-width: 240px; grid-template-columns: repeat(3, 1fr); gap: 0.5rem; margin: 0 auto; width: 100%; }
  .key {
    height: 46px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-tertiary);
    color: var(--text-primary);
    font-size: 1.2rem;
    font-weight: 600;
    cursor: pointer;
  }
  .key:active { transform: translateY(1px); }
  .pattern-grid { display: grid; width: 200px; height: 200px; grid-template-columns: repeat(3, 1fr); gap: 0.6rem; margin: 0 auto; touch-action: none; }
  .pattern-dot { width: 100%; aspect-ratio: 1; border: 2px solid var(--border); border-radius: 50%; background: var(--bg-tertiary); cursor: pointer; }
  .pattern-dot.active { border-color: var(--primary-color); background: var(--primary-color); }
  .lock-error { margin: 0; color: var(--danger); font-size: 0.84rem; }
  .dialog-actions { display: flex; justify-content: center; gap: 0.55rem; margin-top: 0.25rem; }
</style>
