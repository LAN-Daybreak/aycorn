package repos_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	_ "modernc.org/sqlite"
)

func openTestRepoDB(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "repo-test.db")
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
	if err := goose.Up(db, "sql"); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	return db
}

func TestCreateSessionIfPasswordHashMatchesRejectsStaleHash(t *testing.T) {
	db := openTestRepoDB(t)
	repo := &repos.AuthRepo{DB: db}

	oldHash := "scrypt$oldsalt$oldhash"
	newHash := "scrypt$newsalt$newhash"
	user, err := repo.CreateUser("race@example.invalid", "Race", oldHash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	nowMs := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	expiresAt := nowMs + int64(30*24*time.Hour/time.Millisecond)

	// Creating a session with the current password hash succeeds.
	created, err := repo.CreateSessionIfPasswordHashMatches(models.Session{
		TokenHash:  "tok-initial",
		UserID:     user.ID,
		CreatedAt:  nowMs,
		LastSeenAt: nowMs,
		ExpiresAt:  expiresAt,
	}, oldHash)
	if err != nil {
		t.Fatalf("CreateSessionIfPasswordHashMatches current hash: %v", err)
	}
	if !created {
		t.Fatal("expected session creation to succeed with current password hash")
	}

	// Simulate a password change committing before a racing login inserts its session.
	updated, err := repo.ChangePasswordAndRotateSession(
		user.ID,
		oldHash,
		newHash,
		"tok-initial",
		nowMs,
		models.Session{
			TokenHash:  "tok-rotated",
			UserID:     user.ID,
			CreatedAt:  nowMs,
			LastSeenAt: nowMs,
			ExpiresAt:  expiresAt,
		},
	)
	if err != nil || !updated {
		t.Fatalf("ChangePasswordAndRotateSession: updated=%v err=%v", updated, err)
	}

	// Stale hash from the racing login must not create a session.
	created, err = repo.CreateSessionIfPasswordHashMatches(models.Session{
		TokenHash:  "tok-stale-login",
		UserID:     user.ID,
		CreatedAt:  nowMs,
		LastSeenAt: nowMs,
		ExpiresAt:  expiresAt,
	}, oldHash)
	if err != nil {
		t.Fatalf("CreateSessionIfPasswordHashMatches stale hash: %v", err)
	}
	if created {
		t.Fatal("expected session creation with stale password hash to fail")
	}

	// Confirm the stale session row was not inserted and only the rotated session exists.
	var staleCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM session WHERE token_hash = ?", "tok-stale-login").Scan(&staleCount); err != nil {
		t.Fatalf("count stale session: %v", err)
	}
	if staleCount != 0 {
		t.Fatalf("expected 0 stale sessions in DB, got %d", staleCount)
	}

	var totalCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM session WHERE user_id = ?", user.ID).Scan(&totalCount); err != nil {
		t.Fatalf("count user sessions: %v", err)
	}
	if totalCount != 1 {
		t.Fatalf("expected only the 1 rotated session in DB, got %d", totalCount)
	}
}
