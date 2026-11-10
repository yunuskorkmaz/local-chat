package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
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

func newPagedRoom(t *testing.T, n int) (*http.ServeMux, db.User, string, []int64) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	admin, err := db.CreateUser(conn, "Yunus", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	ids := make([]int64, 0, n)
	for i := 0; i < n; i++ {
		m, err := db.InsertTextMessage(conn, room.ID, "Yunus", "m")
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
		ids = append(ids, m.ID)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/rooms/{roomID}/messages", ListMessagesHandler(conn))
	return mux, admin, "/api/rooms/" + strconv.FormatInt(room.ID, 10) + "/messages", ids
}

func getMessages(t *testing.T, mux *http.ServeMux, u db.User, url string) (int, []messageResponse, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, withAuth(httptest.NewRequest(http.MethodGet, url, nil), u))
	var out []messageResponse
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return rec.Code, out, rec.Body.String()
}

func TestListMessagesHandler_Pagination(t *testing.T) {
	mux, admin, path, ids := newPagedRoom(t, 60)

	code, msgs, _ := getMessages(t, mux, admin, path)
	if code != http.StatusOK || len(msgs) != 50 || msgs[0].ID != ids[10] || msgs[49].ID != ids[59] {
		t.Fatalf("default page: code %d, len %d", code, len(msgs))
	}

	code, msgs, _ = getMessages(t, mux, admin, path+"?before="+strconv.FormatInt(ids[10], 10))
	if code != http.StatusOK || len(msgs) != 10 || msgs[0].ID != ids[0] {
		t.Fatalf("before page: code %d, len %d", code, len(msgs))
	}

	code, _, body := getMessages(t, mux, admin, path+"?after="+strconv.FormatInt(ids[59], 10))
	if code != http.StatusOK || strings.TrimSpace(body) != "[]" {
		t.Fatalf("after last: code %d, body %q (want [])", code, body)
	}

	code, msgs, _ = getMessages(t, mux, admin, path+"?limit=5&after="+strconv.FormatInt(ids[0], 10))
	if code != http.StatusOK || len(msgs) != 5 || msgs[0].ID != ids[1] {
		t.Fatalf("after with limit: code %d, len %d", code, len(msgs))
	}
}

func TestListMessagesHandler_InvalidParams(t *testing.T) {
	mux, admin, path, _ := newPagedRoom(t, 1)
	for _, q := range []string{"limit=0", "limit=101", "limit=x", "before=-1", "after=x", "before=1&after=1"} {
		code, _, _ := getMessages(t, mux, admin, path+"?"+q)
		if code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", q, code)
		}
	}
}
