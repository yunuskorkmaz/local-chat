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
		if strings.HasSuffix(name, ".html") && serveVersionedHTML(w, r, dir, name, version) {
			return
		}
		files.ServeHTTP(w, r)
	})
}

func serveVersionedHTML(w http.ResponseWriter, r *http.Request, dir, name, version string) bool {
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

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, filepath.Base(full), info.ModTime(), bytes.NewReader(body))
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
