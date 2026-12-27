package mcpserver

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	"github.com/waseem-polus/aycorn/server/internal/plate"
	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

func boolPtr(b bool) *bool { return &b }

func isValidPriority(p string) bool {
	switch p {
	case "Urgent", "High", "Medium", "Low":
		return true
	default:
		return false
	}
}

func resolveLocation(tz string, fallback *time.Location) (*time.Location, error) {
	trimmed := strings.TrimSpace(tz)
	if trimmed == "" {
		if fallback != nil {
			return fallback, nil
		}
		return time.Local, nil
	}
	loc, err := time.LoadLocation(trimmed)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: use an IANA timezone name such as America/Chicago or UTC", tz)
	}
	return loc, nil
}

// parseFlexibleTime parses a YYYY-MM-DD date-only value as local midnight in
// loc (matching the frontend's toApiDayStart UTC conversion) or an RFC3339
// timestamp with explicit time.
func parseFlexibleTime(raw string, loc *time.Location) (*time.Time, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, false, nil
	}
	if loc == nil {
		loc = time.Local
	}
	if len(trimmed) == 10 {
		if t, err := time.ParseInLocation("2006-01-02", trimmed, loc); err == nil {
			utc := t.UTC()
			return &utc, false, nil
		}
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		utc := t.UTC()
		return &utc, true, nil
	}
	return nil, false, fmt.Errorf("invalid timestamp %q: use RFC3339 (e.g. 2026-06-01T14:00:00Z) or YYYY-MM-DD", raw)
}

func parseFilterDateBound(raw string, endOfDay bool, loc *time.Location) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if loc == nil {
		loc = time.Local
	}
	if len(trimmed) == 10 {
		t, err := time.ParseInLocation("2006-01-02", trimmed, loc)
		if err == nil {
			if endOfDay {
				// The next local midnight can be 23 or 25 hours away.
				t = t.AddDate(0, 0, 1).Add(-time.Second)
			}
			return t.UTC().Format(timefmt.Layout), nil
		}
	}
	normalized, err := timefmt.Normalize(trimmed)
	if err != nil {
		return "", fmt.Errorf("invalid date %q: use YYYY-MM-DD or RFC3339", raw)
	}
	return normalized, nil
}

func formatTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func formatPlannedDate(t *time.Time, hasTime bool, loc *time.Location) string {
	if t == nil {
		return ""
	}
	if !hasTime {
		if loc == nil {
			loc = time.Local
		}
		return t.In(loc).Format("2006-01-02")
	}
	return t.UTC().Format(time.RFC3339)
}

// friendlyToolError converts internal SQLite/service sentinel errors into clear
// messages without leaking raw database internals.
func friendlyToolError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, services.ErrInvalidPriority),
		errors.Is(err, services.ErrInvalidPlannedDates),
		errors.Is(err, services.ErrChecklistNotInProj),
		errors.Is(err, services.ErrProjectHasNoChecklst),
		errors.Is(err, services.ErrInvalidTaskType),
		errors.Is(err, services.ErrNoOpenStage),
		errors.Is(err, services.ErrInvalidDestinationStage),
		errors.Is(err, services.ErrDuplicateRelationship),
		errors.Is(err, services.ErrTypeNotFound),
		errors.Is(err, services.ErrInvalidDocumentKind),
		errors.Is(err, services.ErrInvalidDocumentTitle),
		errors.Is(err, services.ErrInvalidDocumentBody),
		errors.Is(err, services.ErrDocumentNotMarkdown),
		errors.Is(err, services.ErrInvalidMarkdownEncoding),
		errors.Is(err, services.ErrInvalidTagName),
		errors.Is(err, services.ErrInvalidTagColor),
		errors.Is(err, services.ErrInvalidTagIDs),
		errors.Is(err, services.ErrDuplicateDocumentTag),
		errors.Is(err, services.ErrDocumentTaskProjectMismatch),
		errors.Is(err, services.ErrInvalidLinkedFilter),
		errors.Is(err, services.ErrInvalidDocumentID),
		errors.Is(err, services.ErrConflictingMarkdownUpdate),
		errors.Is(err, services.ErrConflictingTagUpdate),
		errors.Is(err, services.ErrInvalidTaskID),
		errors.Is(err, services.ErrBulkLimitExceeded),
		errors.Is(err, services.ErrInvalidDocumentLinkType),
		errors.Is(err, services.ErrManualReferenceLinkNotAllowed),
		errors.Is(err, services.ErrSelfDocumentLink),
		errors.Is(err, services.ErrDocumentLinkProjectMismatch),
		errors.Is(err, services.ErrDocumentLinkCycle),
		errors.Is(err, services.ErrSequenceLinkAlreadyExists),
		errors.Is(err, services.ErrInvalidDocumentLinkLabel),
		errors.Is(err, services.ErrInvalidDocumentLinkID),
		errors.Is(err, services.ErrInvalidLinkTargetID):
		return err
	case errors.Is(err, sql.ErrNoRows):
		return errors.New("requested resource not found")
	case strings.Contains(err.Error(), "FOREIGN KEY constraint failed"):
		return errors.New("referenced ID does not exist")
	default:
		return errors.New("operation failed due to an internal error")
	}
}

type taskSummaryDTO struct {
	ID           int      `json:"id"`
	ProjectID    int      `json:"project_id,omitempty"`
	ChecklistID  int      `json:"checklist_id"`
	Checklist    string   `json:"checklist_name"`
	StageID      int      `json:"stage_id"`
	Name         string   `json:"name"`
	Priority     string   `json:"priority"`
	Assignees    []string `json:"assignees"`
	TypeID       int      `json:"type_id"`
	TypeName     string   `json:"type_name"`
	PlannedStart string   `json:"planned_start,omitempty"`
	PlannedEnd   string   `json:"planned_end,omitempty"`
	HasStartTime bool     `json:"has_start_time"`
	HasEndTime   bool     `json:"has_end_time"`
	CompletedAt  string   `json:"completed_at,omitempty"`
	CreatedAt    string   `json:"created_at,omitempty"`
	ModifiedAt   string   `json:"modified_at,omitempty"`
}

func toTaskSummary(t models.ChecklistTask, projectID int, loc *time.Location) taskSummaryDTO {
	assignees := t.Assignees
	if assignees == nil {
		assignees = []string{}
	}
	return taskSummaryDTO{
		ID:           t.ID,
		ProjectID:    projectID,
		ChecklistID:  t.Checklist,
		Checklist:    t.ChecklistName,
		StageID:      t.Stage,
		Name:         t.Name,
		Priority:     t.Priority,
		Assignees:    assignees,
		TypeID:       t.Type.ID,
		TypeName:     t.Type.Name,
		PlannedStart: formatPlannedDate(t.TimePlannedStart, t.HasTimePlannedStart, loc),
		PlannedEnd:   formatPlannedDate(t.TimePlannedEnd, t.HasTimePlannedEnd, loc),
		HasStartTime: t.HasTimePlannedStart,
		HasEndTime:   t.HasTimePlannedEnd,
		CompletedAt:  formatTimePtr(t.TimeCompleted),
		CreatedAt:    formatTimePtr(t.TimeCreated),
		ModifiedAt:   formatTimePtr(t.TimeModified),
	}
}

func registerTools(s *mcp.Server, deps Deps) {
	registerProjectTools(s, deps)
	registerMetadataTools(s, deps)
	registerTaskTools(s, deps)
	registerRelationshipTools(s, deps)
	registerDocumentTools(s, deps)
}

func registerProjectTools(s *mcp.Server, deps Deps) {
	type listProjectsIn struct {
		Status string `json:"status,omitempty" jsonschema:"Filter by archive status: 'active' (default), 'archived', or 'all'"`
	}
	type projectItem struct {
		ID            int    `json:"id"`
		Name          string `json:"name"`
		Icon          string `json:"icon"`
		Color         string `json:"color"`
		Pinned        bool   `json:"pinned"`
		Archived      bool   `json:"archived"`
		FolderID      int    `json:"folder_id"`
		WorkflowID    int    `json:"workflow_id"`
		WorkflowName  string `json:"workflow_name"`
		TaskCount     int    `json:"task_count"`
		DoneTaskCount int    `json:"done_task_count"`
	}
	type listProjectsOut struct {
		Projects []projectItem `json:"projects"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_projects",
		Description: "List Aycorn projects with their workflow IDs, pinned/archived state, and task progress counts.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in listProjectsIn) (*mcp.CallToolResult, listProjectsOut, error) {
		var archived *bool
		switch strings.ToLower(strings.TrimSpace(in.Status)) {
		case "", "active":
			f := false
			archived = &f
		case "archived":
			t := true
			archived = &t
		case "all":
			archived = nil
		default:
			return nil, listProjectsOut{}, fmt.Errorf("invalid status %q: expected 'active', 'archived', or 'all'", in.Status)
		}

		projects, err := deps.ProjectService.GetAllProjects(archived)
		if err != nil {
			return nil, listProjectsOut{}, friendlyToolError(err)
		}
		out := make([]projectItem, 0, len(projects))
		for _, p := range projects {
			out = append(out, projectItem{
				ID:            p.ID,
				Name:          p.Name,
				Icon:          p.Icon,
				Color:         p.Color,
				Pinned:        p.Pinned,
				Archived:      p.Archived,
				FolderID:      p.Folder,
				WorkflowID:    p.Workflow,
				WorkflowName:  p.WorkflowName,
				TaskCount:     p.TaskCount,
				DoneTaskCount: p.DoneTaskCount,
			})
		}
		return nil, listProjectsOut{Projects: out}, nil
	})

	type getProjectIn struct {
		ProjectID int    `json:"project_id" jsonschema:"The project ID to inspect"`
		Search    string `json:"search,omitempty" jsonschema:"Optional substring search on task name"`
		Timezone  string `json:"timezone,omitempty" jsonschema:"Optional IANA timezone for formatting date-only planned dates"`
	}
	type stageItem struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		Position int    `json:"position"`
	}
	type checklistItem struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		IsDefault   bool   `json:"is_default"`
		DoneCount   int    `json:"done_count"`
		TotalCount  int    `json:"total_count"`
	}
	type getProjectOut struct {
		ID           int              `json:"id"`
		Name         string           `json:"name"`
		Archived     bool             `json:"archived"`
		WorkflowID   int              `json:"workflow_id"`
		WorkflowName string           `json:"workflow_name"`
		Stages       []stageItem      `json:"stages"`
		Checklists   []checklistItem  `json:"checklists"`
		Tasks        []taskSummaryDTO `json:"tasks"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_project",
		Description: "Get full details for a single project: its workflow stages (with IDs and types), checklists, and tasks.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in getProjectIn) (*mcp.CallToolResult, getProjectOut, error) {
		if in.ProjectID <= 0 {
			return nil, getProjectOut{}, errors.New("project_id must be a positive integer")
		}
		loc, err := resolveLocation(in.Timezone, deps.DefaultLocation)
		if err != nil {
			return nil, getProjectOut{}, err
		}
		filters := &repos.TaskFilters{SearchQuery: strings.TrimSpace(in.Search)}
		details, err := deps.ProjectService.GetProjectDetails(in.ProjectID, filters)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, getProjectOut{}, fmt.Errorf("project %d not found", in.ProjectID)
		}
		if err != nil {
			return nil, getProjectOut{}, friendlyToolError(err)
		}

		stages := make([]stageItem, 0, len(details.Stages))
		for _, st := range details.Stages {
			stages = append(stages, stageItem{ID: st.ID, Name: st.Name, Type: st.Type, Position: st.Position})
		}
		checklists := make([]checklistItem, 0, len(details.Checklists))
		for _, cl := range details.Checklists {
			checklists = append(checklists, checklistItem{
				ID:          cl.ID,
				Name:        cl.Name,
				Description: cl.Description,
				IsDefault:   cl.IsDefault,
				DoneCount:   cl.DoneCount,
				TotalCount:  cl.TotalCount,
			})
		}
		tasks := make([]taskSummaryDTO, 0, len(details.Tasks))
		for _, t := range details.Tasks {
			tasks = append(tasks, toTaskSummary(t, details.Project.ID, loc))
		}
		return nil, getProjectOut{
			ID:           details.Project.ID,
			Name:         details.Project.Name,
			Archived:     details.Project.Archived,
			WorkflowID:   details.Workflow.ID,
			WorkflowName: details.Workflow.Name,
			Stages:       stages,
			Checklists:   checklists,
			Tasks:        tasks,
		}, nil
	})

	type createProjectIn struct {
		Name       string `json:"name" jsonschema:"Project name"`
		WorkflowID int    `json:"workflow_id,omitempty" jsonschema:"Optional workflow ID; defaults to the first available workflow"`
		FolderID   int    `json:"folder_id,omitempty" jsonschema:"Optional project folder ID; defaults to the default folder"`
	}
	type createProjectOut struct {
		ID         int    `json:"id"`
		Name       string `json:"name"`
		WorkflowID int    `json:"workflow_id"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_project",
		Description: "Create a new Aycorn project with a default checklist.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in createProjectIn) (*mcp.CallToolResult, createProjectOut, error) {
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, createProjectOut{}, errors.New("name is required")
		}
		workflowID := in.WorkflowID
		if workflowID == 0 {
			workflows, err := deps.WorkflowService.GetAllWorkflows()
			if err != nil {
				return nil, createProjectOut{}, friendlyToolError(err)
			}
			if len(workflows) == 0 {
				return nil, createProjectOut{}, errors.New("no workflows exist; create a workflow first")
			}
			workflowID = workflows[0].ID
		} else {
			if _, err := deps.WorkflowService.GetWorkflowDetails(workflowID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return nil, createProjectOut{}, fmt.Errorf("workflow %d not found", workflowID)
				}
				return nil, createProjectOut{}, friendlyToolError(err)
			}
		}

		if in.FolderID != 0 && deps.ProjectFolderService != nil {
			folders, err := deps.ProjectFolderService.GetAll()
			if err != nil {
				return nil, createProjectOut{}, friendlyToolError(err)
			}
			found := false
			for _, f := range folders {
				if f.ID == in.FolderID {
					found = true
					break
				}
			}
			if !found {
				return nil, createProjectOut{}, fmt.Errorf("project folder %d not found", in.FolderID)
			}
		}

		id, err := deps.ProjectService.CreateProject(workflowID, in.FolderID)
		if err != nil {
			return nil, createProjectOut{}, friendlyToolError(err)
		}
		if _, err := deps.ProjectService.UpdateProject(&models.Project{
			ID:       int(id),
			Name:     name,
			Workflow: workflowID,
		}); err != nil {
			return nil, createProjectOut{}, friendlyToolError(err)
		}
		return nil, createProjectOut{ID: int(id), Name: name, WorkflowID: workflowID}, nil
	})

	type createChecklistIn struct {
		ProjectID int    `json:"project_id" jsonschema:"Target project ID"`
		Name      string `json:"name" jsonschema:"Checklist name"`
	}
	type createChecklistOut struct {
		ID        int    `json:"id"`
		ProjectID int    `json:"project_id"`
		Name      string `json:"name"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_checklist",
		Description: "Create a new checklist inside an existing project.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in createChecklistIn) (*mcp.CallToolResult, createChecklistOut, error) {
		if in.ProjectID <= 0 {
			return nil, createChecklistOut{}, errors.New("project_id must be a positive integer")
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, createChecklistOut{}, errors.New("name is required")
		}
		if _, err := deps.ProjectService.GetProjectDetails(in.ProjectID, &repos.TaskFilters{}); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, createChecklistOut{}, fmt.Errorf("project %d not found", in.ProjectID)
			}
			return nil, createChecklistOut{}, friendlyToolError(err)
		}
		cl, err := deps.ChecklistService.CreateChecklist(in.ProjectID, name)
		if err != nil {
			return nil, createChecklistOut{}, friendlyToolError(err)
		}
		return nil, createChecklistOut{ID: cl.ID, ProjectID: cl.Project, Name: cl.Name}, nil
	})
}

func registerMetadataTools(s *mcp.Server, deps Deps) {
	type emptyIn struct{}
	type workflowStage struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		Position int    `json:"position"`
	}
	type workflowItem struct {
		ID           int             `json:"id"`
		Name         string          `json:"name"`
		Description  string          `json:"description,omitempty"`
		ProjectCount int             `json:"project_count"`
		Stages       []workflowStage `json:"stages"`
	}
	type listWorkflowsOut struct {
		Workflows []workflowItem `json:"workflows"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_workflows",
		Description: "List all workflows and their ordered stages (open, todo, doing, done).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, listWorkflowsOut, error) {
		wfs, err := deps.WorkflowService.GetAllWorkflows()
		if err != nil {
			return nil, listWorkflowsOut{}, friendlyToolError(err)
		}
		out := make([]workflowItem, 0, len(wfs))
		for _, w := range wfs {
			details, err := deps.WorkflowService.GetWorkflowDetails(w.ID)
			if err != nil {
				return nil, listWorkflowsOut{}, friendlyToolError(err)
			}
			stages := make([]workflowStage, 0, len(details.Stages))
			for _, st := range details.Stages {
				stages = append(stages, workflowStage{ID: st.ID, Name: st.Name, Type: st.Type, Position: st.Position})
			}
			out = append(out, workflowItem{
				ID:           w.ID,
				Name:         w.Name,
				Description:  w.Description,
				ProjectCount: w.ProjectCount,
				Stages:       stages,
			})
		}
		return nil, listWorkflowsOut{Workflows: out}, nil
	})

	type taskTypeItem struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		IsDefault   bool   `json:"is_default"`
		TaskCount   int    `json:"task_count"`
	}
	type listTaskTypesOut struct {
		TaskTypes []taskTypeItem `json:"task_types"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_task_types",
		Description: "List all available global task types (every type can be used in any project).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, listTaskTypesOut, error) {
		types, err := deps.TaskTypeService.GetAll("")
		if err != nil {
			return nil, listTaskTypesOut{}, friendlyToolError(err)
		}
		out := make([]taskTypeItem, 0, len(types))
		for _, tt := range types {
			out = append(out, taskTypeItem{
				ID:          tt.ID,
				Name:        tt.Name,
				Description: tt.Description,
				IsDefault:   tt.IsDefault,
				TaskCount:   tt.TaskCount,
			})
		}
		return nil, listTaskTypesOut{TaskTypes: out}, nil
	})

	type listAssigneesOut struct {
		Assignees []string `json:"assignees"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_assignees",
		Description: "List known assignee names (user accounts and existing task assignees).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, listAssigneesOut, error) {
		assignees, err := deps.TaskService.ListAssignees()
		if err != nil {
			return nil, listAssigneesOut{}, friendlyToolError(err)
		}
		return nil, listAssigneesOut{Assignees: assignees}, nil
	})
}

func registerTaskTools(s *mcp.Server, deps Deps) {
	type listTasksIn struct {
		ProjectID         int      `json:"project_id,omitempty" jsonschema:"Optional project ID filter"`
		Search            string   `json:"search,omitempty" jsonschema:"Optional substring match on task name"`
		StageIDs          []int    `json:"stage_ids,omitempty" jsonschema:"Optional list of stage IDs to include"`
		ChecklistIDs      []int    `json:"checklist_ids,omitempty" jsonschema:"Optional list of checklist IDs to include"`
		TypeIDs           []int    `json:"type_ids,omitempty" jsonschema:"Optional list of task type IDs to include"`
		Priorities        []string `json:"priorities,omitempty" jsonschema:"Optional priority filter: Urgent, High, Medium, Low"`
		Assignees         []string `json:"assignees,omitempty" jsonschema:"Optional assignee names"`
		PlannedFrom       string   `json:"planned_from,omitempty" jsonschema:"Optional lower bound on planned dates (YYYY-MM-DD or RFC3339)"`
		PlannedTo         string   `json:"planned_to,omitempty" jsonschema:"Optional upper bound on planned dates (YYYY-MM-DD or RFC3339)"`
		CompletedPresence string   `json:"completed_presence,omitempty" jsonschema:"Optional: 'any' (only completed) or 'none' (only incomplete)"`
		Timezone          string   `json:"timezone,omitempty" jsonschema:"Optional IANA timezone for interpreting/formatting date-only planned dates"`
		Limit             int      `json:"limit,omitempty" jsonschema:"Max tasks to return (default 50, max 200)"`
		Offset            int      `json:"offset,omitempty" jsonschema:"Number of matching tasks to skip (default 0). For the next page, increase by the number returned."`
	}
	type listTasksOut struct {
		Total int              `json:"total"`
		Tasks []taskSummaryDTO `json:"tasks"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_tasks",
		Description: "Search and filter tasks across all projects or within a specific project.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in listTasksIn) (*mcp.CallToolResult, listTasksOut, error) {
		loc, err := resolveLocation(in.Timezone, deps.DefaultLocation)
		if err != nil {
			return nil, listTasksOut{}, err
		}
		filters := &repos.TaskFilters{
			SearchQuery: strings.TrimSpace(in.Search),
			TypeIDQuery: in.TypeIDs,
		}
		if in.ProjectID > 0 {
			filters.ProjectIDQuery = []int{in.ProjectID}
		}
		for _, id := range in.StageIDs {
			filters.StageQuery = append(filters.StageQuery, strconv.Itoa(id))
		}
		for _, id := range in.ChecklistIDs {
			filters.ChecklistQuery = append(filters.ChecklistQuery, strconv.Itoa(id))
		}
		for _, p := range in.Priorities {
			if !isValidPriority(p) {
				return nil, listTasksOut{}, fmt.Errorf("invalid priority %q: must be Urgent, High, Medium, or Low", p)
			}
			filters.PriorityQuery = append(filters.PriorityQuery, p)
		}
		filters.AssigneeQuery = in.Assignees

		if in.PlannedFrom != "" {
			n, err := parseFilterDateBound(in.PlannedFrom, false, loc)
			if err != nil {
				return nil, listTasksOut{}, fmt.Errorf("planned_from: %w", err)
			}
			filters.PlannedFrom = n
		}
		if in.PlannedTo != "" {
			n, err := parseFilterDateBound(in.PlannedTo, true, loc)
			if err != nil {
				return nil, listTasksOut{}, fmt.Errorf("planned_to: %w", err)
			}
			filters.PlannedTo = n
		}
		if in.CompletedPresence != "" && in.CompletedPresence != "any" && in.CompletedPresence != "none" {
			return nil, listTasksOut{}, fmt.Errorf("invalid completed_presence %q: expected 'any' or 'none'", in.CompletedPresence)
		}
		filters.CompletedPresence = in.CompletedPresence

		if in.Offset < 0 {
			return nil, listTasksOut{}, errors.New("offset must be non-negative")
		}
		tasks, total, err := deps.TaskService.GetTaskPage(filters, in.Limit, in.Offset)
		if err != nil {
			return nil, listTasksOut{}, friendlyToolError(err)
		}

		out := make([]taskSummaryDTO, 0, len(tasks))
		for _, t := range tasks {
			out = append(out, toTaskSummary(t.ChecklistTask, t.ProjectID, loc))
		}
		return nil, listTasksOut{Total: total, Tasks: out}, nil
	})

	type getTaskIn struct {
		TaskID   int    `json:"task_id" jsonschema:"Task ID to retrieve"`
		Timezone string `json:"timezone,omitempty" jsonschema:"Optional IANA timezone for formatting date-only planned dates"`
	}
	type taskRelationshipDTO struct {
		ID            int    `json:"id"`
		Direction     string `json:"direction"`
		Label         string `json:"label"`
		Behavior      string `json:"behavior"`
		OtherTaskID   int    `json:"other_task_id"`
		OtherTaskName string `json:"other_task_name"`
		OtherIsDone   bool   `json:"other_is_done"`
	}
	type taskAttachmentDTO struct {
		ID        int    `json:"id"`
		Mime      string `json:"mime"`
		SizeBytes int    `json:"size_bytes"`
	}
	type getTaskOut struct {
		taskSummaryDTO
		StageName                string                  `json:"stage_name,omitempty"`
		StageType                string                  `json:"stage_type,omitempty"`
		BodyMarkdown             string                  `json:"body_markdown"`
		BodyLossy                bool                    `json:"body_lossy"`
		Attachments              []taskAttachmentDTO     `json:"attachments"`
		Relationships            []taskRelationshipDTO   `json:"relationships"`
		LinkedDocuments          []taskLinkedDocumentDTO `json:"linked_documents"`
		OutdatedDocumentsWarning string                  `json:"outdated_documents_warning,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_task",
		Description: "Get task details, including the Markdown description, stage, relationships, and linked_documents with warnings for outdated documents. If body_lossy is true, replacing body_markdown can discard rich formatting. Use get_task_attachment with an ID from attachments to view a screenshot.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in getTaskIn) (*mcp.CallToolResult, getTaskOut, error) {
		if in.TaskID <= 0 {
			return nil, getTaskOut{}, errors.New("task_id must be a positive integer")
		}
		loc, err := resolveLocation(in.Timezone, deps.DefaultLocation)
		if err != nil {
			return nil, getTaskOut{}, err
		}
		task, err := deps.TaskService.GetTask(in.TaskID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, getTaskOut{}, fmt.Errorf("task %d not found", in.TaskID)
		}
		if err != nil {
			return nil, getTaskOut{}, friendlyToolError(err)
		}

		rels, err := deps.TaskRelationshipService.GetTaskRelationships(in.TaskID)
		if err != nil {
			return nil, getTaskOut{}, friendlyToolError(err)
		}
		relDTOs := make([]taskRelationshipDTO, 0, len(rels.Relationships))
		for _, r := range rels.Relationships {
			label := r.Type.FromName
			if r.Direction == "to" {
				label = r.Type.ToName
			}
			relDTOs = append(relDTOs, taskRelationshipDTO{
				ID:            r.ID,
				Direction:     r.Direction,
				Label:         label,
				Behavior:      r.Type.Behavior,
				OtherTaskID:   r.Other.ID,
				OtherTaskName: r.Other.Name,
				OtherIsDone:   r.Other.IsDone,
			})
		}

		linkedDocs := []taskLinkedDocumentDTO{}
		var outdatedNames []string
		if deps.DocumentService != nil {
			docs, err := deps.DocumentService.ListByTask(in.TaskID)
			if err != nil {
				return nil, getTaskOut{}, friendlyToolError(err)
			}
			linkedDocs = make([]taskLinkedDocumentDTO, 0, len(docs))
			for _, d := range docs {
				linkedDocs = append(linkedDocs, taskLinkedDocumentDTO{
					ID:         d.ID,
					Title:      d.Title,
					Kind:       d.Kind,
					IsOutdated: d.IsOutdated,
					Tags:       toDocumentTagDTOs(d.Tags),
				})
				if d.IsOutdated {
					outdatedNames = append(outdatedNames, fmt.Sprintf("%q (id=%d)", d.Title, d.ID))
				}
			}
		}
		var outdatedDocsWarning string
		if len(outdatedNames) > 0 {
			outdatedDocsWarning = fmt.Sprintf(
				"WARNING: Linked document(s) %s are marked OUTDATED. Treat their contents as potentially stale and verify against current code or up-to-date documents before relying on them.",
				strings.Join(outdatedNames, ", "),
			)
		}

		var stageName, stageType string
		if details, err := deps.ProjectService.GetProjectWorkflowSettings(task.ProjectID); err == nil {
			for _, st := range details.Stages {
				if st.ID == task.Stage {
					stageName = st.Name
					stageType = st.Type
					break
				}
			}
		}

		body := plate.ParseBody(task.Body)
		bodyMD, bodyLossy := body.MarkdownWithMeta()
		images, err := deps.AttachmentService.ListBodyImages(task.ID, body)
		if err != nil {
			return nil, getTaskOut{}, friendlyToolError(err)
		}
		attachments := make([]taskAttachmentDTO, 0, len(images))
		for _, a := range images {
			attachments = append(attachments, taskAttachmentDTO{ID: a.ID, Mime: a.Mime, SizeBytes: a.Size})
		}

		return nil, getTaskOut{
			taskSummaryDTO:           toTaskSummary(task.ChecklistTask, task.ProjectID, loc),
			StageName:                stageName,
			StageType:                stageType,
			BodyMarkdown:             bodyMD,
			BodyLossy:                bodyLossy,
			Attachments:              attachments,
			Relationships:            relDTOs,
			LinkedDocuments:          linkedDocs,
			OutdatedDocumentsWarning: outdatedDocsWarning,
		}, nil
	})

	type getTaskAttachmentIn struct {
		TaskID       int `json:"task_id" jsonschema:"ID of the task containing the image"`
		AttachmentID int `json:"attachment_id" jsonschema:"Image ID from get_task attachments"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_task_attachment",
		Description: "View one uploaded image from the current task description. Pass the task_id and an attachment_id from get_task. Returns image content. External URLs are never fetched.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in getTaskAttachmentIn) (*mcp.CallToolResult, any, error) {
		if in.TaskID <= 0 || in.AttachmentID <= 0 {
			return nil, nil, errors.New("task_id and attachment_id must be positive integers")
		}
		a, err := deps.AttachmentService.GetBodyImage(in.TaskID, in.AttachmentID)
		if err != nil {
			return nil, nil, friendlyToolError(err)
		}
		return &mcp.CallToolResult{Content: []mcp.Content{
			&mcp.ImageContent{MIMEType: a.Mime, Data: a.Data},
		}}, nil, nil
	})

	type createTaskIn struct {
		ProjectID    int      `json:"project_id" jsonschema:"Project ID where the task will be created"`
		ChecklistID  int      `json:"checklist_id,omitempty" jsonschema:"Optional checklist ID inside the project; defaults to the project's default checklist"`
		StageID      int      `json:"stage_id,omitempty" jsonschema:"Optional stage ID from the project's workflow; defaults to the workflow's open stage"`
		Name         string   `json:"name" jsonschema:"Task title"`
		BodyMarkdown string   `json:"body_markdown,omitempty" jsonschema:"Optional Markdown description (converted to Plate.js format)"`
		Priority     string   `json:"priority,omitempty" jsonschema:"Priority: Urgent, High, Medium (default), or Low"`
		Assignees    []string `json:"assignees,omitempty" jsonschema:"Optional list of assignee names"`
		TypeID       int      `json:"type_id,omitempty" jsonschema:"Optional task type ID; defaults to the default task type"`
		PlannedStart string   `json:"planned_start,omitempty" jsonschema:"Optional planned start date (YYYY-MM-DD in timezone or RFC3339)"`
		PlannedEnd   string   `json:"planned_end,omitempty" jsonschema:"Optional planned end date (YYYY-MM-DD in timezone or RFC3339; requires planned_start)"`
		Timezone     string   `json:"timezone,omitempty" jsonschema:"Optional IANA timezone (e.g. America/Chicago) for date-only planned_start/planned_end; defaults to server AYCORN_TZ/TZ"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_task",
		Description: "Create a new task in a project. Automatically uses the project's default checklist, open stage, and default task type when omitted.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in createTaskIn) (*mcp.CallToolResult, taskSummaryDTO, error) {
		if in.ProjectID <= 0 {
			return nil, taskSummaryDTO{}, errors.New("project_id must be a positive integer")
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, taskSummaryDTO{}, errors.New("name is required")
		}
		loc, err := resolveLocation(in.Timezone, deps.DefaultLocation)
		if err != nil {
			return nil, taskSummaryDTO{}, err
		}

		plannedStart, hasStart, err := parseFlexibleTime(in.PlannedStart, loc)
		if err != nil {
			return nil, taskSummaryDTO{}, fmt.Errorf("planned_start: %w", err)
		}
		plannedEnd, hasEnd, err := parseFlexibleTime(in.PlannedEnd, loc)
		if err != nil {
			return nil, taskSummaryDTO{}, fmt.Errorf("planned_end: %w", err)
		}

		created, err := deps.TaskService.CreateTaskInProject(in.ProjectID, &models.ChecklistTask{
			Task: models.Task{
				Checklist:           in.ChecklistID,
				Stage:               in.StageID,
				Name:                name,
				Body:                plate.FromMarkdown(in.BodyMarkdown),
				Priority:            strings.TrimSpace(in.Priority),
				Assignees:           in.Assignees,
				Type:                models.TaskType{ID: in.TypeID},
				TimePlannedStart:    plannedStart,
				TimePlannedEnd:      plannedEnd,
				HasTimePlannedStart: hasStart,
				HasTimePlannedEnd:   hasEnd,
			},
		})
		if errors.Is(err, sql.ErrNoRows) {
			return nil, taskSummaryDTO{}, fmt.Errorf("project %d not found", in.ProjectID)
		}
		if err != nil {
			return nil, taskSummaryDTO{}, friendlyToolError(err)
		}
		return nil, toTaskSummary(*created, in.ProjectID, loc), nil
	})

	type updateTaskIn struct {
		TaskID             int       `json:"task_id" jsonschema:"Task ID to update"`
		Name               *string   `json:"name,omitempty" jsonschema:"New task title"`
		StageID            *int      `json:"stage_id,omitempty" jsonschema:"New stage ID (must belong to the task's project workflow)"`
		ChecklistID        *int      `json:"checklist_id,omitempty" jsonschema:"New checklist ID (must belong to the task's project)"`
		Priority           *string   `json:"priority,omitempty" jsonschema:"New priority: Urgent, High, Medium, or Low"`
		Assignees          *[]string `json:"assignees,omitempty" jsonschema:"New list of assignee names (pass [] to clear all assignees)"`
		TypeID             *int      `json:"type_id,omitempty" jsonschema:"New task type ID"`
		PlannedStart       *string   `json:"planned_start,omitempty" jsonschema:"New planned start (YYYY-MM-DD in timezone or RFC3339; empty string clears)"`
		PlannedEnd         *string   `json:"planned_end,omitempty" jsonschema:"New planned end (YYYY-MM-DD in timezone or RFC3339; empty string clears)"`
		Timezone           string    `json:"timezone,omitempty" jsonschema:"Optional IANA timezone for date-only planned_start/planned_end"`
		ClearPlannedDates  bool      `json:"clear_planned_dates,omitempty" jsonschema:"Set true to clear both planned_start and planned_end"`
		BodyMarkdown       *string   `json:"body_markdown,omitempty" jsonschema:"Replace the entire task description with Markdown (warning: drops rich Plate formatting such as tables, images, colors, or toggles)"`
		AppendBodyMarkdown *string   `json:"append_body_markdown,omitempty" jsonschema:"Append Markdown paragraphs/lists to the end of the existing description while preserving all existing rich formatting"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_task",
		Description: "Update one or more fields of an existing task atomically. Only provided fields are modified. Warning: body_markdown replaces the full description and drops unsupported rich formatting (tables, images, colors, toggles); prefer append_body_markdown when get_task reports body_lossy=true.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in updateTaskIn) (*mcp.CallToolResult, taskSummaryDTO, error) {
		if in.TaskID <= 0 {
			return nil, taskSummaryDTO{}, errors.New("task_id must be a positive integer")
		}
		if in.BodyMarkdown != nil && in.AppendBodyMarkdown != nil {
			return nil, taskSummaryDTO{}, errors.New("specify either body_markdown or append_body_markdown, not both")
		}
		loc, err := resolveLocation(in.Timezone, deps.DefaultLocation)
		if err != nil {
			return nil, taskSummaryDTO{}, err
		}

		existing, err := deps.TaskService.GetTask(in.TaskID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, taskSummaryDTO{}, fmt.Errorf("task %d not found", in.TaskID)
		}
		if err != nil {
			return nil, taskSummaryDTO{}, friendlyToolError(err)
		}

		updated := existing.ChecklistTask

		if in.Name != nil {
			trimmed := strings.TrimSpace(*in.Name)
			if trimmed == "" {
				return nil, taskSummaryDTO{}, errors.New("name cannot be empty")
			}
			updated.Name = trimmed
		}
		if in.Priority != nil {
			updated.Priority = *in.Priority
		}
		if in.Assignees != nil {
			updated.Assignees = *in.Assignees
		}
		if in.TypeID != nil {
			if *in.TypeID <= 0 {
				return nil, taskSummaryDTO{}, errors.New("type_id must be a positive integer")
			}
			updated.Type.ID = *in.TypeID
		}
		if in.StageID != nil {
			updated.Stage = *in.StageID
		}
		if in.ChecklistID != nil {
			updated.Checklist = *in.ChecklistID
		}

		if in.ClearPlannedDates {
			updated.TimePlannedStart = nil
			updated.TimePlannedEnd = nil
			updated.HasTimePlannedStart = false
			updated.HasTimePlannedEnd = false
		} else {
			if in.PlannedStart != nil {
				t, hasTime, err := parseFlexibleTime(*in.PlannedStart, loc)
				if err != nil {
					return nil, taskSummaryDTO{}, fmt.Errorf("planned_start: %w", err)
				}
				updated.TimePlannedStart = t
				updated.HasTimePlannedStart = hasTime
			}
			if in.PlannedEnd != nil {
				t, hasTime, err := parseFlexibleTime(*in.PlannedEnd, loc)
				if err != nil {
					return nil, taskSummaryDTO{}, fmt.Errorf("planned_end: %w", err)
				}
				updated.TimePlannedEnd = t
				updated.HasTimePlannedEnd = hasTime
			}
		}

		var newBody *string
		if in.BodyMarkdown != nil {
			converted := plate.FromMarkdown(*in.BodyMarkdown)
			newBody = &converted
		} else if in.AppendBodyMarkdown != nil {
			appended := plate.AppendMarkdown(existing.Body, *in.AppendBodyMarkdown)
			newBody = &appended
		}

		if _, err := deps.TaskService.UpdateTaskValidated(existing.ProjectID, &updated, newBody); err != nil {
			return nil, taskSummaryDTO{}, friendlyToolError(err)
		}

		refreshed, err := deps.TaskService.GetTask(in.TaskID)
		if err != nil {
			return nil, taskSummaryDTO{}, friendlyToolError(err)
		}
		return nil, toTaskSummary(refreshed.ChecklistTask, refreshed.ProjectID, loc), nil
	})

	type deleteTaskIn struct {
		TaskID int `json:"task_id" jsonschema:"Task ID to permanently delete"`
	}
	type deleteTaskOut struct {
		Deleted bool `json:"deleted"`
		TaskID  int  `json:"task_id"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_task",
		Description: "Permanently delete a task by ID.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in deleteTaskIn) (*mcp.CallToolResult, deleteTaskOut, error) {
		if in.TaskID <= 0 {
			return nil, deleteTaskOut{}, errors.New("task_id must be a positive integer")
		}
		deleted, err := deps.TaskService.DeleteTask(in.TaskID)
		if err != nil {
			return nil, deleteTaskOut{}, friendlyToolError(err)
		}
		if !deleted {
			return nil, deleteTaskOut{}, fmt.Errorf("task %d not found", in.TaskID)
		}
		return nil, deleteTaskOut{Deleted: true, TaskID: in.TaskID}, nil
	})
}

func registerRelationshipTools(s *mcp.Server, deps Deps) {
	type emptyIn struct{}
	type relTypeItem struct {
		ID       int    `json:"id"`
		FromName string `json:"from_name"`
		ToName   string `json:"to_name"`
		Behavior string `json:"behavior"`
	}
	type listRelTypesOut struct {
		RelationshipTypes []relTypeItem `json:"relationship_types"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_relationship_types",
		Description: "List available task relationship types (e.g. Blocks, Subtask, Relates to).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ emptyIn) (*mcp.CallToolResult, listRelTypesOut, error) {
		types, err := deps.TaskRelationshipService.GetRelationshipTypes(&repos.TaskRelationshipTypeFilters{})
		if err != nil {
			return nil, listRelTypesOut{}, friendlyToolError(err)
		}
		out := make([]relTypeItem, 0, len(types))
		for _, rt := range types {
			out = append(out, relTypeItem{ID: rt.ID, FromName: rt.FromName, ToName: rt.ToName, Behavior: rt.Behavior})
		}
		return nil, listRelTypesOut{RelationshipTypes: out}, nil
	})

	type addRelIn struct {
		FromTaskID         int `json:"from_task_id" jsonschema:"Source task ID"`
		ToTaskID           int `json:"to_task_id" jsonschema:"Target task ID"`
		RelationshipTypeID int `json:"relationship_type_id" jsonschema:"Relationship type ID from list_relationship_types"`
	}
	type addRelOut struct {
		Created bool `json:"created"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "add_task_relationship",
		Description: "Link two tasks with a relationship type (e.g. from_task blocks to_task).",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in addRelIn) (*mcp.CallToolResult, addRelOut, error) {
		if in.FromTaskID <= 0 || in.ToTaskID <= 0 || in.RelationshipTypeID <= 0 {
			return nil, addRelOut{}, errors.New("from_task_id, to_task_id, and relationship_type_id must be positive integers")
		}
		if in.FromTaskID == in.ToTaskID {
			return nil, addRelOut{}, errors.New("a task cannot be linked to itself")
		}
		if _, err := deps.TaskService.GetTask(in.FromTaskID); errors.Is(err, sql.ErrNoRows) {
			return nil, addRelOut{}, fmt.Errorf("from_task_id %d not found", in.FromTaskID)
		} else if err != nil {
			return nil, addRelOut{}, friendlyToolError(err)
		}
		if _, err := deps.TaskService.GetTask(in.ToTaskID); errors.Is(err, sql.ErrNoRows) {
			return nil, addRelOut{}, fmt.Errorf("to_task_id %d not found", in.ToTaskID)
		} else if err != nil {
			return nil, addRelOut{}, friendlyToolError(err)
		}
		if err := deps.TaskRelationshipService.CreateRelationship(in.FromTaskID, in.ToTaskID, in.RelationshipTypeID); err != nil {
			return nil, addRelOut{}, friendlyToolError(err)
		}
		return nil, addRelOut{Created: true}, nil
	})

	type removeRelIn struct {
		RelationshipID int `json:"relationship_id" jsonschema:"Relationship ID (from get_task)"`
	}
	type removeRelOut struct {
		Deleted bool `json:"deleted"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "remove_task_relationship",
		Description: "Remove an existing relationship between two tasks by its relationship ID.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in removeRelIn) (*mcp.CallToolResult, removeRelOut, error) {
		if in.RelationshipID <= 0 {
			return nil, removeRelOut{}, errors.New("relationship_id must be a positive integer")
		}
		if err := deps.TaskRelationshipService.DeleteRelationship(in.RelationshipID); err != nil {
			return nil, removeRelOut{}, friendlyToolError(err)
		}
		return nil, removeRelOut{Deleted: true}, nil
	})
}
