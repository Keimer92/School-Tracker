<script lang="ts">
/**
 * DataPage — "Datos y actualizaciones" section in Settings.
 *
 * One module, two cards:
 *   1. Backup: the single manual backup button (`crearRespaldo` resolves desktop
 *      vs Android), the automatic backup schedule and the database import.
 *   2. Updates: installed version, check button and the link to the release
 *      notes. The state lives in `lib/updates.svelte.ts` and the install surface
 *      is the global `UpdatePrompt` modal, so the app has exactly one progress
 *      bar and one set of buttons.
 *
 * The footer only shows the database path: the version is already in the
 * updates card (and in "Acerca de").
 */
import { untrack } from "svelte";
import { bridge } from "../../lib/bridge";
import { portalToBody } from "../../lib/portalToBody";
import { t } from "../../lib/i18n.svelte";
import { updates, checkUpdates, abrirModalActualizacion } from "../../lib/updates.svelte";

const isAndroid = /Android/i.test(navigator.userAgent);

/** Locale strings carry a leading glyph; the UI draws SVG, so drop it here. */
const EMOJI_RE =
  /[\u{1F000}-\u{1FAFF}\u{2600}-\u{27BF}\u{2B00}-\u{2BFF}\u{2300}-\u{23FF}\u{21BB}\u{FE0F}\u{200D}]/gu;
const sinEmoji = (texto: string) => texto.replace(EMOJI_RE, "").replace(/[ \t]{2,}/g, " ").trim();

/* ------------------------------------------------------------------ *
 * SVG icons (no emojis): stroke glyphs, 24×24 box, inherit the context
 * color through `currentColor`.
 * ------------------------------------------------------------------ */
const SVG = (paths: string, size = 20) =>
  `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" width="${size}" height="${size}" aria-hidden="true">${paths}</svg>`;

const ICONO: Record<string, string> = {
  datos: SVG('<ellipse cx="12" cy="6" rx="7" ry="3"/><path d="M5 6v12c0 1.7 3.1 3 7 3s7-1.3 7-3V6"/><path d="M5 12c0 1.7 3.1 3 7 3s7-1.3 7-3"/>', 22),
  exportar: SVG('<path d="M12 15.5V4"/><path d="m7.5 8.5 4.5-4.5 4.5 4.5"/><path d="M4.5 15.5v3a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-3"/>'),
  reloj: SVG('<circle cx="12" cy="12" r="8.4"/><path d="M12 7.4V12l3 1.8"/>'),
  actualizar: SVG('<path d="M12 16V4m0 0-4 4m4-4 4 4"/><path d="M4 16v2.5A1.5 1.5 0 0 0 5.5 20h13a1.5 1.5 0 0 0 1.5-1.5V16"/>'),
  chevron: SVG('<path d="m9 6 6 6-6 6"/>', 16),
};

/**
 * Single backup folder. On Android it is passed to `guardar_en_descargas`,
 * which resolves it under `Download/`; on desktop it resolves against
 * `Documents/`.
 */
const CARPETA_BACKUPS = "School Tracker/Backups";

let dbPath = $state("");
/** Real app version (main.go), not a literal from the template. */
let appVersion = $state("");
let isImporting = $state(false);

// ── Automatic local backup ──
let backupActivo = $state(false);
let backupIntervaloMin = $state(120);
let showBackupPopover = $state(false);
let savingBackupCfg = $state(false);
let runningBackup = $state(false);

const INTERVALOS = $derived([
  { min: 0, label: t('dbg.intervalo.desactivado') },
  { min: 60, label: t('dbg.intervalo.cadaHora') },
  { min: 180, label: t('dbg.intervalo.cada3Horas') },
  { min: 360, label: t('dbg.intervalo.cada6Horas') },
  { min: 720, label: t('dbg.intervalo.cada12Horas') },
  { min: 1440, label: t('dbg.intervalo.cadaDia') },
]);

bridge.invoke<string>("get_db_path").then(p => dbPath = p).catch(() => dbPath = "");
bridge.app.getVersion().then(v => appVersion = v).catch(() => appVersion = "");

// Carga la config guardada (via el mismo canal que el resto de app_settings).
(async () => {
  try {
    const raw = await bridge.invoke<string>("get_app_settings");
    const s = JSON.parse(raw || "{}");
    backupActivo = !!s.localBackupActivo;
    if (Number.isFinite(Number(s.localBackupIntervaloMin))) {
      backupIntervaloMin = Math.max(0, Number(s.localBackupIntervaloMin));
    }
  } catch { /* sin config guardada: se usan los valores por defecto */ }
})();

/** Tupla [min, hora] de la ultima ejecucion; la clave evita timers duplicados. */
let ultimoTimer: ReturnType<typeof setTimeout> | null = null;
let ultimaCorridaMs = $state(0);

function agendarBackupEscritorio() {
  // En Android manda la alarma nativa (LocalBackupScheduler): aqui solo se
  // agenda mientras la app vive, y por eso NO se promete backup con la app
  // cerrada en escritorio.
  if (isAndroid) return;
  if (ultimoTimer) { clearTimeout(ultimoTimer); ultimoTimer = null; }
  if (!backupActivo || backupIntervaloMin <= 0) return;
  const periodo = backupIntervaloMin * 60_000;
  // La PRIMERA corrida tiene que esperar el periodo completo.
  //
  // Antes se calculaba `elapsed = Date.now() - ultimaCorridaMs` con
  // `ultimaCorridaMs = 0`, o sea la hora de epoch (~1,8e12 ms): un número
  // gigante pero POSITIVO, así que la rama `elapsed > 0 ? elapsed : periodo`
  // tomaba siempre el valor gigante, `periodo - elapsed` daba negativo y lo
  //_convertía_ el piso de 60 s. La rama `: periodo` (la que pretendía esperar
  // el periodo completo) nunca se ejecutaba. Resultado: el primer backup
  // salía a los 60 segundos, y como se reapagaba en cada montaje del
  // componente, se repetía cada vez que se entraba a la sección.
  const hayCorridaPrevia = ultimaCorridaMs > 0;
  const elapsed = hayCorridaPrevia ? Date.now() - ultimaCorridaMs : 0;
  const faltan = Math.max(60_000, periodo - elapsed);
  console.debug(`[LocalBackup] agendado en ${Math.round(faltan / 1000)}s (periodo ${Math.round(periodo / 1000)}s, corrida previa: ${hayCorridaPrevia})`);
  ultimoTimer = setTimeout(async () => {
    ultimoTimer = null;
    await crearRespaldo();
    ultimaCorridaMs = Date.now();
    agendarBackupEscritorio();
  }, faltan);
}

$effect(() => {
  // Se reagenda SOLO cuando el usuario cambia la config desde el popover.
  //
  // Las dos vars se leen FUERA del untrack para que sigan siendo las
  // dependencias del effect, y todo lo de `agendarBackupEscritorio()` va
  // DENTRO: esa función también lee `ultimaCorridaMs`, que es `$state` y se
  // reescribe dentro del propio `setTimeout`. Sin esto el effect se
  // suscribía a ese estado y cada corrida del timer lo reescribía →
  // effect → timer → effect, encadenando respaldos locales indefinidamente
  // sin importar el intervalo elegido.
  const activo = backupActivo;
  const intervalo = backupIntervaloMin;
  untrack(() => agendarBackupEscritorio());
});

async function aplicarConfigBackup(activo: boolean, intervalo: number) {
  savingBackupCfg = true;
  try {
    await bridge.invoke("set_local_backup_config", { activo, intervaloMin: intervalo });
    backupActivo = activo;
    backupIntervaloMin = intervalo;
    showBackupPopover = false;
    await bridge.emit("show-toast", {
      message: activo
        ? t('dbg.toast.backupCada', { h: intervalo / 60 })
        : t('dbg.toast.backupDesactivado'),
      type: "success",
    });
  } catch (e) {
    await bridge.emit("show-toast", { message: t('dbg.toast.errorConfigBackup', { e: String(e) }), type: "error" });
  } finally { savingBackupCfg = false; }
}

/**
 * El único botón manual de respaldo.
 *
 * Escritorio: `run_local_backup` copia a Documents/School Tracker/Backups y
 * rota los 5 últimos. Android: ese comando no existe allí (`BackupDir`
 * devuelve "no implementado"), así que el camino real es exportar por
 * MediaStore a Descargas/School Tracker/Backups — la misma carpeta donde
 * escribe la alarma automática.
 */
async function crearRespaldo() {
  if (runningBackup) return;
  runningBackup = true;
  try {
    if (isAndroid) {
      // `copyFile` con `BaseDirectory.Download` falla en Android: la app no
      // tiene escritura en la carpeta publica de Descargas (scoped storage).
      // `.db` y no `.sqlite`: es lo que espera el import (el filtro del
      // dialogo y `ImportDBFromFile` solo aceptan `.db`), asi que un
      // respaldo con otra extension no se podria reimportar nunca.
      const dbFile = await bridge.invoke<string>("get_db_path");
      const ruta = await bridge.invoke<string>("guardar_en_descargas", {
        path: dbFile,
        mime: "application/vnd.sqlite3",
        carpeta: CARPETA_BACKUPS,
        nombre: backupFileName("db"),
      });
      await bridge.emit("show-toast", {
        message: ruta ? t('dbg.toast.guardadaEn', { ruta }) : t('dbg.toast.noGuardadoDescargas'),
        type: ruta ? "success" : "error",
      });
      return;
    }
    // Mismo límite que el respaldo de cierre (db::MAX_BACKUPS_LOCALES): si el
    // botón usara otro número, la carpeta dependería de qué disparador generó
    // el último backup, que es justo lo que no debe pasar.
    const ruta = await bridge.invoke<string>("run_local_backup", { keep: 5 });
    await bridge.emit("show-toast", {
      message: ruta
        ? t('dbg.toast.backupGuardado', { archivo: ruta.split(/[\\/]/).pop() || ruta })
        : t('dbg.toast.backupNoGuardado'),
      type: ruta ? "success" : "error",
    });
  } catch (e) {
    await bridge.emit("show-toast", { message: t('dbg.toast.errorBackup', { e: String(e) }), type: "error" });
  } finally { runningBackup = false; }
}

function backupFileName(ext: string): string {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, "0");
  const fecha = `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
  const hora = `${p(d.getHours())}-${p(d.getMinutes())}-${p(d.getSeconds())}`;
  return `Backup_SchoolTracker_${fecha}_${hora}.${ext}`;
}

async function handleImportDB() {
  try {
    const source = await bridge.dialog.open({ filters: [{ name: "Database File", extensions: ["db"] }], multiple: false });
    if (!source || typeof source !== "string") return;
    isImporting = true;
    const dbFile = await bridge.invoke<string>("get_db_path");
    await bridge.fs.copyFile(source, dbFile);
    // Reabrir la conexión Y correr migraciones: un backup de una versión
    // anterior puede carecer de tablas nuevas (colegio_grado, dia_sin_clases,
    // columna tipo, …). Sin esto el sync D1 falla con "no such table".
    try {
      await bridge.invoke("gd_reload_database");
      await bridge.emit("catalog-updated");
      await bridge.emit("data-updated");
    } catch (e) { console.warn("[Import] Post-import migrate/reload:", e); }
    // Sync COMPLETO automático tras importar un backup completo:
    // 1) RESET de la nube: borra filas Y tombstones residuales de purgas
    //    previas. Sin esto los tombstones viajan a los dispositivos y borran
    //    las filas recién subidas ("los datos desaparecen al refrescar").
    // 2) full=true re-pushea TODAS las filas locales (ignora cursores viejos
    //    del d1_config importado) y deja la nube = la base importada.
    let sincronizada = 0;
    let syncErrores = "";
    try {
      await bridge.invoke("d1_reset_remote");
      const r = await bridge.invoke<any>("d1_sync_all", { full: true, force: true, source: 'profile-import' });
      const pushed = r?.pushed || {};
      sincronizada = typeof pushed === "number" ? pushed : Object.values(pushed).reduce((a: number, b: any) => a + Number(b || 0), 0);
    } catch (e) {
      syncErrores = String(e);
      console.error("[Import] reset/sync automático falló:", e);
    }
    if (syncErrores) {
      await bridge.emit("show-toast", { message: t('dbg.toast.importadoSinSync', { errores: syncErrores }), type: "warning" });
    } else {
      await bridge.emit("show-toast", { message: t('dbg.toast.importOk', { n: sincronizada }), type: "success" });
    }
  } catch (error) { await bridge.emit("show-toast", { message: t('dbg.toast.importErr', { e: String(error) }), type: "error" }); }
  finally { isImporting = false; }
}
</script>

<div class="dbg-page" class:compacto={isAndroid}>
  <div class="category-card dbg-card">
    <div class="category-header dbg-header">
      <div class="dbg-head-ico" aria-hidden="true">{@html ICONO.datos}</div>
      <h3>{t('datos.titulo')}</h3>
    </div>

    <div class="dbg-body">
      <!-- BACKUP (export + automatic + import) -->
      <div class="dbg-box">
        <div class="dbg-box-head"><span class="dbg-box-ico" aria-hidden="true">{@html ICONO.exportar}</span><h5>{t('dbg.copia.titulo')}</h5></div>
        <p class="dbg-desc">{@html t('dbg.copia.desc', { carpeta: CARPETA_BACKUPS, destino: isAndroid ? t('dbg.copia.descargas') : t('dbg.copia.docs') })}</p>
        <button onclick={crearRespaldo} disabled={runningBackup} class="dbg-btn dbg-btn-verde">
          {runningBackup ? t('dbg.copia.creando') : t('dbg.copia.btn')}
        </button>

        <!-- Backup automático: fila completa con su estado; abre los intervalos. -->
        <button
          class="dbg-auto"
          class:on={backupActivo}
          onclick={() => showBackupPopover = !showBackupPopover}
          disabled={savingBackupCfg}
          aria-label={t('dbg.ariaBackup')}
          aria-expanded={showBackupPopover}>
          <span class="dbg-auto-ico" aria-hidden="true">{@html ICONO.reloj}</span>
          <span class="dbg-auto-txt">
            <strong>{t('dbg.backup.titulo')}</strong>
            <small>{backupActivo ? t('dbg.backup.subActivo', { h: backupIntervaloMin / 60 }) : t('dbg.backup.subDesactivado')}</small>
          </span>
          <span class="dbg-auto-chev" aria-hidden="true">{@html ICONO.chevron}</span>
        </button>

        <!-- Popover: intervalos del respaldo automático -->
        {#if showBackupPopover}
          <div class="dbg-pop" use:portalToBody>
            <div class="dbg-pop-card">
              <div class="dbg-pop-head">
                <span>{t('dbg.pop.titulo')}</span>
                <button class="modal-x" type="button" onclick={() => showBackupPopover = false} aria-label={t('comun.cerrar')} title={t('comun.cerrar')}><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8" /></svg></button>
              </div>
              <p class="dbg-pop-desc">
                {@html t('dbg.pop.desc')}
                {isAndroid
                  ? t('dbg.pop.descAppCerrada')
                  : t('dbg.pop.descAppAbierta')}
              </p>
              <div class="dbg-pop-opts">
                {#each INTERVALOS as o}
                  <button
                    class="dbg-pop-opt"
                    class:on={backupIntervaloMin === o.min}
                    onclick={() => aplicarConfigBackup(o.min > 0, o.min)}
                    disabled={savingBackupCfg}>
                    {o.label}
                  </button>
                {/each}
              </div>
            </div>
          </div>
        {/if}

        <div class="dbg-sep"></div>
        <button onclick={handleImportDB} disabled={isImporting} class="dbg-btn dbg-btn-ghost">
          {isImporting ? sinEmoji(t('dbg.importar.importando')) : sinEmoji(t('dbg.importar.btn'))}
        </button>
        <div class="dbg-hint">{t('dbg.importar.hint')}</div>
      </div>

      <!-- UPDATES: report + trigger only; the install UI is UpdatePrompt. -->
      <div class="dbg-box">
        <div class="dbg-box-head"><span class="dbg-box-ico" aria-hidden="true">{@html ICONO.actualizar}</span><h5>{t('upd.titulo')}</h5></div>
        <p class="dbg-desc">{t('upd.desc')}</p>

        <div class="dbg-upd-fila">
          <span class="dbg-upd-lbl">{t('upd.versionActual')}</span>
          <span class="dbg-upd-val">{appVersion || '—'}</span>
        </div>

        {#if updates.soporte === 'play'}
          <p class="dbg-hint">{t('upd.play')}</p>
        {:else}
          <div class="dbg-upd-estado">
            {#if updates.comprobando}
              <span class="dbg-upd-punto espera" aria-hidden="true"></span>
              <span>{t('upd.comprobando')}</span>
            {:else if updates.disponible && updates.info}
              <span class="dbg-upd-punto nueva" aria-hidden="true"></span>
              <span>{t('upd.hayNueva', { version: updates.info.version })}</span>
            {:else if updates.chequeado}
              <span class="dbg-upd-punto ok" aria-hidden="true"></span>
              <span>{t('upd.alDia')}</span>
            {:else}
              <span class="dbg-upd-punto espera" aria-hidden="true"></span>
              <span>{t('upd.sinComprobar')}</span>
            {/if}
          </div>

          {#if updates.error}
            <p class="dbg-upd-error">{t('upd.error', { error: updates.error })}</p>
          {/if}

          <div class="dbg-upd-botones">
            <button
              type="button"
              class="btn-mac btn-ghost"
              disabled={updates.comprobando}
              onclick={() => void checkUpdates({ manual: true })}
            >
              {updates.comprobando ? t('upd.comprobando') : t('upd.comprobar')}
            </button>
            {#if updates.disponible && updates.info}
              <button type="button" class="btn-mac btn-primary" onclick={() => abrirModalActualizacion()}>
                {t('upd.verNovedades')}
              </button>
            {/if}
          </div>

          {#if updates.info?.publicado}
            <p class="dbg-hint">{t('upd.publicado', { fecha: updates.info.publicado })}</p>
          {/if}
        {/if}
      </div>

      <!-- SISTEMA: la versión ya vive en la tarjeta de actualizaciones. -->
      <p class="dbg-foot">
        <span class="dbg-path" title={dbPath}>{dbPath || t('dbg.info.cargando')}</span>
      </p>
    </div>
  </div>
</div>

<style>
  /* =====================================================================
     Data · estética macOS
     Tarjetas translúcidas (--card-bg + --blur), borde de 1px, radios del
     sistema (7 / 12 / 18) y colores semánticos del sistema.
     ===================================================================== */

  /* Full-bleed: la card ocupa todo el ancho disponible. */
  .dbg-page {
    display: flex; flex-direction: column;
    align-items: stretch;
    width: 100%; max-width: 100%; min-width: 0;
    box-sizing: border-box;
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", "Segoe UI", sans-serif;
    color: var(--text-primary);
  }
  .dbg-page > * { width: 100%; min-width: 0; box-sizing: border-box; }
  .dbg-body { padding: 1.5rem; display: grid; grid-template-columns: 1fr; gap: 1rem; align-items: start; }
  @media (min-width: 900px) {
    .dbg-body { grid-template-columns: repeat(2, 1fr); }
  }

  /* Cabecera de la sección: ícono en un cuadro pequeño con el acento. */
  .dbg-card { border-left: 3px solid var(--primary-color); }
  .dbg-header { display: flex; align-items: center; gap: 0.6rem; }
  .dbg-header h3 {
    margin: 0;
    font-size: 1.05rem;
    font-weight: 700;
    color: var(--text-primary);
  }
  .dbg-head-ico {
    width: 36px; height: 36px; flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--primary-color) 14%, transparent);
    color: var(--primary-color);
    display: flex; align-items: center; justify-content: center;
  }

  /* Tarjetas de acción. */
  .dbg-box {
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    padding: 1.25rem;
    border-radius: var(--radius-lg);
    border: 1px solid var(--card-border);
    box-shadow: var(--shadow);
    transition: border-color 0.15s ease, box-shadow 0.15s ease;
  }
  .dbg-box:hover { border-color: var(--card-hover-border); }
  .dbg-box-head { display: flex; align-items: center; gap: 0.6rem; margin-bottom: 0.5rem; }
  .dbg-box-head h5 { margin: 0; color: var(--text-primary); font-size: 13px; font-weight: 600; }
  .dbg-box-ico {
    width: 32px; height: 32px; flex-shrink: 0;
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
    color: var(--primary-color);
    display: flex; align-items: center; justify-content: center;
  }

  .dbg-sep {
    height: 1px; margin: 1rem 0 0.85rem;
    background: var(--border);
  }

  /* Pie: ruta de la base, una sola línea. */
  .dbg-foot {
    grid-column: 1 / -1;
    margin: 0; padding: 0 0.2rem;
    display: flex; align-items: baseline; flex-wrap: wrap; gap: 0.4rem;
    font-size: 0.75rem; color: var(--text-muted);
  }

  /* Botón de backup automático: fila completa y con texto, para que se vea
     que existe y cuál es el estado actual. */
  .dbg-auto {
    width: 100%; margin-top: 0.6rem;
    display: flex; align-items: center; gap: 0.65rem;
    padding: 0.65rem 0.8rem; cursor: pointer; text-align: left;
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    color: var(--text-primary);
    font-family: inherit;
    transition: background 0.15s ease, border-color 0.15s ease;
  }
  .dbg-auto:hover { background: var(--bg-hover); border-color: var(--border-hover); }
  .dbg-auto.on {
    background: color-mix(in srgb, var(--success) 12%, transparent);
    border-color: color-mix(in srgb, var(--success) 40%, transparent);
  }
  .dbg-auto:disabled { opacity: 0.6; cursor: not-allowed; }
  .dbg-auto-ico { display: flex; align-items: center; color: var(--text-secondary); flex-shrink: 0; }
  .dbg-auto-txt { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 1px; }
  .dbg-auto-txt strong { font-size: 0.85rem; font-weight: 600; color: var(--text-primary); }
  .dbg-auto-txt small { font-size: 0.7rem; color: var(--text-muted); }
  .dbg-auto.on .dbg-auto-txt small { color: var(--success); }
  .dbg-auto-chev { display: flex; align-items: center; color: var(--text-muted); flex-shrink: 0; }

  /* Popover del backup automático. Va a <body> porque el overlay es `fixed` y
     los ancestros con backdrop-filter lo confinan (AGENTS.md). */
  .dbg-pop {
    position: fixed; inset: 0; z-index: 10000;
    display: flex; align-items: center; justify-content: center;
    padding: max(1rem, env(safe-area-inset-top)) max(1rem, env(safe-area-inset-right))
      max(1rem, env(safe-area-inset-bottom)) max(1rem, env(safe-area-inset-left));
    overflow-y: auto; overscroll-behavior: contain;
    background: var(--modal-overlay); backdrop-filter: blur(8px);
    -webkit-backdrop-filter: blur(8px);
  }
  .dbg-pop-card {
    width: min(92vw, 340px); max-height: calc(100dvh - 2rem); overflow-y: auto;
    box-sizing: border-box; padding: 1.1rem; border-radius: var(--radius-lg);
    background: var(--bg-elevated);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--border);
    box-shadow: var(--shadow-lg);
    color: var(--text-primary);
  }
  .dbg-pop-head {
    display: flex; align-items: center; justify-content: space-between; gap: 0.5rem;
    font-size: 0.95rem; font-weight: 700; color: var(--text-primary); margin-bottom: 0.5rem;
  }
  .dbg-pop-desc { margin: 0 0 0.8rem; color: var(--text-secondary); font-size: 0.76rem; line-height: 1.5; }
  .dbg-pop-opts { display: flex; flex-direction: column; gap: 0.35rem; }
  .dbg-pop-opt {
    width: 100%; padding: 0.55rem 0.7rem; cursor: pointer; text-align: left;
    background: var(--bg-tertiary); border: 1px solid var(--border);
    border-radius: var(--radius-sm); color: var(--text-primary); font-family: inherit;
    font-size: 0.85rem; transition: background 0.15s ease, border-color 0.15s ease;
  }
  .dbg-pop-opt:hover { background: var(--bg-hover); }
  .dbg-pop-opt.on {
    background: var(--primary-light);
    border-color: var(--primary-color);
    color: var(--primary-color);
    font-weight: 700;
  }
  .dbg-pop-opt:disabled { opacity: 0.6; cursor: not-allowed; }

  .dbg-btn-ghost {
    background: var(--bg-tertiary); border: 1px solid var(--border); color: var(--text-primary);
  }
  .dbg-btn-ghost:hover { background: var(--bg-hover); }

  .dbg-desc { margin: 0 0 0.9rem; color: var(--text-secondary); font-size: 0.82rem; line-height: 1.5; }

  .dbg-btn {
    width: 100%; padding: 0.65rem 1rem; cursor: pointer;
    border-radius: var(--radius-sm); font-size: 0.9rem; font-weight: 600;
    font-family: inherit;
    transition: background 0.15s ease, border-color 0.15s ease, opacity 0.15s ease;
  }
  /* Acción principal: el acento del sistema. */
  .dbg-btn-verde { background: var(--primary-color); border: none; color: #fff; }
  .dbg-btn-verde:hover:not(:disabled) { background: var(--primary-hover); }
  .dbg-btn:disabled { opacity: 0.6; cursor: not-allowed; filter: none; }

  .dbg-hint { font-size: 0.78rem; color: var(--text-muted); margin-top: 0.6rem; word-break: break-word; }

  .dbg-path { font-size: 0.8rem; word-break: break-all; font-weight: 400 !important; }

  /* ── Tarjeta de actualizaciones ── */
  .dbg-upd-fila {
    display: flex; align-items: baseline; justify-content: space-between; gap: 0.75rem;
    padding: 0.55rem 0;
    border-bottom: 1px solid var(--border-light);
  }
  .dbg-upd-lbl { color: var(--text-secondary); font-size: 0.8rem; }
  .dbg-upd-val { color: var(--text-primary); font-size: 0.9rem; font-weight: 700; font-variant-numeric: tabular-nums; }

  .dbg-upd-estado {
    display: flex; align-items: center; gap: 0.5rem;
    padding: 0.7rem 0 0.2rem;
    color: var(--text-primary);
    font-size: 0.82rem;
  }
  .dbg-upd-punto { width: 8px; height: 8px; flex: 0 0 8px; border-radius: 50%; }
  .dbg-upd-punto.ok { background: var(--success); }
  .dbg-upd-punto.nueva { background: var(--primary-color); box-shadow: 0 0 0 3px color-mix(in srgb, var(--primary-color) 20%, transparent); }
  .dbg-upd-punto.espera { background: var(--text-muted); }

  .dbg-upd-botones { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-top: 0.85rem; }

  .dbg-upd-error {
    margin: 0.7rem 0 0;
    padding: 0.5rem 0.65rem;
    border: 1px solid color-mix(in srgb, var(--danger) 40%, transparent);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--danger) 12%, transparent);
    color: var(--danger);
    font-size: 0.78rem;
  }

  @media (max-width: 640px) {
    .dbg-body { padding: 1.1rem; gap: 1rem; }
    .dbg-box { padding: 1.1rem; }
  }

  /* Compact Android cards while keeping the module's own heading visible. */
  .dbg-page.compacto .category-header { margin-bottom: 0.75rem; }
  .dbg-page.compacto .dbg-body { padding: 0 0.35rem; gap: 0.75rem; }
  .dbg-page.compacto .dbg-box {
    padding: 0.9rem;
    border-radius: var(--radius-lg);
    background: var(--card-bg);
    border: 1px solid var(--card-border);
  }
  .dbg-page.compacto .dbg-box-head { gap: 0.7rem; margin-bottom: 0.5rem; }
  .dbg-page.compacto .dbg-box-head h5 { font-size: 0.95rem; }
</style>
