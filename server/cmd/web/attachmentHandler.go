package main

import (
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

type attachmentUploadResponse struct {
	ID  int    `json:"id"`
	URL string `json:"url"`
}

func (app *app) postTaskAttachment(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	taskID, ok := pathInt(w, r, "taskId")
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

	att, err := app.attachmentService.Create(taskID, data)
	if err != nil {
		respondErr(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, attachmentUploadResponse{
		ID:  att.ID,
		URL: fmt.Sprintf("/api/attachment/%d", att.ID),
	})
}

func (app *app) getAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "id")
	if !ok {
		return
	}

	att, err := app.attachmentService.Get(id)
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
