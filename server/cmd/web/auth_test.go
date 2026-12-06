package main

import (
	"bufio"
	"bytes"
	"cmp"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models/services"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func newTestApp(t *testing.T, nowFn func() time.Time) (*app, *sql.DB, http.Handler) {
	t.Helper()
	db := testdb.Open(t, 0)
	a := newApp(db)
	a.authService.FailureDelay = func() {}
	if nowFn != nil {
		a.authService.Now = nowFn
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

func loginTestUser(t *testing.T, handler http.Handler, email, password string) *http.Cookie {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(raw))
	req.RemoteAddr = "203.0.113.50:41000"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login %s failed: %d (%s)", email, rec.Code, rec.Body.String())
	}
	cookie := findCookie(rec.Result(), sessionCookieName)
	if cookie == nil {
		t.Fatalf("login %s did not set session cookie", email)
	}
	return cookie
}

func TestCSRFOriginCheck(t *testing.T) {
	trusted, err := parseTrustedProxies("127.0.0.1/32")
	testdb.NoErr(t, err)
	a := &app{trustedProxies: trusted}
	handler := a.withCSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for _, tc := range []struct {
		name, method, hostURL, origin, xfp, fetchSite, remoteAddr string
		want                                                      int
	}{
		{"wrong port", "", "http://localhost:8000", "http://localhost:9999", "", "", "", http.StatusForbidden},
		{"null origin", "", "http://localhost:8000", "null", "", "", "", http.StatusForbidden},
		{"cross-site fetch metadata", "", "http://localhost:8000", "", "", "cross-site", "", http.StatusForbidden},
		{"TLS w/ http origin", "", "https://aycorn.example", "http://aycorn.example", "", "", "", http.StatusForbidden},
		{"proxied HTTPS w/ http origin", "", "http://aycorn.example", "http://aycorn.example", "https", "", "127.0.0.1:40000", http.StatusForbidden},
		{"proxied HTTPS :443 match", "", "http://aycorn.example:443", "https://aycorn.example", "https", "", "127.0.0.1:40001", http.StatusOK},
		{"untrusted proxy ignores XFP", "", "http://aycorn.example", "http://aycorn.example", "https", "", "198.51.100.5:40002", http.StatusOK},
		{"matching origin", "", "http://localhost:5173", "http://localhost:5173", "", "", "", http.StatusOK},
		{"GET ignores origin", http.MethodGet, "http://localhost:8000", "https://evil.example", "", "", "", http.StatusOK},
	} {
		req := httptest.NewRequest(cmp.Or(tc.method, http.MethodPost), tc.hostURL+"/api/x", nil)
		if tc.remoteAddr != "" {
			req.RemoteAddr = tc.remoteAddr
		}
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if tc.xfp != "" {
			req.Header.Set("X-Forwarded-Proto", tc.xfp)
		}
		if tc.fetchSite != "" {
			req.Header.Set("Sec-Fetch-Site", tc.fetchSite)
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
	a, db, handler := newTestApp(t, func() time.Time { return now })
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
		r.Header.Set("Origin", origin)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec
	}
	wantAuthErr := func(rec *httptest.ResponseRecorder, code int, errCode, msg string) {
		t.Helper()
		var body authErrorResponse
		if rec.Code != code || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") ||
			json.Unmarshal(rec.Body.Bytes(), &body) != nil ||
			(errCode != "" && body.Error != errCode) || (msg != "" && body.Message != msg) {
			t.Fatalf("got code=%d body=%q, want code=%d err=%q msg=%q", rec.Code, rec.Body.String(), code, errCode, msg)
		}
	}
	cookiesByName := func(rec *httptest.ResponseRecorder, name string) (out []*http.Cookie) {
		for _, c := range rec.Result().Cookies() {
			if c.Name == name {
				out = append(out, c)
			}
		}
		return out
	}
	assertCookie := func(rec *httptest.ResponseRecorder, wantSecure bool) *http.Cookie {
		t.Helper()
		wantName := sessionCookieName
		if wantSecure {
			wantName = secureSessionCookieName
		}
		cs := cookiesByName(rec, wantName)
		if len(cs) != 1 || cs[0].Value == "" || !cs[0].HttpOnly || cs[0].SameSite != http.SameSiteLaxMode ||
			cs[0].Path != "/" || cs[0].Domain != "" || cs[0].Secure != wantSecure || cs[0].MaxAge != wantMaxAge {
			t.Fatalf("unexpected cookie %s (wantSecure=%v): %+v", wantName, wantSecure, cs)
		}
		if wantSecure {
			legacy := findCookie(rec.Result(), sessionCookieName)
			if legacy == nil || legacy.MaxAge >= 0 {
				t.Fatalf("expected HTTPS login to expire legacy %s cookie, got %+v", sessionCookieName, legacy)
			}
		}
		return cs[0]
	}

	// 1. Auth middleware gates API routes with 401 JSON and leaves SPA root unauthenticated.
	wantAuthErr(req(http.MethodPost, "/api/auth/password", nil, nil, ""), http.StatusUnauthorized, "unauthorized", "")
	wantAuthErr(req(http.MethodGet, "/api/project", nil, nil, ""), http.StatusUnauthorized, "unauthorized", "")
	if rec := req(http.MethodGet, "/", nil, nil, ""); rec.Code == http.StatusUnauthorized {
		t.Fatal("GET / must be served unauthenticated")
	}

	// 2. Login: generic 401 parity w/ no cookie, HTTP & HTTPS cookie attrs, no hash leak, sliding touch w/o cookie reissue.
	email, oldPw, newPw := "alice@example.invalid", "red barn on maple road", "green tractor by the creek"
	_, err := a.authService.CreateUser(email, "Alice", oldPw)
	testdb.NoErr(t, err)

	for _, em := range []string{email, "unknown@example.invalid"} {
		badRec := req(http.MethodPost, "/api/auth/login", map[string]string{"email": em, "password": "wrong password phrase"}, nil, "")
		wantAuthErr(badRec, http.StatusUnauthorized, "bad_credentials", "Wrong email or password.")
		if cs := cookiesByName(badRec, sessionCookieName); len(cs) != 0 {
			t.Fatalf("failed login (%s) set cookie: %+v", em, cs)
		}
	}

	loginRec := req(http.MethodPost, "/api/auth/login", map[string]string{"email": "ALICE@example.invalid", "password": oldPw}, nil, "")
	if loginRec.Code != http.StatusOK || !strings.Contains(loginRec.Body.String(), email) || strings.Contains(loginRec.Body.String(), "scrypt$") {
		t.Fatalf("login: code=%d body=%q", loginRec.Code, loginRec.Body.String())
	}
	loginCookie := assertCookie(loginRec, false)
	httpsRec := req(http.MethodPost, "https://aycorn.example/api/auth/login", map[string]string{"email": email, "password": oldPw}, nil, "")
	if httpsRec.Code != http.StatusOK {
		t.Fatalf("HTTPS login = %d", httpsRec.Code)
	}
	assertCookie(httpsRec, true)

	now = now.Add(15 * time.Minute)
	for _, path := range []string{"/api/auth/me", "/api/project", "/api/assignees"} {
		rec := req(http.MethodGet, path, nil, loginCookie, "")
		if rec.Code != http.StatusOK || len(cookiesByName(rec, sessionCookieName)) != 0 {
			t.Fatalf("GET %s: code=%d cookies=%v", path, rec.Code, cookiesByName(rec, sessionCookieName))
		}
		if path == "/api/assignees" && strings.TrimSpace(rec.Body.String()) != `{"assignees":["Alice"]}` {
			t.Fatalf("GET /api/assignees body = %q", rec.Body.String())
		}
	}

	// 3. Password change: real-router CSRF, 400 mappings, 429 + Retry-After, single rotated cookie on touching request.
	postPw := func(cur, next, origin string) *httptest.ResponseRecorder {
		return req(http.MethodPost, "/api/auth/password", map[string]string{"current": cur, "next": next}, loginCookie, origin)
	}
	if rec := postPw(oldPw, newPw, "https://evil.example"); rec.Code != http.StatusForbidden {
		t.Fatalf("CSRF on /api/auth/password = %d, want 403", rec.Code)
	}
	for _, tc := range []struct{ cur, next, errCode, msg string }{
		{"wrong password", newPw, "bad_credentials", "Current password is incorrect."},
		{oldPw, email + "2026!", "bad_request", "Don't build the password from the name or email."},
		{oldPw, oldPw, "bad_request", "New password must be different from your current password."},
	} {
		wantAuthErr(postPw(tc.cur, tc.next, "http://localhost:8000"), http.StatusBadRequest, tc.errCode, tc.msg)
	}

	for range 5 {
		testdb.MustExec(t, db, `INSERT INTO login_attempt (at, ip, account, success, reason) VALUES (?, '198.51.100.1', ?, 0, 'bad_credentials')`, now.UnixMilli(), email)
	}
	for _, rec := range []*httptest.ResponseRecorder{
		req(http.MethodPost, "/api/auth/login", map[string]string{"email": email, "password": oldPw}, nil, ""),
		postPw(oldPw, newPw, "http://localhost:8000"),
	} {
		secs, err := strconv.Atoi(rec.Header().Get("Retry-After"))
		if rec.Code != http.StatusTooManyRequests || err != nil || secs <= 0 {
			t.Fatalf("locked response: code=%d Retry-After=%q", rec.Code, rec.Header().Get("Retry-After"))
		}
	}

	// Advance past lock AND touch interval right before rotation so withAuth touches on this request.
	now = now.Add(16 * time.Minute)
	okRec := postPw(oldPw, newPw, "http://localhost:8000")
	if okRec.Code != http.StatusOK || strings.TrimSpace(okRec.Body.String()) != `{"ok":true}` {
		t.Fatalf("password change success: code=%d body=%q", okRec.Code, okRec.Body.String())
	}
	rotatedCookie := assertCookie(okRec, false)
	if rotatedCookie.Value == loginCookie.Value {
		t.Fatal("password change did not rotate cookie value")
	}
	if rec := req(http.MethodGet, "/api/auth/me", nil, loginCookie, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old cookie still valid: %d", rec.Code)
	}

	// 4. Logout verifies rotated cookie passes withAuth, clears cookie (matching Path), and blocks replay.
	logOutRec := req(http.MethodPost, "/api/auth/logout", nil, rotatedCookie, "http://localhost:8000")
	if cs := cookiesByName(logOutRec, sessionCookieName); logOutRec.Code != http.StatusOK || len(cs) != 1 || cs[0].MaxAge >= 0 || cs[0].Path != rotatedCookie.Path {
		t.Fatalf("logout: code=%d cookies=%+v", logOutRec.Code, cs)
	}
	if rec := req(http.MethodGet, "/api/auth/me", nil, rotatedCookie, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("replay after logout = %d, want 401", rec.Code)
	}

	// 5. add-user CLI: rejects CLI args, never echoes password, rejects mismatch & policy errors.
	if err := runAddUser([]string{"--password", "never-allowed"}); err == nil || !strings.Contains(err.Error(), "interactive only") {
		t.Fatalf("runAddUser CLI args err = %v, want interactive-only usage error", err)
	}
	addUser := func(in string, secrets ...string) (string, error) {
		var out bytes.Buffer
		i := 0
		err := runAddUserInteractive(bufio.NewReader(strings.NewReader(in)), &out, func(p string) (string, error) {
			if i >= len(secrets) {
				t.Fatalf("unexpected extra password prompt %q", p)
			}
			out.WriteString(p)
			s := secrets[i]
			i++
			return s, nil
		}, a.authService)
		return out.String(), err
	}
	out, err := addUser("cli@example.invalid\nCLI User\n", oldPw, oldPw)
	testdb.NoErr(t, err)
	if strings.Contains(out, "red barn") {
		t.Fatal("CLI echoed password")
	}
	if _, err := addUser("other@example.invalid\nOther\n", oldPw, newPw); err == nil || !strings.Contains(err.Error(), "match") {
		t.Fatalf("mismatch err = %v", err)
	}
	if _, err := addUser("bad@example.invalid\nBad\n", "bad@example.invalid2026!"); err == nil || err.Error() != "Don't build the password from the name or email." {
		t.Fatalf("policy err = %v", err)
	}
}
