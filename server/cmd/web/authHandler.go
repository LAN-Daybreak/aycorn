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

func writeAuthErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, authErrorResponse{Error: code, Message: msg})
}

// respondAuthErr maps auth service errors for both login and password change.
// Note: ErrInvalidCredentials is login-only (401); ChangePassword returns
// ErrWrongCurrentPassword (400) so a mistyped current password does not sign the user out.
func respondAuthErr(w http.ResponseWriter, label string, err error) {
	var rlErr *services.RateLimitError
	var lockErr *services.LockError
	var policyErr *services.PasswordPolicyError
	switch {
	case errors.As(err, &rlErr):
		w.Header().Set("Retry-After", strconv.Itoa(rlErr.RetryAfterSeconds))
		writeAuthErr(w, http.StatusTooManyRequests, "rate_limited", rlErr.Message)
	case errors.As(err, &lockErr):
		w.Header().Set("Retry-After", strconv.Itoa(lockErr.RetryAfterSeconds))
		writeAuthErr(w, http.StatusTooManyRequests, "rate_limited", lockErr.Message)
	case errors.Is(err, services.ErrUnauthorized):
		writeAuthErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in.")
	case errors.Is(err, services.ErrInvalidCredentials):
		writeAuthErr(w, http.StatusUnauthorized, "bad_credentials", "Wrong email or password.")
	case errors.Is(err, services.ErrWrongCurrentPassword):
		writeAuthErr(w, http.StatusBadRequest, "bad_credentials", err.Error())
	case errors.Is(err, services.ErrInvalidInput),
		errors.Is(err, services.ErrPasswordTooLong),
		errors.Is(err, services.ErrPasswordUnchanged),
		errors.Is(err, services.ErrInvalidTheme),
		errors.As(err, &policyErr):
		writeAuthErr(w, http.StatusBadRequest, "bad_request", err.Error())
	default:
		log.Println(label+":", err)
		writeAuthErr(w, http.StatusInternalServerError, "internal_error", "Internal server error.")
	}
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
		writeAuthErr(w, http.StatusBadRequest, "bad_request", services.ErrInvalidInput.Error())
		return
	}

	user, token, maxAge, err := app.authService.Login(app.clientIP(r), body.Email, body.Password)
	if err != nil {
		respondAuthErr(w, "login", err)
		return
	}

	app.setSessionCookie(w, r, token, maxAge)
	writeJSON(w, http.StatusOK, authUserResponse{User: user})
}

func (app *app) postAuthLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := app.readSessionCookie(r); err == nil && cookie.Value != "" {
		if err := app.authService.Logout(cookie.Value); err != nil {
			log.Println("logout:", err)
			writeAuthErr(w, http.StatusInternalServerError, "internal_error", "Internal server error.")
			return
		}
	}
	app.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *app) getAuthMe(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in.")
		return
	}
	writeJSON(w, http.StatusOK, authUserResponse{User: user})
}

func (app *app) postAuthPassword(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	cookie, err := app.readSessionCookie(r)
	if user == nil || err != nil || cookie.Value == "" {
		writeAuthErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in.")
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
		writeAuthErr(w, http.StatusBadRequest, "bad_request", "Enter your current and new password.")
		return
	}

	newToken, maxAge, err := app.authService.ChangePassword(
		app.clientIP(r), user.ID, cookie.Value, body.Current, body.Next,
	)
	if err != nil {
		respondAuthErr(w, "change password", err)
		return
	}

	app.setSessionCookie(w, r, newToken, maxAge)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (app *app) putAuthTheme(w http.ResponseWriter, r *http.Request) {
	user := userFromContext(r.Context())
	if user == nil {
		writeAuthErr(w, http.StatusUnauthorized, "unauthorized", "Please sign in.")
		return
	}

	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBodyBytes)

	var body struct {
		Theme string `json:"theme"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		if isMaxBytesError(err) {
			writeMaxBytesError(w)
			return
		}
		writeAuthErr(w, http.StatusBadRequest, "bad_request", "Invalid theme payload.")
		return
	}

	updated, err := app.authService.UpdateTheme(user.ID, body.Theme)
	if err != nil {
		respondAuthErr(w, "update theme", err)
		return
	}

	writeJSON(w, http.StatusOK, authUserResponse{User: updated})
}
