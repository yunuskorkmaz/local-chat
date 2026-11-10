package db

import (
	"database/sql"
	"slices"
	"strings"
	"unicode/utf8"
)

const previewMaxRunes = 80

// LastMessage is the newest message of a room as shown in the room list.
type LastMessage struct {
	SenderName string
	Preview    string
	CreatedAt  int64
}

// RoomSummary is a visible room with what the room list needs to show it.
type RoomSummary struct {
	Room
	UnreadCount     int
	Muted           bool
	LatestMessageID int64        // 0 for an empty room
	LastMessage     *LastMessage // nil for an empty room
}

// MarkRoomRead records that the user has read the room up to messageID. The
// stored value only ever moves forward, so a late request from another
// device cannot make read messages unread again.
func MarkRoomRead(conn *sql.DB, userID, roomID, messageID int64) error {
	_, err := conn.Exec(
		`INSERT INTO room_reads (user_id, room_id, last_read_message_id) VALUES (?, ?, ?)
		 ON CONFLICT(user_id, room_id) DO UPDATE
		 SET last_read_message_id = MAX(last_read_message_id, excluded.last_read_message_id)`,
		userID, roomID, messageID,
	)
	return err
}

// ListRoomSummaries returns the rooms the user can see, newest activity first
// and empty rooms last. For a signed-in user a room seen for the first time
// starts as fully read, so existing history is not reported as unread.
// Guests have no stored read state: their unread count is always zero.
func ListRoomSummaries(conn *sql.DB, userID int64, username, role string) ([]RoomSummary, error) {
	rooms, err := ListVisibleRooms(conn, userID, role)
	if err != nil {
		return nil, err
	}
	tracked := role == "admin" || role == "member"

	summaries := make([]RoomSummary, 0, len(rooms))
	for _, room := range rooms {
		if tracked {
			if _, err := conn.Exec(
				`INSERT OR IGNORE INTO room_reads (user_id, room_id, last_read_message_id)
				 SELECT ?, ?, COALESCE(MAX(id), 0) FROM messages WHERE room_id = ?`,
				userID, room.ID, room.ID,
			); err != nil {
				return nil, err
			}
		}
		s, err := summarizeRoom(conn, room, userID, username, tracked)
		if err != nil {
			return nil, err
		}
		if tracked {
			var n int
			if err := conn.QueryRow(`SELECT COUNT(*) FROM room_mutes WHERE user_id = ? AND room_id = ?`, userID, room.ID).Scan(&n); err != nil {
				return nil, err
			}
			s.Muted = n > 0
		}
		summaries = append(summaries, s)
	}

	// Ids grow with time, so the latest id orders rooms by recent activity.
	// The sort is stable: empty rooms keep their creation order at the end.
	slices.SortStableFunc(summaries, func(a, b RoomSummary) int {
		switch {
		case a.LatestMessageID > b.LatestMessageID:
			return -1
		case a.LatestMessageID < b.LatestMessageID:
			return 1
		}
		return 0
	})
	return summaries, nil
}

func summarizeRoom(conn *sql.DB, room Room, userID int64, username string, tracked bool) (RoomSummary, error) {
	s := RoomSummary{Room: room}

	var (
		id                int64
		sender, kind, txt string
		createdAt         int64
		fileName          sql.NullString
		deletedAt         sql.NullInt64
	)
	err := conn.QueryRow(
		`SELECT m.id, m.sender_name, m.type, m.content, m.created_at, f.original_name, m.deleted_at
		 FROM messages m LEFT JOIN files f ON f.id = m.file_id
		 WHERE m.room_id = ? ORDER BY m.id DESC LIMIT 1`,
		room.ID,
	).Scan(&id, &sender, &kind, &txt, &createdAt, &fileName, &deletedAt)
	switch {
	case err == sql.ErrNoRows:
		return s, nil
	case err != nil:
		return RoomSummary{}, err
	}
	s.LatestMessageID = id
	preview := messagePreview(kind, txt, fileName.String)
	if deletedAt.Valid {
		preview = "Bu mesaj silindi"
	}
	s.LastMessage = &LastMessage{SenderName: sender, Preview: preview, CreatedAt: createdAt}

	if tracked {
		err := conn.QueryRow(
			`SELECT COUNT(*) FROM messages m
			 JOIN room_reads r ON r.room_id = m.room_id AND r.user_id = ?
			 WHERE m.room_id = ? AND m.id > r.last_read_message_id AND m.sender_name != ?`,
			userID, room.ID, username,
		).Scan(&s.UnreadCount)
		if err != nil {
			return RoomSummary{}, err
		}
	}
	return s, nil
}

func messagePreview(kind, content, fileName string) string {
	if kind == "file" {
		if IsImageName(fileName) {
			return "📷 Fotoğraf"
		}
		return "📎 " + fileName
	}
	text := strings.Join(strings.Fields(content), " ")
	if utf8.RuneCountInString(text) <= previewMaxRunes {
		return text
	}
	runes := []rune(text)
	return string(runes[:previewMaxRunes-1]) + "…"
}
