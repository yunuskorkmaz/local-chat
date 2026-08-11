package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"local-chat/internal/db"
)

func setupUsersAdminDB(t *testing.T) (*sql.DB, db.User) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	admin, err := db.CreateUser(conn, "admin", "pass", "admin")
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	return conn, admin
}

func usersMux(conn *sql.DB) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/users", ListUsersHandler(conn))
	mux.HandleFunc("POST /api/users", CreateUserHandler(conn))
	mux.HandleFunc("PATCH /api/users/{userID}", PatchUserHandler(conn))
	mux.HandleFunc("DELETE /api/users/{userID}", DeleteUserHandler(conn))
	return mux
}

func TestListUsersHandler_AdminOK(t *testing.T) {
	conn, admin := setupUsersAdminDB(t)
	_, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	mux := usersMux(conn)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/api/users", nil), admin)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var users []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &users); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}
	for _, u := range users {
		if _, ok := u["password_hash"]; ok {
			t.Fatal("password_hash must not appear in response")
		}
		if u["username"] == nil || u["role"] == nil || u["id"] == nil || u["created_at"] == nil {
			t.Fatalf("missing fields: %+v", u)
		}
	}
}

func TestListUsersHandler_MemberForbidden(t *testing.T) {
	conn, _ := setupUsersAdminDB(t)
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	mux := usersMux(conn)
	req := withAuth(httptest.NewRequest(http.MethodGet, "/api/users", nil), member)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestCreateUserHandler_AdminCreates(t *testing.T) {
	conn, admin := setupUsersAdminDB(t)
	mux := usersMux(conn)

	body := `{"username":"carol","password":"secret","role":"member"}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBufferString(body)), admin)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var u map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &u); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if u["username"] != "carol" || u["role"] != "member" {
		t.Fatalf("unexpected user: %+v", u)
	}
	if _, ok := u["password_hash"]; ok {
		t.Fatal("password_hash must not appear")
	}

	got, err := db.GetUserByUsername(conn, "carol")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if got.Role != "member" {
		t.Errorf("expected member, got %s", got.Role)
	}
}

func TestCreateUserHandler_MemberForbidden(t *testing.T) {
	conn, _ := setupUsersAdminDB(t)
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	mux := usersMux(conn)
	body := `{"username":"carol","password":"secret","role":"member"}`
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBufferString(body)), member)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestPatchUserHandler_PasswordAndRole(t *testing.T) {
	conn, admin := setupUsersAdminDB(t)
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	mux := usersMux(conn)
	path := "/api/users/" + strconv.FormatInt(member.ID, 10)
	body := `{"password":"newpass","role":"admin"}`
	req := withAuth(httptest.NewRequest(http.MethodPatch, path, bytes.NewBufferString(body)), admin)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	got, err := db.GetUserByID(conn, member.ID)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if got.Role != "admin" {
		t.Errorf("expected admin role, got %s", got.Role)
	}
}

func TestPatchUserHandler_RequiresAtLeastOneField(t *testing.T) {
	conn, admin := setupUsersAdminDB(t)
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	mux := usersMux(conn)
	path := "/api/users/" + strconv.FormatInt(member.ID, 10)
	req := withAuth(httptest.NewRequest(http.MethodPatch, path, bytes.NewBufferString(`{}`)), admin)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestPatchUserHandler_MemberForbidden(t *testing.T) {
	conn, admin := setupUsersAdminDB(t)
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	mux := usersMux(conn)
	path := "/api/users/" + strconv.FormatInt(admin.ID, 10)
	req := withAuth(httptest.NewRequest(http.MethodPatch, path, bytes.NewBufferString(`{"role":"member"}`)), member)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestDeleteUserHandler_AdminDeletes(t *testing.T) {
	conn, admin := setupUsersAdminDB(t)
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	mux := usersMux(conn)
	path := "/api/users/" + strconv.FormatInt(member.ID, 10)
	req := withAuth(httptest.NewRequest(http.MethodDelete, path, nil), admin)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent && rec.Code != http.StatusOK {
		t.Fatalf("expected 204 or 200, got %d: %s", rec.Code, rec.Body.String())
	}

	_, err = db.GetUserByID(conn, member.ID)
	if err != sql.ErrNoRows {
		t.Fatalf("expected user deleted, got err=%v", err)
	}
}

func TestDeleteUserHandler_PreventSelfDelete(t *testing.T) {
	conn, admin := setupUsersAdminDB(t)
	mux := usersMux(conn)
	path := "/api/users/" + strconv.FormatInt(admin.ID, 10)
	req := withAuth(httptest.NewRequest(http.MethodDelete, path, nil), admin)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest && rec.Code != http.StatusForbidden {
		t.Fatalf("expected 400 or 403 when deleting self, got %d", rec.Code)
	}
}

func TestDeleteUserHandler_MemberForbidden(t *testing.T) {
	conn, admin := setupUsersAdminDB(t)
	member, err := db.CreateUser(conn, "bob", "pass", "member")
	if err != nil {
		t.Fatalf("create member: %v", err)
	}

	mux := usersMux(conn)
	path := "/api/users/" + strconv.FormatInt(admin.ID, 10)
	req := withAuth(httptest.NewRequest(http.MethodDelete, path, nil), member)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}
