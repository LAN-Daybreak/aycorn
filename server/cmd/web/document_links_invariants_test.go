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
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

// mcpToolErrorText asserts res is a tool error and returns its message.
func mcpToolErrorText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if res == nil || !res.IsError {
		t.Fatalf("expected MCP tool error, got %+v", res)
	}
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func serveJSON(t *testing.T, handler http.Handler, cookie *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func referenceTargets(t *testing.T, a *app, docID int) []int {
	t.Helper()
	links, err := a.documentLinkService.GetLinks(docID)
	if err != nil {
		t.Fatalf("get links %d: %v", docID, err)
	}
	out := []int{}
	for _, l := range links.Outgoing {
		if l.LinkType == models.DocumentLinkReferences {
			out = append(out, l.DocumentID)
		}
	}
	return out
}

func TestMCPLinkToolsReturnFriendlyValidationErrors(t *testing.T) {
	a, db, _ := newFullTestApp(t, "")
	_, _, _, _, projA, _, _ := seedWorkflowAndProject(t, db, "MCPErrProjA")
	_, _, _, _, projB, _, _ := seedWorkflowAndProject(t, db, "MCPErrProjB")
	d1, _ := a.documentService.Create(projA, "One", "[]", "# One", nil)
	d2, _ := a.documentService.Create(projA, "Two", "[]", "# Two", nil)
	d3, _ := a.documentService.Create(projA, "Three", "[]", "# Three", nil)
	dOther, _ := a.documentService.Create(projB, "Other", "[]", "# Other", nil)
	if _, _, err := a.documentLinkService.CreateLink(d1.ID, d2.ID, models.DocumentLinkSequence, ""); err != nil {
		t.Fatalf("seed sequence: %v", err)
	}

	ctx := context.Background()
	session := connectGraphMCPSession(t, a)
	call := func(name string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s transport error: %v", name, err)
		}
		return res
	}
	link := func(from, to int, linkType string) *mcp.CallToolResult {
		return call("link_documents", map[string]any{
			"from_document_id": from, "to_document_id": to, "link_type": linkType,
		})
	}

	cases := []struct {
		name string
		res  *mcp.CallToolResult
		want error
	}{
		{"invalid type", link(d1.ID, d3.ID, "nope"), services.ErrInvalidDocumentLinkType},
		{"manual references", link(d1.ID, d3.ID, "references"), services.ErrManualReferenceLinkNotAllowed},
		{"self link", link(d1.ID, d1.ID, "relates_to"), services.ErrSelfDocumentLink},
		{"cross project", link(d1.ID, dOther.ID, "relates_to"), services.ErrDocumentLinkProjectMismatch},
		{"cycle", link(d2.ID, d1.ID, "sequence"), services.ErrDocumentLinkCycle},
		{"fork", link(d1.ID, d3.ID, "sequence"), services.ErrSequenceLinkAlreadyExists},
		{"merge", link(d3.ID, d2.ID, "sequence"), services.ErrSequenceLinkAlreadyExists},
		{"bad graph filter", call("get_document_graph", map[string]any{
			"project_id": projA, "link_types": []string{"bad"},
		}), services.ErrInvalidDocumentLinkType},
	}
	for _, tc := range cases {
		if got := mcpToolErrorText(t, tc.res); got != tc.want.Error() {
			t.Errorf("%s: MCP error = %q, want %q", tc.name, got, tc.want.Error())
		}
	}

	// 'references' stays a valid graph filter even though it can't be created by hand.
	if res := call("get_document_graph", map[string]any{
		"project_id": projA, "link_types": []string{"references"},
	}); res.IsError {
		t.Fatalf("get_document_graph link_types=[references] failed: %+v", res)
	}
}

func TestDocumentLinkRESTSequenceAndReferenceRules(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, db, "SeqRulesProj")
	d1, _ := a.documentService.Create(projID, "S1", "[]", "# S1", nil)
	d2, _ := a.documentService.Create(projID, "S2", "[]", "# S2", nil)
	d3, _ := a.documentService.Create(projID, "S3", "[]", "# S3", nil)

	postLink := func(from int, body string) *httptest.ResponseRecorder {
		return serveJSON(t, handler, cookie, http.MethodPost, fmt.Sprintf("/api/document/%d/links", from), body)
	}
	expect400 := func(rec *httptest.ResponseRecorder, want error) {
		t.Helper()
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want.Error()) {
			t.Fatalf("status=%d body=%q, want 400 %q", rec.Code, rec.Body.String(), want.Error())
		}
	}

	expect400(postLink(d1.ID, fmt.Sprintf(`{"toDocumentId":%d,"linkType":"references"}`, d2.ID)), services.ErrManualReferenceLinkNotAllowed)
	expect400(postLink(d1.ID, `{"linkType":"relates_to"}`), services.ErrInvalidLinkTargetID)

	if rec := postLink(d1.ID, fmt.Sprintf(`{"toDocumentId":%d,"linkType":"sequence"}`, d2.ID)); rec.Code != http.StatusCreated {
		t.Fatalf("sequence 1->2 status=%d", rec.Code)
	}
	// Fork (d1 already has a next) and merge (d2 already has a previous) rejected.
	expect400(postLink(d1.ID, fmt.Sprintf(`{"toDocumentId":%d,"linkType":"sequence"}`, d3.ID)), services.ErrSequenceLinkAlreadyExists)
	expect400(postLink(d3.ID, fmt.Sprintf(`{"toDocumentId":%d,"linkType":"sequence"}`, d2.ID)), services.ErrSequenceLinkAlreadyExists)

	// The DB enforces the same invariant even if a caller bypasses the service.
	if _, err := db.Exec(`INSERT INTO document_link (fromDocument, toDocument, linkType) VALUES (?, ?, 'sequence');`, d1.ID, d3.ID); err == nil {
		t.Fatalf("expected partial unique index to reject a second next link")
	}

	// insertBetween=false refuses to fork when a next already exists; nothing is created.
	var docsBefore int
	_ = db.QueryRow(`SELECT COUNT(*) FROM document;`).Scan(&docsBefore)
	rec := serveJSON(t, handler, cookie, http.MethodPost, fmt.Sprintf("/api/document/%d/next-document", d1.ID), `{"insertBetween":false}`)
	expect400(rec, services.ErrSequenceLinkAlreadyExists)
	var docsAfter int
	_ = db.QueryRow(`SELECT COUNT(*) FROM document;`).Scan(&docsAfter)
	if docsAfter != docsBefore {
		t.Fatalf("rejected next-document still created a document (%d -> %d)", docsBefore, docsAfter)
	}

	// Re-posting an existing link updates its label (200) instead of ignoring it.
	first := postLink(d2.ID, fmt.Sprintf(`{"toDocumentId":%d,"linkType":"relates_to","label":"old"}`, d3.ID))
	again := postLink(d2.ID, fmt.Sprintf(`{"toDocumentId":%d,"linkType":"relates_to","label":"new"}`, d3.ID))
	var l1, l2 models.DocumentLink
	_ = json.Unmarshal(first.Body.Bytes(), &l1)
	_ = json.Unmarshal(again.Body.Bytes(), &l2)
	if first.Code != http.StatusCreated || again.Code != http.StatusOK || l2.ID != l1.ID || l2.Label != "new" {
		t.Fatalf("label upsert: first=%d %+v again=%d %+v", first.Code, l1, again.Code, l2)
	}
}

func TestSubDocumentKeepsMarkdownOnlyParentAndBuildsLinkNode(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, db, "SubDocProj")

	// A seeded/imported document: empty Plate body, content only in Markdown.
	var parentID int
	if err := db.QueryRow(
		`INSERT INTO document (project, title, kind, body, markdown, fileName, mime, fileSize)
		 VALUES (?, 'Parent', 'markdown', '[]', ?, 'parent.md', 'text/markdown', 0) RETURNING id;`,
		projID, "# Parent\n\nOriginal paragraph.\n\n- existing item",
	).Scan(&parentID); err != nil {
		t.Fatalf("seed parent: %v", err)
	}

	title := `Has ] bracket [x] \ slash`
	payload, _ := json.Marshal(map[string]string{"title": title})
	rec := serveJSON(t, handler, cookie, http.MethodPost, fmt.Sprintf("/api/document/%d/sub-document", parentID), string(payload))
	if rec.Code != http.StatusCreated {
		t.Fatalf("sub-document status=%d body=%s", rec.Code, rec.Body.String())
	}
	var child models.Document
	_ = json.Unmarshal(rec.Body.Bytes(), &child)

	parent, err := a.documentService.GetByID(parentID)
	if err != nil {
		t.Fatalf("reload parent: %v", err)
	}
	if !strings.Contains(parent.Body, "Original paragraph.") || !strings.Contains(parent.Body, "existing item") {
		t.Fatalf("parent body lost its Markdown-only content: %s", parent.Body)
	}
	if !strings.HasPrefix(parent.Markdown, "# Parent\n\nOriginal paragraph.\n\n- existing item\n- [") {
		t.Fatalf("parent markdown should append the link tightly to the list: %q", parent.Markdown)
	}

	// The appended node is a real link whose text is the exact title.
	var nodes []map[string]any
	if err := json.Unmarshal([]byte(parent.Body), &nodes); err != nil {
		t.Fatalf("decode parent body: %v", err)
	}
	last := nodes[len(nodes)-1]
	if last["listStyleType"] != "disc" {
		t.Fatalf("appended node is not a bullet: %+v", last)
	}
	var found bool
	for _, c := range last["children"].([]any) {
		node := c.(map[string]any)
		if node["type"] != "a" {
			continue
		}
		found = true
		text := node["children"].([]any)[0].(map[string]any)["text"]
		if node["url"] != fmt.Sprintf("/document/%d", child.ID) || text != title {
			t.Fatalf("link node = %+v, want url /document/%d and text %q", node, child.ID, title)
		}
	}
	if !found {
		t.Fatalf("appended node has no link: %+v", last)
	}
	if got := referenceTargets(t, a, parentID); len(got) != 1 || got[0] != child.ID {
		t.Fatalf("parent references = %v, want [%d]", got, child.ID)
	}
}

func TestWikiLinkReferencesStayCoherentAcrossCreateRenameDelete(t *testing.T) {
	a, db, _ := newTestApp(t, nil)
	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, db, "WikiProj")

	mid, _ := a.documentService.Create(projID, "Mid", "[]", "# Mid", nil)
	source, _ := a.documentService.Create(projID, "Source", "[]", "See [[Mid]] and [[Phantom]].", nil)
	if got := referenceTargets(t, a, source.ID); len(got) != 1 || got[0] != mid.ID {
		t.Fatalf("initial references = %v, want [%d]", got, mid.ID)
	}
	// Creating the missing target links it without editing the source.
	phantom, _ := a.documentService.Create(projID, "Phantom", "[]", "", nil)
	if got := referenceTargets(t, a, source.ID); len(got) != 2 {
		t.Fatalf("after creating Phantom references = %v, want [%d %d]", got, mid.ID, phantom.ID)
	}

	// Renaming the target away drops the stale link; renaming back restores it.
	renamed := "Mid Renamed"
	if _, err := a.documentService.UpdateMetadata(mid.ID, &renamed, nil, nil); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if got := referenceTargets(t, a, source.ID); len(got) != 1 || got[0] != phantom.ID {
		t.Fatalf("after rename references = %v, want [%d]", got, phantom.ID)
	}

	// Duplicate titles resolve to one document (the oldest), and deleting it
	// falls back to the remaining one.
	dupA, _ := a.documentService.Create(projID, "Dup", "[]", "", nil)
	dupB, _ := a.documentService.Create(projID, "Dup", "[]", "", nil)
	dupSource, _ := a.documentService.Create(projID, "Dup Source", "[]", "[[dup]]", nil)
	if got := referenceTargets(t, a, dupSource.ID); len(got) != 1 || got[0] != dupA.ID {
		t.Fatalf("duplicate-title references = %v, want [%d]", got, dupA.ID)
	}
	if err := a.documentService.Delete(dupA.ID); err != nil {
		t.Fatalf("delete dupA: %v", err)
	}
	if got := referenceTargets(t, a, dupSource.ID); len(got) != 1 || got[0] != dupB.ID {
		t.Fatalf("after deleting dupA references = %v, want [%d]", got, dupB.ID)
	}

	// Re-saving unchanged references neither churns ids nor burns AUTOINCREMENT values.
	var seqBefore, seqAfter int
	_ = db.QueryRow(`SELECT seq FROM sqlite_sequence WHERE name = 'document_link';`).Scan(&seqBefore)
	if _, err := a.documentService.UpdateBody(source.ID, "[]", "See [[Mid]] and [[Phantom]]. Edited."); err != nil {
		t.Fatalf("update body: %v", err)
	}
	_ = db.QueryRow(`SELECT seq FROM sqlite_sequence WHERE name = 'document_link';`).Scan(&seqAfter)
	if seqAfter != seqBefore {
		t.Fatalf("unchanged references consumed AUTOINCREMENT ids: %d -> %d", seqBefore, seqAfter)
	}
}

func TestSearchRelatedDocumentsAreDedupedAndCapped(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, db, "HubProj")

	hub, _ := a.documentService.Create(projID, "Hub Zeppelin", "[]", "# Hub", nil)
	var links []string
	for i := range 10 {
		n, _ := a.documentService.Create(projID, fmt.Sprintf("Spoke %02d", i), "[]", "", nil)
		if _, _, err := a.documentLinkService.CreateLink(hub.ID, n.ID, models.DocumentLinkRelatesTo, ""); err != nil {
			t.Fatalf("relates_to: %v", err)
		}
		if i == 0 {
			// Same neighbor via a second link type must appear only once.
			if _, _, err := a.documentLinkService.CreateLink(hub.ID, n.ID, models.DocumentLinkParentChild, ""); err != nil {
				t.Fatalf("parent_child: %v", err)
			}
		}
		links = append(links, fmt.Sprintf("[s](/document/%d)", n.ID))
	}
	if _, err := a.documentService.UpdateBody(hub.ID, "[]", "# Hub Zeppelin\n\n"+strings.Join(links, " ")); err != nil {
		t.Fatalf("hub body: %v", err)
	}

	rec := serveJSON(t, handler, cookie, http.MethodGet, fmt.Sprintf("/api/project/%d/documents/search?q=Zeppelin", projID), "")
	var hits []models.DocumentSearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &hits); err != nil || len(hits) != 1 {
		t.Fatalf("search status=%d body=%s", rec.Code, rec.Body.String())
	}
	related := hits[0].RelatedDocuments
	if len(related) != 8 || !hits[0].RelatedTruncated {
		t.Fatalf("related=%d truncated=%v, want 8 and true", len(related), hits[0].RelatedTruncated)
	}
	seen := map[int]bool{}
	for _, r := range related {
		if seen[r.DocumentID] {
			t.Fatalf("duplicate related document %d in %+v", r.DocumentID, related)
		}
		seen[r.DocumentID] = true
	}
	if related[0].LinkType != models.DocumentLinkParentChild {
		t.Fatalf("strongest link should win and sort first, got %+v", related[0])
	}
}

func TestUpgradeBackfillsReferencesFromExistingContent(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.UpTo(db, "sql", documentLinksMigration-1); err != nil {
		t.Fatalf("goose UpTo: %v", err)
	}
	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, db, "BackfillProj")
	insert := func(title, markdown string) int {
		var id int
		if err := db.QueryRow(
			`INSERT INTO document (project, title, kind, body, markdown, fileName, mime, fileSize)
			 VALUES (?, ?, 'markdown', '[]', ?, 'x.md', 'text/markdown', 0) RETURNING id;`,
			projID, title, markdown,
		).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", title, err)
		}
		return id
	}
	target := insert("Target", "# Target")
	byWiki := insert("By Wiki", "See [[target]].")
	byID := insert("By ID", fmt.Sprintf("See [t](/document/%d).", target))

	versionBefore, _ := goose.GetDBVersion(db)
	if err := goose.Up(db, "sql"); err != nil {
		t.Fatalf("goose Up: %v", err)
	}
	if err := backfillAfterMigrate(db, versionBefore); err != nil {
		t.Fatalf("backfill: %v", err)
	}
	// Running again (already-upgraded DB) is a no-op.
	if err := backfillAfterMigrate(db, documentLinksMigration); err != nil {
		t.Fatalf("second backfill: %v", err)
	}

	var n int
	if err := db.QueryRow(
		`SELECT COUNT(*) FROM document_link WHERE linkType = 'references' AND toDocument = ? AND fromDocument IN (?, ?);`,
		target, byWiki, byID,
	).Scan(&n); err != nil || n != 2 {
		t.Fatalf("backfilled references = %d (err %v), want 2", n, err)
	}
	assertForeignKeysClean(t, db)
}
