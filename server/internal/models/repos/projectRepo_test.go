package repos_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	_ "modernc.org/sqlite"
)

// seedWorkflowAndFolder returns ids a project can reference.
func seedWorkflowAndFolder(t *testing.T, db *sql.DB) (workflowID, folderID int) {
	t.Helper()
	res, err := db.Exec("INSERT INTO workflow (name) VALUES ('Test workflow');")
	if err != nil {
		t.Fatalf("insert workflow: %v", err)
	}
	wf, _ := res.LastInsertId()
	res, err = db.Exec("INSERT INTO project_folder (name) VALUES ('Test folder');")
	if err != nil {
		t.Fatalf("insert folder: %v", err)
	}
	folder, _ := res.LastInsertId()
	return int(wf), int(folder)
}

// A fresh DB (all migrations in one run) must yield a working project table:
// new projects default to archived=0 / icon='folder' and can be read back.
func TestFreshDBCreatesReadableProjects(t *testing.T) {
	db := openTestRepoDB(t)
	repo := &repos.ProjectRepo{DB: db}
	workflowID, folderID := seedWorkflowAndFolder(t, db)

	id, err := repo.CreateProject(workflowID, folderID)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	project, err := repo.FindOne(int(id))
	if err != nil {
		t.Fatalf("FindOne: %v", err)
	}
	if project.Archived {
		t.Fatalf("new project is archived")
	}
	if project.Icon != "folder" {
		t.Fatalf("icon = %q, want default \"folder\"", project.Icon)
	}

	var schema string
	if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'project';").Scan(&schema); err != nil {
		t.Fatalf("read schema: %v", err)
	}
	if !strings.Contains(schema, "archived INTEGER NOT NULL DEFAULT 0 CHECK(archived IN (0, 1))") {
		t.Fatalf("project.archived definition is corrupted:\n%s", schema)
	}
}

// 00012 must repair rows written while the definition was corrupted.
func TestRepairMigrationFixesCorruptedProjectRows(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "corrupted.db")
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
	// Running 00009 and 00010 on one connection reproduces the corruption.
	if err := goose.UpTo(db, "sql", 11); err != nil {
		t.Fatalf("goose up to 11: %v", err)
	}
	workflowID, folderID := seedWorkflowAndFolder(t, db)
	repo := &repos.ProjectRepo{DB: db}
	id, err := repo.CreateProject(workflowID, folderID)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	var archived sql.NullInt64
	var icon string
	if err := db.QueryRow("SELECT archived, icon FROM project WHERE id = ?;", id).Scan(&archived, &icon); err != nil {
		t.Fatalf("read row: %v", err)
	}
	if archived.Valid || icon != "0" {
		t.Skipf("corruption not reproduced (archived=%v icon=%q); repair path untested", archived, icon)
	}

	if err := goose.Up(db, "sql"); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	project, err := repo.FindOne(int(id))
	if err != nil {
		t.Fatalf("FindOne after repair: %v", err)
	}
	if project.Archived || project.Icon != "folder" {
		t.Fatalf("after repair: archived=%v icon=%q, want false/\"folder\"", project.Archived, project.Icon)
	}

	// New rows get proper defaults again.
	id2, err := repo.CreateProject(workflowID, folderID)
	if err != nil {
		t.Fatalf("CreateProject after repair: %v", err)
	}
	if err := db.QueryRow("SELECT archived, icon FROM project WHERE id = ?;", id2).Scan(&archived, &icon); err != nil {
		t.Fatalf("read new row: %v", err)
	}
	if !archived.Valid || archived.Int64 != 0 || icon != "folder" {
		t.Fatalf("new row after repair: archived=%v icon=%q", archived, icon)
	}
}

// A missing project must be a clean sql.ErrNoRows (→ 404), and must not leak
// the pool's single connection: the follow-up query would otherwise hang.
func TestFindOneMissingProjectDoesNotLeakConnection(t *testing.T) {
	db := openTestRepoDB(t)
	repo := &repos.ProjectRepo{DB: db}

	if _, err := repo.FindOne(999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("FindOne(999) err = %v, want sql.ErrNoRows", err)
	}
	if _, err := repo.All(nil); err != nil {
		t.Fatalf("All after missing FindOne: %v", err)
	}
}
