# School Tracker — Infraestructura de nube (Cloudflare Worker + D1)

> **LEGACY WORKER — NOT DEPLOYED SINCE 2026-11-01.**
> The live worker is built from the sync-kit's manifest-driven template at
> `D:\Mis Proyectos\Core Station\Cloudflare D1\worker\template\src`, assembled
> into `worker\instances\school-tracker` and deployed under this same worker
> name. Editing `src/index.ts` or `wrangler.toml` here has **no effect** on
> production.
>
> This folder is kept for two reasons only:
> 1. **Rollback** — `npx wrangler deploy` from here re-deploys the previous
>    implementation (the alternative to reverting through Cloudflare versioning;
>    see `docs/PLAN_SYNC_KIT.md`, swap of 2026-11-01).
> 2. **Files still in active use** — `fixtures/wire-session.json` (the golden
>    recording replayed by `internal/wiretest`), `schema-base-nueva.sql` (D1 DDL
>    reference), and `scripts/publicar-release.mjs` /
>    `scripts/generate-key.mjs` / `scripts/d1-provision.mjs` (release and
>    provisioning ops). Those must be migrated elsewhere before this folder can
>    be deleted.
>
> Sync engine / protocol / table-contract fixes go to the kit
> (`AGENTS.md` → "Where the sync code lives").

Worker de Cloudflare que hace de **backend de sincronización** para School
Tracker. Define el contrato HTTP que consume el cliente Go (`internal/d1/`).

> Copiado y adaptado desde el proyecto Tauri original
> (`D:\Mis Proyectos\Tauri\School Tracker\cloudflare-sync\`) para la **base D1
> nueva** de este repo. El contrato HTTP **no cambió**: rutas, cuerpos y
> nombres de campos son idénticos a los que espera el cliente.

## Contenido

| Archivo                     | Qué es                                                        |
| --------------------------- | ------------------------------------------------------------- |
| `src/index.ts`              | **Legacy** worker (ruteo, sync, auth, WebSockets). Contrato HTTP. |
| `schema.sql`                | Esquema D1 (16 tablas + `sync_metadata` + `sync_tombstone`).    |
| `scripts/migrate-asistencia.sql` | Migración idempotente de la clave de negocio de asistencia. |
| `scripts/d1-provision.mjs`  | Aprovisiona base + esquema + KV + school key (idempotente).    |
| `scripts/generate-key.mjs`  | Genera el archivo `.key` que importa la app.                   |
| `wrangler.toml`             | **Legacy** config (bindings, vars, migraciones): the live worker's config is the kit instance's. |
| `fixtures/wire-session.json`| **In use**: golden wire recording replayed by `internal/wiretest`. |
| `schools.json`              | Colegios a aprovisionar (solo `nube`).                          |
| `school-keys.json`          | **SECRETO** (no se versiona): school keys ↔ base D1.            |
| `package.json` / `tsconfig.json` | Typecheck del worker (`npm run typecheck`).               |

## Notas de la adaptación (qué se cambió respecto del proyecto Tauri)

- **Contrato HTTP intacto**: rutas, cuerpos y nombres de campos no se tocaron.
- `env.DB.execute(...)` → `env.DB.exec(...)` (4 lugares, dentro de la
  auto-migración del worker): `execute` ya no existe en la API actual de D1
  (`@cloudflare/workers-types` lo marca como error). Es una llamada interna a
  D1, no parte del contrato con la app.
- `wrangler.toml`: base D1 nueva con `database_id` placeholder; KV, Account ID,
  `GOOGLE_CLIENT_ID`, `ADMIN_EMAILS` y `ALLOWED_EMAILS` quedan los de la
  instancia anterior **marcados con avisos** para revisarlos.
- `scripts/d1-provision.mjs`: reescrito (idempotente, con confirmación, crea la
  base, aplica el esquema y actualiza el TOML).
- `scripts/generate-key.mjs`: busca la URL del worker en
  `frontend/src/lib/cloudAuth.ts` (este repo) o `src/lib/cloudAuth.ts` (el
  proyecto Tauri original).
- `schema.sql`: **sin cambios** (es el esquema que hay que aplicar a la base
  nueva).

## Rutas del Worker (no cambiar: es el contrato con el cliente Go)

| Ruta                   | Método | Qué hace                                                    |
| ---------------------- | ------ | ----------------------------------------------------------- |
| `/ping`                | GET    | Heartbeat, sin auth.                                          |
| `/auth`                | POST   | Login/registro con Google (`{ idToken }`) → devuelve `schoolKey`. |
| `/push`                | POST   | Sube filas changed: `{ since, deviceId, data, deletions }`.   |
| `/pull`                | POST   | Trae filas changed: `{ since, deviceId }` → `{ rows, deleted }`. |
| `/ids`                 | POST   | Reserva bloques de ids por tabla.                            |
| `/hello`               | POST   | Test de conexión (requiere `X-School-Key`).                   |
| `/stats`               | POST   | Conteo de filas del namespace.                                |
| `/usage`               | POST   | Consumo diario de D1 vía la API GraphQL de Cloudflare.        |
| `/reset`               | POST   | Borra los datos del namespace del school key.                 |
| `/ws`                  | GET    | WebSocket de push en tiempo real (Durable Object `SYNC_HUB`).  |
| `/admin/users`         | POST   | Lista de usuarios (solo admin).                               |
| `/admin/suspend`       | POST   | Suspende/restaura un usuario.                                 |
| `/admin/delete-data`   | POST   | Purga los datos de un usuario.                                |
| `/admin/delete-account` | POST  | Permanently deletes a non-admin account, its data, and credentials. Requires `{ "email": "...", "confirmEmail": "..." }` with matching values. |

Auth: header `X-School-Key` para las rutas de datos; `X-Auth-Token` (idToken
de Google) para las de admin.

`/admin/delete-account` is irreversible. It rejects administrator accounts and
requires the target email to be repeated in `confirmEmail`. For example:

```http
POST /admin/delete-account
X-Auth-Token: <Google ID token for an administrator>
Content-Type: application/json

{"email":"user@example.com","confirmEmail":"user@example.com"}
```

### Terminal account management

The CLI calls the protected Worker endpoints. It does not open a Google login
flow itself: it needs a current Google ID token from an administrator already
signed in to School Tracker. `wrangler login` is separate and only authenticates
Cloudflare deployment commands.

#### Sign in and provide the token

1. Open School Tracker and sign in to Cloudflare with the administrator Google
   account.
2. Open the app's developer tools and select **Console**. In the desktop app,
   `Ctrl+Shift+I` commonly opens them. If that shortcut is disabled in the
   installed build, use the app's configured Wails development workflow to open
   its WebView console.
3. Paste and run this snippet:

   ```js
   (() => {
     const raw = localStorage.getItem('stp_cloud_idtoken');
     if (!raw) return 'No Google token found. Sign in to Cloudflare in the app first.';
     try {
       const bundle = JSON.parse(raw);
       return bundle.idToken || raw;
     } catch {
       return raw;
     }
   })()
   ```

4. Copy the returned token. It is a long value with three sections separated
   by periods (`.`). Copy only the token—not quotes, JSON, or a refresh token.
   If the snippet reports that no token was found, make sure you signed in to
   **Cloudflare** in the app (a Google Drive login alone is not sufficient) and
   run the snippet again.
5. In PowerShell, move to `cloudflare-sync`:

   ```powershell
   Set-Location "D:\Mis Proyectos\Go + Wails v3\school-tracker\cloudflare-sync"
   ```

6. Paste the following block. When prompted, paste the token and press Enter;
   the secure prompt does not display it:

   ```powershell
   $secure = Read-Host "Google admin ID token" -AsSecureString
   $pointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
   try {
     $env:SCHOOLTRACKER_ADMIN_ID_TOKEN = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($pointer)
   } finally {
     [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($pointer)
   }
   ```

7. Verify authentication by listing accounts:

   ```powershell
   npm run admin -- list
   ```

   If the Worker reports an authentication error, sign in again to Cloudflare
   in School Tracker, retrieve a fresh token, and repeat steps 3–7. Google ID
   tokens expire; `wrangler login` does not refresh them.

The token remains in that PowerShell process environment until removed. Do not
save it in a file, command history, or source control. At the end of the session,
run:

```powershell
Remove-Item Env:SCHOOLTRACKER_ADMIN_ID_TOKEN
$secure.Dispose()
```

If you open a new PowerShell window, repeat the setup because environment
variables do not carry over. The CLI targets the production Worker by default;
set `SCHOOLTRACKER_WORKER_URL` to override it.

#### Commands

```powershell
npm run admin -- list
npm run admin -- suspend teacher@example.com
npm run admin -- restore teacher@example.com
npm run admin -- delete-data teacher@example.com
npm run admin -- delete-account teacher@example.com
```

- `list` displays registered accounts, roles, creation dates, and suspension
  status.
- `suspend` revokes the account's Worker routing without deleting its data;
  `restore` re-enables routing.
- `delete-data` permanently deletes the account's D1 rows and tombstones but
  keeps its profile and credentials.
- `delete-account` permanently deletes the D1 namespace and the account's
  routing entry, profile, email/password credentials, OTP, and recovery-code
  records. Administrator accounts cannot be deleted.

Both deletion commands prompt for the exact email before proceeding.
`delete-account` is irreversible. Full command and token-handling notes are in
[`ADMIN_COMMANDS.md`](./ADMIN_COMMANDS.md).

---

## Paso a paso del setup

> Requisito: Node >= 18 y una cuenta de Cloudflare (el plan gratuito alcanza).
> Todos los comandos se corren **dentro de `cloudflare-sync/`**.

### 1. Crear la base D1

En el **dashboard** de Cloudflare: `Workers & Pages → D1 → Create database`,
nombre `schooltracker-nube-v2`.

O por CLI:

```bash
npx wrangler d1 create schooltracker-nube-v2
```

Anotá el **Database ID** (UUID) que te muestra.

### 2. Pegar el `database_id` en `wrangler.toml`

```toml
[[d1_databases]]
binding = "DB"
database_name = "schooltracker-nube-v2"
database_id = "<PEGÁ EL UUID DE TU BASE NUEVA>"
```

> Si dejás el placeholder `REEMPLAZAR_CON_EL_ID_DE_LA_BASE_NUEVA`, el deploy
> falla y el worker responde con un error de binding de D1.

### 3. Aplicar el esquema

Con **wrangler v4** (el que se usa acá):

```bash
npx wrangler d1 execute schooltracker-nube-v2 --file=./schema.sql --remote
```

Variantes:

- `--remote` es obligatorio para que pegue a la base de la nube (sin él, va a
  la base local de `.wrangler/`).
- `--yes` evita el prompt de confirmación.
- Para **verificar** qué se creó: `npx wrangler d1 execute schooltracker-nube-v2 --command="SELECT name FROM sqlite_master WHERE type='table'" --remote`.

`schema.sql` usa `CREATE TABLE IF NOT EXISTS`, así que **se puede volver a
aplicar** sin romper nada.

Además, el worker aplica en caliente su propia auto-migración
(`ensureSchema`) la primera vez que recibe una request: agrega columnas
(`sk`, `device_id`, `tipo`, `ano_lectivo_id`, `plantilla_id`), crea índices y
reconstruye las tablas que tenían `UNIQUE` globales. Es decir: **aplicar
`schema.sql` es la base, pero el worker se auto-repara solo**.

### 4. KV namespaces

Hace falta dos:

- `SCHOOL_ROUTING` → school key → base (ruteo).
- `USERS` → email → school key, perfil, rol.

Si seguís con la **misma cuenta** de Cloudflare, los ids que ya están en
`wrangler.toml` (`6114e848…` y `a4ebcfe5…`) siguen siendo válidos: dejalos.
Si es una cuenta nueva, crealos y pegá los ids:

```bash
npx wrangler kv namespace create SCHOOL_ROUTING
npx wrangler kv namespace create USERS
```

### 5. Desplegar

```bash
npx wrangler login          # sólo la primera vez (abre el navegador)
npx wrangler deploy
```

Te devuelve la URL: `https://schooltracker-d1-sync.<TU-SUBDOMINIO>.workers.dev`.

### 6. Ajustar variables y secretos

En `wrangler.toml`, `[vars]` — **todo esto venía de la instancia anterior**:

| Variable            | Qué hay que hacer                                                        |
| ------------------- | ------------------------------------------------------------------------ |
| `CF_ACCOUNT_ID`     | Cambiar por el de tu cuenta (`npx wrangler whoami` o el dashboard).        |
| `GOOGLE_CLIENT_ID`  | Crear tu **propio** cliente OAuth de Google (ver abajo) y pegarlo.        |
| `ADMIN_EMAILS`      | Tu email (separado por coma si hay varios).                               |
| `ALLOWED_EMAILS`    | Las cuentas de Google que pueden iniciar sesión. Vacío = cualquiera.       |

El **secret** (no va en el TOML):

```bash
npx wrangler secret put CF_API_TOKEN
```

`CF_API_TOKEN` es un token de API de Cloudflare con permiso de lectura sobre
D1/Analytics; lo usa la ruta `/usage` para mostrar el consumo. Se define como
**secret**, no como var: nunca va al repositorio.

**Cliente OAuth de Google** (para el login en la nube):

1. Google Cloud Console → proyecto → `APIs y servicios → Credenciales`.
2. `Crear credenciales → ID de cliente OAuth 2.0 → Aplicación web`.
3. URI de redirección autorizado: `https://<tu-worker>.workers.dev/auth`.
4. Copiá el **Client ID** a `GOOGLE_CLIENT_ID` en `wrangler.toml` y redesplegá.

### 7. Nube sin cuenta (alta y códigos de recuperación)

La app puede crear un espacio nuevo sin Google, sin correo y sin tarjeta. La
seguridad para volver a entrar son **6 códigos de un solo uso**:

| Ruta | Cuerpo | Respuesta |
| --- | --- | --- |
| `POST /nube/nueva` | — | `{schoolKey, worker, codigos[]}` |
| `POST /nube/recuperar` | `{codigo}` | `{schoolKey, worker}` |
| `POST /nube/codigos` | header `X-School-Key` | `{codigos[]}` |

- En KV solo queda el **SHA-256** de cada código (`recovery:<hash>`), nunca el
  código en claro. Se muestran una sola vez.
- Al recuperar, ese código se borra (un solo uso).
- `/nube/codigos` invalida la tanda anterior y emite una nueva.
- `/nube/recuperar` tiene un límite de 20 intentos por IP cada 10 minutos.

### 8. Probar

```bash
curl -X POST https://<tu-worker>.workers.dev/hello \
  -H "X-School-Key: <schoolKey>" \
  -H "Content-Type: application/json" \
  -d "{}"
```

El `schoolKey` lo genera `scripts/d1-provision.mjs` (ver más abajo) o el
propio login con Google (`POST /auth` devuelve `schoolKey`).

Otros tests rápidos:

```bash
curl https://<tu-worker>.workers.dev/ping
# → {"ok":true,"serverTime":"..."}
```

### 9. (Opcional) Conectar la app

```bash
node scripts/generate-key.mjs --url https://<tu-worker>.workers.dev
```

Genera `schooltracker-nube.key` en la raíz del repo: es el archivo que la app
importa desde **Ajustes → General → ☁️ Nube D1 → Importar .key**. Lleva el
`schoolKey` adentro: **es una credencial, no lo commitees**.

> ⚠️ El frontend tiene la URL del worker por defecto en
> `frontend/src/lib/nubeSinCuenta.ts` (`WORKER_POR_DEFECTO`), que puede
> sobreescribirse con `VITE_D1_WORKER_URL` en `frontend/.env`.

---

## Script de provisión (`scripts/d1-provision.mjs`)

Hace todo lo de los pasos 1–4 de una, y es **idempotente** (se puede correr
las veces que haga falta sin duplicar nada):

```bash
node scripts/d1-provision.mjs              # plan + confirmación interactiva
node scripts/d1-provision.mjs --dry-run    # muestra el plan, no toca nada
node scripts/d1-provision.mjs --yes        # sin confirmaciones
node scripts/d1-provision.mjs --no-create  # no crear la base si falta
node scripts/d1-provision.mjs --no-kv      # no tocar los KV namespaces
node scripts/d1-provision.mjs --skip-schema# no aplicar schema.sql
node scripts/d1-provision.mjs --deploy     # además: wrangler deploy
```

Qué hace, en orden:

1. Lee `wrangler.toml` (nombre de la base, id de D1, ids de KV).
2. Lista las bases de la cuenta (`wrangler d1 list --json`).
   - Si la base **no existe**: pregunta y la crea (`wrangler d1 create`), y
     escribe el `database_id` en el TOML.
   - Si **existe**: reutiliza el id real (el del dashboard manda sobre lo que
     diga el TOML) y lo escribe en el TOML si difiere.
3. Aplica `schema.sql` y `scripts/migrate-asistencia.sql` con `--remote --yes`.
4. Verifica los KV namespaces: si falta el id, pregunta y los crea.
5. Reutiliza la school key de `school-keys.json` (no invalida los
   dispositivos ya conectados) o acuña una nueva, y la registra en
   `SCHOOL_ROUTING`.
6. Con `--deploy`, despliega el Worker.

---

## Troubleshooting

### El worker da 404 o "no such binding"

- **Base mal enlazada**: el `database_id` de `[[d1_databases]]` no es el de tu
  base. Verificá con `npx wrangler d1 list --json` y corregí el TOML, o
  re-corré `node scripts/d1-provision.mjs`.
- **404 en una ruta**: el `/hello` es `POST`. Un `GET` a `/hello` cae en el
  404 del ruteo. Mirá el método en la tabla de rutas.
- **404 con `School key desconocida o suspendida`**: el `X-School-Key` no está
  en el KV `SCHOOL_ROUTING` (o la cuenta fue suspendida por un admin).
  Re-registrala: `npx wrangler kv key put --namespace-id=<SCHOOL_ROUTING_ID> "<schoolKey>" <databaseId> --remote`.
- **Deployment checklist**: en el dashboard, `Workers & Pages → tu worker →
  Settings → Bindings` tiene que listar `DB` (D1), `SCHOOL_ROUTING` (KV),
  `USERS` (KV) y `SYNC_HUB` (Durable Object).

### El login de Google falla

- **`invalid_client` / `unauthorized_client`**: el `GOOGLE_CLIENT_ID` es el de
  la instancia anterior. Creá el tuyo y redesplegá.
- **`redirect_uri_mismatch`**: el URI de redirección del cliente OAuth de
  Google no es exactamente `https://<tu-worker>.workers.dev/auth`.
- **`Error 400: redirect_uri_mismatch` con mayúsculas**: mismo problema, el
  redirect URI de Google es case-sensitive.
- **La cuenta no está autorizada**: el `ALLOWED_EMAILS` está vacío o no
  incluye ese correo → `403 "Esta cuenta de Google no está autorizada..."`.
  Agregá el correo y redesplegá.
- **Error de red / `disallowed_useragent`**: Google no/login en WebViews
  embebidos. La app tiene que abrir el navegador del sistema (ya está
  contemplado en `internal/drive` / `internal/platform`).

### El sync reporta cuota excedida

La cuota del plan gratuito es de **100.000 filas escritas/día** en D1. Con
~8.000 filas sincronizables, **12 pushes completos la agotan**.

- Revisá el consumo: `POST /usage` (necesita `CF_API_TOKEN` y `CF_ACCOUNT_ID`
  configurados) o el panel de D1 en el dashboard.
- **Nunca anules `last_push_sync` a mano**: un `NULL` significa "mandá todo".
  Solo se justifica para una recuperación real (full sync).
- Si el push falla, el cursor de push **no debe avanzar** (si avanzara, los
  cambios locales que nunca llegaron se marcarían como subidos → pérdida
  silenciosa de datos).
- La app tiene un **freno de reintentos** (backoff de 5/15/30/60/120/240 min)
  que, mientras está activo, hace **solo pull** (leer no gasta cuota).

### "Durable Object namespace not found"

Falta la migración en el TOML. Tiene que estar:

```toml
[durable_objects]
bindings = [{ name = "SYNC_HUB", class_name = "SyncHub" }]

[[migrations]]
tag = "v1_sync_hub"
new_sqlite_classes = ["SyncHub"]
```

Cambiar el `tag` crea una clase nueva y **reinicia** el estado del DO
(cuesta 1 de las pocas migraciones que Cloudflare permite).

### La school key no funciona en la app

- Regenerá el archivo: `node scripts/generate-key.mjs --url https://<tu-worker>.workers.dev`.
- Verificá que el `schoolKey` del `.key` esté en el KV `SCHOOL_ROUTING`.
- `school-keys.json` **no** se versiona (está en `.gitignore`): es una
  credencial.

---

## ESTADO ACTUAL (desplegado el 2026-10-21)

| Recurso | Valor |
|---|---|
| Worker | `schooltracker-go-wails-v3` |
| URL | `https://schooltracker-go-wails-v3.pedroluisnfc.workers.dev` |
| D1 (binding `DB`) | `school-tracker-mined-go-wails-v3` |
| database_id | `377af671-9119-4fa9-ab12-6f6205506ed4` |
| schoolKey | `stp_9e64cd160c1f4dd1c4` (registrada en el KV `SCHOOL_ROUTING`) |
| KV | `SCHOOL_ROUTING` `6114e848…` · `USERS` `a4ebcfe5…` (los de la cuenta, reusados) |
| Durable Object | `SYNC_HUB` (migración `v1_sync_hub`) |

El **worker viejo `schooltracker-d1-sync` NO se tocó**: sigue sirviendo a la app
Tauri original. Por eso el nuevo tiene otro nombre.

### Configuración del cliente

`frontend/.env` (gitignored):

```
VITE_GOOGLE_CLIENT_ID=…
VITE_GOOGLE_CLIENT_SECRET=…
VITE_D1_WORKER_URL=https://schooltracker-go-wails-v3.pedroluisnfc.workers.dev
```

### ⚠️ El UNIQUE global y el "de-unique"

`deUniqueTables()` del worker **quita** el `UNIQUE` global de `nombre`/`codigo`
(para que varias escuelas convivan en una D1) pero **no crea** el índice único por
`(clave, sk)` que necesita el `ON CONFLICT(nombre)` del upsert. Con la base
nueva, el push fallaba con:

```
ON CONFLICT clause does not match any PRIMARY KEY or UNIQUE constraint
```

**Solución aplicada** (misma forma que la base que sí funcionaba):
`schema-base-nueva.sql` replica el esquema con los `UNIQUE` y además marca
`sync_metadata.deunique_v2 = 1`, para que el worker **no** vuelva a desmontar las
tablas al arrancar.

**Para una base nueva**: aplicar `schema-tablas.sql` + `schema-indices.sql`
(uno por sentencia: D1 rechaza lotes grandes de DDL con `D1_RESET_DO`) y poner
el flag.

Si en el futuro se quiere multi-escuela en una misma D1, hay que crear índices
únicos `(nombre, sk)` y cambiar el `ON CONFLICT` del worker a `(bk, sk)`.
---

## Conectar la app con un enlace profundo (sin escribir la clave)

```
schooltracker://conectar?key=stp_9e64cd160c1f4dd1c4&worker=https://schooltracker-go-wails-v3.pedroluisnfc.workers.dev
```

- **Android**: el link abre la app (intent-filter `schooltracker` en el manifest),
  guarda la config y **restaura la base desde D1**.
- **Escritorio**: `school-tracker.exe "schooltracker://conectar?key=...&worker=..."`.
  Para que el link lo abra la app hay que registrar el protocolo en Windows
  (opcional; el comando funciona igual).

El `worker` es opcional: si no viene, se usa el de por defecto (el que viene
horneado en el build, `VITE_D1_WORKER_URL`).

Pendiente: la **opcion 3** (escanear un QR) reutiliza el mismo flujo: el QR solo
tiene que producir esta URL.