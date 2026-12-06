package main

import (
	"net/http"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

func (app *app) postChecklist(w http.ResponseWriter, r *http.Request) {
	projectId, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	var body struct{ Name string }
	if !decodeOptionalJSON(w, r, &body) {
		return
	}
	newChecklist, err := app.checklistService.CreateChecklist(projectId, body.Name)
	respondOK(w, newChecklist, err)
}

func (app *app) putChecklist(w http.ResponseWriter, r *http.Request) {
	var updatedChecklist models.Checklist
	if !decodeJSON(w, r, &updatedChecklist) {
		return
	}
	success, err := app.checklistService.UpdateChecklist(&updatedChecklist)
	respondOK(w, success, err)
}

func (app *app) deleteChecklist(w http.ResponseWriter, r *http.Request) {
	checklistId, ok := pathInt(w, r, "checklistId")
	if !ok {
		return
	}
	var body struct {
		TransferChecklistID int `json:"transferChecklistId"`
	}
	if !decodeOptionalJSON(w, r, &body) {
		return
	}
	success, err := app.checklistService.DeleteChecklist(checklistId, body.TransferChecklistID)
	respondOK(w, success, err)
}
