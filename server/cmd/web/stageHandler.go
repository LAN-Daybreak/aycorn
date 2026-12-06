package main

import (
	"net/http"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

func (app *app) getAllStages(w http.ResponseWriter, r *http.Request) {
	stages, err := app.stageService.GetAllStages()
	respondOK(w, stages, err)
}

func (app *app) postStage(w http.ResponseWriter, r *http.Request) {
	workflowId, ok := pathInt(w, r, "workflowId")
	if !ok {
		return
	}
	var body struct {
		Type string `json:"type"`
	}
	if !decodeOptionalJSON(w, r, &body) {
		return
	}
	stage, err := app.stageService.CreateStage(workflowId, body.Type)
	respondOK(w, stage, err)
}

func (app *app) putStage(w http.ResponseWriter, r *http.Request) {
	stageId, ok := pathInt(w, r, "stageId")
	if !ok {
		return
	}
	var updatedStage models.Stage
	if !decodeJSON(w, r, &updatedStage) {
		return
	}
	updatedStage.ID = stageId
	success, err := app.stageService.UpdateStage(&updatedStage)
	respondOK(w, success, err)
}

func (app *app) deleteStage(w http.ResponseWriter, r *http.Request) {
	stageId, ok := pathInt(w, r, "stageId")
	if !ok {
		return
	}
	var body struct {
		MoveTasksTo *int `json:"moveTasksTo"`
	}
	if !decodeOptionalJSON(w, r, &body) {
		return
	}
	success, err := app.stageService.DeleteStage(stageId, body.MoveTasksTo)
	respondOK(w, success, err)
}

func (app *app) bulkSetStageType(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs  []int  `json:"ids"`
		Type string `json:"type"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.stageService.BulkSetType(body.IDs, body.Type)
	respondOK(w, result, err)
}

func (app *app) bulkSetStageColor(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs   []int  `json:"ids"`
		Color string `json:"color"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.stageService.BulkSetColor(body.IDs, body.Color)
	respondOK(w, result, err)
}

func (app *app) bulkSetStageIcon(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs  []int  `json:"ids"`
		Icon string `json:"icon"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.stageService.BulkSetIcon(body.IDs, body.Icon)
	respondOK(w, result, err)
}

func (app *app) bulkDeleteStages(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs          []int          `json:"ids"`
		TaskMappings map[string]int `json:"taskMappings"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	taskMappings, ok := parseIntMap(w, body.TaskMappings, "taskMappings")
	if !ok {
		return
	}
	result, err := app.stageService.BulkDelete(body.IDs, taskMappings)
	respondOK(w, result, err)
}

func (app *app) bulkMoveStages(w http.ResponseWriter, r *http.Request) {
	workflowId, ok := pathInt(w, r, "workflowId")
	if !ok {
		return
	}
	var body struct {
		IDs      []int `json:"ids"`
		BeforeID *int  `json:"beforeId"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.stageService.BulkMoveStages(workflowId, body.IDs, body.BeforeID)
	respondOK(w, result, err)
}

func (app *app) putWorkflowStagesOrder(w http.ResponseWriter, r *http.Request) {
	workflowId, ok := pathInt(w, r, "workflowId")
	if !ok {
		return
	}
	var orderedIds []int
	if !decodeJSON(w, r, &orderedIds) {
		return
	}
	respondOK(w, true, app.stageService.ReorderStages(workflowId, orderedIds))
}
