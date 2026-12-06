package main

import (
	"bufio"
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func newTestApp(t *testing.T, nowFn func() time.Time) (*app, *sql.DB, http.Handler) {
	t.Helper()
	db := testdb.Open(t, 0)
	authRepo := &repos.AuthRepo{DB: db}
	projectRepo := &repos.ProjectRepo{DB: db}
	taskRepo := &repos.TaskRepo{DB: db}

	authService := services.NewAuthService(authRepo)
	authService.FailureDelay = func() {}
	if nowFn != nil {
		authService.Now = nowFn
	}

	a := &app{
		authRepo:       authRepo,
		authService:    authService,
		projectService: &services.ProjectService{ProjectRepo: projectRepo},
		taskService:    &services.TaskService{TaskRepo: taskRepo, AuthRepo: authRepo},
	}
	return a, db, a.routes()
}

func doReq(t *testing.T, h http.Handler, method, target string, body any, cookie *http.Cookie, origin string) *httptest.ResponseRecorder {
	t.Helper()
	var rBody *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rBody = bytes.NewReader(raw)
	} else {
		rBody = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, rBody)
	req.RemoteAddr = "203.0.113.10:40000"
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookies(res *http.Response) []*http.Cookie {
	var out []*http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == sessionCookieName {
			out = append(out, c)
		}
	}
	return out
}

func seedAccountLock(t *testing.T, db *sql.DB, email string, at time.Time) {
	t.Helper()
	for i := 0; i < 5; i++ {
		if _, err := db.Exec(
			`INSERT INTO login_attempt (at, ip, account, success, reason) VALUES (?, '198.51.100.1', ?, 0, 'bad_credentials')`,
			at.UnixMilli(), email,
		); err != nil {
			t.Fatalf("seed login_attempt: %v", err)
		}
	}
}

func TestCSRFAndCookieFlags(t *testing.T) {
	handler := withCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	cases := []struct {
		name, method, url, origin, xfp string
		want                           int
	}{
		{"evil host", http.MethodPost, "http://localhost:8000/api/project-folder", "https://evil.example", "", http.StatusForbidden},
		{"wrong port", http.MethodPost, "http://localhost:8000/api/project-folder", "http://localhost:9999", "", http.StatusForbidden},
		{"scheme mismatch", http.MethodPost, "http://localhost:8000/api/project-folder", "https://localhost:8000", "", http.StatusForbidden},
		{"null origin", http.MethodPost, "http://localhost:8000/api/project-folder", "null", "", http.StatusForbidden},
		{"malformed scheme", http.MethodPost, "http://localhost:8000/api/project-folder", "javascript://localhost:8000", "", http.StatusForbidden},
		{"TLS w/ http origin", http.MethodPost, "https://aycorn.example/api/project-folder", "http://aycorn.example", "", http.StatusForbidden},
		{"proxied HTTPS w/ http origin", http.MethodPost, "http://aycorn.example/api/project-folder", "http://aycorn.example", "https", http.StatusForbidden},
		{"proxied HTTPS :443 match", http.MethodPost, "http://aycorn.example:443/api/project-folder", "https://aycorn.example", "https", http.StatusOK},
		{"matching origin", http.MethodPost, "http://localhost:5173/api/project-folder", "http://localhost:5173", "", http.StatusOK},
		{"absent origin", http.MethodPost, "http://localhost:8000/api/project-folder", "", "", http.StatusOK},
		{"GET ignores origin", http.MethodGet, "http://localhost:8000/api/project", "https://evil.example", "", http.StatusOK},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.url, nil)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if tc.xfp != "" {
			req.Header.Set("X-Forwarded-Proto", tc.xfp)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, rec.Code, tc.want)
		}
	}

	// HTTPS cookie writer sets Secure=true without needing an extra scrypt login.
	rec := httptest.NewRecorder()
	setSessionCookie(rec, httptest.NewRequest(http.MethodPost, "https://aycorn.example/api/auth/login", nil), "tok", services.SessionAbsoluteDuration)
	if cs := sessionCookies(rec.Result()); len(cs) != 1 || !cs[0].Secure || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("HTTPS cookie = %+v", cs)
	}
}

func TestWebAuthAssigneesAndCLI(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	a, db, handler := newTestApp(t, func() time.Time { return now })
	wantMaxAge := int(services.SessionAbsoluteDuration / time.Second)

	t.Run("auth middleware gates API and allows SPA root", func(t *testing.T) {
		for _, ep := range []struct{ method, path string }{
			{http.MethodGet, "/api/auth/me"},
			{http.MethodPost, "/api/auth/password"},
			{http.MethodGet, "/api/project"},
		} {
			rec := doReq(t, handler, ep.method, "http://localhost:8000"+ep.path, nil, nil, "")
			var body authErrorResponse
			if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") ||
				json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Error != "unauthorized" {
				t.Fatalf("unauthenticated %s %s: code=%d body=%q", ep.method, ep.path, rec.Code, rec.Body.String())
			}
		}
		if rec := doReq(t, handler, http.MethodGet, "http://localhost:8000/", nil, nil, ""); rec.Code == http.StatusUnauthorized {
			t.Fatal("GET / must be served unauthenticated")
		}
	})

	t.Run("empty assignees returns non-nil JSON array", func(t *testing.T) {
		u, err := a.authRepo.CreateUser("blank@example.invalid", "   ", "unused")
		if err != nil {
			t.Fatalf("seed blank user: %v", err)
		}
		ok, err := a.authRepo.CreateSessionIfPasswordHashMatches(models.Session{
			TokenHash:  services.HashToken("seed-tok"),
			UserID:     u.ID,
			CreatedAt:  now.UnixMilli(),
			LastSeenAt: now.UnixMilli(),
			ExpiresAt:  now.Add(services.SessionIdleDuration).UnixMilli(),
		}, "unused")
		if err != nil || !ok {
			t.Fatalf("seed session: ok=%v err=%v", ok, err)
		}
		rec := doReq(t, handler, http.MethodGet, "http://localhost:8000/api/assignees", nil, &http.Cookie{Name: sessionCookieName, Value: "seed-tok"}, "")
		var body struct {
			Assignees []string `json:"assignees"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Assignees == nil || len(body.Assignees) != 0 {
			t.Fatalf("GET /api/assignees empty: code=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	email, oldPw, newPw := "alice@example.invalid", "red barn on maple road", "green tractor by the creek"
	if _, err := a.authService.CreateUser(email, "Alice", oldPw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	var loginCookie, rotatedCookie *http.Cookie

	t.Run("login, cookie attrs, sliding touch, and 429", func(t *testing.T) {
		// Wrong password and unknown email produce identical generic 401 with no cookie.
		for _, em := range []string{email, "unknown@example.invalid"} {
			rec := doReq(t, handler, http.MethodPost, "http://localhost:8000/api/auth/login", map[string]string{"email": em, "password": "wrong password phrase"}, nil, "")
			var body authErrorResponse
			if rec.Code != http.StatusUnauthorized || json.Unmarshal(rec.Body.Bytes(), &body) != nil ||
				body.Message != "Wrong email or password." || len(sessionCookies(rec.Result())) != 0 {
				t.Fatalf("bad login %s: code=%d body=%q", em, rec.Code, rec.Body.String())
			}
		}

		// Valid login: 200, no hash leak, expected HTTP cookie attributes.
		rec := doReq(t, handler, http.MethodPost, "http://localhost:8000/api/auth/login", map[string]string{"email": "ALICE@example.invalid", "password": oldPw}, nil, "")
		cs := sessionCookies(rec.Result())
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "scrypt$") || len(cs) != 1 {
			t.Fatalf("login: code=%d body=%q cookies=%v", rec.Code, rec.Body.String(), cs)
		}
		loginCookie = cs[0]
		if !loginCookie.HttpOnly || loginCookie.SameSite != http.SameSiteLaxMode || loginCookie.Path != "/" || loginCookie.Secure || loginCookie.MaxAge != wantMaxAge {
			t.Fatalf("unexpected cookie attrs: %+v", loginCookie)
		}

		// Authenticated requests past touch interval do not reissue Set-Cookie.
		now = now.Add(15 * time.Minute)
		for _, path := range []string{"/api/auth/me", "/api/project"} {
			rec := doReq(t, handler, http.MethodGet, "http://localhost:8000"+path, nil, loginCookie, "")
			if rec.Code != http.StatusOK || len(sessionCookies(rec.Result())) != 0 {
				t.Fatalf("GET %s: code=%d cookies=%v", path, rec.Code, sessionCookies(rec.Result()))
			}
		}

		// Locked login returns 429 + Retry-After.
		seedAccountLock(t, db, email, now)
		lockRec := doReq(t, handler, http.MethodPost, "http://localhost:8000/api/auth/login", map[string]string{"email": email, "password": oldPw}, nil, "")
		if lockRec.Code != http.StatusTooManyRequests || lockRec.Header().Get("Retry-After") == "" {
			t.Fatalf("locked login: code=%d Retry-After=%q", lockRec.Code, lockRec.Header().Get("Retry-After"))
		}
	})

	t.Run("change password HTTP contract and real-router CSRF", func(t *testing.T) {
		// Real-router CSRF check rejects cross-origin POST.
		if rec := doReq(t, handler, http.MethodPost, "http://localhost:8000/api/auth/password", map[string]string{"current": oldPw, "next": newPw}, loginCookie, "https://evil.example"); rec.Code != http.StatusForbidden {
			t.Fatalf("CSRF on /api/auth/password: got %d, want 403", rec.Code)
		}
		// Locked account -> 429 + Retry-After.
		if rec := doReq(t, handler, http.MethodPost, "http://localhost:8000/api/auth/password", map[string]string{"current": oldPw, "next": newPw}, loginCookie, "http://localhost:8000"); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("locked password change: code=%d Retry-After=%q", rec.Code, rec.Header().Get("Retry-After"))
		}
		now = now.Add(16 * time.Minute)
		// Policy violation -> 400 with sentence-case message.
		polRec := doReq(t, handler, http.MethodPost, "http://localhost:8000/api/auth/password", map[string]string{"current": oldPw, "next": email + "2026!"}, loginCookie, "http://localhost:8000")
		var polErr authErrorResponse
		if polRec.Code != http.StatusBadRequest || json.Unmarshal(polRec.Body.Bytes(), &polErr) != nil || polErr.Message != "Don't build the password from the name or email." {
			t.Fatalf("policy violation: code=%d body=%q", polRec.Code, polRec.Body.String())
		}

		// Success past touch interval emits exactly 1 rotated Set-Cookie; old cookie fails, new works.
		okRec := doReq(t, handler, http.MethodPost, "http://localhost:8000/api/auth/password", map[string]string{"current": oldPw, "next": newPw}, loginCookie, "http://localhost:8000")
		var okBody map[string]bool
		cs := sessionCookies(okRec.Result())
		if okRec.Code != http.StatusOK || json.Unmarshal(okRec.Body.Bytes(), &okBody) != nil || !okBody["ok"] ||
			len(cs) != 1 || cs[0].Value == "" || cs[0].Value == loginCookie.Value || cs[0].MaxAge != wantMaxAge {
			t.Fatalf("password change success: code=%d body=%q cookies=%+v", okRec.Code, okRec.Body.String(), cs)
		}
		rotatedCookie = cs[0]
		if rec := doReq(t, handler, http.MethodGet, "http://localhost:8000/api/auth/me", nil, loginCookie, ""); rec.Code != http.StatusUnauthorized {
			t.Fatalf("old cookie still valid: %d", rec.Code)
		}
		if rec := doReq(t, handler, http.MethodGet, "http://localhost:8000/api/auth/me", nil, rotatedCookie, ""); rec.Code != http.StatusOK {
			t.Fatalf("rotated cookie failed: %d", rec.Code)
		}
	})

	t.Run("logout clears cookie and blocks replay", func(t *testing.T) {
		rec := doReq(t, handler, http.MethodPost, "http://localhost:8000/api/auth/logout", nil, rotatedCookie, "http://localhost:8000")
		cs := sessionCookies(rec.Result())
		if rec.Code != http.StatusOK || len(cs) != 1 || cs[0].MaxAge >= 0 {
			t.Fatalf("logout: code=%d cookies=%+v", rec.Code, cs)
		}
		if rec := doReq(t, handler, http.MethodGet, "http://localhost:8000/api/auth/me", nil, rotatedCookie, ""); rec.Code != http.StatusUnauthorized {
			t.Fatalf("replay after logout: got %d, want 401", rec.Code)
		}
	})

	t.Run("add-user CLI rejects args, never echoes, rejects mismatch", func(t *testing.T) {
		if err := runAddUser([]string{"--password", "never-allowed"}); err == nil {
			t.Fatal("expected runAddUser to reject CLI args")
		}
		var out bytes.Buffer
		if err := runAddUserInteractive(bufio.NewReader(strings.NewReader("cli@example.invalid\nCLI User\n")), &out,
			func(p string) (string, error) { out.WriteString(p); return oldPw, nil }, a.authService); err != nil {
			t.Fatalf("add-user happy path: %v", err)
		}
		if strings.Contains(out.String(), "red barn") {
			t.Fatal("CLI echoed password")
		}
		mismatch, i := []string{oldPw, newPw}, 0
		if err := runAddUserInteractive(bufio.NewReader(strings.NewReader("other@example.invalid\nOther\n")), &bytes.Buffer{},
			func(string) (string, error) { s := mismatch[i]; i++; return s, nil }, a.authService); err == nil {
			t.Fatal("expected confirmation mismatch error")
		}
	})
}
