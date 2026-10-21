<script lang="ts">
  /**
   * NotificacionesPage — modulo de "Notif. Asistencia" (solo Android).
   *
   * Extraido de AjustesPage.svelte para que la pagina no dependa de el: aqui viven
   * TODO su estado, sus funciones y sus estilos (`.notif-*`). AjustesPage solo la
   * monta cuando `activeTab === "notificaciones"`.
   *
   * Como funciona: por cada colegio se define una ventana horaria `[inicio, fin]` y
   * cada cuanto repetir (AlarmManager nativo). La config vive en la tabla
   * `app_settings` de la BD (sincronizada con D1), en su PROPIA fila
   * (`key = 'attendance'`) y se manda al calendario de Android con
   * `schedule_attendance_alarm`.
   *
   * ⚠️ Se lee de la BD (`loadAppSettings`), NO del localStorage: el localStorage
   * del WebView puede perderse y era la causa de que las alertas "se
   * desactivaran solas" al reabrir la app. La BD es la fuente de verdad;
   * `appSettings.ts` mantiene el espejo localStorage solo como caché.
   *
   * Estética: macOS. Los `<select>` nativos se reemplazaron por `SelectMac` /
   * `FilterSelect` (en Android el popup del sistema dispara un `click`
   * sintético que cierra los modales), los interruptores son switches estilo
   * macOS y los iconos son SVG inline (nunca emoji).
   */
  import { bridge } from "../../lib/bridge";
  import { getLocalDateISOString } from "../../lib/dateUtils";
  import { loadAppSettings, saveAttendanceSettings, getAppSettings } from "../../lib/appSettings";
  import { aplicarAlarmaAsistencia, configDesdeSettings } from "../../lib/attendanceAlarm";
  import { onMount } from "svelte";
  import { t } from "../../lib/i18n.svelte";
  import SelectMac from "../SelectMac.svelte";
  import FilterSelect from "../FilterSelect.svelte";

  interface ColegioItem { id: number; nombre: string; }

  const INTERVALOS = [15, 30, 45, 60, 90, 120];
  // Caché localStorage que mantiene `appSettings.ts` (fallback si la BD falla).
  const STORAGE_KEY_FALLBACK = "stp_attendance_notif_settings";
  // Orden = indice de `Date.getDay()` (0 = domingo). Debe coincidir con las
  // columnas de `colegio_dias_asistencia`.
  const DIAS = ["domingo", "lunes", "martes", "miercoles", "jueves", "viernes", "sabado"];
  const CFG_POR_DEFECTO: Omit<NotifColegioCfg, "activo"> = { inicio: "07:00", fin: "12:00", intervaloMin: 45 };

  interface NotifColegioCfg { activo: boolean; inicio: string; fin: string; intervaloMin: number; }

  let colegios = $state<ColegioItem[]>([]);
  let enabled = $state(false);
  let cfg = $state<Record<number, NotifColegioCfg>>({});
  let saving = $state(false);
  let testing = $state(false);
  let silencedToday = $state(false);
  let dismissing = $state(false);
  // String porque `bind:value` en un <select> entrega texto; el comando Rust
  // espera i64, por eso `testNotif` convierte con Number().
  let testColegio = $state<string>("");
  // La config se lee UNA vez al montar. Antes se releia en cada render (el efecto
  // se auto-invalidaba) y pisaba la hora/intervalo recien elegidos.
  let cargada = $state(false);

  // Opciones del selector de intervalo (datos fijos de la app).
  const opcionesIntervalo = INTERVALOS.map(m => ({ id: m, nombre: `${m} min` }));
  // Opciones del selector de colegio de prueba (catálogo cargado por bridge).
  const opcionesColegio = $derived(colegios.map(c => ({ id: c.id, nombre: c.nombre })));

  // ── Sonido de la alarma (solo Android) ──────────────────────────────
  interface RingtoneState { ok: boolean; uri: string; label: string; canalExiste?: boolean; }
  // Label vacio a proposito: lo reemplaza el nativo (cargarRingtone) o, si no
  // llega, el fallback con t() en el template. Inicializarlo aqui con t()
  // lo dejaria congelado en el idioma del arranque.
  let ringtone = $state<RingtoneState>({ ok: true, uri: "", label: "" });
  let abriendoSonido = $state(false);

  const isAndroid = /Android/i.test(navigator.userAgent);

  async function cargarRingtone() {
    if (!isAndroid) return;
    try {
      const raw = await bridge.invoke<string>("attendance_get_ringtone");
      ringtone = JSON.parse(raw);
    } catch (e) {
      console.warn("[Notif] No se pudo leer el sonido:", e);
    }
  }

  /**
   * Lanza el selector nativo. El resultado NO vuelve por el `invoke`: Kotlin
   * emite el evento `android-ringtone-result` al WebView, porque el picker es
   * asíncrono y la WebView puede recargarse mientras el usuario está en él.
   */
  async function elegirSonido(tipo: "sistema" | "archivo") {
    if (abriendoSonido) return;
    abriendoSonido = true;
    try {
      await bridge.invoke("attendance_pick_ringtone", { tipo });
    } catch (e) {
      abriendoSonido = false;
      console.error("[Notif] No se pudo abrir el selector:", e);
      await bridge.emit("show-toast", { message: t("notif.toast.sinSelector"), type: "error" });
    }
    // `abriendoSonido` se baja recién en el evento o al volver a la app, por si
    // el usuario cancela el picker (en ese caso no llega ningún evento).
  }

  async function resetSonido() {
    try {
      await bridge.invoke("attendance_reset_ringtone");
      await cargarRingtone();
    } catch (e) {
      console.error("[Notif] No se pudo restablecer el sonido:", e);
    }
  }

  onMount(() => {
    void cargarRingtone();
    // El evento se escucha en `window` y no por `listen` de Tauri a propósito:
    // Kotlin lo inyecta con `CustomEvent`, que sobrevive aunque el objeto global
    // `__TAURI__` no esté disponible en la WebView (mismo motivo que
    // `google-native-auth-result`).
    const onResultado = (ev: Event) => {
      const detail = (ev as CustomEvent).detail as RingtoneState | undefined;
      abriendoSonido = false;
      if (!detail) return;
      if (detail.ok) {
        ringtone = detail;
        void bridge.emit("show-toast", {
          message: detail.uri ? t("notif.toast.sonido", { label: detail.label }) : t("notif.sonidoDefecto"),
          type: "success",
        });
      }
    };
    window.addEventListener("android-ringtone-result", onResultado);
    // Al volver a la app: si el usuario canceló el picker no llega evento, así
    // que el botón quedaría trabado en "abriendo..." para siempre.
    const onVisible = () => { if (document.visibilityState === "visible") abriendoSonido = false; };
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      window.removeEventListener("android-ringtone-result", onResultado);
      document.removeEventListener("visibilitychange", onVisible);
    };
  });

  function cfgDe(id: number): NotifColegioCfg {
    return cfg[id] ?? { activo: false, ...CFG_POR_DEFECTO };
  }
  function setCfg(id: number, patch: Partial<NotifColegioCfg>) {
    cfg = { ...cfg, [id]: { ...cfgDe(id), ...patch } };
  }
  function toggleColegio(id: number) {
    setCfg(id, { activo: !cfgDe(id).activo });
  }

  async function loadSettings() {
    // Fuente de verdad: la tabla `app_settings` (BD sincronizada). Se releer de
    // la BD al montar para no depender de que el `loadAppSettings` del arranque
    // ya terminara. El fallback localStorage se mantiene para bases donde la
    // config nunca llegó a la BD.
    try {
      const s = await loadAppSettings();
      const dbTieneCfg = Object.keys(s.notifCfg || {}).length > 0;
      if (s.notifEnabled || dbTieneCfg) {
        enabled = !!s.notifEnabled;
        const map: Record<number, NotifColegioCfg> = {};
        for (const [id, c] of Object.entries(s.notifCfg || {})) {
          map[Number(id)] = {
            activo: !!c.activo,
            inicio: c.inicio || CFG_POR_DEFECTO.inicio,
            fin: c.fin || CFG_POR_DEFECTO.fin,
            intervaloMin: Number(c.intervaloMin) || CFG_POR_DEFECTO.intervaloMin,
          };
        }
        if (Object.keys(map).length > 0) cfg = map;
        return;
      }
    } catch (e) {
      console.warn("[Notif] No se pudo leer la config de la BD:", e);
    }
    // Respaldo: caché localStorage (formato { enabled, colegios[] }).
    try {
      const stored = localStorage.getItem(STORAGE_KEY_FALLBACK);
      if (!stored) return;
      const s = JSON.parse(stored);
      enabled = !!s.enabled;
      const map: Record<number, NotifColegioCfg> = {};
      for (const c of Array.isArray(s.colegios) ? s.colegios : []) {
        if (typeof c === "object" && c != null && c.id != null) {
          map[Number(c.id)] = {
            activo: true,
            inicio: c.inicio || CFG_POR_DEFECTO.inicio,
            fin: c.fin || CFG_POR_DEFECTO.fin,
            intervaloMin: Number(c.intervaloMin) || CFG_POR_DEFECTO.intervaloMin,
          };
        }
      }
      if (Object.keys(map).length > 0) cfg = map;
    } catch (e) {
      console.error("[Notif] Error cargando config:", e);
    }
  }

  async function loadCatalogs() {
    try {
      colegios = await bridge.invoke<ColegioItem[]>("get_colegios");
      await elegirColegioDePrueba();
    } catch (e) {
      console.error("[Notif] Error cargando colegios:", e);
    }
  }

  /** ¿Este colegio tiene HOY marcado como día de asistencia? */
  async function laborableHoy(colegioId: number): Promise<boolean> {
    try {
      const dias = await bridge.invoke<Record<string, boolean>>("get_colegio_dias_asistencia", { colegioId });
      // Sin fila en la tabla se asume que labora (mismo criterio que el backend:
      // `COALESCE(columna, 1) = 1`).
      return dias?.[DIAS[dayOfWeek()]] !== false;
    } catch {
      return true;
    }
  }

  function dayOfWeek(): number {
    return new Date(getLocalDateISOString() + "T12:00:00").getDay();
  }

  /**
   * El select de prueba SIEMPRE debe mostrar un colegio, para que "Probar real"
   * sea usable sin tocarlo. Se prefiere uno que tenga hoy como día hábil (si no,
   * la prueba siempre respondería "hoy NO es día hábil"); entre los que sirvan
   * gana el primero por orden alfabético. Sin config, el primero alfabético.
   */
  async function elegirColegioDePrueba() {
    if (colegios.length === 0) { testColegio = ""; return; }
    // Si el usuario ya eligió uno válido, no se le cambia debajo.
    if (testColegio && colegios.some(c => String(c.id) === testColegio)) return;

    // Orden alfabético estable por nombre (locale para acentos/ñ).
    const ordenados = [...colegios].sort((a, b) => a.nombre.localeCompare(b.nombre, "es"));
    const resultados = await Promise.all(
      ordenados.map(async c => ({ c, ok: await laborableHoy(c.id) }))
    );
    const elegido = resultados.find(r => r.ok)?.c ?? ordenados[0];
    if (!elegido) { testColegio = ""; return; }
    testColegio = String(elegido.id);
  }

  async function refreshSilenced() {
    try {
      silencedToday = await bridge.invoke<boolean>("get_attendance_silenced_today");
    } catch {
      silencedToday = false;
    }
  }

  /**
   * Persiste la config y programa la alarma. Son dos pasos separados a proposito:
   * si la alarma falla, lo guardado NO se revierte, y el toast lo dice claro para
   * no invitar a pulsar Guardar en bucle sin efecto.
   */
  async function save() {
    saving = true;
    try {
      // Fila DEDICADA (`app_settings.key = 'attendance'`): un cambio de tema o
      // color en otro equipo reescribe `main` y ya no puede pisar esta config.
      await saveAttendanceSettings(enabled, cfg);
      // `saveAttendanceSettings` ya refrescó el espejo localStorage con el
      // criterio "enabled solo si hay colegios activos"; NO reescribirlo aquí.
      const config = configDesdeSettings(getAppSettings());

      if (!config.enabled) {
        await aplicarAlarmaAsistencia(getAppSettings());
        await bridge.emit("show-toast", { message: t("notif.toast.desactivadas"), type: "info" });
        return;
      }

      const detalle = config.colegios.map(c => {
        const nombre = colegios.find(x => x.id === c.id)?.nombre || `#${c.id}`;
        return `${nombre} ${c.inicio}-${c.fin}/${c.intervaloMin}m`;
      });
      try {
        await aplicarAlarmaAsistencia(getAppSettings());
        await bridge.emit("show-toast", { message: t("notif.toast.guardado", { detalle: detalle.join(", ") }), type: "success" });
      } catch (alarmErr) {
        console.error("[Notif] Error programando alarma:", alarmErr);
        const msg = alarmErr instanceof Error ? alarmErr.message : alarmErr;
        await bridge.emit("show-toast", { message: t("notif.toast.guardadoSinAlarma", { msg: String(msg) }), type: "warning" });
      }
    } catch (error) {
      console.error("[Notif] Error guardando:", error);
      await bridge.emit("show-toast", { message: t("notif.toast.errorGuardar", { error: String(error) }), type: "error" });
    } finally {
      saving = false;
    }
  }

  /** Dispara una notificacion real con los grados pendientes de HOY. */
  async function test() {
    // `testColegio` ya viene elegido por `elegirColegioDePrueba`; el `||` solo
    // cubre el caso sin colegios configurados.
    const cid = Number(testColegio) || colegios[0]?.id;
    if (!cid) { await bridge.emit("show-toast", { message: t("notif.toast.sinColegiosPrueba"), type: "warning" }); return; }
    testing = true;
    try {
      const fecha = getLocalDateISOString();
      const pendientes = await bridge.invoke<Array<{ grado: string; seccion: string }>>(
        "get_grados_secciones_sin_asistencia_hoy", { colegioId: cid, fecha }
      );
      const nombre = colegios.find(c => c.id === cid)?.nombre || "";
      if (!pendientes || pendientes.length === 0) {
        // Distinguir motivo: dia no habil vs todo registrado.
        let motivo = t("notif.motivo.todoRegistrado");
        try {
          const dias = await bridge.invoke<Record<string, boolean>>("get_colegio_dias_asistencia", { colegioId: cid });
          if (dias && dias[DIAS[dayOfWeek()]] === false) motivo = t("notif.motivo.noHabil");
        } catch { /* la tabla puede no existir: se deja el motivo por defecto */ }
        await bridge.emit("show-toast", { message: t("notif.toast.sinPendientes", { motivo }), type: "info" });
        return;
      }
      const lista = pendientes.slice(0, 5).map(p => `${p.grado} ${p.seccion}`).join(", ");
      const resto = pendientes.length > 5 ? t("notif.yMas", { n: pendientes.length - 5 }) : "";
      await bridge.invoke("notify_attendance_reminder", {
        title: t("notif.alarm.titulo"),
        body: t("notif.alarm.cuerpo", { nombre, lista, resto }),
      });
      await bridge.emit("show-toast", { message: t("notif.toast.enviada", { n: pendientes.length }), type: "success" });
    } catch (error) {
      console.error("[Notif] Error en la prueba:", error);
      await bridge.emit("show-toast", { message: t("notif.toast.error", { error: String(error) }), type: "error" });
    } finally {
      testing = false;
    }
  }

  async function dismissToday() {
    dismissing = true;
    try {
      await bridge.invoke("dismiss_attendance_today");
      silencedToday = true;
      await bridge.emit("show-toast", { message: t("notif.silenciadoHoy"), type: "success" });
    } catch (error) {
      await bridge.emit("show-toast", { message: t("notif.toast.error", { error: String(error) }), type: "error" });
    } finally {
      dismissing = false;
    }
  }

  async function reactivateToday() {
    try {
      await bridge.invoke("set_attendance_silenced_today", { silenced: false });
      silencedToday = false;
      await bridge.emit("show-toast", { message: t("notif.toast.reactivados"), type: "success" });
    } catch (error) {
      await bridge.emit("show-toast", { message: t("notif.toast.error", { error: String(error) }), type: "error" });
    }
  }

  $effect(() => {
    if (cargada) return;
    cargada = true;
    loadSettings();
    loadCatalogs();
    refreshSilenced();
  });
</script>

<div class="notif-page">
  <!-- Header glass con toggle global -->
  <div class="notif-hero">
    <div class="notif-hero-icon" aria-hidden="true">
      <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
        <path d="M18 8a6 6 0 1 0-12 0c0 7-3 9-3 9h18s-3-2-3-9" />
        <path d="M13.7 21a2 2 0 0 1-3.4 0" />
      </svg>
    </div>
    <div class="notif-hero-text">
      <h3>{t('notif.titulo')}</h3>
      <p>{t('notif.desc')}</p>
    </div>
    <button
      type="button"
      class="mac-switch"
      class:on={enabled}
      role="switch"
      aria-checked={enabled}
      aria-label={t('notif.titulo')}
      onclick={() => (enabled = !enabled)}
    >
      <span class="mac-knob"></span>
    </button>
  </div>

  {#if enabled}
    <!-- Cards por colegio -->
    <div class="notif-lista">
      {#each colegios as c (c.id)}
        {@const c0 = cfgDe(c.id)}
        <div class="notif-colegio-card" class:activa={c0.activo}>
          <button type="button" class="notif-colegio-head" onclick={() => toggleColegio(c.id)}>
            <span class="mac-switch mac-switch-sm" class:on={c0.activo} aria-hidden="true">
              <span class="mac-knob"></span>
            </span>
            <span class="notif-colegio-nombre">{c.nombre}</span>
            {#if c0.activo}
              <svg class="notif-chev" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="M4 6.5 8 10.5 12 6.5" />
              </svg>
            {/if}
          </button>
          {#if c0.activo}
            <div class="notif-colegio-body">
              <div class="notif-campo">
                <label for={`notif-inicio-${c.id}`}>{t('notif.desde')}</label>
                <input id={`notif-inicio-${c.id}`} type="time" value={c0.inicio} onchange={(e) => setCfg(c.id, { inicio: e.currentTarget.value })} />
              </div>
              <div class="notif-campo">
                <label for={`notif-fin-${c.id}`}>{t('notif.hasta')}</label>
                <input id={`notif-fin-${c.id}`} type="time" value={c0.fin} onchange={(e) => setCfg(c.id, { fin: e.currentTarget.value })} />
              </div>
              <div class="notif-campo notif-campo-ancho">
                <span class="notif-label">{t('notif.repetirCada')}</span>
                <SelectMac
                  label=""
                  value={String(c0.intervaloMin)}
                  options={opcionesIntervalo}
                  onchange={(v) => setCfg(c.id, { intervaloMin: Number(v) })}
                />
              </div>
            </div>
            <div class="notif-resumen">{t('notif.resumen', { inicio: c0.inicio, fin: c0.fin, intervalo: c0.intervaloMin })}</div>
          {/if}
        </div>
      {:else}
        <div class="notif-empty">
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M9 11.5 11 13.5 15.5 9" />
            <path d="M20 12a8 8 0 1 1-3.2-6.4" />
            <path d="M20 4v5h-5" />
          </svg>
          <span>{t('notif.sinColegios')}</span>
        </div>
      {/each}
      {#if Object.values(cfg).filter(c => c.activo).length === 0 && colegios.length > 0}
        <div class="notif-empty">
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M9 11.5 11 13.5 15.5 9" />
            <path d="M20 12a8 8 0 1 1-3.2-6.4" />
            <path d="M20 4v5h-5" />
          </svg>
          <span>{t('notif.tocaColegio')}</span>
        </div>
      {/if}
    </div>

    <!-- Acciones -->
    <div class="notif-bloque">
      <span class="notif-label">{t('notif.colegioPrueba')}</span>
      {#if colegios.length === 0}
        <div class="notif-vacio-select">{t('notif.sinColegiosCfg')}</div>
      {:else}
        <FilterSelect
          value={testColegio}
          onChange={(v) => (testColegio = String(v))}
          options={opcionesColegio}
        />
      {/if}
    </div>
    <div class="notif-acciones">
      <button class="notif-btn-primary" onclick={save} disabled={saving}>
        {saving ? t('notif.guardando') : t('notif.btn.guardar')}
      </button>
      <button class="notif-btn-ghost" onclick={test} disabled={testing || colegios.length === 0}>
        {testing ? t('notif.probando') : t('notif.btn.probar')}
      </button>
    </div>

    <!-- Sonido de la alarma (solo Android) -->
    {#if isAndroid}
      <div class="notif-bloque">
        <span class="notif-label">{t('notif.sonido')}</span>
        <div class="notif-sonido-actual">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <path d="M11 5 6 9H2v6h4l5 4V5z" />
            <path d="M15.5 8.5a5 5 0 0 1 0 7" />
          </svg>
          <span class="notif-sonido-nombre">{ringtone.label || t('notif.sonidoDefecto')}</span>
        </div>
        <div class="notif-sonido-btns">
          <button class="notif-btn-ghost" onclick={() => elegirSonido("sistema")}
            disabled={abriendoSonido}>
            {abriendoSonido ? t('notif.abriendo') : t('notif.delSistema')}
          </button>
          <button class="notif-btn-ghost" onclick={() => elegirSonido("archivo")}
            disabled={abriendoSonido}>
            {t('notif.archivo')}
          </button>
          {#if ringtone.uri}
            <button class="notif-btn-ghost" onclick={resetSonido}>{t('notif.default')}</button>
          {/if}
        </div>
        <p class="notif-nota-chica">{t('notif.sonidoNota')}</p>
      </div>
    {/if}

    <!-- Silenciar hoy -->
    {#if silencedToday}
      <div class="notif-banner-ok">
        <span class="notif-banner-texto">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="9" />
            <path d="M9 12.5 11.2 14.7 15.2 10" />
          </svg>
          {t('notif.silenciadoHoy')}
        </span>
        <button onclick={reactivateToday} class="notif-btn-mini">{t('notif.reactivar')}</button>
      </div>
    {:else}
      <button class="notif-btn-ghost notif-btn-auto" onclick={dismissToday} disabled={dismissing}>
        {dismissing ? t('notif.silenciando') : t('notif.silenciarHoy')}
      </button>
    {/if}

    <div class="notif-nota">
       {t('notif.notaAndroid')}
    </div>
  {:else}
    <div class="notif-empty">
      <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M18 8a6 6 0 1 0-12 0c0 7-3 9-3 9h18s-3-2-3-9" />
        <path d="M3 3l18 18" />
      </svg>
      <span>{t('notif.desactivadas')}</span>
    </div>
  {/if}
</div>

<style>
  /* ── Contenedor: full-bleed como EvaluacionesPage ── */
  .notif-page {
    display: flex; flex-direction: column; gap: 0.75rem;
    /* `stretch` + ancho completo: sin esto el flex column encoge las cards al
       contenido y quedan angostas en Android. */
    align-items: stretch;
    width: 100%; max-width: 100%; min-width: 0;
    box-sizing: border-box;
    font-family: -apple-system, BlinkMacSystemFont, 'SF Pro Text', 'Inter', sans-serif;
    color: var(--text-primary);
  }
  .notif-lista {
    display: flex; flex-direction: column; gap: 0.9rem;
    width: 100%; max-width: 100%;
    align-items: stretch;
  }
  .notif-acciones {
    display: flex; gap: 0.6rem;
    width: 100%; box-sizing: border-box;
  }
  .notif-acciones > * { flex: 1; min-width: 0; }

  /* Vacio */
  .notif-empty {
    display: flex; flex-direction: column; align-items: center; gap: 0.55rem;
    padding: 1.6rem 0.75rem; font-size: 0.85rem; color: var(--text-muted); text-align: center;
  }

  /* ── Hero ── */
  .notif-hero {
    display: flex; align-items: center; gap: 0.9rem;
    padding: 1rem 1rem; border-radius: var(--radius-lg);
    width: 100%; max-width: 100%; min-width: 0; box-sizing: border-box;
    background: var(--card-bg);
    backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    box-shadow: var(--shadow);
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .notif-hero-icon {
    width: 42px; height: 42px; border-radius: var(--radius); flex-shrink: 0;
    display: flex; align-items: center; justify-content: center;
    color: var(--primary-color);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
  }
  .notif-hero-text { flex: 1; min-width: 0; }
  .notif-hero-text h3 {
    margin: 0 0 2px; font-size: 1.02rem; font-weight: 600; letter-spacing: -0.01em;
    color: var(--text-primary);
  }
  .notif-hero-text p {
    margin: 0; font-size: 0.76rem; color: var(--text-secondary); line-height: 1.45;
  }

  /* ── Card de colegio ── */
  .notif-colegio-card {
    width: 100%; max-width: 100%; min-width: 0;
    box-sizing: border-box; align-self: stretch;
    border-radius: var(--radius-lg); overflow: hidden;
    background: var(--card-bg);
    backdrop-filter: var(--blur); -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    box-shadow: var(--shadow);
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .notif-colegio-card.activa {
    border-color: var(--primary-color);
    box-shadow: var(--shadow-sm), inset 3px 0 0 var(--primary-color);
  }
  .notif-colegio-head {
    display: flex; align-items: center; gap: 0.7rem;
    width: 100%; box-sizing: border-box;
    padding: 0.85rem 0.9rem; cursor: pointer; user-select: none;
    -webkit-tap-highlight-color: transparent;
    background: transparent; border: none; text-align: left;
    font-family: inherit;
  }
  .notif-colegio-head:hover { background: var(--bg-hover); }
  .notif-colegio-nombre {
    flex: 1; min-width: 0; font-size: 0.88rem; font-weight: 600; color: var(--text-primary);
    overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .notif-chev { flex: none; color: var(--text-muted); }
  .notif-colegio-body {
    display: flex; gap: 0.5rem; padding: 0.2rem 0.9rem 0.6rem;
    width: 100%; box-sizing: border-box;
  }
  /* `min-width: 0` deja que los campos se encojen: sin esto el input de hora
     (ancho minimo del picker nativo) ensancha la card en pantallas angostas. */
  .notif-campo { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  .notif-campo-ancho { flex: 1.3; }
  .notif-campo :global(.sm-root) { --sm-h: 32px; }
  .notif-label {
    font-size: 0.6rem; text-transform: uppercase; letter-spacing: 0.06em;
    color: var(--text-muted); font-weight: 700;
  }
  .notif-campo input {
    width: 100%; padding: 0.45rem 0.55rem; border-radius: var(--radius-sm); box-sizing: border-box;
    border: 1px solid var(--input-border); background: var(--input-bg); color: var(--text-primary);
    font-family: inherit; font-size: 0.85rem; outline: none; text-align: center;
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .notif-campo input:focus {
    border-color: var(--input-focus-border);
    box-shadow: 0 0 0 3.5px var(--primary-light);
  }
  .notif-resumen {
    margin: 0 0.9rem 0.9rem; padding: 0.4rem 0.65rem; border-radius: var(--radius-sm);
    font-size: 0.7rem; color: var(--text-secondary);
    background: var(--bg-tertiary); border-left: 3px solid var(--primary-color);
  }

  /* ── Bloques sueltos (colegio de prueba / sonido) ── */
  .notif-bloque {
    display: flex; flex-direction: column; gap: 0.4rem;
    width: 100%; box-sizing: border-box;
  }
  .notif-vacio-select {
    padding: 0.45rem 0.6rem; border-radius: var(--radius-sm);
    border: 1px solid var(--input-border); background: var(--input-bg);
    color: var(--text-muted); font-size: 0.82rem;
  }

  /* ── Botones ── */
  .notif-btn-primary {
    height: 44px; border-radius: var(--radius-sm); border: none; cursor: pointer;
    background: var(--primary-color); color: #fff;
    font-family: inherit; font-weight: 600; font-size: 0.85rem;
    box-shadow: var(--shadow-sm);
    transition: background 0.15s ease, opacity 0.15s ease;
  }
  .notif-btn-primary:hover:not(:disabled) { background: var(--primary-hover); }
  .notif-btn-primary:disabled { opacity: 0.6; cursor: default; }
  .notif-btn-ghost {
    height: 44px; border-radius: var(--radius-sm); cursor: pointer;
    border: 1px solid var(--border); background: var(--bg-tertiary);
    color: var(--text-primary); font-family: inherit; font-weight: 600; font-size: 0.82rem;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .notif-btn-ghost:hover:not(:disabled) { background: var(--bg-hover); border-color: var(--border-hover); }
  .notif-btn-ghost:disabled { opacity: 0.6; cursor: default; }
  .notif-btn-auto { align-self: flex-start; width: auto; padding: 0 1.1rem; }

  /* Selector de sonido: el nombre puede ser largo (rutas del explorador de
     archivos), así que la fila actual recorta con ellipsis en vez de romper el
     layout, y los botones se envuelven en columna. */
  .notif-sonido-actual {
    display: flex; align-items: center; gap: 0.55rem;
    padding: 0.55rem 0.7rem; border-radius: var(--radius-sm);
    background: var(--bg-tertiary); border: 1px solid var(--border);
    font-size: 0.82rem; color: var(--text-primary);
  }
  .notif-sonido-actual svg { flex: none; color: var(--primary-color); }
  .notif-sonido-nombre {
    flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  }
  .notif-sonido-btns {
    display: flex; flex-wrap: wrap; gap: 0.4rem; margin-top: 0.15rem;
  }
  .notif-sonido-btns > * { flex: 1 1 auto; min-width: 0; }
  .notif-btn-mini {
    padding: 0.35rem 0.75rem; border-radius: 999px; cursor: pointer;
    border: 1px solid var(--border); background: var(--bg-tertiary);
    color: var(--success); font-family: inherit; font-weight: 600; font-size: 0.72rem;
    transition: background 0.15s ease;
  }
  .notif-btn-mini:hover { background: var(--bg-hover); }

  /* ── Banners ── */
  .notif-banner-ok {
    display: flex; align-items: center; justify-content: space-between; gap: 0.75rem; flex-wrap: wrap;
    padding: 0.8rem 0.95rem; border-radius: var(--radius); font-size: 0.8rem;
    color: var(--success);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
  }
  .notif-banner-texto { display: flex; align-items: center; gap: 0.45rem; }
  .notif-nota {
    padding: 0.75rem 0.9rem; border-radius: var(--radius);
    font-size: 0.72rem; color: var(--text-secondary); line-height: 1.5;
    background: var(--bg-tertiary); border: 1px solid var(--border);
  }
  .notif-nota-chica {
    margin: 0.15rem 0 0; font-size: 0.7rem; color: var(--text-muted); line-height: 1.45;
  }

  /* ── Switch macOS (pista + knob blanco) ── */
  .mac-switch {
    position: relative; display: inline-flex; align-items: center; flex-shrink: 0;
    width: 50px; height: 30px; padding: 0; border: none; background: none; cursor: pointer;
  }
  .mac-switch-sm { width: 40px; height: 24px; }
  .mac-switch::before {
    content: ''; position: absolute; inset: 0;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    border-radius: 999px;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .mac-switch.on::before {
    background: var(--primary-color);
    border-color: transparent;
  }
  .mac-knob {
    position: absolute; left: 3px; top: 50%;
    width: 22px; height: 22px; border-radius: 50%;
    background: #fff;
    transform: translateY(-50%);
    box-shadow: 0 1px 3px rgba(0, 0, 0, 0.3);
    transition: transform 0.15s ease;
  }
  .mac-switch-sm .mac-knob { width: 16px; height: 16px; left: 3px; }
  .mac-switch.on .mac-knob { transform: translateY(-50%) translateX(20px); }
  .mac-switch-sm.on .mac-knob { transform: translateY(-50%) translateX(14px); }
  .mac-switch:focus-visible {
    outline: none;
    box-shadow: 0 0 0 3.5px var(--primary-light);
    border-radius: 999px;
  }
</style>
