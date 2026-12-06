package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func sessionCookies(res *http.Response) []*http.Cookie {
	var out []*http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == sessionCookieName {
			out = append(out, c)
		}
	}
	return out
}

func TestCSRFOriginCheck(t *testing.T) {
	handler := withCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, tc := range []struct {
		name, method, url, origin, xfp string
		want                           int
	}{
		{"wrong port", http.MethodPost, "http://localhost:8000/api/x", "http://localhost:9999", "", http.StatusForbidden},
		{"scheme mismatch", http.MethodPost, "http://localhost:8000/api/x", "https://localhost:8000", "", http.StatusForbidden},
		{"null origin", http.MethodPost, "http://localhost:8000/api/x", "null", "", http.StatusForbidden},
		{"TLS w/ http origin", http.MethodPost, "https://aycorn.example/api/x", "http://aycorn.example", "", http.StatusForbidden},
		{"proxied HTTPS w/ http origin", http.MethodPost, "http://aycorn.example/api/x", "http://aycorn.example", "https", http.StatusForbidden},
		{"proxied HTTPS :443 match", http.MethodPost, "http://aycorn.example:443/api/x", "https://aycorn.example", "https", http.StatusOK},
		{"matching origin", http.MethodPost, "http://localhost:5173/api/x", "http://localhost:5173", "", http.StatusOK},
		{"absent origin", http.MethodPost, "http://localhost:8000/api/x", "", "", http.StatusOK},
		{"GET ignores origin", http.MethodGet, "http://localhost:8000/api/x", "https://evil.example", "", http.StatusOK},
	} {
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
}

func TestWebAuthAndCLI(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	db := testdb.Open(t, 0)
	authRepo := &repos.AuthRepo{DB: db}
	authSvc := services.NewAuthService(authRepo)
	authSvc.FailureDelay = func() {}
	authSvc.Now = func() time.Time { return now }
	a := &app{
		authService:    authSvc,
		projectService: &services.ProjectService{ProjectRepo: &repos.ProjectRepo{DB: db}},
		taskService:    &services.TaskService{TaskRepo: &repos.TaskRepo{DB: db}, AuthRepo: authRepo},
	}
	handler := a.routes()
	wantMaxAge := int(services.SessionAbsoluteDuration / time.Second)

	req := func(method, target string, body any, cookie *http.Cookie, origin string) *httptest.ResponseRecorder {
		t.Helper()
		if strings.HasPrefix(target, "/") {
			target = "http://localhost:8000" + target
		}
		var raw []byte
		if body != nil {
			var err error
			raw, err = json.Marshal(body)
			testdb.NoErr(t, err)
		}
		r := httptest.NewRequest(method, target, bytes.NewReader(raw))
		r.RemoteAddr = "203.0.113.10:40000"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec
	}

	// 1. Auth middleware gates API routes with 401 JSON and leaves SPA root open.
	for _, ep := range []struct{ method, path string }{
		{http.MethodGet, "/api/auth/me"},
		{http.MethodPost, "/api/auth/password"},
		{http.MethodGet, "/api/project"},
	} {
		rec := req(ep.method, ep.path, nil, nil, "")
		var body authErrorResponse
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") ||
			json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Error != "unauthorized" {
			t.Fatalf("unauthenticated %s %s: code=%d body=%q", ep.method, ep.path, rec.Code, rec.Body.String())
		}
	}
	if rec := req(http.MethodGet, "/", nil, nil, ""); rec.Code == http.StatusUnauthorized {
		t.Fatal("GET / must be served unauthenticated")
	}

	// 2. Empty /api/assignees returns non-nil JSON array (seeded session, zero scrypt).
	testdb.MustExec(t, db, "INSERT INTO user (id, email, name, password_hash) VALUES (1, 'blank@example.invalid', '   ', 'unused')")
	testdb.MustExec(t, db, "INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (?, 1, ?, ?, ?)",
		services.HashToken("seed-tok"), now.UnixMilli(), now.UnixMilli(), now.Add(services.SessionIdleDuration).UnixMilli())
	{
		rec := req(http.MethodGet, "/api/assignees", nil, &http.Cookie{Name: sessionCookieName, Value: "seed-tok"}, "")
		var body struct {
			Assignees []string `json:"assignees"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Assignees == nil || len(body.Assignees) != 0 {
			t.Fatalf("GET /api/assignees empty: code=%d body=%q", rec.Code, rec.Body.String())
		}
	}

	// 3. Login: generic 401 w/ no cookie, HTTP & HTTPS cookie flags, sliding touch w/o cookie reissue.
	email, oldPw, newPw := "alice@example.invalid", "red barn on maple road", "green tractor by the creek"
	_, err := authSvc.CreateUser(email, "Alice", oldPw)
	testdb.NoErr(t, err)

	for _, em := range []string{email, "unknown@example.invalid"} {
		rec := req(http.MethodPost, "/api/auth/login", map[string]string{"email": em, "password": "wrong password phrase"}, nil, "")
		var body authErrorResponse
		if rec.Code != http.StatusUnauthorized || json.Unmarshal(rec.Body.Bytes(), &body) != nil ||
			body.Message != "Wrong email or password." || len(sessionCookies(rec.Result())) != 0 {
			t.Fatalf("bad login %s: code=%d body=%q", em, rec.Code, rec.Body.String())
		}
	}

	loginRec := req(http.MethodPost, "/api/auth/login", map[string]string{"email": "ALICE@example.invalid", "password": oldPw}, nil, "")
	cs := sessionCookies(loginRec.Result())
	if loginRec.Code != http.StatusOK || strings.Contains(loginRec.Body.String(), "scrypt$") || len(cs) != 1 {
		t.Fatalf("login: code=%d body=%q cookies=%v", loginRec.Code, loginRec.Body.String(), cs)
	}
	loginCookie := cs[0]
	if !loginCookie.HttpOnly || loginCookie.SameSite != http.SameSiteLaxMode || loginCookie.Path != "/" || loginCookie.Secure || loginCookie.MaxAge != wantMaxAge {
		t.Fatalf("HTTP cookie attrs = %+v", loginCookie)
	}
	httpsRec := req(http.MethodPost, "https://aycorn.example/api/auth/login", map[string]string{"email": email, "password": oldPw}, nil, "")
	if hcs := sessionCookies(httpsRec.Result()); httpsRec.Code != http.StatusOK || len(hcs) != 1 || !hcs[0].Secure {
		t.Fatalf("HTTPS login cookie: code=%d cookies=%+v", httpsRec.Code, hcs)
	}

	now = now.Add(15 * time.Minute)
	for _, path := range []string{"/api/auth/me", "/api/project"} {
		if rec := req(http.MethodGet, path, nil, loginCookie, ""); rec.Code != http.StatusOK || len(sessionCookies(rec.Result())) != 0 {
			t.Fatalf("GET %s: code=%d cookies=%v", path, rec.Code, sessionCookies(rec.Result()))
		}
	}

	// 4. Password change: real-router CSRF, 400 error mappings, 429 + Retry-After, and single rotated cookie on a touching request.
	if rec := req(http.MethodPost, "/api/auth/password", map[string]string{"current": oldPw, "next": newPw}, loginCookie, "https://evil.example"); rec.Code != http.StatusForbidden {
		t.Fatalf("CSRF on /api/auth/password = %d, want 403", rec.Code)
	}
	for _, tc := range []struct{ name, cur, next, wantMsg string }{
		{"wrong current", "wrong password", newPw, "Current password is incorrect."},
		{"policy", oldPw, email + "2026!", "Don't build the password from the name or email."},
		{"unchanged", oldPw, oldPw, "New password must be different from your current password."},
	} {
		rec := req(http.MethodPost, "/api/auth/password", map[string]string{"current": tc.cur, "next": tc.next}, loginCookie, "http://localhost:8000")
		var body authErrorResponse
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Message != tc.wantMsg {
			t.Fatalf("password 400 (%s): code=%d body=%q", tc.name, rec.Code, rec.Body.String())
		}
	}

	// Seed account lock -> both login and password change return 429 + Retry-After.
	for range 5 {
		testdb.MustExec(t, db, `INSERT INTO login_attempt (at, ip, account, success, reason) VALUES (?, '198.51.100.1', ?, 0, 'bad_credentials')`, now.UnixMilli(), email)
	}
	for _, tc := range []struct {
		path string
		body map[string]string
		c    *http.Cookie
	}{
		{"/api/auth/login", map[string]string{"email": email, "password": oldPw}, nil},
		{"/api/auth/password", map[string]string{"current": oldPw, "next": newPw}, loginCookie},
	} {
		rec := req(http.MethodPost, tc.path, tc.body, tc.c, "http://localhost:8000")
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("locked %s: code=%d Retry-After=%q", tc.path, rec.Code, rec.Header().Get("Retry-After"))
		}
	}

	// Advance past lock AND touch interval immediately before rotation so withAuth touches during this request.
	now = now.Add(16 * time.Minute)
	okRec := req(http.MethodPost, "/api/auth/password", map[string]string{"current": oldPw, "next": newPw}, loginCookie, "http://localhost:8000")
	var okBody map[string]bool
	rotCS := sessionCookies(okRec.Result())
	if okRec.Code != http.StatusOK || json.Unmarshal(okRec.Body.Bytes(), &okBody) != nil || !okBody["ok"] ||
		len(rotCS) != 1 || rotCS[0].Value == "" || rotCS[0].Value == loginCookie.Value || rotCS[0].MaxAge != wantMaxAge {
		t.Fatalf("password change success: code=%d body=%q cookies=%+v", okRec.Code, okRec.Body.String(), rotCS)
	}
	rotatedCookie := rotCS[0]
	if rec := req(http.MethodGet, "/api/auth/me", nil, loginCookie, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old cookie still valid: %d", rec.Code)
	}

	// 5. Logout with rotatedCookie proves rotated cookie passes withAuth, clears cookie, and blocks replay.
	logOutRec := req(http.MethodPost, "/api/auth/logout", nil, rotatedCookie, "http://localhost:8000")
	if outCS := sessionCookies(logOutRec.Result()); logOutRec.Code != http.StatusOK || len(outCS) != 1 || outCS[0].MaxAge >= 0 {
		t.Fatalf("logout: code=%d cookies=%+v", logOutRec.Code, outCS)
	}
	if rec := req(http.MethodGet, "/api/auth/me", nil, rotatedCookie, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("replay after logout = %d, want 401", rec.Code)
	}

	// 6. add-user CLI: rejects CLI args, never echoes password, rejects mismatch & policy errors.
	if err := runAddUser([]string{"--password", "never-allowed"}); err == nil {
		t.Fatal("expected runAddUser to reject CLI args")
	}
	var out bytes.Buffer
	testdb.NoErr(t, runAddUserInteractive(bufio.NewReader(strings.NewReader("cli@example.invalid\nCLI User\n")), &out,
		func(p string) (string, error) { out.WriteString(p); return oldPw, nil }, authSvc))
	if strings.Contains(out.String(), "red barn") {
		t.Fatal("CLI echoed password")
	}
	for _, tc := range []struct {
		in      string
		secrets []string
	}{
		{"other@example.invalid\nOther\n", []string{oldPw, newPw}},
		{"bad@example.invalid\nBad\n", []string{"bad@example.invalid2026!"}},
	} {
		i := 0
		if err := runAddUserInteractive(bufio.NewReader(strings.NewReader(tc.in)), &bytes.Buffer{},
			func(string) (string, error) { s := tc.secrets[i]; i++; return s, nil }, authSvc); err == nil {
			t.Fatalf("expected add-user error for %q", tc.in)
		}
	}
}
