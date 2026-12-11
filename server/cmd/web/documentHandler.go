package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

func parseDocumentBodyRaw(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", services.ErrInvalidDocumentBody
		}
		return s, nil
	}
	if trimmed[0] == '[' {
		return string(trimmed), nil
	}
	return "", services.ErrInvalidDocumentBody
}

// parseTagIDList parses comma-separated positive tag IDs from one or more values.
func parseTagIDList(values []string) ([]int, error) {
	var out []int
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			id, err := strconv.Atoi(p)
			if err != nil || id <= 0 {
				return nil, fmt.Errorf("invalid tagIds value: %q", p)
			}
			out = append(out, id)
		}
	}
	return out, nil
}

// parseTagIDsForm accepts a JSON array or a comma-separated list.
func parseTagIDsForm(raw string) ([]int, error) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "[") {
		return parseTagIDList([]string{trimmed})
	}
	var ids []int
	if err := json.Unmarshal([]byte(trimmed), &ids); err != nil {
		return nil, fmt.Errorf("invalid tagIds JSON")
	}
	return ids, nil
}

func parseIncludeOutdatedQuery(raw string) (bool, error) {
	switch strings.TrimSpace(raw) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, fmt.Errorf("includeOutdated must be 'true' or 'false'")
	}
}

func (app *app) getProjectDocuments(w http.ResponseWriter, r *http.Request) {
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

	includeOutdated, err := parseIncludeOutdatedQuery(q.Get("includeOutdated"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var taskID int
	if raw := strings.TrimSpace(q.Get("taskId")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			http.Error(w, "taskId must be a positive integer", http.StatusBadRequest)
			return
		}
		taskID = parsed
	}

	filters := models.DocumentFilters{
		Search:          q.Get("search"),
		TagIDs:          tagIDs,
		Kind:            strings.TrimSpace(q.Get("kind")),
		IncludeOutdated: includeOutdated,
		Linked:          strings.TrimSpace(q.Get("linked")),
		TaskID:          taskID,
	}

	docs, err := app.documentService.ListByProject(projectID, filters)
	respondOK(w, docs, err)
}

func (app *app) getProjectDocumentsSearch(w http.ResponseWriter, r *http.Request) {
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

	includeOutdated, err := parseIncludeOutdatedQuery(q.Get("includeOutdated"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var limit int
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			http.Error(w, "limit must be a positive integer", http.StatusBadRequest)
			return
		}
		limit = parsed
	}

	opts := models.DocumentSearchOptions{
		Query:           q.Get("q"),
		ProjectID:       projectID,
		TagIDs:          tagIDs,
		Kind:            strings.TrimSpace(q.Get("kind")),
		IncludeOutdated: includeOutdated,
		Limit:           limit,
	}

	results, err := app.documentService.Search(opts)
	respondOK(w, results, err)
}

func (app *app) postProjectDocument(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}

	var req struct {
		Title    string          `json:"title"`
		Body     json.RawMessage `json:"body"`
		Markdown string          `json:"markdown"`
		TagIDs   []int           `json:"tagIds"`
	}
	if !decodeOptionalJSON(w, r, &req) {
		return
	}

	bodyStr, err := parseDocumentBodyRaw(req.Body)
	if err != nil {
		respondErr(w, err)
		return
	}

	doc, err := app.documentService.Create(projectID, req.Title, bodyStr, req.Markdown, req.TagIDs)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

type parsedDocumentImport struct {
	fileName      string
	data          []byte
	titleOverride string
	bodyOverride  string
	tagIDs        []int
}

func parseDocumentImportForm(w http.ResponseWriter, r *http.Request) (*parsedDocumentImport, bool) {
	if err := r.ParseMultipartForm(services.MaxDocumentImportBytes); err != nil {
		if isMaxBytesError(err) {
			writeMaxBytesError(w)
			return nil, false
		}
		http.Error(w, "Invalid multipart form", http.StatusBadRequest)
		return nil, false
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "Missing file field", http.StatusBadRequest)
		return nil, false
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, services.MaxDocumentImportBytes+1))
	if err != nil {
		respondDecodeErr(w, err)
		return nil, false
	}

	tagIDs, err := parseTagIDsForm(r.FormValue("tagIds"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, false
	}

	return &parsedDocumentImport{
		fileName:      header.Filename,
		data:          data,
		titleOverride: r.FormValue("title"),
		bodyOverride:  r.FormValue("body"),
		tagIDs:        tagIDs,
	}, true
}

func (app *app) postProjectDocumentImport(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	projectID, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}

	imp, ok := parseDocumentImportForm(w, r)
	if !ok {
		return
	}

	doc, err := app.documentService.ImportFile(
		projectID,
		imp.fileName,
		imp.data,
		imp.titleOverride,
		imp.bodyOverride,
		imp.tagIDs,
	)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (app *app) getTaskDocuments(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathInt(w, r, "taskId")
	if !ok {
		return
	}
	docs, err := app.documentService.ListByTask(taskID)
	respondOK(w, docs, err)
}

func (app *app) postTaskDocument(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathInt(w, r, "taskId")
	if !ok {
		return
	}
	var req struct {
		DocumentID int `json:"documentId"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	summary, created, err := app.documentService.LinkTask(taskID, req.DocumentID)
	if err != nil {
		respondErr(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, summary)
}

func (app *app) deleteTaskDocument(w http.ResponseWriter, r *http.Request) {
	taskID, ok := pathInt(w, r, "taskId")
	if !ok {
		return
	}
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	respondStatus(w, http.StatusNoContent, app.documentService.UnlinkTask(taskID, docID))
}

func (app *app) postTaskDocumentImport(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	taskID, ok := pathInt(w, r, "taskId")
	if !ok {
		return
	}

	imp, ok := parseDocumentImportForm(w, r)
	if !ok {
		return
	}

	doc, err := app.documentService.ImportFileForTask(
		taskID,
		imp.fileName,
		imp.data,
		imp.titleOverride,
		imp.bodyOverride,
		imp.tagIDs,
	)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (app *app) getDocument(w http.ResponseWriter, r *http.Request) {
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	doc, err := app.documentService.GetByID(docID)
	respondOK(w, doc, err)
}

func (app *app) putDocument(w http.ResponseWriter, r *http.Request) {
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	var req struct {
		Title      *string `json:"title"`
		IsOutdated *bool   `json:"isOutdated"`
		TagIDs     *[]int  `json:"tagIds"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	doc, err := app.documentService.UpdateMetadata(docID, req.Title, req.IsOutdated, req.TagIDs)
	respondOK(w, doc, err)
}

func (app *app) putDocumentBody(w http.ResponseWriter, r *http.Request) {
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	var req struct {
		Body     json.RawMessage `json:"body"`
		Markdown string          `json:"markdown"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	bodyStr, err := parseDocumentBodyRaw(req.Body)
	if err != nil {
		respondErr(w, err)
		return
	}
	doc, err := app.documentService.UpdateBody(docID, bodyStr, req.Markdown)
	respondOK(w, doc, err)
}

func (app *app) getDocumentDownload(w http.ResponseWriter, r *http.Request) {
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	dl, err := app.documentService.GetDownload(docID)
	if err != nil {
		respondErr(w, err)
		return
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": dl.FileName})
	if disposition == "" {
		disposition = `attachment; filename="document"`
	}
	h := w.Header()
	h.Set("Content-Type", dl.Mime)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", disposition)
	h.Set("Content-Length", strconv.Itoa(len(dl.Data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(dl.Data)
}

func (app *app) deleteDocument(w http.ResponseWriter, r *http.Request) {
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}
	respondStatus(w, http.StatusNoContent, app.documentService.Delete(docID))
}

func (app *app) bulkDeleteDocuments(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int `json:"ids"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	res, err := app.documentService.BulkDelete(body.IDs)
	respondOK(w, res, err)
}

func (app *app) bulkSetDocumentsOutdated(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs        []int `json:"ids"`
		IsOutdated *bool `json:"isOutdated"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.IsOutdated == nil {
		http.Error(w, "isOutdated is required", http.StatusBadRequest)
		return
	}
	res, err := app.documentService.BulkSetOutdated(body.IDs, *body.IsOutdated)
	respondOK(w, res, err)
}

func (app *app) bulkUpdateDocumentsTags(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs          []int `json:"ids"`
		AddTagIDs    []int `json:"addTagIds"`
		RemoveTagIDs []int `json:"removeTagIds"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	res, err := app.documentService.BulkUpdateTags(body.IDs, body.AddTagIDs, body.RemoveTagIDs)
	respondOK(w, res, err)
}

func (app *app) getProjectDocumentTags(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	tags, err := app.documentService.ListTagsByProject(projectID)
	respondOK(w, tags, err)
}

func (app *app) postProjectDocumentTag(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathInt(w, r, "projectId")
	if !ok {
		return
	}
	var body struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	tag, err := app.documentService.CreateTag(projectID, body.Name, body.Color)
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, tag)
}

func (app *app) putDocumentTag(w http.ResponseWriter, r *http.Request) {
	tagID, ok := pathInt(w, r, "tagId")
	if !ok {
		return
	}
	var body struct {
		Name  *string `json:"name"`
		Color *string `json:"color"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	tag, err := app.documentService.UpdateTag(tagID, body.Name, body.Color)
	respondOK(w, tag, err)
}

func (app *app) deleteDocumentTag(w http.ResponseWriter, r *http.Request) {
	tagID, ok := pathInt(w, r, "tagId")
	if !ok {
		return
	}
	respondStatus(w, http.StatusNoContent, app.documentService.DeleteTag(tagID))
}

func (app *app) postDocumentAttachment(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	docID, ok := pathInt(w, r, "documentId")
	if !ok {
		return
	}

	if err := r.ParseMultipartForm(services.MaxAttachmentBytes); err != nil {
		if isMaxBytesError(err) {
			writeMaxBytesError(w)
			return
		}
		http.Error(w, "Invalid multipart form", http.StatusBadRequest)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "Missing file field", http.StatusBadRequest)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, services.MaxAttachmentBytes+1))
	if err != nil {
		respondDecodeErr(w, err)
		return
	}

	att, err := app.documentService.CreateAttachment(docID, data)
	if err != nil {
		respondErr(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, attachmentUploadResponse{
		ID:  att.ID,
		URL: fmt.Sprintf("/api/document/attachment/%d", att.ID),
	})
}

func (app *app) getDocumentAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}

	att, err := app.documentService.GetAttachment(id)
	if err != nil {
		respondErr(w, err)
		return
	}

	h := w.Header()
	h.Set("Content-Type", att.Mime)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", "inline")
	h.Set("Content-Length", strconv.Itoa(len(att.Data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(att.Data)
}
