package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

type recordingNotifier struct{ got []db.MessageView }

func (r *recordingNotifier) NotifyMessage(m db.MessageView) { r.got = append(r.got, m) }

type pushFixture struct {
	conn   *sql.DB
	mux    *http.ServeMux
	member db.User
	admin  db.User
	room   db.Room
	notif  *recordingNotifier
}

func newPushFixture(t *testing.T) *pushFixture {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	f := &pushFixture{conn: conn, notif: &recordingNotifier{}}
	f.member, _ = db.CreateUser(conn, "ayse", "pass", "member")
	f.admin, _ = db.CreateUser(conn, "yunus", "pass", "admin")
	f.room, _ = db.EnsureGenel(conn)
	hidden, _ := db.CreateRoom(conn, "Gizli")
	_ = hidden

	f.mux = http.NewServeMux()
	f.mux.HandleFunc("GET /api/push/key", PushKeyHandler("PUBKEY"))
	f.mux.HandleFunc("POST /api/push/subscribe", PushSubscribeHandler(conn))
	f.mux.HandleFunc("DELETE /api/push/subscribe", PushUnsubscribeHandler(conn))
	f.mux.HandleFunc("PUT /api/rooms/{roomID}/mute", MuteRoomHandler(conn, true))
	f.mux.HandleFunc("DELETE /api/rooms/{roomID}/mute", MuteRoomHandler(conn, false))
	f.mux.HandleFunc("POST /api/rooms/{roomID}/messages", CreateMessageHandler(conn, ws.NewHub(), f.notif))
	return f
}

func (f *pushFixture) do(u *db.User, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if u != nil {
		req = withAuth(req, *u)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

const goodSub = `{"endpoint":"https://fcm.googleapis.com/fcm/send/abc","keys":{"p256dh":"BP-key","auth":"auth-secret"}}`

func TestPushKeyHandler(t *testing.T) {
	f := newPushFixture(t)
	rec := f.do(nil, http.MethodGet, "/api/push/key", "")
	var out map[string]string
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != http.StatusOK || out["public_key"] != "PUBKEY" {
		t.Errorf("unexpected key response: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPushSubscribeHandler(t *testing.T) {
	f := newPushFixture(t)
	if rec := f.do(nil, http.MethodPost, "/api/push/subscribe", goodSub); rec.Code != http.StatusForbidden {
		t.Errorf("guest: expected 403, got %d", rec.Code)
	}
	for _, bad := range []string{
		`nope`,
		`{"endpoint":"http://insecure.example/x","keys":{"p256dh":"a","auth":"b"}}`,
		`{"endpoint":"https://x.example/y","keys":{"p256dh":"","auth":"b"}}`,
		`{"endpoint":"https://x.example/y","keys":{"p256dh":"a"}}`,
	} {
		if rec := f.do(&f.member, http.MethodPost, "/api/push/subscribe", bad); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", bad, rec.Code)
		}
	}
	if rec := f.do(&f.member, http.MethodPost, "/api/push/subscribe", goodSub); rec.Code != http.StatusNoContent {
		t.Fatalf("subscribe: %d %s", rec.Code, rec.Body.String())
	}
	subs, _ := db.PushRecipients(f.conn, f.room.ID, 0)
	if len(subs) != 1 || subs[0].UserID != f.member.ID {
		t.Fatalf("unexpected subscriptions: %+v", subs)
	}
	del := `{"endpoint":"https://fcm.googleapis.com/fcm/send/abc"}`
	if rec := f.do(&f.member, http.MethodDelete, "/api/push/subscribe", del); rec.Code != http.StatusNoContent {
		t.Errorf("unsubscribe: %d", rec.Code)
	}
	if subs, _ = db.PushRecipients(f.conn, f.room.ID, 0); len(subs) != 0 {
		t.Error("subscription should be gone")
	}
}

func TestMuteRoomHandler(t *testing.T) {
	f := newPushFixture(t)
	path := "/api/rooms/" + strconv.FormatInt(f.room.ID, 10) + "/mute"
	if rec := f.do(nil, http.MethodPut, path, ""); rec.Code != http.StatusForbidden {
		t.Errorf("guest: expected 403, got %d", rec.Code)
	}
	if rec := f.do(&f.member, http.MethodPut, "/api/rooms/9999/mute", ""); rec.Code != http.StatusForbidden {
		t.Errorf("unknown room: expected 403, got %d", rec.Code)
	}
	if rec := f.do(&f.member, http.MethodPut, path, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("mute: %d", rec.Code)
	}
	f.do(&f.member, http.MethodPost, "/api/push/subscribe", goodSub)
	if subs, _ := db.PushRecipients(f.conn, f.room.ID, 0); len(subs) != 0 {
		t.Error("muted room must not produce recipients")
	}
	if rec := f.do(&f.member, http.MethodDelete, path, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("unmute: %d", rec.Code)
	}
	if subs, _ := db.PushRecipients(f.conn, f.room.ID, 0); len(subs) != 1 {
		t.Error("unmuted room should produce a recipient")
	}
}

func TestCreateMessage_NotifiesAfterSaving(t *testing.T) {
	f := newPushFixture(t)
	rec := f.do(&f.member, http.MethodPost, "/api/rooms/"+strconv.FormatInt(f.room.ID, 10)+"/messages", `{"content":"selam"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("post: %d %s", rec.Code, rec.Body.String())
	}
	if len(f.notif.got) != 1 || f.notif.got[0].Content != "selam" || f.notif.got[0].SenderUserID != f.member.ID {
		t.Errorf("notifier saw %+v", f.notif.got)
	}
}

func TestPushSubscribeHandler_RejectsInternalHosts(t *testing.T) {
	f := newPushFixture(t)
	for _, host := range []string{"localhost", "192.168.1.1", "10.0.0.5", "[::1]", "printer", "127.0.0.1:8080"} {
		body := `{"endpoint":"https://` + host + `/push","keys":{"p256dh":"a","auth":"b"}}`
		if rec := f.do(&f.member, http.MethodPost, "/api/push/subscribe", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", host, rec.Code)
		}
	}
	ok := `{"endpoint":"https://updates.push.services.mozilla.com/wpush/v2/abc","keys":{"p256dh":"a","auth":"b"}}`
	if rec := f.do(&f.member, http.MethodPost, "/api/push/subscribe", ok); rec.Code != http.StatusNoContent {
		t.Errorf("public push service host: expected 204, got %d", rec.Code)
	}
}
