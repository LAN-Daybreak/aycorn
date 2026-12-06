package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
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

func requestScheme(r *http.Request) string {
	if isHTTPS(r) {
		return "https"
	}
	return "http"
}

func originMatchesRequest(origin string, r *http.Request) bool {
	if r.Host == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	originScheme := strings.ToLower(u.Scheme)
	if originScheme != "http" && originScheme != "https" {
		return false
	}
	if u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	reqScheme := requestScheme(r)
	if originScheme != reqScheme {
		return false
	}
	return normalizeOriginHost(u.Host, originScheme) == normalizeOriginHost(r.Host, reqScheme)
}

// withCSRF rejects mutating /api/* requests whose Origin header is present and
// does not match the request's effective origin (scheme + host + port).
// Requests without an Origin header (e.g. non-browser clients) are allowed.
func withCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isAPIPath(r.URL.Path) && isMutatingMethod(r.Method) {
			if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
				writeJSON(w, http.StatusForbidden, authErrorResponse{
					Error:   "forbidden",
					Message: "Cross-origin request rejected.",
				})
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				if !originMatchesRequest(origin, r) {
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

		user, err := app.authService.ValidateSession(cookie.Value)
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

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge time.Duration) {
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

// resolveTrustedProxies parses AYCORN_TRUSTED_PROXIES (comma-separated IPs or
// CIDRs, e.g. "127.0.0.1/32,172.16.0.0/12,10.0.0.0/8,::1/128"). Empty by
// default so forwarded headers cannot be spoofed when not behind a proxy.
func resolveTrustedProxies() []netip.Prefix {
	return parseTrustedProxies(os.Getenv("AYCORN_TRUSTED_PROXIES"))
}

func parseTrustedProxies(raw string) []netip.Prefix {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var prefixes []netip.Prefix
	for _, entry := range strings.Split(trimmed, ",") {
		part := strings.TrimSpace(entry)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			prefixes = append(prefixes, p)
			continue
		}
		if addr, err := netip.ParseAddr(part); err == nil {
			prefixes = append(prefixes, netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen()))
			continue
		}
		log.Printf("warning: ignoring invalid AYCORN_TRUSTED_PROXIES entry %q", part)
	}
	return prefixes
}

func isTrustedProxyAddr(addr netip.Addr, trusted []netip.Prefix) bool {
	unmapped := addr.Unmap()
	for _, p := range trusted {
		if p.Contains(unmapped) {
			return true
		}
	}
	return false
}

// requestClientIP resolves the caller's IP for rate limiting. When RemoteAddr
// belongs to a configured AYCORN_TRUSTED_PROXIES CIDR, it trusts
// CF-Connecting-IP first, then the right-most untrusted hop in X-Forwarded-For.
func (app *app) requestClientIP(r *http.Request) string {
	remote := clientIP(r)
	if len(app.trustedProxies) == 0 {
		return remote
	}
	remoteAddr, err := netip.ParseAddr(remote)
	if err != nil || !isTrustedProxyAddr(remoteAddr, app.trustedProxies) {
		return remote
	}

	if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
		if addr, err := netip.ParseAddr(cf); err == nil {
			return addr.Unmap().String()
		}
	}

	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.TrimSpace(parts[i])
			addr, err := netip.ParseAddr(candidate)
			if err != nil {
				continue
			}
			if !isTrustedProxyAddr(addr, app.trustedProxies) {
				return addr.Unmap().String()
			}
		}
	}

	return remote
}
