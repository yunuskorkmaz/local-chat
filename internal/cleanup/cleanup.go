package cleanup

import (
	"database/sql"
	"log"
	"os"
	"time"

	"local-chat/internal/db"
)

func Run(conn *sql.DB, retentionDays int, interval time.Duration, stop <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			deleted, err := Once(conn, retentionDays)
			if err != nil {
				log.Printf("cleanup: error: %v", err)
				continue
			}
			if deleted > 0 {
				log.Printf("cleanup: removed %d expired file(s)", deleted)
			}
		}
	}
}

func Once(conn *sql.DB, retentionDays int) (int, error) {
	cutoff := time.Now().AddDate(0, 0, -retentionDays).Unix()

	files, err := db.ListFilesOlderThan(conn, cutoff)
	if err != nil {
		return 0, err
	}

	deleted := 0
	for _, f := range files {
		if err := os.Remove(f.StoredPath); err != nil && !os.IsNotExist(err) {
			log.Printf("cleanup: failed to remove %s: %v", f.StoredPath, err)
			continue
		}
		if err := db.DeleteFile(conn, f.ID); err != nil {
			log.Printf("cleanup: failed to delete file record %d: %v", f.ID, err)
			continue
		}
		deleted++
	}
	return deleted, nil
}
