package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"local-chat/internal/db"
)

func TestCreateAndListRoomsHandlers(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	admin, err := db.CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	createReq := withAuth(
		httptest.NewRequest(http.MethodPost, "/api/rooms", bytes.NewBufferString(`{"name":"Genel"}`)),
		admin,
	)
	createRec := httptest.NewRecorder()
	CreateRoomHandler(conn)(createRec, createReq)

	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}

	listReq := withAuth(httptest.NewRequest(http.MethodGet, "/api/rooms", nil), admin)
	listRec := httptest.NewRecorder()
	ListRoomsHandler(conn)(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", listRec.Code)
	}

	var rooms []roomResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &rooms); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(rooms) != 1 || rooms[0].Name != "Genel" {
		t.Errorf("unexpected rooms: %+v", rooms)
	}
}

func TestCreateRoomHandler_EmptyName(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	admin, err := db.CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	req := withAuth(
		httptest.NewRequest(http.MethodPost, "/api/rooms", bytes.NewBufferString(`{"name":"  "}`)),
		admin,
	)
	rec := httptest.NewRecorder()
	CreateRoomHandler(conn)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateRoomHandler_DuplicateName(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	admin, err := db.CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	firstReq := withAuth(
		httptest.NewRequest(http.MethodPost, "/api/rooms", bytes.NewBufferString(`{"name":"Genel"}`)),
		admin,
	)
	firstRec := httptest.NewRecorder()
	CreateRoomHandler(conn)(firstRec, firstReq)

	if firstRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", firstRec.Code)
	}

	secondReq := withAuth(
		httptest.NewRequest(http.MethodPost, "/api/rooms", bytes.NewBufferString(`{"name":"Genel"}`)),
		admin,
	)
	secondRec := httptest.NewRecorder()
	CreateRoomHandler(conn)(secondRec, secondReq)

	if secondRec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", secondRec.Code, secondRec.Body.String())
	}
}

func TestCreateRoomHandler_MemberForbidden(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	member, err := db.CreateUser(conn, "member", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	req := withAuth(
		httptest.NewRequest(http.MethodPost, "/api/rooms", bytes.NewBufferString(`{"name":"Secret"}`)),
		member,
	)
	rec := httptest.NewRecorder()
	CreateRoomHandler(conn)(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestListRoomsHandler_IncludesSummary(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	admin, _ := db.CreateUser(conn, "admin", "pass", "admin")
	busy, _ := db.CreateRoom(conn, "Mutfak")
	db.CreateRoom(conn, "Boş")

	list := func() []map[string]any {
		rec := httptest.NewRecorder()
		ListRoomsHandler(conn)(rec, withAuth(httptest.NewRequest(http.MethodGet, "/api/rooms", nil), admin))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var out []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return out
	}
	list() // ilk listeleme geçmişi okunmuş sayar
	msg, _ := db.InsertTextMessage(conn, busy.ID, "Ayşe", "ekmek aldım")

	rooms := list()
	if len(rooms) != 2 || rooms[0]["name"] != "Mutfak" {
		t.Fatalf("unexpected rooms: %+v", rooms)
	}
	if rooms[0]["unread_count"] != float64(1) || rooms[0]["latest_message_id"] != float64(msg.ID) {
		t.Errorf("unexpected summary: %+v", rooms[0])
	}
	last, ok := rooms[0]["last_message"].(map[string]any)
	if !ok || last["sender_name"] != "Ayşe" || last["preview"] != "ekmek aldım" || last["created_at"] == nil {
		t.Errorf("unexpected last_message: %+v", rooms[0]["last_message"])
	}
	if v, present := rooms[1]["last_message"]; !present || v != nil {
		t.Errorf("empty room must have last_message null, got %v (present %v)", v, present)
	}
}

func TestMarkReadHandler(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	member, _ := db.CreateUser(conn, "ayse", "pass", "member")
	mine, _ := db.CreateRoom(conn, "Mutfak")
	other, _ := db.CreateRoom(conn, "Gizli")
	if err := db.AddRoomMember(conn, mine.ID, member.ID); err != nil {
		t.Fatalf("add member: %v", err)
	}
	if _, err := db.ListRoomSummaries(conn, member.ID, member.Username, member.Role); err != nil {
		t.Fatalf("summaries: %v", err)
	}
	msg, _ := db.InsertTextMessage(conn, mine.ID, "admin", "selam")

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/read", MarkReadHandler(conn))
	post := func(u db.User, roomID int64, body string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(roomID, 10)+"/read", bytes.NewBufferString(body))
		mux.ServeHTTP(rec, withAuth(req, u))
		return rec.Code
	}
	readBody := `{"message_id":` + strconv.FormatInt(msg.ID, 10) + `}`

	if code := post(member, mine.ID, readBody); code != http.StatusNoContent {
		t.Fatalf("own room: expected 204, got %d", code)
	}
	summaries, _ := db.ListRoomSummaries(conn, member.ID, member.Username, member.Role)
	for _, s := range summaries {
		if s.ID == mine.ID && s.UnreadCount != 0 {
			t.Errorf("unread after read = %d", s.UnreadCount)
		}
	}
	if code := post(member, other.ID, readBody); code != http.StatusForbidden {
		t.Errorf("hidden room: expected 403, got %d", code)
	}
	if code := post(member, mine.ID, `{"message_id":0}`); code != http.StatusBadRequest {
		t.Errorf("zero id: expected 400, got %d", code)
	}
	if code := post(member, mine.ID, `nope`); code != http.StatusBadRequest {
		t.Errorf("bad body: expected 400, got %d", code)
	}
	if err := db.SetRoomAccess(conn, mine.ID, []int64{member.ID}, true, false); err != nil {
		t.Fatalf("set access: %v", err)
	}
	guest := db.User{Role: "guest"}
	if code := post(guest, mine.ID, readBody); code != http.StatusNoContent {
		t.Errorf("guest: expected 204, got %d", code)
	}
	var n int
	conn.QueryRow("SELECT COUNT(*) FROM room_reads WHERE user_id = 0").Scan(&n)
	if n != 0 {
		t.Errorf("guest wrote %d room_reads rows", n)
	}
}
