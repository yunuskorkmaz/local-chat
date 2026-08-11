package db

import "testing"

func TestCreateAndListRooms(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	if _, err := CreateRoom(conn, "Genel"); err != nil {
		t.Fatalf("create room: %v", err)
	}
	if _, err := CreateRoom(conn, "Dosyalar"); err != nil {
		t.Fatalf("create room: %v", err)
	}

	rooms, err := ListRooms(conn)
	if err != nil {
		t.Fatalf("list rooms: %v", err)
	}
	if len(rooms) != 2 {
		t.Fatalf("expected 2 rooms, got %d", len(rooms))
	}
	if rooms[0].Name != "Genel" || rooms[1].Name != "Dosyalar" {
		t.Errorf("unexpected room order/names: %+v", rooms)
	}
	if rooms[0].GuestCanView || rooms[1].GuestCanView {
		t.Errorf("expected GuestCanView false by default: %+v", rooms)
	}
}

func TestCreateRoom_DuplicateName(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	if _, err := CreateRoom(conn, "Genel"); err != nil {
		t.Fatalf("create room: %v", err)
	}
	if _, err := CreateRoom(conn, "Genel"); err == nil {
		t.Fatal("expected error creating duplicate room name")
	}
}
