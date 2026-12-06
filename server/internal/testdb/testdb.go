package testdb

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	_ "modernc.org/sqlite"
)

// Open creates a fresh temporary SQLite DB with foreign keys enabled, a single
// pooled connection, and goose migrations applied (all when upTo == 0, else upTo).
func Open(t *testing.T, upTo int64) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if upTo > 0 {
		if err := goose.UpTo(db, "sql", upTo); err != nil {
			t.Fatalf("goose up to %d: %v", upTo, err)
		}
	} else if err := goose.Up(db, "sql"); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	return db
}
