package services

import (
	"database/sql"
	"errors"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

type ProjectService struct {
	ProjectRepo   *repos.ProjectRepo
	TaskRepo      *repos.TaskRepo
	ChecklistRepo *repos.ChecklistRepo
	WorkflowRepo  *repos.WorkflowRepo
	StageRepo     *repos.StageRepo
	FolderRepo    *repos.OrderedGroupRepo
}

type projectDetails struct {
	Project    *models.Project
	Workflow   *models.Workflow
	Stages     []models.Stage
	Checklists []models.ChecklistDetails
	Tasks      []models.ChecklistTask
	TaskLinks  []models.ProjectTaskLink
}

type projectWorkflowSettings struct {
	Project  *models.Project
	Workflow *models.Workflow
	Stages   []models.Stage
}

var (
	ErrNoOpenStage         = errors.New("target workflow has no open stage")
	ErrInvalidStageMapping = errors.New("stage mapping must map a current-workflow stage to a stage in the new workflow")
	ErrInvalidPinnedOrder  = errors.New("pinned order must be a permutation of the pinned projects")
	ErrInvalidTaskOrder    = errors.New("task order must contain distinct tasks belonging to this project")
)

var bulkProjectUpdatableColumns = map[string]string{
	"Icon":  "icon",
	"Color": "color",
}

func (s *ProjectService) GetProjectWorkflowSettings(projectId int) (*projectWorkflowSettings, error) {
	project, err := s.ProjectRepo.FindOne(projectId)
	if err != nil {
		return nil, err
	}
	workflow, err := s.WorkflowRepo.FindOne(project.Workflow)
	if err != nil {
		return nil, err
	}
	stages, err := s.StageRepo.ByWorkflowForProject(project.Workflow, projectId)
	if err != nil {
		return nil, err
	}
	return &projectWorkflowSettings{Project: project, Workflow: workflow, Stages: stages}, nil
}

func (s *ProjectService) SwitchProjectWorkflow(projectId int, newWorkflowId int, mappings map[int]int) (models.BulkResult, error) {
	project, err := s.ProjectRepo.FindOne(projectId)
	if err != nil {
		return models.BulkResult{}, err
	}
	if project.Workflow == newWorkflowId {
		return models.BulkResult{}, nil
	}

	openStage, err := s.StageRepo.FirstByType(newWorkflowId, "open")
	if errors.Is(err, sql.ErrNoRows) {
		return models.BulkResult{}, ErrNoOpenStage
	}
	if err != nil {
		return models.BulkResult{}, err
	}

	newStages, err := s.StageRepo.ByWorkflow(newWorkflowId, 0)
	if err != nil {
		return models.BulkResult{}, err
	}
	oldStages, err := s.StageRepo.ByWorkflow(project.Workflow, 0)
	if err != nil {
		return models.BulkResult{}, err
	}

	validTargets := make(map[int]struct{}, len(newStages))
	for _, st := range newStages {
		validTargets[st.ID] = struct{}{}
	}
	validSources := make(map[int]struct{}, len(oldStages))
	for _, st := range oldStages {
		validSources[st.ID] = struct{}{}
	}

	for fromId, toId := range mappings {
		_, srcOK := validSources[fromId]
		_, dstOK := validTargets[toId]
		if fromId == toId || !srcOK || !dstOK {
			return models.BulkResult{}, ErrInvalidStageMapping
		}
	}

	moved, err := s.ProjectRepo.SwitchWorkflow(projectId, project.Workflow, newWorkflowId, openStage.ID, mappings)
	if err != nil {
		return models.BulkResult{}, err
	}
	return models.BulkResult{Success: moved}, nil
}

func (s *ProjectService) GetProjectDetails(projectId int, taskFilters *repos.TaskFilters) (*projectDetails, error) {
	project, err := s.ProjectRepo.FindOne(projectId)
	if err != nil {
		return nil, err
	}
	workflow, err := s.WorkflowRepo.FindOne(project.Workflow)
	if err != nil {
		return nil, err
	}
	stages, err := s.StageRepo.ByWorkflow(project.Workflow, 0)
	if err != nil {
		return nil, err
	}
	checklists, err := s.ChecklistRepo.InProject(projectId)
	if err != nil {
		return nil, err
	}
	tasks, err := s.TaskRepo.InProject(projectId, taskFilters)
	if err != nil {
		return nil, err
	}
	links, err := s.TaskRepo.ProjectTaskLinks(projectId)
	if err != nil {
		return nil, err
	}
	return &projectDetails{
		Project: project, Workflow: workflow, Stages: stages, Tasks: tasks, Checklists: checklists,
		TaskLinks: links,
	}, nil
}

func (s *ProjectService) GetAllProjects(archived *bool) ([]models.Project, error) {
	return s.ProjectRepo.All(archived)
}

func (s *ProjectService) GetPinnedProjects() ([]models.Project, error) {
	return s.ProjectRepo.FindPinnedProjects()
}

func (s *ProjectService) UpdateProject(project *models.Project) (bool, error) {
	// Zero values for Folder/Icon/Color mean "leave unchanged".
	if project.Folder == 0 || project.Icon == "" || project.Color == "" {
		existing, err := s.ProjectRepo.FindOne(project.ID)
		if err != nil {
			return false, err
		}
		if project.Folder == 0 {
			project.Folder = existing.Folder
		}
		if project.Icon == "" {
			project.Icon = existing.Icon
		}
		if project.Color == "" {
			project.Color = existing.Color
		}
	}
	return s.ProjectRepo.UpdateProject(project)
}

func (s *ProjectService) CreateProject(workflowId int, folderId int) (int64, error) {
	if folderId == 0 {
		var err error
		folderId, err = s.FolderRepo.DefaultID()
		if err != nil {
			return 0, err
		}
	}
	id, err := s.ProjectRepo.CreateProject(workflowId, folderId)
	if err != nil {
		return 0, err
	}
	if err := s.ChecklistRepo.CreateDefaultChecklist(int(id)); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *ProjectService) BulkSetPinned(ids []int, pinned bool) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) { return s.ProjectRepo.UpdateManyPinned(ids, pinned) })
}

func (s *ProjectService) BulkSetArchived(ids []int, archived bool) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) { return s.ProjectRepo.UpdateManyArchived(ids, archived) })
}

func (s *ProjectService) BulkSetFolder(ids []int, folderId int) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) {
		if _, err := s.FolderRepo.FindOne(folderId); err != nil {
			return 0, err
		}
		return s.ProjectRepo.UpdateManyFolder(ids, folderId)
	})
}

func (s *ProjectService) ReorderProjectTasks(projectId int, ids []int) (map[int]int, error) {
	if _, err := s.ProjectRepo.FindOne(projectId); err != nil {
		return nil, err
	}
	if len(dedupeInts(ids)) != len(ids) {
		return nil, ErrInvalidTaskOrder
	}
	projectTaskIDs, err := s.ProjectRepo.TaskIDsInProject(projectId)
	if err != nil {
		return nil, err
	}
	valid := make(map[int]struct{}, len(projectTaskIDs))
	for _, id := range projectTaskIDs {
		valid[id] = struct{}{}
	}
	for _, id := range ids {
		if _, ok := valid[id]; !ok {
			return nil, ErrInvalidTaskOrder
		}
	}
	return s.ProjectRepo.ReorderTasks(projectId, ids)
}

func (s *ProjectService) ReorderPinnedProjects(ids []int) (models.BulkResult, error) {
	if err := checkBulkLimit(len(ids)); err != nil {
		return models.BulkResult{}, err
	}
	ids = dedupeInts(ids)
	current, err := s.ProjectRepo.PinnedIDs()
	if err != nil {
		return models.BulkResult{}, err
	}
	if !isPermutation(ids, current) {
		return models.BulkResult{}, ErrInvalidPinnedOrder
	}
	if err := s.ProjectRepo.ReorderPinned(ids); err != nil {
		return models.BulkResult{}, err
	}
	return models.BulkResult{Success: len(ids)}, nil
}

func (s *ProjectService) DuplicateProjectConfig(sourceId int) (int, error) {
	source, err := s.ProjectRepo.FindOne(sourceId)
	if err != nil {
		return 0, err
	}
	newId64, err := s.CreateProject(source.Workflow, 0)
	if err != nil {
		return 0, err
	}
	newId := int(newId64)
	if _, err := s.ProjectRepo.UpdateProject(&models.Project{
		ID: newId, Name: source.Name + " (copy)", Workflow: source.Workflow,
		Folder: source.Folder, Icon: source.Icon, Color: source.Color,
	}); err != nil {
		return 0, err
	}
	return newId, nil
}

func (s *ProjectService) BulkUpdate(ids []int, changes map[string]any) (models.BulkResult, error) {
	return runBulk(ids, func(ids []int) (int, error) {
		filtered := filterWhitelisted(changes, bulkProjectUpdatableColumns)
		if len(filtered) == 0 {
			return 0, nil
		}
		return s.ProjectRepo.UpdateManyFields(ids, filtered)
	})
}

func (s *ProjectService) BulkDeleteProjects(ids []int) (models.BulkResult, error) {
	return runBulk(ids, s.ProjectRepo.DeleteMany)
}

func (s *ProjectService) DeleteProject(projectId int) (bool, error) {
	affected, err := s.ProjectRepo.DeleteMany([]int{projectId})
	return affected > 0, err
}
