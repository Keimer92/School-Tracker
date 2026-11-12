# PLAN_SYNC_KIT — Extract the Cloudflare sync stack into a reusable kit

Goal: split the D1 sync engine (client + worker + protocol) out of School Tracker
so every one of our apps (Go + Wails v3 or Flutter) can run its **own worker, own
D1 database and own schema manifest** against the same tested code.

This plan superseded nothing: the Tauri→Go+Wails migration it sat next to is
finished. It only touches the cloud layer (`internal/d1`, `cloudflare-sync`, the
`d1_*` commands and cloud frontend services). `internal/drive` (Google Drive)
is out of scope.

## Current state (2026-10-31)

| Piece | Location | Generic? |
|---|---|---|
| HTTP client (`X-School-Key`, POST JSON) | `internal/d1/client.go` (114 lines) | 100% generic |
| Table registry (22 tables, PKs, business keys, computed columns) | `internal/d1/tables.go` (175) | 100% School Tracker |
| Push payload builder | `internal/d1/collect.go` (425) | skeleton generic; the `LEFT JOIN estudiante` and the 8 `sync_pending_deletions_*` names are hard-coded |
| Sync engine (2 cursors, retry brake 5–240 min, anti-reloop, reset/usage/hello/ids, restore) | `internal/d1/sync.go` (1,321) | logic generic; `switch` on table names at :586 and :983 |
| Worker (push/pull/tombstones/canonicalization + WS hub + auth/OTP/admin + RELEASES/updater + `/nube/*` provisioning) | `cloudflare-sync/src/index.ts` (1,860, single file) | `TABLES` / `BUSINESS_KEY` / `CANONIZA_ESTUDIANTE` mirror `tables.go` |
| Wails glue (14 `d1_*` commands, events, `d1_config`) | `internal/api/d1.go` (271) | stays in the app |
| Frontend cloud services | `d1SyncService.ts`, `wsSyncService.ts`, `cloudLogin.ts`, `ModalNubeD1.svelte` … | stays in the app (Wails-specific) |

`internal/d1` imports only stdlib and takes a `*sql.DB`; the coupling is by
hard-coded names, not by dependencies. That is what this plan removes.

**Core problem:** the sync contract (tables, PKs, business keys, computed
columns) is duplicated in three places with no single source of truth:
`tables.go`, the worker's `TABLES`, and the `switch` statements inside
`sync.go` / `collect.go`.

## Target architecture

One independent repository — `sync-kit` — with a **declarative per-project
schema manifest** as the single source of truth, consumed at build time by the
Go engine, the worker and the Dart client.

```
sync-kit/
├── protocol/
│   └── schema.spec.md          ← manifest format + HTTP contract (versioned)
├── go/syncengine/              ← generic engine (extracted internal/d1)
│   ├── client.go               ← HTTP + X-School-Key (moved as-is)
│   ├── registry.go             ← TableSpec / Registry (injected, no table names inside)
│   ├── collect.go              ← payload builder driven by Registry
│   └── sync.go                 ← SyncAll, cursors, retry brake, anti-reloop, reset/ids/usage
├── worker/                     ← ONE template worker, built per project
│   ├── src/engine.ts           ← push/pull/tombstones/canonicalization (manifest-driven)
│   ├── src/hub.ts              ← WebSocket Durable Object (optional binding)
│   ├── src/releases.ts         ← KV RELEASES updater (optional binding)
│   ├── src/auth.ts             ← Google/OTP/admin (optional, branded)
│   ├── src/provision.ts        ← /nube/* + routing KV (optional)
│   └── wrangler.toml.template
├── dart/sync_client/           ← Flutter client over the same HTTP protocol
├── scripts/
│   ├── provision.mjs           ← ex d1-provision.mjs (parameterized)
│   └── generate-key.mjs        ← ex generate-key.mjs (per-project .key)
└── docs/protocol.md            ← endpoints, payloads, cursor semantics
```

Each application keeps its own manifest (e.g.
`<app>/cloud/sync.schema.json`) alongside the kit version it pins. Adding a
table to an app = edit that JSON + the app's local SQLite migration. No kit
code changes.

### Deployment model: one worker + one D1 per project

Every project gets its **own** Worker deployment and its **own** D1 database,
both created from the same kit template with the project's manifest compiled
in. Reasons:

- Different business domains mean different schemas; a shared multi-schema
  worker would need per-namespace schema versioning inside every request and
  would complicate tombstones/canonicalization for no real benefit.
- Isolation: a bad push from app X cannot corrupt app Y's database; quota and
  Analytics are per app; secrets (Google client id, Resend, admin emails) are
  per brand.
- The code is identical across deployments — only `wrangler.toml` names and
  the manifest differ, so updates roll out by rebuilding each worker.

The `SCHOOL_ROUTING` KV keeps working *within* a project (several schools on
one D1), which is a different axis than several projects.

### The manifest

Conceptual shape (full spec in `protocol/schema.spec.md`):

```json
{
  "version": 1,
  "namespace": "school-tracker",
  "tables": {
    "asistencia": {
      "pk": ["estudiante_codigo", "fecha"],
      "cols": ["id", "estudiante_id", "fecha", "estado", "observacion", "updated_at"],
      "computed": [{ "column": "estudiante_codigo", "via": "join",
                     "table": "estudiante", "fk": "estudiante_id", "target": "codigo" }],
      "strategy": "rewrite-fk-by-code",
      "tombstone": "asistencia"
    },
    "nota":    { "strategy": "validate-only" },
    "colegio": { "pk": ["id"], "business_key": "nombre", "strategy": "catalog" },
    "criterio":{ "business_key": ["indicador_id", "orden"], "strategy": "pair-key" }
  }
}
```

### Strategies (replace today's `switch` cases)

| Strategy | Today it is | Semantics |
|---|---|---|
| `upsert` | default path | generic upsert by canonical PK |
| `catalog` | `upsertCatalog` + `BusinessKeyTables` | reconcile by business key, preserve local id |
| `rewrite-fk-by-code` | `upsertAsistencia`, `estudiante_retirado` | travel with the referenced row's business code; receiver rewrites the local FK to its own id |
| `pair-key` | `upsertCriterio` | identity is a (parent_id, orden) pair |
| `validate-only` | `nota` | receiver checks the attached code resolves to the same local row; drops otherwise (known limitation, see Risks) |

Anything a project needs that is not in this set goes through an injectable
`UpsertHook func(table string, row Row) (handled bool, err error)` — escape
hatch only, never for logic two projects share (then it becomes a strategy in
the kit and everyone inherits it).

Local infrastructure tables the kit owns (created automatically in each app's
SQLite): `d1_config`, `sync_recent_pulls`, `sync_pending_deletions` (+ the
per-table tombstone tables) and `d1_id_blocks`.

## Phases

### Phase 0 — Safety net (no behavior change) ✅ DONE 2026-10-31
- Capture the current wire contract as fixtures: real `/push|pull|hello|stats|ids|reset`
  request/response pairs from this app against the deployed worker (or a
  `miniflare` harness).
- Existing `internal/d1` tests (~937 lines) are the behavioral oracle.
- Exit: fixtures replay byte-for-byte.
- Delivered: `internal/wiretest` runs one deterministic session (pinned clock
  + device generator, fixed `updated_at` seed) against the REAL worker on
  `wrangler dev --local` and records 14 exchanges to
  `cloudflare-sync/fixtures/wire-session.json`; `TestReplayDelContratoWire`
  re-runs the session against the recording and fails on any byte of drift.
  `/usage` is NOT captured (needs Cloudflare Analytics, absent in local
  simulation; its request is `{}` and it writes nothing).
  Re-capture recipe (from `cloudflare-sync/`):
  ```bash
  npx wrangler d1 execute school-tracker-mined-go-wails-v3 --local --file=./schema-base-nueva.sql
  npx wrangler kv key put --binding SCHOOL_ROUTING --local stp_fixture primary
  npx wrangler dev --local --ip 127.0.0.1 --port 8791   # background
  FIXTURE_WORKER_URL=http://127.0.0.1:8791 go test ./internal/wiretest
  ```
  NOTE: `schema.sql` alone is NOT a valid local base (missing tables get
  re-created by the worker's migrate() without the UNIQUE constraints the
  upserts need); provision local from `schema-base-nueva.sql` (matches prod).

### Phase 1 — De-specific `internal/d1` in place (still this repo) ✅ DONE 2026-10-31
- Introduce `TableSpec`/`Registry` in the package; the app's table list moves
  to `internal/syncschema/` in this repo (School Tracker keeps its manifest).
- Replace the `switch` blocks in `sync.go` (:586, :983), the hard-coded
  `LEFT JOIN estudiante` in `collect.go` and the `sync_pending_deletions_*`
  list with Registry-driven generics + the named strategies.
- Exported API `Tablas`/`PKCols`/… goes away from the engine package.
- Exit: `go test ./internal/d1/...` green, `go vet` clean, and
  `grep -ri "estudiante\|asistencia\|criterio\|indicador" internal/d1` returns
  nothing outside fixtures. Dev-only rule of AGENTS.md (D1 quota) respected:
  all Phase 1 testing is local/sqlite in-memory.

### Phase 2 — Worker template ✅ DONE 2026-11-01 (paridad + live swap)
- Split `src/index.ts` into `engine` (manifest-driven `TABLES`/`BUSINESS_KEY`/
  canonicalization) + optional modules (`hub`, `releases`, `auth`,
  `provision`), enabled by bindings present in `wrangler.toml`.
- The build injects the project's `sync.schema.json`.
- **Non-negotiable:** the rebuilt worker must pass the Phase 0 fixtures before
  it replaces the live `schooltracker-go-wails-v3` deployment — installed apps
  keep talking the same protocol.
- ✅ Manifest export (`go/syncengine/manifest.go`): the Go registry projects
  `conflict` / `set_exclude_id` / `server_assigns_id` / `computed[].canonize`
  / canonical tombstone pk into `sync.schema.json` (22 tables, generated by
  `example/school/cmd/gen-manifest`). One new registry field
  (`ServerAssignsID`, validated to require a business key).
- ✅ Template modules in the kit: `worker/template/src/{index,engine,hub,
  releases,auth,provision,types}.ts`; `scripts/build-instance.mjs` assembles
  `worker/instances/school-tracker/` (instance glue: `instance.ts` legacy
  migrations, `sync.config.json`, own `wrangler.toml` — worker name
  `schooltracker-sync-kit`, never the live one). `npx tsc --noEmit` green.
- ✅ Parity (2c): fresh capture of the full 14-exchange session against the
  template worker under `wrangler dev --local` matches the golden fixture —
  requests byte-exact after clock/array-order normalization, responses
  deep-equal after normalizing timestamps, server-assigned rowids and `/ids`
  counter history. Found and fixed one real bug: `set_exclude_id` for
  business-key-PK tables (instrumento_plantilla) — the old rule let
  `id = excluded.id (NULL)` re-assign the rowid on every push. Tooling:
  kit `scripts/parity-check.mjs`; capture evidence in the kit at
  `worker/instances/school-tracker/parity/capture-2026-11-01.json`. The app's
  golden `cloudflare-sync/fixtures/wire-session.json` is untouched (restored
  from backup) and `go test ./internal/wiretest ./internal/d1/...` replays it.
- ✅ Live swap DONE 2026-11-01: the template is deployed as
  `schooltracker-go-wails-v3` (same name → same URL, same secrets, same
  bindings; DO migration tag reused so SyncHub is not re-created). Rollback:
  previous version `69718414-ffbc-4822-929d-91a384dd25b9` (Cloudflare
  versioning) or redeploy this repo's `cloudflare-sync` (source untouched).
  Live read-only smoke passed: /ping, /hello (real key), /release.json
  (0.1.1 feed), /conectar 302 → `schooltracker://`, /stats (9787 rows,
  22 tables), /pull (0 rows for a future `since`), 404 shape, auth validation
  errors. `/usage` fails exactly like before — the USERS KV has never held a
  `d1-usage-*` cache entry, so the old worker's Analytics call failed too
  (CF_API_TOKEN lacks Account Analytics read); NOT a regression.
- Original `cloudflare-sync/` stays in the repo as the reference/fallback
  implementation until a few real app syncs confirm the template in the wild.

### Phase 3 — Extract to the `sync-kit` repo ✅ DONE 2026-11-01
- Kit location (decided 2026-10-31): `D:\Mis Proyectos\Core Station\Cloudflare D1`.
- ✅ Engine moved: `go/syncengine/{client,registry,collect,sync}.go`
  (`package syncengine`, module `synckit/syncengine`) + the example manifest
  `go/syncengine/example/school` (School Tracker's 22 specs + `SchemaSQL` DDL
  + ported contract tests). Kit tests green standalone.
- ✅ School Tracker now consumes the kit: `internal/d1/{client,collect,
  registry,sync}.go` deleted, every importer uses `d1 "synckit/syncengine"`,
  `go.mod` has `require`+`replace` (quoted — the path contains spaces:
  `replace synckit/syncengine => "../../Core Station/Cloudflare D1/go/syncengine"`).
  `internal/d1/` keeps only `deletion_test.go` (app triggers ↔ kit engine).
  Exit check green: `go build . ./internal/...`, `go vet ./...`,
  `go test ./internal/...` (api, d1, db, syncschema, wiretest replay).
- TODO: nothing pending. Delivered:
  - `protocol/fixtures/wire-session.json` (copy of the Phase 0 capture),
  - `docs/protocol.md` (endpoints, payload shapes, two-cursor model, retry
    brake, canonical identity — derived from the fixtures + engine code),
  - `protocol/schema.spec.md` (manifest format + minimum local schema
    contract + JSON projection for the Phase 2 worker template),
  - `scripts/provision.mjs` / `scripts/generate-key.mjs` (de-branded port of
    `d1-provision.mjs` / `generate-key.mjs`, parameterized by
    `sync-project.json`: key prefix, KV bindings, schema files, tenants;
    shell-interpolated values allowlist-guarded),
  - kit `README.md` (layout, Go usage via `replace`, provisioning, how to
    test a new client against the fixtures).
- `go/syncengine` as a versioned Go module; School Tracker depends on it and
  keeps only the Wails glue (`internal/api/d1.go`, events, `d1_config`
  surface).
- Publish `docs/protocol.md` (endpoints, `{rows, deleted, serverTime}` shapes,
  two-clock cursors, retry brake) — everything a new client needs.
- Port `d1-provision.mjs` / `generate-key.mjs` to `scripts/` parameterized by
  project name + manifest.

### Phase 4 — Dart/Flutter client
- `dart/sync_client`: `HttpSyncClient` (POST + `X-School-Key`), collect over
  `sqflite`/`drift` reading the same manifest, `syncAll()` with retry brake
  and anti-reloop, WebSocket via `web_socket_channel` against the existing
  `/ws`.
- Start only when a real Flutter project consumes it.

## Decisions and risks

1. **`nota` limitation** (composite PK of four ids, only the student has a
   business key) is carried into the kit as `validate-only` and documented.
   Fixing it needs a protocol redesign and would break installed apps — do it
   in a `version: 2` manifest someday, not now.
2. **Minimum local schema contract:** every synced table must carry
   `updated_at`, and deletions must be recordable per business key. The kit
   requires it; the manifest is validated against it at build time.
3. **Updater (`RELEASES` KV + `/release.json`)** ships as an optional kit
   module — trivially reusable, only artifact names change. Keep the raw-.exe
   rule and the 25 MB KV limit documented there.
4. **Cloud auth (Google/OTP/admin/`/nube/*`)** is the most brand-coupled part
   (Resend domain, `ALLOWED_EMAILS`). It stays an optional module, never in
   the engine.
5. **Worker deployment**: per project (decided 2026-10-31). CI for the kit
   should build "template + manifest → worker" so each app's release pipeline
   only supplies its own manifest and wrangler names.
6. Frontend pieces (`d1SyncService.ts`, `ModalNubeD1.svelte`) remain
   app-side; they are Wails/UI glue, not protocol. A Flutter app replaces
   them with the Dart client + its own UI.

## Verification per phase

```bash
go build ./... && go vet ./...
go test ./internal/d1/...                       # phases 1–3 oracle
cd cloudflare-sync && npx wrangler dev          # phase 2, replay fixtures
cd frontend && npx svelte-check --tsconfig ./tsconfig.json   # after glue moves
```
