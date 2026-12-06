package services

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

const (
	OAuthClientIDPrefix     = "ayc_cli_"
	OAuthAuthCodePrefix     = "ayc_code_"
	OAuthAccessTokenPrefix  = "ayc_oat_"
	OAuthRefreshTokenPrefix = "ayc_ort_"
	OAuthDefaultScope       = "mcp:tools"

	OAuthAuthCodeTTL       = 5 * time.Minute
	OAuthAccessTokenTTL    = 1 * time.Hour
	OAuthRefreshTokenTTL   = 30 * 24 * time.Hour
	OAuthTokenTouchWindow  = 5 * time.Minute
	OAuthRefreshReuseGrace = 30 * time.Second

	MaxRegisteredOAuthClients = 200
	StaleOAuthClientAge       = 7 * 24 * time.Hour
	UnauthOAuthClientAge      = 1 * time.Hour
	DeadOAuthTokenRetention   = 24 * time.Hour
	MaxRedirectURIsPerClient  = 10
	MaxOAuthClientNameLength  = 120
	MaxRedirectURILength      = 2048

	OAuthRegisterRateMax   = 10
	OAuthTokenRateMax      = 60
	OAuthRevokeRateMax     = 30
	OAuthRateWindow        = time.Minute
	OAuthRateMaxTrackedIPs = 10_000
)

// OAuthError represents a structured OAuth 2.1 error response (RFC 6749 §5.2).
type OAuthError struct {
	Code        string
	Description string
	StatusCode  int
}

func (e *OAuthError) Error() string {
	if e.Description != "" {
		return e.Code + ": " + e.Description
	}
	return e.Code
}

type RegisterClientInput struct {
	ClientName              string
	RedirectURIs            []string
	GrantTypes              []string
	ResponseTypes           []string
	TokenEndpointAuthMethod string
}

type AuthorizeRequest struct {
	ClientID            string
	RedirectURI         string
	ResponseType        string
	Scope               string
	State               string
	CodeChallenge       string
	CodeChallengeMethod string
	Resource            string
}

type ValidatedAuthorizeRequest struct {
	Client              *models.OAuthClient
	RedirectURI         string
	Scope               string
	State               string
	CodeChallenge       string
	CodeChallengeMethod string
	Resource            string
}

type TokenExchangeRequest struct {
	ClientID     string
	Code         string
	RedirectURI  string
	CodeVerifier string
	Resource     string
}

type TokenRefreshRequest struct {
	ClientID     string
	RefreshToken string
	Scope        string
	Resource     string
}

type OAuthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope,omitempty"`
}

type OAuthService struct {
	OAuthRepo *repos.OAuthRepo
	AuthRepo  *repos.AuthRepo
	Now       func() time.Time

	rateMu       sync.Mutex
	registerHits map[string][]int64
	tokenHits    map[string][]int64
	revokeHits   map[string][]int64
}

func NewOAuthService(oauthRepo *repos.OAuthRepo, authRepo *repos.AuthRepo) *OAuthService {
	return &OAuthService{
		OAuthRepo:    oauthRepo,
		AuthRepo:     authRepo,
		Now:          time.Now,
		registerHits: make(map[string][]int64),
		tokenHits:    make(map[string][]int64),
		revokeHits:   make(map[string][]int64),
	}
}

func (s *OAuthService) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *OAuthService) checkRateLimit(bucket map[string][]int64, ip string, maxHits int) error {
	nowMs := s.now().UnixMilli()
	cutoff := nowMs - OAuthRateWindow.Milliseconds()

	s.rateMu.Lock()
	defer s.rateMu.Unlock()

	if len(bucket) >= OAuthRateMaxTrackedIPs {
		for k, times := range bucket {
			kept := times[:0]
			for _, ts := range times {
				if ts > cutoff {
					kept = append(kept, ts)
				}
			}
			if len(kept) == 0 {
				delete(bucket, k)
			} else {
				bucket[k] = kept
			}
		}
		if len(bucket) >= OAuthRateMaxTrackedIPs {
			return &OAuthError{
				Code:        "temporarily_unavailable",
				Description: "Too many requests. Please try again shortly.",
				StatusCode:  429,
			}
		}
	}

	hits := bucket[ip]
	kept := hits[:0]
	for _, ts := range hits {
		if ts > cutoff {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= maxHits {
		bucket[ip] = kept
		return &OAuthError{
			Code:        "temporarily_unavailable",
			Description: "Too many requests. Please try again shortly.",
			StatusCode:  429,
		}
	}
	bucket[ip] = append(kept, nowMs)
	return nil
}

func (s *OAuthService) CheckRegisterRateLimit(ip string) error {
	return s.checkRateLimit(s.registerHits, ip, OAuthRegisterRateMax)
}

func (s *OAuthService) CheckTokenRateLimit(ip string) error {
	return s.checkRateLimit(s.tokenHits, ip, OAuthTokenRateMax)
}

func (s *OAuthService) CheckRevokeRateLimit(ip string) error {
	return s.checkRateLimit(s.revokeHits, ip, OAuthRevokeRateMax)
}

var forbiddenRedirectSchemes = map[string]bool{
	"javascript": true,
	"data":       true,
	"vbscript":   true,
	"file":       true,
	"blob":       true,
	"about":      true,
	"ftp":        true,
	"ws":         true,
	"wss":        true,
	"intent":     true,
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(host)
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func isValidURIScheme(scheme string) bool {
	if len(scheme) == 0 {
		return false
	}
	for i := 0; i < len(scheme); i++ {
		c := scheme[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !isLower {
				return false
			}
			continue
		}
		if !isLower && !isDigit && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

// ValidateRedirectURI enforces OAuth 2.1 / RFC 8252 redirect URI rules:
//   - HTTPS URLs with a hostname
//   - Loopback HTTP URLs (localhost, 127.0.0.1, [::1])
//   - Private-use native app schemes (e.g. cursor://, vscode://), rejecting
//     dangerous schemes (javascript:, data:, file:, intent:, etc.) and non-loopback http://
//   - Never allows fragments (#), whitespace/control chars, or embedded userinfo.
func ValidateRedirectURI(raw string) error {
	if raw == "" || len(raw) > MaxRedirectURILength {
		return errors.New("redirect_uri is empty or too long")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] <= 0x20 || raw[i] == 0x7f {
			return errors.New("redirect_uri contains invalid whitespace or control characters")
		}
	}
	if strings.Contains(raw, "#") {
		return errors.New("redirect_uri must not contain a fragment")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("redirect_uri is not a valid URI")
	}
	if u.User != nil {
		return errors.New("redirect_uri must not contain userinfo")
	}

	scheme := strings.ToLower(u.Scheme)
	if !isValidURIScheme(scheme) || forbiddenRedirectSchemes[scheme] {
		return errors.New("redirect_uri scheme is not allowed")
	}

	switch scheme {
	case "https":
		if u.Hostname() == "" {
			return errors.New("https redirect_uri must include a hostname")
		}
	case "http":
		if !isLoopbackHost(u.Hostname()) {
			return errors.New("http redirect_uri is only allowed for loopback addresses (localhost, 127.0.0.1, ::1)")
		}
	default:
		// Native custom URI scheme (e.g. cursor://..., vscode://...)
		if u.Host == "" && u.Path == "" && u.Opaque == "" {
			return errors.New("custom-scheme redirect_uri must specify a host or path")
		}
	}
	return nil
}

// redirectURIMatchesRegistered checks exact equality first, and additionally
// implements RFC 8252 §7.3 loopback dynamic port matching so native clients
// registering http://127.0.0.1/callback can bind an ephemeral local port.
func redirectURIMatchesRegistered(registered []string, candidate string) bool {
	if slices.Contains(registered, candidate) {
		return true
	}
	candURL, err := url.Parse(candidate)
	if err != nil || strings.ToLower(candURL.Scheme) != "http" || !isLoopbackHost(candURL.Hostname()) {
		return false
	}
	for _, reg := range registered {
		regURL, err := url.Parse(reg)
		if err != nil || strings.ToLower(regURL.Scheme) != "http" || !isLoopbackHost(regURL.Hostname()) {
			continue
		}
		if strings.EqualFold(regURL.Hostname(), candURL.Hostname()) &&
			regURL.Path == candURL.Path &&
			regURL.RawQuery == candURL.RawQuery {
			return true
		}
	}
	return false
}

// NormalizeResourceURL canonicalizes an RFC 8707 resource URL for comparison.
func NormalizeResourceURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.Contains(trimmed, "#") {
		return "", errors.New("resource must not contain a fragment")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errors.New("resource must be an absolute URI")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("resource must use http or https")
	}
	host := strings.ToLower(u.Host)
	switch scheme {
	case "http":
		host = strings.TrimSuffix(host, ":80")
	case "https":
		host = strings.TrimSuffix(host, ":443")
	}
	path := strings.TrimRight(u.Path, "/")
	return fmt.Sprintf("%s://%s%s", scheme, host, path), nil
}

func defaultResourceFromAllowed(allowedResources []string) string {
	for _, a := range allowedResources {
		if norm, err := NormalizeResourceURL(a); err == nil && norm != "" {
			return norm
		}
	}
	return ""
}

func resourceMatchesAllowed(resource string, allowedResources []string) bool {
	if resource == "" {
		return true
	}
	norm, err := NormalizeResourceURL(resource)
	if err != nil || norm == "" {
		return false
	}
	for _, allowed := range allowedResources {
		aNorm, err := NormalizeResourceURL(allowed)
		if err == nil && aNorm != "" && norm == aNorm {
			return true
		}
	}
	return false
}

func normalizeRequestedScope(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return OAuthDefaultScope
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(fields)+1)
	add := func(sc string) {
		if !seen[sc] {
			seen[sc] = true
			out = append(out, sc)
		}
	}
	for _, f := range fields {
		switch f {
		case OAuthDefaultScope, "offline_access":
			add(f)
		}
	}
	if !seen[OAuthDefaultScope] {
		out = append([]string{OAuthDefaultScope}, out...)
	}
	return strings.Join(out, " ")
}

func isValidPKCEChallenge(s string) bool {
	if len(s) < 43 || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !ok {
			return false
		}
	}
	return true
}

func isValidPKCEVerifier(s string) bool {
	if len(s) < 43 || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '.' || c == '_' || c == '~'
		if !ok {
			return false
		}
	}
	return true
}

func verifyPKCES256(verifier, challenge string) bool {
	if !isValidPKCEVerifier(verifier) || !isValidPKCEChallenge(challenge) {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(challenge)) == 1
}

// RegisterClient implements RFC 7591 Dynamic Client Registration for public PKCE clients.
func (s *OAuthService) RegisterClient(in RegisterClientInput) (*models.OAuthClient, error) {
	if len(in.RedirectURIs) == 0 || len(in.RedirectURIs) > MaxRedirectURIsPerClient {
		return nil, &OAuthError{
			Code:        "invalid_redirect_uri",
			Description: "redirect_uris must contain between 1 and 10 URIs",
			StatusCode:  400,
		}
	}

	deduped := make([]string, 0, len(in.RedirectURIs))
	for _, uri := range in.RedirectURIs {
		if err := ValidateRedirectURI(uri); err != nil {
			return nil, &OAuthError{
				Code:        "invalid_redirect_uri",
				Description: err.Error(),
				StatusCode:  400,
			}
		}
		if !slices.Contains(deduped, uri) {
			deduped = append(deduped, uri)
		}
	}

	authMethod := strings.TrimSpace(in.TokenEndpointAuthMethod)
	if authMethod == "" {
		authMethod = "none"
	}
	if authMethod != "none" {
		return nil, &OAuthError{
			Code:        "invalid_client_metadata",
			Description: "only public clients with token_endpoint_auth_method=none are supported",
			StatusCode:  400,
		}
	}

	if len(in.GrantTypes) > 0 && !slices.Contains(in.GrantTypes, "authorization_code") {
		return nil, &OAuthError{
			Code:        "invalid_client_metadata",
			Description: "grant_types must include authorization_code",
			StatusCode:  400,
		}
	}
	if len(in.ResponseTypes) > 0 && !slices.Contains(in.ResponseTypes, "code") {
		return nil, &OAuthError{
			Code:        "invalid_client_metadata",
			Description: "response_types must include code",
			StatusCode:  400,
		}
	}

	name := strings.TrimSpace(in.ClientName)
	if name == "" {
		name = "MCP Client"
	}
	if utf8.RuneCountInString(name) > MaxOAuthClientNameLength {
		runes := []rune(name)
		name = string(runes[:MaxOAuthClientNameLength])
	}

	nowMs := s.now().UnixMilli()
	count, err := s.OAuthRepo.CountClients()
	if err != nil {
		return nil, err
	}
	if count >= MaxRegisteredOAuthClients {
		_ = s.OAuthRepo.PruneDeadTokens(nowMs - DeadOAuthTokenRetention.Milliseconds())
		_ = s.OAuthRepo.PruneStaleClients(
			nowMs-StaleOAuthClientAge.Milliseconds(),
			nowMs-UnauthOAuthClientAge.Milliseconds(),
			nowMs,
		)
		count, err = s.OAuthRepo.CountClients()
		if err != nil {
			return nil, err
		}
		if count >= MaxRegisteredOAuthClients {
			return nil, &OAuthError{
				Code:        "temporarily_unavailable",
				Description: "Maximum number of registered OAuth clients reached",
				StatusCode:  429,
			}
		}
	}

	clientID, err := generatePrefixedToken(OAuthClientIDPrefix, 18)
	if err != nil {
		return nil, err
	}

	client := models.OAuthClient{
		ClientID:                clientID,
		ClientName:              name,
		RedirectURIs:            deduped,
		TokenEndpointAuthMethod: authMethod,
		CreatedAt:               nowMs,
	}
	if err := s.OAuthRepo.CreateClient(client); err != nil {
		return nil, err
	}
	return &client, nil
}

// ValidateAuthorizeRequest validates all OAuth 2.1 authorization request parameters
// before rendering the consent UI or issuing an authorization code.
func (s *OAuthService) ValidateAuthorizeRequest(req AuthorizeRequest, allowedResources []string) (*ValidatedAuthorizeRequest, error) {
	if strings.TrimSpace(req.ClientID) == "" {
		return nil, &OAuthError{Code: "invalid_request", Description: "client_id is required", StatusCode: 400}
	}
	client, err := s.OAuthRepo.FindClient(req.ClientID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &OAuthError{Code: "invalid_client", Description: "unknown client_id", StatusCode: 400}
	}
	if err != nil {
		return nil, err
	}

	if req.RedirectURI == "" {
		return nil, &OAuthError{Code: "invalid_request", Description: "redirect_uri is required", StatusCode: 400}
	}
	if err := ValidateRedirectURI(req.RedirectURI); err != nil {
		return nil, &OAuthError{Code: "invalid_request", Description: err.Error(), StatusCode: 400}
	}
	if !redirectURIMatchesRegistered(client.RedirectURIs, req.RedirectURI) {
		return nil, &OAuthError{Code: "invalid_request", Description: "redirect_uri does not match registered URIs for this client", StatusCode: 400}
	}

	if req.ResponseType != "code" {
		return nil, &OAuthError{Code: "unsupported_response_type", Description: "response_type must be code", StatusCode: 400}
	}
	if req.CodeChallengeMethod != "S256" {
		return nil, &OAuthError{Code: "invalid_request", Description: "PKCE code_challenge_method=S256 is required", StatusCode: 400}
	}
	if !isValidPKCEChallenge(req.CodeChallenge) {
		return nil, &OAuthError{Code: "invalid_request", Description: "invalid PKCE code_challenge", StatusCode: 400}
	}

	normResource := defaultResourceFromAllowed(allowedResources)
	if strings.TrimSpace(req.Resource) != "" {
		if !resourceMatchesAllowed(req.Resource, allowedResources) {
			return nil, &OAuthError{Code: "invalid_target", Description: "requested resource does not match this server", StatusCode: 400}
		}
		normResource, _ = NormalizeResourceURL(req.Resource)
	}

	return &ValidatedAuthorizeRequest{
		Client:              client,
		RedirectURI:         req.RedirectURI,
		Scope:               normalizeRequestedScope(req.Scope),
		State:               req.State,
		CodeChallenge:       req.CodeChallenge,
		CodeChallengeMethod: "S256",
		Resource:            normResource,
	}, nil
}

// CreateAuthorizationCode issues a single-use 5-minute authorization code bound
// to the validated request, userID, and a pre-assigned token family_id so code
// replay can revoke any tokens issued from the original exchange (OAuth 2.1 §4.1.3).
func (s *OAuthService) CreateAuthorizationCode(userID int, req *ValidatedAuthorizeRequest) (string, error) {
	nowMs := s.now().UnixMilli()
	_ = s.OAuthRepo.PruneExpiredAuthCodes(nowMs)

	rawCode, err := generatePrefixedToken(OAuthAuthCodePrefix, 32)
	if err != nil {
		return "", err
	}
	familyID, err := generatePrefixedToken("fam_", 16)
	if err != nil {
		return "", err
	}

	code := models.OAuthAuthCode{
		CodeHash:            hashRawToken(rawCode),
		FamilyID:            familyID,
		ClientID:            req.Client.ClientID,
		UserID:              userID,
		RedirectURI:         req.RedirectURI,
		CodeChallenge:       req.CodeChallenge,
		CodeChallengeMethod: req.CodeChallengeMethod,
		Scope:               req.Scope,
		Resource:            req.Resource,
		CreatedAt:           nowMs,
		ExpiresAt:           nowMs + OAuthAuthCodeTTL.Milliseconds(),
	}
	if err := s.OAuthRepo.CreateAuthCode(code); err != nil {
		return "", err
	}
	_ = s.OAuthRepo.TouchClient(req.Client.ClientID, nowMs)
	return rawCode, nil
}

// BuildAuthorizeRedirect appends query parameters to a validated redirect_uri.
func BuildAuthorizeRedirect(redirectURI string, params map[string]string) (string, error) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", err
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// ExchangeAuthorizationCode validates the code + PKCE verifier and mints an
// OAuth 2.1 access + refresh token pair. Replaying an already-consumed code
// immediately revokes its token family per OAuth 2.1 §4.1.3.
func (s *OAuthService) ExchangeAuthorizationCode(req TokenExchangeRequest, allowedResources []string) (*OAuthTokenResponse, error) {
	if req.Code == "" || req.ClientID == "" || req.RedirectURI == "" || req.CodeVerifier == "" {
		return nil, &OAuthError{Code: "invalid_request", Description: "code, client_id, redirect_uri, and code_verifier are required", StatusCode: 400}
	}

	nowMs := s.now().UnixMilli()
	codeHash := hashRawToken(req.Code)
	authCode, alreadyUsed, err := s.OAuthRepo.ConsumeAuthCode(codeHash, nowMs)
	if alreadyUsed {
		if authCode != nil && authCode.FamilyID != "" {
			_ = s.OAuthRepo.RevokeFamily(authCode.FamilyID, nowMs)
		}
		return nil, &OAuthError{Code: "invalid_grant", Description: "authorization code has already been used; associated tokens revoked", StatusCode: 400}
	}
	if errors.Is(err, sql.ErrNoRows) || authCode == nil {
		return nil, &OAuthError{Code: "invalid_grant", Description: "authorization code is invalid or expired", StatusCode: 400}
	}
	if err != nil {
		return nil, err
	}

	if authCode.ClientID != req.ClientID || authCode.RedirectURI != req.RedirectURI {
		return nil, &OAuthError{Code: "invalid_grant", Description: "authorization code does not match client_id or redirect_uri", StatusCode: 400}
	}
	if !verifyPKCES256(req.CodeVerifier, authCode.CodeChallenge) {
		return nil, &OAuthError{Code: "invalid_grant", Description: "PKCE code_verifier verification failed", StatusCode: 400}
	}

	boundResource := authCode.Resource
	if strings.TrimSpace(req.Resource) != "" {
		if !resourceMatchesAllowed(req.Resource, allowedResources) {
			return nil, &OAuthError{Code: "invalid_target", Description: "requested resource does not match this server", StatusCode: 400}
		}
		normReqRes, _ := NormalizeResourceURL(req.Resource)
		if boundResource != "" && boundResource != normReqRes {
			return nil, &OAuthError{Code: "invalid_grant", Description: "resource does not match authorization request", StatusCode: 400}
		}
		boundResource = normReqRes
	}
	if boundResource == "" {
		boundResource = defaultResourceFromAllowed(allowedResources)
	}

	if _, err := s.AuthRepo.FindUserByID(authCode.UserID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &OAuthError{Code: "invalid_grant", Description: "account no longer exists", StatusCode: 400}
		}
		return nil, err
	}

	familyID := authCode.FamilyID
	if familyID == "" {
		familyID, err = generatePrefixedToken("fam_", 16)
		if err != nil {
			return nil, err
		}
	}
	rawAccess, err := generatePrefixedToken(OAuthAccessTokenPrefix, 32)
	if err != nil {
		return nil, err
	}
	rawRefresh, err := generatePrefixedToken(OAuthRefreshTokenPrefix, 32)
	if err != nil {
		return nil, err
	}

	_, err = s.OAuthRepo.CreateToken(models.OAuthToken{
		FamilyID:         familyID,
		ClientID:         authCode.ClientID,
		UserID:           authCode.UserID,
		AccessTokenHash:  hashRawToken(rawAccess),
		RefreshTokenHash: hashRawToken(rawRefresh),
		Scope:            authCode.Scope,
		Resource:         boundResource,
		CreatedAt:        nowMs,
		AccessExpiresAt:  nowMs + OAuthAccessTokenTTL.Milliseconds(),
		RefreshExpiresAt: nowMs + OAuthRefreshTokenTTL.Milliseconds(),
	})
	if err != nil {
		return nil, err
	}
	_ = s.OAuthRepo.TouchClient(authCode.ClientID, nowMs)

	return &OAuthTokenResponse{
		AccessToken:  rawAccess,
		TokenType:    "Bearer",
		ExpiresIn:    int(OAuthAccessTokenTTL / time.Second),
		RefreshToken: rawRefresh,
		Scope:        authCode.Scope,
	}, nil
}

// RefreshTokens rotates an active refresh token. Presenting an already-rotated
// refresh token outside the brief retry grace window triggers reuse detection
// and revokes the entire token family.
func (s *OAuthService) RefreshTokens(req TokenRefreshRequest, allowedResources []string) (*OAuthTokenResponse, error) {
	if req.RefreshToken == "" || req.ClientID == "" {
		return nil, &OAuthError{Code: "invalid_request", Description: "refresh_token and client_id are required", StatusCode: 400}
	}

	nowMs := s.now().UnixMilli()
	tok, err := s.OAuthRepo.FindTokenByRefreshHash(hashRawToken(req.RefreshToken))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &OAuthError{Code: "invalid_grant", Description: "invalid refresh token", StatusCode: 400}
	}
	if err != nil {
		return nil, err
	}

	if tok.RotatedAt != nil {
		if nowMs-*tok.RotatedAt <= OAuthRefreshReuseGrace.Milliseconds() {
			// Within the brief grace window, treat as a benign network retry /
			// concurrent refresh without wiping out the freshly issued family.
			return nil, &OAuthError{Code: "invalid_grant", Description: "refresh token was just rotated", StatusCode: 400}
		}
		_ = s.OAuthRepo.RevokeFamily(tok.FamilyID, nowMs)
		return nil, &OAuthError{Code: "invalid_grant", Description: "refresh token reuse detected; grant revoked", StatusCode: 400}
	}

	if tok.RevokedAt != nil || tok.RefreshExpiresAt <= nowMs || tok.ClientID != req.ClientID {
		return nil, &OAuthError{Code: "invalid_grant", Description: "refresh token is invalid or expired", StatusCode: 400}
	}

	boundResource := tok.Resource
	if strings.TrimSpace(req.Resource) != "" {
		if !resourceMatchesAllowed(req.Resource, allowedResources) {
			return nil, &OAuthError{Code: "invalid_target", Description: "requested resource does not match this server", StatusCode: 400}
		}
		normReqRes, _ := NormalizeResourceURL(req.Resource)
		if boundResource != "" && boundResource != normReqRes {
			return nil, &OAuthError{Code: "invalid_grant", Description: "resource does not match grant", StatusCode: 400}
		}
		boundResource = normReqRes
	}
	if boundResource == "" {
		boundResource = defaultResourceFromAllowed(allowedResources)
	}

	if _, err := s.AuthRepo.FindUserByID(tok.UserID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &OAuthError{Code: "invalid_grant", Description: "account no longer exists", StatusCode: 400}
		}
		return nil, err
	}

	rawAccess, err := generatePrefixedToken(OAuthAccessTokenPrefix, 32)
	if err != nil {
		return nil, err
	}
	rawRefresh, err := generatePrefixedToken(OAuthRefreshTokenPrefix, 32)
	if err != nil {
		return nil, err
	}

	_, rotated, err := s.OAuthRepo.RotateToken(tok.ID, nowMs, models.OAuthToken{
		FamilyID:         tok.FamilyID,
		ClientID:         tok.ClientID,
		UserID:           tok.UserID,
		AccessTokenHash:  hashRawToken(rawAccess),
		RefreshTokenHash: hashRawToken(rawRefresh),
		Scope:            tok.Scope,
		Resource:         boundResource,
		CreatedAt:        nowMs,
		AccessExpiresAt:  nowMs + OAuthAccessTokenTTL.Milliseconds(),
		RefreshExpiresAt: nowMs + OAuthRefreshTokenTTL.Milliseconds(),
	})
	if err != nil {
		return nil, err
	}
	if !rotated {
		// Concurrent rotation race just won; return invalid_grant without wiping the winner.
		return nil, &OAuthError{Code: "invalid_grant", Description: "refresh token already rotated", StatusCode: 400}
	}
	_ = s.OAuthRepo.TouchClient(tok.ClientID, nowMs)
	_ = s.OAuthRepo.PruneDeadTokens(nowMs - DeadOAuthTokenRetention.Milliseconds())

	return &OAuthTokenResponse{
		AccessToken:  rawAccess,
		TokenType:    "Bearer",
		ExpiresIn:    int(OAuthAccessTokenTTL / time.Second),
		RefreshToken: rawRefresh,
		Scope:        tok.Scope,
	}, nil
}

// ValidateAccessToken validates an OAuth 2.1 Bearer access token for the MCP
// endpoint and enforces RFC 8707 resource audience matching.
func (s *OAuthService) ValidateAccessToken(raw string, allowedResources []string) (*models.User, *models.OAuthToken, error) {
	if !strings.HasPrefix(raw, OAuthAccessTokenPrefix) {
		return nil, nil, ErrInvalidAPIToken
	}

	tok, err := s.OAuthRepo.FindTokenByAccessHash(hashRawToken(raw))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrInvalidAPIToken
	}
	if err != nil {
		return nil, nil, err
	}

	nowMs := s.now().UnixMilli()
	if tok.RevokedAt != nil || tok.RotatedAt != nil || tok.AccessExpiresAt <= nowMs {
		return nil, nil, ErrInvalidAPIToken
	}
	if tok.Resource != "" && !resourceMatchesAllowed(tok.Resource, allowedResources) {
		return nil, nil, ErrInvalidAPIToken
	}

	user, err := s.AuthRepo.FindUserByID(tok.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrInvalidAPIToken
	}
	if err != nil {
		return nil, nil, err
	}

	if tok.LastUsedAt == nil || nowMs-*tok.LastUsedAt >= OAuthTokenTouchWindow.Milliseconds() {
		_ = s.OAuthRepo.TouchToken(tok.ID, nowMs)
		_ = s.OAuthRepo.TouchClient(tok.ClientID, nowMs)
		t := nowMs
		tok.LastUsedAt = &t
	}

	return user, tok, nil
}

// RevokeToken implements RFC 7009 token revocation for either access or refresh tokens.
func (s *OAuthService) RevokeToken(raw string, clientID string) error {
	if raw == "" {
		return nil
	}
	nowMs := s.now().UnixMilli()
	h := hashRawToken(raw)

	var tok *models.OAuthToken
	var err error
	if strings.HasPrefix(raw, OAuthRefreshTokenPrefix) {
		tok, err = s.OAuthRepo.FindTokenByRefreshHash(h)
	} else if strings.HasPrefix(raw, OAuthAccessTokenPrefix) {
		tok, err = s.OAuthRepo.FindTokenByAccessHash(h)
	} else {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if clientID != "" && tok.ClientID != clientID {
		return nil
	}
	return s.OAuthRepo.RevokeFamily(tok.FamilyID, nowMs)
}

func (s *OAuthService) ListUserGrants(userID int) ([]models.OAuthGrantSummary, error) {
	return s.OAuthRepo.ListActiveGrantsForUser(userID, s.now().UnixMilli())
}

func (s *OAuthService) RevokeUserClientGrants(userID int, clientID string) error {
	n, err := s.OAuthRepo.RevokeByUserAndClient(userID, clientID, s.now().UnixMilli())
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
