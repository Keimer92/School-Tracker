<!--
  FiltroRail — riel de filtros INLINE para Android.

  Es el patrón que reemplazó a los modales de filtros (`FiltersModalAndroid`) en
  `NotasPage` y que ahora comparten Asistencia y Estudiantes: los selectores de
  catálogo viven en la propia página, sin el rodeo Filtros → elegir → Aplicar.

  ⚠️ El riel es una REJILLA QUE ENVUELVE (`display:grid` +
  `repeat(auto-fit,minmax(84px,1fr))`), NO un `flex` de una fila con
  `overflow-x`. Con scroll lateral en un teléfono de 360px solo quedaban ~3 de
  los 7 filtros a la vista: los de la derecha existían pero no se descubrían.

  Los hijos se pasan como snippet, así que el CSS de los controles va con
  `:global(...)`: el nodo lo acuña el PADRE, no este componente.

  ⚠️ Los selectores son `SelectMac` (popover propio), NUNCA `<select>` nativo:
  en el WebView de Android el nativo se pinta como popup del sistema y dispara
  un `click` sintético que cierra el modal que lo contiene. Por eso acá ya no
  hay reglas para `select`: se estilan los controles del popover.
-->
<script lang="ts">
  import type { Snippet } from "svelte";

  let {
    children,
    estilo = "",
  }: { children: Snippet; estilo?: string } = $props();
</script>

<div class="filtro-rail" style={estilo}>{@render children()}</div>

<style>
  .filtro-rail {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(84px, 1fr));
    gap: 0.5rem;
    /* Tamaño por defecto de los selectores del riel (los `SelectMac` que se
       cuelgan directamente). Va en el riel, no en el control, para que un
       `FilterSelect` más abajo pueda sobrescribirlo con su propio valor. */
    --sm-h: 32px;
    --sm-fs: 0.72rem;
    --sm-fw: 600;
  }
</style>
