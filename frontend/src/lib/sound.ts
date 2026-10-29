/**
 * sound.ts
 *
 * Reproduce sonidos distintivos usando la Web Audio API (sin archivos externos,
 * funciona en Windows y Android por igual).
 */

let audioCtx: AudioContext | null = null;

function ctx(): AudioContext {
  if (!audioCtx) audioCtx = new (window.AudioContext || (window as any).webkitAudioContext)();
  return audioCtx;
}

export function playTone(frequency: number, durationMs: number, type: OscillatorType = 'sine', gain = 0.15) {
  try {
    const c = ctx();
    const osc = c.createOscillator();
    const g = c.createGain();
    osc.type = type;
    osc.frequency.value = frequency;
    g.gain.value = gain;
    osc.connect(g);
    g.connect(c.destination);
    osc.start();
    g.gain.exponentialRampToValueAtTime(0.0001, c.currentTime + durationMs / 1000);
    osc.stop(c.currentTime + durationMs / 1000);
  } catch (e) {
    console.warn('[sound] no se pudo reproducir:', e);
  }
}

/** Datos enviados (push) — tono ascendente. */
export function soundUploaded() {
  playTone(660, 120, 'sine');
  setTimeout(() => playTone(880, 120, 'sine'), 130);
}

/** Datos recibidos (pull) — tono descendente. */
export function soundDownloaded() {
  playTone(880, 120, 'sine');
  setTimeout(() => playTone(660, 120, 'sine'), 130);
}

/** Error de sync — tono grave. */
export function soundError() {
  playTone(220, 250, 'square', 0.12);
}