<script lang="ts">
  import { onDestroy } from "svelte";
  import {
    getAppSettings,
    loadAppSettings,
    onAppSettingsChange,
    saveAppSettings,
  } from "../../../lib/appSettings";
  import { t } from "../../../lib/i18n.svelte";
  import { applyUiOpacity, DEFAULT_UI_OPACITY } from "../../../lib/theme";
  import SettingsCard from "../SettingsCard.svelte";

  let opacity = $state(DEFAULT_UI_OPACITY);
  // Last value already written to the settings row, so returning the slider to
  // the saved position does not trigger another cloud sync.
  let persisted = $state(DEFAULT_UI_OPACITY);
  let saveTimer: ReturnType<typeof setTimeout> | null = null;

  $effect(() => {
    void loadAppSettings().then(settings => {
      opacity = settings.uiOpacity ?? DEFAULT_UI_OPACITY;
      persisted = opacity;
      applyUiOpacity(opacity);
    });
    const unsubscribe = onAppSettingsChange(settings => {
      opacity = settings.uiOpacity ?? DEFAULT_UI_OPACITY;
      applyUiOpacity(opacity);
    });
    return unsubscribe;
  });

  function persist() {
    if (saveTimer) {
      clearTimeout(saveTimer);
      saveTimer = null;
    }
    if (opacity === persisted) return;
    persisted = opacity;
    void saveAppSettings({ ...getAppSettings(), uiOpacity: opacity });
  }

  function preview(value: number) {
    const next = Math.min(100, Math.max(0, Math.round(value)));
    opacity = next;
    applyUiOpacity(next);
    if (saveTimer) clearTimeout(saveTimer);
    saveTimer = setTimeout(persist, 450);
  }

  function commit() {
    persist();
  }

  onDestroy(() => {
    // Leaving the page with a pending debounce must not lose the value.
    if (saveTimer) persist();
  });
</script>

<SettingsCard
  solid
  title={t("transparency.title")}
  description={t("transparency.description")}
  accent="var(--primary-color)"
  icon='<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 3.5a8.5 8.5 0 0 1 0 17z" fill="currentColor" stroke="none"/><path d="M12 3.5v17"/></svg>'
>
  <div class="tr-grid">
    <div class="tr-controls">
      <div class="tr-head">
        <span class="tr-label">{t("transparency.slider")}</span>
        <span class="tr-value">{opacity}%</span>
      </div>
      <input
        class="tr-range"
        type="range"
        min="0"
        max="100"
        step="1"
        value={opacity}
        style="--pct: {opacity}%"
        aria-label={t("transparency.slider")}
        oninput={(e) => preview(Number(e.currentTarget.value))}
        onchange={commit}
      />
      <div class="tr-scale" aria-hidden="true">
        <span>{t("transparency.transparent")}</span>
        <span>{t("transparency.solid")}</span>
      </div>
      <p class="tr-hint">{t("transparency.hint")}</p>
    </div>

    <div class="tr-preview-wrap">
      <span class="tr-preview-label">{t("transparency.preview")}</span>
      <div class="tr-stage">
        <div class="tr-window">
          <div class="tr-sidebar">
            <span class="tr-logo"></span>
            <span class="tr-nav tr-nav-active"></span>
            <span class="tr-nav"></span>
            <span class="tr-nav"></span>
            <span class="tr-nav tr-nav-short"></span>
          </div>
          <div class="tr-content">
            <div class="tr-card">
              <span class="tr-card-title"></span>
              <span class="tr-line"></span>
              <span class="tr-line tr-line-largo"></span>
              <span class="tr-line tr-line-corto"></span>
            </div>
            <div class="tr-actions">
              <span class="tr-btn"></span>
              <span class="tr-btn tr-btn-accent"></span>
            </div>
          </div>
        </div>
        <div class="tr-modal">
          <div class="tr-modal-head">
            <span></span><span></span><span></span>
          </div>
          <span class="tr-line tr-line-largo"></span>
          <span class="tr-line"></span>
          <div class="tr-modal-actions">
            <span class="tr-btn"></span>
            <span class="tr-btn tr-btn-accent"></span>
          </div>
        </div>
      </div>
    </div>
  </div>
</SettingsCard>

<style>
  .tr-grid {
    display: grid;
    grid-template-columns: minmax(230px, 300px) minmax(0, 1fr);
    gap: 1.25rem;
    align-items: stretch;
  }

  .tr-controls {
    display: flex;
    min-width: 0;
    flex-direction: column;
    justify-content: center;
    gap: 0.55rem;
  }

  .tr-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.75rem;
  }
  .tr-label { color: var(--text-primary); font-size: 0.82rem; font-weight: 600; }
  .tr-value {
    color: var(--primary-color);
    font-size: 0.9rem;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }

  .tr-range {
    -webkit-appearance: none;
    appearance: none;
    width: 100%;
    height: 22px;
    padding: 0;
    border: 0;
    background: transparent;
    cursor: pointer;
  }
  .tr-range::-webkit-slider-runnable-track {
    height: 6px;
    border: 1px solid var(--border-light);
    border-radius: 999px;
    background: linear-gradient(
      to right,
      var(--primary-color) 0%,
      var(--primary-color) var(--pct, 100%),
      var(--bg-active) var(--pct, 100%),
      var(--bg-active) 100%
    );
  }
  .tr-range::-webkit-slider-thumb {
    -webkit-appearance: none;
    width: 18px;
    height: 18px;
    margin-top: -7px;
    border: 1px solid var(--border-hover);
    border-radius: 50%;
    background: var(--bg-secondary);
    box-shadow: var(--shadow-sm);
  }
  .tr-range:focus-visible { outline: none; }
  .tr-range:focus-visible::-webkit-slider-thumb { box-shadow: 0 0 0 3px var(--primary-light); }
  .tr-range::-moz-range-track {
    height: 6px;
    border: 1px solid var(--border-light);
    border-radius: 999px;
    background: var(--bg-active);
  }
  .tr-range::-moz-range-progress {
    height: 6px;
    border-radius: 999px;
    background: var(--primary-color);
  }
  .tr-range::-moz-range-thumb {
    width: 18px;
    height: 18px;
    border: 1px solid var(--border-hover);
    border-radius: 50%;
    background: var(--bg-secondary);
    box-shadow: var(--shadow-sm);
  }

  .tr-scale {
    display: flex;
    justify-content: space-between;
    color: var(--text-muted);
    font-size: 0.68rem;
  }

  .tr-hint { margin: 0; color: var(--text-secondary); font-size: 0.74rem; line-height: 1.45; }

  /* ---------------------------------------------------------- live preview */
  .tr-preview-wrap { display: flex; min-width: 0; flex-direction: column; gap: 0.45rem; }
  .tr-preview-label {
    color: var(--text-muted);
    font-size: 0.66rem;
    font-weight: 700;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }

  .tr-stage {
    position: relative;
    height: 210px;
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background:
      radial-gradient(circle at 16% 18%, color-mix(in srgb, var(--primary-color) 70%, transparent), transparent 55%),
      radial-gradient(circle at 84% 82%, color-mix(in srgb, var(--info) 60%, transparent), transparent 58%),
      linear-gradient(135deg, var(--bg-secondary), var(--bg-primary));
  }

  .tr-window {
    position: absolute;
    inset: 14px;
    display: flex;
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    /* The simulated window itself follows the slider: at 100% it hides the
       wallpaper completely, exactly like the real panels. */
    background: color-mix(
      in srgb,
      var(--bg-primary) calc(40% + 60% * var(--ui-solid)),
      transparent
    );
    box-shadow: var(--shadow);
  }

  .tr-sidebar {
    display: flex;
    width: 92px;
    flex-direction: column;
    gap: 7px;
    padding: 10px 8px;
    border-right: 1px solid var(--border);
    background: var(--sidebar-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  .tr-logo {
    width: 26px;
    height: 26px;
    margin-bottom: 4px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-elevated);
  }
  .tr-nav {
    height: 10px;
    border-radius: 999px;
    background: var(--bg-hover);
  }
  .tr-nav-active { background: color-mix(in srgb, var(--primary-color) 80%, transparent); }
  .tr-nav-short { width: 60%; }

  .tr-content {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 10px;
    padding: 12px;
  }

  .tr-card {
    display: flex;
    flex-direction: column;
    gap: 7px;
    padding: 10px;
    border: 1px solid var(--card-border);
    border-radius: var(--radius-sm);
    background: var(--card-bg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  .tr-card-title {
    width: 42%;
    height: 10px;
    border-radius: 999px;
    background: color-mix(in srgb, var(--text-primary) 45%, transparent);
  }
  .tr-line {
    width: 74%;
    height: 7px;
    border-radius: 999px;
    background: color-mix(in srgb, var(--text-primary) 18%, transparent);
  }
  .tr-line-largo { width: 96%; }
  .tr-line-corto { width: 52%; }

  .tr-actions { display: flex; gap: 8px; margin-top: auto; }
  .tr-btn {
    width: 64px;
    height: 18px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-tertiary);
  }
  .tr-btn-accent {
    border-color: color-mix(in srgb, var(--primary-color) 45%, transparent);
    background: color-mix(in srgb, var(--primary-color) 18%, transparent);
  }

  .tr-modal {
    position: absolute;
    top: 42px;
    right: 18px;
    display: flex;
    width: 46%;
    max-width: 230px;
    flex-direction: column;
    gap: 8px;
    padding: 11px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg-elevated);
    box-shadow: var(--shadow-lg);
    backdrop-filter: var(--blur);
    -webkit-backdrop-filter: var(--blur);
  }
  .tr-modal-head { display: flex; gap: 5px; margin-bottom: 2px; }
  .tr-modal-head span {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--border-hover);
  }
  .tr-modal-actions { display: flex; justify-content: flex-end; gap: 7px; margin-top: 3px; }

  @media (max-width: 900px) {
    .tr-grid { grid-template-columns: minmax(0, 1fr); }
    .tr-stage { height: 190px; }
  }
</style>
