package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

const (
	sessionCookieName       = "aycorn_session"
	secureSessionCookieName = "__Host-aycorn_session"
)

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

func (app *app) requestScheme(r *http.Request) string {
	if app.isHTTPS(r) {
		return "https"
	}
	return "http"
}

func (app *app) originMatchesRequest(origin string, r *http.Request) bool {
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
	reqScheme := app.requestScheme(r)
	if originScheme != reqScheme {
		return false
	}
	return normalizeOriginHost(u.Host, originScheme) == normalizeOriginHost(r.Host, reqScheme)
}

// withCSRF rejects mutating /api/* requests with Sec-Fetch-Site: cross-site or
// whose Origin header is present and does not match the request's effective
// origin (scheme + host + port). Requests without browser Origin/Sec-Fetch-Site
// headers (e.g. non-browser clients) are allowed.
func (app *app) withCSRF(next http.Handler) http.Handler {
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
				if !app.originMatchesRequest(origin, r) {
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

		cookie, err := app.readSessionCookie(r)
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

func (app *app) isTrustedProxyRequest(r *http.Request) bool {
	if len(app.trustedProxies) == 0 {
		return false
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil || host == "" {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	if host == "" {
		return false
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	return isTrustedProxy(addr, app.trustedProxies)
}

func (app *app) isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if !app.isTrustedProxyRequest(r) {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

// readSessionCookie reads __Host-aycorn_session on HTTPS requests (preventing
// sibling-subdomain cookie shadowing) and aycorn_session on plain HTTP.
func (app *app) readSessionCookie(r *http.Request) (*http.Cookie, error) {
	if app.isHTTPS(r) {
		return r.Cookie(secureSessionCookieName)
	}
	return r.Cookie(sessionCookieName)
}

func (app *app) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge time.Duration) {
	secs := int(maxAge / time.Second)
	if secs < 0 {
		secs = 0
	}
	https := app.isHTTPS(r)
	if https {
		http.SetCookie(w, &http.Cookie{
			Name:     secureSessionCookieName,
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   true,
			MaxAge:   secs,
		})
		// Expire any legacy unprefixed cookie when operating over HTTPS.
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookieName,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   true,
			MaxAge:   -1,
			Expires:  time.Unix(0, 0),
		})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   false,
		MaxAge:   secs,
	})
}

func (app *app) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	https := app.isHTTPS(r)
	if https {
		http.SetCookie(w, &http.Cookie{
			Name:     secureSessionCookieName,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   true,
			MaxAge:   -1,
			Expires:  time.Unix(0, 0),
		})
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   https,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

// parseTrustedProxies parses a comma-separated list of IP addresses or CIDRs
// (e.g. "127.0.0.1/32,172.16.0.0/12,10.0.0.0/8") from AYCORN_TRUSTED_PROXIES.
func parseTrustedProxies(envVal string) ([]netip.Prefix, error) {
	if strings.TrimSpace(envVal) == "" {
		return nil, nil
	}
	parts := strings.Split(envVal, ",")
	prefixes := make([]netip.Prefix, 0, len(parts))
	for _, raw := range parts {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			p, err := netip.ParsePrefix(entry)
			if err != nil {
				return nil, fmt.Errorf("invalid CIDR %q: %w", entry, err)
			}
			addr := p.Addr().Unmap()
			bits := p.Bits()
			if p.Addr().Is4In6() && bits >= 96 {
				bits -= 96
			}
			prefixes = append(prefixes, netip.PrefixFrom(addr, bits).Masked())
		} else {
			addr, err := netip.ParseAddr(entry)
			if err != nil {
				return nil, fmt.Errorf("invalid IP %q: %w", entry, err)
			}
			addr = addr.Unmap()
			prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return prefixes, nil
}

func isTrustedProxy(addr netip.Addr, trusted []netip.Prefix) bool {
	if !addr.IsValid() || len(trusted) == 0 {
		return false
	}
	unmapped := addr.Unmap()
	for _, p := range trusted {
		if p.Contains(unmapped) {
			return true
		}
	}
	return false
}

// extractClientIP returns the client IP for rate limiting and lockout checks.
// Proxy headers (CF-Connecting-IP, X-Forwarded-For) are honored ONLY when the
// immediate peer (r.RemoteAddr) falls inside trustedProxies; otherwise they are
// ignored completely to prevent IP spoofing.
func extractClientIP(r *http.Request, trustedProxies []netip.Prefix) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil || host == "" {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	if host == "" {
		return "unknown"
	}

	remoteAddr, parseErr := netip.ParseAddr(host)
	if parseErr != nil {
		return host
	}
	remoteAddr = remoteAddr.Unmap()

	if !isTrustedProxy(remoteAddr, trustedProxies) {
		return remoteAddr.String()
	}

	// 1. Prefer CF-Connecting-IP when valid.
	if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
		if cfAddr, err := netip.ParseAddr(cf); err == nil {
			return cfAddr.Unmap().String()
		}
	}

	// 2. Fall back to right-most untrusted hop in X-Forwarded-For.
	xffHeaders := r.Header.Values("X-Forwarded-For")
	for i := len(xffHeaders) - 1; i >= 0; i-- {
		hops := strings.Split(xffHeaders[i], ",")
		for j := len(hops) - 1; j >= 0; j-- {
			hop := strings.TrimSpace(hops[j])
			if hop == "" {
				continue
			}
			hopAddr, err := netip.ParseAddr(hop)
			if err != nil {
				continue
			}
			hopAddr = hopAddr.Unmap()
			if !isTrustedProxy(hopAddr, trustedProxies) {
				return hopAddr.String()
			}
		}
	}

	return remoteAddr.String()
}

func (app *app) clientIP(r *http.Request) string {
	return extractClientIP(r, app.trustedProxies)
}
