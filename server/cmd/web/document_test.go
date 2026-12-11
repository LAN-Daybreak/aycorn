package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

func makeMinimalPDF() []byte {
	return []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")
}

func TestDocumentsCRUDImportTagsBulkAndAttachments(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projA, _, _ := seedWorkflowAndProject(t, db, "DocsProjA")
	_, _, _, _, projB, _, _ := seedWorkflowAndProject(t, db, "DocsProjB")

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

	// 1. Existing checklist route still works alongside new project document routes.
	clRec := doJSON(http.MethodGet, fmt.Sprintf("/api/project/checklist/%d", projA), nil)
	if clRec.Code != http.StatusOK {
		t.Fatalf("GET /api/project/checklist/%d: got %d (%s), want 200", projA, clRec.Code, clRec.Body.String())
	}

	// 2. Project tags CRUD + duplicate/color validation + cross-project isolation.
	rec := doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/document-tags", projA), map[string]string{
		"name": "Architecture", "color": "blue",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create tag1: got %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var tagArch models.DocumentTag
	if err := json.Unmarshal(rec.Body.Bytes(), &tagArch); err != nil {
		t.Fatalf("decode tag1: %v", err)
	}

	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/document-tags", projA), map[string]string{
		"name": "architecture", "color": "red",
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate case-insensitive tag: got %d (%s), want 409", rec.Code, rec.Body.String())
	}

	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/document-tags", projA), map[string]string{
		"name": "BadColor", "color": "neon-ultraviolet",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid tag color: got %d, want 400", rec.Code)
	}

	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/document-tags", projA), map[string]string{
		"name": "Spec", "color": "purple",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create tag2: got %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var tagSpec models.DocumentTag
	_ = json.Unmarshal(rec.Body.Bytes(), &tagSpec)

	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/document-tags", projB), map[string]string{
		"name": "OtherProjTag", "color": "green",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create projB tag: got %d", rec.Code)
	}
	var tagOtherProj models.DocumentTag
	_ = json.Unmarshal(rec.Body.Bytes(), &tagOtherProj)

	// Update tag.
	rec = doJSON(http.MethodPut, fmt.Sprintf("/api/document-tag/%d", tagSpec.ID), map[string]string{
		"name": "Specification", "color": "violet",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("update tag: got %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// List project tags.
	rec = doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/document-tags", projA), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list tags: got %d", rec.Code)
	}
	var projATags []models.DocumentTag
	_ = json.Unmarshal(rec.Body.Bytes(), &projATags)
	if len(projATags) != 2 {
		t.Fatalf("projA tags = %d, want 2", len(projATags))
	}

	// 3. Create empty/defaulted markdown doc + reject cross-project tag IDs.
	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/documents", projA), map[string]any{
		"tagIds": []int{tagOtherProj.ID},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create doc with other project tag: got %d, want 400", rec.Code)
	}

	rec = doJSON(http.MethodPost, fmt.Sprintf("/api/project/%d/documents", projA), map[string]any{
		"tagIds": []int{tagArch.ID},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create default doc: got %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var doc1 models.Document
	if err := json.Unmarshal(rec.Body.Bytes(), &doc1); err != nil {
		t.Fatalf("decode doc1: %v", err)
	}
	if doc1.Title != "Untitled Document" || doc1.Kind != "markdown" || len(doc1.Tags) != 1 || doc1.Tags[0].ID != tagArch.ID {
		t.Fatalf("unexpected created doc1: %+v", doc1)
	}

	// 4. Import .md document (with GFM table + Mermaid + SQL/C# code) and .pdf document.
	proposalMD := strings.Join([]string{
		"# System Proposal",
		"",
		"| Component | Owner |",
		"| :--- | :--- |",
		"| **Gateway** | Edge Team |",
		"",
		"```mermaid",
		"flowchart TB",
		`    A["Client<br/>Browser"] --> B[("DB")]`,
		"```",
		"",
		"```sql",
		"SELECT * FROM tenants;",
		"```",
	}, "\n")

	importMDReq := newMultipartUploadReq(
		t,
		fmt.Sprintf("http://localhost:8000/api/project/%d/documents/import", projA),
		"file",
		"architecture-proposal.md",
		"text/markdown",
		[]byte(proposalMD),
	)
	importMDReq.AddCookie(cookie)
	importMDRec := httptest.NewRecorder()
	handler.ServeHTTP(importMDRec, importMDReq)
	if importMDRec.Code != http.StatusCreated {
		t.Fatalf("import .md: got %d (%s), want 201", importMDRec.Code, importMDRec.Body.String())
	}
	var docMD models.Document
	_ = json.Unmarshal(importMDRec.Body.Bytes(), &docMD)
	if docMD.Kind != "markdown" || docMD.Title != "architecture-proposal" || !strings.Contains(docMD.Body, `"type":"table"`) || !strings.Contains(docMD.Body, `"lang":"mermaid"`) {
		t.Fatalf("unexpected imported md doc: %+v", docMD)
	}

	pdfBytes := makeMinimalPDF()
	importPDFReq := newMultipartUploadReq(
		t,
		fmt.Sprintf("http://localhost:8000/api/project/%d/documents/import", projA),
		"file",
		"compliance-report.pdf",
		"application/pdf",
		pdfBytes,
	)
	importPDFReq.AddCookie(cookie)
	importPDFRec := httptest.NewRecorder()
	handler.ServeHTTP(importPDFRec, importPDFReq)
	if importPDFRec.Code != http.StatusCreated {
		t.Fatalf("import .pdf: got %d (%s), want 201", importPDFRec.Code, importPDFRec.Body.String())
	}
	var docPDF models.Document
	_ = json.Unmarshal(importPDFRec.Body.Bytes(), &docPDF)
	if docPDF.Kind != "pdf" || docPDF.FileSize != len(pdfBytes) {
		t.Fatalf("unexpected imported pdf doc: %+v", docPDF)
	}

	// Reject spoofed PDF (wrong magic header) and unsupported extension.
	badPDFReq := newMultipartUploadReq(
		t,
		fmt.Sprintf("http://localhost:8000/api/project/%d/documents/import", projA),
		"file",
		"fake.pdf",
		"application/pdf",
		[]byte("<html>not a pdf</html>"),
	)
	badPDFReq.AddCookie(cookie)
	badPDFRec := httptest.NewRecorder()
	handler.ServeHTTP(badPDFRec, badPDFReq)
	if badPDFRec.Code != http.StatusBadRequest {
		t.Fatalf("spoofed .pdf: got %d, want 400", badPDFRec.Code)
	}

	badExtReq := newMultipartUploadReq(
		t,
		fmt.Sprintf("http://localhost:8000/api/project/%d/documents/import", projA),
		"file",
		"script.exe",
		"application/octet-stream",
		[]byte("MZ..."),
	)
	badExtReq.AddCookie(cookie)
	badExtRec := httptest.NewRecorder()
	handler.ServeHTTP(badExtRec, badExtReq)
	if badExtRec.Code != http.StatusBadRequest {
		t.Fatalf("unsupported extension: got %d, want 400", badExtRec.Code)
	}

	// 5. Update body: works on markdown, rejected with 400 on PDF.
	rec = doJSON(http.MethodPut, fmt.Sprintf("/api/document/%d/body", doc1.ID), map[string]any{
		"body":     []map[string]any{{"type": "p", "children": []map[string]any{{"text": "Updated body text"}}}},
		"markdown": "Updated body text",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT markdown body: got %d (%s), want 200", rec.Code, rec.Body.String())
	}

	rec = doJSON(http.MethodPut, fmt.Sprintf("/api/document/%d/body", docPDF.ID), map[string]any{
		"body":     []map[string]any{{"type": "p", "children": []map[string]any{{"text": "nope"}}}},
		"markdown": "nope",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT pdf body: got %d (%s), want 400", rec.Code, rec.Body.String())
	}

	// 6. Download PDF and Markdown documents with nosniff & attachment disposition.
	dlPDFRec := doJSON(http.MethodGet, fmt.Sprintf("/api/document/%d/download", docPDF.ID), nil)
	if dlPDFRec.Code != http.StatusOK {
		t.Fatalf("download PDF: got %d", dlPDFRec.Code)
	}
	if !bytes.Equal(dlPDFRec.Body.Bytes(), pdfBytes) {
		t.Fatal("downloaded PDF bytes mismatch")
	}
	if dlPDFRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff on PDF download")
	}
	if !strings.Contains(dlPDFRec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("missing attachment disposition: %q", dlPDFRec.Header().Get("Content-Disposition"))
	}

	dlMDRec := doJSON(http.MethodGet, fmt.Sprintf("/api/document/%d/download", docMD.ID), nil)
	if dlMDRec.Code != http.StatusOK || dlMDRec.Body.String() != proposalMD {
		t.Fatalf("download MD mismatch: code=%d body=%q", dlMDRec.Code, dlMDRec.Body.String())
	}

	// 7. Mark doc1 outdated -> hidden by default on list, visible with includeOutdated=true.
	outdated := true
	rec = doJSON(http.MethodPut, fmt.Sprintf("/api/document/%d", doc1.ID), map[string]any{
		"title":      "Legacy Notes",
		"isOutdated": outdated,
		"tagIds":     []int{tagArch.ID, tagSpec.ID},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("update metadata: got %d (%s), want 200", rec.Code, rec.Body.String())
	}

	listDefaultRec := doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents", projA), nil)
	if listDefaultRec.Code != http.StatusOK {
		t.Fatalf("list default docs: got %d", listDefaultRec.Code)
	}
	// Ensure list payload omits heavy body/markdown/fileData fields.
	rawList := listDefaultRec.Body.String()
	if strings.Contains(rawList, `"body":`) || strings.Contains(rawList, `"markdown":`) || strings.Contains(rawList, `"fileData":`) {
		t.Fatalf("list response leaked heavy blob fields: %s", rawList)
	}
	var listDefault []models.DocumentSummary
	_ = json.Unmarshal(listDefaultRec.Body.Bytes(), &listDefault)
	if len(listDefault) != 2 {
		t.Fatalf("default list count = %d, want 2 (outdated doc1 hidden)", len(listDefault))
	}

	listAllRec := doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents?includeOutdated=true", projA), nil)
	var listAll []models.DocumentSummary
	_ = json.Unmarshal(listAllRec.Body.Bytes(), &listAll)
	if len(listAll) != 3 {
		t.Fatalf("includeOutdated=true list count = %d, want 3", len(listAll))
	}

	// Filter by kind, search (matching markdown body), and tagIds.
	kindRec := doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents?kind=pdf", projA), nil)
	var kindDocs []models.DocumentSummary
	_ = json.Unmarshal(kindRec.Body.Bytes(), &kindDocs)
	if len(kindDocs) != 1 || kindDocs[0].ID != docPDF.ID {
		t.Fatalf("kind=pdf filter got %+v", kindDocs)
	}

	searchRec := doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents?search=tenants", projA), nil)
	var searchDocs []models.DocumentSummary
	_ = json.Unmarshal(searchRec.Body.Bytes(), &searchDocs)
	if len(searchDocs) != 1 || searchDocs[0].ID != docMD.ID {
		t.Fatalf("search=tenants filter got %+v", searchDocs)
	}

	tagFilterRec := doJSON(http.MethodGet, fmt.Sprintf("/api/project/%d/documents?includeOutdated=true&tagIds=%d,%d", projA, tagArch.ID, tagSpec.ID), nil)
	var tagDocs []models.DocumentSummary
	_ = json.Unmarshal(tagFilterRec.Body.Bytes(), &tagDocs)
	if len(tagDocs) != 1 || tagDocs[0].ID != doc1.ID {
		t.Fatalf("tagIds filter got %+v", tagDocs)
	}

	// 8. Bulk outdated, bulk tags, and bulk delete.
	bulkOutRec := doJSON(http.MethodPut, "/api/document/bulk/outdated", map[string]any{
		"ids":        []int{docMD.ID, docPDF.ID, 999999},
		"isOutdated": true,
	})
	if bulkOutRec.Code != http.StatusOK {
		t.Fatalf("bulk outdated: got %d (%s)", bulkOutRec.Code, bulkOutRec.Body.String())
	}
	var bulkRes models.BulkResult
	_ = json.Unmarshal(bulkOutRec.Body.Bytes(), &bulkRes)
	if bulkRes.Success != 2 || bulkRes.Skipped != 1 {
		t.Fatalf("bulk outdated result = %+v, want success=2 skipped=1", bulkRes)
	}

	bulkTagsRec := doJSON(http.MethodPut, "/api/document/bulk/tags", map[string]any{
		"ids":          []int{docMD.ID, docPDF.ID},
		"addTagIds":    []int{tagArch.ID, tagOtherProj.ID}, // tagOtherProj must be ignored by project join
		"removeTagIds": []int{tagSpec.ID},
	})
	if bulkTagsRec.Code != http.StatusOK {
		t.Fatalf("bulk tags: got %d (%s)", bulkTagsRec.Code, bulkTagsRec.Body.String())
	}
	detailMDRec := doJSON(http.MethodGet, fmt.Sprintf("/api/document/%d", docMD.ID), nil)
	var updatedMD models.Document
	_ = json.Unmarshal(detailMDRec.Body.Bytes(), &updatedMD)
	if len(updatedMD.Tags) != 1 || updatedMD.Tags[0].ID != tagArch.ID {
		t.Fatalf("expected only projA tag on docMD, got %+v", updatedMD.Tags)
	}

	// 9. Document image attachment upload + fetch + reject on PDF + cascade on delete.
	pngBytes := makeValidPNG(t)
	attReq := newMultipartUploadReq(
		t,
		fmt.Sprintf("http://localhost:8000/api/document/%d/attachment", docMD.ID),
		"file",
		"diagram.png",
		"image/png",
		pngBytes,
	)
	attReq.AddCookie(cookie)
	attRec := httptest.NewRecorder()
	handler.ServeHTTP(attRec, attReq)
	if attRec.Code != http.StatusCreated {
		t.Fatalf("POST doc attachment: got %d (%s), want 201", attRec.Code, attRec.Body.String())
	}
	var attResp attachmentUploadResponse
	_ = json.Unmarshal(attRec.Body.Bytes(), &attResp)
	if attResp.ID <= 0 || attResp.URL != fmt.Sprintf("/api/document/attachment/%d", attResp.ID) {
		t.Fatalf("unexpected doc attachment response: %+v", attResp)
	}

	getAttRec := doJSON(http.MethodGet, attResp.URL, nil)
	if getAttRec.Code != http.StatusOK || !bytes.Equal(getAttRec.Body.Bytes(), pngBytes) {
		t.Fatalf("GET doc attachment failed: code=%d", getAttRec.Code)
	}
	if getAttRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff on doc attachment")
	}

	// Attachment upload to PDF doc rejected with 400.
	pdfAttReq := newMultipartUploadReq(
		t,
		fmt.Sprintf("http://localhost:8000/api/document/%d/attachment", docPDF.ID),
		"file",
		"diagram.png",
		"image/png",
		pngBytes,
	)
	pdfAttReq.AddCookie(cookie)
	pdfAttRec := httptest.NewRecorder()
	handler.ServeHTTP(pdfAttRec, pdfAttReq)
	if pdfAttRec.Code != http.StatusBadRequest {
		t.Fatalf("attachment on PDF doc: got %d, want 400", pdfAttRec.Code)
	}

	// Bulk delete docMD and docPDF -> cascades attachments!
	bulkDelRec := doJSON(http.MethodPost, "/api/document/bulk/delete", map[string]any{
		"ids": []int{docMD.ID, docPDF.ID},
	})
	if bulkDelRec.Code != http.StatusOK {
		t.Fatalf("bulk delete: got %d (%s)", bulkDelRec.Code, bulkDelRec.Body.String())
	}
	var delRes models.BulkResult
	_ = json.Unmarshal(bulkDelRec.Body.Bytes(), &delRes)
	if delRes.Success != 2 {
		t.Fatalf("bulk delete result = %+v, want success=2", delRes)
	}

	afterDelAtt := doJSON(http.MethodGet, attResp.URL, nil)
	if afterDelAtt.Code != http.StatusNotFound {
		t.Fatalf("cascaded doc attachment should be 404, got %d", afterDelAtt.Code)
	}

	// Single delete doc1 + delete tag.
	delOneRec := doJSON(http.MethodDelete, fmt.Sprintf("/api/document/%d", doc1.ID), nil)
	if delOneRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE doc1: got %d, want 204", delOneRec.Code)
	}
	delTagRec := doJSON(http.MethodDelete, fmt.Sprintf("/api/document-tag/%d", tagArch.ID), nil)
	if delTagRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE tag: got %d, want 204", delTagRec.Code)
	}

	// 10. Bulk item cap + auth/CSRF enforcement.
	tooMany := make([]int, services.MaxBulkItems+1)
	for i := range tooMany {
		tooMany[i] = i + 1
	}
	capRec := doJSON(http.MethodPost, "/api/document/bulk/delete", map[string]any{"ids": tooMany})
	if capRec.Code != http.StatusBadRequest {
		t.Fatalf("bulk delete >500 docs: got %d, want 400", capRec.Code)
	}

	unauthReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("http://localhost:8000/api/project/%d/documents", projA), nil)
	unauthRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth GET documents: got %d, want 401", unauthRec.Code)
	}

	csrfReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("http://localhost:8000/api/project/%d/documents", projA), strings.NewReader(`{}`))
	csrfReq.AddCookie(cookie)
	csrfReq.Header.Set("Origin", "https://evil.example")
	csrfRec := httptest.NewRecorder()
	handler.ServeHTTP(csrfRec, csrfReq)
	if csrfRec.Code != http.StatusForbidden {
		t.Fatalf("CSRF POST document: got %d, want 403", csrfRec.Code)
	}
}

func TestDocumentBodyAndImportLimits(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, _, _, _, projID, _, _ := seedWorkflowAndProject(t, db, "LimitDocsProj")

	doc, err := a.documentService.Create(projID, "Large Doc", "", "", nil)
	if err != nil {
		t.Fatalf("create doc: %v", err)
	}

	// PUT /api/document/{id}/body allows > 1 MiB payload (up to 10 MiB).
	bigText := strings.Repeat("x", (1<<20)+4096)
	okPayload, _ := json.Marshal(map[string]any{
		"body":     []map[string]any{{"type": "p", "children": []map[string]any{{"text": bigText}}}},
		"markdown": bigText,
	})
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("http://localhost:8000/api/document/%d/body", doc.ID), bytes.NewReader(okPayload))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT >1 MiB document body: got %d (%s), want 200", rec.Code, rec.Body.String())
	}

	// PUT /api/document/{id} metadata stays capped at 1 MiB -> 413.
	hugeMeta := []byte(`{"title":"` + strings.Repeat("a", (1<<20)+1024) + `"}`)
	metaReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("http://localhost:8000/api/document/%d", doc.ID), bytes.NewReader(hugeMeta))
	metaReq.Header.Set("Content-Type", "application/json")
	metaReq.AddCookie(cookie)
	metaRec := httptest.NewRecorder()
	handler.ServeHTTP(metaRec, metaReq)
	if metaRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("PUT >1 MiB document metadata: got %d, want 413", metaRec.Code)
	}

	// POST /api/project/{id}/documents/import accepts > 1 MiB PDF (up to 24 MiB file / 25 MiB body).
	bigPDF := append(makeMinimalPDF(), bytes.Repeat([]byte(" "), (2<<20))...)
	impReq := newMultipartUploadReq(t, fmt.Sprintf("http://localhost:8000/api/project/%d/documents/import", projID), "file", "large.pdf", "application/pdf", bigPDF)
	impReq.AddCookie(cookie)
	impRec := httptest.NewRecorder()
	handler.ServeHTTP(impRec, impReq)
	if impRec.Code != http.StatusCreated {
		t.Fatalf("import 2 MiB PDF: got %d (%s), want 201", impRec.Code, impRec.Body.String())
	}
}
