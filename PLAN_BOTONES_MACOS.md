# Plan de implementación — Botones estilo macOS

**Proyecto:** School Tracker (Go + Wails v3 + Svelte 5)  
**Área:** Diseño visual / componentes de botón  
**Prioridad:** Alta — inicia por `AsistenciaPage`, luego se extiende al resto del programa  
**Convención obligatoria:** estilo macOS en TODO el proyecto (tokens CSS, sin hardcodear colores/radios/sombras, sin `:hover` con `transform`, íconos SVG inline, modo claro/oscuro).

---

## 1. Diagnóstico del estado actual

Se revisaron `BotonMod.svelte`, `lib/botones.ts`, `AsistenciaPage.svelte`, `components.css`, `variables.css`, `utilities.css`, `BtnRail.svelte` y `FiltroRail.svelte`.

| Problema | Dónde | Por qué rompe el look macOS |
|---|---|---|
| `<button>` con estilos inline hardcodeados | `AsistenciaPage.svelte` (líneas ~3104–3260) | Colores, radios y sombras no usan tokens CSS; no hay consistencia claro/oscuro |
| `transform: translateY(-1px)` en `:hover` | `AsistenciaPage.svelte` (líneas 3107–3108) | **Prohibido**: macOS no hace "rebote" al pasar el mouse; solo cambia color/borde/sombra |
| `border-left: 2px solid` como acento | `AsistenciaPage.svelte` (panel "Sin clases", ~3251–3260) | **Prohibido**: el acento va en un ícono pequeño o barra de 3px, nunca en borde grueso ni fondo |
| `BotonMod` con radio `12px` | `BotonMod.svelte` (línea 120) | Los controles deben usar `var(--radius-sm)` = 7px; 12px es para menús |
| Múltiples patrones de botón que no coinciden | `BotonMod`, `rail-btn`, inline `<button>` | Cada página se ve distinta; no hay familia de botones unificada |
| Íconos de 14px en chip circular | `BotonMod.svelte` | macOS usa íconos de 16×16 en botones de acción |

---

## 2. Objetivo (look macOS moderno)

- **Una familia única de botones** basada en tokens CSS (`--btn-*`), nunca valores hardcodeados.
- Superficie translúcida (`backdrop-filter: var(--blur)`) + borde de 1px.
- Radio `7px` (controles) en desktop; `32–36px` de alto en móvil.
- Desktop: altura fija **42px**, padding horizontal `0.95rem`, gap `0.5rem`, fuente `0.8rem`, ícono SVG **16×16**.
- Sin `:hover` con `transform` (no hay rebote). Sí `:active` (se hunde 1px).
- Acento de categoría solo en color de texto/borde sutil, nunca en fondo ni borde grueso.
- Soporte completo modo claro y oscuro.

---

## 3. Plan paso a paso

### Fase A — Design system: tokens base y clase `.btn-mac`

1. Agregar variables de botón en `frontend/src/styles/variables.css` (`--btn-bg`, `--btn-border`, `--btn-text`, `--btn-hover`, `--btn-active`, `--btn-shadow`, `--btn-radius`, `--btn-h`, desktop y móvil) para temas light y dark.
2. Crear clase base `.btn-mac` en `frontend/src/styles/components.css` (estilo compartido: flex, altura, radio, borde, transición solo de color/fondo/sombra, sin `transform` en hover).
3. Crear variantes de tono como clases utilitativas (`.btn-primary`, `.btn-success`, `.btn-danger`, `.btn-warning`, `.btn-info`, `.btn-ghost`) que solo cambien color de texto y borde, nunca fondo sólido.

### Fase B — Refactor `BotonMod.svelte`

4. Reescribir `BotonMod` para usar `.btn-mac` + variantes de tono.
   - Altura 42px desktop / 36px móvil.
   - Radio `var(--radius-sm)` (7px).
   - Ícono SVG 16×16 (no chip circular de 24px con ícono 14px).
   - Eliminar `:hover` con `transform`; mantener solo color/borde.
   - Mantener la API (`opts`, `tono`, `compacto`, `bind:ref`) para no romper las páginas que ya lo usan.
5. Actualizar `lib/botones.ts` si hace falta para que los tonos mapeen a las nuevas clases CSS.

### Fase C — AsistenciaPage: reemplazar TODOS los botones (inicio solicitado)

6. Reemplazar los `<button>` inline de la barra de acciones (Imprimir/PDF, etc.) por `BotonMod` o botones `.btn-mac`, usando tokens y 42px desktop / 36px móvil.
7. Reemplazar los botones del panel "Sin clases" (`pop-sem` con `border-left: 2px`) por botones macOS con acento en color de texto + borde sutil.
8. Revisar los `BotonMod` existentes (Limpiar, Rellenar, Guardar, Sin clases en móvil) para que usen la nueva altura/radio/ícono.
9. Eliminar `onmouseenter`/`onmouseleave` con `translateY` y `onmousedown` con `translateY` (rebote prohibido); dejar solo `:active` en CSS.
10. Verificar que los botones dentro de modales mantengan su estilo de modal (no forzar 42px ahí).

### Fase D — Extender al resto del programa (después de AsistenciaPage)

11. `EstudiantesPage`: BotonMod (Nuevo, Importar, Plantilla, Exportar, Ayuda, Seleccionar, Retirar, Deseleccionar, Reactivar) → nuevo estilo.
12. `NotasPage`: BotonMod (Acciones, Deshacer, Rehacer, Guardar) → nuevo estilo.
13. `BtnRail` y `rail-btn` (utilities.css): unificar con la misma familia (mismo radio, altura, hover).
14. Cualquier `<button>` suelto restante que use estilos inline.

### Fase E — Verificación

15. `npx svelte-check --tsconfig ./tsconfig.json` → 0 errores.
16. `npm run build` (frontend) → OK.
17. Revisar visualmente en modo claro y oscuro, desktop y móvil.

---

## 4. Alcance de esta primera entrega (AsistenciaPage)

Solo `frontend/src/svelte/AsistenciaPage.svelte` y los archivos compartidos que toque (`BotonMod.svelte`, `lib/botones.ts`, `variables.css`, `components.css`, `utilities.css`). No se tocan `EstudiantesPage`, `NotasPage` ni otras en esta fase.

---

## 5. Reglas de diseño a respetar (extraído de AGENTS.md)

- **Nunca hardcodear** colores, radios o sombras en un componente: se usan las variables CSS.
- Superficies translúcidas con `backdrop-filter: var(--blur)` y `border: 1px solid var(--border)`.
- **SIN rebote en `:hover`**: en hover nunca se mueve ni se escala nada (`transform: translate*` / `scale()`), ni el elemento ni sus hijos. Solo cambia el fondo, el borde o la sombra.
- El feedback de pulsación (`:active`) sí se permite (el control se hunde un píxel).
- **Íconos**: SVG inline (`fill="none"`, `stroke="currentColor"`, `stroke-width="1.7"`). Nada de emojis como iconos.
- **Modales**: montar con `portalToBody`.
- Botones de acción desktop: altura 42px, padding horizontal 0.95rem, gap 0.5rem, fuente 0.8rem, border-radius `var(--radius-sm)` e ícono SVG 16×16.
- En móvil se permiten tamaños compactos (28–36px).