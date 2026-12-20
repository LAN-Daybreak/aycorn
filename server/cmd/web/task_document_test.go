package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

func seedTaskInDB(t *testing.T, db *sql.DB, checklistID, stageID int, name string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(
		`INSERT INTO task (name, body, checklist, stage, priority, type) VALUES (?, '[]', ?, ?, 'Medium', 1) RETURNING id;`,
		name, checklistID, stageID,
	).Scan(&id); err != nil {
		t.Fatalf("seed task %q: %v", name, err)
	}
	return id
}

func seedChecklistInDB(t *testing.T, db *sql.DB, projectID int, name string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(
		`INSERT INTO checklist (project, name, isDefault) VALUES (?, ?, 0) RETURNING id;`,
		projectID, name,
	).Scan(&id); err != nil {
		t.Fatalf("seed checklist %q: %v", name, err)
	}
	return id
}

func assertForeignKeysClean(t *testing.T, db *sql.DB) {
	t.Helper()
	rows, err := db.Query(`PRAGMA foreign_key_check;`)
	if err != nil {
		t.Fatalf("PRAGMA foreign_key_check: %v", err)
	}
	defer rows.Close()
	if rows.Next() {
		var table string
		var rowid sql.NullInt64
		var parent string
		var fkid int
		_ = rows.Scan(&table, &rowid, &parent, &fkid)
		t.Fatalf("foreign key violation: table=%s rowid=%v parent=%s fkid=%d", table, rowid, parent, fkid)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("foreign_key_check rows err: %v", err)
	}
}

func TestMigration00018FreshAndUpgrade(t *testing.T) {
	// 1. Fresh DB migrated to latest passes foreign_key_check and has task_document + indexes.
	_, freshDB, _ := newTestApp(t, nil)
	assertForeignKeysClean(t, freshDB)

	for _, idx := range []string{"idx_task_document_task", "idx_task_document_document"} {
		var name string
		if err := freshDB.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'index' AND name = ?;`, idx).Scan(&name); err != nil {
			t.Fatalf("fresh DB missing index %s: %v", idx, err)
		}
	}

	// 2. Upgraded DB: migrate to 17, seed project/task/document, then upgrade to 18.
	upgDB, err := sql.Open("sqlite", ":memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer upgDB.Close()
	upgDB.SetMaxOpenConns(1)

	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.UpTo(upgDB, "sql", 17); err != nil {
		t.Fatalf("goose UpTo 17: %v", err)
	}

	_, openStage, _, _, projID, checklistID, _ := seedWorkflowAndProject(t, upgDB, "UpgradeProj")
	taskID := seedTaskInDB(t, upgDB, checklistID, openStage, "Existing Task")
	var docID int
	if err := upgDB.QueryRow(
		`INSERT INTO document (project, title, kind, body, markdown, fileName, mime, fileSize) VALUES (?, 'Existing Doc', 'markdown', '[]', '# Hi', 'existing.md', 'text/markdown', 4) RETURNING id;`,
		projID,
	).Scan(&docID); err != nil {
		t.Fatalf("seed doc at v17: %v", err)
	}

	if err := goose.Up(upgDB, "sql"); err != nil {
		t.Fatalf("goose Up to 18: %v", err)
	}
	assertForeignKeysClean(t, upgDB)

	if _, err := upgDB.Exec(
		`INSERT INTO task_document (task, document, timeCreated) VALUES (?, ?, '2026-01-01T00:00:00Z');`,
		taskID, docID,
	); err != nil {
		t.Fatalf("insert into upgraded task_document: %v", err)
	}
	assertForeignKeysClean(t, upgDB)

	// 3. Down to 17 and back up to 18 cleanly.
	if err := goose.DownTo(upgDB, "sql", 17); err != nil {
		t.Fatalf("goose DownTo 17: %v", err)
	}
	if err := goose.Up(upgDB, "sql"); err != nil {
		t.Fatalf("goose re-Up to 18: %v", err)
	}
	assertForeignKeysClean(t, upgDB)
}

func TestTaskDocumentsLinkUnlinkImportFiltersAndCascades(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)

	_, openStageA, _, _, projA, checklistA1, _ := seedWorkflowAndProject(t, db, "TaskDocsProjA")
	_, openStageB, _, _, projB, checklistB1, _ := seedWorkflowAndProject(t, db, "TaskDocsProjB")

	taskA1 := seedTaskInDB(t, db, checklistA1, openStageA, "Implement Auth")
	taskA2 := seedTaskInDB(t, db, checklistA1, openStageA, "Write Docs")
	taskB1 := seedTaskInDB(t, db, checklistB1, openStageB, "Other Project Task")

	doJSON := func(method, path string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		if payload != nil {
			if err := json.NewEncoder(&body).Encode(payload); err != nil {
				t.Fatalf("encode %s %s: %v", method, path, err)
			}
		}
		req := httptest.NewRequest(method, "http://localhost:8000"+path, &body)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Existing GET /api/task/body/{id} and /api/task/relationships/{id} still route cleanly.
	if rec := doJSON(http.MethodGet, fmt.Sprintf("/api/task/body/%d", taskA1), nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /api/task/body/%d: got %d (%s), want 200", taskA1, rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodGet, fmt.Sprintf("/api/task/relationships/%d", taskA1), nil); rec.Code != http.StatusOK {
		t.Fatalf("GET /api/task/relationships/%d: got %d (%s), want 200", taskA1, rec.Code, rec.Body.String())
	}

	// Create documents in projA and projB.
	rec := doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/documents", projA), map[string]any{
		"title":    "Auth Spec",
		"markdown": "# Auth Spec\n\n## Token Flow",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create docA1: got %d (%s)", rec.Code, rec.Body.String())
	}
	var docA1 models.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &docA1)

	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/documents", projA), map[string]any{
		"title":    "Unlinked Guide",
		"markdown": "# Unlinked",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create docA2: got %d (%s)", rec.Code, rec.Body.String())
	}
	var docA2 models.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &docA2)

	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/documents", projB), map[string]any{
		"title":    "ProjB Spec",
		"markdown": "# Other",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create docB1: got %d (%s)", rec.Code, rec.Body.String())
	}
	var docB1 models.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &docB1)

	// Empty task document list encodes as [] (not null) and missing task returns 404.
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/task/%d/documents", taskA1), nil)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty task docs: got %d %q, want 200 []", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodGet, "/api/task/999999/documents", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing task docs: got %d, want 404", rec.Code)
	}

	// Cross-project link rejected with 400.
	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/task/%d/documents", taskA1), map[string]any{
		"documentId": docB1.ID,
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), services.ErrDocumentTaskProjectMismatch.Error()) {
		t.Fatalf("cross-project link: got %d (%s), want 400 mismatch", rec.Code, rec.Body.String())
	}
	if rec := doJSON(http.MethodPost, fmt.Sprintf("/api/task/%d/documents", taskA1), map[string]any{"documentId": 0}); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid documentId: got %d, want 400", rec.Code)
	}
	if rec := doJSON(http.MethodPost, "/api/task/999999/documents", map[string]any{"documentId": docA1.ID}); rec.Code != http.StatusNotFound {
		t.Fatalf("missing task link: got %d, want 404", rec.Code)
	}
	if rec := doJSON(http.MethodPost, fmt.Sprintf("/api/task/%d/documents", taskA1), map[string]any{"documentId": 999999}); rec.Code != http.StatusNotFound {
		t.Fatalf("missing doc link: got %d, want 404", rec.Code)
	}

	// Link docA1 to taskA1 (201) and link again idempotently (200, single row).
	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/task/%d/documents", taskA1), map[string]any{
		"documentId": docA1.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("link docA1->taskA1: got %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var linkedSummary models.DocumentSummary
	if err := json.Unmarshal(rec.Body.Bytes(), &linkedSummary); err != nil {
		t.Fatalf("decode linked summary: %v", err)
	}
	if linkedSummary.ID != docA1.ID || len(linkedSummary.LinkedTasks) != 1 || linkedSummary.LinkedTasks[0].ID != taskA1 {
		t.Fatalf("unexpected linked summary: %+v", linkedSummary)
	}

	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/task/%d/documents", taskA1), map[string]any{
		"documentId": docA1.ID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("duplicate link docA1->taskA1: got %d (%s), want 200 idempotent", rec.Code, rec.Body.String())
	}
	var linkCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM task_document WHERE task = ? AND document = ?;`, taskA1, docA1.ID).Scan(&linkCount); err != nil || linkCount != 1 {
		t.Fatalf("task_document count = %d (err=%v), want 1", linkCount, err)
	}

	// Link docA1 to taskA2 as well so docA1 has 2 linked tasks.
	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/task/%d/documents", taskA2), map[string]any{
		"documentId": docA1.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("link docA1->taskA2: got %d (%s), want 201", rec.Code, rec.Body.String())
	}

	// Atomic import onto taskA1 (.md > 1 MiB to also verify withBodyLimit, plus .pdf).
	largeMarkdown := "# Imported Runbook\n\n" + strings.Repeat("Runbook line with details.\n", 45000) // ~1.2 MiB
	importReq := newMultipartUploadReq(
		t,
		fmt.Sprintf("http://localhost:8000/api/task/%d/documents/import", taskA1),
		"file",
		"runbook.md",
		"text/markdown",
		[]byte(largeMarkdown),
	)
	importReq.AddCookie(cookie)
	importRec := httptest.NewRecorder()
	handler.ServeHTTP(importRec, importReq)
	if importRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/task/%d/documents/import (>1MiB .md): got %d (%s), want 201", taskA1, importRec.Code, importRec.Body.String())
	}
	var importedMD models.Document
	if err := json.Unmarshal(importRec.Body.Bytes(), &importedMD); err != nil {
		t.Fatalf("decode imported md: %v", err)
	}
	if importedMD.Project != projA || importedMD.Title != "runbook" || len(importedMD.LinkedTasks) != 1 || importedMD.LinkedTasks[0].ID != taskA1 {
		t.Fatalf("unexpected imported md: project=%d title=%q linkedTasks=%+v", importedMD.Project, importedMD.Title, importedMD.LinkedTasks)
	}

	pdfReq := newMultipartUploadReq(
		t,
		fmt.Sprintf("http://localhost:8000/api/task/%d/documents/import", taskA1),
		"file",
		"diagram.pdf",
		"application/pdf",
		makeMinimalPDF(),
	)
	pdfReq.AddCookie(cookie)
	pdfRec := httptest.NewRecorder()
	handler.ServeHTTP(pdfRec, pdfReq)
	if pdfRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/task/%d/documents/import (.pdf): got %d (%s), want 201", taskA1, pdfRec.Code, pdfRec.Body.String())
	}
	var importedPDF models.Document
	_ = json.Unmarshal(pdfRec.Body.Bytes(), &importedPDF)
	if importedPDF.Kind != "pdf" || len(importedPDF.LinkedTasks) != 1 || importedPDF.LinkedTasks[0].ID != taskA1 {
		t.Fatalf("unexpected imported pdf: %+v", importedPDF)
	}

	// Failed import onto missing task or unsupported file creates zero orphan documents.
	var docCountBefore int
	_ = db.QueryRow(`SELECT COUNT(*) FROM document;`).Scan(&docCountBefore)
	badReq := newMultipartUploadReq(
		t,
		fmt.Sprintf("http://localhost:8000/api/task/%d/documents/import", taskA1),
		"file",
		"bad.exe",
		"application/octet-stream",
		[]byte("MZ..."),
	)
	badReq.AddCookie(cookie)
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("bad task import: got %d, want 400", badRec.Code)
	}
	missingTaskReq := newMultipartUploadReq(
		t,
		"http://localhost:8000/api/task/999999/documents/import",
		"file",
		"notes.md",
		"text/markdown",
		[]byte("# hello"),
	)
	missingTaskReq.AddCookie(cookie)
	missingTaskRec := httptest.NewRecorder()
	handler.ServeHTTP(missingTaskRec, missingTaskReq)
	if missingTaskRec.Code != http.StatusNotFound {
		t.Fatalf("missing task import: got %d, want 404", missingTaskRec.Code)
	}
	var docCountAfter int
	_ = db.QueryRow(`SELECT COUNT(*) FROM document;`).Scan(&docCountAfter)
	if docCountAfter != docCountBefore {
		t.Fatalf("failed imports left orphan documents: before=%d after=%d", docCountBefore, docCountAfter)
	}

	// GET /api/task/{taskA1}/documents lists all 3 linked docs.
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/task/%d/documents", taskA1), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET taskA1 docs: got %d", rec.Code)
	}
	var taskA1Docs []models.DocumentSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &taskA1Docs)
	if len(taskA1Docs) != 3 {
		t.Fatalf("taskA1 docs len = %d, want 3", len(taskA1Docs))
	}

	// GET /api/project/{projA}/documents enriches linkedTasks cleanly + supports linked & taskId filters.
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents", projA), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET projA docs: got %d", rec.Code)
	}
	var allProjADocs []models.DocumentSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &allProjADocs)
	if len(allProjADocs) != 4 {
		t.Fatalf("projA docs len = %d, want 4", len(allProjADocs))
	}
	byID := map[int]models.DocumentSummary{}
	for _, d := range allProjADocs {
		if d.LinkedTasks == nil {
			t.Fatalf("doc %d has nil LinkedTasks slice (must be [] not null)", d.ID)
		}
		byID[d.ID] = d
	}
	if len(byID[docA1.ID].LinkedTasks) != 2 || byID[docA1.ID].LinkedTasks[0].ID != taskA1 || byID[docA1.ID].LinkedTasks[1].ID != taskA2 {
		t.Fatalf("docA1 linkedTasks = %+v, want [taskA1, taskA2]", byID[docA1.ID].LinkedTasks)
	}
	if len(byID[docA2.ID].LinkedTasks) != 0 {
		t.Fatalf("docA2 linkedTasks = %+v, want []", byID[docA2.ID].LinkedTasks)
	}

	// GET /api/document/{docA1} also includes linkedTasks.
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/document/%d", docA1.ID), nil)
	var fetchedDocA1 models.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &fetchedDocA1)
	if len(fetchedDocA1.LinkedTasks) != 2 {
		t.Fatalf("GET /api/document/%d linkedTasks len = %d, want 2", docA1.ID, len(fetchedDocA1.LinkedTasks))
	}

	// Filter: linked=linked, linked=unlinked, taskId=taskA2, and invalid filters.
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents?linked=linked", projA), nil)
	var linkedOnly []models.DocumentSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &linkedOnly)
	if rec.Code != http.StatusOK || len(linkedOnly) != 3 {
		t.Fatalf("linked=linked: got %d len=%d, want 200 len=3", rec.Code, len(linkedOnly))
	}

	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents?linked=unlinked", projA), nil)
	var unlinkedOnly []models.DocumentSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &unlinkedOnly)
	if rec.Code != http.StatusOK || len(unlinkedOnly) != 1 || unlinkedOnly[0].ID != docA2.ID {
		t.Fatalf("linked=unlinked: got %d %+v, want [docA2]", rec.Code, unlinkedOnly)
	}

	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents?taskId=%d", projA, taskA2), nil)
	var taskA2Filter []models.DocumentSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &taskA2Filter)
	if rec.Code != http.StatusOK || len(taskA2Filter) != 1 || taskA2Filter[0].ID != docA1.ID {
		t.Fatalf("taskId=taskA2: got %d %+v, want [docA1]", rec.Code, taskA2Filter)
	}

	if rec := doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents?linked=bogus", projA), nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid linked filter: got %d, want 400", rec.Code)
	}
	if rec := doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents?taskId=-1", projA), nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid taskId filter: got %d, want 400", rec.Code)
	}

	// DELETE unlink: 204 when linked, 404 when missing.
	if rec := doJSON(http.MethodDelete, fmt.Sprintf("/api/task/%d/documents/%d", taskA2, docA1.ID), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("unlink docA1 from taskA2: got %d, want 204", rec.Code)
	}
	if rec := doJSON(http.MethodDelete, fmt.Sprintf("/api/task/%d/documents/%d", taskA2, docA1.ID), nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unlink already-removed link: got %d, want 404", rec.Code)
	}

	// Cascade delete: deleting document removes task_document row but keeps task.
	if rec := doJSON(http.MethodDelete, fmt.Sprintf("/api/document/%d", importedPDF.ID), nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete importedPDF: got %d, want 204", rec.Code)
	}
	var remainingForPDF int
	_ = db.QueryRow(`SELECT COUNT(*) FROM task_document WHERE document = ?;`, importedPDF.ID).Scan(&remainingForPDF)
	if remainingForPDF != 0 {
		t.Fatalf("task_document rows after doc delete = %d, want 0", remainingForPDF)
	}

	// Cascade delete: deleting task removes task_document rows but keeps documents.
	if rec := doJSON(http.MethodDelete, fmt.Sprintf("/api/task/%d", taskA1), nil); rec.Code != http.StatusOK {
		t.Fatalf("delete taskA1: got %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var remainingForTask int
	_ = db.QueryRow(`SELECT COUNT(*) FROM task_document WHERE task = ?;`, taskA1).Scan(&remainingForTask)
	if remainingForTask != 0 {
		t.Fatalf("task_document rows after task delete = %d, want 0", remainingForTask)
	}
	if rec := doJSON(http.MethodGet, fmt.Sprintf("/api/document/%d", docA1.ID), nil); rec.Code != http.StatusOK {
		t.Fatalf("docA1 should survive task deletion: got %d", rec.Code)
	}

	_ = taskB1
	assertForeignKeysClean(t, db)
}

func TestTaskTransferDocumentLinksBehavior(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)

	_, openStageA, _, _, projA, checklistA1, _ := seedWorkflowAndProject(t, db, "TransferProjA")
	checklistA2 := seedChecklistInDB(t, db, projA, "Checklist A2")
	_, openStageB, _, _, projB, checklistB1, _ := seedWorkflowAndProject(t, db, "TransferProjB")

	task1 := seedTaskInDB(t, db, checklistA1, openStageA, "Moveable Task")
	task2 := seedTaskInDB(t, db, checklistA1, openStageA, "Copyable Task")

	doJSON := func(method, path string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		if payload != nil {
			_ = json.NewEncoder(&body).Encode(payload)
		}
		req := httptest.NewRequest(method, "http://localhost:8000"+path, &body)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	rec := doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/documents", projA), map[string]any{"title": "Design Doc"})
	var docA models.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &docA)

	// Link docA to both task1 and task2.
	if rec := doJSON(http.MethodPost, fmt.Sprintf("/api/task/%d/documents", task1), map[string]any{"documentId": docA.ID}); rec.Code != http.StatusCreated {
		t.Fatalf("link task1: %d", rec.Code)
	}
	if rec := doJSON(http.MethodPost, fmt.Sprintf("/api/task/%d/documents", task2), map[string]any{"documentId": docA.ID}); rec.Code != http.StatusCreated {
		t.Fatalf("link task2: %d", rec.Code)
	}

	// 1. Move task1 to another checklist in the SAME project -> link preserved.
	rec = doJSON(http.MethodPost, "/api/task/bulk/move", map[string]any{
		"ids":       []int{task1},
		"checklist": checklistA2,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("same-project move: got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/task/%d/documents", task1), nil)
	var docs []models.DocumentSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &docs)
	if len(docs) != 1 || docs[0].ID != docA.ID {
		t.Fatalf("same-project move should preserve doc link, got %+v", docs)
	}

	// 2. Move task1 to a DIFFERENT project -> stale cross-project link pruned.
	rec = doJSON(http.MethodPost, "/api/task/bulk/move", map[string]any{
		"ids":       []int{task1},
		"checklist": checklistB1,
		"stage":     openStageB,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("cross-project move: got %d (%s)", rec.Code, rec.Body.String())
	}
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/task/%d/documents", task1), nil)
	docs = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &docs)
	if len(docs) != 0 {
		t.Fatalf("cross-project move should prune stale doc links, got %+v", docs)
	}

	// 3. Copy task2 in SAME project with copyRelationships=true -> doc link copied.
	rec = doJSON(http.MethodPost, "/api/task/bulk/copy", map[string]any{
		"ids":               []int{task2},
		"copyRelationships": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("same-project copy with rels: got %d (%s)", rec.Code, rec.Body.String())
	}
	var copyRes services.BulkDuplicateResult
	_ = json.Unmarshal(rec.Body.Bytes(), &copyRes)
	if len(copyRes.NewIDs) != 1 {
		t.Fatalf("expected 1 copied task ID, got %+v", copyRes)
	}
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/task/%d/documents", copyRes.NewIDs[0]), nil)
	docs = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &docs)
	if len(docs) != 1 || docs[0].ID != docA.ID {
		t.Fatalf("same-project copy with copyRelationships=true should copy doc links, got %+v", docs)
	}

	// 4. Copy task2 in SAME project with copyRelationships=false -> doc link NOT copied.
	rec = doJSON(http.MethodPost, "/api/task/bulk/copy", map[string]any{
		"ids":               []int{task2},
		"copyRelationships": false,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("same-project copy without rels: got %d", rec.Code)
	}
	copyRes = services.BulkDuplicateResult{}
	_ = json.Unmarshal(rec.Body.Bytes(), &copyRes)
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/task/%d/documents", copyRes.NewIDs[0]), nil)
	docs = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &docs)
	if len(docs) != 0 {
		t.Fatalf("same-project copy with copyRelationships=false should not copy doc links, got %+v", docs)
	}

	// 5. Copy task2 to DIFFERENT project with copyRelationships=true -> cross-project doc link NOT created.
	rec = doJSON(http.MethodPost, "/api/task/bulk/copy", map[string]any{
		"ids":               []int{task2},
		"checklist":         checklistB1,
		"stage":             openStageB,
		"copyRelationships": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("cross-project copy: got %d (%s)", rec.Code, rec.Body.String())
	}
	copyRes = services.BulkDuplicateResult{}
	_ = json.Unmarshal(rec.Body.Bytes(), &copyRes)
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/task/%d/documents", copyRes.NewIDs[0]), nil)
	docs = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &docs)
	if len(docs) != 0 {
		t.Fatalf("cross-project copy should not create cross-project doc links, got %+v", docs)
	}

	_ = projB
	assertForeignKeysClean(t, db)
}
