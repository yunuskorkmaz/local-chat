package db

import (
	"database/sql"
	"fmt"
)

func migrate(conn *sql.DB) error {
	hasGuestCanView, err := columnExists(conn, "rooms", "guest_can_view")
	if err != nil {
		return fmt.Errorf("check guest_can_view: %w", err)
	}
	if !hasGuestCanView {
		if _, err := conn.Exec(`ALTER TABLE rooms ADD COLUMN guest_can_view INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("add guest_can_view: %w", err)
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
