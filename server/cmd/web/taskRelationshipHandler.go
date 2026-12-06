package main

import (
	"net/http"

	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

type relationshipTypeBody struct {
	FromName string `json:"fromName"`
	ToName   string `json:"toName"`
	Behavior string `json:"behavior"`
	Icon     string `json:"icon"`
}

func (app *app) getAllTaskRelationshipTypes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	types, err := app.taskRelationshipService.GetRelationshipTypes(&repos.TaskRelationshipTypeFilters{
		SearchQuery:   q.Get("search"),
		BehaviorQuery: q.Get("behavior"),
	})
	respondOK(w, types, err)
}

func (app *app) postTaskRelationshipType(w http.ResponseWriter, r *http.Request) {
	var body relationshipTypeBody
	if !decodeJSON(w, r, &body) {
		return
	}
	id, err := app.taskRelationshipService.CreateRelationshipType(body.FromName, body.ToName, body.Behavior, body.Icon)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int{"id": id})
}

func (app *app) putTaskRelationshipType(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var body relationshipTypeBody
	if !decodeJSON(w, r, &body) {
		return
	}
	respondStatus(w, http.StatusNoContent, app.taskRelationshipService.UpdateRelationshipType(id, body.FromName, body.ToName, body.Behavior, body.Icon))
}

func (app *app) patchTaskRelationshipTypeIcon(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		Icon string `json:"icon"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	respondStatus(w, http.StatusNoContent, app.taskRelationshipService.UpdateRelationshipTypeIcon(id, body.Icon))
}

func (app *app) patchTaskRelationshipTypeNames(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	var body struct {
		FromName string `json:"fromName"`
		ToName   string `json:"toName"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	respondStatus(w, http.StatusNoContent, app.taskRelationshipService.UpdateRelationshipTypeNames(id, body.FromName, body.ToName))
}

func (app *app) bulkUpdateRelationshipTypeBehavior(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs      []int  `json:"ids"`
		Behavior string `json:"behavior"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.taskRelationshipService.BulkUpdateBehavior(body.IDs, body.Behavior)
	respondOK(w, result, err)
}

func (app *app) bulkDeleteRelationshipTypes(w http.ResponseWriter, r *http.Request) {
	var ids []int
	if !decodeJSON(w, r, &ids) {
		return
	}
	result, err := app.taskRelationshipService.BulkDeleteRelationshipTypes(ids)
	respondOK(w, result, err)
}

func (app *app) deleteTaskRelationshipType(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	respondStatus(w, http.StatusNoContent, app.taskRelationshipService.DeleteRelationshipType(id))
}

func (app *app) getTaskRelationships(w http.ResponseWriter, r *http.Request) {
	taskId, ok := pathInt(w, r, "taskId")
	if !ok {
		return
	}
	result, err := app.taskRelationshipService.GetTaskRelationships(taskId)
	respondOK(w, result, err)
}

func (app *app) deleteTaskRelationship(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}
	respondStatus(w, http.StatusNoContent, app.taskRelationshipService.DeleteRelationship(id))
}

func (app *app) createTaskRelationship(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FromTaskID int `json:"fromTaskId"`
		ToTaskID   int `json:"toTaskId"`
		TypeID     int `json:"typeId"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	respondStatus(w, http.StatusCreated, app.taskRelationshipService.CreateRelationship(body.FromTaskID, body.ToTaskID, body.TypeID))
}

func (app *app) bulkCreateTaskRelationships(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TypeID       int    `json:"typeId"`
		Direction    string `json:"direction"`
		TargetTaskID int    `json:"targetTaskId"`
		TaskIDs      []int  `json:"taskIds"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Direction != "from" && body.Direction != "to" {
		http.Error(w, "direction must be \"from\" or \"to\"", http.StatusBadRequest)
		return
	}
	result, err := app.taskRelationshipService.BulkCreateRelationships(body.TypeID, body.Direction, body.TargetTaskID, body.TaskIDs)
	respondOK(w, result, err)
}
