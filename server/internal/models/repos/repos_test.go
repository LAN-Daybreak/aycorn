package repos_test

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
	sqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func TestRepos(t *testing.T) {
	// Running 00009 and 00010 on one connection reproduces the v11 project corruption.
	db := testdb.Open(t, 11)
	testdb.MustExec(t, db, "INSERT INTO workflow (id, name) VALUES (1, 'WF');")

	// Migration 00008 already seeds default project_folder id=1.
	projRepo := &repos.ProjectRepo{DB: db}
	id1, err := projRepo.CreateProject(1, 1)
	testdb.NoErr(t, err)
	var archived sql.NullInt64
	var icon string
	testdb.NoErr(t, db.QueryRow("SELECT archived, icon FROM project WHERE id = ?;", id1).Scan(&archived, &icon))
	if archived.Valid || icon != "0" {
		t.Fatalf("expected v11 corruption (archived=NULL icon=\"0\"), got archived=%v icon=%q", archived, icon)
	}

	// Migration 00012 repairs legacy rows, restores defaults, and enforces NOT NULL + CHECK.
	testdb.NoErr(t, goose.Up(db, "sql"))
	id2, err := projRepo.CreateProject(1, 1)
	testdb.NoErr(t, err)
	for _, id := range []int64{id1, id2} {
		if p, err := projRepo.FindOne(int(id)); err != nil || p.Archived || p.Icon != "folder" {
			t.Fatalf("project %d post-repair: %+v err=%v", id, p, err)
		}
	}
	wantSQLiteCode := func(query string, want int) {
		t.Helper()
		_, err := db.Exec(query, id2)
		var se *sqlite.Error
		if !errors.As(err, &se) || se.Code() != want {
			t.Fatalf("%s: got %v, want sqlite code %d", query, err, want)
		}
	}
	wantSQLiteCode("UPDATE project SET archived = NULL WHERE id = ?;", sqlite3.SQLITE_CONSTRAINT_NOTNULL)
	wantSQLiteCode("UPDATE project SET archived = 2 WHERE id = ?;", sqlite3.SQLITE_CONSTRAINT_CHECK)

	if _, err := projRepo.FindOne(999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("FindOne(999) = %v, want sql.ErrNoRows", err)
	}
	if all, err := projRepo.All(nil); err != nil || len(all) != 2 {
		t.Fatalf("All(nil) = %d (err=%v), want 2", len(all), err)
	}

	// AuthRepo stale-hash race guard: concurrent password rotation blocks late session insert.
	authRepo := &repos.AuthRepo{DB: db}
	oldHash, newHash := "scrypt$oldsalt$oldhash", "scrypt$newsalt$newhash"
	user, err := authRepo.CreateUser("race@example.invalid", "Race", oldHash)
	testdb.NoErr(t, err)
	sess := func(tok string) models.Session {
		return models.Session{TokenHash: tok, UserID: user.ID, CreatedAt: 1000, LastSeenAt: 1000, ExpiresAt: 2000}
	}
	if ok, err := authRepo.CreateSessionIfPasswordHashMatches(sess("tok-init"), oldHash); err != nil || !ok {
		t.Fatalf("initial session: ok=%v err=%v", ok, err)
	}
	if ok, err := authRepo.ChangePasswordAndRotateSession(user.ID, oldHash, newHash, "tok-init", 1000, sess("tok-rot")); err != nil || !ok {
		t.Fatalf("rotate session: ok=%v err=%v", ok, err)
	}
	if ok, err := authRepo.CreateSessionIfPasswordHashMatches(sess("tok-stale"), oldHash); err != nil || ok {
		t.Fatalf("stale session: ok=%v err=%v, want false/nil", ok, err)
	}
	var count int
	var soleTok string
	testdb.NoErr(t, db.QueryRow("SELECT COUNT(*), MIN(token_hash) FROM session WHERE user_id = ?", user.ID).Scan(&count, &soleTok))
	if count != 1 || soleTok != "tok-rot" {
		t.Fatalf("sessions = (%d, %q), want (1, tok-rot)", count, soleTok)
	}
}
