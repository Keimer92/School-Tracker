# AGENTS.md — School Tracker (Go + Wails v3)

Operational guide for agents. The migration to Go + Wails v3 is complete; the
architecture that resulted is described right here. The cloud-sync protocol
lives in the `sync-kit` repo (see "D1 sync invariants").

> `D:\Mis Proyectos\Tauri\School Tracker` (Tauri 2 + Rust) is the **read-only
> reference** for defaults and behavior. Never edit it.

## Non-negotiable rules

- **macOS design system everywhere.** Tokens live in
  `frontend/src/styles/variables.css` (the modular sheets are imported by
  `src/app.css`). Never hardcode colors, radii,
  shadows or fonts; always support light and dark. Translucent surfaces use
  `backdrop-filter: var(--blur)` + `1px solid var(--border)`.
- **No emojis as icons** — inline SVG (`fill="none"`, `stroke="currentColor"`,
  `stroke-width="1.7"`). Where i18n strings carry a glyph, strip it at the call
  site with `sinEmoji()`; never edit the locales for that.
- **Never a native `<select>`** (Android closes modals on the ghost click): use
  `SelectMac`, `SelectChip` or `FilterSelect`. Multi-select is chips/toggles,
  never checkboxes.
- **Modals** mount with `portalToBody` (see GOTCHA 2). Close with
  `onpointerdown` + `e.target === e.currentTarget`, never `onclick` +
  `stopPropagation`.
- **No `transform` on `:hover`** (no bounce); only color/border/shadow.
  `:active` may sink 1px.
- **Buttons**: `.btn-mac` + tone variant (`.btn-primary`…). Page action buttons
  are 42px on desktop, compact on phones. No inline colors/radii for buttons.
- **One button language, no per-page button styles.** Every action bar/rail is
  built from the shared components, never from a page-local button class:
  - **Desktop action rails** → `BotonMod` (`icono` + `etiqueta` + `tono` +
    `compacto`) in `Notas`, `Asistencia`, `Estudiantes` and any new page.
    Icons travel as the historical emoji prop and `BotonMod` maps it to inline
    SVG — add the glyph to its `ICONOS` map instead of inlining an SVG.
  - **Android action rails** → `.rail-btn` + tone (`azul`, `verde`, `rojo`,
    `ambar`, `violeta`, `info`, `icono`) from `styles/utilities.css`.
  - **Forms, dialogs and settings cards** → `.btn-mac` + tone. There is no
    filled/solid primary: `.btn-primary` is outline + accent text.
  Never reintroduce `dbg-btn`, `pl-btn*`, `cc-btn-primario`, `cc-btn-sec`,
  gradient fills, JS-driven hover (`onmouseenter` mutating `style`) or
  `translateY` lift on a button. If a page needs a new tone, add it to the
  shared classes, not to the page.
  - **One label per button.** No secondary line under the text — no dates, no
    counts, no "November 2026". `BotonMod` has no `sub` prop on purpose; that
    detail belongs in the button's `title` or in the page body. Do not
    hand-roll a second `<span>`/`<small>` inside a button to bring it back.
- **i18n**: `src/lib/locales/es.ts` is the source of truth
  (`Clave = keyof typeof es`); `en.ts` is `Record<Clave, string>`, so a missing
  key breaks the build. `t()` must be `$derived`, never `const`. Do not
  translate user data (grade/section/subject/student names), enums or
  PDF/Excel headers.
- **Language**: all new code, comments, identifiers, docs and UI strings in
  English. The Spanish UI copy lives in `es.ts` only (existing Spanish
  identifiers/comments in untouched files may stay).
- **No commits.** Never `git add`, `git commit` or `git push`. Never commit
  `*.db`, `*.sqlite`, `*.key`, credentials or tokens.
- **Do not hand-edit** `frontend/bindings/**` (regenerate with
  `wails3 generate bindings -ts -clean=true`) or generated Android Java.
- **Never use PowerShell `Set-Content`/`Get-Content` on UTF-8** (mojibake, BOM,
  control chars). Use
  `[System.IO.File]::ReadAllText($p)` + `[System.IO.File]::WriteAllText($p, $t, (New-Object System.Text.UTF8Encoding($false)))`.

## Stack & structure

| Layer | Tech |
|---|---|
| Shell | Wails v3 (beta.34), Go 1.26+ |
| Frontend | Svelte 5 runes + TS + Vite 7 |
| DB | SQLite via `modernc.org/sqlite` (pure Go, no CGO) |
| Cloud | Google Drive OAuth + Cloudflare D1 (HTTP/WebSocket) |
| Export | `jspdf` + `jspdf-autotable` + `exceljs` (frontend only) |
| Style | CSS tokens, no UI framework |

```
main.go                      window/services/plugins
internal/db                  schema, migrations, CRUD, backup, seed
internal/d1                  sync tests only (engine moved to sync-kit); glue stays in api
internal/syncschema          facade over the kit registry (specs live in sync-kit)
internal/drive               OAuth, refresh, list/upload/restore
internal/platform            paths, browser, insets, deep link
internal/backup              local/snapshot/scheduled backup
internal/api                 command dispatcher (one registry)
scripts/                     curriculum-criteria, publicar-release, parity, android helpers
cloudflare-sync/             LEGACY worker + ops scripts (rollback only); live source is sync-kit
build/                       Windows/macOS/Linux/Android/iOS assets
frontend/src/styles/         design tokens (variables.css) + hojas modulares
frontend/src/lib/            services, stores (.svelte.ts), i18n, exports
frontend/src/components|svelte/
```

## Commands

```bash
wails3 task dev                 # dev with hot reload
wails3 build                    # binary for current platform
wails3 generate bindings -ts -clean=true
cd frontend && npx svelte-check --tsconfig ./tsconfig.json
cd frontend && npm run build
go build ./... && go vet ./...
wails3 task android:build|install
wails3 task android:snapshot-assets|restore-assets|check-assets
node scripts/curriculum-criteria.mjs export --all    # teacher criteria workbook per grade
node scripts/curriculum-criteria.mjs import <xlsx>   # merge criteria into the curriculum JSON
node scripts/curriculum-criteria.mjs watch           # import every workbook save automatically
node scripts/publicar-release.mjs --version x.y.z --exe bin/school-tracker.exe [--dry-run]
node scripts/release.mjs --notes "…"            # mirrors + build + publish + verify

# Cloud side (sync-kit; D:\Mis Proyectos\Go + Wails v3\Compass Go UX\kit-d1)
cd <kit>/worker/instances/school-tracker
node <kit>/scripts/build-instance.mjs school-tracker     # template -> src/**
node <kit>/scripts/provision.mjs --dir . --dry-run       # plan D1/KV/key
node <kit>/scripts/generate-key.mjs --dir .              # issue a .key file
node <kit>/scripts/admin.mjs --dir . list                # admin CLI (needs SYNC_ADMIN_ID_TOKEN)
npx wrangler deploy                                      # the LIVE worker
```

Windows helper: double-click `curriculum-criteria.bat` (same as `watch`, plus
dependency checks and startup sync of workbooks saved earlier).

## Architecture

- **Go services, no loose commands.** Everything is registered in
  `internal/api` behind `ApiService.Call`:
  `bridge.invoke("get_students", args)` → handler → `internal/db|d1|drive`.
  Porting a command = adding a handler; the frontend does not change.
  Services return typed structs, never `map[string]any`.
- **One TS facade.** Only `src/lib/bridge/` imports `@wailsio/runtime`.
  `bridge.invoke/emit/on/dialog` expose the same shape as the old Tauri API.
- **Events**: Wails v3 has **no JS→JS bus**. `Events.Emit` goes JS→Go and
  `Events.On` only receives Go events. `bridge.ts` keeps a local bus
  (`emitLocal`/`onLocal`) and the adapter subscribes to **both** sources. Always
  use `bridge.emit`/`bridge.on` for new events.
- **Deep links**: `schooltracker://conectar?key=&worker=`. Android emits
  `schooltracker:deeplink` after page load; desktop reads argv
  (`get_pending_deep_link`). Entry point: `src/lib/deepLink.ts`.
- **User avatars are local, per email.** `src/lib/userAvatar.ts` owns the 58
  images in `src/assets/avatars` (bundled by `import.meta.glob`) plus an
  optional image from the device, stored as a dataURL in `localStorage` under
  `school-tracker-user-avatar:<email>` (never in the DB, never synced). Every
  shell (Welcome, wizard, Sidebar, `AdminProfileSheet`, `MobileTopBar`,
  `AdminAccounts`) renders with `getUserAvatarSrc(email)` → Google `perfil.foto`
  → initials, and listens with `onAvatarChange`. Editing always goes through
  `AvatarPickerModal` (`src/svelte/modales`), a wide 660×720 dialog that wraps
  `AvatarPicker`; never embed the picker inline in a narrow form or dropdown.
- **Catalogs are global and live in the school modal.** `asignatura`, `grado`
  and `seccion` are shared by every school, and they have **no settings page of
  their own**: `ColegioConfigModal` (⚙️ on each Colegio row) is the only place
  to create, rename, delete, assign and activate them. Do not re-add
  `asignaturas` / `grados` / `secciones` to `SETTINGS_SECTIONS`. Deleting a
  catalog row always goes through `src/lib/catalogDelete.ts`
  (`check_category_dependencies` → confirm → `delete_category_force`), never
  through the plain `delete_*` commands. The grade and section switches there
  are a **reflection of the data** (`get_colegio_uso` over `estudiante_activo`),
  not a preference: `colegio_grado.activo` is a legacy column no page reads.
  Grades are filtered by the school's `tipo` (1–6 / 7–11), so the wizard never
  mixes both levels in one school.

## Curriculum criteria workbooks

Units/indicators come from the official curriculum JSON; criteria are captured
with an Excel workbook filled by teachers (no programming knowledge required).

- **Files**: `scripts/curriculum-criteria.mjs` (tool), `curriculum-criteria.bat`
  (Windows double-click helper), `docs/curriculum-criteria.md` (full format).
  Workbooks live in `curriculum-criteria/<Subject>/<Grade>.xlsx` and are
  **git-ignored**.
- **Units/indicators JSON**: `frontend/src/lib/curriculum/<Subject>/<Grade>.json`,
  extracted from the official mallas PDFs. The master prompt used for the
  extraction is kept in `Prompt Generacion json para unidades e indicadores.md`
  (root) — re-run it only when a new grade/subject has to be added.
- **Flow**: `export --all` → teachers fill `Criterio 1..3` + `Pts 1..3` → merge
  with `import <xlsx>`, or leave `watch` (or the `.bat`) running so every save is
  imported. On startup `watch` applies workbooks whose `.xlsx` is newer than the
  matching `.json`; older workbooks are never re-applied.
- **Workbook layout**: one row per indicator, ordered by unit and `orden`. The
  first five columns (Corte, Unidad, Nombre de la unidad, Indicador, Descriptor)
  are read-only because they come from the study plan; `Instrumento` is a
  dropdown; the `Instrucciones` sheet is Spanish and teacher-facing.
- **Validation before writing**: max 3 criteria, integer points 0–20, sum ≤ 20,
  empty points default to 7/7/6, all-blank criteria leave the indicator
  untouched. Any invalid row aborts the whole import with the row number and
  writes nothing. A changed descriptor is ignored with a warning.
- **JSON shape**: touched indicators gain
  `criterios: [{ orden, descripcion, puntajeMaximo }]`; the file keeps its key
  order and is only rewritten when its content actually changes.
- **Runtime sync**: `EvaluacionesPage.svelte` matches official
  `criterios[].orden` against the DB criteria when grade/subject/period load and
  updates `descripcion`/`puntajeMaximo` only when the official description is
  non-empty (partial workbooks never wipe app-configured criteria). It marks
  `onDataChange("criterio")` so D1 sync sees it. `instrumento` is stored in the
  JSON but not auto-applied to the DB; Notas still chooses the template.
- **Build caveat**: the JSON is bundled into the binary/APK. `watch` helps while
  editing with `wails3 task dev`; installed app builds only show new criteria
  after `wails3 build` and a new release.

## Design system essentials

- Tokens include `--surface`, `--blur`, `--radius-sm/default/lg`, `--shadow*`,
  `--primary-color`, `--success/--warning/--danger/--info/--purple`.
- **Global solidity**: the Settings slider writes `--ui-solid` (via
  `applyUiOpacity()`); panel tokens ramp from a translucent tone to the same
  color opaque. New translucent surfaces must use those tokens, not fixed alpha.
  Exception: the transparency card (`SettingsCard solid`), always opaque.
- **Compact desktop toolbar (1025–1799px)**: `styles/components.css` overrides
  toolbar tokens on `.sticky-filters`; do not add per-page media queries or
  fixed-width spacers inside action groups.
- **Filters in rows of three** (`filter-rows-three`) in Notas/Asistencia;
  ≤768px → 2 columns, ≤400px → 1.
- **Sidebar Settings**: desktop = side submenu; <769px = drawer submenu.

## Gotchas that already caused production bugs

1. **D1 quota** (100k rows/day, a full push is ~8k). Never null
   `last_push_sync` except `wipe_remote`, `reset_remote`, `restore_from_cloud`
   or `full=true`. `d1_reset_device_id` touches only `device_id` + `last_sync`.
   A failed push does **not** advance its cursor. With the retry brake armed
   (`push_fail_count`/`push_retry_after`, 5–240 min) sync does **only pull**;
   `force=true` only for manual buttons.
2. **`position: fixed` inside `backdrop-filter`/`transform` ancestors** gets
   trapped → mount modals/toasts with `portalToBody`.
3. **Android native `<select>`** re-dispatches a synthetic click into the modal
   background and closes it → `SelectMac` + `onpointerdown` guard.
4. **Google blocks OAuth in WebViews.** Desktop: system browser + real HTTP
   server on `127.0.0.1:51733` **and** `[::1]`, return the `?error=` value, bring
   the window to front (always-on-top → focus → off). Android: native sign-in
   (Play Services).
5. **"Is this a phone?", never "is this Windows?"** (Linux desktop was falling
   into mobile UI).
6. **Paths**: always `separadorRuta()` / `unirRuta()` / `aFileURL()`
   (`platform.ts`), never build `file://` by hand.
7. **`svelte-check` is pinned to `4.7.6`**: 4.7.7 breaks `$props<T>()` generics.
8. **Vite 7**: `vite-plugin-top-level-await` depends on rollup and breaks on
   Vite 8 (rolldown). Do not add it.
9. **Frontend dependency versions are pinned on purpose** (svelte 5.56.4,
   plugin-svelte 6.2.4, vite 7, TS 5.8.3). Do not bump blindly.
10. **`reset_local_database` also wipes `app_settings`** (only `d1_config` and
    `app_meta` survive) → theme/scale return to defaults. Fixed by
    `TestAppResetLocalDatabase`.
11. **Taskfile**: `generates:` must point to a file, not `node_modules` (a
    directory never becomes "up to date"); exclude `dist/**` from build sources.
12. **A `<td>` must stay `table-cell`**: `display: flex` on a cell breaks the
    table; wrap the flex inside.
13. **`frontend/` must be a normal directory**, not a gitlink. Check
    `git ls-files -s frontend` (must not be `160000`).
14. **Wails v3 has no `application.Get()`**: keep the app in an
    `atomic.Pointer`; resolve the window via `app.Window.Current()`.
15. **Version lives in one place, and many mirrors must match**:
    `main.go` (`const version`) is the source of truth (the UI, the
    updater and the release manifest read it through `api.Version`). The
    Compass **Version** card bumps it plus every mirror that ships a version:
    `build/config.yml`, `frontend/package.json`,
    `build/windows/nsis/project.nsi`, `build/windows/inno/installer.iss`,
   `build/windows/Taskfile.yml` (`APP_VERSION`), `build/windows/info.json` (both
    four-part fields), `build/android/app/build.gradle` **and**
    `build/android/custom/app/build.gradle` (`versionName` + `versionCode`,
    incremented), and the iOS/macOS `Info*.plist`s. If you bump by hand, bump
    all of them; if Compass does it, do not hand-edit afterwards.
    The About page (`InfoPage.svelte`) reads the version at runtime through
    `bridge.app.getVersion()` — never hardcode it in locale strings.
16. **Updater artifact is the raw `.exe`**, never the Inno Setup 7 installer
    (Compass CI still uploads the raw `.exe` when the Windows portable option
    is enabled); KV rejects values >25 MB. The Android artifact is a
    **single-ABI APK** (`arm64-v8a`
    only, ~21 MB): the `abiFilters` in `custom/app/build.gradle` default to
    arm64 and the Taskfile passes `-Pabi` (universal = `package:fat`, emulator
    = `ARCH=amd64`). A fat APK (~32 MB) is rejected by the KV limit.
17. **App always starts on the Dashboard**; Android back goes to the Dashboard,
    then asks before `finish_app`. `App.Quit()` is a no-op on Android.
18. **Android `update:build-assets` overwrites** `MainActivity`, manifest,
    `strings.xml` and icons → restore from `build/android/custom/`.
19. **Android local backup**: the alarm is rescheduled on config change, boot
    and app open; `PRAGMA wal_checkpoint(TRUNCATE)` before copying; export
    `.db` (the import only accepts `.db`).
20. **QR** points to `https://<worker>/conectar?key=…` (the worker 302s to the
    deep link); phone cameras cannot open custom schemes.
21. **Evaluation instruments**: a template is **presentation only** (grid
    tokens, 3 criteria max). Built-in presets are **code-only and read-only**
    (`instrumentoPresets.ts`): they are never written to
    `instrumento_plantilla`, never sync, and use negative ids in
    `indicador.plantilla_id` (-1 = AUTO). Never seed them into the DB.
    "Use as base" in `PlantillasConfig` **copies** a preset's grid into a new
    user template (id 0); the preset object itself is never mutated. The grid
    editor keeps an undo stack and a "preview with data" toggle that reuses
    `construirPreview`, so a new token or column must keep working in both
    paths. Tokens are shown inside cells as non-editable pills built by
    `htmlCelda`; `serializarCelda` must stay its exact inverse (it is what
    turns the DOM back into `{TOKEN}` text before saving). The wizard
    (`abrirAsistente`) only *generates* a valid `PlantillaGrid` — the grid
    editor remains the advanced mode. Excel import
    (`lib/instrumentoImport.ts`) never guesses silently: it proposes a role per
    column and the user confirms it, because a bad mapping is only visible when
    printing. `PlantillaGrid` stores no formatting, so an imported sheet keeps
    text and merges only (no fonts, colors, borders or widths). The **group
    width always comes from the header merge** (`grupoDe`), not from the run of
    level cells: a group can have a blank column and the `{LETRA_k}`/`cs` must
    still match the header, or every following TC/Total column shifts. Level
    columns to the right of `Total` are leftovers and are proposed as `omitir`.
    The preview table pads interior gaps of a row, otherwise one missing cell
    moves the rest of the row to the left.
    **Templates are owned by the account email** (`propietario`): the settings
    page lists mine + shared (`''`, the pre-ownership rows, badged), and a
    separate catalog lists everyone else's with a "Usar" that copies one into
    my list (new name, never mutating the source). `getCurrentEmail()` is the
    only source of the owner; with no account the owner is `''` (shared). A
    rename writes a tombstone for the old `(propietario, nombre)` key, and a
    template of another user cannot be edited or deleted.
22. **The Windows install must be per-user**, or the updater cannot replace the
    binary. `pkg/updater` stages the download beside the running executable
    (`os.MkdirTemp(filepath.Dir(target), …)`) and then swaps it, but
    `$PROGRAMFILES64` grants `Users` only `RX` and the app manifest is
    `asInvoker`, so a machine-scope install fails with `Access is denied` on
    every normal launch. `build/windows/inno/installer.iss` (Inno Setup 7,
    the default installer) therefore uses `PrivilegesRequired=lowest` and
    `DefaultDirName={localappdata}\Programs\School Tracker` (no UAC); the
    legacy `build/windows/nsis/project.nsi` keeps `WAILS_INSTALL_SCOPE "user"`
    for the same reason. Do not switch either to a machine-scope install
    without giving the updater a way to elevate. Every Windows release builds
    Inno Setup 7 installers for **x64**, **x86 (32 bits)** and **ARM64**.
23. **The updater restarts the app; it never patches the running window.** On
    Windows the helper waits for the process to exit, renames the new binary
    over the old one (leaving `<exe>.old.<nanos>` next to it) and relaunches
    it, so the user sees the app close and open again. Two visible instances at
    once mean the old process did not quit. The helper writes a log to
    `%TEMP%\wails-update-<pid>.log` with `swap succeeded` or the failure reason
    — that is the first place to look. A test that launches the app from an
    agent shell also inherits that shell's Job object, whose missing
    `BREAKAWAY_OK` makes the helper fail with `could not break away from the
    parent Windows Job: Access is denied`; launch it from Explorer instead.

## Defaults: the original is the truth

`internal/db/defaults_test.go` asserts every value and fails if one changes.
If a default must change, change the original first or document the decision.

| Scale | Name | Color | Min | Multiplier |
|---|---|---|---|---|
| `AA` | Aprendizaje Avanzado | `#22c55e` | 90 | 1.0 |
| `AS` | Aprendizaje Satisfactorio | `#3b82f6` | 76 | 0.85 |
| `AF` | Aprendizaje Fundamental | `#eab308` | 60 | 0.65 |
| `AI` | Aprendizaje Inicial | `#ef4444` | 0 | 0.40 |

Other defaults: years 2026/2027/2028 (2026 active) · 4 evaluation terms · grades
`1er grado`…`11mo grado` (`cualitativo=1` only in 1st/2nd) · sections A–D ·
12 subjects (6 quantitative + 6 qualitative) · `grado_asignatura` = 11×12 = 132.
Old scale ids migrate: `destacado→AA`, `satisfactorio→AS`, `basico→AF`,
`insuficiente→AI`.

**The seed never invents data** (`internal/db/seed.go`): (1) if `ano_lectivo`
has rows → seed nothing; (2) if D1 is configured → seed nothing; (3) only then
seed the evaluation terms. User catalogs come from the wizard
(`seed_selected_data`); the scale/multipliers come from migrations when the
table is empty. `seed_test.go` verifies no row counts change.

### Grade-entry rule: no `AI` in 1st/2nd grade

`grado.cualitativo = 1` marks 1st and 2nd grade only. The education system
requires that **`AI` can never be entered in those two grades**: the lowest
allowed grade is `AF`. This is an entry rule in `NotasPage.svelte`, derived
from the *selected grade* (`esGradoInicial`), not from the subject's
`cualitativo` flag, so it also holds when the subject is not qualitative.

Enforced at every entry path — do not bypass any of these when adding a new
one:

- `allowedQualitativeGrades` → `['AA', 'AS', 'AF']` for those grades. It feeds
  the mobile cards, the massive-grade popover and the distribution targets.
- `notaEsPermitida()` → the single guard used by `handleNotaChange`, the
  desktop cells' `oninput`/`onblur`, the keyboard shortcut (`I` → `AI` is simply
  ignored) and `aplicarNotaCriterio` (automatic distribution).
- `GRADES` is derived from `allowedQualitativeGrades`, so `elegirCombos()` and
  the distribution preview never *generate* `AI` either.

`AI` is still a valid scale value and the report half may still show it when
reading old or cloud-synced data; this rule only forbids **entering** it. Route
every new grade-entry path through `notaEsPermitida()`.

### Distribution search is global, never greedy

`elegirCombos()` must find the closest **achievable global total**, not the best
combo per indicator. The old greedy version carried the error into the next
indicator and left up to 1 point unspent even when an exact combination existed
(typing 84 % with five 20-point indicators previewed and applied 83). It now
enumerates every achievable total per indicator (monotonic combos only, one
representative combo per total) and runs a DP over the global sum. The target is
passed **unrounded** (`(pct / 100) * maxTotal`, e.g. 84 % of 60 = 50.4), and the
tie-break is: closest total, then the larger total (same as `Math.round`), then
the most balanced spread (smallest summed deviation against each indicator's
proportional target). Do not reintroduce `runningError` or pre-round the target.

### Finalized term: grades are read-only

`NotasPage` can finalize a term ("Finalizar corte"). While finalized, **no UI
path may write a grade**: `soloLectura` (`corteFinalizado && !edicionTemporal`)
is checked first in `handleNotaChange`, `handleMouseNotaClick`, `handleKeyDown`,
`undo`/`redo`, `handleGuardarNotas`, `handleDeleteNotas`, `distribuirNotas`,
`aplicarNotaCriterio`, `aplicarNotaMasiva`, `vaciarNotasIndicador` and
`eliminarCriterio`; the desktop cells are `readonly`, the mobile grade buttons
are `disabled`, and the save/delete/distribute rails disable their buttons.
A new grade-entry path must respect `soloLectura` too. "Habilitar edición" is a
**session-only** unlock that resets on term change; "Reabrir corte" persists the
unlock. The state lives in `app_settings` (a manifest table, so it travels)
under `notas_corte_finalizado:<año>:<corte>`, keyed by **names** — never add a
local column to `corte_evaluativo`, it would be wiped on every pull.

### Per-student term visibility

A student who transfers in mid-year is only registered in the terms that are
still open. The selection is stored in `app_settings` under
`estudiante_cortes:<codigo>` (`{"cortes":["1er corte", …]}`, **names**, never
ids) and an absent/empty list means "every term" — the historical behavior, so
no backfill is needed. It travels with the sync manifest and needs no worker
change. `NotasPage` hides the students whose list does not include the selected
term (`filtrarPorCorteVisible`, applied in both `fetchEstudiantes` and
`refreshStudentListKeepingDrafts`); the report half is not filtered, so a term
the student never took simply renders blank. The student modal
(`EstudiantesPage`) owns the chips, asks "open terms only / all terms" when the
year already has finalized terms, and stores "all selected" as an empty list so
a future term stays visible. `get_estudiantes_by_filters` must keep returning
`codigo`: it is the key used to look the visibility up.

## D1 sync invariants

### Where the sync code lives (fix it in the kit, not here)

The Cloudflare D1 sync is a **shared kit**, not app code. The plan that
extracted it (phases, decisions, rollout) is kept in
[`docs/PLAN_SYNC_KIT.md`](./docs/PLAN_SYNC_KIT.md).

- **Engine** (`client/registry/collect/sync`) + **School Tracker manifest**
  (the 22 `TableSpec` + DDL) live in the kit, now inside Compass at
  `D:\Mis Proyectos\Go + Wails v3\Compass Go UX\kit-d1\go\syncengine` (module
  `github.com/Keimer92/Compass-Go/kit-d1/go/syncengine`). The app pulls it in
  through `go.mod`:
  `require github.com/Keimer92/Compass-Go/kit-d1/go/syncengine v0.1.0`. The
  local `go.work` (not committed) replaces it with the relative path
  `../Compass Go UX/kit-d1/go/syncengine` while editing. Published versions
  are tagged in Compass as `kit-d1/go/syncengine/vX.Y.Z`.
- `internal/syncschema` is a **pure facade** (`New`/`Must` → `schoolschema.Must()`);
  it holds no specs. Editing sync behavior there does nothing — the real
  source is the kit's `go/syncengine/example/school`.
- **Worker** is the kit's manifest-driven template
  (`Compass Go UX\kit-d1\worker\template\src`), assembled into
  `worker/instances/school-tracker` by `scripts/build-instance.mjs`. The
  instance's generated `src/**` is a copy — never hand-edit it.
- `cloudflare-sync/` is **legacy since 2026-11-01**: its `src/index.ts` and
  `wrangler.toml` are the previously deployed implementation, kept only as the
  rollback path (same worker name — deploying from there overwrites the live
  kit worker). Never fix sync behavior in the legacy source. Everything the
  app or the tooling actually uses has been migrated out of it:
  - wire fixture → kit `protocol/fixtures/wire-session.json` (read by
    `internal/wiretest`; the copy under `cloudflare-sync/fixtures` is the
    frozen recording of the pre-kit worker). Re-baselined by hand when
    `instrumento_plantilla` gained `propietario` (2026-11-20): the recorded
    session predates the column, so a fresh capture needs `wrangler dev
    --local` with the migrated schema.
  - D1 DDL, tenants, historical migration and the key store → kit
    `worker/instances/school-tracker/` (`schema.sql`, `tenants.json`,
    `migrations/migrate-asistencia.sql`, `sync-keys.json` — gitignored, so it
    is a credential, not a doc).
  - provisioning and key issuance → kit `scripts/provision.mjs` and
    `scripts/generate-key.mjs` (both driven by the instance's
    `sync-project.json`).
  - admin CLI → kit `scripts/admin.mjs` (the in-app panel
    `AdminAccounts.svelte` is the normal path).
  - release publishing → this repo's `scripts/publicar-release.mjs` (it reads
    the `RELEASES` KV id and `workerUrl` from the kit instance).
  `d1-provision.mjs`, `generate-key.mjs`, `admin.mjs` and `patch-auth.mjs` in
  the legacy folder are superseded (`patch-auth.mjs` patched a file the kit
  template already provides).

So: a fix to the protocol, an engine strategy, or the table contract is made
**in the kit** and then flows here via `replace` + to the worker via
`gen-manifest` → `build-instance` → parity → deploy. Only the Wails/UI glue
(`internal/api/d1.go`, `d1_config`, events) is edited in this repo. The kit now
lives inside Compass Go UX as `kit-d1/` (git subtree); the original standalone
repo was retired after the migration, so Compass is the single source of truth.
Manage it from Compass's "Kit D1" panel or commit it in the Compass repo.

### Protocol invariants

- Business keys (reconciliation is by key, not id): `ano_lectivo`,
  `corte_evaluativo`, `colegio`, `asignatura`, `grado`, `seccion` → `nombre`;
  `estudiante` → `codigo`; `instrumento_plantilla` → `(propietario, nombre)`
  (the owner is the account email; `''` = shared/legacy template); `asistencia` →
  `(estudiante_codigo, fecha)`; `estudiante_retirado` → `estudiante_codigo`;
  `criterio` → `(indicador_id, orden)`.
  `estudiante_codigo` on those tables is a **protocol-only column**
  (`d1.ColumnasCalculadas`): the client sends it on push, the worker resolves it
  (`LEFT JOIN estudiante`) on pull and uses it to rewrite `estudiante_id` with
  the cloud's canonical id. Local ids diverge between devices, so an id taken
  offline on the phone was another child (or none) on the PC.
- `estudiante` holds **one row per enrollment (student + school year)**, so
  `codigo` is the row's identity and may repeat across years: rows created by
  promotion carry `codigo = "<codigo_base>@<year>"` while `codigo_base` is the
  code the user sees (reports, lists, imports) and the one that repeats.
  Promotion inserts the new year's row and **keeps the origin row with its
  grades/attendance** (never delete or copy them); legacy rows keep their
  plain `codigo` so the cloud does not see them as new students. Every read
  that shows a code must select `COALESCE(NULLIF(codigo_base,''), codigo)`.
  `estudiante_codigo` on the child tables keeps carrying `codigo` (unique per
  row), so the protocol is unchanged.
- `nota` cannot be canonicalized: its cloud PK is four ids
  (`estudiante_id`, `criterio_id`, `corte_evaluativo_id`, `asignatura_id`) and
  only the student has a business key, so rewriting one column could create a
  duplicate row. It travels **validate-only**: the client attaches `codigo` and
  the receiver drops the row when that `codigo` resolves to a different local
  student (or when there is no `codigo` and the id exists nowhere locally).
  Known limitation — full nota reconciliation needs a protocol redesign.
- Anti-echo: `sync_recent_pulls` (TTL 86 400 s) excludes rows just pulled.
- Tombstones live in the right table and in the same transaction as the DELETE;
  `estudiante` deletions are recorded separately by `codigo`, and `asistencia`
  deletions travel as `[codigo, fecha]` (`sync_pending_deletions_asistencia`
  keeps the `codigo`; the numeric first element is the legacy branch).
  Known gap (matches the Rust original): reactivating a student deletes
  `estudiante_retirado` with **no tombstone**, so the change never propagates.
- The orphan purge (`asistencia` rows whose student is gone) is **local only and
  logged** — never tombstone a row this device did not delete.
- Pending deletions are cleared **only** after a real push.
- `last_push_sync` is never nulled outside the recovery paths above.
- The worker assigns nothing: it inserts the client id, so ids must be kept
  consistent; known limitation documented in the migration plan. The one
  exception is `instrumento_plantilla` (`server_assigns_id`): its id is excluded
  from the INSERT and reconciliation is by `nombre`, which is why the manifest
  forces `set_exclude_id` there.
- New syncable table = add the spec in the **kit's**
  `go/syncengine/example/school/schema.go` (the app reads it through the
  `internal/syncschema` facade, so there is nothing to mirror here), then
  regenerate `sync.schema.json` with `cmd/gen-manifest`, rebuild the instance
  (`scripts/build-instance.mjs`) and re-run the parity check before deploying.
  The guard `TestManifestMatchesKitWorker` fails if the app's compiled
  registry drifts from the worker's committed `sync.schema.json`.
- **Instrument preset rule**: presets are not rows, so nothing to sync.

## Android notes (compact)

- JNI bridge in `internal/android` + `SchoolTracker.java`; strings travel in
  modified UTF-8 (own converters).
- `queryPendingAttendance` is reimplemented in Java (app can be closed);
  includes the `dia_sin_clases` NOT EXISTS.
- App lock (PBKDF2 + salt, 5 attempts, 30 s backoff) and touch shield are
  native; commands `applock_*`.
- HMR: terminal 1 `cd frontend && npm run dev`; terminal 2
  `wails3 task android:dev` (needs `adb reverse tcp:9245`). A devserver APK does
  not start without Vite.
- `package` stays `com.wails.app`: changing it loses installed data.
- App name/icon: `strings.xml` `app_name`, `mipmap-*/ic_launcher*.png`,
  `build/appicon.png` → Windows `.ico`.

## Release checklist

1. Bump the version with the Compass Version card (or all mirrors by hand if
   Compass is not at hand; gotcha 15). For Android also bump `versionCode` in
   **both** `build/android/app/build.gradle` and
   `build/android/custom/app/build.gradle`: Android rejects an APK whose
   `versionCode` is not higher than the installed one.
2. Publish with `node scripts/release.mjs --notes "…"` (or `--notes-file`).
   It validates every version mirror against `main.go` and refuses to build
   when one disagrees, runs `wails3 build`, uploads the binary + manifest to
   the worker's KV `RELEASES` through `publicar-release.mjs`, and then
   verifies what production serves (`/release.json` version, plus every
   artifact downloaded and hashed — `/release/<file>` only answers GET, so a
   `HEAD` check would 404). KV is eventually consistent, so the verification
   retries for up to ~2 min before failing. `--dry-run` only prints the plan;
   `--skip-build` reuses an existing `bin/school-tracker.exe`.
   The updater's default manifest URL is the GitHub release API
   (`https://api.github.com/repos/Keimer92/School-Tracker/releases/latest`),
   where Compass Go's CI workflow publishes the raw Windows `.exe`, the Inno
   Setup 7 installers (x64/x86/ARM64; ignored by the updater) and the Android
   APK; the provider also
   accepts the static worker manifest, and `SCHOOL_TRACKER_UPDATE_URL`
   overrides the URL without rebuilding. Publishing to the Cloudflare Worker
   KV `RELEASES` with `publicar-release.mjs` remains available as an
   alternative channel (`/release.json` is the manifest and `/release/<file>`
   the binary).
3. `--android` (or `--apk <ruta>` with a prebuilt APK) adds the Android
   artifact: it runs `wails3 task android:package` (arm64 only, ~21 MB),
   refuses to publish when the two `versionCode` copies disagree or when the
   number is not greater than the published one, and verifies both artifacts
   afterwards. The APK must be signed with the **same key** as the installed
   one or the system installer rejects it.
4. Live test:
   `SCHOOLTRACKER_TEST_UPDATER_LIVE=1 go test -run TestProviderCheckLive ./internal/updater/`.

Installed apps see a release on the next launch: the check deferred ~4 s is
**never throttled** (`checkUpdates({ arranque: true })` always queries the
manifest, so a release published right after the previous check is detected);
the window-focus re-check is throttled to 6 h. It drives the floating
`UpdatePrompt` pill/modal via `frontend/src/lib/updates.svelte.ts`. Settings →
Actualizaciones shows the installed version, a manual check and the same
modal; the Debug page no longer has an update card.

**Android** updates through the same manifest, but the flow is different
(`internal/updater/android.go`): Go downloads the APK to the app cache,
verifies the manifest's `sha256`, then hands it to the system installer via
`FileProvider` (`SchoolTracker.installApk`) — the user confirms, the app is
replaced. If the copy came from Google Play (`installerSource` ==
`com.android.vending`) nothing is offered: Play policy forbids self-updates.
The first sideload install needs the "install unknown apps" permission; Java
opens that setting and Go returns `needs_permission`, which the UI translates
(`upd.permisoInstalar`).

**Rollback**: the Wails updater only moves forward (`version > current`), so
republishing an older version never reaches clients that already updated. A
rollback is a **new, higher version** built from the old code.

## Verification

```bash
cd frontend && npx svelte-check --tsconfig ./tsconfig.json   # 0 errors
cd frontend && npm run build
wails3 build
go build ./... && go vet ./...
grep -r "@tauri-apps" frontend/src                            # 0 results
```

Parity against the Rust original: `powershell -NoProfile -File scripts/paridad.ps1`
(needs `cargo`; 84 invocations, 0 differences as of 2026-10-21).

## Migration status

The migration from Tauri (Rust) to Go + Wails v3 is **complete**. The only
pending detail is packaging: the updater, the QR and the D1 deletion by code
work; the NSIS installer is still pending (`makensis` not installed on this
machine).

## Firma y actualización Android (regla obligatoria)

- **Nunca publicar un APK firmado en debug.** El release debe firmarse con la
  misma keystore release que las versiones ya instaladas; si cambia la firma,
  Android rechaza la actualización con «app not installed». Flutter escribe
  `android/key.properties` y su copia `android/app/key.properties`; Wails usa
  `ANDROID_KEYSTORE_FILE`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` y
  `ANDROID_KEY_PASSWORD`, y solo usa `signingConfigs.debug` si no hay keystore.
- **Verificación automática.** El workflow de release (`.github/workflows/compass-release.yml`,
  plantilla `internal/tasks/ci_workflow.go` en Compass Go) y los scripts
  locales de release deben ejecutar `apksigner verify --print-certs` sobre cada
  `dist/*.apk` y fallar si aparece `CN=Android Debug` con
  `ANDROID_KEYSTORE_BASE64` configurado. Los cuatro secretos
  `ANDROID_KEYSTORE_*` deben estar en GitHub Actions.
- **Actualizador Android.** Antes de descargar, reutilizar el APK en caché si
  coinciden tamaño y `sha256`. Si falta el permiso «Instalar apps
  desconocidas», guardar el APK pendiente, abrir Ajustes y devolver
  `needs_permission`; en `onResume`, si el permiso ya está concedido, relanzar
  el instalador automáticamente con ese archivo sin volver a descargarlo.

<!-- compass-go:begin -->
## Compass Go (herramienta del entorno)

Los builds, releases y tareas de desarrollo de este proyecto se lanzan
con Compass Go. Si algo falla en un build o en una tarea, revisa el codigo
de Compass **antes** de culpar a este proyecto.

- Raíz de Compass: `/mnt/coding/Mis Proyectos/School Tracker` (variable `COMPASS_HOME`).
- Documentación completa y mapa de código: `/mnt/coding/Mis Proyectos/School Tracker/AGENTS.md`.
- Entrypoint GUI: `/mnt/coding/Mis Proyectos/School Tracker/cmd/compass-web/main.go`.
- Puente Go/UI: `/mnt/coding/Mis Proyectos/School Tracker/internal/webui`.
- Tareas por plataforma: `/mnt/coding/Mis Proyectos/School Tracker/internal/tasks`.

**Empaquetado Wails v3 en Linux (fallo conocido):**
- `build/linux/Taskfile.yml` debe entrecomillar `"{{.ROOT_DIR}}"` en `-out`, `-builddir`,
  `-outputdir`, `mkdir -p`, etc. Si la ruta del proyecto tiene espacios (p. ej.
  `Mis Proyectos`), `wails3 tool package` recibe argumentos partidos y sale con
  codigo 0 sin generar el `.deb`/`.rpm`/`.AppImage`.
- `build/linux/nfpm/nfpm.yaml` no debe referenciar `*.exe` (ni en `name`, ni en
  `contents.src`/`dst`, ni en el `.desktop`): el binario Linux es `bin/<APP_NAME>`.
  Compass Go repara ambos automaticamente antes de empaquetar
  (`ensureWailsLinuxPackaging` en `internal/tasks/wails_linux_fix.go`).

**Reglas universales de identidad y carpetas de la app:**
- Identificador de la app: `com.keimerlabs.<nombre-de-la-app>`
  (p. ej. `com.keimerlabs.gympro`).
- Las carpetas de datos, base de datos, logs e instalacion usan el **nombre
  visible de la app** (p. ej. `GymPro`, `ELA Academy`), nunca el identificador
  inverso (`com.keimerlabs.gympro`) ni un slug. Si existen instalaciones
  previas con el identificador como carpeta, migrar sus datos automaticamente
  a la carpeta con el nombre de la app.
- En Windows el instalador instala en `C:\Program Files\<App>` (sin carpeta
  de compania) y en modo usuario en `%LOCALAPPDATA%\Programs\<App>`. Los
  datos van a `%APPDATA%\<App>` y `%LOCALAPPDATA%\<App>`. En Wails, corregir
  `build/windows/nsis/project.nsi` para no incluir `${INFO_COMPANYNAME}` en
  `InstallDir`.

Este bloque lo gestiona Compass; editalo solo dentro de los marcadores.
<!-- compass-go:end -->
