package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestDashboardExactRouteAndUnknownAPI404(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	a, _, handler := newTestApp(t, func() time.Time { return now })

	const (
		email = "routes@example.invalid"
		pw    = "red barn on maple road"
	)
	_, err := a.authService.CreateUser(email, "Routes User", pw)
	testdb.NoErr(t, err)
	cookie := loginTestUser(t, handler, email, pw)

	doReq := func(method, path string, withCookie bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://localhost:8000"+path, nil)
		if withCookie {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Exact GET /api/ still serves the dashboard JSON.
	dashRec := doReq(http.MethodGet, "/api/", true)
	if dashRec.Code != http.StatusOK {
		t.Fatalf("GET /api/ status = %d, want 200 (body=%q)", dashRec.Code, dashRec.Body.String())
	}
	var dash dashboard
	if err := json.Unmarshal(dashRec.Body.Bytes(), &dash); err != nil {
		t.Fatalf("GET /api/ returned invalid dashboard JSON: %v (body=%q)", err, dashRec.Body.String())
	}

	// Unknown /api paths must return 404 (not dashboard JSON and not SPA HTML).
	for _, path := range []string{"/api/does-not-exist", "/api/does-not-exist/nested"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := doReq(method, path, true)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s status = %d, want 404 (body=%q)", method, path, rec.Code, rec.Body.String())
			}
		}
	}

	// The mux still redirects the bare /api to the dashboard.
	if rec := doReq(http.MethodGet, "/api", true); rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "/api/" {
		t.Errorf("GET /api = %d Location=%q, want 307 to /api/", rec.Code, rec.Header().Get("Location"))
	}

	// Real routes under /api/ are unaffected by the exact dashboard pattern.
	if rec := doReq(http.MethodGet, "/api/project", true); rec.Code != http.StatusOK {
		t.Errorf("GET /api/project status = %d, want 200", rec.Code)
	}

	// Unauthenticated unknown /api/* paths still fail closed with 401.
	unauthRec := doReq(http.MethodGet, "/api/does-not-exist", false)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/does-not-exist status = %d, want 401", unauthRec.Code)
	}
}
