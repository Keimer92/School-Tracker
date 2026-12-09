/**
 * Acentos de la app, con los colores del sistema de macOS.
 * El azul es el de fábrica (como macOS); el resto son alternativas.
 */
export const DEFAULT_ACCENT = "blue";

export const ACCENT_PRESETS = [
  {
    id: "blue",
    label: "appearance.accent.blue",
    dark: { color: "#0a84ff", hover: "#409cff", rgb: "10, 132, 255" },
    light: { color: "#007aff", hover: "#0a6ee0", rgb: "0, 122, 255" },
  },
  {
    id: "indigo",
    label: "appearance.accent.indigo",
    dark: { color: "#bf5af2", hover: "#da8fff", rgb: "191, 90, 242" },
    light: { color: "#af52de", hover: "#8944ab", rgb: "175, 82, 222" },
  },
  {
    id: "teal",
    label: "appearance.accent.teal",
    dark: { color: "#40c8e0", hover: "#64d2ff", rgb: "64, 210, 255" },
    light: { color: "#00a3bf", hover: "#007f95", rgb: "0, 163, 191" },
  },
  {
    id: "emerald",
    label: "appearance.accent.emerald",
    dark: { color: "#32d74b", hover: "#4cd964", rgb: "50, 215, 75" },
    light: { color: "#28a745", hover: "#1e8639", rgb: "40, 167, 69" },
  },
  {
    id: "rose",
    label: "appearance.accent.rose",
    dark: { color: "#ff6482", hover: "#ff375f", rgb: "255, 99, 130" },
    light: { color: "#ff375f", hover: "#d70027", rgb: "255, 55, 95" },
  },
  {
    id: "amber",
    label: "appearance.accent.amber",
    dark: { color: "#ffb340", hover: "#ffd60a", rgb: "255, 179, 64" },
    light: { color: "#ff9500", hover: "#c93400", rgb: "255, 149, 0" },
  },
  {
    id: "red",
    label: "appearance.accent.red",
    dark: { color: "#ff453a", hover: "#ff6961", rgb: "255, 69, 58" },
    light: { color: "#d70015", hover: "#b00012", rgb: "215, 0, 21" },
  },
  {
    id: "yellow",
    label: "appearance.accent.yellow",
    dark: { color: "#ffd60a", hover: "#ffe44d", rgb: "255, 214, 10" },
    light: { color: "#b58900", hover: "#946f00", rgb: "181, 137, 0" },
  },
  {
    id: "pink",
    label: "appearance.accent.pink",
    dark: { color: "#ff375f", hover: "#ff6482", rgb: "255, 55, 95" },
    light: { color: "#d70043", hover: "#b0002f", rgb: "215, 0, 67" },
  },
  {
    id: "orange",
    label: "appearance.accent.orange",
    dark: { color: "#ff9f0a", hover: "#ffb340", rgb: "255, 159, 10" },
    light: { color: "#e07b00", hover: "#b86500", rgb: "224, 123, 0" },
  },
  {
    id: "mint",
    label: "appearance.accent.mint",
    dark: { color: "#66d4cf", hover: "#40c8e0", rgb: "102, 212, 207" },
    light: { color: "#00a896", hover: "#008577", rgb: "0, 168, 150" },
  },
  {
    id: "cyan",
    label: "appearance.accent.cyan",
    dark: { color: "#5ac8fa", hover: "#64d2ff", rgb: "90, 200, 250" },
    light: { color: "#0096c7", hover: "#0077b6", rgb: "0, 150, 199" },
  },
  {
    id: "brown",
    label: "appearance.accent.brown",
    dark: { color: "#ac8e68", hover: "#c4a882", rgb: "172, 142, 104" },
    light: { color: "#8b6f47", hover: "#6f5635", rgb: "139, 111, 71" },
  },
  {
    id: "coral",
    label: "appearance.accent.coral",
    dark: { color: "#ff6b6b", hover: "#ff8e8e", rgb: "255, 107, 107" },
    light: { color: "#e05252", hover: "#b83a3a", rgb: "224, 82, 82" },
  },
  {
    id: "lavender",
    label: "appearance.accent.lavender",
    dark: { color: "#9b7bd4", hover: "#b39bdb", rgb: "155, 123, 212" },
    light: { color: "#7c5cbf", hover: "#5f4496", rgb: "124, 92, 191" },
  },
  {
    id: "slate",
    label: "appearance.accent.slate",
    dark: { color: "#5b7c99", hover: "#7a9cb8", rgb: "91, 124, 153" },
    light: { color: "#465f7a", hover: "#334a60", rgb: "70, 95, 122" },
  },
];

export type AccentId = (typeof ACCENT_PRESETS)[number]["id"];

/** Default surface solidity: panels fully solid, as the slider's top end. */
export const DEFAULT_UI_OPACITY = 100;

/**
 * Applies the global surface solidity (0–100).
 *
 * `--ui-solid` drives the panel tokens in `variables.css`: 100 makes every
 * panel, modal and card fully opaque, while lower values fade them toward
 * their most transparent end (design alpha × 0.35), letting what sits behind
 * show through. Tint-only layers (hover, active, buttons, inputs) derive
 * their alpha from the same value through `--ui-alpha`.
 */
export function applyUiOpacity(opacity: number): void {
  if (typeof document === "undefined") return;
  const pct = Number.isFinite(opacity)
    ? Math.min(100, Math.max(0, opacity))
    : DEFAULT_UI_OPACITY;
  document.documentElement.style.setProperty("--ui-solid", (pct / 100).toFixed(3));
}

export function applyAccentColor(accentId: string): void {
  if (typeof document === "undefined") return;
  const preset = ACCENT_PRESETS.find((item) => item.id === accentId) ??
    ACCENT_PRESETS.find((item) => item.id === DEFAULT_ACCENT)!;
  const palette = document.documentElement.dataset.theme === "light" ? preset.light : preset.dark;
  const style = document.documentElement.style;
  style.setProperty("--primary-color", palette.color);
  style.setProperty("--primary-hover", palette.hover);
  style.setProperty("--primary-rgb", palette.rgb);
  style.setProperty("--primary-light", `rgba(${palette.rgb}, ${document.documentElement.dataset.theme === "light" ? "0.14" : "0.2"})`);
  style.setProperty("--input-focus-border", palette.color);
  style.setProperty("--card-hover-border", `rgba(${palette.rgb}, 0.3)`);
}
