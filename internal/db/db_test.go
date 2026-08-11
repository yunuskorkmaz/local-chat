package db

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestOpen_CreatesSchema(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer conn.Close()

	for _, table := range []string{"rooms", "messages", "files", "users", "room_members"} {
		var name string
		err := conn.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name)
		if err != nil {
			t.Errorf("expected table %s to exist: %v", table, err)
		}
	}

	has, err := columnExists(conn, "rooms", "guest_can_view")
	if err != nil {
		t.Fatalf("check guest_can_view: %v", err)
	}
	if !has {
		t.Fatal("expected rooms.guest_can_view column to exist")
	}
	hasWrite, err := columnExists(conn, "rooms", "guest_can_write")
	if err != nil {
		t.Fatalf("check guest_can_write: %v", err)
	}
	if !hasWrite {
		t.Fatal("expected rooms.guest_can_write column to exist")
	}
}

func TestMigrate_AddsGuestCanViewToLegacyRooms(t *testing.T) {
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Exec(`
		CREATE TABLE rooms (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			created_at INTEGER NOT NULL
		);
	`); err != nil {
		t.Fatalf("create legacy rooms: %v", err)
	}

	if err := migrate(conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := migrate(conn); err != nil {
		t.Fatalf("second migrate (idempotent): %v", err)
	}

	has, err := columnExists(conn, "rooms", "guest_can_view")
	if err != nil {
		t.Fatalf("check column: %v", err)
	}
	if !has {
		t.Fatal("expected guest_can_view after migrate")
	}
}
