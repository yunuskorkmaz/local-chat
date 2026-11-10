package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	gorilla "github.com/gorilla/websocket"

	"local-chat/internal/auth"
	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func TestWSHandler_ReceivesBroadcast(t *testing.T) {
	dbConn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer dbConn.Close()

	admin, err := db.CreateUser(dbConn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	room, err := db.CreateRoom(dbConn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	hub := ws.NewHub()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws/rooms/{roomID}", func(w http.ResponseWriter, r *http.Request) {
		ctx := auth.WithContext(r.Context(), auth.Context{
			UserID:   admin.ID,
			Username: admin.Username,
			Role:     admin.Role,
		})
		WSHandler(hub, dbConn)(w, r.WithContext(ctx))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/rooms/" + strconv.FormatInt(room.ID, 10)
	conn, _, err := gorilla.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	time.Sleep(50 * time.Millisecond) // let the server finish registering the client
	hub.Broadcast(room.ID, []byte(`{"type":"text","content":"hello"}`))

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read message: %v", err)
	}
	if string(msg) != `{"type":"text","content":"hello"}` {
		t.Errorf("unexpected message: %s", msg)
	}
}

type wsFixture struct {
	t    *testing.T
	hub  *ws.Hub
	room db.Room
	srv  *httptest.Server
	conn *sql.DB
}

func newWSFixture(t *testing.T, guestWrite bool) *wsFixture {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	room, _ := db.CreateRoom(conn, "Açık")
	if err := db.SetRoomAccess(conn, room.ID, nil, true, guestWrite); err != nil {
		t.Fatalf("set access: %v", err)
	}
	hub := ws.NewHub()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws/rooms/{roomID}", WSHandler(hub, conn))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &wsFixture{t: t, hub: hub, room: room, srv: srv, conn: conn}
}

func (f *wsFixture) dial(query string) *gorilla.Conn {
	f.t.Helper()
	u := "ws" + strings.TrimPrefix(f.srv.URL, "http") + "/ws/rooms/" + strconv.FormatInt(f.room.ID, 10) + query
	c, _, err := gorilla.DefaultDialer.Dial(u, nil)
	if err != nil {
		f.t.Fatalf("dial: %v", err)
	}
	f.t.Cleanup(func() { c.Close() })
	time.Sleep(60 * time.Millisecond)
	return c
}

func readEvent(c *gorilla.Conn, wait time.Duration) (map[string]any, bool) {
	c.SetReadDeadline(time.Now().Add(wait))
	_, raw, err := c.ReadMessage()
	if err != nil {
		return nil, false
	}
	var out map[string]any
	json.Unmarshal(raw, &out)
	return out, true
}

func TestWS_TypingReachesOthersButNotSender(t *testing.T) {
	f := newWSFixture(t, true)
	typist := f.dial("?guest_name=Mavi%20Kedi")
	watcher := f.dial("")

	typist.WriteMessage(gorilla.TextMessage, []byte(`{"event":"typing"}`))

	ev, ok := readEvent(watcher, time.Second)
	if !ok || ev["event"] != "typing" || ev["name"] != "Mavi Kedi" {
		t.Fatalf("watcher got %v (ok %v)", ev, ok)
	}
	if ev, ok := readEvent(typist, 300*time.Millisecond); ok {
		t.Errorf("sender received its own typing event: %v", ev)
	}
}

func TestWS_TypingFromReadOnlyGuestIsIgnored(t *testing.T) {
	f := newWSFixture(t, false)
	reader := f.dial("?guest_name=Sessiz")
	watcher := f.dial("")

	reader.WriteMessage(gorilla.TextMessage, []byte(`{"event":"typing"}`))

	if ev, ok := readEvent(watcher, 400*time.Millisecond); ok {
		t.Errorf("read-only guest produced an event: %v", ev)
	}
}

func TestWS_TypingIsRateLimited(t *testing.T) {
	f := newWSFixture(t, true)
	typist := f.dial("?guest_name=Hızlı")
	watcher := f.dial("")

	for i := 0; i < 5; i++ {
		typist.WriteMessage(gorilla.TextMessage, []byte(`{"event":"typing"}`))
	}
	got := 0
	for {
		if _, ok := readEvent(watcher, 300*time.Millisecond); !ok {
			break
		}
		got++
	}
	if got != 1 {
		t.Errorf("watcher saw %d typing events for a burst of 5, want 1", got)
	}
}

func TestWS_OversizedFrameClosesConnection(t *testing.T) {
	f := newWSFixture(t, true)
	c := f.dial("")
	c.WriteMessage(gorilla.TextMessage, []byte(strings.Repeat("x", 1024)))
	c.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := c.ReadMessage(); err == nil {
		t.Error("expected the server to close an oversized frame's connection")
	}
}

func TestWS_VisibilityFrameUpdatesHub(t *testing.T) {
	conn, _ := db.Open(":memory:")
	defer conn.Close()
	member, _ := db.CreateUser(conn, "Ayşe", "pass", "member")
	genel, _ := db.EnsureGenel(conn)
	hub := ws.NewHub()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws/rooms/{roomID}", func(w http.ResponseWriter, r *http.Request) {
		ctx := auth.WithContext(r.Context(), auth.Context{UserID: member.ID, Username: member.Username, Role: member.Role})
		WSHandler(hub, conn)(w, r.WithContext(ctx))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/rooms/" + strconv.FormatInt(genel.ID, 10)
	c, _, err := gorilla.DefaultDialer.Dial(u, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	time.Sleep(60 * time.Millisecond)

	if !hub.UserWatching(genel.ID, member.ID) {
		t.Fatal("new connection should count as watching")
	}
	c.WriteMessage(gorilla.TextMessage, []byte(`{"event":"visibility","visible":false}`))
	time.Sleep(100 * time.Millisecond)
	if hub.UserWatching(genel.ID, member.ID) {
		t.Error("hidden client must not count as watching")
	}
	c.WriteMessage(gorilla.TextMessage, []byte(`{"event":"visibility","visible":true}`))
	time.Sleep(100 * time.Millisecond)
	if !hub.UserWatching(genel.ID, member.ID) {
		t.Error("visible client must count as watching again")
	}
}
