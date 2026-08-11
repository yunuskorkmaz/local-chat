package api

import (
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
