<script lang="ts">
  /**
   * AvatarPicker — selector de avatar del usuario.
   *
   * Dos opciones, en este orden:
   *   1) grilla con los 58 avatares del pack (`lib/userAvatar.PACK_AVATARS`);
   *   2) botón para elegir una imagen del sistema (file input, se comprime).
   *
   * Guarda por correo vía `lib/userAvatar`. Si aún no hay correo (paso de
   * registro), `onPick` entrega la elección para que el padre la guarde cuando
   * se conozca el email.
   */
  import { bridge } from "../../lib/bridge";
  import { t } from "../../lib/i18n.svelte";
  import {
    PACK_AVATARS,
    avatarFileToDataUrl,
    clearAvatar,
    getUserAvatar,
    saveCustomAvatar,
    savePackAvatar,
    type AvatarValue,
  } from "../../lib/userAvatar";

  let {
    email,
    size = 44,
    onChanged,
    onPick,
  }: {
    email?: string;
    size?: number;
    onChanged?: () => void;
    onPick?: (value: AvatarValue | null) => void;
  } = $props();

  let inputEl: HTMLInputElement | undefined = $state(undefined);
  let seleccion = $state<AvatarValue | null>(null);
  let procesando = $state(false);

  $effect(() => {
    seleccion = getUserAvatar(email);
  });

  function elegirPack(url: string) {
    seleccion = { source: "pack", value: url };
    if (email) savePackAvatar(email, url);
    onPick?.(seleccion);
    onChanged?.();
  }

  async function alCambiar(event: Event) {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = "";
    if (!file || !email) {
      if (file && !email) await bridge.emit("show-toast", { message: t("avatar.needEmail"), type: "info" });
      return;
    }
    if (!file.type.startsWith("image/")) {
      await bridge.emit("show-toast", { message: t("avatar.invalid"), type: "error" });
      return;
    }
    procesando = true;
    try {
      const dataUrl = await avatarFileToDataUrl(file);
      if (!saveCustomAvatar(email, dataUrl)) throw new Error("storage");
      seleccion = { source: "custom", value: dataUrl };
      onPick?.(seleccion);
      onChanged?.();
      await bridge.emit("show-toast", { message: t("avatar.saved"), type: "success" });
    } catch (error) {
      console.error("[AvatarPicker]", error);
      await bridge.emit("show-toast", { message: t("avatar.error"), type: "error" });
    } finally {
      procesando = false;
    }
  }

  function quitar() {
    if (email) clearAvatar(email);
    seleccion = null;
    onPick?.(null);
    onChanged?.();
  }
</script>

<div class="avatar-picker">
  <div class="avatar-picker-top">
    <span class="avatar-preview" class:con-foto={!!seleccion} style="--avatar-size:{size}px">
      {#if seleccion}
        <img src={seleccion.value} alt="" />
      {:else}
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="8" r="3.3" /><path d="M5 20a7 7 0 0 1 14 0" /></svg>
      {/if}
    </span>
    <div class="avatar-picker-actions">
      <span class="avatar-picker-label">{t("avatar.choose")}</span>
      <div class="avatar-picker-btns">
        <button type="button" class="btn-mac btn-ghost avatar-btn" disabled={procesando} onclick={() => inputEl?.click()}>
          {procesando ? t("avatar.saving") : t("avatar.fromFile")}
        </button>
        {#if seleccion}
          <button type="button" class="btn-mac btn-ghost avatar-btn avatar-quitar" onclick={quitar}>
            {t("avatar.remove")}
          </button>
        {/if}
      </div>
    </div>
  </div>

  <div class="avatar-grid scrollbar-compact-y">
    {#each PACK_AVATARS as url, i (url)}
      <button
        type="button"
        class="avatar-option"
        class:selected={seleccion?.source === "pack" && seleccion.value === url}
        aria-label={t("avatar.option", { n: i + 1 })}
        aria-pressed={seleccion?.source === "pack" && seleccion.value === url}
        title={t("avatar.option", { n: i + 1 })}
        onclick={() => elegirPack(url)}
      >
        <img src={url} alt="" loading="lazy" />
      </button>
    {/each}
  </div>

  <input
    bind:this={inputEl}
    type="file"
    accept="image/*"
    class="avatar-input"
    onchange={alCambiar}
  />
</div>

<style>
  .avatar-picker {
    display: flex;
    flex-direction: column;
    gap: 0.7rem;
    min-width: 0;
  }
  .avatar-picker-top { display: flex; align-items: center; gap: 0.75rem; min-width: 0; }
  .avatar-preview {
    width: var(--avatar-size);
    height: var(--avatar-size);
    flex: 0 0 var(--avatar-size);
    display: grid;
    place-items: center;
    overflow: hidden;
    border-radius: 50%;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
  }
  .avatar-preview.con-foto { border-color: var(--primary-color); }
  .avatar-preview svg { width: 50%; height: 50%; }
  .avatar-preview img { width: 100%; height: 100%; object-fit: cover; }
  .avatar-picker-actions { display: flex; flex-direction: column; gap: 0.35rem; min-width: 0; }
  .avatar-picker-label { font-size: 0.78rem; font-weight: 600; color: var(--text-primary); }
  .avatar-picker-btns { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .avatar-btn { padding: 0 0.6rem; font-size: 0.72rem; }
  .avatar-quitar { color: var(--danger); }

  .avatar-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(46px, 1fr));
    gap: 0.4rem;
    max-height: 240px;
    overflow-y: auto;
    padding: 0.15rem;
  }
  .avatar-option {
    width: 100%;
    aspect-ratio: 1;
    padding: 0;
    overflow: hidden;
    border: 2px solid transparent;
    border-radius: 50%;
    background: var(--bg-tertiary);
    cursor: pointer;
    transition: border-color 0.15s ease;
  }
  .avatar-option:hover { border-color: var(--border-hover); }
  .avatar-option.selected { border-color: var(--primary-color); }
  .avatar-option img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .avatar-input { display: none; }
</style>
