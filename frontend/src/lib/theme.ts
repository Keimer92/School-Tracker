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
    id: "graphite",
    label: "appearance.accent.graphite",
    dark: { color: "#8e8e93", hover: "#a1a1a6", rgb: "142, 142, 147" },
    light: { color: "#6e6e73", hover: "#55555a", rgb: "110, 110, 115" },
  },
] as const;

export type AccentId = (typeof ACCENT_PRESETS)[number]["id"];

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
