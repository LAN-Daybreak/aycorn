package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

func parseLinkTypeList(values []string) []string {
	var out []string
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func (app *app) getProjectDocumentsGraph(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	q := r.URL.Query()

	tagIDs, err := parseTagIDList(q["tagIds"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var includeOutdated bool
	switch strings.TrimSpace(q.Get("includeOutdated")) {
	case "", "false":
	case "true":
		includeOutdated = true
	default:
		http.Error(w, "includeOutdated must be 'true' or 'false'", http.StatusBadRequest)
		return
	}

	var taskID int
	if raw := strings.TrimSpace(q.Get("taskId")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			http.Error(w, fmt.Sprintf("taskId must be a positive integer: %q", raw), http.StatusBadRequest)
			return
		}
		taskID = parsed
	}

	graph, err := app.documentLinkService.GetGraph(models.DocumentGraphFilters{
		ProjectID:       projectID,
		IncludeOutdated: includeOutdated,
		TagIDs:          tagIDs,
		LinkTypes:       parseLinkTypeList(q["linkTypes"]),
		TaskID:          taskID,
	})
	respondOK(w, graph, err)
}

func (app *app) getDocumentLinks(w http.ResponseWriter, r *http.Request) {
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	view, err := app.documentLinkService.GetLinks(docID)
	respondOK(w, view, err)
}

func (app *app) postDocumentLink(w http.ResponseWriter, r *http.Request) {
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	var req struct {
		ToDocumentID int    `json:"toDocumentId"`
		LinkType     string `json:"linkType"`
		Label        string `json:"label"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	link, created, err := app.documentLinkService.CreateLink(docID, req.ToDocumentID, req.LinkType, req.Label)
	if err != nil {
		respondErr(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, link)
}

func (app *app) deleteDocumentLink(w http.ResponseWriter, r *http.Request) {
	linkID, ok := pathInt(w, r, "linkId")
	if !ok {
		return
	}
	respondStatus(w, http.StatusNoContent, app.documentLinkService.DeleteLink(linkID))
}

func (app *app) postDocumentSubDocument(w http.ResponseWriter, r *http.Request) {
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	var req struct {
		Title           string `json:"title"`
		InsertReference *bool  `json:"insertReference"`
	}
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	insertRef := true
	if req.InsertReference != nil {
		insertRef = *req.InsertReference
	}
	doc, err := app.documentLinkService.CreateSubDocument(docID, req.Title, insertRef)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (app *app) postDocumentNextDocument(w http.ResponseWriter, r *http.Request) {
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	var req struct {
		Title         string `json:"title"`
		InsertBetween *bool  `json:"insertBetween"`
	}
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	insertBetween := true
	if req.InsertBetween != nil {
		insertBetween = *req.InsertBetween
	}
	doc, err := app.documentLinkService.CreateNextDocument(docID, req.Title, insertBetween)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}
