package push

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

type fakeSender struct {
	mu       sync.Mutex
	sent     map[string][]byte // endpoint → payload
	statuses map[string]int
}

func (f *fakeSender) Send(sub db.PushSubscription, payload []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sent == nil {
		f.sent = map[string][]byte{}
	}
	f.sent[sub.Endpoint] = payload
	if s, ok := f.statuses[sub.Endpoint]; ok {
		return s, nil
	}
	return 201, nil
}

func (f *fakeSender) endpoints() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for e := range f.sent {
		out = append(out, e)
	}
	slices.Sort(out)
	return out
}

type fixture struct {
	conn   *sql.DB
	hub    *ws.Hub
	sender *fakeSender
	n      *Notifier
	room   db.Room
	users  map[string]db.User
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	f := &fixture{conn: conn, hub: ws.NewHub(), sender: &fakeSender{statuses: map[string]int{}}, users: map[string]db.User{}}
	for _, name := range []string{"ayse", "mehmet", "zeynep", "ali"} {
		u, _ := db.CreateUser(conn, name, "pass", "member")
		f.users[name] = u
		db.SavePushSubscription(conn, u.ID, "https://push/"+name, "k", "a")
	}
	f.room, _ = db.EnsureGenel(conn)
	f.n = NewNotifier(conn, f.hub, f.sender)
	return f
}

func (f *fixture) message(t *testing.T, sender string, content string) db.MessageView {
	t.Helper()
	m, err := db.InsertMessage(f.conn, db.NewMessage{
		RoomID: f.room.ID, SenderName: sender, SenderUserID: f.users[sender].ID, Content: content,
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	return m
}

// Review Focus 5: sender, muting users and users watching the room get nothing.
func TestNotifier_RecipientRules(t *testing.T) {
	f := newFixture(t)
	db.SetRoomMuted(f.conn, f.users["zeynep"].ID, f.room.ID, true)

	watching := &ws.Client{Send: make(chan []byte, 1), UserID: f.users["mehmet"].ID}
	f.hub.Register(f.room.ID, watching)
	frozen := &ws.Client{Send: make(chan []byte, 1), UserID: f.users["ali"].ID}
	f.hub.Register(f.room.ID, frozen)
	f.hub.SetVisible(frozen, false) // arka planda dondurulmuş telefon

	f.n.NotifyMessage(f.message(t, "ayse", "selam"))
	f.n.Wait()

	if got, want := f.sender.endpoints(), []string{"https://push/ali"}; !slices.Equal(got, want) {
		t.Errorf("notified %v, want %v (not sender, muter or visible watcher)", got, want)
	}
}

func TestNotifier_PayloadAndPreview(t *testing.T) {
	f := newFixture(t)
	f.n.NotifyMessage(f.message(t, "ayse", "akşam\nmakarna"))
	f.n.Wait()

	raw := string(f.sender.sent["https://push/mehmet"])
	for _, want := range []string{`"room_id"`, `"room_name":"Genel"`, `"sender_name":"ayse"`, `"preview":"akşam makarna"`} {
		if !contains(raw, want) {
			t.Errorf("payload %s lacks %s", raw, want)
		}
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestNotifier_RemovesGoneSubscriptions(t *testing.T) {
	f := newFixture(t)
	f.sender.statuses["https://push/mehmet"] = 410
	f.sender.statuses["https://push/zeynep"] = 404
	f.sender.statuses["https://push/ali"] = 500 // geçici hata: abonelik kalır

	f.n.NotifyMessage(f.message(t, "ayse", "x"))
	f.n.Wait()

	subs, _ := db.PushRecipients(f.conn, f.room.ID, 0)
	var left []string
	for _, s := range subs {
		left = append(left, s.Endpoint)
	}
	slices.Sort(left)
	want := []string{"https://push/ali", "https://push/ayse"}
	if !slices.Equal(left, want) {
		t.Errorf("subscriptions left = %v, want %v", left, want)
	}
}

func TestNotifier_BoundsConcurrency(t *testing.T) {
	f := newFixture(t)
	var mu sync.Mutex
	current, peak := 0, 0
	block := make(chan struct{})
	f.n = NewNotifier(f.conn, f.hub, senderFunc(func(sub db.PushSubscription, payload []byte) (int, error) {
		mu.Lock()
		current++
		if current > peak {
			peak = current
		}
		mu.Unlock()
		<-block
		mu.Lock()
		current--
		mu.Unlock()
		return 201, nil
	}))
	for i := 0; i < 20; i++ {
		u, _ := db.CreateUser(f.conn, "u"+string(rune('a'+i)), "pass", "member")
		db.SavePushSubscription(f.conn, u.ID, "https://push/extra"+u.Username, "k", "a")
	}
	f.n.NotifyMessage(f.message(t, "ayse", "x"))
	time.Sleep(150 * time.Millisecond)
	mu.Lock()
	seen := peak
	mu.Unlock()
	close(block)
	f.n.Wait()
	if seen > maxConcurrentSends || seen == 0 {
		t.Errorf("peak concurrent sends = %d, want 1..%d", seen, maxConcurrentSends)
	}
}

type senderFunc func(db.PushSubscription, []byte) (int, error)

func (s senderFunc) Send(sub db.PushSubscription, p []byte) (int, error) { return s(sub, p) }

func TestNotifier_ShutdownGivesUpAfterTimeout(t *testing.T) {
	f := newFixture(t)
	block := make(chan struct{})
	defer close(block)
	f.n = NewNotifier(f.conn, f.hub, senderFunc(func(db.PushSubscription, []byte) (int, error) {
		<-block
		return 201, nil
	}))
	f.n.NotifyMessage(f.message(t, "ayse", "x"))
	start := time.Now()
	f.n.Shutdown(200 * time.Millisecond)
	if time.Since(start) > time.Second {
		t.Errorf("Shutdown blocked for %v", time.Since(start))
	}
}

func TestLoadOrCreateKeys_PersistsAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	first, err := LoadOrCreateKeys(dir)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if first.Public == "" || first.Private == "" {
		t.Fatalf("empty keys: %+v", first)
	}
	second, err := LoadOrCreateKeys(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if first != second {
		t.Errorf("keys changed after restart: %+v vs %+v", first, second)
	}
	info, _ := os.Stat(filepath.Join(dir, "vapid.json"))
	if info.Mode().Perm() != 0o600 {
		t.Errorf("vapid.json mode = %v, want 0600", info.Mode().Perm())
	}
}

// webpush-go prefixes "mailto:" itself unless the subject starts with
// "https:", so the sender must be given the bare address.
func TestNormalizeSubject(t *testing.T) {
	cases := map[string]string{
		"":                           "admin@localhost",
		"  ":                         "admin@localhost",
		"mailto:sen@ornek.com":       "sen@ornek.com",
		"sen@ornek.com":              "sen@ornek.com",
		"https://ornek.com/iletisim": "https://ornek.com/iletisim",
	}
	for in, want := range cases {
		if got := NormalizeSubject(in); got != want {
			t.Errorf("NormalizeSubject(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSenderClient_NeverFollowsRedirectsAndHasTimeout(t *testing.T) {
	if sendClient.Timeout <= 0 || sendClient.Timeout > 30*time.Second {
		t.Errorf("sendClient.Timeout = %v, want a short positive timeout", sendClient.Timeout)
	}
	req, _ := http.NewRequest(http.MethodPost, "http://192.168.1.1/x", nil)
	if err := sendClient.CheckRedirect(req, nil); err != http.ErrUseLastResponse {
		t.Errorf("CheckRedirect = %v, want http.ErrUseLastResponse", err)
	}
}

func TestNotifier_SkipsMessageDeletedBeforeSending(t *testing.T) {
	f := newFixture(t)
	m := f.message(t, "ayse", "gizli")
	if _, err := db.DeleteMessage(f.conn, m.ID, f.users["ayse"].ID, false); err != nil {
		t.Fatalf("delete: %v", err)
	}
	f.n.NotifyMessage(m)
	f.n.Wait()
	if got := f.sender.endpoints(); len(got) != 0 {
		t.Errorf("deleted message was pushed to %v", got)
	}
}
