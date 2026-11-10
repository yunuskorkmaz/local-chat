package db

import (
	"database/sql"
	"strings"
	"testing"
	"unicode/utf8"
)

func summaryFor(t *testing.T, conn *sql.DB, userID int64, username, role string, roomID int64) RoomSummary {
	t.Helper()
	summaries, err := ListRoomSummaries(conn, userID, username, role)
	if err != nil {
		t.Fatalf("list summaries: %v", err)
	}
	for _, s := range summaries {
		if s.ID == roomID {
			return s
		}
	}
	t.Fatalf("room %d not in summaries", roomID)
	return RoomSummary{}
}

func memberWithRoom(t *testing.T) (*sql.DB, User, Room) {
	t.Helper()
	conn, room := openWithRoom(t)
	u, err := CreateUser(conn, "Ayşe", "pass", "member")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := AddRoomMember(conn, room.ID, u.ID); err != nil && !strings.Contains(err.Error(), "UNIQUE") {
		t.Fatalf("add member: %v", err)
	}
	return conn, u, room
}

func TestListRoomSummaries_FirstListingMarksHistoryRead(t *testing.T) {
	conn, u, room := memberWithRoom(t)
	seedMessages(t, conn, room.ID, 3)

	if got := summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID).UnreadCount; got != 0 {
		t.Fatalf("first listing: unread = %d, want 0", got)
	}
	seedMessages(t, conn, room.ID, 2)
	if got := summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID).UnreadCount; got != 2 {
		t.Errorf("after two new messages: unread = %d, want 2", got)
	}
}

func TestListRoomSummaries_OwnMessagesNotUnread(t *testing.T) {
	conn, u, room := memberWithRoom(t)
	summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID)
	for _, text := range []string{"bir", "iki"} {
		if _, err := InsertTextMessage(conn, room.ID, u.Username, text); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	if got := summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID).UnreadCount; got != 0 {
		t.Errorf("own messages counted as unread: %d", got)
	}
}

func TestMarkRoomRead_NeverMovesBackwards(t *testing.T) {
	conn, u, room := memberWithRoom(t)
	summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID)
	ids := seedMessages(t, conn, room.ID, 5)

	if err := MarkRoomRead(conn, u.ID, room.ID, ids[4]); err != nil {
		t.Fatalf("mark read: %v", err)
	}
	if err := MarkRoomRead(conn, u.ID, room.ID, ids[2]); err != nil {
		t.Fatalf("mark read backwards: %v", err)
	}
	if got := summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID).UnreadCount; got != 0 {
		t.Errorf("unread = %d after marking the last message read, want 0", got)
	}
}

func TestMarkRoomRead_PartialProgress(t *testing.T) {
	conn, u, room := memberWithRoom(t)
	summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID)
	ids := seedMessages(t, conn, room.ID, 5)
	if err := MarkRoomRead(conn, u.ID, room.ID, ids[2]); err != nil {
		t.Fatalf("mark read: %v", err)
	}
	if got := summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID).UnreadCount; got != 2 {
		t.Errorf("unread = %d, want 2", got)
	}
}

func TestListRoomSummaries_LastMessageAndOrder(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()
	admin, err := CreateUser(conn, "Yunus", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	a, _ := CreateRoom(conn, "A")
	b, _ := CreateRoom(conn, "B")
	c, _ := CreateRoom(conn, "C")
	if _, err := InsertTextMessage(conn, a.ID, "Ayşe", "eski"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	last, err := InsertTextMessage(conn, b.ID, "Mehmet", "satır bir\nsatır iki")
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	// Aynı saniyede yazılan mesajlarda sıra id ile belirlenir.
	summaries, err := ListRoomSummaries(conn, admin.ID, admin.Username, admin.Role)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var names []string
	for _, s := range summaries {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "B,A,C" {
		t.Fatalf("order = %v, want B,A,C", names)
	}
	sb := summaries[0]
	if sb.LatestMessageID != last.ID || sb.LastMessage == nil ||
		sb.LastMessage.SenderName != "Mehmet" || sb.LastMessage.Preview != "satır bir satır iki" {
		t.Errorf("unexpected summary for B: %+v %+v", sb, sb.LastMessage)
	}
	if sc := summaries[2]; sc.ID != c.ID || sc.LastMessage != nil || sc.LatestMessageID != 0 {
		t.Errorf("empty room C should have no last message: %+v", sc)
	}
}

func TestListRoomSummaries_PreviewForFiles(t *testing.T) {
	conn, room := openWithRoom(t)
	admin, err := CreateUser(conn, "Yunus", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	preview := func() string {
		return summaryFor(t, conn, admin.ID, admin.Username, admin.Role, room.ID).LastMessage.Preview
	}

	img, _ := InsertFile(conn, room.ID, "foto.JPG", "/x/a.jpg", 10)
	if _, err := InsertFileMessage(conn, room.ID, "A", img.ID); err != nil {
		t.Fatalf("insert file message: %v", err)
	}
	if got := preview(); got != "📷 Fotoğraf" {
		t.Errorf("image preview = %q", got)
	}

	doc, _ := InsertFile(conn, room.ID, "rapor.pdf", "/x/b.pdf", 10)
	if _, err := InsertFileMessage(conn, room.ID, "A", doc.ID); err != nil {
		t.Fatalf("insert file message: %v", err)
	}
	if got := preview(); got != "📎 rapor.pdf" {
		t.Errorf("file preview = %q", got)
	}

	if _, err := InsertTextMessage(conn, room.ID, "A", strings.Repeat("ğ", 100)); err != nil {
		t.Fatalf("insert: %v", err)
	}
	got := preview()
	if utf8.RuneCountInString(got) != 80 || !strings.HasSuffix(got, "…") {
		t.Errorf("long preview has %d runes: %q", utf8.RuneCountInString(got), got)
	}
}

func TestListRoomSummaries_GuestWritesNothing(t *testing.T) {
	conn, room := openWithRoom(t)
	if err := SetRoomAccess(conn, room.ID, nil, true, false); err != nil {
		t.Fatalf("set access: %v", err)
	}
	seedMessages(t, conn, room.ID, 2)
	s := summaryFor(t, conn, 0, "", "guest", room.ID)
	if s.UnreadCount != 0 || s.LastMessage == nil {
		t.Errorf("guest summary: %+v", s)
	}
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM room_reads").Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Errorf("guest listing wrote %d room_reads rows", n)
	}
}

func TestRoomReads_CascadeOnUserDelete(t *testing.T) {
	conn, u, room := memberWithRoom(t)
	summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID)
	if err := DeleteUser(conn, u.ID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	var n int
	if err := conn.QueryRow("SELECT COUNT(*) FROM room_reads WHERE user_id = ?", u.ID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 0 {
		t.Errorf("room_reads rows left after user delete: %d", n)
	}
}
