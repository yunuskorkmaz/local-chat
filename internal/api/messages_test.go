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

	createReq := httptest.NewRequest(http.MethodPost, roomPath, bytes.NewBufferString(`{"sender":"Yunus","content":"selam"}`))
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

	listReq := httptest.NewRequest(http.MethodGet, roomPath, nil)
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

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	hub := ws.NewHub()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", CreateMessageHandler(conn, hub))

	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/messages", bytes.NewBufferString(`{"sender":"","content":""}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}
