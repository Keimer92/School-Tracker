/**
 * Inline SVG bodies shared by the Welcome page and the setup wizard.
 *
 * Each entry is the inner content of a stroked `<svg viewBox="0 0 24 24">`:
 * `fill="none"`, `stroke="currentColor"`, `stroke-width="1.7"`. They are kept
 * as strings so any `{@each}` can inject them with `{@html}` without repeating
 * markup. No emojis anywhere (design system rule).
 */
export const ICONS: Record<string, string> = {
  cloud: '<path d="M6.8 18.5a4.4 4.4 0 0 1-.4-8.8 5.9 5.9 0 0 1 11.4 1.2A3.8 3.8 0 0 1 17.4 18.5Z"/>',
  download: '<path d="M12 3.5v11.5"/><path d="M7.5 10.5 12 15l4.5-4.5"/><path d="M4 16.5v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/>',
  sparkle: '<path d="M11 4.2 12.6 8 16.4 9.6 12.6 11.2 11 15l-1.6-3.8L5.6 9.6 9.4 8Z"/><path d="M17.6 14.4l.8 1.9 1.9.8-1.9.8-.8 1.9-.8-1.9-1.9-.8 1.9-.8Z"/>',
  key: '<circle cx="8" cy="12" r="3.6"/><path d="M11.6 12H21"/><path d="M18 12v3"/><path d="M15 12v2.2"/>',
  chevronRight: '<path d="m9.5 5 7 7-7 7"/>',
  chevronLeft: '<path d="m14.5 5-7 7 7 7"/>',
  calendar: '<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M8 3v4"/><path d="M16 3v4"/><path d="M3.5 10.5h17"/>',
  book: '<path d="M12 6.6S10.2 4.6 4 4.6v13.8c6.2 0 8 2 8 2s1.8-2 8-2V4.6c-6.2 0-8 2-8 2Z"/><path d="M12 6.6v13.8"/>',
  chart: '<path d="M4 20h16"/><path d="M7.5 20v-6"/><path d="M12 20V7"/><path d="M16.5 20v-9"/>',
  users: '<path d="M15.5 19.5V18a4 4 0 0 0-4-4h-3a4 4 0 0 0-4 4v1.5"/><circle cx="10" cy="7" r="3.4"/><path d="M16.5 5.2a3.4 3.4 0 0 1 0 6.6"/><path d="M20.5 19.5V18a4 4 0 0 0-2.6-3.7"/>',
  school: '<path d="M3 20.5h18"/><path d="M5.5 20.5V9.5L12 4.5l6.5 5v11"/><path d="M10 20.5v-5.5h4v5.5"/>',
  check: '<path d="m5 12.6 4.6 4.6L19 7.5"/>',
  warning: '<path d="M12 4.2 2.9 19.5h18.2Z"/><path d="M12 10v4.4"/><path d="M12 17.2h.01"/>',
  refresh: '<path d="M20 12a8 8 0 1 1-2.4-5.7"/><path d="M20 3.5v4.2h-4.2"/>',
  settings: '<circle cx="12" cy="12" r="3"/><path d="M12 2.8v2.6"/><path d="M12 18.6v2.6"/><path d="M2.8 12h2.6"/><path d="M18.6 12h2.6"/><path d="m5.5 5.5 1.9 1.9"/><path d="m16.6 16.6 1.9 1.9"/><path d="m18.5 5.5-1.9 1.9"/><path d="M7.4 16.6l-1.9 1.9"/>',
  broom: '<path d="M4 7h16"/><path d="M9.5 7V4.5h5V7"/><path d="m6.5 7 1 12.5h9L17.5 7"/><path d="M10 11v5"/><path d="M14 11v5"/>',
  pencil: '<path d="M4 20h4L19.2 8.8a2.1 2.1 0 0 0-3-3L5 17v3Z"/><path d="m14.5 6.5 3 3"/>',
  globe: '<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17"/><path d="M12 3.5c2.4 2.4 3.7 5.3 3.7 8.5s-1.3 6.1-3.7 8.5c-2.4-2.4-3.7-5.3-3.7-8.5S9.6 5.9 12 3.5Z"/>',
  clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.2V12l3 1.8"/>',
  x: '<path d="M7 7l10 10"/><path d="M17 7 7 17"/>',
  trash: '<path d="M4 7h16"/><path d="M9.5 7V4.5h5V7"/><path d="m6.4 7 .9 12.1a1.6 1.6 0 0 0 1.6 1.4h6.2a1.6 1.6 0 0 0 1.6-1.4L17.6 7"/><path d="M10 11v5"/><path d="M14 11v5"/>',
};
