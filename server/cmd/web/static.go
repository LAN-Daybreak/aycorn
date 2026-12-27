package main

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/waseem-polus/aycorn/server/ui"
)

// Only fingerprinted build assets can outlive a release. HTML and public/
// files keep their original names across builds and must be revalidated.
var fingerprintedAsset = regexp.MustCompile(`-[a-zA-Z0-9_-]{8}\.(js|css|woff2?|ttf)$`)

func acceptsGzip(header string) bool {
	for _, item := range strings.Split(header, ",") {
		coding, params, _ := strings.Cut(item, ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		for _, param := range strings.Split(params, ";") {
			name, value, _ := strings.Cut(param, "=")
			if strings.EqualFold(strings.TrimSpace(name), "q") {
				q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				return err == nil && q > 0 && q <= 1
			}
		}
		return true
	}
	return false
}

// The cache is bounded by the embedded manifest, never by incoming URLs.
// Large optional chunks only incur compression cost if someone opens them.
func compressedAsset(dist fs.FS, name string) func() []byte {
	return sync.OnceValue(func() []byte {
		raw, err := fs.ReadFile(dist, name)
		if err != nil || len(raw) < 1024 {
			return nil
		}
		var buf bytes.Buffer
		writer, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
		if _, err := writer.Write(raw); err != nil || writer.Close() != nil || buf.Len() >= len(raw) {
			return nil
		}
		return buf.Bytes()
	})
}

func spaHandler() http.Handler {
	dist, err := fs.Sub(ui.Files, "dist")
	if err != nil {
		return nil
	}
	return staticHandler(dist)
}

func staticHandler(dist fs.FS) http.Handler {
	if _, err := fs.Stat(dist, "index.html"); err != nil {
		return nil
	}
	assets := make(map[string]func() []byte)
	entries, _ := fs.ReadDir(dist, "assets")
	for _, entry := range entries {
		if entry.IsDir() || !fingerprintedAsset.MatchString(entry.Name()) {
			continue
		}
		path := "assets/" + entry.Name()
		assets[path] = nil
		if strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".css") {
			assets[path] = compressedAsset(dist, path)
		}
	}

	fsHandler := http.FileServer(http.FS(dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "frame-ancestors 'none'")
		path := strings.TrimPrefix(r.URL.Path, "/")
		if compressed, ok := assets[path]; ok {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
			if compressed != nil {
				h.Add("Vary", "Accept-Encoding")
				if r.Header.Get("Range") == "" && acceptsGzip(strings.Join(r.Header.Values("Accept-Encoding"), ",")) {
					if data := compressed(); data != nil {
						h.Set("Content-Encoding", "gzip")
						http.ServeContent(w, r, path, time.Time{}, bytes.NewReader(data))
						return
					}
				}
			}
		} else {
			h.Set("Cache-Control", "no-cache")
			if _, err := fs.Stat(dist, path); err != nil {
				if strings.HasPrefix(path, "assets/") {
					http.NotFound(w, r)
					return
				}
				r.URL.Path = "/"
			}
		}
		fsHandler.ServeHTTP(w, r)
	})
}
