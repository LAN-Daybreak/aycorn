package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func seedProjectForTasks(t *testing.T, db *sql.DB) (checklistID, stageID, typeID int) {
	t.Helper()
	if err := db.QueryRow("SELECT id FROM task_type ORDER BY isDefault DESC, id ASC LIMIT 1;").Scan(&typeID); err != nil {
		t.Fatalf("lookup task_type: %v", err)
	}
	var workflowID, folderID, projectID int
	if err := db.QueryRow("INSERT INTO workflow (name) VALUES ('Test workflow') RETURNING id;").Scan(&workflowID); err != nil {
		t.Fatalf("insert workflow: %v", err)
	}
	if err := db.QueryRow(
		"INSERT INTO stage (workflow, name, color, icon, position, type) VALUES (?, 'Open', 'gray', 'circle', 0, 'open') RETURNING id;",
		workflowID,
	).Scan(&stageID); err != nil {
		t.Fatalf("insert stage: %v", err)
	}
	if err := db.QueryRow("SELECT id FROM project_folder ORDER BY isDefault DESC, id ASC LIMIT 1;").Scan(&folderID); err != nil {
		t.Fatalf("lookup folder: %v", err)
	}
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
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/assignees: got %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var body struct {
		Assignees []string `json:"assignees"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Assignees == nil {
		t.Fatalf("expected non-nil JSON array, got body=%s (err=%v)", rec.Body.String(), err)
	}
	return body.Assignees
}

func TestGetAssignees(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	a, db, handler := newTestApp(t, func() time.Time { return now })

	pw := "green cedar hill creek"
	u, err := a.authService.CreateUser("blank@example.invalid", "Temp", pw)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	_, token, _, err := a.authService.Login("203.0.113.50", "blank@example.invalid", pw)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	cookie := &http.Cookie{Name: sessionCookieName, Value: token}

	// 1. Empty sources return non-nil empty JSON array.
	if _, err := db.Exec("UPDATE user SET name = '   \t\n ' WHERE id = ?;", u.ID); err != nil {
		t.Fatalf("clear user name: %v", err)
	}
	if got := fetchAssignees(t, handler, cookie); len(got) != 0 {
		t.Fatalf("empty sources: got %v, want []", got)
	}

	// 2. Users appear sorted even with zero tasks.
	if _, err := db.Exec(
		`INSERT INTO user (email, name, password_hash) VALUES
		 ('alice@example.invalid', '  Alice Smith  ', 'unused'),
		 ('devon@example.invalid', 'devon', 'unused');`,
	); err != nil {
		t.Fatalf("insert users: %v", err)
	}
	if got, want := fetchAssignees(t, handler, cookie), []string{"Alice Smith", "devon"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("users only: got %v, want %v", got, want)
	}

	// 3. Merging tasks preserves user spelling on case collisions, trims, excludes blanks/NULLs, and sorts.
	checklistID, stageID, typeID := seedProjectForTasks(t, db)
	for _, assignee := range []any{
		"alice smith", "ALICE SMITH", "Devon",
		"Contractor Bob", "  contractor bob  ", "carol",
		"", "   ", "\t\n", nil,
	} {
		if _, err := db.Exec(
			`INSERT INTO task (name, body, checklist, stage, type, assignee, priority) VALUES ('t', '[]', ?, ?, ?, ?, 'Medium');`,
			checklistID, stageID, typeID, assignee,
		); err != nil {
			t.Fatalf("insert task assignee %v: %v", assignee, err)
		}
	}
	if got, want := fetchAssignees(t, handler, cookie), []string{"Alice Smith", "carol", "Contractor Bob", "devon"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("merged: got %v, want %v", got, want)
	}
}
