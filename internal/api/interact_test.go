package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"local-chat/internal/auth"
	"local-chat/internal/db"
	"local-chat/internal/ws"
)

type interactFixture struct {
	t      *testing.T
	mux    *http.ServeMux
	hub    *ws.Hub
	events chan []byte
	ayse   db.User
	mehmet db.User
	admin  db.User
	room   db.Room
	db     *sql.DB
}

func newInteractFixture(t *testing.T) *interactFixture {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	f := &interactFixture{t: t, db: conn, hub: ws.NewHub(), events: make(chan []byte, 16)}
	f.ayse, _ = db.CreateUser(conn, "Ayşe", "pass", "member")
	f.mehmet, _ = db.CreateUser(conn, "Mehmet", "pass", "member")
	f.admin, _ = db.CreateUser(conn, "Yunus", "pass", "admin")
	f.room, _ = db.EnsureGenel(conn)
	db.AddRoomMember(conn, f.room.ID, f.ayse.ID)
	db.AddRoomMember(conn, f.room.ID, f.mehmet.ID)
	f.hub.Register(f.room.ID, &ws.Client{Send: f.events})

	f.mux = http.NewServeMux()
	f.mux.HandleFunc("POST /api/rooms/{roomID}/messages", CreateMessageHandler(conn, f.hub))
	f.mux.HandleFunc("PATCH /api/messages/{messageID}", EditMessageHandler(conn, f.hub))
	f.mux.HandleFunc("DELETE /api/messages/{messageID}", DeleteMessageHandler(conn, f.hub))
	f.mux.HandleFunc("PUT /api/messages/{messageID}/reactions/{emoji}", AddReactionHandler(conn, f.hub))
	f.mux.HandleFunc("DELETE /api/messages/{messageID}/reactions/{emoji}", RemoveReactionHandler(conn, f.hub))
	f.mux.HandleFunc("GET /api/rooms/{roomID}/messages", ListMessagesHandler(conn))
	return f
}

func (f *interactFixture) do(u *db.User, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if u != nil {
		req = withAuth(req, *u)
	} else {
		req = req.WithContext(auth.WithContext(req.Context(), auth.Guest()))
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func (f *interactFixture) post(u *db.User, content string, extra string) messageResponse {
	f.t.Helper()
	body := `{"content":` + strconv.Quote(content) + extra + `}`
	rec := f.do(u, http.MethodPost, "/api/rooms/"+strconv.FormatInt(f.room.ID, 10)+"/messages", body)
	if rec.Code != http.StatusCreated {
		f.t.Fatalf("post: %d %s", rec.Code, rec.Body.String())
	}
	var m messageResponse
	json.Unmarshal(rec.Body.Bytes(), &m)
	return m
}

func (f *interactFixture) drain() {
	for {
		select {
		case <-f.events:
		default:
			return
		}
	}
}

func (f *interactFixture) lastEvent() map[string]any {
	f.t.Helper()
	select {
	case raw := <-f.events:
		var out map[string]any
		json.Unmarshal(raw, &out)
		return out
	default:
		f.t.Fatal("no event was broadcast")
		return nil
	}
}

func mp(id int64) string { return "/api/messages/" + strconv.FormatInt(id, 10) }

func TestCreateMessage_ReplyAndSenderUserID(t *testing.T) {
	f := newInteractFixture(t)
	first := f.post(&f.ayse, "ekmek al", "")
	second := f.post(&f.mehmet, "tamam", `,"reply_to_id":`+strconv.FormatInt(first.ID, 10))
	if second.ReplyTo == nil || second.ReplyTo.ID != first.ID || second.ReplyTo.Preview != "ekmek al" || second.ReplyTo.SenderName != "Ayşe" {
		t.Errorf("unexpected reply: %+v", second.ReplyTo)
	}
	if second.SenderUserID == nil || *second.SenderUserID != f.mehmet.ID {
		t.Errorf("sender_user_id = %v, want %d", second.SenderUserID, f.mehmet.ID)
	}

	rec := f.do(&f.mehmet, http.MethodPost, "/api/rooms/"+strconv.FormatInt(f.room.ID, 10)+"/messages", `{"content":"x","reply_to_id":9999}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad reply target: expected 400, got %d", rec.Code)
	}
}

func TestEditMessageHandler(t *testing.T) {
	f := newInteractFixture(t)
	m := f.post(&f.ayse, "eski", "")
	f.drain()

	if rec := f.do(&f.mehmet, http.MethodPatch, mp(m.ID), `{"content":"hack"}`); rec.Code != http.StatusForbidden {
		t.Errorf("other member: expected 403, got %d", rec.Code)
	}
	if rec := f.do(nil, http.MethodPatch, mp(m.ID), `{"content":"hack"}`); rec.Code != http.StatusForbidden {
		t.Errorf("guest: expected 403, got %d", rec.Code)
	}
	if rec := f.do(&f.ayse, http.MethodPatch, mp(m.ID), `{"content":"  "}`); rec.Code != http.StatusBadRequest {
		t.Errorf("empty: expected 400, got %d", rec.Code)
	}
	if rec := f.do(&f.ayse, http.MethodPatch, mp(9999), `{"content":"x"}`); rec.Code != http.StatusNotFound {
		t.Errorf("missing: expected 404, got %d", rec.Code)
	}

	rec := f.do(&f.ayse, http.MethodPatch, mp(m.ID), `{"content":"yeni"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
	}
	ev := f.lastEvent()
	msg, _ := ev["message"].(map[string]any)
	if ev["event"] != "message_updated" || msg["content"] != "yeni" || msg["edited_at"] == nil {
		t.Errorf("unexpected event: %+v", ev)
	}
}

func TestDeleteMessageHandler(t *testing.T) {
	f := newInteractFixture(t)
	m := f.post(&f.ayse, "gizli", "")
	reply := f.post(&f.mehmet, "yanıt", `,"reply_to_id":`+strconv.FormatInt(m.ID, 10))
	f.drain()

	if rec := f.do(&f.mehmet, http.MethodDelete, mp(m.ID), ""); rec.Code != http.StatusForbidden {
		t.Errorf("other member: expected 403, got %d", rec.Code)
	}
	if rec := f.do(&f.admin, http.MethodDelete, mp(m.ID), ""); rec.Code != http.StatusOK {
		t.Fatalf("admin delete: %d", rec.Code)
	}
	ev := f.lastEvent()
	raw, _ := json.Marshal(ev)
	if strings.Contains(string(raw), "gizli") {
		t.Errorf("broadcast leaks deleted content: %s", raw)
	}

	// Listeler ve yanıt alıntısı da içeriği sızdırmaz (Review Focus 3).
	rec := f.do(&f.ayse, http.MethodGet, "/api/rooms/"+strconv.FormatInt(f.room.ID, 10)+"/messages", "")
	if strings.Contains(rec.Body.String(), "gizli") {
		t.Errorf("list leaks deleted content: %s", rec.Body.String())
	}
	var list []messageResponse
	json.Unmarshal(rec.Body.Bytes(), &list)
	if !list[0].Deleted || list[1].ID != reply.ID || list[1].ReplyTo == nil || !list[1].ReplyTo.Deleted {
		t.Errorf("unexpected list: %+v", list)
	}
}

func TestDeleteMessageHandler_RemovesFileFromDisk(t *testing.T) {
	f := newInteractFixture(t)
	path := filepath.Join(t.TempDir(), "a.png")
	os.WriteFile(path, []byte("x"), 0o644)
	file, _ := db.InsertFile(f.db, f.room.ID, "a.png", path, 1)
	m, _ := db.InsertMessage(f.db, db.NewMessage{RoomID: f.room.ID, SenderName: "Ayşe", SenderUserID: f.ayse.ID, FileID: file.ID})

	if rec := f.do(&f.ayse, http.MethodDelete, mp(m.ID), ""); rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("file still on disk: %v", err)
	}
}

func TestReactionHandlers(t *testing.T) {
	f := newInteractFixture(t)
	m := f.post(&f.ayse, "x", "")
	f.drain()
	thumbs := url.PathEscape("👍")

	if rec := f.do(&f.mehmet, http.MethodPut, mp(m.ID)+"/reactions/"+url.PathEscape("🦄"), ""); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown emoji: expected 400, got %d", rec.Code)
	}
	if rec := f.do(&f.mehmet, http.MethodPut, mp(m.ID)+"/reactions/"+thumbs, ""); rec.Code != http.StatusOK {
		t.Fatalf("react: %d %s", rec.Code, rec.Body.String())
	}
	ev := f.lastEvent()
	msg := ev["message"].(map[string]any)
	reactions := msg["reactions"].([]any)
	first := reactions[0].(map[string]any)
	if first["emoji"] != "👍" || first["count"] != float64(1) || first["reactor_keys"].([]any)[0] != "u:"+strconv.FormatInt(f.mehmet.ID, 10) {
		t.Errorf("unexpected reactions: %+v", reactions)
	}
	// Misafir yazma yetkisi yoksa tepki veremez.
	if rec := f.do(nil, http.MethodPut, mp(m.ID)+"/reactions/"+thumbs, ""); rec.Code != http.StatusForbidden {
		t.Errorf("guest without write access: expected 403, got %d", rec.Code)
	}
	if rec := f.do(&f.mehmet, http.MethodDelete, mp(m.ID)+"/reactions/"+thumbs, ""); rec.Code != http.StatusOK {
		t.Errorf("remove: %d", rec.Code)
	}
	ev = f.lastEvent()
	if r := ev["message"].(map[string]any)["reactions"]; r != nil && len(r.([]any)) != 0 {
		t.Errorf("reaction still present: %+v", r)
	}
}

func TestMessageLengthLimit(t *testing.T) {
	f := newInteractFixture(t)
	room := "/api/rooms/" + strconv.FormatInt(f.room.ID, 10) + "/messages"
	ok := strings.Repeat("ğ", maxMessageRunes)
	if rec := f.do(&f.ayse, http.MethodPost, room, `{"content":"`+ok+`"}`); rec.Code != http.StatusCreated {
		t.Errorf("message at the limit: expected 201, got %d", rec.Code)
	}
	tooLong := strings.Repeat("a", maxMessageRunes+1)
	if rec := f.do(&f.ayse, http.MethodPost, room, `{"content":"`+tooLong+`"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("message over the limit: expected 400, got %d", rec.Code)
	}
	huge := `{"content":"` + strings.Repeat("a", 1<<20) + `"}`
	if rec := f.do(&f.ayse, http.MethodPost, room, huge); rec.Code != http.StatusRequestEntityTooLarge && rec.Code != http.StatusBadRequest {
		t.Errorf("oversized body: expected 413 or 400, got %d", rec.Code)
	}
	m := f.post(&f.ayse, "kısa", "")
	if rec := f.do(&f.ayse, http.MethodPatch, mp(m.ID), `{"content":"`+tooLong+`"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("edit over the limit: expected 400, got %d", rec.Code)
	}
}

func TestEditAfterDeleteDoesNotResurrectContent(t *testing.T) {
	f := newInteractFixture(t)
	m := f.post(&f.ayse, "eski", "")
	if _, err := db.DeleteMessage(f.db, m.ID, f.ayse.ID, false); err != nil {
		t.Fatalf("delete: %v", err)
	}
	// Silme ile düzenleme yarışını taklit et: satır silinmişken UPDATE çalışsın.
	res, err := f.db.Exec(`UPDATE messages SET content = 'diriliş' WHERE id = ? AND deleted_at IS NULL`, m.ID)
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	if n, _ := res.RowsAffected(); n != 0 {
		t.Fatal("guard clause must keep deleted rows untouched")
	}
	if rec := f.do(&f.ayse, http.MethodPatch, mp(m.ID), `{"content":"yeni"}`); rec.Code != http.StatusNotFound {
		t.Errorf("edit after delete: expected 404, got %d", rec.Code)
	}
}

func TestUploadWithInvalidReplyIsRejectedBeforeStoringTheFile(t *testing.T) {
	f := newInteractFixture(t)
	dir := t.TempDir()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/files", UploadFileHandler(f.db, f.hub, dir, 1<<20))

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, _ := w.CreateFormFile("file", "a.txt")
	part.Write([]byte("x"))
	w.WriteField("reply_to_id", "9999")
	w.Close()
	req := withAuth(httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(f.room.ID, 10)+"/files", &body), f.ayse)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "files")); len(entries) != 0 {
		t.Errorf("rejected upload left %d file(s) on disk", len(entries))
	}
}

func TestDeletedMessageResponseCarriesNoContent(t *testing.T) {
	resp := toMessageResponse(db.MessageView{
		ID: 1, Type: "text", Content: "sızmasın", DeletedAt: 5,
		Reactions: []db.Reaction{{Emoji: "👍", Count: 1, ReactorKeys: []string{"u:1"}}},
		File:      &db.FileRecord{ID: 3, OriginalName: "gizli.pdf"},
	})
	raw, _ := json.Marshal(resp)
	if strings.Contains(string(raw), "sızmasın") || strings.Contains(string(raw), "gizli.pdf") || strings.Contains(string(raw), "reactions") {
		t.Errorf("deleted message response leaks data: %s", raw)
	}
}
