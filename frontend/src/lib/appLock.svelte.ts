import { t } from './i18n.svelte';

const STORAGE_KEY = 'stp_app_lock';

export type LockType = 'pin' | 'pattern';

/** Value stored for "never lock on return from the background". */
export const NEVER_GRACE = -1;

interface StoredLock {
  enabled: boolean;
  type: LockType;
  salt: string;
  hash: string;
  recoverySalt: string;
  recoveryHash: string;
  attempts: number;
  lockoutUntil: number;
  /** Seconds hidden before the app re-locks. `-1` = never (manual lock only). */
  graceSeconds?: number;
}

function b64(buf: ArrayBuffer): string {
  return btoa(String.fromCharCode(...new Uint8Array(buf)));
}
function unb64(s: string): Uint8Array {
  const bin = atob(s);
  const arr = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) arr[i] = bin.charCodeAt(i);
  return arr;
}
async function sha256(salt: Uint8Array, secret: string): Promise<string> {
  const enc = new TextEncoder();
  const data = new Uint8Array(salt.length + enc.encode(secret).length);
  data.set(salt, 0);
  data.set(enc.encode(secret), salt.length);
  if (typeof crypto !== 'undefined' && crypto.subtle && typeof crypto.subtle.digest === 'function') {
    try {
      const buf = await crypto.subtle.digest('SHA-256', data);
      return b64(buf);
    } catch (e) {
      console.warn('crypto.subtle failed, fallback hash:', e);
    }
  }
  // Fallback (no secure context): hash simple determinista.
  let h = 5381;
  for (let i = 0; i < data.length; i++) h = ((h << 5) + h + data[i]) >>> 0;
  return 'fb_' + h.toString(16) + '_' + data.length;
}

export const GRACE_OPCIONES = [10, 15, 30, 45, 60, NEVER_GRACE] as const;
const GRACE_DEFECTO = 10;
const MAX_ATTEMPTS = 5;
const LOCKOUT_MS = 30000;

let supported = $state(true);
let enabled = $state(false);
let type = $state<LockType | null>(null);
let locked = $state(false);
let attemptsLeft = $state(5);
let lockoutSeconds = $state(0);
let graceSeconds = $state<number>(GRACE_DEFECTO);
let hiddenAt = 0;

function load(): StoredLock | null {
  try { return JSON.parse(localStorage.getItem(STORAGE_KEY) || 'null'); } catch { return null; }
}
function save(s: StoredLock) { localStorage.setItem(STORAGE_KEY, JSON.stringify(s)); }

async function init() {
  const s = load();
  graceSeconds = s?.graceSeconds ?? GRACE_DEFECTO;
  if (s && s.enabled) {
    enabled = true;
    type = s.type;
    attemptsLeft = Math.max(0, MAX_ATTEMPTS - (s.attempts || 0));
    lockoutSeconds = s.lockoutUntil > Date.now() ? Math.ceil((s.lockoutUntil - Date.now()) / 1000) : 0;
    locked = true;
  }
  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisibilityChange);
  }
}

function onVisibilityChange() {
  if (document.visibilityState === 'hidden') { hiddenAt = Date.now(); return; }
  if (!enabled || graceSeconds < 0) return;
  if (hiddenAt && Date.now() - hiddenAt >= graceSeconds * 1000) locked = true;
  hiddenAt = 0;
}

// `tipo` (never `t`): the i18n helper `t()` is module-scoped and a parameter
// named `t` would shadow it inside this function.
async function setCredential(tipo: LockType, secret: string, recovery: string): Promise<{ ok: boolean; error?: string }> {
  const salt = crypto.getRandomValues(new Uint8Array(16));
  const hash = await sha256(salt, secret);
  let recoverySalt = '';
  let recoveryHash = '';
  if (recovery.trim()) {
    const rs = crypto.getRandomValues(new Uint8Array(16));
    recoverySalt = b64(rs.buffer);
    recoveryHash = await sha256(rs, recovery.trim().toLowerCase());
  }
  const s: StoredLock = { enabled: true, type: tipo, salt: b64(salt.buffer), hash, recoverySalt, recoveryHash, attempts: 0, lockoutUntil: 0, graceSeconds };
  save(s);
  enabled = true; type = tipo; attemptsLeft = 5; lockoutSeconds = 0; locked = false;
  return { ok: true };
}

async function verify(secret: string): Promise<{ ok: boolean; attemptsLeft: number; lockoutSeconds: number }> {
  const s = load();
  if (!s || !s.enabled) return { ok: true, attemptsLeft: 5, lockoutSeconds: 0 };
  if (s.lockoutUntil > Date.now()) {
    return { ok: false, attemptsLeft: 0, lockoutSeconds: Math.ceil((s.lockoutUntil - Date.now()) / 1000) };
  }
  const ok = s.hash === await sha256(unb64(s.salt), secret);
  if (ok) {
    s.attempts = 0; s.lockoutUntil = 0; save(s);
    attemptsLeft = 5; lockoutSeconds = 0; locked = false;
    return { ok: true, attemptsLeft: 5, lockoutSeconds: 0 };
  }
  s.attempts = (s.attempts || 0) + 1;
  if (s.attempts >= MAX_ATTEMPTS) { s.lockoutUntil = Date.now() + LOCKOUT_MS; s.attempts = MAX_ATTEMPTS; }
  save(s);
  attemptsLeft = Math.max(0, MAX_ATTEMPTS - s.attempts);
  lockoutSeconds = s.lockoutUntil > Date.now() ? Math.ceil((s.lockoutUntil - Date.now()) / 1000) : 0;
  return { ok: false, attemptsLeft, lockoutSeconds };
}

async function disable(secret: string): Promise<{ ok: boolean; error?: string }> {
  const s = load();
  if (!s || !s.enabled) { enabled = false; type = null; locked = false; graceSeconds = GRACE_DEFECTO; localStorage.removeItem(STORAGE_KEY); return { ok: true }; }
  const ok = s.hash === await sha256(unb64(s.salt), secret);
  if (!ok) return { ok: false, error: t('applock.errorClave') };
  localStorage.removeItem(STORAGE_KEY);
  enabled = false; type = null; locked = false; graceSeconds = GRACE_DEFECTO;
  return { ok: true };
}

async function resetWithRecovery(recovery: string, tipo: LockType, secret: string): Promise<{ ok: boolean; error?: string }> {
  const s = load();
  if (!s || !s.recoveryHash) return { ok: false, error: t('applock.sinRecovery') };
  const ok = s.recoveryHash === await sha256(unb64(s.recoverySalt), recovery.trim().toLowerCase());
  if (!ok) return { ok: false, error: t('applock.errorRecovery') };
  return setCredential(tipo, secret, '');
}

function lock() { if (enabled) locked = true; }

async function refresh() {
  const s = load();
  graceSeconds = s?.graceSeconds ?? GRACE_DEFECTO;
  if (s && s.enabled) {
    enabled = true; type = s.type;
    attemptsLeft = Math.max(0, MAX_ATTEMPTS - (s.attempts || 0));
    lockoutSeconds = s.lockoutUntil > Date.now() ? Math.ceil((s.lockoutUntil - Date.now()) / 1000) : 0;
  } else {
    enabled = false; type = null; locked = false;
  }
}

/**
 * Background delay before the app re-locks. `NEVER_GRACE` (-1) means the
 * background return never locks it; only a cold start or `lock()` do.
 * Returns false when the value is not offered or no lock is stored, so state
 * and storage can never drift apart.
 */
async function setDelay(seconds: number): Promise<boolean> {
  if (!(GRACE_OPCIONES as readonly number[]).includes(seconds)) return false;
  const s = load();
  if (!s || !s.enabled) return false;
  s.graceSeconds = seconds;
  save(s);
  graceSeconds = seconds;
  return true;
}

function destroy() {
  if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', onVisibilityChange);
}

export const appLock = {
  get supported() { return supported; },
  get enabled() { return enabled; },
  set enabled(v: boolean) { enabled = v; },
  get type() { return type; },
  set type(v: LockType | null) { type = v; },
  get locked() { return locked; },
  set locked(v: boolean) { locked = v; },
  get attemptsLeft() { return attemptsLeft; },
  set attemptsLeft(v: number) { attemptsLeft = v; },
  get lockoutSeconds() { return lockoutSeconds; },
  set lockoutSeconds(v: number) { lockoutSeconds = v; },
  get graceSeconds() { return graceSeconds; },
  setDelay,
  init, lock, unlock: verify, setCredential, disable, resetWithRecovery, refresh, destroy,
};