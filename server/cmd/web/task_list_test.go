package main

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestMCPListTasksPages(t *testing.T) {
	a, db, _ := newFullTestApp(t, "")
	session := connectGraphMCPSession(t, a)
	_, open, _, done, project, checklist, taskType := seedWorkflowAndProject(t, db, "Main")
	// Equal sort keys across page boundaries require the task ID tie-breaker.
	testdb.MustExec(t, db, `
		WITH RECURSIVE ids(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM ids WHERE i < 205)
		INSERT INTO task (id, name, checklist, stage, type, priority, timeCreated)
		SELECT i, 'Task ' || i, ?, ?, ?, 'Low', '2026-01-01T00:00:00Z' FROM ids`, checklist, open, taskType)

	call := func(args map[string]any) *mcp.CallToolResult {
		t.Helper()
		res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_tasks", Arguments: args})
		testdb.NoErr(t, err)
		return res
	}
	check := func(args map[string]any, total int, want ...int) {
		t.Helper()
		res := call(args)
		if res.IsError {
			t.Fatalf("list_tasks(%v): %s", args, mcpToolErrorText(t, res))
		}
		var out struct {
			Total int
			Tasks []struct{ ID int }
		}
		decodeMCPResultJSON(t, res, &out)
		got := make([]int, len(out.Tasks))
		for i, task := range out.Tasks {
			got[i] = task.ID
		}
		if out.Total != total || out.Tasks == nil || !slices.Equal(got, want) {
			t.Fatalf("list_tasks(%v) = total %d, tasks %v, want total %d, IDs %v", args, out.Total, out.Tasks, total, want)
		}
	}
	ids := make([]int, 205)
	for i := range ids {
		ids[i] = i + 1
	}
	check(map[string]any{}, 205, ids[:50]...)
	check(map[string]any{"limit": -1, "offset": 50}, 205, ids[50:100]...)
	check(map[string]any{"limit": 500}, 205, ids[:200]...)
	check(map[string]any{"offset": 200}, 205, ids[200:]...)
	check(map[string]any{"offset": 206}, 205)
	check(map[string]any{"search": "missing"}, 0)
	if msg := mcpToolErrorText(t, call(map[string]any{"offset": -1})); !strings.Contains(msg, "offset") {
		t.Fatalf("unexpected offset error: %q", msg)
	}

	// Move three matches behind the unplanned tasks and span the filter date.
	otherChecklist := seedChecklistInDB(t, db, project, "Release")
	testdb.MustExec(t, db, `
		UPDATE task SET name = 'Ship', checklist = ?, stage = ?, type = 2, priority = 'High',
			timePlannedStart = '2026-02-01T00:00:00Z', timePlannedEnd = '2026-02-05T00:00:00Z'
		WHERE id IN (2, 5, 8)`, otherChecklist, done)
	testdb.MustExec(t, db, `
		INSERT INTO task_assignee(task, name, position) VALUES
			(2, 'Alex', 0), (2, 'Jo', 1), (5, 'Alex', 0), (8, 'Alex', 0)`)
	_, otherStage, _, _, otherProject, otherList, _ := seedWorkflowAndProject(t, db, "Other")
	otherTask := seedTaskInDB(t, db, otherList, otherStage, "Other task")
	check(map[string]any{"project_id": otherProject}, 1, otherTask)
	for filter, value := range map[string]any{
		"search": " ship ", "stage_ids": []int{done}, "checklist_ids": []int{otherChecklist},
		"type_ids": []int{2}, "priorities": []string{"High"}, "assignees": []string{"Jo", "Alex"},
		"completed_presence": "any", "planned_from": "2026-02-03", "planned_to": "2026-02-03",
	} {
		check(map[string]any{filter: value, "offset": 1, "limit": 1}, 3, 5)
	}
	check(map[string]any{"project_id": project, "completed_presence": "none", "assignees": []string{""}, "limit": 2}, 202, 1, 3)
	check(map[string]any{"priorities": []string{"Low"}, "assignees": []string{"Alex"}}, 0)

	// A legacy NULL name cannot scan into a task. It should count without
	// being loaded when the requested page does not include it.
	testdb.MustExec(t, db, "UPDATE task SET name = NULL WHERE id = 205")
	check(map[string]any{"project_id": project, "limit": 2}, 205, 1, 3)
}

func TestMigration00022TaskIndexesFreshAndUpgrade(t *testing.T) {
	checkIndexes := func(db *sql.DB) {
		t.Helper()
		assertForeignKeysClean(t, db)
		for name, want := range map[string]string{
			"idx_checklist_project":    "project",
			"idx_task_checklist_stage": "checklist,stage",
			"idx_task_planned_order":   "timePlannedStart,timePlannedEnd,timeCreated DESC,id",
		} {
			var got string
			testdb.NoErr(t, db.QueryRow(`
				SELECT group_concat(name || CASE WHEN "desc" THEN ' DESC' ELSE '' END ORDER BY seqno)
				FROM pragma_index_xinfo(?) WHERE key`, name).Scan(&got))
			if got != want {
				t.Fatalf("index %s = %q, want %q", name, got, want)
			}
		}
	}
	checkIndexes(testdb.Open(t, 0))

	db := testdb.Open(t, 21)
	_, open, _, done, project, checklist, _ := seedWorkflowAndProject(t, db, "Upgrade")
	first := seedTaskInDB(t, db, checklist, open, "First")
	second := seedTaskInDB(t, db, checklist, done, "Second")
	testdb.MustExec(t, db, `UPDATE project SET taskOrder = json_object(?, 1, ?, 0) WHERE id = ?`, fmt.Sprint(first), fmt.Sprint(second), project)
	testdb.MustExec(t, db, `UPDATE task SET timePlannedStart = '2026-01-01T00:00:00Z', timePlannedEnd = '2026-01-03T00:00:00Z' WHERE id = ?`, first)
	testdb.MustExec(t, db, `INSERT INTO task_assignee(task, name, position) VALUES (?, 'Alex', 0)`, first)
	testdb.MustExec(t, db, `INSERT INTO task_relationship(fromTask, toTask, relationshipType) VALUES (?, ?, 2)`, first, second)

	before := filepath.Join(t.TempDir(), "before.db")
	testdb.NoErr(t, snapshot(db, before))
	testdb.NoErr(t, goose.Up(db, "sql"))
	checkIndexes(db)
	testdb.MustExec(t, db, "ATTACH DATABASE ? AS original", before)
	for _, table := range []string{"workflow", "stage", "project", "checklist", "task", "task_assignee", "task_relationship", "task_type"} {
		var changed bool
		testdb.NoErr(t, db.QueryRow(fmt.Sprintf(`
			SELECT EXISTS(SELECT * FROM original.%[1]s EXCEPT SELECT * FROM main.%[1]s)
			    OR EXISTS(SELECT * FROM main.%[1]s EXCEPT SELECT * FROM original.%[1]s)`, table)).Scan(&changed))
		if changed {
			t.Errorf("upgrade changed %s rows", table)
		}
	}
	var missing int
	testdb.NoErr(t, db.QueryRow(`SELECT count(*) FROM (
		SELECT type, name, sql FROM original.sqlite_schema WHERE type IN ('trigger', 'index')
		EXCEPT SELECT type, name, sql FROM main.sqlite_schema
	)`).Scan(&missing))
	if missing != 0 {
		t.Fatalf("upgrade changed or removed %d existing triggers or indexes", missing)
	}
}
