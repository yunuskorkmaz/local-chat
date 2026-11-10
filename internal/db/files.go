package db

import (
	"database/sql"
	"path/filepath"
	"strings"
	"time"
)

type FileRecord struct {
	ID           int64
	RoomID       int64
	OriginalName string
	StoredPath   string
	SizeBytes    int64
	UploadedAt   int64
}

func InsertFile(conn *sql.DB, roomID int64, originalName, storedPath string, sizeBytes int64) (FileRecord, error) {
	now := time.Now().Unix()
	res, err := conn.Exec(
		"INSERT INTO files (room_id, original_name, stored_path, size_bytes, uploaded_at) VALUES (?, ?, ?, ?, ?)",
		roomID, originalName, storedPath, sizeBytes, now,
	)
	if err != nil {
		return FileRecord{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return FileRecord{}, err
	}
	return FileRecord{ID: id, RoomID: roomID, OriginalName: originalName, StoredPath: storedPath, SizeBytes: sizeBytes, UploadedAt: now}, nil
}

func GetFile(conn *sql.DB, id int64) (FileRecord, error) {
	var f FileRecord
	err := conn.QueryRow(
		"SELECT id, room_id, original_name, stored_path, size_bytes, uploaded_at FROM files WHERE id = ?", id,
	).Scan(&f.ID, &f.RoomID, &f.OriginalName, &f.StoredPath, &f.SizeBytes, &f.UploadedAt)
	return f, err
}

func ListFilesOlderThan(conn *sql.DB, cutoffUnix int64) ([]FileRecord, error) {
	rows, err := conn.Query(
		"SELECT id, room_id, original_name, stored_path, size_bytes, uploaded_at FROM files WHERE uploaded_at < ?", cutoffUnix,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []FileRecord
	for rows.Next() {
		var f FileRecord
		if err := rows.Scan(&f.ID, &f.RoomID, &f.OriginalName, &f.StoredPath, &f.SizeBytes, &f.UploadedAt); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

func DeleteFile(conn *sql.DB, id int64) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM messages WHERE file_id = ?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM files WHERE id = ?", id); err != nil {
		return err
	}

	return tx.Commit()
}

var imageExtensions = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true}

// IsImageName reports whether a file name has an extension browsers can show
// inline. It only drives the UI; serving inline sniffs the content instead.
func IsImageName(name string) bool {
	return imageExtensions[strings.ToLower(filepath.Ext(name))]
}
