<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { bridge } from "../lib/bridge";
import { portalToBody } from "../lib/portalToBody";
  import { onDataChange } from "../lib/autoSync";
  import { registerBackHandler } from "../lib/androidBack";
  import { loadAppSettings, saveAppSettings, getAppSettings, onAppSettingsChange } from "../lib/appSettings";
import { appLock } from "../lib/appLock.svelte";
  import { PRESET_COLORS } from "../lib/presetsColor";
  import { ACCENT_PRESETS, applyAccentColor, DEFAULT_ACCENT, type AccentId } from "../lib/theme";
  import {
    COLOR_MASCULINO_POR_DEFECTO,
    COLOR_FEMENINO_POR_DEFECTO,
  } from "../lib/coloresSexo.svelte";
  import ColorPickerSexo from "./ColorPickerSexo.svelte";
  import NotificacionesPage from "./notificaciones/NotificacionesPage.svelte";
  import DebugPage from "./ajustes/DebugPage.svelte";
  import InfoPage from "./ajustes/InfoPage.svelte";
  import BrowserPicker from "./BrowserPicker.svelte";
  import LanguagePicker from "./LanguagePicker.svelte";
  import ModoToggle from "./ModoToggle.svelte";
  import { t } from "../lib/i18n.svelte";
  import appIcon from "../assets/app-icon.png";

  /* ------------------------------------------------------------------ *
   * Iconos SVG (nada de emojis).
   *
   * Todos los glifos comparten la caja 24x24 y se dibujan con trazo
   * (`stroke: currentColor`, 1.7) para que hereden el color del contexto.
   * ------------------------------------------------------------------ */
  const SVG = (paths: string, size = 18) =>
    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

  const ICON = {
    ajustes: SVG('<path d="M4 7h8M17 7h3M4 12h3M12 12h8M4 17h6M15 17h5"/><circle cx="14.5" cy="7" r="2.2"/><circle cx="9.5" cy="12" r="2.2"/><circle cx="12.5" cy="17" r="2.2"/>'),
    campana: SVG('<path d="M6.5 10a5.5 5.5 0 0 1 11 0c0 3.3.9 4.9 1.7 5.7.4.4.1 1.1-.5 1.1H5.3c-.6 0-.9-.7-.5-1.1.8-.8 1.7-2.4 1.7-5.7z"/><path d="M10 20.2a2.2 2.2 0 0 0 4 0"/>'),
    bug: SVG('<rect x="8" y="7.5" width="8" height="12" rx="4"/><path d="M9.5 6.5h5M9.5 6.5 8 4M14.5 6.5 16 4M8 11H4.8M8 15H4.8M16 11h3.2M16 15h3.2"/>'),
    libro: SVG('<path d="M5 4.6A1.6 1.6 0 0 1 6.6 3H19v15H6.6A1.6 1.6 0 0 0 5 19.6z"/><path d="M9 3v15"/>'),
    paleta: SVG('<path d="M12 21a9 9 0 1 1 9-9c0 1.7-1.4 2.6-2.9 2.6h-2a2.1 2.1 0 0 0-1.5 3.6A1.7 1.7 0 0 1 13.4 21z"/><circle cx="7.6" cy="12.2" r="1.1"/><circle cx="10" cy="8.2" r="1.1"/><circle cx="14.6" cy="8.2" r="1.1"/>'),
    globo: SVG('<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17"/><path d="M12 3.5c2.4 2.4 3.6 5.4 3.6 8.5s-1.2 6.1-3.6 8.5c-2.4-2.4-3.6-5.4-3.6-8.5S9.6 5.9 12 3.5z"/>'),
    marcador: SVG('<path d="M16.6 3.9 20 7.3 8.6 18.7 4 20l1.3-4.6z"/><path d="m14.6 5.9 3.5 3.5"/>'),
    apariencia: SVG('<circle cx="12" cy="12" r="8.5"/><path d="M12 3.5a8.5 8.5 0 0 1 0 17"/><path d="M12 3.5a8.5 8.5 0 0 0 0 17z"/>'),
    candado: SVG('<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>'),
  };

  // `$derived` y no `const`: las etiquetas salen de `t()`, que lee el rune
  // `$state` del idioma. Con un `const` se calcularían una sola vez al importar
  // el módulo y cambiar de idioma no las actualaría nunca.
  const TABS = $derived([
    { id: "configuracion", label: t("ajustes.tab.configuracion"), icon: ICON.ajustes },
    { id: "notificaciones", label: t("ajustes.tab.notificaciones"), icon: ICON.campana, soloAndroid: true },
    { id: "debugging", label: t("ajustes.tab.debug"), icon: ICON.bug },
    { id: "acercaDe", label: t("ajustes.tab.info"), icon: ICON.libro },
  ] as const);

  /**
   * Acento de cada sección. Son tokens del design system (nunca hex sueltos):
   * el borde y el tinte del chip se derivan con `color-mix` sobre `--tab-color`.
   */
  const TAB_COLORS: Record<string, string> = {
    configuracion: "var(--primary-color)",
    notificaciones: "var(--warning)",
    debugging: "var(--danger)",
    acercaDe: "var(--info)",
  };

  const isAndroid = /Android/i.test(navigator.userAgent);
  // Notificaciones de asistencia SOLO Android (usa AlarmManager nativo)
  const tabsVisibles = $derived(TABS.filter(x => isAndroid || !("soloAndroid" in x && x.soloAndroid)));

  let activeTab: typeof TABS[number]["id"] | null = $state(isAndroid ? null : "configuracion");

  $effect(() => {
    if (!pageActive || !isAndroid || soloContenido || activeTab === null) return;
    const dispose = registerBackHandler(() => { activeTab = null; return true; });
    return () => dispose();
  });
  let gradeConfigs = $state<{ id: string; nombre: string; color: string; minimo: number }[]>([]);
  let highlightColor = $state(localStorage.getItem("student-highlight-color") || "#4ade80");
  let accentColor = $state(localStorage.getItem("stp_accent_color") || DEFAULT_ACCENT);
  let sexoMColor = $state(COLOR_MASCULINO_POR_DEFECTO);
  let sexoFColor = $state(COLOR_FEMENINO_POR_DEFECTO);

  let { themeMode = "sistema", setThemeMode = () => {}, pageActive = false, tabRequest = null as string | null, seccion = null as string | null, soloContenido = false } = $props();

  /**
   * Cuando la página se monta dentro de Configuración, `soloContenido`
   * oculta la navegación propia (rail, lista de cards y grid) y muestra solo
   * la sección pedida. Fuera de ese contenedor el comportamiento no cambia:
   * escritorio muestra todas las tarjetas y Android la lista de secciones.
   */
  /**
   * `seccion` usa los ids públicos del shell (general, debug, info…); acá las
   * secciones tienen nombres propios. Esta tabla traduce entre ambos.
   */
  const MAP_SECCION: Record<string, string> = {
    general: "configuracion", notificaciones: "notificaciones",
    apariencia: "apariencia", colores: "colores", idioma: "idioma", bloqueo: "bloqueo",
    debug: "debugging", info: "acercaDe",
  };
  const seccionInterna = $derived(soloContenido && seccion ? (MAP_SECCION[seccion] ?? seccion) : null);
  const filtro = $derived(soloContenido ? (seccionInterna ?? activeTab) : null);
  /**
   * Sección que se está mostrando ahora, venga de donde venga.
   *
   * Dentro de Configuración manda el shell (`soloContenido` + `seccion`), y
   * afuera manda la navegación propia (`activeTab`). Leer solo uno de los dos
   * hacía que, en Android, la rama de contenido no mostrara nada: el shell
   * elegante solo a `configuracion`/`notificaciones` y nada de
   * `debugging`/`acercaDe`, así que Depuración y Acerca de salían VACÍAS en el
   * teléfono (en escritorio sí funcionaban, porque esos bloques viven en el
   * `{#if !isAndroid}`).
   */
  const tabActual = $derived(filtro ?? activeTab);

  // Dentro del shell la navegación la maneja el shell, no esta página.
  $effect(() => { if (seccionInterna) activeTab = seccionInterna as any; });

  $effect(() => {
    if (tabRequest) {
      const target = tabsVisibles.find(t => t.id === tabRequest);
      if (target) activeTab = target.id as any;
    }
  });

  function handleThemeChange(mode: string) {
    setThemeMode(mode);
    void saveAppSettings({ ...getAppSettings(), theme: mode });
  }

  function handleAccentChange(color: AccentId) {
    accentColor = color;
    applyAccentColor(color);
    void saveAppSettings({ ...getAppSettings(), accentColor: color });
  }
  // The highlight colour is persisted from the user action itself
  // (`handleUpdateHighlightColor`), NOT from an effect watching the state.
  //
  // Why it matters: `saveAppSettings` calls `onDataChange(..., immediate)` →
  // `flush()` → Cloudflare push+pull AND an instant Drive upload. An effect that
  // saves on every mount meant that merely OPENING a rail section (the rail
  // mounts pages on hover after 200 ms) fired a full sync of both clouds
  // without the user having changed anything: `ultimoHighlightGuardado` starts
  // at `null`, so the first run of the effect always looked like a change.
  function handleUpdateHighlightColor(color: string) {
    highlightColor = color;
    void saveAppSettings({ ...getAppSettings(), highlightColor: color });
    bridge.emit("highlight-color-updated", color);
  }

  /**
   * Igual que el resaltado, se persiste desde la ACCIÓN del usuario y no desde
   * un `$effect` que observe el estado: `saveAppSettings` dispara push a
   * Cloudflare y respaldo a Drive, así que un efecto dispararía dos nubes
   * cada vez que se abre la sección sin que se haya tocado nada.
   */
  function handleUpdateSexoColor(sexo: "M" | "F", color: string) {
    if (sexo === "M") sexoMColor = color;
    else sexoFColor = color;
    void saveAppSettings({
      ...getAppSettings(),
      sexoMColor: sexo === "M" ? color : sexoMColor,
      sexoFColor: sexo === "F" ? color : sexoFColor,
    });
  }

  // El callback NO puede ser `async`: todo lo que sigue a un `await` se ejecuta
  // fuera del contexto de inicialización del componente, y `onDestroy`lanza
  // `lifecycle_outside_component`. Por eso el cleanup se devuelve como valor
  // de retorno del `onMount` (Svelte lo invoca al destruír el componente).
  onMount(() => {
    bridge.invoke<{ id: string; nombre: string; color: string; minimo: number }[]>("get_grade_configs").then(d => gradeConfigs = d).catch(e => console.error("Error fetching grade configs:", e));
    void refrescarNotif();
    // La ruta de la BD la carga DebugPage por su cuenta (solo la usa esa sección).
    // Cargar configuraciones desde la tabla syncronizable
    loadAppSettings()
      .then((settings) => {
        highlightColor = settings.highlightColor;
        accentColor = settings.accentColor || DEFAULT_ACCENT;
        applyAccentColor(accentColor);
        sexoMColor = settings.sexoMColor || COLOR_MASCULINO_POR_DEFECTO;
        sexoFColor = settings.sexoFColor || COLOR_FEMENINO_POR_DEFECTO;
      })
      .catch((e) => console.error("Error loading app settings:", e));
    // Suscribirse a cambios externos (sync desde otro dispositivo)
    const unsub = onAppSettingsChange((s) => {
      highlightColor = s.highlightColor;
      accentColor = s.accentColor || DEFAULT_ACCENT;
      sexoMColor = s.sexoMColor || COLOR_MASCULINO_POR_DEFECTO;
      sexoFColor = s.sexoFColor || COLOR_FEMENINO_POR_DEFECTO;
    });
    return () => unsub();
  });

  async function handleUpdateGradeConfig(id: string, nombre: string, color: string, minimo: number) {
    let v = minimo; if (id !== "AI") { if (v < 0) v = 0; if (v > 100) v = 100; } else v = 0;
    try {
      await bridge.invoke("update_grade_config", { id, nombre, color, minimo: v });
      gradeConfigs = gradeConfigs.map(c => c.id === id ? { ...c, nombre, color, minimo: v } : c);
      onDataChange('configuracion_calificacion');
      await bridge.emit("grade-configs-updated");
    } catch (error) {
      console.error("Error updating grade config:", error);
      await bridge.emit("show-toast", { message: t("ajustes.config.error", { msg: String(error) }), type: "error" });
    }
  }

  /** Android: pide el permiso POST_NOTIFICATIONS (segunda vía si el diálogo
   *  inicial del Welcome no apareció o fue denegado). */
  async function pedirPermisoNotificaciones() {
    try {
      await bridge.invoke('gd_request_notification_permission');
       await bridge.emit("show-toast", { message: t("ajustes.notif.aviso"), type: "info" });
    } catch (e) {
      await bridge.emit("show-toast", { message: t("ajustes.notif.error", { msg: String(e) }), type: "error" });
    }
  }

  // ---- Bloqueo de la app (PIN/patrón) ----
  let lockModalOpen = $state(false);
  let notifEnabled = $state(false);

  async function refrescarNotif() {
    try { notifEnabled = await bridge.invoke<boolean>('notification_enabled'); } catch { notifEnabled = false; }
  }
  async function toggleNotificaciones() {
    if (!notifEnabled) {
      try { await bridge.invoke('gd_request_notification_permission'); } catch {}
      await refrescarNotif();
      if (!notifEnabled) {
        try { await bridge.invoke('open_notification_settings'); } catch {}
      }
    } else {
      try { await bridge.invoke('open_notification_settings'); } catch {}
    }
  }
  let lockMode = $state<'pin' | 'pattern'>('pin');
  let lockStep = $state<'create' | 'confirm' | 'disable' | 'recover'>('create');
  let patternDragging = $state(false);
  let lockFirst = $state('');
  let lockInput = $state('');
  let lockRecovery = $state('');
  let lockError = $state('');
  let lockBusy = $state(false);

  function openLockModal(mode: 'create' | 'disable' | 'recover' = 'create') {
    lockStep = mode;
    lockFirst = ''; lockInput = ''; lockRecovery = ''; lockError = '';
    lockModalOpen = true;
  }

  async function submitLock() {
    if (lockBusy) return;
    lockBusy = true; lockError = '';
    console.log('[applock] submitLock step=', lockStep, 'input=', lockInput.length, 'first=', lockFirst.length);
    try {
      if (lockStep === 'create' || lockStep === 'confirm') {
        if (lockFirst === '') {
          if (lockInput.length < 4) { lockError = t('applock.min'); lockBusy = false; return; }
          lockFirst = lockInput; lockInput = ''; lockStep = 'confirm';
          lockBusy = false; return;
        }
        if (lockInput !== lockFirst) { console.warn('[applock] mismatch', JSON.stringify(lockInput), JSON.stringify(lockFirst)); lockError = t('applock.noCoincide'); void bridge.emit('show-toast', { message: t('applock.noCoincide'), type: 'error' }); lockFirst = ''; lockInput = ''; lockStep = 'create'; lockBusy = false; return; }
        const r = await appLock.setCredential(lockMode, lockInput, lockRecovery);
        console.log('[applock] setCredential result=', r);
        if (!r.ok) { lockError = r.error ?? t('applock.errorGenerico'); void bridge.emit('show-toast', { message: lockError, type: 'error' }); }
        else { lockModalOpen = false; lockFirst = ''; lockInput = ''; await bridge.emit('show-toast', { message: t('applock.activado'), type: 'success' }); }
      } else if (lockStep === 'disable') {
        const r = await appLock.disable(lockInput);
        if (!r.ok) { lockError = r.error ?? t('applock.errorGenerico'); }
        else { lockModalOpen = false; await bridge.emit('show-toast', { message: t('applock.desactivado'), type: 'success' }); }
      } else if (lockStep === 'recover') {
        if (lockRecovery.trim() === '') { lockError = t('applock.recoveryRequired'); lockBusy = false; return; }
        if (lockFirst === '') {
          if (lockInput.length < 4) { lockError = t('applock.min'); lockBusy = false; return; }
          lockFirst = lockInput; lockInput = ''; lockStep = 'confirm'; lockBusy = false; return;
        }
        if (lockInput !== lockFirst) { lockError = t('applock.noCoincide'); lockFirst = ''; lockInput = ''; lockStep = 'recover'; lockBusy = false; return; }
        const r = await appLock.resetWithRecovery(lockRecovery, lockMode, lockInput);
        if (!r.ok) { lockError = r.error ?? t('applock.errorGenerico'); }
        else { lockModalOpen = false; await bridge.emit('show-toast', { message: t('applock.restablecido'), type: 'success' }); }
      }
    } catch (e) { console.error('[applock] submitLock threw:', e); lockError = String(e); }
    lockBusy = false;
  }

  function onLockDigit(d: string) {
    if (lockInput.length >= 6) return;
    lockInput += d;
  }
  function onLockBack() { lockInput = lockInput.slice(0, -1); }

  const lockInputType = $derived(lockStep === 'disable' ? (appLock.type ?? 'pin') : lockMode);

  function onPatternDot(i: number) {
    if (patternDragging) return;
    // manual tap fallback: append if not present
    if (!lockInput.includes(String(i))) lockInput += String(i);
  }
  function startPatternLock(e: PointerEvent) {
    if (!patternDragging) { lockInput = ''; }
    patternDragging = true;
    const t = e.target as HTMLElement;
    const idx = t?.dataset?.idx;
    if (idx != null && !lockInput.includes(idx)) { lockInput += idx; }
    (e.target as HTMLElement).setPointerCapture?.(e.pointerId);
  }
  function movePatternLock(e: PointerEvent) {
    if (!patternDragging) return;
    const el = document.elementFromPoint(e.clientX, e.clientY) as HTMLElement | null;
    const idx = el?.dataset?.idx;
    if (idx == null) return;
    if (!lockInput.includes(idx)) lockInput += idx;
  }
  function endPatternLock() { patternDragging = false; }


</script>

<!--
  Bloque de APARIENCIA (tema + tono de énfasis). Compartido por escritorio y
  Android: es la misma snippet, con la misma presentación en los dos.

  El tema es un control SEGMENTADO de tres opciones (el de macOS para elegir
  entre Claro / Oscuro / Sistema): un switch de dos estados no puede
  representar tres valores. Los acentos son una fila de muestras redondas con
  la activa marcada con el borde del acento.
-->
{#snippet appearanceSettings()}
  <section class="cfg-card cfg-alto">
    <div class="cfg-head">
      <span class="cfg-icon" style="--c: var(--primary-color)">{@html ICON.apariencia}</span>
      <div class="cfg-head-text">
        <h3 class="cfg-title">{t("appearance.title")}</h3>
        <p class="cfg-desc">{t("appearance.description")}</p>
      </div>
    </div>

    <div class="cfg-block">
      <h4 class="cfg-label">{t("appearance.theme")}</h4>
      <div class="cfg-seg">
        <ModoToggle
          grande
          valor={themeMode}
          etiquetaGrupo={t("appearance.theme")}
          onchange={(id) => handleThemeChange(id)}
          opciones={[
            { id: "claro", etiqueta: t("ajustes.tab.temaClaro") },
            { id: "oscuro", etiqueta: t("ajustes.tab.temaOscuro") },
            { id: "sistema", etiqueta: t("ajustes.tab.temaSistema") },
          ]} />
      </div>
    </div>

    <div class="cfg-block">
      <h4 class="cfg-label">{t("appearance.accent")}</h4>
      <p class="cfg-hint">{t("appearance.accentDescription")}</p>
      <div class="accent-row" role="group" aria-label={t("appearance.accent")}>
        {#each ACCENT_PRESETS as preset (preset.id)}
          <button
            type="button"
            class="accent-dot"
            class:on={accentColor === preset.id}
            style="--sw-dark:{preset.dark.color}; --sw-light:{preset.light.color}"
            aria-label={t(preset.label as any)}
            aria-pressed={accentColor === preset.id}
            title={t(preset.label as any)}
            onclick={() => handleAccentChange(preset.id)}
          >
            <span class="accent-dot-fill"></span>
          </button>
        {/each}
      </div>
    </div>
  </section>
{/snippet}

<div class="page-container ajustes-page" style="display: flex; flex-direction: column; width: 100%; align-items: stretch;{(soloContenido ? ';padding:0' : '')}">

  {#if !isAndroid}
    {#if !soloContenido}
      <header class="pag-header">
        <h1 class="pag-title">{t("ajustes.titulo")}</h1>
        <p class="pag-sub">{t("ajustes.tab.configuracion")}</p>
      </header>
    {/if}
    <div class="ajustes-grid">
      <!-- CONFIGURACIÓN -->
      {#if !filtro || filtro === "configuracion"}
        <!--
          Rejilla PROPIA de la seccion General: seis columnas para poder
          EMPAREJAR las tarjetas por tamano (las dos altas ocupan media fila cada
          una y las tres bajas un tercio). Con la rejilla general (auto-fit) el
          alto de una tarjeta dejaba huecos enormes al lado de las cortas.
        -->
        <div class="cfg-config-grid">
        <!-- Apariencia (tema + tono de énfasis) -->
        {@render appearanceSettings()}

        <!-- Color de resaltado de la tabla de notas -->
        <section class="cfg-card cfg-alto">
          <div class="cfg-head">
            <span class="cfg-icon" style="--c: var(--success)">{@html ICON.marcador}</span>
            <div class="cfg-head-text">
              <h3 class="cfg-title">{t("ajustes.config.colorResaltado")}</h3>
              <p class="cfg-desc">{t("ajustes.config.colorResaltadoDesc")}</p>
            </div>
          </div>

          <div class="cfg-block">
            <div class="cfg-row">
              <div class="cfg-row-text">
                <span class="cfg-row-label">{t("ajustes.config.colorResaltado")}</span>
                <span class="cfg-row-desc">{t("ajustes.config.colorResaltadoDesc")}</span>
              </div>
              <div class="cfg-row-actions">
                <span class="cfg-hex">{highlightColor.toUpperCase()}</span>
                <div class="cfg-swatch" style="background-color: {highlightColor}" onclick={() => document.getElementById("highlight-color-picker")?.click()} role="presentation">
                  <input id="highlight-color-picker" type="color" value={highlightColor} oninput={(e) => handleUpdateHighlightColor((e.target as HTMLInputElement).value)} aria-label={t("ajustes.config.colorResaltado")} />
                </div>
              </div>
            </div>
            <div class="preset-row">
              {#each PRESET_COLORS as preset}
                <button
                  type="button"
                  class="preset-dot"
                  class:on={highlightColor.toLowerCase() === preset.toLowerCase()}
                  style="background-color: {preset}"
                  onclick={() => handleUpdateHighlightColor(preset)}
                  title={preset}
                  aria-label={preset}></button>
              {/each}
            </div>
          </div>

          <div class="cfg-block">
            <h4 class="cfg-label">{t("ajustes.config.vistaPrevia")}</h4>
            <div class="preview-box">
              <div class="preview-chip" style="background: {highlightColor}1a; border-left: 3px solid {highlightColor}; color: {highlightColor}">Juan Pérez García</div>
              <span class="preview-note">{t("ajustes.config.vistaPreviaEjemplo")}</span>
            </div>
          </div>
        </section>

        <!-- ── Color por sexo ──
             Afecta a las tablas y paneles de Notas, Asistencia y Estudiantes.
             Los defaults son los que ya usaba la app: azul masculino, rosa
             femenino. -->
        <section class="cfg-card cfg-bajo">
          <div class="cfg-head">
            <span class="cfg-icon" style="--c: var(--info)">{@html ICON.paleta}</span>
            <div class="cfg-head-text">
              <h3 class="cfg-title">{t("ajustes.config.colorSexo")}</h3>
              <p class="cfg-desc">{t("ajustes.config.colorSexoDesc")}</p>
            </div>
          </div>
          <div class="cfg-block">
            <ColorPickerSexo colorM={sexoMColor} colorF={sexoFColor} onChange={handleUpdateSexoColor} />
          </div>
        </section>

        <!-- ── Navegador del login de Google (solo escritorio) ──
             Windows no siempre abre el navegador que uno usa: decide con la
             asociación http/https del usuario, y Edge se auto-registra al
             instalarse, así que esa asociación suele seguir apuntando a Edge.
             Acá se elige con qué navegador se hace el login, sin depender de
             eso. Si el elegido no está instalado se cae al del sistema. -->
        <section class="cfg-card cfg-bajo">
          <div class="cfg-head">
            <span class="cfg-icon" style="--c: var(--primary-color)">{@html ICON.globo}</span>
            <div class="cfg-head-text">
              <h3 class="cfg-title">{t("nav.titulo")}</h3>
              <p class="cfg-desc">{t("nav.desc")}</p>
            </div>
          </div>
          <div class="cfg-block">
            <BrowserPicker />
          </div>
        </section>

        <!-- ── Idioma de la aplicación ──
             También en el WelcomePage: el idioma tiene que poder elegirse
             ANTES de entrar a la app (ver LanguagePicker.svelte). -->
        <section class="cfg-card cfg-bajo">
          <div class="cfg-head">
            <span class="cfg-icon" style="--c: var(--info)">{@html ICON.globo}</span>
            <div class="cfg-head-text">
              <h3 class="cfg-title">{t("idioma.titulo")}</h3>
              <p class="cfg-desc">{t("idioma.descripcion")}</p>
            </div>
          </div>
          <div class="cfg-block">
            <LanguagePicker />
          </div>
        </section>
        </div>
      {/if}

<!-- DEBUGGING -->
  <!-- Un SOLO render. Antes había un segundo `<DebugPage />` en
       `{#if activeTab === "debugging"}` más abajo, y no lo separaba ningún
       `{:else}`: al abrir la sección se cumplían AMBAS condiciones
       (`!filtro` porque el shell no pasa `filtro`, y `activeTab === 'debugging'`
       porque el efecto de sección lo setea), así que se montaban dos instancias
       con dos `ultimoTimer` independientes y dos backups por periodo. -->
  {#if !filtro || filtro === "debugging"}
    <DebugPage />
  {/if}

      <!-- INFO -->
      {#if !filtro || filtro === "acercaDe"}
        <InfoPage />
      {/if}
    </div>
  {/if}

  {#if isAndroid && !soloContenido && activeTab === null}
    <div class="android-list">
      <h1 class="pag-title android-title">{t("ajustes.titulo")}</h1>
      <div class="android-list-items">
        {#each tabsVisibles as tab (tab.id)}
          {@const color = TAB_COLORS[tab.id] || 'var(--primary-color)'}
          <button class="tab-item" style="--tab-color: {color}" onclick={() => activeTab = tab.id} type="button">
            <span class="tab-item-icon" aria-hidden="true">
              {#if tab.id === "acercaDe"}
                <img src={appIcon} alt="" style="width:22px;height:22px;border-radius:6px;object-fit:contain;" />
              {:else}
                {@html tab.icon}
              {/if}
            </span>
            <span class="tab-item-label">{tab.label}</span>
            <svg class="tab-item-chevron" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="16" height="16" aria-hidden="true"><path d="m9 6 6 6-6 6"/></svg>
          </button>
        {/each}
      </div>
    </div>
  {:else if isAndroid && (soloContenido || activeTab !== null)}
    <!-- Full-bleed: mismo criterio que EvaluacionesPage, sin padding lateral ni
         wrappers que intermediates puedan encoger. Solo aire vertical abajo. -->
    <div class="android-content">
      <!-- El back nativo de Android ya maneja la vuelta (registerBackHandler) -->
      <div class="settings-content-wrapper" style="width:100%;min-width:0;">
        <!-- NOTIFICACIONES DE ASISTENCIA (solo Android) — modulo propio -->
        {#if tabActual === "notificaciones"}
          <NotificacionesPage />
        {/if}

        <!-- CONFIGURACIÓN -->
        {#if tabActual === "configuracion" || tabActual === "apariencia" || tabActual === "colores" || tabActual === "idioma" || tabActual === "bloqueo" || tabActual === "notificaciones"}
          <!-- Una tarjeta glass por bloque, con el padding de la propia tarjeta.
               Antes todo iba dentro de un `category-card` con `padding:2rem` y
               cada bloque con `padding:1.5rem`: en un teléfono quedaban ~200px
               útiles y todo se veía angosto. Sin el card externo no hay doble
               marco ni padding duplicado. -->
          <section class="and-settings">
            <!-- Apariencia (tema + tono deemphasis): snippet COMPARTIDO con
                 escritorio, misma presentación en los dos. -->
            {#if tabActual === "configuracion" || tabActual === "apariencia"}{@render appearanceSettings()}{/if}

            {#if tabActual === "configuracion" || tabActual === "colores"}
            <!-- Color de resaltado de la tabla de notas -->
            <div class="and-card">
              <div class="and-head">
                <span class="and-head-icon" style="--c: var(--success)">{@html ICON.marcador}</span>
                <div class="and-head-text">
                  <h4>{t("ajustes.config.colorResaltado")}</h4>
                  <p>{t("ajustes.config.colorResaltadoLargo")}</p>
                </div>
              </div>
              <div class="and-row">
                <span class="and-hex">{highlightColor.toUpperCase()}</span>
                <div class="and-swatch" style="background-color:{highlightColor}" onclick={() => document.getElementById("highlight-color-picker-and")?.click()} role="presentation">
                  <input id="highlight-color-picker-and" type="color" value={highlightColor} oninput={(e) => handleUpdateHighlightColor((e.target as HTMLInputElement).value)} aria-label={t("ajustes.config.colorResaltado")} />
                </div>
              </div>
              <div class="and-presets">
                {#each PRESET_COLORS as preset}
                  <button class="and-preset" class:on={highlightColor.toLowerCase() === preset.toLowerCase()} style="background-color:{preset}" onclick={() => handleUpdateHighlightColor(preset)} title={preset} aria-label={preset} type="button"></button>
                {/each}
              </div>
              <div class="and-preview-box">
                <h5>{t("ajustes.config.vistaPrevia")}</h5>
                <div class="and-preview">
                  <div class="and-preview-chip" style="background:{highlightColor}1a;border-left:3px solid {highlightColor};color:{highlightColor}">Juan Pérez García</div>
                  <span class="and-preview-note">{t("ajustes.config.vistaPreviaEjemplo")}</span>
                </div>
              </div>
            </div>

            {/if}

            {#if tabActual === "configuracion" || tabActual === "colores"}
            <!-- Color por sexo -->
            <div class="and-card">
              <div class="and-head">
                <span class="and-head-icon" style="--c: var(--info)">{@html ICON.paleta}</span>
                <div class="and-head-text">
                  <h4>{t("ajustes.config.colorSexo")}</h4>
                  <p>{t("ajustes.config.colorSexoDesc")}</p>
                </div>
              </div>
              <ColorPickerSexo colorM={sexoMColor} colorF={sexoFColor} onChange={handleUpdateSexoColor} compacto />
            </div>

            {/if}

            {#if tabActual === "configuracion" || tabActual === "bloqueo"}
            <!-- Bloqueo de la app (PIN/patrón) — solo Android -->
            <div class="and-card">
              <div class="and-head">
                <span class="and-head-icon" style="--c: var(--primary-color)">{@html ICON.candado ?? ''}</span>
                <div class="and-head-text">
                  <h4>{t('applock.tituloAjustes')}</h4>
                  <p>{t('applock.desc')}</p>
                </div>
              </div>
              {#if appLock.enabled}
                <p class="and-hex">{t('applock.tipo')}: {appLock.type === 'pin' ? t('applock.pin') : t('applock.patron')}</p>
                <div class="and-row">
                  <button class="and-btn" onclick={() => openLockModal('disable')} type="button">{t('applock.desactivar')}</button>
                  <button class="and-btn" onclick={() => { lockMode = appLock.type ?? 'pin'; openLockModal('create'); }} type="button">{t('applock.cambiar')}</button>
                  <button class="and-btn" onclick={() => appLock.lock()} type="button">{t('applock.bloquearAhora')}</button>
                </div>
                <button class="and-btn" onclick={() => { lockMode = appLock.type ?? 'pin'; openLockModal('recover'); }} type="button" style="margin-top:8px">{t('applock.olvide')}</button>
              {:else}
                <div class="and-row">
                  <button class="and-btn" class:on={lockMode==='pin'} onclick={() => { lockMode='pin'; openLockModal('create'); }} type="button">{t('applock.usarPin')}</button>
                  <button class="and-btn" class:on={lockMode==='pattern'} onclick={() => { lockMode='pattern'; openLockModal('create'); }} type="button">{t('applock.usarPatron')}</button>
                </div>
              {/if}
            </div>

            {/if}

            {#if tabActual === "configuracion" || tabActual === "notificaciones"}
            <!-- Notificaciones de asistencia (solo Android, AlarmManager) -->
            <div class="and-card">
              <div class="and-head">
                <span class="and-head-icon" style="--c: var(--warning)">{@html ICON.campana}</span>
                <div class="and-head-text">
                  <h4>{t("ajustes.notif.titulo")}</h4>
                  <p>{t("ajustes.notif.desc")}</p>
                </div>
              </div>
              <div class="and-row">
                <span class="and-hex">{notifEnabled ? t('ajustes.notif.activadas') : t('ajustes.notif.desactivadas')}</span>
                <button class="and-btn" onclick={toggleNotificaciones} type="button">
                  {notifEnabled ? t('ajustes.notif.abrirAjustes') : t('ajustes.notif.activar')}
                </button>
              </div>
            </div>

            {/if}

            {#if tabActual === "configuracion" || tabActual === "idioma"}
            <!-- Idioma (también en WelcomePage: debe elegirse ANTES de entrar) -->
            <div class="and-card">
              <div class="and-head">
                <span class="and-head-icon" style="--c: var(--info)">{@html ICON.globo}</span>
                <div class="and-head-text">
                  <h4>{t("idioma.titulo")}</h4>
                  <p>{t("idioma.descripcion")}</p>
                </div>
              </div>
              <LanguagePicker />
            </div>
        {/if}
          </section>
        {/if}

        <!-- DEPURACIÓN y ACERCA DE.
             Faltaban en la rama de Android: los únicos bloques que los montaban
             estaban en el `{#if !isAndroid}` de arriba, así que desde
             Configuración en el teléfono se abría la sección y no se veía NADA.
             Se usa `tabActual` (no `activeTab`) porque en `soloContenido` manda
             el `seccion` que pasó el shell. -->
        {#if tabActual === "debugging"}
          <DebugPage />
        {/if}

        {#if tabActual === "acercaDe"}
          <InfoPage />
        {/if}

  </div>
    </div>
  {/if}

  {#if lockModalOpen}
    <div use:portalToBody class="lock-modal-overlay" role="dialog" aria-modal="true">
      <div class="lock-modal">
        <h3>{lockStep === 'disable' ? t('applock.desactivar') : (lockStep === 'confirm' ? t('applock.confirmar') : t('applock.crear'))}</h3>
        <p class="lock-modal-sub">{lockStep === 'confirm' ? t('applock.repite') : (lockStep === 'disable' ? t('applock.ingresaActual') : (lockStep === 'recover' ? (lockFirst === '' ? t('applock.ingresaRecovery') : t('applock.repite')) : (lockMode === 'pin' ? t('applock.ingresaPin') : t('applock.ingresaPatron'))))}</p>
        {#if lockStep === 'create' && lockFirst === ''}
          <input class="lock-recovery-input" type="text" placeholder={t('applock.recoveryPlaceholder')} bind:value={lockRecovery} />
        {/if}
        {#if lockStep === 'recover' && lockFirst === ''}
          <input class="lock-recovery-input" type="text" placeholder={t('applock.recoveryPlaceholder')} bind:value={lockRecovery} />
        {/if}
        <div class="lock-modal-dots">
          {#each Array(Math.max(4, lockInput.length)) as _, i}
            <span class="dot" class:filled={i < lockInput.length}></span>
          {/each}
        </div>
        {#if lockInputType === 'pin'}
          <div class="keypad">
            {#each ['1','2','3','4','5','6','7','8','9','','0','⌫'] as k}
              {#if k === ''}<span></span>
              {:else if k === '⌫'}<button type="button" class="key" onclick={onLockBack}>⌫</button>
              {:else}<button type="button" class="key" onclick={() => onLockDigit(k)}>{k}</button>{/if}
            {/each}
          </div>
        {:else}
          <div class="pattern-grid" onpointerup={endPatternLock} onpointerleave={endPatternLock}>
            {#each Array(9) as _, i}
              <button type="button" class="pdot" class:active={lockInput.includes(String(i))} data-idx={i}
                onpointerdown={startPatternLock} onpointermove={movePatternLock} onclick={() => onPatternDot(i)}></button>
            {/each}
          </div>
          <button type="button" class="and-btn" onclick={() => { lockInput = ''; }} style="margin-top:8px">{t('comun.cancelar')}</button>
          <p class="lock-modal-hint">{t('applock.patronHint')}</p>
        {/if}
        {#if lockError}<p class="lock-modal-err">{lockError}</p>{/if}
        <div class="lock-modal-actions">
          <button type="button" class="and-btn" onclick={() => { lockModalOpen = false; }}>{t('comun.cancelar')}</button>
          <button type="button" class="and-btn" onclick={submitLock} disabled={lockBusy}>{t('comun.aceptar')}</button>
        </div>
      </div>
    </div>
  {/if}

</div>

<style>
  /* El selector de navegador del login vive en BrowserPicker.svelte (shared
     con el WelcomePage); no hay estilos condicionales de botones acá. */

  .ajustes-page {
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
    color: var(--text-primary);
  }

  /* ---------- Encabezado de página ---------- */
  .pag-header {
    display: flex;
    align-items: baseline;
    gap: 0.75rem;
    flex-wrap: wrap;
    margin-bottom: 1rem;
  }

  .pag-title {
    margin: 0;
    font-size: 21px;
    font-weight: 700;
    letter-spacing: -0.02em;
    color: var(--text-primary);
  }

  .pag-sub {
    margin: 0;
    font-size: 0.8rem;
    color: var(--text-secondary);
  }

  .android-title {
    font-size: 20px;
    margin-bottom: 0.9rem;
  }

  /* ---------- Rejilla de tarjetas ---------- */
  .ajustes-grid {
    display: grid;
    /* auto-fit (no auto-fill): colapsa las columnas vacías para que una card
       sola ocupe todo el ancho. Con auto-fill quedaba en 1/3 del ancho. */
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr));
    gap: 1rem;
    align-items: start;
  }
  /* ---------- Rejilla de la seccion General ----------
     Seis columnas para EMPAREJAR las tarjetas por tamano: las dos altas
     (Apariencia y Color de resaltado) ocupan media fila cada una y las tres
     bajas un tercio. Con la rejilla general (auto-fit) una tarjeta alta
     dejaba un hueco enorme al lado de las cortas. `align-items: stretch`
     para que las dos de una fila terminen con la MISMA altura. */
  .cfg-config-grid {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 1rem;
    align-items: stretch;
  }
  .cfg-alto { grid-column: span 3; }
  .cfg-bajo { grid-column: span 2; }

  /* Sin espacio para seis columnas: dos por fila y las tarjetas sueltas. */
  @media (max-width: 1100px) {
    .cfg-config-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .cfg-alto, .cfg-bajo { grid-column: span 1; }
  }
  /* Telefono: una sola columna. */
  @media (max-width: 640px) {
    .cfg-config-grid { grid-template-columns: 1fr; }
  }

  /* ---------- Tarjeta macOS ---------- */
  .cfg-card {
    display: flex;
    flex-direction: column;
    min-width: 0;
    padding: 1rem 1.1rem 1.1rem;
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow);
  }

  .cfg-head {
    display: flex;
    align-items: flex-start;
    gap: 0.7rem;
    min-width: 0;
  }

  .cfg-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 34px;
    height: 34px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    color: var(--c, var(--primary-color));
    background: color-mix(in srgb, var(--c, var(--primary-color)) 14%, transparent);
    border: 1px solid color-mix(in srgb, var(--c, var(--primary-color)) 26%, transparent);
  }

  .cfg-icon :global(svg) { width: 18px; height: 18px; }

  .cfg-head-text { min-width: 0; }

  .cfg-title {
    margin: 0;
    font-size: 0.95rem;
    font-weight: 700;
    letter-spacing: -0.01em;
    color: var(--text-primary);
  }

  .cfg-desc {
    margin: 0.15rem 0 0;
    font-size: 0.76rem;
    line-height: 1.4;
    color: var(--text-secondary);
  }

  /* ---------- Bloques dentro de la tarjeta ---------- */
  .cfg-block {
    margin-top: 0.9rem;
    padding-top: 0.85rem;
    border-top: 1px solid var(--border-light);
  }

  /* El primer bloque de una tarjeta va pegado al encabezado: sin borde
     separador ni padding extra. */
  .cfg-head + .cfg-block {
    border-top: none;
    padding-top: 0;
  }

  .cfg-label {
    margin: 0 0 0.55rem;
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .cfg-hint {
    margin: -0.25rem 0 0.6rem;
    font-size: 0.75rem;
    color: var(--text-secondary);
  }

  .cfg-seg { display: flex; }

  .cfg-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 1rem;
    flex-wrap: wrap;
  }

  .cfg-row-text {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    min-width: 0;
    flex: 1 1 auto;
  }

  .cfg-row-label {
    font-size: 0.86rem;
    font-weight: 600;
    color: var(--text-primary);
  }

  .cfg-row-desc {
    font-size: 0.75rem;
    color: var(--text-secondary);
  }

  .cfg-row-actions {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    flex-shrink: 0;
  }

  .cfg-hex {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.76rem;
    font-weight: 600;
    letter-spacing: 0.03em;
    color: var(--text-secondary);
  }

  /* Swatch del color de resaltado: el `<input type="color">` real queda
     transparente encima (se abre al hacer clic), pero el recuadro visible lo
     dibuja el token del color elegido. */
  .cfg-swatch {
    position: relative;
    width: 42px;
    height: 42px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
    cursor: pointer;
    overflow: hidden;
    transition: transform 0.12s ease, box-shadow 0.12s ease;
  }

  
  .cfg-swatch input {
    position: absolute;
    inset: -25%;
    width: 150%;
    height: 150%;
    border: none;
    padding: 0;
    opacity: 0;
    cursor: pointer;
  }

  .preset-row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 0.75rem;
  }

  .preset-dot {
    width: 24px;
    height: 24px;
    padding: 0;
    border-radius: 50%;
    border: 1px solid var(--border);
    cursor: pointer;
    transition: transform 0.12s ease, box-shadow 0.12s ease;
  }

  
  .preset-dot.on {
    border: 2px solid var(--primary-color);
    box-shadow: 0 0 0 3px var(--primary-light);
    transform: scale(1.08);
  }

  .preview-box {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.6rem;
    padding: 0.7rem;
    border-radius: var(--radius);
    border: 1px solid var(--border-light);
    background: var(--bg-tertiary);
  }

  .preview-chip {
    padding: 0.28rem 0.6rem;
    border-radius: var(--radius-sm);
    font-size: 0.8rem;
    font-weight: 700;
  }

  .preview-note {
    font-size: 0.74rem;
    color: var(--text-secondary);
  }

  /* ---------- Selector de acento: fila de muestras redondas ---------- */
  .accent-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem;
  }

  .accent-dot {
    width: 30px;
    height: 30px;
    padding: 3px;
    border-radius: 50%;
    border: 2px solid transparent;
    background: var(--bg-tertiary);
    cursor: pointer;
    transition: border-color 0.13s ease, box-shadow 0.13s ease, transform 0.13s ease;
  }

  
  .accent-dot.on {
    border-color: var(--primary-color);
    box-shadow: 0 0 0 3px var(--primary-light);
  }

  .accent-dot-fill {
    display: block;
    width: 100%;
    height: 100%;
    border-radius: 50%;
    background: linear-gradient(135deg, var(--sw-dark), var(--sw-light));
  }

  /* ---------- Lista de secciones (Android) ---------- */
  .android-list {
    padding: 1rem;
  }

  .android-list-items {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
  }

  .tab-item {
    display: flex;
    align-items: center;
    gap: 0.85rem;
    width: 100%;
    padding: 0.85rem 1rem;
    border: 1px solid var(--card-border);
    border-left: 3px solid var(--tab-color, var(--primary-color));
    border-radius: var(--radius);
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow-sm);
    color: var(--text-primary);
    font-family: inherit;
    cursor: pointer;
    text-align: left;
    transition: background 0.13s ease, border-color 0.13s ease, transform 0.13s ease;
  }

  .tab-item:hover {
    background: var(--bg-hover);
    border-color: color-mix(in srgb, var(--tab-color, var(--primary-color)) 45%, var(--card-border));
  }

  .tab-item:active { background: var(--bg-active); }

  .tab-item-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 36px;
    height: 36px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    color: var(--tab-color, var(--primary-color));
    background: color-mix(in srgb, var(--tab-color, var(--primary-color)) 14%, transparent);
  }

  .tab-item-icon :global(svg) { width: 18px; height: 18px; }

  .tab-item-label {
    flex: 1;
    min-width: 0;
    font-size: 0.95rem;
    font-weight: 600;
    color: var(--text-primary);
  }

  .tab-item-chevron { color: var(--text-muted); flex-shrink: 0; }

  /* ── Ajustes → General en Android ──────────────────────────────────────
     Una tarjeta glass por bloque. El padding lo aporta la propia tarjeta
     (`0.9rem`): antes cada bloque traía `1.5rem` y el contenedor un `2rem`
     extra, así que en un teléfono el contenido quedaba ~200px de ancho. */
  .and-settings {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    width: 100%;
    min-width: 0;
  }

  .and-card {
    width: 100%;
    min-width: 0;
    box-sizing: border-box;
    padding: 0.9rem;
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    box-shadow: var(--shadow);
  }

  .and-head {
    display: flex;
    align-items: flex-start;
    gap: 0.7rem;
    min-width: 0;
  }

  .and-head-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 34px;
    height: 34px;
    flex-shrink: 0;
    border-radius: var(--radius-sm);
    color: var(--c, var(--primary-color));
    background: color-mix(in srgb, var(--c, var(--primary-color)) 14%, transparent);
    border: 1px solid color-mix(in srgb, var(--c, var(--primary-color)) 26%, transparent);
  }

  .and-head-icon :global(svg) { width: 18px; height: 18px; }

  .and-head-text { min-width: 0; }

  .and-head-text h4 {
    margin: 0;
    font-size: 0.95rem;
    font-weight: 700;
    color: var(--text-primary);
  }

  .and-head-text p {
    margin: 0.15rem 0 0;
    font-size: 0.76rem;
    line-height: 1.4;
    color: var(--text-secondary);
  }

  .and-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    margin-top: 0.85rem;
  }

  .and-hex {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.78rem;
    font-weight: 600;
    letter-spacing: 0.03em;
    color: var(--text-secondary);
  }

  .and-swatch {
    width: 44px;
    height: 44px;
    flex-shrink: 0;
    position: relative;
    overflow: hidden;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-sm);
    cursor: pointer;
  }

  .and-swatch input {
    position: absolute;
    inset: -25%;
    width: 150%;
    height: 150%;
    border: none;
    padding: 0;
    opacity: 0;
    cursor: pointer;
  }

  .and-presets {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 0.85rem;
  }

  .and-preset {
    width: 24px;
    height: 24px;
    padding: 0;
    border-radius: 50%;
    border: 1px solid var(--border);
    cursor: pointer;
    transition: transform 0.13s ease, box-shadow 0.13s ease;
  }

  .and-preset.on {
    border: 2px solid var(--primary-color);
    box-shadow: 0 0 0 3px var(--primary-light);
    transform: scale(1.08);
  }

  .and-preview-box {
    margin-top: 0.85rem;
    padding: 0.7rem;
    border-radius: var(--radius);
    border: 1px solid var(--border-light);
    background: var(--bg-tertiary);
  }

  .and-preview-box h5 {
    margin: 0 0 0.5rem;
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--text-muted);
  }

  .and-preview {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.6rem;
  }

  .and-preview-chip {
    padding: 0.28rem 0.6rem;
    border-radius: var(--radius-sm);
    font-size: 0.8rem;
    font-weight: 700;
  }

  .and-preview-note {
    font-size: 0.74rem;
    color: var(--text-secondary);
  }

  .and-btn {
    width: 100%;
    margin-top: 0.85rem;
    padding: 0.55rem 1.1rem;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: var(--primary-color);
    color: #fff;
    font-family: inherit;
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;
    transition: background 0.13s ease, transform 0.13s ease;
  }

  .and-btn:hover { background: var(--primary-hover); }
  .and-btn:active { transform: translateY(1px); }

  .android-content {
    padding: 0 0 1.5rem;
    width: 100%;
    max-width: 100%;
    min-width: 0;
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    align-items: stretch;
  }

  @media (max-width: 520px) {
    .cfg-card { padding: 0.85rem 0.9rem 0.95rem; }
    .pag-title { font-size: 20px; }
  }

  .lock-modal-overlay {
    position: fixed; inset: 0; z-index: 200000;
    display: flex; align-items: center; justify-content: center;
    background: rgba(0,0,0,0.7); backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
  }
  .lock-modal {
    width: min(360px, 92vw); max-height: 85vh; overflow-y: auto; padding: 20px 18px; border-radius: var(--radius-lg);
    background: var(--bg-elevated); border: 1px solid var(--border); box-shadow: var(--shadow-lg);
    text-align: center; font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', sans-serif;
    display: flex; flex-direction: column; gap: 10px;
  }
  .lock-modal h3 { margin: 0; font-size: 1.15rem; font-weight: 700; color: var(--text-primary); }
  .lock-modal-sub { margin: 0; font-size: 0.85rem; color: var(--text-secondary); }
  .lock-modal-dots { display: flex; justify-content: center; gap: 10px; }
  .lock-modal-dots .dot { width: 10px; height: 10px; border-radius: 50%; border: 2px solid var(--border); background: transparent; }
  .lock-modal-dots .dot.filled { background: var(--primary-color); border-color: var(--primary-color); }
  .lock-modal-err { color: var(--danger); font-size: 0.85rem; margin: 0; }
  .lock-modal-hint { color: var(--text-secondary); font-size: 0.78rem; margin: 0; }
  .lock-modal-actions { display: flex; gap: 8px; justify-content: center; }
  .lock-recovery-input {
    width: 100%; padding: 8px 10px; border-radius: var(--radius); border: 1px solid var(--border);
    background: var(--bg-tertiary); color: var(--text-primary); font-size: 0.9rem;
  }
  .keypad { display: grid; grid-template-columns: repeat(3, 1fr); gap: 8px; max-width: 240px; margin: 0 auto; }
  .key { height: 48px; border-radius: var(--radius); border: 1px solid var(--border); background: var(--bg-tertiary); color: var(--text-primary); font-size: 1.3rem; font-weight: 600; cursor: pointer; }
  .key:active { transform: scale(0.94); }
  .pattern-grid { position: relative; width: 200px; height: 200px; margin: 0 auto; display: grid; grid-template-columns: repeat(3, 1fr); gap: 10px; touch-action: none; }
  .pdot { width: 100%; aspect-ratio: 1; border-radius: 50%; border: 2px solid var(--border); background: var(--bg-tertiary); cursor: pointer; }
  .pdot.active { background: var(--primary-color); border-color: var(--primary-color); }
</style>
