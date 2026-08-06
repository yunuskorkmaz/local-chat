package api

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func UploadFileHandler(conn *sql.DB, hub *ws.Hub, dataDir string, maxFileSizeBytes int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxFileSizeBytes+1<<20) // headroom for multipart overhead
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "file too large or invalid form", http.StatusRequestEntityTooLarge)
			return
		}

		sender := strings.TrimSpace(r.FormValue("sender"))
		if sender == "" {
			http.Error(w, "sender is required", http.StatusBadRequest)
			return
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "file is required", http.StatusBadRequest)
			return
		}
		defer file.Close()

		if header.Size > maxFileSizeBytes {
			http.Error(w, "file exceeds size limit", http.StatusRequestEntityTooLarge)
			return
		}

		filesDir := filepath.Join(dataDir, "files")
		if err := os.MkdirAll(filesDir, 0o755); err != nil {
			http.Error(w, "failed to store file", http.StatusInternalServerError)
			return
		}

		storedName, err := randomFileName(header.Filename)
		if err != nil {
			http.Error(w, "failed to store file", http.StatusInternalServerError)
			return
		}
		storedPath := filepath.Join(filesDir, storedName)

		dst, err := os.Create(storedPath)
		if err != nil {
			http.Error(w, "failed to store file", http.StatusInternalServerError)
			return
		}
		written, err := io.Copy(dst, file)
		dst.Close()
		if err != nil {
			os.Remove(storedPath)
			http.Error(w, "failed to store file", http.StatusInternalServerError)
			return
		}

		fileRecord, err := db.InsertFile(conn, roomID, header.Filename, storedPath, written)
		if err != nil {
			os.Remove(storedPath)
			http.Error(w, "failed to save file metadata", http.StatusInternalServerError)
			return
		}

		msg, err := db.InsertFileMessage(conn, roomID, sender, fileRecord.ID)
		if err != nil {
			if rmErr := os.Remove(storedPath); rmErr != nil {
				log.Printf("failed to remove orphaned file %q: %v", storedPath, rmErr)
			}
			if delErr := db.DeleteFile(conn, fileRecord.ID); delErr != nil {
				log.Printf("failed to delete orphaned file record %d: %v", fileRecord.ID, delErr)
			}
			http.Error(w, "failed to save message", http.StatusInternalServerError)
			return
		}

		resp := toMessageResponse(msg)
		if payload, err := json.Marshal(resp); err == nil {
			hub.Broadcast(roomID, payload)
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

func DownloadFileHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fileID, err := strconv.ParseInt(r.PathValue("fileID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid file id", http.StatusBadRequest)
			return
		}

		file, err := db.GetFile(conn, fileID)
		if err != nil {
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", file.OriginalName))
		http.ServeFile(w, r, file.StoredPath)
	}
}

func randomFileName(originalName string) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ext := filepath.Ext(originalName)
	return hex.EncodeToString(buf) + ext, nil
}
