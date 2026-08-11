package api

import (
	"local-chat/internal/auth"
	"net/http"
)

func Middleware(secret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := auth.Guest()
		if c, err := r.Cookie(auth.SessionCookieName); err == nil && c.Value != "" {
			userID, username, role, err := auth.ParseSession(secret, c.Value)
			if err == nil {
				ctx = auth.Context{UserID: userID, Username: username, Role: role}
			}
		}
		next.ServeHTTP(w, r.WithContext(auth.WithContext(r.Context(), ctx)))
	})
}
