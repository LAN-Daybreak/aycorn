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
		taskService:             &services.TaskService{TaskRepo: taskRepo, TaskTypeRepo: taskTypeRepo, StageRepo: stageRepo},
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

	for _, path := range []string{"/api/auth/me", "/api/project", "/api/workflow", "/api/tasks"} {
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

	// Valid login over HTTPS sets Secure=true.
	httpsReq := httptest.NewRequest(http.MethodPost, "https://aycorn.example/api/auth/login", bytes.NewReader(raw))
	httpsReq.TLS = &tls.ConnectionState{}
	httpsReq.RemoteAddr = "203.0.113.12:40002"
	httpsRec := httptest.NewRecorder()
	handler.ServeHTTP(httpsRec, httpsReq)
	httpsCookie := findCookie(httpsRec.Result(), sessionCookieName)
	if httpsCookie == nil || !httpsCookie.Secure {
		t.Fatalf("expected Secure=true cookie on HTTPS request, got %+v", httpsCookie)
	}

	// GET /api/auth/me with valid cookie -> 200 {user}.
	meReq := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/auth/me", nil)
	meReq.AddCookie(cookie)
	meRec := httptest.NewRecorder()
	handler.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /api/auth/me: got %d (%s), want 200", meRec.Code, meRec.Body.String())
	}

	// Protected API route succeeds with session cookie.
	projReq := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/project", nil)
	projReq.AddCookie(cookie)
	projRec := httptest.NewRecorder()
	handler.ServeHTTP(projRec, projReq)
	if projRec.Code != http.StatusOK {
		t.Fatalf("GET /api/project authenticated: got %d (%s), want 200", projRec.Code, projRec.Body.String())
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

	// Mismatched Origin on mutating /api/* request -> 403.
	for _, badOrigin := range []string{"https://evil.example", "http://localhost:9999", "null", "javascript://localhost:8000"} {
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
