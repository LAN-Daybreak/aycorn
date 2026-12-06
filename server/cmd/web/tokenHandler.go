package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

const maxTokenBodyBytes = 16 << 10 // 16 KiB

type createAPITokenRequest struct {
	Name          string `json:"name"`
	ExpiresInDays *int   `json:"expiresInDays"`
}

func (app *app) getTokens(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user := userFromContext(r.Context())
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, authErrorResponse{Error: "unauthorized", Message: "Please sign in."})
		return
	}

	tokens, err := app.tokenService.ListTokens(user.ID)
	if err != nil {
		log.Println("list api tokens:", err)
		writeJSON(w, http.StatusInternalServerError, authErrorResponse{Error: "internal_error", Message: "Internal server error."})
		return
	}
	grants, err := app.oauthService.ListUserGrants(user.ID)
	if err != nil {
		log.Println("list oauth grants:", err)
		writeJSON(w, http.StatusInternalServerError, authErrorResponse{Error: "internal_error", Message: "Internal server error."})
		return
	}

	writeJSON(w, http.StatusOK, struct {
		Tokens      []models.APIToken          `json:"tokens"`
		OAuthGrants []models.OAuthGrantSummary `json:"oauthGrants"`
		MCPEndpoint string                     `json:"mcpEndpoint"`
	}{
		Tokens:      tokens,
		OAuthGrants: grants,
		MCPEndpoint: app.mcpResourceURL(r),
	})
}

func (app *app) postToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user := userFromContext(r.Context())
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, authErrorResponse{Error: "unauthorized", Message: "Please sign in."})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxTokenBodyBytes)
	var body createAPITokenRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, authErrorResponse{Error: "invalid_request", Message: "Invalid request body."})
		return
	}

	created, err := app.tokenService.CreateToken(user.ID, body.Name, body.ExpiresInDays)
	if err != nil {
		if errors.Is(err, services.ErrInvalidTokenName) || errors.Is(err, services.ErrInvalidTokenExpiry) {
			writeJSON(w, http.StatusBadRequest, authErrorResponse{Error: "invalid_request", Message: err.Error()})
			return
		}
		log.Println("create api token:", err)
		writeJSON(w, http.StatusInternalServerError, authErrorResponse{Error: "internal_error", Message: "Internal server error."})
		return
	}

	writeJSON(w, http.StatusCreated, struct {
		Token *models.CreatedAPIToken `json:"token"`
	}{Token: created})
}

func (app *app) deleteToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user := userFromContext(r.Context())
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, authErrorResponse{Error: "unauthorized", Message: "Please sign in."})
		return
	}

	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, authErrorResponse{Error: "invalid_request", Message: "Invalid token ID."})
		return
	}

	if err := app.tokenService.RevokeToken(user.ID, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, authErrorResponse{Error: "not_found", Message: "Token not found."})
			return
		}
		log.Println("revoke api token:", err)
		writeJSON(w, http.StatusInternalServerError, authErrorResponse{Error: "internal_error", Message: "Internal server error."})
		return
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
