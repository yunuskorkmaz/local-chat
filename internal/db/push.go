package db

import (
	"database/sql"
	"time"
)

// PushSubscription is one browser's Web Push endpoint for a signed-in user.
type PushSubscription struct {
	ID       int64
	UserID   int64
	Endpoint string
	P256dh   string
	Auth     string
}

// SavePushSubscription stores a subscription. An endpoint identifies one
// browser profile, so signing in as someone else on the same browser moves
// the subscription to the new account instead of duplicating it.
func SavePushSubscription(conn *sql.DB, userID int64, endpoint, p256dh, auth string) error {
	_, err := conn.Exec(
		`INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, created_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(endpoint) DO UPDATE SET user_id = excluded.user_id, p256dh = excluded.p256dh, auth = excluded.auth`,
		userID, endpoint, p256dh, auth, time.Now().Unix(),
	)
	return err
}

func DeletePushSubscription(conn *sql.DB, userID int64, endpoint string) error {
	_, err := conn.Exec(`DELETE FROM push_subscriptions WHERE user_id = ? AND endpoint = ?`, userID, endpoint)
	return err
}

// DeletePushSubscriptionByID drops a subscription the push service reported
// as gone (404/410).
func DeletePushSubscriptionByID(conn *sql.DB, id int64) error {
	_, err := conn.Exec(`DELETE FROM push_subscriptions WHERE id = ?`, id)
	return err
}

func SetRoomMuted(conn *sql.DB, userID, roomID int64, muted bool) error {
	if muted {
		_, err := conn.Exec(`INSERT OR IGNORE INTO room_mutes (user_id, room_id) VALUES (?, ?)`, userID, roomID)
		return err
	}
	_, err := conn.Exec(`DELETE FROM room_mutes WHERE user_id = ? AND room_id = ?`, userID, roomID)
	return err
}

// PushRecipients lists the subscriptions that should be notified about a new
// message: accounts that can see the room, except its sender and anyone who
// muted the room. Filtering out users who are looking at the room right now
// needs live socket state and is left to the caller.
func PushRecipients(conn *sql.DB, roomID, senderUserID int64) ([]PushSubscription, error) {
	rows, err := conn.Query(
		`SELECT s.id, s.user_id, s.endpoint, s.p256dh, s.auth
		 FROM push_subscriptions s
		 JOIN users u ON u.id = s.user_id
		 WHERE u.id != ?
		   AND (u.role = 'admin'
		        OR EXISTS (SELECT 1 FROM room_members m WHERE m.room_id = ? AND m.user_id = u.id))
		   AND NOT EXISTS (SELECT 1 FROM room_mutes mu WHERE mu.user_id = u.id AND mu.room_id = ?)`,
		senderUserID, roomID, roomID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var subs []PushSubscription
	for rows.Next() {
		var s PushSubscription
		if err := rows.Scan(&s.ID, &s.UserID, &s.Endpoint, &s.P256dh, &s.Auth); err != nil {
			return nil, err
		}
		subs = append(subs, s)
	}
	return subs, rows.Err()
}

// MessagePreview is the one-line text shown for a message in notifications.
func MessagePreview(m MessageView) string {
	name := ""
	if m.File != nil {
		name = m.File.OriginalName
	}
	return messagePreview(m.Type, m.Content, name)
}
