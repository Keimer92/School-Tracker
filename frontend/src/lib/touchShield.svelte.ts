import { bridge } from './bridge';

let _active = $state(false);

export const touchShield = {
  get active() { return _active; },
  set active(v: boolean) { _active = v; },
  activate() { _active = true; try { bridge.invoke('set_keep_screen_awake', { enabled: true }); } catch {} },
  deactivate() { _active = false; },
};