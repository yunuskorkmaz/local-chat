package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func TestCreateAndListMessagesHandlers(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	admin, err := db.CreateUser(conn, "Yunus", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	hub := ws.NewHub()
	client := &ws.Client{Send: make(chan []byte, 1)}
	hub.Register(room.ID, client)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", CreateMessageHandler(conn, hub))
	mux.HandleFunc("GET /api/rooms/{roomID}/messages", ListMessagesHandler(conn))

	roomPath := "/api/rooms/" + strconv.FormatInt(room.ID, 10) + "/messages"

	createReq := withAuth(
		httptest.NewRequest(http.MethodPost, roomPath, bytes.NewBufferString(`{"content":"selam"}`)),
		admin,
	)
	createRec := httptest.NewRecorder()
	mux.ServeHTTP(createRec, createReq)

	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}

	select {
	case msg := <-client.Send:
		var resp messageResponse
		if err := json.Unmarshal(msg, &resp); err != nil {
			t.Fatalf("unmarshal broadcast: %v", err)
		}
		if resp.Content != "selam" {
			t.Errorf("unexpected broadcast content: %s", resp.Content)
		}
	default:
		t.Error("expected message to be broadcast to registered client")
	}

	listReq := withAuth(httptest.NewRequest(http.MethodGet, roomPath, nil), admin)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)

	var messages []messageResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &messages); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(messages) != 1 || messages[0].SenderName != "Yunus" {
		t.Errorf("unexpected messages: %+v", messages)
	}
}

func TestCreateMessageHandler_MissingFields(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	admin, err := db.CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	hub := ws.NewHub()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", CreateMessageHandler(conn, hub))

	req := withAuth(
		httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/messages", bytes.NewBufferString(`{"content":""}`)),
		admin,
	)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateMessageHandler_GuestForbidden(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	if err := db.SetRoomAccess(conn, room.ID, nil, true, false); err != nil {
		t.Fatalf("set guest access: %v", err)
	}
	hub := ws.NewHub()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", CreateMessageHandler(conn, hub))

	// No auth context → guest
	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/messages", bytes.NewBufferString(`{"content":"hi"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestCreateMessageHandler_GuestNameIsUsedAsSender(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	if err := db.SetRoomAccess(conn, room.ID, nil, true, true); err != nil {
		t.Fatalf("set guest access: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", CreateMessageHandler(conn, ws.NewHub()))

	body := `{"content":"selam","guest_name":"Mavi Kedi 42"}`
	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/messages", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
	var msg messageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &msg); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if msg.SenderName != "Mavi Kedi 42" {
		t.Errorf("sender = %q, want %q", msg.SenderName, "Mavi Kedi 42")
	}
	if msg.ID == 0 {
		t.Error("expected the created message to carry an id for client de-duplication")
	}
}
