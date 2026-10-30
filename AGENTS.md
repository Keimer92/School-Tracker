# AGENTS.md — School Tracker (Wails v3)

Guía para agentes (IA) que trabajen en este repositorio. Describe la arquitectura,
las convenciones, los comandos y los "tropezones" frecuentes.

> **Contexto**: este proyecto es la **migración** de `D:\Mis Proyectos\Tauri\School Tracker`
> (Tauri 2 + Rust) a **Go + Wails v3**. El frontend Svelte 5 se reutiliza casi tal cual;
> lo que se reescribe es la capa nativa (Rust → Go) y el diseño visual (→ estilo macOS).
> El plan por fases está en [`PLAN_MIGRACION.md`](./PLAN_MIGRACION.md).

> **El repo original (`D:\Mis Proyectos\Tauri\School Tracker`) es REFERENCIA de solo
> lectura.** Está congelado: **no se modifica**. Todo el trabajo ocurre acá. Cuando
> haga falta un comportamiento del original, se **lee** (o se copia el archivo) y se
> adapta al nuevo stack.

## REGLA #0 — El estilo macOS es obligatorio en TODO el proyecto

**No es solo el rediseño de la Fase 6: es la ley del proyecto.** Aplica a código
nuevo, a código modificado y a **cualquier** pantalla que se toque, sin excepción.

- Tokens: `frontend/public/style.css`. **Nunca hardcodear** colores, radios, sombras
  ni tipografías: se usan las variables CSS.
- Superficies translúcidas con `backdrop-filter: var(--blur)` y bordes de 1 px.
- Modales montados con `portalToBody` (ver GOTCHA `position: fixed`).
- Selectores: componente propio con popover. **Nunca `<select>` nativo** (ver GOTCHA).
- Iconos: SVG inline. **Nada de emojis** como iconos.
- Modo claro y oscuro siempre soportados.
- Responsive de verdad: **"¿soy un teléfono?"**, nunca "¿soy Windows?".

Si una pantalla nueva no sigue esto, **no está terminada**, por funcional que sea.

## Qué es

Aplicación de escritorio/móvil (**Go + Wails v3 + Svelte 5**) para gestión escolar:
años lectivos, colegios, grados, secciones, asignaturas, estudiantes, evaluaciones
(indicadores/criterios/notas), asistencia e informes/PDF. Datos locales en **SQLite**
y sincronización en la nube mediante **Google Drive** (archivo por cuenta
`school_<email>.db`) y **Cloudflare D1** (sync bilateral en tiempo real).

Cada cuenta de Google tiene su propio archivo SQLite local. Al cambiar de cuenta se
abre el archivo correspondiente; no se borran datos.

**Idioma**: identificadores y nombres de API en inglés; comentarios, documentación y
textos de UI en español (convención heredada del proyecto original). **Regla general
obligatoria (2026-10-23)**: todo lo nuevo —código, comentarios, módulos, documentación,
strings de UI— debe estar **estrictamente en inglés**. Prohibido el español en lo escrito
desde ahora.

## Stack

| Capa        | Tecnología                                                     |
| ----------- | -------------------------------------------------------------- |
| Shell       | **Wails v3** (beta.34) sobre Go 1.26+                          |
| Frontend    | **Svelte 5** (runes: `$state`, `$derived`, `$effect`) + TS + Vite 8 |
| BD local    | **SQLite** vía `modernc.org/sqlite` (Go puro, **sin CGO**)       |
| Nube        | Google Drive OAuth + Cloudflare D1 (`net/http`, WebSocket)       |
| Exportes    | `jspdf` + `jspdf-autotable` + `exceljs` (100 % en el frontend)  |
| Estilo      | CSS puro con design tokens (sin framework de UI)                |

### Por qué estas decisiones

- **Wails v3 y no v2**: v3 tiene soporte Android/iOS de primera, `application.Android.*`
  (share, safe-area, notificaciones, secure storage), y bindings tipados en TS.
- **Svelte 5 y no React/Vue**: se **mantiene** el frontend existente (runes ya en uso,
  0 cambios de paradigmación). Es la mitad del trabajo ya hecha.
- **`modernc.org/sqlite` y no `mattn/go-sqlite3`**: el driver en Cgo rompe el build de
  Android; el driver Go puro compila igual en desktop y móvil. Es la diferencia entre
  "funciona en Windows" y "funciona en los dos".
- **CSS puro y sin framework**: el look macOS depende de tokens precisos
  (`backdrop-filter`, radios, sombras). Un framework de utilidades lo haría más difícil
  de controlar, no más fácil.

## Estructura

```
school-tracker/
├── main.go                     # Ventana, servicios, opciones de plataforma
├── internal/
│   ├── db/                     # Schema SQLite, migraciones, CRUD, pending deletions
│   ├── d1/                     # Sync bilateral con Cloudflare D1 (cursores, freno, quota)
│   ├── drive/                  # OAuth de Google Drive, subida/descarga de respaldos
│   ├── platform/               # Rutas, navegador, insets, permisos por plataforma
│   └── backup/                 # Respaldo local, instantáneo y planificado
├── build/                      # Config de build: Windows/macOS/Linux/Android/iOS
└── frontend/
    ├── public/style.css         # Design system (tokens, light/dark)
    ├── bindings/schooltracker/  # Generado por `wails3 generate bindings` (NO editar)
    └── src/
        ├── App.svelte           # Shell: sidebar, navegación, tema, toasts
        ├── components/          # Primitivas de UI del design system macOS
        ├── lib/                 # Servicios, stores (.svelte.ts), i18n, exportes
        └── locales/             # es.ts (fuente de verdad) + en.ts
```

## Comandos

```bash
# Desarrollo (frontend + backend con hot reload)
wails3 task dev

# Compilar para la plataforma actual
wails3 build

# Ejecutar el binario compilado
wails3 task run

# Android (requiere Android SDK/NDK + JDK 17)
wails3 task android:build
wails3 task android:install

# Regenerar bindings TS tras tocar un servicio Go
wails3 generate bindings -ts -clean=true

# Chequeo de tipos del frontend
cd frontend && npx svelte-check --tsconfig ./tsconfig.json
```

## Arquitectura

### Go: servicios, no comandos sueltos

Todo lo nativo se expone como **servicios Wails** (`application.NewService(&X{})`),
registrados en `main.go`. Cada servicio es un struct con métodos públicos; Wails genera
los bindings TS automáticamente.

| Paquete     | Responsabilidad                                              |
| ----------- | ------------------------------------------------------------ |
| `internal/db`      | Conexión, schema, migraciones, CRUD, `pending deletions`, per-account DBs |
| `internal/d1`      | Config, push/pull, cursores, freno de reintentos, cuota     |
| `internal/drive`   | OAuth, refresh de token, listar/subir/borrar/restaurar       |
| `internal/platform`| Rutas por SO, navegador por defecto, deep link, safe areas   |
| `internal/backup`  | Respaldo local, instantáneo, planificado                     |

**Regla**: los servicios Go devuelven **structs tipados**, nunca `map[string]any`.
Los bindings TS se regeneran y el compilador verifica el contrato.

### TS: una fachada, no imports sueltos

El frontend **nunca** importa el SDK de Wails directamente. Todo pasa por
`src/lib/bridge.ts`, que expone la misma forma que usaba Tauri:

```ts
import { bridge } from './lib/bridge';

const estudiantes = await bridge.invoke<Estudiante[]>('get_students', { ... });
bridge.on('notas-updated', handler);
```

Motivo: permite migrar comando por comando sin reescribir las ~25 páginas que usan
`invoke`/`emit`/`listen`, y deja un único punto donde cambiar si el runtime cambia.

**Estructura de la fachada:**

| Archivo                        | Rol |
|--------------------------------|-----|
| `src/lib/bridge.ts`            | Contrato + `installBridge(adapter)`. Sin imports de runtime. |
| `src/lib/bridge/wails.ts`      | Adaptador Wails v3 (el único que importa `@wailsio/runtime`). |
| `src/main.ts`                  | Bootstrap: `installBridge(wailsAdapter)` antes de montar. |

**Reglas de la fachada:**

- Solo `src/lib/bridge/` puede importar `@wailsio/runtime`.
- El payload de los eventos llega **directo** (Tauri entregaba `{ payload }`).
- `bridge.on(...)` devuelve `Promise<Unlisten>` (igual que `listen` de Tauri).
- `bridge.dialog.ask` devuelve `boolean` (Wails devuelve la etiqueta del botón:
  el adaptador la compara con `okLabel`).

### Go: un despachador, no 200 métodos

En vez de un método Go por comando Tauri, hay **un** punto de entrada:

```
frontend  ──bridge.invoke("get_students", { gradoId })──►  ApiService.Call
                                                               │
                                                     internal/api/service.go
                                                     (registro de handlers)
                                                               │
                                        internal/db · internal/d1 · internal/drive
```

- `internal/api/service.go` mantiene un registro `command → Handler`.
- **Portar un comando = agregar un handler en Go. El frontend no se toca.**
- Un comando no portado falla con un error explícito
  (`comando "x" no implementado todavía`), nunca en silencio.
- `internal/api/platform.go` registra las primitivas de sistema que en Tauri
  venían de los plugins (`fs_*`, `path_*`, `app_*`), porque **Wails v3 no tiene
  plugin de filesystem**: el acceso a disco vive en Go.

Para agregar un handler:

```go
dbService.Register("get_students", func(ctx context.Context, args map[string]any) (any, error) {
    var a struct{ GradoID int64 `json:"gradoId"` }
    if err := api.Decode(args, &a); err != nil { return nil, err }
    return db.Estudiantes(ctx, a.GradoID)
})
```

⚠️ El binding TS se regenera: `wails3 generate bindings -ts -clean=true`.

### Eventos

Wails usa `runtime.EventsEmit` / `runtime.EventsOn`. El bus de la app tiene dos capas:

1. **Eventos de plataforma** (`data-updated`, `notas-updated`, `asistencia-updated`,
   `catalog-updated`, `student-updated`, `grade-configs-updated`, `subjects-updated`,
   `indicadores-updated`, `highlight-color-updated`, `show-toast`, `open-ajustes`,
   `welcome-complete`) — los emite Go, los escucha el frontend.
2. **Bus DOM** (`window.dispatchEvent(new CustomEvent('schooltracker-sync'))`) para
   señales que solo importan al frontend. Este ya funciona igual en Wails.

## Reglas del agente

- **TODO el nuevo código, comentarios, módulos y documentación deben estar en inglés** —
  **regla general obligatoria** (2026-10-23): todo lo que se escriba en el repositorio
  desde ahora, ya sea código nuevo o cambios nuevos sobre código existente, **debe** estar
  en inglés estrictamente. Prohibido el español en comentarios, strings de UI, nombres de
  variables/función o documentación nuevos. Lo heredado del original se conserva solo
  mientras no se toca ese archivo.
- **NO HACER COMMITS**. Los commits los gestiona el usuario. El agente puede preparar
  cambios y ejecutar verificaciones (`svelte-check`, `go build`, `wails3 build`), pero
  nunca `git commit`, `git add` ni `git push`.
- **No tocar** `frontend/bindings/**` a mano: se regenera con `wails3 generate bindings`.
- **No tocar** `build/android/app/src/main/java/**` generado; los archivos custom sí se
  versionan (ver GOTCHA de Android).
- **Nunca commitear** `*.db`, `*.sqlite`, `.key`, credenciales ni tokens.

## Design system (estilo macOS)

Tokens en `frontend/src/App.css` (bloque **"Tokens · macOS"**). **Nunca hardcodear
colores, radios o sombras en un componente**: se usan las variables CSS.

```css
--primary-color: #0a84ff (dark) / #007aff (light);
--green/--success: #32d74b   --orange/--warning: #ff9f0a
--red/--danger: #ff453a      --purple: #bf5af2   --info: #64d2ff

--surface (--card-bg): rgba(255,255,255,0.06) dark / rgba(255,255,255,0.76) light
--blur: saturate(180%) blur(20px)
--radius-sm: 7px   --radius: 12px   --radius-lg: 18px
--shadow-sm --shadow --shadow-lg
```

Debajo del bloque de tokens hay una **capa macOS** (final de `App.css`) que reescribe
el esqueleto: barra lateral, barra superior móvil, botones, campos, tarjetas, tablas,
modales, toasts y scrollbars. Los componentes con estilos propios usan los mismos
tokens.

Reglas:

- **Tipografía**: `-apple-system, BlinkMacSystemFont, 'SF Pro Text'` primero. Las fuentes
  se empaquetan localmente (nunca Google Fonts: la app debe funcionar sin red).
- **Modo claro/oscuro**: siempre con `prefers-color-scheme` + override manual
  (`data-theme` en `<html>`). Nunca hardcodear `#fff`/`#000`.
- **Superficies**: translúcidas con `backdrop-filter: var(--blur)` y
  `border: 1px solid var(--border)`.
- **Selectores**: `SelectMac.svelte` (popover con checkmark, navegación con teclado).
  **Nunca usar `<select>` nativo**: en Android el WebView lo pinta como popup del
  sistema y dispara un `click` sintético (ver GOTCHA "select fantasma").
- **Selección múltiple**: toggles/chips, **nunca** `<input type="checkbox">`.
- **Iconos**: SVG inline (`fill="none"`, `stroke="currentColor"`, `stroke-width="1.7"`).
  **Nada de emojis** como iconos.
- **Modales**: montarlos con `portalToBody` (ver GOTCHA `position: fixed`).
- **Acento de categoría**: en un ícono pequeño o una barra de 3px, **nunca** en el
  fondo ni en un borde grueso.
- **Botones de acción**: usar SIEMPRE la clase `.btn-mac` (base) + variantes de tono
  (`.btn-primary`, `.btn-success`, `.btn-danger`, `.btn-warning`, `.btn-info`, `.btn-ghost`)
  definidas en `frontend/src/styles/components.css`. Prohibido estilos inline en botones
  para colores, radios, sombras o tamaños. Las variantes de tono solo cambian color de
  texto y borde (nunca fondo sólido). Usar `BotonMod.svelte` cuando se necesite un
  botón con ícono + texto. **Sin `transform` en `:hover`** (solo color/borde/sombra).
  Acento de categoría solo en color de texto/borde sutil, nunca en fondo ni borde grueso.
  Botones dentro de modales mantienen su estilo de modal (no forzar 42px).
  - Tokens: `--btn-bg`, `--btn-border`, `--btn-text`, `--btn-hover`, `--btn-active`,
    `--btn-shadow`, `--btn-radius`, `--btn-h` (42px desktop / 36px móvil).
- **Tamaño de botones de acción (desktop)**: todos los botones de acción de las
  páginas (Asistencia, Notas, Estudiantes y cualquier otra) usan en escritorio
  una altura fija de **42px**, padding horizontal `0.95rem`, gap `0.5rem`, fuente
  `0.8rem`, `border-radius: var(--radius-sm)` e icono SVG de 16×16. En móvil
  (`isMobile`/`repIsMobile`/`isAndroidMobile`) se permiten tamaños compactos
  (28–36px). Los dropdowns (`SelectChip`/`FilterSelect`) mantienen su propio
  tamaño (min-height 40px) y NO se fuerzan a 42px. Los botones dentro de
  modales mantienen su estilo de modal. Esta convención es obligatoria para que
  la fila de acciones se vea uniforme.
- **Compact desktop toolbar density (1025–1799px)**: `styles/components.css`
  defines one compact tier for desktop toolbars. It only overrides tokens on
  `.sticky-filters` (`--btn-*`, `--filter-*`, `--mt-*`, `--fg-label-*`,
  `--filters-gap/pad`, `--actions-gap`), so filters, labels and action buttons
  stay on a single row without wrapping or clipping from 1366×768 up. From
  1800px on, the base sizes (42px buttons, 40px mode toggles) are kept, because
  the widest toolbar needs ~1750px of viewport. Do not add per-page media
  queries: every toolbar component reads these tokens with a fallback. Never
  add fixed-width spacers inside toolbar action groups (they overflow the
  hidden row at small widths).
- **Global surface solidity**: the slider in Settings → General
  (`AppTransparency.svelte`) sets `--ui-solid` (0–1, via `applyUiOpacity()` in
  `lib/theme.ts`) and is saved as `uiOpacity` (0–100, default 100) in
  `appSettings`. Panel tokens in `styles/variables.css` (sidebar, cards,
  modals/elevated, drawer, mobile header, toast) ramp their alpha from the
  most transparent end (design alpha × 0.35) to a **fully opaque tone of the
  same color** (`rgba(r, g, b, calc(<min> + (1 - <min>) * var(--ui-solid)))`,
  where the RGB is the design tint composited over the page background). At
  100 the interface is completely solid; lowering it lets the background show
  through. Tint-only layers (hover, active, `bg-tertiary`, `input-bg`) keep
  multiplying their design alpha by `--ui-alpha`, derived in CSS as
  `0.35 + 0.65 * var(--ui-solid)`, so they never hide their parent surface.
  New translucent surfaces must use these tokens instead of a fixed alpha, or
  the global slider will not reach them. The one deliberate exception is the
  transparency card itself (`SettingsCard` with `solid`), which uses an
  opaque `--bg-secondary` so its controls stay readable at any slider value.
- **Sidebar Settings submenu**: on desktop the Settings accordion always unfolds
  as a side submenu to the right of the sidebar (never under the button), clamped
  vertically to the window; picking any section closes it immediately (no pinned
  state). Below 769px (drawer) it still opens under/above the button.

- **Filtres en filas de 3**: en `NotasPage` los filtros (Año, Corte, Colegio,
  Grado, Sección, Asignatura, Sexo) se organizan en filas de tres columnas para
  un mejor uso del espacio en móvil y desktop. En `AsistenciaPage` se aplicó la
  misma disposición (`class="filter-rows-three"`) para consistencia visual en
  todas las páginas principales. Los filtros se adaptan automáticamente a 2
  columnas en pantallas ≤768px y a 1 columna en ≤400px.
- **SIN rebote en `:hover`**: en `hover` **nunca** se mueve ni se escala nada
  (`transform: translate*` / `scale()`), ni el elemento ni sus hijos. En macOS
  una tarjeta no "salta" al pasar el mouse: solo cambia el fondo, el borde o la
  sombra. Si el hover necesita un cambio de estado, es de **color**. El
  feedback de **pulsación** (`:active`) sí se permite (el control se hunde un
  píxel), porque es el gesto del clic y no un efecto flotante.
  ⚠️ No agregar `transform` en `:hover` ni en `:hover span/span:first-child`:
  es el "efecto rebote" que el usuario pidió quitar en TODO el código.

### Componentes ya migrados al design system

`Sidebar`, `MobileTopBar`, `ModalBase`, `ConfirmDialog`, `DatePickerGlass`,
`ModoToggle`, `SelectChip`, `SearchInput`, `BotonMod`, `SearchFab`, `SelectMac`
(nuevo), `FilterSelect`, `FilterContainer/Group/Header/Actions`, `FiltroRail`,
`BtnRail`, `AccionesRail`, `WelcomePage`, `DashboardPage`, `EvaluacionesPage`,
`ConfiguracionPage`, `CategoryTabContent`, `AsistenciaPage`, `NotasPage`,
`EstudiantesPage`, `AjustesPage`, `NotificacionesPage`, `globales/*` (los 5),
`modales/ModalNubeD1`, `modales/ModalNubeDrive`, `ajustes/DebugPage`,
`ajustes/AdminAccounts`.

**El shim de light-mode fue retirado**: ya no queda ninguna página con estilos
legacy. Si algo se ve mal en modo claro, el problema es del componente: se arregla
con tokens, nunca volviendo al shim.

### Emojis

**Cero emojis en la interfaz.** Todos los iconos son SVG inline. Donde el texto
venía de i18n con un glifo (p. ej. `t('d1m.importando')`), se limpia en el punto
de uso con el helper `sinEmoji()` de los modales de nube — **los locales no se
tocan**.

El único mapa emoji→SVG que queda es el de `BotonMod.svelte`: traduce las claves
que las páginas le pasan en la prop `icono` (son claves, no se renderizan).

## i18n

- `src/lib/locales/es.ts` es la **fuente de verdad** (`export type Clave = keyof typeof es`).
- `en.ts` está declarado como `Record<Clave, string>` → **el build falla** si falta una
  traducción en inglés. No hace falta script de sincronización.
- El estado del idioma es un rune (`i18n.svelte.ts`), por eso `t()` es reactivo.
- Todo lo que use `t()` debe ser `$derived`, **nunca** `const`.
- **No se traducen**: nombres de grado/sección/asignatura/estudiante (datos del usuario),
  valores de enum, encabezados de PDF/Excel, `console.*`.

## GOTCHAs heredados del proyecto Tauri

Estos son errores reales ya commitados. **No repetirlos.**

### 1. La cuota diaria de D1 se agotaba sin tocar nada

El plan gratis de Cloudflare da 100.000 filas escritas/día. Con ~7.960 filas
sincronizables, **12 pushes completos agotaban la cuota**. Causas y reglas:

- **Nunca anular `last_push_sync` sin motivo.** Un `NULL` significa "mandá todo".
  Antes de tocar un cursor, preguntar: ¿el fin es identidad (`device_id`),
  reconciliación (`last_sync`) o recuperación real (`full`)? Solo el tercero justifica
  un push completo.
- `d1_reset_device_id` pone solo `device_id` + `last_sync = NULL`. **`last_push_sync`
  no se toca jamás ahí.**
- Si el push falla, el cursor de push **NO avanza** (si avanzara, los cambios locales
  que nunca llegaron a la nube quedarían marcados como subidos → **pérdida silenciosa**).
- `clear_all_pending_deletions()` **no** se llama si el push se omitió (perdería los
  borrados pendientes para siempre).
- El freno de reintentos (`push_fail_count`, `push_retry_after`) con backoff
  `[5,15,30,60,120,240]` min: mientras esté activo, el sync hace **solo pull**
  (leer no gasta cuota). Un sync que aplica bien limpia el freno.

### 2. `position: fixed` dentro de contenedores glass

Cualquier ancestro con `backdrop-filter` o `transform` se convierte en bloque
contenedor de sus descendientes `fixed` → un modal `position: fixed` embebido en un
panel glass se confina y se sale de la pantalla. **Solución: montar en `<body>`**
(`portalToBody`). El `overflow` del padre no recorta al `fixed` si el bloque contenedor
es la ventana.

### 3. Un `<select>` nativo dentro de un modal lo cerraba solo (Android)

En el WebView de Android, `<select>` se pinta como popup nativo del sistema. Al
elegir, el WebView re-despacha un `click` sintético cuyo `target` ya no es el
`<select>`: cae en el fondo del modal y lo cierra. **Regla**: en modales, cerrar con
`onpointerdown` + `e.target === e.currentTarget`, nunca con `onclick` + `stopPropagation`.

### 4. Google bloquea el login OAuth dentro de WebViews embebidas

Google rechaza el login en WebViews (`error=disallowed_useragent`). **Solución**:
abrir el **navegador del sistema** (en Wails: `application.Android.OpenURL` o el
`OpenURL` de escritorio) y capturar el código con un servidor local TCP/polling.
En Wails esto es `internal/platform` + `internal/drive`.

### 5. "No es Windows" no significa "es Android"

En Linux de escritorio, cuatro lugares asumían "si no es Windows, es un teléfono" y
la app caía en la UI de móvil. **Regla**: para elegir entre UI ancha y UI de
teléfono, preguntar *"¿soy un teléfono?"*, nunca *"¿soy Windows?"*. La plataforma real
solo importa para separadores de ruta, `file://` y binario del navegador.

### 6. Nunca hardcodear separadores de ruta ni armar `file://`

Usar siempre `separadorRuta()`, `unirRuta()`, `aFileURL()` de `platform.ts` (o su
equivalente Go). En Linux, `/` + `\` mezclados rompía el listado de plantillas.

### 7. Texto corrupto en el código tras editar con PowerShell

`Get-Content`/`Set-Content` sobre UTF-8 produce mojibake (`âœ…`, `ðŸ”„`). **Nunca
usar `Set-Content`** para escribir archivos: usar `WriteAllText` con `UTF8Encoding($false)`.
Para reparar masivamente: decodificar CP1252 → UTF-8 y **solo** cambiar lo que decodifica
limpio (el español correcto no se toca).

### 8. Round-trips al event loop del SO

Los métodos de ventana (`show`, `set_focus`, `is_minimized`) bloquean el hilo que los
llama. Si se ejecutan en un worker pool, ese worker queda colgado para siempre. En Go
el equivalente es no bloquear nunca el hilo de la UI: el servicio Go devuelve y el
resultado viaja por el canal de bindings.

### 9. El temporizador del respaldo automático estaba muerto

Guard mal escrito (`isRunning` en vez de `state.enabled`) → el `setTimeout` nunca se
colgaba y los triggers pasivos seguían empujando. **Regla**: el guard es
`if (!isStarted || !state.enabled) return;` y el `finally` no pisa el backoff.

### 10. Secretos y datos personales nunca en git

`*.db` (163 estudiantes con nombre, teléfono, email), `Credenciales.xlsx`, claves
JWT/API hardcodeadas, `.wrangler/`, `target/`. Si un `.db` con datos de personas
aparece en el historial: purgar con `git-filter-repo` **y rotar la credencial**.

### 11. `svelte-check` 4.7.7 rompe los genéricos de `$props<T>()`

Con `svelte-check@4.7.7`, `$props<{...}>()` deja de typear y aparecen errores
"Expected 0 type arguments, but got 1" en todas las páginas que usan runes
(CloudCards, Sidebar, App.svelte…). **La versión fijada es `4.7.6`** (la misma del
proyecto original). No subirla sin volver a chequear ese error.

### 12. Vite 8 vs `vite-plugin-top-level-await`

El plugin `vite-plugin-top-level-await` depende de **rollup**, que Vite 8 ya no usa
(ahora es rolldown) → el build falla con `Cannot find module 'rollup'`.
**Vite 8 soporta top-level await de forma nativa**: se quitó el plugin.
(Este proyecto usa Vite 7 por compatibilidad con el resto del frontend migrado.)

### 13. Versiones del frontend fijadas a propósito

`frontend/package.json` replica las versiones del proyecto original
(svelte 5.56.4, @sveltejs/vite-plugin-svelte 6.2.4, vite 7, typescript 5.8.3,
svelte-check 4.7.6). **No actualizarlas a ciegas**: el proyecto tiene ~40 archivos
Svelte con runes y el tipado es sensible a la versión del compilador.

### 14. `Set-Content` corrompe el UTF-8 (y mete BOM)

En PowerShell 5.1, `Get-Content` + `Set-Content` sobre un archivo UTF-8 sin BOM
produce **mojibake** (`â€™`, `→` → `�+'`). Además `Set-Content -Encoding UTF8`
 mete BOM, que rompe el primer import de los `.ts`.

**Usar siempre**:

```powershell
$t = [System.IO.File]::ReadAllText($path)
[System.IO.File]::WriteAllText($path, $t, (New-Object System.Text.UTF8Encoding($false)))
```

### 15. El repo original está congelado

`D:\Mis Proyectos\Tauri\School Tracker` es **referencia de solo lectura**. Se leen
archivos, se copian y se adaptan acá. **Nunca se edita.**

## Reglas para agregar cosas

- **Un campo nuevo en una tabla**: `CREATE TABLE` en `internal/db` + `ALTER TABLE ...
  ADD COLUMN` en la migración (para bases existentes).
- **Un comando nuevo**: método público en el servicio Go → `wails3 generate bindings` →
  llamarlo desde `bridge.ts`.
- **Una tabla sincronizable**: crearla en `internal/db` y añadirla a la lista de
  `TABLES` del Worker (Cloudflare) — el worker y el cliente deben coincidir.
- **Un componente nuevo**: usar los tokens del design system; no inventar valores.
- **Dropdown de año en NotasPage**: el filtro de año lectivo debe etiquetarse siempre como `Año Lectivo` (no solo `Año`) tanto en el modo `registrar` como en el modo `reportes`, para mantener la convención de código uniforme entre ambos modos.
- **Wrapper de NotasPage (`.category-grid`)**: tanto el modo `registrar` como el modo `reportes` deben usar la misma envoltura (`.page-container.notas-page-root > .category-grid`) para que el wrapper de buscar + filtros no cambie de posición ni tamaño al cambiar de modo; no envolver el modo reportes en un contenedor adicional diferente al de registrar.
- **Tarjetas de resumen compartidas (`SummaryCard`)**: `EstudiantesPage` y `AsistenciaPage` usan el componente `SummaryCard.svelte` para las tarjetas de resumen/estadísticas, no `<div class="summary-card">` en línea. Usar siempre este componente para mantener el mismo layout (barra de acento superior, ícono, valor grande, etiqueta).

## Defaults: el original es la verdad

Los valores por defecto de la app (escala cualitativa, multiplicadores, flags
`cualitativo`, nombres de catálogos) **deben coincidir exactamente** con el
proyecto Tauri original. `D:\Mis Proyectos\Tauri\School Tracker` es la referencia
de solo lectura.

`internal/db/defaults_test.go` es la red de seguridad: afirma cada valor (id,
nombre, color, mínimo, multiplicador, flag `cualitativo`, nombres de la semilla) y
**falla si alguien cambia uno**. Si hay que cambiar un default, se cambia el
original primero (o se documenta la decisión).

Valores actuales (verificados contra el original):

| Escala | Nombre | Color | Mínimo | Multiplicador |
|---|---|---|---|---|
| `AA` | Aprendizaje Avanzado | `#22c55e` | 90 | 1.0 |
| `AS` | Aprendizaje Satisfactorio | `#3b82f6` | 70 | 0.85 |
| `AF` | Aprendizaje Fundamental | `#eab308` | 50 | 0.65 |
| `AI` | Aprendizaje Inicial | `#ef4444` | 0 | 0.40 |

Otros defaults auditados: años lectivos `2026, 2027, 2028` (2026 activo) ·
cortes `1er/2do/3er/4to corte evaluativo` · grados `1er grado`…`11mo grado`
(con `cualitativo = 1` solo en 1er y 2do) · secciones `A, B, C, D` ·
**12 asignaturas** (6 cuantitativas + 6 cualitativas: TAC, AEP, Convivencia &
Civismo, Creciendo en Valores, Derecho & Dignidad de la Mujer, Educación Física) ·
`grado_asignatura` = producto cartesiano 11×12 = 132 filas.

Migración de ids viejos de la escala: `destacado→AA`, `satisfactorio→AS`,
`basico→AF`, `insuficiente→AI` (`internal/db/migrate.go`).

### El seed NO siembra catálogos de usuario

`internal/db/seed.go` (`Seed`) es la réplica exacta de `seed_default_data`
del Rust:

1. Si `ano_lectivo` tiene filas → **no se siembra nada** (la base del usuario
   ya tiene datos: nunca hay que meterle catálogos de ejemplo).
2. Si la nube D1 está configurada (`d1_config.school_key` no vacío) → **no se
   siembra nada** (los catálogos los trae la nube).
3. Solo entonces se siembran los **cortes evaluativos** (configuración del
   sistema).

Los catálogos de usuario (año lectivo, colegio, asignatura, grado, sección) y
los estudiantes los crea el asistente **"Configurar manualmente"**
(`WelcomePage` → `seed_selected_data`, en `internal/db/seed_options.go`).
La escala cualitativa y los multiplicadores se crean en las **MIGRACIONES**
(si la tabla está vacía).

⚠️ Un seed que meta datos de ejemplo en la base de un usuario es INACEPTABLE:
la app se abre con la base real. `internal/db/seed_test.go` lo verifica
(conteos de todas las tablas antes y después de `Seed`).

## Bugs del original que el port ya corrigió

No copies estos a ciegas: el Go los corrige porque en el original **no funcionaban**.

| Original (Rust) | Go (aquí) |
|---|---|
| `delete_colegio` no dejaba tombstone | sí lo deja (`tabla='colegio'`), si no el borrado nunca llegaba a la nube |
| `update_colegio` exigía `tipo` (el frontend no lo manda) | `tipo` opcional; si falta, conserva el actual |
| `update_colegio_order` recibía objetos pero el frontend manda ids | acepta las dos formas |

**Claves foráneas**: el original corre con `foreign_keys = OFF` (default de
`rusqlite`), así que sus borrados de catálogo no disparan cascadas. La base Go
usa `foreign_keys = ON`; por eso los borrados de catálogo van envueltos en
`withFKOff` (`internal/db/catalog.go`) para reproducir el comportamiento original.

## Gotchas de la promoción de alumnos

`promote_students` **move** al alumno de año (no lo duplica), porque
`estudiante.codigo` es `TEXT NOT NULL UNIQUE`:

1. Clona con un código temporal.
2. Copia notas y asistencias con `INSERT … SELECT`.
3. Borra el original (arrastra sus notas por `ON DELETE CASCADE`).
4. Devuelve el código original al clon.

⚠️ **El original (Rust) hacía `INSERT` con el mismo `codigo` y nunca borraba el
original**: violaba el `UNIQUE` y la transacción entera revocaba, así que la
promoción **fallaba siempre**. El Go lo arregla.

⚠️ **PENDIENTE PARA LA FASE DE SYNC (Fase 3)**: ese `DELETE` del original **no deja
tombstone**. En D1 el alumno se reconcilia por **`codigo`** (clave de negocio, tabla
`BUSINESS_KEY_TABLES`), no por `id`, así que hay que decidir cómo se propaga ese
borrado: un tombstone por `id` no serviría. Decidirlo **antes** de escribir el sync.

### 15. El `App.css` original traía un backspace (0x08)

El `App.css` copiado del proyecto Tauri tenía un carácter **backspace (0x08)** en
mitad de la palabra "button", dentro de un comentario de `@media print`. Venía de
un `Set-Content` antiguo en el proyecto original (el mismo GOTCHA #7). Ya está
limpio acá. No se introducing caracteres de control al editar: **nunca uses
`Set-Content`**.

### 16. `reset_local_database` borra también los ajustes

El original vacía **todas** las tablas salvo `d1_config` (para no desvincular la
nube) y `app_meta`. Eso **incluye `app_settings`**: tras el reinicio, el tema, el
acento y la escala vuelven a sus defaults. Es lo que hace el Rust; está fijado por
el test `TestAppResetLocalDatabase`.

### 17. `wails3 dev` recompilaba TODO en cada arranque (Taskfile)

Síntoma: cada `wails3 task dev` gastaba ~27 s y el log mostraba
`task: [...install:frontend:deps:npm] npm install` y
`task: [...frontend:run:npm] npm run build:dev` **siempre**, aunque no se
hubiera tocado nada.

Causa (dos bugs del `build/Taskfile.yml`):

1. `install:frontend:deps:*` declaraba `generates: node_modules`, que es un
   **directorio**. Task (v3.40.1) no puede hashear un directorio, así que la
   tarea **nunca** queda "up to date" y corre el instalador en cada build.
   → `generates` debe apuntar a un **archivo** que el instalador escriba
   (`node_modules/.package-lock.json` en npm, `node_modules/.modules.yaml` en
   pnpm, `bun.lockb`/`bun.lock` en bun).
2. `build:frontend` usaba `sources: "**/*"` sin excluir `dist/`, que es la
   **salida de la propia tarea**: cada build invalidaba el siguiente.
   → excluir `dist/**/*` (y `.svelte-kit/**/*`) de `sources`.

Resultado tras el arreglo: el segundo build baja de ~27 s a ~5 s (solo
`go mod tidy` + `go build`, ambos cacheados). Si el frontend se recompila, es
porque un archivo de `frontend/src/**` cambió de verdad.

### 18. `display: flex` en un `<td>` rompe la tabla

Síntoma (panel de cuentas): las filas medían ~130 px, el contenido de cada celda
quedaba desalineado (avatar arriba, rol/fecha/estado abajo) y los botones de
acciones se apilaban en vertical con la columna comprimida.

Causa: la celda de cuenta era un `<td>` con `display: flex`. Un `td` con un
`display` distinto de `table-cell` deja de ser celda de tabla (el navegador crea
una celda anónima alrededor), se pierde la alineación vertical y la fila crece al
alto del contenido de la columna más alta.

Regla: el `<td>` se queda como celda; si hace falta un layout flex, va en un
**wrapper interno** (`.adm-cuenta-fila`). Para columnas que deben ajustarse al
contenido: `width: 1px` + `white-space: nowrap` en el `th`/`td` y
`flex-wrap: nowrap` en el contenedor interno de los botones.

## Git: el frontend tiene que ser visible

⚠️ **GOTCHA (2026-10-20):** el repositorio nació con `frontend/` en el índice como un
**gitlink** (modo `160000`, o sea un submódulo) **sin `.gitmodules` y sin repo
anidado**. Efecto: git **no descendía** en `frontend/`, así que **ningún archivo del
frontend aparecía en `git status`** — los cambios se hacían pero eran invisibles
para git, y `git add -A` no los subía.

Cómo se detecta:

```bash
git ls-files -s frontend      # 160000 ... frontend  → gitlink roto
git ls-files frontend | wc -l # 1 (deberían ser cientos)
```

Cómo se arregla (una vez):

```bash
git rm --cached frontend          # desindexa el gitlink (deja el directorio en disco)
```

**Regla**: `frontend/` es una carpeta normal del repo. Antes de cada entrega,
`git status --porcelain --untracked-files=all` tiene que mostrar los archivos
modificados del frontend. Si no aparecen, el índice está roto.

### Qué se versiona y qué no

| Se versiona | Se ignora |
|---|---|
| `frontend/src/**`, `frontend/package.json`, `frontend/package-lock.json`, `frontend/index.html`, `frontend/*.config.js` | `frontend/node_modules/`, `frontend/dist/`, **`frontend/bindings/`** (los regenera `wails3 generate bindings`) |
| `internal/**`, `main.go`, `build/` (plantillas) | `bin/`, `.task/`, `build/android/{.gradle,build,app/build,.cxx}/`, `build/android/local.properties`, `build/ios/xcode/gen/` |
| `AGENTS.md`, `PLAN_MIGRACION.md` | `*.db`, `*.sqlite`, `*.key`, `.env*` (salvo `.env.example`) |

⚠️ `frontend/bindings/` está ignorado a propósito: son archivos generados. Tras un
clone hay que correr `wails3 task build` (que los genera) o
`wails3 generate bindings -ts -clean=true`.

## OAuth de Google en Windows (Fase 4)

El flujo es: **navegador del sistema + servidor HTTP local**.

- `gd_open_auth_webview(url, browser)`:
  1. Extrae el puerto del `redirect_uri` de la URL de auth (por defecto **51733**).
  2. Levanta un servidor HTTP en `127.0.0.1:<puerto>` **y en `[::1]`** (en Windows
     `localhost` puede resolver primero a IPv6; con solo IPv4 el callback no llegaba).
  3. Abre la URL en el navegador (el elegido, o el del sistema).
  4. Espera el `code` por polling (300 s, como el original).
  5. Devuelve el code; si Google devuelve `?error=`, devuelve **ese error**
     (el Rust lo perdía y el usuario solo veía la pantalla de error de Google).
  6. **Trae la app al frente** en los 4 caminos de salida.

- ⚠️ El servidor es **HTTP de verdad**, no un TCP crudo con grep: el Rust dejaba
  al usuario viendo `ERR_CONNECTION_RESET` en el navegador.
- ⚠️ El `redirect_uri` del frontend es `http://localhost:51733/callback`, de modo
  que el callback **tiene** que servirse por HTTP.
- **Navegador**: Chrome y Edge **no están en el PATH** de Windows → se prueban
  rutas absolutas (`%ProgramFiles%`, `%ProgramFiles(x86)%`, `%LOCALAPPDATA%`) y al
  final el nombre pelado (que el Rust no buscaba, por eso el selector siempre
  salía vacío). Fallback: `rundll32 url.dll,FileProtocolHandler`.
- **Traer al frente**: `SetAlwaysOnTop(true)` → `Focus()` → `SetAlwaysOnTop(false)`,
  porque `SetForegroundWindow` está restringido a procesos con el foco. Se ejecuta
  en un goroutine con 120 ms de retardo y dentro de `application.InvokeSync`
  (los métodos de ventana son round-trips síncronos al event loop del SO).
- `application.Get()` **no existe** en Wails v3: la app se guarda en un
  `atomic.Pointer[application.App]` (`internal/api/app.go`) y la ventana se resuelve
  con `app.Window.Current()` o `app.Window.GetAll()[0]`.

## Android nativo (Fase 5)

El puente Go ↔ Java es un **JNI propio** (`internal/android`), porque Wails v3
solo expone un conjunto fijo de capacidades.

### Cómo funciona

1. `com.wails.app.SchoolTracker` (Java, en `build/android/app/src/main/java/com/wails/app/`)
   declara `public static native void nativeInit();` y lo llama desde `init(Activity)`.
2. Go exporta `Java_com_wails_app_SchoolTracker_nativeInit` (cgo) y ahí **captura
   el JavaVM** en una variable global de C (`g_st_vm`): es el único lugar válido
   para un puntero al JavaVM compartido entre hilos.
3. Desde Go, `callJava(method, json)` llama al método estático
   `SchoolTracker.call(String, String)` y parsea el sobre
   `{"ok":bool,"value":string,"error":string}`.
4. `SchoolTracker.call` hace un `switch` sobre el método y devuelve SIEMPRE ese
   sobre; si el método no existe o lanza, `ok=false` con el mensaje.

⚠️ **Los strings viajan en *modified UTF-8***, no en UTF-8 estándar: JNI no
entiende el UTF-8 normal para el NUL ni para los emojis. Por eso hay conversión
propia (`toModifiedUTF8` / `fromModifiedUTF8`).

### Archivos Java (todos en `build/android/app/src/main/java/com/wails/app/`)

`SchoolTracker.java` (despachador), `AttendancePending.java` (la consulta de
pendientes **en Java**), `AttendancePrefs/Scheduler/AlarmReceiver/BootReceiver/
DismissReceiver/Notifier.java`, `DescargasSaver.java` (MediaStore),
`ShareFile.java` (FileProvider + PrintManager), `RingtonePicker.java`,
`GoogleSignInHelper.java`, `SyncOnConnectWorker.java` (WorkManager).

### `queryPendingAttendance` es la parte delicada

En el original era **JNI de Rust** (el receiver corre con la app cerrada). En
Wails no hay JNI de Rust, así que la consulta se **reimplementó en Java** con
`android.database.sqlite.SQLiteDatabase`, traducida literalmente de
`db::grados_secciones_sin_asistencia`:

- días laborables (`colegio_dias_asistencia`, con `COALESCE(...,1)`),
- filtros de colegio/grado/sección y el `ano_lectivo_id` activo,
- **el `NOT EXISTS` de `dia_sin_clases`** (a nivel colegio **y** grado+sección) —
  sin esto, marcar una sección como "sin clases" seguía avisando "no se tomó
  asistencia",
- `HAVING SUM(existe asistencia) < COUNT(*)` por (grado, sección).

### El botón "atrás" de Android

**Síntoma que estuvo en producción:** el botón físico *atrás* **cerraba la app**
desde cualquier pantalla.

**Causa:** `MainActivity.onBackPressed()` miraba `webView.canGoBack()` y, si no,
llamaba a `super.onBackPressed()`. La app es una **SPA** (una sola página): la
pila del WebView nunca tiene a dónde volver, así que siempre caía en `super` →
terminaba la Activity. Además, `bridge.app.onBackButton` es un **no-op** en el
adaptador de Wails (v3 no expone el botón), así que el back nunca llegaba al JS.

**Cómo está ahora:**

1. `MainActivity.onBackPressed()` emits the `schooltracker:back` event through
   the bridge. While the page has not loaded yet (splash) the press is
   **ignored**: falling back to `super.onBackPressed()` closed the app during
   startup, which looked like the app opening and closing by itself.
2. `App.svelte` listens for that event and calls `goBackAndroid()`, which
   resolves in this order: open modal/popover (`handleBack()`) → exit dialog
   open → OAuth in progress → side drawer → **Dashboard** → exit confirmation.
3. `finish_app` (Go, `internal/api/android.go`) calls
   `SchoolTracker.call("finishApp")`, which runs `finishAndRemoveTask()`. It
   **only runs after the user confirms** in `ConfirmDialog`.

⚠️ **The Dashboard is the app root.** There is intentionally NO tab history:
from any tab, one back press lands on the Dashboard. Walking back through every
previously visited page was confusing and ended up closing the app.

⚠️ **The app NEVER closes on a back press without an explicit yes.** On the
Dashboard the first press shows the `app.salirAtras` toast and a second press
within 2 s opens the `app.salirTitulo` confirmation dialog. Cancel (or the back
button while the dialog is open) resets the double-press window and keeps the
app running.

⚠️ **The app always starts on the Dashboard** (desktop and Android). The
`active-tab` key is no longer restored (it is removed on startup), so reopening
the app never lands on the last visited page. `visited-tabs` is still persisted
because it decides which page blocks are mounted.

⚠️ **`App.Quit()` NO cierra la app en Android**: `platformQuit()` es un no-op en
`application_android.go`. Por eso existe `finish_app` y no se usa `App.Quit`.

### Bloqueo de la app y escudo antitoques (Android)

Tres capacidades nativas añadidas sobre el puente JNI:

- **Permisos de notificaciones**: `SchoolTracker.requestNotificationPermission` /
  `notificationPermissionStatus` (Android 13+). El frontend lo pide al entrar al
  `WelcomePage` (una vez por instalación, guardado en `localStorage`) y desde la
  tarjeta de Ajustes. Comandos: `gd_request_notification_permission`,
  `notification_permission_status`.
- **Bloqueo de la app** (PIN o patrón): `AppLock.java` guarda el secreto como
  hash PBKDF2WithHmacSHA1 + sal en `SharedPreferences` privadas (nunca en claro),
  con 5 intentos y bloqueo de 30 s con backoff. Comandos: `applock_status`,
  `applock_set`, `applock_verify`, `applock_disable`. El frontend (`appLock.svelte.ts`,
  `LockScreen.svelte`) bloquea al arrancar y al volver del segundo plano (gracia de
  5 s) y permite configurarlo en Ajustes.
- **Escudo antitoques** (`TouchShield.svelte`): overlay a pantalla completa que
  bloquea todos los toques; se activa desde el botón de la barra superior y se
  desbloquea deslizando una barra (gesto deliberado).

### Los assets de Android y `update:build-assets` (BOMBA)

⚠️ `wails3 task common:update:build-assets` **reescribe sin preguntar** los
archivos que el template de Wails trae (`gosod.Extract`): `MainActivity.java`,
`AndroidManifest.xml`, `strings.xml`, `file_paths.xml`, `build.gradle` y los
iconos. Si se corre, se pierden el **deep link**, el **botón atrás**, el nombre
de la app y su icono.

Por eso hay una copia en `build/android/custom/` y tres tareas:

```bash
wails3 task android:snapshot-assets   # tras editar uno de esos archivos
wails3 task android:restore-assets    # después de un update:build-assets
wails3 task android:check-assets      # avisa si la copia quedó vieja
```

⚠️ `build/android/Taskfile.yml` **no** se guarda en esa copia (se edita seguido
y una copia vieja revertiría cambios sin avisar): si el `update:build-assets` lo
pisa, se recupera con `git checkout build/android/Taskfile.yml`.

### El respaldo automático local en Android

El original (Tauri) lo tenía en Kotlin (`LocalBackupScheduler`, `LocalBackupPrefs`,
`LocalBackupAlarmReceiver`) y el port **no lo tenía**: `set_local_backup_config` solo
guardaba el ajuste en SQLite y el `DebugPage` hacía `if (isAndroid) return;` con el
comentario *"en Android manda la alarma nativa"* — una alarma que no existía. O sea:
**en Android el respaldo automático local nunca ocurría**.

Ahora (todo en Java, en `build/android/app/src/main/java/com/wails/app/`):

| Pieza | Rol |
|---|---|
| `LocalBackupPrefs.java` | SharedPreferences: activo / intervalo / última corrida |
| `LocalBackupScheduler.java` | `AlarmManager.setInexactRepeating` (la alarma la dispara el sistema con la app **cerrada**) |
| `LocalBackupAlarmReceiver.java` | Al recibir la alarma: re-programa, hace checkpoint WAL, copia a Descargas vía MediaStore y rota |
| `SchoolTracker.call("configureLocalBackup")` | Lo llama Go desde `set_local_backup_config` (`internal/api/appcmds.go`) |

Detalles que importan:

- ⚠️ La alarma se **re-programa en tres momentos**: al cambiar el ajuste
  (`configureLocalBackup`), al arrancar el dispositivo (`AttendanceBootReceiver` →
  `LocalBackupScheduler.onBoot`) y al **abrir la app** (`MainActivity.onCreate`).
  Android cancela las alarmas cuando la app se detiene a la fuerza, así que sin
  la tercera el respaldo dejaría de correr para siempre.
- El receptor hace **`PRAGMA wal_checkpoint(TRUNCATE)`** antes de copiar: la base
  está en WAL y sin eso la copia saldría sin los últimos cambios. (El original
  Kotlin no lo hacía.)
- El archivo se llama `Backup_<fecha>_<hora>.db` y va a `Descargas/School Tracker/Backups`
  con MIME `application/vnd.sqlite3`; se conservan 5 (el `MAX_BACKUPS_LOCALES` de Go).
- En **escritorio** no hay alarma: el respaldo lo agenda el frontend mientras la app
  está abierta (`DebugPage.agendarBackupEscritorio`).

### El respaldo local al cerrar la app (escritorio)

El original lo hacía en el `CloseRequested` de Rust (`lib.rs:2643`): copiaba la base a
`School Tracker/Backups` antes de cerrar. Va en **Go** y no en el frontend por el
mismo motivo que en el original: al cerrar, el WebView ya se desmonta y un `invoke`
en vuelo puede no resolver nunca.

Está en `internal/db/backup.go` (`BackupOnClose`) y se engancha en `main.go` en **dos**
puntos, con un `sync.Once` para no respaldar dos veces:

- `window.RegisterHook(events.Common.WindowClosing, …)`: los **hooks** corren de
  forma **sincrónica** antes de que la ventana se destruya (los *listeners* corren
  en goroutines y llegan tarde).
- `app.OnShutdown(…)`: cubre el apagado por otras vías.

Solo en escritorio: en Android el respaldo lo hace la alarma nativa.

⚠️ **El respaldo de Android se exportaba como `.sqlite`** (`DebugPage.handleExportDB`
usaba `backupFileName("sqlite")`), y el import solo acepta `.db` (filtro del diálogo
y `ImportDBFromFile`): un respaldo hecho en el teléfono **no se podía reimportar
nunca**. Corregido a `.db`.

### El Taskfile de Android en Windows

`wails3 task android:build` y `android:package` funcionan en Windows, pero el
template de Wails asumía un entorno POSIX. Lo que se corrigió en
`build/android/Taskfile.yml`:

| Problema | Solución |
|---|---|
| `uname -s` no existe en Windows | `go env GOOS` / `go env GOARCH` |
| `ls`/`mkdir` no existen (el intérprete es POSIX sin binarios) | se quitó `mkdir` (Go crea el dir de salida) |
| El NDK se buscaba con un glob sobre `E:\SDKs\Android` → los backslashes se escapan | la ruta se calcula **en la plantilla**: `NDK_PATH: '{{.SDK_ROOT}}/ndk/{{.NDK_VERSION}}'` |
| El compilador no tenía extensión (en Windows el NDK solo trae wrappers `.cmd`) | `CLANG_EXT=".cmd"` en Windows, vacío en Linux/macOS |
| Los bindings se generaban con `GOOS=android CGO_ENABLED=0` → el generador ya no puede cargar los paquetes (android/amd64 exige cgo) | los bindings se generan **sin flags de plataforma** (son independientes del SO) |

Además: la versión del NDK está fijada (`NDK_VERSION`, y la misma `ndkVersion`
en `app/build.gradle`). Se puede sobreescribir:
`wails3 task android:build --vars NDK_VERSION=27.0.12077973`.

### Identidad de la app (nombre e icono)

El template de Wails trae **"Wails App"** y el logo "W" por defecto. Eso es lo que
se veía en el teléfono. Queda fijado así:

| Pieza | Archivo | Valor |
|---|---|---|
| Nombre en Android | `build/android/app/src/main/res/values/strings.xml` | `app_name` = **School Tracker** (lo lee `android:label` del manifest) |
| Icono en Android | `build/android/app/src/main/res/mipmap-{mdpi,hdpi,xhdpi,xxhdpi,xxxhdpi}/ic_launcher{,_round}.png` | los **originales del proyecto Tauri** (`…\src-tauri\gen\android\app\src\main\res\mipmap-*`) |
| Icono en Windows | `build/appicon.png` → `build/windows/icon.ico` + `wails_windows_amd64.syso` | `…\src-tauri\icons\icon.png` (512²); `common:generate:icons` regenera el `.ico` al compilar |
| Metadatos del `.exe` | `build/windows/info.json` | `ProductName` = School Tracker, `0.1.0` |
| Nombre del `.exe` de release | `build/config.yml` (`info.productName` + `info.version`) | Compass renombra el artefacto revelado a `<productName> v<version>.exe` (p. ej. `School Tracker v1.0.1.exe`). El portable queda como `school-tracker.exe`. |

⚠️ AAPT2 recomprime los PNG del APK (bajan ~30 %), así que **los archivos del APK
no coinciden byte a byte** con los del repo. Se verifica con `aapt2 dump badging`
(`application-label` y `application-icon-*`) y mirando el PNG extraído.

⚠️ El `package` sigue siendo `com.wails.app` (el `APP_ID` del Taskfile): cambiarlo
haría que el teléfono lo trate como **otra app** y perdería los datos instalados.
Solo se cambia si algún día se publica en Play Store.

### HMR en Android (`android:dev`)

Wails v3 **no** trae HMR en Android: `wails3 dev` solo ejecuta el target de
escritorio, y `android:run` recompila el `.so`, el frontend y el APK completos.
Este proyecto tiene su propia tarea:

```bash
# terminal 1
cd frontend && npm run dev          # Vite en 0.0.0.0:9245

# terminal 2 (teléfono por USB con depuración activada)
wails3 task android:dev
```

Cómo funciona (las tres piezas se necesitan entre sí):

1. **`devserver_android.go`** (`//go:build android && devserver`) hace
   `os.Setenv("FRONTEND_DEVSERVER_URL", "http://localhost:9245")` antes de
   `application.New()`. Es el único modo: **en Android no se le pueden pasar
   variables de entorno al proceso**, y sin esa variable Wails sirve los assets
   embebidos. La tarea compila con `-tags devserver` (`build` con `DEV=true`).
2. **`adb reverse tcp:9245 tcp:9245`** publica el Vite de la PC como
   `localhost:9245` dentro del teléfono. El asset server hace de proxy y sigue
   inyectando el runtime y el puente de Wails (cargar el WebView directo de
   Vite rompería `window._wails`).
3. **`vite.config.ts`** tiene `server.hmr` con `host`/`clientPort` explícitos.
   Sin `clientPort`, el cliente WebSocket adivina por `location` (el puerto del
   asset server, no el de Vite) y nunca conecta.

Límites: los cambios de **Go** siguen necesitando `android:dev` completo, y un
APK con `devserver` **no arranca si Vite no está corriendo** (Wails espera ~5 s
y aborta). La tarea usa `adb install -r` para **no borrar** la base de pruebas.

## ⚠️ El bus de eventos: JS → JS NO existe en Wails

En Tauri, `emit`/`listen` eran un bus **bidireccional**: un `emit` hecho en el
frontend llegaba a los listeners del frontend.

En Wails v3 **no**:

- `Events.Emit(name, data)` manda el evento al **backend Go**.
- `Events.On(name, cb)` recibe **solo** los eventos emitidos desde Go.

Consecuencia: todo evento emitido por el frontend se perdía. Se rompía, entre
otras cosas, la navegación de Configuración (el `Sidebar` emitía `open-ajustes` y
el `ConfiguracionPage` lo escuchaba: **ninguna sección abría**, salvo la de
defecto), los `show-toast` y los `*-updated` que se emiten tras cada guardado (las
páginas no se refrescaban).

**La solución está en `src/lib/bridge.ts`**: un bus local (`emitLocal` / `onLocal`)
y el adaptador de Wails se suscribe a **las dos fuentes**:

```ts
emit:  emitLocal(event, payload)   // JS -> JS
        await Events.Emit(...)     // JS -> Go

on:    onLocal(event, handler)     // JS -> JS
        Events.On(event, handler)  // Go -> JS
```

⚠️ Si agregás un evento nuevo, **no lo emits solo con `Events.Emit`**: usá
`bridge.emit` / `bridge.on` y todo funciona en ambos sentidos.

## El seed NUNCA debe inventar datos

`sdb.Seed()` es la réplica exacta de `seed_default_data` del Rust original:

1. **Guarda**: `SELECT COUNT(*) FROM ano_lectivo > 0` → **no se siembra nada**.
2. **Guarda anti-cruce**: si D1 está configurado (`d1_config.school_key != ''`),
   tampoco se siembra (los catálogos los trae la nube).
3. Solo entonces se siembran los **4 cortes evaluativos** (configuración de sistema).
4. Los **catálogos de usuario NO se siembran** (año, colegio, asignatura, grado,
   sección): los crea el usuario en el asistente → `seed_selected_data`.
5. La escala cualitativa y los multiplicadores se crean en las **migraciones**
   (si la tabla está vacía), no en el seed.

⚠️ **Esto se discovered al abrir una base REAL**: el seed anterior metía un colegio
de ejemplo, 11 grados, 12 asignaturas, 3 años y 3 estudiantes de muestra en la base
de un usuario que ya tenía 164 estudiantes. La prueba con datos reales es la que lo
destapó; el `internal/db/seed_test.go` lo evita para siempre.

## Defaults: el original es la verdad

Los valores por defecto de la app (escala cualitativa, multiplicadores, flags
`cualitativo`, nombres de catálogos) **deben coincidir exactamente** con el
proyecto Tauri original. `D:\Mis Proyectos\Tauri\School Tracker` es la referencia de
solo lectura.

`internal/db/defaults_test.go` es la red de seguridad: afirma cada valor (id,
nombre, color, mínimo, multiplicador, flag `cualitativo`, nombres de la semilla) y
**falla si alguien cambia uno**.

⚠️ Ojo: los colores que el **usuario** haya personalizados en su base (p. ej.
`AA #00B050`) se respetan: el seed solo crea la escala si la tabla está VACÍA.

## El sync con D1 (Fase 3)

- **Cliente Go**: `internal/d1/` (motor + cliente HTTP) y los 14 comandos en
  `internal/api/d1.go`.
- **Worker**: `cloudflare-sync/` (copia adaptada del original). El setup está en
  `cloudflare-sync/README.md`.
- La URL del worker es configurable: `VITE_D1_WORKER_URL` en `frontend/.env`
  (sin eso usa el worker de la distribución directa).
- **Gestión de cuentas (panel in-app)**: `Configuración → Sistema → Cuentas (admin)`
  (`frontend/src/svelte/ajustes/AdminAccounts.svelte`). Lista, suspende, restaura,
  purga datos y elimina cuentas contra los endpoints `/admin/*` del worker, usando
  el ID token que la app ya tiene (`cloudAuth.getValidAuthToken()`, refresh
  silencioso): no hay que copiar tokens a mano. La sección solo aparece con
  `rol === 'admin'` (`soloAdmin` en el `SECCIONES` de `ConfiguracionPage`, que
  además relee `getPerfilLocal()` al entrar) y el componente lo vuelve a verificar
  al montar (deep-link). Los dos borrados exigen **escribir el email exacto** en el
  modal de confirmación (mismo estándar que el CLI); el worker rechaza borrar
  administradores. `deleteAccount()` (`lib/cloudAuth.ts`) manda
  `{ email, confirmEmail: email }`.
- **Worker admin CLI (respaldo para scripting)**: from `cloudflare-sync/`, run
  `npm run admin -- list`, `suspend <email>`, `restore <email>`, `delete-data <email>`,
  or `delete-account <email>`. Set `SCHOOLTRACKER_ADMIN_ID_TOKEN` to a current
  Google ID token for an administrator. Deletion commands require email
  confirmation; `delete-account` permanently removes the account and its data.
  See [`cloudflare-sync/ADMIN_COMMANDS.md`](./cloudflare-sync/ADMIN_COMMANDS.md).

### Reglas que el motor respeta (si las tocas, rompes el sync)

1. **`last_push_sync` NO se anula** salvo en `wipe_remote`, `reset_remote`,
   `restore_from_cloud` y `full=true` (los tres primeros son "recuperación real").
   `d1_reset_device_id` pone `device_id` + `last_sync = NULL` y **jamás** toca
   `last_push_sync`: si se anulara, el siguiente push manda TODO y se agota la
   cuota (100.000 filas/día; un push completo son ~8.000).
2. **Con el freno de reintentos armado** (`push_fail_count` / `push_retry_after`,
   backoff `[5,15,30,60,120,240]` min) el sync hace **solo pull**:
   `last_push_sync` **no** avanza y `clear_all_pending_deletions()` **no** se llama
   (si se limpiaran, los borrados pendientes se perderían para siempre).
   `force=true` (botones manuales) lo ignora; **nunca** en un trigger automático.
3. **Anti-rebote**: `sync_recent_pulls` (TTL 86.400 s) excluye del push las filas
   que el pull anterior acaba de traer.
4. **Reconciliación por clave de negocio** (no por id): `ano_lectivo`,
   `corte_evaluativo`, `colegio`, `asignatura`, `grado`, `seccion` → por `nombre`;
   `estudiante` → por `codigo`; `instrumento_plantilla` → por `nombre`;
   `asistencia` → por `(estudiante_id, fecha)`; `criterio` → por `(indicador_id, orden)`.
5. **Los tombstones van en la tabla correcta** (5 con PK distintas) y en la misma
   transacción que el DELETE.

### Bugs del Rust que el port corrigió

- **`delete_by_pk` del Rust tenía 3 ramas rotas**: su `default` era
  `DELETE FROM {tabla} WHERE id = ?`, pero `indicador_colegio_seccion_activo` no
  tiene columna `id` (→ SQL inválido que abortaba el sync entero),
  `estudiante_retirado` tiene PK `estudiante_id` (→ borraba la fila de **otro**
  estudiante) y `app_settings` tiene PK `key` (→ error). En Go se usan las PK
  canónicas de `pk_cols`.

### Limitación conocida (documentada, no arreglada a ciegas)

El borrado de `estudiante` viaja por `id`, pero el worker reconcilia estudiantes por
`codigo`. Si los ids locales divergen entre dispositivos, el tombstone no borra la
fila remota. Además, el worker hoy **inserta el `id` local** del cliente en las
tablas reconciliadas por clave de negocio: dos dispositivos con ids locales
distintos para filas distintas pueden chocar con la PK de D1. Con una base **nueva**
es el buen momento para arreglarlo (que el worker asigne su propio id y que el
cliente envíe el borrado por clave de negocio), pero exige cambiar los dos lados a
la vez.

✅ **Resuelto (2026-10-22) — el BORRADO por clave de negocio:**

- El cliente registra el borrado de un estudiante en su propia tabla
  `sync_pending_deletions_estudiante` (por `codigo`), no en la genérica (que
  guarda un `registro_id` INTEGER). El `codigo` se lee **antes** de borrar la fila.
- `CollectPendingDeletions` manda `Deletion{Tabla:"estudiante", PK:[codigo]}`.
- `PKCols("estudiante")` = `["codigo"]` → la identidad del estudiante en la nube
  es su código (igual que la plantilla por `nombre`).
- `deleteByPk` borra `WHERE codigo = ?`.
- El worker: `DELETE_KEY.estudiante = ['codigo']` (borra por código y el
  tombstone queda con el código).
- Test: `internal/d1/deletion_test.go`.

⚠️ **Lo que NO se cambió (y por qué):** el worker sigue **insertando el `id`
local del cliente** en las tablas con clave de negocio. Hacer que el servidor
asigne sus propios ids NO es un cambio aislado: las filas que lo referencian
(`nota.estudiante_id`, `asistencia.estudiante_id`, `indicador.grado_id`…)
llevan el id local, así que habría que remapear todas las referenciasFK en cada
push. Con ids divergentes entre dispositivos eso puede llegar a chocar con la PK
de D1; la solución real es una capa de mapeo de ids, no un `INSERT` sin `id`.
Mientras tanto, el borrado por clave de negocio (arriba) ya evita el síntoma más
grave: el alumno que "reaparece" en el otro dispositivo.

### Bug de infraestructura: el UNIQUE global y el "de-unique"

`deUniqueTables()` del worker **quita** el `UNIQUE` global de `nombre`/`codigo`
(para que varias escuelas convivan en una D1) pero **no crea** el índice único por
`(clave, sk)` que necesita el `ON CONFLICT(nombre)` del upsert. Con una base
nueva el push fallaba con `ON CONFLICT clause does not match any PRIMARY KEY or
UNIQUE constraint`.

**Solución aplicada** (la misma forma que la base que sí funcionaba):
`cloudflare-sync/schema-base-nueva.sql` replica el esquema **con** los `UNIQUE` y
además marca `sync_metadata.deunique_v2 = 1`, para que el worker no vuelva a
desmontar las tablas al arrancar.

⚠️ **D1 rechaza lotes grandes de DDL** (`D1_RESET_DO`): aplicar las tablas y los
índices **de uno en uno**. Está automatizado en `cloudflare-sync/schema-tablas.sql`
y `schema-indices.sql`.

### Estado del despliegue (2026-10-21)

| | |
|---|---|
| Worker | `schooltracker-go-wails-v3` (el viejo `schooltracker-d1-sync` **no se tocó**: sigue sirviendo a la app Tauri) |
| URL | `https://schooltracker-go-wails-v3.pedroluisnfc.workers.dev` |
| D1 | `school-tracker-mined-go-wails-v3` (`377af671-9119-4fa9-ab12-6f6205506ed4`) |
| schoolKey | `stp_9e64cd160c1f4dd1c4` (en el KV `SCHOOL_ROUTING`) |

Verificado de punta a punta: push de 8.771 filas reales (164 estudiantes, 5.356
notas, 2.408 asistencias) y **round-trip**: un cambio hecho en D1 "como otro
dispositivo" llega al pull local y se aplica con el upsert por clave de negocio,
conservando el id local.

## La versión vive en CUATRO lugares (no se olvide ninguno)

Al publicar una release hay que bumpar los cuatro, o el auto-actualizador y el
instalador van a mostrar versiones distintas:

| Lugar | Archivo | Dónde se ve |
|---|---|---|
| `const version` | `main.go` | la que compara el updater con el manifiesto |
| `INFO_PRODUCTVERSION` | `build/windows/nsis/project.nsi` | la versión del **instalador** |
| `file_version` / `ProductVersion` | `build/windows/info.json` | la versión del **.exe** (recurso `VS_VERSION_INFO`) |
| `versionName` / `versionCode` | `build/android/app/build.gradle` | la versión del **APK** |

⚠️ El `versionName` del APK y el `versionCode` los usa Android para las
actualizaciones: el `versionCode` tiene que **subir** en cada publicación.

⚠️ `makensis` (NSIS) no viene en el PATH cuando se instala con
`winget install NSIS.NSIS` (lo deja en `C:\Program Files (x86)\NSIS`): por eso
la tarea `windows:create:nsis:installer` busca el binario en el PATH **y** en
las rutas estándar (var `MAKENSIS` del `build/windows/Taskfile.yml`).

## Auto-actualización (el updater)`internal/updater` implementa el ciclo `check → download → install` con el
`pkg/updater` de Wails v3. **El manifiesto de releases lo sirve el WORKER**, en
el KV `RELEASES`:

| Pieza | Dónde |
|---|---|
| Manifest | `GET https://<worker>/release.json` (clave `manifest` del KV) |
| Binario | `GET https://<worker>/release/<archivo>` (clave `file:<nombre>`) |
| Publicar | `node cloudflare-sync/scripts/publicar-release.mjs --version <x.y.z> --exe bin/school-tracker.exe` |
| URL en la app | `internal/updater/updater.go` → `releaseURL` (o la env `SCHOOLTRACKER_UPDATE_URL`) |

⚠️ El artefacto tiene que ser el **BINARIO PURO** (`school-tracker.exe`), NO el
instalador NSIS: el `pkg/updater` copia el archivo descargado encima del binario
que está corriendo y lo relanza; un instalador no sirve para eso.

⚠️ **KV no guarda valores de más de 25 MB**: el `.exe` tiene que entrar (con la
build de release, ~20 MB, entra). El script lo avisa antes de subir.

El formato del manifiesto (el que parsea `parseManifiesto`) acepta dos formas:
la de School Tracker (`version`, `artifacts[]` con `url`/`filename`/`platform`/
`arch`/`size`/`sha256`) y la de GitHub Releases (`tag_name` + `assets[]`).

Prueba de red (contra el worker real, con la release publicada):

```bash
SCHOOLTRACKER_TEST_UPDATER_LIVE=1 go test -run TestProviderCheckLive ./internal/updater/
```

## La nube en la app: una sola sesión de Google

Hay **un único flujo de inicio de sesión**: la tarjeta "Cuenta de Google (nube)"
de `ModalNubeD1` (Nube → Cloudflare D1). `iniciarSesionGoogleConNube()`
(`lib/cloudLogin.ts`) hace el OAuth y guarda **dos cosas**:

1. la sesión de Drive (`guardarSesionDrive` → `schooltracker-google-drive-settings`),
   con la misma cuenta de Google, y
2. el perfil de nube y el ID token (`stp_cloud_perfil`, `stp_cloud_idtoken`).

Por eso **`ModalNubeDrive` ya no tiene login propio**: sin sesión de nube muestra
"Acceso de Drive bloqueado" y un botón que abre el panel de D1
(`closeCloudPanel(); openCloudPanel('d1')`). Es el **único flujo admitido**; si se
agrega otro punto de entrada (móvil, deep link, etc.), debe pasar por
`iniciarSesionGoogleConNube` — nunca por un OAuth de Drive aparte.

Detalles que importan:

- La tarjeta de sesión vive **arriba del `{#if d1Cfg}`**, así el login también
  está disponible cuando la nube todavía no está configurada.
- La clave, el worker, el QR, la importación `.key` y los códigos de recuperación
  se movieron a un **submodal "Acceso"** (`mostrarAcceso`), no al cuerpo del modal.
  Los modales anidados son válidos porque `ModalBase` portaliza a `<body>` y
  `registerBackHandler` es una **pila**: el último registrado atiende el botón
  atrás primero.
- Anchos en escritorio: D1 **860 px**, Drive **1200 px**, Acceso **560 px**.
- Es la misma cuenta en Android (sign-in nativo → `exchangeServerAuthCode`); el
  comportamiento en móvil es idéntico.

## El QR de la conexión con la nube

El QR **no** apunta al esquema `schooltracker://` (las cámaras de los teléfonos no
lo abren): apunta a `https://<worker>/conectar?key=<schoolKey>` y el worker
responde con un **302** al esquema de la app. Así el mismo QR sirve en cualquier
teléfono y el enlace profundo llega solo.

| Pieza | Dónde |
|---|---|
| Redirect del worker | `cloudflare-sync/src/index.ts` → `GET /conectar` |
| Generación del QR | `frontend/src/lib/qr.ts` (`qrSVG`, `urlDeConexion`) |
| Dónde se ve | `ModalNubeD1.svelte` → botón "Compartir con QR" del submodal **Acceso** |

Usa `qrcode-generator` (sin dependencias) y devuelve **SVG** (nítido a cualquier
tamaño, sin canvas). Es la única dependencia nueva del frontend.

## La lista de estudiantes en el teléfono (tarjetas, no tabla)

En `EstudiantesPage` la lista del teléfono es de **TARJETAS**, no la tabla de
escritorio: la tabla tiene 6 columnas y en un teléfono obligaba a **deslizar en
horizontal** para llegar a los botones de accion (editar / retirar), que
quedaban fuera de la pantalla.

Cada tarjeta lleva en dos lineas:

1. casilla · **numero (`#1`) ANTES del nombre** · avatar · nombre · chip de sexo
2. grado/seccion + colegio (a la izquierda) · acciones (a la derecha, siempre
   visibles)

La numeracion va antes del nombre porque es el dato que ordena la lista (grado,
seccion, apellido) y de nada sirve al final, donde la tapaba el nombre.

**Las acciones masivas** (seleccionar todo / retirar / reactivar) van en el
**mismo riel** que el resto de los botones, justo despues de los desplegables:
en una fila aparte, abajo de las tarjetas de resumen, quedaban desconectadas de
la lista a la que afectan.
## El aviso flotante (toast) y las superficies

**El toast salia como un cartelito verde chiquito y sin texto.** Dos causas:

1. `show-toast` llega de DOS fuentes con dos formas: el bus local del frontend
   (plano: `{message, type}`) y el eco de Wails (envuelto: `{payload: {...}}`).
   El listener leia `payload.message` a pelo, asi que el eco (que llega
   despues) BORRABA el texto y dejaba el cartelito vacio. Ahora el payload se
   normaliza (desenvuelve `{payload}`) y, si no hay mensaje, **no se abre
   nada**.
2. La "capa macOS" de `App.css` le ponia `border-radius: 999px` (pastilla) y el
   unico color era un `border-left` de 3 px: con un mensaje corto quedaba un
   bache verde. Ahora es una tarjeta con **icono por tipo** (exito / error /
   aviso / info), sin borde de color.

El toast va **portalizado a `<body>`** (`use:portalToBody`): dentro de
`.app-layout` el `position: fixed` queda atrapado por el `backdrop-filter` de
algun ancestro y se ancla abajo a la izquierda en vez de centrarse.

**Las superficies (modales, popovers, menus) eran demasiado transparentes.**
`--bg-elevated` (el fondo de `.modal-content`, `.pop-panel` y los menus) sube a
0.95 (oscuro) / 0.97 (claro) y `--modal-overlay` a 0.55 / 0.38. Si alguna vez
hay que bajar la opacidad, se ajusta el token, no cada componente.
## Enlaces profundos (deep links)

Esquema: `schooltracker://conectar?key=<schoolKey>&worker=<workerUrl>`

Sirve para abrir la app **ya conectada a la nube**, sin escribir la key a mano:
en el móvil, un QR o un mensaje con ese link abre la app, conecta y restaura la
base.

### De dónde llega

| Plataforma | Mecanismo |
|---|---|
| **Android** | El Intent (`onCreate` al arrancar, `onNewIntent` si ya estaba abierta). El lado Java (`MainActivity.java`) lo guarda y lo emite como evento `schooltracker:deeplink` **cuando la página ya cargó** (`pageLoaded`), porque el listener de JS todavía no existe en el arranque en frío. El `intent-filter` del esquema está en `AndroidManifest.xml`. |
| **Escritorio** | La línea de comandos: `school-tracker.exe schooltracker://conectar?key=...`. Go lo recoge al arrancar (`platform.DeepLinkFromArgs`) y lo entrega con el comando `get_pending_deep_link` (se consume una vez). |

### El frontend

`src/lib/deepLink.ts` es el punto de entrada único:
- `parseDeepLink(url)` → `{key, worker}`.
- `registrarDeepLink(handler)` → escucha el evento de Android **y** consulta el
  enlace pendiente de la línea de comandos.
- `buildDeepLink(key, worker)` → construye la URL (útil para compartir o generar un QR).

`App.svelte` lo registra: si la app **ya está inicializada**, cambia el namespace de
la nube y sincroniza; si **no**, emite el evento DOM `schooltracker:deep-link` y
`WelcomePage` hace el restore desde la nube (el mismo camino que "Recover from the
cloud").

### ⚠️ OPCIÓN 3 (QR) — PENDIENTE

El QR es el paso natural siguiente: solo tiene que producir la misma URL
(`buildDeepLink`) y la app se conecta igual. No hace falta tocar nada más del flujo.

**Verificado**: con la base local vacía y la app lanzada con el enlace, se
restauraron **164 estudiantes, 5.356 notas y 2.408 asistencias** desde D1.

## Estado de la migración

Ver [`PLAN_MIGRACION.md`](./PLAN_MIGRACION.md) para el detalle por fases. Resumen:

- [x] **Fase 0** — andamiaje del proyecto Wails v3 + design system
- [x] **Fase 1** — fachada `bridge.ts`: el frontend ya no importa `@tauri-apps/*`
      (0 errores de `svelte-check`, build OK, la app corre en Wails v3)
   - [~] **Fase 2** - internal/db: esquema SQLite completo + migraciones + semilla
         **hechos**. **175+ comandos** registrados: arranque, configuracion, catalogos,
         estudiantes, dashboard, **asistencia (13)**, **notas/indicadores (19)**,
         **CRUD de catalogos (37)**, **alumnos (10)**, **nivel de app (17)**,
         **Drive/OAuth de Windows (25)**, **Android nativo (20)**,
         **reportes (2)**, **updater (4)** y **asistente (2)**.
         **PROBADO CON UNA BASE REAL** (164 estudiantes, 5.356 notas, 2.408
         asistencias): 0 diferencias y 0 filas agregadas.
         Falta: el bloque D1 (Fase 3, con base nueva).
   - [x] **Fase 3** - `internal/d1`: **motor de sync portado** (14 comandos) y
         **worker desplegado** con base D1 nueva. Verificado end-to-end: push de
         8.771 filas reales y round-trip (un cambio de D1 llega al pull local).
   - [x] **Fase 4** - internal/drive: **OAuth de escritorio para Windows**,
         primitivas de archivo y multi-cuenta.
- [x] **Fase 5** - Android nativo: alarmas (asistencia + respaldo automatico local),
      MediaStore, share/print, WorkManager, Google Sign-In nativo, deep link y
      HMR (android:dev). APK release compilado y probado en el telefono.
- [x] **Fase 6** - rediseño visual macOS **completo**: todas las páginas migradas,
      cero emojis, shim de light-mode retirado, claro y oscuro verificados
- [~] **Fase 7** - empaquetado y cierre: el auto-actualizador ya funciona (el
      worker sirve el manifiesto y los binarios), el QR de la nube y el borrado
      por codigo en D1 tambien. Falta el instalador NSIS (makensis no esta
      instalado en esta maquina) y decidir cuando se cierra el proyecto Tauri.

### Verificación

```bash
cd frontend
npx svelte-check --tsconfig ./tsconfig.json   # → 0 errores
npm run build                                  # → OK
cd .. && wails3 build                          # → bin/school-tracker.exe
go build ./internal/... && go vet ./internal/...
```

Además: `grep -r "@tauri-apps" frontend/src` → **0 resultados**.

## Paridad con el proyecto original (Rust)

El riesgo real de la migración es que un comando devuelva datos **parecidos pero
distintos** que el frontend no note (un `null` donde esperaba `0`, un campo que
cambió de nombre, un orden distinto). El script de paridad lo detecta
comparando la salida JSON de los MISMOS comandos entre las dos
implementaciones, sobre la MISMA base de datos.

```bash
powershell -NoProfile -File scripts/paridad.ps1    # o: wails3 task paridad
```

⚠️ En esta máquina **no hay `pwsh`**, solo Windows PowerShell 5.1: por eso el
comando de arriba (y la tarea `paridad` del `Taskfile`) usan `powershell`. Con
`pwsh` (PowerShell 7) también funciona. `cargo` tiene que estar en el PATH
(`%USERPROFILE%\.cargo\bin`).

Qué hace, en orden:

1. **Copia** el proyecto original (`D:\Mis Proyectos\Tauri\School Tracker`) a
   `%TEMP%\schooltracker-rust` (**el original es de SOLO LECTURA: nunca se lo
   toca**) y le agrega el generador de referencia
   (`scripts/rust/preparar.ps1`).
2. **Compila y ejecuta** ese generador (`cargo build --offline --bin
   paridad_dump`): abre una base SQLite **temporal**, aplica el esquema, las
   migraciones y la semilla originales, más el fixture compartido, e invoca los
   comandos **por el mismo canal IPC que usa el frontend** (`tauri::test`).
3. **Genera el volcado Go** (`cmd/paridad/dump.go`): la misma base temporal, el
   mismo fixture y los mismos comandos, pero invocados por `api.Service.Call`
   (el mismo punto de entrada que usa el frontend).
4. **Compara** los dos JSON campo por campo (`cmd/paridad/compare.go`) y
   muestra el diff.

Archivos:

| Archivo | Rol |
|---|---|
| `cmd/paridad/fixture.sql` | Datos de prueba **idénticos** para las dos bases |
| `cmd/paridad/comandos.json` | Qué comandos se invocan, con qué argumentos y en qué orden |
| `cmd/paridad/diferencias-conocidas.json` | Divergencias ya detectadas y documentadas (no fallan el script; con `--estricto` sí) |
| `cmd/paridad/dump.go` | Generador de la referencia Go |
| `cmd/paridad/compare.go` | Comparador (listas: mismo orden · números: igualdad exacta salvo flotantes 1e-9 · `null` ≠ `0` · objetos: mismas claves) |
| `scripts/rust/parity.rs`, `scripts/rust/paridad_dump.rs` | Generador de la referencia Rust (se copian a la copia del original) |
| `scripts/rust/preparar.ps1` | Arma la copia del original |

Reglas:

- El fixture y la spec son **compartidos**: si el contenido de las dos bases
  difiere, la comparación no dice nada útil.
- Los comandos con efectos (p. ej. `get_evaluation_config`, que puede
  auto-sembrar indicadores) se ejecutan **en el mismo orden** en las dos
  implementaciones.
- Cuando aparece una diferencia REAL, se **reporta** (comando, campo, valor
  Rust vs valor Go) antes de tocar el Go. Solo se corrige el Go si la
  diferencia es un bug del port, y el fix va con el diff de la referencia en el
  reporte.

### Cobertura actual: 84 invocaciones (lecturas + MUTACIONES)

La spec (`cmd/paridad/comandos.json`) ya no es solo de lecturas: incluye **26
mutaciones** (crear/editar/borrar estudiantes, asistencia, notas, colegio,
grado, seccion, asignatura, relaciones grado-asignatura, indicadores,
criterios, días sin clases y multiplicadores), y **cada mutación va seguida de
una lectura que verifica el efecto** (con `clave` propia para poder repetir la
lectura).

Regla de la spec: **solo se comparan comandos cuya salida no dependa del
reloj**. Por eso no se relee `get_estudiantes_retirados` (trae `fecha_retiro`)
ni las plantillas de instrumento (traen `updated_at`).

Al agregar una mutación hay que tocar **tres** cosas:

1. `cmd/paridad/comandos.json` (la spec compartida).
2. `scripts/rust/parity.rs`: la constante `COMANDOS` **y** el
   `generate_handler!` (el comando tiene que estar registrado en el mock de
   Tauri para que el IPC lo encuentre).
3. El `fixture.sql`, si el comando necesita datos que no están.

Estado (2026-10-21): **84 comandos comparados, 0 diferencias**.
