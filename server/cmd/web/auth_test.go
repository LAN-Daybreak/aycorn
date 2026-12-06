package main

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	_ "modernc.org/sqlite"
)

func newTestApp(t *testing.T, nowFn func() time.Time) (*app, *sql.DB, http.Handler) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "web-test.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.Up(db, "sql"); err != nil {
		t.Fatalf("goose up: %v", err)
	}

	authRepo := &repos.AuthRepo{DB: db}
	projectRepo := &repos.ProjectRepo{DB: db}
	checklistRepo := &repos.ChecklistRepo{DB: db}
	taskRepo := &repos.TaskRepo{DB: db}
	workflowRepo := &repos.WorkflowRepo{DB: db}
	stageRepo := &repos.StageRepo{DB: db}
	taskTypeRepo := &repos.TaskTypeRepo{DB: db}
	taskTypeCategoryRepo := &repos.TaskTypeCategoryRepo{DB: db}
	taskRelationshipRepo := &repos.TaskRelationshipRepo{DB: db}
	projectFolderRepo := &repos.ProjectFolderRepo{DB: db}

	authService := services.NewAuthService(authRepo)
	authService.FailureDelay = func() {}
	if nowFn != nil {
		authService.Now = nowFn
	}

	a := &app{
		authRepo:             authRepo,
		projectRepo:          projectRepo,
		checklistRepo:        checklistRepo,
		workflowRepo:         workflowRepo,
		stageRepo:            stageRepo,
		taskTypeRepo:         taskTypeRepo,
		taskTypeCategoryRepo: taskTypeCategoryRepo,
		taskRelationshipRepo: taskRelationshipRepo,
		projectFolderRepo:    projectFolderRepo,

		authService: authService,
		projectService: &services.ProjectService{
			ProjectRepo:   projectRepo,
			TaskRepo:      taskRepo,
			ChecklistRepo: checklistRepo,
			WorkflowRepo:  workflowRepo,
			StageRepo:     stageRepo,
			FolderRepo:    projectFolderRepo,
		},
		projectFolderService:    &services.ProjectFolderService{FolderRepo: projectFolderRepo},
		checklistService:        &services.ChecklistService{ChecklistRepo: checklistRepo, TaskRepo: taskRepo},
		taskService:             &services.TaskService{TaskRepo: taskRepo, TaskTypeRepo: taskTypeRepo, StageRepo: stageRepo, AuthRepo: authRepo},
		workflowService:         &services.WorkflowService{WorkflowRepo: workflowRepo, ProjectRepo: projectRepo, StageRepo: stageRepo},
		stageService:            &services.StageService{StageRepo: stageRepo},
		taskTypeService:         &services.TaskTypeService{TaskTypeRepo: taskTypeRepo, CategoryRepo: taskTypeCategoryRepo},
		taskTypeCategoryService: &services.TaskTypeCategoryService{CategoryRepo: taskTypeCategoryRepo},
		taskRelationshipService: &services.TaskRelationshipService{TaskRelationshipRepo: taskRelationshipRepo},
	}

	return a, db, a.routes()
}

func findCookie(res *http.Response, name string) *http.Cookie {
	for _, c := range res.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestProtectedRoutesRequireSession(t *testing.T) {
	_, _, handler := newTestApp(t, nil)

	for _, path := range []string{"/api/auth/me", "/api/project", "/api/workflow", "/api/tasks", "/api/assignees"} {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s unauthenticated: got %d, want 401", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("GET %s unauthenticated: expected JSON content-type, got %q", path, ct)
		}
		var errBody authErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
			t.Errorf("GET %s unauthenticated: invalid JSON body %q: %v", path, rec.Body.String(), err)
		}
		if errBody.Error != "unauthorized" {
			t.Errorf("GET %s unauthenticated: got error=%q, want unauthorized", path, errBody.Error)
		}
	}

	// Non-API root path must never be blocked by auth middleware.
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8000/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code == http.StatusUnauthorized {
		t.Fatalf("GET / must be served unauthenticated, got 401")
	}
}

func TestLoginMeProtectedRouteAndLogoutFlow(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	a, db, handler := newTestApp(t, func() time.Time { return now })

	email := "alice@example.invalid"
	password := "red barn on maple road"
	if _, err := a.authService.CreateUser(email, "Alice", password); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// Wrong password and unknown email produce identical 401 response.
	for _, creds := range []map[string]string{
		{"email": email, "password": "wrong password phrase"},
		{"email": "unknown@example.invalid", "password": "wrong password phrase"},
	} {
		raw, _ := json.Marshal(creds)
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(raw))
		req.RemoteAddr = "203.0.113.10:40000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("login %v: got %d, want 401", creds["email"], rec.Code)
		}
		var body authErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode error body: %v", err)
		}
		if body.Message != "Wrong email or password." {
			t.Fatalf("unexpected error message %q", body.Message)
		}
		if findCookie(rec.Result(), sessionCookieName) != nil {
			t.Fatal("failed login must not set session cookie")
		}
	}

	// Valid login over plain HTTP -> Secure=false.
	raw, _ := json.Marshal(map[string]string{"email": "ALICE@example.invalid", "password": password})
	loginReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(raw))
	loginReq.RemoteAddr = "203.0.113.11:40001"
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)

	if loginRec.Code != http.StatusOK {
		t.Fatalf("valid login: got %d (%s), want 200", loginRec.Code, loginRec.Body.String())
	}
	if strings.Contains(loginRec.Body.String(), "scrypt$") {
		t.Fatal("login response leaked password hash")
	}

	var loginBody struct {
		User struct {
			ID    int    `json:"id"`
			Email string `json:"email"`
			Name  string `json:"name"`
		} `json:"user"`
	}
	if err := json.Unmarshal(loginRec.Body.Bytes(), &loginBody); err != nil {
		t.Fatalf("decode login body: %v", err)
	}
	if loginBody.User.Email != email || loginBody.User.Name != "Alice" {
		t.Fatalf("unexpected user payload: %+v", loginBody.User)
	}

	cookie := findCookie(loginRec.Result(), sessionCookieName)
	if cookie == nil {
		t.Fatal("expected session cookie on successful login")
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Secure {
		t.Fatalf("unexpected HTTP cookie attributes: %+v", cookie)
	}
	wantMaxAge := int(services.SessionAbsoluteDuration / time.Second)
	if cookie.MaxAge != wantMaxAge {
		t.Fatalf("expected login cookie MaxAge=%d (90d), got %d", wantMaxAge, cookie.MaxAge)
	}

	// Valid login over HTTPS sets __Host-aycorn_session with Secure=true and
	// expires any legacy aycorn_session cookie.
	httpsReq := httptest.NewRequest(http.MethodPost, "https://aycorn.example/api/auth/login", bytes.NewReader(raw))
	httpsReq.TLS = &tls.ConnectionState{}
	httpsReq.RemoteAddr = "203.0.113.12:40002"
	httpsRec := httptest.NewRecorder()
	handler.ServeHTTP(httpsRec, httpsReq)
	httpsCookie := findCookie(httpsRec.Result(), secureSessionCookieName)
	if httpsCookie == nil || !httpsCookie.Secure || !httpsCookie.HttpOnly || httpsCookie.Path != "/" || httpsCookie.Domain != "" {
		t.Fatalf("expected __Host-aycorn_session Secure=true cookie on HTTPS request, got %+v", httpsCookie)
	}
	legacyCookie := findCookie(httpsRec.Result(), sessionCookieName)
	if legacyCookie == nil || legacyCookie.MaxAge >= 0 {
		t.Fatalf("expected HTTPS login to expire legacy aycorn_session cookie, got %+v", legacyCookie)
	}

	// GET /api/auth/me with valid cookie -> 200 {user}.
	meReq := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/auth/me", nil)
	meReq.AddCookie(cookie)
	meRec := httptest.NewRecorder()
	handler.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /api/auth/me: got %d (%s), want 200", meRec.Code, meRec.Body.String())
	}

	// After advancing past SessionTouchInterval, an ordinary request slides
	// expiry in SQLite without reissuing a Set-Cookie header.
	now = now.Add(15 * time.Minute)
	projReq := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/project", nil)
	projReq.AddCookie(cookie)
	projRec := httptest.NewRecorder()
	handler.ServeHTTP(projRec, projReq)
	if projRec.Code != http.StatusOK {
		t.Fatalf("GET /api/project authenticated: got %d (%s), want 200", projRec.Code, projRec.Body.String())
	}
	if findCookie(projRec.Result(), sessionCookieName) != nil {
		t.Fatal("ordinary authenticated request must not reissue session cookie on sliding refresh")
	}
	var lastSeenMs, expiresMs int64
	if err := db.QueryRow("SELECT last_seen_at, expires_at FROM session WHERE token_hash = ?", services.HashToken(cookie.Value)).Scan(&lastSeenMs, &expiresMs); err != nil {
		t.Fatalf("query touched session: %v", err)
	}
	if lastSeenMs != now.UnixMilli() || expiresMs != now.UnixMilli()+services.SessionIdleDuration.Milliseconds() {
		t.Fatalf("expected DB session touch to slide last_seen_at/expires_at, got last_seen=%d expires=%d", lastSeenMs, expiresMs)
	}

	// POST /api/auth/logout deletes session and clears cookie.
	logoutReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/logout", nil)
	logoutReq.AddCookie(cookie)
	logoutRec := httptest.NewRecorder()
	handler.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("POST /api/auth/logout: got %d, want 200", logoutRec.Code)
	}
	cleared := findCookie(logoutRec.Result(), sessionCookieName)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("expected clearing cookie (MaxAge < 0), got %+v", cleared)
	}

	var remaining int
	if err := db.QueryRow("SELECT COUNT(*) FROM session WHERE token_hash = ?", services.HashToken(cookie.Value)).Scan(&remaining); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected logged-out session deleted from DB, found %d", remaining)
	}

	// Reusing logged-out cookie returns 401.
	meAfterReq := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/auth/me", nil)
	meAfterReq.AddCookie(cookie)
	meAfterRec := httptest.NewRecorder()
	handler.ServeHTTP(meAfterRec, meAfterReq)
	if meAfterRec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/auth/me after logout: got %d, want 401", meAfterRec.Code)
	}
}

func TestLoginHandler429WithRetryAfterWhenLocked(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	a, _, handler := newTestApp(t, func() time.Time { return now })

	email := "locked@example.invalid"
	if _, err := a.authService.CreateUser(email, "Locked", "red barn on maple road"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	badBody, _ := json.Marshal(map[string]string{"email": email, "password": "wrong password phrase"})
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(badBody))
		req.RemoteAddr = "198.51.100." + string(rune('1'+i)) + ":50000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: got %d, want 401", i+1, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(badBody))
	req.RemoteAddr = "198.51.100.99:50000"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("locked attempt: got %d (%s), want 429", rec.Code, rec.Body.String())
	}
	if ra := rec.Header().Get("Retry-After"); ra == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}
}

func TestCSRFOriginCheck(t *testing.T) {
	a, _, handler := newTestApp(t, nil)

	email := "csrf@example.invalid"
	password := "green tractor by the creek"
	if _, err := a.authService.CreateUser(email, "CSRF", password); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	_, token, _, err := a.authService.Login("203.0.113.5", email, password)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	cookie := &http.Cookie{Name: sessionCookieName, Value: token}

	// Mismatched Origin (host, port, scheme, or malformed) on mutating /api/* request -> 403.
	for _, badOrigin := range []string{"https://evil.example", "http://localhost:9999", "https://localhost:8000", "null", "javascript://localhost:8000"} {
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/project-folder", nil)
		req.Host = "localhost:8000"
		req.Header.Set("Origin", badOrigin)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("POST with Origin=%q: got %d, want 403", badOrigin, rec.Code)
		}
	}

	// HTTPS request with http:// Origin for the same host -> 403 (scheme mismatch).
	tlsMismatch := httptest.NewRequest(http.MethodPost, "https://aycorn.example/api/project-folder", nil)
	tlsMismatch.Host = "aycorn.example"
	tlsMismatch.TLS = &tls.ConnectionState{}
	tlsMismatch.Header.Set("Origin", "http://aycorn.example")
	tlsMismatch.AddCookie(cookie)
	tlsMismatchRec := httptest.NewRecorder()
	handler.ServeHTTP(tlsMismatchRec, tlsMismatch)
	if tlsMismatchRec.Code != http.StatusForbidden {
		t.Fatalf("HTTPS POST with http Origin: got %d, want 403", tlsMismatchRec.Code)
	}

	// Proxied HTTPS (X-Forwarded-Proto: https from a trusted proxy) with http:// Origin -> 403, with https:// -> 200.
	trusted, err := parseTrustedProxies("127.0.0.1/32")
	if err != nil {
		t.Fatalf("parseTrustedProxies: %v", err)
	}
	a.trustedProxies = trusted

	xfpMismatch := httptest.NewRequest(http.MethodPost, "http://aycorn.example/api/project-folder", nil)
	xfpMismatch.Host = "aycorn.example"
	xfpMismatch.RemoteAddr = "127.0.0.1:40000"
	xfpMismatch.Header.Set("X-Forwarded-Proto", "https")
	xfpMismatch.Header.Set("Origin", "http://aycorn.example")
	xfpMismatch.AddCookie(cookie)
	xfpMismatchRec := httptest.NewRecorder()
	handler.ServeHTTP(xfpMismatchRec, xfpMismatch)
	if xfpMismatchRec.Code != http.StatusForbidden {
		t.Fatalf("X-Forwarded-Proto https POST with http Origin: got %d, want 403", xfpMismatchRec.Code)
	}

	xfpMatch := httptest.NewRequest(http.MethodPost, "http://aycorn.example/api/project-folder", nil)
	xfpMatch.Host = "aycorn.example:443"
	xfpMatch.RemoteAddr = "127.0.0.1:40001"
	xfpMatch.Header.Set("X-Forwarded-Proto", "https")
	xfpMatch.Header.Set("Origin", "https://aycorn.example")
	xfpMatch.AddCookie(&http.Cookie{Name: secureSessionCookieName, Value: token})
	xfpMatchRec := httptest.NewRecorder()
	handler.ServeHTTP(xfpMatchRec, xfpMatch)
	if xfpMatchRec.Code != http.StatusOK {
		t.Fatalf("X-Forwarded-Proto https POST with matching https Origin: got %d (%s), want 200", xfpMatchRec.Code, xfpMatchRec.Body.String())
	}
	a.trustedProxies = nil

	// Matching Origin -> allowed.
	req := httptest.NewRequest(http.MethodPost, "http://localhost:5173/api/project-folder", nil)
	req.Host = "localhost:5173"
	req.Header.Set("Origin", "http://localhost:5173")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST with matching Origin: got %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// Absent Origin -> allowed.
	reqNoOrigin := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/project-folder", nil)
	reqNoOrigin.Host = "localhost:8000"
	reqNoOrigin.AddCookie(cookie)
	recNoOrigin := httptest.NewRecorder()
	handler.ServeHTTP(recNoOrigin, reqNoOrigin)
	if recNoOrigin.Code != http.StatusOK {
		t.Fatalf("POST without Origin: got %d (%s), want 200", recNoOrigin.Code, recNoOrigin.Body.String())
	}

	// Mismatched Origin on POST /api/auth/login is also rejected with 403.
	raw, _ := json.Marshal(map[string]string{"email": email, "password": password})
	loginCSRF := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(raw))
	loginCSRF.Host = "localhost:8000"
	loginCSRF.Header.Set("Origin", "https://evil.example")
	loginCSRFRec := httptest.NewRecorder()
	handler.ServeHTTP(loginCSRFRec, loginCSRF)
	if loginCSRFRec.Code != http.StatusForbidden {
		t.Fatalf("login CSRF with bad Origin: got %d, want 403", loginCSRFRec.Code)
	}
}

func TestAddUserCLI(t *testing.T) {
	// Rejects flags/arguments so passwords can never be passed on the command line.
	if err := runAddUser([]string{"--password", "never-allowed"}); err == nil {
		t.Fatal("expected runAddUser to reject CLI arguments")
	}

	a, _, _ := newTestApp(t, nil)

	// Happy path.
	var out bytes.Buffer
	in := bufio.NewReader(strings.NewReader("cli@example.invalid\nCLI User\n"))
	secrets := []string{"red barn on maple road", "red barn on maple road"}
	idx := 0
	readSecret := func(prompt string) (string, error) {
		out.WriteString(prompt)
		s := secrets[idx]
		idx++
		return s, nil
	}
	if err := runAddUserInteractive(in, &out, readSecret, a.authService); err != nil {
		t.Fatalf("runAddUserInteractive happy path: %v", err)
	}
	if strings.Contains(out.String(), "red barn") {
		t.Fatal("CLI output must never echo the password")
	}

	// Duplicate email rejected.
	inDup := bufio.NewReader(strings.NewReader("CLI@example.invalid\n"))
	if err := runAddUserInteractive(inDup, &bytes.Buffer{}, readSecret, a.authService); err == nil {
		t.Fatal("expected duplicate email error")
	}

	// Full email (and full email with trailing digits/symbols) rejected during add-user validation.
	for _, badPw := range []string{"fresh@example.invalid", "fresh@example.invalid2026!"} {
		inEmailPw := bufio.NewReader(strings.NewReader("fresh@example.invalid\nFresh User\n"))
		err := runAddUserInteractive(inEmailPw, &bytes.Buffer{}, func(string) (string, error) {
			return badPw, nil
		}, a.authService)
		if err == nil {
			t.Fatalf("expected add-user to reject password %q", badPw)
		}
		if err.Error() != "Don't build the password from the name or email." {
			t.Fatalf("add-user password %q: got error %q, want sentence-case policy message", badPw, err.Error())
		}
	}

	// Mismatched confirmation rejected.
	inMismatch := bufio.NewReader(strings.NewReader("other@example.invalid\nOther\n"))
	mismatchSecrets := []string{"green tractor by the creek", "different passphrase here"}
	mIdx := 0
	if err := runAddUserInteractive(inMismatch, &bytes.Buffer{}, func(string) (string, error) {
		s := mismatchSecrets[mIdx]
		mIdx++
		return s, nil
	}, a.authService); err == nil {
		t.Fatal("expected password mismatch error")
	}
}

func TestChangePasswordEndpoint(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	a, _, handler := newTestApp(t, func() time.Time { return now })

	email := "alice@example.invalid"
	oldPw := "red barn on maple road"
	newPw := "green tractor by the creek"
	if _, err := a.authService.CreateUser(email, "Alice", oldPw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	login := func(ip, password string) (*http.Cookie, int) {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"email": email, "password": password})
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(raw))
		req.RemoteAddr = ip + ":40000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return findCookie(rec.Result(), sessionCookieName), rec.Code
	}

	changePw := func(cookie *http.Cookie, ip, current, next string) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(map[string]string{"current": current, "next": next})
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/password", bytes.NewReader(raw))
		req.Host = "localhost:8000"
		req.Header.Set("Origin", "http://localhost:8000")
		req.RemoteAddr = ip + ":41000"
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	checkMe := func(cookie *http.Cookie) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/auth/me", nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}

	// Unauthenticated request -> 401.
	if rec := changePw(nil, "198.51.100.1", oldPw, newPw); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated change password: got %d, want 401", rec.Code)
	}

	// Sign in on two separate browsers.
	cookie1, status := login("198.51.100.1", oldPw)
	if status != http.StatusOK || cookie1 == nil {
		t.Fatalf("login browser 1: status=%d cookie=%v", status, cookie1)
	}
	cookie2, status := login("198.51.100.2", oldPw)
	if status != http.StatusOK || cookie2 == nil {
		t.Fatalf("login browser 2: status=%d cookie=%v", status, cookie2)
	}

	// Mismatched Origin -> 403 CSRF rejection.
	badOriginRaw, _ := json.Marshal(map[string]string{"current": oldPw, "next": newPw})
	csrfReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/password", bytes.NewReader(badOriginRaw))
	csrfReq.Host = "localhost:8000"
	csrfReq.Header.Set("Origin", "https://evil.example")
	csrfReq.AddCookie(cookie1)
	csrfRec := httptest.NewRecorder()
	handler.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("CSRF check on /api/auth/password: got %d, want 403", csrfRec.Code)
	}

	// Policy violations (email local, full email, full email with trailing digits/symbols) -> 400 with sentence-case policy message.
	for _, badNext := range []string{"alice123456", email, email + "2026!"} {
		policyRec := changePw(cookie1, "198.51.100.1", oldPw, badNext)
		if policyRec.Code != http.StatusBadRequest {
			t.Fatalf("policy violation %q: got %d (%s), want 400", badNext, policyRec.Code, policyRec.Body.String())
		}
		var policyErr authErrorResponse
		if err := json.Unmarshal(policyRec.Body.Bytes(), &policyErr); err != nil || policyErr.Message != "Don't build the password from the name or email." {
			t.Fatalf("policy violation %q: expected sentence-case policy message, got %+v (err=%v)", badNext, policyErr, err)
		}
	}

	// Same as current -> 400.
	sameRec := changePw(cookie1, "198.51.100.1", oldPw, oldPw)
	if sameRec.Code != http.StatusBadRequest {
		t.Fatalf("same-as-current: got %d (%s), want 400", sameRec.Code, sameRec.Body.String())
	}

	// Advance 15m past SessionTouchInterval; withAuth slides expiry in SQLite only,
	// so only the newly rotated cookie is emitted on Set-Cookie.
	now = now.Add(15 * time.Minute)

	// Success -> 200 {ok:true}, rotates requesting browser cookie, invalidates both old cookies.
	okRec := changePw(cookie1, "198.51.100.1", oldPw, newPw)
	if okRec.Code != http.StatusOK {
		t.Fatalf("change password success: got %d (%s), want 200", okRec.Code, okRec.Body.String())
	}
	var okBody map[string]bool
	if err := json.Unmarshal(okRec.Body.Bytes(), &okBody); err != nil || !okBody["ok"] {
		t.Fatalf("expected {ok:true}, got %s", okRec.Body.String())
	}

	// Ensure only one session Set-Cookie header is sent, its value is rotated,
	// and its Max-Age matches the 90-day absolute limit.
	var sessionCookies []*http.Cookie
	for _, c := range okRec.Result().Cookies() {
		if c.Name == sessionCookieName {
			sessionCookies = append(sessionCookies, c)
		}
	}
	if len(sessionCookies) != 1 {
		t.Fatalf("expected exactly 1 session Set-Cookie header, got %d", len(sessionCookies))
	}
	newCookie := sessionCookies[0]
	if newCookie.Value == "" || newCookie.Value == cookie1.Value || newCookie.Value == cookie2.Value {
		t.Fatalf("expected rotated session cookie distinct from old tokens")
	}
	wantMaxAge := int(services.SessionAbsoluteDuration / time.Second)
	if newCookie.MaxAge != wantMaxAge {
		t.Fatalf("expected rotated cookie MaxAge=%d (90d), got %d", wantMaxAge, newCookie.MaxAge)
	}

	// Other browser's old session is invalid -> 401.
	if code := checkMe(cookie2); code != http.StatusUnauthorized {
		t.Fatalf("second session after password change: got %d, want 401", code)
	}
	// Requesting browser's old cookie no longer works -> 401.
	if code := checkMe(cookie1); code != http.StatusUnauthorized {
		t.Fatalf("old requesting cookie after password change: got %d, want 401", code)
	}
	// New cookie works on /api/auth/me -> 200.
	if code := checkMe(newCookie); code != http.StatusOK {
		t.Fatalf("rotated cookie on /api/auth/me: got %d, want 200", code)
	}

	// Old password no longer logs in; new password logs in.
	if _, code := login("198.51.100.3", oldPw); code != http.StatusUnauthorized {
		t.Fatalf("login with old password: got %d, want 401", code)
	}
	if _, code := login("198.51.100.3", newPw); code != http.StatusOK {
		t.Fatalf("login with new password: got %d, want 200", code)
	}
}

func TestChangePasswordWrongCurrentAndLockoutHTTP(t *testing.T) {
	now := time.Date(2026, 6, 2, 12, 0, 0, 0, time.UTC)
	a, _, handler := newTestApp(t, func() time.Time { return now })

	email := "lockpw@example.invalid"
	pw := "red barn on maple road"
	if _, err := a.authService.CreateUser(email, "LockPW", pw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	_, token, _, err := a.authService.Login("198.51.100.1", email, pw)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	cookie := &http.Cookie{Name: sessionCookieName, Value: token}

	// 5 wrong current passwords -> 400 each and increment account failure counter.
	for i := 0; i < 5; i++ {
		raw, _ := json.Marshal(map[string]string{
			"current": "wrong current password",
			"next":    "silver cedar along quiet hill",
		})
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/password", bytes.NewReader(raw))
		req.RemoteAddr = "198.51.100." + string(rune('2'+i)) + ":42000"
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("wrong current attempt %d: got %d (%s), want 400", i+1, rec.Code, rec.Body.String())
		}
		var errBody authErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody.Message == "" {
			t.Fatalf("wrong current attempt %d: expected error message, got %s", i+1, rec.Body.String())
		}
	}

	// 6th attempt hits the 5-in-15m account lock -> 429 + Retry-After.
	raw, _ := json.Marshal(map[string]string{
		"current": pw,
		"next":    "silver cedar along quiet hill",
	})
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/password", bytes.NewReader(raw))
	req.RemoteAddr = "198.51.100.99:42000"
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("locked change password: got %d (%s), want 429", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}
}
