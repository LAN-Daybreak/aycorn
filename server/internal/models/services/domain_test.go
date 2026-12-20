package services

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestServices(t *testing.T) {
	db := testdb.Open(t, 0)
	t.Run("domain", func(t *testing.T) { testDomain(t, db) })
	t.Run("auth", func(t *testing.T) { testAuthService(t, db) })
	t.Run("multi-assignees", func(t *testing.T) { testTaskMultiAssignees(t) })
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
	newTask := func(clID, stageID int, name string, assignees ...string) *models.ChecklistTask {
		t.Helper()
		tk, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
			Task: models.Task{Name: name, Body: "[]", Checklist: clID, Stage: stageID, Priority: "Medium", Assignees: assignees},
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

	tk := newTask(clID, doingSt.ID, "t1")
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
	t2 := newTask(clA, aDone, "Task B", "  contractor bob  ", "Dana")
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
	if dup := getTask(dupID); dup.Name != "Task B (copy)" || dup.TimeCompleted == nil || dup.TimeCompleted.UTC().Format("2006-01-02T15:04:05Z") != "2026-03-01T10:00:00Z" || !slices.Equal(dup.Assignees, []string{"contractor bob", "Dana"}) {
		t.Fatalf("duplicate = %+v", dup)
	}
	crossCopy, err := taskSvc.BulkCopy([]int{t2.ID}, &clB, &bDoing, false)
	crossID := wantBulkID(1, 0, crossCopy, err)
	if cross := getTask(crossID); cross.Name != "Task B" || cross.Checklist != clB || cross.Stage != bDoing || cross.TimeCompleted != nil || !slices.Equal(cross.Assignees, []string{"contractor bob", "Dana"}) {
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

	// ListAssignees: user spelling wins on case collisions, trims, excludes blanks, sorts case-insensitively.
	testdb.MustExec(t, db, `INSERT INTO user (email, name, password_hash) VALUES
		('a@example.invalid', '  Alice Smith  ', 'x'), ('d@example.invalid', 'ben', 'x'), ('b@example.invalid', '   ', 'x');`)
	newTask(clB, bOpen, "blank-task", "   ", "")
	benTask := newTask(clB, bOpen, "ben-task", "Ben", "ben", "  ALICE SMITH ")
	if want := []string{"ben", "Alice Smith"}; !slices.Equal(benTask.Assignees, want) {
		t.Fatalf("normalized/canonicalized assignees = %v, want %v", benTask.Assignees, want)
	}
	gotAssignees, err := taskSvc.ListAssignees()
	testdb.NoErr(t, err)
	if want := []string{"Alice Smith", "ben", "contractor bob", "Dana"}; !slices.Equal(gotAssignees, want) {
		t.Fatalf("ListAssignees = %v, want %v", gotAssignees, want)
	}

	// 4. Per-project taskOrder JSON: new tasks get higher ranks (top of list),
	// manual reorder (full and filtered subset), validation, and lifecycle sync.
	wfOrd, stagesOrd := newWorkflow()
	ordOpen := stagesOrd[0].ID
	p1, cl1 := newProject(wfOrd)
	p2, cl2 := newProject(wfOrd)

	k1 := newTask(cl1, ordOpen, "First")
	k2 := newTask(cl1, ordOpen, "Second")
	k3 := newTask(cl1, ordOpen, "Third")
	kOther := newTask(cl2, ordOpen, "Other")

	// The project owns incoming links even when a source is filtered out or
	// belongs to another project. Generic links don't drive list grouping.
	relations := &repos.TaskRelationshipRepo{DB: db}
	testdb.NoErr(t, relations.Create(k2.ID, k1.ID, 2))
	testdb.NoErr(t, relations.Create(kOther.ID, k1.ID, 1))
	testdb.NoErr(t, relations.Create(k3.ID, k1.ID, 3))
	testdb.NoErr(t, relations.Create(k1.ID, kOther.ID, 2))
	testdb.MustExec(t, db, "UPDATE task SET stage = ? WHERE id = ?", stagesOrd[2].ID, k2.ID)
	details, err := projSvc.GetProjectDetails(p1, &repos.TaskFilters{SearchQuery: "First"})
	testdb.NoErr(t, err)
	wantLinks := []models.ProjectTaskLink{
		{FromTask: k2.ID, ToTask: k1.ID, Behavior: "subtask", IsDone: true},
		{FromTask: kOther.ID, ToTask: k1.ID, Behavior: "blocking"},
	}
	if len(details.Tasks) != 1 || !slices.Equal(details.TaskLinks, wantLinks) {
		t.Fatalf("filtered project has %d tasks and links %+v", len(details.Tasks), details.TaskLinks)
	}

	taskIDsOf := func(pid int) ([]int, map[int]int) {
		t.Helper()
		d, err := projSvc.GetProjectDetails(pid, &repos.TaskFilters{})
		testdb.NoErr(t, err)
		out := make([]int, len(d.Tasks))
		for i, tk := range d.Tasks {
			out[i] = tk.ID
		}
		ord, err := projSvc.ProjectRepo.GetTaskOrder(pid)
		testdb.NoErr(t, err)
		return out, ord
	}

	ids, ord := taskIDsOf(p1)
	if !slices.Equal(ids, []int{k3.ID, k2.ID, k1.ID}) {
		t.Fatalf("initial order = %v, want [%d %d %d]", ids, k3.ID, k2.ID, k1.ID)
	}
	if ord[k1.ID] != 0 || ord[k2.ID] != 1 || ord[k3.ID] != 2 {
		t.Fatalf("initial taskOrder ranks = %v, want 0/1/2", ord)
	}

	// Full reorder: move k1 to top -> [k1, k3, k2] with ranks 2, 1, 0.
	updatedOrd, err := projSvc.ReorderProjectTasks(p1, []int{k1.ID, k3.ID, k2.ID})
	testdb.NoErr(t, err)
	if updatedOrd[k1.ID] != 2 || updatedOrd[k3.ID] != 1 || updatedOrd[k2.ID] != 0 {
		t.Fatalf("reordered ranks = %v", updatedOrd)
	}
	ids, _ = taskIDsOf(p1)
	if !slices.Equal(ids, []int{k1.ID, k3.ID, k2.ID}) {
		t.Fatalf("after full reorder = %v, want [%d %d %d]", ids, k1.ID, k3.ID, k2.ID)
	}

	// Filtered subset reorder: swap only [k1, k2] -> k2 takes rank 2, k1 takes rank 0, k3 stays at 1.
	updatedOrd, err = projSvc.ReorderProjectTasks(p1, []int{k2.ID, k1.ID})
	testdb.NoErr(t, err)
	if updatedOrd[k2.ID] != 2 || updatedOrd[k3.ID] != 1 || updatedOrd[k1.ID] != 0 {
		t.Fatalf("partial reorder ranks = %v", updatedOrd)
	}
	ids, _ = taskIDsOf(p1)
	if !slices.Equal(ids, []int{k2.ID, k3.ID, k1.ID}) {
		t.Fatalf("after partial reorder = %v, want [%d %d %d]", ids, k2.ID, k3.ID, k1.ID)
	}

	// Validation: duplicates, foreign task, missing project.
	wantErr(t, errOf(projSvc.ReorderProjectTasks(p1, []int{k1.ID, k1.ID})), ErrInvalidTaskOrder)
	wantErr(t, errOf(projSvc.ReorderProjectTasks(p1, []int{kOther.ID})), ErrInvalidTaskOrder)
	wantErr(t, errOf(projSvc.ReorderProjectTasks(999999, []int{})), sql.ErrNoRows)

	// Lifecycle sync: copy adds copy to top; cross-project move removes from p1 and adds to top of p2; delete removes from p1.
	cpRes, err := taskSvc.BulkCopy([]int{k1.ID}, nil, nil, false)
	cpID := wantBulkID(1, 0, cpRes, err)
	ids, ord = taskIDsOf(p1)
	if ids[0] != cpID || ord[cpID] != 3 {
		t.Fatalf("after copy: ids=%v ord=%v, want cpID=%d at rank 3", ids, ord, cpID)
	}

	wantBulk(1, 0)(taskSvc.BulkMove([]int{k3.ID}, cl2, nil))
	_, ordP1 := taskIDsOf(p1)
	idsP2, ordP2 := taskIDsOf(p2)
	if _, stillInP1 := ordP1[k3.ID]; stillInP1 {
		t.Fatalf("moved task %d still present in p1 taskOrder: %v", k3.ID, ordP1)
	}
	if !slices.Equal(idsP2, []int{k3.ID, kOther.ID}) || ordP2[k3.ID] <= ordP2[kOther.ID] {
		t.Fatalf("p2 after move: ids=%v ord=%v", idsP2, ordP2)
	}

	deleted, err := taskSvc.DeleteTask(cpID)
	testdb.NoErr(t, err)
	if !deleted {
		t.Fatalf("DeleteTask(%d) = false", cpID)
	}
	_, ordP1 = taskIDsOf(p1)
	if _, stillPresent := ordP1[cpID]; stillPresent {
		t.Fatalf("deleted task %d still present in p1 taskOrder: %v", cpID, ordP1)
	}

	// Cross-project checklist changes through BulkUpdate (UpdateManyFields path,
	// then BulkUpdateTasks path with assignees) and single UpdateTask each move
	// the task out of p1's taskOrder and onto the top of p2's.
	kA := newTask(cl1, ordOpen, "Bulk fields")
	kB := newTask(cl1, ordOpen, "Bulk with assignees", "Zed")
	kC := newTask(cl1, ordOpen, "Single update")
	wantBulk(1, 0)(taskSvc.BulkUpdate([]int{kA.ID}, map[string]any{"Checklist": cl2}))
	wantBulk(1, 0)(taskSvc.BulkUpdate([]int{kB.ID}, map[string]any{"Checklist": cl2, "Assignees": []any{"Zed", "Yara"}}))
	kC.Checklist = cl2
	if ok, err := taskSvc.UpdateTask(kC); err != nil || !ok {
		t.Fatalf("UpdateTask cross-project = (%v, %v)", ok, err)
	}
	_, ordP1 = taskIDsOf(p1)
	idsP2, ordP2 = taskIDsOf(p2)
	for _, id := range []int{kA.ID, kB.ID, kC.ID} {
		if _, stillInP1 := ordP1[id]; stillInP1 {
			t.Fatalf("moved task %d still present in p1 taskOrder: %v", id, ordP1)
		}
	}
	if want := []int{kC.ID, kB.ID, kA.ID, k3.ID, kOther.ID}; !slices.Equal(idsP2, want) || len(ordP2) != len(want) {
		t.Fatalf("p2 after bulk/single moves: ids=%v ord=%v, want ids %v", idsP2, ordP2, want)
	}
	if got := getTask(kB.ID).Assignees; !slices.Equal(got, []string{"Zed", "Yara"}) {
		t.Fatalf("kB assignees after bulk move = %v, want [Zed Yara]", got)
	}
}

func testTaskMultiAssignees(t *testing.T) {
	db := testdb.Open(t, 0)
	wfRepo := &repos.WorkflowRepo{DB: db}
	stageRepo := &repos.StageRepo{DB: db}
	projRepo := &repos.ProjectRepo{DB: db}
	clRepo := &repos.ChecklistRepo{DB: db}
	taskRepo := &repos.TaskRepo{DB: db}
	authRepo := &repos.AuthRepo{DB: db}

	wfSvc := &WorkflowService{WorkflowRepo: wfRepo, ProjectRepo: projRepo, StageRepo: stageRepo}
	projSvc := &ProjectService{ProjectRepo: projRepo, TaskRepo: taskRepo, ChecklistRepo: clRepo, WorkflowRepo: wfRepo, StageRepo: stageRepo, FolderRepo: repos.NewProjectFolderRepo(db)}
	taskSvc := &TaskService{TaskRepo: taskRepo, TaskTypeRepo: &repos.TaskTypeRepo{DB: db}, StageRepo: stageRepo, ProjectRepo: projRepo, ChecklistRepo: clRepo, AuthRepo: authRepo}

	wfID, err := wfSvc.CreateWorkflow()
	testdb.NoErr(t, err)
	stages, err := stageRepo.ByWorkflow(int(wfID), 0)
	testdb.NoErr(t, err)
	openStage := stages[0].ID

	projID, err := projSvc.CreateProject(int(wfID), 0)
	testdb.NoErr(t, err)
	cls, err := clRepo.InProject(int(projID))
	testdb.NoErr(t, err)
	clID := cls[0].ID

	// Seed a user account so canonicalization prefers user spelling.
	testdb.MustExec(t, db, `INSERT INTO user (email, name, password_hash) VALUES ('alice@example.invalid', 'Alice', 'x');`)

	// Create task with duplicates, whitespace, empty strings, and mixed case.
	t1, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
		Task: models.Task{
			Name:      "Shared feature",
			Body:      "[]",
			Checklist: clID,
			Stage:     openStage,
			Priority:  "High",
			Assignees: []string{"  alice  ", "", "Bob", "ALICE", "   ", "bob", "Charlie"},
		},
	})
	testdb.NoErr(t, err)
	if want := []string{"Alice", "Bob", "Charlie"}; !slices.Equal(t1.Assignees, want) {
		t.Fatalf("t1.Assignees = %v, want %v", t1.Assignees, want)
	}

	// Create unassigned task and verify empty Assignees encodes as [] in JSON, never null.
	t2, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
		Task: models.Task{
			Name:      "Unassigned work",
			Body:      "[]",
			Checklist: clID,
			Stage:     openStage,
			Priority:  "Medium",
		},
	})
	testdb.NoErr(t, err)
	if t2.Assignees == nil || len(t2.Assignees) != 0 {
		t.Fatalf("t2.Assignees = %#v, want empty non-nil slice", t2.Assignees)
	}
	rawJSON, err := json.Marshal(t2)
	testdb.NoErr(t, err)
	if !strings.Contains(string(rawJSON), `"Assignees":[]`) {
		t.Fatalf("expected empty Assignees to encode as [], got %s", rawJSON)
	}

	// Update replaces assignee set cleanly.
	t1.Assignees = []string{"charlie", "Dana"}
	ok, err := taskSvc.UpdateTask(t1)
	testdb.NoErr(t, err)
	if !ok {
		t.Fatal("UpdateTask returned false")
	}
	reloaded, err := taskSvc.GetTask(t1.ID)
	testdb.NoErr(t, err)
	if want := []string{"Charlie", "Dana"}; !slices.Equal(reloaded.Assignees, want) {
		t.Fatalf("after update Assignees = %v, want %v", reloaded.Assignees, want)
	}

	// Filter EXISTS matches tasks with ANY selected assignee, plus unassigned via "".
	t3, err := taskSvc.CreateChecklistTask(&models.ChecklistTask{
		Task: models.Task{
			Name:      "Alice only",
			Body:      "[]",
			Checklist: clID,
			Stage:     openStage,
			Priority:  "Low",
			Assignees: []string{"Alice"},
		},
	})
	testdb.NoErr(t, err)

	byDanaOrAlice, err := taskSvc.GetAllTasks(&repos.TaskFilters{AssigneeQuery: []string{"Dana", "Alice"}})
	testdb.NoErr(t, err)
	gotIDs := []int{}
	for _, tk := range byDanaOrAlice {
		gotIDs = append(gotIDs, tk.ID)
	}
	slices.Sort(gotIDs)
	if want := []int{t1.ID, t3.ID}; !slices.Equal(gotIDs, want) {
		t.Fatalf("filter [Dana, Alice] = %v, want %v", gotIDs, want)
	}

	unassignedOnly, err := taskSvc.GetAllTasks(&repos.TaskFilters{AssigneeQuery: []string{""}})
	testdb.NoErr(t, err)
	if len(unassignedOnly) != 1 || unassignedOnly[0].ID != t2.ID {
		t.Fatalf("filter [''] = %+v, want only task %d", unassignedOnly, t2.ID)
	}

	// Facets read from task_assignee.
	pid := int(projID)
	facets, err := taskSvc.GetTaskFacets(&pid)
	testdb.NoErr(t, err)
	if want := []string{"Alice", "Charlie", "Dana"}; !slices.Equal(facets.Assignees, want) {
		t.Fatalf("TaskFacets.Assignees = %v, want %v", facets.Assignees, want)
	}

	// Bulk replace Assignees returns accurate BulkResult and replaces each selected task's set.
	bulkRes, err := taskSvc.BulkUpdate([]int{t1.ID, t2.ID, t2.ID, 99999}, map[string]any{
		"Assignees": []string{"  alice ", "Eve", "EVE"},
	})
	testdb.NoErr(t, err)
	if bulkRes.Success != 2 || bulkRes.Skipped != 1 || bulkRes.Failed != 0 {
		t.Fatalf("bulkRes = %+v, want {Success:2 Skipped:1 Failed:0}", bulkRes)
	}
	for _, id := range []int{t1.ID, t2.ID} {
		tk, err := taskSvc.GetTask(id)
		testdb.NoErr(t, err)
		if want := []string{"Alice", "Eve"}; !slices.Equal(tk.Assignees, want) {
			t.Fatalf("post-bulk task %d Assignees = %v, want %v", id, tk.Assignees, want)
		}
	}

	// Bulk update with an empty assignee list clears assignees.
	clearRes, err := taskSvc.BulkUpdate([]int{t2.ID, 88888}, map[string]any{"Assignees": []any{}})
	testdb.NoErr(t, err)
	if clearRes.Success != 1 || clearRes.Skipped != 1 {
		t.Fatalf("clearRes = %+v, want {Success:1 Skipped:1}", clearRes)
	}
	t2After, err := taskSvc.GetTask(t2.ID)
	testdb.NoErr(t, err)
	if len(t2After.Assignees) != 0 {
		t.Fatalf("t2After.Assignees = %v, want []", t2After.Assignees)
	}

	// Copy preserves assignees and order.
	copyRes, err := taskSvc.BulkCopy([]int{t1.ID}, nil, nil, false)
	testdb.NoErr(t, err)
	if len(copyRes.NewIDs) != 1 {
		t.Fatalf("copyRes.NewIDs = %v, want 1", copyRes.NewIDs)
	}
	copied, err := taskSvc.GetTask(copyRes.NewIDs[0])
	testdb.NoErr(t, err)
	if want := []string{"Alice", "Eve"}; !slices.Equal(copied.Assignees, want) {
		t.Fatalf("copied.Assignees = %v, want %v", copied.Assignees, want)
	}
}
