package services

import (
	"reflect"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestDomainInvariants(t *testing.T) {
	db := testdb.Open(t, 0)
	wfRepo := &repos.WorkflowRepo{DB: db}
	stageRepo := &repos.StageRepo{DB: db}
	projRepo := &repos.ProjectRepo{DB: db}
	clRepo := &repos.ChecklistRepo{DB: db}
	taskRepo := &repos.TaskRepo{DB: db}
	typeRepo := &repos.TaskTypeRepo{DB: db}
	folderRepo := &repos.ProjectFolderRepo{DB: db}
	authRepo := &repos.AuthRepo{DB: db}

	wfSvc := &WorkflowService{WorkflowRepo: wfRepo, ProjectRepo: projRepo, StageRepo: stageRepo}
	stageSvc := &StageService{StageRepo: stageRepo}
	projSvc := &ProjectService{ProjectRepo: projRepo, TaskRepo: taskRepo, ChecklistRepo: clRepo, WorkflowRepo: wfRepo, StageRepo: stageRepo, FolderRepo: folderRepo}
	taskSvc := &TaskService{TaskRepo: taskRepo, TaskTypeRepo: typeRepo, StageRepo: stageRepo, AuthRepo: authRepo}

	newWorkflow := func() (int, []models.Stage) {
		t.Helper()
		id, err := wfSvc.CreateWorkflow()
		noErr(t, err)
		stages, err := stageRepo.ByWorkflow(int(id), 0)
		noErr(t, err)
		return int(id), stages
	}
	newProject := func(wfID int) (int, int) {
		t.Helper()
		pid, err := projSvc.CreateProject(wfID, 0)
		noErr(t, err)
		cls, err := clRepo.InProject(int(pid))
		noErr(t, err)
		return int(pid), cls[0].ID
	}
	newTask := func(clID, stageID int, name, assignee string) *models.ChecklistTask {
		t.Helper()
		tk, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
			Task: models.Task{Name: name, Body: "[]", Checklist: clID, Stage: stageID, Priority: "Medium", Assignee: assignee},
		})
		noErr(t, err)
		return tk
	}

	t.Run("workflows and stages", func(t *testing.T) {
		wf1ID, stages := newWorkflow()
		openSt, doingSt, doneSt := stages[0], stages[1], stages[2]

		// BulkDuplicateWorkflows clones stages with matching types/order.
		dupRes, err := wfSvc.BulkDuplicateWorkflows([]int{wf1ID, 9999})
		noErr(t, err)
		if dupRes.Success != 1 || dupRes.Skipped != 1 || len(dupRes.NewIDs) != 1 {
			t.Fatalf("BulkDuplicateWorkflows = %+v", dupRes)
		}
		wf2ID := dupRes.NewIDs[0]
		clonedStages, err := stageRepo.ByWorkflow(wf2ID, 0)
		noErr(t, err)
		if len(clonedStages) != 3 || clonedStages[0].Type != "open" || clonedStages[1].Type != "doing" || clonedStages[2].Type != "done" {
			t.Fatalf("cloned stages = %+v", clonedStages)
		}

		// In-use workflow cannot be deleted; BulkDeleteWorkflows skips it + nonexistent and deletes unused.
		_, clID := newProject(wf1ID)
		_, err = wfSvc.DeleteWorkflow(wf1ID)
		wantErr(t, err, ErrWorkflowInUse)
		delRes, err := wfSvc.BulkDeleteWorkflows([]int{wf1ID, wf2ID, wf2ID, 9999})
		noErr(t, err)
		if delRes.Success != 1 || delRes.Skipped != 2 {
			t.Fatalf("BulkDeleteWorkflows = %+v, want success=1 skipped=2", delRes)
		}

		// Stage creation, color guard, type pinning on UpdateStage, and BulkSetType open-skip.
		_, err = stageSvc.CreateStage(wf1ID, "open")
		wantErr(t, err, ErrInvalidStageType)
		extraSt, err := stageSvc.CreateStage(wf1ID, "")
		noErr(t, err)
		if extraSt.Type != "doing" {
			t.Fatalf("default stage type = %q, want doing", extraSt.Type)
		}

		bad := openSt
		bad.Color = "neon-invalid"
		_, err = stageSvc.UpdateStage(&bad)
		wantErr(t, err, ErrInvalidStageColor)
		pinCheck := openSt
		pinCheck.Name, pinCheck.Type = "Renamed Open", "done"
		_, err = stageSvc.UpdateStage(&pinCheck)
		noErr(t, err)
		if got, err := stageRepo.FindOne(openSt.ID); err != nil || got.Type != "open" || got.Name != "Renamed Open" {
			t.Fatalf("UpdateStage: stage=%+v err=%v", got, err)
		}

		setRes, err := stageSvc.BulkSetType([]int{openSt.ID, extraSt.ID, 9999}, "todo")
		noErr(t, err)
		if setRes.Success != 1 || setRes.Skipped != 2 {
			t.Fatalf("BulkSetType = %+v", setRes)
		}
		if got, err := stageRepo.FindOne(extraSt.ID); err != nil || got.Type != "todo" {
			t.Fatalf("extraSt after BulkSetType: %+v err=%v", got, err)
		}

		// DeleteStage / BulkDelete: protect open, require valid destination for tasks, relocate tasks.
		tk := newTask(clID, doingSt.ID, "t1", "")
		_, err = stageSvc.DeleteStage(openSt.ID, nil)
		wantErr(t, err, ErrCannotDeleteOpenStage)
		_, err = stageSvc.DeleteStage(doingSt.ID, nil)
		wantErr(t, err, ErrStageHasTasks)
		_, err = stageSvc.BulkDelete([]int{doingSt.ID, extraSt.ID}, map[int]int{doingSt.ID: extraSt.ID})
		wantErr(t, err, ErrInvalidMoveDestination)
		_, err = stageSvc.BulkDelete([]int{doingSt.ID}, map[int]int{doingSt.ID: 9999})
		wantErr(t, err, ErrInvalidMoveDestination)

		bdRes, err := stageSvc.BulkDelete([]int{openSt.ID, doingSt.ID, extraSt.ID, 9999}, map[int]int{doingSt.ID: doneSt.ID})
		noErr(t, err)
		if bdRes.Success != 2 || bdRes.Skipped != 2 {
			t.Fatalf("BulkDelete = %+v", bdRes)
		}
		if got, err := taskSvc.GetTask(tk.ID); err != nil || got.Stage != doneSt.ID {
			t.Fatalf("task after stage delete: %+v err=%v", got, err)
		}

		// ReorderStages requires an exact permutation and persists order.
		wantErr(t, stageSvc.ReorderStages(wf1ID, []int{openSt.ID}), ErrInvalidStageOrder)
		wantErr(t, stageSvc.ReorderStages(wf1ID, []int{openSt.ID, 9999}), ErrInvalidStageOrder)
		noErr(t, stageSvc.ReorderStages(wf1ID, []int{doneSt.ID, openSt.ID}))
		reordered, err := stageRepo.ByWorkflow(wf1ID, 0)
		noErr(t, err)
		if len(reordered) != 2 || reordered[0].ID != doneSt.ID || reordered[1].ID != openSt.ID {
			t.Fatalf("reordered stages = %+v", reordered)
		}
	})

	t.Run("task bulk transfer, workflow switch, and assignees", func(t *testing.T) {
		// Empty assignees before seeding users or task assignees.
		if got, err := taskSvc.ListAssignees(); err != nil || got == nil || len(got) != 0 {
			t.Fatalf("empty ListAssignees = %v (err=%v)", got, err)
		}

		wf1ID, wf1Stages := newWorkflow()
		wf2ID, wf2Stages := newWorkflow()
		wf1Open, wf1Doing, wf1Done := wf1Stages[0].ID, wf1Stages[1].ID, wf1Stages[2].ID
		wf2Open, wf2Doing := wf2Stages[0].ID, wf2Stages[1].ID

		proj1ID, cl1 := newProject(wf1ID)
		_, cl2 := newProject(wf2ID)

		t1 := newTask(cl1, wf1Doing, "Task A", "alice smith")
		t2 := newTask(cl1, wf1Done, "Task B", "  contractor bob  ")
		doneAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
		mustExec(t, db, "UPDATE task SET timeCompleted = ? WHERE id = ?", "2026-03-01T10:00:00Z", t2.ID)

		// BulkUpdate: rejects bad timestamp, skips unknown keys, normalizes valid RFC3339 to UTC.
		_, err := taskSvc.BulkUpdate([]int{t1.ID}, map[string]any{"TimePlannedStart": "bad-date"})
		wantErr(t, err, ErrInvalidTimestamp)
		if res, err := taskSvc.BulkUpdate([]int{t1.ID, t1.ID}, map[string]any{"IgnoredKey": "x"}); err != nil || res.Skipped != 1 || res.Success != 0 {
			t.Fatalf("BulkUpdate unknown keys = %+v err=%v", res, err)
		}
		updRes, err := taskSvc.BulkUpdate([]int{t1.ID, t1.ID, 9999}, map[string]any{
			"Priority":         "High",
			"TimePlannedStart": "2026-08-22T23:59:59.999+02:00",
		})
		noErr(t, err)
		if updRes.Success != 1 || updRes.Skipped != 1 {
			t.Fatalf("BulkUpdate = %+v", updRes)
		}
		var storedStart string
		noErr(t, db.QueryRow("SELECT timePlannedStart FROM task WHERE id = ?", t1.ID).Scan(&storedStart))
		if storedStart != "2026-08-22T21:59:59Z" {
			t.Fatalf("storedStart = %q", storedStart)
		}

		// BulkCopy: duplicate appends " (copy)" & preserves historical doneAt; cross-workflow to non-done clears it.
		sameCopy, err := taskSvc.BulkCopy([]int{t2.ID, 9999}, nil, nil, false)
		noErr(t, err)
		if sameCopy.Success != 1 || sameCopy.Skipped != 1 || len(sameCopy.NewIDs) != 1 {
			t.Fatalf("BulkCopy duplicate = %+v", sameCopy)
		}
		if dup, err := taskSvc.GetTask(sameCopy.NewIDs[0]); err != nil || dup.Name != "Task B (copy)" || dup.TimeCompleted == nil || !dup.TimeCompleted.Equal(doneAt) {
			t.Fatalf("duplicate task = %+v err=%v", dup, err)
		}
		crossCopy, err := taskSvc.BulkCopy([]int{t2.ID}, &cl2, &wf2Doing, false)
		noErr(t, err)
		if cross, err := taskSvc.GetTask(crossCopy.NewIDs[0]); err != nil || cross.Name != "Task B" || cross.Checklist != cl2 || cross.Stage != wf2Doing || cross.TimeCompleted != nil {
			t.Fatalf("cross copy = %+v err=%v", cross, err)
		}

		// BulkMove: guards checklist/stage across workflows and persists destination.
		_, err = taskSvc.BulkMove([]int{t1.ID}, 0, nil)
		wantErr(t, err, ErrDestinationChecklistRequired)
		_, err = taskSvc.BulkMove([]int{t1.ID}, cl2, nil)
		wantErr(t, err, ErrDestinationStageRequired)
		_, err = taskSvc.BulkMove([]int{t1.ID}, cl2, &wf1Open)
		wantErr(t, err, ErrInvalidDestinationStage)
		mvRes, err := taskSvc.BulkMove([]int{t1.ID, 9999}, cl2, &wf2Doing)
		noErr(t, err)
		if mvRes.Success != 1 || mvRes.Skipped != 1 {
			t.Fatalf("BulkMove = %+v", mvRes)
		}
		if moved, err := taskSvc.GetTask(t1.ID); err != nil || moved.Checklist != cl2 || moved.Stage != wf2Doing {
			t.Fatalf("moved task = %+v err=%v", moved, err)
		}

		// SwitchProjectWorkflow: rejects invalid mapping, applies mapped stages, falls back unmapped to open.
		_, err = projSvc.SwitchProjectWorkflow(proj1ID, wf2ID, map[int]int{wf1Done: wf1Open})
		wantErr(t, err, ErrInvalidStageMapping)
		unmapped := newTask(cl1, wf1Doing, "Unmapped", "Contractor Bob")
		swRes, err := projSvc.SwitchProjectWorkflow(proj1ID, wf2ID, map[int]int{wf1Done: wf2Doing})
		noErr(t, err)
		if swRes.Success != 3 {
			t.Fatalf("SwitchProjectWorkflow = %+v, want success=3", swRes)
		}
		projAfter, err := projRepo.FindOne(proj1ID)
		noErr(t, err)
		t2After, err := taskSvc.GetTask(t2.ID)
		noErr(t, err)
		unmappedAfter, err := taskSvc.GetTask(unmapped.ID)
		noErr(t, err)
		if projAfter.Workflow != wf2ID || t2After.Stage != wf2Doing || unmappedAfter.Stage != wf2Open {
			t.Fatalf("post-switch: wf=%d t2.Stage=%d unmapped.Stage=%d", projAfter.Workflow, t2After.Stage, unmappedAfter.Stage)
		}

		// ListAssignees: user spelling wins on case collisions, trims, excludes blanks/NULL, sorts case-insensitively.
		mustExec(t, db, `INSERT INTO user (email, name, password_hash) VALUES
			('a@example.invalid', '  Alice Smith  ', 'x'),
			('d@example.invalid', 'devon', 'x'),
			('b@example.invalid', '   ', 'x');`)
		newTask(cl2, wf2Open, "blank-task", "   ")
		mustExec(t, db, "UPDATE task SET assignee = NULL WHERE id = ?", crossCopy.NewIDs[0])
		newTask(cl2, wf2Open, "devon-task", "Devon")
		gotAssignees, err := taskSvc.ListAssignees()
		noErr(t, err)
		wantAssignees := []string{"Alice Smith", "Contractor Bob", "devon"}
		if !reflect.DeepEqual(gotAssignees, wantAssignees) {
			t.Fatalf("ListAssignees = %v, want %v", gotAssignees, wantAssignees)
		}
	})
}
