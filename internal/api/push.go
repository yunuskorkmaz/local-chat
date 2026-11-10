package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"local-chat/internal/auth"
	"local-chat/internal/db"
)

// MessageNotifier is told about every new message, after it was stored and
// broadcast, so it can reach people who are not connected.
type MessageNotifier interface {
	NotifyMessage(db.MessageView)
}

func notifyAll(notifiers []MessageNotifier, msg db.MessageView) {
	for _, n := range notifiers {
		if n != nil {
			n.NotifyMessage(msg)
		}
	}
}

const maxPushFieldBytes = 2048

// publicPushHost accepts only DNS names with a dot. Real push services
// (FCM, Mozilla, Apple, Windows) all have one; IP literals, "localhost" and
// single-label LAN names are refused so a stored endpoint cannot point the
// server at a device on the home network.
func publicPushHost(host string) bool {
	if host == "" || !strings.Contains(host, ".") || strings.EqualFold(host, "localhost") {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	return true
}

func PushKeyHandler(publicKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"public_key": publicKey})
	}
}

type pushSubscribeRequest struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// PushSubscribeHandler registers the caller's browser for notifications. Only
// signed-in users may subscribe: guests have no stable identity to attach it to.
func PushSubscribeHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := auth.FromContext(r.Context())
		if ac.Role == "guest" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var req pushSubscribeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		u, err := url.Parse(req.Endpoint)
		if err != nil || u.Scheme != "https" || !publicPushHost(u.Hostname()) || len(req.Endpoint) > maxPushFieldBytes {
			http.Error(w, "invalid endpoint", http.StatusBadRequest)
			return
		}
		if req.Keys.P256dh == "" || req.Keys.Auth == "" ||
			len(req.Keys.P256dh) > maxPushFieldBytes || len(req.Keys.Auth) > maxPushFieldBytes {
			http.Error(w, "invalid keys", http.StatusBadRequest)
			return
		}
		if err := db.SavePushSubscription(conn, ac.UserID, req.Endpoint, req.Keys.P256dh, req.Keys.Auth); err != nil {
			http.Error(w, "failed to save subscription", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func PushUnsubscribeHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := auth.FromContext(r.Context())
		if ac.Role == "guest" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var req struct {
			Endpoint string `json:"endpoint"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req); err != nil || req.Endpoint == "" {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if err := db.DeletePushSubscription(conn, ac.UserID, req.Endpoint); err != nil {
			http.Error(w, "failed to remove subscription", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// MuteRoomHandler turns push notifications for one room off or on for the caller.
func MuteRoomHandler(conn *sql.DB, muted bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := auth.FromContext(r.Context())
		if ac.Role == "guest" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}
		if ok, err := db.CanViewRoom(conn, ac.UserID, ac.Role, roomID); err != nil || !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if err := db.SetRoomMuted(conn, ac.UserID, roomID, muted); err != nil {
			http.Error(w, "failed to update mute", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
