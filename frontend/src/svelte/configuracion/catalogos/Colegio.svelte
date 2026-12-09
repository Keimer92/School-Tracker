<script lang="ts">
  import type { Snippet } from "svelte";
  import CategoryTabContent, { type CategoryConfig, type CategoryItem } from "../../CategoryTabContent.svelte";

  let { config, onConfigClick, headerExtra, accentColor }: {
    config: CategoryConfig;
    onConfigClick?: (item: CategoryItem) => void;
    headerExtra?: Snippet;
    accentColor?: string;
  } = $props();
</script>

<CategoryTabContent {config} {onConfigClick} {headerExtra} {accentColor} />
