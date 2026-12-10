package repos

import (
	"database/sql"
	"strings"

	models "github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

type TaskRepo struct {
	DB *sql.DB
}

type TaskFilters struct {
	SearchQuery       string
	ChecklistQuery    []string
	TypeIDQuery       []int
	StageQuery        []string
	PriorityQuery     []string
	AssigneeQuery     []string
	ProjectIDQuery    []int
	PlannedFrom       string
	PlannedTo         string
	CompletedFrom     string
	CompletedTo       string
	PlannedPresence   string
	CompletedPresence string
}

const taskSelectBase = `
	t.id, t.name, t.timeCreated, t.timeModified,
	t.timePlannedStart, t.timePlannedEnd, t.hasTimePlannedStart, t.hasTimePlannedEnd,
	t.timeCompleted, COALESCE(t.assignee, ''), COALESCE(t.priority, ''), t.stage,
	t.checklist, c.name,
	tt.id, tt.name, COALESCE(tt.description, ''), tt.icon, tt.color, tt.isDefault`

const taskFromJoin = `
	FROM task t
	INNER JOIN checklist c ON c.id = t.checklist
	INNER JOIN task_type tt ON tt.id = t.type`

func taskCoreDests(ct *models.ChecklistTask) []any {
	return []any{
		&ct.ID, &ct.Name, &ct.TimeCreated, &ct.TimeModified,
		&ct.TimePlannedStart, &ct.TimePlannedEnd, &ct.HasTimePlannedStart, &ct.HasTimePlannedEnd,
		&ct.TimeCompleted, &ct.Assignee, &ct.Priority, &ct.Stage,
		&ct.Checklist, &ct.ChecklistName,
		&ct.Type.ID, &ct.Type.Name, &ct.Type.Description, &ct.Type.Icon, &ct.Type.Color, &ct.Type.IsDefault,
	}
}

func scanChecklistTask(s rowScanner, ct *models.ChecklistTask) error {
	return s.Scan(taskCoreDests(ct)...)
}

func scanChecklistTaskWithBody(s rowScanner, ct *models.ChecklistTask) error {
	return s.Scan(append([]any{&ct.Body}, taskCoreDests(ct)...)...)
}

func scanTaskWithProject(s rowScanner, t *models.TaskWithProject) error {
	return s.Scan(append([]any{&t.ProjectID}, taskCoreDests(&t.ChecklistTask)...)...)
}

func scanTaskWithProjectAndBody(s rowScanner, t *models.TaskWithProject) error {
	return s.Scan(append([]any{&t.ProjectID, &t.Body}, taskCoreDests(&t.ChecklistTask)...)...)
}

func (repo *TaskRepo) InProject(projectId int, taskFilters *TaskFilters) ([]models.ChecklistTask, error) {
	query := "SELECT " + taskSelectBase + " " + taskFromJoin + " INNER JOIN project p ON p.id = c.project WHERE c.project = ?"
	query, args := appendTaskFilterClauses(query, []any{projectId}, taskFilters)
	query += projectTaskOrderBy
	return queryRows(repo.DB, scanChecklistTask, query, args...)
}

func (repo *TaskRepo) CreateTask(newTask *models.ChecklistTask) (*models.ChecklistTask, error) {
	var id int64
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var err error
		id, err = execInsertID(
			tx,
			`INSERT INTO task (name, body, checklist, timePlannedStart, timePlannedEnd, hasTimePlannedStart, hasTimePlannedEnd, assignee, priority, type, stage)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id;`,
			newTask.Name, newTask.Body, newTask.Checklist,
			timefmt.Format(newTask.TimePlannedStart), timefmt.Format(newTask.TimePlannedEnd),
			newTask.HasTimePlannedStart, newTask.HasTimePlannedEnd,
			newTask.Assignee, newTask.Priority, newTask.Type.ID, newTask.Stage,
		)
		if err != nil {
			return err
		}
		projectID, err := checklistProjectID(tx, newTask.Checklist)
		if err != nil {
			return err
		}
		return addTasksToProjectOrderInTx(tx, projectID, []int{int(id)})
	})
	if err != nil {
		return nil, err
	}
	return repo.FindOne(id)
}

// execUpdateTask updates mutable task fields. body and timeCompleted are
// deliberately excluded: body is owned by UpdateTaskBody / UpdateTaskWithBody
// (preventing property edits from clobbering rich text), and timeCompleted is
// managed by the stage-transition SQLite triggers.
func execUpdateTask(e sqlExecer, task *models.ChecklistTask) (bool, error) {
	return execModified(
		e,
		`UPDATE task SET
			name = ?, checklist = ?, timePlannedStart = ?, timePlannedEnd = ?,
			hasTimePlannedStart = ?, hasTimePlannedEnd = ?,
			assignee = ?, priority = ?, type = ?, stage = ?
		 WHERE id = ?;`,
		task.Name, task.Checklist,
		timefmt.Format(task.TimePlannedStart), timefmt.Format(task.TimePlannedEnd),
		task.HasTimePlannedStart, task.HasTimePlannedEnd,
		task.Assignee, task.Priority, task.Type.ID, task.Stage, task.ID,
	)
}

func updateTaskAndOrderInTx(tx *sql.Tx, task *models.ChecklistTask, newBody *string) (bool, error) {
	oldProjects, err := taskProjectsByID(tx, []int{task.ID})
	if err != nil {
		return false, err
	}
	ok, err := execUpdateTask(tx, task)
	if err != nil || !ok {
		return false, err
	}
	if newBody != nil {
		if _, err := tx.Exec(`UPDATE task SET body = ? WHERE id = ?;`, *newBody, task.ID); err != nil {
			return false, err
		}
	}
	if _, existed := oldProjects[task.ID]; existed {
		destProjectID, err := checklistProjectID(tx, task.Checklist)
		if err != nil {
			return false, err
		}
		if err := syncMovedTasksOrderInTx(tx, oldProjects, destProjectID, []int{task.ID}); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (repo *TaskRepo) UpdateTask(task *models.ChecklistTask) (bool, error) {
	// body is written only through UpdateTaskBody so property edits never clobber it.
	updated := false
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var err error
		updated, err = updateTaskAndOrderInTx(tx, task, nil)
		return err
	})
	return updated, err
}

func (repo *TaskRepo) UpdateTaskBody(taskId int, body string) (bool, error) {
	return execModified(repo.DB, "UPDATE task SET body = ? WHERE id = ?;", body, taskId)
}

// UpdateTaskWithBody updates a task's metadata and (when newBody != nil) its
// body inside a single transaction so partial updates cannot occur.
func (repo *TaskRepo) UpdateTaskWithBody(task *models.ChecklistTask, newBody *string) (bool, error) {
	updated := false
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var err error
		updated, err = updateTaskAndOrderInTx(tx, task, newBody)
		return err
	})
	return updated, err
}

func (repo *TaskRepo) FindOne(taskId int64) (*models.ChecklistTask, error) {
	return queryOne(
		repo.DB, scanChecklistTaskWithBody,
		"SELECT COALESCE(t.body, '[]'), "+taskSelectBase+" "+taskFromJoin+" WHERE t.id = ?;",
		taskId,
	)
}

func (repo *TaskRepo) DeleteTask(taskId int) (bool, error) {
	affected, err := repo.DeleteMany([]int{taskId})
	return affected > 0, err
}

func (repo *TaskRepo) UpdateManyFields(ids []int, fields map[string]any) (int, error) {
	newChecklistID, hasChecklist := fields["checklist"].(int)
	if !hasChecklist {
		return updateManyFields(repo.DB, "task", ids, fields)
	}
	affected := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		oldProjects, err := taskProjectsByID(tx, ids)
		if err != nil {
			return err
		}
		destProjectID, err := checklistProjectID(tx, newChecklistID)
		if err != nil {
			return err
		}
		affected, err = updateManyFields(tx, "task", ids, fields)
		if err != nil {
			return err
		}
		return syncMovedTasksOrderInTx(tx, oldProjects, destProjectID, ids)
	})
	return affected, err
}

func (repo *TaskRepo) DeleteMany(ids []int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	affected := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		oldProjects, err := taskProjectsByID(tx, ids)
		if err != nil {
			return err
		}
		affected, err = deleteManyByID(tx, "task", ids)
		if err != nil || affected == 0 {
			return err
		}
		byProject := map[int][]int{}
		for taskID, projectID := range oldProjects {
			byProject[projectID] = append(byProject[projectID], taskID)
		}
		for projectID, taskIDs := range byProject {
			if err := removeTasksFromProjectOrderInTx(tx, projectID, taskIDs); err != nil {
				return err
			}
		}
		return nil
	})
	return affected, err
}

func (repo *TaskRepo) FindOneWithProject(taskId int) (*models.TaskWithProject, error) {
	return queryOne(
		repo.DB, scanTaskWithProjectAndBody,
		"SELECT c.project, COALESCE(t.body, '[]'), "+taskSelectBase+" "+taskFromJoin+" WHERE t.id = ?;",
		taskId,
	)
}

func (repo *TaskRepo) AllTasks(taskFilters *TaskFilters) ([]models.TaskWithProject, error) {
	query := "SELECT c.project, " + taskSelectBase + " " + taskFromJoin + " WHERE 1=1"
	query, args := appendTaskFilterClauses(query, []any{}, taskFilters)
	query += " ORDER BY t.timePlannedStart, t.timePlannedEnd, t.timeCreated DESC"
	return queryRows(repo.DB, scanTaskWithProject, query, args...)
}

func (repo *TaskRepo) TaskFacets(projectID *int) (*models.TaskFacets, error) {
	assigneeQuery := "SELECT DISTINCT t.assignee FROM task t WHERE t.assignee IS NOT NULL AND t.assignee <> ''"
	checklistQuery := "SELECT c.id, c.name, c.project FROM checklist c WHERE EXISTS (SELECT 1 FROM task t WHERE t.checklist = c.id)"
	var assigneeArgs, checklistArgs []any
	if projectID != nil {
		assigneeQuery += " AND t.checklist IN (SELECT c.id FROM checklist c WHERE c.project = ?)"
		assigneeArgs = append(assigneeArgs, *projectID)
		checklistQuery += " AND c.project = ?"
		checklistArgs = append(checklistArgs, *projectID)
	}

	assignees, err := queryScalars[string](repo.DB, assigneeQuery+" ORDER BY t.assignee", assigneeArgs...)
	if err != nil {
		return nil, err
	}
	checklists, err := queryRows(repo.DB, func(s rowScanner, cf *models.ChecklistFacet) error {
		return s.Scan(&cf.ID, &cf.Name, &cf.ProjectID)
	}, checklistQuery+" ORDER BY c.project, c.name", checklistArgs...)
	if err != nil {
		return nil, err
	}
	return &models.TaskFacets{Assignees: assignees, Checklists: checklists}, nil
}

func (repo *TaskRepo) DistinctAssignees() ([]string, error) {
	return queryScalars[string](repo.DB, "SELECT DISTINCT COALESCE(assignee, '') FROM task WHERE assignee IS NOT NULL AND assignee <> '' ORDER BY assignee;")
}

func (repo *TaskRepo) GetTaskBody(taskId int) (string, error) {
	var taskBody string
	err := repo.DB.QueryRow("SELECT COALESCE(t.body, '') FROM task t WHERE t.id = ?;", taskId).Scan(&taskBody)
	if err == sql.ErrNoRows {
		return "[]", nil
	}
	if err != nil {
		return "[]", err
	}
	if !strings.HasPrefix(strings.TrimSpace(taskBody), "[") {
		return "[]", nil
	}
	return taskBody, nil
}

func appendTaskFilterClauses(query string, args []any, f *TaskFilters) (string, []any) {
	if f.SearchQuery != "" {
		query += " AND t.name LIKE ?"
		args = append(args, "%"+f.SearchQuery+"%")
	}
	query, args = appendInClause(query, args, "c.project", f.ProjectIDQuery)
	query, args = appendInClause(query, args, "t.checklist", f.ChecklistQuery)
	query, args = appendInClause(query, args, "t.type", f.TypeIDQuery)
	query, args = appendInClause(query, args, "t.stage", f.StageQuery)
	query, args = appendInClause(query, args, "t.priority", f.PriorityQuery)
	query, args = appendInClause(query, args, "t.assignee", f.AssigneeQuery)

	switch f.PlannedPresence {
	case "none":
		query += " AND t.timePlannedStart IS NULL AND t.timePlannedEnd IS NULL"
	case "any":
		query += " AND (t.timePlannedStart IS NOT NULL OR t.timePlannedEnd IS NOT NULL)"
	}
	switch f.CompletedPresence {
	case "none":
		query += " AND t.timeCompleted IS NULL"
	case "any":
		query += " AND t.timeCompleted IS NOT NULL"
	}

	// Planned date range uses interval-overlap semantics: a task overlaps
	// [PlannedFrom, PlannedTo] iff its end (falling back to start for single-day
	// tasks) is >= PlannedFrom and its start is <= PlannedTo.
	if f.PlannedFrom != "" {
		query += " AND COALESCE(t.timePlannedEnd, t.timePlannedStart) >= ?"
		args = append(args, f.PlannedFrom)
	}
	if f.PlannedTo != "" {
		query += " AND t.timePlannedStart <= ?"
		args = append(args, f.PlannedTo)
	}
	if f.CompletedFrom != "" {
		query += " AND t.timeCompleted >= ?"
		args = append(args, f.CompletedFrom)
	}
	if f.CompletedTo != "" {
		query += " AND t.timeCompleted <= ?"
		args = append(args, f.CompletedTo)
	}
	return query, args
}
