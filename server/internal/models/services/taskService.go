package services

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

type TaskService struct {
	TaskRepo      *repos.TaskRepo
	TaskTypeRepo  *repos.TaskTypeRepo
	StageRepo     *repos.StageRepo
	ProjectRepo   *repos.ProjectRepo
	ChecklistRepo *repos.ChecklistRepo
	AuthRepo      *repos.AuthRepo
}

var (
	ErrInvalidTimestamp    = errors.New("timestamp must be a valid RFC3339 date")
	ErrInvalidTaskBody     = errors.New("task body must be a valid JSON array")
	ErrInvalidTaskPriority = errors.New("priority must be one of: Urgent, High, Medium, Low")
	ErrInvalidBulkValue    = errors.New("invalid value for bulk task update")
)

var bulkTaskUpdatableColumns = map[string]string{
	"Stage":               "stage",
	"Priority":            "priority",
	"Type":                "type",
	"Checklist":           "checklist",
	"TimePlannedStart":    "timePlannedStart",
	"TimePlannedEnd":      "timePlannedEnd",
	"HasTimePlannedStart": "hasTimePlannedStart",
	"HasTimePlannedEnd":   "hasTimePlannedEnd",
}

func (s *TaskService) GetAllTasks(filters *repos.TaskFilters) ([]models.TaskWithProject, error) {
	return s.TaskRepo.AllTasks(filters)
}

func (s *TaskService) GetTaskPage(filters *repos.TaskFilters, limit, offset int) ([]models.TaskWithProject, int, error) {
	const defaultListTasksLimit, maxListTasksLimit = 50, 200
	return s.TaskRepo.TaskPage(filters, clampLimit(limit, defaultListTasksLimit, maxListTasksLimit), offset)
}

func (s *TaskService) GetTaskFacets(projectID *int) (*models.TaskFacets, error) {
	return s.TaskRepo.TaskFacets(projectID)
}

// Assignees are free text. Use the account name when no explicit name was selected.
func (s *TaskService) MyWork(userName, assignee string) ([]models.WorkItem, error) {
	assignee = strings.TrimSpace(assignee)
	if assignee == "" {
		assignee = strings.TrimSpace(userName)
	}
	return s.TaskRepo.WorkForAssignee(assignee)
}

// ListAssignees returns the case-insensitively deduplicated, sorted union of
// non-empty user account names and distinct non-empty task_assignee values,
// with user spelling winning on case collisions.
func (s *TaskService) ListAssignees() ([]string, error) {
	seen := map[string]string{}
	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; !exists {
			seen[key] = trimmed
		}
	}

	if s.AuthRepo != nil {
		userNames, err := s.AuthRepo.ListUserNames()
		if err != nil {
			return nil, err
		}
		for _, name := range userNames {
			add(name)
		}
	}

	taskAssignees, err := s.TaskRepo.DistinctAssignees()
	if err != nil {
		return nil, err
	}
	trimmedTasks := make([]string, 0, len(taskAssignees))
	for _, name := range taskAssignees {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			trimmedTasks = append(trimmedTasks, trimmed)
		}
	}
	sort.Strings(trimmedTasks)
	for _, name := range trimmedTasks {
		add(name)
	}

	result := make([]string, 0, len(seen))
	for _, name := range seen {
		result = append(result, name)
	}
	sort.Slice(result, func(i, j int) bool {
		li, lj := strings.ToLower(result[i]), strings.ToLower(result[j])
		if li != lj {
			return li < lj
		}
		return result[i] < result[j]
	})
	return result, nil
}

func (s *TaskService) GetTask(taskId int) (*models.TaskWithProject, error) {
	return s.TaskRepo.FindOneWithProject(taskId)
}

func (s *TaskService) GetTaskBody(taskId int) (string, error) {
	return s.TaskRepo.GetTaskBody(taskId)
}

var validTaskPriorities = map[string]struct{}{
	"Urgent": {},
	"High":   {},
	"Medium": {},
	"Low":    {},
}

func validateTaskBody(body string) error {
	trimmed := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmed, "[") || !json.Valid([]byte(trimmed)) {
		return ErrInvalidTaskBody
	}
	return nil
}

func validateTaskPriority(priority string) error {
	if _, ok := validTaskPriorities[priority]; !ok {
		return ErrInvalidTaskPriority
	}
	return nil
}

func parsePositiveInt(val any) (int, bool) {
	switch v := val.(type) {
	case int:
		return v, v > 0
	case int64:
		return int(v), v > 0 && v <= int64(math.MaxInt)
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v || v <= 0 || v > float64(math.MaxInt) {
			return 0, false
		}
		return int(v), true
	default:
		return 0, false
	}
}

// validateStageForChecklist verifies that checklistID exists and stageID
// belongs to that checklist's project's workflow.
func (s *TaskService) validateStageForChecklist(checklistID, stageID int) error {
	if checklistID <= 0 {
		return ErrDestinationChecklistRequired
	}
	if stageID <= 0 {
		return ErrInvalidDestinationStage
	}
	dest, err := s.TaskRepo.ResolveDestination(checklistID)
	if err != nil {
		return err
	}
	if s.StageRepo == nil {
		return nil
	}
	stage, err := s.StageRepo.FindOne(stageID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidDestinationStage
	}
	if err != nil {
		return err
	}
	if stage.Workflow != dest.WorkflowID {
		return ErrInvalidDestinationStage
	}
	return nil
}

// normalizeAssignees trims each name, drops empty entries, dedupes
// case-insensitively while preserving first-seen order, and canonicalizes
// spelling against known assignees from ListAssignees where a case-insensitive
// match exists. Always returns a non-nil slice.
func (s *TaskService) normalizeAssignees(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	seen := make(map[string]struct{}, len(raw))
	cleaned := make([]string, 0, len(raw))
	for _, name := range raw {
		trimmed := strings.TrimSpace(name)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		cleaned = append(cleaned, trimmed)
	}
	if len(cleaned) == 0 {
		return []string{}, nil
	}
	known, err := s.ListAssignees()
	if err != nil {
		return nil, err
	}
	if len(known) > 0 {
		canonical := make(map[string]string, len(known))
		for _, k := range known {
			canonical[strings.ToLower(k)] = k
		}
		for i, name := range cleaned {
			if c, ok := canonical[strings.ToLower(name)]; ok {
				cleaned[i] = c
			}
		}
	}
	return cleaned, nil
}

func (s *TaskService) CreateChecklistTask(task *models.ChecklistTask) (*models.ChecklistTask, error) {
	if task.Body != "" {
		if err := validateTaskBody(task.Body); err != nil {
			return nil, err
		}
	}
	if err := validateTaskPriority(task.Priority); err != nil {
		return nil, err
	}
	if err := s.validateStageForChecklist(task.Checklist, task.Stage); err != nil {
		return nil, err
	}
	normalizedAssignees, err := s.normalizeAssignees(task.Assignees)
	if err != nil {
		return nil, err
	}
	task.Assignees = normalizedAssignees
	if task.Type.ID == 0 && s.TaskTypeRepo != nil {
		defaultID, err := s.TaskTypeRepo.DefaultTypeID()
		if err != nil {
			return nil, err
		}
		task.Type.ID = defaultID
	}
	return s.TaskRepo.CreateTask(task)
}

var (
	ErrInvalidPriority      = errors.New("priority must be Urgent, High, Medium, or Low")
	ErrInvalidPlannedDates  = errors.New("planned_end requires planned_start and must be on or after planned_start")
	ErrChecklistNotInProj   = errors.New("checklist does not belong to this project")
	ErrProjectHasNoChecklst = errors.New("project has no checklists")
	ErrInvalidTaskType      = errors.New("task type not found")
)

func isValidTaskPriority(p string) bool {
	switch p {
	case "Urgent", "High", "Medium", "Low":
		return true
	default:
		return false
	}
}

// CreateTaskInProject resolves project defaults (default checklist, open stage,
// default task type) and enforces all project/workflow placement invariants
// before inserting the task.
func (s *TaskService) CreateTaskInProject(projectID int, task *models.ChecklistTask) (*models.ChecklistTask, error) {
	if task.Priority == "" {
		task.Priority = "Medium"
	}
	if !isValidTaskPriority(task.Priority) {
		return nil, ErrInvalidPriority
	}
	if task.TimePlannedEnd != nil && (task.TimePlannedStart == nil || task.TimePlannedEnd.Before(*task.TimePlannedStart)) {
		return nil, ErrInvalidPlannedDates
	}

	project, err := s.ProjectRepo.FindOne(projectID)
	if err != nil {
		return nil, err
	}

	checklists, err := s.ChecklistRepo.InProject(projectID)
	if err != nil {
		return nil, err
	}
	if task.Checklist == 0 {
		for _, cl := range checklists {
			if cl.IsDefault {
				task.Checklist = cl.ID
				break
			}
		}
		if task.Checklist == 0 && len(checklists) > 0 {
			task.Checklist = checklists[0].ID
		}
		if task.Checklist == 0 {
			return nil, ErrProjectHasNoChecklst
		}
	} else {
		found := false
		for _, cl := range checklists {
			if cl.ID == task.Checklist {
				found = true
				break
			}
		}
		if !found {
			return nil, ErrChecklistNotInProj
		}
	}

	stages, err := s.StageRepo.ByWorkflow(project.Workflow, 0)
	if err != nil {
		return nil, err
	}
	if task.Stage == 0 {
		for _, st := range stages {
			if st.Type == "open" {
				task.Stage = st.ID
				break
			}
		}
		if task.Stage == 0 {
			return nil, ErrNoOpenStage
		}
	} else {
		found := false
		for _, st := range stages {
			if st.ID == task.Stage {
				found = true
				break
			}
		}
		if !found {
			return nil, ErrInvalidDestinationStage
		}
	}

	if task.Type.ID != 0 && s.TaskTypeRepo != nil {
		if _, err := s.TaskTypeRepo.FindOne(task.Type.ID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrInvalidTaskType
			}
			return nil, err
		}
	}

	return s.CreateChecklistTask(task)
}

// UpdateTaskValidated checks priority, planned dates, task type, and project
// checklist/stage placement invariants, then atomically updates the task and
// optional body inside a single transaction.
func (s *TaskService) UpdateTaskValidated(projectID int, updated *models.ChecklistTask, newBody *string) (bool, error) {
	if !isValidTaskPriority(updated.Priority) {
		return false, ErrInvalidPriority
	}
	if updated.TimePlannedEnd != nil && (updated.TimePlannedStart == nil || updated.TimePlannedEnd.Before(*updated.TimePlannedStart)) {
		return false, ErrInvalidPlannedDates
	}

	project, err := s.ProjectRepo.FindOne(projectID)
	if err != nil {
		return false, err
	}

	stages, err := s.StageRepo.ByWorkflow(project.Workflow, 0)
	if err != nil {
		return false, err
	}
	validStage := false
	for _, st := range stages {
		if st.ID == updated.Stage {
			validStage = true
			break
		}
	}
	if !validStage {
		return false, ErrInvalidDestinationStage
	}

	checklists, err := s.ChecklistRepo.InProject(projectID)
	if err != nil {
		return false, err
	}
	validChecklist := false
	for _, cl := range checklists {
		if cl.ID == updated.Checklist {
			validChecklist = true
			break
		}
	}
	if !validChecklist {
		return false, ErrChecklistNotInProj
	}

	if s.TaskTypeRepo != nil {
		if _, err := s.TaskTypeRepo.FindOne(updated.Type.ID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, ErrInvalidTaskType
			}
			return false, err
		}
	}

	normalizedAssignees, err := s.normalizeAssignees(updated.Assignees)
	if err != nil {
		return false, err
	}
	updated.Assignees = normalizedAssignees

	return s.TaskRepo.UpdateTaskWithBody(updated, newBody)
}

func (s *TaskService) UpdateTask(updatedTask *models.ChecklistTask) (bool, error) {
	// Legacy rows with NULL priority scan as "" via COALESCE; heal them to
	// "Medium" on save while still rejecting any invalid non-empty priority.
	if updatedTask.Priority == "" {
		updatedTask.Priority = "Medium"
	}
	if err := validateTaskPriority(updatedTask.Priority); err != nil {
		return false, err
	}
	if err := s.validateStageForChecklist(updatedTask.Checklist, updatedTask.Stage); err != nil {
		return false, err
	}
	normalizedAssignees, err := s.normalizeAssignees(updatedTask.Assignees)
	if err != nil {
		return false, err
	}
	updatedTask.Assignees = normalizedAssignees
	return s.TaskRepo.UpdateTask(updatedTask)
}

func (s *TaskService) UpdateTaskBody(taskId int, body string) (bool, error) {
	if err := validateTaskBody(body); err != nil {
		return false, err
	}
	return s.TaskRepo.UpdateTaskBody(taskId, body)
}

func (s *TaskService) DeleteTask(taskId int) (bool, error) {
	return s.TaskRepo.DeleteTask(taskId)
}

// normalizeBulkTimestamp converts a bulk-update timestamp value to the
// canonical storage encoding. nil or empty string passes through as NULL —
// clearing a date is valid.
func normalizeBulkTimestamp(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	raw, ok := val.(string)
	if !ok {
		return nil, ErrInvalidTimestamp
	}
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	normalized, err := timefmt.Normalize(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidTimestamp, raw)
	}
	return normalized, nil
}

func validateBulkTaskField(dbCol string, val any) (any, error) {
	switch dbCol {
	case "priority":
		raw, ok := val.(string)
		if !ok {
			return nil, ErrInvalidTaskPriority
		}
		if err := validateTaskPriority(raw); err != nil {
			return nil, err
		}
		return raw, nil
	case "stage", "checklist", "type":
		id, ok := parsePositiveInt(val)
		if !ok {
			return nil, fmt.Errorf("%w: %s must be a positive integer", ErrInvalidBulkValue, dbCol)
		}
		return id, nil
	case "timePlannedStart", "timePlannedEnd":
		return normalizeBulkTimestamp(val)
	case "hasTimePlannedStart", "hasTimePlannedEnd":
		b, ok := val.(bool)
		if !ok {
			return nil, fmt.Errorf("%w: %s must be a boolean", ErrInvalidBulkValue, dbCol)
		}
		return b, nil
	default:
		return nil, ErrInvalidBulkValue
	}
}

func parseBulkStringSlice(val any) ([]string, error) {
	switch v := val.(type) {
	case []string:
		return v, nil
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			str, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%w: assignees must be an array of strings", ErrInvalidBulkValue)
			}
			out = append(out, str)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%w: assignees must be an array of strings", ErrInvalidBulkValue)
	}
}

func (s *TaskService) BulkUpdate(ids []int, changes map[string]any) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) {
		filtered := map[string]any{}
		setAssignees := false
		var assignees []string

		for jsonKey, v := range changes {
			if jsonKey == "Assignees" {
				rawAssignees, err := parseBulkStringSlice(v)
				if err != nil {
					return 0, err
				}
				normalized, err := s.normalizeAssignees(rawAssignees)
				if err != nil {
					return 0, err
				}
				setAssignees = true
				assignees = normalized
				continue
			}
			dbCol, allowed := bulkTaskUpdatableColumns[jsonKey]
			if !allowed {
				return 0, fmt.Errorf("%w: unknown field %q", ErrInvalidBulkValue, jsonKey)
			}
			validated, err := validateBulkTaskField(dbCol, v)
			if err != nil {
				return 0, err
			}
			filtered[dbCol] = validated
		}
		if len(filtered) == 0 && !setAssignees {
			return 0, nil
		}

		if typeID, hasType := filtered["type"].(int); hasType && s.TaskTypeRepo != nil {
			if _, err := s.TaskTypeRepo.FindOne(typeID); errors.Is(err, sql.ErrNoRows) {
				return 0, fmt.Errorf("%w: unknown task type", ErrInvalidBulkValue)
			} else if err != nil {
				return 0, err
			}
		}

		newChecklistID, hasChecklist := filtered["checklist"].(int)
		newStageID, hasStage := filtered["stage"].(int)
		switch {
		case hasChecklist && hasStage:
			if err := s.validateStageForChecklist(newChecklistID, newStageID); err != nil {
				return 0, err
			}
		case hasStage:
			if s.StageRepo != nil {
				stage, err := s.StageRepo.FindOne(newStageID)
				if errors.Is(err, sql.ErrNoRows) {
					return 0, ErrInvalidDestinationStage
				}
				if err != nil {
					return 0, err
				}
				workflowIDs, err := s.TaskRepo.WorkflowIDsForTasks(ids)
				if err != nil {
					return 0, err
				}
				for _, wfID := range workflowIDs {
					if wfID != stage.Workflow {
						return 0, ErrInvalidDestinationStage
					}
				}
			}
		case hasChecklist:
			tasks, err := s.TaskRepo.FindManyForTransfer(ids)
			if err != nil {
				return 0, err
			}
			if _, err := s.resolveTransfer(tasks, newChecklistID, nil); err != nil {
				return 0, err
			}
		}

		if setAssignees {
			return s.TaskRepo.BulkUpdateTasks(ids, filtered, true, assignees)
		}
		return s.TaskRepo.UpdateManyFields(ids, filtered)
	})
}

func (s *TaskService) BulkDelete(ids []int) (models.BulkResult, error) {
	return runBulk(ids, s.TaskRepo.DeleteMany)
}
