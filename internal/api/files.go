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

	"local-chat/internal/auth"
	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func UploadFileHandler(conn *sql.DB, hub *ws.Hub, dataDir string, maxFileSizeBytes int64, notifiers ...MessageNotifier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		ac := auth.FromContext(r.Context())
		ok, err := db.CanWriteRoom(conn, ac.UserID, ac.Role, roomID)
		if err != nil {
			http.Error(w, "failed to check access", http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxFileSizeBytes+1<<20) // headroom for multipart overhead
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "file too large or invalid form", http.StatusRequestEntityTooLarge)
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

		replyTo, _ := strconv.ParseInt(r.FormValue("reply_to_id"), 10, 64)
		if err := db.ValidateReply(conn, roomID, replyTo); err != nil {
			http.Error(w, "reply target is not in this room", http.StatusBadRequest)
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

		sender := resolveSender(conn, ac, r.FormValue("guest_name"))
		msg, err := db.InsertMessage(conn, db.NewMessage{
			RoomID: roomID, SenderName: sender, SenderUserID: senderUserID(ac),
			ReplyToID: replyTo, FileID: fileRecord.ID,
		})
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
		notifyAll(notifiers, msg)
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

		ac := auth.FromContext(r.Context())
		ok, err := db.CanViewRoom(conn, ac.UserID, ac.Role, file.RoomID)
		if err != nil {
			http.Error(w, "failed to check access", http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		serveStoredFile(w, r, file, r.URL.Query().Get("inline") == "1")
	}
}

// inlineImageTypes are the sniffed types a browser may render from an <img>.
// SVG is excluded on purpose: it can carry script.
var inlineImageTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
}

// serveStoredFile sends an uploaded file. The type is decided from the bytes,
// never from the user-chosen name, and anything that is not a known raster
// image is sent as an opaque download so a disguised HTML file cannot run
// on this origin.
func serveStoredFile(w http.ResponseWriter, r *http.Request, file db.FileRecord, inline bool) {
	f, err := os.Open(file.StoredPath)
	if err != nil {
		http.Error(w, "file not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.Error(w, "file not found", http.StatusNotFound)
		return
	}

	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		http.Error(w, "failed to read file", http.StatusInternalServerError)
		return
	}
	sniffed := http.DetectContentType(head[:n])

	w.Header().Set("X-Content-Type-Options", "nosniff")
	if inline && inlineImageTypes[sniffed] {
		w.Header().Set("Content-Type", sniffed)
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", file.OriginalName))
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", file.OriginalName))
	}
	http.ServeContent(w, r, file.OriginalName, info.ModTime(), f)
}

func randomFileName(originalName string) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ext := filepath.Ext(originalName)
	return hex.EncodeToString(buf) + ext, nil
}
