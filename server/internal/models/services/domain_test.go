package services

import (
	"errors"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

func TestWorkflowAndStageInvariants(t *testing.T) {
	db := openTestDB(t)
	wfRepo := &repos.WorkflowRepo{DB: db}
	stageRepo := &repos.StageRepo{DB: db}
	projRepo := &repos.ProjectRepo{DB: db}
	clRepo := &repos.ChecklistRepo{DB: db}
	taskRepo := &repos.TaskRepo{DB: db}
	typeRepo := &repos.TaskTypeRepo{DB: db}
	folderRepo := &repos.ProjectFolderRepo{DB: db}

	wfSvc := &WorkflowService{WorkflowRepo: wfRepo, ProjectRepo: projRepo, StageRepo: stageRepo}
	stageSvc := &StageService{StageRepo: stageRepo}
	projSvc := &ProjectService{ProjectRepo: projRepo, TaskRepo: taskRepo, ChecklistRepo: clRepo, WorkflowRepo: wfRepo, StageRepo: stageRepo, FolderRepo: folderRepo}
	taskSvc := &TaskService{TaskRepo: taskRepo, TaskTypeRepo: typeRepo, StageRepo: stageRepo}

	// CreateWorkflow seeds open/doing/done stages; BulkDuplicateWorkflows clones them.
	wf1ID, err := wfSvc.CreateWorkflow()
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	dupRes, err := wfSvc.BulkDuplicateWorkflows([]int{int(wf1ID), 9999})
	if err != nil || dupRes.Success != 1 || dupRes.Skipped != 1 || len(dupRes.NewIDs) != 1 {
		t.Fatalf("BulkDuplicateWorkflows: res=%+v err=%v", dupRes, err)
	}
	wf2ID := dupRes.NewIDs[0]

	// Attach a project to wf1 so wf1 is in use while wf2 is unused.
	projID, err := projSvc.CreateProject(int(wf1ID), 0)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if _, err := wfSvc.DeleteWorkflow(int(wf1ID)); !errors.Is(err, ErrWorkflowInUse) {
		t.Fatalf("DeleteWorkflow in-use: got %v, want ErrWorkflowInUse", err)
	}
	delRes, err := wfSvc.BulkDeleteWorkflows([]int{int(wf1ID), wf2ID, wf2ID, 9999})
	if err != nil || delRes.Success != 1 || delRes.Skipped != 2 {
		t.Fatalf("BulkDeleteWorkflows: res=%+v err=%v, want success=1 skipped=2", delRes, err)
	}

	stages, err := stageRepo.ByWorkflow(int(wf1ID), 0)
	if err != nil || len(stages) != 3 {
		t.Fatalf("stages for wf1: len=%d err=%v", len(stages), err)
	}
	openSt, doingSt, doneSt := stages[0], stages[1], stages[2]

	// CreateStage rejects "open" and defaults "" to "doing".
	if _, err := stageSvc.CreateStage(int(wf1ID), "open"); !errors.Is(err, ErrInvalidStageType) {
		t.Fatalf("CreateStage(open): got %v, want ErrInvalidStageType", err)
	}
	extraSt, err := stageSvc.CreateStage(int(wf1ID), "")
	if err != nil || extraSt.Type != "doing" {
		t.Fatalf("CreateStage(''): stage=%+v err=%v", extraSt, err)
	}

	// UpdateStage rejects invalid color and pins Type so open cannot be mutated.
	bad := openSt
	bad.Color = "neon-invalid"
	if _, err := stageSvc.UpdateStage(&bad); !errors.Is(err, ErrInvalidStageColor) {
		t.Fatalf("UpdateStage bad color: got %v, want ErrInvalidStageColor", err)
	}
	pinCheck := openSt
	pinCheck.Name = "Renamed Open"
	pinCheck.Type = "done"
	if _, err := stageSvc.UpdateStage(&pinCheck); err != nil {
		t.Fatalf("UpdateStage: %v", err)
	}
	reloadedOpen, err := stageRepo.FindOne(openSt.ID)
	if err != nil || reloadedOpen.Type != "open" || reloadedOpen.Name != "Renamed Open" {
		t.Fatalf("UpdateStage mutated type or lost name: stage=%+v err=%v", reloadedOpen, err)
	}

	// BulkSetType skips open + missing stages and persists new type on non-open stages.
	setRes, err := stageSvc.BulkSetType([]int{openSt.ID, extraSt.ID, 9999}, "todo")
	if err != nil || setRes.Success != 1 || setRes.Skipped != 2 {
		t.Fatalf("BulkSetType: res=%+v err=%v", setRes, err)
	}
	if reloadedExtra, err := stageRepo.FindOne(extraSt.ID); err != nil || reloadedExtra.Type != "todo" {
		t.Fatalf("extraSt after BulkSetType: stage=%+v err=%v, want type=todo", reloadedExtra, err)
	}

	// Put a task on doingSt to test DeleteStage / BulkDelete task-move guards.
	checklists, err := clRepo.InProject(int(projID))
	if err != nil || len(checklists) == 0 {
		t.Fatalf("InProject checklists: len=%d err=%v", len(checklists), err)
	}
	task, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
		Task: models.Task{Name: "t1", Body: "[]", Checklist: checklists[0].ID, Stage: doingSt.ID, Priority: "Medium"},
	})
	if err != nil {
		t.Fatalf("CreateChecklistTask: %v", err)
	}
	if _, err := stageSvc.DeleteStage(openSt.ID, nil); !errors.Is(err, ErrCannotDeleteOpenStage) {
		t.Fatalf("DeleteStage(open): got %v, want ErrCannotDeleteOpenStage", err)
	}
	if _, err := stageSvc.DeleteStage(doingSt.ID, nil); !errors.Is(err, ErrStageHasTasks) {
		t.Fatalf("DeleteStage with tasks & no dest: got %v, want ErrStageHasTasks", err)
	}
	// BulkDelete rejects moving into a stage being deleted or nonexistent, then succeeds with valid dest.
	if _, err := stageSvc.BulkDelete([]int{doingSt.ID, extraSt.ID}, map[int]int{doingSt.ID: extraSt.ID}); !errors.Is(err, ErrInvalidMoveDestination) {
		t.Fatalf("BulkDelete dest being deleted: got %v, want ErrInvalidMoveDestination", err)
	}
	if _, err := stageSvc.BulkDelete([]int{doingSt.ID}, map[int]int{doingSt.ID: 9999}); !errors.Is(err, ErrInvalidMoveDestination) {
		t.Fatalf("BulkDelete missing dest: got %v, want ErrInvalidMoveDestination", err)
	}
	bdRes, err := stageSvc.BulkDelete([]int{openSt.ID, doingSt.ID, extraSt.ID, 9999}, map[int]int{doingSt.ID: doneSt.ID})
	if err != nil || bdRes.Success != 2 || bdRes.Skipped != 2 {
		t.Fatalf("BulkDelete valid: res=%+v err=%v", bdRes, err)
	}
	if movedTask, err := taskSvc.GetTask(task.ID); err != nil || movedTask.Stage != doneSt.ID {
		t.Fatalf("task after stage delete: task=%+v err=%v, want stage=%d", movedTask, err, doneSt.ID)
	}

	// ReorderStages requires an exact permutation and persists the new order.
	if err := stageSvc.ReorderStages(int(wf1ID), []int{openSt.ID}); !errors.Is(err, ErrInvalidStageOrder) {
		t.Fatalf("ReorderStages partial: got %v, want ErrInvalidStageOrder", err)
	}
	if err := stageSvc.ReorderStages(int(wf1ID), []int{openSt.ID, 9999}); !errors.Is(err, ErrInvalidStageOrder) {
		t.Fatalf("ReorderStages foreign id: got %v, want ErrInvalidStageOrder", err)
	}
	if err := stageSvc.ReorderStages(int(wf1ID), []int{doneSt.ID, openSt.ID}); err != nil {
		t.Fatalf("ReorderStages valid: %v", err)
	}
	reordered, err := stageRepo.ByWorkflow(int(wf1ID), 0)
	if err != nil || len(reordered) != 2 || reordered[0].ID != doneSt.ID || reordered[1].ID != openSt.ID {
		t.Fatalf("reordered stages = %+v (err=%v), want [%d, %d]", reordered, err, doneSt.ID, openSt.ID)
	}
}

func TestTaskBulkTransferAndWorkflowSwitch(t *testing.T) {
	db := openTestDB(t)
	wfRepo := &repos.WorkflowRepo{DB: db}
	stageRepo := &repos.StageRepo{DB: db}
	projRepo := &repos.ProjectRepo{DB: db}
	clRepo := &repos.ChecklistRepo{DB: db}
	taskRepo := &repos.TaskRepo{DB: db}
	typeRepo := &repos.TaskTypeRepo{DB: db}
	folderRepo := &repos.ProjectFolderRepo{DB: db}

	wfSvc := &WorkflowService{WorkflowRepo: wfRepo, ProjectRepo: projRepo, StageRepo: stageRepo}
	projSvc := &ProjectService{ProjectRepo: projRepo, TaskRepo: taskRepo, ChecklistRepo: clRepo, WorkflowRepo: wfRepo, StageRepo: stageRepo, FolderRepo: folderRepo}
	taskSvc := &TaskService{TaskRepo: taskRepo, TaskTypeRepo: typeRepo, StageRepo: stageRepo}

	wf1ID, err := wfSvc.CreateWorkflow()
	if err != nil {
		t.Fatalf("CreateWorkflow 1: %v", err)
	}
	wf2ID, err := wfSvc.CreateWorkflow()
	if err != nil {
		t.Fatalf("CreateWorkflow 2: %v", err)
	}
	wf1Stages, err := stageRepo.ByWorkflow(int(wf1ID), 0)
	if err != nil || len(wf1Stages) < 3 {
		t.Fatalf("wf1 stages: len=%d err=%v", len(wf1Stages), err)
	}
	wf2Stages, err := stageRepo.ByWorkflow(int(wf2ID), 0)
	if err != nil || len(wf2Stages) < 2 {
		t.Fatalf("wf2 stages: len=%d err=%v", len(wf2Stages), err)
	}
	wf1Open, wf1Doing, wf1Done := wf1Stages[0].ID, wf1Stages[1].ID, wf1Stages[2].ID
	wf2Open, wf2Doing := wf2Stages[0].ID, wf2Stages[1].ID

	proj1ID, err := projSvc.CreateProject(int(wf1ID), 0)
	if err != nil {
		t.Fatalf("CreateProject 1: %v", err)
	}
	proj2ID, err := projSvc.CreateProject(int(wf2ID), 0)
	if err != nil {
		t.Fatalf("CreateProject 2: %v", err)
	}
	cl1s, err := clRepo.InProject(int(proj1ID))
	if err != nil || len(cl1s) == 0 {
		t.Fatalf("cl1s: len=%d err=%v", len(cl1s), err)
	}
	cl2s, err := clRepo.InProject(int(proj2ID))
	if err != nil || len(cl2s) == 0 {
		t.Fatalf("cl2s: len=%d err=%v", len(cl2s), err)
	}
	cl1, cl2 := cl1s[0].ID, cl2s[0].ID

	t1, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
		Task: models.Task{Name: "Task A", Body: "[]", Checklist: cl1, Stage: wf1Doing, Priority: "Medium"},
	})
	if err != nil {
		t.Fatalf("create t1: %v", err)
	}
	doneAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	t2, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
		Task: models.Task{Name: "Task B", Body: "[]", Checklist: cl1, Stage: wf1Done, Priority: "Low"},
	})
	if err != nil {
		t.Fatalf("create t2: %v", err)
	}
	// Backdate t2's completion date so BulkCopy verifies it preserves the
	// historical timestamp instead of letting the insert trigger stamp `now`.
	if _, err := db.Exec("UPDATE task SET timeCompleted = ? WHERE id = ?", "2026-03-01T10:00:00Z", t2.ID); err != nil {
		t.Fatalf("backdate t2 timeCompleted: %v", err)
	}

	// BulkUpdate: invalid timestamp errors, unknown keys skip, valid timestamp normalizes to UTC.
	if _, err := taskSvc.BulkUpdate([]int{t1.ID}, map[string]any{"TimePlannedStart": "bad-date"}); !errors.Is(err, ErrInvalidTimestamp) {
		t.Fatalf("BulkUpdate bad timestamp: got %v, want ErrInvalidTimestamp", err)
	}
	if res, err := taskSvc.BulkUpdate([]int{t1.ID, t1.ID}, map[string]any{"IgnoredKey": "x"}); err != nil || res.Skipped != 1 || res.Success != 0 {
		t.Fatalf("BulkUpdate unknown keys: res=%+v err=%v", res, err)
	}
	updRes, err := taskSvc.BulkUpdate([]int{t1.ID, t1.ID, 9999}, map[string]any{
		"Priority":         "High",
		"TimePlannedStart": "2026-08-22T23:59:59.999+02:00",
	})
	if err != nil || updRes.Success != 1 || updRes.Skipped != 1 {
		t.Fatalf("BulkUpdate valid: res=%+v err=%v", updRes, err)
	}
	var storedStart string
	if err := db.QueryRow("SELECT timePlannedStart FROM task WHERE id = ?", t1.ID).Scan(&storedStart); err != nil {
		t.Fatalf("query timePlannedStart: %v", err)
	}
	if storedStart != "2026-08-22T21:59:59Z" {
		t.Fatalf("normalized start = %q, want 2026-08-22T21:59:59Z", storedStart)
	}

	// BulkCopy: same-project duplicate appends " (copy)" and preserves timeCompleted on done stage;
	// cross-workflow copy to non-done stage clears timeCompleted and keeps original name.
	sameCopy, err := taskSvc.BulkCopy([]int{t2.ID, 9999}, nil, nil, false)
	if err != nil || sameCopy.Success != 1 || sameCopy.Skipped != 1 || len(sameCopy.NewIDs) != 1 {
		t.Fatalf("BulkCopy duplicate: res=%+v err=%v", sameCopy, err)
	}
	dupTask, err := taskSvc.GetTask(sameCopy.NewIDs[0])
	if err != nil || dupTask.Name != "Task B (copy)" || dupTask.TimeCompleted == nil || !dupTask.TimeCompleted.Equal(doneAt) {
		t.Fatalf("duplicate task mismatch: task=%+v err=%v", dupTask, err)
	}
	crossCopy, err := taskSvc.BulkCopy([]int{t2.ID}, &cl2, &wf2Doing, false)
	if err != nil || crossCopy.Success != 1 || len(crossCopy.NewIDs) != 1 {
		t.Fatalf("BulkCopy cross-project: res=%+v err=%v", crossCopy, err)
	}
	crossTask, err := taskSvc.GetTask(crossCopy.NewIDs[0])
	if err != nil || crossTask.Name != "Task B" || crossTask.Checklist != cl2 || crossTask.Stage != wf2Doing || crossTask.TimeCompleted != nil {
		t.Fatalf("cross-project copy mismatch: task=%+v err=%v", crossTask, err)
	}

	// BulkMove: requires checklistId, requires stageId across workflows, rejects foreign stageId, moves task cleanly.
	if _, err := taskSvc.BulkMove([]int{t1.ID}, 0, nil); !errors.Is(err, ErrDestinationChecklistRequired) {
		t.Fatalf("BulkMove checklistId=0: got %v", err)
	}
	if _, err := taskSvc.BulkMove([]int{t1.ID}, cl2, nil); !errors.Is(err, ErrDestinationStageRequired) {
		t.Fatalf("BulkMove cross-workflow without stage: got %v", err)
	}
	if _, err := taskSvc.BulkMove([]int{t1.ID}, cl2, &wf1Open); !errors.Is(err, ErrInvalidDestinationStage) {
		t.Fatalf("BulkMove foreign stage: got %v", err)
	}
	if mvRes, err := taskSvc.BulkMove([]int{t1.ID, 9999}, cl2, &wf2Doing); err != nil || mvRes.Success != 1 || mvRes.Skipped != 1 {
		t.Fatalf("BulkMove valid: res=%+v err=%v", mvRes, err)
	}
	if movedT1, err := taskSvc.GetTask(t1.ID); err != nil || movedT1.Checklist != cl2 || movedT1.Stage != wf2Doing {
		t.Fatalf("t1 after BulkMove: task=%+v err=%v, want checklist=%d stage=%d", movedT1, err, cl2, wf2Doing)
	}

	// BulkDelete dedupes and counts missing as skipped.
	if delRes, err := taskSvc.BulkDelete([]int{crossTask.ID, crossTask.ID, 9999}); err != nil || delRes.Success != 1 || delRes.Skipped != 1 {
		t.Fatalf("BulkDelete: res=%+v err=%v", delRes, err)
	}

	// ProjectService.SwitchProjectWorkflow: rejects invalid mapping, maps specified stages,
	// and falls back unmapped tasks to target workflow's open stage.
	if _, err := projSvc.SwitchProjectWorkflow(int(proj1ID), int(wf2ID), map[int]int{wf1Done: wf1Open}); !errors.Is(err, ErrInvalidStageMapping) {
		t.Fatalf("SwitchProjectWorkflow bad target: got %v, want ErrInvalidStageMapping", err)
	}
	unmapped, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
		Task: models.Task{Name: "Unmapped", Body: "[]", Checklist: cl1, Stage: wf1Doing, Priority: "Medium"},
	})
	if err != nil {
		t.Fatalf("create unmapped: %v", err)
	}
	if swRes, err := projSvc.SwitchProjectWorkflow(int(proj1ID), int(wf2ID), map[int]int{wf1Done: wf2Doing}); err != nil || swRes.Success != 3 {
		t.Fatalf("SwitchProjectWorkflow: res=%+v err=%v, want success=3", swRes, err)
	}
	projAfter, err := projRepo.FindOne(int(proj1ID))
	if err != nil {
		t.Fatalf("FindOne project after switch: %v", err)
	}
	t2After, err := taskSvc.GetTask(t2.ID)
	if err != nil {
		t.Fatalf("GetTask t2 after switch: %v", err)
	}
	unmappedAfter, err := taskSvc.GetTask(unmapped.ID)
	if err != nil {
		t.Fatalf("GetTask unmapped after switch: %v", err)
	}
	if projAfter.Workflow != int(wf2ID) || t2After.Stage != wf2Doing || unmappedAfter.Stage != wf2Open {
		t.Fatalf("post-switch state: wf=%d t2.Stage=%d unmapped.Stage=%d", projAfter.Workflow, t2After.Stage, unmappedAfter.Stage)
	}
}
