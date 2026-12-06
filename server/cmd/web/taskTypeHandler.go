package main

import (
	"net/http"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

func (app *app) getAllTaskTypes(w http.ResponseWriter, r *http.Request) {
	types, err := app.taskTypeService.GetAll(r.URL.Query().Get("filter"))
	respondOK(w, types, err)
}

func (app *app) postTaskType(w http.ResponseWriter, r *http.Request) {
	var tt models.TaskType
	if !decodeJSON(w, r, &tt) {
		return
	}
	created, err := app.taskTypeService.Create(&tt)
	respondOK(w, created, err)
}

func (app *app) putTaskType(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var tt models.TaskType
	if !decodeJSON(w, r, &tt) {
		return
	}
	tt.ID = id
	updated, err := app.taskTypeService.Update(&tt)
	respondOK(w, updated, err)
}

func (app *app) deleteTaskType(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		TransferTypeID int `json:"transferTypeId"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	respondOK(w, true, app.taskTypeService.Delete(id, body.TransferTypeID))
}

func (app *app) bulkUpdateTaskTypes(w http.ResponseWriter, r *http.Request) {
	var body bulkChangesBody
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.taskTypeService.BulkUpdate(body.IDs, body.Changes)
	respondOK(w, result, err)
}

func (app *app) bulkDeleteTaskTypes(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs          []int          `json:"ids"`
		TaskMappings map[string]int `json:"taskMappings"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	mappings, ok := parseIntMap(w, body.TaskMappings, "")
	if !ok {
		return
	}
	result, err := app.taskTypeService.BulkDelete(body.IDs, mappings)
	respondOK(w, result, err)
}

func (app *app) getProjectTaskTypes(w http.ResponseWriter, r *http.Request) {
	projectId, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	types, err := app.taskTypeService.GetInUseForProject(projectId)
	respondOK(w, types, err)
}
