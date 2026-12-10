package main

import (
	"bytes"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

func mustCreateAndLogin(t *testing.T, a *app, handler http.Handler) *http.Cookie {
	t.Helper()
	email := "sec@example.invalid"
	pw := "amber meadow river stone"
	if _, err := a.authService.CreateUser(email, "SecUser", pw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return loginTestUser(t, handler, email, pw)
}

func seedWorkflowAndProject(t *testing.T, db *sql.DB, name string) (wfID, openStageID, doingStageID, doneStageID, projectID, checklistID, typeID int) {
	t.Helper()
	if err := db.QueryRow("SELECT id FROM task_type ORDER BY isDefault DESC, id ASC LIMIT 1;").Scan(&typeID); err != nil {
		t.Fatalf("lookup task_type: %v", err)
	}
	if err := db.QueryRow("INSERT INTO workflow (name) VALUES (?) RETURNING id;", name+" WF").Scan(&wfID); err != nil {
		t.Fatalf("insert workflow: %v", err)
	}
	if err := db.QueryRow("INSERT INTO stage (workflow, name, color, icon, position, type) VALUES (?, 'Open', 'gray', 'circle', 1, 'open') RETURNING id;", wfID).Scan(&openStageID); err != nil {
		t.Fatalf("insert open stage: %v", err)
	}
	if err := db.QueryRow("INSERT INTO stage (workflow, name, color, icon, position, type) VALUES (?, 'Doing', 'blue', 'circle', 2, 'doing') RETURNING id;", wfID).Scan(&doingStageID); err != nil {
		t.Fatalf("insert doing stage: %v", err)
	}
	if err := db.QueryRow("INSERT INTO stage (workflow, name, color, icon, position, type) VALUES (?, 'Done', 'green', 'check', 3, 'done') RETURNING id;", wfID).Scan(&doneStageID); err != nil {
		t.Fatalf("insert done stage: %v", err)
	}
	var folderID int
	if err := db.QueryRow("SELECT id FROM project_folder ORDER BY isDefault DESC, id ASC LIMIT 1;").Scan(&folderID); err != nil {
		t.Fatalf("lookup folder: %v", err)
	}
	if err := db.QueryRow("INSERT INTO project (name, workflow, folder) VALUES (?, ?, ?) RETURNING id;", name, wfID, folderID).Scan(&projectID); err != nil {
		t.Fatalf("insert project: %v", err)
	}
	if err := db.QueryRow("INSERT INTO checklist (project, name, isDefault) VALUES (?, 'Default', 1) RETURNING id;", projectID).Scan(&checklistID); err != nil {
		t.Fatalf("insert checklist: %v", err)
	}
	return wfID, openStageID, doingStageID, doneStageID, projectID, checklistID, typeID
}

func TestSecurityHeadersCacheControlAndLogScrubbing(t *testing.T) {
	a, _, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)

	var logBuf bytes.Buffer
	prevOut := log.Writer()
	log.SetOutput(&logBuf)
	t.Cleanup(func() { log.SetOutput(prevOut) })

	// Plain HTTP API request with sensitive query params.
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/tasks?search=secret-roadmap&assignee=alice", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/tasks: got %d, want 200", rec.Code)
	}
	h := rec.Header()
	if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := h.Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", got)
	}
	if got := h.Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q, want same-origin", got)
	}
	if got := h.Get("Permissions-Policy"); got != "camera=(), microphone=(), geolocation=()" {
		t.Errorf("Permissions-Policy = %q", got)
	}
	if got := h.Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") || !strings.Contains(got, "object-src 'none'") {
		t.Errorf("Content-Security-Policy = %q", got)
	}
	if got := h.Get("Cache-Control"); got != "no-store" {
		t.Errorf("API Cache-Control = %q, want no-store", got)
	}
	if got := h.Get("Strict-Transport-Security"); got != "" {
		t.Errorf("plain HTTP must not set HSTS, got %q", got)
	}

	// Access log must include path but never query strings.
	logged := logBuf.String()
	if !strings.Contains(logged, "GET /api/tasks") {
		t.Errorf("expected access log to include method and path, got %q", logged)
	}
	if strings.Contains(logged, "secret-roadmap") || strings.Contains(logged, "assignee=alice") {
		t.Errorf("access log leaked query string: %q", logged)
	}

	// Unauthenticated API 401 also gets Cache-Control: no-store and HSTS over HTTPS.
	httpsReq := httptest.NewRequest(http.MethodGet, "https://aycorn.example/api/project", nil)
	httpsReq.TLS = &tls.ConnectionState{}
	httpsRec := httptest.NewRecorder()
	handler.ServeHTTP(httpsRec, httpsReq)
	if httpsRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth HTTPS /api/project: got %d, want 401", httpsRec.Code)
	}
	if got := httpsRec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000; includeSubDomains" {
		t.Errorf("HTTPS HSTS = %q", got)
	}
	if got := httpsRec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("401 API Cache-Control = %q, want no-store", got)
	}

	// Untrusted peer sending X-Forwarded-Proto: https when AYCORN_TRUSTED_PROXIES
	// is unset must NOT trigger HTTPS mode or HSTS.
	spoofedXFP := httptest.NewRequest(http.MethodGet, "http://localhost:8000/healthz", nil)
	spoofedXFP.RemoteAddr = "127.0.0.1:41234"
	spoofedXFP.Header.Set("X-Forwarded-Proto", "https")
	spoofedXFPRec := httptest.NewRecorder()
	handler.ServeHTTP(spoofedXFPRec, spoofedXFP)
	if got := spoofedXFPRec.Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("untrusted X-Forwarded-Proto must not set HSTS, got %q", got)
	}

	// Non-API path gets security headers without API no-store override.
	rootReq := httptest.NewRequest(http.MethodGet, "http://localhost:8000/healthz", nil)
	rootRec := httptest.NewRecorder()
	handler.ServeHTTP(rootRec, rootReq)
	if got := rootRec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("/healthz X-Frame-Options = %q, want DENY", got)
	}
	if got := rootRec.Header().Get("Cache-Control"); got != "" {
		t.Errorf("/healthz Cache-Control = %q, want empty", got)
	}
}

func TestCSRFSecFetchSiteDefenseInDepth(t *testing.T) {
	a, _, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)

	// Mutating request with Sec-Fetch-Site: cross-site (even with no Origin) -> 403.
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/project-folder", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("Sec-Fetch-Site: cross-site POST: got %d, want 403", rec.Code)
	}

	// Case-insensitive check.
	reqUpper := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/project-folder", nil)
	reqUpper.Header.Set("Sec-Fetch-Site", "CROSS-SITE")
	reqUpper.AddCookie(cookie)
	recUpper := httptest.NewRecorder()
	handler.ServeHTTP(recUpper, reqUpper)
	if recUpper.Code != http.StatusForbidden {
		t.Fatalf("Sec-Fetch-Site: CROSS-SITE POST: got %d, want 403", recUpper.Code)
	}

	// Sec-Fetch-Site: same-origin -> 200.
	reqSame := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/project-folder", nil)
	reqSame.Header.Set("Sec-Fetch-Site", "same-origin")
	reqSame.AddCookie(cookie)
	recSame := httptest.NewRecorder()
	handler.ServeHTTP(recSame, reqSame)
	if recSame.Code != http.StatusOK {
		t.Fatalf("Sec-Fetch-Site: same-origin POST: got %d (%s), want 200", recSame.Code, recSame.Body.String())
	}

	// Non-mutating GET with Sec-Fetch-Site: cross-site -> allowed.
	reqGet := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/project", nil)
	reqGet.Header.Set("Sec-Fetch-Site", "cross-site")
	reqGet.AddCookie(cookie)
	recGet := httptest.NewRecorder()
	handler.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("Sec-Fetch-Site: cross-site GET: got %d, want 200", recGet.Code)
	}
}

func TestHostCookiePrefixHardeningOnHTTPS(t *testing.T) {
	a, _, handler := newTestApp(t, nil)
	trusted, err := parseTrustedProxies("127.0.0.1/32")
	if err != nil {
		t.Fatalf("parseTrustedProxies: %v", err)
	}
	a.trustedProxies = trusted

	email := "host@example.invalid"
	pw := "silver timber valley ridge"
	if _, err := a.authService.CreateUser(email, "HostUser", pw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// Untrusted peer spoofing X-Forwarded-Proto: https must NOT trigger __Host- cookie or HSTS.
	untrustedRaw, _ := json.Marshal(map[string]string{"email": email, "password": pw})
	untrustedReq := httptest.NewRequest(http.MethodPost, "http://aycorn.daybreak.build/api/auth/login", bytes.NewReader(untrustedRaw))
	untrustedReq.Header.Set("X-Forwarded-Proto", "https")
	untrustedReq.RemoteAddr = "198.51.100.7:50000"
	untrustedRec := httptest.NewRecorder()
	handler.ServeHTTP(untrustedRec, untrustedReq)
	if untrustedRec.Code != http.StatusOK {
		t.Fatalf("untrusted login: got %d (%s), want 200", untrustedRec.Code, untrustedRec.Body.String())
	}
	if findCookie(untrustedRec.Result(), secureSessionCookieName) != nil {
		t.Fatal("untrusted X-Forwarded-Proto must not issue __Host- cookie")
	}
	if untrustedRec.Header().Get("Strict-Transport-Security") != "" {
		t.Fatal("untrusted X-Forwarded-Proto must not emit HSTS")
	}

	// Login over proxied HTTPS from a trusted proxy issues __Host-aycorn_session and expires aycorn_session.
	raw, _ := json.Marshal(map[string]string{"email": email, "password": pw})
	loginReq := httptest.NewRequest(http.MethodPost, "http://aycorn.daybreak.build/api/auth/login", bytes.NewReader(raw))
	loginReq.Header.Set("X-Forwarded-Proto", "https")
	loginReq.Header.Set("CF-Connecting-IP", "203.0.113.20")
	loginReq.RemoteAddr = "127.0.0.1:50000"
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("HTTPS login: got %d (%s), want 200", loginRec.Code, loginRec.Body.String())
	}

	hostCookie := findCookie(loginRec.Result(), secureSessionCookieName)
	if hostCookie == nil || !hostCookie.Secure || !hostCookie.HttpOnly || hostCookie.Path != "/" || hostCookie.Domain != "" {
		t.Fatalf("unexpected __Host- cookie: %+v", hostCookie)
	}

	// Sending ONLY an unprefixed aycorn_session cookie on HTTPS must fail with 401
	// (blocks sibling-subdomain cookie shadowing).
	shadowReq := httptest.NewRequest(http.MethodGet, "http://aycorn.daybreak.build/api/auth/me", nil)
	shadowReq.Header.Set("X-Forwarded-Proto", "https")
	shadowReq.RemoteAddr = "127.0.0.1:50001"
	shadowReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: hostCookie.Value})
	shadowRec := httptest.NewRecorder()
	handler.ServeHTTP(shadowRec, shadowReq)
	if shadowRec.Code != http.StatusUnauthorized {
		t.Fatalf("unprefixed cookie on HTTPS: got %d, want 401", shadowRec.Code)
	}

	// Sending __Host-aycorn_session on HTTPS succeeds.
	okReq := httptest.NewRequest(http.MethodGet, "http://aycorn.daybreak.build/api/auth/me", nil)
	okReq.Header.Set("X-Forwarded-Proto", "https")
	okReq.RemoteAddr = "127.0.0.1:50002"
	okReq.AddCookie(hostCookie)
	okRec := httptest.NewRecorder()
	handler.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("__Host- cookie on HTTPS /api/auth/me: got %d, want 200", okRec.Code)
	}

	// Logout on HTTPS clears both __Host-aycorn_session and legacy aycorn_session.
	logoutReq := httptest.NewRequest(http.MethodPost, "http://aycorn.daybreak.build/api/auth/logout", nil)
	logoutReq.Header.Set("X-Forwarded-Proto", "https")
	logoutReq.RemoteAddr = "127.0.0.1:50003"
	logoutReq.AddCookie(hostCookie)
	logoutRec := httptest.NewRecorder()
	handler.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("HTTPS logout: got %d, want 200", logoutRec.Code)
	}
	clearedHost := findCookie(logoutRec.Result(), secureSessionCookieName)
	clearedLegacy := findCookie(logoutRec.Result(), sessionCookieName)
	if clearedHost == nil || clearedHost.MaxAge >= 0 || !clearedHost.Secure {
		t.Fatalf("expected cleared __Host- cookie on HTTPS logout, got %+v", clearedHost)
	}
	if clearedLegacy == nil || clearedLegacy.MaxAge >= 0 {
		t.Fatalf("expected cleared legacy cookie on HTTPS logout, got %+v", clearedLegacy)
	}
}

func TestTrustedProxiesClientIPExtraction(t *testing.T) {
	if _, err := parseTrustedProxies("not-an-ip"); err == nil {
		t.Fatal("expected error for invalid trusted proxy IP")
	}
	if _, err := parseTrustedProxies("10.0.0.0/99"); err == nil {
		t.Fatal("expected error for invalid trusted proxy CIDR")
	}

	trusted, err := parseTrustedProxies("127.0.0.1/32, 172.16.0.0/12, 10.0.0.5")
	if err != nil {
		t.Fatalf("parseTrustedProxies: %v", err)
	}

	// Untrusted proxy list (empty) ignores proxy headers completely.
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", nil)
	req.RemoteAddr = "127.0.0.1:40000"
	req.Header.Set("CF-Connecting-IP", "198.51.100.7")
	req.Header.Set("X-Forwarded-For", "198.51.100.8")
	if got := extractClientIP(req, nil); got != "127.0.0.1" {
		t.Errorf("unset trusted proxies: got %q, want 127.0.0.1", got)
	}

	// Untrusted peer IP ignores spoofed headers even when trusted proxies are configured.
	spoofReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", nil)
	spoofReq.RemoteAddr = "203.0.113.55:40000"
	spoofReq.Header.Set("CF-Connecting-IP", "198.51.100.9")
	spoofReq.Header.Set("X-Forwarded-For", "198.51.100.10")
	if got := extractClientIP(spoofReq, trusted); got != "203.0.113.55" {
		t.Errorf("untrusted peer: got %q, want 203.0.113.55", got)
	}

	// Trusted peer prefers valid CF-Connecting-IP over X-Forwarded-For.
	cfReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", nil)
	cfReq.RemoteAddr = "172.18.0.2:40000"
	cfReq.Header.Set("CF-Connecting-IP", "198.51.100.42")
	cfReq.Header.Set("X-Forwarded-For", "192.0.2.1, 198.51.100.99")
	if got := extractClientIP(cfReq, trusted); got != "198.51.100.42" {
		t.Errorf("trusted peer with CF-Connecting-IP: got %q, want 198.51.100.42", got)
	}

	// Trusted peer parses X-Forwarded-For right-to-left, skipping trusted hops and
	// ignoring spoofed left-side entries.
	xffReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", nil)
	xffReq.RemoteAddr = "10.0.0.5:40000"
	xffReq.Header.Set("CF-Connecting-IP", "not-a-valid-ip")
	xffReq.Header.Set("X-Forwarded-For", "192.0.2.99, 198.51.100.77, 172.20.0.1")
	if got := extractClientIP(xffReq, trusted); got != "198.51.100.77" {
		t.Errorf("trusted peer XFF right-to-left: got %q, want 198.51.100.77", got)
	}

	// End-to-end: behind a trusted proxy, one client's IP lockout must not lock
	// out a different client IP sharing the same proxy peer address.
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	a, _, handler := newTestApp(t, func() time.Time { return now })
	a.trustedProxies = trusted
	if _, err := a.authService.CreateUser("bob@example.invalid", "Bob", "cobalt lantern cedar trail"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// 10 bad attempts from attacker IP 198.51.100.1 through trusted proxy 172.18.0.2
	// against different unknown accounts -> locks attacker IP.
	for i := 0; i < 10; i++ {
		body, _ := json.Marshal(map[string]string{
			"email":    fmt.Sprintf("nobody%d@example.invalid", i),
			"password": "wrong password phrase",
		})
		r := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(body))
		r.RemoteAddr = "172.18.0.2:45000"
		r.Header.Set("CF-Connecting-IP", "198.51.100.1")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attacker attempt %d: got %d, want 401", i+1, w.Code)
		}
	}

	// Attacker's 11th attempt is locked (429).
	attackerBody, _ := json.Marshal(map[string]string{"email": "bob@example.invalid", "password": "cobalt lantern cedar trail"})
	attackerReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(attackerBody))
	attackerReq.RemoteAddr = "172.18.0.2:45001"
	attackerReq.Header.Set("CF-Connecting-IP", "198.51.100.1")
	attackerRec := httptest.NewRecorder()
	handler.ServeHTTP(attackerRec, attackerReq)
	if attackerRec.Code != http.StatusTooManyRequests {
		t.Fatalf("attacker 11th attempt: got %d, want 429", attackerRec.Code)
	}

	// Legitimate user from a different IP behind the same proxy still logs in (200).
	legitReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(attackerBody))
	legitReq.RemoteAddr = "172.18.0.2:45002"
	legitReq.Header.Set("CF-Connecting-IP", "203.0.113.88")
	legitRec := httptest.NewRecorder()
	handler.ServeHTTP(legitRec, legitReq)
	if legitRec.Code != http.StatusOK {
		t.Fatalf("legit user behind same trusted proxy: got %d (%s), want 200", legitRec.Code, legitRec.Body.String())
	}
}

func TestRequestBodyLimitsAndTaskBodyValidation(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, openStageID, _, _, _, checklistID, typeID := seedWorkflowAndProject(t, db, "BodyProj")

	var taskID int
	if err := db.QueryRow(
		`INSERT INTO task (name, body, checklist, stage, type, priority) VALUES ('T1', '[]', ?, ?, ?, 'Medium') RETURNING id;`,
		checklistID, openStageID, typeID,
	).Scan(&taskID); err != nil {
		t.Fatalf("insert task: %v", err)
	}

	// 1. Auth login > 16 KiB -> 413 JSON.
	oversizedLogin := []byte(`{"email":"a@b.c","password":"` + strings.Repeat("x", 17*1024) + `"}`)
	loginReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/auth/login", bytes.NewReader(oversizedLogin))
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized login: got %d (%s), want 413", loginRec.Code, loginRec.Body.String())
	}
	if !strings.Contains(loginRec.Header().Get("Content-Type"), "application/json") {
		t.Errorf("413 login response must be JSON, got %q", loginRec.Header().Get("Content-Type"))
	}

	// 2. General /api/* > 1 MiB -> 413 JSON.
	oversizedJSON := []byte(`{"Name":"` + strings.Repeat("a", (1<<20)+1024) + `"}`)
	bigReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/task", bytes.NewReader(oversizedJSON))
	bigReq.AddCookie(cookie)
	bigRec := httptest.NewRecorder()
	handler.ServeHTTP(bigRec, bigReq)
	if bigRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized /api/task: got %d (%s), want 413", bigRec.Code, bigRec.Body.String())
	}

	// 3. PUT /api/task/body/{id} allows > 1 MiB (up to 10 MiB) valid JSON array.
	largeValidBody := []byte(`[{"type":"p","children":[{"text":"` + strings.Repeat("z", (1<<20)+4096) + `"}]}]`)
	okBodyReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("http://localhost:8000/api/task/body/%d", taskID), bytes.NewReader(largeValidBody))
	okBodyReq.AddCookie(cookie)
	okBodyRec := httptest.NewRecorder()
	handler.ServeHTTP(okBodyRec, okBodyReq)
	if okBodyRec.Code != http.StatusOK {
		t.Fatalf("1.004 MiB valid task body: got %d (%s), want 200", okBodyRec.Code, okBodyRec.Body.String())
	}

	// 4. PUT /api/task/body/{id} > 10 MiB -> 413 JSON.
	hugeBody := bytes.Repeat([]byte("a"), (10<<20)+64)
	hugeReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("http://localhost:8000/api/task/body/%d", taskID), bytes.NewReader(hugeBody))
	hugeReq.AddCookie(cookie)
	hugeRec := httptest.NewRecorder()
	handler.ServeHTTP(hugeRec, hugeReq)
	if hugeRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf(">10 MiB task body: got %d (%s), want 413", hugeRec.Code, hugeRec.Body.String())
	}

	// 5. Malformed or non-array task body rejected with 400.
	for _, bad := range []string{"", "not json", `{"type":"p"}`, `[unclosed`, `123`} {
		r := httptest.NewRequest(http.MethodPut, fmt.Sprintf("http://localhost:8000/api/task/body/%d", taskID), strings.NewReader(bad))
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("PUT task body %q: got %d, want 400", bad, w.Code)
		}
	}

	// 6. Creating task with invalid non-empty body rejected with 400.
	badCreate, _ := json.Marshal(models.ChecklistTask{
		Task: models.Task{
			Name:      "Bad body",
			Body:      `{"not":"an array"}`,
			Checklist: checklistID,
			Stage:     openStageID,
			Priority:  "Medium",
		},
	})
	createReq := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/task", bytes.NewReader(badCreate))
	createReq.AddCookie(cookie)
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/task with invalid body: got %d (%s), want 400", createRec.Code, createRec.Body.String())
	}
}

func TestBulkItemCapEnforcedAcrossServices(t *testing.T) {
	a, _, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)

	tooMany := make([]int, services.MaxBulkItems+1)
	for i := range tooMany {
		tooMany[i] = i + 1
	}

	// HTTP-level check: POST /api/task/bulk/delete with 501 IDs -> 400.
	rawIDs, _ := json.Marshal(tooMany)
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/task/bulk/delete", bytes.NewReader(rawIDs))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bulk delete 501 tasks: got %d (%s), want 400", rec.Code, rec.Body.String())
	}

	// Service-level check across every bulk/reorder service method.
	assertCap := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, services.ErrBulkLimitExceeded) {
			t.Errorf("%s: got err=%v, want ErrBulkLimitExceeded", name, err)
		}
	}

	assertCap("ProjectFolderService.Reorder", a.projectFolderService.Reorder(tooMany))
	_, err := a.taskRelationshipService.BulkCreateRelationships(1, "from", 1, tooMany)
	assertCap("TaskRelationshipService.BulkCreateRelationships", err)
	_, err = a.taskRelationshipService.BulkDeleteRelationshipTypes(tooMany)
	assertCap("TaskRelationshipService.BulkDeleteRelationshipTypes", err)
	_, err = a.taskRelationshipService.BulkUpdateBehavior(tooMany, "link")
	assertCap("TaskRelationshipService.BulkUpdateBehavior", err)
	_, err = a.taskService.BulkUpdate(tooMany, map[string]any{"Priority": "High"})
	assertCap("TaskService.BulkUpdate", err)
	_, err = a.taskService.BulkDelete(tooMany)
	assertCap("TaskService.BulkDelete", err)
	_, err = a.taskService.BulkMove(tooMany, 1, nil)
	assertCap("TaskService.BulkMove", err)
	_, err = a.taskService.BulkCopy(tooMany, nil, nil, false)
	assertCap("TaskService.BulkCopy", err)
	_, err = a.projectService.BulkUpdate(tooMany, map[string]any{"Color": "blue"})
	assertCap("ProjectService.BulkUpdate", err)
	_, err = a.projectService.BulkSetPinned(tooMany, true)
	assertCap("ProjectService.BulkSetPinned", err)
	_, err = a.projectService.BulkSetArchived(tooMany, true)
	assertCap("ProjectService.BulkSetArchived", err)
	_, err = a.projectService.BulkSetFolder(tooMany, 1)
	assertCap("ProjectService.BulkSetFolder", err)
	_, err = a.projectService.BulkDeleteProjects(tooMany)
	assertCap("ProjectService.BulkDeleteProjects", err)
	_, err = a.projectService.ReorderPinnedProjects(tooMany)
	assertCap("ProjectService.ReorderPinnedProjects", err)
	_, err = a.stageService.BulkSetType(tooMany, "doing")
	assertCap("StageService.BulkSetType", err)
	_, err = a.stageService.BulkSetColor(tooMany, "blue")
	assertCap("StageService.BulkSetColor", err)
	_, err = a.stageService.BulkSetIcon(tooMany, "circle")
	assertCap("StageService.BulkSetIcon", err)
	_, err = a.stageService.BulkDelete(tooMany, nil)
	assertCap("StageService.BulkDelete", err)
	_, err = a.stageService.BulkMoveStages(1, tooMany, nil)
	assertCap("StageService.BulkMoveStages", err)
	assertCap("StageService.ReorderStages", a.stageService.ReorderStages(1, tooMany))
	_, err = a.workflowService.BulkDeleteWorkflows(tooMany)
	assertCap("WorkflowService.BulkDeleteWorkflows", err)
	_, err = a.workflowService.BulkDuplicateWorkflows(tooMany)
	assertCap("WorkflowService.BulkDuplicateWorkflows", err)
	_, err = a.taskTypeService.BulkUpdate(tooMany, map[string]any{"Color": "blue"})
	assertCap("TaskTypeService.BulkUpdate", err)
	_, err = a.taskTypeService.BulkDelete(tooMany, nil)
	assertCap("TaskTypeService.BulkDelete", err)
	assertCap("TaskTypeCategoryService.Reorder", a.taskTypeCategoryService.Reorder(tooMany))
}

func TestBulkDeleteRelationshipTypesPreservesSystemLinks(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, openStageID, _, _, _, checklistID, typeID := seedWorkflowAndProject(t, db, "RelProj")

	var t1, t2 int
	if err := db.QueryRow(`INSERT INTO task (name, body, checklist, stage, type, priority) VALUES ('A', '[]', ?, ?, ?, 'Medium') RETURNING id;`, checklistID, openStageID, typeID).Scan(&t1); err != nil {
		t.Fatalf("insert t1: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO task (name, body, checklist, stage, type, priority) VALUES ('B', '[]', ?, ?, ?, 'Medium') RETURNING id;`, checklistID, openStageID, typeID).Scan(&t2); err != nil {
		t.Fatalf("insert t2: %v", err)
	}

	var sysTypeID int
	if err := db.QueryRow(`SELECT id FROM task_relationship_type WHERE isSystem = 1 LIMIT 1;`).Scan(&sysTypeID); err != nil {
		t.Fatalf("find system relationship type: %v", err)
	}
	customTypeID, err := a.taskRelationshipService.CreateRelationshipType("Custom From", "Custom To", "link", "link")
	if err != nil {
		t.Fatalf("create custom relationship type: %v", err)
	}
	if err := a.taskRelationshipService.CreateRelationship(t1, t2, sysTypeID); err != nil {
		t.Fatalf("create system link: %v", err)
	}
	if err := a.taskRelationshipService.CreateRelationship(t1, t2, customTypeID); err != nil {
		t.Fatalf("create custom link: %v", err)
	}

	raw, _ := json.Marshal([]int{sysTypeID, customTypeID})
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/task-relationship-type/bulk/delete", bytes.NewReader(raw))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk delete relationship types: got %d (%s), want 200", rec.Code, rec.Body.String())
	}

	var res models.BulkResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode BulkResult: %v", err)
	}
	if res.Success != 1 || res.Skipped != 1 {
		t.Fatalf("BulkResult = %+v, want Success=1 Skipped=1", res)
	}

	var sysLinks, customLinks int
	if err := db.QueryRow(`SELECT COUNT(*) FROM task_relationship WHERE relationshipType = ?;`, sysTypeID).Scan(&sysLinks); err != nil {
		t.Fatalf("count sys links: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM task_relationship WHERE relationshipType = ?;`, customTypeID).Scan(&customLinks); err != nil {
		t.Fatalf("count custom links: %v", err)
	}
	if sysLinks != 1 {
		t.Fatalf("system relationship links were erased! got %d, want 1", sysLinks)
	}
	if customLinks != 0 {
		t.Fatalf("custom relationship links should be deleted, got %d", customLinks)
	}
}

func TestBulkUpdateTaskPriorityValidationAndCoalesceDefense(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, openStageID, _, _, _, checklistID, typeID := seedWorkflowAndProject(t, db, "PrioProj")

	var taskID int
	if err := db.QueryRow(`INSERT INTO task (name, body, checklist, stage, type, priority) VALUES ('P1', '[]', ?, ?, ?, 'Medium') RETURNING id;`, checklistID, openStageID, typeID).Scan(&taskID); err != nil {
		t.Fatalf("insert task: %v", err)
	}

	// Null priority, empty priority, unknown priority, unknown/lowercase keys, bad stage/type values -> 400.
	badPayloads := []map[string]any{
		{"Priority": nil},
		{"Priority": ""},
		{"Priority": "Critical"},
		{"Priority": 123},
		{"priority": nil},
		{"priority": "Critical"},
		{"unknownField": "x"},
		{"Stage": 0},
		{"Stage": 1.5},
		{"Type": "abc"},
		{"Assignee": "Alice"},
		{"Assignee": 42},
		{"Assignees": nil},
		{"Assignees": "Alice"},
		{"Assignees": 42},
		{"Assignees": []any{42}},
		{"HasTimePlannedStart": "yes"},
		{"TimePlannedStart": "not-a-date"},
	}
	for _, changes := range badPayloads {
		raw, _ := json.Marshal(map[string]any{"ids": []int{taskID}, "changes": changes})
		req := httptest.NewRequest(http.MethodPut, "http://localhost:8000/api/task/bulk", bytes.NewReader(raw))
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("PUT /api/task/bulk changes=%v: got %d (%s), want 400", changes, rec.Code, rec.Body.String())
		}
	}

	// Valid bulk update with Priority="High" and Assignees=[] (clears assignees).
	raw, _ := json.Marshal(map[string]any{
		"ids":     []int{taskID},
		"changes": map[string]any{"Priority": "High", "Assignees": []string{}},
	})
	req := httptest.NewRequest(http.MethodPut, "http://localhost:8000/api/task/bulk", bytes.NewReader(raw))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid bulk update: got %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// Defense-in-depth: even if legacy DB has NULL priority, reads do not 500
	// and saving the task with empty Priority heals it cleanly to "Medium".
	if _, err := db.Exec(`UPDATE task SET priority = NULL WHERE id = ?;`, taskID); err != nil {
		t.Fatalf("set legacy NULL priority: %v", err)
	}
	for _, path := range []string{"/api/tasks", fmt.Sprintf("/api/task/%d", taskID)} {
		r := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+path, nil)
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s with NULL priority row: got %d (%s), want 200", path, w.Code, w.Body.String())
		}
	}
	healRaw, _ := json.Marshal(models.ChecklistTask{
		Task: models.Task{
			ID:        taskID,
			Checklist: checklistID,
			Stage:     openStageID,
			Type:      models.TaskType{ID: typeID},
			Name:      "Healed",
			Priority:  "",
		},
	})
	healReq := httptest.NewRequest(http.MethodPut, "http://localhost:8000/api/task", bytes.NewReader(healRaw))
	healReq.AddCookie(cookie)
	healRec := httptest.NewRecorder()
	handler.ServeHTTP(healRec, healReq)
	if healRec.Code != http.StatusOK {
		t.Fatalf("PUT /api/task healing legacy NULL priority: got %d (%s), want 200", healRec.Code, healRec.Body.String())
	}
	var healedPrio string
	if err := db.QueryRow(`SELECT priority FROM task WHERE id = ?;`, taskID).Scan(&healedPrio); err != nil {
		t.Fatalf("query healed priority: %v", err)
	}
	if healedPrio != "Medium" {
		t.Fatalf("healed priority = %q, want Medium", healedPrio)
	}
}

func TestWorkflowAndProjectInvariantsEnforced(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)

	wfA, openA, doingA, _, projA, clA1, typeID := seedWorkflowAndProject(t, db, "ProjA")
	wfB, openB, _, _, _, clB1, _ := seedWorkflowAndProject(t, db, "ProjB")

	var clA2 int
	if err := db.QueryRow(`INSERT INTO checklist (project, name, isDefault) VALUES (?, 'Second', 0) RETURNING id;`, projA).Scan(&clA2); err != nil {
		t.Fatalf("insert clA2: %v", err)
	}

	// 1. POST /api/task with stage from Workflow B into Checklist A1 -> 400.
	badCreate, _ := json.Marshal(models.ChecklistTask{
		Task: models.Task{
			Name:      "CrossWF",
			Checklist: clA1,
			Stage:     openB,
			Priority:  "Medium",
		},
	})
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/task", bytes.NewReader(badCreate))
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-workflow POST /api/task: got %d (%s), want 400", rec.Code, rec.Body.String())
	}

	// Create valid task in ProjA on doingA.
	var taskA int
	if err := db.QueryRow(`INSERT INTO task (name, body, checklist, stage, type, priority) VALUES ('TaskA', '[]', ?, ?, ?, 'Medium') RETURNING id;`, clA1, doingA, typeID).Scan(&taskA); err != nil {
		t.Fatalf("insert taskA: %v", err)
	}

	// 2. PUT /api/task changing stage to Workflow B -> 400.
	badUpdate, _ := json.Marshal(models.ChecklistTask{
		Task: models.Task{
			ID:        taskA,
			Name:      "TaskA",
			Checklist: clA1,
			Stage:     openB,
			Priority:  "Medium",
			Type:      models.TaskType{ID: typeID},
		},
	})
	req = httptest.NewRequest(http.MethodPut, "http://localhost:8000/api/task", bytes.NewReader(badUpdate))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-workflow PUT /api/task: got %d (%s), want 400", rec.Code, rec.Body.String())
	}

	// 2b. PUT /api/task cannot forge timeCompleted on a non-done task.
	forged := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	forgeUpdate, _ := json.Marshal(models.ChecklistTask{
		Task: models.Task{
			ID:            taskA,
			Name:          "TaskA Updated",
			Checklist:     clA1,
			Stage:         doingA,
			Priority:      "Medium",
			TimeCompleted: &forged,
			Type:          models.TaskType{ID: typeID},
		},
	})
	req = httptest.NewRequest(http.MethodPut, "http://localhost:8000/api/task", bytes.NewReader(forgeUpdate))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid PUT /api/task: got %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var tc sql.NullString
	if err := db.QueryRow(`SELECT timeCompleted FROM task WHERE id = ?;`, taskA).Scan(&tc); err != nil {
		t.Fatalf("read timeCompleted: %v", err)
	}
	if tc.Valid {
		t.Fatalf("timeCompleted was forged on non-done task: %q", tc.String)
	}

	// 3. PUT /api/task/bulk setting Stage from Workflow B -> 400.
	bulkBadStage, _ := json.Marshal(map[string]any{"ids": []int{taskA}, "changes": map[string]any{"Stage": openB}})
	req = httptest.NewRequest(http.MethodPut, "http://localhost:8000/api/task/bulk", bytes.NewReader(bulkBadStage))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-workflow bulk stage: got %d (%s), want 400", rec.Code, rec.Body.String())
	}

	// 4. PUT /api/task/bulk changing Checklist to ProjB without a Workflow B stage -> 422.
	bulkCrossCL, _ := json.Marshal(map[string]any{"ids": []int{taskA}, "changes": map[string]any{"Checklist": clB1}})
	req = httptest.NewRequest(http.MethodPut, "http://localhost:8000/api/task/bulk", bytes.NewReader(bulkCrossCL))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("cross-workflow bulk checklist without stage: got %d (%s), want 422", rec.Code, rec.Body.String())
	}

	// 5. DELETE /api/checklist/{clA2} with cross-project transferChecklistId -> 400.
	badDelCL, _ := json.Marshal(map[string]int{"transferChecklistId": clB1})
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("http://localhost:8000/api/checklist/%d", clA2), bytes.NewReader(badDelCL))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-project deleteChecklist: got %d (%s), want 400", rec.Code, rec.Body.String())
	}

	// 6. DELETE /api/stage/{doingA} with cross-workflow moveTasksTo=openB -> 400.
	badDelStage, _ := json.Marshal(map[string]int{"moveTasksTo": openB})
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("http://localhost:8000/api/stage/%d", doingA), bytes.NewReader(badDelStage))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-workflow deleteStage: got %d (%s), want 400", rec.Code, rec.Body.String())
	}

	// 6b. POST /api/stage/bulk/delete with cross-workflow mapping -> 400.
	badBulkDelStage, _ := json.Marshal(map[string]any{
		"ids":          []int{doingA},
		"taskMappings": map[string]int{fmt.Sprintf("%d", doingA): openB},
	})
	req = httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/stage/bulk/delete", bytes.NewReader(badBulkDelStage))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-workflow bulk deleteStage: got %d (%s), want 400", rec.Code, rec.Body.String())
	}

	// Same-workflow deleteStage moves taskA to openA atomically -> 200.
	goodDelStage, _ := json.Marshal(map[string]int{"moveTasksTo": openA})
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("http://localhost:8000/api/stage/%d", doingA), bytes.NewReader(goodDelStage))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("same-workflow deleteStage: got %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// 7. PUT /api/project/{projA} must NOT mutate workflow.
	projUpdate, _ := json.Marshal(models.Project{
		ID:       projA,
		Name:     "Renamed ProjA",
		Workflow: wfB,
	})
	req = httptest.NewRequest(http.MethodPut, fmt.Sprintf("http://localhost:8000/api/project/%d", projA), bytes.NewReader(projUpdate))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/project/%d: got %d (%s), want 200", projA, rec.Code, rec.Body.String())
	}
	var persistedWF int
	if err := db.QueryRow(`SELECT workflow FROM project WHERE id = ?;`, projA).Scan(&persistedWF); err != nil {
		t.Fatalf("read project workflow: %v", err)
	}
	if persistedWF != wfA {
		t.Fatalf("PUT /api/project mutated workflow to %d, want %d unchanged", persistedWF, wfA)
	}
}

func TestDatabasePermissionsAtomicRestoreAndSessionWipe(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "app.db")
	t.Setenv("AYCORN_DB", dbPath)

	db, gotPath, err := openAndMigrateDB()
	if err != nil {
		t.Fatalf("openAndMigrateDB: %v", err)
	}
	if gotPath != dbPath {
		t.Fatalf("gotPath = %q, want %q", gotPath, dbPath)
	}

	// Verify DB file permission is 0600.
	fi, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("stat dbPath: %v", err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("dbPath mode = %o, want 0600", perm)
	}

	// Seed a user and active session, then take a snapshot.
	if _, err := db.Exec(`INSERT INTO user (email, name, password_hash) VALUES ('u@example.invalid', 'U', 'hash');`); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES ('tokhash', 1, 1000, 1000, 9999999999999);`); err != nil {
		t.Fatalf("insert session: %v", err)
	}

	backupDir := resolveBackupDir(dbPath)
	if err := ensurePrivateDir(backupDir); err != nil {
		t.Fatalf("ensurePrivateDir: %v", err)
	}
	snapPath := filepath.Join(backupDir, "snap.db")
	if err := snapshot(db, snapPath); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	db.Close()

	// Check backup dir (0700) and snapshot file (0600).
	if dirInfo, err := os.Stat(backupDir); err != nil || dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("backupDir mode = %o (err=%v), want 0700", dirInfo.Mode().Perm(), err)
	}
	if snapInfo, err := os.Stat(snapPath); err != nil || snapInfo.Mode().Perm() != 0o600 {
		t.Fatalf("snapPath mode = %o (err=%v), want 0600", snapInfo.Mode().Perm(), err)
	}

	// Refuses restoring a DB onto itself.
	if err := restoreDB(dbPath, dbPath); err == nil {
		t.Fatal("expected restoreDB(dbPath, dbPath) to fail")
	}

	// Plant stale WAL/SHM sidecars beside dbPath to verify restore deletes them.
	walPath := dbPath + "-wal"
	shmPath := dbPath + "-shm"
	if err := os.WriteFile(walPath, []byte("stale-wal"), 0o644); err != nil {
		t.Fatalf("write stale wal: %v", err)
	}
	if err := os.WriteFile(shmPath, []byte("stale-shm"), 0o644); err != nil {
		t.Fatalf("write stale shm: %v", err)
	}

	if err := restoreDB(snapPath, dbPath); err != nil {
		t.Fatalf("restoreDB: %v", err)
	}

	// Stale sidecars must be gone, restored DB must be 0600.
	if _, err := os.Stat(walPath); !os.IsNotExist(err) {
		t.Errorf("stale WAL file still exists after restore")
	}
	if _, err := os.Stat(shmPath); !os.IsNotExist(err) {
		t.Errorf("stale SHM file still exists after restore")
	}
	if fi, err := os.Stat(dbPath); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("restored dbPath mode = %o (err=%v), want 0600", fi.Mode().Perm(), err)
	}

	// Restored DB must have all sessions cleared while keeping user accounts.
	restoredDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open restored DB: %v", err)
	}
	defer restoredDB.Close()

	var userCount, sessionCount int
	if err := restoredDB.QueryRow(`SELECT COUNT(*) FROM user;`).Scan(&userCount); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if err := restoredDB.QueryRow(`SELECT COUNT(*) FROM session;`).Scan(&sessionCount); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if userCount != 1 {
		t.Errorf("restored user count = %d, want 1", userCount)
	}
	if sessionCount != 0 {
		t.Errorf("restored session count = %d, want 0 (sessions must be cleared on restore)", sessionCount)
	}
}

func TestSanitizedInternalErrors(t *testing.T) {
	// 1. respondErr never leaks raw internal errors on 500.
	rec := httptest.NewRecorder()
	respondErr(rec, errors.New("sqlite3: internal secret path /var/lib/aycorn/app.db"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("respondErr 500: got %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "sqlite3") {
		t.Fatalf("respondErr leaked internal error: %q", rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != "Internal server error" {
		t.Fatalf("respondErr 500 body = %q, want 'Internal server error'", rec.Body.String())
	}

	// 2. writeJSON marshal failure returns generic 500 without type details.
	rec2 := httptest.NewRecorder()
	writeJSON(rec2, http.StatusOK, make(chan int))
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("writeJSON error: got %d, want 500", rec2.Code)
	}
	if strings.Contains(rec2.Body.String(), "chan int") {
		t.Fatalf("writeJSON leaked internal marshal error: %q", rec2.Body.String())
	}

	// 3. Malformed JSON on an API handler does not leak Go struct/type names.
	a, _, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	req := httptest.NewRequest(http.MethodPost, "http://localhost:8000/api/task", strings.NewReader(`{"Checklist":"not-an-int"}`))
	req.AddCookie(cookie)
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req)
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("malformed task JSON: got %d, want 400", rec3.Code)
	}
	if strings.Contains(rec3.Body.String(), "ChecklistTask") || strings.Contains(rec3.Body.String(), "Go struct") {
		t.Fatalf("decode error leaked Go type name: %q", rec3.Body.String())
	}
}
