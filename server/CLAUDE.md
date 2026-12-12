# Aycorn Backend — Agent Instructions

Backend-only rules. Commands, cross-layer API/bulk contracts, and UX invariants live in the root [`CLAUDE.md`](../CLAUDE.md). Paths below are relative to `server/`.

## Running

- No live-reload: Go edits need a restart. A `404`/`405` on a new route usually means a stale process — check `lsof -nP -i :8000` (or whichever port it logged) and kill it.
- The server binds `127.0.0.1` by default (`--host`/`AYCORN_HOST`); port precedence is `--port` > `AYCORN_PORT` > `PORT` > `8000`, then tries the next 9 ports. See `resolveHost`/`resolvePort` in `cmd/web/main.go`.
- DB path: `AYCORN_DB`, else `<os.UserConfigDir()>/aycorn/app.db`. `make` targets pin the dev DB to `server/app.db` (gitignored). Reset: delete it and restart — migrations recreate everything.
- Startup snapshots the DB before applying pending migrations (`backupBeforeMigrate`, `cmd/web/backup.go`, hardening data/backup dirs to `0700` and DB/WAL/SHM/snapshot files to `0600`); `aycorn backup` / `aycorn restore` (which clears `session` rows before atomic swap) are the manual subcommands.
- `aycorn add-user` (`make add-user` for dev) is the only way to create accounts. It is interactive by design — never add flag/arg/env password input.

## Layering

`Handler → Service → Repository`, strictly. `newApp(db)` (`cmd/web/main.go`) is the single wiring point for repos and services (reuse it in tests, e.g. `cmd/web/auth_test.go`).

| Layer | Owns | Never |
|---|---|---|
| Handler (`cmd/web/`) | Parse path/query/body, call one service method, map errors, write JSON | SQL, business rules, calling repos directly |
| Service (`internal/models/services/`) | Validation, business rules, orchestration, transaction boundaries | SQL strings, HTTP types |
| Repo (`internal/models/repos/`) | SQL, scanning, `*sql.Tx` work | Business rules |

- Ordered, default-protected grouping tables (`project_folder`, `task_type_category`) share `models.OrderedGroup`, `repos.OrderedGroupRepo`, `services.OrderedGroupService`, and `registerOrderedGroupRoutes` (`cmd/web/orderedGroupHandler.go`).
- Don't add pass-through service methods that only wrap and rename repo errors; return the repo error.
- A multi-write operation that must be all-or-nothing runs in **one transaction inside one repo method** via `withTx` (`repos/helpers.go`; run every query on `tx`, never `repo.DB`, or SQLite's single-connection pool deadlocks). References: `WorkflowRepo.CreateWithStages`, `OrderedGroupRepo.DeleteAndReassign`, `AuthRepo.ChangePasswordAndRotateSession` (which re-checks state inside the tx). Don't sequence separate repo calls from a service and hope.
- Set-based SQL only: no per-row query loops for lists or bulk actions. Reuse `repos/helpers.go` (`queryRows`, `queryOne`, `queryScalars`, `execAffected`/`execModified`/`execMustAffect`/`execInsertID`, `intIdPlaceholders`, `appendInClause`, `updateManyFields`, `deleteManyByID`, `deleteManyWithTaskReassign`, `reorderSortOrder`).
- Read-then-write is a race on shared rows: compute `MAX(sortOrder)+1` inside the `INSERT`, and `UPDATE` only the changed columns rather than rewriting the full row.
- Dynamic `SET` clauses filter through a whitelist map (`filterWhitelisted` in `services/util.go` + `updateManyFields` in `repos/helpers.go`, guarded by `mustIdent`) — never accept raw column names from callers.

## HTTP standards (new and edited handlers)

- Reuse `cmd/web/http.go`: `respondOK`, `respondStatus`, `writeJSON`, `respondErr`, `respondDecodeErr`, `httpStatusForError`, `pathInt`, `decodeJSON`, `decodeOptionalJSON`, `parseIntMap`, `bulkChangesBody`. Add new sentinel errors to `httpStatusForError`; don't write per-handler `errors.Is` ladders. `respondErr` and `writeJSON` log full errors server-side and return generic `"Internal server error"` on `500`s; `withBodyLimit` enforces `1 MiB` default (`10 MiB` on `PUT /api/task/body/{taskId}`, `16 KiB` in auth handlers → `413` JSON) and `runBulk` enforces `services.MaxBulkItems` (`500`).
- Bad path/query/body → `400`. Query ints: `optionalIntParam` (strict, `cmd/web/taskHandler.go`) for single values; `getQuerySliceInt` (lenient, `cmd/web/http.go`) for lists. Reuse `parseTaskFilters` for task filters.
- Decode into a request DTO with only the writable fields; take the entity ID from the path, never the body.
- Validate enums (e.g. relationship direction) in the service, not only the handler.
- Current user: `userFromContext` (`cmd/web/authMiddleware.go`).
- Thin-handler template: `cmd/web/orderedGroupHandler.go`.
- **Preserve existing contracts on targeted edits.** Plain-text error bodies, bool success responses (`true`/`false` with `200`), the reorder endpoints' `true`, and the auth handlers' JSON errors are wire contracts the client relies on. Change them only deliberately in both layers.

## Data conventions

- Timestamps: format/parse through `internal/timefmt` (`Format`, `Normalize`) — UTC RFC3339, second precision, so SQLite string comparison sorts chronologically. Auth columns are Unix milliseconds by design.
- Initialize slice fields so empty collections encode as `[]`, not `null` (`queryRows` in `repos/helpers.go` guarantees this for list queries).
- Reuse `dedupeInts`, `runBulk`, `filterWhitelisted`, and `isPermutation` (`services/util.go`), `models.IsValidStageColor` (`internal/models/stagecolor.go`), and `models.BulkResult`.
- Unique-conflict detection: use `ON CONFLICT` + rows affected or typed driver errors, not `strings.Contains(err.Error(), ...)`.

## SQLite gotchas

- Driver is `modernc.org/sqlite` (pure Go, registered as `"sqlite"`). Pragmas use `?_pragma=foreign_keys(1)` syntax, not `mattn`'s `?_foreign_keys=on`.
- The pool has **one connection** (`SetMaxOpenConns(1)`). Prefer `queryRows`/`queryOne`/`queryScalars` (`repos/helpers.go`), which handle `defer rows.Close()` and `rows.Err()`; if querying directly, close a cursor before issuing another query — an open cursor blocks the next query forever.
- `NULL` can't scan into `string`: wrap nullable text in `COALESCE(col, '')` in the repo's column list. Share one column list + scanner per entity (reference: `taskTypeColumns` / `scanTaskType` in `repos/taskTypeRepo.go`). Use `queryOne` / `QueryRow` for single-row reads.

## Schema invariants

Read the schema in [`assets/queries/schema.sql`](assets/queries/schema.sql). Enforced by the DB — rely on them, don't reimplement, and flag conflicts:

- `timeModified` triggers bump the row and cascade to parents (`stage → workflow`, `task → checklist → project`, `checklist → project`). A `project` row itself bumps only on `name`/`workflow` changes (not folder/archive/icon).
- `oneOpenStagePerWorkflow` allows **at most** one `open` stage; services ensure one exists (`ErrNoOpenStage`). Bulk stage ops exclude `open` server-side.
- Setting a checklist default demotes the project's other defaults (zero defaults is possible).
- `timePlannedEnd` requires `timePlannedStart` and must be on/after it; a start alone is valid.
- `timeCompleted` auto-sets on entering a `done` stage (unless already set) and clears on leaving.
- `task.stage` is `ON DELETE RESTRICT`. `task.type` is an FK to `task_type`, so new task types need no migration.
- `CHECK` constraints on `task.priority` and `stage.type` need a migration to change.
- `project_task_type` is deprecated and unused; don't wire anything to it. Task types are global.

## Migrations

Goose runs embedded migrations from `internal/migrations/sql/` on every startup; fresh DBs are built from them too.

- Add the next numbered file (`NNNNN_description.sql`) with `-- +goose Up` / `-- +goose Down`. Never edit, rename, or delete an applied migration.
- Wrap any statement containing internal `;` (trigger bodies) in `-- +goose StatementBegin` / `-- +goose StatementEnd`.
- Changing a `CHECK` or column definition means a table rebuild: create the new table, copy data with explicit column lists, drop the old, rename, then recreate **every** index and trigger on it. Check FKs pointing at the table. Never use `PRAGMA writable_schema` (it corrupted the schema in `00009`, repaired by `00012`).
- **Data preservation & upgrade validation (mandatory):** All database updates must preserve existing data in every deployed instance — never `DROP`, `DELETE`, `TRUNCATE`, or recreate tables in a way that wipes or silently resets live rows, and prefer additive changes (`ALTER TABLE ... ADD COLUMN ... DEFAULT ...`) whenever possible. Every new migration **must** be validated with:
  1. An automated upgrade test using `testdb.Open(t, prevVersion)` → insert representative pre-existing rows across affected and related tables → run `goose.Up(db, "sql")` → assert `PRAGMA foreign_key_check` is empty and every pre-existing row/value remains intact (reference: `TestMigration00020PreservesExistingData` in `cmd/web/theme_test.go`).
  2. Verification on both a fresh DB and a copied snapshot of a populated database (data, FKs, indexes, triggers) — never test migrations against a live production DB file in place.
- Then update `assets/queries/schema.sql` (read-only reference, not loaded by the server) and `assets/queries/placeholder.sql` (dev seed) to match.

## Authentication & MCP

Middleware chain: `app.withCommon(app.withCSRF(app.withAuth(withBodyLimit(mux))))` in `cmd/web/routes.go`; implementation in `cmd/web/authMiddleware.go`, `cmd/web/authHandler.go`, `services/authService.go`, `services/passwordPolicy.go`. `withCommon` logs path-only and sets security headers (CSP, HSTS over HTTPS, `Cache-Control: no-store` on `/api/*`); `withCSRF` rejects `Sec-Fetch-Site: cross-site` or mismatched `Origin`. Constants (lockout windows, session lifetimes, scrypt params, server timeouts) live in that code — don't restate them.

- Sessions store only the SHA-256 of the token; over HTTPS (`r.TLS != nil` or `X-Forwarded-Proto: https` from `AYCORN_TRUSTED_PROXIES`), `__Host-aycorn_session` is issued and required (`aycorn_session` on plain HTTP). The cookie is set only at issuance (login, password change), never on ordinary requests.
- `AYCORN_TRUSTED_PROXIES` gates `app.clientIP` (`CF-Connecting-IP` / right-most untrusted `X-Forwarded-For`) and `app.isHTTPS`; proxy headers are ignored when unset or from untrusted peers.
- Login failures are deliberately indistinguishable (same message, timing, and scrypt cost for unknown emails). Preserve that.
- Password change revokes all of the user's sessions, Personal Access Tokens, and OAuth grants, and issues a fresh session in one transaction.
- **MCP & OAuth 2.1**: Embedded stateless Streamable HTTP MCP server at `/mcp` (`internal/mcpserver/`, `cmd/web/mcpHandler.go`, `oauthHandler.go`, `tokenHandler.go`, `tokenCLI.go`) accepting PATs (`ayc_...`, `/api/tokens`, `aycorn token`) and OAuth 2.1 PKCE `S256` tokens (`ayc_oat_...`, `/.well-known/*`, `/oauth/register|token|revoke`, `/api/oauth/authorize`). Only SHA-256 credential digests are stored; auth-code replay revokes the token family. Env vars: `AYCORN_PUBLIC_URL`, `AYCORN_TRUSTED_PROXIES`, `AYCORN_TZ`, `AYCORN_MCP_ALLOWED_ORIGINS`.
- `GET /api/assignees` merges user names with distinct task assignees (`TaskService.ListAssignees`); `GET /api/tasks/facets` stays task-only. Assignee names (`task_assignee.name`) are free text, no FK to `user`.

## Do not copy

- Per-row fan-out in `services/workflowService.go` (list, bulk delete).
- Error-string matching in `services/authService.go` / `services/taskRelationshipService.go`.
- Full-model decoding / body-ID trust in `cmd/web/projectHandler.go`, `cmd/web/taskHandler.go`, `cmd/web/checklistHandler.go`.
- Non-transactional multi-writes in `services/projectService.go` (`CreateProject`, `DuplicateProjectConfig`); read-then-write sort order in `services/orderedGroupService.go` (`Create`).
