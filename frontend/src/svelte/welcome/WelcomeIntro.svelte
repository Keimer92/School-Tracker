<script lang="ts">
  /**
   * First-run product tour.
   *
   * Shown by `WelcomePage` before the landing cards the first time the app
   * runs. It is a self-contained module: it only owns the slides, the
   * transitions and the keyboard/swipe navigation; the "seen" flag and the
   * replay entry point live in `WelcomePage`.
   */
  import { t, type Clave } from "../../lib/i18n.svelte";
  import appIcon from "../../assets/app-icon.png";

  let { onFinish }: { onFinish: () => void } = $props();

  type Slide = {
    title: Clave;
    desc: Clave;
    chips: Clave[];
    /** Token reference, so light/dark and the solidity slider keep applying. */
    accent: string;
    icon: string;
  };

  const ICON = {
    school: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 21h18"/><path d="M5 21V8l7-4 7 4v13"/><path d="M9.5 21v-5.5h5V21"/><path d="M9.5 10.5h.01M14.5 10.5h.01"/></svg>`,
    calendar: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2.5"/><path d="M8 3v4M16 3v4M3 10h18"/><path d="m9 15.5 2 2 4-4"/></svg>`,
    grades: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="4.5" y="4" width="15" height="17" rx="2.5"/><path d="M9 4v2.5h6V4"/><path d="M9 17v-4M12 17v-7M15 17v-2.5"/></svg>`,
    report: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M9 13h6M9 17h4"/></svg>`,
    cloud: `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M17.5 19H7a4 4 0 0 1-.6-7.96A5.5 5.5 0 0 1 17.2 10.2 4.5 4.5 0 0 1 17.5 19z"/><path d="M12 17v-5"/><path d="m9.75 14.25 2.25-2.25 2.25 2.25"/></svg>`,
  };

  const slides: Slide[] = [
    {
      title: "intro.slide1.title",
      desc: "intro.slide1.desc",
      chips: ["intro.slide1.chip1", "intro.slide1.chip2", "intro.slide1.chip3"],
      accent: "var(--primary-color)",
      icon: ICON.school,
    },
    {
      title: "intro.slide2.title",
      desc: "intro.slide2.desc",
      chips: ["intro.slide2.chip1", "intro.slide2.chip2", "intro.slide2.chip3"],
      accent: "var(--success)",
      icon: ICON.calendar,
    },
    {
      title: "intro.slide3.title",
      desc: "intro.slide3.desc",
      chips: ["intro.slide3.chip1", "intro.slide3.chip2", "intro.slide3.chip3"],
      accent: "var(--warning)",
      icon: ICON.grades,
    },
    {
      title: "intro.slide4.title",
      desc: "intro.slide4.desc",
      chips: ["intro.slide4.chip1", "intro.slide4.chip2", "intro.slide4.chip3"],
      accent: "var(--info)",
      icon: ICON.report,
    },
    {
      title: "intro.slide5.title",
      desc: "intro.slide5.desc",
      chips: ["intro.slide5.chip1", "intro.slide5.chip2", "intro.slide5.chip3"],
      accent: "var(--purple, var(--primary-color))",
      icon: ICON.cloud,
    },
  ];

  let index = $state(0);

  const slide = $derived(slides[index]);
  const isLast = $derived(index === slides.length - 1);

  function goTo(i: number) {
    const target = Math.min(slides.length - 1, Math.max(0, i));
    if (target !== index) index = target;
  }

  function next() {
    if (isLast) onFinish();
    else goTo(index + 1);
  }

  function prev() {
    goTo(index - 1);
  }

  function handleKeydown(e: KeyboardEvent) {
    if (e.defaultPrevented) return;
    if (e.key === "ArrowRight") {
      e.preventDefault();
      next();
    } else if (e.key === "ArrowLeft") {
      e.preventDefault();
      prev();
    }
  }

  /* Horizontal swipe on touch screens. Kept as an action (instead of inline
     pointer handlers) so the stage stays a plain presentational element. */
  function swipe(node: HTMLElement, handlers: { next: () => void; prev: () => void }) {
    let start: { x: number; y: number; id: number } | null = null;

    const down = (e: PointerEvent) => {
      if (e.pointerType !== "touch") return;
      start = { x: e.clientX, y: e.clientY, id: e.pointerId };
    };
    const up = (e: PointerEvent) => {
      if (!start || e.pointerId !== start.id) return;
      const dx = e.clientX - start.x;
      const dy = e.clientY - start.y;
      start = null;
      if (Math.abs(dx) < 48 || Math.abs(dx) < Math.abs(dy)) return;
      if (dx < 0) handlers.next();
      else handlers.prev();
    };
    const cancel = () => {
      start = null;
    };

    node.addEventListener("pointerdown", down);
    node.addEventListener("pointerup", up);
    node.addEventListener("pointercancel", cancel);

    return {
      update(h: { next: () => void; prev: () => void }) {
        handlers = h;
      },
      destroy() {
        node.removeEventListener("pointerdown", down);
        node.removeEventListener("pointerup", up);
        node.removeEventListener("pointercancel", cancel);
      },
    };
  }
</script>

<svelte:window onkeydown={handleKeydown} />

<section
  class="intro-shell"
  style="--intro-accent: {slide.accent}"
  aria-label={t("intro.aria")}
>
  <header class="intro-topbar">
    <div class="intro-brand">
      <img src={appIcon} alt="" draggable="false" />
      <span>{t("welcome.appTitle")}</span>
    </div>
    <button class="btn-mac btn-ghost intro-skip" onclick={onFinish}>{t("intro.skip")}</button>
  </header>

  <div class="intro-progress" aria-hidden="true">
    <span style="width: {((index + 1) / slides.length) * 100}%"></span>
  </div>

  <div class="intro-stage" use:swipe={{ next, prev }}>
    {#key index}
      <article class="intro-slide" aria-roledescription="slide">
        <div class="intro-visual" aria-hidden="true">
          <div class="intro-ring ring-outer"></div>
          <div class="intro-ring ring-inner"></div>
          <div class="intro-orbit"></div>
          <span class="intro-spark s1"></span>
          <span class="intro-spark s2"></span>
          <span class="intro-spark s3"></span>
          <div class="intro-disc">{@html slide.icon}</div>
        </div>

        <div class="intro-copy">
          <span class="intro-kicker">{t("intro.step", { n: index + 1, total: slides.length })}</span>
          <h2>{t(slide.title)}</h2>
          <p>{t(slide.desc)}</p>
          <div class="intro-chips">
            {#each slide.chips as chip}
              <span class="intro-chip">{t(chip)}</span>
            {/each}
          </div>
        </div>
      </article>
    {/key}
  </div>

  <footer class="intro-footer">
    <button class="btn-mac intro-prev" onclick={prev} disabled={index === 0}>
      <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m14 6-6 6 6 6"/></svg>
      {t("intro.prev")}
    </button>

    <div class="intro-dots" role="group" aria-label={t("intro.dots")}>
      {#each slides as _s, i}
        <button
          class="intro-dot"
          class:on={i === index}
          aria-label={t("intro.dot", { n: i + 1 })}
          aria-current={i === index ? "step" : undefined}
          onclick={() => goTo(i)}
        ></button>
      {/each}
    </div>

    <button class="btn-mac btn-primary intro-next" onclick={next}>
      {isLast ? t("intro.start") : t("intro.next")}
      {#if isLast}
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5"/></svg>
      {:else}
        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m10 6 6 6-6 6"/></svg>
      {/if}
    </button>
  </footer>
</section>

<style>
  .intro-shell {
    width: 100%;
    max-width: 1020px;
    min-height: calc(100dvh - 4rem);
    margin: auto;
    display: flex;
    flex-direction: column;
    gap: 1.1rem;
  }

  /* ── Top bar ── */
  .intro-topbar {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    /* Leaves room for the floating language picker (fixed at top right). */
    padding-right: 3rem;
  }

  .intro-brand {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    font-size: 0.92rem;
    font-weight: 700;
    letter-spacing: -0.01em;
    color: var(--text-primary);
  }

  .intro-brand img {
    width: 28px;
    height: 28px;
    border-radius: var(--radius-sm);
    box-shadow: var(--shadow-sm);
    user-select: none;
    -webkit-user-drag: none;
  }

  .intro-skip {
    margin-left: auto;
    height: 34px;
    font-size: 0.76rem;
    color: var(--text-secondary);
  }

  /* ── Progress ── */
  .intro-progress {
    height: 3px;
    border-radius: 999px;
    background: var(--bg-tertiary);
    overflow: hidden;
  }

  .intro-progress span {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--intro-accent);
    transition: width 0.35s cubic-bezier(0.22, 1, 0.36, 1), background 0.35s ease;
  }

  /* ── Stage / slide ── */
  .intro-stage {
    flex: 1;
    display: flex;
    min-height: 0;
    padding: 0.5rem 0;
    touch-action: pan-y;
  }

  .intro-slide {
    flex: 1;
    display: grid;
    grid-template-columns: minmax(0, 0.9fr) minmax(0, 1.1fr);
    align-items: center;
    gap: 2.75rem;
    width: 100%;
    animation: intro-reveal 0.45s cubic-bezier(0.22, 1, 0.36, 1) both;
  }

  /* ── Visual ── */
  .intro-visual {
    position: relative;
    width: 100%;
    max-width: 330px;
    aspect-ratio: 1;
    margin: 0 auto;
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .intro-ring {
    position: absolute;
    border-radius: 50%;
    pointer-events: none;
  }

  .ring-outer {
    inset: 0;
    border: 1px dashed color-mix(in srgb, var(--intro-accent) 38%, transparent);
    animation: intro-spin 34s linear infinite;
  }

  .ring-inner {
    inset: 13%;
    border: 1px solid color-mix(in srgb, var(--intro-accent) 16%, transparent);
    animation: intro-spin 22s linear infinite reverse;
  }

  .intro-orbit {
    position: absolute;
    inset: 0;
    animation: intro-spin 34s linear infinite;
    pointer-events: none;
  }

  .intro-orbit::before,
  .intro-orbit::after {
    content: "";
    position: absolute;
    border-radius: 50%;
    background: var(--intro-accent);
    box-shadow: 0 0 12px color-mix(in srgb, var(--intro-accent) 70%, transparent);
  }

  .intro-orbit::before {
    top: -3px;
    left: calc(50% - 4px);
    width: 8px;
    height: 8px;
  }

  .intro-orbit::after {
    bottom: 6%;
    left: 12%;
    width: 5px;
    height: 5px;
    opacity: 0.7;
  }

  .intro-disc {
    position: relative;
    z-index: 2;
    width: 46%;
    aspect-ratio: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: 50%;
    color: var(--intro-accent);
    background: var(--bg-elevated);
    border: 1px solid var(--border);
    box-shadow:
      var(--shadow-lg),
      0 0 70px color-mix(in srgb, var(--intro-accent) 18%, transparent);
    animation: intro-float 5.5s ease-in-out infinite;
  }

  .intro-disc :global(svg) {
    width: 58%;
    height: 58%;
    display: block;
  }

  /* Decorative sparks that pulse around the disc. */
  .intro-spark {
    position: absolute;
    border-radius: 50%;
    background: color-mix(in srgb, var(--intro-accent) 80%, transparent);
    opacity: 0;
    animation: intro-pulse 3.4s ease-in-out infinite;
  }

  .intro-spark.s1 {
    top: 22%;
    left: 3%;
    width: 6px;
    height: 6px;
  }

  .intro-spark.s2 {
    top: 4%;
    right: 22%;
    width: 4px;
    height: 4px;
    animation-delay: 1.1s;
  }

  .intro-spark.s3 {
    bottom: 14%;
    right: 5%;
    width: 7px;
    height: 7px;
    animation-delay: 2s;
  }

  /* ── Copy ── */
  .intro-copy {
    display: flex;
    flex-direction: column;
    gap: 0.85rem;
    max-width: 500px;
  }

  .intro-kicker {
    font-size: 0.7rem;
    font-weight: 700;
    letter-spacing: 0.09em;
    text-transform: uppercase;
    color: var(--intro-accent);
    animation: intro-up 0.45s 0.04s cubic-bezier(0.22, 1, 0.36, 1) both;
  }

  .intro-copy h2 {
    margin: 0;
    font-size: clamp(1.5rem, 2.6vw, 2.05rem);
    font-weight: 700;
    line-height: 1.16;
    letter-spacing: -0.02em;
    color: var(--text-primary);
    animation: intro-up 0.45s 0.09s cubic-bezier(0.22, 1, 0.36, 1) both;
  }

  .intro-copy p {
    margin: 0;
    font-size: 0.92rem;
    line-height: 1.6;
    color: var(--text-secondary);
    animation: intro-up 0.45s 0.14s cubic-bezier(0.22, 1, 0.36, 1) both;
  }

  .intro-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.45rem;
    margin-top: 0.3rem;
    animation: intro-up 0.45s 0.2s cubic-bezier(0.22, 1, 0.36, 1) both;
  }

  .intro-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.36rem 0.72rem;
    border-radius: 999px;
    font-size: 0.72rem;
    font-weight: 600;
    color: var(--text-secondary);
    background: var(--bg-tertiary);
    border: 1px solid var(--border);
  }

  .intro-chip::before {
    content: "";
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--intro-accent);
  }

  /* ── Footer ── */
  .intro-footer {
    display: flex;
    align-items: center;
    gap: 1rem;
    padding-top: 0.2rem;
  }

  .intro-prev,
  .intro-next {
    min-width: 118px;
  }

  .intro-next {
    margin-left: auto;
  }

  .intro-dots {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    margin: 0 auto;
  }

  .intro-dot {
    width: 8px;
    height: 8px;
    padding: 0;
    border: none;
    border-radius: 999px;
    background: var(--border-hover);
    cursor: pointer;
    transition: width 0.25s ease, background 0.25s ease;
    -webkit-tap-highlight-color: transparent;
  }

  .intro-dot:hover:not(.on) {
    background: var(--text-muted);
  }

  .intro-dot:focus-visible {
    outline: none;
    box-shadow: 0 0 0 3px var(--primary-light);
  }

  .intro-dot.on {
    width: 22px;
    background: var(--intro-accent);
  }

  /* ── Motion ── */
  @keyframes intro-reveal {
    from {
      opacity: 0;
      transform: translateY(14px);
    }
    to {
      opacity: 1;
      transform: none;
    }
  }

  @keyframes intro-up {
    from {
      opacity: 0;
      transform: translateY(10px);
    }
    to {
      opacity: 1;
      transform: none;
    }
  }

  @keyframes intro-spin {
    to {
      transform: rotate(360deg);
    }
  }

  @keyframes intro-float {
    0%,
    100% {
      transform: translateY(0);
    }
    50% {
      transform: translateY(-7px);
    }
  }

  @keyframes intro-pulse {
    0%,
    100% {
      opacity: 0.15;
      transform: scale(0.8);
    }
    50% {
      opacity: 0.85;
      transform: scale(1.15);
    }
  }

  /* ── Responsive ── */
  @media (max-width: 820px) {
    /* Keep the full-height shell: with `min-height: auto` the parent's auto
       margins centered the whole tour and the topbar floated mid-screen. */
    .intro-shell {
      gap: 0.9rem;
    }

    .intro-topbar {
      padding-right: 2.6rem;
    }

    .intro-stage {
      padding: 0;
    }

    .intro-slide {
      grid-template-columns: 1fr;
      gap: 1.3rem;
      text-align: center;
      align-content: center;
    }

    .intro-visual {
      max-width: 210px;
    }

    .intro-disc :global(svg) {
      width: 54%;
      height: 54%;
    }

    .intro-copy {
      align-items: center;
      max-width: none;
      gap: 0.7rem;
    }

    .intro-copy h2 {
      font-size: 1.4rem;
    }

    .intro-copy p {
      font-size: 0.86rem;
    }

    .intro-chips {
      justify-content: center;
    }

    .intro-footer {
      gap: 0.6rem;
    }

    .intro-prev,
    .intro-next {
      min-width: 0;
    }

    .intro-dots {
      gap: 0.35rem;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .intro-slide,
    .intro-disc,
    .intro-ring,
    .intro-orbit,
    .intro-spark,
    .intro-kicker,
    .intro-copy h2,
    .intro-copy p,
    .intro-chips {
      animation: none;
    }

    .intro-progress span,
    .intro-dot {
      transition: none;
    }
  }
</style>
