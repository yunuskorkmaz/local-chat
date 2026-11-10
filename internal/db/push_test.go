package db

import (
	"slices"
	"testing"
)

func endpointsOf(subs []PushSubscription) []string {
	out := make([]string, 0, len(subs))
	for _, s := range subs {
		out = append(out, s.Endpoint)
	}
	slices.Sort(out)
	return out
}

func TestSavePushSubscription_UpsertsByEndpoint(t *testing.T) {
	conn, a, room := newUserAndRoom(t)
	b, _ := CreateUser(conn, "Mehmet", "pass", "member")
	if err := SavePushSubscription(conn, a.ID, "https://push.example/1", "k1", "a1"); err != nil {
		t.Fatalf("save: %v", err)
	}
	// Aynı tarayıcıda başka hesaba geçilince abonelik yeni hesaba taşınır.
	if err := SavePushSubscription(conn, b.ID, "https://push.example/1", "k2", "a2"); err != nil {
		t.Fatalf("re-save: %v", err)
	}
	subs, err := PushRecipients(conn, room.ID, 0)
	if err != nil {
		t.Fatalf("recipients: %v", err)
	}
	if len(subs) != 1 || subs[0].UserID != b.ID || subs[0].P256dh != "k2" {
		t.Errorf("unexpected subscriptions: %+v", subs)
	}
	if err := DeletePushSubscription(conn, a.ID, "https://push.example/1"); err != nil {
		t.Fatalf("delete by wrong user: %v", err)
	}
	if subs, _ = PushRecipients(conn, room.ID, 0); len(subs) != 1 {
		t.Error("another user's delete must not remove the subscription")
	}
	if err := DeletePushSubscription(conn, b.ID, "https://push.example/1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if subs, _ = PushRecipients(conn, room.ID, 0); len(subs) != 0 {
		t.Error("subscription should be gone")
	}
}

func TestPushRecipients_SelectionRules(t *testing.T) {
	conn, sender, room := newUserAndRoom(t) // Ayşe, Genel üyesi
	member, _ := CreateUser(conn, "Mehmet", "pass", "member")
	muter, _ := CreateUser(conn, "Zeynep", "pass", "member")
	admin, _ := CreateUser(conn, "Yunus", "pass", "admin")
	outsider, _ := CreateUser(conn, "Dışarıdaki", "pass", "member")
	secret, _ := CreateRoom(conn, "Gizli")
	for _, u := range []User{sender, member, muter} {
		AddRoomMember(conn, secret.ID, u.ID)
	}
	// outsider yalnız Genel'de; Gizli oda için alıcı olmamalı.
	for i, u := range []User{sender, member, muter, admin, outsider} {
		if err := SavePushSubscription(conn, u.ID, "https://push.example/"+u.Username, "k", "a"); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	if err := SetRoomMuted(conn, muter.ID, secret.ID, true); err != nil {
		t.Fatalf("mute: %v", err)
	}

	got, err := PushRecipients(conn, secret.ID, sender.ID)
	if err != nil {
		t.Fatalf("recipients: %v", err)
	}
	want := []string{"https://push.example/Mehmet", "https://push.example/Yunus"}
	if !slices.Equal(endpointsOf(got), want) {
		t.Errorf("recipients = %v, want %v (no sender, muted, outsider)", endpointsOf(got), want)
	}

	// Genel'de sessize alma yok: Zeynep de alıcı.
	got, _ = PushRecipients(conn, room.ID, sender.ID)
	if !slices.Contains(endpointsOf(got), "https://push.example/Zeynep") {
		t.Errorf("mute in one room must not affect another: %v", endpointsOf(got))
	}
	if err := SetRoomMuted(conn, muter.ID, secret.ID, false); err != nil {
		t.Fatalf("unmute: %v", err)
	}
	got, _ = PushRecipients(conn, secret.ID, sender.ID)
	if !slices.Contains(endpointsOf(got), "https://push.example/Zeynep") {
		t.Errorf("unmuted user should receive pushes: %v", endpointsOf(got))
	}
}

func TestListRoomSummaries_ReportsMuted(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	if summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID).Muted {
		t.Fatal("rooms start unmuted")
	}
	SetRoomMuted(conn, u.ID, room.ID, true)
	if !summaryFor(t, conn, u.ID, u.Username, u.Role, room.ID).Muted {
		t.Error("muted room must be reported as muted")
	}
}

func TestPushTables_CascadeOnUserDelete(t *testing.T) {
	conn, u, room := newUserAndRoom(t)
	SavePushSubscription(conn, u.ID, "https://push.example/x", "k", "a")
	SetRoomMuted(conn, u.ID, room.ID, true)
	if err := DeleteUser(conn, u.ID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	for _, table := range []string{"push_subscriptions", "room_mutes"} {
		var n int
		conn.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n)
		if n != 0 {
			t.Errorf("%s rows left after user delete: %d", table, n)
		}
	}
}
