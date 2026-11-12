# School Tracker (Go + Wails v3)

Aplicación de gestión escolar (años lectivos, colegios, grados, secciones,
asignaturas, estudiantes, evaluaciones, asistencia e informes/PDF). Port a
**Go + Wails v3** del proyecto original (Tauri 2 + Rust), reutilizando el
frontend Svelte 5 y rediseñando la UI con estilo macOS.

## Stack

- Shell: **Wails v3** (beta.34) sobre Go 1.26+
- Frontend: **Svelte 5** (runes) + TypeScript + Vite 7
- BD local: **SQLite** vía `modernc.org/sqlite` (Go puro, sin CGO)
- Nube: Google Drive (OAuth) + Cloudflare D1 (sync bilateral)
- Exportes: `jspdf`, `jspdf-autotable`, `exceljs` (100 % en el frontend)
- Estilo: CSS puro con design tokens (`frontend/src/styles/variables.css`)

## Comandos

```bash
# Desarrollo (hot reload frontend + backend)
wails3 task dev

# Compilar para la plataforma actual
wails3 build

# Ejecutar el binario compilado
wails3 task run

# Android (requiere Android SDK/NDK + JDK 17)
wails3 task android:build
wails3 task android:install
wails3 task android:dev   # HMR con Vite en la PC

# Regenerar bindings TS tras tocar un servicio Go
wails3 generate bindings -ts -clean=true

# Chequeo de tipos del frontend
cd frontend && npx svelte-check --tsconfig ./tsconfig.json
```

## Estructura

```
school-tracker/
├── main.go
├── internal/        # db, d1, drive, platform, backup, android, api
├── build/           # config de build por plataforma (incl. Android)
└── frontend/
    ├── bindings/          # generado (no versionar)
    └── src/               # Svelte 5 + TS
        ├── styles/        # design system (tokens, light/dark)
        └── lib/
```

## Funcionalidades destacadas (Android)

- Permisos de notificaciones (Android 13+) solicitados al entrar al WelcomePage.
- Bloqueo de la app con PIN o patrón (configurable en Ajustes), con auto-bloqueo al volver del segundo plano.
- Escudo antitoques ("Bloquear toques" en la barra superior): bloquea la pantalla para evitar cambios accidentales; se desbloquea deslizando una barra.
- Alarmas de asistencia, respaldo automático local, deep links (`schooltracker://`), respaldo a Descargas.

## Convenciones

- Identificadores y API en inglés; comentarios, docs y UI en español.
- Estilo macOS obligatorio: tokens CSS, superficies translúcidas, modales con `portalToBody`, selectores propios (`SelectMac`), iconos SVG (sin emojis).
- El repo original (`D:\Mis Proyectos\Tauri\School Tracker`) es referencia de solo lectura.
- No se hacen commits desde el agente; los gestiona el usuario.

Ver `AGENTS.md` para el detalle de arquitectura, GOTCHAs y reglas del proyecto.