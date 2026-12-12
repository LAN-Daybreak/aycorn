package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestUserThemePersistenceAndIsolation(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	a, _, handler := newTestApp(t, func() time.Time { return now })

	alice, err := a.authService.CreateUser("alice@example.invalid", "Alice", "correct horse battery staple")
	testdb.NoErr(t, err)
	bob, err := a.authService.CreateUser("bob@example.invalid", "Bob", "purple monkey dishwasher nine")
	testdb.NoErr(t, err)

	if alice.Theme != models.DefaultTheme || bob.Theme != models.DefaultTheme {
		t.Fatalf("new users should start on %q, got alice=%q bob=%q", models.DefaultTheme, alice.Theme, bob.Theme)
	}

	aliceCookie := loginTestUser(t, handler, "alice@example.invalid", "correct horse battery staple")
	bobCookie := loginTestUser(t, handler, "bob@example.invalid", "purple monkey dishwasher nine")

	putTheme := func(cookie *http.Cookie, theme, origin string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]string{"theme": theme})
		req := httptest.NewRequest(http.MethodPut, "http://localhost:8000/api/auth/theme", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	getMe := func(cookie *http.Cookie) models.User {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/auth/me", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/auth/me = %d (%s)", rec.Code, rec.Body.String())
		}
		var out authUserResponse
		testdb.NoErr(t, json.Unmarshal(rec.Body.Bytes(), &out))
		if out.User == nil {
			t.Fatal("GET /api/auth/me returned nil user")
		}
		return *out.User
	}

	// Unauthenticated and cross-origin requests are rejected.
	if rec := putTheme(nil, "kiln", "http://localhost:8000"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated PUT /api/auth/theme = %d, want 401", rec.Code)
	}
	if rec := putTheme(aliceCookie, "kiln", "https://evil.example"); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin PUT /api/auth/theme = %d, want 403", rec.Code)
	}

	// Unknown theme returns 400 without mutating the user's theme.
	if rec := putTheme(aliceCookie, "does-not-exist", "http://localhost:8000"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid theme PUT /api/auth/theme = %d, want 400", rec.Code)
	}
	if got := getMe(aliceCookie).Theme; got != models.DefaultTheme {
		t.Fatalf("alice theme changed after invalid PUT: got %q, want %q", got, models.DefaultTheme)
	}

	// Alice switches to Kiln; Bob remains on Default.
	rec := putTheme(aliceCookie, "kiln", "http://localhost:8000")
	if rec.Code != http.StatusOK {
		t.Fatalf("alice PUT /api/auth/theme = %d (%s)", rec.Code, rec.Body.String())
	}
	var updated authUserResponse
	testdb.NoErr(t, json.Unmarshal(rec.Body.Bytes(), &updated))
	if updated.User == nil || updated.User.Theme != "kiln" {
		t.Fatalf("expected updated user theme %q, got %+v", "kiln", updated.User)
	}
	if got := getMe(aliceCookie).Theme; got != "kiln" {
		t.Fatalf("alice persisted theme = %q, want %q", got, "kiln")
	}
	if got := getMe(bobCookie).Theme; got != models.DefaultTheme {
		t.Fatalf("bob theme was affected by alice: got %q, want %q", got, models.DefaultTheme)
	}

	// Bob switches to Lumen Slate independently; Alice stays on Kiln.
	if rec := putTheme(bobCookie, "lumen-slate", "http://localhost:8000"); rec.Code != http.StatusOK {
		t.Fatalf("bob PUT /api/auth/theme = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := getMe(bobCookie).Theme; got != "lumen-slate" {
		t.Fatalf("bob persisted theme = %q, want %q", got, "lumen-slate")
	}
	if got := getMe(aliceCookie).Theme; got != "kiln" {
		t.Fatalf("alice theme changed after bob update: got %q, want %q", got, "kiln")
	}

	// All shipped themes are accepted, including resetting back to default.
	for _, themeID := range []string{"lamplight-atelier", "mulberry-paper", "default"} {
		if rec := putTheme(aliceCookie, themeID, "http://localhost:8000"); rec.Code != http.StatusOK {
			t.Fatalf("PUT theme %q = %d (%s)", themeID, rec.Code, rec.Body.String())
		}
		if got := getMe(aliceCookie).Theme; got != themeID {
			t.Fatalf("alice theme after setting %q = %q", themeID, got)
		}
	}
}

// TestMigration00020PreservesExistingData verifies that upgrading a populated
// v19 database to v20 (user.theme) preserves every existing user, session,
// project, task, document, tag, and link without data loss or FK violations.
func TestMigration00020PreservesExistingData(t *testing.T) {
	db := testdb.Open(t, 19)

	// Populate representative pre-migration rows across core tables.
	testdb.MustExec(t, db,
		`INSERT INTO user (id, email, name, password_hash, created_at) VALUES
			(1, 'owner@example.invalid', 'Owner', 'hash-owner', '2026-01-01T00:00:00Z'),
			(2, 'teammate@example.invalid', 'Teammate', 'hash-teammate', '2026-01-02T00:00:00Z');`,
	)
	testdb.MustExec(t, db,
		`INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at)
		 VALUES ('tok-hash-1', 1, 1700000000000, 1700000001000, 1900000000000);`,
	)
	testdb.MustExec(t, db, `INSERT INTO workflow (id, name) VALUES (1, 'Default');`)
	testdb.MustExec(t, db, `INSERT INTO stage (id, workflow, name, type, color, icon, position) VALUES (1, 1, 'Open', 'open', 'gray', 'circle', 0);`)
	testdb.MustExec(t, db, `INSERT INTO project (id, name, workflow) VALUES (1, 'Existing Project', 1);`)
	testdb.MustExec(t, db, `INSERT INTO checklist (id, name, project, isDefault) VALUES (1, 'Main', 1, 1);`)
	testdb.MustExec(t, db, `INSERT INTO task (id, name, checklist, stage, type, priority) VALUES (1, 'Preserve me', 1, 1, 1, 'High');`)
	testdb.MustExec(t, db,
		`INSERT INTO document (id, project, title, fileName, kind, mime, fileSize, markdown)
		 VALUES (1, 1, 'Architecture Spec', 'arch.md', 'markdown', 'text/markdown', 13, '# Kept intact');`,
	)
	testdb.MustExec(t, db, `INSERT INTO document_tag (id, project, name, color) VALUES (1, 1, 'Core', 'blue');`)
	testdb.MustExec(t, db, `INSERT INTO document_tag_assignment (document, tag) VALUES (1, 1);`)
	testdb.MustExec(t, db, `INSERT INTO task_document (task, document) VALUES (1, 1);`)

	// Upgrade to latest migrations (including 00020_user_theme.sql).
	goose.SetBaseFS(migrations.Files)
	testdb.NoErr(t, goose.SetDialect("sqlite3"))
	testdb.NoErr(t, goose.Up(db, "sql"))

	// Verify zero foreign-key violations.
	fkRows, err := db.Query("PRAGMA foreign_key_check;")
	testdb.NoErr(t, err)
	defer fkRows.Close()
	if fkRows.Next() {
		t.Fatal("PRAGMA foreign_key_check reported violations after migration 00020")
	}

	// Verify all pre-existing users stayed intact and defaulted cleanly to "default".
	a := newApp(db)
	users, err := a.authService.AuthRepo.ListUsers()
	testdb.NoErr(t, err)
	if len(users) != 2 {
		t.Fatalf("expected 2 preserved users, got %d", len(users))
	}
	if users[0].Email != "owner@example.invalid" || users[0].Name != "Owner" || users[0].Theme != models.DefaultTheme {
		t.Fatalf("user 1 corrupted after migration: %+v", users[0])
	}
	if users[1].Email != "teammate@example.invalid" || users[1].Name != "Teammate" || users[1].Theme != models.DefaultTheme {
		t.Fatalf("user 2 corrupted after migration: %+v", users[1])
	}

	// Verify session, project, task, document, tag, and link rows are all still present.
	checks := map[string]int{
		"SELECT COUNT(*) FROM session WHERE token_hash = 'tok-hash-1'":                 1,
		"SELECT COUNT(*) FROM project WHERE id = 1 AND name = 'Existing Project'":      1,
		"SELECT COUNT(*) FROM task WHERE id = 1 AND name = 'Preserve me'":              1,
		"SELECT COUNT(*) FROM document WHERE id = 1 AND markdown = '# Kept intact'":    1,
		"SELECT COUNT(*) FROM document_tag_assignment WHERE document = 1 AND tag = 1":  1,
		"SELECT COUNT(*) FROM task_document WHERE task = 1 AND document = 1":           1,
	}
	for query, want := range checks {
		var got int
		testdb.NoErr(t, db.QueryRow(query).Scan(&got))
		if got != want {
			t.Fatalf("%q = %d, want %d", query, got, want)
		}
	}

	// Verify user 1 can update their theme post-migration without affecting user 2.
	updated, err := a.authService.UpdateTheme(1, "lamplight-atelier")
	testdb.NoErr(t, err)
	if updated.Theme != "lamplight-atelier" {
		t.Fatalf("updated theme = %q, want %q", updated.Theme, "lamplight-atelier")
	}
	u2, err := a.authService.AuthRepo.FindUserByID(2)
	testdb.NoErr(t, err)
	if u2.Theme != models.DefaultTheme {
		t.Fatalf("user 2 theme after user 1 update = %q, want %q", u2.Theme, models.DefaultTheme)
	}
}
