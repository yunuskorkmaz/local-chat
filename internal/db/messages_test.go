package db

import (
	"database/sql"
	"fmt"
	"slices"
	"testing"
)

func TestInsertTextMessageAndList(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	if _, err := InsertTextMessage(conn, room.ID, "Yunus", "merhaba"); err != nil {
		t.Fatalf("insert text message: %v", err)
	}

	messages, err := ListMessagesPage(conn, room.ID, MessagePage{Limit: 100})
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}
	if messages[0].Type != "text" || messages[0].Content != "merhaba" || messages[0].File != nil {
		t.Errorf("unexpected message: %+v", messages[0])
	}
}

func TestInsertFileMessageAndList(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	file, err := InsertFile(conn, room.ID, "photo.jpg", "/data/files/a.jpg", 100)
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}

	if _, err := InsertFileMessage(conn, room.ID, "Es", file.ID); err != nil {
		t.Fatalf("insert file message: %v", err)
	}

	messages, err := ListMessagesPage(conn, room.ID, MessagePage{Limit: 100})
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}
	if messages[0].Type != "file" || messages[0].File == nil || messages[0].File.OriginalName != "photo.jpg" {
		t.Errorf("unexpected message: %+v", messages[0])
	}
}

func TestListMessages_OrderedByCreatedAt(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	if _, err := InsertTextMessage(conn, room.ID, "A", "first"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := InsertTextMessage(conn, room.ID, "B", "second"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	messages, err := ListMessagesPage(conn, room.ID, MessagePage{Limit: 100})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(messages) != 2 || messages[0].Content != "first" || messages[1].Content != "second" {
		t.Errorf("unexpected order: %+v", messages)
	}
}

// seedMessages inserts n text messages into the room and returns their ids
// in insertion order.
func seedMessages(t *testing.T, conn *sql.DB, roomID int64, n int) []int64 {
	t.Helper()
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		m, err := InsertTextMessage(conn, roomID, "A", fmt.Sprintf("m%d", i+1))
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
		ids = append(ids, m.ID)
	}
	return ids
}

func pageIDs(msgs []MessageView) []int64 {
	out := make([]int64, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, m.ID)
	}
	return out
}

func openWithRoom(t *testing.T) (*sql.DB, Room) {
	t.Helper()
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	return conn, room
}

func TestListMessagesPage_LatestByDefault(t *testing.T) {
	conn, room := openWithRoom(t)
	ids := seedMessages(t, conn, room.ID, 120)

	got, err := ListMessagesPage(conn, room.ID, MessagePage{Limit: 50})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !slices.Equal(pageIDs(got), ids[70:]) {
		t.Errorf("got ids %v, want %v", pageIDs(got), ids[70:])
	}
}

func TestListMessagesPage_Before(t *testing.T) {
	conn, room := openWithRoom(t)
	ids := seedMessages(t, conn, room.ID, 120)

	got, err := ListMessagesPage(conn, room.ID, MessagePage{Before: ids[70], Limit: 50})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !slices.Equal(pageIDs(got), ids[20:70]) {
		t.Errorf("got ids %v, want %v", pageIDs(got), ids[20:70])
	}

	got, err = ListMessagesPage(conn, room.ID, MessagePage{Before: ids[0], Limit: 50})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty page before the first message, got %v", pageIDs(got))
	}
}

func TestListMessagesPage_After(t *testing.T) {
	conn, room := openWithRoom(t)
	ids := seedMessages(t, conn, room.ID, 120)

	got, err := ListMessagesPage(conn, room.ID, MessagePage{After: ids[99], Limit: 50})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !slices.Equal(pageIDs(got), ids[100:]) {
		t.Errorf("got ids %v, want %v", pageIDs(got), ids[100:])
	}

	got, err = ListMessagesPage(conn, room.ID, MessagePage{After: ids[0], Limit: 3})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if !slices.Equal(pageIDs(got), ids[1:4]) {
		t.Errorf("after with small limit must return the oldest newer ones, got %v", pageIDs(got))
	}

	got, err = ListMessagesPage(conn, room.ID, MessagePage{After: ids[119], Limit: 50})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty page after the last message, got %v", pageIDs(got))
	}
}

func TestListMessagesPage_OtherRoomExcluded(t *testing.T) {
	conn, room := openWithRoom(t)
	other, err := CreateRoom(conn, "Diğer")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	seedMessages(t, conn, other.ID, 3)
	ids := seedMessages(t, conn, room.ID, 2)

	for _, p := range []MessagePage{{Limit: 50}, {Before: ids[1] + 10, Limit: 50}, {After: 0, Limit: 50}} {
		got, err := ListMessagesPage(conn, room.ID, p)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if !slices.Equal(pageIDs(got), ids) {
			t.Errorf("page %+v: got %v, want %v", p, pageIDs(got), ids)
		}
	}
}
