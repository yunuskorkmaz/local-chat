package db

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newUserAndRoom(t *testing.T) (*sql.DB, User, Room) {
	t.Helper()
	conn, room := openWithRoom(t)
	u, err := CreateUser(conn, "Ayşe", "pass", "member")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return conn, u, room
}

func insertFrom(t *testing.T, conn *sql.DB, room Room, u User, content string, replyTo int64) MessageView {
	t.Helper()
	m, err := InsertMessage(conn, NewMessage{RoomID: room.ID, SenderName: u.Username, SenderUserID: u.ID, ReplyToID: replyTo, Content: content})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	return m
}

func TestInsertMessage_ReplyMustBeInSameRoom(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	other, _ := CreateRoom(conn, "Diğer")
	foreign := insertFrom(t, conn, other, u, "başka oda", 0)

	_, err := InsertMessage(conn, NewMessage{RoomID: room.ID, SenderName: u.Username, SenderUserID: u.ID, ReplyToID: foreign.ID, Content: "x"})
	if !errors.Is(err, ErrInvalidReply) {
		t.Fatalf("err = %v, want ErrInvalidReply", err)
	}
}

func TestListMessagesPage_IncludesReplyPreview(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	first := insertFrom(t, conn, room, u, "ekmek\nal", 0)
	insertFrom(t, conn, room, u, "tamam", first.ID)

	got, err := ListMessagesPage(conn, room.ID, MessagePage{Limit: 10})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	r := got[1].ReplyTo
	if r == nil || r.ID != first.ID || r.SenderName != "Ayşe" || r.Preview != "ekmek al" || r.Deleted {
		t.Errorf("unexpected reply preview: %+v", r)
	}
}

func TestEditMessage_Rules(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	other, _ := CreateUser(conn, "Mehmet", "pass", "member")
	m := insertFrom(t, conn, room, u, "eski", 0)

	if _, err := EditMessage(conn, m.ID, other.ID, "hack"); !errors.Is(err, ErrForbidden) {
		t.Errorf("other user: err = %v, want ErrForbidden", err)
	}
	edited, err := EditMessage(conn, m.ID, u.ID, "  yeni  ")
	if err != nil {
		t.Fatalf("edit: %v", err)
	}
	if edited.Content != "yeni" || edited.EditedAt == 0 {
		t.Errorf("unexpected edit result: %+v", edited)
	}
	if _, err := EditMessage(conn, m.ID, u.ID, "   "); !errors.Is(err, ErrEmptyContent) {
		t.Errorf("empty: err = %v, want ErrEmptyContent", err)
	}
	guestMsg, _ := InsertMessage(conn, NewMessage{RoomID: room.ID, SenderName: "Misafir", Content: "g"})
	if _, err := EditMessage(conn, guestMsg.ID, 0, "x"); !errors.Is(err, ErrForbidden) {
		t.Errorf("guest message: err = %v, want ErrForbidden", err)
	}
	if _, err := EditMessage(conn, 9999, u.ID, "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: err = %v, want ErrNotFound", err)
	}
}

func TestDeleteMessage_SoftDeleteHidesContentEverywhere(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	m := insertFrom(t, conn, room, u, "gizli içerik", 0)
	reply := insertFrom(t, conn, room, u, "yanıt", m.ID)
	if err := SetReaction(conn, m.ID, "u:1", "👍"); err != nil {
		t.Fatalf("react: %v", err)
	}

	res, err := DeleteMessage(conn, m.ID, u.ID, false)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if res.Message.DeletedAt == 0 || res.Message.Content != "" || len(res.Message.Reactions) != 0 {
		t.Errorf("deleted message still carries data: %+v", res.Message)
	}

	got, _ := ListMessagesPage(conn, room.ID, MessagePage{Limit: 10})
	if got[0].Content != "" || got[0].DeletedAt == 0 {
		t.Errorf("list leaks deleted content: %+v", got[0])
	}
	if r := got[1].ReplyTo; r == nil || !r.Deleted || r.Preview != "" {
		t.Errorf("reply preview leaks deleted content: %+v", r)
	}
	_ = reply

	summary := summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID)
	if summary.LastMessage == nil {
		t.Fatal("no last message")
	}
	insertFrom(t, conn, room, u, "son", 0)
	if _, err := DeleteMessage(conn, got[len(got)-1].ID+1, u.ID, false); err != nil {
		t.Fatalf("delete last: %v", err)
	}
	summary = summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID)
	if summary.LastMessage.Preview != "Bu mesaj silindi" {
		t.Errorf("room preview = %q", summary.LastMessage.Preview)
	}
}

func TestDeleteMessage_Permissions(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	other, _ := CreateUser(conn, "Mehmet", "pass", "member")
	m := insertFrom(t, conn, room, u, "x", 0)
	guestMsg, _ := InsertMessage(conn, NewMessage{RoomID: room.ID, SenderName: "Misafir", Content: "g"})

	if _, err := DeleteMessage(conn, m.ID, other.ID, false); !errors.Is(err, ErrForbidden) {
		t.Errorf("other member: err = %v, want ErrForbidden", err)
	}
	if _, err := DeleteMessage(conn, guestMsg.ID, 0, false); !errors.Is(err, ErrForbidden) {
		t.Errorf("guest deleting: err = %v, want ErrForbidden", err)
	}
	if _, err := DeleteMessage(conn, guestMsg.ID, other.ID, true); err != nil {
		t.Errorf("admin deleting guest message: %v", err)
	}
	if _, err := DeleteMessage(conn, guestMsg.ID, other.ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting twice: err = %v, want ErrNotFound", err)
	}
}

func TestDeleteMessage_FileIsDetachedAndPathReturned(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	path := filepath.Join(t.TempDir(), "a.png")
	os.WriteFile(path, []byte("x"), 0o644)
	f, _ := InsertFile(conn, room.ID, "a.png", path, 1)
	m, err := InsertMessage(conn, NewMessage{RoomID: room.ID, SenderName: u.Username, SenderUserID: u.ID, FileID: f.ID})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	reply := insertFrom(t, conn, room, u, "ne güzel", m.ID)

	res, err := DeleteMessage(conn, m.ID, u.ID, false)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if res.FilePath != path {
		t.Errorf("FilePath = %q, want %q", res.FilePath, path)
	}
	if res.Message.File != nil {
		t.Errorf("deleted message still has a file: %+v", res.Message.File)
	}
	if _, err := GetFile(conn, f.ID); err == nil {
		t.Error("files row must be gone")
	}
	_ = reply
}

// Retention cleanup hard-deletes a file message; a reply to it must survive.
func TestDeleteFile_KeepsRepliesToTheFileMessage(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	f, _ := InsertFile(conn, room.ID, "a.png", "/x/a.png", 1)
	m, _ := InsertMessage(conn, NewMessage{RoomID: room.ID, SenderName: u.Username, SenderUserID: u.ID, FileID: f.ID})
	insertFrom(t, conn, room, u, "yanıt", m.ID)

	if err := DeleteFile(conn, f.ID); err != nil {
		t.Fatalf("DeleteFile blocked by reply: %v", err)
	}
	got, _ := ListMessagesPage(conn, room.ID, MessagePage{Limit: 10})
	if len(got) != 1 || got[0].ReplyTo != nil {
		t.Errorf("unexpected messages after cleanup: %+v", got)
	}
}

func TestReactions(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	m := insertFrom(t, conn, room, u, "x", 0)

	if err := SetReaction(conn, m.ID, "u:1", "🦄"); !errors.Is(err, ErrInvalidReaction) {
		t.Errorf("unknown emoji: err = %v, want ErrInvalidReaction", err)
	}
	for _, key := range []string{"u:1", "g:Mavi Kedi"} {
		if err := SetReaction(conn, m.ID, key, "👍"); err != nil {
			t.Fatalf("react: %v", err)
		}
	}
	if err := SetReaction(conn, m.ID, "u:1", "👍"); err != nil {
		t.Errorf("repeating a reaction must be a no-op, got %v", err)
	}
	if err := SetReaction(conn, m.ID, "u:2", "❤️"); err != nil {
		t.Fatalf("react: %v", err)
	}
	got, _ := GetMessage(conn, m.ID)
	if len(got.Reactions) != 2 || got.Reactions[0].Emoji != "👍" || got.Reactions[0].Count != 2 {
		t.Errorf("unexpected reactions: %+v", got.Reactions)
	}
	if err := RemoveReaction(conn, m.ID, "u:1", "👍"); err != nil {
		t.Fatalf("remove: %v", err)
	}
	got, _ = GetMessage(conn, m.ID)
	if got.Reactions[0].Count != 1 {
		t.Errorf("count after remove = %d", got.Reactions[0].Count)
	}
	if err := SetReaction(conn, 9999, "u:1", "👍"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing message: err = %v, want ErrNotFound", err)
	}
}

func TestMigrate_BackfillsSenderUserID(t *testing.T) {
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	conn.Exec("PRAGMA foreign_keys = ON")
	// Faz 1 şeması: yeni sütunlar yok.
	legacy := `
CREATE TABLE rooms (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE, created_at INTEGER NOT NULL, guest_can_view INTEGER NOT NULL DEFAULT 0, guest_can_write INTEGER NOT NULL DEFAULT 0);
CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, role TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE files (id INTEGER PRIMARY KEY AUTOINCREMENT, room_id INTEGER NOT NULL, original_name TEXT NOT NULL, stored_path TEXT NOT NULL, size_bytes INTEGER NOT NULL, uploaded_at INTEGER NOT NULL);
CREATE TABLE messages (id INTEGER PRIMARY KEY AUTOINCREMENT, room_id INTEGER NOT NULL, sender_name TEXT NOT NULL, type TEXT NOT NULL, content TEXT NOT NULL DEFAULT '', file_id INTEGER, created_at INTEGER NOT NULL);
INSERT INTO rooms (name, created_at) VALUES ('Genel', 1);
INSERT INTO users (username, password_hash, role, created_at) VALUES ('Ayşe', 'x', 'member', 1);
INSERT INTO messages (room_id, sender_name, type, content, created_at) VALUES (1, 'Ayşe', 'text', 'a', 1), (1, 'Mavi Kedi', 'text', 'b', 1), (1, 'Ayşe (misafir)', 'text', 'c', 1);`
	if _, err := conn.Exec(legacy); err != nil {
		t.Fatalf("legacy schema: %v", err)
	}
	if err := migrate(conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	rows, _ := conn.Query("SELECT content, sender_user_id FROM messages ORDER BY id")
	defer rows.Close()
	want := map[string]bool{"a": true, "b": false, "c": false}
	for rows.Next() {
		var content string
		var uid sql.NullInt64
		rows.Scan(&content, &uid)
		if uid.Valid != want[content] {
			t.Errorf("message %q: sender_user_id valid = %v, want %v", content, uid.Valid, want[content])
		}
	}
}
