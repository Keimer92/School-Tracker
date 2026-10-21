<script lang="ts">
  import { onMount } from "svelte";
import SelectChip from "./SelectChip.svelte";
  import { bridge } from "../lib/bridge";
  import { registerBackHandler } from "../lib/androidBack";
  import { t } from "../lib/i18n.svelte";

  /** Permite que el aviso de "sin estudiantes" mande al usuario a esa página. */
  let { onNavigate }: { onNavigate?: (tab: string) => void } = $props();

  interface DashboardStats {
    totalEstudiantes: number;
    totalNotas: number;
    totalAsistencias: number;
    totalGrados: number;
    totalColegios: number;
    totalSecciones: number;
    totalAsignaturas: number;
    anoActivo: string;
    colegioActivo: string;
    estudiantesHoy: number;
    presentesHoy: number;
    ausentesHoy: number;
    justificadosHoy: number;
    estudiantesPorGrado: { grado: string; count: number }[];
    estudiantesPorGradoSeccion: { grado: string; seccion: string; colegio: string; count: number }[];
  }

  interface Colegio {
    id: number;
    nombre: string;
  }

  let colegios = $state<Colegio[]>([]);
  let selectedColegio = $state<number | null>(null);

  let stats = $state<DashboardStats | null>(null);
  let loading = $state(true);
  let error = $state("");
  let isMobile = $state(false);

  let maxGradoSeccionCount = $derived(
    stats ? Math.max(...stats.estudiantesPorGradoSeccion.map(g => g.count), 1) : 1
  );

  interface DetalleItem { nombre: string; colegio: string | null; actualizado: string; }
  type DetalleTipo = 'colegio' | 'grado' | 'seccion' | 'asignatura';
  // En $state va SOLO el id: si guardáramos el título ya traducido, el modal
  // conservaría el idioma viejo al cambiar el idioma de la app.
  let detalle = $state<{ tipo: DetalleTipo; items: DetalleItem[] } | null>(null);
  const TITULOS_DETALLE = $derived<Record<DetalleTipo, string>>({
    colegio: t('dash.detalle.colegio'),
    grado: t('dash.detalle.grado'),
    seccion: t('dash.detalle.seccion'),
    asignatura: t('dash.detalle.asignatura'),
  });
  let detalleTitulo = $derived(detalle ? TITULOS_DETALLE[detalle.tipo] : '');

  /* ------------------------------------------------------------------ *
   * Iconos SVG (nada de emojis).
   *
   * Todos los glifos comparten la caja 24×24 y se dibujan con trazo
   * (`stroke: currentColor`, 1.7) para que hereden el color del
   * contexto: el de la tarjeta o el del botón.
   * ------------------------------------------------------------------ */
  const SVG = (paths: string, size = 22) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICONO_CARD: Record<string, string> = {
    estudiantes: SVG('<circle cx="9.3" cy="8.2" r="3.1"/><path d="M3.6 19.6a5.7 5.7 0 0 1 11.4 0"/><path d="M16.1 5.6a3.1 3.1 0 0 1 0 5.9M17.6 19.6a5.6 5.6 0 0 0-2.3-4.5"/>'),
    notas: SVG('<rect x="5" y="4.2" width="14" height="16.3" rx="2.6"/><path d="M9 4.2h6v3.1H9z"/><path d="M8.8 12h6.4M8.8 15.6h4.4"/>'),
    asistencias: SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>'),
    grados: SVG('<path d="M4 3.5v16.5h16"/><path d="M8.5 16.5v-5M12.5 16.5V7.5M16.5 16.5v-8"/>'),
    secciones: SVG('<path d="M20.4 13.1 12.9 20.6a2 2 0 0 1-2.8 0l-5.7-5.7a2 2 0 0 1-.6-1.5l.3-7a2 2 0 0 1 1.9-1.9l7-.3a2 2 0 0 1 1.5.6l5.9 5.5a2 2 0 0 1 0 2.8z"/><path d="M7.6 7.6h.01"/>'),
    colegios: SVG('<path d="M3.5 10.6 12 4l8.5 6.6"/><path d="M5.6 9.4V19h12.8V9.4"/><path d="M9.8 19v-5.2h4.4V19"/>'),
    asignaturas: SVG('<path d="M4.5 19.2A2.7 2.7 0 0 1 7.2 16.5h12.3"/><path d="M7.2 3.5h12.3v17H7.2a2.7 2.7 0 0 1-2.7-2.7V6.2a2.7 2.7 0 0 1 2.7-2.7z"/>'),
    vacio: SVG('<circle cx="9.3" cy="8.2" r="3.1"/><path d="M3.6 19.6a5.7 5.7 0 0 1 11.4 0"/><path d="M16.1 5.6a3.1 3.1 0 0 1 0 5.9M17.6 19.6a5.6 5.6 0 0 0-2.3-4.5"/>', 24),
    correo: SVG('<rect x="3" y="5.5" width="18" height="13" rx="2.6"/><path d="m3.8 7.4 7.3 5a1.5 1.5 0 0 0 1.8 0l7.3-5"/>', 24),
    alerta: SVG('<path d="M12 4.6 21 19.4H3z"/><path d="M12 10v4"/><path d="M12 16.8h.01"/>', 24),
  };

  $effect(() => {
    if (!detalle) return;
    return registerBackHandler(() => { detalle = null; return true; });
  });

  async function verDetalle(tipo: DetalleTipo) {
    try {
      const items = await bridge.invoke<DetalleItem[]>('get_dashboard_detalle', { tipo, colegioId: selectedColegio });
      detalle = { tipo, items };
    } catch (e) {
      console.error('Error cargando detalle:', e);
    }
  }

  async function loadColegios() {
    try {
      const data = await bridge.invoke<Colegio[]>("get_colegios");
      colegios = data || [];
    } catch (e) {
      console.error("Error loading colegios:", e);
    }
  }

  async function loadStats(silent = false) {
    try {
      if (!silent) {
        loading = true;
        error = "";
      }
      const today = new Date();
      const fecha = today.toISOString().split("T")[0];
      const data = await bridge.invoke<DashboardStats>("get_dashboard_stats", { 
        fechaHoy: fecha,
        colegioId: selectedColegio
      });
      stats = data;
    } catch (e) {
      error = String(e);
      console.error("Dashboard error:", e);
    } finally {
      if (!silent) {
        loading = false;
      }
    }
  }

  function goTo(tab: string) {
    if (onNavigate) onNavigate(tab);
  }

  function checkMobile() {
    isMobile = window.innerWidth <= 768;
  }

  onMount(() => {
    checkMobile();
    window.addEventListener("resize", checkMobile);
    
    const handleEvent = () => loadStats(true);
    window.addEventListener("schooltracker-sync", handleEvent);
    
    loadColegios().then(() => loadStats());

    const unsubs: (() => void)[] = [];
    
    Promise.all([
      bridge.on("notas-updated", handleEvent),
      bridge.on("asistencia-updated", handleEvent),
      bridge.on("student-updated", handleEvent),
      bridge.on("catalog-updated", handleEvent)
    ]).then((fns) => {
      unsubs.push(...fns);
    });

    return () => {
      window.removeEventListener("resize", checkMobile);
      window.removeEventListener("schooltracker-sync", handleEvent);
      unsubs.forEach((unsub) => unsub());
    };
  });
</script>

<div class="dashboard">
  {#if loading}
    <div class="loading-container">
      <div class="loading-spinner"></div>
      <span>{t('dash.cargando')}</span>
    </div>
  {:else if error}
    <div class="error-container">
      <span class="error-icon" aria-hidden="true">{@html ICONO_CARD.alerta}</span>
      <span>{t('dash.error', { e: error })}</span>
      <button class="retry-btn" onclick={() => loadStats()}>{t('dash.reintentar')}</button>
    </div>
  {:else if stats}
    <div class="dashboard-header">
      <div class="header-left">
        <h1 class="dashboard-title">{t('dash.titulo')}</h1>
        <p class="dashboard-subtitle">
          {t('dash.anoLectivo')} <strong>{stats.anoActivo || "—"}</strong>
          · {t('dash.colegioLabel')} <strong>{stats.colegioActivo || t('dash.todos')}</strong>
        </p>
      </div>
      <div class="header-right">
        <SelectChip
          clase="dashboard-select"
          value={selectedColegio}
          onchange={(v) => { selectedColegio = v === null ? null : Number(v); loadStats(); }}
          options={[
            { value: null, label: t('rep.subtitulo.todosColegios') },
            ...colegios.map(c => ({ value: c.id as string | number | null, label: c.nombre })),
          ]} />
      </div>
    </div>

    <!-- Aviso de base recién creada: sin estudiantes, los contadores de grados
         y secciones dan 0 (miden combinaciones en uso sobre la tabla
         `estudiante`, no el catálogo) y los desplegables de las demás páginas
         no tienen con qué llenarse. -->
    {#if stats.totalEstudiantes === 0}
      <div class="empty-hint">
        <div class="empty-hint-icon" aria-hidden="true">{@html ICONO_CARD.vacio}</div>
        <div class="empty-hint-body">
          <div class="empty-hint-title">{t('dash.vacio.titulo')}</div>
          <p class="empty-hint-text">
            {t('dash.vacio.a')}
            <strong>{t('dash.vacio.grados')}</strong> {t('dash.vacio.y')} <strong>{t('dash.vacio.secciones')}</strong>
            {t('dash.vacio.b')}
            <em>{t('dash.vacio.enUso')}</em>{t('dash.vacio.c')}
          </p>
          <button class="empty-hint-btn" onclick={() => onNavigate?.('estudiantes')}>
            {t('dash.vacio.ir')}
          </button>
        </div>
      </div>
    {/if}

    <!-- Summary cards -->
    <div class="cards-grid">
      <div class="summary-card" style="--card-accent: var(--primary-color);">
        <span class="card-icon" aria-hidden="true">{@html ICONO_CARD.estudiantes}</span>
        <div class="card-content">
          <span class="card-value">{stats.totalEstudiantes}</span>
          <span class="card-label">{t('dash.card.estudiantes')}</span>
        </div>
      </div>
      <div class="summary-card" style="--card-accent: var(--info);">
        <span class="card-icon" aria-hidden="true">{@html ICONO_CARD.notas}</span>
        <div class="card-content">
          <span class="card-value">{stats.totalNotas}</span>
          <span class="card-label">{t('dash.card.notas')}</span>
        </div>
      </div>
      <div class="summary-card" style="--card-accent: var(--success);">
        <span class="card-icon" aria-hidden="true">{@html ICONO_CARD.asistencias}</span>
        <div class="card-content">
          <span class="card-value">{stats.totalAsistencias}</span>
          <span class="card-label">{t('dash.card.asistencias')}</span>
        </div>
      </div>
      <div class="summary-card clickable" style="--card-accent: var(--warning);" onclick={() => verDetalle('grado')} title={t('dash.ver.grados')}>
        <span class="card-icon" aria-hidden="true">{@html ICONO_CARD.grados}</span>
        <div class="card-content">
          <span class="card-value">{stats.totalGrados}</span>
          <span class="card-label">{t('dash.card.grados')}</span>
        </div>
      </div>
      <div class="summary-card clickable" style="--card-accent: var(--primary-hover);" onclick={() => verDetalle('seccion')} title={t('dash.ver.secciones')}>
        <span class="card-icon" aria-hidden="true">{@html ICONO_CARD.secciones}</span>
        <div class="card-content">
          <span class="card-value">{stats.totalSecciones}</span>
          <span class="card-label">{t('dash.card.secciones')}</span>
        </div>
      </div>
      <div class="summary-card clickable" style="--card-accent: var(--danger);" onclick={() => verDetalle('colegio')} title={t('dash.ver.colegios')}>
        <span class="card-icon" aria-hidden="true">{@html ICONO_CARD.colegios}</span>
        <div class="card-content">
          <span class="card-value">{stats.totalColegios}</span>
          <span class="card-label">{t('dash.card.colegios')}</span>
        </div>
      </div>
      <div class="summary-card clickable" style="--card-accent: var(--text-secondary);" onclick={() => verDetalle('asignatura')} title={t('dash.ver.asignaturas')}>
        <span class="card-icon" aria-hidden="true">{@html ICONO_CARD.asignaturas}</span>
        <div class="card-content">
          <span class="card-value">{stats.totalAsignaturas}</span>
          <span class="card-label">{t('dash.card.asignaturas')}</span>
        </div>
      </div>
    </div>

    <!-- Students per grade + section -->
    <div class="glass-card grade-card">
      <h2 class="card-title">{t('dash.porGradoSeccion')}</h2>
      {#if stats.estudiantesPorGradoSeccion.length > 0}
        <div class="grade-list">
          {#each stats.estudiantesPorGradoSeccion as gs}
            <div class="grade-row">
              <span class="grade-name">
                {gs.grado} <span class="grade-seccion">· {gs.seccion}</span>
                {#if !selectedColegio}<span class="grade-colegio"> · {gs.colegio}</span>{/if}
              </span>
              <div class="grade-bar-track">
                <div class="grade-bar-fill" style="width: {(gs.count / maxGradoSeccionCount) * 100}%"></div>
              </div>
              <span class="grade-count">{gs.count}</span>
            </div>
          {/each}
        </div>
      {:else}
        <div class="empty-state-sm">
          <span class="empty-state-ico" aria-hidden="true">{@html ICONO_CARD.correo}</span>
          <span>{t('dash.sinEstudiantes')}</span>
        </div>
      {/if}
    </div>
  {/if}
</div>

{#if detalle}
  <div class="modal-overlay" onclick={() => (detalle = null)}>
    <div class="modal-content" onclick={(e) => e.stopPropagation()}>
      <h3 class="detalle-titulo">{detalleTitulo}</h3>
      <div class="detalle-list">
        {#if detalle.items.length === 0}
          <div class="empty-state-sm"><span class="empty-state-ico" aria-hidden="true">{@html ICONO_CARD.correo}</span><span>{t('dash.sinRegistros')}</span></div>
        {:else}
          {#each detalle.items as it}
            <div class="detalle-row">
              <div style="min-width:0">
                <div class="det-nombre">{it.nombre}</div>
                {#if it.colegio}<div class="det-sub">{it.colegio}</div>{/if}
              </div>
              <span class="det-fecha" title={t('dash.ultimaModificacion')}>{it.actualizado || '—'}</span>
            </div>
          {/each}
        {/if}
      </div>
      <button class="detalle-cerrar" onclick={() => (detalle = null)}>{t('comun.cerrar')}</button>
    </div>
  </div>
{/if}

<style>
  /* =====================================================================
     Dashboard · estética macOS
     Superficies translúcidas, bordes de 1px, radios del sistema (7 / 12 /
     18) y un único color de acento por tarjeta, aplicado al icono y a
     una barra superior fina (nunca al fondo ni a un borde grueso).
     ===================================================================== */
  .dashboard {
    padding: 1.5rem;
    height: 100%;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
    color: var(--text-primary);
  }
  .loading-container, .error-container {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.75rem;
    height: 50vh;
    color: var(--text-secondary);
    font-size: 0.9rem;
  }
  .loading-spinner {
    width: 28px;
    height: 28px;
    border: 2.5px solid var(--border);
    border-top-color: var(--primary-color);
    border-radius: 50%;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin { to { transform: rotate(360deg); } }
  .error-icon {
    display: flex;
    color: var(--danger);
  }
  .error-icon :global(svg) { width: 28px; height: 28px; }
  .retry-btn {
    padding: 0.4rem 1rem;
    background: var(--primary-color);
    border: none;
    color: #fff;
    border-radius: var(--radius-sm);
    cursor: pointer;
    font-family: inherit;
    font-size: 0.85rem;
    font-weight: 600;
    transition: background 0.15s ease;
  }
  .retry-btn:hover { background: var(--primary-hover); }

  /* Aviso de base recién creada (sin estudiantes) */
  .empty-hint {
    display: flex; align-items: flex-start; gap: 0.9rem;
    padding: 1rem 1.15rem;
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
  }
  .empty-hint-icon {
    width: 38px; height: 38px; flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: var(--primary-light);
    color: var(--primary-color);
    display: flex; align-items: center; justify-content: center;
  }
  .empty-hint-body { min-width: 0; flex: 1; }
  .empty-hint-title { font-size: 0.92rem; font-weight: 700; color: var(--text-primary); margin-bottom: 0.25rem; }
  .empty-hint-text { font-size: 0.78rem; color: var(--text-secondary); line-height: 1.55; margin: 0 0 0.7rem; }
  .empty-hint-text strong { color: var(--text-primary); }
  .empty-hint-text em { color: var(--primary-color); font-style: normal; font-weight: 600; }
  .empty-hint-btn {
    display: inline-flex; align-items: center; gap: 0.4rem;
    padding: 0.45rem 1rem; border: none; border-radius: var(--radius-sm);
    background: var(--primary-color); color: #fff;
    font-family: inherit;
    font-size: 0.8rem; font-weight: 600; cursor: pointer;
    transition: background 0.15s ease;
  }
  .empty-hint-btn:hover { background: var(--primary-hover); }

  /* ------------------------------------------------------ encabezado */
  .dashboard-header { display: flex; align-items: flex-start; justify-content: space-between; flex-wrap: wrap; gap: 0.5rem; }
  .dashboard-title {
    margin: 0;
    font-size: 1.5rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
  }
  .dashboard-subtitle { font-size: 0.8rem; color: var(--text-secondary); margin: 0.25rem 0 0 0; }
  .dashboard-subtitle strong { color: var(--text-primary); font-weight: 600; }
  .dashboard-select {
    background: var(--input-bg);
    border: 1px solid var(--input-border);
    color: var(--text-primary);
    padding: 0.4rem 0.75rem;
    border-radius: var(--radius-sm);
    font-family: inherit;
    font-size: 0.85rem;
    outline: none;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
    cursor: pointer;
  }
  .dashboard-select:hover { border-color: var(--border-hover); }
  .dashboard-select:focus-visible {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }

  /* ------------------------------------------------- tarjetas resumen */
  .cards-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 0.75rem; }
  .summary-card {
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    padding: 0.9rem 1rem;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    transition: border-color 0.15s ease, box-shadow 0.15s ease, transform 0.15s ease;
    position: relative;
    overflow: hidden;
  }
  /* Barra de acento fina arriba: el color de la categoría va acá, no en el
     fondo ni en un borde grueso. */
  .summary-card::before {
    content: '';
    position: absolute;
    left: 14px;
    top: 0;
    width: 34px;
    height: 3px;
    border-radius: 0 0 3px 3px;
    background: var(--card-accent, var(--primary-color));
  }
  .summary-card:hover {
    border-color: var(--card-hover-border);
    box-shadow: var(--shadow-lg);
  }
  .summary-card.clickable { cursor: pointer; }
  .summary-card.clickable:hover { transform: translateY(-2px); }
  .card-icon {
    width: 38px;
    height: 38px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--card-accent, var(--primary-color));
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .card-content { display: flex; flex-direction: column; gap: 0.1rem; min-width: 0; }
  .card-value {
    font-size: 1.6rem;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
    line-height: 1.1;
  }
  .card-label {
    font-size: 11px;
    color: var(--text-muted);
    text-transform: uppercase;
    letter-spacing: 0.03em;
    font-weight: 600;
  }
  .middle-row { display: none; }

  /* ------------------------------------------ tarjeta de barras (grado) */
  .card-title {
    font-size: 13px;
    font-weight: 600;
    color: var(--text-primary);
    margin: 0 0 0.9rem 0;
  }
  .glass-card {
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    padding: 1.25rem;
  }
  .grade-card {}
  .grade-list { display: flex; flex-direction: column; gap: 0.65rem; }
  .grade-row { display: flex; align-items: center; gap: 0.75rem; min-width: 0; }
  .grade-name { font-size: 0.8rem; color: var(--text-primary); width: auto; min-width: 0; max-width: 50%; flex: 0 1 auto; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .grade-seccion { color: var(--primary-color); font-weight: 700; }
  .grade-colegio { color: var(--text-muted); font-weight: 500; font-size: 0.72rem; }
  .grade-bar-track {
    flex: 1 1 auto; min-width: 0; height: 10px;
    background: var(--bg-tertiary);
    border-radius: 999px;
    overflow: hidden;
  }
  .grade-bar-fill {
    height: 100%;
    background: var(--primary-color);
    border-radius: 999px;
    transition: width 0.5s ease;
    min-width: 4px;
  }
  .grade-count { font-size: 0.8rem; color: var(--text-secondary); width: 30px; flex: 0 0 auto; text-align: right; font-weight: 700; }

  .empty-state-sm {
    display: flex; flex-direction: column; align-items: center; gap: 0.5rem;
    padding: 1.5rem 0; font-size: 0.85rem; color: var(--text-muted);
  }
  .empty-state-ico { display: flex; color: var(--text-muted); }

  /* ------------------------------------------------------------ modal */
  .modal-overlay {
    position: fixed;
    inset: 0;
    background: var(--modal-overlay);
    backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
    z-index: 3000;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 1rem;
  }
  .modal-content {
    width: 420px;
    max-width: 92vw;
    max-height: 80vh;
    display: flex;
    flex-direction: column;
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
    padding: 1.5rem;
    animation: modal-in 0.2s cubic-bezier(0.34,1.3,0.64,1);
  }
  @keyframes modal-in { from { opacity: 0; transform: translateY(-8px) scale(0.98); } to { opacity: 1; transform: none; } }
  .detalle-titulo {
    margin: 0 0 1rem;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-primary);
  }
  .detalle-list { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; gap: 0.35rem; }
  .detalle-row {
    display: flex; align-items: center; justify-content: space-between; gap: 0.75rem;
    padding: 0.55rem 0.7rem; border-radius: var(--radius-sm);
    background: var(--bg-tertiary); border: 1px solid var(--border-light);
  }
  .det-nombre { font-size: 0.85rem; font-weight: 600; color: var(--text-primary); }
  .det-sub { font-size: 0.68rem; color: var(--text-muted); margin-top: 1px; }
  .det-fecha { font-size: 0.65rem; color: var(--text-muted); white-space: nowrap; flex-shrink: 0; }
  .detalle-cerrar {
    margin-top: 1rem; padding: 0.5rem 1rem; border-radius: var(--radius-sm); border: none;
    background: var(--primary-color); color: #fff; font-family: inherit; font-weight: 600; cursor: pointer;
    transition: background 0.15s ease;
  }
  .detalle-cerrar:hover { background: var(--primary-hover); }

  @media (max-width: 768px) {
    .dashboard { padding: 0.75rem 0.5rem; gap: 0.85rem; }
    .cards-grid { grid-template-columns: repeat(auto-fill, minmax(130px, 1fr)); gap: 0.5rem; }
    .glass-card { padding: 0.9rem 0.7rem; }
    .grade-card { padding: 0.75rem; }
    .grade-list { gap: 0.5rem; }
    .grade-row {
      flex-direction: column;
      align-items: stretch;
      gap: 0.25rem;
      width: 100%;
    }
    .grade-name {
      max-width: 100%;
      min-width: 0;
      width: 100%;
      flex: 0 0 auto;
      white-space: normal;
      overflow: visible;
      text-overflow: clip;
    }
    .grade-bar-track { width: 100%; flex: 0 0 auto; }
    .grade-count { width: 100%; flex: 0 0 auto; text-align: right; }
  }
</style>
