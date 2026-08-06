package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

type fileResponse struct {
	ID           int64  `json:"id"`
	OriginalName string `json:"original_name"`
	SizeBytes    int64  `json:"size_bytes"`
}

type messageResponse struct {
	ID         int64         `json:"id"`
	RoomID     int64         `json:"room_id"`
	SenderName string        `json:"sender_name"`
	Type       string        `json:"type"`
	Content    string        `json:"content,omitempty"`
	CreatedAt  int64         `json:"created_at"`
	File       *fileResponse `json:"file,omitempty"`
}

func toMessageResponse(m db.MessageView) messageResponse {
	resp := messageResponse{
		ID: m.ID, RoomID: m.RoomID, SenderName: m.SenderName,
		Type: m.Type, Content: m.Content, CreatedAt: m.CreatedAt,
	}
	if m.File != nil {
		resp.File = &fileResponse{ID: m.File.ID, OriginalName: m.File.OriginalName, SizeBytes: m.File.SizeBytes}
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

		messages, err := db.ListMessages(conn, roomID)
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

type createMessageRequest struct {
	Sender  string `json:"sender"`
	Content string `json:"content"`
}

func CreateMessageHandler(conn *sql.DB, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		var req createMessageRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		req.Sender = strings.TrimSpace(req.Sender)
		req.Content = strings.TrimSpace(req.Content)
		if req.Sender == "" || req.Content == "" {
			http.Error(w, "sender and content are required", http.StatusBadRequest)
			return
		}

		msg, err := db.InsertTextMessage(conn, roomID, req.Sender, req.Content)
		if err != nil {
			http.Error(w, "failed to save message", http.StatusInternalServerError)
			return
		}

		resp := toMessageResponse(msg)
		if payload, err := json.Marshal(resp); err == nil {
			hub.Broadcast(roomID, payload)
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}
