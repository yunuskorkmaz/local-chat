package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
