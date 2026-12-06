package services

import (
	"database/sql"
	"errors"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

var ErrInvalidTransferChecklist = errors.New("transfer checklist must be a different checklist in the same project")

type ChecklistService struct {
	ChecklistRepo *repos.ChecklistRepo
}

func (s *ChecklistService) GetChecklistsInProject(projectId int) ([]models.ChecklistDetails, error) {
	return s.ChecklistRepo.InProject(projectId)
}

func (s *ChecklistService) CreateChecklist(projectId int, name string) (*models.Checklist, error) {
	return s.ChecklistRepo.CreateChecklist(projectId, name)
}

func (s *ChecklistService) UpdateChecklist(checklist *models.Checklist) (bool, error) {
	return s.ChecklistRepo.UpdateChecklist(checklist)
}

func (s *ChecklistService) DeleteChecklist(checklistId int, transferChecklistId int) (bool, error) {
	checklist, err := s.ChecklistRepo.FindOne(int64(checklistId))
	if err != nil {
		return false, err
	}

	if transferChecklistId != 0 {
		if transferChecklistId == checklistId {
			return false, ErrInvalidTransferChecklist
		}
		target, err := s.ChecklistRepo.FindOne(int64(transferChecklistId))
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrInvalidTransferChecklist
		}
		if err != nil {
			return false, err
		}
		if target.Project != checklist.Project {
			return false, ErrInvalidTransferChecklist
		}
	}

	promoteID := 0
	if checklist.IsDefault {
		promoteID = transferChecklistId
		if promoteID == 0 {
			others, err := s.ChecklistRepo.InProject(checklist.Project)
			if err != nil {
				return false, err
			}
			for _, c := range others {
				if c.ID != checklistId {
					promoteID = c.ID
					break
				}
			}
		}
	}
	return s.ChecklistRepo.DeleteWithTransfer(checklistId, transferChecklistId, promoteID)
}
