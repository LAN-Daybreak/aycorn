package main

import (
	"net/http"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

func (app *app) getAllWorkflows(w http.ResponseWriter, r *http.Request) {
	workflows, err := app.workflowService.GetAllWorkflows()
	respondOK(w, workflows, err)
}

func (app *app) getWorkflow(w http.ResponseWriter, r *http.Request) {
	workflowId, ok := pathInt(w, r, "workflowId")
	if !ok {
		return
	}
	details, err := app.workflowService.GetWorkflowDetails(workflowId)
	respondOK(w, details, err)
}

func (app *app) postWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := app.workflowService.CreateWorkflow()
	respondOK(w, id, err)
}

func (app *app) putWorkflow(w http.ResponseWriter, r *http.Request) {
	workflowId, ok := pathInt(w, r, "workflowId")
	if !ok {
		return
	}
	var updatedWorkflow models.Workflow
	if !decodeJSON(w, r, &updatedWorkflow) {
		return
	}
	updatedWorkflow.ID = workflowId
	success, err := app.workflowService.UpdateWorkflow(&updatedWorkflow)
	respondOK(w, success, err)
}

func (app *app) bulkDeleteWorkflows(w http.ResponseWriter, r *http.Request) {
	var ids []int
	if !decodeJSON(w, r, &ids) {
		return
	}
	result, err := app.workflowService.BulkDeleteWorkflows(ids)
	respondOK(w, result, err)
}

func (app *app) bulkDuplicateWorkflows(w http.ResponseWriter, r *http.Request) {
	var ids []int
	if !decodeJSON(w, r, &ids) {
		return
	}
	result, err := app.workflowService.BulkDuplicateWorkflows(ids)
	respondOK(w, result, err)
}

func (app *app) deleteWorkflow(w http.ResponseWriter, r *http.Request) {
	workflowId, ok := pathInt(w, r, "workflowId")
	if !ok {
		return
	}
	success, err := app.workflowService.DeleteWorkflow(workflowId)
	respondOK(w, success, err)
}
