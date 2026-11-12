import { bridge } from './bridge';

/** Stored value for "never activate the shield automatically". */
export const NEVER_SHIELD = -1;

/** Delays offered in Settings → Bloqueo. Seconds. */
export const SHIELD_OPCIONES = [10, 30, 60, 120, 300, NEVER_SHIELD] as const;

const DEFAULT_DELAY = 10;
const STORAGE_KEY = 'stp_touch_shield';

let _active = $state(false);
let _delaySeconds = $state(DEFAULT_DELAY);
let idleTimer: ReturnType<typeof setTimeout> | null = null;

function loadDelay(): number {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    const seconds = raw === null ? NaN : Number(raw);
    return (SHIELD_OPCIONES as readonly number[]).includes(seconds) ? seconds : DEFAULT_DELAY;
  } catch {
    return DEFAULT_DELAY;
  }
}

function saveDelay(seconds: number) {
  try { localStorage.setItem(STORAGE_KEY, String(seconds)); } catch { /* storage unavailable */ }
}

function clearIdle() {
  if (idleTimer) clearTimeout(idleTimer);
  idleTimer = null;
}

function resetIdle() {
  clearIdle();
  if (_active || _delaySeconds === NEVER_SHIELD) return;
  // A hidden document (another app in front) must not arm the timer: the
  // timeout would otherwise fire in the background and the shield would be
  // waiting as soon as the user comes back.
  if (typeof document !== 'undefined' && document.visibilityState === 'hidden') return;
  idleTimer = setTimeout(() => {
    idleTimer = null;
    if (!_active) _active = true;
  }, _delaySeconds * 1000);
}

function onActivity() {
  if (_active) return;
  resetIdle();
}

function onVisibility() {
  if (typeof document === 'undefined') return;
  if (document.visibilityState === 'hidden') clearIdle();
  else resetIdle();
}

/** Persists the auto-activation delay. Returns false for values not offered. */
function setDelay(seconds: number): boolean {
  if (!(SHIELD_OPCIONES as readonly number[]).includes(seconds)) return false;
  _delaySeconds = seconds;
  saveDelay(seconds);
  resetIdle();
  return true;
}

if (typeof document !== 'undefined' && /Android/i.test(navigator.userAgent)) {
  _delaySeconds = loadDelay();
  ['pointerdown', 'pointermove', 'keydown', 'touchstart', 'scroll', 'wheel'].forEach((ev) => {
    document.addEventListener(ev, onActivity, { passive: true });
  });
  document.addEventListener('visibilitychange', onVisibility);
  resetIdle();
}

export const touchShield = {
  get active() { return _active; },
  set active(v: boolean) { _active = v; },
  get delaySeconds() { return _delaySeconds; },
  setDelay,
  activate() {
    _active = true;
    clearIdle();
    try { bridge.invoke('set_keep_screen_awake', { enabled: true }); } catch { /* not available */ }
  },
  deactivate() { _active = false; resetIdle(); },
};
