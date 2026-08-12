package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"local-chat/internal/api"
	"local-chat/internal/cleanup"
	"local-chat/internal/config"
	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		log.Fatalf("data dir error: %v", err)
	}

	conn, err := db.Open(filepath.Join(cfg.DataDir, "chat.db"))
	if err != nil {
		log.Fatalf("db error: %v", err)
	}
	defer conn.Close()

	if _, err := db.EnsureGenel(conn); err != nil {
		log.Fatalf("ensure Genel room: %v", err)
	}
	if err := db.BootstrapAdmin(conn, cfg.BootstrapAdmin); err != nil {
		log.Fatalf("bootstrap admin: %v", err)
	}

	hub := ws.NewHub()

	stop := make(chan struct{})
	defer close(stop)
	go cleanup.Run(conn, cfg.RetentionDays, time.Hour, stop)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/config", api.ConfigHandler())
	mux.HandleFunc("POST /api/login", api.LoginHandler(conn, cfg.SessionSecret))
	mux.HandleFunc("POST /api/logout", api.LogoutHandler())
	mux.HandleFunc("GET /api/me", api.MeHandler())
	mux.HandleFunc("POST /api/me/password", api.ChangePasswordHandler(conn))
	mux.HandleFunc("GET /api/rooms", api.ListRoomsHandler(conn))
	mux.HandleFunc("POST /api/rooms", api.CreateRoomHandler(conn))
	mux.HandleFunc("GET /api/rooms/{roomID}/access", api.GetRoomAccessHandler(conn))
	mux.HandleFunc("PUT /api/rooms/{roomID}/access", api.PutRoomAccessHandler(conn))
	mux.HandleFunc("GET /api/rooms/{roomID}/messages", api.ListMessagesHandler(conn))
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", api.CreateMessageHandler(conn, hub))
	mux.HandleFunc("POST /api/rooms/{roomID}/files", api.UploadFileHandler(conn, hub, cfg.DataDir, cfg.MaxFileSizeBytes))
	mux.HandleFunc("GET /api/files/{fileID}", api.DownloadFileHandler(conn))
	mux.HandleFunc("GET /api/users", api.ListUsersHandler(conn))
	mux.HandleFunc("POST /api/users", api.CreateUserHandler(conn))
	mux.HandleFunc("PATCH /api/users/{userID}", api.PatchUserHandler(conn))
	mux.HandleFunc("DELETE /api/users/{userID}", api.DeleteUserHandler(conn))
	mux.HandleFunc("GET /ws/rooms/{roomID}", api.WSHandler(hub, conn))
	mux.Handle("/", revalidateStatic(http.FileServer(http.Dir("web"))))

	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, api.Middleware(cfg.SessionSecret, mux)); err != nil {
		log.Fatal(err)
	}
}

// revalidateStatic forces browsers to check with the server on every load, so a
// deploy reaches clients without clearing the cache by hand. Unchanged files
// still answer with a 304.
func revalidateStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}
