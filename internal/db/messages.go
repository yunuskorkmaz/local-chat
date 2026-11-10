package db

import (
	"database/sql"
	"slices"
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

// MessagePage selects a window of a room's messages by id. Before and After
// are exclusive bounds and at most one of them is set; with neither, the most
// recent Limit messages are returned.
type MessagePage struct {
	Before int64
	After  int64
	Limit  int
}

const messageSelect = `SELECT m.id, m.room_id, m.sender_name, m.type, m.content, m.created_at,
		        f.id, f.original_name, f.stored_path, f.size_bytes, f.uploaded_at
		 FROM messages m
		 LEFT JOIN files f ON f.id = m.file_id
		 WHERE m.room_id = ?`

// ListMessagesPage returns the selected window in ascending id order.
func ListMessagesPage(conn *sql.DB, roomID int64, p MessagePage) ([]MessageView, error) {
	var (
		rows *sql.Rows
		err  error
	)
	descending := p.After <= 0
	switch {
	case p.After > 0:
		rows, err = conn.Query(messageSelect+` AND m.id > ? ORDER BY m.id ASC LIMIT ?`, roomID, p.After, p.Limit)
	case p.Before > 0:
		rows, err = conn.Query(messageSelect+` AND m.id < ? ORDER BY m.id DESC LIMIT ?`, roomID, p.Before, p.Limit)
	default:
		rows, err = conn.Query(messageSelect+` ORDER BY m.id DESC LIMIT ?`, roomID, p.Limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := []MessageView{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if descending {
		slices.Reverse(messages)
	}
	return messages, nil
}

func scanMessage(rows *sql.Rows) (MessageView, error) {
	var m MessageView
	var fileID sql.NullInt64
	var fileName, filePath sql.NullString
	var fileSize, fileUploaded sql.NullInt64

	if err := rows.Scan(&m.ID, &m.RoomID, &m.SenderName, &m.Type, &m.Content, &m.CreatedAt,
		&fileID, &fileName, &filePath, &fileSize, &fileUploaded); err != nil {
		return MessageView{}, err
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
	return m, nil
}
