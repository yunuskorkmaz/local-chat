package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func TestUploadAndDownloadFileHandlers(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	admin, err := db.CreateUser(conn, "Yunus", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	hub := ws.NewHub()
	dataDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/files", UploadFileHandler(conn, hub, dataDir, 10<<20))
	mux.HandleFunc("GET /api/files/{fileID}", DownloadFileHandler(conn))

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "test.txt")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	part.Write([]byte("merhaba dunya"))
	writer.Close()

	uploadReq := withAuth(
		httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/files", body),
		admin,
	)
	uploadReq.Header.Set("Content-Type", writer.FormDataContentType())
	uploadRec := httptest.NewRecorder()
	mux.ServeHTTP(uploadRec, uploadReq)

	if uploadRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", uploadRec.Code, uploadRec.Body.String())
	}

	var msg messageResponse
	if err := json.Unmarshal(uploadRec.Body.Bytes(), &msg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if msg.File == nil || msg.File.OriginalName != "test.txt" {
		t.Fatalf("unexpected message: %+v", msg)
	}
	if msg.SenderName != "Yunus" {
		t.Errorf("expected sender from auth context, got %q", msg.SenderName)
	}

	downloadReq := withAuth(
		httptest.NewRequest(http.MethodGet, "/api/files/"+strconv.FormatInt(msg.File.ID, 10), nil),
		admin,
	)
	downloadRec := httptest.NewRecorder()
	mux.ServeHTTP(downloadRec, downloadReq)

	if downloadRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", downloadRec.Code)
	}
	if downloadRec.Body.String() != "merhaba dunya" {
		t.Errorf("unexpected file contents: %s", downloadRec.Body.String())
	}

	entries, err := os.ReadDir(dataDir + "/files")
	if err != nil {
		t.Fatalf("read stored files dir: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("expected 1 stored file, got %d", len(entries))
	}
}

func TestUploadFileHandler_MessageInsertFailureCleansUpFile(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	admin, err := db.CreateUser(conn, "Yunus", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	// Force db.InsertFileMessage to fail after db.InsertFile has already
	// succeeded, so we can verify the handler cleans up the orphaned file
	// (both on disk and in the files table).
	if _, err := conn.Exec(`
		CREATE TRIGGER reject_file_messages
		BEFORE INSERT ON messages
		WHEN NEW.type = 'file'
		BEGIN
			SELECT RAISE(ABORT, 'forced failure for test');
		END;
	`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}

	hub := ws.NewHub()
	dataDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/files", UploadFileHandler(conn, hub, dataDir, 10<<20))

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "test.txt")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	part.Write([]byte("merhaba dunya"))
	writer.Close()

	req := withAuth(
		httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/files", body),
		admin,
	)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", rec.Code, rec.Body.String())
	}

	entries, err := os.ReadDir(dataDir + "/files")
	if err != nil {
		t.Fatalf("read stored files dir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("expected orphaned file to be removed from disk, got %d entries", len(entries))
	}

	var fileCount int
	if err := conn.QueryRow("SELECT COUNT(*) FROM files").Scan(&fileCount); err != nil {
		t.Fatalf("count files: %v", err)
	}
	if fileCount != 0 {
		t.Errorf("expected orphaned file record to be deleted, got %d rows", fileCount)
	}
}

func TestUploadFileHandler_TooLarge(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	admin, err := db.CreateUser(conn, "Yunus", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	hub := ws.NewHub()
	dataDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/files", UploadFileHandler(conn, hub, dataDir, 5)) // 5 byte limit

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile("file", "test.txt")
	part.Write([]byte("this is definitely more than five bytes"))
	writer.Close()

	req := withAuth(
		httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/files", body),
		admin,
	)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", rec.Code, rec.Body.String())
	}
}
