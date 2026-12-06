package repos_test

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestAuthAndProjectRepoGuards(t *testing.T) {
	db := testdb.Open(t, 0)

	// Stale password hash race guard: concurrent password rotation blocks late session insert.
	authRepo := &repos.AuthRepo{DB: db}
	oldHash, newHash := "scrypt$oldsalt$oldhash", "scrypt$newsalt$newhash"
	user, err := authRepo.CreateUser("race@example.invalid", "Race", oldHash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	nowMs := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	sess := func(tok string) models.Session {
		return models.Session{TokenHash: tok, UserID: user.ID, CreatedAt: nowMs, LastSeenAt: nowMs, ExpiresAt: nowMs + int64(30*24*time.Hour/time.Millisecond)}
	}
	if ok, err := authRepo.CreateSessionIfPasswordHashMatches(sess("tok-init"), oldHash); err != nil || !ok {
		t.Fatalf("initial session: ok=%v err=%v", ok, err)
	}
	if ok, err := authRepo.ChangePasswordAndRotateSession(user.ID, oldHash, newHash, "tok-init", nowMs, sess("tok-rot")); err != nil || !ok {
		t.Fatalf("rotate session: ok=%v err=%v", ok, err)
	}
	if ok, err := authRepo.CreateSessionIfPasswordHashMatches(sess("tok-stale"), oldHash); err != nil || ok {
		t.Fatalf("stale session: ok=%v err=%v, want false/nil", ok, err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM session WHERE user_id = ?", user.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("session count = %d (err=%v), want 1", count, err)
	}

	// Missing project returns sql.ErrNoRows cleanly.
	projRepo := &repos.ProjectRepo{DB: db}
	if _, err := projRepo.FindOne(999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("FindOne(999) = %v, want sql.ErrNoRows", err)
	}
}

// Migration 00012 must repair rows written while 00009+00010 corrupted project.archived/icon,
// restore proper defaults on new rows, and enforce archived CHECK(archived IN (0, 1)).
func TestRepairMigrationFixesCorruptedProjectRows(t *testing.T) {
	// Running 00009 and 00010 on one connection reproduces the corruption.
	db := testdb.Open(t, 11)

	res, err := db.Exec("INSERT INTO workflow (name) VALUES ('WF');")
	if err != nil {
		t.Fatalf("insert workflow: %v", err)
	}
	wfID, _ := res.LastInsertId()
	res, err = db.Exec("INSERT INTO project_folder (name) VALUES ('Folder');")
	if err != nil {
		t.Fatalf("insert folder: %v", err)
	}
	folderID, _ := res.LastInsertId()

	repo := &repos.ProjectRepo{DB: db}
	id, err := repo.CreateProject(int(wfID), int(folderID))
	if err != nil {
		t.Fatalf("CreateProject pre-repair: %v", err)
	}
	var archived sql.NullInt64
	var icon string
	if err := db.QueryRow("SELECT archived, icon FROM project WHERE id = ?;", id).Scan(&archived, &icon); err != nil {
		t.Fatalf("read corrupted row: %v", err)
	}
	if archived.Valid || icon != "0" {
		t.Fatalf("expected v11 corruption precondition (archived=NULL icon=\"0\"), got archived=%v icon=%q", archived, icon)
	}

	if err := goose.Up(db, "sql"); err != nil {
		t.Fatalf("goose up to 12: %v", err)
	}
	if p, err := repo.FindOne(int(id)); err != nil || p.Archived || p.Icon != "folder" {
		t.Fatalf("repaired row: project=%+v err=%v", p, err)
	}

	// New rows get proper defaults and archived CHECK rejects invalid values.
	id2, err := repo.CreateProject(int(wfID), int(folderID))
	if err != nil {
		t.Fatalf("CreateProject post-repair: %v", err)
	}
	if p, err := repo.FindOne(int(id2)); err != nil || p.Archived || p.Icon != "folder" {
		t.Fatalf("new row post-repair: project=%+v err=%v", p, err)
	}
	if _, err := db.Exec("UPDATE project SET archived = 2 WHERE id = ?;", id2); err == nil {
		t.Fatal("expected CHECK constraint to reject archived=2")
	}
}
