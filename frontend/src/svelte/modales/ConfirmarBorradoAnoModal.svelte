<script lang="ts">
  /**
   * Typed confirmation for deleting a school year that already owns data.
   *
   * The user must type the exact four-digit year. This mirrors the reinforced
   * confirmation of AdminAccounts: a plain "OK" is too easy to accept by
   * accident when a whole year of students, grades and attendance is at stake.
   *
   * The modal only decides YES/NO; the caller performs the deletion.
   */
  import ModalBase from "./ModalBase.svelte";
  import { t } from "../../lib/i18n.svelte";
  import type { DeleteCheckResponse } from "../../lib/catalogDelete";

  let {
    abierto,
    anio,
    check,
    onCancelar,
    onConfirmar,
  }: {
    abierto: boolean;
    anio: string;
    check: DeleteCheckResponse | null;
    onCancelar: () => void;
    onConfirmar: () => void | Promise<void>;
  } = $props();

  let escrito = $state("");
  let procesando = $state(false);

  const coincidencia = $derived(
    !!anio && escrito.trim() === anio.trim(),
  );

  // A fresh modal must never inherit the previous year's typed text.
  $effect(() => {
    if (abierto) escrito = "";
  });

  async function confirmar() {
    if (!coincidencia || procesando) return;
    procesando = true;
    try {
      await onConfirmar();
    } finally {
      procesando = false;
    }
  }
</script>

<ModalBase
  {abierto}
  titulo={t('cat.anio.confirmar.titulo', { n: anio })}
  onCerrar={onCancelar}
  ancho="480px"
>
  {#if check}
    <div class="confirmar-ano">
      <p class="confirmar-txt">
        {t('cat.anio.confirmar.texto', {
          x: String(check.studentCount),
          n: String(check.noteCount),
          a: String(check.attendanceCount),
        })}
      </p>
      <label class="confirmar-label" for="confirmar-ano-input">
        {t('cat.anio.confirmar.etiqueta', { n: anio })}
      </label>
      <input
        id="confirmar-ano-input"
        class="confirmar-input"
        type="text"
        inputmode="numeric"
        autocomplete="off"
        spellcheck="false"
        placeholder={anio}
        bind:value={escrito}
        onkeydown={(e) => { if (e.key === 'Enter' && coincidencia) void confirmar(); }}
      />
      <div class="confirmar-acciones">
        <button type="button" class="btn-mac" onclick={onCancelar} disabled={procesando}>
          {t('comun.cancelar')}
        </button>
        <button
          type="button"
          class="btn-mac btn-danger"
          disabled={!coincidencia || procesando}
          onclick={() => void confirmar()}
        >
          {t('cat.anio.confirmar.boton')}
        </button>
      </div>
    </div>
  {/if}
</ModalBase>

<style>
  .confirmar-ano {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
  }
  .confirmar-txt {
    margin: 0;
    font-size: 0.86rem;
    line-height: 1.5;
    color: var(--text-secondary);
  }
  .confirmar-label {
    display: block;
    font-size: 0.72rem;
    font-weight: 600;
    color: var(--text-secondary);
  }
  .confirmar-input {
    width: 100%;
    box-sizing: border-box;
    padding: 0.6rem 0.75rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--input-border);
    background: var(--input-bg);
    color: var(--text-primary);
    font-family: inherit;
    font-size: 0.95rem;
    letter-spacing: 0.08em;
    outline: none;
    transition: border-color 0.13s ease, box-shadow 0.13s ease;
  }
  .confirmar-input:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
  .confirmar-acciones {
    display: flex;
    justify-content: flex-end;
    gap: 0.6rem;
    margin-top: 0.4rem;
  }
</style>
