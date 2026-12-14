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

func TestMigration00020DocumentLinksFreshUpgradeAndCascade(t *testing.T) {
	// 1. Fresh DB migrated to latest passes foreign_key_check and has document_link + indexes.
	_, freshDB, _ := newTestApp(t, nil)
	assertForeignKeysClean(t, freshDB)

	for _, name := range []string{"document_link", "idx_document_link_from", "idx_document_link_to", "idx_document_link_sequence_from", "idx_document_link_sequence_to"} {
		var found string
		if err := freshDB.QueryRow(`SELECT name FROM sqlite_master WHERE name = ?;`, name).Scan(&found); err != nil {
			t.Fatalf("fresh DB missing %s: %v", name, err)
		}
	}

	// 2. Upgraded DB: migrate to 19, seed docs, upgrade to 20.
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
	if err := goose.UpTo(upgDB, "sql", 19); err != nil {
		t.Fatalf("goose UpTo 19: %v", err)
	}

	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, upgDB, "LinksUpgradeProj")
	var docA, docB int
	if err := upgDB.QueryRow(
		`INSERT INTO document (project, title, kind, body, markdown, fileName, mime, fileSize)
		 VALUES (?, 'Doc A', 'markdown', '[]', '# Doc A', 'doc-a.md', 'text/markdown', 7)
		 RETURNING id;`, projID,
	).Scan(&docA); err != nil {
		t.Fatalf("seed docA: %v", err)
	}
	if err := upgDB.QueryRow(
		`INSERT INTO document (project, title, kind, body, markdown, fileName, mime, fileSize)
		 VALUES (?, 'Doc B', 'markdown', '[]', '# Doc B', 'doc-b.md', 'text/markdown', 7)
		 RETURNING id;`, projID,
	).Scan(&docB); err != nil {
		t.Fatalf("seed docB: %v", err)
	}

	if err := goose.Up(upgDB, "sql"); err != nil {
		t.Fatalf("goose Up to 20: %v", err)
	}
	assertForeignKeysClean(t, upgDB)

	// CHECK constraint rejects self-links and invalid linkType.
	if _, err := upgDB.Exec(
		`INSERT INTO document_link (fromDocument, toDocument, linkType) VALUES (?, ?, 'relates_to');`,
		docA, docA,
	); err == nil {
		t.Fatalf("expected CHECK constraint to reject self-link")
	}
	if _, err := upgDB.Exec(
		`INSERT INTO document_link (fromDocument, toDocument, linkType) VALUES (?, ?, 'bogus');`,
		docA, docB,
	); err == nil {
		t.Fatalf("expected CHECK constraint to reject invalid linkType")
	}

	// Valid link + ON DELETE CASCADE when target document is deleted.
	if _, err := upgDB.Exec(
		`INSERT INTO document_link (fromDocument, toDocument, linkType, label) VALUES (?, ?, 'sequence', 'next');`,
		docA, docB,
	); err != nil {
		t.Fatalf("insert valid link: %v", err)
	}
	if _, err := upgDB.Exec(`DELETE FROM document WHERE id = ?;`, docB); err != nil {
		t.Fatalf("delete docB: %v", err)
	}
	var remaining int
	if err := upgDB.QueryRow(`SELECT COUNT(*) FROM document_link;`).Scan(&remaining); err != nil {
		t.Fatalf("count document_link: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected cascade delete to remove link, remaining=%d", remaining)
	}
	assertForeignKeysClean(t, upgDB)

	// 3. DownTo 19 and re-Up cleanly.
	if err := goose.DownTo(upgDB, "sql", 19); err != nil {
		t.Fatalf("goose DownTo 19: %v", err)
	}
	if err := goose.Up(upgDB, "sql"); err != nil {
		t.Fatalf("goose re-Up to 20: %v", err)
	}
	assertForeignKeysClean(t, upgDB)
}

func TestDocumentLinksRESTInvariantsAndCycles(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projA, _, _ := seedWorkflowAndProject(t, db, "GraphProjA")
	_, _, _, _, projB, _, _ := seedWorkflowAndProject(t, db, "GraphProjB")

	doc1, _ := a.documentService.Create(projA, "Alpha", "[]", "# Alpha", nil)
	doc2, _ := a.documentService.Create(projA, "Beta", "[]", "# Beta", nil)
	doc3, _ := a.documentService.Create(projA, "Gamma", "[]", "# Gamma", nil)
	docOtherProj, _ := a.documentService.Create(projB, "OtherProj", "[]", "# Other", nil)

	postLink := func(fromID, toID int, linkType, label string) *httptest.ResponseRecorder {
		body := fmt.Sprintf(`{"toDocumentId":%d,"linkType":%q,"label":%q}`, toID, linkType, label)
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/document/%d/links", fromID), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// Self-link rejected with 400.
	if rec := postLink(doc1.ID, doc1.ID, "relates_to", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("self-link status = %d, want 400", rec.Code)
	}

	// Cross-project link rejected with 400.
	if rec := postLink(doc1.ID, docOtherProj.ID, "relates_to", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("cross-project link status = %d, want 400", rec.Code)
	}

	// Invalid linkType rejected with 400.
	if rec := postLink(doc1.ID, doc2.ID, "unknown", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid linkType status = %d, want 400", rec.Code)
	}

	// Create sequence chain doc1 -> doc2 -> doc3; verify 201 then 200 idempotent.
	rec := postLink(doc1.ID, doc2.ID, "sequence", "step 2")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sequence 1->2 status = %d body=%s", rec.Code, rec.Body.String())
	}
	var createdLink models.DocumentLink
	if err := json.Unmarshal(rec.Body.Bytes(), &createdLink); err != nil {
		t.Fatalf("decode link: %v", err)
	}
	recDup := postLink(doc1.ID, doc2.ID, "sequence", "step 2")
	if recDup.Code != http.StatusOK {
		t.Fatalf("idempotent sequence 1->2 status = %d, want 200", recDup.Code)
	}

	if rec := postLink(doc2.ID, doc3.ID, "sequence", ""); rec.Code != http.StatusCreated {
		t.Fatalf("create sequence 2->3 status = %d", rec.Code)
	}

	// Sequence cycles rejected (3->1 and 2->1).
	if rec := postLink(doc3.ID, doc1.ID, "sequence", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("sequence 3->1 cycle status = %d, want 400", rec.Code)
	}
	if rec := postLink(doc2.ID, doc1.ID, "sequence", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("sequence 2->1 cycle status = %d, want 400", rec.Code)
	}

	// Parent-child hierarchy doc1 -> doc2 -> doc3; cycle 3->1 rejected.
	if rec := postLink(doc1.ID, doc2.ID, "parent_child", ""); rec.Code != http.StatusCreated {
		t.Fatalf("parent_child 1->2 status = %d", rec.Code)
	}
	if rec := postLink(doc2.ID, doc3.ID, "parent_child", ""); rec.Code != http.StatusCreated {
		t.Fatalf("parent_child 2->3 status = %d", rec.Code)
	}
	if rec := postLink(doc3.ID, doc1.ID, "parent_child", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("parent_child 3->1 cycle status = %d, want 400", rec.Code)
	}

	// Bidirectional relates_to allowed.
	if rec := postLink(doc1.ID, doc3.ID, "relates_to", "context"); rec.Code != http.StatusCreated {
		t.Fatalf("relates_to 1->3 status = %d", rec.Code)
	}
	if rec := postLink(doc3.ID, doc1.ID, "relates_to", "back"); rec.Code != http.StatusCreated {
		t.Fatalf("relates_to 3->1 status = %d", rec.Code)
	}

	// GET /api/document/{doc2}/links returns grouped neighbors.
	getLinksReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/document/%d/links", doc2.ID), nil)
	getLinksReq.AddCookie(cookie)
	getLinksRec := httptest.NewRecorder()
	handler.ServeHTTP(getLinksRec, getLinksReq)
	if getLinksRec.Code != http.StatusOK {
		t.Fatalf("GET links status = %d body=%s", getLinksRec.Code, getLinksRec.Body.String())
	}
	var linksView models.DocumentLinksView
	if err := json.Unmarshal(getLinksRec.Body.Bytes(), &linksView); err != nil {
		t.Fatalf("decode links view: %v", err)
	}
	if len(linksView.Previous) != 1 || linksView.Previous[0].DocumentID != doc1.ID {
		t.Fatalf("expected previous=[%d], got %+v", doc1.ID, linksView.Previous)
	}
	if len(linksView.Next) != 1 || linksView.Next[0].DocumentID != doc3.ID {
		t.Fatalf("expected next=[%d], got %+v", doc3.ID, linksView.Next)
	}
	if len(linksView.Parents) != 1 || linksView.Parents[0].DocumentID != doc1.ID {
		t.Fatalf("expected parents=[%d], got %+v", doc1.ID, linksView.Parents)
	}
	if len(linksView.SubDocuments) != 1 || linksView.SubDocuments[0].DocumentID != doc3.ID {
		t.Fatalf("expected subDocuments=[%d], got %+v", doc3.ID, linksView.SubDocuments)
	}

	// DELETE /api/document/link/{linkId} -> 204, then 404.
	delReq := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/document/link/%d", createdLink.ID), nil)
	delReq.AddCookie(cookie)
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete link status = %d, want 204", delRec.Code)
	}
	delRec2 := httptest.NewRecorder()
	handler.ServeHTTP(delRec2, delReq)
	if delRec2.Code != http.StatusNotFound {
		t.Fatalf("repeat delete link status = %d, want 404", delRec2.Code)
	}
}

func TestDocumentSubDocumentAndNextInChainAtomic(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, db, "ChainSubProj")

	parent, err := a.documentService.Create(projID, "System Overview", "[]", "# System Overview\n\nCore architecture.", nil)
	if err != nil {
		t.Fatalf("create parent: %v", err)
	}

	// 1. Create sub-document with default insertReference=true.
	subReq := httptest.NewRequest(
		http.MethodPost,
		fmt.Sprintf("/api/document/%d/sub-document", parent.ID),
		strings.NewReader(`{"title":"Auth Subsystem"}`),
	)
	subReq.Header.Set("Content-Type", "application/json")
	subReq.AddCookie(cookie)
	subRec := httptest.NewRecorder()
	handler.ServeHTTP(subRec, subReq)
	if subRec.Code != http.StatusCreated {
		t.Fatalf("create sub-doc status = %d body=%s", subRec.Code, subRec.Body.String())
	}
	var child models.Document
	if err := json.Unmarshal(subRec.Body.Bytes(), &child); err != nil {
		t.Fatalf("decode child: %v", err)
	}
	if child.Title != "Auth Subsystem" || child.Project != projID {
		t.Fatalf("unexpected child doc: %+v", child)
	}

	// Verify parent's markdown and Plate body received the reference link AND references edge was synced.
	updatedParent, err := a.documentService.GetByID(parent.ID)
	if err != nil {
		t.Fatalf("reload parent: %v", err)
	}
	wantRef := fmt.Sprintf("- [Auth Subsystem](/document/%d)", child.ID)
	if !strings.Contains(updatedParent.Markdown, wantRef) {
		t.Fatalf("parent markdown missing %q: %q", wantRef, updatedParent.Markdown)
	}
	if !strings.Contains(updatedParent.Body, fmt.Sprintf("/document/%d", child.ID)) {
		t.Fatalf("parent Plate body missing child link: %q", updatedParent.Body)
	}
	parentLinks, err := a.documentLinkService.GetLinks(parent.ID)
	if err != nil {
		t.Fatalf("get parent links: %v", err)
	}
	if len(parentLinks.SubDocuments) != 1 || parentLinks.SubDocuments[0].DocumentID != child.ID {
		t.Fatalf("expected parent_child link to child %d, got %+v", child.ID, parentLinks.SubDocuments)
	}
	if len(parentLinks.Outgoing) != 1 || parentLinks.Outgoing[0].LinkType != models.DocumentLinkReferences || parentLinks.Outgoing[0].DocumentID != child.ID {
		t.Fatalf("expected auto-synced reference link to child %d, got %+v", child.ID, parentLinks.Outgoing)
	}

	// 2. Create next document in chain: parent -> step2, then splice parent -> step1_5 -> step2!
	postNext := func(fromID int, payload string) models.Document {
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/document/%d/next-document", fromID), strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("next-document status = %d body=%s", rec.Code, rec.Body.String())
		}
		var doc models.Document
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("decode next doc: %v", err)
		}
		return doc
	}

	step2 := postNext(parent.ID, `{"title":"Step 2"}`)
	step15 := postNext(parent.ID, `{"title":"Step 1.5"}`) // default insertBetween=true splices!

	pLinks, _ := a.documentLinkService.GetLinks(parent.ID)
	if len(pLinks.Next) != 1 || pLinks.Next[0].DocumentID != step15.ID {
		t.Fatalf("expected spliced parent->step1.5 (%d), got %+v", step15.ID, pLinks.Next)
	}
	midLinks, _ := a.documentLinkService.GetLinks(step15.ID)
	if len(midLinks.Previous) != 1 || midLinks.Previous[0].DocumentID != parent.ID {
		t.Fatalf("expected step1.5 prev=parent (%d), got %+v", parent.ID, midLinks.Previous)
	}
	if len(midLinks.Next) != 1 || midLinks.Next[0].DocumentID != step2.ID {
		t.Fatalf("expected step1.5 next=step2 (%d), got %+v", step2.ID, midLinks.Next)
	}
}

func TestDocumentAutoSyncReferencesOnSave(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projA, _, _ := seedWorkflowAndProject(t, db, "RefSyncProjA")
	_, _, _, _, projB, _, _ := seedWorkflowAndProject(t, db, "RefSyncProjB")

	targetByID, _ := a.documentService.Create(projA, "Target By ID", "[]", "# Target", nil)
	targetByWiki, _ := a.documentService.Create(projA, "Deployment Runbook", "[]", "# Runbook", nil)
	otherProjDoc, _ := a.documentService.Create(projB, "External Doc", "[]", "# External", nil)
	source, _ := a.documentService.Create(projA, "Hub Doc", "[]", "# Hub", nil)

	// Add a manual relates_to link to ensure auto-sync never deletes manual links.
	if _, _, err := a.documentLinkService.CreateLink(source.ID, targetByID.ID, models.DocumentLinkRelatesTo, "manual"); err != nil {
		t.Fatalf("create manual relates_to: %v", err)
	}

	md := fmt.Sprintf(
		"See [Target](/document/%d#top), [[deployment runbook]], self [Me](/document/%d), "+
			"cross [Other](/document/%d), missing [Nope](/document/999999), "+
			"`/document/%d` in inline code, and:\n```\n/document/%d\n[[External Doc]]\n```",
		targetByID.ID, source.ID, otherProjDoc.ID, otherProjDoc.ID, otherProjDoc.ID,
	)
	putPayload, _ := json.Marshal(map[string]any{
		"body":     []any{},
		"markdown": md,
	})
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/document/%d/body", source.ID), strings.NewReader(string(putPayload)))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT body status = %d body=%s", rec.Code, rec.Body.String())
	}

	links, err := a.documentLinkService.GetLinks(source.ID)
	if err != nil {
		t.Fatalf("get links: %v", err)
	}
	var refTargets []int
	var manualCount int
	for _, out := range links.Outgoing {
		if out.LinkType == models.DocumentLinkReferences {
			refTargets = append(refTargets, out.DocumentID)
		} else if out.LinkType == models.DocumentLinkRelatesTo {
			manualCount++
		}
	}
	if len(refTargets) != 2 {
		t.Fatalf("expected 2 auto-synced references (id + wiki), got %v", refTargets)
	}
	if manualCount != 1 {
		t.Fatalf("expected manual relates_to link preserved, got %d", manualCount)
	}

	// Updating body to remove wiki-link removes stale reference cleanly.
	putPayload2, _ := json.Marshal(map[string]any{
		"body":     []any{},
		"markdown": fmt.Sprintf("Only [Target](/document/%d) remains.", targetByID.ID),
	})
	req2 := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/document/%d/body", source.ID), strings.NewReader(string(putPayload2)))
	req2.Header.Set("Content-Type", "application/json")
	req2.AddCookie(cookie)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second PUT body status = %d", rec2.Code)
	}

	links2, _ := a.documentLinkService.GetLinks(source.ID)
	refTargets2 := []int{}
	for _, out := range links2.Outgoing {
		if out.LinkType == models.DocumentLinkReferences {
			refTargets2 = append(refTargets2, out.DocumentID)
		}
	}
	if len(refTargets2) != 1 || refTargets2[0] != targetByID.ID {
		t.Fatalf("expected only targetByID (%d) reference after removal, got %v (wiki was %d)", targetByID.ID, refTargets2, targetByWiki.ID)
	}
}

func TestDocumentGraphEndpointAndGraphEnrichedSearch(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, db, "GraphSearchProj")

	tagArch, _ := a.documentService.CreateTag(projID, "Arch", "blue")
	docHub, _ := a.documentService.CreateFromMarkdown(
		projID, "GraphQL Gateway", "# GraphQL Gateway\n\nFederation architecture.", "", []string{"Arch"}, false, nil,
	)
	docChild, _ := a.documentService.CreateFromMarkdown(
		projID, "Schema Registry", "# Schema Registry\n\nSubgraph schema validation.", "", []string{"Arch"}, false, nil,
	)
	docOld, _ := a.documentService.CreateFromMarkdown(
		projID, "Legacy REST Notes", "# Legacy REST\n\nOld gateway notes.", "", nil, true, nil,
	)

	_, _, _ = a.documentLinkService.CreateLink(docHub.ID, docChild.ID, models.DocumentLinkParentChild, "")
	_, _, _ = a.documentLinkService.CreateLink(docHub.ID, docOld.ID, models.DocumentLinkRelatesTo, "replaces")

	// 1. Default graph excludes outdated docOld AND has NO dangling edge to docOld.
	graphReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/project/%d/documents/graph", projID), nil)
	graphReq.AddCookie(cookie)
	graphRec := httptest.NewRecorder()
	handler.ServeHTTP(graphRec, graphReq)
	if graphRec.Code != http.StatusOK {
		t.Fatalf("GET graph status = %d body=%s", graphRec.Code, graphRec.Body.String())
	}
	var g models.DocumentGraph
	if err := json.Unmarshal(graphRec.Body.Bytes(), &g); err != nil {
		t.Fatalf("decode graph: %v", err)
	}
	if len(g.Nodes) != 2 || len(g.Edges) != 1 {
		t.Fatalf("default graph nodes=%d edges=%d, want 2 nodes and 1 edge (no dangling edge)", len(g.Nodes), len(g.Edges))
	}

	// 2. includeOutdated=true includes docOld and both edges; linkTypes=relates_to filters edges.
	graphReq2 := httptest.NewRequest(
		http.MethodGet,
		fmt.Sprintf("/api/project/%d/documents/graph?includeOutdated=true&linkTypes=relates_to", projID),
		nil,
	)
	graphReq2.AddCookie(cookie)
	graphRec2 := httptest.NewRecorder()
	handler.ServeHTTP(graphRec2, graphReq2)
	if graphRec2.Code != http.StatusOK {
		t.Fatalf("GET graph filtered status = %d", graphRec2.Code)
	}
	var g2 models.DocumentGraph
	_ = json.Unmarshal(graphRec2.Body.Bytes(), &g2)
	if len(g2.Nodes) != 3 || len(g2.Edges) != 1 || g2.Edges[0].LinkType != models.DocumentLinkRelatesTo {
		t.Fatalf("filtered graph nodes=%d edges=%+v, want 3 nodes and 1 relates_to edge", len(g2.Nodes), g2.Edges)
	}

	// tagIds filter works cleanly.
	graphReq3 := httptest.NewRequest(
		http.MethodGet,
		fmt.Sprintf("/api/project/%d/documents/graph?includeOutdated=true&tagIds=%d", projID, tagArch.ID),
		nil,
	)
	graphReq3.AddCookie(cookie)
	graphRec3 := httptest.NewRecorder()
	handler.ServeHTTP(graphRec3, graphReq3)
	var g3 models.DocumentGraph
	_ = json.Unmarshal(graphRec3.Body.Bytes(), &g3)
	if len(g3.Nodes) != 2 || len(g3.Edges) != 1 {
		t.Fatalf("tag-filtered graph nodes=%d edges=%d, want 2 and 1", len(g3.Nodes), len(g3.Edges))
	}

	// 3. Graph-enriched search returns relatedDocuments (excluding outdated by default).
	searchReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/project/%d/documents/search?q=Federation", projID), nil)
	searchReq.AddCookie(cookie)
	searchRec := httptest.NewRecorder()
	handler.ServeHTTP(searchRec, searchReq)
	if searchRec.Code != http.StatusOK {
		t.Fatalf("search status = %d body=%s", searchRec.Code, searchRec.Body.String())
	}
	var hits []models.DocumentSearchResult
	if err := json.Unmarshal(searchRec.Body.Bytes(), &hits); err != nil {
		t.Fatalf("decode search hits: %v", err)
	}
	if len(hits) != 1 || hits[0].Document.ID != docHub.ID {
		t.Fatalf("expected 1 hit for docHub, got %+v", hits)
	}
	if len(hits[0].RelatedDocuments) != 1 || hits[0].RelatedDocuments[0].DocumentID != docChild.ID {
		t.Fatalf("expected 1 non-outdated relatedDocument (%d), got %+v", docChild.ID, hits[0].RelatedDocuments)
	}

	// With includeOutdated=true, outdated neighbor docOld appears in relatedDocuments too.
	searchReq2 := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/project/%d/documents/search?q=Federation&includeOutdated=true", projID), nil)
	searchReq2.AddCookie(cookie)
	searchRec2 := httptest.NewRecorder()
	handler.ServeHTTP(searchRec2, searchReq2)
	var hits2 []models.DocumentSearchResult
	_ = json.Unmarshal(searchRec2.Body.Bytes(), &hits2)
	if len(hits2) != 1 || len(hits2[0].RelatedDocuments) != 2 {
		t.Fatalf("expected 2 relatedDocuments with includeOutdated=true, got %+v", hits2)
	}
}

func decodeMCPResultJSON(t *testing.T, res *mcp.CallToolResult, dst any) {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatalf("empty MCP tool result content")
	}
	tc, ok := res.Content[len(res.Content)-1].(*mcp.TextContent)
	if !ok {
		t.Fatalf("expected TextContent, got %T", res.Content[len(res.Content)-1])
	}
	if err := json.Unmarshal([]byte(tc.Text), dst); err != nil {
		t.Fatalf("unmarshal MCP tool JSON (%s): %v", tc.Text, err)
	}
}

// connectGraphMCPSession serves a's routes and returns an MCP client session
// authenticated with a fresh PAT. Cleanup is registered on t.
func connectGraphMCPSession(t *testing.T, a *app) *mcp.ClientSession {
	t.Helper()
	srv := httptest.NewServer(a.routes())
	t.Cleanup(srv.Close)

	user, err := a.authService.CreateUser("graph-mcp@example.com", "Graph User", "correct horse battery staple")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	pat, err := a.tokenService.CreateToken(user.ID, "Graph MCP PAT", nil)
	if err != nil {
		t.Fatalf("create PAT: %v", err)
	}

	client := mcp.NewClient(&mcp.Implementation{Name: "graph-test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   srv.URL + "/mcp",
		HTTPClient: &http.Client{Transport: &bearerTransport{token: pat.Token}},
	}, nil)
	if err != nil {
		t.Fatalf("MCP connect failed: %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func TestMCPKnowledgeGraphToolsEndToEnd(t *testing.T) {
	a, db, _ := newFullTestApp(t, "")
	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, db, "MCPGraphProj")

	d1, _ := a.documentService.CreateFromMarkdown(projID, "Part 1: Foundations", "# Part 1\n\nCore messaging protocol.", "", []string{"Guide"}, false, nil)
	d2, _ := a.documentService.CreateFromMarkdown(projID, "Part 2: Transport", "# Part 2\n\nStreamable HTTP transport.", "", []string{"Guide"}, false, nil)
	d3, _ := a.documentService.CreateFromMarkdown(projID, "Part 3: Auth", "# Part 3\n\nOAuth PKCE details.", "", []string{"Guide"}, false, nil)
	dSub, _ := a.documentService.CreateFromMarkdown(projID, "Protocol Wire Format", "# Wire Format\n\nJSON-RPC framing.", "", nil, false, nil)
	dOld, _ := a.documentService.CreateFromMarkdown(projID, "Deprecated SSE Spec", "# Deprecated", "", nil, true, nil)

	ctx := context.Background()
	session := connectGraphMCPSession(t, a)

	// 1. link_documents via MCP: chain d1 -> d2 -> d3, parent_child d1 -> dSub, relates_to d2 -> dOld.
	callLink := func(from, to int, lt, label string) int {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name: "link_documents",
			Arguments: map[string]any{
				"from_document_id": from,
				"to_document_id":   to,
				"link_type":        lt,
				"label":            label,
			},
		})
		if err != nil || res.IsError {
			t.Fatalf("link_documents(%d->%d %s) failed: err=%v res=%+v", from, to, lt, err, res)
		}
		var out struct {
			Linked  bool `json:"linked"`
			Created bool `json:"created"`
			Link    struct {
				ID int `json:"id"`
			} `json:"link"`
		}
		decodeMCPResultJSON(t, res, &out)
		if !out.Linked || out.Link.ID <= 0 {
			t.Fatalf("unexpected link_documents output: %+v", out)
		}
		return out.Link.ID
	}

	callLink(d1.ID, d2.ID, "sequence", "")
	callLink(d2.ID, d3.ID, "sequence", "")
	callLink(d1.ID, dSub.ID, "parent_child", "")
	relLinkID := callLink(d2.ID, dOld.ID, "relates_to", "replaces")

	// Reject cycle via MCP.
	cycleRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "link_documents",
		Arguments: map[string]any{
			"from_document_id": d3.ID,
			"to_document_id":   d1.ID,
			"link_type":        "sequence",
		},
	})
	if err != nil {
		t.Fatalf("link_documents cycle transport error: %v", err)
	}
	if got := mcpToolErrorText(t, cycleRes); !strings.Contains(got, "link would create a cycle") {
		t.Fatalf("sequence cycle MCP error = %q, want cycle message", got)
	}

	// 2. get_document_links returns previous/next/parents/sub_documents/outgoing/backlinks with is_outdated.
	linksRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_document_links",
		Arguments: map[string]any{"document_id": d2.ID},
	})
	if err != nil || linksRes.IsError {
		t.Fatalf("get_document_links failed: err=%v res=%+v", err, linksRes)
	}
	var linksOut struct {
		Previous []struct {
			DocumentID int `json:"document_id"`
		} `json:"previous"`
		Next []struct {
			DocumentID int `json:"document_id"`
		} `json:"next"`
		Outgoing []struct {
			DocumentID int  `json:"document_id"`
			IsOutdated bool `json:"is_outdated"`
		} `json:"outgoing"`
	}
	decodeMCPResultJSON(t, linksRes, &linksOut)
	if len(linksOut.Previous) != 1 || linksOut.Previous[0].DocumentID != d1.ID {
		t.Fatalf("MCP get_document_links previous=%+v, want %d", linksOut.Previous, d1.ID)
	}
	if len(linksOut.Next) != 1 || linksOut.Next[0].DocumentID != d3.ID {
		t.Fatalf("MCP get_document_links next=%+v, want %d", linksOut.Next, d3.ID)
	}
	if len(linksOut.Outgoing) != 1 || !linksOut.Outgoing[0].IsOutdated {
		t.Fatalf("MCP get_document_links outgoing=%+v, want outdated dOld", linksOut.Outgoing)
	}

	// 3. get_document includes compact links summary.
	getDocRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_document",
		Arguments: map[string]any{"document_id": d1.ID},
	})
	if err != nil || getDocRes.IsError {
		t.Fatalf("get_document failed: err=%v res=%+v", err, getDocRes)
	}
	var getDocOut struct {
		Links struct {
			Next []struct {
				DocumentID int `json:"document_id"`
			} `json:"next"`
			SubDocuments []struct {
				DocumentID int `json:"document_id"`
			} `json:"sub_documents"`
			BacklinksCount int `json:"backlinks_count"`
		} `json:"links"`
	}
	decodeMCPResultJSON(t, getDocRes, &getDocOut)
	if len(getDocOut.Links.Next) != 1 || getDocOut.Links.Next[0].DocumentID != d2.ID {
		t.Fatalf("get_document links.next=%+v, want %d", getDocOut.Links.Next, d2.ID)
	}
	if len(getDocOut.Links.SubDocuments) != 1 || getDocOut.Links.SubDocuments[0].DocumentID != dSub.ID {
		t.Fatalf("get_document links.sub_documents=%+v, want %d", getDocOut.Links.SubDocuments, dSub.ID)
	}

	// 4. get_document_graph discovers full sequence chain d1 -> d2 -> d3 and respects root_document_id + depth.
	graphRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_document_graph",
		Arguments: map[string]any{"project_id": projID},
	})
	if err != nil || graphRes.IsError {
		t.Fatalf("get_document_graph failed: err=%v res=%+v", err, graphRes)
	}
	var graphOut struct {
		Nodes []struct {
			ID int `json:"id"`
		} `json:"nodes"`
		Edges []struct {
			ID int `json:"id"`
		} `json:"edges"`
		Chains [][]struct {
			DocumentID int `json:"document_id"`
		} `json:"chains"`
	}
	decodeMCPResultJSON(t, graphRes, &graphOut)
	if len(graphOut.Nodes) != 4 {
		t.Fatalf("full graph nodes=%d, want 4 (outdated excluded)", len(graphOut.Nodes))
	}
	if len(graphOut.Chains) != 1 || len(graphOut.Chains[0]) != 3 ||
		graphOut.Chains[0][0].DocumentID != d1.ID ||
		graphOut.Chains[0][1].DocumentID != d2.ID ||
		graphOut.Chains[0][2].DocumentID != d3.ID {
		t.Fatalf("unexpected discovered chains: %+v", graphOut.Chains)
	}

	// Scoped subgraph: root=d1, depth=1 includes d1, d2, dSub (3 nodes), excludes d3 (2 hops away).
	subGraphRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "get_document_graph",
		Arguments: map[string]any{
			"project_id":       projID,
			"root_document_id": d1.ID,
			"depth":            1,
		},
	})
	if err != nil || subGraphRes.IsError {
		t.Fatalf("scoped get_document_graph failed: err=%v res=%+v", err, subGraphRes)
	}
	var subGraphOut struct {
		Nodes []struct {
			ID int `json:"id"`
		} `json:"nodes"`
		Depth int `json:"depth"`
	}
	decodeMCPResultJSON(t, subGraphRes, &subGraphOut)
	if subGraphOut.Depth != 1 || len(subGraphOut.Nodes) != 3 {
		t.Fatalf("depth=1 subgraph depth=%d nodes=%d, want 1 and 3", subGraphOut.Depth, len(subGraphOut.Nodes))
	}

	// 5. search_documents surfaces related_documents by default, and returns [] when include_neighbors=false.
	searchRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "search_documents",
		Arguments: map[string]any{"query": "Foundations", "project_id": projID},
	})
	if err != nil || searchRes.IsError {
		t.Fatalf("search_documents failed: err=%v res=%+v", err, searchRes)
	}
	var searchOut struct {
		Results []struct {
			RelatedDocuments []struct {
				DocumentID int `json:"document_id"`
			} `json:"related_documents"`
		} `json:"results"`
	}
	decodeMCPResultJSON(t, searchRes, &searchOut)
	if len(searchOut.Results) != 1 || len(searchOut.Results[0].RelatedDocuments) != 2 {
		t.Fatalf("expected 2 related_documents on Foundations hit, got %+v", searchOut.Results)
	}

	searchNoNeighborsRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "search_documents",
		Arguments: map[string]any{
			"query":             "Foundations",
			"project_id":        projID,
			"include_neighbors": false,
		},
	})
	if err != nil || searchNoNeighborsRes.IsError {
		t.Fatalf("search_documents include_neighbors=false failed: err=%v res=%+v", err, searchNoNeighborsRes)
	}
	var searchNoOut struct {
		Results []struct {
			RelatedDocuments []struct {
				DocumentID int `json:"document_id"`
			} `json:"related_documents"`
		} `json:"results"`
	}
	decodeMCPResultJSON(t, searchNoNeighborsRes, &searchNoOut)
	if len(searchNoOut.Results) != 1 || len(searchNoOut.Results[0].RelatedDocuments) != 0 {
		t.Fatalf("expected 0 related_documents with include_neighbors=false, got %+v", searchNoOut.Results)
	}

	// 6. unlink_documents removes link cleanly.
	unlinkRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "unlink_documents",
		Arguments: map[string]any{"link_id": relLinkID},
	})
	if err != nil || unlinkRes.IsError {
		t.Fatalf("unlink_documents failed: err=%v res=%+v", err, unlinkRes)
	}
}
