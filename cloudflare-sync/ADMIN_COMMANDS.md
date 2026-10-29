# Cloudflare account administration

> **Preferred way: the in-app admin panel.** School Tracker ships a GUI for the
> same operations: sign in once with the administrator Google account from the
> cloud panel (**Nube → Cloudflare D1** → "Cuenta de Google (nube)"; the same
> sign-in also links Google Drive), then open **Settings → System → Accounts
> (admin)** (visible only for the `admin` role). It uses the session token
> already stored in the app and refreshes it silently, so the token-copying
> steps below are not needed there. The CLI documented here remains for headless
> scripting and as a fallback when the app is unavailable.

Run these commands from `cloudflare-sync/`. The CLI uses the deployed Worker
admin API and requires a current Google ID token for an active administrator.
It does not use or print the Wrangler API token.

## Sign in and set the admin token in PowerShell

The CLI does not start Google sign-in itself. It needs a short-lived Google ID
token from an administrator who is already signed in to School Tracker. Wrangler
login is separate: it authenticates Cloudflare deployments, not Worker admin
requests.

1. Open School Tracker and sign in to Cloudflare using the administrator Google
   account.
2. Open the app's developer console. In the desktop app, press `Ctrl+Shift+I`
   to open developer tools, then select **Console**. If the shortcut is
   unavailable, open the app's developer tools using its configured Wails
   development workflow.
3. Paste and run this snippet in the console:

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

4. Copy the returned value. It is a long string with three sections separated
   by periods (`.`). Do not copy the JSON wrapper, quotes, or any refresh token.
   If the console says no token was found, confirm the administrator signed in
   to Cloudflare (not only Google Drive), then run the snippet again.
5. In PowerShell, change to this directory if needed:

   ```powershell
   Set-Location "D:\Mis Proyectos\Go + Wails v3\school-tracker\cloudflare-sync"
   ```

6. Enter the token into a hidden secure prompt. Paste the copied value when
   prompted and press Enter; PowerShell does not display the pasted token:

```powershell
$secure = Read-Host "Google admin ID token" -AsSecureString
$pointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
try {
  $env:SCHOOLTRACKER_ADMIN_ID_TOKEN = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($pointer)
} finally {
  [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($pointer)
}
```

7. Check that the CLI can authenticate and list accounts:

   ```powershell
   npm run admin -- list
   ```

   If it reports authentication failure, sign in again to refresh the Google
   ID token and repeat steps 3–6. The token expires; `wrangler login` does not
   refresh it.

The token remains in this PowerShell process environment until removed. Do not
save it in a file, command history, or source control. Remove it when finished:

```powershell
Remove-Item Env:SCHOOLTRACKER_ADMIN_ID_TOKEN
$secure.Dispose()
```

If you opened a new PowerShell window, repeat the steps above; environment
variables do not carry over between windows. The separate Cloudflare deployment
login is only needed to publish Worker changes:

```powershell
npx wrangler login
```

Optionally override the production Worker URL:

```powershell
$env:SCHOOLTRACKER_WORKER_URL = "https://your-worker.example.workers.dev"
```

## Commands

```powershell
npm run admin -- list
npm run admin -- suspend teacher@example.com
npm run admin -- restore teacher@example.com
npm run admin -- delete-data teacher@example.com
npm run admin -- delete-account teacher@example.com
```

- `list` shows registered profiles, roles, creation dates, and suspension state.
- `suspend` revokes the account's Worker routing without deleting its data.
- `restore` re-enables routing for a suspended account.
- `delete-data` permanently removes the account's D1 rows and tombstones but
  keeps its credentials and profile.
- `delete-account` permanently removes its D1 namespace, routing entry, profile,
  email/password credentials, OTP, and recovery-code records. Administrator
  accounts cannot be deleted.

Both deletion commands prompt for the exact email before sending the request.
The full account deletion endpoint independently requires the matching
`confirmEmail` field. Treat it as irreversible.
