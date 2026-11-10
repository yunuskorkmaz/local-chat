package api

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const assetVersionPlaceholder = "__ASSET_VERSION__"

// StaticHandler serves the web directory. HTML is rewritten so asset URLs carry
// a version derived from the files on disk: proxies and CDNs that ignore
// cache headers still cannot serve yesterday's script, because a new build
// produces a URL they have never seen. HTML itself is always revalidated.
func StaticHandler(dir string) http.Handler {
	version := assetVersion(dir)
	files := http.FileServer(http.Dir(dir))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")

		name := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
		if name == "/" {
			name = "/index.html"
		}
		if contentType, ok := versionedTypes[path.Ext(name)]; ok && serveVersioned(w, r, dir, name, version, contentType) {
			return
		}
		files.ServeHTTP(w, r)
	})
}

// versionedTypes lists the files whose body may reference other assets;
// module imports and font URLs need the same version stamp as the HTML.
var versionedTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
}

func serveVersioned(w http.ResponseWriter, r *http.Request, dir, name, version, contentType string) bool {
	full := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(name, "/")))
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return false
	}
	body, err := os.ReadFile(full)
	if err != nil {
		return false
	}
	body = bytes.ReplaceAll(body, []byte(assetVersionPlaceholder), []byte(version))

	// The body depends on the asset version, not only on this file, so the
	// validator must too: a Last-Modified based on the file alone would answer
	// 304 with yesterday's stamped imports after another asset changed.
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("ETag", fmt.Sprintf(`"%s-%x"`, version, info.ModTime().UnixNano()))
	http.ServeContent(w, r, filepath.Base(full), time.Time{}, bytes.NewReader(body))
	return true
}

// assetVersion fingerprints the served files so the value only changes when a
// deploy actually changes them.
func assetVersion(dir string) string {
	h := fnv.New64a()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s|%d|%d\n", filepath.ToSlash(p), info.Size(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		return "dev"
	}
	return fmt.Sprintf("%x", h.Sum64())
}
