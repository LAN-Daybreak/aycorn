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

	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

// withCommon centralizes request logging around the whole mux in routes().
// Logs r.URL.Path (never query strings) so OAuth codes/state are never logged.
func withCommon(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Println(r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	res, err := json.Marshal(v)
	if err != nil {
		log.Println(err.Error())
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(res)
}

func httpStatusForError(err error) int {
	switch {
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
		errors.Is(err, services.ErrInvalidTimestamp),
		errors.Is(err, services.ErrInvalidDestinationStage),
		errors.Is(err, services.ErrDestinationChecklistRequired):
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

func respondErr(w http.ResponseWriter, err error) {
	log.Println(err.Error())
	http.Error(w, err.Error(), httpStatusForError(err))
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

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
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
