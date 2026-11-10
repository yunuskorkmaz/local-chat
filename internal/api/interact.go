package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"unicode/utf8"

	"local-chat/internal/auth"
	"local-chat/internal/db"
	"local-chat/internal/ws"
)

// broadcastUpdate tells a room that an existing message changed.
func broadcastUpdate(hub *ws.Hub, msg db.MessageView) {
	payload, err := json.Marshal(map[string]any{
		"event":   "message_updated",
		"message": toMessageResponse(msg),
	})
	if err == nil {
		hub.Broadcast(msg.RoomID, payload)
	}
}

func writeInteractError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrNotFound):
		http.Error(w, "message not found", http.StatusNotFound)
	case errors.Is(err, db.ErrForbidden):
		http.Error(w, "forbidden", http.StatusForbidden)
	case errors.Is(err, db.ErrEmptyContent), errors.Is(err, db.ErrInvalidReaction), errors.Is(err, db.ErrInvalidReply):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		http.Error(w, "failed to update message", http.StatusInternalServerError)
	}
}

func messageIDFrom(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("messageID"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid message id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

type editMessageRequest struct {
	Content string `json:"content"`
}

func EditMessageHandler(conn *sql.DB, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := messageIDFrom(w, r)
		if !ok {
			return
		}
		var req editMessageRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMessageBodyBytes)).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if utf8.RuneCountInString(req.Content) > maxMessageRunes {
			http.Error(w, "message is too long", http.StatusBadRequest)
			return
		}
		ac := auth.FromContext(r.Context())
		existing, err := db.GetMessage(conn, id)
		if err != nil {
			writeInteractError(w, err)
			return
		}
		if canWrite, err := db.CanWriteRoom(conn, ac.UserID, ac.Role, existing.RoomID); err != nil || !canWrite {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		msg, err := db.EditMessage(conn, id, senderUserID(ac), req.Content)
		if err != nil {
			writeInteractError(w, err)
			return
		}
		broadcastUpdate(hub, msg)
		writeJSON(w, http.StatusOK, toMessageResponse(msg))
	}
}

func DeleteMessageHandler(conn *sql.DB, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := messageIDFrom(w, r)
		if !ok {
			return
		}
		ac := auth.FromContext(r.Context())
		existing, err := db.GetMessage(conn, id)
		if err != nil {
			writeInteractError(w, err)
			return
		}
		if canView, err := db.CanViewRoom(conn, ac.UserID, ac.Role, existing.RoomID); err != nil || !canView {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		res, err := db.DeleteMessage(conn, id, senderUserID(ac), ac.Role == "admin")
		if err != nil {
			writeInteractError(w, err)
			return
		}
		if res.FilePath != "" {
			if err := os.Remove(res.FilePath); err != nil && !os.IsNotExist(err) {
				log.Printf("failed to remove deleted message file %q: %v", res.FilePath, err)
			}
		}
		broadcastUpdate(hub, res.Message)
		writeJSON(w, http.StatusOK, toMessageResponse(res.Message))
	}
}

// reactorKey identifies who reacted: accounts by id, guests by nickname.
func reactorKey(conn *sql.DB, ac auth.Context, guestName string) string {
	if ac.Role != "guest" {
		return "u:" + strconv.FormatInt(ac.UserID, 10)
	}
	return "g:" + resolveSender(conn, ac, guestName)
}

func reactionHandler(conn *sql.DB, hub *ws.Hub, add bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := messageIDFrom(w, r)
		if !ok {
			return
		}
		emoji := r.PathValue("emoji")
		ac := auth.FromContext(r.Context())
		existing, err := db.GetMessage(conn, id)
		if err != nil {
			writeInteractError(w, err)
			return
		}
		if canWrite, err := db.CanWriteRoom(conn, ac.UserID, ac.Role, existing.RoomID); err != nil || !canWrite {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		key := reactorKey(conn, ac, r.URL.Query().Get("guest_name"))
		if add {
			err = db.SetReaction(conn, id, key, emoji)
		} else {
			err = db.RemoveReaction(conn, id, key, emoji)
		}
		if err != nil {
			writeInteractError(w, err)
			return
		}
		msg, err := db.GetMessage(conn, id)
		if err != nil {
			writeInteractError(w, err)
			return
		}
		broadcastUpdate(hub, msg)
		writeJSON(w, http.StatusOK, toMessageResponse(msg))
	}
}

func AddReactionHandler(conn *sql.DB, hub *ws.Hub) http.HandlerFunc {
	return reactionHandler(conn, hub, true)
}

func RemoveReactionHandler(conn *sql.DB, hub *ws.Hub) http.HandlerFunc {
	return reactionHandler(conn, hub, false)
}
