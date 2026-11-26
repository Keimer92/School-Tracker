<script lang="ts">
  import { onMount } from "svelte";
  import { bridge } from "../lib/bridge";
  import { t } from "../lib/i18n.svelte";
  import { onDataChange } from "../lib/autoSync";
  import type { CategoryItem } from "./CategoryTabContent.svelte";
  import { numeroAnioLectivo } from "../lib/catalogo";

  /**
   * Global reminder shown whenever the active school year is not the newest
   * one. Activating an older year is allowed (analysis); this banner makes it
   * impossible to mistake the data on screen for the current school year.
   */
  let anos = $state<CategoryItem[]>([]);
  let cargando = $state(false);

  function anioDe(nombre: string): number {
    return numeroAnioLectivo(nombre);
  }

  const activo = $derived(anos.find((a) => a.activo));
  const reciente = $derived(
    anos.length > 0
      ? [...anos].sort((a, b) => anioDe(b.nombre) - anioDe(a.nombre))[0]
      : undefined
  );
  const mostrar = $derived(!!activo && !!reciente && activo.id !== reciente.id);

  async function cargar() {
    try {
      anos = await bridge.invoke<CategoryItem[]>("get_anos") ?? [];
    } catch (e) {
      console.error("[SchoolYearBanner] could not load school years:", e);
    }
  }

  async function volverAlReciente() {
    if (!reciente || cargando) return;
    const ok = await bridge.dialog.ask(
      t("anioBanner.confirmar", { n: reciente.nombre }),
      {
        title: t("anioBanner.titulo"),
        kind: "info",
        okLabel: t("anioBanner.accion", { n: reciente.nombre }),
        cancelLabel: t("comun.cancelar"),
      }
    );
    if (!ok) return;
    cargando = true;
    try {
      await bridge.invoke("set_active_ano", { id: reciente.id });
      onDataChange("ano_lectivo");
      await bridge.emit("catalog-updated");
      await cargar();
      await bridge.emit("show-toast", {
        message: t("anioBanner.activado", { n: reciente.nombre }),
        type: "success",
      });
    } catch (e) {
      console.error("[SchoolYearBanner] could not activate school year:", e);
      await bridge.emit("show-toast", {
        message: t("anioBanner.error", { e: String(e) }),
        type: "error",
      });
    } finally {
      cargando = false;
    }
  }

  onMount(() => {
    void cargar();
    const unsubs: (() => void)[] = [];
    void Promise.all([
      bridge.on("catalog-updated", () => void cargar()),
      bridge.on("schooltracker-sync", () => void cargar()),
    ]).then((fns) => unsubs.push(...fns));
    const alEnfocar = () => void cargar();
    window.addEventListener("focus", alEnfocar);
    return () => {
      unsubs.forEach((unsub) => unsub());
      window.removeEventListener("focus", alEnfocar);
    };
  });
</script>

{#if mostrar && activo && reciente}
  <div class="anio-banner" role="status" aria-live="polite">
    <span class="anio-banner-ico" aria-hidden="true">
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
        <circle cx="12" cy="12" r="9" />
        <path d="M12 7.5v5l3 1.8" />
      </svg>
    </span>
    <span class="anio-banner-texto">
      <strong>{t("anioBanner.titulo")}</strong>
      <span>{t("anioBanner.mensaje", { activo: activo.nombre, reciente: reciente.nombre })}</span>
    </span>
    <button class="anio-banner-btn" type="button" disabled={cargando} onclick={volverAlReciente}>
      {cargando ? t("anioBanner.activando") : t("anioBanner.accion", { n: reciente.nombre })}
    </button>
  </div>
{/if}

<style>
  .anio-banner {
    display: flex;
    align-items: center;
    gap: 0.65rem;
    flex: 0 0 auto;
    margin-bottom: 0.75rem;
    padding: 0.6rem 0.75rem;
    border: 1px solid color-mix(in srgb, var(--warning) 45%, var(--border));
    border-radius: var(--radius);
    background: color-mix(in srgb, var(--warning) 10%, var(--bg-elevated));
    color: var(--text-primary);
    box-shadow: var(--shadow-sm);
  }
  .anio-banner-ico {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 auto;
    width: 26px;
    height: 26px;
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--warning) 16%, transparent);
    color: var(--warning);
  }
  .anio-banner-ico svg { width: 16px; height: 16px; }
  .anio-banner-texto {
    display: flex;
    flex: 1 1 auto;
    flex-wrap: wrap;
    gap: 0.1rem 0.5rem;
    min-width: 0;
    font-size: 0.78rem;
  }
  .anio-banner-texto strong { color: var(--warning); font-weight: 650; }
  .anio-banner-btn {
    flex: 0 0 auto;
    padding: 0.35rem 0.7rem;
    border: 1px solid var(--border-light);
    border-radius: var(--radius-sm);
    background: var(--surface);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.74rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .anio-banner-btn:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--warning); }
  .anio-banner-btn:disabled { opacity: 0.6; cursor: default; }
  @media (max-width: 600px) {
    .anio-banner { align-items: flex-start; flex-wrap: wrap; }
    .anio-banner-btn { margin-left: 2.1rem; }
  }
</style>
