package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	"github.com/waseem-polus/aycorn/server/internal/models"
)

func TestMigration00019FTS5FreshUpgradeAndTriggers(t *testing.T) {
	// 1. Fresh DB migrated to latest passes foreign_key_check and has document_fts + triggers.
	_, freshDB, _ := newTestApp(t, nil)
	assertForeignKeysClean(t, freshDB)

	for _, name := range []string{"document_fts", "document_fts_ai", "document_fts_ad", "document_fts_au"} {
		var found string
		if err := freshDB.QueryRow(`SELECT name FROM sqlite_master WHERE name = ?;`, name).Scan(&found); err != nil {
			t.Fatalf("fresh DB missing %s: %v", name, err)
		}
	}

	// 2. Upgraded DB: migrate to 18, seed documents before FTS exists, upgrade to 19 -> backfill works!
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
	if err := goose.UpTo(upgDB, "sql", 18); err != nil {
		t.Fatalf("goose UpTo 18: %v", err)
	}

	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, upgDB, "FTSUpgradeProj")
	var docID int
	if err := upgDB.QueryRow(
		`INSERT INTO document (project, title, kind, body, markdown, fileName, mime, fileSize)
		 VALUES (?, 'Preexisting Runbook', 'markdown', '[]', '# Runbook\n\nPostgreSQL failover steps.', 'runbook.md', 'text/markdown', 38)
		 RETURNING id;`,
		projID,
	).Scan(&docID); err != nil {
		t.Fatalf("seed doc at v18: %v", err)
	}

	if err := goose.Up(upgDB, "sql"); err != nil {
		t.Fatalf("goose Up to 19: %v", err)
	}
	assertForeignKeysClean(t, upgDB)

	var matchedID int
	if err := upgDB.QueryRow(`SELECT rowid FROM document_fts WHERE document_fts MATCH 'failover';`).Scan(&matchedID); err != nil {
		t.Fatalf("backfilled FTS5 lookup failed: %v", err)
	}
	if matchedID != docID {
		t.Fatalf("backfilled FTS5 matched rowid=%d, want %d", matchedID, docID)
	}

	// Verify UPDATE trigger syncs document_fts.
	if _, err := upgDB.Exec(`UPDATE document SET markdown = '# Runbook\n\nSQLite WAL recovery steps.' WHERE id = ?;`, docID); err != nil {
		t.Fatalf("update document: %v", err)
	}
	var countOld, countNew int
	_ = upgDB.QueryRow(`SELECT COUNT(*) FROM document_fts WHERE document_fts MATCH 'failover';`).Scan(&countOld)
	_ = upgDB.QueryRow(`SELECT COUNT(*) FROM document_fts WHERE document_fts MATCH 'recovery';`).Scan(&countNew)
	if countOld != 0 || countNew != 1 {
		t.Fatalf("after update: old=%d new=%d, want 0 and 1", countOld, countNew)
	}

	// Verify FTS5 integrity check passes.
	if _, err := upgDB.Exec(`INSERT INTO document_fts(document_fts) VALUES('integrity-check');`); err != nil {
		t.Fatalf("FTS5 integrity-check failed: %v", err)
	}

	// 3. DownTo 18 and back Up to 19 cleanly.
	if err := goose.DownTo(upgDB, "sql", 18); err != nil {
		t.Fatalf("goose DownTo 18: %v", err)
	}
	if err := goose.Up(upgDB, "sql"); err != nil {
		t.Fatalf("goose re-Up to 19: %v", err)
	}
	assertForeignKeysClean(t, upgDB)
}

func TestRESTDocumentSearchEndpoint(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projA, _, _ := seedWorkflowAndProject(t, db, "SearchProjA")
	_, _, _, _, projB, _, _ := seedWorkflowAndProject(t, db, "SearchProjB")

	tagArch, err := a.documentService.CreateTag(projA, "Architecture", "blue")
	if err != nil {
		t.Fatalf("create tag: %v", err)
	}
	doc1, err := a.documentService.CreateFromMarkdown(
		projA,
		"OAuth Architecture",
		"# OAuth Architecture\n\n## PKCE Flow\n\nS256 code challenge flow.\n\n## Token Rotation\n\nRefresh rotation details.",
		"",
		[]string{"Architecture"},
		false,
		nil,
	)
	if err != nil {
		t.Fatalf("create doc1: %v", err)
	}
	doc2, err := a.documentService.CreateFromMarkdown(
		projA,
		"Legacy OAuth Notes",
		"# Legacy\n\nDeprecated implicit grant oauth flow.",
		"",
		nil,
		true,
		nil,
	)
	if err != nil {
		t.Fatalf("create doc2: %v", err)
	}
	_, err = a.documentService.CreateFromMarkdown(
		projB,
		"OAuth in Project B",
		"# Project B\n\nOAuth details.",
		"",
		nil,
		false,
		nil,
	)
	if err != nil {
		t.Fatalf("create docB: %v", err)
	}

	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Default excludes outdated and scopes strictly to projA.
	rec := get(fmt.Sprintf("/api/project/%d/documents/search?q=oauth", projA))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET search: got %d (%s)", rec.Code, rec.Body.String())
	}
	var results []models.DocumentSearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil {
		t.Fatalf("unmarshal search results: %v", err)
	}
	if len(results) != 1 || results[0].Document.ID != doc1.ID {
		t.Fatalf("expected only doc1, got %+v", results)
	}
	if len(results[0].MatchedHeadings) == 0 || results[0].MatchedHeadings[0].Slug != "oauth-architecture" {
		t.Fatalf("expected matched heading oauth-architecture, got %+v", results[0].MatchedHeadings)
	}

	// includeOutdated=true includes doc2.
	rec = get(fmt.Sprintf("/api/project/%d/documents/search?q=oauth&includeOutdated=true", projA))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET search includeOutdated: got %d", rec.Code)
	}
	results = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &results)
	if len(results) != 2 {
		t.Fatalf("expected 2 results with includeOutdated=true, got %d", len(results))
	}
	_ = doc2

	// tagIds filter narrows to tagged docs even with includeOutdated=true.
	rec = get(fmt.Sprintf("/api/project/%d/documents/search?q=oauth&includeOutdated=true&tagIds=%d", projA, tagArch.ID))
	results = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &results)
	if rec.Code != http.StatusOK || len(results) != 1 || results[0].Document.ID != doc1.ID {
		t.Fatalf("tagIds filter: got %d %+v", rec.Code, results)
	}

	// Empty q returns [] (not null).
	rec = get(fmt.Sprintf("/api/project/%d/documents/search?q=", projA))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty q: got %d %q, want 200 []", rec.Code, rec.Body.String())
	}

	// Invalid query params -> 400; missing project -> 404.
	if rec := get(fmt.Sprintf("/api/project/%d/documents/search?q=oauth&includeOutdated=maybe", projA)); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad includeOutdated: got %d, want 400", rec.Code)
	}
	if rec := get(fmt.Sprintf("/api/project/%d/documents/search?q=oauth&limit=0", projA)); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad limit: got %d, want 400", rec.Code)
	}
	if rec := get("/api/project/999999/documents/search?q=oauth"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing project: got %d, want 404", rec.Code)
	}
}

func TestMCPDocumentsEndToEndOutdatedGuardAndComplexMarkdown(t *testing.T) {
	a, db, _ := newFullTestApp(t, "")
	ts := httptest.NewServer(a.routes())
	defer ts.Close()

	user, err := a.authService.CreateUser("docs-mcp@example.com", "Docs User", "correct horse battery staple")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	pat, err := a.tokenService.CreateToken(user.ID, "Docs MCP PAT", nil)
	if err != nil {
		t.Fatalf("create PAT: %v", err)
	}

	_, openStageA, _, _, projA, checklistA, _ := seedWorkflowAndProject(t, db, "Docs MCP Project A")
	_, openStageB, _, _, projB, checklistB, _ := seedWorkflowAndProject(t, db, "Docs MCP Project B")
	taskA1 := seedTaskInDB(t, db, checklistA, openStageA, "Implement FTS5 Search")
	taskA2 := seedTaskInDB(t, db, checklistA, openStageA, "Ship MCP Doc Tools")
	taskB1 := seedTaskInDB(t, db, checklistB, openStageB, "Project B Task")

	// Seed a binary PDF document directly via service to test PDF read & edit rejection.
	pdfDoc, err := a.documentService.ImportFile(projA, "wireframe.pdf", makeMinimalPDF(), "Wireframe PDF", "", nil)
	if err != nil {
		t.Fatalf("import pdf: %v", err)
	}

	ctx := context.Background()
	client := mcp.NewClient(&mcp.Implementation{Name: "docs-test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   ts.URL + "/mcp",
		HTTPClient: &http.Client{Transport: &bearerTransport{token: pat.Token}},
	}, nil)
	if err != nil {
		t.Fatalf("MCP connect failed: %v", err)
	}
	defer session.Close()

	callTool := func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("CallTool(%s) protocol error: %v", name, err)
		}
		return res
	}

	// Verify all 9 new document tools are advertised by tools/list.
	listedTools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	toolNames := map[string]bool{}
	for _, tool := range listedTools.Tools {
		toolNames[tool.Name] = true
	}
	for _, want := range []string{
		"list_documents", "get_document", "search_documents",
		"create_document", "update_document", "delete_document",
		"link_document_to_task", "unlink_document_from_task", "list_document_tags",
	} {
		if !toolNames[want] {
			t.Fatalf("expected MCP tool %q in tools/list", want)
		}
	}

	// 1. create_document with complex Markdown (tables, Mermaid diagram, fenced bash # comments, duplicate headings) + auto-tags + task_ids.
	complexMD := strings.Join([]string{
		"# System Architecture",
		"",
		"High-level overview of Aycorn's storage and MCP architecture.",
		"",
		"## Data Flow",
		"",
		"```mermaid",
		"flowchart TD",
		"    A[Agent] --> B[/mcp]",
		"    B --> C[DocumentService]",
		"```",
		"",
		"```bash",
		"# This comment inside bash must NOT become a heading",
		"curl -H 'Authorization: Bearer ayc_...' http://localhost:8000/mcp",
		"```",
		"",
		"## Endpoints",
		"",
		"| Endpoint | Method | Notes |",
		"| --- | --- | --- |",
		"| /mcp | POST | Streamable HTTP |",
		"| /api/project/1/documents/search | GET | BM25 search |",
		"",
		"### Security",
		"",
		"Bearer tokens are SHA-256 hashed in SQLite.",
		"",
		"## Endpoints",
		"",
		"Second endpoints section to verify duplicate slugging (`endpoints-2`).",
	}, "\n")

	createRes := callTool("create_document", map[string]any{
		"project_id": projA,
		"title":      "System Architecture",
		"markdown":   complexMD,
		"file_name":  "system-arch.md",
		"tags":       []string{"Architecture", "MCP"},
		"task_ids":   []int{taskA1},
	})
	if createRes.IsError {
		t.Fatalf("create_document failed: %+v", createRes.Content)
	}
	var createdDoc struct {
		ID         int    `json:"id"`
		ProjectID  int    `json:"project_id"`
		FileName   string `json:"file_name"`
		IsOutdated bool   `json:"is_outdated"`
		Tags       []struct {
			Name  string `json:"name"`
			Color string `json:"color"`
		} `json:"tags"`
		LinkedTasks []struct {
			ID int `json:"id"`
		} `json:"linked_tasks"`
		Headings []struct {
			Level int    `json:"level"`
			Text  string `json:"text"`
			Slug  string `json:"slug"`
		} `json:"headings"`
	}
	if err := json.Unmarshal([]byte(createRes.Content[0].(*mcp.TextContent).Text), &createdDoc); err != nil {
		t.Fatalf("unmarshal create_document: %v", err)
	}
	if createdDoc.FileName != "system-arch.md" || len(createdDoc.Tags) != 2 || len(createdDoc.LinkedTasks) != 1 || createdDoc.LinkedTasks[0].ID != taskA1 {
		t.Fatalf("unexpected created document: %+v", createdDoc)
	}
	// Verify headings ignored bash # comment and deduplicated "Endpoints" -> endpoints, endpoints-2.
	gotSlugs := make([]string, len(createdDoc.Headings))
	for i, h := range createdDoc.Headings {
		gotSlugs[i] = h.Slug
	}
	wantSlugs := "system-architecture,data-flow,endpoints,security,endpoints-2"
	if strings.Join(gotSlugs, ",") != wantSlugs {
		t.Fatalf("headings slugs = %q, want %q", strings.Join(gotSlugs, ","), wantSlugs)
	}
	// Verify stored Plate JSON contains table and mermaid code_block cleanly.
	storedDoc, err := a.documentService.GetByID(createdDoc.ID)
	if err != nil {
		t.Fatalf("load stored doc: %v", err)
	}
	if !strings.Contains(storedDoc.Body, `"type":"table"`) || !strings.Contains(storedDoc.Body, `"lang":"mermaid"`) {
		t.Fatalf("expected Plate body to contain table and mermaid code_block, got: %s", storedDoc.Body)
	}

	// Cross-project task_ids in create_document fails cleanly without leaving orphans.
	crossCreate := callTool("create_document", map[string]any{
		"project_id": projA,
		"title":      "Cross Project Attempt",
		"markdown":   "# Nope",
		"task_ids":   []int{taskB1},
	})
	if !crossCreate.IsError {
		t.Fatalf("expected error for cross-project task_ids")
	}

	// Create an outdated document in projA linked to taskA1 too.
	outdatedCreate := callTool("create_document", map[string]any{
		"project_id":  projA,
		"title":       "Deprecated Auth v1",
		"markdown":    "# Deprecated Auth v1\n\nOld cookie-only MCP proposal mentioning Streamable HTTP.",
		"tags":        []string{"Legacy"},
		"is_outdated": true,
		"task_ids":    []int{taskA1},
	})
	if outdatedCreate.IsError {
		t.Fatalf("create outdated doc failed: %+v", outdatedCreate.Content)
	}
	var outdatedDoc struct {
		ID              int    `json:"id"`
		IsOutdated      bool   `json:"is_outdated"`
		OutdatedWarning string `json:"outdated_warning"`
	}
	_ = json.Unmarshal([]byte(outdatedCreate.Content[0].(*mcp.TextContent).Text), &outdatedDoc)
	if !outdatedDoc.IsOutdated || !strings.Contains(outdatedDoc.OutdatedWarning, "OUTDATED") {
		t.Fatalf("expected outdated_warning on outdated create output: %+v", outdatedDoc)
	}

	// 2. list_documents excludes outdated by default, includes with include_outdated=true + warning.
	listDefault := callTool("list_documents", map[string]any{"project_id": projA})
	if listDefault.IsError {
		t.Fatalf("list_documents failed: %+v", listDefault.Content)
	}
	var listOut struct {
		Total     int `json:"total"`
		Documents []struct {
			ID              int    `json:"id"`
			IsOutdated      bool   `json:"is_outdated"`
			OutdatedWarning string `json:"outdated_warning"`
		} `json:"documents"`
	}
	_ = json.Unmarshal([]byte(listDefault.Content[0].(*mcp.TextContent).Text), &listOut)
	if listOut.Total != 2 { // System Architecture + Wireframe PDF; outdated excluded!
		t.Fatalf("list_documents default total=%d, want 2 (excluding outdated)", listOut.Total)
	}
	for _, d := range listOut.Documents {
		if d.IsOutdated {
			t.Fatalf("outdated doc %d leaked into default list_documents", d.ID)
		}
	}

	listAll := callTool("list_documents", map[string]any{"project_id": projA, "include_outdated": true})
	_ = json.Unmarshal([]byte(listAll.Content[0].(*mcp.TextContent).Text), &listOut)
	if listOut.Total != 3 {
		t.Fatalf("list_documents include_outdated=true total=%d, want 3", listOut.Total)
	}
	sawOutdatedWarning := false
	for _, d := range listOut.Documents {
		if d.ID == outdatedDoc.ID && strings.Contains(d.OutdatedWarning, "WARNING: This document has been marked OUTDATED") {
			sawOutdatedWarning = true
		}
	}
	if !sawOutdatedWarning {
		t.Fatalf("expected outdated_warning on outdated doc in list_documents(include_outdated=true)")
	}

	// total counts every match, not just the page that limit returns.
	listOut.Documents = nil
	listPage := callTool("list_documents", map[string]any{"project_id": projA, "include_outdated": true, "limit": 1})
	_ = json.Unmarshal([]byte(listPage.Content[0].(*mcp.TextContent).Text), &listOut)
	if listOut.Total != 3 || len(listOut.Documents) != 1 {
		t.Fatalf("list_documents limit=1: total=%d len=%d, want total 3 and 1 document", listOut.Total, len(listOut.Documents))
	}

	// Filter by case-insensitive tag name + linked_task_id.
	listFiltered := callTool("list_documents", map[string]any{
		"project_id":     projA,
		"tags":           []string{"mcp"},
		"linked_task_id": taskA1,
		"kind":           "markdown",
	})
	_ = json.Unmarshal([]byte(listFiltered.Content[0].(*mcp.TextContent).Text), &listOut)
	if listOut.Total != 1 || listOut.Documents[0].ID != createdDoc.ID {
		t.Fatalf("filtered list_documents got %+v, want only createdDoc", listOut)
	}

	// 3. get_document: section_slug slicing returns ONLY the matched section + full TOC.
	secRes := callTool("get_document", map[string]any{
		"document_id":  createdDoc.ID,
		"section_slug": "endpoints",
	})
	if secRes.IsError {
		t.Fatalf("get_document section_slug failed: %+v", secRes.Content)
	}
	var getDocOut struct {
		ID              int    `json:"id"`
		Markdown        string `json:"markdown"`
		SectionSlug     string `json:"section_slug"`
		Notice          string `json:"notice"`
		IsOutdated      bool   `json:"is_outdated"`
		OutdatedWarning string `json:"outdated_warning"`
		Headings        []struct {
			Slug string `json:"slug"`
		} `json:"headings"`
	}
	_ = json.Unmarshal([]byte(secRes.Content[0].(*mcp.TextContent).Text), &getDocOut)
	if getDocOut.SectionSlug != "endpoints" || len(getDocOut.Headings) != 5 {
		t.Fatalf("unexpected section response: slug=%q headings=%d", getDocOut.SectionSlug, len(getDocOut.Headings))
	}
	if !strings.Contains(getDocOut.Markdown, "### Security") || strings.Contains(getDocOut.Markdown, "endpoints-2") || strings.Contains(getDocOut.Markdown, "flowchart TD") {
		t.Fatalf("section_slug slice leaked outside bounds:\n%s", getDocOut.Markdown)
	}

	// 4. get_document on PDF explains binary PDF and rejects section_slug.
	pdfRes := callTool("get_document", map[string]any{"document_id": pdfDoc.ID})
	if pdfRes.IsError {
		t.Fatalf("get_document pdf failed: %+v", pdfRes.Content)
	}
	getDocOut = struct {
		ID              int    `json:"id"`
		Markdown        string `json:"markdown"`
		SectionSlug     string `json:"section_slug"`
		Notice          string `json:"notice"`
		IsOutdated      bool   `json:"is_outdated"`
		OutdatedWarning string `json:"outdated_warning"`
		Headings        []struct {
			Slug string `json:"slug"`
		} `json:"headings"`
	}{}
	_ = json.Unmarshal([]byte(pdfRes.Content[0].(*mcp.TextContent).Text), &getDocOut)
	if !strings.Contains(getDocOut.Notice, "binary PDF") || getDocOut.Markdown != "" {
		t.Fatalf("unexpected PDF get_document output: %+v", getDocOut)
	}
	if badPDFSec := callTool("get_document", map[string]any{"document_id": pdfDoc.ID, "section_slug": "intro"}); !badPDFSec.IsError {
		t.Fatalf("expected error requesting section_slug on PDF")
	}

	// 5. CRITICAL Outdated Guard: get_document on outdated doc injects BOTH system notice text AND outdated_warning field!
	outdatedGetRes := callTool("get_document", map[string]any{"document_id": outdatedDoc.ID})
	if outdatedGetRes.IsError {
		t.Fatalf("get_document outdated failed: %+v", outdatedGetRes.Content)
	}
	if len(outdatedGetRes.Content) < 2 {
		t.Fatalf("expected system notice + JSON content blocks for outdated doc, got %d blocks", len(outdatedGetRes.Content))
	}
	noticeText := outdatedGetRes.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(noticeText, "WARNING: This document has been marked OUTDATED") {
		t.Fatalf("missing system notice warning in Content[0]: %q", noticeText)
	}
	var outdatedPayload struct {
		OutdatedWarning string `json:"outdated_warning"`
		IsOutdated      bool   `json:"is_outdated"`
	}
	if err := json.Unmarshal([]byte(outdatedGetRes.Content[1].(*mcp.TextContent).Text), &outdatedPayload); err != nil {
		t.Fatalf("unmarshal outdated doc JSON: %v", err)
	}
	if !outdatedPayload.IsOutdated || !strings.Contains(outdatedPayload.OutdatedWarning, "WARNING: This document has been marked OUTDATED") {
		t.Fatalf("missing outdated_warning field in JSON payload: %+v", outdatedPayload)
	}

	// 6. search_documents: excludes outdated by default, safe on nasty queries, surfaces snippet & matched_headings.
	searchDefault := callTool("search_documents", map[string]any{
		"query":      "Streamable HTTP",
		"project_id": projA,
	})
	if searchDefault.IsError {
		t.Fatalf("search_documents failed: %+v", searchDefault.Content)
	}
	var searchOut struct {
		Count   int `json:"count"`
		Results []struct {
			Document struct {
				ID              int    `json:"id"`
				IsOutdated      bool   `json:"is_outdated"`
				OutdatedWarning string `json:"outdated_warning"`
			} `json:"document"`
			Score           float64 `json:"score"`
			Snippet         string  `json:"snippet"`
			OutdatedWarning string  `json:"outdated_warning"`
			MatchedHeadings []struct {
				Slug string `json:"slug"`
			} `json:"matched_headings"`
		} `json:"results"`
	}
	_ = json.Unmarshal([]byte(searchDefault.Content[0].(*mcp.TextContent).Text), &searchOut)
	if searchOut.Count != 1 || searchOut.Results[0].Document.ID != createdDoc.ID {
		t.Fatalf("search_documents default expected only createdDoc, got %+v", searchOut)
	}
	if searchOut.Results[0].Snippet == "" || len(searchOut.Results[0].MatchedHeadings) == 0 {
		t.Fatalf("expected non-empty snippet and matched_headings, got %+v", searchOut.Results[0])
	}

	searchWithOutdated := callTool("search_documents", map[string]any{
		"query":            "Streamable HTTP",
		"project_id":       projA,
		"include_outdated": true,
	})
	searchOut.Results = nil
	_ = json.Unmarshal([]byte(searchWithOutdated.Content[0].(*mcp.TextContent).Text), &searchOut)
	if searchOut.Count != 2 {
		t.Fatalf("search_documents include_outdated=true expected 2 results, got %d", searchOut.Count)
	}
	sawSearchOutdatedWarn := false
	for _, r := range searchOut.Results {
		if r.Document.ID == outdatedDoc.ID && strings.Contains(r.OutdatedWarning, "OUTDATED") {
			sawSearchOutdatedWarn = true
		}
		if r.Document.OutdatedWarning != "" {
			t.Fatalf("outdated_warning duplicated on nested document of result %d", r.Document.ID)
		}
	}
	if !sawSearchOutdatedWarn {
		t.Fatalf("expected outdated_warning in search_documents(include_outdated=true)")
	}

	// Nasty FTS5 query via MCP never errors.
	if nastyRes := callTool("search_documents", map[string]any{"query": `title:foo "unclosed AND OR NOT -bar`}); nastyRes.IsError {
		t.Fatalf("nasty search_documents query errored: %+v", nastyRes.Content)
	}

	// 7. Enhanced get_task includes linked_documents AND outdated_documents_warning!
	getTaskRes := callTool("get_task", map[string]any{"task_id": taskA1})
	if getTaskRes.IsError {
		t.Fatalf("get_task failed: %+v", getTaskRes.Content)
	}
	var taskOut struct {
		LinkedDocuments []struct {
			ID         int    `json:"id"`
			Title      string `json:"title"`
			Kind       string `json:"kind"`
			IsOutdated bool   `json:"is_outdated"`
			Tags       []struct {
				Name string `json:"name"`
			} `json:"tags"`
		} `json:"linked_documents"`
		OutdatedDocumentsWarning string `json:"outdated_documents_warning"`
	}
	_ = json.Unmarshal([]byte(getTaskRes.Content[0].(*mcp.TextContent).Text), &taskOut)
	if len(taskOut.LinkedDocuments) != 2 {
		t.Fatalf("get_task linked_documents len = %d, want 2", len(taskOut.LinkedDocuments))
	}
	if !strings.Contains(taskOut.OutdatedDocumentsWarning, "Deprecated Auth v1") || !strings.Contains(taskOut.OutdatedDocumentsWarning, "OUTDATED") {
		t.Fatalf("expected outdated_documents_warning in get_task, got %q", taskOut.OutdatedDocumentsWarning)
	}

	// Task with zero linked docs encodes linked_documents as [] (not null) and omits warning.
	getUnlinkedTask := callTool("get_task", map[string]any{"task_id": taskA2})
	unlinkedText := getUnlinkedTask.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(unlinkedText, `"linked_documents":[]`) || strings.Contains(unlinkedText, "outdated_documents_warning") {
		t.Fatalf("unexpected get_task for task without docs: %s", unlinkedText)
	}

	// 8. update_document: append_markdown, add_tags/remove_tags, conflict checks, PDF edit rejection.
	updRes := callTool("update_document", map[string]any{
		"document_id":     createdDoc.ID,
		"append_markdown": "## Rollout Plan\n\nGradual rollout in Phase 2.2.",
		"add_tags":        []string{"Release"},
		"remove_tags":     []string{"mcp"},
	})
	if updRes.IsError {
		t.Fatalf("update_document append+tags failed: %+v", updRes.Content)
	}
	afterAppend, err := a.documentService.GetByID(createdDoc.ID)
	if err != nil {
		t.Fatalf("reload updated doc: %v", err)
	}
	if !strings.Contains(afterAppend.Markdown, "## Rollout Plan") || !strings.Contains(afterAppend.Body, "Gradual rollout") || !strings.Contains(afterAppend.Body, `"type":"table"`) {
		t.Fatalf("append_markdown did not preserve table + append markdown/body cleanly")
	}
	tagSet := map[string]bool{}
	for _, tg := range afterAppend.Tags {
		tagSet[tg.Name] = true
	}
	if !tagSet["Architecture"] || !tagSet["Release"] || tagSet["MCP"] {
		t.Fatalf("unexpected tags after add/remove: %+v", afterAppend.Tags)
	}

	// PDF rejects markdown/append_markdown edits, but allows title/is_outdated/tags updates.
	if pdfEdit := callTool("update_document", map[string]any{"document_id": pdfDoc.ID, "markdown": "# illegal"}); !pdfEdit.IsError {
		t.Fatal("expected error replacing markdown on PDF document")
	}
	if pdfAppend := callTool("update_document", map[string]any{"document_id": pdfDoc.ID, "append_markdown": "nope"}); !pdfAppend.IsError {
		t.Fatal("expected error appending markdown on PDF document")
	}
	if pdfTitleUpd := callTool("update_document", map[string]any{"document_id": pdfDoc.ID, "title": "Updated Wireframe PDF"}); pdfTitleUpd.IsError {
		t.Fatalf("expected metadata update on PDF to succeed: %+v", pdfTitleUpd.Content)
	}

	// Conflicting flags rejected.
	if conflictMD := callTool("update_document", map[string]any{"document_id": createdDoc.ID, "markdown": "a", "append_markdown": "b"}); !conflictMD.IsError {
		t.Fatal("expected error when both markdown and append_markdown provided")
	}
	if conflictTags := callTool("update_document", map[string]any{"document_id": createdDoc.ID, "tags": []string{"A"}, "add_tags": []string{"B"}}); !conflictTags.IsError {
		t.Fatal("expected error when both tags and add_tags provided")
	}

	// 9. link_document_to_task (idempotent + cross-project rejection) and unlink_document_from_task.
	link1 := callTool("link_document_to_task", map[string]any{"document_id": createdDoc.ID, "task_id": taskA2})
	if link1.IsError || !strings.Contains(link1.Content[0].(*mcp.TextContent).Text, `"created":true`) {
		t.Fatalf("link_document_to_task first call failed: %+v", link1.Content)
	}
	link2 := callTool("link_document_to_task", map[string]any{"document_id": createdDoc.ID, "task_id": taskA2})
	if link2.IsError || !strings.Contains(link2.Content[0].(*mcp.TextContent).Text, `"created":false`) {
		t.Fatalf("link_document_to_task idempotent call failed: %+v", link2.Content)
	}
	if crossLink := callTool("link_document_to_task", map[string]any{"document_id": createdDoc.ID, "task_id": taskB1}); !crossLink.IsError {
		t.Fatal("expected error linking document to task in another project")
	}

	unlink1 := callTool("unlink_document_from_task", map[string]any{"document_id": createdDoc.ID, "task_id": taskA2})
	if unlink1.IsError {
		t.Fatalf("unlink_document_from_task failed: %+v", unlink1.Content)
	}
	if unlink2 := callTool("unlink_document_from_task", map[string]any{"document_id": createdDoc.ID, "task_id": taskA2}); !unlink2.IsError {
		t.Fatal("expected not-found error unlinking already-removed link")
	}

	// 10. list_document_tags (project-scoped and global).
	if _, err := a.documentService.CreateTag(projB, "ProjectBTag", "green"); err != nil {
		t.Fatalf("create projB tag: %v", err)
	}
	tagsRes := callTool("list_document_tags", map[string]any{"project_id": projA})
	if tagsRes.IsError {
		t.Fatalf("list_document_tags failed: %+v", tagsRes.Content)
	}
	var tagsOut struct {
		Tags []struct {
			ProjectID int    `json:"project_id"`
			Name      string `json:"name"`
		} `json:"tags"`
	}
	_ = json.Unmarshal([]byte(tagsRes.Content[0].(*mcp.TextContent).Text), &tagsOut)
	if len(tagsOut.Tags) < 3 {
		t.Fatalf("expected at least 3 tags in projA, got %+v", tagsOut.Tags)
	}
	for _, tg := range tagsOut.Tags {
		if tg.ProjectID != projA {
			t.Fatalf("project-scoped list_document_tags leaked tag from project %d", tg.ProjectID)
		}
	}
	allTagsRes := callTool("list_document_tags", map[string]any{})
	if allTagsRes.IsError {
		t.Fatalf("global list_document_tags failed: %+v", allTagsRes.Content)
	}
	var allTagsOut struct {
		Tags []struct {
			ProjectID int    `json:"project_id"`
			Name      string `json:"name"`
		} `json:"tags"`
	}
	_ = json.Unmarshal([]byte(allTagsRes.Content[0].(*mcp.TextContent).Text), &allTagsOut)
	if len(allTagsOut.Tags) <= len(tagsOut.Tags) {
		t.Fatalf("expected global list_document_tags (%d) > projA tags (%d)", len(allTagsOut.Tags), len(tagsOut.Tags))
	}

	// 11. delete_document removes doc and drops it from FTS5 search.
	delRes := callTool("delete_document", map[string]any{"document_id": outdatedDoc.ID})
	if delRes.IsError {
		t.Fatalf("delete_document failed: %+v", delRes.Content)
	}
	if delAgain := callTool("delete_document", map[string]any{"document_id": outdatedDoc.ID}); !delAgain.IsError {
		t.Fatal("expected error deleting already-deleted document")
	}
	afterDelSearch := callTool("search_documents", map[string]any{
		"query":            "Deprecated",
		"project_id":       projA,
		"include_outdated": true,
	})
	searchOut.Results = nil
	_ = json.Unmarshal([]byte(afterDelSearch.Content[0].(*mcp.TextContent).Text), &searchOut)
	if searchOut.Count != 0 {
		t.Fatalf("expected deleted doc absent from FTS5 search, got %+v", searchOut)
	}

	assertForeignKeysClean(t, db)
}
