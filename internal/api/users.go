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

type userResponse struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	CreatedAt int64  `json:"created_at"`
}

func requireAdmin(w http.ResponseWriter, r *http.Request) (auth.Context, bool) {
	ac := auth.FromContext(r.Context())
	if ac.Role != "admin" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return ac, false
	}
	return ac, true
}

func toUserResponse(u db.User) userResponse {
	return userResponse{
		ID:        u.ID,
		Username:  u.Username,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
	}
}

func ListUsersHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
		users, err := db.ListUsers(conn)
		if err != nil {
			http.Error(w, "failed to list users", http.StatusInternalServerError)
			return
		}
		resp := make([]userResponse, 0, len(users))
		for _, u := range users {
			resp = append(resp, toUserResponse(u))
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

type createUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

func CreateUserHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
		var req createUserRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		req.Username = strings.TrimSpace(req.Username)
		req.Role = strings.TrimSpace(req.Role)
		if req.Username == "" || req.Password == "" || req.Role == "" {
			http.Error(w, "username, password, and role are required", http.StatusBadRequest)
			return
		}
		user, err := db.CreateUser(conn, req.Username, req.Password, req.Role)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				http.Error(w, "username already exists", http.StatusConflict)
				return
			}
			if strings.Contains(err.Error(), "invalid role") {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, "failed to create user", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusCreated, toUserResponse(user))
	}
}

type patchUserRequest struct {
	Password *string `json:"password"`
	Role     *string `json:"role"`
}

func PatchUserHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireAdmin(w, r); !ok {
			return
		}
		userID, err := strconv.ParseInt(r.PathValue("userID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid user id", http.StatusBadRequest)
			return
		}
		var req patchUserRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if req.Password == nil && req.Role == nil {
			http.Error(w, "at least one of password or role is required", http.StatusBadRequest)
			return
		}
		if req.Password != nil {
			if err := db.UpdateUserPassword(conn, userID, *req.Password); err != nil {
				if err == sql.ErrNoRows {
					http.Error(w, "user not found", http.StatusNotFound)
					return
				}
				http.Error(w, "failed to update password", http.StatusInternalServerError)
				return
			}
		}
		if req.Role != nil {
			role := strings.TrimSpace(*req.Role)
			if err := db.UpdateUserRole(conn, userID, role); err != nil {
				if err == sql.ErrNoRows {
					http.Error(w, "user not found", http.StatusNotFound)
					return
				}
				if strings.Contains(err.Error(), "invalid role") {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				http.Error(w, "failed to update role", http.StatusInternalServerError)
				return
			}
		}
		user, err := db.GetUserByID(conn, userID)
		if err != nil {
			http.Error(w, "user not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, toUserResponse(user))
	}
}

func DeleteUserHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, ok := requireAdmin(w, r)
		if !ok {
			return
		}
		userID, err := strconv.ParseInt(r.PathValue("userID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid user id", http.StatusBadRequest)
			return
		}
		if userID == ac.UserID {
			http.Error(w, "cannot delete yourself", http.StatusBadRequest)
			return
		}
		if err := db.DeleteUser(conn, userID); err != nil {
			if err == sql.ErrNoRows {
				http.Error(w, "user not found", http.StatusNotFound)
				return
			}
			http.Error(w, "failed to delete user", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
