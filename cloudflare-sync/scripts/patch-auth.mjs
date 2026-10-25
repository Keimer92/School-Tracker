/**
 * Patch script: adds email/password auth + OTP reset endpoints to index.ts
 * Run: node scripts/patch-auth.mjs
 */
import { readFileSync, writeFileSync } from 'fs';
import { fileURLToPath } from 'url';
import { dirname, join } from 'path';

const __dir = dirname(fileURLToPath(import.meta.url));
const indexPath = join(__dir, '..', 'src', 'index.ts');

let src = readFileSync(indexPath, 'utf8');

// ── 1. Add RESEND_API_KEY to Env interface ──────────────────────────────────
const ENV_TARGET = `  ALLOWED_EMAILS: string; // cuentas Google autorizadas a INICIAR SESI`;
const envIdx = src.indexOf(ENV_TARGET);
if (envIdx === -1) throw new Error('Env target not found');
const envLineEnd = src.indexOf('\n', envIdx) + 1;
const insertAfterEnv = src.indexOf('\n', envLineEnd) + 1; // line after the ALLOWED_EMAILS line
src =
  src.slice(0, insertAfterEnv) +
  '  RESEND_API_KEY?: string;\n' +
  src.slice(insertAfterEnv);

// ── 2. Add UserPasswordCred + hashPassword + sendResendOtpEmail ─────────────
const USER_RECORD = `interface UserRecord {\r\n  sub: string; email: string; nombre: string; foto: string;\r\n  schoolKey: string; rol: 'admin' | 'user';\r\n  creado: string; suspendido?: boolean;\r\n}`;
const urIdx = src.indexOf(USER_RECORD);
if (urIdx === -1) throw new Error('UserRecord not found');

const HELPERS = `
interface UserPasswordCred {
  email: string;
  hash: string;
  salt: string;
  schoolKey: string;
  creado: string;
}

async function sendResendOtpEmail(apiKey: string, toEmail: string, otp: string): Promise<void> {
  const html = [
    '<div style="font-family:-apple-system,sans-serif;max-width:480px;margin:0 auto;padding:24px;border:1px solid #e5e5e5;border-radius:12px;background:#fff">',
    '<h2 style="color:#111827;margin-top:0;font-size:20px">Recuperaci\\u00f3n de cuenta - School Tracker</h2>',
    '<p style="color:#4b5563;font-size:14px;line-height:1.5">Has solicitado un c\\u00f3digo para restablecer tu contrase\\u00f1a.</p>',
    '<div style="margin:24px 0;padding:16px;background:#f3f4f6;border-radius:8px;text-align:center">',
    '<span style="font-size:32px;font-weight:700;letter-spacing:6px;color:#0a84ff;font-family:monospace">' + otp + '</span>',
    '</div>',
    '<p style="color:#6b7280;font-size:12px">V\\u00e1lido por 10 minutos. Si no lo solicitaste, ignora este mensaje.</p>',
    '</div>',
  ].join('');

  const res = await fetch('https://api.resend.com/emails', {
    method: 'POST',
    headers: {
      'Authorization': 'Bearer ' + apiKey,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      from: 'School Tracker <onboarding@resend.dev>',
      to: [toEmail],
      subject: 'C\\u00f3digo de recuperaci\\u00f3n School Tracker: ' + otp,
      html,
    }),
  });

  if (!res.ok) {
    const errText = await res.text();
    console.warn('[Resend] Error:', errText);
    throw new Error('No se pudo enviar el correo: ' + errText);
  }
}

async function hashPassword(password: string, saltHex: string): Promise<string> {
  const enc = new TextEncoder();
  const saltBytes = new Uint8Array(saltHex.match(/.{1,2}/g)?.map(byte => parseInt(byte, 16)) || []);
  const keyMaterial = await crypto.subtle.importKey('raw', enc.encode(password), { name: 'PBKDF2' }, false, ['deriveBits']);
  const derivedBits = await crypto.subtle.deriveBits({ name: 'PBKDF2', salt: saltBytes, iterations: 100000, hash: 'SHA-256' }, keyMaterial, 256);
  return Array.from(new Uint8Array(derivedBits)).map(b => b.toString(16).padStart(2, '0')).join('');
}
`;

src = src.slice(0, urIdx) + USER_RECORD + HELPERS + src.slice(urIdx + USER_RECORD.length);

// ── 3. Add loadUserByEmail / saveUser (these already exist, so skip) ─────────

// ── 4. Inject endpoints before "// ── Auth/registro" ─────────────────────────
const AUTH_ANCHOR = `    // ── Auth/registro NO requiere schoolKey ──`;
const authIdx = src.indexOf(AUTH_ANCHOR);
if (authIdx === -1) throw new Error('Auth anchor not found');

const NEW_ENDPOINTS = `      // ── Email / Password Register ──────────────────────────────────────────
      if (req.method === 'POST' && path === '/auth/register') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const password = String(body.password || '');
        if (!email || !email.includes('@') || email.length < 5) return jsonCors({ ok: false, error: 'Correo invalido' }, 400);
        if (password.length < 8) return jsonCors({ ok: false, error: 'La contrasena debe tener al menos 8 caracteres' }, 400);
        const existing = await env.USERS.get('user_cred:' + email);
        if (existing) return jsonCors({ ok: false, error: 'Ya existe una cuenta con este correo' }, 409);

        const saltBytes = new Uint8Array(16);
        crypto.getRandomValues(saltBytes);
        const saltHex = Array.from(saltBytes).map(b => b.toString(16).padStart(2, '0')).join('');
        const hash = await hashPassword(password, saltHex);
        const existingProfile = await loadUserByEmail(env, email);
        const schoolKey = existingProfile?.schoolKey || randomSchoolKey();
        const now = nowSqlite();
        const cred: UserPasswordCred = { email, hash, salt: saltHex, schoolKey, creado: now };
        await env.USERS.put('user_cred:' + email, JSON.stringify(cred));
        await env.SCHOOL_ROUTING.put(schoolKey, 'primary');
        if (!existingProfile) {
          const profile: UserRecord = {
            sub: 'email:' + email, email, nombre: email.split('@')[0], foto: '',
            schoolKey, rol: isAdminEmail(env, email) ? 'admin' : 'user', creado: now,
          };
          await saveUser(env, profile);
        }
        console.log('[auth] registro por email: ' + email);
        return jsonCors({ ok: true, schoolKey, email });
      }

      // ── Email / Password Login ────────────────────────────────────────────
      if (req.method === 'POST' && path === '/auth/login') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const password = String(body.password || '');
        if (!email || !password) return jsonCors({ ok: false, error: 'Credenciales incompletas' }, 400);
        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:login:' + ip;
        const attempts = Number(await env.USERS.get(rlKey) || '0');
        if (attempts >= 25) return jsonCors({ ok: false, error: 'Demasiados intentos. Espera unos minutos.' }, 429);
        const raw = await env.USERS.get('user_cred:' + email);
        if (!raw) {
          await env.USERS.put(rlKey, String(attempts + 1), { expirationTtl: 300 });
          return jsonCors({ ok: false, error: 'Correo o contrasena incorrectos' }, 401);
        }
        let cred: UserPasswordCred;
        try { cred = JSON.parse(raw); } catch { return jsonCors({ ok: false, error: 'Error leyendo credenciales' }, 500); }
        const hash = await hashPassword(password, cred.salt);
        if (hash !== cred.hash) {
          await env.USERS.put(rlKey, String(attempts + 1), { expirationTtl: 300 });
          return jsonCors({ ok: false, error: 'Correo o contrasena incorrectos' }, 401);
        }
        await env.USERS.delete(rlKey);
        console.log('[auth] login por email: ' + email);
        return jsonCors({ ok: true, schoolKey: cred.schoolKey, email: cred.email });
      }

      // ── Send OTP code to email (6 digits, 10min TTL) ──────────────────────
      if (req.method === 'POST' && path === '/auth/send-otp') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        if (!email || !email.includes('@')) return jsonCors({ ok: false, error: 'Correo invalido' }, 400);
        const user = await loadUserByEmail(env, email);
        if (!user) return jsonCors({ ok: false, error: 'No se encontro una cuenta con este correo' }, 404);
        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:otp:' + ip;
        const intentos = Number(await env.USERS.get(rlKey) || '0');
        if (intentos >= 5) return jsonCors({ ok: false, error: 'Demasiadas solicitudes. Espera unos minutos.' }, 429);
        await env.USERS.put(rlKey, String(intentos + 1), { expirationTtl: 300 });
        const randBytes = new Uint8Array(4);
        crypto.getRandomValues(randBytes);
        const randNum = ((randBytes[0] << 24) | (randBytes[1] << 16) | (randBytes[2] << 8) | randBytes[3]) >>> 0;
        const otp = String((randNum % 900000) + 100000);
        const apiKey = env.RESEND_API_KEY || '';
        if (!apiKey) return jsonCors({ ok: false, error: 'Servicio de correo no configurado' }, 503);
        await sendResendOtpEmail(apiKey, email, otp);
        await env.USERS.put('otp:' + email, otp, { expirationTtl: 600 });
        console.log('[auth] OTP enviado: ' + email);
        return jsonCors({ ok: true, email });
      }

      // ── Verify OTP + reset password ───────────────────────────────────────
      if (req.method === 'POST' && path === '/auth/reset-with-otp') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const otp = String(body.otp || '').trim();
        const newPassword = String(body.newPassword || '');
        if (!email || !otp || !newPassword) return jsonCors({ ok: false, error: 'Todos los campos son obligatorios' }, 400);
        if (newPassword.length < 8) return jsonCors({ ok: false, error: 'La contrasena debe tener al menos 8 caracteres' }, 400);
        const user = await loadUserByEmail(env, email);
        if (!user) return jsonCors({ ok: false, error: 'No se encontro una cuenta con este correo' }, 404);
        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:otp_verify:' + ip;
        const intentos = Number(await env.USERS.get(rlKey) || '0');
        if (intentos >= 10) return jsonCors({ ok: false, error: 'Demasiados intentos. Espera unos minutos.' }, 429);
        const storedOtp = await env.USERS.get('otp:' + email);
        if (!storedOtp || storedOtp !== otp) {
          await env.USERS.put(rlKey, String(intentos + 1), { expirationTtl: 300 });
          return jsonCors({ ok: false, error: 'Codigo invalido o expirado' }, 401);
        }
        await env.USERS.delete('otp:' + email);
        await env.USERS.delete(rlKey);
        const saltBytes = new Uint8Array(16);
        crypto.getRandomValues(saltBytes);
        const saltHex = Array.from(saltBytes).map(b => b.toString(16).padStart(2, '0')).join('');
        const newHash = await hashPassword(newPassword, saltHex);
        const cred: UserPasswordCred = { email, hash: newHash, salt: saltHex, schoolKey: user.schoolKey, creado: nowSqlite() };
        await env.USERS.put('user_cred:' + email, JSON.stringify(cred));
        console.log('[auth] contrasena restablecida por OTP: ' + email);
        return jsonCors({ ok: true, schoolKey: user.schoolKey, email });
      }

      // ── Reset password with emergency recovery code ───────────────────────
      if (req.method === 'POST' && path === '/auth/reset-password') {
        const body: any = await req.json().catch(() => ({}));
        const email = String(body.email || '').trim().toLowerCase();
        const codigo = String(body.codigo || '').trim();
        const newPassword = String(body.newPassword || '');
        if (!email || !codigo || !newPassword) return jsonCors({ ok: false, error: 'Todos los campos son obligatorios' }, 400);
        if (newPassword.length < 8) return jsonCors({ ok: false, error: 'La contrasena debe tener al menos 8 caracteres' }, 400);
        const user = await loadUserByEmail(env, email);
        if (!user) return jsonCors({ ok: false, error: 'No se encontro una cuenta con este correo' }, 404);
        const ip = req.headers.get('CF-Connecting-IP') || 'anon';
        const rlKey = 'rl:reset:' + ip;
        const intentos = Number(await env.USERS.get(rlKey) || '0');
        if (intentos >= 15) return jsonCors({ ok: false, error: 'Demasiados intentos. Espera unos minutos.' }, 429);
        const hash = await hashCodigo(codigo);
        const codeSchoolKey = await env.USERS.get('recovery:' + hash);
        if (!codeSchoolKey || codeSchoolKey !== user.schoolKey) {
          await env.USERS.put(rlKey, String(intentos + 1), { expirationTtl: 600 });
          return jsonCors({ ok: false, error: 'Codigo de recuperacion invalido o no corresponde a esta cuenta' }, 401);
        }
        await env.USERS.delete('recovery:' + hash);
        const metaRaw = await env.USERS.get('recoverymeta:' + user.schoolKey);
        if (metaRaw) {
          try {
            const meta = JSON.parse(metaRaw);
            meta.hashes = (meta.hashes || []).filter((h: string) => h !== hash);
            await env.USERS.put('recoverymeta:' + user.schoolKey, JSON.stringify(meta));
          } catch { /* meta corrupta */ }
        }
        const saltBytes = new Uint8Array(16);
        crypto.getRandomValues(saltBytes);
        const saltHex = Array.from(saltBytes).map(b => b.toString(16).padStart(2, '0')).join('');
        const newHash = await hashPassword(newPassword, saltHex);
        const cred: UserPasswordCred = { email, hash: newHash, salt: saltHex, schoolKey: user.schoolKey, creado: nowSqlite() };
        await env.USERS.put('user_cred:' + email, JSON.stringify(cred));
        await env.USERS.delete(rlKey);
        console.log('[auth] contrasena restablecida por codigo de emergencia: ' + email);
        return jsonCors({ ok: true, schoolKey: user.schoolKey, email });
      }

      ${AUTH_ANCHOR.trim()}`;

src = src.slice(0, authIdx) + NEW_ENDPOINTS + src.slice(authIdx + AUTH_ANCHOR.length);

writeFileSync(indexPath, src, 'utf8');
console.log('✅ index.ts patched successfully');
