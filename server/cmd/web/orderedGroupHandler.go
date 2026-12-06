package main

import (
	"encoding/json"
	"net/http"

	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

func registerOrderedGroupRoutes(mux *http.ServeMux, basePath string, svc *services.OrderedGroupService, transferField string) {
	mux.HandleFunc("GET "+basePath, func(w http.ResponseWriter, r *http.Request) {
		items, err := svc.GetAll()
		respondOK(w, items, err)
	})
	mux.HandleFunc("POST "+basePath, func(w http.ResponseWriter, r *http.Request) {
		created, err := svc.Create()
		respondOK(w, created, err)
	})
	mux.HandleFunc("PUT "+basePath+"/reorder", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			IDs []int `json:"ids"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		respondOK(w, true, svc.Reorder(body.IDs))
	})
	mux.HandleFunc("PUT "+basePath+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathInt(w, r, "id")
		if !ok {
			return
		}
		var body struct {
			Name string `json:"name"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		updated, err := svc.Update(id, body.Name)
		respondOK(w, updated, err)
	})
	mux.HandleFunc("DELETE "+basePath+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathInt(w, r, "id")
		if !ok {
			return
		}
		var raw map[string]json.RawMessage
		if !decodeJSON(w, r, &raw) {
			return
		}
		var transferID int
		if v, exists := raw[transferField]; exists {
			if err := json.Unmarshal(v, &transferID); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		respondOK(w, true, svc.Delete(id, transferID))
	})
}
