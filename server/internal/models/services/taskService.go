package services

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

type TaskService struct {
	TaskRepo     *repos.TaskRepo
	TaskTypeRepo *repos.TaskTypeRepo
	StageRepo    *repos.StageRepo
	AuthRepo     *repos.AuthRepo
}

var ErrInvalidTimestamp = errors.New("timestamp must be a valid RFC3339 date")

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

var bulkTaskTimestampColumns = map[string]bool{
	"timePlannedStart": true,
	"timePlannedEnd":   true,
}

func (s *TaskService) GetAllTasks(filters *repos.TaskFilters) ([]models.TaskWithProject, error) {
	return s.TaskRepo.AllTasks(filters)
}

func (s *TaskService) GetTaskFacets(projectID *int) (*models.TaskFacets, error) {
	return s.TaskRepo.TaskFacets(projectID)
}

// ListAssignees returns the case-insensitively deduplicated, sorted union of
// non-empty user account names and distinct non-empty task.assignee values,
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

func (s *TaskService) CreateChecklistTask(task *models.ChecklistTask) (*models.ChecklistTask, error) {
	if task.Type.ID == 0 && s.TaskTypeRepo != nil {
		defaultID, err := s.TaskTypeRepo.DefaultTypeID()
		if err != nil {
			return nil, err
		}
		task.Type.ID = defaultID
	}
	return s.TaskRepo.CreateTask(task)
}

func (s *TaskService) UpdateTask(updatedTask *models.ChecklistTask) (bool, error) {
	return s.TaskRepo.UpdateTask(updatedTask)
}

func (s *TaskService) UpdateTaskBody(taskId int, body string) (bool, error) {
	return s.TaskRepo.UpdateTaskBody(taskId, body)
}

func (s *TaskService) DeleteTask(taskId int) (bool, error) {
	return s.TaskRepo.DeleteTask(taskId)
}

func normalizeBulkTimestamp(val any) (any, error) {
	if val == nil {
		return nil, nil
	}
	raw, ok := val.(string)
	if !ok {
		return nil, ErrInvalidTimestamp
	}
	normalized, err := timefmt.Normalize(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidTimestamp, raw)
	}
	return normalized, nil
}

func (s *TaskService) BulkUpdate(ids []int, changes map[string]any) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) {
		filtered := filterWhitelisted(changes, bulkTaskUpdatableColumns)
		for dbCol, v := range filtered {
			if bulkTaskTimestampColumns[dbCol] {
				normalized, err := normalizeBulkTimestamp(v)
				if err != nil {
					return 0, err
				}
				filtered[dbCol] = normalized
			}
		}
		if len(filtered) == 0 {
			return 0, nil
		}
		return s.TaskRepo.UpdateManyFields(ids, filtered)
	})
}

func (s *TaskService) BulkDelete(ids []int) (models.BulkResult, error) {
	return runBulk(ids, s.TaskRepo.DeleteMany)
}
