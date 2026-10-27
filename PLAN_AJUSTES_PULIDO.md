# Plan de Pulido y Estandarización de Módulos de Ajustes (macOS Style)

Este documento detalla las tareas de pulido visual, consistencia de diseño macOS, uso estricto de design tokens y alineación de cuadrícula para los módulos de configuración recientemente desacoplados de `AjustesPage`.

---

## 1. Objetivos

1. **Cumplimiento estricto de la Regla #0 (macOS Style)**:
   - Eliminar cualquier estilo hardcodeado o inline (`rgba(255,255,255,...)`, `#e2e8f0`, etc.).
   - Soporte impecable tanto en **modo claro** como en **modo oscuro**.
   - Preservar las reglas de interacción (sin efecto rebote en hover, solo cambio de color/borde/sombra; active con ligero hundimiento de 1px).
   - Botones con `type="button"` y clases base del sistema (`.btn-mac`).

2. **Restaurar el layout original equilibrado de 6 columnas en Escritorio (`AppGeneral.svelte`)**:
   - En la versión original de `AjustesPage`, la cuadrícula de escritorio emparejaba las tarjetas:
     - 2 tarjetas altas (`grid-column: span 3` cada una): **Apariencia** y **Color de Resaltado**.
     - 3 tarjetas compactas (`grid-column: span 2` cada una): **Color por Sexo**, **Navegador Login** e **Idioma**.
   - Modularizar `AppColors` o permitir que `AppGeneral` monte las tarjetas de forma plana en la cuadrícula de 6 columnas para evitar huecos asimétricos.

3. **Estandarizar `ColorPickerSexo.svelte`**:
   - Migrar todos los estilos inline a bloques `<style>` con tokens: `var(--bg-tertiary)`, `var(--border)`, `var(--border-light)`, `var(--text-primary)`, `var(--text-secondary)`, `var(--radius-sm)`, `var(--radius)`.
   - Reemplazar swatches y presets con tokens y tamaños unificados (`.cfg-swatch`, `.preset-dot`).
   - Ajustar la caja de ejemplo con `preview-box` y chips con acento dinámico lateral (`border-left: 3px solid ...`).

4. **Pulir la tarjeta de Color de Resaltado (`AppColors.svelte`)**:
   - Restaurar el diseño y layout de `.cfg-row` con el swatch clickeable de 42×42px (`.cfg-swatch`), el valor hexadecimal y los presets circulares con aro de selección (`box-shadow: 0 0 0 3px var(--primary-light)`).
   - Restaurar la caja de vista previa con `.preview-box`, `.preview-chip` y texto de muestra consistente con la traducción i18n (`Juan Pérez García` / ejemplo).

5. **Limpieza y corrección de advertencias en `AppLockSettings.svelte`**:
   - Remover el selector CSS no utilizado `.lock-actions + .lock-actions`.
   - Asegurar que todos los botones usen tokens y que el modal montado con `portalToBody` mantenga los tokens macOS (`var(--bg-elevated)`, `var(--modal-overlay)`).

6. **Verificación y compilación**:
   - Ejecutar `npm run check` y `npm run build` en `frontend/` para garantizar cero errores de TypeScript y compilación limpia.

---

## 2. Pasos de Ejecución

- [ ] **Paso 1**: Refactorizar y limpiar `ColorPickerSexo.svelte` eliminando estilos inline, soportando light/dark mode con tokens.
- [ ] **Paso 2**: Ajustar `AppColors.svelte` para separar o exponer limpiamente las tarjetas de "Color de Resaltado" y "Color por Sexo" con el acabado visual original.
- [ ] **Paso 3**: Actualizar `AppGeneral.svelte` para implementar el sistema de rejilla equilibrada de 6 columnas (`cfg-config-grid`) con `span 3` y `span 2`.
- [ ] **Paso 4**: Limpiar advertencias en `AppLockSettings.svelte` y afinar detalles en `AppAppearance.svelte`.
- [ ] **Paso 5**: Comprobar el build de producción (`npm run build`) y verificación de tipos.
