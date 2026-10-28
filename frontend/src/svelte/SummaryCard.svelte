<!-- SummaryCard.svelte -->
<!-- Reusable summary card component matching the layout from AsistenciaPage -->
<script lang="ts">
  import { fade } from "svelte/transition";

  const { title = "", value = 0, icon = "", accentColor = "--primary-color", showGender = false, genderData = { m: 0, f: 0 }, showIcon = true } = $props();

  // Create local state copies for the card's internal use
  const t = $state(title);
  const v = $state(value);
  const i = $state(icon);
  const a = $state(accentColor);
  const sg = $state(showGender);
  const gd = $state(genderData);
  const si = $state(showIcon);
</script>

<div class="summary-card" transition:fade={{ duration: 150 }}>
  <!-- 3px accent bar at top -->
  <div class="card-accent" style="background: var({{a}})"></div>
  
  {#if si}
    <div class="card-icon">
      {#if i}
        {@html i}
      {:else}
        <svg width="38" height="38" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="12" cy="12" r="10"></circle>
          <path d="M8 14s1.5 2 4 2 4-2 4-2"></path>
          <line x1="9" y1="9" x2="9.01" y2="9"></line>
          <line x1="15" y1="9" x2="15.01" y2="9"></line>
          <line x1="9" y1="15" x2="9.01" y2="15"></line>
          <line x1="15" y1="15" x2="15.01" y2="15"></line>
        </svg>
      {/if}
    </div>
  {/if}
  
  <div class="card-value">{{ v }}</div>
  <div class="card-label">{{ t }}</div>
  
  {#if sg}
    <div class="card-gender">
      <span>{gd.m > 0 ? `M: ${gd.m}` : ""}</span>
      <span>{gd.f > 0 ? `F: ${gd.f}` : ""}</span>
    </div>
  {/if}
</div>

<style>
  /* Card accent bar - 3px height at top */
  .card-accent {
    position: absolute;
    top: 0;
    left: 0;
    right: 0;
    height: 3px;
    border-radius: var(--radius-lg) var(--radius-lg) 0 0;
    background: var(--card-accent, var(--primary-color));
  }
  
  /* Card base styles */
  .summary-card {
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
    border: 1px solid var(--card-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow);
    padding: 0.6rem 0.3rem;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    text-align: center;
    min-height: 74px;
    min-width: 0;
    transition: transform 0.14s ease, border-color 0.14s ease, box-shadow 0.14s ease;
    position: relative;
    overflow: hidden;
  }
  
  .summary-card:hover {
    border-color: var(--card-hover-border);
    box-shadow: var(--shadow-lg);
  }
  
  /* Icon styling */
  .card-icon {
    display: flex;
    align-items: center;
    justify-content: center;
    margin-bottom: 3px;
    line-height: 1;
    color: var(--text-secondary);
  }
  
  .card-icon svg {
    width: 32px;
    height: 32px;
  }
  
  /* Value styling */
  .card-value {
    font-size: 1.15rem;
    font-weight: 700;
    color: var(--text-primary);
    line-height: 1.2;
    margin-bottom: 0.2rem;
  }
  
  /* Label styling */
  .card-label {
    font-size: 0.62rem;
    color: var(--text-muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
    font-weight: 600;
    margin-top: 0.1rem;
  }
  
  /* Gender styling */
  .card-gender {
    display: flex;
    gap: 0.35rem;
    margin-top: 3px;
    font-size: 0.62rem;
    font-weight: 600;
    color: var(--text-secondary);
  }
</style>