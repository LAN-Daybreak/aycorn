package main

import (
	"net/http"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

func (app *app) getAllProjects(w http.ResponseWriter, r *http.Request) {
	var archived *bool
	if raw := r.URL.Query().Get("archived"); raw != "" {
		value := raw == "true"
		archived = &value
	}
	projects, err := app.projectService.GetAllProjects(archived)
	respondOK(w, projects, err)
}

func (app *app) getPinnedProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := app.projectService.GetPinnedProjects()
	respondOK(w, projects, err)
}

func (app *app) getProjectChecklists(w http.ResponseWriter, r *http.Request) {
	projectId, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	checklists, err := app.checklistService.GetChecklistsInProject(projectId)
	respondOK(w, checklists, err)
}

func (app *app) getProjectDeletionSummary(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	summary, err := app.projectService.GetProjectDeletionSummary(projectID)
	respondOK(w, summary, err)
}

func (app *app) getProject(w http.ResponseWriter, r *http.Request) {
	projectId, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	// The project comes from the path, so any "project" param in the query is
	// ignored — GetProjectDetails scopes the task query itself.
	taskFilters, err := parseTaskFilters(r.URL.Query())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	taskFilters.ProjectIDQuery = nil

	details, err := app.projectService.GetProjectDetails(projectId, taskFilters)
	respondOK(w, details, err)
}

func (app *app) getProjectWorkflowSettings(w http.ResponseWriter, r *http.Request) {
	projectId, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	settings, err := app.projectService.GetProjectWorkflowSettings(projectId)
	respondOK(w, settings, err)
}

func (app *app) switchProjectWorkflow(w http.ResponseWriter, r *http.Request) {
	projectId, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	var body struct {
		WorkflowID    int            `json:"workflowId"`
		StageMappings map[string]int `json:"stageMappings"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	mappings, ok := parseIntMap(w, body.StageMappings, "stageMappings")
	if !ok {
		return
	}
	result, err := app.projectService.SwitchProjectWorkflow(projectId, body.WorkflowID, mappings)
	respondOK(w, result, err)
}

func (app *app) putProject(w http.ResponseWriter, r *http.Request) {
	var updatedProject models.Project
	if !decodeJSON(w, r, &updatedProject) {
		return
	}
	success, err := app.projectService.UpdateProject(&updatedProject)
	respondOK(w, success, err)
}

func (app *app) postProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WorkflowID int `json:"workflowId"`
		Folder     int `json:"folder"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.WorkflowID == 0 {
		http.Error(w, "workflowId required", http.StatusBadRequest)
		return
	}
	id, err := app.projectService.CreateProject(body.WorkflowID, body.Folder)
	respondOK(w, id, err)
}

func (app *app) bulkSetProjectsPinned(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []int `json:"ids"`
		Pinned bool  `json:"pinned"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.projectService.BulkSetPinned(body.IDs, body.Pinned)
	respondOK(w, result, err)
}

func (app *app) bulkSetProjectsArchived(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs      []int `json:"ids"`
		Archived bool  `json:"archived"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.projectService.BulkSetArchived(body.IDs, body.Archived)
	respondOK(w, result, err)
}

func (app *app) bulkSetProjectsFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs    []int `json:"ids"`
		Folder int   `json:"folder"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.projectService.BulkSetFolder(body.IDs, body.Folder)
	respondOK(w, result, err)
}

func (app *app) bulkUpdateProjects(w http.ResponseWriter, r *http.Request) {
	var body bulkChangesBody
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.projectService.BulkUpdate(body.IDs, body.Changes)
	respondOK(w, result, err)
}

func (app *app) putProjectTasksOrder(w http.ResponseWriter, r *http.Request) {
	projectId, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	var body struct {
		IDs []int `json:"ids"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	taskOrder, err := app.projectService.ReorderProjectTasks(projectId, body.IDs)
	respondOK(w, taskOrder, err)
}

func (app *app) putPinnedProjectsOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int `json:"ids"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.projectService.ReorderPinnedProjects(body.IDs)
	respondOK(w, result, err)
}

func (app *app) postDuplicateProjectConfig(w http.ResponseWriter, r *http.Request) {
	projectId, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	id, err := app.projectService.DuplicateProjectConfig(projectId)
	respondOK(w, map[string]int{"id": id}, err)
}

func (app *app) bulkDeleteProjects(w http.ResponseWriter, r *http.Request) {
	var ids []int
	if !decodeJSON(w, r, &ids) {
		return
	}
	result, err := app.projectService.BulkDeleteProjects(ids)
	respondOK(w, result, err)
}

func (app *app) deleteProject(w http.ResponseWriter, r *http.Request) {
	projectId, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	success, err := app.projectService.DeleteProject(projectId)
	respondOK(w, success, err)
}
