<script lang="ts">
  /**
   * Barra superior de navegación (Android y escritorio estrecho, 769–1024px).
   * Reemplaza el header + drawer.
   *
   * Antes eran DOS piezas: un `AndroidDrawer` que pintaba el header (hamburguesa,
   * título y dos pills de nube) y el `Sidebar` en modo `drawer`, que aparecía
   * tapado con un transform. En un teléfono eso costaba un toque extra para
   * cualquier cosa y el header quedaba tan lleno que la card de Drive tapaba el
   * texto "School Tracker".
   *
   * Android mantiene cuatro destinos directos, el perfil en el quinto espacio,
   * el estado D1 y el escudo. Configuración y Drive viven en el drawer lateral.
   * En escritorio estrecho se conserva la fila completa de destinos y servicios.
   *
   * Se monta también cuando la ventana de escritorio se achica a media pantalla:
   * `styles/sidebar.css` cambia `.app-layout` a columna y le reserva
   * `padding-top: var(--topbar-h)` en TODO el rango ≤1024px, así que si la barra
   * solo existiera en el teléfono ese hueco quedaría vacío (una franja superior
   * sin destinos). Ver `esBarraSuperior` en `App.svelte`.
   *
   * ⚠️ La barra NO lleva el título de la app: cada botón es una página, y el
   * espacio horizontal en un teléfono es el recurso escaso. La identidad de la app
   * ya está en el ícono del launcher y en el splash del WelcomePage.
   *
   * Estilo macOS: superficie translúcida (`backdrop-filter: var(--blur)`), borde
   * de 1px y el botón activo se distingue por el COLOR de acento, NO por un
   * relleno sólido (para que los cinco pesos visualmente iguales y el control
   * segmentado se lea sin gritar). Iconos SVG de trazo, nunca emojis.
   */
  import { onMount } from "svelte";
  import { syncManager } from "../lib/driveSyncService";
  import { openCloudPanel } from "../lib/cloudPanels.svelte";
  import { t, getLocale } from "../lib/i18n.svelte";
  import { touchShield } from "../lib/touchShield.svelte";
  import { fmtFechaHoraNica } from "../lib/fecha";
  import { iconoCloudflare, iconoDrive } from "../lib/iconosMarca";
  import { getPerfilLocal, onCloudPerfilChange, type CloudPerfil } from "../lib/cloudAuth";
  import { ADMIN_AVATARES, getAdminAvatar, onAdminAvatarChange } from "../lib/adminAvatars";
  import AdminProfileSheet from "./AdminProfileSheet.svelte";

  type Tab = "dashboard" | "asistencia" | "notas" | "estudiantes" | "ajustes";

  interface Props {
    activeTab: Tab;
    isAndroid?: boolean;
    d1Status?: string;
    onOpenAdminAccounts: () => void;
    onTabChange: (tab: Tab) => void;
  }

  let { activeTab, isAndroid = false, d1Status = "idle", onOpenAdminAccounts, onTabChange }: Props = $props();

  /**
   * `$derived`, no `const`: las etiquetas usan `t()` y con `const` quedarían
   * congeladas en el idioma del arranque. Los `id` son claves de dominio (los
   * mismos que usa `activeTab`), NO se traducen.
   */
  const PAGINAS = $derived([
    { id: "dashboard" as const, icono: "inicio", etiqueta: t('sb.inicio') },
    { id: "asistencia" as const, icono: "asistencia", etiqueta: t('sb.asistencia') },
    { id: "notas" as const, icono: "notas", etiqueta: t('sb.notas') },
    { id: "estudiantes" as const, icono: "estudiantes", etiqueta: t('sb.estudiantes') },
    ...(!isAndroid ? [{ id: "ajustes" as const, icono: "ajustes", etiqueta: t('sb.configuracion') }] : []),
  ]);

  /**
   * Iconos SVG de trazo (`currentColor`, 24×24). Vienen de datos, así que se
   * inyectan con `{@html}`; el color lo hereda el botón (`currentColor`).
   */
  const SVG = (paths: string) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="20" height="20" aria-hidden="true">${paths}</svg>`;

  const ICONO_PAGINA: Record<string, string> = {
    inicio: SVG('<path d="M3.5 10.6 12 3.5l8.5 7.1"/><path d="M5.6 9.3V19a1.5 1.5 0 0 0 1.5 1.5h3.2v-5.2h3.4v5.2h3.2A1.5 1.5 0 0 0 18.4 19V9.3"/>'),
    asistencia: SVG('<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>'),
    notas: SVG('<rect x="5" y="4.2" width="14" height="16.3" rx="2.6"/><path d="M9 4.2h6v3.1H9z"/><path d="M8.8 12h6.4M8.8 15.6h4.4"/>'),
    estudiantes: SVG('<circle cx="9.3" cy="8.2" r="3.1"/><path d="M3.6 19.6a5.7 5.7 0 0 1 11.4 0"/><path d="M16.1 5.6a3.1 3.1 0 0 1 0 5.9M17.6 19.6a5.6 5.6 0 0 0-2.3-4.5"/>'),
    ajustes: SVG('<circle cx="12" cy="12" r="3.1"/><path d="M19.2 14.6a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-1.7-.3 1.5 1.5 0 0 0-.9 1.4v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-1-1.4 1.5 1.5 0 0 0-1.7.3l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0 .3-1.7 1.5 1.5 0 0 0-1.4-.9h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.4-1 1.5 1.5 0 0 0-.3-1.7l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 1.7.3h.1a1.5 1.5 0 0 0 .9-1.4v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 .9 1.4 1.5 1.5 0 0 0 1.7-.3l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0-.3 1.7v.1a1.5 1.5 0 0 0 1.4.9h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4.9z"/>'),
    nube: iconoCloudflare(18),
    disco: iconoDrive(18),
  };

  let driveUp = $state<{ loaded: number; total: number; pct: number } | null>(null);
  let driveUltimo = $state<{ when: string | null; bytes: number | null }>({ when: null, bytes: null });
  let perfil = $state<CloudPerfil | null>(getPerfilLocal());
  let avatarId = $state<string | null>(null);
  let profileSheetOpen = $state(false);
  const avatarPerfil = $derived(ADMIN_AVATARES.find((avatar) => avatar.id === avatarId) ?? null);

  function actualizarPerfil() {
    perfil = getPerfilLocal();
    avatarId = getAdminAvatar(perfil?.email);
  }

  function fmtBytes(n: number): string {
    if (n >= 1048576) return (n / 1048576).toFixed(1) + ' MB';
    if (n >= 1024) return (n / 1024).toFixed(0) + ' KB';
    return n + ' B';
  }
  function fmtMomento(iso: string | null): string {
    if (!iso) return '';
    const d = new Date(iso);
    if (isNaN(d.getTime())) return '';
    return fmtFechaHoraNica(d, getLocale());
  }

  onMount(() => {
    actualizarPerfil();
    const offDrive = syncManager.subscribe((s) => {
      driveUp = s.uploadProgress ?? null;
      driveUltimo = { when: s.lastUpload ?? null, bytes: s.lastUploadBytes ?? null };
    });
    const offProfile = onCloudPerfilChange(actualizarPerfil);
    const offAvatar = onAdminAvatarChange(actualizarPerfil);
    return () => { offDrive(); offProfile(); offAvatar(); };
  });

  const abrirD1 = () => openCloudPanel('d1');
  const abrirDrive = () => openCloudPanel('drive');
</script>

<div class="topbar">
  <!-- Páginas. Cada botón es un destino directo: no hay menú que abrir. -->
  <nav class="tb-paginas">
    {#each PAGINAS as p (p.id)}
      <button
        type="button"
        class="tb-btn"
        class:act={activeTab === p.id}
        onclick={() => onTabChange(p.id)}
        aria-current={activeTab === p.id ? 'page' : undefined}
        title={p.etiqueta}
      >
        <span class="tb-ico">{@html ICONO_PAGINA[p.icono] ?? ''}</span>
        <span class="tb-txt">{p.etiqueta}</span>
      </button>
    {/each}
    {#if isAndroid}
      <button
        type="button"
        class="tb-btn tb-profile-btn"
        class:act={activeTab === "ajustes"}
        aria-label={t("sb.perfil")}
        aria-current={activeTab === "ajustes" ? "page" : undefined}
        aria-haspopup="dialog"
        aria-expanded={profileSheetOpen}
        title={t("sb.perfil")}
        disabled={!perfil}
        onclick={() => profileSheetOpen = true}
      >
        <span class="tb-ico tb-profile-avatar">
          {#if avatarPerfil}
            {@html avatarPerfil.svg}
          {:else if perfil?.foto}
            <img src={perfil.foto} alt="" referrerpolicy="no-referrer" />
          {:else}
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="8" r="3.3" /><path d="M5 20a7 7 0 0 1 14 0" /></svg>
          {/if}
        </span>
        <span class="tb-txt">{t("sb.perfil")}</span>
      </button>
    {/if}
  </nav>

  <!--
    Cards de nube, al FINAL de la barra. Antes eran dos pills pegadas al título y
    la de Drive (que además lleva la hora del último respaldo) tapaba el texto
    "School Tracker"; ahora la fila es solo navegación y estos dos quedan al
    final, con ancho fijo para que no roben espacio a los iconos de página.
  -->
  <div class="tb-nube">
    <!-- Escudo antitoques: bloquea la pantalla para evitar cambios accidentales. -->
    <button type="button" class="tb-chip tb-shield" onclick={() => touchShield.activate()} title={t('shield.boton')} aria-label={t('shield.boton')}>
      <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3l8 3v6c0 5-3.5 8.5-8 9-4.5-.5-8-4-8-9V6l8-3z"/><path d="M9 12l2 2 4-4"/></svg>
    </button>
    <!-- Nube D1: punto de estado + tap abre el panel -->
    <button
      type="button"
      class="tb-chip"
      class:ok={d1Status === 'success' || d1Status === 'idle'}
      class:syncing={d1Status === 'syncing'}
      class:err={d1Status === 'error' || d1Status === 'offline'}
      onclick={abrirD1}
      title={t('d1m.conectar.titulo')}
      aria-label={t('d1m.conectar.titulo')}
    >
      <span class="tb-dot"></span>
      <span class="tb-ico-sm">{@html ICONO_PAGINA['nube'] ?? ''}</span>
    </button>

    {#if !isAndroid}
    <!-- Drive: muestra el progreso de subida o la fecha del último respaldo -->
    <button
      type="button"
      class="tb-chip tb-drive"
      onclick={abrirDrive}
      title={driveUp
        ? t('ccards.subiendoDrive', { actual: fmtBytes(driveUp.loaded), total: fmtBytes(driveUp.total), pct: driveUp.pct })
        : (driveUltimo.when
          ? t('drawer.ultimoRespaldo', { momento: fmtMomento(driveUltimo.when), tam: driveUltimo.bytes ? ` · ${fmtBytes(driveUltimo.bytes)}` : '' })
          : t('drawer.driveDesc'))}
      aria-label={t('ccards.drive')}
    >
      {#if driveUp}
        <span class="tb-ring" style="--pct: {driveUp.pct}"></span>
        <span class="tb-pct">{driveUp.pct}%</span>
      {:else}
        <span class="tb-dot ok" class:ok={!!driveUltimo.when}></span>
        <span class="tb-ico-sm">{@html ICONO_PAGINA['disco'] ?? ''}</span>
      {/if}
      {#if driveUp}
        <span class="tb-bar"><span style="width: {driveUp.pct}%;"></span></span>
      {/if}
    </button>
    {/if}
  </div>
</div>
{#if isAndroid}
  <AdminProfileSheet
    abierto={profileSheetOpen}
    onCerrar={() => profileSheetOpen = false}
    onAbrirCuentas={onOpenAdminAccounts}
  />
{/if}

<style>
  .topbar {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    /* 52px + safe-area. El `box-sizing: border-box` + `height` fijo es lo que
       hace que el alto sea REAL y no 52px + safe-area por duplicado. */
    height: calc(52px + env(safe-area-inset-top, 0px));
    padding: calc(env(safe-area-inset-top, 0px) + 4px) 8px 4px;
    box-sizing: border-box;
    /* Vidrio: translúcido para que el `backdrop-filter` tenga algo que difuminar
       (el contenido scrollea por DEBAJO porque la barra es `fixed`). */
    background: var(--mobile-header-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border-bottom: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
    color: var(--text-secondary);
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    z-index: 10000;
  }

  /* Sin ícono de la app: los destinos y acciones son lo que hay que leer, y el
     logo solo competiría por el ancho escaso de la barra. */
  .tb-paginas {
    display: flex;
    align-items: center;
    gap: 2px;
    flex: 1 1 auto;
    min-width: 0;
    overflow-x: auto;
    -webkit-overflow-scrolling: touch;
    scrollbar-width: none;
  }
  .tb-paginas::-webkit-scrollbar { display: none; width: 0; height: 0; }

  .tb-btn {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    flex: 1 1 0;
    min-width: 44px;
    /* 44px es el mínimo táctil cómodo en Android: por debajo los aciertos
       fallan en dedos grandes. */
    min-height: 44px;
    padding: 4px 2px;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-secondary);
    cursor: pointer;
    font-family: inherit;
    -webkit-tap-highlight-color: transparent;
    transition: color 0.12s ease, background 0.12s ease;
  }
  .tb-btn:active { transform: scale(0.94); }
  .tb-btn:hover:not(.act) { background: var(--bg-hover); color: var(--text-primary); }

  /* Activo: se marca por COLOR (acento), no por relleno: los cinco botones
     pesan lo mismo y el activo se lee sin gritar. */
  .tb-btn.act {
    background: transparent;
    border-color: transparent;
    color: var(--primary-color);
    box-shadow: none;
  }
  .tb-btn.act .tb-ico, .tb-btn.act .tb-txt { color: var(--primary-color); }

  .tb-ico {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 22px;
    color: inherit;
  }
  .tb-ico :global(svg) { width: 20px; height: 20px; }
  .tb-profile-avatar {
    width: 28px;
    height: 28px;
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: 50%;
    background: var(--bg-tertiary);
    color: var(--primary-color);
  }
  .tb-profile-avatar :global(svg) { width: 21px; height: 21px; }
  .tb-profile-avatar img { width: 100%; height: 100%; object-fit: cover; }
  .tb-profile-btn:disabled { opacity: 0.62; cursor: default; }

  /* Etiqueta corta: en un teléfono el ancho manda, y el nombre completo de
     "Configuración" no cabe al lado de cuatro iconos más. */
  .tb-txt {
    font-size: 0.58rem;
    font-weight: 600;
    letter-spacing: 0.02em;
    color: inherit;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .tb-nube {
    display: flex;
    align-items: center;
    gap: 4px;
    flex-shrink: 0;
    padding-left: 6px;
    margin-left: 2px;
    border-left: 1px solid var(--border);
  }

  .tb-chip {
    position: relative;
    display: flex;
    align-items: center;
    gap: 5px;
    min-height: 34px;
    padding: 0 9px;
    border-radius: 999px;
    border: 1px solid var(--border);
    background: var(--bg-tertiary);
    color: var(--text-secondary);
    font-family: inherit;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    -webkit-tap-highlight-color: transparent;
    transition: transform 0.12s ease, background 0.12s ease, border-color 0.12s ease;
  }
  .tb-chip:active { transform: scale(0.94); }
  .tb-chip:hover { background: var(--bg-hover); }

  .tb-ico-sm {
    display: flex;
    align-items: center;
    justify-content: center;
    color: inherit;
  }
  .tb-ico-sm :global(svg) { width: 16px; height: 16px; }

  .tb-dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--text-muted);
    flex-shrink: 0;
  }
  .tb-chip.ok .tb-dot {
    background: var(--primary-color);
    box-shadow: 0 0 8px rgba(var(--primary-rgb), 0.5);
  }
  .tb-chip.syncing .tb-dot {
    background: var(--primary-hover);
    animation: tbPulse 1s ease-in-out infinite;
  }
  .tb-chip.err .tb-dot {
    background: var(--text-secondary);
    box-shadow: 0 0 8px rgba(var(--primary-rgb), 0.35);
  }
  @keyframes tbPulse { 0%, 100% { opacity: 1; } 50% { opacity: 0.35; } }

  .tb-ring {
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: conic-gradient(var(--primary-color) calc(var(--pct) * 1%), var(--border) 0);
    -webkit-mask: radial-gradient(circle, transparent 45%, #000 47%);
    mask: radial-gradient(circle, transparent 45%, #000 47%);
    flex-shrink: 0;
  }
  .tb-pct { font-size: 0.58rem; color: var(--primary-color); font-weight: 700; }
  .tb-bar {
    position: absolute;
    left: 9px;
    right: 9px;
    bottom: 3px;
    height: 2px;
    border-radius: 1px;
    background: var(--border);
    overflow: hidden;
  }
  .tb-bar > span {
    display: block;
    height: 100%;
    border-radius: 1px;
    background: var(--primary-color);
    transition: width 0.15s ease;
  }

  /* En pantallas muy angostas se oculta el TEXTO de los botones y quedan solo los
     iconos: es lo que mantiene los dos chips de nube dentro de la pantalla sin
     que la fila scrollee. El `title` sigue estando para el tooltip. */
  @media (max-width: 400px) {
    .tb-txt { display: none; }
    .tb-btn { min-width: 40px; }
  }

  /*
    Escritorio estrecho (769–1024px, ventana a media pantalla): la barra es la
    misma que en el teléfono, pero aquí hay ~900px para cinco botones con
    `flex: 1 1 0`, y cada uno quedaba de ~170px, suelto y desproporcionado. Se
    topea el ancho y se centra el grupo; los chips de nube siguen al final porque
    `.tb-paginas` conserva el espacio restante.
  */
  @media (min-width: 769px) {
    .tb-paginas { justify-content: center; }
    .tb-btn { flex: 0 1 auto; max-width: 132px; padding: 4px 12px; }
  }
</style>
