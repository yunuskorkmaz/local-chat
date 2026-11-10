package push

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

const (
	maxConcurrentSends = 4
	sendTTLSeconds     = 60 * 60
)

// Sender delivers one encrypted payload to one subscription and returns the
// push service's HTTP status.
type Sender interface {
	Send(sub db.PushSubscription, payload []byte) (int, error)
}

// WebPushSender sends through webpush-go with the server's VAPID keys.
type WebPushSender struct {
	Keys    Keys
	Subject string
}

// sendClient talks to push services. A member chooses the endpoint URL, so it
// must neither follow redirects (a hostile endpoint could bounce the request
// to a device on the home network) nor wait forever (a few endpoints that
// never answer would use up every send slot).
var sendClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func (s WebPushSender) Send(sub db.PushSubscription, payload []byte) (int, error) {
	resp, err := webpush.SendNotification(payload, &webpush.Subscription{
		Endpoint: sub.Endpoint,
		Keys:     webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
	}, &webpush.Options{
		HTTPClient:      sendClient,
		Subscriber:      s.Subject,
		VAPIDPublicKey:  s.Keys.Public,
		VAPIDPrivateKey: s.Keys.Private,
		TTL:             sendTTLSeconds,
		Urgency:         webpush.UrgencyHigh,
	})
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

// Notifier tells offline and background users about new messages.
type Notifier struct {
	conn   *sql.DB
	hub    *ws.Hub
	sender Sender
	slots  chan struct{}
	wg     sync.WaitGroup
}

func NewNotifier(conn *sql.DB, hub *ws.Hub, sender Sender) *Notifier {
	return &Notifier{conn: conn, hub: hub, sender: sender, slots: make(chan struct{}, maxConcurrentSends)}
}

type payload struct {
	RoomID     int64  `json:"room_id"`
	RoomName   string `json:"room_name"`
	SenderName string `json:"sender_name"`
	Preview    string `json:"preview"`
}

// NotifyMessage works in the background so a slow push service never delays
// the request that stored the message.
func (n *Notifier) NotifyMessage(msg db.MessageView) {
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		n.notify(msg)
	}()
}

func (n *Notifier) notify(msg db.MessageView) {
	// The message may have been deleted between storing and sending.
	if current, err := db.GetMessage(n.conn, msg.ID); err != nil || current.DeletedAt != 0 {
		return
	}
	subs, err := db.PushRecipients(n.conn, msg.RoomID, msg.SenderUserID)
	if err != nil {
		log.Printf("push: list recipients: %v", err)
		return
	}
	var targets []db.PushSubscription
	for _, s := range subs {
		// A user looking at the room already sees the message.
		if !n.hub.UserWatching(msg.RoomID, s.UserID) {
			targets = append(targets, s)
		}
	}
	if len(targets) == 0 {
		return
	}
	room, err := db.GetRoomByID(n.conn, msg.RoomID)
	if err != nil {
		log.Printf("push: load room: %v", err)
		return
	}
	body, err := json.Marshal(payload{
		RoomID: msg.RoomID, RoomName: room.Name, SenderName: msg.SenderName, Preview: db.MessagePreview(msg),
	})
	if err != nil {
		return
	}

	var sends sync.WaitGroup
	for _, sub := range targets {
		n.slots <- struct{}{}
		sends.Add(1)
		go func(sub db.PushSubscription) {
			defer func() { <-n.slots; sends.Done() }()
			status, err := n.sender.Send(sub, body)
			switch {
			case err != nil:
				log.Printf("push: send to subscription %d: %v", sub.ID, err)
			case status == http.StatusNotFound || status == http.StatusGone:
				if err := db.DeletePushSubscriptionByID(n.conn, sub.ID); err != nil {
					log.Printf("push: drop dead subscription %d: %v", sub.ID, err)
				}
			case status >= 400:
				log.Printf("push: subscription %d answered %d", sub.ID, status)
			}
		}(sub)
	}
	sends.Wait()
}

// Wait blocks until every queued notification was handled.
func (n *Notifier) Wait() { n.wg.Wait() }

// Shutdown waits for in-flight sends but gives up after the timeout, so a
// stuck push service cannot keep the server from stopping.
func (n *Notifier) Shutdown(timeout time.Duration) {
	done := make(chan struct{})
	go func() {
		n.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		log.Printf("push: gave up waiting for pending notifications after %v", timeout)
	}
}

// NormalizeSubject returns the VAPID subject in the form webpush-go expects:
// an https: URL unchanged, otherwise a bare e-mail address (the library adds
// "mailto:" itself, so passing it already prefixed would send "mailto:mailto:").
func NormalizeSubject(subject string) string {
	subject = strings.TrimSpace(subject)
	switch {
	case subject == "":
		return "admin@localhost"
	case strings.HasPrefix(subject, "https://"):
		return subject
	default:
		return strings.TrimPrefix(subject, "mailto:")
	}
}
