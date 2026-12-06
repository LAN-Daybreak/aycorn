package services

import (
	"database/sql"
	"slices"
	"testing"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestServices(t *testing.T) {
	db := testdb.Open(t, 0)
	t.Run("domain", func(t *testing.T) { testDomain(t, db) })
	t.Run("auth", func(t *testing.T) { testAuthService(t, db) })
}

func testDomain(t *testing.T, db *sql.DB) {
	wfRepo := &repos.WorkflowRepo{DB: db}
	stageRepo := &repos.StageRepo{DB: db}
	projRepo := &repos.ProjectRepo{DB: db}
	clRepo := &repos.ChecklistRepo{DB: db}
	taskRepo := &repos.TaskRepo{DB: db}

	wfSvc := &WorkflowService{WorkflowRepo: wfRepo, ProjectRepo: projRepo, StageRepo: stageRepo}
	stageSvc := &StageService{StageRepo: stageRepo}
	projSvc := &ProjectService{ProjectRepo: projRepo, TaskRepo: taskRepo, ChecklistRepo: clRepo, WorkflowRepo: wfRepo, StageRepo: stageRepo, FolderRepo: repos.NewProjectFolderRepo(db)}
	taskSvc := &TaskService{TaskRepo: taskRepo, TaskTypeRepo: &repos.TaskTypeRepo{DB: db}, StageRepo: stageRepo, AuthRepo: &repos.AuthRepo{DB: db}}

	wantBulk := func(ok, skip int) func(models.BulkResult, error) {
		return func(res models.BulkResult, err error) {
			t.Helper()
			if err != nil || res.Success != ok || res.Skipped != skip {
				t.Fatalf("bulk = (%+v, %v), want ok=%d skip=%d", res, err, ok, skip)
			}
		}
	}
	wantBulkID := func(ok, skip int, res BulkDuplicateResult, err error) int {
		t.Helper()
		wantBulk(ok, skip)(res.BulkResult, err)
		if len(res.NewIDs) != 1 {
			t.Fatalf("NewIDs = %v, want 1 id", res.NewIDs)
		}
		return res.NewIDs[0]
	}
	newWorkflow := func() (int, []models.Stage) {
		t.Helper()
		id, err := wfSvc.CreateWorkflow()
		testdb.NoErr(t, err)
		stages, err := stageRepo.ByWorkflow(int(id), 0)
		testdb.NoErr(t, err)
		if len(stages) != 3 {
			t.Fatalf("default workflow stages = %d, want 3", len(stages))
		}
		return int(id), stages
	}
	newProject := func(wfID int) (int, int) {
		t.Helper()
		pid, err := projSvc.CreateProject(wfID, 0)
		testdb.NoErr(t, err)
		cls, err := clRepo.InProject(int(pid))
		testdb.NoErr(t, err)
		if len(cls) == 0 {
			t.Fatal("project missing default checklist")
		}
		return int(pid), cls[0].ID
	}
	newTask := func(clID, stageID int, name, assignee string) *models.ChecklistTask {
		t.Helper()
		tk, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
			Task: models.Task{Name: name, Body: "[]", Checklist: clID, Stage: stageID, Priority: "Medium", Assignee: assignee},
		})
		testdb.NoErr(t, err)
		return tk
	}
	getTask := func(id int) *models.TaskWithProject {
		t.Helper()
		tk, err := taskSvc.GetTask(id)
		testdb.NoErr(t, err)
		return tk
	}

	// 1. Empty assignees before any users/tasks exist.
	if got, err := taskSvc.ListAssignees(); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty ListAssignees = %v (err=%v)", got, err)
	}

	// 2. Workflows & stages: duplicate, in-use delete protection, open-stage guards, move/reorder.
	wf1ID, stages := newWorkflow()
	openSt, doingSt, doneSt := stages[0], stages[1], stages[2]

	dupRes, err := wfSvc.BulkDuplicateWorkflows([]int{wf1ID, 9999})
	wf2ID := wantBulkID(1, 1, dupRes, err)
	if cloned, err := stageRepo.ByWorkflow(wf2ID, 0); err != nil || len(cloned) != 3 || cloned[0].Type != "open" || cloned[1].Type != "doing" || cloned[2].Type != "done" {
		t.Fatalf("cloned stages = %+v err=%v", cloned, err)
	}

	_, clID := newProject(wf1ID)
	wantErr(t, errOf(wfSvc.DeleteWorkflow(wf1ID)), ErrWorkflowInUse)
	wantBulk(1, 2)(wfSvc.BulkDeleteWorkflows([]int{wf1ID, wf2ID, wf2ID, 9999}))

	wantErr(t, errOf(stageSvc.CreateStage(wf1ID, "open")), ErrInvalidStageType)
	extraSt, err := stageSvc.CreateStage(wf1ID, "")
	testdb.NoErr(t, err)
	if extraSt.Type != "doing" {
		t.Fatalf("default stage type = %q, want doing", extraSt.Type)
	}
	st := openSt
	st.Color = "neon-invalid"
	wantErr(t, errOf(stageSvc.UpdateStage(&st)), ErrInvalidStageColor)
	st.Color, st.Name, st.Type = openSt.Color, "Renamed Open", "done"
	testdb.NoErr(t, errOf(stageSvc.UpdateStage(&st)))
	if got, err := stageRepo.FindOne(openSt.ID); err != nil || got.Type != "open" || got.Name != "Renamed Open" {
		t.Fatalf("UpdateStage: %+v err=%v", got, err)
	}
	wantBulk(1, 2)(stageSvc.BulkSetType([]int{openSt.ID, extraSt.ID, 9999}, "todo"))
	if got, err := stageRepo.FindOne(extraSt.ID); err != nil || got.Type != "todo" {
		t.Fatalf("extraSt after BulkSetType: %+v err=%v", got, err)
	}

	tk := newTask(clID, doingSt.ID, "t1", "")
	wantErr(t, errOf(stageSvc.DeleteStage(openSt.ID, nil)), ErrCannotDeleteOpenStage)
	wantErr(t, errOf(stageSvc.DeleteStage(doingSt.ID, nil)), ErrStageHasTasks)
	wantErr(t, errOf(stageSvc.BulkDelete([]int{doingSt.ID, extraSt.ID}, map[int]int{doingSt.ID: extraSt.ID})), ErrInvalidMoveDestination)
	wantErr(t, errOf(stageSvc.BulkDelete([]int{doingSt.ID}, map[int]int{doingSt.ID: 9999})), ErrInvalidMoveDestination)
	wantBulk(2, 2)(stageSvc.BulkDelete([]int{openSt.ID, doingSt.ID, extraSt.ID, 9999}, map[int]int{doingSt.ID: doneSt.ID}))
	if got := getTask(tk.ID); got.Stage != doneSt.ID {
		t.Fatalf("task stage after delete = %d, want %d", got.Stage, doneSt.ID)
	}

	wantErr(t, stageSvc.ReorderStages(wf1ID, []int{openSt.ID}), ErrInvalidStageOrder)
	wantErr(t, stageSvc.ReorderStages(wf1ID, []int{openSt.ID, 9999}), ErrInvalidStageOrder)
	testdb.NoErr(t, stageSvc.ReorderStages(wf1ID, []int{doneSt.ID, openSt.ID}))
	if reordered, err := stageRepo.ByWorkflow(wf1ID, 0); err != nil || len(reordered) != 2 || reordered[0].ID != doneSt.ID || reordered[1].ID != openSt.ID {
		t.Fatalf("reordered stages = %+v err=%v", reordered, err)
	}

	// 3. Task bulk update/copy/move/delete, workflow switch, and assignees.
	wA, sA := newWorkflow()
	wB, sB := newWorkflow()
	aOpen, aDoing, aDone := sA[0].ID, sA[1].ID, sA[2].ID
	bOpen, bDoing := sB[0].ID, sB[1].ID
	projA, clA := newProject(wA)
	_, clB := newProject(wB)

	t1 := newTask(clA, aDoing, "Task A", "alice smith")
	t2 := newTask(clA, aDone, "Task B", "  contractor bob  ")
	testdb.MustExec(t, db, "UPDATE task SET timeCompleted = '2026-03-01T10:00:00Z' WHERE id = ?", t2.ID)

	wantErr(t, errOf(taskSvc.BulkUpdate([]int{t1.ID}, map[string]any{"TimePlannedStart": "bad-date"})), ErrInvalidTimestamp)
	wantErr(t, errOf(taskSvc.BulkUpdate([]int{t1.ID, t1.ID}, map[string]any{"IgnoredKey": "x"})), ErrInvalidBulkValue)
	wantBulk(0, 1)(taskSvc.BulkUpdate([]int{t1.ID, t1.ID}, map[string]any{}))
	wantBulk(1, 1)(taskSvc.BulkUpdate([]int{t1.ID, t1.ID, 9999}, map[string]any{"Priority": "High", "TimePlannedStart": "2026-08-22T23:59:59.999+02:00"}))
	var storedStart string
	testdb.NoErr(t, db.QueryRow("SELECT timePlannedStart FROM task WHERE id = ?", t1.ID).Scan(&storedStart))
	if storedStart != "2026-08-22T21:59:59Z" {
		t.Fatalf("storedStart = %q", storedStart)
	}

	sameCopy, err := taskSvc.BulkCopy([]int{t2.ID, 9999}, nil, nil, false)
	dupID := wantBulkID(1, 1, sameCopy, err)
	if dup := getTask(dupID); dup.Name != "Task B (copy)" || dup.TimeCompleted == nil || dup.TimeCompleted.UTC().Format("2006-01-02T15:04:05Z") != "2026-03-01T10:00:00Z" {
		t.Fatalf("duplicate = %+v", dup)
	}
	crossCopy, err := taskSvc.BulkCopy([]int{t2.ID}, &clB, &bDoing, false)
	crossID := wantBulkID(1, 0, crossCopy, err)
	if cross := getTask(crossID); cross.Name != "Task B" || cross.Checklist != clB || cross.Stage != bDoing || cross.TimeCompleted != nil {
		t.Fatalf("cross copy = %+v", cross)
	}

	wantErr(t, errOf(taskSvc.BulkMove([]int{t1.ID}, 0, nil)), ErrDestinationChecklistRequired)
	wantErr(t, errOf(taskSvc.BulkMove([]int{t1.ID}, clB, nil)), ErrDestinationStageRequired)
	wantErr(t, errOf(taskSvc.BulkMove([]int{t1.ID}, clB, &aOpen)), ErrInvalidDestinationStage)
	wantBulk(1, 1)(taskSvc.BulkMove([]int{t1.ID, 9999}, clB, &bDoing))
	if moved := getTask(t1.ID); moved.Checklist != clB || moved.Stage != bDoing || moved.Priority != "High" {
		t.Fatalf("moved = %+v", moved)
	}
	wantBulk(1, 1)(taskSvc.BulkDelete([]int{crossID, crossID, 9999}))

	wantErr(t, errOf(projSvc.SwitchProjectWorkflow(projA, wB, map[int]int{aDone: aOpen})), ErrInvalidStageMapping)
	unmapped := newTask(clA, aDoing, "Unmapped", "Contractor Bob")
	wantBulk(3, 0)(projSvc.SwitchProjectWorkflow(projA, wB, map[int]int{aDone: bDoing}))
	projAfter, err := projRepo.FindOne(projA)
	testdb.NoErr(t, err)
	t2After, unmappedAfter := getTask(t2.ID), getTask(unmapped.ID)
	if projAfter.Workflow != wB || t2After.Stage != bDoing || unmappedAfter.Stage != bOpen {
		t.Fatalf("post-switch: wf=%d t2=%d unmapped=%d", projAfter.Workflow, t2After.Stage, unmappedAfter.Stage)
	}

	// ListAssignees: user spelling wins on case collisions, trims, excludes blanks/NULL, sorts case-insensitively.
	testdb.MustExec(t, db, `INSERT INTO user (email, name, password_hash) VALUES
		('a@example.invalid', '  Alice Smith  ', 'x'), ('d@example.invalid', 'ben', 'x'), ('b@example.invalid', '   ', 'x');`)
	newTask(clB, bOpen, "blank-task", "   ")
	testdb.MustExec(t, db, "UPDATE task SET assignee = NULL WHERE id = ?", newTask(clB, bOpen, "null-task", "").ID)
	newTask(clB, bOpen, "ben-task", "Ben")
	gotAssignees, err := taskSvc.ListAssignees()
	testdb.NoErr(t, err)
	if want := []string{"Alice Smith", "ben", "Contractor Bob"}; !slices.Equal(gotAssignees, want) {
		t.Fatalf("ListAssignees = %v, want %v", gotAssignees, want)
	}
}
