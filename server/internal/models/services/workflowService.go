package services

import (
	"database/sql"
	"errors"
	"log"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

type WorkflowService struct {
	WorkflowRepo *repos.WorkflowRepo
	ProjectRepo  *repos.ProjectRepo
	StageRepo    *repos.StageRepo
}

type WorkflowSummary struct {
	models.Workflow
	ProjectCount int
	StageCount   int
	Stages       []models.Stage
}

type BulkDuplicateResult struct {
	models.BulkResult
	NewIDs []int `json:"newIds"`
}

const listStagePreviewLimit = 6

var (
	defaultWorkflowStageTypes = []string{"open", "doing", "done"}
	ErrWorkflowInUse          = errors.New("workflow is in use by one or more projects")
)

func (s *WorkflowService) GetAllWorkflows() ([]WorkflowSummary, error) {
	workflows, err := s.WorkflowRepo.All()
	if err != nil {
		return nil, err
	}
	summaries := make([]WorkflowSummary, 0, len(workflows))
	for _, w := range workflows {
		count, err := s.ProjectRepo.CountByWorkflow(w.ID)
		if err != nil {
			return nil, err
		}
		stageCount, err := s.StageRepo.CountByWorkflow(w.ID)
		if err != nil {
			return nil, err
		}
		stages, err := s.StageRepo.ByWorkflow(w.ID, listStagePreviewLimit)
		if err != nil {
			return nil, err
		}
		summaries = append(summaries, WorkflowSummary{
			Workflow: w, ProjectCount: count, StageCount: stageCount, Stages: stages,
		})
	}
	return summaries, nil
}

func (s *WorkflowService) GetWorkflowDetails(id int) (*WorkflowSummary, error) {
	workflow, err := s.WorkflowRepo.FindOne(id)
	if err != nil {
		return nil, err
	}
	count, err := s.ProjectRepo.CountByWorkflow(id)
	if err != nil {
		return nil, err
	}
	stages, err := s.StageRepo.ByWorkflow(id, 0)
	if err != nil {
		return nil, err
	}
	return &WorkflowSummary{Workflow: *workflow, ProjectCount: count, Stages: stages}, nil
}

func (s *WorkflowService) CreateWorkflow() (int64, error) {
	stages := make([]models.Stage, len(defaultWorkflowStageTypes))
	for i, stageType := range defaultWorkflowStageTypes {
		d := repos.StageDefaults[stageType]
		stages[i] = models.Stage{
			Name: d.Name, Description: d.Description, Color: d.Color, Icon: d.Icon,
			Position: i + 1, Type: d.Type,
		}
	}
	return s.WorkflowRepo.CreateWithStages("", "", stages)
}

func (s *WorkflowService) UpdateWorkflow(workflow *models.Workflow) (bool, error) {
	return s.WorkflowRepo.Update(workflow)
}

func (s *WorkflowService) DeleteWorkflow(id int) (bool, error) {
	count, err := s.ProjectRepo.CountByWorkflow(id)
	if err != nil {
		return false, err
	}
	if count > 0 {
		return false, ErrWorkflowInUse
	}
	return s.WorkflowRepo.Delete(id)
}

func (s *WorkflowService) BulkDeleteWorkflows(ids []int) (models.BulkResult, error) {
	if err := checkBulkLimit(len(ids)); err != nil {
		return models.BulkResult{}, err
	}
	ids = dedupeInts(ids)
	if len(ids) == 0 {
		return models.BulkResult{}, nil
	}
	var deletable []int
	skipped := 0
	for _, id := range ids {
		count, err := s.ProjectRepo.CountByWorkflow(id)
		if err != nil {
			return models.BulkResult{}, err
		}
		if count > 0 {
			skipped++
			continue
		}
		deletable = append(deletable, id)
	}
	if len(deletable) == 0 {
		return models.BulkResult{Skipped: skipped}, nil
	}
	affected, err := s.WorkflowRepo.DeleteMany(deletable)
	if err != nil {
		return models.BulkResult{}, err
	}
	return models.BulkResult{Success: affected, Skipped: skipped + (len(deletable) - affected)}, nil
}

func (s *WorkflowService) BulkDuplicateWorkflows(ids []int) (BulkDuplicateResult, error) {
	if err := checkBulkLimit(len(ids)); err != nil {
		return BulkDuplicateResult{}, err
	}
	ids = dedupeInts(ids)
	newIDs := []int{}
	skipped, failed := 0, 0
	for _, id := range ids {
		source, err := s.WorkflowRepo.FindOne(id)
		if errors.Is(err, sql.ErrNoRows) {
			skipped++
			continue
		}
		if err != nil {
			log.Printf("BulkDuplicateWorkflows: load workflow %d: %v", id, err)
			failed++
			continue
		}
		stages, err := s.StageRepo.ByWorkflow(id, 0)
		if err != nil {
			log.Printf("BulkDuplicateWorkflows: load stages for workflow %d: %v", id, err)
			failed++
			continue
		}
		newID, err := s.WorkflowRepo.CreateWithStages(source.Name+" (copy)", source.Description, stages)
		if err != nil {
			log.Printf("BulkDuplicateWorkflows: duplicate workflow %d: %v", id, err)
			failed++
			continue
		}
		newIDs = append(newIDs, int(newID))
	}
	return BulkDuplicateResult{
		BulkResult: models.BulkResult{Success: len(newIDs), Skipped: skipped, Failed: failed},
		NewIDs:     newIDs,
	}, nil
}
