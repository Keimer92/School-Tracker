import { bridge } from './bridge';

const IDLE_MS = 10000;

let _active = $state(false);
let idleTimer: ReturnType<typeof setTimeout> | null = null;

function resetIdle() {
  if (idleTimer) clearTimeout(idleTimer);
  if (_active) return;
  idleTimer = setTimeout(() => {
    if (!_active) _active = true;
  }, IDLE_MS);
}

function onActivity() {
  if (_active) return;
  resetIdle();
}

if (typeof document !== 'undefined' && /Android/i.test(navigator.userAgent)) {
  ['pointerdown', 'pointermove', 'keydown', 'touchstart', 'scroll', 'wheel'].forEach((ev) => {
    document.addEventListener(ev, onActivity, { passive: true });
  });
  resetIdle();
}

export const touchShield = {
  get active() { return _active; },
  set active(v: boolean) { _active = v; },
  activate() { _active = true; if (idleTimer) clearTimeout(idleTimer); try { bridge.invoke('set_keep_screen_awake', { enabled: true }); } catch {} },
  deactivate() { _active = false; resetIdle(); },
};