package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeWebDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	index := `<html><head><meta name="asset-version" content="__ASSET_VERSION__"></head>` +
		`<body><script src="/app.js?v=__ASSET_VERSION__"></script></body></html>`
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte("console.log('hi')"), 0o644); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	return dir
}

func TestStaticHandler_StampsAssetVersionIntoHTML(t *testing.T) {
	dir := writeWebDir(t)
	handler := StaticHandler(dir)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, assetVersionPlaceholder) {
		t.Errorf("placeholder was not replaced: %s", body)
	}
	if !strings.Contains(body, "/app.js?v=") {
		t.Errorf("expected a versioned script url, got: %s", body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want %q", got, "no-cache")
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
}

func TestStaticHandler_VersionChangesWithFiles(t *testing.T) {
	dir := writeWebDir(t)
	first := assetVersion(dir)

	appJS := filepath.Join(dir, "app.js")
	if err := os.WriteFile(appJS, []byte("console.log('changed')"), 0o644); err != nil {
		t.Fatalf("rewrite app.js: %v", err)
	}
	if err := os.Chtimes(appJS, time.Now().Add(time.Minute), time.Now().Add(time.Minute)); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	if second := assetVersion(dir); second == first {
		t.Errorf("expected the asset version to change after a rebuild, got %q twice", first)
	}
	if again := assetVersion(dir); again != assetVersion(dir) {
		t.Error("expected the asset version to be stable for unchanged files")
	}
}

func TestStaticHandler_ServesPlainAssets(t *testing.T) {
	handler := StaticHandler(writeWebDir(t))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/app.js?v=abc", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if body := rec.Body.String(); body != "console.log('hi')" {
		t.Errorf("unexpected body: %q", body)
	}
}

func TestStaticHandler_StampsAssetVersionIntoJSAndCSS(t *testing.T) {
	dir := writeWebDir(t)
	if err := os.WriteFile(filepath.Join(dir, "mod.js"), []byte(`import './api.js?v=__ASSET_VERSION__';`), 0o644); err != nil {
		t.Fatalf("write mod.js: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "style.css"), []byte(`@font-face{src:url(/fonts/a.woff2?v=__ASSET_VERSION__)}`), 0o644); err != nil {
		t.Fatalf("write style.css: %v", err)
	}
	handler := StaticHandler(dir)

	cases := map[string]string{
		"/mod.js":    "text/javascript; charset=utf-8",
		"/style.css": "text/css; charset=utf-8",
	}
	for p, wantType := range cases {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p+"?v=x", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d", p, rec.Code)
		}
		body := rec.Body.String()
		if strings.Contains(body, assetVersionPlaceholder) {
			t.Errorf("%s: placeholder was not replaced: %s", p, body)
		}
		if !strings.Contains(body, "?v=") {
			t.Errorf("%s: expected a versioned url, got: %s", p, body)
		}
		if got := rec.Header().Get("Content-Type"); got != wantType {
			t.Errorf("%s: Content-Type = %q, want %q", p, got, wantType)
		}
	}
}

// A stamped file's body changes whenever any asset changes, even if the file
// itself did not; a conditional request must not get a 304 for the old body.
func TestStaticHandler_VersionedAssetRevalidatesAcrossVersions(t *testing.T) {
	dir := writeWebDir(t)
	if err := os.WriteFile(filepath.Join(dir, "mod.js"), []byte(`import './api.js?v=__ASSET_VERSION__';`), 0o644); err != nil {
		t.Fatalf("write mod.js: %v", err)
	}
	first := httptest.NewRecorder()
	StaticHandler(dir).ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/mod.js", nil))

	later := time.Now().Add(2 * time.Second)
	other := filepath.Join(dir, "app.js")
	if err := os.WriteFile(other, []byte("console.log('changed')"), 0o644); err != nil {
		t.Fatalf("rewrite app.js: %v", err)
	}
	os.Chtimes(other, later, later)

	req := httptest.NewRequest(http.MethodGet, "/mod.js", nil)
	if lm := first.Header().Get("Last-Modified"); lm != "" {
		req.Header.Set("If-Modified-Since", lm)
	}
	if etag := first.Header().Get("ETag"); etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	second := httptest.NewRecorder()
	StaticHandler(dir).ServeHTTP(second, req)

	if second.Code != http.StatusOK {
		t.Fatalf("expected 200 with the new version, got %d", second.Code)
	}
	if second.Body.String() == first.Body.String() {
		t.Errorf("body did not change across versions: %s", second.Body.String())
	}
}
