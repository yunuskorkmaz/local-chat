package main

import (
	"log"
	"net/http"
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

	conn, err := db.Open(filepath.Join(cfg.DataDir, "chat.db"))
	if err != nil {
		log.Fatalf("db error: %v", err)
	}
	defer conn.Close()

	hub := ws.NewHub()

	stop := make(chan struct{})
	defer close(stop)
	go cleanup.Run(conn, cfg.RetentionDays, time.Hour, stop)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/config", api.ConfigHandler(cfg.Names))
	mux.HandleFunc("GET /api/rooms", api.ListRoomsHandler(conn))
	mux.HandleFunc("POST /api/rooms", api.CreateRoomHandler(conn))
	mux.HandleFunc("GET /api/rooms/{roomID}/messages", api.ListMessagesHandler(conn))
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", api.CreateMessageHandler(conn, hub))
	mux.HandleFunc("POST /api/rooms/{roomID}/files", api.UploadFileHandler(conn, hub, cfg.DataDir, cfg.MaxFileSizeBytes))
	mux.HandleFunc("GET /api/files/{fileID}", api.DownloadFileHandler(conn))
	mux.HandleFunc("GET /ws/rooms/{roomID}", api.WSHandler(hub))
	mux.Handle("/", http.FileServer(http.Dir("web")))

	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
