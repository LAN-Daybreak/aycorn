-- +goose Up
-- Repair the `project` table definition corrupted by 00009 + 00010.
--
-- 00009 rewrites project's stored CREATE TABLE text via writable_schema, which
-- lengthens it by 44 characters (two DEFAULT CURRENT_TIMESTAMP → strftime(...)).
-- The connection that ran it keeps its cached copy of the table, including the
-- byte offset where ALTER TABLE ADD COLUMN appends new columns. When 00010 runs
-- on that same connection (every fresh DB, and any upgrade that applies both
-- in one startup), its ADD COLUMN lands 44 characters early — exactly inside
-- 00008's `archived INTEGER NOT NULL DEFAULT 0 CHECK(archived IN (0, 1))`:
--
--   archived INTEGER , icon  TEXT NOT NULL DEFAULT 'folder'NOT NULL DEFAULT 0 CHECK(archived IN (0, 1)), color ...
--
-- So `archived` lost NOT NULL/DEFAULT (new projects get NULL, which fails to
-- scan into a Go bool → 500), and `icon` gained a trailing DEFAULT 0 (new
-- projects get icon '0').
--
-- DBs where 00009 and 00010 ran in separate startups are not corrupted; every
-- statement below is a no-op for them.

-- 1. Repair rows written under the corrupted definition.
UPDATE project SET archived = 0 WHERE archived IS NULL;
UPDATE project SET icon = 'folder' WHERE icon = '0';

-- 2. Restore the intended column definitions. Same pieces, reordered, so the
--    text length is unchanged and cached ADD COLUMN offsets stay valid.
PRAGMA writable_schema = ON;
UPDATE sqlite_master
   SET sql = replace(
       sql,
       'archived INTEGER , icon  TEXT NOT NULL DEFAULT ''folder''NOT NULL DEFAULT 0 CHECK(archived IN (0, 1)), color',
       'archived INTEGER NOT NULL DEFAULT 0 CHECK(archived IN (0, 1)), icon  TEXT NOT NULL DEFAULT ''folder'', color'
   )
 WHERE type = 'table' AND name = 'project';
-- RESET (not OFF) also reloads THIS connection's cached schema. The CREATE/DROP
-- cookie bump used by 00006/00009 only refreshes other connections, and the
-- server's pool has exactly one (SetMaxOpenConns(1)) — so without RESET the
-- running server would keep inserting with the stale, corrupted defaults.
PRAGMA writable_schema = RESET;

-- 3. Bump the schema cookie so any other pooled connection reloads too.
CREATE TABLE __schema_reload (x);
DROP TABLE __schema_reload;

-- +goose Down
-- Intentionally a no-op: restoring the corrupted definition would reintroduce
-- the bug, and the repaired rows are valid under either definition.
SELECT 1;
