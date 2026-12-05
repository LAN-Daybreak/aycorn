package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

const sessionCookieName = "aycorn_session"

type authContextKey struct{}

type authErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func userFromContext(ctx context.Context) *models.User {
	u, _ := ctx.Value(authContextKey{}).(*models.User)
	return u
}

func isAPIPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

func isPublicAPIRequest(r *http.Request) bool {
	if r.Method == http.MethodOptions {
		return true
	}
	return r.Method == http.MethodPost && r.URL.Path == "/api/auth/login"
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

func normalizeOriginHost(host, scheme string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	switch scheme {
	case "http":
		h = strings.TrimSuffix(h, ":80")
	case "https":
		h = strings.TrimSuffix(h, ":443")
	}
	return h
}

func originMatchesHost(origin, reqHost string) bool {
	if reqHost == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return normalizeOriginHost(u.Host, u.Scheme) == normalizeOriginHost(reqHost, u.Scheme)
}

// withCSRF rejects mutating /api/* requests whose Origin header is present and
// does not match the request Host. Requests without an Origin header (e.g.
// non-browser clients) are allowed.
func withCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) && isMutatingMethod(r.Method) {
			if origin := r.Header.Get("Origin"); origin != "" {
				if !originMatchesHost(origin, r.Host) {
					writeJSON(w, http.StatusForbidden, authErrorResponse{
						Error:   "forbidden",
						Message: "Cross-origin request rejected.",
					})
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// withAuth enforces a valid session cookie on every /api/* route except
// POST /api/auth/login (and OPTIONS preflight). Static SPA assets are served
// unauthenticated so the login page can load.
func (app *app) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAPIPath(r.URL.Path) || isPublicAPIRequest(r) {
			next.ServeHTTP(w, r)
			return
		}

		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || cookie.Value == "" {
			writeJSON(w, http.StatusUnauthorized, authErrorResponse{
				Error:   "unauthorized",
				Message: "Please sign in.",
			})
			return
		}

		user, refreshed, remaining, err := app.authService.ValidateSession(cookie.Value)
		if err != nil {
			if errors.Is(err, services.ErrUnauthorized) {
				writeJSON(w, http.StatusUnauthorized, authErrorResponse{
					Error:   "unauthorized",
					Message: "Please sign in.",
				})
				return
			}
			log.Println("validate session:", err)
			writeJSON(w, http.StatusInternalServerError, authErrorResponse{
				Error:   "internal_error",
				Message: "Internal server error.",
			})
			return
		}

		if refreshed {
			setSessionCookie(w, r, cookie.Value, remaining)
		}

		ctx := context.WithValue(r.Context(), authContextKey{}, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func removeSessionSetCookieHeaders(w http.ResponseWriter) {
	existing := w.Header().Values("Set-Cookie")
	if len(existing) == 0 {
		return
	}
	prefix := sessionCookieName + "="
	w.Header().Del("Set-Cookie")
	for _, v := range existing {
		if !strings.HasPrefix(v, prefix) {
			w.Header().Add("Set-Cookie", v)
		}
	}
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge time.Duration) {
	removeSessionSetCookieHeaders(w)
	secs := int(maxAge / time.Second)
	if secs < 0 {
		secs = 0
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
		MaxAge:   secs,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	removeSessionSetCookieHeaders(w)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if addr := strings.TrimSpace(r.RemoteAddr); addr != "" {
		return addr
	}
	return "unknown"
}
