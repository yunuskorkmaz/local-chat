package db

import "testing"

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

	messages, err := ListMessages(conn, room.ID)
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

	messages, err := ListMessages(conn, room.ID)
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

	messages, err := ListMessages(conn, room.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(messages) != 2 || messages[0].Content != "first" || messages[1].Content != "second" {
		t.Errorf("unexpected order: %+v", messages)
	}
}
