package db

import (
	"testing"
)

func TestCreateMember_AddsToGenel(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	u, err := CreateUser(conn, "alice", "secret", "member")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.Username != "alice" || u.Role != "member" {
		t.Fatalf("unexpected user: %+v", u)
	}
	if u.ID == 0 {
		t.Fatal("expected non-zero user ID")
	}

	genel, err := GetRoomByName(conn, "Genel")
	if err != nil {
		t.Fatalf("GetRoomByName: %v", err)
	}

	var n int
	err = conn.QueryRow(
		`SELECT COUNT(*) FROM room_members WHERE room_id = ? AND user_id = ?`,
		genel.ID, u.ID,
	).Scan(&n)
	if err != nil {
		t.Fatalf("query room_members: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected member in Genel, count=%d", n)
	}
}

func TestBootstrapAdmin_OnceThenNoop(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	if err := BootstrapAdmin(conn, "admin:pass"); err != nil {
		t.Fatalf("first BootstrapAdmin: %v", err)
	}

	count, err := CountUsers(conn)
	if err != nil {
		t.Fatalf("CountUsers: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 user after bootstrap, got %d", count)
	}

	u, err := GetUserByUsername(conn, "admin")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if u.Role != "admin" {
		t.Fatalf("expected admin role, got %q", u.Role)
	}

	if err := BootstrapAdmin(conn, "other:pass"); err != nil {
		t.Fatalf("second BootstrapAdmin: %v", err)
	}
	count, err = CountUsers(conn)
	if err != nil {
		t.Fatalf("CountUsers: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected still 1 user after second bootstrap, got %d", count)
	}
}

func TestBootstrapAdmin_InvalidFormat(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	if err := BootstrapAdmin(conn, "nocolon"); err == nil {
		t.Fatal("expected error for invalid bootstrap format")
	}
}

func TestCreateUser_InvalidRole(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	if _, err := CreateUser(conn, "bob", "pass", "guest"); err == nil {
		t.Fatal("expected error for invalid role")
	}
	if _, err := CreateUser(conn, "bob", "pass", "moderator"); err == nil {
		t.Fatal("expected error for invalid role")
	}
}

func TestEnsureGenel_Idempotent(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	r1, err := EnsureGenel(conn)
	if err != nil {
		t.Fatalf("first EnsureGenel: %v", err)
	}
	if r1.Name != "Genel" {
		t.Fatalf("expected name Genel, got %q", r1.Name)
	}

	r2, err := EnsureGenel(conn)
	if err != nil {
		t.Fatalf("second EnsureGenel: %v", err)
	}
	if r1.ID != r2.ID {
		t.Fatalf("expected same Genel room, got %d vs %d", r1.ID, r2.ID)
	}

	rooms, err := ListRooms(conn)
	if err != nil {
		t.Fatalf("ListRooms: %v", err)
	}
	if len(rooms) != 1 {
		t.Fatalf("expected 1 room, got %d", len(rooms))
	}
}

func TestUpdateUserRole_ToMember_AddsGenel(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	u, err := CreateUser(conn, "carol", "pass", "admin")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	if err := UpdateUserRole(conn, u.ID, "member"); err != nil {
		t.Fatalf("UpdateUserRole: %v", err)
	}

	got, err := GetUserByID(conn, u.ID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if got.Role != "member" {
		t.Fatalf("expected member, got %q", got.Role)
	}

	genel, err := GetRoomByName(conn, "Genel")
	if err != nil {
		t.Fatalf("GetRoomByName: %v", err)
	}
	var n int
	err = conn.QueryRow(
		`SELECT COUNT(*) FROM room_members WHERE room_id = ? AND user_id = ?`,
		genel.ID, u.ID,
	).Scan(&n)
	if err != nil {
		t.Fatalf("query room_members: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected member in Genel after role change, count=%d", n)
	}
}
