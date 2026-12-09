<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { bridge } from "./lib/bridge";
  import { portalToBody } from "./lib/portalToBody";
  import { handleBack, isBackAuthInProgress, setBackAuthInProgress } from "./lib/androidBack";
  import { syncService } from "./lib/syncService";
  import { isD1Configured, d1SyncManager } from "./lib/syncService";
  import { driveSyncService, ensureDriveSession, ensureDriveAccountEmail } from "./lib/driveSyncService";
  import { driveAutoBackup } from "./lib/driveAutoBackup";
  import { ensureWsSync, stopWsSync } from "./lib/wsSyncService";
  import { loadAppSettings, saveAppSettings, getAppSettings, onAppSettingsChange, hydrateFromLocalStorage } from "./lib/appSettings";
  import { aplicarColoresSexo } from "./lib/coloresSexo.svelte";
  import { applyAccentColor, applyUiOpacity, DEFAULT_ACCENT, DEFAULT_UI_OPACITY } from "./lib/theme";
  import { getLocalDateISOString } from "./lib/dateUtils";
  import { aplicarAlarmaAsistencia, avisarPendientesAlAbrir } from "./lib/attendanceAlarm";
  import type { AppSettings } from "./lib/appSettings";
  import { leerPistaInit, marcarInitCompletada, limpiarPistaInit } from "./lib/appInitHint";
  import { t } from "./lib/i18n.svelte";
  import { registrarDeepLink } from "./lib/deepLink";
  import { conectarConKeyManual } from "./lib/d1KeyImport";
  import appIcon from "./assets/app-icon.png";
  import AppTabContent from "./components/AppTabContent.svelte";
  import Sidebar from "./svelte/Sidebar.svelte";
  import WelcomePage from "./svelte/WelcomePage.svelte";
  import MobileTopBar from "./svelte/MobileTopBar.svelte";
  import AndroidNavigationDrawer from "./svelte/AndroidNavigationDrawer.svelte";
  import LockScreen from "./svelte/LockScreen.svelte";
  import TouchShield from "./svelte/TouchShield.svelte";
  import ConfirmDialog from "./svelte/ConfirmDialog.svelte";
  import CommandPalette from "./svelte/CommandPalette.svelte";
  import { appLock } from "./lib/appLock.svelte";
  import { touchShield } from "./lib/touchShield.svelte";
  import ModalNubeD1 from "./svelte/modales/ModalNubeD1.svelte";
  import ModalNubeDrive from "./svelte/modales/ModalNubeDrive.svelte";
  import UpdatePrompt from "./svelte/UpdatePrompt.svelte";
  import { initUpdates } from "./lib/updates.svelte";

  import type { Tab } from "./lib/types";

  // Every page mounts from startup; `visitedTabs` only keeps the history so it
  // can be rehydrated without flickering. It must always include the active tab
  // or its block is not rendered and the content area stays empty.
  // The cloud (Cloudflare D1 + Drive) is no longer a tab: it lives in modals
  // opened from the sidebar cards / Android header chips. The Cuenta page is gone.
  const DEFAULT_TABS: Tab[] = ["dashboard", "notas", "estudiantes", "ajustes", "asistencia"];

  /** ¿El string recibido corresponde a una tab vigente? */
  function esTabValida(v: string): v is Tab {
    return (DEFAULT_TABS as string[]).includes(v);
  }

  /**
   * Estado de arranque de la app:
   *   - `null`  → todavía no se sabe si la app está configurada (splash).
   *   - `true`  → está configurada: se muestra el Dashboard.
   *   - `false` → hay que pasar por el Welcome.
   *
   * La PISTA local (`lib/appInitHint.ts`) permite entrar al Dashboard en el
   * PRIMER render, sin esperar a que se abra la base SQLite (que tarda en
   * abrir y migrar, sobre todo en Android). `is_app_initialized` confirma
   * después; si contradijera la pista, se cae al Welcome.
   */
  let initialized = $state<boolean | null>(leerPistaInit() ? true : null);
  /** Cleanup del listener de enlaces profundos (ver onMount). */
  let offDeepLink: (() => void) | null = null;
  /**
   * La plataforma se detecta de forma SÍNCRONA al crear el componente, no en
   * `onMount`: el primer render ya tiene que saber si es Android, porque de
   * eso depende que el LockScreen esté montado ANTES de que se pinte el
   * contenido. Si se detectara después, el Dashboard se vería un instante sin
   * la pantalla de bloqueo encima.
   */
  const ES_ANDROID = /Android/i.test(navigator.userAgent);
  let isMobile = $state(window.innerWidth <= 768 || ES_ANDROID);
  let isAndroid = $state(ES_ANDROID);
  // Ventana de escritorio estrecha (769–1024px): el sidebar pasa a `position:fixed`
  // por el media query del CSS, así que la columna del grid debe colapsar igual
  // que en móvil para que el contenido principal ocupe todo el ancho.
  let isNarrow = $state(!ES_ANDROID && window.innerWidth > 768 && window.innerWidth <= 1024);
  /**
   * Bloqueo de la app (PIN/patrón).
   *
   * `appLock.init()` lee el `localStorage` de forma SINCRONA (no tiene awaits),
   * así que se llama aquí, en la creación del componente, y NO en `onMount`:
   * el LockScreen tiene que estar montado en el PRIMER render. Con el arranque
   * directo al Dashboard, hacerlo en `onMount` dejaba ver el contenido de la
   * app un instante sin la pantalla de bloqueo encima.
   */
  if (ES_ANDROID) void appLock.init();
  let activeTab = $state<Tab>("dashboard");
  /**
   * Timestamp of the last back press while already on the dashboard.
   * Android exits the app only after two presses within two seconds.
   */
  let ultimoBackMs = 0;
  let paletteOpen = $state(false);
  /**
   * Exit confirmation. Pressing back twice on the dashboard never closes the
   * app directly: it opens this dialog and only `finish_app` runs after the
   * user confirms. Closing the app from a key press made it look like it had
   * crashed and forced a relaunch.
   */
  let salirOpen = $state(false);
  let visitedTabs = $state<Set<Tab>>(new Set(DEFAULT_TABS));
  let sidebarWidth = $state(Math.min(Math.max(220, Math.floor(window.innerWidth * 0.16)), 260));
  let drawerOpen = $state(false);
  let isResizing = $state(false);
  /**
   * Aviso flotante. `accion` lo convierte en un aviso ACCIONABLE (p. ej.
   * «Abrir carpeta» al terminar una exportación): el botón ejecuta la acción y
   * el aviso se cierra. Va en el payload del evento como datos planos
   * (`{ label, ruta }`) porque una función no sobrevive al bus de eventos.
   */
  interface ToastAccion { label: string; ruta: string }
  let toast: { message: string; type: string; isOpen: boolean; accion?: ToastAccion } =
    $state({ message: "", type: "info", isOpen: false });
  let toastTimer: ReturnType<typeof setTimeout> | null = null;
  let unlisten: (() => void)[] = [];
  /**
   * Iconos del aviso flotante, uno por tipo. Sin icono, el unico rasgo que
   * distinguia un error de un exito era el color del borde.
   */
  const TOAST_ICON: Record<string, string> = {
    success: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7"/></svg>',
    error: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="8.6"/><path d="M12 7.6v5.2"/><path d="M12 16.2h.01"/></svg>',
    warning: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4.6 2.9 19.4h18.2z"/><path d="M12 10v4.2"/><path d="M12 17h.01"/></svg>',
    info: '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="8.6"/><path d="M12 11.2v5"/><path d="M12 7.8h.01"/></svg>',
  };
  /** Sección de Configuración abierta (deep-link). */
  let ajustesSeccion = $state<string>('evaluaciones');
  let solicitudSeccionAjustes = $state(0);

  /** Sección que se abre al entrar a Ajustes sin deep-link. */
  const SECCION_AJUSTES_POR_DEFECTO = 'evaluaciones';

  /** Legacy tab names that became sections of the Ajustes rail. */
  const TAB_A_SECCION_AJUSTES: Record<string, string> = {
    cloud: 'general', account: 'general', evaluaciones: 'evaluaciones',
  };

  // Estado de sync D1 para el chip del header móvil
  let d1Status = $state<string>((d1SyncManager.getState() as { status?: string })?.status ?? 'idle');
  $effect(() => {
    const unsub = d1SyncManager.subscribe((s: unknown) => {
      d1Status = (s as { status?: string })?.status ?? 'idle';
    });
    return () => unsub();
  });
  let asistenciaSubTabRequest = $state<string | null>(null);
  let notasSubTabRequest = $state<string | null>(null);

  // Theme state: "claro" | "oscuro" | "sistema"
  let themeMode = $state(localStorage.getItem("app-theme") || "sistema");

  const oldThemeMap: Record<string, string> = {
    mint: "oscuro", carmesi: "oscuro", amarillo: "oscuro",
    rosado: "oscuro", azul: "oscuro", oscuro: "oscuro",
    claro: "claro",
  };

  function resolveTheme(mode: string): "light" | "dark" {
    const normalized = oldThemeMap[mode] || mode;
    if (normalized === "sistema") {
      return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
    }
    return normalized === "claro" ? "light" : "dark";
  }

  function applyTheme(mode: string) {
    const resolved = resolveTheme(mode);
    document.documentElement.setAttribute("data-theme", resolved);
    applyAccentColor(getAppSettings().accentColor || DEFAULT_ACCENT);
    applyUiOpacity(getAppSettings().uiOpacity ?? DEFAULT_UI_OPACITY);
    localStorage.setItem("app-theme", mode);
    sincronizarFondoNativo(resolved);
  }

  /**
   * El fondo de la ventana NATIVA (el que se ve antes de que la WebView
   * pinte) se pone del mismo color que el tema: si no, al arrancar se ve un
   * destello del color contrario (blanco sobre tema oscuro).
   *
   * En Android no hace nada (allá lo define el tema de la Activity), y en
   * escritorio el comando es un no-op si la ventana todavía no existe.
   */
  function sincronizarFondoNativo(resolved: "dark" | "light") {
    if (isAndroid) return;
    const [r, g, b] = resolved === "dark" ? [28, 28, 30] : [242, 242, 245];
    void bridge.invoke("set_window_background", { r, g, b }).catch(() => {
      // Sin ventana todavía (arranque en frío): el color se pone sola.
    });
  }

  function setThemeMode(mode: string) {
    themeMode = mode;
    applyTheme(mode);
  }

  // Hidrata los ajustes desde la caché de localStorage ANTES del primer
  // render. Sin esto, el `applyTheme` del $effect aplicaría el acento por
  // defecto (azul) y saltaría al elegido un instante después, porque
  // `loadAppSettings()` todavía no volvió de la base.
  hydrateFromLocalStorage();

  $effect(() => {
    applyTheme(themeMode);
  });

  $effect(() => {
    document.documentElement.classList.toggle("is-android", isAndroid);
  });

  $effect(() => {
    if (!isAndroid) return;
    // RETRATO SIEMPRE, también en Notas. Antes Notas pedía "any"
    // (SCREEN_ORIENTATION_FULL_SENSOR) para poder ver la tabla de reportes en
    // horizontal, pero eso también giraba la página con la rotación automática
    // del sistema. El modo retrato es el preferido (la boleta de reportes ya
    // está diseñada para vertical), así que se pide "portrait" en todas las
    // vistas. `void` = dependencias explícitas: se re-afirma al inicializar y al
    // cambiar de pestaña, por si algo la dejó en otro modo.
    void activeTab;
    void initialized;
    void bridge.invoke("set_orientation", { orientation: "portrait" }).catch(error => {
      console.error("[Orientation] No se pudo actualizar la orientación:", error);
    });
  });

  function checkMobile() {
    isMobile = window.innerWidth <= 768 || /Android/i.test(navigator.userAgent);
    isAndroid = /Android/i.test(navigator.userAgent);
    // 769–1024px: el CSS pone el sidebar en `position:fixed` (fuera del grid),
    // así que hay que colapsar su columna para que `main-content` no quede
    // desplazado hacia la derecha por el espacio reservado al sidebar.
    isNarrow = !isAndroid && window.innerWidth > 768 && window.innerWidth <= 1024;
  }

  /**
   * El ancho manda, no el sistema: en el rango 769–1024px (ventana de escritorio
   * a media pantalla) `styles/sidebar.css` ya cambia `.app-layout` a columna y le
   * reserva `padding-top: var(--topbar-h)`, que es el hueco de `MobileTopBar`.
   * Mientras la barra se montaba solo con `isMobile`, ese hueco quedaba vacío: se
   * veía una franja superior sin ningún destino. Así que la barra se monta en
   * TODO el rango estrecha, igual que en el teléfono, y el `Sidebar` en modo
   * drawer (con su hamburguesa sin estilos) desaparece de ahí.
   */
  let esBarraSuperior = $derived(isMobile || isNarrow);

  // El aviso de apertura vive en `lib/attendanceAlarm.ts` (formato VIEJO: leía
  // un localStorage donde `colegios` era un array de objetos y el `invoke`
  // esperaba `Vec<i64>`, así que el aviso de apertura estaba muerto).
  function checkAttendanceReminder(s: AppSettings) {
    void avisarPendientesAlAbrir(s).catch(e =>
      console.error("Error al verificar asistencias pendientes:", e)
    );
  }

  function saveSidebarWidth(val: number) {
    sidebarWidth = val;
    localStorage.setItem("sidebar-width", String(val));
  }

  /**
   * Switches the visible tab.
   *
   * There is deliberately no "tab history" here: on Android the back button
   * always returns to the dashboard instead of walking through previously
   * visited pages (that walk ended up closing the app after many presses).
   * Subtabs, modals and drawers keep their own back handlers.
   */
  function setActiveTab(tab: Tab) {
    activeTab = tab;
    visitedTabs.add(tab);
    localStorage.setItem("visited-tabs", JSON.stringify(Array.from(visitedTabs)));
  }

  /**
   * Central navigation. Deliberately accepts `string`, not `Tab`: callers still
   * pass historical names ("reportes", "informe", "cloud"…) that are redirected
   * below — the command palette and the pending-work chips hand over plain
   * strings, so declaring `Tab` would force a cast at every comparison.
   */
  function handleTabChange(tab: string) {
    // Legacy destination: "reportes" opens the unified page on its Reports sub-tab
    if (tab === "reportes") {
      notasSubTabRequest = "reportes";
      setActiveTab("notas");
      if (isMobile || isNarrow) drawerOpen = false;
      return;
    }
    // Legacy destination: "informe" opens the unified page on its Report sub-tab
    if (tab === "informe") {
      asistenciaSubTabRequest = "informe";
      setActiveTab("asistencia");
      if (isMobile || isNarrow) drawerOpen = false;
      return;
    }
    // Evaluaciones ya no es tab: es una sección del rail de Ajustes. Cualquier
    // llamador legado (páginas) que aún pida ese destino aterriza en Ajustes con
    // la sección equivalente. Nube y Cuenta ya no tienen destino: el primero son
    // modales (`abrirNube`), el segundo se eliminó.
    const seccionAjustes = TAB_A_SECCION_AJUSTES[tab];
    if (seccionAjustes) {
      ajustesSeccion = seccionAjustes;
      setActiveTab("ajustes");
      if (isMobile || isNarrow) drawerOpen = false;
      return;
    }
    if (!esTabValida(tab)) {
      // Destino desconocido: no se cambia de pestaña en vez de dejar la app
      // apuntando a una tab inexistente.
      return;
    }
    // Entrada normal a Ajustes (barra lateral): se abre la sección por defecto.
    // Los deep-links llegan por otra vía y conservan la sección pedida.
    if (tab === "ajustes") ajustesSeccion = SECCION_AJUSTES_POR_DEFECTO;
    asistenciaSubTabRequest = null;
    notasSubTabRequest = null;
    setActiveTab(tab);
    if (isMobile || isNarrow) drawerOpen = false;
  }

  async function goBack() {
    if (handleBack()) return;
    if (isBackAuthInProgress()) {
      setBackAuthInProgress(false);
      try { await bridge.invoke("gd_cancel_oauth"); } catch {}
      return;
    }
    if (drawerOpen) {
      closeDrawer();
      return;
    }
    showToast(t("app.sinAtras"), "info");
  }

  /**
   * Android hardware back button (`schooltracker:back`, emitted by
   * `MainActivity.onBackPressed`).
   *
   * Order: open modal/popover -> OAuth in progress -> side drawer ->
   * dashboard -> confirm exit.
   *
   * The dashboard is the app root: from ANY tab, one back press lands there.
   * There is intentionally NO tab history: walking back through every visited
   * page was confusing and ended up closing the app. On the dashboard, the
   * first press only shows a hint and the second one (within two seconds)
   * opens the exit confirmation: the app NEVER closes without an explicit yes.
   */
  async function goBackAndroid() {
    if (handleBack()) return;
    // The exit dialog registers its own back handler (same as Cancel), but if
    // it is not registered yet, back must still never close the app.
    if (salirOpen) {
      cancelarSalida();
      return;
    }
    if (isBackAuthInProgress()) {
      setBackAuthInProgress(false);
      try { await bridge.invoke("gd_cancel_oauth"); } catch {}
      return;
    }
    if (drawerOpen) {
      closeDrawer();
      return;
    }
    if (activeTab !== "dashboard") {
      setActiveTab("dashboard");
      ultimoBackMs = 0;
      return;
    }
    const ahora = Date.now();
    if (ahora - ultimoBackMs < 2000) {
      ultimoBackMs = 0;
      salirOpen = true;
      return;
    }
    ultimoBackMs = ahora;
    showToast(t("app.salirAtras"), "info");
  }

  /** Cancels the exit dialog and resets the double-press window. */
  function cancelarSalida() {
    salirOpen = false;
    ultimoBackMs = 0;
  }

  /** Confirmed exit (Android only: `App.Quit` is a no-op there). */
  async function confirmarSalida() {
    salirOpen = false;
    ultimoBackMs = 0;
    try {
      await bridge.invoke("finish_app");
    } catch (e) {
      console.error("[Back] finish_app falló:", e);
      showToast(t("app.noSePudoSalir"), "error");
    }
  }

  /** Tipos de toast que la app usa. */
  type TipoToast = "success" | "error" | "info" | "warning";

  /**
   * Abre el aviso flotante.
   *
   * `message` vacio NO abre nada: un cartelito sin texto se ve como un bache
   * verde suelto (pasaba con los eventos que llegan envueltos).
   *
   * Un aviso con acción dura más (el usuario tiene que decidir) y cancela el
   * cierre del anterior: sin eso, el timer viejo cerraba el aviso nuevo.
   */
  function showToast(message: string, type: TipoToast | string = "success", accion?: ToastAccion) {
    const texto = String(message ?? "").trim();
    if (!texto) return;
    const t: TipoToast =
      type === "error" || type === "warning" || type === "info" ? type : "success";
    if (toastTimer) clearTimeout(toastTimer);
    toast = { message: texto, type: t, isOpen: true, accion };
    toastTimer = setTimeout(() => { toast = { ...toast, isOpen: false }; }, accion ? 12000 : 3000);
  }

  /** Ejecuta la acción del aviso (hoy solo «abrir carpeta») y lo cierra. */
  function ejecutarAccionToast() {
    const accion = toast.accion;
    toast = { ...toast, isOpen: false };
    if (accion?.ruta) { void bridge.open.path(accion.ruta).catch(() => {}); }
  }

  function toggleDrawer() { drawerOpen = !drawerOpen; }
  function openDrawer() { drawerOpen = true; }
  function closeDrawer() { drawerOpen = false; }
  function openSettingsSection(section: string) {
    ajustesSeccion = section;
    solicitudSeccionAjustes += 1;
    setActiveTab("ajustes");
    if (isMobile || isNarrow) drawerOpen = false;
  }

  function startResize(e: MouseEvent) {
    e.preventDefault();
    isResizing = true;
  }

  function stopResize() {
    isResizing = false;
  }

  function onResize(e: MouseEvent) {
    if (isResizing) {
      const w = e.clientX;
      if (w > 180 && w < 450) saveSidebarWidth(w);
    }
  }

  function applySafeAreas() {
    const windowHeight = window.innerHeight;
    const visualHeight = window.visualViewport?.height || windowHeight;
    const offsetTop = window.visualViewport?.offsetTop || 0;
    const bottomInset = Math.max(0, windowHeight - visualHeight - offsetTop);
    const topInset = Math.max(0, offsetTop);
    document.body.style.setProperty("--system-bottom", `${bottomInset}px`);
    document.body.style.setProperty("--system-top", `${topInset}px`);
  }

  function handleKeyDown(e: KeyboardEvent) {
    if (e.key === 'F5' || (e.ctrlKey && e.key === 'r') || (e.metaKey && e.key === 'r')) {
      e.preventDefault();
      window.location.reload();
    }
    if (e.key === 'F12') {
      e.preventDefault();
    }
    if ((e.ctrlKey || e.metaKey) && (e.key === 'k' || e.key === 'K')) {
      e.preventDefault();
      paletteOpen = true;
    }
    // En desktop, Escape cierra el modal/dialogo superior. Se delega a handleBack(),
    // que recorre la pila de back-handlers registrados por cada modal al abrirse
    // (misma pila que el botón "atrás" de Android). Así SE CIERRA CUALQUIER MODAL
    // de CUALQUIER página, sin importar su clase/markup, siempre que registre su cierre.
    if (e.key === 'Escape' && !isAndroid) {
      handleBack();
    }
  }

  /**
   * Un fallo en cualquier await del arranque dejaba `initialized` en null y la
   * ventana girando en el splash para siempre, sin decir nada. Este catch
   * garantiza que la app entre igual y registre la causa.
   */
  onMount(() => {
    // Enlaces profundos: schooltracker://conectar?key=<schoolKey>&worker=<url>
    //
    // Si la app ya esta inicializada, el enlace solo cambia el namespace de la
    // nube y se sincroniza. Si NO esta inicializada (arranque en frio), el
    // WelcomePage hace el restore desde la nube.
    offDeepLink = registrarDeepLink(({ key, worker }) => {
      void (async () => {
        try {
          const ok = await conectarConKeyManual(
            worker || import.meta.env.VITE_D1_WORKER_URL || "",
            key,
          );
          if (!ok) return;
          if (initialized) {
            await syncService.syncAllSilent(true, "deep-link");
            await bridge.emit("show-toast", {
              message: t("d1m.conectar.activo"),
              type: "success",
            });
          } else {
            window.dispatchEvent(new CustomEvent("schooltracker:deep-link"));
          }
        } catch (e) {
          console.warn("[DeepLink] no se pudo aplicar:", e);
        }
      })();
    });
    // Pantalla siempre encendida mientras la app está abierta (Android:
    // FLAG_KEEP_SCREEN_ON; escritorio: SetThreadExecutionState / systemd-inhibit /
    // caffeinate). Va acá, en la parte síncrona, para que cubra también el
    // WelcomePage y el asistente, no solo la app ya inicializada.
    void bridge.invoke("set_keep_screen_awake", { enabled: true }).catch(error => {
      console.warn("[KeepAwake] No se pudo mantener la pantalla encendida:", error);
    });
    // Busca versiones nuevas en segundo plano (diferido y con throttle; ver
    // `lib/updates.svelte.ts`). En Android no hace nada: actualiza Play.
    initUpdates();
    // El listener se registra acá, en la parte SINCRÓNICA del onMount, y el
    // cleanup se devuelve como retorno. Antes se deregistraba desde dentro de
    // `iniciar()` con `onDestroy(...)`, lo cual solo funcionaba por casualidad:
    // mientras no hubiera un `await` antes, el cuerpo síncrono de `iniciar()`
    // aún corre dentro del ciclo de vida del componente. Al primer `await`
    // se habría lanzado `lifecycle_outside_component`.
    window.addEventListener('keydown', handleKeyDown);
    void iniciar();
    return () => window.removeEventListener('keydown', handleKeyDown);
  });

  async function iniciar() {
   try {
    checkMobile();

    // Back button Android: enruta el back al JS (AppPlugin no cierra la app).
    // Solo en Android: plugin:app|register_listener solo existe en la plataforma móvil.
    if (isAndroid) {
      try {
        const backListener = await bridge.app.onBackButton(() => { goBack(); });
        unlisten.push(() => backListener());
      } catch (e) {
        console.error('Error al registrar onBackButtonPress:', e);
      }

      // Back REAL de Android: `MainActivity.onBackPressed` lo emite por el
      // puente (el `onBackButton` de arriba es un no-op en Wails v3). Sin esto
      // el botón cerraba la app en vez de volver entre páginas.
      try {
        const offBack = await bridge.on("schooltracker:back", () => { void goBackAndroid(); });
        unlisten.push(offBack);
      } catch (e) {
        console.error('Error al registrar el back nativo:', e);
      }
    }

    // Check if app has been initialized (welcomed).
    //
    // La PISTA local (`lib/appInitHint.ts`) ya dejó pintar el Dashboard en el
    // primer render; acá la base lo CONFIRMA. Si la base dice que la app NO
    // está inicializada (instalación nueva o base reiniciada), se cae al
    // Welcome y se borra la pista para el próximo arranque.
    let init = false;
    let initOk = true;
    try {
      init = await bridge.invoke('is_app_initialized');
    } catch (e) {
      initOk = false;
      console.error('[Init] is_app_initialized falló', e);
    }
    if (init) {
      marcarInitCompletada();
      // Sin pista previa (arranque en frío) todavía no se había pintado nada.
      if (initialized !== true) initialized = true;
    } else if (initOk) {
      limpiarPistaInit();
      initialized = false;
    }
    // Si la consulta a la base falló se sigue la PISTA (la app quedó
    // configurada en la sesión anterior): meterla en el Welcome sin motivo
    // sería peor que arrancar con el Dashboard.
    const configurada = init || (!initOk && initialized === true);

    if (configurada) {
      // The app always starts on the dashboard, on desktop and Android.
      // The previously active tab is deliberately NOT restored: reopening the
      // app used to land on whatever page was left open, which made the app
      // feel rootless. The legacy key is removed so old installs are cleaned.
      activeTab = "dashboard";
      localStorage.removeItem("active-tab");
      const w = localStorage.getItem("sidebar-width");
      if (w) sidebarWidth = parseInt(w);
      const visits = localStorage.getItem("visited-tabs");
      if (visits) {
        try {
          const parsed = JSON.parse(visits) as string[];
          // Migración de visited-tabs históricos: sub-tabs fusionados y
          // Globales→Configuración. Se RECONSTRUYE el Set partiendo de los
          // valores migrados + los por defecto, en vez de filtrar `parsed` pelado
          // (eso descartaba las migraciones y podía dejar el Set vacío).
          const LegacyTabMapeo: Record<string, Tab> = {
            "informe": "asistencia",
            "reportes": "notas",
            "globales": "ajustes",
            "cloud": "ajustes",
            "account": "ajustes",
            "evaluaciones": "ajustes",
          };
          const migrados = new Set<Tab>(DEFAULT_TABS);
          for (const t of parsed) {
            if (typeof t !== "string") continue;
            const destino = LegacyTabMapeo[t] ?? (t as Tab);
            if (DEFAULT_TABS.includes(destino as Tab)) migrados.add(destino as Tab);
          }
          visitedTabs = migrados;
          localStorage.setItem("visited-tabs", JSON.stringify(Array.from(visitedTabs)));
        } catch (e) {
          console.warn("[Init] visited-tabs ilegibles, se usan los valores por defecto:", e);
        }
      }
      // Si la tab activa quedó sin bloque renderizable, se cae a dashboard.
      if (!DEFAULT_TABS.includes(activeTab)) activeTab = "dashboard";
      const savedMode = localStorage.getItem("app-theme") || "sistema";
      themeMode = savedMode;
      applyTheme(savedMode);
      // Cargar configuraciones syncronizables y aplicar tema desde la tabla
      loadAppSettings().then(s => {
        if (s.theme && s.theme !== savedMode) {
          themeMode = s.theme;
        }
        applyTheme(themeMode);
        applyAccentColor(s.accentColor || DEFAULT_ACCENT);
        applyUiOpacity(s.uiOpacity ?? DEFAULT_UI_OPACITY);
        aplicarColoresSexo(s);
        // ANDROID: re-armar la alarma de asistencia leyendo la BD. Antes la
        // alarma SOLO se armaba al pulsar "Guardar", así que al reabrir la app
        // la alarma nativa podía quedar desfasada (o muerta). Es idempotente
        // (AlarmManager FLAG_UPDATE_CURRENT) y NO debe bloquear el arranque.
        if (isAndroid) {
          void aplicarAlarmaAsistencia(s).catch(e =>
            console.warn("[Notif] No se pudo rearmar la alarma al arrancar:", e)
          );
          void checkAttendanceReminder(s);
        }
      });
      const unsubSettings = onAppSettingsChange(s => {
        if (s.theme && s.theme !== themeMode) {
          themeMode = s.theme;
        }
        applyTheme(themeMode);
        applyAccentColor(s.accentColor || DEFAULT_ACCENT);
        applyUiOpacity(s.uiOpacity ?? DEFAULT_UI_OPACITY);
        aplicarColoresSexo(s);
      });
      unlisten.push(unsubSettings);

      // Listen for system theme changes
      const mediaQuery = window.matchMedia("(prefers-color-scheme: dark)");
      const systemHandler = () => {
        if (themeMode === "sistema") {
          applyTheme("sistema");
        }
      };
      mediaQuery.addEventListener("change", systemHandler);
      unlisten.push(() => mediaQuery.removeEventListener("change", systemHandler));

      // Safe areas
      if (isMobile) {
        applySafeAreas();
        if (window.visualViewport) {
          window.visualViewport.addEventListener("resize", applySafeAreas);
          window.addEventListener("resize", applySafeAreas);
        }
      }

      // Window resize for mobile detection
      window.addEventListener("resize", checkMobile);
      window.addEventListener("mousemove", onResize);
      window.addEventListener("mouseup", stopResize);

      // Toast listener.
      //
      // El payload llega de DOS fuentes con dos formas distintas: el bus local
      // (plano: {message, type}) y el eco de Wails (envuelto: {payload: {...}}).
      // Antes se leia `payload.message` a pelo y el eco arriving tarde BORRABA
      // el texto: el toast quedaba como un cartelito verde vacio. Por eso se
      // normaliza y, si no hay mensaje, no se abre nada.
      bridge.on("show-toast", (raw: any) => {
        let p: any = raw;
        if (p && typeof p === "object" && "payload" in p) p = p.payload;
        if (typeof p === "string") p = { message: p };
        if (!p || typeof p !== "object") return;
        const message = p.message ?? p.text ?? p.msg ?? "";
        if (!String(message).trim()) return;
        const acc: any = p.accion;
        const accion: ToastAccion | undefined =
          acc && typeof acc === "object" && acc.label && acc.ruta
            ? { label: String(acc.label), ruta: String(acc.ruta) }
            : undefined;
        showToast(String(message), String(p.type ?? p.kind ?? "info"), accion);
      }).then(u => unlisten.push(u));

      // Deep-link: cualquier página pide abrir una sección de Configuración.
      bridge.on("open-ajustes", (payload: any) => {
        const seccion = payload?.section;
        if (!seccion) return;
        ajustesSeccion = seccion;
        setActiveTab("ajustes");
        if (isMobile) drawerOpen = false;
      }).then(u => unlisten.push(u));

      // Sincronización automática SOLO con Cloudflare D1 (si está configurado).
      // Google Drive: automatic backup (push) every N minutes + manual from the Drive panel.
      driveSyncService.ensureAutoBackup();
      // Scheduler híbrido de Drive (timer inteligente + triggers pasivos + cuenta).
      driveAutoBackup.start();

      // Recuperar la sesion de Drive antes de que la UI la evalúe. El estado
      // "conectado" se deriva de `accessToken`, que expira cada ~1 h; si
      // expiró mientras la app estaba cerrada, sin esto la app arrancaba
      // Mostrándose desconectada hasta el primer respaldo (o para siempre si
      // el refreshToken se perdió). Es idempotente y barato si ya está vigente.
      ensureDriveSession().catch(() => {});
      // Orden importa: primero el email (de él depende el nombre del archivo de
      // Drive) y después el token. Si el email falta, accountTag() cae a
      // "default" y la app subiría un respaldo NUEVO en cada guardado.
      ensureDriveAccountEmail().catch(() => {});

      // Pull bilateral pasivo: traer cambios de otros dispositivos sin esperar
      // al timer ni generar un cambio local.
      const d1TrySync = async (source: string = 'manual') => {
        try {
          const ok = await isD1Configured();
          console.debug(`[D1Debug] sync disparado (${source}) · config=${ok}`);
          if (!ok) { stopWsSync(); return; }
          // Revivir el timer periódico si hubiera muerto (idempotente)
          syncService.ensurePeriodicSync();
          await ensureWsSync();
          await syncService.syncAllSilent(true, 'startup');
        } catch (e) {
          console.error('[D1Debug] error en sync disparado:', e);
        }
      };
      // ARRANQUE: sync inicial + conexión al hub WebSocket de una sola vez.
      // Los siguientes syncs pasivos (foreground/online) los gestiona el
      // servicio WebSocket, que ya registra sus propios listeners globales.
      void d1TrySync('startup');

      bridge.invoke("seed_defaults_now");
    }

    // Listen for welcome complete event (from WelcomePage)
    const welcomeListener = bridge.on('welcome-complete', async () => {
      initialized = true;
      // La app quedó configurada: se guarda la pista para que el próximo
      // arranque entre DIRECTO al Dashboard (sin esperar a la base).
      marcarInitCompletada();
      driveSyncService.ensureAutoBackup();
      if (await isD1Configured()) {
        syncService.syncAllSilent(true, 'welcome-complete');
        syncService.ensurePeriodicSync();
      }
    });
    welcomeListener.then(u => unlisten.push(u));
   } catch (e) {
    // Sin esto la ventana queda en el splash para siempre: un `await` que
    // rechaza deja `initialized` en null y nadie ve la causa.
    console.error('[App] error fatal en el arranque', e);
    initialized = true;
   }
  }

  onDestroy(() => {
    offDeepLink?.();
    unlisten.forEach(u => u());
    window.removeEventListener("resize", checkMobile);
    window.removeEventListener("mousemove", onResize);
    window.removeEventListener("mouseup", stopResize);
    if (window.visualViewport) {
      window.visualViewport.removeEventListener("resize", applySafeAreas);
      window.removeEventListener("resize", applySafeAreas);
    }
    driveAutoBackup.stop();
    // Libera el inhibidor de pantalla (útil en escritorio; en Android la ventana
    // lo libera sola al cerrarse). No se espera: la app puede estar saliendo.
    void bridge.invoke("set_keep_screen_awake", { enabled: false }).catch(() => {});
  });
</script>

{#if initialized === null}
<!--
  Splash de arranque. Solo aparece en el PRIMER arranque (instalación nueva,
  sin la pista local) o si la base tarda en abrir: con la pista, la app entra
  directo al Dashboard y esta pantalla no llega a verse.
-->
<div class="app-loading-screen">
  <div class="app-loading-card">
    <img class="app-loading-logo" src={appIcon} alt="" aria-hidden="true" />
    <div class="loader-spinner"></div>
  </div>
</div>
{:else if initialized}
<div
  class="app-layout"
  style="grid-template-columns: {isMobile || isNarrow ? '0px 0px 1fr' : sidebarWidth + 'px 4px 1fr'}; padding-bottom: {isMobile ? 'env(safe-area-inset-bottom, 0px)' : '0'};"
>
  {#if esBarraSuperior}
    <!--
      Barra superior de navegación. En Android conserva las cuatro páginas de
      uso frecuente y el perfil; Configuración y Drive se abren desde el drawer
      lateral. Las ventanas estrechas de escritorio conservan su navegación.

      Se monta también en el escritorio estrecho (769–1024px), no solo en el
      teléfono: el CSS ya reservó el hueco de la barra (ver `esBarraSuperior`).

      El sidebar de escritorio no se renderiza en este rango; Android usa el
      componente de drawer dedicado, abierto por gesto desde el borde izquierdo.
    -->
    <MobileTopBar
      {activeTab}
      {d1Status}
      {isAndroid}
      onOpenAdminAccounts={() => openSettingsSection("admin-accounts")}
      onTabChange={handleTabChange}
    />
    {#if isAndroid}
      <AndroidNavigationDrawer
        abierto={drawerOpen}
        {activeTab}
        currentSection={ajustesSeccion}
        onAbrir={openDrawer}
        onCerrar={closeDrawer}
        onOpenSettingsSection={openSettingsSection}
      />
    {/if}
  {:else}
    <Sidebar
      {activeTab}
      {drawerOpen}
      isMobile={isMobile || isNarrow}
      onTabChange={handleTabChange}
      toggleDrawer={toggleDrawer}
      onDrawerClose={closeDrawer}
    />
  {/if}

    <div
      class="resizer {isResizing ? 'resizing' : ''}"
      style="display: {isNarrow ? 'none' : ''}"
      onmousedown={startResize}
    ></div>

  <AppTabContent
    {activeTab}
    {visitedTabs}
    {handleTabChange}
    {asistenciaSubTabRequest}
    {notasSubTabRequest}
    {ajustesSeccion}
    {solicitudSeccionAjustes}
    android={isAndroid}
    {esBarraSuperior}
    {themeMode}
    {setThemeMode}
  />

  {#if toast.isOpen}
    <div use:portalToBody class="toast-notification {toast.type}" role="status" aria-live="polite">
      <span class="toast-ico" aria-hidden="true">{@html TOAST_ICON[toast.type] ?? TOAST_ICON.info}</span>
      <span class="toast-msg">{toast.message}</span>
      {#if toast.accion}
        <button type="button" class="toast-accion" onclick={ejecutarAccionToast}>{toast.accion.label}</button>
      {/if}
    </div>
  {/if}

  <!-- Aviso de versión nueva + modal de novedades (estado en lib/updates). -->
  <UpdatePrompt />

  {#if initialized && isAndroid && appLock.locked}
    <LockScreen />
  {/if}
  {#if initialized && isAndroid && touchShield.active}
    <TouchShield />
  {/if}
</div>

<!--
  Exit confirmation (Android): mounted OUTSIDE `.app-layout` so no ancestor with
  `backdrop-filter` turns it into a fixed-position containing block.
-->
<ConfirmDialog
  isOpen={salirOpen}
  title={t('app.salirTitulo')}
  message={t('app.salirMensaje')}
  confirmText={t('app.salirConfirmar')}
  cancelText={t('comun.cancelar')}
  variant="warning"
  onConfirm={() => { void confirmarSalida(); }}
  onCancel={cancelarSalida}
/>

<CommandPalette
  open={paletteOpen}
  onClose={() => (paletteOpen = false)}
  onNavigate={(tab) => { handleTabChange(tab); }}
/>

<!--
  Cloud panels (Cloudflare D1 + Drive), mounted ONCE for the whole app.

  They are opened with `openCloudPanel('d1' | 'drive')` from anywhere: the
  sidebar cards, the Android header chips, any future page. Mounting them here
  (instead of inside the component that triggers them) is what keeps a single
  source of truth for the Drive session and the D1 sync state; each panel renders
  nothing until it is actually open.
-->
<ModalNubeD1 />
<ModalNubeDrive />
{:else}
  <WelcomePage />
{/if}
