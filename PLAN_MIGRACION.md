# Plan de migración — Tauri 2 (Rust) → Go + Wails v3

Migración de **School Tracker** (`D:\Mis Proyectos\Tauri\School Tracker`) a
**Go + Wails v3 + Svelte 5**, conservando el frontend y adopts el diseño visual
macOS del prototipo `D:\Mis Proyectos\Go + Wails v3\asistencia`.

> **Dónde vive el trabajo**: todo ocurre en `D:\Mis Proyectos\Go + Wails v3\school-tracker`
> (este proyecto). El repo original queda **congelado como referencia de solo lectura**:
> se leen archivos y se copian, pero **nunca se edita**.
>
> **Regla general**: el estilo macOS no es solo la Fase 6 — es obligatorio en
> todo el proyecto, en cada pantalla que se toque (ver `AGENTS.md`, REGLA #0).

---

## 1. Diagnóstico: qué hay que migrar realmente

| Capa | Origen | Tamaño | Qué toca |
|---|---|---|---|
| Frontend Svelte 5 | `src/` | ~50 componentes, ~15.000 líneas TS | **Se reutiliza ~85 %**. Rediseño visual + fachada de plataforma |
| Backend Rust | `src-tauri/src/` | 5 archivos, ~11.900 líneas | **Se reescribe en Go** |
| └ `db.rs` | | 7.293 | SQLite: schema, 20 migraciones, ~130 CRUD, tombstones, negocio |
| └ `d1.rs` | | 1.521 | Sync bilateral con Cloudflare D1 |
| └ `lib.rs` | | 2.959 | OAuth, archivos, backups, JNI, sistema |
| └ `keep_awake.rs` | | 186 | Pantalla encendida (Windows/Linux/macOS) |
| Worker Cloudflare | `cloudflare-sync/src/index.ts` | 1.058 | **No cambia** (es TS en el edge, agnóstico del cliente) |
| Kotlin Android | `gen/android/.../com/keimer/schooltracker/` | 14 archivos, ~1.700 | **Se adapta** a la Activity de Wails v3 |

**Conclusión clave**: el 70 % del trabajo NO es el frontend. Es la capa nativa
(Rust → Go) más el rediseño. Y el worker de Cloudflare no se toca: es la misma
API HTTP/WS.

### Lo que NO hay que tocar (ya es portable)

| Módulo | Por qué |
|---|---|
| `lib/pdfChrome.ts`, `notasPdf.ts`, `asistenciaPdf.ts`, `instrumentosPdf.ts` | Generación de PDF 100 % JS (jsPDF). Solo cambia **cómo se guarda** el archivo |
| `lib/excel.ts`, `instrumentosExcel.ts` | ExcelJS, 100 % JS. Ídem |
| `lib/i18n.svelte.ts` + `locales/{es,en}.ts` | Store de runes puro, sin dependencia del runtime |
| `lib/fecha.ts`, `dateUtils.ts`, `platform.ts`, `catalogo.ts`, `theme.ts`, `botones.ts` | Utilidades puras |
| `lib/dirtyTracker.ts` | localStorage plano |
| `lib/wsSyncService.ts` | WebSocket del navegador (navegador a `/ws` del worker) |
| `cloudflare-sync/` | Worker de Cloudflare, cliente y servidor agnósticos |

---

## 2. Mapa de compatibilidad Tauri → Wails v3

### 2.1 Plataforma base

| Capacidad | Tauri 2 | Wails v3 | Nota |
|---|---|---|---|
| Window | `WebviewWindow` | `application.WebviewWindowOptions` | Título, tamaño, min/max, backdrop macOS |
| Eventos | `emit` / `listen` | `runtime.EventsEmit` / `EventsOn` | API asíncrona, nombres distintos |
| Invoke | `invoke('cmd', {args})` | bindings TS generados | **Tipado**: cambia a `Service.Method(args)` |
| Estado global | `tauri::State<DbState>` | Singleton en Go (`sync.RWMutex` + `*sql.DB`) | Sin magia de framework |
| Diálogos | `plugin-dialog` (35+ `ask`) | `app.Dialog.Question()` nativo, **o** `ConfirmDialog` propio | Recomendado: diálogo propio (glass) + puente de promesa en Go |
| Filesystem | `plugin-fs` (scopes) | **Sin equivalente**: el filesystem es del lado Go | El TS pasa bytes; Go escribe |
| Abrir URL/archivo | `plugin-opener` | `application.Android.OpenURL` / `BrowserOpenURL` / `os/exec` | |
| Rutas | `app_data_dir()`, `documentDir()` | `os.UserConfigDir()`, `application.Android.StoragePath()` | En Android, el dir de app es sandbox |
| Deep link | `plugin-deep-link` | **No existe en v3** → Kotlin en `MainActivity` | Solo se usa para el callback OAuth |
| Notificaciones | `gd_show_notification` (JNI) | `application.Android.Notify` / `application.Mobile.Notify` | Simplifica |
| Orientación | JNI `set_orientation` | `application.Android.SetOrientation("portrait")` | Simplifica |
| Pantalla encendida | `keep_awake.rs` (3 SO) | `application.Android.SetKeepAwake(true)` + `golang.org/x/sys` en desktop | |
| Auto-actualización | NSIS/APK manual | `pkg/updater` de Wails v3 | Reemplaza `updateService.ts` |
| Compartir archivo | `share_file` (FileProvider) | `application.Android.Share(json)` | Simplifica |
| Descargas públicas | MediaStore (Kotlin) | Kotlin custom en `MainActivity` | Hay que portarlo |
| Impresión PDF | JNI `printPdf` | Kotlin `PrintManager` | Hay que portarlo |
| Anillo de llamada | JNI `attendance_pick_ringtone` | Kotlin `RingtoneManager` | Hay que portarlo |
| Batería | JNI `gd_battery_status` | `application.Android.PowerJSON()` | Simplifica |
| Secure storage | localStorage | `application.Mobile.SecureSet/Get` (Keystore) | **Mejora**: tokens de Drive fuera de localStorage |

### 2.2 Capa de datos

| Concepto Tauri/Rust | Wails v3/Go |
|---|---|
| `rusqlite` (CGO, `bundled`) | `modernc.org/sqlite` (**Go puro**) — compila igual en Android |
| `Connection` con `Mutex` | `*sql.DB` + `sync.RWMutex` para el estado global |
| `PRAGMA journal_mode=WAL` | Igual (se configura en el `Open`) |
| `#[serde(rename_all="camelCase")]` | Tags `json:"gradoId"` en los structs de Go |
| `Result<T, String>` | `error` (Go) → el binding TS lanza excepción |
| `Result<Vec<...>, String>` | Slice de structs tipados → TS los infiere |

### 2.3 Superficie de comandos a migrar

**~200 comandos**. Estrategia: **mantener los nombres exactos** en `bridge.ts` para que
el frontend no cambie de forma, y mapear cada uno a un método Go. Se agrupan en
servicios Wails:

| Servicio Go | Comandos (aprox.) | Origen Rust |
|---|---|---|
| `CatalogService` | 45 | CRUD de catálogos (`create_crud_commands!`) |
| `StudentService` | 14 | `db.rs` |
| `GradeService` (notas/indicadores) | 28 | `db.rs` |
| `AttendanceService` | 12 | `db.rs` |
| `SettingsService` | 14 | `db.rs` + `lib.rs` |
| `SyncService` (D1) | 14 | `d1.rs` |
| `DriveService` | 22 | `lib.rs` + TS |
| `PlatformService` | 20 | `lib.rs` (sistema, archivos, OAuth) |

---

## 3. Arquitectura destino

```
school-tracker/
├── main.go                        # App Wails: ventana, servicios, eventos
├── internal/
│   ├── api/                      # ← despachador de comandos (Fase 1, hecho)
│   │   ├── service.go            #   registro command → Handler + Decode[T]
│   │   └── platform.go           #   fs_*, path_*, app_* (no hay plugin-fs en Wails)
│   ├── appstate/                 # Singleton: DB activa, rutas, config, mutex
│   ├── db/                       # schema.go, migrations.go, catalog.go,
│   │                             # students.go, grades.go, attendance.go,
│   │                             # tombstones.go, settings.go
│   ├── d1/                       # client.go, sync.go, cursors.go, quota.go
│   ├── drive/                    # oauth.go, backup.go, fingerprint.go
│   ├── platform/                 # paths.go, browser.go, keepawake.go, files.go
│   └── backup/                   # local.go, scheduler.go
├── build/android/app/src/main/java/com/keimer/schooltracker/   # Kotlin custom
└── frontend/
    ├── public/style.css           # Design system (tokens, light/dark)
    ├── bindings/schooltracker/    # Generado por `wails3 generate bindings` (NO editar)
    └── src/
        ├── App.svelte             # Shell: sidebar, navegación, tema, toasts
        ├── lib/
        │   ├── bridge.ts          # ← FACHADA (contrato, sin imports de runtime)
        │   ├── bridge/wails.ts    #   adaptador Wails v3 (único que importa el runtime)
        │   ├── d1SyncService.ts   # orchestration (se mantiene)
        │   ├── driveSyncService.ts# protocolo Drive (se mantiene)
        │   └── ...                # resto igual
        └── locales/               # es.ts (fuente de verdad) + en.ts
```

### La fachada `bridge.ts` (pieza clave de la Fase 1 — HECHA)

```ts
// Contrato único que el frontend consume
export const bridge = {
  invoke: <T>(cmd: string, args?: Record<string, unknown>) => Promise<T>,
  emit:   (event: string, payload?: unknown) => Promise<void>,
  on:     (event: string, handler: (p: any) => void) => Promise<Unlisten>,
  dialog: { ask(...), message(...), open(...), save(...) },
  fs:     { writeFile, readFile, mkdir, copyFile, exists },
  path:   { documentDir, appCacheDir, join },
  open:   { url },
  app:    { getVersion, onBackButton },
  window: { current },
};
```

**Por qué es lo primero**: permite migrar comando por comando sin tocar las ~25
páginas que usan `invoke`/`emit`/`listen`, y deja un único punto donde cambiar
si el runtime cambia.

---

## 4. Fases

> Los tamaños son relativos: **S** ≈ 1-3 días, **M** ≈ 1 semana, **L** ≈ 2-3 semanas.
> Son estimaciones de un dev a tiempo completo, no compromisos.

### Fase 0 — Andamiaje ✅ (hecho)

- [x] Proyecto Wails v3 + Svelte 5 creado (`school-tracker/`)
- [x] Design system macOS instalado (`frontend/public/style.css`)
- [x] `AGENTS.md` del proyecto destino
- [x] `internal/{db,d1,drive,platform,backup}` creadas
- [ ] `go mod tidy` con `modernc.org/sqlite`, `golang.org/x/sys`

**Criterio de aceptación**: `wails3 build` produce un binario en Windows.

---

### Fase 1 — Fachada y desacople del frontend — **M** ✅ **HECHO**

**Objetivo**: que el frontend deje de hablar con Tauri, sin cambiar su comportamiento.

**Resultado**: el frontend completo (40 archivos, ~115 imports) vive ahora en
`school-tracker/frontend/src` y **no importa nada de `@tauri-apps/*`**. La app
compila (`svelte-check`: 0 errores, los mismos 270 warnings que el original),
hace `vite build` y **corre en Wails v3** (la portada de School Tracker renderiza
igual que en Tauri).

**Decisión de diseño que cambió el plan**: en vez de un método Go por comando
(~200), se implementó **un despachador**:

```
frontend ──bridge.invoke("get_students", { gradoId })──► ApiService.Call
                                                          │
                                            internal/api/service.go
                                              (registro command → Handler)
```

- `internal/api/service.go`: registro de handlers + `Decode[T]` para argumentos.
- `internal/api/platform.go`: primitivas de sistema (`fs_*`, `path_*`, `app_*`),
  porque **Wails v3 no tiene plugin de filesystem**.
- Un comando no portado falla con un error explícito, nunca en silencio.
- **Portar un comando = agregar un handler en Go. El frontend no se toca.**

**La fachada** (`src/lib/bridge.ts`):

| Necesidad            | Tauri                              | Wails v3                                  |
|----------------------|------------------------------------|-------------------------------------------|
| Llamar a un comando  | `invoke('cmd', {args})`             | `ApiService.Call({command, args})`         |
| Emitir evento       | `emit(ev, payload)`                | `Events.Emit(ev, payload)`                |
| Escuchar evento     | `listen(ev, h)` → `h({payload})`   | `Events.On(ev, h)` → `h(payload)`         |
| Diálogo sí/no       | `ask()` → boolean                  | `Dialogs.Question()` → etiqueta del botón |
| Filesystem           | `plugin-fs`                        | **no existe** → comandos Go `fs_*`        |
| Botón "atrás"       | `onBackButtonPress()`              | **no existe** → no-op + `androidBack.ts`  |

Pasos ejecutados:
1. ✅ `src/lib/bridge.ts` (contrato) + `src/lib/bridge/wails.ts` (adaptador).
2. ✅ Sustituidos los ~115 imports de Tauri en 40 archivos.
3. ✅ Semántica de eventos corregida: Tauri entregaba `{ payload }`, la fachada
   entrega el payload directo (3 handlers lo usaban).
4. ✅ `main.ts` instala el adaptador antes de montar.
5. ✅ `package.json` sin `@tauri-apps/*`; versiones fijadas a las del original.
6. ✅ `vite.config.ts` sin `TAURI_DEV_HOST`; puerto 9245 (el del Taskfile de Wails).

**Criterio de aceptación**: `grep -r "@tauri-apps" frontend/src` → 0. ✅

---

### Fase 2 — `internal/db`: la base de datos — **L** (la más grande)

**Objetivo**: portar `db.rs` (7.293 líneas) a Go.

> Con el despachador de la Fase 1, esta fase es: **escribir handlers en Go** que
> se registren en `internal/api`. Cada handler(portado) = un comando que empieza
> a funcionar en la UI. Se puede ir de a uno, en cualquier orden, y la app
> mejora de forma incremental.

1. **Driver**: `modernc.org/sqlite` (Go puro, sin CGO → compila en Android).
2. **Estado global**: `internal/appstate` con la DB activa, la ruta, y un
   `sync.RWMutex`. En Go no hay `tauri::State`: es un singleton package-level.
3. **Schema**: transcribir los `CREATE TABLE IF NOT EXISTS` de `init_database()` —
   25 tablas + índices + la vista `estudiante_activo`.
4. **Migraciones**: portar las 20 de `migrate_add_columns()`, cada una idempotente
   (`pragma_table_info` → `ALTER TABLE ... ADD COLUMN`), con los mismos backfills.
   ⚠️ SQLite no permite `ADD COLUMN ... NOT NULL` con DEFAULT: hacer el add sin
   default y luego `UPDATE ... SET col = ... WHERE col IS NULL`.
5. **CRUD de catálogos**: el macro `create_crud_commands!` de Rust → en Go, un
   generador por tabla o un helper genérico por tipo (`CategoryItem`).
   El `delete` **siempre** inserta el tombstone en la misma transacción.
6. **Tombstones**: las 7 tablas `sync_pending_deletions_*` con sus PK compuestas,
   y `delete_by_pk` con SQL específico por tabla (no hay PK genérica).
7. **Reglas de negocio a portar sin simplificar**:
   - Auto-siembra de indicadores (8 indicadores, 5 activos, 3 criterios con `[7,7,6]`).
   - `deduplicate_criteria()` → secuencia canónica 1,2,3 conservando la fila con más notas.
   - `cleanup_orphan_relations()`.
   - Retiro lógico (`estudiante_retirado` + vista `estudiante_activo`).
   - `promote_students` (parseo del grado, clonado de notas y asistencias,
     caso especial 6to primaria → 7mo secundaria).
   - `grados_secciones_sin_asistencia` (día laborable + `dia_sin_clases` + `HAVING`).
   - `reparar_integridad_notas` (notas huérfanas + notas de grado ajeno).
   - `get_dashboard_stats` (combinaciones reales colegio×grado, no catálogo).
   - Huella de la BD (`leer_huella_base` / `escribir_huella_base`).
8. **Per-account DB**: hoy hay **una sola** `school.db` por instalación
   (`migrar_bd_por_cunta_a_unica` unificó las por-correo). Se conserva así.
9. **Snapshot consistente**: `wal_checkpoint(TRUNCATE)` antes de copiar.

**Criterio de aceptación**: la app Go abre un `school.db` existente **sin perder
datos**, aplica las migraciones pendientes y los 3 comandos de prueba
(`get_students`, `save_notas_estudiantes`, `save_asistencia`) devuelven lo mismo
que Tauri sobre la misma base.

**Prueba de equivalencia**: script que compare, sobre la misma BD, la salida JSON
de ~20 comandos en Tauri vs Go. Es la red de seguridad de toda la migración.

**Orden sugerido de port** (por dependencia y valor para el usuario):

| # | Grupo | Comandos | Por qué primero |
|---|-------|----------|-----------------|
| 1 | Catálogos | `get_anos`, `get_colegios`, `get_grados*`, `get_secciones*`, `get_asignaturas`, `get_all_subjects` | Sin ellos no carga ninguna pantalla |
| 2 | Configuración | `get_app_settings`, `get/set_app_setting`, `is_app_initialized` | La app no arranca sin esto |
| 3 | Estudiantes | `get_students`, `add/update/delete_student`, `get_estudiantes_by_filters` | Segunda pantalla más usada |
| 4 | Asistencia | `get/save_asistencia`, `get_dias_sin_clases` | Pantalla principal del docente |
| 5 | Notas | `get/save_notas_estudiantes`, indicadores, criterios, `get_grade_configs` | Lo más complejo |
| 6 | Dashboard | `get_dashboard_stats`, `get_dashboard_detalle` | Cierra el círculo |

---

### Fase 2 — `internal/db`: la base de datos — **L** (la más grande)

**Objetivo**: portar `db.rs` (7.293 líneas) a Go.

1. **Driver**: `modernc.org/sqlite` (Go puro, sin CGO → compila en Android).
2. **Estado global**: `internal/appstate` con la DB activa, la ruta, y un
   `sync.RWMutex`. En Go no hay `tauri::State`: es un singleton package-level.
3. **Schema**: transcribir los `CREATE TABLE IF NOT EXISTS` de `init_database()` —
   25 tablas + índices + la vista `estudiante_activo`.
4. **Migraciones**: portar las 20 de `migrate_add_columns()`, cada una idempotente
   (`pragma_table_info` → `ALTER TABLE ... ADD COLUMN`), con los mismos backfills.
   ⚠️ SQLite no permite `ADD COLUMN ... NOT NULL` con DEFAULT: hacer el add sin
   default y luego `UPDATE ... SET col = ... WHERE col IS NULL`.
5. **CRUD de catálogos**: el macro `create_crud_commands!` de Rust → en Go, un
   generador por tabla o un helper genérico por tipo (`CategoryItem`).
   El `delete` **siempre** inserta el tombstone en la misma transacción.
6. **Tombstones**: las 7 tablas `sync_pending_deletions_*` con sus PK compuestas,
   y `delete_by_pk` con SQL específico por tabla (no hay PK genérica).
7. **Reglas de negocio a portar sin简化**:
   - Auto-siembra de indicadores (8 indicadores, 5 activos, 3 criterios con `[7,7,6]`).
   - `deduplicate_criteria()` → secuencia canónica 1,2,3 conservando la fila con más notas.
   - `cleanup_orphan_relations()`.
   - Retiro lógico (`estudiante_retirado` + vista `estudiante_activo`).
   - `promote_students` (parseo del grado, clonado de notas y asistencias,
     caso especial 6to primaria → 7mo secundaria).
   - `grados_secciones_sin_asistencia` (día laborable + `dia_sin_clases` + `HAVING`).
   - `reparar_integridad_notas` (notas huérfanas + notas de grado ajeno).
   - `get_dashboard_stats` (combinaciones reales colegio×grado, no catálogo).
   - Huella de la BD (`leer_huella_base` / `escribir_huella_base`).
8. **Per-account DB**: hoy hay **una sola** `school.db` por instalación
   (`migrar_bd_por_cunta_a_unica` unificó las por-correo). Se conserva así.
9. **Snapshot consistente**: `wal_checkpoint(TRUNCATE)` antes de copiar.

**Criterio de aceptación**: la app Go abre un `school.db` existente **sin perder
datos**, aplica las migraciones pendientes y los 3 comandos de prueba
(`get_students`, `save_notas_estudiantes`, `save_asistencia`) devuelven lo mismo
que Tauri sobre la misma base.

**Prueba de equivalencia**: script que compare, sobre la misma BD, la salida JSON
de ~20 comandos en Tauri vs Go. Es la red de seguridad de toda la migración.

---

### Fase 3 — `internal/d1`: sincronización con Cloudflare — **M** ⏳ **ÚLTIMA**

> **DECISIÓN DEL USUARIO (2026-10-20):** el sync con Cloudflare D1 se hace **AL FINAL**,
> y se usará una **base de datos NUEVA** para esta app (no la del proyecto Tauri).
> Es decir: la infra de nube (worker, D1, schoolKey) se crea desde cero; el worker
> `cloudflare-sync/` del proyecto original se adapta, no se reutiliza tal cual.
> Hasta entonces, la app es **local-first**: SQLite es la única fuente de verdad.

**Objetivo**: portar `d1.rs` (1.521 líneas). Es una traducción casi 1:1.

1. Cliente HTTP con `net/http` (timeout 10 s connect / 60 s total).
   Header `X-School-Key: <school_key>`.
2. **Dos cursores**, que son la economía del sync:
   - `last_sync` = reloj del **servidor** (pull, autoritativo).
   - `last_push_sync` = reloj **local** (push). **Nunca** se anula en `reset_device_id`.
3. **Freno de reintentos**: `push_fail_count` + `push_retry_after`, backoff
   `[5,15,30,60,120,240]` min. Con el freno armado: **solo pull**.
   ⚠️ Con el push omitido, `last_push_sync` **no** avanza y
   `clear_all_pending_deletions()` **no** se llama.
4. **Anti-rebote**: tabla `sync_recent_pulls` con TTL 86.400 s.
5. **Reconciliación por clave de negocio** (8 tablas) + `asistencia` por
   `(estudiante_id, fecha)` y `criterio` por `(indicador_id, orden)`:
   **preservar los ids locales** para no romper los FK.
6. Apply del pull en **una transacción** con `PRAGMA foreign_keys=OFF`.
7. `d1_wipe_remote` / `d1_reset_remote` / `d1_restore_from_cloud` (conservando ids remotos).
8. Reserva de bloques de IDs (`d1_id_blocks`).
9. **El cliente TS (`d1SyncService.ts`) se mantiene**: sigue orquestando (coalescing,
   debounce, timers, eventos). Solo cambia la llamada `invoke('d1_sync_all')` por el
   binding Go.

**Criterio de aceptación**: un push completo y un pull completo producen el mismo
resultado que con Rust; el contador de cuota diaria no se dispara; el freno de
reintentos se comporta igual.

**El worker NO se toca** → el contrato HTTP/WS queda igual.

---

### Fase 4 — `internal/drive` + `internal/platform`: archivos, OAuth, sistema — **M**

> **Estado (Windows)**: ✅ portado el bloque **Google Drive / OAuth de escritorio**
> y las primitivas de archivo (`internal/drive/{oauth,browser_windows,files}.go`
> + `internal/api/drive.go`). Comandos implementados: `gd_open_auth_webview`,
> `gd_resolve_browser`, `gd_open_url_browser`, `gd_cancel_oauth`,
> `gd_has_pending_oauth_code`, `gd_wait_oauth_code`, `gd_snapshot_db`,
> `gd_write_temp_db`, `gd_read_file_base64`, `gd_write_file_base64`,
> `gd_delete_backup`, `gd_reload_database`, `gd_create_backup`, `gd_get_backups`,
> `gd_import_db_from_file`, `open_account_db`, `desvincular_cuenta`,
> `gd_salir_app`, `gd_show_notification`, `gd_request_notification_permission`.
> Los 4 comandos de **Android nativo** (`gd_start_native_signin`,
> `gd_take_last_native_result`, `gd_request_drive_token`,
> `gd_take_drive_token_result`) están registrados y devuelven un error
> explícito ("no implementado en Windows"); los implementa la Fase 5 (Kotlin).
> ❌ Falta: la **subida/descarga real a Drive** (API de Drive + refresh token),
> el **keep-awake** y la **auto-actualización** con `pkg/updater`.

1. **Primitivas de archivo** (de Rust a Go): `readFileBase64`, `writeFileBase64`
   (⚠️ **borrar `-wal`/`-shm` antes de sobrescribir** o SQLite reproduce el WAL
   viejo y corrompe la base), `snapshotDb` (con `wal_checkpoint`), `createBackup`,
   `listBackups`, `deleteBackup`, `importDbFromFile` (⚠️ `DROP TABLE d1_config`
   al importar: la identidad de nube del origen no debe viajar).
2. **Servidor OAuth local**: TCP en `127.0.0.1:51733` que captura `code=`.
   En Go: `net.Listen` + `http.Server` en un goroutine.
3. **Apertura del navegador**: `application.Android.OpenURL` en móvil;
   en desktop,候选人 por ruta absoluta (`ProgramFiles`, `LOCALAPPDATA`) + fallback
   al navegador del sistema (Chrome/Edge **no** están en el PATH de Windows).
4. **Polling del código** con timeout de 300 s (el login real tarda: 2FA).
5. **Foco de la ventana**: en Windows, `SetForegroundWindow` está restringido →
   truco `always_on_top(true)` → `focus()` → `always_on_top(false)`.
   En Go, Wails v3 expone `window.Show()`, `window.Focus()`.
6. **Keep-awake**: `golang.org/x/sys/windows` `SetThreadExecutionState`;
   Linux `systemd-inhibit`; macOS `caffeinate`.
7. **Auto-actualización**: `pkg/updater` de Wails v3 en lugar del flujo manual
   NSIS/APK de `updateService.ts`.
8. **Tokens de Drive**: migrar de `localStorage` a
   `application.Mobile.SecureSet` (Keystore en Android). Mejora de seguridad real.

**Criterio de aceptación**: login con Google funciona en Windows y Android;
el respaldo a Drive sube y restaura; el restore no rompe la BD.

---

### Fase 5 — Android nativo — **M**

Wails v3 no tiene JNI: la Activity es Java (`build/android/app/src/main/java/com/wails/app/`).
Se **adaptan** los 14 archivos Kotlin del proyecto original:

| Kotlin original | Destino en Wails v3 | Nota |
|---|---|---|
| `MainActivity.kt` (961 L) | `MainActivity.java` custom en `build/android/` | Se **reduce**: orientación, keep-awake, notificaciones, batería y share ya están en `application.Android.*` |
| `AttendanceNative.kt` (consulta por JNI) | **Reimplementar la consulta en Kotlin** con `android.database.sqlite` | La app puede estar cerrada: Go no está disponible. El SQL es de una vista, se porta tal cual |
| `AttendanceScheduler/Receiver/Boot/Dismiss/Prefs` |Igual, con el `MainActivity` de Wails | AlarmManager + `SCHEDULE_EXACT_ALARM` |
| `LocalBackupScheduler/Receiver/Prefs` | Igual | |
| `DescargasSaver.kt` (MediaStore) | Igual | API 29+ sin permisos |
| `SyncOnConnectWorker.kt` | Igual (WorkManager) | |
| `Logger.kt`, `Rust.kt`, `Ipc.kt`, `RustWebView*.kt` | **Fuera** (son de Tauri) | Wails v3 trae su propio bridge |

Además:
- `applicationId` → `com.keimer.schooltracker`; `namespace` del paquete Kotlin.
- Permisos: `INTERNET`, `ACCESS_NETWORK_STATE`, `POST_NOTIFICATIONS`,
  `SCHEDULE_EXACT_ALARM`, `RECEIVE_BOOT_COMPLETED`, `REQUEST_INSTALL_PACKAGES`,
  `WRITE/READ_EXTERNAL_STORAGE` (≤32).
- `screenOrientation="portrait"` (decisión ya tomada en el proyecto original).
- **Deep link** `schooltracker-auth://callback` en el Manifest (Wails v3 no lo trae).
- **Registro de Activity en el Manifest** de Wails + `FileProvider`.

**Criterio de aceptación**: la app instala y corre en un dispositivo real; la alarma
de asistencia dispara con la app cerrada; los archivos exportados llegan a
Descargas; el share abre el chooser.

---

### Fase 6 — Rediseño visual macOS — **L** ✅ **HECHA**

**Objetivo**: el look del prototipo `asistencia`, sobre el frontend existente.

**Hecho**:

1. ✅ **Tokens macOS** en `App.css` (bloque "Tokens · macOS"): paleta Sonoma
   (light + dark), superficies planas y translúcidas, acentos del sistema.
   Se mantienen los NOMBRES de todas las variables: los usan ~40 componentes.
2. ✅ **Capa macOS del esqueleto** al final de `App.css`: barra lateral, barra
   superior móvil, botones, campos, tarjetas, tablas, modales, toasts, scrollbars.
3. ✅ **Acentos** recoloreados a la paleta del sistema (`theme.ts`): azul por
   defecto + morado/teal/verde/rosa/ámbar.
4. ✅ **Todas las páginas migradas**: `Sidebar`, `MobileTopBar`, `ModalBase`,
   `ConfirmDialog`, `DatePickerGlass` (se fueron los acentos rosa/cian
   hardcodeados), `ModoToggle`, `SelectChip`, `SearchInput`, `BotonMod`,
   `SearchFab`, `WelcomePage`, `DashboardPage`, `EvaluacionesPage`,
   `ConfiguracionPage`, `CategoryTabContent`, `AsistenciaPage`, `NotasPage`,
   `EstudiantesPage`, `AjustesPage`, `NotificacionesPage`, `globales/*` (los 5),
   `modales/ModalNubeD1`, `modales/ModalNubeDrive`, `ajustes/DebugPage`.
5. ✅ **`SelectMac.svelte`** (nuevo): popover propio con checkmark, navegación por
   teclado, cierre por Escape y back de Android. Reemplazó a los `<select>`
   nativos en las 3 páginas principales (37 selectores) y elimina de paso el
   GOTCHA "select fantasma" de Android.
6. ✅ **Cero emojis en la interfaz**: todos los iconos son SVG inline. Donde el
   texto venía de i18n con glifo, se limpia en el punto de uso (`sinEmoji()`),
   sin tocar los locales.
7. ✅ **Shim de light-mode RETIRADO** de `App.css`: ya no queda ninguna página
   con estilos legacy, así que el hack de reescribir estilos inline por atributo
   `style*` es innecesario. El modo claro se ve bien **porque los tokens están
   bien**, no por parches.
8. ✅ **Componentes legacy eliminados**: `FiltersModalAndroid` (sin consumidores
   desde el riel inline) y `GoogleDriveBackup` (no se montaba; el respaldo de
   Drive vive en `ModalNubeDrive`).
9. ✅ **Modo claro y oscuro verificados** con captura de pantalla, sobre la app
   real con datos de SQLite.

**Detalle de los selects**: en `EstudiantesPage` el selector de sexo necesitaba un
id vacío real (`""`), porque con el `placeholder` de `FilterSelect` el id vacío
sería `0` y el filtro devolvería `"0"`, rompiendo el filtrado. Ahí se usa
`SelectMac` directamente.

---

### Fase 5 — Android nativo — **M** ✅ **HECHA**

**Objetivo**: replicar el bloque nativo de Kotlin del proyecto Tauri sobre Wails v3.

**Hecho**:

1. ✅ **Puente JNI propio** (`internal/android`): Wails v3 solo expone un conjunto
   fijo de capacidades, así que el acceso a Java se hace con JNI propio
   (`Java_com_wails_app_SchoolTracker_nativeInit` captura el JavaVM; `callJava`
   invoca `SchoolTracker.call(method, json)` y parsea el sobre
   `{"ok","value","error"}`).
2. ✅ **14 clases Java** en `build/android/app/src/main/java/com/wails/app/`:
   `SchoolTracker` (despachador), `AttendancePending` (la consulta de pendientes),
   `AttendancePrefs/Scheduler/AlarmReceiver/BootReceiver/DismissReceiver/Notifier`,
   `DescargasSaver` (MediaStore), `ShareFile` (FileProvider + PrintManager),
   `RingtonePicker`, `GoogleSignInHelper`, `SyncOnConnectWorker` (WorkManager).
3. ✅ **`queryPendingAttendance` reimplementado en Java** (el original lo hacía por
   JNI de Rust, imposible con la app cerrada en Wails). Traducción literal de
   `db::grados_secciones_sin_asistencia`, **incluido el `NOT EXISTS` de
   `dia_sin_clases`** (a nivel colegio y grado+sección).
4. ✅ **Manifest**: `SCHEDULE_EXACT_ALARM`, `RECEIVE_BOOT_COMPLETED`,
   `WRITE/READ_EXTERNAL_STORAGE` (con `maxSdkVersion`), `REQUEST_INSTALL_PACKAGES`,
   los 3 receivers y `android:screenOrientation="portrait"`.
5. ✅ **Gradle**: `play-services-auth:21.2.0` y `work-runtime:2.10.0`.
6. ✅ **Taskfile arreglado para Windows** (ver `AGENTS.md`): sin `uname`/`ls`/`mkdir`,
   NDK resuelto en la plantilla, `CLANG_EXT=".cmd"` para el compilador, y bindings
   generados sin flags de plataforma.
7. ✅ **Verificado**: `wails3 task android:package` → **BUILD SUCCESSFUL**,
   `bin/school-tracker.apk` (30.6 MB) y el símbolo JNI exportado en el `.so` arm64.

**Detalle de la partitioned**: en Windows el NDK solo trae wrappers `.cmd` (no
`.exe`), y cgo necesita un ejecutable → `CC`/`CXX` apuntan a `...-clang.cmd`.

---

### Fase 7 — Empaquetado, QA y cierre — **M** ✅ **AVANZADA**

**Hecho**:

1. ✅ **Script de paridad Rust ↔ Go** (`scripts/paridad.ps1` + `cmd/paridad/`):
   copia el repo original a `%TEMP%`, genera ahí la referencia Rust (invocando los
   comandos **por el mismo canal IPC que el frontend**), genera el volcado Go con
   el mismo fixture y compara **campo por campo** (el orden de las listas
   importa; `null` ≠ `0`).
   **Resultado actual: 33 invocaciones comparadas, 0 diferencias.**
2. ✅ **3 bugs reales del port** encontrados por la paridad y corregidos:
   - `get_dashboard_detalle` con `tipo: "grado"/"seccion"` **fallaba siempre** en Go
     (`no such column: e.g_id`: el `fmt.Sprintf` pasaba `col` donde iba la columna
     del alumno).
   - Faltaba la rama `"asignatura"` en `get_dashboard_detalle`.
   - `get_grados_by_colegio`/`get_secciones_by_grado_colegio` devuelven los
     grades/secciones **con matrícula** (como el Rust), no el catálogo configurado.
3. ✅ **Updater** (`internal/updater`): `pkg/updater` de Wails v3 + un provider
   propio de releases (acepta el manifiesto de School Tracker y el de la API de
   GitHub). Comandos: `updater_check`, `updater_download`, `updater_install`,
   `updater_cancel`. En Android devuelve el error explícito de que las
   actualizaciones las gestiona Google Play.
   ⚠️ **PENDIENTE PARA EL USUARIO**: cambiar la constante `releaseURL` en
   `internal/updater/updater.go` por la URL real del manifiesto, y publicar en la
   release el **binario puro** (`school-tracker.exe`), no el instalador NSIS
   (el updater reemplaza el binario en ejecución).
4. ✅ **Reportes y exportes** verificados en Windows y Android: PDF de asistencia,
   PDF de calificaciones, instrumentos (PDF + Excel), exportación de estudiantes.
   Se completaron los 2 comandos que faltaban (`estado_base_local`,
   `get_grados_config_by_colegio`).
   Se arregló además el `toBase64` del adaptador: aceptaba solo `Uint8Array` y
   reventaba con las salidas de SheetJS (`XLSX.write(wb, {type:'array'})`).

**Pendiente**: publicar releases, y el cierre definitivo del proyecto Tauri.

---

### Fase 3 (recordatorio) — `internal/d1` — **M** ⏳ **ÚLTIMA**

> Base de datos **nueva** (decisión del usuario). Hasta entonces la app es
> local-first: SQLite es la única fuente de verdad.

---

### Cierre del proyecto Tauri

1. **Windows**: `wails3 task windows:package` → NSIX/MSIX + instalador.
   Iconos y metadatos en `build/windows/`.
2. **Android**: `wails3 task android:build` → APK (prueba) y AAB (Play).
   Firma con keystore por variables de entorno (`ANDROID_KEYSTORE_FILE`, etc.).
3. **CI**: GitHub Actions — ⚠️ el workflow de Android del proyecto Tauri estaba
   **roto** (`Unresolved reference 'exec'` en `BuildTask.kt`): rehacerlo.
4. **QA de paridad**: recorrido completo de las 12 páginas comparando contra la
   app Tauri con la misma BD (el script de equivalencia de la Fase 2).
5. **Cierre**: el repo original ya está congelado; queda archivarlo (tag) y
   documentar que la fuente de verdad pasa a ser este proyecto.

---

## 5. Matriz de compatibilidad Windows / Android

| Capacidad | Windows | Android | Notas |
|---|:---:|:---:|---|
| Shell Wails v3 | ✅ | ✅ | Android: beta, requiere SDK/NDK + JDK 17 |
| WebView | ✅ WebView2 | ✅ WebView del sistema | ⚠️ En Android, `<select>` es popup nativo (GOTCHA) |
| SQLite (Go puro) | ✅ | ✅ | `modernc.org/sqlite`, sin CGO |
| Sync D1 (HTTP) | ✅ | ✅ | `net/http` |
| Sync D1 (WebSocket) | ✅ | ✅ | Se mantiene en TS (`wsSyncService.ts`) |
| Google Drive OAuth | ✅ navegador del sistema | ✅ Google Sign-In nativo / navegador | ⚠️ Google bloquea login en WebView embebida |
| Respaldos en Drive | ✅ | ✅ | |
| PDF / Excel | ✅ | ✅ | Generación 100 % JS |
| Guardar en disco | ✅ diálogo nativo | ⚠️ MediaStore (Kotlin) | Hay que portar `DescargasSaver` |
| Compartir archivo | ✅ | ✅ chooser | `application.Android.ShShare` |
| Notificaciones | ✅ | ✅ | `application.Android.Notify` |
| Alarmas (app cerrada) | ❌ n/a | ⚠️ Kotlin + AlarmManager | Hay que portar el scheduler |
| WorkManager (sync al reconectar) | ❌ n/a | ⚠️ Kotlin | |
| Impresión PDF | ⚠️ | ⚠️ Kotlin `PrintManager` | |
| Secure storage (tokens) | ✅ | ✅ Keystore | Mejor que localStorage |
| Auto-actualización | ✅ `pkg/updater` | ⚠️ manual (APK) | |
| Deep link | ❌ | ⚠️ Manifest custom | Solo para OAuth |

**Veredicto**: **Windows es el camino seguro**; **Android es viable** pero exige
trabajo nativo en Kotlin (alarmas, MediaStore, WorkManager, deep link). El plan lo
trata como una fase propia (Fase 5) para no bloquear Windows.

---

## 6. Riesgos y mitigaciones

| # | Riesgo | Impacto | Mitigación |
|---|---|---|---|
| 1 | El frontend cambia de comportamiento al migrar `invoke` | Alto | Fase 1 con fachada + paridad comando por comando |
| 2 | Pérdida de datos en el port de SQLite | **Crítico** | Script de equivalencia sobre la misma BD; el `.db` es la fuente de verdad |
| 3 | La cuota de D1 se dispara de nuevo | Alto | Portar los dos cursores + el freno **en el primer commit** de la Fase 3, no al final |
| 4 | El WebView de Android difiere del de escritorio | Medio | Nunca usar `<select>` nativo; probar en dispositivo real desde la Fase 1 |
| 5 | `modernc.org/sqlite` no soporta algún SQL usado | Medio | `PRAGMA table_info`, vistas y `IFNULL` sí están soportados; los índices únicos con expresión (`IFNULL(...)`) **no** → hay que reescribir `idx_dia_sin_clases_unica` como columnas generadas o trigger |
| 6 | Wails v3 está en beta | Medio | Fijar la versión (`v3.0.0-beta.34`) y no actualizar a ciegas; el resto de la app no depende de APIs exóticas |
| 7 | El OAuth en Android se rompe | Medio | Navegador del sistema + `schooltracker-auth://` + polling 300 s |
| 8 | La actividad de Kotlin de Wails no cubre los receivers | Medio | `MainActivity` + receivers propios; probar con la app cerrada |
| 9 | El rediseño visual crece sin control | Medio | Tokens + componentes base primero; migrar página por página con comparación visual |
| 10 | Tiempo total alto | Alto | **El rediseño (Fase 6) es paralelizable** con las Fases 2-5 |

---

## 7. Definición de "terminado"

- [ ] `grep -r "@tauri-apps" src/` → 0 resultados
- [ ] `src-tauri/` archivado, `Cargo.toml` borrado
- [ ] La app abre un `school.db` de producción sin pérdida de datos
- [ ] Los 12 comandos de paridad devuelven JSON idéntico al de Tauri
- [ ] Sync D1: push/pull completo y el freno de reintentos verificados
- [ ] Login con Google + respaldo + restore en Windows **y** Android
- [ ] La alarma de asistencia dispara con la app cerrada en Android
- [ ] PDF/Excel se generan y se guardan en ambos sistemas operativos
- [ ] La UI coincide con el prototipo macOS (claro y oscuro, escritorio y móvil)
- [ ] `.exe` instalable en Windows y `.aab` firmable para Play

---

## 8. Orden de ejecución sugerido

```
Fase 0  ✅
   │
Fase 1  ✅  (fachada + despachador; el frontend ya no conoce Tauri)
   │
   ├── Fase 2 (db) ──► Fase 3 (d1) ──► Fase 4 (drive/platform)
   │                                    │
   │                              Fase 5 (Android)
   │
   └── Fase 6 (diseño macOS)  ← paralelizable desde el principio
   │
Fase 7  (empaquetado + cierre)
```

**El orden importa**: la base de datos primero (es la fuente de verdad y todo lo
demás la consulta), el sync después (depende de la BD), el drive después (depende
del snapshot de la BD), Android al final (depende de que el backend esté en pie),
y el diseño en paralelo porque solo toca el CSS.

**Con el despachador de la Fase 1, la Fase 2 es incremental**: cada handler Go que
se registra hace que un comando empiece a funcionar en la UI, sin tocar el
frontend. Se puede avanzar por grupos (catálogos → configuración → estudiantes →
asistencia → notas → dashboard) y ver la app llenándose progressively.

**Estado actual de la Fase 2**:
- ✅ `internal/db/schema.go`: las 26 tablas + índices + la vista `estudiante_activo`,
  transcritas del `init_database()` original.
- ✅ `internal/db/migrate.go`: las 20 migraciones idempotentes (mismo patrón Rust).
- ✅ `internal/db/seed.go`: semilla idempotente (años, cortes, grados, secciones,
  asignaturas, colegio, días de asistencia, calificaciones, multiplicadores,
  3 estudiantes demo).
- ✅ `internal/api/handlers.go`: arranque, configuración, catálogos y estudiantes.
- ✅ `internal/api/dashboard.go`: `get_dashboard_stats` + `get_dashboard_detalle`.
- ✅ `internal/db/attendance.go` + `internal/api/attendance.go`: **los 13 comandos
  de asistencia**, con test end-to-end (`internal/db/attendance_test.go`).
- ✅ `internal/db/grades.go` + `internal/api/grades.go`: **los 19 comandos de notas,
  indicadores y criterios**, con test (`internal/db/grades_test.go`).
- ✅ `internal/db/catalog.go` + `internal/api/catalog.go`: **los 37 comandos del CRUD
  de catálogos** (add/update/delete/set_active de año, corte, asignatura, colegio,
  grado y sección; `set/delete_colegio_grado`; assign/unassign de asignaturas por
  colegio y grado; `check_category_dependencies`; `delete_category_force` y
  `delete_category_force_batch`), con 8 tests (`internal/db/catalog_test.go`).
- ✅ `internal/db/students.go` + `internal/api/students.go`: **los 10 comandos de
  alumnos** (alta, edición, **retiro lógico**, reactivación, impacto, promoción
  y colegios secundarios), con 3 tests (`internal/db/students_test.go`).
- ✅ `internal/db/appcmds.go` + `internal/api/appcmds.go`: **los 17 comandos de
  nivel de aplicación** (plantillas de instrumentos, respaldo local rotado, huella
  de la base, reinicios, reparación de integridad de notas, exportación completa
  para el sync y primitivas de archivo), con 9 tests (`internal/db/appcmds_test.go`).
- ✅ **Auditoría de defaults** (`internal/db/defaults_test.go`): la escala
  cualitativa, los multiplicadores, los flags `cualitativo` y los catálogos
  coinciden **exactamente** con el original. Se corrigieron 6 divergencias:
  años lectivos, nombres de grados, las 12 asignaturas, `grado_asignatura`
  cartesiano, la migración de ids viejos y `update_grade_config` /
  `update_multiplicador` (que no existían).
- ✅ `indicador.instrumento`: `DEFAULT 'general'` (como el original) + el
  backfill a `'escala'` solo para las filas históricas.
- ⬜ Falta: **Drive/OAuth** (Fase 4), la **plataforma nativa de Android**
  (Fase 5) y el **sync D1** (Fase 3, con base nueva).

### Correcciones al original que el port ya aplicó

El port no es una copia ciega: en tres casos el original tenía **bugs** que
rompían la functionality, y el Go los corrige (documentado aquí para que no se
reviertan por "fidelidad"):

| Original (Rust) | Go (aquí) | Por qué |
|---|---|---|
| `delete_colegio` **no** dejaba tombstone | sí lo deja (`tabla='colegio'`) | sin tombstone el borrado nunca llegaba a la nube: los equipos se resucitaban el colegio |
| `update_colegio` exigía `tipo`, que el frontend no manda | `tipo` opcional (si falta, conserva el actual) | en Tauri el comando fallaba siempre |
| `update_colegio_order` recibía `Vec<CategoryItem>` pero el frontend manda ids | acepta las dos formas | en Tauri `item.id` era `None` y **no reordenaba nada** |
| `promote_students` clonaba con el mismo `codigo` (que es `UNIQUE`) y nunca borraba el original | **mueve** al alumno: clona con código temporal, copia notas/asistencias, borra el original y devuelve el código | la promoción **fallaba siempre** por violación de `UNIQUE` (la transacción revocaba entera) |

Además, el original corre con `PRAGMA foreign_keys = OFF` (default de `rusqlite`),
así que sus borrados de catálogo no disparaban cascadas. La base Go se abre con
`foreign_keys = ON`, así que los borrados de catálogo se envuelven en `withFKOff`
(`internal/db/catalog.go`) para **reproducir el comportamiento original**.

### Verificación de asistencia (hecha)

La pantalla de Asistencia quedó **operativa de punta a punta** contra SQLite:

- El filtro (colegio · grado · sección · mes) carga la grilla real.
- `save_asistencia` → UPSERT con `ON CONFLICT(estudiante_id, fecha)`.
- `delete_asistencia_batch` → borra **y deja el tombstone** en
  `sync_pending_deletions_asistencia` (en la misma transacción).
- `get_asistencia_rango` → formato `"fecha:estado"` + observaciones.
- `get_dias_sin_clases` excluye por colegio **y** por grado+sección.
- `get_grados_secciones_sin_asistencia_hoy` → la consulta compartida con la
  alarma nativa.
