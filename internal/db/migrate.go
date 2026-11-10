package db

import (
	"database/sql"
	"fmt"
)

func migrate(conn *sql.DB) error {
	for _, col := range []string{"guest_can_view", "guest_can_write"} {
		has, err := columnExists(conn, "rooms", col)
		if err != nil {
			return fmt.Errorf("check %s: %w", col, err)
		}
		if !has {
			stmt := fmt.Sprintf(`ALTER TABLE rooms ADD COLUMN %s INTEGER NOT NULL DEFAULT 0`, col)
			if _, err := conn.Exec(stmt); err != nil {
				return fmt.Errorf("add %s: %w", col, err)
			}
		}
	}
	return migrateMessageInteractions(conn)
}

// migrateMessageInteractions adds the columns behind reply, edit and delete.
// The sender id is filled for existing history only when the column is first
// created: a sender name that matches a username exactly belonged to that
// account (guests whose name clashes get a "(misafir)" suffix and never match).
func migrateMessageInteractions(conn *sql.DB) error {
	var n int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'messages'`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return nil // taze veritabanında tabloyu şema oluşturur
	}
	columns := []struct{ name, ddl string }{
		{"sender_user_id", "INTEGER NULL"},
		{"reply_to_id", "INTEGER NULL REFERENCES messages(id) ON DELETE SET NULL"},
		{"edited_at", "INTEGER NULL"},
		{"deleted_at", "INTEGER NULL"},
	}
	for _, col := range columns {
		has, err := columnExists(conn, "messages", col.name)
		if err != nil {
			return fmt.Errorf("check %s: %w", col.name, err)
		}
		if has {
			continue
		}
		if _, err := conn.Exec(fmt.Sprintf(`ALTER TABLE messages ADD COLUMN %s %s`, col.name, col.ddl)); err != nil {
			return fmt.Errorf("add %s: %w", col.name, err)
		}
		if col.name == "sender_user_id" {
			if _, err := conn.Exec(`UPDATE messages SET sender_user_id =
				(SELECT id FROM users WHERE users.username = messages.sender_name)`); err != nil {
				return fmt.Errorf("backfill sender_user_id: %w", err)
			}
		}
	}
	// Retention cleanup hard-deletes messages; ON DELETE SET NULL on
	// reply_to_id needs this index to avoid scanning the table per delete.
	if _, err := conn.Exec(`CREATE INDEX IF NOT EXISTS idx_messages_reply_to ON messages(reply_to_id)`); err != nil {
		return fmt.Errorf("index reply_to_id: %w", err)
	}
	return nil
}

func columnExists(conn *sql.DB, table, column string) (bool, error) {
	rows, err := conn.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var dfltValue any
		var pk int
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
			return false, err
		}
		if name == column {
			return true, nil
		}
	}
	return false, rows.Err()
}
