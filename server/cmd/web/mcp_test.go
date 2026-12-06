package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	_ "modernc.org/sqlite"
)

func newFullTestApp(t *testing.T, publicURL string) (*app, *sql.DB, func(time.Duration)) {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })

	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.Up(db, "sql"); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time { return now }
	advance := func(d time.Duration) { now = now.Add(d) }

	authRepo := &repos.AuthRepo{DB: db}
	tokenRepo := &repos.TokenRepo{DB: db}
	oauthRepo := &repos.OAuthRepo{DB: db}
	projectRepo := &repos.ProjectRepo{DB: db}
	checklistRepo := &repos.ChecklistRepo{DB: db}
	taskRepo := &repos.TaskRepo{DB: db}
	workflowRepo := &repos.WorkflowRepo{DB: db}
	stageRepo := &repos.StageRepo{DB: db}
	taskTypeRepo := &repos.TaskTypeRepo{DB: db}
	taskTypeCategoryRepo := &repos.TaskTypeCategoryRepo{DB: db}
	taskRelationshipRepo := &repos.TaskRelationshipRepo{DB: db}
	projectFolderRepo := &repos.ProjectFolderRepo{DB: db}

	authSvc := services.NewAuthService(authRepo)
	authSvc.Now = nowFn
	authSvc.FailureDelay = func() {}

	tokenSvc := services.NewTokenService(tokenRepo, authRepo)
	tokenSvc.Now = nowFn

	oauthSvc := services.NewOAuthService(oauthRepo, authRepo)
	oauthSvc.Now = nowFn

	a := &app{
		publicURL:            publicURL,
		defaultLocation:      time.UTC,
		authRepo:             authRepo,
		tokenRepo:            tokenRepo,
		oauthRepo:            oauthRepo,
		projectRepo:          projectRepo,
		checklistRepo:        checklistRepo,
		workflowRepo:         workflowRepo,
		stageRepo:            stageRepo,
		taskTypeRepo:         taskTypeRepo,
		taskTypeCategoryRepo: taskTypeCategoryRepo,
		taskRelationshipRepo: taskRelationshipRepo,
		projectFolderRepo:    projectFolderRepo,

		authService:  authSvc,
		tokenService: tokenSvc,
		oauthService: oauthSvc,
		projectService: &services.ProjectService{
			ProjectRepo:   projectRepo,
			TaskRepo:      taskRepo,
			ChecklistRepo: checklistRepo,
			WorkflowRepo:  workflowRepo,
			StageRepo:     stageRepo,
			FolderRepo:    projectFolderRepo,
		},
		projectFolderService: &services.ProjectFolderService{FolderRepo: projectFolderRepo},
		checklistService:     &services.ChecklistService{ChecklistRepo: checklistRepo, TaskRepo: taskRepo},
		taskService: &services.TaskService{
			TaskRepo:      taskRepo,
			TaskTypeRepo:  taskTypeRepo,
			StageRepo:     stageRepo,
			ProjectRepo:   projectRepo,
			ChecklistRepo: checklistRepo,
			AuthRepo:      authRepo,
		},
		workflowService: &services.WorkflowService{
			WorkflowRepo: workflowRepo,
			ProjectRepo:  projectRepo,
			StageRepo:    stageRepo,
		},
		stageService:            &services.StageService{StageRepo: stageRepo},
		taskTypeService:         &services.TaskTypeService{TaskTypeRepo: taskTypeRepo, CategoryRepo: taskTypeCategoryRepo},
		taskTypeCategoryService: &services.TaskTypeCategoryService{CategoryRepo: taskTypeCategoryRepo},
		taskRelationshipService: &services.TaskRelationshipService{TaskRelationshipRepo: taskRelationshipRepo},
	}

	return a, db, advance
}

func pkcePair(verifier string) (string, string) {
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (b *bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+b.token)
	base := b.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

func TestValidateRedirectURITable(t *testing.T) {
	cases := []struct {
		uri     string
		wantErr bool
	}{
		{"https://claude.ai/api/mcp/auth_callback", false},
		{"HTTPS://EXAMPLE.COM/callback", false},
		{"http://127.0.0.1:4321/cb", false},
		{"http://127.0.0.1/cb", false},
		{"http://localhost:8080/oauth/callback", false},
		{"http://[::1]:5555/cb", false},
		{"cursor://anysphere.cursor-mcp/oauth/callback", false},
		{"vscode://publisher.ext/callback", false},
		{"", true},
		{"http://evil.example.com/cb", true},
		{"javascript:alert(1)", true},
		{"JAVASCRIPT:alert(1)", true},
		{"data:text/html,hi", true},
		{"intent://scan/#Intent;scheme=zxing;end", true},
		{"file:///etc/passwd", true},
		{"https://claude.ai/cb#frag", true},
		{"https://user:pass@claude.ai/cb", true},
		{"https://claude.ai/cb with space", true},
	}
	for _, tc := range cases {
		err := services.ValidateRedirectURI(tc.uri)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateRedirectURI(%q) err=%v, wantErr=%v", tc.uri, err, tc.wantErr)
		}
	}
}

func TestMCPAuthChallengeOriginAndDiscovery(t *testing.T) {
	a, _, _ := newFullTestApp(t, "https://aycorn.daybreak.build")
	h := a.routes()

	// Unauthenticated /mcp returns 401 + RFC 9728 WWW-Authenticate + Cache-Control: no-store.
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", strings.NewReader(`{}`))
	req.Host = "aycorn.daybreak.build"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
	}
	wantMeta := `Bearer resource_metadata="https://aycorn.daybreak.build/.well-known/oauth-protected-resource"`
	if got := rec.Header().Get("WWW-Authenticate"); got != wantMeta {
		t.Fatalf("WWW-Authenticate = %q, want %q", got, wantMeta)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	// Foreign Host rejected with 403 when AYCORN_PUBLIC_URL is set.
	badHostReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", strings.NewReader(`{}`))
	badHostReq.Host = "evil.example.com"
	badHostRec := httptest.NewRecorder()
	h.ServeHTTP(badHostRec, badHostReq)
	if badHostRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign host, got %d", badHostRec.Code)
	}

	// Untrusted browser Origin on /mcp rejected with 403.
	badOriginReq := httptest.NewRequest(http.MethodPost, "https://aycorn.daybreak.build/mcp", strings.NewReader(`{}`))
	badOriginReq.Header.Set("Origin", "https://evil.example.com")
	badOriginRec := httptest.NewRecorder()
	h.ServeHTTP(badOriginRec, badOriginReq)
	if badOriginRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted Origin on /mcp, got %d", badOriginRec.Code)
	}

	// Loopback Origin (e.g. MCP Inspector) allowed on OPTIONS /mcp.
	optReq := httptest.NewRequest(http.MethodOptions, "https://aycorn.daybreak.build/mcp", nil)
	optReq.Header.Set("Origin", "http://localhost:6274")
	optRec := httptest.NewRecorder()
	h.ServeHTTP(optRec, optReq)
	if optRec.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS /mcp status = %d", optRec.Code)
	}
	if optRec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:6274" {
		t.Fatalf("expected reflected loopback Origin, got %q", optRec.Header().Get("Access-Control-Allow-Origin"))
	}
	if optRec.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("must not set Access-Control-Allow-Credentials")
	}

	// Protected resource metadata.
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		mReq := httptest.NewRequest(http.MethodGet, "https://aycorn.daybreak.build"+path, nil)
		mRec := httptest.NewRecorder()
		h.ServeHTTP(mRec, mReq)
		if mRec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d", path, mRec.Code)
		}
		var meta map[string]any
		if err := json.Unmarshal(mRec.Body.Bytes(), &meta); err != nil {
			t.Fatalf("unmarshal %s: %v", path, err)
		}
		if meta["resource"] != "https://aycorn.daybreak.build/mcp" {
			t.Fatalf("resource = %v", meta["resource"])
		}
	}

	// Authorization server metadata.
	asReq := httptest.NewRequest(http.MethodGet, "https://aycorn.daybreak.build/.well-known/oauth-authorization-server", nil)
	asRec := httptest.NewRecorder()
	h.ServeHTTP(asRec, asReq)
	if asRec.Code != http.StatusOK {
		t.Fatalf("AS metadata status = %d", asRec.Code)
	}
	var asMeta map[string]any
	if err := json.Unmarshal(asRec.Body.Bytes(), &asMeta); err != nil {
		t.Fatalf("unmarshal AS metadata: %v", err)
	}
	if asMeta["authorization_endpoint"] != "https://aycorn.daybreak.build/oauth/authorize" {
		t.Fatalf("unexpected authorization_endpoint: %v", asMeta["authorization_endpoint"])
	}
}

func TestTrustedProxyClientIPAndRateLimits(t *testing.T) {
	a, _, _ := newFullTestApp(t, "")
	h := a.routes()

	// Without trustedProxies, CF-Connecting-IP cannot spoof client IP.
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/register", nil)
	req.RemoteAddr = "172.18.0.1:50000"
	req.Header.Set("CF-Connecting-IP", "203.0.113.9")
	if got := a.requestClientIP(req); got != "172.18.0.1" {
		t.Fatalf("expected RemoteAddr when untrusted, got %q", got)
	}

	// With trustedProxies configured, CF-Connecting-IP isolates callers behind the proxy.
	a.trustedProxies = parseTrustedProxies("127.0.0.1/32,172.16.0.0/12")
	if got := a.requestClientIP(req); got != "203.0.113.9" {
		t.Fatalf("expected CF-Connecting-IP when trusted, got %q", got)
	}

	// Right-most untrusted X-Forwarded-For hop when CF-Connecting-IP absent.
	xffReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/register", nil)
	xffReq.RemoteAddr = "127.0.0.1:50000"
	xffReq.Header.Set("X-Forwarded-For", "198.51.100.1, 203.0.113.42, 172.18.0.1")
	if got := a.requestClientIP(xffReq); got != "203.0.113.42" {
		t.Fatalf("expected right-most untrusted XFF IP, got %q", got)
	}

	// Exceeding /oauth/register rate limit for IP A returns 429, while IP B still succeeds.
	for i := 0; i < services.OAuthRegisterRateMax; i++ {
		r := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/register", strings.NewReader(`{"client_name":"A","redirect_uris":["https://claude.ai/cb"]}`))
		r.RemoteAddr = "172.18.0.1:4000"
		r.Header.Set("CF-Connecting-IP", "203.0.113.10")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != http.StatusCreated {
			t.Fatalf("call %d expected 201, got %d", i, rec.Code)
		}
	}

	blockedReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/register", strings.NewReader(`{"client_name":"A","redirect_uris":["https://claude.ai/cb"]}`))
	blockedReq.RemoteAddr = "172.18.0.1:4000"
	blockedReq.Header.Set("CF-Connecting-IP", "203.0.113.10")
	blockedRec := httptest.NewRecorder()
	h.ServeHTTP(blockedRec, blockedReq)
	if blockedRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after rate limit, got %d", blockedRec.Code)
	}

	otherIPReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/register", strings.NewReader(`{"client_name":"B","redirect_uris":["https://claude.ai/cb"]}`))
	otherIPReq.RemoteAddr = "172.18.0.1:4000"
	otherIPReq.Header.Set("CF-Connecting-IP", "203.0.113.20")
	otherIPRec := httptest.NewRecorder()
	h.ServeHTTP(otherIPRec, otherIPReq)
	if otherIPRec.Code != http.StatusCreated {
		t.Fatalf("expected different client IP to succeed with 201, got %d", otherIPRec.Code)
	}
}

func TestPersonalAccessTokensCLIAndPasswordResetRevocation(t *testing.T) {
	a, _, advance := newFullTestApp(t, "")
	h := a.routes()

	user, err := a.authService.CreateUser("alice@example.com", "Alice", "correct horse battery staple")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	bob, err := a.authService.CreateUser("bob@example.com", "Bob", "another very strong passphrase")
	if err != nil {
		t.Fatalf("create bob: %v", err)
	}
	aliceCookie := loginTestUser(t, h, "alice@example.com", "correct horse battery staple")
	bobCookie := loginTestUser(t, h, "bob@example.com", "another very strong passphrase")

	// CSRF protection: cross-site Sec-Fetch-Site rejected on POST /api/tokens.
	csrfReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/tokens", strings.NewReader(`{"name":"Bad"}`))
	csrfReq.AddCookie(aliceCookie)
	csrfReq.Header.Set("Sec-Fetch-Site", "cross-site")
	csrfRec := httptest.NewRecorder()
	h.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site POST /api/tokens, got %d", csrfRec.Code)
	}

	// Create PAT via HTTP API.
	createReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/tokens", strings.NewReader(`{"name":"Claude Code","expiresInDays":7}`))
	createReq.AddCookie(aliceCookie)
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/tokens status = %d: %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Token struct {
			ID    int    `json:"id"`
			Token string `json:"token"`
		} `json:"token"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &createResp)
	if !strings.HasPrefix(createResp.Token.Token, "ayc_") {
		t.Fatalf("unexpected token format: %q", createResp.Token.Token)
	}

	// Create an OAuth grant for Alice too.
	cli, err := a.oauthService.RegisterClient(services.RegisterClientInput{
		ClientName:   "Alice App",
		RedirectURIs: []string{"https://claude.ai/cb"},
	})
	if err != nil {
		t.Fatalf("register client: %v", err)
	}
	v, ch := pkcePair("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")
	valReq, err := a.oauthService.ValidateAuthorizeRequest(services.AuthorizeRequest{
		ClientID:            cli.ClientID,
		RedirectURI:         "https://claude.ai/cb",
		ResponseType:        "code",
		CodeChallenge:       ch,
		CodeChallengeMethod: "S256",
	}, []string{"http://localhost:8000/mcp"})
	if err != nil {
		t.Fatalf("validate authz: %v", err)
	}
	code, err := a.oauthService.CreateAuthorizationCode(user.ID, valReq)
	if err != nil {
		t.Fatalf("create code: %v", err)
	}
	oauthTok, err := a.oauthService.ExchangeAuthorizationCode(services.TokenExchangeRequest{
		ClientID:     cli.ClientID,
		Code:         code,
		RedirectURI:  "https://claude.ai/cb",
		CodeVerifier: v,
	}, []string{"http://localhost:8000/mcp"})
	if err != nil {
		t.Fatalf("exchange code: %v", err)
	}

	// Bob cannot revoke Alice's OAuth grant via DELETE /api/oauth/grants/{clientId}.
	bobDel := httptest.NewRequest(http.MethodDelete, "http://localhost:8000/api/oauth/grants/"+cli.ClientID, nil)
	bobDel.AddCookie(bobCookie)
	bobDelRec := httptest.NewRecorder()
	h.ServeHTTP(bobDelRec, bobDel)
	if bobDelRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when Bob tries to revoke Alice's OAuth grant, got %d", bobDelRec.Code)
	}
	if _, _, err := a.oauthService.ValidateAccessToken(oauthTok.AccessToken, []string{"http://localhost:8000/mcp"}); err != nil {
		t.Fatalf("Alice's OAuth token should still be valid: %v", err)
	}

	// Alice changes her password -> revokes BOTH her PAT and her OAuth grant!
	pwReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/password", strings.NewReader(`{"current":"correct horse battery staple","next":"brand new very strong password"}`))
	pwReq.AddCookie(aliceCookie)
	pwRec := httptest.NewRecorder()
	h.ServeHTTP(pwRec, pwReq)
	if pwRec.Code != http.StatusOK {
		t.Fatalf("password change failed: %d %s", pwRec.Code, pwRec.Body.String())
	}

	if _, _, err := a.tokenService.ValidateToken(createResp.Token.Token); err == nil {
		t.Fatal("expected PAT to be revoked on password change")
	}
	if _, _, err := a.oauthService.ValidateAccessToken(oauthTok.AccessToken, []string{"http://localhost:8000/mcp"}); err == nil {
		t.Fatal("expected OAuth access token to be revoked on password change")
	}

	// CLI rejects negative --expires-days and requires --email with multiple users.
	var cliOut bytes.Buffer
	if err := dispatchTokenCLI([]string{"create", "--email", "bob@example.com", "--name", "Neg", "--expires-days", "-5"}, &cliOut, a.authRepo, a.tokenService); err == nil {
		t.Fatal("expected negative --expires-days to fail")
	}
	if err := dispatchTokenCLI([]string{"create", "--name", "NoEmail"}, &cliOut, a.authRepo, a.tokenService); err == nil {
		t.Fatal("expected missing --email with multiple users to fail")
	}
	if err := dispatchTokenCLI([]string{"create", "--email", "bob@example.com", "--name", "Bob CLI", "--expires-days", "3"}, &cliOut, a.authRepo, a.tokenService); err != nil {
		t.Fatalf("CLI create for bob: %v", err)
	}
	if !strings.Contains(cliOut.String(), "ayc_") {
		t.Fatalf("missing token in CLI output: %s", cliOut.String())
	}
	// Verify expiry works.
	toks, _ := a.tokenService.ListTokens(bob.ID)
	if len(toks) != 1 {
		t.Fatalf("expected 1 token for bob, got %d", len(toks))
	}
	advance(4 * 24 * time.Hour)
	lines := strings.Split(strings.TrimSpace(cliOut.String()), "\n")
	rawBobToken := lines[len(lines)-1]
	if _, _, err := a.tokenService.ValidateToken(rawBobToken); err == nil {
		t.Fatal("expected expired CLI token to be rejected")
	}
}

func TestOAuth21FullFlowCodeReplayRevocationGraceAndPruning(t *testing.T) {
	a, _, advance := newFullTestApp(t, "")
	h := a.routes()

	if _, err := a.authService.CreateUser("bob@example.com", "Bob", "correct horse battery staple"); err != nil {
		t.Fatalf("create user: %v", err)
	}
	cookie := loginTestUser(t, h, "bob@example.com", "correct horse battery staple")

	// Register client with portless loopback URI to test RFC 8252 §7.3 dynamic port matching.
	regBody := `{"client_name":"Native CLI","redirect_uris":["http://127.0.0.1/callback","https://claude.ai/api/mcp/auth_callback"]}`
	regReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/register", strings.NewReader(regBody))
	regRec := httptest.NewRecorder()
	h.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register status = %d: %s", regRec.Code, regRec.Body.String())
	}
	var regResp struct {
		ClientID string `json:"client_id"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regResp)

	verifier, challenge := pkcePair("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~")
	dynamicLoopbackURI := "http://127.0.0.1:54321/callback"
	resource := "http://localhost:8000/mcp"

	// Approve consent with dynamic loopback port.
	approvePayload, _ := json.Marshal(map[string]string{
		"decision":            "approve",
		"clientId":            regResp.ClientID,
		"redirectUri":         dynamicLoopbackURI,
		"responseType":        "code",
		"scope":               "mcp:tools",
		"state":               "state-1",
		"codeChallenge":       challenge,
		"codeChallengeMethod": "S256",
		"resource":            resource,
	})
	appReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/oauth/authorize", bytes.NewReader(approvePayload))
	appReq.AddCookie(cookie)
	appRec := httptest.NewRecorder()
	h.ServeHTTP(appRec, appReq)
	if appRec.Code != http.StatusOK {
		t.Fatalf("approve with dynamic loopback port failed: %d %s", appRec.Code, appRec.Body.String())
	}
	var appResp struct {
		RedirectURL string `json:"redirectUrl"`
	}
	_ = json.Unmarshal(appRec.Body.Bytes(), &appResp)
	parsedRedir, _ := url.Parse(appResp.RedirectURL)
	code := parsedRedir.Query().Get("code")

	// Exchange with mismatched resource must fail (note: code is consumed on attempt, so test mismatch on a fresh code first).
	badResForm := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {regResp.ClientID},
		"code":          {code},
		"redirect_uri":  {dynamicLoopbackURI},
		"code_verifier": {verifier},
		"resource":      {"https://evil.example.com/mcp"},
	}
	badResReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(badResForm.Encode()))
	badResReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badResRec := httptest.NewRecorder()
	h.ServeHTTP(badResRec, badResReq)
	if badResRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on mismatched resource, got %d", badResRec.Code)
	}

	// Issue fresh code, test expiry.
	expReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/oauth/authorize", bytes.NewReader(approvePayload))
	expReq.AddCookie(cookie)
	expRec := httptest.NewRecorder()
	h.ServeHTTP(expRec, expReq)
	var expResp struct {
		RedirectURL string `json:"redirectUrl"`
	}
	_ = json.Unmarshal(expRec.Body.Bytes(), &expResp)
	uExp, _ := url.Parse(expResp.RedirectURL)
	expiredCode := uExp.Query().Get("code")
	advance(6 * time.Minute)

	expTokForm := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {regResp.ClientID},
		"code":          {expiredCode},
		"redirect_uri":  {dynamicLoopbackURI},
		"code_verifier": {verifier},
		"resource":      {resource},
	}
	expTokReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(expTokForm.Encode()))
	expTokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	expTokRec := httptest.NewRecorder()
	h.ServeHTTP(expTokRec, expTokReq)
	if expTokRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for expired code, got %d", expTokRec.Code)
	}

	// Issue fresh code, exchange cleanly, then replay code -> MUST revoke issued token (M1 / OAuth 2.1 §4.1.3)!
	okReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/oauth/authorize", bytes.NewReader(approvePayload))
	okReq.AddCookie(cookie)
	okRec := httptest.NewRecorder()
	h.ServeHTTP(okRec, okReq)
	var okResp struct {
		RedirectURL string `json:"redirectUrl"`
	}
	_ = json.Unmarshal(okRec.Body.Bytes(), &okResp)
	uOK, _ := url.Parse(okResp.RedirectURL)
	goodCode := uOK.Query().Get("code")

	goodForm := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {regResp.ClientID},
		"code":          {goodCode},
		"redirect_uri":  {dynamicLoopbackURI},
		"code_verifier": {verifier},
		"resource":      {resource},
	}
	tokReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(goodForm.Encode()))
	tokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokRec := httptest.NewRecorder()
	h.ServeHTTP(tokRec, tokReq)
	if tokRec.Code != http.StatusOK {
		t.Fatalf("exchange status = %d: %s", tokRec.Code, tokRec.Body.String())
	}
	var tokFromCode services.OAuthTokenResponse
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokFromCode)

	// Replay the same authorization code -> must revoke tokFromCode!
	replayReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(goodForm.Encode()))
	replayReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	replayRec := httptest.NewRecorder()
	h.ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on code replay, got %d", replayRec.Code)
	}
	if _, _, err := a.oauthService.ValidateAccessToken(tokFromCode.AccessToken, []string{resource}); err == nil {
		t.Fatal("expected code replay to revoke previously issued access token")
	}

	// Issue another grant to test refresh rotation, wrong client_id, 30s grace window (M6), reuse revocation, and /oauth/revoke.
	g2Req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/oauth/authorize", bytes.NewReader(approvePayload))
	g2Req.AddCookie(cookie)
	g2Rec := httptest.NewRecorder()
	h.ServeHTTP(g2Rec, g2Req)
	var g2Resp struct {
		RedirectURL string `json:"redirectUrl"`
	}
	_ = json.Unmarshal(g2Rec.Body.Bytes(), &g2Resp)
	uG2, _ := url.Parse(g2Resp.RedirectURL)
	goodForm.Set("code", uG2.Query().Get("code"))
	t2Req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(goodForm.Encode()))
	t2Req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	t2Rec := httptest.NewRecorder()
	h.ServeHTTP(t2Rec, t2Req)
	var tok1 services.OAuthTokenResponse
	_ = json.Unmarshal(t2Rec.Body.Bytes(), &tok1)

	// Refresh with wrong client_id fails without revoking tok1.
	wrongClientForm := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {"ayc_cli_wrong"},
		"refresh_token": {tok1.RefreshToken},
	}
	wcReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(wrongClientForm.Encode()))
	wcReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	wcRec := httptest.NewRecorder()
	h.ServeHTTP(wcRec, wcReq)
	if wcRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for wrong client_id on refresh, got %d", wcRec.Code)
	}

	// Legitimate refresh rotates tok1 -> tok2.
	refForm := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {regResp.ClientID},
		"refresh_token": {tok1.RefreshToken},
	}
	r1Req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(refForm.Encode()))
	r1Req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r1Rec := httptest.NewRecorder()
	h.ServeHTTP(r1Rec, r1Req)
	if r1Rec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d: %s", r1Rec.Code, r1Rec.Body.String())
	}
	var tok2 services.OAuthTokenResponse
	_ = json.Unmarshal(r1Rec.Body.Bytes(), &tok2)

	// Retry of tok1 within 30s grace window returns 400 WITHOUT revoking tok2 (M6).
	advance(5 * time.Second)
	graceReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(refForm.Encode()))
	graceReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	graceRec := httptest.NewRecorder()
	h.ServeHTTP(graceRec, graceReq)
	if graceRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on grace-window retry, got %d", graceRec.Code)
	}
	if _, _, err := a.oauthService.ValidateAccessToken(tok2.AccessToken, []string{resource}); err != nil {
		t.Fatalf("tok2 must survive a retry within 30s grace window: %v", err)
	}

	// Presenting tok1 AFTER the 30s grace window triggers reuse revocation of tok2!
	advance(45 * time.Second)
	reuseReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(refForm.Encode()))
	reuseReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reuseRec := httptest.NewRecorder()
	h.ServeHTTP(reuseRec, reuseReq)
	if reuseRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on post-grace reuse, got %d", reuseRec.Code)
	}
	if _, _, err := a.oauthService.ValidateAccessToken(tok2.AccessToken, []string{resource}); err == nil {
		t.Fatal("expected tok2 to be revoked on post-grace refresh reuse")
	}

	// RFC 7009 /oauth/revoke revokes an active token family.
	g3Req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/oauth/authorize", bytes.NewReader(approvePayload))
	g3Req.AddCookie(cookie)
	g3Rec := httptest.NewRecorder()
	h.ServeHTTP(g3Rec, g3Req)
	var g3Resp struct {
		RedirectURL string `json:"redirectUrl"`
	}
	_ = json.Unmarshal(g3Rec.Body.Bytes(), &g3Resp)
	uG3, _ := url.Parse(g3Resp.RedirectURL)
	goodForm.Set("code", uG3.Query().Get("code"))
	t3Req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/token", strings.NewReader(goodForm.Encode()))
	t3Req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	t3Rec := httptest.NewRecorder()
	h.ServeHTTP(t3Rec, t3Req)
	var tok3 services.OAuthTokenResponse
	_ = json.Unmarshal(t3Rec.Body.Bytes(), &tok3)

	revForm := url.Values{"token": {tok3.RefreshToken}, "client_id": {regResp.ClientID}}
	revReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/oauth/revoke", strings.NewReader(revForm.Encode()))
	revReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	revRec := httptest.NewRecorder()
	h.ServeHTTP(revRec, revReq)
	if revRec.Code != http.StatusOK {
		t.Fatalf("POST /oauth/revoke status = %d", revRec.Code)
	}
	if _, _, err := a.oauthService.ValidateAccessToken(tok3.AccessToken, []string{resource}); err == nil {
		t.Fatal("expected tok3 to be revoked after /oauth/revoke")
	}

	// Client & dead-token pruning (M2): unused client registered >1h ago is pruned cleanly.
	unusedClient, err := a.oauthService.RegisterClient(services.RegisterClientInput{
		ClientName:   "Abandoned",
		RedirectURIs: []string{"https://claude.ai/cb"},
	})
	if err != nil {
		t.Fatalf("register unused client: %v", err)
	}
	advance(2 * time.Hour)
	nowMs := a.oauthService.Now().UnixMilli()
	if err := a.oauthRepo.PruneStaleClients(nowMs-services.StaleOAuthClientAge.Milliseconds(), nowMs-services.UnauthOAuthClientAge.Milliseconds(), nowMs); err != nil {
		t.Fatalf("PruneStaleClients: %v", err)
	}
	if _, err := a.oauthRepo.FindClient(unusedClient.ClientID); err == nil {
		t.Fatal("expected abandoned unauthenticated client to be pruned after 1h")
	}
}

func TestMCPEndToEndToolsTimezoneLossyBodyAndValidation(t *testing.T) {
	a, _, _ := newFullTestApp(t, "")
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatalf("load America/Chicago: %v", err)
	}
	a.defaultLocation = chicago

	ts := httptest.NewServer(a.routes())
	defer ts.Close()

	user, err := a.authService.CreateUser("mcp@example.com", "MCP User", "correct horse battery staple")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	wf1ID, err := a.workflowService.CreateWorkflow()
	if err != nil {
		t.Fatalf("create workflow 1: %v", err)
	}
	otherWFID, err := a.workflowService.CreateWorkflow()
	if err != nil {
		t.Fatalf("create workflow 2: %v", err)
	}
	otherWF, err := a.workflowService.GetWorkflowDetails(int(otherWFID))
	if err != nil || len(otherWF.Stages) == 0 {
		t.Fatalf("get workflow 2: %v", err)
	}

	// Create a second project to verify cross-project checklist rejection.
	proj2ID, err := a.projectService.CreateProject(int(wf1ID), 0)
	if err != nil {
		t.Fatalf("create project 2: %v", err)
	}
	proj2Checklists, err := a.checklistService.GetChecklistsInProject(int(proj2ID))
	if err != nil || len(proj2Checklists) == 0 {
		t.Fatalf("get project 2 checklists: %v", err)
	}

	pat, err := a.tokenService.CreateToken(user.ID, "SDK Test", nil)
	if err != nil {
		t.Fatalf("create PAT: %v", err)
	}

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   ts.URL + "/mcp",
		HTTPClient: &http.Client{Transport: &bearerTransport{token: pat.Token}},
	}, nil)
	if err != nil {
		t.Fatalf("MCP client connect failed: %v", err)
	}
	defer session.Close()

	// Create a project via MCP.
	projRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "create_project",
		Arguments: map[string]any{"name": "MCP Roadmap"},
	})
	if err != nil || projRes.IsError {
		t.Fatalf("create_project failed: err=%v res=%+v", err, projRes)
	}
	var projOut struct {
		ID int `json:"id"`
	}
	_ = json.Unmarshal([]byte(projRes.Content[0].(*mcp.TextContent).Text), &projOut)

	// Creating a task with another project's checklist must fail cleanly.
	crossCLRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_task",
		Arguments: map[string]any{
			"project_id":   projOut.ID,
			"checklist_id": proj2Checklists[0].ID,
			"name":         "Wrong Checklist",
		},
	})
	if err != nil || !crossCLRes.IsError {
		t.Fatalf("expected error for cross-project checklist, err=%v res=%+v", err, crossCLRes)
	}

	// Invalid type_id returns a friendly message without raw SQLite error.
	badTypeRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_task",
		Arguments: map[string]any{
			"project_id": projOut.ID,
			"name":       "Bad Type",
			"type_id":    99999,
		},
	})
	if err != nil || !badTypeRes.IsError {
		t.Fatalf("expected error for invalid type_id, err=%v res=%+v", err, badTypeRes)
	}
	if strings.Contains(badTypeRes.Content[0].(*mcp.TextContent).Text, "SQLITE") {
		t.Fatalf("leaked raw SQLite error: %s", badTypeRes.Content[0].(*mcp.TextContent).Text)
	}

	// Date-only planned_start in America/Chicago (CDT = UTC-5) stores 2026-06-01T05:00:00Z
	// and renders back as "2026-06-01" with has_start_time=false (H3).
	taskRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "create_task",
		Arguments: map[string]any{
			"project_id":    projOut.ID,
			"name":          "Ship OAuth 2.1",
			"priority":      "High",
			"assignee":      "MCP User",
			"planned_start": "2026-06-01",
			"body_markdown": "# Plan\n- [ ] Write docs\n- [x] Build server",
		},
	})
	if err != nil || taskRes.IsError {
		t.Fatalf("create_task failed: err=%v res=%+v", err, taskRes)
	}
	var taskOut struct {
		ID           int    `json:"id"`
		PlannedStart string `json:"planned_start"`
		HasStartTime bool   `json:"has_start_time"`
	}
	_ = json.Unmarshal([]byte(taskRes.Content[0].(*mcp.TextContent).Text), &taskOut)
	if taskOut.PlannedStart != "2026-06-01" || taskOut.HasStartTime {
		t.Fatalf("unexpected date-only task summary: %+v", taskOut)
	}
	stored, err := a.taskService.GetTask(taskOut.ID)
	if err != nil || stored.TimePlannedStart == nil {
		t.Fatalf("load stored task: %v", err)
	}
	if got := stored.TimePlannedStart.UTC().Format(time.RFC3339); got != "2026-06-01T05:00:00Z" {
		t.Fatalf("stored UTC planned start = %q, want 2026-06-01T05:00:00Z (Chicago midnight)", got)
	}

	// list_tasks accepts YYYY-MM-DD bounds (L7) and finds our task.
	listRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "list_tasks",
		Arguments: map[string]any{
			"project_id":   projOut.ID,
			"planned_from": "2026-06-01",
			"planned_to":   "2026-06-01",
		},
	})
	if err != nil || listRes.IsError {
		t.Fatalf("list_tasks with YYYY-MM-DD failed: err=%v res=%+v", err, listRes)
	}
	if !strings.Contains(listRes.Content[0].(*mcp.TextContent).Text, "Ship OAuth 2.1") {
		t.Fatalf("expected task in YYYY-MM-DD filtered list: %s", listRes.Content[0].(*mcp.TextContent).Text)
	}

	// Inject a rich Plate body (table) and verify get_task sets body_lossy=true
	// and append_body_markdown preserves the table (M5).
	richBody := `[{"type":"table","children":[{"type":"tr","children":[{"type":"td","children":[{"type":"p","children":[{"text":"KeepTable"}]}]}]}]}]`
	if _, err := a.taskService.UpdateTaskBody(taskOut.ID, richBody); err != nil {
		t.Fatalf("seed rich body: %v", err)
	}
	getRichRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_task",
		Arguments: map[string]any{"task_id": taskOut.ID},
	})
	if err != nil || getRichRes.IsError {
		t.Fatalf("get_task rich failed: err=%v res=%+v", err, getRichRes)
	}
	var getRichOut struct {
		BodyLossy bool `json:"body_lossy"`
	}
	_ = json.Unmarshal([]byte(getRichRes.Content[0].(*mcp.TextContent).Text), &getRichOut)
	if !getRichOut.BodyLossy {
		t.Fatal("expected body_lossy=true for table body")
	}

	appendRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_task",
		Arguments: map[string]any{
			"task_id":              taskOut.ID,
			"priority":             "Urgent",
			"append_body_markdown": "Appended note",
		},
	})
	if err != nil || appendRes.IsError {
		t.Fatalf("update_task append failed: err=%v res=%+v", err, appendRes)
	}
	afterAppend, _ := a.taskService.GetTask(taskOut.ID)
	if !strings.Contains(afterAppend.Body, `"type":"table"`) || !strings.Contains(afterAppend.Body, "Appended note") {
		t.Fatalf("append_body_markdown failed to preserve table or append text: %s", afterAppend.Body)
	}

	// Cross-workflow stage rejected cleanly.
	badStageRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "update_task",
		Arguments: map[string]any{
			"task_id":  taskOut.ID,
			"stage_id": otherWF.Stages[0].ID,
		},
	})
	if err != nil || !badStageRes.IsError {
		t.Fatalf("expected error on cross-workflow stage, err=%v res=%+v", err, badStageRes)
	}

	// OAuth 2.1 access token works against /mcp end-to-end.
	oauthClient, err := a.oauthService.RegisterClient(services.RegisterClientInput{
		ClientName:   "OAuth SDK Client",
		RedirectURIs: []string{"http://127.0.0.1:9999/cb"},
	})
	if err != nil {
		t.Fatalf("register oauth client: %v", err)
	}
	verifier, challenge := pkcePair("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
	validated, err := a.oauthService.ValidateAuthorizeRequest(services.AuthorizeRequest{
		ClientID:            oauthClient.ClientID,
		RedirectURI:         "http://127.0.0.1:9999/cb",
		ResponseType:        "code",
		CodeChallenge:       challenge,
		CodeChallengeMethod: "S256",
		Resource:            ts.URL + "/mcp",
	}, []string{ts.URL + "/mcp", ts.URL})
	if err != nil {
		t.Fatalf("validate authorize: %v", err)
	}
	code, err := a.oauthService.CreateAuthorizationCode(user.ID, validated)
	if err != nil {
		t.Fatalf("create auth code: %v", err)
	}
	tokResp, err := a.oauthService.ExchangeAuthorizationCode(services.TokenExchangeRequest{
		ClientID:     oauthClient.ClientID,
		Code:         code,
		RedirectURI:  "http://127.0.0.1:9999/cb",
		CodeVerifier: verifier,
		Resource:     ts.URL + "/mcp",
	}, []string{ts.URL + "/mcp", ts.URL})
	if err != nil {
		t.Fatalf("exchange code: %v", err)
	}

	oauthSession, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   ts.URL + "/mcp",
		HTTPClient: &http.Client{Transport: &bearerTransport{token: tokResp.AccessToken}},
	}, nil)
	if err != nil {
		t.Fatalf("OAuth MCP client connect failed: %v", err)
	}
	defer oauthSession.Close()

	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"list_projects", map[string]any{}},
		{"get_project", map[string]any{"project_id": projOut.ID}},
		{"list_workflows", map[string]any{}},
		{"list_task_types", map[string]any{}},
		{"list_assignees", map[string]any{}},
		{"create_checklist", map[string]any{"project_id": projOut.ID, "name": "Release"}},
		{"list_relationship_types", map[string]any{}},
	} {
		res, err := oauthSession.CallTool(ctx, &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err != nil || res.IsError {
			t.Fatalf("tool %s failed: err=%v res=%+v", tc.name, err, res)
		}
	}

	// Delete task.
	delRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "delete_task",
		Arguments: map[string]any{"task_id": taskOut.ID},
	})
	if err != nil || delRes.IsError {
		t.Fatalf("delete_task failed: err=%v res=%+v", err, delRes)
	}
}
