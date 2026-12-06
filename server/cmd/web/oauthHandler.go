package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

const maxOAuthBodyBytes = 16 << 10 // 16 KiB

type oauthErrorBody struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description,omitempty"`
}

func writeOAuthError(w http.ResponseWriter, err error) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	var oauthErr *services.OAuthError
	if errors.As(err, &oauthErr) {
		status := oauthErr.StatusCode
		if status == 0 {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, oauthErrorBody{
			Error:            oauthErr.Code,
			ErrorDescription: oauthErr.Description,
		})
		return
	}
	log.Println("oauth error:", err)
	writeJSON(w, http.StatusInternalServerError, oauthErrorBody{
		Error:            "server_error",
		ErrorDescription: "Internal server error.",
	})
}

// getProtectedResourceMetadata implements RFC 9728 for MCP resource discovery.
func (app *app) getProtectedResourceMetadata(w http.ResponseWriter, r *http.Request) {
	base := app.publicBaseURL(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 app.mcpResourceURL(r),
		"authorization_servers":    []string{base},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{services.OAuthDefaultScope},
	})
}

// getAuthorizationServerMetadata implements RFC 8414 for OAuth 2.1 discovery.
func (app *app) getAuthorizationServerMetadata(w http.ResponseWriter, r *http.Request) {
	base := app.publicBaseURL(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/oauth/authorize",
		"token_endpoint":                        base + "/oauth/token",
		"registration_endpoint":                 base + "/oauth/register",
		"revocation_endpoint":                   base + "/oauth/revoke",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"code_challenge_methods_supported":      []string{"S256"},
		"scopes_supported":                      []string{services.OAuthDefaultScope, "offline_access"},
	})
}

type dcrRequest struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// postOAuthRegister implements RFC 7591 Dynamic Client Registration for public
// PKCE MCP clients.
func (app *app) postOAuthRegister(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	if err := app.oauthService.CheckRegisterRateLimit(app.requestClientIP(r)); err != nil {
		writeOAuthError(w, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxOAuthBodyBytes)
	var body dcrRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, oauthErrorBody{
				Error:            "invalid_client_metadata",
				ErrorDescription: "Request body too large.",
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, oauthErrorBody{
			Error:            "invalid_client_metadata",
			ErrorDescription: "Invalid JSON request body.",
		})
		return
	}

	client, err := app.oauthService.RegisterClient(services.RegisterClientInput{
		ClientName:              body.ClientName,
		RedirectURIs:            body.RedirectURIs,
		GrantTypes:              body.GrantTypes,
		ResponseTypes:           body.ResponseTypes,
		TokenEndpointAuthMethod: body.TokenEndpointAuthMethod,
	})
	if err != nil {
		writeOAuthError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  client.ClientID,
		"client_name":                client.ClientName,
		"redirect_uris":              client.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": client.TokenEndpointAuthMethod,
		"client_id_issued_at":        client.CreatedAt / 1000,
	})
}

// getAPIOAuthAuthorize validates the OAuth 2.1 authorization query parameters
// for the signed-in user and returns metadata for the React consent UI.
func (app *app) getAPIOAuthAuthorize(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	validated, err := app.oauthService.ValidateAuthorizeRequest(services.AuthorizeRequest{
		ClientID:            q.Get("client_id"),
		RedirectURI:         q.Get("redirect_uri"),
		ResponseType:        q.Get("response_type"),
		Scope:               q.Get("scope"),
		State:               q.Get("state"),
		CodeChallenge:       q.Get("code_challenge"),
		CodeChallengeMethod: q.Get("code_challenge_method"),
		Resource:            q.Get("resource"),
	}, app.mcpAllowedResources(r))
	if err != nil {
		writeOAuthError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"clientId":    validated.Client.ClientID,
		"clientName":  validated.Client.ClientName,
		"redirectUri": validated.RedirectURI,
		"scope":       validated.Scope,
		"resource":    validated.Resource,
		"state":       validated.State,
	})
}

type oauthAuthorizeDecisionRequest struct {
	Decision            string `json:"decision"`
	ClientID            string `json:"clientId"`
	RedirectURI         string `json:"redirectUri"`
	ResponseType        string `json:"responseType"`
	Scope               string `json:"scope"`
	State               string `json:"state"`
	CodeChallenge       string `json:"codeChallenge"`
	CodeChallengeMethod string `json:"codeChallengeMethod"`
	Resource            string `json:"resource"`
}

// postAPIOAuthAuthorize processes the user's Approve/Deny decision on the
// consent screen, issuing a single-use authorization code on approval.
func (app *app) postAPIOAuthAuthorize(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user := userFromContext(r.Context())
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, authErrorResponse{Error: "unauthorized", Message: "Please sign in."})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxOAuthBodyBytes)
	var body oauthAuthorizeDecisionRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, oauthErrorBody{
			Error:            "invalid_request",
			ErrorDescription: "Invalid request body.",
		})
		return
	}

	validated, err := app.oauthService.ValidateAuthorizeRequest(services.AuthorizeRequest{
		ClientID:            body.ClientID,
		RedirectURI:         body.RedirectURI,
		ResponseType:        body.ResponseType,
		Scope:               body.Scope,
		State:               body.State,
		CodeChallenge:       body.CodeChallenge,
		CodeChallengeMethod: body.CodeChallengeMethod,
		Resource:            body.Resource,
	}, app.mcpAllowedResources(r))
	if err != nil {
		writeOAuthError(w, err)
		return
	}

	switch strings.ToLower(strings.TrimSpace(body.Decision)) {
	case "deny":
		redirectURL, err := services.BuildAuthorizeRedirect(validated.RedirectURI, map[string]string{
			"error":             "access_denied",
			"error_description": "The user denied the authorization request.",
			"state":             validated.State,
		})
		if err != nil {
			writeOAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"redirectUrl": redirectURL})
		return

	case "approve":
		code, err := app.oauthService.CreateAuthorizationCode(user.ID, validated)
		if err != nil {
			writeOAuthError(w, err)
			return
		}
		redirectURL, err := services.BuildAuthorizeRedirect(validated.RedirectURI, map[string]string{
			"code":  code,
			"state": validated.State,
		})
		if err != nil {
			writeOAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"redirectUrl": redirectURL})
		return

	default:
		writeJSON(w, http.StatusBadRequest, oauthErrorBody{
			Error:            "invalid_request",
			ErrorDescription: "decision must be 'approve' or 'deny'.",
		})
	}
}

// postOAuthToken implements the OAuth 2.1 token endpoint supporting
// authorization_code (PKCE S256) and refresh_token (with rotation).
func (app *app) postOAuthToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	if err := app.oauthService.CheckTokenRateLimit(app.requestClientIP(r)); err != nil {
		writeOAuthError(w, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxOAuthBodyBytes)
	if err := r.ParseForm(); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, oauthErrorBody{
				Error:            "invalid_request",
				ErrorDescription: "Request body too large.",
			})
			return
		}
		writeJSON(w, http.StatusBadRequest, oauthErrorBody{
			Error:            "invalid_request",
			ErrorDescription: "Token request must use application/x-www-form-urlencoded.",
		})
		return
	}

	grantType := r.PostForm.Get("grant_type")
	switch grantType {
	case "authorization_code":
		resp, err := app.oauthService.ExchangeAuthorizationCode(services.TokenExchangeRequest{
			ClientID:     r.PostForm.Get("client_id"),
			Code:         r.PostForm.Get("code"),
			RedirectURI:  r.PostForm.Get("redirect_uri"),
			CodeVerifier: r.PostForm.Get("code_verifier"),
			Resource:     r.PostForm.Get("resource"),
		}, app.mcpAllowedResources(r))
		if err != nil {
			writeOAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)

	case "refresh_token":
		resp, err := app.oauthService.RefreshTokens(services.TokenRefreshRequest{
			ClientID:     r.PostForm.Get("client_id"),
			RefreshToken: r.PostForm.Get("refresh_token"),
			Scope:        r.PostForm.Get("scope"),
			Resource:     r.PostForm.Get("resource"),
		}, app.mcpAllowedResources(r))
		if err != nil {
			writeOAuthError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)

	default:
		writeJSON(w, http.StatusBadRequest, oauthErrorBody{
			Error:            "unsupported_grant_type",
			ErrorDescription: "Supported grant_types are authorization_code and refresh_token.",
		})
	}
}

// postOAuthRevoke implements RFC 7009 token revocation.
func (app *app) postOAuthRevoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	if err := app.oauthService.CheckRevokeRateLimit(app.requestClientIP(r)); err != nil {
		writeOAuthError(w, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxOAuthBodyBytes)
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, oauthErrorBody{
			Error:            "invalid_request",
			ErrorDescription: "Invalid form payload.",
		})
		return
	}

	if err := app.oauthService.RevokeToken(r.PostForm.Get("token"), r.PostForm.Get("client_id")); err != nil {
		writeOAuthError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// deleteOAuthClientGrant revokes all active OAuth tokens for a client belonging
// to the signed-in user (called from Settings UI).
func (app *app) deleteOAuthClientGrant(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user := userFromContext(r.Context())
	if user == nil {
		writeJSON(w, http.StatusUnauthorized, authErrorResponse{Error: "unauthorized", Message: "Please sign in."})
		return
	}
	clientID := strings.TrimSpace(r.PathValue("clientId"))
	if clientID == "" {
		writeJSON(w, http.StatusBadRequest, authErrorResponse{Error: "invalid_request", Message: "Missing client ID."})
		return
	}
	if err := app.oauthService.RevokeUserClientGrants(user.ID, clientID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, authErrorResponse{Error: "not_found", Message: "Connected app not found."})
			return
		}
		log.Println("revoke oauth grant:", err)
		writeJSON(w, http.StatusInternalServerError, authErrorResponse{Error: "internal_error", Message: "Internal server error."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
