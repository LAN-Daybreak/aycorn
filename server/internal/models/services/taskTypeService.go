package services

import (
	"database/sql"
	"errors"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

var (
	ErrDefaultTaskType      = errors.New("the default task type cannot be deleted")
	ErrTransferTypeRequired = errors.New("a transfer type is required when deleting a type that has tasks")
	ErrInvalidTransferType  = errors.New("the transfer type must be a surviving type, not one being deleted")
)

type TaskTypeService struct {
	TaskTypeRepo *repos.TaskTypeRepo
	CategoryRepo *repos.OrderedGroupRepo
}

var bulkTaskTypeUpdatableColumns = map[string]string{
	"Icon":     "icon",
	"Color":    "color",
	"Category": "category",
}

func (s *TaskTypeService) GetAll(filter string) ([]models.TaskTypeGlobal, error) {
	return s.TaskTypeRepo.AllWithCounts(filter)
}

func (s *TaskTypeService) GetInUseForProject(projectId int) ([]models.TaskType, error) {
	return s.TaskTypeRepo.InUseForProject(projectId)
}

func (s *TaskTypeService) Create(tt *models.TaskType) (*models.TaskType, error) {
	if tt.Icon == "" {
		tt.Icon = "square-check"
	}
	if tt.Color == "" {
		tt.Color = "gray"
	}
	if tt.Category == 0 {
		defaultID, err := s.CategoryRepo.DefaultID()
		if err != nil {
			return nil, err
		}
		tt.Category = defaultID
	}
	return s.TaskTypeRepo.Create(tt)
}

func (s *TaskTypeService) Update(tt *models.TaskType) (bool, error) {
	return s.TaskTypeRepo.Update(tt)
}

func (s *TaskTypeService) Delete(id int, transferToID int) error {
	existing, err := s.TaskTypeRepo.FindOne(id)
	if err != nil {
		return err
	}
	if existing.IsDefault {
		return ErrDefaultTaskType
	}
	count, err := s.TaskTypeRepo.CountTasks(id)
	if err != nil {
		return err
	}
	if count == 0 {
		return s.TaskTypeRepo.TransferAndDelete(id, 0)
	}
	if transferToID == 0 {
		return ErrTransferTypeRequired
	}
	if transferToID == id {
		return ErrInvalidTransferType
	}
	if _, err := s.TaskTypeRepo.FindOne(transferToID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidTransferType
		}
		return err
	}
	return s.TaskTypeRepo.TransferAndDelete(id, transferToID)
}

func (s *TaskTypeService) BulkUpdate(ids []int, changes map[string]any) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) {
		filtered := filterWhitelisted(changes, bulkTaskTypeUpdatableColumns)
		if len(filtered) == 0 {
			return 0, nil
		}
		return s.TaskTypeRepo.UpdateManyFields(ids, filtered)
	})
}

func (s *TaskTypeService) BulkDelete(ids []int, taskMappings map[int]int) (models.BulkResult, error) {
	if err := checkBulkLimit(len(ids)); err != nil {
		return models.BulkResult{}, err
	}
	if err := checkBulkLimit(len(taskMappings)); err != nil {
		return models.BulkResult{}, err
	}
	ids = dedupeInts(ids)
	if len(ids) == 0 {
		return models.BulkResult{}, nil
	}
	all, err := s.TaskTypeRepo.AllWithCounts("")
	if err != nil {
		return models.BulkResult{}, err
	}
	byID := make(map[int]models.TaskTypeGlobal, len(all))
	for _, t := range all {
		byID[t.ID] = t
	}

	var toDelete []int
	deleting := map[int]struct{}{}
	skipped := 0
	for _, id := range ids {
		t, ok := byID[id]
		if !ok || t.IsDefault {
			skipped++
			continue
		}
		toDelete = append(toDelete, id)
		deleting[id] = struct{}{}
	}
	if len(toDelete) == 0 {
		return models.BulkResult{Skipped: skipped}, nil
	}

	filteredMappings := map[int]int{}
	for _, id := range toDelete {
		if byID[id].TaskCount == 0 {
			continue
		}
		dest, ok := taskMappings[id]
		if !ok {
			return models.BulkResult{}, ErrTransferTypeRequired
		}
		if _, isDeleting := deleting[dest]; isDeleting || dest == id {
			return models.BulkResult{}, ErrInvalidTransferType
		}
		if _, exists := byID[dest]; !exists {
			return models.BulkResult{}, ErrInvalidTransferType
		}
		filteredMappings[id] = dest
	}

	affected, err := s.TaskTypeRepo.BulkTransferAndDelete(toDelete, filteredMappings)
	if err != nil {
		return models.BulkResult{}, err
	}
	return models.BulkResult{
		Success: affected,
		Skipped: skipped,
		Failed:  len(toDelete) - affected,
	}, nil
}
