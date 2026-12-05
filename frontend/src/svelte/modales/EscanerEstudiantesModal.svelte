<script lang="ts">
  /**
   * Review modal for the camera/OCR student importer (Android).
   *
   * The native scanner returns raw text lines; this modal lets the teacher fix
   * the names and choose the class context (year, school, grade, section)
   * before importing. It never writes to the DB itself: `onImportar` receives
   * the finished rows and the page performs the actual inserts.
   */
  import ModalBase from "./ModalBase.svelte";
  import FilterSelect from "../FilterSelect.svelte";
  import { t } from "../../lib/i18n.svelte";

  interface CategoryItem { id: number; nombre: string; }
  interface ScanRow {
    nombre: string;
    anoLectivoId: number;
    colegioId: number;
    gradoId: number;
    seccionId: number;
  }

  let {
    abierto,
    lineas,
    anos,
    colegios,
    grados,
    secciones,
    anoInicial,
    colegioInicial,
    gradoInicial,
    seccionInicial,
    onCerrar,
    onImportar,
  }: {
    abierto: boolean;
    lineas: string[];
    anos: CategoryItem[];
    colegios: CategoryItem[];
    grados: CategoryItem[];
    secciones: CategoryItem[];
    anoInicial: number;
    colegioInicial: number;
    gradoInicial: number;
    seccionInicial: number;
    onCerrar: () => void;
    onImportar: (rows: ScanRow[]) => Promise<void>;
  } = $props();

  let nombres = $state<string[]>([]);
  let anoId = $state(0);
  let colegioId = $state(0);
  let gradoId = $state(0);
  let seccionId = $state(0);
  let importando = $state(false);

  // Reset the editable copy every time the modal opens (or a new scan arrives)
  // so a previous session's edits never leak into a new list.
  $effect(() => {
    if (!abierto) return;
    nombres = lineas.length > 0 ? [...lineas] : [""];
    anoId = anoInicial || anos[0]?.id || 0;
    colegioId = colegioInicial || colegios[0]?.id || 0;
    gradoId = gradoInicial || grados[0]?.id || 0;
    seccionId = seccionInicial || secciones[0]?.id || 0;
  });

  const validos = $derived(nombres.map((n) => n.trim()).filter(Boolean));
  const puedeImportar = $derived(
    validos.length > 0 && anoId > 0 && colegioId > 0 && gradoId > 0,
  );

  function setNombre(i: number, valor: string) {
    const copia = [...nombres];
    copia[i] = valor;
    nombres = copia;
  }

  function quitar(i: number) {
    nombres = nombres.filter((_, idx) => idx !== i);
  }

  function agregar() {
    nombres = [...nombres, ""];
  }

  async function importar() {
    if (!puedeImportar || importando) return;
    importando = true;
    try {
      await onImportar(
        validos.map((nombre) => ({
          nombre,
          anoLectivoId: anoId,
          colegioId,
          gradoId,
          seccionId,
        })),
      );
    } finally {
      importando = false;
    }
  }
</script>

<ModalBase {abierto} titulo={t('est.scan.titulo')} ancho="560px" onCerrar={onCerrar}>
  <div class="scan">
    <p class="scan-intro">{t('est.scan.intro')}</p>

    <div class="scan-contexto">
      <div class="campo">
        <span class="campo-label">{t('est.modal.anoLectivo')}</span>
        <FilterSelect value={anoId} onChange={(v) => (anoId = Number(v))} options={anos} />
      </div>
      <div class="campo">
        <span class="campo-label">{t('est.modal.colegio')}</span>
        <FilterSelect value={colegioId} onChange={(v) => (colegioId = Number(v))} options={colegios} />
      </div>
      <div class="campo">
        <span class="campo-label">{t('est.modal.grado')}</span>
        <FilterSelect value={gradoId} onChange={(v) => (gradoId = Number(v))} options={grados} />
      </div>
      <div class="campo">
        <span class="campo-label">{t('est.modal.seccion')}</span>
        <FilterSelect value={seccionId} onChange={(v) => (seccionId = Number(v))} options={secciones} />
      </div>
    </div>

    <div class="scan-lista-cab">
      <span class="campo-label">{t('est.scan.lista')}</span>
      <span class="scan-cuenta">{t('est.scan.detectados', { n: String(validos.length) })}</span>
    </div>

    {#if nombres.length === 0}
      <p class="scan-vacio">{t('est.scan.vacio')}</p>
    {/if}

    <div class="scan-lista">
      {#each nombres as nombre, i (i)}
        <div class="scan-fila">
          <span class="scan-num" aria-hidden="true">{i + 1}</span>
          <input
            class="scan-input"
            type="text"
            value={nombre}
            placeholder={t('est.modal.nombrePh')}
            oninput={(e) => setNombre(i, (e.target as HTMLInputElement).value)}
          />
          <button
            type="button"
            class="scan-quitar"
            title={t('est.scan.quitar')}
            aria-label={t('est.scan.quitar')}
            onclick={() => quitar(i)}
          >×</button>
        </div>
      {/each}
    </div>

    <button type="button" class="scan-agregar" onclick={agregar}>
      + {t('est.scan.agregar')}
    </button>

    <div class="scan-acciones">
      <button type="button" class="btn-mac-sec" onclick={onCerrar} disabled={importando}>
        {t('comun.cancelar')}
      </button>
      <button type="button" class="btn-mac" disabled={!puedeImportar || importando} onclick={() => void importar()}>
        {importando ? t('est.scan.importando') : t('est.scan.importar', { n: String(validos.length) })}
      </button>
    </div>
  </div>
</ModalBase>

<style>
  .scan {
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
  }
  .scan-intro {
    margin: 0;
    font-size: 0.84rem;
    line-height: 1.5;
    color: var(--text-secondary);
  }
  .scan-contexto {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.7rem 0.85rem;
  }
  .campo {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    min-width: 0;
  }
  .campo-label {
    font-size: 0.7rem;
    font-weight: 600;
    color: var(--text-secondary);
  }
  .scan-lista-cab {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .scan-cuenta {
    font-size: 0.72rem;
    color: var(--text-muted);
  }
  .scan-vacio {
    margin: 0;
    font-size: 0.82rem;
    color: var(--text-muted);
  }
  .scan-lista {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
    max-height: 42vh;
    overflow-y: auto;
    padding-right: 2px;
  }
  .scan-fila {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .scan-num {
    flex: 0 0 1.5rem;
    text-align: right;
    font-size: 0.72rem;
    color: var(--text-muted);
    font-variant-numeric: tabular-nums;
  }
  .scan-input {
    flex: 1 1 auto;
    min-width: 0;
    padding: 0.5rem 0.65rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--input-border);
    background: var(--input-bg);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.9rem;
    outline: none;
    transition: border-color 0.13s ease, box-shadow 0.13s ease;
  }
  .scan-input:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
  .scan-quitar {
    flex: 0 0 auto;
    width: 1.9rem;
    height: 1.9rem;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    font-size: 1.05rem;
    line-height: 1;
    cursor: pointer;
  }
  .scan-quitar:hover {
    color: var(--danger);
    border-color: var(--danger);
  }
  .scan-agregar {
    align-self: flex-start;
    border: 1px dashed var(--border);
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--primary-color);
    font-family: inherit;
    font-size: 0.8rem;
    padding: 0.4rem 0.7rem;
    cursor: pointer;
  }
  .scan-agregar:hover {
    border-color: var(--primary-color);
  }
  .scan-acciones {
    display: flex;
    justify-content: flex-end;
    gap: 0.6rem;
    margin-top: 0.2rem;
  }
</style>
