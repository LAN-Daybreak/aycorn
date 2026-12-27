package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestProjectCreationRollsBackOnChecklistFailure(t *testing.T) {
	a, db, _ := newTestApp(t, nil)
	workflow, _, _, _, source, _, _ := seedWorkflowAndProject(t, db, "Original")
	// FAIL leaves the inserted row intact unless the enclosing transaction rolls back.
	testdb.MustExec(t, db, `
		CREATE TRIGGER failDefaultChecklist AFTER INSERT ON checklist WHEN NEW.isDefault = 1
		BEGIN SELECT RAISE(FAIL, 'cannot create default checklist'); END;`)

	checkRollback := func(t *testing.T, id int, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "cannot create default checklist") || id != 0 {
			t.Fatalf("got id=%d err=%v, want no ID and a checklist error", id, err)
		}
		var projects, checklists int
		testdb.NoErr(t, db.QueryRow(`
			SELECT (SELECT COUNT(*) FROM project), (SELECT COUNT(*) FROM checklist)
		`).Scan(&projects, &checklists))
		if projects != 1 || checklists != 1 {
			t.Fatalf("after failure got %d projects and %d checklists, want only the original pair", projects, checklists)
		}
	}
	t.Run("create", func(t *testing.T) {
		id, err := a.projectService.CreateProject(workflow, 0)
		checkRollback(t, int(id), err)
	})
	t.Run("duplicate", func(t *testing.T) {
		id, err := a.projectService.DuplicateProjectConfig(source)
		checkRollback(t, id, err)
	})
}

func TestDuplicateProjectConfig(t *testing.T) {
	a, db, _ := newTestApp(t, nil)
	workflow, open, _, _, source, checklist, taskType := seedWorkflowAndProject(t, db, "Original")
	var folder int
	testdb.NoErr(t, db.QueryRow("INSERT INTO project_folder (name) VALUES ('Custom') RETURNING id").Scan(&folder))
	testdb.MustExec(t, db, "UPDATE project SET folder = ?, icon = 'star', color = 'red', archived = 1 WHERE id = ?", folder, source)
	testdb.MustExec(t, db, "INSERT INTO checklist (project, name, isDefault) VALUES (?, 'Extra', 0)", source)
	testdb.MustExec(t, db, "INSERT INTO task (checklist, stage, type) VALUES (?, ?, ?)", checklist, open, taskType)
	testdb.MustExec(t, db, "INSERT INTO document (project, title) VALUES (?, 'Notes')", source)

	id, err := a.projectService.DuplicateProjectConfig(source)
	testdb.NoErr(t, err)
	cloned, err := a.projectService.ProjectRepo.FindOne(id)
	testdb.NoErr(t, err)
	if cloned.Name != "Original (copy)" || cloned.Workflow != workflow || cloned.Folder != folder ||
		cloned.Icon != "star" || cloned.Color != "red" || cloned.Archived || cloned.Pinned {
		t.Fatalf("unexpected project configuration: %+v", cloned)
	}
	lists, err := a.checklistService.GetChecklistsInProject(id)
	testdb.NoErr(t, err)
	if len(lists) != 1 || !lists[0].IsDefault || lists[0].Name != "Default" {
		t.Fatalf("expected a fresh default checklist, got %+v", lists)
	}
	summary, err := a.projectService.GetProjectDeletionSummary(id)
	testdb.NoErr(t, err)
	if summary.TaskCount != 0 || summary.DocumentCount != 0 {
		t.Fatalf("copied project content: %+v", summary)
	}
	if id, err := a.projectService.DuplicateProjectConfig(9999); id != 0 || !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("duplicate missing project: id=%d err=%v, want 0 and sql.ErrNoRows", id, err)
	}
}

func TestProjectDeletionSummary(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, open, _, done, project, checklist, taskType := seedWorkflowAndProject(t, db, "Target")
	_, otherOpen, _, _, other, otherChecklist, _ := seedWorkflowAndProject(t, db, "Other")
	testdb.MustExec(t, db, "INSERT INTO checklist (project, name, isDefault) VALUES (?, 'Empty', 0)", project)
	testdb.MustExec(t, db, `INSERT INTO task (checklist, stage, type, name) VALUES
		(?, ?, ?, 'Visible'), (?, ?, ?, 'Hidden'), (?, ?, ?, 'Done'), (?, ?, ?, 'Other')`,
		checklist, open, taskType, checklist, open, taskType, checklist, done, taskType, otherChecklist, otherOpen, taskType)
	testdb.MustExec(t, db, `INSERT INTO document (project, title, kind, isOutdated) VALUES
		(?, 'Current', 'markdown', 0), (?, 'Old', 'pdf', 1), (?, 'Spec', 'pdf', 0),
		(?, 'Archive', 'markdown', 1), (?, 'Other', 'markdown', 0)`, project, project, project, project, other)

	path := fmt.Sprintf("/api/project/%d/deletion-summary?search=Visible&priority=High", project)
	rec := serveJSON(t, handler, cookie, http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET summary: %d %s", rec.Code, rec.Body.String())
	}
	var got models.ProjectDeletionSummary
	testdb.NoErr(t, json.Unmarshal(rec.Body.Bytes(), &got))
	want := models.ProjectDeletionSummary{Name: "Target", TaskCount: 3, ChecklistCount: 2, DocumentCount: 4}
	if got != want {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
	if rec := serveJSON(t, handler, cookie, http.MethodGet, "/api/project/9999/deletion-summary", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing project summary: %d, want 404", rec.Code)
	}
}
