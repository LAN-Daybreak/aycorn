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
	sess := func(tok string) models.Session {
		return models.Session{
			TokenHash:  tok,
			UserID:     user.ID,
			CreatedAt:  nowMs,
			LastSeenAt: nowMs,
			ExpiresAt:  expiresAt,
		}
	}

	if created, err := repo.CreateSessionIfPasswordHashMatches(sess("tok-initial"), oldHash); err != nil || !created {
		t.Fatalf("initial session: created=%v err=%v", created, err)
	}
	if updated, err := repo.ChangePasswordAndRotateSession(user.ID, oldHash, newHash, "tok-initial", nowMs, sess("tok-rotated")); err != nil || !updated {
		t.Fatalf("ChangePasswordAndRotateSession: updated=%v err=%v", updated, err)
	}
	if created, err := repo.CreateSessionIfPasswordHashMatches(sess("tok-stale"), oldHash); err != nil || created {
		t.Fatalf("stale hash session: created=%v err=%v, want false/nil", created, err)
	}

	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM session WHERE user_id = ?", user.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("session count = %d (err=%v), want 1 (only rotated)", count, err)
	}
}
