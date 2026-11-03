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
  pass: string,
  nombre: string
): Promise<{ ok: true; schoolKey: string; email: string }> {
  const cleanEmail = email.trim().toLowerCase();
  const cleanName = nombre.trim();
  const cleanPass = pass;
  if (!cleanName || cleanName.length > 100) {
    throw new Error('Name must contain between 1 and 100 characters');
  }
  const base = workerUrl.replace(/\/+$/, '');

  const res = await fetch(`${base}/auth/register`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: cleanEmail, password: cleanPass, nombre: cleanName }),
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

/**
 * Reset user password using one of their emergency recovery codes.
 */
export async function resetPasswordWithCode(
  workerUrl: string,
  email: string,
  codigo: string,
  newPass: string
): Promise<{ ok: true; schoolKey: string; email: string }> {
  const cleanEmail = email.trim().toLowerCase();
  const cleanCode = codigo.trim();
  const cleanPass = newPass;
  const base = workerUrl.replace(/\/+$/, '');

  const res = await fetch(`${base}/auth/reset-password`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: cleanEmail, codigo: cleanCode, newPassword: cleanPass }),
  });

  const data = (await res.json().catch(() => ({}))) as CloudAuthResponse;
  if (!res.ok || !data.ok || !data.schoolKey) {
    throw new Error(data.error || `Password reset failed (${res.status})`);
  }

  return { ok: true, schoolKey: data.schoolKey, email: data.email || cleanEmail };
}

/**
 * Request a 6-digit OTP sent to the user's registered email address.
 */
export async function sendOtpToEmail(
  workerUrl: string,
  email: string
): Promise<{ ok: true; email: string }> {
  const base = workerUrl.replace(/\/+$/, '');
  const res = await fetch(`${base}/auth/send-otp`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: email.trim().toLowerCase() }),
  });
  const data = (await res.json().catch(() => ({}))) as CloudAuthResponse & { email?: string };
  if (!res.ok || !data.ok) throw new Error(data.error || `OTP send failed (${res.status})`);
  return { ok: true, email: data.email || email };
}

/**
 * Verify a 6-digit OTP and reset password in a single request.
 */
export async function resetWithOtp(
  workerUrl: string,
  email: string,
  otp: string,
  newPass: string
): Promise<{ ok: true; schoolKey: string; email: string }> {
  const base = workerUrl.replace(/\/+$/, '');
  const res = await fetch(`${base}/auth/reset-with-otp`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email: email.trim().toLowerCase(), otp: otp.trim(), newPassword: newPass }),
  });
  const data = (await res.json().catch(() => ({}))) as CloudAuthResponse;
  if (!res.ok || !data.ok || !data.schoolKey) {
    throw new Error(data.error || `OTP reset failed (${res.status})`);
  }
  return { ok: true, schoolKey: data.schoolKey!, email: data.email || email };
}
