package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

const maxLoginBodyBytes = 16 * 1024

type authUserResponse struct {
	User *models.User `json:"user"`
}

func (app *app) postAuthLogin(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBodyBytes)

	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		if isMaxBytesError(err) {
			writeMaxBytesError(w)
			return
		}
		writeJSON(w, http.StatusBadRequest, authErrorResponse{
			Error:   "bad_request",
			Message: services.ErrInvalidInput.Error(),
		})
		return
	}

	user, token, maxAge, err := app.authService.Login(app.clientIP(r), body.Email, body.Password)
	if err != nil {
		var rlErr *services.RateLimitError
		if errors.As(err, &rlErr) {
			w.Header().Set("Retry-After", strconv.Itoa(rlErr.RetryAfterSeconds))
			writeJSON(w, http.StatusTooManyRequests, authErrorResponse{
				Error:   "rate_limited",
				Message: rlErr.Message,
			})
			return
		}
		var lockErr *services.LockError
		if errors.As(err, &lockErr) {
			w.Header().Set("Retry-After", strconv.Itoa(lockErr.RetryAfterSeconds))
			writeJSON(w, http.StatusTooManyRequests, authErrorResponse{
				Error:   "rate_limited",
				Message: lockErr.Message,
			})
			return
		}
		if errors.Is(err, services.ErrInvalidInput) || errors.Is(err, services.ErrPasswordTooLong) {
			writeJSON(w, http.StatusBadRequest, authErrorResponse{
				Error:   "bad_request",
				Message: err.Error(),
			})
			return
		}
		if errors.Is(err, services.ErrInvalidCredentials) {
			writeJSON(w, http.StatusUnauthorized, authErrorResponse{
				Error:   "bad_credentials",
				Message: "Wrong email or password.",
			})
			return
		}
		log.Println("login:", err)
		writeJSON(w, http.StatusInternalServerError, authErrorResponse{
			Error:   "internal_error",
			Message: "Internal server error.",
		})
		return
	}

	app.setSessionCookie(w, r, token, maxAge)
	writeJSON(w, http.StatusOK, authUserResponse{User: user})
}

func (app *app) postAuthLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := app.readSessionCookie(r); err == nil && cookie.Value != "" {
		if err := app.authService.Logout(cookie.Value); err != nil {
			log.Println("logout:", err)
			writeJSON(w, http.StatusInternalServerError, authErrorResponse{
				Error:   "internal_error",
				Message: "Internal server error.",
			})
			return
		}
	}
	app.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *app) getAuthMe(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, authErrorResponse{
			Error:   "unauthorized",
			Message: "Please sign in.",
		})
		return
	}
	writeJSON(w, http.StatusOK, authUserResponse{User: user})
}

func (app *app) postAuthPassword(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	cookie, err := app.readSessionCookie(r)
	if user == nil || err != nil || cookie.Value == "" {
		writeJSON(w, http.StatusUnauthorized, authErrorResponse{
			Error:   "unauthorized",
			Message: "Please sign in.",
		})
		return
	}

	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBodyBytes)

	var body struct {
		Current string `json:"current"`
		Next    string `json:"next"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		if isMaxBytesError(err) {
			writeMaxBytesError(w)
			return
		}
		writeJSON(w, http.StatusBadRequest, authErrorResponse{
			Error:   "bad_request",
			Message: "Enter your current and new password.",
		})
		return
	}

	newToken, maxAge, err := app.authService.ChangePassword(
		app.clientIP(r),
		user.ID,
		cookie.Value,
		body.Current,
		body.Next,
	)
	if err != nil {
		var rlErr *services.RateLimitError
		if errors.As(err, &rlErr) {
			w.Header().Set("Retry-After", strconv.Itoa(rlErr.RetryAfterSeconds))
			writeJSON(w, http.StatusTooManyRequests, authErrorResponse{
				Error:   "rate_limited",
				Message: rlErr.Message,
			})
			return
		}
		var lockErr *services.LockError
		if errors.As(err, &lockErr) {
			w.Header().Set("Retry-After", strconv.Itoa(lockErr.RetryAfterSeconds))
			writeJSON(w, http.StatusTooManyRequests, authErrorResponse{
				Error:   "rate_limited",
				Message: lockErr.Message,
			})
			return
		}
		if errors.Is(err, services.ErrUnauthorized) {
			writeJSON(w, http.StatusUnauthorized, authErrorResponse{
				Error:   "unauthorized",
				Message: "Please sign in.",
			})
			return
		}
		if errors.Is(err, services.ErrWrongCurrentPassword) {
			writeJSON(w, http.StatusBadRequest, authErrorResponse{
				Error:   "bad_credentials",
				Message: err.Error(),
			})
			return
		}
		var policyErr *services.PasswordPolicyError
		if errors.Is(err, services.ErrPasswordUnchanged) || errors.As(err, &policyErr) {
			writeJSON(w, http.StatusBadRequest, authErrorResponse{
				Error:   "bad_request",
				Message: err.Error(),
			})
			return
		}
		log.Println("change password:", err)
		writeJSON(w, http.StatusInternalServerError, authErrorResponse{
			Error:   "internal_error",
			Message: "Internal server error.",
		})
		return
	}

	app.setSessionCookie(w, r, newToken, maxAge)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
