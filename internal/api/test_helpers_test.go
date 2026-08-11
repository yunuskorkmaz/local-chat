package api

import (
	"net/http"

	"local-chat/internal/auth"
	"local-chat/internal/db"
)

func withAuth(req *http.Request, u db.User) *http.Request {
	ctx := auth.WithContext(req.Context(), auth.Context{
		UserID:   u.ID,
		Username: u.Username,
		Role:     u.Role,
	})
	return req.WithContext(ctx)
}
