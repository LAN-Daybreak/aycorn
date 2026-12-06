package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

const (
	defaultAPIBodyLimit int64 = 1 << 20  // 1 MiB
	taskBodyLimit       int64 = 10 << 20 // 10 MiB

	contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com data:; img-src 'self' data: blob:; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
)

// withCommon centralizes access logging (path only, never query strings) and
// defense-in-depth security headers around the whole mux in routes().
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
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		respondDecodeErr(w, err)
		return false
	}
	return true
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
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

// httpStatusForError maps a known service/sentinel error to the correct HTTP
// status. Anything unrecognized is a genuinely unexpected failure -> 500.
// This is the single source of truth for error->status mapping, replacing the
// per-handler errors.Is ladders.
func httpStatusForError(err error) int {
	switch {
	case isMaxBytesError(err):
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
		errors.Is(err, services.ErrInvalidTransferFolder),
		errors.Is(err, services.ErrInvalidPinnedOrder),
		errors.Is(err, services.ErrInvalidTimestamp),
		errors.Is(err, services.ErrInvalidDestinationStage),
		errors.Is(err, services.ErrDestinationChecklistRequired),
		errors.Is(err, services.ErrBulkLimitExceeded),
		errors.Is(err, services.ErrInvalidTaskBody),
		errors.Is(err, services.ErrInvalidTaskPriority),
		errors.Is(err, services.ErrInvalidBulkValue),
		errors.Is(err, services.ErrInvalidTransferChecklist),
		errors.Is(err, services.ErrDefaultTaskTypeCategory):
		return http.StatusBadRequest
	case errors.Is(err, services.ErrStageHasTasks),
		errors.Is(err, services.ErrDestinationStageRequired):
		return http.StatusUnprocessableEntity
	case errors.Is(err, services.ErrWorkflowInUse),
		errors.Is(err, services.ErrDuplicateRelationship):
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
