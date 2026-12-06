package services

import (
	"errors"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

type StageService struct {
	StageRepo *repos.StageRepo
}

var (
	ErrInvalidStageType       = errors.New("stage type must be one of: todo, doing, done")
	ErrInvalidStageColor      = errors.New("stage color is not in the allowed palette")
	ErrCannotDeleteOpenStage  = errors.New("the open stage cannot be deleted")
	ErrStageHasTasks          = errors.New("stage has tasks — provide moveTasksTo")
	ErrInvalidMoveDestination = errors.New("move destination must be an existing stage that is not being deleted")
	ErrInvalidStageOrder      = errors.New("ordered stage ids must be exactly the stages in this workflow")
)

var creatableStageTypes = map[string]struct{}{"todo": {}, "doing": {}, "done": {}}

const defaultNewStageType = "doing"

func (s *StageService) GetAllStages() ([]models.Stage, error) {
	return s.StageRepo.All()
}

func (s *StageService) CreateStage(workflowId int, stageType string) (*models.Stage, error) {
	if stageType == "" {
		stageType = defaultNewStageType
	}
	if _, ok := creatableStageTypes[stageType]; !ok {
		return nil, ErrInvalidStageType
	}
	defaults := repos.StageDefaults[stageType]
	maxPos, err := s.StageRepo.MaxPosition(workflowId)
	if err != nil {
		return nil, err
	}
	id, err := s.StageRepo.Create(&models.Stage{
		Workflow: workflowId, Color: defaults.Color, Icon: defaults.Icon,
		Position: maxPos + 1, Type: defaults.Type,
	})
	if err != nil {
		return nil, err
	}
	return s.StageRepo.FindOne(int(id))
}

// UpdateStage pins Type to the persisted value; stage-type changes go through BulkSetType.
func (s *StageService) UpdateStage(stage *models.Stage) (bool, error) {
	if !models.IsValidStageColor(stage.Color) {
		return false, ErrInvalidStageColor
	}
	current, err := s.StageRepo.FindOne(stage.ID)
	if err != nil {
		return false, err
	}
	stage.Type = current.Type
	return s.StageRepo.Update(stage)
}

func partitionByOpen(stages []models.Stage) (actable []int, skipped int) {
	actable = make([]int, 0, len(stages))
	for _, stage := range stages {
		if stage.Type == "open" {
			skipped++
			continue
		}
		actable = append(actable, stage.ID)
	}
	return actable, skipped
}

// validateMoveDestinations rejects mappings whose destination is the source
// itself, is one of the stages being deleted, does not exist, or belongs to a
// different workflow than the source stage.
func (s *StageService) validateMoveDestinations(mappings map[int]int, sourceWorkflows map[int]int, deleting map[int]struct{}) error {
	if len(mappings) == 0 {
		return nil
	}
	seen := map[int]struct{}{}
	destIds := make([]int, 0, len(mappings))
	for from, to := range mappings {
		if to == from {
			return ErrInvalidMoveDestination
		}
		if _, gone := deleting[to]; gone {
			return ErrInvalidMoveDestination
		}
		if _, dup := seen[to]; !dup {
			seen[to] = struct{}{}
			destIds = append(destIds, to)
		}
	}
	found, err := s.StageRepo.FindManyByIds(destIds)
	if err != nil {
		return err
	}
	if len(found) != len(destIds) {
		return ErrInvalidMoveDestination
	}
	destWorkflows := make(map[int]int, len(found))
	for _, st := range found {
		destWorkflows[st.ID] = st.Workflow
	}
	for from, to := range mappings {
		srcWF, ok := sourceWorkflows[from]
		if !ok || destWorkflows[to] != srcWF {
			return ErrInvalidMoveDestination
		}
	}
	return nil
}

func (s *StageService) DeleteStage(id int, moveTasksTo *int) (bool, error) {
	stage, err := s.StageRepo.FindOne(id)
	if err != nil {
		return false, err
	}
	if stage.Type == "open" {
		return false, ErrCannotDeleteOpenStage
	}
	if stage.TaskCount > 0 && moveTasksTo == nil {
		return false, ErrStageHasTasks
	}
	if moveTasksTo != nil {
		mappings := map[int]int{id: *moveTasksTo}
		sourceWorkflows := map[int]int{id: stage.Workflow}
		if err := s.validateMoveDestinations(mappings, sourceWorkflows, map[int]struct{}{id: {}}); err != nil {
			return false, err
		}
		affected, err := s.StageRepo.DeleteManyWithTaskMove([]int{id}, mappings)
		return affected > 0, err
	}
	return s.StageRepo.Delete(id)
}

func (s *StageService) ReorderStages(workflowId int, orderedStageIds []int) error {
	if err := checkBulkLimit(len(orderedStageIds)); err != nil {
		return err
	}
	orderedStageIds = dedupeInts(orderedStageIds)
	current, err := s.StageRepo.ByWorkflow(workflowId, 0)
	if err != nil {
		return err
	}
	currentIDs := make([]int, len(current))
	for i, st := range current {
		currentIDs[i] = st.ID
	}
	if !isPermutation(orderedStageIds, currentIDs) {
		return ErrInvalidStageOrder
	}
	return s.StageRepo.Reorder(workflowId, orderedStageIds)
}

func (s *StageService) BulkSetType(ids []int, stageType string) (models.BulkResult, error) {
	if err := checkBulkLimit(len(ids)); err != nil {
		return models.BulkResult{}, err
	}
	ids = dedupeInts(ids)
	if len(ids) == 0 {
		return models.BulkResult{}, nil
	}
	if _, ok := creatableStageTypes[stageType]; !ok {
		return models.BulkResult{}, ErrInvalidStageType
	}
	stages, err := s.StageRepo.FindManyByIds(ids)
	if err != nil {
		return models.BulkResult{}, err
	}
	toUpdate, skippedOpen := partitionByOpen(stages)
	affected, err := s.StageRepo.UpdateTypeMany(toUpdate, stageType)
	if err != nil {
		return models.BulkResult{}, err
	}
	return models.BulkResult{
		Success: affected,
		Skipped: skippedOpen + (len(ids) - len(stages)),
		Failed:  len(toUpdate) - affected,
	}, nil
}

func (s *StageService) BulkSetColor(ids []int, color string) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) {
		if !models.IsValidStageColor(color) {
			return 0, ErrInvalidStageColor
		}
		return s.StageRepo.UpdateColorMany(ids, color)
	})
}

func (s *StageService) BulkSetIcon(ids []int, icon string) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) { return s.StageRepo.UpdateIconMany(ids, icon) })
}

func (s *StageService) BulkDelete(ids []int, taskMappings map[int]int) (models.BulkResult, error) {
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
	stages, err := s.StageRepo.FindManyByIds(ids)
	if err != nil {
		return models.BulkResult{}, err
	}
	toDelete, skippedOpen := partitionByOpen(stages)
	deleting := make(map[int]struct{}, len(toDelete))
	for _, id := range toDelete {
		deleting[id] = struct{}{}
	}

	// Every stage being deleted that still holds tasks needs a destination in
	// the same workflow.
	filteredMappings := map[int]int{}
	sourceWorkflows := make(map[int]int, len(stages))
	for _, stage := range stages {
		sourceWorkflows[stage.ID] = stage.Workflow
		if _, ok := deleting[stage.ID]; !ok || stage.TaskCount == 0 {
			continue
		}
		dest, ok := taskMappings[stage.ID]
		if !ok {
			return models.BulkResult{}, ErrStageHasTasks
		}
		filteredMappings[stage.ID] = dest
	}
	if err := s.validateMoveDestinations(filteredMappings, sourceWorkflows, deleting); err != nil {
		return models.BulkResult{}, err
	}
	affected, err := s.StageRepo.DeleteManyWithTaskMove(toDelete, filteredMappings)
	if err != nil {
		return models.BulkResult{}, err
	}
	return models.BulkResult{
		Success: affected,
		Skipped: skippedOpen + (len(ids) - len(stages)),
		Failed:  len(toDelete) - affected,
	}, nil
}

func (s *StageService) BulkMoveStages(workflowId int, ids []int, beforeId *int) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) { return s.StageRepo.BulkMove(workflowId, ids, beforeId) })
}
