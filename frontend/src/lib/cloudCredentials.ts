/**
 * Cloudflare D1 Email / Password Authentication Service.
 *
 * Provides typed methods to register and sign in against the Cloudflare Worker
 * using email and password credentials, returning the associated schoolKey.
 */

export interface CloudAuthResponse {
  ok: boolean;
  schoolKey?: string;
  email?: string;
  error?: string;
}

/**
 * Register a new account on Cloudflare Worker using email and password.
 */
export async function registerWithEmail(
  workerUrl: string,
  email: string,
  pass: string
): Promise<{ ok: true; schoolKey: string; email: string }> {
  const cleanEmail = email.trim().toLowerCase();
  const cleanPass = pass;
  const base = workerUrl.replace(/\/+$/, '');

  const res = await fetch(`${base}/auth/register`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: cleanEmail, password: cleanPass }),
  });

  const data = (await res.json().catch(() => ({}))) as CloudAuthResponse;
  if (!res.ok || !data.ok || !data.schoolKey) {
    throw new Error(data.error || `Registration failed (${res.status})`);
  }

  return { ok: true, schoolKey: data.schoolKey, email: data.email || cleanEmail };
}

/**
 * Log into an existing account on Cloudflare Worker using email and password.
 */
export async function loginWithEmail(
  workerUrl: string,
  email: string,
  pass: string
): Promise<{ ok: true; schoolKey: string; email: string }> {
  const cleanEmail = email.trim().toLowerCase();
  const cleanPass = pass;
  const base = workerUrl.replace(/\/+$/, '');

  const res = await fetch(`${base}/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: cleanEmail, password: cleanPass }),
  });

  const data = (await res.json().catch(() => ({}))) as CloudAuthResponse;
  if (!res.ok || !data.ok || !data.schoolKey) {
    throw new Error(data.error || `Login failed (${res.status})`);
  }

  return { ok: true, schoolKey: data.schoolKey, email: data.email || cleanEmail };
}
