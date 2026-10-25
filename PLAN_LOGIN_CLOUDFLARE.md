# Implementation Plan: Cloudflare Email/Password Login & Database Restore

## Overview
This plan implements an authentication flow for Cloudflare D1 sync within `WelcomePage.svelte` that feels like an authentic email/password login. Rather than exposing technical recovery codes or raw `schoolKey` strings, the user enters an **Email** and **Password** (or registers a new account). The application authenticates against the Cloudflare Worker, configures the sync profile automatically, and triggers the database pull/restore into the local SQLite database.

---

## 1. Cloudflare Worker Updates (`cloudflare-sync/src/index.ts`)

Add native credential management in the Worker while preserving all existing tables, KV namespace layouts, and Google OAuth endpoints:

### Endpoints
1. **`POST /auth/register`**
   - Payload: `{ email: string, password: string }`
   - Validations:
     - Trim email, convert to lowercase, check format.
     - Validate password length ($\ge 8$ chars).
     - Check KV `user_cred:${email}` to ensure account doesn't already exist.
   - Processing:
     - Generate a random 16-byte salt (hex).
     - Derive key hash using Web Crypto `PBKDF2-SHA256` with 100,000 iterations.
     - Generate random `schoolKey` (`randomSchoolKey()`).
     - Store record in `USERS` KV:
       `user_cred:${email}` $\to$ `{ email, hash, salt, schoolKey, creado: nowSqlite() }`
     - Store route in `SCHOOL_ROUTING` KV: `${schoolKey} -> 'primary'`.
     - Also register profile in `USERS` KV:
       `user:${email}` $\to$ `{ sub: 'email:' + email, email, nombre: email.split('@')[0], schoolKey, rol: 'user', creado: nowSqlite() }`
   - Response: `{ ok: true, schoolKey, email }`

2. **`POST /auth/login`**
   - Payload: `{ email: string, password: string }`
   - Processing:
     - Fetch `user_cred:${email.toLowerCase()}` from `USERS` KV.
     - If not found: return 401 with `{ ok: false, error: 'Invalid credentials or user does not exist' }`.
     - Compute PBKDF2 hash using stored `salt` and compare in constant time (`crypto.subtle.timingSafeEqual`).
     - If valid: return `{ ok: true, schoolKey: cred.schoolKey, email: cred.email }`.
   - Security: Rate-limiting per IP (similar to `/nube/recuperar` lockout) to prevent brute force.

---

## 2. Frontend Cloud Client Service (`frontend/src/lib/cloudCredentials.ts`)

Create a dedicated TypeScript helper module adhering to the 2026-10-23 English-only convention:

- Methods:
  - `loginWithEmail(workerUrl, email, password): Promise<{ ok: boolean, schoolKey: string, email: string }>`
  - `registerWithEmail(workerUrl, email, password): Promise<{ ok: boolean, schoolKey: string, email: string }>`
- Automatically trims inputs and performs basic validation.

---

## 3. Localization (`frontend/src/lib/locales/es.ts` & `en.ts`)

Add translation keys for the new email/password login UI:
- `welcome.nube.tabLogin`: "Iniciar sesión" / "Sign in"
- `welcome.nube.tabRegister`: "Crear cuenta" / "Create account"
- `welcome.nube.email`: "Correo electrónico" / "Email"
- `welcome.nube.emailPh`: "ejemplo@correo.com" / "example@email.com"
- `welcome.nube.password`: "Contraseña" / "Password"
- `welcome.nube.passwordPh`: "Tu contraseña" / "Your password"
- `welcome.nube.confirmPassword`: "Confirmar contraseña" / "Confirm password"
- `welcome.nube.btnEntrar`: "Iniciar sesión y restaurar base de datos" / "Sign in & restore database"
- `welcome.nube.btnRegistrar`: "Crear cuenta y sincronizar" / "Create account & sync"
- `welcome.nube.passMismatch`: "Las contraseñas no coinciden" / "Passwords do not match"
- `welcome.nube.passShort`: "La contraseña debe tener al menos 8 caracteres" / "Password must be at least 8 characters"
- `welcome.nube.loginExito`: "Sesión iniciada correctamente" / "Successfully signed in"

---

## 4. UI/UX in `WelcomePage.svelte` (macOS Design System)

Transform the Cloudflare view (`viewNube = true`):
1. **Header & Context:**
   - Retain macOS hero icon and back button (`welcome-back`).
   - Clean segmented control / toggle chips: **[Iniciar sesión]** | **[Crear cuenta]**.
2. **Main Login Form Card:**
   - Standard glass card (`welcome-panel` with macOS tokens).
   - Email input with email icon and validation.
   - Password input with toggle button to reveal/hide characters.
   - Primary macOS action button:
     - In "Login" mode: **"Iniciar sesión y restaurar base de datos"**.
     - In "Register" mode: **"Crear cuenta y comenzar"**.
3. **Execution Flow on Submit:**
   - Set `loading = true` with clear loading message (`Iniciando sesión...`, `Descargando base de datos desde Cloudflare...`).
   - Upon successful login:
     1. Store configuration in local settings via `d1SyncService.saveConfig(workerUrl, schoolKey)`.
     2. Update local profile email (`setCurrentEmail(email)`).
     3. Invoke D1 pull/sync (`continuarConNubeGuardada()`).
     4. SQLite local database is populated with data from Cloudflare.
     5. Navigate into the application (or wizard if database is empty).
4. **Secondary / Advanced Options (Collapsed accordion):**
   - Keep `.key` import and manual key paste available under an expandable details section (*"Opciones avanzadas / Importar archivo .key"*), avoiding clutter for standard users.

---

## 5. Verification & Testing

1. Run `npx svelte-check --tsconfig ./tsconfig.json` to verify types and runes in Svelte 5.
2. Build checks (`go build` / test suite in `internal/db`).
3. Manual testing of UI transitions, responsive behavior on desktop and mobile viewports, light/dark mode contrast according to macOS tokens.
