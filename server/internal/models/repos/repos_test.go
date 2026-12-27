package repos_test

import (
	"database/sql"
	"errors"
	"slices"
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

// All must return pinned projects first (in their manual pin order), followed
// by unpinned projects ordered most recently modified first.
func TestAllOrdersPinnedProjectsFirst(t *testing.T) {
	db := testdb.Open(t, 0)
	repo := &repos.ProjectRepo{DB: db}
	testdb.MustExec(t, db, "INSERT INTO workflow (id, name) VALUES (1, 'Test workflow');")

	create := func(name, modifiedAt string) int {
		t.Helper()
		id, err := repo.CreateProject(1, 1)
		testdb.NoErr(t, err)
		testdb.MustExec(t, db, "UPDATE project SET name = ?, timeModified = ? WHERE id = ?;", name, modifiedAt, id)
		return int(id)
	}

	oldestPinned := create("Oldest Pinned", "2026-01-01 00:00:00")
	newerUnpinned := create("Newer Unpinned", "2026-04-01 00:00:00")
	olderUnpinned := create("Older Unpinned", "2026-02-01 00:00:00")
	secondPinned := create("Second Pinned", "2026-03-01 00:00:00")

	_, err := repo.UpdateManyPinned([]int{secondPinned, oldestPinned}, true)
	testdb.NoErr(t, err)

	openOnly := false
	got, err := repo.All(&openOnly)
	testdb.NoErr(t, err)

	wantOrder := []int{secondPinned, oldestPinned, newerUnpinned, olderUnpinned}
	if len(got) != len(wantOrder) {
		t.Fatalf("len(All) = %d, want %d", len(got), len(wantOrder))
	}
	for i, wantID := range wantOrder {
		if got[i].ID != wantID {
			t.Fatalf("All[%d].ID = %d (%q), want %d", i, got[i].ID, got[i].Name, wantID)
		}
	}
	if !got[0].Pinned || !got[1].Pinned || got[2].Pinned || got[3].Pinned {
		t.Fatalf("unexpected Pinned flags: %v, %v, %v, %v", got[0].Pinned, got[1].Pinned, got[2].Pinned, got[3].Pinned)
	}

	// Reordering pinned projects must update their relative order in All too.
	testdb.NoErr(t, repo.ReorderPinned([]int{oldestPinned, secondPinned}))
	got, err = repo.All(nil)
	testdb.NoErr(t, err)
	wantAfterReorder := []int{oldestPinned, secondPinned, newerUnpinned, olderUnpinned}
	for i, wantID := range wantAfterReorder {
		if got[i].ID != wantID {
			t.Fatalf("after reorder All[%d].ID = %d (%q), want %d", i, got[i].ID, got[i].Name, wantID)
		}
	}
}

func TestProjectTaskOrderMigrationBackfill(t *testing.T) {
	db := testdb.Open(t, 15)
	testdb.MustExec(t, db, `
		INSERT INTO workflow (id, name) VALUES (1, 'WF');
		INSERT INTO stage (id, workflow, name, color, icon, position, type) VALUES
			(1, 1, 'Open', 'gray', 'circle-dashed', 1, 'open'),
			(2, 1, 'Done', 'purple', 'circle-check', 2, 'done');
		INSERT INTO project (id, name, workflow, folder) VALUES (1, 'P1', 1, 1);
		INSERT INTO checklist (id, project, name, isDefault) VALUES (1, 1, 'Default', 1);
		INSERT INTO task (id, checklist, stage, type, name, priority, timeCreated) VALUES
			(10, 1, 1, 1, 'Older Open', 'Medium', '2026-01-01T10:00:00Z'),
			(11, 1, 2, 1, 'Newer Done', 'High',   '2026-01-03T10:00:00Z'),
			(12, 1, 1, 1, 'Newer Open', 'Low',    '2026-01-02T10:00:00Z');
	`)

	testdb.NoErr(t, goose.Up(db, "sql"))

	projRepo := &repos.ProjectRepo{DB: db}
	order, err := projRepo.GetTaskOrder(1)
	testdb.NoErr(t, err)
	// Done task is lowest (0), older open is 1, newer open is highest (2).
	if order[11] != 0 || order[10] != 1 || order[12] != 2 || len(order) != 3 {
		t.Fatalf("backfilled taskOrder = %v, want map[11:0 10:1 12:2]", order)
	}

	taskRepo := &repos.TaskRepo{DB: db}
	tasks, err := taskRepo.InProject(1, &repos.TaskFilters{})
	testdb.NoErr(t, err)
	wantIDs := []int{12, 10, 11}
	if len(tasks) != len(wantIDs) {
		t.Fatalf("len(InProject) = %d, want %d", len(tasks), len(wantIDs))
	}
	for i, wantID := range wantIDs {
		if tasks[i].ID != wantID {
			t.Fatalf("InProject[%d].ID = %d, want %d", i, tasks[i].ID, wantID)
		}
	}

	rows, err := db.Query("PRAGMA foreign_key_check;")
	testdb.NoErr(t, err)
	defer rows.Close()
	if rows.Next() {
		t.Fatal("PRAGMA foreign_key_check reported violations after migration 00016")
	}
}

func TestProjectTaskOrderFallbackAndFilteredReorder(t *testing.T) {
	db := testdb.Open(t, 0)
	testdb.MustExec(t, db, `
		INSERT INTO workflow (id, name) VALUES (1, 'WF');
		INSERT INTO stage (id, workflow, name, color, icon, position, type) VALUES (1, 1, 'Open', 'gray', 'circle', 1, 'open');
		INSERT INTO project (id, name, workflow, folder, taskOrder) VALUES (1, 'P', 1, 1, '{"10":0,"11":5,"12":5,"13":5,"99":6}');
		INSERT INTO checklist (id, project, name) VALUES (1, 1, 'A'), (2, 1, 'B');
		INSERT INTO task (id, checklist, stage, type, name, timeCreated) VALUES
			(10, 1, 1, 1, 'Show', '2026-01-01T00:00:00Z'),
			(11, 2, 1, 1, 'Hide', '2026-01-02T00:00:00Z'),
			(12, 1, 1, 1, 'Hide', '2026-01-01T00:00:00Z'),
			(13, 2, 1, 1, 'Show', '2026-01-02T00:00:00Z'),
			(14, 1, 1, 1, 'Show', '2026-01-05T00:00:00Z'),
			(15, 2, 1, 1, 'Hide', '2026-01-05T00:00:00Z'),
			(16, 1, 1, 1, 'Hide', '2026-01-04T00:00:00Z');`)
	tasks := &repos.TaskRepo{DB: db}
	projects := &repos.ProjectRepo{DB: db}
	check := func(search string, want ...int) {
		t.Helper()
		rows, err := tasks.InProject(1, &repos.TaskFilters{SearchQuery: search})
		testdb.NoErr(t, err)
		got := make([]int, len(rows))
		for i, row := range rows {
			got[i] = row.ID
		}
		if !slices.Equal(got, want) {
			t.Fatalf("InProject(%q) = %v, want %v", search, got, want)
		}
	}
	// Tied ranks and missing ranks use newest first, with rank zero still ahead of missing.
	check("", 13, 11, 12, 10, 15, 14, 16)
	check("Show", 13, 10, 14)
	_, err := projects.ReorderTasks(1, []int{14, 13, 10})
	testdb.NoErr(t, err)
	check("", 14, 11, 12, 13, 15, 10, 16)

	testdb.MustExec(t, db, "UPDATE project SET taskOrder = '{broken' WHERE id = 1")
	check("", 15, 14, 16, 13, 11, 12, 10)
	_, err = projects.ReorderTasks(1, []int{11, 15})
	testdb.NoErr(t, err)
	check("", 11, 14, 16, 13, 15, 12, 10)
}

func TestTaskAssigneesMigrationTriggersAndCascade(t *testing.T) {
	// Open at v13 before migration 00014 so we can test backfill from task.assignee.
	db := testdb.Open(t, 13)
	testdb.MustExec(t, db, "INSERT INTO workflow (id, name) VALUES (1, 'WF');")
	testdb.MustExec(t, db, "INSERT INTO stage (id, workflow, name, color, icon, position, type) VALUES (1, 1, 'Open', 'gray', 'circle', 1, 'open');")
	testdb.MustExec(t, db, "INSERT INTO project (id, name, workflow, folder, timeModified) VALUES (1, 'P1', 1, 1, '2020-01-01T00:00:00Z');")
	testdb.MustExec(t, db, "INSERT INTO checklist (id, project, name, isDefault, timeModified) VALUES (1, 1, 'CL1', 1, '2020-01-01T00:00:00Z');")
	testdb.MustExec(t, db, `INSERT INTO task (id, checklist, stage, type, name, assignee, priority, timeModified) VALUES
		(1, 1, 1, 1, 'With padded assignee', '  Alice  ', 'Medium', '2020-01-01T00:00:00Z'),
		(2, 1, 1, 1, 'Empty string',         '',          'Medium', '2020-01-01T00:00:00Z'),
		(3, 1, 1, 1, 'Whitespace only',      '   ',       'Medium', '2020-01-01T00:00:00Z'),
		(4, 1, 1, 1, 'Null assignee',        NULL,        'Medium', '2020-01-01T00:00:00Z');`)

	testdb.NoErr(t, goose.Up(db, "sql"))

	// Verify foreign_key_check reports zero violations.
	fkRows, err := db.Query("PRAGMA foreign_key_check;")
	testdb.NoErr(t, err)
	defer fkRows.Close()
	if fkRows.Next() {
		t.Fatal("PRAGMA foreign_key_check returned violations after migration 00014")
	}

	// Verify task.assignee column was dropped.
	if _, err := db.Exec("SELECT assignee FROM task LIMIT 1;"); err == nil {
		t.Fatal("expected task.assignee column to be dropped")
	}

	taskRepo := &repos.TaskRepo{DB: db}
	t1, err := taskRepo.FindOne(1)
	testdb.NoErr(t, err)
	if !slices.Equal(t1.Assignees, []string{"Alice"}) {
		t.Fatalf("backfilled task 1 assignees = %v, want [Alice]", t1.Assignees)
	}
	for _, id := range []int64{2, 3, 4} {
		tk, err := taskRepo.FindOne(id)
		testdb.NoErr(t, err)
		if tk.Assignees == nil || len(tk.Assignees) != 0 {
			t.Fatalf("backfilled task %d assignees = %#v, want empty non-nil slice", id, tk.Assignees)
		}
	}

	// Inserting into task_assignee bumps task/checklist/project timeModified via trigger.
	testdb.MustExec(t, db, "UPDATE task SET timeModified = '2020-01-01T00:00:00Z' WHERE id = 1;")
	testdb.MustExec(t, db, "UPDATE checklist SET timeModified = '2020-01-01T00:00:00Z' WHERE id = 1;")
	testdb.MustExec(t, db, "UPDATE project SET timeModified = '2020-01-01T00:00:00Z' WHERE id = 1;")
	testdb.MustExec(t, db, "INSERT INTO task_assignee (task, name, position) VALUES (1, 'Bob', 1);")
	for _, q := range []string{
		"SELECT timeModified FROM task WHERE id = 1;",
		"SELECT timeModified FROM checklist WHERE id = 1;",
		"SELECT timeModified FROM project WHERE id = 1;",
	} {
		var ts string
		testdb.NoErr(t, db.QueryRow(q).Scan(&ts))
		if ts == "2020-01-01T00:00:00Z" {
			t.Fatalf("expected insert trigger to bump timeModified for %q", q)
		}
	}

	// Deleting from task_assignee also bumps timeModified.
	testdb.MustExec(t, db, "UPDATE task SET timeModified = '2020-01-01T00:00:00Z' WHERE id = 1;")
	testdb.MustExec(t, db, "DELETE FROM task_assignee WHERE task = 1 AND name = 'Bob';")
	var taskTS string
	testdb.NoErr(t, db.QueryRow("SELECT timeModified FROM task WHERE id = 1;").Scan(&taskTS))
	if taskTS == "2020-01-01T00:00:00Z" {
		t.Fatal("expected delete trigger to bump task.timeModified")
	}

	// Deleting task cascades to task_assignee.
	ok, err := taskRepo.DeleteTask(1)
	testdb.NoErr(t, err)
	if !ok {
		t.Fatal("expected DeleteTask(1) to succeed")
	}
	var remaining int
	testdb.NoErr(t, db.QueryRow("SELECT COUNT(*) FROM task_assignee WHERE task = 1;").Scan(&remaining))
	if remaining != 0 {
		t.Fatalf("remaining task_assignee rows after task delete = %d, want 0", remaining)
	}

	// Verify down migration and re-up migration work cleanly.
	testdb.MustExec(t, db, "INSERT INTO task_assignee (task, name, position) VALUES (2, 'Charlie', 0), (2, 'Dana', 1);")
	testdb.NoErr(t, goose.DownTo(db, "sql", 13))
	var restored string
	testdb.NoErr(t, db.QueryRow("SELECT assignee FROM task WHERE id = 2;").Scan(&restored))
	if restored != "Charlie" {
		t.Fatalf("down migration restored task.assignee = %q, want Charlie", restored)
	}
	testdb.NoErr(t, goose.Up(db, "sql"))
	t2, err := taskRepo.FindOne(2)
	testdb.NoErr(t, err)
	if !slices.Equal(t2.Assignees, []string{"Charlie"}) {
		t.Fatalf("re-up task 2 assignees = %v, want [Charlie]", t2.Assignees)
	}
}
