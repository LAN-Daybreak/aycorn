package services

import (
	"database/sql"
	"errors"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

var (
	ErrDefaultProjectFolder    = errors.New("the default project folder cannot be deleted")
	ErrInvalidTransferFolder   = errors.New("a different, existing folder is required to move this folder's projects to")
	ErrDefaultTaskTypeCategory = errors.New("the default task type category cannot be deleted")
	ErrInvalidTransferCategory = errors.New("a different, existing category is required to move this category's task types to")
)

type OrderedGroupService struct {
	Repo               *repos.OrderedGroupRepo
	ErrDefault         error
	ErrInvalidTransfer error
}

func (s *OrderedGroupService) GetAll() ([]models.OrderedGroup, error) {
	return s.Repo.All()
}

// Create makes an empty, unnamed group at the end of the list — the user names
// it in place rather than filling in a form first.
func (s *OrderedGroupService) Create() (*models.OrderedGroup, error) {
	max, err := s.Repo.MaxSortOrder()
	if err != nil {
		return nil, err
	}
	return s.Repo.Create(&models.OrderedGroup{Name: "", SortOrder: max + 1})
}

func (s *OrderedGroupService) Update(id int, name string) (bool, error) {
	existing, err := s.Repo.FindOne(id)
	if err != nil {
		return false, err
	}
	existing.Name = name
	return s.Repo.Update(existing)
}

func (s *OrderedGroupService) Delete(id int, transferID int) error {
	existing, err := s.Repo.FindOne(id)
	if err != nil {
		return err
	}
	if existing.IsDefault {
		return s.ErrDefault
	}

	count, err := s.Repo.CountChildren(id)
	if err != nil {
		return err
	}
	if count == 0 {
		return s.Repo.DeleteAndReassign(id, 0)
	}

	if transferID == 0 || transferID == id {
		return s.ErrInvalidTransfer
	}
	if _, err := s.Repo.FindOne(transferID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return s.ErrInvalidTransfer
		}
		return err
	}
	return s.Repo.DeleteAndReassign(id, transferID)
}

func (s *OrderedGroupService) Reorder(ids []int) error {
	if err := checkBulkLimit(len(ids)); err != nil {
		return err
	}
	return s.Repo.Reorder(ids)
}
