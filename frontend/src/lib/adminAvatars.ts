import type { Clave } from "./locales/es";

export interface AdminAvatar {
  id: string;
  label: Clave;
  svg: string;
}

const avatar = (art: string): string =>
  `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${art}</svg>`;

export const ADMIN_AVATARES: AdminAvatar[] = [
  {
    id: "trailblazer",
    label: "sb.avatar.trailblazer",
    svg: avatar('<path d="M5 22c.7-4.5 3.2-6.8 7-6.8s6.3 2.3 7 6.8"/><path d="M6 11a6 6 0 0 1 12 0v2H6z"/><path d="M4 10.5 12 4l8 6.5"/><path d="M8.5 11h.01M15.5 11h.01"/>'),
  },
  {
    id: "navigator",
    label: "sb.avatar.navigator",
    svg: avatar('<path d="M4 9.5h16l-2-3H6z"/><path d="M6 10v2a6 6 0 0 0 12 0v-2"/><path d="M5 20h14M8 16.8l-1 3.2m9-3.2 1 3.2"/><path d="m9 6 3-2 3 2"/>'),
  },
  {
    id: "tracker",
    label: "sb.avatar.tracker",
    svg: avatar('<path d="M4 22c.6-4.5 3.3-7 8-7s7.4 2.5 8 7"/><path d="M5 13V9a7 7 0 0 1 14 0v4l-3-2-4 2-4-2z"/><circle cx="9" cy="10" r="1"/><circle cx="15" cy="10" r="1"/>'),
  },
  {
    id: "sentinel",
    label: "sb.avatar.sentinel",
    svg: avatar('<path d="M5 22c.6-4.5 3-6.8 7-6.8s6.4 2.3 7 6.8"/><path d="M12 3 5.5 6v5.3c0 4 2.7 6.6 6.5 8.7 3.8-2.1 6.5-4.7 6.5-8.7V6z"/><path d="m9 11 2 2 4-4"/>'),
  },
];

const AVATAR_STORAGE_KEY = "school-tracker-admin-avatar";
const AVATAR_CHANGE_EVENT = "schooltracker-admin-avatar-change";
const avatarKeyFor = (email: string) => `${AVATAR_STORAGE_KEY}:${email.trim().toLowerCase()}`;

export function getAdminAvatar(email: string | undefined): string | null {
  if (!email) return null;
  try {
    const saved = localStorage.getItem(avatarKeyFor(email));
    return ADMIN_AVATARES.some((item) => item.id === saved) ? saved : null;
  } catch (error) {
    console.error("Could not load the administrator avatar", error);
    return null;
  }
}

export function saveAdminAvatar(email: string, id: string): boolean {
  if (!ADMIN_AVATARES.some((item) => item.id === id)) return false;
  try {
    localStorage.setItem(avatarKeyFor(email), id);
    window.dispatchEvent(new Event(AVATAR_CHANGE_EVENT));
    return true;
  } catch (error) {
    console.error("Could not save the administrator avatar", error);
    return false;
  }
}

export function onAdminAvatarChange(callback: () => void): () => void {
  window.addEventListener(AVATAR_CHANGE_EVENT, callback);
  return () => window.removeEventListener(AVATAR_CHANGE_EVENT, callback);
}
