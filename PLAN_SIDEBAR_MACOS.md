# Plan de rediseño del Sidebar (estilo macOS) — escritorio

> Plan de implementación para el sidebar de la app en modo escritorio.
> El objetivo es que el sidebar siga el lenguaje visual de macOS
> (Finder / Preferencias del Sistema): vibrancy, píldora de selección,
> espaciado respirable, iconos monocromos, cards compactas al pie.

## Alcance

- Solo afecta a `frontend/src/svelte/Sidebar.svelte` y a los tokens/estilos
  compartidos (`frontend/src/App.css`, `frontend/public/style.css`).
- No cambia la estructura de navegación ni los tabs.
- Móvil (drawer) mantiene su estilo actual; los cambios son `@media (min-width: 769px)`
  o selectores `.sidebar` sin `.drawer`.
- No se toca la lógica de hover del acordeón de Configuración (ya arreglada).

## Fases

### Fase 1 — Bajo riesgo, alto impacto (implementar primero)

1. **Vibrancy (vidrio esmerilado)**
   - Bajar la opacidad de `--sidebar-bg` (claro: `rgba(245,245,247,0.72)`,
     oscuro: `rgba(30,30,32,0.6)`) para que el `backdrop-filter: blur(16px)` existente
     tenga algo que desenfocar.
   - Archivo: `frontend/src/App.css` (variables `--sidebar-bg` en light/dark).

2. **Píldora de selección**
   - Aumentar `border-radius` del `.sidebar .sidebar-button` de `--radius-sm` (7px)
     a `--radius` (12px) o un valor fijo de 10px.
   - Añadir transición suave: `transition: background 0.18s cubic-bezier(0.22, 1, 0.36, 1), color 0.18s ...`.
   - Archivo: `frontend/src/svelte/Sidebar.svelte` (CSS interno).

3. **Espaciado de secciones + divisores**
   - `.sidebar-section-header`: `margin-top: 12px`, `padding: 16px 10px 6px`,
     `font-size: 0.62rem`, `letter-spacing: 0.1em`.
   - Añadir un divisor de 1px (`--border`) entre grupos grandes (Dashboard/Notas/
     Estudiantes vs Generales) mediante un elemento `<div class="sidebar-divider">`
     o un `border-top` en el primer header de cada grupo.
   - Archivo: `frontend/src/svelte/Sidebar.svelte`.

4. **Iconos a 16px**
   - `.nav-ico svg`: de 18×18 a 16×16.
   - `.nav-ico`: de 26×26 a 22×22.
   - Archivo: `frontend/src/svelte/Sidebar.svelte`.

### Fase 2 — Impacto medio

5. **CloudCards compactas al pie (sticky)**
   - Compactar `CloudCards.svelte` a una sola fila: avatar (24px) + estado + chevron.
   - En el sidebar, envolver en un contenedor `position: sticky; bottom: 0` con
     un gradiente de desvanecimiento arriba (`mask-image` o `::before` con gradiente)
     para que el scroll no corte bruscamente.
   - Archivos: `frontend/src/svelte/CloudCards.svelte`, `frontend/src/svelte/Sidebar.svelte`.

6. **Scrollbar oculta hasta hover**
   - En `.sidebar`: `scrollbar-width: thin`; ocultar la barra por defecto y
     mostrarla en `:hover` (webkit + firefox).
   - Archivo: `frontend/src/svelte/Sidebar.svelte` (CSS interno) o `App.css`.

7. **Quitar el filete de acento lateral**
   - Eliminar el `::after` de 3px en `.sidebar-button.acc-sel` y confiar en el
     relleno azul del activo.
   - Archivo: `frontend/src/svelte/Sidebar.svelte`.

### Fase 3 — Mayor trabajo (opcional)

8. **Handle de resize del ancho**
   - Añadir un drag handle en el borde derecho del sidebar (`cursor: col-resize`)
     para ajustar el ancho entre 180 y 320px, persistiendo en `localStorage`.
   - Archivos: `frontend/src/svelte/Sidebar.svelte`, `frontend/src/App.svelte`.

9. **Animación de entrada escalonada**
   - `animation: fadeInUp 0.3s ease` con `animation-delay` incremental por item.
   - Archivo: `frontend/src/svelte/Sidebar.svelte`.

## Archivos afectados

| Archivo | Cambios |
|---|---|
| `frontend/src/App.css` | Variables `--sidebar-bg` (vibrancy) |
| `frontend/src/svelte/Sidebar.svelte` | Píldora, espaciado, iconos, divisores, scrollbar, acc-sel |
| `frontend/src/svelte/CloudCards.svelte` | Compactación + sticky |

## Criterios de aceptación

- El sidebar se ve translúcido (vibrancy) en claro y oscuro.
- El item activo es una píldora redondeada con transición suave.
- Los grupos tienen divisores y espaciado respirable.
- Los iconos son de 16px.
- Las CloudCards quedan fijas al pie y compactas.
- El scrollbar se oculta hasta hover.
- No se rompe el drawer móvil.
- `npm run build` y `wails3 build` pasan sin errores.

## Estado

- [x] Fase 1
- [x] Fase 2
- [ ] Fase 3
