<div align="center">

<img src="frontend/src/assets/app-icon.png" alt="School Tracker" width="120" />

# School Tracker

**El año escolar, ordenado.**

Años lectivos · Colegios · Grados · Secciones · Asignaturas · Estudiantes · Evaluaciones · Asistencia

[![Wails](https://img.shields.io/badge/Wails-v3-DF0000)](https://v3.wails.io/)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Svelte](https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&logoColor=white)](https://svelte.dev/)
[![TypeScript](https://img.shields.io/badge/TypeScript-5-3178C6?logo=typescript&logoColor=white)](https://www.typescriptlang.org/)
[![SQLite](https://img.shields.io/badge/SQLite-local-003B57?logo=sqlite&logoColor=white)](https://sqlite.org/)
[![Cloudflare D1](https://img.shields.io/badge/Cloudflare-D1-F38020?logo=cloudflare&logoColor=white)](https://developers.cloudflare.com/d1/)
[![Google Drive](https://img.shields.io/badge/Google-Drive-4285F4?logo=googledrive&logoColor=white)](https://drive.google.com/)
[![Android](https://img.shields.io/badge/Android-8%2B-3DDC84?logo=android&logoColor=white)](#)

</div>

---

> **School Tracker** organiza la estructura académica de un colegio y el trabajo
> diario del aula: catálogos de años, grados y secciones, matrícula, evaluaciones,
> asistencia e informes en PDF. Es un port a **Go + Wails v3** del proyecto
> original en Tauri 2 + Rust, con el frontend reescrito en Svelte 5 y una
> interfaz de escritorio inspirada en macOS.

## Características

| Área | Qué incluye |
|---|---|
| **Años lectivos** | Periodos independientes, con su propio catálogo de cursos y estudiantes. |
| **Colegios y niveles** | Estructura del centro: colegios, grados y secciones. |
| **Asignaturas** | Catálogo por nivel, con criterios y unidades curriculares. |
| **Estudiantes** | Matrícula, datos de contacto y asignación a sección. |
| **Evaluaciones** | Registro de notas por criterio y periodo. |
| **Asistencia** | Pase de lista por sección y fecha, con exportación a PDF. |
| **Informes** | Boletas y reportes generados en el cliente con `jsPDF`. |
| **Exportación** | Excel (`exceljs`) y PDF, 100 % en el frontend. |

### En Android, además

- **Bloqueo con PIN o patrón**, con auto-bloqueo al volver del segundo plano.
- **Escudo antitoques**: congela la pantalla para evitar cambios accidentales y
  se libera deslizando una barra.
- **Alarmas de asistencia**, respaldo automático local y respaldo a Descargas.
- **Deep links** con el esquema `schooltracker://`.
- **Notificaciones** (permiso solicitado desde Android 13).

## Stack

| Capa | Tecnología |
|---|---|
| Shell | [Wails v3](https://v3.wails.io/) (beta.34) |
| Backend | Go 1.26 · `modernc.org/sqlite` (Go puro, sin CGO) |
| Frontend | Svelte 5 (runes) + TypeScript + Vite 7 |
| Estilo | CSS puro con design tokens (`frontend/src/styles/variables.css`) |
| Nube | Google Drive (OAuth) + Cloudflare D1 (sync bilateral) |
| Documentos | `jspdf` · `jspdf-autotable` · `exceljs` |

## Requisitos

- [Go 1.26+](https://go.dev/dl/)
- [Node.js 20+](https://nodejs.org/)
- [Wails v3 CLI](https://v3.wails.io/getting-started/installation/) y [Task](https://taskfile.dev/)
- Para Android: Android SDK/NDK y **JDK 17–21** (`JAVA_HOME` válido)

## Comandos

```bash
# Desarrollo (hot reload de frontend y backend)
wails3 task dev

# Compilar para la plataforma actual
wails3 task build

# Ejecutar el binario compilado
wails3 task run

# Android
wails3 task android:build
wails3 task android:install
wails3 task android:dev      # HMR con Vite en la PC

# Regenerar los bindings de TypeScript tras tocar un servicio Go
wails3 generate bindings -ts -clean=true

# Chequeo de tipos del frontend
cd frontend && npx svelte-check --tsconfig ./tsconfig.json
```

## Estructura

```
school-tracker/
├── main.go
├── internal/
│   ├── db/          # esquema y consultas SQLite
│   ├── d1/          # cliente y motor de sincronización con Cloudflare D1
│   ├── drive/       # respaldos con Google Drive (OAuth)
│   ├── backup/      # respaldos locales
│   ├── android/     # puente con la capa nativa Android
│   ├── platform/    # rutas y utilidades por sistema
│   ├── syncschema/  # manifiesto de tablas sincronizadas
│   ├── updater/     # comprobación de actualizaciones
│   └── api/         # servicios expuestos al frontend
├── build/           # configuración de build por plataforma (incl. Android)
└── frontend/
    ├── bindings/    # generado, no se versiona
    └── src/
        ├── styles/  # design system (tokens, claro/oscuro)
        └── lib/     # estado, sincronización, PDF, ajustes
```

## Sincronización y respaldos

Los datos viven en un SQLite local. La app replica contra **Cloudflare D1** con
el worker del kit de sincronización de Compass Go y, en paralelo, puede subir
copias a **Google Drive** con OAuth. Todo el trabajo sigue disponible sin
conexión; los cambios se empujan al recuperar red.

## Convenciones

- Identificadores y API en inglés; comentarios, documentación y UI en español.
- Estilo macOS obligatorio: tokens CSS, superficies translúcidas, modales con
  `portalToBody`, selectores propios (`SelectMac`) e iconos SVG (sin emojis).
- El repo original en Tauri es **solo referencia** de lectura.

Ver `AGENTS.md` para el detalle de arquitectura, decisiones y *gotchas*.

---

<div align="center">
<sub>De Tauri a Wails: mismos datos, misma aula, mejor escritorio.</sub>
</div>
