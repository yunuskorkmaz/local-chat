package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"local-chat/internal/auth"
	"local-chat/internal/db"
	"local-chat/internal/ws"
)

type fileResponse struct {
	ID           int64  `json:"id"`
	OriginalName string `json:"original_name"`
	SizeBytes    int64  `json:"size_bytes"`
	IsImage      bool   `json:"is_image"`
}

type replyResponse struct {
	ID         int64  `json:"id"`
	SenderName string `json:"sender_name"`
	Preview    string `json:"preview"`
	Deleted    bool   `json:"deleted"`
}

type reactionResponse struct {
	Emoji       string   `json:"emoji"`
	Count       int      `json:"count"`
	ReactorKeys []string `json:"reactor_keys"`
}

type messageResponse struct {
	ID           int64              `json:"id"`
	RoomID       int64              `json:"room_id"`
	SenderName   string             `json:"sender_name"`
	SenderUserID *int64             `json:"sender_user_id,omitempty"`
	Type         string             `json:"type"`
	Content      string             `json:"content,omitempty"`
	CreatedAt    int64              `json:"created_at"`
	EditedAt     int64              `json:"edited_at,omitempty"`
	Deleted      bool               `json:"deleted,omitempty"`
	File         *fileResponse      `json:"file,omitempty"`
	ReplyTo      *replyResponse     `json:"reply_to,omitempty"`
	Reactions    []reactionResponse `json:"reactions,omitempty"`
}

func toMessageResponse(m db.MessageView) messageResponse {
	resp := messageResponse{
		ID: m.ID, RoomID: m.RoomID, SenderName: m.SenderName,
		Type: m.Type, Content: m.Content, CreatedAt: m.CreatedAt,
		EditedAt: m.EditedAt, Deleted: m.DeletedAt != 0,
	}
	if resp.Deleted {
		// A deleted message keeps no text, file or reactions on the wire.
		resp.Content = ""
		if m.SenderUserID != 0 {
			id := m.SenderUserID
			resp.SenderUserID = &id
		}
		return resp
	}
	if m.SenderUserID != 0 {
		id := m.SenderUserID
		resp.SenderUserID = &id
	}
	if m.ReplyTo != nil {
		resp.ReplyTo = &replyResponse{
			ID: m.ReplyTo.ID, SenderName: m.ReplyTo.SenderName, Preview: m.ReplyTo.Preview, Deleted: m.ReplyTo.Deleted,
		}
	}
	for _, r := range m.Reactions {
		resp.Reactions = append(resp.Reactions, reactionResponse{Emoji: r.Emoji, Count: r.Count, ReactorKeys: r.ReactorKeys})
	}
	if m.File != nil {
		resp.File = &fileResponse{
			ID: m.File.ID, OriginalName: m.File.OriginalName, SizeBytes: m.File.SizeBytes,
			IsImage: db.IsImageName(m.File.OriginalName),
		}
	}
	return resp
}

func ListMessagesHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		ac := auth.FromContext(r.Context())
		ok, err := db.CanViewRoom(conn, ac.UserID, ac.Role, roomID)
		if err != nil {
			http.Error(w, "failed to check access", http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		page, err := parseMessagePage(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		messages, err := db.ListMessagesPage(conn, roomID, page)
		if err != nil {
			http.Error(w, "failed to list messages", http.StatusInternalServerError)
			return
		}

		resp := make([]messageResponse, 0, len(messages))
		for _, m := range messages {
			resp = append(resp, toMessageResponse(m))
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

const (
	// maxMessageRunes caps one chat message; maxMessageBodyBytes leaves room
	// for JSON escaping and the other fields.
	maxMessageRunes     = 4000
	maxMessageBodyBytes = 64 << 10

	defaultMessagePageSize = 50
	maxMessagePageSize     = 100
)

// parseMessagePage reads limit/before/after; before and after are mutually
// exclusive message ids.
func parseMessagePage(r *http.Request) (db.MessagePage, error) {
	q := r.URL.Query()
	page := db.MessagePage{Limit: defaultMessagePageSize}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxMessagePageSize {
			return db.MessagePage{}, errors.New("invalid limit")
		}
		page.Limit = n
	}
	var err error
	if page.Before, err = parseMessageID(q.Get("before")); err != nil {
		return db.MessagePage{}, errors.New("invalid before")
	}
	if page.After, err = parseMessageID(q.Get("after")); err != nil {
		return db.MessagePage{}, errors.New("invalid after")
	}
	if page.Before > 0 && page.After > 0 {
		return db.MessagePage{}, errors.New("before and after are exclusive")
	}
	return page, nil
}

func parseMessageID(v string) (int64, error) {
	if v == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("invalid id")
	}
	return n, nil
}

type createMessageRequest struct {
	Content   string `json:"content"`
	GuestName string `json:"guest_name"`
	ReplyToID int64  `json:"reply_to_id"`
}

func CreateMessageHandler(conn *sql.DB, hub *ws.Hub, notifiers ...MessageNotifier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		ac := auth.FromContext(r.Context())
		ok, err := db.CanWriteRoom(conn, ac.UserID, ac.Role, roomID)
		if err != nil {
			http.Error(w, "failed to check access", http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		var req createMessageRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxMessageBodyBytes)).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		req.Content = strings.TrimSpace(req.Content)
		if req.Content == "" {
			http.Error(w, "content is required", http.StatusBadRequest)
			return
		}
		if utf8.RuneCountInString(req.Content) > maxMessageRunes {
			http.Error(w, "message is too long", http.StatusBadRequest)
			return
		}

		sender := resolveSender(conn, ac, req.GuestName)

		msg, err := db.InsertMessage(conn, db.NewMessage{
			RoomID: roomID, SenderName: sender, SenderUserID: senderUserID(ac),
			ReplyToID: req.ReplyToID, Content: req.Content,
		})
		if errors.Is(err, db.ErrInvalidReply) {
			http.Error(w, "reply target is not in this room", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, "failed to save message", http.StatusInternalServerError)
			return
		}

		resp := toMessageResponse(msg)
		if payload, err := json.Marshal(resp); err == nil {
			hub.Broadcast(roomID, payload)
		}
		notifyAll(notifiers, msg)
		writeJSON(w, http.StatusCreated, resp)
	}
}
