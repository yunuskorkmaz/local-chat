package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"local-chat/internal/auth"
	"local-chat/internal/db"
)

type lastMessageResponse struct {
	SenderName string `json:"sender_name"`
	Preview    string `json:"preview"`
	CreatedAt  int64  `json:"created_at"`
}

type roomResponse struct {
	ID              int64                `json:"id"`
	Name            string               `json:"name"`
	CreatedAt       int64                `json:"created_at"`
	GuestCanView    bool                 `json:"guest_can_view"`
	GuestCanWrite   bool                 `json:"guest_can_write"`
	UnreadCount     int                  `json:"unread_count"`
	Muted           bool                 `json:"muted"`
	LatestMessageID int64                `json:"latest_message_id"`
	LastMessage     *lastMessageResponse `json:"last_message"`
}

func toRoomSummaryResponse(s db.RoomSummary) roomResponse {
	resp := toRoomResponse(s.Room)
	resp.UnreadCount = s.UnreadCount
	resp.Muted = s.Muted
	resp.LatestMessageID = s.LatestMessageID
	if s.LastMessage != nil {
		resp.LastMessage = &lastMessageResponse{
			SenderName: s.LastMessage.SenderName,
			Preview:    s.LastMessage.Preview,
			CreatedAt:  s.LastMessage.CreatedAt,
		}
	}
	return resp
}

func toRoomResponse(room db.Room) roomResponse {
	return roomResponse{
		ID:            room.ID,
		Name:          room.Name,
		CreatedAt:     room.CreatedAt,
		GuestCanView:  room.GuestCanView,
		GuestCanWrite: room.GuestCanWrite,
	}
}

func ListRoomsHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := auth.FromContext(r.Context())
		rooms, err := db.ListRoomSummaries(conn, ac.UserID, ac.Username, ac.Role)
		if err != nil {
			http.Error(w, "failed to list rooms", http.StatusInternalServerError)
			return
		}

		resp := make([]roomResponse, 0, len(rooms))
		for _, room := range rooms {
			resp = append(resp, toRoomSummaryResponse(room))
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

type markReadRequest struct {
	MessageID int64 `json:"message_id"`
}

// MarkReadHandler records how far the user has read a room. Guests have no
// stored read state, so their requests succeed without writing anything.
func MarkReadHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}
		var req markReadRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.MessageID <= 0 {
			http.Error(w, "message_id is required", http.StatusBadRequest)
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
		if ac.Role == "guest" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err := db.MarkRoomRead(conn, ac.UserID, roomID, req.MessageID); err != nil {
			http.Error(w, "failed to mark read", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type createRoomRequest struct {
	Name string `json:"name"`
}

func CreateRoomHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := auth.FromContext(r.Context())
		if ac.Role != "admin" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		var req createRoomRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			http.Error(w, "room name is required", http.StatusBadRequest)
			return
		}

		room, err := db.CreateRoom(conn, req.Name)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				http.Error(w, "room name already exists", http.StatusConflict)
			} else {
				http.Error(w, "failed to create room", http.StatusInternalServerError)
			}
			return
		}
		writeJSON(w, http.StatusCreated, toRoomResponse(room))
	}
}

type roomAccessResponse struct {
	MemberIDs     []int64 `json:"member_ids"`
	GuestCanView  bool    `json:"guest_can_view"`
	GuestCanWrite bool    `json:"guest_can_write"`
}

type putRoomAccessRequest struct {
	MemberIDs     []int64 `json:"member_ids"`
	GuestCanView  bool    `json:"guest_can_view"`
	GuestCanWrite bool    `json:"guest_can_write"`
}

func GetRoomAccessHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}
		room, err := db.GetRoomByID(conn, roomID)
		if err == sql.ErrNoRows {
			http.Error(w, "room not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "failed to get room access", http.StatusInternalServerError)
			return
		}
		memberIDs, err := db.ListRoomMemberIDs(conn, roomID)
		if err != nil {
			http.Error(w, "failed to list room members", http.StatusInternalServerError)
			return
		}
		if memberIDs == nil {
			memberIDs = []int64{}
		}
		writeJSON(w, http.StatusOK, roomAccessResponse{
			MemberIDs:     memberIDs,
			GuestCanView:  room.GuestCanView,
			GuestCanWrite: room.GuestCanWrite,
		})
	}
}

func PutRoomAccessHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}
		var req putRoomAccessRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if req.MemberIDs == nil {
			req.MemberIDs = []int64{}
		}
		if err := db.SetRoomAccess(conn, roomID, req.MemberIDs, req.GuestCanView, req.GuestCanWrite); err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, "room not found", http.StatusNotFound)
				return
			}
			http.Error(w, "failed to set room access", http.StatusInternalServerError)
			return
		}
		view := req.GuestCanView || req.GuestCanWrite
		writeJSON(w, http.StatusOK, roomAccessResponse{
			MemberIDs:     req.MemberIDs,
			GuestCanView:  view,
			GuestCanWrite: req.GuestCanWrite,
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
