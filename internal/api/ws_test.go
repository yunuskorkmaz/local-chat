package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gorilla "github.com/gorilla/websocket"

	"local-chat/internal/ws"
)

func TestWSHandler_ReceivesBroadcast(t *testing.T) {
	hub := ws.NewHub()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws/rooms/{roomID}", WSHandler(hub))
	server := httptest.NewServer(mux)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/rooms/1"
	conn, _, err := gorilla.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	time.Sleep(50 * time.Millisecond) // let the server finish registering the client
	hub.Broadcast(1, []byte(`{"type":"text","content":"hello"}`))

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read message: %v", err)
	}
	if string(msg) != `{"type":"text","content":"hello"}` {
		t.Errorf("unexpected message: %s", msg)
	}
}
