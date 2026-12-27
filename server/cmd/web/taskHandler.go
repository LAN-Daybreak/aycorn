package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

func normalizedDateParam(q url.Values, key string) (string, error) {
	raw := q.Get(key)
	if raw == "" {
		return "", nil
	}
	normalized, err := timefmt.Normalize(raw)
	if err != nil {
		return "", fmt.Errorf("invalid %s: %w", key, err)
	}
	return normalized, nil
}

func presenceParam(q url.Values, key string) (string, error) {
	raw := q.Get(key)
	if raw == "" || raw == "none" || raw == "any" {
		return raw, nil
	}
	return "", fmt.Errorf("invalid %s: %q", key, raw)
}

func parseTaskFilters(q url.Values) (*repos.TaskFilters, error) {
	dates := map[string]string{}
	for _, key := range []string{"plannedFrom", "plannedTo", "completedFrom", "completedTo"} {
		normalized, err := normalizedDateParam(q, key)
		if err != nil {
			return nil, err
		}
		dates[key] = normalized
	}

	presence := map[string]string{}
	for _, key := range []string{"plannedPresence", "completedPresence"} {
		value, err := presenceParam(q, key)
		if err != nil {
			return nil, err
		}
		presence[key] = value
	}

	assigneeQuery := getQuerySlice(q, "assignee")
	if vals, ok := q["assignee"]; ok && len(vals) == 1 && vals[0] == "" {
		assigneeQuery = []string{""}
	}

	return &repos.TaskFilters{
		SearchQuery:       q.Get("search"),
		ChecklistQuery:    getQuerySlice(q, "checklist"),
		TypeIDQuery:       getQuerySliceInt(q, "typeId"),
		StageQuery:        getQuerySlice(q, "stage"),
		PriorityQuery:     getQuerySlice(q, "priority"),
		AssigneeQuery:     assigneeQuery,
		ProjectIDQuery:    getQuerySliceInt(q, "project"),
		PlannedFrom:       dates["plannedFrom"],
		PlannedTo:         dates["plannedTo"],
		CompletedFrom:     dates["completedFrom"],
		CompletedTo:       dates["completedTo"],
		PlannedPresence:   presence["plannedPresence"],
		CompletedPresence: presence["completedPresence"],
	}, nil
}

func optionalIntParam(q url.Values, key string) (*int, error) {
	raw := q.Get(key)
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %q", key, raw)
	}
	return &value, nil
}

func (app *app) getUpcomingTasks(w http.ResponseWriter, r *http.Request) {
	taskFilters, err := parseTaskFilters(r.URL.Query())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	tasks, err := app.taskService.GetAllTasks(taskFilters)
	respondOK(w, tasks, err)
}

func (app *app) getTaskFacets(w http.ResponseWriter, r *http.Request) {
	projectID, err := optionalIntParam(r.URL.Query(), "project")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	facets, err := app.taskService.GetTaskFacets(projectID)
	respondOK(w, facets, err)
}

func (app *app) getAssignees(w http.ResponseWriter, r *http.Request) {
	assignees, err := app.taskService.ListAssignees()
	respondOK(w, map[string][]string{"assignees": assignees}, err)
}

func (app *app) getMyWork(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in.")
		return
	}
	items, err := app.taskService.MyWork(user.Name, r.URL.Query().Get("assignee"))
	respondOK(w, items, err)
}

func (app *app) getTask(w http.ResponseWriter, r *http.Request) {
	taskId, ok := pathInt(w, r, "taskId")
	if !ok {
		return
	}
	task, err := app.taskService.GetTask(taskId)
	respondOK(w, task, err)
}

func (app *app) getTaskBody(w http.ResponseWriter, r *http.Request) {
	taskId, ok := pathInt(w, r, "taskId")
	if !ok {
		return
	}
	body, err := app.taskService.GetTaskBody(taskId)
	respondOK(w, body, err)
}

func (app *app) putTaskBody(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	taskId, ok := pathInt(w, r, "taskId")
	if !ok {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		respondDecodeErr(w, err)
		return
	}
	success, err := app.taskService.UpdateTaskBody(taskId, string(body))
	respondOK(w, success, err)
}

func (app *app) postTask(w http.ResponseWriter, r *http.Request) {
	var task models.ChecklistTask
	if !decodeJSON(w, r, &task) {
		return
	}
	newTask, err := app.taskService.CreateChecklistTask(&task)
	respondOK(w, newTask, err)
}

func (app *app) putTask(w http.ResponseWriter, r *http.Request) {
	var updatedTask models.ChecklistTask
	if !decodeJSON(w, r, &updatedTask) {
		return
	}
	success, err := app.taskService.UpdateTask(&updatedTask)
	respondOK(w, success, err)
}

func (app *app) bulkUpdateTasks(w http.ResponseWriter, r *http.Request) {
	var body bulkChangesBody
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.taskService.BulkUpdate(body.IDs, body.Changes)
	respondOK(w, result, err)
}

func (app *app) bulkDeleteTasks(w http.ResponseWriter, r *http.Request) {
	var ids []int
	if !decodeJSON(w, r, &ids) {
		return
	}
	result, err := app.taskService.BulkDelete(ids)
	respondOK(w, result, err)
}

func (app *app) bulkMoveTasks(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs       []int `json:"ids"`
		Checklist int   `json:"checklist"`
		Stage     *int  `json:"stage"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.taskService.BulkMove(body.IDs, body.Checklist, body.Stage)
	respondOK(w, result, err)
}

func (app *app) bulkCopyTasks(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs               []int `json:"ids"`
		Checklist         *int  `json:"checklist"`
		Stage             *int  `json:"stage"`
		CopyRelationships bool  `json:"copyRelationships"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	result, err := app.taskService.BulkCopy(body.IDs, body.Checklist, body.Stage, body.CopyRelationships)
	respondOK(w, result, err)
}

func (app *app) deleteTask(w http.ResponseWriter, r *http.Request) {
	taskId, ok := pathInt(w, r, "taskId")
	if !ok {
		return
	}
	success, err := app.taskService.DeleteTask(taskId)
	respondOK(w, success, err)
}
