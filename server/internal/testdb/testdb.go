package testdb

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	_ "modernc.org/sqlite"
)

// Open creates a temp SQLite DB with foreign keys, 1 pooled connection, and
// goose migrations applied (latest when upTo == 0, else upTo).
func Open(t *testing.T, upTo int64) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db")+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	NoErr(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	goose.SetBaseFS(migrations.Files)
	NoErr(t, goose.SetDialect("sqlite3"))
	if upTo > 0 {
		NoErr(t, goose.UpTo(db, "sql", upTo))
	} else {
		NoErr(t, goose.Up(db, "sql"))
	}
	return db
}

func NoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func MustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}
