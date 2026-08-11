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

type roomResponse struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	CreatedAt    int64  `json:"created_at"`
	GuestCanView bool   `json:"guest_can_view"`
}

func ListRoomsHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := auth.FromContext(r.Context())
		rooms, err := db.ListVisibleRooms(conn, ac.UserID, ac.Role)
		if err != nil {
			http.Error(w, "failed to list rooms", http.StatusInternalServerError)
			return
		}

		resp := make([]roomResponse, 0, len(rooms))
		for _, room := range rooms {
			resp = append(resp, roomResponse{
				ID:           room.ID,
				Name:         room.Name,
				CreatedAt:    room.CreatedAt,
				GuestCanView: room.GuestCanView,
			})
		}
		writeJSON(w, http.StatusOK, resp)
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
		writeJSON(w, http.StatusCreated, roomResponse{
			ID:           room.ID,
			Name:         room.Name,
			CreatedAt:    room.CreatedAt,
			GuestCanView: room.GuestCanView,
		})
	}
}

type roomAccessResponse struct {
	MemberIDs    []int64 `json:"member_ids"`
	GuestCanView bool    `json:"guest_can_view"`
}

type putRoomAccessRequest struct {
	MemberIDs    []int64 `json:"member_ids"`
	GuestCanView bool    `json:"guest_can_view"`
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
		var guestCanView int
		err = conn.QueryRow(`SELECT guest_can_view FROM rooms WHERE id = ?`, roomID).Scan(&guestCanView)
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
			MemberIDs:    memberIDs,
			GuestCanView: guestCanView != 0,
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
		if err := db.SetRoomAccess(conn, roomID, req.MemberIDs, req.GuestCanView); err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, "room not found", http.StatusNotFound)
				return
			}
			http.Error(w, "failed to set room access", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, roomAccessResponse{
			MemberIDs:    req.MemberIDs,
			GuestCanView: req.GuestCanView,
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
