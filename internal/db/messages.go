package db

import (
	"database/sql"
	"time"
)

type MessageView struct {
	ID         int64
	RoomID     int64
	SenderName string
	Type       string
	Content    string
	CreatedAt  int64
	File       *FileRecord
}

func InsertTextMessage(conn *sql.DB, roomID int64, sender, content string) (MessageView, error) {
	now := time.Now().Unix()
	res, err := conn.Exec(
		"INSERT INTO messages (room_id, sender_name, type, content, created_at) VALUES (?, ?, 'text', ?, ?)",
		roomID, sender, content, now,
	)
	if err != nil {
		return MessageView{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return MessageView{}, err
	}
	return MessageView{ID: id, RoomID: roomID, SenderName: sender, Type: "text", Content: content, CreatedAt: now}, nil
}

func InsertFileMessage(conn *sql.DB, roomID int64, sender string, fileID int64) (MessageView, error) {
	now := time.Now().Unix()
	res, err := conn.Exec(
		"INSERT INTO messages (room_id, sender_name, type, file_id, created_at) VALUES (?, ?, 'file', ?, ?)",
		roomID, sender, fileID, now,
	)
	if err != nil {
		return MessageView{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return MessageView{}, err
	}
	file, err := GetFile(conn, fileID)
	if err != nil {
		return MessageView{}, err
	}
	return MessageView{ID: id, RoomID: roomID, SenderName: sender, Type: "file", CreatedAt: now, File: &file}, nil
}

func ListMessages(conn *sql.DB, roomID int64) ([]MessageView, error) {
	rows, err := conn.Query(
		`SELECT m.id, m.room_id, m.sender_name, m.type, m.content, m.created_at,
		        f.id, f.original_name, f.stored_path, f.size_bytes, f.uploaded_at
		 FROM messages m
		 LEFT JOIN files f ON f.id = m.file_id
		 WHERE m.room_id = ?
		 ORDER BY m.created_at ASC, m.id ASC`,
		roomID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []MessageView
	for rows.Next() {
		var m MessageView
		var fileID sql.NullInt64
		var fileName, filePath sql.NullString
		var fileSize, fileUploaded sql.NullInt64

		if err := rows.Scan(&m.ID, &m.RoomID, &m.SenderName, &m.Type, &m.Content, &m.CreatedAt,
			&fileID, &fileName, &filePath, &fileSize, &fileUploaded); err != nil {
			return nil, err
		}
		if fileID.Valid {
			m.File = &FileRecord{
				ID:           fileID.Int64,
				RoomID:       m.RoomID,
				OriginalName: fileName.String,
				StoredPath:   filePath.String,
				SizeBytes:    fileSize.Int64,
				UploadedAt:   fileUploaded.Int64,
			}
		}
		messages = append(messages, m)
	}
	return messages, rows.Err()
}
