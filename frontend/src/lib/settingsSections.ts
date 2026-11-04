/**
 * Single source of truth for the Settings sections.
 *
 * The Settings page (`ConfiguracionPage.svelte`) and the sidebar gear accordion
 * (`Sidebar.svelte`) used to hardcode the list each, and they drifted: the
 * accordion kept showing "General" on Android (where it is desktop-only) and
 * never learned about Apariencia / Colores / Idioma / Bloqueo.
 *
 * Only identity and visibility live here. Two things are deliberately absent:
 *   - Translated labels: `t()` has to sit inside a `$derived`, so the i18n KEY
 *     is stored and each consumer resolves it.
 *   - The Svelte component of each section: importing it here would drag the
 *     whole settings tree (and its PDF/Excel dependencies) into the sidebar.
 */

import type { Clave } from './locales/es';

/** Group keys are domain keys; the visible name is translated per group. */
export type SettingsGroup = 'Aplicación' | 'Académico' | 'Sistema';

export const SETTINGS_GROUPS: readonly SettingsGroup[] = ['Aplicación', 'Académico', 'Sistema'];

/** i18n key of each group heading (resolved with `t()` at the call site). */
export const SETTINGS_GROUP_LABEL_KEY: Record<SettingsGroup, Clave> = {
  'Aplicación': 'cfg.grupo.aplicacion',
  'Académico': 'cfg.grupo.academico',
  'Sistema': 'cfg.grupo.sistema',
};

export interface SettingsSection {
  id: string;
  /** i18n key of the visible label. */
  labelKey: Clave;
  group: SettingsGroup;
  /** SVG path data, drawn with `currentColor` by each consumer. */
  icon: string;
  /** Accent used by the Settings page (the accordion uses the app accent). */
  color: string;
  /** Command that returns the catalog rows, for the item badge. */
  counter?: string;
  /** Index into the catalog configs of `ConfiguracionPage`. */
  catalog?: number;
  androidOnly?: boolean;
  desktopOnly?: boolean;
  adminOnly?: boolean;
}

const GEAR =
  '<circle cx="12" cy="12" r="3.1"/><path d="M19.2 14.6a1.5 1.5 0 0 0 .3 1.7l.1.1a1.9 1.9 0 1 1-2.7 2.7l-.1-.1a1.5 1.5 0 0 0-1.7-.3 1.5 1.5 0 0 0-.9 1.4v.2a1.9 1.9 0 1 1-3.8 0v-.1a1.5 1.5 0 0 0-1-1.4 1.5 1.5 0 0 0-1.7.3l-.1.1a1.9 1.9 0 1 1-2.7-2.7l.1-.1a1.5 1.5 0 0 0 .3-1.7 1.5 1.5 0 0 0-1.4-.9h-.2a1.9 1.9 0 1 1 0-3.8h.1a1.5 1.5 0 0 0 1.4-1 1.5 1.5 0 0 0-.3-1.7l-.1-.1a1.9 1.9 0 1 1 2.7-2.7l.1.1a1.5 1.5 0 0 0 1.7.3h.1a1.5 1.5 0 0 0 .9-1.4v-.2a1.9 1.9 0 1 1 3.8 0v.1a1.5 1.5 0 0 0 .9 1.4 1.5 1.5 0 0 0 1.7-.3l.1-.1a1.9 1.9 0 1 1 2.7 2.7l-.1.1a1.5 1.5 0 0 0-.3 1.7v.1a1.5 1.5 0 0 0 1.4.9h.2a1.9 1.9 0 1 1 0 3.8h-.1a1.5 1.5 0 0 0-1.4.9z"/>';

export const SETTINGS_SECTIONS: readonly SettingsSection[] = [
  { id: 'general', labelKey: 'cfg.sec.general', group: 'Aplicación', icon: GEAR, color: '#60a5fa', desktopOnly: true },
  { id: 'apariencia', labelKey: 'cfg.sec.apariencia', group: 'Aplicación', icon: GEAR, color: '#60a5fa', androidOnly: true },
  { id: 'colores', labelKey: 'cfg.sec.colores', group: 'Aplicación', icon: GEAR, color: '#60a5fa', androidOnly: true },
  {
    id: 'notificaciones',
    labelKey: 'cfg.sec.notificaciones',
    group: 'Aplicación',
    icon: '<path d="M18 8.5a6 6 0 1 0-12 0c0 6.5-2.5 8.5-2.5 8.5h17S18 15 18 8.5"/><path d="M13.7 20a2 2 0 0 1-3.4 0"/>',
    color: '#fbbf24',
    androidOnly: true,
  },
  { id: 'idioma', labelKey: 'cfg.sec.idioma', group: 'Aplicación', icon: GEAR, color: '#60a5fa', androidOnly: true },
  { id: 'bloqueo', labelKey: 'cfg.sec.bloqueo', group: 'Aplicación', icon: GEAR, color: '#60a5fa', androidOnly: true },
  {
    id: 'evaluaciones',
    labelKey: 'cfg.sec.evaluaciones',
    group: 'Académico',
    icon: '<path d="M12.4 20.5H21"/><path d="M16.4 3.9a2.1 2.1 0 0 1 3 3L8.6 17.7 4 19l1.3-4.6z"/>',
    color: '#c084fc',
  },
  {
    id: 'notas',
    labelKey: 'cfg.sec.notas',
    group: 'Académico',
    icon: '<path d="m12 3.2 2.7 5.5 6.1.9-4.4 4.3 1 6-5.4-2.9-5.4 2.9 1-6L3.2 9.6l6.1-.9z"/>',
    color: '#fbbf24',
    counter: 'get_grade_configs',
  },
  {
    id: 'plantillas',
    labelKey: 'cfg.sec.plantillas',
    group: 'Académico',
    icon: '<path d="M10.2 3.5h3.6v2.3a1.8 1.8 0 1 1 3.6 0v.3h2.6v3.6h-.3a1.8 1.8 0 1 0 0 3.6h.3v3.6h-3.6v-.3a1.8 1.8 0 1 0-3.6 0v.3H8.4v-3.6h-.3a1.8 1.8 0 1 1 0-3.6h.3V6.1h1.8z"/>',
    color: '#38bdf8',
  },
  {
    id: 'multiplicadores',
    labelKey: 'cfg.sec.multiplicadores',
    group: 'Académico',
    icon: '<path d="M6 6l12 12M18 6 6 18"/>',
    color: '#a78bfa',
    counter: 'get_multiplicadores',
  },
  {
    id: 'ano-lectivo',
    labelKey: 'cfg.sec.ano-lectivo',
    group: 'Académico',
    icon: '<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 9.8h17M8.2 3.2v3.4M15.8 3.2v3.4"/>',
    color: '#818cf8',
    counter: 'get_anos',
    catalog: 0,
  },
  {
    id: 'corte',
    labelKey: 'cfg.sec.corte',
    group: 'Académico',
    icon: '<circle cx="6.5" cy="6.5" r="2.8"/><circle cx="6.5" cy="17.5" r="2.8"/><path d="M20 4.5 8.8 15.4M20 19.5 8.8 8.6"/>',
    color: '#f472b6',
    counter: 'get_cortes',
    catalog: 1,
  },
  {
    id: 'asignaturas',
    labelKey: 'cfg.sec.asignaturas',
    group: 'Académico',
    icon: '<path d="M4.5 19.2A2.7 2.7 0 0 1 7.2 16.5h12.3"/><path d="M7.2 3.5h12.3v17H7.2a2.7 2.7 0 0 1-2.7-2.7V6.2a2.7 2.7 0 0 1 2.7-2.7z"/>',
    color: '#60a5fa',
    counter: 'get_asignaturas',
    catalog: 2,
  },
  {
    id: 'colegios',
    labelKey: 'cfg.sec.colegios',
    group: 'Académico',
    icon: '<path d="M3.5 10.6 12 4l8.5 6.6"/><path d="M5.6 9.4V19h12.8V9.4"/><path d="M9.8 19v-5.2h4.4V19"/>',
    color: '#34d399',
    counter: 'get_colegios',
    catalog: 3,
  },
  {
    id: 'grados',
    labelKey: 'cfg.sec.grados',
    group: 'Académico',
    icon: '<path d="M4 3.5v16.5h16"/><path d="M8.5 16.5v-5M12.5 16.5V7.5M16.5 16.5v-8"/>',
    color: '#fb923c',
    counter: 'get_grados',
    catalog: 4,
  },
  {
    id: 'secciones',
    labelKey: 'cfg.sec.secciones',
    group: 'Académico',
    icon: '<path d="M20.4 13.1 12.9 20.6a2 2 0 0 1-2.8 0l-5.7-5.7a2 2 0 0 1-.6-1.5l.3-7a2 2 0 0 1 1.9-1.9l7-.3a2 2 0 0 1 1.5.6l5.9 5.5a2 2 0 0 1 0 2.8z"/><path d="M7.6 7.6h.01"/>',
    color: '#a78bfa',
    counter: 'get_secciones',
    catalog: 5,
  },
  {
    id: 'debug',
    labelKey: 'cfg.sec.debug',
    group: 'Sistema',
    icon: '<rect x="8.5" y="6.5" width="7" height="13" rx="3.5"/><path d="M8.5 12H4.5M19.5 12h-4M9.8 8 7.5 5.7M14.2 8l2.3-2.3M9.8 16l-2.3 2.3M14.2 16l2.3 2.3"/>',
    color: '#ef4444',
  },
  {
    id: 'admin-accounts',
    labelKey: 'cfg.sec.adminAccounts',
    group: 'Sistema',
    icon: '<path d="M12 3.5 5 6v5.2c0 4.3 2.9 7.3 7 9.3 4.1-2 7-5 7-9.3V6z"/><path d="m9.4 11.8 1.8 1.9 3.4-3.7"/>',
    color: '#34d399',
    adminOnly: true,
  },
  {
    id: 'info',
    labelKey: 'cfg.sec.info',
    group: 'Sistema',
    icon: '<path d="M5 4.5h11a3 3 0 0 1 3 3v12H8a3 3 0 0 1-3-3z"/><path d="M19 19.5v-12"/>',
    color: '#a78bfa',
  },
];

/** The one visibility rule, shared so the two lists cannot disagree again. */
export function visibleSettingsSections(
  sections: readonly SettingsSection[],
  opts: { android: boolean; admin: boolean }
): SettingsSection[] {
  return sections.filter(
    (s) =>
      (!s.androidOnly || opts.android) &&
      (!s.desktopOnly || !opts.android) &&
      (!s.adminOnly || opts.admin)
  );
}

/** Same items grouped by `SETTINGS_GROUPS` order, empty groups dropped. */
export function groupSettingsSections<T extends { group: SettingsGroup }>(
  sections: T[]
): { group: SettingsGroup; items: T[] }[] {
  return SETTINGS_GROUPS.map((group) => ({ group, items: sections.filter((s) => s.group === group) })).filter(
    (g) => g.items.length > 0
  );
}
