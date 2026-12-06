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
		authRepo:                authRepo,
		projectRepo:             projectRepo,
		checklistRepo:           checklistRepo,
		workflowRepo:            workflowRepo,
		stageRepo:               stageRepo,
		taskTypeRepo:            taskTypeRepo,
		taskTypeCategoryRepo:    taskTypeCategoryRepo,
		taskRelationshipRepo:    taskRelationshipRepo,
		projectFolderRepo:       projectFolderRepo,
		authService:             authService,
		projectService:          &services.ProjectService{ProjectRepo: projectRepo, TaskRepo: taskRepo, ChecklistRepo: checklistRepo, WorkflowRepo: workflowRepo, StageRepo: stageRepo, FolderRepo: projectFolderRepo},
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

func seedAccountLock(t *testing.T, db *sql.DB, email string, at time.Time) {
	t.Helper()
	for i := 0; i < 5; i++ {
		if _, err := db.Exec(
			`INSERT INTO login_attempt (at, ip, account, success, reason) VALUES (?, ?, ?, 0, 'bad_credentials')`,
			at.UnixMilli(), "198.51.100.1", email,
		); err != nil {
			t.Fatalf("seed login_attempt: %v", err)
		}
	}
}

func TestCSRFOriginCheck(t *testing.T) {
	handler := withCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name   string
		method string
		path   string
		host   string
		origin string
		tls    bool
		xfp    string
		want   int
	}{
		{"evil host", http.MethodPost, "/api/project-folder", "localhost:8000", "https://evil.example", false, "", http.StatusForbidden},
		{"wrong port", http.MethodPost, "/api/project-folder", "localhost:8000", "http://localhost:9999", false, "", http.StatusForbidden},
		{"scheme mismatch http->https", http.MethodPost, "/api/project-folder", "localhost:8000", "https://localhost:8000", false, "", http.StatusForbidden},
		{"null origin", http.MethodPost, "/api/project-folder", "localhost:8000", "null", false, "", http.StatusForbidden},
		{"malformed scheme", http.MethodPost, "/api/project-folder", "localhost:8000", "javascript://localhost:8000", false, "", http.StatusForbidden},
		{"TLS with http origin", http.MethodPost, "/api/project-folder", "aycorn.example", "http://aycorn.example", true, "", http.StatusForbidden},
		{"proxied HTTPS with http origin", http.MethodPost, "/api/project-folder", "aycorn.example", "http://aycorn.example", false, "https", http.StatusForbidden},
		{"proxied HTTPS with :443 match", http.MethodPost, "/api/project-folder", "aycorn.example:443", "https://aycorn.example", false, "https", http.StatusOK},
		{"matching origin", http.MethodPost, "/api/project-folder", "localhost:5173", "http://localhost:5173", false, "", http.StatusOK},
		{"absent origin allowed", http.MethodPost, "/api/project-folder", "localhost:8000", "", false, "", http.StatusOK},
		{"GET ignores origin", http.MethodGet, "/api/project", "localhost:8000", "https://evil.example", false, "", http.StatusOK},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path, nil)
		req.Host = tc.host
		if tc.tls {
			req.TLS = &tls.ConnectionState{}
		}
		if tc.xfp != "" {
			req.Header.Set("X-Forwarded-Proto", tc.xfp)
		}
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}

func TestAuthMiddlewareAndLoginFlow(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	a, db, handler := newTestApp(t, func() time.Time { return now })

	// Protected API paths require session (401 JSON); SPA root does not.
	for _, ep := range []struct{ method, path string }{
		{http.MethodGet, "/api/auth/me"},
		{http.MethodPost, "/api/auth/password"},
		{http.MethodGet, "/api/project"},
		{http.MethodGet, "/api/workflow"},
		{http.MethodGet, "/api/tasks"},
		{http.MethodGet, "/api/assignees"},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(ep.method, "http://localhost:8000"+ep.path, nil))
		var errBody authErrorResponse
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") ||
			json.Unmarshal(rec.Body.Bytes(), &errBody) != nil || errBody.Error != "unauthorized" {
			t.Fatalf("unauthenticated %s %s: code=%d body=%q", ep.method, ep.path, rec.Code, rec.Body.String())
		}
	}
	rootRec := httptest.NewRecorder()
	handler.ServeHTTP(rootRec, httptest.NewRequest(http.MethodGet, "http://localhost:8000/", nil))
	if rootRec.Code == http.StatusUnauthorized {
		t.Fatal("GET / must be served unauthenticated")
	}

	email := "alice@example.invalid"
	password := "red barn on maple road"
	if _, err := a.authService.CreateUser(email, "Alice", password); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// Wrong password and unknown email produce identical 401 responses with no cookie.
	for _, creds := range []map[string]string{
		{"email": email, "password": "wrong password phrase"},
		{"email": "unknown@example.invalid", "password": "wrong password phrase"},
	} {
		raw, _ := json.Marshal(creds)
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(raw))
		req.RemoteAddr = "203.0.113.10:40000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var body authErrorResponse
		if rec.Code != http.StatusUnauthorized || json.Unmarshal(rec.Body.Bytes(), &body) != nil ||
			body.Message != "Wrong email or password." || findCookie(rec.Result(), sessionCookieName) != nil {
			t.Fatalf("bad login %s: code=%d body=%q", creds["email"], rec.Code, rec.Body.String())
		}
	}

	// Valid HTTP login: 200, no hash leak, expected cookie attributes.
	raw, _ := json.Marshal(map[string]string{"email": "ALICE@example.invalid", "password": password})
	loginReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(raw))
	loginReq.RemoteAddr = "203.0.113.11:40001"
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK || strings.Contains(loginRec.Body.String(), "scrypt$") {
		t.Fatalf("valid login: code=%d body=%q", loginRec.Code, loginRec.Body.String())
	}
	cookie := findCookie(loginRec.Result(), sessionCookieName)
	wantMaxAge := int(services.SessionAbsoluteDuration / time.Second)
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Secure || cookie.MaxAge != wantMaxAge {
		t.Fatalf("unexpected HTTP cookie: %+v", cookie)
	}

	// Valid HTTPS login sets Secure=true.
	httpsReq := httptest.NewRequest(http.MethodPost, "https://aycorn.example/api/auth/login", bytes.NewReader(raw))
	httpsReq.TLS = &tls.ConnectionState{}
	httpsReq.RemoteAddr = "203.0.113.12:40002"
	httpsRec := httptest.NewRecorder()
	handler.ServeHTTP(httpsRec, httpsReq)
	if hc := findCookie(httpsRec.Result(), sessionCookieName); hc == nil || !hc.Secure {
		t.Fatalf("expected Secure=true cookie on HTTPS, got %+v", hc)
	}

	// Authenticated /api/auth/me and /api/project succeed; sliding touch does not reissue cookie.
	now = now.Add(15 * time.Minute)
	for _, path := range []string{"/api/auth/me", "/api/project"} {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || findCookie(rec.Result(), sessionCookieName) != nil {
			t.Fatalf("authenticated GET %s: code=%d unexpected cookie=%v", path, rec.Code, findCookie(rec.Result(), sessionCookieName))
		}
	}

	// Logout clears cookie and invalidates subsequent requests.
	logoutReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/logout", nil)
	logoutReq.AddCookie(cookie)
	logoutRec := httptest.NewRecorder()
	handler.ServeHTTP(logoutRec, logoutReq)
	if cleared := findCookie(logoutRec.Result(), sessionCookieName); logoutRec.Code != http.StatusOK || cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("logout: code=%d cookie=%+v", logoutRec.Code, cleared)
	}
	meAfter := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/auth/me", nil)
	meAfter.AddCookie(cookie)
	meAfterRec := httptest.NewRecorder()
	handler.ServeHTTP(meAfterRec, meAfter)
	if meAfterRec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/auth/me after logout: got %d, want 401", meAfterRec.Code)
	}

	// Locked account maps to 429 + Retry-After.
	seedAccountLock(t, db, email, now)
	lockReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(raw))
	lockReq.RemoteAddr = "198.51.100.99:50000"
	lockRec := httptest.NewRecorder()
	handler.ServeHTTP(lockRec, lockReq)
	if lockRec.Code != http.StatusTooManyRequests || lockRec.Header().Get("Retry-After") == "" {
		t.Fatalf("locked login: code=%d Retry-After=%q", lockRec.Code, lockRec.Header().Get("Retry-After"))
	}
}

func TestChangePasswordHTTP(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	a, db, handler := newTestApp(t, func() time.Time { return now })

	email := "alice@example.invalid"
	oldPw := "red barn on maple road"
	newPw := "green tractor by the creek"
	if _, err := a.authService.CreateUser(email, "Alice", oldPw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	_, token, _, err := a.authService.Login("198.51.100.1", email, oldPw)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	cookie := &http.Cookie{Name: sessionCookieName, Value: token}

	postPw := func(origin, current, next string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]string{"current": current, "next": next})
		req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/password", bytes.NewReader(raw))
		req.Host = "localhost:8000"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		req.RemoteAddr = "198.51.100.2:41000"
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Verify withCSRF is wired on the real router.
	if rec := postPw("https://evil.example", oldPw, newPw); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin /api/auth/password: got %d, want 403", rec.Code)
	}

	// Wrong current, policy violation, and same-as-current all map to 400.
	if rec := postPw("http://localhost:8000", "wrong password", newPw); rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong current: got %d, want 400", rec.Code)
	}
	policyRec := postPw("http://localhost:8000", oldPw, email+"2026!")
	var policyErr authErrorResponse
	if policyRec.Code != http.StatusBadRequest || json.Unmarshal(policyRec.Body.Bytes(), &policyErr) != nil ||
		policyErr.Message != "Don't build the password from the name or email." {
		t.Fatalf("policy violation: code=%d body=%q", policyRec.Code, policyRec.Body.String())
	}
	if rec := postPw("http://localhost:8000", oldPw, oldPw); rec.Code != http.StatusBadRequest {
		t.Fatalf("same-as-current: got %d, want 400", rec.Code)
	}

	// Locked account maps to 429 + Retry-After.
	seedAccountLock(t, db, email, now)
	if rec := postPw("http://localhost:8000", oldPw, newPw); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("locked change password: code=%d Retry-After=%q", rec.Code, rec.Header().Get("Retry-After"))
	}

	// After lock & touch interval, success returns 200 {ok:true} and emits exactly 1 rotated Set-Cookie.
	now = now.Add(16 * time.Minute)
	okRec := postPw("http://localhost:8000", oldPw, newPw)
	var okBody map[string]bool
	if okRec.Code != http.StatusOK || json.Unmarshal(okRec.Body.Bytes(), &okBody) != nil || !okBody["ok"] {
		t.Fatalf("change password success: code=%d body=%q", okRec.Code, okRec.Body.String())
	}
	var sessionCookies []*http.Cookie
	for _, c := range okRec.Result().Cookies() {
		if c.Name == sessionCookieName {
			sessionCookies = append(sessionCookies, c)
		}
	}
	wantMaxAge := int(services.SessionAbsoluteDuration / time.Second)
	if len(sessionCookies) != 1 || sessionCookies[0].Value == "" || sessionCookies[0].Value == cookie.Value || sessionCookies[0].MaxAge != wantMaxAge {
		t.Fatalf("unexpected rotated Set-Cookie headers: %+v", sessionCookies)
	}

	// Old cookie is rejected; rotated cookie works.
	for _, check := range []struct {
		c    *http.Cookie
		want int
	}{{cookie, http.StatusUnauthorized}, {sessionCookies[0], http.StatusOK}} {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/auth/me", nil)
		req.AddCookie(check.c)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != check.want {
			t.Fatalf("/api/auth/me got %d, want %d", rec.Code, check.want)
		}
	}
}

func TestAddUserCLI(t *testing.T) {
	if err := runAddUser([]string{"--password", "never-allowed"}); err == nil {
		t.Fatal("expected runAddUser to reject CLI arguments")
	}

	a, _, _ := newTestApp(t, nil)

	// Happy path never echoes password.
	var out bytes.Buffer
	in := bufio.NewReader(strings.NewReader("cli@example.invalid\nCLI User\n"))
	pw := "red barn on maple road"
	if err := runAddUserInteractive(in, &out, func(prompt string) (string, error) {
		out.WriteString(prompt)
		return pw, nil
	}, a.authService); err != nil {
		t.Fatalf("runAddUserInteractive happy path: %v", err)
	}
	if strings.Contains(out.String(), "red barn") {
		t.Fatal("CLI output must never echo the password")
	}

	// Duplicate email, policy violation, and confirmation mismatch are rejected.
	if err := runAddUserInteractive(bufio.NewReader(strings.NewReader("CLI@example.invalid\n")), &bytes.Buffer{},
		func(string) (string, error) { return pw, nil }, a.authService); err == nil {
		t.Fatal("expected duplicate email error")
	}
	if err := runAddUserInteractive(bufio.NewReader(strings.NewReader("fresh@example.invalid\nFresh\n")), &bytes.Buffer{},
		func(string) (string, error) { return "fresh@example.invalid2026!", nil }, a.authService); err == nil ||
		err.Error() != "Don't build the password from the name or email." {
		t.Fatalf("policy error = %v, want sentence-case policy message", err)
	}
	mismatch := []string{"green tractor by the creek", "different passphrase here"}
	idx := 0
	if err := runAddUserInteractive(bufio.NewReader(strings.NewReader("other@example.invalid\nOther\n")), &bytes.Buffer{},
		func(string) (string, error) { s := mismatch[idx]; idx++; return s, nil }, a.authService); err == nil {
		t.Fatal("expected password mismatch error")
	}
}
