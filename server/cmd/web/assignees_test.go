package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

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

func seedTaskWithAssignee(t *testing.T, db *sql.DB, checklistID, stageID, typeID int, name string, assignee any) {
	t.Helper()
	_, err := db.Exec(
		`INSERT INTO task (name, body, checklist, stage, type, assignee, priority) VALUES (?, '[]', ?, ?, ?, ?, 'Medium');`,
		name, checklistID, stageID, typeID, assignee,
	)
	if err != nil {
		t.Fatalf("insert task %q: %v", name, err)
	}
}

func seedProjectForTasks(t *testing.T, db *sql.DB) (checklistID, stageID, typeID int) {
	t.Helper()
	if err := db.QueryRow("SELECT id FROM task_type ORDER BY isDefault DESC, id ASC LIMIT 1;").Scan(&typeID); err != nil {
		t.Fatalf("lookup task_type: %v", err)
	}
	var workflowID int
	if err := db.QueryRow("INSERT INTO workflow (name) VALUES ('Test workflow') RETURNING id;").Scan(&workflowID); err != nil {
		t.Fatalf("insert workflow: %v", err)
	}
	if err := db.QueryRow(
		"INSERT INTO stage (workflow, name, color, icon, position, type) VALUES (?, 'Open', 'gray', 'circle', 0, 'open') RETURNING id;",
		workflowID,
	).Scan(&stageID); err != nil {
		t.Fatalf("insert stage: %v", err)
	}
	var folderID int
	if err := db.QueryRow("SELECT id FROM project_folder ORDER BY isDefault DESC, id ASC LIMIT 1;").Scan(&folderID); err != nil {
		t.Fatalf("lookup folder: %v", err)
	}
	var projectID int
	if err := db.QueryRow(
		"INSERT INTO project (name, workflow, folder) VALUES ('Test Project', ?, ?) RETURNING id;",
		workflowID, folderID,
	).Scan(&projectID); err != nil {
		t.Fatalf("insert project: %v", err)
	}
	if err := db.QueryRow(
		"INSERT INTO checklist (project, name, isDefault) VALUES (?, 'Default', 1) RETURNING id;",
		projectID,
	).Scan(&checklistID); err != nil {
		t.Fatalf("insert checklist: %v", err)
	}
	return checklistID, stageID, typeID
}

func fetchAssignees(t *testing.T, handler http.Handler, cookie *http.Cookie) []string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/assignees", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/assignees: got %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var body struct {
		Assignees []string `json:"assignees"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode /api/assignees: %v (body=%s)", err, rec.Body.String())
	}
	if body.Assignees == nil {
		t.Fatalf("expected non-nil JSON array, got body=%s", rec.Body.String())
	}
	return body.Assignees
}

func TestGetAssigneesRequiresSession(t *testing.T) {
	_, _, handler := newTestApp(t, nil)

	req := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/assignees", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/assignees without session: got %d, want 401", rec.Code)
	}
}

func TestGetAssigneesUsersAppearWithZeroTasks(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	a, _, handler := newTestApp(t, func() time.Time { return now })

	pw := "green cedar hill creek"
	if _, err := a.authService.CreateUser("zara@example.invalid", "Zara", pw); err != nil {
		t.Fatalf("CreateUser Zara: %v", err)
	}
	if _, err := a.authService.CreateUser("alice@example.invalid", "Alice", pw); err != nil {
		t.Fatalf("CreateUser Alice: %v", err)
	}

	cookie := loginTestUser(t, handler, "alice@example.invalid", pw)
	got := fetchAssignees(t, handler, cookie)
	want := []string{"Alice", "Zara"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestGetAssigneesMergesDeduplicatesTrimsAndSorts(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	a, db, handler := newTestApp(t, func() time.Time { return now })

	pw := "green cedar hill creek"
	// User names: mixed case, lowercase (to prove user spelling beats
	// capitalized task spelling), trimmed spaces, and a whitespace-only user
	// inserted directly in SQL to verify empty/whitespace exclusion.
	if _, err := a.authService.CreateUser("alice@example.invalid", "  Alice Smith  ", pw); err != nil {
		t.Fatalf("CreateUser Alice: %v", err)
	}
	if _, err := a.authService.CreateUser("devon@example.invalid", "devon", pw); err != nil {
		t.Fatalf("CreateUser devon: %v", err)
	}
	if _, err := db.Exec(
		"INSERT INTO user (email, name, password_hash) VALUES ('blank@example.invalid', '   \t\n ', 'unused');",
	); err != nil {
		t.Fatalf("insert blank-name user: %v", err)
	}

	checklistID, stageID, typeID := seedProjectForTasks(t, db)
	// Case variants of existing users -> user's spelling must win.
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t1", "alice smith")
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t2", "ALICE SMITH")
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t3", "Devon")
	// Task-only assignees (including case duplicates and surrounding spaces).
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t4", "Contractor Bob")
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t5", "  contractor bob  ")
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t6", "carol")
	// Empty, whitespace-only, and NULL task assignees -> excluded.
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t7", "")
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t8", "   ")
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t9", "\t\n")
	seedTaskWithAssignee(t, db, checklistID, stageID, typeID, "t10", nil)

	cookie := loginTestUser(t, handler, "alice@example.invalid", pw)
	got := fetchAssignees(t, handler, cookie)
	want := []string{"Alice Smith", "carol", "Contractor Bob", "devon"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestGetAssigneesEmptyReturnsEmptyArray(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	a, db, handler := newTestApp(t, func() time.Time { return now })

	pw := "green cedar hill creek"
	u, err := a.authService.CreateUser("only@example.invalid", "Only", pw)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	cookie := loginTestUser(t, handler, "only@example.invalid", pw)

	// Clear the user's name in SQL so both user and task sources yield nothing.
	if _, err := db.Exec("UPDATE user SET name = '   ' WHERE id = ?;", u.ID); err != nil {
		t.Fatalf("clear user name: %v", err)
	}

	got := fetchAssignees(t, handler, cookie)
	if len(got) != 0 {
		t.Fatalf("got %v, want empty slice", got)
	}
}
