package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

const (
	defaultAPIBodyLimit       int64 = 1 << 20  // 1 MiB
	taskBodyLimit             int64 = 10 << 20 // 10 MiB
	documentBodyLimit         int64 = 10 << 20 // 10 MiB
	attachmentUploadBodyLimit int64 = 11 << 20 // 11 MiB (10 MiB file + multipart overhead)
	documentImportBodyLimit   int64 = 25 << 20 // 25 MiB (24 MiB file + multipart overhead)

	contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com data:; img-src 'self' data: blob: https:; connect-src 'self' https://api.github.com; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
)

// withCommon centralizes access logging (path only, never query strings, so
// OAuth codes/state are never logged) and defense-in-depth security headers
// around the whole mux in routes().
func (app *app) withCommon(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Println(r.Method, r.URL.Path)

		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		if app.isHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if isAPIPath(r.URL.Path) {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// withBodyLimit caps incoming request bodies on /api/* endpoints using
// http.MaxBytesReader so oversized payloads fail fast with 413 instead of
// exhausting memory. Task body updates get a 10 MiB allowance for rich-text
// documents; auth handlers further tighten their limit to 16 KiB.
func withBodyLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) && r.Body != nil {
			limit := defaultAPIBodyLimit
			if r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/task/body/") {
				limit = taskBodyLimit
			} else if r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/document/") && strings.HasSuffix(r.URL.Path, "/body") {
				limit = documentBodyLimit
			} else if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/project/") && strings.HasSuffix(r.URL.Path, "/documents") {
				limit = documentBodyLimit
			} else if r.Method == http.MethodPost && (strings.HasPrefix(r.URL.Path, "/api/project/") || strings.HasPrefix(r.URL.Path, "/api/task/")) && strings.HasSuffix(r.URL.Path, "/documents/import") {
				limit = documentImportBodyLimit
			} else if r.Method == http.MethodPost && (strings.HasPrefix(r.URL.Path, "/api/task/") || strings.HasPrefix(r.URL.Path, "/api/document/")) && strings.HasSuffix(r.URL.Path, "/attachment") {
				limit = attachmentUploadBodyLimit
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}

func isMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

func writeMaxBytesError(w http.ResponseWriter) {
	writeJSON(w, http.StatusRequestEntityTooLarge, authErrorResponse{
		Error:   "payload_too_large",
		Message: "Request body too large.",
	})
}

func respondDecodeErr(w http.ResponseWriter, err error) {
	if isMaxBytesError(err) {
		writeMaxBytesError(w)
		return
	}
	log.Println("decode request body:", err)
	http.Error(w, "Invalid request body", http.StatusBadRequest)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		respondDecodeErr(w, err)
		return false
	}
	return true
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		respondDecodeErr(w, err)
		return false
	}
	return true
}

// writeJSON marshals v and writes it with the given status. It is the single
// place that owns the "marshal failed -> 500" tail that was duplicated in
// every handler.
func writeJSON(w http.ResponseWriter, status int, v any) {
	res, err := json.Marshal(v)
	if err != nil {
		log.Println("marshal json:", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(res)
}

func httpStatusForError(err error) int {
	switch {
	case isMaxBytesError(err),
		errors.Is(err, services.ErrAttachmentTooLarge),
		errors.Is(err, services.ErrDocumentFileTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, sql.ErrNoRows),
		errors.Is(err, services.ErrTypeNotFound):
		return http.StatusNotFound
	case errors.Is(err, services.ErrInvalidStageType),
		errors.Is(err, services.ErrInvalidStageColor),
		errors.Is(err, services.ErrCannotDeleteOpenStage),
		errors.Is(err, services.ErrInvalidMoveDestination),
		errors.Is(err, services.ErrInvalidStageOrder),
		errors.Is(err, services.ErrNoOpenStage),
		errors.Is(err, services.ErrInvalidStageMapping),
		errors.Is(err, services.ErrTransferTypeRequired),
		errors.Is(err, services.ErrInvalidTransferType),
		errors.Is(err, services.ErrDefaultProjectFolder),
		errors.Is(err, services.ErrDefaultTaskTypeCategory),
		errors.Is(err, services.ErrInvalidTransferFolder),
		errors.Is(err, services.ErrInvalidTransferCategory),
		errors.Is(err, services.ErrInvalidPinnedOrder),
		errors.Is(err, services.ErrInvalidTaskOrder),
		errors.Is(err, services.ErrInvalidTimestamp),
		errors.Is(err, services.ErrInvalidDestinationStage),
		errors.Is(err, services.ErrDestinationChecklistRequired),
		errors.Is(err, services.ErrBulkLimitExceeded),
		errors.Is(err, services.ErrInvalidTaskBody),
		errors.Is(err, services.ErrInvalidTaskPriority),
		errors.Is(err, services.ErrInvalidBulkValue),
		errors.Is(err, services.ErrInvalidTransferChecklist),
		errors.Is(err, services.ErrEmptyAttachment),
		errors.Is(err, services.ErrUnsupportedAttachmentType),
		errors.Is(err, services.ErrInvalidDocumentKind),
		errors.Is(err, services.ErrInvalidDocumentTitle),
		errors.Is(err, services.ErrInvalidDocumentBody),
		errors.Is(err, services.ErrDocumentNotMarkdown),
		errors.Is(err, services.ErrUnsupportedDocumentFile),
		errors.Is(err, services.ErrEmptyDocumentFile),
		errors.Is(err, services.ErrInvalidMarkdownEncoding),
		errors.Is(err, services.ErrInvalidTagName),
		errors.Is(err, services.ErrInvalidTagColor),
		errors.Is(err, services.ErrInvalidTagIDs),
		errors.Is(err, services.ErrEmptyTagChanges),
		errors.Is(err, services.ErrDocumentTaskProjectMismatch),
		errors.Is(err, services.ErrInvalidLinkedFilter),
		errors.Is(err, services.ErrInvalidDocumentID),
		errors.Is(err, services.ErrConflictingMarkdownUpdate),
		errors.Is(err, services.ErrConflictingTagUpdate),
		errors.Is(err, services.ErrInvalidTaskID),
		errors.Is(err, services.ErrInvalidDocumentLinkType),
		errors.Is(err, services.ErrSelfDocumentLink),
		errors.Is(err, services.ErrDocumentLinkProjectMismatch),
		errors.Is(err, services.ErrDocumentLinkCycle),
		errors.Is(err, services.ErrInvalidDocumentLinkLabel),
		errors.Is(err, services.ErrInvalidDocumentLinkID),
		errors.Is(err, services.ErrInvalidLinkTargetID),
		errors.Is(err, services.ErrManualReferenceLinkNotAllowed),
		errors.Is(err, services.ErrSequenceLinkAlreadyExists):
		return http.StatusBadRequest
	case errors.Is(err, services.ErrStageHasTasks),
		errors.Is(err, services.ErrDestinationStageRequired):
		return http.StatusUnprocessableEntity
	case errors.Is(err, services.ErrWorkflowInUse),
		errors.Is(err, services.ErrDuplicateRelationship),
		errors.Is(err, services.ErrDuplicateDocumentTag):
		return http.StatusConflict
	case errors.Is(err, services.ErrDefaultTaskType),
		errors.Is(err, services.ErrSystemType):
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}

// respondErr logs err and writes a safe response with the status derived from
// httpStatusForError. Raw internal details are logged server-side and never
// returned on 500 responses.
func respondErr(w http.ResponseWriter, err error) {
	log.Println(err.Error())
	if isMaxBytesError(err) {
		writeMaxBytesError(w)
		return
	}
	status := httpStatusForError(err)
	if status == http.StatusInternalServerError {
		http.Error(w, "Internal server error", status)
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Not found", status)
		return
	}
	http.Error(w, err.Error(), status)
}

func respondOK(w http.ResponseWriter, v any, err error) {
	if err != nil {
		respondErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func respondStatus(w http.ResponseWriter, status int, err error) {
	if err != nil {
		respondErr(w, err)
		return
	}
	w.WriteHeader(status)
}

func pathInt(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	id, err := strconv.Atoi(r.PathValue(name))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func parseIntMap(w http.ResponseWriter, raw map[string]int, label string) (map[int]int, bool) {
	out := make(map[int]int, len(raw))
	for k, v := range raw {
		id, err := strconv.Atoi(k)
		if err != nil {
			msg := err.Error()
			if label != "" {
				msg = "invalid " + label + " key: " + k
			}
			http.Error(w, msg, http.StatusBadRequest)
			return nil, false
		}
		out[id] = v
	}
	return out, true
}

type bulkChangesBody struct {
	IDs     []int          `json:"ids"`
	Changes map[string]any `json:"changes"`
}

func getQuerySlice(q url.Values, key string) []string {
	values, ok := q[key]
	if !ok || len(values) == 0 || (len(values) == 1 && values[0] == "") {
		return []string{}
	}
	return values
}

func getQuerySliceInt(q url.Values, key string) []int {
	strs := getQuerySlice(q, key)
	ints := make([]int, 0, len(strs))
	for _, s := range strs {
		if v, err := strconv.Atoi(s); err == nil {
			ints = append(ints, v)
		}
	}
	return ints
}
