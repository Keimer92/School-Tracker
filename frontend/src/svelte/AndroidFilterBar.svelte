<!--
  AndroidFilterBar — the Android counterpart of the `FilterContainer +
  FilterGroup + SelectChip` desktop bar.

  Name is English on purpose: `AGENTS.md` requires new identifiers, comments and
  docs in English, even though sibling components of this kit carry Spanish names
  (`FiltroRail`, `BotonMod`, `ModoToggle`).

  The reference is `AsistenciaPage`: one row with the mode toggle and the search
  field, a wrapping rail of catalog filters, then a single row of `.rail-btn`
  action chips. All of that geometry lives here and in the `.tb-*` block of
  `styles/utilities.css`, so the three pages cannot drift apart again. Callers
  pass content as snippets and get no styling escape hatch — needing a new knob
  means the design changed for every page, not for one.

  Rules the call sites follow:
    - The rail is FILTERS ONLY. Action chips go in `actions` (or `actionsSecond`
      when a phone-width row cannot hold them), never as rail cells.
    - Rail cells are `<div title={…} style="min-width:0"><FilterSelect … /></div>`;
      conditional cells (`{#if}` on the period, the date picker) stay in the page.
    - A chip that anchors its own popover is wrapped by the page in
      `<div class="tb-anchor" bind:this={…}>…</div>`. Popovers positioned from
      viewport coordinates (`portalToBody`) need no anchor.
    - `lead` receives a bare control; this component provides the `.tb-lead` cell.
-->
<script lang="ts">
  import type { Snippet } from "svelte";
  import FilterContainer from "./FilterContainer.svelte";
  import FiltroRail from "./FiltroRail.svelte";

  let {
    mode,
    search,
    cells,
    lead,
    actions,
    actionsSecond,
    className = "",
  }: {
    mode: Snippet;
    search: Snippet;
    cells: Snippet;
    lead?: Snippet;
    actions: Snippet;
    actionsSecond?: Snippet;
    className?: string;
  } = $props();
</script>

<!--
  `isMobile` is hardcoded: on Android landscape the page still reports a wide
  window, and forwarding the flag used to hand this bar the desktop wrapping, the
  1.5rem bottom margin and 32px filters. The 0.5rem padding is what the desktop
  branch of the reference asks for on phones.
-->
<FilterContainer isMobile className={className} style="padding:0.5rem">
  <div class="tb-rows">
    <div class="tb-row">
      <div class="tb-mode">{@render mode()}</div>
      <div class="tb-search">{@render search()}</div>
    </div>

    <FiltroRail estilo="width:100%;margin-bottom:0.3rem">
      {@render cells()}
    </FiltroRail>

    <div class="tb-actions">
      {#if lead}
        <div class="tb-lead">{@render lead()}</div>
      {/if}
      {@render actions()}
    </div>

    {#if actionsSecond}
      <div class="tb-actions">{@render actionsSecond()}</div>
    {/if}
  </div>
</FilterContainer>
