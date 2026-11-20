/**
 * Avatar del usuario, compartido por WelcomePage y por el panel del admin.
 *
 * Dos fuentes, en este orden de preferencia al guardar:
 *   1) un avatar del pack (58 imágenes en `src/assets/avatars`, ya comprimidas);
 *   2) una imagen del sistema elegida por el usuario (dataURL, comprimida).
 *
 * Se persiste por correo en `localStorage`, igual que antes el avatar SVG y la
 * foto de perfil, para que el registro y el wizard vean la misma elección y el
 * sidebar del admin la recupere al iniciar sesión.
 */
const AVATAR_KEY = "school-tracker-user-avatar";
const AVATAR_EVENT = "schooltracker-user-avatar-change";
const avatarKeyFor = (email: string) => `${AVATAR_KEY}:${email.trim().toLowerCase()}`;

/** Imágenes del pack, importadas por Vite (URLs con hash). Ordenadas por número. */
const MODULES = import.meta.glob<string>("../assets/avatars/avatar-*.jpg", {
  eager: true,
  query: "?url",
  import: "default",
});

export const PACK_AVATARS: string[] = Object.entries(MODULES)
  .map(([path, url]) => ({ n: numFromPath(path), url }))
  .sort((a, b) => a.n - b.n)
  .map((item) => item.url);

function numFromPath(path: string): number {
  const match = path.match(/avatar-(\d+)\.jpg$/);
  return match ? Number(match[1]) : 0;
}

export type AvatarSource = "pack" | "custom";

export interface AvatarValue {
  source: AvatarSource;
  /** URL del pack (PACK_AVATARS) o dataURL de la imagen del sistema. */
  value: string;
}

function decode(raw: string | null): AvatarValue | null {
  if (!raw) return null;
  if (raw.startsWith("data:image/")) return { source: "custom", value: raw };
  if (PACK_AVATARS.includes(raw)) return { source: "pack", value: raw };
  // Un avatar del pack de una versión anterior podría estar guardado por su
  // número ("7"): lo rescatamos para no perder la elección del usuario.
  const n = Number(raw);
  if (Number.isInteger(n) && n >= 1 && n <= PACK_AVATARS.length) {
    return { source: "pack", value: PACK_AVATARS[n - 1] };
  }
  return null;
}

export function getUserAvatar(email: string | undefined | null): AvatarValue | null {
  if (!email) return null;
  try {
    return decode(localStorage.getItem(avatarKeyFor(email)));
  } catch (error) {
    console.error("Could not load the user avatar", error);
    return null;
  }
}

/** URL lista para <img src>, o null si no hay avatar. */
export function getUserAvatarSrc(email: string | undefined | null): string | null {
  return getUserAvatar(email)?.value ?? null;
}

function notify(): void {
  try { window.dispatchEvent(new Event(AVATAR_EVENT)); } catch { /* sin DOM */ }
}

export function savePackAvatar(email: string, avatarUrl: string): boolean {
  if (!email || !PACK_AVATARS.includes(avatarUrl)) return false;
  try {
    localStorage.setItem(avatarKeyFor(email), avatarUrl);
    notify();
    return true;
  } catch (error) {
    console.error("Could not save the avatar", error);
    return false;
  }
}

export function saveCustomAvatar(email: string, dataUrl: string): boolean {
  if (!email || !dataUrl.startsWith("data:image/")) return false;
  try {
    localStorage.setItem(avatarKeyFor(email), dataUrl);
    notify();
    return true;
  } catch (error) {
    console.error("Could not save the avatar image", error);
    return false;
  }
}

export function clearAvatar(email: string): void {
  if (!email) return;
  try {
    localStorage.removeItem(avatarKeyFor(email));
    notify();
  } catch (error) {
    console.error("Could not remove the avatar", error);
  }
}

export function onAvatarChange(callback: () => void): () => void {
  window.addEventListener(AVATAR_EVENT, callback);
  return () => window.removeEventListener(AVATAR_EVENT, callback);
}

/**
 * File → dataURL. Imágenes grandes se bajan a 320px y JPEG 0.75 (un avatar no
 * necesita más) para no agotar la cuota de `localStorage`.
 */
export function avatarFileToDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error("No se pudo leer la imagen"));
    reader.onload = () => {
      const raw = reader.result as string;
      if (raw.length <= 120000) {
        resolve(raw);
        return;
      }
      const img = new Image();
      img.onerror = () => resolve(raw);
      img.onload = () => {
        const canvas = document.createElement("canvas");
        const ctx = canvas.getContext("2d");
        if (!ctx || !img.width) {
          resolve(raw);
          return;
        }
        const scale = Math.min(1, 320 / Math.max(img.width, img.height));
        canvas.width = Math.round(img.width * scale);
        canvas.height = Math.round(img.height * scale);
        ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
        resolve(canvas.toDataURL("image/jpeg", 0.75));
      };
      img.src = raw;
    };
    reader.readAsDataURL(file);
  });
}
