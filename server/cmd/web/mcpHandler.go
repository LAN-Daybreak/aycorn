package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/mcpserver"
	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

func resolvePublicURL() string {
	raw := strings.TrimSpace(os.Getenv("AYCORN_PUBLIC_URL"))
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		log.Printf("warning: ignoring invalid AYCORN_PUBLIC_URL %q", raw)
		return ""
	}
	return strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/")
}

func resolveDefaultLocation() *time.Location {
	for _, env := range []string{"AYCORN_TZ", "TZ"} {
		if name := strings.TrimSpace(os.Getenv(env)); name != "" {
			loc, err := time.LoadLocation(name)
			if err == nil {
				return loc
			}
			log.Printf("warning: ignoring invalid %s=%q: %v", env, name, err)
		}
	}
	return time.Local
}

func resolveMCPAllowedOrigins() map[string]bool {
	raw := strings.TrimSpace(os.Getenv("AYCORN_MCP_ALLOWED_ORIGINS"))
	if raw == "" {
		return nil
	}
	allowed := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		o := strings.ToLower(strings.TrimRight(strings.TrimSpace(part), "/"))
		if o != "" {
			allowed[o] = true
		}
	}
	return allowed
}

func (app *app) publicBaseURL(r *http.Request) string {
	if app.publicURL != "" {
		return app.publicURL
	}
	scheme := requestScheme(r)
	host := r.Host
	if host == "" {
		host = "localhost:8000"
	}
	return scheme + "://" + host
}

func (app *app) mcpResourceURL(r *http.Request) string {
	return app.publicBaseURL(r) + "/mcp"
}

func (app *app) mcpAllowedResources(r *http.Request) []string {
	base := app.publicBaseURL(r)
	return []string{base + "/mcp", base}
}

func extractBearerToken(r *http.Request) (token string, present bool) {
	raw := strings.TrimSpace(r.Header.Get("Authorization"))
	if raw == "" {
		return "", false
	}
	scheme, rest, ok := strings.Cut(raw, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", true
	}
	tok := strings.TrimSpace(rest)
	return tok, true
}

func writeMCPUnauthorized(w http.ResponseWriter, resourceMetadataURL string, invalidToken bool) {
	w.Header().Set("Cache-Control", "no-store")
	header := fmt.Sprintf(`Bearer resource_metadata="%s"`, resourceMetadataURL)
	if invalidToken {
		header += `, error="invalid_token"`
	}
	w.Header().Set("WWW-Authenticate", header)
	writeJSON(w, http.StatusUnauthorized, authErrorResponse{
		Error:   "unauthorized",
		Message: "Valid Bearer token required.",
	})
}

// withMCPCORS applies spec-compliant CORS headers for public OAuth discovery,
// registration, and token endpoints. Cookies are never allowed cross-origin.
func withMCPCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Mcp-Session-Id, MCP-Protocol-Version")
		w.Header().Set("Access-Control-Expose-Headers", "WWW-Authenticate, Mcp-Session-Id")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (app *app) isAllowedMCPOrigin(origin string, r *http.Request) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if isLoopbackHostname(u.Host) {
		return true
	}
	if originMatchesRequest(origin, r) {
		return true
	}
	if app.publicURL != "" {
		if pu, err := url.Parse(app.publicURL); err == nil {
			if strings.EqualFold(pu.Scheme, scheme) && normalizeOriginHost(pu.Host, strings.ToLower(pu.Scheme)) == normalizeOriginHost(u.Host, scheme) {
				return true
			}
		}
	}
	if app.mcpAllowedOrigins != nil && app.mcpAllowedOrigins[strings.ToLower(origin)] {
		return true
	}
	return false
}

// withMCPOriginProtection enforces the MCP Streamable HTTP Origin validation
// requirement (rejecting untrusted browser origins with 403 while permitting
// non-browser clients that omit Origin, loopback dev clients, same-origin, and
// explicitly allowlisted origins).
func (app *app) withMCPOriginProtection(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if !app.isAllowedMCPOrigin(origin, r) {
				writeJSON(w, http.StatusForbidden, authErrorResponse{
					Error:   "forbidden",
					Message: "Origin not allowed.",
				})
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Mcp-Session-Id, MCP-Protocol-Version")
			w.Header().Set("Access-Control-Expose-Headers", "WWW-Authenticate, Mcp-Session-Id")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// withMCPAuth authenticates /mcp requests using either a Personal Access Token
// (ayc_...) or an OAuth 2.1 access token (ayc_oat_...), returning an RFC 9728
// WWW-Authenticate challenge on 401.
func (app *app) withMCPAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		metaURL := app.publicBaseURL(r) + "/.well-known/oauth-protected-resource"

		raw, present := extractBearerToken(r)
		if !present || raw == "" {
			writeMCPUnauthorized(w, metaURL, present)
			return
		}

		var (
			user *models.User
			err  error
		)
		if strings.HasPrefix(raw, services.OAuthAccessTokenPrefix) {
			user, _, err = app.oauthService.ValidateAccessToken(raw, app.mcpAllowedResources(r))
		} else {
			user, _, err = app.tokenService.ValidateToken(raw)
		}

		if err != nil {
			if errors.Is(err, services.ErrInvalidAPIToken) {
				writeMCPUnauthorized(w, metaURL, true)
				return
			}
			log.Println("mcp auth:", err)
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

func isLoopbackHostname(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// withMCPHostGuard protects against DNS rebinding when AYCORN_PUBLIC_URL is
// set and the SDK's localhost-only check is disabled to allow local reverse
// proxies (such as cloudflared) to forward the public Host header.
func (app *app) withMCPHostGuard(next http.Handler) http.Handler {
	if app.publicURL == "" {
		return next
	}
	parsed, err := url.Parse(app.publicURL)
	if err != nil || parsed.Host == "" {
		return next
	}
	allowedHost := strings.ToLower(parsed.Host)
	allowedHostNoPort := strings.ToLower(parsed.Hostname())

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqHost := strings.ToLower(strings.TrimSpace(r.Host))
		reqHostNoPort := reqHost
		if h, _, err := net.SplitHostPort(reqHost); err == nil {
			reqHostNoPort = strings.Trim(h, "[]")
		}
		if reqHost == allowedHost || reqHostNoPort == allowedHostNoPort || isLoopbackHostname(reqHost) {
			next.ServeHTTP(w, r)
			return
		}
		writeJSON(w, http.StatusForbidden, authErrorResponse{
			Error:   "forbidden",
			Message: "Host not allowed.",
		})
	})
}

func (app *app) mcpHTTPHandler() http.Handler {
	disableLocalhost := app.publicURL != ""
	mcpHandler := mcpserver.NewHTTPHandler(mcpserver.Deps{
		Version:                 version,
		DefaultLocation:         app.defaultLocation,
		ProjectService:          app.projectService,
		ProjectFolderService:    app.projectFolderService,
		ChecklistService:        app.checklistService,
		TaskService:             app.taskService,
		WorkflowService:         app.workflowService,
		StageService:            app.stageService,
		TaskTypeService:         app.taskTypeService,
		TaskRelationshipService: app.taskRelationshipService,
	}, disableLocalhost)

	return app.withMCPOriginProtection(app.withMCPHostGuard(app.withMCPAuth(mcpHandler)))
}
