package cleanup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"local-chat/internal/db"
)

func TestOnce_RemovesExpiredFiles(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.txt")
	newPath := filepath.Join(dir, "new.txt")
	os.WriteFile(oldPath, []byte("old"), 0o644)
	os.WriteFile(newPath, []byte("new"), 0o644)

	oldFile, err := db.InsertFile(conn, room.ID, "old.txt", oldPath, 3)
	if err != nil {
		t.Fatalf("insert old file: %v", err)
	}
	if _, err := conn.Exec("UPDATE files SET uploaded_at = ? WHERE id = ?", time.Now().AddDate(0, 0, -40).Unix(), oldFile.ID); err != nil {
		t.Fatalf("backdate: %v", err)
	}

	if _, err := db.InsertFile(conn, room.ID, "new.txt", newPath, 3); err != nil {
		t.Fatalf("insert new file: %v", err)
	}

	time.Sleep(time.Second) // Ensure newFile has newer timestamp

	deleted, err := Once(conn, 30)
	if err != nil {
		t.Fatalf("cleanup once: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected 1 deleted file, got %d", deleted)
	}

	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Error("expected old file to be removed from disk")
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Error("expected new file to remain on disk")
	}

	remaining, err := db.ListFilesOlderThan(conn, time.Now().Unix())
	if err != nil {
		t.Fatalf("list remaining: %v", err)
	}
	if len(remaining) != 1 || remaining[0].OriginalName != "new.txt" {
		t.Errorf("unexpected remaining files: %+v", remaining)
	}
}

func TestRun_StopsOnSignal(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		Run(conn, 30, time.Hour, stop)
		close(done)
	}()

	close(stop)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after signal")
	}
}
