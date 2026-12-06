# Aycorn Backend — Agent Instructions

Loaded when working in `server/`. Read alongside the root [`CLAUDE.md`](../CLAUDE.md) (cross-cutting rules, the Bulk Actions contract).

---

## Running & Reseeding the App

There is **no live-reload** (no `air`, no watcher). The server is run as a plain:

```
cd server && go run ./cmd/web
```

Implications an agent must account for:

- **Backend changes do not take effect until the server is restarted.** After editing any Go file, the running process is still the old binary. If you (or the user) have a server running, it must be manually killed and re-run. Verifying a new endpoint against a still-running old process returns `404`/`405` — that's a stale binary, not a routing bug.
- **`:8000` gets held by stale processes.** A previous `go run` leaves a `cmd/web`-built binary bound to `:8000`; a fresh run then fails to bind but the old one keeps serving old code (and possibly an old `app.db`). When something behaves like old code, check `lsof -nP -i :8000` before debugging further.
- **`app.db` is not committed to git.** The server auto-creates and migrates it via goose on startup. Its path is controlled by `$AYCORN_DB`; if unset, the binary uses `<os.UserConfigDir()>/aycorn/app.db` (e.g. `~/Library/Application Support/aycorn/app.db` on macOS). `make dev` sets `AYCORN_DB=./app.db` so the dev DB stays at `server/app.db` and never touches an installed binary's DB. To reset the dev DB to a clean state:
  ```
  cd server
  rm -f app.db
  AYCORN_DB=./app.db go run ./cmd/web   # goose creates all tables automatically
  ```
  (or just `make dev`, which sets `AYCORN_DB` for you).
- **Schema changes go through migration files**, not `schema.sql` directly. See [`server/assets/queries/CLAUDE.md`](../assets/queries/CLAUDE.md) for the full migration workflow.
- **`placeholder.sql` is seed data** for development. After a DB reset, load it manually if needed:
  ```
  sqlite3 app.db < assets/queries/placeholder.sql
  ```
- **Backups & restore.** The binary snapshots the DB with SQLite `VACUUM INTO` (see [`cmd/web/backup.go`](cmd/web/backup.go)). Data/backup directories are created/hardened to `0700` and database/WAL/SHM/snapshot files to `0600`. On startup, `backupBeforeMigrate` snapshots the DB *before* `goose.Up` whenever the on-disk version is behind the embedded migrations — so an upgrade can never silently lose data; a snapshot failure aborts startup. Snapshots land in a `backups/` folder beside the DB (so `make dev` → `server/backups/`), rotated to the newest `AYCORN_BACKUP_KEEP` (default 10, `0` = keep all). Manual subcommands: `aycorn backup [dest]` and `aycorn restore <src>` (`restore` refuses restoring onto itself, integrity-checks the snapshot, snapshots the current DB first, stages into a `0600` temp file, clears all rows from `session` in the staged file before swap, removes stale `-wal`/`-shm` sidecars before atomic `rename`, and refuses if another process has the target DB open via `lsof` with a `pgrep -x aycorn` fallback). `make backup` / `make restore SRC=...` are dev-DB wrappers. `server/backups/` is gitignored.
- **Creating accounts (`add-user`).** Accounts are created interactively via `aycorn add-user` (`make add-user` for the dev DB). It prompts for email, name, and password twice with hidden terminal input (`golang.org/x/term`), rejects CLI flags/arguments (never accepts passwords via flags, args, or env vars), rejects duplicate emails, and enforces the password policy. On startup, if `user` is empty, the server logs a one-time hint to run `aycorn add-user`.

---

## Authentication & Security

- **Endpoints**: `POST /api/auth/login` (`{email, password}` → `{user}`; generic `401` `"Wrong email or password."` for both unknown email and wrong password; `429` with `Retry-After` when locked/rate-limited), `POST /api/auth/logout` (deletes session and clears cookie), `GET /api/auth/me` (`{user}` or `401`), `POST /api/auth/password` (`{current, next}` → `{ok: true}`; requires valid session + Origin check; wrong `current` returns `400` and counts toward the account's guessing lockout/failure delay; `next` must pass the password policy and differ from `current`; on success atomically updates the hash, revokes all of the user's sessions, Personal Access Tokens, and OAuth grants, and issues a fresh rotated session cookie for the requesting browser).
- **MCP Server & Auth (`/mcp`, `/oauth/*`, `/api/tokens`)**: Embedded stateless Streamable HTTP MCP server at `/mcp` (`internal/mcpserver/`, official `github.com/modelcontextprotocol/go-sdk/mcp`) accepting both Personal Access Tokens (`ayc_...`, managed via Settings UI `/api/tokens` and `aycorn token create|list|revoke`) and OAuth 2.1 Bearer access tokens (`ayc_oat_...`). OAuth 2.1 supports RFC 9728 protected resource discovery (`/.well-known/oauth-protected-resource`, `/.well-known/oauth-protected-resource/mcp`), RFC 8414 AS metadata (`/.well-known/oauth-authorization-server`), RFC 7591 Dynamic Client Registration (`POST /oauth/register`, public PKCE clients), consent flow (`GET/POST /api/oauth/authorize` backing the `/oauth/authorize` SPA screen with `X-Frame-Options: DENY` + `frame-ancestors 'none'`), PKCE `S256` token exchange & refresh rotation with reuse detection (`POST /oauth/token`), and RFC 7009 revocation (`POST /oauth/revoke`). Auth code replay revokes the code's token family (OAuth 2.1 §4.1.3). Only SHA-256 digests of PATs, auth codes, access tokens, and refresh tokens are stored. Configure `AYCORN_PUBLIC_URL` (recommended in production behind a reverse proxy/tunnel), `AYCORN_TRUSTED_PROXIES`, `AYCORN_TZ` (default IANA timezone for date-only planned dates), and `AYCORN_MCP_ALLOWED_ORIGINS` (optional extra browser origins allowed to call `/mcp`).
- **Sessions**: 32 random bytes (`crypto/rand`, base64url); only the SHA-256 hex digest is stored in `session`. Over HTTPS (`r.TLS != nil`, or `X-Forwarded-Proto: https` from a peer in `AYCORN_TRUSTED_PROXIES`), the cookie is issued as `__Host-aycorn_session` (`Secure`, `HttpOnly`, `SameSite=Lax`, `Path=/`, no `Domain`) and any legacy `aycorn_session` cookie is expired; on HTTPS requests only `__Host-aycorn_session` is accepted (blocking sibling-subdomain cookie shadowing). Over plain HTTP (localhost dev), `aycorn_session` is used (`Secure: false`). Cookies are set once at issuance (login, password change) with `Max-Age` equal to the 90-day absolute limit. Server enforces 30-day idle and 90-day absolute expiry independently of `expires_at`, sliding `last_seen_at`/`expires_at` in SQLite every 10 minutes without reissuing `Set-Cookie` on ordinary requests.
- **Middleware & HTTP hardening**: `routes()` wraps the mux in `app.withCommon(app.withCSRF(app.withAuth(withBodyLimit(mux))))`, and `http.Server` enforces `ReadHeaderTimeout: 10s`, `ReadTimeout: 30s`, `WriteTimeout: 60s`, `IdleTimeout: 120s`, and `MaxHeaderBytes: 1 MiB`.
  - `withCommon` logs only `r.Method` and `r.URL.Path` (never query strings) and sets security headers (`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`, `Permissions-Policy`, `Content-Security-Policy`, `Strict-Transport-Security` over HTTPS, and `Cache-Control: no-store` on `/api/*`).
  - `withCSRF` rejects mutating `/api/*` requests with `Sec-Fetch-Site: cross-site` or a mismatched `Origin` header with `403` JSON (no custom CSRF header is required).
  - `withAuth` gates every `/api/*` route except `POST /api/auth/login` (and `OPTIONS`), returning `401` JSON without a valid session while leaving static SPA routes unauthenticated.
  - `withBodyLimit` applies `http.MaxBytesReader` to `/api/*` (`1 MiB` default, `10 MiB` on `PUT /api/task/body/{taskId}`, `16 KiB` in auth handlers), returning `413` JSON on `*http.MaxBytesError`. Bulk and reorder service methods also enforce `services.MaxBulkItems` (`500` items max, returning `400`).
  - `respondErr` and `writeJSON` log full internal errors server-side and return generic `"Internal server error"` on `500` responses; JSON decode errors return `"Invalid request body"` (`400`) or `413` JSON.
- **Trusted reverse proxies (`AYCORN_TRUSTED_PROXIES`)**: Comma-separated IPs/CIDRs (e.g. `127.0.0.1/32,172.16.0.0/12,10.0.0.0/8`; preconfigured for loopback/private networks in `Dockerfile` for reverse-proxy container deployments). Only when `r.RemoteAddr` matches a trusted prefix does `app.clientIP` read `CF-Connecting-IP` (first) or the right-most untrusted hop in `X-Forwarded-For`, and only then does `app.isHTTPS` trust `X-Forwarded-Proto: https`; otherwise proxy headers are ignored.
- **Passwords & guessing protection** (`internal/models/services/passwordPolicy.go`, `authService.go`): scrypt (`N=16384, r=8, p=1, keyLen=64`, 16-byte random salt, `scrypt$<salt>$<hash>`); policy requires ≥ 10 chars, not common, not built from email/name, ≥ 4 distinct chars. Persisted in `login_attempt`: per-account (keyed by lowercased typed email so unknown accounts behave identically) 5 wrong / 15 min → 15-min lock, 20 wrong / 24 h → 24-h lock; per-IP 10 wrong / 15 min → 15-min block; 20 req/min/IP flood guard and max 4 concurrent password checks; 0.5–1 s delay on every failure; unknown emails run a full scrypt hash against a dummy hash. Successful login clears the account's failure counters.
- **Assignee suggestions (`GET /api/assignees`)**: Protected by `withAuth`. Returns `{"assignees": string[]}` — the case-insensitively deduplicated, sorted union of non-empty trimmed `user.name` values (`AuthRepo.ListUserNames`) and distinct non-empty `task.assignee` values (`TaskRepo.DistinctAssignees`), merged in `TaskService.ListAssignees` with the user's spelling winning on case collisions. `task.assignee` stays free text with no FK; `GET /api/tasks/facets` stays task-only for filters.

---

## Backend Architecture (Go)

Strict three-layer separation:

```
Handler → Service → Repository
```

- **Handlers** handle HTTP — parse requests, call services, write responses. No business logic, no SQL.
- **Services** contain all business logic. No SQL here.
- **Repositories** contain all SQL queries. No business logic here.

### Error handling & logging

- Check errors immediately and bubble them up the call stack. No silent failures.
- Log meaningful errors in the service/handler layer.
- Map known service errors to the right HTTP status in the handler (e.g. an invalid-stage-type error → `400`, not `500`). Reserve `500` for genuinely unexpected failures.

---

## Backend Gotcha: NULL text columns can't scan into `string`

Go's `database/sql` cannot scan a SQL `NULL` into a Go `string` — it errors at runtime (surfaces as a 500 with `converting NULL to string is unsupported`).

Nullable text columns (e.g. `description`) are therefore wrapped in `COALESCE(col, '')` **in the repository's column list**, not handled with `sql.NullString` in the model. Follow that convention for any new query over a nullable text column. Grep existing repos for `COALESCE(` for the pattern.

---

## Database (SQLite)

**Driver:** `modernc.org/sqlite` (registered as `"sqlite"`), a pure-Go transpilation of SQLite — not `mattn/go-sqlite3`. This is deliberate: it needs no C toolchain to build, on any OS. If you ever reach for `mattn/go-sqlite3`'s DSN pragma syntax (`?_foreign_keys=on`) out of habit, use modernc's instead: `?_pragma=foreign_keys(1)` (repeat `_pragma=` per pragma).

**Migrations:** `server/internal/migrations/sql/` — goose applies these on startup. See [`server/assets/queries/CLAUDE.md`](../assets/queries/CLAUDE.md) for how to add migrations.

`server/assets/queries/schema.sql` is a **human-readable reference only** — keep it in sync with migrations when you change the schema, but it is not loaded by the server.

Schema summary:

```sql
workflow  (id, name, description, timeCreated, timeModified)
stage     (id, workflow→workflow.id ON DELETE CASCADE, name, description,
           color, icon, position,
           type CHECK in ('open','todo','doing','done'),
           timeCreated, timeModified)
project   (id, name, pinned, workflow→workflow.id, timeCreated, timeModified)
checklist (id, project→project.id, name, timeCreated, timeModified, isDefault)
task      (id, checklist→checklist.id, stage→stage.id ON DELETE RESTRICT,
           type→task_type.id,
           name, body, timeCreated, timeModified,
           timePlannedStart, timePlannedEnd, timeCompleted, assignee,
           priority CHECK in ('Urgent','High','Medium','Low'))
task_type_category (id, name, isDefault, sortOrder, timeCreated, timeModified)
task_type (id, name, description, icon, color, isDefault,
           category→task_type_category.id ON DELETE RESTRICT,
           timeCreated, timeModified)
user      (id, email UNIQUE COLLATE NOCASE, name, password_hash, created_at)
session   (token_hash PRIMARY KEY, user_id→user.id ON DELETE CASCADE,
           created_at, last_seen_at, expires_at)
login_attempt (id, at, ip, account, user_id→user.id ON DELETE SET NULL,
               success, reason)
api_token (id, user_id→user.id ON DELETE CASCADE, name, token_prefix,
           token_hash UNIQUE, created_at, last_used_at, expires_at)
oauth_client (client_id PRIMARY KEY, client_name, redirect_uris,
              token_endpoint_auth_method, created_at, last_used_at)
oauth_auth_code (code_hash PRIMARY KEY, family_id, client_id→oauth_client,
                 user_id→user.id ON DELETE CASCADE, redirect_uri,
                 code_challenge, code_challenge_method, scope, resource,
                 created_at, expires_at, used_at)
oauth_token (id, family_id, client_id→oauth_client,
             user_id→user.id ON DELETE CASCADE, access_token_hash UNIQUE,
             refresh_token_hash UNIQUE, scope, resource, created_at,
             last_used_at, access_expires_at, refresh_expires_at,
             rotated_at, revoked_at)
```

Hierarchy & relationships:
- `workflow → stage` (a workflow owns an ordered list of stages; deleting a workflow cascades to its stages).
- `project → checklist → task`. Tasks belong to a **checklist**, not directly to a project.
- A `project` references one `workflow`. A `task` references one `stage` — that's the task's status. There is no `status` column.
- Every `task_type` is usable on every task in every project — there is no per-project enablement. `project_task_type` is a **deprecated** leftover of that removed feature: no code reads or writes it, and a future migration will drop it. Don't wire anything new to it.

Trigger-enforced invariants (don't reimplement these in app code — rely on them and flag when a change conflicts):
- `timeModified` auto-bumps on every update, and cascades up the chain: `stage → workflow`, `task → checklist → project`, `checklist → project`.
- **Exactly one `open` stage per workflow** — partial unique index `oneOpenStagePerWorkflow`. (This is why bulk stage type/delete exclude `open` via `type <> 'open'`.)
- **One default checklist per project** — trigger-enforced on insert and update.
- `timePlannedEnd` must be set with, and on/after, `timePlannedStart` — trigger raises on violation.
- A task's `timeCompleted` is auto-set when its stage becomes `done` and auto-cleared when it leaves a `done` stage. When seeding a `done`-stage task with an explicit historical `timeCompleted`, that value is preserved (the trigger only fires when `timeCompleted` is NULL on insert).
- `task.stage` FK is `ON DELETE RESTRICT` — a stage with tasks pointing at it cannot be deleted.

Migration notes:
- `body` is a JSON array (Plate.js document format).
- Workflows/stages are fully implemented (custom workflows no longer need a migration). Task types are a first-class table since migration 00003, so `task.type` is an FK, not a `CHECK`. The remaining hardcoded `CHECK` constraints are **`task.priority`** and **`stage.type`** — changing those allowed values still requires a **schema migration**. Flag this whenever a feature touches them.
