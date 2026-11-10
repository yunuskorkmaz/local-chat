package api

import (
	"database/sql"
	"strings"
	"unicode"

	"local-chat/internal/auth"
	"local-chat/internal/db"
)

const maxGuestNameRunes = 24

// resolveSender picks the display name stored on a message. Logged-in users
// always post under their account name; guests may supply a nickname, which is
// sanitised and suffixed when it would shadow a real account.
func resolveSender(conn *sql.DB, ac auth.Context, guestName string) string {
	if ac.Role != "guest" && ac.Username != "" {
		return ac.Username
	}
	name := sanitizeGuestName(guestName)
	if name == "" {
		return "Misafir"
	}
	taken, err := db.UsernameExists(conn, name)
	if err != nil || taken {
		return name + " (misafir)"
	}
	return name
}

// senderUserID is the account id stored on a message; guests have none.
func senderUserID(ac auth.Context) int64 {
	if ac.Role == "guest" {
		return 0
	}
	return ac.UserID
}

func sanitizeGuestName(raw string) string {
	var b strings.Builder
	pendingSpace := false
	for _, r := range raw {
		switch {
		case unicode.IsSpace(r):
			pendingSpace = b.Len() > 0
		case unicode.IsControl(r):
			continue
		default:
			if pendingSpace {
				b.WriteRune(' ')
				pendingSpace = false
			}
			b.WriteRune(r)
		}
	}
	runes := []rune(b.String())
	if len(runes) > maxGuestNameRunes {
		return strings.TrimSpace(string(runes[:maxGuestNameRunes]))
	}
	return string(runes)
}
