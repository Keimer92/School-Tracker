# Cloudflare account administration

Run these commands from `cloudflare-sync/`. The CLI uses the deployed Worker
admin API and requires a current Google ID token for an active administrator.
It does not use or print the Wrangler API token.

## Set up the admin token in PowerShell

Acquire the ID token through the trusted administrator sign-in flow. Enter it
without echoing it to the terminal:

```powershell
$secure = Read-Host "Google admin ID token" -AsSecureString
$pointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
try {
  $env:SCHOOLTRACKER_ADMIN_ID_TOKEN = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($pointer)
} finally {
  [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($pointer)
}
```

The token remains in the current PowerShell process environment until removed.
Do not save it in a file, command history, or source control. Remove it when
finished:

```powershell
Remove-Item Env:SCHOOLTRACKER_ADMIN_ID_TOKEN
$secure.Dispose()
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
