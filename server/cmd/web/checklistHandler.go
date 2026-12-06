package main

import (
	"net/http"
	"strconv"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

func (app *app) postChecklist(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	projectId, err := strconv.Atoi(r.PathValue("projectId"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var body struct{ Name string }
	if !decodeOptionalJSON(w, r, &body) {
		return
	}

	newChecklist, err := app.checklistService.CreateChecklist(projectId, body.Name)
	if err != nil {
		respondErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, newChecklist)
}

func (app *app) putChecklist(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	updatedChecklist := models.Checklist{}
	if !decodeJSON(w, r, &updatedChecklist) {
		return
	}

	success, err := app.checklistService.UpdateChecklist(&updatedChecklist)
	if err != nil {
		respondErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, success)
}

func (app *app) deleteChecklist(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	checklistId, err := strconv.Atoi(r.PathValue("checklistId"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	body := struct {
		TransferChecklistID int `json:"transferChecklistId"`
	}{}
	if !decodeOptionalJSON(w, r, &body) {
		return
	}

	success, err := app.checklistService.DeleteChecklist(checklistId, body.TransferChecklistID)
	if err != nil {
		respondErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, success)
}
