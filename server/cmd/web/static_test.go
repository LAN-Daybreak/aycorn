package main

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestAssetDelivery(t *testing.T) {
	script := strings.Repeat("console.log('Aycorn');", 200)
	const asset = "assets/app-aB_123-0.js"
	serve := staticHandler(fstest.MapFS{
		"index.html":      {Data: []byte("Shell")},
		asset:             {Data: []byte(script)},
		"assets/plain.js": {Data: []byte("plain")},
	})
	request := func(path, accept, byteRange string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/"+path, nil)
		req.Header.Set("Accept-Encoding", accept)
		if byteRange != "" {
			req.Header.Set("Range", byteRange)
		}
		rec := httptest.NewRecorder()
		serve.ServeHTTP(rec, req)
		return rec
	}
	for _, accept := range []string{"gzip", "br, GZip;q=0.5"} {
		rec := request(asset, accept, "")
		h := rec.Header()
		if h.Get("Vary") != "Accept-Encoding" || !strings.Contains(h.Get("Cache-Control"), "immutable") || h.Get("Content-Encoding") != "gzip" || !strings.Contains(h.Get("Content-Type"), "javascript") {
			t.Fatalf("compressed headers: %v", h)
		}
		reader, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(reader)
		reader.Close()
		if err != nil || string(b) != script {
			t.Fatalf("gzip round trip: %v", err)
		}
	}
	for _, accept := range []string{"", "identity", "gzip;q=0, br", "xgzip", "gzip; q=invalid"} {
		rec := request(asset, accept, "")
		if rec.Body.String() != script || rec.Header().Get("Content-Encoding") != "" || rec.Header().Get("Vary") != "Accept-Encoding" {
			t.Fatalf("identity: %q %v", accept, rec.Header())
		}
	}
	if rec := request(asset, "gzip", "bytes=0-6"); rec.Code != 206 || rec.Body.String() != "console" {
		t.Errorf("range response: %d %s", rec.Code, rec.Body)
	}
	for path, body := range map[string]string{"": "Shell", "project/5": "Shell", "assets/plain.js": "plain"} {
		rec := request(path, "gzip", "")
		if rec.Body.String() != body || rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("unversioned %s: %d %v", path, rec.Code, rec.Header())
		}
	}
	if rec := request("assets/lost-12345678.js", "gzip", ""); rec.Code != 404 || strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatal("missing asset served as immutable or SPA")
	}
}
