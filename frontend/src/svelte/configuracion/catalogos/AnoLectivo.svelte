<script lang="ts">
  import { onMount } from "svelte";
  import type { Snippet } from "svelte";
  import CategoryTabContent, { type CategoryConfig, type CategoryItem } from "../../CategoryTabContent.svelte";
  import ModalBase from "../../modales/ModalBase.svelte";
  import SelectMac from "../../SelectMac.svelte";
  import { bridge } from "../../../lib/bridge";
  import { onDataChange } from "../../../lib/autoSync";
  import { getLocale, t } from "../../../lib/i18n.svelte";
  import { type CorteDefaultPorAno } from "../../../lib/catalogo";
  import AnoCortesModal from "./AnoCortesModal.svelte";

  let { config, onConfigClick, headerExtra, accentColor }: {
    config: CategoryConfig;
    onConfigClick?: (item: CategoryItem) => void;
    headerExtra?: Snippet;
    accentColor?: string;
  } = $props();

  /**
   * School-year period, keyed by the year NAME (never by id: the protocol
   * reconciles `ano_lectivo` by name and local ids diverge between devices).
   * The backend stores it in `app_settings`, so it syncs like any other setting.
   */
  type Periodo = { inicio: string; fin: string };
  let periodos = $state<Record<string, Periodo>>({});

  onMount(async () => {
    try {
      const rows = await bridge.invoke<{ nombre: string; inicio: string; fin: string }[]>("get_periodos_ano_lectivo");
      const map: Record<string, Periodo> = {};
      for (const row of rows) {
        if (row.inicio || row.fin) map[row.nombre] = { inicio: row.inicio, fin: row.fin };
      }
      periodos = map;
    } catch (cause) {
      console.error("Could not load the school-year periods:", cause);
    }
  });

  const pad2 = (n: number) => String(n).padStart(2, "0");

  function fechaLocal(iso: string): Date | null {
    const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
    if (!m) return null;
    return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  }

  /** "1 feb" / "Feb 1" — built from local parts, never `new Date(iso)` (UTC). */
  function fmtCorto(iso: string): string {
    const d = fechaLocal(iso);
    if (!d) return "";
    return new Intl.DateTimeFormat(getLocale() === "es" ? "es-ES" : "en-US", {
      day: "numeric",
      month: "short",
    }).format(d);
  }

  function resumen(nombre: string): string {
    const p = periodos[nombre];
    if (!p || (!p.inicio && !p.fin)) return t("cfg.anio.periodo.sinPeriodo");
    return t("cfg.anio.periodo.resumen", {
      a: p.inicio ? fmtCorto(p.inicio) : "…",
      b: p.fin ? fmtCorto(p.fin) : "…",
    });
  }

  // ── Editor ────────────────────────────────────────────────────────────
  // Day + month pickers instead of `DatePickerGlass`: its calendar popup is
  // `position:absolute` and the modal body scrolls (`overflow-y:auto`), which
  // clips it. Two `SelectMac` pairs have no popup to clip and read exactly like
  // a teacher thinks ("del 1 de febrero al 18 de diciembre").
  let editorOpen = $state(false);
  let editorNombre = $state("");
  let editorYear = $state(new Date().getFullYear());
  let iniMes = $state(1);
  let iniDia = $state(1);
  let finMes = $state(12);
  let finDia = $state(31);
  let saving = $state(false);

  const MESES = $derived(
    Array.from({ length: 12 }, (_, i) => ({
      id: i + 1,
      nombre: new Intl.DateTimeFormat(getLocale() === "es" ? "es-ES" : "en-US", { month: "long" }).format(
        new Date(2024, i, 1),
      ),
    })),
  );

  const diasIni = $derived(Array.from({ length: diasEnMes(editorYear, iniMes) }, (_, i) => ({ id: i + 1, nombre: String(i + 1) })));
  const diasFin = $derived(Array.from({ length: diasEnMes(editorYear, finMes) }, (_, i) => ({ id: i + 1, nombre: String(i + 1) })));

  function diasEnMes(year: number, month: number): number {
    return new Date(year, month, 0).getDate();
  }

  function ajustarDias() {
    const maxIni = diasEnMes(editorYear, iniMes);
    if (iniDia > maxIni) iniDia = maxIni;
    const maxFin = diasEnMes(editorYear, finMes);
    if (finDia > maxFin) finDia = maxFin;
  }

  function isoDe(mes: number, dia: number): string {
    return `${editorYear}-${pad2(mes)}-${pad2(dia)}`;
  }

  function abrirEditor(item: CategoryItem) {
    const year = Number(item.nombre);
    editorYear = Number.isFinite(year) && year > 0 ? year : new Date().getFullYear();
    editorNombre = item.nombre;
    const p = periodos[item.nombre];
    iniMes = p?.inicio ? Number(p.inicio.slice(5, 7)) : 1;
    iniDia = p?.inicio ? Number(p.inicio.slice(8, 10)) : 1;
    finMes = p?.fin ? Number(p.fin.slice(5, 7)) : 12;
    finDia = p?.fin ? Number(p.fin.slice(8, 10)) : 31;
    ajustarDias();
    editorOpen = true;
  }

  function cerrarEditor() {
    if (!saving) editorOpen = false;
  }

  async function guardar() {
    const inicio = isoDe(iniMes, iniDia);
    const fin = isoDe(finMes, finDia);
    if (inicio > fin) {
      await bridge.emit("show-toast", { message: t("cfg.anio.periodo.invalido"), type: "error" });
      return;
    }
    await escribir(inicio, fin, true);
  }

  async function limpiar() {
    await escribir("", "", false);
  }

  async function escribir(inicio: string, fin: string, guardarMapa: boolean) {
    if (saving) return;
    saving = true;
    try {
      await bridge.invoke("set_periodo_ano_lectivo", { nombre: editorNombre, inicio, fin });
      const next = { ...periodos };
      if (guardarMapa) next[editorNombre] = { inicio, fin };
      else delete next[editorNombre];
      periodos = next;
      editorOpen = false;
      onDataChange("app_settings", { immediate: true });
      await bridge.emit("show-toast", { message: t("cfg.anio.periodo.guardado"), type: "success" });
    } catch (cause) {
      console.error("Could not save the school-year period:", cause);
      await bridge.emit("show-toast", { message: t("cfg.anio.periodo.error"), type: "error" });
    } finally {
      saving = false;
    }
  }

  const CALENDARIO =
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="14" height="14" aria-hidden="true"><rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/></svg>';
  const CORTE =
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="14" height="14" aria-hidden="true"><circle cx="6.5" cy="6.5" r="2.8"/><circle cx="6.5" cy="17.5" r="2.8"/><path d="M20 4.5 8.8 15.4M20 19.5 8.8 8.6"/></svg>';

  // ── Default grading period per year ─────────────────────────────────
  // The four system cortes are always available; each year stores by NAME
  // which one is preselected. `app_settings` carries the rows, so no schema
  // or sync change.
  interface CorteItem { id: number; nombre: string }
  let todosCortes = $state<CorteItem[]>([]);
  let cortesCfg = $state<CorteDefaultPorAno>({});
  let cortesAno = $state<CorteItem | null>(null);

  async function recargarCortes() {
    try {
      const [catalogo, configurados] = await Promise.all([
        bridge.invoke<CorteItem[]>("get_cortes"),
        bridge.invoke<{ nombre: string; corte: string }[]>("get_corte_default_ano"),
      ]);
      todosCortes = catalogo;
      cortesCfg = Object.fromEntries(configurados.filter(r => r.corte).map(r => [r.nombre, r.corte]));
    } catch (cause) {
      console.error("Could not load the school-year default grading period:", cause);
    }
  }

  onMount(() => {
    void recargarCortes();
    const unsub = bridge.on("cortes-ano-updated", () => { void recargarCortes(); });
    return () => { unsub.then(f => f()); };
  });

  function resumenCortes(nombre: string): string {
    const guardado = (cortesCfg[nombre] || "").trim();
    if (guardado) return guardado;
    // A year with no stored default really starts on the FIRST grading period
    // (same fallback as Notas/Evaluaciones), so show that instead of "No
    // default" — otherwise the row contradicts what the selectors actually use.
    const primero = (todosCortes[0]?.nombre || "").trim();
    return primero || t("cfg.anio.cortes.sinDefault");
  }
</script>

{#snippet anoFilaExtra(item: CategoryItem)}
  <div class="ano-fila-extra">
    <button
      type="button"
      class="btn-mac btn-ghost periodo-btn"
      onclick={() => abrirEditor(item)}
      title={t("cfg.anio.periodo.boton")}
    >
      <span class="periodo-btn-ico" aria-hidden="true">{@html CALENDARIO}</span>
      <span class="periodo-btn-txt">{resumen(item.nombre)}</span>
    </button>
    <button
      type="button"
      class="btn-mac btn-ghost periodo-btn"
      onclick={() => cortesAno = { id: item.id, nombre: item.nombre }}
      title={t("cfg.anio.cortes.boton")}
    >
      <span class="periodo-btn-ico" aria-hidden="true">{@html CORTE}</span>
      <span class="periodo-btn-txt">{resumenCortes(item.nombre)}</span>
    </button>
  </div>
{/snippet}

<CategoryTabContent {config} {onConfigClick} {headerExtra} {accentColor} rowExtra={anoFilaExtra} />

<ModalBase
  abierto={editorOpen}
  titulo={t("cfg.anio.periodo.titulo")}
  subtitulo={editorNombre}
  onCerrar={cerrarEditor}
  ancho="440px"
>
  <div class="periodo-modal">
    <p class="periodo-desc">{t("cfg.anio.periodo.desc")}</p>

    <div class="periodo-grupos">
      <div class="periodo-grupo">
        <span class="periodo-label">{t("cfg.anio.periodo.inicio")}</span>
        <div class="periodo-fila">
          <div class="periodo-campo">
            <SelectMac label="" value={String(iniMes)} options={MESES} onchange={(v) => { iniMes = Number(v); ajustarDias(); }} />
          </div>
          <div class="periodo-campo periodo-campo-dia">
            <SelectMac label="" value={String(iniDia)} options={diasIni} onchange={(v) => (iniDia = Number(v))} />
          </div>
        </div>
      </div>

      <div class="periodo-grupo">
        <span class="periodo-label">{t("cfg.anio.periodo.fin")}</span>
        <div class="periodo-fila">
          <div class="periodo-campo">
            <SelectMac label="" value={String(finMes)} options={MESES} onchange={(v) => { finMes = Number(v); ajustarDias(); }} />
          </div>
          <div class="periodo-campo periodo-campo-dia">
            <SelectMac label="" value={String(finDia)} options={diasFin} onchange={(v) => (finDia = Number(v))} />
          </div>
        </div>
      </div>
    </div>

    <div class="periodo-acciones">
      <button class="btn-mac btn-ghost" type="button" onclick={limpiar} disabled={saving}>
        {t("cfg.anio.periodo.sinPeriodo")}
      </button>
      <div class="periodo-acciones-der">
        <button class="btn-mac btn-ghost" type="button" onclick={cerrarEditor} disabled={saving}>
          {t("comun.cancelar")}
        </button>
        <button class="btn-mac btn-primary" type="button" onclick={guardar} disabled={saving}>
          {t("comun.guardar")}
        </button>
      </div>
    </div>
  </div>
</ModalBase>

<AnoCortesModal ano={cortesAno} onClose={() => cortesAno = null} />

<style>
  .ano-fila-extra { display: flex; align-items: center; gap: 0.35rem; flex-wrap: wrap; }
  /* Compact ghost button for a catalog row. Only the sizing tokens change: the
     colors and radius stay in `.btn-mac` (design-system rule). */
  .periodo-btn {
    --btn-h: 32px;
    --btn-pad: 0.6rem;
    --btn-fs: 0.72rem;
    gap: 0.35rem;
    max-width: 190px;
  }
  .periodo-btn-ico { display: inline-flex; color: var(--text-muted); }
  .periodo-btn-txt { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

  .periodo-modal { display: flex; flex-direction: column; gap: 1rem; }
  .periodo-desc { margin: 0; color: var(--text-secondary); font-size: 0.82rem; }
  .periodo-grupos { display: flex; flex-wrap: wrap; gap: 1rem; }
  .periodo-grupo { display: flex; flex-direction: column; gap: 0.35rem; flex: 1 1 180px; min-width: 0; }
  .periodo-label {
    font-size: 0.6rem;
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--text-muted);
  }
  .periodo-fila { display: flex; gap: 0.4rem; min-width: 0; }
  .periodo-campo { flex: 1 1 auto; min-width: 0; }
  .periodo-campo-dia { flex: 0 0 72px; }
  .periodo-acciones { display: flex; flex-wrap: wrap; gap: 0.5rem; justify-content: space-between; align-items: center; }
  .periodo-acciones-der { display: flex; gap: 0.5rem; margin-left: auto; }
</style>
