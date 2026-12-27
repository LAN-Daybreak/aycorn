package repos

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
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
	t.timeCompleted,
	(SELECT COALESCE(json_group_array(name ORDER BY position), '[]') FROM task_assignee WHERE task = t.id),
	COALESCE(t.priority, ''), t.stage,
	t.checklist, c.name,
	tt.id, tt.name, COALESCE(tt.description, ''), tt.icon, tt.color, tt.isDefault`

const taskFromJoin = `
	FROM task t
	INNER JOIN checklist c ON c.id = t.checklist
	INNER JOIN task_type tt ON tt.id = t.type`

type jsonStringSlice struct {
	dst *[]string
}

func (j jsonStringSlice) Scan(src any) error {
	var raw []byte
	switch v := src.(type) {
	case nil:
		*j.dst = []string{}
		return nil
	case string:
		raw = []byte(v)
	case []byte:
		raw = v
	default:
		return fmt.Errorf("repos: cannot scan %T into []string", src)
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	if out == nil {
		out = []string{}
	}
	*j.dst = out
	return nil
}

func taskCoreDests(ct *models.ChecklistTask) []any {
	return []any{
		&ct.ID, &ct.Name, &ct.TimeCreated, &ct.TimeModified,
		&ct.TimePlannedStart, &ct.TimePlannedEnd, &ct.HasTimePlannedStart, &ct.HasTimePlannedEnd,
		&ct.TimeCompleted, jsonStringSlice{dst: &ct.Assignees}, &ct.Priority, &ct.Stage,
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
	query := "SELECT " + taskSelectBase + taskFromJoin + " WHERE c.project = ?"
	query, args := appendTaskFilterClauses(query, []any{projectId}, taskFilters)
	var tasks []models.ChecklistTask
	var order map[int]int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var err error
		tasks, err = queryRows(tx, scanChecklistTask, query+projectTaskFallbackOrder, args...)
		if err != nil || len(tasks) < 2 {
			return err
		}
		order, err = readProjectTaskOrder(tx, projectId)
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(order) > 0 {
		sort.SliceStable(tasks, func(i, j int) bool {
			return taskRankBefore(order, tasks[i].ID, tasks[j].ID)
		})
	}
	return tasks, nil
}

// Keep progress and blocker counts independent of task filters. The list only
// nests links whose two endpoints are visible. Oldest links take precedence.
func (repo *TaskRepo) ProjectTaskLinks(projectID int) ([]models.ProjectTaskLink, error) {
	return queryRows(repo.DB, func(s rowScanner, link *models.ProjectTaskLink) error {
		return s.Scan(&link.FromTask, &link.ToTask, &link.Behavior, &link.IsDone)
	}, `
		SELECT r.fromTask, r.toTask, rt.behavior, s.type = 'done'
		  FROM task_relationship r
		  JOIN task_relationship_type rt ON rt.id = r.relationshipType
		  JOIN task target ON target.id = r.toTask
		  JOIN checklist c ON c.id = target.checklist
		  JOIN task source ON source.id = r.fromTask
		  JOIN stage s ON s.id = source.stage
		 WHERE c.project = ? AND rt.behavior IN ('subtask', 'blocking')
		 ORDER BY r.id`, projectID)
}

func insertTaskAssigneesInTx(tx *sql.Tx, taskID int64, assignees []string) error {
	if len(assignees) == 0 {
		return nil
	}
	stmt, err := tx.Prepare(`INSERT INTO task_assignee (task, name, position) VALUES (?, ?, ?);`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, name := range assignees {
		if _, err := stmt.Exec(taskID, name, i); err != nil {
			return err
		}
	}
	return nil
}

func replaceTaskAssigneesInTx(tx *sql.Tx, taskID int64, assignees []string) error {
	if _, err := tx.Exec(`DELETE FROM task_assignee WHERE task = ?;`, taskID); err != nil {
		return err
	}
	return insertTaskAssigneesInTx(tx, taskID, assignees)
}

func (repo *TaskRepo) CreateTask(newTask *models.ChecklistTask) (*models.ChecklistTask, error) {
	var id int64
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var err error
		id, err = execInsertID(
			tx,
			`INSERT INTO task (name, body, checklist, timePlannedStart, timePlannedEnd, hasTimePlannedStart, hasTimePlannedEnd, priority, type, stage)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id;`,
			newTask.Name, newTask.Body, newTask.Checklist,
			timefmt.Format(newTask.TimePlannedStart), timefmt.Format(newTask.TimePlannedEnd),
			newTask.HasTimePlannedStart, newTask.HasTimePlannedEnd,
			newTask.Priority, newTask.Type.ID, newTask.Stage,
		)
		if err != nil {
			return err
		}
		if err := insertTaskAssigneesInTx(tx, id, newTask.Assignees); err != nil {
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

// execUpdateTask updates mutable task fields and replaces its assignees inside
// tx. body and timeCompleted are deliberately excluded: body is owned by
// UpdateTaskBody / UpdateTaskWithBody (preventing property edits from clobbering
// rich text), and timeCompleted is managed by the stage-transition SQLite triggers.
func execUpdateTask(tx *sql.Tx, task *models.ChecklistTask) (bool, error) {
	ok, err := execModified(
		tx,
		`UPDATE task SET
			name = ?, checklist = ?, timePlannedStart = ?, timePlannedEnd = ?,
			hasTimePlannedStart = ?, hasTimePlannedEnd = ?,
			priority = ?, type = ?, stage = ?
		 WHERE id = ?;`,
		task.Name, task.Checklist,
		timefmt.Format(task.TimePlannedStart), timefmt.Format(task.TimePlannedEnd),
		task.HasTimePlannedStart, task.HasTimePlannedEnd,
		task.Priority, task.Type.ID, task.Stage, task.ID,
	)
	if err != nil || !ok {
		return ok, err
	}
	if err := replaceTaskAssigneesInTx(tx, int64(task.ID), task.Assignees); err != nil {
		return false, err
	}
	return true, nil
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
		if err := pruneCrossProjectTaskDocumentsInTx(tx, oldProjects, destProjectID, []int{task.ID}); err != nil {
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

func taskProjectIDInTx(q sqlQuerier, taskID int) (int, error) {
	var projectID int
	if err := q.QueryRow(
		`SELECT c.project FROM task t INNER JOIN checklist c ON c.id = t.checklist WHERE t.id = ?;`,
		taskID,
	).Scan(&projectID); err != nil {
		return 0, err
	}
	return projectID, nil
}

func (repo *TaskRepo) ProjectIDForTask(taskID int) (int, error) {
	return taskProjectIDInTx(repo.DB, taskID)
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
		if err := pruneCrossProjectTaskDocumentsInTx(tx, oldProjects, destProjectID, ids); err != nil {
			return err
		}
		return syncMovedTasksOrderInTx(tx, oldProjects, destProjectID, ids)
	})
	return affected, err
}

// BulkUpdateTasks atomically applies column patches and/or replaces assignees
// across all existing tasks in ids inside one transaction, returning the number
// of existing tasks updated.
func (repo *TaskRepo) BulkUpdateTasks(ids []int, fields map[string]any, setAssignees bool, assignees []string) (int, error) {
	if len(ids) == 0 || (len(fields) == 0 && !setAssignees) {
		return 0, nil
	}
	updated := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		placeholders, idArgs := intIdPlaceholders(ids)
		existingIDs, err := queryScalars[int](tx, "SELECT id FROM task WHERE id IN ("+placeholders+");", idArgs...)
		if err != nil {
			return err
		}
		if len(existingIDs) == 0 {
			return nil
		}
		newChecklistID, hasChecklist := fields["checklist"].(int)
		var oldProjects map[int]int
		var destProjectID int
		if hasChecklist {
			oldProjects, err = taskProjectsByID(tx, existingIDs)
			if err != nil {
				return err
			}
			destProjectID, err = checklistProjectID(tx, newChecklistID)
			if err != nil {
				return err
			}
		}
		if len(fields) > 0 {
			if _, err := updateManyFields(tx, "task", existingIDs, fields); err != nil {
				return err
			}
		}
		if hasChecklist {
			if err := pruneCrossProjectTaskDocumentsInTx(tx, oldProjects, destProjectID, existingIDs); err != nil {
				return err
			}
			if err := syncMovedTasksOrderInTx(tx, oldProjects, destProjectID, existingIDs); err != nil {
				return err
			}
		}
		if setAssignees {
			exPlaceholders, exArgs := intIdPlaceholders(existingIDs)
			if _, err := tx.Exec("DELETE FROM task_assignee WHERE task IN ("+exPlaceholders+");", exArgs...); err != nil {
				return err
			}
			for pos, name := range assignees {
				insertArgs := make([]any, 0, 2+len(exArgs))
				insertArgs = append(insertArgs, name, pos)
				insertArgs = append(insertArgs, exArgs...)
				if _, err := tx.Exec(
					"INSERT INTO task_assignee (task, name, position) SELECT id, ?, ? FROM task WHERE id IN ("+exPlaceholders+");",
					insertArgs...,
				); err != nil {
					return err
				}
			}
		}
		updated = len(existingIDs)
		return nil
	})
	return updated, err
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

const taskListSelect = "SELECT c.project, " + taskSelectBase
const taskListOrder = " ORDER BY t.timePlannedStart, t.timePlannedEnd, t.timeCreated DESC, t.id"

func (repo *TaskRepo) AllTasks(filters *TaskFilters) ([]models.TaskWithProject, error) {
	from, args := appendTaskFilterClauses(taskFromJoin+" WHERE 1=1", nil, filters)
	return queryRows(repo.DB, scanTaskWithProject, taskListSelect+from+taskListOrder, args...)
}

// TaskPage counts and reads from one snapshot. A separate count still returns
// the exact total when the offset is past the last matching task.
func (repo *TaskRepo) TaskPage(filters *TaskFilters, limit, offset int) ([]models.TaskWithProject, int, error) {
	from, args := appendTaskFilterClauses(taskFromJoin+" WHERE 1=1", nil, filters)
	tasks := []models.TaskWithProject{}
	var total int
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT COUNT(*)"+from, args...).Scan(&total); err != nil {
			return err
		}
		if offset >= total {
			return nil
		}
		var err error
		tasks, err = queryRows(tx, scanTaskWithProject, taskListSelect+from+taskListOrder+" LIMIT ? OFFSET ?", append(args, limit, offset)...)
		return err
	})
	return tasks, total, err
}

func (repo *TaskRepo) TaskFacets(projectID *int) (*models.TaskFacets, error) {
	assigneeQuery := "SELECT DISTINCT ta.name FROM task_assignee ta INNER JOIN task t ON t.id = ta.task"
	checklistQuery := "SELECT c.id, c.name, c.project FROM checklist c WHERE EXISTS (SELECT 1 FROM task t WHERE t.checklist = c.id)"
	var assigneeArgs, checklistArgs []any
	if projectID != nil {
		assigneeQuery += " INNER JOIN checklist c ON c.id = t.checklist WHERE c.project = ?"
		assigneeArgs = append(assigneeArgs, *projectID)
		checklistQuery += " AND c.project = ?"
		checklistArgs = append(checklistArgs, *projectID)
	}

	assignees, err := queryScalars[string](repo.DB, assigneeQuery+" ORDER BY ta.name", assigneeArgs...)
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
	return queryScalars[string](repo.DB, "SELECT DISTINCT name FROM task_assignee ORDER BY name;")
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
	if len(f.AssigneeQuery) > 0 {
		var names []string
		includeUnassigned := false
		for _, a := range f.AssigneeQuery {
			if a == "" {
				includeUnassigned = true
			} else {
				names = append(names, a)
			}
		}
		var parts []string
		if len(names) > 0 {
			ph := strings.TrimRight(strings.Repeat("?,", len(names)), ",")
			parts = append(parts, "EXISTS (SELECT 1 FROM task_assignee ta WHERE ta.task = t.id AND ta.name IN ("+ph+"))")
			for _, n := range names {
				args = append(args, n)
			}
		}
		if includeUnassigned {
			parts = append(parts, "NOT EXISTS (SELECT 1 FROM task_assignee ta WHERE ta.task = t.id)")
		}
		if len(parts) > 0 {
			query += " AND (" + strings.Join(parts, " OR ") + ")"
		}
	}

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
