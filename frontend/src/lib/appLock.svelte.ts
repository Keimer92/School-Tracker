import { bridge } from './bridge';

export type LockType = 'pin' | 'pattern';

const isAndroid = (): boolean => /Android/i.test(navigator.userAgent);

const GRACE_MS = 5000;

let supported = $state(false);
let enabled = $state(false);
let type = $state<LockType | null>(null);
let locked = $state(false);
let attemptsLeft = $state(5);
let lockoutSeconds = $state(0);
let hiddenAt = 0;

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

  async init() {
    if (!isAndroid()) { supported = false; return; }
    supported = true;
    try {
      const raw = await bridge.invoke<string>('applock_status');
      const s = JSON.parse(raw) as { enabled: boolean; type: LockType | null; attemptsLeft: number; lockoutSeconds: number };
      enabled = s.enabled;
      type = s.type;
      attemptsLeft = s.attemptsLeft;
      lockoutSeconds = s.lockoutSeconds;
      if (enabled) locked = true;
    } catch (e) { console.error('appLock init:', e); }
    if (typeof document !== 'undefined') {
      document.addEventListener('visibilitychange', onVisibilityChange);
    }
  },

  lock() { if (enabled) locked = true; },

  async unlock(secret: string): Promise<{ ok: boolean; attemptsLeft: number; lockoutSeconds: number }> {
    const raw = await bridge.invoke<string>('applock_verify', { secret });
    const r = JSON.parse(raw) as { ok: boolean; attemptsLeft: number; lockoutSeconds: number };
    attemptsLeft = r.attemptsLeft;
    lockoutSeconds = r.lockoutSeconds;
    if (r.ok) { locked = false; attemptsLeft = 5; lockoutSeconds = 0; }
    return r;
  },

  async setCredential(t: LockType, secret: string, current: string, recovery: string = ''): Promise<{ ok: boolean; error?: string }> {
    const raw = await bridge.invoke<string>('applock_set', { type: t, secret, current, recovery });
    const r = JSON.parse(raw) as { ok: boolean; error?: string };
    if (r.ok) { enabled = true; type = t; attemptsLeft = 5; lockoutSeconds = 0; }
    return r;
  },

  async resetWithRecovery(recovery: string, t: LockType, secret: string): Promise<{ ok: boolean; error?: string }> {
    const raw = await bridge.invoke<string>('applock_reset_with_recovery', { recovery, type: t, secret });
    const r = JSON.parse(raw) as { ok: boolean; error?: string };
    if (r.ok) { enabled = true; type = t; attemptsLeft = 5; lockoutSeconds = 0; locked = false; }
    return r;
  },

  async disable(secret: string): Promise<{ ok: boolean; error?: string }> {
    const raw = await bridge.invoke<string>('applock_disable', { secret });
    const r = JSON.parse(raw) as { ok: boolean; error?: string };
    if (r.ok) { enabled = false; type = null; locked = false; }
    return r;
  },

  async refresh() {
    try {
      const raw = await bridge.invoke<string>('applock_status');
      const s = JSON.parse(raw) as { enabled: boolean; type: LockType | null; attemptsLeft: number; lockoutSeconds: number };
      enabled = s.enabled;
      type = s.type;
      attemptsLeft = s.attemptsLeft;
      lockoutSeconds = s.lockoutSeconds;
    } catch {}
  },

  destroy() {
    if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', onVisibilityChange);
  },
};

function onVisibilityChange() {
  if (document.visibilityState === 'hidden') { hiddenAt = Date.now(); return; }
  if (!enabled) return;
  if (hiddenAt && Date.now() - hiddenAt > GRACE_MS) locked = true;
  hiddenAt = 0;
}
