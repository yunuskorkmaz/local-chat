package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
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

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
