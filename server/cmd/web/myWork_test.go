package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestMyWork(t *testing.T) {
	app, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, app, handler)
	_, open, review, done, project, list, taskType := seedWorkflowAndProject(t, db, "Launch")
	_, otherOpen, _, otherDone, otherProject, otherList, _ := seedWorkflowAndProject(t, db, "Design")

	testdb.MustExec(t, db, "UPDATE stage SET name = 'In review' WHERE id = ?", review)
	testdb.MustExec(t, db, `INSERT INTO task (id, name, type, checklist, stage, priority, timeCreated) VALUES
		(1, 'Newer',     ?1, ?2, ?3, 'High',   '2026-03-01T00:00:00Z'),
		(2, 'Publish',   ?1, ?2, ?4, 'Urgent', '2026-04-01T00:00:00Z'),
		(3, 'Finished',  ?1, ?2, ?5, 'Urgent', '2026-01-01T00:00:00Z'),
		(4, 'Older',     ?1, ?6, ?7, 'High',   '2026-02-01T00:00:00Z'),
		(5, 'Proofs',    ?1, ?6, ?7, 'Low',    '2026-01-01T00:00:00Z'),
		(6, 'Unclaimed', ?1, ?2, ?3, 'High',   '2026-01-01T00:00:00Z')`,
		taskType, list, open, review, done, otherList, otherOpen)
	testdb.MustExec(t, db, "UPDATE task SET timePlannedStart = '2026-06-01T12:00:00Z' WHERE id = 1")
	testdb.MustExec(t, db, `INSERT INTO task_assignee (task, name, position) VALUES
		(1, 'SECUSER', 0), (2, 'Studio + QA', 0), (2, 'SecUser', 1),
		(3, 'SecUser', 0), (4, 'SecUser', 0), (5, 'Studio + QA', 0)`)
	testdb.MustExec(t, db, `INSERT INTO task_relationship_type (id, fromName, toName, behavior)
		VALUES (10, 'Prevents', 'Needs', 'blocking')`)
	testdb.MustExec(t, db, `INSERT INTO task_relationship (fromTask, toTask, relationshipType) VALUES
		(5, 2, 1), (5, 2, 10), (6, 2, 10), (3, 2, 1), (6, 1, 2), (5, 1, 3), (1, 6, 1)`)

	get := func(query string) []models.WorkItem {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/tasks/my-work"+query, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET my-work%s: %d %s", query, rec.Code, rec.Body)
		}
		var items []models.WorkItem
		testdb.NoErr(t, json.Unmarshal(rec.Body.Bytes(), &items))
		if items == nil {
			t.Fatal("expected an array, got null")
		}
		return items
	}

	items := get("")
	if len(items) != 3 || items[0].ID != 2 || items[1].ID != 4 || items[2].ID != 1 {
		t.Fatalf("want signed-in user's open tasks by priority then oldest first, got %+v", items)
	}
	if items[0].Project.ID != project || items[0].StageName != "In review" || items[0].TimePlannedStart != nil ||
		items[1].Project.ID != otherProject || items[2].TimePlannedStart == nil {
		t.Fatalf("unexpected project, stage or schedule: %+v", items)
	}
	if !slices.Equal(items[0].Blockers, []models.WorkBlocker{{ID: 5, Name: "Proofs"}, {ID: 6, Name: "Unclaimed"}}) ||
		items[2].Blockers == nil || len(items[2].Blockers) != 0 {
		t.Fatalf("want only unique incoming unfinished blockers: %+v", items)
	}
	if other := get("?assignee=+Studio+%2B+QA+"); len(other) != 2 || other[0].ID != 2 || other[1].ID != 5 {
		t.Fatalf("unexpected free-text assignee result: %+v", other)
	}
	if missing := get("?assignee=Studio"); len(missing) != 0 {
		t.Fatalf("partial names must not match: %+v", missing)
	}

	testdb.MustExec(t, db, "UPDATE task SET stage = ? WHERE id = 5", otherDone)
	testdb.MustExec(t, db, "UPDATE project SET archived = 1 WHERE id = ?", otherProject)
	items = get("")
	if len(items) != 2 || items[0].ID != 2 || len(items[0].Blockers) != 1 || items[0].Blockers[0].ID != 6 || items[1].ID != 1 {
		t.Fatalf("completed blockers or archived work still present: %+v", items)
	}
}
