package api

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"local-chat/internal/auth"
	"local-chat/internal/db"
	"local-chat/internal/ws"
)

const (
	writeTimeout = 10 * time.Second
	// Clients only ever send tiny control frames; anything bigger is abuse.
	maxClientFrameBytes = 256
	typingMinInterval   = 2 * time.Second
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

func WSHandler(hub *ws.Hub, dbConn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		ac := auth.FromContext(r.Context())
		ok, err := db.CanViewRoom(dbConn, ac.UserID, ac.Role, roomID)
		if err != nil {
			http.Error(w, "failed to check access", http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("ws upgrade failed: %v", err)
			return
		}
		defer conn.Close()

		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		conn.SetPongHandler(func(string) error {
			conn.SetReadDeadline(time.Now().Add(60 * time.Second))
			return nil
		})

		canWrite, err := db.CanWriteRoom(dbConn, ac.UserID, ac.Role, roomID)
		if err != nil {
			canWrite = false
		}
		client := &ws.Client{Send: make(chan []byte, 64), UserID: senderUserID(ac)}
		hub.Register(roomID, client)
		defer hub.Unregister(roomID, client)

		typer := typingSource{
			hub: hub, roomID: roomID, client: client, canWrite: canWrite,
			name: resolveSender(dbConn, ac, r.URL.Query().Get("guest_name")),
		}
		done := make(chan struct{})
		go func() {
			readPump(conn, &typer)
			close(done)
		}()

		writePump(conn, client, done)
	}
}

// typingSource carries what the read loop needs to handle a client's frames.
type typingSource struct {
	hub      *ws.Hub
	roomID   int64
	client   *ws.Client
	canWrite bool
	name     string
	lastSent time.Time
}

type clientFrame struct {
	Event   string `json:"event"`
	Visible *bool  `json:"visible"`
}

// handle reacts to the two frames a client may send: a typing hint, relayed
// to the rest of the room (only for people who can write there, and at most
// every typingMinInterval), and a visibility change.
func (t *typingSource) handle(raw []byte) {
	var f clientFrame
	if json.Unmarshal(raw, &f) != nil {
		return
	}
	switch f.Event {
	case "typing":
		if !t.canWrite || time.Since(t.lastSent) < typingMinInterval {
			return
		}
		t.lastSent = time.Now()
		payload, err := json.Marshal(map[string]string{"event": "typing", "name": t.name})
		if err == nil {
			t.hub.BroadcastExcept(t.roomID, payload, t.client)
		}
	case "visibility":
		if f.Visible != nil {
			t.hub.SetVisible(t.client, *f.Visible)
		}
	}
}

// readPump services the connection's read deadline, detects disconnects and
// hands the few control frames a client may send to handle. A frame over
// maxClientFrameBytes makes the read fail and closes the connection.
func readPump(conn *websocket.Conn, t *typingSource) {
	conn.SetReadLimit(maxClientFrameBytes)
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		t.handle(raw)
	}
}

func writePump(conn *websocket.Conn, client *ws.Client, done <-chan struct{}) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case msg, ok := <-client.Send:
			if !ok {
				return
			}
			// Without a deadline a half-open connection blocks this pump
			// forever and the hub silently drops the client's messages.
			conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
