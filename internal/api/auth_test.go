package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"local-chat/internal/auth"
	"local-chat/internal/db"
)

const testSecret = "test-session-secret"

func setupAuthDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := db.CreateUser(conn, "alice", "secret", "admin"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return conn
}

func TestLoginHandler_Success(t *testing.T) {
	conn := setupAuthDB(t)

	req := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"username":"alice","password":"secret"}`))
	rec := httptest.NewRecorder()
	LoginHandler(conn, testSecret)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	var session *http.Cookie
	for _, c := range cookies {
		if c.Name == auth.SessionCookieName {
			session = c
			break
		}
	}
	if session == nil {
		t.Fatal("expected session cookie")
	}
	if !session.HttpOnly {
		t.Error("expected HttpOnly cookie")
	}
	if session.SameSite != http.SameSiteLaxMode {
		t.Errorf("expected SameSite=Lax, got %v", session.SameSite)
	}
	if session.Secure {
		t.Error("expected Secure=false")
	}
	if session.Path != "/" {
		t.Errorf("expected Path=/, got %q", session.Path)
	}
	userID, username, role, err := auth.ParseSession(testSecret, session.Value)
	if err != nil {
		t.Fatalf("ParseSession: %v", err)
	}
	if userID == 0 || username != "alice" || role != "admin" {
		t.Errorf("unexpected session payload: id=%d user=%s role=%s", userID, username, role)
	}
}

func TestLoginHandler_BadPassword(t *testing.T) {
	conn := setupAuthDB(t)

	req := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"username":"alice","password":"wrong"}`))
	rec := httptest.NewRecorder()
	LoginHandler(conn, testSecret)(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestLoginHandler_UnknownUser(t *testing.T) {
	conn := setupAuthDB(t)

	req := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"username":"nobody","password":"secret"}`))
	rec := httptest.NewRecorder()
	LoginHandler(conn, testSecret)(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestLogoutHandler_ClearsCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/logout", nil)
	rec := httptest.NewRecorder()
	LogoutHandler()(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	var session *http.Cookie
	for _, c := range cookies {
		if c.Name == auth.SessionCookieName {
			session = c
			break
		}
	}
	if session == nil {
		t.Fatal("expected cleared session cookie")
	}
	if session.MaxAge != -1 {
		t.Errorf("expected MaxAge=-1, got %d", session.MaxAge)
	}
}

func TestMeHandler_Guest(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	rec := httptest.NewRecorder()
	Middleware(testSecret, MeHandler()).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["role"] != "guest" {
		t.Errorf("expected guest role, got %v", body)
	}
	if _, ok := body["username"]; ok {
		t.Errorf("guest should not have username: %v", body)
	}
}

func TestMeHandler_LoggedIn(t *testing.T) {
	value, err := auth.IssueSession(testSecret, 7, "alice", "admin", 30*24*time.Hour)
	if err != nil {
		t.Fatalf("IssueSession: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: value})
	rec := httptest.NewRecorder()
	Middleware(testSecret, MeHandler()).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Role     string `json:"role"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body.Username != "alice" || body.Role != "admin" || body.ID != 7 {
		t.Errorf("unexpected me body: %+v", body)
	}
}

func TestChangePasswordHandler_OwnPassword(t *testing.T) {
	conn := setupAuthDB(t)
	user, err := db.GetUserByUsername(conn, "alice")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/me/password", bytes.NewBufferString(`{"password":"yeni"}`))
	req = withAuth(req, user)
	rec := httptest.NewRecorder()
	ChangePasswordHandler(conn)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"username":"alice","password":"yeni"}`))
	loginRec := httptest.NewRecorder()
	LoginHandler(conn, testSecret)(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login with new password failed: %d", loginRec.Code)
	}
}

func TestChangePasswordHandler_GuestForbidden(t *testing.T) {
	conn := setupAuthDB(t)
	req := httptest.NewRequest(http.MethodPost, "/api/me/password", bytes.NewBufferString(`{"password":"x"}`))
	rec := httptest.NewRecorder()
	ChangePasswordHandler(conn)(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestMiddleware_InvalidCookieUsesGuest(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "not-a-valid-session"})
	rec := httptest.NewRecorder()
	Middleware(testSecret, MeHandler()).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if body["role"] != "guest" {
		t.Errorf("expected guest for invalid cookie, got %v", body)
	}
}
