package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

func makeValidPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeValidJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{G: 200, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func makeValidGIF(t *testing.T) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buf.Bytes()
}

// Minimal lossless WebP header recognized by http.DetectContentType ("RIFF....WEBPVP").
func makeValidWebP() []byte {
	// 1x1 VP8L lossless WebP
	return []byte{
		'R', 'I', 'F', 'F', 0x1a, 0x00, 0x00, 0x00,
		'W', 'E', 'B', 'P', 'V', 'P', '8', 'L',
		0x0d, 0x00, 0x00, 0x00, 0x2f, 0x00, 0x00, 0x00,
		0x10, 0x07, 0x10, 0x11, 0x11, 0x88, 0x88, 0xfe, 0x07, 0x00,
	}
}

func newMultipartUploadReq(t *testing.T, url, fieldName, filename, declaredMime string, payload []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, fieldName, filename))
	if declaredMime != "" {
		h.Set("Content-Type", declaredMime)
	}
	part, err := mw.CreatePart(h)
	if err != nil {
		t.Fatalf("CreatePart: %v", err)
	}
	if _, err := part.Write(payload); err != nil {
		t.Fatalf("Write part: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("Close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, url, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

func TestAttachmentsUploadFetchAndCascade(t *testing.T) {
	a, db, handler := newTestApp(t, nil)
	cookie := mustCreateAndLogin(t, a, handler)
	_, openStageID, _, _, _, checklistID, typeID := seedWorkflowAndProject(t, db, "AttachProj")

	var taskID int
	if err := db.QueryRow(
		`INSERT INTO task (name, body, checklist, stage, type, priority) VALUES ('ImgTask', '[]', ?, ?, ?, 'Medium') RETURNING id;`,
		checklistID, openStageID, typeID,
	).Scan(&taskID); err != nil {
		t.Fatalf("insert task: %v", err)
	}

	uploadURL := fmt.Sprintf("http://localhost:8000/api/task/%d/attachment", taskID)

	// 1. Valid uploads across all 4 allowed formats: PNG, JPEG, GIF, WebP.
	formats := []struct {
		name     string
		filename string
		wantMime string
		data     []byte
	}{
		{"png", "shot.png", "image/png", makeValidPNG(t)},
		{"jpeg", "photo.jpg", "image/jpeg", makeValidJPEG(t)},
		{"gif", "anim.gif", "image/gif", makeValidGIF(t)},
		{"webp", "pic.webp", "image/webp", makeValidWebP()},
	}

	var uploadedIDs []int
	for _, tc := range formats {
		req := newMultipartUploadReq(t, uploadURL, "file", tc.filename, "application/octet-stream", tc.data)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("upload %s: got %d (%s), want 201", tc.name, rec.Code, rec.Body.String())
		}

		var res attachmentUploadResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("decode upload %s response: %v", tc.name, err)
		}
		wantURL := fmt.Sprintf("/api/attachment/%d", res.ID)
		if res.ID <= 0 || res.URL != wantURL {
			t.Fatalf("upload %s: got %+v, want positive ID and url %q", tc.name, res, wantURL)
		}
		uploadedIDs = append(uploadedIDs, res.ID)

		// Fetch attachment and verify bytes, MIME, and security headers.
		getReq := httptest.NewRequest(http.MethodGet, "http://localhost:8000"+res.URL, nil)
		getReq.AddCookie(cookie)
		getRec := httptest.NewRecorder()
		handler.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("GET %s: got %d (%s), want 200", res.URL, getRec.Code, getRec.Body.String())
		}
		if !bytes.Equal(getRec.Body.Bytes(), tc.data) {
			t.Fatalf("GET %s: body mismatch (got %d bytes, want %d)", res.URL, getRec.Body.Len(), len(tc.data))
		}
		if got := getRec.Header().Get("Content-Type"); got != tc.wantMime {
			t.Errorf("GET %s Content-Type = %q, want %q", res.URL, got, tc.wantMime)
		}
		if got := getRec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("GET %s X-Content-Type-Options = %q, want nosniff", res.URL, got)
		}
		if got := getRec.Header().Get("Content-Disposition"); got != "inline" {
			t.Errorf("GET %s Content-Disposition = %q, want inline", res.URL, got)
		}
		if got := getRec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("GET %s Cache-Control = %q, want no-store", res.URL, got)
		}
		if got := getRec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "img-src 'self' data: blob:") {
			t.Errorf("GET %s CSP unexpectedly changed: %q", res.URL, got)
		}
	}

	// 2. Reject SVG, HTML, plain text, and empty files (even with spoofed Content-Type: image/png).
	rejected := []struct {
		name     string
		filename string
		payload  []byte
	}{
		{"svg", "xss.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`)},
		{"svg xml", "xss2.svg", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"></svg>`)},
		{"html", "page.html", []byte(`<!doctype html><html><body><script>alert(1)</script></body></html>`)},
		{"text", "note.txt", []byte("just plain text")},
		{"empty", "empty.png", []byte{}},
	}
	for _, tc := range rejected {
		req := newMultipartUploadReq(t, uploadURL, "file", tc.filename, "image/png", tc.payload)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("upload %s: got %d (%s), want 400", tc.name, rec.Code, rec.Body.String())
		}
	}

	// 3. Reject oversize files: > 10 MiB (service limit) and > 11 MiB (MaxBytesReader limit) -> 413.
	pngHeader := makeValidPNG(t)
	over10MiB := make([]byte, services.MaxAttachmentBytes+1)
	copy(over10MiB, pngHeader)
	req10 := newMultipartUploadReq(t, uploadURL, "file", "big10.png", "image/png", over10MiB)
	req10.AddCookie(cookie)
	rec10 := httptest.NewRecorder()
	handler.ServeHTTP(rec10, req10)
	if rec10.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("upload >10 MiB: got %d (%s), want 413", rec10.Code, rec10.Body.String())
	}

	over11MiB := make([]byte, attachmentUploadBodyLimit+1024)
	copy(over11MiB, pngHeader)
	req11 := newMultipartUploadReq(t, uploadURL, "file", "big11.png", "image/png", over11MiB)
	req11.AddCookie(cookie)
	rec11 := httptest.NewRecorder()
	handler.ServeHTTP(rec11, req11)
	if rec11.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("upload >11 MiB: got %d (%s), want 413", rec11.Code, rec11.Body.String())
	}

	// 4. Nonexistent task -> 404; nonexistent attachment -> 404.
	noTaskReq := newMultipartUploadReq(t, "http://localhost:8000/api/task/999999/attachment", "file", "shot.png", "image/png", pngHeader)
	noTaskReq.AddCookie(cookie)
	noTaskRec := httptest.NewRecorder()
	handler.ServeHTTP(noTaskRec, noTaskReq)
	if noTaskRec.Code != http.StatusNotFound {
		t.Fatalf("upload to missing task: got %d (%s), want 404", noTaskRec.Code, noTaskRec.Body.String())
	}

	noAttReq := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/attachment/999999", nil)
	noAttReq.AddCookie(cookie)
	noAttRec := httptest.NewRecorder()
	handler.ServeHTTP(noAttRec, noAttReq)
	if noAttRec.Code != http.StatusNotFound {
		t.Fatalf("GET missing attachment: got %d, want 404", noAttRec.Code)
	}

	// 5. Unauthenticated POST & GET -> 401; mismatched Origin on POST -> 403.
	unauthPost := newMultipartUploadReq(t, uploadURL, "file", "shot.png", "image/png", pngHeader)
	unauthPostRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthPostRec, unauthPost)
	if unauthPostRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth POST attachment: got %d, want 401", unauthPostRec.Code)
	}

	unauthGet := httptest.NewRequest(http.MethodGet, fmt.Sprintf("http://localhost:8000/api/attachment/%d", uploadedIDs[0]), nil)
	unauthGetRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthGetRec, unauthGet)
	if unauthGetRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth GET attachment: got %d, want 401", unauthGetRec.Code)
	}

	badOriginReq := newMultipartUploadReq(t, uploadURL, "file", "shot.png", "image/png", pngHeader)
	badOriginReq.AddCookie(cookie)
	badOriginReq.Header.Set("Origin", "https://evil.example")
	badOriginRec := httptest.NewRecorder()
	handler.ServeHTTP(badOriginRec, badOriginReq)
	if badOriginRec.Code != http.StatusForbidden {
		t.Fatalf("mismatched Origin POST attachment: got %d, want 403", badOriginRec.Code)
	}

	// 6. Deleting the task cascades and deletes its attachment rows.
	delReq := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("http://localhost:8000/api/task/%d", taskID), nil)
	delReq.AddCookie(cookie)
	delRec := httptest.NewRecorder()
	handler.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE task: got %d (%s), want 200", delRec.Code, delRec.Body.String())
	}

	var remaining int
	if err := db.QueryRow(`SELECT COUNT(*) FROM attachment WHERE task = ?;`, taskID).Scan(&remaining); err != nil {
		t.Fatalf("count attachments after task delete: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected 0 attachments after task delete cascade, got %d", remaining)
	}

	afterDelGet := httptest.NewRequest(http.MethodGet, fmt.Sprintf("http://localhost:8000/api/attachment/%d", uploadedIDs[0]), nil)
	afterDelGet.AddCookie(cookie)
	afterDelRec := httptest.NewRecorder()
	handler.ServeHTTP(afterDelRec, afterDelGet)
	if afterDelRec.Code != http.StatusNotFound {
		t.Fatalf("GET cascaded attachment: got %d, want 404", afterDelRec.Code)
	}
}
