package services

import (
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestServices(t *testing.T) {
	db := testdb.Open(t, 0)
	// Run domain first so ListAssignees starts against an empty user table.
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
	projSvc := &ProjectService{ProjectRepo: projRepo, TaskRepo: taskRepo, ChecklistRepo: clRepo, WorkflowRepo: wfRepo, StageRepo: stageRepo, FolderRepo: &repos.ProjectFolderRepo{DB: db}}
	taskSvc := &TaskService{TaskRepo: taskRepo, TaskTypeRepo: &repos.TaskTypeRepo{DB: db}, StageRepo: stageRepo, AuthRepo: &repos.AuthRepo{DB: db}}

	wantBulk := func(t *testing.T, ok, skip int) func(models.BulkResult, error) {
		t.Helper()
		return func(res models.BulkResult, err error) {
			t.Helper()
			if err != nil || res.Success != ok || res.Skipped != skip {
				t.Fatalf("bulk = (%+v, %v), want ok=%d skip=%d", res, err, ok, skip)
			}
		}
	}
	newWorkflow := func(t *testing.T) (int, []models.Stage) {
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
	newProject := func(t *testing.T, wfID int) (int, int) {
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
	newTask := func(t *testing.T, clID, stageID int, name, assignee string) *models.ChecklistTask {
		t.Helper()
		tk, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
			Task: models.Task{Name: name, Body: "[]", Checklist: clID, Stage: stageID, Priority: "Medium", Assignee: assignee},
		})
		testdb.NoErr(t, err)
		return tk
	}
	getTask := func(t *testing.T, id int) *models.TaskWithProject {
		t.Helper()
		tk, err := taskSvc.GetTask(id)
		testdb.NoErr(t, err)
		return tk
	}

	t.Run("workflows and stages", func(t *testing.T) {
		wf1ID, stages := newWorkflow(t)
		openSt, doingSt, doneSt := stages[0], stages[1], stages[2]

		dupRes, err := wfSvc.BulkDuplicateWorkflows([]int{wf1ID, 9999})
		wantBulk(t, 1, 1)(dupRes.BulkResult, err)
		if len(dupRes.NewIDs) != 1 {
			t.Fatalf("dup NewIDs = %v", dupRes.NewIDs)
		}
		wf2ID := dupRes.NewIDs[0]
		if cloned, err := stageRepo.ByWorkflow(wf2ID, 0); err != nil || len(cloned) != 3 || cloned[0].Type != "open" || cloned[1].Type != "doing" || cloned[2].Type != "done" {
			t.Fatalf("cloned stages = %+v err=%v", cloned, err)
		}

		// In-use workflow cannot be deleted; BulkDeleteWorkflows skips it + missing.
		_, clID := newProject(t, wf1ID)
		wantErr(t, errOf(wfSvc.DeleteWorkflow(wf1ID)), ErrWorkflowInUse)
		wantBulk(t, 1, 2)(wfSvc.BulkDeleteWorkflows([]int{wf1ID, wf2ID, wf2ID, 9999}))

		// Stage creation, color guard, UpdateStage type pinning, and BulkSetType open-skip.
		wantErr(t, errOf(stageSvc.CreateStage(wf1ID, "open")), ErrInvalidStageType)
		extraSt, err := stageSvc.CreateStage(wf1ID, "")
		testdb.NoErr(t, err)
		if extraSt.Type != "doing" {
			t.Fatalf("default stage type = %q, want doing", extraSt.Type)
		}
		st := openSt
		st.Color = "neon-invalid"
		wantErr(t, errOf(stageSvc.UpdateStage(&st)), ErrInvalidStageColor)
		st = openSt
		st.Name, st.Type = "Renamed Open", "done"
		testdb.NoErr(t, errOf(stageSvc.UpdateStage(&st)))
		if got, err := stageRepo.FindOne(openSt.ID); err != nil || got.Type != "open" || got.Name != "Renamed Open" {
			t.Fatalf("UpdateStage: %+v err=%v", got, err)
		}
		wantBulk(t, 1, 2)(stageSvc.BulkSetType([]int{openSt.ID, extraSt.ID, 9999}, "todo"))
		if got, err := stageRepo.FindOne(extraSt.ID); err != nil || got.Type != "todo" {
			t.Fatalf("extraSt after BulkSetType: %+v err=%v", got, err)
		}

		// DeleteStage / BulkDelete protect open, validate destinations, and relocate tasks.
		tk := newTask(t, clID, doingSt.ID, "t1", "")
		wantErr(t, errOf(stageSvc.DeleteStage(openSt.ID, nil)), ErrCannotDeleteOpenStage)
		wantErr(t, errOf(stageSvc.DeleteStage(doingSt.ID, nil)), ErrStageHasTasks)
		wantErr(t, errOf(stageSvc.BulkDelete([]int{doingSt.ID, extraSt.ID}, map[int]int{doingSt.ID: extraSt.ID})), ErrInvalidMoveDestination)
		wantErr(t, errOf(stageSvc.BulkDelete([]int{doingSt.ID}, map[int]int{doingSt.ID: 9999})), ErrInvalidMoveDestination)
		wantBulk(t, 2, 2)(stageSvc.BulkDelete([]int{openSt.ID, doingSt.ID, extraSt.ID, 9999}, map[int]int{doingSt.ID: doneSt.ID}))
		if got := getTask(t, tk.ID); got.Stage != doneSt.ID {
			t.Fatalf("task stage after delete = %d, want %d", got.Stage, doneSt.ID)
		}

		// ReorderStages enforces exact permutation and persists order.
		wantErr(t, stageSvc.ReorderStages(wf1ID, []int{openSt.ID}), ErrInvalidStageOrder)
		wantErr(t, stageSvc.ReorderStages(wf1ID, []int{openSt.ID, 9999}), ErrInvalidStageOrder)
		testdb.NoErr(t, stageSvc.ReorderStages(wf1ID, []int{doneSt.ID, openSt.ID}))
		if reordered, err := stageRepo.ByWorkflow(wf1ID, 0); err != nil || len(reordered) != 2 || reordered[0].ID != doneSt.ID || reordered[1].ID != openSt.ID {
			t.Fatalf("reordered stages = %+v err=%v", reordered, err)
		}
	})

	t.Run("task bulk transfer, workflow switch, and assignees", func(t *testing.T) {
		if got, err := taskSvc.ListAssignees(); err != nil || got == nil || len(got) != 0 {
			t.Fatalf("empty ListAssignees = %v (err=%v)", got, err)
		}

		wf1ID, wf1Stages := newWorkflow(t)
		wf2ID, wf2Stages := newWorkflow(t)
		wf1Open, wf1Doing, wf1Done := wf1Stages[0].ID, wf1Stages[1].ID, wf1Stages[2].ID
		wf2Open, wf2Doing := wf2Stages[0].ID, wf2Stages[1].ID
		proj1ID, cl1 := newProject(t, wf1ID)
		_, cl2 := newProject(t, wf2ID)

		t1 := newTask(t, cl1, wf1Doing, "Task A", "alice smith")
		t2 := newTask(t, cl1, wf1Done, "Task B", "  contractor bob  ")
		doneAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
		testdb.MustExec(t, db, "UPDATE task SET timeCompleted = ? WHERE id = ?", "2026-03-01T10:00:00Z", t2.ID)

		// BulkUpdate: bad timestamp errors, unknown keys skip, valid RFC3339 normalizes to UTC.
		wantErr(t, errOf(taskSvc.BulkUpdate([]int{t1.ID}, map[string]any{"TimePlannedStart": "bad-date"})), ErrInvalidTimestamp)
		wantBulk(t, 0, 1)(taskSvc.BulkUpdate([]int{t1.ID, t1.ID}, map[string]any{"IgnoredKey": "x"}))
		wantBulk(t, 1, 1)(taskSvc.BulkUpdate([]int{t1.ID, t1.ID, 9999}, map[string]any{
			"Priority":         "High",
			"TimePlannedStart": "2026-08-22T23:59:59.999+02:00",
		}))
		var storedStart string
		testdb.NoErr(t, db.QueryRow("SELECT timePlannedStart FROM task WHERE id = ?", t1.ID).Scan(&storedStart))
		if storedStart != "2026-08-22T21:59:59Z" {
			t.Fatalf("storedStart = %q", storedStart)
		}

		// BulkCopy: duplicate appends " (copy)" & keeps historical doneAt; cross-workflow non-done clears it.
		sameCopy, err := taskSvc.BulkCopy([]int{t2.ID, 9999}, nil, nil, false)
		wantBulk(t, 1, 1)(sameCopy.BulkResult, err)
		if len(sameCopy.NewIDs) != 1 {
			t.Fatalf("sameCopy NewIDs = %v", sameCopy.NewIDs)
		}
		if dup := getTask(t, sameCopy.NewIDs[0]); dup.Name != "Task B (copy)" || dup.TimeCompleted == nil || !dup.TimeCompleted.Equal(doneAt) {
			t.Fatalf("duplicate = %+v", dup)
		}
		crossCopy, err := taskSvc.BulkCopy([]int{t2.ID}, &cl2, &wf2Doing, false)
		wantBulk(t, 1, 0)(crossCopy.BulkResult, err)
		if len(crossCopy.NewIDs) != 1 {
			t.Fatalf("crossCopy NewIDs = %v", crossCopy.NewIDs)
		}
		if cross := getTask(t, crossCopy.NewIDs[0]); cross.Name != "Task B" || cross.Checklist != cl2 || cross.Stage != wf2Doing || cross.TimeCompleted != nil {
			t.Fatalf("cross copy = %+v", cross)
		}

		// BulkMove guards + relocation, and BulkDelete dedupe/missing counts.
		for _, tc := range []struct {
			cl    int
			stage *int
			want  error
		}{
			{0, nil, ErrDestinationChecklistRequired},
			{cl2, nil, ErrDestinationStageRequired},
			{cl2, &wf1Open, ErrInvalidDestinationStage},
		} {
			wantErr(t, errOf(taskSvc.BulkMove([]int{t1.ID}, tc.cl, tc.stage)), tc.want)
		}
		wantBulk(t, 1, 1)(taskSvc.BulkMove([]int{t1.ID, 9999}, cl2, &wf2Doing))
		if moved := getTask(t, t1.ID); moved.Checklist != cl2 || moved.Stage != wf2Doing {
			t.Fatalf("moved = %+v", moved)
		}
		wantBulk(t, 1, 1)(taskSvc.BulkDelete([]int{crossCopy.NewIDs[0], crossCopy.NewIDs[0], 9999}))

		// SwitchProjectWorkflow rejects bad mapping, maps specified stages, falls back unmapped to open.
		wantErr(t, errOf(projSvc.SwitchProjectWorkflow(proj1ID, wf2ID, map[int]int{wf1Done: wf1Open})), ErrInvalidStageMapping)
		unmapped := newTask(t, cl1, wf1Doing, "Unmapped", "Contractor Bob")
		wantBulk(t, 3, 0)(projSvc.SwitchProjectWorkflow(proj1ID, wf2ID, map[int]int{wf1Done: wf2Doing}))
		projAfter, err := projRepo.FindOne(proj1ID)
		testdb.NoErr(t, err)
		if projAfter.Workflow != wf2ID || getTask(t, t2.ID).Stage != wf2Doing || getTask(t, unmapped.ID).Stage != wf2Open {
			t.Fatalf("post-switch: wf=%d t2=%d unmapped=%d", projAfter.Workflow, getTask(t, t2.ID).Stage, getTask(t, unmapped.ID).Stage)
		}

		// ListAssignees: user spelling wins on case collisions, trims, excludes blanks/NULL, sorts.
		testdb.MustExec(t, db, `INSERT INTO user (email, name, password_hash) VALUES
			('a@example.invalid', '  Alice Smith  ', 'x'), ('d@example.invalid', 'devon', 'x'), ('b@example.invalid', '   ', 'x');`)
		blankTk := newTask(t, cl2, wf2Open, "blank-task", "   ")
		nullTk := newTask(t, cl2, wf2Open, "null-task", "")
		testdb.MustExec(t, db, "UPDATE task SET assignee = NULL WHERE id = ?", nullTk.ID)
		_ = blankTk
		newTask(t, cl2, wf2Open, "devon-task", "Devon")
		gotAssignees, err := taskSvc.ListAssignees()
		testdb.NoErr(t, err)
		if want := []string{"Alice Smith", "Contractor Bob", "devon"}; !slices.Equal(gotAssignees, want) {
			t.Fatalf("ListAssignees = %v, want %v", gotAssignees, want)
		}
	})
}
