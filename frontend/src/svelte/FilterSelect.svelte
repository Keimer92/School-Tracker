<!--
  FilterSelect — selector de filtro.

  Antes era un `<select>` NATIVO. Se reemplazó por `SelectMac` (popover con
  checkmark y navegación con teclado) por dos motivos:

  1. En el WebView de Android un `<select>` se pinta como popup del sistema y
     dispara un `click` sintético que cierra el modal que lo contiene (GOTCHA
     "select fantasma").
  2. Un `<select>` nativo no se puede estilar con los tokens del design system
     (estilo macOS obligatorio en TODO el proyecto).

  La API PÚBLICA no cambia: `value`, `onChange`, `options`, `placeholder`,
  `isMobile` y `style` siguen igual, y `onChange` sigue recibiendo
  `number | string` (número si el `value` actual es numérico).
-->
<script lang="ts">
  import SelectMac from './SelectMac.svelte';

  let { value, onChange, options, placeholder, isMobile = false, style = '', disabled = false }: {
    value: number | string;
    onChange: (v: number | string) => void;
    options: { id: number | string; nombre: string }[];
    placeholder?: string;
    isMobile?: boolean;
    style?: string;
    disabled?: boolean;
  } = $props();

  /**
   * El `placeholder` se comporta como la opción "vacía" (id 0), igual que el
   * `<option value={0}>` del `<select>` original.
   */
  const opts = $derived(
    placeholder ? [{ id: 0, nombre: placeholder }, ...options] : options
  );

  function handle(v: string | number) {
    // `v` llega como el id ORIGINAL de la opción (número si el id es numérico).
    // Igual que el `<select>` original: si el `value` actual es numérico se
    // devuelve un número; si es texto, un string.
    onChange(typeof value === 'number' ? Number(v) : String(v));
  }
</script>

<!--
  El `style` que antes se aplicaba al `<select>` va al contenedor: es el
  "equivalente" de ancho/alto/tipografía del filtro (el `style` va al FINAL,
  así un valor pasado por la página pisa al de acá, como antes).

  `--sm-h: 0px` le dice a `SelectMac` que el control NO imponga un alto
  mínimo: se estira al alto del contenedor (así, si la página pasa un
  `height` en el `style`, el control lo sigue y no queda con un alto fijo
  desfasado).
-->
<div
  class="fs-wrap"
  class:movil={isMobile}
  style="display:flex; align-items:stretch; width:100%; min-width:0; height:{isMobile ? '28px' : '32px'}; font-size:{isMobile ? '0.7rem' : '0.75rem'}; --sm-h:0px; --sm-fs:1em; {style}"
>
  <SelectMac
    label=""
    value={String(value)}
    options={opts}
    placeholder={placeholder ?? 'Seleccionar…'}
    disabled={disabled}
    onchange={handle}
  />
</div>
