<script lang="ts">
  import type { Snippet } from "svelte";

  let {
    title,
    description = "",
    accent = "var(--primary-color)",
    icon,
    solid = false,
    children,
  }: {
    title: string;
    description?: string;
    accent?: string;
    icon: string;
    /** Opts the card out of the global opacity multiplier (fixed solid base). */
    solid?: boolean;
    children: Snippet;
  } = $props();
</script>

<section class="settings-card" class:settings-card-solid={solid} style="--settings-accent:{accent}">
  <header class="settings-card-head">
    <span class="settings-card-icon" aria-hidden="true">{@html icon}</span>
    <div class="settings-card-heading">
      <h2>{title}</h2>
      {#if description}<p>{description}</p>{/if}
    </div>
  </header>
  <div class="settings-card-body">
    {@render children()}
  </div>
</section>

<style>
  .settings-card {
    display: flex;
    min-width: 0;
    flex-direction: column;
    padding: 1rem 1.1rem 1.1rem;
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    background: var(--card-bg);
    box-shadow: var(--shadow);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", sans-serif;
  }
  .settings-card-head {
    display: flex;
    min-width: 0;
    align-items: flex-start;
    gap: 0.7rem;
  }
  .settings-card-icon {
    display: grid;
    width: 34px;
    height: 34px;
    flex: 0 0 34px;
    place-items: center;
    border: 1px solid color-mix(in srgb, var(--settings-accent) 26%, transparent);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--settings-accent) 14%, transparent);
    color: var(--settings-accent);
  }
  .settings-card-icon :global(svg) { width: 18px; height: 18px; }
  .settings-card-heading { min-width: 0; }
  .settings-card-heading h2 {
    margin: 0;
    color: var(--text-primary);
    font-size: 0.95rem;
    font-weight: 700;
    letter-spacing: -0.01em;
  }
  .settings-card-heading p {
    margin: 0.15rem 0 0;
    color: var(--text-secondary);
    font-size: 0.76rem;
    line-height: 1.4;
  }
  .settings-card-body { min-width: 0; margin-top: 0.9rem; }

  /*
   * Solid variant: a fully opaque surface (not derived from --ui-solid) so the
   * controls that lower every other surface never wash themselves out. The
   * slightly stronger border keeps the card visually distinct while opaque.
   */
  .settings-card.settings-card-solid {
    background: var(--bg-secondary);
    border-color: var(--border-hover);
  }

  @media (max-width: 520px) {
    .settings-card { padding: 0.85rem 0.9rem 0.95rem; }
  }
</style>
