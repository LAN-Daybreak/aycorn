package services

import (
	"database/sql"
	"errors"
	"fmt"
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

	return s.TaskRepo.UpdateTaskWithBody(updated, newBody)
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
