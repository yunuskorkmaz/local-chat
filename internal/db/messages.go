package db

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
)

var (
	ErrNotFound        = errors.New("message not found")
	ErrForbidden       = errors.New("not allowed to change this message")
	ErrEmptyContent    = errors.New("content is required")
	ErrInvalidReply    = errors.New("reply target is not in this room")
	ErrInvalidReaction = errors.New("unsupported reaction")
)

// AllowedReactions is the fixed reaction set, in display order.
var AllowedReactions = []string{"👍", "❤️", "😂", "😮", "😢", "🙏"}

type Reaction struct {
	Emoji       string
	Count       int
	ReactorKeys []string
}

// ReplyPreview is the quoted message shown above a reply. For a deleted
// target Preview stays empty so the old text can never leak through a quote.
type ReplyPreview struct {
	ID         int64
	SenderName string
	Preview    string
	Deleted    bool
}

type MessageView struct {
	ID           int64
	RoomID       int64
	SenderName   string
	SenderUserID int64 // 0 for guests and for history that could not be matched
	Type         string
	Content      string
	CreatedAt    int64
	EditedAt     int64
	DeletedAt    int64
	File         *FileRecord
	ReplyTo      *ReplyPreview
	Reactions    []Reaction
}

// NewMessage describes a message to store. A non-zero FileID makes it a file
// message; SenderUserID and ReplyToID are optional.
type NewMessage struct {
	RoomID       int64
	SenderName   string
	SenderUserID int64
	ReplyToID    int64
	Content      string
	FileID       int64
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// ValidateReply checks that a reply target exists, is not deleted and lives
// in the same room. A zero id means "not a reply" and is always valid.
func ValidateReply(conn *sql.DB, roomID, replyToID int64) error {
	if replyToID == 0 {
		return nil
	}
	var targetRoom int64
	err := conn.QueryRow(`SELECT room_id FROM messages WHERE id = ? AND deleted_at IS NULL`, replyToID).Scan(&targetRoom)
	if err != nil || targetRoom != roomID {
		return ErrInvalidReply
	}
	return nil
}

func InsertMessage(conn *sql.DB, m NewMessage) (MessageView, error) {
	if err := ValidateReply(conn, m.RoomID, m.ReplyToID); err != nil {
		return MessageView{}, err
	}
	kind := "text"
	if m.FileID != 0 {
		kind = "file"
	}
	res, err := conn.Exec(
		`INSERT INTO messages (room_id, sender_name, sender_user_id, reply_to_id, type, content, file_id, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.RoomID, m.SenderName, nullableID(m.SenderUserID), nullableID(m.ReplyToID), kind, m.Content,
		nullableID(m.FileID), time.Now().Unix(),
	)
	if err != nil {
		return MessageView{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return MessageView{}, err
	}
	return GetMessage(conn, id)
}

func InsertTextMessage(conn *sql.DB, roomID int64, sender, content string) (MessageView, error) {
	return InsertMessage(conn, NewMessage{RoomID: roomID, SenderName: sender, Content: content})
}

func InsertFileMessage(conn *sql.DB, roomID int64, sender string, fileID int64) (MessageView, error) {
	return InsertMessage(conn, NewMessage{RoomID: roomID, SenderName: sender, FileID: fileID})
}

// MessagePage selects a window of a room's messages by id. Before and After
// are exclusive bounds and at most one of them is set; with neither, the most
// recent Limit messages are returned.
type MessagePage struct {
	Before int64
	After  int64
	Limit  int
}

const messageSelect = `SELECT m.id, m.room_id, m.sender_name, m.sender_user_id, m.type, m.content, m.created_at,
		        m.edited_at, m.deleted_at, m.reply_to_id,
		        f.id, f.original_name, f.stored_path, f.size_bytes, f.uploaded_at
		 FROM messages m
		 LEFT JOIN files f ON f.id = m.file_id`

// ListMessagesPage returns the selected window in ascending id order.
func ListMessagesPage(conn *sql.DB, roomID int64, p MessagePage) ([]MessageView, error) {
	var (
		rows *sql.Rows
		err  error
	)
	descending := p.After <= 0
	switch {
	case p.After > 0:
		rows, err = conn.Query(messageSelect+` WHERE m.room_id = ? AND m.id > ? ORDER BY m.id ASC LIMIT ?`, roomID, p.After, p.Limit)
	case p.Before > 0:
		rows, err = conn.Query(messageSelect+` WHERE m.room_id = ? AND m.id < ? ORDER BY m.id DESC LIMIT ?`, roomID, p.Before, p.Limit)
	default:
		rows, err = conn.Query(messageSelect+` WHERE m.room_id = ? ORDER BY m.id DESC LIMIT ?`, roomID, p.Limit)
	}
	if err != nil {
		return nil, err
	}
	messages, err := scanMessages(rows)
	if err != nil {
		return nil, err
	}
	if descending {
		slices.Reverse(messages)
	}
	if err := attachExtras(conn, messages); err != nil {
		return nil, err
	}
	return messages, nil
}

// GetMessage loads one message with its reply preview and reactions.
func GetMessage(conn *sql.DB, id int64) (MessageView, error) {
	rows, err := conn.Query(messageSelect+` WHERE m.id = ?`, id)
	if err != nil {
		return MessageView{}, err
	}
	messages, err := scanMessages(rows)
	if err != nil {
		return MessageView{}, err
	}
	if len(messages) == 0 {
		return MessageView{}, ErrNotFound
	}
	if err := attachExtras(conn, messages); err != nil {
		return MessageView{}, err
	}
	return messages[0], nil
}

func scanMessages(rows *sql.Rows) ([]MessageView, error) {
	defer rows.Close()
	messages := []MessageView{}
	for rows.Next() {
		var m MessageView
		var senderUser, edited, deleted, replyTo, fileID, fileSize, fileUploaded sql.NullInt64
		var fileName, filePath sql.NullString
		if err := rows.Scan(&m.ID, &m.RoomID, &m.SenderName, &senderUser, &m.Type, &m.Content, &m.CreatedAt,
			&edited, &deleted, &replyTo,
			&fileID, &fileName, &filePath, &fileSize, &fileUploaded); err != nil {
			return nil, err
		}
		m.SenderUserID = senderUser.Int64
		m.EditedAt = edited.Int64
		m.DeletedAt = deleted.Int64
		if replyTo.Valid {
			m.ReplyTo = &ReplyPreview{ID: replyTo.Int64}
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

// attachExtras fills reply previews and reactions for a batch of messages.
func attachExtras(conn *sql.DB, messages []MessageView) error {
	if len(messages) == 0 {
		return nil
	}
	ids := make([]any, 0, len(messages))
	byID := make(map[int64]*MessageView, len(messages))
	replyIDs := map[int64]bool{}
	for i := range messages {
		ids = append(ids, messages[i].ID)
		byID[messages[i].ID] = &messages[i]
		if messages[i].ReplyTo != nil {
			replyIDs[messages[i].ReplyTo.ID] = true
		}
	}

	rows, err := conn.Query(
		`SELECT message_id, emoji, reactor_key FROM message_reactions
		 WHERE message_id IN (`+placeholders(len(ids))+`) ORDER BY created_at, rowid`, ids...)
	if err != nil {
		return err
	}
	type key struct {
		id    int64
		emoji string
	}
	grouped := map[key]*Reaction{}
	var order []key
	for rows.Next() {
		var id int64
		var emoji, reactor string
		if err := rows.Scan(&id, &emoji, &reactor); err != nil {
			rows.Close()
			return err
		}
		k := key{id, emoji}
		r, ok := grouped[k]
		if !ok {
			r = &Reaction{Emoji: emoji}
			grouped[k] = r
			order = append(order, k)
		}
		r.Count++
		r.ReactorKeys = append(r.ReactorKeys, reactor)
	}
	rows.Close()
	for _, k := range order {
		m := byID[k.id]
		m.Reactions = append(m.Reactions, *grouped[k])
	}
	for i := range messages {
		slices.SortStableFunc(messages[i].Reactions, func(a, b Reaction) int {
			return slices.Index(AllowedReactions, a.Emoji) - slices.Index(AllowedReactions, b.Emoji)
		})
	}

	if len(replyIDs) == 0 {
		return nil
	}
	rids := make([]any, 0, len(replyIDs))
	for id := range replyIDs {
		rids = append(rids, id)
	}
	rrows, err := conn.Query(
		`SELECT m.id, m.sender_name, m.type, m.content, m.deleted_at, f.original_name
		 FROM messages m LEFT JOIN files f ON f.id = m.file_id
		 WHERE m.id IN (`+placeholders(len(rids))+`)`, rids...)
	if err != nil {
		return err
	}
	defer rrows.Close()
	previews := map[int64]ReplyPreview{}
	for rrows.Next() {
		var id int64
		var sender, kind, content string
		var deleted sql.NullInt64
		var fileName sql.NullString
		if err := rrows.Scan(&id, &sender, &kind, &content, &deleted, &fileName); err != nil {
			return err
		}
		p := ReplyPreview{ID: id, SenderName: sender, Deleted: deleted.Valid}
		if !p.Deleted {
			p.Preview = messagePreview(kind, content, fileName.String)
		}
		previews[id] = p
	}
	if err := rrows.Err(); err != nil {
		return err
	}
	for i := range messages {
		if messages[i].ReplyTo == nil {
			continue
		}
		if p, ok := previews[messages[i].ReplyTo.ID]; ok {
			messages[i].ReplyTo = &p
		} else {
			messages[i].ReplyTo = nil
		}
	}
	return rrows.Err()
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// EditMessage changes the text of a message its sender wrote while signed in.
func EditMessage(conn *sql.DB, id, userID int64, content string) (MessageView, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return MessageView{}, ErrEmptyContent
	}
	m, err := GetMessage(conn, id)
	if err != nil || m.DeletedAt != 0 {
		return MessageView{}, ErrNotFound
	}
	if m.Type != "text" || userID == 0 || m.SenderUserID != userID {
		return MessageView{}, ErrForbidden
	}
	// The guard keeps an edit that raced with a delete from writing text back
	// into a deleted row.
	res, err := conn.Exec(`UPDATE messages SET content = ?, edited_at = ? WHERE id = ? AND deleted_at IS NULL`, content, time.Now().Unix(), id)
	if err != nil {
		return MessageView{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return MessageView{}, ErrNotFound
	}
	return GetMessage(conn, id)
}

type DeleteResult struct {
	Message  MessageView
	FilePath string // stored file to remove from disk once the delete committed
}

// DeleteMessage soft-deletes a message: the row stays so replies keep
// pointing at it, but text, file link and reactions are gone. Its sender or
// an admin may delete it.
func DeleteMessage(conn *sql.DB, id, userID int64, admin bool) (DeleteResult, error) {
	m, err := GetMessage(conn, id)
	if err != nil || m.DeletedAt != 0 {
		return DeleteResult{}, ErrNotFound
	}
	if !admin && (userID == 0 || m.SenderUserID != userID) {
		return DeleteResult{}, ErrForbidden
	}

	tx, err := conn.Begin()
	if err != nil {
		return DeleteResult{}, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE messages SET content = '', file_id = NULL, deleted_at = ? WHERE id = ?`, time.Now().Unix(), id); err != nil {
		return DeleteResult{}, err
	}
	if _, err := tx.Exec(`DELETE FROM message_reactions WHERE message_id = ?`, id); err != nil {
		return DeleteResult{}, err
	}
	var path string
	if m.File != nil {
		path = m.File.StoredPath
		if _, err := tx.Exec(`DELETE FROM files WHERE id = ?`, m.File.ID); err != nil {
			return DeleteResult{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return DeleteResult{}, err
	}
	deleted, err := GetMessage(conn, id)
	if err != nil {
		return DeleteResult{}, err
	}
	return DeleteResult{Message: deleted, FilePath: path}, nil
}

func validReaction(emoji string) bool {
	return slices.Contains(AllowedReactions, emoji)
}

func SetReaction(conn *sql.DB, messageID int64, reactorKey, emoji string) error {
	if !validReaction(emoji) {
		return ErrInvalidReaction
	}
	var deleted sql.NullInt64
	if err := conn.QueryRow(`SELECT deleted_at FROM messages WHERE id = ?`, messageID).Scan(&deleted); err != nil || deleted.Valid {
		return ErrNotFound
	}
	_, err := conn.Exec(
		`INSERT OR IGNORE INTO message_reactions (message_id, reactor_key, emoji, created_at) VALUES (?, ?, ?, ?)`,
		messageID, reactorKey, emoji, time.Now().Unix())
	return err
}

func RemoveReaction(conn *sql.DB, messageID int64, reactorKey, emoji string) error {
	if !validReaction(emoji) {
		return ErrInvalidReaction
	}
	_, err := conn.Exec(`DELETE FROM message_reactions WHERE message_id = ? AND reactor_key = ? AND emoji = ?`,
		messageID, reactorKey, emoji)
	return err
}
