package services

import (
	"database/sql"
	"errors"
	"strings"

	models "github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

var (
	ErrDuplicateRelationship = errors.New("a relationship of this type already exists between these tasks")
	ErrSystemType            = errors.New("system relationship types cannot be deleted")
	ErrTypeNotFound          = errors.New("relationship type not found")
)

var behaviorColor = map[string]string{
	"blocking": "red",
	"subtask":  "emerald",
	"link":     "purple",
}

func colorForBehavior(behavior string) string {
	if c := behaviorColor[behavior]; c != "" {
		return c
	}
	return "gray"
}

func mapNoRows(err, target error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return target
	}
	return err
}

type TaskRelationshipService struct {
	TaskRelationshipRepo *repos.TaskRelationshipRepo
}

func (s *TaskRelationshipService) GetRelationshipTypes(filters *repos.TaskRelationshipTypeFilters) ([]models.TaskRelationshipType, error) {
	return s.TaskRelationshipRepo.AllTypes(filters)
}

func (s *TaskRelationshipService) GetTaskRelationships(taskId int) (models.TaskRelationshipsResult, error) {
	relationships, err := s.TaskRelationshipRepo.ForTask(taskId)
	if err != nil {
		return models.TaskRelationshipsResult{}, err
	}
	return models.TaskRelationshipsResult{Relationships: relationships}, nil
}

func (s *TaskRelationshipService) CreateRelationshipType(fromName, toName, behavior, icon string) (int, error) {
	return s.TaskRelationshipRepo.CreateType(fromName, toName, behavior, icon, colorForBehavior(behavior))
}

func (s *TaskRelationshipService) UpdateRelationshipType(id int, fromName, toName, behavior, icon string) error {
	return mapNoRows(
		s.TaskRelationshipRepo.UpdateType(id, fromName, toName, behavior, icon, colorForBehavior(behavior)),
		ErrTypeNotFound,
	)
}

func (s *TaskRelationshipService) UpdateRelationshipTypeIcon(id int, icon string) error {
	return mapNoRows(s.TaskRelationshipRepo.UpdateTypeIcon(id, icon), ErrTypeNotFound)
}

func (s *TaskRelationshipService) UpdateRelationshipTypeNames(id int, fromName, toName string) error {
	return mapNoRows(s.TaskRelationshipRepo.UpdateTypeNames(id, fromName, toName), ErrSystemType)
}

func (s *TaskRelationshipService) BulkUpdateBehavior(ids []int, behavior string) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) {
		return s.TaskRelationshipRepo.UpdateManyBehavior(ids, behavior, colorForBehavior(behavior))
	})
}

func (s *TaskRelationshipService) BulkDeleteRelationshipTypes(ids []int) (models.BulkResult, error) {
	return runBulk(ids, s.TaskRelationshipRepo.DeleteMany)
}

func (s *TaskRelationshipService) DeleteRelationshipType(id int) error {
	return mapNoRows(s.TaskRelationshipRepo.DeleteType(id), ErrSystemType)
}

func (s *TaskRelationshipService) DeleteRelationship(id int) error {
	return s.TaskRelationshipRepo.Delete(id)
}

func (s *TaskRelationshipService) CreateRelationship(fromTaskID, toTaskID, typeID int) error {
	err := s.TaskRelationshipRepo.Create(fromTaskID, toTaskID, typeID)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrDuplicateRelationship
	}
	return err
}

func (s *TaskRelationshipService) BulkCreateRelationships(typeID int, direction string, targetTaskID int, taskIDs []int) (models.BulkResult, error) {
	return runBulk(taskIDs, func(ids []int) (int, error) {
		pairs := make([][2]int, 0, len(ids))
		for _, taskID := range ids {
			if taskID == targetTaskID {
				continue
			}
			if direction == "from" {
				pairs = append(pairs, [2]int{taskID, targetTaskID})
			} else {
				pairs = append(pairs, [2]int{targetTaskID, taskID})
			}
		}
		return s.TaskRelationshipRepo.CreateMany(pairs, typeID)
	})
}
