# PLAN - School-year period (start / end dates) for the attendance engine

Goal: let the teacher configure **when the school year starts and ends** from the
*Año Lectivo* catalog (Ajustes > Académico > Año Lectivo). Outside that window the
app must **stop asking for attendance** (dashboard pending list, notifications and
the native Android alarm), so January / December / holidays are quiet again.

The period is **global for every school** (not per colegio).

> Language note: this file is a project doc, so it follows the AGENTS.md rule
> ("all new code, comments, identifiers, docs and UI strings in English").
> User-facing strings live in `frontend/src/lib/locales/es.ts` (source of truth)
> and `en.ts`.

---

## 1. State of the repo right now (must be fixed first)

A previous attempt implemented the feature with **new columns on `ano_lectivo`**.
That approach is broken for sync and is being replaced:

| File | Current state | Action |
|---|---|---|
| `internal/db/periodo_lectivo.go` | Reads/writes `ano_lectivo.fecha_inicio` / `.fecha_fin` | **Rewrite** to use `app_settings` |
| `internal/db/migrate.go` | `addColumnIfMissing(conn, "ano_lectivo", "fecha_inicio"/"fecha_fin", "TEXT")` | **Remove** that block (the columns are not used anymore) |
| `internal/db/schema.go` | Already clean (no such columns) | nothing |
| `internal/db/attendance.go` | Filter already inserted in `GradosSeccionesSinAsistencia` (calls `AnioLectivoEnPeriodo`) | **Keep**, only adapt if the helper signature changes |

Everything else (API commands, UI, Java mirror, i18n) is **not written yet**.

---

## 2. Design decisions (read this before touching code)

### 2.1 Where the period is stored: `app_settings`, not new columns

**Never add columns to `ano_lectivo`.** The D1 worker only knows the columns of
the sync manifest (`internal/syncschema` -> kit
`D:\Mis Proyectos\Core Station\Cloudflare D1\go\syncengine`, `example/school/schema.go`):

```
{Name: "ano_lectivo", ..., WireCols: []string{"id","nombre","activo","cualitativo","updated_at"}}
```

* push: the worker builds the INSERT from `t.cols` only -> extra local columns
  never travel to the cloud;
* pull: the worker returns only `t.cols` and the client does
  `INSERT OR REPLACE INTO ano_lectivo (...)` -> extra local columns are **wiped**
  on every pull.

`app_settings` **is** in the manifest (`WireCols: key, value, updated_at`,
`Restored: true`), so it travels and is restored from the cloud. It is already
used for global settings (`main` blob, `attendance` row), so this is the
established place for this kind of setting.

### 2.2 One row per school year, keyed by NAME (never by id)

```
key   = "ano_lectivo_periodo:" + <nombre del año lectivo>     e.g. ...:2026
value = {"inicio":"2026-02-01","fin":"2026-12-18"}             (JSON, TEXT)
```

* The key must use the **name**: local ids diverge between devices (that is why
  the protocol reconciles `ano_lectivo` by `nombre`).
* **Never DELETE the row.** The protocol has no tombstone for `app_settings`
  (`sync_pending_deletions.registro_id` is INTEGER, the key is TEXT), so a local
  delete does not travel and the next pull resurrects the row. To clear a period,
  write `{"inicio":"","fin":""}` and treat it as "not configured".
* An empty period means *no restriction for that year* (fail-open).

### 2.3 Evaluation rule (the core of the feature)

For a given date `F` (ISO `YYYY-MM-DD`):

```
Y = calendar year of F  (F[0:4])

if there is no ano_lectivo named Y              -> F is a SCHOOL DAY   (no restriction)
if that ano_lectivo has no period configured   -> F is a SCHOOL DAY   (no restriction)
otherwise                                       -> F is a SCHOOL DAY iff F is inside [inicio, fin]
```

* Interval is **inclusive** on both ends.
* Empty `inicio` only -> "from that date on"; empty `fin` only -> "until that date";
  both empty -> not configured (no restriction).
* **Fail-open by design**: a year that was never configured never blocks the app.
  An existing install (no rows at all) behaves exactly as today.
* The rule is **independent of the active school year**. The active year already
  decides *which students* are queried (`e.ano_lectivo_id = (SELECT id FROM
  ano_lectivo WHERE activo = 1)` in `internal/db/attendance.go`); the period
  decides *which dates* are school days.

Example (typical Colombian calendar):

| Año | Period | 2026-01-15 | 2026-06-15 | 2026-12-25 | 2027-01-10 | 2027-06-15 |
|---|---|---|---|---|---|---|
| 2026 | 2026-02-01 .. 2026-12-18 | not a school day | school day | not a school day | n/a | n/a |
| 2027 | 2027-02-01 .. 2027-12-18 | n/a | n/a | n/a | not a school day | school day |
| 2028 | *not configured* | - | - | - | - | school day (no restriction) |

### 2.4 What the period does NOT do

* It must **not** block recording attendance. `get_asistencia_estudiantes`,
  `save_asistencia` and the whole Asistencia page stay untouched: the teacher must
  still be able to register a day that was missed. The filter applies only to the
  "who owes me attendance" queries.
* It does not replace `colegio_dias_asistencia` (per-colegio weekdays) - that is a
  different, complementary mechanism.

### 2.5 Where the filter is applied (Go)

`internal/db/attendance.go` -> `GradosSeccionesSinAsistencia()` is the single
implementation used by:

* `get_grados_secciones_sin_asistencia_hoy`
* `get_pendientes_asistencia_filtrados` (used by `avisarPendientesAlAbrir`)
* `get_dashboard_attendance_report` -> `GetDashboardAttendanceReport()`

The filter is already inserted there (calls `AnioLectivoEnPeriodo`); keep that
call site.

### 2.6 The Java mirror (mandatory)

`build/android/app/src/main/java/com/wails/app/AttendancePending.java` is a
"TRADUCCION LITERAL" of the Go query and runs **with the app closed** (the native
Android alarm). It must apply the **exact same rule**, reading the same
`app_settings` rows from the same `school.db`:

```java
// anio = fecha.substring(0, 4)
SELECT s.value FROM ano_lectivo a
  JOIN app_settings s ON s.key = 'ano_lectivo_periodo:' || a.nombre
 WHERE a.nombre = ?          // anio
```
* no row -> school day (no restriction);
* row with `{"inicio":"","fin":""}` -> school day (no restriction);
* otherwise compare the ISO strings (`inicio <= fecha <= fin`).

`org.json.JSONObject` is already imported in that file.

This file exists **only** in `build/android/app/src/main/java/com/wails/app/`
(it is not part of the `build/android/custom/` snapshot list of
`scripts/android-assets.ps1`, so `wails3 update build-assets` does not touch it).

---

## 3. Backend (Go)

### 3.1 `internal/db/periodo_lectivo.go` (rewrite)

Keep the exported names that the rest of the code already uses:

```go
type PeriodoAnoLectivo struct {
    Inicio string `json:"inicio"`   // 'YYYY-MM-DD', "" = no lower bound
    Fin    string `json:"fin"`      // 'YYYY-MM-DD', "" = no upper bound
}
```

New/changed API:

| Function | Behaviour |
|---|---|
| `AnioLectivoEnPeriodo(conn, fecha) (bool, error)` | the rule of section 2.3. **Keep this name/signature** (`attendance.go` already calls it). |
| `ObtenerPeriodoAnoLectivo(conn, nombre) (PeriodoAnoLectivo, bool, error)` | reads + parses the `app_settings` row. `bool` = "configured" (false when the row is missing or both dates are empty). |
| `GuardarPeriodoAnoLectivo(conn, nombre, inicio, fin string) error` | validates and writes the row (upsert, `updated_at = datetime('now')`). Never deletes. |
| `ListarPeriodosAnoLectivo(conn) (map[string]PeriodoAnoLectivo, error)` | every configured period, keyed by año name (for the UI). |

Implementation notes:

* Key prefix constant, e.g. `const prefijoPeriodoAno = "ano_lectivo_periodo:"`.
* Parse with `encoding/json` into `PeriodoAnoLectivo`.
* SQL for the rule (single query, it also checks that the año exists):

```sql
SELECT s.value
  FROM ano_lectivo a
  JOIN app_settings s ON s.key = 'ano_lectivo_periodo:' || a.nombre
 WHERE a.nombre = ?            -- calendar year of the date
```
  `sql.ErrNoRows` -> school day (no restriction).
* `Contiene(fecha)` on the struct: inclusive, empty bound = unbounded.
* Validation on save: `nombre` not empty; each date either empty or a **valid
  ISO date** (`time.Parse("2006-01-02", s)` plus a re-format check so `2026-2-1`
  is rejected); `inicio <= fin` (string compare is fine for ISO dates).
* Write with `INSERT INTO app_settings (key, value, updated_at) VALUES (?,?,datetime('now')) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`.

### 3.2 API commands (`internal/api/`)

New file `internal/api/periodo.go` (or next to the other catalog commands in
`internal/api/catalog.go`) - register them on the `Service`:

| Command | Args | Result |
|---|---|---|
| `get_periodos_ano_lectivo` | - | `[]struct{ Nombre string "json:\"nombre\""; Inicio string "json:\"inicio\""; Fin string "json:\"fin\"" }` - **one entry per existing `ano_lectivo`**, empty strings when that year has no period. |
| `set_periodo_ano_lectivo` | `{nombre, inicio, fin}` | `null`; validates (see 3.1). Empty `inicio`+`fin` clears the period (writes the empty JSON, never deletes). |

* Use the existing helpers of the package: `db.Default()`, `Decode(args, &a)`,
  `StringArg` when needed.
* Return a Go error with a readable Spanish-free message (the UI shows its own
  localized toast).

### 3.3 Dashboard report (`internal/db/attendance.go`)

`DashboardAttendanceReport` currently exposes `hasWorkingDay` + `gaps`. Add:

```go
EnPeriodoLectivo bool `json:"enPeriodoLectivo"`
```

Set it with `AnioLectivoEnPeriodo(conn, fecha)` so the frontend can tell
"it is Sunday" apart from "we are outside the school-year period".

### 3.4 Sync

The frontend marks the change dirty (see 4.4): `onDataChange("app_settings")`.
`app_settings` is already in `dirtyTracker.ts`'s `ALL_TABLES`, so no change is
needed there.

**Do not touch the sync-kit** (`D:\Mis Proyectos\Core Station\Cloudflare D1\...`):
no protocol change is required, and `internal/syncschema`'s
`TestManifestMatchesKitWorker` must keep passing.

---

## 4. Frontend

### 4.1 `frontend/src/svelte/CategoryTabContent.svelte` (small, additive change)

The catalog is generic (1211 lines) and is used by 7 catalogs. Add an **optional
per-row snippet** so a catalog can inject its own controls into a row:

```ts
// props
rowExtra?: Snippet<[CategoryItem]>;
```

Render it inside the `.cat-item` row (before `.cat-item-acc`, so it lands before
the action buttons). Keep it optional: the other catalogs do not pass it and
must not change at all.

Styling: the row is `display:flex`; on narrow screens the extra control should
wrap to a second line (`flex-wrap: wrap` on the row or on a wrapper div) - do not
break the existing layout of the other catalogs.

### 4.2 `frontend/src/svelte/configuracion/catalogos/AnoLectivo.svelte`

Today it only delegates to `CategoryTabContent`. It becomes the owner of the
period UI:

* `onMount`: load the periods (`get_periodos_ano_lectivo`) and keep them in
  `$state` (`Record<string, {inicio: string, fin: string}>`).
* Pass `rowExtra` to `CategoryTabContent` with a button per año (icon + short
  summary such as `1 Feb - 18 Dec` or `sin periodo`).
* The button opens a **modal** (`ModalBase`, which already uses `portalToBody`)
  with:
  * `DatePickerGlass` for the start date and for the end date (`bind:value`,
    ISO `YYYY-MM-DD`),
  * `Guardar` / `Cancelar` buttons.
* On save: `bridge.invoke("set_periodo_ano_lectivo", {nombre, inicio, fin})`,
  then refresh the local map and `onDataChange("app_settings", {immediate:true})`.
* Show a toast on error (same pattern as `CategoryTabContent`: `bridge.emit("show-toast", ...)`).

**UI gotcha (important):** the `DatePickerGlass` popup is `position:absolute`
inside a `position:relative` root. Any ancestor with `overflow:hidden` /
`overflow:auto` **clips the calendar popup** (`.cat-card` has `overflow:hidden`,
and `ModalBase`'s `.mb-cuerpo` has `overflow-y:auto`). Options, in order of
preference:

1. mount the picker inside the `ModalBase` (portal to body) and bind its
   `abierto` prop to remove/adjust the scroll container while it is open (the
   component documents that prop for exactly this);
2. if that still clips, fall back to two `SelectMac` (Mes / Dia) pairs and build
   the ISO date from the año name - no popup, no clipping, and it reads exactly
   like how a teacher thinks ("del 1 de febrero al 18 de diciembre").

Never use a native `<select>` and never a native `<input type="date">`.

### 4.3 `frontend/src/svelte/ConfiguracionPage.svelte`

The Año Lectivo section already renders an extra note (`anoLectivoHeader`
snippet, lines ~339-356). Extend that note (or add one line) to explain the new
feature in one sentence, e.g. "Outside the school-year period the app does not
ask for attendance."

### 4.4 i18n (`frontend/src/lib/locales/es.ts` + `en.ts`)

`es.ts` is the source of truth (`Clave = keyof typeof es`); `en.ts` is
`Record<Clave, string>`, so **both files must end up with exactly the same
keys** or the build breaks. Proposed new keys:

| Key | es | en |
|---|---|---|
| `cfg.anio.periodo.titulo` | Periodo del año lectivo | School-year period |
| `cfg.anio.periodo.boton` | Configurar periodo | Set period |
| `cfg.anio.periodo.desc` | Fuera de este rango no se piden asistencias (enero, diciembre, vacaciones). | Outside this range the app does not ask for attendance (January, December, holidays). |
| `cfg.anio.periodo.inicio` | Inicio | Start |
| `cfg.anio.periodo.fin` | Fin | End |
| `cfg.anio.periodo.sinPeriodo` | Sin periodo | No period |
| `cfg.anio.periodo.resumen` | {a} - {b} | {a} - {b} |
| `cfg.anio.periodo.guardado` | Periodo actualizado | Period updated |
| `cfg.anio.periodo.error` | No se pudo guardar el periodo | Could not save the period |
| `cfg.anio.periodo.invalido` | Revisa las fechas: el inicio no puede ser posterior al fin. | Check the dates: the start cannot be after the end. |
| `dash.pending.fueraPeriodo` | Hoy no es día lectivo: no se piden asistencias. | Today is not a school day: no attendance is requested. |

Reuse `comun.cancelar`, `comun.guardar`, `comun.cerrar`.

### 4.5 `frontend/src/svelte/DashboardPage.svelte`

`AttendanceReport` (line ~41) gains `enPeriodoLectivo: boolean`. In `pendingWork`
(line ~78) show `dash.pending.fueraPeriodo` (info color) when the report exists
and `enPeriodoLectivo === false`, instead of the generic "no school day" message.

---

## 5. Java (Android native alarm)

`build/android/app/src/main/java/com/wails/app/AttendancePending.java`:

* inside `query(...)`, right after the weekday column is resolved, apply the
  period rule and return an empty JSON array when the date is not a school day;
* add a private helper `enPeriodoLectivo(SQLiteDatabase db, String fecha)` with
  the SQL and the logic of section 2.6;
* keep the file's "TRADUCCION LITERAL" comment style: update it to mention the
  school-year period check.

Nothing else is needed: `AttendanceAlarmReceiver` already asks
`AttendancePending.query(...)` and stays silent when the result is empty.

---

## 6. Tests

`internal/db/periodo_lectivo_test.go` (new):

1. no period configured -> `AnioLectivoEnPeriodo` is `true` for any date;
2. period 2026-02-01..2026-12-18 -> `false` for 2026-01-15 and 2026-12-25,
   `true` for 2026-06-15;
3. a year with no period (2028) -> `true` for 2028-06-15 (fail-open);
4. `GuardarPeriodoAnoLectivo` rejects `inicio > fin` and malformed dates, and
   stores/updates the row in `app_settings` (assert the row exists and that a
   "clear" writes `{"inicio":"","fin":""}` instead of deleting it).

`internal/api/handlers_test.go` style: add the two new commands to the
"smoke list" of registered commands if such a list exists.

---

## 7. Verification

```bash
go build ./internal/... .          # `go build ./...` fails on build/ios (pre-existing)
go vet ./internal/db/ ./internal/api/
go test ./internal/db/ ./internal/api/
cd frontend && npx svelte-check --tsconfig ./tsconfig.json   # 0 errors
cd frontend && npm run build
cd build/android && cmd.exe /c "gradlew.bat assembleDebug --offline --no-daemon -Dorg.gradle.jvmargs=-Xmx4096m"
```

`wails3 task android:build` does not work in this environment (`tail` is missing
in the Taskfile's POSIX shell); use the `gradlew.bat` command above.

---

## 8. Gotchas / non-goals

* **Do not commit** (AGENTS.md): no `git add`, `git commit`, `git push`.
* Do not edit `frontend/bindings/**` or generate Android Java.
* Do not modify the sync-kit; no manifest / worker change is needed.
* Do not add columns to `ano_lectivo` (see 2.1) and do not DELETE `app_settings`
  rows (see 2.2).
* `reset_local_database` wipes `app_settings` (only `d1_config` and `app_meta`
  survive) -> the period is lost locally after a reset; it comes back with
  `restore_from_cloud` (the table is `Restored: true` in the manifest). This is
  acceptable, but mention it in the release notes.
* The period only silences the *requests*; the teacher can always register
  attendance for any date.
* The rule is duplicated in Go and Java on purpose: they must stay in sync, so
  change both in the same commit and keep the comments explicit.
