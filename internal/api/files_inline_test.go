package api

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"local-chat/internal/db"
)

// 1x1 transparent PNG.
var tinyPNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==")

type fileFixture struct {
	conn  *sql.DB
	mux   *http.ServeMux
	admin db.User
	room  db.Room
}

func newFileFixture(t *testing.T) fileFixture {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	admin, err := db.CreateUser(conn, "Yunus", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/files/{fileID}", DownloadFileHandler(conn))
	return fileFixture{conn: conn, mux: mux, admin: admin, room: room}
}

// store writes content to disk, records it under name and returns the
// download URL and the path on disk.
func (f fileFixture) store(t *testing.T, name string, content []byte) (string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stored"+filepath.Ext(name))
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	rec, err := db.InsertFile(f.conn, f.room.ID, name, path, int64(len(content)))
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}
	return "/api/files/" + strconv.FormatInt(rec.ID, 10), path
}

func (f fileFixture) get(t *testing.T, url string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodGet, url, nil), f.admin))
	return rec
}

func TestDownloadFile_InlineImage(t *testing.T) {
	f := newFileFixture(t)
	url, _ := f.store(t, "a.png", tinyPNG)

	rec := f.get(t, url+"?inline=1")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "inline") {
		t.Errorf("Content-Disposition = %q, want inline", cd)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing X-Content-Type-Options: nosniff")
	}
	if rec.Body.Len() != len(tinyPNG) {
		t.Errorf("body has %d bytes, want %d", rec.Body.Len(), len(tinyPNG))
	}
}

func TestDownloadFile_InlineRejectsDisguisedHTML(t *testing.T) {
	f := newFileFixture(t)
	url, _ := f.store(t, "a.png", []byte("<html><script>alert(1)</script></html>"))

	rec := f.get(t, url+"?inline=1")
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("Content-Disposition = %q, want attachment", cd)
	}
	if ct := rec.Header().Get("Content-Type"); strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, must be neither image/* nor text/html", ct)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing X-Content-Type-Options: nosniff")
	}
}

func TestDownloadFile_SVGNeverInline(t *testing.T) {
	f := newFileFixture(t)
	url, _ := f.store(t, "a.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))

	rec := f.get(t, url+"?inline=1")
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("Content-Disposition = %q, want attachment", cd)
	}
}

func TestDownloadFile_DefaultStillAttachment(t *testing.T) {
	f := newFileFixture(t)
	url, _ := f.store(t, "a.png", tinyPNG)

	rec := f.get(t, url)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("Content-Disposition = %q, want attachment", cd)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing X-Content-Type-Options: nosniff")
	}
}

func TestDownloadFile_MissingOnDisk(t *testing.T) {
	f := newFileFixture(t)
	url, path := f.store(t, "a.png", tinyPNG)
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove: %v", err)
	}
	for _, u := range []string{url, url + "?inline=1"} {
		if rec := f.get(t, u); rec.Code != http.StatusNotFound {
			t.Errorf("%s: expected 404, got %d", u, rec.Code)
		}
	}
}

func TestMessageResponse_IsImage(t *testing.T) {
	f := newFileFixture(t)
	for name, want := range map[string]bool{"foto.jpg": true, "a.pdf": false} {
		file, err := db.InsertFile(f.conn, f.room.ID, name, "/x/"+name, 1)
		if err != nil {
			t.Fatalf("insert file: %v", err)
		}
		msg, err := db.InsertFileMessage(f.conn, f.room.ID, "Yunus", file.ID)
		if err != nil {
			t.Fatalf("insert file message: %v", err)
		}
		raw, _ := json.Marshal(toMessageResponse(msg))
		var out struct {
			File map[string]any `json:"file"`
		}
		json.Unmarshal(raw, &out)
		if out.File["is_image"] != want {
			t.Errorf("%s: is_image = %v, want %v", name, out.File["is_image"], want)
		}
	}
}
