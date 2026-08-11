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

func TestGetAndPutRoomAccessHandlers(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	admin, err := db.CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	room, err := db.CreateRoom(conn, "Private")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/rooms/{roomID}/access", GetRoomAccessHandler(conn))
	mux.HandleFunc("PUT /api/rooms/{roomID}/access", PutRoomAccessHandler(conn))

	path := "/api/rooms/" + strconv.FormatInt(room.ID, 10) + "/access"

	putBody := `{"member_ids":[` + strconv.FormatInt(member.ID, 10) + `],"guest_can_view":true,"guest_can_write":true}`
	putReq := withAuth(httptest.NewRequest(http.MethodPut, path, bytes.NewBufferString(putBody)), admin)
	putRec := httptest.NewRecorder()
	mux.ServeHTTP(putRec, putReq)

	if putRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on PUT, got %d: %s", putRec.Code, putRec.Body.String())
	}

	getReq := withAuth(httptest.NewRequest(http.MethodGet, path, nil), admin)
	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET, got %d: %s", getRec.Code, getRec.Body.String())
	}

	var access struct {
		MemberIDs     []int64 `json:"member_ids"`
		GuestCanView  bool    `json:"guest_can_view"`
		GuestCanWrite bool    `json:"guest_can_write"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &access); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !access.GuestCanView {
		t.Error("expected guest_can_view true")
	}
	if !access.GuestCanWrite {
		t.Error("expected guest_can_write true")
	}
	if len(access.MemberIDs) != 1 || access.MemberIDs[0] != member.ID {
		t.Errorf("unexpected member_ids: %+v", access.MemberIDs)
	}
}

func TestGetRoomAccessHandler_MemberForbidden(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	_, err = db.CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	room, err := db.CreateRoom(conn, "Private")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/rooms/{roomID}/access", GetRoomAccessHandler(conn))

	path := "/api/rooms/" + strconv.FormatInt(room.ID, 10) + "/access"
	req := withAuth(httptest.NewRequest(http.MethodGet, path, nil), member)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestPutRoomAccessHandler_MemberForbidden(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	_, err = db.CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	room, err := db.CreateRoom(conn, "Private")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/rooms/{roomID}/access", PutRoomAccessHandler(conn))

	path := "/api/rooms/" + strconv.FormatInt(room.ID, 10) + "/access"
	body := `{"member_ids":[],"guest_can_view":false,"guest_can_write":false}`
	req := withAuth(httptest.NewRequest(http.MethodPut, path, bytes.NewBufferString(body)), member)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}
