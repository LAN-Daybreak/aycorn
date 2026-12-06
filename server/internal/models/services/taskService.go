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
	TaskRepo     *repos.TaskRepo
	TaskTypeRepo *repos.TaskTypeRepo
	// StageRepo backs the move/copy validation in taskTransferService.go:
	// stages are workflow-scoped, so a cross-project transfer has to check them.
	StageRepo *repos.StageRepo
	// AuthRepo backs ListAssignees so every user account appears as an assignee
	// suggestion automatically without a separate assignee table.
	AuthRepo *repos.AuthRepo
}

func (s *TaskService) GetAllTasks(filters *repos.TaskFilters) ([]models.TaskWithProject, error) {
	return s.TaskRepo.AllTasks(filters)
}

func (s *TaskService) GetTaskFacets(projectID *int) (*models.TaskFacets, error) {
	return s.TaskRepo.TaskFacets(projectID)
}

// ListAssignees returns the case-insensitively deduplicated, sorted union of
// all non-empty user account names and distinct non-empty task.assignee values.
// When a user name and a task string differ only in case, the user's spelling
// is preserved.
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
	// Trim and sort task assignees before deduplicating so a leading-space row
	// (e.g. "  bob  ") can't outrank a cleaner spelling ("Bob") by ASCII order.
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
	task, err := s.TaskRepo.FindOneWithProject(taskId)
	if err != nil {
		return nil, err
	}
	return task, nil
}

func (s *TaskService) GetTaskBody(taskId int) (string, error) {
	taskBody, err := s.TaskRepo.GetTaskBody(taskId)
	if err != nil {
		return "[]", err
	}

	return taskBody, nil
}

var (
	ErrInvalidTimestamp    = errors.New("timestamp must be a valid RFC3339 date")
	ErrInvalidTaskBody     = errors.New("task body must be a valid JSON array")
	ErrInvalidTaskPriority = errors.New("priority must be one of: Urgent, High, Medium, Low")
	ErrInvalidBulkValue    = errors.New("invalid value for bulk task update")
)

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
	if task.Type.ID == 0 && s.TaskTypeRepo != nil {
		defaultID, err := s.TaskTypeRepo.DefaultTypeID()
		if err != nil {
			return nil, err
		}
		task.Type.ID = defaultID
	}

	newTask, err := s.TaskRepo.CreateTask(task)
	if err != nil {
		return nil, err
	}

	return newTask, nil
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
	success, err := s.TaskRepo.UpdateTask(updatedTask)
	if err != nil {
		return false, err
	}

	return success, nil
}

func (s *TaskService) UpdateTaskBody(taskId int, body string) (bool, error) {
	if err := validateTaskBody(body); err != nil {
		return false, err
	}
	success, err := s.TaskRepo.UpdateTaskBody(taskId, body)
	if err != nil {
		return false, err
	}

	return success, nil
}

func (s *TaskService) DeleteTask(taskId int) (bool, error) {
	success, err := s.TaskRepo.DeleteTask(taskId)
	if err != nil {
		return false, err
	}

	return success, nil
}

var bulkTaskUpdatableColumns = map[string]string{
	"Stage":               "stage",
	"Priority":            "priority",
	"Type":                "type",
	"Assignee":            "assignee",
	"Checklist":           "checklist",
	"TimePlannedStart":    "timePlannedStart",
	"TimePlannedEnd":      "timePlannedEnd",
	"HasTimePlannedStart": "hasTimePlannedStart",
	"HasTimePlannedEnd":   "hasTimePlannedEnd",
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
	case "assignee":
		if val == nil {
			return "", nil
		}
		raw, ok := val.(string)
		if !ok {
			return nil, fmt.Errorf("%w: assignee must be a string", ErrInvalidBulkValue)
		}
		return raw, nil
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

func (s *TaskService) BulkUpdate(ids []int, changes map[string]any) (models.BulkResult, error) {
	if err := checkBulkLimit(len(ids)); err != nil {
		return models.BulkResult{}, err
	}
	ids = dedupeInts(ids)
	if len(ids) == 0 {
		return models.BulkResult{}, nil
	}

	filtered := map[string]any{}
	for jsonKey, v := range changes {
		dbCol, allowed := bulkTaskUpdatableColumns[jsonKey]
		if !allowed {
			return models.BulkResult{}, fmt.Errorf("%w: unknown field %q", ErrInvalidBulkValue, jsonKey)
		}
		validated, err := validateBulkTaskField(dbCol, v)
		if err != nil {
			return models.BulkResult{}, err
		}
		filtered[dbCol] = validated
	}
	if len(filtered) == 0 {
		return models.BulkResult{Skipped: len(ids)}, nil
	}

	if typeID, hasType := filtered["type"].(int); hasType && s.TaskTypeRepo != nil {
		if _, err := s.TaskTypeRepo.FindOne(typeID); errors.Is(err, sql.ErrNoRows) {
			return models.BulkResult{}, fmt.Errorf("%w: unknown task type", ErrInvalidBulkValue)
		} else if err != nil {
			return models.BulkResult{}, err
		}
	}

	newChecklistID, hasChecklist := filtered["checklist"].(int)
	newStageID, hasStage := filtered["stage"].(int)
	switch {
	case hasChecklist && hasStage:
		if err := s.validateStageForChecklist(newChecklistID, newStageID); err != nil {
			return models.BulkResult{}, err
		}
	case hasStage:
		if s.StageRepo != nil {
			stage, err := s.StageRepo.FindOne(newStageID)
			if errors.Is(err, sql.ErrNoRows) {
				return models.BulkResult{}, ErrInvalidDestinationStage
			}
			if err != nil {
				return models.BulkResult{}, err
			}
			workflowIDs, err := s.TaskRepo.WorkflowIDsForTasks(ids)
			if err != nil {
				return models.BulkResult{}, err
			}
			for _, wfID := range workflowIDs {
				if wfID != stage.Workflow {
					return models.BulkResult{}, ErrInvalidDestinationStage
				}
			}
		}
	case hasChecklist:
		tasks, err := s.TaskRepo.FindManyForTransfer(ids)
		if err != nil {
			return models.BulkResult{}, err
		}
		if _, err := s.resolveTransfer(tasks, newChecklistID, nil); err != nil {
			return models.BulkResult{}, err
		}
	}

	affected, err := s.TaskRepo.UpdateManyFields(ids, filtered)
	if err != nil {
		return models.BulkResult{}, err
	}
	return models.BulkResult{
		Success: affected,
		Skipped: len(ids) - affected, // non-existent ids: retrying won't help
	}, nil
}

func (s *TaskService) BulkDelete(ids []int) (models.BulkResult, error) {
	if err := checkBulkLimit(len(ids)); err != nil {
		return models.BulkResult{}, err
	}
	ids = dedupeInts(ids)
	if len(ids) == 0 {
		return models.BulkResult{}, nil
	}
	affected, err := s.TaskRepo.DeleteMany(ids)
	if err != nil {
		return models.BulkResult{}, err
	}
	return models.BulkResult{
		Success: affected,
		Skipped: len(ids) - affected,
	}, nil
}
