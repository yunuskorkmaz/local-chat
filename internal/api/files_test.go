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
	writer.WriteField("sender", "Yunus")
	part, err := writer.CreateFormFile("file", "test.txt")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	part.Write([]byte("merhaba dunya"))
	writer.Close()

	uploadReq := httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/files", body)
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

	downloadReq := httptest.NewRequest(http.MethodGet, "/api/files/"+strconv.FormatInt(msg.File.ID, 10), nil)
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

func TestUploadFileHandler_TooLarge(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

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
	writer.WriteField("sender", "Yunus")
	part, _ := writer.CreateFormFile("file", "test.txt")
	part.Write([]byte("this is definitely more than five bytes"))
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/files", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", rec.Code, rec.Body.String())
	}
}
