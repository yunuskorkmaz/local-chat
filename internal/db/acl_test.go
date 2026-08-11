package db

import (
	"testing"
)

func TestCanViewRoom_AdminMemberGuest(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	admin, err := CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("CreateUser admin: %v", err)
	}
	member, err := CreateUser(conn, "alice", "pass", "member")
	if err != nil {
		t.Fatalf("CreateUser member: %v", err)
	}

	publicRoom, err := CreateRoom(conn, "Public")
	if err != nil {
		t.Fatalf("CreateRoom Public: %v", err)
	}
	privateRoom, err := CreateRoom(conn, "Private")
	if err != nil {
		t.Fatalf("CreateRoom Private: %v", err)
	}
	if err := SetRoomAccess(conn, publicRoom.ID, []int64{member.ID}, true, false); err != nil {
		t.Fatalf("SetRoomAccess Public: %v", err)
	}
	if err := SetRoomAccess(conn, privateRoom.ID, nil, false, false); err != nil {
		t.Fatalf("SetRoomAccess Private: %v", err)
	}

	cases := []struct {
		name   string
		userID int64
		role   string
		roomID int64
		want   bool
	}{
		{"admin views public", admin.ID, "admin", publicRoom.ID, true},
		{"admin views private", admin.ID, "admin", privateRoom.ID, true},
		{"member views joined", member.ID, "member", publicRoom.ID, true},
		{"member cannot view unjoined", member.ID, "member", privateRoom.ID, false},
		{"guest views guest_can_view", 0, "guest", publicRoom.ID, true},
		{"guest cannot view private", 0, "guest", privateRoom.ID, false},
		{"missing room", admin.ID, "admin", 99999, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CanViewRoom(conn, tc.userID, tc.role, tc.roomID)
			if err != nil {
				t.Fatalf("CanViewRoom: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCanWriteRoom_AdminMemberGuest(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	admin, err := CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("CreateUser admin: %v", err)
	}
	member, err := CreateUser(conn, "alice", "pass", "member")
	if err != nil {
		t.Fatalf("CreateUser member: %v", err)
	}

	room, err := CreateRoom(conn, "Writers")
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	other, err := CreateRoom(conn, "Other")
	if err != nil {
		t.Fatalf("CreateRoom Other: %v", err)
	}
	if err := SetRoomAccess(conn, room.ID, []int64{member.ID}, true, false); err != nil {
		t.Fatalf("SetRoomAccess: %v", err)
	}

	writable, err := CreateRoom(conn, "GuestWrite")
	if err != nil {
		t.Fatalf("CreateRoom GuestWrite: %v", err)
	}
	if err := SetRoomAccess(conn, writable.ID, nil, true, true); err != nil {
		t.Fatalf("SetRoomAccess GuestWrite: %v", err)
	}

	cases := []struct {
		name   string
		userID int64
		role   string
		roomID int64
		want   bool
	}{
		{"admin can write", admin.ID, "admin", room.ID, true},
		{"admin can write other", admin.ID, "admin", other.ID, true},
		{"member can write joined", member.ID, "member", room.ID, true},
		{"member cannot write unjoined", member.ID, "member", other.ID, false},
		{"guest cannot write view-only", 0, "guest", room.ID, false},
		{"guest cannot write other", 0, "guest", other.ID, false},
		{"guest can write when allowed", 0, "guest", writable.ID, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CanWriteRoom(conn, tc.userID, tc.role, tc.roomID)
			if err != nil {
				t.Fatalf("CanWriteRoom: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestListVisibleRooms_AdminMemberGuest(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	admin, err := CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("CreateUser admin: %v", err)
	}
	member, err := CreateUser(conn, "alice", "pass", "member")
	if err != nil {
		t.Fatalf("CreateUser member: %v", err)
	}

	publicRoom, err := CreateRoom(conn, "Public")
	if err != nil {
		t.Fatalf("CreateRoom Public: %v", err)
	}
	memberOnly, err := CreateRoom(conn, "MemberOnly")
	if err != nil {
		t.Fatalf("CreateRoom MemberOnly: %v", err)
	}
	hidden, err := CreateRoom(conn, "Hidden")
	if err != nil {
		t.Fatalf("CreateRoom Hidden: %v", err)
	}

	if err := SetRoomAccess(conn, publicRoom.ID, []int64{member.ID}, true, false); err != nil {
		t.Fatalf("SetRoomAccess Public: %v", err)
	}
	if err := SetRoomAccess(conn, memberOnly.ID, []int64{member.ID}, false, false); err != nil {
		t.Fatalf("SetRoomAccess MemberOnly: %v", err)
	}
	if err := SetRoomAccess(conn, hidden.ID, nil, false, false); err != nil {
		t.Fatalf("SetRoomAccess Hidden: %v", err)
	}

	genel, err := GetRoomByName(conn, "Genel")
	if err != nil {
		t.Fatalf("GetRoomByName Genel: %v", err)
	}

	adminRooms, err := ListVisibleRooms(conn, admin.ID, "admin")
	if err != nil {
		t.Fatalf("ListVisibleRooms admin: %v", err)
	}
	if len(adminRooms) != 4 { // Genel + Public + MemberOnly + Hidden
		t.Fatalf("admin expected 4 rooms, got %d", len(adminRooms))
	}

	memberRooms, err := ListVisibleRooms(conn, member.ID, "member")
	if err != nil {
		t.Fatalf("ListVisibleRooms member: %v", err)
	}
	memberNames := roomNames(memberRooms)
	if !containsName(memberNames, genel.Name) || !containsName(memberNames, "Public") || !containsName(memberNames, "MemberOnly") {
		t.Fatalf("member rooms missing expected: %v", memberNames)
	}
	if containsName(memberNames, "Hidden") {
		t.Fatalf("member should not see Hidden: %v", memberNames)
	}

	guestRooms, err := ListVisibleRooms(conn, 0, "guest")
	if err != nil {
		t.Fatalf("ListVisibleRooms guest: %v", err)
	}
	guestNames := roomNames(guestRooms)
	if len(guestRooms) != 1 || guestNames[0] != "Public" {
		t.Fatalf("guest expected only Public, got %v", guestNames)
	}
	if !guestRooms[0].GuestCanView {
		t.Fatal("guest visible room should have GuestCanView true")
	}
}

func TestSetRoomAccess_ReplacesMembersAndGuestFlag(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	u1, err := CreateUser(conn, "u1", "pass", "member")
	if err != nil {
		t.Fatalf("CreateUser u1: %v", err)
	}
	u2, err := CreateUser(conn, "u2", "pass", "member")
	if err != nil {
		t.Fatalf("CreateUser u2: %v", err)
	}
	room, err := CreateRoom(conn, "ACL")
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}

	if err := SetRoomAccess(conn, room.ID, []int64{u1.ID}, false, false); err != nil {
		t.Fatalf("SetRoomAccess first: %v", err)
	}
	ids, err := ListRoomMemberIDs(conn, room.ID)
	if err != nil {
		t.Fatalf("ListRoomMemberIDs: %v", err)
	}
	if len(ids) != 1 || ids[0] != u1.ID {
		t.Fatalf("expected [%d], got %v", u1.ID, ids)
	}
	r, err := GetRoomByID(conn, room.ID)
	if err != nil {
		t.Fatalf("GetRoomByID: %v", err)
	}
	if r.GuestCanView || r.GuestCanWrite {
		t.Fatal("expected guest flags false")
	}

	if err := SetRoomAccess(conn, room.ID, []int64{u2.ID}, true, true); err != nil {
		t.Fatalf("SetRoomAccess second: %v", err)
	}
	ids, err = ListRoomMemberIDs(conn, room.ID)
	if err != nil {
		t.Fatalf("ListRoomMemberIDs after replace: %v", err)
	}
	if len(ids) != 1 || ids[0] != u2.ID {
		t.Fatalf("expected [%d] after replace, got %v", u2.ID, ids)
	}
	r, err = GetRoomByID(conn, room.ID)
	if err != nil {
		t.Fatalf("GetRoomByID after replace: %v", err)
	}
	if !r.GuestCanView || !r.GuestCanWrite {
		t.Fatal("expected guest_can_view and guest_can_write true")
	}

	// empty member set clears memberships
	if err := SetRoomAccess(conn, room.ID, nil, false, false); err != nil {
		t.Fatalf("SetRoomAccess clear: %v", err)
	}
	ids, err = ListRoomMemberIDs(conn, room.ID)
	if err != nil {
		t.Fatalf("ListRoomMemberIDs after clear: %v", err)
	}
	if len(ids) != 0 {
		t.Fatalf("expected empty members, got %v", ids)
	}
}

func roomNames(rooms []Room) []string {
	names := make([]string, len(rooms))
	for i, r := range rooms {
		names[i] = r.Name
	}
	return names
}

func containsName(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}
