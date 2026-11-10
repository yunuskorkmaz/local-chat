package db

import "testing"

func TestInsertAndGetFile(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	f, err := InsertFile(conn, room.ID, "photo.jpg", "/data/files/abc.jpg", 12345)
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}

	got, err := GetFile(conn, f.ID)
	if err != nil {
		t.Fatalf("get file: %v", err)
	}
	if got.OriginalName != "photo.jpg" || got.SizeBytes != 12345 {
		t.Errorf("unexpected file record: %+v", got)
	}
}

func TestListFilesOlderThan(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	old, err := InsertFile(conn, room.ID, "old.txt", "/data/files/old.txt", 10)
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}
	if _, err := conn.Exec("UPDATE files SET uploaded_at = 100 WHERE id = ?", old.ID); err != nil {
		t.Fatalf("backdate file: %v", err)
	}

	if _, err := InsertFile(conn, room.ID, "new.txt", "/data/files/new.txt", 10); err != nil {
		t.Fatalf("insert file: %v", err)
	}

	results, err := ListFilesOlderThan(conn, 1000)
	if err != nil {
		t.Fatalf("list old files: %v", err)
	}
	if len(results) != 1 || results[0].ID != old.ID {
		t.Errorf("expected only the backdated file, got %+v", results)
	}
}

func TestDeleteFile(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	f, err := InsertFile(conn, room.ID, "a.txt", "/data/files/a.txt", 1)
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}

	if err := DeleteFile(conn, f.ID); err != nil {
		t.Fatalf("delete file: %v", err)
	}

	if _, err := GetFile(conn, f.ID); err == nil {
		t.Fatal("expected error getting deleted file")
	}
}

func TestIsImageName(t *testing.T) {
	cases := map[string]bool{
		"a.PNG": true, "a.jpg": true, "b.jpeg": true, "c.gif": true, "a.webp": true,
		"a.svg": false, "a.heic": false, "png": false, "a.pdf": false, "": false,
	}
	for name, want := range cases {
		if got := IsImageName(name); got != want {
			t.Errorf("IsImageName(%q) = %v, want %v", name, got, want)
		}
	}
}
