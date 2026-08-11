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
